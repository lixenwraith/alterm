package vt

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/coretest"
	"github.com/lixenwraith/terminal"
)

func newCore(cols, rows, history int) core.Core { return New(cols, rows, history) }

// The core passes the conformance suite to tier 2
func TestTheCoreConforms(t *testing.T) { coretest.Run(t, coretest.Tier2, newCore) }

// Whatever bytes arrive, however they are cut, the core holds to what the
// suite checks of any input
func FuzzAnyBytesLeaveASoundScreen(f *testing.F) { coretest.FuzzCheck(f, coretest.Tier2, newCore) }

// parts is a core saved, those below 0 with it, and the empty part that ends it
func parts(v *VT) (all [][]byte) {
	for _, from := range []int{0, -1, core.PartLate, core.PartLines} {
		step := 1
		if from < 0 {
			step = -1
		}
		for n := from; ; n += step {
			p := v.Save(nil, n)
			if len(p) == 0 {
				break
			}
			all = append(all, p)
		}
	}
	return append(all, nil)
}

// Every field of a core is saved but those made anew of others and those it is told anew: each is set by the
// programs here, and is the same in the cores made of the ones saved
func TestEveryFieldOfACoreIsSaved(t *testing.T) {
	anew := map[string]string{"cells": "the pool, whose rows Check compares", "slots": "", "stride": "", "textRoom": "", "free": "",
		"screens": "", "scr": "", "hist": "", "extras": "", "spares": "", "spare": "of the screen's size", "packed": "a row's storage",
		"blanks": "", "joined": "a rune's storage", "buf": "", "past": "nil but in the tests' core of cells", "parser": "what the half of a sequence fed last leaves", "owns": "told, and no part of a core", "may": "", "owned": "", "edits": "what an editor holds, and no part of a saved core", "edited": "", "loading": "nil but in a load"}
	set := map[string]bool{}
	for _, in := range []string{
		"\x1b[?1049h\x1b[4h\x1b[20h\x1b[?7l\x1b[?45;1045;69;1004;2031h\x1b[?1004;45s\x1bV\x1b[2*x\x1b[3;9s\x1b[2;3r\x1b[?6h\x1b[3 q\x1b[>5u\a",
		"\x1b]7;file://h/d\a\x1b]133;C;cmdline=ls\a\r\n\x1b]133;D;3\a\r\n\x1b]8;id=a;u\a\x1b[4;58:5:3;1me\u0301\x1b7\x1b]0;t\a\x1b]4;1;#123\a\x1b]52;c;aGk=\a\x1b]52;c;?\a\x1b[c\x1b[H",
	} {
		v := New(12, 5, 4)
		v.Own(nil, core.MayPaste)
		v.Feed([]byte("\r\n\r\n\r\n\r\n\r\n"))
		v.Resize(13, 5)
		v.Resize(12, 5)
		v.Feed([]byte("\r\n\r\n\r\n\r\n\r\n\x1b[2J\x1b[H"))
		v.Resize(12, 3) // rows below the cursor's lost
		v.Feed([]byte(in))
		w := New(1, 1, 0)
		for n, p := range parts(v) {
			if !w.Load(p) {
				t.Fatalf("%q: part %d is refused", in, n)
			}
		}
		a, b := reflect.ValueOf(v).Elem(), reflect.ValueOf(w).Elem()
		for i := range a.NumField() {
			name := a.Type().Field(i).Name
			if _, ok := anew[name]; ok {
				continue
			}
			set[name] = set[name] || !a.Field(i).IsZero()
			if got, want := fmt.Sprintf("%+v", b.Field(i)), fmt.Sprintf("%+v", a.Field(i)); got != want {
				t.Errorf("%q: %s is %s, and in the core made of the one saved %s", in, name, want, got)
			}
		}
	}
	for name, ok := range set {
		if !ok {
			t.Errorf("no program here sets %s: whether it is saved shows nowhere", name)
		}
	}
}

