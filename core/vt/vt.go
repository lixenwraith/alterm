// Package vt is alterm's core in Go: the parser of what a program writes, the
// screen it writes to and the history its lines scroll into, behind the
// boundary of package core. It passes core/coretest's tier 1, what full-screen
// programs edit the screen with; doc/core.md says how it parses and keeps its
// rows, and what they cost.
package vt

import (
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// VT is a core.Core
type VT struct {
	cols, rows int

	// Every row, both screens' and history's, lies in one pool: row r is the
	// stride cells from r*stride, with whether its text wraps and whether it
	// changed since the last Damage. A screen is the list of its rows' numbers
	// top to bottom, so a scroll moves numbers and no cells.
	cells          []core.Cell
	wraps, changed []bool
	stride         int
	free           []int32
	screens        [2][]int32 // main, then the alternate while it shows
	scr            []int32    // the one shown
	alt            int
	spare          []int32     // the rows a scroll takes out, while it moves the rest
	blanks         []core.Cell // a row of cells erased as the pen erases them
	hist           []int32     // history's rows, the oldest at start once full
	start, limit   int

	cursor
	saved    [2]cursor // what DECSC keeps, by screen
	top, bot int       // the scrolling rows, first and last
	tabs     []uint64
	insert   bool // IRM: text moves the rest of its row right
	nowrap   bool // DECAWM is off: the last column is written over
	modes    core.Mode
	last     rune // the last rune printed, REP's
	keys     [16]uint8
	depth    int // the key protocol's flags on the stack, the last in force
	shape    uint8
	lines    uint64
	titles   uint32
	bells    uint32
	title    []byte
	scrolled int
	replies  []byte
	buf      [64]rune // runes of one column on their way to the screen

	parser
}

// cursor is where the next rune goes and how it is drawn: all DECSC keeps
type cursor struct {
	x, y     int
	wrapNext bool // the last column is written: the next rune wraps first
	origin   bool // DECOM: rows count from the top margin, the cursor kept between the margins
	pen      core.Cell
	g        [2]uint8 // the character sets G0 and G1 hold
	gl       uint8    // the one text is read in
}

// New is a screen of cols by rows, at least one each, that keeps up to history
// lines scrolled off it
func New(cols, rows, history int) *VT {
	v := &VT{limit: max(history, 0)}
	v.reset()
	v.Resize(cols, rows)
	return v
}

// empty is a cell of no row: no rune, in the terminal's own colors
var empty = core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}

// reset is the state a core starts in and RIS leaves, its rows aside
func (v *VT) reset() {
	v.cursor = cursor{pen: core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}}
	v.saved = [2]cursor{v.cursor, v.cursor}
	v.modes, v.insert, v.nowrap = core.ModeCursorVisible, false, false
	v.top, v.bot = 0, max(v.rows-1, 0)
	v.keys, v.depth, v.shape, v.last = [16]uint8{}, 1, 0, 0
	v.setTabs()
}

// Resize keeps what fits from the top left, and moves the screen up into history
// where the cursor's row would fall off it
func (v *VT) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == v.cols && rows == v.rows {
		return
	}
	if v.y >= rows {
		v.scrollUp(0, v.rows-1, v.y-rows+1, true)
		v.y = rows - 1
	}
	old := v.cols
	v.cols, v.rows = cols, rows
	if cols > v.stride {
		v.relayout(cols)
	}
	for s, scr := range v.screens {
		if s == 1 && v.alt == 0 {
			continue // the alternate screen has no rows while the main one shows
		}
		v.free = append(v.free, scr[min(rows, len(scr)):]...)
		scr = scr[:min(rows, len(scr))]
		for _, r := range scr {
			if row := v.cells[int(r)*v.stride:][:v.stride]; cols < old {
				fill(row[cols:old], empty)
				mend(row[:cols], cols, empty)
			}
		}
		for len(scr) < rows {
			r := v.take()
			fill(v.cells[int(r)*v.stride:][:v.stride], empty)
			v.wraps[r] = false
			scr = append(scr, r)
		}
		v.screens[s] = scr
	}
	v.scr = v.screens[v.alt]
	v.spare = make([]int32, rows)
	v.blanks = make([]core.Cell, cols)
	fill(v.blanks, empty)
	v.setTabs()
	v.x, v.wrapNext = min(v.x, cols-1), false
	v.top, v.bot = 0, rows-1
	for _, r := range v.scr {
		v.changed[r] = true
	}
}

