package client

import (
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// The keys a test's settings bind, and those pressed at a client of them: what a key is bound to
// in one table may be pressed for another
var chordsBound = strings.Fields("alt_a alt_b alt_c alt_left alt_right alt_1 alt_! alt_shift_1 alt_shift_n alt_x alt_y f3 f4 ctrl_alt_x ctrl_shift_t ctrl_tab ctrl_t f1 f2 shift_page_up shift_up ctrl_= super_a ctrl_ctrl alt_alt")

// anySettings is a settings file of r's own, which may be refused: each key left out or any of its
// values, a few commands bound anew in each table, and reload by f12 behind the prefix
func anySettings(r *rand.Rand) string {
	var b strings.Builder
	one := func(of ...string) string { return of[r.IntN(len(of))] }
	set := func(key string, of ...string) {
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "%s = %s\n", key, one(of...))
		}
	}
	keys := func(of ...string) string {
		var list []string
		for range r.IntN(3) {
			list = append(list, fmt.Sprintf("%q", one(of...)))
		}
		return "[" + strings.Join(list, ", ") + "]"
	}
	color := func() string { return fmt.Sprintf("#%06x", r.IntN(1<<24)) }
	style := func() string { return one("", "bold", color(), "on "+color(), "bold "+color()+" on "+color()) }

	for _, of := range []string{"groups", "tabs", "panes", "strip", "sessions", "passthrough"} {
		if r.IntN(4) == 0 {
			fmt.Fprintf(&b, "features.%s = %s\n", of, one("true", "false", "false"))
		}
	}
	set("window.frontend", `"auto"`, `"nested"`)
	set("window.maximized", "true", "false")
	set("window.vsync", "true", "false")
	set("window.text_size", "12", "20", "24", "36", "48")
	set("window.zoom_modifier", `"ctrl"`, `""`, `"alt"`)
	set("fonts.fallback", `[]`, `["/a.ttf"]`, `["/a.ttf", "/b.ttc#2"]`)
	set("fonts.system", "true", "false")
	set("pointer.nested", `"terminal"`, `"alterm"`)
	set("pointer.modifier", `"shift"`, `"alt"`)
	set("session.shell", `""`, `"/bin/sh"`)
	set("session.history", "5", "10000")
	set("session.bell", "true", "false")
	set("clipboard.program_copy", "true", "false")
	set("clipboard.kept", "0", "3")
	set("clipboard.kept_bytes", "4", "1000")
	set("keys.nested_form", `"full"`, `"legacy"`)
	set("keys.nested", "true", "false")
	set("keys.tap_time", "100", "1500")
	set("keys.repeats", `["tab.next", "view.line_up", "window.zoom_in"]`, `["alterm.reload"]`)
	set("keys.repeat_time", "100", "5000")
	alone := r.IntN(4) == 0
	if alone {
		b.WriteString("keys.prefix = \"\"\n")
	} else {
		set("keys.prefix", `"ctrl_b"`, `"ctrl_a"`, `"f9"`, `"alt_z"`)
	}
	b.WriteString("[programs]\n")
	programs := []string{}
	for _, name := range []string{"lock", "a b", "shot"} {
		if r.IntN(2) == 0 {
			programs = append(programs, fmt.Sprintf("%q", name))
			fmt.Fprintf(&b, "%q = { run = [%q, \"-s\"]%s }\n", name, "/none/"+one("a", "b"), one("", ", place = \"tab\"", ", place = \"background\""))
		}
	}
	b.WriteString("[keys.program]\n")
	for _, name := range programs {
		fmt.Fprintf(&b, "%s = %s\n", name, keys("prefix alt_x", "prefix alt_y", "prefix f3", "alt_x", "alt_y", "f4"))
	}
	behind := []string{"prefix c", "prefix n", "prefix x", "prefix j", "prefix &"}
	if alone {
		behind = nil // each would type
	}
	for _, k := range chordsBound {
		behind = append(behind, "prefix "+k)
	}
	for _, table := range []string{"tab: new next prev", "show: tab_1 tab_3", "pane: close", "view: page_up page_down line_up line_down top live select search_back search_forth",
		"clipboard: copy list paste paste_primary", "window: zoom_in zoom_out zoom_reset fullscreen", "alterm: list detach reload"} {
		in, names, _ := strings.Cut(table, ": ")
		fmt.Fprintf(&b, "[keys.%s]\n", in)
		for _, name := range strings.Fields(names) {
			switch {
			case name == "reload":
				b.WriteString("reload = \"prefix f12\"\n")
			case alone || r.IntN(4) == 0: // whose default ones would type
				fmt.Fprintf(&b, "%s = %s\n", name, keys(slices.Concat(behind, chordsBound)...))
			}
		}
	}
	b.WriteString("[keys.list]\n")
	set("up", `["up", "alt_a"]`, `"k"`)
	set("leave", `"alt_b"`, `["escape", "f2"]`)
	b.WriteString("[keys.text]\n")
	set("take", `["enter", "alt_a"]`, `"f1"`)
	b.WriteString("[keys.select]\n")
	set("left", `"h"`, `"x"`)
	set("leave", `["q", "f2"]`, `"alt_a"`)
	b.WriteString("[links]\n")
	set("modifier", `"ctrl"`, `"alt"`)
	set("schemes", `["http"]`, `[]`)
	b.WriteString("[colors]\n")
	set("foreground", fmt.Sprintf("%q", color()))
	set("background", fmt.Sprintf("%q", color()))
	b.WriteString("[panes]\n")
	set("line", fmt.Sprintf("{ style = %q }", style()), `{ kind = "heavy" }`, `{ kind = "block" }`)
	set("focused", fmt.Sprintf("{ style = %q }", style()), fmt.Sprintf(`{ kind = "double", style = %q }`, style()), `{ kind = "half", nested = "double" }`)
	set("mark", `"tee"`, `"arrow"`, `"wedge"`)
	set("arrows", `{ up = "^", left = "<-" }`, `{ up = "^", down = "v", left = "<", right = ">" }`)
	set("step", "1", "9")
	set("dim", "true", "false")
	set("ground", fmt.Sprintf("%q", color()), `""`)
	set("label", `["program"]`, `["dir", "program"]`)
	set("prompt_failed", fmt.Sprintf("{ ground = %q }", color()), `{}`)
	b.WriteString("[cursor]\n")
	set("color", fmt.Sprintf("%q", color()))
	set("bar", fmt.Sprintf(`{ color = %q, as = "block" }`, color()), `{ as = "underline" }`)
	set("shape", `"bar"`, `"underline"`)
	set("blink", `"always"`, `"never"`)
	set("blink_time", "100", "2000")
	set("pane_unfocused", `{ shape = "block" }`, fmt.Sprintf(`{ shape = "underline", color = %q }`, color()))
	set("window_unfocused", `{ shape = "none" }`, `{ shape = "hollow", color = "#555555" }`)
	b.WriteString("[strip]\n")
	set("row", `"always"`, `"tabs"`)
	set("at", `"foot"`, `"top"`)
	set("align", `"left"`, `"center"`)
	set("style", fmt.Sprintf("%q", style()))
	for _, side := range []string{"left", "right"} {
		var pieces []string
		for range r.IntN(3) {
			pieces = append(pieces, fmt.Sprintf(one(`{ text = "%s", style = %q }`, `{ text = " {prefix}%s", style = %q, when = "prefix" }`,
				`{ run = ["says", "%s"], every = 1, style = %q }`, `{ time = "%%Y%s", utc = true, style = %q }`,
				`{ text = "{status}%s", style = %q, when = "passed" }`, `{ began = "%%Y%s", utc = true, style = %q }`), one("a", "bc"), style()))
		}
		set(side, "["+strings.Join(pieces, ", ")+"]")
	}
	set("tab", `{ text = "{number}{marks} " }`, fmt.Sprintf("{ style = %q }", style()))
	set("shown", `{ text = "[{number}{ title}]" }`, fmt.Sprintf("{ style = %q }", style()))
	set("bell", fmt.Sprintf("{ style = %q }", style()))
	set("failed", fmt.Sprintf("{ mark = \"x\", style = %q }", style()))
	set("synced", fmt.Sprintf("{ mark = \"S\", style = %q }", style()), `{ mark = "" }`)
	return b.String()
}

