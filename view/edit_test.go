package view

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// edited is a text that is edited from cell x of a screen's row y on, its cursor behind so many of its bytes
func edited(text string, y int64, x, at int) *Edited {
	v := edit.NewView(edit.NewBuffer(text, 1<<16))
	v.Take(text, 0)
	new(edit.Editor).Insert(v)
	v.SetCursor(v.Buffer.At(at))
	return &Edited{Text: v, At: Spot{y, x}, Shape: terminal.CursorBar, Shows: -1}
}

// rowsOf is the frame's rows, each to its last character
func rowsOf(v *View) (rows []string) {
	for y := range v.H {
		var b strings.Builder
		for _, c := range v.Cells[y*v.W : (y+1)*v.W] {
			switch {
			case c.Attrs&terminal.AttrSpacer != 0:
			case c.Rune == 0:
				b.WriteByte(' ')
			case c.Rune >= core.ClusterFirst:
				for runes, o := range v.own {
					if o.n == c.Rune {
						b.WriteString(runes)
					}
				}
			default:
				b.WriteRune(c.Rune)
			}
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return rows
}

// A text edited lies on the screen's cells from its first on, in rows as wide as the pane: with it goes what the
// program has of it there, and what stands at its end, and stays what is apart from that; and a view that has no room for
// it goes down
func TestATextEditedLiesOverTheScreen(t *testing.T) {
	for name, c := range map[string]struct {
		rows   []string
		of     *Edited
		under  string
		want   []string
		cursor [2]int
	}{
		"at a prompt":                        {[]string{"$      12:30", "", ""}, edited("ls -l", 0, 2, 2), "", []string{"$ ls -l12:30"[:7], "", ""}, [2]int{4, 0}},
		"apart from a prompt at the right":   {[]string{"$      12:30", "", ""}, edited("ls", 0, 2, 2), "", []string{"$ ls   12:30", "", ""}, [2]int{4, 0}},
		"over what the shell has of it":      {[]string{"$ git status", " -s", "x"}, edited("git", 0, 2, 0), "git status -s", []string{"$ git", "", "x"}, [2]int{2, 0}},
		"what the shell suggests goes":       {[]string{"$ git status", " -s", ""}, edited("git", 0, 2, 3), "git", []string{"$ git", "", ""}, [2]int{5, 0}},
		"a row for each line":                {[]string{"$ ", "a list below", "b"}, edited("if a\nfi", 0, 2, 5), "", []string{"$ if a", "fi", "b"}, [2]int{0, 1}},
		"on where the pane ends":             {[]string{"$ ", "", ""}, edited("0123456789漢", 0, 2, 10), "", []string{"$ 0123456789", "漢", ""}, [2]int{0, 1}},
		"a wide one that does not fit":       {[]string{"$ ", "", ""}, edited("012345678漢a", 0, 2, 9), "", []string{"$ 012345678", "漢a", ""}, [2]int{0, 1}},
		"down where the screen ends":         {[]string{"x", "y", "$ "}, edited("a\nb", 2, 2, 3), "", []string{"y", "$ a", "b"}, [2]int{1, 2}},
		"more rows than there are":           {[]string{"x", "y", "$ "}, edited("a\nb\nc\nd\ne", 2, 2, 4), "", []string{"$ a", "b", "c"}, [2]int{0, 2}},
		"what has no look, by its number":    {[]string{"$ ", "", ""}, edited("\x1b\u202e\tb", 0, 2, 4), "", []string{"$ ^[<202e>", "      b", ""}, [2]int{10, 0}},
		"a suggestion of two rows":           {[]string{"$ git status", " --short", "x"}, edited("git", 0, 2, 3), "git", []string{"$ git", "", "x"}, [2]int{5, 0}},
		"past a screen smaller than a frame": {[]string{"$ "}, edited("a\nb", 0, 2, 3), "", []string{"$ a", "b", ""}, [2]int{1, 1}},
	} {
		var v single
		v.Resize(12, 3)
		s := screen(12, c.rows...)
		s.Wraps = []uint64{map[bool]uint64{true: 1}[strings.Contains(name, "suggest")]}
		for i := range s.Cells {
			if s.Cells[i].Rune == ' ' && i%3 == 0 {
				s.Cells[i].Rune = 0
			}
		}
		c.of.Under, v.pane.Edited = c.under, c.of
		cursor := v.Draw(&shot{Screen: s, Bare: true})
		if got := rowsOf(&v.View); !slices.Equal(got, c.want) || cursor != (Cursor{X: c.cursor[0], Y: c.cursor[1], Visible: true, Shape: terminal.CursorBar}) {
			t.Errorf("%s: %q with the cursor %+v, want %q at %v", name, got, cursor, c.want, c.cursor)
		}
	}
}

// What is selected of a text edited is as any selection is, what stands for a character with no look too, by vi's keys or by
// the pointer, to the end of a row that is selected whole
func TestATextsSelectionHasItsStyle(t *testing.T) {
	style := terminal.Cell{Fg: color.RGB{R: 1}, Bg: color.RGB{R: 0xf5}}
	for _, marked := range []*terminal.Cell{nil, &style} {
		for by, want := range map[string]string{"vi": "  ####      \n#           ", "the pointer": "  ######    \n            "} {
			v := single{View: View{Marked: marked}}
			v.Resize(12, 3)
			of, sel := edited("a\x1b\nbc", 0, 2, 0), (*Selection)(nil)
			if by == "vi" {
				for e, does := new(edit.Editor), []edit.Command{edit.Leave, edit.Visual, edit.Bottom}; len(does) > 0; does = does[1:] {
					e.Do(of.Text, does[0])
				}
			} else {
				sel = &Selection{Start: Spot{0, 2}, End: Spot{0, 7}}
			}
			v.pane.Edited = of
			v.Draw(&shot{Screen: screen(12, "$ ", "", ""), Selected: sel, Bare: true})
			got := ""
			for i, c := range v.Cells[:24] {
				instead := i == 3 || i == 4 // the two of ^[
				_, bg := terminal.CellColors(c)
				is := marked != nil && bg == style.Bg || marked == nil && (c.Attrs&terminal.AttrReverse != 0) != instead
				got += map[bool]string{true: "#", false: " "}[is]
				if i == 11 {
					got += "\n"
				}
			}
			if got != want {
				t.Errorf("by %s, in a style %v, selected is\n%s\nwant\n%s", by, marked != nil, got, want)
			}
		}
	}
}

// Whatever a text and the screen under it, a frame shows the text itself, from the byte it says up to the other, which row by
// row gone to are all of it; and the next frame without it is as one that never had it
func TestAFrameShowsTheTextThatItSaysItShows(t *testing.T) {
	runes := []rune("ab c漢é👍\u0301\n\t\x1b\u202e")
	for seed := range uint64(3000) {
		r := rand.New(rand.NewPCG(seed, 21))
		cols, rows := 2+r.IntN(12), 1+r.IntN(5)
		for cols*rows < 16 { // where the longest of them has room
			rows++
		}
		text := make([]rune, r.IntN(60))
		for i := range text {
			text[i] = runes[r.IntN(len(runes))]
		}
		s := screen(cols, slices.Repeat([]string{strings.Repeat("x漢 "[:1+r.IntN(1)], cols)}, rows)...)
		s.State.Lines = uint64(r.IntN(3))
		var v, bare single
		v.Resize(cols+r.IntN(3), rows+r.IntN(3))
		v.Name = func(rune, string) {}
		bare.Resize(v.W, v.H)
		e := edited(string(text), int64(s.State.Lines)+int64(r.IntN(rows)), r.IntN(cols), r.IntN(80))
		if r.IntN(2) == 0 {
			e.Under = e.Text.Buffer.String()
		}
		whole, seen, most := e.Text.Buffer.String(), 0, 0
		f := &shot{Screen: s, Bare: true}
		for v.pane.Edited = e; seen < len(whole) && most < 100; most++ {
			e.Shows = seen
			cursor := v.Draw(f)
			if e.From > seen || e.To <= seen {
				t.Fatalf("seed %d: %q on %dx%d from %+v: gone to byte %d it shows %d to %d", seed, whole, v.W, v.H, e.At, seen, e.From, e.To)
			}
			var is, want strings.Builder
			for i, row := range rowsOf(&v.View) {
				if at := e.At.X; i > e.row || e.row < 0 {
					is.WriteString(row)
				} else if i == e.row {
					is.WriteString(string([]rune(row + strings.Repeat(" ", v.W))[min(at, v.W):]))
				}
			}
			for rest := whole[e.From:e.To]; rest != ""; {
				char, _ := edit.Char(rest)
				if rest = rest[len(char):]; edit.Shown(char) != "" && char != "\n" {
					want.WriteString(edit.Shown(char))
				} else if char != "\n" && char != "\t" {
					want.WriteString(char)
				}
			}
			drop := func(s string) string { return strings.ReplaceAll(s, " ", "") }
			if got := drop(is.String()); !strings.Contains(got, drop(want.String())) { // with part of one ahead or behind
				t.Fatalf("seed %d: %q on %dx%d from %+v: it says %q and shows %q", seed, whole, v.W, v.H, e.At, whole[e.From:e.To], got)
			}
			if at := e.Text.Buffer.Offset(e.Text.Cursor()); cursor.Visible != (at >= e.From && at <= e.To) && at != e.From && at != e.To {
				t.Fatalf("seed %d: %q shown from %d to %d has the cursor at %d %+v", seed, whole, e.From, e.To, at, cursor)
			}
			seen = e.To
		}
		if seen < len(whole) {
			t.Fatalf("seed %d: %q is not shown whole", seed, whole)
		}
		v.pane.Edited = nil
		if v.Draw(f) != bare.Draw(f) || !slices.Equal(v.Cells, bare.Cells) {
			t.Fatalf("seed %d: what lay under %q is not as it was", seed, whole)
		}
	}
}
