package client

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// serverSays is what this test binary, started as the server, writes as it ends,
// or serverLeaves the socket that it leaves to another server, which listens there by the
// second time; and opensTo the file it writes its arguments to, a line each run, started
// as a link's opener
const (
	serverSays   = "ALTERM_TEST_SERVER_SAYS"
	serverLeaves = "ALTERM_TEST_SERVER_LEAVES"
	opensTo      = "ALTERM_TEST_OPENS_TO"
)

func TestMain(m *testing.M) {
	if path := os.Getenv(opensTo); path != "" && len(os.Args) > 1 && os.Args[1] == "-opens" {
		f, _ := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		fmt.Fprintf(f, "%q\n", os.Args[2:])
		if strings.Contains(os.Args[len(os.Args)-1], "fails") {
			os.Exit(3)
		}
		os.Exit(0)
	}
	if says := os.Getenv(serverSays); says != "" && slices.Contains(os.Args[1:], "-server") {
		fmt.Fprintln(os.Stderr, "alterm:", says)
		os.Exit(1)
	}
	if path := os.Getenv(serverLeaves); path != "" && slices.Contains(os.Args[1:], "-server") {
		if os.Rename(path+".1", path) != nil {
			os.Rename(path+".2", path+".1")
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// fake is a terminal of the test's own: it keeps the frames flushed and what it
// is told beside them, holds them while waits is set and passes on the events a
// test posts
type fake struct {
	mu      sync.Mutex
	w, h    int
	waits   bool
	keep    bool               // each frame flushed is kept
	depth   terminal.ColorMode // the colors it has, 256 where a test says none
	frames  [][]terminal.Cell
	planes  [][][]core.Extra // each frame's plane, nil for a frame flushed with none
	named   map[rune]string  // the clusters named, by number, and the links
	linked  map[uint32]string
	cursor  terminal.Cursor
	placed  terminal.Cursor // the cursor as the last frame was flushed
	shapes  []terminal.CursorShape
	colors  int // how often the cursor was given a color, or the terminal's own again
	titles  []string
	copied  chan string           // each copy taken, its selection and its text, until it is full
	refuses [core.Selections]bool // a copy to each is not taken
	rung    []time.Time
	mouse   terminal.MouseMode
	reports []string // each key report asked, and its sources
	asks    int      // how often it was asked for its own colors, and what it answered
	own     map[terminal.TermColor]color.RGB
	calls   []string // init, fini, and what was called after fini
	flushes int      // the frames flushed, and those as Waits was asked last
	asked   int
	wrong   []string // frames past the terminal's size, cursors off it, what a frame waits for
	events  chan terminal.Event
	ended   chan struct{}
	drawn   chan struct{}
}

func newFake(w, h int) *fake {
	return &fake{w: w, h: h, keep: true, copied: make(chan string, 16), events: make(chan terminal.Event, 64),
		ended: make(chan struct{}), drawn: make(chan struct{}, 1)}
}

func (f *fake) open() (terminal.Terminal, error) { return f, nil }

func (f *fake) call(name string) {
	if len(f.calls) > 0 && f.calls[len(f.calls)-1] == "fini" || name == "init" || name == "fini" {
		f.calls = append(f.calls, name)
	}
}

// behind notes a call that queues output, which a terminal holds a frame for:
// one goes behind the frame it comes with
func (f *fake) behind(name string) {
	if f.call(name); f.flushes == f.asked {
		f.wrong = append(f.wrong, "a "+name+" ahead of its frame")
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

func (f *fake) Flush(cells []terminal.Cell, w, h int) { f.FlushExtras(cells, nil, w, h) }

func (f *fake) SetCluster(n rune, runes string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.named == nil {
		f.named = make(map[rune]string)
	}
	if f.named[n] = runes; runes == "" {
		delete(f.named, n)
	}
	return true
}

func (f *fake) SetLink(n uint32, uri string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.linked == nil {
		f.linked = make(map[uint32]string)
	}
	if f.linked[n] = uri; uri == "" {
		delete(f.linked, n)
	}
	return true
}

func (f *fake) FlushExtras(cells []terminal.Cell, extras [][]core.Extra, w, h int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("flush")
	if w != f.w || h != f.h || len(cells) != w*h {
		f.wrong = append(f.wrong, fmt.Sprintf("a frame %dx%d of %d cells on %dx%d", w, h, len(cells), f.w, f.h))
	}
	f.flushes++
	if f.placed = f.cursor; f.keep {
		f.frames = append(f.frames, slices.Clone(cells))
		var plane [][]core.Extra
		for _, row := range extras {
			plane = append(plane, slices.Clone(row))
		}
		f.planes = append(f.planes, plane)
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
	f.asked = f.flushes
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

func (f *fake) SetCursorShape(s terminal.CursorShape) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("shape")
	f.cursor.Shape, f.shapes = s, append(f.shapes, s)
}

func (f *fake) SetCursorColor(rgb color.RGB, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("color")
	f.colors++
	if f.cursor.Color, f.cursor.Colored = rgb, on; !on {
		f.cursor.Color = color.RGB{}
	}
}

func (f *fake) SetTitle(title string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.behind("title")
	f.titles = append(f.titles, title)
}

func (f *fake) Copy(sel terminal.Selection, text string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.call("copy")
	if f.refuses[sel] {
		return false
	}
	select {
	case f.copied <- fmt.Sprintf("%d %s", sel, text):
	default:
	}
	return true
}

func (f *fake) Bell() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.behind("bell")
	f.rung = append(f.rung, time.Now())
}

// SetKeyReport grants what is asked, answering as a terminal does
func (f *fake) SetKeyReport(r terminal.KeyReport, from terminal.KeySource) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, r.String()+" "+from.String())
	f.PostEvent(terminal.Event{Type: terminal.EventKeyReport, Report: r})
	return nil
}

func (f *fake) PostEvent(ev terminal.Event) {
	select {
	case f.events <- ev:
	default:
	}
}

func (f *fake) AskColors(...terminal.TermColor) { f.asks++ }

func (f *fake) Color(which terminal.TermColor) (c color.RGB, known bool) {
	c, known = f.own[which]
	return c, known
}

func (f *fake) Suspend() error                          { return nil }
func (f *fake) ResizeChan() <-chan terminal.ResizeEvent { return nil }
func (f *fake) ColorMode() terminal.ColorMode           { return f.depth }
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
	n    uint32   // the client's numbers so far
	tabs []uint32 // the sessions of the group, in a tab each
}

// ofTabs is the tree of a server with one group, main, and a tab in it for each of these sessions,
// numbered as they are, that of the one at shown shown; with n the client's number done last
func ofTabs(n uint32, shown int, ids ...uint32) *wire.Tree {
	t := &wire.Tree{N: n}
	if len(ids) == 0 {
		return t
	}
	t.Last, t.Order, t.Groups = 1, []uint32{1}, []wire.Group{{ID: 1, Name: wire.MainGroup, Shown: ids[shown], Tabs: ids}}
	for _, id := range ids {
		t.Tabs = append(t.Tabs, wire.Tab{ID: id, Focus: id, Parts: []wire.Part{{ID: id}}})
		t.Panes = append(t.Panes, wire.Pane{ID: id, Program: "sh"})
	}
	return t
}

// joins has a client driven by a test show the last of these sessions, each in a tab of its own, and
// answers what it asks for that
func joins(c *client, ids ...uint32) {
	shows(c, ofTabs(c.numbers, len(ids)-1, ids...))
}

// shows has it show what a tree has it show, and answers what it asks for that
func shows(c *client, t *wire.Tree) {
	if c.group == 0 && len(t.Groups) > 0 { // as it has one to begin with
		c.group = t.Groups[0].ID
	}
	c.handle(t)
	for id, r := range c.records {
		for r.joins > 0 {
			c.handle(&wire.Attached{Session: id})
		}
	}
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

// hangsUp expects the client to end, with nothing more to say. A play over before that closes the
// connection under a client that has its last key still to take, which says so.
func (s *script) hangsUp() {
	s.t.Helper()
	s.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if got, err := s.r.next(); !errors.Is(err, io.EOF) {
		s.t.Errorf("the client, told to end, sent %#v, %v", got, err)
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

// start answers a client's start, alterm alone with no group there, with
// session id of cols by rows cells, every row of them sent, cells' first
func (s *script) start(id uint32, cols, rows int, cells []core.Cell) {
	s.t.Helper()
	s.greets()
	s.opens(cols, rows, update(id, 0, cols, rows, cells, 0))
	s.gains(id)
	s.expect(&wire.Ack{Session: id, Seq: 0})
}

// A program's question for a selection is answered by that, in the order they are asked: the selection as it is, and
// nothing where it is empty, past 1 MiB or its owner says nothing. What the user pastes meanwhile is the user's. Nothing at
// once, and no selection asked for, is told where the settings are off, nested, and of a pane or in a window without the focus.
func TestAProgramIsToldTheSelectionItAsksFor(t *testing.T) {
	const clip, primary = terminal.SelectionClipboard, terminal.SelectionPrimary
	most := strings.Repeat("a", 1<<20)
	for _, c := range []struct {
		what, steps string // "?n" pane 1 asks for the clipboard as its question n, "!n" for the primary; "n=text" the nth selection asked for has come, and "n" its owner said nothing; "p" the user pastes; "-" the focus goes, and "+" comes
		pane, off   bool   // pane 2 has the focus; the setting is off
		nested      bool
		want        string // what goes to the server, "n:text" an answer and "text" a paste
		sels        []terminal.Selection
	}{
		{what: "asked for", steps: "?1 1=a\tb\ré ?2 2=b", want: "1:a\tb\ré 2:b", sels: []terminal.Selection{clip, clip}},
		{what: "the primary", steps: "!1 1=a", want: "1:a", sels: []terminal.Selection{primary}},
		{what: "asked for twice at once", steps: "?1 !2 1=a 2=b", want: "1:a 2:b", sels: []terminal.Selection{clip, primary}},
		{what: "the second here first", steps: "?1 !2 2=b 1=a", want: "1:a 2:b", sels: []terminal.Selection{clip, primary}},
		{what: "empty", steps: "?1 1= ?2 2=a", want: "1: 2:a", sels: []terminal.Selection{clip, clip}},
		{what: "of an owner that says nothing", steps: "?1 1 ?2 2=a", want: "1: 2:a", sels: []terminal.Selection{clip, clip}},
		{what: "of the most a program is told", steps: "?1 1=" + most + " ?2 2=a" + most, want: "1:" + most + " 2:", sels: []terminal.Selection{clip, clip}},
		{what: "as the user pastes", steps: "?1 p 1=a p", want: "pasted 1:a pasted", sels: []terminal.Selection{clip}},
		{what: "of a pane without the focus", steps: "?1 p", pane: true, want: "1: pasted"},
		{what: "in a window without the focus", steps: "- ?1 + ?2 1=a", want: "1: 2:a", sels: []terminal.Selection{clip}},
		{what: "the focus gone meanwhile", steps: "?1 ?2 - 1=a 2=b", want: "1: 2:", sels: []terminal.Selection{clip, clip}},
		{what: "with the setting off", steps: "?1 p", off: true, want: "1: pasted"},
		{what: "nested", steps: "?1", nested: true, want: "1:"},
	} {
		cfg := unthemed()
		cfg.ProgramPaste = !c.off
		d := newDesk(40, 13)
		d.boards, d.holds = [2]string{"pasted", "pasted"}, true
		var on terminal.Terminal = d
		if c.nested {
			on = d.fake
		}
		cl := newClient(on, io.Discard, cfg)
		focus := uint32(1)
		if c.pane {
			focus = 2
		}
		shows(cl, ofFour(0, focus, false))
		said(cl)
		var got []string
		for _, step := range strings.Split(c.steps, " ") {
			n, _ := strconv.Atoi(strings.Trim(step[:min(len(step), 2)], "?!="))
			switch step[0] {
			case '?', '!':
				cl.handle(arrives(&wire.Asked{Session: 1, N: uint32(n), Sel: map[byte]uint8{'?': core.SelClipboard, '!': core.SelPrimary}[step[0]]}))
			case 'p':
				cl.pasted(clip)
			case '-', '+':
				cl.event(terminal.Event{Type: terminal.EventFocus, Focused: step == "+"})
			default:
				if _, text, has := strings.Cut(step, "="); has && len(text) <= d.pulls[n-1].most {
					d.pulls[n-1].text <- text
				}
				close(d.pulls[n-1].text)
			}
			for more := true; more; {
				select {
				case text := <-cl.pulled():
					cl.pulledIs(text)
				case ev := <-d.events:
					cl.event(ev)
				default:
					more = false
				}
			}
			for _, m := range said(cl) {
				switch m := m.(type) {
				case *wire.Answer:
					got = append(got, fmt.Sprintf("%d:%s", m.N, m.Data))
				case *wire.Input:
					if m.Event.Type == terminal.EventPaste {
						got = append(got, m.Event.Text)
					}
				}
			}
		}
		var asked []terminal.Selection
		for _, p := range d.pulls {
			asked = append(asked, p.sel)
		}
		if says := strings.Join(got, " "); says != c.want || !slices.Equal(asked, c.sels) {
			t.Errorf("%s: the client says %.100q, and asks for %v; want %.100q, %v", c.what, says, asked, c.want, c.sels)
		}
	}
}

// Where the server is an older alterm than the client, or a newer, the strip says what has the two be one, until a key; and
// no more once one that is not has taken that place, while what else it says stays. Which is older the builds' names
// tell: of none nothing is said.
func TestAnOlderServerIsNamedOnTheStrip(t *testing.T) {
	defer func(is string) { core.Build = is }(core.Build)
	core.Build = "v0.44.0"
	key := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x'}
	const is, by, client = "the server is %s, this alterm v0.44.0: `alterm update", "`", " client`"
	older := func(v string) string { return fmt.Sprintf(is, v) + by }
	for alterm, says := range map[string]string{"v0.41.0": older("v0.41.0"), "v0.0.0-20261231054105-fd7b45465b7f": older("before v0.55.0"), "v0.45.0": fmt.Sprintf(is, "v0.45.0") + client, "v0.44.0": "", "?": ""} {
		t.Run(alterm, func(t *testing.T) {
			term := newFake(100, 3)
			hello := func(s *script, alterm string) { // asked again for what is told, as another serves
				t.Helper()
				s.send(&wire.Hello{Alterm: alterm})
				s.expect(&wire.Watch{Reports: true, Hellos: true, Follows: follows, Pins: true})
			}
			played := listen(t, func(s *script) {
				s.greetsAs(alterm)
				s.opens(100, 2, update(1, 0, 100, 2, make([]core.Cell, 200), 0))
				s.gains(1)
				s.expect(&wire.Ack{Session: 1})
				said := " " + says
				if says == "" {
					term.shows(t, "", "", " 1")
					return
				}
				term.shows(t, "", "", said)
				s.send(&wire.Report{Session: 0, At: time.Now().UnixNano(), Text: "2 sessions are back"})
				term.shows(t, "", "", said+"; 2 sessions are back")
				hello(s, "v0.42.0") // another older one
				term.shows(t, "", "", " 2 sessions are back; "+older("v0.42.0"))
				hello(s, "v0.44.0")
				term.shows(t, "", "", " 2 sessions are back")
				hello(s, "v0.43.0")
				term.shows(t, "", "", " 2 sessions are back; "+older("v0.43.0"))
				term.events <- key
				s.expect(&wire.Input{Session: 1, Event: key})
				term.shows(t, "", "", " 1")
				hello(s, "v0.45.0")
				term.shows(t, "", "", " "+fmt.Sprintf(is, "v0.45.0")+client)
				hello(s, "v0.44.0")
				s.send(&wire.Report{Session: 0, At: time.Now().UnixNano(), Text: "a word"})
				term.shows(t, "", "", " a word")
			})
			running(t, term, played)
		})
	}
}

// What the server tells of no one session is said on the strip, behind what it says already, until a key:
// what a start brought back as the client came, and what comes to be while it runs; but nothing of one
// session, whose pane says that, nor what is from before the client's time
func TestWhatAStartBroughtBackIsSaidOnce(t *testing.T) {
	const back, lost = "2 sessions are back of 2", "the sessions are not kept"
	term, at := newFake(100, 3), func(d time.Duration) int64 { return time.Now().Add(d).UnixNano() }
	key := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x'}
	played := listen(t, func(s *script) {
		s.greets()
		s.send(&wire.Report{At: at(-newsFor - time.Minute), Text: "an older start's"}, &wire.Report{At: at(-newsFor / 2), Text: back}, &wire.Report{Session: 1, At: at(0), Text: "ssh ran in it"})
		s.opens(100, 2, update(1, 0, 100, 2, make([]core.Cell, 200), 0))
		s.gains(1)
		s.expect(&wire.Ack{Session: 1})
		term.await(t, back)
		s.send(&wire.Report{At: at(0), Text: lost})
		term.await(t, back+"; "+lost)
		term.PostEvent(key)
		s.expect(&wire.Input{Session: 1, Event: key})
		s.send(update(1, 1, 100, 2, make([]core.Cell, 200), 0))
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		if frame, _ := term.last(); strings.TrimSpace(texts(frame, 100)[2]) != "1" {
			t.Errorf("behind a key the strip shows %q", texts(frame, 100)[2])
		}
		term.PostEvent(terminal.Event{Type: terminal.EventClosed})
		s.hangsUp()
	})
	if err := <-running(t, term, played); err != nil {
		t.Error(err)
	}
	for _, frame := range term.frames {
		if text := strings.Join(texts(frame, 100), "\n"); strings.Contains(text, "older") || strings.Contains(text, "ssh") {
			t.Fatalf("a frame shows\n%s", text)
		}
	}
}

// thisAlterm is what a Hello says that this one is, whatever a test has Build be
var thisAlterm = core.Build

// greets answers a client's Hello as the alterm that it is itself, or greetsAs another, tells it of the tabs
// there are, the last shown, and is told the colors that it draws in
func (s *script) greets() { s.greetsAs("") }

func (s *script) greetsAs(alterm string) {
	s.t.Helper()
	s.expect(&wire.Hello{Alterm: thisAlterm})
	s.send(&wire.Hello{Alterm: alterm})
	s.expect(&wire.Watch{Reports: true, Hellos: true, Follows: follows, Pins: true})
	s.send(ofTabs(0, len(s.tabs)-1, s.tabs...))
	s.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	if m, err := s.r.next(); err != nil || m.Type() != wire.TypeColors {
		s.t.Errorf("the client sent %#v, %v; want its colors", m, err)
	}
}

// opens answers the client's ask for a tab of cols by rows cells with the session u is the first
// update of, as the last of its group
func (s *script) opens(cols, rows int, u *wire.Update) {
	s.t.Helper()
	dir, _ := os.Getwd()
	s.n++
	ask := &wire.Attach{Cols: cols, Rows: rows, Dir: dir, N: s.n}
	if len(s.tabs) > 0 {
		ask.To = 1
	}
	s.expect(ask)
	s.tabs = append(s.tabs, u.Session)
	s.send(&wire.Attached{Session: u.Session, Cols: cols, Rows: rows}, ofTabs(s.n, len(s.tabs)-1, s.tabs...), u)
}

// gains and loses expect the focus of the client's terminal to come to a session, and to leave it, which
// the client then leaves too
func (s *script) gains(id uint32) {
	s.t.Helper()
	s.expect(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventFocus, Focused: true}})
}

func (s *script) loses(id uint32) {
	s.t.Helper()
	s.expect(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventFocus}})
	s.expect(&wire.Detach{Session: id})
}

// turns answers the client's ask to show the tab of a session
func (s *script) turns(id uint32) {
	s.t.Helper()
	s.n++
	s.expect(&wire.Change{N: s.n, Do: wire.TabShow, ID: id})
	s.send(ofTabs(s.n, slices.Index(s.tabs, id), s.tabs...))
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
	return runningOn(t, term, term.open, unthemed(), played)
}

// runningOn is the client of a test on what open gives, with cfg
func runningOn(t *testing.T, term *fake, open func() (terminal.Terminal, error), cfg config.Config, played <-chan struct{}, asks ...Ask) <-chan error {
	ended, result := make(chan struct{}), make(chan error, 1)
	go func() {
		defer close(ended)
		result <- Run(open, cfg, append(asks, Ask{})[0])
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
// that shows it is flushed, its cursor placed ahead of it
func TestUpdatesAreAppliedAndAcknowledgedInOrder(t *testing.T) {
	const cols, rows = 6, 3
	term := newFake(cols, rows+1)
	screen := make([]core.Cell, cols*rows)
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, screen)
		for seq := uint32(1); seq < 40; seq++ {
			y := int(seq) % rows
			screen[y*cols+int(seq)%cols] = core.Cell{Rune: rune('a' + seq%26), Fg: color.RGB{R: uint8(seq)}}
			cursor := terminal.Cursor{X: int(seq) % cols, Y: y, Visible: true, Shape: terminal.CursorShape(seq % 7)}
			u := update(1, seq, cols, rows, screen, core.ModeCursorVisible)
			u.Dirty = []uint64{1 << y}
			u.State.CursorX, u.State.CursorY, u.State.Cursor = int32(cursor.X), int32(cursor.Y), uint8(cursor.Shape)
			s.send(u)
			s.expect(&wire.Ack{Session: 1, Seq: seq})
			if frame, n := term.last(); len(frame) < cols*rows || !slices.Equal(frame[:cols*rows], screen) {
				t.Errorf("update %d acknowledged with frame %d not showing it", seq, n)
			}
			term.mu.Lock()
			if term.placed != cursor {
				t.Errorf("update %d's frame was flushed with the cursor %+v, want %+v", seq, term.placed, cursor)
			}
			term.mu.Unlock()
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
		s.greets()
		s.opens(4, 1, update(1, 0, 4, 1, make([]core.Cell, 4), 0))
		s.gains(1)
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

// A server that goes away ends the client, saying so, one that lets go of it in the
// server's words and no others, a terminal that is gone in those of what failed, and an
// interrupt from elsewhere in none, each with the terminal left as it was found: given
// back once, and drawn on no more
func TestAClientThatEndsLeavesTheTerminalAsFound(t *testing.T) {
	fails := func(err error) func(*script, *fake) {
		return func(s *script, term *fake) {
			term.PostEvent(terminal.Event{Type: terminal.EventError, Err: err})
			s.r.next() // until the client is gone
		}
	}
	for name, c := range map[string]struct {
		end  func(s *script, term *fake)
		says string
	}{
		"the server went away":    {func(*script, *fake) {}, "the server went away"},
		"the server let go of it": {func(s *script, _ *fake) { s.send(&wire.Error{Text: "another version serves now"}) }, "another version serves now"},
		"its terminal hung up":    {fails(io.EOF), "the terminal is gone"},
		"a write to it failed":    {fails(syscall.EIO), "the terminal is gone: input/output error"},
		"an interrupt": {func(s *script, _ *fake) {
			self, _ := os.FindProcess(os.Getpid())
			self.Signal(os.Interrupt)
			s.r.next()
		}, "<nil>"},
	} {
		t.Run(name, func(t *testing.T) {
			term := newFake(4, 2)
			played := listen(t, func(s *script) {
				s.start(1, 4, 1, make([]core.Cell, 4))
				c.end(s, term)
			})
			select {
			case err := <-running(t, term, played):
				if fmt.Sprint(err) != c.says {
					t.Errorf("the client ended with %v, want %s", err, c.says)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the client did not end")
			}
			term.mu.Lock()
			defer term.mu.Unlock()
			if want := []string{"init", "fini"}; !slices.Equal(term.calls, want) {
				t.Errorf("the terminal was called %v, want %v", term.calls, want)
			}
		})
	}
}

// Keys bound after the prefix run their commands, a key bound to none is
// dropped, and the prefix pressed twice and every other key are the program's; a
// modifier alone, the program's too, leaves the prefix leading
func TestTheBindingsRunTheirCommands(t *testing.T) {
	char := func(r rune) terminal.Event { return keyOf(terminal.KeyRune, r) }
	const cols, rows = 30, 3
	term := newFake(cols, rows+1)
	post := func(evs ...terminal.Event) {
		for _, ev := range evs {
			term.events <- ev
		}
	}
	blank := func(id, seq uint32) *wire.Update { return update(id, seq, cols, rows, make([]core.Cell, cols*rows), 0) }
	joined := func(s *script, id uint32) {
		s.expect(&wire.Attach{Session: id, Cols: cols, Rows: rows})
		s.send(&wire.Attached{Session: id, Cols: cols, Rows: rows}, blank(id, 1))
		s.expect(&wire.Ack{Session: id, Seq: 1})
	}
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, make([]core.Cell, cols*rows))
		post(terminal.Event{Type: terminal.EventFocus})
		s.expect(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventFocus}})
		post(char('a'))
		s.expect(&wire.Input{Session: 1, Event: char('a')})
		post(prefix, prefix)
		s.expect(&wire.Input{Session: 1, Event: prefix})
		post(prefix, char('o'), prefix, char('c'))
		s.opens(cols, rows, blank(2, 1))
		s.expect(&wire.Detach{Session: 1})
		s.expect(&wire.Ack{Session: 2, Seq: 1})
		post(prefix, char('s'))
		term.await(t, "2  sh")
		post(keyOf(terminal.KeyLeftShift, 0), keyOf(terminal.KeyUp, 0), keyOf(terminal.KeyUp, 0), keyOf(terminal.KeyKPEnter, 0)) // the first tab's pane
		s.n++
		s.expect(&wire.Change{N: s.n, Do: wire.PaneFocus, ID: 1})
		s.turns(1)
		s.expect(&wire.Detach{Session: 2})
		joined(s, 1)
		post(prefix, char('n'))
		s.turns(2)
		s.expect(&wire.Detach{Session: 1})
		joined(s, 2)
		seven := keyOf(terminal.KeyRune, '7')
		seven.Shifted, seven.Text, seven.Modifiers = '&', "&", terminal.ModShift
		post(prefix, keyOf(terminal.KeyLeftShift, 0), seven)
		s.expect(&wire.Input{Session: 2, Event: keyOf(terminal.KeyLeftShift, 0)})
		s.n++
		s.expect(&wire.Kill{Session: 2, N: s.n})
		s.tabs = s.tabs[:1]
		s.send(ofTabs(s.n, 0, 1), &wire.Exited{Session: 2})
		joined(s, 1)
		post(prefix, char('d'))
		s.hangsUp()
	})
	select {
	case err := <-runningOn(t, term, term.open, set(t, "[keys.pane]\nclose = \"prefix &\"\n"), played):
		if err != nil {
			t.Errorf("the client ended with %v, told to", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the client did not end as it was told to")
	}
}

// Over the list of sessions the keys bound to choose, to show and to leave act
// with no prefix, the one that asked for the list among them, and no other key
// does; with no list they are the program's, though no prefix leads a command
func TestTheListIsWorkedByTheKeysBoundToIt(t *testing.T) {
	const cols, rows = 60, 4
	term := newFake(cols, rows+1)
	f2, enter, escape, q := keyOf(terminal.KeyF2, 0), keyOf(terminal.KeyEnter, 0), keyOf(terminal.KeyEscape, 0), keyOf(terminal.KeyRune, 'q')
	down := keyOf(terminal.KeyDown, 0)
	down.Modifiers = terminal.ModShift
	cfg := unthemed()
	cfg.Prefix, cfg.Keys[config.AfterPrefix] = config.Chord{}, config.Keys{config.CommandList: {{Key: terminal.KeyF2}}, config.CommandKeys: {{Key: terminal.KeyF9}}}
	cfg.Keys[config.OverList] = config.Keys{config.CommandLineDown: {{Key: terminal.KeyDown, Mods: terminal.ModShift}}, config.CommandListChoose: {{Key: terminal.KeyEnter}},
		config.CommandListLeave: {{Key: terminal.KeyRune, Rune: 'q'}, {Key: terminal.KeyF3}}}
	cells := make([]core.Cell, cols*rows)
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, cells)
		s.tabs = []uint32{1, 2, 3}
		s.send(ofTabs(s.n, 0, s.tabs...))
		list := func(keys ...terminal.Event) {
			t.Helper()
			term.events <- f2
			term.await(t, "groups, tabs and panes")
			for _, ev := range keys {
				term.events <- ev
			}
		}
		for _, leaves := range []terminal.Event{q, keyOf(terminal.KeyF3, 0), f2} {
			list(escape, keyOf(terminal.KeyRune, 'j'), leaves)
			for _, ev := range []terminal.Event{enter, q} {
				term.events <- ev
				s.expect(&wire.Input{Session: 1, Event: ev})
			}
		}
		list(down, down, down, down, down, enter) // from the pane shown to the last tab's, past which there is none
		s.expect(&wire.Change{N: 2, Do: wire.PaneFocus, ID: 3})
		s.expect(&wire.Change{N: 3, Do: wire.TabShow, ID: 3})
		s.send(&wire.Error{Text: "no pane 3", N: 2}, &wire.Error{Text: "no tab 3", N: 3}) // it ended meanwhile
		term.await(t, "no tab 3")
		term.events <- enter
		s.expect(&wire.Input{Session: 1, Event: enter})
	})
	runningOn(t, term, term.open, cfg, played)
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