// played is a client, nested or in a window, over a hub whose sessions' lines are numbered
type played struct {
	*client
	hub  *hub
	term *fake
	desk *desk // nil nested
	seqs map[uint32]uint32
	told []string // what the client asked and what its programs were sent, in order
}

// play is one with cfg and a tab, whose window has the pixels of 80 by 25 cells of 24
func play(cfg config.Config, window bool) *played {
	p := &played{hub: newHub(), seqs: map[uint32]uint32{}}
	var on terminal.Terminal
	if window {
		p.desk = newDesk(80, 25)
		p.term, p.desk.boards = p.desk.fake, [2]string{"the clipboard", "the primary"}
		p.desk.SetCell(float64(cfg.TextSize)) // it opens at that
		<-p.term.events
		p.desk.sizes = nil
		on = p.desk
	} else {
		p.term = newFake(80, 25)
		on = p.term
	}
	p.client = newClient(on, io.Discard, cfg)
	p.strip.execute = func(argv []string, _ *run, tell func([]byte, error)) { tell([]byte(argv[1]), nil) }
	p.hub.first = p.shows
	p.hub.serves(p.client, Ask{})
	return p
}

// opens has it show n tabs more, the last of them
func (p *played) opens(n int) {
	for range n {
		p.start(nil, wire.Place{To: p.group}, "", nil)
		p.serve()
	}
}

