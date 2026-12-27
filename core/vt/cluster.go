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

// before is the column of the cell before the cursor, a pair's first, and
// whether there is one: the last column itself while it waits to wrap
func (v *VT) before() (int, bool) {
	x := v.x - 1
	if v.wrapNext {
		x = v.x
	}
	if row := v.read(v.y); x > 0 && row[x].Attrs&terminal.AttrSpacer != 0 {
		x--
	}
	return x, x >= 0
}

// joins is whether the cell before the cursor ends in a joiner, so that the
// next rune past ASCII goes on in it
func (v *VT) joins() bool {
	x, ok := v.before()
	if !ok {
		return false
	}
	name := v.Cluster(v.joined[:0], v.read(v.y)[x].Rune)
	r, _ := utf8.DecodeLastRune(name)
	return r == joiner
}

// join adds r to the cell before the cursor, whose runes become a cluster, and
// reports whether it did: not at a row's start, past runesMost or the last
// number. A selector or a tone makes a cell of one column two where it has room.
func (v *VT) join(r rune) bool {
	x, ok := v.before()
	if !ok {
		return false
	}
	row := v.row(v.y)
	c := &row[x]
	name := v.Cluster(v.joined[:0], c.Rune)
	if len(name) == 0 {
		name = utf8.AppendRune(name, max(c.Rune, ' '))
	}
	if toned(r) && name[0] < utf8.RuneSelf || utf8.RuneCount(name) == runesMost {
		return false
	}
	n, ok := v.named(utf8.AppendRune(name, r))
	if !ok {
		return false
	}
	c.Rune = n
	if (r == styled || toned(r)) && c.Attrs&terminal.AttrWide == 0 && !v.wrapNext && x+1 < v.end() {
		c.Attrs |= terminal.AttrWide
		row[x+1] = *c
		row[x+1].Rune, row[x+1].Attrs = 0, c.Attrs&^terminal.AttrWide|terminal.AttrSpacer
		mend(row, x+2, v.erased())
		if p := v.scr[v.y]; v.planed(p) {
			ext := v.extraRow(p)
			ext[x+1] = ext[x]
			v.unmend(row, ext, x+2, x+2)
		}
		if v.x = x + 2; v.x >= v.end() {
			v.x, v.wrapNext = v.end()-1, !v.nowrap
		}
	}
	v.slots[v.scr[v.y]].changed = true
	return true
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
