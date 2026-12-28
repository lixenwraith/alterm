package vt

import (
	"cmp"
	"math"
	"slices"
	"strconv"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// mark is one that a shell printed. It stands before a cell of its row, or past the last. The
// marks of a screen lie beside its rows, in the order of their cells, and the main screen's with
// history's: a line keeps its number as it scrolls off, so none is touched by that.
type mark struct {
	line uint32 // the low half of its line's number, and on the alternate screen its row
	n    uint32 // the command that a C began or a D ended, 0 for none
	x    uint16
	what uint16 // its kind, and from kindBits up what a D said as status, 0 where it said none
}

const kindBits = 3

// unnumbered is the command of a mark saved by a core that numbered none
const unnumbered = math.MaxUint32

func (m mark) kind() uint8 { return uint8(m.what & (1<<kindBits - 1)) }

// is is whether m is a mark of kind, as Core.Mark is asked for one
func (m mark) is(kind uint8) bool {
	return m.kind() == kind || kind == core.MarkFailed && m.kind() == core.MarkEnd && m.n != 0 && m.what>>kindBits > 1
}

// at is m as Core.Mark gives it, on row y
func (m mark) at(y int32) core.Mark {
	f := core.Mark{Y: y, X: int32(m.x), Status: int32(m.what>>kindBits) - 1}
	if m.n != unnumbered {
		f.Command = m.n
	}
	return f
}

// statusOf is a D's status as a mark and VT.status have it: one more than it is, 0 for none
func statusOf(status []byte) uint16 {
	n, err := strconv.ParseUint(string(status), 10, 8)
	if err != nil {
		return 0
	}
	return uint16(n) + 1
}

// shell acts on OSC 133: A as a prompt begins, B as the command line does, C as a command does
// and D as it ends, with its status. A D with no C ahead of it ends none, but where it is one said
// again, as zsh does: once ahead of its sign for output that ends in no line's end, and once by its hook.
func (v *VT) shell(arg []byte) {
	what, more, args := cut(arg)
	if len(what) != 1 || what[0] < 'A' || what[0] > 'D' {
		return
	}
	kind, status, n := what[0]-'A'+core.MarkPrompt, uint16(0), uint32(0)
	switch kind {
	case core.MarkPrompt:
		for args {
			var is []byte
			if is, more, args = cut(more); string(is) == "k=s" || string(is) == "k=c" {
				return // the prompt of a line that goes on
			}
		}
	case core.MarkOutput:
		v.commands++
		v.status, n = 0, v.commands
	case core.MarkEnd:
		is, _, _ := cut(more)
		if status = statusOf(is); v.lastMark == core.MarkOutput {
			v.status, n = status, v.commands
		}
	}
	again := kind == core.MarkEnd && v.lastMark == core.MarkEnd && status > 0
	v.lastMark = kind
	v.lays(uint16(kind)|status<<kindBits, n, again)
}

// base is the number screen s's top row has among its marks
func (v *VT) base(s int) uint32 {
	if s == 0 {
		return uint32(v.lines)
	}
	return 0
}

// ahead is whether m stands ahead of cell x of row y, base being the number of row 0
func (m *mark) ahead(base uint32, y, x int) bool {
	at := int(int32(m.line - base))
	return at < y || at == y && int(m.x) < x
}

// seek is the place among screen s's marks of the first at cell x of row y or behind it: most
// often of the last few, looked at one after another, or else found by halving
func (v *VT) seek(s, y, x int) int {
	all, base := v.marksOf[s], v.base(s)
	hi := len(all)
	for last := max(hi-8, 0); hi > last; hi-- {
		if all[hi-1].ahead(base, y, x) {
			return hi
		}
	}
	lo := 0
	for lo < hi {
		if m := (lo + hi) / 2; all[m].ahead(base, y, x) {
			lo = m + 1
		} else {
			hi = m
		}
	}
	return lo
}

// lays puts a mark where the next rune goes: past the row's last cell where that wraps first.
// A row kept as text has none past its end, so what goes on there moves none. One said again is of the
// command that the same one there is of.
func (v *VT) lays(what uint16, n uint32, again bool) {
	x, s := v.x, v.alt
	if v.wrapNext {
		x++
	}
	if r := v.scr[v.y]; x > int(v.slots[r].n) {
		v.cellsOf(r)
	}
	if len(v.marksOf[s]) == cap(v.marksOf[s]) {
		v.shed()
		v.marksOf[s] = slices.Grow(v.marksOf[s], len(v.marksOf[s])/2+16)
	}
	x = min(x, cellMost)
	m, i := mark{v.base(s) + uint32(v.y), n, uint16(x), what}, v.seek(s, v.y, x)
	all := v.marksOf[s]
	for i < len(all) && all[i].line == m.line && all[i].x == m.x && all[i].kind() < m.kind() {
		i++
	}
	switch {
	case i < len(all) && all[i].line == m.line && all[i].x == m.x && all[i].kind() == m.kind():
		if again && all[i].what == what {
			m.n = all[i].n
		}
		all[i] = m
	case i == len(all) && (i < core.MarkMost || all[i-core.MarkMost].line != m.line) || // the last of all, as most are
		v.seek(s, v.y+1, 0)-v.seek(s, v.y, 0) < core.MarkMost:
		v.marksOf[s], v.marked = slices.Insert(all, i, m), true
	}
}

// wrapMarked is the rest of wrap where there are marks: those that stand where the text would
// have gone on go with it to the next row, but where other text is behind them, past the right
// margin or in a last column too narrow for a wide rune
func (v *VT) wrapMarked() {
	y, x := v.y, v.x
	if v.wrapNext {
		x++
	}
	from, to := v.seek(v.alt, y, x), v.seek(v.alt, y, x+1)
	var over []mark
	if from < to && (x == v.cols || v.read(y)[x].Rune == 0 && v.read(y)[x].Attrs&terminal.AttrSpacer == 0) {
		over = slices.Clone(v.marksOf[v.alt][from:to])
		v.marksOf[v.alt] = slices.Delete(v.marksOf[v.alt], from, to)
	}
	v.lineFeed()
	v.x = v.lft
	for _, m := range over {
		v.lays(m.what, m.n, false)
	}
}

// shed lets go of the marks above history's oldest line
func (v *VT) shed() {
	all := v.marksOf[0]
	if all = all[:copy(all, all[v.seek(0, -v.hist.n, 0):])]; cap(all) > 4096 && len(all) < cap(all)/4 {
		all = slices.Clone(all)
	}
	v.marksOf[0] = all
}

// remark moves the marks on rows first to last of screen s to the cells that to says, or lets
// go of those it has none for
func (v *VT) remark(s, first, last int, to func(y, x int) (int, int, bool)) {
	base, lo, hi := v.base(s), v.seek(s, first, 0), v.seek(s, last+1, 0)
	all := v.marksOf[s]
	kept := all[lo:lo]
	for _, m := range all[lo:hi] {
		if y, x, ok := to(int(int32(m.line-base)), int(m.x)); ok {
			kept = append(kept, mark{base + uint32(y), m.n, uint16(x), m.what})
		}
	}
	v.marksOf[s] = slices.Delete(all, lo+len(tidy(kept, base)), hi)
}

// tidy puts marks in the order of their cells, one of a kind at each, the one that stood
// furthest, and no more to a row than it may hold
func tidy(all []mark, base uint32) []mark {
	slices.SortStableFunc(all, func(a, b mark) int {
		return cmp.Or(cmp.Compare(int32(a.line-base), int32(b.line-base)), cmp.Compare(a.x, b.x), cmp.Compare(a.kind(), b.kind()))
	})
	kept := all[:0]
	for i, m := range all {
		if i+1 < len(all) && all[i+1].line == m.line && all[i+1].x == m.x && all[i+1].kind() == m.kind() {
			continue
		}
		if n := len(kept); n < core.MarkMost || kept[n-core.MarkMost].line != m.line {
			kept = append(kept, m)
		}
	}
	return kept
}

// unmark is what an erase of cells from to to of row y does to its marks: one it begins at
// stays, and those it passes over go
func (v *VT) unmark(y, from, to int) {
	v.remark(v.alt, y, y, func(y, x int) (int, int, bool) { return y, x, x <= from || x >= to && to < v.cols })
}

// unmarkRows lets go of every mark on rows first to last of screen s
func (v *VT) unmarkRows(s, first, last int) {
	v.marksOf[s] = slices.Delete(v.marksOf[s], v.seek(s, first, 0), max(v.seek(s, last+1, 0), v.seek(s, first, 0)))
}

// scrollMarks moves the marks on rows top to bot down n rows, or up where n is negative, and
// lets go of those moved past either
func (v *VT) scrollMarks(top, bot, n int) {
	v.remark(v.alt, top, bot, func(y, x int) (int, int, bool) { return y + n, x, y+n >= top && y+n <= bot })
}

// between is whether a mark at column x is of the text between the side margins
func (v *VT) between(x int) bool { return x >= v.lft && (x < v.rgt || v.rgt == v.cols) }

// moveMarks is what n cells put at column x of row y, or taken out there where n is negative,
// do to its marks: what is put before one comes behind it, and one of a cell gone goes
func (v *VT) moveMarks(y, x, n int) {
	v.remark(v.alt, y, y, func(y, at int) (int, int, bool) {
		switch {
		case at <= x || !v.between(at):
			return y, at, true
		case n > 0:
			return y, at + n, at+n < v.rgt
		}
		return y, at + n, at >= x-n
	})
}

// Mark finds the mark of kind nearest cell x of row y, history's below 0
func (v *VT) Mark(kind uint8, y, x int, back bool) (core.Mark, bool) {
	for i := range v.marksOf {
		s := i // the main screen's, with history's, and then those of the alternate one shown
		if back {
			s = 1 - i
		}
		if s > v.alt {
			continue
		}
		all, base := v.marksOf[s], v.base(s)
		lo, hi := 0, len(all)
		if s == 0 {
			if lo = v.seek(0, -v.hist.n, 0); v.alt == 1 {
				hi = v.seek(0, 0, 0)
			}
		}
		at, step := max(v.seek(s, y, x), lo), 1
		if back {
			at, step = min(v.seek(s, y, x), hi)-1, -1
		}
		for ; at >= lo && at < hi; at += step {
			if !all[at].is(kind) {
				continue
			}
			if f := all[at].at(int32(all[at].line - base)); int(f.Y) != y || int(f.X) != x {
				return f, true
			}
		}
	}
	return core.Mark{}, false
}

func (v *VT) Dir(dst []byte) []byte { return append(dst, v.dir...) }
