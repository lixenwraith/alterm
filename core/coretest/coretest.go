// Package coretest is the conformance suite a core passes, whatever language it
// is written in: cases by tier, each a program's bytes and the screen they
// leave, the properties any bytes hold a core to, and the frames of a
// lixenwraith/terminal program read back cell for cell. doc/core.md names the
// tiers and the contract they test.
package coretest

import (
	"bytes"
	"fmt"
	"math/bits"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Tier is how much of a terminal a core claims: each tier holds the ones below it
type Tier int

const (
	Tier0 Tier = iota // what lixenwraith/terminal sends, and a plain shell's lines
	Tier1             // what full-screen programs edit the screen with
	Tier2             // reports, strings and a screen reflowed
)

// New makes a core of cols by rows that keeps up to history lines
type New func(cols, rows, history int) core.Core

// shown is new's cores, each told of a terminal of colors and of what a program may there
func (new New) shown(colors []uint32, may uint8) New {
	return func(cols, rows, history int) core.Core {
		k := new(cols, rows, history)
		k.Own(colors, may)
		return k
	}
}

// Run holds the cores new makes to every case up to tier, to Check on each
// case's bytes however they are cut, and to a terminal program's frames
func Run(t *testing.T, tier Tier, new New) {
	for _, c := range cases {
		if c.tier > tier {
			continue
		}
		new := new.shown(c.colors, c.may)
		cols, rows := c.cols, c.rows
		if cols == 0 {
			cols, rows = 10, 4
		}
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			k := new(cols, rows, 8)
			k.Feed([]byte(c.in))
			if c.resize[0] > 0 {
				k.Resize(c.resize[0], c.resize[1])
				k.Feed([]byte(c.then))
			}
			if c.undone {
				k.Resize(cols, rows)
			}
			if got := screen(k); !equalRows(got, c.screen) {
				t.Errorf("%q leaves the screen\n%s\nwant\n%s", c.in, show(got), show(c.screen))
			}
			if st := k.State(); c.cursor != [2]int{int(st.CursorX), int(st.CursorY)} {
				t.Errorf("%q leaves the cursor at %d, %d; want %v", c.in, st.CursorX, st.CursorY, c.cursor)
			}
			if c.check != nil {
				c.check(t, k)
			} else if got := string(k.Replies(nil)); got != c.replies {
				t.Errorf("%q is answered %q, want %q", c.in, got, c.replies)
			}
			for cut := range len(c.in) + 1 {
				Check(t, tier, new, []byte(c.in), cut)
			}
		})
	}
	new = new.shown(nil, core.MayPaste)
	for _, of := range []struct {
		tier Tier
		name string
		run  func(t *testing.T)
	}{
		{Tier0, "a terminal program's frames", func(t *testing.T) { frames(t, new) }},
		{Tier0, "a saved core that is not whole is refused", func(t *testing.T) { ends(t, new) }},
		{Tier0, "a saved core any byte of which is another", func(t *testing.T) { altered(t, new) }},
		{Tier0, "no part of a saved core is past PartMost", func(t *testing.T) { largest(t, tier, new) }},
		{Tier2, "a core saved by a version before", func(t *testing.T) { kept(t, new) }},
		{Tier2, "each mark stands where its text does", func(t *testing.T) { stands(t, new) }},
		{Tier2, "a row and a directory have their bounds", func(t *testing.T) { bounds(t, new) }},
		{Tier2, "a row of another width is where its text is", func(t *testing.T) { follows(t, new) }},
	} {
		if of.tier <= tier {
			t.Run(of.name, func(t *testing.T) { t.Parallel(); of.run(t) })
		}
	}
}

