package client

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// paneKeys are settings that bind each command of tabs, panes and groups, alone
const paneKeys = `[chords]
new = "f1"
kill = "f2"
next = "alt_right"
prev = "alt_left"
tab_last = "alt_t"
tab_1 = "alt_1"
tab_2 = "alt_2"
tab_name = "alt_n"
tab_close = "alt_c"
move_next = "alt_shift_right"
move_prev = "alt_shift_left"
split_right = "alt_r"
split_down = "alt_d"
focus_left = "alt_h"
focus_right = "alt_l"
focus_up = "alt_k"
focus_down = "alt_j"
border_left = "ctrl_alt_h"
border_right = "ctrl_alt_l"
border_up = "ctrl_alt_k"
border_down = "ctrl_alt_j"
fill = "alt_f"
rotate = "alt_o"
send_1 = "alt_s"
send_2 = "alt_w"
send_next = "f3"
send_prev = "f4"
send_new = "f5"
group_new = "f6"
group_name = "f7"
group_end = "f8"
group_next = "f9"
group_prev = "f10"
group_last = "f11"
list = "f12"
detach = "alt_q"
`

// over is a client over a hub, whose messages to it a test hands on as late as it likes
type over struct {
	*client
	t    testing.TB
	hub  *hub
	term *fake
	sent []wire.Message // on their way to the client
}

func overHub(t testing.TB, cfg config.Config, w, h int, plays ...func(o *over)) *over {
	o := &over{t: t, hub: newHub(), term: newFake(w, h)}
	for _, play := range plays {
		play(o)
	}
	o.client = newClient(o.term, io.Discard, cfg)
	o.hub.serves(o.client, Ask{})
	return o
}

// asks has the server take what the client says, and what it answers be on its way
func (o *over) asked() {
	for _, m := range said(o.client) {
		o.sent = append(o.sent, o.hub.takes(m)...)
	}
}

// comes has the client take a message on its way to it
func (o *over) comes() {
	m := o.sent[0]
	o.sent = o.sent[1:]
	if err := o.handle(arrives(m)); err != nil {
		o.t.Fatal(err)
	}
	if !o.done {
		o.draw()
	}
	o.asked()
}

// settles has all that is on its way arrive
func (o *over) settles() {
	if !o.done {
		o.draw()
	}
	for o.asked(); len(o.sent) > 0; {
		o.comes()
	}
}

// press has the keys pressed at once
func (o *over) press(spelled string) {
	for _, k := range strings.Fields(spelled) {
		o.event(stroke(o.t, k))
	}
}

// tree is the hub's as a line: each group, its tabs, the one shown marked, of each its name, its parts
// and the focus, and whether that fills it
func (h *hub) String() string {
	var b strings.Builder
	for _, g := range h.groups {
		fmt.Fprintf(&b, "%s:", g.Name)
		for _, t := range g.tabs {
			var part func(p *hubPart) string
			part = func(p *hubPart) string {
				if p.parts == nil {
					if p.id == t.focus {
						return fmt.Sprintf("%d*", p.id)
					}
					return fmt.Sprint(p.id)
				}
				var all []string
				for _, of := range p.parts {
					all = append(all, part(of))
				}
				return "(" + strings.Join(all, map[bool]string{true: "/", false: "|"}[p.down]) + ")"
			}
			b.WriteString(" " + t.name + map[bool]string{true: "="}[t.id == g.Shown] + part(t.top) + map[bool]string{true: "!"}[t.fill])
		}
		b.WriteString("; ")
	}
	return strings.TrimSuffix(b.String(), "; ")
}

