//go:build linux || freebsd

package server

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// The test binary is the server Run detaches, as `alterm -server` is
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "-server" {
		if Run(config.Default()) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// shortDir is a directory of the test's own with a short path: a socket's is at
// most 104 bytes
func shortDir(t testing.TB) string {
	dir, err := os.MkdirTemp("", "alt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// serve is a server on a socket of its own, its sessions run by start or as
// pty runs them where start is nil, made as each of set has it
func serve(t testing.TB, cfg config.Config, start func([]string, string, int, int) (program, error), set ...func(*server)) string {
	t.Helper()
	path := filepath.Join(shortDir(t), "alterm", "server.sock")
	ln, lock, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(cfg, ln)
	if start != nil {
		s.start = start
	}
	for _, f := range set {
		f(s)
	}
	done := make(chan error, 1)
	go func() { done <- s.serve(path) }()
	t.Cleanup(func() {
		s.mu.Lock()
		for _, ss := range s.sessions {
			ss.prog.Close()
		}
		s.mu.Unlock()
		s.ln.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
		lock.Close()
	})
	return path
}

// fake stands in for a program: it writes what a test has it write, keeps what
// it is sent, and ends with status once closed
type fake struct {
	out    chan []byte
	ended  chan struct{}
	end    sync.Once
	status int

	mu    sync.Mutex
	in    []byte
	sizes [][2]int
}

// fakes is a start that hands each session's fake program out on the channel,
// refusing past max
func fakes(max int) (func([]string, string, int, int) (program, error), chan *fake) {
	ch := make(chan *fake, max)
	return func([]string, string, int, int) (program, error) {
		f := &fake{out: make(chan []byte), ended: make(chan struct{})}
		select {
		case ch <- f:
			return f, nil
		default:
			return nil, errors.New("no more fakes")
		}
	}, ch
}

func (f *fake) Read(p []byte) (int, error) {
	select {
	case b := <-f.out:
		return copy(p, b), nil
	case <-f.ended:
		return 0, io.EOF
	}
}

func (f *fake) Write(p []byte) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.in = append(f.in, p...)
	return len(p), nil
}

func (f *fake) Resize(cols, rows int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sizes = append(f.sizes, [2]int{cols, rows})
	return nil
}

func (f *fake) Wait() int {
	<-f.ended
	return f.status
}

func (f *fake) Close() error {
	f.end.Do(func() { close(f.ended) })
	return nil
}

// write has the program write b, and returns once its core has read it
func (f *fake) write(b string) {
	f.out <- []byte(b)
	f.out <- nil
}

// sent waits until the program was sent n bytes, and returns them
func (f *fake) sent(t *testing.T, n int) string {
	t.Helper()
	for range 1000 {
		f.mu.Lock()
		got := string(f.in)
		f.mu.Unlock()
		if len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the program was sent %q, not %d bytes", f.in, n)
	return ""
}

// client is a test's end of a connection: it keeps each session's screen by
// Update.Apply and its extras by ApplyExtras, acknowledging each update where
// acks is set
type client struct {
	t       testing.TB
	nc      *net.UnixConn
	acks    bool
	buf     []byte
	eof     bool
	screens map[uint32][]core.Cell
	planes  map[uint32][]core.Extra
	states  map[uint32]core.State
}

func dial(t testing.TB, path string, acks bool) *client {
	t.Helper()
	nc, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { nc.Close() })
	c := &client{t: t, nc: nc, acks: acks, screens: make(map[uint32][]core.Cell), planes: make(map[uint32][]core.Extra),
		states: make(map[uint32]core.State)}
	c.send(&wire.Hello{})
	if _, ok := c.next(10 * time.Second).(*wire.Hello); !ok {
		t.Fatal("the server sent no Hello")
	}
	return c
}

func (c *client) send(m wire.Message) {
	c.t.Helper()
	if _, err := c.nc.Write(wire.Append(nil, m)); err != nil {
		c.t.Fatal(err)
	}
}

// next is the next message to arrive within wait, nil past it or at the
// connection's end: an update is applied, and a Rows' cells copied out
func (c *client) next(wait time.Duration) wire.Message {
	c.t.Helper()
	c.nc.SetReadDeadline(time.Now().Add(wait))
	for {
		kind, payload, rest, err := wire.Next(c.buf)
		if err != nil {
			c.t.Fatal(err)
		}
		if kind != 0 {
			m, err := wire.Parse(kind, payload)
			if err != nil {
				c.t.Fatalf("a message of type %d: %v", kind, err)
			}
			switch m := m.(type) {
			case *wire.Update:
				c.apply(m)
			case *wire.Rows:
				m.Cells, m.Extras = make([]core.Cell, m.N()*m.Cols), make([]core.Extra, m.N()*m.Cols)
				m.Copy(m.Cells)
				m.CopyExtras(m.Extras)
			}
			c.buf = append(c.buf[:0], rest...)
			return m
		}
		b := make([]byte, 64<<10)
		n, err := c.nc.Read(b)
		c.buf = append(c.buf, b[:n]...)
		switch {
		case errors.Is(err, os.ErrDeadlineExceeded):
			return nil
		case err != nil:
			c.eof = true
			return nil
		}
	}
}

func (c *client) apply(u *wire.Update) {
	if n := int(u.State.Cols) * int(u.State.Rows); len(c.screens[u.Session]) != n {
		c.screens[u.Session], c.planes[u.Session] = make([]core.Cell, n), make([]core.Extra, n)
	}
	u.Apply(c.screens[u.Session])
	u.ApplyExtras(c.planes[u.Session])
	c.states[u.Session] = u.State
	if c.acks {
		c.send(&wire.Ack{Session: u.Session, Seq: u.Seq})
	}
}

// until reads until a message holds, for ten seconds at most
func (c *client) until(what string, holds func(wire.Message) bool) wire.Message {
	c.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !c.eof; {
		if m := c.next(time.Until(end)); m != nil && holds(m) {
			return m
		}
	}
	c.t.Fatalf("waited for %s", what)
	return nil
}

func (c *client) update() *wire.Update {
	c.t.Helper()
	return c.until("an update", func(m wire.Message) bool { _, ok := m.(*wire.Update); return ok }).(*wire.Update)
}

// shows reads until session id's screen holds text
func (c *client) shows(id uint32, text string) {
	c.t.Helper()
	for end := time.Now().Add(10 * time.Second); !strings.Contains(c.text(id), text); c.next(time.Until(end)) {
		if c.eof || time.Now().After(end) {
			c.t.Fatalf("waited for a screen showing %q; it shows\n%s", text, c.text(id))
		}
	}
}

// attach joins session id, a new one running argv for 0, and returns its number
func (c *client) attach(id uint32, cols, rows int, argv ...string) uint32 {
	c.t.Helper()
	c.send(&wire.Attach{Session: id, Cols: cols, Rows: rows, Argv: argv})
	m := c.until("an Attached", func(m wire.Message) bool {
		if e, ok := m.(*wire.Error); ok {
			c.t.Fatal(e.Text)
		}
		_, ok := m.(*wire.Attached)
		return ok
	})
	return m.(*wire.Attached).Session
}

func (c *client) list() []wire.Session {
	c.t.Helper()
	c.send(&wire.List{})
	return c.until("the sessions", func(m wire.Message) bool { _, ok := m.(*wire.Sessions); return ok }).(*wire.Sessions).List
}

// text is session id's screen, a line a row
func (c *client) text(id uint32) string {
	st, screen := c.states[id], c.screens[id]
	var b strings.Builder
	for y := range int(st.Rows) {
		row := screen[y*int(st.Cols) : (y+1)*int(st.Cols)]
		line := make([]rune, len(row))
		for x, cell := range row {
			if line[x] = cell.Rune; cell.Rune == 0 {
				line[x] = ' '
			}
		}
		b.WriteString(strings.TrimRight(string(line), " ") + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func key(id uint32, k terminal.Key, r rune) *wire.Input {
	return &wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventKey, Key: k, Rune: r}}
}

// Every client of a session ends with its screen: two attached to one, sent its
// rows as they change and scroll, hold it cell for cell
func TestEveryClientHoldsTheSessionsScreen(t *testing.T) {
	path := serve(t, config.Default(), nil)
	a, b := dial(t, path, true), dial(t, path, true)
	script := `read x; i=0; while [ $i -lt 30 ]; do printf '\033[3%dmline %d\033[m\n' $((i % 8)) $i; i=$((i + 1)); done; echo end; exec sleep 60`
	id := a.attach(0, 40, 10, "sh", "-c", script)
	b.attach(id, 40, 10)
	a.send(key(id, terminal.KeyEnter, 0))
	for end := time.Now().Add(10 * time.Second); !strings.HasSuffix(a.text(id), "end") || !slices.Equal(a.screens[id], b.screens[id]); {
		if time.Now().After(end) {
			t.Fatalf("one client holds\n%s\nthe other\n%s", a.text(id), b.text(id))
		}
		a.next(20 * time.Millisecond)
		b.next(20 * time.Millisecond)
	}
	rows := strings.Split(a.text(id), "\n")
	if y := slices.Index(rows, "line 29"); y < 0 || rows[y+1] != "end" {
		t.Errorf("the screen holds\n%s", a.text(id))
	} else if c := a.screens[id][y*40]; c.Attrs&terminal.AttrFg256 == 0 || c.Fg.R != 29%8 {
		t.Errorf("line 29 is drawn in %+v, not palette color %d", c, 29%8)
	}
}

// A client is sent an update only once it acknowledged the one before, and that
// one holds what changed meanwhile: rows changed, then moved by a scroll
func TestAClientHasOneUpdateInFlight(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, false), dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	a.send(&wire.Ack{Session: id, Seq: a.update().Seq})
	b.attach(id, 20, 5)
	f.write("r0\r\nr1\r\nr2\r\nr3\r\nr4")
	b.shows(id, "r4")
	sent := a.update()
	f.write("\x1b[2;1Hchanged")
	f.write("\x1b[5;3H\r\nr5") // a scroll after: the row changed is owed where it moved to
	b.shows(id, "r5")
	if m := a.next(100 * time.Millisecond); m != nil {
		t.Fatalf("sent %T before it acknowledged update %d", m, sent.Seq)
	}
	a.send(&wire.Ack{Session: id, Seq: sent.Seq})
	if u := a.update(); u.Seq != sent.Seq+1 || a.text(id) != "changed\nr2\nr3\nr4\nr5" {
		t.Errorf("update %d leaves\n%s\nwhere the session shows\n%s", u.Seq, a.text(id), b.text(id))
	}
}

// A client that never acknowledges is sent nothing past its first update, and
// what it is owed takes no more memory however much its program writes
func TestAClientThatNeverAcknowledgesHoldsNoMore(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Config{History: 100}, start)
	a := dial(t, path, false)
	a.attach(0, 80, 24)
	f := <-programs
	a.update()
	line := strings.Repeat("x", 78) + "\r\n"
	chunk := strings.Repeat(line, 4096/len(line))
	var before, after runtime.MemStats
	for i := range 4000 {
		if i == 400 {
			runtime.GC()
			runtime.ReadMemStats(&before)
		}
		f.write(chunk)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	if m := a.next(100 * time.Millisecond); m != nil {
		t.Errorf("sent %T, with no update acknowledged", m)
	}
	if grew := int64(after.HeapAlloc) - int64(before.HeapAlloc); grew > 1<<20 {
		t.Errorf("the heap grew by %d bytes over %d of output", grew, 3600*len(chunk))
	}
}

// A peer of another user is refused before anything is said to it
func TestAPeerOfAnotherUserIsRefused(t *testing.T) {
	path := serve(t, config.Default(), nil, func(s *server) { s.uid = os.Getuid() + 1 })
	nc, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	nc.SetReadDeadline(time.Now().Add(10 * time.Second))
	if n, err := nc.Read(make([]byte, 64)); err != io.EOF {
		t.Errorf("read %d bytes, %v: want the connection closed", n, err)
	}
}

// The socket's directory is made the user's alone, and one that another user
// could reach, or owns, is refused; a second server finds the first holding it
func TestTheSocketsDirectoryIsTheUsersAlone(t *testing.T) {
	dir := filepath.Join(shortDir(t), "alterm")
	path := filepath.Join(dir, "server.sock")
	ln, lock, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
		t.Errorf("the directory made: %v, %v", fi.Mode(), err)
	}
	if _, _, err := listen(path); err != errServing {
		t.Errorf("a second server: %v, want %v", err, errServing)
	}
	ln.Close()
	lock.Close()
	os.Chmod(dir, 0o750)
	if _, _, err := listen(path); err == nil {
		t.Error("a directory its group can read is taken")
	}
	if os.Getuid() == 0 {
		os.Chmod(dir, 0o700)
		os.Chown(dir, 65534, 65534)
		if _, _, err := listen(path); err == nil {
			t.Error("a directory of another user's is taken")
		}
	}
}

// A program is sent its input as the modes it set ask, and pointer events only
// where it asked for them
func TestInputIsSentAsTheProgramAsks(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 80, 24)
	f := <-programs
	events := []terminal.Event{
		{Type: terminal.EventKey, Key: terminal.KeyUp},
		{Type: terminal.EventMouse, MouseX: 2, MouseY: 3, MouseBtn: terminal.MouseBtnLeft, MouseAction: terminal.MouseActionPress},
		{Type: terminal.EventMouse, MouseX: 4, MouseY: 5, MouseAction: terminal.MouseActionMove},
		{Type: terminal.EventPaste, Text: "a\nb"},
		{Type: terminal.EventFocus, Focused: true},
		{Type: terminal.EventKey, Key: terminal.KeyKP1, Text: "1", Report: terminal.KeyReportFull},
		{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'с', Shifted: 'С', Base: 'c', Modifiers: terminal.ModCtrl | terminal.ModShift, Report: terminal.KeyReportFull},
		{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'a', Shifted: 'A', Text: "A", Modifiers: terminal.ModShift, Report: terminal.KeyReportFull},
		{Type: terminal.EventKey, Key: terminal.KeyEscape},
	}
	for _, step := range []struct{ modes, want string }{
		{"", "\x1b[A" + "a\rb" + "1\x03A" + "\x1b"},
		{"\x1b[?1h\x1b=\x1b[?1000h\x1b[?1006h\x1b[?2004h\x1b[?1004h", "\x1bOA" + "\x1b[<0;3;4M" + "\x1b[200~a\nb\x1b[201~" + "\x1b[I" + "\x1bOq\x03A" + "\x1b"},
		{"\x1b[>1u", "\x1b[A" + "\x1b[<0;3;4M" + "\x1b[200~a\nb\x1b[201~" + "\x1b[I" + "1\x1b[1089;6uA" + "\x1b[27u"}, // the protocol's cursor keys are CSI
		{"\x1b[=31u", "\x1b[A" + "\x1b[<0;3;4M" + "\x1b[200~a\nb\x1b[201~" + "\x1b[I" +
			"\x1b[57400;;49u\x1b[1089:1057:99;6u\x1b[97:65;2;65u" + "\x1b[27u"},
	} {
		f.mu.Lock()
		f.in = nil
		f.mu.Unlock()
		f.write(step.modes)
		for _, ev := range events {
			a.send(&wire.Input{Session: id, Event: ev})
		}
		if got := f.sent(t, len(step.want)); got != step.want {
			t.Errorf("after %q the program was sent %q, want %q", step.modes, got, step.want)
		}
	}
}

