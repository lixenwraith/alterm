package client

import (
	"math/rand/v2"
	"os"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// rebinds is over the keys looked up for what, with the menu of the one chosen open
func rebinds(t *testing.T, text, what string) *client {
	c, _ := windowed(set(t, text), 0)
	served(c)
	pressed(t, c, "ctrl_b ?")
	for _, r := range what {
		c.event(keyOf(terminal.KeyRune, r))
	}
	pressed(t, c, "f2")
	return c
}

// lineOfKey is the line of c's settings file that has a name
func lineOfKey(t *testing.T, c *client, table, name string) string {
	t.Helper()
	data, err := os.ReadFile(c.cfg.File)
	if err != nil {
		t.Fatal(err)
	}
	in := false
	for line := range strings.Lines(string(data)) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "[") {
			in = line == "["+table+"]"
		} else if in && strings.HasPrefix(line, name+" = ") {
			if strings.HasPrefix(line, name+" = [") && !strings.Contains(line, ",") { // as the plain ones are spelled
				line = strings.NewReplacer("[", "", "]", "").Replace(line)
			}
			return line
		}
	}
	return ""
}

// A row of the keys is changed over the list: a key is added, put in another's place, taken away or given back as it is by
// default, any that is pressed being the one asked for, whatever it does else; the change is in the file and counts at once,
// is said in a few words, and undone while the list is open
func TestAKeyIsChangedOverTheList(t *testing.T) {
	const run = "pane.split_right: [Run] | Add_a_key Replace_ctrl_b_% Remove_ctrl_b_% Back_to_default"
	for _, c := range []struct{ keys, menu, line, says string }{
		{"", run, "split_right = \"prefix %\"", ""},
		{"escape", "none", "split_right = \"prefix %\"", ""},
		{"down enter", "a key for pane.split_right: (press_the_new_key,_with_the_prefix_if_you_want_it)", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_enter", "ctrl_enter for pane.split_right: (programs_will_not_get_this_key_any_more) (some_terminals_send_enter_instead) | [Save] Press_another Cancel", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_enter escape", "none", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_enter down down enter", "none", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_enter down enter alt_x enter", "none", "split_right = [\"prefix %\", \"alt_x\"]", "pane.split_right has alt_x now"},
		{"down enter ctrl_enter enter", "none", "split_right = [\"prefix %\", \"ctrl_enter\"]", "pane.split_right has ctrl_enter now"},
		{"down enter ctrl_ctrl enter", "none", "split_right = [\"prefix %\", \"ctrl_ctrl\"]", "pane.split_right has ctrl_ctrl now"},
		{"down enter ctrl_b", "a key for pane.split_right: (ctrl_b_and_then_\u2026)", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_b v enter", "none", "split_right = [\"prefix %\", \"prefix v\"]", "pane.split_right has ctrl_b v now"},
		{"down enter ctrl_b ctrl_b", "a key for pane.split_right: (ctrl_b_pressed_twice_is_sent_to_the_program) (try_another)", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_b ctrl_b ctrl_b v enter", "none", "split_right = [\"prefix %\", \"prefix v\"]", "pane.split_right has ctrl_b v now"},
		{"down enter ctrl_b c", "ctrl_b c for pane.split_right: (tab.new_uses_it_now) | [Save,_and_take_it_from_tab.new] Press_another Cancel", "split_right = \"prefix %\"", ""},
		{"down enter ctrl_b c enter", "none", "split_right = [\"prefix %\", \"prefix c\"]", "pane.split_right has ctrl_b c now; tab.new has it no more"},
		{"down enter ctrl_b %", "a key for pane.split_right: (it_has_that_key_already) (try_another)", "split_right = \"prefix %\"", ""},
		{"down enter x", "a key for pane.split_right: (programs_need_x;_use_it_with_the_prefix_or_a_modifier) (try_another)", "split_right = \"prefix %\"", ""},
		{"down enter escape", "a key for pane.split_right: (programs_need_escape;_use_it_with_the_prefix_or_a_modifier) (try_another)", "split_right = \"prefix %\"", ""}, // which is a key as any
		{"down enter f1", "f1 for pane.split_right: (programs_will_not_get_this_key_any_more) | [Save] Press_another Cancel", "split_right = \"prefix %\"", ""},
		{"down down enter alt_x enter", "none", "split_right = \"alt_x\"", "pane.split_right has alt_x now"},
		{"down down down enter", "none", "split_right = \"\"", "pane.split_right has ctrl_b % no more"},
		{"up enter", "none", "split_right = \"prefix \\\\\"", "pane.split_right has its default keys again"},
		{"down enter alt_x enter f2", "pane.split_right: [Run] | Add_a_key Replace_ctrl_b_% Remove_ctrl_b_% Replace_alt_x Remove_alt_x Back_to_default | Undo_the_last_change", "split_right = [\"prefix %\", \"alt_x\"]", ""},
		{"down enter alt_x enter f2 up enter", "none", "split_right = \"prefix %\"", "the last change is undone"},
		{"down enter alt_x enter f2 down enter alt_y enter f2 up enter", "none", "split_right = [\"prefix %\", \"alt_x\"]", "the last change is undone"},
		{"down enter alt_x enter f2 down enter alt_y enter f2 up enter f2 up enter", "none", "split_right = \"prefix %\"", "the last change is undone"},
	} {
		cl, ms := rebinds(t, "", "split_right"), []wire.Message(nil)
		for _, k := range strings.Fields(c.keys) {
			cl.echo = echo{} // each let go of
			ms = append(ms, beside(pressed(t, cl, k))...)
		}
		if menu, line := menued(cl), lineOfKey(t, cl, "keys.pane", "split_right"); menu != c.menu || line != c.line || cl.message != c.says || cl.list == nil || len(ms) > 0 {
			t.Errorf("%s: it has\n%s\nwant\n%s\nthe file has %s, want %s; it says %q, want %q; the server is sent %v", c.keys, menu, c.menu, line, c.line, cl.message, c.says, ms)
		}
		if sheeted(cl) != "none" && c.menu == "none" && sheeted(cl) != "[pane.split_right]" {
			t.Errorf("%s: it goes back to %s", c.keys, sheeted(cl))
		}
	}

	c := rebinds(t, "", "split_right")
	pressed(t, c, "down enter ctrl_enter enter escape escape")
	if ms := pressed(t, c, "ctrl_enter"); c.list != nil || len(ms) != 1 || ms[0].Type() != wire.TypeAttach {
		t.Errorf("the key given asks for %v, a list being there %v", ms, c.list != nil)
	}

	c = rebinds(t, "", "keys.prefix")
	if got := menued(c); got != "keys.prefix: [Change] Back_to_default" {
		t.Errorf("of the prefix it has %s", got)
	}
	if pressed(t, c, "enter ctrl_a enter escape escape ctrl_a c"); c.cfg.Prefix != (config.Chord{Key: terminal.KeyRune, Rune: 'a', Mods: terminal.ModCtrl}) || c.list != nil {
		t.Errorf("the prefix is %s", c.cfg.Prefix)
	}
	c = rebinds(t, "[line]\nedit = \"vi\"\n", "vi.command.undo")
	if got := menued(c); got != "vi.command.undo: (change_it_in_the_settings_file)" {
		t.Errorf("of a key of a line's it has %s", got)
	}
	if pressed(t, c, "enter down up"); menued(c) == "none" {
		t.Error("and a key that does nothing leaves that")
	}
	if pressed(t, c, "escape"); sheeted(c) != "[vi.command.undo]" {
		t.Errorf("left it goes back to %s", sheeted(c))
	}
}

// One that is held as a key is asked for, or once it was taken, is no other: not the one that chose to be asked, nor the one
// pressed, whether or not the terminal says that it repeats or that it comes up; and a modifier by itself is none until it was
// tapped twice, with nothing between
func TestAKeyHeldIsNoOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		press := func(c *client, spelled string, act terminal.KeyAction) {
			ev := stroke(t, spelled)
			ev.Action = act
			c.event(ev)
			served(c)
		}
		for _, tells := range []bool{true, false} { // that a key repeats, and is let go
			c := rebinds(t, "", "split_right")
			hold := func(spelled string) {
				time.Sleep(map[bool]time.Duration{true: time.Second, false: 500 * time.Millisecond}[tells]) // before it repeats
				for range 30 {
					press(c, spelled, map[bool]terminal.KeyAction{true: terminal.KeyRepeat}[tells])
					time.Sleep(33 * time.Millisecond)
				}
				if tells {
					press(c, spelled, terminal.KeyRelease)
				} else {
					time.Sleep(time.Second)
				}
			}
			press(c, "down", terminal.KeyPress)
			press(c, "enter", terminal.KeyPress)
			hold("enter")
			if got := menued(c); got != "a key for pane.split_right: (press_the_new_key,_with_the_prefix_if_you_want_it)" {
				t.Fatalf("told %v, held on it has %s", tells, got)
			}
			press(c, "alt_x", terminal.KeyPress)
			hold("alt_x")
			if got := menued(c); !strings.HasPrefix(got, "alt_x for ") {
				t.Fatalf("told %v, the key held it has %s", tells, got)
			}
			press(c, "enter", terminal.KeyPress)
			if line := lineOfKey(t, c, "keys.pane", "split_right"); line != "split_right = [\"prefix %\", \"alt_x\"]" {
				t.Errorf("told %v, the file has %s", tells, line)
			}
			if c = rebinds(t, "", "list.page_up"); !tells { // for a key that does something in the menu behind it
				pressed(t, c, "enter end")
				hold("end")
				if got := menued(c); !strings.Contains(got, "[Save,_and_take_it_from_list.bottom]") {
					t.Errorf("a key held as the menu says what it comes to has it be %s", got)
				}
			}
		}

		ctrl := func(act terminal.KeyAction) terminal.Event {
			return terminal.Event{Type: terminal.EventKey, Key: terminal.KeyLeftCtrl, Modifiers: terminal.ModCtrl, Action: act, Report: terminal.KeyReportFull}
		}
		c := rebinds(t, "", "split_right")
		pressed(t, c, "down enter")
		for i, act := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease, terminal.KeyPress} {
			if c.event(ctrl(act)); !strings.HasPrefix(menued(c), "a key for ") {
				t.Fatalf("Ctrl alone, %d, is taken: %s", i, menued(c))
			}
			time.Sleep(50 * time.Millisecond)
		}
		pressed(t, c, "ctrl_enter") // held with it now
		if got := menued(c); !strings.HasPrefix(got, "ctrl_enter for ") {
			t.Errorf("behind a tap of Ctrl, Ctrl+Enter is %s", got)
		}
		pressed(t, c, "down enter")
		for _, act := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease, terminal.KeyPress, terminal.KeyRelease} {
			c.event(ctrl(act))
			time.Sleep(50 * time.Millisecond)
		}
		if got := menued(c); !strings.HasPrefix(got, "ctrl_ctrl for ") {
			t.Errorf("Ctrl tapped twice is %s", got)
		}
		if pressed(t, c, "escape"); c.tapped != 0 || c.hears {
			t.Errorf("once no key is asked for every tap is told still, of %v", c.tapped)
		}
	})
}

