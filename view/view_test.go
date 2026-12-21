package view

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// seg is text in attrs, a run of a row's cells
type seg struct {
	text  string
	attrs terminal.Attr
}

// row is segs laid end to end and filled to w with rest
func row(w int, rest terminal.Cell, segs ...seg) []terminal.Cell {
	cells := make([]terminal.Cell, 0, w)
	for _, s := range segs {
		for _, r := range s.text {
			cells = append(cells, terminal.Cell{Rune: r, Attrs: s.attrs})
		}
	}
	for len(cells) < w {
		cells = append(cells, rest)
	}
	return cells
}

// The cells a frame is blank in: past the screen, on the strip and in a list
var (
	none   = terminal.Cell{Attrs: plain}
	onBar  = terminal.Cell{Rune: ' ', Attrs: bar}
	inList = terminal.Cell{Rune: ' ', Attrs: plain}
)

// screen is a session's screen holding rows, each cell in a color of its own
func screen(cols int, rows ...string) *Screen {
	s := &Screen{State: core.State{Cols: int32(cols), Rows: int32(len(rows))}, Cells: make([]core.Cell, cols*len(rows))}
	for y, text := range rows {
		for x, r := range []rune(text) {
			s.Cells[y*cols+x] = core.Cell{Rune: r, Fg: color.RGB{R: uint8(x), G: uint8(y)}}
		}
	}
	return s
}

// The frame is the screen from the top left, blank past it, and the strip of
// tabs on the last row: the shown tab lit, a bell marked, the prefix's name at
// its end while it leads, and a message in the tabs' place
func TestAFrameIsTheScreenWithTheStripBelow(t *testing.T) {
	s := screen(6, "hello!", "abc")
	var v View
	v.Resize(20, 3)
	f := &Frame{Screen: s, Tabs: []Tab{{ID: 1, Title: "sh"}, {ID: 12, Title: "vim", Bell: true}}}
	v.Draw(f)
	want := slices.Concat(s.Cells[:6], row(14, none), s.Cells[6:], row(14, none),
		row(20, onBar, seg{" 1 sh ", lit}, seg{" 12 vim! ", bar}))
	if !slices.Equal(v.Cells, want) {
		t.Errorf("frame:\n%v\nwant\n%v", v.Cells, want)
	}
	f.Prefix, f.Message = "ctrl_b", "no such id"
	v.Draw(f)
	if strip := row(20, onBar, seg{" no such id ", bar}, seg{" ctrl_b ", lit}); !slices.Equal(v.Cells[40:], strip) {
		t.Errorf("strip with a message and the prefix:\n%v\nwant\n%v", v.Cells[40:], strip)
	}
}

// Where the tabs do not fit, only the shown one keeps its title, and the tabs
// start from one that keeps it in view
func TestTheShownTabIsKeptInView(t *testing.T) {
	var tabs []Tab
	for id := range uint32(9) {
		tabs = append(tabs, Tab{ID: id + 1, Title: "a long title"})
	}
	var v View
	v.Resize(26, 1)
	v.Draw(&Frame{Tabs: tabs, Current: 7})
	want := row(26, onBar, seg{" 6  7 ", bar}, seg{" 8 a long title ", lit}, seg{" 9 ", bar})
	if !slices.Equal(v.Cells, want) {
		t.Errorf("strip:\n%v\nwant\n%v", v.Cells, want)
	}
}

