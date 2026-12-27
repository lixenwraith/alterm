package vt

import (
	"encoding/binary"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
)

// textMost bounds the bytes of a row kept as text, so that two hold any place in it
const textMost = 1<<16 - 1

// slot is what the pool has of a row beside its cells. A row starts as text, a packed row in the
// place of its cells, and stays so while each write goes on where the last ended; it is made
// cells by the first that does not, and as it is read a second time.
type slot struct {
	style                  uint64 // the last run's of its text
	n                      int32  // the cells that may hold anything, all of its text's: those past them are empty
	plane                  int32  // its row of extras plus one, 0 for none
	text                   uint16 // the bytes of its text, 0 for a row of cells
	run, from              uint16 // where the last run's head lies, whose length is written once it is asked for, and its first column
	size                   uint8  // the bytes each of the last run's runes takes, 0 for no run
	pairs                  bool   // it may hold a pair
	seen                   bool   // it was read once as text
	wraps, padded, changed bool   // padded where it wrapped at a wide rune that did not fit
}

// blankText is a row of text with none yet, whose style no pen has: the first run is so begun as
// every other is, and the length of the one before it written where the row's head goes
var blankText = slot{text: rowHead, style: ^uint64(0)}

// room is what pool row r's text may take, the storage of its cells
func (v *VT) room(r int32) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(&v.cells[int(r)*v.stride])), v.textRoom)
}

// packed is the text in b as the packed row it is: the length of its last run and its head are
// written here alone
func (s *slot) packed(b []byte) []byte {
	binary.LittleEndian.PutUint16(b[s.run:], uint16(s.n)-s.from)
	b[0] = s.marks()
	binary.LittleEndian.PutUint16(b[1:], uint16(s.n))
	return b[:s.text]
}

// marks are the row's as a line of history has them
func (s *slot) marks() byte {
	switch {
	case !s.wraps:
		return 0
	case s.padded:
		return markWraps | markPadded
	}
	return markWraps
}

// open ends the last run and begins one of style st, its runes of size bytes, and returns where
// those go; there is room for its head
func (s *slot) open(b []byte, size uint8, st uint64) int {
	binary.LittleEndian.PutUint16(b[s.run:], uint16(s.n)-s.from)
	h := (*[runHead]byte)(b[s.text:])
	h[2] = size
	binary.LittleEndian.PutUint64(h[3:], st)
	s.run, s.from, s.size, s.style = s.text, uint16(s.n), size, st
	return int(s.text) + runHead
}

// lay makes cells of pool row r's text
func (v *VT) lay(r int32) {
	s := &v.slots[r]
	v.packed = append(v.packed[:0], s.packed(v.room(r))...)
	unpack(v.cells[int(r)*v.stride:][:v.stride], v.packed)
	s.text = 0
}

// readText copies the cells of pool row r's text to out the first time it is read, and reports
// whether it did: most rows are read once, by the update that has them, and one that is read
// again is made cells
func (v *VT) readText(out []core.Cell, r int32) bool {
	s := &v.slots[r]
	if s.seen {
		v.lay(r)
		return false
	}
	s.seen = true
	unpack(out, s.packed(v.room(r)))
	return true
}

// reach has the text of row r end at column x, where k cells are to be written: in erased cells
// up to there, or with none where they cover all there is. It reports whether it could.
func (v *VT) reach(r int32, s *slot, x, k int) bool {
	switch {
	case x > int(s.n):
		return v.blankTo(r, s, x, bare)
	case x == int(s.n):
		return true
	case x == 0 && k >= int(s.n) && !v.insert:
		plane, wraps, padded := s.plane, s.wraps, s.padded
		*s = blankText
		s.plane, s.wraps, s.padded, s.changed = plane, wraps, padded, true
		return true
	}
	return false
}

// blankTo has the text of row r go on in erased cells of style st up to column x, and reports
// whether it could
func (v *VT) blankTo(r int32, s *slot, x int, st uint64) bool {
	b, at, k := v.room(r), int(s.text), x-int(s.n)
	if at+runHead+4*k > len(b) {
		return false
	}
	if st != s.style {
		at = s.open(b, 1, st)
	}
	end := at + int(s.size)*k
	clear(b[at:end])
	s.text, s.n = uint16(end), int32(x)
	return true
}

// eraseText erases the cells from column from to to where they lie past the text of row r, and
// reports whether it did: nothing is in them, and what e gives them a color of is text that goes on
func (v *VT) eraseText(r int32, s *slot, from, to int, e *core.Cell) bool {
	return from >= int(s.n) && (*e == empty || v.reach(r, s, from, 0) && v.blankTo(r, s, to, styleOf(e)))
}

