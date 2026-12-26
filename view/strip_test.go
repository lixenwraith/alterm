package view

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// alone is a text's cells by themselves
func alone(text string, style terminal.Cell) []terminal.Cell {
	cells := make([]terminal.Cell, 2*len(text)+1)
	return cells[:new(View).put(cells, 0, text, style)]
}

// split is cells from one up to another, a pair cut there blank in its style
func split(cells []terminal.Cell, from, to int) []terminal.Cell {
	cells = slices.Clone(cells[from:to])
	for i, c := range cells {
		if c.Attrs&terminal.AttrSpacer != 0 && i == 0 || c.Attrs&terminal.AttrWide != 0 && i == len(cells)-1 {
			cells[i].Rune, cells[i].Attrs = ' ', c.Attrs&^(terminal.AttrWide|terminal.AttrSpacer)
		}
	}
	return cells
}

// read is cells as a test tells of them: their runes, and whose each is by its color's red
func read(cells []terminal.Cell) string {
	var runes, whose strings.Builder
	for _, c := range cells {
		runes.WriteRune(max(c.Rune, '_'))
		fmt.Fprintf(&whose, " %d", c.Fg.R)
	}
	return fmt.Sprintf("%q of%s", runes.String(), whose.String())
}

// Whatever stands on the strip and however wide that is, nothing lies over anything else. What
// is at the left begins it and what is at the right ends it, where the view stands and the
// prefix's name just before, and between them are the tabs, in the strip's middle where they are
// to be and have the room, or what alterm says from the left on. As it narrows no cell is left
// free: the tabs but the one shown lose their names, then the right its first cells, then the
// tabs go but the one shown, and only then the left its last ones.
func TestWhatStandsOnTheStripHasItsPlace(t *testing.T) {
	rng := rand.New(rand.NewPCG(21, 22))
	counts := map[string]int{}
	owner := func(of uint8) terminal.Cell { return terminal.Cell{Fg: color.RGB{R: of}, Bg: color.RGB{B: 1}} }
	const lefts, rights, tabs, lits, own = 1, 2, 3, 50, 51
	text := func(most int) string {
		var b strings.Builder
		for range rng.IntN(most + 1) {
			b.WriteString([]string{"a", "b", " ", "-", "中", "é", "🚀", "e\u0301"}[rng.IntN(8)])
		}
		return b.String()
	}
	for step := range 60000 {
		f, w := &Frame{}, rng.IntN(120)
		var left, right []terminal.Cell
		side := func(of uint8, most int) (pieces []Piece, cells []terminal.Cell) {
			for range rng.IntN(4) {
				p := Piece{Text: text(most), Style: owner(of)}
				pieces, cells = append(pieces, p), append(cells, alone(p.Text, p.Style)...)
			}
			return pieces, cells
		}
		f.Left, left = side(lefts, 12)
		f.Right, right = side(rights, 20)
		n := 1 + rng.IntN(5)
		f.Current = rng.IntN(n)
		named, short, shown := 0, 0, 0 // the tabs' cells with every name, with the shown one's alone, and that one's
		for i := range n {
			tab := Tab{Piece{Text: "[" + text(14) + "]", Style: owner(uint8(tabs + i))}, "[" + text(2) + "]"}
			f.Tabs = append(f.Tabs, tab)
			if named += columns(tab.Text); i == f.Current {
				short, shown = short+columns(tab.Text), columns(tab.Text)
			} else {
				short += columns(tab.Short)
			}
		}
		if rng.IntN(4) == 0 {
			f.Prefix = "ctrl_b"
		}
		if f.Screen = screen(1, ""); rng.IntN(3) == 0 {
			f.Screen.Back, f.Screen.State.History = 12, 345
		}
		if rng.IntN(4) == 0 {
			f.Message = "x" + text(100)
		}
		if rng.IntN(6) == 0 {
			f.Mode = &Mode{Asks: "find", Text: text(60), Line: 7, Lines: 9}
		}
		v := View{Bar: new(owner(own)), Lit: new(owner(lits)), Center: rng.IntN(2) == 0}
		v.Resize(w, 1)
		cursor := v.Draw(f)

		// The row by whose each cell is, which must come in order
		row, at := v.Cells, 0
		take := func(is func(of uint8) bool) []terminal.Cell {
			from := at
			for at < len(row) && is(row[at].Fg.R) {
				at++
			}
			return row[from:at]
		}
		is := func(of uint8) func(uint8) bool { return func(o uint8) bool { return o == of } }
		gotLeft := take(is(lefts))
		middle := take(func(o uint8) bool { return o != rights && o != lefts && o != lits })
		said := take(is(lits))
		gotRight := take(is(rights))
		if at != len(row) {
			t.Fatalf("step %d, %d wide: what stands on it is not in order: %s", step, w, read(row))
		}
		l, r := len(gotLeft), len(gotRight)
		place := ""
		if f.Mode != nil {
			place = " select 7/9 1 "
		} else if f.Screen.Back > 0 {
			place = " 12/345 "
		}
		if f.Prefix != "" {
			place += " ctrl_b "
		}
		if whole := alone(place, owner(lits)); w >= len(whole) && !slices.Equal(said, whole) {
			t.Fatalf("step %d, %d wide: it says %s, want %q", step, w, read(said), place)
		}
		if !slices.Equal(gotLeft, split(left, 0, l)) || !slices.Equal(gotRight, split(right, len(right)-r, len(right))) {
			t.Fatalf("step %d, %d wide: at its left is %s of %s, at its right %s of %s", step, w, read(gotLeft), read(left), read(gotRight), read(right))
		}
		room := w - len(said)                 // for all else
		if f.Message != "" || f.Mode != nil { // which has half of it before the left gives way
			said, text := alone(f.Message, owner(own)), []terminal.Cell(nil)
			if f.Mode != nil {
				said, text = alone("find: ", owner(own)), append(alone(f.Mode.Text, owner(own)), terminal.Cell{Rune: ' ', Fg: owner(own).Fg, Bg: owner(own).Bg})
			}
			blank := terminal.Cell{Rune: ' ', Fg: owner(own).Fg, Bg: owner(own).Bg}
			said = append([]terminal.Cell{blank}, said...)
			whole, goesOn := len(said)+len(text), -1 // the cell a text typed goes on at
			if l != min(len(left), max(room-min(whole, room/2), 0)) || r != min(len(right), max(room-l-whole, 0)) {
				t.Fatalf("step %d, %d wide: %d cells of %d for what is said, beside %d of %d and %d of %d", step, w, len(middle), whole, l, len(left), r, len(right))
			}
			if whole <= len(middle) {
				counts["said with room"]++
			} else if counts["said with less"]++; f.Mode != nil && len(middle) > len(said) { // of a text typed its end is shown
				if text = text[whole-len(middle):]; text[0].Attrs&terminal.AttrSpacer != 0 { // and no half of a pair
					text, goesOn = append(slices.Clone(text[1:]), blank), -2
				}
			}
			if at := l + len(said) + len(text) + goesOn; f.Mode != nil && cursor != (terminal.Cursor{X: at, Shape: terminal.CursorBlock, Visible: true}) && at < l+len(middle) {
				t.Fatalf("step %d, %d wide: a text typed goes on at %+v, want %d", step, w, cursor, at)
			}
			want := append(said, text...)
			want = append(want, slices.Repeat([]terminal.Cell{blank}, max(len(middle)-len(want), 0))...)
			if want = split(want, 0, len(middle)); !slices.Equal(middle, want) {
				t.Fatalf("step %d, %d wide: it says %s, want %s", step, w, read(middle), read(want))
			}
			continue
		}
		// The tabs, from one on, each whole but the last, and the cells free before and after them
		at, row = 0, middle
		before := len(take(is(own)))
		first, names := -1, true
		cells := 0
		for i, tab := range f.Tabs {
			got := take(is(uint8(tabs + i)))
			if len(got) == 0 {
				continue
			}
			if first < 0 {
				first = i
			}
			long, brief := alone(tab.Text, tab.Style), alone(tab.Short, tab.Style)
			switch {
			case slices.Equal(got, long):
			case i != f.Current && slices.Equal(got, brief):
				names = false
			case at == len(middle) && (i == f.Current && slices.Equal(got, split(long, 0, len(got))) || i != f.Current && slices.Equal(got, split(brief, 0, len(got)))):
				names = false
			default:
				t.Fatalf("step %d, %d wide: tab %d is %s, want %s or %s", step, w, i, read(got), read(long), read(brief))
			}
			cells += len(got)
		}
		after := len(take(is(own)))
		if at != len(middle) {
			t.Fatalf("step %d, %d wide: the tabs are not side by side: %s", step, w, read(middle))
		}
		inView := slices.ContainsFunc(middle, func(c terminal.Cell) bool { return c.Fg.R == uint8(tabs+f.Current) })
		switch all := len(left) + len(right); {
		case all+named <= room:
			counts["every name"]++
			if !names && named != short || cells != named || l < len(left) || r < len(right) {
				t.Fatalf("step %d, %d wide: with room for all, %s", step, w, read(v.Cells))
			}
			want := 0
			if v.Center {
				want = min(max((w-named)/2-l, 0), len(middle)-named)
			}
			if before != want {
				t.Fatalf("step %d, %d wide: %d cells are free before the tabs and %d after, want %d before", step, w, before, after, want)
			}
		case all+short <= room:
			counts["the shown one's name"]++
			if cells != short || l < len(left) || r < len(right) {
				t.Fatalf("step %d, %d wide: with no room for every name, %s", step, w, read(v.Cells))
			}
		case len(left)+short <= room:
			counts["the right cut"]++
			if cells != short || l < len(left) || before+after > 0 {
				t.Fatalf("step %d, %d wide: with no room for the right, %s", step, w, read(v.Cells))
			}
		case len(left)+shown <= room:
			counts["tabs left out"]++
			if r > 0 || l < len(left) || !inView || first == 0 && after > 0 {
				t.Fatalf("step %d, %d wide: with no room for each tab, %s", step, w, read(v.Cells))
			}
		default:
			counts["the left cut"]++
			if r > 0 || l > max(room-shown, 0) || room > 0 && !inView {
				t.Fatalf("step %d, %d wide: with no room but for the tab shown, %s", step, w, read(v.Cells))
			}
		}
	}
	for _, what := range []string{"every name", "the shown one's name", "the right cut", "tabs left out", "the left cut", "said with room", "said with less"} {
		if counts[what] < 500 {
			t.Errorf("%s: %d strips, too few to tell", what, counts[what])
		}
	}
}