// hands has it take what the hub says
func (p *played) hands(ms []wire.Message) {
	for _, m := range ms {
		p.handle(arrives(m))
	}
}

// shows is the session's program's screen at a size
func (p *played) shows(id uint32, at size) *wire.Update {
	n := numbered{cols: at[0], rows: at[1], lines: 100 * int(id), held: 100}
	u := n.update(p.seqs[id], 0)
	u.Session, u.State.Modes, u.State.CursorX = id, core.ModeCursorVisible, 3
	if id == 4 { // the second tab's
		u.State.Modes |= core.ModeMouseClick
	}
	p.seqs[id]++
	return u
}

// serve answers all the client asks, and has it take what its terminal and its strip's commands
// tell, until there is nothing more
func (p *played) serve() {
	p.caret.at.Visible = false // a blink begins, as two clients compared are served one behind the other
	select {
	case <-p.tires.C:
		p.tired()
	default:
	}
	for more := true; more && !p.done; {
		synctest.Wait() // what was run has printed
		more = false
		for len(p.term.events)+len(p.strip.prints)+len(p.failed) > 0 {
			select {
			case ev := <-p.term.events:
				p.event(ev)
			case m := <-p.strip.prints:
				p.takes(m)
			case err := <-p.failed:
				p.message, p.owed = err.Error(), true
			}
			more = true
		}
		if p.done {
			return
		}
		p.tend()
		p.draw()
		for _, m := range said(p.client) {
			more = more || m.Type() != wire.TypeAck
			switch m := m.(type) {
			case *wire.Attach:
				p.told = append(p.told, fmt.Sprintf("session %d, %q", m.Session, m.Argv))
			case *wire.History:
				s := p.find(m.Session).screen.State
				n := numbered{cols: int(s.Cols), rows: int(s.Rows), lines: int(s.Lines), held: int(s.History)}
				p.handle(arrives(n.answer(m, n.lines)))
			case *wire.Search:
				p.told = append(p.told, fmt.Sprintf("a search for %q", m.Text))
				p.handle(&wire.Found{Session: m.Session, N: m.N, Lines: m.Lines})
			case *wire.Kill:
				p.told = append(p.told, fmt.Sprintf("session %d ended", m.Session))
			case *wire.Ack, *wire.Resize, *wire.Colors, *wire.Watch: // which one read again tells, or asks for
			default:
				p.told = append(p.told, fmt.Sprintf("%T %+v", m, m))
			}
			p.hands(p.hub.takes(m))
		}
	}
}

