package client

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// sheeted is the names of the rows that c's sheet has, the one chosen in brackets
func sheeted(c *client) string {
	if c.list == nil || c.list.sheet == nil {
		return "none"
	}
	var names []string
	for i, b := range c.list.sheet.rows {
		if i == c.list.view.Selected {
			b.Name = "[" + b.Name + "]"
		}
		names = append(names, b.Name)
	}
	return strings.Join(names, " ")
}

// The keys are looked up by what is typed, a list's own letters too, whatever word of a row it is, and enter runs the one
// chosen as its key does; one pressed at its own place alone is not run, the first escape takes what is typed away and the
// next one leaves
func TestTheKeysAreLookedUpAndRun(t *testing.T) {
	run := func(keys ...string) (*client, []wire.Message) {
		c, _ := windowed(set(t, "[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n"), 0)
		served(c)
		var ms []wire.Message
		for _, k := range keys {
			ms = append(ms, pressed(t, c, k)...)
		}
		return c, ms
	}
	for _, r := range []struct{ keys, want string }{
		{"ctrl_b ? S p l i t", "[pane.split_right] pane.split_down"}, {"f1 s p l i t down", "pane.split_right [pane.split_down]"}, {"f1 f1", "none"},
		{"f1 s p l i t down space b e l o w", "[pane.split_down]"}, {"f1 q j k y", ""}, {"f1 q j backspace backspace backspace w o r d _ e n d", "[select.word_end]"},
		{"f1 q escape s p l i t down down up page_down home end", "pane.split_right [pane.split_down]"}, {"f1 q escape escape", "none"}, {"f1 q q escape space s p l i t", "[pane.split_right] pane.split_down"},
		{"f1 r e v e r s e", ""}, {"f1 a l t _ 5", "[layout.tiled]"},
	} {
		if c, ms := run(r.keys); sheeted(c) != r.want || len(ms) > 0 {
			t.Errorf("%s: it has %q, want %q, and the server is sent %v", r.keys, sheeted(c), r.want, ms)
		}
	}
	_, by := run("ctrl_b \"")
	if c, ms := run("f1 s p l i t down enter"); sheeted(c) != "none" || len(ms) == 0 || !reflect.DeepEqual(ms, by) {
		t.Errorf("run by enter, a pane is opened by %v, and by its key by %v", ms, by)
	}
	if c, _ := run("f1 t a b . n a m e enter"); c.typing == nil || c.list != nil {
		t.Error("a command that asks for a name does not ask for it")
	}
	c, ms := run("f1 w o r d _ e n d enter")
	if text, _ := stripOf(c.term.(*desk).fake); !strings.HasPrefix(text, " select.word_end works only while you select with the keys") || c.list == nil || len(ms) > 0 {
		t.Errorf("a key of the mode's is run, or the strip says %q", text)
	}
	if pressed(t, c, "backspace"); c.message != "" {
		t.Error("and it goes on saying so")
	}
	c, _ = windowed(set(t, "[keys.list]\nleave = [\"q\", \"f2\"]\n"), 0)
	if pressed(t, c, "ctrl_b ?"); c.list.view.Hint != "Enter: run, F2: close" {
		t.Errorf("it says %q", c.list.view.Hint)
	}
	if c, _ := run("f1 r e v e r s e enter"); c.list == nil {
		t.Error("enter with nothing there leaves")
	}
}

