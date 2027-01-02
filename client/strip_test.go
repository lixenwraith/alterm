package client

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/config/configtest"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// set is the settings a file of text has, over the plain ones
func set(t testing.TB, text string) config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.WriteFile(path, []byte(configtest.Over(text)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// unthemed is those alone, of no file
func unthemed() config.Config {
	path, err := os.MkdirTemp("", "alterm")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(path)
	file := filepath.Join(path, "alterm.toml")
	if err = os.WriteFile(file, []byte(configtest.Over("")), 0o600); err != nil {
		panic(err)
	}
	cfg, err := config.Load(file)
	if err != nil {
		panic(err)
	}
	cfg.File = ""
	return cfg
}

// styled is the runs of cells of one style, each its text
func styled(cells []terminal.Cell) (runs []string, styles []terminal.Cell) {
	for i, c := range cells {
		text := string(max(c.Rune, ' '))
		if c.Rune = 0; i > 0 && c == styles[len(styles)-1] {
			runs[len(runs)-1] += text
		} else {
			runs, styles = append(runs, text), append(styles, c)
		}
	}
	return runs, styles
}

// The settings' pieces stand on the strip in their styles over its own: at its left and its
// right, the tabs between them by their texts, each with its program's name or its own and its marks,
// the one shown by its own text, one whose bell rang in the bell's style and one written in in its; the piece that waits for the prefix lights while that leads, and then the
// strip's end says nothing of it. A name with nothing to show takes what its braces hold along.
func TestTheSettingsPiecesStandOnTheStrip(t *testing.T) {
	const cols = 160 // with room for the name of any machine
	cfg := set(t, `[strip]
style = "on #262626"
align = "center"
left = [{ text = " {group }{host}", style = "bold #ff87ff" }, { text = " {prefix} ", style = "#000000 on #87d787", when = "prefix" }]
tab = { text = " {number}:{name}{ marks} ", style = "#87d7d7" }
shown = { text = "[{number}{:title}{ marks}]", style = "#000000 on #87d787" }
bell = { style = "bold #ff8787" }
unseen = { style = "#0000ff" }
right = [{ text = "right" }]
`)
	term := newFake(cols, 3)
	c := newClient(term, io.Discard, cfg)
	tree := ofTabs(0, 1, 1, 2, 3)
	tree.Tabs[0].Name, tree.Panes[1].Title, tree.Panes[2].Program = strings.Repeat("long ", 6), "vim", "top"
	shows(c, tree)
	c.handle(arrives(update(2, 0, cols, 2, make([]core.Cell, 2*cols), 0)))
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	ground, green, black := color.RGB{R: 0x26, G: 0x26, B: 0x26}, color.RGB{R: 0x87, G: 0xd7, B: 0x87}, color.RGB{}
	own := terminal.Cell{Bg: ground, Attrs: terminal.AttrFgDefault}
	pink, teal := terminal.Cell{Fg: color.RGB{R: 0xff, G: 0x87, B: 0xff}, Bg: ground, Attrs: terminal.AttrBold}, terminal.Cell{Fg: color.RGB{R: 0x87, G: 0xd7, B: 0xd7}, Bg: ground}
	wrote := terminal.Cell{Fg: color.RGB{B: 0xff}, Bg: ground}
	rung, lit := terminal.Cell{Fg: color.RGB{R: 0xff, G: 0x87, B: 0x87}, Bg: ground, Attrs: terminal.AttrBold}, terminal.Cell{Fg: black, Bg: green}
	strip := func(what string, want ...any) {
		t.Helper()
		c.draw()
		frame, _ := term.last()
		runs, styles := styled(frame[2*cols:])
		var texts []string
		var of []terminal.Cell
		for i := 0; i < len(want); i += 2 {
			texts, of = append(texts, want[i].(string)), append(of, want[i+1].(terminal.Cell))
		}
		for i := range runs { // of the strip's own there are as many blanks as there is room for
			if styles[i] == own {
				runs[i] = strings.TrimSpace(runs[i])
			}
		}
		if !slices.Equal(runs, texts) || !slices.Equal(styles, of) {
			t.Errorf("%s the strip shows %q in %+v, want %q in %+v", what, runs, styles, texts, of)
		}
	}
	name := " main " + host
	first := " 1:" + strings.Repeat("long ", 6)[:24] + " "
	strip("at first", name, pink, "", own, first, teal, "[2:vim]", lit, " 3:top ", teal, "right", own)
	tree.Panes[2].Rang, tree.Panes[0].Wrote, tree.Groups[0].Before, tree.Groups[0].Name = true, true, 1, "dev"
	c.handle(tree)
	c.event(prefix)
	name = " dev " + host
	strip("a bell rung, a tab written in and the prefix pressed", name, pink, " ctrl_b ", lit, "", own, first[:len(first)-1]+" #- ", wrote, "[2:vim]", lit, " 3:top ! ", rung, "right", own)
	c.event(keyOf(terminal.KeyRune, 'z'))
	strip("the prefix dropped", name, pink, "", own, first[:len(first)-1]+" #- ", wrote, "[2:vim]", lit, " 3:top ! ", rung, "right", own)
	tree.Tabs[1] = wire.Tab{ID: 2, Focus: 4, Fill: true, Parts: []wire.Part{{ID: 1, Of: 2}, {ID: 2, Share: wire.Whole / 2}, {ID: 4, Share: wire.Whole / 2}}}
	tree.Panes = append(tree.Panes, wire.Pane{ID: 4, Rang: true, Program: "a b", Title: "of its own"})
	shows(c, tree)
	c.handle(arrives(update(4, 0, cols, 2, make([]core.Cell, 2*cols), 0)))
	strip("a pane filling the tab, its own bell seen", name, pink, "", own, first[:len(first)-1]+" #- ", wrote, "[2:of its own Z]", lit, " 3:top ! ", rung, "right", own)
}

// The strip's pieces tell of the last command of the pane with the focus as the tree has it: its status
// as the shell's number, how long it took and when it began, each piece as its when has it and in no cell
// else. One that runs is counted, a wake-up a second and then a minute, and one that ended wakes nothing.
func TestTheStripTellsOfTheLastCommand(t *testing.T) {
	const pieces = `[strip]
right = [{ text = "a" }, { text = " run {took}", when = "runs" }, { text = " FAIL {status}", when = "failed" }, { text = " ok", when = "passed" }, { text = "{ status}{ (took)}" }, { began = " %H:%M:%S", utc = true }, { text = "z" }]
`
	synctest.Test(t, func(t *testing.T) {
		r := runs(t, 80, pieces)
		now := func() int64 { return time.Now().UnixNano() }
		tells := func(of wire.Command) {
			tree := ofTabs(0, 0, 1)
			tree.Panes[0].Command = of
			r.handle(arrives(tree))
			r.passes(0)
		}
		shown := func(what, want string) {
			t.Helper()
			if got := strings.TrimSpace(strings.TrimPrefix(r.shows(), " 1")); got != want {
				t.Errorf("%s the strip shows %q, want %q", what, got, want)
			}
		}
		r.passes(0)
		shown("with no command yet", "az")
		tells(wire.Command{Mark: core.MarkLine, Status: -1})
		shown("at a first prompt", "az")
		at := time.Now().UTC().Format(" 15:04:05")
		began := now()
		for _, c := range []struct {
			took   time.Duration
			status int
			want   string
		}{
			{0, 0, " ok 0 (0ms)"}, {12345 * time.Microsecond, 0, " ok 0 (12ms)"}, {999999 * time.Microsecond, 1, " FAIL 1 1 (999ms)"}, {time.Second, 127, " FAIL 127 127 (1.0s)"},
			{3499 * time.Millisecond, 130, " FAIL 130 130 (3.4s)"}, {9999 * time.Millisecond, 0, " ok 0 (9.9s)"}, {37900 * time.Millisecond, 0, " ok 0 (37s)"}, {62 * time.Second, 0, " ok 0 (1m02s)"},
			{time.Hour - 1, 0, " ok 0 (59m59s)"}, {125 * time.Minute, 0, " ok 0 (2h05m)"}, {24*time.Hour - 1, 0, " ok 0 (23h59m)"}, {76*time.Hour + 59*time.Minute, 255, " FAIL 255 255 (3d04h)"}, {time.Second, -1, " (1.0s)"},
		} {
			tells(wire.Command{Mark: core.MarkLine, Status: c.status, Began: began, Took: int64(c.took)})
			shown(fmt.Sprintf("behind %v with status %d", c.took, c.status), "a"+c.want+at+"z")
		}
		r.woke = map[string]int{}
		if r.passes(time.Hour); len(r.woke) > 0 {
			t.Errorf("at rest behind a command the client wakes: %v", r.woke)
		}

		at, began = time.Now().UTC().Format(" 15:04:05"), now()
		time.Sleep(300 * time.Millisecond) // by when the tree tells of it
		tells(wire.Command{Mark: core.MarkOutput, Status: -1, Began: began})
		shown("as one begins", "a run 0s (0s)"+at+"z")
		for _, c := range []struct {
			by   time.Duration
			woke int
			want string
		}{{time.Second, 1, "1s"}, {time.Minute, 60, "1m00s"}, {time.Hour, 3600, "1h00m"}, {2*time.Hour + 5*time.Minute, 3600 + 65, "2h05m"}, {25 * time.Hour, 3600 + 23*60 + 1, "1d01h"}} {
			r.passes(c.by + 9*time.Millisecond - time.Duration(now()-began))
			if shown(fmt.Sprintf("%v on", c.by), fmt.Sprintf("a run %s (%s)%sz", c.want, c.want, at)); r.woke["due"] != c.woke {
				t.Errorf("%v on the client woke %d times to count it, want %d", c.by, r.woke["due"], c.woke)
			}
		}
		tells(wire.Command{Mark: core.MarkEnd, Status: 2, Began: began, Took: int64(25 * time.Hour)})
		shown("as it ended", "a FAIL 2 2 (1d01h)"+at+"z")
		if r.woke = map[string]int{}; true {
			r.passes(time.Hour)
		}
		if len(r.woke) > 0 {
			t.Errorf("behind it the client wakes: %v", r.woke)
		}
	})
	synctest.Test(t, func(t *testing.T) { // with no row of the strip's own nothing is counted
		r := runs(t, 80, pieces+"row = \"tabs\"\n")
		tree := ofTabs(0, 0, 1)
		tree.Panes[0].Command = wire.Command{Mark: core.MarkOutput, Status: -1, Began: time.Now().UnixNano()}
		at := time.Now().UTC().Format(" 15:04:05")
		r.handle(arrives(tree))
		r.passes(time.Minute)
		r.event(prefix)
		if r.passes(0); len(r.woke) > 0 || !strings.HasSuffix(r.shows(), "a run "+at+"z") {
			t.Errorf("with no row of its own it wakes the client: %v, and shows %q", r.woke, r.shows())
		}
	})
}

// A command that ends in a pane shown is asked for at once, where the strip tells of it, and told of
// ahead of the tree; nothing is asked where no piece tells of one.
func TestACommandsEndIsLookedUp(t *testing.T) {
	for text, want := range map[string]int{"[strip]\nright = [{ text = \"{status}{ took}\" }]\n": 1, "[strip]\nright = [{ time = \"%S\" }]\n": 0, "[strip]\nleft = [{ began = \"%H\" }]\n": 1} {
		c, d := windowed(set(t, text), core.ModeCursorVisible)
		served(c)
		n := numbered{cols: 80, rows: 24, lines: 100, held: 100}
		for i, step := range []struct {
			mark     uint8
			commands uint32
			looks    int
		}{{core.MarkLine, 0, 0}, {core.MarkOutput, 1, 0}, {core.MarkOutput, 1, 0}, {core.MarkEnd, 1, want}, {core.MarkLine, 1, 0}, {core.MarkLine, 1, 0}, {core.MarkLine, 2, want}, {core.MarkOutput, 4, 0}, {core.MarkLine, 4, want}} {
			u := n.update(uint32(i+1), 0)
			u.State.Mark, u.State.Commands = step.mark, step.commands
			c.handle(arrives(u))
			looks := 0
			for _, m := range served(c) {
				if l, ok := m.(*wire.Look); ok && l.Session == 1 {
					looks++
				}
			}
			if looks != step.looks {
				t.Errorf("%q, step %d: the facts are asked for %d times, want %d", text, i, looks, step.looks)
			}
		}
		c.handle(arrives(&wire.Facts{Pane: wire.Pane{ID: 1, Command: wire.Command{Mark: core.MarkLine, Status: 7, Began: 1, Took: int64(time.Second)}}}))
		c.handle(arrives(&wire.Facts{Pane: wire.Pane{ID: 9}})) // of one that is gone
		c.tend()
		c.draw()
		if shows, _ := stripOf(d.fake); strings.Contains(text, "status") && !strings.HasSuffix(shows, "7 1.0s") {
			t.Errorf("the facts told, the strip shows %q", shows)
		}
		c.strip.rest()
	}
}

// A command that began shows as running in the frame of the update that says so, counted from then, with
// nothing asked of the server for it; from when the server says it began once the tree tells, be that
// ahead of the update or behind it; and what was told from before it changes nothing
func TestACommandThatBeganRunsAtOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const ms = time.Millisecond
		c, d := windowed(set(t, "[strip]\nright = [{ text = \"RUN {took}\", when = \"runs\" }, { text = \"DONE {took}\", when = \"passed\" }]\n"), core.ModeCursorVisible)
		n, seq := numbered{cols: 80, rows: 24, lines: 100, held: 100}, uint32(0)
		draws := func() {
			for more := true; more; {
				select {
				case <-c.strip.due.C:
					c.tick()
				default:
					more = false
				}
			}
			c.tend()
			c.draw()
		}
		updates := func(mark uint8, commands uint32) {
			seq++
			u := n.update(seq, 0)
			u.State.Mark, u.State.Commands = mark, commands
			c.handle(arrives(u))
		}
		tells := func(of wire.Command) {
			tree := ofTabs(0, 0, 1)
			tree.Panes[0].Command = of
			c.handle(arrives(tree))
		}
		looks := 0
		shown := func(what, want string) {
			t.Helper()
			draws()
			for _, m := range said(c) {
				if m.Type() == wire.TypeLook {
					looks++
				}
			}
			if shows, _ := stripOf(d.fake); !strings.HasSuffix(strings.TrimRight(shows, " "), want) {
				t.Errorf("%s: the strip shows %q, want %q", what, shows, want)
			}
		}
		now := func() int64 { return time.Now().UnixNano() }
		first := wire.Command{Mark: core.MarkLine, Began: now(), Took: int64(700 * ms)}
		time.Sleep(time.Minute)
		tells(first)
		updates(core.MarkLine, 1)
		shown("at a prompt", "DONE 700ms")
		began := now()
		looks = 0
		time.Sleep(3 * ms)
		updates(core.MarkOutput, 2)
		shown("as one began", "RUN 0s")
		tells(first)
		c.handle(arrives(&wire.Facts{Pane: wire.Pane{ID: 1, Command: first}}))
		shown("told of the one before", "RUN 0s")
		time.Sleep(time.Second - ms)
		shown("counted from the update", "RUN 0s")
		tells(wire.Command{Mark: core.MarkOutput, Status: -1, Began: began})
		shown("and from when the server says", "RUN 1s")
		time.Sleep(4 * time.Second)
		updates(core.MarkOutput, 3) // the end of that and the next one's beginning in one
		shown("as another began", "RUN 0s")
		time.Sleep(ms)
		began = now()
		time.Sleep(2 * time.Second)
		tells(wire.Command{Mark: core.MarkOutput, Status: -1, Began: began}) // whose update a slow terminal holds
		shown("told ahead of its update", "RUN 2s")
		updates(core.MarkOutput, 4)
		shown("the update behind", "RUN 2s")
		if looks > 0 {
			t.Errorf("as commands begin the facts are asked for %d times", looks)
		}
		updates(core.MarkLine, 4)
		shown("as it ended", "RUN 2s")
		c.handle(arrives(&wire.Facts{Pane: wire.Pane{ID: 1, Command: wire.Command{Mark: core.MarkLine, Began: began, Took: int64(2 * time.Second)}}}))
		if shown("and its facts came", "DONE 2.0s"); looks != 1 {
			t.Errorf("as one ended the facts are asked for %d times", looks)
		}
		c.strip.rest()
	})
	synctest.Test(t, func(t *testing.T) { // joined while one runs, which the tree told of or did not yet
		for told, want := range map[bool]string{true: "RUN 1m00s", false: "RUN 0s"} {
			tree, of := ofTabs(0, 0, 1), wire.Command{Mark: core.MarkOutput, Status: -1, Began: time.Now().UnixNano()}
			time.Sleep(time.Minute)
			if tree.Panes[0].Command = of; !told {
				tree.Panes[0].Command = wire.Command{Mark: core.MarkLine, Status: -1}
			}
			term := newFake(60, 4)
			c := newClient(term, io.Discard, set(t, "[strip]\nright = [{ text = \"RUN {took}\", when = \"runs\" }]\n"))
			shows(c, tree)
			u := update(1, 0, 60, 3, make([]core.Cell, 180), 0)
			u.State.Mark, u.State.Commands = core.MarkOutput, 7
			c.handle(arrives(u))
			c.tend()
			c.draw()
			if shows, _ := stripOf(term); !strings.HasSuffix(strings.TrimRight(shows, " "), want) {
				t.Errorf("joined while one runs, told of %v, the strip shows %q, want %q", told, shows, want)
			}
			c.strip.rest()
		}
	})
}

