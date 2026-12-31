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

const hauled = "pointer.nested = \"alterm\"\n[strip]\ntab = { text = \" {number}:{name}{ marks} \" }\nshown = { text = \" [{number}:{name}{ marks}] \" }\n[keys.tab]\nnew = \"f1\"\n[keys.show]\ntab_1 = \"alt_1\"\ntab_4 = \"alt_4\"\n"

// stripOver is over a group of tabs of these names, the first shown, and their numbers
func stripOver(t *testing.T, w int, names ...string) (o *over, ids []uint32) {
	o = ofPanes(t, set(t, "keys.nested = true\n"+hauled), w, 9, strings.Repeat("f1 ", len(names)-1)+"alt_1")
	for i, tab := range o.hub.groups[0].tabs {
		tab.name = names[i]
		ids = append(ids, tab.id)
	}
	o.sent = append(o.sent, o.hub.tells(0))
	o.settles()
	return o, ids
}

// order is the group's tabs by the names given them
func (o *over) order() string {
	var names []string
	for _, tab := range o.hub.groups[0].tabs {
		name := tab.name
		if tab.id == o.hub.groups[0].Shown {
			name = "[" + name + "]"
		}
		names = append(names, name)
	}
	return strings.Join(names, " ")
}

// A tab taken by the left button goes along the strip with the pointer, the others closing up behind it: past the middle of
// another it has that one's place. A press alone shows it, and moves nothing.
func TestATabIsDraggedAlongTheStrip(t *testing.T) {
	names := []string{"one", "two", "three", "four"}
	for _, c := range []struct {
		tab  int   // that is taken in its middle
		to   []int // the tabs whose middle the pointer goes over then, -1 for ahead of the first and 4 for behind the last
		want string
	}{
		{3, nil, "one two three [four]"}, {3, []int{3}, "one two three [four]"},
		{3, []int{1}, "one [four] two three"}, // the fourth between the first two is the second, and the rest go on by one
		{3, []int{2, 1}, "one [four] two three"}, {3, []int{0}, "[four] one two three"}, {3, []int{-1}, "[four] one two three"},
		{0, []int{4}, "two three four [one]"}, {0, []int{2}, "two three [one] four"}, {1, []int{4, -1, 1}, "one [two] three four"},
		{1, []int{2, 3, 2, 1}, "one [two] three four"},
	} {
		o, ids := stripOver(t, 100, names...)
		middle := func(i int) int { // by where they lay first
			switch at := map[int]int{0: 0, 1: 10, 2: 17, 3: 26, 4: 90}[max(i, 0)]; i {
			case -1:
				return 0
			case 4:
				return at
			default:
				return at + (len(names[i])+4)/2
			}
		}
		o.button(middle(c.tab), 8, goesDown)
		o.settles()
		if o.hub.groups[0].Shown != ids[c.tab] {
			t.Errorf("a press on tab %d shows another: %s", c.tab, o.order())
		}
		x := middle(c.tab)
		for _, i := range c.to {
			for x != middle(i) { // a cell at a time, as a pointer goes
				x += map[bool]int{true: 1, false: -1}[x < middle(i)]
				o.button(x, 8, goesOn)
				o.settles()
			}
		}
		o.button(x, 8, goesUp)
		o.settles()
		if got := o.order(); got != c.want {
			t.Errorf("tab %d dragged over %v: %s, want %s", c.tab, c.to, got, c.want)
		}
		if o.button(50, 8, goesOn); o.grab != grabNone {
			t.Errorf("let go it is held still")
		}
		if o.settles(); o.order() != c.want {
			t.Errorf("let go it goes on: %s", o.order())
		}
	}
}

// Held past either end of the tabs in view it goes on to those that have no room there
func TestATabIsDraggedPastThoseInView(t *testing.T) {
	names := strings.Fields("aaaa bbbb cccc dddd eeee ffff gggg hhhh")
	for _, c := range []struct {
		shown, x int
		want     string
	}{{7, 0, "[hhhh] aaaa bbbb cccc dddd eeee ffff gggg"}, {0, 29, "bbbb cccc dddd eeee ffff gggg hhhh [aaaa]"}} {
		o, ids := stripOver(t, 30, names...)
		o.showTab(ids[c.shown])
		o.settles()
		o.button(o.view.Start(c.shown)+3, 8, goesDown)
		for range 20 {
			o.settles()
			o.button(c.x, 8, goesOn)
		}
		if o.settles(); o.order() != c.want {
			t.Errorf("tab %d held at cell %d of 30: %s, want %s", c.shown, c.x, o.order(), c.want)
		}
	}
}

