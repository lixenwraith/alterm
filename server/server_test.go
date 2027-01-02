//go:build linux || freebsd

package server

import (
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"
	"weak"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"golang.org/x/sys/unix"
)

// The test binary is the server Run detaches, as `alterm -server` is
func TestMain(m *testing.M) {
	if len(os.Args) >= 2 && os.Args[1] == "-server" {
		if err := Run(config.Default(), os.Args[2:]...); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	state, err := os.MkdirTemp("", "alterm-state") // what a server a test starts keeps is no user's
	if err != nil {
		panic(err)
	}
	os.Setenv("XDG_STATE_HOME", state)
	status := m.Run()
	os.RemoveAll(state)
	os.RemoveAll(builds.dir)
	os.Exit(status)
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
func serve(t testing.TB, cfg config.Config, start func(uint32, uint32, []string, string, int, int) (program, error), set ...func(*server)) string {
	t.Helper()
	path := filepath.Join(shortDir(t), "alterm", "server.sock")
	ln, lock, err := listen(path)
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(cfg, ln, lock)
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
	dir    string // it was started in
	out    chan []byte
	ended  chan struct{}
	end    sync.Once
	status int

	mu    sync.Mutex
	in    []byte
	sizes [][2]int
	state pty.State
	job   func() (name, dir string, again time.Duration) // where set, what the kernel says of its foreground
	args  []string                                       // and that program's arguments
	group atomic.Int32                                   // and the process group in it
	gone  sync.Map                                       // those that ended
	edits atomic.Bool                                    // its line editor reads
	// where set, whether all the program wrote was read
	settled func() bool
	input   atomic.Uint32 // how its terminal takes what is typed, a pty.Input
}

// fakes is a start that hands each session's fake program out on the channel,
// refusing past max
func fakes(max int) (func(uint32, uint32, []string, string, int, int) (program, error), chan *fake) {
	ch := make(chan *fake, max)
	return func(_, _ uint32, _ []string, dir string, _, _ int) (program, error) {
		f := &fake{dir: dir, state: pty.State{Terminal: -1}, out: make(chan []byte), ended: make(chan struct{})}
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

// No test holds a fake, nor hands one on
func (f *fake) Hold()            {}
func (f *fake) Release()         {}
func (f *fake) State() pty.State { return f.state }
func (f *fake) Input() pty.Input { return pty.Input(f.input.Load()) }
func (f *fake) Turned() bool     { return true }

func (f *fake) Settled() bool {
	f.mu.Lock()
	settled := f.settled
	f.mu.Unlock()
	return settled == nil || settled()
}

func (f *fake) Foreground() (name, dir string, group int, again time.Duration) {
	f.mu.Lock()
	job := f.job
	f.mu.Unlock()
	if job != nil {
		name, dir, again = job()
	}
	return name, dir, f.Group(), again
}

func (f *fake) Begun() string { return "" }

func (f *fake) Arguments() (string, []string) {
	name, _, _, _ := f.Foreground()
	f.mu.Lock()
	defer f.mu.Unlock()
	return name, f.args
}

func (f *fake) Group() int { return int(f.group.Load()) }

func (f *fake) Lives(group int) bool {
	_, ended := f.gone.Load(group)
	return !ended
}

// Above has each group begun by the one numbered next below it
func (f *fake) Above(group int, of []int) (int, bool) {
	for ; group > 0; group-- {
		if slices.Contains(of, group) {
			return group, true
		}
	}
	return 0, true
}

func (f *fake) Reader() (string, []string) {
	if !f.edits.Load() {
		return "", nil
	}
	return f.Arguments()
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
	idles   func(n int) int      // where set, a wait now and then, and a number below n: it reads late and writes in pieces
	drawn   func(u *wire.Update) // where set, called behind each update's Ack
	buf     []byte
	eof     bool
	screens map[uint32][]core.Cell
	planes  map[uint32][]core.Extra
	states  map[uint32]core.State
	tree    wire.Tree // what it was told of that, by Tree.Apply
	hellos  int       // those told it
	colored int       // the updates that told a cursor's color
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
	b := wire.Append(nil, m)
	for c.idles != nil && len(b) > 1 {
		n := 1 + c.idles(len(b))
		if _, err := c.nc.Write(b[:min(n, len(b)-1)]); err != nil {
			c.t.Fatal(err)
		}
		b = b[min(n, len(b)-1):]
	}
	if _, err := c.nc.Write(b); err != nil {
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
			case *wire.Tree:
				m.Apply(&c.tree)
			case *wire.Hello:
				c.hellos++
			case *wire.Attached: // whose updates tell the cursor's color and an editor's lines from none on
				st := c.states[m.Session]
				st.CursorColor, st.Edits = 0, 0
				c.states[m.Session] = st
			}
			c.buf = append(c.buf[:0], rest...)
			return m
		}
		b := make([]byte, 64<<10)
		if c.idles != nil {
			b = b[:1+c.idles(len(b))]
		}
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
	if u.Recolored {
		c.colored++
	} else {
		u.State.CursorColor = c.states[u.Session].CursorColor
	}
	if !u.Edited {
		u.State.Edits = c.states[u.Session].Edits
	}
	c.states[u.Session] = u.State
	if c.acks {
		c.send(&wire.Ack{Session: u.Session, Seq: u.Seq})
	}
	if c.drawn != nil {
		c.drawn(u)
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

// within fails t of what unless holds comes to within five seconds
func within(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); !holds(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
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

// A client that starts a session has given it its size by the answer: one that types there while
// the answer waits, as the first reads nothing, is not undone as that goes
func TestAStartedSessionHasItsSizeAheadOfItsClientsAnswer(t *testing.T) {
	start, programs := fakes(2)
	var s *server
	path := serve(t, config.Default(), start, func(is *server) { s = is })
	a, b := dial(t, path, true), dial(t, path, true)
	large := a.attach(0, 1000, 400)
	f := <-programs
	a.update()
	f.write("\x1b[31m" + strings.Repeat("x", 400*1000))
	if _, err := io.ReadFull(a.nc, make([]byte, 1)); err != nil { // the update has begun, and is more than the socket holds
		t.Fatal(err)
	}
	b.send(&wire.Watch{})
	a.send(&wire.Attach{Cols: 80, Rows: 24, Place: wire.Place{Side: wire.SideRight, To: large}})
	b.until("the pane started", func(m wire.Message) bool { return len(b.tree.Panes) == 2 })
	id := b.tree.Panes[1].ID
	b.attach(id, 100, 30)
	b.send(key(id, terminal.KeyRune, 'x'))
	b.until("the session at 100x30", func(wire.Message) bool { return b.states[id].Cols == 100 && b.states[id].Rows == 30 })
	go io.Copy(io.Discard, a.nc)
	a.send(&wire.Detach{Session: large}) // read once the attach is done
	for s.session(large).entry().Clients != 0 {
		time.Sleep(time.Millisecond)
	}
	if l := b.list(); l[1].Cols != 100 || l[1].Rows != 30 {
		t.Errorf("the session is %dx%d once its first client is answered, where another typed at 100x30", l[1].Cols, l[1].Rows)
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

// A title is its program's: with another in front it is that one's own, or else that of the nearest above it that set
// one, it goes with its program, and it is there again with one that was stopped meanwhile
func TestATitleGoesWithTheProgramThatSetIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ss, f := alone(t)
		front := func(group int) { f.group.Store(int32(group)); f.write("\r") }
		sets := func(title string) { f.write("\x1b]2;" + title + "\a") }
		// The fake's shell is group 10, and each group is begun by the one numbered below it
		for _, s := range []struct {
			what string
			does func()
			want string
		}{
			{"a shell that sets none", func() { front(10) }, ""},
			{"an ssh, whose far shell sets one", func() { front(20); sets("me@far: ~") }, "me@far: ~"},
			{"it is stopped", func() { front(10) }, ""},
			{"it goes on", func() { front(20) }, "me@far: ~"},
			{"it ended", func() { f.gone.Store(20, true); front(10) }, ""},
			{"the shell sets one", func() { sets("here") }, "here"},
			{"a program that sets none", func() { front(30) }, "here"},
			{"a shell in that sets one", func() { front(31); sets("inner") }, "inner"},
			{"a program under that sets none", func() { front(32) }, "inner"},
			{"both ended", func() { f.gone.Store(31, true); f.gone.Store(32, true); front(10) }, "here"},
			{"an editor that sets one", func() { front(40); sets("file") }, "file"},
			{"it ended, and what it keeps for its shell is nothing here", func() { f.write("\x1b[23t"); f.gone.Store(40, true); front(10) }, "here"},
			{"the shell takes its own back", func() { sets("") }, ""},
			{"a program whose title came as it ended", func() { front(50); sets("late"); f.gone.Store(50, true); front(10) }, ""},
		} {
			s.does()
			time.Sleep(2 * lookNext)
			synctest.Wait()
			if ss.title != s.want || ss.pane.Title != s.want {
				t.Errorf("%s: the title is %q, and the tree tells of %q; want %q", s.what, ss.title, ss.pane.Title, s.want)
			}
		}
		if len(ss.titles) != 1 {
			t.Errorf("titles are kept of %+v, though all but the shell ended", ss.titles)
		}
		f.Close()
	})
}

// A selection a program sets as it ends is fetched by each of its clients, which ask
// as alterm's does: once an update past their first counts it, behind its Ack
func TestASelectionSetAsAProgramEndsIsFetched(t *testing.T) {
	path := serve(t, config.Default(), nil)
	a, b := dial(t, path, true), dial(t, path, true)
	copied := func(c *client, id uint32) string {
		answers := ""
		c.until("its end", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Update:
				if m.Seq > 1 && m.State.Copies == 1 && answers == "" {
					answers = "asked, and answered "
					c.send(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: core.SelClipboard})
				}
			case *wire.Fetched:
				answers += m.Data
			case *wire.Error:
				answers += m.Text
			}
			_, ended := m.(*wire.Exited)
			return ended
		})
		return answers
	}
	for i := range 200 {
		text := "selection " + strconv.Itoa(i)
		set, want := `printf '\033]52;c;`+base64.StdEncoding.EncodeToString([]byte(text))+`\a'`, "asked, and answered "+text
		if got := copied(a, a.attach(0, 20, 5, "sh", "-c", set)); got != want {
			t.Fatalf("run %d: its one client %s, want it %s", i, got, want)
		}
		id := a.attach(0, 20, 5, "sh", "-c", "read x; "+set)
		b.attach(id, 20, 5)
		a.send(key(id, terminal.KeyEnter, 0))
		if one, other := copied(a, id), copied(b, id); one != want || other != want {
			t.Fatalf("run %d: of two clients one %s, and the other %s; want both %s", i, one, other, want)
		}
	}
}

// A client that starts a session is sent it as it was before its program's first
// byte, though that comes before the client is sent anything: whatever the program
// does is news, and not of before the client attached
func TestAClientsFirstUpdateIsOfBeforeItsProgram(t *testing.T) {
	start, programs := fakes(2)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	a.attach(0, 500, 200)
	for <-programs; len(a.buf) == 0; { // its first update is on its way, more than a socket holds
		b := make([]byte, 1)
		n, err := a.nc.Read(b)
		if err != nil {
			t.Fatal(err)
		}
		a.buf = append(a.buf, b[:n]...)
	}
	a.send(&wire.Attach{Cols: 20, Rows: 5})
	(<-programs).write("\x1b]52;c;aGVsbG8=\ax")
	for i, text := range []string{"", "x"} {
		a.until("an update of the second session", func(m wire.Message) bool {
			u, ok := m.(*wire.Update)
			return ok && u.Session == 2
		})
		if n := a.states[2].Copies; int(n) != i || a.text(2) != text {
			t.Fatalf("update %d counts %d selections set and shows %q, want %d and %q", i+1, n, a.text(2), i, text)
		}
	}
}

// A client told of a selection is sent its program's end once it acknowledged two
// updates more, and two past an answer it was sent; until then the session that
// ended answers it: u an update, f a selection fetched, r history's rows, x the end
func TestAnEndWaitsWhileItsClientMayAsk(t *testing.T) {
	for _, c := range []struct {
		asks map[int]wire.Message // what the client asks ahead of its n-th Ack since it was told
		want string
	}{
		{nil, "uuux"},
		{map[int]wire.Message{2: &wire.History{Session: 1, N: 1}, 3: &wire.Fetch{Session: 1, Kind: wire.FetchSelection}}, "uurufux"},
	} {
		start, programs := fakes(1)
		path := serve(t, config.Default(), start)
		a := dial(t, path, false)
		id := a.attach(0, 20, 5)
		f, first := <-programs, a.update().Seq
		f.write("\x1b]52;c;aGVsbG8=\a") // with the first update in flight
		f.Close()
		a.send(&wire.Ack{Session: id, Seq: first})
		got, told := "", 0
		a.until("its end", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Update:
				got += "u"
				if told++; c.asks[told] != nil {
					a.send(c.asks[told])
				}
				a.send(&wire.Ack{Session: id, Seq: m.Seq})
			case *wire.Fetched:
				if got += "f"; m.Data != "hello" {
					t.Errorf("the selection is fetched as %q", m.Data)
				}
			case *wire.Rows:
				got += "r"
			case *wire.Exited:
				got += "x"
				return true
			default:
				t.Errorf("sent %+v", m)
			}
			return false
		})
		if got != c.want {
			t.Errorf("asking %v the client is sent %s, want %s", c.asks, got, c.want)
		}
	}
}