// A tab tells that a command ended in it while no client showed it, as its pane's facts say, by the
// settings' mark and style, and that one failed by those over them, under the bell's: whenever that was,
// though another runs since, and until the tab is shown; and with nothing set no tab shows any of it
func TestATabTellsOfACommandThatEndedUnseen(t *testing.T) {
	const set1 = "[strip]\nstyle = \"on #262626\"\ntab = { text = \" {number}{marks} \" }\nbell = { style = \"#0000ff\" }\nunseen = { style = \"on #111111\" }\nended = { mark = \"*\", style = \"#00ff00\" }\nfailed = { mark = \"x\", style = \"#ff0000\" }\n"
	for text, wants := range map[string][]string{
		set1: {" 2- ", " 2#*- 00ff00", " 2#*- 00ff00", " 2#x- ff0000", " 2!#x- 0000ff", " 2#- "},
		strings.Replace(set1, `mark = "x", `, "", 1):                                {" 2- ", " 2#*- 00ff00", " 2#*- 00ff00", " 2#*- ff0000", " 2!#*- 0000ff", " 2#- "},
		"[strip]\nstyle = \"on #262626\"\ntab = { text = \" {number}{marks} \" }\n": {" 2- ", " 2#- ", " 2#- ", " 2#- ", " 2!#- ", " 2#- "},
	} {
		o := overHub(t, set(t, text), 60, 5)
		o.start(nil, wire.Place{To: o.group}, "", nil)
		o.settles()
		second := o.focus.id
		var of wire.Pane
		o.hub.marks[second] = func(p *wire.Pane) {
			p.Wrote, p.Rang, p.Ended, p.Failed, p.Command = of.Wrote, of.Rang, of.Ended, of.Failed, of.Command
		}
		tells := func(p wire.Pane) string {
			of = p
			o.handle(arrives(o.hub.tells(0)))
			o.settles()
			frame, _ := o.term.last()
			runs, styles := styled(frame[4*60:])
			for i, run := range runs {
				if strings.HasPrefix(run, " 2") {
					says := strings.TrimRight(run, " ") + " "
					if styles[i].Attrs&terminal.AttrFgDefault == 0 {
						says += strings.TrimPrefix(styles[i].Fg.Hex(), "#")
					}
					return says
				}
			}
			return ""
		}
		shows := func(tab int) {
			o.showTab(o.tree.Groups[0].Tabs[tab])
			o.settles()
		}
		shows(0)
		seen := wire.Command{Mark: core.MarkLine, Began: time.Now().UnixNano(), Took: int64(time.Minute), Status: 1} // while a client showed it
		runs := wire.Command{Mark: core.MarkOutput, Status: -1, Began: time.Now().UnixNano()}
		for i, p := range []wire.Pane{{Command: seen}, {Wrote: true, Ended: true}, {Wrote: true, Ended: true, Command: runs}, {Wrote: true, Ended: true, Failed: true}, {Wrote: true, Rang: true, Ended: true, Failed: true}, {Wrote: true}} {
			if got := tells(p); got != wants[i] {
				t.Errorf("%q, step %d: the tab reads %q, want %q", text, i, got, wants[i])
			}
		}
		tells(wire.Pane{Ended: true, Failed: true})
		shows(1)
		if frame, _ := o.term.last(); strings.ContainsAny(texts(frame, 60)[4], "*x") {
			t.Errorf("%q: shown, the strip reads %q", text, texts(frame, 60)[4])
		}
	}
}

