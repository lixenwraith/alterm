//go:build alterm_capi

// Command capi is libaltcore, the core in Go as a C library: built with
// -buildmode=c-shared, its functions are altcore.h's, to whose declarations the C
// compiler holds each. A core freed or never made ends the process, by Go's panic.
package main

// #cgo CFLAGS: -I${SRCDIR}/..
// #include "altcore.h"
// typedef const uint8_t core_in; // what a core reads: Go has no const
// typedef const uint32_t core_words;
import "C"

import (
	"runtime/cgo"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
)

func main() {}

// at is the core c names: a cgo.Handle's number as a pointer to a struct that the header
// leaves open, so that Go's collector never follows it
func at(c *C.struct_core) *vt.VT { return cgo.Handle(uintptr(unsafe.Pointer(c))).Value().(*vt.VT) }

// of is the n values at p, the caller's
func of[T, U any](p *U, n int) []T { return unsafe.Slice((*T)(unsafe.Pointer(p)), n) }

// words is the words at p that hold a bit for each of n rows
func words(p *C.uint64_t, n int) []uint64 { return of[uint64](p, (n+63)/64) }

// put writes b at buf where size is as much, and is its length
func put(b []byte, buf *C.uint8_t, size C.size_t) C.size_t {
	if len(b) <= int(size) {
		copy(of[byte](buf, len(b)), b)
	}
	return C.size_t(len(b))
}

//export core_abi
func core_abi() C.uint32_t { return core.ABI }

//export core_new
func core_new(cols, rows, history C.int32_t) *C.struct_core {
	h := cgo.NewHandle(vt.New(int(cols), int(rows), int(history)))
	return *(**C.struct_core)(unsafe.Pointer(&h))
}

//export core_free
func core_free(c *C.struct_core) { cgo.Handle(uintptr(unsafe.Pointer(c))).Delete() }

//export core_feed
func core_feed(c *C.struct_core, p *C.core_in, n C.size_t) { at(c).Feed(of[byte](p, int(n))) }

//export core_resize
func core_resize(c *C.struct_core, cols, rows C.int32_t) { at(c).Resize(int(cols), int(rows)) }

//export core_rows
func core_rows(c *C.struct_core, cells *C.struct_core_cell, y, n C.int32_t) {
	v := at(c)
	v.Rows(of[core.Cell](cells, int(n)*int(v.State().Cols)), int(y), int(n))
}

//export core_extras
func core_extras(c *C.struct_core, extras *C.struct_core_extra, y, n C.int32_t) {
	v := at(c)
	v.Extras(of[core.Extra](extras, int(n)*int(v.State().Cols)), int(y), int(n))
}

//export core_wraps
func core_wraps(c *C.struct_core, w *C.uint64_t, y, n C.int32_t) {
	at(c).Wraps(words(w, int(n)), int(y), int(n))
}

//export core_planes
func core_planes(c *C.struct_core, w *C.uint64_t, y, n C.int32_t) {
	at(c).Planes(words(w, int(n)), int(y), int(n))
}

//export core_damage
func core_damage(c *C.struct_core, w *C.uint64_t) C.uint32_t {
	v := at(c)
	_, scrolled := v.Damage(words(w, int(v.State().Rows)))
	return C.uint32_t(scrolled)
}

//export core_state
func core_state(c *C.struct_core, state *C.struct_core_state) {
	*(*core.State)(unsafe.Pointer(state)) = at(c).State()
}

//export core_palette
func core_palette(c *C.struct_core, w *C.uint32_t) { at(c).Palette(of[uint32](w, core.PaletteLen)) }

//export core_own
func core_own(c *C.struct_core, w *C.core_words, n C.size_t, may C.uint8_t) {
	at(c).Own(of[uint32](w, int(n)), uint8(may))
}

//export core_answer
func core_answer(c *C.struct_core, n C.uint32_t, p *C.core_in, size C.size_t) {
	at(c).Answer(uint32(n), of[byte](p, int(size)))
}

//export core_link
func core_link(c *C.struct_core, n C.uint32_t, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Link(nil, uint32(n)), buf, size)
}

//export core_cluster
func core_cluster(c *C.struct_core, n C.uint32_t, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Cluster(nil, rune(n)), buf, size)
}

//export core_replies
func core_replies(c *C.struct_core, buf *C.uint8_t, size C.size_t) C.size_t {
	v := at(c)
	n := v.Waiting()
	if n <= int(size) {
		v.Replies(of[byte](buf, n)[:0])
	}
	return C.size_t(n)
}

//export core_title
func core_title(c *C.struct_core, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Title(nil), buf, size)
}

//export core_dir
func core_dir(c *C.struct_core, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Dir(nil), buf, size)
}

//export core_line
func core_line(c *C.struct_core, n C.uint32_t, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Line(nil, uint32(n)), buf, size)
}

//export core_edit
func core_edit(c *C.struct_core, n C.uint32_t, buf *C.uint8_t, size C.size_t, of *C.struct_core_edit) C.size_t {
	text, e := at(c).Edit(nil, uint32(n))
	*(*core.Edit)(unsafe.Pointer(of)) = e
	return put(text, buf, size)
}

//export core_mark
func core_mark(c *C.struct_core, kind C.uint8_t, y, x, back C.int32_t, found *C.struct_core_mark) C.int32_t {
	m, ok := at(c).Mark(uint8(kind), int(y), int(x), back != 0)
	if *(*core.Mark)(unsafe.Pointer(found)) = m; ok {
		return 1
	}
	return 0
}

//export core_where
func core_where(c *C.struct_core, lines C.uint64_t, y, x, rows C.int32_t, found *C.struct_core_place) C.uint8_t {
	at, is := at(c).Where(uint64(lines), int(y), int(x), int(rows))
	*(*core.Place)(unsafe.Pointer(found)) = at
	return C.uint8_t(is)
}

//export core_clipboard
func core_clipboard(c *C.struct_core, sel C.int32_t, buf *C.uint8_t, size C.size_t, set *C.uint32_t) C.size_t {
	b, copies := at(c).Clipboard(nil, int(sel))
	*set = C.uint32_t(copies)
	return put(b, buf, size)
}

//export core_save
func core_save(c *C.struct_core, n C.int32_t, buf *C.uint8_t, size C.size_t) C.size_t {
	return put(at(c).Save(nil, int(n)), buf, size)
}

//export core_load
func core_load(c *C.struct_core, p *C.core_in, n C.size_t) C.int32_t {
	if at(c).Load(of[byte](p, int(n))) {
		return 1
	}
	return 0
}
