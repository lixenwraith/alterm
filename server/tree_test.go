//go:build linux || freebsd

package server

import (
	"fmt"
	"io"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// String is t as the tests below have it: each group by its name, its tabs by their numbers,
// * behind the one shown and ' behind the one before, and in each its panes, the focus in < >
// or, filling the tab, in << >>. A split's parts lie side by side at a |, one above another at
// a /, each behind its share in 64ths but where they are halves. Behind all are the pins, a pane at its place.
func (t *tree) String() string {
	var b strings.Builder
	var write func(tb *tab, i int) int
	write = func(tb *tab, i int) int {
		p := tb.Parts[i]
		if p.Of == 0 {
			switch {
			case p.ID != tb.Focus:
				fmt.Fprint(&b, p.ID)
			case tb.Fill:
				fmt.Fprintf(&b, "<<%d>>", p.ID)
			default:
				fmt.Fprintf(&b, "<%d>", p.ID)
			}
			return i + 1
		}
		b.WriteByte('(')
		i++
		for k := range p.Of {
			if k > 0 {
				b.WriteString(map[bool]string{false: "|", true: "/"}[p.Down])
			}
			if share := tb.Parts[i].Share; share != wire.Whole/2 {
				fmt.Fprintf(&b, "%v:", float64(share)/(wire.Whole/64))
			}
			i = write(tb, i)
		}
		b.WriteByte(')')
		return i
	}
	for i, g := range t.Groups {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(g.Name + ":")
		for _, tb := range g.Tabs {
			fmt.Fprintf(&b, " %d%s=", tb.ID, map[uint32]string{g.Shown: "*", g.Before: "'"}[tb.ID])
			write(tb, 0)
		}
	}
	for i, id := range t.Pins {
		if id != 0 {
			fmt.Fprintf(&b, " %d@%d", id, i+1)
		}
	}
	return b.String()
}

// step is a pane put at a place, or a change, and the tree after it, or why it is refused
type step struct {
	put  uint32 // the pane, 0 for the change, and closed, where that is not 0
	sow  bool   // put with no one to see it
	end  uint32
	at   wire.Place
	do   wire.Change
	want string
}

func in(group string) wire.Place             { return wire.Place{Name: group} }
func by(side uint8, pane uint32) wire.Place  { return wire.Place{Side: side, To: pane} }
func change(do uint8, id uint32) wire.Change { return wire.Change{Do: do, ID: id} }
func to(do uint8, id, to uint32, at int) wire.Change {
	return wire.Change{Do: do, ID: id, Place: wire.Place{To: to, At: at}}
}

// What each change does is what the messages say of it, and one that names what is gone or
// has no place is refused with nothing done
func TestAChangeDoesWhatIsSaidOfIt(t *testing.T) {
	const left, right, above, below = wire.SideLeft, wire.SideRight, wire.SideAbove, wire.SideBelow
	for name, steps := range map[string][]step{
		"a session started at no place": {
			{put: 1, want: "main: 1*=<1>"},
			{put: 2, want: "main: 1'=<1> 2*=<2>"},
			{put: 3, at: in("dev"), want: "main: 1'=<1> 2*=<2>; dev: 3*=<3>"},
			{put: 4, at: in("dev"), want: "main: 1'=<1> 2*=<2>; dev: 3'=<3> 4*=<4>"},
			{put: 5, at: wire.Place{To: 1, At: 1}, want: "main: 5*=<5> 1=<1> 2'=<2>; dev: 3'=<3> 4*=<4>"},
			{put: 6, at: wire.Place{To: 3}, want: "no group 3"},
			{put: 6, at: by(left, 9), want: "no pane 9"},
			{put: 6, at: by(9, 1), want: "a pane has no side 9"},
		},
		"panes beside a pane": {
			{put: 1, want: "main: 1*=<1>"},
			{put: 2, at: by(right, 1), want: "main: 1*=(1|<2>)"},
			{put: 3, at: by(left, 2), want: "main: 1*=(1|16:<3>|16:2)"},
			{put: 4, at: by(below, 3), want: "main: 1*=(1|16:(3/<4>)|16:2)"},
			{put: 5, at: by(above, 1), want: "main: 1*=((<5>/1)|16:(3/4)|16:2)"},
			{put: 6, at: by(above, 4), want: "main: 1*=((5/1)|16:(3/16:<6>/16:4)|16:2)"},
			{do: to(wire.PaneFill, 6, 0, 1), want: "main: 1*=((5/1)|16:(3/16:<<6>>/16:4)|16:2)"},
			{put: 7, at: by(right, 6), want: "main: 1*=((5/1)|16:(3/16:(6|<7>)/16:4)|16:2)"},
		},
		"a pane that closes": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(below, 2)}, {put: 4, at: by(right, 3)},
			{put: 5, at: by(right, 4), want: "main: 1*=(1|(2/(3|16:4|16:<5>)))"},
			{end: 4, want: "main: 1*=(1|(2/(48:3|16:<5>)))"},
			{end: 5, want: "main: 1*=(1|(2/<3>))"},
			{put: 4, at: by(right, 3), want: "main: 1*=(1|(2/(3|<4>)))"},
			{end: 2, want: "main: 1*=(1|16:3|16:<4>)"}, // what is left goes the way of the split above
			{do: change(wire.PaneFocus, 1), want: "main: 1*=(<1>|16:3|16:4)"},
			{end: 1, want: "main: 1*=(48:<3>|16:4)"},
			{do: to(wire.PaneFill, 3, 0, 1), want: "main: 1*=(48:<<3>>|16:4)"},
			{end: 4, want: "main: 1*=<3>"},
			{do: to(wire.PaneFill, 3, 0, 1), want: "main: 1*=<3>"},
			{end: 3, want: ""},
		},
		"a share too small to part": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(below, 2)}, {put: 4, at: by(right, 3)},
			{do: wire.Change{Do: wire.SplitShare, ID: 1, Shares: []uint16{65535, 1}}},
			{end: 2, want: "main: 1*=(63.9990234375:1|0.0009765625:(3|<4>))"}, // which a client has no cell for either
			{put: 5, at: by(below, 4)},
			{end: 3, want: "main: 1*=(63.9990234375:1|0.0009765625:(4/<5>))"},
			{end: 4}, {put: 6, at: by(right, 5), want: "there is no room for another pane beside it"},
			{put: 6, at: by(right, 1)}, {put: 7, at: by(right, 6)},
			{do: wire.Change{Do: wire.SplitShare, ID: 1, Shares: []uint16{65533, 1, 1, 1}}},
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: by(right, 5)}, want: "there is no room for another pane beside it"},
			{do: wire.Change{Do: wire.SplitShare, ID: 1, Shares: []uint16{1 << 15, 1 << 15, 0, 0}}, want: "split 1 takes 4 shares, of 1 at least and 65536 in all"},
		},
		"shares too small to part": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(below, 2)}, {put: 4, at: by(right, 3)}, {put: 5, at: by(right, 4)},
			{do: wire.Change{Do: wire.SplitShare, ID: 3, Shares: []uint16{65534, 1, 1}}},
			{end: 2, want: "main: 1*=(1|(63.998046875:3|0.0009765625:4|0.0009765625:<5>))"},
			{do: wire.Change{Do: wire.SplitShare, ID: 3, Shares: []uint16{1 << 14, 1 << 14, 1 << 15}}, want: "main: 1*=(1|(16:3|16:4|<5>))"}, // and keeps them once there is room
		},
		"a pane pinned": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3}, {put: 4, at: in("dev")},
			{do: to(wire.PanePin, 2, 0, 1), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 2@1"},
			{do: to(wire.PanePin, 4, 0, 10), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 2@1 4@10"},
			{do: to(wire.PanePin, 2, 0, 3), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 2@3 4@10"}, // it has one place
			{do: to(wire.PanePin, 3, 0, 3), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 3@3 4@10"}, // and a place one
			{do: to(wire.PanePin, 3, 0, 11), want: "no pane is pinned at 11"}, {do: to(wire.PanePin, 3, 0, -1), want: "no pane is pinned at -1"},
			{do: to(wire.PanePin, 9, 0, 1), want: "no pane 9"},
			{do: to(wire.PanePin, 1, 0, 0), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 3@3 4@10"},
			{do: to(wire.PanePin, 3, 0, 0), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4> 4@10"},
			{do: to(wire.PanePin, 1, 0, 1)}, {do: to(wire.PanePin, 2, 0, 2)}, {do: to(wire.PanePin, 3, 0, 3)},
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: in("dev")}, want: "main: 1'=<2> 2*=<3>; dev: 3'=<4> 4*=<1> 1@1 2@2 3@3 4@10"},
			{end: 3, want: "main: 1*=<2>; dev: 3'=<4> 4*=<1> 1@1 2@2 4@10"},
			{do: change(wire.TabClose, 4), want: "main: 1*=<2>; dev: 3*=<4> 2@2 4@10"},
			{do: change(wire.GroupEnd, 2), want: "main: 1*=<2> 2@2"},
		},
		"the fill": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(right, 2)},
			{do: to(wire.PaneFill, 1, 0, 1), want: "main: 1*=(<<1>>|16:2|16:3)"},
			{do: to(wire.PaneFill, 2, 0, 0), want: "main: 1*=(<<1>>|16:2|16:3)"},
			{end: 3, want: "main: 1*=(<<1>>|2)"},
			{do: change(wire.PaneFocus, 1), want: "main: 1*=(<<1>>|2)"},
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: by(below, 2)}, want: "main: 1*=(2/<<1>>)"},
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: by(left, 2)}, want: "main: 1*=(<<1>>|2)"},
			{do: to(wire.PaneSwap, 1, 2, 0), want: "main: 1*=(2|<<1>>)"},
			{do: to(wire.TabRotate, 1, 0, 0), want: "main: 1*=(1|<2>)"},
			{do: to(wire.PaneFill, 2, 0, 1), want: "main: 1*=(1|<<2>>)"},
			{do: to(wire.PaneFill, 2, 0, 0), want: "main: 1*=(1|<2>)"},
			{do: to(wire.PaneFill, 2, 0, 1)}, {do: change(wire.PaneFocus, 1), want: "main: 1*=(<1>|2)"},
		},
		"tabs": {
			{put: 1}, {put: 2}, {put: 3, want: "main: 1=<1> 2'=<2> 3*=<3>"},
			{do: change(wire.TabShow, 1), want: "main: 1*=<1> 2=<2> 3'=<3>"},
			{do: change(wire.TabShow, 1), want: "main: 1*=<1> 2=<2> 3'=<3>"},
			{do: change(wire.TabShow, 9), want: "no tab 9"},
			{do: to(wire.TabMove, 1, 1, 0), want: "main: 2=<2> 3'=<3> 1*=<1>"},
			{do: to(wire.TabMove, 1, 1, 2), want: "main: 2=<2> 1*=<1> 3'=<3>"},
			{do: to(wire.TabMove, 1, 1, 9), want: "main: 2=<2> 3'=<3> 1*=<1>"},
			{do: to(wire.TabMove, 1, 9, 0), want: "no group 9"},
			{do: wire.Change{Do: wire.TabMove, ID: 1, Place: by(left, 2)}, want: "a tab has no place beside a pane"},
			{do: wire.Change{Do: wire.TabMove, ID: 1, Place: in("dev")}, want: "main: 2=<2> 3*=<3>; dev: 1*=<1>"},
			{do: to(wire.TabMove, 2, 2, 1), want: "main: 3*=<3>; dev: 2*=<2> 1'=<1>"},
			{do: to(wire.TabMove, 3, 2, 0), want: "dev: 2'=<2> 1=<1> 3*=<3>"},
			{do: change(wire.TabClose, 1), want: "dev: 2'=<2> 3*=<3>"},
			{do: change(wire.TabClose, 1), want: "no tab 1"},
		},
		"a tab that closes with none before it": {
			{put: 1}, {put: 2}, {put: 3}, {put: 4}, {do: change(wire.TabShow, 2)}, {end: 4, want: "main: 1=<1> 2*=<2> 3=<3>"},
			{end: 2, want: "main: 1=<1> 3*=<3>"}, // the one that comes to its place is shown
		},
		"a tab that closes": {
			{put: 1}, {put: 2}, {put: 3}, {put: 4}, {do: change(wire.TabShow, 1)}, {do: change(wire.TabShow, 3), want: "main: 1'=<1> 2=<2> 3*=<3> 4=<4>"},
			{end: 3, want: "main: 1*=<1> 2=<2> 4=<4>"}, // the one shown before is, though another is nearer
			{do: change(wire.TabShow, 2), want: "main: 1'=<1> 2*=<2> 4=<4>"},
			{end: 1, want: "main: 2*=<2> 4=<4>"},
			{end: 2, want: "main: 4*=<4>"}, // with none before, the one that comes to its place
			{put: 5}, {put: 6}, {end: 4}, {do: change(wire.TabShow, 5)}, {do: change(wire.TabShow, 6)}, {do: to(wire.TabMove, 5, 1, 0)},
			{put: 7, at: wire.Place{At: 1}, want: "main: 7*=<7> 6'=<6> 5=<5>"},
			{end: 6, want: "main: 7*=<7> 5=<5>"},
			{put: 8}, {end: 7, want: "main: 5=<5> 8*=<8>"},
			{end: 8, want: "main: 5*=<5>"}, // or the last there is
			{end: 5, want: ""},
		},
		"groups": {
			{put: 1, at: in("a")}, {put: 2, at: in("b")}, {put: 3, at: in("c"), want: "a: 1*=<1>; b: 2*=<2>; c: 3*=<3>"},
			{do: to(wire.GroupMove, 3, 0, 1), want: "c: 3*=<3>; a: 1*=<1>; b: 2*=<2>"},
			{do: to(wire.GroupMove, 3, 0, 0), want: "a: 1*=<1>; b: 2*=<2>; c: 3*=<3>"},
			{do: wire.Change{Do: wire.GroupName, ID: 1, Place: in("b")}, want: "another group is named b"},
			{do: wire.Change{Do: wire.GroupName, ID: 1}, want: "a group has a name"},
			{do: wire.Change{Do: wire.GroupName, ID: 1, Place: in("d")}, want: "d: 1*=<1>; b: 2*=<2>; c: 3*=<3>"},
			{do: wire.Change{Do: wire.GroupName, ID: 1, Place: in("d")}, want: "d: 1*=<1>; b: 2*=<2>; c: 3*=<3>"},
			{do: change(wire.GroupEnd, 2), want: "d: 1*=<1>; c: 3*=<3>"},
			{do: change(wire.GroupEnd, 2), want: "no group 2"},
			{do: to(wire.TabMove, 1, 3, 1), want: "c: 1*=<1> 3'=<3>"}, // a group ends with its last tab
			{do: change(99, 1), want: "no change is numbered 99"},
			{do: change(0, 1), want: "no change is numbered 0"},
		},
		"a swap": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3}, {put: 4, at: by(below, 3), want: "main: 1'=(1|<2>) 2*=(3/<4>)"},
			{do: to(wire.PaneSwap, 2, 1, 0), want: "main: 1'=(<2>|1) 2*=(3/<4>)"}, // the focus goes with its pane
			{do: to(wire.PaneSwap, 2, 4, 0), want: "main: 1'=(<4>|1) 2*=(3/<2>)"}, // but not to another tab
			{do: to(wire.PaneSwap, 1, 3, 0), want: "main: 1'=(<4>|3) 2*=(1/<2>)"},
			{do: to(wire.PaneSwap, 1, 9, 0), want: "no pane 9"},
		},
		"a rotation": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(below, 2), want: "main: 1*=(1|(2/<3>))"},
			{do: to(wire.TabRotate, 1, 0, 0), want: "main: 1*=(3|(1/<2>))"},
			{do: to(wire.TabRotate, 1, 0, 1), want: "main: 1*=(1|(2/<3>))"},
			{do: to(wire.TabRotate, 1, 0, 1), want: "main: 1*=(2|(3/<1>))"},
			{put: 4, want: "main: 1'=(2|(3/<1>)) 2*=<4>"},
			{do: to(wire.TabRotate, 2, 0, 1), want: "main: 1'=(2|(3/<1>)) 2*=<4>"},
		},
		"a pane sent": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3}, {put: 4, at: in("dev"), want: "main: 1'=(1|<2>) 2*=<3>; dev: 3*=<4>"},
			{do: wire.Change{Do: wire.PaneSend, ID: 3, Place: by(below, 1)}, want: "main: 1*=((1/<3>)|2); dev: 3*=<4>"},
			{do: wire.Change{Do: wire.PaneSend, ID: 3, Place: by(right, 1)}, want: "main: 1*=(16:1|16:<3>|2); dev: 3*=<4>"},
			{do: wire.Change{Do: wire.PaneSend, ID: 2, Place: by(left, 2)}, want: "a pane has no place beside itself"},
			{do: wire.Change{Do: wire.PaneSend, ID: 2, Place: by(left, 9)}, want: "no pane 9"},
			{do: wire.Change{Do: wire.PaneSend, ID: 2, Place: by(left, 4)}, want: "main: 1*=(16:1|48:<3>); dev: 3*=(<2>|4)"},
			{do: to(wire.PaneSend, 3, 1, 1), want: "main: 4*=<3> 1'=<1>; dev: 3*=(<2>|4)"},
			{do: to(wire.PaneSend, 3, 0, 0), want: "main: 1'=<1> 4*=<3>; dev: 3*=(<2>|4)"}, // one that has a tab goes with it
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: in("new")}, want: "main: 4*=<3>; dev: 3*=(<2>|4); new: 1*=<1>"},
			{do: to(wire.PaneSend, 1, 9, 0), want: "no group 9"},
			{do: wire.Change{Do: wire.PaneSend, ID: 1, Place: by(left, 3)}, want: "main: 4*=(<1>|3); dev: 3*=(<2>|4)"},
		},
		"a layout": {
			{put: 1}, {do: to(wire.TabLay, 1, 0, wire.LayTiled), want: "main: 1*=<1>"},
			{put: 2, at: by(below, 1)}, {do: to(wire.TabLay, 1, 2, wire.LayMain), want: "main: 1*=(<2>|1)"},
			{put: 3, at: by(below, 1)}, {put: 4, at: by(right, 3)}, {put: 5, at: by(above, 4), want: "main: 1*=(2|(1/(3|(<5>/4))))"},
			{do: to(wire.PaneFill, 3, 0, 1)},
			{do: to(wire.TabLay, 1, 0, wire.LayTiled), want: "main: 1*=(21.3330078125:(2|1)/21.3330078125:(<3>|5)/21.333984375:4)"},
			{do: to(wire.TabLay, 1, 3, wire.LayMain), want: "main: 1*=(<3>|(16:2/16:1/16:5/16:4))"},
			{do: to(wire.TabLay, 1, 0, wire.LayBeside), want: "main: 1*=(12.7998046875:<3>|12.7998046875:2|12.7998046875:1|12.7998046875:5|12.80078125:4)"},
			{end: 5}, {do: to(wire.TabLay, 1, 0, wire.LayBelow), want: "main: 1*=(16:<3>/16:2/16:1/16:4)"},
			{do: to(wire.TabLay, 1, 0, wire.LayTiled), want: "main: 1*=((<3>|2)/(1|4))"},
			{do: to(wire.TabLay, 1, 0, 0), want: "no layout is numbered 0"}, {do: to(wire.TabLay, 1, 0, 5), want: "no layout is numbered 5"},
			{do: to(wire.TabLay, 1, 5, wire.LayMain), want: "tab 1 has no pane 5"}, {do: to(wire.TabLay, 9, 0, 1), want: "no tab 9"},
		},
		"a pane put with no one to see it": {
			{put: 1, sow: true, want: "main: 1*=<1>"}, // there is none else to show
			{put: 2, sow: true, want: "main: 1*=<1> 2=<2>"},
			{put: 3, want: "main: 1'=<1> 2=<2> 3*=<3>"},
			{put: 4, sow: true, at: wire.Place{To: 1, At: 1}, want: "main: 4=<4> 1'=<1> 2=<2> 3*=<3>"},
			{put: 5, sow: true, at: by(right, 2), want: "main: 4=<4> 1'=<1> 2=(<2>|5) 3*=<3>"},
			{put: 6, at: by(right, 3)}, {do: to(wire.PaneFill, 3, 0, 1)},
			{put: 7, sow: true, at: by(below, 6), want: "main: 4=<4> 1'=<1> 2=(<2>|5) 3*=(<<3>>|(6/7))"},
			{put: 8, sow: true, at: in("dev"), want: "main: 4=<4> 1'=<1> 2=(<2>|5) 3*=(<<3>>|(6/7)); dev: 5*=<8>"},
			{put: 9, sow: true, at: by(right, 10), want: "no pane 10"}, {put: 9, sow: true, at: wire.Place{To: 9}, want: "no group 9"},
		},
		"shares": {
			{put: 1}, {put: 2, at: by(right, 1)}, {put: 3, at: by(below, 2), want: "main: 1*=(1|(2/<3>))"},
			{do: wire.Change{Do: wire.SplitShare, ID: 1, Shares: []uint16{3 << 14, 1 << 14}}, want: "main: 1*=(48:1|16:(2/<3>))"},
			{do: wire.Change{Do: wire.SplitShare, ID: 2, Shares: []uint16{1 << 14, 3 << 14}}, want: "main: 1*=(48:1|16:(16:2/48:<3>))"},
			{do: wire.Change{Do: wire.SplitShare, ID: 2, Shares: []uint16{1 << 14, 1 << 14, 1 << 15}}, want: "split 2 takes 2 shares, of 1 at least and 65536 in all"},
			{do: wire.Change{Do: wire.SplitShare, ID: 2, Shares: []uint16{1, 1}}, want: "split 2 takes 2 shares, of 1 at least and 65536 in all"},
			{do: wire.Change{Do: wire.SplitShare, ID: 9, Shares: []uint16{1 << 15, 1 << 15}}, want: "no split 9"},
			{do: wire.Change{Do: wire.SplitShare, ID: 1, Shares: []uint16{65535, 1}}},
			{do: change(wire.PaneFocus, 2)}, {end: 1, want: "main: 1*=(16:<2>/48:3)"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			tr := &tree{}
			for i, s := range steps {
				before, err := tr.String(), error(nil)
				switch {
				case s.sow:
					err = tr.sow(s.put, s.at)
				case s.put > 0:
					err = tr.plant(s.put, s.at)
				case s.end > 0:
					tr.close(s.end)
				default:
					_, err = tr.change(&s.do)
				}
				got := tr.String()
				if err := tr.sound(tr.all()); err != nil {
					t.Errorf("step %d leaves %q: %v", i, got, err)
				}
				if err != nil {
					if got != before {
						t.Errorf("step %d, refused by %v, leaves %q of %q", i, err, got, before)
					}
					got = err.Error()
				}
				if s.want != "" && got != s.want || s.want == "" && err != nil {
					t.Fatalf("step %d of %+v: %q, want %q", i, s, got, s.want)
				}
			}
		})
	}
}

