package client

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// serverSays is what this test binary, started as the server, writes as it ends
const serverSays = "ALTERM_TEST_SERVER_SAYS"

func TestMain(m *testing.M) {
	if says := os.Getenv(serverSays); says != "" && slices.Contains(os.Args[1:], "-server") {
		fmt.Fprintln(os.Stderr, "alterm:", says)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// fake is a terminal of the test's own: it keeps the frames flushed, holds
// them while waits is set and passes on the events a test posts
type fake struct {
	mu      sync.Mutex
	w, h    int
	waits   bool
	keep    bool // each frame flushed is kept
	frames  [][]terminal.Cell
	cursor  terminal.Cursor
	mouse   terminal.MouseMode
	reports []string // each key report asked, and its sources
	calls   []string // init, fini, and what was called after fini
	wrong   []string // frames past the terminal's size, cursors off it
	events  chan terminal.Event
	ended   chan struct{}
	drawn   chan struct{}
}

func newFake(w, h int) *fake {
	return &fake{w: w, h: h, keep: true, events: make(chan terminal.Event, 64), ended: make(chan struct{}), drawn: make(chan struct{}, 1)}
}

func (f *fake) open() (terminal.Terminal, error) { return f, nil }

func (f *fake) call(name string) {
	if len(f.calls) > 0 && f.calls[len(f.calls)-1] == "fini" || name == "init" || name == "fini" {
		f.calls = append(f.calls, name)
	}
}

func (f *fake) Init() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("init")
	return nil
}

func (f *fake) Fini() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Contains(f.calls, "fini") {
		f.call("fini")
		close(f.ended)
	}
}

func (f *fake) Flush(cells []terminal.Cell, w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("flush")
	if w != f.w || h != f.h || len(cells) != w*h {
		f.wrong = append(f.wrong, fmt.Sprintf("a frame %dx%d of %d cells on %dx%d", w, h, len(cells), f.w, f.h))
	}
	if f.keep {
		f.frames = append(f.frames, slices.Clone(cells))
	}
	select {
	case f.drawn <- struct{}{}:
	default:
	}
}

func (f *fake) MoveCursor(x, y int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if x < 0 || y < 0 || x >= f.w || y >= f.h {
		f.wrong = append(f.wrong, fmt.Sprintf("the cursor at %d,%d on %dx%d", x, y, f.w, f.h))
	}
	f.cursor.X, f.cursor.Y = x, y
}

func (f *fake) SetMouseMode(m terminal.MouseMode) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("mouse")
	f.mouse = m
	return nil
}

func (f *fake) PollEvent() terminal.Event {
	select {
	case ev := <-f.events:
		return ev
	case <-f.ended:
		return terminal.Event{Type: terminal.EventClosed}
	}
}

func (f *fake) Waits() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.waits
}

func (f *fake) Size() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.w, f.h
}

func (f *fake) SetCursorVisible(v bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cursor.Visible = v
}

func (f *fake) SetKeyReport(r terminal.KeyReport, from terminal.KeySource) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, r.String()+" "+from.String())
	return nil
}

func (f *fake) PostEvent(ev terminal.Event) {
	select {
	case f.events <- ev:
	default:
	}
}

func (f *fake) Suspend() error                          { return nil }
func (f *fake) ResizeChan() <-chan terminal.ResizeEvent { return nil }
func (f *fake) ColorMode() terminal.ColorMode           { return terminal.ColorModeTrueColor }
func (f *fake) Blocked() time.Duration                  { return 0 }
func (f *fake) Clear(color.RGB)                         {}
func (f *fake) Sync()                                   {}
func (f *fake) SetPasteMode(bool) error                 { return nil }
func (f *fake) SetFocusMode(bool) error                 { return nil }
func (f *fake) SetSignalMode(bool) error                { return nil }

// last is the frame flushed last, and how many were
func (f *fake) last() ([]terminal.Cell, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.frames) == 0 {
		return nil, 0
	}
	return f.frames[len(f.frames)-1], len(f.frames)
}

