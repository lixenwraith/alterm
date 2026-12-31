package view

import (
	"cmp"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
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

// shot is a frame of one pane, which has all of it but the strip's row, or of none
type shot struct {
	Screen          *Screen
	Selected        *Selection
	Link            uint32
	Mode            *Mode
	Left, Right     []Piece
	Tabs            []Tab
	Current         int
	Leads, Bare     bool
	Synced          bool
	Prefix, Message string
	Asks, Text      string
	List            *List
}

// single is a View of such frames
type single struct {
	View
	pane  Pane
	panes []*Pane
}

func (v *single) Damage(rows []uint64, scrolled int) { v.pane.Damage(rows, scrolled) }

func (v *single) Draw(s *shot) Cursor {
	f := &Frame{Left: s.Left, Right: s.Right, Tabs: s.Tabs, Current: s.Current, Leads: s.Leads, Bare: s.Bare, Prefix: s.Prefix, Message: s.Message,
		Asks: s.Asks, Text: s.Text, List: s.List, Synced: s.Synced}
	if p, place := &v.pane, (Rect{W: v.W, H: v.H}); s.Screen != nil {
		if !s.Bare {
			if place.H = max(v.H-1, 0); v.Top {
				place.Y = 1
			}
		}
		if v.panes == nil || place != p.Place {
			v.panes = []*Pane{p}
		}
		p.Screen, p.Selected, p.Link, p.Mode, p.Place, f.Panes = s.Screen, s.Selected, s.Link, s.Mode, place, v.panes
	}
	return v.View.Draw(f)
}

func (v *single) Extras(dst [][]core.Extra, may []uint64) [][]core.Extra {
	v.pane.Planes = may
	return v.View.Extras(dst)
}

// tab is a session's as nothing set has it: its number, its title and its marks, the one shown lit
func tab(id int, title, marks string, shown bool) Tab {
	number, style := strconv.Itoa(id), Bar
	if shown {
		style = Lit
	}
	if title != "" {
		title = " " + title
	}
	return Tab{Piece{Text: " " + number + title + marks + " ", Style: style}, " " + number + marks + " "}
}

// The frame is the screen from the top left, blank past it, and the strip of
// tabs on the last row: the shown tab lit, the prefix's name at its end while it leads, and a
// message in the tabs' place
func TestAFrameIsTheScreenWithTheStripBelow(t *testing.T) {
	s := screen(6, "hello!", "abc")
	var v single
	v.Resize(20, 3)
	f := &shot{Screen: s, Tabs: []Tab{tab(1, "sh", "+", true), tab(12, "vim", "!+", false)}}
	v.Draw(f)
	want := slices.Concat(s.Cells[:6], row(14, none), s.Cells[6:], row(14, none),
		row(20, onBar, seg{" 1 sh+ ", lit}, seg{" 12 vim!+ ", bar}))
	if !slices.Equal(v.Cells, want) {
		t.Errorf("frame:\n%v\nwant\n%v", v.Cells, want)
	}
	f.Leads, f.Prefix, f.Message = true, "ctrl_b", "no such id"
	v.Draw(f)
	if strip := row(20, onBar, seg{" no such id ", bar}, seg{" ctrl_b ", lit}); !slices.Equal(v.Cells[40:], strip) {
		t.Errorf("strip with a message and the prefix:\n%v\nwant\n%v", v.Cells[40:], strip)
	}
}

// With no row of its own the strip is over the frame's last while it has more to say than its
// tabs. Else that is a list's, or the screen's, with the program's cursor in it, its extras,
// and what was written there while the strip was over it.
func TestABareStripIsOverTheLastRowWhileItSaysSomething(t *testing.T) {
	s := lines(20, 3, []string{"above"}, "one", "two", "0")
	s.State.CursorX, s.State.CursorY, s.State.Modes = 4, 2, core.ModeCursorVisible
	s.Extras = slices.Repeat([]core.Extra{{Link: 1}}, len(s.Cells))
	list := &List{Title: "sessions", Lines: []string{"a", "b", "c"}, Selected: 2}
	var v single
	v.Theme = sixteens
	v.Resize(20, 3)
	for i, c := range []struct {
		says string
		back int
		f    shot
		want string // the frame's rows
		over bool   // the last is the strip's
	}{
		{"nothing", 0, shot{}, "one|two|0", false},
		{"the prefix waits", 0, shot{Leads: true, Prefix: "ctrl_b"}, "one|two| 1 sh        ctrl_b", true},

		{"nothing again", 0, shot{}, "one|two|1", false},
		{"a message, or a link's URI", 0, shot{Message: "no"}, "one|two| no", true},
		{"the lines scrolled back", 1, shot{}, "above|one| 1 sh           1/1", true},
		{"the mode's line", 0, shot{Mode: &Mode{Line: 2, Lines: 4}}, "one|two| 1 sh    select 2/4", true},
		{"a text typed", 0, shot{Mode: &Mode{Line: 2, Lines: 4}, Asks: "a", Text: "b"}, "one|two| a: b    select 2/4", true},
		{"nothing, over a list", 1, shot{List: list}, "      sessions|  b|▌ c", false},
		{"a message, over a list", 1, shot{List: list, Message: "no"}, "  b|▌ c| no", true},
		{"the prefix waits, and a piece says so", 0, shot{Leads: true, Left: []Piece{{Text: "!", Style: Lit}}}, "one|two|! 1 sh", true},
		{"nothing at last", 0, shot{}, "one|two|9", false},
	} {
		if c.over {
			s.Cells[40].Rune = rune('0' + i)
			v.Damage([]uint64{1 << 2}, 0)
		}
		s.Back, c.f.Screen, c.f.Tabs, c.f.Bare = c.back, s, []Tab{tab(1, "sh", "", true)}, true
		cursor := v.Draw(&c.f)
		var rows []string
		for cells := range slices.Chunk(v.Cells, 20) {
			row := ""
			for _, cell := range cells {
				row += string(max(cell.Rune, ' '))
			}
			rows = append(rows, strings.TrimRight(row, " "))
		}
		if got := strings.Join(rows, "|"); got != c.want {
			t.Errorf("%s: the frame shows %q, want %q", c.says, got, c.want)
		}
		if shown, extras := !c.over && c.f.List == nil, v.Extras(nil, []uint64{1<<3 - 1})[2]; shown != (extras != nil) || c.f.Mode == nil && shown != cursor.Visible {
			t.Errorf("%s: the program's cursor in the last row is %+v, the extras there %v", c.says, cursor, extras)
		}
	}
}

// Where the tabs do not fit, only the shown one keeps its title, and the tabs
// start from one that keeps it in view
func TestTheShownTabIsKeptInView(t *testing.T) {
	var tabs []Tab
	for i := range 9 {
		tabs = append(tabs, tab(i+1, "a long title", "", i == 7))
	}
	var v single
	v.Resize(26, 1)
	v.Draw(&shot{Tabs: tabs, Current: 7})
	want := row(26, onBar, seg{" 6  7 ", bar}, seg{" 8 a long title ", lit}, seg{" 9 ", bar})
	if !slices.Equal(v.Cells, want) {
		t.Errorf("strip:\n%v\nwant\n%v", v.Cells, want)
	}
}

// The cursor is where the program left it, shown and shaped as it asked, and
// hidden where the frame does not show its cell or shows a list
func TestTheCursorIsWhereTheProgramLeftIt(t *testing.T) {
	s := screen(5, "", "", "")
	s.State.CursorX, s.State.CursorY, s.State.Cursor = 2, 1, uint8(terminal.CursorBar)
	for _, c := range []struct {
		name  string
		w, h  int
		modes core.Mode
		list  *List
		want  Cursor
	}{
		{"shown", 10, 5, core.ModeCursorVisible, nil, Cursor{X: 2, Y: 1, Visible: true, Shape: terminal.CursorBar}},
		{"hidden by the program", 10, 5, 0, nil, Cursor{}},
		{"past the columns drawn", 2, 5, core.ModeCursorVisible, nil, Cursor{X: 2, Y: 1, Shape: terminal.CursorBar}},
		{"past the rows drawn", 10, 2, core.ModeCursorVisible, nil, Cursor{X: 2, Y: 1, Shape: terminal.CursorBar}},
		{"under a list", 10, 5, core.ModeCursorVisible, &List{}, Cursor{}},
	} {
		var v single
		v.Resize(c.w, c.h)
		s.State.Modes = c.modes
		if got := v.Draw(&shot{Screen: s, List: c.list}); got != c.want {
			t.Errorf("%s: cursor %+v, want %+v", c.name, got, c.want)
		}
	}
}

// Lines stand over the screen in a frame of their own size with their title and a hint in its foot, from one that keeps the
// selected in view, that marked; and with no room for the frame in all of the screen's rows
func TestAListStandsOverTheScreen(t *testing.T) {
	list := &List{Title: "list", Lines: []string{"a", "b", "c", "d", "e", "f"}, Selected: 3}
	for _, c := range []struct {
		w, h int
		hint string
		want []string
	}{
		{30, 10, "Enter: select, Esc: close", []string{
			"┌─────────── list ───────────┐", "│   a                        │", "│   b                        │", "│   c                        │",
			"│ ▌ d                        │", "│   e                        │", "│   f                        │", "└ Enter: select, Esc: close ─┘", strings.Repeat("x", 30)}},
		{8, 4, "", []string{"  list", "  c", "▌ d"}},
	} {
		var v single
		v.Theme = sixteens
		v.Resize(c.w, c.h)
		list.Hint = c.hint
		v.Draw(&shot{Screen: screen(c.w, slices.Repeat([]string{strings.Repeat("x", c.w)}, c.h-1)...), List: list})
		if got := writtenOn(&v.View)[:c.h-1]; !slices.Equal(got, c.want) {
			t.Errorf("%dx%d: the list is\n%s\nwant\n%s", c.w, c.h, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

// A frame drawn from the rows damaged since the last is the frame a new view draws whole, its plane
// too, whatever changes between: rows, scrolls, sizes, the session shown, a list, what is selected
// or linked, colors, the screen reversed, the lines a view scrolled back keeps or holds, and what
// the strip shows and whether it has a row of its own; in a window with colors of its own or none,
// the strip at its foot or at its top; and on a text console
func TestAFrameDrawnFromDamageIsTheFrameDrawnWhole(t *testing.T) {
	first := slices.Repeat([]color.RGB{{R: 1, G: 2, B: 3}}, 16)
	for _, own := range []*Palette{nil, Own(color.RGB{R: 200}, color.RGB{B: 60}, first)} {
		for _, top := range []bool{false, true} {
			drawnFromDamage(t, own, top, false)
		}
	}
	drawnFromDamage(t, nil, false, true)
}

// raised is what a frame with the strip at its foot is with that at its top: the same rows below
// the strip's; but over a live screen with no row of its own, where that is all it draws over
func raised(t *testing.T, own *Palette, f *shot, w, h int) (cells []terminal.Cell, plane [][]core.Extra, at Cursor) {
	foot, bare := single{View: View{Own: own}}, single{View: View{Own: own}}
	foot.Resize(w, h)
	bare.Resize(w, h)
	at, every := foot.Draw(f), []uint64{^uint64(0)}
	cells, plane = foot.Cells, foot.Extras(nil, every)
	live := f.Screen == nil || f.Screen.Back <= 0 && !f.Screen.Held
	if said := foot.room < h; !said {
		return cells, plane, at
	} else if n := w * (h - 1); !f.Bare || !live {
		if at.Y++; f.Asks != "" && f.List == nil {
			at.Y = 0
		} else if at == (Cursor{Y: 1}) {
			at.Y = 0
		}
		return slices.Concat(cells[n:], cells[:n]), slices.Concat(plane[h-1:], plane[:h-1]), at
	}
	without := *f
	without.Leads, without.Prefix, without.Message, without.Asks, without.Mode, without.List = false, "", "", "", nil, nil
	under, y := bare.Draw(&without), h-1
	if cells, plane = slices.Concat(cells[y*w:], bare.Cells[w:]), slices.Concat(plane[y:], bare.Extras(nil, every)[1:]); f.Asks != "" {
		at.Y = 0
	} else if f.Mode == nil {
		at = under
		at.Visible = at.Visible && at.Y > 0
	} else if at.Y++; at == (Cursor{Y: 1}) {
		at.Y = 0
	} else { // the strip has the first of the screen's rows, and the mode has one less to be in
		at.Visible = at.Visible && f.Mode.Row < int(f.Screen.State.Rows)-1
	}
	var over []Rect // which the list has, and what it stands over, a row below
	if f.List != nil {
		over = append(over, foot.raised)
	}
	if f.List != nil && f.List.Under != nil {
		under := *f
		under.List = f.List.Under
		foot.Draw(&under)
		over = append(over, foot.raised)
		foot.Draw(f)
	}
	for _, r := range over {
		for y := range r.H {
			copy(cells[(r.Y+y+1)*w+r.X:][:r.W], foot.Cells[(r.Y+y)*w+r.X:][:r.W])
			at = Cursor{}
			if of := &plane[r.Y+y+1]; r.W == w {
				*of = nil
			} else if *of != nil {
				*of = append(slices.Clone(*of), make([]core.Extra, w-len(*of))...)
				clear((*of)[r.X:][:r.W])
			}
		}
	}
	return cells, plane, at
}

func drawnFromDamage(t *testing.T, own *Palette, top, console bool) {
	rng := rand.New(rand.NewPCG(5, 6))
	cell := func() core.Cell {
		return core.Cell{Rune: rune('a' + rng.IntN(26)), Bg: color.RGB{B: uint8(rng.IntN(256))}, Attrs: terminal.Attr(rng.IntN(1 << 10))}
	}
	screens := [2]*Screen{screen(7, "", "", "", ""), screen(7, "", "", "", "")}
	extras := func(n int) []core.Extra { // each cell of a link of three, or of none, and some underlined by an index, or concealed
		e, conceals := make([]core.Extra, n), rng.IntN(3) == 0
		for i, kind := range slices.Repeat([]uint8{uint8(rng.IntN(3))}, n) {
			if e[i] = (core.Extra{Link: uint32(rng.IntN(4)), Under: color.RGB{R: uint8(rng.IntN(256))}, Kind: kind}); conceals && rng.IntN(4) == 0 {
				e[i].Under, e[i].Kind = color.RGB{}, core.Concealed
			}
		}
		return e
	}
	held := func(s *Screen) { // four lines above the screen, as wide as it
		s.History = History{First: s.Top() - 4}
		for range 4 {
			l := Line{Cells: slices.Repeat([]core.Cell{cell()}, int(s.State.Cols))}
			if rng.IntN(2) == 0 {
				l.Extras = extras(len(l.Cells))
			}
			s.History.Lines = append(s.History.Lines, l)
		}
	}
	held(screens[0])
	held(screens[1])
	v := single{View: View{Own: own, Top: top, Console: console}}
	v.Resize(9, 5)
	shown, list, back, sel, prefix, message, bell, copied, bare := 0, (*List)(nil), 0, (*Selection)(nil), "", "", "", "", false
	link, mode, asks, typed := uint32(0), (*Mode)(nil), "", ""
	var sides [2][]Piece
	var tabs [2][]Tab // with either session shown, others where one of them tells anything else
	for step := range 6000 {
		s := screens[shown]
		cols, rows := int(s.State.Cols), int(s.State.Rows)
		dirty := make([]uint64, (rows+63)>>6)
		damage := v.Damage
		if s.Held { // whose rows an update changes none of
			damage = func([]uint64, int) {}
		}
		switch rng.IntN(17) {
		case 0, 1: // rows change, their extras too where the screen holds any
			for range 1 + rng.IntN(3) {
				y := rng.IntN(rows)
				s.Cells[y*cols+rng.IntN(cols)] = cell()
				if len(s.Extras) > 0 {
					copy(s.Extras[y*cols:], extras(cols))
				}
				dirty[y>>6] |= 1 << (y & 63)
			}
			damage(dirty, 0)
		case 2: // the screen scrolls a line, the one that comes in new
			copy(s.Cells, s.Cells[cols:])
			if len(s.Extras) > 0 {
				copy(s.Extras, s.Extras[cols:])
			}
			for x := range cols {
				s.Cells[(rows-1)*cols+x] = cell()
			}
			dirty[(rows-1)>>6] |= 1 << ((rows - 1) & 63)
			damage(dirty, 1)
		case 3: // the other session's rows change, unseen, and it may be shown
			other := screens[1-shown]
			other.Cells[rng.IntN(len(other.Cells))] = cell()
			if rng.IntN(2) == 0 {
				shown = 1 - shown
			}
		case 4: // the terminal resizes, at times to what has room for a text typed on the strip
			v.Resize(rng.IntN(13)+30*(rng.IntN(4)/3), rng.IntN(8))
		case 5: // the screen resizes, every row of it sent
			*s = *screen(1+rng.IntN(12), make([]string, 1+rng.IntN(7))...)
			for i := range s.Cells {
				s.Cells[i] = cell()
			}
			if rng.IntN(2) == 0 {
				s.Extras = extras(len(s.Cells))
			}
			held(s)
			v.Damage(slices.Repeat([]uint64{^uint64(0)}, 1), 0)
		case 6: // a list opens, changes or closes
			if list = nil; rng.IntN(3) > 0 {
				list = &List{Title: "t", Lines: []string{"a", "b", "c"}[:1+rng.IntN(3)], Selected: rng.IntN(3)}
				if rng.IntN(2) == 0 {
					list = &List{Title: "m", Items: []Item{{Says: "a", Key: [2]string{"b ", "c"}}, {}, {Says: "d", More: true}, {Says: "e", Off: true}}, Opens: [2]int{rng.IntN(40), rng.IntN(8)}, Selected: 2*rng.IntN(2) - rng.IntN(2)}
					if rng.IntN(2) == 0 {
						list.Under = &List{Title: "u", Lines: []string{"f", "g"}}
					}
				}
			}
		case 7: // cells are selected, or none
			if sel = nil; rng.IntN(3) > 0 {
				a, b := Spot{s.Top() - 4 + int64(rng.IntN(rows+4)), rng.IntN(cols)}, Spot{s.Top() - 4 + int64(rng.IntN(rows+4)), rng.IntN(cols)}
				sel = new(Select(s, a, b, Unit(rng.IntN(3))))
			}
		case 8: // the view scrolls back or forth
			back = rng.IntN(5)
		case 9: // the lines kept above are let go, or kept anew
			if s.History = (History{}); rng.IntN(2) == 0 {
				held(s)
			}
			v.Damage(nil, 1) // as those of a view held are drawn for that alone
		case 10: // the prefix leads or not, a message shows or not, a tab is marked or not
			prefix, message = []string{"", "ctrl_b"}[rng.IntN(2)], []string{"", "no"}[rng.IntN(2)]
			bell, copied = []string{"", "!"}[rng.IntN(2)], []string{"", "+"}[rng.IntN(2)]
			under := core.Extra{Under: color.RGB{R: 3}, Kind: uint8(rng.IntN(3))}
			sides[rng.IntN(2)], tabs = []Piece{{Text: "b中"[:rng.IntN(2)*4], Style: Lit, Under: under, Blank: rng.IntN(2) == 0}, {Text: "a"[:rng.IntN(2)], Style: Bar}}, [2][]Tab{}
		case 11: // a link is marked, or none
			link = uint32(rng.IntN(4))
		case 12: // the program sets colors, or resets them
			if s.Palette = nil; rng.IntN(3) > 0 {
				s.Palette = new(Palette)
				for range 100 {
					s.Palette[rng.IntN(258)] = 1<<24 | rng.Uint32N(1<<24)
				}
			}
		case 13: // the program reverses the screen, or puts it back
			s.State.Modes ^= core.ModeReverseScreen
		case 14: // the view holds its lines, or lets go of them
			s.Held = !s.Held
		case 15: // the mode begins, goes on, or ends, and a text is typed or none
			if mode = nil; rng.IntN(4) > 0 {
				mode = &Mode{Row: rng.IntN(8), X: rng.IntN(12), Line: rng.IntN(3), Lines: 3 + rng.IntN(100)}
			}
			asks, typed = []string{"", "a"}[rng.IntN(2)], "b中c"[:[]int{0, 1, 4, 5}[rng.IntN(4)]]
		case 16: // the strip has a row of its own, or none
			bare = !bare
		}
		screens[shown].Back = back
		if s := screens[shown]; s.Held {
			s.Hold(s.first(), s.first()+int64(s.State.Rows))
		}
		s.State.CursorX, s.State.CursorY = int32(rng.IntN(12)), int32(rng.IntN(8))
		s.State.Modes = s.State.Modes&core.ModeReverseScreen | core.Mode(rng.IntN(2))
		if tabs[shown] == nil {
			tabs[shown] = []Tab{tab(1, "one", copied, shown == 0), tab(2, "", bell, shown == 1)}
		}
		f := &shot{Screen: screens[shown], Selected: sel, Link: link, Left: sides[0], Right: sides[1],
			Tabs: tabs[shown], Current: shown, List: list, Leads: prefix != "", Prefix: prefix, Message: message, Mode: mode, Asks: asks, Text: typed, Bare: bare}
		cursor := v.Draw(f)
		whole := single{View: View{Own: own, Top: top, Console: console}}
		whole.Resize(v.W, v.H)
		if want := whole.Draw(f); !slices.Equal(v.Cells, whole.Cells) || cursor != want {
			t.Fatalf("step %d, %dx%d: the frame drawn from damage is not the frame drawn whole", step, v.W, v.H)
		}
		every := []uint64{^uint64(0)}
		past := func(row []core.Extra) bool { // the frame, or what terminal knows of
			return len(row) > v.W || slices.ContainsFunc(row, func(e core.Extra) bool { return e.Kind > core.UnderIndex })
		}
		if got, want := v.Extras(nil, every), whole.Extras(nil, every); !slices.EqualFunc(got, want, slices.Equal) || slices.ContainsFunc(got, past) {
			t.Fatalf("step %d, %dx%d: the plane of the frame drawn from damage is\n%v\nand of the frame drawn whole\n%v", step, v.W, v.H, got, want)
		}
		if !top || v.H == 0 {
			continue
		}
		cells, plane, at := raised(t, own, f, v.W, v.H)
		if !slices.Equal(v.Cells, cells) || !slices.EqualFunc(v.Extras(nil, every), plane, slices.Equal) {
			t.Fatalf("step %d, %dx%d: the strip at the top, the frame is\n%v\nwant\n%v", step, v.W, v.H, v.Cells, cells)
		}
		if at.Visible != cursor.Visible || at.Visible && at != cursor {
			t.Fatalf("step %d, %dx%d: the strip at the top, the cursor is %+v, want %+v", step, v.W, v.H, cursor, at)
		}
	}
}

// joining are runes that take a cell, a pair or none, and join the one before or not by
// what that is
var joining = []rune("ab1 é中❤👩🚀🏽하\u0301\u0323\u20e3\u200b\u200d\u200d\ufe0f")

// laid is a cell as a view or a core lays a text in it: its runes, a spacer's "\x00", and
// whether it is a pair's
type laid struct {
	runes string
	attrs terminal.Attr
}

// lay is cells with the runes of their clusters, as name has them
func lay(cells []core.Cell, name func(n rune) string) (all []laid) {
	for _, c := range cells {
		l := laid{string(c.Rune), c.Attrs & (terminal.AttrWide | terminal.AttrSpacer)}
		if c.Rune >= core.ClusterFirst {
			l.runes = name(c.Rune)
		}
		all = append(all, l)
	}
	return all
}

// A piece's text, and a text typed as far back from its end as there is room, is laid in cells as
// a core lays it, whatever runes join in it: a cluster by a number the terminal is told the
// runes of, or where there is none to tell by its first
func TestATextIsLaidInCellsAsACoreLaysIt(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 12))
	clusters := 0
	for range 30000 {
		var runes []rune
		for range 1 + rng.IntN(30) {
			runes = append(runes, joining[rng.IntN(len(joining))])
		}
		text, k := string(runes), vt.New(80, 1, 0)
		k.Feed([]byte(text))
		row := make([]core.Cell, 80)
		k.Rows(row, 0, 1)
		want := lay(row[:k.State().CursorX], func(n rune) string { clusters++; return string(k.Cluster(nil, n)) })
		names := map[rune]string{}
		v, plain := single{View: View{Name: func(n rune, runes string) { names[n] = runes }}}, single{View: View{}}
		shows := func(what string, w int, f *shot, from int, want []laid) {
			t.Helper()
			for _, v := range []*single{&v, &plain} {
				v.Resize(w, 1)
				v.Draw(f)
			}
			all := lay(v.Cells[from:], func(n rune) string { return names[n] })
			for x, l := range want {
				first, _ := utf8.DecodeRuneInString(l.runes)
				if c := plain.Cells[from+x]; all[x] != l || c.Rune != first || c.Attrs != v.Cells[from+x].Attrs {
					t.Fatalf("%s %+q: cell %d shows %+q, or with no numbers %+q; a core has %+q there", what, text, x, all[x].runes, c.Rune, l.runes)
				}
			}
		}
		n := min(len(want), 24)
		if n < len(want) && want[n].attrs&terminal.AttrSpacer != 0 {
			n-- // no room is left for the pair
		}
		shows("a piece", 24, &shot{Left: []Piece{{Text: text}}}, 0, want[:n])
		room := rng.IntN(20)
		if from := len(want) - room; from > 0 {
			if from < len(want) && want[from].attrs&terminal.AttrSpacer != 0 {
				from++
			}
			want = want[from:]
		}
		shows("typed", len(" a: ")+room+1+len(" select 0/0 "), &shot{Screen: screen(1, ""), Mode: &Mode{}, Asks: "a", Text: text}, len(" a: "), want)
		if v.typed != len(" a: ")+len(want) {
			t.Fatalf("%+q typed in %d cells: the next goes at %d, want it after %d", text, room, v.typed, len(want))
		}
	}
	if clusters < 50000 {
		t.Errorf("the texts held %d clusters: too few to tell", clusters)
	}
}

// The numbers a view gives are past any a core does, each cluster's one while a tab, a
// message, a text typed or a list shows it and named nothing after, whatever is drawn
// between; with more clusters than numbers the rest are drawn as their first runes
func TestAClusterHasANumberWhileItIsShown(t *testing.T) {
	const cores = core.ClusterFirst + core.ClusterMost
	rng := rand.New(rand.NewPCG(13, 14))
	names := map[rune]string{}
	v := single{View: View{Name: func(n rune, runes string) {
		if names[n] = runes; runes == "" {
			delete(names, n)
		}
	}}}
	v.Resize(60, 8)
	text := func(letters, marks int) string { // clusters of a letter and a mark, and plain ones
		var b []rune
		for range 1 + rng.IntN(20) {
			if b = append(b, rune('a'+rng.IntN(letters))); rng.IntN(3) > 0 {
				b = append(b, rune(0x300+rng.IntN(marks)))
			}
		}
		return string(b)
	}
	f, full := &shot{Tabs: []Tab{tab(1, "", "", true), tab(2, "", "", false)}}, 0
	for step := range 20000 {
		switch rng.IntN(8) {
		case 7:
			f.Left, f.Right = []Piece{{Text: text(3, 3), Blank: rng.IntN(3) == 0}}, []Piece{{Text: text(3, 3)}}
		case 0, 1:
			f.Tabs = slices.Clone(f.Tabs)
			f.Tabs[rng.IntN(2)].Text = text(3, 3)
		case 2:
			f.Message = []string{"", text(3, 3)}[rng.IntN(2)]
		case 3:
			if f.Asks = ""; rng.IntN(2) == 0 {
				f.Asks, f.Text = "a", text(3, 3)
			}
		case 4:
			if f.List = nil; rng.IntN(2) == 0 {
				f.List = &List{Title: text(3, 3), Lines: []string{text(3, 3), text(3, 3)}}
			}
		case 5:
			v.Resize(rng.IntN(70), 1+rng.IntN(8))
		case 6:
			f.Bare = !f.Bare
		}
		if step%1000 == 999 { // more than there are numbers for
			v.Resize(200, 60)
			f.List = &List{Lines: make([]string, 59)}
			for i := range 9 * 59 {
				f.List.Lines[i%59] += text(26, 0x70)
			}
		}
		v.Draw(f)
		held := map[rune]bool{}
		for _, c := range v.Cells {
			if c.Rune >= core.ClusterFirst {
				held[c.Rune] = true
			}
		}
		runes := map[string]bool{}
		for n, name := range names {
			if !held[n] || n < cores || n >= core.ClusterFirst+terminal.ClusterMost || runes[name] {
				t.Fatalf("step %d: %#x is %+q, in a cell %v", step, n, name, held[n])
			}
			runes[name] = true
		}
		if len(held) != len(names) {
			t.Fatalf("step %d: %d numbers are in cells, %d have names", step, len(held), len(names))
		}
		if len(names) == ownMost {
			full++
		}
	}
	if full < 10 {
		t.Errorf("every number was taken %d times", full)
	}
}

// under is what the cells were that v's last frame drew over, which the next begins with
func under(v *View) (cells []terminal.Cell) {
	for _, c := range v.covered {
		cells = append(cells, c.cell)
	}
	return cells
}

// So has a cluster on the line of the pane with the focus, whatever the strip or that line says next
func TestALabelsClusterHasANumberWhileItIsShown(t *testing.T) {
	names := map[rune]string{}
	v := &View{Name: func(n rune, runes string) {
		if names[n] = runes; runes == "" {
			delete(names, n)
		}
	}}
	v.Resize(12, 7)
	f := &Frame{Borders: []Border{{Rect{Y: 2, W: 12, H: 1}, false}}, Tabs: []Tab{tab(1, "", "", true)},
		Panes: []*Pane{{Screen: screen(12, "", ""), Place: Rect{W: 12, H: 2}}, {Screen: screen(12, "", ""), Place: Rect{Y: 3, W: 12, H: 3}}}}
	rng := rand.New(rand.NewPCG(15, 16))
	for step := range 2000 {
		switch rng.IntN(4) {
		case 0:
			f.Label = []string{"", " e\u0301 ", " o\u0301e\u0301 ", " x "}[rng.IntN(4)]
		case 1:
			f.Message = []string{"", "a\u0301", "e\u0301"}[rng.IntN(3)]
		case 2:
			f.Focus = rng.IntN(2)
		case 3:
			if f.List = nil; rng.IntN(2) == 0 {
				f.List = &List{Title: "o\u0301"}
			}
		}
		v.Draw(f)
		held := map[rune]bool{}
		for _, c := range append(under(v), v.Cells...) {
			if c.Rune >= core.ClusterFirst {
				if held[c.Rune] = true; names[c.Rune] == "" {
					t.Fatalf("step %d: %#x is in a cell and names nothing", step, c.Rune)
				}
			}
		}
		if len(held) != len(names) {
			t.Fatalf("step %d: %d numbers are in cells, %d have names", step, len(held), len(names))
		}
	}
}

// lines is a screen of cols holding rows below the history kept of above, from
// line first on; a row ending in '\\' wraps, and '·' is an erased cell
func lines(cols int, first int64, above []string, rows ...string) *Screen {
	h := History{First: first}
	var held []Line
	for _, text := range append(append([]string{}, above...), rows...) {
		cells, wrap := make([]core.Cell, cols), strings.HasSuffix(text, "\\")
		text = strings.TrimSuffix(text, "\\")
		x := 0
		for _, r := range text {
			switch {
			case r == '·':
			case terminal.RuneWidth(r) == 2:
				cells[x], cells[x+1] = core.Cell{Rune: r, Attrs: terminal.AttrWide}, core.Cell{Attrs: terminal.AttrSpacer}
				x++
			default:
				cells[x].Rune = r
			}
			x++
		}
		held = append(held, Line{Cells: cells, Wraps: wrap})
	}
	h.Lines = held[:len(above)]
	s := &Screen{State: core.State{Cols: int32(cols), Rows: int32(len(rows)), Lines: uint64(first) + uint64(len(above)),
		History: int32(len(above))}, Wraps: make([]uint64, 1), History: h}
	for y, l := range held[len(above):] {
		s.Cells = append(s.Cells, l.Cells...)
		if l.Wraps {
			s.Wraps[0] |= 1 << y
		}
	}
	return s
}

// A selection's text over a screen and the history kept above it: a row that
// wraps joined to the next, the erased cells after a row's last rune cut, a
// wide rune once however its pair is cut, by cell, by word and by line
func TestASelectionsTextIsTheTextItHolds(t *testing.T) {
	s := lines(10, 2, []string{"see http:/\\", "/x.y/z end", "中文·ab"}, "$ ls -la", "x··y", "")
	at := func(line int64, x int) Spot { return Spot{line, x} }
	for _, c := range []struct {
		name string
		a, b Spot
		by   Unit
		want string
	}{
		{"a wrapped row joined", at(2, 4), at(3, 5), ByCell, "http://x.y/z"},
		{"history into the screen", at(3, 7), at(5, 3), ByCell, "end\n中文 ab\n$ ls"},
		{"the erased cells before a rune kept", at(6, 0), at(6, 9), ByCell, "x  y"},
		{"to the next line's start", at(5, 5), at(6, 0), ByCell, "-la\nx"},
		{"backwards, a pair cut at each end", at(4, 3), at(4, 1), ByCell, "中文"},
		{"a word through a wrap", at(3, 1), at(3, 1), ByWord, "http://x.y/z"},
		{"a word ended by blanks", at(5, 6), at(5, 6), ByWord, "-la"},
		{"a wide rune's word from its spacer", at(4, 3), at(4, 3), ByWord, "中文"},
		{"a line through a wrap", at(3, 8), at(3, 8), ByLine, "see http://x.y/z end"},
		{"no line past the screen's last", at(6, 2), at(9, 0), ByLine, "x  y\n"},
	} {
		if got := Text(s, Select(s, c.a, c.b, c.by)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A selection reads a cluster as its runes and a double press takes one as a
// word's
func TestASelectionReadsAClusterAsItsRunes(t *testing.T) {
	s := lines(10, 2, nil, "cafe ok")
	s.Cells[3].Rune, s.Names = core.ClusterFirst, []string{"e\u0301"}
	if got := Text(s, Select(s, Spot{2, 1}, Spot{2, 1}, ByWord)); got != "cafe\u0301" {
		t.Errorf("the word a marked e ends reads %q", got)
	}
}

// The plane a frame goes with holds each row's extras as the view shows the
// row, a line of history among them, and none for the strip or a list
func TestAFramesPlaneIsItsRowsExtras(t *testing.T) {
	s := lines(4, 2, []string{"old"}, "ab", "cd")
	s.Extras = make([]core.Extra, 8)
	s.Extras[5].Link, s.History.Lines[0].Extras = 1, []core.Extra{{Link: 7}, {}, {}, {}}
	v := new(single)
	v.Resize(4, 3)
	links := func() (got [3]uint32) {
		for y, row := range v.Extras(nil, []uint64{2}) {
			for _, e := range row {
				got[y] += e.Link
			}
		}
		return got
	}
	if v.Draw(&shot{Screen: s}); links() != [3]uint32{0, 1, 0} {
		t.Errorf("the live screen's rows hold the links %v", links())
	}
	if s.Back = 1; v.Draw(&shot{Screen: s}) != (Cursor{}) || links() != [3]uint32{7, 0, 0} {
		t.Errorf("scrolled back a line the rows hold the links %v", links())
	}
	if v.Draw(&shot{Screen: s, List: &List{}}); links() != [3]uint32{} {
		t.Errorf("under a list the rows hold the links %v", links())
	}
}

// What a program conceals is drawn as blanks on the ground it has, a pair and what is underlined too, on the live
// screen, of the lines above it and beside another pane, and shown once it is no more: the screen's cells have it all
// the while, and no extra that goes to the terminal says so
func TestConcealedTextIsDrawnBlank(t *testing.T) {
	k := vt.New(6, 2, 10)
	k.Feed([]byte("a\x1b[8;4;9;44mb漢\x1b]8;;u\ac\x1b]8;;\a\x1b[md\r\n\r\nx\x1b[8my"))
	s, h := &Screen{State: k.State()}, hold(k)
	s.Cells, s.Extras, s.History = h.cells[6:], make([]core.Extra, 12), History{First: s.Top() - 1, Lines: []Line{{Cells: h.cells[:6], Extras: make([]core.Extra, 6)}}}
	k.Extras(s.Extras, 0, 2)
	k.Extras(s.History.Lines[0].Extras, -1, 1)
	v := new(single)
	v.Resize(6, 3)
	drawn := func(back int, want ...string) {
		t.Helper()
		s.Back = back
		v.Draw(&shot{Screen: s})
		for y, text := range want {
			cells, got := v.Cells[y*6:(y+1)*6], ""
			for _, c := range cells {
				got += string(max(c.Rune, ' '))
			}
			if got != text {
				t.Errorf("scrolled back %d row %d is drawn as %q, want %q", back, y, got, text)
			}
			if c := cells[2]; text == "a    d" && (c.Bg.R != 4 || c.Attrs != terminal.AttrFgDefault|terminal.AttrBg256) {
				t.Errorf("a concealed cell is drawn as %+v", c)
			}
			for x, e := range v.Extras(nil, []uint64{3})[y] {
				if e.Kind != 0 || (e.Link != 0) != (text == "a    d" && x == 4) {
					t.Errorf("the cell at %d, %d has %+v beside it", x, y, e)
				}
			}
		}
	}
	drawn(0, "      ", "x     ")
	drawn(1, "a    d", "      ")
	if cells, _, _ := s.Row(s.Top() - 1); cells[1].Rune != 'b' || cells[2].Rune != '漢' {
		t.Errorf("the line above the screen holds %+v", cells)
	}
	s.Extras[7] = core.Extra{}
	v.Damage([]uint64{2}, 0)
	drawn(0, "      ", "xy    ")
	if pieces := Read([]byte("a\x1b[8;4mb漢\x1b[mc"), Bar); len(pieces) != 1 || pieces[0].Text != "a   c" || pieces[0].Under != (core.Extra{}) {
		t.Errorf("on the strip it is %+v", pieces)
	}
}

// What a view shows is found again on the rows another width cuts it into, from the row that
// holds its first rune: at a line's start where it began one, of more than one such place
// on the nearest, and by its lines of history alone where those of the screen changed
func TestWhatAViewShowsIsFoundOnTheRowsAWidthCuts(t *testing.T) {
	was := lines(8, 0, []string{"2", "", "中文", "one two·\\", "three", "12", "2", "中文"}, "$ ls", "") // erased where now has a space
	above := []string{"2", "", "中文", "one \\", "two \\", "thre\\", "e", "12", "2", "中文"}
	now, changed := lines(4, 20, above, "$ ls", "2"), lines(4, 20, above, "$ cd", "x")
	for _, c := range []struct {
		name            string
		first, n        int64
		at, on, further int64 // where it is looked for, and found: now, and where the screen changed; -1 nowhere
	}{
		{"a line, over its wraps and those after it", 3, 4, 30, 23, 23},
		{"a row a line goes on in", 4, 2, 20, 25, 25},
		{"a line that ends as another does", 6, 1, 27, 28, 28},
		{"the nearest above", 6, 1, 22, 20, 20},
		{"the nearest below, on the screen", 6, 1, 41, 31, 28},
		{"a blank line", 1, 1, 29, 21, 21},
		{"a line there twice, by the screen's, but for its last blank row", 7, 3, 21, 29, 22},
		{"the screen's own rows, none of them history's", 8, 2, 21, 30, -1},
		{"a line not held", -3, 2, 20, -1, -1},
	} {
		for s, on := range map[*Screen]int64{now: c.on, changed: c.further} {
			if line, ok := s.Find(was.Shown(c.first, c.n), 20, c.at); ok != (on >= 0) || ok && line != on {
				t.Errorf("%s: found on line %d, %v, want %d", c.name, line, ok, on)
			}
		}
	}
	if line, ok := now.Find(lines(4, 0, []string{"3"}, "").Shown(0, 1), 20, 27); ok {
		t.Errorf("text held no more is found on line %d", line)
	}
}

// A view shows the cells selected in reverse video, a wide rune's pair whole
// at either end; scrolled back, the lines kept above the screen over its top
// rows, the cursor with its cell, and on the strip the lines back of those held
func TestAViewShowsTheCellsSelectedAndTheLinesAbove(t *testing.T) {
	s := lines(6, 10, []string{"one", "two", "a中b"}, "f中r", "five")
	h := &s.History
	s.State.CursorX, s.State.Modes = 1, core.ModeCursorVisible
	rev := func(cells []core.Cell) []core.Cell {
		cells = slices.Clone(cells)
		for i := range cells {
			cells[i].Attrs ^= terminal.AttrReverse
		}
		return cells
	}
	blank := row(6, none)
	for _, c := range []struct {
		name   string
		back   int
		a, b   Spot
		want   []terminal.Cell
		strip  []terminal.Cell
		cursor Cursor
	}{
		{"live, to a wide rune", 0, Spot{13, 0}, Spot{13, 1},
			slices.Concat(rev(s.Cells[:3]), s.Cells[3:6], blank, s.Cells[6:], blank),
			row(12, onBar, seg{" 1 ", lit}), Cursor{X: 1, Y: 0, Visible: true}},
		{"scrolled back, from a spacer", 1, Spot{12, 2}, Spot{13, 0},
			slices.Concat(h.Lines[2].Cells[:1], rev(h.Lines[2].Cells[1:]), blank, rev(s.Cells[:1]), s.Cells[1:6], blank),
			row(12, onBar, seg{" 1 ", lit}, seg{"    ", bar}, seg{" 1/3 ", lit}), Cursor{X: 1, Y: 1, Visible: true}},
	} {
		sel := Select(s, c.a, c.b, ByCell)
		s.Back = c.back
		var v single
		v.Resize(12, 3)
		cursor := v.Draw(&shot{Screen: s, Selected: &sel, Tabs: []Tab{tab(1, "", "", true)}})
		if want := append(c.want, c.strip...); !slices.Equal(v.Cells, want) {
			t.Errorf("%s: frame\n%v\nwant\n%v", c.name, v.Cells, want)
		}
		if cursor != c.cursor {
			t.Errorf("%s: cursor %+v, want %+v", c.name, cursor, c.cursor)
		}
	}
}

// A link's cells are marked wherever a view shows them, on the screen and in the
// lines kept above it: underlined, but where its program underlines them; no other
// link's are
func TestALinksCellsAreMarkedWhereverTheyAreShown(t *testing.T) {
	s := lines(5, 10, []string{"above", "seven"}, "7.7 8", "none")
	linked := func(links ...uint32) (e []core.Extra) {
		for _, n := range links {
			e = append(e, core.Extra{Link: n})
		}
		return e
	}
	s.History.Lines[1].Extras = linked(7, 7, 7, 7, 7)
	s.Extras = append(linked(7, 7, 7, 0, 8), make([]core.Extra, 5)...)
	s.Cells[1].Attrs = terminal.AttrUnderline
	for p, want := range map[Spot]uint32{{11, 4}: 7, {12, 1}: 7, {12, 3}: 0, {12, 4}: 8, {13, 0}: 0, {10, 0}: 0, {14, 0}: 0, {9, 0}: 0, {12, 5}: 0, {11, -1}: 0} {
		if got := s.Link(p); got != want {
			t.Errorf("the cell at %+v is of link %d, want %d", p, got, want)
		}
	}
	const on = terminal.AttrUnderline
	for back, want := range [][]terminal.Attr{{on, 0, on, 0, 0}, {on, on, on, on, on, on, 0, on, 0, 0}} {
		var v single
		v.Resize(5, 4)
		s.Back = back
		v.Draw(&shot{Screen: s, Link: 7})
		for i, attrs := range want {
			if got := v.Cells[i].Attrs; got != attrs {
				t.Errorf("scrolled back %d: cell %d is drawn in %#x, want %#x", back, i, got, attrs)
			}
		}
	}
}

// A screen's cells are drawn in the colors its program set, on the screen and in
// the lines kept above it: an index and the terminal's own where it set them, and
// no other color, nor the frame past the screen, nor the strip
func TestCellsAreDrawnInTheColorsTheirProgramSet(t *testing.T) {
	const own, fg, bg = terminal.AttrFgDefault | terminal.AttrBgDefault, terminal.AttrFg256, terminal.AttrBg256
	red, blue, ink, paper := color.RGB{R: 0xf1, G: 2, B: 3}, color.RGB{R: 4, G: 5, B: 0xf6}, color.RGB{R: 7}, color.RGB{B: 8}
	all := &Palette{1: 1<<24 | 0xf10203, 200: 1<<24 | 0x0405f6, 256: 1<<24 | 0x070000, 257: 1<<24 | 0x000008}
	cells := []core.Cell{
		{Rune: 'a', Attrs: own},
		{Rune: 'b', Fg: color.RGB{R: 1}, Bg: color.RGB{R: 200}, Attrs: fg | bg | terminal.AttrBold},
		{Rune: 'c', Fg: color.RGB{R: 2}, Bg: color.RGB{R: 1}, Attrs: fg | terminal.AttrReverse}, // an index not set, a color as it is
		{Fg: color.RGB{R: 1}, Bg: color.RGB{R: 1}, Attrs: own | fg | bg},                        // the terminal's own, whatever the index
	}
	for _, c := range []struct {
		name    string
		palette *Palette
		want    []terminal.Cell
	}{
		{"none", nil, cells},
		{"all four", all, []terminal.Cell{{Rune: 'a', Fg: ink, Bg: paper}, {Rune: 'b', Fg: red, Bg: blue, Attrs: terminal.AttrBold}, cells[2],
			{Fg: ink, Bg: paper}}},
		{"its background alone", &Palette{257: 1<<24 | 0x000008}, []terminal.Cell{{Rune: 'a', Bg: paper, Attrs: terminal.AttrFgDefault}, cells[1],
			cells[2], {Fg: color.RGB{R: 1}, Bg: paper, Attrs: terminal.AttrFgDefault | fg}}},
	} {
		s := &Screen{State: core.State{Cols: 4, Rows: 1, Lines: 1, History: 1}, Cells: cells, Palette: c.palette,
			History: History{Lines: []Line{{Cells: cells}}}}
		for s.Back = range 2 {
			var v single
			v.Resize(6, 3)
			v.Draw(&shot{Screen: s, Tabs: []Tab{tab(1, "", "", true)}})
			if got, want := v.Cells[:12], slices.Concat(c.want, row(8, none)); !slices.Equal(got, want) {
				t.Errorf("%s, scrolled back %d:\n%+v\nwant\n%+v", c.name, s.Back, got, want)
			}
			if strip := v.Cells[12]; strip != (terminal.Cell{Rune: ' ', Attrs: lit}) {
				t.Errorf("%s: the strip is drawn in %+v", c.name, strip)
			}
		}
	}
}

// pair is the colors a cell is drawn in
type pair struct{ fg, bg color.RGB }

// pairs are those of each of cells
func pairs(cells []terminal.Cell) (ps []pair) {
	for _, c := range cells {
		var p pair
		p.fg, p.bg = terminal.CellColors(c)
		ps = append(ps, p)
	}
	return ps
}

// A window's own colors are its foreground, its background and the palette's first sixteen
// under those a program sets, which go over them and, reset, give way to them; and alone
// where no program draws, on the strip, in a list and past the screen. One the terminal draws
// so by itself is none.
func TestAWindowsOwnColorsLieUnderAPrograms(t *testing.T) {
	const own, fg, bg = plain, terminal.AttrFg256, terminal.AttrBg256
	index := func(i uint8) color.RGB { return color.RGB{R: i} }
	ink, paper, five := color.RGB{R: 0xc0, G: 0xca, B: 0xf5}, color.RGB{R: 0x1a, G: 0x1b, B: 0x26}, color.RGB{R: 1, G: 2, B: 3}
	var first []color.RGB
	for i := range uint8(16) {
		first = append(first, color.Xterm256(i))
	}
	first[5] = five
	cells := []core.Cell{{Rune: 'a', Attrs: own}, {Rune: 'b', Attrs: own | terminal.AttrReverse}, {Rune: 'c', Fg: index(5), Bg: index(6), Attrs: fg | bg},
		{Rune: 'd', Fg: index(200), Bg: index(5), Attrs: fg | bg}, {Rune: 'e', Fg: index(5), Bg: index(5)}}
	s := &Screen{State: core.State{Cols: 5, Rows: 1}, Cells: cells}
	v := single{View: View{Own: Own(ink, paper, first), Theme: sixteens}}
	v.Resize(6, 3)
	six, last := color.Xterm256(6), color.Xterm256(200)
	alone := []pair{{ink, paper}, {paper, ink}, {five, six}, {last, five}, {index(5), index(5)}}
	red, blue := color.RGB{R: 0xf0}, color.RGB{B: 0xf0}
	for _, c := range []struct {
		name string
		set  *Palette
		want []pair
	}{
		{"none", nil, alone},
		{"its background and an index", &Palette{5: 1<<24 | 0xf00000, 257: 1<<24 | 0x0000f0}, []pair{{ink, blue}, {blue, ink}, {red, six}, {last, red}, alone[4]}},
		{"that index reset", &Palette{257: 1<<24 | 0x0000f0}, []pair{{ink, blue}, {blue, ink}, alone[2], alone[3], alone[4]}},
		{"each reset", nil, alone},
	} {
		s.Palette = c.set
		v.Draw(&shot{Screen: s, Tabs: []Tab{tab(1, "", "", true)}})
		if got := pairs(v.Cells[:5]); !slices.Equal(got, c.want) {
			t.Errorf("of the program's %s: the cells are drawn in %v, want %v", c.name, got, c.want)
		}
		if got, want := pairs(append(v.Cells[5:12:12], v.Cells[12], v.Cells[17])), append(slices.Repeat([]pair{{ink, paper}}, 8), pair{paper, ink}); !slices.Equal(got, want) {
			t.Errorf("of the program's %s: past the screen, on the tab shown and beside it cells are drawn in %v, want %v", c.name, got, want)
		}
		v.Draw(&shot{Screen: s, Tabs: []Tab{tab(1, "", "", true)}, List: &List{Title: "t", Lines: []string{"a"}}})
		if got, want := pairs([]terminal.Cell{v.Cells[2], v.Cells[8]}), []pair{{paper, ink}, {ink, paper}}; !slices.Equal(got, want) {
			t.Errorf("of the program's %s: a list's line chosen and what is under it are drawn in %v, want %v", c.name, got, want)
		}
	}
	first[5] = color.Xterm256(5)
	if drawn := pairs([]terminal.Cell{{Attrs: own}})[0]; Own(drawn.fg, drawn.bg, first) != nil {
		t.Error("the terminal's own colors make a palette")
	}
}

// An underline's color by index is the color a cell of that index is drawn in, whatever
// colors its program set and its screen reversed or not, on the screen and in the lines
// kept above it; no other color of one changes, no link, nor the extras the session keeps
func TestAnUnderlinesIndexIsReadAsACells(t *testing.T) {
	const n = 256
	cells, extras := make([]core.Cell, n+2), make([]core.Extra, n+2)
	for i := range n {
		index := color.RGB{R: uint8(i)}
		cells[i] = core.Cell{Rune: 'x', Fg: index, Attrs: terminal.AttrFg256 | terminal.AttrUnderline}
		extras[i] = core.Extra{Link: uint32(i % 3), Under: index, Kind: core.UnderIndex}
	}
	extras[n], extras[n+1] = core.Extra{Under: color.RGB{R: 7}, Kind: core.UnderRGB}, core.Extra{Link: 9}
	kept := slices.Clone(extras)
	s := &Screen{State: core.State{Cols: n + 2, Rows: 1, Lines: 1, History: 1}, Cells: cells, Extras: extras,
		History: History{Lines: []Line{{Cells: cells, Extras: extras}}}}
	set, own := &Palette{0: 1<<24 | 0x010203, 5: 1 << 24, 200: 1<<24 | 0xa0b0c0}, &Palette{5: 1<<24 | 0x0a0b0c, 7: 1<<24 | 0x0d0e0f}
	for _, colors := range [][2]*Palette{{}, {set}, {nil, own}, {set, own}} { // the program's, and the window's own
		for _, modes := range []core.Mode{0, core.ModeReverseScreen} {
			for s.Back = range 2 {
				s.Palette, s.State.Modes = colors[0], modes
				v := single{View: View{Own: colors[1]}}
				v.Resize(n+2, 2)
				v.Draw(&shot{Screen: s})
				plane := v.Extras(nil, []uint64{1})[0]
				for i, e := range plane {
					want := kept[i]
					if c := v.Cells[i]; i < n && c.Attrs&terminal.AttrFg256 == 0 {
						want.Under, want.Kind = c.Fg, core.UnderRGB
					} else if i < n {
						want.Under = c.Fg
					}
					if e != want {
						t.Fatalf("colors set %v, reversed %v, scrolled back %d: the extra of cell %d is %+v, want %+v", colors, modes != 0, s.Back, i, e, want)
					}
				}
				if len(plane) != n+2 || !slices.Equal(extras, kept) {
					t.Fatalf("the plane is of %d cells, the session's own %+v", len(plane), extras)
				}
			}
		}
	}
}

// A reversed screen is drawn in the colors xterm draws one in: the terminal's own two
// swapped, the palette's 0 with 7 and 8 with 15, every other as it is, a cell reversed by
// its program the other way round; put back, it is as it was. Its history is reversed
// with it, what its program set and the user selected go over it, and the strip and
// the cells past it are not its.
func TestAReversedScreenIsDrawnAsXtermDrawsIt(t *testing.T) {
	const own, fg, bg = plain, terminal.AttrFg256, terminal.AttrBg256
	index := func(i uint8) color.RGB { return color.RGB{R: i} }
	ink, paper := terminal.CellColors(terminal.Cell{Attrs: own})
	cells := []core.Cell{
		{Rune: 'a', Attrs: own | terminal.AttrBold}, {Rune: 'b', Attrs: own | terminal.AttrReverse},
		{Rune: 'c', Fg: index(1), Attrs: fg | terminal.AttrBgDefault}, {Rune: 'd', Bg: index(1), Attrs: bg | terminal.AttrFgDefault},
		{Rune: 'e', Fg: index(7), Attrs: fg | terminal.AttrBgDefault | terminal.AttrReverse}, {Attrs: own},
	}
	want := []pair{{paper, ink}, {ink, paper}, {color.Xterm256(1), ink}, {paper, color.Xterm256(1)}, {ink, color.Xterm256(0)}, {paper, ink}}
	swapped := map[uint8]uint8{0: 7, 7: 0, 8: 15, 15: 8}
	for i := range uint8(32) { // each index beside an RGB color whose red is that index
		to, ok := swapped[i]
		if !ok {
			to = i
		}
		cells = append(cells, core.Cell{Rune: 'f', Fg: index(i), Bg: index(i), Attrs: fg}, core.Cell{Rune: 'g', Fg: index(i), Bg: index(i), Attrs: bg})
		want = append(want, pair{color.Xterm256(to), index(i)}, pair{index(i), color.Xterm256(to)})
	}
	n := len(cells)
	s := &Screen{State: core.State{Cols: int32(n), Rows: 1, Lines: 1, History: 1}, Cells: cells, History: History{Lines: []Line{{Cells: cells}}}}
	var v single
	v.Resize(n+1, 3)
	draw := func(modes core.Mode, back int, sel *Selection) []terminal.Cell {
		s.State.Modes, s.Back = modes, back
		v.Draw(&shot{Screen: s, Tabs: []Tab{tab(1, "", "", true)}, Selected: sel})
		if beside, strip := v.Cells[n], v.Cells[2*(n+1)]; beside != none || strip != (terminal.Cell{Rune: ' ', Attrs: lit}) {
			t.Errorf("modes %#x: past the screen a cell is drawn in %+v, the strip in %+v", modes, beside, strip)
		}
		return v.Cells[:n]
	}
	for back := range 2 {
		if got := draw(core.ModeReverseScreen, back, nil); !slices.Equal(pairs(got), want) {
			t.Errorf("scrolled back %d, a reversed screen is drawn\n%v\nwant\n%v", back, pairs(got), want)
		} else if got[0].Rune != 'a' || got[0].Attrs&terminal.AttrBold == 0 {
			t.Errorf("a bold a is drawn as %+v", got[0])
		}
		if got := draw(0, back, nil); !slices.Equal(got, cells) {
			t.Errorf("put back, the screen is drawn\n%+v\nwant\n%+v", got, cells)
		}
	}
	if got := pairs(draw(core.ModeReverseScreen, 0, &Selection{End: Spot{Line: 1}, Start: Spot{Line: 1}})); got[0] != (pair{ink, paper}) || got[1] != want[1] {
		t.Errorf("the first cell selected, the first two are drawn in %v", got[:2])
	}
	s.Palette = &Palette{0: 1<<24 | 0x010000, 7: 1<<24 | 0x020000, 256: 1<<24 | 0x030000, 257: 1<<24 | 0x040000}
	got := pairs(draw(core.ModeReverseScreen, 0, nil))
	for i, want := range map[int]pair{0: {index(4), index(3)}, 4: {index(3), index(1)}} {
		if got[i] != want {
			t.Errorf("in the colors its program set, cell %d is drawn in %v, want %v", i, got[i], want)
		}
	}
}

// The mode's cursor is the terminal's, a block that is shown though the program hides its
// own, and a line under a cell selected, which a block would show as one that is not; as a
// text is typed it stands on the strip behind that, where there is room
func TestTheModesCursor(t *testing.T) {
	s := screen(30, "abc", "", "")
	s.State.CursorX, s.State.Modes, s.State.Lines, s.Held = 9, 0, 40, true
	at := func(x, y int, shape terminal.CursorShape) Cursor {
		return Cursor{X: x, Y: y, Shape: shape, Visible: true}
	}
	from := func(y0, x0, y1, x1 int) *Selection {
		return &Selection{Spot{40 + int64(y0), x0}, Spot{40 + int64(y1), x1}}
	}
	mode := Mode{Row: 1, X: 2, Line: 7, Lines: 9}
	for _, c := range []struct {
		what string
		w    int
		mode Mode
		sel  *Selection
		want Cursor
	}{
		{"over the lines", 30, mode, nil, at(2, 1, terminal.CursorBlock)},
		{"over the one cell selected", 30, mode, from(1, 2, 1, 2), at(2, 1, terminal.CursorUnderline)},
		{"at the end of what is selected", 30, mode, from(0, 5, 1, 2), at(2, 1, terminal.CursorUnderline)},
		{"at its start", 30, mode, from(1, 2, 2, 0), at(2, 1, terminal.CursorUnderline)},
		{"beside it", 30, mode, from(1, 3, 2, 0), at(2, 1, terminal.CursorBlock)},
		{"typing 中a", 30, Mode{Lines: 9}, nil, at(10, 3, terminal.CursorBlock)},
		{"typing a", 4, Mode{Lines: 9}, nil, Cursor{}},
	} {
		var v single
		v.Resize(c.w, 4)
		f := &shot{Screen: s, Mode: &c.mode, Selected: c.sel}
		if text, typing := strings.CutPrefix(c.what, "typing "); typing {
			f.Asks, f.Text = "back", text
		}
		got := v.Draw(f)
		if !c.want.Visible {
			got = Cursor{Visible: got.Visible && got.X < c.w}
		}
		if got != c.want {
			t.Errorf("%s the cursor is %+v, want %+v", c.what, got, c.want)
		}
	}
}

// Lines kept stay as they are where lines that come overlap them
func TestLinesKeptStayAsTheyAre(t *testing.T) {
	lines := func(rs string) (all []Line) {
		for _, r := range rs {
			all = append(all, Line{Cells: []core.Cell{{Rune: r}}})
		}
		return all
	}
	for _, c := range []struct {
		first int64
		come  string
		at    int64
		want  string
	}{{8, "xyzw", 8, "xyabc"}, {10, "xyzw", 10, "abcw"}, {13, "x", 10, "abcx"}, {7, "xyz", 7, "xyzabc"}, {14, "x", 14, "x"}, {5, "xy", 5, "xy"}} {
		h := History{First: 10, Lines: lines("abc")}
		h.Keep(c.first, lines(c.come))
		got := ""
		for _, l := range h.Lines {
			got += string(l.Cells[0].Rune)
		}
		if got != c.want || h.First != c.at {
			t.Errorf("%q from line %d on over abc from 10 on is %q from %d on, want %q from %d on", c.come, c.first, got, h.First, c.want, c.at)
		}
	}
}

// carved is a place cut into panes and the borders between them, as a tab's splits do
func carved(rng *rand.Rand, r Rect, depth int) (places []Rect, borders []Border) {
	upright := rng.IntN(2) == 0
	room := r.H
	if upright {
		room = r.W
	}
	if depth == 0 || room < 3 || rng.IntN(4) == 0 {
		return []Rect{r}, nil
	}
	n := 1 + rng.IntN(room-2)
	a, b, line := r, r, Border{r, upright}
	if upright {
		a.W, b.X, b.W, line.X, line.W = n, r.X+n+1, r.W-n-1, r.X+n, 1
	} else {
		a.H, b.Y, b.H, line.Y, line.H = n, r.Y+n+1, r.H-n-1, r.Y+n, 1
	}
	for _, part := range []Rect{a, b} {
		p, l := carved(rng, part, depth-1)
		places, borders = append(places, p...), append(borders, l...)
	}
	return places, append(borders, line)
}

// Each pane of a frame is what a frame of its place's size and of it alone is, drawn whole and from what changed
// since: its cells, its extras, its links by the numbers they have here, and of the one with the focus the cursor,
// but for a row that the strip is over. Between them are the borders, joined where they meet, those at the pane
// with the focus in their own style, or synced all of them, with its label on the one above it, or else below; that
// pane has a ground of its own, and the others are dimmed, where a view has it so.
func TestAFrameOfPanesIsEachOnesOwnInItsPlace(t *testing.T) {
	rng := rand.New(rand.NewPCG(31, 32))
	line, focused := terminal.Cell{Fg: color.RGB{R: 1}}, terminal.Cell{Fg: color.RGB{R: 2}, Attrs: terminal.AttrBold}
	pick := func(some ...string) string { return some[rng.IntN(len(some))] }
	var most, covered, cut, labeled int
	for range 400 {
		v := &View{Line: &line, Focused: &focused, Top: rng.IntN(2) == 0}
		v.Resize(1+rng.IntN(40), 2+rng.IntN(14))
		if rng.IntN(3) == 0 {
			v.Own = Own(color.RGB{R: 200}, color.RGB{B: 60}, nil)
		}
		v.Dim = rng.IntN(2) == 0
		grounds := []*Palette{nil, nil, v.Own.On(color.RGB{G: 77}), v.Own.On(color.RGB{R: 77})}
		if rng.IntN(3) == 0 {
			v.Lines = Lines{Kind: Kind(rng.IntN(int(Half))), Focused: Kind(rng.IntN(int(Kinds))), Mark: Mark(rng.IntN(int(Marks)))}
		}
		f := &Frame{Bare: rng.IntN(2) == 0, Tabs: []Tab{tab(1, "", "", true)}}
		area := Rect{W: v.W, H: v.H}
		if !f.Bare {
			if area.H--; v.Top {
				area.Y = 1
			}
		}
		places, borders := carved(rng, area, 3)
		f.Borders = borders
		alone := make([]*single, len(places))
		for i, place := range places {
			s := screen(1+rng.IntN(2*place.W), make([]string, 1+rng.IntN(2*place.H))...)
			f.Panes = append(f.Panes, &Pane{Screen: s, Place: place, Planes: []uint64{^uint64(0)}, Ground: grounds[rng.IntN(len(grounds))]})
			alone[i] = &single{View: View{Own: v.Own}}
			alone[i].Resize(place.W, place.H)
		}
		most = max(most, len(places))
		grounded := func(i int) *Palette {
			return cmp.Or(f.Panes[i].Ground, v.Own)
		}
		for step := range 12 {
			n := rng.IntN(len(places))
			p := f.Panes[n]
			s := p.Screen
			cols, rows := int(s.State.Cols), int(s.State.Rows)
			damage := func(rows []uint64) {
				p.Damage(rows, 0)
				alone[n].Damage(rows, 0)
			}
			switch y := rng.IntN(rows); rng.IntN(11) {
			case 0, 1, 2: // a row is written, at times with a wide rune, a cluster or a link
				for x := range cols {
					s.Cells[y*cols+x] = core.Cell{Rune: rune('a' + rng.IntN(26)), Bg: color.RGB{B: uint8(rng.IntN(256))}}
				}
				if x := rng.IntN(cols); x+1 < cols && rng.IntN(2) == 0 {
					s.Cells[y*cols+x] = core.Cell{Rune: '中', Attrs: terminal.AttrWide}
					s.Cells[y*cols+x+1] = core.Cell{Attrs: terminal.AttrSpacer}
				} else if rng.IntN(2) == 0 {
					s.Cells[y*cols+x].Rune = core.ClusterFirst + rune(rng.IntN(3))
				}
				if s.Numbers == nil && rng.IntN(2) == 0 {
					s.Numbers, s.Links = []rune{core.ClusterFirst + 40, core.ClusterFirst + 41}, map[uint32]uint32{1: 71}
				}
				if len(s.Extras) == 0 && rng.IntN(2) == 0 {
					s.Extras = make([]core.Extra, len(s.Cells))
				}
				if len(s.Extras) > 0 {
					s.Extras[y*cols+rng.IntN(cols)].Link = uint32(rng.IntN(2))
				}
				damage([]uint64{1 << y})
			case 3:
				if p.Selected = nil; rng.IntN(2) == 0 {
					p.Selected = &Selection{Spot{int64(y), rng.IntN(cols)}, Spot{int64(rows), 0}}
				}
			case 4:
				s.State.Modes ^= core.ModeReverseScreen
			case 5:
				s.History, s.State.Lines, s.State.History = History{Lines: []Line{{Cells: slices.Repeat([]core.Cell{{Rune: 'h'}}, cols)}}}, 1, 1
				s.Back = rng.IntN(2)
				damage([]uint64{^uint64(0)})
			case 6:
				f.Focus = n
			case 7:
				f.Message = pick("", "no")
			case 8:
				f.Label = pick("", " sh ", " vim ~/中 ")
			case 9:
				f.Synced = !f.Synced
			case 10:
				p.Ground = grounds[rng.IntN(len(grounds))]
			}
			of := f.Panes[f.Focus]
			of.Screen.State.Modes |= core.ModeCursorVisible
			of.Screen.State.CursorX, of.Screen.State.CursorY = int32(rng.IntN(cols)), int32(rng.IntN(rows))
			cursor := v.Draw(f)
			plane := v.Extras(nil)
			whole := &View{Line: v.Line, Focused: v.Focused, Top: v.Top, Own: v.Own, Dim: v.Dim, Lines: v.Lines}
			whole.Resize(v.W, v.H)
			g := *f
			g.Panes = nil
			for _, p := range f.Panes {
				g.Panes = append(g.Panes, &Pane{Screen: p.Screen, Selected: p.Selected, Place: p.Place, Planes: p.Planes, Ground: p.Ground})
			}
			if at := whole.Draw(&g); at != cursor || !slices.Equal(whole.Cells, v.Cells) || !slices.EqualFunc(plane, whole.Extras(nil), slices.Equal) {
				t.Fatalf("step %d: a frame of %d panes drawn from what changed is not the one drawn whole", step, len(places))
			}
			strip := -1
			if v.room < v.H {
				strip = v.barred()
			}
			seen := make([]bool, len(v.Cells))
			for i, place := range places {
				p := f.Panes[i]
				if own := grounded(i); own != alone[i].Own {
					alone[i].Own = own
					alone[i].Resize(place.W, place.H)
				}
				is := alone[i].Draw(&shot{Screen: p.Screen, Selected: p.Selected, Bare: true, Asks: ""})
				from := 0
				if over := strip >= place.Y && strip < place.Y+place.H; over && i == f.Focus && p.Screen.Back > 0 && v.Top {
					from = 1 // its view scrolled back begins under the strip
					covered++
				}
				if p.Screen.State.Cols > int32(place.W) {
					cut++
				}
				rows := slices.Collect(slices.Chunk(alone[i].Cells, place.W))
				if p.Screen.Back > 0 { // where alone the strip is over a row, which is none of the pane's here
					bare := &single{View: View{Own: grounded(i)}}
					bare.Resize(place.W, place.H+1)
					bare.Draw(&shot{Screen: p.Screen, Selected: p.Selected})
					rows = slices.Collect(slices.Chunk(bare.Cells, place.W))[:place.H]
				}
				extras := make([][]core.Extra, place.H)
				for y := range extras {
					if extras[y] = make([]core.Extra, place.W); y < int(p.Screen.State.Rows) {
						copy(extras[y], p.Screen.extras(p.Screen.first()+int64(y)))
					}
				}
				for y := range place.H {
					for x := range place.W {
						at := (place.Y+y)*v.W + place.X + x
						if seen[at] = true; place.Y+y == strip || from > y {
							continue
						}
						cell, alone := v.Cells[at], rows[y-from][x]
						if v.Dim && i != f.Focus && y < int(p.Screen.State.Rows) && x < int(p.Screen.State.Cols) {
							alone.Attrs |= terminal.AttrDim
						}
						if cell != alone {
							t.Fatalf("step %d: pane %d of %v, on %dx%d, strip on %d: cell %d,%d is %+v, alone %+v", step, i, places, v.W, v.H, strip, x, y, cell, alone)
						}
						got, want := core.Extra{}, extras[y-from][x]
						if row := plane[place.Y+y]; place.X+x < len(row) {
							got = row[place.X+x]
						}
						if want.Link = p.Screen.Links[want.Link] + map[bool]uint32{true: want.Link}[p.Screen.Links == nil]; got != want {
							t.Fatalf("step %d: pane %d of %v: the extra of cell %d,%d is %+v, want %+v", step, i, places, x, y, got, want)
						}
					}
				}
				if i == f.Focus && from == 0 {
					if is.X, is.Y = is.X+place.X, is.Y+place.Y; is.Visible && is.Y != strip && is != cursor {
						t.Fatalf("step %d: the cursor of pane %d of %v is %+v, want %+v", step, i, places, cursor, is)
					}
				}
			}
			label := make([]terminal.Cell, max(places[f.Focus].W-2, 0)) // as it is written in as much room
			(&View{}).put(label, 0, f.Label, terminal.Cell{Fg: focused.Fg, Attrs: terminal.AttrBold | terminal.AttrReverse})
			on := -1
			if q := places[f.Focus]; f.Label != "" && len(label) > 0 {
				for _, y := range []int{q.Y + q.H, q.Y - 1} {
					if y >= area.Y && y < area.Y+area.H && y != strip && !seen[y*v.W+q.X] {
						on = y*v.W + q.X + 1
					}
				}
			}
			for i, c := range v.Cells {
				x, y := i%v.W, i/v.W
				if y == strip {
					continue
				}
				isLine := !seen[i]
				if at := i - on; on >= 0 && at >= 0 && at < len(label) && label[at] != (terminal.Cell{}) {
					if labeled++; c != label[at] {
						t.Fatalf("step %d: cell %d,%d of %v, the focus on %d, has %+v of the label %q, want %+v", step, x, y, places, f.Focus, c, f.Label, label[at])
					}
					continue
				}
				if isLine != (c.Fg == line.Fg || c.Fg == focused.Fg) || !isLine {
					if isLine != (c.Fg == line.Fg || c.Fg == focused.Fg) {
						t.Fatalf("step %d: cell %d,%d of %v is %+v", step, x, y, places, c)
					}
					continue
				}
				goes := func(dx, dy int) bool {
					x, y := x+dx, y+dy
					return x >= 0 && x < v.W && y >= area.Y && y < area.Y+area.H && !seen[y*v.W+x]
				}
				joins, near := 0, false
				for j, d := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
					if goes(d[0], d[1]) {
						joins |= 1 << j
					}
				}
				if v.Lines != (Lines{}) {
					continue
				}
				q := places[f.Focus]
				near = f.Synced || x >= q.X-1 && x <= q.X+q.W && y >= q.Y-1 && y <= q.Y+q.H
				runes := map[int]string{0: "│─", 1: "│", 2: "│", 3: "│", 4: "─", 8: "─", 12: "─", 7: "┤", 11: "├", 13: "┴", 14: "┬", 15: "┼"}
				if !strings.ContainsRune(runes[joins], c.Rune) || (len(places) > 2 || f.Synced) && near != (c.Fg == focused.Fg) || !near && c.Fg == focused.Fg {
					t.Fatalf("step %d: the border's cell %d,%d of %v, the focus on %d, is %q in %+v, joined %#x", step, x, y, places, f.Focus, c.Rune, c, joins)
				}
			}
		}
	}
	if most < 6 || covered < 20 || cut < 1000 || labeled < 1000 {
		t.Errorf("frames of %d panes at most, %d with one scrolled back beneath the strip, %d whose screen is wider, %d cells of a label: too few to tell", most, covered, cut, labeled)
	}
}

// The ground of the pane with the focus, alone in its tab or not, is that of each of its cells whose background
// is the terminal's own, whatever its program wrote, scrolled, erased, turned or was resized to, on the screen, in the
// lines above it and past it, and a background that its program gave stands; nothing else of a frame differs
// from one with none
func TestTheGroundIsUnderEveryCellWithNoBackgroundOfItsOwn(t *testing.T) {
	programs := strings.Split("a|word word |\r\n|\r\n|\t|中|e\u0301|\x1b[K|\x1b[1K|\x1b[J|\x1b[2J|\x1b[3J|\x1b[H|\x1b[5;5H|\x1bM|\x1b[m|\x1b[m|\x1b[7m|\x1b[27m|\x1b[41m|\x1b[48;2;1;2;3m|\x1b[49m|\x1b[31m|"+
		"\x1b[L|\x1b[M|\x1b[P|\x1b[@|\x1b[X|\x1b[S|\x1b[T|\x1b[2;4r|\x1b[r|\x1b7|\x1b8|\x1bc|\x1b#8|\x1b[!p|\x1b[?5h|\x1b[?5l|\x1b[?1049h|\x1b[?1049l|\x1b[42;1;1;3;3$x|"+
		"\x1b]4;1;#040506\a|\x1b]104\a|\x1b]10;#010203\a|\x1b]110\a|\x1b]11;#0a0b0c\a|\x1b]111\a", "|")
	ground := color.RGB{R: 0x24, G: 0x26, B: 0x3a}
	grounded, stood, above := 0, 0, 0
	for seed := range uint64(2000) {
		rng := rand.New(rand.NewPCG(seed, 3))
		most := 1 + rng.IntN(20)
		if seed%50 == 0 { // of more rows than a word has bits
			most = 150
		}
		k, s := vt.New(1+rng.IntN(20), most, 30), &Screen{}
		place, panes := Rect{W: 1 + rng.IntN(24), H: 1 + rng.IntN(most+3)}, []*Pane(nil)
		var borders []Border
		if rng.IntN(2) == 0 {
			panes, borders = []*Pane{{Screen: screen(2, "no"), Place: Rect{W: 2, H: place.H}}}, []Border{{Rect{X: 2, W: 1, H: place.H}, true}}
			place.X = 3
		}
		views, frames, grounds := [2]View{}, [2]Frame{}, [2]*Palette{1: (*Palette)(nil).On(ground)}
		for i := range views {
			views[i].Resize(place.X+place.W, place.H)
			frames[i] = Frame{Bare: true, Focus: len(panes), Borders: borders, Panes: append(slices.Clone(panes), &Pane{Screen: s, Place: place, Ground: grounds[i]})}
		}
		for range 12 {
			for range rng.IntN(12) {
				k.Feed([]byte(programs[rng.IntN(len(programs))]))
			}
			if k.Feed([]byte{byte(rng.IntN(256))}); rng.IntN(10) == 0 {
				k.Resize(1+rng.IntN(20), 1+rng.IntN(most))
			}
			dirty, scrolled := k.Damage(nil)
			st, set := k.State(), Palette{}
			cols, rows, held := int(st.Cols), int(st.Rows), int(st.History)
			all := make([]core.Cell, cols*(held+rows))
			k.Rows(all, -held, held+rows)
			*s = Screen{State: st, Cells: all[cols*held:], History: History{First: int64(st.Lines) - int64(held)}, Palette: s.Palette}
			for y := range held {
				s.History.Lines = append(s.History.Lines, Line{Cells: all[y*cols:][:cols]})
			}
			if copy(set[:], k.Palette(nil)); set == (Palette{}) {
				s.Palette = nil
			} else if s.Palette == nil || *s.Palette != set {
				s.Palette = &set
			}
			if rng.IntN(3) == 0 {
				s.Back = rng.IntN(held + 1)
			}
			for i := range views {
				frames[i].Panes[len(panes)].Damage(dirty, scrolled)
				views[i].Draw(&frames[i])
			}
			for i, want := range views[0].Cells {
				x, y := i%views[0].W, i/views[0].W
				if x >= place.X && (views[0].room == views[0].H || y != views[0].barred()) {
					if stood++; want.Attrs&terminal.AttrBgDefault != 0 {
						want.Bg, want.Attrs = ground, want.Attrs&^terminal.AttrBgColor
						stood, grounded = stood-1, grounded+1
					}
				}
				if got := views[1].Cells[i]; got != want {
					t.Fatalf("seed %d: a pane at %+v over %d others, its screen %dx%d and scrolled back %d: cell %d,%d is %+v, want %+v", seed, place, len(panes), cols, rows, s.Back, x, y, got, want)
				}
			}
			above += s.Back
		}
	}
	if grounded < 1e6 || stood < 1e5 || above < 1000 {
		t.Errorf("%d cells had the ground, %d a background of their own, %d lines were scrolled back by: too few to tell", grounded, stood, above)
	}
}

// What is drawn over a frame, the cursors of panes without the focus and the marks of the one of that
// with it, is of that frame alone: the next is as though none was, of whatever size
func TestWhatIsDrawnOverAFrameIsOfThatAlone(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 43))
	for range 200 {
		v, bare := &View{}, &View{}
		f := &Frame{Bare: true}
		laid := func(w, h int) {
			v.Resize(w, h)
			bare.Resize(w, h)
			places, borders := carved(rng, Rect{W: w, H: h}, 3)
			f.Panes, f.Borders, f.Focus = nil, borders, rng.IntN(len(places))
			for _, place := range places {
				s := screen(place.W, make([]string, place.H)...)
				for i := range s.Cells {
					s.Cells[i] = core.Cell{Rune: rune('a' + rng.IntN(26)), Attrs: terminal.Attr(rng.IntN(1 << 10))}
				}
				f.Panes = append(f.Panes, &Pane{Screen: s, Place: place})
			}
		}
		laid(1+rng.IntN(30), 1+rng.IntN(12))
		for step := range 12 {
			for _, p := range f.Panes {
				s := &p.Screen.State
				s.Modes, s.CursorX, s.CursorY = core.ModeCursorVisible, int32(rng.IntN(int(s.Cols))), int32(rng.IntN(int(s.Rows)))
			}
			v.Idle = &Idle{Attr: terminal.AttrReverse, Ink: color.RGB{G: 1}, Colored: rng.IntN(2) == 0}
			f.Finds = len(f.Panes) == 1 || rng.IntN(2) == 0
			v.Found = [2]color.RGB{{B: 1}, {R: 1}}
			v.Draw(f)
			over := slices.Clone(v.Cells)
			if v.Idle, f.Finds = nil, false; rng.IntN(4) == 0 {
				laid(1+rng.IntN(30), 1+rng.IntN(12))
			}
			w := *f // whose panes another view draws too
			w.Panes = nil
			for _, p := range f.Panes {
				w.Panes = append(w.Panes, &Pane{Screen: p.Screen, Place: p.Place})
			}
			if again := v.Draw(f); again != bare.Draw(&w) || !slices.Equal(v.Cells, bare.Cells) || slices.Equal(over, v.Cells) {
				t.Fatalf("step %d: of %d panes on %dx%d what was drawn over the last frame is there yet, or none was", step, len(f.Panes), v.W, v.H)
			}
		}
	}
}

// What is selected is in the style that the view has for that, whatever colors its cells have and reversed or not, a wide rune
// in both its cells, and keeps how they are written but dim; and with no style its two colors are the other way about
func TestASelectionHasItsStyle(t *testing.T) {
	red, blue, pink, black := color.RGB{R: 9}, color.RGB{B: 9}, color.RGB{R: 0xf5, G: 0xc2, B: 0xe7}, color.RGB{R: 1, G: 1, B: 1}
	s := screen(4, "abcd")
	s.Cells = []core.Cell{{Rune: '\u6f22', Fg: red, Bg: blue, Attrs: terminal.AttrWide | terminal.AttrBold | terminal.AttrDim}, {Attrs: terminal.AttrSpacer},
		{Rune: 'c', Fg: red, Bg: blue, Attrs: terminal.AttrReverse}, {Rune: 'd', Attrs: plain}}
	style := terminal.Cell{Fg: black, Bg: pink}
	for _, marked := range []*terminal.Cell{nil, &style} {
		v := single{View: View{Marked: marked}}
		v.Resize(4, 2)
		v.Draw(&shot{Screen: s, Selected: &Selection{Start: Spot{0, 0}, End: Spot{0, 2}}})
		for i, got := range v.Cells[:4] {
			fg, bg := terminal.CellColors(got)
			want := s.Cells[i]
			if i < 3 && marked == nil {
				want.Attrs ^= terminal.AttrReverse
			}
			wantFg, wantBg := terminal.CellColors(want)
			if keeps := terminal.AttrWide | terminal.AttrSpacer | terminal.AttrBold; got.Rune != want.Rune || got.Attrs&keeps != want.Attrs&keeps {
				t.Errorf("cell %d, in a style %v, is %+v, of %+v", i, marked != nil, got, want)
			}
			if i < 3 && marked != nil {
				if wantFg, wantBg = black, pink; got.Attrs&terminal.AttrDim != 0 {
					t.Errorf("cell %d is dim", i)
				}
			}
			if fg != wantFg || bg != wantBg {
				t.Errorf("cell %d, in a style %v, is drawn in %v on %v, want %v on %v", i, marked != nil, fg, bg, wantFg, wantBg)
			}
		}
	}
}

// The one border between two panes is at both: its first half is lit for the first of them, and
// the rest for the other
func TestTheBorderBetweenTwoPanesTellsWhichHasTheFocus(t *testing.T) {
	line, focused := terminal.Cell{}, terminal.Cell{Attrs: terminal.AttrBold}
	for _, upright := range []bool{true, false} {
		for focus, want := range []string{"###...", "...###"} {
			v := &View{Line: &line, Focused: &focused}
			v.Resize(6, 6)
			f := &Frame{Bare: true, Focus: focus, Borders: []Border{{Rect{X: 2, W: 1, H: 6}, upright}},
				Panes: []*Pane{{Screen: screen(1, ""), Place: Rect{W: 2, H: 6}}, {Screen: screen(1, ""), Place: Rect{X: 3, W: 3, H: 6}}}}
			if !upright {
				f.Borders[0].Rect, f.Panes[0].Place, f.Panes[1].Place = Rect{Y: 2, W: 6, H: 1}, Rect{W: 6, H: 2}, Rect{Y: 3, W: 6, H: 3}
			}
			v.Draw(f)
			got := ""
			for i := range 6 {
				c := v.Cells[2*6+i]
				if upright {
					c = v.Cells[i*6+2]
				}
				got += map[bool]string{true: "#", false: "."}[c.Attrs&terminal.AttrBold != 0]
			}
			if got != want {
				t.Errorf("upright %v, pane %d with the focus: the border is lit %s, want %s", upright, focus, got, want)
			}
		}
	}
}