// Check holds a core of tier to what any bytes must leave, for a core's own
// fuzz target: the same screen, extras, state and answers however they are cut, and by a
// core made at the cut of the one saved there; rows not marked unchanged, and nothing
// reported twice; a cursor on the screen; answers bounded; extras marked; and any size
// taken after by the contract's resize, the main screen behind the alternate one alike
func Check(t testing.TB, tier Tier, new New, in []byte, cut int) {
	t.Helper()
	const cols, rows, history = 12, 5, 4
	if cut = max(min(cut, len(in)), 0); cut&1 != 0 {
		new = new.shown([]uint32{1: 1<<24 | 0x010203, 257: 1<<24 | 0x040506, 258: 1<<24 | 0x070809}, core.MayCopy|core.MayPaste)
	}
	whole, parts := new(cols, rows, history), new(cols, rows, history)
	whole.Damage(nil)
	parts.Damage(nil)
	before := snap(whole)
	whole.Feed(in)
	parts.Feed(in[:cut])
	saved, edits := save(t, parts, in[:cut]), parts.State().Edits
	moved := made(t, new, saved, in[:cut])
	if n := moved.State().Edits; n != 0 {
		t.Fatalf("%q cut at %d: a core made of the one saved there has %d lines that an editor said", in, cut, n)
	}
	parts.Feed(in[cut:])
	moved.Feed(in[cut:])
	dirty, scrolled := whole.Damage(nil)
	dirtyParts, scrolledParts := parts.Damage(nil)
	dirtyMoved, scrolledMoved := moved.Damage(nil)
	a, b := snap(whole), snap(parts)
	if again, moved := whole.Damage(nil); moved != 0 || slices.ContainsFunc(again, func(w uint64) bool { return w != 0 }) ||
		len(whole.Replies(nil)) != 0 {
		t.Fatalf("%q: changed rows %b, %d lines scrolled or answers are handed over twice", in, again, moved)
	}
	if !a.equal(b) || !slices.Equal(dirty, dirtyParts) || scrolled != scrolledParts {
		t.Fatalf("%q whole and cut at %d differ:\n%s\nchanged %b, scrolled %d, and\n%s\nchanged %b, scrolled %d",
			in, cut, a, dirty, scrolled, b, dirtyParts, scrolledParts)
	}
	if b = snap(moved); !a.equal(b) || !slices.Equal(dirty, dirtyMoved) || scrolled != scrolledMoved {
		t.Fatalf("%q whole, and by a core saved and made anew at %d, differ:\n%s\nchanged %b, scrolled %d, and\n%s\nchanged %b, scrolled %d",
			in, cut, a, dirty, scrolled, b, dirtyMoved, scrolledMoved)
	}
	st := whole.State()
	if n, after := parts.State().Edits, moved.State().Edits; n != st.Edits || after != st.Edits-edits {
		t.Fatalf("%q has %d lines that an editor said, cut at %d %d, and %d behind it, not %d", in, st.Edits, cut, n, after, st.Edits-edits)
	}
	switch {
	case st.Cols != cols || st.Rows != rows:
		t.Fatalf("%q leaves a screen of %d by %d, made %d by %d", in, st.Cols, st.Rows, cols, rows)
	case st.CursorX < 0 || st.CursorX >= cols || st.CursorY < 0 || st.CursorY >= rows:
		t.Fatalf("%q leaves the cursor at %d, %d, off the screen", in, st.CursorX, st.CursorY)
	case st.History < 0 || st.History > history || uint64(st.History) > st.Lines:
		t.Fatalf("%q leaves %d lines of history of %d sent, kept to %d", in, st.History, st.Lines, history)
	case scrolled < 0 || uint64(scrolled) > st.Lines-before.state.Lines:
		t.Fatalf("%q scrolled %d lines and sent %d to history", in, scrolled, st.Lines-before.state.Lines)
	case len(a.replies) > 16*len(in):
		t.Fatalf("%d bytes are answered with %d", len(in), len(a.replies))
	}
	for y := range rows {
		if dirty[y>>6]>>(y&63)&1 != 0 {
			continue
		}
		if from := y + scrolled; from >= rows || !slices.Equal(a.cells[y*cols:(y+1)*cols], before.cells[from*cols:(from+1)*cols]) ||
			!slices.Equal(a.extras[y*cols:(y+1)*cols], before.extras[from*cols:(from+1)*cols]) {
			t.Fatalf("%q changed row %d, scrolled %d, and reports it unchanged", in, y, scrolled)
		}
	}
	a.sound(t, in)
	for i, name := range a.clusters {
		if first, _ := utf8.DecodeRuneInString(name); terminal.RuneWidth(first) == 0 {
			t.Fatalf("%q makes cluster %d of %q, whose first rune takes no column", in, i, name)
		}
	}
	tell(whole)
	tell(moved)
	if a, b := snap(whole), snap(moved); !a.equal(b) {
		t.Fatalf("%q whole, and by a core saved and made anew at %d, tell of themselves apart:\n%s\nand\n%s", in, cut, a, b)
	}
	const leave = "\x1b[?1049l"
	behind := tier >= Tier2 && st.Modes&core.ModeAltScreen != 0
	for _, sizes := range [][][2]int{
		// Both ways smaller and back, then each way with the other, alone and to one cell
		{{cols/2 + 1, rows - 2}, {cols, rows}, {cols + 9, rows - 1}, {cols/2 + 1, rows + 2},
			{cols, rows - 2}, {cols, rows}, {1, 1}, {cols + 9, rows - 1}},
		// The height alone: shorter and back, then taller, back, and from there shorter and back
		{{cols, rows - 2}, {cols, rows}, {cols, rows + 3}, {cols, rows}, {cols, rows - 3}, {cols, rows}},
		// The width alone: narrower and back, then wider and back
		{{cols/2 + 1, rows}, {cols, rows}, {cols + 9, rows}, {cols, rows}},
	} {
		whole, parts, moved = new(cols, rows, history), new(cols, rows, history), made(t, new, saved, in[:cut])
		whole.Feed(in)
		parts.Feed(in)
		moved.Feed(in[cut:])
		if behind {
			parts.Feed([]byte(leave))
		}
		var before, was snapshot
		now := snap(whole)
		moved.Replies(nil) // whole's were taken
		for _, size := range sizes {
			whole.Resize(size[0], size[1])
			parts.Resize(size[0], size[1])
			moved.Resize(size[0], size[1])
			moved = made(t, new, save(t, moved, in), in)
			st := whole.State()
			if int(st.Cols) != size[0] || int(st.Rows) != size[1] || st.CursorX < 0 || int(st.CursorX) >= size[0] ||
				st.CursorY < 0 || int(st.CursorY) >= size[1] || st.History > history {
				t.Fatalf("%q then a resize to %v leaves %d by %d, the cursor at %d, %d, %d lines of history", in, size,
					st.Cols, st.Rows, st.CursorX, st.CursorY, st.History)
			}
			if d, _ := whole.Damage(nil); len(d) != (size[1]+63)>>6 || ones(d) != size[1] {
				t.Fatalf("%q then a resize to %v reports rows %b changed, want every one", in, size, d)
			}
			before, was, now = was, now, snap(whole)
			now.sound(t, in)
			for y := -int(was.state.History); y < int(was.state.Rows); y++ { // of the rows ahead of it
				a, is := where(whole, was.state.Lines, y, int(st.CursorX), 1+size[1]%5)
				if b, too := where(moved, was.state.Lines, y, int(st.CursorX), 9); a != b || is != too {
					t.Fatalf("%q then a resize to %v has row %d of before at %v, %d, and by a core saved and made anew at %d at %v, %d", in, size, y, a, is, cut, b, too)
				}
			}
			if m := snap(moved); !now.equal(m) {
				t.Fatalf("%q then a resize to %v, whole and by a core saved and made anew at %d, differ:\n%s\nand\n%s", in, size, cut, now, m)
			}
			switch {
			case tier < Tier2 || st.Modes&core.ModeAltScreen != 0:
			case was.state.Cols == st.Cols:
				heights(t, in, before, was, now, history)
			default:
				if reflows(t, in, was, now, history); before.state.Cols == st.Cols && before.state.Rows == st.Rows {
					undone(t, in, before, was, now, history)
				}
			}
		}
		if behind {
			shown := backOf(whole, core.Behind, int(whole.State().Rows))
			whole.Feed([]byte("\x1b[?47l"))
			if now := backOf(whole, 0, int(whole.State().Rows)); !shown.equal(now) {
				t.Fatalf("%q resized has behind the alternate screen %+v, and once it is left %+v", in, shown, now)
			}
			whole.Feed([]byte("\x1b[?47h" + leave))
			moved.Feed([]byte("\x1b[?47l\x1b[?47h" + leave))
			a, b, m := snap(whole), snap(parts), snap(moved)
			if !a.equal(m) {
				t.Fatalf("%q resized behind the alternate screen, whole and by a core saved and made anew at %d, differ:\n%s\nand\n%s", in, cut, a, m)
			}
			if a.replies, b.replies = "", ""; !a.equal(b) {
				t.Fatalf("%q resized behind the alternate screen, and once it is left, differ:\n%s\nand\n%s", in, a, b)
			}
		}
		tell(whole)
		tell(moved)
		if a, b := snap(whole), snap(moved); !a.equal(b) {
			t.Fatalf("%q resized, whole and by a core saved and made anew at %d, tell of themselves apart:\n%s\nand\n%s", in, cut, a, b)
		}
	}
}