// Each command does to the tree what its name says, whichever tab and pane it is over: those of the
// table one after another, on the tree that the one before left
func TestEachCommandChangesTheTree(t *testing.T) {
	o := overHub(t, set(t, "nested_chords = true\n"+paneKeys), 81, 25)
	names := map[uint32]string{} // each number as a letter, by its session's first
	tree := func() string {
		s := o.hub.String()
		var ids []uint32
		for _, g := range o.hub.groups {
			for _, tab := range g.tabs {
				ids = append(ids, tab.top.panes()...)
			}
		}
		slices.Sort(ids)
		slices.Reverse(ids) // longest first
		for _, id := range slices.Sorted(slices.Values(ids)) {
			if names[id] == "" {
				names[id] = string(rune('a' + len(names)))
			}
		}
		for _, id := range ids {
			s = strings.ReplaceAll(s, fmt.Sprint(id), names[id])
		}
		return s
	}
	for _, c := range []struct{ keys, want string }{
		{"", "main: =a*"},
		{"alt_h alt_j alt_f alt_o alt_right alt_t alt_s f3 f5 alt_shift_right ctrl_alt_l f9 f11", "main: =a*"}, // nothing beside it
		{"alt_r", "main: =(a|b*)"},
		{"alt_d", "main: =(a|(b/c*))"},
		{"alt_h", "main: =(a*|(b/c))"},
		{"alt_l", "main: =(a|(b/c*))"}, // the one that had it last
		{"alt_l", "main: =(a*|(b/c))"}, // round the edge
		{"alt_h alt_k", "main: =(a|(b*/c))"},
		{"alt_f", "main: =(a|(b*/c))!"},
		{"ctrl_alt_l", "main: =(a|(b*/c))!"},
		{"alt_f", "main: =(a|(b*/c))"},
		{"alt_f alt_j", "main: =(a|(b/c*))"},
		{"alt_o", "main: =(b|(c/a*))"},
		{"f1", "main: (b|(c/a*)) =d*"},
		{"alt_left", "main: =(b|(c/a*)) d*"},
		{"alt_t", "main: (b|(c/a*)) =d*"},
		{"alt_n e d enter", "main: (b|(c/a*)) ed=d*"},
		{"alt_1 alt_w", "main: =(b|c*) ed(d/a*)"}, // the view stays
		{"f3", "main: b* ed=(d/a/c*)"},            // and follows
		{"f5", "main: b* ed(d/a*) =c*"},
		{"alt_shift_left", "main: b* =c* ed(d/a*)"},
		{"alt_shift_left alt_shift_left", "main: b* ed(d/a*) =c*"},
		{"f4", "main: b* ed=(d/a/c*)"},
		{"f6 d e v enter", "main: b* ed=(d/a/c*); dev: =e*"},
		{"f7 u enter", "main: b* ed=(d/a/c*); u: =e*"},
		{"f7 enter f7 x escape", "main: b* ed=(d/a/c*); u: =e*"},
		{"f11 f2", "main: b* ed=(d/a*); u: =e*"},
		{"f6 u enter f1", "main: b* ed=(d/a*); u: e* =f*"}, // of a name there is the group is shown
		{"f10 alt_c n enter alt_c escape alt_c enter", "main: b* ed=(d/a*); u: e* =f*"},
		{"alt_c y enter", "main: =b*; u: e* =f*"},
		{"f9 f8 y y enter", "main: =b*; u: e* =f*"},
		{"f8 y enter", "main: =b*"},
		{"f6 v enter f12 up up up enter", "main: =b*; v: =g*"},
		{"f2", "v: =g*"}, // and the client shows what is left
	} {
		o.press(c.keys)
		if o.settles(); tree() != c.want {
			t.Fatalf("after %s the tree is\n%s\nwant\n%s\nthe strip saying %q", c.keys, tree(), c.want, o.message)
		}
	}
	if o.press("f2"); o.done {
		t.Error("the client ends ahead of the server's word")
	}
	if o.settles(); !o.done {
		t.Error("the last group gone, the client goes on")
	}
}

