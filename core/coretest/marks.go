package coretest

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// signed is a shell's mark as Core.Mark finds it, and its kind
type signed struct {
	kind uint8
	core.Mark
}

// signs is every mark k has, found from the first row held on and, back, from the last one up
func signs(k core.Core, back bool) (all []signed) {
	for kind := core.MarkPrompt; kind <= core.MarkEnd; kind++ {
		all = append(all, signsOf(k, kind, back)...)
	}
	inOrder(all)
	return all
}

func inOrder(all []signed) {
	slices.SortFunc(all, func(a, b signed) int {
		return cmp.Or(cmp.Compare(a.Y, b.Y), cmp.Compare(a.X, b.X), cmp.Compare(a.kind, b.kind))
	})
}

// signsOf is signs of one kind
func signsOf(k core.Core, kind uint8, back bool) (all []signed) {
	st := k.State()
	y, x := -int(st.History), -1
	if back {
		y, x = int(st.Rows)-1, int(st.Cols)+1
	}
	for range core.MarkMost * int(st.History+st.Rows) {
		m, ok := k.Mark(kind, y, x, back)
		if !ok {
			break
		}
		all, y, x = append(all, signed{kind, m}), int(m.Y), int(m.X)
	}
	inOrder(all)
	return all
}

// String is a mark by OSC 133's letter, its row and its column, and a D's status
func (m signed) String() string {
	s := fmt.Sprintf("%c%d:%d", 'A'+m.kind-core.MarkPrompt, m.Y, m.X)
	if m.Status >= 0 {
		s += "=" + strconv.Itoa(int(m.Status))
	}
	return s
}

// numbered checks which command each of the marks that tell of one is of, 0 for a D that ended
// none, and which are found as ends of ones that failed
func numbered(want, failed string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		var got []string
		for _, m := range signs(k, false) {
			if m.kind >= core.MarkOutput {
				got = append(got, fmt.Sprintf("%v#%d", m, m.Command))
			}
		}
		if got, ends := strings.Join(got, " "), strings.Trim(fmt.Sprint(signsOf(k, core.MarkFailed, false)), "[]"); got != want || ends != failed {
			t.Errorf("the marks are of the commands %s, and the failed ones' ends %s; want %s and %s", got, ends, want, failed)
		}
	}
}

// marked checks the marks a core has, and command what a shell said of its commands: how many
// began, the status of the last and the last mark
func marked(want string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got := strings.Trim(fmt.Sprint(signs(k, false)), "[]"); got != want {
			t.Errorf("the marks are %s, want %s", got, want)
		}
	}
}

func command(commands uint32, status int32, mark uint8) func(*testing.T, core.Core) {
	return state(core.State{Commands: commands, Status: status, Mark: mark}, func(s *core.State) {
		*s = core.State{Commands: s.Commands, Status: s.Status, Mark: s.Mark}
	})
}

// lines checks the lines of the first commands, "" for one whose shell told none
func lines(want ...string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for i, line := range want {
			if got := string(k.Line([]byte("its "), uint32(i+1))); got != "its "+line {
				t.Errorf("the line of command %d is %q, want %q", i+1, got[4:], line)
			}
		}
		if got := string(k.Line(nil, uint32(len(want)+1))) + string(k.Line(nil, 0)); got != "" {
			t.Errorf("a command that never was has the line %q", got)
		}
	}
}

func init() { cases = append(cases, markCases...) }

// A prompt, its command line and a command, as a shell with the lines of doc/shell.md prints them
const markA, markB, markC, markD = "\x1b]133;A\a", "\x1b]133;B\a", "\x1b]133;C\a", "\x1b]133;D;0\a"

// ofCommands is which commands the marks of a case below are of
const ofCommands = "C-4:0#1 D-4:0=1#0 D-3:0=2#1 D-2:0=2#0 C-1:0#2 C0:0#3 D0:0=0#2 C1:0#4 D1:0#3 C2:0#5 D2:0=130#4"

