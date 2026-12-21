package coretest

import (
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// Tier 1's cases past those of cases.go: the modes full-screen programs set, the
// cursor's save, the margins, scrolls and the damage they make, the resets, a
// resize, and wide runes in two cells by the width table terminal draws by
func init() { cases = append(cases, tier1Cases...) }

// pairs checks how the cells along row y lie: w a wide rune, s its spacer and
// any other byte a cell of one column
func pairs(y int, want string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		row := make([]core.Cell, k.State().Cols)
		k.Rows(row, y, 1)
		for x := range len(want) {
			got := row[x].Attrs & (terminal.AttrWide | terminal.AttrSpacer)
			switch want[x] {
			case 'w':
				if got != terminal.AttrWide || row[x].Rune == 0 {
					t.Errorf("the cell at %d, %d is %+v, want a wide rune", x, y, row[x])
				}
			case 's':
				if got != terminal.AttrSpacer || row[x].Rune != 0 {
					t.Errorf("the cell at %d, %d is %+v, want a spacer", x, y, row[x])
				}
			default:
				if got != 0 {
					t.Errorf("the cell at %d, %d is %+v, want a cell of one column", x, y, row[x])
				}
			}
		}
	}
}

// unwrapped checks that none of the first n rows wraps
func unwrapped(n int) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if w := k.Wraps(nil, 0, n); w[0] != 0 {
			t.Errorf("rows that wrap are %b, want none", w)
		}
	}
}

// resized checks what a resize to cols by rows and then in leave: the screen's
// rows and the cursor
func resized(cols, rows int, in string, want []string, x, y int) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		k.Resize(cols, rows)
		k.Feed([]byte(in))
		if got, st := screen(k), k.State(); !equalRows(got, want) || int(st.CursorX) != x || int(st.CursorY) != y {
			t.Errorf("a resize to %d by %d and %q leave\n%s\nthe cursor at %d, %d; want\n%s\nand %d, %d",
				cols, rows, in, show(got), st.CursorX, st.CursorY, show(want), x, y)
		}
	}
}

