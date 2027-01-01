package client

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// menued is the menu that c shows: its title and its lines, the one chosen in brackets, one that does nothing in parentheses
// and one that opens another with a >
func menued(c *client) string {
	if c.list == nil || c.list.menu == nil {
		return "none"
	}
	says := c.list.view.Title + ":"
	for i, it := range c.list.view.Items {
		if it.Says == "" {
			says += " |"
			continue
		}
		s := strings.ReplaceAll(it.Says, " ", "_") + map[bool]string{true: ">"}[it.More]
		switch {
		case i == c.list.view.Selected:
			s = "[" + s + "]"
		case it.Off:
			s = "(" + s + ")"
		}
		says += " " + s
	}
	return says
}

const menuKeys = "keys.nested = true\n[keys.pane]\nsplit_right = \"alt_r\"\nsplit_down = \"alt_d\"\nmenu = [\"prefix >\", \"f2\"]\nfill = \"prefix z\"\nclose = \"prefix x\"\n" +
	"focus_left = \"alt_h\"\n[keys.layout]\nswap_left = \"prefix H\"\nswap_right = \"alt_k\"\n[keys.tab]\nnew = \"f1\"\n[keys.pin]\ntoggle = \"prefix M\"\npane_1 = \"prefix 1\"\npane_2 = \"prefix 2\"\npane_10 = \"f3\"\n"

// The menu of a pane has what can be done with it as it is, is gone through past what does nothing, opens others in its
// place, and runs what is chosen by enter or by the key that has it anywhere, with no prefix
func TestTheMenuOfAPane(t *testing.T) {
	const whole = "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down (Fill_the_tab) (Swap_with>) Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close"
	const two = "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down Fill_the_tab Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close"
	cfg := set(t, menuKeys)
	for _, c := range []struct{ keys, menu, tree string }{
		{"f2", whole, "main: =1*"},
		{"alt_r ctrl_b >", two, "main: =(1|4*)"},
		{"alt_r f2 up", strings.NewReplacer("[Paste]", "Paste", "Close", "[Close]").Replace(two), "main: =(1|4*)"},
		{"alt_r f2 up up down down", two, "main: =(1|4*)"},
		{"f2 f2", "none", "main: =1*"}, {"f2 escape", "none", "main: =1*"}, {"f2 v", whole, "main: =1*"}, {"f2 s", "none", "main: =1*"}, // which opens a list
		{"f2 z", whole, "main: =1*"}, // which does nothing with one
		{"alt_r f2 z", "none", "main: =(1|4*)!"},
		{"alt_r f2 z f2 z", "none", "main: =(1|4*)"},
		{"alt_r f2 x", "none", "main: =1*"},
		{"alt_r f2 H", "none", "main: =(4*|1)"}, // of the menu that this opens
		{"alt_r f2 alt_k", "none", "main: =(4*|1)"},
		{"alt_r f2 down down down down down down enter", "Swap with: [Left] Right (Up) (Down)", "main: =(1|4*)"},
		{"alt_r f2 down down down down down down enter down down", "Swap with: [Left] Right (Up) (Down)", "main: =(1|4*)"},
		{"alt_r f2 down down down down down down enter enter", "none", "main: =(4*|1)"},
		{"alt_r f2 down down down down down down enter escape", strings.NewReplacer("[Paste]", "Paste", "Swap_with>", "[Swap_with>]").Replace(two), "main: =(1|4*)"},
		{"alt_r f2 down down down down down down enter escape escape", "none", "main: =(1|4*)"},
		{"alt_r f2 up up up up up enter", "Send to: [New_tab] (Next_tab) (Previous_tab) Group", "main: =(1|4*)"},
		{"alt_r f2 end enter", "none", "main: =1*"}, {"alt_r alt_h f2 page_down page_down enter", "none", "main: =4*"},
		{"f2 f1", whole, "main: =1*"}, // no line of it
	} {
		o := ofPanes(t, cfg, 80, 24, c.keys)
		if got := menued(o.client); got != c.menu || o.hub.String() != c.tree {
			t.Errorf("%s: it has\n%s\nwant\n%s\nand the tree is %s, want %s", c.keys, got, c.menu, o.hub, c.tree)
		}
	}
	o := ofPanes(t, cfg, 80, 24, "alt_r f2 z f2")
	if got := menued(o.client); !strings.Contains(got, " Show_all_panes ") {
		t.Errorf("over a pane that fills its tab it has %s", got)
	}
	var keys []string
	for _, it := range o.list.view.Items {
		if it.Key[1] != "" {
			keys = append(keys, it.Says+"="+it.Key[0]+it.Key[1])
		}
	}
	if want := []string{"Copy=ctrl_b y", "Paste=ctrl_b ]", "Select with keys=ctrl_b [", "Search=ctrl_shift_f", "Split right=alt_r", "Split down=alt_d", "Show all panes=ctrl_b z", "Close=ctrl_b x"}; !slices.Equal(keys, want) {
		t.Errorf("its keys are %q, want %q", keys, want)
	}
}