var markCases = []kase{
	{name: "a mark stands before the cell the text behind it goes to", tier: Tier2, in: markA + "$ " + markB + "ls\r\n" + markC + "a\r\n\x1b]133;D;3\a" + markA + "$ " + markB,
		screen: []string{"$ ls", "a", "$"}, cursor: [2]int{2, 2}, check: all(marked("A0:0 B0:2 C1:0 A2:0 D2:0=3 B2:2"), command(1, 3, core.MarkLine))},
	{name: "an end said again at its cell, as zsh does, is of the command it ended", tier: Tier2,
		in:     markA + "$ " + markB + "x\r\n" + markC + "a\r\n\x1b]133;D;3\a%" + strings.Repeat(" ", 9) + "\r \r\x1b]133;D;3\a" + markA + "$ " + markB,
		screen: []string{"$ x", "a", "$"}, cursor: [2]int{2, 2}, check: all(numbered("C1:0#1 D2:0=3#1", "E2:0=3"), command(1, 3, core.MarkLine))},
	{name: "and behind output with no line's end, where that is another cell, of none", tier: Tier2,
		in:     markA + "$ " + markB + "x\r\n" + markC + "a\x1b]133;D;3\a%" + strings.Repeat(" ", 9) + "\r \r\x1b]133;D;3\a" + markA + "$ " + markB,
		screen: []string{"$ x", "a%", "$"}, cursor: [2]int{2, 2}, check: numbered("C1:0#1 D1:1=3#1 D2:0=3#0", "E1:1=3")},
	{name: "an end at another's cell with a status of its own, or behind a prompt, is of none", tier: Tier2,
		in:     "x\r\n" + markC + "\x1b]133;D;3\a\x1b]133;D;4\a\r\n" + markC + "\x1b]133;D;3\a" + markA + "\x1b]133;D;3\a",
		screen: []string{"x"}, cursor: [2]int{0, 2}, check: numbered("C1:0#1 D1:0=4#0 C2:0#2 D2:0=3#0", "")},
	{name: "a mark at a full row's end goes on with its text", tier: Tier2, in: "abcdefghij" + markB + "k\r\n0123456789" + markD + "\r\n012345678" + markC + "漢",
		screen: []string{"k", "0123456789", "012345678", "漢"}, cursor: [2]int{2, 3}, check: marked("B0:0 D1:10=0 C3:0")},
	{name: "text over a mark leaves it, and what is put in there comes behind it", tier: Tier2,
		in:     markA + "$ " + markB + "ls\rx \x1b[@Z\r\n" + markC + "abc\r\x1b[4h  \x1b[4l\r\n01" + markD + "2\x1b[4;2H\x1b[@",
		screen: []string{"x Zls", "  abc", "012"}, cursor: [2]int{1, 3}, check: marked("A0:0 B0:2 C1:0 D2:2=0")},
	{name: "an erase takes the marks it passes over, and leaves the one it begins at", tier: Tier2,
		in: markA + "$ " + markB + "ls\x1b[3G\x1b[K\r\n" + markA + "$ " + markB + "ls\r\x1b[K\r\n" + markA + "$ " + markB + "ls" + markC + "\x1b[2X\x1b[4G\x1b[1K\r\n" +
			markA + "$ " + markB + "ls" + markC + "\x1b[2G\x1b[2X",
		screen: []string{"$", "", "", "$  s"}, cursor: [2]int{1, 3}, check: marked("A0:0 B0:2 A1:0 A2:0 C2:4 A3:0 C3:4")},
	{name: "cells taken out take their marks, and move those behind", tier: Tier2,
		in:     markA + "$ " + markB + "ls" + markC + "x" + markD + "\x1b[3G\x1b[P\r\n" + markA + "$ " + markB + "ls" + markC + "\x1b[2G\x1b[2P\r\n" + markA + "$ " + markB + "\x1b[2G\x1b[9@",
		screen: []string{"$ sx", "$s", "$"}, cursor: [2]int{1, 2}, check: marked("A0:0 B0:2 C0:3 D0:4=0 A1:0 C1:2 A2:0")},
	{name: "a mark past a row's last cell stays behind it", tier: Tier2, in: "abcdefghij" + markB + "\x1b[3G\x1b[2P\r\nabcdefghij" + markC + "\x1b[3G\x1b[2@\r\nabcdefghij" + markD + "\x1b[3G\x1b[2X",
		screen: []string{"abefghij", "ab  cdefgh", "ab  efghij"}, cursor: [2]int{2, 2}, check: marked("B0:8 D2:10=0")},
	{name: "lines put in, taken out and scrolled take their marks along", tier: Tier2, cols: 10, rows: 6,
		in:     "1" + markA + "\r\n2" + markB + "\r\n3" + markC + "\r\n4" + markD + "\r\n5" + markA + "\r\n6" + markB + "\x1b[2;1H\x1b[L\x1b[4;1H\x1b[M\x1b[3;5r\x1b[S\x1b[r\x1b[1;2r\x1b[2;1H\n",
		screen: []string{"", "", "4", "5"}, cursor: [2]int{0, 1}, check: marked("A-1:1 D2:1=0 A3:1")},
	{name: "a line's marks go with it into history, and with ED 3", tier: Tier2, cols: 10, rows: 2,
		in: markA + "$ " + markB + "ls\r\n" + markC + "a\r\nb\r\n" + markD + markA + "$ " + markB, screen: []string{"b", "$"}, cursor: [2]int{2, 1},
		check: all(marked("A-2:0 B-2:2 C-1:0 A1:0 D1:0=0 B1:2"), func(t *testing.T, k core.Core) {
			k.Feed([]byte("\x1b[3J"))
			marked("A1:0 D1:0=0 B1:2")(t, k)
		})},
	{name: "a full history lets go of its oldest line's marks", tier: Tier2, cols: 10, rows: 1, in: markA + strings.Repeat("\r\n"+markB, 9),
		cursor: [2]int{0, 0}, check: marked(strings.Join([]string{"B-8:0", "B-7:0", "B-6:0", "B-5:0", "B-4:0", "B-3:0", "B-2:0", "B-1:0", "B0:0"}, " "))},
	{name: "the screen erased takes its marks alone", tier: Tier2, cols: 10, rows: 3, in: markA + "1\r\n" + markB + "2\r\n" + markC + "3\r\n" + markD + "4\x1b[2J" + markA,
		cursor: [2]int{1, 2}, check: marked("A-1:0 A2:1")},
	{name: "a screen erased from its first cell on takes the mark there too", tier: Tier2, in: markA + "1\r\n" + markB + "2\x1b[H\x1b[J", check: marked("")},
	{name: "an erase from a row on takes the marks below it", tier: Tier2, in: markA + "1\r\n" + markB + "2" + markB + "\r\n" + markC + "3\r\n" + markD + "4\x1b[2;1H\x1b[J",
		screen: []string{"1"}, cursor: [2]int{0, 1}, check: marked("A0:0 B1:0")},
	{name: "the alternate screen has marks of its own, and its erase leaves the main one's", tier: Tier2, cols: 10, rows: 2,
		in: markA + "a\r\n" + markB + "b\r\n\x1b[?1049h\x1b[H" + markC + "alt\x1b[2J" + markD, screen: []string{"", ""}, cursor: [2]int{3, 0},
		check: all(marked("A-1:0 D0:3=0"), func(t *testing.T, k core.Core) {
			k.Feed([]byte("\x1b[?1049l"))
			marked("A-1:0 B0:0")(t, k)
		})},
	{name: "a new width takes each mark where its text goes, and back", tier: Tier2, in: markA + "$ " + markB + "words of it" + markD + "\r\n" + markA + "漢字" + markB + "字",
		resize: [2]int{5, 4}, screen: []string{" it", "漢字", "字"}, cursor: [2]int{2, 2}, check: all(marked("A-2:0 B-2:2 D0:3=0 A1:0 B2:0"), func(t *testing.T, k core.Core) {
			k.Resize(10, 4)
			marked("A0:0 B0:2 D1:3=0 A2:0 B2:4")(t, k)
		})},
	{name: "a shorter and a taller screen keep the marks of the lines they keep", tier: Tier2, in: markA + "1\r\n" + markB + "2\r\n" + markC + "3\r\n" + markD + "4\x1b[3;1H",
		resize: [2]int{10, 2}, screen: []string{"2", "3"}, cursor: [2]int{0, 1}, check: all(marked("A-1:0 B0:0 C1:0"), func(t *testing.T, k core.Core) {
			k.Resize(10, 4)
			marked("A0:0 B1:0 C2:0")(t, k)
		})},
	{name: "a mark is one of its kind at a cell, and a D's status the last told there", tier: Tier2, in: markC + "\x1b]133;D;1\a" + markC + "\x1b]133;D;2\a" + markC + "\x1b]133;D\a",
		check: all(marked("C0:0 D0:0"), command(3, -1, core.MarkEnd))},
	{name: "a D with no C ahead of it ends no command", tier: Tier2, in: markC + "\x1b]133;D;3\a" + markA + markB + "\r\n\x1b]133;D;130\a",
		cursor: [2]int{0, 1}, check: all(marked("A0:0 B0:0 C0:0 D0:0=3 D1:0=130"), command(1, 3, core.MarkEnd))},
	{name: "a command's marks have its number, a D that ends none has 0, and one that failed is found apart", tier: Tier2, cols: 10, rows: 3,
		in:     "\x1b]133;D;1\a" + markC + "a\r\n\x1b]133;D;2\a" + markA + "\r\n\x1b]133;D;2\a" + markA + "\r\n" + markC + "b\r\n" + markD + markC + "c\r\n\x1b]133;D\a" + markC + "d\r\n\x1b]133;D;130\a" + markC,
		screen: []string{"c", "d"}, cursor: [2]int{0, 2},
		check: all(numbered(ofCommands, "E-3:0=2 E2:0=130"), func(t *testing.T, k core.Core) {
			k.Resize(4, 3)
			numbered(ofCommands, "E-3:0=2 E2:0=130")(t, k)
		})},
	{name: "a prompt with no D ahead of it has the status untold", tier: Tier2, in: markC + "\x1b]133;D;3\a" + markC + markA, check: command(2, -1, core.MarkPrompt)},
	{name: "a status past a byte, or no number, is none told", tier: Tier2,
		in:    markC + "\x1b]133;D;256\a \x1b]133;D;-1\a \x1b]133;D;\a \x1b]133;D;255;aid=1\a \x1b]133;D;;err=x\a",
		check: all(marked("C0:0 D0:0 D0:1 D0:2 D0:3=255 D0:4"), command(1, -1, core.MarkEnd)), cursor: [2]int{4, 0}},
	{name: "what follows a mark's letter is read past, but for the prompt of a line that goes on", tier: Tier2,
		in:    "\x1b]133;A;click_events=1\x1b\\ \x1b]133;A;cl=m;k=s\a \x1b]133;A;k=c\a \x1b]133;C;cmdline_url=ls\a \x1b]133;P;k=i\a\x1b]133;AB\a\x1b]133\a\x1b]133;\a",
		check: all(marked("A0:0 C0:3"), command(1, -1, core.MarkOutput)), cursor: [2]int{4, 0}},
	{name: "a line that the shell's editor holds is kept with its question and its cursor, and is no mark", tier: Tier2,
		in:     "$ " + markC + "\x1b]133;E;;0;\a\x1b]133;E;3;65536;a%20;%25\u5b57%e5%AD%97%1b%0a\x1b\\x" + markD + markC + "\x1b]133;E;0;007;\a",
		screen: []string{"$ x"}, cursor: [2]int{3, 0},
		check: all(edits(edit{core.Edit{N: 1, Commands: 1, Asked: -1}, ""}, edit{core.Edit{N: 2, Commands: 1, Asked: 3, X: 65536}, "a ;%字字\x1b\n"}, edit{core.Edit{N: 3, Commands: 2, X: 7}, ""}),
			marked("C0:2 C0:3 D0:3=0"), command(2, -1, core.MarkOutput))},
	{name: "the last eight of those are held", tier: Tier2, in: "\x1b]133;E;;0;\a" + strings.Repeat("\x1b]133;E;1;1;ab\a", 9),
		check: func(t *testing.T, k core.Core) {
			var want []edit
			for n := range uint32(8) {
				want = append(want, edit{core.Edit{N: n + 3, Asked: 1, X: 1}, "ab"})
			}
			edits(want...)(t, k)
		}},
	{name: "such a line of any other form is dropped whole, and not counted", tier: Tier2, in: "\x1b]133;E;5;1;kept\a",
		check: func(t *testing.T, k core.Core) {
			full, whole := strings.Repeat("%61", core.LineMost), strings.Repeat("a", core.LineMost)
			for _, in := range []string{"", ";", ";;", ";;0", ";;1;", ";;0;a", ";1", ";1;0", ";1;;", ";1;;a", ";12;0;", ";12;0;a", ";a;0;", ";a;0;a", ";-1;0;a", "; ;0;a", ";1;-1;a", ";1;+1;a", ";1;0x1;a", ";1;1 ;a", ";1;65537;a",
				";1;4294967296;a", ";1;0;%", ";1;0;a%6", ";1;0;%6g", ";1;0;%%61", ";1;0;%00", ";1;0;a\tb", ";1;0;\n", ";1;\n0;a", ";1;0;\x7f", ";1;0;\xff", ";1;0;%ff", ";1;0;%e5%ad", ";1;0;" + full + "a", ";1;0;a" + whole, ";1;0;" + full + "%", ";1;" + strings.Repeat("0", 4999) + ";" + full} {
				k.Feed([]byte("\x1b]133;E" + in + "\a"))
				if n := k.State().Edits; n != 1 {
					t.Fatalf("E%.40q is counted", in)
				}
			}
			k.Feed([]byte("\x1b]133;F;1;0;a\a\x1b]133;EE;1;0;a\a\x1b]133;E;1;0;a\x18\x1b]133;E;1;0;a\x1a"))
			edits(edit{core.Edit{N: 1, Asked: 5, X: 1}, "kept"})(t, k)
			k.Feed([]byte("\x1b]133;E;1;0;" + full + "\a\x1b]133;E;1;0;" + whole + "\a"))
			edits(edit{core.Edit{N: 1, Asked: 5, X: 1}, "kept"}, edit{core.Edit{N: 2, Asked: 1}, whole}, edit{core.Edit{N: 3, Asked: 1}, whole})(t, k)
		}},
	{name: "a command's line is what its shell told behind the C, by %XX as fish has it", tier: Tier2,
		in:     "\x1b]133;C;cmdline_url=a%20b%0a%e6%bc%a2%1B%25%3bc;x=y\a\r\n\x1b]133;C;aid=1;cmdline_url=100%+%zz%4\x1b\\\r\n" + markC + "\r\n\x1b]133;C;cmdline_url=\a",
		cursor: [2]int{0, 3}, check: lines("a b\n漢\x1b%;c;x=y", "100%+%zz%4", "", "")},
	{name: "or as printf %q quotes one, in bash and in zsh, and none where a quote is not closed", tier: Tier2,
		in: "\x1b]133;C;cmdline=echo\\ \\\"a\\;\\ b\\'\\\\;\x1b\\\r\n\x1b]133;C;cmdline=$'a\\n\\t\\'\\E[1m\\001\\303\\251\\x41g\\u6f22\\cA\\\\\\z\"'\a\r\n" +
			"\x1b]133;C;cmdline=a\\ b$'\\n'$'\\033'\\[1m\\ é'c d'$x\\\a\r\n\x1b]133;C;cmdline=a$'b\a",
		cursor: [2]int{0, 3}, check: lines("echo \"a; b'\\;", "a\n\t'\x1b[1m\x01éAg漢\x01\\\\z\"", "a b\n\x1b[1m éc d$x\\", "")},
	{name: "a command's line is held with its marks, and the last one's without", tier: Tier2, cols: 10, rows: 2,
		in: "\x1b]133;C;cmdline=a\a\r\n1\r\n" + markD + "\x1b]133;C;cmdline=b\a\r\n2\r\n3\r\n4\r\n", screen: []string{"4"}, cursor: [2]int{0, 1},
		check: all(lines("a", "b"), func(t *testing.T, k core.Core) {
			k.Feed([]byte("\r\n\r\n\r\n\r\n")) // its end is history's oldest
			lines("a", "b")(t, k)
			k.Feed([]byte("\r\n"))
			lines("a", "b")(t, k)
			k.Feed([]byte("\r\n"))
			lines("", "b")(t, k)
			k.Feed([]byte("\x1b[3J\x1bc"))
			lines("", "b")(t, k)
			k.Feed([]byte(markC))
			lines("", "", "")(t, k)
		})},
	{name: "a full reset takes the screen's marks, and nothing of what a shell said", tier: Tier2, in: markC + "a\x1bc", check: all(marked(""), command(1, -1, core.MarkOutput))},
	{name: "the directory a program tells is kept as it came, and counted", tier: Tier2, in: "\x1b]7;file://host/a%20b\a\x1b]7;file://host/c;d\x1b\\\x1b]7\a",
		check: func(t *testing.T, k core.Core) {
			if dir, told := string(k.Dir([]byte("in "))), k.State().Dirs; dir != "in file://host/c;d" || told != 2 {
				t.Errorf("the directory is %q, told %d times", dir, told)
			}
		}},
}

