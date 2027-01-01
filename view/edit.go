package view

import (
	"strings"

	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
)

// Edited is a text that is edited over a pane's screen, as a shell's line is at its prompt: its first character is
// in a cell of the screen's, each line behind the first is on a row of its own, and one goes on in the next row
// where the pane ends. A live view goes down past the screen's last row for what there is no room for.
type Edited struct {
	Text  *edit.View
	At    Spot                 // the cell it begins in
	Shape terminal.CursorShape // its cursor's
	Under string               // what the program has there, whose cells are blank but for the text's
	Shows int                  // the byte of the text whose row the view goes to, below 0 for the cursor's

	// What of the text the last Draw showed, from one byte up to another, none where they are one
	From, To  int
	drawn     bool
	row, rows int // the pane's row that its first is in, and how many it has
	cursor    Cursor
}

// lain is a character of a text as it lies on a pane: what is shown of it, one cell's or two's, and where, by rows
// from the text's first on; and whether that stands for one with no look of its own
type lain struct {
	at, size int // the bytes of its line that it is of, the n-th cell or two of as many
	n, of    int
	shown    string
	cols     int
	row, x   int
	left     int // the cells at the end of the row before that it had no room in
	instead  bool
}

// lays goes over a line as it lies in rows of cols cells, its first character in cell x of a row, and returns the
// cell behind the last. A tab is as many blanks, and what stands for a character as many of its own.
func lays(line string, row, x, cols int, each func(l lain)) (int, int) {
	l := lain{}
	put := func(shown string, n int) {
		if l.left = 0; x > 0 && x+n > cols {
			l.left, row, x = cols-x, row+1, 0
		}
		if each != nil {
			l.shown, l.cols, l.row, l.x = shown, n, row, x
			each(l)
		}
		l.n, x = l.n+1, x+n
	}
	for col := 0; l.at < len(line); l.at += l.size {
		runes, n := edit.Char(line[l.at:])
		n = edit.Columns(runes, n, col)
		col, l.size, l.n, l.of = col+n, len(runes), 0, n
		switch instead := edit.Shown(runes); {
		case runes == "\t":
			for range n {
				put(" ", 1)
			}
		case instead != "":
			l.instead = true
			for i := range instead {
				put(instead[i:i+1], 1)
			}
			l.instead = false
		default:
			l.of = 1
			put(runes, n)
		}
	}
	if x >= cols {
		return row + 1, 0
	}
	return row, x
}

// Behind is the cell behind a text whose first character is in cell x of a row of cols cells, its row by those
// from that one on
func Behind(text string, x, cols int) (row, col int) {
	for {
		line, rest, more := strings.Cut(text, "\n")
		if row, x = lays(line, row, x, max(cols, 1), nil); !more {
			return row, x
		}
		text, row, x = rest, row+1, 0
	}
}

// cells is how many of a row are the pane's and its screen's
func (p *Pane) cells() int { return max(min(int(p.Screen.State.Cols), p.w), 1) }

// goDown has a live view of a pane go down past its screen's last row, by as many as show the row of its text that
// is to be shown and of the rest what there is room for
func (p *Pane) goDown(v *View) {
	was, e, s := p.down, p.Edited, p.Screen
	if p.down = 0; e == nil || s.Back != 0 || s.Held || p.h == 0 {
		return
	}
	at, row, x, rows := e.Shows, 0, e.At.X, 0
	if at < 0 {
		at = e.Text.Buffer.Offset(e.Text.Cursor())
	}
	for i := range e.Text.Buffer.Lines() {
		line := e.Text.Buffer.Line(i)
		if at >= 0 && at <= len(line) {
			row, _ = lays(line[:at], rows, x, p.cells(), nil)
		}
		at -= len(line) + 1
		rows, _ = lays(line, rows, x, p.cells(), nil)
		rows, x = rows+1, 0
	}
	y := int(e.At.Line - s.Top())
	if p.over && v.Top {
		y--
	}
	end := max(y+rows-p.h, 0)
	switch {
	case e.Shows >= 0 || rows <= p.h:
		p.down = min(y+row, end)
	default: // as it was, while that shows the cursor
		p.down = min(max(was, y+row-p.h+1, 0), y+row, end)
	}
}

// overlay is a text's cells as they are drawn over a pane's
type overlay struct {
	v    *View
	p    *Pane
	y    int   // the pane's row that the text's first is in,
	top  int64 // and the line of the pane's first
	own  terminal.Cell
	cols int
}

// is reports whether cell x of one of the text's rows is there to be drawn
func (o *overlay) is(row, x int) bool {
	return o.y+row >= 0 && o.y+row < o.p.h && x >= 0 && x < o.p.w
}

// at is such a cell of the frame
func (o *overlay) at(row, x int) int { return (o.p.y+o.y+row)*o.v.W + o.p.x + x }

// blank has one be blank, and as such where it is among the cells selected
func (o *overlay) blank(row, x int) *terminal.Cell { return o.blankAs(row, x, false) }

// blankAs has it be so of a character that stands for another, or not
func (o *overlay) blankAs(row, x int, instead bool) *terminal.Cell {
	c, sel := o.v.over(o.at(row, x)), &o.p.sel
	if *c = o.own; instead {
		c.Attrs ^= terminal.AttrReverse
	}
	if at := (Spot{o.top + int64(o.y+row), x}); o.p.selected && !at.before(sel.Start) && !sel.End.before(at) {
		pick(c, o.v.Marked)
	}
	return c
}

