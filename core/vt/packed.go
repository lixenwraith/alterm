package vt

import (
	"encoding/binary"
	"slices"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// A packed row is a row as a saved core has one (doc/core.md), and as history keeps it: a byte
// of these marks, two of how many cells it has, those in runs of one style, and behind them,
// where it may hold any, its extras in runs
const (
	markWraps   = 1 << iota // its text goes on in the row below
	markPadded              // its last cell is the padding of a wide rune that went on
	markChanged             // it changed since the last Damage, which is told of a screen's row alone
	markPlaned              // its extras are behind its cells
)

// The bytes ahead of a packed row's cells and of a run's runes, and those of a run of extras
const rowHead, runHead, extraRun = 1 + 2, 2 + 1 + 8, 2 + 8

// cellMost bounds the cells of a packed row, and a run, whose counts take two bytes: past them,
// wider than any screen, history keeps none
const cellMost = 1<<16 - 1

// shorts is how many runes one after another that fit a byte end a run of four bytes each: in a
// run of their own they save more than its head and that of one more behind them take
const shorts = 16

// halves are the attributes that make a pair of two cells, which a run's style leaves out: the
// second is the rune second, and so the one before it the first
const halves, second = terminal.AttrWide | terminal.AttrSpacer, ^uint32(0)

// laid is a cell as it lies in memory, its rune and its style: Go reads and writes a cell field
// by field and a color byte by byte
type laid struct {
	r  uint32
	st [2]uint32 // the colors and the attributes, eight bytes aligned to four
}

// cellSize is a cell's bytes, with no padding, as the boundary has it, for lies
const cellSize = 12

var _ [cellSize]byte = [unsafe.Sizeof(core.Cell{})]byte{}

func lies(cells []core.Cell) []laid {
	return unsafe.Slice((*laid)(unsafe.Pointer(unsafe.SliceData(cells))), len(cells))
}

func (c *laid) style() uint64 { return *(*uint64)(unsafe.Pointer(&c.st)) }

func styleOf(c *core.Cell) uint64 { return (*laid)(unsafe.Pointer(c)).style() }

func (c *laid) set(r uint32, style uint64) { c.r, *(*uint64)(unsafe.Pointer(&c.st)) = r, style }

// What a style has of a pair's two attributes, and the style of an empty cell
const styleWide, styleSpacer = uint64(terminal.AttrWide) << 48, uint64(terminal.AttrSpacer) << 48

var bare = styleOf(&empty)

// packedCells is how many cells packed row p has
func packedCells(p []byte) int { return int(binary.LittleEndian.Uint16(p[1:])) }

// pack appends row r of the pool, cols wide
func (v *VT) pack(b []byte, r int32, cols int) []byte {
	s, at := &v.slots[r], len(b)
	if s.text != 0 {
		b = append(b, s.packed(v.room(r))...)
	} else {
		n := 0
		b, n = packCells(append(b, s.marks(), 0, 0), v.cells[int(r)*v.stride:][:min(s.n, cellMost)])
		binary.LittleEndian.PutUint16(b[at+1:], uint16(n))
	}
	if s.plane != 0 {
		b[at] |= markPlaned
		b = packExtras(b, v.extraRow(r)[:min(int(s.n), cols, cellMost)], cols)
	}
	return b
}

// packCells appends the cells of row up to the last that holds anything, in runs of one style,
// each with its length, the bytes its runes take, 1 or 4, the style and the runes, and returns
// how many cells those are
func packCells(b []byte, row []core.Cell) ([]byte, int) {
	cells := lies(row)
	for len(cells) > 0 && cells[len(cells)-1].r == 0 && cells[len(cells)-1].style() == bare {
		cells = cells[:len(cells)-1]
	}
	n := len(cells)
	b = slices.Grow(b, (runHead+4)*n) // each cell a run of its own at the most
	for len(cells) > 0 {
		st := cells[0].style() &^ (styleWide | styleSpacer)
		head := b[len(b) : len(b)+runHead]
		b = b[:len(b)+runHead]
		size, k := 1, packBytes(b[len(b):cap(b)], cells, st)
		if k == 0 {
			size, k = 4, packRunes(b[len(b):cap(b)], cells, st)
		}
		binary.LittleEndian.PutUint16(head, uint16(k))
		head[2] = byte(size)
		binary.LittleEndian.PutUint64(head[3:], st)
		b, cells = b[:len(b)+size*k], cells[k:]
	}
	return b, n
}

// packBytes puts the runes of cells in b, a byte each, up to the first that fits none or is of
// another style than st, and returns how many it put: eight at a time, by their place from a
// pointer to either, which a slice moved along costs twice the instructions of
func packBytes(b []byte, cells []laid, st uint64) int {
	i, at, p, q := 0, 0, unsafe.Pointer(unsafe.SliceData(cells)), unsafe.Pointer(unsafe.SliceData(b[:len(cells)]))
	for ; i+8 <= len(cells); i, at = i+8, at+8*cellSize {
		c, d := (*[8]laid)(unsafe.Add(p, at)), (*[8]byte)(unsafe.Add(q, i))
		if c[0].style() != st || c[1].style() != st || c[2].style() != st || c[3].style() != st ||
			c[4].style() != st || c[5].style() != st || c[6].style() != st || c[7].style() != st ||
			c[0].r|c[1].r|c[2].r|c[3].r|c[4].r|c[5].r|c[6].r|c[7].r > 0xff {
			break
		}
		d[0], d[1], d[2], d[3] = byte(c[0].r), byte(c[1].r), byte(c[2].r), byte(c[3].r)
		d[4], d[5], d[6], d[7] = byte(c[4].r), byte(c[5].r), byte(c[6].r), byte(c[7].r)
	}
	for ; i < len(cells) && cells[i].style() == st && cells[i].r <= 0xff; i++ {
		b[i] = byte(cells[i].r)
	}
	return i
}

// packRunes puts the runes of cells in b, four bytes each and second for a pair's second, up to
// the first of another style than st or of shorts that fit a byte, and returns how many it put
func packRunes(b []byte, cells []laid, st uint64) int {
	b = b[:4*len(cells)]
	short := 0
	for i := range cells {
		r, other := cells[i].r, cells[i].style()^st
		if other != 0 {
			if other&^(styleWide|styleSpacer) != 0 {
				return i
			}
			if other&styleSpacer != 0 {
				r = second
			}
		}
		if short++; r > 0xff {
			short = 0
		} else if short == shorts {
			return i + 1 - shorts
		}
		binary.LittleEndian.PutUint32(b[4*i:], r)
	}
	return len(cells)
}

// packExtras appends a row's extras as runs of one, each behind its length, up to column cols:
// past those given the cells are empty and hold none
func packExtras(b []byte, extras []core.Extra, cols int) []byte {
	ext := unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(extras))), len(extras))
	for x := 0; x < cols; {
		e, end := uint64(0), x
		if x < len(ext) {
			e = ext[x]
		}
		for end < len(ext) && ext[end] == e {
			end++
		}
		if end == len(ext) && e == 0 {
			end = cols
		}
		end = min(end, x+cellMost)
		b = binary.LittleEndian.AppendUint16(b, uint16(end-x))
		b = binary.LittleEndian.AppendUint64(b, e)
		x = end
	}
	return b
}

