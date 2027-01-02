//go:build (linux || freebsd) && !alterm_nogui

package clib

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"weak"

	"github.com/ebitengine/purego"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/coretest"
	"github.com/lixenwraith/alterm/core/vt"
)

// library is the one at the path ALTERM_TEST_CORE names, any that has altcore.h's
// functions, and the tier its cores pass: ALTERM_TEST_TIER's, or the highest
func library(t testing.TB) (*Library, coretest.Tier) {
	t.Helper()
	path := os.Getenv("ALTERM_TEST_CORE")
	if path == "" {
		t.Skip("ALTERM_TEST_CORE names no library")
	}
	os.Stat(path) // by which go test takes no result of another library for this one's
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	tier := coretest.Tier2
	if s := os.Getenv("ALTERM_TEST_TIER"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || n > int(tier) {
			t.Fatalf("ALTERM_TEST_TIER is %q, want 0 to %d", s, tier)
		}
		tier = coretest.Tier(n)
	}
	return l, tier
}

func inGo(cols, rows, history int) core.Core { return vt.New(cols, rows, history) }

// The library's cores pass the suite to its tier
func TestTheLibraryConforms(t *testing.T) {
	l, tier := library(t)
	coretest.Run(t, tier, l.New)
}

// Whatever bytes arrive, however they are cut, they hold to what it checks of any input
func FuzzAnyBytesLeaveASoundScreen(f *testing.F) {
	l, tier := library(f)
	coretest.FuzzCheck(f, tier, l.New)
}

// Any bytes taken for a saved core make a sound one or are refused
func FuzzAnyBytesLoadASoundCoreOrNone(f *testing.F) {
	l, _ := library(f)
	coretest.FuzzLoad(f, l.New)
}

// The core in Go goes on as one the library saved, and the library's as one Go's did
func TestASavedCoreCrossesBothWays(t *testing.T) {
	l, tier := library(t)
	if tier < coretest.Tier2 {
		t.Skip("what is saved is of every tier")
	}
	coretest.Swap(t, l.New, inGo)
}

// Two cores of one library keep apart, fed in turn and from two goroutines at once: each
// is saved as a core that was fed alone
func TestTwoCoresKeepApart(t *testing.T) {
	l, _ := library(t)
	saved := func(k core.Core) (all []byte) {
		for n := 0; ; n++ {
			p := k.Save(nil, n)
			if len(p) == 0 {
				return all
			}
			all = append(all, p...)
		}
	}
	feed := func(k core.Core, i, step int) { k.Feed(fmt.Appendf(nil, "\x1b[3%dm%d of core %d,", i+1, step, i)) }
	const steps = 2000
	for how, both := range map[string]func(k [2]core.Core){
		"in turn": func(k [2]core.Core) {
			for step := range steps {
				feed(k[0], 0, step)
				feed(k[1], 1, step)
			}
		},
		"at once": func(k [2]core.Core) {
			var fed sync.WaitGroup
			for i := range k {
				fed.Go(func() {
					for step := range steps {
						feed(k[i], i, step)
					}
				})
			}
			fed.Wait()
		},
	} {
		k := [2]core.Core{l.New(40, 10, 100), l.New(40, 10, 100)}
		both(k)
		for i := range k {
			alone := l.New(40, 10, 100)
			for step := range steps {
				feed(alone, i, step)
			}
			if !bytes.Equal(saved(k[i]), saved(alone)) {
				t.Errorf("two cores fed %s: core %d is not the one its program leaves", how, i)
			}
		}
		if bytes.Equal(saved(k[0]), saved(k[1])) {
			t.Errorf("two cores fed %s are one", how)
		}
	}
}

// The calls of a frame's path allocate nothing on their way to a library and back, as a
// warm core in Go allocates nothing
func TestAFramesPathAllocatesNothing(t *testing.T) {
	l, _ := library(t)
	k := l.New(80, 24, 100)
	in, cells, extras := []byte("\x1b]8;;https://example.org/\aa link\x1b]8;;\a and words\r\n"), make([]core.Cell, 80*124), make([]core.Extra, 80*124)
	var dirty, wraps, planes []uint64
	pass := func() {
		k.Feed(in)
		dirty, _ = k.Damage(dirty)
		k.State()
		k.Rows(cells, -100, 124)
		wraps = k.Wraps(wraps, -100, 124)
		planes = k.Planes(planes, -100, 124)
		k.Extras(extras, -100, 124)
	}
	if n := testing.AllocsPerRun(1000, pass); n != 0 {
		t.Errorf("a pass over a frame's calls allocates %v times", n)
	}
}