// isBlank reports whether nothing is there
func (o *overlay) isBlank(row, x int) bool {
	if !o.is(row, x) {
		return true
	}
	c := &o.v.Cells[o.at(row, x)]
	return c.Rune == ' ' || c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0
}

// draws has a character be drawn, one that is selected as such, and reports whether anything was there
func (o *overlay) draws(l lain, selected bool) (met bool) {
	if l.x > 0 && o.v.Cells[o.at(l.row, l.x)].Attrs&terminal.AttrSpacer != 0 { // half of a wide rune's
		o.blank(l.row, l.x-1)
	}
	for i := range l.cols {
		met = met || !o.isBlank(l.row, l.x+i)
		c := o.blankAs(l.row, l.x+i, l.instead)
		if selected {
			pick(c, o.v.Marked)
		}
		switch {
		case i > 0:
			c.Rune, c.Attrs = 0, c.Attrs|terminal.AttrSpacer
		case l.cols > 1:
			c.Rune, c.Attrs = o.v.runeOf(l.shown), c.Attrs|terminal.AttrWide
		default:
			c.Rune = o.v.runeOf(l.shown)
		}
	}
	if x := l.x + l.cols; o.is(l.row, x) && o.v.Cells[o.at(l.row, x)].Attrs&terminal.AttrSpacer != 0 {
		o.blank(l.row, x)
	}
	return met
}

// clears takes away what the program has behind the text's end, which is no part of it: a shell's suggestion, or a
// prompt at the right that the text has met. What stands apart from it stays.
func (o *overlay) clears(row, x int, met bool) {
	if !met && o.isBlank(row, x) && o.isBlank(row, x+1) {
		return
	}
	for on := true; on; row, x = row+1, 0 {
		for _, on, _ = o.p.Screen.Row(o.top + int64(o.y+row)); x < o.cols; x++ {
			if !o.isBlank(row, x) {
				o.blank(row, x)
			}
		}
	}
}

// edits draws the text that is edited on a pane over its cells
func (v *View) edits(p *Pane) {
	e, s, b := p.Edited, p.Screen, p.Edited.Text.Buffer
	o := overlay{v: v, p: p, top: s.Top() - int64(p.back-p.lead), cols: p.cells()}
	if p.held {
		o.top = p.first + int64(p.lead)
	}
	own := [1]terminal.Cell{{Rune: ' ', Attrs: plain}}
	if p.turned {
		turn(own[:])
	}
	if p.palette != nil {
		p.palette.paint(own[:])
	}
	o.y, o.own = int(min(max(e.At.Line-o.top, -1<<30), 1<<30)), own[0]
	e.drawn, e.row, e.cursor, e.From, e.To = true, o.y, Cursor{Shape: e.Shape}, -1, 0
	row, x := 0, e.At.X
	for line := range strings.SplitSeq(e.Under, "\n") {
		row, _ = lays(line, row, x, max(p.cols, 1), func(l lain) {
			for i := range l.cols {
				if o.is(l.row, l.x+i) {
					o.blank(l.row, l.x+i)
				}
			}
		})
		row, x = row+1, 0
	}
	from, to, selected := e.Text.Selection()
	first, end, cursor, off := b.Offset(from), b.Offset(to), b.Offset(e.Text.Cursor()), 0
	isMarked := func(at int) bool { return selected && at >= first && at < end }
	puts := func(row, x int) {
		e.cursor.X, e.cursor.Y, e.cursor.Visible = p.x+x, p.y+o.y+row, o.is(row, x)
	}
	shows := func(from, to int) {
		if e.To = to; e.From < 0 {
			e.From = from
		}
	}
	row, x = 0, e.At.X
	missed := 0 // the characters' cells not shown since one began
	for i := range b.Lines() {
		line, met := b.Line(i), -1
		row, x = lays(line, row, x, o.cols, func(l lain) {
			at := off + l.at
			for i := range l.left {
				if !o.isBlank(l.row-1, o.cols-1-i) {
					o.blank(l.row-1, o.cols-1-i)
				}
			}
			if l.n == 0 {
				if missed = 0; at == cursor {
					puts(l.row, l.x)
				}
			}
			if !o.is(l.row, l.x) || !o.is(l.row, l.x+l.cols-1) {
				missed++
			} else if o.draws(l, isMarked(at)) {
				met = l.row
			}
			if l.n == l.of-1 && missed == 0 {
				shows(at, at+l.size)
			}
		})
		at, last := off+len(line), i == b.Lines()-1
		if at == cursor {
			puts(row, x)
		}
		if line != "" || i > 0 || e.Under != "" { // else all that is there is the program's
			o.clears(row, x, met == row || !last)
		}
		if off = at + 1; o.is(row, x) {
			if last {
				shows(at, at)
			} else if shows(at, off); isMarked(at) { // its end is selected too
				pick(o.blank(row, x), o.v.Marked)
			}
		}
		row, x = row+1, 0
	}
	if e.rows = row; e.From < 0 || o.cols < 2 { // where a wide one is not drawn
		e.From, e.To = 0, 0
	}
}
