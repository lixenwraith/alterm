package view

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// aMenu is one with each kind of line
func aMenu() []Item {
	return []Item{{Says: "Copy", Key: [2]string{"^b ", "y"}, Off: true}, {Says: "Paste", Key: [2]string{"^b ", "]"}}, {}, {Says: "Swap with", More: true}, {Says: "Respawn"}}
}

// A menu stands with its corner at the cell that it opens at, or as near as the panes' rows have room, each line with its key
// at the right, a mark on one that opens another, and a rule where it has nothing to say; one that does nothing is told from
// the rest
func TestAMenuStandsWhereItOpens(t *testing.T) {
	want := []string{
		"┌─────── sh ────────┐",
		"│   Copy       ^b y │",
		"│ ▌ Paste      ^b ] │",
		"│ ───────────────── │",
		"│   Swap with     ▸ │",
		"│   Respawn         │",
		"└───────────────────┘",
	}
	const w, h, cols, rows = 50, 14, 21, 7
	for _, c := range []struct{ opens, at [2]int }{{[2]int{5, 3}, [2]int{5, 3}}, {[2]int{0, 0}, [2]int{0, 0}}, {[2]int{49, 12}, [2]int{w - cols, h - rows}}, {[2]int{40, 2}, [2]int{w - cols, 2}}} {
		for _, top := range []bool{false, true} {
			var v single
			v.Theme, v.Top = sixteens, top
			v.Resize(w, h+1)
			at, opens := c.at, c.opens
			if top {
				at[1]++
				opens[1]++
			}
			l := &List{Title: "sh", Items: aMenu(), Opens: opens, Selected: 1}
			v.Draw(&shot{Screen: screen(w, slices.Repeat([]string{strings.Repeat("x", w)}, h)...), List: l})
			got := writtenOn(&v.View)
			for y := range got {
				if y < at[1] || y >= at[1]+rows {
					continue
				}
				row := strings.Repeat("x", at[0]) + want[y-at[1]] + strings.Repeat("x", w-cols-at[0])
				if got[y] != row {
					t.Errorf("opened at %v, the strip at the top %v, row %d is\n%s\nwant\n%s", c.opens, top, y, got[y], row)
				}
			}
			for y, i := range []int{-1, 0, 1, -1, 3, 4, -1} {
				if line, in := l.At(at[0]+4, at[1]+y); line != i || !in {
					t.Errorf("row %d is line %d, %v, want %d", y, line, in, i)
				}
			}
			off, on := v.Cells[(at[1]+1)*w+at[0]+4], v.Cells[(at[1]+5)*w+at[0]+4]
			if off.Fg == on.Fg && off.Attrs == on.Attrs {
				t.Errorf("a line that does nothing looks as one that does: %+v", off)
			}
		}
	}
}

// A menu stands over the list that it is of, under the row chosen there, which is all as it was without it
func TestAMenuStandsOverAList(t *testing.T) {
	var v single
	v.Theme = sixteens
	v.Resize(60, 20)
	f := &shot{Screen: screen(60, make([]string, 19)...), List: &List{Title: "list", Lines: strings.Fields("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa bbbb cccc dddd eeee ffff gggg hhhh"), Selected: 1}}
	v.Draw(f)
	alone, under := writtenOn(&v.View), f.List
	at := under.Below()
	if !strings.HasPrefix(string([]rune(alone[at[1]-1])[at[0]-2:]), "bbbb") {
		t.Fatalf("under the second row is %v:\n%s", at, strings.Join(alone, "\n"))
	}
	f.List = &List{Title: "m", Items: []Item{{Says: "one"}, {Says: "two", Off: true}}, Selected: -1, Opens: at, Under: under}
	v.Draw(f)
	got := writtenOn(&v.View)
	for y := range got {
		if over := y >= at[1] && y < at[1]+4; !over && got[y] != alone[y] {
			t.Errorf("row %d is %q, and was %q", y, got[y], alone[y])
		}
	}
	if all := strings.Join(got, "\n"); !strings.Contains(all, " m ") || !strings.Contains(all, "  one") || strings.Count(all, "\u258c") != 1 {
		t.Errorf("with none chosen in it the menu is\n%s", all)
	}
	f.List = under
	if v.Draw(f); !slices.Equal(writtenOn(&v.View), alone) {
		t.Error("left, the list is another")
	}
}

// At any size and wherever it opens a menu draws in the panes' rows alone, the line chosen in view, and is gone with the next
// frame
func TestAMenuHasRoomAnywhere(t *testing.T) {
	r := rand.New(rand.NewPCG(4, 5))
	for range 3000 {
		var v single
		v.Theme, v.Top = sixteens, r.IntN(2) == 0
		v.Theme.Shaded = r.IntN(2) == 0
		w, h := 1+r.IntN(60), 1+r.IntN(14)
		v.Resize(w, h)
		l := &List{Title: "\u6f22 title", Items: aMenu(), Opens: [2]int{r.IntN(70), r.IntN(20)}, Selected: []int{1, 3, 4}[r.IntN(3)]}
		f := &shot{Screen: screen(w, make([]string, h)...), Tabs: []Tab{{Piece: Piece{Text: "tab"}}}}
		v.Draw(f)
		was := slices.Clone(v.Cells)
		f.List = l
		v.Draw(f)
		if strip := map[bool]int{false: h - 1}[v.Top]; h > 1 && !slices.Equal(v.Cells[strip*w:][:w], was[strip*w:][:w]) {
			t.Fatalf("%dx%d: it is over the strip", w, h)
		}
		found := h == 1 // which the strip has
		for y := range h {
			for x := range w {
				at, _ := l.At(x, y)
				found = found || at == l.Selected
			}
		}
		if !found {
			t.Fatalf("%dx%d: line %d, chosen, is not in view", w, h, l.Selected)
		}
		f.List = nil
		if v.Draw(f); !slices.Equal(v.Cells, was) {
			t.Fatalf("%dx%d: the frame behind it is another", w, h)
		}
	}
}
