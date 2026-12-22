package view

import (
	"bytes"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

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

// Select is the selection between a and b by unit on s's lines and those kept
// above them, a word or a line taken whole and a wide rune with its spacer, and
// no line past the screen's last
func Select(s *Screen, a, b Spot, by Unit) Selection {
	if b.before(a) {
		a, b = b, a
	}
	last, bottom := max(int(s.State.Cols)-1, 0), s.Top()+int64(max(s.State.Rows, 1))-1
	a.Line, b.Line = min(a.Line, bottom), min(b.Line, bottom)
	a.X, b.X = min(max(a.X, 0), last), min(max(b.X, 0), last)
	switch by {
	case ByWord:
		a, b = s.word(a, -1), s.word(b, 1)
	case ByLine:
		for _, wraps, ok := s.Row(a.Line - 1); ok && wraps; _, wraps, ok = s.Row(a.Line - 1) {
			a.Line--
		}
		for _, wraps, ok := s.Row(b.Line); ok && wraps; _, wraps, ok = s.Row(b.Line) {
			b.Line++
		}
		a.X, b.X = 0, last
	}
	if row, _, ok := s.Row(a.Line); ok && a.X > 0 && a.X < len(row) && row[a.X].Attrs&terminal.AttrSpacer != 0 {
		a.X--
	}
	if row, _, ok := s.Row(b.Line); ok && b.X+1 < len(row) && row[b.X].Attrs&terminal.AttrWide != 0 {
		b.X++
	}
	return Selection{a, b}
}

// word is the end of the run of cells of p's class that p is in, the way step
// goes: back to its first cell, or on to its last, through the rows that wrap
func (s *Screen) word(p Spot, step int) Spot {
	row, _, ok := s.Row(p.Line)
	if !ok || p.X >= len(row) {
		return p
	}
	want := classAt(row, p.X)
	for {
		next := Spot{p.Line, p.X + step}
		if next.X < 0 || next.X >= len(row) {
			line := p.Line + int64(step)
			if _, wraps, ok := s.Row(min(p.Line, line)); !ok || !wraps {
				return p
			}
			if row, _, ok = s.Row(line); !ok || len(row) == 0 {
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

// Shown is what lines of a screen showed, for Find to find again once a width has cut them
// into other rows: the runes they drew, the first kept of those on lines of history, and
// whether a line is known to begin with them
type Shown struct {
	runes  []byte
	kept   int
	begins bool
}

// Shown is what the n lines from first on show, first one of history's; nil where s does
// not hold it. The last blank rows are left out, as a shorter screen loses them.
func (s *Screen) Shown(first, n int64) *Shown {
	if _, _, ok := s.Row(first); !ok {
		return nil
	}
	kept, _ := s.drawn(first, min(first+n, s.Top()))
	all, _ := s.drawn(first, first+n)
	_, wraps, held := s.Row(first - 1)
	return &Shown{runes: all[:max(len(bytes.TrimRight(all, "\n")), len(kept))], kept: len(kept),
		begins: held && !wraps || first == s.Top()-int64(s.State.History)}
}

// drawn is the runes the lines from lo up to hi draw, blanks left out, after a line feed as
// though a line ended above lo, and with one where each line's text ends: the same however
// a width cuts them into rows. starts is where each row's begin; the first s does not hold
// ends them.
func (s *Screen) drawn(lo, hi int64) (runes []byte, starts []int) {
	runes = append(runes, '\n')
	for ; lo < hi; lo++ {
		row, wraps, ok := s.Row(lo)
		if !ok {
			break
		}
		starts = append(starts, len(runes))
		for _, c := range row {
			if c.Rune > ' ' {
				runes = utf8.AppendRune(runes, c.Rune)
			}
		}
		if !wraps {
			runes = append(runes, '\n')
		}
	}
	return runes, starts
}

// Find is the line from lo on in whose row what t showed begins, the nearest to line at
// where that is there more than once: all of it, or its lines of history alone, as a
// program may have written on the others since
func (s *Screen) Find(t *Shown, lo, at int64) (line int64, ok bool) {
	have, starts := s.drawn(lo, s.Top()+int64(s.State.Rows))
	if t == nil || len(starts) == 0 {
		return 0, false
	}
	above := 0 // the line feed above, where a line begins with it
	if t.begins {
		above = 1
	}
	near := starts[min(max(at-lo, 0), int64(len(starts)-1))] - above
	for _, runes := range [...][]byte{t.runes, t.runes[:t.kept]} {
		runes = runes[1-above:]
		before, after := bytes.LastIndex(have[:min(near+len(runes)-1, len(have))], runes), bytes.Index(have[near:], runes)
		if after >= 0 {
			after += near
		}
		for _, i := range [...]int{before, after} {
			if i >= 0 {
				if l := lo + int64(sort.SearchInts(starts, i+above+1)) - 1; !ok || max(l-at, at-l) < max(line-at, at-line) {
					line, ok = l, true
				}
			}
		}
		if ok {
			break
		}
	}
	return line, ok
}

// Text is the text sel holds on s's lines and those kept above them: a row that
// wraps joins the next, a line feed ends every other row but the last, and the
// erased cells after a row's last rune are cut; a spacer adds nothing, an
// erased cell before a rune a space
func Text(s *Screen, sel Selection) string {
	var b strings.Builder
	for line := sel.Start.Line; line <= sel.End.Line; line++ {
		row, wraps, ok := s.Row(line)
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
