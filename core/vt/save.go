package vt

import (
	"cmp"
	"encoding/binary"
	"slices"
	"strconv"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// The saved form's bounds: a screen's columns and its rows, the lines a core has numbered,
// and the bytes of a sequence half read; and the cells of the rows a part holds, or one row's
const sideMost, lineMost, begunMost, partCells = 1 << 15, 1 << 62, clipMax + 16, 16 << 10

// codec goes over the fields of a saved core in the form's order, and writes each or
// reads it, so that the two are one list
type codec struct {
	b    []byte // what was written, or is yet to be read
	load bool
	bad  bool // what was read is no core saved
}

// take is the next n bytes read, none where there are fewer
func (c *codec) take(n int) []byte {
	if n > len(c.b) {
		c.b, c.bad = nil, true
		return nil
	}
	b := c.b[:n]
	c.b = c.b[n:]
	return b
}

// need refuses what was read unless ok holds of it
func (c *codec) need(ok bool) { c.bad = c.bad || !ok }

// num is a number of size bytes, its lowest first
func num[T ~int | ~int32 | ~uint8 | ~uint16 | ~uint32 | ~uint64](c *codec, size int, p *T) {
	if !c.load {
		for i := range size {
			c.b = append(c.b, byte(uint64(*p)>>(8*i)))
		}
		return
	}
	var n uint64
	for i, b := range c.take(size) {
		n |= uint64(b) << (8 * i)
	}
	*p = T(n)
}

// flags are a bit each of a number of size bytes, the first the lowest, and no other bit
func (c *codec) flags(size int, on ...*bool) {
	n := 0
	for i, p := range on {
		if *p {
			n |= 1 << i
		}
	}
	num(c, size, &n)
	c.need(n>>len(on) == 0)
	for i, p := range on {
		*p = n>>i&1 != 0
	}
}

// str is bytes behind their length, most at most
func (c *codec) str(p *[]byte, most int) {
	n := len(*p)
	num(c, 4, &n)
	if !c.load {
		c.b = append(c.b, *p...)
	} else if c.need(n <= most); !c.bad {
		*p = slices.Clone(c.take(n))
	}
}

// raw is a cell or an extra as it lies in memory
func raw[T core.Cell | core.Extra](c *codec, p *T) {
	b := unsafe.Slice((*byte)(unsafe.Pointer(p)), unsafe.Sizeof(*p))
	if c.load {
		copy(b, c.take(len(b)))
	} else {
		c.b = append(c.b, b...)
	}
}

// What lies behind a saved core's head, in order
const (
	listSelections = iota
	listLinks
	listClusters
	listRows     // the main screen's, the alternate one's where it holds any, history's from the oldest
	listShell    // from here on the parts below 0: what a shell said, where it said anything,
	listMarks    // and its marks, the main screen's and history's and then the alternate screen's
	listAsks     // from here on those from core.PartLate down, there where the shell's are: the questions for a selection,
	listCommands // and the command each mark is of
	listLater    // from here on those from core.PartLines down, there where these are: mode 2031, and how many there are of what follows,
	listLines    // the lines of its commands,
	listWidths   // and the widths that the main screen had
	nlists
)

// loading is what a core being loaded has yet to be given, nil in any other
type loading struct {
	count    [nlists]int // the entries of each list, as the head has them
	shown    int         // the first of the rows that are the screens'
	marks    int         // and of the marks that are the main one's
	list, at int         // the entry that comes next
	begun    []byte      // the sequence or the rune half read, fed last
	cells    []core.Cell // those of a row whose extras are looked at
	bad      bool
}

// lists are how many of its entries a part holds at most, 0 for as many rows as partCells
// are, and how entry i is written or read
var lists = [nlists]struct {
	most  int
	entry func(v *VT, c *codec, i int)
}{
	listSelections: {core.Selections, (*VT).saveSelection},
	listLinks:      {linkMax, (*VT).saveLink},
	listClusters:   {8 << 10, (*VT).saveCluster},
	listRows:       {0, (*VT).saveRow},
	listShell:      {1, (*VT).saveShell},
	listMarks:      {64 << 10, (*VT).saveMark},
	listAsks:       {1, (*VT).saveAsks},
	listCommands:   {64 << 10, (*VT).saveCommand},
	listLater:      {1, (*VT).saveLater},
	listLines:      {64 << 10, (*VT).saveLine},
	listWidths:     {widthsMost, (*VT).saveWidth},
}

// counts is how many entries of each of lists there are
func (v *VT) counts() [nlists]int {
	said, marks := 0, len(v.marksOf[0])-v.seek(0, -v.hist.n, 0)+len(v.marksOf[1])
	if marks > 0 || v.commands > 0 || v.dirs > 0 || v.lastMark > 0 || v.asks > 0 || v.notices || len(v.widths) > 0 || v.since != v.numbering() {
		said = 1
	}
	return [...]int{listShell: said, listMarks: marks, listAsks: said, listCommands: marks, listLater: said, listLines: len(v.held()), listWidths: len(v.widths), listSelections: core.Selections, listLinks: int(min(v.lastLink, linkMax)), listClusters: len(v.names),
		listRows: len(v.screens[0]) + len(v.screens[1]) + v.hist.n}
}

func (v *VT) Save(dst []byte, n int) []byte {
	c := &codec{b: dst}
	if n == 0 {
		begun := v.begun()
		if v.alt == 1 && v.shape[1] != v.shape[0] { // the head has the main screen's
			begun = append([]byte{'\x1b', '[', '0' + v.shape[1], ' ', 'q'}, begun...)
		}
		v.saveHead(c, &loading{count: v.counts(), begun: begun})
		return c.b
	}
	first, last := 0, listShell
	switch {
	case n <= core.PartLines:
		n, first, last = core.PartLines-n+1, listLater, nlists
	case n <= core.PartLate:
		n, first, last = core.PartLate-n+1, listAsks, listLater
	case n < 0:
		n, first, last = -n, listShell, listAsks
	}
	n--
	for l, count := range v.counts() {
		most := lists[l].most
		if l < first || l >= last {
			continue
		}
		if most == 0 {
			most = max(partCells/v.cols, 1)
		}
		if parts := (count + most - 1) / most; n >= parts {
			n -= parts
			continue
		}
		for i := n * most; i < min((n+1)*most, count); i++ {
			lists[l].entry(v, c, i)
		}
		break
	}
	return c.b
}

func (v *VT) Load(p []byte) bool {
	c, l := &codec{b: p, load: true}, v.loading
	switch {
	case l == nil:
		l = &loading{}
		*v = VT{loading: l, owns: v.owns, may: v.may, owned: v.owned} // what is told of the terminal is no part of a core
		v.saveHead(c, l)
	case l.bad:
		return false
	default:
		for l.list < len(lists) && l.at == l.count[l.list] {
			l.list, l.at = l.list+1, 0
		}
		if len(p) == 0 && (l.list == len(lists) || l.list == listShell || l.list == listAsks || l.list == listLater) { // which may be left out
			v.loaded()
			return true
		}
		c.need(len(p) > 0 && l.list < len(lists))
		for len(c.b) > 0 && !c.bad {
			if c.need(l.at < l.count[l.list]); !c.bad {
				lists[l.list].entry(v, c, l.at)
				l.at++
			}
		}
	}
	if c.bad || len(c.b) > 0 { // of a head, what this core knows no use of
		*v = VT{loading: &loading{bad: true}}
		return false
	}
	return true
}

// loaded makes what a core keeps beside what is saved of it, and feeds it the sequence or
// the rune it was in the middle of
func (v *VT) loaded() {
	begun := v.loading.begun
	v.loading = nil
	v.scr = v.screens[v.alt]
	v.spare = make([]int32, v.rows)
	v.blanks = make([]core.Cell, v.cols)
	fill(v.blanks, empty)
	v.mix()
	v.Feed(begun)
}

// saveHead is the first part: all of a core but its lists
func (v *VT) saveHead(c *codec, l *loading) {
	magic, form, history := uint32(0x63746c61), core.Form, v.hist.n // "altc"
	num(c, 4, &magic)
	num(c, 2, &form)
	if c.need(magic == 0x63746c61 && form >= core.FormLeast && form <= core.Form); c.bad {
		return
	}
	num(c, 4, &v.cols)
	num(c, 4, &v.rows)
	num(c, 4, &v.limit)
	num(c, 4, &history)
	for _, p := range [...]*uint64{&v.lines, &v.cleared, &v.lost, &v.foot} {
		num(c, 8, p)
	}
	for _, p := range [...]*uint32{&v.titles, &v.bells, &v.colorsN, &v.copies, &v.lastLink} {
		num(c, 4, p)
	}
	num(c, 4, &l.count[listLinks])
	num(c, 4, &l.count[listClusters])
	num(c, 4, &v.scrolled)
	num(c, 4, &v.modes)
	alternate := len(v.screens[1]) > 0
	c.flags(4, &v.insert, &v.nowrap, &v.newline, &v.rewrap, &v.rewrapTo, &v.sides, &v.shield, &alternate)
	num(c, 1, &v.extent)
	num(c, 1, &v.shape[0])
	num(c, 4, &v.last)
	for _, p := range [...]*int{&v.top, &v.bot, &v.lft, &v.rgt} {
		num(c, 4, p)
	}
	for _, p := range [...]*cursor{&v.cursor, &v.saved[0], &v.saved[1]} {
		p.save(c)
		c.need(p.ink.Link <= v.lastLink)
	}
	for s := range v.keys {
		num(c, 1, &v.depth[s])
		c.need(v.depth[s] >= 1 && v.depth[s] <= len(v.keys[s]))
		for i := range min(v.depth[s], len(v.keys[s])) {
			num(c, 1, &v.keys[s][i])
			c.need(v.keys[s][i] < 32)
		}
	}
	if c.need(v.cols <= sideMost && v.rows <= sideMost); c.bad {
		return
	}
	v.saveModes(c)
	v.saveTabs(c)
	v.saveColors(c)
	c.str(&v.title, stringMax)
	c.str(&v.replies, replyMax)
	c.str(&l.begun, begunMost)
	if !c.load {
		return
	}
	v.setStride(v.cols)
	v.alt, v.shape[1], l.shown = int(v.modes&core.ModeAltScreen/core.ModeAltScreen), v.shape[0], v.rows
	if alternate {
		l.shown *= 2
	}
	l.count[listSelections], l.count[listRows], l.count[listShell], l.count[listAsks], l.count[listLater] = core.Selections, l.shown+history, 1, 1, 1
	// What a core would step out of its rows by, count lines twice or lose
	c.need(uint64(history) <= v.lines && uint64(v.scrolled) <= v.lines && v.lines < lineMost && v.cleared <= v.lines)
	v.since = v.numbering()       // unless a part says
	v.lost = min(v.lost, v.lines) // past it, as a core once left it that took back lines from before
	c.need(v.modes < core.ModeReverseScreen<<1 && (alternate || v.alt == 0) && v.shape[0] <= 6 && v.last >= 0 && v.last <= utf8.MaxRune)
	c.need(v.x < v.cols && v.y < v.rows && v.bot < v.rows && (v.top < v.bot || v.top == 0 && v.rows == 1))
	c.need(v.rgt <= v.cols && v.lft < v.rgt-1 || v.lft == 0 && v.rgt == v.cols)
}

// save is a cursor: where it is, how text goes on from it and what in
func (u *cursor) save(c *codec) {
	num(c, 4, &u.x)
	num(c, 4, &u.y)
	c.flags(1, &u.wrapNext, &u.origin, &u.guard)
	num(c, 1, &u.gl)
	num(c, 1, &u.g[0])
	num(c, 1, &u.g[1])
	raw(c, &u.pen)
	raw(c, &u.ink)
	c.need(u.gl < 2 && int(max(u.g[0], u.g[1])) < len(sets) && u.pen.Attrs&halves == 0 && u.ink.Kind <= core.UnderIndex)
}

// saveModes is the private modes XTSAVE kept as on, by number: one this core has not is
// one it puts back as nothing
func (v *VT) saveModes(c *codec) {
	var on []int
	for i := range privateModes {
		if v.kept>>i&1 != 0 {
			on = append(on, privateModes[i].p)
		}
	}
	n := len(on)
	num(c, 1, &n)
	for i := range n {
		p := 0
		if !c.load {
			p = on[i]
		}
		if num(c, 2, &p); c.load && findMode(p) >= 0 {
			v.kept |= 1 << findMode(p)
		}
	}
}

// saveTabs is the tab stops, a bit a column
func (v *VT) saveTabs(c *codec) {
	if c.load {
		v.tabs = bitset(nil, v.cols)
	}
	for i := range (v.cols + 7) >> 3 {
		b := uint8(v.tabs[i>>3] >> (i & 7 * 8))
		num(c, 1, &b)
		if c.load {
			v.tabs[i>>3] |= uint64(b) << (i & 7 * 8)
		}
	}
}

// saveColors is the colors the program set, each behind its number
func (v *VT) saveColors(c *codec) {
	n := 0
	for _, w := range v.colors {
		n += int(w >> 24)
	}
	num(c, 2, &n)
	for i := 0; n > 0 && !c.bad; i++ {
		if !c.load && v.colors[i] == 0 {
			continue
		}
		num(c, 2, &i)
		if c.need(i < len(v.colors)); !c.bad {
			num(c, 4, &v.colors[i])
			c.need(v.colors[i]>>24 == 1)
		}
		n--
	}
}

// saveSelection is what the program put on selection sel, and when
func (v *VT) saveSelection(c *codec, sel int) {
	num(c, 4, &v.clipAt[sel])
	c.str(&v.clip[sel], clipMax)
	c.need(v.clipAt[sel] <= v.copies)
}

// saveLink is the i-th link held, the oldest first
func (v *VT) saveLink(c *codec, i int) {
	var l link
	if !c.load {
		l = v.links[(v.lastLink-min(v.lastLink, linkMax)+1+uint32(i))%linkMax]
	}
	num(c, 4, &l.n)
	c.str(&l.id, idMax)
	c.str(&l.uri, uriMax)
	if c.need(l.n >= 1 && l.n <= v.lastLink); c.load && !c.bad {
		if v.links == nil {
			v.links = make([]link, linkMax)
		}
		v.links[l.n%linkMax] = l
	}
}

// saveCluster is cluster i's runes, behind a byte of their length
func (v *VT) saveCluster(c *codec, i int) {
	n := 0
	if !c.load {
		n = len(v.names[i])
	}
	if num(c, 1, &n); !c.load {
		c.b = append(c.b, v.names[i]...)
		return
	}
	name := string(c.take(n))
	_, known := v.byName[name]
	runes := utf8.RuneCountInString(name)
	if c.need(!known && utf8.ValidString(name) && runes >= 2 && runes <= runesMost); !c.bad {
		v.named([]byte(name))
	}
}

// saveRow is row i of those a core holds, packed: the main screen's, the alternate one's where
// it holds any and then history's from the oldest, which lie so already
func (v *VT) saveRow(c *codec, i int) {
	if c.load {
		v.loadRow(c, i)
		return
	}
	s := 0
	if i >= len(v.screens[0]) {
		s, i = 1, i-len(v.screens[0])
	}
	if i >= len(v.screens[s]) {
		c.b = append(c.b, v.hist.row(i-len(v.screens[s]))...)
		return
	}
	r, at := v.screens[s][i], len(c.b)
	v.cellsOf(r) // whose runs are cut one way, however its text came
	if c.b = v.pack(c.b, r, v.cols); v.slots[r].changed {
		c.b[at] |= markChanged
	}
}

// loadRow takes the i-th row saved, a screen's into the pool and history's as it is
func (v *VT) loadRow(c *codec, i int) {
	size := v.rowSize(c.b)
	if c.need(size > 0); c.bad {
		return
	}
	p := c.take(size)
	if i >= v.loading.shown {
		v.hist.add(p)
		v.hist.row(v.hist.n - 1)[0] &^= markChanged
		return
	}
	r := v.take()
	v.unkeep(r, p)
	v.slots[r].changed = p[0]&markChanged != 0
	s := i / v.rows
	v.screens[s] = append(v.screens[s], r)
}

// saveShell is what a shell said but for where its marks stand, and how many there are
func (v *VT) saveShell(c *codec, _ int) {
	num(c, 4, &v.commands)
	num(c, 4, &v.dirs)
	num(c, 2, &v.status)
	num(c, 1, &v.lastMark)
	c.str(&v.dir, stringMax)
	of := [2]int{len(v.marksOf[0]) - v.seek(0, -v.hist.n, 0), len(v.marksOf[1])}
	num(c, 4, &of[0])
	num(c, 4, &of[1])
	c.need(v.status <= 1<<8 && v.lastMark <= core.MarkEnd && (of[1] == 0 || len(v.screens[1]) > 0))
	if c.load {
		v.loading.marks, v.loading.count[listMarks] = of[0], of[0]+of[1]
		v.loading.count[listCommands] = of[0] + of[1]
	}
}

// saveAsks is the questions for a selection: how many, and of the last eight those not answered
// yet, the last first
func (v *VT) saveAsks(c *codec, _ int) {
	num(c, 4, &v.asks)
	for i := range uint32(asksHeld) {
		q := &v.asked[(v.asks-i)%asksHeld]
		num(c, 1, q)
		c.need(*q == 0 || *q > 1 && int(*q) < 2*len(letters)+2 && i < v.asks)
	}
}

// held are the lines of commands that Line gives
func (v *VT) held() []told {
	i, _ := slices.BinarySearchFunc(v.told, v.eldest(), func(t told, n uint32) int { return cmp.Compare(t.n, n) })
	return v.told[i:]
}

// saveLater is the modes that came later, a bit each, how many entries each list behind it has, and
// what the widths go by: the first numbering of the one there is, and the rows history let go of
func (v *VT) saveLater(c *codec, _ int) {
	lines, widths, let := len(v.held()), len(v.widths), v.hist.letGo()
	c.flags(1, &v.notices)
	num(c, 4, &lines)
	num(c, 1, &widths)
	num(c, 4, &v.since)
	num(c, 8, &let)
	if c.need(widths <= widthsMost && v.since <= v.numbering()); c.load {
		v.loading.count[listLines], v.loading.count[listWidths], v.hist.let = lines, widths, let
	}
}

// saveWidth is the i-th width that the main screen had, the oldest first: its numberings, all behind
// those of the one before it and ahead of the one there is
func (v *VT) saveWidth(c *codec, i int) {
	var w former
	if !c.load {
		w = v.widths[i]
	}
	num(c, 4, &w.first)
	num(c, 4, &w.last)
	num(c, 2, &w.cols)
	num(c, 8, &w.let)
	num(c, 4, &w.base.was)
	num(c, 4, &w.base.is)
	c.flags(1, &w.alone)
	if c.load {
		n := len(v.widths)
		c.need(w.first <= w.last && w.last < v.since && (n == 0 || v.widths[n-1].last < w.first) && w.cols >= 1 && w.cols <= sideMost && w.let <= v.hist.let)
		v.widths = append(v.widths, w)
	}
}

// saveLine is the i-th line of a command's held: its number, past the one before it, and the line
func (v *VT) saveLine(c *codec, i int) {
	var t told
	var line []byte
	if !c.load {
		t = v.held()[i]
		line = []byte(t.line)
	}
	num(c, 4, &t.n)
	if c.str(&line, core.LineMost); c.load {
		n := len(v.told)
		if c.need(len(line) > 0 && t.n > 0 && t.n <= v.commands && (n == 0 || v.told[n-1].n < t.n)); !c.bad {
			t.line = string(line)
			v.told, v.toldSize = append(v.told, t), v.toldSize+len(line)+toldHead
			c.need(v.toldSize <= toldMost)
		}
	}
}

// markAt is where mark i of those a core holds is: its screen, and the place among that one's
func (v *VT) markAt(i int) (s, at int) {
	if i += v.seek(0, -v.hist.n, 0); i >= len(v.marksOf[0]) {
		return 1, i - len(v.marksOf[0])
	}
	return 0, i
}

// saveCommand is the command that mark i began or ended
func (v *VT) saveCommand(c *codec, i int) {
	s, at := v.markAt(i)
	m := &v.marksOf[s][at]
	num(c, 4, &m.n)
	c.need(m.n == 0 || (m.kind() == core.MarkOutput || m.kind() == core.MarkEnd) && (m.n <= v.commands || m.n == unnumbered))
}

// saveMark is mark i of those a core holds: its row, the screen's top one 0, its column, and
// its kind with the status. Each stands behind the one before it.
func (v *VT) saveMark(c *codec, i int) {
	s, at := 0, 0
	if !c.load {
		s, at = v.markAt(i)
	} else if i >= v.loading.marks {
		s = 1
	}
	var y, x, what int
	if !c.load {
		m := v.marksOf[s][at]
		y, x, what = int(int32(m.line-v.base(s))), int(m.x), int(m.what)
	}
	num(c, 4, &y)
	num(c, 2, &x)
	num(c, 2, &what)
	if !c.load {
		return
	}
	y = int(int32(y))
	m, all := mark{v.base(s) + uint32(y), 0, uint16(x), uint16(what)}, v.marksOf[s]
	if m.kind() >= core.MarkOutput {
		m.n = unnumbered // unless a part says
	}
	status, least := what>>kindBits, 0
	if s == 0 {
		least = -v.hist.n
	}
	c.need(y >= least && y < v.rows && x <= v.cols && m.kind() >= core.MarkPrompt && m.kind() <= core.MarkEnd)
	c.need(status == 0 || m.kind() == core.MarkEnd && status <= 1<<8)
	if n := len(all); n > 0 && !c.bad {
		was := all[n-1]
		at := int(int32(was.line - v.base(s)))
		c.need(at < y || at == y && (was.x < m.x || was.x == m.x && was.kind() < m.kind()))
		c.need(n < core.MarkMost || all[n-core.MarkMost].line != m.line)
	}
	if !c.bad {
		v.marksOf[s], v.marked = append(all, m), true
	}
}

// rowSize is how many bytes of p the packed row at its start takes, 0 where this core may hold no
// such row: one of more cells than the screen has columns, of half a pair, of a rune that is none
// nor a cluster's number, or of an extra that an erased cell has
func (v *VT) rowSize(p []byte) int {
	if len(p) < rowHead || p[0] >= markPlaned<<1 || packedCells(p) > v.cols {
		return 0
	}
	at, most := rowHead, uint32(core.ClusterFirst)+uint32(len(v.names))
	for n := packedCells(p); n > 0; {
		if len(p) < at+runHead {
			return 0
		}
		k, size, st := int(binary.LittleEndian.Uint16(p[at:])), int(p[at+2]), binary.LittleEndian.Uint64(p[at+3:])
		at, n = at+runHead, n-k
		if k == 0 || n < 0 || size != 1 && size != 4 || st&(styleWide|styleSpacer) != 0 || len(p) < at+size*k {
			return 0
		}
		runes, was := p[at:at+size*k], uint32(0)
		for at += len(runes); size == 4 && len(runes) > 0; runes = runes[4:] {
			r := binary.LittleEndian.Uint32(runes)
			if r == second && (was == 0 || was == second) || r != second && r >= most {
				return 0
			}
			was = r
		}
	}
	if p[0]&markPlaned == 0 {
		return at
	}
	if v.loading.cells == nil {
		v.loading.cells = make([]core.Cell, v.cols)
	}
	cells := v.loading.cells
	unpack(cells, p)
	for len(cells) > 0 {
		if len(p) < at+extraRun {
			return 0
		}
		k, w := int(binary.LittleEndian.Uint16(p[at:])), binary.LittleEndian.Uint64(p[at+2:])
		e := *(*core.Extra)(unsafe.Pointer(&w))
		if k == 0 || k > len(cells) || e.Link > v.lastLink || e.Kind&^guarded > core.UnderIndex || w != 0 &&
			slices.ContainsFunc(cells[:k], func(c core.Cell) bool { return c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 }) {
			return 0
		}
		cells, at = cells[k:], at+extraRun
	}
	return at
}

// begun is the bytes that leave a new core's parser as this one's is: those of the
// sequence it is in, or of a rune cut short, none where it is in neither
func (v *VT) begun() []byte {
	inter := func(b []byte) []byte {
		if v.inter == 0xff { // any two
			return append(b, "  "...)
		} else if v.inter != 0 {
			return append(b, v.inter)
		}
		return b
	}
	switch v.state {
	case ground:
		if v.need == 0 {
			return nil
		}
		// Its bits so far, over as many zeros as its length needs, are a rune that starts so
		b := utf8.AppendRune(nil, max(v.cp<<(6*v.need), [...]rune{0, 0x80, 0x800, 0x10000}[v.need]))
		return b[:len(b)-v.need]
	case escape:
		return []byte("\x1b")
	case escInter:
		return inter([]byte("\x1b"))
	case csiIgnore:
		return []byte("\x1b[0?")
	case strIgnore:
		return []byte("\x1b_")
	case dcsString:
		return append([]byte("\x1bP"), v.osc...)
	case oscString:
		b := append([]byte("\x1b]"), v.osc...)
		if v.long {
			b = append(b, ' ')
		}
		return b
	}
	b := []byte("\x1b[")
	if v.marker != 0 {
		b = append(b, v.marker)
	}
	for i, p := range v.params[:v.n] {
		if v.colons>>i&1 != 0 {
			b = append(b, ':')
		} else if i > 0 {
			b = append(b, ';')
		}
		b = strconv.AppendInt(b, int64(p), 10)
	}
	if v.drop {
		b = append(b, ';')
	}
	if v.state == csiInter {
		b = inter(b)
	}
	return b
}