// The terminal reports keys in full always and their releases while the shown
// program's key flags ask for them, and a key the client takes keeps its
// repeats and release from it, however the holds overlap; one the program saw
// pressed is released to it over the list too
func TestKeyReleasesAreTheProgramsWhereItAsks(t *testing.T) {
	term := newFake(4, 3)
	const press, repeat, release = terminal.KeyPress, terminal.KeyRepeat, terminal.KeyRelease
	acts := func(ev terminal.Event, as ...terminal.KeyAction) (evs []terminal.Event) {
		for _, a := range as {
			ev.Action = a
			evs = append(evs, ev)
		}
		return evs
	}
	a, x, n, ctrl := keyOf(terminal.KeyRune, 'a'), keyOf(terminal.KeyRune, 'x'), keyOf(terminal.KeyRune, 'n'), keyOf(terminal.KeyLeftCtrl, 0)
	reports := func() []string {
		term.mu.Lock()
		defer term.mu.Unlock()
		return slices.Clone(term.reports)
	}
	full, releases := "Presses|Full Console|Protocol|Host", "Releases|Full Console|Protocol|Host"
	cells := make([]core.Cell, 8)
	played := listen(t, func(s *script) {
		s.start(1, 4, 2, cells)
		u := update(1, 1, 4, 2, cells, 0)
		u.State.Keys = keyReleases | 1
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		if got := reports(); !slices.Equal(got, []string{full, releases}) {
			t.Errorf("a program asking for releases: the terminal was asked %q", got)
		}
		for _, ev := range slices.Concat(acts(a, press, release), acts(ctrl, press), acts(prefix, press, repeat), acts(ctrl, release),
			acts(n, press), acts(prefix, release), acts(n, repeat, release), acts(x, press, repeat, release)) {
			term.events <- ev
		}
		for _, ev := range slices.Concat(acts(a, press, release), acts(ctrl, press, release), acts(x, press, repeat, release)) {
			s.expect(&wire.Input{Session: 1, Event: ev})
		}
		for _, ev := range slices.Concat(acts(ctrl, press), acts(prefix, press, release), acts(keyOf(terminal.KeyRune, 's'), press)) {
			term.events <- ev
		}
		s.expect(&wire.Input{Session: 1, Event: ctrl})
		term.await(t, "\u258c")
		for _, ev := range slices.Concat(acts(ctrl, release), acts(x, press, release), acts(keyOf(terminal.KeyEscape, 0), press, release)) {
			term.events <- ev
		}
		s.expect(&wire.Input{Session: 1, Event: acts(ctrl, release)[0]})
		s.send(update(1, 2, 4, 2, cells, 0))
		s.expect(&wire.Ack{Session: 1, Seq: 2})
		if got := reports(); !slices.Equal(got, []string{full, releases, full}) {
			t.Errorf("a program no longer asking: the terminal was asked %q", got)
		}
	})
	running(t, term, played)
}

// While a tab is synced the terminal tells of each release, as a program in another pane than that with the focus may ask for
// them, and it goes where the press did
func TestKeyReleasesAreAskedForWhileATabIsSynced(t *testing.T) {
	c, d := windowed(unthemed(), 0)
	for i, synced := range []bool{false, true, false} {
		tree := ofFour(uint32(i), 1, false)
		for j := range tree.Panes {
			tree.Panes[j].Synced = synced
		}
		c.handle(arrives(tree))
		said(c)
		for _, act := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease} {
			ev := keyOf(terminal.KeyRune, 'x')
			ev.Action = act
			c.event(ev)
		}
		told := len(said(c))
		if asked := strings.HasPrefix(d.reports[len(d.reports)-1], "Releases"); asked != synced || told != map[bool]int{false: 1, true: 2}[synced] {
			t.Errorf("with the tab synced %v the terminal is asked for %q, and the server told of %d of a press and a release", synced, d.reports[len(d.reports)-1], told)
		}
	}
}

// In the legacy form a terminal alterm is nested in is asked nothing of its keys,
// whatever the program shown asks, and the bytes a layout that is not Latin sends lead
// and run a command; a window's keys come in full all the same
func TestTheLegacyFormAsksNothingOfTheOuterTerminalsKeys(t *testing.T) {
	cfg := unthemed()
	cfg.KeyForm = config.KeysLegacy
	cfg.Keys[config.AfterPrefix][config.CommandNew] = []config.Chord{{Key: terminal.KeyRune, Rune: 'c'}, {Key: terminal.KeyRune, Rune: 'с'}} // then Cyrillic
	term := newFake(4, 3)
	c := newClient(term, io.Discard, cfg)
	joins(c, 1)
	u := update(1, 0, 4, 2, make([]core.Cell, 8), 0)
	u.State.Keys = keyReleases | 1
	c.handle(arrives(u))
	said(c)
	for _, ev := range []terminal.Event{{Key: terminal.KeyCtrlB}, {Key: terminal.KeyRune, Rune: 'с'}} {
		ev.Type = terminal.EventKey
		c.event(ev)
	}
	if ms := said(c); len(term.reports) > 0 || len(ms) != 1 || ms[0].Type() != wire.TypeAttach {
		t.Errorf("nested, the terminal is asked for %q, and the prefix and a key send the server %v; want nothing asked and an Attach", term.reports, ms)
	}
	if _, d := windowed(cfg, 0); len(d.reports) != 1 {
		t.Errorf("the window is asked for %q, want its keys in full once", d.reports)
	}
}

// asked is a host that keeps what it is asked to report of each key; a guard asked for one
// is no error
type asked struct {
	terminal.Host
	keys []terminal.KeyReport
}

func (h *asked) Size() (int, int)              { return 40, 2 }
func (h *asked) ColorMode() terminal.ColorMode { return terminal.ColorModeTrueColor }
func (h *asked) SetPointerMode(bool, bool)     {}
func (h *asked) SetKeyReport(r terminal.KeyReport, _ terminal.KeySource) error {
	h.keys = append(h.keys, r)
	return nil
}

// As a guard ends another is asked for, and with it the keys in full, which a console
// reports under one alone; past the last, neither, and the strip is to say why that ended
func TestAnotherGuardIsAskedForToABound(t *testing.T) {
	h := &asked{}
	c := newClient(terminal.NewWithHost(h), io.Discard, unthemed())
	for n := 1; n <= guardsMost+2; n++ {
		c.event(terminal.Event{Type: terminal.EventGuardLost, Err: errors.New("terminal: the guard ended: killed")})
		says := ""
		if n > guardsMost {
			says = "if alterm is killed this terminal needs `reset`: the guard ended: killed"
		}
		keys := slices.Repeat([]terminal.KeyReport{terminal.KeyReportFull}, 1+min(n, guardsMost))
		if c.message != says || c.owed != (says != "") || !slices.Equal(h.keys, keys) {
			t.Fatalf("after %d guards the strip is to say %q, a frame owed %v, the keys asked for as %v; want %q and %v", n, c.message, c.owed, h.keys, says, keys)
		}
	}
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
	err = Run(newFake(4, 2).open, unthemed(), Ask{})
	if err == nil || !strings.HasSuffix(err.Error(), ": the port is taken") {
		t.Errorf("the client ended with %v", err)
	}
}

// ofFour is a tree of a group with a tab of four panes, 1 beside 2 over 3 beside 4, the focus on one of
// them, which fills the tab or not, and with a tab of pane 5
func ofFour(n, focus uint32, fill bool) *wire.Tree {
	const half = wire.Whole / 2
	t := ofTabs(n, 0, 1, 5)
	t.Tabs[0] = wire.Tab{ID: 1, Focus: focus, Fill: fill, Parts: []wire.Part{{ID: 1, Of: 2}, {ID: 1, Share: half}, {ID: 2, Share: half, Of: 2, Down: true}, {ID: 2, Share: half},
		{ID: 3, Share: half, Of: 2}, {ID: 3, Share: half}, {ID: 4, Share: half}}}
	for id := uint32(2); id < 5; id++ {
		t.Panes = append(t.Panes, wire.Pane{ID: id, Program: "vim", Title: "a title", Wrote: true, Rang: id == 3})
	}
	return t
}

// Whatever bytes a server sends, the client neither panics nor draws past its
// screen, scrolled back, selecting, zooming and pointing at links as it goes: each frame
// is the terminal's size, and the cursor on it
func FuzzAnyBytesFromAServer(f *testing.F) {
	cells := make([]core.Cell, 20*8)
	for i := range cells {
		cells[i] = core.Cell{Rune: rune('a' + i%26)}
	}
	moved := update(1, 1, 20, 8, cells, core.ModeCursorVisible|core.ModeMouseClick)
	moved.Scrolled, moved.Dirty, moved.State.CursorX, moved.State.CursorY, moved.State.Bells = 2, []uint64{0xce}, 19, 7, 1
	moved.State.Lines, moved.State.History, moved.Wraps, moved.State.Mark = 30, 30, []uint64{0x5}, core.MarkLine
	alike, one := ofFour(0, 2, false), ofTabs(0, 0, 1) // synced, and a shell's own at a line that is edited
	for i := range alike.Panes {
		alike.Panes[i].Synced = true
	}
	one.Panes[0].Synced = true
	recut := update(1, 2, 10, 8, cells, 0) // half as wide, its lines numbered anew
	recut.State.Lines, recut.State.History, recut.Wraps = 1<<32+60, 60, []uint64{0x55}
	links := slices.Repeat([]core.Extra{{Link: 3}}, len(cells))
	moved.State.Copies, moved.State.Colors = 2, 3
	moved.Planes, moved.Extra = []uint64{0x42}, func(int) []core.Extra { return links }
	var stream []byte
	for _, m := range []wire.Message{
		ofTabs(0, 0, 1), &wire.Attached{Session: 1, Cols: 20, Rows: 8}, update(1, 0, 20, 8, cells, core.ModeCursorVisible), moved,
		&wire.Fetched{Session: 1, Kind: wire.FetchLink, N: 3, Data: "http://a \x00\xff\u202e"},
		&wire.Fetched{Session: 1, Kind: wire.FetchSelection, Set: 2, Data: "a selection"},
		&wire.Fetched{Session: 1, Kind: wire.FetchSelection, N: 1, Set: 1, Data: "one not taken"},
		&wire.Fetched{Session: 1, Kind: wire.FetchColors, Set: 3, Data: strings.Repeat("\x01\x02\x03\x01", 258)},
		&wire.Rows{Session: 1, Row: -8, Cols: 20, Lines: 31, Wraps: []uint64{0x3}, Cells: cells, Planes: []uint64{0x81}, Extras: links},
		recut, &wire.Rows{Session: 1, Row: -60, Cols: 10, Lines: 1<<32 + 60, Wraps: []uint64{0x5555}, Cells: slices.Repeat(cells, 4)[:600]},
		&wire.Title{Session: 1, Text: "a ti\u0301tle \U0001f469\u200d\U0001f680"}, ofFour(0, 1, false), &wire.Attached{Session: 2, Cols: 3, Rows: 2}, update(2, 0, 3, 2, cells, 0),
		&wire.Facts{Pane: wire.Pane{ID: 1, Command: wire.Command{Mark: core.MarkOutput, Status: -1, Began: 1}}},
		alike, ofFour(1, 2, true), ofFour(2, 3, false), &wire.Attached{Session: 3}, &wire.Attached{Session: 4}, update(3, 0, 20, 8, cells, core.ModeReverseScreen), update(4, 0, 2, 9, cells, 0), ofTabs(3, 1, 1, 2, 3),
		&wire.Found{Session: 1, N: 1, Found: true, Lines: 30, First: wire.Spot{Row: -9, X: 3}, Last: wire.Spot{Row: -7, X: 40}},
		&wire.Found{Session: 1, N: 2, Lines: 31}, &wire.Found{Session: 1, N: 3, Found: true, Lines: 30, First: wire.Spot{Row: -9, X: 3}, Status: 1},
		&wire.Found{Session: 1, N: 4, Found: true, Lines: 30, First: wire.Spot{Row: 4}, Status: -1}, &wire.Found{Session: 1, N: 5, Found: true, Lines: 1<<32 + 60, First: wire.Spot{Row: 2, X: 90}},
		&wire.Report{Text: "1 session is back"}, &wire.Report{Session: 1, At: 1 << 62, Text: "sh ran in it"}, &wire.Asked{Session: 1, N: 1}, &wire.Asked{Session: 1, N: 2, Sel: core.SelPrimary}, &wire.Asked{Session: 9, Sel: 9},
		&wire.Hello{Alterm: "v0.1.0"}, &wire.Fetched{Session: 1, Kind: wire.FetchLine, N: 1, Data: "a\x1b\nb"}, &wire.Found{Session: 1, N: 1, Lines: 1 << 32},
		&wire.Exited{Session: 1}, &wire.Error{Text: "no"}, &wire.Error{Text: "no", N: 1}, ofTabs(4, 0),
	} {
		frame := wire.Append(nil, m)
		f.Add(frame, uint8(0))
		stream = append(stream, frame...)
	}
	f.Add([]byte{1, 0, 0, 0, 0, 1, 0, 0, 0}, uint8(0)) // a frame of no type, then one cut short
	prompt := update(1, 1, 20, 8, cells, core.ModeCursorVisible|core.ModeBracketedPaste)
	prompt.State.Mark, prompt.State.CursorY = core.MarkLine, 7
	runs := update(1, 1, 20, 8, cells, core.ModeCursorVisible)
	runs.State.Mark, runs.State.Commands = core.MarkOutput, 1
	var edited []byte // a shell's line, said to begin, answered and run
	for i, m := range slices.Concat([]wire.Message{ofTabs(0, 0, 1), &wire.Attached{Session: 1, Cols: 20, Rows: 8}, prompt}, slices.Repeat([]wire.Message{&wire.Line{Session: 1, N: -1}, prompt, &wire.Found{Session: 1, Found: true, First: wire.Spot{Row: 7, X: 2}},
		&wire.Line{Session: 1, X: 3, Text: "a \u202eb\n\x1b"}, &wire.Line{Session: 1, N: 1, X: 90, Text: strings.Repeat("\u6f22", 99)}, prompt, &wire.Line{Session: 1, N: 2}, one, prompt, &wire.Line{Session: 1, N: -1}, ofTabs(0, 0, 1), runs}, 40)) {
		if found, ok := m.(*wire.Found); ok {
			m = &wire.Found{Session: 1, N: uint32(i / 3), Found: true, First: found.First}
		}
		edited = wire.Append(edited, m)
	}
	left := func(x, y int, action terminal.MouseAction) terminal.Event {
		return pointer(x, y, terminal.MouseBtnLeft, action, 0)
	}
	over := pointer(3, 1, terminal.MouseBtnNone, terminal.MouseActionMove, 0)
	acts := []terminal.Event{{}, {}, over, over, {Type: terminal.EventMouseLeave}, over, pointer(3, 1, terminal.MouseBtnLeft, terminal.MouseActionPress, terminal.ModCtrl|terminal.ModShift),
		pointer(3, 1, terminal.MouseBtnWheelUp, terminal.MouseActionPress, 0), chord('-', terminal.ModCtrl),
		left(1, 2, terminal.MouseActionPress), left(11, 0, terminal.MouseActionDrag), {}, left(2, 4, terminal.MouseActionDrag), {},
		left(2, 4, terminal.MouseActionRelease), prefix, keyOf(terminal.KeyPageUp, 0),
		left(5, 1, terminal.MouseActionPress), left(5, 1, terminal.MouseActionRelease), left(5, 1, terminal.MouseActionPress),
		left(5, 1, terminal.MouseActionRelease), keyOf(terminal.KeyHome, 0), prefix, keyOf(terminal.KeyRune, 'y'),
		pointer(3, 1, terminal.MouseBtnWheelDown, terminal.MouseActionPress, terminal.ModShift),
		pointer(3, 1, terminal.MouseBtnWheelUp, terminal.MouseActionPress, terminal.ModCtrl|terminal.ModShift), {}, chord('0', terminal.ModCtrl)}
	for _, k := range strings.Fields("ctrl_b [ V k . ctrl_u w $ . g . e page_down ctrl_shift_f a . enter . n . N G v h . b y . ctrl_b / b backspace c enter . j escape ctrl_b [ L v 0 M ctrl_d q") {
		if ev := (terminal.Event{}); k != "." { // for which a message comes alone
			ev = stroke(f, k)
			acts = append(acts, ev)
		} else {
			acts = append(acts, ev, left(4, 1, terminal.MouseActionPress), left(2, 0, terminal.MouseActionDrag))
		}
	}
	for _, l := range strings.Split(paneKeys, "\n") { // each of the tree's commands, and what is typed to those that ask
		if _, k, is := strings.Cut(l, ` = "`); is && !strings.HasPrefix(l, "detach") {
			for _, k := range []string{strings.TrimSuffix(k, `"`), "y", "enter", "f12", "enter"} {
				acts = append(acts, stroke(f, k))
			}
		}
	}
	for x := range 24 { // and the pointer on panes, the lines between them and the tabs
		acts = append(acts, left(x/2, x%5, terminal.MouseActionPress), left(11-x/2, 4-x%5, terminal.MouseActionDrag), left(x/2, x%4, terminal.MouseActionDrag),
			left(x/3, x%5, terminal.MouseActionRelease), pointer(x/2, x%5, terminal.MouseBtnWheelUp, terminal.MouseActionPress, 0))
	}
	for from := range 8 { // and with a row for the strip or none
		f.Add(stream, uint8(from*32))
		f.Add(stream, uint8(from*32+1))
		f.Add(edited, uint8(from*32+4))
	}
	acts = append(acts, prefix, stroke(f, "H"), stroke(f, "H"), prefix, stroke(f, "#"), stroke(f, "down"), stroke(f, "y"), prefix, stroke(f, "#"), stroke(f, "enter"))
	cfg, drawn := set(f, paneKeys), set(f, "clipboard.program_paste = true\nkeys.repeats = [\"layout.swap_left\", \"clipboard.list\"]\n"+strings.Replace(paneKeys, "\"alt_shift_h\"", "[\"prefix H\", \"alt_shift_h\"]", 1)+"[keys.clipboard]\nlist = \"prefix #\"\n[clipboard]\nkept = 3\nkept_bytes = 20\n[line]\nedit = \"vi\"\n[panes]\ndim = true\nground = \"#14202c\"\nlabel = [\"program\", \"dir\"]\nprompt_failed = { ground = \"#4a1212\" }\n[strip]\nright = [{ text = \"{status}{ took}\" }, { began = \"%S\", when = \"runs\" }, { text = \"{mode}{ keys}\" }]\nended = { mark = \"*\" }\n"+
		"[cursor]\ncolor = \"#ffb000\"\nblink = \"always\"\npane_unfocused = { shape = \"block\", color = \"#555555\" }\nwindow_unfocused = { shape = \"hollow\", color = \"#555555\" }\n")
	cfg.Links.Schemes, drawn.Links.Schemes = nil, nil // no opener runs
	f.Fuzz(func(t *testing.T, data []byte, at uint8) {
		from := int(at) * len(acts) / 256
		term := newDesk(12, 5)
		term.keep, term.refuses[terminal.SelectionPrimary] = false, true
		cfg := cfg
		if from/4%2 == 1 {
			cfg = drawn
		}
		cfg.Strip.Row, cfg.Strip.Top = config.Row(from%2), from/2%2 == 1
		c := newClient(term, io.Discard, cfg)
		draw := func() {
			n := len(term.wrong)
			if c.draw(); len(term.events) > 0 { // a zoom that waited came in it, whose grid is told next
				term.wrong = term.wrong[:n]
			}
		}
		r := &reader{src: bytes.NewReader(data), buf: make([]byte, 0, 1<<16)}
		for i := 0; !c.done; i++ {
			m, err := r.next()
			if err != nil || c.handle(m) != nil || c.done {
				break
			}
			if ev := acts[(from+i)%len(acts)]; ev.Type == terminal.EventKey && ev.Key == terminal.KeyNone {
				c.creep() // the edge's timer
			} else {
				c.event(ev)
			}
			if i%3 == int(data[0])%3 { // what goes by a shell's marks, and at times its answers come to it
				c.command(c.focus, config.CommandPromptPrev+config.Command((i/3+from)%7))
			}
			for len(term.events) > 0 { // the grid a zoom left
				c.event(<-term.events)
			}
			if i%4 == 3 {
				c.dues()
				c.tired()
			}
			if i%5 == 4 {
				c.command(c.focus, config.CommandCursorFind)
			}
			if i%7 == 6 && len(c.pulls) > 0 { // a selection asked for is here
				c.pulledIs(<-c.pulled())
			}
			draw()
			for _, s := range c.sessions { // the frame waits for no rows and no colors, nor a motion
				s.since, s.joined, s.colored = time.Time{}, time.Time{}, time.Time{}
				if s.mode != nil {
					s.mode.since = time.Time{}
				}
			}
			draw()
			if c.out = c.out[:0]; i%3 > 0 && len(c.asks) > 0 && !c.done { // and at times it did what it was asked, which changed nothing
				if err := c.handle(&wire.Tree{N: c.numbers, Order: c.tree.Order, Last: c.tree.Last}); err != nil {
					t.Fatal(err)
				}
			}
			if c.held != nil && !c.held.shown || c.lit != nil && !c.lit.shown {
				t.Fatal("a button is held, or a link lit, in a pane that is not shown")
			}
			once := map[uint32]bool{}
			for i, s := range c.panes { // no pane is drawn twice, nor over another
				if at := s.pane.Place; once[s.id] || !s.shown || at.W < 1 || at.H < 1 || slices.ContainsFunc(c.panes[:i], func(of *session) bool {
					to := of.pane.Place
					return at.X < to.X+to.W && to.X < at.X+at.W && at.Y < to.Y+to.H && to.Y < at.Y+at.H
				}) {
					t.Fatalf("pane %d of %d is drawn at %+v", s.id, len(c.panes), at)
				}
				once[s.id] = true
			}
		}
		if len(term.wrong) > 0 {
			t.Fatalf("the client drew %v", term.wrong)
		}
	})
}