// A core that no program leaves is refused, though it is saved: one a bound of its strings
// is passed in, or one whose fields would have it step out of its rows. Rows lost past the
// top row's number were left by programs once, and are taken.
func TestACoreNoProgramLeavesIsRefused(t *testing.T) {
	const once = "rows lost past its lines"
	for name, breaks := range map[string]func(v *VT){
		"none broken":              func(v *VT) {},
		once:                       func(v *VT) { v.lost, v.foot = v.lines+9, v.lines+99 },
		"no key flags":             func(v *VT) { v.depth[1] = 0 },
		"key flags too deep":       func(v *VT) { v.depth[0] = 17 },
		"too wide":                 func(v *VT) { v.cols, v.rgt = sideMost+1, sideMost+1 },
		"an alternate with no row": func(v *VT) { v.modes |= core.ModeAltScreen },
		"a cluster of one rune":    func(v *VT) { v.names[0] = "e" },
		"a cluster too long":       func(v *VT) { v.names[0] = strings.Repeat("e", runesMost+1) },
		"a cluster named twice":    func(v *VT) { v.names = append(v.names, v.names[0]) },
		"half a pair":              func(v *VT) { v.row(1)[0].Attrs |= terminal.AttrSpacer },
		"a title too long":         func(v *VT) { v.title = make([]byte, stringMax+1) },
		"answers too long":         func(v *VT) { v.replies = make([]byte, replyMax+1) },
		"a selection too long":     func(v *VT) { v.clip[1] = make([]byte, clipMax+1) },
		"a link's id too long":     func(v *VT) { v.links[1].id = make([]byte, idMax+1) },
		"a link's URI too long":    func(v *VT) { v.links[1].uri = make([]byte, uriMax+1) },
		"a mark of no kind":        func(v *VT) { v.marksOf[0][0].what = 5 },
		"a status that no D gave":  func(v *VT) { v.marksOf[0][0].what |= 1 << kindBits },
		"a mark past its row":      func(v *VT) { v.marksOf[0][0].x = 13 },
		"a mark below the screen":  func(v *VT) { v.marksOf[0][1].line = uint32(v.lines) + 5 },
		"marks out of their order": func(v *VT) { slices.Reverse(v.marksOf[0]) },
		"a mark twice":             func(v *VT) { v.marksOf[0][1] = v.marksOf[0][0] },
		"a mark on no alternate":   func(v *VT) { v.marksOf[1] = v.marksOf[0] },
		"a last mark of no kind":   func(v *VT) { v.lastMark = 5 },
		"a prompt of a command":    func(v *VT) { v.commands, v.marksOf[0][0].n = 1, 1 },
		"a command that never was": func(v *VT) { v.marksOf[0][2].n = 2 },
		"a line of no command":     func(v *VT) { v.told[0].n = 2 },
		"a line of no bytes":       func(v *VT) { v.told[0].line = "" },
		"a line too long":          func(v *VT) { v.told[0].line = strings.Repeat("e", core.LineMost+1) },
		"a command of two lines":   func(v *VT) { v.told = append(v.told, v.told[0]) },
		"lines past their bound": func(v *VT) {
			v.commands = 99
			for n := range uint32(17) {
				v.told = append(v.told, told{n + 2, strings.Repeat("e", core.LineMost)})
			}
		},
		"a question of no name":    func(v *VT) { v.asks, v.asked[1] = 1, 1 },
		"a question past the last": func(v *VT) { v.asks, v.asked[1] = 1, 8 },
		"a question not asked yet": func(v *VT) { v.asks, v.asked[2] = 1, 2 },
		"a row of too many marks": func(v *VT) {
			v.Resize(100, 5)
			v.marksOf[0] = v.marksOf[0][:0]
			for i := range core.MarkMost + 1 {
				v.marksOf[0] = append(v.marksOf[0], mark{uint32(v.lines), 0, uint16(i / 4), uint16(i%4 + 1)})
			}
		},
	} {
		v, w := New(12, 5, 4), New(1, 1, 0)
		v.Feed([]byte("\x1b]8;;u\ae\u0301\r\n\x1b]133;A\aab\x1b]133;B\a\x1b]133;C;cmdline=ls\a"))
		breaks(v)
		took := !slices.ContainsFunc(parts(v), func(p []byte) bool { return !w.Load(p) })
		if took != (name == "none broken" || name == once) {
			t.Errorf("a core with %s is taken: %v", name, took)
		}
		if name == once && w.lost > w.lines {
			t.Errorf("a core of %d lines lost its rows at %d", w.lines, w.lost)
		}
	}
}