// A tab takes as many panes as a message has of one, and no more
func TestATabHasNoMorePanesThanAMessage(t *testing.T) {
	tr, open := &tree{}, []uint32{1}
	tr.plant(1, wire.Place{})
	for id := uint32(2); ; id++ {
		if err := tr.plant(id, by(uint8(1+id%4), id/2)); err != nil {
			break
		}
		open = append(open, id)
	}
	if err := tr.sound(open); len(open) != wire.MaxPanes || err != nil {
		t.Errorf("a tab takes %d panes, want %d; %v", len(open), wire.MaxPanes, err)
	}
}

// all is every pane of t
func (t *tree) all() (ids []uint32) {
	for _, g := range t.Groups {
		for _, tb := range g.Tabs {
			ids = append(ids, tb.panes()...)
		}
	}
	return ids
}

// sound checks what holds of every tree, whose sessions are those of open: each in one place,
// a tab shown and one before it that are the group's, of the tabs what wire refuses else, and that a
// server after this one takes it
func (t *tree) sound(open []uint32) error {
	all := t.since(0)
	if m, err := wire.Parse(wire.TypeTree, wire.Append(nil, all)[5:]); err != nil || !reflect.DeepEqual(m, all) {
		return fmt.Errorf("as a message it is refused, or another: %v", err)
	}
	var tabs, panes []uint32
	var names []string
	for _, g := range t.Groups {
		if len(g.Tabs) == 0 {
			return fmt.Errorf("group %d has no tab", g.ID)
		}
		of := []uint32{}
		for _, tb := range g.Tabs {
			of, panes = append(of, tb.ID), append(panes, tb.panes()...)
			if tb.Rev > t.Rev || (tb.Fill || tb.sync) && len(tb.Parts) == 1 {
				return fmt.Errorf("tab %d is of change %d of %d, or filled by its one pane, or typed in all of it", tb.ID, tb.Rev, t.Rev)
			}
		}
		if tabs, names = append(tabs, of...), append(names, g.Name); !slices.Contains(of, g.Shown) || g.Before != 0 && !slices.Contains(of, g.Before) || g.Shown == g.Before {
			return fmt.Errorf("group %d of tabs %v shows %d, and %d before", g.ID, of, g.Shown, g.Before)
		}
	}
	if t.Last != 0 && t.group(t.Last) < 0 {
		return fmt.Errorf("the group shown last, %d, is gone", t.Last)
	}
	once := func(v []uint32) bool {
		v = slices.Sorted(slices.Values(v))
		return len(slices.Compact(slices.Clone(v))) == len(v)
	}
	slices.Sort(names)
	if !once(tabs) || !once(panes) || len(slices.Compact(names)) != len(t.Groups) {
		return fmt.Errorf("tabs %v, panes %v or the names %v come twice", tabs, panes, names)
	}
	if slices.Sort(panes); !slices.Equal(panes, slices.Sorted(slices.Values(open))) {
		return fmt.Errorf("the panes are %v, and the sessions %v", panes, open)
	}
	return t.holds(open)
}