// A session takes the size of the client that typed last, and a key no program
// reads types nothing
func TestASessionTakesTheSizeOfTheClientThatTypedLast(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, true), dial(t, path, true)
	id := a.attach(0, 80, 24)
	f := <-programs
	b.send(&wire.Attach{Session: id, Cols: 100, Rows: 30})
	if m := b.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached); m.Cols != 80 || m.Rows != 24 {
		t.Errorf("a client joining at 100x30 finds the session %dx%d", m.Cols, m.Rows)
	}
	b.send(key(id, terminal.KeyLeftShift, 0))
	if l := b.list(); l[0].Cols != 80 || l[0].Rows != 24 {
		t.Errorf("a modifier alone resizes the session to %dx%d", l[0].Cols, l[0].Rows)
	}
	b.send(key(id, terminal.KeyRune, 'x'))
	b.until("the session at 100x30", func(wire.Message) bool { return b.states[id].Cols == 100 && b.states[id].Rows == 30 })
	a.send(&wire.Resize{Session: id, Cols: 90, Rows: 20})
	if l := a.list(); l[0].Cols != 100 || l[0].Rows != 30 {
		t.Errorf("a client that has not typed resizes the session to %dx%d", l[0].Cols, l[0].Rows)
	}
	a.send(key(id, terminal.KeyRune, 'y'))
	a.until("the session at 90x20", func(wire.Message) bool { return a.states[id].Cols == 90 && a.states[id].Rows == 20 })
	f.mu.Lock()
	defer f.mu.Unlock()
	if want := [][2]int{{100, 30}, {90, 20}}; !slices.Equal(f.sizes, want) {
		t.Errorf("the program was given sizes %v, want %v", f.sizes, want)
	}
}