// A frame's making at 240x66, as a client makes one for each update of the session shown: the update parsed
// and applied and the frame composed, one row changed or every row, under a selection, scrolled back half a
// page, with a link marked, with colors set by the program or the settings, underlines colored by index and
// the screen reversed; and of a pane beside three others, the one with the focus or another, dimmed or not
func BenchmarkFrame(b *testing.B) {
	const w, h, lines = 240, 66, 1000
	linked := func(cl *client, s *session) { // the pointer over a link on the first row
		s.uris, cl.at = map[uint32]string{1: "http://a"}, [2]int{0, 0}
	}
	colored := func(_ *client, s *session) { // a theme's: an index, and its own colors
		s.screen.Palette = &view.Palette{1: 1 << 24, 256: 1 << 24, 257: 1 << 24}
	}
	for _, c := range []struct {
		name         string
		changed      int
		composeEvery bool
		set          func(cl *client, s *session)
	}{{"one row", 1, false, nil}, {"every row", h - 1, false, nil}, {"one row, every row composed", 1, true, nil},
		{"one row, a selection", 1, false, func(cl *client, s *session) {
			s.sel = &selection{cells: view.Selection{Start: view.Spot{Line: lines, X: 3}, End: view.Spot{Line: lines + 20, X: 50}},
				some: true, making: true}
		}},
		{"one row, scrolled back", 1, false, func(cl *client, s *session) {
			hist := &s.screen.History
			s.screen.Back, hist.First = (h-1)/2, lines-h
			for range h {
				hist.Lines = append(hist.Lines, view.Line{Cells: make([]core.Cell, w)})
			}
		}},
		{"one row, a link", 1, false, linked},
		{"every row, a link", h - 1, false, linked},
		{"one row, colors set", 1, false, colored},
		{"every row, colors set", h - 1, false, colored},
		{"one row, the settings' colors set", 1, false, nil},
		{"every row, the settings' colors set", h - 1, false, nil},
		{"one row, underlines by index", 1, false, colored},
		{"every row, underlines by index", h - 1, false, colored},
		{"one row, reversed", 1, false, nil},
		{"every row, reversed", h - 1, false, nil},
		{"every row, in the mode", h - 1, false, (*client).enter},
		{"one row, of one of four panes", 1, false, nil},
		{"every row, of one of four panes", h / 2, false, nil},
		{"one row, of another of four panes", 1, false, nil},
		{"every row, of another of four panes", h / 2, false, nil},
		{"one row, dimmed, of another of four panes", 1, false, nil},
		{"every row, dimmed, of another of four panes", h / 2, false, nil},
	} {
		b.Run(c.name, func(b *testing.B) {
			term, cfg := newDesk(w, h), unthemed()
			term.keep = false
			var on terminal.Terminal = term.fake
			if strings.Contains(c.name, "the settings'") { // in the window, a theme's
				on, cfg.Colors = term, config.Colors{Foreground: color.RGB{R: 1}, Background: color.RGB{G: 1}, Palette: [16]color.RGB{1: {B: 1}}}
			}
			cfg.Panes.Dim = strings.Contains(c.name, "dimmed")
			cl := newClient(on, io.Discard, cfg)
			joins(cl, 1)
			w, high, of := w, h-1, uint32(1)
			if strings.HasSuffix(c.name, "four panes") {
				shows(cl, ofFour(0, 1, false))
				for _, s := range cl.panes {
					at := s.pane.Place
					cl.handle(arrives(update(s.id, 0, at.W, at.H, slices.Repeat([]core.Cell{{Rune: 'x'}}, at.W*at.H), 0)))
				}
				if strings.Contains(c.name, "another") {
					of = 2
				}
				w, high = cl.find(of).pane.Place.W, cl.find(of).pane.Place.H
			}
			cells := make([]core.Cell, w*high)
			for i := range cells {
				cells[i] = core.Cell{Rune: rune('a' + i%26), Fg: color.RGB{R: uint8(i)}}
				if strings.HasSuffix(c.name, "colors set") || strings.HasSuffix(c.name, "reversed") {
					cells[i] = core.Cell{Rune: rune('a' + i%26), Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
				}
			}
			u := update(of, 0, w, high, cells, core.ModeCursorVisible)
			if strings.HasSuffix(c.name, "reversed") {
				u.State.Modes |= core.ModeReverseScreen
			}
			if strings.HasSuffix(c.name, "a link") {
				u.Planes, u.Extra = []uint64{1}, func(int) []core.Extra {
					return append(slices.Repeat([]core.Extra{{Link: 1}}, 40), make([]core.Extra, w-40)...)
				}
			}
			u.State.Lines, u.State.History = lines, lines
			u.Dirty = make([]uint64, (high+63)>>6)
			for y := range min(c.changed, high) {
				u.Dirty[y>>6] |= 1 << (y & 63)
			}
			if strings.HasSuffix(c.name, "by index") {
				u.Planes, u.Extra = u.Dirty, func(int) []core.Extra {
					return append(slices.Repeat([]core.Extra{{Under: color.RGB{R: 1}, Kind: core.UnderIndex}}, 40), make([]core.Extra, w-40)...)
				}
			}
			_, payload, _, _ := wire.Next(wire.Append(nil, u))
			var kept wire.Update
			kept.Parse(payload)
			cl.handle(&kept)
			if c.set != nil {
				c.set(cl, cl.sessions[0])
			}
			cl.draw()
			b.ReportAllocs()
			for b.Loop() {
				kept.Parse(payload)
				cl.handle(&kept)
				if c.composeEvery {
					cl.focus.pane.Damage(nil, 1)
				}
				cl.draw()
				cl.out = cl.out[:0]
			}
			if cl.owed {
				b.Fatal("no frame was drawn")
			}
		})
	}
}

// desk is a window of the test's own: the fake terminal with the system's
// selections, a paste of one posted as the window posts it, and in as many pixels as it
// opened in, whatever size its text is given, the grid that follows posted too
type desk struct {
	*fake
	boards     [2]string
	wide, high int       // its pixels
	density    float64   // and how many of them a dp is
	cell       float64   // a line's height in dp
	sizes      []float64 // each asked for
	full       bool      // full screen, as its manager says
	grown      bool      // and maximized
	fills      []bool    // each state asked for
	pulls      []pulling // each selection asked for by itself, which with holds the test answers
	holds      bool
	rim        color.RGB // the pixels past its last cell
	rims       int       // and how often they were given a color
}

type pulling struct {
	sel  terminal.Selection
	most int
	text chan string
}

func newDesk(w, h int) *desk {
	return &desk{fake: newFake(w, h), wide: w * 12, high: h * 24, density: 1, cell: 24}
}

func (d *desk) open() (terminal.Terminal, error) { return d, nil }

func (d *desk) Paste(sel terminal.Selection) {
	d.events <- terminal.Event{Type: terminal.EventPaste, Text: d.boards[sel]}
}

func (d *desk) AskSelection(sel terminal.Selection, most int) <-chan string {
	p := pulling{sel, most, make(chan string, 1)}
	if d.pulls = append(d.pulls, p); !d.holds {
		p.text <- d.boards[sel]
	}
	return p.text
}

func (d *desk) SetBackdrop(c color.RGB) { d.rim, d.rims = c, d.rims+1 }

func (d *desk) Cell() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.cell
}

func (d *desk) Density() float64 { return d.density }

func (d *desk) SetCell(dp float64) {
	d.mu.Lock()
	d.cell, d.sizes = dp, append(d.sizes, dp)
	line := int(math.Round(dp * d.density))
	d.w, d.h = max(2*d.wide/line, 1), max(d.high/line, 1)
	w, h := d.w, d.h
	d.mu.Unlock()
	d.PostEvent(terminal.Event{Type: terminal.EventResize, Width: w, Height: h})
}

func (d *desk) Fullscreen() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.full
}

func (d *desk) Maximized() bool { return d.grown }

func (d *desk) SetFullscreen(on bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.fills = append(d.fills, on)
}

// awaitCopy waits for the next copy, which must be text to sel
func (f *fake) awaitCopy(t *testing.T, sel terminal.Selection, text string) {
	t.Helper()
	select {
	case got := <-f.copied:
		if want := fmt.Sprintf("%d %s", sel, text); got != want {
			t.Errorf("copied %q, want %q", got, want)
		}
	case <-time.After(5 * time.Second):
		t.Errorf("no copy of %q", text)
	}
}

// text is rows of cols cells, each holding its text from its first cell
func text(cols int, rows ...string) []core.Cell {
	cells := make([]core.Cell, cols*len(rows))
	for y, row := range rows {
		for x, r := range []rune(row) {
			cells[y*cols+x] = core.Cell{Rune: r}
		}
	}
	return cells
}

// says is the client's next message but its acks
func (s *script) says() wire.Message {
	s.t.Helper()
	for {
		s.conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		m, err := s.r.next()
		if err != nil {
			s.t.Fatalf("the client said nothing more: %v", err)
		}
		if _, ok := m.(*wire.Ack); !ok {
			return m
		}
	}
}

// numbered is a session of cols by rows whose every line, history's and the
// screen's, reads "line" and its number: after lines sent to history, of
// which it holds the newest held
type numbered struct {
	cols, rows  int
	lines, held int
}

func (n numbered) line(i int) string { return "line " + strconv.Itoa(i) }

// screen is its screen, the lines from lines on
func (n numbered) screen() []core.Cell {
	rows := make([]string, n.rows)
	for y := range rows {
		rows[y] = n.line(n.lines + y)
	}
	return text(n.cols, rows...)
}

// update is its update seq, every row sent, after scrolled lines
func (n numbered) update(seq uint32, scrolled int) *wire.Update {
	u := update(1, seq, n.cols, n.rows, n.screen(), 0)
	u.Scrolled, u.State.Lines, u.State.History = scrolled, uint64(n.lines), int32(n.held)
	return u
}

// answer is its answer to h, numbered after lines sent to history
func (n numbered) answer(h *wire.History, lines int) *wire.Rows {
	first := max(h.Row, -n.held-(lines-n.lines))
	var rows []string
	for i := first; i < min(h.Row+h.N, 0); i++ {
		rows = append(rows, n.line(lines+i))
	}
	return &wire.Rows{Session: h.Session, Row: first, Cols: n.cols, Lines: uint64(lines), Cells: text(n.cols, rows...)}
}

// texts is each of cells' rows of cols as text, its blanks at the end cut
func texts(cells []core.Cell, cols int) (rows []string) {
	for row := range slices.Chunk(cells, cols) {
		var b strings.Builder
		for _, c := range row {
			b.WriteRune(max(c.Rune, ' '))
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return rows
}

// shows waits until the frame flushed last holds rows, each a row's text from
// its first cell
func (f *fake) shows(t *testing.T, rows ...string) {
	t.Helper()
	var got []string
	for range 5000 {
		frame, _ := f.last()
		got = texts(frame[:min(len(rows)*f.w, len(frame))], f.w)
		if slices.Equal(got, rows) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Errorf("the frame shows %q, want %q", got, rows)
}

// keyOf is a key pressed, in full: a named one, or one that types r
func keyOf(k terminal.Key, r rune) terminal.Event {
	ev := terminal.Event{Type: terminal.EventKey, Key: k, Rune: r, Report: terminal.KeyReportFull}
	if r != 0 {
		ev.Text = string(r)
	}
	return ev
}

// chord is a character pressed with modifiers, which type nothing
func chord(r rune, m terminal.Modifier) terminal.Event {
	return terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r, Modifiers: m, Report: terminal.KeyReportFull}
}

// prefix is the prefix pressed
var prefix = chord('b', terminal.ModCtrl)

// A selection a program sets, of the session shown or of another, reaches the
// terminal once and marks its tab until the user copies over it: none set before
// the client attached, and with the setting off none at all
func TestASelectionAProgramSetsIsCopiedOnce(t *testing.T) {
	const cols, rows = 30, 2
	cells := text(cols, "a word", "")
	sets := func(id, seq, copies uint32) *wire.Update {
		u := update(id, seq, cols, rows, cells, 0)
		u.State.Copies = copies
		return u
	}
	new := []terminal.Event{prefix, keyOf(terminal.KeyRune, 'c')}
	t.Run("allowed", func(t *testing.T) {
		d := newDesk(cols, rows+1)
		played := listen(t, func(s *script) {
			// answers a Fetch of each selection of session id with what it holds and the count it was put at
			answers := func(id uint32, texts [2]string, at [2]uint32) {
				t.Helper()
				for sel := range uint32(2) {
					s.expect(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: sel})
				}
				for sel := range uint32(2) {
					s.send(&wire.Fetched{Session: id, Kind: wire.FetchSelection, N: sel, Set: at[sel], Data: texts[sel]})
				}
			}
			s.start(1, cols, rows, cells)
			s.send(sets(1, 1, 1))
			s.expect(&wire.Ack{Session: 1, Seq: 1})
			answers(1, [2]string{1: "first"}, [2]uint32{1: 1})
			d.awaitCopy(t, terminal.SelectionPrimary, "first")
			d.shows(t, "a word", "", " 1+") // with no more to come that would draw it
			s.send(sets(1, 2, 2))
			s.expect(&wire.Ack{Session: 1, Seq: 2})
			s.expect(&wire.Fetch{Session: 1, Kind: wire.FetchSelection})
			s.expect(&wire.Fetch{Session: 1, Kind: wire.FetchSelection, N: 1})
			s.send(sets(1, 3, 4)) // two more while the answers are out: asked for after them
			s.expect(&wire.Ack{Session: 1, Seq: 3})
			s.send(&wire.Fetched{Session: 1, Kind: wire.FetchSelection, Set: 3, Data: "third"},
				&wire.Fetched{Session: 1, Kind: wire.FetchSelection, N: 1, Set: 2, Data: "second"})
			d.awaitCopy(t, terminal.SelectionClipboard, "third")
			d.awaitCopy(t, terminal.SelectionPrimary, "second")
			answers(1, [2]string{"third", "fourth"}, [2]uint32{3, 4})
			d.awaitCopy(t, terminal.SelectionPrimary, "fourth")
			for _, ev := range new {
				d.events <- ev
			}
			s.opens(cols, rows, sets(2, 0, 0))
			s.loses(1)
			s.gains(2)
			s.expect(&wire.Ack{Session: 2, Seq: 0})
			s.send(sets(2, 1, 9))
			s.expect(&wire.Ack{Session: 2, Seq: 1})
			answers(2, [2]string{1: "another's"}, [2]uint32{0, 9})
			d.awaitCopy(t, terminal.SelectionPrimary, "another's")
			tells := func(ids []uint32, copies uint32) { // the tree does of a hidden pane
				tree := ofTabs(s.n, len(ids)-1, ids...)
				tree.Panes = append(tree.Panes, wire.Pane{ID: 1, Program: "sh", Copies: copies})
				tree.Panes[0].Copies = copies
				s.send(tree)
			}
			tells(s.tabs, 5)
			answers(1, [2]string{"fifth", "fourth"}, [2]uint32{5, 4})
			d.awaitCopy(t, terminal.SelectionClipboard, "fifth")
			d.shows(t, "a word", "", " 1+  2+")
			for range 2 {
				d.events <- pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionPress, 0)
				d.events <- pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0)
			}
			d.awaitCopy(t, terminal.SelectionPrimary, "word")
			d.shows(t, "a word", "", " 1+  2")
			d.events <- chord('c', terminal.ModCtrl|terminal.ModShift)
			d.awaitCopy(t, terminal.SelectionClipboard, "word")
			d.shows(t, "a word", "", " 1  2")
			s.tabs = s.tabs[1:] // the hidden one's program sets one more as it ends: told of though no tab has it
			tells(s.tabs, 6)
			answers(1, [2]string{"the last", "fourth"}, [2]uint32{6, 4})
			d.awaitCopy(t, terminal.SelectionClipboard, "the last")
			d.shows(t, "a word", "", " 1")
			select {
			case more := <-d.copied:
				t.Errorf("copied %q beside", more)
			default:
			}
		})
		runningOn(t, d.fake, d.open, unthemed(), played)
	})
	t.Run("not allowed", func(t *testing.T) {
		cfg := unthemed()
		cfg.ProgramCopy = false
		term := newFake(cols, rows+1)
		played := listen(t, func(s *script) {
			s.start(1, cols, rows, cells)
			for seq := range uint32(3) {
				s.send(sets(1, seq+1, seq+1), &wire.Fetched{Session: 1, Kind: wire.FetchSelection, Set: 9, Data: "never asked for"})
				s.expect(&wire.Ack{Session: 1, Seq: seq + 1})
			}
			term.shows(t, "a word", "", " 1")
			if n := len(term.copied); n != 0 {
				t.Errorf("%d selections copied", n)
			}
		})
		runningOn(t, term, term.open, cfg, played)
	})
}

