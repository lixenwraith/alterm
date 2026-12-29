package coretest

import (
	"bytes"
	"embed"
	"encoding/binary"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
)

// tells is a program that brings out what no call reads of a core, on the screen shown
// and then on the other: the pen, the character sets, REP's rune, the tab stops, the
// margins, the modes and those XTSAVE kept, the key flags, the cursors saved, the colors
// asked for and the next link's number
const tells = "x\x1b[2b" + told + "\x1b[?47h" + told + "\x1b[?47l" + told +
	"\x1b[?1;5;6;7;25;45;66;69;1000;1002;1003;1004;1006;1045;2004;2026;2031;47r" + told + "\x1b]8;id=a;u\al\x1bc"

const told = "\x1bP$qm\x1b\\\x1bP$qr\x1b\\\x1bP$qs\x1b\\\x1bP$q\"q\x1b\\\x1bP$q*x\x1b\\" +
	"\x1b[4$p\x1b[20$p\x1b[?6$p\x1b[?7$p\x1b[?45$p\x1b[?69$p\x1b[?1045$p\x1b[?2031$p" +
	"\x1bP+q4d73;5463\x1b\\\x1b[c\x1b]52;s;?\x1b\\\x1b]52;;?\a" +
	"\x1b]4;1;?;256;?;257;?;258;?;259;?;260;?\a\x1b]10;?;?;?;?;?;?;?;?;?;?\a" +
	"\x1b[?6n\x1b[?u\x1b[<u\x1b[?ulq\x0el\x0fq\x1b7\r\t1\t2\t3\x1b8\x1b[1K" +
	"\x1b8\x1b[?6nq\x1b[2b\x1bP$qm\x1b\\\x1b[?2K\x1b[3;1H\n\n"

// tell feeds k tells, and answers what it was asked for a selection
func tell(k core.Core) {
	k.Feed([]byte(tells))
	for n := range uint32(10) {
		k.Answer(k.State().Asks+1-n, fmt.Append(nil, "answer ", n))
	}
}

// blocks are the first of each run of a saved core's parts, of which every one but the first may be
// left out, with those behind it
var blocks = [...]int{0, -1, core.PartLate, core.PartLines}

// save is k saved, a part after another, a block behind the one before, none past what a caller
// has room for
func save(t testing.TB, k core.Core, in []byte) (parts [][]byte) {
	t.Helper()
	for i, from := range blocks {
		for n := from; ; {
			p := k.Save([]byte("kept"), n)
			if string(p[:min(4, len(p))]) != "kept" || len(p) > 4+core.PartMost {
				t.Fatalf("%q: part %d of the core saved is %d bytes behind %q, of %d at most", in, len(parts), len(p)-4, p[:min(4, len(p))], core.PartMost)
			}
			if len(p) == 4 {
				break
			}
			if parts = append(parts, p[4:]); i == 0 {
				n++
			} else {
				n--
			}
		}
	}
	return parts
}

// ended is how many parts k is saved in, as save has them, up to the end of each block but the last
func ended(k core.Core) (ends []int) {
	n := 0
	for i, from := range blocks[:len(blocks)-1] {
		step := 1
		if i > 0 {
			step = -1
		}
		for ; len(k.Save(nil, from)) > 0; from += step {
			n++
		}
		ends = append(ends, n)
	}
	return ends
}

// load gives k the parts of a saved core and the empty one that ends them, and reports
// whether it took them all
func load(k core.Core, parts [][]byte) bool {
	return !slices.ContainsFunc(append(slices.Clip(parts), nil), func(p []byte) bool { return !k.Load(p) })
}

// made is a core made of parts, those of one fed in, which it is saved as again
func made(t testing.TB, new New, parts [][]byte, in []byte) core.Core {
	t.Helper()
	k := new(1, 1, 0) // the size and the bound of history are the saved core's
	if !load(k, parts) {
		t.Fatalf("%q: the core saved is refused", in)
	}
	if !slices.EqualFunc(save(t, k, in), parts, bytes.Equal) {
		t.Fatalf("%q: a core made of the one saved is saved as another", in)
	}
	return k
}

