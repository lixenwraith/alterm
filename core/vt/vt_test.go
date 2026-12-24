package vt

import (
	"fmt"
	"os"
	"reflect"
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

// Every field of a core is saved but those made anew of others: each is set by the
// programs here, and is the same in the cores made of the ones saved
func TestEveryFieldOfACoreIsSaved(t *testing.T) {
	anew := map[string]string{"cells": "the pool, whose rows Check compares", "wraps": "", "changed": "", "padded": "", "stride": "", "free": "",
		"screens": "", "scr": "", "hist": "", "start": "", "plane": "", "extras": "", "spares": "", "spare": "of the screen's size",
		"blanks": "", "joined": "a rune's storage", "buf": "", "parser": "what the half of a sequence fed last leaves", "loading": "nil but in a load"}
	set := map[string]bool{}
	for _, in := range []string{
		"\x1b[?1049h\x1b[4h\x1b[20h\x1b[?7l\x1b[?45;1045;69;1004h\x1b[?1004;45s\x1bV\x1b[2*x\x1b[3;9s\x1b[2;3r\x1b[?6h\x1b[3 q\x1b[>5u\a",
		"\r\n\r\n\x1b]8;id=a;u\a\x1b[4;58:5:3;1me\u0301\x1b7\x1b]0;t\a\x1b]4;1;#123\a\x1b]52;c;aGk=\a\x1b[c\x1b[H",
	} {
		v := New(12, 5, 4)
		v.Feed([]byte("\r\n\r\n\r\n\r\n\r\n\x1b[2J\x1b[H"))
		v.Resize(12, 3) // rows below the cursor's lost
		v.Feed([]byte(in))
		w := New(1, 1, 0)
		for n, p := 0, []byte{0}; len(p) > 0; n++ {
			if p = v.Save(nil, n); !w.Load(p) {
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
// is passed in, or one whose fields would have it step out of its rows
func TestACoreNoProgramLeavesIsRefused(t *testing.T) {
	for name, breaks := range map[string]func(v *VT){
		"none broken":              func(v *VT) {},
		"no key flags":             func(v *VT) { v.depth[1] = 0 },
		"key flags too deep":       func(v *VT) { v.depth[0] = 17 },
		"too wide":                 func(v *VT) { v.cols, v.rgt = sideMost+1, sideMost+1 },
		"lines lost yet to come":   func(v *VT) { v.lost, v.foot = v.lines+9, v.lines+99 },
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
	} {
		v, w := New(12, 5, 4), New(1, 1, 0)
		v.Feed([]byte("\x1b]8;;u\ae\u0301\r\nab"))
		breaks(v)
		took := true
		for n, p := 0, []byte{0}; took && len(p) > 0; n++ {
			p = v.Save(nil, n)
			took = w.Load(p)
		}
		if took != (name == "none broken") {
			t.Errorf("a core with %s is taken: %v", name, took)
		}
	}
}

// Any bytes taken for a saved core make a sound one or are refused
func FuzzAnyBytesLoadASoundCoreOrNone(f *testing.F) {
	for _, s := range []string{"ab\r\ncd\r\n\n\n\n\n", "\x1b[?47h漢字e\u0301\x1b]8;;u\ax\x1b[4;58:5:3my\x1b7\x1b[?69h\x1b[2;5s", "\x1b[1\"qab\x1b[?6h\x1b[2;4r\x1b[12;3"} {
		for at := range 40 {
			f.Add([]byte(s), 7*at, []byte{byte(at)})
		}
	}
	if form, err := os.ReadFile("../coretest/testdata/form1.core"); err == nil {
		f.Add([]byte(nil), -1, form)
	}
	f.Fuzz(func(t *testing.T, in []byte, at int, put []byte) {
		coretest.CheckLoad(t, newCore, in, at, put)
	})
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