// What a client is attached to is the panes it shows and no more, each at the size of its place here,
// told once; and each is in the frame there, with the borders between them, whatever is done to the
// tree, by it or another client, and whatever its window's size
func TestAClientIsAttachedToThePanesItShows(t *testing.T) {
	cfg := set(t, "nested_chords = true\n"+paneKeys)
	keys := strings.Fields("f1 f2 alt_right alt_t alt_r alt_r alt_d alt_d alt_h alt_l alt_k alt_j ctrl_alt_h ctrl_alt_l ctrl_alt_k ctrl_alt_j alt_f alt_o alt_s f3 f5 f9 f11 x")
	most, alone, fills := 0, 0, 0
	for seed := range uint64(150) {
		rng := rand.New(rand.NewPCG(seed, 51))
		cfg := cfg
		cfg.Strip.Row, cfg.Strip.Top = config.Row(rng.IntN(2)), rng.IntN(2) == 0
		o := overHub(t, cfg, 20+rng.IntN(60), 8+rng.IntN(20), func(o *over) {
			o.hub.first = func(id uint32, at size) *wire.Update { // each cell its session's
				return update(id, 1, at[0], at[1], slices.Repeat([]core.Cell{{Rune: rune(0x4000 + id)}}, at[0]*at[1]), core.ModeCursorVisible)
			}
		})
		for step := range 60 {
			told := map[uint32]int{}
			for id := range o.hub.attached {
				told[id] = len(o.hub.told[id])
			}
			what := keys[rng.IntN(len(keys))]
			switch n := rng.IntN(12); {
			case n == 0:
				o.term.w, o.term.h, what = 1+rng.IntN(90), 1+rng.IntN(30), "a size"
				o.event(terminal.Event{Type: terminal.EventResize, Width: o.term.w, Height: o.term.h})
			case n == 1 && len(o.hub.groups) < 3:
				o.press("f6 g enter")
				o.hub.last += 7
			case n == 2: // another client's doing, some of it what this one shows
				all := o.hub.tells(0)
				p, tab := all.Panes[rng.IntN(len(all.Panes))].ID, all.Tabs[rng.IntN(len(all.Tabs))].ID
				what = "another's"
				switch rng.IntN(3) {
				case 0:
					o.sent = append(o.sent, o.hub.ends(0, p)...)
				case 1:
					o.hub.changes(&wire.Change{Do: wire.TabShow, ID: tab})
				case 2:
					o.hub.changes(&wire.Change{Do: wire.PaneFill, ID: p, Place: wire.Place{At: rng.IntN(2)}})
				}
				o.sent = append(o.sent, o.hub.tells(0))
			default:
				o.press(what)
			}
			if o.settles(); o.done {
				break
			}
			var g *hubGroup
			for _, of := range o.hub.groups {
				if of.ID == o.group {
					g = of
				}
			}
			if g == nil {
				t.Fatalf("seed %d, step %d, %s: the client shows a group that is gone, of %v", seed, step, what, o.hub)
			}
			tab := g.tabs[slices.IndexFunc(g.tabs, func(t *hubTab) bool { return t.id == g.Shown })]
			at := o.area(len(g.tabs))
			l, fits := lay(tab.top.flat(0), at)
			if tab.fill || !fits {
				l = layout{panes: []placed{{tab.focus, at}}}
			}
			most, alone, fills = max(most, len(l.panes)), alone+map[bool]int{false: 1}[fits], fills+map[bool]int{true: 1}[tab.fill]
			want := map[uint32]size{}
			for _, p := range l.panes {
				want[p.id] = size{p.at.W, p.at.H}
				if n, was := told[p.id]; was && len(o.hub.told[p.id]) > n+1 && what != "x" && !strings.HasPrefix(what, "alt_s") {
					t.Fatalf("seed %d, step %d, %s: session %d is told its size %d times: %v", seed, step, what, p.id, len(o.hub.told[p.id])-n, o.hub.told[p.id][n:])
				}
			}
			if !maps.Equal(o.hub.attached, want) {
				t.Fatalf("seed %d, step %d, %s: %v\nin %v is laid as %v and the client attached to %v", seed, step, what, o.hub, at, l, o.hub.attached)
			}
			frame, _ := o.term.last()
			for y := at.Y; y < at.Y+at.H && o.term.h > 1; y++ { // a frame of one row is the strip's
				if o.bare(len(g.tabs)) && (y == 0 && cfg.Strip.Top || y == o.term.h-1 && !cfg.Strip.Top) {
					continue // which the strip may be over
				}
				for x := range at.W {
					is := rune(0)
					for _, p := range l.panes {
						if x >= p.at.X && x < p.at.X+p.at.W && y >= p.at.Y && y < p.at.Y+p.at.H {
							is = rune(0x4000 + p.id)
						}
					}
					if got := frame[y*o.term.w+x].Rune; got != is && (is != 0 || !strings.ContainsRune("│─├┤┬┴┼", got)) {
						t.Fatalf("seed %d, step %d, %s: %v\nis laid as %v, but cell %d,%d is %q, want %q", seed, step, what, o.hub, l, x, y, got, is)
					}
				}
			}
			for _, s := range o.sessions {
				if !s.shown && s.mode == nil && s.screen.Back == 0 && s.sel == nil {
					t.Fatalf("seed %d, step %d: what is known of session %d is kept", seed, step, s.id)
				}
			}
			if len(o.term.wrong) > 0 {
				t.Fatalf("seed %d, step %d, %s: the terminal was given %q", seed, step, what, o.term.wrong)
			}
		}
	}
	if most < 5 || alone < 50 || fills < 100 {
		t.Errorf("%d panes at most were shown, %d tabs had no room for theirs and %d were filled: too few to tell", most, alone, fills)
	}
}

