package vt

import (
	"sync"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// erased is a cell as the pen erases it: no rune, on the pen's background, in
// the terminal's own foreground
func (v *VT) erased() core.Cell {
	return core.Cell{Bg: v.pen.Bg, Attrs: v.pen.Attrs&terminal.AttrBgColor | terminal.AttrFgDefault}
}

// blank is cells from to to of a row erased as the pen erases them
func (v *VT) blank(from, to int) []core.Cell {
	if e := v.erased(); v.blanks[0] != e {
		fill(v.blanks, e)
	}
	return v.blanks[from:to]
}

// touch marks rows first to last changed
func (v *VT) touch(first, last int) {
	for _, r := range v.scr[first : last+1] {
		v.slots[r].changed = true
	}
}

// recycle erases row r whole, for a row a scroll brings in: text again, with none yet
// but where the pen erases in a color
func (v *VT) recycle(r int32) {
	v.unplane(r)
	s := &v.slots[r]
	*s = blankText
	s.changed = true
	if e := v.erased(); e != empty && !v.blankTo(r, s, v.cols, styleOf(&e)) {
		copy(v.cellsOf(r), v.blank(0, v.cols))
		s.n = int32(v.cols)
	}
}

// take is a row no screen holds, the pool grown where none is
func (v *VT) take() int32 {
	if len(v.free) == 0 {
		v.grow()
	}
	r := v.free[len(v.free)-1]
	v.free = v.free[:len(v.free)-1]
	return r
}

// grow doubles the pool, up to the rows of both screens and one that a reflow writes
func (v *VT) grow() {
	n := len(v.slots)
	v.pool(max(min(max(2*n, n+v.rows), 2*v.rows+1), n+1))
}

// pool makes the pool m rows, more than it is, the new ones free
func (v *VT) pool(m int) {
	n := len(v.slots)
	cells := make([]core.Cell, m*v.stride) // zero as it comes, where Grow writes it all once more
	copy(cells, v.cells)
	v.cells = cells
	v.slots = append(v.slots, make([]slot, m-n)...)
	for r := m - 1; r >= n; r-- {
		v.free = append(v.free, int32(r))
	}
}

// keep has history take row r as its newest line, in the place of its oldest once it is
// full, where it keeps any
func (v *VT) keep(r int32) {
	v.lines++
	if v.limit == 0 {
		if v.past != nil {
			v.past.keep(r)
		}
		return
	}
	if v.hist.n == v.limit {
		v.hist.drop()
	}
	if s := &v.slots[r]; s.text != 0 && s.plane == 0 {
		v.hist.add(s.packed(v.room(r)))
		return
	}
	v.packed = v.pack(v.packed[:0], r, v.cols)
	v.hist.add(v.packed)
}

// unkeep makes row r of the pool of p, a line of history
func (v *VT) unkeep(r int32, p []byte) {
	ext := unpack(v.cells[int(r)*v.stride:][:v.stride], p)
	v.slots[r] = slot{n: int32(packedCells(p)), pairs: true, ends: p[0] & (markWraps | markPadded)}
	if p[0]&markPlaned != 0 {
		unpackExtras(v.extraRow(r)[:v.cols], ext)
	}
}

// scrollUp moves rows top+n to bot up n and brings in n erased rows at bot. Rows
// leaving the main screen's top go to history where keep says so, and its every
// row moving so is a scroll, not changed rows.
func (v *VT) scrollUp(top, bot, n int, keep bool) {
	n = min(n, bot-top+1)
	if v.narrow() {
		v.shiftRows(top, bot, n)
		return
	}
	keep = keep && top == 0 && v.alt == 0
	gone := v.spare[:n]
	for i, r := range v.scr[top : top+n] {
		gone[i] = r // mostly one row, which costs less than a call of copy
	}
	copy(v.scr[top:], v.scr[top+n:bot+1])
	for i, r := range gone {
		if keep {
			v.keep(r)
		}
		v.recycle(r)
		v.scr[bot-n+1+i] = r
	}
	if keep && bot == v.rows-1 {
		v.scrolled += n
		return
	}
	v.touch(top, bot)
	if !keep { // rows sent to history go on in those left
		v.unwrap(top)
	}
	if v.marked && keep { // the rows below are other lines now
		v.remark(0, bot+1-n, v.rows-1-n, func(y, x int) (int, int, bool) { return y + n, x, true })
	} else if v.marked {
		v.scrollMarks(top, bot, -n)
	}
}

// scrollDown moves rows top to bot-n down n and brings in n erased rows at top
func (v *VT) scrollDown(top, bot, n int) {
	n = min(n, bot-top+1)
	if v.narrow() {
		v.shiftRows(top, bot, -n)
		return
	}
	gone := v.spare[:n]
	copy(gone, v.scr[bot-n+1:bot+1])
	copy(v.scr[top+n:], v.scr[top:bot-n+1])
	for i, r := range gone {
		v.recycle(r)
		v.scr[top+i] = r
	}
	v.touch(top, bot)
	v.unwrap(top)
	if v.marked {
		v.scrollMarks(top, bot, n)
	}
}

// unwrap ends the wrap of the row above row y, history's newest above the main
// screen's first: the row its text went on in was erased whole, or is another now
func (v *VT) unwrap(y int) {
	if y > 0 {
		v.slots[v.scr[y-1]].ends = 0
	} else if n := v.hist.n; n > 0 && v.alt == 0 {
		v.hist.row(n - 1)[0] &^= markWraps
	} else if v.past != nil && v.alt == 0 {
		v.past.unwrap()
	}
}

// narrow is whether the side margins keep text to fewer columns than the
// screen's: read once a line, so by one bit where DECLRMM is off, as inside is
func (v *VT) narrow() bool { return v.sides && v.rgt-v.lft < v.cols }

// inside is whether the cursor is between the side margins
func (v *VT) inside() bool { return !v.sides || v.x >= v.lft && v.x < v.rgt }

// end is the column past the last one the cursor's text takes: the right
// margin's, or the screen's from past it
func (v *VT) end() int {
	if v.sides && v.x < v.rgt {
		return v.rgt
	}
	return v.cols
}

// shiftRows moves the cells between the side margins of rows top to bot up n
// rows, or down where n is negative, and erases the rows' left behind. No row it
// moves a part of wraps any longer.
func (v *VT) shiftRows(top, bot, n int) {
	if v.marked { // ahead of the erases, which would take those that move
		v.remark(v.alt, top, bot, func(y, x int) (int, int, bool) {
			if !v.between(x) {
				return y, x, true
			}
			return y - n, x, y-n >= top && y-n <= bot
		})
	}
	first, last, step := top, bot, 1
	if n < 0 {
		first, last, step = bot, top, -1
	}
	for y := first; y != last+step; y += step {
		v.slots[v.scr[y]].ends = 0
		if from := y + n; from >= top && from <= bot {
			v.copyCells(y, v.lft, from, v.lft, v.rgt-v.lft)
		} else {
			v.erase(y, v.lft, v.rgt)
		}
	}
}

// split erases the pair column x of row y begins in the middle of
func (v *VT) split(y, x int) {
	if x < v.cols && v.slots[v.scr[y]].pairs && v.read(y)[x].Attrs&terminal.AttrSpacer != 0 {
		v.erase(y, x-1, x+1)
	}
}

// shiftColumns moves the cells from column x to the right margin, of the rows
// between the margins, n columns right, or left where n is negative, with the
// cursor between them too
func (v *VT) shiftColumns(x, n int) {
	if v.y < v.top || v.y > v.bot || !v.inside() {
		return
	}
	for y := v.top; y <= v.bot; y++ {
		if n > 0 {
			v.insertCells(y, x, n)
		} else {
			v.deleteCells(y, x, -n)
		}
	}
}

// lineFeed moves down a row, scrolling what is between the margins up at the
// bottom one
func (v *VT) lineFeed() {
	switch v.wrapNext = false; {
	case v.y == v.bot:
		if v.inside() {
			v.scrollUp(v.top, v.bot, 1, true)
		}
	case v.y < v.rows-1:
		v.y++
	}
}

// reverseIndex moves up a row, scrolling what is between the margins down at
// the top one
func (v *VT) reverseIndex() {
	switch v.wrapNext = false; {
	case v.y == v.top:
		if v.inside() {
			v.scrollDown(v.top, v.bot, 1)
		}
	case v.y > 0:
		v.y--
	}
}

// up and down move the cursor n rows, no further than the margin ahead of it
func (v *VT) up(n int)   { v.moveTo(v.x, max(v.y-n, v.within(v.top, 0, v.y >= v.top))) }
func (v *VT) down(n int) { v.moveTo(v.x, min(v.y+n, v.within(v.bot, v.rows-1, v.y <= v.bot))) }

// carriageReturn moves to the left margin, or from left of it to the first
// column, which origin mode keeps the cursor from
func (v *VT) carriageReturn() {
	x := 0
	if v.sides && (v.origin || v.x >= v.lft) {
		x = v.lft
	}
	v.x, v.wrapNext = x, false
}

// back moves the cursor n columns left, no further than the left margin from
// right of it. Reverse wraparound goes on from the right margin of the row
// above, where that wraps into the row or mode 1045 takes any, and spends a
// column on a wrap pending.
func (v *VT) back(n int) {
	lft := v.within(v.lft, 0, v.x >= v.lft)
	over := !v.nowrap && (v.rewrap || v.rewrapTo)
	if over && v.wrapNext {
		n--
	}
	for v.wrapNext = false; over && v.x-n < lft; {
		if !v.rewrapTo && (v.y == 0 || v.slots[v.scr[v.y-1]].ends == 0) {
			break
		}
		n -= v.x - lft + 1
		if v.x = v.rgt - 1; v.rewrapTo && (v.y == v.top || v.y == 0) {
			v.y = v.bot
			n %= (v.bot - v.top + 1) * (v.rgt - lft) // each time round ends where it began
		} else {
			v.y--
		}
	}
	v.x = max(v.x-n, lft)
}

// wrap takes the cursor to the left margin of the next row, the row it leaves
// wrapping where text took the screen's width: ends is markWraps, and markPadded with it where a
// wide rune did not fit
func (v *VT) wrap(ends uint8) {
	if s := &v.slots[v.scr[v.y]]; v.x == v.cols-1 && !v.narrow() {
		s.ends = ends
	}
	if v.marked {
		v.wrapMarked()
		return
	}
	v.lineFeed()
	v.x = v.lft
}

// mend erases what the boundary before column x leaves of a pair: a wide rune
// with no spacer after it, a spacer with no wide rune before it
func mend(row []core.Cell, x int, e core.Cell) {
	if x > 0 && row[x-1].Attrs&terminal.AttrWide != 0 && (x == len(row) || row[x].Attrs&terminal.AttrSpacer == 0) {
		row[x-1] = e
	}
	if x < len(row) && row[x].Attrs&terminal.AttrSpacer != 0 && (x == 0 || row[x-1].Attrs&terminal.AttrWide == 0) {
		row[x] = e
	}
}

// text writes p's runes of one column from the cursor on, wrapping where a row
// fills to the right margin, or to the screen's edge from past it; with DECAWM
// off what passes that is written over the last column before it
func text[T byte | rune](v *VT, p []T) {
	for len(p) > 0 {
		if v.wrapNext {
			v.wrap(markWraps)
		}
		x, end, now, r := v.x, v.end(), p, v.scr[v.y]
		if x+len(p) > end {
			now = p[:end-x]
		}
		s := &v.slots[r]
		if s.changed, v.last = true, rune(now[len(now)-1]); s.text == 0 || !add(v, r, s, x, now) {
			put(v, r, s, x, now)
		} else if v.inked || s.plane != 0 {
			fillExtras(v.extraRow(r)[x:x+len(now)], v.wet)
		}
		if v.x = x + len(now); v.x < end { // there was room for all of p
			return
		}
		v.x, v.wrapNext = end-1, !v.nowrap
		p = p[len(now):]
	}
}

// put writes p's runes in the pen's style at column x of the cursor's row, r of the
// pool and s its slot, as cells
func put[T byte | rune](v *VT, r int32, s *slot, x int, p []T) {
	if s.text != 0 {
		v.lay(r)
	}
	at, to := int(r)*v.stride, x+len(p)
	if from := max(x, v.lft); v.insert && from < to { // left of the margin it writes over what is there
		v.insertCells(v.y, from, to-from)
	}
	s.n = max(s.n, int32(to))
	st, out := v.style(), lies(v.cells[at+x:at+to])
	for len(p) >= 8 && len(out) >= 8 {
		o, q := (*[8]laid)(out), (*[8]T)(p)
		o[0].set(uint32(q[0]), st)
		o[1].set(uint32(q[1]), st)
		o[2].set(uint32(q[2]), st)
		o[3].set(uint32(q[3]), st)
		o[4].set(uint32(q[4]), st)
		o[5].set(uint32(q[5]), st)
		o[6].set(uint32(q[6]), st)
		o[7].set(uint32(q[7]), st)
		out, p = out[8:], p[8:]
	}
	for i := range out {
		out[i].set(uint32(p[i]), st)
	}
	if s.pairs || s.plane != 0 || v.inked {
		v.wrote(r, x, to)
	}
}

// wrote ends a write to the cells from x to to of pool row r: what it left of a pair is
// erased, and the cells take what one written now does past its twelve bytes
func (v *VT) wrote(r int32, x, to int) {
	row, e := v.cells[int(r)*v.stride:][:v.cols], v.erased()
	mend(row, x, e)
	mend(row, to, e)
	if v.inked || v.planed(r) {
		v.paint(r, row, x, to-x)
	}
}

// style is the pen's, that of a cell written now
func (v *VT) style() uint64 { return styleOf(&v.pen) }

// translated writes p, printable ASCII, as the character set in force shows it
func (v *VT) translated(p []byte) {
	set := &sets[v.g[v.gl]]
	for len(p) > 0 {
		k := min(len(p), len(v.buf))
		for i, b := range p[:k] {
			v.buf[i] = set[b-' ']
		}
		text(v, v.buf[:k])
		p = p[k:]
	}
}

// wide writes r, a rune two columns wide, at the cursor in the pen's style:
// the rune and its spacer, wrapping first where one column is left
func (v *VT) wide(r rune) {
	if v.cols < 2 {
		return
	}
	if v.wrapNext {
		v.wrap(markWraps)
	}
	end := v.end()
	if v.x == end-1 {
		if v.nowrap {
			return
		}
		padded := int(v.slots[v.scr[v.y]].n) <= v.x
		if !padded {
			last := v.read(v.y)[v.x]
			padded = last.Rune == 0 && last.Attrs&terminal.AttrSpacer == 0
		}
		ends := uint8(markWraps)
		if padded {
			ends |= markPadded
		}
		v.wrap(ends)
		end = v.rgt
	}
	at, x := v.scr[v.y], v.x
	s := &v.slots[at]
	s.changed, v.last = true, r
	if s.text != 0 && v.addPair(at, s, x, r) {
		if v.inked || s.plane != 0 {
			fillExtras(v.extraRow(at)[x:x+2], v.wet)
		}
	} else {
		if v.insert {
			v.insertCells(v.y, x, 2)
		}
		cells, st := lies(v.cellsOf(at)[x:x+2]), v.style()
		s.n, s.pairs = max(s.n, int32(x+2)), true
		cells[0].set(uint32(r), st|styleWide)
		cells[1].set(0, st|styleSpacer)
		v.wrote(at, x, x+2)
	}
	if x+2 < end {
		v.x = x + 2
	} else {
		v.x, v.wrapNext = end-1, !v.nowrap
	}
}

// widths holds the columns each rune of the basic plane takes, two bits a rune,
// read from terminal's table, which a cell is drawn by, the first time one is
// asked for
var (
	widthsOnce sync.Once
	widths     [1 << 14]uint8
)

// width is the columns r takes: 0 for one that joins the cell before, a skin
// tone among them, which takes its own two after no emoji
func width(r rune) int {
	switch {
	case r < 0x7f:
		return 1
	case r >= 0x10000:
		if toned(r) {
			return 0
		}
		return terminal.RuneWidth(r)
	}
	widthsOnce.Do(func() {
		for r := range rune(0x10000) {
			widths[r>>2] |= uint8(terminal.RuneWidth(r)) << (r & 3 * 2)
		}
	})
	return int(widths[r>>2] >> (r & 3 * 2) & 3)
}

// repeat writes the last rune written n times more, no more than fill the screen
func (v *VT) repeat(n int) {
	switch n = min(n, v.cols*v.rows); {
	case v.last == 0:
	case width(v.last) == 1:
		run := v.buf[:min(n, len(v.buf))]
		for i := range run {
			run[i] = v.last
		}
		for ; n > 0; n -= len(run) {
			text(v, run[:min(n, len(run))])
		}
	default:
		for range n {
			v.wide(v.last)
		}
	}
}

// insertCells puts n erased cells at column x of row y, moving the rest up to
// the right margin right and off it; at a column no margin takes, nothing
func (v *VT) insertCells(y, x, n int) {
	if x < v.lft || x >= v.rgt {
		return
	}
	v.split(y, v.rgt)
	row := v.row(y)
	n = min(n, v.rgt-x)
	if v.marked {
		v.moveMarks(y, x, n)
	}
	copy(row[x+n:v.rgt], row[x:])
	copy(row[x:x+n], v.blank(x, x+n))
	e := v.erased()
	mend(row, x, e)
	mend(row, x+n, e)
	mend(row, v.rgt, e)
	r := v.scr[y]
	if v.planed(r) {
		ext := v.extraRow(r)[:v.cols]
		copy(ext[x+n:v.rgt], ext[x:])
		clear(ext[x : x+n])
		v.unmend(row, ext, x, x+n)
		v.unmend(row, ext, v.rgt, v.cols)
	}
	v.slots[r].changed = true
}

// deleteCells takes n cells out at column x of row y, moving the rest up to the
// right margin left and bringing in erased cells there; taking every cell out
// erases the row whole
func (v *VT) deleteCells(y, x, n int) {
	if x < v.lft || x >= v.rgt {
		return
	}
	if n = min(n, v.rgt-x); n == v.cols {
		v.erase(y, 0, n)
		return
	}
	v.split(y, v.rgt)
	if v.marked {
		v.moveMarks(y, x, -n)
	}
	row, e := v.row(y), v.erased()
	// Asked ahead of the move: the half of a pair before x and that of another come to x would pass for one
	head, tail := row[x].Attrs&terminal.AttrSpacer != 0, x+n < v.rgt && row[x+n].Attrs&terminal.AttrSpacer != 0
	copy(row[x:v.rgt], row[x+n:])
	copy(row[v.rgt-n:v.rgt], v.blank(v.rgt-n, v.rgt))
	if head {
		row[x-1] = e
	}
	if tail {
		row[x] = e
	}
	r := v.scr[y]
	if v.planed(r) {
		ext := v.extraRow(r)[:v.cols]
		copy(ext[x:v.rgt], ext[x+n:])
		clear(ext[v.rgt-n : v.rgt])
		v.unmend(row, ext, x, x)
	}
	v.slots[r].changed = true
}

// align is DECALN: every cell an E in the terminal's own colors, the margins and
// origin mode reset and the cursor at the first
func (v *VT) align() {
	v.top, v.bot, v.lft, v.rgt = 0, v.rows-1, 0, v.cols
	v.origin, v.pen.Attrs, v.pen.Rune = false, v.pen.Attrs&(terminal.AttrFgColor|terminal.AttrBgColor), 0
	v.mix()
	v.moveTo(0, 0)
	v.eraseRows(0, v.rows-1)
	e := empty
	e.Rune = 'E'
	for y := range v.rows {
		fill(v.row(y), e)
	}
}

// erase erases cells from to to of row y, and what it leaves of a pair; a row
// erased to its end no longer wraps, nor does the one above a row erased whole
func (v *VT) erase(y, from, to int) {
	r, e := v.scr[y], v.erased()
	s := &v.slots[r]
	if from == 0 && to == v.cols {
		if v.recycle(r); v.marked {
			v.unmark(y, from, to)
		}
	} else if s.text == 0 || !v.eraseText(r, s, from, to, &e) {
		row := v.read(y)
		copy(row[from:to], v.blank(from, to))
		mend(row, from, e)
		mend(row, to, e)
		if e != empty {
			s.n = max(s.n, int32(to))
		} else if to >= int(s.n) {
			s.n = min(s.n, int32(from))
		}
		if v.unpaint(r, row, from, to); v.marked {
			v.unmark(y, from, to)
		}
	}
	s.changed = true
	if to == v.cols {
		s.ends = 0
		if from == 0 {
			v.unwrap(y)
		}
	}
}

// eraseRows erases rows first to last whole
func (v *VT) eraseRows(first, last int) {
	for y := first; y <= last; y++ {
		v.erase(y, 0, v.cols)
	}
	if v.marked {
		v.unmarkRows(v.alt, first, last)
	}
}

// eraseDisplay is ED, or DECSED where it is selective: the screen from the
// cursor on (0), to it (1) or whole (2), or history (3)
func (v *VT) eraseDisplay(what int, selective bool) {
	first, last := v.y+1, v.rows-1
	switch v.wrapNext = false; what {
	case 0, 1:
		if what == 1 {
			first, last = 0, v.y-1
		}
		v.eraseLine(what, selective)
	case 2:
		first = 0
	case 3:
		v.eraseHistory()
		return
	default:
		return
	}
	whole := what == 2 || what == 0 && v.x == 0 && v.y == 0
	if v.alt == 0 && whole {
		v.part()
	}
	for y := first; y <= last; y++ {
		v.wipe(y, 0, v.cols, selective)
	}
	if v.marked && !selective && !v.shield { // where cells are protected, so are their marks
		if whole {
			first = 0
		}
		v.unmarkRows(v.alt, first, last)
	}
}

// eraseLine is EL, or DECSEL where it is selective: the cursor's row from it on
// (0), to it (1) or whole (2)
func (v *VT) eraseLine(what int, selective bool) {
	switch v.wrapNext = false; what {
	case 0:
		v.wipe(v.y, v.x, v.cols, selective)
	case 1:
		v.wipe(v.y, 0, v.x+1, selective)
	case 2:
		v.wipe(v.y, 0, v.cols, selective)
	}
}

// tab moves to the n-th stop on, or the right margin where there are fewer,
// back to it from past it as xterm does
func (v *VT) tab(n int) {
	last := v.rgt - 1
	x := min(v.x, last)
	for ; n > 0 && x < last; n-- {
		for x++; x < last && v.tabs[x>>6]&(1<<(x&63)) == 0; x++ {
		}
	}
	v.x, v.wrapNext = x, false
}

// backTab moves to the n-th stop back, or the first column where there are
// fewer, the left margin in origin mode
func (v *VT) backTab(n int) {
	x, first := v.x, v.within(v.lft, 0, v.origin)
	for ; n > 0 && x > first; n-- {
		for x--; x > first && v.tabs[x>>6]&(1<<(x&63)) == 0; x-- {
		}
	}
	v.x, v.wrapNext = x, false
}

// show shows the alternate screen as it was left, blank where it never was, or
// the main one; the margins stay
func (v *VT) show(alt bool) {
	if alt == (v.alt == 1) {
		return
	}
	if v.alt = 0; alt {
		v.alt = 1
		for len(v.screens[1]) < v.rows {
			v.screens[1] = append(v.screens[1], v.blankRow())
		}
		v.keys[1], v.depth[1], v.shape[1] = [16]uint8{}, 1, v.shape[0]
	}
	v.modes ^= core.ModeAltScreen
	v.scr, v.wrapNext = v.screens[v.alt], false
	v.touch(0, v.rows-1)
}

// save keeps the cursor for the screen shown, as DECSC does
func (v *VT) save() { v.saved[v.alt] = v.cursor }

// restore takes back what save kept, on the screen as it now is
func (v *VT) restore() {
	c := v.saved[v.alt]
	if c.x >= v.cols || c.y >= v.rows {
		c.x, c.y, c.wrapNext = min(c.x, v.cols-1), min(c.y, v.rows-1), false
	}
	v.cursor = c
	v.mix()
}

// softReset is DECSTR: the modes and the pen as a core starts, the screen and
// the cursor as they are
func (v *VT) softReset() {
	x, y := v.x, v.y
	v.cursor = cursor{x: x, y: y, pen: core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}}
	v.saved = [2]cursor{{pen: v.pen}, {pen: v.pen}}
	v.modes = v.modes&^(core.ModeAppCursor|core.ModeAppKeypad) | core.ModeCursorVisible
	v.insert, v.nowrap, v.rewrap, v.rewrapTo, v.shield, v.extent = false, false, false, false, false, 0
	v.sides, v.top, v.bot, v.lft, v.rgt = false, 0, v.rows-1, 0, v.cols
	v.mix()
}

// fullReset is RIS: both screens erased, the main one shown, every mode and the
// colors the program set as a core starts; history, its links and the selections
// stay
func (v *VT) fullReset() {
	v.show(false)
	for _, r := range v.screens[1] {
		v.release(r)
	}
	v.screens[1], v.marksOf[1] = v.screens[1][:0], v.marksOf[1][:0]
	v.reset()
	v.eraseRows(0, v.rows-1)
}

// part parts history from the main screen as that is erased whole: no line there
// comes back onto it, nor goes on in its first row
func (v *VT) part() {
	v.cleared = v.lines
	v.unwrap(0)
}

// eraseHistory lets go of every line of history, as ED 3 does: the rows keep
// their numbers
func (v *VT) eraseHistory() {
	v.hist.clear()
	v.widths = nil
	if v.past != nil {
		v.past.clear()
	}
	v.shed()
}