// anyLay is a layout of a tab that t has, or now and then of what it has not, or what is typed there
// typed in all of it, or in one pane again, or a pane of it pinned
func (t *tree) anyLay(rng *rand.Rand) *wire.Change {
	m := &wire.Change{Do: wire.TabLay + uint8(rng.IntN(3)), ID: t.anyID(rng), Place: wire.Place{At: rng.IntN(6), To: t.anyID(rng)}}
	if len(t.Groups) > 0 && rng.IntN(4) > 0 {
		g := t.Groups[rng.IntN(len(t.Groups))]
		tb := g.Tabs[rng.IntN(len(g.Tabs))]
		ids := tb.panes()
		if m.ID, m.To, m.At = tb.ID, ids[rng.IntN(len(ids))], 1+rng.IntN(len(layouts)-1); m.Do == wire.PanePin {
			m.ID, m.At = m.To, rng.IntN(wire.MaxPins+2)
		}
	}
	return m
}

// anyChange is a change of what t has, or now and then of what it has not. The layouts kept of each
// version are made by it, so its draws hold still: what else there is to do is anyLay's.
func (t *tree) anyChange(rng *rand.Rand) *wire.Change {
	m := &wire.Change{Do: uint8(rng.IntN(int(wire.SplitShare) + 2)), ID: t.anyID(rng), Place: t.anyPlace(rng)}
	if m.Do > wire.SplitShare {
		m.Do = 99 // which there is none of
	}
	if tb, i := t.part(m.ID, true); m.Do == wire.SplitShare && tb != nil {
		left := wire.Whole
		for k := tb.Parts[i].Of; k > 1; k-- {
			s := 1 + rng.IntN(min(left-int(k)+1, 1<<rng.IntN(16)))
			m.Shares, left = append(m.Shares, uint16(s)), left-s
		}
		m.Shares = append(m.Shares, uint16(min(left, wire.Whole-1)))
	}
	return m
}