// A session is kept past its program's end for the server's grace at most, whether a
// client draws nothing or reads nothing, who is then told of the end, and for none
// that left or was told, though it set a selection, which no client reads the tree to fetch;
// no goroutine and no descriptor of the session's is left
func TestNoClientKeepsAnEndedSessionPastItsGrace(t *testing.T) {
	held := func() (goroutines, descriptors int) {
		for fd := range 1024 {
			if _, err := unix.FcntlInt(uintptr(fd), unix.F_GETFD, 0); err == nil {
				descriptors++
			}
		}
		return runtime.NumGoroutine(), descriptors
	}
	told := func(a *client) {
		a.t.Helper()
		if m := a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Status != 3 {
			a.t.Errorf("the end is told as %d, want 3", m.Status)
		}
	}
	first, err := startProgram(1, 0, []string{"true"}, "/", 20, 5) // what every later program shares starts with it
	if err != nil {
		t.Fatal(err)
	}
	first.Wait()
	first.Close()
	const short, never = 50 * time.Millisecond, time.Hour
	for _, c := range []struct {
		name       string
		cols, rows int
		grace      time.Duration
		does       func(*client) // before the session is let go
		then       func(*client)
	}{
		{"drawing nothing", 20, 5, short, nil, told},
		{"reading nothing", 500, 200, short, nil, told}, // its first update is more than a socket holds
		{"leaving", 20, 5, never, func(a *client) { a.send(&wire.Detach{Session: 1}) }, nil},
		{"told", 20, 5, never, func(a *client) { a.acks = true; told(a) }, nil},
	} {
		goroutines, descriptors := held()
		t.Run(c.name, func(t *testing.T) {
			var s *server
			path := serve(t, config.Default(), nil, func(made *server) { s, made.grace = made, c.grace })
			a := dial(t, path, false)
			a.send(&wire.Attach{Cols: c.cols, Rows: c.rows, Argv: []string{"sh", "-c", "sleep 0.1; printf 'x\\033]52;c;eA==\\a'; exit 3"}})
			var kept weak.Pointer[session]
			within(t, "no session is made", func() bool {
				kept = weak.Make(s.session(1))
				return kept.Value() != nil
			})
			if c.does != nil {
				c.does(a)
			}
			within(t, "the session that ended is held", func() bool {
				runtime.GC()
				return kept.Value() == nil
			})
			if c.then != nil {
				c.then(a)
			}
		})
		within(t, "a goroutine or a descriptor is left", func() bool {
			g, d := held()
			return g <= goroutines && d <= descriptors
		})
	}
}

// A look that is under way as the program ends, and is told to wait, asks for no other: that would hold
// the session for as long
func TestALookAsAProgramEndsIsTheLast(t *testing.T) {
	start, programs := fakes(1)
	var s *server
	a := dial(t, serve(t, config.Default(), start, func(made *server) { s = made }), true)
	a.attach(0, 20, 5)
	kept := weak.Make(s.session(1))
	func() {
		f, looks, ended := <-programs, make(chan struct{}, 9), make(chan struct{})
		f.job = func() (string, string, time.Duration) {
			looks <- struct{}{}
			<-ended
			return "", "", time.Hour
		}
		f.write("x")
		<-looks
		f.Close()
		a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok })
		close(ended)
	}()
	within(t, "the session that ended is held", func() bool {
		runtime.GC()
		return kept.Value() == nil
	})
}

