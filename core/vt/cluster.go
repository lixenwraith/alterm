package vt

import (
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// joiner is the rune after which the next goes on in the same cell, and styled
// the selector that asks for the rune before it as an emoji, in two columns
const joiner, styled = '\u200d', '\ufe0f'

// runesMost bounds a cluster's runes, as terminal bounds the ones it draws
const runesMost = 32

// toned is whether r is one of the five skin tones, which join an emoji before
// them and stand alone after anything else
func toned(r rune) bool { return r >= 0x1f3fb && r <= 0x1f3ff }

// Cluster appends the runes of cluster n, nothing where the core named none so
func (v *VT) Cluster(dst []byte, n rune) []byte {
	if i := int(n - core.ClusterFirst); n >= core.ClusterFirst && i < len(v.names) {
		dst = append(dst, v.names[i]...)
	}
	return dst
}

// named is the number of the cluster of text, a new one where none has it, and
// whether there is one: not past core.ClusterMost of them
func (v *VT) named(text []byte) (rune, bool) {
	if n, ok := v.byName[string(text)]; ok {
		return n, true
	}
	if len(v.names) == core.ClusterMost {
		return 0, false
	}
	if v.byName == nil {
		v.byName = make(map[string]rune)
	}
	name, n := string(text), core.ClusterFirst+rune(len(v.names))
	v.names, v.byName[name] = append(v.names, name), n
	return n, true
}

// before is the cell before the cursor, the last column's itself while it waits to wrap: its
// column, a pair's first and below 0 where there is none, its rune, and the columns it takes
func (v *VT) before() (x int, c rune, cols int) {
	if x = v.x - 1; v.wrapNext {
		x = v.x
	}
	r := v.scr[v.y]
	if s := &v.slots[r]; s.text != 0 && x == int(s.n)-1 && x >= 0 { // the last of its row's text
		c, cols = s.last(v.room(r))
		return x + 1 - cols, c, cols
	}
	if x < 0 {
		return x, 0, 0
	}
	row := v.read(v.y)
	if x > 0 && row[x].Attrs&terminal.AttrSpacer != 0 {
		x--
	}
	if cols = 1; row[x].Attrs&terminal.AttrWide != 0 {
		cols = 2
	}
	return x, row[x].Rune, cols
}

// joins is whether the cell before the cursor ends in a joiner, so that the
// next rune past ASCII goes on in it
func (v *VT) joins() bool {
	_, c, _ := v.before()
	if c < core.ClusterFirst {
		return false
	}
	r, _ := utf8.DecodeLastRune(v.Cluster(v.joined[:0], c))
	return r == joiner
}

// join adds r to the cell before the cursor, whose runes become a cluster, and
// reports whether it did: not at a row's start, past runesMost or the last
// number. A selector or a tone makes a cell of one column two where it has room.
func (v *VT) join(r rune) bool {
	x, was, cols := v.before()
	if x < 0 {
		return false
	}
	name := v.Cluster(v.joined[:0], was)
	if len(name) == 0 {
		name = utf8.AppendRune(name, max(was, ' '))
	}
	if toned(r) && name[0] < utf8.RuneSelf || utf8.RuneCount(name) == runesMost {
		return false
	}
	n, ok := v.named(utf8.AppendRune(name, r))
	if !ok {
		return false
	}
	at := v.scr[v.y]
	s := &v.slots[at]
	s.changed = true
	widens := (r == styled || toned(r)) && cols == 1 && !v.wrapNext && x+1 < v.end()
	if s.text == 0 || !s.relast(v.room(at), n, cols, widens) {
		v.rejoin(at, x, n, widens)
	}
	if widens {
		if s.plane != 0 {
			ext := v.extraRow(at)
			ext[x+1] = ext[x]
		}
		if v.x = x + 2; v.x >= v.end() {
			v.x, v.wrapNext = v.end()-1, !v.nowrap
		}
	}
	return true
}

// rejoin puts cluster n in the cell at column x of pool row r, a row of cells, and makes a pair
// of it and the next where it widens
func (v *VT) rejoin(r int32, x int, n rune, widens bool) {
	row, s := v.cellsOf(r)[:v.cols], &v.slots[r]
	c := &row[x]
	c.Rune = n
	s.n = max(s.n, int32(x+1))
	if widens {
		s.n, s.pairs = max(s.n, int32(x+2)), true
		c.Attrs |= terminal.AttrWide
		row[x+1] = *c
		row[x+1].Rune, row[x+1].Attrs = 0, c.Attrs&^terminal.AttrWide|terminal.AttrSpacer
		mend(row, x+2, v.erased())
		if s.plane != 0 {
			v.unmend(row, v.extraRow(r), x+2, x+2)
		}
	}
}

// goesOn joins the rune p starts with to a cell that ends in a joiner before
// the cursor, and returns the bytes read: none where no whole rune past ASCII
// is there, or no such cell
func (v *VT) goesOn(p []byte) int {
	r, n := utf8.DecodeRune(p)
	if r < utf8.RuneSelf || r == utf8.RuneError && n <= 1 || width(r) == 0 && !toned(r) || !v.joins() || !v.join(r) {
		return 0
	}
	return n
}