// The tabs stay where they are as what stands at the right changes its text and not its width,
// and in the strip's middle whatever its width, as long as they have the room there
func TestTheTabsStayAsTheRightChanges(t *testing.T) {
	rng := rand.New(rand.NewPCG(23, 24))
	for range 5000 {
		w := 60 + rng.IntN(100)
		f := &Frame{Left: []Piece{{Text: strings.Repeat("l", rng.IntN(20)), Style: Bar}},
			Tabs: []Tab{tab(1, strings.Repeat("a", rng.IntN(20)), "", true), tab(2, strings.Repeat("b", rng.IntN(20)), "", false)}}
		v := View{Center: true}
		v.Resize(w, 1)
		tabs := func(right string) (at int) {
			f.Right = []Piece{{Text: right, Style: Bar}}
			v.Draw(f)
			return slices.IndexFunc(v.Cells, func(c terminal.Cell) bool { return c.Attrs == lit })
		}
		n := rng.IntN(60)
		at := tabs(strings.Repeat("1", n))
		if again := tabs(strings.Repeat("中", n/2) + strings.Repeat("2", n%2)); again != at {
			t.Fatalf("%d wide, %d cells at the right: the tabs go from %d to %d as those change", w, n, at, again)
		}
		cells := columns(f.Tabs[0].Text) + columns(f.Tabs[1].Text)
		if middle := (w - cells) / 2; middle >= columns(f.Left[0].Text) && middle+cells+n <= w && at != middle {
			t.Fatalf("%d wide, %d cells at the right: %d cells of tabs are at %d, want %d", w, n, cells, at, middle)
		}
	}
}

