package vt

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/coretest"
)

func newCore(cols, rows, history int) core.Core { return New(cols, rows, history) }

// The core passes the conformance suite to tier 2
func TestTheCoreConforms(t *testing.T) { coretest.Run(t, coretest.Tier2, newCore) }

// Whatever bytes arrive, however they are cut, the core holds to what the
// suite checks of any input
func FuzzAnyBytesLeaveASoundScreen(f *testing.F) {
	for _, s := range []string{"ab\r\ncd", "\x1b[2;3r\x1b[3;1H\n\n\n", "\x1b[?1049h\x1b[31mx\x1b[?1049l", "\x1b[6n\x1b[c\x1b[?u",
		"a\x1b[999b", "\xe2\x82", "\x1b]0;t\x1b\\\x1b_x\x1b\\", "\x1b[38:2::1:2:3;4:3m\x1b[K", "0;_x\x10\x1bt\x1b\x1b\xdf",
		"漢字ab\x1b[1;2H\x1b[@\x1b[4h仮\x1b[2b", "漢字0\x1b[Z00\x1b[@\x1b0\x1b[4h0000", "00000000000字\x1b[Z0",
		"\x1b]8;id=1;u\x1b\\a\x1b[4;58:5:3mb\x1b]52;c;eA==\a\x1b]4;1;#123\a\x1b[?1$p\x1bP$qm\x1b\\\x1b[3J",
		"\x1b[?69h\x1b[2;5s漢字ab漢\r\n\x1b[2;4r\x1b[2;3H\x1b['}\x1bM\x1b6\x1b9\x1b[L\x1b[2S\x1b[P", "\x1b[?1045h漢字\x1b[40D\x1b[?45h\b\b",
		"\x1b[?69h\x1b[;5s\xe6\xaa0\xe5\xad00",
		"漢字ab\x1b[1\"q仮\x1b]8;;u\ac\x1b[1;2;2;4;1;2;3;1$v\x1b[?2J\x1bV\x1b[2J", "漢字ab\x1b[4m\x1b[88;1;2;2;3$x\x1b[1;2;1;4$z\x1b[;;2;3;0$t\x1b[#|",
		"abcdefghijklmnopqrstuvwxyz\x1b[2;1H\x1b[1K\x1b[2;2H\x1b[K\x1b[3;1H\x1b[2K\x1b[M", "abcdefghijk字mn\x1b[2;1Hx\x1b[1;4H\x1b[8X\x1b[L",
		"\x1b[?47h漢a\x1b[?47l\x1b[?47h\x1b[?1049s\x1b[?1047l\x1b[?1049r", "\x1b]12;#123;?\a\x1b]5;0;?\a\x1b[?6n\x1b[?63;1048575n\x1bP$qt\x1b\\\x1b#8",
		"e\u0301👨\u200d👩x\u2764\ufe0f\x1b[1;1H\u0301👍\U0001f3fd\x1b[2b漢\u0301\x1b[4h\u200d字\r\n\U0001f3fd\u200da"} {
		f.Add([]byte(s), len(s)/2)
	}
	f.Fuzz(func(t *testing.T, in []byte, cut int) { coretest.Check(t, coretest.Tier2, newCore, in, cut) })
}