// await waits until a frame flushed holds text
func (f *fake) await(t *testing.T, text string) {
	t.Helper()
	for range 5000 {
		var b strings.Builder
		frame, _ := f.last()
		for _, c := range frame {
			b.WriteRune(c.Rune)
		}
		if strings.Contains(b.String(), text) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("no frame showed %q", text)
}

// script is the end a server of the test's own plays with one client
type script struct {
	t    *testing.T
	conn net.Conn
	r    *reader
}

// listen listens at config.Socket, in a directory of the test's own, for one
// client, and plays play with it until the channel it returns is closed
func listen(t *testing.T, play func(s *script)) <-chan struct{} {
	dir, err := os.MkdirTemp("", "at")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.Mkdir(filepath.Join(dir, "alterm"), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", config.Socket())
	if err != nil {
		t.Fatal(err)
	}
	played := make(chan struct{})
	go func() {
		defer close(played)
		conn, err := l.Accept()
		l.Close()
		if err != nil {
			return
		}
		defer conn.Close()
		play(&script{t: t, conn: conn, r: &reader{src: conn, buf: make([]byte, 0, 1<<16)}})
	}()
	return played
}

// expect is the client's next message, which must be want
func (s *script) expect(want wire.Message) {
	s.t.Helper()
	s.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, err := s.r.next()
	if err != nil || !reflect.DeepEqual(got, want) {
		s.t.Errorf("the client sent %#v, %v; want %#v", got, err, want)
	}
}

func (s *script) send(ms ...wire.Message) {
	var out []byte
	for _, m := range ms {
		out = wire.Append(out, m)
	}
	if _, err := s.conn.Write(out); err != nil {
		s.t.Errorf("sending: %v", err)
	}
}

// start answers a client's start, alterm alone with no session running, with
// session id of cols by rows cells, every row of them sent, cells' first
func (s *script) start(id uint32, cols, rows int, cells []core.Cell) {
	s.t.Helper()
	s.expect(&wire.Hello{})
	s.send(&wire.Hello{})
	s.expect(&wire.List{})
	s.send(&wire.Sessions{})
	dir, _ := os.Getwd()
	s.expect(&wire.Attach{Cols: cols, Rows: rows, Dir: dir})
	s.attached(id, cols, rows, cells, true)
}

// attached answers an Attach of session id with its screen, and takes the
// client's focus where it has it and its ack
func (s *script) attached(id uint32, cols, rows int, cells []core.Cell, focused bool) {
	s.t.Helper()
	s.send(&wire.Attached{Session: id, Cols: cols, Rows: rows}, update(id, 0, cols, rows, cells, 0))
	if focused {
		s.expect(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventFocus, Focused: true}})
	}
	s.expect(&wire.Ack{Session: id, Seq: 0})
}

// update is session id's update seq: cells, cols by rows, every row sent
func update(id, seq uint32, cols, rows int, cells []core.Cell, modes core.Mode) *wire.Update {
	dirty := make([]uint64, (rows+63)>>6)
	for y := range rows {
		dirty[y>>6] |= 1 << (y & 63)
	}
	return &wire.Update{Session: id, Seq: seq, State: core.State{Cols: int32(cols), Rows: int32(rows), Modes: modes},
		Dirty: dirty, Row: func(y int) []core.Cell { return cells[y*cols:] }}
}

// running is the client of a test, which ends it once played is closed
func running(t *testing.T, term *fake, played <-chan struct{}) <-chan error {
	ended, result := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(ended)
		result <- Run(term.open, config.Default(), Ask{})
	}()
	t.Cleanup(func() {
		select {
		case <-played:
		case <-time.After(10 * time.Second):
			t.Error("the server's play did not end")
		}
		term.Fini()
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the client did not end")
		}
	})
	return result
}

// Each update is applied and acknowledged in order, the ack once the frame
// that shows it is flushed
func TestUpdatesAreAppliedAndAcknowledgedInOrder(t *testing.T) {
	const cols, rows = 6, 3
	term := newFake(cols, rows+1)
	screen := make([]core.Cell, cols*rows)
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, screen)
		for seq := uint32(1); seq < 40; seq++ {
			y := int(seq) % rows
			screen[y*cols+int(seq)%cols] = core.Cell{Rune: rune('a' + seq%26), Fg: color.RGB{R: uint8(seq)}}
			u := update(1, seq, cols, rows, screen, 0)
			u.Dirty = []uint64{1 << y}
			s.send(u)
			s.expect(&wire.Ack{Session: 1, Seq: seq})
			if frame, n := term.last(); len(frame) < cols*rows || !slices.Equal(frame[:cols*rows], screen) {
				t.Errorf("update %d acknowledged with frame %d not showing it", seq, n)
			}
		}
	})
	running(t, term, played)
}

