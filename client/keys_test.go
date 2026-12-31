package client

import (
	"reflect"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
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
	if text, _ := stripOf(c.term.(*desk).fake); !strings.HasPrefix(text, " "+itsPlaceAlone+"select.word_end") || c.list == nil || len(ms) > 0 {
		t.Errorf("a key of the mode's is run, or the strip says %q", text)
	}
	if pressed(t, c, "backspace"); c.message != "" {
		t.Error("and it goes on saying so")
	}
	c, _ = windowed(set(t, "[keys.list]\nleave = [\"q\", \"f2\"]\n"), 0)
	if pressed(t, c, "ctrl_b ?"); c.list.view.Sheet.Hint != "enter runs it, f2 leaves" {
		t.Errorf("it says %q", c.list.view.Sheet.Hint)
	}
	if c, _ := run("f1 r e v e r s e enter"); c.list == nil {
		t.Error("enter with nothing there leaves")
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

// Over a list the wheel goes through it, a press of the left button chooses a row and one on that does what enter does; and
// no program is told of any
func TestThePointerGoesThroughAList(t *testing.T) {
	c, _ := windowed(config.Default(), 0)
	press := func(y int, btn terminal.MouseButton) []wire.Message {
		c.event(pointer(9, y, btn, terminal.MouseActionPress, 0))
		ms := served(c)
		c.event(pointer(9, y, btn, terminal.MouseActionRelease, 0))
		return append(ms, served(c)...)
	}
	pressed(t, c, "ctrl_b ? s p l i t")
	if ms := press(5, terminal.MouseBtnLeft); sheeted(c) != "pane.split_right [pane.split_down]" || len(ms) > 0 {
		t.Errorf("a press has it be %q, %v", sheeted(c), ms)
	}
	if press(3, terminal.MouseBtnLeft); sheeted(c) != "pane.split_right [pane.split_down]" {
		t.Errorf("a press on a heading has it be %q", sheeted(c))
	}
	if press(9, terminal.MouseBtnWheelUp); sheeted(c) != "[pane.split_right] pane.split_down" {
		t.Errorf("the wheel has it be %q", sheeted(c))
	}
	press(9, terminal.MouseBtnWheelDown)
	if ms := press(5, terminal.MouseBtnLeft); c.list != nil || len(ms) == 0 {
		t.Errorf("a press on the one chosen leaves %q, and the server is sent %v", sheeted(c), ms)
	}
	c, _ = windowed(config.Default(), core.ModeMouseClick)
	pressed(t, c, "ctrl_b ? c u r s o r _ f i n d")
	if ms := press(4, terminal.MouseBtnLeft); c.list != nil || c.caret.found.IsZero() || len(ms) > 0 {
		t.Errorf("a press that leaves the list has its release go to the program: %v", ms)
	}
	if ms := press(4, terminal.MouseBtnLeft); len(ms) != 2 {
		t.Errorf("and the next one there is told of by %v", ms)
	}
	o := ofPanes(t, set(t, "[pointer]\nnested = \"alterm\"\n"), 60, 12, "ctrl_b c ctrl_b s")
	for _, want := range []bool{true, false} { // the first tab's line, and once more
		o.button(5, 2, goesDown)
		if o.settles(); (o.list != nil) != want || want && o.list.view.Selected != 1 {
			t.Errorf("a press on a line of the tree leaves it there: %v, want %v", o.list != nil, want)
		}
	}
	if o.tab.ID != o.tree.Tabs[0].ID {
		t.Error("and it does not show that tab")
	}
	o = ofPanes(t, config.Default(), 60, 12, "ctrl_b c ctrl_b s") // where the pointer is the terminal's
	if was := o.list.view.Selected; was != 0 {
		if o.button(5, 1, goesDown); o.list == nil || o.list.view.Selected != was {
			t.Error("a press is taken that is the terminal's")
		}
	}
}