// alone is a session with no client, on a server with no socket, and the fake it runs
func alone(t *testing.T) (*session, *fake) {
	t.Helper()
	start, programs := fakes(1)
	s := newServer(config.Config{History: 10}, nil, nil)
	s.start = start
	ss, err := s.open(&wire.Attach{Cols: 20, Rows: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ss.run()
	return ss, <-programs
}

// The kernel is asked of a session soon after it writes, once a second while it writes on and
// once behind its last byte, and never while it rests; and again where it is told to wait
func TestASessionIsLookedAtOnlyAsItWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, f := alone(t)
		var began time.Time
		var asked []time.Duration
		wait := time.Duration(0)
		f.job = func() (string, string, time.Duration) {
			again := wait
			asked, wait = append(asked, time.Since(began)), 0
			return "", "", again
		}
		for _, c := range []struct {
			writes int // 10 ms apart
			wait   time.Duration
			want   []time.Duration
		}{
			{0, 0, nil},
			{1, 0, []time.Duration{lookSoon}},
			{250, 0, []time.Duration{lookSoon, lookSoon + lookNext, lookSoon + 2*lookNext, lookSoon + 3*lookNext}},
			{1, 4 * time.Second, []time.Duration{lookSoon, lookSoon + 4*time.Second}},
		} {
			began, asked, wait = time.Now(), nil, c.wait
			for range c.writes {
				f.write("x")
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(time.Hour)
			if synctest.Wait(); !slices.Equal(asked, c.want) {
				t.Errorf("a session that writes %d times in an hour is asked of after %v, want %v", c.writes, asked, c.want)
			}
		}
		f.Close()
	})
}

// Where a prompt was marked last and what is typed is shown by the line, a password may be read next: the
// session is looked at 100 ms behind what is written, however lately it was, and once more with nothing
// written since, so that who hides what is typed behind its last byte is told of. A program that reads each
// key is looked at as any other
func TestAPromptWithNoEditorIsLookedAtSoon(t *testing.T) {
	for how, want := range map[pty.Input][]time.Duration{pty.InputLine: {100, 200, 350}, pty.InputRaw: {100, 1100}} {
		synctest.Test(t, func(t *testing.T) {
			ss, f := alone(t)
			var asked []time.Duration
			hides := func() bool {
				ss.mu.Lock()
				defer ss.mu.Unlock()
				return ss.state.Modes&wire.ModeNoEcho != 0
			}
			f.input.Store(uint32(how))
			f.write("\x1b]133;A\a$ \x1b]133;B\a")
			time.Sleep(time.Hour)
			began := time.Now()
			f.mu.Lock()
			f.job = func() (string, string, time.Duration) {
				asked = append(asked, time.Since(began)/time.Millisecond)
				return "", "", 0
			}
			f.mu.Unlock()
			f.write("x")
			time.Sleep(250 * time.Millisecond)
			f.write("y")
			time.Sleep(10 * time.Millisecond)
			if how == pty.InputLine {
				f.input.Store(uint32(pty.InputHidden))
			}
			time.Sleep(90 * time.Millisecond)
			if synctest.Wait(); hides() != (how == pty.InputLine) {
				t.Errorf("%d: 100 ms behind the last byte a session is told of with no echo: %v", how, hides())
			}
			f.input.Store(uint32(how))
			time.Sleep(time.Hour)
			if synctest.Wait(); !slices.Equal(asked, want) || how == pty.InputLine && !hides() {
				t.Errorf("%d: a session is asked of after %v ms, want %v", how, asked, want)
			}
			f.Close()
		})
	}
}

// The memory of the lines that sessions let go of is handed back once, soon after one that let go of
// shedMost comes to rest or ends with no client left to it, and never while all rest
func TestMemoryIsHandedBackAsASessionComesToRest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start, programs := fakes(5)
		s, times := newServer(config.Config{History: 2 * shedMost}, nil, nil), new(atomic.Int32)
		s.start, s.collect = start, func() { times.Add(1) }
		none := func(while string) {
			t.Helper()
			if synctest.Wait(); times.Load() != 0 {
				t.Errorf("handed back while %s", while)
			}
		}
		lines := func(f *fake, n int) {
			for ; n > 0; n -= 1 << 10 {
				f.write(strings.Repeat("x\r\n", min(n, 1<<10)))
			}
		}
		open := func(n int) (*session, *fake) { // one that holds n lines
			ss, err := s.open(&wire.Attach{Cols: 20, Rows: 5}, nil)
			if err != nil {
				t.Fatal(err)
			}
			ss.run()
			f := <-programs
			t.Cleanup(func() { f.Close() })
			lines(f, n+4)
			return ss, f
		}
		size := func(ss *session, cols, rows int) {
			ss.mu.Lock()
			ss.fit(&view{cols: cols, rows: rows})
			ss.mu.Unlock()
		}
		join := func(ss *session) *view {
			v, _, _ := ss.join(s.newConn(nil), &wire.Attach{Cols: 20, Rows: 5}, false)
			return v
		}
		ss, f := open(2 * shedMost)
		clears := func(n int) {
			for range n / 4 {
				lines(f, 4)
				f.write("\x1b[3J")
			}
		}
		for _, c := range []struct {
			what string
			does func()
			want int32
		}{
			{"its history is full", func() {}, 0},
			{"one line fewer than counts goes at the far end", func() { lines(f, shedMost-1) }, 0},
			{"one more does", func() { lines(f, 1) }, 1},
			{"it is cleared", func() { f.write("\x1b[3J") }, 1},
			{"it is cleared with nothing there", func() { f.write("\x1b[3J") }, 0},
			{"a few lines are, over and over", func() { clears(shedMost / 2) }, 0},
			{"they come to as many", func() { clears(shedMost / 2) }, 1},
			{"its screen is made shorter, then taller", func() {
				lines(f, shedMost)
				for range shedMost {
					size(ss, 20, 3)
					size(ss, 20, 5)
				}
			}, 0},
			{"it is cleared, and writes on for a minute", func() {
				for range 600 {
					f.write("y\x1b[3J")
					time.Sleep(time.Second / 10)
					none("it writes")
				}
			}, 1},
			{"it is made wider, which joins its rows", func() {
				for range 2*shedMost/3 - 4 {
					f.write(strings.Repeat("a line of three rows ", 2) + "\r\n")
				}
				size(ss, 60, 5)
				f.write("y")
			}, 0},
			{"a client leaves it", func() {
				v := join(ss)
				lines(f, shedMost)
				ss.drop(v)
			}, 0},
			{"another is cleared as it is", func() {
				_, g := open(shedMost)
				f.write("\x1b[3J")
				g.write("\x1b[3J")
			}, 1},
			{"it ends with few lines", func() { f.Close() }, 0},
			{"one ends that no client shows", func() {
				_, g := open(shedMost)
				g.Close()
			}, 1},
			{"one ends that a client shows", func() {
				ss, g := open(shedMost)
				v := join(ss)
				g.Close()
				time.Sleep(s.grace / 2)
				none("a client is to be told of the end")
				ss.drop(v)
			}, 1},
			{"one ends whose selection a client may fetch", func() {
				c := s.newConn(nil)
				c.watches, s.conns[c] = true, true
				_, g := open(shedMost)
				g.write("\x1b]52;c;aGVsbG8=\a")
				g.Close()
				time.Sleep(s.grace)
				none("it may")
			}, 1},
		} {
			times.Store(0)
			c.does()
			time.Sleep(24 * time.Hour)
			synctest.Wait()
			if got := times.Load(); got != c.want {
				t.Errorf("%s: the memory is handed back %d times in a day, want %d", c.what, got, c.want)
			}
		}
	})
}

