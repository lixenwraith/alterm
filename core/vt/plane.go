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

// mix sets what a cell written now takes past its twelve bytes: the ink's
// link, its underline's color where the pen underlines, and its protection
func (v *VT) mix() {
	v.wet = v.ink
	if v.pen.Attrs&terminal.AttrUnderline == 0 {
		v.wet.Under, v.wet.Kind = color.RGB{}, core.UnderText
	}
	if v.guard {
		v.wet.Kind |= guarded
	}
	v.inked = !dry(&v.wet)
}

// dry is whether x is no extra, read as the word it is
func dry(x *core.Extra) bool { return *(*uint64)(unsafe.Pointer(x)) == 0 }

// pooled is the pool row that row y lies in, history's below 0, and whether one does
func (v *VT) pooled(y int) (int32, bool) {
	switch at := len(v.hist) + y; {
	case y >= 0 && y < v.rows:
		return v.scr[y], true
	case y < 0 && at >= 0:
		return v.line(at), true
	}
	return 0, false
}

// planed is whether pool row r has a row of extras
func (v *VT) planed(r int32) bool { return v.plane != nil && v.plane[r] != 0 }

func (v *VT) Planes(dst []uint64, y, n int) []uint64 {
	dst = bitset(dst, n)
	if v.plane == nil {
		return dst
	}
	for i := range n {
		if r, ok := v.pooled(y + i); ok && v.plane[r] != 0 {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

func (v *VT) Extras(dst []core.Extra, y, n int) {
	for i := range n {
		out := dst[i*v.cols : (i+1)*v.cols]
		if r, ok := v.pooled(y + i); ok && v.planed(r) {
			copy(out, v.extraRow(r))
			for x := range out {
				out[x].Kind &^= guarded
			}
		} else {
			clear(out)
		}
	}
}

// extraRow is pool row r's row of extras, stride long, made where it has none:
// the plane is made with its first
func (v *VT) extraRow(r int32) []core.Extra {
	if v.plane == nil {
		v.plane = make([]int32, len(v.wraps))
	}
	if v.plane[r] == 0 {
		if len(v.spares) == 0 { // doubled, but never past a row for each of the pool's
			n := len(v.extras) / v.stride
			m := min(max(2*n, 8), len(v.wraps))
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
		v.plane[r] = e + 1
	}
	return v.extras[int(v.plane[r]-1)*v.stride:][:v.stride]
}

// unplane gives pool row r's row of extras back, the row now holding none
func (v *VT) unplane(r int32) {
	if v.planed(r) {
		v.spares = append(v.spares, v.plane[r]-1)
		v.plane[r] = 0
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