// Keys typed behind a command that moves the focus reach the pane that has it then, however late the
// server answers: each client whose keys come all at once has them where one has that waits for each
// answer, and leaves the tree as that does
func TestKeysReachThePaneTheFocusComesTo(t *testing.T) {
	cfg := set(t, "nested_chords = true\n"+paneKeys)
	moves := strings.Fields("f1 alt_right alt_left alt_t alt_1 alt_2 alt_r alt_d alt_h alt_l alt_k alt_j alt_f alt_o alt_s alt_w f3 f4 f5 f9 f11 f2 alt_shift_left")
	typed, moved := 0, 0
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 52))
		late, prompt := overHub(t, cfg, 90, 30), overHub(t, cfg, 90, 30)
		for _, o := range []*over{late, prompt} {
			for _, k := range []string{"alt_r", "alt_d", "f1", "f6 g enter", "alt_d", "f9"} {
				o.press(k)
				o.settles()
			}
			o.hub.typed = nil
		}
		var keys []string
		for n := range 40 {
			if rng.IntN(3) == 0 {
				keys = append(keys, moves[rng.IntN(len(moves))])
				moved++
			} else {
				keys = append(keys, string(rune('a'+n%26)))
				typed++
			}
		}
		for _, k := range keys {
			prompt.press(k)
			if prompt.settles(); prompt.done {
				break
			}
		}
		for len(keys) > 0 || len(late.sent) > 0 || len(late.queue) > 0 { // the keys, and the answers, as they come
			if len(late.sent) > 0 && (len(keys) == 0 || rng.IntN(4) == 0) {
				late.comes()
			} else if len(keys) > 0 {
				late.press(keys[0])
				keys = keys[1:]
				late.asked()
			}
			if late.done {
				break
			}
		}
		if !slices.Equal(late.hub.typed, prompt.hub.typed) || late.hub.String() != prompt.hub.String() {
			t.Fatalf("seed %d: answered late the keys reach\n%q\nof %v; waited for each\n%q\nof %v", seed, late.hub.typed, late.hub, prompt.hub.typed, prompt.hub)
		}
	}
	if typed < 5000 || moved < 3000 {
		t.Errorf("%d keys were typed behind %d moves: too few to tell", typed, moved)
	}
}