// Of the texts that the clipboard was given, by a program as by its user, the last are kept, each once, as many of them
// and of as many bytes as the settings have, none with nothing set; not what selecting alone took nor what no terminal
// took. Listed, the newest first, one is pasted to the pane with the focus or put on the clipboard again.
func TestTheLastCopiesAreKept(t *testing.T) {
	const text = "keys.nested = true\n[keys.clipboard]\nlist = \"prefix #\"\n[keys.pane]\nsplit_right = \"alt_r\"\n[clipboard]\n"
	made, pasted, let := 0, 0, 0
	for seed := range uint64(150) {
		rng := rand.New(rand.NewPCG(seed, 71))
		settings := func() config.Config {
			return set(t, text+fmt.Sprintf("kept = %d\nkept_bytes = %d\n", rng.IntN(6), 1+rng.IntN(60)))
		}
		var o *over
		var want []string // the newest last
		fits := func() {
			n, bytes := 0, 0
			want = slices.DeleteFunc(want, func(s string) bool { return len(s) > o.cfg.Copies.Bytes })
			for i := len(want) - 1; i >= 0 && n < o.cfg.Copies.Kept && bytes+len(want[i]) <= o.cfg.Copies.Bytes; i-- {
				n, bytes = n+1, bytes+len(want[i])
			}
			let += len(want) - n
			want = want[len(want)-n:]
		}
		o = overHub(t, settings(), 81, 20)
		o.press("alt_r")
		o.settles()
		copied := uint32(0)
		for range 60 {
			one := strings.Repeat(string(rune('a'+rng.IntN(5))), 1+rng.IntN(4)) + []string{"", "\nb\n", " \x1b\u202e", "  c", strings.Repeat("d", 60)}[rng.IntN(5)]
			takes := rng.IntN(8) > 0
			o.term.refuses = [2]bool{!takes, false}
			switch n := rng.IntN(6); {
			case n < 2: // the user's, by a selection that is taken
				o.focus.sel = &selection{text: one, some: true}
				o.event(prefix)
				o.press("y")
				o.focus.sel = nil
			case n == 2: // and of the other selection, which is no copy
				o.copy(terminal.SelectionPrimary, one)
				takes = false
			case n == 3: // a program's, whichever pane it is in
				copied++
				id := o.panes[rng.IntN(2)].id
				o.records[id] = &record{asks: 1}
				o.handle(&wire.Fetched{Session: id, Kind: wire.FetchSelection, Set: copied, Data: one})
				o.draw()
			case n == 4:
				if rng.IntN(3) == 0 {
					o.use(settings())
				}
				takes = false
			default:
				takes = false
				o.event(prefix)
				o.press("#")
				if len(want) == 0 {
					if says := map[bool]string{true: noneKept, false: noneCopied}[o.cfg.Copies.Kept == 0]; o.list != nil || o.message != says {
						t.Fatalf("seed %d: with none kept a list shows, or the strip says %q", seed, o.message)
					}
					break
				}
				o.sent = append(o.sent, o.hub.tells(0)) // which is no word of a copy
				o.settles()
				frame, _ := o.term.last()
				rows := texts(frame, 81)
				top := slices.IndexFunc(rows, func(row string) bool { return strings.Contains(row, " copies ") })
				if foot := top + 1 + len(want); top < 0 || foot >= len(rows) || !strings.Contains(rows[foot], " Enter: paste, y: copy again, Esc: close ") {
					t.Fatalf("seed %d: of %q the list is\n%s", seed, want, strings.Join(rows, "\n"))
				}
				rows = rows[top:]
				i := rng.IntN(len(want))
				for range i {
					o.press("down")
				}
				is := want[len(want)-1-i]
				if first, _, _ := strings.Cut(is, "\n"); !strings.Contains(rows[1+i], strings.NewReplacer("\x1b", "^[", "\u202e", "<202e>").Replace(first)) || strings.Contains(rows[1+i], "2 lines") != strings.Contains(is, "\nb") {
					t.Fatalf("seed %d: %q is listed as %q", seed, is, rows[1+i])
				}
				o.hub.typed = nil
				switch key := []string{"enter", "enter", "y", "escape", "#"}[rng.IntN(5)]; key {
				case "enter":
					o.press(key)
					o.settles()
					if got := []string{fmt.Sprintf("%d:%s", o.focus.id, is)}; !slices.Equal(o.hub.typed, got) {
						t.Fatalf("seed %d: chosen, %q is pasted, want %q", seed, o.hub.typed, got)
					}
					pasted++
				case "y":
					if o.press(key); o.term.refuses[core.SelClipboard] {
						if o.message != notCopied {
							t.Fatalf("seed %d: not taken again, the strip says %q", seed, o.message)
						}
						break
					}
					one, takes = is, true
				default:
					o.press(key)
				}
				if o.list != nil {
					t.Fatalf("seed %d: the list stays", seed)
				}
			}
			if takes && o.cfg.Copies.Kept > 0 && len(one) <= o.cfg.Copies.Bytes {
				made++
				want = append(slices.DeleteFunc(want, func(s string) bool { return s == one }), one)
			}
			for len(o.term.copied) > 0 {
				<-o.term.copied
			}
			if fits(); !slices.Equal(o.kept, want) {
				t.Fatalf("seed %d: %q are kept, want %q, by %+v", seed, o.kept, want, o.cfg.Copies)
			}
		}
	}
	if made < 1000 || pasted < 150 || let < 300 {
		t.Errorf("%d copies were made, %d pasted and %d let go of: too few to tell", made, pasted, let)
	}
	if o := overHub(t, unthemed(), 81, 20); o.copy(terminal.SelectionClipboard, "a password") && o.kept != nil {
		t.Errorf("with nothing set %q is kept", o.kept)
	}
}

// The link under the pointer is shown, its cells marked and its URI, asked for once, on
// the strip, until a key or the pointer's leave; a click with the settings' modifier opens
// it where its scheme is listed, the URI one argument whatever it holds, and the strip says
// why not. A program that takes the pointer is sent no move it did not ask for.
func TestTheLinkUnderThePointerIsShownAndOpened(t *testing.T) {
	const cols, rows = 60, 7
	const fails = rows - 1
	uris := [rows]string{`http://a/ b"c'd$(id)` + "`e`;f&|*\\", "https:-rf", "", "-http://a", "file:///etc/passwd", "http://a/\x7f", "http://fails"}
	says := [rows]string{3: notOpened + "-http is not in links.schemes", 4: notOpened + "file is not in links.schemes",
		5: notOpened + "its URI holds a control character", fails: notOpened + "links.opener: exit status 3"}
	var screen, runs []string
	for y := range rows {
		screen = append(screen, fmt.Sprintf("link %d", y))
	}
	for _, i := range []int{0, 1, fails, 0} {
		runs = append(runs, fmt.Sprintf("%q", []string{"an argument", uris[i]}))
	}
	path := filepath.Join(t.TempDir(), "opened")
	t.Setenv(opensTo, path)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cfg := unthemed()
	cfg.Links.Opener = []string{self, "-opens", "an argument"}
	d := newDesk(cols, rows+1)
	at := func(x, y int, action terminal.MouseAction, mods terminal.Modifier) terminal.Event {
		btn := terminal.MouseBtnLeft
		if action == terminal.MouseActionMove {
			btn = terminal.MouseBtnNone
		}
		return pointer(x, y, btn, action, mods)
	}
	click := func(x, y int, mods terminal.Modifier) {
		d.events <- at(x, y, terminal.MouseActionPress, mods)
		d.events <- at(x, y, terminal.MouseActionRelease, mods)
	}
	opened := func(n int) {
		t.Helper()
		want, got := strings.Join(runs[:n], "\n")+"\n", []byte(nil)
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end) && string(got) != want; time.Sleep(time.Millisecond) {
			got, _ = os.ReadFile(path)
		}
		if string(got) != want {
			t.Errorf("the opener was run with\n%swant\n%s", got, want)
		}
	}
	strip := func(want string) {
		t.Helper()
		d.shows(t, append(slices.Clone(screen), strings.ReplaceAll(want, "\x7f", ""))...) // which no cell shows
	}
	u := update(1, 1, cols, rows, text(cols, screen...), 0)
	u.Planes, u.Extra = u.Dirty, func(y int) []core.Extra {
		return append(slices.Repeat([]core.Extra{{Link: uint32(y + 1)}}, 6), make([]core.Extra, cols-6)...)
	}
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, make([]core.Cell, cols*rows))
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		if m := d.mode(); m != terminal.MouseModeClick|terminal.MouseModeDrag|terminal.MouseModeMotion {
			t.Errorf("a link shown: the terminal reports the pointer as %v", m)
		}
		n := 0
		for y, uri := range uris {
			d.events <- at(1, y, terminal.MouseActionMove, 0)
			s.expect(&wire.Fetch{Session: 1, Kind: wire.FetchLink, N: uint32(y + 1)})
			s.send(&wire.Fetched{Session: 1, Kind: wire.FetchLink, N: uint32(y + 1), Data: uri})
			if uri == "" { // held no more: none is shown
				strip(" 1")
				continue
			}
			strip(" " + uri)
			frame, _ := d.last()
			for i, c := range frame[:cols*rows] {
				if on := i/cols == y && i%cols < 6; on != (c.Attrs&terminal.AttrUnderline != 0) {
					t.Errorf("link %d: the cell at %d,%d is marked: %v", y, i%cols, i/cols, !on)
				}
			}
			d.events <- at(8, y, terminal.MouseActionMove, 0)
			strip(" 1")
			d.events <- at(5, y, terminal.MouseActionMove, 0)
			strip(" " + uri)
			click(2, y, 0)
			click(2, y, terminal.ModCtrl|terminal.ModAlt)
			click(2, y, terminal.ModCtrl)
			if says[y] == "" || y == fails {
				n++
				opened(n)
			}
			strip(" " + cmp.Or(says[y], uri))
			if says[y] != "" { // said until a key, or another link is shown
				d.events <- at(8, y, terminal.MouseActionMove, 0)
				d.unmarked(t)
				strip(" " + says[y])
			}
		}
		d.events <- at(1, 1, terminal.MouseActionMove, 0)
		strip(" " + uris[1])
		click(1, 0, terminal.ModCtrl) // over a link not shown yet: it is, and none opens
		strip(" " + uris[0])
		d.events <- terminal.Event{Type: terminal.EventFocus}
		s.expect(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventFocus}})
		strip(" 1")
		d.events <- at(1, 1, terminal.MouseActionMove, 0)
		strip(" " + uris[1])
		d.events <- terminal.Event{Type: terminal.EventMouseLeave}
		strip(" 1")
		d.unmarked(t)
		d.events <- at(1, 1, terminal.MouseActionMove, 0)
		strip(" " + uris[1])
		d.resize(cols, rows+1) // as a zoom does: over what the pointer is, its next move tells
		strip(" 1")
		ctrl := keyOf(terminal.KeyLeftCtrl, 0)
		for _, ev := range []terminal.Event{at(8, 0, terminal.MouseActionPress, 0), at(1, 1, terminal.MouseActionDrag, 0), ctrl} {
			d.events <- ev
		}
		s.expect(&wire.Input{Session: 1, Event: ctrl})
		strip(" 1") // while selecting over a link
		d.events <- at(1, 1, terminal.MouseActionRelease, 0)
		strip(" " + uris[1])
		d.events <- ctrl
		s.expect(&wire.Input{Session: 1, Event: ctrl})
		strip(" " + uris[1])
		d.events <- keyOf(terminal.KeyRune, 'x')
		s.expect(&wire.Input{Session: 1, Event: keyOf(terminal.KeyRune, 'x')})
		strip(" 1")
		asks := update(1, 2, cols, rows, nil, core.ModeMouseClick)
		asks.Dirty = nil
		s.send(asks)
		s.expect(&wire.Ack{Session: 1, Seq: 2})
		d.events <- at(1, 0, terminal.MouseActionMove, 0)
		strip(" " + uris[0])
		click(1, 0, terminal.ModCtrl)
		s.expect(&wire.Input{Session: 1, Event: at(1, 0, terminal.MouseActionPress, terminal.ModCtrl)})
		s.expect(&wire.Input{Session: 1, Event: at(1, 0, terminal.MouseActionRelease, terminal.ModCtrl)})
		click(1, 0, terminal.ModCtrl|terminal.ModShift)
		opened(len(runs))
	})
	runningOn(t, d.fake, d.open, cfg, played)
}

// opening is what a client does as it opens uri: "run", its opener run, which is
// not there, or what its strip says
func opening(t *testing.T, windows bool, uri string) string {
	t.Helper()
	cfg := unthemed()
	cfg.Links.Opener = []string{filepath.Join(t.TempDir(), "no opener")}
	c := newClient(newFake(4, 2), io.Discard, cfg)
	c.windows = windows
	if c.open(uri); c.message != "" {
		return c.message
	}
	<-c.failed
	return "run"
}

// A link whose URI holds a control character, one of eight bits among them, opens
// nowhere on any system, and the strip says why
func TestALinkHoldingAControlCharacterOpensNowhere(t *testing.T) {
	if got := opening(t, false, "http://a/%00é\ufffd中"); got != "run" {
		t.Errorf("a URI holding none: %q", got)
	}
	for _, uri := range []string{"http://a/\x00", "http://a/\tb", "http://a/\r\nb", "http://a/\x1b[2J", "http://a/\x7f", "http://a/\u009b2J", "http://a/\x9b2J"} {
		for _, windows := range []bool{false, true} {
			if got, want := opening(t, windows, uri), notOpened+"its URI holds a control character"; got != want {
				t.Errorf("%q, on Windows %v: %q, want %q", uri, windows, got, want)
			}
		}
	}
}

// On Windows a link whose URI holds a space or a quote opens nowhere, and the strip
// says why; elsewhere it opens, and there one holding what else a shell would read
func TestOnWindowsALinkHoldingASpaceOrAQuoteOpensNowhere(t *testing.T) {
	const why = notOpened + "its URI holds a space or a quote"
	for uri, there := range map[string]string{"http://a/b c": why, "http://a/b ": why, `http://a/"b`: why, `http://a/b\" c`: why,
		`http://a/b'c\%20(d)&e|f^g`: "run"} {
		for windows, want := range map[bool]string{true: there, false: "run"} {
			if got := opening(t, windows, uri); got != want {
				t.Errorf("%q, on Windows %v: %q, want %q", uri, windows, got, want)
			}
		}
	}
}

// A link is found where a view scrolled back shows it, in the lines of history as
// on the screen, the pointer's every move asked of the terminal once one is held,
// and none beneath the strip, where a session taller than the view has a row
func TestALinkIsFoundInHistory(t *testing.T) {
	n := numbered{cols: 12, rows: 5, lines: 9, held: 9}
	d := newDesk(n.cols, 4)
	linked := func(row int) []core.Extra { return slices.Repeat([]core.Extra{{Link: uint32(100 + row)}}, n.cols) }
	played := listen(t, func(s *script) {
		s.tabs = []uint32{1}
		s.greets()
		s.expect(&wire.Change{Do: wire.TabShow, ID: 1}) // for its size
		s.expect(&wire.Attach{Session: 1, Cols: n.cols, Rows: 3})
		s.gains(1)
		s.send(&wire.Attached{Session: 1, Cols: n.cols, Rows: n.rows}, n.update(0, 0))
		s.expect(&wire.Ack{Session: 1})
		if m := d.mode(); m != terminal.MouseModeClick|terminal.MouseModeDrag {
			t.Errorf("no link held: the terminal reports the pointer as %v", m)
		}
		d.events <- pointer(4, 1, terminal.MouseBtnWheelUp, terminal.MouseActionPress, 0)
		h := &wire.History{Session: 1, Row: -7, N: 7}
		s.expect(h)
		r := n.answer(h, 9)
		r.Planes = []uint64{0x7f}
		for row := range 7 { // line 2 is of link 102
			r.Extras = append(r.Extras, linked(2+row)...)
		}
		s.send(r)
		s.expect(&wire.Fetch{Session: 1, Kind: wire.FetchLink, N: 107})
		if m := d.mode(); m&terminal.MouseModeMotion == 0 {
			t.Errorf("a link held: the terminal reports the pointer as %v", m)
		}
		s.send(&wire.Fetched{Session: 1, Kind: wire.FetchLink, N: 107, Data: "x://7"})
		d.shows(t, "line 6", "line 7", "line 8", " x://7  3/9")
		d.events <- keyOf(terminal.KeyEnd, 0)
		d.shows(t, "line 9", "line 10", "line 11", " 1")
		u := n.update(1, 0)
		u.Planes, u.Extra = u.Dirty, func(y int) []core.Extra { return linked(9 + y) }
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		for _, y := range []int{3, 2} { // the strip, the screen's row 3 beneath it, then the row above
			d.events <- pointer(4, y, terminal.MouseBtnNone, terminal.MouseActionMove, 0)
		}
		s.expect(&wire.Fetch{Session: 1, Kind: wire.FetchLink, N: 111})
	})
	runningOn(t, d.fake, d.open, unthemed(), played)
}

// The extras a client keeps only while a row may hold one are those of a client
// that keeps every update's, whatever scrolls and changes, across words of marks
func TestExtrasKeptWhileARowHoldsOneAreAllThatWereSent(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 8))
	const cols = 3
	rows, all := 0, []core.Extra(nil)
	s := &session{}
	for step := range 5000 {
		u := &wire.Update{Scrolled: rng.IntN(3) * rng.IntN(90)}
		if step%500 == 0 { // another size, every row sent
			rows = 1 + rng.IntN(140)
			all, u.Scrolled = make([]core.Extra, rows*cols), 0
		}
		holds := rng.IntN(4) == 0 // most updates carry none, so the extras go now and then
		u.State.Cols, u.State.Rows, u.Dirty, u.Planes = cols, int32(rows), make([]uint64, (rows+63)>>6), make([]uint64, (rows+63)>>6)
		for y := range rows {
			if step%500 == 0 || y >= rows-u.Scrolled || rng.IntN(8) == 0 {
				u.Dirty[y>>6] |= 1 << (y & 63)
				if holds && rng.IntN(4) == 0 {
					u.Planes[y>>6] |= 1 << (y & 63)
				}
			}
		}
		if !holds {
			u.Planes = nil
		}
		u.Row = func(int) []core.Cell { return make([]core.Cell, cols) }
		u.Extra = func(int) []core.Extra { return []core.Extra{{}, {Link: uint32(1 + rng.IntN(9))}, {}} }
		_, payload, _, _ := wire.Next(wire.Append(nil, u))
		var got wire.Update
		if err := got.Parse(payload); err != nil {
			t.Fatal(err)
		}
		got.ApplyExtras(all)
		s.screen.State, s.screen.Cells = got.State, make([]core.Cell, rows*cols)
		if len(got.Planes) > 0 || len(s.screen.Extras) > 0 {
			s.plane(&got)
		}
		holds = slices.ContainsFunc(all, func(e core.Extra) bool { return e.Link != 0 })
		if kept := len(s.screen.Extras) > 0; kept != holds {
			t.Fatalf("step %d: the extras are kept: %v, where a row holds one: %v", step, kept, holds)
		}
		for i, e := range all {
			if link := s.screen.Link(view.Spot{Line: int64(i / cols), X: i % cols}); link != e.Link {
				t.Fatalf("step %d: the cell at %d,%d of %d rows is of link %d, want %d", step, i%cols, i/cols, rows, link, e.Link)
			}
		}
	}
}

// The colors the shown session's program sets are asked for as it moves their
// count, and the frame that shows the update waits for them, a moment at most;
// another session's are asked for once it is shown
func TestAProgramsColorsAreDrawnWithTheUpdateThatSetThem(t *testing.T) {
	const cols, rows = 12, 1
	cells := []core.Cell{{Rune: 'x', Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}}
	cells = append(cells, make([]core.Cell, cols-1)...)
	term := newFake(cols, rows+1)
	sets := func(id, seq, colors uint32) *wire.Update {
		u := update(id, seq, cols, rows, cells, 0)
		u.State.Colors = colors
		return u
	}
	// colors is an answer after set sets: the program's background b, 0 for none
	colors := func(id, set uint32, b uint8) *wire.Fetched {
		data := make([]byte, 4*258)
		if b != 0 {
			copy(data[4*257:], []byte{b, 0, 0, 1})
		}
		return &wire.Fetched{Session: id, Kind: wire.FetchColors, Set: set, Data: string(data)}
	}
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, cells)
		shows := func(what string, b uint8) {
			t.Helper()
			want := cells[0]
			if b != 0 {
				want.Bg, want.Attrs = color.RGB{B: b}, terminal.AttrFgDefault
			}
			if frame, _ := term.last(); frame[0] != want {
				t.Errorf("%s: the cell is drawn as %+v, want %+v", what, frame[0], want)
			}
		}
		ask := &wire.Fetch{Session: 1, Kind: wire.FetchColors}
		s.send(sets(1, 1, 1))
		s.expect(ask)
		shows("asked for", 0)
		s.send(colors(1, 3, 9)) // two more sets since the update: read already
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		shows("set", 9)
		s.send(sets(1, 2, 3))
		s.expect(&wire.Ack{Session: 1, Seq: 2})
		s.send(sets(1, 3, 4))
		s.expect(ask)
		s.expect(&wire.Ack{Session: 1, Seq: 3}) // no answer comes: the frame goes without it
		shows("late", 9)
		s.send(colors(1, 4, 0), sets(1, 4, 4))
		s.expect(&wire.Ack{Session: 1, Seq: 4})
		shows("reset", 0)
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'c')
		s.opens(cols, rows, sets(2, 0, 7))
		s.loses(1)
		s.gains(2)
		s.expect(&wire.Fetch{Session: 2, Kind: wire.FetchColors})
		s.send(colors(2, 7, 5))
		s.expect(&wire.Ack{Session: 2, Seq: 0})
		shows("set before it was attached", 5)
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'p')
		s.turns(1)
		s.loses(2)
		s.expect(&wire.Attach{Session: 1, Cols: cols, Rows: rows})
		s.gains(1)
		s.send(&wire.Attached{Session: 1, Cols: cols, Rows: rows}, sets(1, 1, 5))
		s.expect(ask)
	})
	running(t, term, played)
}

// The settings' colors are the window's: a cell is drawn in them, in its program's over them,
// and in them again as it resets those, all or one, in each session; nested, where the
// terminal has its own, a cell of none goes as it is
func TestTheSettingsColorsAreTheWindowsOwn(t *testing.T) {
	const cols, rows = 4, 2
	cfg := unthemed()
	cfg.Colors.Foreground, cfg.Colors.Background, cfg.Colors.Palette[4] = color.RGB{R: 1, G: 1, B: 1}, color.RGB{R: 2, G: 2, B: 2}, color.RGB{R: 3, G: 3, B: 3}
	own, four, nine := terminal.Cell{Rune: 'x', Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}, terminal.Cell{Rune: 'x', Fg: color.RGB{R: 4}, Attrs: terminal.AttrFg256}, color.RGB{R: 9, G: 9, B: 9}
	cells := slices.Repeat([]core.Cell{own, four}, cols*rows/2)
	rgb := func(fg, bg color.RGB) terminal.Cell { return terminal.Cell{Rune: 'x', Fg: fg, Bg: bg} }
	inOwn := []terminal.Cell{rgb(cfg.Colors.Foreground, cfg.Colors.Background), rgb(cfg.Colors.Palette[4], color.RGB{})}
	run := func(what string, c *client, term *fake, want map[string][]terminal.Cell) {
		sets := func(id, count uint32, at ...int) { // sets the colors at to nine's and resets every other
			u := update(id, count, cols, rows, cells, 0)
			u.State.Colors = count
			c.handle(arrives(u))
			c.draw() // which asks for them
			data := make([]byte, 4*258)
			for _, i := range at {
				copy(data[4*i:], []byte{9, 9, 9, 1})
			}
			c.handle(&wire.Fetched{Session: id, Kind: wire.FetchColors, Set: count, Data: string(data)})
		}
		shows := func(name string) {
			t.Helper()
			c.draw()
			if frame, _ := term.last(); !slices.Equal(frame[:2], want[name]) {
				t.Errorf("%s, %s: the cells are drawn as %+v, want %+v", what, name, frame[:2], want[name])
			}
		}
		for _, ids := range [][]uint32{{1}, {1, 2}} {
			joins(c, ids...)
			c.handle(arrives(update(uint32(len(ids)), 0, cols, rows, cells, 0)))
			shows("none set")
		}
		sets(2, 1, 4, 256)
		shows("two set")
		sets(2, 2, 256)
		shows("one reset")
		sets(2, 3)
		shows("none set")
		sets(2, 4, 4, 256)
		joins(c, 2, 1)
		c.handle(arrives(update(1, 0, cols, rows, cells, 0)))
		shows("none set") // in the other session
	}
	d := newDesk(cols, rows+1)
	run("in the window", newClient(d, io.Discard, cfg), d.fake, map[string][]terminal.Cell{"none set": inOwn,
		"two set": {rgb(nine, cfg.Colors.Background), rgb(nine, color.RGB{})}, "one reset": {rgb(nine, cfg.Colors.Background), inOwn[1]}})
	term, set := newFake(cols, rows+1), own
	set.Fg, set.Attrs = nine, terminal.AttrBgDefault
	run("nested", newClient(term, io.Discard, cfg), term, map[string][]terminal.Cell{"none set": {own, four},
		"two set": {set, rgb(nine, color.RGB{})}, "one reset": {set, four}})
}

