package vt

import (
	"cmp"
	"encoding/binary"
	"slices"
	"sort"

	"github.com/lixenwraith/alterm/core"
)

// former is a width that the main screen had, for where a row of then is now. No row is kept: cut at
// that width again, the lines there are begin the rows there were, from one that is known on.
type former struct {
	first, last uint32 // the numberings of that time, by the high half of State().Lines
	cols        int
	let         uint64 // the rows that history had let go of by its end
	base        tie    // a row of history that began a line, the last there was as rows left it,
	alone       bool   // or one of the screen's, above which nothing is known: history had no line's start
	known       []tie  // and what was found since, base among them, the last row first
	part        part
}

// tie is a row of a width that was, by the low half of its number, and the cell it begins at now, by
// the low half of its row's and the column
type tie struct{ was, is, x uint32 }

// part is a stretch of rows, from where a line begins up to the furthest known, that is counted so far as
// at: each tie's was is the rows of the width ahead of it, from the stretch's own start, its first
type part struct {
	ties     []tie
	seeks    bool   // there is none yet, and its start is looked for,
	from, up uint32 // from this row up as far as this one yet
}

// widthsMost is how many widths are remembered, the last ones: a client that lags sees fewer
const widthsMost = 64

// unpackedAs is how many rows one counts for whose runs are gone through, liftMost the rows a resize
// counts back for each width, and lookMost the blank rows that wrap which are looked past for the end
// of their line: a program's edits alone leave such. Of what is past those two nothing is known.
const unpackedAs, liftMost, lookMost = 4, 1 << 12, 1 << 10

// lane goes over the lines there are, history's and then the main screen's, as cells one after another:
// it stands at cell x of row i, counted from the oldest, of whose cells n are its line's, which goes on
// in the next row or not, once either is known
type lane struct {
	v           *VT
	i, x, n     int
	known, more bool
	blank, text int // the run's rows up to blank are so to its end, and one behind those up to text holds a rune
	spent       int // the rows looked at, unpackedAs for each whose runs were
	lost        bool
}

// rowsNow is how many rows there are, history's and the main screen's
func (v *VT) rowsNow() int { return v.hist.n + len(v.screens[0]) }

// rowAt is row i of those, packed: a screen's lies in v.packed till the next is asked for
func (v *VT) rowAt(i int) []byte {
	if i < v.hist.n {
		return v.hist.row(i)
	}
	v.packed = v.pack(v.packed[:0], v.screens[0][i-v.hist.n], v.cols)
	return v.packed
}

// texted is how many cells packed row p has up to its last rune
func texted(p []byte) (n int) {
	at := 0
	for left, q := packedCells(p), p[rowHead:]; left > 0; {
		k, size := int(binary.LittleEndian.Uint16(q)), int(q[2])
		runes := q[runHead : runHead+size*k]
		for i := k - 1; i >= 0; i-- {
			if size == 1 && runes[i] != 0 || size == 4 && binary.LittleEndian.Uint32(runes[4*i:]) != 0 {
				n = at + i + 1
				break
			}
		}
		at, left, q = at+k, left-k, q[runHead+size*k:]
	}
	return n
}

// runeOf is the rune at cell x of packed row p, second for a pair's second and 0 past its last
func runeOf(p []byte, x int) uint32 {
	for left, q := packedCells(p), p[rowHead:]; left > 0 && x >= 0; {
		k, size := int(binary.LittleEndian.Uint16(q)), int(q[2])
		if x < k && size == 1 {
			return uint32(q[runHead+x])
		} else if x < k {
			return binary.LittleEndian.Uint32(q[runHead+4*x:])
		}
		x, left, q = x-k, left-k, q[runHead+size*k:]
	}
	return 0
}

// to has the lane stand at cell x of row i
func (l *lane) to(i, x int) { l.i, l.x, l.n, l.known, l.more = i, x, 0, false, false }

