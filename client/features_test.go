package client

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// opened are settings by which the keys are opened by one alone, and off those with features turned off
const opened = "[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\n"

func off(names string) string {
	text := opened + "[features]\n"
	for _, name := range strings.Fields(names) {
		text += name + " = false\n"
	}
	return text
}

// With all of it off alterm is a plain terminal: what was the prefix goes to the program, and each key that is no command's
// any more; one key opens the list of those there are, by which each is run; and no command is there that needs what is off,
// whoever asks
func TestAPlainTerminalIsWhatIsLeft(t *testing.T) {
	c, d := windowed(set(t, off("groups tabs panes strip sessions")), 0)
	served(c)
	for _, k := range strings.Fields("ctrl_b c ctrl_b ctrl_b ? ctrl_shift_t ctrl_tab % x") {
		if ms := pressed(t, c, k); len(ms) != 1 || ms[0].Type() != wire.TypeInput || c.list != nil || c.leading {
			t.Errorf("%s goes to no program, but does %v", k, ms)
		}
	}
	if !c.frame.Bare || c.focus.pane.Place.H != d.h {
		t.Errorf("the strip has a row: the program has %d of %d", c.focus.pane.Place.H, d.h)
	}
	if pressed(t, c, "f1"); c.list == nil || c.list.sheet == nil {
		t.Fatal("no key opens the list of the keys")
	}
	for _, r := range c.list.sheet.rows {
		if table, _, _ := strings.Cut(r.Name, "."); slices.Contains([]string{"group", "tab", "show", "layout", "send", "pin", "keys"}, table) {
			t.Errorf("%s is shown", r.Name)
		}
		if slices.ContainsFunc(r.Keys, func(k config.Stroke) bool { return k.Led || k.At == config.AfterPrefix }) {
			t.Errorf("%s has a key behind the prefix: %v", r.Name, r.Keys)
		}
	}
	if says := c.list.view.Sheet.Notes; says != "ctrl_b, and the keys behind it, go to the program: groups, tabs and panes are off." {
		t.Errorf("it says %q", says)
	}
	if ms := pressed(t, c, "r e l o a d enter"); c.message != "settings read" || len(ms) > 0 {
		t.Errorf("a command with no key left is not run from there: %q, %v", c.message, ms)
	}
	c.menuOf(c.focus)
	if got := menued(c); got != "sh: (Copy) [Paste] Select_by_keys Search | Send_Ctrl+C Respawn Kill" {
		t.Errorf("the pane's menu has %s", got)
	}
	c.list = nil
	if c.opensMenu(target{group: c.group}, c.focus, ofGroup, [2]int{}); c.list != nil {
		t.Errorf("the group's menu has %s", menued(c))
	}
	for name, says := range map[string]string{"tab.new": "tabs are off", "group.new": "groups are off", "pane.split_right": "panes are off", "alterm.detach": "sessions are off", "alterm.list": "groups, tabs and panes are off"} {
		cmd := config.Command(0)
		for cmd.String() != name {
			cmd++
		}
		c.message = ""
		if c.command(c.focus, cmd); c.message != says || c.done || c.list != nil || c.typing != nil || len(served(c)) > 0 {
			t.Errorf("%s is done, or says %q", name, c.message)
		}
	}
}