// A core warmed by what programs write, every slot of its links held once,
// takes it again, and hands over its rows, the rows that wrap, their extras and
// its damage, with no allocation
func TestAWarmCoreAllocatesNothing(t *testing.T) {
	in := append(lines(16<<10, true, plainWords), lines(16<<10, false, utf8Words)...)
	in = append(in, "\x1b[?1049h\x1b[2;20r\x1b[5;1H\x1b[3L\x1b[2M\x1b[4@\x1b[3P\x1b[5X\x1b[2S\x1b[T\x1b]0;a title\a"+
		"\x1b[6n\x1b[c\x1b[?u\x1b[>1u\x1b[<u\x1b(0lqk\x1b(B\x1b7\x1b[4h漢x\x1b[4l\x1b8a\x1b[3b漢\x1b[2b\x1b[?1049l\x1bc"+
		"\x1b]8;id=a;https://example.org/\aab\x1b]8;;file:///x\x1b\\cd\x1b]8;;\a\x1b[4:3;58;2;9;8;7mef\x1b[0m\x1b[?2026$p"+
		"\x1bP$qm\x1b\\\x1b[>q\x1b[>c\x1b]4;3;#102030;3;?\a\x1b]10;?\a\x1b]104\a\x1b]52;c;aGVsbG8=\a\x1b[3J"+
		"\x1b[?69h\x1b[3;40s\x1b[2;9r\x1b[9;5Hab\n\x1bM\x1b[3S\x1b[2T\x1b[L\x1b[M\x1b['}\x1b['~\x1b6\x1b9\x1b[?45h\x1b[99D\x1b[?69;45l\x1b[r"+
		"\x1b[1\"qkept\x1b[0\"q\x1b[1;1;5;40;;8;9$v\x1b[88;3;3;4;50$x\x1b[2;2;6;6$z\x1b[1;1;9;9${\x1b[1;1;9;9;1;4$r\x1b[1;1;9;9;0$t\x1b[?2J\x1b[1;1;9;9#|"+
		"\x1b[?1;1049s\x1b[?1;1049r\x1b[?47halt\x1b[?47l\x1b[?6;15n\x1bP$qs\x1b\\\x1bP+q436f\x1b\\\x1b]12;#123;?\a\x1b]5;0;?\a\x1b]105\a\x1b#8"+
		"e\u0301👨\u200d👩\u200d👧\u2764\ufe0f👍\U0001f3fd"...)
	in = append(in, lines(16<<10, true, plainWords)...)
	v := New(80, 24, 100)
	cells, wraps, dirty, replies := make([]core.Cell, 80*124), make([]uint64, 2), make([]uint64, 1), make([]byte, 0, 256)
	extras, planes := make([]core.Extra, 80*124), make([]uint64, 2)
	pass := func() {
		v.Feed(in)
		v.Rows(cells, -100, 124)
		wraps = v.Wraps(wraps, -100, 124)
		planes = v.Planes(planes, -100, 124)
		v.Extras(extras, -100, 124)
		dirty, _ = v.Damage(dirty)
		replies = v.Replies(replies[:0])
	}
	pass()
	v.Feed([]byte(strings.Repeat("\x1b]8;;https://example.org/\ax", linkMax))) // every link's slot held once
	if n := testing.AllocsPerRun(10, pass); n != 0 {
		t.Errorf("a warm core allocates %v times a pass", n)
	}
}

// The core names its most clusters and no more: a new one past them keeps its
// first rune, and the ones named go on being joined
func TestTheCoreNamesNoMoreClustersThanItsMost(t *testing.T) {
	v := New(20, 5, 12)
	var in []byte
	for i := range core.ClusterMost + 500 {
		in = utf8.AppendRune(utf8.AppendRune(in, 0x4e00+rune(i%20000)), 0x300+rune(i/20000))
	}
	v.Feed(in)
	v.Feed([]byte("\r\n一\u0300x"))
	st, row := v.State(), make([]core.Cell, 20)
	v.Rows(row, int(st.CursorY), 1)
	if st.Clusters != core.ClusterMost || row[0].Rune != core.ClusterFirst || row[2].Rune != 'x' {
		t.Errorf("the core named %d clusters, want %d, and its first again as %#x, then %q", st.Clusters, core.ClusterMost, row[0].Rune, row[2].Rune)
	}
}

// The plane holds a row of extras for no more rows than the pool holds, however
// many rows of links scroll through history
func TestThePlaneHoldsNoMoreRowsThanThePool(t *testing.T) {
	v := New(20, 5, 12) // 17 rows of links, past the 16 a doubling holds
	v.Feed([]byte(strings.Repeat("\x1b]8;;u\aab\x1b]8;;\a\r\n", 1000)))
	if plane, pool := len(v.extras)/v.stride, len(v.wraps); plane > pool {
		t.Errorf("the plane holds %d rows for a pool of %d", plane, pool)
	}
}

// A reflow reads each row a bounded number of times: blank rows that all wrap into the
// next, of which a program can leave as many as history holds, take it no longer
func TestAReflowReadsABlankRowOnce(t *testing.T) {
	const n = 40000
	v := New(8, 10, n)
	v.Feed([]byte("a" + strings.Repeat("\rabcdefgha\x1b[A\r\x1b[8@\x1b[B", n) + "\r\x1b[8@")) // text that wraps, ICH then pushing it off
	if w := v.Wraps(nil, -64, 64)[0]; w != 1<<64-1 {
		t.Fatalf("history's newest rows wrap %b, want each to", w)
	}
	at := time.Now()
	v.Resize(12, 10)
	if took := time.Since(at); took > 5*time.Second { // some ms, and 25 s where each row is read again for every one above
		t.Errorf("a reflow of %d blank rows took %v", n, took)
	}
}