// A frame of a tab with four panes is each one's own frame in its place, cell for cell and by what
// each cluster's number names: text, a selection, history scrolled back, and the mode; and as one of
// them writes no cell but its own is another
func TestAFrameOfFourPanesIsEachOnesOwn(t *testing.T) {
	cfg := set(t, "nested_chords = true\npointer = \"alterm\"\n"+paneKeys)
	n := func(id uint32, at size) numbered {
		return numbered{cols: at[0], rows: at[1], lines: 100 * int(id), held: 100}
	}
	plays := func(o *over, writes *uint32) {
		o.hub.first = func(id uint32, at size) *wire.Update {
			u := n(id, at).update(1, 0)
			cells := n(id, at).screen()
			for y := range at[1] {
				cells[y*at[0]+at[0]-1] = core.Cell{Rune: core.ClusterFirst + rune(id+uint32(y))%3, Fg: color.RGB{R: uint8(id)}}
			}
			if *writes == id {
				cells[at[0]].Rune = 'W'
			}
			u.Session, u.State.Clusters, u.Row = id, 3, func(y int) []core.Cell { return cells[y*at[0]:] }
			u.State.Modes = core.ModeCursorVisible
			return u
		}
		o.hub.beside = func(m wire.Message) wire.Message {
			switch m := m.(type) {
			case *wire.History:
				at := o.hub.attached[m.Session]
				return n(m.Session, at).answer(m, 100*int(m.Session))
			case *wire.Fetch:
				data := ""
				for k := range 3 { // each session's own, but the first
					runes := string([]rune{'e', rune(0x300 + k*int(m.Session)%40)})
					data += string(rune(len(runes))) + runes
				}
				return &wire.Fetched{Session: m.Session, Kind: m.Kind, N: m.N, Set: 3, Data: data}
			}
			return nil
		}
	}
	// does scrolls the focused pane back, selects there or enters the mode, by the pointer from its place's corner
	does := func(o *over, what int) {
		at := o.focus.pane.Place
		switch what {
		case 1:
			o.press("shift_page_up shift_page_up")
		case 2:
			for i, act := range []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionDrag, terminal.MouseActionRelease} {
				o.event(pointer(at.X+2+i, at.Y+1+i, terminal.MouseBtnLeft, act, 0))
			}
		case 3:
			o.press("ctrl_shift_space")
			o.settles()
			o.press("k v h h")
		}
		o.settles()
	}
	// reads is a frame's cells in a place, each cluster by its runes
	reads := func(o *over, x0, y0 int, at size) (all []string) {
		frame, _ := o.term.last()
		for y := range at[1] {
			for x := range at[0] {
				c := frame[(y0+y)*o.term.w+x0+x]
				runes := string(c.Rune)
				if c.Rune >= core.ClusterFirst {
					runes = cmp.Or(o.term.named[c.Rune], "none")
				}
				c.Rune = 0
				all = append(all, fmt.Sprintf("%s %+v", runes, c))
			}
		}
		return all
	}
	var writes uint32
	o := overHub(t, cfg, 91, 32, func(o *over) { plays(o, &writes) })
	o.settles()
	for _, k := range []string{"alt_r", "alt_d", "alt_h alt_d"} {
		o.press(k)
		o.settles()
	}
	if len(o.panes) != 4 {
		t.Fatalf("%d panes are shown", len(o.panes))
	}
	for i := range 4 {
		o.change(&wire.Change{Do: wire.PaneFocus, ID: o.panes[i].id})
		o.settles()
		does(o, i)
	}
	check := func(when string) {
		t.Helper()
		for i, s := range o.panes {
			at := size{s.pane.Place.W, s.pane.Place.H}
			solo := overHub(t, cfg, at[0], at[1]+1, func(o *over) {
				o.hub.last = s.id - 1 // so that its session is this one
				plays(o, &writes)
			})
			solo.settles()
			does(solo, i)
			got, want := reads(o, s.pane.Place.X, s.pane.Place.Y, at), reads(solo, 0, 0, at)
			for k := range want {
				if got[k] != want[k] {
					t.Fatalf("%s: pane %d, cell %d,%d is %s, alone %s", when, i, k%at[0], k/at[0], got[k], want[k])
				}
			}
		}
	}
	check("as they are")
	named := map[string]int{}
	for _, runes := range o.term.named {
		if named[runes]++; named[runes] > 2 { // that of the one whose numbers are its own, and the others'
			t.Errorf("%q has %d numbers", runes, named[runes])
		}
	}
	before, frames := o.term.last()
	writes = o.panes[0].id
	o.handle(arrives(o.hub.first(writes, o.panes[0].told)))
	o.draw()
	after, now := o.term.last()
	at := o.panes[0].pane.Place
	for i := range after {
		if x, y := i%o.term.w, i/o.term.w; now != frames+1 || (x < at.X || x >= at.X+at.W || y < at.Y || y >= at.Y+at.H) && after[i] != before[i] {
			t.Fatalf("as pane 0 writes cell %d,%d of %d frames is %+v, was %+v", x, y, now-frames, after[i], before[i])
		}
	}
	check("as one wrote")
}