// FuzzCheck is a core's own fuzz target: Check on programs that each left a core unsound
// once, or go where one may, and on what the fuzzer makes of them
func FuzzCheck(f *testing.F, tier Tier, new New) {
	for _, s := range []string{"ab\r\ncd", "\x1b[2;3r\x1b[3;1H\n\n\n", "\x1b[?1049h\x1b[31mx\x1b[?1049l", "\x1b[6n\x1b[c\x1b[?u",
		"a\x1b[999b", "\xe2\x82", "\x1b]0;t\x1b\\\x1b_x\x1b\\", "\x1b[38:2::1:2:3;4:3m\x1b[K", "0;_x\x10\x1bt\x1b\x1b\xdf",
		"a\x1b[8;4mb漢\x1b[58;5;3mc\x1b7\x1b[28md\x1b8e\x1b[mf\x1b]8;;u\a\x1b[8mg\x1b[1;1;1;9;24$r\x1bP$qm\x1b\\\x1b[1;2;1;3#|\x1b[!ph", "漢\x1b[1m字\x1b]8;;u\a名\x1b[1;2H\x1b[2P\x1b[2P", "漢字ab\x1b[1;2H\x1b[@\x1b[4h仮\x1b[2b", "漢字0\x1b[Z00\x1b[@\x1b0\x1b[4h0000", "00000000000字\x1b[Z0",
		"\x1b]8;id=1;u\x1b\\a\x1b[4;58:5:3mb\x1b]52;c;eA==\a\x1b]4;1;#123\a\x1b[?1$p\x1bP$qm\x1b\\\x1b[3J",
		"\x1b[?69h\x1b[2;5s漢字ab漢\r\n\x1b[2;4r\x1b[2;3H\x1b['}\x1bM\x1b6\x1b9\x1b[L\x1b[2S\x1b[P", "\x1b[?1045h漢字\x1b[40D\x1b[?45h\b\b",
		"\x1b[?69h\x1b[;5s\xe6\xaa0\xe5\xad00", "\x1b[?2031h\x1b[?996n\x1b[?2031s\x1bc\x1b[?2031r",
		"漢字ab\x1b[1\"q仮\x1b]8;;u\ac\x1b[1;2;2;4;1;2;3;1$v\x1b[?2J\x1bV\x1b[2J", "漢字ab\x1b[4m\x1b[88;1;2;2;3$x\x1b[1;2;1;4$z\x1b[;;2;3;0$t\x1b[#|", "ab\x1b[1;5;1;3#|\x1b[1;5;1;3$z\x1b[1;5;1;3;1;1;1;1$v",
		"abcdefghijklmnopqrstuvwxyz\x1b[2;1H\x1b[1K\x1b[2;2H\x1b[K\x1b[3;1H\x1b[2K\x1b[M", "abcdefghijk字mn\x1b[2;1Hx\x1b[1;4H\x1b[8X\x1b[L",
		"\x1b[?47h漢a\x1b[?47l\x1b[?47h\x1b[?1049s\x1b[?1047l\x1b[?1049r", "\x1b]12;#123;?\a\x1b]5;0;?\a\x1b[?6n\x1b[?63;1048575n\x1bP$qt\x1b\\\x1b#8",
		"\x1b]133;A\a$ \x1b]133;B\als\r\n\x1b]133;C\aabcdefghijkl\x1b]133;D;2\a漢\x1b[1;3H\x1b[2@\x1b[K\x1b[L\x1b[2;1H\x1b[P\x1b[J\x1b]7;file://h/d\a",
		"\x1b]133;C;cmdline_url=a%20%1b%\a\r\n\n\x1b]133;D\a\x1b]133;C;cmdline=a\\ $'\\033\\x1\\u6f22\\c'\a\r\n\n\n\x1b]133;C;cmdline='\a",
		"\x1b]133;E;;0;\a\x1b]133;E;1;2;a%20%1b字\x1b\\\x1b]133;E;0;65536;%\a\x1b]133;E;9;3;a;b\a\x1b]133;C\a\x1b]133;E;2;0;\n\a",
		"\x1b[?69h\x1b[2;5s\x1b[2;4rabcd\x1b]133;D\ae\x1b]133;A;k=s\a\x1b[S\x1b[T\x1b['}\x1b[?47h\x1b]133;C\a\r\n\n\n\n",
		"e\u0301👨\u200d👩x\u2764\ufe0f\x1b[1;1H\u0301👍\U0001f3fd\x1b[2b漢\u0301\x1b[4h\u200d字\r\n\U0001f3fd\u200da"} {
		f.Add([]byte(s), len(s)/2)
	}
	f.Fuzz(func(t *testing.T, in []byte, cut int) { Check(t, tier, new, in, cut) })
}

// ones counts the bits set in m
func ones(m []uint64) (n int) {
	for _, w := range m {
		n += bits.OnesCount64(w)
	}
	return n
}

