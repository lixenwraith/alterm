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
	from, _, _ := s.Unit(a, by)
	to, _, _ := s.Unit(b, by)
	return from.Join(to)
}

// Join is the selection that holds the cells of both and those between
func (a Selection) Join(b Selection) Selection {
	if b.Start.before(a.Start) {
		a.Start = b.Start
	}
	if a.End.before(b.End) {
		a.End = b.End
	}
	return a
}

// Unit is what by takes at p, as far as the lines s holds tell: short where it goes on in
// the line lacks, which the session has and s does not hold
func (s *Screen) Unit(p Spot, by Unit) (sel Selection, lacks int64, short bool) {
	last, bottom := max(int(s.State.Cols)-1, 0), s.Top()+int64(max(s.State.Rows, 1))-1
	p.Line, p.X = min(p.Line, bottom), min(max(p.X, 0), last)
	start, end := s.walk(p), s.walk(p)
	switch by {
	case ByWord:
		start.run(-1)
		end.run(1)
	case ByLine:
		start.at, start.lacks, start.short = LineStart(s, p)
		end.at, end.lacks, end.short = LineEnd(s, p)
		start.at.X, end.at.X = 0, last
	}
	sel.Start, sel.End = start.at, end.at
	if row, _, ok := s.Row(sel.End.Line); ok && sel.End.X+1 < len(row) && row[sel.End.X].Attrs&terminal.AttrWide != 0 {
		sel.End.X++
	}
	if start.short {
		return sel, start.lacks, true
	}
	return sel, end.lacks, end.short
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
	case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || strings.ContainsRune(wordRunes, r), r >= core.ClusterFirst:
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
		if len(runes) == 1 && len(t.runes) > 1 {
			break // it showed no line of history, and a line feed alone is anywhere
		}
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

// Text is the text sel holds on s's lines and those kept above them, each as Append has it
func Text(s *Screen, sel Selection) string {
	var b []byte
	for line := sel.Start.Line; line <= sel.End.Line; line++ {
		row, wraps, _ := s.Row(line)
		b = sel.Append(b, line, row, wraps, s.Names)
	}
	return string(b)
}

// Append is dst and the text sel holds of a line, its cells and whether it wraps as Row has
// them: a row that wraps joins the next, a line feed ends every other but sel's last, and
// the erased cells after a row's last rune are cut; a spacer adds nothing, an erased cell
// before a rune a space, and a cluster its runes, as names has them
func (sel Selection) Append(dst []byte, line int64, row []core.Cell, wraps bool, names []string) []byte {
	x0, x1 := 0, len(row)
	if line == sel.Start.Line {
		x0 = min(max(sel.Start.X, 0), x1)
	}
	if line == sel.End.Line {
		x1 = min(sel.End.X+1, x1)
	}
	row = row[x0:max(x0, x1)]
	for _, c := range row[:written(row)] {
		switch {
		case c.Attrs&terminal.AttrSpacer != 0:
		case c.Rune == 0:
			dst = append(dst, ' ')
		case c.Rune >= core.ClusterFirst && int(c.Rune-core.ClusterFirst) < len(names):
			dst = append(dst, names[c.Rune-core.ClusterFirst]...)
		default:
			dst = utf8.AppendRune(dst, c.Rune)
		}
	}
	if line < sel.End.Line && !wraps {
		dst = append(dst, '\n')
	}
	return dst
}