// History is sent as asked: rows numbered as the core numbers them, held from
// the oldest line on, with the lines sent to history they are numbered against
func TestHistoryIsSentAsAsked(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 10, 10)
	f := <-programs
	for i := range 50 {
		f.write("line " + strconv.Itoa(i) + "\r\n")
	}
	for _, c := range []struct {
		row, n, first int
		want          string
	}{{-20, 3, -20, "line 21 line 22 line 23"}, {-45, 6, -41, "line 0 line 1"}, {8, 5, 8, "line 49"}} {
		a.send(&wire.History{Session: id, Row: c.row, N: c.n})
		r := a.until("rows", func(m wire.Message) bool { _, ok := m.(*wire.Rows); return ok }).(*wire.Rows)
		var lines []string
		for y := range r.N() {
			line := ""
			for _, cell := range r.Cells[y*r.Cols : (y+1)*r.Cols] {
				if cell.Rune != 0 {
					line += string(cell.Rune)
				}
			}
			lines = append(lines, line)
		}
		if got := strings.TrimSpace(strings.Join(lines, " ")); r.Row != c.first || r.Lines != 41 || got != c.want {
			t.Errorf("history from %d, %d rows: from %d of %d lines, %q; want from %d of 41, %q", c.row, c.n, r.Row, r.Lines, got, c.first, c.want)
		}
	}
}

