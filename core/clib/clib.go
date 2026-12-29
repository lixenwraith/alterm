//go:build (linux || freebsd) && !alterm_nogui

// Package clib is a core in another language: a core.Core over the functions of
// altcore.h, of any library that has them. It calls through purego, so nothing that
// imports it links cgo. doc/core.md says what a library and its caller hold to.
package clib

import (
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"slices"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/lixenwraith/alterm/core"
)

// The functions of altcore.h by their place in a Library
const (
	fnABI = iota
	fnNew
	fnFree
	fnFeed
	fnResize
	fnRows
	fnExtras
	fnWraps
	fnPlanes
	fnDamage
	fnState
	fnPalette
	fnLink
	fnCluster
	fnReplies
	fnTitle
	fnClipboard
	fnSave
	fnLoad
	fnMark
	fnDir
	fnOwn
	fnAnswer
	fnLine
	fnWhere
	fnEdit
	functions
)

var names = [functions]string{fnABI: "core_abi", fnNew: "core_new", fnFree: "core_free", fnFeed: "core_feed", fnResize: "core_resize",
	fnRows: "core_rows", fnExtras: "core_extras", fnWraps: "core_wraps", fnPlanes: "core_planes", fnDamage: "core_damage",
	fnState: "core_state", fnPalette: "core_palette", fnLink: "core_link", fnCluster: "core_cluster", fnReplies: "core_replies",
	fnTitle: "core_title", fnClipboard: "core_clipboard", fnSave: "core_save", fnLoad: "core_load", fnMark: "core_mark", fnDir: "core_dir",
	fnOwn: "core_own", fnAnswer: "core_answer", fnLine: "core_line", fnWhere: "core_where", fnEdit: "core_edit"}

// Library is a library's functions, by their addresses
type Library struct{ fn [functions]uintptr }

// Open loads the library at path, and refuses by name one that is not there, one of
// another version of the boundary and one that lacks a function. A library is code: from
// here on it runs in this process, able to do all that the process is, and for as long as
// that lives. Nothing closes one, nor unloads one refused.
func Open(path string) (*Library, error) {
	path, err := filepath.Abs(path) // a bare name would be looked for where the system keeps its libraries
	if err != nil {
		return nil, err
	}
	lib, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("no core library at %s: %w", path, err)
	}
	l := &Library{}
	for i, name := range names {
		if l.fn[i], err = purego.Dlsym(lib, name); err != nil {
			return nil, fmt.Errorf("the core library %s has no %s", path, name)
		}
		if i == fnABI {
			if v, _, _ := purego.SyscallN(l.fn[i]); uint32(v) != core.ABI {
				return nil, fmt.Errorf("the core library %s is of version %d of the boundary, and this alterm of %d", path, uint32(v), core.ABI)
			}
		}
	}
	return l, nil
}

// New makes a core of the library's, which it lets go of once nothing here holds it
func (l *Library) New(cols, rows, history int) core.Core {
	c, _, _ := purego.SyscallN(l.fn[fnNew], number(max(cols, 1)), number(max(rows, 1)), number(max(history, 0)))
	if c == 0 {
		panic("the core library has no memory for a core")
	}
	h := &handle{fn: &l.fn}
	h.args[0] = c
	runtime.AddCleanup(h, func(c uintptr) { purego.SyscallN(l.fn[fnFree], c) }, c)
	h.measure()
	return h
}

// handle is a core of a library's. A call's arguments lie in it, and it holds the memory
// they lend for as long as the call runs: that is what has a caller's slice on the heap,
// where nothing moves it, and in use. purego does as much for pointers written in its own
// call, and allocates each time.
type handle struct {
	fn         *[functions]uintptr
	args       [6]uintptr // the core first
	lent       unsafe.Pointer
	state      core.State
	mark       core.Mark
	place      core.Place
	edit       core.Edit
	copies     uint32
	cols, rows int
}

// call calls function f with the core and args
func (h *handle) call(f int, args ...uintptr) uintptr {
	n := copy(h.args[1:], args)
	r, _, _ := purego.SyscallN(h.fn[f], h.args[:1+n]...)
	h.lent = nil
	return r
}

// lend is the address of s, which h holds until the call it is lent to returns
func lend[T any](h *handle, s []T) uintptr {
	h.lent = unsafe.Pointer(unsafe.SliceData(s))
	return uintptr(h.lent)
}

// number is n as an int32_t, as far as that goes for one past it: no row lies there
func number(n int) uintptr { return uintptr(int32(min(max(n, math.MinInt32), math.MaxInt32))) }

// measure reads the size again, by which a call's memory is reckoned
func (h *handle) measure() {
	st := h.State()
	h.cols, h.rows = int(st.Cols), int(st.Rows)
}

