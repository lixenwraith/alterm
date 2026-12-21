package vt

import (
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/coretest"
	"github.com/lixenwraith/terminal"
)

func newCore(cols, rows, history int) core.Core { return New(cols, rows, history) }

// The core passes the conformance suite to tier 1
func TestTheCoreConforms(t *testing.T) { coretest.Run(t, coretest.Tier1, newCore) }

// Whatever bytes arrive, however they are cut, the core holds to what the
// suite checks of any input, and every wide rune it holds is a pair
func FuzzAnyBytesLeaveASoundScreen(f *testing.F) {
	for _, s := range []string{"ab\r\ncd", "\x1b[2;3r\x1b[3;1H\n\n\n", "\x1b[?1049h\x1b[31mx\x1b[?1049l", "\x1b[6n\x1b[c\x1b[?u",
		"a\x1b[999b", "\xe2\x82", "\x1b]0;t\x1b\\\x1b_x\x1b\\", "\x1b[38:2::1:2:3;4:3m\x1b[K", "0;_x\x10\x1bt\x1b\x1b\xdf",
		"漢字ab\x1b[1;2H\x1b[@\x1b[4h仮\x1b[2b"} {
		f.Add([]byte(s), len(s)/2)
	}
	f.Fuzz(func(t *testing.T, in []byte, cut int) {
		coretest.Check(t, newCore, in, cut)
		v := New(12, 5, 4)
		v.Feed(in)
		for _, cols := range []int{12, 7} {
			v.Resize(cols, 5)
			cells := make([]core.Cell, cols*9)
			v.Rows(cells, -4, 9)
			for i, c := range cells {
				wide, spacer := c.Attrs&terminal.AttrWide != 0, c.Attrs&terminal.AttrSpacer != 0
				if wide && (i%cols == cols-1 || cells[i+1].Attrs&terminal.AttrSpacer == 0) ||
					spacer && (i%cols == 0 || cells[i-1].Attrs&terminal.AttrWide == 0) {
					t.Fatalf("%q leaves at %d columns the cell at %d, %d half a pair: %+v", in, cols, i%cols, i/cols-4, c)
				}
			}
		}
	})
}

// A core warmed by what programs write takes it again, and hands over its
// rows, the rows that wrap and its damage, with no allocation
func TestAWarmCoreAllocatesNothing(t *testing.T) {
	in := append(lines(16<<10, true, plainWords), lines(16<<10, false, utf8Words)...)
	in = append(in, "\x1b[?1049h\x1b[2;20r\x1b[5;1H\x1b[3L\x1b[2M\x1b[4@\x1b[3P\x1b[5X\x1b[2S\x1b[T\x1b]0;a title\a"+
		"\x1b[6n\x1b[c\x1b[?u\x1b[>1u\x1b[<u\x1b(0lqk\x1b(B\x1b7\x1b[4h漢x\x1b[4l\x1b8a\x1b[3b漢\x1b[2b\x1b[?1049l\x1bc"...)
	v := New(80, 24, 100)
	cells, wraps, dirty, replies := make([]core.Cell, 80*124), make([]uint64, 2), make([]uint64, 1), make([]byte, 0, 64)
	pass := func() {
		v.Feed(in)
		v.Rows(cells, -100, 124)
		wraps = v.Wraps(wraps, -100, 124)
		dirty, _ = v.Damage(dirty)
		replies = v.Replies(replies[:0])
	}
	pass()
	if n := testing.AllocsPerRun(10, pass); n != 0 {
		t.Errorf("a warm core allocates %v times a pass", n)
	}
}
