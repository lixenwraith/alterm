// Package vt is alterm's core in Go: the parser of what a program writes, the
// screen it writes to and the history its lines scroll into, behind the
// boundary of package core. It passes core/coretest's every tier; doc/core.md
// says how it parses and keeps its rows, and what they cost.
package vt

import (
	"slices"
	"unicode/utf8"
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
	padded         []bool // the row wrapped at a wide rune that did not fit, its last cell padding
	stride         int
	free           []int32
	screens        [2][]int32 // main, then the alternate from when it shows until it is erased
	scr            []int32    // the one shown
	alt            int
	spare          []int32     // the rows a scroll takes out, while it moves the rest
	blanks         []core.Cell // a row of cells erased as the pen erases them
	hist           []int32     // history's rows, the oldest at start once full
	start, limit   int

	// What a taller main screen takes back from history, by line number: nothing from
	// before cleared, its top row as it was last erased whole; and nothing from before
	// lost, its top row as it last lost rows below the cursor's, while it ends above
	// foot, the end it had then
	cleared, lost, foot uint64

	// The plane beside the pool, nil until a cell first takes an Extra: plane[r]
	// is pool row r's row of extras plus one, 0 for none, and the links the
	// extras name, by number, the newest held
	plane    []int32
	extras   []core.Extra // the plane's rows, stride each
	spares   []int32      // its rows no pool row holds
	links    []link
	lastLink uint32
	wet      core.Extra // what a cell written now takes: the ink, its color where the pen underlines
	inked    bool       // wet is not zero

	// The clusters cells name, by number less core.ClusterFirst in the order they
	// were made, each once, and where a cluster's runes are put together
	names  []string
	byName map[string]rune
	joined [runesMost*utf8.UTFMax + utf8.UTFMax]byte

	cursor
	saved    [2]cursor // what DECSC keeps, by screen
	top, bot int       // the scrolling rows, first and last
	lft, rgt int       // the side margins: the first column text keeps to, and the one past the last
	sides    bool      // DECLRMM is on, and DECSLRM sets the side margins
	tabs     []uint64
	insert   bool  // IRM: text moves the rest of its row right
	nowrap   bool  // DECAWM is off: the last column is written over
	newline  bool  // LNM: a line feed returns the carriage too
	rewrap   bool  // mode 45: a backspace goes back over a row's start to one that wraps into it
	rewrapTo bool  // mode 1045: to any row, and from the top margin to the bottom one
	shield   bool  // SPA last protected cells, not DECSCA: from every erase, not a selective one's alone
	extent   uint8 // DECSACE's: 2 where DECCARA and DECRARA change a rectangle, else the text it ends
	modes    core.Mode
	kept     uint32 // the private modes XTSAVE kept as on, a bit each as privateModes has them
	last     rune   // the last rune printed, REP's
	keys     [2][16]uint8
	depth    [2]int // the key protocol's flags on each screen's stack, the last in force
	shape    uint8
	lines    uint64
	titles   uint32
	bells    uint32
	title    []byte
	scrolled int
	replies  []byte
	buf      [64]rune // runes of one column on their way to the screen

	// The colors the program set: as Palette has them, then those of OSC 12 to 19
	// and of OSC 5, which it has not; and the selections it put
	colors  [shades + 5]uint32
	colorsN uint32
	clip    [core.Selections][]byte
	clipAt  [core.Selections]uint32
	copies  uint32

	parser
	loading *loading // while Load is given its parts
}

// cursor is where the next rune goes and how it is drawn: all DECSC keeps
type cursor struct {
	x, y     int
	wrapNext bool // the last column is written: the next rune wraps first
	origin   bool // DECOM: rows count from the top margin, the cursor kept between the margins
	pen      core.Cell
	ink      core.Extra // the link open and the underline's color SGR 58 set
	guard    bool       // DECSCA or SPA protects what is written
	g        [2]uint8   // the character sets G0 and G1 hold
	gl       uint8      // the one text is read in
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

// reset is the state a core starts in and RIS leaves, its rows, links and
// selections aside
func (v *VT) reset() {
	v.cursor = cursor{pen: core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}}
	v.saved = [2]cursor{v.cursor, v.cursor}
	v.modes, v.insert, v.nowrap, v.newline = core.ModeCursorVisible, false, false, false
	v.rewrap, v.rewrapTo, v.shield, v.extent = false, false, false, 0
	v.sides, v.top, v.bot, v.lft, v.rgt = false, 0, max(v.rows-1, 0), 0, v.cols
	v.keys, v.depth, v.shape, v.last = [2][16]uint8{}, [2]int{1, 1}, 0, 0
	v.part()
	v.unset(0, len(v.colors))
	v.setTabs()
	v.mix()
}