// A session's clients are sent its title as it moves, and at its end the rows
// they are owed, then its status, after which it is listed no more
func TestASessionsTitleAndEndAreSent(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, false), dial(t, path, true)
	id := a.attach(0, 80, 24)
	f := <-programs
	first := a.update()
	b.attach(id, 80, 24)
	f.write("\x1b]2;first\x07")
	if m := a.until("a title", func(m wire.Message) bool { _, ok := m.(*wire.Title); return ok }).(*wire.Title); m.Text != "first" {
		t.Errorf("title %q", m.Text)
	}
	if l := a.list(); len(l) != 1 || l[0] != (wire.Session{ID: id, Cols: 80, Rows: 24, Clients: 2, Title: "first"}) {
		t.Errorf("the sessions %+v", l)
	}
	f.write("last words") // owed a while update 1 waits, as the program ends
	f.status = 3
	f.Close()
	ended := func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }
	b.until("its end", ended)
	a.send(&wire.Ack{Session: id, Seq: first.Seq})
	if m := a.until("its end", ended).(*wire.Exited); m.Status != 3 || !strings.Contains(a.text(id), "last words") {
		t.Errorf("status %d, the screen\n%s", m.Status, a.text(id))
	}
	if l := a.list(); len(l) != 0 {
		t.Errorf("an ended session is listed: %+v", l)
	}
}