// A line's key is as the line shows it, behind the prefix or alone, though a list has that key to go through its lines
func TestAMenusKeyIsPressedAsItsLineShowsIt(t *testing.T) {
	cfg := set(t, strings.Replace(menuKeys, "split_down = \"alt_d\"", "split_down = \"prefix j\"\nrespawn = \"prefix alt_r\"", 1)+"[keys.list]\ndown = [\"down\", \"j\", \"alt_r\"]\n")
	for _, c := range []struct {
		keys, tree string
		chosen     int // the line, -1 with the menu left
	}{{"f2", "main: =1*", 1}, {"f2 j", "main: =1*", 2}, {"f2 ctrl_b j", "main: =(1/4*)", -1}, {"f2 ctrl_b ctrl_b j", "main: =1*", 2}, {"f2 ctrl_b escape", "main: =1*", -1}, {"f2 ctrl_b down j", "main: =1*", 3}, {"f2 alt_r", "main: =(1|4*)", -1}} {
		o, chosen := ofPanes(t, cfg, 80, 24, c.keys), -1
		if o.list != nil {
			chosen = o.list.view.Selected
		}
		if chosen != c.chosen || o.hub.String() != c.tree {
			t.Errorf("%s: line %d is chosen and the tree is %s, want %d and %s", c.keys, chosen, o.hub, c.chosen, c.tree)
		}
	}
}

// Whatever a menu names there is, and each of it once
func TestEveryLineOfAMenuDoesSomething(t *testing.T) {
	o := ofPanes(t, set(t, menuKeys), 80, 24, "alt_r")
	for name, items := range map[string][]item{"pane": ofPane, "tab": ofTab, "group": ofGroup} {
		seen := map[config.Command]bool{}
		var each func(items []item)
		each = func(items []item) {
			for _, it := range items {
				switch {
				case it.says == "":
				case it.more != nil:
					each(it.more(o.client, o.focus))
				case it.by == nil && commands[it.does].run == nil, seen[it.does]:
					t.Errorf("the %s's %q does nothing, or what another does", name, it.says)
				default:
					seen[it.does] = true
				}
			}
		}
		each(items)
	}
}