// The window's pixels past its last cell are of the ground beside them: of a pane that is alone in the frame, in its
// program's color, the focus's or the settings', reversed as its cells are, and else the settings'; with the frame that
// shows it, once for each that is another, and as the settings are read again
func TestTheWindowsEdgeIsOfTheGroundBesideIt(t *testing.T) {
	const theme, lit = "[colors]\nforeground = \"#c0caf5\"\nbackground = \"#1a1b26\"\n", "[panes]\nground = \"#202030\"\n"
	ink, paper, ground, own := color.RGB{R: 0xc0, G: 0xca, B: 0xf5}, color.RGB{R: 0x1a, G: 0x1b, B: 0x26}, color.RGB{R: 0x20, G: 0x20, B: 0x30}, color.RGB{R: 9, G: 9, B: 9}
	d := newDesk(80, 25)
	c := newClient(d, io.Discard, set(t, theme))
	joins(c, 1)
	count, seq := uint32(0), uint32(0)
	is := func(what string, want color.RGB) {
		t.Helper()
		c.owed = true
		if c.draw(); c.rim != want || d.rims > 0 && d.rim != want {
			t.Errorf("%s: the edge is %v, want %v", what, c.rim, want)
		}
	}
	shown := func(modes core.Mode) { // the first pane's, with its program's background or none
		u := update(1, seq, 80, 24, make([]core.Cell, 80*24), modes)
		seq++
		u.State.Colors = count
		c.handle(arrives(u))
	}
	sets := func(bg uint32) {
		count++
		shown(0)
		c.draw() // which asks for them
		data := make([]byte, 4*258)
		binary.LittleEndian.PutUint32(data[4*257:], bg)
		c.handle(&wire.Fetched{Session: 1, Kind: wire.FetchColors, Set: count, Data: string(data)})
	}
	shown(0)
	if is("as it opens", paper); d.rims > 0 {
		t.Error("the edge that the window opened with is set again")
	}
	sets(1<<24 | 0x090909)
	is("its program's", own)
	c.list = &listing{}
	is("a list over it", own)
	c.list = nil
	is("the list gone", own)
	sets(0)
	is("the program's reset", paper)
	shown(core.ModeReverseScreen)
	is("reversed", ink)
	shown(0)
	is("and back", paper)
	c.use(set(t, theme+lit))
	is("the focus's", ground)
	n := d.rims
	shown(0)
	if is("the next frame", ground); d.rims != n {
		t.Error("the edge is set again by a frame that has it as it was")
	}
	c.use(set(t, ""))
	is("no setting", color.RGB{})
	c.use(set(t, theme+lit))
	shows(c, ofFour(0, 1, false))
	for id := uint32(1); id < 5; id++ {
		at := c.find(id).pane.Place
		c.handle(arrives(update(id, 9, at.W, at.H, make([]core.Cell, at.W*at.H), 0)))
	}
	is("four panes", paper)
	shows(c, ofFour(0, 1, true))
	shown(0)
	is("the one that fills its tab", ground)
}

// An underline colored by an index goes to the terminal in the color its session's program
// set that index to, a new one though no row of its changed, and by the index where that is
// not set or reset, as another session shows it
func TestAnUnderlinesIndexIsTheSessionsColor(t *testing.T) {
	const cols, rows = 12, 1
	term := newFake(cols, rows+1)
	c := newClient(term, io.Discard, unthemed())
	by := func(index uint8) core.Extra { return core.Extra{Under: color.RGB{R: index}, Kind: core.UnderIndex} }
	attach := func(ids ...uint32) {
		id := ids[len(ids)-1]
		cells := slices.Repeat([]core.Cell{{Rune: 'x', Attrs: terminal.AttrUnderline}}, cols)
		u := update(id, 0, cols, rows, cells, 0)
		u.Planes, u.Extra = u.Dirty, func(int) []core.Extra { return append([]core.Extra{by(5), by(6)}, make([]core.Extra, cols-2)...) }
		joins(c, ids...)
		c.handle(arrives(u))
	}
	sets := func(count uint32, five color.RGB, set bool) { // and the update that says so changes no row
		u := update(1, count, cols, rows, nil, 0)
		u.Dirty, u.State.Colors = nil, count
		c.handle(arrives(u))
		c.draw() // which asks for them
		data := make([]byte, 4*258)
		if set {
			copy(data[4*5:], []byte{five.B, five.G, five.R, 1})
		}
		c.handle(&wire.Fetched{Session: 1, Kind: wire.FetchColors, Set: count, Data: string(data)})
	}
	shows := func(what string, five core.Extra) {
		t.Helper()
		c.draw()
		if plane := term.planes[len(term.planes)-1]; len(plane) != rows+1 || plane[0][0] != five || plane[0][1] != by(6) || plane[0][2] != (core.Extra{}) {
			t.Errorf("%s: the terminal is handed the plane %+v, want %+v first, index 6 and none", what, plane, five)
		}
	}
	red, blue := color.RGB{R: 0xf0, G: 1, B: 2}, color.RGB{B: 0xf0}
	attach(1)
	shows("no color set", by(5))
	sets(1, red, true)
	shows("set", core.Extra{Under: red, Kind: core.UnderRGB})
	attach(1, 2)
	shows("in another session", by(5))
	attach(2, 1)
	shows("back in the one, its colors reset", by(5))
	sets(2, blue, true)
	shows("set anew", core.Extra{Under: blue, Kind: core.UnderRGB})
	sets(3, blue, false)
	shows("reset", by(5))
}

// A copy of the user's takes the place of a program's the terminal is not given yet
func TestTheUsersCopyComesAfterAProgramsHeldBack(t *testing.T) {
	term := newFake(12, 3)
	c := newClient(term, io.Discard, unthemed())
	joins(c, 1)
	c.handle(arrives(update(1, 0, 12, 2, make([]core.Cell, 24), 0)))
	c.records[1].asks = 1
	term.waits = true
	c.handle(&wire.Fetched{Session: 1, Kind: wire.FetchSelection, Set: 1, Data: "the program's"})
	c.draw()
	c.copy(terminal.SelectionClipboard, "the user's")
	term.waits = false
	c.draw()
	term.awaitCopy(t, terminal.SelectionClipboard, "the user's")
	if len(term.copied) > 0 {
		t.Errorf("copied %q after it", <-term.copied)
	}
}

// What open says beside the screen it made is on the strip until a key, the screen the
// client's all the same
func TestWhatAScreenOpenedWithoutIsSaidUntilAKey(t *testing.T) {
	const cols, rows = 40, 2
	term := newFake(cols, rows+1)
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, text(cols, "a shell", ""))
		term.shows(t, "a shell", "", " it opened without a font")
		term.PostEvent(keyOf(terminal.KeyRune, 'x'))
		s.expect(&wire.Input{Session: 1, Event: keyOf(terminal.KeyRune, 'x')})
		term.shows(t, "a shell", "", " 1")
	})
	runningOn(t, term, func() (terminal.Terminal, error) { return term, errors.New("it opened without a font") }, unthemed(), played)
}

// Of a copy the terminal takes none of, the strip says so where its user asked for it, and
// nothing where selecting made it; a program's marks no tab, and one of the user's leaves a
// program's held back to go
func TestACopyNotTakenIsSaidToTheUserWhoAskedForIt(t *testing.T) {
	const cols = 40
	d := newDesk(cols, 2)
	d.refuses = [core.Selections]bool{true, true}
	c := newClient(d, io.Discard, unthemed())
	joins(c, 1)
	c.handle(arrives(update(1, 0, cols, 1, text(cols, "a word"), 0)))
	strip := func(after, want string) {
		t.Helper()
		for range 2 { // the frame a copy goes behind, and the one it owes
			c.draw()
		}
		frame, _ := d.last()
		if got := texts(frame, cols)[1]; got != want {
			t.Errorf("after %s the strip shows %q, want %q", after, got, want)
		}
	}
	program := func(set uint32) {
		c.records[1].asks = 1
		c.handle(&wire.Fetched{Session: 1, Kind: wire.FetchSelection, Set: set, Data: "the program's"})
	}
	program(1)
	strip("a program's copy not taken", " 1")
	for range 2 {
		c.event(pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionPress, 0))
		c.event(pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0))
	}
	strip("a selection not taken", " 1")
	d.waits = true
	program(2)
	c.event(chord('c', terminal.ModCtrl|terminal.ModShift))
	d.waits = false
	d.refuses = [core.Selections]bool{}
	strip("the user's copy not taken", " "+notCopied)
	d.awaitCopy(t, terminal.SelectionClipboard, "the program's")
	c.event(keyOf(terminal.KeyRune, 'x'))
	strip("a program's copy taken", " 1+")
	d.refuses = [core.Selections]bool{true, true}
	c.event(chord('c', terminal.ModCtrl|terminal.ModShift))
	c.event(keyOf(terminal.KeyRune, 'x'))
	strip("the user's not taken over it", " 1+")
}

// A view scrolled back shows the history it asks for, placed by the lines the
// server had sent to history as it answered, and holds its place as lines
// arrive and as history drops its oldest, saying on the strip where it stands
func TestAViewScrolledBackHoldsItsPlace(t *testing.T) {
	n := numbered{cols: 12, rows: 3, lines: 20, held: 20}
	term := newFake(n.cols, n.rows+1)
	played := listen(t, func(s *script) {
		s.start(1, n.cols, n.rows, make([]core.Cell, n.cols*n.rows))
		s.send(n.update(1, 0))
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		term.events <- prefix
		term.events <- keyOf(terminal.KeyPageUp, 0)
		h := &wire.History{Session: 1, Row: -4, N: 4}
		s.expect(h)
		s.send(n.answer(h, 20))
		term.shows(t, "line 18", "line 19", "line 20", " 1     2/20")
		n.lines, n.held = 21, 21 // a line arrives, and the server one more as it answers
		s.send(n.update(2, 1))
		h = &wire.History{Session: 1, Row: -3, N: 3}
		s.expect(h)
		s.send(n.answer(h, 22))
		s.expect(&wire.Ack{Session: 1, Seq: 2})
		term.shows(t, "line 18", "line 19", "line 20", " 1     3/21")
		n.lines = 45 // history full, its oldest dropped past all kept: the view at the oldest held
		s.send(n.update(3, 3))
		h = &wire.History{Session: 1, Row: -23, N: 7} // a page past it, should lines arrive meanwhile
		s.expect(h)
		s.send(n.answer(h, 45))
		s.expect(&wire.Ack{Session: 1, Seq: 3})
		term.shows(t, "line 24", "line 25", "line 26", " 1    21/21")
	})
	running(t, term, played)
}

// unmarked waits until the frame flushed last marks no link
func (f *fake) unmarked(t *testing.T) {
	t.Helper()
	for range 5000 {
		frame, _ := f.last()
		if !slices.ContainsFunc(frame, func(c terminal.Cell) bool { return c.Attrs&terminal.AttrUnderline != 0 }) {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Error("a link stays marked")
}

// resize makes the terminal w by h
func (f *fake) resize(w, h int) {
	f.mu.Lock()
	f.w, f.h = w, h
	f.mu.Unlock()
	f.events <- terminal.Event{Type: terminal.EventResize, Width: w, Height: h}
}

// driven is a client a test drives itself, over a session a core of the test's plays
// with a server's part: a size taken and history's rows answered in the order asked,
// and an update of all that changed sent once the one before it is acknowledged
type driven struct {
	t      *testing.T
	client *client
	term   *fake
	core   *vt.VT
	sizes  [][2]int             // the session's, as the window is still to make it
	asked  []wire.Message       // on their way to the server
	sent   []wire.Message       // and to the client
	writes []string             // what the session's program is still to write
	took   func()               // is called as the core takes a size or what was written, or is asked for rows
	seeks  func(*wire.Search)   // and this as the server takes a search
	hears  func(wire.Message)   // and this ahead of each message the client takes
	marks  []*wire.Mark         // those it was asked for
	typed  []terminal.Event     // the keys the program was handed
	input  func(terminal.Event) // is given each key and paste that it is
	says   func([]wire.Message) // is given what the client asks, by one event or message at a time
	edits  uint32               // the lines an editor said that the client was sent
	wheres int                  // how often it was asked where a cell went,
	lost   bool                 // which it does not answer
	none   bool                 // or knows of none
	hides  bool                 // the terminal shows nothing of what is typed,
	hidden bool                 // as an update says once it was looked at
	owed   bool                 // an update is
	waits  bool                 // for the last one's Ack
	seq    uint32               // the last one's
	check  func(rows []string)  // is given each frame's rows, all but the strip
	strip  int                  // the rows the strip has of its own, 1 or none
}

// eitherStrip is the defaults, by turns with a row of the strip's own and with none, and that
// two and two at the foot and at the top
func eitherStrip(seed uint64) config.Config {
	cfg := unthemed()
	cfg.Strip.Row, cfg.Strip.Top = [...]config.Row{config.RowAlways, config.RowTabs}[seed%2], seed/2%2 == 1
	return cfg
}

// drive is a client of k's session, its view scrolled back back lines
func drive(t *testing.T, cfg config.Config, k *vt.VT, back int) *driven {
	st := k.State()
	d := &driven{t: t, core: k, owed: true, took: func() {}, seeks: func(*wire.Search) {}, hears: func(wire.Message) {}, check: func([]string) {}}
	if cfg.Strip.Row == config.RowAlways {
		d.strip = 1
	}
	d.term = newFake(int(st.Cols), int(st.Rows)+d.strip)
	d.client = newClient(d.term, io.Discard, cfg)
	joins(d.client, 1)
	d.draw(nil)
	d.settle(rand.New(rand.NewPCG(0, 0)))
	d.client.scroll(d.client.focus, back)
	d.draw(nil)
	d.settle(rand.New(rand.NewPCG(0, 0)))
	return d
}

// rows is n of the core's rows from row y on
func (d *driven) rows(y, n int) []core.Cell {
	cells := make([]core.Cell, n*int(d.core.State().Cols))
	d.core.Rows(cells, y, n)
	return cells
}

// shown is the rows the last frame shows, all but the strip, which has the last, or at the top
// the first, though it is none of its own scrolled back, in the mode, and while it says anything
// else
func (d *driven) shown() []string {
	frame, _ := d.term.last()
	rows, c := texts(frame, d.term.w), d.client
	switch said := d.strip > 0 || c.focus.mode != nil || c.focus.screen.Back > 0 || c.says(); {
	case said && c.cfg.Strip.Top:
		rows = rows[1:]
	case said:
		rows = rows[:len(rows)-1]
	}
	return rows
}

// placed is the terminal's cursor as the last frame was flushed, its row one of those shown
func (d *driven) placed() terminal.Cursor {
	at := d.term.placed
	at.Y -= d.client.above(d.client.focus)
	return at
}

// draw has the client draw what it can, and say what it has to
func (d *driven) draw(err error) {
	_, frames := d.term.last()
	if d.client.draw(); err != nil || len(d.term.wrong) > 0 {
		d.t.Fatalf("the client fails: %v, or the terminal was given %q", err, d.term.wrong)
	}
	if _, now := d.term.last(); now > frames {
		d.check(d.shown())
	}
	ms := said(d.client)
	if d.asked = append(d.asked, ms...); d.says != nil {
		d.says(ms)
	}
}

// send has m on its way to the client, as its reader has it
func (d *driven) send(m wire.Message) {
	m, err := (&reader{src: bytes.NewReader(nil), buf: wire.Append(nil, m)}).next()
	if err != nil {
		d.t.Fatal(err)
	}
	d.sent = append(d.sent, m)
}

// answer is history's rows, and the screen's under them, as h asks for them
func (d *driven) answer(h *wire.History) *wire.Rows {
	st := d.core.State()
	first := max(h.Row, -int(st.History))
	n := max(min(h.Row+h.N, int(st.Rows))-first, 0)
	return &wire.Rows{Session: 1, Row: first, Cols: int(st.Cols), Lines: st.Lines, Wraps: d.core.Wraps(nil, first, n), Cells: d.rows(first, n)}
}

// where says where the cell went that m asks for, or with none that nobody knows
func (d *driven) where(m *wire.Where) {
	f := wentTo(d.core, m)
	f.Found = f.Found && !d.none
	d.send(f)
}

// wentTo is a server's answer to m of a session of k's
func wentTo(k *vt.VT, m *wire.Where) *wire.Found {
	f, more := &wire.Found{Session: m.Session, N: m.N, Lines: k.State().Lines, Status: -1}, true
	for more {
		at, is := k.Where(m.Lines, m.At.Row, m.At.X, 1000)
		more, f.Found, f.First = is == core.WhereMore, is == core.WhereFound, wire.Spot{Row: int(at.Y), X: int(at.X)}
	}
	f.Last = f.First
	return f
}

// update has the server send every row
func (d *driven) update() {
	d.owed, d.waits, d.seq = false, true, d.seq+1
	st := d.core.State()
	if d.input != nil {
		for d.edits = max(d.edits, st.Edits-min(st.Edits, core.EditsHeld)); d.edits < st.Edits; {
			d.edits++
			text, e := d.core.Edit(nil, d.edits)
			d.send(&wire.Line{Session: 1, N: int(e.Asked), X: int(e.X), Text: string(text)})
		}
	}
	u := update(1, d.seq, int(st.Cols), int(st.Rows), d.rows(0, int(st.Rows)), 0)
	if d.hidden {
		st.Modes |= wire.ModeNoEcho
	}
	u.State, u.Wraps = st, d.core.Wraps(nil, 0, int(st.Rows))
	d.send(u)
}

// settle has the window, the client, the program, and the server's reader and writer each go
// as r picks them, until none has anything to do
func (d *driven) settle(r *rand.Rand) {
	ends := [...]func() bool{
		func() bool { // the window's edge moves
			if len(d.sizes) == 0 {
				return false
			}
			d.term.w, d.term.h = d.sizes[0][0], d.sizes[0][1]+d.strip
			d.sizes = d.sizes[1:]
			d.draw(d.client.event(terminal.Event{Type: terminal.EventResize, Width: d.term.w, Height: d.term.h}))
			return true
		},
		func() bool { // the client takes a message
			if len(d.sent) == 0 {
				return false
			}
			m := d.sent[0]
			d.sent = d.sent[1:]
			d.hears(m)
			d.draw(d.client.handle(m))
			return true
		},
		func() bool { // the server takes one
			if len(d.asked) == 0 {
				return false
			}
			m := d.asked[0]
			d.asked = d.asked[1:]
			switch m := m.(type) {
			case *wire.Ack:
				d.waits = false
			case *wire.Resize:
				d.core.Resize(m.Cols, m.Rows)
				d.owed = true
				d.took()
			case *wire.History:
				d.send(d.answer(m))
				d.took()
			case *wire.Search:
				d.seeks(m)
				d.search(m)
			case *wire.Mark:
				d.marks = append(d.marks, m)
				d.mark(m)
			case *wire.Look:
				d.owed, d.hidden = d.owed || d.hidden != d.hides, d.hides
				d.send(&wire.Facts{Pane: wire.Pane{ID: 1, Command: d.last(), NoEcho: d.hides}})
			case *wire.Where:
				if d.wheres++; !d.lost {
					d.where(m)
				}
			case *wire.Fetch:
				if m.Kind == wire.FetchLine {
					d.send(&wire.Fetched{Session: 1, Kind: m.Kind, N: m.N, Data: string(d.core.Line(nil, m.N))})
				}
			case *wire.Input:
				if m.Event.Type == terminal.EventKey {
					d.typed = append(d.typed, m.Event)
				}
				if d.input != nil {
					d.input(m.Event)
				}
			case *wire.Typed:
				d.input(m.Event)
			}
			return true
		},
		func() bool { // the program writes
			if len(d.writes) == 0 {
				return false
			}
			d.core.Feed([]byte(d.writes[0]))
			d.writes, d.owed = d.writes[1:], true
			d.took()
			return true
		},
		func() bool { // the server sends the update it owes, which may overtake the answer it made last
			if !d.owed || d.waits {
				return false
			}
			d.update()
			if n := len(d.sent); n > 1 && d.sent[n-2].Type() != wire.TypeLine && r.IntN(2) == 0 {
				d.sent[n-2], d.sent[n-1] = d.sent[n-1], d.sent[n-2]
			}
			return true
		},
	}
	for slices.ContainsFunc(r.Perm(len(ends)), func(i int) bool { return ends[i]() }) {
	}
}

// tabbed is a client of a window over a hub, whose sessions a core each has, and which answers for a
// new one as late as a test says
type tabbed struct {
	*hub
	t     *testing.T
	c     *client
	d     *desk
	cores map[uint32]*vt.VT
	seqs  map[uint32]uint32
	asked []*wire.Attach // those not answered yet
}

// rowed is whether the strip has a row of its own with so many tabs: with two or more, or always
func (b *tabbed) rowed(tabs int) bool { return tabs > 1 || b.c.cfg.Strip.Row == config.RowAlways }

// tabs is how many there are
func (b *tabbed) tabs() int { return len(b.groups[0].tabs) }

// size is a session's screen with so many tabs: every row, but the strip's own, though it be the
// only one
func (b *tabbed) size(tabs int) size {
	if b.rowed(tabs) {
		return size{b.d.w, max(b.d.h-1, 1)}
	}
	return size{b.d.w, b.d.h}
}

// strips is the frame's row that the strip has, or is over
func (b *tabbed) strips() int {
	if b.c.cfg.Strip.Top {
		return 0
	}
	return b.d.h - 1
}

// does has one thing happen to the client, and sees that the session shown, and no other, is told its
// size as that has changed, once
func (b *tabbed) does(what string, thing func()) {
	b.t.Helper()
	was := map[uint32]int{}
	for id := range b.attached {
		was[id] = len(b.told[id])
	}
	thing()
	b.c.draw()
	for ms := said(b.c); len(ms) > 0; ms = said(b.c) {
		for _, m := range ms {
			switch m := m.(type) {
			case *wire.Attach:
				if m.Session == 0 {
					if got, want := (size{m.Cols, m.Rows}), b.size(b.tabs()+1); got != want {
						b.t.Fatalf("%s: with %d tabs a session is asked for at %v, want %v", what, b.tabs(), got, want)
					}
					b.asked = append(b.asked, m)
					continue
				}
			case *wire.Resize:
				b.cores[m.Session].Resize(m.Cols, m.Rows)
			case *wire.History:
				k := b.cores[m.Session]
				first := max(m.Row, -int(k.State().History))
				n := max(min(m.Row+m.N, int(k.State().Rows))-first, 0)
				cells := make([]core.Cell, n*int(k.State().Cols))
				k.Rows(cells, first, n)
				b.c.handle(arrives(&wire.Rows{Session: m.Session, Row: first, Cols: int(k.State().Cols), Lines: k.State().Lines, Wraps: k.Wraps(nil, first, n), Cells: cells}))
			case *wire.Where:
				b.c.handle(arrives(wentTo(b.cores[m.Session], m)))
			case *wire.Fetch:
				b.c.handle(&wire.Fetched{Session: m.Session, Kind: m.Kind, N: m.N, Data: "http://a.link"})
			}
			b.hands(b.takes(m))
		}
		b.c.draw()
	}
	if len(b.c.asks) > 0 || b.c.done {
		return
	}
	id := b.c.focus.id
	if n, there := was[id]; there && len(b.told[id]) > n+1 || len(b.attached) != 1 || b.attached[id] != b.size(b.tabs()) {
		b.t.Fatalf("%s: with %d tabs session %d, of those attached %v, has been told %v; want %v last, once", what, b.tabs(), id, b.attached, b.told[id][n:], b.size(b.tabs()))
	}
}

// hands has the client take what the hub says
func (b *tabbed) hands(ms []wire.Message) {
	for _, m := range ms {
		b.c.handle(arrives(m))
	}
}

// update is every row of a session's as they are at a size
func (b *tabbed) update(id uint32, at size) *wire.Update {
	k := b.cores[id]
	if k == nil {
		k = vt.New(at[0], at[1], 50)
		for i := range 40 { // lines, the last a link's
			k.Feed(fmt.Appendf(nil, "\x1b]8;;http://a.link\x1b\\%d of %d\x1b]8;;\x1b\\\r\n", i, id))
		}
		k.Feed([]byte("\x1b]8;;http://a.link\x1b\\the last\x1b]8;;\x1b\\"))
		b.cores[id] = k
	}
	if st := k.State(); int(st.Cols) != at[0] || int(st.Rows) != at[1] {
		k.Resize(at[0], at[1])
	}
	st := k.State()
	cols, rows := int(st.Cols), int(st.Rows)
	cells, extras := make([]core.Cell, cols*rows), make([]core.Extra, cols*rows)
	k.Rows(cells, 0, rows)
	k.Extras(extras, 0, rows)
	b.seqs[id]++
	u := update(id, b.seqs[id], cols, rows, cells, 0)
	u.State, u.Wraps, u.Planes, u.Extra = st, k.Wraps(nil, 0, rows), u.Dirty, func(y int) []core.Extra { return extras[y*cols : (y+1)*cols] }
	return u
}

// answer has the first session asked for and not answered yet be started, or refused
func (b *tabbed) answer(refused bool) {
	m := b.asked[0]
	if b.asked, b.refuses = b.asked[1:], ""; refused {
		b.refuses = "it is refused"
	}
	b.hands(b.takes(m))
}

// With row = "tabs" a session is told every row while it is the one tab, one row less while
// there are more, as they go from one to two and back or the window resizes, and for nothing
// that alterm says. That is over the last row, or with the strip at the top the first, for as
// long as it is said, and every row else is the session's; and so too as the settings read again,
// whatever is shown, give the strip a row of its own or none, at the other end or the same.
func TestTheStripHasARowForTwoTabsAndIsOverOnesLastAsItSays(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) { // no time passes, so no frame is drawn without the rows it waits for
		counts := map[string]int{}
		for seed := range uint64(400) {
			r := rand.New(rand.NewPCG(seed, 12))
			b := &tabbed{hub: newHub(), t: t, d: newDesk(40+r.IntN(20), 1+r.IntN(10)), cores: map[uint32]*vt.VT{}, seqs: map[uint32]uint32{}}
			b.first = b.update
			cfg := unthemed()
			cfg.Strip.Row, cfg.Strip.Top = config.RowTabs, seed%2 == 1
			b.c = newClient(b.d, io.Discard, cfg)
			reads := seed%4 > 1
			keys := func(spelled string) func() {
				return func() {
					if b.c.leading { // it waits already
						spelled = strings.TrimPrefix(spelled, "ctrl_b ")
					}
					for _, k := range strings.Fields(spelled) {
						b.c.event(stroke(t, k))
					}
				}
			}
			b.serves(b.c, Ask{})
			for step := range 100 {
				c := b.c
				name := fmt.Sprintf("seed %d, step %d: ", seed, step)
				switch n := r.IntN(12); {
				case reads && r.IntN(8) == 0 && c.list == nil:
					cfg.Strip.Row, cfg.Strip.Top = []config.Row{config.RowAlways, config.RowTabs}[r.IntN(2)], r.IntN(2) == 0
					b.does(name+"the settings read again", func() { c.use(cfg); c.message, c.owed = "settings read", true })
				case n == 0 && b.tabs()+len(b.asked) < 4 && c.list == nil:
					b.does(name+"a tab asked for", keys("ctrl_b c"))
				case len(b.asked) > 0 && n < 8: // till then all else waits
					b.does(name+"an answer", func() { b.answer(r.IntN(3) == 0) })
				case n == 2 && b.tabs() > 1:
					id := b.groups[0].tabs[r.IntN(b.tabs())].focus
					b.does(name+"a session's end", func() { b.hands(b.ends(0, id)) })
				case n == 3 && b.tabs() > 1 && c.list == nil:
					b.does(name+"a session killed", keys("ctrl_b x"))
				case n == 4:
					b.d.w, b.d.h = 40+r.IntN(20), 1+r.IntN(10)
					b.does(name+"a size", func() { c.event(terminal.Event{Type: terminal.EventResize, Width: b.d.w, Height: b.d.h}) })
				case n == 5:
					b.does(name+"the pointer moved", func() {
						c.event(pointer(r.IntN([]int{8, b.d.w}[r.IntN(2)]), []int{b.strips(), r.IntN(b.d.h)}[r.IntN(2)], terminal.MouseBtnNone, terminal.MouseActionMove, 0))
					})
				default:
					said := []string{"ctrl_b", "ctrl_b [", "ctrl_b / a b", "ctrl_b ?", "escape", "q", "o", "ctrl_b page_up", "shift_page_up", "ctrl_b end", "ctrl_b s", "ctrl_b n", "k", "ctrl_shift_f", "ctrl_b z"}
					key := said[r.IntN(len(said))]
					b.does(name+key, keys(key))
				}
				for range 6 { // what the server is asked is answered as the client takes it
					b.does(name+"drawn", func() {})
				}

				if len(c.asks) > 0 {
					continue
				}
				s, link := c.focus, c.focus.pane.Link != 0
				k, rows := b.cores[s.id], texts(b.d.frames[len(b.d.frames)-1], b.d.w)
				says, want := "nothing", "" // what is over the tabs, and what the strip then holds
				switch {
				case c.list == nil && c.focus.mode != nil && c.typing != nil:
					says, want = "a text typed", " "+asks[c.typing.back][:12] // as much of either as 40 columns have
				case c.message != "":
					says, want = "a message", " "+c.message[:min(len(c.message), 24)]
				case c.list != nil:
					says = "a list"
				case link:
					says, want = "a link", " http://a.link"
				case c.focus.mode != nil:
					says, want = "the mode", " select "
				case s.screen.Back > 0:
					says, want = "the lines back", fmt.Sprintf(" %d/%d", s.screen.Back, k.State().History)
				case c.leading:
					says, want = "the prefix", " ctrl_b"
				}
				if link && c.focus.mode == nil && s.screen.Back == 0 && c.at[1] == b.strips() {
					says = "a link beneath that"
				}
				counts[says+map[bool]string{false: ", one tab", true: ", more tabs"}[b.tabs() > 1]]++
				first := -s.screen.Back
				if b.rowed(b.tabs()) || want != "" {
					strip := rows[b.strips()]
					if rows = slices.Delete(rows, b.strips(), b.strips()+1); !strings.Contains(strip, want) || c.leading && !strings.HasSuffix(strip, " ctrl_b") {
						t.Fatalf("%swith %d tabs and %s the strip shows %q, want %q", name, b.tabs(), says, strip, want)
					}
					if cfg.Strip.Top && !b.rowed(b.tabs()) && c.focus.mode == nil && first == 0 {
						first = 1 // the live screen's first row is under it
					}
				}
				cells := make([]core.Cell, len(rows)*b.d.w)
				k.Rows(cells, first, len(rows))
				if lines := texts(cells, b.d.w); c.list == nil && !slices.Equal(rows, lines) || c.list != nil && len(rows) > 2 && !strings.Contains(strings.Join(rows, "\n"), map[bool]string{true: "groups, tabs", false: "keys"}[c.list.sheet == nil]) {
					t.Fatalf("%swith %d tabs and %s, %d lines back, the rows shown are %q, want %q", name, b.tabs(), says, s.screen.Back, rows, lines)
				}
			}
			if len(b.d.wrong) > 0 {
				t.Fatalf("seed %d: the terminal was given %q", seed, b.d.wrong)
			}
		}
		for _, says := range []string{"nothing", "a text typed", "a message", "a list", "a link", "the mode", "the lines back", "the prefix", "a link beneath that"} {
			for _, tabs := range []string{", one tab", ", more tabs"} {
				if n := counts[says+tabs]; n < 20 && says+tabs != "a link beneath that, more tabs" {
					t.Errorf("%s%s: %d frames, too few to tell", says, tabs, n)
				}
			}
		}
	})
}

