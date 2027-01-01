package view

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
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

// Whatever stands on the strip, at any width, nothing lies over anything else: the left, the tabs,
// in the middle where they are to be and have the room, or what alterm says, behind the one shown where that is
// synced, where the view stands and the prefix's name, and the right. As it narrows the tabs but the one shown lose their names,
// then the right its first cells, then the tabs go but the one shown, and then the left its last.
func TestWhatStandsOnTheStripHasItsPlace(t *testing.T) {
	t.Parallel()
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
		f, w := &shot{}, rng.IntN(120)
		var left, right []terminal.Cell
		side := func(of uint8, most int) (pieces []Piece, cells []terminal.Cell) {
			for range rng.IntN(4) {
				p := Piece{Text: text(most), Style: owner(of), Under: core.Extra{Under: color.RGB{R: of}, Kind: core.UnderRGB}}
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
			f.Mode, f.Asks, f.Text = &Mode{Line: 7, Lines: 9}, "find", text(60)
		}
		f.Synced = rng.IntN(3) == 0
		v := single{View: View{Bar: new(owner(own)), Lit: new(owner(lits)), Center: rng.IntN(2) == 0}}
		v.Resize(w, 1)
		cursor := v.Draw(f)

		unders := v.Extras(nil, nil)[0]
		for x, c := range v.Cells {
			e, want := core.Extra{}, core.Extra{}
			if unders != nil {
				e = unders[x]
			}
			if of := c.Fg.R; of == lefts || of == rights {
				want = core.Extra{Under: color.RGB{R: of}, Kind: core.UnderRGB}
			}
			if e != want {
				t.Fatalf("step %d, %d wide: the underline of cell %d is %+v, want %+v", step, w, x, e, want)
			}
		}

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
			if place = " select 7/9 "; w >= 3*len(" select: line 7 of 9, column 1 ") {
				place = " select: line 7 of 9, column 1 "
			}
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
				said, text = alone("find: ", owner(own)), append(alone(f.Text, owner(own)), terminal.Cell{Rune: ' ', Fg: owner(own).Fg, Bg: owner(own).Bg})
			} else {
				said = append(said, terminal.Cell{Rune: ' ', Fg: owner(own).Fg, Bg: owner(own).Bg}) // which parts it from what is at the right
			}
			blank := terminal.Cell{Rune: ' ', Fg: owner(own).Fg, Bg: owner(own).Bg}
			said = append([]terminal.Cell{blank}, said...)
			if tab := f.Tabs[f.Current]; f.Synced {
				said = append(alone(tab.Short, tab.Style), said...)
				counts["said behind a synced tab"]++
			}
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
			if at := l + len(said) + len(text) + goesOn; f.Mode != nil && cursor != (Cursor{X: at, Shape: terminal.CursorBlock, Visible: true}) && at < l+len(middle) {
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
	for _, what := range []string{"every name", "the shown one's name", "the right cut", "tabs left out", "the left cut", "said with room", "said with less", "said behind a synced tab"} {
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
		f := &shot{Left: []Piece{{Text: strings.Repeat("l", rng.IntN(20)), Style: Bar}},
			Tabs: []Tab{tab(1, strings.Repeat("a", rng.IntN(20)), "", true), tab(2, strings.Repeat("b", rng.IntN(20)), "", false)}}
		v := single{View: View{Center: true}}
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
	mark := Piece{Text: " 中é\u0301! ", Style: terminal.Cell{Fg: color.RGB{R: 1}}, Under: core.Extra{Under: color.RGB{R: 1}, Kind: core.UnderIndex}}
	blank := mark
	blank.Blank = true
	for _, f := range []shot{{Left: []Piece{mark, {Text: "a", Style: Bar}}}, {Right: []Piece{mark, {Text: "a", Style: Bar}}}, {Tabs: []Tab{{Piece: mark}, tab(2, "", "", false)}}} {
		v := single{View: View{Own: &Palette{1: 1<<24 | 0x020000}}}
		v.Resize(20, 1)
		v.Draw(&f)
		shown := slices.Clone(v.Cells)
		if extras := v.Extras(nil, nil)[0]; len(f.Tabs) == 0 && !slices.Contains(extras, core.Extra{Under: color.RGB{R: 2}, Kind: core.UnderRGB}) {
			t.Errorf("%+v: no underline is in the window's own color, of %+v", f, extras)
		}
		for _, pieces := range []*[]Piece{&f.Left, &f.Right} {
			if len(*pieces) > 0 {
				*pieces = []Piece{blank, (*pieces)[1]}
			}
		}
		if len(f.Tabs) > 0 {
			f.Tabs = []Tab{{Piece: blank}, f.Tabs[1]}
		}
		if v.Draw(&f); v.Inked() {
			t.Errorf("%+v: a blank piece has an underline's color", f)
		}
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

// drawn is a cell as a frame shows it: its runes, "" for a spacer, the cell with no rune, and its
// underline's color
type drawn struct {
	runes string
	cell  terminal.Cell
	under core.Extra
}

// shown is the strip of a frame w wide with pieces at its left, and beside them a mark at each end
func shown(t testing.TB, w int, pieces []Piece) []drawn {
	names := map[rune]string{}
	v := single{View: View{Name: func(n rune, runes string) { names[n] = runes }}}
	v.Resize(w, 2)
	mark := Piece{Text: "|", Style: Lit}
	v.Draw(&shot{Left: slices.Concat([]Piece{mark}, pieces, []Piece{mark}), Screen: screen(1, "")})
	extras := v.Extras(nil, nil)
	if extras[0] != nil || extras[1] != nil != v.Inked() {
		t.Fatalf("the strip's underlines lie on the rows %v", extras)
	}
	var row []drawn
	for x, c := range v.Cells[w:] {
		d := drawn{runes: string(c.Rune), cell: c}
		if c.Rune >= core.ClusterFirst {
			d.runes = names[c.Rune]
		}
		if d.cell.Rune = 0; c.Attrs&terminal.AttrSpacer != 0 {
			d.runes = ""
		}
		if extras[1] != nil {
			d.under = extras[1][x]
		}
		row = append(row, d)
	}
	return row
}

// A line a program printed is shown as a terminal shows it: its colors and its styles, those it
// resets the strip's own again, what it erases, moves over and draws on, and no more of the line
// than there is text. What else it asks of a terminal is nothing here.
func TestALineIsReadAsATerminalReadsIt(t *testing.T) {
	under := terminal.Cell{Fg: color.RGB{R: 1}, Bg: color.RGB{R: 2}}
	fg := func(i uint8) terminal.Cell {
		return terminal.Cell{Fg: color.RGB{R: i}, Bg: under.Bg, Attrs: terminal.AttrFg256}
	}
	block := terminal.Cell{Fg: color.RGB{R: 252}, Bg: color.RGB{R: 238}, Attrs: terminal.AttrFg256 | terminal.AttrBg256}
	bold := block
	bold.Attrs |= terminal.AttrBold
	turned, lined := Over(terminal.Cell{Attrs: plain | terminal.AttrReverse}, under), Over(terminal.Cell{Attrs: plain | terminal.AttrUnderline}, under)
	for line, want := range map[string][]Piece{
		"":               nil,
		"\x1b[31m\x1b[m": nil,
		"plain  ":        {{Text: "plain  ", Style: under}},
		"\x1b[38;5;252;48;5;238m RAM 41% \x1b[0m \x1b[1;38;5;252;48;5;238m CPU 99% \x1b[0m ": {{Text: " RAM 41% ", Style: block}, {Text: " ", Style: under}, {Text: " CPU 99% ", Style: bold}, {Text: " ", Style: under}},
		"\x1b[31ma\x1b[39mb\x1b[7mc":               {{Text: "a", Style: fg(1)}, {Text: "b", Style: under}, {Text: "c", Style: turned}},
		"\x1b[38;2;9;8;7;4:3;58;5;3mu":             {{Text: "u", Style: terminal.Cell{Fg: color.RGB{R: 9, G: 8, B: 7}, Bg: under.Bg, Attrs: terminal.AttrUnderlineCurly}, Under: core.Extra{Under: color.RGB{R: 3}, Kind: core.UnderIndex}}},
		"\x1b[4;58;5;3ma\x1b[58;5;4mb":             {{Text: "a", Style: lined, Under: core.Extra{Under: color.RGB{R: 3}, Kind: core.UnderIndex}}, {Text: "b", Style: lined, Under: core.Extra{Under: color.RGB{R: 4}, Kind: core.UnderIndex}}},
		"10%\r99":                                  {{Text: "99%", Style: under}},
		"a\tb":                                     {{Text: "a       b", Style: under}},
		"ab\x1b[5Gc\x1b[K":                         {{Text: "ab  c", Style: under}},
		"one\x1b[44m\x1b[K":                        {{Text: "one", Style: under}},
		"中e\u0301👩\u200d🚀":                         {{Text: "中e\u0301👩\u200d🚀", Style: under}},
		"🚀\r\x1b[3G🚀\r👩\u200d":                     {{Text: "👩\u200d", Style: under}, {Text: "🚀", Style: under}},
		"\x1b(0qx\x1b(B":                           {{Text: "─│", Style: under}},
		"\x1b]8;;http://a\x1b\\link\x1b]8;;\x1b\\": {{Text: "link", Style: under}},
		"\x1b]4;1;#010203\a\x1b]0;title\a\a\x1b]52;c;aGk=\a\x1b[?1049h\x1b[?5h\x1b[2;2r\x1b[31mz": {{Text: "z", Style: fg(1)}},
		"e\u0082\u0301": {{Text: "e\u0301", Style: under}},
		"\xff\xc3":      {{Text: "\ufffd", Style: under}},
	} {
		if got := Read([]byte(line), under); !slices.Equal(got, want) {
			t.Errorf("%q is read as %+v, want %+v", line, got, want)
		}
	}
	if row := shown(t, 1100, Read([]byte(strings.Repeat("a", 5000)+"b"), under)); row[1].runes != "a" || row[lineCells].runes != "b" || row[lineCells+1].runes != "|" {
		t.Errorf("a line longer than any strip goes on to %+v", row[lineCells-1:lineCells+3])
	}
}

// Whatever bytes a program prints, its line's cells are those a core lays them in, in the colors
// and styles they have there over the strip's own, and nothing of them is outside those
func FuzzAnyBytesLieInTheirCells(f *testing.F) {
	for _, line := range []string{"plain", "\x1b[38;5;252;48;5;238m RAM 41% \x1b[0m ", "\x1b[1;4:3;58;2;1;2;3mu\x1b[m中\x1b[2Dé\u0301\t|", "\x1bc\x1b[3;4H\x1b[2J\x1b[?1049h\x1b(0qqq\x0e",
		"👩\u200d🚀🏽\ufe0f\x1b[1G👩\x1b[3G🏽", "\x1b[7m\x1b[K\x1b[5b\x1b[2@\x1b[P\x1b[1\"q", "a\x1b[;Hb\x1bM\x1bD\x85", "\x1b[8;4mno\x1b[28m, \x1b[8m中é\x1b[m", "\x1b[?7hx\x1b[2000bend", "\x1b]8;;x\a\x1bP$qm\x1b\\\xf0\x9f", "e\u0082\u0301"} {
		f.Add([]byte(line), uint8(60))
	}
	f.Fuzz(func(t *testing.T, line []byte, wide uint8) {
		under := terminal.Cell{Fg: color.RGB{R: 1, G: 1}, Bg: color.RGB{R: 2, G: 2}}
		k, cells, extras := vt.New(lineCells, 1, 0), make([]core.Cell, lineCells), make([]core.Extra, lineCells)
		k.Feed(append([]byte("\x1b[?7l"), line...))
		k.Rows(cells, 0, 1)
		k.Extras(extras, 0, 1)
		row := shown(t, 2+int(wide), Read(line, under))
		if row[0].runes != "|" || row[0].cell != Lit {
			t.Fatalf("%q reaches the cell before its own: %+v", line, row[0])
		}
		for x, d := range row[1:] {
			if ended := !slices.ContainsFunc(cells[x:], func(c core.Cell) bool { return c.Rune != 0 || c.Attrs&terminal.AttrSpacer != 0 }); ended {
				if x+1 < len(row) && (d.runes != "|" || d.cell != Lit || slices.ContainsFunc(row[x+2:], func(d drawn) bool { return d != drawn{runes: " ", cell: Bar} })) {
					t.Fatalf("%q reaches past its cells: %+v", line, row[x+1:])
				}
				break
			}
			at := x
			if cells[x].Attrs&terminal.AttrSpacer != 0 && extras[max(x-1, 0)].Kind&core.Concealed != 0 { // of a pair that is two blanks
				at--
			}
			c := cells[at]
			if extras[at].Kind&core.Concealed != 0 {
				conceal(&c)
			}
			want := drawn{runes: string(max(c.Rune, ' ')), under: core.Extra{Under: extras[at].Under, Kind: extras[at].Kind &^ core.Concealed}}
			if c.Rune >= core.ClusterFirst {
				want.runes = strings.Map(func(r rune) rune {
					if unicode.IsControl(r) {
						return -1
					}
					return r
				}, string(k.Cluster(nil, c.Rune)))
			}
			c.Rune = 0
			if want.cell = Over(c, under); c.Attrs&terminal.AttrSpacer != 0 {
				want.runes, want.cell.Attrs = "", want.cell.Attrs|terminal.AttrSpacer
			}
			want.cell.Attrs |= c.Attrs & terminal.AttrWide
			if x+2 == len(row) && c.Attrs&terminal.AttrWide != 0 { // half a pair at the strip's end
				want.runes, want.cell.Attrs = " ", want.cell.Attrs&^terminal.AttrWide
			}
			if d != want {
				t.Fatalf("%q: cell %d is %+v, want %+v", line, x, d, want)
			}
		}
	})
}

// Tab is the tab that stands at each cell of the strip, whatever has no room there, and none where alterm
// says something in their place
func TestATabIsWhereTheStripHasIt(t *testing.T) {
	found := 0
	for seed := range uint64(2000) {
		rng := rand.New(rand.NewPCG(seed, 81))
		f, runes := &Frame{Panes: []*Pane{{Screen: &Screen{}}}, Prefix: strings.Repeat("p", rng.IntN(3))}, map[rune]int{}
		for i := range 1 + rng.IntN(6) { // each of a rune of its own
			r := rune('A' + i)
			runes[r] = i
			f.Tabs = append(f.Tabs, Tab{Piece: Piece{Text: strings.Repeat(string(r), 1+rng.IntN(8))}, Short: string(r)})
		}
		f.Current = rng.IntN(len(f.Tabs))
		for _, side := range []*[]Piece{&f.Left, &f.Right} {
			if rng.IntN(2) == 0 {
				*side = []Piece{{Text: strings.Repeat("-", 1+rng.IntN(9))}}
			}
		}
		v := &View{Center: rng.IntN(2) == 0, Top: rng.IntN(2) == 0}
		v.Resize(1+rng.IntN(50), 3)
		v.Draw(f)
		if rng.IntN(8) == 0 {
			f.Message = "MMMM"
		} else if rng.IntN(8) == 0 {
			f.Asks, f.Text, f.Fits = "a", "b", "c"
		}
		v.Draw(f)
		row := v.Cells[2*v.W:]
		if v.Top {
			row = v.Cells[:v.W]
		}
		for x := -1; x <= v.W; x++ {
			want := -1
			if x >= 0 && x < v.W && f.Message == "" && f.Asks == "" {
				if i, is := runes[row[x].Rune]; is {
					want, found = i, found+1
				}
			}
			if got := v.Tab(x); got != want {
				t.Fatalf("seed %d: at cell %d of %q stands tab %d, want %d", seed, x, read(row), got, want)
			}
		}
	}
	if found < 10000 {
		t.Errorf("%d cells were a tab's: too few to tell", found)
	}
}