// know finds how many cells of the row are its line's, and whether that goes on
func (l *lane) know() {
	i := l.i
	if l.known || i >= l.v.rowsNow() {
		return
	}
	l.known = true
	l.spent++
	head := l.v.rowAt(i)[0]
	if l.more = head&markWraps != 0 && i+1 < l.v.rowsNow() && l.goesOn(i+1); !l.more {
		p := l.v.rowAt(i)
		if l.n = packedCells(p); head&markPlaned != 0 || !full(p) {
			l.spent += unpackedAs - 1
			l.n = texted(p)
		}
		return
	}
	if l.n = l.v.cols; head&markPadded != 0 {
		l.spent += unpackedAs - 1
		if runeOf(l.v.rowAt(i), l.n-1) == 0 && paired(l.v.rowAt(i+1)) {
			l.n-- // a wide rune's padding
		}
	}
}

// goesOn is whether the line of the row above row i, which wraps, goes on in that: not where the rows of
// the run from there on are blank, which are lines of their own
func (l *lane) goesOn(i int) bool {
	if i < l.blank || i <= l.text {
		return i <= l.text
	}
	for j := i; j < l.v.rowsNow() && !l.lost; j++ {
		p := l.v.rowAt(j)
		if packedCells(p) > 0 && texted(p) > 0 {
			l.text = j
			return true
		}
		if l.spent++; p[0]&markWraps == 0 || j+1 == l.v.rowsNow() {
			l.blank = j + 1
			break
		}
		l.lost = j-i > lookMost
	}
	return false
}

// ends is whether the lane is at the end of its line, or past the last row
func (l *lane) ends() bool {
	l.know()
	return l.x >= l.n && !l.more
}

// skip goes on by k cells of the line, or to its end where there are fewer, and returns how many
func (l *lane) skip(k int) (went int) {
	for went < k && !l.ends() {
		m := min(k-went, l.n-l.x)
		if l.x, went = l.x+m, went+m; l.x == l.n && l.more {
			l.to(l.i+1, 0)
		}
	}
	return went
}

// next goes on to where the row behind this one began at a width of cols: most often to the next row,
// from one that ends its line and is no wider
func (l *lane) next(cols int) {
	if l.i < l.v.rowsNow() {
		if p := l.v.rowAt(l.i); p[0]&markWraps == 0 && packedCells(p) <= cols {
			l.spent++
			l.to(l.i+1, 0)
			return
		}
	}
	l.row(cols)
}

// row is next by the cells, and returns how many of them the row had
func (l *lane) row(cols int) (went int) {
	went = l.skip(cols)
	if l.know(); l.x > 0 && l.x < l.n {
		l.spent += unpackedAs - 1
		if runeOf(l.v.rowAt(l.i), l.x) == second { // a pair that did not fit went whole to the next
			l.x, went = l.x-1, went-1
			l.lost = l.lost || went == 0
		}
	}
	if l.ends() {
		l.to(l.i+1, 0)
	}
	return went
}

// tie is where the lane stands, for row was of a width that was
func (l *lane) tie(was uint32) tie { return tie{was, l.v.numberOf(l.i), uint32(l.x)} }

// numberOf is the low half of the number that row i of rowsNow has, and indexOf the row of one
func (v *VT) numberOf(i int) uint32 { return uint32(v.lines) + uint32(i-v.hist.n) }
func (v *VT) indexOf(is uint32) int { return int(int32(is-uint32(v.lines))) + v.hist.n }

// numbering is the high half of State().Lines, another each time the rows are numbered anew
func (v *VT) numbering() uint32 { return uint32(v.lines >> 32) }

// begins is the row at which the line of row i of history begins, as far as that is held
func (v *VT) begins(i int) int {
	for i > 0 && v.hist.row(i - 1)[0]&markWraps != 0 {
		i--
	}
	return i
}

// base is what a width goes on from, by its place: a row that began a line, as it was numbered then and
// from the oldest there is, below 0 for one let go of
type base struct {
	was     uint32
	row, of int
}