// relayout makes every row stride cells long, the cells past a row's old end empty
func (v *VT) relayout(stride int) {
	n := len(v.wraps)
	cells := make([]core.Cell, n*stride)
	for r := range n {
		row := cells[r*stride : (r+1)*stride]
		fill(row[copy(row, v.cells[r*v.stride:(r+1)*v.stride]):], empty)
	}
	v.cells, v.stride = cells, stride
}

// setTabs puts a stop at every eighth column, and none elsewhere
func (v *VT) setTabs() {
	v.tabs = bitset(v.tabs, v.cols)
	for x := 8; x < v.cols; x += 8 {
		v.tabs[x>>6] |= 1 << (x & 63)
	}
}

func fill(cells []core.Cell, c core.Cell) {
	w, cw := words(cells), words(unsafe.Slice(&c, 1))[0]
	for i := range w {
		w[i] = cw
	}
}

// bitset is dst as n bits, all clear
func bitset(dst []uint64, n int) []uint64 {
	if w := (n + 63) >> 6; cap(dst) < w {
		dst = make([]uint64, w)
	} else {
		dst = dst[:w]
	}
	clear(dst)
	return dst
}

// line is history's line i from the oldest
func (v *VT) line(i int) int32 {
	if i += v.start; i >= len(v.hist) {
		i -= len(v.hist)
	}
	return v.hist[i]
}

// Rows copies n rows from row y on, history's below 0, cut or filled to the
// screen's width: a pair the cut splits reads as an erased cell
func (v *VT) Rows(dst []core.Cell, y, n int) {
	for i := range n {
		row, out := y+i, dst[i*v.cols:(i+1)*v.cols]
		switch at := len(v.hist) + row; {
		case row >= 0 && row < v.rows:
			copy(out, v.row(row))
		case row < 0 && at >= 0:
			copy(out, v.cells[int(v.line(at))*v.stride:])
			mend(out, v.cols, empty)
		default:
			fill(out, empty)
		}
	}
}

// Wraps marks the rows whose text goes on in the row below
func (v *VT) Wraps(dst []uint64, y, n int) []uint64 {
	dst = bitset(dst, n)
	for i := range n {
		row := y + i
		at := len(v.hist) + row
		if row >= 0 && row < v.rows && v.wraps[v.scr[row]] || row < 0 && at >= 0 && v.wraps[v.line(at)] {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

// Damage hands over the rows changed and the lines scrolled, and forgets both
func (v *VT) Damage(dst []uint64) ([]uint64, int) {
	dst = bitset(dst, v.rows)
	for y, r := range v.scr {
		if v.changed[r] {
			dst[y>>6] |= 1 << (y & 63)
			v.changed[r] = false
		}
	}
	scrolled := v.scrolled
	v.scrolled = 0
	return dst, scrolled
}

// Replies hands over the answers gathered, and forgets them
func (v *VT) Replies(dst []byte) []byte {
	dst = append(dst, v.replies...)
	v.replies = v.replies[:0]
	return dst
}

func (v *VT) State() core.State {
	return core.State{Cols: int32(v.cols), Rows: int32(v.rows), CursorX: int32(v.x), CursorY: int32(v.y),
		History: int32(len(v.hist)), Modes: v.modes, Lines: v.lines, Titles: v.titles, Bells: v.bells,
		Keys: v.keys[v.depth-1], Cursor: v.shape}
}

func (v *VT) Title(dst []byte) []byte { return append(dst, v.title...) }