// With one feature off the rest is as it was: the prefix leads it, the menus and the list have it, and the strip shows
// nothing of what is off, nor what parted that from the next
func TestWhatIsOnGoesOnWithoutTheRest(t *testing.T) {
	const strip = "\n[strip]\nleft = [{ text = \" {group}\" }, { text = \" | \" }, { text = \"here\" }, { text = \" | \" }]\n"
	for _, of := range []struct{ off, menu, tabs, left, title string }{
		{"", "sh: (Copy) [Paste] Select_by_keys Search | Split_right Split_down (Zoom) (Swap_with>) Move_to> (Pin_at>) | Send_Ctrl+C Respawn Kill", " 1 ", " main| | |here| | ", "groups, tabs and panes"},
		{"groups", "sh: (Copy) [Paste] Select_by_keys Search | Split_right Split_down (Zoom) (Swap_with>) Move_to> (Pin_at>) | Send_Ctrl+C Respawn Kill", " 1 ", "here| | ", "tabs and panes"},
		{"tabs", "sh: (Copy) [Paste] Select_by_keys Search | Split_right Split_down (Zoom) (Swap_with>) Move_to> (Pin_at>) | Send_Ctrl+C Respawn Kill", "", " main| | |here| | ", "groups and panes"},
		{"panes", "sh: (Copy) [Paste] Select_by_keys Search | (Pin_at>) | Send_Ctrl+C Respawn Kill", " 1 ", " main| | |here| | ", "groups, tabs and panes"},
		{"groups tabs", "sh: (Copy) [Paste] Select_by_keys Search | Split_right Split_down (Zoom) (Swap_with>) (Pin_at>) | Send_Ctrl+C Respawn Kill", "", "here| | ", "panes"},
	} {
		c, _ := windowed(set(t, off(of.off)+strip), 0)
		served(c)
		var left, tabs []string
		for _, p := range c.frame.Left {
			left = append(left, p.Text)
		}
		for _, p := range c.frame.Tabs {
			tabs = append(tabs, p.Text)
		}
		if got := strings.Join(left, "|"); got != of.left || strings.Join(tabs, "|") != of.tabs {
			t.Errorf("with %q off the strip has %q and the tabs %q, want %q and %q", of.off, got, tabs, of.left, of.tabs)
		}
		if pressed(t, c, "ctrl_b s"); c.list == nil || c.list.view.Title != of.title || len(c.list.to) != 3-len(strings.Fields(strings.ReplaceAll(of.off, "panes", ""))) {
			t.Errorf("with %q off the list has %+v", of.off, c.list)
		}
		pressed(t, c, "escape")
		c.menuOf(c.focus)
		if got := menued(c); got != of.menu {
			t.Errorf("with %q off the menu has\n%s\nwant\n%s", of.off, got, of.menu)
		}
	}
}

// Panes, or tabs, that there are more than one of as that is turned off stay, with the keys that go through them and none
// that makes another, until one is left: then those are the program's too
func TestWhatThereIsMoreOfStaysUntilOneIsLeft(t *testing.T) {
	cfg := set(t, menuKeys+"[keys.alterm]\nkeys = [\"prefix ?\", \"f5\"]\n")
	o := ofPanes(t, cfg, 80, 24, "alt_r")
	was := func() string { return o.hub.String() }
	if was() != "main: =(1|4*)" {
		t.Fatal(was())
	}
	next := o.cfg
	next.Keys, next.Prefix, next.Off = o.given, o.leads, config.FeatureGroups|config.FeatureTabs|config.FeaturePanes
	o.use(next)
	do := func(keys string) {
		t.Helper()
		for _, k := range strings.Fields(keys) {
			o.event(stroke(t, k))
			o.hub.answers(o.client)
		}
	}
	if do("alt_h"); was() != "main: =(1*|4)" {
		t.Errorf("with two panes left the key of one goes to neither: %s", was())
	}
	if do("alt_r alt_d f1"); was() != "main: =(1*|4)" {
		t.Errorf("it makes another: %s", was())
	}
	if do("ctrl_b z ctrl_b z"); o.cfg.Prefix == (config.Chord{}) || was() != "main: =(1*|4)" {
		t.Errorf("the prefix leads to none: %s", was())
	}
	if do("ctrl_b x"); was() != "main: =4*" {
		t.Errorf("one is not ended: %s", was())
	}
	if n := len(o.hub.typed); o.cfg.Prefix != (config.Chord{}) || o.remains != 0 {
		t.Errorf("with one left the prefix is alterm's, %d", n)
	}
	if do("alt_h ctrl_b x"); was() != "main: =4*" || o.leading {
		t.Errorf("with one left a key of theirs is no program's: %s", was())
	}

	// what the server tells between two taps of a modifier has them be two still
	o = ofPanes(t, set(t, "keys.nested = true\n[keys.pane]\nsplit_right = \"ctrl_ctrl\"\n"), 80, 24, "")
	for range 2 {
		for _, act := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease} {
			o.event(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyLeftCtrl, Action: act})
			o.handle(arrives(o.hub.tells(0)))
		}
	}
	if o.hub.answers(o.client); was() != "main: =(1|4*)" {
		t.Errorf("Ctrl tapped twice does nothing: %s", was())
	}

	// a client of no groups ends with its own, whatever others there are, and goes to no pane of theirs
	o = ofPanes(t, set(t, "features.groups = false\n[keys.pin]\npane_1 = \"prefix 1\"\n"), 80, 24, "")
	other := o.hub.number()
	o.hub.open(other, wire.Place{Name: "other"})
	o.hub.pins[0] = other
	o.handle(arrives(o.hub.tells(0)))
	if do("ctrl_b 1"); o.message != "the pane pinned at 1 is in another window" || o.groupOf(o.group).Name != "main" {
		t.Errorf("it goes to another's pane, or says %q", o.message)
	}
	if do("ctrl_b s"); len(o.list.to) != 2 {
		t.Errorf("it lists %v, of which only its own is", o.list.to)
	}
	if do("escape ctrl_b x"); !o.done || len(o.hub.groups) != 1 {
		t.Errorf("its last pane ended, it goes on in %s", was())
	}
}