// sound holds a snapshot to what any core's rows hold: every pair whole, of one style and one
// extra, no extra in an erased cell nor of a kind there is none of, a row that holds an extra
// marked as one that may, every rune one a terminal draws or a cluster the core gives the runes
// of, each named once; and to colors, modes, key flags and a cursor's shape there are
func (s snapshot) sound(t testing.TB, in []byte) {
	t.Helper()
	cols, high, named := int(s.state.Cols), len(s.cells)/int(s.state.Cols), map[string]bool{}
	if s.state.Modes >= core.ModeReverseScreen<<1 || s.state.Keys > 31 || s.state.Cursor > 6 ||
		slices.ContainsFunc(s.palette, func(w uint32) bool { return w != 0 && w>>24 != 1 }) ||
		s.state.CursorColor != 0 && s.state.CursorColor>>24 != 1 || s.state.Mark > core.MarkEnd || s.state.Status < -1 || s.state.Status > 255 {
		t.Fatalf("%q leaves the state %+v and the colors %x", in, s.state, s.palette)
	}
	for i, name := range s.clusters {
		if k := utf8.RuneCountInString(name); !utf8.ValidString(name) || k < 2 || k > 32 || i >= core.ClusterMost || named[name] {
			t.Fatalf("%q makes cluster %d of %q: two to 32 runes, once and %d of them at most", in, i, name, core.ClusterMost)
		}
		named[name] = true
	}
	for i, m := range s.marks {
		if m.Y < -s.state.History || m.Y >= s.state.Rows || m.X < 0 || int(m.X) > cols || m.Status < -1 || m.Status > 255 ||
			m.kind != core.MarkEnd && m.Status >= 0 || m.Command > s.state.Commands || m.kind < core.MarkOutput && m.Command != 0 || !slices.Equal(s.marks, s.back) || i >= core.MarkMost && s.marks[i-core.MarkMost].Y == m.Y {
			t.Fatalf("%q leaves the marks %v, and found from the last up %v", in, s.marks, s.back)
		}
	}
	for i, e := range s.edits {
		if held := i > 0 && i < len(s.edits)-1; !held && e != (edit{}) ||
			held && (e.N != s.state.Edits+uint32(i+2-len(s.edits)) || e.Asked < -1 || e.Asked > 9 || e.X < 0 || e.X > core.LineMost || e.Commands > s.state.Commands ||
				len(e.text) > core.LineMost || !utf8.ValidString(e.text) || strings.Contains(e.text, "\x00") || e.Asked < 0 && (e.X > 0 || e.text != "")) {
			t.Fatalf("%q leaves %d lines that an editor said, and of those about the last %d %+v", in, s.state.Edits, core.EditsHeld, s.edits)
		}
	}
	n, failed := 0, len(s.failed)/2 // those with a command's number, and any of a core saved with none
	for _, m := range s.marks {
		if m.kind == core.MarkEnd && m.Status > 0 && n < failed && s.failed[n].Mark == m.Mark {
			n++
		} else if m.kind == core.MarkEnd && m.Status > 0 && m.Command != 0 {
			n = -1
			break
		}
	}
	if n != failed || !slices.Equal(s.failed[:failed], s.failed[failed:]) {
		t.Fatalf("%q leaves the marks %v, and of commands that failed, forth and back, %v", in, s.marks, s.failed)
	}
	for i, c := range s.cells {
		if c.Rune < 0 || c.Rune > utf8.MaxRune && int(c.Rune-core.ClusterFirst) >= len(s.clusters) {
			t.Fatalf("%q leaves at %d columns the cell at %d of row %d holding %#x, no rune and no cluster of %d", in, cols, i%cols, s.row(i/cols),
				c.Rune, len(s.clusters))
		}
		wide, spacer := c.Attrs&terminal.AttrWide != 0, c.Attrs&terminal.AttrSpacer != 0
		if wide && (i%cols == cols-1 || s.cells[i+1].Attrs&terminal.AttrSpacer == 0 || spacer || c.Rune == 0) ||
			spacer && (i%cols == 0 || s.cells[i-1].Attrs&terminal.AttrWide == 0 || c.Rune != 0) {
			t.Fatalf("%q leaves at %d columns the cell at %d of row %d half a pair: %+v", in, cols, i%cols, s.row(i/cols), c)
		}
		half := c
		half.Rune, half.Attrs = 0, c.Attrs^(terminal.AttrWide|terminal.AttrSpacer)
		if wide && (s.cells[i+1] != half || s.extras[i+1] != s.extras[i]) {
			t.Fatalf("%q leaves at %d columns the cells at %d of row %d halves of two pairs: %+v and %+v", in, cols, i%cols, s.row(i/cols), s.cells[i:i+2], s.extras[i:i+2])
		}
		if c.Rune == 0 && !spacer && s.extras[i] != (core.Extra{}) || s.extras[i].Kind&^core.Concealed > core.UnderIndex ||
			s.extras[i].Kind&core.Concealed != 0 && (s.extras[i].Kind != core.Concealed || s.extras[i].Under != color.RGB{}) {
			t.Fatalf("%q leaves at %d columns the cell %+v at %d of row %d holding %+v", in, cols, c, i%cols, s.row(i/cols), s.extras[i])
		}
	}
	for y := range high {
		held := slices.ContainsFunc(s.extras[y*cols:(y+1)*cols], func(e core.Extra) bool { return e != core.Extra{} })
		if held && s.planes[y>>6]>>(y&63)&1 == 0 {
			t.Fatalf("%q leaves row %d holding an extra, marked as one that holds none", in, s.row(y))
		}
	}
}

