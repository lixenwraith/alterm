package coretest

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Tier 2's cases: the reports and strings a program asks for or sets, the
// extras a cell holds in the plane beside it, history erased, the key
// protocol's flags by screen, and a screen reflowed as its width changes
func init() { cases = append(cases, tier2Cases...) }

// answered checks the answers against a pattern
func answered(pattern string) func(*testing.T, core.Core) {
	re := regexp.MustCompile(pattern)
	return func(t *testing.T, k core.Core) {
		if got := k.Replies(nil); !re.Match(got) {
			t.Errorf("the answers are %q, want %s", got, pattern)
		}
	}
}

// replied checks the answers are want, where a check stands in for the case's
func replied(want string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got := string(k.Replies(nil)); got != want {
			t.Errorf("the answers are %q, want %q", got, want)
		}
	}
}

// rgb is a color as OSC 4, 10 and 11 answer it
func rgb(c color.RGB) string {
	return fmt.Sprintf("rgb:%02x%02x/%02x%02x/%02x%02x", c.R, c.R, c.G, c.G, c.B, c.B)
}

// extras is row y's extras
func extras(k core.Core, y int) []core.Extra {
	row := make([]core.Extra, k.State().Cols)
	k.Extras(row, y, 1)
	return row
}

// linked checks the links along row y: in want, a dot a cell of no link and a
// letter one of the link of that letter, the letters' URIs in uris in order of
// the letters
func linked(y int, want string, uris ...string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		row, seen := extras(k, y), map[byte]uint32{}
		for x := range len(want) {
			n := row[x].Link
			switch l := want[x]; {
			case l == '.' && n != 0:
				t.Errorf("the cell at %d, %d is of link %d, want none", x, y, n)
			case l == '.':
			case n == 0:
				t.Errorf("the cell at %d, %d is of no link, want link %c", x, y, l)
			case seen[l] == 0:
				for o, m := range seen {
					if m == n {
						t.Errorf("the cell at %d, %d is of link %c's number, want link %c's", x, y, o, l)
					}
				}
				seen[l] = n
				if got, want := string(k.Link(nil, n)), uris[l-'a']; got != want {
					t.Errorf("link %c, %d, is %q, want %q", l, n, got, want)
				}
			case seen[l] != n:
				t.Errorf("the cell at %d, %d is of link %d, want link %c's %d", x, y, n, l, seen[l])
			}
		}
	}
}

// concealed is what a concealed cell has beside it, but for a link
var concealed = core.Extra{Kind: core.Concealed}

// unders checks the underline's colors along the top row, and what is concealed, their links aside
func unders(want ...core.Extra) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		for x, w := range want {
			if e := extras(k, 0)[x]; e.Under != w.Under || e.Kind != w.Kind {
				t.Errorf("the cell at %d, 0 has the underline color %+v, want %+v", x, e, w)
			}
		}
	}
}

// selected checks a selection's text and the selections set so far when it was put
func selected(sel int, want string, at uint32) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		if got, set := k.Clipboard(nil, sel); string(got) != want || set != at {
			t.Errorf("selection %d holds %q, put at %d; want %q at %d", sel, got, set, want, at)
		}
	}
}

// reflowed checks history's lines and the screen's rows, read from row -lines
// down, after a resize to cols by rows: wrapping rows read as their text
func reflowed(cols, rows, lines int, want ...string) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		k.Resize(cols, rows)
		cells := make([]core.Cell, (lines+rows)*cols)
		k.Rows(cells, -lines, lines+rows)
		if got := text(cells, cols, named(k)); !equalRows(got, want) {
			t.Errorf("at %d by %d history and the screen read\n%s\nwant\n%s", cols, rows, show(got), show(want))
		}
	}
}

// unseen checks that no color Palette has was set or reset
func unseen(t *testing.T, k core.Core) {
	p, n := k.Palette(nil), k.State().Colors
	if len(p) != core.PaletteLen || slices.ContainsFunc(p, func(w uint32) bool { return w != 0 }) || n != 0 {
		t.Errorf("the palette is %v and its colors set or reset %d times, want none", p, n)
	}
}

// asks checks how many questions for a selection wait, and which of the last eight are for the
// primary
func asks(n uint32, primary uint8) func(*testing.T, core.Core) {
	return state(core.State{Asks: n, Asked: primary}, func(s *core.State) { *s = core.State{Asks: s.Asks, Asked: s.Asked} })
}

func hexed(s string) string { return hex.EncodeToString([]byte(s)) }

// ownColor is the terminal's own color of OSC 10 (256) or 11 (257) as terminal draws it
func ownColor(i int) color.RGB {
	fg, bg := terminal.CellColors(core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})
	if i == 256 {
		return fg
	}
	return bg
}

// sixLines is six lines and a prompt, three of them gone into history off a screen
// of 10 by 4, and blankBelow a prompt under the fourth, the rows below it erased
const (
	sixLines   = "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n$ "
	blankBelow = "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\x1b[2;1H\x1b[J\x1b[1;2H\x1b[J\r\n$ "
)

// letGo has a new width of cols, a step taken towards row far, and as many lines written: of row gone, which may
// go on from what history let go of, nothing is told then, and of row left, a line's first, where that is
func letGo(cols, far, lines, gone, left int) func(*testing.T, core.Core) {
	return func(t *testing.T, k core.Core) {
		was := k.State().Lines
		k.Resize(cols, 2)
		if at, is := k.Where(was, far, 0, 4); is != core.WhereMore {
			t.Errorf("a step on row %d is told at %v, %d", far, at, is)
		}
		k.Feed([]byte(strings.Repeat("\r\n", lines)))
		if at, is := where(k, was, gone, 0, 99); is != core.WhereNone {
			t.Errorf("row %d is told at %v, %d", gone, at, is)
		}
		if at, is := where(k, was, left, 0, 99); is != core.WhereFound || at.Y >= 0 || at.X != 0 {
			t.Errorf("row %d is told at %v, %d", left, at, is)
		}
	}
}

// erasedWhole is the case of a screen made taller once erase, named how, erased it
// whole and lines scrolled off it since
func erasedWhole(how, erase string) kase {
	return kase{name: "of lines before and after " + how + " a taller screen brings back those after", tier: Tier2,
		in: sixLines + "\x1b[H" + erase + "a\r\nb\r\nc\r\nd\r\ne\r\n$ ", resize: [2]int{10, 8},
		screen: []string{"a", "b", "c", "d", "e", "$"}, cursor: [2]int{2, 5},
		check: all(history(0, "3", "2", "1"), resized(10, 10, "", []string{"a", "b", "c", "d", "e", "$"}, 2, 5))}
}