// A synchronized update holds a session's updates until it closes, or until
// syncMax passes where it does not
func TestASynchronizedUpdateHoldsTheUpdates(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	a.update()
	f.write("\x1b[?2026hone")
	if m := a.next(syncMax / 3); m != nil {
		t.Fatalf("sent %T while a synchronized update is open", m)
	}
	f.write("\x1b[?2026l")
	a.shows(id, "one")
	at := time.Now()
	f.write("\x1b[?2026htwo")
	if a.shows(id, "two"); time.Since(at) < syncMax*2/3 {
		t.Errorf("an update left open held them %v", time.Since(at))
	}
}

// An idle session sends nothing: once a client has drawn what it was sent, a
// program that writes nothing more has it sent nothing more
func TestAnIdleSessionSendsNothing(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	f.write("ready")
	a.shows(id, "ready")
	if m := a.next(300 * time.Millisecond); m != nil {
		t.Errorf("an idle session sent %T", m)
	}
}

// A state that moves with no row is sent: a cursor moved back and a mode set
// reach a client in an update of no rows
func TestAStateAloneIsSent(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	f.write("abc")
	a.shows(id, "abc")
	f.write("\b\x1b[?1h")
	if u := a.update(); u.State.CursorX != 2 || u.State.Modes&core.ModeAppCursor == 0 ||
		slices.ContainsFunc(u.Dirty, func(w uint64) bool { return w != 0 }) {
		t.Errorf("a backspace and a mode set are sent as %+v, rows %b", u.State, u.Dirty)
	}
}