// The tree tells of a session what the kernel, its program and its output say: a name and a
// title as a line holds them, what is not told as it was, and that it wrote or rang with no
// client attached, until one is
func TestWhatTheTreeTellsOfASession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ss, f := alone(t)
		c, name, dir := ss.srv.newConn(nil), "", ""
		var v *view
		attach := func() { v, _, _ = ss.join(c, &wire.Attach{Cols: 20, Rows: 5}, false) }
		f.job = func() (string, string, time.Duration) { return name, dir, 0 }
		this, _ := os.Hostname()
		tells := func(group int, uri string) {
			f.group.Store(int32(group))
			f.write("\x1b]7;" + uri + "\a")
		}
		want := ss.pane
		for _, s := range []struct {
			what string
			does func()
			tell func(p *wire.Pane)
		}{
			{"it rests", func() {}, func(*wire.Pane) {}},
			{"it writes", func() { f.write("x") }, func(p *wire.Pane) { p.Wrote = true }},
			{"a program", func() { name, dir = "v\x1bi\xffm", "/a\nb"; f.write("\r") }, func(p *wire.Pane) { p.Program, p.Dir = "vim", "/a\nb" }},
			{"it is not told", func() { name, dir = "", ""; f.write("\r") }, func(p *wire.Pane) {}},
			{"a shell on another machine says where it is", func() { dir = "/home"; tells(7, "file://far.lan/a%20b%zz%C3%A9") }, func(p *wire.Pane) { p.Dir, p.Host = "/a b%zzé", "far.lan" }},
			{"the program that brought it is not in front", func() { f.group.Store(5); f.write("\r") }, func(p *wire.Pane) { p.Dir, p.Host = "/home", "" }},
			{"it is again", func() { f.group.Store(7); f.write("\r") }, func(p *wire.Pane) { p.Dir, p.Host = "/a b%zzé", "far.lan" }},
			{"and the kernel does not tell", func() { dir = ""; f.write("\r") }, func(p *wire.Pane) {}},
			{"it ends then", func() { f.group.Store(5); f.write("\r") }, func(p *wire.Pane) { p.Dir, p.Host = "/home", "" }},
			{"a shell here says where it is, as the kernel does", func() { dir = "/tmp"; tells(5, "file://"+this+"/other") }, func(p *wire.Pane) { p.Dir = "/tmp" }},
			{"the kernel does not tell, and the shell does", func() { dir = ""; tells(5, "file://localhost/other") }, func(p *wire.Pane) { p.Dir = "/other" }},
			{"a shell with no machine to its word", func() { tells(5, "file:///more") }, func(p *wire.Pane) { p.Dir = "/more" }},
			{"what tells no directory", func() {
				tells(5, "file://far")
				tells(5, "http://far/a")
				tells(5, "file://far/a%00b")
				tells(5, "file://far/"+strings.Repeat("d", wire.MaxDir))
			},
				func(p *wire.Pane) {}},
			{"a machine of no name a line holds", func() { tells(5, "file://\u0085/a") }, func(p *wire.Pane) { p.Dir, p.Host = "/a", "?" }},
			{"the word taken back", func() { tells(5, "") }, func(p *wire.Pane) { p.Dir, p.Host = "/more", "" }},
			{"a directory too long to tell", func() { dir = strings.Repeat("/d", wire.MaxDir/2+1); f.write("\r") }, func(p *wire.Pane) {}},
			{"a title", func() { f.write("\x1b]2;" + strings.Repeat("a", wire.MaxName-1) + "éb\a") }, func(p *wire.Pane) { p.Title = strings.Repeat("a", wire.MaxName-1) }},
			{"a client attaches", attach, func(p *wire.Pane) { p.Wrote = false }},
			{"it writes and rings then", func() { f.write("y\a") }, func(p *wire.Pane) {}},
			{"it changes no row with none attached", func() { ss.drop(v); f.write("\x1b[5 q\x1b[2;2H") }, func(p *wire.Pane) {}},
			{"it rings", func() { f.write("\a") }, func(p *wire.Pane) { p.Rang = true }},
			{"it sets a selection", func() { f.write("\x1b]52;c;aGVsbG8=\a") }, func(p *wire.Pane) { p.Copies = 1 }},
			{"a client attaches as the kernel is asked", func() {
				f.job = func() (string, string, time.Duration) { attach(); return "", "", 0 }
				f.write("z")
			}, func(p *wire.Pane) { p.Rang = false }},
			{"it was killed, and goes on", func() {
				f.job = func() (string, string, time.Duration) { return "other", "/", 0 }
				delete(ss.srv.sessions, ss.id)
				f.write("a")
			}, func(p *wire.Pane) {}},
		} {
			before := ss.rev
			s.does()
			time.Sleep(2 * lookNext)
			synctest.Wait()
			was := want
			if s.tell(&want); ss.pane != want {
				t.Fatalf("%s: the tree tells\n%+v, want\n%+v", s.what, ss.pane, want)
			}
			if told := ss.rev != before; told != (want != was) {
				t.Errorf("%s: told of anew: %v", s.what, told)
			}
		}
		f.Close()
	})
	start, _ := fakes(1)
	s := newServer(config.Config{History: 10}, nil, nil)
	s.start = start
	if ss, err := s.open(&wire.Attach{Dir: strings.Repeat("/d", wire.MaxDir/2+1), Argv: []string{"/bin/a\x1bb"}}, nil); err != nil || ss.pane != (wire.Pane{ID: 1, Program: "ab", Command: wire.Command{Status: -1}}) {
		t.Errorf("one started in a directory too long to tell is told of as %+v, %v", ss.pane, err)
	}
}

// A command is timed from the read that brings its C to the one that brings the D, or a prompt in
// a D's place, and the last one begun is told alone: of two in a read that runs or took none. A D
// that ends no command changes nothing, and a client that asks is told all as it is then, where
// the tree tells it a second after it was looked at last
func TestACommandIsTimedByItsMarks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const a, b, c = "\x1b]133;A\a", "\x1b]133;B\a", "\x1b]133;C\a"
		ss, f := alone(t)
		f.job = func() (string, string, time.Duration) { return "sh", "/", 0 }
		at := func(ago time.Duration) int64 { return time.Now().Add(-ago).UnixNano() }
		var began int64
		for _, s := range []struct {
			in   string
			then time.Duration // how long nothing comes behind it
			want wire.Command  // Began apart, 1 for as it was fed
		}{
			{a + "$ " + b, time.Second, wire.Command{Mark: core.MarkLine, Status: -1}},
			{"ls\r\n" + c, 3 * time.Second, wire.Command{Mark: core.MarkOutput, Status: -1, Began: 1}},
			{"out\r\n", 2 * time.Millisecond, wire.Command{Mark: core.MarkOutput, Status: -1}},
			{"\x1b]133;D;3\a" + a + "$ " + b, time.Hour, wire.Command{Mark: core.MarkLine, Status: 3, Took: int64(3*time.Second + 2*time.Millisecond)}},
			{"\r\n\x1b]133;D;130\a" + a + b, time.Second, wire.Command{Mark: core.MarkLine, Status: 3, Took: int64(3*time.Second + 2*time.Millisecond)}},
			{c + "\x1b]133;D;1\a" + a, time.Second, wire.Command{Mark: core.MarkPrompt, Status: 1, Began: 1}},
			{c + "\x1b]133;D;0\a" + a + b + c, time.Minute, wire.Command{Mark: core.MarkOutput, Status: -1, Began: 1}},
			{a, time.Second, wire.Command{Mark: core.MarkPrompt, Status: -1, Took: int64(time.Minute)}},
		} {
			f.write(s.in)
			if s.want.Began > 0 {
				began = at(0)
			}
			s.want.Began = began
			if got := ss.asked().Pane; got.Command != s.want || got.Program != "sh" || got.ID != 1 {
				t.Errorf("%q: who asks is told %+v, want %+v", s.in, got, s.want)
			}
			if time.Sleep(s.then); s.then >= time.Second {
				if synctest.Wait(); ss.pane.Command != s.want {
					t.Errorf("%q: the tree tells %+v, want %+v", s.in, ss.pane.Command, s.want)
				}
			}
		}
		f.write(c)
		time.Sleep(lookSoon)
		synctest.Wait()
		f.write("\x1b]133;D;9\a") // as the tree has been told just now
		if tree, asks := ss.pane.Status, ss.asked().Status; tree != -1 || asks != 9 {
			t.Errorf("right behind a D the tree has the status %d, and who asks is told %d", tree, asks)
		}
		writes := c + "\x1b]133;D;7\a" // still in the terminal as a client asks
		f.settled = func() bool {
			if writes != "" {
				f.write(writes)
				writes = ""
				return false
			}
			return true
		}
		if got := ss.asked().Status; got != 7 {
			t.Errorf("who asks ahead of what the program wrote before is told the status %d", got)
		}
		began, f.settled = at(0), func() bool { return false }
		if ss.asked(); at(0)-began != int64(feedMost) {
			t.Errorf("a program that writes on holds an answer %v", time.Duration(at(0)-began))
		}
		f.Close()
	})
}

