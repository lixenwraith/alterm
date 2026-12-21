package vt

import (
	"slices"
	"sync"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// row is screen row y's cells
func (v *VT) row(y int) []core.Cell {
	r := int(v.scr[y]) * v.stride
	return v.cells[r : r+v.cols : r+v.cols]
}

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
		v.changed[r] = true
	}
}

// recycle erases row r whole, the cells past the screen's width empty, for a
// row a scroll brings in
func (v *VT) recycle(r int32) {
	v.unplane(r)
	row := v.cells[int(r)*v.stride:][:v.stride]
	copy(row, v.blank(0, v.cols))
	if v.stride > v.cols {
		fill(row[v.cols:], empty)
	}
	v.wraps[r], v.changed[r] = false, true
}

// take is a row no screen or history holds, the pool grown where none is
func (v *VT) take() int32 {
	if len(v.free) == 0 {
		v.grow()
	}
	r := v.free[len(v.free)-1]
	v.free = v.free[:len(v.free)-1]
	return r
}

// grow doubles the pool, up to the rows both screens and a full history hold
func (v *VT) grow() {
	n := len(v.wraps)
	m := max(min(max(2*n, n+v.rows), 2*v.rows+v.limit), n+1)
	v.cells = slices.Grow(v.cells, (m-n)*v.stride)[:m*v.stride]
	v.wraps = slices.Grow(v.wraps, m-n)[:m]
	v.changed = slices.Grow(v.changed, m-n)[:m]
	v.padded = slices.Grow(v.padded, m-n)[:m]
	if v.plane != nil {
		v.plane = slices.Grow(v.plane, m-n)[:m]
		clear(v.plane[n:])
	}
	for r := m - 1; r >= n; r-- {
		v.free = append(v.free, int32(r))
	}
}

// keep sends row r to history as its newest line, and gives the row to use in
// its place: history's oldest once it is full, or r where it keeps none
func (v *VT) keep(r int32) int32 {
	v.lines++
	switch {
	case v.limit == 0:
		return r
	case len(v.hist) < v.limit:
		if len(v.hist) == cap(v.hist) {
			v.hist = slices.Grow(v.hist, min(max(2*len(v.hist), 64), v.limit)-len(v.hist))
		}
		v.hist = append(v.hist, r)
		return v.take()
	}
	old := v.hist[v.start]
	v.hist[v.start] = r
	if v.start++; v.start == v.limit {
		v.start = 0
	}
	return old
}

// scrollUp moves rows top+n to bot up n and brings in n erased rows at bot. Rows
// leaving the main screen's top go to history where keep says so, and its every
// row moving so is a scroll, not changed rows.
func (v *VT) scrollUp(top, bot, n int, keep bool) {
	n = min(n, bot-top+1)
	keep = keep && top == 0 && v.alt == 0
	gone := v.spare[:n]
	copy(gone, v.scr[top:top+n])
	copy(v.scr[top:], v.scr[top+n:bot+1])
	for i, r := range gone {
		if keep {
			r = v.keep(r)
		}
		v.recycle(r)
		v.scr[bot-n+1+i] = r
	}
	if keep && bot == v.rows-1 {
		v.scrolled += n
	} else {
		v.touch(top, bot)
	}
}

// scrollDown moves rows top to bot-n down n and brings in n erased rows at top
func (v *VT) scrollDown(top, bot, n int) {
	n = min(n, bot-top+1)
	gone := v.spare[:n]
	copy(gone, v.scr[bot-n+1:bot+1])
	copy(v.scr[top+n:], v.scr[top:bot-n+1])
	for i, r := range gone {
		v.recycle(r)
		v.scr[top+i] = r
	}
	v.touch(top, bot)
}

// lineFeed moves down a row, scrolling the rows between the margins up at the
// bottom one
func (v *VT) lineFeed() {
	switch v.wrapNext = false; {
	case v.y == v.bot:
		v.scrollUp(v.top, v.bot, 1, true)
	case v.y < v.rows-1:
		v.y++
	}
}