// However the pointer goes, over tabs of any width with room for all or for few, and however late the server's answers come,
// the others keep their order; where it rests the tab rests, and with room for all of them it is behind each whose middle
// its near end is past
func TestADraggedTabRestsWhereThePointerDoes(t *testing.T) {
	moves := 0
	for seed := range uint64(400) {
		rng := rand.New(rand.NewPCG(seed, 5))
		names := make([]string, 2+rng.IntN(7))
		for i := range names {
			names[i] = string(rune('a'+i)) + strings.Repeat("x", rng.IntN(9))
		}
		w := 20 + rng.IntN(120)
		o, ids := stripOver(t, w, names...)
		i := o.view.Tab(rng.IntN(w))
		if i < 0 {
			continue
		}
		taken := o.view.Start(i) + 1
		o.button(taken, 8, goesDown)
		x := taken
		for range rng.IntN(40) {
			x = min(max(x+rng.IntN(21)-10, 0), w-1)
			o.button(x, rng.IntN(9), goesOn)
			for range rng.IntN(5) {
				if len(o.sent) > 0 {
					o.comes()
				}
			}
			o.asked()
		}
		o.settles()
		for range 2 * len(names) { // to those that had no room yet
			o.button(x, 8, goesOn)
			o.settles()
		}
		at := func() []uint32 { return o.groupOf(o.group).Tabs }
		was := slices.Clone(at())
		for range 3 {
			o.button(x, 8, goesOn)
			o.settles()
		}
		if !slices.Equal(at(), was) {
			t.Fatalf("seed %d, %d wide: with the pointer at rest at %d the tabs go from %v to %v", seed, w, x, was, at())
		}
		others := slices.DeleteFunc(slices.Clone(was), func(id uint32) bool { return id == ids[i] })
		if want := slices.Delete(slices.Clone(ids), i, i+1); !slices.Equal(others, want) || !slices.Contains(was, ids[i]) {
			t.Fatalf("seed %d: the others were in the order %v, and are in %v", seed, want, others)
		}
		if place := slices.Index(was, ids[i]); o.haul.known && place != i {
			moves++
		}
		if o.haul.known && o.view.Start(len(names)-1) >= 0 && o.view.Start(0) >= 0 {
			near, cell, want := x-o.haul.in, o.view.Start(0), 0
			for k := range was {
				cols := o.view.Start(k)
				if k+1 < len(was) {
					cols = o.view.Start(k+1) - cols
				} else {
					cols = 0
					for o.view.Tab(o.view.Start(k)+cols) == k {
						cols++
					}
				}
				if was[k] == ids[i] {
					continue
				}
				if 2*near > 2*cell+cols {
					want++
				}
				cell += cols
			}
			if got := slices.Index(was, ids[i]); got != want {
				t.Fatalf("seed %d, %d wide: its near end at %d, the tab is at place %d, want %d", seed, w, near, got, want)
			}
		}
		o.button(x, 8, goesUp)
	}
	if moves < 100 {
		t.Errorf("%d tabs were moved, too few to tell", moves)
	}
}

// A tab says which pins its panes have, for as long as they do
func TestATabTellsOfItsPins(t *testing.T) {
	o, _ := stripOver(t, 90, "a", "b")
	reads := func() string { frame, _ := o.term.last(); return strings.TrimSpace(texts(frame, 90)[8]) }
	for _, c := range []struct {
		pane  uint32
		at    int
		reads string
	}{{1, 1, "[1:a @1]  2:b -"}, {1, 3, "[1:a @3]  2:b -"}, {4, 10, "[1:a @3]  2:b @10-"}, {1, 10, "[1:a @10]  2:b -"}, {1, 0, "[1:a]  2:b -"}} {
		o.pinsAt(c.pane, c.at)
		o.message = ""
		if o.settles(); reads() != c.reads {
			t.Errorf("pane %d pinned at %d, the strip reads %q, want %q", c.pane, c.at, reads(), c.reads)
		}
	}
}

// No key but its own, whichever is pressed, in a menu or over a list or behind the prefix, nor the pointer, has what is typed
// in one pane typed in the others
func TestNothingButItsKeySyncsATab(t *testing.T) {
	cfg, err := config.Load("../alterm.toml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Strip.Left, cfg.Strip.Right = nil, nil
	var chords []config.Chord
	own := cfg.Keys[config.AfterPrefix][config.CommandSync]
	for _, at := range [...]config.Place{config.AfterPrefix, config.Alone, config.OverList} {
		for c, keys := range cfg.Keys[at][:config.Commands] {
			if !slices.Contains([]config.Command{config.CommandSync, config.CommandDetach, config.CommandReload}, config.Command(c)) {
				chords = append(chords, keys...)
			}
		}
	}
	if len(own) != 1 || len(chords) < 100 {
		t.Fatalf("the settings sync by %v, and have %d other keys", own, len(chords))
	}
	press := func(o *over, k config.Chord) {
		o.event(terminal.Event{Type: terminal.EventKey, Key: k.Key, Rune: k.Rune, Modifiers: k.Mods, Action: terminal.KeyPress})
	}
	inputs := 0
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 77))
		o := ofPanes(t, cfg, 120, 40, "")
		for step := 0; step < 60 && !o.done; step++ {
			switch k := chords[rng.IntN(len(chords))]; rng.IntN(6) {
			case 0, 1, 2:
				if k != own[0] {
					press(o, cfg.Prefix)
					press(o, k)
				}
			case 3:
				press(o, k)
				if o.leading { // the prefix itself, behind which its key would come by chance
					press(o, config.Chord{Key: terminal.KeyEscape})
				}
			case 4:
				btn := terminal.MouseButton(1 + rng.IntN(3))
				o.event(pointer(rng.IntN(120), rng.IntN(40), btn, goesDown, 0))
				o.event(pointer(rng.IntN(120), rng.IntN(40), btn, goesUp, 0))
			case 5:
				if len(o.sent) > 0 {
					o.comes()
				}
			}
			for _, m := range said(o.client) {
				if of, ok := m.(*wire.Change); ok && of.Do == wire.TabSync {
					t.Fatalf("seed %d, step %d: a tab is synced", seed, step)
				} else if _, ok := m.(*wire.Input); ok {
					inputs++
				}
				o.sent = append(o.sent, o.hub.takes(m)...)
			}
			if len(o.hub.groups) == 0 {
				break
			}
		}
	}
	if inputs < 1000 {
		t.Error(fmt.Sprintf("%d keys were a program's, too few to tell", inputs))
	}
}