// A machine is this one by its name whole or as far as the first dot of either, and by none
func TestAShellsMachineIsThisOneOrAnother(t *testing.T) {
	for _, c := range []struct {
		host, name string
		same       bool
	}{{"", "box", true}, {"localhost", "box", true}, {"BOX", "box", true}, {"box", "box.lan", true}, {"box.lan", "box", true}, {"box.lan", "box.home", false},
		{"other", "box", false}, {"boxes", "box", false}, {"box.lan", "box.lan", true}} {
		if got := sameHost(c.host, c.name); got != c.same {
			t.Errorf("%q is %q: %v", c.host, c.name, got)
		}
	}
}

// A session's program is told its session's number, and one it starts too; and one that a key
// started the number of the session that was pressed over
func TestAProgramKnowsItsSession(t *testing.T) {
	t.Setenv("ALTERM_SESSION", "77") // the server's own, one started in another alterm
	t.Setenv("ALTERM_OVER", "78")
	a := dial(t, serve(t, config.Default(), nil), true)
	for _, over := range []uint32{0, 1, 1 << 31} {
		a.send(&wire.Attach{Cols: 60, Rows: 5, Over: over, Argv: []string{"sh", "-c", `echo "in $ALTERM_SESSION over ${ALTERM_OVER:-0}, $(env | grep -c '^ALTERM_[^T]')"; read x`}})
		id := a.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
		a.shows(id, fmt.Sprintf("in %d over %d, %d", id, over, 1+min(over, 1)))
	}
}

// answered is what the program is sent past n bytes once a write of in is read, and what a client
// that asks behind it was sent before; as many bytes of it as want at least
func (f *fake) answered(t *testing.T, in, want string) {
	t.Helper()
	f.mu.Lock()
	n := len(f.in)
	f.mu.Unlock()
	f.write(in)
	if got := f.sent(t, n+len(want))[n:]; got != want {
		t.Errorf("%q is answered %q, want %q", in, got, want)
	}
}

// A program that asks for a color it did not set is told the one that the client which typed last
// draws in: the settings' as long as no client said, and the terminal's own where one says that it
// knows none. A client that leaves is the last yet, till another types.
func TestAColorAskedForIsTheClientsThatTypedLast(t *testing.T) {
	cfg := config.Default()
	cfg.Colors.Background, cfg.Colors.Palette[1] = color.RGB{R: 0xfd, G: 0xf6, B: 0xe3}, color.RGB{R: 1}
	start, programs := fakes(2)
	path := serve(t, cfg, start)
	a, b := dial(t, path, true), dial(t, path, true)
	id := a.attach(0, 20, 5)
	f := <-programs
	const asks = "\x1b]11;?\a\x1b]4;1;?\a"
	says := func(ground, red string) string { return "\x1b]11;rgb:" + ground + "\a\x1b]4;1;rgb:" + red + "\a" }
	const xterms = "cdcd/0000/0000"
	f.answered(t, asks, says("fdfd/f6f6/e3e3", "0101/0000/0000"))
	tells := func(c *client, colors []uint32) {
		c.send(&wire.Colors{Colors: colors})
		c.list() // it is taken by then
	}
	tells(a, []uint32{257: 1<<24 | 0x102030})
	f.answered(t, asks, says("1010/2020/3030", xterms))
	tells(b, []uint32{1: 1<<24 | 0x040506, 257: 1<<24 | 0x070809})
	b.attach(id, 20, 5)
	f.answered(t, asks, says("1010/2020/3030", xterms))
	types := func(c *client) {
		c.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}})
		c.list()
		within(t, "nothing is typed", func() bool { f.mu.Lock(); defer f.mu.Unlock(); return f.in[len(f.in)-1] == 'x' })
	}
	types(b)
	f.answered(t, asks, says("0707/0808/0909", "0404/0505/0606"))
	b.nc.Close()
	within(t, "the client is there yet", func() bool { return a.list()[0].Clients == 1 })
	f.answered(t, asks, says("0707/0808/0909", "0404/0505/0606"))
	types(a)
	f.answered(t, asks, says("1010/2020/3030", xterms))
	tells(a, nil)
	_, ground := terminal.CellColors(core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})
	f.answered(t, asks, says(fmt.Sprintf("%02[1]x%02[1]x/%02[2]x%02[2]x/%02[3]x%02[3]x", ground.R, ground.G, ground.B), xterms))
	f.answered(t, "\x1b]11;#010203\a\x1b]11;?\a", "\x1b]11;rgb:0101/0202/0303\a")
}

// A program that asks to be told as its terminal's colors change is told by those of the client that
// types, as another does and as that one tells others: of the same none, nor one that did not ask
func TestAProgramIsToldThatItsColorsChanged(t *testing.T) {
	start, programs := fakes(2)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, true), dial(t, path, true)
	const dark, light = "\x1b[?997;1n", "\x1b[?997;2n"
	tells := func(c *client, ground uint32) { c.send(&wire.Colors{Colors: []uint32{257: 1<<24 | ground}}) }
	tells(a, 0x102030)
	tells(b, 0xfdf6e3)
	id := a.attach(0, 20, 5)
	b.attach(id, 20, 5)
	f := <-programs
	n := 0
	takes := func(what, want string) {
		t.Helper()
		if got := f.sent(t, n+len(want))[n:]; got != want {
			t.Errorf("%s the program is sent %q, want %q", what, got, want)
		}
		n += len(want)
	}
	types := func(c *client) {
		c.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}})
		c.list()
	}
	types(b)
	types(a)
	takes("not asked for", "xx")
	f.write("\x1b[?2031h\x1b[?996n")
	takes("asked", dark)
	types(a)
	takes("as the same client types", "x")
	types(b)
	takes("as another types", light+"x")
	tells(a, 0)
	tells(b, 0xfdf6e3)
	b.list()
	tells(b, 0x0000ff)
	takes("as that one draws in others", dark)
	a.list()
	types(a)
	takes("as the first types again, black by now", dark+"x")
}

// What a program may do with the selections is told it as the settings have it, and a question for
// one is answered at once and in its turn, by nothing, where they do not let it ask, or where the
// client that typed last answers none
func TestAQuestionForASelectionIsAnsweredAtOnceWhereNoClientDoes(t *testing.T) {
	const asks, nothing = "\x1b[c\x1b]52;c;?\a\x1b[5n\x1b]52;p;?\x1b\\", "\x1b]52;c;\a\x1b[0n\x1b]52;p;\x1b\\"
	for _, c := range []struct {
		copies, pastes, answers bool
		want                    string
	}{
		{false, false, true, "\x1b[?64;6;21;22;28c" + nothing}, {true, false, true, "\x1b[?64;6;21;22;28;52c" + nothing},
		{false, true, false, "\x1b[?64;6;21;22;28c\x1b[0n\x1b]52;c;\a\x1b]52;p;\x1b\\"},
	} {
		cfg := config.Default()
		cfg.ProgramCopy, cfg.ProgramPaste = c.copies, c.pastes
		start, programs := fakes(1)
		a := dial(t, serve(t, cfg, start), true)
		a.send(&wire.Watch{Answers: c.answers})
		id := a.attach(0, 20, 5)
		(<-programs).answered(t, asks, c.want)
		a.shows(id, "")
	}
}

// A question for a selection goes to the client that typed last, where it says that it answers one,
// and its answer to the program once: not where another program reads the terminal by then, and by
// nothing where the client leaves. Of more than eight that wait the last eight are asked.
func TestAQuestionForASelectionIsTheClientsToAnswerThatTypedLast(t *testing.T) {
	cfg := config.Default()
	cfg.ProgramPaste = true
	start, programs := fakes(1)
	path := serve(t, cfg, start)
	a, b := dial(t, path, true), dial(t, path, true)
	a.send(&wire.Watch{Answers: true})
	b.send(&wire.Watch{Answers: true})
	id := a.attach(0, 20, 5)
	f := <-programs
	b.attach(id, 20, 5)
	asked := func(c *client) *wire.Asked {
		t.Helper()
		return c.until("a question", func(m wire.Message) bool { _, ok := m.(*wire.Asked); return ok }).(*wire.Asked)
	}
	took := func(n int, want string) { // past the first n bytes the program was sent
		t.Helper()
		if got := f.sent(t, n+len(want)); got[n:] != want {
			t.Errorf("the program is sent %q, want %q", got[n:], want)
		}
	}
	f.write("\x1b]52;c;?\a\x1b]52;s;?\x1b\\")
	if one, two := asked(a), asked(a); *one != (wire.Asked{Session: id, N: 1}) || *two != (wire.Asked{Session: id, N: 2, Sel: core.SelPrimary}) {
		t.Fatalf("the client is asked %+v and %+v", one, two)
	}
	f.write("x") // an update is made while both wait
	a.until("that update", func(m wire.Message) bool {
		if q, ok := m.(*wire.Asked); ok {
			t.Errorf("a client is asked once more, %+v", q)
		}
		return strings.HasPrefix(a.text(id), "x")
	})
	for _, m := range []*wire.Answer{{Session: id, N: 2, Data: "hello"}, {Session: id, N: 2, Data: "again"}, {Session: id, N: 3, Data: "none"}, {Session: 9, N: 1, Data: "none"}} {
		a.send(m)
	}
	b.send(&wire.Answer{Session: id, N: 1, Data: "who was not asked"})
	b.list()
	a.send(&wire.Answer{Session: id, N: 1})
	took(0, "\x1b]52;s;aGVsbG8=\x1b\\\x1b]52;c;\a")
	n := len(f.sent(t, 0))
	f.write("\x1b]52;c;?\a")
	late := asked(a)
	f.group.Store(7) // the one that asked is gone from in front
	a.send(&wire.Answer{Session: id, N: late.N, Data: "late"})
	a.list()
	b.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}})
	took(n, "x")
	f.write(strings.Repeat("\x1b]52;c;?\a", 9))
	for i := range uint32(8) {
		if got := asked(b); got.N != late.N+2+i {
			t.Errorf("of nine questions the %d. asked is %+v", i, got)
		}
	}
	b.send(&wire.Detach{Session: id})
	took(n, "x"+strings.Repeat("\x1b]52;c;\a", 8))
	if m := a.next(50 * time.Millisecond); m != nil {
		if _, ok := m.(*wire.Asked); ok {
			t.Errorf("a client that did not type last is asked %+v", m)
		}
	}
}

