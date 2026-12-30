package view

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Sheet is what a List shows in the place of lines: parts, each a heading over its rows, narrowed by a text typed
type Sheet struct {
	Name, Hint string // what it is, and what its keys do
	Typed      string
	Words      []string // what the rows were looked for by, in lower case, for each to be marked where it stands
	Of         int      // how many rows there are with nothing typed
	Notes      string   // a line over the rows
	Foot       string   // and under them what the one chosen says, and this
	Parts      []Part
	keys, name int // the columns that its rows' keys and names take
}

// Part is a heading, what it is of, and the rows under it
type Part struct {
	Name, Says string
	Rows       []SheetRow
}

// SheetRow is a row: keys, each what leads it and the key itself, what they do and by what name
type SheetRow struct {
	Keys       [][2]string
	Says, Name string
}

// sheetMost is the columns a sheet takes at most, in the middle of a wider frame, keysMost those of its keys, where a row
// with more of them has what it says begin behind, and saysLeast those that this keeps before the name goes
const (
	sheetMost = 120
	keysMost  = 26
	saysLeast = 40
)

// between and noKey are what stands between two keys, and in the place of any
const between, noKey = " \u00b7 ", "-"

// The styles of a sheet's parts, in the palette's colors, which a theme sets: a heading, a key, and what is said beside
var (
	sheetHead = terminal.Cell{Fg: color.RGB{R: 6}, Attrs: terminal.AttrFg256 | terminal.AttrBgDefault | terminal.AttrBold}
	sheetKey  = terminal.Cell{Fg: color.RGB{R: 3}, Attrs: terminal.AttrFg256 | terminal.AttrBgDefault | terminal.AttrBold}
	aside     = terminal.Cell{Attrs: plain | terminal.AttrDim}
)

// Fit has the columns be those that the rows by now need, for as long as it is not called again
func (s *Sheet) Fit() {
	s.keys, s.name = 0, 0
	for _, p := range s.Parts {
		for i := range p.Rows {
			s.name = max(s.name, columns(p.Rows[i].Name))
			if n := p.Rows[i].width(); n <= keysMost {
				s.keys = max(s.keys, n)
			}
		}
	}
}

func (r *SheetRow) width() (n int) {
	for i, k := range r.Keys {
		if i > 0 {
			n += columns(between)
		}
		n += columns(k[0] + k[1])
	}
	return n
}

// Size is how many there are to choose from
func (l *List) Size() int {
	if l.Sheet == nil {
		return len(l.Lines)
	}
	n := 0
	for _, p := range l.Sheet.Parts {
		n += len(p.Rows)
	}
	return n
}

// At is which of them the frame's row y showed last, -1 for none
func (l *List) At(y int) int {
	if y -= l.top; y < 0 || y >= len(l.drawn) {
		return -1
	}
	return l.drawn[y]
}

// Page is how many of them a page is, as the frame showed them last
func (l *List) Page() int {
	n := 0
	for _, i := range l.drawn {
		if i >= 0 {
			n++
		}
	}
	return max(n-1, 1)
}

// sheet draws l's in the panes' rows
func (v *View) sheet(l *List, rows int) {
	s, w := l.Sheet, min(v.W-2, sheetMost)
	if w < 1 || rows < 1 {
		return
	}
	x := (v.W - w) / 2
	row := func(y int) []terminal.Cell { return v.body[y*v.W:][x : x+w] }

	head, foot := 1, 0
	if rows >= 12 {
		if head, foot = 3, 3; s.Notes == "" {
			head = 2
		}
	}
	v.sheetTitle(s, row(0), l.Size())
	if head > 1 {
		if s.Notes != "" {
			v.put(row(1), 1, cut(s.Notes, w-2), aside)
		}
		for _, y := range [...]int{head - 1, rows - foot} {
			fill(row(y), terminal.Cell{Rune: '\u2500', Attrs: aside.Attrs})
		}
	}

	// each line is a row's number, or below that a blank and of each part its heading
	const blank, headed = -1, -2
	lines, chosen, n := l.lines[:0], 0, 0
	for i, p := range s.Parts {
		if i > 0 {
			lines = append(lines, blank)
		}
		for lines = append(lines, headed-i); len(p.Rows) > 0; p.Rows = p.Rows[1:] {
			if n == l.Selected {
				chosen = len(lines)
			}
			lines, n = append(lines, n), n+1
		}
	}
	l.lines = lines
	h := max(rows-head-foot, 0)
	edge := min(2, max(h-1, 0)/2) // the rows beside the one chosen, its heading among them
	l.from = max(min(l.from, chosen-edge, len(lines)-h), chosen+edge+1-h, 0)
	if l.from > 0 && l.from+h > len(lines) {
		l.from = max(len(lines)-h, 0)
	}
	for range head {
		l.drawn = append(l.drawn, blank)
	}
	at := 0 // the part of the row to come, and its place there
	for y := range min(h, len(lines)-l.from) {
		line := lines[l.from+y]
		l.drawn = append(l.drawn, max(line, blank))
		switch cells := row(head + y); {
		case line <= headed:
			p := &s.Parts[headed-line]
			to := v.put(cells, 1, cut(p.Name, w-2), sheetHead) + 2
			v.put(cells, to, cut(p.Says, w-to-1), aside)
			s.marks(cells)
		case line >= 0:
			i := line
			for at = 0; i >= len(s.Parts[at].Rows); at++ {
				i -= len(s.Parts[at].Rows)
			}
			r := &s.Parts[at].Rows[i]
			if v.sheetRow(s, r, cells, line == l.Selected); foot > 0 && line == l.Selected {
				v.put(row(rows-2), 1, cut(r.Says, w-2), terminal.Cell{Attrs: plain})
				v.put(row(rows-1), 1, cut(s.Foot, w-2), aside)
				s.marks(row(rows - 2))
				s.marks(row(rows - 1))
			}
		}
	}
	if len(lines) > h && h > 0 && x+w < v.W { // how much of it is shown, and where that is
		size := max(h*h/len(lines), 1)
		to := l.from * (h - size) / (len(lines) - h)
		for y := range h {
			cell := &v.body[(head+y)*v.W+x+w]
			if *cell = (terminal.Cell{Rune: '\u2502', Attrs: aside.Attrs}); y >= to && y < to+size {
				*cell = terminal.Cell{Rune: '\u2503', Attrs: plain}
			}
		}
	}
	if n == 0 && h > 1 {
		v.put(row(head+1), 1, cut("nothing here has all of that", w-2), terminal.Cell{Attrs: plain})
	}
}