func (t *tree) anyID(rng *rand.Rand) uint32 {
	return uint32(1 + rng.IntN(1+int(max(t.Group, t.Tab, t.Split))))
}

func (t *tree) anyPlace(rng *rand.Rand) (p wire.Place) {
	p.Side, p.At = uint8(max(rng.IntN(8)-3, 0)), rng.IntN(5)
	if p.Side > 0 || rng.IntN(2) == 0 {
		p.To = t.anyID(rng)
	} else {
		p.Name = []string{"", "a", "b", "c"}[rng.IntN(4)]
	}
	return p
}

// Any run of changes leaves a sound tree, one refused leaves it as it was, and a copy brought
// up to date by the messages of some of them, whichever, is the tree
func TestAnyRunOfChangesLeavesASoundTree(t *testing.T) {
	const runs, steps = 500, 200
	for run := range runs {
		rng := rand.New(rand.NewPCG(uint64(run), 25))
		tr, last, open := &tree{}, uint32(0), []uint32(nil)
		var kept wire.Tree
		told := uint64(0)
		for step := range steps {
			var err error
			if len(tr.Groups) > 0 {
				tr.Last = tr.Groups[rng.IntN(len(tr.Groups))].ID
			}
			before, what := tr.String(), ""
			switch n := rng.IntN(10); {
			case n < 3 || len(open) == 0:
				p := tr.anyPlace(rng)
				put := []func(uint32, wire.Place) error{tr.plant, tr.sow}[rng.IntN(2)]
				if what, err = fmt.Sprintf("pane %d at %+v", last+1, p), put(last+1, p); err == nil {
					last++
					open = append(open, last)
				}
			case n == 3:
				id := open[rng.IntN(len(open))]
				tr.close(id)
				what, open = fmt.Sprint("the end of ", id), slices.DeleteFunc(open, func(s uint32) bool { return s == id })
			default:
				m := tr.anyChange(rng)
				if n == 4 {
					m = tr.anyLay(rng)
				}
				var ends []uint32
				ends, err = tr.change(m)
				what, open = fmt.Sprintf("%+v", m), slices.DeleteFunc(open, func(s uint32) bool { return slices.Contains(ends, s) })
			}
			if after := tr.String(); err != nil && after != before {
				t.Fatalf("run %d, step %d: %s, refused by %v, leaves\n%s\nof\n%s", run, step, what, err, after, before)
			}
			if err := tr.sound(open); err != nil {
				t.Fatalf("run %d, step %d: %s leaves of\n%s\nthis\n%s\n%v", run, step, what, before, tr, err)
			}
			if rng.IntN(3) == 0 {
				m, _ := wire.Parse(wire.TypeTree, wire.Append(nil, tr.since(told))[5:])
				m.(*wire.Tree).Apply(&kept)
				told = tr.Rev
				if all := tr.since(0); !slices.Equal(kept.Order, all.Order) || !reflect.DeepEqual(kept.Groups, append([]wire.Group{}, all.Groups...)) ||
					!reflect.DeepEqual(kept.Tabs, append([]wire.Tab{}, all.Tabs...)) {
					t.Fatalf("run %d, step %d: %s leaves\n%s\nand a copy of it\n%+v", run, step, what, tr, kept)
				}
			}
		}
	}
}

