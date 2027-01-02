//go:build linux || freebsd

package server

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// anyLayout is a layout that a server may have, after any run of sessions put and of changes
func anyLayout(rng *rand.Rand, steps int) *layout {
	l := &layout{At: rng.Int64(), Over: rng.IntN(2) == 0}
	word := func() string {
		return []string{"", "sh", "nvim", "a b", "é", "x\\'y", strings.Repeat("n", wire.MaxName)}[rng.IntN(7)]
	}
	for range steps {
		if rng.IntN(3) > 0 || len(l.Sessions) == 0 {
			if l.Tree.plant(l.Last+1, l.Tree.anyPlace(rng)) == nil {
				l.Last++
				l.Sessions = append(l.Sessions, placed{l.Last, 1 + rng.IntN(300), 1 + rng.IntN(99), word(), []string{"", "/", "/usr", "/gone/for good\n"}[rng.IntN(4)], nil})
			}
			continue
		}
		ends, _ := l.Tree.change(l.Tree.anyChange(rng))
		l.Sessions = slices.DeleteFunc(l.Sessions, func(p placed) bool { return slices.Contains(ends, p.ID) })
	}
	return l
}

// calls has some of l's panes be on an ssh, by arguments that a line takes or that none does
func (l *layout) calls(rng *rand.Rand) *layout {
	for i := range l.Sessions {
		if rng.IntN(2) == 0 {
			l.Sessions[i].Program = "ssh"
			l.Sessions[i].Args = [][]string{nil, {"far.lan"}, {"me@far"}, {"far"}, {"-v"}, {"-oProxyCommand=id", "far"}, {"far", "id"}, {"far;id"}, {"$(id)"}, {"far\rid\r"}, {""}, {"\xff"}, {"a b"}}[rng.IntN(13)]
		}
	}
	return l
}