// What a program sets beside its cells is fetched: a link its cells name, on
// the screen and in history's rows, a selection it put and the colors it set
func TestWhatAProgramSetsIsFetched(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 3)
	f := <-programs
	f.write("\x1b]8;;https://example.org/\x1b\\link\x1b]8;;\x1b\\\r\n\x1b]52;c;aGVsbG8=\a\x1b]52;p;d29ybGQ=\a\x1b]4;1;#102030\a")
	a.shows(id, "link")
	fetched := func(kind uint8, n uint32) *wire.Fetched {
		a.send(&wire.Fetch{Session: id, Kind: kind, N: n})
		return a.until("a fetch's answer", func(m wire.Message) bool { _, ok := m.(*wire.Fetched); return ok }).(*wire.Fetched)
	}
	n := a.planes[id][0].Link
	if l := fetched(wire.FetchLink, n); n == 0 || l.Data != "https://example.org/" {
		t.Errorf("the cell at 0, 0 is of link %d, fetched as %+v", n, l)
	}
	s, p, st := fetched(wire.FetchSelection, core.SelClipboard), fetched(wire.FetchSelection, core.SelPrimary), a.states[id]
	if s.Data != "hello" || s.Set != 1 || p.Data != "world" || p.Set != 2 || st.Copies != 2 {
		t.Errorf("the selections are fetched as %+v and %+v, the state having set %d", s, p, st.Copies)
	}
	if c, st := fetched(wire.FetchColors, 0), a.states[id]; len(c.Data) != 258*4 || c.Set != 1 || st.Colors != 1 ||
		binary.LittleEndian.Uint32([]byte(c.Data[4:])) != 1<<24|0x102030 {
		t.Errorf("the colors are fetched as %d bytes, set %d times, the state having %d", len(c.Data), c.Set, st.Colors)
	}
	f.write("\r\n\r\n\r\n")
	a.send(&wire.History{Session: id, Row: -2, N: 1})
	r := a.until("rows", func(m wire.Message) bool { _, ok := m.(*wire.Rows); return ok }).(*wire.Rows)
	if r.N() != 1 || r.Cells[0].Rune != 'l' || r.Extras[0].Link != n || r.Extras[4].Link != 0 {
		t.Errorf("history's line -2 is %d rows, %+v with extras %+v", r.N(), r.Cells, r.Extras)
	}
}

// A client that detaches is sent nothing more, and the session goes on
func TestADetachedSessionGoesOn(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	a.update()
	a.send(&wire.Detach{Session: id})
	f.write("more")
	if l := a.list(); len(l) != 1 || l[0].ID != id || l[0].Clients != 0 {
		t.Errorf("after a detach the sessions are %+v", l)
	}
	if m := a.next(100 * time.Millisecond); m != nil {
		t.Errorf("sent %T after it detached", m)
	}
}

// A shell runs behind the server Run detaches, a client sees its screen, and
// the server ends with its last session
func TestAShellRunsBehindTheServer(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", shortDir(t))
	t.Setenv("SHELL", "/bin/sh")
	if err := Run(config.Default()); err != nil {
		t.Fatal(err)
	}
	a := dial(t, config.Socket(), true)
	id := a.attach(0, 80, 24)
	a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "echo $((6 * 7))\n"}})
	a.shows(id, "42")
	a.send(&wire.Kill{Session: id})
	if m := a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Status != 128+1 {
		t.Errorf("a shell killed ends %d, not hung up", m.Status)
	}
	a.nc.Close()
	for range 1000 {
		if _, err := os.Stat(config.Socket()); errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the server outlived its last session")
}