// whole is the server's tree as a client is told it that has all of it
func (s *server) whole() (kept wire.Tree) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.tree.since(0)
	m.Pins = s.tree.Pins[:]
	for _, ss := range s.sessions {
		m.Panes = append(m.Panes, ss.pane)
	}
	m.Apply(&kept)
	return kept
}

// grown is the tree a client holds, for the tests' own changes of it
func grown(m *wire.Tree) *tree {
	t := &tree{}
	for _, g := range m.Groups {
		of := &group{ID: g.ID, Shown: g.Shown, Before: g.Before, Name: g.Name}
		for _, id := range g.Tabs {
			i := slices.IndexFunc(m.Tabs, func(tb wire.Tab) bool { return tb.ID == id })
			of.Tabs = append(of.Tabs, &tab{Tab: m.Tabs[i]})
			for _, p := range m.Tabs[i].Parts {
				t.Split = max(t.Split, p.ID)
			}
		}
		t.Groups = append(t.Groups, of)
	}
	return t
}

// Clients that change the tree side by side, each by what it holds of it, all end with the
// server's, whatever ends meanwhile, and each knows of every number of its own whether it was
// done or refused
func TestClientsHoldOneTreeWhateverTheyChange(t *testing.T) {
	const clients, each = 3, 300
	start, programs := fakes(clients * each)
	var s *server
	path := serve(t, config.Config{History: 10}, start, func(made *server) { s = made })
	var all sync.WaitGroup
	var pinned atomic.Bool // a pane was, which may have ended since
	var held [clients]*client
	for i := range held {
		c := dial(t, path, true)
		held[i] = c
		c.send(&wire.Watch{Pins: true})
		all.Go(func() {
			rng, refused := rand.New(rand.NewPCG(uint64(i), 7)), map[uint32]bool{}
			hear := func(wait time.Duration) bool {
				m := c.next(wait)
				if e, ok := m.(*wire.Error); ok {
					if refused[e.N] || e.N == 0 {
						t.Errorf("client %d is refused %d, %q, once more", i, e.N, e.Text)
					}
					refused[e.N] = true
				}
				if slices.ContainsFunc(c.tree.Pins, func(id uint32) bool { return id != 0 }) {
					pinned.Store(true)
				}
				return m != nil
			}
			pane := func() uint32 { // one there is, but now and then
				if n := len(c.tree.Panes); n > 0 && rng.IntN(9) > 0 {
					return c.tree.Panes[rng.IntN(n)].ID
				}
				return uint32(rng.IntN(each))
			}
			for n := uint32(1); n <= each; n++ {
				t := grown(&c.tree)
				switch k := rng.IntN(20); {
				case k < 6:
					a := &wire.Attach{Cols: 20, Rows: 5, N: n, Place: t.anyPlace(rng)}
					if a.Side > 0 {
						a.To = pane()
					}
					c.send(a)
				case k == 6:
					c.send(&wire.Kill{Session: pane(), N: n})
				case k < 9:
					m := t.anyLay(rng)
					m.N = n
					c.send(m)
				default:
					m := t.anyChange(rng)
					if m.N = n; int(m.Do) < len(changes) && changes[m.Do].pane != nil {
						if m.ID = pane(); m.Side > 0 || m.Do == wire.PaneSwap {
							m.To = pane()
						}
					}
					c.send(m)
				}
				for hear(time.Duration(rng.IntN(200)) * time.Microsecond) {
				}
			}
			last := uint32(each)
			for end := time.Now().Add(10 * time.Second); c.tree.N != last && time.Now().Before(end); hear(10 * time.Millisecond) {
				for last > 0 && refused[last] {
					last--
				}
			}
			if c.tree.N != last || len(refused) == 0 || len(refused) > each*5/6 {
				t.Errorf("client %d is told that %d was done, its last not refused being %d of %d refused", i, c.tree.N, last, len(refused))
			}
		})
	}
	settled := make(chan struct{})
	go func() { all.Wait(); close(settled) }()
	for rng, going := rand.New(rand.NewPCG(9, 9)), true; going; {
		select {
		case f := <-programs:
			if rng.IntN(3) == 0 {
				time.AfterFunc(time.Duration(rng.IntN(20))*time.Millisecond, func() { f.Close() })
			}
		case <-settled:
			going = false
		}
	}
	time.Sleep(50 * time.Millisecond) // the last of those ends
	want, open := s.whole(), []uint32{}
	for i, c := range held {
		for end := time.Now().Add(10 * time.Second); ; c.next(20 * time.Millisecond) {
			if want.N = c.tree.N; reflect.DeepEqual(c.tree, want) {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("client %d holds\n%+v\nand the server\n%+v", i, c.tree, want)
			}
		}
	}
	for _, p := range want.Panes {
		open = append(open, p.ID)
	}
	if err := s.tree.sound(open); err != nil || len(open) < 10 || len(want.Groups) < 2 || !pinned.Load() {
		t.Errorf("%d groups and %d panes are left, one pinned on the way %v; %v", len(want.Groups), len(open), pinned.Load(), err)
	}
}

