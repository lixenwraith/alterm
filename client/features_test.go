package client

import (
	"cmp"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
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
		if table, _, _ := strings.Cut(r.Name, "."); slices.Contains([]string{"group", "tab", "show", "layout", "send", "pin", "keys"}, table) || r.Name == config.PrefixName {
			t.Errorf("%s is shown", r.Name)
		}
		if slices.ContainsFunc(r.Keys, func(k config.Stroke) bool { return k.Led || k.At == config.AfterPrefix }) {
			t.Errorf("%s has a key behind the prefix: %v", r.Name, r.Keys)
		}
	}
	if says := c.list.view.Sheet.Notes; !slices.Equal(says, []string{"To send a program F1, or any key: Enter here, then the key.", "ctrl_b goes to the program, as groups, tabs and panes are off."}) {
		t.Errorf("it says %q", says)
	}
	if ms := beside(pressed(t, c, "r e l o a d enter")); c.message != "settings read" || len(ms) > 0 {
		t.Errorf("a command with no key left is not run from there: %q, %v", c.message, ms)
	}
	c.menuOf(c.focus)
	if got := menued(c); got != "sh: (Copy) [Paste] Select_with_keys Search | Send_Ctrl+C Restart_with_a_new_shell Close" {
		t.Errorf("the pane's menu has %s", got)
	}
	c.list = nil
	if c.opensMenu(target{group: c.group}, c.focus, ofGroup, [2]int{}); c.list != nil {
		t.Errorf("the group's menu has %s", menued(c))
	}
	for name, says := range map[string]string{"tab.new": "tabs are turned off", "group.new": "groups are turned off", "pane.split_right": "panes are turned off", "alterm.detach": "sessions are turned off", "alterm.list": "groups, tabs and panes are turned off"} {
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
		{"", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down (Fill_the_tab) (Swap_with>) Send_to> (Pin_at>) | Send_Ctrl+C Restart_with_a_new_shell Close", " 1 ", " main| | |here| | ", "groups, tabs and panes"},
		{"groups", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down (Fill_the_tab) (Swap_with>) Send_to> (Pin_at>) | Send_Ctrl+C Restart_with_a_new_shell Close", " 1 ", "here| | ", "tabs and panes"},
		{"tabs", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down (Fill_the_tab) (Swap_with>) Send_to> (Pin_at>) | Send_Ctrl+C Restart_with_a_new_shell Close", "", " main| | |here| | ", "groups and panes"},
		{"panes", "sh: (Copy) [Paste] Select_with_keys Search | (Pin_at>) | Send_Ctrl+C Restart_with_a_new_shell Close", " 1 ", " main| | |here| | ", "groups, tabs and panes"},
		{"groups tabs", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down (Fill_the_tab) (Swap_with>) (Pin_at>) | Send_Ctrl+C Restart_with_a_new_shell Close", "", "here| | ", "panes"},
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
	next.Keys, next.Prefix, next.Off = o.given, o.leads, config.FeatureGroups|config.FeatureTabs|config.FeaturePanes|config.FeaturePassthrough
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
		{"f1", "sessions", "sessions = true", "", "pane.pass"},
		{"f1 up up up enter", "strip", "strip = false", "the strip is off", "features.strip"},
		{"f1 up up up enter enter", "strip", "strip = true", "the strip is on", "features.strip"},
		{"f1 up up up f2", "strip", "strip = false", "the strip is off", "features.strip"},
		{"f1 home enter", "groups", "groups = false", "groups are off", "features.groups"},
		{"f1 home down enter", "tabs", "tabs = false", "tabs are off", "features.tabs"},
		{"f1 t a b s", "tabs", "tabs = true", "", "group.new"},
		{"f1 f e a t u r e s", "tabs", "tabs = true", "", "features.groups"},
		{"f1 m o r e space t h a n space p a n e enter", "panes", "panes = false", "panes are off", "features.panes"},
		{"f1 home enter down enter down enter", "panes", "panes = false", "panes are off", "features.panes"},
		{"f1 home down enter down down down down down down f2 up enter", "tabs", "tabs = true", "the last change is undone", "keys.prefix"},
	} {
		c, _ := windowed(set(t, opened+"[features]\ngroups = true\ntabs = true\npanes = true\nstrip = true\nsessions = true\n"), 0)
		served(c)
		for _, key := range strings.Fields(k.keys) {
			c.echo = echo{}
			if ms := beside(pressed(t, c, key)); len(ms) > 0 && ms[0].Type() != wire.TypeResize {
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
	if c.cfg.Off != config.FeatureTabs|config.FeaturePassthrough || line(c, "tabs") != "tabs = false" {
		t.Errorf("pressed twice it is %q that is off, and the file has %q", c.cfg.Off, line(c, "tabs"))
	}
}

// started is a server of a test's own as far as its settings go: read has it start with a file as that is by then, and
// answers has it answer the Watch among ms, where there is one
type started struct {
	cfg   config.Config
	stamp string
}

func (s *started) read(t *testing.T, path string) {
	t.Helper()
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	s.cfg, s.stamp = cfg, cfg.Stamp()
}

func (s *started) tells(c *client) {
	c.handle(arrives(&wire.Report{Text: s.cfg.Served(s.stamp).String()}))
}

func (s *started) answers(c *client, ms []wire.Message) {
	if len(beside(ms)) < len(ms) {
		s.tells(c)
	}
}

// beside is ms less the Watch of a client that read its settings
func beside(ms []wire.Message) []wire.Message {
	return slices.DeleteFunc(slices.Clone(ms), func(m wire.Message) bool { return m.Type() == wire.TypeWatch })
}

// rewrites has a settings file have a text in the place of another
func rewrites(t *testing.T, path, old, now string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(b), old) {
		t.Fatalf("no %q in the file: %v", old, err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(b), old, now, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Sessions are the server's, which has read the file: a menu says so, and has it start again if the user wants that, once,
// whatever is pressed. Nothing else does: no key, no script and no program has a name for it.
func TestTheServerIsRestartedByTheMenuAlone(t *testing.T) {
	const menu = "sessions are off: (takes_effect_when_alterm's_server_restarts) (your_programs_keep_running) | [Restart_the_server_now] Later"
	begin := func(keys string) (*client, *started, chan error, *int) {
		c, _ := windowed(set(t, opened+"[features]\nsessions = true\n"), 0)
		by, ends, asked := new(started), make(chan error), new(int)
		by.read(t, c.cfg.File)
		c.restart = func(config.Config) (string, error) { *asked++; return "", <-ends }
		served(c)
		by.tells(c)
		for _, k := range strings.Fields(keys) {
			c.echo = echo{}
			by.answers(c, pressed(t, c, k))
		}
		return c, by, ends, asked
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

	c, by, ends, asked := begin("f1 up up enter")
	if got := menued(c); got != menu || !c.list.view.Items[0].Warns {
		t.Errorf("it has %s", got)
	}
	if !c.cfg.Off.Usual() || c.unread != config.FeatureSessions || *asked != 0 {
		t.Errorf("before it restarts the client goes by %q off", c.cfg.Off)
	}
	pressed(t, c, "enter")
	if c.message != "restarting the server \u2026" || c.list == nil || c.list.sheet == nil || !strings.HasSuffix(c.list.view.Sheet.Foot, "sessions = false, after the server restarts") {
		t.Errorf("it says %q, and %q", c.message, c.list.view.Sheet.Foot)
	}
	c.restarts() // asked for again meanwhile
	ends <- nil
	comes(c)
	by.read(t, c.cfg.File)
	if by.answers(c, said(c)); *asked != 1 || c.restarting || c.message != "the server has restarted: sessions are off" || c.cfg.Off != config.FeatureSessions|config.FeaturePassthrough || c.unread != 0 {
		t.Errorf("asked %d times, it says %q, with %q off", *asked, c.message, c.cfg.Off)
	}
	if foot := c.list.view.Sheet.Foot; !strings.HasSuffix(foot, "sessions = false") {
		t.Errorf("the row says %q", foot)
	}

	c, _, ends, _ = begin("f1 up up enter enter")
	ends <- errors.New("not updated: another alterm is taking the server's place")
	if comes(c); c.message != "not updated: another alterm is taking the server's place" || !c.cfg.Off.Usual() || c.unread == 0 {
		t.Errorf("where it does not restart it says %q, with %q off", c.message, c.cfg.Off)
	}

	c, _, _, asked = begin("f1 up up enter down enter")
	if *asked != 0 || c.message != "sessions will be off after the server restarts" {
		t.Errorf("left for later it says %q, asked %d times", c.message, *asked)
	}
	if pressed(t, c, "enter"); menued(c) != "none" || c.unread != 0 || c.message != "sessions are on" {
		t.Errorf("turned on again, as the server has it, it has %s, and says %q", menued(c), c.message)
	}
	c, by, _, asked = begin("f1 up up enter escape")
	if *asked != 0 || c.list == nil || c.list.sheet == nil {
		t.Errorf("left, the server is asked %d times", *asked)
	}
	c.handle(arrives(&wire.Hello{})) // another restarted it
	by.read(t, c.cfg.File)
	if by.answers(c, said(c)); c.cfg.Off != config.FeatureSessions|config.FeaturePassthrough || c.unread != 0 {
		t.Errorf("with the server started anew %q is off", c.cfg.Off)
	}

	c, _, _, asked = begin("f1 up up enter") // what a paste, or a program's title, has is no key of the menu's
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "\r\n\r"})
	c.handle(&wire.Title{Session: 1, Text: "\r\n\r"})
	if served(c); *asked != 0 || menued(c) != menu {
		t.Errorf("a paste restarts it: %s", menued(c))
	}
}

// Whether programs go on with no window is as the server read it, whatever this window's own file has: as it starts the strip
// names what the server has not read yet, or the other file that it read, and says so where that is to be changed here
func TestSessionsAreAsTheServerReadThem(t *testing.T) {
	for _, of := range []struct {
		name, was, is string // of sessions, in the file the server read and as this window's has it
		other         bool   // those are two
		says, foot    string
	}{
		{"the same", "true", "true", false, "", "sessions = true"},
		{"another by now", "true", "false", false, "the server has not read these yet: features.sessions; it does when it restarts", "sessions = false, after the server restarts"},
		{"and the other way", "false", "true", false, "the server has not read these yet: features.sessions; it does when it restarts", "sessions = true, after the server restarts"},
		{"another file", "true", "false", true, "the server reads another settings file: ", "sessions = false, but the server reads another settings file"},
		{"another that has the same", "true", "true", true, "the server reads another settings file: ", "sessions = true"},
		{"no file", "", "false", true, "the server reads no settings file", "sessions = false, but the server reads another settings file"},
	} {
		cfg := set(t, opened+"[features]\nsessions = "+cmp.Or(of.was, "true")+"\n")
		by := new(started)
		if by.read(t, cfg.File); of.was == "" {
			os.Remove(by.cfg.File)
		}
		if of.other {
			cfg = set(t, opened+"[features]\nsessions = "+of.is+"\n")
		} else if of.was != of.is {
			rewrites(t, cfg.File, "sessions = "+of.was, "sessions = "+of.is)
			cfg, _ = config.Load(cfg.File)
		}
		c, _ := windowed(cfg, 0)
		served(c)
		by.tells(c)
		says := strings.TrimSuffix(c.message, by.cfg.File)
		pressed(t, c, "f1 up up")
		if foot := c.list.view.Sheet.Foot; says != of.says || !strings.HasSuffix(foot, of.foot) {
			t.Errorf("%s: it says %q, and of the row %q", of.name, says, foot)
		}
		if on := c.cfg.Off&config.FeatureSessions == 0; on != (of.was != "false") {
			t.Errorf("%s: sessions are on %v", of.name, on)
		}
		c.echo = echo{}
		pressed(t, c, "enter")
		if turned := "sessions are off in this file; the server reads another settings file: " + by.cfg.File; of.other && of.is == "true" && (menued(c) != "none" || c.message != turned) {
			t.Errorf("%s: turned the other way it has %s, and says %q", of.name, menued(c), c.message)
		}
	}
}

// Behind the key for that, or the list's own row for it, which is the one that the list opens at, the next key is the
// program's, whatever it is here, and the one after it alterm's again; a modifier goes with the key it is held for, and what
// is typed for alterm by then is left
func TestTheNextKeyIsTheProgramsWhateverItIsHere(t *testing.T) {
	const more = opened + "[keys.tab]\nnew = [\"prefix c\", \"ctrl_shift_t\"]\n[keys.pane]\nsplit_right = \"ctrl_ctrl\"\n"
	begin := func(modes core.Mode) *client {
		c, _ := windowed(set(t, more), modes)
		served(c)
		return c
	}
	for _, k := range []struct{ first, key, prompt string }{
		{"ctrl_b i", "f1", nextPasses}, {"f1 enter", "f1", nextPasses}, {"ctrl_b i", "ctrl_b", nextPasses}, {"ctrl_b i", "ctrl_shift_t", nextPasses}, {"ctrl_b i", "escape", nextPasses}, {"ctrl_b i", "x", nextPasses},
		{"ctrl_b [ ctrl_b i", "f1", nextPasses}, {"ctrl_b / a ctrl_b i", "enter", nextPasses}, {"ctrl_b [ / a ctrl_b i", "enter", nextPasses}, {"ctrl_b , a ctrl_b i", "f1", nextPasses},
	} {
		c := begin(0)
		for _, first := range strings.Fields(k.first) {
			pressed(t, c, first)
		}
		if !c.passing || c.message != k.prompt || c.list != nil {
			t.Errorf("behind %s it says %q", k.first, c.message)
		}
		c.event(keyOf(terminal.KeyLeftShift, 0))
		want := stroke(t, k.key)
		ms := slices.DeleteFunc(pressed(t, c, k.key), func(m wire.Message) bool {
			return m.Type() != wire.TypeInput || terminal.LoneKey(m.(*wire.Input).Event.Key)
		})
		if len(ms) != 1 || ms[0].(*wire.Input).Event.Key != want.Key || ms[0].(*wire.Input).Event.Rune != want.Rune || ms[0].(*wire.Input).Event.Modifiers != want.Modifiers {
			t.Errorf("behind %s the program is given %v by %s", k.first, ms, k.key)
		}
		if c.passing || c.message != "" || c.list != nil || c.leading || c.focus.mode != nil || c.typing != nil {
			t.Errorf("behind %s and %s it says %q, a text typed %v", k.first, k.key, c.message, c.typing != nil)
		}
		if c.echo = (echo{}); k.key == "f1" {
			if pressed(t, c, "f1"); c.list == nil {
				t.Errorf("behind %s the second %s is the program's as well", k.first, k.key)
			}
		}
	}

	// the key that asked for it is not the one, as long as it is held
	c := begin(0)
	if ms := pressed(t, c, "ctrl_b i i i"); len(ms) > 0 || !c.passing {
		t.Errorf("held, it is given to the program itself: %v", ms)
	}
	if pressed(t, c, "f1"); c.list != nil {
		t.Error("and the next is none any more")
	}

	// a key that asks for it with no prefix is the program's once it is pressed again, however soon and with no release told
	c, _ = windowed(set(t, opened+"[keys.pane]\npass = \"ctrl_v\"\n"), 0)
	served(c)
	for range 2 {
		if ms := pressed(t, c, "ctrl_v ctrl_v"); len(ms) != 1 || ms[0].Type() != wire.TypeInput || ms[0].(*wire.Input).Event.Rune != 'v' || c.passing {
			t.Errorf("a key of its own pressed twice has the program given %v, and waits for the next: %v", ms, c.passing)
		}
	}

	// over a menu that the pointer opened meanwhile the keys are that one's, and the next one behind it is the program's
	c = begin(0)
	pressed(t, c, "ctrl_b i")
	c.menuOf(c.focus)
	if pressed(t, c, "escape"); c.list != nil || !c.passing {
		t.Errorf("over a menu a key goes to the program: %s", menued(c))
	}
	if ms := pressed(t, c, "f1"); c.list != nil || len(ms) != 1 {
		t.Errorf("behind it F1 does %v", ms)
	}

	// a modifier tapped twice is one, which the program saw go down and up
	c = begin(0)
	pressed(t, c, "ctrl_b i")
	taps := func() (ms []wire.Message) {
		for range 2 {
			for _, act := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease} {
				ev := keyOf(terminal.KeyLeftCtrl, 0)
				ev.Action = act
				c.event(ev)
				ms = append(ms, served(c)...)
			}
		}
		return ms
	}
	if ms := taps(); c.passing || slices.ContainsFunc(ms, func(m wire.Message) bool { return m.Type() == wire.TypeAttach }) {
		t.Errorf("Ctrl tapped twice opens a pane still: %v", ms)
	}
	if ms := taps(); !slices.ContainsFunc(ms, func(m wire.Message) bool { return m.Type() == wire.TypeAttach }) {
		t.Errorf("and once more it opens none: %v", ms)
	}

	// a paste is the program's as it is, and nothing waits behind it
	c = begin(0)
	pressed(t, c, "ctrl_b i")
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "a"})
	if served(c); c.passing {
		t.Error("behind a paste the next key is the program's yet")
	}
}

// With passthrough on each key pressed alone goes to the program, a modifier tapped twice too, and those behind the prefix
// are as they were; the keys window shows none of them, says how a program gets a key, and warns who gives a command one
func TestKeysWithNoPrefixPassThrough(t *testing.T) {
	const keys = "[keys.tab]\nnew = [\"prefix c\", \"ctrl_shift_t\"]\n[keys.alterm]\nkeys = [\"prefix ?\", \"f1\"]\ncursor_find = \"ctrl_ctrl\"\n"
	c, _ := windowed(set(t, keys), 0)
	served(c)
	if pressed(t, c, "f1"); !slices.Equal(c.list.view.Sheet.Notes, []string{"To send a program F1, or any key: ctrl_b i, then the key.", "ctrl_b c means: press ctrl_b, let go, then c. In the settings: \"prefix c\"."}) {
		t.Errorf("it says %q", c.list.view.Sheet.Notes)
	}
	if c.list.sheet.rows[c.list.view.Selected].Name != "pane.pass" || c.tapped == 0 {
		t.Errorf("it opens at %s", sheeted(c))
	}
	if pressed(t, c, "up enter"); c.message != "passthrough is on" || lineOfKey(t, c, "features", "passthrough") == "passthrough = false" {
		t.Errorf("it says %q", c.message)
	}
	if c.list.view.Sheet.Notes[0] != "To send a program a key that alterm uses: ctrl_b i, then the key." || c.tapped != 0 {
		t.Errorf("it says %q", c.list.view.Sheet.Notes)
	}
	for _, r := range c.list.sheet.rows {
		if place, _ := c.cfg.PlaceOf(r.Name); place == config.AfterPrefix && slices.ContainsFunc(r.Keys, func(k config.Stroke) bool { return !k.Led }) {
			t.Errorf("%s has %v still", r.Name, r.Keys)
		}
	}
	pressed(t, c, "t a b . n e w f2 down enter alt_x")
	if got := menued(c); !strings.HasPrefix(got, "alt_x for tab.new: (it_works_once_passthrough_is_off) ") {
		t.Errorf("a key pressed alone given there has %s", got)
	}
	pressed(t, c, "escape escape escape")
	for _, k := range []string{"f1", "ctrl_shift_t"} {
		if ms := pressed(t, c, k); len(ms) != 1 || ms[0].Type() != wire.TypeInput || c.list != nil {
			t.Errorf("%s goes to no program but does %v", k, ms)
		}
	}
	if ms := pressed(t, c, "ctrl_b c"); len(ms) != 1 || ms[0].Type() != wire.TypeAttach {
		t.Errorf("behind the prefix c does %v", ms)
	}
}

// Over the first start stands how alterm is controlled, by the keys there are, until a key, a paste or a press of the pointer:
// a key does what it does ever, the program's too, and a modifier alone, a move and what the server tells leave it there
func TestTheFirstStartSaysHowAltermIsControlled(t *testing.T) {
	begin := func(text string) *client {
		c, _ := windowed(set(t, text), 0)
		c.welcomes()
		served(c)
		return c
	}
	c := begin(opened)
	if want := []string{"Most commands take two keys, one after the other: the prefix, then a key.", "The prefix is ctrl_b", "All keys: press ctrl_b, let go, then press ?"}; c.list == nil || c.list.view.Title != "alterm" || !slices.Equal(c.list.view.Lines, want) {
		t.Errorf("it says %+v", c.list)
	}
	c.event(keyOf(terminal.KeyLeftShift, 0))
	c.event(pointer(3, 3, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
	c.handle(arrives(ofTabs(0, 0, 1)))
	if served(c); c.list == nil {
		t.Error("nothing was pressed, and it is gone")
	}
	if ms := pressed(t, c, "x"); c.list != nil || len(ms) != 1 || ms[0].Type() != wire.TypeInput {
		t.Errorf("a key that leaves it does %v", ms)
	}
	if c = begin(opened); len(pressed(t, c, "ctrl_b")) > 0 || !c.leading || c.list != nil {
		t.Error("the prefix that leaves it does not lead")
	}
	if pressed(t, c, "?"); c.list == nil || c.list.sheet == nil {
		t.Error("and what it says does not open the list of the keys")
	}
	c = begin(opened)
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "a"})
	if ms := served(c); c.list != nil || len(ms) != 1 {
		t.Errorf("a paste does %v", ms)
	}
	c = begin(opened)
	if c.event(pointer(3, 3, terminal.MouseBtnLeft, goesDown, 0)); c.list != nil {
		t.Error("a press of the pointer leaves it there")
	}
	if c = begin(off("groups tabs panes")); c.list == nil || !slices.Equal(c.list.view.Lines, []string{"All keys: press F1"}) {
		t.Errorf("with no prefix it says %+v", c.list)
	}
}
