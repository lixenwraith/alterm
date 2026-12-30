package vt

import (
	"bytes"
	"math"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// linkMax is how many links a core holds, the newest; uriMax and idMax bound a
// link's URI and id, past which an OSC 8 opens none, or one with no id
const linkMax, uriMax, idMax = 1024, 2048, 250

// link is a link held: its number, slot n%linkMax's while no later link takes
// the slot, and what an OSC 8 named it by
type link struct {
	n       uint32
	id, uri []byte
}

// link is the number of the link of id and uri: one held with the same id, if
// it has one, and URI, or a new one numbered past every number before, none
// once numbers run out, so a number names no other link than its own
func (v *VT) link(id, uri []byte) uint32 {
	if len(id) > 0 {
		for i := range v.links {
			if l := &v.links[i]; l.n != 0 && bytes.Equal(l.id, id) && bytes.Equal(l.uri, uri) {
				return l.n
			}
		}
	}
	if v.lastLink == math.MaxUint32 {
		return 0
	}
	if v.links == nil {
		v.links = make([]link, linkMax)
	}
	v.lastLink++
	l := &v.links[v.lastLink%linkMax]
	l.n, l.id, l.uri = v.lastLink, append(l.id[:0], id...), append(l.uri[:0], uri...)
	return v.lastLink
}

func (v *VT) Link(dst []byte, n uint32) []byte {
	if n == 0 || len(v.links) == 0 || v.links[n%linkMax].n != n {
		return dst
	}
	return append(dst, v.links[n%linkMax].uri...)
}

// veil marks a concealed cell in the plane, whose underline is not drawn: a color there where its underline has
// none of its own. A core that knows of none has the cell drawn, so one takes it saved so.
var veil = color.RGB{B: 1}

func veiled(e *core.Extra) bool { return e.Under == veil && e.Kind&^guarded == core.UnderText }

// mix sets what a cell written now takes past its twelve bytes: the ink's
// link, its underline's color where the pen underlines, and its protection
func (v *VT) mix() {
	v.wet = v.ink
	if v.pen.Attrs&terminal.AttrUnderline == 0 {
		v.wet.Under, v.wet.Kind = color.RGB{}, core.UnderText
	}
	if v.pen.Rune != 0 {
		v.wet.Under, v.wet.Kind = veil, core.UnderText
	}
	if v.guard {
		v.wet.Kind |= guarded
	}
	v.inked = !dry(&v.wet)
}

// dry is whether x is no extra, read as the word it is
func dry(x *core.Extra) bool { return *(*uint64)(unsafe.Pointer(x)) == 0 }

// planed is whether pool row r has a row of extras
func (v *VT) planed(r int32) bool { return v.slots[r].plane != 0 }

func (v *VT) Planes(dst []uint64, y, n int) []uint64 {
	dst = v.marks(bitset(dst, n), y, n, markPlaned)
	if v.extras == nil { // no cell of a screen took one yet
		return dst
	}
	for i := max(-y, 0); i < min(n, v.rows-y); i++ {
		if v.planed(v.scr[y+i]) {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	for i := max(core.Behind-y, 0); i < n && v.isBehind(y+i); i++ {
		if v.planed(v.screens[0][y+i-core.Behind]) {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

func (v *VT) Extras(dst []core.Extra, y, n int) {
	for i := range n {
		row, out := y+i, dst[i*v.cols:(i+1)*v.cols]
		var p []byte
		if row < 0 && row >= -v.hist.n {
			p = v.hist.row(v.hist.n + row)
		}
		switch {
		case row >= 0 && row < v.rows && v.planed(v.scr[row]):
			copy(out, v.extraRow(v.scr[row]))
		case v.isBehind(row) && v.planed(v.screens[0][row-core.Behind]):
			copy(out, v.extraRow(v.screens[0][row-core.Behind]))
		case p != nil && p[0]&markPlaned != 0:
			unpackExtras(out, behind(p))
		default:
			clear(out)
			continue
		}
		for x := range out {
			if e := &out[x]; !dry(e) {
				if e.Kind &^= guarded; veiled(e) {
					e.Under, e.Kind = color.RGB{}, core.Concealed
				}
			}
		}
	}
}

// extraRow is pool row r's row of extras, stride long, made where it has none:
// the plane is made with its first
func (v *VT) extraRow(r int32) []core.Extra {
	s := &v.slots[r]
	if s.plane == 0 {
		if len(v.spares) == 0 { // doubled, but never past a row for each of the pool's
			n := len(v.extras) / v.stride
			m := min(max(2*n, 8), len(v.slots))
			extras := make([]core.Extra, m*v.stride)
			copy(extras, v.extras)
			v.extras = extras
			for e := m - 1; e >= n; e-- {
				v.spares = append(v.spares, int32(e))
			}
		}
		e := v.spares[len(v.spares)-1]
		v.spares = v.spares[:len(v.spares)-1]
		clear(v.extras[int(e)*v.stride:][:v.stride])
		s.plane = e + 1
	}
	return v.extras[int(s.plane-1)*v.stride:][:v.stride]
}

// unplane gives pool row r's row of extras back, the row now holding none
func (v *VT) unplane(r int32) {
	if s := &v.slots[r]; s.plane != 0 {
		v.spares = append(v.spares, s.plane-1)
		s.plane = 0
	}
}

// release gives pool row r back to the pool, with its row of extras
func (v *VT) release(r int32) {
	v.unplane(r)
	v.free = append(v.free, r)
}

// paint gives the cells from x to x+n of pool row r, just written in row,
// what a cell written now takes, and the cells mend erased beside them none
func (v *VT) paint(r int32, row []core.Cell, x, n int) {
	if !v.inked && !v.planed(r) {
		return
	}
	ext := v.extraRow(r)
	fillExtras(ext[x:x+n], v.wet)
	v.unmend(row, ext, x, x+n)
}

// unpaint takes the extras of cells from to to of pool row r, just erased in
// row, and of those mend erased beside them; a row erased whole holds none
func (v *VT) unpaint(r int32, row []core.Cell, from, to int) {
	switch {
	case !v.planed(r):
	case from == 0 && to == v.cols:
		v.unplane(r)
	default:
		ext := v.extraRow(r)
		clear(ext[from:to])
		v.unmend(row, ext, from, to)
	}
}

// unmend takes the extras of the cells mend erased about an edit from from to
// to: an erased cell holds none, and no cell written is one
func (v *VT) unmend(row []core.Cell, ext []core.Extra, from, to int) {
	e := v.erased()
	if from > 0 && row[from-1] == e {
		ext[from-1] = core.Extra{}
	}
	if to < len(row) && row[to] == e {
		ext[to] = core.Extra{}
	}
}

// fillExtras fills extras with x, as words: Go writes a struct field by field
func fillExtras(extras []core.Extra, x core.Extra) {
	w := unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(extras))), len(extras))
	xw := *(*uint64)(unsafe.Pointer(&x))
	for i := range w {
		w[i] = xw
	}
}

// An Extra is eight bytes with no padding, for fillExtras and the wire
var _ [8]byte = [unsafe.Sizeof(core.Extra{})]byte{}