// Whatever bytes a client sends, the server neither panics nor holds more than a
// frame of them at once
func FuzzAnyBytesFromAClient(f *testing.F) {
	frames := func(ms ...wire.Message) []byte {
		var b []byte
		for _, m := range ms {
			b = wire.Append(b, m)
		}
		return b
	}
	in := func(ev terminal.Event) *wire.Input { return &wire.Input{Session: 1, Event: ev} }
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 20, Rows: 5}, in(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyUp}),
		in(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'a', Shifted: 'A', Text: "A", Modifiers: terminal.ModShift, Report: terminal.KeyReportFull}),
		in(terminal.Event{Type: terminal.EventPaste, Text: "ls\n"}), in(terminal.Event{Type: terminal.EventMouse, MouseBtn: terminal.MouseBtnLeft}),
		in(terminal.Event{Type: terminal.EventFocus}), &wire.Resize{Session: 1, Cols: 30, Rows: 9}, &wire.Ack{Session: 1, Seq: 1},
		&wire.History{Session: 1, Row: -3, N: 9}, &wire.List{}, &wire.Fetch{Session: 1, Kind: wire.FetchLink, N: 1},
		&wire.Fetch{Session: 1, Kind: wire.FetchSelection, N: 9}, &wire.Fetch{Session: 1, Kind: wire.FetchColors},
		&wire.Fetch{Session: 1, Kind: 200}, &wire.Attach{Session: 1, Cols: 3, Rows: 3}, &wire.Detach{Session: 1}, &wire.Kill{Session: 1}))
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 1 << 15, Rows: 1 << 15, Argv: []string{"x"}}, &wire.History{Session: 1, Row: -1 << 30, N: 1 << 15}))
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 9, Rows: 3}, in(terminal.Event{Type: terminal.EventPaste, Text: strings.Repeat("y", 3*readSize/2)}), &wire.List{}))
	f.Add(frames(&wire.Hello{}, &wire.Attached{}, &wire.Hello{}))
	f.Add(append(frames(&wire.Hello{}), 0xff, 0xff, 0xff, 0x00, 1))
	f.Add(append(binary.LittleEndian.AppendUint32(nil, 1), make([]byte, readSize)...)) // a whole frame of type 0, and a full read
	dir := shortDir(f)
	n := 0
	f.Fuzz(func(t *testing.T, b []byte) {
		n++
		ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(dir, strconv.Itoa(n)), Net: "unix"})
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		s := newServer(config.Config{History: 10}, ln)
		s.start, _ = fakes(4)
		cl, err := net.DialUnix("unix", nil, ln.Addr().(*net.UnixAddr))
		if err != nil {
			t.Fatal(err)
		}
		defer cl.Close()
		sc, err := ln.AcceptUnix()
		if err != nil {
			t.Fatal(err)
		}
		wrote := make(chan struct{})
		go func() {
			cl.Write(b)
			cl.CloseWrite()
			close(wrote)
		}()
		go io.Copy(io.Discard, cl)
		c := s.serveConn(sc)
		cl.Close() // b is the engine's again once its write returns
		<-wrote
		if c == nil {
			t.Fatal("the test's own connection is refused")
		}
		s.mu.Lock()
		var ended []chan struct{}
		for _, ss := range s.sessions {
			ss.prog.Close()
			ended = append(ended, ss.done)
		}
		s.mu.Unlock()
		for _, done := range ended {
			<-done
		}
		longest := readSize
		for at := 0; at+4 <= len(b); {
			size := 4 + int(binary.LittleEndian.Uint32(b[at:]))
			if size == 4 || size > 4+wire.MaxFrame {
				break
			}
			longest, at = max(longest, size), at+size
		}
		if c.most > longest {
			t.Errorf("held %d bytes of a client whose longest frame is %d", c.most, longest)
		}
	})
}