// Each line that an editor says it holds goes once and in order to each client that asked for them, ahead
// of the update that counts it, one in flight or not; and to no other, which is owed no update for it. A
// client that comes later has the last one behind its first update, but where a command began since.
func TestALineAnEditorHoldsGoesOnceToWhoAsked(t *testing.T) {
	start, programs := fakes(1)
	var s *server
	path := serve(t, config.Default(), start, func(made *server) { s = made })
	a, slow, none := dial(t, path, true), dial(t, path, false), dial(t, path, true)
	for _, c := range []*client{a, slow} {
		c.send(&wire.Watch{Lines: true})
	}
	none.send(&wire.Watch{Reports: true})
	id := a.attach(0, 20, 5)
	f := <-programs
	a.update()
	slow.attach(id, 20, 5)
	slow.update() // which it never acknowledges
	none.attach(id, 20, 5)
	of := none.update().Seq
	none.drawn = func(u *wire.Update) {
		if u.Edited || u.Seq != of+1 {
			t.Errorf("a client that asked for no line is sent update %d behind %d, which tells of one: %v", u.Seq, of, u.Edited)
		}
		of = u.Seq
	}
	hears := func(c *client, behind bool, count uint32, want ...wire.Line) { // up to an update that counts them, or a round trip behind them
		t.Helper()
		var got []wire.Line
		if !behind && len(want) == 0 {
			c.send(&wire.List{})
		}
		c.until("the lines", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Line:
				if got = append(got, *m); !behind && len(got) == len(want) {
					c.send(&wire.List{})
				}
			case *wire.Update:
				if !m.Edited || m.State.Edits > count {
					t.Errorf("%d lines are counted, told: %v, want %d", m.State.Edits, m.Edited, count)
				}
				return m.State.Edits == count
			case *wire.Sessions:
				return true
			}
			return false
		})
		if !slices.Equal(got, want) {
			t.Errorf("a client is told of %+v, want %+v", got, want)
		}
	}
	line := func(n, x int, text string) wire.Line { return wire.Line{Session: id, N: n, X: x, Text: text} }
	f.write("\x1b]133;E;;0;\a\x1b]133;E;1;2;e%1b\a")
	hears(a, true, 2, line(-1, 0, ""), line(1, 2, "e\x1b"))
	hears(slow, false, 0, line(-1, 0, ""), line(1, 2, "e\x1b"))
	var many string
	var last []wire.Line
	for i := range 12 {
		many += fmt.Sprintf("\x1b]133;E;2;%d;l\a", i)
		last = append(last, line(2, i, "l"))
	}
	f.write(many)
	hears(a, true, 14, last[4:]...) // the core holds no more
	hears(slow, false, 0, last[4:]...)
	f.write("x")
	none.shows(id, "x")
	a.shows(id, "x")
	late := dial(t, path, true)
	late.send(&wire.Watch{Lines: true})
	late.attach(id, 20, 5)
	if u := late.update(); !u.Edited || u.State.Edits != 14 {
		t.Errorf("a client that came later has %d lines counted, told: %v", u.State.Edits, u.Edited)
	}
	hears(late, false, 0, last[11])
	f.write("\x1b]133;E;3;0;in\a\x1b]133;C\a")
	hears(late, true, 15, line(3, 0, "in"))
	hears(a, true, 15, line(3, 0, "in"))
	after := dial(t, path, true)
	after.send(&wire.Watch{Lines: true})
	after.attach(id, 20, 5)
	after.update()
	hears(after, false, 0)
	after.send(&wire.Watch{}) // no more
	after.list()
	f.write("\x1b]133;E;4;0;on\a")
	hears(a, true, 16, line(4, 0, "on"))
	hears(after, false, 0)
	after.send(&wire.Watch{Lines: true})
	after.list()
	f.write("\x1b]133;E;5;0;off\a")
	hears(after, true, 17, line(5, 0, "off"))
	f.write("\r\ny")
	none.shows(id, "y")
	idle := s.newConn(nil) // which writes nothing
	idle.lines.Store(true)
	ss := s.session(id)
	v, _, _ := ss.join(idle, &wire.Attach{Cols: 20, Rows: 5}, false)
	f.write("\x1b]133;E;6;0;more\a")
	hears(a, true, 18, line(5, 0, "off"), line(6, 0, "more"))
	want := wire.Append(nil, &wire.Line{Session: id, N: 6, Text: "more"})
	if one, two := ss.unsaid(v), ss.unsaid(v); !slices.Equal(one, want) || !slices.Equal(two, want) {
		t.Errorf("for a server after this one there are %q, and once that did not come %q, want %q", one, two, want)
	}
	ss.drop(v)
}

// What the server has to tell is told each client once that asks for it, whether it was there as
// that came to be or came later, behind the tree, and once who asks as alterm ls does
func TestAReportIsToldEachClientOnce(t *testing.T) {
	var s *server
	path := serve(t, config.Default(), nil, func(made *server) { s = made })
	s.say(0, "2 are %s", "back\n")
	a, none := dial(t, path, true), dial(t, path, true)
	a.attach(0, 20, 5, "sh", "-c", "read x")
	told := func(c *client, want ...string) {
		t.Helper()
		var got []string
		c.send(&wire.List{})
		tree := false
		c.until("the sessions", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Tree:
				tree = true
			case *wire.Report:
				if m.At == 0 { // what the server read of its settings, which each Watch is told
					break
				}
				if got = append(got, fmt.Sprintf("%d %s", m.Session, m.Text)); time.Since(time.Unix(0, m.At)) > time.Minute || len(c.tree.Order) == 0 {
					t.Errorf("a report is told of %v, behind a tree: %v", time.Unix(0, m.At), tree)
				}
			}
			_, ok := m.(*wire.Sessions)
			return ok && (len(got) >= len(want))
		})
		if !slices.Equal(got, want) {
			t.Errorf("a client is told %q, want %q", got, want)
		}
	}
	watch := func(c *client, m *wire.Watch) {
		c.send(m)
		c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	}
	watch(none, &wire.Watch{Answers: true})
	watch(a, &wire.Watch{Reports: true})
	within(t, "a client is not told", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.ContainsFunc(slices.Collect(maps.Keys(s.conns)), func(c *conn) bool { return c.heard == 1 })
	})
	told(a, "0 2 are back")
	s.say(3, "vi ran in it")
	within(t, "a client is not told", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return slices.ContainsFunc(slices.Collect(maps.Keys(s.conns)), func(c *conn) bool { return c.heard == 2 })
	})
	told(a, "3 vi ran in it")
	watch(a, &wire.Watch{Reports: true})
	told(a)
	told(none)
	b := dial(t, path, true)
	watch(b, &wire.Watch{Reports: true})
	within(t, "a client is not told", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		n := 0
		for c := range s.conns {
			n += c.heard
		}
		return n == 4
	})
	told(b, "0 2 are back", "3 vi ran in it")
	if got := reportOf(path); got != "2 are back\n  session 3: vi ran in it" || reportOf(path) != "" {
		t.Errorf("who asks for all is told %q", got)
	}
}