// Whatever is pressed over the keys window, with changes made by it, the user is not locked out: what a program has to
// have goes to it, and by keys that every terminal sends the list is opened, a row of it chosen, changed and left
func TestPressingAnythingLocksNoUserOut(t *testing.T) {
	var pool []string
	pool = append(pool, strings.Fields("f2 f2 f2 f2 enter enter enter enter enter enter down down down up up escape ctrl_b ctrl_b tab backspace space a k q x y ` ; % ? f1 f3 f9 alt_x ctrl_a ctrl_c ctrl_enter alt_enter shift_enter ctrl_ctrl alt_alt kp_enter shift_up page_down home end left delete")...)
	saved, saves := 0, regexp.MustCompile(` has (\S.* now|\S.* no more|its default keys again)`)
	for seed := range uint64(40) {
		rng := rand.New(rand.NewPCG(seed, 12))
		c, _ := windowed(set(t, "[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n"), 0)
		served(c)
		first := c.cfg
		for range 120 {
			if c.list == nil || c.list.sheet == nil && c.list.menu == nil {
				c.list, c.typing, c.leading = nil, nil, false
				c.listKeys(nil)
				if rng.IntN(2) == 0 { // to what matters most
					for _, r := range []string{"list.", "keys.", "text.", "leave", "choose"}[rng.IntN(5)] {
						c.event(keyOf(terminal.KeyRune, r))
					}
				}
			}
			if c.focus.mode != nil {
				c.leaveMode(c.focus)
			}
			was := len(c.message)
			c.echo = echo{}
			pressed(t, c, pool[rng.IntN(len(pool))])
			if was == 0 && saves.MatchString(c.message) {
				saved++
			}
		}
		if c.desktop.SetFullscreen(false); c.done {
			continue // by alterm.detach, run there
		}
		now, err := config.Load(first.File)
		if err != nil {
			t.Fatalf("seed %d: the file is refused: %v", seed, err)
		}
		c, _ = windowed(now, 0)
		served(c)
		for _, text := range strings.Fields("a k z A 1 ; / enter tab backspace escape up left space") {
			if now.Prefix.Is(stroke(t, text)) {
				continue // which goes to it pressed twice
			}
			if ms := pressed(t, c, text); len(ms) != 1 || ms[0].Type() != wire.TypeInput {
				t.Fatalf("seed %d: %s goes to no program but does %v", seed, text, ms)
			}
		}
		by := func(what string, at config.Place, cmd config.Command, pass func() bool) {
			t.Helper()
			for _, k := range now.Keys[at][cmd] {
				if k.InBytes(config.KeysLegacy) != "" || at == config.OverList && k.Types() {
					continue
				}
				if c.echo = (echo{}); at == config.AfterPrefix {
					pressed(t, c, now.Prefix.String())
				}
				pressed(t, c, k.String())
				if pass() {
					return
				}
			}
			t.Fatalf("seed %d: no key %s, of %v", seed, what, now.Keys[at][cmd])
		}
		by("opens the list", config.AfterPrefix, config.CommandKeys, func() bool { return c.list != nil && c.list.sheet != nil })
		at0 := c.list.view.Selected // the first command
		by("goes down it", config.OverList, config.CommandLineDown, func() bool { return c.list.view.Selected == at0+1 })
		by("changes a row", config.OverList, config.CommandListChange, func() bool { return c.list.menu != nil })
		by("leaves the menu", config.OverList, config.CommandListLeave, func() bool { return c.list != nil && c.list.sheet != nil })
		by("leaves the list", config.OverList, config.CommandListLeave, func() bool { return c.list == nil })
	}
	if saved < 12 {
		t.Errorf("%d changes were saved, too few to tell", saved)
	}
}