// CheckLoad holds a core to what any bytes taken for a saved core must leave, for a core's
// own fuzz target: refused, or one that is sound, and goes on so. The bytes are those of a
// core fed in with put over them from at on, or below 0 put alone, as a file of testdata
// has them.
func CheckLoad(t testing.TB, new New, in []byte, at int, put []byte) {
	t.Helper()
	if at < 0 {
		goesOn(t, new, split(put), fmt.Sprintf("%q", put))
		return
	}
	k := new(12, 5, 4)
	k.Feed(in)
	goesOn(t, new, alter(save(t, k, in), at, put), fmt.Sprintf("%q, %q put at %d", in, put, at))
}

// FuzzLoad is a core's own fuzz target: CheckLoad on cores saved, those kept of each form
// among them, with bytes put over them, and on what the fuzzer makes of both
func FuzzLoad(f *testing.F, new New) {
	for _, s := range []string{"ab\r\ncd\r\n\n\n\n\n", "\x1b[?47h漢字e\u0301\x1b]8;;u\ax\x1b[4;58:5:3my\x1b7\x1b[?69h\x1b[2;5s", "\x1b[1\"qab\x1b[?6h\x1b[2;4r\x1b[12;3"} {
		for at := range 40 {
			f.Add([]byte(s), 7*at, []byte{byte(at)})
		}
	}
	for _, file := range keptCores() {
		f.Add([]byte(nil), -1, join(file.parts))
	}
	f.Fuzz(func(t *testing.T, in []byte, at int, put []byte) { CheckLoad(t, new, in, at, put) })
}

// alter is a saved core's parts, put over their bytes from at on
func alter(parts [][]byte, at int, put []byte) [][]byte {
	all := bytes.Join(parts, nil)
	copy(all[at%len(all):], put)
	parts = slices.Clone(parts)
	for i, p := range parts {
		parts[i], all = all[:len(p)], all[len(p):]
	}
	return parts
}

// goesOn loads parts and holds a core that takes them to be sound, and to stay so through
// what programs and resizes do: its lines numbered on, and no link's number given twice
func goesOn(t testing.TB, new New, parts [][]byte, what string) {
	t.Helper()
	if len(parts) == 0 || len(parts[0]) < 14 || binary.LittleEndian.Uint32(parts[0][6:]) > 256 || binary.LittleEndian.Uint32(parts[0][10:]) > 256 {
		return // a screen that size is memory alone
	}
	k := new(1, 1, 0)
	if !load(k, parts) {
		return
	}
	in, was := []byte(what), k.State()
	if _, scrolled := k.Damage(nil); uint64(scrolled) > was.Lines {
		t.Fatalf("%s: a core made of them scrolled %d lines of %d", what, scrolled, was.Lines)
	}
	for sel := range core.Selections {
		if _, at := k.Clipboard(nil, sel); at > was.Copies {
			t.Fatalf("%s: a core made of them put selection %d at %d of %d", what, sel, at, was.Copies)
		}
	}
	for _, size := range [][2]int{{0, 0}, {12, 3}, {12, 9}, {7, 4}, {30, 9}, {1, 1}, {12, 5}} {
		if size[0] > 0 {
			k.Resize(size[0], size[1])
		}
		st := k.State()
		if st.CursorX < 0 || st.CursorX >= st.Cols || st.CursorY < 0 || st.CursorY >= st.Rows || uint64(st.History) > st.Lines ||
			st.Cols != was.Cols && st.Lines < was.Lines+anew {
			t.Fatalf("%s: a core made of them, resized to %v, has the state %+v after %+v", what, size, st, was)
		}
		was = st
		most := uint32(0)
		// What each cursor writes: the one in force, and those saved on either screen
		for _, more := range []string{"\x1b[b\x1b[4mab漢", "\x1b[?47h\x1b8\x1b[4mc", "\x1b[?47l\x1b8\x1b[4mc"} {
			k.Feed([]byte(more))
			s := snap(k)
			s.sound(t, in)
			for _, e := range s.extras {
				most = max(most, e.Link)
			}
		}
		for i := range uint64(9) { // of the lines numbered as they are and as they were, and past either
			at, is := where(k, st.Lines-i<<32, int(i*i)-20, int(i), 50)
			if now := k.State(); is == core.WhereFound && (at.Y < -now.History || at.Y >= now.Rows || at.X < 0 || at.X > now.Cols) || is > core.WhereMore {
				t.Fatalf("%s: a core made of them has a row of before at %v, of the state %+v", what, at, now)
			}
		}
		k.Feed([]byte("\x1b7\x1b[2S\x1b[T\x1b[?6;69l\x1b[r\x1b[4l\x1b[H\x1b]8;id=1;https://example.org/\aA\r\n\x1b]8;;" + strconv.Itoa(size[0]) + "\aB\x1b]8;;\a"))
		row, other := make([]core.Extra, k.State().Cols), make([]core.Extra, k.State().Cols)
		k.Extras(row, 0, 1)
		if k.Extras(other, 1, 1); other[0].Link != 0 && (other[0].Link <= most || other[0].Link == row[0].Link) { // but one of a core of no links
			t.Fatalf("%s: a core made of them names a new link %d, one of its others %d and the link it holds %d", what, other[0].Link, most, row[0].Link)
		}
	}
	tell(k)
	snap(k).sound(t, in)
}