// reflows holds a resize of the main screen's width to the contract: no line
// doubled, and none lost but the oldest of a history then full at limit, what a
// shorter screen has no room for below the cursor's row or the reflow takes past
// its last one, and a pair no column holds; no row blank below the text that history
// could fill; the cursor on what it stood on; and every row numbered anew
func reflows(t testing.TB, in []byte, was, now snapshot, limit int) {
	t.Helper()
	old, st, stay := was.state, now.state, was.stay(now)
	pairs := st.Cols >= 2 // a column holds no pair, and the cells before one may be rows left blank
	text, held := was.lines(int(old.History+old.Rows), pairs), was.lines(stay, pairs)
	kept := strings.TrimRight(now.lines(int(st.History+st.Rows), pairs), "\n")
	at := strings.LastIndex(text, kept)
	if int(st.History) < limit && strings.HasPrefix(text, kept) {
		at = 0
	}
	row := min(old.CursorY, st.Rows-1) // the cursor's where the screen moves no further than it must
	short := at+len(kept) < len(strings.TrimRight(held, "\n"))
	switch {
	case at < 0, at > 0 && int(st.History) < limit, short && st.CursorY != row:
		t.Fatalf("%q at %d by %d, the cursor on row %d, reads\n%s\nand at %d by %d, on row %d with %d lines of history\n%s", in,
			old.Cols, old.Rows, old.CursorY, text, st.Cols, st.Rows, st.CursorY, st.History, kept)
	case st.History > 0 && now.below(int(st.History+st.Rows), now.wrap) > was.below(stay, was.on) && !erases(in):
		t.Fatalf("%q at %d by %d has %d lines below the cursor's, and at %d by %d %d, with %d in history", in, old.Cols, old.Rows,
			was.below(stay, was.on), st.Cols, st.Rows, now.below(int(st.History+st.Rows), now.wrap), st.History)
	case st.Lines != old.Lines+anew:
		t.Fatalf("%q at %d columns numbers its rows from %d, at %d from %d", in, old.Cols, old.Lines, st.Cols, st.Lines)
	}
	if c, ok := was.under(); ok && (st.Cols >= 2 || c.Attrs&(terminal.AttrWide|terminal.AttrSpacer) == 0) {
		if got, _ := now.under(); got.Rune != c.Rune || got.Attrs&terminal.AttrSpacer != c.Attrs&terminal.AttrSpacer {
			t.Fatalf("%q leaves the cursor at %d columns on %+v, and at %d on %+v", in, old.Cols, c, st.Cols, got)
		}
	}
}

// undone holds a resize of the main screen's width and its undoing, where neither lost
// a rune, to the rows there were, each cell as it was but for an erased one's background;
// a history full at limit may have lost the blank ones its first line starts with. The
// screen is the one it was, where the other width left as many blank rows at its foot.
func undone(t testing.TB, in []byte, before, was, now snapshot, limit int) {
	t.Helper()
	cols, n, m := int(now.state.Cols), before.written(), now.written()
	if before.lines(n, true) != now.lines(m, true) {
		return // reflows says which may be lost
	}
	first := 0
	if int(max(was.state.History, now.state.History)) == limit {
		for first < m && now.on(first) {
			first++
		}
		first++
	}
	same := (n == m || first > 0) && (was.state.Rows != now.state.Rows || was.foot() != before.foot() || now.foot() == before.foot())
	for y := first; same && y < m; y++ {
		from, to := before.first(y+n-m), now.first(y)
		for x := range cols {
			c, got := before.cells[from+x], now.cells[to+x]
			if c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 {
				same = same && got.Rune == 0 && got.Attrs&terminal.AttrSpacer == 0
			} else {
				same = same && got == c && now.extras[to+x] == before.extras[from+x]
				for _, m := range before.signed(y+n-m, x, x+1) { // its row and column are now's
					m.Y = int32(y) - now.state.History
					same = same && slices.Contains(now.marks, m)
				}
			}
		}
	}
	if !same {
		t.Fatalf("%q at %d columns, then %d, then %d again, was\n%s\nand is\n%s", in, cols, was.state.Cols, cols, before, now)
	}
}

// heights holds a resize of the main screen's height alone to the contract: the
// rows as they were but those lost below the cursor's and the oldest of a history
// full at limit, blank ones below them; the cursor's row up by the rows that left
// above or down by those that came back, each that history could give or, undoing a
// shorter screen, those that take it where it was; and rows numbered as they moved
func heights(t testing.TB, in []byte, before, was, now snapshot, limit int) {
	t.Helper()
	old, st, undone, cols := was.state, now.state, before.state, int(now.state.Cols)
	up, want := int(old.CursorY-st.CursorY), max(int(old.CursorY-st.Rows)+1, 0)
	if back := -int(min(st.Rows-old.Rows, old.History)); st.Rows > old.Rows {
		switch want = back; {
		case undone.Cols == st.Cols && undone.Rows == st.Rows:
			want = int(old.CursorY - undone.CursorY)
		case erases(in):
			want = min(max(up, back), 0)
		}
	}
	lost := max(int(old.History)+want-limit, 0)
	same := up == want && st.CursorX == old.CursorX && int(st.History) == int(old.History)+up-lost
	if lines := old.Lines + uint64(up); up < 0 {
		same = same && st.Lines == lines+anew
	} else {
		same = same && st.Lines == lines
	}
	for y := 0; same && y < int(st.History+st.Rows); y++ {
		to := now.first(y)
		if y >= was.stay(now)-lost {
			same = !slices.ContainsFunc(now.cells[to:to+cols], func(c core.Cell) bool { return c.Rune != 0 || c.Attrs != own })
			continue
		}
		from := was.first(lost + y)
		same = slices.Equal(now.cells[to:to+cols], was.cells[from:from+cols]) && now.wrap(y) == was.wrap(lost+y) &&
			slices.Equal(now.extras[to:to+cols], was.extras[from:from+cols])
		marks := was.signed(lost+y, 0, cols)
		for i := range marks {
			marks[i].Y = int32(y) - st.History
		}
		same = same && slices.Equal(now.signed(y, 0, cols), marks)
	}
	if !same {
		t.Fatalf("%q at %d rows, the cursor on row %d, then %d leaves\n%s\nand then at %d\n%s", in, before.state.Rows, before.state.CursorY,
			old.Rows, was, st.Rows, now)
	}
}