// unpack writes packed row p to dst, which has room for its cells, the ones past them empty,
// and returns what lies behind them
func unpack(dst []core.Cell, p []byte) []byte {
	n := packedCells(p)
	out := lies(dst[:n])
	for p = p[rowHead:]; len(out) > 0; {
		k, size, st := int(binary.LittleEndian.Uint16(p)), int(p[2]), binary.LittleEndian.Uint64(p[3:])
		if size == 1 {
			unpackBytes(out[:k], p[runHead:runHead+k], st)
		} else {
			unpackRunes(out[:k], p[runHead:runHead+4*k], st)
		}
		out, p = out[k:], p[runHead+size*k:]
	}
	clearCells(dst[n:])
	return p
}

// unpackBytes writes a cell of style st for each byte of p, its rune, to out, which is as long. Two
// cells at a time are three words, the first's rune and half its style, the rest of that and the
// second's rune, and the second's style: a row waits on its stores, which are four cell by cell.
func unpackBytes(out []laid, p []byte, st uint64) {
	i, at, c, q := 0, 0, unsafe.Pointer(unsafe.SliceData(out)), unsafe.Pointer(unsafe.SliceData(p[:len(out)]))
	lo, hi := st<<32, st>>32
	for ; i+8 <= len(out); i, at = i+8, at+8*cellSize {
		o, r := (*[12]uint64)(unsafe.Add(c, at)), (*[8]byte)(unsafe.Add(q, i))
		o[0], o[1], o[2] = lo|uint64(r[0]), hi|uint64(r[1])<<32, st
		o[3], o[4], o[5] = lo|uint64(r[2]), hi|uint64(r[3])<<32, st
		o[6], o[7], o[8] = lo|uint64(r[4]), hi|uint64(r[5])<<32, st
		o[9], o[10], o[11] = lo|uint64(r[6]), hi|uint64(r[7])<<32, st
	}
	for ; i < len(out); i++ {
		out[i].set(uint32(p[i]), st)
	}
}