func (h *handle) Feed(p []byte) { h.call(fnFeed, lend(h, p), uintptr(len(p))) }

func (h *handle) Resize(cols, rows int) {
	h.call(fnResize, number(max(cols, 1)), number(max(rows, 1)))
	h.measure()
}

func (h *handle) Rows(dst []core.Cell, y, n int) {
	h.call(fnRows, lend(h, dst[:n*h.cols]), number(y), number(n))
}

func (h *handle) Extras(dst []core.Extra, y, n int) {
	h.call(fnExtras, lend(h, dst[:n*h.cols]), number(y), number(n))
}

// words is dst with room for a bit for each of n rows, which the library sets whole
func words(dst []uint64, n int) []uint64 {
	w := (n + 63) / 64
	return slices.Grow(dst[:0], w)[:w]
}

func (h *handle) Wraps(dst []uint64, y, n int) []uint64 {
	dst = words(dst, n)
	h.call(fnWraps, lend(h, dst), number(y), number(n))
	return dst
}

func (h *handle) Planes(dst []uint64, y, n int) []uint64 {
	dst = words(dst, n)
	h.call(fnPlanes, lend(h, dst), number(y), number(n))
	return dst
}

func (h *handle) Damage(dst []uint64) ([]uint64, int) {
	dst = words(dst, h.rows)
	scrolled := h.call(fnDamage, lend(h, dst))
	return dst, int(uint32(scrolled))
}

func (h *handle) State() core.State {
	h.call(fnState, uintptr(unsafe.Pointer(&h.state)))
	return h.state
}

func (h *handle) Palette(dst []uint32) []uint32 {
	dst = slices.Grow(dst[:0], core.PaletteLen)[:core.PaletteLen]
	h.call(fnPalette, lend(h, dst))
	return dst
}

// bytes appends to dst what call has, which it writes at buf where size is as much and
// where it is not asks for as much by what it returns
func (h *handle) bytes(dst []byte, call func(buf, size uintptr) uintptr) []byte {
	for {
		room := dst[len(dst):cap(dst)]
		n := int(call(lend(h, room), uintptr(len(room))))
		if n <= len(room) {
			return dst[:len(dst)+n]
		}
		dst = slices.Grow(dst, n)
	}
}

func (h *handle) Link(dst []byte, n uint32) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnLink, uintptr(n), buf, size) })
}

func (h *handle) Cluster(dst []byte, n rune) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnCluster, uintptr(uint32(n)), buf, size) })
}

func (h *handle) Replies(dst []byte) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnReplies, buf, size) })
}

func (h *handle) Title(dst []byte) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnTitle, buf, size) })
}

func (h *handle) Dir(dst []byte) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnDir, buf, size) })
}

func (h *handle) Line(dst []byte, n uint32) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnLine, uintptr(n), buf, size) })
}

func (h *handle) Edit(dst []byte, n uint32) ([]byte, core.Edit) {
	dst = h.bytes(dst, func(buf, size uintptr) uintptr {
		return h.call(fnEdit, uintptr(n), buf, size, uintptr(unsafe.Pointer(&h.edit)))
	})
	return dst, h.edit
}

func (h *handle) Own(p []uint32, may uint8) {
	h.call(fnOwn, lend(h, p), uintptr(len(p)), uintptr(may))
}

func (h *handle) Answer(n uint32, p []byte) {
	h.call(fnAnswer, uintptr(n), lend(h, p), uintptr(len(p)))
}

func (h *handle) Mark(kind uint8, y, x int, back bool) (core.Mark, bool) {
	way := 0
	if back {
		way = 1
	}
	ok := h.call(fnMark, uintptr(kind), number(y), number(x), number(way), uintptr(unsafe.Pointer(&h.mark)))
	return h.mark, int32(ok) != 0
}

func (h *handle) Where(lines uint64, y, x, rows int) (core.Place, uint8) {
	is := h.call(fnWhere, uintptr(lines), number(y), number(x), number(rows), uintptr(unsafe.Pointer(&h.place)))
	return h.place, uint8(is)
}

func (h *handle) Clipboard(dst []byte, sel int) ([]byte, uint32) {
	dst = h.bytes(dst, func(buf, size uintptr) uintptr {
		return h.call(fnClipboard, number(sel), buf, size, uintptr(unsafe.Pointer(&h.copies)))
	})
	return dst, h.copies
}

func (h *handle) Save(dst []byte, n int) []byte {
	return h.bytes(dst, func(buf, size uintptr) uintptr { return h.call(fnSave, number(n), buf, size) })
}

func (h *handle) Load(p []byte) bool {
	ok := int32(h.call(fnLoad, lend(h, p), uintptr(len(p)))) != 0
	if ok && len(p) == 0 { // the last: the size is the saved core's
		h.measure()
	}
	return ok
}
