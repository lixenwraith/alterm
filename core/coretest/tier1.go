package coretest

import (
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
)

// The first tier's cases past those of cases.go: the modes full-screen programs
// set, the cursor's save, the margins, the resets and a resize
func init() { cases = append(cases, tier1Cases...) }

// all is each check in turn
func all(checks ...func(*testing.T, core.Core)) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for _, c := range checks {
			c(t, k)
		}
	}
}

// replied checks the answers to the case's bytes
func replied(want string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got := string(k.Replies(nil)); got != want {
			t.Errorf("the answers are %q, want %q", got, want)
		}
	}
}

var tier1Cases = []kase{
	// Origin mode and the cursor's save
	{name: "origin mode counts rows from the top margin and keeps the cursor between the margins", tier: Tier1,
		in:     "\x1b[2;3r\x1b[?6h\x1b[HA\x1b[99;5HB\x1b[1;1H\x1b[AC\x1b[99BD\x1b[6n",
		screen: []string{"", "C", " D  B"}, cursor: [2]int{2, 2}, replies: "\x1b[2;3R"},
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
	{name: "the cursor's save keeps the character sets", tier: Tier1, in: "\x1b(0\x1b7\x1b(Bq\x1b8\x1b[Cq", screen: []string{"q─"},
		cursor: [2]int{2, 0}, apart: "tmux's capture gives a line-drawing rune as the byte sent"},
	{name: "a cursor never saved is put back at the top left with the pen a core starts with", tier: Tier1,
		in: "\x1b[3;3H\x1b[1m\x1b8X", screen: []string{"X"}, cursor: [2]int{1, 0}, check: styles(core.Cell{Rune: 'X', Attrs: own})},
	{name: "CSI s and CSI u save the cursor and put it back", tier: Tier1, in: "ab\x1b[s\x1b[3;3Hcd\x1b[uX",
		screen: []string{"abX", "", "  cd"}, cursor: [2]int{3, 0}},

	// Insert mode, the character sets and tab stops
	{name: "insert mode moves the rest of the row right and off its end", tier: Tier1, cols: 6, rows: 2,
		in: "abcdef\x1b[1;2H\x1b[4hXY\x1b[4lZ", screen: []string{"aXYZcd"}, cursor: [2]int{4, 0}},
	{name: "insert mode wraps at the row's end as text does", tier: Tier1, cols: 4, rows: 2, in: "abc\x1b[1;1H\x1b[4hXYZWV",
		screen: []string{"XYZW", "V"}, cursor: [2]int{1, 1}},
	{name: "SO and SI shift between G0 and G1, and the British set draws a pound sign", tier: Tier1,
		in: "\x1b)0a\x0eqx\x0fq\x1b(A#\x1b(B#", screen: []string{"a─│q£#"}, cursor: [2]int{6, 0},
		apart: "tmux's capture gives a line-drawing rune as the byte sent, and it has no British set"},
	{name: "a back tab goes to the stops before the cursor", tier: Tier1, in: "\x1b[1;10H\x1b[ZA\x1b[1;10H\x1b[2ZB",
		screen: []string{"B       A"}, cursor: [2]int{1, 0}},
	{name: "a tab stop is cleared where the cursor is", tier: Tier1, in: "\x1b[1;9H\x1b[g\r\tA",
		screen: []string{"         A"}, cursor: [2]int{9, 0}},

	// The alternate screens
	{name: "the alternate screens of 47 and 1047 leave the cursor where it was", tier: Tier1,
		in:     "main\x1b[?47h\x1b[2;1Ha\x1b[?47l\x1b[?1047h\x1b[3;3Hb\x1b[?1047lX",
		screen: []string{"main", "", "   X"}, cursor: [2]int{4, 2}},
	{name: "1048 saves the cursor and puts it back", tier: Tier1, in: "ab\x1b[?1048h\x1b[3;3Hcd\x1b[?1048lX",
		screen: []string{"abX", "", "  cd"}, cursor: [2]int{3, 0}, apart: "tmux takes no 1048"},
	{name: "leaving by 1049 puts the cursor back whichever screen shows", tier: Tier1,
		in: "main\x1b[?1049h\x1b[2;2Hx\x1b[?47l\x1b[?1049lY", screen: []string{"mainY"}, cursor: [2]int{5, 0}},

	// Lines in and out, and the margins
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
		screen: []string{"3", "4"}, cursor: [2]int{1, 3}, check: history(2, "2", "1")},
	{name: "the cursor stops at the margin it is past or between", tier: Tier1,
		in:     "\x1b[2;3r\x1b[4;1HA\x1b[5AB\x1b[1;1H\x1b[9BC",
		screen: []string{"", " B", "C", "A"}, cursor: [2]int{1, 2}},
	{name: "a bottom margin past the screen is its last row", tier: Tier1, in: "1\r\n2\r\n3\r\n4\x1b[2;99r\x1b[4;1H\nX",
		screen: []string{"1", "3", "4", "X"}, cursor: [2]int{1, 3}, check: history(0)},

	// Sequences no core takes
	{name: "a part of a parameter drops a sequence other than SGR", tier: Tier1, in: "a\x1b[2:3Cb",
		screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a sequence of more parameters than a core keeps is dropped", tier: Tier1,
		in: "a\x1b[" + strings.Repeat("1;", 40) + "2Cb", screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "an OSC ends at an escape that starts another sequence", tier: Tier1, in: "\x1b]2;one\x1b[Ca",
		screen: []string{" a"}, cursor: [2]int{2, 0}, check: func(t *testing.T, k core.Core) {
			if got, n := string(k.Title(nil)), k.State().Titles; got != "one" || n != 1 {
				t.Errorf("the title is %q, set %d times; want one, once", got, n)
			}
		}},

	// Resets and a resize
	{name: "a soft reset sets the modes and the pen as a core starts and keeps the screen", tier: Tier1,
		in:     "abc\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?25l\x1b(0\x1b[!p\x1b[Hq\x1b[3;9Hxyz",
		screen: []string{"qbc", "", "        xy", "z"}, cursor: [2]int{1, 3},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), state(core.State{Modes: core.ModeCursorVisible}, modes)),
		apart: "tmux takes no soft reset"},
	{name: "a full reset erases the screen and sets every mode as a core starts, history kept", tier: Tier1,
		in:     "1\r\n2\r\n3\r\n4\r\n5\x1b[2;3r\x1b[?6h\x1b[4h\x1b[?7l\x1b[1m\x1b[?1000h\x1b[>1u\x1b(0\x1b[3g\x1b[?1049h\x1bcq\ta",
		screen: []string{"q       a"}, cursor: [2]int{9, 0},
		check: all(styles(core.Cell{Rune: 'q', Attrs: own}), history(1, "1"),
			state(core.State{Modes: core.ModeCursorVisible}, func(s *core.State) { *s = core.State{Modes: s.Modes, Keys: s.Keys} }))},
	{name: "a resize keeps the cursor's row, the rows above it going to history", tier: Tier1, cols: 4, rows: 4,
		in: "1\r\n2\r\n3\r\n4\x1b[3;1H", screen: []string{"1", "2", "3", "4"}, cursor: [2]int{0, 2},
		check: func(t *testing.T, k core.Core) {
			for _, rows := range []int{2, 3} {
				k.Resize(4, rows)
				st := k.State()
				if got := screen(k); !equalRows(got, []string{"2", "3"}) || st.CursorX != 0 || st.CursorY != 1 || st.History != 1 {
					t.Errorf("at %d rows the screen is\n%s\nthe cursor at %d, %d and history %d lines; want 2 and 3, 0, 1 and 1",
						rows, show(got), st.CursorX, st.CursorY, st.History)
				}
			}
		}},
}