// unpackRunes is unpackBytes of runes in four bytes, second making a pair of its cell and the one
// before it: a run has none where no rune has the highest bit
func unpackRunes(out []laid, p []byte, st uint64) {
	i, at, c, q := 0, 0, unsafe.Pointer(unsafe.SliceData(out)), unsafe.Pointer(unsafe.SliceData(p[:4*len(out)]))
	lo, hi, all := st<<32, st>>32, uint32(0)
	for ; i+4 <= len(out); i, at = i+4, at+4*cellSize {
		o, r := (*[6]uint64)(unsafe.Add(c, at)), (*[4]uint32)(unsafe.Add(q, 4*i))
		o[0], o[1], o[2] = lo|uint64(r[0]), hi|uint64(r[1])<<32, st
		o[3], o[4], o[5] = lo|uint64(r[2]), hi|uint64(r[3])<<32, st
		all |= r[0] | r[1] | r[2] | r[3]
	}
	for ; i < len(out); i++ {
		r := binary.LittleEndian.Uint32(p[4*i:])
		out[i].set(r, st)
		all |= r
	}
	if all>>31 == 0 {
		return
	}
	for i := 1; i < len(out); i++ { // no run begins with a second
		if out[i].r == second {
			out[i].set(0, st|styleSpacer)
			out[i-1].set(out[i-1].r, st|styleWide)
		}
	}
}

// behind is what lies behind the cells of packed row p, its extras where it has any
func behind(p []byte) []byte {
	n := packedCells(p)
	for p = p[rowHead:]; n > 0; {
		k := int(binary.LittleEndian.Uint16(p))
		p, n = p[runHead+int(p[2])*k:], n-k
	}
	return p
}

// full is whether packed row p, of no extras, has no cell or ends in one that is not erased
func full(p []byte) bool {
	if len(p) == rowHead || p[len(p)-1] != 0 {
		return true
	}
	n := packedCells(p)
	for p = p[rowHead:]; ; { // most runes in four bytes end in a zero too
		k, size := int(binary.LittleEndian.Uint16(p)), int(p[2])
		if n -= k; n == 0 {
			return size == 4 && binary.LittleEndian.Uint32(p[len(p)-4:]) != 0
		}
		p = p[runHead+size*k:]
	}
}

// paired is whether packed row p begins with a pair
func paired(p []byte) bool {
	const at = rowHead + runHead + 4 // the second rune of a first run of four bytes each
	return len(p) >= at+4 && p[rowHead+2] == 4 && binary.LittleEndian.Uint32(p[at:]) == second
}

// unpackExtras writes the extras of a packed row, whose runs are at p, to dst
func unpackExtras(dst []core.Extra, p []byte) {
	for len(dst) > 0 {
		k, w := int(binary.LittleEndian.Uint16(p)), binary.LittleEndian.Uint64(p[2:])
		fillExtras(dst[:k], *(*core.Extra)(unsafe.Pointer(&w)))
		dst, p = dst[k:], p[extraRun:]
	}
}

// nothing is empty cells, which clearCells copies: a copy is a tenth of the instructions of a loop
var nothing = slices.Repeat([]core.Cell{empty}, 256)

// clearCells makes cells empty
func clearCells(cells []core.Cell) {
	for len(cells) > 0 {
		cells = cells[copy(cells, nothing):]
	}
}