// The cursor is where the program left it, shown as it asked, and hidden where
// the frame does not show its cell or shows a list
func TestTheCursorIsWhereTheProgramLeftIt(t *testing.T) {
	s := screen(5, "", "", "")
	s.State.CursorX, s.State.CursorY, s.State.Modes = 2, 1, core.ModeCursorVisible
	for _, c := range []struct {
		name  string
		w, h  int
		modes core.Mode
		list  *List
		want  terminal.Cursor
	}{
		{"shown", 10, 5, core.ModeCursorVisible, nil, terminal.Cursor{X: 2, Y: 1, Visible: true}},
		{"hidden by the program", 10, 5, 0, nil, terminal.Cursor{}},
		{"past the columns drawn", 2, 5, core.ModeCursorVisible, nil, terminal.Cursor{X: 2, Y: 1}},
		{"past the rows drawn", 10, 2, core.ModeCursorVisible, nil, terminal.Cursor{X: 2, Y: 1}},
		{"under a list", 10, 5, core.ModeCursorVisible, &List{}, terminal.Cursor{}},
	} {
		var v View
		v.Resize(c.w, c.h)
		s.State.Modes = c.modes
		if got := v.Draw(&Frame{Screen: s, List: c.list}); got != c.want {
			t.Errorf("%s: cursor %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Lines are shown in the screen's place under their title, from one that keeps
// the selected line in view, the selected marked
func TestAListIsShownInTheScreensPlace(t *testing.T) {
	var v View
	v.Resize(8, 4)
	v.Draw(&Frame{Screen: screen(8, "xxxxxxxx", "xxxxxxxx", "xxxxxxxx"),
		List: &List{Title: "list", Lines: []string{"a", "b", "c", "d"}, Selected: 3}})
	want := slices.Concat(row(8, inList, seg{" ", plain}, seg{"list", lit}), row(8, inList, seg{" c", plain}),
		row(8, onBar, seg{" d", bar}))
	if !slices.Equal(v.Cells[:24], want) {
		t.Errorf("list:\n%v\nwant\n%v", v.Cells[:24], want)
	}
}

// A frame drawn from the rows damaged since the last is the frame a new view
// draws whole, whatever changes between: rows, scrolls, the session shown, the
// screen's size, the terminal's, a list over it
func TestAFrameDrawnFromDamageIsTheFrameDrawnWhole(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	cell := func() core.Cell {
		return core.Cell{Rune: rune('a' + rng.IntN(26)), Bg: color.RGB{B: uint8(rng.IntN(256))}, Attrs: terminal.Attr(rng.IntN(1 << 10))}
	}
	screens := [2]*Screen{screen(7, "", "", "", ""), screen(7, "", "", "", "")}
	var v View
	v.Resize(9, 5)
	shown, list := 0, (*List)(nil)
	for step := range 2000 {
		s := screens[shown]
		cols, rows := int(s.State.Cols), int(s.State.Rows)
		dirty := make([]uint64, (rows+63)>>6)
		switch rng.IntN(7) {
		case 0, 1: // rows change
			for range 1 + rng.IntN(3) {
				y := rng.IntN(rows)
				s.Cells[y*cols+rng.IntN(cols)] = cell()
				dirty[y>>6] |= 1 << (y & 63)
			}
			v.Damage(dirty, 0)
		case 2: // the screen scrolls a line, the one that comes in new
			copy(s.Cells, s.Cells[cols:])
			for x := range cols {
				s.Cells[(rows-1)*cols+x] = cell()
			}
			dirty[(rows-1)>>6] |= 1 << ((rows - 1) & 63)
			v.Damage(dirty, 1)
		case 3: // the other session's rows change, unseen, and it may be shown
			other := screens[1-shown]
			other.Cells[rng.IntN(len(other.Cells))] = cell()
			if rng.IntN(2) == 0 {
				shown = 1 - shown
			}
		case 4: // the terminal resizes
			v.Resize(rng.IntN(13), rng.IntN(8))
		case 5: // the screen resizes, every row of it sent
			*s = *screen(1+rng.IntN(12), make([]string, 1+rng.IntN(7))...)
			for i := range s.Cells {
				s.Cells[i] = cell()
			}
			v.Damage(slices.Repeat([]uint64{^uint64(0)}, 1), 0)
		case 6: // a list opens, changes or closes
			if list = nil; rng.IntN(3) > 0 {
				list = &List{Title: "t", Lines: []string{"a", "b", "c"}[:1+rng.IntN(3)], Selected: rng.IntN(3)}
			}
		}
		s.State.CursorX, s.State.CursorY, s.State.Modes = int32(rng.IntN(12)), int32(rng.IntN(8)), core.Mode(rng.IntN(2))
		f := &Frame{Screen: screens[shown], Tabs: []Tab{{ID: 1, Title: "one"}, {ID: 2, Bell: step%2 == 0}}, Current: shown, List: list}
		cursor := v.Draw(f)
		var whole View
		whole.Resize(v.W, v.H)
		if want := whole.Draw(f); !slices.Equal(v.Cells, whole.Cells) || cursor != want {
			t.Fatalf("step %d, %dx%d: the frame drawn from damage is not the frame drawn whole", step, v.W, v.H)
		}
	}
}

// A title takes the columns its runes are drawn in: a wide rune a pair of
// cells, a mark none
func TestATitleTakesTheColumnsItIsDrawnIn(t *testing.T) {
	var v View
	v.Resize(12, 1)
	v.Draw(&Frame{Tabs: []Tab{{ID: 1, Title: "a中\u0301b"}}})
	want := slices.Concat(row(4, onBar, seg{" 1 a", lit}),
		[]terminal.Cell{{Rune: '中', Attrs: lit | terminal.AttrWide}, {Attrs: lit | terminal.AttrSpacer}},
		row(6, onBar, seg{"b ", lit}))
	if !slices.Equal(v.Cells, want) {
		t.Errorf("strip:\n%v\nwant\n%v", v.Cells, want)
	}
}
