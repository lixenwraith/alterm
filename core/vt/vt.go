// Package vt is alterm's core in Go: the parser of what a program writes, the
// screen it writes to and the history its lines scroll into, behind the
// boundary of package core. It passes core/coretest's every tier; doc/core.md
// says how it parses and keeps its rows, and what they cost.
package vt

import (
	"math"
	"slices"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// VT is a core.Core
type VT struct {
	cols, rows int

	// Both screens' rows lie in one pool: row r is the stride cells from r*stride,
	// or its text in their place, and slot r what is known of it. A screen is the
	// list of its rows' numbers top to bottom, so a scroll moves numbers alone.
	cells    []core.Cell
	slots    []slot
	stride   int
	textRoom int // the bytes a row's text may take
	free     []int32
	screens  [2][]int32 // main, then the alternate from when it shows until it is erased
	scr      []int32    // the one shown
	alt      int
	spare    []int32     // the rows a scroll takes out, while it moves the rest
	blanks   []core.Cell // a row of cells erased as the pen erases them
	hist     history
	limit    int    // the lines it holds at most
	packed   []byte // a row on its way there
	past     past   // nil but in a core of the tests, whose limit is 0

	// What a taller main screen takes back from history, by line number: nothing from
	// before cleared, its top row as it was last erased whole; and nothing from before
	// lost, its top row as it last lost rows below the cursor's, while it ends above
	// foot, the end it had then
	cleared, lost, foot uint64

	// The plane beside the pool, nil until a cell first takes an Extra: its rows,
	// of which a slot names its own, and the links the extras name, by number, the
	// newest held
	extras   []core.Extra // the plane's rows, stride each
	spares   []int32      // those no pool row holds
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
	depth    [2]int   // the key protocol's flags on each screen's stack, the last in force
	shape    [2]uint8 // the cursor's as DECSCUSR asked for it, by screen: the alternate one shows with the main one's
	lines    uint64
	titles   uint32
	bells    uint32
	title    []byte
	scrolled int
	replies  []byte
	buf      [64]rune // runes of one column on their way to the screen

	// The colors the program set: as Palette has them, then those of OSC 12 to 19
	// and of OSC 5, which it has not; and the selections it put
	colors  [core.ColorsLen]uint32
	colorsN uint32
	clip    [core.Selections][]byte
	clipAt  [core.Selections]uint32
	copies  uint32

	// What Own told, whether it did, and mode 2031, by which the program is told as those colors
	// change; and the questions for a selection: how many, and each of the last eight by its
	// number, 0 once it is answered
	owns    [core.ColorsLen]uint32
	may     uint8
	owned   bool
	notices bool
	asks    uint32
	asked   [asksHeld]question

	parser
	loading *loading // while Load is given its parts

	// What a shell said: its marks by screen, and whether there ever was one; the last
	// one's kind, the commands begun and the last one's status as statusOf has it; the
	// directory OSC 7 told, and how often it did; and the lines of its commands
	marksOf        [2][]mark
	marked         bool
	lastMark       uint8
	status         uint16
	commands, dirs uint32
	dir            []byte
	told           []told
	toldSize       int

	// The lines that its editor said it holds, how many and the last of them, each by its number
	edits  uint32
	edited [core.EditsHeld]edit

	widths []former // those the main screen had, for the numbers its lines had then,
	since  uint32   // and the first numbering of the one it has
}

// past keeps every line that leaves the main screen as cells, in the place of history: the
// tests' own, for what is packed to be held to
type past interface {
	keep(r int32) // row r of the pool leaves, as the newest line,
	unwrap()      // that goes on in the screen no longer,
	clear()       // and none is held any more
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
	v.rewrap, v.rewrapTo, v.shield, v.extent, v.notices = false, false, false, 0, false
	v.sides, v.top, v.bot, v.lft, v.rgt = false, 0, max(v.rows-1, 0), 0, v.cols
	v.keys, v.depth, v.shape, v.last = [2][16]uint8{}, [2]int{1, 1}, [2]uint8{}, 0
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
		if v.marked {
			v.unmarkRows(s, n, height)
		}
		for _, r := range scr[n:] {
			v.release(r)
		}
		scr = scr[:n]
		over := max(n-rows, 0)
		for _, r := range scr[:over] {
			if s == 0 {
				v.keep(r)
				v.scrolled++
			}
			v.release(r)
		}
		cur.y -= over
		scr = slices.Delete(scr, 0, over)
		if s == 0 {
			scr = v.recall(scr, cur, rows)
		} else if v.marked {
			v.remark(1, 0, height, func(y, x int) (int, int, bool) { return y - over, x, y >= over && x <= cols })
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
	v.touch(0, rows-1)
	if len(v.widths) > 0 {
		v.lift()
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
	top = max(top, int64(v.cleared), lines-int64(v.hist.n))
	n := int(lines - top)
	if n == 0 {
		return scr
	}
	v.lines, v.cleared, v.lost, v.foot = uint64(top)+anew, v.cleared+anew, min(v.lost, uint64(top))+anew, v.foot+anew
	scr = slices.Insert(scr, 0, make([]int32, n)...)
	for i := n - 1; i >= 0; i-- {
		scr[i] = v.take()
		v.unkeep(scr[i], v.hist.row(v.hist.n-1))
		v.hist.pop()
	}
	v.scrolled = 0
	cur.y += n
	return scr
}

// blankRow is a row of the pool erased empty, no wrap
func (v *VT) blankRow() int32 {
	r := v.take()
	v.slots[r] = blankText
	return r
}

// cut cuts the rows of scr from old columns to cols, a pair the cut splits erased
func (v *VT) cut(scr []int32, old, cols int) {
	if cols >= old {
		return
	}
	for _, r := range scr {
		row := v.cellsOf(r)
		clearCells(row[cols:old])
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
	held := v.hist.n
	f := flow{v: v, old: old, cols: cols, held: held, cy: held + cur.y, cx: cur.x, n: held + n, e: held - int(v.lines-v.cleared),
		cells: make([]core.Cell, old), hist: history{spares: v.hist.spares}}
	f.marks, v.marksOf[0] = v.marksOf[0][v.seek(0, -held, 0):], nil
	v.hist.spares = nil
	if cur.wrapNext {
		f.cx = old
	}
	for _, r := range v.screens[0] { // its rows are history's newest till they are cut
		v.packed = v.pack(v.packed[:0], r, old)
		v.hist.add(v.packed)
		v.release(r)
	}
	f.rows, f.bases = v.hist.n, v.leave(old, held)
	let := v.hist.letGo()
	f.walk(false)
	top := max(f.nk, f.row+1) - v.rows
	if f.row < top {
		top = f.row - min(cur.y, v.rows-1)
	}
	top = max(top, f.ek)
	f.from, f.top, f.to = max(top-v.limit, 0), top, min(top+v.rows, f.k)
	f.scr = v.screens[0][:0]
	f.walk(true)
	v.hist, v.hist.let = f.hist, let+uint64(f.from)
	v.hist.trim()
	for len(f.scr) < v.rows {
		f.scr = append(f.scr, v.blankRow())
	}
	v.screens[0] = f.scr
	cur.x, cur.y, cur.wrapNext = f.x, f.row-top, f.pending
	v.marksOf[0] = tidy(f.moved, uint32(v.lines))
	v.lines += anew
	v.cleared, v.foot, v.scrolled = v.lines-uint64(top-f.ek), 0, 0
	for i := range f.bases {
		if f.bases[i].row -= f.from; i >= f.based { // of a row there is none of
			f.bases[i].row = -1
		}
	}
	v.rebase(f.bases, cols)
}

// flow cuts lines of old columns, the packed rows of a history, into rows of cols: it counts
// the rows and finds the cursor's place, or writes the rows from from to to, those before top
// packed for the history that takes its place and the rest for the screen
type flow struct {
	v             *VT
	old, cols     int
	rows, gone    int // the rows there were, and those of them let go of, once read
	held          int // the first of them that was the screen's
	cy, cx        int // the cursor's row of them and its column, old for a wrap pending
	n, nk         int // the first of them the screen shows the last of, and the rows they take
	e, ek         int // those from before it was last erased whole, none below 1, and the rows they take
	k, col        int // the rows ended, and the cells in the one begun
	row, x        int // the cursor's row in the new layout and its column
	pending       bool
	from, top, to int
	hist          history // the rows written, those before top
	scr           []int32 // and the rest
	cells         []core.Cell
	extras        []core.Extra // what a row read is unpacked to
	r             int32        // the row being written, -1 for none
	dst           []core.Cell
	ext           []core.Extra
	writing       bool
	placed        bool
	padding       bool   // the row ends at a wide rune that does not fit
	marks, moved  []mark // those of the rows not read yet, and those of the rows written
	due           []mark // those read and not written: line is the cells of its line ahead of each
	bases         []base // the rows that widths go on from, those there were as the rows are counted, and those there are behind that
	based         int
}

// walk cuts every line into rows: it counts them and finds the cursor's place, or writes the
// rows from from to to and lets go of each old row once it is read
func (f *flow) walk(write bool) {
	f.k, f.writing = 0, write
	parted := 0 // the rows to here that no line took yet are blank, and lines of their own
	for i := 0; i < f.rows; {
		for ; !write && f.based < len(f.bases) && f.bases[f.based].row <= i; f.based++ {
			if b := &f.bases[f.based]; b.row == i { // which began a line, and does
				b.row = f.k
			} else {
				b.row = -1
			}
		}
		if i != f.cy && f.whole(i) {
			i++
			continue
		}
		last := i
		if i >= parted {
			for last+1 < f.rows && f.at(last)[0]&markWraps != 0 {
				last++
			}
			for parted = last + 1; last > i && f.blank(last); {
				last-- // under the line's last rune
			}
		}
		f.begin()
		at, cursor := 0, -1
		f.due = f.due[:0]
		for r := i; r <= last; r++ {
			if r == f.e {
				f.ek = f.k
			}
			if r == f.n {
				f.nk = f.k + min(f.col, 1)
			}
			src, ext := f.content(r, last)
			n := len(src)
			if write {
				f.readMarks(r, n, at)
			}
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
				f.writeMarks(at, m)
				f.put(src[x:x+m], ext, x)
				f.col, x, at = f.col+m, x+m, at+m
				if f.col == f.cols && (x < n || r < last) {
					f.end(true)
					f.begin()
				}
			}
			f.read()
		}
		if cursor >= 0 && !f.placed {
			f.row, f.x, f.pending, f.placed = f.k, f.col, false, true
			if f.col == f.cols {
				f.x, f.pending = f.cols-1, true
			}
		}
		f.writeMarks(at, math.MaxInt)
		f.end(false)
		i = last + 1
	}
	if f.n == f.rows {
		f.nk = f.k
	}
}

// readMarks has the marks of row r wait for the cells of its line, n of them the row's, behind at
// others: one past the row's text goes to its end, as the cursor does
func (f *flow) readMarks(r, n, at int) {
	base := uint32(f.v.lines) - uint32(f.held)
	for ; len(f.marks) > 0 && f.marks[0].line-base == uint32(r); f.marks = f.marks[1:] {
		m := f.marks[0]
		m.line = uint32(at + min(int(m.x), n))
		f.due = append(f.due, m)
	}
}

// writeMarks puts the marks that wait where the next n cells of the line go, those behind at
func (f *flow) writeMarks(at, n int) {
	for ; len(f.due) > 0 && int(f.due[0].line)-at < n; f.due = f.due[1:] {
		m := f.due[0]
		if x := f.col + max(int(m.line)-at, 0); f.k >= f.from && f.k < f.to {
			f.moved = append(f.moved, mark{uint32(f.v.lines) + uint32(f.k-f.top), m.n, uint16(min(x, f.cols, cellMost)), m.what})
		}
	}
}

// at is row r of those there were, a packed one
func (f *flow) at(r int) []byte { return f.v.hist.row(r - f.gone) }

// read lets go of the oldest row held once it was written, its block for what is written next
func (f *flow) read() {
	if !f.writing {
		return
	}
	h := &f.v.hist
	h.drop()
	if f.gone++; len(h.spares) > 0 {
		f.hist.spares, h.spares = append(f.hist.spares, h.spares...), h.spares[:0]
	}
}

// whole takes row i as it is, where its line is that row alone, fits the new width and ends
// in a rune: its bytes are the new row's. Most lines of a long history are such.
func (f *flow) whole(i int) bool {
	p := f.at(i)
	if p[0] != 0 || packedCells(p) > f.cols || !full(p) {
		return false
	}
	if i == f.e {
		f.ek = f.k
	}
	if i == f.n {
		f.nk = f.k
	}
	if f.writing {
		f.due, f.col = f.due[:0], 0
		f.readMarks(i, packedCells(p), 0)
		f.writeMarks(0, math.MaxInt)
		switch {
		case f.k < f.from:
		case f.k < f.top:
			f.hist.add(p)
		case f.k < f.to:
			f.scr = append(f.scr, f.v.take())
			f.v.unkeep(f.scr[len(f.scr)-1], p)
		}
		f.read()
	}
	f.k++
	return true
}

// blank is whether row r holds no rune
func (f *flow) blank(r int) bool {
	unpack(f.cells, f.at(r))
	return !slices.ContainsFunc(f.cells, func(c core.Cell) bool { return c.Rune != 0 })
}

// content is row r's cells its line holds, last the line's last row: all but a wide
// rune's padding where the line goes on with one, and up to its last rune where it
// ends; and the row's extras, nil where it has none
func (f *flow) content(r, last int) ([]core.Cell, []core.Extra) {
	p, row := f.at(r), f.cells
	ext := unpack(row, p)
	n := f.old
	if r < last {
		if c := row[n-1]; p[0]&markPadded != 0 && c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 && paired(f.at(r+1)) {
			n--
		}
	} else {
		for n > 0 && row[n-1].Rune == 0 && row[n-1].Attrs&terminal.AttrSpacer == 0 {
			n--
		}
	}
	if p[0]&markPlaned == 0 {
		return row[:n], nil
	}
	if f.extras == nil {
		f.extras = make([]core.Extra, f.old)
	}
	unpackExtras(f.extras, ext)
	return row[:n], f.extras[:n]
}

// begin starts the next row of the new layout, a row of the pool where it is
// written
func (f *flow) begin() {
	f.col, f.r, f.dst, f.ext = 0, -1, nil, nil
	if f.writing && f.k >= f.from && f.k < f.to {
		f.r = f.v.take()
		f.dst = f.v.cells[int(f.r)*f.v.stride:][:f.v.stride]
		f.v.slots[f.r] = slot{}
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
	if v := f.v; f.r >= 0 {
		s := &v.slots[f.r]
		if s.n, s.pairs = int32(f.col), true; wrap {
			s.ends = markWraps
		}
		if wrap && f.padding {
			s.ends |= markPadded
		}
		if f.k < f.top {
			v.packed = v.pack(v.packed[:0], f.r, f.cols)
			f.hist.add(v.packed)
			v.release(f.r)
		} else {
			clearCells(f.dst[f.col:])
			f.scr = append(f.scr, f.r)
		}
	}
	f.k, f.padding = f.k+1, false
}

// relayout makes every row stride cells long, the cells past a row's old end
// empty, and the plane's rows with them
func (v *VT) relayout(stride int) {
	n := len(v.slots)
	cells := make([]core.Cell, n*stride)
	for r := range n {
		row := cells[r*stride : (r+1)*stride]
		clearCells(row[copy(row, v.cells[r*v.stride:(r+1)*v.stride]):])
	}
	if k := len(v.extras) / max(v.stride, 1); k > 0 {
		extras := make([]core.Extra, k*stride)
		for e := range k {
			copy(extras[e*stride:], v.extras[e*v.stride:(e+1)*v.stride])
		}
		v.extras = extras
	}
	v.cells = cells
	v.setStride(stride)
}

func (v *VT) setStride(stride int) {
	v.stride, v.textRoom = stride, min(cellSize*stride, textMost)
}

// setTabs puts a stop at every eighth column, and none elsewhere
func (v *VT) setTabs() {
	v.tabs = bitset(v.tabs, v.cols)
	for x := 8; x < v.cols; x += 8 {
		v.tabs[x>>6] |= 1 << (x & 63)
	}
}

func fill(cells []core.Cell, c core.Cell) {
	w, cw := lies(cells), lies(unsafe.Slice(&c, 1))[0]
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

// Rows copies n rows from row y on, history's below 0
func (v *VT) Rows(dst []core.Cell, y, n int) {
	for i := range n {
		row, out := y+i, dst[i*v.cols:(i+1)*v.cols]
		var r int32
		switch {
		case uint(row) < uint(v.rows):
			r = v.scr[row]
		case row < 0 && row >= -v.hist.n:
			unpack(out, v.hist.row(v.hist.n+row))
			continue
		case v.isBehind(row):
			r = v.screens[0][row-core.Behind]
		default:
			clearCells(out)
			continue
		}
		if v.slots[r].text == 0 || !v.readText(out, r) {
			copy(out, v.cells[int(r)*v.stride:])
		}
	}
}

// isBehind is whether row is one of the main screen's behind the alternate one, as core.Behind has them
func (v *VT) isBehind(row int) bool {
	return row >= core.Behind && row < core.Behind+v.rows && v.alt == 1
}

// Wraps marks the rows whose text goes on in the row below
func (v *VT) Wraps(dst []uint64, y, n int) []uint64 {
	dst = v.marks(bitset(dst, n), y, n, markWraps)
	for i := max(-y, 0); i < min(n, v.rows-y); i++ {
		if v.slots[v.scr[y+i]].ends != 0 {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	for i := max(core.Behind-y, 0); i < n && v.isBehind(y+i); i++ {
		if v.slots[v.screens[0][y+i-core.Behind]].ends != 0 {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

// marks sets a bit of dst for each row of history that has mark, of the n from row y on
func (v *VT) marks(dst []uint64, y, n int, mark byte) []uint64 {
	for i := max(-v.hist.n-y, 0); i < min(n, -y); i++ {
		if v.hist.row(v.hist.n + y + i)[0]&mark != 0 {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

// Damage hands over the rows changed and the lines scrolled, and forgets both
func (v *VT) Damage(dst []uint64) ([]uint64, int) {
	dst = bitset(dst, v.rows)
	for y, r := range v.scr {
		if s := &v.slots[r]; s.changed {
			dst[y>>6] |= 1 << (y & 63)
			s.changed = false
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
	asked := uint8(0)
	for i := range min(v.asks, asksHeld) {
		if v.asked[(v.asks-i)%asksHeld].selection() == core.SelPrimary {
			asked |= 1 << i
		}
	}
	return core.State{Asks: v.asks, Asked: asked, Cols: int32(v.cols), Rows: int32(v.rows), CursorX: int32(v.x), CursorY: int32(v.y),
		History: int32(v.hist.n), Modes: v.modes, Lines: v.lines, Titles: v.titles, Bells: v.bells,
		Colors: v.colorsN, Copies: v.copies, Clusters: uint32(len(v.names)),
		Commands: v.commands, Dirs: v.dirs, Status: int32(v.status) - 1, Mark: v.lastMark,
		Keys: v.keys[v.alt][v.depth[v.alt]-1], Cursor: v.shape[v.alt], CursorColor: v.colors[paletteMax], Edits: v.edits}
}

func (v *VT) Title(dst []byte) []byte { return append(dst, v.title...) }

func (v *VT) Palette(dst []uint32) []uint32 { return append(dst[:0], v.colors[:paletteMax]...) }

func (v *VT) Clipboard(dst []byte, sel int) ([]byte, uint32) {
	if sel < 0 || sel >= core.Selections {
		return dst, 0
	}
	return append(dst, v.clip[sel]...), v.clipAt[sel]
}