// The tab shown tells for as long as its pane with the focus shows nothing of what is typed, and no longer nor for another
func TestATabWhereNothingTypedShowsIsTold(t *testing.T) {
	o := ofPanes(t, set(t, "keys.nested = true\n"+paneKeys+"[strip]\nhidden = { mark = \"pw\", style = \"#010203\" }\n"), 60, 12, "f1 alt_d")
	reads := func() string { frame, _ := o.term.last(); return texts(frame, 60)[11] }
	for _, c := range []struct {
		keys   string
		hidden bool
		want   string
	}{{"", false, " 1-  2"}, {"", true, " 1-  2pw"}, {"alt_k", true, " 1-  2"}, {"alt_j", true, " 1-  2pw"}, {"alt_1", true, " 1  2-"}, {"alt_2", false, " 1-  2"}} {
		o.press(c.keys)
		o.settles()
		s := o.focus
		if c.keys == "" {
			s.seq++
			u := update(s.id, s.seq, int(s.screen.State.Cols), int(s.screen.State.Rows), s.screen.Cells, 0)
			if u.State = s.screen.State; c.hidden {
				u.State.Modes |= wire.ModeNoEcho
			}
			o.draw()
			if err := o.handle(arrives(u)); err != nil {
				t.Fatal(err)
			}
			o.draw()
			o.asked()
			o.settles()
		}
		if got := reads(); got != c.want {
			t.Errorf("behind %q, hidden %v, the strip reads %q, want %q", c.keys, c.hidden, got, c.want)
		}
	}

	// and once one is come back to that the client kept what it had of, as its view is in the mode
	first, hides := o.hub.first, o.focus.id
	o.hub.first = func(id uint32, at size) *wire.Update {
		u := first(id, at)
		if id == hides {
			u.State.Modes |= wire.ModeNoEcho
		}
		return u
	}
	for _, k := range []string{"alt_1", "alt_2", "ctrl_b [", "alt_1", "alt_2"} {
		o.press(k)
		o.settles()
	}
	if got := reads(); !strings.HasPrefix(got, " 1-  2pw") || o.focus.mode == nil {
		t.Errorf("come back to in the mode, the strip reads %q", got)
	}
}