// A blank piece is as many blank cells of the strip's own as its text takes, so nothing beside
// it moves as it comes and goes
func TestABlankPieceTakesTheCellsItsTextDoes(t *testing.T) {
	mark := Piece{Text: " 中é\u0301! ", Style: terminal.Cell{Fg: color.RGB{R: 1}}}
	blank := mark
	blank.Blank = true
	for _, f := range []Frame{{Left: []Piece{mark, {Text: "a", Style: Bar}}}, {Right: []Piece{mark, {Text: "a", Style: Bar}}}, {Tabs: []Tab{{Piece: mark}, tab(2, "", "", false)}}} {
		var v View
		v.Resize(20, 1)
		v.Draw(&f)
		shown := slices.Clone(v.Cells)
		for _, pieces := range []*[]Piece{&f.Left, &f.Right} {
			if len(*pieces) > 0 {
				*pieces = []Piece{blank, (*pieces)[1]}
			}
		}
		if len(f.Tabs) > 0 {
			f.Tabs = []Tab{{Piece: blank}, f.Tabs[1]}
		}
		v.Draw(&f)
		n := 0
		for i, c := range shown {
			if c.Attrs&(plain|terminal.AttrReverse) != bar { // it is the mark's
				c, n = onBar, n+1
			}
			if v.Cells[i] != c {
				t.Errorf("%+v: cell %d is %+v, want %+v", f, i, v.Cells[i], c)
			}
		}
		if n != 6 {
			t.Errorf("%+v: the mark took %d cells, want 6", f, n)
		}
	}
}