// No frame is flushed and no update acknowledged while the terminal would hold
// a frame: the next goes once it takes one, the update acknowledged then
func TestNothingIsFlushedWhileTheTerminalWaits(t *testing.T) {
	term := newFake(4, 2)
	term.waits = true
	acked := make(chan struct{})
	played := listen(t, func(s *script) {
		s.expect(&wire.Hello{})
		s.send(&wire.Hello{})
		s.expect(&wire.List{})
		s.send(&wire.Sessions{})
		dir, _ := os.Getwd()
		s.expect(&wire.Attach{Cols: 4, Rows: 1, Dir: dir})
		s.send(&wire.Attached{Session: 1, Cols: 4, Rows: 1}, update(1, 0, 4, 1, make([]core.Cell, 4), 0))
		s.expect(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventFocus, Focused: true}})
		s.expect(&wire.Ack{Session: 1, Seq: 0})
		close(acked)
	})
	running(t, term, played)
	select {
	case <-acked:
		t.Fatal("an update was acknowledged while the terminal waited")
	case <-time.After(100 * time.Millisecond):
	}
	if _, n := term.last(); n != 0 {
		t.Fatalf("%d frames flushed while the terminal waited", n)
	}
	term.mu.Lock()
	term.waits = false
	term.mu.Unlock()
	select {
	case <-acked:
	case <-time.After(5 * time.Second):
		t.Fatal("the update was never acknowledged")
	}
	if _, n := term.last(); n != 1 {
		t.Errorf("%d frames flushed once the terminal took one, want 1", n)
	}
}

