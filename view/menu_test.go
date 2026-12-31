package view

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/terminal"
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
		v.Theme, v.Top, v.Console = sixteens, r.IntN(2) == 0, r.IntN(4) == 0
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

// On a text console each cell is in the sixteen colors of that, by its hue, and a text is told from what is under it whether
// or not the console's font leaves it the bright colors; one of the sixteen that a program names stays, and so does a cell
// that draws, or that its program has say nothing. What was done to a cell is not done to it again.
func TestOnAConsoleATextIsRead(t *testing.T) {
	const fg, bg, own, under, back = terminal.AttrFg256, terminal.AttrBg256, terminal.AttrFgDefault, terminal.AttrBgDefault, terminal.AttrReverse
	for _, c := range []struct {
		what   string
		is     terminal.Cell
		fg, bg uint8
		attrs  terminal.Attr
	}{
		{"a tab of the strip", terminal.Cell{Rune: 'a', Fg: rgb(0x87d7d7), Bg: rgb(0x262626)}, 14, 0, fg | bg},
		{"one with output unseen", terminal.Cell{Rune: 'a', Fg: rgb(0xff8787), Bg: rgb(0x262626), Attrs: terminal.AttrBold}, 9, 0, fg | bg | terminal.AttrBold},
		{"the one shown", terminal.Cell{Rune: 'a', Bg: rgb(0x87d787)}, 0, 2, fg | bg},
		{"a gray, as a bar between", terminal.Cell{Rune: '|', Fg: rgb(0x808080), Bg: rgb(0x262626)}, 7, 0, fg | bg},
		{"a gray of the 256", terminal.Cell{Rune: 'a', Fg: rgb(240 << 16), Attrs: fg | under}, 7, 0, fg | under},
		{"a comment", terminal.Cell{Rune: 'a', Fg: rgb(0x565f89), Attrs: under}, 12, 0, fg | under},
		{"white on a bright yellow", terminal.Cell{Rune: 'a', Fg: rgb(0xffffff), Bg: rgb(0xffd700)}, 15, 3, fg | bg},
		{"the terminal's own on a yellow", terminal.Cell{Rune: 'a', Bg: rgb(0xffd700), Attrs: own}, 15, 3, fg | bg},
		{"reversed", terminal.Cell{Rune: 'a', Fg: rgb(0x262626), Bg: rgb(0x808080), Attrs: back}, 0, 7, fg | bg | back},
		{"the terminal's own two", terminal.Cell{Rune: 'a', Attrs: own | under}, 0, 0, own | under},
		{"a program's own words", terminal.Cell{Rune: 'a', Fg: rgb(8 << 16), Bg: rgb(1 << 16), Attrs: fg | bg}, 8, 1, fg | bg},
		{"what is to be unseen", terminal.Cell{Rune: 'a', Fg: rgb(0x808080), Bg: rgb(0x808080)}, 0, 0, fg | bg},
	} {
		cells := []terminal.Cell{c.is}
		legible(cells)
		if got := cells[0]; got.Fg != rgb(uint32(c.fg)<<16) || got.Bg != rgb(uint32(c.bg)<<16) || got.Attrs != c.attrs || got.Rune != c.is.Rune {
			t.Errorf("%s is %+v, want %d on %d, %#x", c.what, got, c.fg, c.bg, c.attrs)
		}
	}
	block := terminal.Cell{Rune: '\u2580', Fg: rgb(0x565f89), Bg: rgb(0x565f80)}
	cells := []terminal.Cell{block}
	if legible(cells); cells[0] != block {
		t.Errorf("a half block is %+v, and was %+v", cells[0], block)
	}
	r := rand.New(rand.NewPCG(1, 1))
	for range 100000 {
		kinds := [...]terminal.Attr{0, fg, own}
		cells := []terminal.Cell{{Rune: 'a', Fg: rgb(r.Uint32N(1 << 24)), Bg: rgb(r.Uint32N(1 << 24)), Attrs: kinds[r.IntN(3)] | [...]terminal.Attr{0, bg, under}[r.IntN(3)] | []terminal.Attr{0, back}[r.IntN(2)]}}
		legible(cells)
		once := cells[0]
		if legible(cells); cells[0] != once {
			t.Fatalf("done twice a cell is %+v, and once %+v", cells[0], once)
		}
	}
}