// hosts is what the settings of keeping let an ssh have for its one argument, and called what is
// typed for one of args, "" for nothing
var hosts = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@-]*$`)

func called(args []string) string {
	if len(args) != 1 || !hosts.MatchString(args[0]) {
		return ""
	}
	if strings.Contains(args[0], "@") {
		return "ssh -- '" + args[0] + "'\r"
	}
	return "ssh -- " + args[0] + "\r"
}

// pins has some of l's panes be pinned
func (l *layout) pins(rng *rand.Rand) *layout {
	for at := range l.Tree.Pins {
		if len(l.Sessions) > 0 && rng.IntN(3) == 0 {
			l.Tree.pin(nil, 0, &wire.Change{ID: l.Sessions[rng.IntN(len(l.Sessions))].ID, Place: wire.Place{At: at + 1}})
		}
	}
	return l
}

func (l *layout) String() string {
	return fmt.Sprintf("%v; %d last\n%+v", &l.Tree, l.Tree.Last, l.Sessions)
}

func (l *layout) sound() error {
	var ids []uint32
	for _, p := range l.Sessions {
		ids = append(ids, p.ID)
	}
	return l.Tree.sound(ids)
}

// Any layout a server can have is read as it was kept. Cut at any byte, or with any byte another,
// it is refused whole; and so it is with its sum made good, or it is a layout a server can have.
func TestALayoutIsReadAsItWasKeptOrRefused(t *testing.T) {
	for seed := range uint64(300) {
		rng := rand.New(rand.NewPCG(seed, 29))
		l := anyLayout(rng, int(seed)%60).calls(rng)
		if seed%3 == 0 {
			l.pins(rng)
		}
		b := l.bytes()
		got, err := parseLayout(b)
		if err != nil || got.String() != l.String() || got.At != l.At || got.Over != l.Over || got.Last != l.Last {
			t.Fatalf("seed %d: kept as\n%v\nit is read, %v, as\n%v", seed, l, err, got)
		}
		if at := time.Unix(5, 6); seed%2 == 0 {
			if got, err := parseLayout(stamped(b, at, true)); err != nil || got.At != at.UnixNano() || !got.Over || got.String() != l.String() {
				t.Fatalf("seed %d: stamped it is read, %v, as\n%v", seed, err, got)
			}
		}
		if seed%20 != 7 {
			continue
		}
		for n := range b {
			if got, err := parseLayout(b[:n]); err == nil {
				t.Fatalf("seed %d: %d of its %d bytes are read as\n%v", seed, n, len(b), got)
			}
			other := slices.Clone(b)
			other[n] ^= byte(1 + rng.IntN(255))
			if got, err := parseLayout(other); err == nil {
				t.Fatalf("seed %d: with byte %d another it is read as\n%v", seed, n, got)
			}
			if got, err := parseLayout(summed(other[:len(other)-4])); err == nil && got.sound() != nil {
				t.Fatalf("seed %d: with byte %d another it is read as\n%v\n%v", seed, n, got, got.sound())
			}
		}
	}
}

// A layout whose pins no server had is refused: of a pane that is not there, or of one at two places
func TestALayoutOfOtherPinsIsRefused(t *testing.T) {
	for _, c := range []struct {
		pins [2]uint32
		ok   bool
	}{{[2]uint32{1, 2}, true}, {[2]uint32{0, 1}, true}, {[2]uint32{0, 3}, false}, {[2]uint32{2, 2}, false}} {
		l := &layout{Last: 9, Sessions: []placed{{ID: 1, Cols: 9, Rows: 9}, {ID: 2, Cols: 9, Rows: 9}}}
		l.Tree.plant(1, wire.Place{})
		l.Tree.plant(2, wire.Place{})
		copy(l.Tree.Pins[:], c.pins[:])
		if _, err := parseLayout(l.bytes()); (err == nil) != c.ok {
			t.Errorf("with the pins %v it is read with %v", c.pins, err)
		}
	}
}

// Every field of a layout is kept, and one kept by this version is read by the next, or refused
// as a decision
func TestAKeptLayoutHoldsBetweenVersions(t *testing.T) {
	full := &layout{}
	every(reflect.ValueOf(full).Elem(), new(int))
	p, back := &pack{}, &layout{}
	full.walk(p, keptVersion)
	p.read = true
	back.walk(p, keptVersion)
	if p.bad || len(p.b) > 0 || !reflect.DeepEqual(back, full) {
		t.Errorf("a layout of every field is read as\n%+v\nand was\n%+v", back, full)
	}
	var b []byte
	for version := 1; version <= keptVersion; version++ {
		l := anyLayout(rand.New(rand.NewPCG(1, 29)), 40)
		if l.At = 1; version > 1 {
			l.calls(rand.New(rand.NewPCG(2, 29)))
		}
		if version > 2 {
			l.pins(rand.New(rand.NewPCG(3, 29)))
		} else if n := l.bytes()[len(layoutMark)]; n != 2 {
			t.Errorf("with no pins a layout is of version %d, which an alterm of before does not read", n)
		}
		name := fmt.Sprintf("testdata/kept%d", version)
		kept, err := os.ReadFile(name)
		if b = l.bytes(); err != nil && *keep && version == keptVersion {
			kept, err = b, os.WriteFile(name, b, 0o644)
		}
		if err != nil {
			t.Fatalf("no layout of version %d is there: %v", version, err)
		}
		if got, err := parseLayout(kept); (err == nil) != (version >= keptLeast) || err == nil && got.String() != l.String() || version == keptVersion && len(got.bytes()) != len(kept) {
			t.Errorf("the layout of version %d is read, %v, as\n%v", version, err, got)
		}
	}
	long, most := strings.Repeat("n", wire.MaxName), &layout{}
	args := slices.Repeat([]string{strings.Repeat("a", config.ArgsMost/config.ArgCount)}, config.ArgCount)
	for id := range uint32(wire.MaxSessions) {
		most.Tree.plant(id+1, wire.Place{Name: long[:250] + fmt.Sprintf("%06d", id)})
		most.Tree.Groups[id].Tabs[0].Name = long
		most.Sessions = append(most.Sessions, placed{id + 1, 9, 9, long, strings.Repeat("d", wire.MaxDir), args})
	}
	if n := len(most.bytes()); n > layoutMost {
		t.Errorf("a layout may have %d bytes, more than the %d that are read", n, layoutMost)
	}
	binary.LittleEndian.PutUint64(b[len(layoutMark):], keptVersion+1)
	if _, err := parseLayout(summed(b[:len(b)-4])); err == nil || !strings.Contains(err.Error(), "of form 4, and this alterm reads 1 to 3") {
		t.Errorf("one of the next version is refused with %v", err)
	}
}

// shelved is a server by cfg that found files on its shelf, and brought back what they hold, each
// session's program run by start; and that shelf's directory
func shelved(t testing.TB, cfg config.Config, files map[string][]byte, start func(uint32, uint32, []string, string, int, int) (program, error)) (*server, string) {
	t.Helper()
	path := filepath.Join(shortDir(t), "alterm", "server.sock")
	dir := config.State(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, b := range files {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := newServer(cfg, nil, nil)
	s.start, s.back = start, make(chan struct{})
	s.bringBack(path)
	t.Cleanup(func() {
		s.mu.Lock()
		for id, ss := range s.sessions {
			ss.prog.Close()
			delete(s.sessions, id)
		}
		s.mu.Unlock()
		s.leave()
		os.RemoveAll(dir)
	})
	return s, dir
}

// keeping is settings that keep sessions, with lines of each and nvim run again
func keeping(lines int) config.Config {
	cfg := config.Default()
	cfg.Shell, cfg.History = "/bin/shell", 10_000
	cfg.Restore = config.Restore{Every: time.Hour, History: lines, Programs: map[string][]config.Again{"nvim": {{File: "none/here", Run: []string{"no"}}, {Run: []string{"nvim", "-S"}}},
		"ssh": {{Args: []string{"[A-Za-z0-9_][A-Za-z0-9_.@-]*"}, Run: []string{"ssh", "--", "{1}"}}}}}
	return cfg
}

// bringsBack holds a start to its word on any file: it is refused with nothing run, or its groups,
// tabs and panes are ones that a server can have, change after change; and all that is run is the
// shell, and what is typed there the settings' line for a program they name
func bringsBack(t *testing.T, file []byte) bool {
	var mu sync.Mutex
	ran := map[uint32]*fake{}
	start := func(id, over uint32, argv []string, dir string, cols, rows int) (program, error) {
		mu.Lock()
		defer mu.Unlock()
		if st, err := os.Stat(dir); !slices.Equal(argv, []string{"/bin/shell"}) || err != nil || !st.IsDir() || ran[id] != nil || cols*rows > 1<<22 {
			t.Errorf("session %d runs %q in %q at %dx%d", id, argv, dir, cols, rows)
		}
		f := &fake{state: pty.State{Terminal: -1}, out: make(chan []byte), ended: make(chan struct{})}
		f.job = func() (string, string, time.Duration) { return "bash", "", 0 }
		f.edits.Store(true)
		ran[id] = f
		return f, nil
	}
	l, err := parseLayout(file)
	s, dir := shelved(t, keeping(0), map[string][]byte{keptNow: file}, start)
	was, lost := os.ReadFile(filepath.Join(dir, keptWas))
	if err != nil {
		if len(ran) > 0 || len(s.tree.Groups) > 0 || !strings.Contains(fmt.Sprint(s.says), "what was kept is not brought back: "+err.Error()) || lost != nil || !bytes.Equal(was, file) {
			t.Errorf("of a file refused with %v %d sessions run, the server tells %+v, and the file is there: %v", err, len(ran), s.says, lost)
		}
		return false
	}
	if len(ran) != len(l.Sessions) || len(s.sessions) != len(ran) {
		t.Errorf("of %d sessions %d run", len(l.Sessions), len(ran))
	}
	open := []uint32{}
	for _, p := range l.Sessions {
		open = append(open, p.ID)
		f, want := ran[p.ID], ""
		if _, err := os.Stat(p.Dir); p.Dir == "" || err != nil {
		} else if p.Program == "nvim" {
			want = "nvim -S\r"
		} else if p.Program == "ssh" {
			want = called(p.Args)
		}
		if got := f.sent(t, len(want)); got != want {
			t.Errorf("session %d, of %q %q in %q, is typed %q", p.ID, p.Program, p.Args, p.Dir, got)
		} else if want == "" && s.sessions[p.ID].again.Load() {
			t.Errorf("session %d, of %q %q in %q, is to be typed something", p.ID, p.Program, p.Args, p.Dir)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rng := rand.New(rand.NewPCG(uint64(len(file)), 1))
	for range 20 {
		if err := s.tree.sound(open); err != nil {
			t.Fatalf("it is brought back as\n%v\n%v", &s.tree, err)
		}
		if ends, _ := s.tree.change(s.tree.anyChange(rng)); len(ends) > 0 {
			open = slices.DeleteFunc(open, func(id uint32) bool { return slices.Contains(ends, id) })
		}
	}
	s.tree = tree{}
	return true
}

func TestAStartBringsBackASoundTreeOrNone(t *testing.T) {
	for seed := range uint64(40) {
		if !bringsBack(t, anyLayout(rand.New(rand.NewPCG(seed, 30)), int(seed)).calls(rand.New(rand.NewPCG(seed, 32))).bytes()) {
			t.Fatalf("the layout of seed %d is refused", seed)
		}
	}
	if bringsBack(t, []byte("no file of alterm's")) {
		t.Error("a file that is none is brought back")
	}
}

// A file with a program's arguments, any byte of which is another and its sum made good, is refused
// whole, or has nothing typed but what a line of the settings takes; and one whose arguments none
// takes has nothing typed, and says so
func TestArgumentsThatNoLineTakesAreNeverTyped(t *testing.T) {
	s, typed := newServer(keeping(0), nil, nil), 0
	l := &layout{Last: 1, Sessions: []placed{{1, 80, 24, "ssh", "/", []string{"me@far.lan"}}}}
	l.Tree.plant(1, wire.Place{})
	b := l.bytes()
	for n := range len(b) - 4 {
		for x := 1; x < 256; x++ {
			other := slices.Clone(b)
			other[n] ^= byte(x)
			l, err := parseLayout(summed(other[:len(other)-4]))
			if err != nil {
				continue
			}
			for _, p := range l.Sessions {
				argv, _ := s.again(&p)
				if p.Program == "ssh" && called(p.Args) != "" && argv != nil {
					if typed++; quoted(argv)+"\r" == called(p.Args) {
						continue
					}
				}
				if argv != nil && !(p.Program == "nvim" && slices.Equal(argv, []string{"nvim", "-S"})) {
					t.Fatalf("with byte %d %#x, of %q %q is typed %q", n, other[n], p.Program, p.Args, argv)
				}
			}
		}
	}
	if typed < 100 {
		t.Errorf("%d files that are others have anything typed", typed)
	}
	for _, args := range [][]string{nil, {}, {"-v"}, {"-oProxyCommand=id", "far"}, {"far", "id"}, {"far;id"}, {"far\r"}, {"far\n"}, {""}, {"\xff"}, {strings.Repeat("a", 1025)}} {
		if argv, why := s.again(&placed{Program: "ssh", Dir: "/", Args: args}); argv != nil || why == "" || s.keeps("ssh", args) != nil {
			t.Errorf("of %q is typed %q, %q", args, argv, why)
		}
	}
	if s.keeps("mysql", []string{"far"}) != nil || s.keeps("nvim", []string{"far"}) != nil || s.keeps("ssh", []string{"far"}) == nil {
		t.Error("arguments are kept where no line of the settings takes any, or not where one does")
	}
}

// A program's arguments are kept with it for as long as it is in front, where a line takes them, and
// past that where the server is told to end and it is gone from there by then; and not where the
// kernel tells those of another that came meanwhile
func TestAProgramsArgumentsAreKeptAsLongAsIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start, programs := fakes(1)
		s := newServer(keeping(0), nil, nil)
		s.start = start
		ss, err := s.open(&wire.Attach{Cols: 20, Rows: 5, Argv: []string{"/bin/ssh", "near"}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		f := <-programs
		defer f.Close()
		kept := func(when, name string, args ...string) {
			t.Helper()
			if ss.at.Program != name || !slices.Equal(ss.at.Args, args) {
				t.Errorf("%s %q is kept with %q, want %q with %q", when, ss.at.Program, ss.at.Args, name, args)
			}
		}
		kept("as it is started", "ssh", "near")
		is := func(group int32, args []string, names ...string) {
			f.group.Store(group)
			f.args = args
			f.job = func() (string, string, time.Duration) {
				name := names[0]
				if len(names) > 1 {
					names = names[1:]
				}
				return name, "/", 0
			}
		}
		ss.run()
		is(5, []string{"me@far"}, "ssh")
		f.write("x")
		time.Sleep(2 * lookSoon)
		synctest.Wait()
		kept("as it is looked at", "ssh", "me@far")
		is(6, nil, "shell")
		ss.located(true)
		kept("as the server is told to end", "ssh", "me@far")
		ss.located(false)
		kept("with a shell in front", "shell")
		is(7, []string{"far;id"}, "ssh")
		ss.located(false)
		kept("where no line takes them", "ssh")
		is(8, []string{"far"}, "ssh", "sleep")
		ss.located(false)
		kept("where another came", "ssh")
	})
}

func FuzzAnyFileIsRefusedOrBringsBackASoundTree(f *testing.F) {
	for seed := range uint64(30) {
		b := anyLayout(rand.New(rand.NewPCG(seed, 31)), int(seed)).calls(rand.New(rand.NewPCG(seed, 33))).bytes()
		f.Add(b[:len(b)-4])
	}
	f.Fuzz(func(t *testing.T, b []byte) { bringsBack(t, summed(b)) }) // the sum made good
}

// shownLines is a core's lines, history's and the screen's, each its cells over all the rows it wraps
// on, those that hold nothing at a row's end apart, and with no blank line behind the last
func shownLines(k core.Core) (all [][]core.Cell) {
	st := k.State()
	from, to := -int(st.History), int(st.Rows)
	row, line := make([]core.Cell, st.Cols), []core.Cell(nil)
	for y := from; y < to; y++ {
		k.Rows(row, y, 1)
		n, wraps := len(row), k.Wraps(nil, y, 1)[0] != 0
		if wraps && row[n-1].Rune == 0 && row[n-1].Attrs&terminal.AttrSpacer == 0 { // a wide rune's padding
			n--
		}
		for n > 0 && row[n-1].Rune == 0 && row[n-1].Attrs == terminal.AttrFgDefault|terminal.AttrBgDefault {
			n--
		}
		for _, c := range row[:n] {
			if c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 {
				c.Rune = ' '
			}
			if c.Rune >= core.ClusterFirst { // by its first rune and its last, as each core numbers them by itself
				first, _ := utf8.DecodeRune(k.Cluster(nil, c.Rune))
				last, _ := utf8.DecodeLastRune(k.Cluster(nil, c.Rune))
				c.Rune = -first<<8 - last
			}
			if c.Attrs&terminal.AttrFgDefault != 0 {
				c.Fg = color.RGB{}
			}
			if c.Attrs&terminal.AttrBgDefault != 0 {
				c.Bg = color.RGB{}
			}
			line = append(line, c)
		}
		if !wraps || y == to-1 {
			all, line = append(all, line), nil
		}
	}
	for len(all) > 0 && len(all[len(all)-1]) == 0 {
		all = all[:len(all)-1]
	}
	return all
}

// anyText is what a program may write: text of runes of one column, of two and of several joined,
// in any style, lines, moves and erases, and now and then the alternate screen
func anyText(rng *rand.Rand, n int) []byte {
	var b strings.Builder
	for range n {
		switch rng.IntN(14) {
		case 0, 1, 2:
			b.WriteString(strings.Repeat([]string{"word ", "漢字", "e\u0301", "👍🏽", "é"}[rng.IntN(5)], 1+rng.IntN(9)))
		case 3, 4, 5:
			b.WriteString("\r\n")
		case 6:
			fmt.Fprintf(&b, "\x1b[%dm", []int{1, 2, 3, 4, 5, 7, 9, 21, 22, 24, 31, 42, 95, 106, 39, 49}[rng.IntN(16)])
		case 7:
			fmt.Fprintf(&b, "\x1b[4:%d;38;5;%d;48;2;10;%d;1m", rng.IntN(5), rng.IntN(256), rng.IntN(256))
		case 8, 9:
			b.WriteString("\x1b[m")
		case 10:
			fmt.Fprintf(&b, "\x1b[%d;%dH", 1+rng.IntN(7), 1+rng.IntN(20))
		case 11:
			fmt.Fprintf(&b, "\x1b[%d%c", rng.IntN(3), "JKX@PLM"[rng.IntN(7)])
		case 12:
			b.WriteString("\x1b]8;;http://a\x1b\\link\x1b]8;;\x1b\\")
		case 13:
			if rng.IntN(6) == 0 {
				b.WriteString([]string{"\x1b[?1049h", "\x1b[?1049l", "\x1b[3J"}[rng.IntN(3)])
			}
		}
	}
	return []byte(b.String())
}

// ofCore is a session of k alone, all its writing done
func ofCore(k core.Core) *session {
	s := newServer(config.Default(), nil, nil)
	return s.newSession(nil, k, nil)
}

// What a session's lines are kept as brings them back as they were, their styles and how they
// wrap: what a program left on the main screen, though the alternate one is over it. No more
// of them are kept than are asked for, and a file of them that is not as it was written is refused.
func TestASessionsLinesComeBackAsTheyWere(t *testing.T) {
	over := 0
	defer func() {
		if over < 100 {
			t.Errorf("%d of the seeds leave the alternate screen over the lines", over)
		}
	}()
	for seed := range uint64(2000) {
		rng := rand.New(rand.NewPCG(seed, 32))
		cols, rows := 2+rng.IntN(20), 1+rng.IntN(8)
		k := vt.New(cols, rows, 1000)
		in := anyText(rng, rng.IntN(120))
		k.Feed(in)
		w := &scribe{}
		b := slices.Clone(w.lines(ofCore(k), 1000, seed%2 == 0))
		if k.State().Modes&core.ModeAltScreen != 0 {
			over++
			k.Feed([]byte("\x1b[?47l"))
		}
		back := vt.New(cols, rows, 1000)
		if err := feedLines(back, b); err != nil {
			t.Fatalf("seed %d: %q is kept as %q, and refused: %v", seed, in, b, err)
		}
		if got, want := shownLines(back), shownLines(k); !slices.EqualFunc(got, want, slices.Equal) {
			i := 0
			for i < min(len(got), len(want)) && slices.Equal(got[i], want[i]) {
				i++
			}
			t.Fatalf("seed %d at %dx%d: of %d lines %d are back, and from line %d on they are\n%v\nand were\n%v\nof %q\nkept as %q", seed, cols, rows, len(want), len(got), i, got[i:], want[i:], in, b)
		}
		if st := back.State(); st.Copies+st.Titles+st.Bells+st.Colors != 0 || len(back.Replies(nil)) > 0 {
			t.Fatalf("seed %d: what %q is fed does more than show: %+v", seed, b, st)
		}
		if most := rng.IntN(9); seed%4 == 0 {
			some := w.lines(ofCore(k), most, true)
			back := vt.New(cols, 1, 1000)
			if err := feedLines(back, some); err != nil || int(back.State().History) > most {
				t.Fatalf("seed %d: of %d lines asked for %d are back, %v", seed, most, back.State().History, err)
			}
		}
		if other := slices.Clone(b); seed%4 == 1 {
			if other[rng.IntN(len(other))] ^= byte(1 + rng.IntN(255)); feedLines(back, other) == nil {
				t.Fatalf("seed %d: with a byte another %q is taken", seed, b)
			}
		}
	}
}

// What a program conceals is in no file of its lines, and spaces are where it was, a wrap's end among them:
// so no server after this one shows it, nor does who reads the file
func TestConcealedTextIsNotKept(t *testing.T) {
	for _, over := range []string{"", "\x1b[?1049h"} {
		k := vt.New(10, 3, 100)
		k.Feed([]byte("id \x1b[8;4mhunter2漢\x1b[m ok\r\none\r\n\x1b[8msecret\x1b[28mshown\r\nlast" + over))
		b := slices.Clone((&scribe{}).lines(ofCore(k), 100, true))
		for _, part := range []string{"hun", "ter2", "漢", "sec", "ret"} {
			if bytes.Contains(b, []byte(part)) {
				t.Errorf("%q is kept in %q", part, b)
			}
		}
		back, got := vt.New(10, 3, 100), []string(nil)
		if err := feedLines(back, b); err != nil {
			t.Fatal(err)
		}
		n := int(back.State().History + back.State().Rows)
		cells := make([]core.Cell, 10*n)
		back.Rows(cells, -int(back.State().History), n)
		for y := range n {
			got = append(got, row(cells[y*10:(y+1)*10]))
		}
		if want := []string{"id", "   ok", "one", "      show", "n", "last", ""}; !slices.Equal(got, want) {
			t.Errorf("behind %q its lines come back as %q, want %q", over, got, want)
		}
	}
}

// Whatever a file of lines holds, its sum made good, it is refused, or it does no more than show text
func FuzzAnyLinesAreTextOrRefused(f *testing.F) {
	for seed := range uint64(30) {
		k := vt.New(20, 5, 100)
		k.Feed(anyText(rand.New(rand.NewPCG(seed, 33)), 60))
		b := (&scribe{}).lines(ofCore(k), 100, true)
		f.Add(slices.Clone(b[:len(b)-4]))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		k := vt.New(20, 5, 100)
		was := k.State()
		feedLines(k, summed(b))
		st := k.State()
		if st.Copies+st.Titles+st.Bells+st.Colors+st.Commands+st.Dirs != 0 || st.Modes != was.Modes || st.Keys != 0 || st.Mark != 0 || len(k.Replies(nil)) > 0 {
			t.Errorf("%q does more than show: %+v", b, st)
		}
	})
}

// A session's lines are kept while its program writes on and its width changes: each once and in
// order, up to the last there was as it began
func TestLinesAreKeptWhileAProgramWrites(t *testing.T) {
	ss := ofCore(vt.New(40, 10, 100_000))
	var fed, stop = 0, make(chan struct{})
	write := func() {
		var b []byte
		for range 20 {
			fed++
			b = fmt.Appendf(b, "%d\r\n", fed)
		}
		ss.mu.Lock()
		ss.fed.Add(1)
		ss.core.Feed(b)
		if fed%50_000 == 0 {
			ss.core.Resize(30+fed%40, 10)
		}
		ss.collect()
		ss.mu.Unlock()
	}
	for range 2000 {
		write()
	}
	began := fed
	var all sync.WaitGroup
	all.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				write()
				runtime.Gosched()
			}
		}
	})
	for range 5 {
		b := (&scribe{}).lines(ss, 100_000, false)
		lines := strings.Split(strings.TrimSuffix(string(b[len(linesMark)+4:len(b)-4]), "\n"), "\n")
		last := 0
		for i, l := range lines {
			n, err := strconv.Atoi(l)
			if err != nil || i > 0 && n != last+1 {
				t.Fatalf("behind the line %d comes %q", last, l)
			}
			last = n
		}
		if last < began {
			t.Fatalf("the lines are kept up to %d, and %d there were", last, began)
		}
	}
	close(stop)
	all.Wait()
}

// A change is kept a second after it, and those that follow no sooner than every after the last save;
// a server at rest sets no timer, and one whose layout is as it was writes nothing
func TestAServerAtRestKeepsNothingAnew(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start, programs := fakes(2)
		cfg := keeping(50)
		cfg.Restore.Every = time.Minute
		s, dir := shelved(t, cfg, nil, start)
		if _, err := s.open(&wire.Attach{Cols: 20, Rows: 5}, nil); err != nil {
			t.Fatal(err)
		}
		f := <-programs
		s.sessions[1].run()
		f.write("a line\r\n")
		written := func() (at int64) {
			if b, err := os.ReadFile(filepath.Join(dir, keptNow)); err == nil {
				l, err := parseLayout(b)
				if err != nil {
					t.Fatal(err)
				}
				at = l.At
			}
			return at
		}
		began := time.Now()
		var saves []time.Duration
		for last, n := int64(0), 0; n < 300; n++ {
			if n < 150 { // a change each second
				s.mu.Lock()
				s.tree.nameTab(s.tree.Groups[0], 0, &wire.Change{Place: wire.Place{Name: strconv.Itoa(n)}})
				s.changed()
				s.mu.Unlock()
			}
			time.Sleep(time.Second)
			synctest.Wait()
			if at := written(); at != last {
				last, saves = at, append(saves, time.Unix(0, at).Sub(began))
			}
		}
		if want := []time.Duration{time.Second, 61 * time.Second, 121 * time.Second, 181 * time.Second}; !slices.Equal(saves, want) {
			t.Errorf("the layout is written at %v, want %v", saves, want)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		s.mu.Lock()
		if s.kept.timer != nil {
			t.Error("a server at rest has a save to come")
		}
		s.mu.Unlock()
		if b, err := os.ReadFile(filepath.Join(dir, "1.lines")); err != nil || !strings.Contains(string(b), "a line\n") {
			t.Errorf("a session that wrote has the lines %q, %v", b, err)
		}
		f.write("another")
		time.Sleep(time.Minute)
		synctest.Wait()
		if b, _ := os.ReadFile(filepath.Join(dir, "1.lines")); !strings.Contains(string(b), "another\n") {
			t.Errorf("one that wrote again has the lines %q", b)
		}
		s.mu.Lock()
		s.changed() // to nothing that is another
		s.mu.Unlock()
		last := written()
		time.Sleep(time.Hour)
		synctest.Wait()
		if at := written(); at != last {
			t.Errorf("a layout that is as it was is written again, at %v", time.Unix(0, at).Sub(began))
		}
	})
}

// A program that writes lines faster than they are read, as yes does, keeps no save going: of those its
// session has the last are kept, one behind another
func TestLinesOfAProgramFasterThanASaveAreKept(t *testing.T) {
	ss := ofCore(vt.New(161, 50, 20_000))
	stop, stopped, n := make(chan struct{}), make(chan struct{}), 0
	go func() {
		defer close(stopped)
		for b := []byte(nil); ; b = b[:0] {
			select {
			case <-stop:
				return
			default:
			}
			for range 1000 {
				n++
				b = append(strconv.AppendInt(b, int64(n), 10), "\r\n"...)
			}
			ss.mu.Lock()
			ss.fed.Add(1)
			ss.core.Feed(b)
			ss.collect()
			ss.mu.Unlock()
		}
	}()
	for ss.fed.Load() < 30 {
		time.Sleep(time.Millisecond)
	}
	late := time.AfterFunc(20*time.Second, func() { panic("a save of what a program writes does not end") })
	for _, over := range []bool{false, true, false} {
		b := (&scribe{}).lines(ss, 20_000, over)
		lines := strings.Split(strings.TrimSuffix(string(b[len(linesMark)+4:len(b)-4]), "\n"), "\n")
		for i, l := range lines[1:] {
			was, _ := strconv.Atoi(lines[i])
			if is, err := strconv.Atoi(l); err != nil || is != was+1 {
				t.Fatalf("behind the line %q comes %q", lines[i], l)
			}
		}
		if len(lines) < 1000 {
			t.Errorf("%d lines are kept", len(lines))
		}
	}
	late.Stop()
	close(stop)
	<-stopped
}

// serves is the server in a process of the test's own, as the command that detaches it runs it,
// under wrap where that is given; it is waited for as the test ends
func (s *stage) serves(wrap ...string) *exec.Cmd {
	s.t.Helper()
	var ln *net.UnixListener
	var lock *os.File
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		var err error
		if ln, lock, err = listen(s.socket()); err == nil {
			break
		} else if time.Now().After(end) {
			s.t.Fatal(err)
		}
	}
	defer lock.Close()
	defer ln.Close()
	ln.SetUnlinkOnClose(false)
	sock, err := ln.File()
	if err != nil {
		s.t.Fatal(err)
	}
	defer sock.Close()
	argv := append(wrap, s.binary, "-server", "-config", s.settings)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env, cmd.ExtraFiles, cmd.SysProcAttr = "/", s.env, []*os.File{sock, lock}, &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		s.t.Fatal(err)
	}
	s.t.Cleanup(func() {
		cmd.Process.Kill()
		cmd.Wait()
	})
	return cmd
}

// ends waits for a server's process, and returns how long that took
func (s *stage) ends(cmd *exec.Cmd) time.Duration {
	s.t.Helper()
	at := time.Now()
	stuck := time.AfterFunc(20*time.Second, func() {
		s.t.Error("the server does not end")
		cmd.Process.Kill()
	})
	cmd.Wait()
	stuck.Stop()
	return time.Since(at)
}

func (s *stage) shelf(name string) string {
	return filepath.Join(s.dir, "state", "alterm", filepath.Base(config.State(s.socket())), name)
}

// kept is the layout that lies on the shelf, nil for none
func (s *stage) kept() *layout {
	s.t.Helper()
	b, err := os.ReadFile(s.shelf(keptNow))
	if err != nil {
		return nil
	}
	l, err := parseLayout(b)
	if err != nil {
		s.t.Fatal(err)
	}
	return l
}

// keeps waits until the layout on the shelf holds
func (s *stage) keeps(what string, holds func(*layout) bool) *layout {
	s.t.Helper()
	for range 1000 {
		if l := s.kept(); l != nil && holds(l) {
			return l
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.t.Fatalf("the shelf never had %s, and has\n%v", what, s.kept())
	return nil
}

// watcher is a client that reads the tree, which it has
func (s *stage) watcher() *client {
	s.t.Helper()
	c := dial(s.t, s.socket(), true)
	c.send(&wire.Watch{})
	c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	return c
}

// opens starts a session, whose shell it returns once that is at its prompt
func (c *client) opens(dir string, p wire.Place, argv ...string) (id uint32) {
	c.t.Helper()
	c.send(&wire.Attach{Cols: 60, Rows: 12, Dir: dir, Argv: argv, Place: p})
	id = c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
	c.until("its pane", func(wire.Message) bool {
		return slices.ContainsFunc(c.tree.Panes, func(p wire.Pane) bool { return p.ID == id })
	})
	return id
}

func (c *client) types(id uint32, text string) {
	c.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: text}})
}

// holding is a tree as a client holds it: the groups, tabs and panes, and each pane's directory
func (c *client) holding() string {
	var dirs []string
	for _, p := range c.tree.Panes {
		dirs = append(dirs, fmt.Sprintf("%d in %s", p.ID, p.Dir))
	}
	slices.Sort(dirs)
	var names []string
	for _, tb := range c.tree.Tabs {
		names = append(names, tb.Name)
	}
	return fmt.Sprintf("%v; %d last\n%q\n%v", grown(&c.tree), c.tree.Last, names, dirs)
}

// says is what the server tells once, as alterm ls asks it
func (s *stage) says() string {
	return reportOf(s.socket())
}

// four is the owner's layout: four groups of tabs with one to four panes, their names, shares and
// focus, in directories of their own
func (c *client) four(t testing.TB) {
	for g := range 4 {
		name := fmt.Sprintf("group %d", g)
		for n := range 4 {
			first := c.opens([]string{"/", "/usr", "/etc", "/tmp"}[n], wire.Place{Name: name})
			tb, _ := grown(&c.tree).part(first, false)
			for i := range n {
				first = c.opens("/usr/bin", wire.Place{Side: []uint8{wire.SideRight, wire.SideBelow, wire.SideLeft}[i], To: first})
			}
			if n > 0 {
				tb, _ = grown(&c.tree).part(first, false)
				c.send(&wire.Change{Do: wire.SplitShare, ID: tb.Parts[0].ID, Shares: append([]uint16{1 << 14}, []uint16{3 << 14}...)})
				c.send(&wire.Change{Do: wire.PaneFocus, ID: tb.panes()[0]})
			}
			c.send(&wire.Change{Do: wire.TabName, ID: tb.ID, Place: wire.Place{Name: fmt.Sprintf("tab %d", n)}})
			if n == 2 {
				c.send(&wire.Change{Do: wire.PaneFill, ID: tb.panes()[1], Place: wire.Place{At: 1}})
			}
		}
		c.send(&wire.Change{Do: wire.TabShow, ID: c.tree.Groups[g].Tabs[g]})
	}
	c.send(&wire.Change{Do: wire.GroupMove, ID: c.tree.Groups[3].ID, Place: wire.Place{At: 1}, N: 9})
	c.until("all of it", func(wire.Message) bool { return c.tree.N == 9 })
}

const eachSecond = "[restore]\nevery = 1\n"

// A server told to end, by either signal, is brought back whole by the next: groups, tabs and panes,
// their names, shares and focus, and each pane a shell where the program there was last, which its
// first line says. One killed is back as of its last save. What came back is told once.
func TestWhatAServerHeldComesBack(t *testing.T) {
	t.Parallel()
	for _, how := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGKILL} {
		t.Run(how.String(), func(t *testing.T) {
			t.Parallel()
			s := setStage(t, "alterm", eachSecond)
			cmd := s.serves()
			c := s.watcher()
			c.four(t)
			c.types(1, "cd /usr/lib; echo there\n")
			c.until("its directory", func(wire.Message) bool { return strings.Contains(c.holding(), "1 in /usr/lib ") })
			want, from := c.holding(), "as the server was ended"
			if how == syscall.SIGKILL {
				s.keeps("all of it", func(l *layout) bool {
					return len(l.Sessions) == len(c.tree.Panes) && l.Sessions[0].Dir == "/usr/lib" && l.Tree.String() != "" && fmt.Sprintf("%v; %d last", &l.Tree, l.Tree.Last) == strings.SplitN(want, "\n", 2)[0]
				})
				from = "a save: the server was not ended"
				c.send(&wire.Change{Do: wire.TabName, ID: 1, N: 10, Place: wire.Place{Name: "lost"}}) // ahead of the next save
				c.until("that", func(wire.Message) bool { return c.tree.N == 10 })
			}
			cmd.Process.Signal(how)
			s.ends(cmd)
			if l := s.kept(); l == nil || l.Over != (how != syscall.SIGKILL) {
				t.Fatalf("on the shelf is\n%v", l)
			}
			next := s.serves()
			d := s.watcher()
			if got := d.holding(); got != want {
				t.Errorf("the server held\n%s\nand it is back as\n%s", want, got)
			}
			for _, p := range d.tree.Panes {
				if d.send(&wire.Attach{Session: p.ID, Cols: 100, Rows: 12}); p.Program != "sh" || p.Wrote {
					t.Errorf("pane %d is %+v", p.ID, p)
				}
				d.until(fmt.Sprintf("pane %d that says so", p.ID), func(wire.Message) bool {
					text := strings.ReplaceAll(d.text(p.ID), "\n", "") // over as many rows as it takes
					return strings.Contains(text, "[alterm: back from ") && strings.Contains(text, from+"]")
				})
			}
			if says := s.says(); !strings.HasPrefix(says, "40 sessions are back of 40, from ") || !strings.HasSuffix(says, from) || s.says() != "" {
				t.Errorf("the server tells %q", says)
			}
			if id := d.opens("/", wire.Place{}); id != 41 {
				t.Errorf("the next session is %d", id)
			}
			next.Process.Signal(syscall.SIGTERM)
			s.ends(next)
			if l := s.kept(); l == nil || len(l.Sessions) != 41 {
				t.Errorf("the next server leaves\n%v", l)
			}
		})
	}
}

// pids is each session's shell
func (c *client) pids(ids ...uint32) (all []int) {
	c.t.Helper()
	of := regexp.MustCompile(`pid=(\d+)\.`)
	for _, id := range ids {
		c.types(id, "echo pid=$$.\n")
		c.until("its pid", func(wire.Message) bool {
			m := of.FindStringSubmatch(c.text(id))
			if m != nil {
				pid, _ := strconv.Atoi(m[1])
				all = append(all, pid)
			}
			return m != nil
		})
	}
	return all
}

// A machine that goes down ends the server and the shells in any order: told ahead of them, with
// them or up to five seconds behind the last of them, the server leaves every one to be brought
// back. A user who ends the last shell, by its exit or by alterm kill, is brought back none.
func TestAMachineThatGoesDownLeavesEverySession(t *testing.T) {
	t.Parallel()
	hangUp := func(pids []int) {
		for _, pid := range pids {
			syscall.Kill(pid, syscall.SIGHUP)
		}
	}
	for name, end := range map[string]func(s *stage, cmd *exec.Cmd, c *client, pids []int){
		"the server first": func(s *stage, cmd *exec.Cmd, c *client, pids []int) {
			cmd.Process.Signal(syscall.SIGTERM)
			hangUp(pids)
		},
		"the shells first": func(s *stage, cmd *exec.Cmd, c *client, pids []int) {
			hangUp(pids)
			time.Sleep(3 * time.Second) // longer than from one save to the next
			cmd.Process.Signal(syscall.SIGTERM)
		},
		"the shells one by one": func(s *stage, cmd *exec.Cmd, c *client, pids []int) {
			for _, pid := range pids {
				hangUp([]int{pid})
				time.Sleep(time.Second)
			}
			cmd.Process.Signal(syscall.SIGTERM)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setStage(t, "alterm", eachSecond)
			cmd := s.serves()
			c := s.watcher()
			c.opens("/usr", wire.Place{Name: "one"})
			c.opens("/etc", wire.Place{Side: wire.SideRight, To: 1})
			c.opens("/", wire.Place{Name: "two"})
			want := c.holding()
			s.keeps("three sessions", func(l *layout) bool { return len(l.Sessions) == 3 })
			pids := c.pids(1, 2, 3)
			c.nc.Close() // its own goes down too
			end(s, cmd, c, pids)
			s.ends(cmd)
			s.serves()
			if got := s.watcher().holding(); got != want {
				t.Errorf("the server held\n%s\nand it is back as\n%s", want, got)
			}
		})
	}
	t.Run("a shell its user ended before", func(t *testing.T) {
		t.Parallel()
		s := setStage(t, "alterm", "") // whose next save is a minute away
		cmd := s.serves()
		c := s.watcher()
		c.opens("/usr", wire.Place{})
		c.opens("/etc", wire.Place{})
		s.keeps("both", func(l *layout) bool { return len(l.Sessions) == 2 || len(l.Sessions) == 1 })
		c.types(1, "exit\n")
		c.until("one session", func(wire.Message) bool { return len(c.tree.Panes) == 1 })
		time.Sleep(missMost + 500*time.Millisecond)
		cmd.Process.Signal(syscall.SIGTERM)
		s.ends(cmd)
		if l := s.kept(); l == nil || len(l.Sessions) != 1 || l.Sessions[0].ID != 2 {
			t.Errorf("told to end %v after a shell's own end the server keeps\n%v", missMost, l)
		}
	})
	for name, end := range map[string]func(s *stage, c *client){
		"by its exit":    func(s *stage, c *client) { c.types(2, "exit\n") },
		"by alterm kill": func(s *stage, c *client) { s.run("alterm", "kill", "main") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := setStage(t, "alterm", eachSecond)
			cmd := s.serves()
			c := s.watcher()
			c.opens("/usr", wire.Place{})
			c.opens("/usr", wire.Place{})
			s.keeps("two sessions", func(l *layout) bool { return len(l.Sessions) == 2 })
			c.types(1, "exit\n")
			c.until("one session", func(wire.Message) bool { return len(c.tree.Panes) == 1 })
			s.keeps("one session, once it is no machine's end", func(l *layout) bool { return len(l.Sessions) == 1 })
			end(s, c)
			c.until("no session", func(wire.Message) bool { return len(c.tree.Panes) == 0 })
			c.nc.Close()
			if took := s.ends(cmd); took > missMost+2*time.Second {
				t.Errorf("the server ends after %v", took)
			}
			if _, err := os.Stat(s.shelf("")); err == nil {
				t.Errorf("a server that ended with its last session leaves its shelf, with %v", s.kept())
			}
			s.serves()
			if got := s.watcher(); len(got.tree.Groups) > 0 || s.says() != "" {
				t.Errorf("the next server has\n%s", got.holding())
			}
		})
	}
}

// A cd is kept though no client shows its pane and the program says nothing of it: the server looks
// at a session once it writes, as a shell does with its next prompt, and a save asks the kernel of each
func TestADirectoryIsKeptWithNoClient(t *testing.T) {
	t.Parallel()
	s := setStage(t, "alterm", eachSecond)
	cmd := s.serves()
	c := s.watcher()
	c.opens("/", wire.Place{}, "sh", "-c", "while [ ! -e "+s.dir+"/on ]; do sleep 0.1; done; cd /usr/lib; echo prompt; read x")
	c.opens("/", wire.Place{}, "sh", "-c", "while [ ! -e "+s.dir+"/on ]; do sleep 0.1; done; cd /usr/bin; read x")
	c.nc.Close()
	s.keeps("both where they began", func(l *layout) bool { return len(l.Sessions) == 2 && l.Sessions[1].Dir == "/" })
	os.WriteFile(filepath.Join(s.dir, "on"), nil, 0o600)
	s.keeps("both where they went", func(l *layout) bool {
		return l.Sessions[0].Dir == "/usr/lib" && l.Sessions[1].Dir == "/usr/bin" // which said nothing, asked with the other
	})
	c = s.watcher()
	c.opens("/", wire.Place{}, "sh", "-c", "while [ -e "+s.dir+"/on ]; do sleep 0.1; done; cd /usr/bin; : > "+s.dir+"/went; read x")
	s.keeps("it where it began", func(l *layout) bool { return len(l.Sessions) == 3 })
	os.Remove(filepath.Join(s.dir, "on"))
	within(t, "the program does not go", func() bool { _, err := os.Stat(filepath.Join(s.dir, "went")); return err == nil })
	time.Sleep(time.Second)
	if l := s.kept(); l.Sessions[2].Dir != "/" {
		t.Errorf("with nothing written it is kept in %s", l.Sessions[2].Dir)
	}
	cmd.Process.Signal(syscall.SIGTERM)
	s.ends(cmd)
	if l := s.kept(); l.Sessions[2].Dir != "/usr/bin" {
		t.Errorf("a server told to end keeps it in %s", l.Sessions[2].Dir)
	}
}

// A save that there is no room for leaves the file from before whole, and is told of once; the next
// that there is room for is written
func TestASaveWithNoRoomKeepsTheFileBefore(t *testing.T) {
	t.Parallel()
	s := setStage(t, "alterm", eachSecond)
	s.serves("sh", "-c", `ulimit -f 4; exec "$0" "$@"`)
	c := s.watcher()
	c.opens("/", wire.Place{})
	s.keeps("a session", func(l *layout) bool { return len(l.Sessions) == 1 })
	for i := range 40 {
		c.opens("/", wire.Place{Name: strings.Repeat("n", 250) + strconv.Itoa(i%5)})
	}
	said := ""
	for range 500 {
		if said = s.says(); said != "" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !strings.Contains(said, "the sessions are not kept, and the file from before is as it was: ") {
		t.Errorf("the server tells %q", said)
	}
	before, _ := os.ReadFile(s.shelf(keptNow)) // of as many as there were the last time that there was room for them
	if l := s.kept(); l == nil || len(l.Sessions) > 40 {
		t.Errorf("the file from before holds\n%v", l)
	}
	c.send(&wire.Change{Do: wire.TabName, ID: 1, Place: wire.Place{Name: "a"}})
	time.Sleep(2500 * time.Millisecond)
	if said = s.says(); said != "" {
		t.Errorf("of the next save, as little of one, the server tells %q", said)
	}
	if now, _ := os.ReadFile(s.shelf(keptNow)); !bytes.Equal(now, before) {
		t.Errorf("the file from before is %d bytes, and was %d", len(now), len(before))
	}
	if left, _ := filepath.Glob(s.shelf("*.tmp")); len(left) > 0 {
		t.Errorf("%q are left", left)
	}
	for _, g := range slices.Clone(c.tree.Groups) {
		if g.Name != wire.MainGroup {
			c.send(&wire.Change{Do: wire.GroupEnd, ID: g.ID})
		}
	}
	s.keeps("the one session that is left, renamed", func(l *layout) bool { return len(l.Sessions) == 1 && l.Tree.Groups[0].Tabs[0].Name == "a" })
}

// With every 0 nothing is kept, and what lies there goes as the server starts, or takes another's
// place. Two servers keep nothing in one place: the second says so.
func TestWithNoSavingNothingLies(t *testing.T) {
	t.Parallel()
	s := setStage(t, "alterm", eachSecond)
	cmd := s.serves()
	c := s.watcher()
	c.opens("/", wire.Place{})
	s.keeps("a session", func(*layout) bool { return true })
	os.WriteFile(s.settings, []byte("[restore]\nevery = 0\n"), 0o600)
	s.replaced("alterm")
	if _, err := os.Stat(s.shelf("")); err == nil {
		t.Error("replaced by one that saves nothing the server leaves its shelf")
	}
	os.WriteFile(s.settings, []byte(eachSecond), 0o600)
	s.replaced("alterm")
	s.keeps("the session again", func(l *layout) bool { return len(l.Sessions) == 1 })
	cmd.Process.Kill()
	s.ends(cmd)
	os.WriteFile(s.settings, []byte("[restore]\nevery = 0\n"), 0o600)
	cmd = s.serves()
	if c := s.watcher(); len(c.tree.Groups) > 0 || s.says() != "" {
		t.Errorf("a server that saves nothing brings back\n%s", c.holding())
	}
	if _, err := os.Stat(s.shelf("")); err == nil {
		t.Error("a server that saves nothing leaves what another kept")
	}
	cmd.Process.Kill()
	s.ends(cmd)
	os.WriteFile(s.settings, []byte(eachSecond), 0o600)
	if err := os.MkdirAll(s.shelf(""), 0o700); err != nil {
		t.Fatal(err)
	}
	lock, err := own(strings.TrimSuffix(s.shelf(""), "/"))
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	s.serves()
	c = s.watcher()
	c.opens("/", wire.Place{})
	if says := s.says(); !strings.HasPrefix(says, "the sessions are not kept: another server that runs keeps its own in ") {
		t.Errorf("the second server tells %q", says)
	}
	time.Sleep(1500 * time.Millisecond)
	if s.kept() != nil {
		t.Error("the second server writes to the first's shelf")
	}
}

// A server that goes on without what its settings are refused for leaves what was kept, its lines too, where those for that
// are among them: it says so, keeps nothing of its own over it and lets no alterm take its place, and the next with
// settings that are read brings all of it back. With any other setting refused it is brought back at once
func TestWhatWasKeptWaitsForSettingsThatAreRead(t *testing.T) {
	t.Parallel()
	const good = "[restore]\nevery = 1\nhistory = 50\n"
	s := setStage(t, "alterm", good)
	cmd := s.serves()
	c := s.watcher()
	c.opens("/usr", wire.Place{Name: "work"}, "sh", "-c", "echo a line kept; exec cat")
	s.keeps("the session", func(l *layout) bool { return len(l.Sessions) == 1 && l.Tree.Groups[0].Name == "work" })
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if b, err := os.ReadFile(s.shelf("1" + keptLines)); err == nil && bytes.Contains(b, []byte("a line kept")) {
			break
		} else if time.Now().After(end) {
			t.Fatal("no line is kept", err)
		}
	}
	cmd.Process.Kill()
	s.ends(cmd)
	files := func() string {
		var all []string
		for _, name := range []string{keptNow, "1" + keptLines} {
			b, err := os.ReadFile(s.shelf(name))
			all = append(all, fmt.Sprintf("%x %v", b, err))
		}
		return strings.Join(all, "\n")
	}
	was := files()
	for _, bad := range []string{good + "[restore.programs]\nvi = 3\n", good + "[window\n"} {
		os.WriteFile(s.settings, []byte(bad), 0o600)
		if out, err := s.run("alterm", "-server", "-config", s.settings); err == nil {
			t.Fatalf("with nobody to go on for the server starts by %q, %s", bad, out)
		}
		if out, err := s.run("alterm", "-server", "-anyway", "-config", s.settings); err != nil {
			t.Fatalf("by %q no server starts, %v: %s", bad, err, out)
		}
		c := s.watcher()
		if says, want := s.says(), "the sessions from before wait in "+s.shelf(keptNow)+", as the settings for them are refused"; len(c.tree.Groups) > 0 || says != want {
			t.Errorf("by %q the server tells %q, and has\n%s", bad, says, c.holding())
		}
		c.opens("/", wire.Place{Name: "new"})
		os.WriteFile(s.settings, []byte(good), 0o600)
		if out, err := s.run("alterm", "update", "server"); err == nil || !strings.Contains(out, "the sessions from before wait in "+s.shelf(keptNow)) {
			t.Errorf("another takes its place, %v: %s", err, out)
		}
		time.Sleep(1200 * time.Millisecond) // past a save, were there any
		if out, err := s.run("alterm", "kill", "new"); err != nil {
			t.Fatal(err, out)
		}
		c.nc.Close()
		if is := files(); is != was {
			t.Fatalf("by %q what was kept is\n%s\nand was\n%s", bad, is, was)
		}
	}
	os.WriteFile(s.settings, []byte("[window]\ntext_size = 1\n"+good), 0o600)
	for end := time.Now().Add(10 * time.Second); s.says() != "" || len(s.sessions("alterm")) > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the server does not end")
		}
	}
	if out, err := s.run("alterm", "-server", "-anyway", "-config", s.settings); err != nil {
		t.Fatal(err, out)
	}
	t.Cleanup(func() { s.run("alterm", "kill", "work") })
	c = s.watcher()
	if len(c.tree.Groups) != 1 || c.tree.Groups[0].Name != "work" || !strings.HasPrefix(s.says(), "1 session is back of 1, ") {
		t.Fatalf("with another setting refused there is\n%s", c.holding())
	}
	if out, err := s.run("alterm", "read", "-pane", "1", "-all"); err != nil || !strings.Contains(out, "a line kept") {
		t.Errorf("its lines are %q, %v", out, err)
	}
}

// A file that ends the server as it is brought back, or is refused, is not tried again: the next
// start has no session, says where the file is, and leaves it there. A file that another may read
// is refused, and one whose shell does not start is for the next start.
func TestAFileThatIsNotBroughtBackIsLeft(t *testing.T) {
	t.Parallel()
	good := anyLayout(rand.New(rand.NewPCG(3, 29)), 9).bytes()
	refused := func(t *testing.T, s *stage, says string) {
		t.Helper()
		cmd := s.serves()
		c := s.watcher()
		if got := s.says(); len(c.tree.Groups) > 0 || !strings.Contains(got, says) || !strings.HasSuffix(got, s.shelf(keptWas)) {
			t.Errorf("the server tells %q, and has\n%s", got, c.holding())
		}
		c.opens("/", wire.Place{})
		s.run("alterm", "kill", "main")
		c.nc.Close()
		s.ends(cmd)
		if b, err := os.ReadFile(s.shelf(keptWas)); err != nil || !bytes.Equal(b, good) && !strings.Contains(says, "not as it was written") {
			t.Errorf("the file is gone, %v", err)
		}
	}
	put := func(s *stage, b []byte, mode os.FileMode) {
		os.MkdirAll(s.shelf(""), 0o700)
		os.WriteFile(s.shelf(keptNow), b, 0o600)
		os.Chmod(s.shelf(keptNow), mode)
	}
	t.Run("ends the server", func(t *testing.T) {
		t.Parallel()
		s := setStage(t, "frail", eachSecond)
		put(s, good, 0o600)
		s.ends(s.serves())
		s.binary = build(t, "alterm")
		refused(t, s, "what a start before could not bring back is not tried again: ")
	})
	t.Run("is cut", func(t *testing.T) {
		t.Parallel()
		s := setStage(t, "alterm", eachSecond)
		put(s, good[:len(good)/2], 0o600)
		refused(t, s, "what was kept is not brought back: it is not as it was written: ")
	})
	t.Run("another may read", func(t *testing.T) {
		t.Parallel()
		s := setStage(t, "alterm", eachSecond)
		put(s, good, 0o640)
		refused(t, s, "the file's group may read it")
	})
	t.Run("has no shell", func(t *testing.T) {
		t.Parallel()
		s := setStage(t, "alterm", "session.shell = \"/no/shell\"\n"+eachSecond)
		put(s, good, 0o600)
		cmd := s.serves()
		if got := s.says(); !strings.HasPrefix(got, "what was kept is not brought back, and is for the next start: it is not back: ") {
			t.Errorf("the server tells %q", got)
		}
		cmd.Process.Signal(syscall.SIGTERM)
		s.ends(cmd)
		os.WriteFile(s.settings, []byte(eachSecond), 0o600)
		s.serves()
		l, _ := parseLayout(good)
		if c := s.watcher(); len(c.tree.Panes) != len(l.Sessions) {
			t.Errorf("with a shell that starts there is\n%s", c.holding())
		}
	})
}

// A pane says what it lost, above its shell, and alterm ls all of it. A program the settings name is
// typed to its shell, the first of its lines whose file is there and the user's own, once that reads
// a line; one they do not name is not run. Lines kept stand above that.
func TestAPaneComesBackWithItsProgramOrSaysWhatItLost(t *testing.T) {
	t.Parallel()
	shell, err := exec.LookPath("bash")
	if err != nil {
		if shell = "/bin/sh"; runtime.GOOS == "linux" {
			t.Skip("no shell with a line editor")
		}
	}
	s := setStage(t, "alterm", "")
	nap, gone := filepath.Join(s.dir, "nap"), filepath.Join(s.dir, "gone")
	os.WriteFile(filepath.Join(s.dir, ".inputrc"), []byte("set enable-bracketed-paste off\n"), 0o600)
	sleep, _ := exec.LookPath("sleep")
	os.Symlink(sleep, nap)
	os.WriteFile(s.settings, []byte(fmt.Sprintf("session.shell = %q\n%shistory = 50\n[restore.programs]\nnap = [{ file = \"Session.vim\", run = [\"echo\", \"it's \\\\ $HOME\"] }, { run = [\"echo\", \"none\"] }]\n", shell, eachSecond)), 0o600)
	dirs := map[string]string{}
	for _, name := range []string{"with", "without", "others", "gone"} {
		dirs[name] = filepath.Join(s.dir, name)
		os.Mkdir(dirs[name], 0o700)
	}
	os.WriteFile(filepath.Join(dirs["with"], "Session.vim"), nil, 0o600)
	os.WriteFile(filepath.Join(dirs["others"], "Session.vim"), nil, 0o644)
	theirs := os.Chown(filepath.Join(dirs["others"], "Session.vim"), 1, 1) == nil
	cmd := s.serves()
	c := s.watcher()
	for _, name := range []string{"with", "without", "others", "gone"} {
		id := c.opens(dirs[name], wire.Place{})
		c.types(id, "echo in "+name+"; "+nap+" 100\n")
	}
	id := c.opens("/", wire.Place{})
	os.Symlink("/bin/sh", filepath.Join(s.dir, "ksh")) // a shell that runs a script is no shell at its prompt
	os.WriteFile(filepath.Join(s.dir, "script"), []byte("sleep 100\n:\n"), 0o600)
	c.types(id, "echo in none; "+s.dir+"/ksh "+s.dir+"/script\n")
	c.until("their programs", func(wire.Message) bool {
		n := 0
		for _, p := range c.tree.Panes {
			if p.Program == "nap" || p.Program == "ksh" {
				n++
			}
		}
		return n == 5
	})
	os.Remove(gone)
	cmd.Process.Signal(syscall.SIGTERM)
	s.ends(cmd)
	s.serves()
	d := s.watcher()
	const back = "[alterm: back from "
	home := s.dir
	joined := strings.NewReplacer("\n", "", " ", "") // over as many rows as each takes, of which one may end with the blank between two words
	for i, wants := range [][]string{
		{"in with", back, "it's \\ $HOME"}, {"in without", back, "echo nonenone"}, {"in others", back, map[bool]string{true: "echo nonenone", false: ""}[theirs]},
		{"in gone", back, "[" + gone + ": no such file or directory: its shell starts at home][nap ran in it]"}, {"in none", back, "[ksh ran in it]"},
	} {
		id := uint32(i + 1)
		d.send(&wire.Attach{Session: id, Cols: 150, Rows: 12})
		holds := func() bool {
			text, ok := joined.Replace(d.text(id)), true
			for _, want := range wants {
				var found bool
				_, text, found = strings.Cut(text, joined.Replace(want))
				ok = ok && found
			}
			return ok
		}
		for end := time.Now().Add(10 * time.Second); !holds(); d.next(time.Until(end)) {
			if d.eof || time.Now().After(end) {
				t.Fatalf("pane %d shows %q, want %q", id, d.text(id), wants)
			}
		}
	}
	if p := d.tree.Panes[3]; p.Dir != home {
		t.Errorf("the pane whose directory is gone is in %s", p.Dir)
	}
	want := "5 sessions are back of 5, from "
	if says := s.says(); !strings.HasPrefix(says, want) || !strings.HasSuffix(says, "\n  session 4: "+gone+": no such file or directory: its shell starts at home\n  session 4: nap ran in it\n  session 5: ksh ran in it") {
		t.Errorf("the server tells %q", says)
	}
}

// Lines are kept and shown while the settings ask for them: once they do not, none stay on the shelf;
// and a pane none were kept of, as before they did, says nothing of that, where one whose file is not as
// it was written does
func TestLinesStayAsLongAsTheSettingsHaveThem(t *testing.T) {
	file := (&layout{Last: 3, Sessions: []placed{{1, 40, 24, "shell", "/", nil}, {2, 40, 24, "shell", "/", nil}, {3, 40, 24, "shell", "/", nil}}, Tree: func() (t tree) {
		for id := range uint32(3) {
			t.plant(id+1, wire.Place{})
		}
		return t
	}()}).bytes()
	k := vt.New(40, 24, 100)
	k.Feed([]byte("a secret\r\n"))
	lines := (&scribe{}).lines(ofCore(k), 100, true)
	for _, asked := range []int{50, 0} {
		start, _ := fakes(3)
		s, dir := shelved(t, keeping(asked), map[string][]byte{keptNow: file, "1.lines": lines, "2.lines": lines[1:], "9.lines": lines}, start)
		var said []string
		for id := range uint32(3) {
			var text strings.Builder
			for _, l := range shownLines(s.sessions[id+1].core) {
				for _, c := range l {
					text.WriteRune(max(c.Rune, ' '))
				}
				text.WriteByte('\n')
			}
			first, rest, _ := strings.Cut(text.String(), "\n")
			if shown := id == 0 && asked > 0; shown != (first == "a secret") {
				t.Errorf("with %d lines asked for session %d begins with %q", asked, id+1, first)
			}
			if strings.Contains(first+rest, "lines") {
				said = append(said, fmt.Sprint(id+1))
			}
		}
		if want := map[int][]string{50: {"2"}, 0: nil}[asked]; !slices.Equal(said, want) {
			t.Errorf("with %d lines asked for the sessions %q say that theirs are not back", asked, said)
		}
		left, _ := filepath.Glob(filepath.Join(dir, "*.lines"))
		if want := map[int]int{50: 2, 0: 0}[asked]; len(left) != want {
			t.Errorf("with %d lines asked for %q are left", asked, left)
		}
	}
}

// What a shell reads of a line typed is the settings' words, whatever they hold
func TestAWordIsTypedAsItIs(t *testing.T) {
	words := []string{"nvim", "-S", "", "a b", "it's", `\`, `\\'\`, "$HOME", "~", "=ls", "%1", "!x", "*", "é", "{a,b}", "#", "a;b&c|d>e"}
	for shell, quotes := range shellNames {
		if _, err := exec.LookPath(shell); err != nil || !quotes {
			continue
		}
		out, err := exec.Command(shell, "-c", quoted(append([]string{"printf", `%s\n`}, words...))).CombinedOutput()
		if want := strings.Join(words, "\n") + "\n"; err != nil || string(out) != want {
			t.Errorf("%s reads\n%s\nof\n%s", shell, out, want)
		}
	}
	if got := quoted([]string{"nvim", "-S", "a/b.c_d"}); got != "nvim -S a/b.c_d" {
		t.Errorf("plain words are typed as %s", got)
	}
}