// sheetTitle draws a sheet's first row: its name, what is typed or that anything may be, and at the right how many
// rows that leaves of how many, and what its keys do
func (v *View) sheetTitle(s *Sheet, cells []terminal.Cell, n int) {
	at := v.put(cells, 0, " "+s.Name+" ", terminal.Cell{Attrs: bar | terminal.AttrBold}) + 1
	hint := s.Hint
	if s.Typed != "" {
		hint = fmt.Sprintf("%d of %d \u00b7 %s", n, s.Of, hint)
	}
	if to := len(cells) - columns(hint) - 1; to > at+min(columns(s.Typed)+2, saysLeast) {
		v.put(cells, to, hint, aside)
		cells = cells[:to-1]
	}
	typed := s.Typed
	for columns(typed) > max(len(cells)-at-1, 0) { // its end is what is typed next to
		_, typed = first(typed)
	}
	if at = v.put(cells, at, typed, terminal.Cell{Attrs: lit}); at < len(cells) {
		cells[at] = terminal.Cell{Rune: ' ', Attrs: bar}
	}
	if s.Typed == "" {
		v.put(cells, at+1, "type what to look for", aside)
	}
}

// sheetRow draws a row: its keys, what they do, and at the right its name where there is room for that
func (v *View) sheetRow(s *Sheet, r *SheetRow, cells []terminal.Cell, chosen bool) {
	lead, key, says := aside, sheetKey, terminal.Cell{Attrs: plain}
	if chosen {
		lead, key, says = terminal.Cell{Attrs: bar}, terminal.Cell{Attrs: bar | terminal.AttrBold}, terminal.Cell{Attrs: bar}
		fill(cells, terminal.Cell{Rune: ' ', Attrs: bar})
	} else if len(r.Keys) == 0 {
		says = aside
	}
	at, wide, last := 3, r.width(), len(cells)-1
	end := min(at+min(max(s.keys, wide), len(cells)/2), len(cells))
	if len(r.Keys) == 0 {
		v.put(cells, at, noKey, lead)
	}
	for i, k := range r.Keys {
		if i > 0 && 3+wide > end && at+columns(between+k[0]+k[1])+2 > end { // and there is more than fits
			v.put(cells[:end], at, " \u2026", lead)
			break
		} else if i > 0 {
			at = v.put(cells, at, between, lead)
		}
		at = v.put(cells[:end], v.put(cells[:end], at, k[0], lead), k[1], key)
	}
	if name := last - s.name; name-s.keys-8 >= saysLeast {
		v.put(cells, last-columns(r.Name), r.Name, lead)
		last = last - columns(r.Name) - 2
	}
	v.put(cells, end+3, cut(r.Says, last-end-3), says)
	s.marks(cells)
}

// marks underlines each of a sheet's words where it stands in a row
func (s *Sheet) marks(cells []terminal.Cell) {
	for _, word := range s.Words {
		of := []rune(word)
		for at := 0; at+len(of) <= len(cells); at++ {
			i := 0
			for i < len(of) && unicode.ToLower(cells[at+i].Rune) == of[i] {
				i++
			}
			if i == len(of) {
				for ; i > 0; i-- {
					cells[at+i-1].Attrs |= terminal.AttrUnderline
				}
			}
		}
	}
}

// cut is s as far as it fits in n columns, with a mark where that is not all of it
func cut(s string, n int) string {
	if columns(s) <= n {
		return s
	} else if n < 1 {
		return ""
	}
	var b strings.Builder
	for cols := 0; ; {
		of, rest := first(s)
		if cols += columns(of); cols > n-1 {
			return strings.TrimRight(b.String(), " ") + "\u2026"
		}
		b.WriteString(of)
		s = rest
	}
}