// In 80 columns what the keys window says of each command, of each table and over its first row is shown whole, with the keys of
// each settings file there is here, and those of a line edited by vi's too
func TestTheKeysWindowFitsIn80Columns(t *testing.T) {
	for _, name := range []string{"alterm.toml.default", "alterm.toml.tmux", "alterm.toml"} {
		text, err := os.ReadFile("../" + name)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "alterm.toml")
		if err = os.WriteFile(path, bytes.Replace(text, []byte(`edit = "shell"`), []byte(`edit = "vi"`), 1), 0o600); err != nil {
			t.Fatal(err)
		}
		cfg, err := config.Load(path)
		if err != nil || !cfg.Line.Vi {
			t.Fatal(cfg.Line.Vi, err)
		}
		c, d := windowed(cfg, 0)
		c.listKeys(nil)
		pressed(t, c, "home")
		var shown strings.Builder // all but the foot, which has the row chosen once more
		for _, row := range c.list.sheet.rows {
			served(c)
			frame, _ := d.last()
			rows := texts(frame, 80)
			rows = rows[:slices.IndexFunc(rows, func(s string) bool { return strings.Contains(s, "Enter: ") })-3]
			if at := slices.IndexFunc(rows, func(s string) bool { return strings.Contains(s, "▌") }); at < 0 || !strings.Contains(rows[at], row.Says) {
				t.Errorf("with %s the row of %s does not show the whole of %q", name, row.Name, row.Says)
			}
			shown.WriteString(strings.Join(rows, "\n"))
			pressed(t, c, "down")
		}
		says := slices.Clone(c.list.view.Sheet.Notes)
		for _, table := range c.list.sheet.tables {
			says = append(says, table.Says)
		}
		for _, text := range says {
			if !strings.Contains(shown.String(), text) {
				t.Errorf("with %s it does not show the whole of %q", name, text)
			}
		}
	}
}

// The sheet has the keys as the settings have them by now, nested without those that do not count there
func TestTheKeysShownAreThoseThereAre(t *testing.T) {
	const text = "keys.prefix = \"f12\"\n[keys.tab]\nnext = [\"prefix N\", \"alt_n\"]\nnew = \"\"\n"
	d := ofPanes(t, set(t, text), 100, 30, "")
	for nested, want := range map[bool]string{true: "f12 N   ", false: "f12 N · alt_n   "} {
		c := d.client
		if !nested {
			c, _ = windowed(set(t, text), 0)
		}
		pressed(t, c, "f12 ? t a b . n e")
		var rows []string
		if dk, ok := c.term.(*desk); ok {
			frame, _ := dk.last()
			rows = texts(frame, dk.w)
		} else {
			frame, _ := d.term.last()
			rows = texts(frame, 100)
		}
		if all := strings.Join(rows, "\n"); !strings.Contains(all, "  "+want) || !strings.Contains(all, " -  ") || !strings.Contains(all, `[keys.tab] new = ""`) {
			t.Errorf("nested %v, it has\n%s", nested, all)
		}
	}
}

