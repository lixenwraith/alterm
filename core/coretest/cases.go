package coretest

import (
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// kase is a program's bytes and what they leave on a screen of cols by rows, 10
// by 4 where none is named, resized to resize where it names a size, fed then,
// and where undone resized back: the rows' text, the cursor's column and row, the
// answers, and whatever else check reads. Its core is told of colors and of what the
// program may, where it names either. apart says why another terminal is not expected
// to show the same.
type kase struct {
	name       string
	tier       Tier
	cols, rows int
	colors     []uint32
	may        uint8
	in         string
	resize     [2]int
	then       string
	undone     bool
	screen     []string
	cursor     [2]int
	replies    string
	check      func(t *testing.T, k core.Core)
	apart      string
}

// styles checks cells along the top row from column 0 on against want, as shows
// compares them
func styles(want ...core.Cell) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for x, w := range want {
			if got := at(k, x, 0); !shows(got, w) {
				t.Errorf("the cell at %d, 0 is %+v, want %+v", x, got, w)
			}
		}
	}
}

// state checks the core's state once ok has cleared the fields it does not mean
func state(want core.State, only func(*core.State)) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		got := k.State()
		only(&got)
		if got != want {
			t.Errorf("the state is %+v, want %+v", got, want)
		}
	}
}

// modes keeps a state's modes alone, and scrollback what history holds
func modes(s *core.State)      { *s = core.State{Modes: s.Modes} }
func scrollback(s *core.State) { *s = core.State{History: s.History, Lines: s.Lines} }

// history checks the lines history holds, newest first, and the lines the
// screen scrolled by
func history(scrolled int, newest ...string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		st := k.State()
		if _, got := k.Damage(nil); got != scrolled {
			t.Errorf("the screen scrolled %d lines, want %d", got, scrolled)
		}
		if int(st.History) != len(newest) {
			t.Fatalf("history holds %d lines, want %d", st.History, len(newest))
		}
		for i, want := range newest {
			row := make([]core.Cell, st.Cols)
			k.Rows(row, -1-i, 1)
			if got := text(row, int(st.Cols), named(k)); !equalRows(got, []string{want}) {
				t.Errorf("history's line %d is %q, want %q", -1-i, got, want)
			}
		}
	}
}

const (
	bold, dim, italic = terminal.AttrBold, terminal.AttrDim, terminal.AttrItalic
	under, blink, rev = terminal.AttrUnderline, terminal.AttrBlink, terminal.AttrReverse
	own               = terminal.AttrFgDefault | terminal.AttrBgDefault
	indexed           = terminal.AttrFg256 | terminal.AttrBg256
)