// A packed row that is saved is taken whole or not at all
func TestAPackedRowThatIsNoneIsRefused(t *testing.T) {
	run := func(cells, size byte, runes string) string {
		return string([]byte{cells, 0, size, 0, 0, 0, 0, 0, 0, 0, 3}) + runes
	}
	ext := func(cells, link byte) string { return string([]byte{cells, 0, link, 0, 0, 0, 0, 0, 0, 0}) }
	const pair = "\x22\x6f\x00\x00\xff\xff\xff\xff"
	for _, c := range []struct {
		name, row string
		size      int // 0 for refused
	}{
		{"no cell", "\x00\x00\x00", 3},
		{"text and what is not its own", "\x01\x02\x00" + run(2, 1, "ab") + "cd", 16},
		{"a pair", "\x00\x02\x00" + run(2, 4, pair), 22},
		{"extras", "\x08\x02\x00" + run(2, 1, "ab") + ext(1, 1) + ext(7, 0), 36},
		{"no head", "\x00\x02", 0},
		{"a mark there is none of", "\x10\x00\x00", 0},
		{"more cells than columns", "\x00\x09\x00" + run(9, 1, "abcdefghi"), 0},
		{"a run of no cell", "\x00\x02\x00" + run(0, 1, "") + run(2, 1, "ab"), 0},
		{"a run of more cells than the row", "\x00\x02\x00" + run(3, 1, "abc"), 0},
		{"a run cut short", "\x00\x02\x00" + run(2, 1, "a"), 0},
		{"runes of two bytes", "\x00\x02\x00" + run(2, 2, "abcd"), 0},
		{"a style with half a pair", "\x00\x01\x00\x01\x00\x01\x00\x00\x00\x00\x00\x00\x00\x40a", 0},
		{"a pair's second first", "\x00\x02\x00" + run(2, 4, pair[4:]+pair[:4]), 0},
		{"a pair of three", "\x00\x03\x00" + run(3, 4, pair+pair[4:]), 0},
		{"a cluster not made", "\x00\x01\x00" + run(1, 4, "\x00\x00\x11\x00"), 0},
		{"no extras where it says so", "\x08\x02\x00" + run(2, 1, "ab"), 0},
		{"a run of extras of no cell", "\x08\x02\x00" + run(2, 1, "ab") + ext(0, 1) + ext(8, 0), 0},
		{"extras past the columns", "\x08\x02\x00" + run(2, 1, "ab") + ext(9, 0), 0},
		{"an extra of an erased cell", "\x08\x02\x00" + run(2, 1, "ab") + ext(3, 1) + ext(5, 0), 0},
		{"a link not made", "\x08\x02\x00" + run(2, 1, "ab") + ext(1, 2) + ext(7, 0), 0},
	} {
		v := New(8, 2, 2)
		v.Feed([]byte("\x1b]8;;u\a"))
		v.loading = &loading{}
		if got := v.rowSize([]byte(c.row)); got != c.size {
			t.Errorf("a row of %s is taken for %d bytes, want %d", c.name, got, c.size)
		}
	}
}

// Any bytes taken for a saved core make a sound one or are refused
func FuzzAnyBytesLoadASoundCoreOrNone(f *testing.F) { coretest.FuzzLoad(f, newCore) }