// like is what differs of p and q as their terminals and their servers have them, "" for nothing
func (p *played) like(q *played) string {
	f, g := p.term, q.term
	a, _ := f.last()
	b, _ := g.last()
	last := func(of []string) string { return append([]string{"nothing"}, of...)[len(of)] }
	switch {
	case !slices.Equal(p.told, q.told):
		return fmt.Sprintf("the server was asked\n%q, not\n%q", p.told, q.told)
	case !slices.Equal(p.owned, q.owned):
		return fmt.Sprintf("the server was told the colors %x, not %x", p.owned, q.owned)
	case !slices.Equal(a, b):
		return fmt.Sprintf("the frame shows\n%s\nin other cells than\n%s", strings.Join(texts(a, f.w), "\n"), strings.Join(texts(b, g.w), "\n"))
	case f.placed != g.placed || f.mouse != g.mouse:
		return fmt.Sprintf("the cursor is %+v and the pointer reported as %v, not %+v and %v", f.placed, f.mouse, g.placed, g.mouse)
	case f != nil && p.desk == nil && last(f.reports) != last(g.reports) && (len(f.reports) == 0 || len(g.reports) > 0):
		return fmt.Sprintf("the keys are asked for as %q, not %q", last(f.reports), last(g.reports))
	case p.desk != nil && p.desk.cell != q.desk.cell:
		return fmt.Sprintf("the text is %v high, not %v", p.desk.cell, q.desk.cell)
	}
	if !maps.Equal(p.hub.attached, q.hub.attached) {
		return fmt.Sprintf("the sessions were told %v last, not %v", p.hub.attached, q.hub.attached)
	}
	return ""
}

// Any two settings files, read one after the other by the command, leave a client as the second
// alone would have, nested and in a window: its frames, its terminal, the sizes its sessions are
// told and what each key and the pointer then do. What waits for a start stays as it was, and the
// strip names it; a file refused leaves all of it as it was.
func TestSettingsReadAgainAreAsTheLastFileHasThem(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "alterm.toml")
	read, refused, waited := 0, 0, 0
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 26))
			load := func(text string) (config.Config, error) {
				if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
				return config.Load(path)
			}
			one := func(refused bool) (text string, cfg config.Config, err error) {
				for ok := false; !ok; ok = (err != nil) == refused {
					text = anySettings(r)
					cfg, err = load(text)
				}
				return text, cfg, err
			}
			before, first, _ := one(false)
			after, want, err := one(r.IntN(5) == 0)
			if err != nil {
				want = first
				want.File = path
			}
			drawn, unread := want.Panes.Drawn, (want.Off^first.Off)&config.FeatureSessions
			own := want.Keep(&first)

			window := r.IntN(2) == 0
			if window && drawn && !want.Panes.Drawn {
				if want.Panes.Mark == config.MarkWedge {
					own = append(own, "panes.mark")
				}
				if want.Panes.FocusedKind == config.LineBand {
					own = append(own, "panes.focused.kind")
				}
			}
			p, q := play(first, window), play(want, window)
			q.unread = unread // which the keys window says
			tabs, shown, title, split := 1+r.IntN(3), r.IntN(3), r.IntN(2) == 0, r.IntN(2) == 0
			for _, c := range []*played{p, q} {
				c.opens(tabs - 1)
				if split {
					c.start(nil, wire.Place{Side: wire.SideRight, To: c.focus.id}, "", nil)
					c.serve()
				}
				c.hub.marks[1] = func(p *wire.Pane) {
					p.Command = wire.Command{Mark: core.MarkLine, Status: int(seed % 2), Began: int64(time.Second), Took: int64(time.Minute)}
					if p.Rang, p.Synced = true, seed%4 == 1; title {
						p.Title = "a title"
					}
				}
				c.showTab(c.tree.Groups[0].Tabs[min(shown, tabs-1)])
				c.handle(arrives(c.hub.tells(0)))
				c.serve()
				c.told = nil
			}
			fails := func(what, how string) {
				t.Fatalf("seed %d, in a window %v, with %d tabs: %s: %s\nfirst read\n%s\nand then, refused with %v,\n%s", seed, window, tabs, what, how, before, err, after)
			}
			if first.Prefix != (config.Chord{}) {
				p.event(stroke(t, first.Prefix.String()))
			}
			p.event(stroke(t, "f12"))
			says := p.message
			p.serve() // what the terminal answers, asked for its keys otherwise, comes ahead of the next key
			switch {
			case err != nil:
				refused++
				if !strings.HasPrefix(says, "settings refused, line ") || !strings.HasSuffix(says, refusedAs(err, "settings refused")) {
					fails("the strip says", says)
				}
			case !strings.HasPrefix(says, readAs(own)):
				fails("the strip says", says)
			default:
				read++
				if len(own) > 0 {
					waited++
				}
			}
			for _, c := range []*played{p, q} { // a key leaves what the strip said
				c.event(stroke(t, "x"))
				c.serve()
			}
			if how := p.like(q); how != "" {
				fails("read again", how)
			}
			if !reflect.DeepEqual(p.cfg, q.cfg) {
				fails("read again", fmt.Sprintf("the client has\n%+v, not\n%+v", p.cfg, q.cfg))
			}
			for range 25 {
				key := []string{"x", "ctrl_b", "f9", "c", "n", "p", "s", "y", "[", "q", "escape", "up", "k", "page_up", "shift_home", "ctrl_c", want.Prefix.String()}
				ev := stroke(t, append(key, chordsBound...)[r.IntN(len(key)+len(chordsBound))])
				switch r.IntN(6) {
				case 0:
					ev = pointer(r.IntN(30), r.IntN(20), terminal.MouseBtnLeft, []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionDrag, terminal.MouseActionRelease}[r.IntN(3)], terminal.Modifier(r.IntN(8)))
				case 1:
					ev = pointer(r.IntN(30), r.IntN(20), terminal.MouseBtnWheelUp, terminal.MouseActionPress, terminal.Modifier(r.IntN(8)))
				}
				if p.done || p.tabs > 5 {
					break
				}
				for _, c := range []*played{p, q} {
					c.event(ev)
					c.serve()
					time.Sleep(time.Second) // no press is another's double, nor a frame's wait
				}
				if how := p.like(q); how != "" {
					fails(fmt.Sprintf("then %+v", ev), how)
				}
			}
			for _, c := range []*played{p, q} {
				if c.strip.rest(); len(c.term.wrong) > 0 {
					fails("the terminal was given", strings.Join(c.term.wrong, ", "))
				}
			}
		})
	}
	if read < 100 || refused < 50 || waited < 50 {
		t.Errorf("%d files were read, %d of them with settings that wait, and %d refused: too few to tell", read, waited, refused)
	}
}