// A feature is turned off and on by enter on its row, or by the key that changes one, and never by enter as the list opens or
// as something is looked for; it counts at once, is in the file, and undone as a key is
func TestAFeatureIsTurnedOffOverTheKeys(t *testing.T) {
	line := func(c *client, name string) string { return lineOfKey(t, c, "features", name) }
	for _, k := range []struct{ keys, name, line, says, chosen string }{
		{"f1", "sessions", "sessions = true", "", "keys.prefix"},
		{"f1 up up enter", "strip", "strip = false", "the strip is off", "features.strip"},
		{"f1 up up enter enter", "strip", "strip = true", "the strip is on", "features.strip"},
		{"f1 up up f2", "strip", "strip = false", "the strip is off", "features.strip"},
		{"f1 home enter", "groups", "groups = false", "groups are off", "features.groups"},
		{"f1 home down enter", "tabs", "tabs = false", "tabs are off", "features.tabs"},
		{"f1 t a b s", "tabs", "tabs = true", "", "group.new"},
		{"f1 f e a t u r e s", "tabs", "tabs = true", "", "features.groups"},
		{"f1 m o r e space t h a n space p a n e enter", "panes", "panes = false", "panes are off", "features.panes"},
		{"f1 home enter down enter down enter", "panes", "panes = false", "panes are off", "features.panes"},
		{"f1 home down enter down down down down f2 up enter", "tabs", "tabs = true", "undone", "keys.prefix"},
	} {
		c, _ := windowed(set(t, opened+"[features]\ngroups = true\ntabs = true\npanes = true\nstrip = true\nsessions = true\n"), 0)
		served(c)
		for _, key := range strings.Fields(k.keys) {
			c.echo = echo{}
			if ms := pressed(t, c, key); len(ms) > 0 && ms[0].Type() != wire.TypeResize {
				t.Errorf("%s: %s has the server sent %v", k.keys, key, ms)
			}
		}
		if c.list == nil || c.list.sheet == nil || line(c, k.name) != k.line || c.message != k.says || c.list.sheet.rows[c.list.view.Selected].Name != k.chosen {
			t.Errorf("%s: the file has %s, it says %q, and is at %s", k.keys, line(c, k.name), c.message, sheeted(c))
		}
	}

	c, _ := windowed(set(t, opened), 0) // of a file that says nothing of them, by the pointer
	served(c)
	pressed(t, c, "f1 home")
	for y := range 25 {
		if i, _ := c.list.view.At(20, y); i == 1 {
			for range 2 {
				c.event(pointer(20, y, terminal.MouseBtnLeft, goesDown, 0))
				c.event(pointer(20, y, terminal.MouseBtnLeft, goesUp, 0))
			}
			break
		}
	}
	if c.cfg.Off != config.FeatureTabs || line(c, "tabs") != "tabs = false" {
		t.Errorf("pressed twice it is %q that is off, and the file has %q", c.cfg.Off, line(c, "tabs"))
	}
}