// Resize takes the rows below the cursor's off a screen made shorter, then the
// top ones, the main screen's into history, which a taller one takes them back
// from; a new width reflows the main screen and history, and cuts the alternate
// screen's rows
func (v *VT) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == v.cols && rows == v.rows {
		return
	}
	old, height := v.cols, v.rows
	if cols > v.stride {
		v.relayout(cols)
	}
	v.rows = rows
	for s := range v.screens {
		scr, cur := v.screens[s], &v.cursor
		if s != v.alt {
			cur = &v.saved[s] // the main screen's is what leaving the alternate one puts back
		}
		if s == 1 && len(scr) == 0 {
			break // never shown, or erased since
		}
		cur.y = min(cur.y, max(height-1, 0))
		cur.wrapNext = cur.wrapNext && cur.x == old-1 // one pending at a side margin goes with it
		n := min(height, max(rows, cur.y+1))
		if s == 0 && cols != old && old > 0 {
			v.reflow(cur, old, cols, n)
			continue
		}
		if s == 0 && n < height {
			v.lost, v.foot = v.lines, max(v.foot, v.lines+uint64(height))
		}
		for _, r := range scr[n:] {
			v.release(r)
		}
		scr = scr[:n]
		over := max(n-rows, 0)
		for _, r := range scr[:over] {
			if s == 0 {
				r = v.keep(r)
				v.scrolled++
			}
			v.release(r)
		}
		cur.y -= over
		scr = slices.Delete(scr, 0, over)
		if s == 0 {
			scr = v.recall(scr, cur, rows)
		}
		for len(scr) < rows {
			scr = append(scr, v.blankRow())
		}
		v.cut(scr, old, cols)
		v.screens[s] = scr
	}
	v.cols = cols
	v.scr = v.screens[v.alt]
	v.spare = make([]int32, rows)
	v.blanks = make([]core.Cell, cols)
	fill(v.blanks, empty)
	v.setTabs()
	if v.alt == 1 && cols != old {
		v.x, v.wrapNext = min(v.x, cols-1), false
	}
	v.top, v.bot, v.lft, v.rgt = 0, rows-1, 0, cols
	for _, r := range v.scr {
		v.changed[r] = true
	}
}

// anew is what numbering every row anew adds to each number: past every one before,
// the low half of lines counting on by how far the screen's top moves
const anew = 1 << 32

// recall takes history's newest lines back above scr, the main screen to be rows
// high, cur's row going down with them: one for each row it gains, but blank rows
// come back ahead of the lines that left before it lost rows below the cursor's.
// Every row is then numbered anew, as a line that may be written on again is no
// longer the one a client read.
func (v *VT) recall(scr []int32, cur *cursor, rows int) []int32 {
	lines, high := int64(v.lines), int64(rows)
	end := lines + int64(len(scr))
	top := max(end-high, int64(v.lost))
	top = min(top, max(end, int64(v.foot))-high)
	top = max(top, int64(v.cleared), lines-int64(len(v.hist)))
	n := int(lines - top)
	if n == 0 {
		return scr
	}
	v.lines, v.cleared, v.lost, v.foot = uint64(top)+anew, v.cleared+anew, min(v.lost, uint64(top))+anew, v.foot+anew
	v.hist, v.start = slices.Concat(v.hist[v.start:], v.hist[:v.start]), 0
	kept := len(v.hist) - n
	scr = slices.Concat(v.hist[kept:], scr)
	v.hist, v.scrolled = v.hist[:kept], 0
	cur.y += n
	return scr
}

// blankRow is a row of the pool erased empty, no wrap
func (v *VT) blankRow() int32 {
	r := v.take()
	fill(v.cells[int(r)*v.stride:][:v.stride], empty)
	v.wraps[r] = false
	return r
}

// cut cuts the rows of scr from old columns to cols, a pair the cut splits erased
func (v *VT) cut(scr []int32, old, cols int) {
	if cols >= old {
		return
	}
	for _, r := range scr {
		row := v.cells[int(r)*v.stride:][:v.stride]
		fill(row[cols:old], empty)
		mend(row[:cols], cols, empty)
		if v.planed(r) {
			ext := v.extraRow(r)
			clear(ext[cols:old])
			if row[cols-1] == empty { // what mend erased of a pair the cut split
				ext[cols-1] = core.Extra{}
			}
		}
	}
}