// split is the parts of a file of testdata, each behind its length in four bytes, ended by
// an empty one
func split(b []byte) (parts [][]byte) {
	for len(b) >= 4 {
		n := int(binary.LittleEndian.Uint32(b))
		if b = b[4:]; n == 0 || n > len(b) {
			break
		}
		parts, b = append(parts, b[:n]), b[n:]
	}
	return parts
}

// join is parts as split reads them
func join(parts [][]byte) (b []byte) {
	for _, p := range append(slices.Clip(parts), nil) {
		b = append(binary.LittleEndian.AppendUint32(b, uint32(len(p))), p...)
	}
	return b
}

// ends holds a core to refuse a saved core that is not whole: one that ends early, though
// at a part's end, one of a part too many, of one cut short or with a byte left over, and
// one of a form it does not know
func ends(t *testing.T, new New) {
	in := []byte(wealth)
	k, less := wealthy(new, in), new(1, 1, 0)
	parts := save(t, k, in)
	ends := ended(k)
	end := ends[0]
	if !load(new(80, 24, 1000), parts) {
		t.Fatal("the core saved is refused")
	}
	if a, b := snap(k), snap(less); !load(less, parts[:end]) {
		t.Error("a core saved less what a shell said is refused")
	} else if b = snap(less); len(a.marks) == 0 || len(b.marks) > 0 || b.dir != "" || b.state.Commands > 0 || b.state.Mark > 0 || !slices.Equal(a.cells, b.cells) {
		t.Errorf("a core made of one saved, less what a shell said, is\n%s\nfor\n%s", b, a)
	}
	// Less which commands its marks are of, each end that says a status but 0 is a failed one's
	full, less := new(10, 4, 4), new(1, 1, 0)
	full.Feed([]byte("\x1b]133;D;1\a" + markA + markB + markC + "\x1b]52;c;?\ax\x1b]133;D;2\a"))
	first := ended(full)[0]
	if parts := save(t, full, in); !load(less, parts[:first+2]) || len(parts) != first+5 {
		t.Errorf("a core saved in %d and %d parts, less which commands its marks are of, is refused", first, len(parts)-first)
	} else if a, b := snap(full), snap(less); len(a.failed) != 2 || fmt.Sprint(a.marks, a.failed[0]) != fmt.Sprint(b.marks, b.failed[1]) || len(b.failed) != 4 ||
		slices.ContainsFunc(b.marks, func(m signed) bool { return m.Command != 0 }) || a.state.Asks != 1 || b.state.Asks != 0 {
		t.Errorf("a core made of one saved, less which commands its marks are of, is\n%s\nfailed %v, for\n%s\nfailed %v", b, b.failed, a, a.failed)
	} else {
		made(t, new, save(t, less, in), in)
	}
	refused := func(what string, parts [][]byte) {
		t.Helper()
		if load(new(80, 24, 1000), parts) {
			t.Errorf("a saved core %s is taken", what)
		}
	}
	for n := range parts {
		if !slices.Contains(ends, n) {
			refused(fmt.Sprintf("that ends after %d of %d parts", n, len(parts)), parts[:n])
		}
		refused(fmt.Sprintf("whose part %d is cut short", n), slices.Concat(parts[:n], [][]byte{parts[n][:len(parts[n])-1]}, parts[n+1:]))
		refused(fmt.Sprintf("whose part %d has a byte left over", n), slices.Concat(parts[:n], [][]byte{append(slices.Clone(parts[n]), 0)}, parts[n+1:]))
	}
	refused("of a part too many", append(slices.Clip(parts), parts[len(parts)-1]))
	// What another version of the form may mean by a bit this one has no use of
	for what, at := range map[string]int{"mode": 86, "setting": 90, "mark of a cursor": 124, "mark of a row": len(bytes.Join(parts[:end-1], nil))} {
		all := bytes.Join(parts, nil)
		refused("with a "+what+" it does not know", alter(parts, at, []byte{all[at], all[at+1], all[at+2], 0x80}[map[bool]int{true: 3}[at >= 124]:]))
	}
	for _, form := range []uint16{core.Form + 1, core.FormLeast - 1} {
		other := slices.Clone(parts[0])
		binary.LittleEndian.PutUint16(other[4:], form)
		refused(fmt.Sprintf("of form %d", form), slices.Concat([][]byte{other}, parts[1:]))
	}
}