var tier1Cases = []kase{
	// Origin mode and the cursor's save
	{name: "origin mode counts rows from the top margin and keeps the cursor between the margins", tier: Tier1,
		in:     "\x1b[2;3r\x1b[?6h\x1b[HA\x1b[99;5HB\x1b[1;1H\x1b[AC\x1b[99BD\x1b[6n",
		screen: []string{"", "C", " D  B"}, cursor: [2]int{2, 2}, replies: "\x1b[2;3R"},
	{name: "origin mode takes the cursor to the top margin as it comes on", tier: Tier1, in: "\x1b[2;3r\x1b[3;3H\x1b[?6hX",
		screen: []string{"", "X"}, cursor: [2]int{1, 1}},
	{name: "a row is set from the top margin in origin mode", tier: Tier1, in: "\x1b[2;3r\x1b[?6h\x1b[1dX",
		screen: []string{"", "X"}, cursor: [2]int{1, 1}},
	{name: "leaving origin mode takes the cursor to the screen's top", tier: Tier1, in: "\x1b[2;3r\x1b[?6h\x1b[?6lX",
		screen: []string{"X"}, cursor: [2]int{1, 0}},
	{name: "new margins take the cursor to the top margin in origin mode", tier: Tier1, in: "\x1b[?6h\x1b[2;3rX",
		screen: []string{"", "X"}, cursor: [2]int{1, 1}, apart: "tmux takes the cursor to the screen's top whatever the mode"},
	{name: "the cursor's save keeps origin mode and the pen", tier: Tier1,
		in:     "\x1b[2;3r\x1b[?6h\x1b[1m\x1b7\x1b[?6l\x1b[0m\x1b[4;5H\x1b8\x1b[HX",
		screen: []string{"", "X"}, cursor: [2]int{1, 1}, check: func(t *testing.T, k core.Core) {
			if got, want := at(k, 0, 1), (core.Cell{Rune: 'X', Attrs: own | bold}); !shows(got, want) {
				t.Errorf("the cell at 0, 1 is %+v, want %+v", got, want)
			}
		}},
	{name: "the cursor's save keeps the character sets", tier: Tier1, in: "\x1b(0\x1b7\x1b(Bq\x1b8\x1b[Cq",
		screen: []string{"q─"}, cursor: [2]int{2, 0}, apart: "tmux's capture gives the bytes sent, not the lines drawn"},
	{name: "a cursor never saved is put back at the top left with the pen a core starts with", tier: Tier1,
		in: "\x1b[3;3H\x1b[1m\x1b8X", screen: []string{"X"}, cursor: [2]int{1, 0}, check: styles(core.Cell{Rune: 'X', Attrs: own})},
	{name: "a cursor saved is put back within the screen as it now is", tier: Tier1, in: "\x1b[4;9H\x1b7",
		cursor: [2]int{8, 3}, check: resized(4, 2, "\x1b8X", []string{"", "   X"}, 3, 1)},
	{name: "CSI s and CSI u save the cursor and put it back", tier: Tier1, in: "ab\x1b[s\x1b[3;3Hcd\x1b[uX",
		screen: []string{"abX", "", "  cd"}, cursor: [2]int{3, 0}},

	// Insert mode, wrapping, the character sets and tab stops
	{name: "insert mode moves the rest of the row right and off its end", tier: Tier1, cols: 6, rows: 2,
		in: "abcdef\x1b[1;2H\x1b[4hXY\x1b[4lZ", screen: []string{"aXYZcd"}, cursor: [2]int{4, 0}},
	{name: "insert mode wraps at the row's end as text does", tier: Tier1, cols: 4, rows: 2, in: "abc\x1b[1;1H\x1b[4hXYZWV",
		screen: []string{"XYZW", "V"}, cursor: [2]int{1, 1}},
	{name: "turning wrapping off leaves the cursor in the last column", tier: Tier1, in: "abcdefghij\x1b[?7lX",
		screen: []string{"abcdefghiX"}, cursor: [2]int{9, 0}, apart: "tmux drops a rune written past a full row once wrapping is off"},
	{name: "an edit at a full row's end ends the wrap pending", tier: Tier1, cols: 10, rows: 5,
		in:     "abcdefghij\x1b[KX\r\nabcdefghij\x1b[JY\r\nabcdefghij\x1b[@Z\r\nabcdefghij\x1b[PW\r\nabcdefghij\x1b[XV",
		screen: []string{"abcdefghiX", "abcdefghiY", "abcdefghiZ", "abcdefghiW", "abcdefghiV"}, cursor: [2]int{9, 4},
		apart: "tmux keeps the wrap pending"},
	{name: "a backspace or a tab at a full row's end ends the wrap pending", tier: Tier1, in: "abcdefghij\bX\r\nabcdefghij\tY",
		screen: []string{"abcdefghXj", "abcdefghiY"}, cursor: [2]int{9, 1},
		apart: "tmux leaves a backspace at the last column and keeps the wrap pending past a tab"},
	{name: "SO and SI shift between G0 and G1, and the British set draws a pound sign", tier: Tier1,
		in: "\x1b)0a\x0eqx\x0fq\x1b(A#\x1b(B#", screen: []string{"a─│q£#"}, cursor: [2]int{6, 0},
		apart: "tmux's capture gives the bytes sent, not the lines drawn, and it has no British set"},
	{name: "tab stops lie every eighth column", tier: Tier1, cols: 20, rows: 2, in: "a\t\tb",
		screen: []string{"a               b"}, cursor: [2]int{17, 0}},
	{name: "a back tab goes to the stops before the cursor", tier: Tier1, in: "\x1b[1;10H\x1b[ZA\x1b[1;10H\x1b[2ZB",
		screen: []string{"B       A"}, cursor: [2]int{1, 0}},
	{name: "a tab stop is cleared where the cursor is", tier: Tier1, cols: 20, rows: 2, in: "\x1b[1;9H\x1b[g\r\tA",
		screen: []string{"                A"}, cursor: [2]int{17, 0}},
	{name: "deleted characters bring in erased cells at the row's end", tier: Tier1, in: "abcdefghij\x1b[1;1H\x1b[3P",
		screen: []string{"defghij"}, cursor: [2]int{0, 0}},
	{name: "a row erased to its end no longer wraps", tier: Tier1, cols: 4, rows: 2, in: "abcdef\x1b[1;1H\x1b[K",
		screen: []string{"", "ef"}, cursor: [2]int{0, 0}, check: unwrapped(2)},
	{name: "a repeat with nothing before it does nothing", tier: Tier1, in: "\x1b[3bX", screen: []string{"X"}, cursor: [2]int{1, 0}},
	{name: "a repeat goes on past a row's end", tier: Tier1, in: "a\x1b[12b", screen: []string{"aaaaaaaaaa", "aaa"},
		cursor: [2]int{3, 1}, apart: "tmux ends a repeat with its row, where xterm goes on"},
	{name: "two intermediates drop a sequence", tier: Tier1, in: "abc\x1b[4h\x1b[!!p\x1b[HX", screen: []string{"Xabc"},
		cursor: [2]int{1, 0}},

	// The alternate screens
	{name: "the alternate screens of 47 and 1047 leave the cursor where it was", tier: Tier1,
		in:     "main\x1b[?47h\x1b[2;1Ha\x1b[?47l\x1b[?1047h\x1b[3;3Hb\x1b[?1047lX",
		screen: []string{"main", "", "   X"}, cursor: [2]int{4, 2}},
	{name: "1048 saves the cursor and puts it back", tier: Tier1, in: "ab\x1b[?1048h\x1b[3;3Hcd\x1b[?1048lX",
		screen: []string{"abX", "", "  cd"}, cursor: [2]int{3, 0}, apart: "tmux takes no 1048"},
	{name: "leaving by 1049 puts the cursor back whichever screen shows", tier: Tier1,
		in: "main\x1b[?1049h\x1b[2;2Hx\x1b[?47l\x1b[?1049lY", screen: []string{"mainY"}, cursor: [2]int{5, 0}},
	{name: "a second 1049 keeps the cursor the first saved", tier: Tier1,
		in: "\x1b[2;2H\x1b[?1049h\x1b[3;3H\x1b[?1049h\x1b[?1049lX", screen: []string{"", " X"}, cursor: [2]int{2, 1}},
	{name: "the alternate screen comes back erased", tier: Tier1, in: "\x1b[?1049h\x1b[2;2HA\x1b[?1049l\x1b[?1049hB",
		screen: []string{"B"}, cursor: [2]int{1, 0}},
	{name: "the margins stay as the alternate screen comes and goes", tier: Tier1, in: "\x1b[2;3r\x1b[?1049h\x1b[3;1HA\nC",
		screen: []string{"", "A", " C"}, cursor: [2]int{2, 2}},

	// Lines in and out, the margins and the damage scrolls make
	{name: "lines are inserted and deleted within the margins alone", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[1;1H\x1b[L\x1b[4;1H\x1b[M",
		screen: []string{"1", "2", "3", "4"}, cursor: [2]int{0, 3},
		apart: "tmux takes lines in and out below a cursor outside the margins"},
	{name: "inserting or deleting lines takes the cursor to the first column", tier: Tier1, in: "abc\x1b[1;3H\x1b[LX",
		screen: []string{"X", "abc"}, cursor: [2]int{1, 0}, apart: "tmux leaves the cursor's column where it was"},
	{name: "deleted lines go nowhere, and lines scrolled up from the top margin go to history", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\x1b[H\x1b[M\x1b[1;3r\x1b[S",
		screen: []string{"3", "4"}, cursor: [2]int{0, 0}, check: history(0, "2")},
	{name: "lines scrolled up by a count go to history as a line feed's do", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2S",
		screen: []string{"3", "4"}, cursor: [2]int{1, 3},
		check: all(history(2, "2", "1"), state(core.State{History: 2, Lines: 2}, scrollback))},
	{name: "the screen scrolls down by a count of one", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[1T",
		screen: []string{"", "1", "2", "3"}, cursor: [2]int{1, 3}},
	{name: "the cursor stops at the margin it is past or between", tier: Tier1,
		in:     "\x1b[2;3r\x1b[4;1HA\x1b[5AB\x1b[1;1H\x1b[9BC\x1b[3;3H\x1b[BD",
		screen: []string{"", " B", "C D", "A"}, cursor: [2]int{3, 2}},
	{name: "a bottom margin past the screen is its last row", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2;99r\x1b[4;1H\nX",
		screen: []string{"1", "3", "4", "X"}, cursor: [2]int{1, 3}, check: history(0)},
	{name: "a line feed below the bottom margin on the last row moves nothing", tier: Tier1,
		in: "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[4;1H\nX", screen: []string{"1", "2", "3", "X"}, cursor: [2]int{1, 3}},
	{name: "a reverse index above the top margin moves up a row", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[3;4r\x1b[2;1H\x1bMX",
		screen: []string{"X", "2", "3", "4"}, cursor: [2]int{1, 0}},
	{name: "rows a scroll between the margins moves are reported changed", tier: Tier1, in: "1\r\n2\r\n3\r\n4",
		screen: []string{"1", "2", "3", "4"}, cursor: [2]int{1, 3}, check: func(t *testing.T, k core.Core) {
			k.Damage(nil)
			for _, c := range []struct {
				in   string
				rows uint64
			}{{"\x1b[2;4r\x1b[2;1H\x1bM", 0b1110}, {"\x1b[1;3r\x1b[3;1H\n", 0b0111}} {
				k.Feed([]byte(c.in))
				if d, scrolled := k.Damage(nil); d[0] != c.rows || scrolled != 0 {
					t.Errorf("%q changes rows %b and scrolls %d lines; want rows %b and none", c.in, d[0], scrolled, c.rows)
				}
			}
		}},
	{name: "a row a scroll brings in is erased whole and does not wrap", tier: Tier1, cols: 4, rows: 2,
		in: strings.Repeat("abcdefgh", 7) + "\r\n", screen: []string{"efgh"}, cursor: [2]int{0, 1},
		check: all(unwrapped(2), func(t *testing.T, k core.Core) {
			if w := k.Wraps(nil, -1, 1); w[0] != 1 {
				t.Errorf("history's newest line wraps %b, want it to", w)
			}
		})},

	// Resets and a resize
	{name: "a soft reset sets the modes and the pen as a core starts and keeps the screen", tier: Tier1,
		in:     "abc\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?25l\x1b[?1h\x1b=\x1b(0\x1b[3;3H\x1b7\x1b[!p\x1b8q\x1b[3;9Hxyz",
		screen: []string{"qbc", "", "        xy", "z"}, cursor: [2]int{1, 3},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), state(core.State{Modes: core.ModeCursorVisible}, modes)),
		apart: "tmux takes no soft reset"},
	{name: "a full reset erases the screen and sets every mode as a core starts, history kept", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\r\n5\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?1000h\x1b[>1u\x1b[5 q\x1b(0\x1b[3g\x1b[?1049h\x1bcq\ta",
		screen: []string{"q       a"}, cursor: [2]int{9, 0},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), history(1, "1"), state(core.State{Modes: core.ModeCursorVisible},
			func(s *core.State) { *s = core.State{Modes: s.Modes, Keys: s.Keys, Cursor: s.Cursor} }))},
	{name: "a full reset leaves the alternate screen and wraps again", tier: Tier1,
		in: "\x1b[?7l\x1b[?1049h\x1bc0123456789X\r\n\r\n\r\n\r\n", cursor: [2]int{0, 3}, check: history(2, "X", "0123456789")},
	{name: "a full reset forgets the rune a repeat repeats", tier: Tier1, in: "a\x1bc\x1b[2bX", screen: []string{"X"},
		cursor: [2]int{1, 0}},
	{name: "a resize keeps the cursor's row, the rows above it going to history", tier: Tier1, cols: 4, rows: 4,
		in: "1\r\n2\r\n3\r\n4\x1b[3;1H", screen: []string{"1", "2", "3", "4"}, cursor: [2]int{0, 2},
		check: func(t *testing.T, k core.Core) {
			k.Damage(nil)
			for i, rows := range []int{2, 3} {
				k.Resize(4, rows)
				st := k.State()
				if got := screen(k); !equalRows(got, []string{"2", "3"}) || st.CursorX != 0 || st.CursorY != 1 || st.History != 1 {
					t.Errorf("at %d rows the screen is\n%s\nthe cursor at %d, %d and history %d lines; want 2 and 3, 0, 1 and 1",
						rows, show(got), st.CursorX, st.CursorY, st.History)
				}
				if _, scrolled := k.Damage(nil); scrolled != 1-i {
					t.Errorf("a resize to %d rows scrolls %d lines, want %d", rows, scrolled, 1-i)
				}
			}
		}},
	{name: "a resize ends the wrap a full row left pending", tier: Tier1, in: "abcdefghij", screen: []string{"abcdefghij"},
		cursor: [2]int{9, 0}, check: resized(12, 4, "X", []string{"abcdefghiX"}, 10, 0)},
	{name: "rows a scroll brings in after a resize narrower are erased past its width", tier: Tier1, cols: 10, rows: 2,
		in: strings.Repeat("abcdefghij\r\n", 11), screen: []string{"abcdefghij"}, cursor: [2]int{0, 1},
		check: func(t *testing.T, k core.Core) {
			resized(4, 2, "\r\n\r\n\r\n", nil, 0, 1)(t, k)
			resized(10, 2, "", nil, 0, 1)(t, k)
		}},

	// Wide runes and clusters
	{name: "a wide rune takes two cells, its own and a spacer", tier: Tier1, in: "漢😀ab", screen: []string{"漢😀ab"},
		cursor: [2]int{6, 0}, check: pairs(0, "wsws..")},
	{name: "a wide rune wraps where one column is left", tier: Tier1, cols: 5, rows: 3, in: "abcd漢x",
		screen: []string{"abcd", "漢x"}, cursor: [2]int{3, 1}, check: func(t *testing.T, k core.Core) {
			if w := k.Wraps(nil, 0, 3); w[0] != 1 {
				t.Errorf("rows that wrap are %b, want the first alone", w)
			}
			pairs(1, "ws.")(t, k)
		}},
	{name: "with wrapping off a wide rune that does not fit is dropped", tier: Tier1, cols: 5, rows: 3, in: "\x1b[?7labcd漢x",
		screen: []string{"abcdx"}, cursor: [2]int{4, 0}},
	{name: "a mark with no rune before it is dropped", tier: Tier1, in: "\xcc\x81ab", screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a rune of no width joins the cell before, which keeps its own rune", tier: Tier1, in: "e\xcc\x81\xe2\x80\x8b漢\xcc\x81x",
		screen: []string{"e漢x"}, cursor: [2]int{4, 0}, check: pairs(0, ".ws."),
		apart: "tmux keeps a mark in its base's cell, where a cell holds one rune"},
	{name: "a rune written over a pair's first column erases its spacer", tier: Tier1, in: "漢字\x1b[1;1Hé",
		screen: []string{"é 字"}, cursor: [2]int{1, 0}, check: pairs(0, "..ws")},
	{name: "a rune written over a pair's spacer erases its rune", tier: Tier1, in: "漢字仮名\x1b[1;2Hé\x1b[1;6Hü",
		screen: []string{" é字 ü名"}, cursor: [2]int{6, 0}, check: pairs(0, "..ws..ws")},
	{name: "a wide rune written over pairs erases what it leaves of them", tier: Tier1, in: "漢字\x1b[1;2H仮",
		screen: []string{" 仮"}, cursor: [2]int{3, 0}, check: pairs(0, ".ws.")},
	{name: "ASCII written over a pair's spacer erases its rune", tier: Tier1, in: "漢字\x1b[1;2HX", screen: []string{" X字"},
		cursor: [2]int{2, 0}, check: pairs(0, "..ws"), apart: "tmux leaves a wide rune under ASCII written over its spacer"},
	{name: "an edit that splits a pair erases what it leaves of it", tier: Tier1, cols: 10, rows: 5,
		in: "漢字ab\r\n漢字ab\r\n漢字ab\r\n漢字ab\r\nabcdefgh漢\x1b[1;2H\x1b[@\x1b[2;2H\x1b[P\x1b[3;3H\x1b[X\x1b[4;2H\x1b[K" +
			"\x1b[5;1H\x1b[@",
		screen: []string{"   字ab", " 字ab", "漢  ab", "", " abcdefgh"}, cursor: [2]int{0, 4},
		apart: "tmux leaves the halves an edit splits"},
	{name: "insert mode moves a pair right whole", tier: Tier1, in: "ab漢\x1b[1;1H\x1b[4hX", screen: []string{"Xab漢"},
		cursor: [2]int{1, 0}, check: pairs(0, "...ws")},
	{name: "insert mode makes room for a wide rune's two cells", tier: Tier1, in: "ab\x1b[1;1H\x1b[4h漢",
		screen: []string{"漢ab"}, cursor: [2]int{2, 0}, check: pairs(0, "ws..")},
	{name: "a wide rune is repeated as a pair", tier: Tier1, in: "漢\x1b[2b", screen: []string{"漢漢漢"}, cursor: [2]int{6, 0},
		check: pairs(0, "wswsws"), apart: "tmux repeats ASCII alone"},
	{name: "a resize cuts a pair at its edge, and history keeps the cells its lines left with", tier: Tier1,
		in: "ab漢def\r\n\r\n\r\n\r\nab漢cd", screen: []string{"", "", "", "ab漢cd"}, cursor: [2]int{6, 3},
		check: func(t *testing.T, k core.Core) {
			for _, size := range []struct {
				cols         int
				line, bottom string
			}{{3, "ab", "ab"}, {10, "ab漢def", "ab"}, {12, "ab漢def", "ab"}} {
				k.Resize(size.cols, 4)
				cells := make([]core.Cell, 5*size.cols)
				k.Rows(cells, -1, 5)
				if got := text(cells, size.cols); len(got) != 5 || got[0] != size.line || got[4] != size.bottom {
					t.Errorf("at %d columns history and the screen read %q, want %q above and %q at the bottom",
						size.cols, got, size.line, size.bottom)
				}
				if c := cells[len(cells)-1]; !shows(c, core.Cell{Attrs: terminal.AttrBgDefault}) {
					t.Errorf("at %d columns the last cell is %+v, want an empty one", size.cols, c)
				}
			}
		}},
}