// The borders are in the settings' style, and those at the pane with the focus in theirs over that
func TestTheBordersAreInTheSettingsStyles(t *testing.T) {
	red, blue, green := color.RGB{R: 0xf0}, color.RGB{B: 0xf0}, color.RGB{G: 0xcd}
	own := terminal.AttrFgDefault | terminal.AttrBgDefault
	for text, want := range map[string][2]terminal.Cell{
		"": {{Rune: '│', Attrs: own}, {Rune: '│', Fg: green, Attrs: terminal.AttrBgDefault}},
		"[panes]\nline = { style = \"#f00000\" }\nfocused = { style = \"bold on #0000f0\" }\n": {{Rune: '│', Fg: red, Attrs: terminal.AttrBgDefault}, {Rune: '│', Fg: red, Bg: blue, Attrs: terminal.AttrBold}},
	} {
		o := overHub(t, set(t, "nested_chords = true\n"+text+paneKeys), 21, 9)
		o.press("alt_r")
		o.settles()
		frame, _ := o.term.last()
		if got := [2]terminal.Cell{frame[10], frame[7*21+10]}; got != want { // of two panes the second has the focus
			t.Errorf("%q: the border is %+v, want %+v", text, got, want)
		}
	}
}

// A client that starts shows the group shown last, or the one asked for, with a session of it its
// pane given the focus, and has the panes take its sizes though it typed nothing; it starts a session
// where there is no group or it is asked to; and it shows none that is not there
func TestAClientStartsWhereItIsAsked(t *testing.T) {
	cfg := set(t, "nested_chords = true\n"+paneKeys)
	there := func() *hub { // main with two tabs, the first of two panes; and dev
		o := overHub(t, cfg, 80, 25)
		for _, k := range []string{"alt_r", "f1", "f6 d e v enter"} {
			o.press(k)
			o.settles()
		}
		o.hub.attached = map[uint32]size{}
		return o.hub
	}
	of := there().tells(0).Panes[0].ID
	for _, c := range []struct {
		ask   Ask
		empty bool
		group string
		tabs  int
		focus uint32
		begun []string
	}{
		{Ask{}, false, "dev", 1, 0, nil},
		{Ask{Group: "main"}, false, "main", 2, 0, nil},
		{Ask{Session: of}, false, "main", 2, of, nil},
		{Ask{New: true, Argv: []string{"vi", "a"}}, false, "dev", 2, 0, []string{"vi", "a"}},
		{Ask{New: true, Group: "main"}, false, "main", 3, 0, []string{}},
		{Ask{New: true, Group: "ops"}, false, "ops", 1, 0, []string{}},
		{Ask{}, true, "main", 1, 0, []string{}},
		{Ask{New: true, Group: "ops"}, true, "ops", 1, 0, []string{}},
	} {
		h := newHub()
		if !c.empty {
			h = there()
		}
		h.begun = nil
		o := &over{t: t, hub: h, term: newFake(100, 40)}
		o.client = newClient(o.term, io.Discard, cfg)
		if err := c.ask.within(h.tells(0)); err != nil {
			t.Fatal(err)
		}
		leads := false
		if err := o.enlist(arrives(h.tells(0)).(*wire.Tree), c.ask); err != nil {
			t.Fatal(err)
		}
		for _, m := range said(o.client) {
			_, joins := m.(*wire.Attach)
			if change, ok := m.(*wire.Change); ok && !joins {
				leads = leads || change.Do == wire.TabShow
			}
			o.sent = append(o.sent, h.takes(m)...)
		}
		o.settles()
		g := o.groupOf(o.group)
		if g.Name != c.group || len(g.Tabs) != c.tabs || c.focus != 0 && o.focus.id != c.focus || leads != (c.begun == nil) {
			t.Errorf("%+v: the client shows %s of %d tabs, the focus on %d, and told the server so %v", c.ask, g.Name, len(g.Tabs), o.focus.id, leads)
		}
		if c.begun == nil && len(h.begun) > 0 || c.begun != nil && (len(h.begun) != 1 || !slices.Equal(h.begun[0], c.begun)) {
			t.Errorf("%+v: started %q, want %q", c.ask, h.begun, c.begun)
		}
	}
	for ask, says := range map[string]Ask{"no session 99": {Session: 99}, "no group ops": {Group: "ops"}} {
		if err := says.within(there().tells(0)); err == nil || err.Error() != ask {
			t.Errorf("%+v: %v", says, err)
		}
	}
	h := newHub()
	h.refuses = "no such shell"
	c := newClient(newFake(80, 25), io.Discard, cfg)
	c.enlist(h.tells(0), Ask{})
	for _, m := range said(c) {
		if err := c.handle(h.takes(m)[0]); err == nil || err.Error() != "no such shell" {
			t.Errorf("a start refused ends the client with %v", err)
		}
	}
}

