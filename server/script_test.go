//go:build linux || freebsd

package server

import (
	"bytes"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// script is a connection that shows nothing, as a command's
func script(t testing.TB, path string) *client {
	t.Helper()
	c := dial(t, path, true)
	c.send(&wire.Watch{Script: true})
	c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	return c
}

// asks sends ms and returns why the server refused one, "" where it did all
func (c *client) asks(ms ...wire.Message) string {
	c.t.Helper()
	for _, m := range ms {
		c.send(m)
	}
	c.send(&wire.List{})
	why := ""
	c.until("an answer", func(m wire.Message) bool {
		if e, ok := m.(*wire.Error); ok {
			why = e.Text
		}
		_, ok := m.(*wire.Sessions)
		return ok
	})
	return why
}

// starts starts a session by a script, and returns its number
func (c *client) starts(m *wire.Start) uint32 {
	c.t.Helper()
	c.send(m)
	return c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
}

// sized waits until the program was told a size last
func (f *fake) sized(t *testing.T, cols, rows int) {
	t.Helper()
	var last [2]int
	for range 200 {
		f.mu.Lock()
		if n := len(f.sizes); n > 0 {
			last = f.sizes[n-1]
		}
		f.mu.Unlock()
		if last == [2]int{cols, rows} {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Errorf("the program is told %v last, want %d by %d", last, cols, rows)
}

// What a script starts and changes makes it no client that typed: the one that did keeps giving a
// tab its sizes, a new pane there takes them, and a tab that none typed in yet takes those of the
// first that shows it, and of no other. With Stay what is shown, and the focus, stays.
func TestAScriptGivesNoTabItsSizes(t *testing.T) {
	start, programs := fakes(9)
	path := serve(t, config.Default(), start)
	a, b, s := dial(t, path, true), dial(t, path, true), script(t, path)
	a.send(&wire.Watch{})
	one := a.attach(0, 30, 10)
	first := <-programs
	two := s.starts(&wire.Start{Attach: wire.Attach{Cols: 9, Rows: 4, Place: wire.Place{Side: wire.SideRight, To: one}}, Stay: true})
	beside := <-programs
	three := s.starts(&wire.Start{Attach: wire.Attach{Cols: 9, Rows: 4}, Stay: true})
	tab := <-programs
	a.until("both", func(wire.Message) bool { return len(a.tree.Panes) == 3 })
	if g := a.tree.Groups[0]; g.Shown != 1 || a.tree.Tabs[0].Focus != one || len(g.Tabs) != 2 {
		t.Errorf("behind two sessions no one asked to see the tree is %+v", a.tree)
	}
	s.asks(&wire.Resize{Session: one, Cols: 50, Rows: 50}, &wire.Resize{Session: two, Cols: 50, Rows: 50}, &wire.Resize{Session: three, Cols: 50, Rows: 9})
	tab.sized(t, 50, 9) // which no client typed in
	a.attach(two, 14, 10)
	beside.sized(t, 14, 10)
	a.send(&wire.Resize{Session: one, Cols: 15, Rows: 10})
	first.sized(t, 15, 10)
	if why := s.asks(&wire.Change{Do: wire.PaneFocus, ID: two}, &wire.Change{Do: wire.TabLay, ID: 1, Place: wire.Place{At: wire.LayBelow}}); why != "" {
		t.Fatal(why)
	}
	a.send(&wire.Resize{Session: one, Cols: 30, Rows: 5}) // which is who typed last there still
	first.sized(t, 30, 5)
	s.asks(&wire.Change{Do: wire.TabShow, ID: 2})
	a.attach(three, 31, 11)
	tab.sized(t, 31, 11)
	b.attach(three, 40, 12)
	b.list()
	tab.sized(t, 31, 11)
	four := s.starts(&wire.Start{Attach: wire.Attach{Cols: 9, Rows: 4, Place: wire.Place{Side: wire.SideBelow, To: three}}})
	last := <-programs
	b.attach(four, 40, 6)
	b.list()
	a.attach(four, 31, 5)
	last.sized(t, 31, 5)
	for _, f := range []*fake{first, beside, tab, last} {
		if f.mu.Lock(); f != tab && slices.Contains(f.sizes, [2]int{50, 50}) {
			t.Error("a script sizes a session of a tab that a client typed in")
		}
		f.mu.Unlock()
	}
	a.until("its focus", func(wire.Message) bool { return a.tree.Tabs[1].Focus == four })
	a.nc.Close() // with whom the one that typed last there is gone, and the next to show a new pane is it
	for end := time.Now().Add(10 * time.Second); s.list()[2].Clients > 1 && time.Now().Before(end); {
	}
	five := s.starts(&wire.Start{Attach: wire.Attach{Cols: 9, Rows: 4, Place: wire.Place{Side: wire.SideRight, To: four}}})
	b.attach(five, 19, 6)
	(<-programs).sized(t, 19, 6)
	last.sized(t, 40, 6)
	tab.sized(t, 40, 12)
	if s.send(&wire.Start{Attach: wire.Attach{N: 7, Place: wire.Place{Side: wire.SideLeft, To: 99}}}); s.until("a refusal", func(m wire.Message) bool { e, ok := m.(*wire.Error); return ok && e.N == 7 }).(*wire.Error).Text != "no pane 99" || len(programs) > 0 {
		t.Error("a session with no place is started")
	}
}

// A pane's facts say that a shell reads a line there while one does, at its prompt, and behind a line
// that a script typed only once the shell wrote: till then it has not seen that
func TestFactsTellOfAShellThatReadsALine(t *testing.T) {
	start, programs := fakes(1)
	s := script(t, serve(t, config.Default(), start))
	id := s.starts(&wire.Start{Attach: wire.Attach{Cols: 20, Rows: 5}})
	f := <-programs
	reads := func() bool {
		s.send(&wire.Look{Session: id})
		return s.until("its facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts).Reads
	}
	is := func(what string, want bool) {
		t.Helper()
		if reads() != want {
			t.Errorf("%s it is told that a shell reads a line: %v", what, !want)
		}
	}
	f.mu.Lock()
	f.job = func() (string, string, time.Duration) { return "bash", "/", 0 }
	f.mu.Unlock()
	is("with keys taken by the line", false)
	f.edits.Store(true)
	is("at a shell's prompt", true)
	s.asks(&wire.Typed{Session: id, Text: "mak"}, &wire.Typed{Session: id, Text: "e"})
	is("behind a part of a line", true)
	s.asks(&wire.Typed{Session: id, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEnter}})
	is("behind a line not seen yet", false)
	f.write("make\r\n")
	is("at the prompt again", true)
	f.mu.Lock()
	f.args = []string{"x.sh"}
	f.mu.Unlock()
	is("with a script that asks", false)
}

// stuck is a program that takes nothing it is sent until it may
type stuck struct {
	*fake
	may chan struct{}
}

func (p stuck) Write(b []byte) (int, error) {
	select {
	case <-p.may:
		return p.fake.Write(b[:min(len(b), 4095)])
	case <-p.ended:
		return 0, os.ErrClosed
	}
}

// The chords that ask a shell's editor are typed for one alone: while the terminal gives whole lines none shows there, as any other
// key does, and a program that has each key as it comes has them all
func TestNoEditorIsAskedWhereTheTerminalGivesWholeLines(t *testing.T) {
	t.Parallel()
	c, turned := dial(t, serve(t, config.Default(), nil), true), filepath.Join(t.TempDir(), "turned")
	id := c.attach(0, 40, 6, "sh", "-c", `stty raw -echo; printf 'on\r\n'; dd bs=1 count=1 2>/dev/null; stty -raw echo; : >"$0"; read x; stty raw -echo; printf raw; exec cat -v`, turned)
	c.shows(id, "on")
	c.send(&wire.Typed{Session: id, Text: "\r"})
	within(t, "the program does not go on", func() bool { _, err := os.Stat(turned); return err == nil }) // which nothing on the screen tells of
	asks := func(also ...terminal.Key) {
		for _, k := range append([]terminal.Key{terminal.KeyF9, terminal.KeyF10, terminal.KeyF11, terminal.KeyF12}, also...) {
			c.send(&wire.Typed{Session: id, Event: terminal.Event{Type: terminal.EventKey, Key: k, Modifiers: terminal.ModCtrl | terminal.ModAlt | terminal.ModShift}})
		}
	}
	asks(terminal.KeyF8)
	c.shows(id, "19;8~")
	if got := c.text(id); got != "on\n^[[19;8~" {
		t.Errorf("where the terminal gives whole lines they show as %q", got)
	}
	c.send(&wire.Typed{Session: id, Text: "\n"})
	c.shows(id, "raw")
	asks()
	c.shows(id, "raw^[[20;8~^[[21;8~^[[23;8~^[[24;8~")
}

// Text a script types is its program's byte for byte, whatever it holds and modes that has, and a key
// behind it is as those have it; its size stays, and no client is attached. What a program that takes
// nothing has no room for is refused whole, and what was taken ahead of it is there once it does.
func TestWhatAScriptTypesIsWhatItsProgramReads(t *testing.T) {
	t.Parallel()
	start, programs := fakes(2)
	may := make(chan struct{})
	path := serve(t, config.Default(), func(id, over uint32, argv []string, dir string, cols, rows int) (program, error) {
		p, err := start(id, over, argv, dir, cols, rows)
		if argv[0] == "stuck" {
			p = stuck{p.(*fake), may}
		}
		return p, err
	})
	s, rng := script(t, path), rand.New(rand.NewPCG(1, 45))
	id := s.starts(&wire.Start{Attach: wire.Attach{Cols: 20, Rows: 5}})
	f := <-programs
	f.write("\x1b[?1h\x1b[?2004h")
	var want []byte
	for range 60 {
		text := make([]byte, rng.IntN(1+1<<rng.IntN(17)))
		for i := range text {
			text[i] = byte(rng.Uint32())
		}
		m := &wire.Typed{Session: id, Text: string(text)}
		switch want = append(want, text...); rng.IntN(3) {
		case 0:
			m.Event, want = terminal.Event{Type: terminal.EventKey, Key: terminal.KeyUp}, append(want, "\x1bOA"...)
		case 1:
			m.Event, want = terminal.Event{Type: terminal.EventPaste, Text: "a\nb"}, append(want, "\x1b[200~a\nb\x1b[201~"...)
		}
		if why := s.asks(m); why != "" {
			t.Fatal(why)
		}
	}
	if got := f.sent(t, len(want)); got != string(want) || len(f.sizes) > 0 {
		t.Errorf("of %d bytes typed the program is sent %d, and sizes %v", len(want), len(got), f.sizes)
	}
	if why := s.asks(&wire.Typed{Session: 9, Text: "x"}); why != "no session 9" {
		t.Errorf("typing in a session there is not is refused by %q", why)
	}
	id = s.starts(&wire.Start{Attach: wire.Attach{Cols: 20, Rows: 5, Argv: []string{"stuck"}}})
	f, want = <-programs, nil
	why := ""
	for n := byte(0); why == ""; n++ {
		if len(want) > 2*inputMax {
			t.Fatal("a program that takes nothing is typed without end")
		}
		text := bytes.Repeat([]byte{n}, 64<<10)
		if why = s.asks(&wire.Typed{Session: id, Text: string(text)}); why == "" {
			want = append(want, text...)
		}
	}
	if why != "the program in session 2 takes no input" || len(want) != inputMax {
		t.Errorf("behind %d bytes it is refused by %q", len(want), why)
	}
	close(may)
	if s.asks(&wire.Typed{Session: id, Text: "end"}); f.sent(t, len(want)+3) != string(want)+"end" {
		t.Error("the program is sent something else than was taken")
	}
}

// With a tab synced a key and a paste typed in one pane are typed in each, as the modes of each
// program ask, by whichever client, and a pointer's event is the one's alone, as what a script types
// is; every client is told by the panes. A pane that leaves is out of it, one that comes is in, and
// the last one ends it.
func TestWhatIsTypedInASyncedTabIsTypedInEachPane(t *testing.T) {
	start, programs := fakes(5)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, true), dial(t, path, true)
	a.send(&wire.Watch{})
	b.send(&wire.Watch{})
	var all []*fake
	var had [5]int
	opens := func(p wire.Place) uint32 {
		a.send(&wire.Attach{Cols: 20, Rows: 5, Place: p})
		id := a.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
		all = append(all, <-programs)
		return id
	}
	for id := range uint32(3) {
		opens(wire.Place{Side: []uint8{0, wire.SideRight, wire.SideBelow}[id], To: id})
	}
	opens(wire.Place{})
	all[1].write("\x1b[?1h\x1b[?1000h\x1b[?1006h")
	all[2].write("\x1b[?2004h")
	synced := func(want string) {
		t.Helper()
		for _, c := range []*client{a, b} {
			are := func(wire.Message) bool {
				got := ""
				for _, p := range c.tree.Panes {
					if p.Synced {
						got += string(rune('0' + p.ID))
					}
				}
				return got == want
			}
			if !are(nil) { // it may have heard so behind something else it asked
				c.until("the panes synced "+want, are)
			}
		}
	}
	typed := func(c *client, id uint32, ev terminal.Event, want ...string) {
		t.Helper()
		if c.asks(&wire.Input{Session: id, Event: ev}) != "" {
			t.Error("a client's key is refused")
		}
		for i, f := range all {
			text := ""
			if i < len(want) {
				text = want[i]
			}
			if got := f.sent(t, had[i]+len(text))[had[i]:]; got != text {
				t.Errorf("with %+v typed in %d pane %d is sent %q, want %q", ev, id, i+1, got, text)
			}
			had[i] += len(text)
		}
	}
	up, paste := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyUp}, terminal.Event{Type: terminal.EventPaste, Text: "a\nb"}
	typed(a, 1, up, "\x1b[A")
	s := script(t, path)
	if why := s.asks(&wire.Change{Do: wire.TabSync, ID: 1, Place: wire.Place{At: 1}}); why != "" {
		t.Fatal(why)
	}
	synced("123")
	typed(a, 1, up, "\x1b[A", "\x1bOA", "\x1b[A")
	typed(a, 3, paste, "a\rb", "a\rb", "\x1b[200~a\nb\x1b[201~")
	typed(a, 2, terminal.Event{Type: terminal.EventMouse, MouseBtn: terminal.MouseBtnLeft, MouseAction: terminal.MouseActionPress}, "", "\x1b[<0;1;1M")
	typed(a, 4, up, "", "", "", "\x1b[A")
	b.attach(2, 20, 5)
	typed(b, 2, up, "\x1b[A", "\x1bOA", "\x1b[A")
	s.asks(&wire.Typed{Session: 1, Text: "x"})
	if got := all[0].sent(t, had[0]+1)[had[0]:]; got != "x" {
		t.Errorf("a script's x is %q", got)
	}
	had[0]++
	s.asks(&wire.Change{Do: wire.PaneSend, ID: 1})
	synced("23")
	typed(a, 1, up, "\x1b[A")
	typed(a, 2, up, "", "\x1bOA", "\x1b[A")
	a.asks(&wire.Change{Do: wire.PaneSwap, ID: 3, Place: wire.Place{To: 4}})
	synced("24")
	typed(a, 4, up, "", "\x1bOA", "", "\x1b[A")
	opens(wire.Place{Side: wire.SideRight, To: 4})
	synced("245")
	s.asks(&wire.Kill{Session: 4}, &wire.Kill{Session: 5})
	synced("")
	all = all[:3]
	typed(a, 2, up, "", "\x1bOA")
	if why := s.asks(&wire.Change{Do: wire.TabSync, ID: 1, Place: wire.Place{At: 1}}); why != "tab 1 has one pane, and no other to type in" {
		t.Errorf("a tab of one pane is synced: %q", why)
	}
	s.asks(&wire.Change{Do: wire.PaneSend, ID: 3, Place: wire.Place{Side: wire.SideLeft, To: 2}}, &wire.Change{Do: wire.TabSync, ID: 1, Place: wire.Place{At: 1}})
	synced("32")
	s.asks(&wire.Change{Do: wire.TabSync, ID: 1})
	synced("")
	typed(a, 2, up, "", "\x1bOA")
}

// A server that another binary takes the place of loses nothing that a script types meanwhile, though
// it waits for a program that takes none yet, and has what is typed in a synced tab typed in one pane
// again, of which each client is told
func TestAServerReplacedKeepsWhatAScriptTypes(t *testing.T) {
	t.Parallel()
	st := onStage(t, "alterm", "")
	a, s := st.watcher(), script(t, st.socket())
	file := filepath.Join(st.dir, "typed")
	id := a.opens("/", wire.Place{}, "sh", "-c", "stty raw -echo; echo here; while [ ! -e "+st.dir+"/go ]; do sleep 0.05; done; exec cat > "+file)
	a.shows(id, "here")
	a.opens("/", wire.Place{Side: wire.SideRight, To: id})
	a.asks(&wire.Change{Do: wire.TabSync, ID: 1, Place: wire.Place{At: 1}})
	synced := func(want bool) func(wire.Message) bool {
		return func(wire.Message) bool {
			return len(a.tree.Panes) == 2 && !slices.ContainsFunc(a.tree.Panes, func(p wire.Pane) bool { return p.Synced != want })
		}
	}
	a.until("both synced", synced(true))
	var want strings.Builder
	rng := rand.New(rand.NewPCG(2, 45))
	const parts, size = 12, 300_000 // more than waits for a program, and past that by more than its terminal takes
	answered := make(chan string)
	go func() {
		why := ""
		for range parts {
			text := make([]byte, size)
			for i := range text {
				text[i] = byte(rng.Uint32())
			}
			want.Write(text)
			why += s.asks(&wire.Typed{Session: id, Text: string(text)})
		}
		answered <- why
	}()
	time.Sleep(300 * time.Millisecond) // by when it waits
	st.replaced("alterm")
	a.until("neither synced", synced(false))
	os.WriteFile(filepath.Join(st.dir, "go"), nil, 0o600)
	if why := <-answered; why != "" {
		t.Errorf("a script is refused as it types: %q", why)
	}
	var got []byte
	for end := time.Now().Add(20 * time.Second); len(got) < want.Len() && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		got, _ = os.ReadFile(file)
	}
	if string(got) != want.String() {
		t.Errorf("of %d bytes typed the program read %d", want.Len(), len(got))
	}
}