var cases = []kase{
	// Text and the controls that move it
	{name: "text", in: "ab", screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a carriage return and a line feed start the next row", in: "ab\r\ncd",
		screen: []string{"ab", "cd"}, cursor: [2]int{2, 1}},
	{name: "a line feed keeps the column", in: "ab\ncd", screen: []string{"ab", "  cd"}, cursor: [2]int{4, 1}},
	{name: "a backspace moves left and erases nothing", in: "abc\b\bX", screen: []string{"aXc"}, cursor: [2]int{2, 0}},
	{name: "a tab moves to the next eighth column, the last at most", in: "a\tb\tc",
		screen: []string{"a       bc"}, cursor: [2]int{9, 0}},
	{name: "text past the last column wraps", cols: 4, rows: 3, in: "abcdef", screen: []string{"abcd", "ef"}, cursor: [2]int{2, 1},
		check: func(t *testing.T, k core.Core) {
			if w := k.Wraps(nil, 0, 3); w[0] != 1 {
				t.Errorf("rows that wrap are %b, want the first alone", w)
			}
		}},
	{name: "a full row holds the cursor in its last column", cols: 4, rows: 3, in: "abcd\rX",
		screen: []string{"Xbcd"}, cursor: [2]int{1, 0}},
	{name: "with wrapping off the last column is written over", cols: 4, rows: 3, in: "\x1b[?7labcdef",
		screen: []string{"abcf"}, cursor: [2]int{3, 0}},
	{name: "a line feed on the last row scrolls into history", cols: 4, rows: 3, in: "1\r\n2\r\n3\r\n4",
		screen: []string{"2", "3", "4"}, cursor: [2]int{1, 2}, check: history(1, "1")},
	{name: "history keeps its newest lines", cols: 4, rows: 3, in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n11\r\n12",
		screen: []string{"10", "11", "12"}, cursor: [2]int{2, 2}, check: history(9, "9", "8", "7", "6", "5", "4", "3", "2")},
	{name: "runes of any length take a cell each", in: "é€𝄞", screen: []string{"é€𝄞"}, cursor: [2]int{3, 0}},
	{name: "bytes that are no rune are U+FFFD", in: "a\xffb\xe2\x82c", screen: []string{"a\ufffdb\ufffdc"}, cursor: [2]int{5, 0},
		apart: "tmux draws nothing for them, where xterm draws U+FFFD"},
	{name: "a bell rings and draws nothing", in: "a\ab", screen: []string{"ab"}, cursor: [2]int{2, 0},
		check: state(core.State{Bells: 1}, func(s *core.State) { *s = core.State{Bells: s.Bells} })},

	// The cursor
	{name: "the cursor goes where it is put", in: "\x1b[2;3HX\x1b[HY", screen: []string{"Y", "  X"}, cursor: [2]int{1, 0}},
	{name: "the cursor moves by counts", in: "\x1b[2;2H\x1b[AU\x1b[2BD\x1b[3CR\x1b[5DL",
		screen: []string{" U", "", "  L   R"}, cursor: [2]int{3, 2}},
	{name: "a move stops at the screen's edge", in: "\x1b[99C\x1b[99BX",
		screen: []string{"", "", "", "         X"}, cursor: [2]int{9, 3}},
	{name: "a column and a row are set alone", in: "\x1b[5G\x1b[3dX", screen: []string{"", "", "    X"}, cursor: [2]int{5, 2}},

	// Erasing
	{name: "a row is erased from the cursor on", in: "abcdef\x1b[3D\x1b[K", screen: []string{"abc"}, cursor: [2]int{3, 0}},
	{name: "a row is erased up to the cursor", in: "abcdef\x1b[3D\x1b[1K", screen: []string{"    ef"}, cursor: [2]int{3, 0}},
	{name: "a row is erased whole", in: "abc\r\ndef\x1b[2K", screen: []string{"abc"}, cursor: [2]int{3, 1}},
	{name: "the screen is erased from the cursor on", in: "ab\r\ncd\r\nef\x1b[2;2H\x1b[J",
		screen: []string{"ab", "c"}, cursor: [2]int{1, 1}},
	{name: "the screen is erased up to the cursor", in: "ab\r\ncde\r\nef\x1b[2;2H\x1b[1J",
		screen: []string{"", "  e", "ef"}, cursor: [2]int{1, 1}},
	{name: "the screen is erased whole", in: "ab\r\ncd\x1b[2J", cursor: [2]int{2, 1}},
	{name: "an erased cell takes the background in force and the terminal's own foreground",
		in:     "\x1b[2;1H\x1b[41m\x1b[2J\x1b[H\x1b[31;48;2;1;2;3m\x1b[K\x1b[2;1H\x1b[49m\x1b[K",
		cursor: [2]int{0, 1}, check: func(t *testing.T, k core.Core) {
			for y, want := range []core.Cell{{Bg: color.RGB{R: 1, G: 2, B: 3}}, {Attrs: terminal.AttrBgDefault},
				{Bg: color.RGB{R: 1}, Attrs: terminal.AttrBg256}} {
				if got := at(k, 9, y); !shows(got, want) || got.Attrs&terminal.AttrFgColor != terminal.AttrFgDefault {
					t.Errorf("the cell at 9, %d is %+v, want %+v in the terminal's own foreground", y, got, want)
				}
			}
		}},

	// Styles and colors
	{name: "attributes come on and go off", in: "\x1b[1;2;3;4;5;7ma\x1b[22;23mb\x1b[24;25;27mc\x1b[1md\x1b[0me",
		screen: []string{"abcde"}, cursor: [2]int{5, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own | bold | dim | italic | under | blink | rev},
			core.Cell{Rune: 'b', Attrs: own | under | blink | rev}, core.Cell{Rune: 'c', Attrs: own},
			core.Cell{Rune: 'd', Attrs: own | bold}, core.Cell{Rune: 'e', Attrs: own})},
	{name: "a color is a palette index, RGB or the terminal's own",
		in:     "\x1b[31;44ma\x1b[91;104mb\x1b[38;5;200;48;5;17mc\x1b[38;2;1;2;3;48;2;4;5;6md\x1b[38:2::7:8:9me\x1b[38:5:3mf\x1b[39;49mg",
		screen: []string{"abcdefg"}, cursor: [2]int{7, 0},
		check: styles(core.Cell{Rune: 'a', Fg: color.RGB{R: 1}, Bg: color.RGB{R: 4}, Attrs: indexed},
			core.Cell{Rune: 'b', Fg: color.RGB{R: 9}, Bg: color.RGB{R: 12}, Attrs: indexed},
			core.Cell{Rune: 'c', Fg: color.RGB{R: 200}, Bg: color.RGB{R: 17}, Attrs: indexed},
			core.Cell{Rune: 'd', Fg: color.RGB{R: 1, G: 2, B: 3}, Bg: color.RGB{R: 4, G: 5, B: 6}},
			core.Cell{Rune: 'e', Fg: color.RGB{R: 7, G: 8, B: 9}, Bg: color.RGB{R: 4, G: 5, B: 6}},
			core.Cell{Rune: 'f', Fg: color.RGB{R: 3}, Bg: color.RGB{R: 4, G: 5, B: 6}, Attrs: terminal.AttrFg256},
			core.Cell{Rune: 'g', Attrs: own})},

	// Margins and scrolling
	{name: "a line feed at the bottom margin scrolls the rows between the margins",
		in: "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[3;1H\n", screen: []string{"1", "3", "", "4"}, cursor: [2]int{0, 2}, check: history(0)},
	{name: "a reverse index at the top margin scrolls them down", in: "1\r\n2\r\n3\r\n4\x1b[2;3r\x1b[2;1H\x1bM",
		screen: []string{"1", "", "2", "4"}, cursor: [2]int{0, 1}},
	{name: "margins from the top row send their lines to history", in: "1\r\n2\r\n3\r\n4\x1b[1;3r\x1b[3;1H\n",
		screen: []string{"2", "3", "", "4"}, cursor: [2]int{0, 2}, check: history(0, "1")},
	{name: "margins set anew are the whole screen", in: "\x1b[2;3r\x1b[r\x1b[4;1H\n\nx",
		screen: []string{"", "", "", "x"}, cursor: [2]int{1, 3}, check: history(2, "", "")},
	{name: "a row a scroll brings in is reported changed", in: "\x1b[99;1H\n", cursor: [2]int{0, 3}},
	{name: "a row changed and then scrolled is reported where it lies", in: "\x1b[99;1Hx\n",
		screen: []string{"", "", "x"}, cursor: [2]int{1, 3}},
	{name: "rows a margin scrolls up are reported changed", in: "\x1b[2;3r\x1b[3;1Hx\n", screen: []string{"", "x"}, cursor: [2]int{1, 2}},
	{name: "rows a margin scrolls down are reported changed", in: "\x1b[2;3r\x1b[2;1Hx\x1bM",
		screen: []string{"", "", "x"}, cursor: [2]int{1, 1}},
	{name: "the last character is repeated", in: "a\x1b[3b", screen: []string{"aaaa"}, cursor: [2]int{4, 0}},
	{name: "a repeat wraps as text does", cols: 4, rows: 3, in: "ab\x1b[4b", screen: []string{"abbb", "bb"}, cursor: [2]int{2, 1},
		apart: "tmux ends a repeat with its row, where xterm goes on"},

	// The alternate screen and the modes
	{name: "the alternate screen is blank", in: "main\x1b[?1049halt", screen: []string{"    alt"}, cursor: [2]int{7, 0},
		check: state(core.State{Modes: core.ModeCursorVisible | core.ModeAltScreen}, modes)},
	{name: "leaving it brings the main screen and its cursor back", in: "main\x1b[?1049h\x1b[3;3Halt\x1b[?1049l",
		screen: []string{"main"}, cursor: [2]int{4, 0}, check: state(core.State{Modes: core.ModeCursorVisible}, modes)},
	{name: "the alternate screen keeps no history", cols: 4, rows: 3, in: "\x1b[?1049h1\r\n2\r\n3\r\n4",
		screen: []string{"2", "3", "4"}, cursor: [2]int{1, 2}, check: history(0)},
	{name: "modes come on", in: "\x1b[?25l\x1b[?1;5;1000;1002;1003;1004;1006;2004;2026h\x1b=",
		check: state(core.State{Modes: core.ModeAppCursor | core.ModeAppKeypad | core.ModeBracketedPaste | core.ModeFocusReports |
			core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion | core.ModeMouseSGR | core.ModeSynchronized |
			core.ModeReverseScreen}, modes)},
	{name: "modes go off", in: "\x1b[?1;5;1000;2004;2026h\x1b=\x1b[?1;5;1000;2004;2026l\x1b>\x1b[?25l\x1b[?25h",
		check: state(core.State{Modes: core.ModeCursorVisible}, modes)},
	{name: "a reversed screen's cells are as they were written", in: "\x1b[31ma\x1b[m\x1b[?5hb\x1b[7mc", screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: styles(core.Cell{Rune: 'a', Fg: color.RGB{R: 1}, Attrs: terminal.AttrFg256 | terminal.AttrBgDefault},
			core.Cell{Rune: 'b', Attrs: own}, core.Cell{Rune: 'c', Attrs: own | rev})},
	{name: "the cursor's shape is the one asked for", in: "\x1b[5 q",
		check: state(core.State{Cursor: 5}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},
	{name: "a title is set by a string ended either way", in: "\x1b]0;one\a\x1b]2;two\x1b\\", check: func(t *testing.T, k core.Core) {
		if got, n := string(k.Title(nil)), k.State().Titles; got != "two" || n != 2 {
			t.Errorf("the title is %q, set %d times; want two, twice", got, n)
		}
	}},

	// Answers
	{name: "a status report says the terminal is well", in: "\x1b[5n", replies: "\x1b[0n"},
	{name: "a cursor report counts rows and columns from 1", in: "\x1b[3;5H\x1b[6n", cursor: [2]int{4, 2}, replies: "\x1b[3;5R"},
	{name: "device attributes name level 4 with selective erase, horizontal scrolling, color and rectangular editing", in: "\x1b[c\x1b[0c",
		replies: "\x1b[?64;6;21;22;28c\x1b[?64;6;21;22;28c",
		apart:   "each terminal names itself"},
	{name: "terminal's probe finds the repeat at column 3", in: "\x1b[1;1H \x1b[1b\x1b[6n", cursor: [2]int{2, 0}, replies: "\x1b[1;3R"},
	{name: "the key protocol's flags are pushed, set, asked for and popped", in: "\x1b[?u\x1b[>5u\x1b[?u\x1b[=2;2u\x1b[?u\x1b[<u\x1b[?u\x1b[<9u\x1b[?u",
		replies: "\x1b[?0u\x1b[?5u\x1b[?7u\x1b[?0u\x1b[?0u"},

	// Whatever else arrives
	{name: "a sequence no terminal acts on is read to its end and dropped",
		in:     "a\x1b[?9999hb\x1b[1;2;3zc\x1b_TBF\x1b\\d\x1bP1;2|544e\x1b\\e\x1b]52;q;?\af\x1b(Bg\x1b[>4;2mh\x1b[8li",
		screen: []string{"abcdefghi"}, cursor: [2]int{9, 0}},
	{name: "a control acts inside a sequence", in: "a\x1b[2\rCb", screen: []string{"a b"}, cursor: [2]int{3, 0}},
	{name: "CAN and SUB end a sequence where it stands", in: "a\x1b[2\x18Cb\x1b[2\x1aCd", screen: []string{"aCbCd"}, cursor: [2]int{5, 0}},
	{name: "an escape inside a sequence starts another", in: "a\x1b[2\x1b[Cb", screen: []string{"a b"}, cursor: [2]int{3, 0}},
	{name: "what terminal sends as it starts leaves a blank screen", in: "\x1b[?1049h\x1b[8l\x1b[?25l\x1b[?7l\x1b[0m\x1b[49m\x1b[2J\x1b[H",
		check: state(core.State{Modes: core.ModeAltScreen}, modes)},

	// Tier 1: what full-screen programs edit the screen with
	{name: "characters are inserted and deleted in the row", tier: Tier1, in: "abcdef\x1b[1;2H\x1b[2@\x1b[1;5H\x1b[P",
		screen: []string{"a  bdef"}, cursor: [2]int{4, 0}},
	{name: "characters are erased in place", tier: Tier1, in: "abcdef\x1b[1;2H\x1b[3X", screen: []string{"a   ef"}, cursor: [2]int{1, 0}},
	{name: "lines are inserted and deleted", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2;1H\x1b[L\x1b[3;1H\x1b[M",
		screen: []string{"1", "", "3"}, cursor: [2]int{0, 2}},
	{name: "the screen scrolls up and down by a count", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2S\x1b[T",
		screen: []string{"", "3", "4"}, cursor: [2]int{1, 3}},
	{name: "the cursor is saved and put back", tier: Tier1, in: "ab\x1b7\x1b[3;3Hcd\x1b8X",
		screen: []string{"abX", "", "  cd"}, cursor: [2]int{3, 0}},
	{name: "tab stops are cleared and set", tier: Tier1, in: "\x1b[3g\x1b[1;4H\x1bH\r\tX\tY",
		screen: []string{"   X     Y"}, cursor: [2]int{9, 0}},
	{name: "the special graphics set draws lines", tier: Tier1, in: "\x1b(0lqk\x1b(Bq", screen: []string{"┌─┐q"}, cursor: [2]int{4, 0},
		apart: "tmux's capture gives the bytes sent, not the lines drawn"},
	{name: "next line and index move down, at the last row scrolling", tier: Tier1, cols: 4, rows: 3, in: "ab\x1bEcd\x1bDe\x1bDf",
		screen: []string{"cd", "  e", "   f"}, cursor: [2]int{3, 2}, check: history(1, "ab")},
}