// Sessions are the server's, which has read the file: a menu says so, and has it start again if the user wants that, once,
// whatever is pressed. Nothing else does: no key, no script and no program has a name for it.
func TestTheServerIsRestartedByTheMenuAlone(t *testing.T) {
	const menu = "sessions are off: (this_counts_once_alterm's_server_restarts) (no_program_ends_by_that) | [Restart_the_server_now] Later"
	begin := func(keys string) (*client, chan error, *int) {
		c, _ := windowed(set(t, opened+"[features]\nsessions = true\n"), 0)
		ends, asked := make(chan error), new(int)
		c.restart = func(config.Config) (string, error) { *asked++; return "", <-ends }
		served(c)
		for _, k := range strings.Fields(keys) {
			c.echo = echo{}
			pressed(t, c, k)
		}
		return c, ends, asked
	}
	comes := func(c *client) {
		t.Helper()
		select {
		case err := <-c.restarted:
			c.anew(err)
		case <-time.After(5 * time.Second):
			t.Fatal("nothing comes of it")
		}
	}

	c, ends, asked := begin("f1 up enter")
	if got := menued(c); got != menu || !c.list.view.Items[0].Warns {
		t.Errorf("it has %s", got)
	}
	if c.cfg.Off != 0 || c.unread != config.FeatureSessions || *asked != 0 {
		t.Errorf("before it restarts the client goes by %q off", c.cfg.Off)
	}
	pressed(t, c, "enter")
	if c.message != "the server restarts" || c.list == nil || c.list.sheet == nil || !strings.HasSuffix(c.list.view.Sheet.Foot, "sessions = false, at the server's next start") {
		t.Errorf("it says %q, and %q", c.message, c.list.view.Sheet.Foot)
	}
	c.restarts() // asked for again meanwhile
	ends <- nil
	if comes(c); *asked != 1 || c.restarting || c.message != "the server restarted: sessions are off" || c.cfg.Off != config.FeatureSessions || c.unread != 0 {
		t.Errorf("asked %d times, it says %q, with %q off", *asked, c.message, c.cfg.Off)
	}
	if foot := c.list.view.Sheet.Foot; !strings.HasSuffix(foot, "sessions = false") {
		t.Errorf("the row says %q", foot)
	}

	c, ends, _ = begin("f1 up enter enter")
	ends <- errors.New("the server goes on as it was: another alterm is taking the server's place")
	if comes(c); c.message != "the server goes on as it was: another alterm is taking the server's place" || c.cfg.Off != 0 || c.unread == 0 {
		t.Errorf("where it does not restart it says %q, with %q off", c.message, c.cfg.Off)
	}

	c, _, asked = begin("f1 up enter down enter")
	if *asked != 0 || c.message != "sessions are off at the server's next start" {
		t.Errorf("left for later it says %q, asked %d times", c.message, *asked)
	}
	if pressed(t, c, "enter"); menued(c) != "none" || c.unread != 0 || c.message != "sessions are on" {
		t.Errorf("turned on again, as the server has it, it has %s, and says %q", menued(c), c.message)
	}
	c, _, asked = begin("f1 up enter escape")
	if *asked != 0 || c.list == nil || c.list.sheet == nil {
		t.Errorf("left, the server is asked %d times", *asked)
	}
	c.handle(arrives(&wire.Hello{})) // another restarted it
	if c.cfg.Off != config.FeatureSessions || c.unread != 0 {
		t.Errorf("with the server started anew %q is off", c.cfg.Off)
	}

	c, _, asked = begin("f1 up enter") // what a paste, or a program's title, has is no key of the menu's
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "\r\n\r"})
	c.handle(&wire.Title{Session: 1, Text: "\r\n\r"})
	if served(c); *asked != 0 || menued(c) != menu {
		t.Errorf("a paste restarts it: %s", menued(c))
	}
}
