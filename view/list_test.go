package view

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// writtenOn are a view's as text, a blank for a cell that holds nothing
func writtenOn(v *View) (rows []string) {
	for y := range v.H {
		var b strings.Builder
		for _, c := range v.Cells[y*v.W : (y+1)*v.W] {
			b.WriteRune(max(c.Rune, ' '))
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return rows
}

func aSheet() *Sheet {
	s := &Sheet{Of: 5, Notes: []string{"a note"}, Foot: "[keys.tab] new = \"prefix c\"", Parts: []Part{
		{Name: "tab", Says: "it holds panes", Rows: []SheetRow{
			{Keys: [][2]string{{"ctrl_b ", "c"}, {"", "ctrl_shift_t"}}, Says: "open a tab", Name: "tab.new"},
			{Says: "move it", Name: "tab.move_next"},
			{Keys: [][2]string{{"ctrl_b ", "ctrl_left"}, {"ctrl_b ", "alt_left"}}, Says: "wider than the keys' columns", Name: "tab.left"},
		}},
		{Name: "pane", Says: "one session", Rows: []SheetRow{{Keys: [][2]string{{"ctrl_b ", "x"}}, Says: "end it", Name: "pane.close"}, {Keys: [][2]string{{"", "f1"}}, Says: "sync it", Name: "pane.sync"}}},
	}}
	s.Fit()
	return s
}

// sixteens is a theme of the terminal's own colors and the sixteen, with what is muted told from the text, as a client's is
var sixteens = func() Theme {
	th := Theme{Theme: tui.Theme16, Key: tui.ANSI(3, terminal.AttrBold)}
	th.Muted = tui.ANSI(8, 0)
	th.Glyphs.Pointer = th.Glyphs.Focus
	return th
}()

// A sheet stands over the panes with a border, its title and in the foot what its keys do on that. It has its parts under their headings,
// what each key does beside it, its name at the right where there is room, and under them what the one chosen says; a key
// wider than the column goes on into the next, and each word stands marked
func TestASheetIsLaidOutInColumns(t *testing.T) {
	var v single
	v.Theme = sixteens
	v.Resize(100, 22)
	l := &List{Sheet: aSheet(), Selected: 3, Title: "keys", Hint: "Enter: run, Esc: close"}
	l.Sheet.Typed, l.Sheet.Words = "End", []string{"end"}
	v.Draw(&shot{Screen: screen(100, slices.Repeat([]string{strings.Repeat("x", 100)}, 22)...), List: l})
	x, blank := func(s string) string { return "x" + s + "x" }, func(s string, n int) string { return s + strings.Repeat(" ", n-len([]rune(s))) }
	in := func(s string) string { return x("│ " + blank(s, 94) + " │") }
	named := func(s, name string) string { return in(blank(s, 93-len(name)) + name) }
	rule := func(hint string) string {
		return x("│ " + strings.Repeat("─", 91-len(hint)) + " " + hint + " ─ │")
	}
	plain := in(strings.Repeat("─", 94))
	want := []string{
		strings.Repeat("x", 100), x("┌" + strings.Repeat("─", 45) + " keys " + strings.Repeat("─", 45) + "┐"),
		in("/ End"), in("a note"), rule("5 of 5"),
		in("tab  it holds panes"),
		named("  ctrl_b c · ctrl_shift_t   open a tab", "tab.new"), named("  -                         move it", "tab.move_next"),
		named("  ctrl_b ctrl_left · ctrl_b alt_left   wider than the keys' columns", "tab.left"), in(""),
		in("pane  one session"), named("▌ ctrl_b x                  end it", "pane.close"), named("  f1                        sync it", "pane.sync"), in(""), in(""), in(""),
		plain, in("end it"), in("[keys.tab] new = \"prefix c\""),
		x("└" + strings.Repeat("─", 36) + " Enter: run, Esc: close " + strings.Repeat("─", 36) + "┘"), strings.Repeat("x", 100),
	}
	if got := writtenOn(&v.View)[:21]; !slices.Equal(got, want) {
		t.Errorf("the sheet is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for x, c := range v.Cells[11*100 : 12*100] {
		in, marked := x >= 3 && x < 97, x >= 31 && x < 34
		if (c.Attrs&terminal.AttrReverse != 0) != in || (c.Attrs&terminal.AttrUnderline != 0) != marked {
			t.Errorf("of the row chosen, column %d is %+v", x, c)
		}
	}
	v.Draw(&shot{Screen: v.pane.Screen})
	if got := writtenOn(&v.View)[:21]; !slices.Equal(got, slices.Repeat([]string{strings.Repeat("x", 100)}, 21)) {
		t.Errorf("once it is left the panes are\n%s", strings.Join(got, "\n"))
	}
}

// The frame's cursor is that of the text typed in a sheet, behind its last letter however long it is, in a cell of the field
// like any other; in the smallest it is in the frame or none, as there is with a menu over that
func TestASheetsCursorIsBehindItsText(t *testing.T) {
	r, whole, cut := rand.New(rand.NewPCG(7, 7)), 0, 0
	for range 2000 {
		var v single
		v.Theme, v.Top = sixteens, r.IntN(2) == 0
		v.Resize(1+r.IntN(130), 1+r.IntN(20))
		l := &List{Sheet: aSheet(), Title: "keys"}
		for range r.IntN(2) * r.IntN(140) {
			l.Sheet.Typed += string(rune('a' + r.IntN(26)))
		}
		s, text := &shot{Screen: screen(v.W, slices.Repeat([]string{""}, v.H)...), List: l}, l.Sheet.Typed
		at := v.Draw(s)
		if small := v.W < framedW || v.H <= framedH; small && (!at.Visible || at.X < v.W && at.Y < v.H) {
			continue
		} else if small || !at.Visible {
			t.Fatalf("%d by %d: the cursor is %+v", v.W, v.H, at)
		}
		row, n := v.Cells[at.Y*v.W:][:v.W], 0 // of its letters, from the last on
		for n < len(text) && row[at.X-1-n].Rune == rune(text[len(text)-1-n]) {
			n++
		}
		ahead, under, beside := ' ', ' ', row[at.X-1]
		if whole++; n < len(text) {
			cut, ahead = cut+1, v.Theme.Full().Glyphs.Cut
		} else if n == 0 { // what it is for stands there
			under, beside = rune(seeks[0]), row[at.X+1]
		}
		if is := row[at.X]; at != typing(at.X, at.Y, true) || row[at.X-1-n].Rune != ahead || is.Rune != under || is.Attrs != beside.Attrs || is.Bg != beside.Bg {
			t.Fatalf("%d by %d, %q typed: the cursor is %+v, %d letters ahead of it, on %+v", v.W, v.H, text, at, n, is)
		}
		if s.List = (&List{Title: "a menu", Items: []Item{{Says: "one"}}, Under: l}); v.Draw(s) != (Cursor{}) {
			t.Fatalf("%d by %d: a menu over it has a cursor", v.W, v.H)
		}
	}
	if whole < 1000 || cut < 100 {
		t.Errorf("%d were shown, %d of them cut", whole, cut)
	}
}

// A row that turns something on and off says which it is and what it turns, ahead of what that is, as wide as the keys' columns
// or not; and a menu's line that warns has the mark of that
func TestASwitchSaysWhichItIs(t *testing.T) {
	var v single
	v.Theme = sixteens
	v.Resize(60, 14)
	l := &List{Sheet: &Sheet{Parts: []Part{{Name: "features", Rows: []SheetRow{{Says: "tabs of tabs", Name: "features.groups", Switch: true, On: true}, {Says: "go on", Name: "features.sessions", Switch: true}}},
		{Name: "tab", Rows: []SheetRow{{Says: "open", Name: "tab.new", Keys: [][2]string{{"", "c"}}}}}}}, Title: "keys", Selected: 1}
	l.Sheet.Fit()
	v.Draw(&shot{Screen: screen(60, slices.Repeat([]string{""}, 14)...), List: l})
	mark := func(on bool) string {
		g := v.Theme.Full().Glyphs
		return string(map[bool]rune{true: g.On, false: g.Off}[on])
	}
	got := strings.Join(writtenOn(&v.View), "\n")
	for _, want := range []string{"  " + mark(true) + " on   groups     tabs of tabs", "\u258c " + mark(false) + " off  sessions   go on", "  c                 open"} {
		if !strings.Contains(got, want) {
			t.Errorf("no row is %q:\n%s", want, got)
		}
	}
	v.Draw(&shot{Screen: screen(60, slices.Repeat([]string{""}, 14)...), List: &List{Title: "on", Items: []Item{{Says: "mind it", Off: true, Warns: true}, {Says: "do it"}}, Selected: 1}})
	if got = strings.Join(writtenOn(&v.View), "\n"); !strings.Contains(got, "\u2502 "+string(v.Theme.Full().Glyphs.Warning)+" mind it") {
		t.Errorf("no line warns:\n%s", got)
	}
}

// At any size and with any row chosen a sheet has that row in view with its keys, marked, says by the cell which of them it
// is, and draws in the panes' rows alone, a wide rune beside it never by half; taken by its scroll bar it goes from end to end
func TestASheetKeepsTheRowChosenInView(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	dragged := 0
	for range 3000 {
		l := &List{Sheet: &Sheet{Notes: []string{"note", "more"}, Foot: "foot"}, Title: "keys", Hint: "leaves"}
		n := 0
		for p := range r.IntN(5) {
			part := Part{Name: fmt.Sprint("part", p), Says: "of rows"}
			for range 1 + r.IntN(12) {
				part.Rows = append(part.Rows, SheetRow{Keys: [][2]string{{"", fmt.Sprintf("k%d", n)}}, Says: "does", Name: fmt.Sprint("name", n)})
				n++
			}
			l.Sheet.Parts = append(l.Sheet.Parts, part)
		}
		l.Sheet.Fit()
		var v single
		v.Theme, v.Top = sixteens, r.IntN(2) == 0
		v.Theme.Shaded = r.IntN(2) == 0
		w, h := 1+r.IntN(130), 1+r.IntN(30)
		v.Resize(w, h)
		wide := screen(w+w&1, make([]string, h)...) // all of it wide runes, that begin in a column or the next by the row
		for i := range wide.Cells {
			x, y := i%int(wide.State.Cols), i/int(wide.State.Cols)
			switch at := x + y%2; {
			case at%2 == 0 && x+1 < int(wide.State.Cols):
				wide.Cells[i] = core.Cell{Rune: '\u6f22', Attrs: terminal.AttrWide}
			case at%2 == 1 && x > 0:
				wide.Cells[i].Attrs = terminal.AttrSpacer
			}
		}
		f := &shot{Screen: wide, List: l, Tabs: []Tab{{Piece: Piece{Text: "tab"}}}}
		draws := func() {
			t.Helper()
			v.Draw(f)
			for i, c := range v.Cells {
				if lead, spacer := i%w+1 < w && v.Cells[i+1].Attrs&terminal.AttrSpacer != 0, i%w > 0 && v.Cells[i-1].Attrs&terminal.AttrWide != 0; (c.Attrs&terminal.AttrWide != 0) != lead || (c.Attrs&terminal.AttrSpacer != 0) != spacer {
					t.Fatalf("%dx%d: cell %d,%d is half of a wide rune's, and its other half is not there", w, h, i%w, i/w)
				}
			}
		}
		for range 4 {
			if l.Selected = r.IntN(max(n, 1)); l.Size() != n {
				t.Fatalf("it has %d rows, not %d", l.Size(), n)
			}
			draws()
			seen, rows := 0, writtenOn(&v.View)
			for y := range h {
				i, in := l.At(l.body.X, y)
				if i < 0 {
					continue
				}
				if key := fmt.Sprintf("k%d", i); !in || w > 30 && !strings.HasPrefix(string([]rune(rows[y])[l.body.X+2:]), key) {
					t.Fatalf("%dx%d: row %d says %q, not %s", w, h, y, rows[y], key)
				}
				if i == l.Selected {
					seen++
				}
			}
			at, by := slices.Index(l.lines, l.Selected), min(2, max(l.body.H-1, 0)/2) // its heading, or what is beside it
			if first, last := max(at-by, 0), min(at+by, len(l.lines)-1); n > 0 && l.body.H > 0 && (l.from > first || l.from+l.body.H <= last) {
				t.Fatalf("%dx%d: with line %d chosen those in view are %d from %d on", w, h, at, l.body.H, l.from)
			}
			if h > 8 && w > 4 && n > 0 && seen != 1 {
				t.Fatalf("%dx%d: %d of %d is chosen, and in view %d times:\n%s", w, h, l.Selected, n, seen, strings.Join(rows, "\n"))
			}
		}
		if l.bar.H < 3 {
			continue
		}
		if !l.Grab(l.bar.X, l.bar.Y+l.bar.H/2) {
			t.Fatalf("%dx%d: the scroll bar is not taken", w, h)
		}
		for _, end := range []struct{ to, chosen int }{{h + 9, n - 1}, {-9, 0}} {
			l.Drag(end.to)
			draws()
			if !slices.Contains(l.lines[l.from:min(l.from+l.body.H, len(l.lines))], end.chosen) {
				t.Fatalf("%dx%d: dragged to row %d the lines from %d on of %d are in view", w, h, end.to, l.from, len(l.lines))
			}
		}
		if l.Drop(); l.Drag(0) {
			t.Fatal("let go it is dragged on")
		}
		dragged++
	}
	if dragged < 300 {
		t.Errorf("%d were dragged: too few to tell", dragged)
	}
}

func TestATextIsCutWhereItEnds(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "ab…"}, {"ab cd", 4, "ab…"}, {"漢字漢", 5, "漢字…"}, {"漢字漢", 4, "漢…"}, {"abc", 0, ""}, {"abc", -2, ""}, {"abc", 1, "…"}} {
		if got := new(View).cut(c.s, c.n); got != c.want {
			t.Errorf("%q in %d columns is %q, want %q", c.s, c.n, got, c.want)
		}
	}
}

// aTree is two groups with a tab and two, and the panes of those
func aTree() []Row {
	f := func(text string, as Role) Field { return Field{Text: text, As: as} }
	pane := func(id, dir, program, heard, focus string) Row {
		return Row{Depth: 2, Cells: []Field{f(id, RoleMuted), {Text: dir, Path: true}, f(program, RoleGood)}, Ends: []Field{f("", RoleWrong), f(heard, RoleAlert), f(focus, RoleMuted)}}
	}
	return []Row{{Cells: []Field{f("main", RoleAccent)}, Ends: []Field{f("2 tabs, 3 panes", RoleMuted)}},
		{Depth: 1, Cells: []Field{f("tab 1", RoleKey), f("", RoleText)}, Ends: []Field{f("shown", RoleGood)}}, pane(" 1", "~/git/of/terminal", "bash", "", "focus"), pane("12", "far:/", "ssh", "unseen", ""),
		{Depth: 1, Cells: []Field{f("tab 2", RoleKey), f("notes", RoleText)}}, pane(" 3", "~", "bash", "bell", ""),
		{Cells: []Field{f("work", RoleAccent)}, Ends: []Field{f("1 tab, 1 pane", RoleMuted)}}, {Depth: 1, Cells: []Field{f("tab 1", RoleKey)}, Ends: []Field{f("shown", RoleGood)}}, pane(" 4", "~/\u6f22/x", "nvim", "", "")}
}

// A tree has each of its columns below one another as deep as they are, what is said at the ends too, and lines that end
// with their branch; a path gives way at its beginning where the rows have no room, and its last name stands out
func TestATreesRowsHaveTheirColumns(t *testing.T) {
	for w, want := range map[int][]string{
		60: {
			"  main                              2 tabs, 3 panes",
			"  ├─ tab 1                                    shown",
			"▌ │ ├─  1  ~/git/of/terminal  bash            focus",
			"  │ └─ 12  far:/              ssh     unseen",
			"  └─ tab 2  notes",
			"    └─  3  ~                  bash    bell",
			"  work                                1 tab, 1 pane",
			"  └─ tab 1                                    shown",
			"    └─  4  ~/漢/x             nvim"},
		50: {
			"  main                         2 tabs, 3 panes",
			"  ├─ tab 1                               shown",
			"▌ │ ├─  1  …of/terminal  bash            focus",
			"  │ └─ 12  far:/         ssh     unseen",
			"  └─ tab 2  notes",
			"    └─  3  ~             bash    bell",
			"  work                           1 tab, 1 pane",
			"  └─ tab 1                               shown",
			"    └─  4  ~/漢/x        nvim"},
	} {
		var v single
		v.Theme = sixteens
		v.Resize(w, 14)
		l := &List{Title: "t", Rows: aTree(), Selected: 2}
		v.Draw(&shot{Screen: screen(w, slices.Repeat([]string{""}, 13)...), List: l})
		var got []string
		for y := range l.body.H {
			row := ""
			for _, c := range v.Cells[(l.body.Y+y)*w+l.body.X:][:l.body.W] {
				if c.Attrs&terminal.AttrSpacer == 0 {
					row += string(max(c.Rune, ' '))
				}
			}
			got = append(got, strings.TrimRight(row, " "))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%d columns wide the tree is\n%s\nwant\n%s", w, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}

// What is said at a row's end is there where all of the row has room, however little that is
func TestAShortRowSaysItsEnd(t *testing.T) {
	var v single
	v.Theme = sixteens
	v.Resize(60, 9)
	rows := []Row{{Cells: []Field{{Text: "main"}}}, {Depth: 1, Cells: []Field{{Text: "tab"}}}, {Depth: 2, Cells: []Field{{Text: "1"}, {Text: "sh"}}, Ends: []Field{{Text: "pin 1"}}}}
	v.Draw(&shot{Screen: screen(60, make([]string, 8)...), List: &List{Title: "t", Rows: rows}})
	if all := strings.Join(writtenOn(&v.View), "\n"); !strings.Contains(all, " pin 1 ") {
		t.Errorf("the list is\n%s", all)
	}
}

// At any size the row chosen is in view, and no wide rune is there by half
func TestATreeFitsAnySize(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 5))
	for range 3000 {
		rows := aTree()
		for i := range rows {
			for c := range rows[i].Cells {
				if r.IntN(4) == 0 {
					rows[i].Cells[c].Text = strings.Repeat([]string{"漢", "/a", "x", "é/"}[r.IntN(4)], r.IntN(20))
				}
			}
		}
		var v single
		v.Theme = sixteens
		w, h := 1+r.IntN(90), 1+r.IntN(20)
		v.Resize(w, h)
		l := &List{Title: "t", Hint: "h", Rows: rows, Selected: r.IntN(len(rows))}
		v.Draw(&shot{Screen: screen(w, make([]string, h)...), List: l})
		for i, c := range v.Cells {
			if lead, spacer := i%w+1 < w && v.Cells[i+1].Attrs&terminal.AttrSpacer != 0, i%w > 0 && v.Cells[i-1].Attrs&terminal.AttrWide != 0; (c.Attrs&terminal.AttrWide != 0) != lead || (c.Attrs&terminal.AttrSpacer != 0) != spacer {
				t.Fatalf("%dx%d: cell %d,%d is half of a wide rune's", w, h, i%w, i/w)
			}
		}
		if h > 2 && (l.Selected < l.from || l.Selected >= l.from+l.body.H) {
			t.Fatalf("%dx%d: row %d is not among the %d from %d on", w, h, l.Selected, l.body.H, l.from)
		}
	}
}
