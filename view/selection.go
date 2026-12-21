package view

import (
	"strings"
	"unicode"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// Spot is a cell of a session's lines: its line, as a screen's Top numbers
// them, and its column
type Spot struct {
	Line int64
	X    int
}

func (a Spot) before(b Spot) bool { return a.Line < b.Line || a.Line == b.Line && a.X < b.X }

// Unit is what a selection grows by: a cell, a word or a line, the lines a
// row that wraps goes on in taken with it
type Unit uint8

const (
	ByCell Unit = iota
	ByWord
	ByLine
)

// Selection is the cells from Start to End, both of them, End not before Start
type Selection struct{ Start, End Spot }

// Select is the selection between a and b by unit on s's lines and those h
// keeps above them, a word or a line taken whole and a wide rune with its
// spacer, and no line past the screen's last
func Select(s *Screen, h *History, a, b Spot, by Unit) Selection {
	if b.before(a) {
		a, b = b, a
	}
	last, bottom := max(int(s.State.Cols)-1, 0), s.Top()+int64(max(s.State.Rows, 1))-1
	a.Line, b.Line = min(a.Line, bottom), min(b.Line, bottom)
	a.X, b.X = min(max(a.X, 0), last), min(max(b.X, 0), last)
	switch by {
	case ByWord:
		a, b = s.word(h, a, -1), s.word(h, b, 1)
	case ByLine:
		for _, wraps, ok := s.Row(h, a.Line-1); ok && wraps; _, wraps, ok = s.Row(h, a.Line-1) {
			a.Line--
		}
		for _, wraps, ok := s.Row(h, b.Line); ok && wraps; _, wraps, ok = s.Row(h, b.Line) {
			b.Line++
		}
		a.X, b.X = 0, last
	}
	if row, _, ok := s.Row(h, a.Line); ok && a.X > 0 && a.X < len(row) && row[a.X].Attrs&terminal.AttrSpacer != 0 {
		a.X--
	}
	if row, _, ok := s.Row(h, b.Line); ok && b.X+1 < len(row) && row[b.X].Attrs&terminal.AttrWide != 0 {
		b.X++
	}
	return Selection{a, b}
}

// word is the end of the run of cells of p's class that p is in, the way step
// goes: back to its first cell, or on to its last, through the rows that wrap
func (s *Screen) word(h *History, p Spot, step int) Spot {
	row, _, ok := s.Row(h, p.Line)
	if !ok || p.X >= len(row) {
		return p
	}
	want := classAt(row, p.X)
	for {
		next := Spot{p.Line, p.X + step}
		if next.X < 0 || next.X >= len(row) {
			line := p.Line + int64(step)
			if _, wraps, ok := s.Row(h, min(p.Line, line)); !ok || !wraps {
				return p
			}
			if row, _, ok = s.Row(h, line); !ok || len(row) == 0 {
				return p
			}
			next = Spot{line, 0}
			if step < 0 {
				next.X = len(row) - 1
			}
		}
		if classAt(row, next.X) != want {
			return p
		}
		p = next
	}
}

// wordRunes are the runes beside letters and digits a word is made of, as
// paths and addresses are
const wordRunes = "-#%&+,./:=?@_~"

// classAt is the class of row's cell x a double press takes a run of: blank,
// a word's, or any other rune its own; a spacer is its wide rune's
func classAt(row []core.Cell, x int) rune {
	if row[x].Attrs&terminal.AttrSpacer != 0 && x > 0 {
		x--
	}
	switch r := row[x].Rune; {
	case r == 0 || unicode.IsSpace(r):
		return ' '
	case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune(wordRunes, r):
		return 'a'
	default:
		return r
	}
}

// Text is the text sel holds on s's lines and those h keeps above them: a row
// that wraps joins the next, a line feed ends every other row but the last, and
// the erased cells after a row's last rune are cut; a spacer adds nothing, an
// erased cell before a rune a space
func Text(s *Screen, h *History, sel Selection) string {
	var b strings.Builder
	for line := sel.Start.Line; line <= sel.End.Line; line++ {
		row, wraps, ok := s.Row(h, line)
		x0, x1 := 0, len(row)-1
		if line == sel.Start.Line {
			x0 = max(sel.Start.X, 0)
		}
		if line == sel.End.Line {
			x1 = min(sel.End.X, x1)
		}
		for ok && x1 >= x0 && row[x1].Rune == 0 {
			x1--
		}
		for x := x0; ok && x <= x1; x++ {
			switch c := row[x]; {
			case c.Attrs&terminal.AttrSpacer != 0:
			case c.Rune == 0:
				b.WriteByte(' ')
			default:
				b.WriteRune(c.Rune)
			}
		}
		if line < sel.End.Line && !wraps {
			b.WriteByte('\n')
		}
	}
	return b.String()
}