// anew is what a resize that numbers every row anew adds to State's Lines
const anew = 1 << 32

// erases is whether in may erase the screen whole, by ED or RIS: lines from
// before it then stay in history, however tall the screen is made
func erases(in []byte) bool { return bytes.ContainsAny(in, "Jc") }

// snapshot is what a core holds: its screen's cells and then its history's,
// their extras, the rows that wrap and those that may hold an extra, its state,
// title, answers, colors, selections and the links its cells name
type snapshot struct {
	cells          []core.Cell
	extras         []core.Extra
	wraps, planes  []uint64
	state          core.State
	title, replies string
	palette        []uint32
	selections     string
	links          string
	marks, back    []signed // a shell's, found forth and back,
	failed         []signed // and those of commands that failed, forth and then back
	dir            string
	behind         back
	told           string   // the lines of the commands its marks are of, and of the last
	edits          []edit   // those that an editor said, with the one ahead of what is held and the one to come
	clusters       []string // each cluster's runes, by its number less core.ClusterFirst
}

// edit is a line that a shell's editor said
type edit struct {
	core.Edit
	text string
}

// editsOf is what a core has of the lines numbered around those it holds
func editsOf(k core.Core) (all []edit) {
	made := k.State().Edits
	for n := made - min(made, core.EditsHeld); n-1 != made+1; n++ {
		text, e := k.Edit([]byte(">"), n)
		all = append(all, edit{e, string(text[1:])})
	}
	return all
}

// back is the rows of a screen, as a call after another has them
type back struct {
	cells         []core.Cell
	extras        []core.Extra
	wraps, planes []uint64
}

func backOf(k core.Core, y, rows int) back {
	b := back{cells: make([]core.Cell, rows*int(k.State().Cols)), extras: make([]core.Extra, rows*int(k.State().Cols)), wraps: k.Wraps(nil, y, rows), planes: k.Planes(nil, y, rows)}
	k.Rows(b.cells, y, rows)
	k.Extras(b.extras, y, rows)
	return b
}

// backs is the main screen behind the alternate one, with the row past either end of it
func backs(k core.Core) back { return backOf(k, core.Behind-1, int(k.State().Rows)+2) }

func (b back) equal(o back) bool {
	return slices.Equal(b.cells, o.cells) && slices.Equal(b.extras, o.extras) && slices.Equal(b.wraps, o.wraps) && slices.Equal(b.planes, o.planes)
}

func snap(k core.Core) snapshot {
	st := k.State()
	cols, rows, hist := int(st.Cols), int(st.Rows), int(st.History)
	s := snapshot{cells: make([]core.Cell, (rows+hist)*cols), extras: make([]core.Extra, (rows+hist)*cols), state: st,
		title: string(k.Title(nil)), marks: signs(k, false), back: signs(k, true), failed: append(signsOf(k, core.MarkFailed, false), signsOf(k, core.MarkFailed, true)...), dir: string(k.Dir(nil)), replies: string(k.Replies(nil)), palette: k.Palette(nil)}
	k.Rows(s.cells, 0, rows)
	k.Rows(s.cells[rows*cols:], -hist, hist)
	k.Extras(s.extras, 0, rows)
	k.Extras(s.extras[rows*cols:], -hist, hist)
	s.behind, s.edits = backs(k), editsOf(k)
	s.wraps = k.Wraps(nil, -hist, rows+hist)
	shown, held := k.Planes(nil, 0, rows), k.Planes(nil, -hist, hist)
	s.planes = make([]uint64, (rows+hist+63)>>6) // the screen's marks, then history's, as the cells lie
	for y := range rows + hist {
		m, i := shown, y
		if y >= rows {
			m, i = held, y-rows
		}
		s.planes[y>>6] |= m[i>>6] >> (i & 63) & 1 << (y & 63)
	}
	for sel := range core.Selections {
		text, at := k.Clipboard(nil, sel)
		s.selections += fmt.Sprintf("%d: %q at %d; ", sel, text, at)
	}
	seen := map[uint32]bool{}
	for _, e := range s.extras {
		if e.Link != 0 && !seen[e.Link] {
			seen[e.Link] = true
			s.links += fmt.Sprintf("%d: %q; ", e.Link, k.Link(nil, e.Link))
		}
	}
	for i, m := range append(slices.Clip(s.marks), signed{Mark: core.Mark{Command: st.Commands}}) {
		if line := k.Line(nil, m.Command); len(line) > 0 && (i == len(s.marks) || m.kind == core.MarkOutput) {
			s.told += fmt.Sprintf("%d: %q; ", m.Command, line)
		}
	}
	for n := range rune(st.Clusters) {
		s.clusters = append(s.clusters, string(k.Cluster(nil, core.ClusterFirst+n)))
	}
	return s
}

// name is the runes a cell's rune r stands for: its own, a cluster's, or a blank's
func (s snapshot) name(r rune) string {
	if i := int(r - core.ClusterFirst); r >= core.ClusterFirst && i < len(s.clusters) {
		return s.clusters[i]
	}
	return string(max(r, ' '))
}

// row is the row of the core cells' row i is: the screen's from 0, then history's
func (s snapshot) row(i int) int {
	if rows := int(s.state.Rows); i >= rows {
		return i - rows - int(s.state.History)
	}
	return i
}

// lines is the first n rows, history's and then the screen's, as the runes written
// in them, a cluster as its own: a line to a line, rows that go on joined, and no
// erased cell, which a reflow may keep or drop. With no pairs it is what a screen
// of one column keeps: no cell of two columns, nor a line that leaves blank.
func (s snapshot) lines(n int, pairs bool) string {
	var b strings.Builder
	start := 0
	for y := range n {
		for _, c := range s.cells[s.first(y):][:s.state.Cols] {
			if c.Rune != 0 && (pairs || c.Attrs&terminal.AttrWide == 0) {
				b.WriteString(s.name(c.Rune))
			}
		}
		if !s.on(y) || y+1 == n {
			if pairs || b.Len() > start {
				b.WriteByte('\n')
			}
			start = b.Len()
		}
	}
	return b.String()
}