// With no row of the strip's own that at its place, the last or at the top the first, is the
// session's to the pointer: a press there is the program's, or selects, or opens the link in it,
// though the strip shows that link's URI over it. While the strip is there for anything else a
// press is no program's, no link is shown, and a drag held on it scrolls the view its way, as one
// held at the other end does the other. A page scrolled back keeps the screen's first line shown.
func TestTheRowTheStripComesOverIsThePointersButBeneathWhatIsSaid(t *testing.T) {
	const asks = core.ModeMouseClick
	down := func(y int, mods terminal.Modifier) terminal.Event {
		return pointer(3, y, terminal.MouseBtnLeft, terminal.MouseActionPress, mods)
	}
	linked := func(s *session) {
		s.linked, s.screen.Extras, s.uris = true, slices.Repeat([]core.Extra{{Link: 1}}, len(s.screen.Cells)), map[uint32]string{1: "x://1"}
	}
	for _, place := range []struct {
		seed        uint64 // of eitherStrip's
		row, beside int    // the strip's and the one by it
		there       string // what that row shows else
	}{{1, 23, 22, "line 123"}, {3, 0, 1, "line 100"}} {
		over := func(c *client, d *desk, what, want string) {
			t.Helper()
			for range 3 { // which stays, however many frames are drawn
				c.owed = true
				c.draw()
				frame, _ := d.last()
				if row := texts(frame, 80)[place.row]; row != want {
					t.Fatalf("%s, row %d shows %q, want %q", what, place.row, row, want)
				}
			}
		}
		for _, modes := range []core.Mode{0, asks} {
			c, d := windowed(eitherStrip(place.seed), modes)
			theirs := func(what string, y int, want bool) {
				t.Helper()
				c.event(down(y, 0))
				c.event(pointer(3, y, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0))
				ms := slices.DeleteFunc(said(c), func(m wire.Message) bool { return m.Type() != wire.TypeInput })
				if len(ms) != map[bool]int{true: 2}[want && modes != 0] || len(ms) > 0 && ms[0].(*wire.Input).Event.MouseY != y {
					t.Errorf("modes %#x, %s: the program is told %v, want its press and release on row %d: %v", modes, what, ms, y, want && modes != 0)
				}
			}
			over(c, d, "with nothing said", place.there)
			theirs("a press on the row", place.row, true)
			linked(c.focus)
			c.event(pointer(3, place.row, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
			over(c, d, "the pointer over a link there", " x://1")
			theirs("a press on the link", place.row, true)
			c.event(down(place.row, terminal.ModCtrl|terminal.ModShift))
			over(c, d, "it clicked", " "+notOpened+"x is not in links.schemes")
			theirs("a press on the message", place.row, false)
			theirs("a press beside it", place.beside, true)
			c.event(pointer(4, place.row, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
			over(c, d, "the pointer moved beneath it", " "+notOpened+"x is not in links.schemes")
			c.event(pointer(3, 5, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
			over(c, d, "the pointer over a link shown", " x://1")
		}

		c, d := windowed(eitherStrip(place.seed), 0)
		c.focus.screen.State.CursorY = int32(place.row)
		pressed(t, c, "shift_page_up")
		frame, _ := d.last()
		if rows := slices.Delete(texts(frame, 80), place.row, place.row+1); rows[0] != "line 78" || rows[22] != "line 100" || c.focus.screen.Back != 22 {
			t.Errorf("a page back from the live screen shows %q to %q; want its first line, 100, to stay", rows[0], rows[22])
		}
		linked(c.focus)
		c.event(pointer(3, place.row, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
		over(c, d, "scrolled back, the pointer on the strip", " 1"+strings.Repeat(" ", 71)+"22/100")
		drag := func(what string, y, back int, cells func(sel view.Selection) view.Spot, want view.Spot) {
			t.Helper()
			c.event(down(6, 0))
			c.event(pointer(3, y, terminal.MouseBtnLeft, terminal.MouseActionDrag, 0))
			if c.creep(); c.focus.screen.Back != back {
				t.Errorf("a drag held on %s leaves the view %d lines back, want %d", what, c.focus.screen.Back, back)
			}
			if at := cells(c.focus.sel.cells); at != want {
				t.Errorf("a drag held on %s selects to %+v, want %+v", what, at, want)
			}
			c.event(pointer(3, y, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0))
			c.pressed = press{} // so that the next is none's double
		}
		start, end := func(sel view.Selection) view.Spot { return sel.Start }, func(sel view.Selection) view.Spot { return sel.End }
		if place.row > 0 {
			drag("the strip", 23, 21, end, view.Spot{Line: 100 - 21 + 22, X: 79})
			drag("the first row", 0, 22, start, view.Spot{Line: 100 - 22, X: 3})
		} else {
			drag("the strip", 0, 23, start, view.Spot{Line: 100 - 23, X: 0})
			drag("the last row", 23, 22, end, view.Spot{Line: 100 - 22 + 22, X: 3})
		}
	}

	// With a row of its own at the top it is no program's, and the rows under it are the screen's
	cfg := unthemed()
	cfg.Strip.Top = true
	c, d := windowed(cfg, asks)
	c.draw()
	if frame, _ := d.last(); !slices.Equal(texts(frame, 80)[:3], []string{" 1", "line 100", "line 101"}) {
		t.Errorf("the frame begins with %q", texts(frame, 80)[:3])
	}
	for y, want := range map[int][]int{0: nil, 1: {0}, 24: {23}} {
		c.event(down(y, 0))
		var at []int
		for _, m := range said(c) {
			if in, ok := m.(*wire.Input); ok {
				at = append(at, in.Event.MouseY)
			}
		}
		if c.event(pointer(3, y, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0)); !slices.Equal(at, want) {
			t.Errorf("a press on row %d is told as on %v, want %v", y, at, want)
		}
		said(c)
	}
	c.focus.screen.Back, c.pointing = 5, false // nested, where the terminal's pointer is the program's still
	c.event(down(1, 0))
	if ms := said(c); len(ms) != 1 || ms[0].(*wire.Input).Event.MouseY != 0 {
		t.Errorf("scrolled back, a press on the first row under the strip is told as %v", ms)
	}
}

// scrolling is a core of 8 columns by high rows whose every line reads a number of its
// own, as a shell leaves it, or a program that erased the rows below its cursor, or the
// screen whole. Its history holds a screen's lines or more, and may be full.
func scrolling(r *rand.Rand, high int) *vt.VT {
	k, n := vt.New(8, high, []int{high, high + r.IntN(20), 1000}[r.IntN(3)]), 0
	write := func(lines int) {
		for i := range lines {
			if n++; i > 0 {
				k.Feed([]byte("\r\n"))
			}
			k.Feed(strconv.AppendInt(nil, int64(n), 10))
		}
	}
	write(high + 1 + r.IntN(50))
	switch r.IntN(3) {
	case 0:
		k.Feed(fmt.Appendf(nil, "\x1b[%dA\r\x1b[J", 1+r.IntN(high)))
		write(1)
	case 1:
		k.Feed([]byte("\x1b[H\x1b[2J"))
		write(1 + r.IntN(2*high))
	}
	return k
}

// Scrolled back anywhere, a view shows the lines it did once a screen made shorter is
// as tall again, whatever heights it went by and however the server gathered them into
// updates, and each frame on the way shows the first of them. None is missing but one
// a full history lost, where the view is at the oldest line left.
func TestAViewShowsTheLinesItDidOnceAShorterScreenIsUndone(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) { // no time passes, so no frame is drawn for having waited long enough
		for seed := range uint64(5000) {
			r := rand.New(rand.NewPCG(seed, 0))
			high := 2 + r.IntN(9)
			k := scrolling(r, high)
			held, lines := int(k.State().History), uint32(k.State().Lines)
			back := 1 + r.IntN(held)
			d := drive(t, eitherStrip(seed), k, back)
			// Every line by its place, blank rows past the last, and how many of them history has lost
			all, before := append(texts(d.rows(-held, held+high), 8), make([]string, high)...), d.shown()
			lost := func() int { return held + int(int32(uint32(k.State().Lines)-lines)) - int(k.State().History) }
			d.check = func(rows []string) {
				s := &d.client.focus.screen
				at := held + int(int32(uint32(s.State.Lines)-lines)) - s.Back
				if at != held-back && (at < held-back || at > lost()) {
					t.Fatalf("seed %d: %d of %d lines back, a frame on the way starts at line %d", seed, back, held, at)
				}
				for y, row := range rows {
					want := all[at+y]
					if y >= int(s.State.Rows) { // the window is ahead of its session
						want = ""
					}
					if row != want && (row != "" || at+y >= lost()) {
						t.Fatalf("seed %d: from %q, %d of %d lines back, a frame on the way shows %q", seed, before, back, held, rows)
					}
				}
			}
			for range 1 + r.IntN(6) {
				d.sizes = append(d.sizes, [2]int{8, 1 + r.IntN(high)})
			}
			d.sizes = append(d.sizes, [2]int{8, high})
			d.settle(r)
			if got, want := d.shown(), all[max(held-back, lost()):][:high-1+d.strip]; !slices.Equal(got, want) {
				t.Fatalf("seed %d: %d of %d lines back, the view shows %q, want %q, before %q", seed, back, held, got, want, before)
			}
		}
	})
}

// flowing is a core of cols columns by high rows whose text is lines of up to four rows,
// some of them blank, each cell's rune its own, narrow or wide; its history may be full
func flowing(r *rand.Rand, cols, high int) *vt.VT {
	k, narrow, wide := vt.New(cols, high, []int{60 + r.IntN(60), 5000}[r.IntN(2)]), rune(0xe000), rune(0x4e00)
	for line := range high + 5 + r.IntN(60) {
		if line > 0 {
			k.Feed([]byte("\r\n"))
		}
		for n := r.IntN(4*cols) * r.IntN(4) / 3; n > 0; n-- {
			if r.IntN(3) > 0 {
				k.Feed([]byte(string(narrow)))
				narrow++
			} else {
				k.Feed([]byte(string(wide)))
				wide++
			}
		}
	}
	return k
}

// every is a core's every row, history's oldest first
func every(k *vt.VT) []string {
	st := k.State()
	cells := make([]core.Cell, int(st.History+st.Rows)*int(st.Cols))
	k.Rows(cells, -int(st.History), int(st.History+st.Rows))
	return texts(cells, int(st.Cols))
}

// On new widths and heights a view scrolled back keeps the text it began with on its first
// line, in each frame on the way too, however the server gathers the sizes and whatever a
// program writes meanwhile, over its last line too; and at its first size again it shows the
// lines it did, or what it was scrolled to since. Text on the live screen or out of history
// is kept no more, and a selection being made goes.
func TestAViewKeepsItsTextOnANewWidth(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		kept, legs := 0, 0
		for seed := range uint64(3000) {
			cfg := eitherStrip(seed)
			cfg.Pointer = config.PointerAlterm
			cols, high := 4+int(seed%9), 4+int(seed%7)
			r := rand.New(rand.NewPCG(seed, 0))
			k := flowing(r, cols, high)
			held := func() int { return int(k.State().History) }
			near := func() int { return 1 + r.IntN(min([]int{high, 5000}[r.IntN(2)], held())) } // as often few lines back as many
			d := drive(t, cfg, k, near())
			d.none = seed%3 == 0 // and it is found by its text alone
			above := d.client.above(d.client.focus)
			d.draw(d.client.event(pointer(0, above, terminal.MouseBtnLeft, terminal.MouseActionPress, 0)))
			d.draw(d.client.event(pointer(3, above+1, terminal.MouseBtnLeft, terminal.MouseActionDrag, 0)))
			if d.client.focus.sel == nil {
				t.Fatal("no selection is being made")
			}
			for leg := 0; leg < 2 && held() > 0; leg++ {
				s := d.client.focus
				if leg > 0 {
					d.check, d.took = func([]string) {}, func() {}
					by := near() - s.screen.Back
					if by == 0 {
						break
					}
					d.client.scroll(s, by)
					d.draw(nil)
					d.settle(r)
				}
				back, rows := s.screen.Back, every(k)
				first := held() - back
				lead := slices.IndexFunc(rows[first:held()], func(row string) bool { return row != "" })
				if lead < 0 || lead >= int(k.State().Rows) {
					break // blank rows alone, which no text tells apart
				}
				drawn, _ := utf8.DecodeRuneInString(strings.TrimLeft(rows[first+lead], " "))
				begins := func(rows []string) int {
					return slices.IndexFunc(rows, func(row string) bool { return strings.ContainsRune(row, drawn) })
				}
				gone := false // on the live screen, or out of history, as the core had it once
				d.took = func() {
					back := held() - begins(every(k)) + lead
					gone = gone || back <= 0 || back > held()
				}
				d.check = func(rows []string) {
					st := s.screen.State
					ahead := d.term.w < int(st.Cols) || lead >= min(d.term.h-1, int(st.Rows)) // of the session, or it of the window
					if at := begins(rows); !gone && at != lead && (at >= 0 || !ahead) {
						t.Fatalf("seed %d: %d lines back, the text of line %d is on line %d of a frame on the way, %q", seed, back, lead, at, rows)
					}
				}
				sizes := [][2]int{{int(k.State().Cols) + 1 + r.IntN(8), 4 + r.IntN(9)}} // a page is as many lines as are written
				for range r.IntN(4) {
					sizes = append(sizes, [2]int{3 + r.IntN(20), 4 + r.IntN(9)})
				}
				if r.IntN(2) == 0 {
					sizes = append(sizes, [2]int{int(k.State().Cols), int(k.State().Rows)})
				}
				for i := range r.IntN(4) {
					d.writes = append(d.writes, []string{"\r\n", "\r\x1b[K"}[r.IntN(2)]+strconv.Itoa(i))
				}
				d.sizes = sizes
				d.settle(r)
				if legs++; gone {
					break
				}
				kept++
				st, want := k.State(), held()-begins(every(k))+lead
				if got := d.shown(); s.screen.Back != want || !slices.Equal(got, texts(d.rows(-want, int(st.Rows)-1+d.strip), int(st.Cols))) || d.client.focus.sel != nil {
					t.Fatalf("seed %d: %d lines back, by %v, the view is %d back, want %d and no selection, not %+v: %q", seed, back,
						sizes, s.screen.Back, want, d.client.focus.sel, got)
				}
			}
		}
		if kept < legs/2 {
			t.Errorf("%d of %d views alone kept their text off the live screen", kept, legs)
		}
	})
}

// On a new width a view scrolled back begins with the cell it did, which the server says where it went, though its text
// is that of every line, in each frame on the way and with the size undone; for one question and one answer of history.
// One that is not answered is waited for a moment, and the text looked for then.
func TestAViewIsWhereItsFirstCellWent(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		moved := 0
		for seed := range uint64(1500) {
			r := rand.New(rand.NewPCG(seed, 7))
			cols, high := 6+r.IntN(9), 4+r.IntN(7)
			k, n := vt.New(cols, high, 2000), 0 // each cell in a color of its own, and all of one rune
			for range high + 20 + r.IntN(200) {
				for range r.IntN(3) * r.IntN(3*cols) {
					n++
					k.Feed(fmt.Appendf(nil, "\x1b[38;2;%d;%d;%dma", n>>16, n>>8&255, n&255))
				}
				k.Feed([]byte("\r\n"))
			}
			begins := func(cells []core.Cell, cols int) (at, row int) { // the first color, and the row that is in
				for i, c := range cells {
					if c.Rune == 'a' {
						return int(c.Fg.R)<<16 | int(c.Fg.G)<<8 | int(c.Fg.B), i / cols
					}
				}
				return 0, 0
			}
			d := drive(t, eitherStrip(seed), k, 1+r.IntN(int(k.State().History)))
			s := d.client.focus
			first, lead := begins(d.rows(-s.screen.Back, high), cols)
			if first == 0 || lead > 2 || s.screen.Back <= lead+high {
				continue // blank lines alone, or too near to the live screen to stay off that
			}
			is := func(what string) {
				t.Helper()
				st := k.State()
				line := -s.screen.Back + lead
				got := d.rows(line, 1)
				for _, c := range got {
					if int(c.Fg.R)<<16|int(c.Fg.G)<<8|int(c.Fg.B) == first && c.Rune == 'a' {
						return
					}
				}
				at, _ := begins(got, int(st.Cols))
				t.Fatalf("seed %d, %s: %d lines back at %d columns the view's row %d begins with cell %d, want %d in it", seed, what, s.screen.Back, st.Cols, lead, at, first)
			}
			if d.lost = seed%10 == 9; d.lost { // which leaves what it shows about where it was, or where that text is as well
				d.sizes = [][2]int{{cols + 1, high}}
				d.settle(r)
				if s.sought.reach == 0 {
					t.Fatalf("seed %d: the view is found with no answer", seed)
				}
				time.Sleep(rowsWait)
				d.draw(nil)
				if d.settle(r); s.sought.reach != 0 || s.seeking() || !slices.Equal(d.shown(), texts(d.rows(-s.screen.Back, high-1+d.strip), cols+1)) {
					t.Fatalf("seed %d: a question not answered leaves the view %d lines back, showing %q", seed, s.screen.Back, d.shown())
				}
				continue
			}
			for range 1 + r.IntN(4) {
				d.sizes = append(d.sizes, [2]int{3 + r.IntN(20), high})
			}
			d.settle(r)
			is("on new widths")
			d.sizes = [][2]int{{cols, high}}
			d.settle(r)
			is("the first width again")
			if moved++; s.sought.reach != 0 {
				t.Fatalf("seed %d: the view is looked for yet", seed)
			}
		}
		if moved < 500 {
			t.Errorf("%d views alone were moved", moved)
		}

		k := vt.New(8, 6, 5000)
		for range 2000 {
			k.Feed([]byte("the same\r\n"))
		}
		d := drive(t, unthemed(), k, 1500)
		rows := 0
		d.took = func() { rows++ }
		d.sizes = [][2]int{{4, 6}}
		if d.settle(rand.New(rand.NewPCG(0, 0))); d.wheres != 1 || rows > 2 || d.client.focus.screen.Back != 3005 { // the size, and history's rows once; five lines of the screen take five rows more
			t.Errorf("every line cut in two, the view is %d lines back of 1500 after %d questions and %d answers of history", d.client.focus.screen.Back, d.wheres, rows-1)
		}
	})
}

// A view put back on its text asks for the rows a taller screen shows below it, though the
// answers before ended with that text and then brought nothing
func TestAViewFoundAgainAsksForTheRowsItShows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const cols, high = 9, 12
		k := vt.New(8, 6, 500)
		for i := range 60 {
			k.Feed(fmt.Appendf(nil, "line %d\r\n", i))
		}
		d := drive(t, unthemed(), k, 20)
		first := d.shown()[0]
		d.term.w, d.term.h = cols, high+1
		d.draw(d.client.event(terminal.Event{Type: terminal.EventResize, Width: cols, Height: high + 1}))
		k.Resize(cols, high)
		d.update()
		next := func() wire.Message { m := d.sent[0]; d.sent = d.sent[1:]; return m }
		d.draw(d.client.handle(next()))
		d.none = true // so that it is found by its text
		d.where(d.asked[len(d.asked)-1].(*wire.Where))
		d.draw(d.client.handle(next()))
		short := d.answer(d.asked[len(d.asked)-1].(*wire.History))
		short.Cells = short.Cells[:cols*(slices.Index(texts(short.Cells, cols), first)+6)]
		for _, r := range []*wire.Rows{short, {Session: 1, Row: -1, Cols: cols, Lines: k.State().Lines}} {
			d.asked = nil
			d.send(r)
			d.draw(d.client.handle(next()))
		}
		d.settle(rand.New(rand.NewPCG(0, 0)))
		if got, want := d.shown(), texts(d.rows(-d.client.focus.screen.Back, high), cols); got[0] != first || !slices.Equal(got, want) {
			t.Errorf("the view that began with %q shows %q, where its session has %q", first, got, want)
		}
	})
}

