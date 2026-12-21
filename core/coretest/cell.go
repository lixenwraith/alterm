package coretest

import (
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// The cases of what terminal's cell holds past a rune of one column and its
// styles: strikethrough and an underline's shapes, which terminal sends, and a
// wide rune in two cells, by the width table terminal draws by
func init() { cases = append(cases, cellCases...) }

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

const strike = terminal.AttrStrikethrough

var cellCases = []kase{
	{name: "strikethrough and an underline's shapes come on and go off", cols: 12, rows: 2,
		in:     "\x1b[9ma\x1b[29mb\x1b[4:2mc\x1b[4:3md\x1b[4:4me\x1b[4:5mf\x1b[21mg\x1b[4:0mh\x1b[4:1mi\x1b[24mj",
		screen: []string{"abcdefghij"}, cursor: [2]int{10, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own | strike}, core.Cell{Rune: 'b', Attrs: own},
			core.Cell{Rune: 'c', Attrs: own | terminal.AttrUnderlineDouble}, core.Cell{Rune: 'd', Attrs: own | terminal.AttrUnderlineCurly},
			core.Cell{Rune: 'e', Attrs: own | terminal.AttrUnderlineDotted}, core.Cell{Rune: 'f', Attrs: own | terminal.AttrUnderlineDotted},
			core.Cell{Rune: 'g', Attrs: own | terminal.AttrUnderlineDouble}, core.Cell{Rune: 'h', Attrs: own},
			core.Cell{Rune: 'i', Attrs: own | under}, core.Cell{Rune: 'j', Attrs: own})},
	{name: "an underline's color is read and kept nowhere", in: "\x1b[58;2;1;2;3ma\x1b[58:5:9mb\x1b[58;5;7;1mc",
		screen: []string{"abc"}, cursor: [2]int{3, 0},
		check: styles(core.Cell{Rune: 'a', Attrs: own}, core.Cell{Rune: 'b', Attrs: own}, core.Cell{Rune: 'c', Attrs: own | bold})},

	{name: "a wide rune takes two cells, its own and a spacer", tier: Tier1, in: "漢字ab", screen: []string{"漢字ab"},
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
	{name: "a pair written over is erased whole", tier: Tier1, in: "漢字仮名\x1b[1;2Hé\x1b[1;6Hü", screen: []string{" é字 ü名"},
		cursor: [2]int{6, 0}, check: pairs(0, "..ws..ws")},
	{name: "a pair written over by ASCII is erased whole", tier: Tier1, in: "漢字\x1b[1;2HX", screen: []string{" X字"},
		cursor: [2]int{2, 0}, check: pairs(0, "..ws"), apart: "tmux leaves a wide rune under ASCII written over its spacer"},
	{name: "an edit that splits a pair erases what it leaves of it", tier: Tier1,
		in:     "漢字ab\r\n漢字ab\r\n漢字ab\r\n漢字ab\x1b[1;2H\x1b[@\x1b[2;2H\x1b[P\x1b[3;3H\x1b[X\x1b[4;2H\x1b[K",
		screen: []string{"   字ab", " 字ab", "漢  ab"}, cursor: [2]int{1, 3}, apart: "tmux leaves the halves an edit splits"},
	{name: "insert mode moves a pair right whole", tier: Tier1, in: "ab漢\x1b[1;1H\x1b[4hX", screen: []string{"Xab漢"},
		cursor: [2]int{1, 0}, check: pairs(0, "...ws")},
	{name: "a wide rune is repeated as a pair", tier: Tier1, in: "漢\x1b[2b", screen: []string{"漢漢漢"}, cursor: [2]int{6, 0},
		check: pairs(0, "wswsws"), apart: "tmux repeats ASCII alone"},
	{name: "a resize cuts a pair at its edge, and history keeps the cells its lines left with", tier: Tier1,
		in: "abcdefgh\r\n\r\n\r\n\r\nab漢", screen: []string{"", "", "", "ab漢"}, cursor: [2]int{4, 3},
		check: func(t *testing.T, k core.Core) {
			for _, size := range []struct {
				cols         int
				line, bottom string
			}{{3, "abc", "ab"}, {10, "abcdefgh", "ab"}} {
				k.Resize(size.cols, 4)
				cells := make([]core.Cell, 5*size.cols)
				k.Rows(cells, -1, 5)
				if got := text(cells, size.cols); len(got) != 5 || got[0] != size.line || got[4] != size.bottom {
					t.Errorf("at %d columns history and the screen read %q, want %q above and %q at the bottom",
						size.cols, got, size.line, size.bottom)
				}
			}
		}},
}