// Over a list the wheel goes through it, a press of the left button chooses a row and one on that does what enter does, on its
// scroll bar it goes with the pointer, and beside the list leaves it; and no program is told of any
func TestThePointerGoesThroughAList(t *testing.T) {
	c, _ := windowed(unthemed(), 0)
	act := func(x, y int, btn terminal.MouseButton, acts ...terminal.MouseAction) (ms []wire.Message) {
		for _, a := range acts {
			c.event(pointer(x, y, btn, a, 0))
			ms = append(ms, served(c)...)
		}
		return ms
	}
	press := func(y int, btn terminal.MouseButton) []wire.Message { return act(9, y, btn, goesDown, goesUp) }
	line := func(l *view.List, i int) int { // the frame's row with that one
		for y := range 25 {
			if at, _ := l.At(20, y); at == i {
				return y
			}
		}
		t.Fatalf("%d is in no row", i)
		return 0
	}
	pressed(t, c, "ctrl_b ? s p l i t")
	first := line(&c.list.view, 0)
	if ms := press(first+1, terminal.MouseBtnLeft); sheeted(c) != "pane.split_right [pane.split_down]" || len(ms) > 0 {
		t.Errorf("a press has it be %q, %v", sheeted(c), ms)
	}
	if press(first-1, terminal.MouseBtnLeft); sheeted(c) != "pane.split_right [pane.split_down]" {
		t.Errorf("a press on a heading has it be %q", sheeted(c))
	}
	if press(first+9, terminal.MouseBtnWheelUp); sheeted(c) != "[pane.split_right] pane.split_down" {
		t.Errorf("the wheel has it be %q", sheeted(c))
	}
	press(first+9, terminal.MouseBtnWheelDown)
	if ms := press(first+1, terminal.MouseBtnLeft); c.list != nil || len(ms) == 0 {
		t.Errorf("a press on the one chosen leaves %q, and the server is sent %v", sheeted(c), ms)
	}

	c, _ = windowed(unthemed(), core.ModeMouseClick)
	pressed(t, c, "ctrl_b ? c u r s o r _ f i n d")
	if ms := press(line(&c.list.view, 0), terminal.MouseBtnLeft); c.list != nil || c.caret.found.IsZero() || len(ms) > 0 {
		t.Errorf("a press that leaves the list has its release go to the program: %v", ms)
	}
	pressed(t, c, "ctrl_b ?")
	bar := 0
	for x := range 80 {
		if c.list.view.Grab(x, 12) {
			bar = x
		}
	}
	c.list.view.Drop()
	pressed(t, c, "home")
	top := line(&c.list.view, 0) - 1 // where the first heading is
	if ms := act(bar, top, terminal.MouseBtnLeft, goesDown, goesOn); c.list.view.Selected != 0 || len(ms) > 0 {
		t.Errorf("the scroll bar taken at its top has row %d chosen, %v", c.list.view.Selected, ms)
	}
	act(bar, 24, terminal.MouseBtnLeft, goesOn)
	line(&c.list.view, c.list.view.Size()-1)
	is := c.list.view.Selected
	if at := line(&c.list.view, is); is == 0 || at < top || !strings.HasSuffix(c.list.view.Sheet.Foot, c.list.sheet.rows[is].Set) {
		t.Errorf("taken to its end it has row %d chosen, and says %q", is, c.list.view.Sheet.Foot)
	}
	act(bar, 24, terminal.MouseBtnLeft, goesUp)
	if act(bar, top, terminal.MouseBtnLeft, goesOn); c.list.view.Selected != is {
		t.Error("let go it goes on with the pointer")
	}
	if ms := act(0, 0, terminal.MouseBtnLeft, goesDown, goesUp); c.list != nil || len(ms) > 0 {
		t.Errorf("a press beside the list leaves %q, and the server is sent %v", sheeted(c), ms)
	}
	if ms := press(4, terminal.MouseBtnLeft); len(ms) != 2 {
		t.Errorf("and the next one there is told of by %v", ms)
	}

	o := ofPanes(t, set(t, "[pointer]\nnested = \"alterm\"\n"), 60, 12, "ctrl_b c ctrl_b s")
	tab := line(&o.list.view, 1)
	for _, want := range []bool{true, false} { // the first tab's line, and once more
		o.button(20, tab, goesDown)
		if o.settles(); (o.list != nil) != want || want && o.list.view.Selected != 1 {
			t.Errorf("a press on a line of the tree leaves it there: %v, want %v", o.list != nil, want)
		}
	}
	if o.tab.ID != o.tree.Tabs[0].ID {
		t.Error("and it does not show that tab")
	}
	o = ofPanes(t, unthemed(), 60, 12, "ctrl_b c ctrl_b s") // where the pointer is the terminal's
	was := o.list.view.Selected
	if o.button(20, line(&o.list.view, 1), goesDown); was < 2 || o.list == nil || o.list.view.Selected != was {
		t.Error("a press is taken that is the terminal's")
	}
}

// Over a list the chords of the window's own commands do what they do anywhere, and the list stays: its text larger and
// smaller, and full screen. A key that they have behind the prefix alone is the list's, or typed
func TestTheWindowsChordsCountOverAList(t *testing.T) {
	for _, opens := range []string{"ctrl_b s", "f1"} {
		c, d := windowed(set(t, "[keys.window]\nzoom_in = [\"prefix =\", \"ctrl_=\"]\nfullscreen = \"f11\"\n[keys.alterm]\nkeys = \"f1\"\n"), 0)
		pressed(t, c, opens)
		for _, of := range []struct {
			key  string
			cell float64
		}{{"ctrl_=", 26}, {"ctrl_=", 28}, {"ctrl_-", 26}, {"ctrl_0", 24}, {"=", 24}} {
			if pressed(t, c, of.key); d.Cell() != of.cell || c.list == nil {
				t.Errorf("behind %s %s has a line be %v pixels, want %v, and the list is there: %v", opens, of.key, d.Cell(), of.cell, c.list != nil)
			}
		}
		if typed := c.list.sheet != nil && c.list.sheet.typed == "="; typed != (opens == "f1") {
			t.Errorf("behind %s = is typed: %v", opens, typed)
		}
		if pressed(t, c, "f11"); len(d.fills) != 1 || !d.fills[0] {
			t.Errorf("behind %s it does not fill the screen", opens)
		}
	}
}