// A group gone, the client shows the one it showed before, or where that is gone the one that comes to
// its place; and any tree that is not whole ends it
func TestAGroupGoneGivesWayToTheOneBefore(t *testing.T) {
	o := overHub(t, set(t, "nested_chords = true\n"+paneKeys), 80, 25)
	for _, name := range []string{"b", "c", "d", "e"} {
		o.press("f6 " + name + " enter")
		o.settles()
	}
	for _, step := range []struct{ keys, ends, want string }{{"f9 f9", "b", "main"}, {"f9", "c", "main"}, {"f9", "main", "d"}, {"", "d", "e"}} {
		for _, k := range strings.Fields(step.keys) {
			o.press(k)
			o.settles()
		}
		for _, g := range o.hub.groups {
			if g.Name == step.ends {
				o.sent = append(o.sent, o.hub.ends(0, g.tabs[0].focus)...)
				break
			}
		}
		if o.settles(); o.groupOf(o.group).Name != step.want {
			t.Errorf("%s gone behind %q, %s is shown, want %s", step.ends, step.keys, o.groupOf(o.group).Name, step.want)
		}
	}
	whole := func() *wire.Tree { return ofFour(0, 1, false) }
	for what, breaks := range map[string]func(m *wire.Tree){
		"a pane in two tabs": func(m *wire.Tree) { m.Tabs[1].Parts[0].ID, m.Tabs[1].Focus = 1, 1 },
		"a tab in two groups": func(m *wire.Tree) {
			m.Order, m.Groups = append(m.Order, 2), append(m.Groups, wire.Group{ID: 2, Shown: 1, Tabs: []uint32{1}})
		},
		"a group of no tab":      func(m *wire.Tree) { m.Groups[0].Tabs = nil },
		"one that shows no tab":  func(m *wire.Tree) { m.Groups[0].Shown = 9 },
		"a tab not told of":      func(m *wire.Tree) { m.Tabs = m.Tabs[:1] },
		"a pane not told of":     func(m *wire.Tree) { m.Panes = m.Panes[1:] },
		"a group not told of":    func(m *wire.Tree) { m.Order = append(m.Order, 7) },
		"a pane of no number":    func(m *wire.Tree) { m.Tabs[1].Parts[0].ID, m.Tabs[1].Focus, m.Panes[1].ID = 0, 0, 0 },
		"nothing is wrong there": func(*wire.Tree) {},
	} {
		c, m := newClient(newFake(80, 25), io.Discard, config.Default()), whole()
		if breaks(m); (c.handle(m) == nil) != strings.HasPrefix(what, "nothing") {
			t.Errorf("%s: the client takes it or ends otherwise than it should", what)
		}
	}
}