// A view's text is looked for first as far into the rows as it was, so where a new width cuts
// every line in two it is found in two answers however far back it lies
func TestAViewsTextIsLookedForAsFarIntoTheRows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := vt.New(8, 6, 5000)
		for i := range 2000 {
			k.Feed(fmt.Appendf(nil, "%04dtext\r\n", i))
		}
		d := drive(t, unthemed(), k, 1500)
		first := d.shown()[0]
		d.term.w = 4
		d.draw(d.client.event(terminal.Event{Type: terminal.EventResize, Width: 4, Height: 7}))
		k.Resize(4, 6)
		d.update()
		asks := 0
		for d.none = true; len(d.sent) > 0; {
			m := d.sent[0]
			d.sent, d.asked = d.sent[1:], nil
			d.draw(d.client.handle(m))
			for _, m := range d.asked {
				switch m := m.(type) {
				case *wire.Where:
					d.where(m)
				case *wire.History:
					asks++
					d.send(d.answer(m))
				}
			}
		}
		if got := d.shown()[0]; got != first[:4] || asks > 2 {
			t.Errorf("the view that began with %q begins with %q after %d answers, want it after 2 at most", first, got, asks)
		}
	})
}

// A view the alternate screen takes live as a new width cuts its lines stays live once that
// is left: what it showed is looked for no more
func TestAViewTakenLiveStaysLive(t *testing.T) {
	c, _ := windowed(unthemed(), 0)
	s := c.focus
	c.scroll(s, 5)
	n := numbered{cols: 40, rows: 12, lines: 1<<32 + 111, held: 111}
	for seq, modes := range []core.Mode{core.ModeAltScreen, 0} {
		u := n.update(uint32(seq+1), 0)
		u.State.Modes = modes
		c.handle(arrives(u))
	}
	c.event(pointer(0, 0, terminal.MouseBtnLeft, terminal.MouseActionPress, 0))
	c.event(pointer(3, 1, terminal.MouseBtnLeft, terminal.MouseActionDrag, 0))
	said(c)
	c.draw()
	if ms := said(c); s.screen.Back != 0 || !reflect.DeepEqual(ms, []wire.Message{&wire.Ack{Session: 1, Seq: 2}}) {
		t.Errorf("selecting on the live screen: %d lines back, and the server is sent %#v, want the update's Ack alone", s.screen.Back, ms)
	}
}

// A line written on since the server read it for an answer is shown as it now reads:
// one that had come back onto the screen as an update overtook the answer, and one the
// answer read on the screen, asked for by a window taller than the session
func TestALineWrittenOnSinceItsAnswerIsShownAsItReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		asks := func(back, high int) *driven { // for all it shows in high rows
			k := vt.New(8, 4, 100)
			k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8"))
			d := drive(t, unthemed(), k, back)
			d.term.h = high + 1
			d.client.view.Resize(8, high+1)
			d.client.focus.screen.History, d.client.owed = view.History{}, true
			d.draw(nil)
			return d
		}
		reads := func(d *driven, want ...string) { // in every frame on
			t.Helper()
			d.check = func(rows []string) {
				if !slices.Equal(rows[:len(want)], want) {
					t.Errorf("a frame shows %q, want %q", rows, want)
				}
			}
			d.settle(rand.New(rand.NewPCG(0, 0)))
			d.check(d.shown())
		}
		d := asks(4, 4)
		late := d.answer(d.asked[0].(*wire.History))
		d.asked = nil
		d.core.Resize(8, 6)
		d.core.Feed([]byte("\x1b[HX\x1b[6;2H"))
		d.core.Resize(8, 4)
		d.update()
		d.send(late)
		reads(d, "1", "2", "X", "4")

		d = asks(1, 7)
		reads(d, "4", "5", "6", "7")
		d.core.Feed([]byte("\x1b[HX\x1b[4;2H\r\n9"))
		d.owed = true
		reads(d, "4", "X", "6", "7")
	})
}

// awaits reads the client's messages until one is want
func (s *script) awaits(want wire.Message) {
	s.t.Helper()
	for {
		if m := s.says(); reflect.DeepEqual(m, want) {
			return
		}
	}
}

func (f *fake) mode() terminal.MouseMode {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.mouse
}

// pointer is the pointer's event at x, y
func pointer(x, y int, btn terminal.MouseButton, action terminal.MouseAction, mods terminal.Modifier) terminal.Event {
	return terminal.Event{Type: terminal.EventMouse, MouseX: x, MouseY: y, MouseBtn: btn, MouseAction: action, Modifiers: mods}
}

// While the view is scrolled back a scroll's key needs no prefix, and a key the
// program reads, one of another command's behind the prefix too, takes the view back
// to the live screen on its way to it, but a modifier alone
func TestAKeyTheProgramReadsTakesTheViewLive(t *testing.T) {
	n := numbered{cols: 12, rows: 3, lines: 6, held: 6}
	term := newFake(n.cols, n.rows+1)
	played := listen(t, func(s *script) {
		s.start(1, n.cols, n.rows, make([]core.Cell, n.cols*n.rows))
		s.send(n.update(1, 0))
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		term.events <- prefix
		term.events <- keyOf(terminal.KeyUp, 0)
		h := &wire.History{Session: 1, Row: -3, N: 3}
		s.expect(h)
		s.send(n.answer(h, 6))
		term.shows(t, "line 5", "line 6", "line 7")
		term.events <- keyOf(terminal.KeyUp, 0)
		term.shows(t, "line 4", "line 5", "line 6")
		term.events <- keyOf(terminal.KeyLeftShift, 0)
		s.expect(&wire.Input{Session: 1, Event: keyOf(terminal.KeyLeftShift, 0)})
		term.events <- keyOf(terminal.KeyKPDown, 0)
		term.shows(t, "line 5", "line 6", "line 7")
		term.events <- keyOf(terminal.KeyRune, 'c')
		s.expect(&wire.Input{Session: 1, Event: keyOf(terminal.KeyRune, 'c')})
		term.shows(t, "line 6", "line 7", "line 8")
	})
	runningOn(t, term, term.open, set(t, "[keys.view]\nline_up = \"prefix up\"\nline_down = \"prefix down\"\n"), played)
}

// Alterm takes the pointer in the window, and nested where the settings give
// it, where the program shown does not take it or the settings' modifier is held:
// the wheel scrolls history there, and else a press and its release are the program's
func TestAltermTakesThePointerWhereTheProgramDoesNot(t *testing.T) {
	const shift, alt = terminal.ModShift, terminal.ModAlt
	given := unthemed()
	given.Pointer, given.PointerModifier = config.PointerAlterm, alt
	for _, c := range []struct {
		name        string
		window      bool
		cfg         config.Config
		held, other terminal.Modifier
	}{{"in the window", true, unthemed(), shift, alt}, {"nested, given it", false, given, alt, shift}} {
		t.Run(c.name, func(t *testing.T) {
			n := numbered{cols: 12, rows: 3, lines: 6, held: 6}
			d := newDesk(n.cols, n.rows+1)
			open := d.fake.open
			if c.window {
				open = d.open
			}
			at := func(btn terminal.MouseButton, action terminal.MouseAction, mods terminal.Modifier) terminal.Event {
				return pointer(2, 1, btn, action, mods)
			}
			played := listen(t, func(s *script) {
				s.start(1, n.cols, n.rows, make([]core.Cell, n.cols*n.rows))
				s.send(n.update(1, 0))
				s.expect(&wire.Ack{Session: 1, Seq: 1})
				if m := d.mode(); m != terminal.MouseModeClick|terminal.MouseModeDrag {
					t.Errorf("the terminal reports the pointer as %v", m)
				}
				d.events <- at(terminal.MouseBtnWheelUp, terminal.MouseActionPress, 0)
				h := &wire.History{Session: 1, Row: -5, N: 5}
				s.expect(h)
				s.send(n.answer(h, 6))
				d.shows(t, "line 3", "line 4", "line 5")
				d.events <- at(terminal.MouseBtnWheelDown, terminal.MouseActionPress, 0)
				d.shows(t, "line 6", "line 7", "line 8")
				u := n.update(2, 0)
				u.State.Modes = core.ModeMouseClick
				s.send(u)
				s.expect(&wire.Ack{Session: 1, Seq: 2})
				theirs := []terminal.Event{at(terminal.MouseBtnLeft, terminal.MouseActionPress, 0),
					at(terminal.MouseBtnLeft, terminal.MouseActionRelease, 0), at(terminal.MouseBtnWheelUp, terminal.MouseActionPress, c.other)}
				for _, ev := range append([]terminal.Event{at(terminal.MouseBtnLeft, terminal.MouseActionPress, c.held),
					at(terminal.MouseBtnLeft, terminal.MouseActionRelease, c.held)}, theirs...) {
					d.events <- ev
				}
				for _, ev := range theirs {
					s.expect(&wire.Input{Session: 1, Event: ev})
				}
			})
			runningOn(t, d.fake, open, c.cfg, played)
		})
	}
}

// A drag selects by the cell, a double press by the word and a triple by the
// line, and held at the top across the screen's edge into history, each to the
// primary selection as it is made, a triple's word first; the copy command, or
// its chord, hands the last to the clipboard
func TestThePointerSelectsForThePrimarySelection(t *testing.T) {
	const cols, rows = 12, 3
	d := newDesk(cols, rows+1)
	left := func(x, y int, action terminal.MouseAction) terminal.Event {
		return pointer(x, y, terminal.MouseBtnLeft, action, 0)
	}
	post := func(evs ...terminal.Event) {
		for _, ev := range evs {
			d.events <- ev
		}
	}
	clicks := func(x, y, n int) {
		for range n {
			post(left(x, y, terminal.MouseActionPress), left(x, y, terminal.MouseActionRelease))
		}
	}
	played := listen(t, func(s *script) {
		screen := text(cols, "a b", "hello world", "x")
		s.start(1, cols, rows, screen)
		u := update(1, 1, cols, rows, screen, 0)
		u.State.Lines, u.State.History = 2, 2
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		post(left(0, 1, terminal.MouseActionPress), left(4, 1, terminal.MouseActionDrag), left(4, 1, terminal.MouseActionRelease))
		d.awaitCopy(t, terminal.SelectionPrimary, "hello")
		post(chord('c', terminal.ModCtrl|terminal.ModShift))
		d.awaitCopy(t, terminal.SelectionClipboard, "hello")
		clicks(8, 1, 2)
		d.awaitCopy(t, terminal.SelectionPrimary, "world")
		clicks(1, 1, 3)
		d.awaitCopy(t, terminal.SelectionPrimary, "hello")
		d.awaitCopy(t, terminal.SelectionPrimary, "hello world")
		post(left(4, 1, terminal.MouseActionPress), left(0, 0, terminal.MouseActionDrag))
		h := &wire.History{Session: 1, Row: -3, N: 3}
		s.expect(h)
		s.send(&wire.Rows{Session: 1, Row: -2, Cols: cols, Lines: 2, Cells: text(cols, "h0", "h1")})
		d.shows(t, "h0", "h1", "a b")
		post(left(0, 0, terminal.MouseActionRelease))
		d.awaitCopy(t, terminal.SelectionPrimary, "h0\nh1\na b\nhello")
		post(prefix, keyOf(terminal.KeyRune, 'y'))
		d.awaitCopy(t, terminal.SelectionClipboard, "h0\nh1\na b\nhello")
	})
	runningOn(t, d.fake, d.open, unthemed(), played)
}

// The window's chords run their commands with no prefix, but one that scrolls is
// the program's on the alternate screen; nested, each is the program's
func TestTheWindowsChordsRunTheirCommands(t *testing.T) {
	tab, page := chord('t', terminal.ModCtrl|terminal.ModShift), keyOf(terminal.KeyPageUp, 0)
	page.Modifiers = terminal.ModShift
	for _, where := range []string{"in the window", "nested, where the settings have it so"} {
		t.Run(where, func(t *testing.T) {
			n := numbered{cols: 12, rows: 3, lines: 6, held: 6}
			d, cfg := newDesk(n.cols, n.rows+1), unthemed()
			open := d.open
			if cfg.Nested = where != "in the window"; cfg.Nested {
				open = d.fake.open
			}
			played := listen(t, func(s *script) {
				s.start(1, n.cols, n.rows, make([]core.Cell, n.cols*n.rows))
				s.send(n.update(1, 0))
				s.expect(&wire.Ack{Session: 1, Seq: 1})
				d.events <- page
				s.expect(&wire.History{Session: 1, Row: -4, N: 4})
				s.send(update(1, 2, n.cols, n.rows, make([]core.Cell, n.cols*n.rows), core.ModeAltScreen))
				s.expect(&wire.Ack{Session: 1, Seq: 2})
				d.events <- page
				s.expect(&wire.Input{Session: 1, Event: page})
				d.events <- tab
				s.opens(n.cols, n.rows, update(2, 0, n.cols, n.rows, make([]core.Cell, n.cols*n.rows), 0))
			})
			runningOn(t, d.fake, open, cfg, played)
		})
	}
	t.Run("nested", func(t *testing.T) {
		term := newFake(4, 3)
		played := listen(t, func(s *script) {
			s.start(1, 4, 2, make([]core.Cell, 8))
			for _, ev := range []terminal.Event{page, tab} {
				term.events <- ev
				s.expect(&wire.Input{Session: 1, Event: ev})
			}
		})
		running(t, term, played)
	})
}

// said is what c has to say to the server since it was last asked
func said(c *client) (ms []wire.Message) {
	for r := (&reader{src: bytes.NewReader(nil), buf: slices.Clone(c.out)}); ; {
		m, err := r.next()
		if err != nil {
			c.out = c.out[:0]
			return ms
		}
		ms = append(ms, m)
	}
}

// arrives is m as a client's reader has it
func arrives(m wire.Message) wire.Message {
	m, _ = (&reader{src: bytes.NewReader(nil), buf: wire.Append(nil, m)}).next()
	return m
}

// windowed is a client of a window, its text cfg's size, that shows a session of 24 rows whose
// program set modes, 100 lines of history held
func windowed(cfg config.Config, modes core.Mode) (*client, *desk) {
	d := newDesk(80, 25-int(cfg.Strip.Row)) // the strip's row, or none
	d.cell = float64(cfg.TextSize)
	c := newClient(d, io.Discard, cfg)
	joins(c, 1)
	n := numbered{cols: 80, rows: 24, lines: 100, held: 100}
	u := n.update(0, 0)
	u.State.Modes = modes
	c.handle(arrives(u))
	said(c)
	return c, d
}

// [keys.show] shows the tab at that place on the strip, whichever session it is by then, and do
// nothing past the last tab, nor over the one shown, whose mode goes on
func TestATabIsShownByItsPlace(t *testing.T) {
	var text strings.Builder
	text.WriteString("[keys.tab]\nlast = \"prefix l\"\n[keys.show]\n")
	for n := 1; n <= 10; n++ {
		fmt.Fprintf(&text, "tab_%d = [\"alt_%d\", \"prefix %[2]d\"]\n", n, n%10)
	}
	cfg := set(t, text.String())
	for tabs := 1; tabs <= 12; tabs++ {
		synctest.Test(t, func(t *testing.T) {
			p := play(cfg, true)
			for range tabs - 1 {
				p.event(stroke(t, "ctrl_shift_t"))
				p.serve()
			}
			at := tabs
			shows := func(what, keys string, want int) {
				t.Helper()
				for _, k := range strings.Fields(keys) {
					p.event(stroke(t, k))
				}
				p.serve()
				if got := slices.IndexFunc(p.hub.groups[0].tabs, func(t *hubTab) bool { return t.focus == p.focus.id }) + 1; got != want {
					t.Errorf("of %d tabs, %s: the tab at %d is shown, want %d", tabs, what, got, want)
				}
				at = want
			}
			for _, n := range []int{1, 10, 3, 9, 2, 2, 8, 4, 7, 5, 6, 1} {
				want := at
				if n <= tabs {
					want = n
				}
				shows(fmt.Sprintf("the key of place %d", n), fmt.Sprintf("alt_%d", n%10), want)
			}
			if shows("the mode over the first", "ctrl_shift_space alt_1", 1); p.focus.mode == nil {
				t.Error("the mode is left by the key of the tab it is over")
			}
			if tabs > 2 {
				first := p.focus
				if shows("another by its place in the mode", "ctrl_b 2", 2); p.focus.mode != nil || first.mode == nil || first.attached {
					t.Error("the mode goes with the tab shown, and not on over its pane")
				}
				if shows("the one before", "ctrl_b l", 1); p.focus != first || first.mode == nil {
					t.Error("the mode is not as it was left")
				}
				p.hands(p.hub.ends(0, p.hub.groups[0].tabs[1].focus))
				shows("the second gone, its place's key", "alt_2", 2)
			}
		})
	}
}

// The commands that zoom, each by its binding and by its chord, step the window's text
// through the sizes its font draws whole in the display's own pixels and no further, from
// one between two to the next of them, and back to the size it opened at; their keys are
// never the program's
func TestTheZoomStepsThroughTheSizesTheFontDrawsWhole(t *testing.T) {
	for _, c := range []struct {
		opens   int
		density float64
		keys    string
		want    []float64 // the display's pixels
	}{
		{24, 1, "==", []float64{26, 28}}, {16, 1, "------", []float64{14, 12, 10, 8}}, {24, 1, "=0-0", []float64{26, 24, 22, 24}},
		{17, 1, "=", []float64{18}}, {17, 1, "-", []float64{16}}, {17, 1, "==0--", []float64{18, 20, 17, 16, 14}},
		{8, 1, "-=", []float64{10}}, {7, 1, "-=", []float64{8}}, {94, 1, "==-", []float64{96, 94}},
		{95, 1.5, "==", []float64{144}}, {24, 1.5, "=0-0", []float64{38, 36, 34, 36}},
		{24, 113. / 96, "==-", []float64{30, 32, 30}}, // where 30 pixels in dp come back as less than 30
	} {
		for _, alone := range []bool{false, true} {
			cfg := set(t, "[keys.window]\nzoom_in = [\"prefix =\", \"ctrl_=\"]\nzoom_out = [\"prefix -\", \"ctrl_-\"]\nzoom_reset = [\"prefix 0\", \"ctrl_0\"]\n")
			cfg.TextSize = c.opens
			cl, d := windowed(cfg, core.ModeAltScreen) // which keeps no key of these for itself
			d.density = c.density
			for _, r := range c.keys {
				if alone {
					cl.event(chord(r, terminal.ModCtrl))
				} else {
					cl.event(prefix)
					cl.event(keyOf(terminal.KeyRune, r))
				}
			}
			same := func(dp, want float64) bool { return math.Abs(dp*c.density-want) < 1e-9 }
			if ms := said(cl); !slices.EqualFunc(d.sizes, c.want, same) || len(ms) > 0 {
				t.Errorf("from %d at %v of the display's to a pixel, %q pressed, alone %v: the sizes asked for are %v, want %v over that, and the server was sent %v",
					c.opens, c.density, c.keys, alone, d.sizes, c.want, ms)
			}
		}
	}
}