// A program's arguments, whatever they hold that a line of text may, reach the program that a pane's
// new shell runs again as they were, each one word: typed to bash, zsh and fish as they read a line
func TestAnArgumentReachesTheProgramAsItWas(t *testing.T) {
	t.Parallel()
	const pause = "while :; do sleep 1; done"
	words := []string{"a b", "it's", `"q"`, "$HOME", "$(id)", "`id`", `back\slash\`, "!!", "*", "~", "é è", "a;b&c|d>e", "", "{1}", "%self", "=ls", "#", "^a^b", "trailing "}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			t.Parallel()
			path, err := exec.LookPath(shell)
			if err != nil {
				t.Skip(err)
			}
			s := setStage(t, "alterm", "", "LC_ALL=C.UTF-8")
			nap, sh := filepath.Join(s.dir, "nap"), "/bin/sh"
			if err := os.Symlink(sh, nap); err != nil {
				t.Fatal(err)
			}
			for name, text := range map[string]string{".zshrc": "PS1='$ '\n", ".config/fish/config.fish": "function fish_greeting; end\n", ".bashrc": "PS1='$ '\n",
				".zshenv": "unsetopt global_rcs\n"} { // as what a machine has of zsh's may ask something
				os.MkdirAll(filepath.Dir(filepath.Join(s.dir, name)), 0o700)
				os.WriteFile(filepath.Join(s.dir, name), []byte(text), 0o600)
			}
			os.MkdirAll(filepath.Join(s.dir, noManuals), 0o700)
			args, run := []string{`"-c"`, fmt.Sprintf("%q", regexp.QuoteMeta(pause)), `"nap"`}, []string{`"printf"`, `"<%s>"`}
			for i := range words {
				args, run = append(args, `".*"`), append(run, fmt.Sprintf(`"{%d}"`, i+4))
			}
			os.WriteFile(s.settings, []byte(fmt.Sprintf("session.shell = %q\n%s[restore.programs]\nnap = { args = [%s], run = [%s] }\n", path, eachSecond, strings.Join(args, ", "), strings.Join(run, ", "))), 0o600)
			cmd := s.serves()
			c := s.watcher()
			c.opens(s.dir, wire.Place{}, append([]string{nap, "-c", pause, "nap"}, words...)...)
			c.until("the program", func(wire.Message) bool { return c.tree.Panes[0].Program == "nap" })
			cmd.Process.Signal(syscall.SIGTERM)
			s.ends(cmd)
			if l := s.kept(); l == nil || !slices.Equal(l.Sessions[0].Args, append([]string{"-c", pause, "nap"}, words...)) {
				t.Fatalf("on the shelf is %v", l)
			}
			s.serves()
			d := s.watcher()
			d.send(&wire.Attach{Session: 1, Cols: 60, Rows: 12})
			want := "<" + strings.Join(words, "><") + ">"
			d.until("the program run with "+want, func(wire.Message) bool { return strings.Contains(strings.ReplaceAll(d.text(1), "\n", ""), want) })
		})
	}
}

// A program run again with all that it was given finds the files of that, as an editor: its pane's shell begins where it was
// started, wherever it went itself since
func TestAProgramIsRunAgainOnItsFiles(t *testing.T) {
	t.Parallel()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip(err)
	}
	s := setStage(t, "alterm", "")
	edits := filepath.Join(s.dir, "edits")
	os.Symlink("/bin/sh", edits)
	os.MkdirAll(filepath.Join(s.dir, "work", "sub"), 0o700)
	os.WriteFile(filepath.Join(s.dir, "work", "sub", "it's a file"), []byte("its text\n"), 0o600)
	os.WriteFile(filepath.Join(s.dir, ".bashrc"), []byte("PS1='$ '; PATH="+s.dir+":$PATH\n"), 0o600)
	os.WriteFile(s.settings, []byte(fmt.Sprintf("session.shell = %q\n%s[restore.programs]\nedits = [{ file = \"none\", run = [\"no\"] }, { run = [\"edits\", \"{args}\"] }]\n", bash, eachSecond)), 0o600)
	cmd := s.serves()
	c := s.watcher()
	c.opens(filepath.Join(s.dir, "work"), wire.Place{})
	c.until("the shell", func(wire.Message) bool { return strings.Contains(c.text(1), "$") })
	c.send(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventPaste, Text: `edits -c 'cat "$1"; cd sub; while :; do sleep 1; done' x "sub/it's a file"`}})
	c.send(key(1, terminal.KeyEnter, 0))
	c.until("the program", func(wire.Message) bool {
		return c.tree.Panes[0].Program == "edits" && strings.HasSuffix(c.tree.Panes[0].Dir, "/sub") && strings.Contains(c.text(1), "its text")
	})
	cmd.Process.Signal(syscall.SIGTERM)
	s.ends(cmd)
	if l := s.kept(); l == nil || !strings.HasSuffix(l.Sessions[0].Dir, "/work") || len(l.Sessions[0].Args) != 4 || l.Sessions[0].Args[3] != "sub/it's a file" {
		t.Fatalf("on the shelf is %+v", l)
	}
	s.serves()
	d := s.watcher()
	d.send(&wire.Attach{Session: 1, Cols: 100, Rows: 12})
	d.until("the file once more", func(wire.Message) bool { return strings.Contains(d.text(1), "its text") })
}

// A pane's shell is told by what reads the terminal and not by the name of the settings', which may be a
// script's, whether that becomes the shell or goes on beneath it: nothing is said of a shell, and a
// program's line is typed to it. None is to what is no shell, though it takes keys as they come: a
// program in the script's place, one that a shell's own file runs, and a script that asks something.
func TestAShellIsToldByWhatItIs(t *testing.T) {
	t.Parallel()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip(err)
	}
	for _, of := range []struct{ name, script, reads string }{
		{"becomes the shell", "export FROM=script\nexec bash --rcfile rc", ""},
		{"goes on beneath the shell", "export FROM=script\nbash --rcfile rc\n:", ""},
		{"becomes another program", "stty -icanon -echo; exec cat > read", "cat is in front there, and no shell at its prompt"},
		{"becomes a shell that leaves a program behind it", "echo 'sleep 100 &' >> rc; exec bash --rcfile rc", ""},
		{"becomes a shell that runs a program behind a pipe", "echo 'echo | sh -c \"stty -icanon -echo < /dev/tty; cat < /dev/tty > read\"' > rc; exec bash --rcfile rc", "cat is in front there, and no shell at its prompt"},
		{"becomes a shell that runs another program", "echo 'stty -icanon -echo; cat > read' > rc; exec bash --rcfile rc", "cat is in front there, and no shell at its prompt"},
		{"asks something itself", "stty -icanon -echo; while read -r line; do echo \"$line\" >> read; done", "bash is in front there, and no shell at its prompt"},
	} {
		t.Run(of.name, func(t *testing.T) {
			t.Parallel()
			s := setStage(t, "alterm", "")
			script, nap := filepath.Join(s.dir, "script"), filepath.Join(s.dir, "nap")
			os.WriteFile(script, []byte("#!"+bash+"\ncd "+s.dir+"\n"+of.script+"\n"), 0o700)
			os.WriteFile(filepath.Join(s.dir, "rc"), []byte("PS1='$ '\n"), 0o600)
			os.WriteFile(filepath.Join(s.dir, ".inputrc"), []byte("set enable-bracketed-paste off\n"), 0o600)
			sleep, _ := exec.LookPath("sleep")
			os.Symlink(sleep, nap)
			set := func(shell string) {
				os.WriteFile(s.settings, []byte(fmt.Sprintf("session.shell = %q\n%s[restore.programs]\nnap = { run = [\"echo\", \"run again\"] }\n", shell, eachSecond)), 0o600)
			}
			if set(script); of.reads != "" { // there is no shell there to run nap from
				set(bash)
			}
			cmd := s.serves()
			c := s.watcher()
			facts := func(id uint32, what string, holds func(*wire.Facts) bool) { // by the kernel's word, which the tree has a while later
				c.send(&wire.Look{Session: id})
				c.until(what, func(m wire.Message) bool {
					f, ok := m.(*wire.Facts)
					if ok && !holds(f) {
						c.send(&wire.Look{Session: id})
					}
					return ok && holds(f)
				})
			}
			for id := range uint32(2) {
				c.opens(s.dir, wire.Place{})
				facts(id+1, "its shell's prompt", func(f *wire.Facts) bool { return f.Reads && f.Program == "bash" })
			}
			c.types(2, "echo from $FROM; "+nap+" 100\n")
			facts(2, "its program", func(f *wire.Facts) bool { return f.Program == "nap" })
			cmd.Process.Signal(syscall.SIGTERM)
			s.ends(cmd)
			set(script)
			s.serves()
			d := s.watcher()
			says := s.says()
			if strings.Contains(says, "bash") || strings.Contains(says, "nap") {
				t.Errorf("the server tells %q", says)
			}
			if of.reads == "" {
				d.send(&wire.Attach{Session: 2, Cols: 80, Rows: 12})
				d.until("the program's line, run", func(wire.Message) bool { return strings.Contains(d.text(2), "\nrun again") })
				return
			}
			want := "  session 2: nap ran in it, and is not run again: " + of.reads
			for end := time.Now().Add(2 * againMost); says != want && time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				says = s.says()
			}
			if says != want {
				t.Errorf("the server tells %q, and not %q", says, want)
			}
			if b, err := os.ReadFile(filepath.Join(s.dir, "read")); len(b) > 0 {
				t.Errorf("typed there was %q, %v", b, err)
			}
		})
	}
}

// A line waits for a shell that reads one, gives way to what a user types there first, and is told
// of where it is not typed. A shell of other quotes is typed one of plain words alone.
func TestAProgramIsRunAgainByAShellThatReadsALine(t *testing.T) {
	file := func(program string) []byte {
		return (&layout{Last: 1, Sessions: []placed{{1, 80, 24, program, "/", nil}}, Tree: tree{Rev: 1, Last: 1, Group: 1, Tab: 1, Groups: []*group{{ID: 1, Shown: 1, Name: "a", Rev: 1, Tabs: []*tab{{Tab: wire.Tab{ID: 1, Focus: 1, Parts: []wire.Part{{ID: 1}}}, Rev: 1}}}}}}).bytes()
	}
	for _, of := range []struct{ shell, program, first, sent, why string }{
		{"sh", "nvim", "", "nvim -S\r", ""},
		{"sh", "nvim", "x", "x", "something else was typed first"},
		{"zsh", "less", "", "less 'a b'\r", ""},
		{"tcsh", "nvim", "", "nvim -S\r", ""},
		{"tcsh", "less", "", "", "tcsh reads a word in quotes in a way of its own"},
		{"", "nvim", "", "", "its shell came to read no line"},
	} {
		t.Run(of.shell+" "+of.program+of.first, func(t *testing.T) {
			t.Parallel()
			f := &fake{state: pty.State{Terminal: -1}, out: make(chan []byte), ended: make(chan struct{})}
			f.job = func() (string, string, time.Duration) { return of.shell, "/", 0 }
			cfg := keeping(0)
			cfg.Restore.Programs = map[string][]config.Again{"nvim": {{Run: []string{"nvim", "-S"}}}, "less": {{Run: []string{"less", "a b"}}}}
			s, _ := shelved(t, cfg, map[string][]byte{keptNow: file(of.program)}, func(uint32, uint32, []string, string, int, int) (program, error) { return f, nil })
			says := func() string {
				s.mu.Lock()
				defer s.mu.Unlock()
				return s.says[len(s.says)-1].Text
			}
			time.Sleep(50 * time.Millisecond)
			if f.sent(t, 0) != "" {
				t.Error("a line is typed to a shell that does not read")
			}
			if of.first != "" {
				v, _, _ := s.sessions[1].join(s.newConn(nil), &wire.Attach{Cols: 80, Rows: 24}, false)
				s.sessions[1].input(v, &terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x', Text: "x"}, nil)
			}
			f.edits.Store(true)
			want := of.program + " ran in it, and is not run again: " + of.why
			for end := time.Now().Add(againMost + 5*time.Second); of.why != "" && says() != want && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			}
			if got := says(); of.why != "" && got != want {
				t.Errorf("the server tells %q, and not %q", got, want)
			}
			if got := f.sent(t, len(of.sent)); got != of.sent {
				t.Errorf("the shell is sent %q, and not %q", got, of.sent)
			}
		})
	}
}

// A shell that runs a script, or a command it was given, reads no line, whatever options it has
func TestAShellAtItsPromptIsToldByItsArguments(t *testing.T) {
	for line, want := range map[string]bool{"": true, "-i": true, "-l": true, "--login": true, "--rcfile f -i": true, "--rcfile f": true, "-o vi": true, "+o history": true, "--noprofile --norc": true,
		"-f": true, "x.sh": false, "-e x.sh": false, "-c id": false, "-ic id": false, "--rcfile f x.sh": false, "-o vi x.sh": false, "-- x.sh": false, "--command=id": false} {
		if got := prompts(strings.Fields(line)); got != want {
			t.Errorf("one run with %q is at its prompt: %v", line, got)
		}
	}
}

// A server that takes another's place keeps its sessions on, one that takes over from an alterm of
// before there was a shelf begins to
func TestAServerReplacedKeepsItsSessionsOn(t *testing.T) {
	t.Parallel()
	s := setStage(t, "alterm", eachSecond)
	cmd := s.serves()
	c := s.watcher()
	c.opens("/usr", wire.Place{Name: "a"})
	s.keeps("a session", func(l *layout) bool { return len(l.Sessions) == 1 })
	s.replaced("alterm")
	c.opens("/etc", wire.Place{Side: wire.SideRight, To: 1})
	s.keeps("two", func(l *layout) bool { return len(l.Sessions) == 2 })
	if _, err := own(strings.TrimSuffix(s.shelf(""), "/")); err != errServing {
		t.Errorf("a server that took another's place holds no lock on its shelf: %v", err)
	}
	s.replaced("before") // whose form of the list has no tree, and lets its client go
	os.RemoveAll(s.shelf(""))
	s.replaced("alterm")
	d := s.watcher()
	are := func(wire.Message) bool { return strings.Contains(d.holding(), "[1 in /usr 2 in /etc]") }
	if !are(nil) { // told with its first tree, or as they are looked at
		d.until("where they are", are)
	}
	want := d.holding()
	s.keeps("both, of an older server", func(l *layout) bool { return len(l.Sessions) == 2 })
	cmd.Process.Signal(syscall.SIGTERM)
	s.ends(cmd)
	s.serves()
	if got := s.watcher().holding(); got != want {
		t.Errorf("the server held\n%s\nand it is back as\n%s", want, got)
	}
}

// An alterm of before there was the word that asks for it, as v0.34.0, answers that as any word it
// does not know, and what asks takes it for nothing to tell
func TestAnOlderServerHasNothingToTell(t *testing.T) {
	t.Parallel()
	s := onStage(t, "deaf", "")
	c := s.watcher()
	c.opens("/", wire.Place{})
	answers := func(w wire.Word) string {
		nc, err := net.Dial("unix", s.socket())
		if err != nil {
			t.Fatal(err)
		}
		defer nc.Close()
		nc.Write(wire.AppendWord(nil, w, ""))
		b, _ := os.ReadFile("/dev/null")
		for buf := make([]byte, 4096); ; {
			n, err := nc.Read(buf)
			if b = append(b, buf[:n]...); err != nil {
				return string(b)
			}
		}
	}
	if known, other := answers(wire.WordReport), answers(200); known != other || !strings.Contains(known, "does not know") {
		t.Errorf("asked what it has to tell it answers %q, and to a word there is not %q", known, other)
	}
	if got := s.says(); got != "" {
		t.Errorf("it is taken to tell %q", got)
	}
}