// Settings read again have the strip say what of them waits for a start, for as long as the file
// has it otherwise than what runs, or why they are refused and at what line; and a zoom stays but
// where the file has the text another size. What waits for the server's start is as that tells it.
func TestTheStripSaysWhatWaitsAndWhatIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alterm.toml")
	write := func(text string) {
		if err := os.WriteFile(path, []byte(text+"[keys.alterm]\nreload = \"f12\"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("window.text_size = 20\n")
	var by started
	by.read(t, path)
	c, d := windowed(by.cfg, 0)
	reads := func(what, says string, sizes ...float64) {
		t.Helper()
		d.sizes = nil
		by.answers(c, pressed(t, c, "f12"))
		if c.message != says || !slices.Equal(d.sizes, sizes) {
			t.Errorf("%q read again: the strip says %q, and the text is given the sizes %v; want %q and %v", what, c.message, d.sizes, says, sizes)
		}
	}
	pressed(t, c, "ctrl_=")
	for _, of := range []struct{ text, says string }{
		{"window.text_size = 20\nwindow.zoom_modifier = \"\"\n", "settings read"},
		{"window.text_size = 20\nfonts.fallback = [\"/a.ttf\"]\nsession.history = 5\n", "settings read; after a restart of alterm: fonts.fallback; the server has not read these yet: session.history; it does when it restarts"},
		{"window.text_size = 20\nwindow.frontend = \"window\"\nwindow.maximized = true\nwindow.vsync = false\n", "settings read; after a restart of alterm: window.frontend, window.maximized, window.vsync"},
		{"window.text_size = 20\nsession.history = 5\nsession.shell = \"/bin/sh\"\n", "settings read; the server has not read these yet: session.shell, session.history; it does when it restarts"},
		{"window.text_size = 20\n\n[keys.tab]\nnew = \"ctrl_tab\"\nnwe = \"x\"\n", "settings refused, line 5: unknown key \"keys.tab.nwe\""},
		{"window.text_size = 20\n\n[keys.alterm]\nlist = \"ctrl_tab\"\n[keys.clipboard]\ncopy = \"prefix x\"\n[keys.tab]\nnext = \"ctrl_tab\"\n", "settings refused, line 4: keys.alterm.list: ctrl_tab is already tab.next's"},
		{"window.text_size = 20\nwindow.text_size = 20\n", "settings refused, line 2: duplicate key \"text_size\""},
	} {
		write(of.text)
		reads(of.text, of.says)
	}
	write("window.text_size = 48\n")
	reads("another size", "settings read", 48)
	reads("the same", "settings read")
	write("")
	reads("the default size", "settings read", 24)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reads("a file that is gone", "settings refused: open "+path+": no such file or directory")
}

// A file written for a newer alterm is read by a client that stayed as the server became that one as far as it knows it, and
// the strip says why not all of it; with a script, which has all of the file or none, or with nothing left it changes nothing
func TestSettingsOfANewerAltermAreReadAsFarAsTheyAreKnown(t *testing.T) {
	defer func(is string) { core.Build = is }(core.Build)
	core.Build = "v0.44.0"
	const at, newer, some, none = ", line 2: unknown key \"strip.newer\"", "the server is v0.45.0, this alterm v0.44.0: `alterm update client`; ", "window.text_size = 30\nstrip.newer = 1\n", "window.text_size = 30\nstrip.newer = \n"
	for _, of := range []struct {
		server, text, script string
		want                 string
		size                 int
	}{
		{"v0.45.0", some, "", newer + "settings" + at + "; the rest is used", 30}, {"v0.44.0", some, "", "settings refused" + at, 20},
		{"v0.45.0", some, "alterm.window.zoom_modifier = ''", newer + "settings refused" + at, 20}, {"v0.45.0", none, "", newer + "settings refused, line 2: unexpected value token Newline", 20},
	} {
		path := filepath.Join(t.TempDir(), "alterm.toml")
		write := func(path, text string) {
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write(path, "window.text_size = 20\n[keys.alterm]\nreload = \"f12\"\n")
		cfg, err := config.Load(path)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := windowed(cfg, 0)
		c.serves(of.server)
		write(path, of.text)
		if of.script != "" {
			write(strings.TrimSuffix(path, "toml")+"lua", of.script)
		}
		if pressed(t, c, "f12"); c.message != of.want || c.cfg.TextSize != of.size {
			t.Errorf("of %q, with the script %q and %s serving, the strip says %q and the text's size is %d; want %q and %d", of.text, of.script, of.server, c.message, c.cfg.TextSize, of.want, of.size)
		}
	}
}

// Nested with nested_chords, each chord does what it does in a window, wherever that is: over a
// session, live and scrolled back, in the mode, over a search's text and over the list
func TestChordsNestedDoAsInAWindow(t *testing.T) {
	const text = "[keys.alterm]\nlist = \"alt_s\"\n[keys.view]\nline_down = \"alt_down\"\n[keys.list]\nchoose = \"alt_c\"\nleave = \"alt_q\"\n[keys.text]\ntake = \"alt_c\"\nleave = \"alt_q\"\nerase = \"alt_h\"\n"
	cfg, nested := set(t, text), set(t, "keys.nested = true\n"+text)
	over := map[string]int{}
	for seed := range uint64(60) {
		synctest.Test(t, func(t *testing.T) {
			r, p, q := rand.New(rand.NewPCG(seed, 27)), play(cfg, true), play(nested, false)
			for _, c := range []*played{p, q} {
				c.opens(1)
				c.told = nil
			}
			keys := strings.Fields("alt_s alt_down alt_c alt_q alt_h a b x shift_page_up shift_page_down shift_home shift_end ctrl_shift_up ctrl_tab ctrl_shift_tab ctrl_shift_space ctrl_shift_f k y ctrl_shift_c escape")
			for range 60 {
				key := keys[r.IntN(len(keys))]
				switch {
				case p.list != nil:
					over["the list"]++
				case p.typing != nil:
					over["a text"]++
				case p.focus.mode != nil:
					over["the mode"]++
				case p.scrolled():
					over["history"]++
				default:
					over["a live screen"]++
				}
				for _, c := range []*played{p, q} {
					c.event(stroke(t, key))
					c.serve()
				}
				a, _ := p.term.last()
				b, _ := q.term.last()
				if !slices.Equal(a, b) || !slices.Equal(p.told, q.told) {
					t.Fatalf("seed %d: %s pressed, the window shows\n%s\nits server asked %q; nested it is\n%s\nand %q", seed, key, strings.Join(texts(a, 80), "\n"), p.told, strings.Join(texts(b, 80), "\n"), q.told)
				}
			}
		})
	}
	for _, what := range []string{"the list", "a text", "the mode", "history", "a live screen"} {
		if over[what] < 100 {
			t.Errorf("%d keys were pressed over %s, too few to tell", over[what], what)
		}
	}
}

// Where no key opens the keys window the strip says so as alterm starts, and each time that the settings are read: with
// none set, with one alone where such do not count, and behind a prefix that a terminal of bytes sends as another key
func TestTheStripSaysThatNoKeyOpensTheKeys(t *testing.T) {
	const reload = "reload = \"f12\"\n"
	for _, of := range []struct {
		text string
		from terminal.KeySource // the terminal's keys, 0 where it sends bytes, and a window's
		says bool
	}{
		{"[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n", 0, false},
		{"[keys.alterm]\nkeys = \"\"\n", terminal.KeySourceHost, true},
		{"[keys.alterm]\nkeys = \"\"\n", terminal.KeySourceProtocol, true},
		{"keys.nested = false\n[keys.alterm]\nkeys = \"f1\"\n", 0, true},
		{"keys.nested = false\n[keys.alterm]\nkeys = \"f1\"\n", terminal.KeySourceHost, false},
		{"keys.nested = true\n[keys.alterm]\nkeys = \"f1\"\n", 0, false},
		{"keys.nested = false\nkeys.prefix = \"ctrl_enter\"\n[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n", 0, true},
		{"keys.nested = false\nkeys.prefix = \"ctrl_enter\"\n[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n", terminal.KeySourceProtocol, false},
		{"keys.nested = true\nkeys.prefix = \"ctrl_enter\"\n[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n", 0, false},
		{"features.passthrough = true\nkeys.nested = true\n[keys.alterm]\nkeys = \"f1\"\n", 0, false}, // which counts there, as none is behind the prefix
	} {
		cfg := set(t, of.text+reload)
		c := newClient(newFake(80, 4), io.Discard, cfg)
		if of.from == terminal.KeySourceHost {
			c = newClient(newDesk(80, 4), io.Discard, cfg)
		}
		c.warn()
		c.event(terminal.Event{Type: terminal.EventKeyReport, Report: terminal.KeyReportFull, Source: of.from})
		if strings.Contains(c.message, noKeyOpens) != of.says {
			t.Errorf("%q, its keys from %v: as it starts it says %q", of.text, of.from, c.message)
		}
		joins(c, 1)
		if c.reload(); strings.HasPrefix(c.message, "settings read; "+noKeyOpens) != of.says {
			t.Errorf("%q, its keys from %v: read again it says %q", of.text, of.from, c.message)
		}
	}
}

// Nested with the settings' chords, the strip says once of a command none of whose chords arrives,
// where the terminal is asked for bytes as alterm starts, where it answers an ask for its keys in
// full by them as it does, and as the settings are read again beside what is said of those; and
// nothing in a terminal with the key protocol, nor in a window
func TestAChordThatDoesNotArriveIsSaidOnce(t *testing.T) {
	const why, bound = "keys.tab.next: ctrl_shift_n comes as ctrl_n in this terminal", "keys.nested = true\n[keys.alterm]\nreload = \"prefix r\"\n[keys.tab]\nnext = \"ctrl_shift_n\"\n"
	answer := func(from terminal.KeySource) terminal.Event {
		return terminal.Event{Type: terminal.EventKeyReport, Report: terminal.KeyReportFull, Source: from}
	}
	for _, of := range []struct {
		what, text string
		window     bool
		from       terminal.KeySource // that its keys come from, asked in full
		says       string
	}{
		{"asked for bytes", "keys.nested_form = \"legacy\"\n" + bound, false, 0, why},
		{"without the protocol", bound, false, 0, why},
		{"with it", bound, false, terminal.KeySourceProtocol, ""},
		{"in a window", bound, true, terminal.KeySourceHost, ""},
		{"in a window, with the form of a terminal", "keys.nested_form = \"legacy\"\n" + bound, true, terminal.KeySourceHost, ""},
		{"with its chords the window's alone", strings.Replace(bound, "true", "false", 1), false, 0, ""},
	} {
		cfg := set(t, of.text)
		c := newClient(newFake(80, 4), io.Discard, cfg)
		if of.window {
			c = newClient(newDesk(80, 4), io.Discard, cfg)
		}
		c.warn() // as it starts
		starts := c.message
		says := func(when, want string) {
			t.Helper()
			if c.message != want {
				t.Errorf("%s, %s: the strip says %q, want %q", of.what, when, c.message, want)
			}
		}
		if cfg.KeyForm == config.KeysFull {
			if says("before the terminal answered", ""); of.says != "" {
				starts = of.says
			}
			c.event(answer(of.from))
		}
		says("as it starts", of.says)
		if starts != of.says {
			t.Errorf("%s, it says %q first", of.what, starts)
		}
		joins(c, 1)
		c.handle(arrives(update(1, 0, 80, 3, make([]core.Cell, 240), 0)))
		c.event(keyOf(terminal.KeyRune, 'x'))
		if cfg.KeyForm == config.KeysFull {
			c.event(answer(of.from)) // as a program asks for releases
		}
		says("a key later", "")
		c.event(prefix)
		c.event(keyOf(terminal.KeyRune, 'r'))
		want := "settings read"
		if of.says != "" {
			want += "; " + of.says
		}
		says("read again", want)
	}

	// The form asked for changes, in a terminal with the protocol: of its bytes it is said, and in
	// full nothing, though it answered of bytes before
	path := filepath.Join(t.TempDir(), "alterm.toml")
	write := func(form string) {
		if err := os.WriteFile(path, []byte("keys.nested_form = \""+form+"\"\n"+bound), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("full")
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	c := newClient(newFake(80, 4), io.Discard, cfg)
	c.event(answer(terminal.KeySourceProtocol))
	for _, form := range []string{"legacy", "full", "legacy"} {
		write(form)
		c.reload()
		from, want := terminal.KeySourceProtocol, "settings read"
		if form == "legacy" {
			c.event(terminal.Event{Type: terminal.EventKeyReport})
			want += "; " + why
		} else {
			c.event(answer(from))
		}
		if c.message != want {
			t.Errorf("asked for its keys in the %s form, the strip says %q, want %q", form, c.message, want)
		}
	}
}

// A drag held as the settings give the pointer back to the terminal, which tells of no more of
// it, ends there with what it selected, and the next press is no part of it
func TestADragEndsAsThePointerIsTheTerminalsAgain(t *testing.T) {
	cfg := unthemed()
	cfg.Pointer = config.PointerAlterm
	p := play(cfg, false)
	p.event(pointer(0, 1, terminal.MouseBtnLeft, terminal.MouseActionPress, 0))
	p.event(pointer(6, 1, terminal.MouseBtnLeft, terminal.MouseActionDrag, 0))
	p.use(unthemed())
	p.term.awaitCopy(t, terminal.SelectionPrimary, "line 10")
	if p.focus.sel.drag || p.grab != grabNone || p.term.mouse != terminal.MouseModeNone {
		t.Errorf("the drag goes on %v, the pointer is held by %d and reported as %v", p.focus.sel.drag, p.grab, p.term.mouse)
	}
}