// leave remembers the width of cols that the main screen is about to leave, the rows of both history's
// by now, held of them those above it. It returns what each width goes on from, in the order of the
// rows: this one from history's last line, or where a reflow has no room for that from one of the screen's.
func (v *VT) leave(cols, held int) (all []base) {
	v.widths = append(v.widths[max(len(v.widths)+1-widthsMost, 0):], former{first: v.since, last: v.numbering(), cols: cols, let: v.hist.letGo()})
	for i, w := range v.widths[:len(v.widths)-1] {
		all = append(all, base{w.base.was, int(int32(w.base.is-uint32(v.lines))) + held, i})
	}
	for row := v.begins(max(held-1, 0)); row < v.hist.n; row++ {
		if row == 0 || v.hist.row(row - 1)[0]&markWraps == 0 {
			all = append(all, base{uint32(v.lines) + uint32(row-held), row, len(v.widths) - 1})
		}
	}
	slices.SortFunc(all, func(a, b base) int { return cmp.Compare(a.row, b.row) })
	return all
}

// rebase has every width go on from the first of its rows that a reflow to cols left, and forgets one that
// it left none of. The rows are those there are now, and numbered so.
func (v *VT) rebase(all []base, cols int) {
	for i := range v.widths {
		w := &v.widths[i]
		w.known, w.part = nil, part{}
		at := slices.IndexFunc(all, func(b base) bool { return b.of == i && b.row >= 0 })
		if at < 0 || cols == 1 { // at which pairs are lost
			w.cols = 0
		} else {
			w.base = tie{was: all[at].was, is: v.numberOf(all[at].row)}
		}
	}
	v.since = v.numbering()
}

// lift has each width go on from a row of history, of which a program changes none: from one that a resize
// brought to the screen it counts back, before anything is written there. Where all of history is the end
// of one line it stays on the screen, alone.
func (v *VT) lift() {
	at := -1 // where history's last line begins, once it is asked for
	for i := range v.widths {
		w := &v.widths[i]
		w.known = slices.DeleteFunc(w.known, func(t tie) bool { return v.indexOf(t.is) >= v.hist.n })
		to := v.indexOf(w.base.is)
		if to < v.hist.n || w.cols == 0 {
			continue
		}
		w.known, w.part = nil, part{}
		if to >= v.rowsNow() { // a shorter screen lost it
			w.cols = 0
			continue
		}
		if at < 0 {
			at = v.begins(max(v.hist.n-1, 0))
		}
		if w.alone = w.alone || v.hist.n == 0 || at == 0 && w.let != v.hist.letGo(); w.alone {
			continue
		}
		l, n := lane{v: v, text: -1}, uint32(0)
		for l.to(at, 0); l.i < to && l.spent < liftMost && !l.lost; n++ {
			l.next(w.cols)
		}
		if w.base = (tie{was: w.base.was - n, is: v.numberOf(at)}); l.i != to || l.x != 0 || l.lost {
			w.cols = 0
		}
	}
	v.widths = slices.DeleteFunc(v.widths, func(w former) bool { return w.cols == 0 })
}

// Where finds a cell of the rows as they were numbered with the screen's top row line lines
func (v *VT) Where(lines uint64, y, x, rows int) (core.Place, uint8) {
	of, was := uint32(lines>>32), uint32(lines)+uint32(int32(y))
	if of >= v.since && of <= v.numbering() {
		if i := v.indexOf(was); i >= 0 && i < v.rowsNow() {
			return core.Place{Y: int32(i - v.hist.n), X: int32(min(max(x, 0), v.cols))}, core.WhereFound
		}
		return core.Place{}, core.WhereNone
	}
	at := slices.IndexFunc(v.widths, func(w former) bool { return of >= w.first && of <= w.last })
	if at < 0 {
		return core.Place{}, core.WhereNone
	}
	return v.widths[at].where(v, was, x, max(rows, 1))
}