// A session started is told by its Attached, then the tree that has it, then its first
// update; another client that reads the tree is told of it alone, and one that does not of
// nothing. One that has no place starts no program, and is refused by its number.
func TestASessionStartedIsToldInOrder(t *testing.T) {
	start, programs := fakes(2)
	path := serve(t, config.Default(), start)
	a, b, plain := dial(t, path, false), dial(t, path, true), dial(t, path, true)
	for _, c := range []*client{a, b} {
		c.send(&wire.Watch{})
		if m, ok := c.next(10 * time.Second).(*wire.Tree); !ok || !reflect.DeepEqual(m, &wire.Tree{}) {
			t.Fatalf("a client that asks for the tree of no session is sent %+v", m)
		}
	}
	plain.attach(0, 20, 5) // as a client that knows of no tree starts one
	for _, c := range []*client{a, b} {
		c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	}
	a.send(&wire.Attach{Cols: 9, Rows: 5, N: 7, Argv: []string{"/bin/prog"}, Dir: "/usr", Place: wire.Place{Side: wire.SideRight, To: 1}})
	got := []string{}
	var told *wire.Tree
	for range 3 {
		m := a.next(10 * time.Second)
		if tr, ok := m.(*wire.Tree); ok {
			told = tr
		}
		got = append(got, fmt.Sprintf("%T", m))
	}
	want := &wire.Tree{N: 7, Last: 1, Order: []uint32{1},
		Tabs:  []wire.Tab{{ID: 1, Focus: 2, Parts: []wire.Part{{ID: 1, Of: 2}, {ID: 1, Share: wire.Whole / 2}, {ID: 2, Share: wire.Whole / 2}}}},
		Panes: []wire.Pane{{ID: 2, Program: "prog", Dir: "/usr", Command: wire.Command{Status: -1}}}}
	if !slices.Equal(got, []string{"*wire.Attached", "*wire.Tree", "*wire.Update"}) || !reflect.DeepEqual(told, want) {
		t.Errorf("sent %v, the tree as\n%+v, want\n%+v", got, told, want)
	}
	want.N = 0
	if m := b.next(10 * time.Second); !reflect.DeepEqual(m, want) {
		t.Errorf("another client is sent %+v, want %+v", m, want)
	}
	if m := plain.next(100 * time.Millisecond); plain.next(100*time.Millisecond) != nil {
		t.Errorf("one that reads no tree is sent %T", m)
	}
	a.send(&wire.Attach{Cols: 9, Rows: 5, N: 8, Place: wire.Place{Side: wire.SideRight, To: 9}})
	a.send(&wire.Attach{Session: 9, N: 9})
	a.send(&wire.Kill{Session: 9, N: 10})
	a.send(&wire.Change{Do: wire.TabShow, ID: 9, N: 11})
	for n, text := range []string{"no pane 9", "no session 9", "no session 9 to kill", "no tab 9"} {
		if m := a.next(10 * time.Second); !reflect.DeepEqual(m, &wire.Error{Text: text, N: uint32(8 + n)}) {
			t.Errorf("sent %+v, want ask %d refused by %q", m, 8+n, text)
		}
	}
	if m := a.next(50 * time.Millisecond); m != nil || len(programs) != 2 {
		t.Errorf("sent %+v past what it was refused, and %d programs run", m, len(programs))
	}
	// One that changes nothing is done all the same
	a.send(&wire.Change{Do: wire.PaneFocus, ID: 2, N: 12})
	if m, ok := a.next(10 * time.Second).(*wire.Tree); !ok || m.N != 12 || len(m.Groups)+len(m.Tabs)+len(m.Panes) > 0 {
		t.Errorf("a focus where it is already is answered by %+v", m)
	}
	if m := b.next(50 * time.Millisecond); m != nil {
		t.Errorf("another client is told of that by %+v", m)
	}
	a.send(&wire.Change{Do: wire.PaneSend, ID: 2, N: 13, Place: wire.Place{Name: "b"}})
	b.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	a.send(&wire.Change{Do: wire.GroupMove, ID: 2, N: 14, Place: wire.Place{At: 1}})
	if m := b.next(10 * time.Second); !reflect.DeepEqual(m, &wire.Tree{Last: 1, Order: []uint32{2, 1}}) {
		t.Errorf("the groups' order alone is told as %+v", m)
	}
	a.send(&wire.Change{Do: wire.GroupEnd, ID: 2, N: 15})
	if m := b.next(10 * time.Second); !reflect.DeepEqual(m, &wire.Tree{Last: 1, Order: []uint32{1}}) {
		t.Errorf("the end of one is told as %+v", m)
	}
	if b.send(&wire.Watch{}); !reflect.DeepEqual(b.next(10*time.Second), &wire.Tree{Last: 1, Order: []uint32{1}, Groups: b.tree.Groups, Tabs: b.tree.Tabs, Panes: b.tree.Panes}) || len(b.tree.Panes) != 1 {
		t.Errorf("asked for once more the tree is sent as %+v", b.tree)
	}
}

// A session's end comes behind the tree that has its pane no more, whatever the writer is at
// as the program ends: another session of the client's keeps it busy, or the tree waits for an
// Attached to go, and so does the end
func TestAnEndIsToldBehindTheTree(t *testing.T) {
	const ends = 150
	start, programs := fakes(ends + 3)
	starting, may := make(chan bool), make(chan bool)
	c := dial(t, serve(t, config.Config{History: 100}, func(id, over uint32, argv []string, dir string, cols, rows int) (program, error) {
		if argv[0] == "slow" {
			starting <- true
			<-may
		}
		return start(id, over, argv, dir, cols, rows)
	}), true)
	begun := func() (uint32, *fake) {
		id := c.attach(0, 20, 5, "prog")
		c.until("its first update", func(m wire.Message) bool { u, ok := m.(*wire.Update); return ok && u.Session == id })
		return id, <-programs
	}
	ended := func(id uint32) {
		c.until("its end", func(m wire.Message) bool { e, ok := m.(*wire.Exited); return ok && e.Session == id })
		if slices.ContainsFunc(c.tree.Panes, func(p wire.Pane) bool { return p.ID == id }) {
			t.Fatalf("session %d is told to have ended while the tree has its pane", id)
		}
	}
	c.send(&wire.Watch{})
	other, busy := begun()
	go func() {
		for {
			select {
			case busy.out <- []byte("a line\r\n"):
			case <-busy.ended:
				return
			}
		}
	}()
	for range ends {
		id, f := begun()
		f.Close()
		ended(id)
	}
	busy.Close()
	ended(other)

	id, f := begun()
	c.send(&wire.Attach{Cols: 20, Rows: 5, N: 1, Argv: []string{"slow"}})
	<-starting
	f.Close()
	if m := c.next(50 * time.Millisecond); m != nil {
		t.Errorf("sent %T %+v while the tree waits", m, m)
	}
	may <- true
	if m, ok := c.next(10 * time.Second).(*wire.Attached); !ok {
		t.Errorf("sent %+v, want an Attached first", m)
	}
	ended(id)
}