// A selection that is set in a pane no client is attached to reaches one that reads the tree,
// by its count there: fetched with no Attach it sends the client nothing more and leaves the
// marks, and one set by a program as it ends is there for the grace
func TestACopyOfAPaneNobodyShowsIsFetched(t *testing.T) {
	start, programs := fakes(3)
	path := serve(t, config.Default(), start, func(s *server) { s.grace = 300 * time.Millisecond })
	a, b := dial(t, path, true), dial(t, path, true)
	b.send(&wire.Watch{})
	var ran [3]*fake
	for i := range ran {
		id := a.attach(0, 20, 5)
		a.send(&wire.Detach{Session: id})
		ran[i] = <-programs
	}
	a.list()
	tells := func(p wire.Pane) *wire.Tree {
		t.Helper()
		return b.until(fmt.Sprintf("a tree that tells %+v", p), func(m wire.Message) bool {
			if _, ok := m.(*wire.Update); ok {
				t.Error("a client that is attached to nothing is sent an update")
			}
			tr, ok := m.(*wire.Tree)
			return ok && slices.ContainsFunc(tr.Panes, func(q wire.Pane) bool { return q.ID == p.ID && q.Copies == p.Copies && q.Wrote == p.Wrote })
		}).(*wire.Tree)
	}
	fetched := func(id uint32, sel uint32) *wire.Fetched {
		t.Helper()
		b.send(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: sel})
		return b.until("what it fetched", func(m wire.Message) bool { _, ok := m.(*wire.Fetched); return ok }).(*wire.Fetched)
	}
	ran[0].write("x\x1b]52;c;aGVsbG8=\a")
	tells(wire.Pane{ID: 1, Copies: 1, Wrote: true})
	if f, p := fetched(1, core.SelClipboard), fetched(1, core.SelPrimary); f.Data != "hello" || f.Set != 1 || p.Data != "" || p.Set != 0 {
		t.Errorf("the selections are fetched as %+v and %+v", f, p)
	}
	if m := b.next(50 * time.Millisecond); m != nil {
		t.Errorf("then it is sent %+v", m)
	}
	ran[1].write("\x1b]52;p;d29ybGQ=\a")
	ran[1].Close()
	if m := tells(wire.Pane{ID: 2, Copies: 1}); len(b.tree.Panes) != 2 || len(m.Order) != 1 {
		t.Errorf("a session that ended is told of in %+v, which leaves %+v", m, b.tree)
	}
	if f := fetched(2, core.SelPrimary); f.Data != "world" || f.Set != 1 {
		t.Errorf("a selection set as its program ended is fetched as %+v", f)
	}
	held := func(id uint32) bool {
		b.send(&wire.Fetch{Session: id, Kind: wire.FetchSelection})
		m := b.until("an answer", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return !ok })
		return !reflect.DeepEqual(m, &wire.Error{Text: fmt.Sprint("no session ", id)})
	}
	ran[2].write("no selection")
	ran[2].Close()
	if b.until("its end", func(wire.Message) bool { return len(b.tree.Panes) == 1 }); held(3) {
		t.Error("a session that ended with no selection set is kept")
	}
	for end := time.Now().Add(10 * time.Second); held(2); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a session is kept for good for the selection it set")
		}
	}
}

// silent is a program that a test types to, what it has to be there for that, and how its terminal shows
// what is typed: whether not, by turns, from the first that it does not
type silent struct {
	name, needs string
	argv        []string
	steps       []pause
	turns       []bool
}

// pause is what the program shows, and then whether its terminal shows nothing typed, and what is typed
type pause struct {
	shows string
	hides bool
	types string
}

// asksAsAnother has sudo ask, which asks root nothing
func asksAsAnother(argv ...string) []string {
	switch {
	case os.Getuid() != 0:
		return argv
	case runtime.GOOS == "freebsd":
		return []string{"su", "-m", "nobody", "-c", strings.Join(argv, " ")}
	}
	return append([]string{"setpriv", "--reuid=65534", "--regid=65534", "--clear-groups"}, argv...)
}

