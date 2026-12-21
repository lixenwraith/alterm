package coretest

import (
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// Tier 0's cases past those of cases.go: the styles terminal's cell gained, and
// the sequences and bytes a core takes or drops whole
func init() { cases = append(cases, tier0Cases...) }

// all is each check in turn
func all(checks ...func(*testing.T, core.Core)) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for _, c := range checks {
			c(t, k)
		}
	}
}

// titled checks the title and how many times one was set
func titled(want string, n uint32) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got, set := string(k.Title(nil)), k.State().Titles; got != want || set != n {
			t.Errorf("the title is %q, set %d times; want %q, %d", got, set, want, n)
		}
	}
}

const strike = terminal.AttrStrikethrough

var tier0Cases = []kase{
	// Styles
	{name: "strikethrough, a fast blink and an underline's shapes come on and go off", cols: 12, rows: 2,
		in:     "\x1b[9ma\x1b[29mb\x1b[4:2mc\x1b[4:3md\x1b[4:4me\x1b[4:5mf\x1b[21mg\x1b[4:0mh\x1b[4:1mi\x1b[24;6mj\x1b[25mk",
		screen: []string{"abcdefghijk"}, cursor: [2]int{11, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own | strike}, core.Cell{Rune: 'b', Attrs: own},
			core.Cell{Rune: 'c', Attrs: own | terminal.AttrUnderlineDouble}, core.Cell{Rune: 'd', Attrs: own | terminal.AttrUnderlineCurly},
			core.Cell{Rune: 'e', Attrs: own | terminal.AttrUnderlineDotted}, core.Cell{Rune: 'f', Attrs: own | terminal.AttrUnderlineDotted},
			core.Cell{Rune: 'g', Attrs: own | terminal.AttrUnderlineDouble}, core.Cell{Rune: 'h', Attrs: own},
			core.Cell{Rune: 'i', Attrs: own | under}, core.Cell{Rune: 'j', Attrs: own | blink}, core.Cell{Rune: 'k', Attrs: own})},
	{name: "an underline's color changes no cell's twelve bytes", in: "\x1b[58;2;1;2;3ma\x1b[58:5:9mb\x1b[58;5;7;1mc",
		screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own}, core.Cell{Rune: 'b', Attrs: own}, core.Cell{Rune: 'c', Attrs: own | bold})},
	{name: "a color past what SGR names is none", in: "\x1b[38;5;300ma\x1b[38;2;300;0;0mb\x1b[38;7mc",
		screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own}, core.Cell{Rune: 'b', Attrs: own}, core.Cell{Rune: 'c', Attrs: own})},

	// Bytes and sequences a core takes or drops whole
	{name: "a DEL is nothing", in: "abcdefg\x7fh\x7f", screen: []string{"abcdefgh"}, cursor: [2]int{8, 0}},
	{name: "bytes that make no rune are U+FFFD, one for each most that could start one", cols: 14, rows: 2,
		in: "\xed\xa0\x80a\xe0\x80\x80b\xf4\x90\x80\x80c", screen: []string{"\ufffd\ufffd\ufffda\ufffd\ufffd\ufffdb\ufffd\ufffd\ufffd\ufffdc"},
		cursor: [2]int{13, 0}, apart: "tmux draws nothing for them, where xterm draws U+FFFD"},
	{name: "a parameter of 0 is the default", in: "a\x1b[0Cb", screen: []string{"a b"}, cursor: [2]int{3, 0}},
	{name: "a parameter past any screen's size is a large one", in: "\x1b[4294967297CX", screen: []string{"         X"},
		cursor: [2]int{9, 0}, apart: "tmux drops a sequence whose parameter passes its limit"},
	{name: "a part of a parameter drops a sequence other than SGR", in: "a\x1b[2:3Cb", screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a sequence of more parameters than a core keeps is dropped", in: "a\x1b[" + strings.Repeat("1;", 40) + "2Cb",
		screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a private marker past a sequence's first byte, or a parameter past an intermediate, drops it",
		in: "a\x1b[1;?2Cb\x1b[1 ;2Cc\x1b[0;?25l\x1b[ 5q", screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: state(core.State{Modes: core.ModeCursorVisible}, func(s *core.State) { *s = core.State{Modes: s.Modes, Cursor: s.Cursor} })},
	{name: "a control inside a string no core reads is part of the string", in: "\x1bPab\ncd\x1b\\\x1b_e\rf\x1b\\x",
		screen: []string{"x"}, cursor: [2]int{1, 0}},
	{name: "CAN and SUB end an OSC with nothing set", in: "\x1b]2;one\x18\x1b]0;two\x1ax", screen: []string{"x"},
		cursor: [2]int{1, 0}, check: titled("", 0)},
	{name: "an OSC ends at an escape that starts another sequence", in: "\x1b]2;one\x1b[Ca", screen: []string{" a"},
		cursor: [2]int{2, 0}, check: titled("one", 1)},
	{name: "device attributes with a parameter other than 0 are no question", in: "\x1b[1c\x1b[0c", replies: "\x1b[?64;6;21;22;28c"},
	{name: "DECSCUSR with no number puts the cursor's shape back", in: "\x1b[5 q\x1b[ q",
		check: state(core.State{}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},
	{name: "a cursor's shape past those DECSCUSR numbers is none", in: "\x1b[6 q\x1b[9 q",
		check: state(core.State{Cursor: 6}, func(s *core.State) { *s = core.State{Cursor: s.Cursor} })},
	{name: "the key protocol's flags are pushed as deep as the stack goes and popped back to none",
		in:      "\x1b[>1u\x1b[>2u\x1b[>3u\x1b[?u\x1b[<3u\x1b[=7;1u\x1b[=2;3u\x1b[?u\x1b[>4u\x1b[<2u\x1b[?u",
		replies: "\x1b[?3u\x1b[?5u\x1b[?0u"},
}