// The wheel zooms the window's text with the settings' modifier held, that which takes the
// pointer from a program beside it or not, and else scrolls, as it does whatever is held
// where the settings name none; a program that takes the pointer is sent it but with both
func TestTheWheelZoomsWithItsModifierHeld(t *testing.T) {
	const ctrl, alt, shift = terminal.ModCtrl, terminal.ModAlt, terminal.ModShift
	for _, c := range []struct {
		zooms, held terminal.Modifier
		modes       core.Mode
		want        string
	}{
		{ctrl, ctrl, 0, "zooms"}, {ctrl, ctrl | shift, 0, "zooms"}, {alt, alt, 0, "zooms"},
		{ctrl, 0, 0, "scrolls"}, {ctrl, shift, 0, "scrolls"}, {ctrl, ctrl | alt, 0, "scrolls"}, {alt, ctrl, 0, "scrolls"},
		{0, ctrl, 0, "scrolls"}, {0, 0, 0, "scrolls"},
		{ctrl, ctrl, core.ModeMouseClick, "is the program's"}, {ctrl, ctrl | shift, core.ModeMouseClick, "zooms"},
	} {
		cfg := unthemed()
		cfg.ZoomModifier = c.zooms
		cl, d := windowed(cfg, c.modes)
		wheel := func(btn terminal.MouseButton) { cl.event(pointer(5, 5, btn, terminal.MouseActionPress, c.held)) }
		wheel(terminal.MouseBtnWheelUp)
		back, sizes, ms := cl.focus.screen.Back, slices.Clone(d.sizes), said(cl)
		wheel(terminal.MouseBtnWheelDown)
		got := "does nothing"
		switch {
		case len(ms) == 1 && back == 0 && len(sizes) == 0:
			got = "is the program's"
		case len(ms) == 0 && back == wheelLines && len(sizes) == 0 && cl.focus.screen.Back == 0:
			got = "scrolls"
		case len(ms) == 0 && back == 0 && slices.Equal(d.sizes, []float64{26, 24}):
			got = "zooms"
		}
		if got != c.want {
			t.Errorf("the modifier %v, %v held, modes %#x: the wheel %s, want it %s", c.zooms, c.held, c.modes, got, c.want)
		}
	}
}

// Full screen is asked for by its binding and its chord, the state the window's manager
// does not say it is in however often it is asked before that answers
func TestFullScreenIsAskedForAgainstWhatTheManagerSays(t *testing.T) {
	cfg := unthemed()
	cfg.Keys[config.Alone][config.CommandFullscreen] = []config.Chord{{Key: terminal.KeyF11}}
	c, d := windowed(cfg, core.ModeAltScreen)
	for _, full := range []bool{false, true} {
		d.full = full
		for _, ev := range []terminal.Event{prefix, keyOf(terminal.KeyRune, 'f'), keyOf(terminal.KeyF11, 0)} {
			c.event(ev)
		}
	}
	if ms := said(c); !slices.Equal(d.fills, []bool{true, true, false, false}) || len(ms) > 0 {
		t.Errorf("asked for full screen %v, want on twice, then back twice, and the server was sent %v", d.fills, ms)
	}
}

// Nested, the window's commands do nothing after the prefix, their chords are the
// program's, and the wheel scrolls with their modifier held
func TestNestedTheOuterTerminalZooms(t *testing.T) {
	cfg := unthemed()
	cfg.Pointer = config.PointerAlterm
	term := newFake(30, 4)
	c := newClient(term, io.Discard, cfg)
	joins(c, 1)
	c.handle(arrives(numbered{cols: 30, rows: 3, lines: 9, held: 9}.update(0, 0)))
	said(c)
	for _, r := range "=-0f" {
		c.event(prefix)
		c.event(keyOf(terminal.KeyRune, r))
	}
	if ms := said(c); len(ms) > 0 || c.leading || c.message != "" {
		t.Errorf("after the prefix: the server is sent %v, and the strip says %q", ms, c.message)
	}
	for _, r := range "=-0" {
		c.event(chord(r, terminal.ModCtrl))
	}
	if ms := said(c); len(ms) != 3 {
		t.Errorf("alone: the program is sent %d of 3", len(ms))
	}
	c.event(pointer(5, 1, terminal.MouseBtnWheelUp, terminal.MouseActionPress, terminal.ModCtrl))
	if back := c.focus.screen.Back; back != wheelLines {
		t.Errorf("the wheel with Ctrl leaves the view %d lines back, want %d", back, wheelLines)
	}
}

// A zoom is one resize of the session a client shows, as a drag's step is, and the frame
// after it is the window's new size
func TestAZoomIsOneResizeOfTheSessionShown(t *testing.T) {
	const cols, rows = 40, 11
	d := newDesk(cols, rows+1)
	cells := make([]core.Cell, cols*rows)
	played := listen(t, func(s *script) {
		s.start(1, cols, rows, cells)
		d.events <- chord('t', terminal.ModCtrl|terminal.ModShift)
		s.opens(cols, rows, update(2, 0, cols, rows, cells, 0))
		s.loses(1)
		s.gains(2)
		s.expect(&wire.Ack{Session: 2, Seq: 0})
		d.events <- chord('=', terminal.ModCtrl)
		s.expect(&wire.Resize{Session: 2, Cols: 36, Rows: 10}) // a step of 24 pixels to 26, and none that is hidden
		x := keyOf(terminal.KeyRune, 'x')
		d.events <- x // nothing went between
		s.expect(&wire.Input{Session: 2, Event: x})
		if frame, _ := d.last(); len(frame) != 36*11 {
			t.Errorf("the frame after the zoom is %d cells, want 36 by 11", len(frame))
		}
	})
	runningOn(t, d.fake, d.open, unthemed(), played)
}

// The paste commands and a middle press paste the window's selections to the
// program shown; nested, with no selections to paste from, the strip says so
func TestThePasteCommandsPasteTheWindowsSelections(t *testing.T) {
	paste := func(text string) *wire.Input {
		return &wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventPaste, Text: text}}
	}
	t.Run("in the window", func(t *testing.T) {
		d := newDesk(30, 3)
		d.boards = [2]string{terminal.SelectionClipboard: "clipped", terminal.SelectionPrimary: "selected"}
		played := listen(t, func(s *script) {
			s.start(1, 30, 2, make([]core.Cell, 60))
			d.events <- prefix
			d.events <- keyOf(terminal.KeyRune, ']')
			s.expect(paste("clipped"))
			d.events <- terminal.Event{Type: terminal.EventKey, Key: terminal.KeyInsert, Modifiers: terminal.ModShift}
			s.expect(paste("selected"))
			d.events <- pointer(1, 1, terminal.MouseBtnMiddle, terminal.MouseActionPress, 0)
			s.expect(paste("selected"))
		})
		runningOn(t, d.fake, d.open, unthemed(), played)
	})
	t.Run("nested", func(t *testing.T) {
		term := newFake(50, 3)
		played := listen(t, func(s *script) {
			s.start(1, 50, 2, make([]core.Cell, 100))
			term.events <- prefix
			term.events <- keyOf(terminal.KeyRune, ']')
			term.await(t, noPaste)
		})
		running(t, term, played)
	})
}

// Shift+Insert pastes the primary selection, and on Windows, which has none, the
// clipboard
func TestShiftInsertPastesTheClipboardOnWindows(t *testing.T) {
	shift := keyOf(terminal.KeyInsert, 0)
	shift.Modifiers = terminal.ModShift
	for windows, want := range map[bool]string{true: "clipped", false: "selected"} {
		d := newDesk(30, 3)
		d.boards = [2]string{terminal.SelectionClipboard: "clipped", terminal.SelectionPrimary: "selected"}
		c := newClient(d, io.Discard, unthemed())
		c.windows = windows
		joins(c, 1)
		c.event(shift)
		var pasted []string
		for len(d.events) > 0 {
			if ev := <-d.events; ev.Type == terminal.EventPaste {
				pasted = append(pasted, ev.Text)
			}
		}
		if !slices.Equal(pasted, []string{want}) {
			t.Errorf("on Windows %v: pasted %q, want %q", windows, pasted, want)
		}
	}
}

// The terminal has the title and the cursor's shape that the shown session's
// program set, alterm's title and its own shape where it set none
func TestTheTerminalHasTheShownSessionsTitleAndCursor(t *testing.T) {
	term := newFake(30, 3)
	cells := make([]core.Cell, 60)
	shaped := func(id, seq uint32, shape terminal.CursorShape) *wire.Update {
		u := update(id, seq, 30, 2, cells, core.ModeCursorVisible)
		u.State.Cursor = uint8(shape)
		return u
	}
	played := listen(t, func(s *script) {
		s.start(1, 30, 2, cells)
		has := func(shapes []terminal.CursorShape, titles ...string) {
			t.Helper()
			for range 5000 {
				term.mu.Lock()
				same := slices.Equal(term.shapes, shapes) && slices.Equal(term.titles, titles)
				term.mu.Unlock()
				if same {
					return
				}
				time.Sleep(time.Millisecond)
			}
			term.mu.Lock()
			defer term.mu.Unlock()
			t.Errorf("the terminal was given the shapes %v and the titles %q, want %v and %q", term.shapes, term.titles, shapes, titles)
		}
		const own, bar, line = terminal.CursorDefault, terminal.CursorBar, terminal.CursorUnderlineBlink
		s.send(shaped(1, 1, bar), &wire.Title{Session: 1, Text: "one"})
		has([]terminal.CursorShape{bar}, "alterm", "one")
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'c')
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		s.opens(30, 2, shaped(2, 0, own))
		has([]terminal.CursorShape{bar, own}, "alterm", "one", "alterm")
		s.send(shaped(1, 2, line), &wire.Title{Session: 1, Text: "left by now"}, &wire.Title{Session: 2, Text: "two"})
		has([]terminal.CursorShape{bar, own}, "alterm", "one", "alterm", "two")
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'p')
		s.loses(1)
		s.gains(2)
		s.expect(&wire.Ack{Session: 2, Seq: 0})
		s.turns(1)
		s.awaits(&wire.Attach{Session: 1, Cols: 30, Rows: 2})
		s.send(&wire.Attached{Session: 1, Cols: 30, Rows: 2}, &wire.Title{Session: 1, Text: "still one"}, shaped(1, 1, line))
		has([]terminal.CursorShape{bar, own, line}, "alterm", "one", "alterm", "two", "still one")
		term.mu.Lock()
		defer term.mu.Unlock()
		if len(term.wrong) > 0 {
			t.Errorf("the terminal was given %q", term.wrong)
		}
	})
	running(t, term, played)
}

// The terminal has the shown session's clusters and, nested, its links by their
// numbers, which another session's take as it is shown; a frame goes with its plane
func TestTheTerminalNamesTheShownSessionsClustersAndLinks(t *testing.T) {
	term := newFake(30, 3)
	const first = core.ClusterFirst
	marked := func(id, seq uint32) *wire.Update {
		cells := make([]core.Cell, 60)
		cells[0].Rune = first
		u := update(id, seq, 30, 2, cells, 0)
		u.State.Clusters, u.Planes = 1, u.Dirty
		u.Extra = func(y int) []core.Extra { return append([]core.Extra{{Link: 1}}, make([]core.Extra, 29)...) }
		return u
	}
	played := listen(t, func(s *script) {
		answer := func(id uint32, runes, uri string) {
			t.Helper()
			for n := 0; n < 2; n++ {
				f, ok := s.says().(*wire.Fetch)
				for ; !ok; f, ok = s.says().(*wire.Fetch) { // its focus
				}
				switch {
				case f.Session == id && f.Kind == wire.FetchClusters && f.N == 0:
					s.send(&wire.Fetched{Session: id, Kind: f.Kind, Set: 1, Data: string(rune(len(runes))) + runes})
				case f.Session == id && f.Kind == wire.FetchLink && f.N == 1:
					s.send(&wire.Fetched{Session: id, Kind: f.Kind, N: 1, Data: uri})
				default:
					t.Errorf("the client fetched %+v", f)
				}
			}
		}
		has := func(runes, uri string) {
			t.Helper()
			var named map[rune]string
			var linked map[uint32]string
			var plane [][]core.Extra
			for range 5000 {
				term.mu.Lock()
				named, linked, plane = maps.Clone(term.named), maps.Clone(term.linked), term.planes[len(term.planes)-1]
				term.mu.Unlock()
				if len(named) == 1 && named[first] == runes && len(linked) == 1 && linked[1] == uri && len(plane) == 3 && plane[0][0].Link == 1 {
					return
				}
				time.Sleep(time.Millisecond)
			}
			t.Errorf("the terminal names its clusters %q and its links %v, its plane %v; want %q and %q", named, linked, plane, runes, uri)
		}
		s.start(1, 30, 2, make([]core.Cell, 60))
		s.send(marked(1, 1))
		answer(1, "e\u0301", "http://one")
		has("e\u0301", "http://one")
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'c')
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		s.opens(30, 2, marked(2, 0))
		answer(2, "o\u0308", "http://two")
		has("o\u0308", "http://two")
		term.events <- prefix
		term.events <- keyOf(terminal.KeyRune, 'p')
		s.expect(&wire.Ack{Session: 2, Seq: 0})
		s.turns(1)
		s.awaits(&wire.Attach{Session: 1, Cols: 30, Rows: 2})
		s.send(&wire.Attached{Session: 1, Cols: 30, Rows: 2}, marked(1, 1))
		answer(1, "e\u0301", "http://one")
		has("e\u0301", "http://one")
	})
	running(t, term, played)
}

// A tab shows its title's marked letter and joined emoji, and the list those of the titles
// in it, by numbers that are none of its session's. The terminal is told their runes as long
// as a title shown holds them, and that they are nothing after.
func TestATitlesClustersAreNamedWhileTheyAreShown(t *testing.T) {
	const astronaut, own = "\U0001f469\u200d\U0001f680", core.ClusterFirst + core.ClusterMost
	term := newFake(40, 4)
	c := newClient(term, io.Discard, unthemed())
	cells := make([]core.Cell, 40*3)
	cells[0].Rune = core.ClusterFirst
	u := update(1, 0, 40, 3, cells, 0)
	u.State.Clusters = 1
	joins(c, 1)
	c.handle(arrives(u))
	c.draw()
	c.handle(&wire.Fetched{Session: 1, Kind: wire.FetchClusters, Set: 1, Data: "\x03o\u0308"})
	shows := func(what string, y int, want string, named ...string) {
		t.Helper()
		c.draw()
		frame, _ := term.last()
		got, numbers := "", []string{term.named[core.ClusterFirst]}
		for x, cell := range frame[y*40 : (y+1)*40] {
			switch wide := cell.Attrs&terminal.AttrWide != 0; {
			case cell.Rune < core.ClusterFirst:
				got += string(cell.Rune)
			case cell.Rune < own || wide != (frame[y*40+x+1].Attrs&terminal.AttrSpacer != 0):
				t.Errorf("%s: cell %d holds the number %#x, wide %v", what, x, cell.Rune, wide)
			default:
				got += term.named[cell.Rune]
			}
		}
		for n, runes := range term.named {
			if n >= own {
				numbers = append(numbers, runes)
			}
		}
		slices.Sort(numbers[1:])
		if named = append([]string{"o\u0308"}, named...); strings.TrimRight(got, " ") != want || !slices.Equal(numbers, named) {
			t.Errorf("%s: row %d shows %+q, and the terminal has %+q named; want %+q and %+q", what, y, got, numbers, want, named)
		}
	}
	c.handle(&wire.Title{Session: 1, Text: "cafe\u0301 " + astronaut})
	shows("a title", 3, " 1 cafe\u0301 "+astronaut+"\x00", "e\u0301", astronaut)
	named := ofTabs(0, 0, 1)
	named.Tabs[0].Name = "a\u0301 e\u0301"
	c.handle(named)
	c.listed(c.focus)
	c.list.view.Rows = c.list.view.Rows[1:] // the frame has room for a line but its title's
	c.list.view.Selected = 0
	shows("a list", 1, "\u258c \u2514\u2500 tab 1  a\u0301 e\u0301                    shown", "a\u0301", "e\u0301", astronaut)
	c.event(keyOf(terminal.KeyEscape, 0))
	shows("the list left", 3, " 1 cafe\u0301 "+astronaut+"\x00", "e\u0301", astronaut)
	c.handle(&wire.Title{Session: 1, Text: "u\u0308 plain"})
	shows("another title", 3, " 1 u\u0308 plain", "u\u0308")
	c.handle(&wire.Title{Session: 1, Text: "plain"})
	shows("a title of none", 3, " 1 plain")
}

// A window is handed a link's cells and asked to name no link: its links are
// alterm's to show, and a URI is asked for as the pointer comes over one
func TestAWindowNamesNoLink(t *testing.T) {
	d := newDesk(30, 3)
	cells := make([]core.Cell, 60)
	u := update(1, 1, 30, 2, cells, 0)
	u.Planes = u.Dirty
	u.Extra = func(y int) []core.Extra { return append([]core.Extra{{Link: 1}}, make([]core.Extra, 29)...) }
	played := listen(t, func(s *script) {
		s.start(1, 30, 2, cells)
		s.send(u)
		s.expect(&wire.Ack{Session: 1, Seq: 1})
		d.mu.Lock()
		defer d.mu.Unlock()
		if plane := d.planes[len(d.planes)-1]; len(d.linked) != 0 || len(plane) != 3 || plane[0][0].Link != 1 {
			t.Errorf("the window was given the links %v beside the plane %v", d.linked, plane)
		}
	})
	runningOn(t, d.fake, d.open, unthemed(), played)
}

// A bell in the shown session rings the terminal, no sooner than bellEvery after
// its last however often its program rings; one in another marks its tab and
// rings nothing, nor does one from before a session was attached
func TestABellRingsTheTerminalNoMoreOftenThanItsBound(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		term := newFake(12, 3)
		c := newClient(term, io.Discard, unthemed())
		rings := func(id, bells uint32) {
			u := update(id, bells, 12, 2, make([]core.Cell, 24), 0)
			u.State.Bells = bells
			m, err := (&reader{src: bytes.NewReader(nil), buf: wire.Append(nil, u)}).next()
			if err != nil || c.handle(m) != nil {
				t.Fatalf("a bell of session %d was not taken: %v", id, err)
			}
			c.draw()
		}
		joins(c, 2, 1)
		rings(1, 7)
		joins(c, 1, 2)
		rings(2, 7)
		hidden := ofTabs(0, 1, 1, 2)
		hidden.Panes[0].Rang, hidden.Panes[1].Rang = true, true // the one shown to be told of no more in a moment
		c.handle(hidden)
		c.draw()
		if len(term.rung) != 0 {
			t.Errorf("rung %d times for bells of before and of another session", len(term.rung))
		}
		term.shows(t, "", "", " 1!  2")
		const bells = 1000
		for n := range uint32(bells) {
			rings(2, 8+n)
			time.Sleep(time.Millisecond)
		}
		time.Sleep(bellEvery)
		rings(2, 7+bells) // no more bells: a frame alone
		if want := int(bells * time.Millisecond / bellEvery); len(term.rung) != want {
			t.Errorf("rung %d times for a bell a millisecond over a second, want %d", len(term.rung), want)
		}
		for i := 1; i < len(term.rung); i++ {
			if gap := term.rung[i].Sub(term.rung[i-1]); gap < bellEvery {
				t.Errorf("ring %d came %v after the one before", i, gap)
			}
		}
		rung := len(term.rung)
		for _, on := range []bool{false, true} { // by the settings read again, none of before to come late
			cfg := unthemed()
			cfg.Bell = on
			c.use(cfg)
			if time.Sleep(bellEvery); len(term.rung) != rung {
				t.Errorf("bell = %v: rung %d times with no bell since", on, len(term.rung)-rung)
			}
			if rings(2, 9+bells); (len(term.rung) != rung) != on {
				t.Errorf("bell = %v: rung %d times for one", on, len(term.rung)-rung)
			}
			rings(2, 7+bells)
		}
		if len(term.wrong) > 0 {
			t.Errorf("the terminal was given %q", term.wrong)
		}
	})
}

// sink is the backend of a terminal that keeps what it is written
type sink struct{ out bytes.Buffer }

func (s *sink) Init() error                        { return nil }
func (s *sink) Fini()                              {}
func (s *sink) Size() (int, int)                   { return 40, 3 }
func (s *sink) SetResizeHandler(func(int, int))    {}
func (s *sink) Read(time.Duration) ([]byte, error) { return nil, io.EOF }
func (s *sink) Wake()                              {}
func (s *sink) Write(p []byte) error               { s.out.Write(p); return nil }

// A terminal is sent a copy of 512 KiB whole, and nothing of a longer one, which the
// strip says
func TestACopyNoTerminalIsSentSaysSo(t *testing.T) {
	out := &sink{}
	term := terminal.NewWithBackend(out, terminal.ColorModeTrueColor)
	if err := term.Init(); err != nil {
		t.Fatal(err)
	}
	c := newClient(term, io.Discard, unthemed())
	most := strings.Repeat("a", 512<<10)
	if c.clip(&selection{text: most}); c.message != "" {
		t.Errorf("a copy of %d bytes: the strip says %q", len(most), c.message)
	}
	if c.clip(&selection{text: most + "b"}); c.message != notCopied || !c.owed {
		t.Errorf("a copy of %d bytes: the strip says %q", len(most)+1, c.message)
	}
	term.Fini()
	if sent := out.out.String(); strings.Count(sent, "]52;") != 1 || !strings.Contains(sent, "]52;c;"+base64.StdEncoding.EncodeToString([]byte(most))) {
		t.Errorf("the terminal was sent %d copies, not the one of %d bytes alone", strings.Count(sent, "]52;"), len(most))
	}
}

// A session is told the size that the screen came to have while the server was asked for it, as
// a window has whose manager is slow to maximize it, and none that it has been told
func TestASizeThatComesAheadOfItsSessionIsToldIt(t *testing.T) {
	c := newClient(newFake(4, 3), io.Discard, unthemed())
	resizes := func(what string, want ...wire.Message) {
		t.Helper()
		ms := slices.DeleteFunc(said(c), func(m wire.Message) bool { return m.Type() != wire.TypeResize })
		if !reflect.DeepEqual(ms, want) && len(ms)+len(want) > 0 {
			t.Errorf("%s: the server is told %+v, want %+v", what, ms, want)
		}
	}
	sized := func(w, h int) { c.event(terminal.Event{Type: terminal.EventResize, Width: w, Height: h}) }
	first := func(n uint32, ids ...uint32) { // of a session started, by its number the client's
		c.handle(&wire.Attached{Session: ids[len(ids)-1]})
		shows(c, ofTabs(n, len(ids)-1, ids...))
	}
	c.keep(&wire.Tree{})
	c.start(nil, wire.Place{}, "", nil)
	sized(6, 5)
	resizes("no session yet")
	first(1, 1)
	resizes("the first joined", &wire.Resize{Session: 1, Cols: 6, Rows: 4})
	c.start(nil, wire.Place{To: 1}, "", nil)
	first(2, 1, 2)
	resizes("one joined at the size there is")
	c.change(&wire.Change{Do: wire.TabShow, ID: 9})
	c.start(nil, wire.Place{To: 1}, "", nil)
	c.handle(&wire.Error{Text: "no tab 9", N: 3})
	sized(8, 3)
	resizes("the one shown", &wire.Resize{Session: 2, Cols: 8, Rows: 2})
	first(4, 1, 2, 3)
	resizes("one joined behind one refused", &wire.Resize{Session: 3, Cols: 8, Rows: 2})
}