// A place that goes as a program for it starts, and a session past the most a server has, are
// refused, and neither leaves a program
func TestASessionWithNoPlaceRunsNoProgram(t *testing.T) {
	start, programs := fakes(3)
	starts, starting := make(chan bool), make(chan bool, 3)
	var s *server
	path := serve(t, config.Default(), func(id, over uint32, argv []string, dir string, cols, rows int) (program, error) {
		starting <- true
		<-starts
		return start(id, over, argv, dir, cols, rows)
	}, func(made *server) { s = made })
	a, b := dial(t, path, true), dial(t, path, true)
	a.send(&wire.Attach{Cols: 20, Rows: 5})
	starts <- <-starting
	a.update()
	<-programs
	a.send(&wire.Attach{Cols: 9, Rows: 5, N: 3, Place: wire.Place{Side: wire.SideLeft, To: 1}})
	<-starting
	b.send(&wire.Kill{Session: 1})
	b.list()
	starts <- true
	refused := func(text string) {
		t.Helper()
		if m := a.until("a refusal", func(m wire.Message) bool { _, ok := m.(*wire.Error); return ok }); !reflect.DeepEqual(m, &wire.Error{Text: text, N: 3}) {
			t.Errorf("sent %+v, want %q", m, text)
		}
	}
	refused("no pane 1")
	select {
	case <-(<-programs).ended:
	case <-time.After(10 * time.Second):
		t.Error("the program started for it runs on")
	}
	s.mu.Lock()
	s.past[999] = &session{} // one that ended counts, as the tree may tell of it yet: none whose end is still to come
	for id := range uint32(wire.MaxSessions - 1) {
		s.sessions[1000+id] = &session{}
	}
	s.mu.Unlock()
	a.send(&wire.Attach{Cols: 9, Rows: 5, N: 3})
	refused("a server has 4096 sessions at most")
	s.mu.Lock()
	clear(s.sessions)
	clear(s.past)
	s.mu.Unlock()
	if len(starting) > 0 {
		t.Error("a program is started for one past the most")
	}
}

// Nor does the tree overtake the Attached where its client reads nothing meanwhile, and what
// changed until it reads comes as one
func TestTheTreeWaitsForTheAttached(t *testing.T) {
	start, _ := fakes(20)
	path := serve(t, config.Default(), start)
	b := dial(t, path, true)
	for range 10 {
		a := dial(t, path, true)
		a.send(&wire.Watch{})
		a.send(&wire.Attach{Cols: 500, Rows: 200, N: 1, Place: wire.Place{Name: "a"}})
		first := make([]byte, 1000) // the tree, and of an update larger than a socket holds: nothing more goes until it is read
		if _, err := io.ReadFull(a.nc, first); err != nil {
			t.Fatal(err)
		}
		a.buf = first
		n := len(b.list())
		a.send(&wire.Attach{Cols: 9, Rows: 5, N: 2, Place: wire.Place{Name: "b"}})
		for len(b.list()) == n { // until that is made
		}
		id := uint32(0)
		for _, s := range b.list() {
			id = max(id, s.ID)
		}
		b.send(&wire.Change{Do: wire.GroupName, ID: b.groupOf(id), Place: wire.Place{Name: "c"}})
		b.list()
		var got []string
		a.until("the second session's first update", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Attached:
				got = append(got, fmt.Sprint("attached ", m.Session-id))
			case *wire.Tree:
				if len(m.Panes) > 0 && m.Panes[len(m.Panes)-1].ID == id {
					got = append(got, fmt.Sprint("tree ", m.N, " ", m.Groups[0].Name))
				}
			case *wire.Update:
				if m.Session == id {
					got = append(got, "update")
					return true
				}
			}
			return false
		})
		if want := []string{"attached 0", "tree 2 c", "update"}; !slices.Equal(got[max(len(got)-3, 0):], want) {
			t.Fatalf("it is sent %q, want at the end %q", got, want)
		}
		for _, g := range []uint32{b.groupOf(id), b.groupOf(id - 1)} {
			b.send(&wire.Change{Do: wire.GroupEnd, ID: g})
		}
		a.nc.Close()
	}
}

// A client that reads nothing, refused what it asks for, holds up no change of another's
func TestAClientThatReadsNothingHoldsNoOtherUp(t *testing.T) {
	start, _ := fakes(2)
	path := serve(t, config.Default(), start)
	a, b := dial(t, path, true), dial(t, path, true)
	b.attach(0, 20, 5)
	a.send(&wire.Attach{Cols: 500, Rows: 200})
	if _, err := io.ReadFull(a.nc, make([]byte, 100)); err != nil { // its update is larger than a socket holds
		t.Fatal(err)
	}
	a.send(&wire.Change{Do: wire.TabShow, ID: 9, N: 1})
	time.Sleep(20 * time.Millisecond) // until that is refused, which waits behind the update
	b.send(&wire.Watch{})
	b.send(&wire.Change{Do: wire.TabName, ID: 1, N: 1, Place: wire.Place{Name: "x"}})
	b.send(key(1, terminal.KeyRune, 'x'))
	b.until("the change it asked for", func(wire.Message) bool { return b.tree.N == 1 })
	b.list()
}

// groupOf is the group session id is in
func (c *client) groupOf(id uint32) (group uint32) {
	c.t.Helper()
	c.send(&wire.Watch{})
	c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	for _, g := range grown(&c.tree).Groups {
		for _, tb := range g.Tabs {
			if slices.Contains(tb.panes(), id) {
				group = g.ID
			}
		}
	}
	return group
}