// reverseIndex moves up a row, scrolling the rows between the margins down at
// the top one
func (v *VT) reverseIndex() {
	switch v.wrapNext = false; {
	case v.y == v.top:
		v.scrollDown(v.top, v.bot, 1)
	case v.y > 0:
		v.y--
	}
}

// wrap takes the cursor to the start of the next row, the row it leaves wrapping
// with no wide rune's padding
func (v *VT) wrap() {
	r := v.scr[v.y]
	v.wraps[r], v.padded[r] = true, false
	v.x = 0
	v.lineFeed()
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
// fills; with DECAWM off what passes a row's end is written over its last column
func text[T byte | rune](v *VT, p []T) {
	for len(p) > 0 {
		if v.wrapNext {
			v.wrap()
		}
		x := v.x
		k := min(len(p), v.cols-x)
		put(v, x, p[:k])
		p = p[k:]
		if x+k < v.cols {
			v.x = x + k
		} else {
			v.x, v.wrapNext = v.cols-1, !v.nowrap
		}
	}
}

// put writes p's runes in the pen's style at column x of the cursor's row, the
// cells as words: Go writes a cell field by field and a color byte by byte
func put[T byte | rune](v *VT, x int, p []T) {
	if len(p) == 0 {
		return
	}
	if v.insert {
		v.insertCells(v.y, x, len(p))
	}
	row := v.row(v.y)
	pen := words(unsafe.Slice(&v.pen, 1))[0]
	colors, attrs := pen[1], pen[2]
	out := words(row[x : x+len(p)])[:len(p)]
	for i, r := range p {
		out[i] = [3]uint32{uint32(r), colors, attrs}
	}
	e := v.erased()
	mend(row, x, e)
	mend(row, x+len(p), e)
	r := v.scr[v.y]
	if v.inked || v.plane != nil {
		v.paint(r, row, x, len(p))
	}
	v.changed[r] = true
	v.last = rune(p[len(p)-1])
}

// words is cells as the three 32-bit words each lies in
func words(cells []core.Cell) [][3]uint32 {
	return unsafe.Slice((*[3]uint32)(unsafe.Pointer(unsafe.SliceData(cells))), len(cells))
}

// A cell is twelve bytes with no padding, as the boundary has it, for words
var _ [12]byte = [unsafe.Sizeof(core.Cell{})]byte{}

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
		v.wrap()
	}
	if v.x == v.cols-1 {
		if v.nowrap {
			return
		}
		last, r := v.row(v.y)[v.x], v.scr[v.y]
		v.wrap()
		v.padded[r] = last.Rune == 0 && last.Attrs&terminal.AttrSpacer == 0
	}
	if v.insert {
		v.insertCells(v.y, v.x, 2)
	}
	row, x := v.row(v.y), v.x
	c := v.pen
	c.Rune, c.Attrs = r, c.Attrs|terminal.AttrWide
	row[x] = c
	c.Rune, c.Attrs = 0, c.Attrs&^terminal.AttrWide|terminal.AttrSpacer
	row[x+1] = c
	e := v.erased()
	mend(row, x, e)
	mend(row, x+2, e)
	if v.inked || v.plane != nil {
		v.paint(v.scr[v.y], row, x, 2)
	}
	v.changed[v.scr[v.y]] = true
	v.last = r
	if x+2 < v.cols {
		v.x = x + 2
	} else {
		v.x, v.wrapNext = v.cols-1, !v.nowrap
	}
}

// widths holds the columns each rune of the basic plane takes, two bits a rune,
// read from terminal's table, which a cell is drawn by, the first time one is
// asked for
var (
	widthsOnce sync.Once
	widths     [1 << 14]uint8
)

