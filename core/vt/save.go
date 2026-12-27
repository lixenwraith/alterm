package vt

import (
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
func num[T ~int | ~int32 | ~uint8 | ~uint32 | ~uint64](c *codec, size int, p *T) {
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
	listRows // the main screen's, the alternate one's where it holds any, history's from the oldest
	nlists
)

// loading is what a core being loaded has yet to be given, nil in any other
type loading struct {
	count    [nlists]int // the entries of each list, as the head has them
	shown    int         // the first of the rows that are the screens'
	list, at int         // the entry that comes next
	begun    []byte      // the sequence or the rune half read, fed last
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
}

// counts is how many entries of each of lists there are
func (v *VT) counts() [nlists]int {
	return [...]int{listSelections: core.Selections, listLinks: int(min(v.lastLink, linkMax)), listClusters: len(v.names),
		listRows: len(v.screens[0]) + len(v.screens[1]) + len(v.hist)}
}

func (v *VT) Save(dst []byte, n int) []byte {
	c := &codec{b: dst}
	if n == 0 {
		v.saveHead(c, &loading{count: v.counts(), begun: v.begun()})
		return c.b
	}
	n--
	for l, count := range v.counts() {
		most := lists[l].most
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
		*v = VT{loading: l}
		v.saveHead(c, l)
	case l.bad:
		return false
	default:
		for l.list < len(lists) && l.at == l.count[l.list] {
			l.list, l.at = l.list+1, 0
		}
		if len(p) == 0 && l.list == len(lists) {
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
	magic, form, history := uint32(0x63746c61), core.Form, len(v.hist) // "altc"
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
	num(c, 1, &v.shape)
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
	v.stride, v.alt, l.shown = v.cols, int(v.modes&core.ModeAltScreen/core.ModeAltScreen), v.rows
	if alternate {
		l.shown *= 2
	}
	l.count[listSelections], l.count[listRows] = core.Selections, l.shown+history
	// What a core would step out of its rows by, count lines twice or lose
	c.need(uint64(history) <= v.lines && uint64(v.scrolled) <= v.lines && v.lines < lineMost && v.cleared <= v.lines)
	v.lost = min(v.lost, v.lines) // past it, as a core once left it that took back lines from before
	c.need(v.modes < core.ModeReverseScreen<<1 && (alternate || v.alt == 0) && v.shape <= 6 && v.last >= 0 && v.last <= utf8.MaxRune)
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

// halves are the attributes that make a pair of two cells, which a run's style leaves out:
// the second is the rune second, and so the one before it the first
const halves, second = terminal.AttrWide | terminal.AttrSpacer, ^uint32(0)

// wideWord and spacerWord are AttrWide and AttrSpacer as the last word of a cell has them
var wideWord, spacerWord = words([]core.Cell{{Attrs: terminal.AttrWide}})[0][2], words([]core.Cell{{Attrs: terminal.AttrSpacer}})[0][2]

// saveRow is row i of those a core holds, the main screen's, the alternate one's where it
// holds any and then history's from the oldest
func (v *VT) saveRow(c *codec, i int) {
	if c.load {
		v.loadRow(c, i)
		return
	}
	var r int32
	switch main, alternate := len(v.screens[0]), len(v.screens[1]); {
	case i < main:
		r = v.screens[0][i]
	case i < main+alternate:
		r = v.screens[1][i-main]
	default:
		r = v.line(i - main - alternate)
	}
	planed := v.planed(r)
	c.flags(1, &v.wraps[r], &v.padded[r], &v.changed[r], &planed)
	row := words(v.cells[int(r)*v.stride:][:v.cols])
	n, none := len(row), words([]core.Cell{empty})[0]
	for n > 0 && row[n-1] == none {
		n--
	}
	c.b = saveCells(c.b, row[:n])
	if planed {
		c.b = saveExtras(c.b, v.extraRow(r)[:v.cols])
	}
}

// saveCells appends a row's cells: how many, then runs of one style, each with its length,
// the bytes its runes take, 1 or 4, the style and the runes
func saveCells(b []byte, row [][3]uint32) []byte {
	b = binary.LittleEndian.AppendUint16(b, uint16(len(row)))
	pair := wideWord | spacerWord
	for x := 0; x < len(row); {
		colors, attrs := row[x][1], row[x][2]&^pair
		size, end := 1, x
		if row[x][0] > 0xff || row[x][2]&spacerWord != 0 {
			size = 4
		}
		for ; end < len(row); end++ {
			if c := &row[end]; c[1] != colors || c[2]&^pair != attrs || size == 1 && (c[0] > 0xff || c[2]&spacerWord != 0) {
				break
			}
		}
		at, n := len(b), 11+size*(end-x)
		b = slices.Grow(b, n)[:at+n]
		out := b[at:]
		binary.LittleEndian.PutUint16(out, uint16(end-x))
		out[2] = uint8(size)
		binary.LittleEndian.PutUint32(out[3:], colors)
		binary.LittleEndian.PutUint32(out[7:], attrs)
		if out = out[11:]; size == 1 {
			for i, c := range row[x:end] {
				out[i] = uint8(c[0])
			}
		} else {
			for i, c := range row[x:end] {
				if c[2]&spacerWord != 0 {
					c[0] = second
				}
				binary.LittleEndian.PutUint32(out[4*i:], c[0])
			}
		}
		x = end
	}
	return b
}

// saveExtras appends a row's extras as runs of one, each behind its length
func saveExtras(b []byte, ext []core.Extra) []byte {
	for x := 0; x < len(ext); {
		end := x + 1
		for end < len(ext) && ext[end] == ext[x] {
			end++
		}
		b = binary.LittleEndian.AppendUint16(b, uint16(end-x))
		b = binary.LittleEndian.AppendUint64(b, *(*uint64)(unsafe.Pointer(&ext[x])))
		x = end
	}
	return b
}

// loadRow reads the i-th row saved into one of the pool, which is made whole once a
// sixteenth of the rows came: until then it doubles, so that a head alone asks for little
func (v *VT) loadRow(c *codec, i int) {
	if all := v.loading.count[listRows]; len(v.free) == 0 && i > 0 && i >= all>>4 {
		v.pool(all)
	}
	r := v.take()
	planed := false
	c.flags(1, &v.wraps[r], &v.padded[r], &v.changed[r], &planed)
	cells := v.cells[int(r)*v.stride:][:v.stride]
	n := v.loadCells(c, words(cells))
	fill(cells[n:], empty)
	if planed {
		v.loadExtras(c, cells, v.extraRow(r))
	}
	switch {
	case i < v.rows:
		v.screens[0] = append(v.screens[0], r)
	case i < v.loading.shown:
		v.screens[1] = append(v.screens[1], r)
	default:
		v.hist = append(v.hist, r)
	}
}

// loadCells reads a row's cells into row and returns how many there are: every pair whole,
// and every rune one or the number of a cluster
func (v *VT) loadCells(c *codec, row [][3]uint32) int {
	n := 0
	if num(c, 2, &n); n > len(row) {
		c.bad = true
		return 0
	}
	most := uint32(core.ClusterFirst) + uint32(len(v.names))
	for x := 0; x < n && !c.bad; {
		head := c.take(11)
		if head == nil {
			break
		}
		run, size := int(binary.LittleEndian.Uint16(head)), int(head[2])
		colors, attrs := binary.LittleEndian.Uint32(head[3:]), binary.LittleEndian.Uint32(head[7:])
		c.need(run <= n-x && (size == 1 || size == 4) && attrs&(wideWord|spacerWord) == 0)
		if c.bad {
			break
		}
		runes, out := c.take(size*run), row[x:x+run]
		if size == 1 {
			for i, b := range runes {
				out[i] = [3]uint32{uint32(b), colors, attrs}
			}
		} else if runes != nil {
			for i := range out {
				u := binary.LittleEndian.Uint32(runes[4*i:])
				if u != second {
					c.need(u < most)
					out[i] = [3]uint32{u, colors, attrs}
				} else if i == 0 || out[i-1][0] == 0 {
					c.bad = true
				} else {
					out[i-1][2] |= wideWord
					out[i] = [3]uint32{0, colors, attrs | spacerWord}
				}
			}
		}
		x += run
	}
	return n
}

// loadExtras reads the extras of a row's cells into ext, none of an erased cell
func (v *VT) loadExtras(c *codec, cells []core.Cell, ext []core.Extra) {
	for x := 0; x < v.cols && !c.bad; {
		run := 0
		num(c, 2, &run)
		var e core.Extra
		raw(c, &e)
		c.need(run <= v.cols-x && e.Link <= v.lastLink && e.Kind&^guarded <= core.UnderIndex)
		if c.bad {
			return
		}
		fillExtras(ext[x:x+run], e)
		if !dry(&e) {
			c.need(!slices.ContainsFunc(cells[x:x+run], func(c core.Cell) bool { return c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 }))
		}
		x += run
	}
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
