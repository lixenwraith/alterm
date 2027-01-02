package coretest

import (
	"strconv"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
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

// cell checks the cell at x, y is want to the byte
func cell(x, y int, want core.Cell) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got := at(k, x, y); got != want {
			t.Errorf("the cell at %d, %d is %+v, want %+v", x, y, got, want)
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

// damaged checks the rows, numbered from 1, each input of ins changes with no
// line scrolled: an input and its rows in turn
func damaged(ins ...string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		k.Damage(nil)
		for i := 0; i < len(ins); i += 2 {
			k.Feed([]byte(ins[i]))
			d, scrolled := k.Damage(nil)
			got := ""
			for y := range 64 {
				if d[0]>>y&1 != 0 {
					got += strconv.Itoa(y + 1)
				}
			}
			if got != ins[i+1] || scrolled != 0 {
				t.Errorf("%q changes rows %s and scrolls %d lines; want rows %s and none", ins[i], got, scrolled, ins[i+1])
			}
		}
	}
}

// filled is a screen of 10 by 4 with a rune in every cell, and sides the side
// margins at its columns 3 and 6; the rest why tmux is apart
const (
	filled    = "abcdefghij\r\nklmnopqrst\r\nuvwxyzABCD\r\nEFGHIJKLMN"
	sides     = "\x1b[?69h\x1b[3;6s"
	noSides   = "tmux takes no DECLRMM"
	noColumns = "tmux moves no columns"
	noReverse = "tmux takes no reverse wraparound"
	noAreas   = "tmux takes no rectangles"
	noGuard   = "tmux protects no cell"
	erases47  = "tmux erases the alternate screen each time it shows"
)

// clustered checks that the cell at column x of row 0 names a cluster of want
func clustered(x int, want string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if c := at(k, x, 0); c.Rune < core.ClusterFirst || string(k.Cluster(nil, c.Rune)) != want {
			t.Errorf("the cell at %d, 0 holds %#x, %q; want a cluster of %q", x, c.Rune, k.Cluster(nil, c.Rune), want)
		}
	}
}

// both runs each of checks
func both(checks ...func(*testing.T, core.Core)) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for _, check := range checks {
			check(t, k)
		}
	}
}