// reflow lays history and the main screen's rows of old columns out anew at
// v.rows rows of cols: a line's rows that wrap joined and cut again, a wide rune
// that does not fit at a row's end taken to the next. The screen shows the last
// of its first n rows, none from before it was erased whole, or keeps cur at its
// row where what follows it outgrows the screen; every row is numbered anew.
func (v *VT) reflow(cur *cursor, old, cols, n int) {
	scr := v.screens[0]
	height := len(scr)
	seq := make([]int32, 0, len(v.hist)+height)
	for i := range len(v.hist) {
		seq = append(seq, v.line(i))
	}
	seq = append(seq, scr...)
	f := flow{v: v, seq: seq, old: old, cols: cols, cy: len(v.hist) + cur.y, cx: cur.x, n: len(v.hist) + n,
		e: len(v.hist) - int(v.lines-v.cleared)}
	if cur.wrapNext {
		f.cx = old
	}
	f.walk(false)
	top := max(f.nk, f.row+1) - v.rows
	if f.row < top {
		top = f.row - min(cur.y, v.rows-1)
	}
	top = max(top, f.ek)
	f.from, f.to = max(top-v.limit, 0), min(top+v.rows, f.k)
	f.out = make([]int32, 0, f.to-f.from)
	f.walk(true)
	v.hist, v.start = append(v.hist[:0], f.out[:top-f.from]...), 0
	scr = append(scr[:0], f.out[top-f.from:]...)
	for len(scr) < v.rows {
		scr = append(scr, v.blankRow())
	}
	v.screens[0] = scr
	cur.x, cur.y, cur.wrapNext = f.x, f.row-top, f.pending
	v.lines += anew
	v.cleared, v.foot, v.scrolled = v.lines-uint64(top-f.ek), 0, 0
}

// flow cuts lines of old columns into rows of cols: it counts the rows and
// finds the cursor's place, or writes the rows from from to to
type flow struct {
	v         *VT
	seq       []int32 // the rows in order, history's then the screen's
	old, cols int
	cy, cx    int // the cursor's row in seq and its column, old for a wrap pending
	n, nk     int // the first rows of seq the screen shows the last of, and the rows they take
	e, ek     int // those from before it was last erased whole, none below 1, and the rows they take
	k, col    int // the rows ended, and the cells in the one begun
	row, x    int // the cursor's row in the new layout and its column
	pending   bool
	from, to  int
	out       []int32 // the rows written
	r         int32   // the one being written, -1 for none
	dst       []core.Cell
	ext       []core.Extra
	writing   bool
	placed    bool
	padding   bool // the row ends at a wide rune that does not fit
}

// walk cuts every line of seq into rows: it counts them and finds the cursor's
// place, or writes the rows from from to to and gives each old row back once
// it is read
func (f *flow) walk(write bool) {
	v := f.v
	f.k, f.writing = 0, write
	parted := 0 // the rows to here that no line took yet are blank, and lines of their own
	for i := 0; i < len(f.seq); {
		last := i
		if i >= parted {
			for last+1 < len(f.seq) && v.wraps[f.seq[last]] {
				last++
			}
			for parted = last + 1; last > i && f.blank(last); {
				last-- // under the line's last rune
			}
		}
		f.begin()
		at, cursor := 0, -1
		for r := i; r <= last; r++ {
			if r == f.e {
				f.ek = f.k
			}
			if r == f.n {
				f.nk = f.k + min(f.col, 1)
			}
			src, ext := f.content(r, last)
			n := len(src)
			if r == f.cy && !write {
				cursor = at + min(f.cx, n) // past the row's text, the next row's start or the line's end
			}
			for x := 0; x < n; {
				m := min(n-x, f.cols-f.col)
				if m < n-x && src[x+m-1].Attrs&terminal.AttrWide != 0 {
					m-- // the pair goes whole to the next row
				}
				switch {
				case m == 0 && f.col == 0: // no row holds a pair at one column
					x, at = x+2, at+2
					continue
				case m == 0:
					f.padding = true
					f.end(true)
					f.begin()
					continue
				}
				if cursor >= at && cursor < at+m {
					f.row, f.x, f.pending, f.placed = f.k, f.col+cursor-at, false, true
				}
				f.put(src[x:x+m], ext, x)
				f.col, x, at = f.col+m, x+m, at+m
				if f.col == f.cols && (x < n || r < last) {
					f.end(true)
					f.begin()
				}
			}
			if write {
				v.release(f.seq[r])
			}
		}
		if cursor >= 0 && !f.placed {
			f.row, f.x, f.pending, f.placed = f.k, f.col, false, true
			if f.col == f.cols {
				f.x, f.pending = f.cols-1, true
			}
		}
		f.end(false)
		i = last + 1
	}
	if f.n == len(f.seq) {
		f.nk = f.k
	}
}