// A core warmed by what programs write, every slot of its links held once,
// takes it again, and hands over its rows, the rows that wrap, their extras and
// its damage, with no allocation: a block history lets go of is its next one.
// What ED 3 lets go of past two is apart, as the test below has it
func TestAWarmCoreAllocatesNothing(t *testing.T) {
	in := append(lines(16<<10, true, plainWords), lines(16<<10, false, utf8Words)...)
	in = append(in, "\x1b[?1049h\x1b[2;20r\x1b[5;1H\x1b[3L\x1b[2M\x1b[4@\x1b[3P\x1b[5X\x1b[2S\x1b[T\x1b]0;a title\a"+
		"\x1b[6n\x1b[c\x1b[?u\x1b[>1u\x1b[<u\x1b(0lqk\x1b(B\x1b7\x1b[4h漢x\x1b[4l\x1b8a\x1b[3b漢\x1b[2b\x1b[?1049l\x1bc"+
		"\x1b]8;id=a;https://example.org/\aab\x1b]8;;file:///x\x1b\\cd\x1b]8;;\a\x1b[4:3;58;2;9;8;7mef\x1b[0m\x1b[?2026$p"+
		"\x1bP$qm\x1b\\\x1b[>q\x1b[>c\x1b]4;3;#102030;3;?\a\x1b]10;?\a\x1b]104\a\x1b]52;c;aGVsbG8=\a\x1b[3J"+
		"\x1b[?69h\x1b[3;40s\x1b[2;9r\x1b[9;5Hab\n\x1bM\x1b[3S\x1b[2T\x1b[L\x1b[M\x1b['}\x1b['~\x1b6\x1b9\x1b[?45h\x1b[99D\x1b[?69;45l\x1b[r"+
		"\x1b[1\"qkept\x1b[0\"q\x1b[1;1;5;40;;8;9$v\x1b[88;3;3;4;50$x\x1b[2;2;6;6$z\x1b[1;1;9;9${\x1b[1;1;9;9;1;4$r\x1b[1;1;9;9;0$t\x1b[?2J\x1b[1;1;9;9#|"+
		"\x1b[?1;1049s\x1b[?1;1049r\x1b[?47halt\x1b[?47l\x1b[?6;15n\x1bP$qs\x1b\\\x1bP+q436f;4d73;5463;zz\x1b\\\x1bP+q73657472676266;71756572792d6f732d6e616d65\x1b\\\x1b]52;c;?\a\x1b]12;#123;?\a\x1b]5;0;?\a\x1b]105\a\x1b#8"+
		"\x1b[?2031h\x1b[?996n\x1b[?2031l\x1b]7;file://host/dir\a\x1b]133;D;1\a\x1b]133;A\a$ \x1b]133;B\als\x1b[3G\x1b[@\x1b[K\r\n\x1b]133;C\a\r\n"+
		"e\u0301👨\u200d👩\u200d👧\u2764\ufe0f👍\U0001f3fd"...)
	in = append(in, lines(16<<10, true, plainWords)...)
	v := New(80, 24, 100)
	v.Own([]uint32{1 << 24}, core.MayCopy)
	cells, wraps, dirty, replies := make([]core.Cell, 80*124), make([]uint64, 2), make([]uint64, 1), make([]byte, 0, 1024)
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

// ED 3 lets go of a history whole, for the system to have again: a core keeps two of its blocks
// for the lines to come, and makes the others anew once those come
func TestAnErasedHistoryIsLetGoOf(t *testing.T) {
	v, in := New(80, 24, 20000), lines(2<<20, false, plainWords)
	fills := func() {
		v.Feed(in)
		v.Feed([]byte("\x1b[3J"))
	}
	v.Feed(in)
	blocks := v.hist.tail - v.hist.head
	fills()
	if n := testing.AllocsPerRun(5, fills); blocks < 10 || int(n) < blocks-spareMost || int(n) > blocks {
		t.Errorf("a history of %d blocks filled again after ED 3 allocates %v times", blocks, n)
	}
	if held := len(v.hist.spares); held > spareMost {
		t.Errorf("an erased history keeps %d blocks", held)
	}
}

// A reflow makes its rows in the blocks of those it has read, so that a history is held once
// as a screen is resized, and keeps none of them past what it took
func TestAReflowHoldsAHistoryOnce(t *testing.T) {
	v := New(120, 24, 20000)
	v.Feed(lines(2<<20, false, plainWords))
	blocks, cols := v.hist.tail-v.hist.head, 90
	if n := testing.AllocsPerRun(6, func() {
		v.Resize(cols, 24)
		cols = 210 - cols
	}); blocks < 10 || int(n) > blocks { // some for the rows, a few for the lists of blocks and one or two for these
		t.Errorf("a reflow of %d blocks allocates %v times", blocks, n)
	}
	if v.Resize(30, 24); len(v.hist.spares) > spareMost { // most lines are more rows than there is room for
		t.Errorf("a reflow leaves %d blocks that hold nothing", len(v.hist.spares))
	}
}

// What a line of history takes is what doc/core.md says of its kind: its bytes and the two that
// say where it starts
func TestALineOfHistoryTakesWhatItHolds(t *testing.T) {
	for _, c := range []struct {
		name, line string
		bytes      int
	}{
		{"blank", "", 5},
		{"six runes", "abcdef", 16 + 6},
		{"text and a tab", "ab\tcd", 16 + 10},
		{"three styles", "ab\x1b[31mcd\x1b[1mef\x1b[m", 5 + 3*11 + 6},
		{"erased in a color", "ab\x1b[41m\x1b[K\x1b[m", 5 + 2*11 + 240},
		{"runes of a byte past ASCII", "caf\u00e9 cr\u00e8me", 16 + 10},
		{"past a byte", "привет", 16 + 4*6},
		{"wide runes", "漢字", 16 + 8*2},
		{"a mark and little text", "e\u0301 is a letter", 16 + 4*13},
		{"a mark and a run of text", "e\u0301" + strings.Repeat("x", 100), 16 + 4 + 11 + 100},
		{"a link", "ab\x1b]8;;u\acd\x1b]8;;\aef", 16 + 6 + 3*10},
	} {
		v := New(240, 2, 10)
		v.Feed([]byte(c.line + "\r\n\r\n"))
		text := len(v.hist.row(0)) + 2
		w := New(240, 2, 10) // and a row packed from its cells
		w.Feed([]byte(c.line))
		w.cellsOf(w.scr[0])
		w.Feed([]byte("\r\n\r\n"))
		if cells := len(w.hist.row(0)) + 2; text != c.bytes || cells != c.bytes {
			t.Errorf("a line of %s takes %d bytes, %d from its cells; want %d", c.name, text, cells, c.bytes)
		}
	}
}

// A million lines are held, the newest as more come, each by its number, and none of those ED 3
// took in the middle of them; and what they take is what they hold
func TestAMillionLinesAreHeld(t *testing.T) {
	const most, chunk = 1_000_000, 10_000
	v, n := New(240, 24, most), 0
	feed := func(count int) {
		var in []byte
		for range count / chunk {
			in = in[:0]
			for range chunk {
				in = fmt.Appendf(in, "line %d%*s\r\n", n, n%37, "|")
				n++
			}
			v.Feed(in)
		}
	}
	row := make([]core.Cell, 240)
	holds := func(first int) {
		t.Helper()
		st := v.State()
		if held := n - 23 - first; int(st.History) != held || int(st.Lines) != n-23 {
			t.Fatalf("%d lines of history at line %d, want %d at %d", st.History, st.Lines, held, n-23)
		}
		for _, y := range []int{0, 1, 999, chunk, int(st.History) / 2, int(st.History) - 1} {
			v.Rows(row, y-int(st.History), 1)
			if got, want := strings.TrimRight(said(row), " "), fmt.Sprintf("line %d%*s", first+y, (first+y)%37, "|"); y < int(st.History) && got != want {
				t.Fatalf("line %d reads %q", first+y, got)
			}
		}
	}
	feed(400_000)
	holds(0)
	v.Feed([]byte("\x1b[3J"))
	erased := n - 23
	feed(300_000)
	holds(erased)
	feed(900_000)
	holds(n - 23 - most)
	bytes := 0
	for k := v.hist.head; k < v.hist.tail; k++ {
		bytes += len(v.hist.block(k).b)
	}
	if mean := bytes / most; mean > 50 { // 16 and some 30 runes
		t.Errorf("a line takes %d bytes", mean)
	}
}

// said is a row's runes, a blank for none
func said(row []core.Cell) string {
	var b strings.Builder
	for _, c := range row {
		b.WriteRune(max(c.Rune, ' '))
	}
	return b.String()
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
	if plane, pool := len(v.extras)/v.stride, len(v.slots); plane > pool {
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