// written is how many rows, history's and then the screen's, there are up to the last
// that holds a rune
func (s snapshot) written() int {
	n := int(s.state.History + s.state.Rows)
	for n > 0 && !s.holds(n-1) {
		n--
	}
	return n
}

// foot is how many blank rows stand below the last that holds a rune
func (s snapshot) foot() int { return int(s.state.History+s.state.Rows) - s.written() }

// holds is whether row y of history's and then the screen's holds a rune
func (s snapshot) holds(y int) bool {
	at := s.first(y)
	return slices.ContainsFunc(s.cells[at:at+int(s.state.Cols)], func(c core.Cell) bool { return c.Rune != 0 })
}

// first is the first of the core cells of row y of history's and then the screen's
func (s snapshot) first(y int) int {
	rows := int(s.state.Rows)
	return (y + rows) % (rows + int(s.state.History)) * int(s.state.Cols)
}

// stay is how many rows, history's and then the screen's, a resize to next's
// height leaves: all but those a shorter screen loses below the cursor's
func (s snapshot) stay(next snapshot) int {
	return int(s.state.History + min(s.state.Rows, max(next.state.Rows, s.state.CursorY+1)))
}

// signed is the marks at columns from to to, that one too, of row y of history's and then the screen's
func (s snapshot) signed(y, from, to int) (at []signed) {
	for _, m := range s.marks {
		if int(m.Y) == y-int(s.state.History) && int(m.X) >= from && int(m.X) <= to {
			at = append(at, m)
		}
	}
	return at
}

// wrap is whether row y of history's and then the screen's wraps
func (s snapshot) wrap(y int) bool { return s.wraps[y>>6]>>(y&63)&1 != 0 }

// on is whether row y's line goes on below it: it wraps, and of the rows it does so
// into one holds a rune, as blank rows under a line's text are lines of their own
func (s snapshot) on(y int) bool {
	for n := int(s.state.History + s.state.Rows); s.wrap(y) && y+1 < n; {
		if y++; s.holds(y) {
			return true
		}
	}
	return false
}

// below is the lines that start below the cursor's row in the first n rows,
// history's and then the screen's, on saying whether a row's line goes on below it
func (s snapshot) below(n int, on func(y int) bool) (lines int) {
	for y := int(s.state.History + s.state.CursorY); y+1 < n; y++ {
		if !on(y) {
			lines++
		}
	}
	return lines
}

// under is the cell under the cursor where it stands before its line's end, and
// not in the last column, where a wrap pending is not told from none
func (s snapshot) under() (core.Cell, bool) {
	cols, x, y := int(s.state.Cols), int(s.state.CursorX), int(s.state.CursorY)
	row := s.cells[y*cols : (y+1)*cols]
	n := cols
	for n > 0 && row[n-1].Rune == 0 && row[n-1].Attrs&terminal.AttrSpacer == 0 {
		n--
	}
	return row[x], x < cols-1 && (x < n || s.on(int(s.state.History)+y))
}

// equal is whether two cores hold the same: of the lines that an editor said the last alone, as many as both
// were told, since one made of a saved core has none from before
func (s snapshot) equal(o snapshot) bool {
	for i := range int(min(s.state.Edits, o.state.Edits, core.EditsHeld)) {
		a, b := s.edits[len(s.edits)-2-i], o.edits[len(o.edits)-2-i]
		if a.N, b.N = a.N-s.state.Edits, b.N-o.state.Edits; a != b {
			return false
		}
	}
	s.state.Edits, o.state.Edits = 0, 0
	return s.state == o.state && s.title == o.title && s.replies == o.replies && s.selections == o.selections &&
		s.links == o.links && slices.Equal(s.marks, o.marks) && slices.Equal(s.failed, o.failed) && s.dir == o.dir && s.told == o.told && slices.Equal(s.clusters, o.clusters) && slices.Equal(s.cells, o.cells) && slices.Equal(s.extras, o.extras) &&
		slices.Equal(s.wraps, o.wraps) && slices.Equal(s.planes, o.planes) && slices.Equal(s.palette, o.palette) && s.behind.equal(o.behind)
}

func (s snapshot) String() string {
	cols := int(s.state.Cols)
	return fmt.Sprintf("%s\nstate %+v, title %q, answers %q, wraps %b, planes %b, links %s, selections %s, marks %v, directory %q, lines %s",
		show(text(s.cells[:int(s.state.Rows)*cols], cols, s.name)), s.state, s.title, s.replies, s.wraps, s.planes, s.links, s.selections, s.marks, s.dir, s.told)
}

// screen is a core's screen as rows of text, a cluster as its runes, the blanks
// after each row's last rune and the blank rows after the last one cut
func screen(k core.Core) []string {
	st := k.State()
	cells := make([]core.Cell, st.Cols*st.Rows)
	k.Rows(cells, 0, int(st.Rows))
	return text(cells, int(st.Cols), named(k))
}

// named is the runes a rune of k's cells stands for: its own, a cluster's, or a
// blank's
func named(k core.Core) func(rune) string {
	return func(r rune) string {
		if r >= core.ClusterFirst {
			return string(k.Cluster(nil, r))
		}
		return string(max(r, ' '))
	}
}