// A style over another is drawn in the colors it names and those of the other for the rest, its
// ground its own and its text's where one of the two is reversed, with the styles of both
func TestAStyleOverAnotherNamesWhatItNames(t *testing.T) {
	rng := rand.New(rand.NewPCG(25, 26))
	style := func() terminal.Cell {
		c := terminal.Cell{Fg: color.RGB{R: uint8(rng.IntN(256)), G: 1}, Bg: color.RGB{R: uint8(rng.IntN(256)), B: 1}, Attrs: terminal.Attr(rng.IntN(1<<13)) &^ (terminal.AttrFgColor | terminal.AttrBgColor | terminal.AttrDim)}
		c.Attrs |= []terminal.Attr{0, terminal.AttrFgDefault, terminal.AttrFg256}[rng.IntN(3)] | []terminal.Attr{0, terminal.AttrBgDefault, terminal.AttrBg256}[rng.IntN(3)]
		if c.Attrs&terminal.AttrUnderline == 0 {
			c.Attrs &^= terminal.AttrUnderlineShape
		}
		return c
	}
	for range 100000 {
		a, b := style(), style()
		text, ground := terminal.CellColors(b)
		alone := a
		alone.Attrs &^= terminal.AttrReverse
		fg, bg := terminal.CellColors(alone)
		if a.Attrs&terminal.AttrFgDefault == 0 {
			text = fg
		}
		if a.Attrs&terminal.AttrBgDefault == 0 {
			ground = bg
		}
		if a.Attrs&terminal.AttrReverse != 0 {
			text, ground = ground, text
		}
		got := Over(a, b)
		if t0, g0 := terminal.CellColors(got); t0 != text || g0 != ground {
			t.Fatalf("%+v over %+v is %+v, drawn %v on %v; want %v on %v", a, b, got, t0, g0, text, ground)
		}
		const styles = terminal.AttrStyle &^ (terminal.AttrReverse | terminal.AttrUnderlineShape)
		shape := a.Attrs & terminal.AttrUnderlineShape
		if a.Attrs&terminal.AttrUnderline == 0 {
			shape = b.Attrs & terminal.AttrUnderlineShape
		}
		if got.Attrs&styles != (a.Attrs|b.Attrs)&styles || got.Attrs&terminal.AttrUnderlineShape != shape {
			t.Fatalf("%+v over %+v has the styles %#x", a, b, got.Attrs)
		}
	}
	if got := Over(terminal.Cell{Attrs: plain}, Bar); got != Bar {
		t.Errorf("a style that names nothing is %+v over the strip's own", got)
	}
}

// Of a text of another's a piece holds as many cells as it is given, from its first on, and what
// is written beside them takes the cells it would alone, whatever runes stand at their ends
func TestACutTextJoinsNothingBesideIt(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 28))
	for range 100000 {
		var runes []rune
		for range rng.IntN(12) {
			runes = append(runes, joining[rng.IntN(len(joining))])
		}
		text, most := string(runes), rng.IntN(12)
		cut := Cut(text, most)
		if !strings.Contains(text, cut) || columns(cut) > most {
			t.Fatalf("%+q cut at %d cells is %+q", text, most, cut)
		}
		if first := Cut(text, 100); columns(cut) < min(most, columns(first))-1 || !strings.HasPrefix(first, cut) {
			t.Fatalf("%+q cut at %d cells is %+q, of %+q", text, most, cut, first)
		}
		for _, beside := range [][2]string{{" ", "!"}, {"é", "中"}, {"│", "│"}} {
			if n, want := columns(beside[0]+cut+beside[1]), columns(beside[0])+columns(cut)+columns(beside[1]); n != want {
				t.Fatalf("%+q cut at %d cells takes %d between %q, want %d", text, most, n, beside, want)
			}
		}
	}
}