// The right button opens the menu of the pane under the pointer, which gets the focus, of the tab that it is on, and beside
// the tabs of the group; the line under the pointer is chosen as it moves, and run by the button that comes up there, held
// since or pressed anew; one pressed beside it leaves it, the right one for another
func TestThePointerOpensAMenu(t *testing.T) {
	cfg := set(t, "pointer.nested = \"alterm\"\n"+menuKeys)
	acts := map[string]terminal.MouseAction{"down": goesDown, "up": goesUp, "over": terminal.MouseActionMove, "on": goesOn}
	for _, c := range []struct{ acts, menu, tree string }{
		{"right down 50,3", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down Fill_the_tab Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close", "main: 1* =(4|6*)"},
		{"right down 50,3; right up 50,3", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down Fill_the_tab Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close", "main: 1* =(4|6*)"},
		{"right down 50,3; right on 54,11; right up 54,11", "none", "main: 1* =(4|6*)!"},
		{"right down 50,3; right up 50,3; none over 54,11; left down 54,11; left up 54,11", "none", "main: 1* =(4|6*)!"},
		{"right down 50,3; right up 50,3; none over 54,11; none over 54,4", "sh: (Copy) Paste Select_with_keys Search | Split_right Split_down [Fill_the_tab] Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close", "main: 1* =(4|6*)"},
		{"right down 50,3; right up 50,3; left down 54,4; left up 54,4", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down Fill_the_tab Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close", "main: 1* =(4|6*)"},
		{"right down 50,3; right up 50,3; left down 54,12; left up 54,12; left down 54,4; left up 54,4", "none", "main: 1* =(6*|4)"},
		{"right down 50,3; right up 50,3; left down 2,2; left up 2,2", "none", "main: 1* =(4|6*)"},
		{"right down 50,3; right up 50,3; right down 2,2; right up 2,2; left down 6,17; left up 6,17", "none", "main: 1* =6*"},
		{"right down 70,20; right up 70,20", "sh: (Copy) [Paste] Select_with_keys Search | Split_right Split_down Fill_the_tab Swap_with> Send_to> Pin_at> | Send_Ctrl+C Restart_with_a_new_shell Close", "main: 1* =(4|6*)"}, // with no room for its corner there a line is under the pointer
		{"right down 1,24", "tab 1: [New_tab] Rename Move_right Move_left Move_to_group | Close", "main: =1* (4*|6)"},
		{"right down 70,24", "main: [New_group] (Next_group) (Previous_group) Rename List_all | Close", "main: 1* =(4*|6)"},
	} {
		o := ofPanes(t, cfg, 80, 25, "f1 alt_r alt_h")
		for act := range strings.SplitSeq(c.acts, "; ") {
			var btn, does string
			var x, y int
			fmt.Sscanf(strings.Replace(act, ",", " ", 1), "%s %s %d %d", &btn, &does, &x, &y)
			o.event(pointer(x, y, map[string]terminal.MouseButton{"left": terminal.MouseBtnLeft, "right": terminal.MouseBtnRight, "none": terminal.MouseBtnNone}[btn], acts[does], 0))
			o.settles()
			if menu := c.menu != "none" || o.list != nil; menu != (o.term.mouse&terminal.MouseModeMotion != 0) && o.list != nil {
				t.Errorf("%s: %s: with a menu shown %v the pointer is asked for as %v", c.acts, act, menu, o.term.mouse)
			}
		}
		if o.list == nil && o.term.mouse&terminal.MouseModeMotion != 0 {
			t.Errorf("%s: with no menu every move of the pointer is asked for", c.acts)
		}
		if got := menued(o.client); got != c.menu || strings.ReplaceAll(o.hub.String(), "  ", " ") != c.tree || o.grab == grabProgram {
			t.Errorf("%s: it has\n%s\nwant\n%s\nand the tree is %s, want %s", c.acts, got, c.menu, o.hub, c.tree)
		}
	}
}

// A menu is of its own pane: once another has the focus nothing of it is run, and it goes as its pane does
func TestAMenuIsOfItsPaneAlone(t *testing.T) {
	o := ofPanes(t, set(t, menuKeys), 80, 24, "alt_r f2")
	o.sent = append(o.sent, o.hub.changes(&wire.Change{N: 99, Do: wire.PaneFocus, ID: 1})...)
	for len(o.sent) > 0 {
		o.comes()
	}
	if o.press("x"); o.message != menuGone || o.list != nil {
		t.Errorf("with the focus elsewhere it says %q", o.message)
	}
	if o.settles(); o.hub.String() != "main: =(1*|4)" {
		t.Errorf("and the tree is %s", o.hub)
	}
	o = ofPanes(t, set(t, menuKeys), 80, 24, "alt_r f2")
	o.sent = append(o.sent, o.hub.ends(0, 4)...)
	if o.settles(); o.list != nil {
		t.Errorf("its pane gone it is there: %s", menued(o.client))
	}
}

// interrupt types Ctrl+C in the pane with the focus, and its release where the program asks for those
func TestAnInterruptIsCtrlC(t *testing.T) {
	for modes, want := range map[uint8]int{0: 1, keyReleases | 1: 2} {
		c, _ := windowed(set(t, "[keys.pane]\ninterrupt = \"f5\"\n"), 0)
		c.focus.screen.State.Keys = modes
		c.follow()
		served(c)
		ms := pressed(t, c, "f5")
		for i, m := range ms {
			if ev := m.(*wire.Input).Event; ev.Rune != 'c' || ev.Modifiers != terminal.ModCtrl || ev.Action != []terminal.KeyAction{terminal.KeyPress, terminal.KeyRelease}[i] {
				t.Errorf("it types %+v", ev)
			}
		}
		if len(ms) != want {
			t.Errorf("asked for releases %v, it is sent as %d events", modes != 0, len(ms))
		}
	}
}

// A pane respawned is another session's at the same place, with the same share of every split, the same fill and the same
// pin; and where none starts it is what it was
func TestARespawnedPaneIsWhereItWas(t *testing.T) {
	cfg := set(t, menuKeys+"[keys.show]\ntab_1 = \"alt_1\"\n")
	cfg.Keys[config.Alone][config.CommandRespawn] = []config.Chord{{Key: terminal.KeyF5}}
	cfg.Keys[config.Alone][config.CommandBorderLeft] = []config.Chord{{Key: terminal.KeyF6}}
	cfg.Keys[config.Alone][config.CommandBorderDown] = []config.Chord{{Key: terminal.KeyF7}}
	shape := func(o *over, of uint32) (all []wire.Part) {
		for _, p := range o.tab.Parts {
			if p.Of > 0 {
				p.ID = 0
			} else if p.ID == of {
				p.ID = 1 << 31
			}
			all = append(all, p)
		}
		return all
	}
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 3))
		o := ofPanes(t, cfg, 200, 60, "")
		for range rng.IntN(9) {
			o.press([]string{"alt_r", "alt_d", "alt_h", "f6", "f7", "alt_r", "alt_d"}[rng.IntN(7)])
			o.settles()
		}
		if rng.IntN(3) == 0 {
			o.press("ctrl_b z")
		}
		if rng.IntN(2) == 0 {
			o.press("ctrl_b M")
		}
		o.settles()
		old, fill, pin := o.focus.id, o.tab.Fill, o.pinOf(o.focus.id)
		was := shape(o, old)
		if seed%10 == 0 {
			o.hub.refuses = "no more"
		}
		o.press("f5")
		o.settles()
		if o.focus.id == old != (seed%10 == 0) || o.paneOf(old) == nil != (seed%10 != 0) {
			t.Fatalf("seed %d: pane %d has the focus, and that before was %d", seed, o.focus.id, old)
		}
		if is := shape(o, o.focus.id); !slices.Equal(is, was) || o.tab.Fill != fill || o.pinOf(o.focus.id) != pin {
			t.Fatalf("seed %d: the tab is %v, filled %v, pinned at %d, and was %v, %v, %d", seed, is, o.tab.Fill, o.pinOf(o.focus.id), was, fill, pin)
		}
	}
}

