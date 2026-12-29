package vt

import (
	"bytes"
	"cmp"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"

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
// E is no mark: a line that the shell's editor holds.
func (v *VT) shell(arg []byte) {
	what, more, args := cut(arg)
	if string(what) == "E" {
		v.editor(more)
	}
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
		if v.status, n = 0, v.commands; args && !v.long {
			v.tells(more)
		}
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

// told is a command's line as its shell told it, by the command's number
type told struct {
	n    uint32
	line string
}

// toldMost bounds the bytes that the lines told take in all, each with toldHead of its own: past it
// the oldest are let go of
const toldMost, toldHead = 1 << 20, 32

// tells keeps the line of the command that just began, where the parameters behind its C have it, last
// of them and with every semicolon in it: cmdline_url's by %XX, as fish says it, or cmdline's as a
// shell's %q quotes one, as kitty's lines do
func (v *VT) tells(params []byte) {
	var line []byte
	for more := true; more; {
		if url, ok := bytes.CutPrefix(params, []byte("cmdline_url=")); ok {
			line = unescaped(url)
			break
		} else if word, ok := bytes.CutPrefix(params, []byte("cmdline=")); ok {
			line = unquoted(word)
			break
		}
		_, params, more = cut(params)
	}
	if len(line) == 0 || len(line) > core.LineMost {
		return
	}
	v.forget(v.eldest())
	for v.toldSize += len(line) + toldHead; v.toldSize > toldMost; {
		v.forget(v.told[0].n + 1)
	}
	v.told = append(v.told, told{v.commands, string(line)})
}

// forget lets go of the lines of commands from before number n
func (v *VT) forget(n uint32) {
	i := 0
	for ; i < len(v.told) && v.told[i].n < n; i++ {
		v.toldSize -= len(v.told[i].line) + toldHead
		v.told[i].line = ""
	}
	v.told = v.told[i:]
}

// eldest is the first command that a mark is held of, or the last there is: the lines of those
// before are let go of
func (v *VT) eldest() uint32 {
	eldest := v.commands
	for s, all := range v.marksOf {
		if s == 0 {
			all = all[v.seek(0, -v.hist.n, 0):]
		}
		i := slices.IndexFunc(all, func(m mark) bool { return m.n != 0 })
		switch {
		case i < 0:
			continue
		case all[i].n == unnumbered:
			return 0
		case i+1 < len(all) && all[i+1].line == all[i].line && all[i+1].x == all[i].x && all[i+1].n != 0:
			eldest = min(eldest, all[i+1].n) // the end of the one before, at the cell where this one began
		}
		eldest = min(eldest, all[i].n)
	}
	return eldest
}

// Line gives command n's line where the shell told it, and a mark of that one or of one before is held
func (v *VT) Line(dst []byte, n uint32) []byte {
	i, ok := slices.BinarySearchFunc(v.told, n, func(t told, n uint32) int { return cmp.Compare(t.n, n) })
	if !ok || n < v.eldest() {
		return dst
	}
	return append(dst, v.told[i].line...)
}

// edit is a line that a shell's editor said, text what it holds
type edit struct {
	core.Edit
	text []byte
}

// editor keeps the line of OSC 133;E;n;x;text: n is the digit of the question it answers, or none as a
// line begins, which is empty; x is its cursor; and text is the rest, every control character and % in
// it as %XX. One of any other form is dropped whole, and not counted.
func (v *VT) editor(params []byte) {
	n, params, _ := cut(params)
	at, text, whole := cut(params)
	x, err := strconv.ParseUint(string(at), 10, 32)
	if !whole || err != nil || x > core.LineMost || v.long || len(n) > 1 || len(n) == 1 && n[0]-'0' > 9 {
		return
	}
	asked := int32(-1)
	if len(n) == 1 {
		asked = int32(n[0] - '0')
	} else if x > 0 || len(text) > 0 {
		return
	}
	k := 0 // what is decoded lies ahead of what is read, in the same bytes
	for i := 0; i < len(text); i, k = i+1, k+1 {
		b := text[i]
		if b < ' ' || b == 0x7f {
			return
		}
		if b == '%' {
			if i+2 >= len(text) {
				return
			}
			d, ok := digits(text[i+1 : i+3])
			if !ok {
				return
			}
			b, i = byte(d), i+2
		}
		text[k] = b
	}
	if text = text[:k]; k > core.LineMost || !utf8.Valid(text) || bytes.IndexByte(text, 0) >= 0 {
		return
	}
	v.edits++
	e := &v.edited[v.edits%core.EditsHeld]
	e.Edit, e.text = core.Edit{N: v.edits, Commands: v.commands, Asked: asked, X: int32(x)}, append(e.text[:0], text...)
}

// Edit gives the n-th line that an editor said, where it is one of the last
func (v *VT) Edit(dst []byte, n uint32) ([]byte, core.Edit) {
	if e := &v.edited[n%core.EditsHeld]; e.N == n {
		return append(dst, e.text...), e.Edit
	}
	return dst, core.Edit{}
}

// unescaped is b with each %XX the byte it names, any other % as it is
func unescaped(b []byte) []byte {
	line := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		if b[i] == '%' && i+2 < len(b) {
			if n, ok := digits(b[i+1 : i+3]); ok {
				line, i = append(line, byte(n)), i+2
				continue
			}
		}
		line = append(line, b[i])
	}
	return line
}

// controls are the escapes of a letter that $'...' has, each with what it stands for
const controls = "a\ab\be\x1bE\x1bf\fn\nr\rt\tv\v"

// unquoted is the one word that b is to a shell, as printf %q of bash's and of zsh's quotes any text: a
// backslash ahead of a character, '...' and $'...', whose escapes are C's. It is nil where a quote is
// not closed.
func unquoted(b []byte) []byte {
	line := make([]byte, 0, len(b))
	for i := 0; i < len(b); i++ {
		c, isC := b[i], b[i] == '$' && i+1 < len(b) && b[i+1] == '\''
		switch {
		case c == '\\' && i+1 < len(b):
			i++
			line = append(line, b[i])
		case c == '\'' || isC:
			if isC {
				i++
			}
			for i++; i < len(b) && b[i] != '\''; i++ {
				if isC && b[i] == '\\' && i+1 < len(b) {
					n := 0
					line, n = escaped(line, b[i+1:])
					i += n
				} else {
					line = append(line, b[i])
				}
			}
			if i >= len(b) {
				return nil
			}
		default:
			line = append(line, c)
		}
	}
	return line
}

// escaped appends what the escape of $'...' stands for that b goes on with behind its backslash, and
// returns how many bytes of b that is
func escaped(line, b []byte) ([]byte, int) {
	number := func(from, most, base int) (n, end int) {
		for end = from; end < len(b) && end < from+most; end++ {
			d, ok := digits(b[end : end+1])
			if !ok || d >= base {
				break
			}
			n = n*base + d
		}
		return n, end
	}
	at := -1
	for i := 0; i < len(controls); i += 2 {
		if controls[i] == b[0] {
			at = i + 1
		}
	}
	switch c := b[0]; {
	case at >= 0:
		return append(line, controls[at]), 1
	case c >= '0' && c <= '7':
		n, end := number(0, 3, 8)
		return append(line, byte(n)), end
	case c == 'x':
		if n, end := number(1, 2, 16); end > 1 {
			return append(line, byte(n)), end
		}
	case c == 'u', c == 'U':
		if n, end := number(1, map[byte]int{'u': 4, 'U': 8}[c], 16); end > 1 {
			return utf8.AppendRune(line, rune(n)), end
		}
	case c == 'c' && len(b) > 1:
		return append(line, b[1]&0x1f), 2
	case c == '\\', c == '\'', c == '"', c == '?':
		return append(line, c), 1
	}
	return append(line, '\\', b[0]), 1
}