// A client is told in a state when a program reads with no echo, as it reads a password, and when that is
// over, and by a pane's facts too: of a program that reads by the line alone, so neither at a shell's prompt,
// whose editor reads each key and shows it, nor where a line is shown as it is typed
func TestAReadWithNoEchoIsTold(t *testing.T) {
	keys := shortDir(t)
	if gen, err := exec.LookPath("ssh-keygen"); err == nil {
		exec.Command(gen, "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(keys, "host")).Run()
	}
	sshd := []string{"/usr/sbin/sshd", "-f", filepath.Join(keys, "sshd")}
	os.WriteFile(sshd[2], []byte("HostKey "+keys+"/host\nPasswordAuthentication yes\nKbdInteractiveAuthentication no\n"), 0o600)
	says, unserved := exec.Command(sshd[0], append(sshd[1:], "-t")...).CombinedOutput() // as one whose service never ran lacks a directory
	os.MkdirAll(filepath.Join(keys, noManuals), 0o700)
	fishes := []string{"env", "HOME=" + keys, "XDG_CONFIG_HOME=" + keys, "fish", "--no-config", "-i", "-C", `function fish_prompt; echo -n "here> "; end`}
	for _, c := range []silent{
		{"bash's read -s", "bash", []string{"bash", "-c", `read -s -p 'word: ' x; echo "[$x]"; read -p 'line: ' y; echo "<$y>"; read x`},
			[]pause{{"word:", true, "abc\n"}, {"[abc]", false, ""}, {"line:", false, "def\n"}, {"<def>", false, "\n"}}, []bool{true, false}},
		{"a read that no prompt goes ahead of", "sh", []string{"sh", "-c", `echo here; sleep 0.5; stty -echo; touch "$0"; read x; stty echo; echo "[$x]"; read x`, filepath.Join(keys, "on")},
			[]pause{{"here", false, ""}, {filepath.Join(keys, "on"), false, "a"}, {"", true, "bc\n"}, {"[abc]", false, "\n"}}, []bool{true, false}},
		{"sudo", "sudo", asksAsAnother("sudo", "-k", "-p", "word: ", "true"), []pause{{"word:", true, ""}}, []bool{true}},
		{"ssh", "ssh", []string{"ssh", "-F", "none", "-o", "ProxyCommand=" + strings.Join(sshd, " ") + " -i", "-o", "StrictHostKeyChecking=no", "-o", "UserKnownHostsFile=/dev/null",
			"-o", "PubkeyAuthentication=no", "nobody@here"}, []pause{{"password:", true, ""}}, []bool{true}},
		{"bash", "bash", []string{"env", "PS1=here> ", "bash", "--norc", "--noprofile", "-i"},
			[]pause{{"here>", false, "read -s x\r"}, {"", true, "abc\r"}, {"", false, "echo [$x]\r"}, {"[abc]", false, "cat\r"}, {"cat", false, "\x04"}}, []bool{true, false}},
		{"zsh", "zsh", []string{"env", "PS1=here> ", "zsh", "-f", "-i"},
			[]pause{{"here>", false, "read -s x\r"}, {"", true, "abc\r"}, {"", false, "echo [$x]\r"}, {"[abc]", false, "cat\r"}, {"cat", false, "\x04"}}, []bool{true, false}},
		{"fish", "fish", fishes, // whose read -s draws a dot for each key
			[]pause{{"here>", false, "read -s x\r"}, {"read>", false, "abc\r"}, {"", false, "echo [$x]\r"}, {"[abc]", false, ""}}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if _, err := exec.LookPath(c.needs); err != nil {
				t.Skip("no " + c.needs)
			} else if c.needs == "ssh" && unserved != nil {
				t.Skipf("no sshd to ask for a password: %v: %s", unserved, strings.TrimSpace(string(says)))
			} else if asks := asksAsAnother("sudo", "-k", "-n", "true"); c.needs == "sudo" && exec.Command(asks[0], asks[1:]...).Run() == nil {
				t.Skip("sudo asks for none")
			}
			a := dial(t, serve(t, config.Default(), nil), true)
			var turns []bool
			a.drawn = func(u *wire.Update) {
				if is := u.State.Modes&wire.ModeNoEcho != 0; is != (len(turns)%2 == 1) { // it may be so by the first
					turns = append(turns, is)
				}
			}
			id := a.attach(0, 80, 12, c.argv...)
			for i, s := range c.steps {
				if strings.HasPrefix(s.shows, keys) { // a file it makes, with no word in the terminal
					within(t, "the program does not come to its read", func() bool { _, err := os.Stat(s.shows); return err == nil })
				} else if s.shows != "" {
					a.shows(id, s.shows)
				}
				for a.states[id].Modes&wire.ModeNoEcho != 0 != s.hides {
					a.update()
				}
				if s.hides {
					a.send(&wire.Look{Session: id})
					if f := a.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts); !f.NoEcho {
						t.Errorf("step %d: the facts have what is typed shown", i)
					}
				}
				if s.types != "" {
					a.send(&wire.Typed{Session: id, Text: s.types})
				}
			}
			if a.list(); !slices.Equal(turns, c.turns) {
				t.Errorf("what is typed is not shown, by turns: %v, want %v; the screen is\n%s", turns, c.turns, a.text(id))
			}
		})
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
	at := time.Now()
	f.write("\x1b[?2026hone")
	if m := a.next(syncMax / 3); m != nil && time.Since(at) < syncMax {
		t.Fatalf("sent %T while a synchronized update is open", m)
	}
	f.write("\x1b[?2026l")
	a.shows(id, "one")
	at = time.Now()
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

// A session's clusters are fetched from any of them on, as many as an answer
// holds, each as its length and its runes
func TestClustersAreFetchedAsManyAsFit(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 3)
	f := <-programs
	var in []byte
	for i := range 6000 {
		in = utf8.AppendRune(utf8.AppendRune(in, 0x4e00+rune(i)), 0x301)
	}
	f.write("e\u0301" + string(in) + "\r\nend")
	a.shows(id, "end")
	var names []string
	for most := uint32(1); len(names) < int(most); {
		a.send(&wire.Fetch{Session: id, Kind: wire.FetchClusters, N: uint32(len(names))})
		k := a.until("a fetch's answer", func(m wire.Message) bool { _, ok := m.(*wire.Fetched); return ok }).(*wire.Fetched)
		if most = k.Set; len(k.Data) == 0 || len(k.Data) > wire.MaxClusters {
			t.Fatalf("clusters from %d on are fetched as %d bytes, of %d there are", len(names), len(k.Data), k.Set)
		}
		for d := k.Data; len(d) > 0; d = d[1+d[0]:] {
			names = append(names, d[1:1+d[0]])
		}
	}
	if st := a.states[id]; len(names) != 6001 || st.Clusters != 6001 || names[0] != "e\u0301" || names[6000] != "\u656f\u0301" {
		t.Errorf("%d clusters are fetched, the first %q and the last %q, the state having %d", len(names), names[0], names[len(names)-1], st.Clusters)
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

// install puts a copy of the test binary, which is the server as `alterm -server` is, at
// path, in the place of whatever file is there, as a release installed takes its place
func install(t testing.TB, path string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(exe)
	if err == nil {
		err = os.WriteFile(path+".new", b, 0o700)
	}
	if err == nil {
		err = os.Rename(path+".new", path)
	}
	if err != nil {
		t.Fatal(err)
	}
}

// A server whose file another has taken the place of starts sessions still
func TestASessionStartsThoughTheServersFileIsReplaced(t *testing.T) {
	dir := shortDir(t)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	exe := filepath.Join(dir, "alterm.test")
	install(t, exe)
	if out, err := exec.Command(exe, "-server").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	a := dial(t, config.Socket(), true)
	for _, text := range []string{"before", "after"} {
		id := a.attach(0, 20, 5, "sh", "-c", "echo "+text+"; read x")
		a.shows(id, text)
		defer a.send(&wire.Kill{Session: id})
		install(t, exe)
	}
}

// Whatever bytes a client sends, the server neither panics nor holds more than a
// frame of them at once, and its tree is a sound one of its sessions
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
		&wire.Fetch{Session: 1, Kind: 200}, &wire.Search{Session: 1, N: 1, From: wire.Spot{Row: -1 << 31, X: -1 << 31}, Text: " "},
		&wire.Attach{Session: 1, Cols: 3, Rows: 3}, &wire.Search{Session: 1, N: 2, Back: true, Lines: 1 << 63, From: wire.Spot{Row: 1<<31 - 1, X: 1<<31 - 1}, Text: "é"},
		&wire.Search{Session: 1, N: 3, Back: true, From: wire.Spot{Row: 3}, Text: "a longer text"}, &wire.Search{Session: 1}, &wire.Search{Session: 7, Text: "x"},
		&wire.Detach{Session: 1}, &wire.Kill{Session: 1}))
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 1 << 15, Rows: 1 << 15, Argv: []string{"x"}}, &wire.History{Session: 1, Row: -1 << 30, N: 1 << 15}))
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 9, Rows: 3}, in(terminal.Event{Type: terminal.EventPaste, Text: strings.Repeat("y", 3*readSize/2)}), &wire.List{}))
	f.Add(frames(&wire.Hello{}, &wire.Attached{}, &wire.Hello{}))
	beside := func(side uint8, pane, n uint32) *wire.Attach {
		return &wire.Attach{Cols: 9, Rows: 3, N: n, Place: wire.Place{Side: side, To: pane}}
	}
	f.Add(frames(&wire.Hello{}, &wire.Watch{}, &wire.Attach{Cols: 20, Rows: 5, N: 1, Place: wire.Place{Name: "a"}}, beside(wire.SideRight, 1, 2), beside(wire.SideBelow, 2, 3),
		&wire.Change{N: 4, Do: wire.SplitShare, ID: 1, Shares: []uint16{1, 65535}}, &wire.Change{N: 5, Do: wire.TabRotate, ID: 1}, &wire.Change{N: 6, Do: wire.PaneFill, ID: 2, Place: wire.Place{At: 1}},
		in(terminal.Event{Type: terminal.EventPaste, Text: "x"}), &wire.Change{N: 7, Do: wire.PaneSend, ID: 3, Place: wire.Place{Name: "b"}}, &wire.Change{N: 8, Do: wire.PaneSwap, ID: 1, Place: wire.Place{To: 3}},
		&wire.Detach{Session: 1}, &wire.Fetch{Session: 1, Kind: wire.FetchSelection}, &wire.Kill{Session: 1, N: 9}, &wire.Watch{}))
	f.Add(frames(&wire.Hello{}, &wire.Attach{Cols: 9, Rows: 3}, &wire.Attach{Cols: 9, Rows: 3, Place: wire.Place{To: 1, At: 1}}, &wire.Change{Do: wire.GroupName, ID: 1, Place: wire.Place{Name: "c"}},
		&wire.Change{Do: wire.TabName, ID: 2, Place: wire.Place{Name: "é"}}, &wire.Change{Do: wire.TabMove, ID: 2, Place: wire.Place{Name: "d"}}, &wire.Change{Do: wire.GroupMove, ID: 2, Place: wire.Place{At: 1}},
		&wire.Change{Do: wire.TabShow, ID: 1}, &wire.Change{Do: wire.PaneFocus, ID: 1}, &wire.Change{Do: wire.TabClose, ID: 1}, &wire.Change{Do: wire.GroupEnd, ID: 2}, &wire.Change{Do: 200, ID: 1}))
	f.Add(frames(&wire.Hello{}, &wire.Watch{Script: true}, &wire.Start{Attach: *beside(0, 0, 1)}, &wire.Start{Attach: *beside(wire.SideRight, 1, 2), Stay: true}, &wire.Typed{Session: 1, Text: "a\r", Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyUp}},
		&wire.Change{N: 3, Do: wire.TabLay, ID: 1, Place: wire.Place{At: wire.LayMain, To: 2}}, &wire.Change{N: 4, Do: wire.TabSync, ID: 1, Place: wire.Place{At: 1}}, &wire.Resize{Session: 2, Cols: 7, Rows: 7},
		&wire.Attach{Session: 2, Cols: 9, Rows: 3}, &wire.Input{Session: 2, Event: terminal.Event{Type: terminal.EventPaste, Text: "x"}}, &wire.Look{Session: 1}, &wire.Kill{Session: 1}, &wire.Typed{Session: 9}))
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
		s := newServer(config.Config{History: 10}, ln, nil)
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
		s.gate.join()
		c := s.serveConn(sc)
		cl.Close() // b is the engine's again once its write returns
		<-wrote
		if c == nil {
			t.Fatal("the test's own connection is refused")
		}
		s.mu.Lock()
		var ended []chan struct{}
		if err := s.tree.sound(slices.Collect(maps.Keys(s.sessions))); err != nil {
			t.Error(err)
		}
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