func text(cells []core.Cell, cols int, name func(rune) string) []string {
	var rows []string
	for y := 0; y*cols < len(cells); y++ {
		var b strings.Builder
		for _, c := range cells[y*cols : (y+1)*cols] {
			if c.Attrs&terminal.AttrSpacer == 0 { // a wide rune's second column adds nothing
				b.WriteString(name(c.Rune))
			}
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows
}

func equalRows(got, want []string) bool {
	for len(want) > 0 && want[len(want)-1] == "" {
		want = want[:len(want)-1]
	}
	return strings.Join(got, "\n") == strings.Join(want, "\n")
}

func show(rows []string) string {
	if len(rows) == 0 {
		return "  (blank)"
	}
	return "  |" + strings.Join(rows, "|\n  |") + "|"
}

// at is the cell at column x of row y
func at(k core.Core, x, y int) core.Cell {
	row := make([]core.Cell, k.State().Cols)
	k.Rows(row, y, 1)
	return row[x]
}

// link is a core as the terminal a Terminal draws on: what is written to it the
// core parses
type link struct {
	mu         sync.Mutex
	core       core.Core
	cols, rows int
	woken      chan struct{}
}

func (l *link) Init() error                     { return nil }
func (l *link) Fini()                           {}
func (l *link) Size() (int, int)                { return l.cols, l.rows }
func (l *link) SetResizeHandler(func(int, int)) {}

func (l *link) Write(p []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.core.Feed(p)
	return nil
}

func (l *link) Read(wait time.Duration) ([]byte, error) {
	var passed <-chan time.Time
	if wait >= 0 {
		passed = time.After(wait)
	}
	select {
	case <-l.woken:
	case <-passed:
	}
	return nil, nil
}

func (l *link) Wake() {
	select {
	case l.woken <- struct{}{}:
	default:
	}
}

// frames draws a program's frames through lixenwraith/terminal onto a core and
// reads each back: cells of every style and color kind, changed a few at a time,
// in runs, and by rows that scroll, at three sizes
func frames(t *testing.T, new New) {
	runes := []rune{' ', 0, 'a', 'é', '█', '─', '~'}
	colors := []color.RGB{{}, {R: 1, G: 2, B: 3}, {R: 200, G: 10, B: 10}, {R: 9}, {R: 196}}
	for _, size := range [][2]int{{7, 5}, {33, 8}, {80, 24}} {
		w, h := size[0], size[1]
		rng := rand.New(rand.NewPCG(uint64(w), uint64(h)))
		l := &link{core: new(w, h, 0), cols: w, rows: h, woken: make(chan struct{}, 1)}
		term := terminal.NewWithBackend(l, terminal.ColorModeTrueColor)
		if err := term.Init(); err != nil {
			t.Fatal(err)
		}
		// A color is RGB, a palette index or the terminal's own, never two of them
		fgs := []terminal.Attr{0, terminal.AttrFg256, terminal.AttrFgDefault}
		bgs := []terminal.Attr{0, terminal.AttrBg256, terminal.AttrBgDefault}
		cell := func() core.Cell {
			return core.Cell{Rune: runes[rng.IntN(len(runes))], Fg: colors[rng.IntN(len(colors))], Bg: colors[rng.IntN(len(colors))],
				Attrs: terminal.Attr(rng.Uint32()&rng.Uint32())&terminal.AttrStyle | fgs[rng.IntN(3)] | bgs[rng.IntN(3)]}
		}
		frame := make([]core.Cell, w*h)
		for i := range frame {
			frame[i] = cell()
		}
		for n := range 60 {
			switch rng.IntN(4) {
			case 0: // rows move up or down, as text scrolls, and the rows left take new cells
				k := 1 + rng.IntN(min(3, h-1))
				if rng.IntN(2) == 0 {
					copy(frame, frame[k*w:])
					for i := (h - k) * w; i < h*w; i++ {
						frame[i] = cell()
					}
				} else {
					copy(frame[k*w:], frame[:(h-k)*w])
					for i := range k * w {
						frame[i] = cell()
					}
				}
			case 1: // a run of one cell
				c, i := cell(), rng.IntN(len(frame))
				for k := i; k < min(i+1+rng.IntN(2*w), len(frame)); k++ {
					frame[k] = c
				}
			default:
				for range 1 + rng.IntN(len(frame)/4+1) {
					frame[rng.IntN(len(frame))] = cell()
				}
			}
			if n%20 == 19 {
				term.Sync()
			}
			term.Flush(frame, w, h)
			var x, y int
			var got core.Cell
			shown := false
			for until := time.Now().Add(5 * time.Second); !shown && time.Now().Before(until); time.Sleep(50 * time.Microsecond) {
				x, y, got, shown = l.differs(frame)
			}
			if !shown {
				term.Fini()
				t.Fatalf("%dx%d, frame %d: the cell at %d, %d is %+v, drawn %+v", w, h, n, x, y, got, frame[y*w+x])
			}
		}
		term.Fini()
	}
}

// differs is the first cell of the core's screen that does not show frame's, and
// whether none does
func (l *link) differs(frame []core.Cell) (x, y int, got core.Cell, same bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	cells := make([]core.Cell, len(frame))
	l.core.Rows(cells, 0, l.rows)
	for i, c := range cells {
		if !shows(c, frame[i]) {
			return i % l.cols, i / l.cols, c, false
		}
	}
	return 0, 0, core.Cell{}, true
}

// shows is whether got is want as a terminal shows it: a blank is its background
// alone, a palette color its index, a color the terminal's own no RGB, and an
// underline's shape nothing without the underline
func shows(got, want core.Cell) bool {
	const marks = terminal.AttrUnderline | terminal.AttrReverse | terminal.AttrStrikethrough
	if want.Attrs&terminal.AttrUnderline == 0 {
		want.Attrs &^= terminal.AttrUnderlineShape
	}
	same := func(a, b color.RGB, kind, index, own terminal.Attr) bool {
		return kind&own != 0 || a == b || kind&index != 0 && a.R == b.R
	}
	if got.Attrs&terminal.AttrBgColor != want.Attrs&terminal.AttrBgColor ||
		!same(got.Bg, want.Bg, want.Attrs, terminal.AttrBg256, terminal.AttrBgDefault) {
		return false
	}
	if want.Rune&^' ' == 0 && want.Attrs&marks == 0 {
		return got.Rune&^' ' == 0 && got.Attrs&marks == 0
	}
	return got.Rune == max(terminal.CellRune(want.Rune), ' ') && got.Attrs == want.Attrs &&
		same(got.Fg, want.Fg, want.Attrs, terminal.AttrFg256, terminal.AttrFgDefault)
}