// width is the columns r takes: 0 for one that joins the cell before, which
// holds one rune and so keeps its own
func width(r rune) int {
	switch {
	case r < 0x7f:
		return 1
	case r >= 0x10000:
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

// insertCells puts n erased cells at column x of row y, moving the rest of the
// row right and off its end
func (v *VT) insertCells(y, x, n int) {
	row := v.row(y)
	n = min(n, v.cols-x)
	copy(row[x+n:], row[x:])
	copy(row[x:x+n], v.blank(x, x+n))
	e := v.erased()
	mend(row, x, e)
	mend(row, x+n, e)
	mend(row, v.cols, e)
	r := v.scr[y]
	if v.planed(r) {
		ext := v.extraRow(r)[:v.cols]
		copy(ext[x+n:], ext[x:])
		clear(ext[x : x+n])
		v.unmend(row, ext, x, x+n)
		v.unmend(row, ext, v.cols, v.cols)
	}
	v.changed[r] = true
}

// deleteCells takes n cells out at column x of row y, moving the rest of the row
// left and bringing in erased cells at its end
func (v *VT) deleteCells(y, x, n int) {
	row := v.row(y)
	n = min(n, v.cols-x)
	copy(row[x:], row[x+n:])
	copy(row[v.cols-n:], v.blank(v.cols-n, v.cols))
	mend(row, x, v.erased())
	r := v.scr[y]
	if v.planed(r) {
		ext := v.extraRow(r)[:v.cols]
		copy(ext[x:], ext[x+n:])
		clear(ext[v.cols-n:])
		v.unmend(row, ext, x, x)
	}
	v.changed[r] = true
}

// erase erases cells from to to of row y, and what it leaves of a pair; a row
// erased to its end no longer wraps
func (v *VT) erase(y, from, to int) {
	row := v.row(y)
	copy(row[from:to], v.blank(from, to))
	e := v.erased()
	mend(row, from, e)
	mend(row, to, e)
	r := v.scr[y]
	v.unpaint(r, row, from, to)
	v.changed[r] = true
	if to == v.cols {
		v.wraps[r] = false
	}
}

// eraseRows erases rows first to last whole
func (v *VT) eraseRows(first, last int) {
	for y := first; y <= last; y++ {
		v.erase(y, 0, v.cols)
	}
}

// tab moves to the n-th stop on, or the last column where there are fewer
func (v *VT) tab(n int) {
	x := v.x
	for ; n > 0 && x < v.cols-1; n-- {
		for x++; x < v.cols-1 && v.tabs[x>>6]&(1<<(x&63)) == 0; x++ {
		}
	}
	v.x, v.wrapNext = x, false
}

// backTab moves to the n-th stop back, or the first column where there are fewer
func (v *VT) backTab(n int) {
	x := v.x
	for ; n > 0 && x > 0; n-- {
		for x--; x > 0 && v.tabs[x>>6]&(1<<(x&63)) == 0; x-- {
		}
	}
	v.x, v.wrapNext = x, false
}

// show shows the alternate screen, erased, or the main one as it was left; the
// margins stay
func (v *VT) show(alt bool) {
	if alt == (v.alt == 1) {
		return
	}
	if alt {
		scr := v.screens[1][:0]
		for range v.rows {
			r := v.take()
			v.recycle(r)
			scr = append(scr, r)
		}
		v.screens[1], v.alt = scr, 1
		v.keys[1], v.depth[1] = [16]uint8{}, 1
		v.modes |= core.ModeAltScreen
	} else {
		for _, r := range v.screens[1] {
			v.release(r)
		}
		v.screens[1], v.alt = v.screens[1][:0], 0
		v.modes &^= core.ModeAltScreen
	}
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
	v.insert, v.nowrap = false, false
	v.top, v.bot = 0, v.rows-1
	v.mix()
}

// fullReset is RIS: the main screen erased, every mode and the colors the
// program set as a core starts; history, its links and the selections stay
func (v *VT) fullReset() {
	v.show(false)
	v.reset()
	v.eraseRows(0, v.rows-1)
}

// eraseHistory gives every line of history back to the pool, as ED 3 does: the
// rows keep their numbers
func (v *VT) eraseHistory() {
	for _, r := range v.hist {
		v.release(r)
	}
	v.hist, v.start = v.hist[:0], 0
}