// A pane is pinned at the first place that is free, and no more by the same key, and its number shows it from any group; the
// strip says what was done, which key comes back, and what a place with none wants. A server of before is told nothing
func TestAPaneIsPinnedAndGoneTo(t *testing.T) {
	cfg := set(t, menuKeys+"[keys.group]\nnew = \"f6\"\nnext = \"f7\"\n")
	for _, c := range []struct{ keys, tree, pins, says string }{
		{"ctrl_b 1", "main: =1*", "", "nothing is pinned at 1; ctrl_b M pins this pane"},
		{"ctrl_b M", "main: =1*", "1@1", "pinned at 1: ctrl_b 1 goes to it"},
		{"ctrl_b M ctrl_b M", "main: =1*", "", unpinned},
		{"ctrl_b M alt_r ctrl_b M", "main: =(1|4*)", "1@1 4@2", "pinned at 2: ctrl_b 2 goes to it"},
		{"ctrl_b M alt_r ctrl_b M ctrl_b 1", "main: =(1*|4)", "1@1 4@2", ""},
		{"ctrl_b M alt_r ctrl_b M ctrl_b 1 ctrl_b M alt_d ctrl_b M", "main: =((1/6*)|4)", "6@1 4@2", "pinned at 1: ctrl_b 1 goes to it"},
		{"ctrl_b M f1 f1 ctrl_b 1", "main: =1* 4* 6*", "1@1", ""},
		{"ctrl_b M f6 b enter ctrl_b M f7 ctrl_b 2", "main: =1*; b: =4*", "1@1 4@2", ""},
		{"ctrl_b M alt_r ctrl_b M alt_h ctrl_b x", "main: =4*", "4@2", ""},
		{"alt_r f2 down down down down down down down down enter down down enter", "main: =(1|4*)", "4@3", "pinned at 3"},
		{"ctrl_b M alt_r f2 down down down down down down down down enter enter", "main: =(1|4*)", "4@1", "pinned at 1: ctrl_b 1 goes to it"}, // another's place
		{"ctrl_b M f2 down down down down down down enter enter", "main: =1*", "", unpinned},
		{"alt_r f2 down down down down down down down down enter 2", "main: =(1|4*)", "4@2", "pinned at 2: ctrl_b 2 goes to it"},
		{"ctrl_b M alt_r f2 1", "main: =(1|4*)", "1@1", ""}, // no line of that menu, nor what one of another does under that key
	} {
		o := ofPanes(t, cfg, 120, 40, c.keys)
		var pins []string
		for i, id := range o.tree.Pins {
			if id != 0 {
				pins = append(pins, fmt.Sprintf("%d@%d", id, i+1))
			}
		}
		if got := strings.Join(pins, " "); o.hub.String() != c.tree || got != c.pins || o.message != c.says {
			t.Errorf("%s: the tree is %s, want %s; the pins %s, want %s; it says %q, want %q", c.keys, o.hub, c.tree, got, c.pins, o.message, c.says)
		}
	}
	o := ofPanes(t, cfg, 120, 40, strings.Repeat("ctrl_b M f1 ", 10)+"ctrl_b M")
	if o.message != allPinned || slices.Contains(o.tree.Pins, 0) {
		t.Errorf("with every place taken it says %q, of %v", o.message, o.tree.Pins)
	}
	o.press("f3")
	if o.settles(); o.focus.id != o.tree.Pins[9] {
		t.Errorf("the tenth shows pane %d of %v", o.focus.id, o.tree.Pins)
	}
	o = overHub(t, cfg, 80, 24, func(o *over) { o.hub.pins = nil })
	o.settles()
	for _, k := range []string{"ctrl_b M", "ctrl_b 1"} {
		o.press(k)
		if o.message != noPins || len(said(o.client)) > 0 {
			t.Errorf("%s: with a server of before it says %q, and asks something", k, o.message)
		}
	}
	if o.press("f2"); !strings.Contains(menued(o.client), " (Pin_at>) ") {
		t.Errorf("and the menu has %s", menued(o.client))
	}
}
