package vt

import "encoding/binary"

// history is the lines that scrolled off the main screen, the oldest first: packed rows one behind
// another in blocks, so a line takes what it holds, and none moves or is copied as more come
type history struct {
	ring       []block  // block k at k modulo its length, a power of two
	head, tail int      // the blocks that hold lines, the first and the one past the last
	gone       int      // the rows of the first that were let go of
	n          int      // the lines held
	let        uint64   // the rows of blocks let go of at the far end
	near       int      // the block a line was last looked for in
	spares     [][]byte // blocks let go of, which the next ones are made of
}

// block is packed rows from its bytes' start on, and from their end back where each starts, in
// two bytes
type block struct {
	b         []byte
	rows, end int
	first     int // the number of its first row, counted from the first of all blocks
}

// blockSize is a block's bytes, but of one made for a longer row and of the first of a history
// that holds nothing, which has firstSize. A test makes them small, for rows to cross a block's end.
var blockSize, firstSize = 64 << 10, 4 << 10

// spareMost is how many blocks let go of are kept, as many as a full history takes in turn
const spareMost = 2

func (h *history) block(k int) *block { return &h.ring[k&(len(h.ring)-1)] }

// add takes packed row p as the newest line
func (h *history) add(p []byte) {
	var b *block
	if h.tail > h.head {
		b = h.block(h.tail - 1)
	}
	if b == nil || b.end+len(p)+2*b.rows+2 > len(b.b) {
		b = h.grow(len(p) + 2)
	}
	copy(b.b[b.end:], p)
	b.rows++
	binary.LittleEndian.PutUint16(b.b[len(b.b)-2*b.rows:], uint16(b.end))
	b.end += len(p)
	h.n++
}

// grow begins a block of size bytes at least behind the last
func (h *history) grow(size int) *block {
	first, most := 0, firstSize
	if h.tail > h.head {
		last := h.block(h.tail - 1)
		first, most = last.first+last.rows, blockSize
	}
	if h.tail-h.head == len(h.ring) {
		ring := make([]block, max(2*len(h.ring), 4))
		for k := h.head; k < h.tail; k++ {
			ring[k&(len(ring)-1)] = *h.block(k)
		}
		h.ring = ring
	}
	h.tail++
	b := h.block(h.tail - 1)
	*b = block{first: first}
	if k := len(h.spares); k > 0 && size <= len(h.spares[k-1]) {
		b.b, h.spares = h.spares[k-1], h.spares[:k-1]
	} else {
		b.b = make([]byte, max(size, most))
	}
	return b
}

// free lets go of block k
func (h *history) free(k int) {
	b := h.block(k)
	if len(b.b) == blockSize && len(h.spares) < spareMost {
		h.spares = append(h.spares, b.b)
	}
	b.b = nil
}

// trim lets go of the blocks kept past spareMost
func (h *history) trim() {
	if len(h.spares) > spareMost {
		clear(h.spares[spareMost:])
		h.spares = h.spares[:spareMost]
	}
}

// drop lets go of the oldest line
func (h *history) drop() {
	h.n--
	if h.gone++; h.gone == h.block(h.head).rows {
		h.free(h.head)
		h.head, h.gone, h.let = h.head+1, 0, h.let+uint64(h.gone)
	}
}

// letGo is how many rows were let go of at the far end
func (h *history) letGo() uint64 { return h.let + uint64(h.gone) }

// pop lets go of the newest line
func (h *history) pop() {
	h.n--
	b := h.block(h.tail - 1)
	b.rows--
	if b.end = b.start(b.rows); b.rows == 0 {
		h.tail--
		h.free(h.tail)
	}
}

// clear lets go of every line
func (h *history) clear() {
	for k := h.head; k < h.tail; k++ {
		h.free(k)
	}
	h.head, h.tail, h.gone, h.n = 0, 0, 0, 0
	if len(h.ring) > 64 { // it held a great many
		h.ring = nil
	}
}

// start is where row i of the block starts
func (b *block) start(i int) int {
	return int(binary.LittleEndian.Uint16(b.b[len(b.b)-2*i-2:]))
}

// has is whether the row of number i lies in block k
func (h *history) has(k, i int) bool {
	b := h.block(k)
	return k >= h.head && k < h.tail && i >= b.first && i < b.first+b.rows
}

// row is line i from the oldest, a packed row and no byte more
func (h *history) row(i int) []byte {
	i += h.block(h.head).first + h.gone
	if !h.has(h.near, i) {
		h.seek(i)
	}
	b := h.block(h.near)
	i -= b.first
	end := b.end
	if i+1 < b.rows {
		end = b.start(i + 1)
	}
	return b.b[b.start(i):end]
}

// seek makes near the block that holds the row of number i, most often the one behind it
func (h *history) seek(i int) {
	if h.near++; h.has(h.near, i) {
		return
	}
	lo, hi := h.head, h.tail-1
	for lo < hi {
		if m := (lo + hi + 1) / 2; h.block(m).first <= i {
			lo = m
		} else {
			hi = m - 1
		}
	}
	h.near = lo
}