// The settings are read again as the window gets the focus and the file is another than the one that was read, and at no
// other time: not where it is the same; over a menu or a text typed as that is left; and one that is refused is told of once
func TestAnotherSettingsFileIsReadWithTheFocus(t *testing.T) {
	cfg := set(t, "panes.step = 3\n")
	c, _ := windowed(cfg, 0)
	focus := func(on bool) { c.event(terminal.Event{Type: terminal.EventFocus, Focused: on}); served(c) }
	write := func(step string) {
		data, _ := os.ReadFile(cfg.File)
		os.WriteFile(cfg.File, []byte(strings.Replace(string(data), "step = ", "step = "+step+" # ", 1)), 0o600)
	}
	focus(false)
	if focus(true); c.message != "" {
		t.Errorf("with the same file it says %q", c.message)
	}
	write("7")
	if served(c); c.cfg.Panes.Step != 3 {
		t.Error("it is read with no focus come")
	}
	focus(false)
	if c.cfg.Panes.Step != 3 {
		t.Error("it is read as the focus goes")
	}
	if focus(true); c.cfg.Panes.Step != 7 || c.message != "settings read" {
		t.Errorf("with another file the step is %d, and it says %q", c.cfg.Panes.Step, c.message)
	}
	c.message = ""
	write("\"no\"")
	focus(false)
	if focus(true); c.cfg.Panes.Step != 7 || !strings.HasPrefix(c.message, "settings refused, line ") {
		t.Errorf("with one that is refused the step is %d, and it says %q", c.cfg.Panes.Step, c.message)
	}
	c.message = ""
	focus(false)
	if focus(true); c.message != "" {
		t.Errorf("once more it says %q", c.message)
	}
	write("9")
	pressed(t, c, "ctrl_b ? f2")
	focus(false)
	if focus(true); c.cfg.Panes.Step != 7 || c.list.menu == nil {
		t.Error("it is read under a menu")
	}
	if pressed(t, c, "escape"); c.cfg.Panes.Step != 9 || c.list == nil || c.list.sheet == nil || c.message != "settings read" {
		t.Errorf("with the menu left the step is %d, and it says %q", c.cfg.Panes.Step, c.message)
	}
	write("8")
	focus(false)
	if focus(true); c.cfg.Panes.Step != 8 || c.list == nil || c.list.sheet == nil {
		t.Errorf("over the list of the keys the step is %d", c.cfg.Panes.Step)
	}
	write("6")
	pressed(t, c, "escape ctrl_b /")
	focus(false)
	focus(true)
	if pressed(t, c, "a"); c.cfg.Panes.Step != 8 || c.typing == nil {
		t.Errorf("under a text that is typed the step is %d", c.cfg.Panes.Step)
	}
	if pressed(t, c, "ctrl_u enter"); c.cfg.Panes.Step != 6 || c.typing != nil || c.message != "settings read" {
		t.Errorf("with that typed the step is %d, and it says %q", c.cfg.Panes.Step, c.message)
	}
}

// The right button opens the menu of a row where it is pressed, and a press beside a menu goes back to the list
func TestThePointerChangesAKey(t *testing.T) {
	c, _ := windowed(unthemed(), 0)
	pressed(t, c, "ctrl_b ? s p l i t")
	at := func(l *view.List, i int) int {
		for y := range 25 {
			if k, _ := l.At(20, y); k == i {
				return y
			}
		}
		t.Fatalf("%d is in no row", i)
		return 0
	}
	y := at(&c.list.view, 1)
	for _, act := range []terminal.MouseAction{goesDown, goesUp} {
		c.event(pointer(20, y, terminal.MouseBtnRight, act, 0))
		served(c)
	}
	if got := menued(c); !strings.HasPrefix(got, "pane.split_down: [Run] ") || c.list.view.Opens != [2]int{20, y} {
		t.Errorf("pressed on the second row it has %s at %v", got, c.list.view.Opens)
	}
	for _, act := range []terminal.MouseAction{goesDown, goesUp} {
		c.event(pointer(2, 2, terminal.MouseBtnLeft, act, 0))
		served(c)
	}
	if sheeted(c) != "pane.split_right [pane.split_down]" {
		t.Errorf("a press beside the menu leaves %s", sheeted(c))
	}
}
