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
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// paneKeys are settings that bind each command of tabs, panes and groups, alone
const paneKeys = `[keys.tab]
new = "f1"
next = "alt_right"
prev = "alt_left"
last = "alt_t"
name = "alt_n"
close = "alt_c"
move_next = "alt_shift_right"
move_prev = "alt_shift_left"
move_group = "alt_y"
[keys.pane]
close = "f2"
split_right = "alt_r"
split_down = "alt_d"
focus_left = "alt_h"
focus_right = "alt_l"
focus_up = "alt_k"
focus_down = "alt_j"
fill = "alt_f"
sync = "alt_a"
[keys.show]
tab_1 = "alt_1"
tab_2 = "alt_2"
[keys.layout]
border_left = "ctrl_alt_h"
border_right = "ctrl_alt_l"
border_up = "ctrl_alt_k"
border_down = "ctrl_alt_j"
rotate = "alt_o"
swap_left = "alt_shift_h"
swap_right = "alt_shift_l"
swap_up = "alt_shift_k"
swap_down = "alt_shift_j"
beside = "alt_v"
below = "alt_b"
tiled = "alt_u"
main = "alt_m"
[keys.send]
tab_1 = "alt_s"
tab_2 = "alt_w"
next = "f3"
prev = "f4"
new = "f5"
group = "alt_e"
[keys.group]
new = "f6"
name = "f7"
close = "f8"
next = "f9"
prev = "f10"
last = "f11"
find = "alt_g"
[keys.alterm]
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
// and the focus, and whether that fills it, and whether it is synced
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
			b.WriteString(" " + t.name + map[bool]string{true: "="}[t.id == g.Shown] + part(t.top) + map[bool]string{true: "!"}[t.fill] + map[bool]string{true: "~"}[t.sync])
		}
		b.WriteString("; ")
	}
	return strings.TrimSuffix(b.String(), "; ")
}

// lettered is that with a letter for each pane's number, which names keeps, the first for the least there is
func (h *hub) lettered(names map[uint32]string) string {
	s := h.String()
	var ids []uint32
	for _, g := range h.groups {
		for _, tab := range g.tabs {
			ids = append(ids, tab.top.panes()...)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		if names[id] == "" {
			names[id] = string(rune('a' + len(names)))
		}
	}
	for _, id := range slices.Backward(ids) { // longest first
		s = strings.ReplaceAll(s, fmt.Sprint(id), names[id])
	}
	return s
}

// Each command does to the tree what its name says, whichever tab and pane it is over: those of the
// table one after another, on the tree that the one before left
func TestEachCommandChangesTheTree(t *testing.T) {
	o := overHub(t, set(t, "keys.nested = true\n"+paneKeys), 81, 25)
	names := map[uint32]string{} // each number as a letter, by its session's first
	tree := func() string { return o.hub.lettered(names) }
	for _, c := range []struct{ keys, want string }{
		{"", "main: =a*"},
		{"alt_h alt_j alt_f alt_o alt_right alt_t alt_s f3 f5 alt_shift_right ctrl_alt_l f9 f11", "main: =a*"}, // nothing beside it
		{"alt_shift_h alt_shift_j alt_v alt_m alt_a alt_y enter alt_e m a i n enter", "main: =a*"},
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

// The keys to the next group and the one before say with one group alone what makes another, by its key there is, and
// go there once there are two. The list has each line say what it is of, and the key that opened it leaves it.
func TestAGroupAloneSaysWhatMakesAnother(t *testing.T) {
	bound := "keys.nested = true\n" + paneKeys
	for _, c := range []struct{ was, is, how string }{{"", "", "f6"}, {`new = "f6"`, `new = ["alt_z", "prefix C"]`, "ctrl_b C"}, {`new = "f6"`, `new = ""`, "alterm new -group name"}} {
		o := overHub(t, set(t, strings.Replace(bound, c.was, c.is, 1)), 60, 9)
		o.settles()
		for _, k := range []string{"f9", "f10"} {
			o.press(k)
			if want := "main is the only group; " + c.how + " makes another"; o.message != want {
				t.Errorf("%s says %q, want %q", k, o.message, want)
			}
		}
	}
	o := overHub(t, set(t, bound), 60, 9)
	o.press("f6 d e v enter")
	o.settles()
	o.press("alt_r f9")
	if o.settles(); o.message != "" || o.groupOf(o.group).Name != "main" {
		t.Errorf("with two it says %q in %s", o.message, o.groupOf(o.group).Name)
	}
	o.press("f12")
	var rows []string
	if o.list != nil {
		for _, r := range o.list.view.Rows {
			if r.Depth < 2 {
				rows = append(rows, fmt.Sprint(r.Depth, " ", r.Cells[0].Text, ": ", r.Ends[0].Text))
			}
		}
	}
	if want := []string{"0 main: 1 tab, 1 pane", "1 tab 1: shown", "0 dev: 1 tab, 2 panes", "1 tab 1: shown"}; !slices.Equal(rows, want) {
		t.Errorf("the list is %+v", o.list)
	}
	if o.press("f12"); o.list != nil {
		t.Error("the key that opened the list leaves it open")
	}
}

// Each command that a script has too asks the server for that, by one message, of the pane with the focus or of its tab.
// Refused, it leaves all as it was and the strip says why; and done, the client shows what the tree is then, its own group
// for as long as there is one. One that has nothing to do says nothing.
func TestEachCommandOfAScriptsAsksForIt(t *testing.T) {
	cfg := set(t, "keys.nested = true\n"+paneKeys)
	for _, c := range []struct{ ahead, keys, asks, then, shows string }{
		{"", "alt_shift_h", "PaneSwap c, to a", "main: =(c*|(b/a)) d*; dev: =e*", "main"},
		{"alt_h", "alt_shift_l", "PaneSwap a, to c", "main: =(c|(b/a*)) d*; dev: =e*", "main"}, // the one that had the focus last
		{"", "alt_shift_k", "PaneSwap c, to b", "main: =(a|(c*/b)) d*; dev: =e*", "main"},
		{"", "alt_shift_j", "PaneSwap c, to b", "main: =(a|(c*/b)) d*; dev: =e*", "main"}, // round the edge
		{"alt_f", "alt_shift_j", "", "main: =(a|(b/c*))! d*; dev: =e*", "main"},           // where no other is seen
		{"", "alt_v", "TabLay, at 1, to c", "main: =(a|b|c*) d*; dev: =e*", "main"},
		{"alt_f", "alt_b", "TabLay, at 2, to c", "main: =(a/b/c*) d*; dev: =e*", "main"},
		{"", "alt_u", "TabLay, at 3, to c", "main: =((a|b)/c*) d*; dev: =e*", "main"},
		{"", "alt_m", "TabLay, at 4, to c", "main: =(c*|(a/b)) d*; dev: =e*", "main"},
		{"", "alt_a", "TabSync, at 1", "main: =(a|(b/c*))~ d*; dev: =e*", "main"},
		{"alt_a", "alt_a", "TabSync, at 0", "main: =(a|(b/c*)) d*; dev: =e*", "main"},
		{"", "alt_e n e w enter", "PaneSend c, to group new", "main: =(a|b*) d*; dev: =e*; new: =c*", "main"},
		{"", "alt_e d e v enter", "PaneSend c, to group dev", "main: =(a|b*) d*; dev: e* =c*", "main"},
		{"", "alt_e m a i n enter", "PaneSend c, to group main", "main: (a|b*) d* =c*; dev: =e*", "main"},
		{"alt_2", "alt_e n enter", "PaneSend d, to group n", "main: =(a|(b/c*)); dev: =e*; n: =d*", "main"},
		{"", "alt_y n e w enter", "TabMove, to group new", "main: =d*; dev: =e*; new: =(a|(b/c*))", "main"},
		{"", "alt_y d e v enter", "TabMove, to group dev", "main: =d*; dev: e* =(a|(b/c*))", "main"},
		{"f9", "alt_y m a i n enter", "TabMove, to group main", "main: (a|(b/c*)) d* =e*", "main"}, // its own gone
		{"", "alt_y m a i n enter", "", "main: =(a|(b/c*)) d*; dev: =e*", "main"},
		{"", "alt_e enter", "", "main: =(a|(b/c*)) d*; dev: =e*", "main"},
		{"", "alt_e x escape", "", "main: =(a|(b/c*)) d*; dev: =e*", "main"},
	} {
		names := map[uint32]string{}
		o := overHub(t, cfg, 81, 25)
		for _, k := range []string{"alt_r", "alt_d", "f1", "f6 d e v enter", "f11", "alt_1", c.ahead} {
			o.press(k)
			o.settles()
			o.hub.lettered(names)
		}
		// asks is what the client asked for since, by what its keys do
		asks := func() string {
			var all []string
			for _, m := range said(o.client) {
				m, ok := m.(*wire.Change)
				if !ok {
					continue
				}
				says := map[uint8]string{wire.PaneSwap: "PaneSwap", wire.PaneSend: "PaneSend", wire.TabLay: "TabLay", wire.TabSync: "TabSync", wire.TabMove: "TabMove"}[m.Do]
				if names[m.ID] != "" && m.Do != wire.TabLay && m.Do != wire.TabSync && m.Do != wire.TabMove {
					says += " " + names[m.ID]
				} else if m.ID != o.tab.ID {
					says += " of another tab"
				}
				if m.At != 0 || m.Do == wire.TabSync {
					says += fmt.Sprintf(", at %d", m.At)
				}
				if m.To != 0 {
					says += ", to " + names[m.To]
				}
				if m.Name != "" {
					says += ", to group " + m.Name
				}
				all = append(all, says)
			}
			return strings.Join(all, "; ")
		}
		was := o.hub.lettered(names)
		o.press(c.keys)
		if got := asks(); got != c.asks {
			t.Errorf("%s asks for %q, want %q", c.keys, got, c.asks)
			continue
		}
		if c.asks != "" {
			o.handle(&wire.Error{Text: "why not", N: o.numbers})
			o.settles()
			if frame, _ := o.term.last(); !strings.Contains(texts(frame, 81)[24], " why not") || o.hub.lettered(names) != was {
				t.Errorf("%s refused, the strip reads %q and the tree is %s", c.keys, texts(frame, 81)[24], o.hub.lettered(names))
			}
			o.press(c.keys)
		}
		o.settles()
		says := ""
		if c.keys == "alt_a" {
			says = map[string]string{"": "you type into all 3 panes now: alt_a stops it", "alt_a": "you type into one pane again"}[c.ahead]
		}
		if got := o.hub.lettered(names); got != c.then || o.groupOf(o.group).Name != c.shows || o.message != says {
			t.Errorf("behind %q, %s has the tree be\n%s\nwant\n%s\nthe client showing %s and saying %q", c.ahead, c.keys, got, c.then, o.groupOf(o.group).Name, o.message)
		}
	}
}

// What a client is attached to is the panes it shows and no more, each at the size of its place here,
// told once; and each is in the frame there, with the borders between them, and that they are synced on the
// strip, whatever is done to the tree, by it or another client, and whatever its window's size
func TestAClientIsAttachedToThePanesItShows(t *testing.T) {
	cfg := set(t, "keys.nested = true\n"+paneKeys)
	keys := strings.Fields("f1 f2 alt_right alt_t alt_r alt_r alt_d alt_d alt_h alt_l alt_k alt_j ctrl_alt_h ctrl_alt_l ctrl_alt_k ctrl_alt_j alt_f alt_o alt_s f3 f5 f9 f11 x " +
		"alt_shift_h alt_shift_l alt_shift_k alt_shift_j alt_v alt_b alt_u alt_m alt_a")
	most, alone, fills, synced := 0, 0, 0, 0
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
			switch n := rng.IntN(13); {
			case n == 0:
				o.term.w, o.term.h, what = 1+rng.IntN(90), 1+rng.IntN(30), "a size"
				o.event(terminal.Event{Type: terminal.EventResize, Width: o.term.w, Height: o.term.h})
			case n == 1 && len(o.hub.groups) < 3:
				o.press("f6 g enter")
				o.hub.last += 7
			case n == 3:
				what = []string{"alt_e", "alt_y"}[rng.IntN(2)] + []string{" g", " m a i n", " h"}[rng.IntN(3)] + " enter"
				o.press(what)
			case n == 2: // another client's doing, some of it what this one shows
				all := o.hub.tells(0)
				p, tab := all.Panes[rng.IntN(len(all.Panes))].ID, all.Tabs[rng.IntN(len(all.Tabs))].ID
				what = "another's"
				switch rng.IntN(5) {
				case 3:
					o.hub.changes(&wire.Change{Do: wire.TabSync, ID: tab, Place: wire.Place{At: rng.IntN(2)}})
				case 4:
					o.hub.changes(&wire.Change{Do: wire.TabLay, ID: tab, Place: wire.Place{At: 1 + rng.IntN(3)}})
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
			bare := cfg.Strip.Row == config.RowTabs && len(g.tabs) < 2 && !tab.sync // a synced one's is never
			at := o.area(bare)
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
				if bare && (y == 0 && cfg.Strip.Top || y == o.term.h-1 && !cfg.Strip.Top) {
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
			if strip := texts(frame, o.term.w)[map[bool]int{false: o.term.h - 1}[cfg.Strip.Top]]; tab.sync {
				if synced++; !strings.Contains(strip, "=") && o.message == "" && o.term.w > 12 {
					t.Fatalf("seed %d, step %d, %s: %v\nis synced, and the strip reads %q", seed, step, what, o.hub, strip)
				}
			} else if !bare && strings.Contains(strip, "=") && !slices.ContainsFunc(g.tabs, func(t *hubTab) bool { return t.sync }) {
				t.Fatalf("seed %d, step %d, %s: %v\nhas no synced tab, and the strip reads %q", seed, step, what, o.hub, strip)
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
	if most < 5 || alone < 50 || fills < 100 || synced < 500 {
		t.Errorf("%d panes at most were shown, %d tabs had no room for theirs, %d were filled and %d synced: too few to tell", most, alone, fills, synced)
	}
}

// Keys typed behind a command that moves the focus reach the pane that has it then, however late the
// server answers: each client whose keys come all at once has them where one has that waits for each
// answer, and leaves the tree as that does
func TestKeysReachThePaneTheFocusComesTo(t *testing.T) {
	cfg := set(t, "keys.nested = true\n"+paneKeys)
	moves := strings.Fields("f1 alt_right alt_left alt_t alt_1 alt_2 alt_r alt_d alt_h alt_l alt_k alt_j alt_f alt_o alt_s alt_w f3 f4 f5 f9 f11 f2 alt_shift_left " +
		"alt_shift_h alt_shift_l alt_shift_k alt_shift_j alt_v alt_b alt_u alt_m alt_a")
	typed, moved, came := 0, 0, 0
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
		if came += len(late.hub.typed); !slices.Equal(late.hub.typed, prompt.hub.typed) || late.hub.String() != prompt.hub.String() {
			t.Fatalf("seed %d: answered late the keys reach\n%q\nof %v; waited for each\n%q\nof %v", seed, late.hub.typed, late.hub, prompt.hub.typed, prompt.hub)
		}
	}
	if typed < 5000 || moved < 3000 || came < 3000 {
		t.Errorf("%d keys were typed behind %d moves, and %d came: too few to tell", typed, moved, came)
	}
}

// A frame of a tab with four panes is each one's own frame in its place, cell for cell and by what
// each cluster's number names: text, a selection, history scrolled back, and the mode; and as one of
// them writes no cell but its own is another
func TestAFrameOfFourPanesIsEachOnesOwn(t *testing.T) {
	cfg := set(t, "keys.nested = true\npointer.nested = \"alterm\"\n"+paneKeys)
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
		o := overHub(t, set(t, "keys.nested = true\n"+text+paneKeys), 21, 9)
		o.press("alt_r")
		o.settles()
		frame, _ := o.term.last()
		if got := [2]terminal.Cell{frame[10], frame[7*21+10]}; got != want { // of two panes the second has the focus
			t.Errorf("%q: the border is %+v, want %+v", text, got, want)
		}
	}
}

// Nested, a band is half a cell across where the terminal has 256 colors or more, and on one of fewer, as a console,
// or with none asked for a whole one from end to end: a blank in reverse, which any terminal has. A kind for the
// lines nested alone goes ahead of it, and the window has the band whatever that is.
func TestABandNestedIsAsTheTerminalHasIt(t *testing.T) {
	const band, nested = "[panes]\nfocused = { kind = \"band\" }\n", "[panes]\nfocused = { kind = \"band\", nested = \"half\" }\n"
	for _, c := range []struct {
		text    string
		mode    terminal.ColorMode
		window  bool
		across  rune
		reverse bool
	}{
		{band, terminal.ColorModeTrueColor, false, '▄', false}, {band, terminal.ColorMode256, false, '▄', false},
		{band, terminal.ColorMode16, false, ' ', true}, {band, terminal.ColorModeNone, false, ' ', true},
		{nested, terminal.ColorMode16, false, '▄', false}, {nested, terminal.ColorMode16, true, 0xf0107, false},
	} {
		d := newDesk(21, 10)
		d.depth = c.mode
		var on terminal.Terminal = d.fake
		if c.window {
			on = d
		}
		o := &over{t: t, hub: newHub(), term: d.fake}
		o.client = newClient(on, io.Discard, set(t, "keys.nested = true\n"+c.text+paneKeys))
		o.hub.serves(o.client, Ask{})
		o.settles()
		o.press("alt_d")
		o.settles()
		at := o.focus.pane.Place // the lower one's, below its line
		frame, _ := o.term.last()
		for x, got := range frame[(at.Y-1)*21:][:21] {
			if got.Rune != c.across || got.Attrs&terminal.AttrReverse != 0 != c.reverse {
				t.Fatalf("%q, of colors %d, in a window %v: cell %d of the line across is %q, %+v, want %q", c.text, c.mode, c.window, x, got.Rune, got, c.across)
			}
		}
	}
}

// A client that starts shows the group shown last, or the one asked for, with a session of it its
// pane given the focus, and has the panes take its sizes though it typed nothing; it starts a session
// where there is no group or it is asked to; and it shows none that is not there
func TestAClientStartsWhereItIsAsked(t *testing.T) {
	cfg := set(t, "keys.nested = true\n"+paneKeys)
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
	said(c) // the colors it draws in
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
	o := overHub(t, set(t, "keys.nested = true\n"+paneKeys), 80, 25)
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
		c, m := newClient(newFake(80, 25), io.Discard, unthemed()), whole()
		if breaks(m); (c.handle(m) == nil) != strings.HasPrefix(what, "nothing") {
			t.Errorf("%s: the client takes it or ends otherwise than it should", what)
		}
	}
}

// ofPanes is a client over a hub with the panes of its tab as the keys split them, and whose program
// asks for the pointer: the first, the third and so on
func ofPanes(t testing.TB, cfg config.Config, w, h int, keys string) *over {
	o := overHub(t, cfg, w, h, func(o *over) {
		o.hub.first = func(id uint32, at size) *wire.Update {
			u := update(id, 1, at[0], at[1], make([]core.Cell, at[0]*at[1]), core.ModeCursorVisible)
			if id%2 == 1 {
				u.State.Modes |= core.ModeMouseDrag
			}
			return u
		}
	})
	for _, k := range strings.Fields(keys) {
		o.press(k)
		o.settles()
	}
	return o
}

// What a button does
const goesDown, goesOn, goesUp = terminal.MouseActionPress, terminal.MouseActionDrag, terminal.MouseActionRelease

// button has the left button do that at a cell
func (o *over) button(x, y int, act terminal.MouseAction) {
	o.event(pointer(x, y, terminal.MouseBtnLeft, act, 0))
}

// A press is the pane's that the frame shows under it: one with the focus has it, where its program asks
// for the pointer, by that one's own cells; any other gets the focus, and its program is told nothing.
// One on the strip shows the tab that stands there, and one on a line or beside the tabs does nothing.
// Where the terminal keeps the pointer no press is any's but the focused pane's program's.
func TestAPressIsThePanesItIsOn(t *testing.T) {
	const strip = "[strip]\ntab = { text = \"{number}{number}{number}\" }\n" // each cell of a tab says which it is
	for _, set1 := range []string{"pointer.nested = \"alterm\"\n" + strip, "pointer.nested = \"alterm\"\n" + strip + "row = \"tabs\"\nat = \"top\"\nalign = \"center\"\n", "pointer.nested = \"terminal\"\n" + strip} {
		o := ofPanes(t, set(t, "keys.nested = true\n"+set1+paneKeys), 33, 11, "f1 f1 alt_1 alt_r alt_d alt_h alt_d")
		alterms, focused, theirs, tabs := o.cfg.Pointer == config.PointerAlterm, 0, 0, 0
		home, g := o.tab.ID, o.hub.groups[0]
		for y := range o.term.h {
			for x := range o.term.w {
				frame, _ := o.term.last()
				at, focus := frame[y*o.term.w+x], o.focus.id
				o.hub.pointed = nil
				for _, act := range []terminal.MouseAction{goesDown, goesUp} {
					o.button(x, y, act)
				}
				o.settles()
				want, asked, shown := focus, []string(nil), home
				if s := o.paneAt(x, y); s != nil {
					p := s.pane.Place
					switch {
					case s.id == focus && (focus%2 == 1 || !alterms): // a terminal reports what is asked for alone
						asked = []string{fmt.Sprintf("%d Left down at %d,%d", focus, x-p.X, y-p.Y), fmt.Sprintf("%d Left up at %d,%d", focus, x-p.X, y-p.Y)}
						theirs++
					case alterms:
						want = s.id
						focused++
					}
				} else if strip := y == 0 && o.cfg.Strip.Top || y == o.term.h-1 && !o.cfg.Strip.Top; strip == strings.ContainsRune("│─├┤┬┴┼", at.Rune) {
					t.Fatalf("%q: a press at %d,%d, %q, is no pane's", set1, x, y, at.Rune)
				} else if strip && alterms && at.Rune >= '1' && at.Rune <= '3' {
					shown = g.tabs[at.Rune-'1'].id
				}
				if !slices.Equal(o.hub.pointed, asked) || g.Shown != shown || shown == home && o.focus.id != want {
					t.Fatalf("%q: a press at %d,%d, %q, with the focus at %d, tells the programs %q, shows tab %d and focuses %d; want %q, %d and %d", set1, x, y, at.Rune, focus,
						o.hub.pointed, g.Shown, o.focus.id, asked, shown, want)
				}
				if shown != home {
					tabs++
					o.hub.changes(&wire.Change{Do: wire.TabShow, ID: home})
					o.sent = append(o.sent, o.hub.tells(0))
					o.settles()
				}
			}
		}
		if theirs == 0 || alterms && (focused < 200 || tabs != 6) {
			t.Errorf("%q: %d presses moved the focus, %d were a program's and %d showed a tab: too few to tell", set1, focused, theirs, tabs)
		}
	}
}

// A border held goes where the pointer goes, as far as the panes beside it each keep a cell, and no other
// of its split does, whether the server answers at once or late: then but for where the pointer is by the
// time it does, it asks for nothing between
func TestABorderGoesWithThePointer(t *testing.T) {
	cfg, moves := set(t, "pointer.nested = \"alterm\"\nkeys.nested = true\n"+paneKeys), 0
	for seed := range uint64(200) {
		rng := rand.New(rand.NewPCG(seed, 71))
		o := ofPanes(t, cfg, 30+rng.IntN(40), 12+rng.IntN(20), "alt_r")
		for range 1 + rng.IntN(5) {
			o.press([]string{"alt_r", "alt_d", "alt_h", "alt_k", "alt_h alt_d"}[rng.IntN(5)])
			o.settles()
		}
		k := rng.IntN(len(o.frame.Borders))
		b := o.frame.Borders[k]
		x, y := b.X+rng.IntN(b.W), b.Y+rng.IntN(b.H)
		held := func(to int, waits bool) int { // where the border is once the pointer is there
			if b.Upright {
				o.button(to, rng.IntN(o.term.h), goesOn)
			} else {
				o.button(rng.IntN(o.term.w), to, goesOn)
			}
			if waits {
				o.settles()
			}
			if at := o.frame.Borders[k]; b.Upright {
				return at.X
			} else {
				return at.Y
			}
		}
		o.button(x, y, goesDown)
		first, last := held(-50, true), held(500, true)
		panes := len(o.panes)
		for range 8 {
			to := rng.IntN(max(o.term.w, o.term.h))
			if got, want := held(to, true), min(max(to, first), last); got != want {
				t.Fatalf("seed %d: %v, held at %d the border is at %d, want %d of %d to %d", seed, o.hub, to, got, want, first, last)
			}
			moves++
		}
		for _, p := range o.panes {
			if p.pane.Place.W < 1 || p.pane.Place.H < 1 || len(o.panes) != panes {
				t.Fatalf("seed %d: %v leaves pane %d at %+v", seed, o.hub, p.id, p.pane.Place)
			}
		}
		for n := range 40 { // all at once
			held(first+n%max(last-first, 1), false)
		}
		if held(first, false); len(o.queue) > 1 {
			t.Fatalf("seed %d: %d places of the pointer wait for one answer", seed, len(o.queue))
		}
		if o.settles(); held(first, true) != first {
			t.Fatalf("seed %d: answered late the border is not at %d", seed, first)
		}
		o.button(x, y, goesUp)
		was := o.hub.String()
		if held(last, true); o.hub.String() != was || o.grab != grabNone {
			t.Fatalf("seed %d: let go of, the border follows the pointer", seed)
		}
	}
	if moves < 1000 {
		t.Errorf("%d moves: too few to tell", moves)
	}
}

// The wheel is the pane's that it is over, whose focus it does not ask for: that one's program has it
// where it asks, by its own cells, and else that one's history scrolls. On the strip or a line it is the
// focused pane's.
func TestTheWheelIsThePanesItIsOver(t *testing.T) {
	o := ofPanes(t, set(t, "pointer.nested = \"alterm\"\nkeys.nested = true\n"+paneKeys), 41, 12, "alt_r alt_d f2 alt_d") // the first beside two, the last with the focus
	for _, s := range o.panes[1:] {
		s.screen.State.Lines, s.screen.State.History, s.screen.State.Modes = 50, 50, 0
	}
	back := func() (of [3]int) {
		for i, s := range o.panes {
			of[i] = s.screen.Back
		}
		return of
	}
	wheel := func(x, y int) { o.event(pointer(x, y, terminal.MouseBtnWheelUp, goesDown, 0)) }
	theirs := func(what string, want ...string) {
		t.Helper()
		o.asked()
		if !slices.Equal(o.hub.pointed, want) || o.focus != o.panes[2] || len(o.asks) > 0 {
			t.Errorf("%s: the programs are told %q, want %q, and the focus is at %d", what, o.hub.pointed, want, o.focus.id)
		}
		o.hub.pointed = nil
	}
	wheel(3, 4)
	theirs("over the first", fmt.Sprintf("%d WheelUp down at 3,4", o.panes[0].id))
	o.panes[1].screen.State.Modes = core.ModeMouseClick
	wheel(25, 2)
	theirs("over the second", fmt.Sprintf("%d WheelUp down at 4,2", o.panes[1].id))
	o.panes[1].screen.State.Modes = 0
	wheel(25, 2)
	if theirs("over the second, whose program does not ask"); back() != [3]int{0, 3, 0} {
		t.Errorf("the views are %v lines back", back())
	}
	wheel(25, 8)
	wheel(20, 3) // the line between
	wheel(2, 11) // the strip
	if theirs("over the third, a line and the strip"); back() != [3]int{0, 3, 9} {
		t.Errorf("the views are %v lines back", back())
	}
}

// What a button held does is the pane's that its press was on, wherever the pointer goes: a press on one
// without the focus begins a selection there as it brings that, whose drag ends at the pane's edge, and
// the drags and the release of one that a program took are told that at its nearest cell
func TestAButtonHeldIsThePanesItsPressWasOn(t *testing.T) {
	o := ofPanes(t, set(t, "pointer.nested = \"alterm\"\nkeys.nested = true\n"+paneKeys), 41, 12, "alt_r alt_h") // 1* | 3
	first, second := o.panes[0], o.panes[1]
	second.screen.State.Modes = core.ModeCursorVisible
	o.button(25, 0, goesDown)
	o.button(2, 1, goesOn) // over the first
	o.settles()
	if want := (view.Selection{Start: view.Spot{X: 4}, End: view.Spot{Line: 1}}); o.focus != second || second.sel == nil || first.sel != nil || second.sel.cells != want {
		t.Fatalf("a drag from the second pane selects %+v there and %v in the first, the focus at %d; want %+v", second.sel, first.sel, o.focus.id, want)
	}
	o.button(2, 1, goesUp)
	o.settles()
	if second.sel == nil || second.sel.drag || second.sel.text != "\n" || o.hub.pointed != nil {
		t.Errorf("let go of over the first the selection is %+v, and the program there is told %q", second.sel, o.hub.pointed)
	}
	o.button(4, 1, goesDown) // which brings the focus
	o.button(4, 1, goesOn)
	o.button(4, 1, goesUp)
	o.settles()
	if o.focus != first || o.hub.pointed != nil {
		t.Errorf("the press that brings pane %d the focus tells its program %q", o.focus.id, o.hub.pointed)
	}
	o.button(4, 1, goesDown)
	o.button(30, 3, goesOn)
	o.button(30, 11, goesUp)
	o.settles()
	if want := []string{"1 Left down at 4,1", "1 Left on at 19,3", "1 Left up at 19,10"}; !slices.Equal(o.hub.pointed, want) || o.focus != first {
		t.Errorf("held out of its pane the program is told %q, want %q", o.hub.pointed, want)
	}

	// A press in one pane and one at the same cell of another are no double press
	o.button(4, 5, goesDown)
	o.button(4, 5, goesUp)
	first.screen.State.Modes = 0
	for _, x := range []int{4, 25} {
		o.button(x, 5, goesDown)
		o.button(x, 5, goesUp)
	}
	o.settles()
	if first.sel != nil || second.sel != nil {
		t.Errorf("a press in each pane selects %+v and %+v", first.sel, second.sel)
	}

	// One held as another client hides its pane ends there
	o.press("f1 alt_left alt_h")
	o.settles()
	first, second = o.panes[0], o.panes[1]
	first.screen.State.Modes = 0
	o.button(3, 1, goesDown)
	o.button(6, 1, goesOn)
	for i, tab := range slices.Backward(slices.Clone(o.hub.groups[0].tabs)) {
		o.hub.changes(&wire.Change{Do: wire.TabShow, ID: tab.id})
		o.sent = append(o.sent, o.hub.tells(0))
		if o.settles(); i > 0 {
			o.button(7, 2, goesOn)
			o.button(7, 2, goesUp)
		}
	}
	if first.sel == nil || first.sel.drag || first.sel.cells != (view.Selection{Start: view.Spot{Line: 1, X: 3}, End: view.Spot{Line: 1, X: 6}}) {
		t.Errorf("its pane back, what a drag selected as that was hidden is %+v", first.sel)
	}
	second = o.panes[1]

	// The middle one pastes there, in a window
	o.desktop = &desk{fake: o.term, boards: [2]string{terminal.SelectionPrimary: "a text"}}
	o.event(pointer(25, 2, terminal.MouseBtnMiddle, goesDown, 0))
	for len(o.term.events) > 0 {
		o.event(<-o.term.events)
	}
	o.event(pointer(25, 2, terminal.MouseBtnMiddle, goesUp, 0))
	o.settles()
	if want := fmt.Sprintf("%d:a text", second.id); o.focus != second || !slices.Equal(o.hub.typed, []string{want}) {
		t.Errorf("the middle button on the second pane pastes %q, want %q", o.hub.typed, want)
	}

	// The pane goes as a button is held in it
	o.button(25, 2, goesDown)
	o.settles()
	o.sent = append(o.sent, o.hub.ends(0, second.id)...)
	o.settles()
	o.hub.pointed = nil
	o.button(5, 2, goesOn)
	o.button(5, 2, goesUp)
	if o.settles(); o.hub.pointed != nil || first.sel != nil || o.held != nil || o.grab != grabNone {
		t.Errorf("a button held in a pane that is gone tells %q and selects %+v", o.hub.pointed, first.sel)
	}
}

// The link under the pointer is shown and opened in whichever pane it is
func TestALinkIsShownInThePaneUnderThePointer(t *testing.T) {
	o := ofPanes(t, set(t, "pointer.nested = \"alterm\"\nkeys.nested = true\n"+paneKeys), 41, 12, "alt_r alt_h") // 1* | 3
	for i, s := range o.panes {
		s.linked, s.uris = true, map[uint32]string{1: fmt.Sprintf("x://%d", i)}
		s.screen.Extras = slices.Repeat([]core.Extra{{Link: 1}}, len(s.screen.Cells))
	}
	for i, x := range []int{25, 3, 25} {
		i = 1 - i%2
		o.event(pointer(x, 2, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
		o.settles()
		if text, _ := stripOf(o.term); text != fmt.Sprintf(" x://%d", i) || o.panes[i].pane.Link != 1 || o.panes[1-i].pane.Link != 0 {
			t.Fatalf("the pointer over pane %d the strip shows %q, and the links are %d and %d", i, text, o.panes[0].pane.Link, o.panes[1].pane.Link)
		}
	}
	o.event(pointer(25, 2, terminal.MouseBtnLeft, goesDown, terminal.ModCtrl))
	if o.settles(); o.message != notOpened+"x is not in links.schemes" || o.focus != o.panes[1] {
		t.Errorf("a click on it says %q, the focus at pane %d", o.message, o.focus.id)
	}
	o.event(pointer(20, 2, terminal.MouseBtnNone, terminal.MouseActionMove, 0)) // the line
	if o.settles(); o.lit != nil || o.panes[1].pane.Link != 0 {
		t.Error("off every pane a link is shown still")
	}
}

// The terminal is asked for the pointer as any pane shown has it: where alterm has the pointer
func TestThePointerIsReportedForAnyPane(t *testing.T) {
	const click, drags, moves = terminal.MouseModeClick, terminal.MouseModeDrag, terminal.MouseModeMotion
	for pointer, want := range map[string][3]terminal.MouseMode{"alterm": {click | drags, click | drags | moves, click | drags}, "terminal": {click | drags, 0, 0}} {
		o := ofPanes(t, set(t, "keys.nested = true\npointer.nested = \""+pointer+"\"\n"+paneKeys), 41, 12, "alt_r alt_h")
		got := [3]terminal.MouseMode{o.term.mode()}
		for i, modes := range []core.Mode{core.ModeMouseMotion, 0} {
			o.panes[0].screen.State.Modes = core.ModeCursorVisible
			u := update(o.panes[1].id, uint32(2+i), 20, 11, make([]core.Cell, 20*11), modes)
			o.handle(arrives(u))
			o.handle(arrives(update(o.panes[0].id, uint32(2+i), 20, 11, make([]core.Cell, 20*11), core.Mode(i))))
			got[1+i] = o.term.mode()
		}
		if got != want {
			t.Errorf("pointer = %q: the terminal reports %v, want %v", pointer, got, want)
		}
	}
}

// group_find shows, as a text is typed, the group that has it: one named so ahead of one whose name begins
// with it, that ahead of any other, and of those alike the next after the one shown; and that group as the
// text is taken
func TestAGroupIsFoundByAPartOfItsName(t *testing.T) {
	cfg := set(t, "keys.nested = true\n"+paneKeys)
	for _, c := range []struct{ typed, want string }{
		{"l", "logs"}, {"lo", "logs"}, {"loc", "local"}, {"local", "local"}, {"o", "remote"}, {"rem", "remote"}, {"REM", ""}, {"D", "Dev"}, {"d", "Dev"}, {"dev", "Dev"},
		{"dev2", "a dev2"}, {"v2", "a dev2"}, {"none", ""}, {"", ""},
	} {
		o := overHub(t, cfg, 60, 5)
		o.press("f7 l o c a l enter")
		o.settles()
		for _, name := range []string{"remote", "logs", "Dev", "a dev2"} {
			o.press("f6")
			o.typed(terminal.Event{Text: name})
			o.press("enter")
			o.settles()
		}
		o.press("f9") // to the first
		o.settles()
		o.press("alt_g")
		o.typed(terminal.Event{Text: c.typed})
		o.settles()
		got, _ := stripOf(o.term)
		if want := strings.TrimRight(" find group: "+c.typed+"  "+c.want, " "); got != want {
			t.Errorf("%q typed the strip shows %q, want %q", c.typed, got, want)
		}
		o.press("enter")
		o.settles()
		says, want := "", cmp.Or(c.want, "local")
		if c.want == "" && c.typed != "" {
			says = "no group " + c.typed
		}
		if g := o.groupOf(o.group); g.Name != want || o.message != says || o.typing != nil {
			t.Errorf("%q taken the group is %s and the strip says %q, want %s and %q", c.typed, g.Name, o.message, want, says)
		}
	}
}

// Behind one prefix the key of a command that repeats does it again each time it is pressed, or held, within its time of
// the one before, whichever of those commands that is; and any other key, or that one later, is as with no prefix: the
// program's, a chord, or the prefix again. The strip says that it leads for as long as it does.
func TestAKeyRepeatsBehindOnePrefix(t *testing.T) {
	cfg := set(t, "keys.nested = true\nkeys.repeats = [\"layout.border_left\", \"layout.border_right\", \"program.lock\", \"group.new\"]\nkeys.repeat_time = 300\n[programs]\nlock = { run = [\"a\"], place = \"background\" }\n"+
		"[keys.layout]\nborder_left = \"prefix H\"\nborder_right = \"prefix L\"\nrotate = \"prefix r\"\nswap_left = \"alt_h\"\n[keys.program]\nlock = \"prefix x\"\n[keys.group]\nnew = \"prefix g\"\n")
	const none, leads, repeats = 0, 1, 2
	steps, ends, held := 0, 0, 0
	for seed := range uint64(200) {
		synctest.Test(t, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, 61))
			o := overHub(t, cfg, 81, 12, func(o *over) {
				first := o.hub.first
				o.hub.first = func(id uint32, at size) *wire.Update { // the program asks for its keys' releases, and a key held is told as such
					u := first(id, at)
					u.State.Keys = keyReleases * uint8(seed%2)
					return u
				}
			})
			o.start(nil, wire.Place{Side: wire.SideRight, To: o.focus.id}, "", nil)
			o.settles()
			if o.release {
				o.reports = terminal.KeyReportFull | terminal.KeyReportReleases
			}
			var did []string
			// does is what the client does of an event: what it has the server do, or the program read
			does := func(ev terminal.Event) string {
				o.event(ev)
				o.draw()
				says := ""
				for _, m := range said(o.client) {
					switch is := m.(type) {
					case *wire.Input:
						says += "typed " + is.Event.Text
					case *wire.Change:
						says += map[uint8]string{wire.SplitShare: "a step", wire.TabRotate: "rotated", wire.PaneSwap: "swapped"}[is.Do]
					}
					o.sent = append(o.sent, o.hub.takes(m)...)
				}
				o.settles()
				return says
			}
			state, last := none, time.Now()
			key, down := "H", terminal.Event{Action: terminal.KeyRepeat} // the one that is, none yet
			for range 60 {
				if state == repeats && time.Since(last) >= 300*time.Millisecond {
					state = none
					ends++
				}
				ev, want := terminal.Event{}, ""
				if state == repeats && (key == "H" || key == "L") && rng.IntN(4) == 0 { // held on
					if ev = stroke(t, key); o.release {
						ev.Action = terminal.KeyRepeat
					}
					held++
				} else {
					if down.Action == terminal.KeyPress { // it comes up ahead of the next
						down.Action = terminal.KeyRelease
						if o.event(down); len(said(o.client)) > 1 {
							t.Fatalf("seed %d: behind %q the release does something", seed, did)
						}
					}
					key = []string{"ctrl_b", "ctrl_b", "H", "H", "H", "L", "r", "a", "alt_h"}[rng.IntN(9)]
					ev = stroke(t, key)
					down = ev
				}
				was := state
				switch {
				case key == "ctrl_b" && was == leads: // which is the program's
					state, want = none, "typed "
				case key == "ctrl_b":
					state = leads
				case was != none && (key == "H" || key == "L"):
					state, last = repeats, time.Now()
					if _, shares := moved(o.tab.Parts, o.area(false), o.focus.id, map[string]int{"H": toLeft, "L": toRight}[key], 5); shares != nil {
						want = "a step"
						steps++
					}
				case was == leads && key == "r":
					state, want = none, "rotated"
				case was == leads: // no command's: dropped
					state = none
				case key == "alt_h":
					state, want = none, "swapped"
				default:
					state, want = none, "typed "+key
				}
				did = append(did, key)
				if got := does(ev); got != want {
					t.Fatalf("seed %d: behind %q the last does %q, want %q", seed, did, got, want)
				}
				for d := time.Duration(rng.IntN(8)) * 50 * time.Millisecond; d > 0; d -= 50 * time.Millisecond {
					time.Sleep(50 * time.Millisecond)
					select {
					case <-o.tires.C:
						o.tired()
						o.draw()
					default:
					}
				}
				frame, _ := o.term.last()
				if shows, is := strings.Contains(texts(frame, 81)[11], "ctrl_b"), state == leads || state == repeats && time.Since(last) < 300*time.Millisecond; shows != is {
					t.Fatalf("seed %d: behind %q the strip says that the prefix leads %v", seed, did, shows)
				}
			}
		})
	}
	if steps < 1500 || ends < 200 || held < 300 {
		t.Errorf("%d steps, %d ends by the time and %d keys held: too few to tell", steps, ends, held)
	}
	synctest.Test(t, func(t *testing.T) { // the time is from when the last step was done
		o := overHub(t, cfg, 81, 12)
		o.start(nil, wire.Place{Side: wire.SideRight, To: o.focus.id}, "", nil)
		o.settles()
		o.press("ctrl_b H")
		o.asked()
		time.Sleep(2 * time.Second)
		<-o.tires.C
		o.tired()
		o.press("H a") // over what is not done yet
		if o.asked(); len(o.hub.typed) != 0 {
			t.Errorf("%q is typed ahead of the server's word", o.hub.typed)
		}
		o.settles()
		if len(o.hub.typed) != 1 || !strings.HasSuffix(o.hub.typed[0], ":a") {
			t.Errorf("behind a step that took long H and a are %q", o.hub.typed)
		}
		p := play(cfg, false) // over a view scrolled back, whose keys need none
		p.start(nil, wire.Place{Side: wire.SideRight, To: p.focus.id}, "", nil)
		p.serve()
		for _, k := range []string{"ctrl_b", "page_up", "ctrl_b", "H", "page_up"} {
			p.event(stroke(t, k))
			p.serve()
		}
		if at := &p.focus.screen; at.Back != 2*p.page(p.focus) || p.leading {
			t.Errorf("behind a step the view is scrolled back by %d lines, the prefix leading %v", at.Back, p.leading)
		}
		o.press("ctrl_b g H")
		if o.settles(); o.typing == nil || o.typing.text != "H" || o.leading {
			t.Error("a text typed has not every key behind a command that repeats")
		}
	})
}

// A pane that is not shown changes, among so many: its tree is taken, the strip has it, and a frame is drawn
func BenchmarkTree(b *testing.B) {
	for _, tabs := range []int{1, 25, 250} {
		b.Run(fmt.Sprint(4*tabs, " panes"), func(b *testing.B) {
			all := &wire.Tree{Order: []uint32{1}, Groups: []wire.Group{{ID: 1, Shown: 1, Name: "main"}}}
			for n := uint32(1); n <= uint32(tabs); n++ { // each side by side, as a split numbered past any pane
				tab := wire.Tab{ID: n, Focus: 4 * n, Parts: []wire.Part{{ID: 1<<20 + n, Of: 4}}}
				for id := 4*n - 3; id <= 4*n; id++ {
					tab.Parts = append(tab.Parts, wire.Part{ID: id, Share: wire.Whole / 4})
					all.Panes = append(all.Panes, wire.Pane{ID: id, Program: "bash", Title: fmt.Sprint("title ", id)})
				}
				all.Tabs, all.Groups[0].Tabs = append(all.Tabs, tab), append(all.Groups[0].Tabs, n)
			}
			term := newFake(240, 66)
			term.keep = false
			c := newClient(term, io.Discard, unthemed())
			if err := c.handle(arrives(all)); err != nil {
				b.Fatal(err)
			}
			for _, s := range c.panes {
				at := s.pane.Place
				c.handle(arrives(update(s.id, 0, at.W, at.H, make([]core.Cell, at.W*at.H), 0)))
			}
			c.draw()
			var told [2][]byte
			for i := range told {
				_, told[i], _, _ = wire.Next(wire.Append(nil, &wire.Tree{Order: all.Order, Panes: []wire.Pane{{ID: 4 * uint32(tabs), Program: "bash", Title: fmt.Sprint("another ", i), Wrote: true}}}))
			}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				m, err := wire.Parse(wire.TypeTree, told[i&1])
				if err == nil {
					err = c.handle(m)
				}
				if err != nil {
					b.Fatal(err)
				}
				c.draw()
				c.out = c.out[:0]
			}
		})
	}
}