// A synced tab has its mark among the others', or where the settings' text for it has none behind that, in the style that
// lies over any other: shown or not, though its pieces wait for the prefix, and though the one tab there is has no row
// of the strip's else. As each of its panes is lit, so is each line; with that off, and of one pane alone, there is none.
func TestASyncedTabIsTold(t *testing.T) {
	red, mine := unthemed().Strip.Synced.Style, terminal.Cell{Fg: color.RGB{R: 1, G: 2, B: 3}}
	const styles = "[strip]\nstyle = \"on #262626\"\nbell = { style = \"on #0000ff\" }\nshown = { style = \"on #00ff00\" }\n"
	for _, c := range []struct {
		text, shown, hidden string // what it reads as the group shows it, and another
		of                  terminal.Cell
	}{
		{"", " 1= ", " 1!-= ", red},
		{styles, " 1= ", " 1!-= ", red},
		{styles + "tab = { text = \"<{number}>\" }\n", "<1>=", "<1>=", red},
		{styles + "tab = { text = \"<{number}{marks}>\", when = \"prefix\" }\nsynced = { mark = \"both\", style = \"#010203\" }\n", "<1both>", "<1!-both>", mine},
		{styles + "synced = { mark = \"\" }\n", " 1 ", " 1!- ", red},
		{"[strip]\nrow = \"tabs\"\nat = \"top\"\n", " 1= ", " 1!-= ", red},
	} {
		for _, window := range []bool{false, true} {
			d := newDesk(60, 12)
			var on terminal.Terminal = d.fake
			if window {
				on = d
			}
			o := &over{t: t, hub: newHub(), term: d.fake}
			o.client = newClient(on, io.Discard, set(t, "keys.nested = true\n"+paneKeys+c.text))
			o.hub.serves(o.client, Ask{})
			o.press("alt_d")
			o.settles()
			rows := o.panes[0].pane.Place.H + o.panes[1].pane.Place.H
			row, line := 11, o.panes[1].pane.Place.Y-1
			if c := o.cfg.Strip; c.Top {
				row = 0
			}
			syncs := func(on, rang bool) {
				for _, id := range o.hub.groups[0].tabs[0].top.panes() {
					o.hub.marks[id] = func(p *wire.Pane) { p.Synced, p.Rang = on, rang }
				}
				o.sent = append(o.sent, o.hub.tells(0))
				o.settles()
			}
			// lit is whether each cell of the line between the panes is as the pane's with the focus are
			lit := func() (n int) {
				frame, _ := o.term.last()
				for _, c := range frame[line*60:][:60] {
					if c.Rune == '─' && c.Fg == o.cfg.Panes.Focused.Fg {
						n++
					}
				}
				return n
			}
			tells := func(what, want string) {
				t.Helper()
				frame, _ := o.term.last()
				runs, styles := styled(frame[row*60:][:60])
				for i, run := range runs {
					of := styles[i]
					if of.Attrs&terminal.AttrReverse != 0 {
						of.Fg, of.Bg = of.Bg, of.Fg
					}
					if run == want && of.Fg == c.of.Fg && (c.of != red || of.Bg == red.Bg && of.Attrs&terminal.AttrBold != 0) {
						return
					}
				}
				t.Errorf("%q, in a window %v, %s: the strip reads %q in %+v, want %q in %+v", c.text, window, what, runs, styles, want, c.of)
			}
			if lit() != 30 {
				t.Errorf("%q: of the line between two panes %d cells are lit", c.text, lit())
			}
			syncs(true, false)
			if tells("shown", c.shown); o.cfg.Strip.Row == config.RowTabs { // which has its row now
				line, rows = o.panes[1].pane.Place.Y-1, rows-1
			}
			if now := o.panes[0].pane.Place.H + o.panes[1].pane.Place.H; lit() != 60 || now != rows {
				t.Errorf("%q: synced, %d cells of the line are lit, and the panes have %d rows of %d", c.text, lit(), now, rows)
			}
			o.press("alt_f")
			o.message, o.owed = "what alterm says", true // which has the tabs' place
			o.settles()
			if frame, _ := o.term.last(); !strings.Contains(texts(frame, 60)[row], strings.TrimSpace(o.cfg.Strip.Synced.Mark)) {
				t.Errorf("%q: with a pane filling it the strip reads %q", c.text, texts(frame, 60)[row])
			}
			o.press("alt_f f1")
			o.settles()
			syncs(true, true)
			tells("hidden", c.hidden)
			o.press("alt_1")
			o.settles()
			syncs(false, false)
			if frame, _ := o.term.last(); lit() != 30 || c.shown != " 1 " && strings.Contains(texts(frame, 60)[row], strings.TrimSpace(o.cfg.Strip.Synced.Mark)) {
				t.Errorf("%q: synced no more, %d cells of the line are lit, and the strip reads %q", c.text, lit(), texts(frame, 60)[row])
			}
		}
	}
}
