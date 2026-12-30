package vt

import (
	"slices"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// guarded is the bit of an extra's Kind that marks its cell protected from a
// selective erase: this core's own, which Extras hands out cleared
const guarded = 0x80

// area is a rectangle of cells: rows top to bot, columns lft to one before rgt
type area struct{ top, bot, lft, rgt int }

// holds is whether a holds any cell
func (a area) holds() bool { return a.top <= a.bot && a.lft < a.rgt }

// from is the area from the row and column parameters i and i+1 name, the last
// where they pass it, to the screen's edges, or in origin mode, which counts
// from them, to the margins
func (v *VT) from(i int) area {
	in := area{0, v.rows - 1, 0, v.cols}
	if v.origin {
		in = area{v.top, v.bot, v.lft, v.rgt}
	}
	in.top, in.lft = min(in.top+v.arg(i, 1)-1, in.bot), min(in.lft+v.arg(i+1, 1), in.rgt)-1
	return in
}

// area is the rectangle parameters i to i+3 name by its top, left, bottom and
// right, each as far as from takes it where absent
func (v *VT) area(i int) area {
	a := v.from(i)
	x, y := v.within(v.lft, 0, v.origin), v.within(v.top, 0, v.origin)
	if n := v.arg(i+2, 0); n > 0 {
		a.bot = min(y+n-1, a.bot)
	}
	if n := v.arg(i+3, 0); n > 0 {
		a.rgt = min(x+n, a.rgt)
	}
	return a
}

// copyArea is DECCRA: the rectangle of the first four parameters copied to the
// row and column of the sixth and seventh, what passes the screen's edge, or
// the margins in origin mode, left out
func (v *VT) copyArea() {
	from, to := v.area(0), v.from(5)
	if !from.holds() {
		return
	}
	n, rows := min(from.rgt-from.lft, to.rgt-to.lft), min(from.bot-from.top, to.bot-to.top)+1
	for i := range rows {
		if to.top > from.top {
			i = rows - 1 - i // a row is read before it is written over
		}
		v.copyCells(to.top+i, to.lft, from.top+i, from.lft, n)
	}
}

// copyCells copies n cells from column from of row src to column x of row y,
// which may be the same, and erases what either edge leaves of a pair
func (v *VT) copyCells(y, x, src, from, n int) {
	row, e, end := v.row(y), v.erased(), x+n
	head := row[x].Attrs&terminal.AttrSpacer != 0
	tail := end < v.cols && row[end].Attrs&terminal.AttrSpacer != 0
	copy(row[x:end], v.read(src)[from:from+n])
	if head {
		row[x-1] = e
	}
	if tail {
		row[end] = e
	}
	mend(row, x, e)
	mend(row, end, e)
	r, s := v.scr[y], v.scr[src]
	if v.planed(r) || v.planed(s) {
		ext := v.extraRow(r)[:v.cols] // may move the plane, so before its source is read
		if v.planed(s) {
			copy(ext[x:end], v.extraRow(s)[from:from+n])
		} else {
			clear(ext[x:end])
		}
		v.unmend(row, ext, x, end)
		v.unmend(row, ext, x+1, end-1)
	}
	v.slots[r].changed = true
}

// fillArea is DECFRA: the rectangle of parameters 1 to 4 filled with the rune
// parameter 0 is, a space where it is none, one of a single column, as the pen
// and the character set in force show it
func (v *VT) fillArea() {
	c := v.pen
	c.Rune = rune(v.arg(0, ' '))
	a := v.area(1)
	if !a.holds() || c.Rune < ' ' || width(c.Rune) != 1 {
		return
	}
	if c.Rune <= '~' {
		c.Rune = sets[v.g[v.gl]][c.Rune-' ']
	}
	e := v.erased()
	for y := a.top; y <= a.bot; y++ {
		r, row := v.scr[y], v.row(y)
		fill(row[a.lft:a.rgt], c)
		mend(row, a.lft, e)
		mend(row, a.rgt, e)
		v.paint(r, row, a.lft, a.rgt-a.lft)
		v.slots[r].changed = true
	}
}

// eraseArea is DECERA, or DECSERA where it is selective: the rectangle of the
// first four parameters erased, but what DECSCA protected from DECSERA
func (v *VT) eraseArea(selective bool) {
	a := v.area(0)
	for y := a.top; a.holds() && y <= a.bot; y++ {
		if selective && !v.shield {
			v.wipe(y, a.lft, a.rgt, true)
		} else {
			v.erase(y, a.lft, a.rgt)
		}
	}
}

// wipe erases cells from to to of row y, but the protected ones where the
// erase is selective, or SPA protected them from every erase
func (v *VT) wipe(y, from, to int, selective bool) {
	if r := v.scr[y]; (selective || v.shield) && v.planed(r) {
		ext := v.extraRow(r)
		for x := from; x < to; x++ {
			if ext[x].Kind&guarded != 0 {
				v.erase(y, from, x)
				from = x + 1
			}
		}
	}
	v.erase(y, from, to)
}

// markable are the attributes DECCARA and DECRARA change
const markable = terminal.AttrBold | terminal.AttrUnderline | terminal.AttrUnderlineShape | terminal.AttrBlink | terminal.AttrReverse

// markArea is DECCARA, or DECRARA where it reverses: the attributes of the
// parameters past the fourth turned on and off, or the other way, in the
// rectangle, a pair whole and its erased cells now spaces. Where DECSACE did
// not ask for the rectangle it is the text from its first cell to its last.
func (v *VT) markArea(reverse bool) {
	a := v.area(0)
	for y := a.top; a.holds() && y <= a.bot; y++ {
		r, row := v.scr[y], v.row(y)
		lft, rgt := a.lft, a.rgt
		if v.extent != 2 && y > a.top {
			lft = 0
		}
		if v.extent != 2 && y < a.bot {
			rgt = v.cols
		}
		if row[lft].Attrs&terminal.AttrSpacer != 0 {
			lft--
		}
		if rgt < v.cols && row[rgt].Attrs&terminal.AttrSpacer != 0 {
			rgt++
		}
		for x := lft; x < rgt; x++ {
			c := &row[x]
			if c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 {
				if v.extent != 2 {
					continue
				}
				c.Rune = ' '
			}
			for i := 4; i < v.n; i++ {
				c.Attrs = marked(c.Attrs, int(v.params[i]), reverse)
			}
			if c.Attrs&terminal.AttrUnderline == 0 && v.planed(r) {
				if e := &v.extraRow(r)[x]; e.Kind&^guarded != core.UnderText { // else it may be concealed
					e.Under, e.Kind = color.RGB{}, e.Kind&guarded
				}
			}
		}
		v.slots[r].changed = true
	}
}

// marked is a as SGR's parameter p changes it, one of those a rectangle takes:
// 0 all of them off, and where it reverses each the other way
func marked(a terminal.Attr, p int, reverse bool) terminal.Attr {
	switch p {
	case 0:
		if reverse {
			return marked(marked(marked(marked(a, 1, true), 4, true), 5, true), 7, true)
		}
		return a &^ markable
	case 1, 4, 5, 7:
		s := sgrAttrs[p]
		if reverse && a&s.on != 0 {
			return a &^ (s.on | s.off)
		}
		return a | s.on
	case 22, 24, 25, 27:
		if !reverse {
			return a &^ sgrAttrs[p].off
		}
	}
	return a
}

// reportStyle is XTREPORTSGR: the attributes and colors every cell of the
// rectangle has, as SGR sets them, and none for one that holds no cell
func (v *VT) reportStyle() {
	a, all := v.area(0), empty
	if a.holds() {
		all = v.read(a.top)[a.lft]
		all.Rune = 1
	}
	const fg, bg = terminal.AttrFgColor, terminal.AttrBgColor
	for y := a.top; a.holds() && y <= a.bot; y++ {
		if r := v.scr[y]; !v.planed(r) || slices.ContainsFunc(v.extraRow(r)[a.lft:a.rgt], func(e core.Extra) bool { return !veiled(&e) }) {
			all.Rune = 0
		}
		for _, c := range v.read(y)[a.lft:a.rgt] {
			attrs := all.Attrs & c.Attrs &^ (fg | bg | terminal.AttrUnderlineShape)
			if all.Attrs&terminal.AttrUnderlineShape == c.Attrs&terminal.AttrUnderlineShape {
				attrs |= c.Attrs & terminal.AttrUnderlineShape
			}
			if c.Fg != all.Fg || (c.Attrs^all.Attrs)&fg != 0 {
				all.Fg, all.Attrs = color.RGB{}, all.Attrs&^fg|terminal.AttrFgDefault
			}
			if c.Bg != all.Bg || (c.Attrs^all.Attrs)&bg != 0 {
				all.Bg, all.Attrs = color.RGB{}, all.Attrs&^bg|terminal.AttrBgDefault
			}
			all.Attrs = all.Attrs&(fg|bg) | attrs
		}
	}
	at := len(v.replies)
	v.replies = sgrOf(append(v.replies, "\x1b["...), all, core.Extra{})
	v.reply(at, "m")
}