// add has the text of row r go on in p, runes of a column each in the pen's style, at column x,
// and reports whether it could
func add[T byte | rune](v *VT, r int32, s *slot, x int, p []T) bool {
	if x != int(s.n) && !v.reach(r, s, x, len(p)) {
		return false
	}
	b, at, st := v.room(r), int(s.text), v.style()
	if at+2*runHead+4*len(p) > len(b) {
		return false
	}
	if unsafe.Sizeof(p[0]) > 1 && (st != s.style || s.size == 1) {
		k := 0
		for k < len(p) && p[k] <= 0xff {
			k++
		}
		if k > 0 {
			if st != s.style {
				at = s.open(b, 1, st)
			}
			for i, c := range p[:k] {
				b[at+i] = byte(c)
			}
			s.text, s.n = uint16(at+k), int32(x+k)
		}
		if p, x = p[k:], x+k; len(p) == 0 {
			return true
		}
		at = s.open(b, 4, st)
	} else if unsafe.Sizeof(p[0]) == 1 && (st != s.style || s.size == 4 && len(p) >= shorts) {
		at = s.open(b, 1, st)
	}
	if s.size == 1 {
		at += copy(b[at:], unsafe.Slice((*byte)(unsafe.Pointer(&p[0])), len(p)))
	} else {
		q := unsafe.Pointer(&b[at : at+4*len(p)][0])
		for _, c := range p {
			*(*uint32)(q) = uint32(c)
			q = unsafe.Add(q, 4)
		}
		at += 4 * len(p)
	}
	s.text, s.n = uint16(at), int32(x+len(p))
	return true
}

// addPair is add of rune c, two columns wide
func (v *VT) addPair(r int32, s *slot, x int, c rune) bool {
	if x != int(s.n) && !v.reach(r, s, x, 2) {
		return false
	}
	b, at, st := v.room(r), int(s.text), v.style()
	if at+runHead+8 > len(b) {
		return false
	}
	if st != s.style || s.size == 1 {
		at = s.open(b, 4, st)
	}
	binary.LittleEndian.PutUint64(b[at:], uint64(c)|uint64(second)<<32)
	s.text, s.n, s.pairs = uint16(at+8), int32(x+2), true
	return true
}

// last is the last cell of the text in b, of one at least: its rune, and the columns it takes
func (s *slot) last(b []byte) (c rune, cols int) {
	if s.size == 1 {
		return rune(b[s.text-1]), 1
	}
	if c := binary.LittleEndian.Uint32(b[s.text-4:]); c != second {
		return rune(c), 1
	}
	return rune(binary.LittleEndian.Uint32(b[s.text-8:])), 2
}

// relast puts c, a rune past a byte, in the place of the text's last cell of cols columns, one
// made two where it widens, and reports whether there was room
func (s *slot) relast(b []byte, c rune, cols int, widens bool) bool {
	if int(s.text)+runHead+8 > len(b) {
		return false
	}
	switch {
	case cols == 2:
		binary.LittleEndian.PutUint32(b[s.text-8:], uint32(c))
		return true
	case s.size == 4:
		s.text -= 4
	case int32(s.from) == s.n-1: // all of its run, whose runes take four bytes from here on
		s.text, s.size, b[s.run+2] = s.run+runHead, 4, 4
	default:
		s.text, s.n = s.text-1, s.n-1
		s.text = uint16(s.open(b, 4, s.style))
		s.n++
	}
	binary.LittleEndian.PutUint32(b[s.text:], uint32(c))
	if s.text += 4; widens {
		binary.LittleEndian.PutUint32(b[s.text:], second)
		s.text, s.n, s.pairs = s.text+4, s.n+1, true
	}
	return true
}

// cellsOf is pool row r's cells, stride of them, made of its text where it is kept so: whatever
// reads or writes cells asks for them here
func (v *VT) cellsOf(r int32) []core.Cell {
	if v.slots[r].text != 0 {
		v.lay(r)
	}
	return v.cells[int(r)*v.stride:][:v.stride]
}

// read is screen row y's cells, for what writes to none of them
func (v *VT) read(y int) []core.Cell { return v.cellsOf(v.scr[y])[:v.cols:v.cols] }

// row is screen row y's cells, for what may write to any of them
func (v *VT) row(y int) []core.Cell {
	s := &v.slots[v.scr[y]]
	row := v.read(y)
	s.n, s.pairs = int32(v.cols), true
	return row
}