// altered loads a saved core with each of its bytes in turn another, and with four of them
// all ones, as the number of nothing is
func altered(t *testing.T, new New) {
	k := wealthy(new, []byte(wealth))
	k.Damage(nil) // the lines scrolled stand in for those of history else
	parts := save(t, k, []byte(wealth))
	for at, b := range bytes.Join(parts, nil) {
		for _, put := range [][]byte{{0}, {1}, {2}, {3}, {4}, {5}, {0x20}, {0x7f}, {0x80}, {0xff}, {b + 1}, {b - 1}, {b ^ 0x20}, {0xff, 0xff, 0xff, 0xff}} {
			goesOn(t, new, alter(parts, at, put), fmt.Sprintf("the saved core of coretest's wealth, %x put at %d", put, at))
		}
	}
}

// largest saves a core that holds as much as one may of all but rows, and rows of cells
// each unlike the next, and holds each part to PartMost
func largest(t *testing.T, tier Tier, new New) {
	k := new(300, 60, 200)
	var in []byte
	if tier >= Tier2 {
		uri := strings.Repeat("u", 2040)
		for i := range 1024 {
			in = fmt.Appendf(in, "\x1b]8;id=%0246d;%s%04d\aL", i, uri, i)
		}
		for i := range core.ClusterMost {
			in = utf8.AppendRune(append(in, "x\r"...), rune(0x4e00+i%20000))
			in = append(in, strings.Repeat("\u0301", 1+i/20000)...)
		}
		data := strings.Repeat("QUJD", 1<<18-8)
		in = append(in, "\x1b]52;c;"+data+"\a\x1b]52;p;"+data+"\a\x1b]2;"+strings.Repeat("t", 4000)+"\a"...)
		k.Feed(in)
		in = slices.Repeat([]byte("\x1b]4;1;?\a"), 1<<17) // answers, up to what may wait
	}
	for i := range 60 * 300 {
		in = fmt.Appendf(in, "\x1b[%d;58:5:%dm\u0416", 30+i%8, i%256)
	}
	in = append(in, "\x1b]52;c;"+strings.Repeat("Q", 1<<20)...)
	k.Feed(in)
	named := []byte("the largest core")
	a, b := snap(k), snap(made(t, new, save(t, k, named), named))
	if b.replies = a.replies; !a.equal(b) { // k's were taken
		t.Error("a core made of the largest is not it")
	}
}

// wealth is a program that leaves something in everything a saved core has: lines from
// before an erase and rows lost to a shorter screen, both screens, history, pairs and one's
// padding, clusters, links, selections, colors, cursors saved, margins, tab stops, modes,
// those kept, key flags on both screens, a title, a shell's marks on both and its directory, answers
// and a sequence half read
const wealth = "\x1b[?2031h\n\n\n\n\n\n\n\n\n\n\x1b[2J\x1b[Hfirst\r\n\r\n\r\n\r\n\r\n\r\nlost\x1b[2;1H\x00" +
	"\x1b[?1000;2004h\x1b[?1000;1006;2004s\x1b[>5u\x1b[>1u\x1b]0;a title\a\x1b]4;1;#102030;200;rgb:4/5/6\a\x1b]10;#a0b0c0\a\x1b]12;#010203\a\x1b]5;0;#040506\a" +
	"\x1b]52;c;aGVsbG8=\a\x1b]52;p;d29ybGQ=\a\x1b]52;c;?\a\x1b]52;p;?\x1b\\plain text that wraps over rows\r\n\x1b[1;31mred \x1b[4:3;58;2;9;8;7mcurly\x1b[0m\r\n" +
	"\x1b]8;id=1;https://example.org/\x1b\\link\x1b]8;;\x1b\\ e\u0301👨\u200d👩 漢字漢字漢字漢\r\n\x1b[1\"qkept\x1b[0\"q\x1b[44m\x1b[K\r\n" +
	markA + "$ " + markB + "sh\r\n\x1b]133;C;cmdline_url=sh%20-c%20%1b\a\x1b]7;file://host/dir\a" + "\x1b]133;D;130\a\r\n" + markA + markB +
	"\x1b[3g\x1b[1;4H\x1bH\x1b[1;9H\x1bH\x1b[4;2H\x1b[32m\x1b7\x1b[?47h" + markC + "\x1b[=9;1ualternate\x1b[2;3H\x1b[7m\x1b)0\x0e\x1b7\x1b[?69h\x1b[2;11s\x1b[2;4r\x1b[?6h" +
	"\x1b[3;3Hlqk\x1b[c\x1b[6 q\x1b[4h\x1b[?45h\x1b[2*x\x1b[38;2;1;2"