// The panes of a tab are of the sizes of the client that typed in any of them last, or changed
// the tab, at once and as it attaches to one later, and those of another tab are not
func TestATabsPanesAreOfOneClientsSizes(t *testing.T) {
	start, _ := fakes(4)
	var s *server
	path := serve(t, config.Default(), start, func(made *server) { s = made })
	a, b := dial(t, path, true), dial(t, path, true)
	attach := func(c *client, id uint32, cols int, p wire.Place) {
		t.Helper()
		c.send(&wire.Attach{Session: id, Cols: cols, Rows: 5, Place: p})
		c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok })
	}
	sizes := func(what string, want ...int) {
		t.Helper()
		a.list() // once both were heard
		b.list()
		var got []int
		for _, s := range a.list() {
			got = append(got, s.Cols)
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the sessions are %v columns wide, want %v", what, got, want)
		}
	}
	attach(a, 0, 80, wire.Place{})
	attach(a, 0, 39, wire.Place{Side: wire.SideRight, To: 1})
	a.send(&wire.Resize{Session: 1, Cols: 40, Rows: 5})
	attach(a, 0, 81, wire.Place{})
	sizes("a client splits a pane", 40, 39, 81)
	attach(b, 1, 20, wire.Place{})
	attach(b, 2, 19, wire.Place{})
	attach(b, 3, 41, wire.Place{})
	sizes("another attaches", 40, 39, 81)
	b.send(key(2, terminal.KeyRune, 'x'))
	sizes("it types in one of two", 20, 19, 81)
	b.send(&wire.Detach{Session: 1})
	attach(b, 1, 22, wire.Place{})
	sizes("it attaches to the other again", 22, 19, 81)
	a.send(&wire.Resize{Session: 1, Cols: 50, Rows: 5})
	b.send(&wire.Resize{Session: 1, Cols: 21, Rows: 5})
	sizes("both are resized", 21, 19, 81)
	a.send(&wire.Change{Do: wire.PaneFocus, ID: 2})
	sizes("the first changes the tab", 50, 39, 81)
	a.send(&wire.Detach{Session: 1})
	a.send(&wire.Resize{Session: 2, Cols: 30, Rows: 5})
	attach(a, 1, 60, wire.Place{})
	sizes("it attaches to one again", 60, 30, 81)
	b.send(&wire.Change{Do: wire.PaneSend, ID: 1, Place: wire.Place{Side: wire.SideLeft, To: 3}})
	sizes("the other sends one to the other tab", 21, 19, 41)
	attach(a, 0, 33, wire.Place{Side: wire.SideAbove, To: 3})
	sizes("the first splits one there", 60, 19, 81, 33)
	a.nc.Close()
	b.send(&wire.Detach{Session: 1})
	b.send(&wire.Detach{Session: 2})
	attach(b, 2, 25, wire.Place{})
	for end := time.Now().Add(10 * time.Second); b.list()[1].Cols != 25; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("a client that typed last and attaches again is not given its size")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tree.tab(func(tb *tab) bool {
		if tb.typist != nil && !s.conns[tb.typist] {
			t.Errorf("tab %d is held to the sizes of a client that left", tb.ID)
		}
		return false
	})
}

// The group shown last is that of the session a client attached to last, or, once one leaves,
// the one that it showed; none where that has ended
func TestTheGroupShownLastIsTheOneAClientLeft(t *testing.T) {
	start, _ := fakes(4)
	var s *server
	path := serve(t, config.Default(), start, func(made *server) { s = made })
	a, b := dial(t, path, true), dial(t, path, true)
	last := func(what, want string) {
		t.Helper()
		var got string
		for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
			c := dial(t, path, true)
			c.send(&wire.Watch{})
			c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
			got = ""
			for _, g := range c.tree.Groups {
				if g.ID == c.tree.Last {
					got = g.Name
				}
			}
			if c.nc.Close(); got == want {
				return
			}
		}
		t.Errorf("%s: the group shown last is %q, want %q", what, got, want)
	}
	last("none was", "")
	for _, name := range []string{"one", "two"} {
		a.send(&wire.Attach{Cols: 9, Rows: 5, Place: wire.Place{Name: name}})
	}
	a.list()
	last("a client starts one in each of two", "two")
	b.attach(1, 9, 5)
	last("another attaches in the first", "one")
	a.attach(2, 9, 5)
	b.send(key(1, terminal.KeyRune, 'x'))
	b.list()
	last("the first attaches again", "two")
	b.nc.Close()
	last("the other leaves", "one")
	a.send(&wire.Change{Do: wire.GroupEnd, ID: 1})
	a.list()
	last("that group ends", "")
	if s.tree.group(1) >= 0 || len(s.sessions) != 1 {
		t.Errorf("a group ended is there, or its session among %d", len(s.sessions))
	}
}

// A session started beside a pane with no directory starts where the program there is at that
// moment, or where the kernel does not tell, where the tree tells it was, and at home where
// that is gone; one in a tab of its own starts at home
func TestASplitStartsWhereTheProgramBesideItIs(t *testing.T) {
	home, dir := shortDir(t), shortDir(t)
	home, _ = filepath.EvalSymlinks(home)
	dir, _ = filepath.EvalSymlinks(dir)
	t.Setenv("HOME", home)
	a := dial(t, serve(t, config.Default(), nil), true)
	sh := a.attach(0, 100, 5, "sh", "-c", `mkdir "$0/gone"; cd "$0"; echo there; read x; cd gone; echo in it; read x; rmdir ../gone; echo gone; read x`, dir)
	a.shows(sh, "there")
	a.send(&wire.Watch{})
	told := func(in string) {
		t.Helper()
		a.until("a tree that tells the program is in "+in, func(wire.Message) bool {
			return slices.ContainsFunc(a.tree.Panes, func(p wire.Pane) bool { return p.ID == sh && p.Program == "sh" && p.Dir == in })
		})
	}
	told(dir)
	starts := func(what string, p wire.Place, want string) {
		t.Helper()
		a.send(&wire.Attach{Cols: 100, Rows: 5, Argv: []string{"sh", "-c", `pwd -P; read x`}, Place: p})
		id := a.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
		if a.shows(id, "/"); a.text(id) != want {
			t.Errorf("%s starts in %q, want %q", what, a.text(id), want)
		}
	}
	starts("one beside a pane", wire.Place{Side: wire.SideBelow, To: sh}, dir)
	starts("one in a tab of its own", wire.Place{}, home)
	a.send(key(sh, terminal.KeyEnter, 0))
	told(filepath.Join(dir, "gone"))
	a.send(key(sh, terminal.KeyEnter, 0))
	a.shows(sh, "\ngone")
	starts("one beside a pane whose directory is gone", wire.Place{Side: wire.SideBelow, To: sh}, home)

	// Where the kernel does not tell, as of a program of root's, it is the one told last
	start, programs := fakes(3)
	b := dial(t, serve(t, config.Default(), start), true)
	b.send(&wire.Attach{Cols: 9, Rows: 5, Dir: dir})
	b.send(&wire.Attach{Cols: 9, Rows: 5, Place: wire.Place{Side: wire.SideLeft, To: 1}})
	far := <-programs
	if f := <-programs; f.dir != dir {
		t.Errorf("one beside a pane that is not told of starts in %q, want %q", f.dir, dir)
	}
	// And never where a shell on another machine says that it is
	far.write("\x1b]7;file://far.lan/usr\a")
	b.send(&wire.Look{Session: 1})
	if f := b.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts); f.Dir != "/usr" || f.Host != "far.lan" {
		t.Errorf("a shell in /usr of far.lan is told of in %q of %q", f.Dir, f.Host)
	}
	b.send(&wire.Attach{Cols: 9, Rows: 5, Place: wire.Place{Side: wire.SideLeft, To: 1}})
	if f := <-programs; f.dir != dir {
		t.Errorf("one beside a shell on another machine starts in %q, want %q", f.dir, dir)
	}
}