// A server that goes away ends the client, saying so, with the terminal left as
// it found it: given back once, and drawn on no more
func TestAServerThatGoesAwayEndsTheClient(t *testing.T) {
	term := newFake(4, 2)
	played := listen(t, func(s *script) { s.start(1, 4, 1, make([]core.Cell, 4)) })
	select {
	case err := <-running(t, term, played):
		if err == nil || !strings.Contains(err.Error(), "went away") {
			t.Errorf("the client ended with %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the client did not end")
	}
	term.mu.Lock()
	defer term.mu.Unlock()
	if want := []string{"init", "fini"}; !slices.Equal(term.calls, want) {
		t.Errorf("the terminal was called %v, want %v", term.calls, want)
	}
}

// Keys bound after the prefix run their commands, a key bound to none is
// dropped, and the prefix pressed twice and every other key are the program's
func TestTheBindingsRunTheirCommands(t *testing.T) {
	key := func(k terminal.Key, r rune) terminal.Event {
		return terminal.Event{Type: terminal.EventKey, Key: k, Rune: r}
	}
	prefix, char := key(terminal.KeyCtrlB, 0), func(r rune) terminal.Event { return key(terminal.KeyRune, r) }
	const cols, rows = 30, 3
	term := newFake(cols, rows+1)
	post := func(evs ...terminal.Event) {
		for _, ev := range evs {
			term.events <- ev
		}
	}
	cells := make([]core.Cell, cols*rows)
	dir, _ := os.Getwd()
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, cells)
		post(terminal.Event{Type: terminal.EventFocus})
		s.expect(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventFocus}})
		post(char('a'))
		s.expect(&wire.Input{Session: 1, Event: char('a')})
		post(prefix, prefix)
		s.expect(&wire.Input{Session: 1, Event: prefix})
		post(prefix, char('z'), prefix, char('c'))
		s.expect(&wire.Attach{Cols: cols, Rows: rows, Dir: dir})
		s.attached(2, cols, rows, cells, false)
		post(prefix, char('s'))
		s.expect(&wire.List{})
		s.send(&wire.Sessions{List: []wire.Session{{ID: 1}, {ID: 2}, {ID: 3}}})
		term.await(t, "2: 0x0, 0 attached")
		post(key(terminal.KeyDown, 0), key(terminal.KeyEnter, 0))
		s.expect(&wire.Attach{Session: 3, Cols: cols, Rows: rows, Dir: dir})
		s.attached(3, cols, rows, cells, false)
		post(prefix, char('n'), prefix, char('d'))
		s.expect(&wire.Detach{Session: 1})
		post(prefix, char('&'))
		s.expect(&wire.Kill{Session: 2})
		post(prefix, char('p'), prefix, char('d'))
		s.expect(&wire.Detach{Session: 3})
	})
	select {
	case err := <-running(t, term, played):
		if err != nil {
			t.Errorf("the client ended with %v, its last session left", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the client did not end as its last session was left")
	}
}

// The terminal reports the pointer as the shown program's modes ask, and the
// pointer on its screen is that program's, on the strip no program's
func TestThePointerIsTheProgramsWhereItsModesAsk(t *testing.T) {
	term := newFake(4, 3)
	press := func(x, y int) terminal.Event {
		return terminal.Event{Type: terminal.EventMouse, MouseX: x, MouseY: y, MouseBtn: terminal.MouseBtnLeft, MouseAction: terminal.MouseActionPress}
	}
	mode := func() terminal.MouseMode {
		term.mu.Lock()
		defer term.mu.Unlock()
		return term.mouse
	}
	cells := make([]core.Cell, 8)
	played := listen(t, func(s *script) {
		s.start(1, 4, 2, cells)
		if m := mode(); m != terminal.MouseModeNone {
			t.Errorf("no mode asked: the terminal reports %v", m)
		}
		for i, c := range []struct {
			modes core.Mode
			want  terminal.MouseMode
		}{
			{core.ModeMouseClick, terminal.MouseModeClick},
			{core.ModeMouseClick | core.ModeMouseDrag, terminal.MouseModeClick | terminal.MouseModeDrag},
			{core.ModeMouseMotion | core.ModeMouseSGR, terminal.MouseModeClick | terminal.MouseModeDrag | terminal.MouseModeMotion},
		} {
			s.send(update(1, uint32(i+1), 4, 2, cells, c.modes))
			s.expect(&wire.Ack{Session: 1, Seq: uint32(i + 1)})
			if m := mode(); m != c.want {
				t.Errorf("modes %#x: the terminal reports %v, want %v", c.modes, m, c.want)
			}
		}
		term.events <- press(3, 2) // on the strip
		term.events <- press(3, 1)
		s.expect(&wire.Input{Session: 1, Event: press(3, 1)})
	})
	running(t, term, played)
}

// The terminal reports key releases while the shown program's key flags ask
// for them, and a key the client takes keeps its repeats and release from it
func TestKeyReleasesAreTheProgramsWhereItAsks(t *testing.T) {
	term := newFake(4, 3)
	key := func(k terminal.Key, r rune, a terminal.KeyAction) terminal.Event {
		return terminal.Event{Type: terminal.EventKey, Key: k, Rune: r, Action: a}
	}
	reports := func() []string {
		term.mu.Lock()
		defer term.mu.Unlock()
		return slices.Clone(term.reports)
	}
	asked := "Releases Console|Protocol|Host"
	cells := make([]core.Cell, 8)
	played := listen(t, func(s *script) {
		s.start(1, 4, 2, cells)
		u := update(1, 1, 4, 2, cells, 0)
		u.State.Keys = keyReleases | 1
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		if got := reports(); !slices.Equal(got, []string{asked}) {
			t.Errorf("a program asking for releases: the terminal was asked %q", got)
		}
		for _, ev := range []terminal.Event{key(terminal.KeyRune, 'a', terminal.KeyPress), key(terminal.KeyRune, 'a', terminal.KeyRelease),
			key(terminal.KeyCtrlB, 0, terminal.KeyPress), key(terminal.KeyCtrlB, 0, terminal.KeyRepeat), key(terminal.KeyCtrlB, 0, terminal.KeyRelease),
			key(terminal.KeyRune, 'n', terminal.KeyPress), key(terminal.KeyRune, 'n', terminal.KeyRelease),
			key(terminal.KeyRune, 'x', terminal.KeyPress), key(terminal.KeyRune, 'x', terminal.KeyRelease)} {
			term.events <- ev
		}
		for _, ev := range []terminal.Event{key(terminal.KeyRune, 'a', terminal.KeyPress), key(terminal.KeyRune, 'a', terminal.KeyRelease),
			key(terminal.KeyRune, 'x', terminal.KeyPress), key(terminal.KeyRune, 'x', terminal.KeyRelease)} {
			s.expect(&wire.Input{Session: 1, Event: ev})
		}
		s.send(update(1, 2, 4, 2, cells, 0))
		s.expect(&wire.Ack{Session: 1, Seq: 2})
		if got := reports(); !slices.Equal(got, []string{asked, "Presses None"}) {
			t.Errorf("a program no longer asking: the terminal was asked %q", got)
		}
	})
	running(t, term, played)
}

// A server that ends as it is started is said why, in its own words
func TestAServerThatEndsAsItStartsIsSaidWhy(t *testing.T) {
	dir, err := os.MkdirTemp("", "at")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv(serverSays, "the port is taken")
	err = Run(newFake(4, 2).open, config.Default(), Ask{})
	if err == nil || !strings.HasSuffix(err.Error(), ": the port is taken") {
		t.Errorf("the client ended with %v", err)
	}
}

// Whatever bytes a server sends, the client neither panics nor draws past its
// screen: each frame is the terminal's size, and the cursor on it
func FuzzAnyBytesFromAServer(f *testing.F) {
	cells := make([]core.Cell, 20*8)
	for i := range cells {
		cells[i] = core.Cell{Rune: rune('a' + i%26)}
	}
	moved := update(1, 1, 20, 8, cells, core.ModeCursorVisible|core.ModeMouseClick)
	moved.Scrolled, moved.Dirty, moved.State.CursorX, moved.State.CursorY, moved.State.Bells = 2, []uint64{0xc0}, 19, 7, 1
	var stream []byte
	for _, m := range []wire.Message{
		&wire.Attached{Session: 1, Cols: 20, Rows: 8}, update(1, 0, 20, 8, cells, core.ModeCursorVisible), moved,
		&wire.Title{Session: 1, Text: "a title"}, &wire.Attached{Session: 2, Cols: 3, Rows: 2}, update(2, 0, 3, 2, cells, 0),
		&wire.Sessions{List: []wire.Session{{ID: 1, Title: "x"}, {ID: 2}}}, &wire.Exited{Session: 1}, &wire.Error{Text: "no"},
	} {
		frame := wire.Append(nil, m)
		f.Add(frame)
		stream = append(stream, frame...)
	}
	f.Add(stream)
	f.Add([]byte{1, 0, 0, 0, 0, 1, 0, 0, 0}) // a frame of no type, then one cut short
	f.Fuzz(func(t *testing.T, data []byte) {
		term := newFake(12, 5)
		term.keep = false
		c := newClient(term, io.Discard, config.Default())
		r := &reader{src: bytes.NewReader(data), buf: make([]byte, 0, 1<<16)}
		for !c.done {
			m, err := r.next()
			if err != nil || c.handle(m) != nil {
				break
			}
			c.draw()
			c.out = c.out[:0]
		}
		if len(term.wrong) > 0 {
			t.Fatalf("the client drew %v", term.wrong)
		}
	})
}

// A frame's making at 240x66, as a client makes one for each update of the
// session shown: the update parsed and applied and the frame composed, one row
// changed or every row, and one row with every row composed
func BenchmarkFrame(b *testing.B) {
	const w, h = 240, 66
	for _, c := range []struct {
		name         string
		changed      int
		composeEvery bool
	}{{"one row", 1, false}, {"every row", h - 1, false}, {"one row, every row composed", 1, true}} {
		b.Run(c.name, func(b *testing.B) {
			term := newFake(w, h)
			term.keep = false
			cl := newClient(term, io.Discard, config.Default())
			cl.handle(&wire.Attached{Session: 1, Cols: w, Rows: h - 1})
			cells := make([]core.Cell, w*(h-1))
			for i := range cells {
				cells[i] = core.Cell{Rune: rune('a' + i%26), Fg: color.RGB{R: uint8(i)}}
			}
			u := update(1, 0, w, h-1, cells, core.ModeCursorVisible)
			u.Dirty = make([]uint64, 2)
			for y := range c.changed {
				u.Dirty[y>>6] |= 1 << (y & 63)
			}
			_, payload, _, _ := wire.Next(wire.Append(nil, u))
			var kept wire.Update
			kept.Parse(payload)
			cl.handle(&kept)
			cl.draw()
			b.ReportAllocs()
			for b.Loop() {
				kept.Parse(payload)
				cl.handle(&kept)
				if c.composeEvery {
					cl.view.Damage(nil, 1)
				}
				cl.draw()
				cl.out = cl.out[:0]
			}
		})
	}
}