// A call writes all of the memory it is lent and none beside it, whether its core was made
// of the size it has, resized to it or loaded; nothing of a buffer too small for what it
// has; and a row however far past either end as an erased one
func TestACallWritesTheMemoryItIsLentAlone(t *testing.T) {
	l, tier := library(t)
	const cols, rows, n = 40, 66, 129 // rows asked for: from before history's to past the screen's
	made, resized, loaded := l.New(cols, rows, 20), l.New(1, 1, 20), l.New(1, 1, 0)
	resized.Resize(cols, rows)
	for part := 0; ; part++ {
		p := made.Save(nil, part)
		if !loaded.Load(p) {
			t.Fatalf("part %d is refused", part)
		}
		if len(p) == 0 {
			break
		}
	}
	for how, k := range map[string]core.Core{"made": made, "resized": resized, "loaded": loaded} {
		t.Run(how, func(t *testing.T) { writes(t, tier, k, cols, rows, n) })
	}
}

// writes holds k, of cols by rows, to that, for n rows that begin before its history
func writes(t *testing.T, tier coretest.Tier, k core.Core, cols, rows, n int) {
	k.Feed([]byte(strings.Repeat("words\r\n", 100) + "e\u0301\x1b]2;a title\a\x1b]8;;a:link\ax\x1b]52;c;aGk=\a"))
	if cells := lent(t, "core_rows", core.Cell{Rune: 1 << 30}, n*cols, func(s []core.Cell) { k.Rows(s, -30, n) }); slices.Contains(cells, core.Cell{Rune: 1 << 30}) {
		t.Error("core_rows leaves cells unwritten")
	}
	if extras := lent(t, "core_extras", core.Extra{Kind: 9}, n*cols, func(s []core.Extra) { k.Extras(s, -30, n) }); slices.Contains(extras, core.Extra{Kind: 9}) {
		t.Error("core_extras leaves extras unwritten")
	}
	for what, c := range map[string]struct {
		bits int
		call func(dst []uint64) []uint64
	}{
		"core_wraps":  {n, func(dst []uint64) []uint64 { return k.Wraps(dst, -30, n) }},
		"core_planes": {n, func(dst []uint64) []uint64 { return k.Planes(dst, -30, n) }},
		"core_damage": {rows, func(dst []uint64) []uint64 { dst, _ = k.Damage(dst); return dst }},
	} {
		w := (c.bits + 63) / 64
		if words := lent(t, what, ^uint64(0), w, func(s []uint64) { w = len(c.call(s)) }); w != len(words) || words[w-1]>>(c.bits%64) != 0 {
			t.Errorf("%s gives %d words for %d rows, %b", what, w, c.bits, words)
		}
	}
	lent(t, "core_palette", 1, core.PaletteLen, func(s []uint32) { k.Palette(s) })
	for what, call := range map[string]func(dst []byte) []byte{
		"core_link":      func(dst []byte) []byte { return k.Link(dst, 1) },
		"core_cluster":   func(dst []byte) []byte { return k.Cluster(dst, core.ClusterFirst) },
		"core_title":     k.Title,
		"core_clipboard": func(dst []byte) []byte { dst, _ = k.Clipboard(dst, core.SelClipboard); return dst },
		"core_save":      func(dst []byte) []byte { return k.Save(dst, 0) },
		"core_replies":   func(dst []byte) []byte { k.Feed([]byte("\x1b[c")); return k.Replies(dst) },
	} {
		want := call(nil)
		if len(want) == 0 && tier < coretest.Tier2 {
			continue // what it gives is of a tier the library's cores have yet to pass
		} else if len(want) == 0 {
			t.Fatalf("%s has nothing", what)
		}
		small := lent(t, what, 0xff, len(want)-1, func(s []byte) {
			if got := call(s[:0]); !bytes.Equal(got, want) {
				t.Errorf("%s gives %q, and given too little room first %q", what, want, got)
			}
		})
		if len(bytes.Trim(small, "\xff")) > 0 {
			t.Errorf("%s has %q, and writes %q where it does not fit", what, want, small)
		}
		if got := lent(t, what, 0xff, len(want), func(s []byte) { call(s[:0]) }); !bytes.Equal(got, want) {
			t.Errorf("%s has %q, and writes %q where it just fits", what, want, got)
		}
	}
	for _, y := range []int{-1 << 40, 1 << 40} {
		row := make([]core.Cell, cols)
		if k.Rows(row, y, 1); row[0].Rune != 0 {
			t.Errorf("row %d is %+v", y, row[0])
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("a slice too short for the rows asked for is written past")
		}
	}()
	k.Rows(make([]core.Cell, 2*cols-1), 0, 2)
}