// wealthy is a core of 12 by 8 fed in, wealth or a program kept, to its NUL, where the
// screen is made 12 by 5
func wealthy(new New, in []byte) core.Core {
	k := new(12, 8, 4)
	taller, rest, _ := bytes.Cut(in, []byte{0})
	k.Feed(taller)
	k.Resize(12, 5)
	k.Feed(rest)
	return k
}

// forms holds one core saved by each version of the form, as it was the day that was new,
// and the program it had been fed
//
//go:embed testdata
var forms embed.FS

// kept holds a core to every version of the form there was, one kept of each and more where parts
// came to it since: it takes those of each it says it takes, as the core it was, and refuses the
// others by their version
func kept(t *testing.T, new New) {
	least := 0
	for _, file := range keptCores() {
		in, err := forms.ReadFile("testdata/" + file.name + ".in")
		if err != nil {
			t.Fatal(err)
		}
		form := int(binary.LittleEndian.Uint16(file.parts[0][4:]))
		least = max(least, form)
		k := new(1, 1, 0)
		if took := load(k, file.parts); took != (form >= core.FormLeast) {
			t.Errorf("a core of form %d is taken: %v; core.FormLeast is %d", form, took, core.FormLeast)
		} else if took {
			was := wealthy(new, in)
			if n := len(file.parts); slices.Contains(ended(was), n) { // of before there were the blocks behind
				parts := save(t, was, in)[:n]
				if was = new(1, 1, 0); !load(was, parts) {
					t.Fatal("the core saved is refused")
				}
			}
			alike(t, was, k, "its program leaves and the core kept as "+file.name)
		}
	}
	if least != core.Form {
		t.Fatalf("no core of form %d is kept", core.Form)
	}
}

// keptCore is a core of testdata by its file's name
type keptCore struct {
	name  string
	parts [][]byte
}

func keptCores() (all []keptCore) {
	files, _ := forms.ReadDir("testdata")
	for _, f := range files {
		if name, ok := strings.CutSuffix(f.Name(), ".core"); ok {
			b, _ := forms.ReadFile("testdata/" + f.Name())
			all = append(all, keptCore{name, split(b)})
		}
	}
	return all
}

// Swap holds two cores to the one form they save themselves in: what either saves the
// other takes, and goes on as
func Swap(t *testing.T, a, b New) {
	for _, way := range [][2]New{{a, b}, {b, a}} {
		k, to := wealthy(way[0], []byte(wealth)), way[1](1, 1, 0)
		if !load(to, save(t, k, []byte(wealth))) {
			t.Fatal("one core refuses what the other saved")
		}
		alike(t, k, to, "a core saved and the one another made of it")
	}
}

// alike holds two cores fed a program that ends in the middle of a sequence to be one: as
// they are, once it ends, and in what they tell of themselves
func alike(t *testing.T, a, b core.Core, what string) {
	t.Helper()
	for _, more := range []string{"", ";3mx", tells} {
		if more == tells {
			tell(a)
			tell(b)
		} else {
			a.Feed([]byte(more))
			b.Feed([]byte(more))
		}
		if x, y := snap(a), snap(b); !x.equal(y) {
			t.Fatalf("%s, fed %q, differ:\n%s\nand\n%s", what, more, x, y)
		}
	}
}