// cells is row r of seq's cells
func (f *flow) cells(r int) []core.Cell { return f.v.cells[int(f.seq[r])*f.v.stride:][:f.old] }

// blank is whether row r of seq holds no rune
func (f *flow) blank(r int) bool {
	return !slices.ContainsFunc(f.cells(r), func(c core.Cell) bool { return c.Rune != 0 })
}

// content is row r of seq's cells its line holds, last the line's last row:
// all but a wide rune's padding where the line goes on with one, and up to its last
// rune where it ends; and the row's extras, nil where it has none
func (f *flow) content(r, last int) ([]core.Cell, []core.Extra) {
	v, p, row := f.v, f.seq[r], f.cells(r)
	n := f.old
	if r < last {
		if c := row[n-1]; v.padded[p] && c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 && f.cells(r + 1)[0].Attrs&terminal.AttrWide != 0 {
			n--
		}
	} else {
		for n > 0 && row[n-1].Rune == 0 && row[n-1].Attrs&terminal.AttrSpacer == 0 {
			n--
		}
	}
	if v.planed(p) {
		return row[:n], v.extraRow(p)[:n]
	}
	return row[:n], nil
}

// begin starts the next row of the new layout, a row of the pool where it is
// written
func (f *flow) begin() {
	f.col, f.r, f.dst, f.ext = 0, -1, nil, nil
	if f.writing && f.k >= f.from && f.k < f.to {
		f.r = f.v.take()
		f.dst = f.v.cells[int(f.r)*f.v.stride:][:f.v.stride]
	}
}

// put writes cells, those at x of a row whose extras are ext, at the row's end
func (f *flow) put(cells []core.Cell, ext []core.Extra, x int) {
	if f.r < 0 {
		return
	}
	copy(f.dst[f.col:], cells)
	if ext != nil {
		if f.ext == nil {
			f.ext = f.v.extraRow(f.r)
		}
		copy(f.ext[f.col:], ext[x:x+len(cells)])
	}
}

// end ends the row begun, wrapping into the next or not
func (f *flow) end(wrap bool) {
	if f.r >= 0 {
		fill(f.dst[f.col:], empty)
		f.v.wraps[f.r], f.v.padded[f.r], f.v.changed[f.r] = wrap, f.padding, true
		f.out = append(f.out, f.r)
	}
	f.k, f.padding = f.k+1, false
}

// relayout makes every row stride cells long, the cells past a row's old end
// empty, and the plane's rows with them
func (v *VT) relayout(stride int) {
	n := len(v.wraps)
	cells := make([]core.Cell, n*stride)
	for r := range n {
		row := cells[r*stride : (r+1)*stride]
		fill(row[copy(row, v.cells[r*v.stride:(r+1)*v.stride]):], empty)
	}
	if k := len(v.extras) / max(v.stride, 1); k > 0 {
		extras := make([]core.Extra, k*stride)
		for e := range k {
			copy(extras[e*stride:], v.extras[e*v.stride:(e+1)*v.stride])
		}
		v.extras = extras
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

// Replies hands over the answers gathered, and forgets them, and the storage
// of more than a few
func (v *VT) Replies(dst []byte) []byte {
	dst = append(dst, v.replies...)
	if v.replies = v.replies[:0]; cap(v.replies) > 64<<10 {
		v.replies = nil
	}
	return dst
}

// Waiting is how many bytes of answers Replies has to hand over
func (v *VT) Waiting() int { return len(v.replies) }

func (v *VT) State() core.State {
	return core.State{Cols: int32(v.cols), Rows: int32(v.rows), CursorX: int32(v.x), CursorY: int32(v.y),
		History: int32(len(v.hist)), Modes: v.modes, Lines: v.lines, Titles: v.titles, Bells: v.bells,
		Colors: v.colorsN, Copies: v.copies, Clusters: uint32(len(v.names)),
		Keys: v.keys[v.alt][v.depth[v.alt]-1], Cursor: v.shape}
}

func (v *VT) Title(dst []byte) []byte { return append(dst, v.title...) }

func (v *VT) Palette(dst []uint32) []uint32 { return append(dst[:0], v.colors[:paletteMax]...) }

func (v *VT) Clipboard(dst []byte, sel int) ([]byte, uint32) {
	if sel < 0 || sel >= core.Selections {
		return dst, 0
	}
	return append(dst, v.clip[sel]...), v.clipAt[sel]
}