// lent is n of mark that a call was lent, with one more on either side for it to leave
func lent[T comparable](t *testing.T, what string, mark T, n int, call func(s []T)) []T {
	t.Helper()
	all := slices.Repeat([]T{mark}, n+2)
	call(all[1 : 1+n : 1+n])
	if all[0] != mark || all[n+1] != mark {
		t.Errorf("%s writes beside the memory it is lent", what)
	}
	return all[1 : 1+n]
}

// Bytes lent to a call are given back as it returns, and the library is told to let go of
// a core that nothing here holds
func TestNothingIsHeldPastItsUse(t *testing.T) {
	l, err := Open(stub(t, core.ABI, ""))
	if err != nil {
		t.Fatal(err)
	}
	gone := make(chan uintptr, 1)
	l.fn[fnFree] = purego.NewCallback(func(c uintptr) uintptr { gone <- c; return 0 })
	k, in := l.New(80, 24, 0), make([]byte, 64)
	lent := weak.Make(&in[0])
	k.Feed(in)
	runtime.GC()
	if lent.Value() != nil {
		t.Error("a core holds the bytes it was fed")
	}
	runtime.KeepAlive(k)
	runtime.GC()
	select {
	case c := <-gone:
		if c != 1 {
			t.Errorf("core %d is let go of, and the stub's are 1", c)
		}
	case <-time.After(10 * time.Second):
		t.Error("a core that nothing holds is kept")
	}
}

// stub is a library in C of version abi that has every function but lacking, none of
// which does anything; a core of it is 1
func stub(t testing.TB, abi int, lacking string) string {
	t.Helper()
	out, err := exec.Command("go", "env", "CC").Output()
	cc := strings.Fields(string(out))
	if err != nil || len(cc) == 0 {
		t.Skip("go env CC names no compiler")
	}
	if _, err := exec.LookPath(cc[0]); err != nil {
		t.Skip(err)
	}
	var src strings.Builder
	for i, name := range names {
		if n := map[int]int{fnABI: abi, fnNew: 1}[i]; name != lacking {
			fmt.Fprintf(&src, "long %s(void) { return %d; }\n", name, n)
		}
	}
	dir := t.TempDir()
	c, lib := filepath.Join(dir, "stub.c"), filepath.Join(dir, "stub.so")
	if err := os.WriteFile(c, []byte(src.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(cc[0], append(cc[1:], "-shared", "-fPIC", "-o", lib, c)...).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return lib
}

// A wrong library is refused by what is wrong with it, and leaves none to make a core of
func TestAWrongLibraryIsRefusedByName(t *testing.T) {
	refused := func(path string, by ...string) {
		t.Helper()
		l, err := Open(path)
		if l != nil || err == nil {
			t.Fatalf("%s is taken for a core library", path)
		}
		for _, name := range by {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("%s is refused by %q, which names no %s", path, err, name)
			}
		}
	}
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	refused("libc.so.6", filepath.Join(here, "libc.so.6")) // no library here, nor looked for among the system's
	refused(stub(t, core.ABI, "core_extras"), "core_extras")
	refused(stub(t, core.ABI+1, "core_extras"), fmt.Sprint("version ", core.ABI+1), fmt.Sprint("of ", core.ABI))
}

// What a call across costs: 64 KiB fed, a screen of 120 by 40 read and its damage taken,
// of the core in Go, of the library and of one in C that does nothing, the way alone
func BenchmarkCall(b *testing.B) {
	l, _ := library(b)
	nothing, err := Open(stub(b, core.ABI, ""))
	if err != nil {
		b.Fatal(err)
	}
	in := bytes.Repeat([]byte("INFO 2026-12-21T08:32:20Z core/vt/vt.go:142: connection established, 42 of 0x7f3a2c tokens\r\n"), 800)[:64<<10]
	cells, dirty := make([]core.Cell, 120*40), []uint64(nil)
	calls := []struct {
		name string
		call func(k core.Core)
	}{
		{"Feed", func(k core.Core) { k.Feed(in) }},
		{"Rows", func(k core.Core) { k.Rows(cells, 0, 40) }},
		{"Damage", func(k core.Core) { dirty, _ = k.Damage(dirty) }},
	}
	for _, of := range []struct {
		name string
		new  coretest.New
	}{{"go", inGo}, {"library", l.New}, {"nothing", nothing.New}} {
		k := of.new(120, 40, 10000)
		for range 32 { // past its history
			k.Feed(in)
		}
		for _, c := range calls {
			b.Run(c.name+"/"+of.name, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					c.call(k)
				}
			})
		}
	}
}
