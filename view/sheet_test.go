package view

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/terminal"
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
	s := &Sheet{Name: "KEYS", Hint: "enter runs it", Of: 5, Notes: "a note", Foot: "[keys.tab] new = \"prefix c\"", Parts: []Part{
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

// A sheet has its parts under their headings, what each key does beside it, its name at the right where there is room, and
// under them what the one chosen says; a key wider than the column goes on into the next, and each word stands marked
func TestASheetIsLaidOutInColumns(t *testing.T) {
	var v single
	v.Resize(92, 17)
	l := &List{Sheet: aSheet(), Selected: 3}
	l.Sheet.Typed, l.Sheet.Words = "End", []string{"end"}
	v.Draw(&shot{Screen: screen(8, "xxxxxxxx"), List: l})
	right := func(s, name string) string { return " " + s + strings.Repeat(" ", 89-len([]rune(s))-len(name)) + name }
	want := []string{
		"  KEYS  End" + strings.Repeat(" ", 57) + "5 of 5 · enter runs it", "  a note", " " + strings.Repeat("─", 90),
		"  tab  it holds panes",
		right("   ctrl_b c · ctrl_shift_t   open a tab", "tab.new"), right("   -                         move it", "tab.move_next"),
		right("   ctrl_b ctrl_left · ctrl_b alt_left   wider than the keys' columns", "tab.left"), "",
		"  pane  one session", right("   ctrl_b x                  end it", "pane.close"), right("   f1                        sync it", "pane.sync"), "", "",
		" " + strings.Repeat("─", 90), "  end it", "  [keys.tab] new = \"prefix c\"",
	}
	if got := writtenOn(&v.View)[:16]; !slices.Equal(got, want) {
		t.Errorf("the sheet is\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for x, c := range v.Cells[9*92 : 10*92] {
		in, marked := x >= 1 && x <= 90, x >= 30 && x < 33
		if (c.Attrs&terminal.AttrReverse != 0) != in || (c.Attrs&terminal.AttrUnderline != 0) != marked {
			t.Errorf("of the row chosen, column %d is %+v", x, c)
		}
	}
}

// At any size and with any row chosen a sheet has that row in view with its keys, alone reversed, says by the row which of
// them it is, and draws in the panes' rows alone
func TestASheetKeepsTheRowChosenInView(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for range 3000 {
		l := &List{Sheet: &Sheet{Name: "KEYS", Hint: "leaves", Notes: "note", Foot: "foot"}}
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
		v.Top = r.IntN(2) == 0
		w, h := 1+r.IntN(130), 1+r.IntN(30)
		v.Resize(w, h)
		for range 4 {
			l.Selected = r.IntN(max(n, 1))
			v.Draw(&shot{Screen: screen(8, "xxxxxxxx"), List: l, Tabs: []Tab{{Piece: Piece{Text: "tab"}}}})
			if l.Size() != n {
				t.Fatalf("it has %d rows, not %d", l.Size(), n)
			}
			seen, rows := 0, writtenOn(&v.View)
			for y := range h {
				i := l.At(y)
				if i < 0 {
					continue
				}
				key := fmt.Sprintf("k%d", i)
				if x := (w-min(w-2, sheetMost))/2 + 3; w > 20 && !strings.HasPrefix(rows[y][min(x, len(rows[y])):], key) {
					t.Fatalf("%dx%d: row %d says %q, not %s", w, h, y, rows[y], key)
				}
				if i == l.Selected {
					seen++
				}
			}
			if room := h - 3; room > 0 && w > 2 && n > 0 && seen != 1 {
				t.Fatalf("%dx%d: %d of %d is chosen, and in view %d times:\n%s", w, h, l.Selected, n, seen, strings.Join(rows, "\n"))
			}
		}
	}
}

func TestATextIsCutWhereItEnds(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{{"abc", 3, "abc"}, {"abcd", 3, "ab…"}, {"ab cd", 4, "ab…"}, {"漢字漢", 5, "漢字…"}, {"漢字漢", 4, "漢…"}, {"abc", 0, ""}, {"abc", -2, ""}, {"abc", 1, "…"}} {
		if got := cut(c.s, c.n); got != c.want {
			t.Errorf("%q in %d columns is %q, want %q", c.s, c.n, got, c.want)
		}
	}
}