// edits checks the lines that an editor said and a core holds, and that it holds none beside them
func edits(want ...edit) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		t.Helper()
		if got := editsOf(k); !slices.Equal(got[1:len(got)-1], want) || got[0] != (edit{}) || got[len(got)-1] != (edit{}) {
			t.Errorf("of the lines that an editor said it holds %.300q, want %.300q", fmt.Sprint(got), fmt.Sprint(want))
		}
	}
}

// bounds holds a core to the marks a row has at most, to a command's line of LineMost bytes, whatever
// it takes to say them, and to a directory of a string's length
func bounds(t *testing.T, new New) {
	k := new(100, 1, 0)
	k.Feed([]byte(strings.Repeat(markA+markB+markC+"x", 90)))
	if all := signs(k, false); len(all) != core.MarkMost || all[len(all)-1].X != 84 {
		t.Errorf("a row fed 270 marks holds %d, the last at %v", len(all), all[len(all)-1])
	}
	made(t, new, save(t, k, []byte("a row full of marks")), []byte("a row full of marks"))
	two := new(50, 2, 0) // rows of 200 marks each, one line that a wider screen has in a row
	two.Feed([]byte(strings.Repeat(markA+markB+markC+markD+"x", 100)))
	two.Resize(100, 2)
	if all := signs(two, false); len(all) != core.MarkMost {
		t.Errorf("two rows of 200 marks are one of %d", len(all))
	}
	made(t, new, save(t, two, []byte("two rows made one")), []byte("two rows made one"))
	for i, n := range []int{core.LineMost, core.LineMost + 1, 5 * core.LineMost} {
		line := strings.Repeat("\xff", n)
		k.Feed([]byte("\x1b]133;C;cmdline_url=" + strings.ReplaceAll(line, "\xff", "%ff") + "\a"))
		if n > core.LineMost {
			line = ""
		}
		if st := k.State(); string(k.Line(nil, st.Commands)) != line || st.Commands != 91+uint32(i) {
			t.Errorf("a command's line of %d bytes leaves %d of command %d", n, len(k.Line(nil, st.Commands)), st.Commands)
		}
	}
	k.Feed([]byte("\x1b]7;file://host/dir\a\x1b]7;file://" + strings.Repeat("x", 5000) + "\a"))
	if dir := string(k.Dir(nil)); dir != "file://host/dir" || k.State().Dirs != 1 {
		t.Errorf("a directory past a string's length leaves %q, told %d times", dir, k.State().Dirs)
	}
}