var tier2Cases = []kase{
	// Reports
	{name: "a mode is reported on, off, always so or as one a core does not take", tier: Tier2,
		in:      "\x1b[?1h\x1b[?1$p\x1b[?5$p\x1b[?5h\x1b[?5$p\x1b[?25$p\x1b[?7l\x1b[?7$p\x1b[?2026$p\x1b[?1049$p\x1b[?1048$p\x1b[?9$p\x1b[4h\x1b[4$p\x1b[20$p\x1b=\x1b[?66$p\x1b[12$p\x1b[19$p\x1b[8$p",
		replies: "\x1b[?1;1$y\x1b[?5;2$y\x1b[?5;1$y\x1b[?25;1$y\x1b[?7;2$y\x1b[?2026;2$y\x1b[?1049;2$y\x1b[?1048;0$y\x1b[?9;0$y\x1b[4;1$y\x1b[20;2$y\x1b[?66;1$y\x1b[12;3$y\x1b[19;4$y\x1b[8;0$y"},
	{name: "a setting is reported: the pen, the margins and the cursor's shape, and one a core does not have", tier: Tier2,
		in: "\x1b[1;4:3;9;38;5;196;48;2;1;2;3;58;5;7m\x1bP$qm\x1b\\\x1b[0;2;94;101m\x1bP$qm\x1b\\\x1b[m\x1bP$qm\x1b\\" +
			"\x1b[2;3r\x1bP$qr\x1b\\\x1b[5 q\x1bP$q q\x1b\\\x1bP$qx\x1b\\",
		replies: "\x1bP1$r0;1;4:3;9;38:5:196;48:2::1:2:3;58:5:7m\x1b\\\x1bP1$r0;2;94;101m\x1b\\\x1bP1$r0m\x1b\\" +
			"\x1bP1$r2;3r\x1b\\\x1bP1$r5 q\x1b\\\x1bP0$r\x1b\\", apart: "tmux moves its cursor down as it reads DECRQSS"},
	{name: "a setting is reported: the side margins, the size, the level, protection, DECSACE and no status line", tier: Tier2,
		in: "\x1b[?69h\x1b[3;6s\x1bP$qs\x1b\\\x1b[1\"q\x1bP$q\"q\x1b\\\x1b[2\"q\x1bP$q\"q\x1b\\\x1b[2*x\x1bP$q*x\x1b\\\x1b[*x\x1bP$q*x\x1b\\" +
			"\x1bP$qt\x1b\\\x1bP$q*|\x1b\\\x1bP$q$|\x1b\\\x1bP$q\"p\x1b\\\x1bP$q$}\x1b\\\x1bP$q$~\x1b\\",
		replies: "\x1bP1$r3;6s\x1b\\\x1bP1$r1\"q\x1b\\\x1bP1$r0\"q\x1b\\\x1bP1$r2*x\x1b\\\x1bP1$r0*x\x1b\\" +
			"\x1bP1$r4t\x1b\\\x1bP1$r4*|\x1b\\\x1bP1$r10$|\x1b\\\x1bP1$r64;1\"p\x1b\\\x1bP1$r0$}\x1b\\\x1bP1$r0$~\x1b\\",
		apart: "tmux moves its cursor down as it reads DECRQSS"},
	{name: "a capability is answered by its name in hex as it came, and one a core does not have so", tier: Tier2,
		in:      "\x1bP+q436F\x1b\\\x1bP+q436f\x1b\\\x1bP+q696e646e\x1b\\\x1bP+q4d73\x1b\\\x1bP+q6b75\x1b\\",
		replies: "\x1bP1+r436F=323536\x1b\\\x1bP1+r436f=323536\x1b\\\x1bP1+r696e646e=" + hexed(`\E[%p1%dS`) + "\x1b\\\x1bP0+r4d73\x1b\\\x1bP0+r6b75\x1b\\"},
	{name: "capabilities asked at once are answered one by one, what is no name unsaid", tier: Tier2,
		in: "\x1bP+q5463;524742;73657472676266;73657472676262\x1b\\\x1bP+q;4;zz;; rm;436f\x1b\\\x1bP+q\x1b\\",
		replies: "\x1bP1+r5463\x1b\\\x1bP1+r524742=38\x1b\\\x1bP1+r73657472676266=" + hexed(`\E[38;2;%p1%d;%p2%d;%p3%dm`) + "\x1b\\" +
			"\x1bP1+r73657472676262=" + hexed(`\E[48;2;%p1%d;%p2%d;%p3%dm`) + "\x1b\\\x1bP0+r\x1b\\\x1bP0+r\x1b\\\x1bP0+r\x1b\\\x1bP1+r436f=323536\x1b\\"},
	{name: "what a selection is set by is told, and named by DA1, where a program may set one", tier: Tier2, may: core.MayCopy,
		in: "\x1bP+q4d73\x1b\\\x1b[c", replies: "\x1bP1+r4d73=" + hexed(`\E]52;%p1%s;%p2%s\007`) + "\x1b\\\x1b[?64;6;21;22;28;52c", apart: "each terminal names itself"},
	{name: "what the system is called is told as fish asks it", tier: Tier2,
		in: "\x1bP+q71756572792d6f732d6e616d65\x1b\\", check: func(t *testing.T, k core.Core) {
			name, err := exec.Command("uname", "-s").Output()
			if got := string(k.Replies(nil)); err == nil && got != "\x1bP1+r71756572792d6f732d6e616d65="+hexed(strings.TrimSpace(string(name)))+"\x1b\\" {
				t.Errorf("the system %s is told as %q", name, got)
			}
		}},
	{name: "DECDSR reports the cursor and each device a core does not have", tier: Tier2,
		in: "\x1b[2;3r\x1b[?6h\x1b[2;4H\x1b[?6n\x1b[?15n\x1b[?25n\x1b[?26n\x1b[?53n\x1b[?55n\x1b[?56n\x1b[?62n\x1b[?63;7n\x1b[?63n\x1b[?75n\x1b[?85n\x1b[?5n",
		replies: "\x1b[?2;4R\x1b[?13n\x1b[?20n\x1b[?27;1n\x1b[?53n\x1b[?53n\x1b[?57;0n\x1b[0*{\x1bP7!~0000\x1b\\\x1bP0!~0000\x1b\\" +
			"\x1b[?70n\x1b[?83n", cursor: [2]int{3, 2}},
	{name: "modes are kept by XTSAVE and put back as last kept, off where never kept", tier: Tier2,
		in: "\x1b[?1;69;2004s\x1b[?1;69;2004h\x1b[?69;2004s\x1b[?69;2004l\x1b[?1;69;2004;7;9999r" +
			"\x1b[?1$p\x1b[?69$p\x1b[?2004$p\x1b[?7$p" +
			"\x1b[?1006h\x1b[?1006s\x1b[?1006l\x1b[?1006s\x1b[?1006h\x1b[?1006r\x1b[?1006$p",
		replies: "\x1b[?1;2$y\x1b[?69;1$y\x1b[?2004;1$y\x1b[?7;2$y\x1b[?1006;2$y"},
	{name: "a soft reset and a full one turn the modes off that no other report shows", tier: Tier2,
		in: "\x1b[?45;69;1045h\x1b[!p\x1b[?45$p\x1b[?69$p\x1b[?1045$p\x1b[20h\x1b[?45;69;1045h\x1b[2*x\x1bc" +
			"\x1b[20$p\x1b[?45$p\x1b[?69$p\x1b[?1045$p\x1bP$q*x\x1b\\",
		replies: "\x1b[?45;2$y\x1b[?69;2$y\x1b[?1045;2$y" +
			"\x1b[20;2$y\x1b[?45;2$y\x1b[?69;2$y\x1b[?1045;2$y\x1bP1$r0*x\x1b\\", apart: "tmux takes neither mode"},
	{name: "a mode put back acts as one set: origin mode homes the cursor, 1048 is the cursor, 1049 the screen alone", tier: Tier2,
		in:     "main\x1b[?1048;1049s\x1b[?1049h\x1b[4;6Halt\x1b[?1049rX\x1b[?1048rY\x1b[2;3r\x1b[?6h\x1b[?6s\x1b[?6l\x1b[?6rZ",
		screen: []string{"mainY", "Z", "", "        X"}, cursor: [2]int{1, 1}, apart: "tmux takes no XTSAVE"},
	{name: "the style a rectangle's cells share is reported as SGR sets it", tier: Tier2,
		in: "\x1b[1;2;4:3;31;48;5;200ma\x1b[22;1;3;32mb\x1b[0;21;38;2;1;2;3;104mc\x1b[1;1;1;1#|\x1b[1;1;1;2#|\x1b[1;1;1;3#|\x1b[1;3;1;3#|" +
			"\x1b[#|\x1b[2;1;1;1#|\x1b[1;3;1;1#|",
		replies: "\x1b[0;1;2;4:3;31;48:5:200m\x1b[0;1;4:3;48:5:200m\x1b[0;4m\x1b[0;21;38:2::1:2:3;104m\x1b[0m\x1b[0m\x1b[0m",
		screen:  []string{"abc"}, cursor: [2]int{3, 0}},
	{name: "a DCS longer than a core keeps is read to its end and not answered", tier: Tier2,
		in: "\x1bP$qm" + strings.Repeat("x", 80) + "\x1b\\a", screen: []string{"a"}, cursor: [2]int{1, 0},
		apart: "tmux moves its cursor down as it reads DECRQSS"},
	{name: "the terminal names itself and its version, and answers secondary device attributes as a VT220 of it", tier: Tier2,
		in:    "\x1b[>q\x1b[>0q\x1b[>c\x1b[>0c\x1b[>1c\x1b[>1q",
		check: answered(`^(\x1bP>\|alterm( \d+\.\d+\.\d+)?\x1b\\){2}(\x1b\[>1;\d+;0c){2}$`)},

	// Colors
	{name: "a color of the palette or the terminal's own is set, asked for and reset", tier: Tier2,
		in: "\x1b]4;1;rgb:12/34/56;2;#abcdef\a\x1b]4;1;?;2;?\a\x1b]10;rgb:f/8/0\x1b\\\x1b]10;?\x1b\\\x1b]11;#102030\a\x1b]11;?\a" +
			"\x1b]104;1\a\x1b]4;1;?\a\x1b]110\a\x1b]10;?;?\a\x1b]111\a\x1b]4;2;?\a\x1b]104\a\x1b]4;2;?\a",
		check: all(replied("\x1b]4;1;rgb:1212/3434/5656\a\x1b]4;2;rgb:abab/cdcd/efef\a\x1b]10;rgb:ffff/8888/0000\x1b\\"+
			"\x1b]11;rgb:1010/2020/3030\a\x1b]4;1;"+rgb(color.Xterm256(1))+"\a\x1b]10;"+rgb(ownColor(256))+"\a\x1b]11;rgb:1010/2020/3030\a"+
			"\x1b]4;2;rgb:abab/cdcd/efef\a\x1b]4;2;"+rgb(color.Xterm256(2))+"\a"), func(t *testing.T, k core.Core) {
			if p, n := k.Palette(nil), k.State().Colors; len(p) != core.PaletteLen || slices.ContainsFunc(p, func(w uint32) bool { return w != 0 }) || n != 8 {
				t.Errorf("after every color reset the palette is %v, colors set or reset %d times; want none, 8 times", p, n)
			}
		})},
	{name: "a full reset puts the terminal's own colors back", tier: Tier2,
		in:      "\x1b]4;1;#102030\a\x1b]12;#102030\a\x1b]5;4;#102030\a\x1bc\x1b]4;1;?\a\x1b]12;?\a\x1b]5;4;?\a",
		replies: "\x1b]4;1;" + rgb(color.Xterm256(1)) + "\a\x1b]12;" + rgb(ownColor(256)) + "\a\x1b]5;4;" + rgb(ownColor(256)) + "\a"},
	{name: "the cursor's color and those past it to OSC 19 are set, asked for in a row and reset", tier: Tier2,
		in: "\x1b]12;#111;#222;#333;#444;#555;#666;#777;#888;#999\a\x1b]12;?\x1b\\\x1b]18;?;?;?\a\x1b]112\a\x1b]119\a\x1b]12;?;?\a" +
			"\x1b]19;?\a\x1b]14;#123\a\x1b]114\a\x1b]14;?\a\x1b]116\a\x1b]16;?\a\x1b]117\a\x1b]17;?\a",
		check: all(replied("\x1b]12;rgb:1010/1010/1010\x1b\\\x1b]18;rgb:7070/7070/7070\a\x1b]19;rgb:8080/8080/8080\a"+
			"\x1b]12;"+rgb(ownColor(256))+"\a\x1b]13;rgb:2020/2020/2020\a\x1b]19;"+rgb(ownColor(257))+"\a\x1b]14;"+rgb(ownColor(257))+"\a"+
			"\x1b]16;"+rgb(ownColor(257))+"\a\x1b]17;"+rgb(ownColor(256))+"\a"), unseen)},
	{name: "the colors of bold and other text are set and asked for by OSC 5, or by OSC 4 from 256, and reset by 105 or 104", tier: Tier2,
		in: "\x1b]5;0;#111;4;#222;5;#333\a\x1b]4;257;#444;261;#555\a\x1b]5;0;?;1;?;4;?;5;?\a\x1b]4;256;?;260;?;261;?\a" +
			"\x1b]104\a\x1b]105;1\a\x1b]104;256\a\x1b]5;0;?;1;?;4;?\a\x1b]105\a\x1b]5;4;?\a",
		check: all(replied("\x1b]5;0;rgb:1010/1010/1010\a\x1b]5;1;rgb:4040/4040/4040\a\x1b]5;4;rgb:2020/2020/2020\a"+
			"\x1b]4;256;rgb:1010/1010/1010\a\x1b]4;260;rgb:2020/2020/2020\a\x1b]5;0;"+rgb(ownColor(256))+"\a\x1b]5;1;"+rgb(ownColor(256))+"\a"+
			"\x1b]5;4;rgb:2020/2020/2020\a\x1b]5;4;"+rgb(ownColor(256))+"\a"), unseen)},
	{name: "a color unset is answered as the terminal's own, xterm's palette and terminal's colors", tier: Tier2,
		in:      "\x1b]4;196;?;255;?\x1b\\\x1b]11;?\a",
		replies: "\x1b]4;196;rgb:ffff/0000/0000\x1b\\\x1b]4;255;rgb:eeee/eeee/eeee\x1b\\\x1b]11;" + rgb(ownColor(257)) + "\a"},
	{name: "a color is read in each of the forms programs send it", tier: Tier2,
		in: "\x1b]4;0;rgb:f/80/abc;1;rgb:8000/1/00;2;#123;3;#abcdef;4;#abcabcabc;5;#AbCdAbCdAbCd\a", check: func(t *testing.T, k core.Core) {
			want := []uint32{0xff80ab, 0x801100, 0x102030, 0xabcdef, 0xababab, 0xababab}
			for i, w := range want {
				if got := k.Palette(nil)[i]; got != 1<<24|w {
					t.Errorf("palette color %d is %#x, want %#x", i, got, 1<<24|w)
				}
			}
		}},
	{name: "a color past the last and a color no form names set nothing", tier: Tier2,
		in:    "\x1b]4;261;#fff;1;red;2;rgb:1/2;3;#12345;4;?x;0012;#fff;5;rgb:12345/0/0;6;rgb:1/2/3/4\a\x1b]10;#fffff\a\x1b]11;\a",
		check: all(replied(""), state(core.State{}, func(s *core.State) { *s = core.State{Colors: s.Colors} }))},

	{name: "a color unset is answered as the terminal's own, by what the core was told of those", tier: Tier2,
		colors: []uint32{1: 1<<24 | 0x112233, 256: 1<<24 | 0x445566, 257: 1<<24 | 0x778899, 258: 1<<24 | 0xaabbcc},
		in:     "\x1b]4;1;?;2;?\a\x1b]10;?;?;?;?;?\a\x1b]19;?\a\x1b]5;0;?\a\x1b]4;1;#010203\a\x1b]4;1;?\a\x1bc\x1b]4;1;?\a",
		replies: "\x1b]4;1;rgb:1111/2222/3333\a\x1b]4;2;" + rgb(color.Xterm256(2)) + "\a\x1b]10;rgb:4444/5555/6666\a\x1b]11;rgb:7777/8888/9999\a" +
			"\x1b]12;rgb:aaaa/bbbb/cccc\a\x1b]13;rgb:4444/5555/6666\a\x1b]14;rgb:7777/8888/9999\a\x1b]19;rgb:7777/8888/9999\a\x1b]5;0;rgb:4444/5555/6666\a" +
			"\x1b]4;1;rgb:0101/0202/0303\a\x1b]4;1;rgb:1111/2222/3333\a"},
	{name: "the main screen's rows are there behind the alternate one, and nowhere once that is left", tier: Tier2,
		in: "a\x1b]8;;u\ab\x1b]8;;\a\r\nabcdefghijk\x1b[?1049h\x1b[Halt", screen: []string{"alt"}, cursor: [2]int{3, 0},
		check: func(t *testing.T, k core.Core) {
			reads := func(want string) {
				t.Helper()
				b := backs(k) // from the row ahead of its first to the one behind its last
				if got := strings.Join(text(b.cells, 10, named(k)), "|") + fmt.Sprintf(" %b %b %d", b.wraps, b.planes, b.extras[11].Link); got != want {
					t.Errorf("behind the screen lies %s, want %s", got, want)
				}
			}
			reads("|ab|abcdefghij|k [100] [10] 1")
			k.Feed([]byte("\x1b[?1049l"))
			reads(" [0] [0] 0")
		}},
	{name: "the cursor's color is in the state, until it is given back or all is reset", tier: Tier2, in: "\x1b]12;#102030\a\x1b]10;#fff\a",
		check: func(t *testing.T, k core.Core) {
			for _, w := range []struct {
				in    string
				color uint32
			}{{"", 0x102030}, {"\x1b]10;?\a\x1b[!p\x1b]104\a", 0x102030}, {"\x1b]11;#1;#abcdef\a", 0xabcdef}, {"\x1b]112\a", 0}, {"\x1b]12;#123456\a", 0x123456}, {"\x1bc", 0}} {
				if k.Feed([]byte(w.in)); w.color != 0 {
					w.color |= 1 << 24
				}
				if got := k.State().CursorColor; got != w.color {
					t.Errorf("behind %q the cursor's color is %#x, want %#x", w.in, got, w.color)
				}
			}
		}},
	{name: "whether the terminal is dark or light is asked for, and told a program that asked to be as its colors change", tier: Tier2,
		colors: []uint32{257: 1<<24 | 0x1e1e2e}, in: "\x1b[?996n\x1b[?2031$p\x1b[?2031h\x1b[?2031$p\x1b]11;#fff\a\x1b[?996n",
		check: func(t *testing.T, k core.Core) {
			const dark, light = "\x1b[?997;1n", "\x1b[?997;2n"
			replied(dark+"\x1b[?2031;2$y\x1b[?2031;1$y"+dark)(t, k)
			white, gray := []uint32{257: 1<<24 | 0xffffff}, uint32(1<<24|0x7f7f7f)
			for i, own := range []struct {
				p    []uint32
				told string
			}{{[]uint32{257: 1<<24 | 0x1e1e2e}, ""}, {white, light}, {white, ""}, {append([]uint32{1<<24 | 1}, white[1:]...), light}, {white, light},
				{append(slices.Clip(white), 1<<24|0x112233), ""}, {[]uint32{257: gray}, dark}, {[]uint32{257: gray + 0x000100}, light}, {nil, dark}, {[]uint32{270: 1 << 24}, ""}} {
				if k.Own(own.p, uint8(i)&core.MayCopy); string(k.Replies(nil)) != own.told {
					t.Errorf("colors told the %d-th time are not reported as %q", i+1, own.told)
				}
			}
			k.Feed([]byte("\x1b[?2031s\x1b[?2031l"))
			k.Own(white, 0)
			replied("")(t, k)
			k.Feed([]byte("\x1b[?2031r"))
			k.Own(nil, 0)
			replied(dark)(t, k)
			k.Feed([]byte("\x1bc"))
			k.Own(white, 0)
			replied("")(t, k)
		}},
	{name: "colors told anew are all there are, and none the program set is another", tier: Tier2,
		colors: []uint32{1: 1<<24 | 0x112233, 257: 1<<24 | 0x778899}, in: "\x1b]4;1;?\a\x1b]10;#010203\a", check: func(t *testing.T, k core.Core) {
			k.Own([]uint32{1<<24 | 0xaabbcc}, 0)
			k.Feed([]byte("\x1b]4;0;?;1;?\a\x1b]10;?;?\a"))
			replied("\x1b]4;1;rgb:1111/2222/3333\a\x1b]4;0;rgb:aaaa/bbbb/cccc\a\x1b]4;1;"+rgb(color.Xterm256(1))+"\a\x1b]10;rgb:0101/0202/0303\a\x1b]11;"+rgb(ownColor(257))+"\a")(t, k)
			if p := k.Palette(nil); p[256] != 1<<24|0x010203 || p[0] != 0 || k.State().Colors != 1 {
				t.Errorf("the program set 1 color, and the core has %d set, %#x and %#x", k.State().Colors, p[256], p[0])
			}
		}},

	// Selections
	{name: "a selection is set: the clipboard by c or none named, the primary by p or s", tier: Tier2,
		in: "\x1b]52;c;aGVsbG8=\a\x1b]52;p;d29ybGQ\a\x1b]52;;Ym90aA==\x1b\\\x1b]52;s;c2VsZWN0\a\x1b]52;cp;dHdv\a\x1b]52;q0;eA==\a",
		check: all(selected(core.SelClipboard, "two", 5), selected(core.SelPrimary, "two", 5),
			state(core.State{Copies: 5}, func(s *core.State) { *s = core.State{Copies: s.Copies} }))},
	{name: "a selection is set by an OSC of 1 MiB at most, and one longer sets nothing", tier: Tier2,
		check: func(t *testing.T, k core.Core) {
			text := strings.Repeat("0123456789abcdef", 300<<10/16)
			k.Feed([]byte("\x1b]52;c;" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"))
			k.Feed([]byte("\x1b]52;c;" + strings.Repeat("eHl6", 1<<20/4) + "\a"))
			if got, at := k.Clipboard(nil, core.SelClipboard); string(got) != text || at != 1 || k.State().Copies != 1 {
				t.Errorf("the clipboard holds %d bytes put at %d, %d set in all; want %d at 1, once", len(got), at, k.State().Copies, len(text))
			}
		}},
	{name: "a question for a selection is answered at once by nothing, and data that is no base64 empties one", tier: Tier2,
		in:    "\x1b]52;c;aGVsbG8=\a\x1b]52;c;?\a\x1b[5n\x1b]52;p;?\x1b\\\x1b]52;s0;?\a\x1b]52;;?\a\x1b]52;7;?\a\x1b]52;p;aGk=\a\x1b]52;p;aGVsbG8!\a",
		check: all(replied("\x1b]52;c;\a\x1b[0n\x1b]52;p;\x1b\\\x1b]52;s;\a\x1b]52;c;\a"), selected(core.SelClipboard, "hello", 1), selected(core.SelPrimary, "", 3), asks(0, 0))},
	{name: "a program that may ask for a selection is answered what the core is given for its question, once", tier: Tier2, may: core.MayPaste,
		in: "\x1b]52;c;?\a\x1b]52;q;?\a\x1b]52;ps;?\x1b\\\x1b]52;0s;?\a", check: func(t *testing.T, k core.Core) {
			all(replied(""), asks(3, 0b011))(t, k)
			for _, a := range []struct {
				n    uint32
				with string
			}{{2, "hello"}, {2, "again"}, {0, "none"}, {4, "none"}, {3, ""}, {1, "\x1b\r"}} {
				k.Answer(a.n, []byte(a.with))
			}
			replied("\x1b]52;p;aGVsbG8=\x1b\\\x1b]52;s;\a\x1b]52;c;Gw0=\a")(t, k)
			k.Feed([]byte(strings.Repeat("\x1b]52;c;?\a", 7)))
			for _, n := range []uint32{2, 3, 10} {
				k.Answer(n, []byte{byte(n)})
			}
			replied("\x1b]52;c;Cg==\a")(t, k) // 2 is past the last eight, and 3 was answered
			k.Answer(9, make([]byte, 1<<20+1))
			k.Answer(8, make([]byte, 1<<20))
			if got := k.Replies(nil); !strings.HasPrefix(string(got), "\x1b]52;c;\a\x1b]52;c;AAAA") || len(got) != 16+(1<<20+2)/3*4 {
				t.Errorf("what is past 1 MiB, and what is that long, are answered by %d bytes, %.40q", len(got), got)
			}
		}},

	// Links and underline colors
	{name: "a link covers the cells written while it is open", tier: Tier2,
		in:     "a\x1b]8;;http://a.example/x\x1b\\bc\x1b]8;;\x1b\\d\x1b]8;id=k;file:///etc\aé漢\x1b]8;;\ae",
		screen: []string{"abcdé漢e"}, cursor: [2]int{8, 0}, check: linked(0, ".aa.bbb.", "http://a.example/x", "file:///etc")},
	{name: "an id given again with its URI names the same link, and a URI alone a new one", tier: Tier2,
		in:     "\x1b]8;id=1;u\ax\x1b]8;;\ay\x1b]8;id=1;u\az\x1b]8;;u\aa\x1b]8;;u\ab\x1b]8;id=2;u\ac\x1b]8;id=1;v\ad\x1b]8;;\a",
		screen: []string{"xyzabcd"}, cursor: [2]int{7, 0}, check: linked(0, "a.abcde", "u", "u", "u", "u", "v")},
	{name: "an OSC 8 opens no link past its bounds: a URI past 2,048 bytes, or one cut where the string passes 4,096", tier: Tier2,
		check: func(t *testing.T, k core.Core) {
			k.Feed([]byte("\x1b]8;;" + strings.Repeat("a", 2048) + "\aw\x1b]8;;" + strings.Repeat("a", 2049) + "\ax\x1b]8;k=" +
				strings.Repeat("p", 4000) + ";" + strings.Repeat("u", 200) + "\ay\x1b]8;;\a"))
			linked(0, "a..", strings.Repeat("a", 2048))(t, k)
		}},
	{name: "a link's id past 250 bytes names no link but its own", tier: Tier2,
		in:     "\x1b]8;id=" + strings.Repeat("i", 251) + ";u\ax\x1b]8;id=" + strings.Repeat("i", 251) + ";u\ay\x1b]8;;\a",
		screen: []string{"xy"}, cursor: [2]int{2, 0}, check: linked(0, "ab", "u", "u")},
	{name: "a pair a rune breaks takes its link from the half it erases", tier: Tier2,
		in:     "\x1b]8;;u\a漢字\x1b]8;;\a\x1b[1;2Ha\x1b[1;3Hb",
		screen: []string{" ab"}, cursor: [2]int{3, 0}, check: linked(0, "...."),
		apart: "tmux leaves a wide rune under ASCII written over its spacer"},
	{name: "a cell the emoji selector widens holds its extra in both columns", tier: Tier2, in: "\x1b]8;;u\a\u2764\ufe0f\x1b]8;;\ax",
		screen: []string{"\u2764\ufe0fx"}, cursor: [2]int{3, 0}, check: linked(0, "aa........", "u"),
		apart: "tmux's capture shows the second column of a cell the selector widened as a space"},
	{name: "a row a scroll brings in holds no extra, though it held a link in history", tier: Tier2,
		in: "\x1b]8;;u\aab\x1b]8;;\a" + strings.Repeat("\r\n", 13), cursor: [2]int{0, 3}, check: func(t *testing.T, k core.Core) {
			if p := k.Planes(nil, -8, 12); p[0] != 0 {
				t.Errorf("rows that may hold an extra are %b, want none", p)
			}
		}},
	{name: "the alternate screen cut narrower and widened again holds no link past the cut", tier: Tier2,
		in: "\x1b[?1049h\x1b]8;;u\aabcdef漢\x1b]8;;\a", resize: [2]int{7, 4}, screen: []string{"abcdef"}, cursor: [2]int{6, 0},
		check: all(linked(0, "aaaaaa.", "u"), reflowed(10, 4, 0, "abcdef"), linked(0, "aaaaaa....", "u")),
		apart: "tmux keeps on the alternate screen a pair its edge splits"},
	{name: "a link's number is never another's: numbers only go up", tier: Tier2, in: "\x1b]8;;first\ax\x1b]8;;\a",
		screen: []string{"x"}, cursor: [2]int{1, 0}, check: func(t *testing.T, k core.Core) {
			first, last := extras(k, 0)[0].Link, extras(k, 0)[0].Link
			for i := range 3000 {
				k.Feed(fmt.Appendf(nil, "\x1b]8;;u%d\a\x1b[2;1Hy\x1b]8;;\a", i))
				if n := extras(k, 1)[0].Link; n <= last {
					t.Fatalf("link %d is numbered %d, after %d", i, n, last)
				} else {
					last = n
				}
			}
			if n := extras(k, 0)[0].Link; n != first {
				t.Errorf("the first link's cell holds link %d, want %d", n, first)
			}
			if got := string(k.Link(nil, first)); got != "first" && got != "" {
				t.Errorf("the first link's number names %q, want it or none", got)
			}
		}},
	{name: "an underline's color is kept where the cell is underlined", tier: Tier2,
		in:     "\x1b[58;2;1;2;3ma\x1b[4mb\x1b[59mc\x1b[58:5:9md\x1b[24me\x1b[4;58;2;4;5;6mf\x1b[0mg",
		screen: []string{"abcdefg"}, cursor: [2]int{7, 0},
		check: unders(core.Extra{}, core.Extra{Under: color.RGB{R: 1, G: 2, B: 3}, Kind: core.UnderRGB}, core.Extra{},
			core.Extra{Under: color.RGB{R: 9}, Kind: core.UnderIndex}, core.Extra{},
			core.Extra{Under: color.RGB{R: 4, G: 5, B: 6}, Kind: core.UnderRGB}, core.Extra{})},
	{name: "a cell written concealed says so beside its rune and its link, and no underline's color, wherever it goes", tier: Tier2,
		in:     "\x1b[58;5;3m\x1b[8ma\x1b[4mb漢\x1b7\x1b[28mc\x1b[8;24md\x1b[0me\x1b8f\x1b[mg\x1b]8;;u\a\x1b[8mh\x1b]8;;\a\x1b[1;1;1;2;24$r\x1b[1;1H\x1b[@",
		screen: []string{" ab漢fgh"}, cursor: [2]int{0, 0},
		check: all(unders(core.Extra{}, concealed, concealed, concealed, concealed, concealed, core.Extra{}, concealed), linked(0, ".......a", "u")), apart: noAreas},
	{name: "what is concealed is the pen's: SGR 0 and 28, DECSTR and RIS end it, DECSC keeps it and a report has it", tier: Tier2,
		in:     "\x1b[8;1ma\x1bP$qm\x1b\\\x1b[1;1;1;1#|\x1b7\x1b[0mb\x1bP$qm\x1b\\\x1b[1;1;1;2#|\x1b8\x1b[Cc\x1b[28md\x1b[8m\x1b[!pe\x1b[8;4;58:5:9m\x1bP$qm\x1b\\\x1b[28m\x1bP$qm\x1b\\",
		screen: []string{"abcde"}, cursor: [2]int{5, 0}, replies: "\x1bP1$r0;1;8m\x1b\\\x1b[0;1;8m\x1bP1$r0m\x1b\\\x1b[0m\x1bP1$r0;4;8;58:5:9m\x1b\\\x1bP1$r0;4;58:5:9m\x1b\\",
		check: unders(concealed, core.Extra{}, concealed, core.Extra{}, core.Extra{}), apart: noAreas},
	{name: "rows of no link and no underline's color hold no plane, and a row erased whole none", tier: Tier2,
		in:     "\x1b[58;5;3m\x1b[1;31mab\x1b]8;;u\a\x1b]8;;\acd\r\n\x1b]8;;u\aef\x1b]8;;\a\x1b[2K",
		screen: []string{"abcd"}, cursor: [2]int{2, 1}, check: func(t *testing.T, k core.Core) {
			if p := k.Planes(nil, -8, 12); p[0] != 0 {
				t.Errorf("rows that may hold an extra are %b, want none", p)
			}
		}},
	{name: "a cell's extras move with it as cells are inserted and deleted, and go as it is erased", tier: Tier2,
		in:     "\x1b]8;;u\aabcdef\x1b]8;;\a\x1b[1;2H\x1b[2@\x1b[1;7H\x1b[P\x1b[1;4H\x1b[X",
		screen: []string{"a   cdf"}, cursor: [2]int{3, 0}, check: linked(0, "a...aaa.", "u")},
	{name: "a cell's extras move with it as the cells between the side margins scroll and its column moves", tier: Tier2,
		in:     "1\r\n\x1b]8;;u\aabcdefgh\x1b]8;;\a" + sides + "\x1b[S\x1b[1;4H\x1b['}",
		screen: []string{"1 c de", "ab    gh"}, cursor: [2]int{3, 0},
		check: all(linked(0, "..a.aa..", "u"), linked(1, "aa....aa", "u")), apart: noSides},
	{name: "a pair the right margin cuts takes its link with it, and a cell brought in there holds none", tier: Tier2,
		in:     "\x1b]8;;u\aabc漢字e\r\nabc漢字e\r\nabcdefgh\x1b]8;;\a" + sides + "\x1b[1;3H\x1b[2@\x1b[2;3H\x1b[P\x1b[3;3H\x1b[P",
		screen: []string{"ab  c  e", "ab漢   e", "abdef gh"}, cursor: [2]int{2, 2},
		check: all(linked(0, "aa..a..a", "u"), linked(1, "aaaa...a", "u"), linked(2, "aaaaa.aa", "u")), apart: noSides},
	{name: "DECALN's cells hold no extra, nor the next written where it took the pen's underline off", tier: Tier2,
		in:     "\x1b[4;58;5;3ma\x1b#8b",
		screen: []string{"bEEEEEEEEE", "EEEEEEEEEE", "EEEEEEEEEE", "EEEEEEEEEE"}, cursor: [2]int{1, 0}, check: unders(core.Extra{}, core.Extra{})},
	{name: "a rectangle is filled with the pen's link or none, and a pair it cuts keeps none", tier: Tier2,
		in:     "\x1b]8;;u\aabcd\x1b]8;;\a\x1b[88;1;2;1;3$x\x1b]8;;v\a\x1b[89;2;2;2;3$x\r\n\n漢字\x1b]8;;\a\x1b[88;3;2;3;3$x",
		screen: []string{"aXXd", " YY", " XX"}, cursor: [2]int{4, 2},
		check: all(linked(0, "a..a", "u"), linked(1, ".aa.", "v"), linked(2, "....")), apart: noAreas},
	{name: "an underline's color goes as DECCARA takes the underline off, and stays as it changes another attribute", tier: Tier2,
		in:     "\x1b[4;58;5;3mabc\x1b[0m\x1b[1;1;1;1;24$r\x1b[1;2;1;2;1$r",
		screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: unders(core.Extra{}, core.Extra{Under: color.RGB{R: 3}, Kind: core.UnderIndex}, core.Extra{Under: color.RGB{R: 3}, Kind: core.UnderIndex}),
		apart: noAreas},
	{name: "a rectangle is copied with its cells' extras or none, and no erased half of a pair keeps its own", tier: Tier2,
		in: "\x1b]8;;u\aab\x1b]8;;\acd\r\nefgh\r\n\x1b]8;;v\aijkl\r\n漢字仮\x1b]8;;\a" +
			"\x1b[2;2;2;3;;3;2$v\x1b[1;1;1;4;;2;3$v\x1b[4;2;4;3;;4;8$v\x1b[1;4;1;4;;4;2$v\x1b[1;4;1;4;;4;3$v",
		screen: []string{"abcd", "efabcd", "ifgl", " dd 仮"}, cursor: [2]int{6, 3},
		check: all(linked(0, "aa..", "u"), linked(1, "..aa..", "u"), linked(2, "a..a", "v"), linked(3, "....aa...", "v")),
		apart: noAreas},

	// History, and the key protocol's flags by screen
	{name: "history is erased by ED 3, the screen kept", tier: Tier2, in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\x1b[3J",
		screen: []string{"3", "4", "5", "6"}, cursor: [2]int{1, 3},
		check: all(history(2), state(core.State{Lines: 2}, scrollback))},
	{name: "each screen keeps its key protocol's flags, the alternate's anew each time it shows", tier: Tier2,
		in:      "\x1b[>1u\x1b[?1049h\x1b[?u\x1b[>4u\x1b[?u\x1b[?1049l\x1b[?u\x1b[?1049h\x1b[?u\x1b[?1049l",
		replies: "\x1b[?0u\x1b[?4u\x1b[?1u\x1b[?0u"},
	{name: "answers wait to be taken up to 2 MiB, and are answered again once they are", tier: Tier2,
		in: "\x1b[38;2;255;255;255m", check: func(t *testing.T, k core.Core) {
			k.Feed([]byte(strings.Repeat("\x1bP$qm\x1b\\", 100000)))
			got := k.Replies(nil)
			if one := len("\x1bP1$r0;38:2::255:255:255m\x1b\\"); len(got) > 2<<20 || len(got) <= 2<<20-one || len(got)%one != 0 {
				t.Errorf("100,000 questions are answered with %d bytes, want whole answers up to 2 MiB", len(got))
			}
			if k.Feed([]byte("\x1b[5n")); string(k.Replies(nil)) != "\x1b[0n" {
				t.Error("a question once the answers are taken is not answered")
			}
		}},

	// A resize that changes the width
	{name: "a line that wraps is cut anew narrower, history taking what the screen cannot hold", tier: Tier2,
		in: "abcdefghij12345", resize: [2]int{5, 4}, screen: []string{"fghij", "12345"}, cursor: [2]int{4, 1},
		check: history(0, "abcde")},
	{name: "rows that wrap are joined wider, history coming back onto the screen", tier: Tier2, cols: 5, rows: 4,
		in: "abcdefghij12345", resize: [2]int{10, 4}, screen: []string{"abcdefghij", "12345"}, cursor: [2]int{5, 1},
		check: history(0)},
	{name: "history is reflowed with the screen", tier: Tier2, cols: 5, rows: 2, in: "abcdefghij\r\nx",
		resize: [2]int{10, 2}, screen: []string{"abcdefghij", "x"}, cursor: [2]int{1, 1}, check: history(0)},
	{name: "blank rows below the cursor stay lines of their own", tier: Tier2, in: "abcdefghij", resize: [2]int{5, 4},
		screen: []string{"fghij"}, cursor: [2]int{4, 0}, check: history(0, "abcde")},
	{name: "a wide rune that does not fit at a row's end goes whole to the next", tier: Tier2, in: "abcd漢字ef",
		resize: [2]int{5, 4}, screen: []string{"f"}, cursor: [2]int{1, 0},
		check: all(history(0, "漢字e", "abcd"), pairs(-1, "wsws."), reflowed(10, 4, 0, "abcd漢字ef"), pairs(0, "....wsws.."))},
	{name: "the padding a wide rune leaves as it wraps joins back with no gap", tier: Tier2, cols: 5, rows: 4,
		in: "abcd漢", resize: [2]int{10, 4}, screen: []string{"abcd漢"}, cursor: [2]int{6, 0}, check: pairs(0, "....ws")},
	{name: "the padding of a row that history holds joins back with no gap", tier: Tier2, cols: 5, rows: 2,
		in: "abcd漢字\r\n1\r\n2", resize: [2]int{10, 2}, screen: []string{"1", "2"}, cursor: [2]int{1, 1}, check: history(0, "abcd漢字")},
	{name: "a cell erased where a wide rune found the row full is no padding", tier: Tier2,
		in: "0123456789\x1b[1;10H漢\x1b[1;1H\x1b[P", resize: [2]int{13, 4}, screen: []string{"123456789 漢"}, cursor: [2]int{0, 0}},
	{name: "a row a line wraps again ends with no padding", tier: Tier2, cols: 5, rows: 4,
		in: "abcd漢\x1b[1;5Hxy\x1b[1;1H\x1b[P", resize: [2]int{10, 4}, screen: []string{"bcdx y"}, cursor: [2]int{0, 0}},
	{name: "a resize narrower and shorter takes the rows below the cursor's off, and those above to history", tier: Tier2,
		in: "1\r\n2\r\n3\r\n4\x1b[3;1H", resize: [2]int{5, 2}, screen: []string{"2", "3"}, cursor: [2]int{0, 1},
		check: history(0, "1")},
	{name: "a resize narrower and shorter moves the screen up by the rows it lost, once", tier: Tier2, cols: 10, rows: 6,
		in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n$ ", resize: [2]int{6, 4}, screen: []string{"6", "7", "8", "$"}, cursor: [2]int{2, 3},
		check: all(history(0, "5", "4", "3", "2", "1"), reflowed(10, 6, 3, "1", "2", "3", "4", "5", "6", "7", "8", "$"))},
	{name: "a resize wider and shorter takes the blank rows below the cursor off, and nothing to history", tier: Tier2, cols: 10, rows: 6,
		in: "1\r\n2\r\n$ ", resize: [2]int{14, 4}, screen: []string{"1", "2", "$"}, cursor: [2]int{2, 2}, check: history(0)},
	{name: "a full history loses no line that a resize wider and shorter makes room for", tier: Tier2, cols: 5, rows: 4,
		in: "1abcdef\r\n2abcdef\r\n3abcdef\r\n4abcdef\r\n5abcdef\r\n6\r\n$ ", resize: [2]int{10, 2}, screen: []string{"6", "$"},
		cursor: [2]int{2, 1}, check: history(0, "5abcdef", "4abcdef", "3abcdef", "2abcdef", "1abcdef")},
	{name: "the rows below the cursor's that a shorter screen takes off stay where the reflow leaves them room", tier: Tier2,
		in: "abcdefghijklmnopqrstuv\x1b[2;1H", resize: [2]int{8, 2}, screen: []string{"ijklmnop", "qrstuv"}, cursor: [2]int{2, 0},
		check: history(0, "abcdefgh"), apart: "tmux takes them off before it reflows, cutting the cursor's line"},
	{name: "a wrap pending on a row that goes on stays before the next row's first rune as the rows below leave", tier: Tier2,
		in: "abcdefghijk\x1b[1;10Hj", resize: [2]int{5, 1}, screen: []string{"k"}, cursor: [2]int{0, 0},
		check: history(0, "fghij", "abcde"), apart: "tmux takes the next row off before it reflows"},
	{name: "a taller screen's new rows are no lines of the reflow, and send nothing to history", tier: Tier2, cols: 10, rows: 3,
		in: "abcdefghij\r\n$ ", resize: [2]int{5, 5}, screen: []string{"abcde", "fghij", "$"}, cursor: [2]int{2, 2}, check: history(0),
		apart: "tmux counts them as lines, and scrolls text off for them"},
	{name: "a cursor saved before the screen was made shorter is on its last row as the main screen is next reflowed", tier: Tier2,
		in: "1\r\n2\r\n3\r\n4\x1b7", resize: [2]int{10, 2}, then: "\x1b[?47h", cursor: [2]int{1, 1},
		check: resized(5, 3, "\x1b[?1049l", []string{"2", "3", "4"}, 1, 2)},
	{name: "a cursor past its row's text goes to its line's end", tier: Tier2, in: "ab\x1b[1;8H", resize: [2]int{5, 4},
		screen: []string{"ab"}, cursor: [2]int{2, 0}},
	{name: "a cursor at its line's end stays there, its wrap pending where its row fills", tier: Tier2,
		in: "abcdefghij", resize: [2]int{12, 4}, then: "X", screen: []string{"abcdefghijX"}, cursor: [2]int{11, 0}},
	{name: "a cursor at the end of a row a reflow fills wraps at the next rune", tier: Tier2,
		in: "abcdefghij", resize: [2]int{5, 4}, then: "X", screen: []string{"fghij", "X"}, cursor: [2]int{1, 1}},
	{name: "the cursor's row stays on the screen where what follows it outgrows the screen", tier: Tier2, cols: 20, rows: 4,
		in: "x\r\nzzzzzzzzzzzzzzzzzzzz\r\nyyyyyyyyyyyyyyyyyyyy\x1b[2;2H", resize: [2]int{5, 4},
		screen: []string{"x", "zzzzz", "zzzzz", "zzzzz"}, cursor: [2]int{1, 1},
		apart: "tmux leaves the cursor's line in history when what follows it outgrows the screen"},
	{name: "the alternate screen is cut, and the main one behind it reflowed with the cursor it puts back", tier: Tier2,
		in: "abcdefghij123\x1b[?1049h\x1b[2;1Halt0123456", resize: [2]int{5, 4}, then: "\x1b[?1049lX",
		screen: []string{"fghij", "123X"}, cursor: [2]int{4, 1}},
	{name: "a reflow takes a cell's extras with it", tier: Tier2, in: "ab\x1b]8;;u\acdefghij12\x1b]8;;\a345",
		resize: [2]int{5, 4}, screen: []string{"fghij", "12345"}, cursor: [2]int{4, 1},
		check: all(linked(-1, "..aaa", "u"), linked(0, "aaaaa", "u"), linked(1, "aa...", "u"), reflowed(20, 4, 0, "abcdefghij12345"),
			linked(0, "..aaaaaaaaaa...", "u"))},
	{name: "a reflow never splits a pair, and history keeps the pairs its lines left with", tier: Tier2,
		in: "ab漢def\r\n\r\n\r\n\r\nab漢cd", screen: []string{"", "", "", "ab漢cd"}, cursor: [2]int{6, 3},
		check: all(reflowed(3, 4, 1, "", "", "ab", "漢c", "d"), pairs(2, "ws."), reflowed(10, 4, 1, "ab漢def", "", "", "", "ab漢cd"),
			reflowed(12, 4, 1, "ab漢def", "", "", "", "ab漢cd"), func(t *testing.T, k core.Core) {
				if c := at(k, 11, 3); !shows(c, core.Cell{Attrs: terminal.AttrBgDefault}) {
					t.Errorf("the last cell is %+v, want an empty one", c)
				}
			})},

	// Rows erased whole, or replaced, under one that wraps, told by a resize wider
	{name: "a row EL, ECH or DCH takes the whole text of is no part of the line above, whatever is written on it", tier: Tier2, cols: 10, rows: 10,
		in: strings.Repeat("abcdefghijkl\r\n", 4) + "abcdefghijkl\x1b[2;1H\x1b[2Kel 2\x1b[4;1H\x1b[Kel 0\x1b[6;10H\x1b[1K\rel 1" +
			"\x1b[8;1H\x1b[10Xech\x1b[10;1H\x1b[10Pdch",
		resize: [2]int{16, 10}, screen: []string{"abcdefghij", "el 2", "abcdefghij", "el 0", "abcdefghij", "el 1", "abcdefghij", "ech", "abcdefghij", "dch"},
		cursor: [2]int{3, 9}},
	{name: "a row erased in part, or whole in two parts, is still its line's", tier: Tier2, cols: 10, rows: 4,
		in:     "abcdefghijkl\r\nabcdefghijkl\x1b[2;1H\x1b[9XXY\x1b[4;5H\x1b[1K\x1b[K\rXY",
		resize: [2]int{16, 4}, screen: []string{"abcdefghijXY", "abcdefghijXY"}, cursor: [2]int{12, 1}},
	{name: "the rows below ED 0's first column are no part of the line above", tier: Tier2,
		in: "abcdefghijkl\r\nz\x1b[2;1H\x1b[JXY", resize: [2]int{16, 4}, screen: []string{"abcdefghij", "XY"}, cursor: [2]int{2, 1}},
	{name: "a first row ED 1 erases whole is no part of history's newest line", tier: Tier2,
		in: "abcdefghijkl\r\n2\r\n3\r\n4\x1b[2;1H\x1b[1J\x1b[1;1HXY", resize: [2]int{16, 4}, screen: []string{"XY", "", "3", "4"},
		cursor: [2]int{2, 0}, check: history(0, "abcdefghij")},
	{name: "a line goes on from history in the screen's first row as a margin sends its rows there", tier: Tier2,
		in: "abcdefghijklmnopqrstuvw\x1b[1;3r\x1b[3;1H\n", resize: [2]int{26, 4}, screen: []string{"abcdefghijklmnopqrstuvw"}, cursor: [2]int{0, 1},
		check: history(0)},
	{name: "a line goes on from history in the main screen's first row, whatever the alternate one erases", tier: Tier2,
		in:     "abcdefghijklmnopqrstuvw\r\n2\r\n3\x1b[?1049h\x1b[2J\x1b[H\x1b[2Kalt\x1b[?1049l",
		resize: [2]int{26, 4}, screen: []string{"abcdefghijklmnopqrstuvw", "2", "3"}, cursor: [2]int{1, 2}, check: history(0),
		apart: "tmux's alternate screen lies in the main one's rows, and ends history's newest line"},
	{name: "history's newest line ends as the screen is erased whole, though what goes on from it is protected", tier: Tier2,
		in:     "abcdefghij\x1b[1\"qkl\x1b[\"q\r\n2\r\n3\r\n4\x1b[?2J",
		resize: [2]int{16, 4}, screen: []string{"kl"}, cursor: [2]int{0, 3}, check: history(0, "abcdefghij"), apart: noGuard},
	{name: "a row inserted under a line's first, or one that moves there as its second is deleted, is no part of it", tier: Tier2, cols: 10, rows: 5,
		in:     "abcdefghijkl\r\nABCDEFGHIJKL\r\nz\x1b[4;1H\x1b[LXY\x1b[2;1H\x1b[M",
		resize: [2]int{16, 5}, screen: []string{"abcdefghij", "ABCDEFGHIJ", "XY", "KL"}, cursor: [2]int{0, 1}},
	{name: "a row scrolled in at the top margin is no part of the line above it", tier: Tier2,
		in: "abcdefghijkl\r\nz\x1b[2;4r\x1b[2;1H\x1bMXY", resize: [2]int{16, 4}, screen: []string{"abcdefghij", "XY", "kl", "z"}, cursor: [2]int{2, 1}},
	{name: "a row left blank under a line stays one of its own on a new width, and the screen is the one it was on the old", tier: Tier2,
		in: "abcdefghijkl\r\nz\x1b[2;1H\x1b[2K\x1b[3;2H", resize: [2]int{16, 4}, undone: true, screen: []string{"abcdefghij", "", "z"}, cursor: [2]int{1, 2},
		check: resized(16, 4, "", []string{"abcdefghij", "", "z"}, 1, 2)},
	{name: "the cell a wide rune left free as it wrapped stays, once another rune is written where that one went", tier: Tier2, cols: 5, rows: 4,
		in: "1\r\n2\r\n3\r\n4\r\nabcd漢\x1b[4;1Hx", resize: [2]int{10, 4}, undone: true, screen: []string{"3", "4", "abcd", "x"}, cursor: [2]int{1, 3},
		check: resized(10, 4, "", []string{"2", "3", "4", "abcd x"}, 6, 3), apart: "tmux takes the cell out, and x with it to the row above for good"},

	// A resize that makes the screen taller alone
	{name: "a taller screen brings history's newest lines back above, the cursor's row going down with them", tier: Tier2,
		in: sixLines, resize: [2]int{10, 6}, screen: []string{"2", "3", "4", "5", "6", "$"}, cursor: [2]int{2, 5}, check: history(0, "1")},
	{name: "a history of fewer lines than the rows gained comes back whole, blank rows below", tier: Tier2,
		in: sixLines, resize: [2]int{10, 9}, screen: []string{"1", "2", "3", "4", "5", "6", "$"}, cursor: [2]int{2, 6}, check: history(0)},
	{name: "a full history gives its newest lines back, and fills again after its oldest", tier: Tier2,
		in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n11\r\n12\r\n13\r\n14\r\n15", resize: [2]int{10, 7}, then: "\r\n16\r\n17\r\n18\r\n19",
		screen: []string{"13", "14", "15", "16", "17", "18", "19"}, cursor: [2]int{2, 6},
		check: history(4, "12", "11", "10", "9", "8", "7", "6", "5")},
	{name: "a screen made shorter and taller again is the one it was", tier: Tier2,
		in: sixLines, resize: [2]int{10, 2}, undone: true, screen: []string{"4", "5", "6", "$"}, cursor: [2]int{2, 3}, check: history(0, "3", "2", "1")},
	{name: "lines that scroll off a shorter screen come back as those it sent off do", tier: Tier2,
		in: sixLines, resize: [2]int{10, 2}, then: "\r\n7\r\n$ ", undone: true, screen: []string{"6", "$", "7", "$"}, cursor: [2]int{2, 3},
		check: history(0, "5", "4", "3", "2", "1")},
	{name: "lines come back above the blank rows below the cursor, an erase that began past the first cell keeping none", tier: Tier2,
		in: blankBelow, resize: [2]int{10, 6}, screen: []string{"2", "3", "4", "$"}, cursor: [2]int{2, 3}, check: history(0, "1")},
	{name: "the rows a shorter screen lost below the cursor come back blank, and past its height the lines before", tier: Tier2,
		in: blankBelow, resize: [2]int{10, 1}, then: "\r\na", undone: true, screen: []string{"4", "$", "a"}, cursor: [2]int{1, 2},
		check: all(history(0, "3", "2", "1"), resized(10, 6, "", []string{"2", "3", "4", "$", "a"}, 1, 4)),
		apart: "tmux brings older lines back in place of the rows it took off below the cursor"},
	{name: "a screen made shorter twice is at each height the one it was", tier: Tier2, cols: 10, rows: 6,
		in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\x1b[4;1H\x1b[J$ ", resize: [2]int{10, 5}, screen: []string{"4", "5", "6", "$"}, cursor: [2]int{2, 3},
		check: all(resized(10, 2, "", []string{"6", "$"}, 2, 1), resized(10, 5, "", []string{"4", "5", "6", "$"}, 2, 3),
			resized(10, 6, "", []string{"4", "5", "6", "$"}, 2, 3), resized(10, 8, "", []string{"2", "3", "4", "5", "6", "$"}, 2, 5))},
	{name: "the rows lost below the cursor and filled since hold no line back", tier: Tier2,
		in: blankBelow, resize: [2]int{10, 1}, then: "\r\na\r\nb\r\nc\r\n$ ", undone: true, screen: []string{"a", "b", "c", "$"}, cursor: [2]int{2, 3},
		check: all(history(0, "$", "4", "3", "2", "1"), resized(10, 7, "", []string{"3", "4", "$", "a", "b", "c", "$"}, 2, 6))},
	erasedWhole("ED 2", "\x1b[2J"),
	erasedWhole("ED 0 from the first cell", "\x1b[J"),
	erasedWhole("a full reset", "\x1bc"),
	{name: "the alternate screen made taller brings nothing back", tier: Tier2, in: sixLines + "\x1b[?1049h\x1b[Halt",
		resize: [2]int{10, 6}, screen: []string{"alt"}, cursor: [2]int{3, 0}},
	{name: "the main screen behind the alternate one brings its lines back, whatever that one erased", tier: Tier2,
		in: sixLines + "\x1b[?1049h\x1b[2J\x1b[H\x1b[J", resize: [2]int{10, 6}, then: "\x1b[?1049l",
		screen: []string{"2", "3", "4", "5", "6", "$"}, cursor: [2]int{2, 5}, check: history(0, "1")},
	{name: "a wider and taller screen brings back none of a line that left it before it was erased, nor a taller one after", tier: Tier2,
		in: strings.Repeat("abcdefghij", 6) + "\x1b[H\x1b[2Ja\r\n$ ", resize: [2]int{12, 6}, screen: []string{"a", "$"}, cursor: [2]int{2, 1},
		check: all(history(0, "cdefghij", "abcdefghijab"), resized(12, 8, "", []string{"a", "$"}, 2, 1))},
	{name: "a row a reflow leaves free on a screen erased whole stays blank", tier: Tier2, cols: 5, rows: 4,
		in: "1\r\n2\r\n3\r\n4\r\n5\r\n6\x1b[H\x1b[2Jabcdefghij\r\n$ ", resize: [2]int{10, 4}, screen: []string{"abcdefghij", "$"}, cursor: [2]int{2, 1},
		check: history(0, "2", "1"), apart: "tmux brings a line from before the erase back into it"},
	{name: "a narrower and shorter screen sends off lines written since it was erased, and a taller one brings those back", tier: Tier2,
		in: sixLines + "\x1b[H\x1b[2Jabcdefgh\r\n$ ", resize: [2]int{4, 1}, screen: []string{"$"}, cursor: [2]int{2, 0},
		check: all(history(0, "efgh", "abcd", "3", "2", "1"), resized(4, 6, "", []string{"abcd", "efgh", "$"}, 2, 2))},
	{name: "a new width forgets the rows lost below the cursor before it", tier: Tier2, cols: 10, rows: 12,
		in:     "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n11\r\n12\r\n13\r\n14\r\n15\x1b[3;1H\x1b[J$ ",
		resize: [2]int{10, 2}, screen: []string{"5", "$"}, cursor: [2]int{2, 1},
		check: all(resized(9, 2, "\x1b[A", []string{"5", "$"}, 2, 0), resized(9, 1, "", []string{"5"}, 2, 0),
			resized(9, 5, "", []string{"2", "3", "4", "5"}, 2, 3))},
	{name: "a cell is told where a new width has taken it, one past its row's text as the end of that, and one there never was as none", tier: Tier2,
		cols: 8, rows: 2, in: "abcdefghijkl\r\nmno\r\npq字rstuvw\r\n$ ", screen: []string{"vw", "$"}, cursor: [2]int{2, 1},
		check: func(t *testing.T, k core.Core) {
			was := k.State().Lines
			k.Resize(5, 2) // abcde fghij kl mno pq字r and on the screen stuvw and $
			told := func(y, x int, want core.Place, is uint8) {
				t.Helper()
				if at, got := where(k, was, y, x, 1); at != want || got != is {
					t.Errorf("cell %d of row %d is told at %v, %d, want %v, %d", x, y, at, got, want, is)
				}
			}
			for _, c := range []struct{ y, x, toY, toX int }{{-4, 0, -5, 0}, {-4, 7, -4, 2}, {-3, 0, -4, 3}, {-3, 3, -3, 1}, {-3, 6, -3, 2}, {-4, 99, -4, 3}, {-2, 1, -2, 1}, {-1, 2, -1, 2}, {-1, 5, 0, 0}, {0, 0, 0, 3}, {1, 0, 1, 0}} {
				told(c.y, c.x, core.Place{Y: int32(c.toY), X: int32(c.toX)}, core.WhereFound)
			}
			told(-5, 0, core.Place{}, core.WhereNone)
			told(2, 0, core.Place{}, core.WhereNone)
			was = k.State().Lines
			told(-1, 2, core.Place{Y: -1, X: 2}, core.WhereFound)
			for range 33 { // two widths each
				told(-1, 2, core.Place{Y: -1, X: 2}, core.WhereFound)
				k.Resize(11-int(k.State().Cols), 2) // 6, then 5 again
				k.Resize(11-int(k.State().Cols), 2)
			}
			told(-1, 2, core.Place{}, core.WhereNone) // the last 64 are remembered
			was = k.State().Lines + 7<<32             // which is still to come
			told(0, 0, core.Place{}, core.WhereNone)
		}},
	{name: "of a cell above the first line there is whole nothing is told, whatever is written there since", tier: Tier2,
		cols: 8, rows: 4, in: "\r\n\r\nabcdefghijklmnopqrstuvwxyz\r\n12\r\n", screen: []string{"qrstuvwx", "yz", "12", ""}, cursor: [2]int{0, 3},
		check: func(t *testing.T, k core.Core) {
			was := k.State().Lines
			k.Resize(2, 4) // history holds gh to uv, and the screen wx, yz and 12
			if at, is := where(k, was, 2, 1, 9); at != (core.Place{Y: 2, X: 1}) || is != core.WhereFound {
				t.Errorf("the 2 is told at %v, %d", at, is)
			}
			none := func() {
				t.Helper()
				if at, is := where(k, was, 1, 0, 9); is != core.WhereNone {
					t.Errorf("the y is told at %v, %d", at, is)
				}
			}
			none()
			k.Feed([]byte("\x1b[2T"))
			none()
			k.Feed([]byte("\r\n\r\n\x1b[2;1H"))
			none()
			k.Resize(2, 3)
			none()
		}},
	{name: "a cell is looked for by steps, a line written between, and one that history or ED 3 let go of is told as none", tier: Tier2,
		cols: 8, rows: 2, in: strings.Repeat("ab\r\n", 9), screen: []string{"ab", ""}, cursor: [2]int{0, 1},
		check: func(t *testing.T, k core.Core) {
			was := k.State().Lines
			k.Resize(7, 2)
			if at, is := k.Where(was, -6, 1, 1); is != core.WhereMore {
				t.Errorf("one row looked at, the cell is told at %v, %d", at, is)
			}
			k.Feed([]byte("cd\r\n")) // history's oldest row may be the end of the line that this lets go of
			for y, want := range map[int]core.Place{-6: {Y: -7, X: 1}, -7: {}, -8: {}} {
				if at, is := where(k, was, y, 1, 1); at != want || (is == core.WhereFound) != (want.X > 0) {
					t.Errorf("behind another line the cell of row %d is told at %v, %d, want %v", y, at, is, want)
				}
			}
			k.Feed([]byte("\x1b[3J"))
			if at, is := where(k, was, -6, 1, 1); is != core.WhereNone {
				t.Errorf("behind ED 3 the cell is told at %v, %d", at, is)
			}
		}},
	{name: "a look goes on though history let go of the rows that it had counted", tier: Tier2,
		cols: 4, rows: 2, in: strings.Repeat("abcdefgh\r\n", 9), screen: []string{"efgh", ""}, cursor: [2]int{0, 1}, check: letGo(8, -6, 6, -5, -3)},
	{name: "a look goes on though history let go of the row that it had come back to in a line", tier: Tier2,
		cols: 8, rows: 2, in: "abcdefghijklmnopqrstuvwx\r\nyz\r\n1\r\n", screen: []string{"1", ""}, cursor: [2]int{0, 1}, check: letGo(4, -4, 6, -2, -1)},
	{name: "a resize that changes the width or brings a line back numbers every row anew, and another keeps their numbers", tier: Tier2,
		cols: 4, rows: 2, in: "1\r\n2\r\n3\r\n4", screen: []string{"3", "4"}, cursor: [2]int{1, 1},
		check: func(t *testing.T, k core.Core) {
			k.Damage(nil)
			for _, c := range []struct {
				cols, rows, sent int
				lines            int64
			}{{5, 2, 0, anew}, {5, 3, 0, anew - 1}, {5, 2, 1, 1}} {
				old := k.State()
				k.Resize(c.cols, c.rows)
				st := k.State()
				if d, scrolled := k.Damage(nil); st.Lines != old.Lines+uint64(c.lines) || ones(d) != c.rows || scrolled != c.sent {
					t.Errorf("a resize from %d by %d to %d by %d moves the lines from %d to %d, changes rows %b and scrolls %d lines; want by %d and %d",
						old.Cols, old.Rows, c.cols, c.rows, old.Lines, st.Lines, d[0], scrolled, c.lines, c.sent)
				}
			}
		}},
}