// where goes on looking for cell x of row was, by rows rows
func (w *former) where(v *VT, was uint32, x, rows int) (core.Place, uint8) {
	if len(w.known) == 0 {
		w.known = []tie{w.base}
	}
	if i := v.indexOf(w.base.is); i < 0 || i >= v.rowsNow() {
		return core.Place{}, core.WhereNone
	}
	n := len(w.known)
	for v.indexOf(w.known[len(w.known)-1].is) < 0 { // history let go of it since
		w.known = w.known[:len(w.known)-1]
	}
	if p := &w.part; len(w.known) < n || len(p.ties) > 0 && v.indexOf(p.ties[0].is) < 0 || p.seeks && v.indexOf(p.up) < 0 {
		*p = part{}
	}
	l := lane{v: v, text: -1}
	for int32(was-w.known[len(w.known)-1].was) < 0 {
		if l.spent >= rows {
			return core.Place{}, core.WhereMore
		} else if !w.back(&l, rows) {
			return core.Place{}, core.WhereNone
		}
	}
	i := sort.Search(len(w.known), func(i int) bool { return int32(w.known[i].was-was) <= 0 })
	from := w.known[i]
	l.blank, l.text = 0, -1
	l.to(v.indexOf(from.is), int(from.x))
	for n := from.was; n != was && l.i < v.rowsNow() && !l.lost; {
		l.next(w.cols)
		if n++; l.i < v.hist.n && l.spent >= rows {
			w.known = slices.Insert(w.known, i, l.tie(n))
			return core.Place{}, core.WhereMore
		}
	}
	if l.i >= v.rowsNow() || l.lost {
		return core.Place{}, core.WhereNone
	}
	here := l
	most := here.row(w.cols)
	l.skip(min(max(x, 0), most))
	return core.Place{Y: int32(l.i - v.hist.n), X: int32(min(l.x, v.cols))}, core.WhereFound
}

// back counts the rows of the width from a line's start up to the furthest known, and so knows that too,
// as many of both as l has yet to spend of rows. It reports whether there is any more to know.
func (w *former) back(l *lane, rows int) bool {
	if w.alone {
		return false
	}
	v, p := l.v, &w.part
	first := w.known[len(w.known)-1]
	to, x := v.indexOf(first.is), int(first.x) // in the middle of a line where history let go of its start
	if len(p.ties) == 0 {
		if !p.seeks {
			p.from = v.numberOf(max(to-max(rows/2, 1), 0))
			p.seeks, p.up = true, p.from
		}
		at := v.indexOf(p.up)
		for at > 0 && v.rowAt(at - 1)[0]&markWraps != 0 {
			at--
			if l.spent++; l.spent >= rows {
				p.up = v.numberOf(at)
				return true
			}
		}
		if at == 0 && w.let != v.hist.letGo() { // whose line may have begun ahead of it: from the next one on
			for at = v.indexOf(p.from); at < to && v.rowAt(at)[0]&markWraps != 0; at++ {
				l.spent++
			}
			at++
		}
		if p.seeks = false; at > to || at == to && x == 0 {
			return false
		}
		p.ties = append(p.ties, tie{is: v.numberOf(at)})
	}
	at := p.ties[len(p.ties)-1]
	l.blank, l.text = 0, -1
	n := at.was
	ahead := func() bool { return l.i < to || l.i == to && l.x < x }
	for l.to(v.indexOf(at.is), int(at.x)); ahead() && !l.lost; {
		l.next(w.cols)
		if n++; ahead() && l.spent >= rows {
			p.ties = append(p.ties, l.tie(n))
			return true
		}
	}
	if l.lost {
		return false
	}
	for _, t := range slices.Backward(p.ties) {
		w.known = append(w.known, tie{first.was - n + t.was, t.is, t.x})
	}
	w.part = part{ties: p.ties[:0]}
	return true
}