// stands holds a core to leave each mark at the cell its text went to, wherever edits, scrolls,
// resizes and saves take that: each mark has behind it a rune of a link that names it, and as
// long as a cell anywhere has the link the mark stands there. What would be put in at such a
// cell comes behind its mark, by the cases, and none is here.
func stands(t *testing.T, new New) {
	edits := []string{"\x1b[%n;%nH", "\x1b[%n;%nH", "\x1b[%nA", "\x1b[%nC", "\x1b[%nP", "\x1b[%nX", "\x1b[%nL", "\x1b[%nM", "\x1b[%nS", "\x1b[%nT", "\x1b[J", "\x1b[1J", "\x1b[2J",
		"\x1b[3J", "\x1b[K", "\x1b[1K", "\x1b[2K", "\x1b[?J", "\x1b[?K", "\x1b[%n;%nr", "\x1b[r", "\x1b[?7l", "\x1b[?7h", "\x1b[?69h\x1b[%n;%ns", "\x1b[?69l", "\x1b[?47h", "\x1b[?47l", "\x1b[?1049h",
		"\x1b[?1049l", "\x1bM", "\x1bD", "\x1b9", "\x1b['~", "\x1b[1\"q", "\x1b[0\"q", "\x1bV", "\x1bW", "\x1b[%n;%n;%n;%n$z", "\x1b[%n;%n;%n;%n${", "\x1b7", "\x1b8", "\x1b[%nb", "\r", "\b", "\x1bc", "\x1b[!p"}
	for seed := range uint64(1500) {
		r := rand.New(rand.NewPCG(seed, 133))
		cols, rows, history := 2+r.IntN(18), 1+r.IntN(7), []int{0, 3, 40}[r.IntN(3)]
		k, all, edited, margins := new(cols, rows, history), "", r.IntN(3) > 0, false
		feed := func(in string) {
			k.Feed([]byte(in))
			all += in
			// and a cursor put back may wait to wrap anywhere
			margins = (margins || strings.Contains(in, "?69h") || in == "\x1b8" || in == "\x1b[?1049l") && in != "\x1bc" && in != "\x1b[!p"
		}
		blank := func(x int) bool { // past the row's last cell too
			st := k.State()
			return x >= cols || at(k, x, int(st.CursorY)).Rune == 0 && at(k, x, int(st.CursorY)).Attrs&terminal.AttrSpacer == 0
		}
		for range 10 + r.IntN(120) {
			switch n := r.IntN(20); {
			case n < 6:
				feed([]string{"a", "word ", "words of it", "漢字", "\r\n", "\r\n"}[r.IntN(6)])
			case n < 11:
				is := []string{"A", "B", "C", "D", "D;" + strconv.Itoa(r.IntN(256))}[r.IntN(5)]
				rune, x := []string{"x", "字"}[r.IntN(2)], int(k.State().CursorX)
				if (margins || rune == "字") && !blank(x) || margins && !blank(x+1) {
					continue // text that wraps there leaves its mark to the text that is there
				}
				// The link has the command the mark is of too, which a D ends that has its C right ahead
				command := uint32(0)
				if st := k.State(); is == "C" {
					command = st.Commands + 1
				} else if is[0] == 'D' && st.Mark == core.MarkOutput {
					command = st.Commands
				}
				line := "" // and its line is of that command wherever its C has gone
				if is == "C" {
					line = ";cmdline=it\\ is\\ " + strconv.Itoa(int(command))
				}
				feed("\x1b]133;" + is + line + "\a\x1b]8;;" + strconv.Itoa(int(command)) + is + "\a" + rune + "\x1b]8;;\a")
			case n < 16 && edited:
				w := edits[r.IntN(len(edits))]
				for strings.Contains(w, "%n") {
					w = strings.Replace(w, "%n", strconv.Itoa(1+r.IntN(max(rows, 1+r.IntN(cols)))), 1)
				}
				feed(w)
			case n < 17 && edited:
				if st := k.State(); extras(k, int(st.CursorY))[st.CursorX].Link == 0 {
					feed("\x1b[" + strconv.Itoa(1+r.IntN(cols)) + "@")
				}
			case n == 17:
				if r.IntN(2) > 0 {
					cols = max(cols+r.IntN(13)-6, 2)
				}
				if r.IntN(2) > 0 {
					rows = max(rows+r.IntN(7)-3, 1)
				}
				k.Resize(cols, rows)
				all += fmt.Sprintf("<%d by %d>", cols, rows)
			case n == 18:
				k = made(t, new, save(t, k, []byte(all)), []byte(all))
				all += "<saved>"
			}
			s := snap(k)
			s.sound(t, []byte(all))
			for i, e := range s.extras {
				if e.Link == 0 || s.cells[i].Attrs&terminal.AttrSpacer != 0 {
					continue
				}
				var command uint32
				var is string
				fmt.Sscanf(string(k.Link(nil, e.Link)), "%d%s", &command, &is)
				want := signed{is[0] - 'A' + core.MarkPrompt, core.Mark{Y: int32(s.row(i / cols)), X: int32(i % cols), Status: -1, Command: command}}
				if _, status, ok := strings.Cut(is, ";"); ok {
					n, _ := strconv.Atoi(status)
					want.Status = int32(n)
				}
				eldest := slices.IndexFunc(s.marks, func(m signed) bool { return m.Command != 0 })
				if line := string(k.Line(nil, command)); is == "C" && line != fmt.Sprint("it is ", command) && (line != "" || eldest < 0 || command >= s.marks[eldest].Command) {
					t.Fatalf("seed %d: %q leaves command %d with the line %q, and the marks %v", seed, all, command, line, s.marks)
				}
				if !slices.Contains(s.marks, want) {
					t.Fatalf("seed %d: %q leaves the text of a mark at %v, and the marks %v:\n%s", seed, all, want, s.marks, s)
				}
			}
		}
	}
}