var tier1Cases = []kase{
	{name: "a mark joins the rune before it in one cell", tier: Tier1, in: "e\u0301x",
		screen: []string{"e\u0301x"}, cursor: [2]int{2, 0}, check: clustered(0, "e\u0301")},
	{name: "a mark joins the last column's rune while it waits to wrap", tier: Tier1, cols: 3, rows: 2, in: "abc\u0301d",
		screen: []string{"abc\u0301", "d"}, cursor: [2]int{1, 1}},
	{name: "a mark joins a wide rune across its second column", tier: Tier1, in: "漢\u0301x",
		screen: []string{"漢\u0301x"}, cursor: [2]int{3, 0}, check: both(pairs(0, "ws."), clustered(0, "漢\u0301"))},
	{name: "the rune after a joiner goes on in its cell", tier: Tier1, in: "👨\u200d👩\u200d👧x",
		screen: []string{"👨\u200d👩\u200d👧x"}, cursor: [2]int{3, 0}, check: both(pairs(0, "ws."), clustered(0, "👨\u200d👩\u200d👧"))},
	{name: "a rune of ASCII after a joiner stands alone", tier: Tier1, in: "👨\u200da",
		screen: []string{"👨\u200da"}, cursor: [2]int{3, 0}, check: pairs(0, "ws.")},
	{name: "a joiner's cell takes the next rune past ASCII that finds the cursor behind it, another dropped at the last column", tier: Tier1,
		in: "\x1b[?7labcdefghijk\u200d\U0001f3fdé", screen: []string{"abcdefghi\u200dék"}, cursor: [2]int{9, 0}, // Check has twelve
		apart: "tmux with wrapping off draws half a wide rune in the last column"},
	{name: "a joiner's cell takes the next rune past ASCII that finds the cursor behind it, another too wide for the screen", tier: Tier1,
		cols: 1, rows: 3, in: "a\u200d\U0001f3fdé", screen: []string{"a\u200dé"}, cursor: [2]int{0, 0},
		apart: "tmux draws a rune after one too wide for the screen over what was there"},
	{name: "the emoji selector makes a cell of one column two", tier: Tier1, in: "\u2764\ufe0fx",
		screen: []string{"\u2764\ufe0fx"}, cursor: [2]int{3, 0}, check: both(pairs(0, "ws."), clustered(0, "\u2764\ufe0f")),
		apart: "tmux's capture shows the second column of a cell the selector widened as a space"},
	{name: "a cell the selector widens over a pair's first column erases its second", tier: Tier1, in: "\u2764漢\x1b[1;2H\ufe0f",
		screen: []string{"\u2764\ufe0f"}, cursor: [2]int{2, 0}, check: pairs(0, "ws."),
		apart: "tmux keeps the rune of a pair whose first column a widened cell takes"},
	{name: "the text selector joins and leaves the cell its column", tier: Tier1, in: "\u2764\ufe0ex",
		screen: []string{"\u2764\ufe0ex"}, cursor: [2]int{2, 0}, check: clustered(0, "\u2764\ufe0e")},
	{name: "a skin tone joins the emoji before it", tier: Tier1, in: "👍\U0001f3fdx",
		screen: []string{"👍\U0001f3fdx"}, cursor: [2]int{3, 0}, check: both(pairs(0, "ws."), clustered(0, "👍\U0001f3fd"))},
	{name: "a skin tone joins an emoji whose second column the cursor is on, and widens nothing", tier: Tier1, in: "👍\x1b[1;2H\U0001f3fd",
		screen: []string{"👍\U0001f3fd"}, cursor: [2]int{1, 0}, check: pairs(0, "ws"), apart: "tmux joins a tone from behind both columns alone"},
	{name: "a skin tone after ASCII takes two columns of its own", tier: Tier1, in: "a\U0001f3fdx",
		screen: []string{"a\U0001f3fdx"}, cursor: [2]int{4, 0}, check: pairs(0, ".ws.")},
	{name: "the emoji selector widens nothing in the last column", tier: Tier1, cols: 3, rows: 2, in: "ab\u2764\ufe0fd",
		screen: []string{"ab\u2764\ufe0f", "d"}, cursor: [2]int{1, 1}, apart: "tmux loses a cell the selector widens in the last column"},
	{name: "a cluster takes thirty-two runes and drops the rest", tier: Tier1, in: "a" + strings.Repeat("\u0301", 40) + "x",
		screen: []string{"a" + strings.Repeat("\u0301", 31) + "x"}, cursor: [2]int{2, 0}, apart: "tmux keeps 21 bytes to a cell"},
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
	{name: "a back tab with no stop left before the cursor goes to the first column", tier: Tier1, in: "\x1b[ZA\x1b[2;4H\x1b[9ZB",
		screen: []string{"A", "B"}, cursor: [2]int{1, 1}},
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
	{name: "the alternate screen of 47 is shown as it was left, by whichever mode", tier: Tier1,
		in:     "main\x1b[?47h\x1b[Ha\x1b[?47l\x1b[?47hb\x1b[?47l\x1b[?1047hc\x1b[?47l\x1b[?1049hd\x1b[?1049l\x1b[?47h\x1b[1;5He",
		screen: []string{"   de"}, cursor: [2]int{5, 0}, apart: erases47},
	{name: "leaving by 1047 erases the alternate screen", tier: Tier1, in: "\x1b[?1047ha\x1b[?1047l\x1b[?47hb",
		screen: []string{" b"}, cursor: [2]int{2, 0}},
	{name: "a full reset erases the alternate screen behind the main one", tier: Tier1, in: "\x1b[?47hab\x1b[?47l\x1bc\x1b[?47hc",
		screen: []string{"c"}, cursor: [2]int{1, 0}},
	{name: "1047 erases nothing as it is set again, or as it is reset with the main screen shown", tier: Tier1,
		in: "\x1b[?47ha\x1b[?47l\x1b[?1047l\x1b[?47hb\x1b[?1047hc", screen: []string{"abc"}, cursor: [2]int{3, 0}, apart: erases47},
	{name: "a resize cuts the alternate screen while the main one shows", tier: Tier1,
		in: "\x1b[?47h1234567漢\x1b[2;1H2\r\n3\r\n4\x1b[?47l", resize: [2]int{8, 3}, then: "\x1b[?47h\x1b[3;8HX",
		screen: []string{"1234567", "2", "3      X"}, cursor: [2]int{7, 2}, check: pairs(0, "........"), apart: erases47},
	{name: "the margins stay as the alternate screen comes and goes", tier: Tier1, in: "\x1b[2;3r\x1b[?1049h\x1b[3;1HA\nC",
		screen: []string{"", "A", " C"}, cursor: [2]int{2, 2}},
	{name: "the alternate screen shows with the cursor's shape as it is", tier: Tier1, in: "\x1b[?1049h\x1b[2 q\x1b[?1049l\x1b[6 q\x1b[?1049h",
		check: state(core.State{Cursor: 6}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},
	{name: "the shape asked for there goes with it", tier: Tier1, in: "\x1b[6 q\x1b[?1049h\x1b[5 q\x1b[2 q\x1b[?1049l",
		check: state(core.State{Cursor: 6}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},
	{name: "and with none asked for before there is none again", tier: Tier1, in: "\x1b[?47h\x1b[2 q\x1b[?47l",
		check: state(core.State{}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},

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
	{name: "a line inserted or deleted on the bottom margin's row erases it", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\x1b[1;3r\x1b[3;1H\x1b[M\x1b[1;2r\x1b[2;1H\x1b[LX",
		screen: []string{"1", "X", "", "4"}, cursor: [2]int{1, 1}},
	{name: "a reverse index above the top margin moves up a row", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[3;4r\x1b[2;1H\x1bMX",
		screen: []string{"X", "2", "3", "4"}, cursor: [2]int{1, 0}},
	{name: "rows a scroll between the margins moves are reported changed", tier: Tier1, in: "1\r\n2\r\n3\r\n4",
		screen: []string{"1", "2", "3", "4"}, cursor: [2]int{1, 3},
		check: damaged("\x1b[2;4r\x1b[2;1H\x1bM", "234", "\x1b[1;3r\x1b[3;1H\n", "123")},
	{name: "rows an edit of a rectangle, the columns or the whole screen changes are reported changed", tier: Tier1, in: filled,
		screen: []string{"abcdefghij", "klmnopqrst", "uvwxyzABCD", "EFGHIJKLMN"}, cursor: [2]int{9, 3},
		check: damaged("\x1b[88;2;2;3;4$x", "23", "\x1b[1;2;1;4$z", "1", "\x1b[1;1;2;2;1;3;5$v", "34", "\x1b[2;1;2;1;1$r", "2",
			"\x1b[2;3r\x1b[2;4H\x1b['}", "23", "\x1b['~", "23", sides+"\x1b[S", "23", "\x1b[T", "23", "\x1b#8", "1234",
			"\x1b[?47h", "1234", "\x1b[?47l", "1234", "\x1b[1\"qa\x1b[\"q", "1", "\x1b[2H\x1b[?K", "2")},
	{name: "a row a scroll brings in is erased whole and does not wrap", tier: Tier1, cols: 4, rows: 2,
		in: strings.Repeat("abcdefgh", 7) + "\r\n", screen: []string{"efgh"}, cursor: [2]int{0, 1},
		check: all(unwrapped(2), func(t *testing.T, k core.Core) {
			if w := k.Wraps(nil, -1, 1); w[0] != 1 {
				t.Errorf("history's newest line wraps %b, want it to", w)
			}
		})},

	// The side margins
	{name: "text wraps from the right margin to the left one, and past it from the screen's edge", tier: Tier1,
		in: sides + "\x1b[1;1Habcdefgh\x1b[3;9HABC", screen: []string{"abcdef", "  gh", "        AB", "  C"}, cursor: [2]int{3, 3},
		check: unwrapped(4), apart: noSides},
	{name: "a wide rune wraps where one column is left before the right margin", tier: Tier1, in: sides + "\x1b[1;5Ha漢b",
		screen: []string{"    a", "  漢b"}, cursor: [2]int{5, 1}, check: pairs(1, "..ws."), apart: noSides},
	{name: "with wrapping off the right margin's column is written over, and a wide rune that does not fit dropped", tier: Tier1,
		in:     sides + "\x1b[?7l\x1b[1;3Habcdef\x1b[2;9Hxyz\x1b[3;6H漢",
		screen: []string{"  abcf", "        xz"}, cursor: [2]int{5, 2}, apart: noSides},
	{name: "a repeat wraps between the side margins", tier: Tier1, in: sides + "\x1b[1;3Ha\x1b[5b",
		screen: []string{"  aaaa", "  aa"}, cursor: [2]int{4, 1}, apart: noSides},
	{name: "side margins are taken while mode 69 is on, and leave with it", tier: Tier1,
		in:     "ab\x1b[3;6s\x1b[4;4H\x1b[uX" + sides + "\x1b[2;8H\x1b[?69labcd",
		screen: []string{"abX", "       abc", "d"}, cursor: [2]int{1, 2}, apart: noSides},
	{name: "side margins take the cursor home, the margins' in origin mode", tier: Tier1,
		in: "\x1b[3;3H" + sides + "X\x1b[2;3r\x1b[?6h\x1b[2;2H\x1b[4;7sY", screen: []string{"X", "   Y"}, cursor: [2]int{4, 1},
		apart: noSides},
	{name: "side margins past the screen end at its edge, and those of one column or none change nothing", tier: Tier1,
		in:     "\x1b[?69h\x1b[3;99s\x1b[1;9Habc\x1b[3;8H\x1b[5;5sA\x1b[6;4sB\rC",
		screen: []string{"        ab", "  c", "  C    AB"}, cursor: [2]int{3, 2}, apart: noSides},
	{name: "DECSLRM with no parameter sets the side margins to the screen's edges", tier: Tier1, in: sides + "\x1b[s\x1b[1;5Habcdefgh",
		screen: []string{"    abcdef", "gh"}, cursor: [2]int{2, 1}, apart: noSides},
	{name: "a soft reset and a full one take the side margins off, and CSI s saves the cursor again", tier: Tier1,
		in:     sides + "\x1bc\x1b[1;9Hab\x1b[sX\x1b[uY" + sides + "\x1b[!p\x1b[3;9H\x1b[scde\x1b[uZ",
		screen: []string{"        ab", "Y", "        Zd", "e"}, cursor: [2]int{9, 2}, apart: noSides},
	{name: "a resize takes the side margins to the screen's edges, mode 69 staying on", tier: Tier1, in: sides, resize: [2]int{8, 4},
		then:   "\x1b[1;5Habcdefg\x1b[2;5s\x1b[3;5Hxy",
		screen: []string{"    abcd", "efg", "    x", " y"}, cursor: [2]int{2, 3}, apart: noSides},
	{name: "a wrap pending at the right margin goes with it as the screen is resized", tier: Tier1, in: sides + "\x1b[1;3Habcd\x1b[1;7Hef\x1b[1;6Hd",
		resize: [2]int{12, 4}, then: "X", screen: []string{"  abcXef"}, cursor: [2]int{6, 0}, apart: noSides},
	{name: "a wrap pending as mode 69 goes off still wraps, the row it leaves not full and so no line's part", tier: Tier1,
		in: sides + "\x1b[1;3Habcd\x1b[?69lX", screen: []string{"  abcd", "X"}, cursor: [2]int{1, 1}, check: unwrapped(1), apart: noSides},
	{name: "a line feed at the bottom margin scrolls the columns between the side margins, from between them alone", tier: Tier1,
		in:     filled + sides + "\x1b[4;3H\nX\x1b[4;1H\nY\x1b[4;7H\nZ",
		screen: []string{"abmnopghij", "klwxyzqrst", "uvGHIJABCD", "YFX   ZLMN"}, cursor: [2]int{7, 3},
		check: history(0), apart: noSides},
	{name: "a reverse index at the top margin scrolls the columns between the side margins, from between them alone", tier: Tier1,
		in:     filled + sides + "\x1b[1;6H\x1bMX\x1b[1;2H\x1bMY\x1b[1;7H\x1bMZ",
		screen: []string{"aY   XZhij", "klcdefqrst", "uvmnopABCD", "EFwxyzKLMN"}, cursor: [2]int{7, 0}, apart: noSides},
	{name: "the columns between the side margins scroll by counts", tier: Tier1, in: filled + sides + "\x1b[3S\x1b[2T",
		screen: []string{"ab    ghij", "kl    qrst", "uvGHIJABCD", "EF    KLMN"}, cursor: [2]int{0, 0}, check: history(0), apart: noSides},
	{name: "lines are inserted and deleted between the side margins, from between them alone", tier: Tier1,
		in:     filled + sides + "\x1b[2;4H\x1b[LX\x1b[1;5H\x1b[2MY\x1b[1;2H\x1b[L\x1b[1;7H\x1b[M",
		screen: []string{"abYnopghij", "klwxyzqrst", "uv    ABCD", "EF    KLMN"}, cursor: [2]int{6, 0}, apart: noSides},
	{name: "characters are inserted and deleted up to the right margin, from between the side margins alone", tier: Tier1,
		in:     filled + sides + "\x1b[1;4H\x1b[@\x1b[2;4H\x1b[2P\x1b[3;2H\x1b[@X\x1b[4;1H\x1b[P\x1b[4;9H\x1b[P\x1b[4;7H\x1b[PY",
		screen: []string{"abc deghij", "klmp  qrst", "uXwxyzABCD", "EFGHIJYLMN"}, cursor: [2]int{7, 3}, apart: noSides},
	{name: "insert mode moves text up to the right margin, from between the side margins alone", tier: Tier1,
		in:     filled + sides + "\x1b[4h\x1b[2;3HXY\x1b[3;1HZ\x1b[3;8HW",
		screen: []string{"abcdefghij", "klXYmnqrst", "ZvwxyzAWCD", "EFGHIJKLMN"}, cursor: [2]int{8, 2}, apart: noSides},
	{name: "cells taken out from inside one pair to inside another leave no half of either", tier: Tier1,
		in: "漢\x1b[1m字\x1b[mb\x1b[1;2H\x1b[2P", screen: []string{"  b"}, cursor: [2]int{1, 0}, check: pairs(0, "..."),
		apart: "tmux leaves the halves an edit splits"},
	{name: "a pair copied to a row is erased whole as half of it is written over", tier: Tier1,
		in: "漢字\x1b[1;1;1;2;1;2;3;1$v\x1b[2;4Hx", screen: []string{"漢字", "   x"}, cursor: [2]int{4, 1}, apart: "tmux takes no DECCRA"},
	{name: "text that insert mode takes over the left margin moves the rest by what comes past that", tier: Tier1,
		in:     filled + sides + "\x1b[4h\x1b[2;1HVWXY",
		screen: []string{"abcdefghij", "VWXYmnqrst", "uvwxyzABCD", "EFGHIJKLMN"}, cursor: [2]int{4, 1}, apart: noSides},
	{name: "a pair a side margin cuts is erased as the columns between them move", tier: Tier1, cols: 10, rows: 5,
		in:     strings.Repeat("a漢字仮名b\r\n", 4) + "a漢字仮名b" + sides + "\x1b[5;4H\x1b[@\x1b[1;3H\x1b[M\x1b[P",
		screen: []string{"a 字   名b", "a  字  名b", "a  字  名b", "a   字 名b", "a      名b"}, cursor: [2]int{2, 0},
		check: all(pairs(0, "..ws...ws."), pairs(3, "....ws.ws.")),
		apart: noSides},
	{name: "a move right or left stops at the side margin it is past or between", tier: Tier1,
		in:     sides + "\x1b[1;4H\x1b[99CA\x1b[2;8H\x1b[99CB\x1b[3;5H\x1b[99DC\x1b[4;2H\x1b[99DD",
		screen: []string{"     A", "         B", "  C", "D"}, cursor: [2]int{1, 3}, apart: noSides},
	{name: "rows whose columns a scroll moves between the side margins no longer wrap", tier: Tier1, cols: 8, rows: 3,
		in: "abcdefghijklmnopq" + sides + "\x1b[S", screen: []string{"abklmngh", "ij    op", "q"}, cursor: [2]int{0, 0},
		check: unwrapped(3), apart: noSides},
	{name: "a wide rune that fills its row leaves the cursor on it, and the next rune wraps", tier: Tier1, in: "abcdefgh漢",
		screen: []string{"abcdefgh漢"}, cursor: [2]int{9, 0}, check: damaged("x", "2")},
	{name: "a pair the right margin cuts is erased as cells move beside it", tier: Tier1,
		in:     "abc漢字e\r\nabc漢字e" + sides + "\x1b[1;3H\x1b[2@\x1b[2;3H\x1b[P",
		screen: []string{"ab  c  e", "ab漢   e"}, cursor: [2]int{2, 1},
		check: all(pairs(0, "........"), pairs(1, "..ws....")), apart: noSides},
	{name: "a carriage return goes to the left margin, or from left of it to the first column", tier: Tier1,
		in: sides + "\x1b[1;5H\rA\x1b[2;2H\rB\x1b[3;9H\rC\x1b[4;3H\rD", screen: []string{"  A", "B", "  C", "  D"}, cursor: [2]int{3, 3}, apart: noSides},
	{name: "a backspace stops at the left margin, or from left of it at the first column", tier: Tier1,
		in: sides + "\x1b[1;3H\bA\x1b[2;2H\b\bB", screen: []string{"  A", "B"}, cursor: [2]int{1, 1}, apart: noSides},
	{name: "a tab stops at the right margin, and a back tab at the left one in origin mode", tier: Tier1,
		in:     sides + "\tA\x1b[2;5H\x1b[ZB\x1b[?6h\x1b[3;3H\x1b[ZC",
		screen: []string{"     A", "B", "  C"}, cursor: [2]int{3, 2}, apart: noSides},
	{name: "origin mode counts columns from the left margin and keeps the cursor between the side margins", tier: Tier1,
		in:     sides + "\x1b[2;3r\x1b[?6h\x1b[2;2HA\x1b[99;99HB\x1b[1;1H\x1b[2GC\x1b[2d\x1b[6nD",
		screen: []string{"", "   C", "   ADB"}, cursor: [2]int{5, 2}, replies: "\x1b[2;3R", apart: noSides},

	// Moves by lines, columns and rows, DECALN, newline mode and whole columns
	{name: "a move by lines goes to the first column, no further than the margin ahead", tier: Tier1,
		in:     "\x1b[2;3r\x1b[1;5H\x1b[EA\x1b[2;4H\x1b[9EB\x1b[4;4H\x1b[9FC\x1b[2;7H\x1b[9FD",
		screen: []string{"", "D", "B"}, cursor: [2]int{1, 1}},
	{name: "a column is set by HPA", tier: Tier1, in: "\x1b[2;1H\x1b[3`A\x1b[99`B\x1b[`C", screen: []string{"", "C A      B"},
		cursor: [2]int{1, 1}},
	{name: "a column or a row moved by stops at the screen's edge, not at a margin", tier: Tier1,
		in:     "\x1b[2;3r\x1b[2;3HA\x1b[2aB\x1b[eC\x1b[99aD\x1b[99eE",
		screen: []string{"", "  A  B", "      C  D", "         E"}, cursor: [2]int{9, 3}, apart: "tmux takes no HPR and no VPR"},
	{name: "a column or a row moved by in origin mode stops at the margins", tier: Tier1,
		in:     sides + "\x1b[2;3r\x1b[?6h\x1b[aA\x1b[99aB\x1b[99eC\x1b[HD\x1b[eE",
		screen: []string{"", "  DA B", "   E C"}, cursor: [2]int{4, 2}, apart: noSides},
	{name: "a tab goes on by a count of stops", tier: Tier1, cols: 30, rows: 2, in: "a\x1b[2IB\x1b[IC\x1b[9ID",
		screen: []string{"a               B       C    D"}, cursor: [2]int{29, 0}, apart: "tmux takes no CHT"},
	{name: "DECALN fills the screen with E in the terminal's own colors, and takes the margins, origin mode and the attributes off",
		tier: Tier1, in: sides + "\x1b[2;3r\x1b[?6h\x1b[1;31m\x1b[3;3H\x1b#8X\x1b[2;9Habc\x1b[4;1H\nY\x1b[2;4rZ",
		screen: []string{"ZEEEEEEEab", "cEEEEEEEEE", "EEEEEEEEEE", "Y"}, cursor: [2]int{1, 0},
		check: all(cell(0, 1, core.Cell{Rune: 'c', Fg: color.RGB{R: 1}, Attrs: terminal.AttrFg256 | terminal.AttrBgDefault}),
			cell(1, 1, core.Cell{Rune: 'E', Attrs: own}), history(1, "XEEEEEEEEE")), apart: noSides},
	{name: "in newline mode a line feed, a vertical tab and a form feed return the carriage, and IND does not", tier: Tier1, cols: 10, rows: 6,
		in:     "ab\x1b[20hc\nd\x0be\x0cf\x1bDg\x1b[20lh\ni",
		screen: []string{"abc", "d", "e", "f", " gh", "   i"}, cursor: [2]int{4, 5}, apart: "tmux takes no newline mode"},
	{name: "a reset, a full one, takes newline mode off", tier: Tier1, in: "\x1b[20h\x1bcab\nc", screen: []string{"ab", "  c"},
		cursor: [2]int{3, 1}},
	{name: "columns are inserted and deleted in the rows between the margins, from between them alone", tier: Tier1,
		in:     filled + "\x1b[2;4r\x1b[2;4H\x1b[2'}X\x1b[4;1H\x1b['~\x1b[1;4H\x1b['}\x1b['~",
		screen: []string{"abcdefghij", "lmX nopqr", "vw  xyzAB", "FG  HIJKL"}, cursor: [2]int{3, 0}, apart: noColumns},
	{name: "columns are inserted and deleted between the side margins, from between them alone", tier: Tier1,
		in:     filled + sides + "\x1b[2;4H\x1b['}\x1b[2;8H\x1b['}\x1b[2;3H\x1b[2'~\x1b[2;2H\x1b['~",
		screen: []string{"abde  ghij", "klno  qrst", "uvxy  ABCD", "EFHI  KLMN"}, cursor: [2]int{1, 1}, apart: noSides},
	{name: "a back index at the left margin moves the columns right, and elsewhere the cursor left", tier: Tier1,
		in:     filled + sides + "\x1b[2;5H\x1b6X\x1b[2;3H\x1b6\x1b6Y\x1b[2;1H\x1b6Z",
		screen: []string{"ab  cdghij", "ZlY mXqrst", "uv  wxABCD", "EF  GHKLMN"}, cursor: [2]int{1, 1}, apart: noSides},
	{name: "a forward index at the right margin moves the columns left, and elsewhere the cursor right", tier: Tier1,
		in:     filled + sides + "\x1b[2;4H\x1b9X\x1b9Y\x1b[2;9H\x1b9\x1b9Z",
		screen: []string{"abdef ghij", "klnXpYqrsZ", "uvxyz ABCD", "EFHIJ KLMN"}, cursor: [2]int{9, 1}, apart: noSides},
	{name: "a back or a forward index at a side margin outside the rows between the margins moves nothing", tier: Tier1,
		in:     filled + "\x1b[2;3r\x1b[1;1H\x1b6X\x1b[4;10H\x1b9Y",
		screen: []string{"Xbcdefghij", "klmnopqrst", "uvwxyzABCD", "EFGHIJKLMY"}, cursor: [2]int{9, 3}, apart: noColumns},

	// Reverse wraparound
	{name: "in mode 45 a backspace goes back over the start of a row its line wrapped into", tier: Tier1,
		in: "\x1b[?45habcdefghijkl\b\b\bX\r\n\r\nmn\b\b\bY", screen: []string{"abcdefghiX", "kl", "Yn"}, cursor: [2]int{1, 2},
		apart: noReverse},
	{name: "a move left by a count goes back over each row its line wrapped into, and stops at the line's start", tier: Tier1,
		in: "abc\r\n\x1b[?45hdefghijklmnopqrstuvwxyz\x1b[17DX\x1b[99DY", screen: []string{"abc", "YefghiXklm", "nopqrstuvw", "xyz"},
		cursor: [2]int{1, 1}, apart: noReverse},
	{name: "a backspace in reverse wraparound spends itself on a wrap pending", tier: Tier1,
		in: "\x1b[?45habcdefghij\bX\x1b[?45l\x1b[?1045h\r\nabcdefghij\bY", screen: []string{"abcdefghiX", "abcdefghiY"},
		cursor: [2]int{9, 1}, apart: noReverse},
	{name: "in mode 1045 a backspace goes back to any row above, and from the top margin to the bottom one", tier: Tier1,
		in:     "\x1b[?1045h\x1b[2;1H\bA\x1b[2;3r\x1b[3;1H\bB\x1b[2;1H\bC\x1b[2;1H\x1b[45DD",
		screen: []string{"         A", "         B", "     D   C"}, cursor: [2]int{6, 2}, apart: noReverse},
	{name: "a move back that ends at the first column stays on its row in mode 1045", tier: Tier1,
		in: "\x1b[?1045h\x1b[2;3H\x1b[2D", cursor: [2]int{0, 1}},
	{name: "a reverse wraparound goes to the right margin", tier: Tier1,
		in:     sides + "\x1b[?1045h\x1b[3;3H\bX\x1b[4;1H\bY\x1b[1;3H\x1b[7DZ",
		screen: []string{"", "     X", "   Z Y"}, cursor: [2]int{4, 2}, apart: noSides},
	{name: "with wrapping off, or once a reset takes its modes off, no backspace wraps back", tier: Tier1, cols: 10, rows: 6,
		in:     "\x1b[?45;1045h\x1b[?7l\x1b[2;1H\bA\x1b[!p\x1b[4;1H\bB\x1b[?45;1045h\x1b[?45;1045l\x1b[6;1H\bC",
		screen: []string{"", "A", "", "B", "", "C"}, cursor: [2]int{1, 5}},

	// Rectangular areas
	{name: "a rectangle is filled with a rune in the pen's style, from the edges where none is named", tier: Tier1,
		in:     filled + "\x1b[1;31m\x1b[88;2;3;3;5$x\x1b[0m\x1b[46;4;9$x\x1b[43;;;1;1$x",
		screen: []string{"+bcdefghij", "klXXXpqrst", "uvXXXzABCD", "EFGHIJKL.."}, cursor: [2]int{9, 3},
		check: cell(2, 1, core.Cell{Rune: 'X', Fg: color.RGB{R: 1}, Attrs: bold | terminal.AttrFg256 | terminal.AttrBgDefault}), apart: noAreas},
	{name: "a rectangle is filled with a space where no rune is named, and by a control, or a rune of two columns or none, not at all",
		tier: Tier1, in: "abcd\x1b[;1;2;1;3$x\x1b[7;1;1;1;1$x\x1b[128;1;1;1;1$x\x1b[28450;1;1;1;1$x\x1b[769;1;1;1;1$x\x1b[55296;1;1;1;1$x",
		screen: []string{"a  d"}, cursor: [2]int{4, 0}, check: cell(1, 0, core.Cell{Rune: ' ', Attrs: own}), apart: noAreas},
	{name: "a rectangle is filled by the character set in force", tier: Tier1, in: "\x1b(0\x1b[113;1;1;1;3$x\x1b[233;2;1;2;1$x\x1b[160;2;2;2;2$x\x1b[126;2;3;2;3$x",
		screen: []string{"───", "é\u00a0·"}, cursor: [2]int{0, 0}, apart: noAreas},
	{name: "a rectangle is erased, and a row to its end no longer wraps", tier: Tier1,
		in:     "abcdefghijk\x1b[1;3;1;5$z\x1b[2;1;2;1$z\x1b[41m\x1b[3;9$z",
		screen: []string{"ab   fghij"}, cursor: [2]int{1, 1},
		check: all(cell(9, 3, core.Cell{Bg: color.RGB{R: 1}, Attrs: terminal.AttrFgDefault | terminal.AttrBg256}), func(t *testing.T, k core.Core) {
			before := k.Wraps(nil, 0, 1)[0]
			if k.Feed([]byte("\x1b[1;9$z")); before != 1 || k.Wraps(nil, 0, 1)[0] != 0 {
				t.Errorf("the row wraps %b before its end is erased and %b after, want 1 and 0", before, k.Wraps(nil, 0, 1)[0])
			}
		}), apart: noAreas},
	{name: "a row a rectangle or a selective erase takes whole ends the wrap of the row above, and one left a protected cell does not", tier: Tier1, cols: 4, rows: 8,
		in:     "abcdef\r\nabcdef\r\nabcde\x1b[1\"qf\x1b[\"q\r\nabcdef\x1b[2;1;2;4$z\x1b[4;1H\x1b[?2K\x1b[6;1H\x1b[?2K\x1b[8;1;8;3$z",
		screen: []string{"abcd", "", "abcd", "", "abcd", " f", "abcd"}, cursor: [2]int{0, 5}, check: func(t *testing.T, k core.Core) {
			if w := k.Wraps(nil, 0, 8); w[0] != 1<<4|1<<6 {
				t.Errorf("rows that wrap are %b, want the fifth and the seventh", w)
			}
		}, apart: noAreas},
	{name: "a rectangle past the screen is its last row or column, and one that ends before it starts none", tier: Tier1,
		in:     filled + "\x1b[88;99;99$x\x1b[89;2;9;99;99$x\x1b[90;3;3;2;5$x\x1b[90;1;5;2;4$x\x1b[3;3;2;5;;1;1$v\x1b[1;5;2;4;;1;1$v",
		screen: []string{"abcdefghij", "klmnopqrYY", "uvwxyzABYY", "EFGHIJKLYY"}, cursor: [2]int{9, 3}, apart: noAreas},
	{name: "a rectangle lies between the margins in origin mode, counted from them, and anywhere out of it", tier: Tier1,
		in:     filled + sides + "\x1b[2;3r\x1b[88;1;2;1;8$x\x1b[?6h\x1b[43$x\x1b[46;2;2;9;3$x",
		screen: []string{"aXXXXXXXij", "kl++++qrst", "uv+..+ABCD", "EFGHIJKLMN"}, cursor: [2]int{2, 1}, apart: noSides},
	{name: "a rectangle is copied over itself, whichever way", tier: Tier1,
		in:     filled + "\x1b[1;1;3;4;1;2;2;1$v\x1b[2;6;4;9;1;1;7$v\x1b[4;1;4;4;1;4;2$v",
		screen: []string{"abcdefpqrs", "kabcdpzABC", "uklmnzJKLM", "EEuvwJKLMN"}, cursor: [2]int{9, 3}, apart: noAreas},
	{name: "a rectangle copied past the edge is cut there, and at the margins in origin mode", tier: Tier1,
		in:     filled + "\x1b[1;1;2;3;;4;9$v" + sides + "\x1b[2;3r\x1b[?6h\x1b[1;1;2;2;1;2;4$v",
		screen: []string{"abcdefghij", "klmnopqrst", "uvwxymABCD", "EFGHIJKLab"}, cursor: [2]int{2, 1}, apart: noSides},
	{name: "a rectangle's edge that cuts a pair erases what is left of it", tier: Tier1,
		in:     strings.Repeat("a漢字仮名b\r\n", 3) + "a漢字仮名b\x1b[88;1;3;1;4$x\x1b[2;3;2;6$z\x1b[3;3;3;6;1;4;5$v",
		screen: []string{"a XX 仮名b", "a      名b", "a漢字仮名b", "a漢  字  b"}, cursor: [2]int{9, 3},
		check: all(pairs(0, ".....wsws."), pairs(1, ".......ws."), pairs(3, ".ws..ws...")), apart: noAreas},
	{name: "a pair copied over halves of others erases them, its own cells no part of theirs", tier: Tier1,
		in: "漢字仮\r\na漢b\x1b[2;3;2;3;1;1;2$v\x1b[1;4;1;4;1;1;5$v\x1b[2;2;2;3;1;1;4$v", screen: []string{"   漢", "a漢b"},
		cursor: [2]int{4, 1}, check: pairs(0, "...ws."), apart: noAreas},
	{name: "attributes are changed in the text from a rectangle's first cell to its last, its erased cells left", tier: Tier1,
		in:     "a\x1b[4:3mbc\x1b[0m\r\nd\x1b[1;2;2;4;1;3;7$r\x1b[1;3;1;3;22;4$r\x1b[1;2;1;2;24$r",
		screen: []string{"abc", "d"}, cursor: [2]int{1, 1},
		check: all(cell(0, 0, core.Cell{Rune: 'a', Attrs: own}), cell(1, 0, core.Cell{Rune: 'b', Attrs: own | bold | rev}),
			cell(2, 0, core.Cell{Rune: 'c', Attrs: own | rev | terminal.AttrUnderlineCurly}), cell(3, 0, core.Cell{Attrs: own}),
			cell(0, 1, core.Cell{Rune: 'd', Attrs: own | bold | rev}), cell(1, 1, core.Cell{Attrs: own})), apart: noAreas},
	{name: "by DECSACE attributes are changed in the rectangle alone, its erased cells turned to spaces, until a soft reset", tier: Tier1,
		in:     "abc\r\nd\x1b[2*x\x1b[1;2;2;2;5$r\x1b[!p\x1b[3;1;4;1;7$r",
		screen: []string{"abc", "d"}, cursor: [2]int{1, 1},
		check: all(cell(1, 0, core.Cell{Rune: 'b', Attrs: own | blink}), cell(2, 0, core.Cell{Rune: 'c', Attrs: own}),
			cell(0, 1, core.Cell{Rune: 'd', Attrs: own}), cell(1, 1, core.Cell{Rune: ' ', Attrs: own | blink}),
			cell(0, 2, core.Cell{Attrs: own})), apart: noAreas},
	{name: "every attribute a rectangle takes is reversed by 0, and changed in a pair that starts before its edge", tier: Tier1,
		in:     "\x1b[1;4;5;7ma\x1b[0;3mb\x1b[0m漢c\x1b[2*x\x1b[1;1;1;2;0$t\x1b[1;4;1;5;1$r",
		screen: []string{"ab漢c"}, cursor: [2]int{5, 0},
		check: all(cell(0, 0, core.Cell{Rune: 'a', Attrs: own}), cell(1, 0, core.Cell{Rune: 'b', Attrs: own | italic | bold | blink | rev | under}),
			cell(2, 0, core.Cell{Rune: '漢', Attrs: own | bold | terminal.AttrWide}), cell(3, 0, core.Cell{Attrs: own | bold | terminal.AttrSpacer}),
			cell(4, 0, core.Cell{Rune: 'c', Attrs: own | bold})), apart: noAreas},
	{name: "attributes are reversed in a rectangle, a pair's cells alike, and taken off by 0", tier: Tier1,
		in:     "\x1b[1;3ma\x1b[0m漢\x1b[4:3mb\x1b[0;3;5mc\x1b[2*x\x1b[1;1;1;2;1;7$t\x1b[1;4;1;4;0$t\x1b[1;5;1;5;0$r",
		screen: []string{"a漢bc"}, cursor: [2]int{5, 0},
		check: all(cell(0, 0, core.Cell{Rune: 'a', Attrs: own | italic | rev}), cell(1, 0, core.Cell{Rune: '漢', Attrs: own | bold | rev | terminal.AttrWide}),
			cell(2, 0, core.Cell{Attrs: own | bold | rev | terminal.AttrSpacer}), cell(3, 0, core.Cell{Rune: 'b', Attrs: own | bold | rev | blink}),
			cell(4, 0, core.Cell{Rune: 'c', Attrs: own | italic})), apart: noAreas},

	// Protection
	{name: "a selective erase passes over cells DECSCA protects, and any other erase takes them", tier: Tier1,
		in: "a\x1b[1\"qbc\x1b[2\"qd\r\n\x1b[1\"qe\x1b[\"qf\r\n\x1b[1\"qg\x1b[0\"qh\x1b[1;4H\x1b[?1K\x1b[2;1H\x1b[?0Ki\x1b[2;1H\x1b[?J" +
			"\x1b[4;1H\x1b[1\"qj\x1b[4;1H\x1b[J\x1b[4;2Hk\x1b[4;2H\x1b[K\x1b[4;3Hl\x1b[4;3H\x1b[X",
		screen: []string{" bc", "", "g"}, cursor: [2]int{2, 3}, apart: noGuard},
	{name: "a selective erase of the screen or a row leaves what is protected", tier: Tier1,
		in: "ab\x1b[1\"qcd\x1b[\"qef\r\nab\x1b[1\"qcd\x1b[\"qef\r\nab\x1b[1\"qcd\x1b[\"qef\x1b[?2K\x1b[2;1H\x1b[?1J" +
			"\x1b[4;1H\x1b[1\"qxy\x1b[4;2H\x1b[?2J",
		screen: []string{"  cd", "  cd", "  cd", "xy"}, cursor: [2]int{1, 3}, apart: noGuard},
	{name: "a selective erase of a rectangle leaves what DECSCA protects and takes what SPA does, and DECERA takes both", tier: Tier1,
		in: "ab\x1b[1\"qcd\x1b[\"qef\x1b[1;2;1;5${\r\na\x1b[1\"qb\x1b[\"qc\x1b[2;1;2;2$z" +
			"\r\na\x1bVb\x1bWc\x1b[3;1;3;2${\r\na\x1bVb\x1bWc\x1b[4;1;4;2$z",
		screen: []string{"a cd f", "  c", "  c", "  c"}, cursor: [2]int{3, 3}, apart: noGuard},
	{name: "a row erased to its end no longer wraps, though its last cell is protected", tier: Tier1,
		in:     "abcdefghi\x1b[1\"qj\x1b[\"qk\x1b[1;1H\x1b[?K",
		screen: []string{"         j", "k"}, cursor: [2]int{0, 0}, check: unwrapped(1), apart: noGuard},
	{name: "cells SPA protects are passed over by ED, EL and ECH, until DECSCA protects others", tier: Tier1,
		in:     "a\x1bVb\x1b[2K\x1bWc\x1b[1;1H\x1b[9X\x1b[2J\x1b[2;1H\x1bVd\x1bWe\x1b[1J\x1b[3;1Hf\x1b[0\"q\x1b[2;1H\x1b[K",
		screen: []string{" b", "", "f"}, cursor: [2]int{0, 1}, apart: noGuard},
	{name: "a soft reset ends SPA's hold on ED", tier: Tier1, in: "\x1bVa\x1bW\x1b[!p\x1b[2J", cursor: [2]int{1, 0}, apart: noGuard},
	{name: "a cell keeps its protection as it moves, and loses it as it is written over", tier: Tier1,
		in:     "\x1b[1\"qab\x1b[0\"qc\x1b[1;1H\x1b[@\x1b[L\x1b[2;3Hx\x1b[2;2;2;2;;3;1$v\x1b[?2J",
		screen: []string{"", " a", "a"}, cursor: [2]int{3, 1}, apart: noGuard},
	{name: "the cursor's save keeps protection, SGR 0 leaves it on and a soft reset takes it off", tier: Tier1,
		in:     "\x1b[1\"q\x1b7\x1b[\"q\x1b8\x1b[0ma\x1b[!pb\x1b[\"q\x1b[?2J",
		screen: []string{"a"}, cursor: [2]int{2, 0}, apart: noGuard},
	{name: "a cell protected holds no extra, and a pair is protected whole", tier: Tier1, in: "a\x1b[1\"q漢\x1b[\"qb\x1b[1;3H\x1b[?K\x1b[?1K",
		screen: []string{" 漢"}, cursor: [2]int{2, 0}, check: func(t *testing.T, k core.Core) {
			if e := extras(k, 0); e[1] != (core.Extra{}) || e[2] != (core.Extra{}) {
				t.Errorf("a protected pair holds the extras %+v, want none", e[1:3])
			}
		}, apart: noGuard},

	// Resets and a resize
	{name: "a soft reset sets the modes and the pen as a core starts and keeps the screen", tier: Tier1,
		in:     "abc\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?25l\x1b[?1h\x1b=\x1b(0\x1b[3;3H\x1b7\x1b[!p\x1b8q\x1b[3;9Hxyz",
		screen: []string{"qbc", "", "        xy", "z"}, cursor: [2]int{1, 3},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), state(core.State{Modes: core.ModeCursorVisible}, modes)),
		apart: "tmux takes no soft reset"},
	{name: "a soft reset leaves the screen reversed", tier: Tier1, in: "\x1b[?5;1h\x1b[!p",
		check: state(core.State{Modes: core.ModeCursorVisible | core.ModeReverseScreen}, modes)},
	{name: "a soft reset takes the margins to the screen's edges", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[!p\x1b[4;1H\nX",
		screen: []string{"2", "3", "4", "X"}, cursor: [2]int{1, 3}, check: history(1, "1"), apart: "tmux takes no soft reset"},
	{name: "a full reset erases the screen and sets every mode as a core starts, history kept", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\r\n5\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?5;1000h\x1b[>1u\x1b[5 q\x1b(0\x1b[3g\x1b[?1049h\x1bcq\ta",
		screen: []string{"q       a"}, cursor: [2]int{9, 0},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), history(1, "1"), state(core.State{Modes: core.ModeCursorVisible},
			func(s *core.State) { *s = core.State{Modes: s.Modes, Keys: s.Keys, Cursor: s.Cursor} }))},
	{name: "a full reset leaves the alternate screen and wraps again", tier: Tier1,
		in: "\x1b[?7l\x1b[?1049h\x1bc0123456789X\r\n\r\n\r\n\r\n", cursor: [2]int{0, 3}, check: history(2, "X", "0123456789")},
	{name: "a full reset forgets the rune a repeat repeats", tier: Tier1, in: "a\x1bc\x1b[2bX", screen: []string{"X"},
		cursor: [2]int{1, 0}},
	{name: "a shorter screen keeps the cursor's row, the rows above it going to history", tier: Tier1, cols: 4, rows: 4,
		in: "1\r\n2\r\n3\r\n4\x1b[3;1H", resize: [2]int{4, 2}, screen: []string{"2", "3"}, cursor: [2]int{0, 1}, check: history(1, "1")},
	{name: "a resize of the height alone keeps a wrap pending", tier: Tier1, in: "1\r\n2\r\n3\r\nabcdefghij", resize: [2]int{10, 2},
		then: "X", screen: []string{"abcdefghij", "X"}, cursor: [2]int{1, 1}},
	{name: "behind the alternate screen a resize keeps the row of the cursor leaving puts back, those above going to history",
		tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[?1049halt", resize: [2]int{10, 2}, then: "\x1b[?1049lX", screen: []string{"3", "4X"},
		cursor: [2]int{2, 1}, check: history(2, "2", "1")},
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
}
