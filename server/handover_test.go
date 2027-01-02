//go:build linux || freebsd

package server

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
	"golang.org/x/sys/unix"
)

var keep = flag.Bool("keep", false, "keep a list in listVersion under testdata, where none is yet")

// faults are the points of handover.go at which a binary fails where ALTERM_FAULT, which the
// server is started with, says so, by the lines each comes before
var faults = [][2]string{
	{"here", "	if err = st.say(wire.WordHere, strconv.Itoa(wire.Version)); err == nil {\n"},
	{"trial", "	l, err := k.readList()\n	if err == nil {\n"},
	{"serving", "	if err = st.say(wire.WordServing, \"\"); err == nil {\n"},
	{"rebuild", "	s, err := rebuild(cfg, l, k)\n	if err == nil {\n		err = s.adopt(l)\n	}\n	if err != nil {\n		return err\n	}\n	st, err := newLine(l.StandIn)\n"},
	{"standing", "	if _, err = st.hear(wire.WordServing, bound); err == nil {\n"},
}

const failing = `// fail does at a point what ALTERM_FAULT, point=what, says: kill, hang, refuse, or wait,
// once it made the file at in XDG_RUNTIME_DIR, until there is one named on
func fail(point string) {
	at, what, _ := strings.Cut(os.Getenv("ALTERM_FAULT"), "=")
	dir := os.Getenv("XDG_RUNTIME_DIR")
	switch {
	case at != point:
	case what == "kill":
		unix.Kill(os.Getpid(), unix.SIGKILL)
		time.Sleep(time.Hour)
	case what == "hang":
		time.Sleep(time.Hour)
	case what == "wait":
		os.WriteFile(filepath.Join(dir, "at"), nil, 0o600)
		for _, err := os.Stat(filepath.Join(dir, "on")); err != nil; _, err = os.Stat(filepath.Join(dir, "on")) {
			time.Sleep(time.Millisecond)
		}
	case what == "refuse":
		fmt.Fprintln(os.Stderr, "alterm: it was told to refuse")
		os.Exit(1)
	}
}

`

// faulty is handover.go's lines that fail so, and those of more, each what takes its place
func faulty(more ...[2]string) [][2]string {
	const last = "// clock is the system's time"
	for _, f := range faults {
		more = append(more, [2]string{f[1], "	fail(\"" + f[0] + "\")\n" + f[1]})
	}
	return append(more, [2]string{last, failing + last})
}

// The binaries of the hand-over's tests, each alterm's own but for lines of its files: one whose
// saved form or whose messages are of the next version; those of before a shell's marks, their
// commands' times, their lines, the pins and the tree, whose core takes no part of what they had not; one that fails where
// told to, and that with short bounds; and one that knows no word for what a server has to tell, and
// one that ends as it brings back what was kept
var variants = map[string]map[string][][2]string{
	"alterm": nil,
	"unmarked": {"wire/wire.go": {{"const Version = 10\n", "const Version = 7\n"}},
		"server/handover.go": {{"const listVersion, listLeast = 6, 1\n", "const listVersion, listLeast = 2, 1\n"}},
		"core/vt/save.go":    {{"= core.Selections, l.shown+history, 1, 1, 1\n", "= core.Selections, l.shown+history, 0, 0, 0\n"}}},
	"untimed": {"wire/wire.go": {{"const Version = 10\n", "const Version = 8\n"}},
		"server/handover.go": {{"const listVersion, listLeast = 6, 1\n", "const listVersion, listLeast = 3, 1\n"}},
		"core/vt/save.go": {{"= core.Selections, l.shown+history, 1, 1, 1\n", "= core.Selections, l.shown+history, 1, 0, 0\n"},
			{"		v.loading.count[listCommands] = of[0] + of[1]\n", ""}}},
	"unlined": {"wire/wire.go": {{"const Version = 10\n", "const Version = 9\n"}},
		"server/handover.go": {{"const listVersion, listLeast = 6, 1\n", "const listVersion, listLeast = 4, 1\n"}},
		"core/vt/save.go":    {{"= core.Selections, l.shown+history, 1, 1, 1\n", "= core.Selections, l.shown+history, 1, 1, 0\n"}}},
	"before": {"wire/wire.go": {{"const Version = 10\n", "const Version = 6\n"}},
		"server/handover.go": {{"const listVersion, listLeast = 6, 1\n", "const listVersion, listLeast = 1, 1\n"}}},
	"unpinned": {"server/handover.go": {{"const listVersion, listLeast = 6, 1\n", "const listVersion, listLeast = 5, 1\n"}},
		"server/server.go": {{"m.Follows, m.Pins\n", "m.Follows, false\n"}}},
	"deaf":   {"server/handover.go": {{"	if err == nil && w == wire.WordReport {\n", "	if false {\n"}}},
	"frail":  {"server/restore.go": {{"	makes := make([]making, len(l.Sessions))\n", "	panic(\"it was told to\")\n	makes := make([]making, len(l.Sessions))\n"}}},
	"form":   {"core/core.go": {{"	Form      = 1\n	FormLeast = 1\n", "	Form      = 2\n	FormLeast = 2\n"}}},
	"wire":   {"wire/wire.go": {{"const Version = 10\n", "const Version = 11\n"}}},
	"faulty": {"server/handover.go": faulty()},
	"hasty": {"server/handover.go": faulty([2]string{"	hereWait  = 5 * time.Second\n", "	hereWait  = 2 * time.Second\n"},
		[2]string{"	loadWait  = 10 * time.Second\n", "	loadWait  = time.Second\n"}),
		"server/session.go": {{"	endGrace = 10 * time.Second ", "	endGrace = 100 * time.Millisecond "}}},
	"brief": {"server/server.go": {{"const backWait = 10 * time.Second\n", "const backWait = 4 * time.Second\n"}}},
}

// builds are the variants made, each once by the go command, in a directory that goes with
// the tests
var builds = struct {
	sync.Mutex
	dir  string
	made map[string]func() (string, error)
}{made: map[string]func() (string, error){}}

// build is the binary named so
func build(t testing.TB, name string) string {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command to build alterm with")
	}
	builds.Lock()
	var err error
	if builds.dir == "" {
		builds.dir, err = os.MkdirTemp("", "alterm-builds")
	}
	made := builds.made[name]
	if made == nil {
		made = sync.OnceValues(func() (string, error) { return builds.dir + "/" + name, compile(builds.dir, name) })
		builds.made[name] = made
	}
	builds.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	path, err := made()
	if errors.Is(err, errNotHere) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatalf("building %s: %v", name, err)
	}
	return path
}

// of0440 names alterm v0.44.0 as it was released, one of before a mode of no echo and a search by an
// expression, and its commit: it is built from the repository's own history, or is the file that
// ALTERM_TEST_V0440 names, where the tests run apart from that
const (
	of0440     = "v0.44.0"
	commit0440 = "14e02f1630711b70b15ed8346d5bb4ea5a395ea2"
)

var errNotHere = errors.New("no alterm v0.44.0: its commit is not in this repository, nor does ALTERM_TEST_V0440 name one")

// released builds it into dir
func released(root, dir string) error {
	to := filepath.Join(dir, of0440)
	if file := os.Getenv("ALTERM_TEST_V0440"); file != "" {
		return os.Symlink(file, to)
	}
	tree := to + "-tree"
	if err := os.Mkdir(tree, 0o700); err != nil {
		return err
	}
	files, err := exec.Command("git", "-C", root, "archive", commit0440).Output()
	if err != nil {
		return errNotHere
	}
	unpack := exec.Command("tar", "-x", "-C", tree)
	unpack.Stdin = bytes.NewReader(files)
	if out, err := unpack.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	cmd := exec.Command("go", "build", "-buildvcs=false", "-tags", "alterm_nogui", "-o", to, "./cmd/alterm")
	cmd.Dir = tree
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// compile builds the variant named so into dir, its lines put in by an overlay. None names the commit that it is of: of a tree
// with nothing changed they would all be one alterm, which an update passes over.
func compile(dir, name string) error {
	root, err := filepath.Abs("..")
	if err != nil {
		return err
	}
	if name == of0440 {
		return released(root, dir)
	}
	replace := map[string]string{}
	for file, lines := range variants[name] {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			return err
		}
		src := string(b)
		for _, l := range lines {
			if n := strings.Count(src, l[0]); n != 1 {
				return fmt.Errorf("%s has %d of the lines %q", file, n, l[0])
			}
			src = strings.Replace(src, l[0], l[1], 1)
		}
		copied := filepath.Join(dir, name+"-"+filepath.Base(file))
		if err := os.WriteFile(copied, []byte(src), 0o600); err != nil {
			return err
		}
		replace[filepath.Join(root, file)] = copied
	}
	overlay, _ := json.Marshal(map[string]any{"Replace": replace})
	over := filepath.Join(dir, name+".json")
	if err := os.WriteFile(over, overlay, 0o600); err != nil {
		return err
	}
	cmd := exec.Command("go", "build", "-buildvcs=false", "-tags", "alterm_nogui", "-overlay", over, "-o", filepath.Join(dir, name), "./cmd/alterm")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// stage is a server of one of those binaries, on a socket in a directory of its own
type stage struct {
	t                testing.TB
	dir              string
	env              []string
	binary, settings string
}

// onStage starts the server named so, which keeps lines enough for a test to read whole
func onStage(t testing.TB, name, fault string) *stage {
	t.Helper()
	return onStageWith(t, name, "session.history = 1000000\nclipboard.program_paste = true\n", fault)
}

// onStageWith starts one with settings of a test's own
func onStageWith(t testing.TB, name, settings, fault string) *stage {
	t.Helper()
	s := setStage(t, name, settings, "ALTERM_FAULT="+fault)
	if out, err := s.run(name, "-server", "-config", s.settings); err != nil {
		t.Fatalf("the server %s: %v: %s", name, err, out)
	}
	t.Cleanup(func() { // the server ends with its last session
		for _, id := range s.sessions("alterm", "wire", "before") {
			s.run(id[1], "kill", id[0])
		}
	})
	return s
}

// setStage has all that a server of the binary named so takes, but that: its settings, its
// environment with vars, and the directories it finds by that
func setStage(t testing.TB, name, settings string, vars ...string) *stage {
	t.Helper()
	s := &stage{t: t, dir: shortDir(t), binary: build(t, name)}
	s.env = append(append(os.Environ(), "XDG_RUNTIME_DIR="+s.dir, "XDG_STATE_HOME="+s.dir+"/state", "HOME="+s.dir, "SHELL=/bin/sh"), vars...)
	s.settings = filepath.Join(s.dir, "alterm.toml")
	if err := os.WriteFile(s.settings, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	return s
}

// run runs the binary named so with args, and returns what it says
func (s *stage) run(name string, args ...string) (string, error) {
	s.t.Helper()
	cmd := exec.Command(build(s.t, name), args...)
	cmd.Env = s.env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// sessions is the number of each session there is, with the first of names that lists it
func (s *stage) sessions(names ...string) (all [][2]string) {
	for _, name := range names {
		out, err := s.run(name, "ls")
		if err != nil {
			continue
		}
		for line := range strings.Lines(out) { // beside a group's and a tab's
			if line, in := strings.CutPrefix(line, "    "); in {
				id, _, _ := strings.Cut(line, ":")
				all = append(all, [2]string{id, name})
			}
		}
		return all
	}
	return nil
}

func (s *stage) socket() string { return filepath.Join(s.dir, "alterm", "server.sock") }

// replaced has the server become the binary named so, and returns what that says
func (s *stage) replaced(name string) string {
	s.t.Helper()
	verb := []string{"update", "server"}
	if name == of0440 {
		verb = []string{"replace"}
	}
	return s.updates(name, verb...)
}

// refused has the server asked to become the binary at path, and not become it: it says
// why, and that has to hold want
func (s *stage) refused(path, want string) {
	s.t.Helper()
	word, text := s.ask(path)
	if word != wire.WordRefused || !strings.Contains(text, want) {
		s.t.Errorf("asked to become %s the server answers %d, %q; want a refusal of %q", path, word, text, want)
	}
}

// ask asks the server to become the binary at path, whatever that is
func (s *stage) ask(path string) (wire.Word, string) {
	s.t.Helper()
	nc, err := net.Dial("unix", s.socket())
	if err != nil {
		s.t.Fatal(err)
	}
	defer nc.Close()
	nc.Write(wire.AppendWord(nil, wire.WordBecome, path))
	b, _ := io.ReadAll(nc)
	for {
		kind, payload, rest, err := wire.Next(b)
		if err != nil || kind == 0 {
			return 0, fmt.Sprintf("no answer, %v", err)
		}
		if kind == wire.TypeWord {
			w, text, _ := wire.ParseWord(payload)
			return w, text
		}
		b = rest
	}
}

// lines is every line of session id, history's and the screen's, as its runes
func (c *client) lines(id uint32) (all []string) {
	c.t.Helper()
	st := c.states[id]
	for row := -int(st.History) - int(st.Rows); row < int(st.Rows); { // from ahead of the first, as more may have scrolled since
		c.send(&wire.History{Session: id, Row: row, N: 4096})
		r := c.until("rows", func(m wire.Message) bool { _, ok := m.(*wire.Rows); return ok }).(*wire.Rows)
		for y := range r.N() {
			var b strings.Builder
			for _, cell := range r.Cells[y*r.Cols : (y+1)*r.Cols] {
				if cell.Attrs&terminal.AttrSpacer == 0 {
					b.WriteRune(max(cell.Rune, ' '))
				}
			}
			all = append(all, strings.TrimRight(b.String(), " "))
		}
		if r.N() == 0 {
			c.t.Fatalf("session %d gives no row from %d on", id, row)
		}
		row = r.Row + r.N()
	}
	return all
}

// counts checks that all holds the numbers from 1 on, a line each, once and in order,
// before a line that says end, and returns how many
func counts(t testing.TB, all []string) int {
	t.Helper()
	n := 0
	for _, line := range all {
		if line == "end" {
			return n
		}
		if n++; line != strconv.Itoa(n) {
			t.Fatalf("line %d is %q", n, line)
		}
	}
	t.Fatalf("%d lines, and none that says end", n)
	return n
}

// typing is a client of session id that types numbers, a line each, until it is told to
// stop or its server lets go of it: every one it wrote before that is typed
type typing struct {
	*client
	id      uint32
	n       int
	stopped chan struct{}
	stop    chan struct{}
}

func (s *stage) types(id uint32, from int) *typing {
	s.t.Helper()
	k := &typing{client: dial(s.t, s.socket(), true), id: id, n: from, stopped: make(chan struct{}), stop: make(chan struct{})}
	k.attach(id, 80, 24)
	k.nc.SetReadDeadline(time.Time{})
	told := make(chan struct{})
	go func() { // what a client does: it leaves once told, or let go of
		b := make([]byte, 64<<10)
		for {
			if _, err := k.nc.Read(b); err != nil {
				close(told)
				return
			}
		}
	}()
	go func() {
		defer close(k.stopped)
		for {
			select {
			case <-told:
				k.nc.Close()
				return
			case <-k.stop:
				k.nc.CloseWrite()
				return
			default:
			}
			k.n++
			text := strconv.Itoa(k.n) + "\n"
			if _, err := k.nc.Write(wire.Append(nil, &wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: text}})); err != nil {
				k.n--
				return
			}
			time.Sleep(50 * time.Microsecond)
		}
	}()
	return k
}

// ended waits for the typing's end, told to stop or not, and returns the last number typed
func (k *typing) ended(stop bool) int {
	k.t.Helper()
	if stop {
		close(k.stop)
	}
	select {
	case <-k.stopped:
	case <-time.After(20 * time.Second):
		k.t.Fatal("a client that types is neither told nor let go of")
	}
	return k.n
}

// counter counts until a file is there, and to no more than a history holds on a machine that takes long
const counter = `i=0; while [ ! -e "$0" ]; do if [ $i -lt 900000 ]; then i=$((i+1)); echo $i; else sleep 0.1; fi; done; echo end; stty size; read x`

// A server replaced loses nothing of its sessions: each number a program counts is read
// once and in order, each byte typed reaches its program once, no signal does, the
// terminal has its size, an alternate screen is left for the main one behind it, and a
// program's last words and its status are told as ever
func TestAServerReplacedLosesNothing(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	stop, typed := filepath.Join(s.dir, "stop"), "typed"
	a := dial(t, s.socket(), true)
	var counted []uint32
	for range 6 {
		counted = append(counted, a.attach(0, 30, 10, "sh", "-c", counter, stop))
	}
	quiet := a.attach(0, 40, 6, "sh", "-c", `for s in HUP INT QUIT TERM WINCH CONT TSTP TTIN TTOU USR1 USR2 PIPE ALRM; do trap "echo got $s" $s; done; echo armed; read x; echo "read $x"; read x`)
	a.shows(quiet, "armed")
	echo := a.attach(0, 80, 24, "sh", "-c", "stty raw -echo; echo ready; exec cat >"+filepath.Join(s.dir, typed))
	a.shows(echo, "ready")
	full := a.attach(0, 40, 6, "sh", "-c", `echo main; printf '\033[?1049h\033[2;3Halternate'; read x; printf '\033[?1049l'; echo back; stty size; read x`)
	a.shows(full, "alternate")
	last := a.attach(0, 40, 5, "sh", "-c", "read x; i=0; while [ $i -lt 2000 ]; do i=$((i+1)); echo $i; done; echo last words; exit 7")
	k := s.types(echo, 0)
	for hop := range 3 { // each time by another process of the file
		if said := s.replaced("alterm"); !strings.Contains(said, "10 sessions kept") {
			t.Errorf("hand-over %d: %q", hop, said)
		}
		time.Sleep(20 * time.Millisecond)
	}
	n := k.ended(true)

	b := dial(t, s.socket(), true)
	b.attach(last, 40, 5)
	b.send(key(last, terminal.KeyEnter, 0))
	if m := b.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Session != last || m.Status != 7 {
		t.Errorf("session %d ended %d after it, want session %d and 7", m.Session, m.Status, last)
	}
	if got := b.text(last); got != "1998\n1999\n2000\nlast words" {
		t.Errorf("its program's last words are\n%s", got)
	}
	b.attach(quiet, 40, 6)
	b.send(&wire.Input{Session: quiet, Event: terminal.Event{Type: terminal.EventPaste, Text: "on\n"}})
	b.shows(quiet, "read on")
	if got := b.text(quiet); got != "armed\non\nread on" {
		t.Errorf("a program that tells of signals writes\n%s", got)
	}
	b.attach(full, 40, 6)
	b.shows(full, "alternate")
	b.send(key(full, terminal.KeyEnter, 0))
	b.shows(full, "6 40")
	if got := b.text(full); got != "main\nback\n6 40" {
		t.Errorf("the main screen behind the alternate one is\n%s", got)
	}
	s.put("stop")
	for _, id := range counted {
		b.attach(id, 30, 10)
		b.shows(id, "10 30")
		if n := counts(t, b.lines(id)); n < 1000 {
			t.Errorf("session %d counted to %d alone", id, n)
		}
	}
	s.took(typed, n)
	if a.list(); a.eof || a.text(echo) != "ready" {
		t.Errorf("a client attached before them all is let go of, or shows\n%s", a.text(echo))
	}
}

// took checks that file holds the numbers from 1 to n as they were typed, each once
func (s *stage) took(file string, n int) {
	s.t.Helper()
	var got []byte
	want := ""
	for i := range n {
		want += strconv.Itoa(i+1) + "\r" // as a paste's lines end
	}
	for end := time.Now().Add(10 * time.Second); len(got) < len(want) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		got, _ = os.ReadFile(filepath.Join(s.dir, file))
	}
	if string(got) != want || n == 0 {
		i := 0
		for i < len(got) && i < len(want) && got[i] == want[i] {
			i++
		}
		s.t.Errorf("%d numbers typed are %d bytes, read as %d, apart from byte %d on: %q", n, len(want), len(got), i, got[i:min(i+40, len(got))])
	}
}

// A binary that speaks other messages takes the server's place, and hands the sessions back:
// it is asked in no message. One that does not take the form the cores are saved in is
// refused, and the server goes on.
func TestABinaryOfAnotherVersionTakesTheServersPlaceOrIsRefused(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 30, 6, "sh", "-c", `echo kept; read x; echo "$x"; read x`)
	a.shows(id, "kept")
	s.refused(build(t, "form"), "a form this alterm does not take")
	a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "still\n"}})
	a.shows(id, "still")

	// A client of other messages than the new server's is let go of, and what it typed
	// until it left is its program's
	echo := a.attach(0, 80, 24, "sh", "-c", "stty raw -echo; echo ready; exec cat >"+filepath.Join(s.dir, "typed"))
	a.shows(echo, "ready")
	k := s.types(echo, 0)
	time.Sleep(10 * time.Millisecond)
	s.replaced("wire")
	s.took("typed", k.ended(false))
	if _, err := s.run("alterm", "ls"); err == nil {
		t.Error("a client of other messages is taken by the new server")
	}
	if got := s.sessions("wire"); len(got) != 2 || got[0][0] != strconv.Itoa(int(id)) || got[1][0] != strconv.Itoa(int(echo)) {
		t.Errorf("the new server has the sessions %v, want %d and %d", got, id, echo)
	}
	if out, err := s.run("alterm", "ls"); err == nil || !strings.Contains(out, "a newer alterm than this one") {
		t.Errorf("a client older than the server says %q, %v", out, err)
	}
	s.replaced("alterm")
	if out, err := s.run("wire", "ls"); err == nil || !strings.Contains(out, "`alterm update`") {
		t.Errorf("a client newer than the server says %q, %v; want the command to give", out, err)
	}
	b := dial(t, s.socket(), true)
	b.attach(id, 30, 6)
	b.shows(id, "still")
}

// nested is a client on a terminal of its own
type nested struct {
	*stage
	name string
	p    *pty.PTY
	text func() string
	wake chan struct{}
	done chan struct{}
}

// nests starts a client of the binary named so with args
func (s *stage) nests(name string, args ...string) *nested {
	s.t.Helper()
	p, err := pty.Start(append([]string{build(s.t, name), "-config", s.settings}, args...), "/", 80, 10, s.env[len(os.Environ()):]...)
	if err != nil {
		s.t.Fatal(err)
	}
	k, mu := vt.New(80, 10, 100), sync.Mutex{}
	n := &nested{stage: s, name: name, p: p, wake: make(chan struct{}, 1), done: make(chan struct{})}
	n.text = func() string {
		mu.Lock()
		defer mu.Unlock()
		cells := make([]core.Cell, 800)
		k.Rows(cells, 0, 10)
		return string(slices.Collect(func(yield func(rune) bool) {
			for _, c := range cells {
				if !yield(max(c.Rune, ' ')) {
					return
				}
			}
		}))
	}
	go func() {
		defer close(n.done)
		for b := make([]byte, 4096); ; {
			got, err := p.Read(b)
			mu.Lock()
			k.Feed(b[:got])
			replies := k.Replies(nil)
			mu.Unlock()
			select {
			case n.wake <- struct{}{}:
			default:
			}
			if p.Write(replies); err != nil {
				return
			}
		}
	}()
	return n
}

// until waits for the client to show want
func (n *nested) until(want string) {
	n.t.Helper()
	for end := time.After(10 * time.Second); !strings.Contains(n.text(), want); {
		select {
		case <-n.wake:
		case <-end:
			n.t.Fatalf("a client %s does not show %q, but %q", n.name, want, n.text())
		}
	}
}

// ended is all that is on the terminal once the client has ended
func (n *nested) ended() string {
	n.t.Helper()
	select {
	case <-n.done:
	case <-time.After(10 * time.Second):
		n.t.Fatalf("a client %s does not end, and shows %q", n.name, n.text())
	}
	return n.text()
}

// pid is the client's process: on FreeBSD the one that the session's leader, alterm's own there, began
func (n *nested) pid() int {
	n.t.Helper()
	pid := n.p.State().Pid
	if runtime.GOOS == "freebsd" {
		out, err := exec.Command("pgrep", "-P", strconv.Itoa(pid)).Output()
		if pid, _ = strconv.Atoi(strings.TrimSpace(string(out))); pid == 0 {
			n.t.Fatalf("the leader of %s began %q: %v", n.name, out, err)
		}
	}
	return pid
}

// runs waits for the client's process to be the binary named so, begun again or not
func (n *nested) runs(name string, again bool) {
	n.t.Helper()
	pid, is := strconv.Itoa(n.pid()), ""
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		out, _ := exec.Command("ps", "-ww", "-o", "args=", "-p", pid).Output()
		if is = string(out); strings.HasPrefix(is, build(n.t, name)+" ") && strings.Contains(is, " -again ") == again {
			return
		}
	}
	n.t.Fatalf("the client %s is %q, want %s, begun again %v", n.name, is, name, again)
}

// An update has the server become the binary that asks and then each client, in the process it was and at the group it
// showed, its settings read anew: with a server of other messages, which can have none of the clients there were, too. The
// server alone leaves them as they are; and the clients alone become that only of a server which is that alterm.
func TestAnUpdateHasTheServerAndItsClientsBeThisAlterm(t *testing.T) {
	t.Parallel()
	s := onStageWith(t, "alterm", "session.history = 1000000\nkeys.prefix = \"ctrl_b\"\n", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 80, 9, "sh", "-c", `echo kept; while read x; do echo "<$x>"; done`)
	a.shows(id, "kept")
	s.updates("alterm", "new", "-d", "-group", "beside", "sh", "-c", "echo another; read x")
	one, two := s.nests("alterm", "attach", "beside"), s.nests("alterm", "attach", "main")
	one.until("another")
	two.until("kept")

	if said := s.updates("alterm", "update", "client"); said != "2 clients start again as this alterm" {
		t.Errorf("of the clients alone it says %q", said)
	}
	for _, n := range []*nested{one, two} {
		n.runs("alterm", true)
	}
	one.until("another")
	two.until("kept")
	two.p.Write([]byte("typed\r"))
	two.until("<typed>")

	if err := os.WriteFile(s.settings, []byte("strip.left = [{ text = \"anew \" }]\nstrip.row = \"always\"\nkeys.prefix = \"ctrl_b\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s.replaced("deaf")
	one.runs("alterm", true) // the server alone
	if two.p.Write([]byte("still\r")); strings.Contains(two.text(), "anew") {
		t.Error("a client is another as the server alone is updated")
	}
	two.until("<still>")
	for _, name := range []string{"alterm", "wire"} { // of the messages there were, and of others
		said := s.updates(name, "update")
		if want := " sessions kept, held "; !strings.Contains(said, want) || name == "alterm" && !strings.HasSuffix(said, "\n2 clients start again as this alterm") {
			t.Errorf("updated to %s it says %q", name, said)
		}
		for _, n := range []*nested{one, two} {
			n.runs(name, true)
			n.until("anew")
			all, _ := exec.Command("ps", "-ax", "-o", "ppid=", "-o", "stat=").Output()
			for line := range strings.Lines(string(all)) {
				if of := strings.Fields(line); len(of) == 2 && of[0] == strconv.Itoa(n.pid()) && strings.HasPrefix(of[1], "Z") {
					t.Errorf("updated to %s a client has a process that ended for it yet", name)
				}
			}
		}
		one.until("another")
		two.until("<still>")
		two.p.Write([]byte("by " + name + "\r"))
		two.until("<by " + name + ">")
	}
	if out, err := s.run("alterm", "update", "client"); err == nil || !strings.Contains(out, "`alterm update` has both be this one") {
		t.Errorf("a server of another alterm has its clients be this one: %q, %v", out, err)
	}
	two.runs("wire", true)
	s.run("wire", "kill", "beside")
	one.until("<by wire>") // the other group
	s.run("wire", "kill", "main")
	one.ended()
	two.ended()
}

// Of the clients there are an update has those become the binary that know how, but for one that is it already, as far as
// what the two are named tells, and tells how many are left as they are; a command's connection is none
func TestAnUpdateSaysWhatBecomesOfTheClients(t *testing.T) {
	defer func(is string) { core.Build = is }(core.Build)
	for _, of := range []struct {
		build, is string // the server's, and what its clients said that they are
		already   bool
	}{{"v0.55.0+20270102030405.abcdefabcdef", "v0.55.0+20270102030405.abcdefabcdef", true}, {"v0.55.0+20270102030405.abcdefabcdef", "v0.53.0", false}, {"v0.55.0+20270102030405.abcdefabcdef", "", false},
		{"v0.55.0", "v0.55.0", false}, {"v0.55.0+20270102030405.abcdefabcdef.dirty", "v0.55.0+20270102030405.abcdefabcdef.dirty", false}} {
		core.Build = of.build
		s := newServer(config.Default(), nil, nil)
		if says := s.leads("/new"); says != "no client is here to start again" {
			t.Errorf("of no client it says %q", says)
		}
		all := map[string]*conn{}
		for name, asks := range map[string]wire.Watch{"one": {Reports: true, Follows: true}, "two": {Reports: true, Follows: true}, "old": {Reports: true}, "a command": {}} {
			c := s.newConn(nil)
			c.watches, c.reports, c.follows, c.is = true, asks.Reports, asks.Follows, of.is
			s.conns[c], all[name] = true, c
		}
		want := "2 clients start again as this alterm\n1 client is from before v0.54.0 and cannot start again by itself: close it, and start alterm again"
		if of.already {
			want = "3 clients are this alterm already"
		}
		if says := s.leads("/new"); says != want {
			t.Errorf("of %+v it says %q, want %q", of, says, want)
		}
		for name, c := range all {
			dst, _ := c.tree(nil)
			got := ""
			for kind, payload, rest, _ := wire.Next(dst); kind != 0; kind, payload, rest, _ = wire.Next(rest) {
				if m, _ := wire.Parse(kind, payload); kind == wire.TypeBecome {
					got += m.(*wire.Become).Path
				}
			}
			if want := map[bool]string{true: "/new"}[!of.already && (name == "one" || name == "two")]; got != want {
				t.Errorf("of %+v the client %s is told to become %q, want %q", of, name, got, want)
			}
		}
	}
}

// A client of before there was that is left as it is by an update, which says so
func TestAClientOfBeforeStaysBehindAnUpdate(t *testing.T) {
	t.Parallel()
	s := onStageWith(t, of0440, "", "")
	id := s.updates(of0440, "new", "-d", "sh", "-c", `echo kept; while read x; do echo "<$x>"; done`)
	old := s.nests(of0440)
	old.until("kept")
	if said := s.updates("alterm", "update"); !strings.HasSuffix(said, "\n1 client is from before v0.54.0 and cannot start again by itself: close it, and start alterm again") {
		t.Errorf("session %s's client: it says %q", id, said)
	}
	old.p.Write([]byte("typed\r"))
	old.until("<typed>")
	old.runs(of0440, false)
}

// updates runs the binary named so, which has to do what it is asked, and returns what it says
func (s *stage) updates(name string, args ...string) string {
	s.t.Helper()
	out, err := s.run(name, args...)
	if err != nil {
		s.t.Fatalf("%s %q: %v: %s", name, args, err, out)
	}
	return out
}

// With sessions off a server of other messages, which has none of the clients there were, keeps what it is handed for the
// windows to come back to, and where none did in the time that they have it ends
func TestAServerOfOtherMessagesWaitsForItsWindows(t *testing.T) {
	for name, comes := range map[string]bool{"a window that comes back": true, "one that does not": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := onStageWith(t, "unlined", "[features]\nsessions = false\n", "")
			w := s.nests("unlined", "new", "sh", "-c", "echo kept; read x")
			if w.until("kept"); !comes {
				unix.Kill(w.pid(), unix.SIGSTOP)
			}
			if s.replaced("brief"); comes {
				w.runs("brief", true)
			} else {
				unix.Kill(w.pid(), unix.SIGKILL)
			}
			left := len(s.sessions("brief"))
			if left != 1 {
				t.Errorf("it is waited for with %d sessions", left)
			}
			wait := map[bool]time.Duration{true: 5 * time.Second, false: 20 * time.Second}[comes]
			for end := time.Now().Add(wait); time.Now().Before(end) && (comes || left > 0); time.Sleep(50 * time.Millisecond) {
				left = len(s.sessions("brief"))
			}
			if comes != (left == 1) {
				t.Errorf("%d sessions are left behind it", left)
			}
		})
	}
}

// Between an alterm of the messages before these and this one either's server is replaced by the other,
// its sessions kept, a client that knows how becomes that one too, whichever it is, and one that does not is let go of,
// told why. A client that is started then, or before, is told of a server that is the older by the command that mends
// it, and of a newer by what it is.
func TestAnOlderAltermAndThisOneTakeEachOthersPlace(t *testing.T) {
	t.Parallel()
	for _, way := range [][3]string{{"unlined", "alterm", "`alterm update`"}, {"alterm", "unlined", "a newer alterm than this one"}} {
		s := onStage(t, way[0], "")
		if out, err := s.run(way[0], "new", "-d", "sh", "-c", `printf '\033]12;#102030\007kept'; exec sleep 600`); err != nil {
			t.Fatalf("%s starts no session: %v: %s", way[0], err, out)
		}
		if out, err := s.run(way[1], "ls"); err == nil || !strings.Contains(out, way[2]) {
			t.Errorf("a client %s at the server %s says %q, %v; want %s", way[1], way[0], out, err, way[2])
		}
		shown := s.nests(way[0])
		shown.until("kept")
		var other *client
		if way[0] == "alterm" { // whose messages these tests speak
			other = dial(t, s.socket(), false)
			other.attach(1, 30, 6)
		}
		if said := s.replaced(way[1]); !strings.Contains(said, "1 session kept") {
			t.Errorf("replaced by %s: %q", way[1], said)
		}
		shown.runs(way[1], true)
		shown.until("kept")
		if other != nil {
			why := other.until("why it is let go of", func(m wire.Message) bool { _, ok := m.(*wire.Error); return ok }).(*wire.Error)
			if !strings.Contains(why.Text, "another version of alterm serves now, its sessions kept") {
				t.Errorf("a client that does not follow is told %q", why.Text)
			}
		}
		for i, name := range way[:2] {
			if out, err := s.run(name, "read", "-pane", "1"); (err == nil) != (i == 1) || i == 1 && !strings.HasPrefix(out, "kept") {
				t.Errorf("at the server %s a client %s reads %q, %v", way[1], name, out, err)
			}
		}
		s.run(way[1], "kill", "1")
		shown.ended()
	}
}

// A client that stays is told by a Hello that another alterm serves, where it asked for that, each time;
// one that did not is sent none, which would end it. The color of a cursor is told it no second time,
// and one set since as ever.
func TestAClientThatStaysHearsOfAnotherAlterm(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a, b := dial(t, s.socket(), true), dial(t, s.socket(), true)
	id := a.attach(0, 30, 6, "sh", "-c", `printf '\033]12;#102030\007kept'; read x; printf '\033]12;#405060\007more'; read x`)
	a.shows(id, "kept")
	b.attach(id, 30, 6)
	b.shows(id, "kept")
	a.send(&wire.Watch{Hellos: true})
	b.send(&wire.Watch{Reports: true})
	isHello := func(m wire.Message) bool { _, ok := m.(*wire.Hello); return ok }
	for hop := range 2 {
		s.replaced("alterm")
		if m := a.until("a hello", isHello).(*wire.Hello); m.Alterm != core.Build && !strings.HasPrefix(m.Alterm, "v") {
			t.Errorf("hand-over %d: the alterm that serves is told as %q", hop, m.Alterm)
		}
		b.list()
	}
	if got := a.states[id].CursorColor; got != 1<<24|0x102030 {
		t.Errorf("the cursor's color is %#x", got)
	}
	a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x\n"}})
	for _, c := range []*client{a, b} {
		c.shows(id, "more")
		if got := c.states[id].CursorColor; got != 1<<24|0x405060 || c.colored != 2 {
			t.Errorf("set anew the cursor's color is %#x, told %d times", got, c.colored)
		}
	}
	if b.hellos != 1 {
		t.Errorf("a client that did not ask is told of another alterm %d times", b.hellos-1)
	}
}

// What a shell said is handed on with its session: where its marks stand, the time of each command
// and its line. An alterm of before the lines keeps the rest, one of before each had a time the marks
// and the last one's, by which an end that failed is still found, and one of before there were marks
// has the sessions less that, as the one that comes after either finds them.
func TestAShellsMarksAreHandedOnOrLeftOut(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 30, 6, "sh", "-c", `printf '\033]133;D;7\007\033]133;A\007$ \033]133;B\007ls\n\033]133;C;cmdline_url=ls%%20%%1b\007out'; read x; printf '\033]133;D;5\007done'; read x`)
	a.shows(id, "out")
	facts := func(c *client) wire.Command {
		c.send(&wire.Look{Session: id})
		return c.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts).Command
	}
	marks := func(c *client) (all string) {
		for kind := core.MarkPrompt; kind <= core.MarkFailed; kind++ {
			c.send(&wire.Mark{Session: id, Kind: kind, Lines: c.states[id].Lines, From: wire.Spot{X: -1}})
			f := c.until("a mark's answer", isFound).(*wire.Found)
			all += fmt.Sprintf("%v %v %d %v, ", f.Found, f.First, f.Status, f.Began > 0 && (f.Took > 0 || kind == core.MarkOutput))
		}
		return all
	}
	line := func(c *client) string {
		c.send(&wire.Mark{Session: id, Kind: core.MarkOutput, Lines: c.states[id].Lines, From: wire.Spot{X: -1}})
		n := c.until("a mark's answer", isFound).(*wire.Found).Command
		c.send(&wire.Fetch{Session: id, Kind: wire.FetchLine, N: n})
		c.send(&wire.Look{Session: id})
		f := c.until("a line", func(m wire.Message) bool { _, ok := m.(*wire.Fetched); return ok }).(*wire.Fetched)
		told := c.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts).Line
		if f.Data != told || f.N != n {
			t.Errorf("command %d has the line %q, and the last one %q", f.N, f.Data, told)
		}
		return fmt.Sprintf("%d: %q", n, f.Data)
	}
	const itsLine = `1: "ls \x1b"`
	if got := line(a); got != itsLine {
		t.Errorf("the command's line is %s, want %s", got, itsLine)
	}
	was, at := facts(a), marks(a)
	if was.Mark != core.MarkOutput || was.Status != -1 || was.Began == 0 || at != "true {0 0} -1 false, true {0 2} -1 false, true {1 0} -1 true, true {0 0} 7 false, false {0 0} -1 false, " {
		t.Fatalf("the session's command is %+v, and its marks %s", was, at)
	}
	s.replaced("alterm")
	if got, now := facts(a), marks(a); got != was || now != at || line(a) != itsLine {
		t.Errorf("handed on the command is %+v, for %+v, of line %s, and the marks %s, for %s", got, was, line(a), now, at)
	}
	since := func() int64 { return time.Now().UnixNano() - was.Began }
	least := since()
	a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x\n"}})
	a.shows(id, "done")
	most := since()
	if got := facts(a); got.Mark != core.MarkEnd || got.Status != 5 || got.Began != was.Began || got.Took < least || got.Took > most {
		t.Errorf("ended %d to %d ns after it began, the command is %+v", least, most, got)
	}
	const ended = "true {0 0} -1 false, true {0 2} -1 false, true {1 0} -1 %v, true {0 0} 7 false, true {2 0} 5 %[1]v, "
	was = facts(a)
	if s.replaced("alterm"); facts(a) != was || marks(a) != fmt.Sprintf(ended, true) {
		t.Errorf("handed on the command is %+v, for %+v, and the marks %s", facts(a), was, marks(a))
	}
	s.replaced("unlined")
	if got := s.sessions("unlined"); len(got) != 1 {
		t.Fatalf("an alterm of before the lines has the sessions %v", got)
	}
	s.replaced("alterm")
	a = dial(t, s.socket(), true)
	a.attach(id, 30, 6)
	a.shows(id, "done")
	if got, now := facts(a), marks(a); got != was || now != fmt.Sprintf(ended, true) || line(a) != `1: ""` {
		t.Errorf("back from it the command is %+v, for %+v, of line %s, and the marks %s", got, was, line(a), now)
	}
	s.replaced("untimed")
	if got := s.sessions("untimed"); len(got) != 1 {
		t.Fatalf("an alterm of before the times has the sessions %v", got)
	}
	s.replaced("alterm")
	a = dial(t, s.socket(), true)
	a.attach(id, 30, 6)
	a.shows(id, "done")
	if got, now := facts(a), marks(a); got != was || now != strings.Replace(fmt.Sprintf(ended, false), "true {0 0} 7 false, true {2 0} 5", "true {0 0} 7 false, true {0 0} 7", 1) {
		t.Errorf("back from it the command is %+v, for %+v, and the marks %s", got, was, now)
	}
	s.replaced("unmarked")
	if got := s.sessions("unmarked"); len(got) != 1 {
		t.Fatalf("an alterm of before the marks has the sessions %v", got)
	}
	s.replaced("alterm")
	b := dial(t, s.socket(), true)
	b.attach(id, 30, 6)
	b.shows(id, "done")
	if got, now := facts(b), marks(b); got != (wire.Command{Status: -1}) || strings.Contains(now, "true") {
		t.Errorf("back from it the command is %+v, and the marks %s", got, now)
	}
}

// Whatever becomes of the new binary, no session is lost and no client let go of: refused,
// killed or silent before the server is it, the server goes on; and after, its stand-in
// serves, every program running, though how it ends is not told
func TestAHandOverThatFailsLosesNoSession(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		fault, want string // where the binary fails, and why the server is not it, "" where the stand-in serves
	}{
		{"here=kill", "it says nothing"}, {"here=hang", "it says nothing"}, {"here=refuse", "told to refuse"},
		{"trial=kill", "it ended, or took too long"}, {"trial=hang", "it ended, or took too long"},
		{"rebuild=kill", ""}, {"rebuild=refuse", ""}, {"serving=hang", ""},
		{"standing=kill", "none"}, {"standing=hang", "none"},
	} {
		t.Run(c.fault, func(t *testing.T) {
			t.Parallel()
			name := "faulty"
			if strings.HasSuffix(c.fault, "=hang") {
				name = "hasty"
			}
			s := onStage(t, name, c.fault)
			stop := filepath.Join(s.dir, "stop")
			a := dial(t, s.socket(), true)
			count := a.attach(0, 30, 10, "sh", "-c", counter, stop)
			id := a.attach(0, 30, 6, "sh", "-c", `echo here; read x; echo "$x"; read x; exit 7`)
			a.shows(id, "here")
			word, text := s.ask(build(t, name))
			switch {
			case c.want == "none": // the new server serves, though its stand-in is gone
				if word != wire.WordDone || !strings.Contains(text, "2 sessions kept") || strings.Contains(text, "stand-in") {
					t.Errorf("the server answers %d, %q", word, text)
				}
			case c.want == "":
				if word != wire.WordDone || !strings.Contains(text, "its stand-in does") || !strings.Contains(text, "2 sessions kept") {
					t.Errorf("the server answers %d, %q", word, text)
				}
				if own, err := os.ReadFile("/proc/self/oom_score_adj"); err == nil && s.expends(" stand-in") != strings.TrimSpace(string(own)) {
					t.Errorf("the stand-in that serves is as ready to be ended as %s, and this test as %s", s.expends(" stand-in"), own)
				}
			default:
				if word != wire.WordRefused || !strings.Contains(text, c.want) {
					t.Errorf("the server answers %d, %q; want a refusal of %q", word, text, c.want)
				}
			}
			a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "attached\n"}})
			a.shows(id, "attached")
			b := dial(t, s.socket(), true)
			b.attach(id, 30, 6)
			b.shows(id, "here")
			s.put("stop")
			b.attach(count, 30, 10)
			b.shows(count, "10 30")
			counts(t, b.lines(count))
			want := 7
			if c.want == "" {
				want = -1
			}
			b.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "y\n"}})
			for _, c := range []*client{a, b} {
				if m := c.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Status != want {
					t.Errorf("a program ends %d after it, want %d", m.Status, want)
				}
			}
		})
	}
}

// A file that is no alterm, or none, is refused before anything is held
func TestWhatIsNoAltermIsRefused(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 30, 6, "sh", "-c", "echo here; read x")
	a.shows(id, "here")
	text := filepath.Join(s.dir, "text")
	if err := os.WriteFile(text, []byte("no program"), 0o700); err != nil {
		t.Fatal(err)
	}
	s.refused(filepath.Join(s.dir, "none"), "no such file")
	s.refused("alterm", "no whole path")
	s.refused(text, "exec format error")
	s.refused("/bin/cat", "takes no server's place")
	s.refused("/bin/sh", "takes no server's place")
	if l := a.list(); len(l) != 1 || l[0].Clients != 1 {
		t.Errorf("after them the sessions are %+v", l)
	}
}

// file waits until there is a file named so on the stage, and put makes one
func (s *stage) file(name string) {
	s.t.Helper()
	for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if _, err := os.Stat(filepath.Join(s.dir, name)); err == nil {
			return
		}
	}
	s.t.Fatalf("waited for the file %s", name)
}

func (s *stage) put(name string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.dir, name), nil, 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// expends is how ready the kernel is to end the process of the stage's that args end in,
// where memory runs out: Linux's alone to say, "" elsewhere
func (s *stage) expends(args string) string {
	s.t.Helper()
	all, _ := filepath.Glob("/proc/[0-9]*/cmdline")
	for _, name := range all {
		b, _ := os.ReadFile(name)
		if line := strings.ReplaceAll(string(b), "\x00", " "); strings.Contains(line, s.dir) && strings.HasSuffix(line, args+" ") {
			b, _ = os.ReadFile(filepath.Join(filepath.Dir(name), "oom_score_adj"))
			return strings.TrimSpace(string(b))
		}
	}
	if runtime.GOOS == "linux" {
		s.t.Errorf("no process of alterm's ends in %q", args)
	}
	return ""
}

// While one binary takes the server's place another that asks is refused, a client that
// comes is served once it is there, and no other server takes the socket: as its stand-in
// starts, when nothing is held, and as that loads what is
func TestAHandOverUnderWayTakesNoOther(t *testing.T) {
	t.Parallel()
	for _, at := range []string{"here", "trial"} {
		t.Run(at, func(t *testing.T) {
			t.Parallel()
			s := onStage(t, "faulty", at+"=wait")
			a := dial(t, s.socket(), true)
			id := a.attach(0, 30, 6, "sh", "-c", "echo here; read x")
			a.shows(id, "here")
			self, first, came := build(t, "faulty"), make(chan string, 1), make(chan int, 1)
			go func() {
				_, text := s.ask(self)
				first <- text
			}()
			s.file("at")
			comes := func() { came <- len(s.sessions("alterm")) }
			if at == "here" { // nothing is held yet
				s.refused(self, "another alterm is taking the server's place")
				comes()
			} else {
				go comes()
				if got := s.expends(" stand-in"); got != "1000" && runtime.GOOS == "linux" {
					t.Errorf("the stand-in, as it loads the cores, is as ready to be ended as %s of 1000", got)
				}
			}
			if out, err := s.run("alterm", "-server"); err != nil || out != "" {
				t.Errorf("another server, started meanwhile, says %q, %v", out, err)
			}
			s.put("on")
			if text := <-first; !strings.Contains(text, "1 session kept") {
				t.Fatalf("the one under way is answered %q", text)
			}
			if n := <-came; n != 1 {
				t.Errorf("a client that came meanwhile is told of %d sessions", n)
			}
			b := dial(t, s.socket(), true)
			b.attach(id, 30, 6)
			b.shows(id, "here")
		})
	}
}

// pieces are what a program of the property below writes, any of them after any other
var pieces = []string{"word ", "abcdefghijklmnopqrstuvwxyz ", "漢字 ", "e\u0301 ", "👨\u200d👩 ", "x\ufe0f", "\r\n", "\r\n", "\n\n\n", "\t", "\a", "\x1b7", "\x1b8", "\x1bM",
	"\x1b[?1049h", "\x1b[?1049l", "\x1b[?47h", "\x1b[?47l", "\x1b[2;5r", "\x1b[r", "\x1b[?69h\x1b[3;9s", "\x1b[?69l", "\x1b[?25l", "\x1b[?1000;1006h", "\x1b[?2026h", "\x1b[?2026l",
	"\x1b[31m", "\x1b[1;4:3;58:5:9m", "\x1b[48;2;1;2;3m", "\x1b[m", "\x1b]8;id=a;https://example.org/\x1b\\", "\x1b]8;;file:///x\x1b\\", "\x1b]8;;\x1b\\",
	"\x1b]4;3;#123456\a", "\x1b]104\a", "\x1b]52;c;aGVsbG8=\a", "\x1b]52;p;d29ybGQ=\a", "\x1b[2J", "\x1b[J", "\x1b[K", "\x1b[3J", "\x1b[H", "\x1b[9;30H", "\x1b[2S", "\x1b[3L", "\x1bc"}

// played is what a client has at a round's end: the session as it shows it, and what it
// was answered
type played struct {
	screen  []core.Cell
	extras  []core.Extra
	state   core.State
	list    []wire.Session
	rows    []wire.Rows
	fetched []wire.Fetched
	found   []wire.Found
}

// plays is a round of a client's: the session joined again or not, the program told to
// write its n-th files, at a new size or not, and once that is shown what asks asks for
func (c *client) plays(id uint32, n int, size [2]int, again bool, asks []wire.Message) (p played) {
	c.t.Helper()
	if again { // it joins the session once more, which takes its size as it types
		c.attach(id, size[0], size[1])
		c.until("the first update", func(m wire.Message) bool { u, ok := m.(*wire.Update); return ok && u.Seq == 1 })
	} else if st := c.states[id]; size[0] > 0 && (st.Cols != int32(size[0]) || st.Rows != int32(size[1])) {
		c.send(&wire.Resize{Session: id, Cols: size[0], Rows: size[1]})
		c.until("the new size", func(wire.Message) bool {
			return c.states[id].Cols == int32(size[0]) && c.states[id].Rows == int32(size[1])
		})
	}
	c.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: strconv.Itoa(n) + "\n"}})
	c.until("the round's title", func(wire.Message) bool { return c.states[id].Titles == uint32(n) })
	for _, m := range append(asks, &wire.List{}) {
		if q, ok := m.(*wire.Search); ok {
			q.Lines = c.states[id].Lines
		}
		c.send(m)
	}
	for left := len(asks) + 1; left > 0; left-- {
		c.until("an answer", func(m wire.Message) bool {
			switch m := m.(type) {
			case *wire.Rows:
				p.rows = append(p.rows, wire.Rows{Row: m.Row, Cols: m.Cols, Lines: m.Lines, Wraps: m.Wraps, Planes: m.Planes, Cells: m.Cells, Extras: m.Extras})
			case *wire.Fetched:
				p.fetched = append(p.fetched, *m)
			case *wire.Found:
				p.found = append(p.found, *m)
			case *wire.Sessions:
				p.list = m.List
			default:
				return false
			}
			return true
		})
	}
	p.screen, p.extras, p.state = slices.Clone(c.screens[id]), slices.Clone(c.planes[id]), c.states[id]
	return p
}

// A client that stays across a hand-over, met at any point of its flow, shows what one
// shows that met none, and is answered alike: with a frame half sent or half read, an
// update not acknowledged, history's rows, a fetch or a search asked for
func TestAClientThatStaysShowsWhatOneShowsThatMetNone(t *testing.T) {
	t.Parallel()
	for name, sizes := range map[string][][2]int{"small": {{30, 8}, {44, 12}}, "past a socket's room": {{500, 160}, {420, 190}}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			const rounds, chunks = 20, 6
			seed := uint64(time.Now().UnixNano())
			rng, waits := rand.New(rand.NewPCG(seed, 1)), rand.New(rand.NewPCG(seed, 2))
			moved, still := onStage(t, "alterm", ""), onStage(t, "alterm", "")
			var clients [2]*client
			var id uint32
			for i, s := range []*stage{moved, still} {
				clients[i] = dial(t, s.socket(), true)
				id = clients[i].attach(0, sizes[0][0], sizes[0][1], "sh", "-c",
					`stty -echo -opost; echo ready; while read -r n; do for f in "$0/$n".*; do cat "$f"; sleep 0.002; done; done; exit 5`, s.dir)
				clients[i].shows(id, "ready")
			}
			clients[0].idles = func(n int) int {
				if waits.IntN(6) == 0 {
					time.Sleep(time.Duration(waits.IntN(2000)) * time.Microsecond)
				}
				return waits.IntN(n)
			}
			for n := 1; n <= rounds; n++ {
				for chunk := range chunks {
					var b strings.Builder
					if n == 1 && chunk == 0 && name == "small" {
						b.WriteString(strings.Repeat("\n", 100_000)) // history a search takes some ms over
					}
					for range 1 + rng.IntN(50) {
						b.WriteString(pieces[rng.IntN(len(pieces))])
					}
					if chunk == chunks-1 {
						fmt.Fprintf(&b, "\x1b]2;round %d\a", n)
					}
					for _, s := range []*stage{moved, still} {
						if err := os.WriteFile(filepath.Join(s.dir, fmt.Sprintf("%d.%d", n, chunk)), []byte(b.String()), 0o600); err != nil {
							t.Fatal(err)
						}
					}
				}
				asks := []wire.Message{&wire.Fetch{Session: id, Kind: wire.FetchClusters}, &wire.Fetch{Session: id, Kind: wire.FetchColors},
					&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: uint32(rng.IntN(2))}, &wire.Fetch{Session: id, Kind: wire.FetchLink, N: uint32(rng.IntN(9))},
					&wire.History{Session: id, Row: -rng.IntN(400), N: 1 + rng.IntN(200)}, &wire.History{Session: id, Row: -rng.IntN(40), N: 1 + rng.IntN(20)}}
				size, again := sizes[rng.IntN(len(sizes))], rng.IntN(3) == 0
				plays := func(c *client) played {
					return c.plays(id, n, size, again, append(asks, &wire.Search{Session: id, N: uint32(n), Back: true, From: wire.Spot{Row: size[1]}, Text: "none"}))
				}
				want := plays(clients[1])
				asked, after := make(chan string, 1), time.Duration(rng.IntN(60000))*time.Microsecond
				go func() {
					time.Sleep(after)
					_, text := moved.ask(moved.binary)
					asked <- text
				}()
				got := plays(clients[0])
				if !reflect.DeepEqual(got, want) {
					t.Errorf("seed %d, round %d at %v, a hand-over asked after %v: the client shows the state %+v, want %+v;\nits screen the same: %v, extras %v, list %v, rows %v, what it fetched %v, found %v",
						seed, n, size, after, got.state, want.state, slices.Equal(got.screen, want.screen), slices.Equal(got.extras, want.extras), reflect.DeepEqual(got.list, want.list),
						reflect.DeepEqual(got.rows, want.rows), reflect.DeepEqual(got.fetched, want.fetched), reflect.DeepEqual(got.found, want.found))
				}
				if text := <-asked; !strings.Contains(text, "1 session kept") || t.Failed() {
					t.Fatalf("seed %d, round %d: the server answers %q", seed, n, text)
				}
			}
		})
	}
}

// A client across a hand-over is sent what it is owed and no more: one that has drawn all
// nothing, one that has an update to acknowledge no other until it does, and one that has
// said half its Hello is waited for
func TestAClientThatStaysIsSentNoMoreThanItIsOwed(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	drawn, behind := dial(t, s.socket(), true), dial(t, s.socket(), false)
	id := drawn.attach(0, 30, 6, "sh", "-c", `printf '\033]2;a title\a'; echo here; read x; echo "$x"; read x`)
	drawn.shows(id, "here")
	behind.attach(id, 30, 6)
	sent := behind.update()
	half, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: s.socket(), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer half.Close()
	hello := wire.Append(nil, &wire.Hello{})
	half.Write(hello[:7])
	for drawn.next(200*time.Millisecond) != nil {
	}
	s.replaced("alterm")
	if m := drawn.next(200 * time.Millisecond); m != nil || drawn.eof {
		t.Errorf("a client that has drawn all is sent %#v, or let go of: %v", m, drawn.eof)
	}
	drawn.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "more\n"}})
	drawn.shows(id, "more")
	if m := behind.next(200 * time.Millisecond); m != nil {
		t.Errorf("sent %#v before it acknowledged update %d", m, sent.Seq)
	}
	behind.send(&wire.Ack{Session: id, Seq: sent.Seq})
	if u := behind.update(); u.Seq != sent.Seq+1 || !strings.Contains(behind.text(id), "more") {
		t.Errorf("update %d follows %d, and shows\n%s", u.Seq, sent.Seq, behind.text(id))
	}
	half.Write(append(hello[7:], wire.Append(nil, &wire.List{})...))
	c := &client{t: t, nc: half, screens: map[uint32][]core.Cell{}, planes: map[uint32][]core.Extra{}, states: map[uint32]core.State{}}
	if l := c.until("the sessions", func(m wire.Message) bool { _, ok := m.(*wire.Sessions); return ok }).(*wire.Sessions); len(l.List) != 1 {
		t.Errorf("a client whose Hello came in halves is told of %+v", l.List)
	}
}

// What chance rarely meets of a client's flow, each brought about: a first update that waits
// behind one its client does not read, lines scrolled behind an update not acknowledged, a
// search half way, a program ended whose client may ask for its selection yet, a session
// killed whose program goes on, and one let go of whose end alone is owed
func TestWhatAClientWaitsForComesAcrossAHandOver(t *testing.T) {
	t.Parallel()
	typed := func(id uint32, text string) *wire.Input {
		return &wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: text}}
	}
	for _, c := range []struct {
		name, binary string
		run          func(t *testing.T, s *stage, a, b *client)
	}{
		{"a question for a selection", "alterm", func(t *testing.T, s *stage, a, b *client) {
			a.send(&wire.Watch{Answers: true})
			b.send(&wire.Watch{Answers: true})
			id := a.attach(0, 20, 5, "sh", "-c", `stty raw -echo; printf 'here\033]52;c;?\a'; head -c 16 | tail -c 9 | tr '\007' .; read x`)
			asked := a.until("the question", func(m wire.Message) bool { _, ok := m.(*wire.Asked); return ok }).(*wire.Asked)
			b.attach(id, 20, 5)
			b.shows(id, "here")
			s.replaced("alterm")
			b.send(&wire.Answer{Session: id, N: asked.N, Data: "none"}) // it was not asked
			b.list()
			a.send(&wire.Answer{Session: id, N: asked.N, Data: "hello"})
			a.shows(id, "hereaGVsbG8=.")
			other := a.attach(0, 20, 5, "sh", "-c", `stty raw -echo; printf 'here\033]52;p;?\a'; head -c 8 | tail -c 4 | tr '\007' .; read x`)
			a.until("the question", func(m wire.Message) bool { _, ok := m.(*wire.Asked); return ok })
			b.attach(other, 20, 5)
			b.shows(other, "here")
			s.replaced("alterm")
			a.nc.Close() // its answer is none
			b.shows(other, "here;p;.")
		}},
		{"a first update", "alterm", func(t *testing.T, s *stage, a, b *client) {
			id := b.attach(0, 20, 5, "sh", "-c", "echo joined; read x")
			b.shows(id, "joined")
			a.send(&wire.Attach{Cols: 500, Rows: 200, Argv: []string{"sh", "-c", "read x"}})
			first := make([]byte, 100) // of an update past what a socket holds: nothing more goes until it is read
			if _, err := io.ReadFull(a.nc, first); err != nil {
				t.Fatal(err)
			}
			a.buf = append(a.buf, first...)
			a.send(&wire.Attach{Session: id, Cols: 20, Rows: 5})
			for i := 0; i < 5000 && !slices.ContainsFunc(b.list(), func(s wire.Session) bool { return s.ID == id && s.Clients == 2 }); i++ {
				time.Sleep(time.Millisecond) // until it has joined
			}
			s.replaced("alterm")
			a.shows(id, "joined")
		}},
		{"lines scrolled", "alterm", func(t *testing.T, s *stage, a, b *client) {
			id := a.attach(0, 20, 5, "sh", "-c", "stty -echo; seq 5; read x; seq 6 8; read x")
			a.acks = false
			for u := a.update(); !strings.HasSuffix(a.text(id), "4\n5"); u = a.update() {
				a.send(&wire.Ack{Session: id, Seq: u.Seq})
			}
			sent := a.states[id]
			b.attach(id, 20, 5)
			b.send(typed(id, "\n"))
			b.shows(id, "8")
			s.replaced("alterm")
			for seq := uint32(1); seq < 20 && a.states[id] == sent; seq++ { // whichever is in flight
				a.send(&wire.Ack{Session: id, Seq: seq})
			}
			if a.shows(id, "8"); a.text(id) != b.text(id) {
				t.Errorf("it shows\n%s\nand another client\n%s", a.text(id), b.text(id))
			}
		}},
		{"a search", "alterm", func(t *testing.T, s *stage, a, b *client) {
			lines := filepath.Join(s.dir, "lines") // written by the block: by the line they take emulation a minute
			if err := os.WriteFile(lines, bytes.Repeat([]byte("\n"), 200_000), 0o600); err != nil {
				t.Fatal(err)
			}
			id := a.attach(0, 10, 5, "sh", "-c", `cat "$0"; echo end; read x; while [ ! -e "$1" ]; do echo; done`, lines, filepath.Join(s.dir, "stop"))
			a.shows(id, "end")
			was := a.states[id].Lines
			a.send(typed(id, "\n")) // while its program writes a search rests between its steps
			a.until("the program's lines", func(wire.Message) bool { return a.states[id].Lines > was+100 })
			a.send(&wire.Search{Session: id, N: 7, Back: true, Lines: a.states[id].Lines, From: wire.Spot{Row: 5}, Text: "none"})
			b.send(&wire.Search{Session: id, N: 8, Back: true, Expr: true, Lines: a.states[id].Lines, From: wire.Spot{Row: 5}, Text: "n+one"})
			b.send(&wire.List{}) // and what it asked behind that is answered too
			s.replaced("alterm")
			for c, n := range map[*client]uint32{a: 7, b: 8} {
				listed := c == a
				c.until("its answer", func(m wire.Message) bool {
					if _, ok := m.(*wire.Sessions); ok {
						listed = true
					}
					f, ok := m.(*wire.Found)
					if ok && (f.N != n || f.Found || f.Expr != (n == 8) || f.Why != "") {
						t.Errorf("it is answered %+v", f)
					}
					return ok && listed
				})
			}
			s.put("stop")
		}},
		{"the lines an editor said", "alterm", func(t *testing.T, s *stage, a, b *client) {
			const says = `read x; for n in 1 2 3 4 5; do printf '\033]133;E;%d;0;%s\a' $n $0; done; echo here; read x; printf '\033]133;E;6;0;\a'; read x`
			a.send(&wire.Watch{Lines: true})
			one := a.attach(0, 20, 5, "sh", "-c", says, "one")
			a.update()
			a.send(&wire.Attach{Cols: 500, Rows: 200, Argv: []string{"sh", "-c", "read x"}})
			first := make([]byte, 100) // as above: nothing more goes while this is not read
			if _, err := io.ReadFull(a.nc, first); err != nil {
				t.Fatal(err)
			}
			a.buf = append(a.buf, first...)
			a.send(&wire.Attach{Cols: 20, Rows: 5, Argv: []string{"sh", "-c", says, "two"}}) // whose first update waits too
			two := uint32(0)
			for i := 0; i < 5000 && two == 0; i++ {
				if l := b.list(); len(l) == 3 {
					two = l[2].ID
				}
				time.Sleep(time.Millisecond)
			}
			for _, id := range []uint32{one, two} {
				b.attach(id, 20, 5)
				b.send(typed(id, "\n"))
				b.shows(id, "here")
			}
			s.replaced("alterm")
			got := map[uint32]string{}
			hears := func(id, counted uint32, want string) { // and the update that counts them, by the server there is then
				t.Helper()
				for end := time.Now().Add(10 * time.Second); got[id] != want || a.states[id].Edits != counted || !strings.Contains(a.text(id), "here"); {
					m := a.next(time.Until(end))
					if m == nil {
						t.Fatalf("session %d has told %q and counted %d lines, want %q and %d", id, got[id], a.states[id].Edits, want, counted)
					}
					if m, ok := m.(*wire.Line); ok {
						got[m.Session] += fmt.Sprintf("%d%s ", m.N, m.Text)
					}
				}
			}
			hears(one, 0, "1one 2one 3one 4one 5one ")
			hears(two, 0, "1two 2two 3two 4two 5two ")
			for _, id := range []uint32{one, two} {
				a.send(typed(id, "\n"))
			}
			hears(one, 1, "1one 2one 3one 4one 5one 6 ")
			hears(two, 1, "1two 2two 3two 4two 5two 6 ")
		}},
		{"cells of another width", "alterm", func(t *testing.T, s *stage, a, b *client) {
			lines := filepath.Join(s.dir, "lines")
			if err := os.WriteFile(lines, bytes.Repeat([]byte("\n"), 200_000), 0o600); err != nil {
				t.Fatal(err)
			}
			id := a.attach(0, 10, 5, "sh", "-c", `cat "$0"; echo end; read x; while [ ! -e "$1" ]; do echo; done`, lines, filepath.Join(s.dir, "stop"))
			a.shows(id, "end")
			was := a.states[id].Lines
			a.send(&wire.Resize{Session: id, Cols: 12, Rows: 5})
			a.send(typed(id, "\n")) // while its program writes the look rests between its steps
			a.until("the program's lines", func(wire.Message) bool { return a.states[id].Lines > was+1<<32+100 })
			for n := range 9 { // from the oldest on
				a.send(&wire.Where{Session: id, N: uint32(n), Lines: was, At: wire.Spot{Row: 20_000*n - 190_000}})
			}
			s.replaced("alterm")
			for n := range 9 {
				f := a.until("its answer", func(m wire.Message) bool { _, ok := m.(*wire.Found); return ok }).(*wire.Found)
				if at := int32(uint32(f.Lines)-uint32(was)) + int32(f.First.Row); f.N != uint32(n) || !f.Found || int(at) != 20_000*n-190_000 {
					t.Errorf("of the cell asked for as the %d-th the client is told %+v", n, f)
				}
			}
			s.put("stop")
		}},
		{"an end", "alterm", func(t *testing.T, s *stage, a, b *client) {
			b.attach(0, 20, 5, "sh", "-c", "read x")
			a.acks = false
			id := a.attach(0, 20, 5, "sh", "-c", `read x; printf 'bye\033]52;c;aGVsbG8=\a'; exit 3`)
			u := a.update()
			a.send(typed(id, "\n"))
			for a.states[id].Copies == 0 {
				a.send(&wire.Ack{Session: id, Seq: u.Seq})
				u = a.update()
			}
			for i := 0; i < 5000 && len(b.list()) > 1; i++ {
				time.Sleep(time.Millisecond) // until its program has ended
			}
			s.replaced("alterm")
			got := ""
			a.send(&wire.Ack{Session: id, Seq: u.Seq})
			a.until("its end", func(m wire.Message) bool {
				switch m := m.(type) {
				case *wire.Update:
					if got == "" {
						a.send(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: core.SelClipboard})
					}
					a.send(&wire.Ack{Session: id, Seq: m.Seq})
				case *wire.Fetched:
					got = m.Data
				case *wire.Exited:
					if m.Status != 3 || got != "hello" || strings.TrimSpace(a.text(id)) != "bye" {
						t.Errorf("it ends %d, its selection fetched as %q, showing\n%s", m.Status, got, a.text(id))
					}
					return true
				}
				return false
			})
		}},
		{"a session killed", "alterm", func(t *testing.T, s *stage, a, b *client) {
			b.attach(0, 20, 5, "sh", "-c", "read x")
			s.put("on")
			on := filepath.Join(s.dir, "on") // gone with the test's directory at the latest, and the program then
			id := a.attach(0, 20, 5, "sh", "-c", `trap "" HUP; echo here; while [ -e "$0" ]; do sleep 0.01; done; exit 4`, on)
			a.shows(id, "here")
			b.send(&wire.Kill{Session: id})
			if l := b.list(); len(l) != 1 {
				t.Fatalf("with one killed the sessions are %+v", l)
			}
			for hop := range 2 {
				if said := s.replaced("alterm"); !strings.Contains(said, "1 session kept") {
					t.Errorf("hand-over %d: %q", hop, said)
				}
			}
			a.send(&wire.Resize{Session: id, Cols: 30, Rows: 5})
			a.send(typed(id, "nobody reads it\n"))
			if a.list(); a.text(id) != "here" {
				t.Errorf("its client shows\n%s", a.text(id))
			}
			os.Remove(on)
			if m := a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Session != id || m.Status != 4 {
				t.Errorf("session %d ends %d, want session %d and 4", m.Session, m.Status, id)
			}
		}},
		{"a selection of a session that ended", "alterm", func(t *testing.T, s *stage, a, b *client) {
			b.attach(0, 20, 5, "sh", "-c", "read x")
			b.send(&wire.Watch{})
			id := a.attach(0, 20, 5, "sh", "-c", `read x; printf '\033]52;c;aGVsbG8=\a'`)
			a.send(typed(id, "\n"))
			b.until("a tree that tells of it", func(m wire.Message) bool {
				tr, ok := m.(*wire.Tree)
				return ok && slices.ContainsFunc(tr.Panes, func(p wire.Pane) bool { return p.ID == id && p.Copies == 1 })
			})
			s.replaced("alterm")
			b.send(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: core.SelClipboard})
			b.until("the selection", func(m wire.Message) bool {
				if e, ok := m.(*wire.Error); ok {
					t.Fatal(e.Text)
				}
				f, ok := m.(*wire.Fetched)
				return ok && f.Data == "hello"
			})
		}},
		{"an end alone", "hasty", func(t *testing.T, s *stage, a, b *client) {
			id := a.attach(0, 20, 5, "sh", "-c", `echo here; while [ ! -e "$0" ]; do sleep 0.01; done; echo unseen; exit 6`, filepath.Join(s.dir, "stop"))
			a.shows(id, "here")
			a.send(&wire.Attach{Cols: 500, Rows: 200, Argv: []string{"sh", "-c", "read x"}})
			first := make([]byte, 100) // as above: its end does not go while this is not read
			if _, err := io.ReadFull(a.nc, first); err != nil {
				t.Fatal(err)
			}
			a.buf = append(a.buf, first...)
			s.put("stop")
			for i := 0; i < 5000 && len(b.list()) > 1; i++ {
				time.Sleep(time.Millisecond) // until its program has ended
			}
			time.Sleep(300 * time.Millisecond) // past hasty's grace
			s.replaced("hasty")
			m := a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited)
			if m.Session != id || m.Status != 6 || a.text(id) != "here" {
				t.Errorf("session %d ends %d, want session %d and 6; it shows\n%s", m.Session, m.Status, id, a.text(id))
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := onStage(t, c.binary, "")
			c.run(t, s, dial(t, s.socket(), true), dial(t, s.socket(), true))
		})
	}
}

// The tree is handed on with the sessions, numbers and names, focus and fill, and what it
// tells of each: clients that stay are told nothing of that, and of the next change alone, and
// a tab's sizes are its last typist's still. An alterm of other messages has it too; one of
// before there was a tree has the sessions, each in a tab of its own once this one is back.
func TestTheTreeIsHandedOn(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a, b := dial(t, s.socket(), true), dial(t, s.socket(), true)
	for _, c := range []*client{a, b} {
		c.send(&wire.Watch{})
	}
	at := func(c *client, n uint32, p wire.Place) uint32 {
		c.send(&wire.Attach{Cols: 40, Rows: 5, N: n, Dir: "/usr", Argv: []string{"sh", "-c", "echo here; read x; echo again; read x"}, Place: p})
		id := c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
		c.shows(id, "here")
		return id
	}
	at(a, 1, wire.Place{Name: "a"})
	at(a, 2, wire.Place{Side: wire.SideRight, To: 1})
	at(a, 3, wire.Place{Side: wire.SideAbove, To: 2})
	at(b, 1, wire.Place{Name: "b"})
	at(a, 4, wire.Place{Name: "a"})
	a.send(&wire.Change{Do: wire.TabName, ID: 1, N: 5, Place: wire.Place{Name: "tab"}})
	a.send(&wire.Change{Do: wire.SplitShare, ID: 1, N: 6, Shares: []uint16{1 << 14, 3 << 14}})
	a.send(&wire.Change{Do: wire.PaneFill, ID: 2, N: 7, Place: wire.Place{At: 1}})
	b.attach(1, 30, 6)
	b.attach(2, 29, 6)
	b.send(&wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventPaste, Text: "x\n"}})
	b.shows(1, "again")
	held := func(c *client) string {
		for c.next(300*time.Millisecond) != nil {
		}
		return fmt.Sprintf("%v; %d last\n%+v", grown(&c.tree), c.tree.Last, c.tree.Panes)
	}
	const tabs = "a: 1'=(16:1|48:(3/<<2>>)) 3*=<5>; b: 2*=<4>; 1 last\n"
	want, other := held(a), held(b)
	for end := time.Now().Add(10 * time.Second); !strings.HasPrefix(want, tabs) || strings.Count(want, "Program:sh Title: Dir:/usr") != 5 || other != want; want, other = held(a), held(b) {
		if time.Now().After(end) {
			t.Fatalf("one client holds\n%s\nand the other\n%s", want, other)
		}
	}
	for hop, name := range []string{"x", "tab"} {
		s.replaced("alterm")
		if m, n := a.next(300*time.Millisecond), b.next(300*time.Millisecond); m != nil || n != nil {
			t.Errorf("hand-over %d: a client is sent %#v, and another %#v", hop, m, n)
		}
		b.send(&wire.Change{Do: wire.TabName, ID: 1, N: uint32(8 + hop), Place: wire.Place{Name: name}})
		for i, c := range []*client{a, b} {
			m, ok := c.next(10 * time.Second).(*wire.Tree)
			if !ok || len(m.Tabs) != 1 || m.Tabs[0].Name != name || len(m.Groups)+len(m.Panes) > 0 || m.N != []uint32{7, uint32(8 + hop)}[i] {
				t.Errorf("hand-over %d: client %d is told of a change by %+v", hop, i, m)
			}
		}
	}
	a.send(&wire.Resize{Session: 2, Cols: 50, Rows: 9})
	a.list()
	b.send(&wire.Detach{Session: 2})
	b.attach(2, 28, 6)
	if l := b.list(); l[0].Cols != 30 || l[1].Cols != 28 {
		t.Errorf("the sessions are %+v, where the other client typed last", l)
	}
	for _, name := range []string{"wire", "alterm"} {
		s.replaced(name) // which lets go of the clients
	}
	c := dial(t, s.socket(), true)
	c.send(&wire.Watch{})
	c.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	if held(c) != want {
		t.Errorf("handed to another version and back the tree is\n%s\nand was\n%s", held(c), want)
	}
	if id := at(c, 1, wire.Place{Side: wire.SideLeft, To: 4}); id != 6 || !strings.Contains(held(c), "b: 2*=(<6>|4)") {
		t.Errorf("session %d comes next, in\n%s", id, held(c))
	}
	s.replaced("before")
	if got := s.sessions("before"); len(got) != 6 {
		t.Errorf("an alterm that has no tree has the sessions %v", got)
	}
	s.replaced("alterm")
	d := dial(t, s.socket(), true)
	d.send(&wire.Watch{})
	d.until("what is told of all", func(wire.Message) bool {
		return strings.Count(held(d), "Program:sh Title: Dir:/usr") == 6
	})
	if got := held(d); !strings.HasPrefix(got, "main: 1=<1> 2=<2> 3=<3> 4=<4> 5'=<5> 6*=<6>; 0 last\n") {
		t.Errorf("handed on by one that has no tree the sessions are\n%s", got)
	}
}

// Pins are handed on, and told to a client that asks for them, by a server that did not know of them too. An alterm of before
// takes the server's place while there is none, and with one it is refused, the server going on
func TestThePinsAreHandedOn(t *testing.T) {
	t.Parallel()
	s := onStage(t, "unpinned", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 30, 6, "sh", "-c", "echo here; read x")
	a.shows(id, "here")
	pins := func(what string, want ...uint32) {
		t.Helper()
		a.send(&wire.Watch{Pins: true})
		m := a.until("the tree", func(m wire.Message) bool { m2, ok := m.(*wire.Tree); return ok && len(m2.Panes) > 0 }).(*wire.Tree)
		if want != nil {
			want = append(want, make([]uint32, wire.MaxPins-len(want))...)
		}
		if !reflect.DeepEqual(m.Pins, want) {
			t.Errorf("%s: the pins are %v, want %v", what, m.Pins, want)
		}
	}
	pins("of a server of before")
	s.replaced("alterm")
	pins("of this one behind it", 0)
	s.replaced("unpinned")
	pins("of that again")
	s.replaced("alterm")
	pins("of this one behind it once more", 0)
	b := dial(t, s.socket(), true)
	b.send(&wire.Watch{Pins: true})
	b.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
	a.send(&wire.Change{Do: wire.PanePin, ID: id, N: 9, Place: wire.Place{At: 2}})
	if m := a.until("the pin", func(m wire.Message) bool { m2, ok := m.(*wire.Tree); return ok && m2.N == 9 }).(*wire.Tree); m.Pins[1] != id || len(m.Panes) > 0 {
		t.Errorf("a pin is told by %+v", m)
	}
	b.until("another's pin", func(m wire.Message) bool { m2, ok := m.(*wire.Tree); return ok && m2.Pins[1] == id })
	s.refused(build(t, "unpinned"), "listed in form 6, and this alterm reads 1 to 5")
	pins("once that is refused", 0, id)
	s.replaced("alterm")
	pins("handed on", 0, id)
}

// What no message tells of a session is handed on too: its program as it was started, and
// where; and of a client what it is owed of the tree, and the tabs that take its sizes. A list
// whose panes are not its sessions is refused.
func TestASessionIsHandedOnAsItWasStarted(t *testing.T) {
	start, programs := fakes(2)
	s := newServer(config.Config{History: 10}, nil, nil)
	s.start = start
	for _, a := range []*wire.Attach{{Cols: 9, Rows: 3, Dir: "/usr", Argv: []string{"/bin/vim", "a b", ""}}, {Cols: 9, Rows: 3}} {
		ss, err := s.open(a, nil)
		if err != nil {
			t.Fatal(err)
		}
		f := <-programs
		f.state = pty.State{Terminal: 9, Pid: 9}
		ss.wrote = true // since it was looked at
		ss.said, ss.group = said{"/far", "far.lan", 3}, 3
	}
	k, err := newChest()
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	l := &list{Version: listVersion, Clients: []joined{{Watches: true, Told: 1, Did: 5, Said: 4, Group: 1, Typed: []uint32{2}}, {Whole: true}}}
	if err := s.save(l, k); err != nil {
		t.Fatal(err)
	}
	read := func() *list {
		l, err := parseList(l.bytes())
		if err != nil {
			t.Fatal(err)
		}
		return l
	}
	from := read()
	made, err := rebuild(config.Default(), from, k)
	if err != nil {
		t.Fatal(err)
	}
	c, other := from.Clients[0].c, from.Clients[1].c
	told, _ := c.tree(nil)
	kind, payload, _, _ := wire.Next(told)
	m, _ := wire.Parse(kind, payload)
	if told, ok := m.(*wire.Tree); !ok || !c.moved.Load() || told.N != 5 || len(told.Tabs) != 1 || len(told.Panes) != 2 || c.group != 1 || made.tree.Groups[0].Tabs[1].typist != c ||
		made.tree.Groups[0].Tabs[0].typist != nil || !other.whole || other.moved.Load() {
		t.Errorf("a client is told %+v, and shows group %d of %v", m, c.group, &made.tree)
	}
	home, _ := os.UserHomeDir()
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	one, two := made.sessions[1], made.sessions[2]
	if !slices.Equal(one.argv, []string{"/bin/vim", "a b", ""}) || one.dir != "/usr" || !slices.Equal(two.argv, []string{shell}) || two.dir != home {
		t.Errorf("handed on they are %q in %q, and %q in %q", one.argv, one.dir, two.argv, two.dir)
	}
	if one.pane != (wire.Pane{ID: 1, Wrote: true, Program: "vim", Dir: "/far", Host: "far.lan", Command: wire.Command{Status: -1}}) || !one.wrote || one.said != s.sessions[1].said || one.group != 3 || one.local != "/usr" || made.tree.String() != s.tree.String() || made.tree.Rev != s.tree.Rev {
		t.Errorf("the tree has them as %+v in %v", one.pane, &made.tree)
	}
	l.Sessions[1].Program = pty.State{Terminal: -1, Ended: true}
	l.Tree.Groups[0].Tabs = l.Tree.Groups[0].Tabs[:1]
	l.Tree.Groups[0].Shown, l.Tree.Groups[0].Before = 1, 0
	if made, err = rebuild(config.Default(), read(), k); err != nil || made.past[2] == nil {
		t.Fatalf("with one ended there are the sessions %v and %v, %v", made.sessions, made.past, err)
	}
	if made.part(made.past[2]); len(made.past) > 0 {
		t.Error("one that ended and set no selection is kept")
	}
	for what, does := range map[string]func(l *list){
		"a pane of no session": func(l *list) { l.Tree.Groups[0].Tabs[0].Parts[0].ID, l.Tree.Groups[0].Tabs[0].Focus = 7, 7 },
		"a session of no pane": func(l *list) { l.Tree.Groups = nil },
		"a focus on none":      func(l *list) { l.Tree.Groups[0].Tabs[0].Focus = 2 },
	} {
		l := read()
		does(l)
		if _, err := rebuild(config.Default(), l, k); err == nil {
			t.Errorf("a list with %s is taken", what)
		}
	}
}

// A client whose connection the new server cannot have is told why, behind what was still
// to go to it, and holds no place in a session
func TestAClientThatCannotBeTakenIsToldWhy(t *testing.T) {
	k, err := newChest()
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	parts, err := k.save(vt.New(10, 3, 0), listVersion)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(shortDir(t), "s"), Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	r, w, err := os.Pipe() // no socket: no connection is made of it, as of none with no descriptor left
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	own := func(c syscall.Conn) int {
		fd, err := unix.Dup(descriptor(c))
		if err != nil {
			t.Fatal(err)
		}
		return fd
	}
	l := &list{Socket: own(ln), Lock: own(r), Sessions: []listed{{ID: 1, Program: pty.State{Terminal: -1, Ended: true}, Core: parts}},
		Clients: []joined{{Socket: own(w), Hello: true, Kept: wire.Append(nil, &wire.Title{Session: 1, Text: "kept"}),
			Views: []seen{{Session: 1, Cols: 10, Rows: 3, Dirty: []uint64{7}, Typist: true}}}}}
	w.Close()
	s, err := rebuild(config.Default(), l, k)
	if err == nil {
		err = s.adopt(l)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer s.lock.Close()
	defer s.ln.Close()
	told, _ := io.ReadAll(r)
	kind, payload, told, _ := wire.Next(told)
	if m, err := wire.Parse(kind, payload); err != nil || !reflect.DeepEqual(m, &wire.Title{Session: 1, Text: "kept"}) {
		t.Errorf("it is sent %#v first, %v", m, err)
	}
	kind, payload, told, _ = wire.Next(told)
	if m, err := wire.Parse(kind, payload); err != nil || !strings.Contains(m.(*wire.Error).Text, "its sessions kept, and could not take this client") || len(told) > 0 {
		t.Errorf("it is told %#v, %v, and %d bytes behind", m, err, len(told))
	}
	if ss := l.Sessions[0].ss; len(s.conns) != 0 || len(ss.views) != 0 || ss.typist.Load() != nil {
		t.Errorf("%d clients are left, and %d places in its session", len(s.conns), len(ss.views))
	}
}

// A program that ends as the server is replaced, whenever in that, is told of as ever: its
// last words, the selection it set last, which its client asks for as alterm's does, and
// its status
func TestAProgramThatEndsAcrossAHandOverIsToldOfWhole(t *testing.T) {
	t.Parallel()
	const each, hops = 12, 8
	s := onStage(t, "alterm", "")
	kept := dial(t, s.socket(), true)
	kept.attach(0, 20, 5, "sh", "-c", "read x")
	for hop := range hops {
		a := dial(t, s.socket(), true)
		type end struct {
			text   string
			status int
		}
		ends, asks := map[uint32]*end{}, map[uint32]bool{}
		a.drawn = func(u *wire.Update) {
			if u.State.Copies == 1 && !asks[u.Session] {
				asks[u.Session] = true
				a.send(&wire.Fetch{Session: u.Session, Kind: wire.FetchSelection, N: core.SelClipboard})
			}
		}
		answers := map[uint32]string{}
		for i := range each {
			text := fmt.Sprintf("last words of %d", i)
			set := base64.StdEncoding.EncodeToString([]byte(text))
			id := a.attach(0, 30, 4, "sh", "-c", fmt.Sprintf(`until [ -e "$0" ]; do sleep 0.01; done; sleep 0.0%d; printf '%s\033]52;c;%s\a'; exit %d`,
				i*4/each, text, set, 10+i), filepath.Join(s.dir, fmt.Sprint("go", hop)))
			ends[id] = &end{text, 10 + i}
		}
		asked := make(chan string, 1)
		s.put(fmt.Sprint("go", hop))
		go func() {
			time.Sleep(time.Duration(hop*4) * time.Millisecond)
			_, text := s.ask(s.binary)
			asked <- text
		}()
		for left := each; left > 0; {
			a.until("a message", func(m wire.Message) bool {
				switch m := m.(type) {
				case *wire.Fetched:
					answers[m.Session] = m.Data
				case *wire.Exited:
					if e := ends[m.Session]; m.Status != e.status || a.text(m.Session) != e.text || answers[m.Session] != e.text {
						t.Errorf("hop %d: session %d ended %d, showing %q, its selection %q; want %+v", hop, m.Session, m.Status, a.text(m.Session), answers[m.Session], *e)
					}
					left--
				case *wire.Error:
					t.Errorf("hop %d: %s", hop, m.Text)
				}
				return true
			})
		}
		if text := <-asked; !strings.Contains(text, "kept") {
			t.Fatalf("hop %d: the server answers %q", hop, text)
		}
		a.nc.Close()
	}
}

// What many put in a chest at once is there, each whole
func TestAChestHoldsWhatManyPutThere(t *testing.T) {
	k, err := newChest()
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	var all sync.WaitGroup
	for g := range 8 {
		all.Go(func() {
			for i := range 40 {
				b := bytes.Repeat([]byte{byte(8*i + g)}, 50000+777*i)
				at, err := k.write(b)
				defer func() { // once all are there
					got := make([]byte, len(b))
					if _, rerr := k.ReadAt(got, at); err != nil || rerr != nil || !bytes.Equal(got, b) {
						t.Errorf("what was put at %d is not there: %v, %v", at, err, rerr)
					}
				}()
			}
		})
	}
	all.Wait()
}

// every sets each field below v to a value of its own
func every(v reflect.Value, n *int) {
	switch *n++; {
	case v.Kind() == reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		every(v.Elem(), n)
	case v.Kind() == reflect.Struct:
		for f, field := range v.Fields() {
			if f.IsExported() {
				every(field, n)
			}
		}
	case v.Kind() == reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 2, 2))
		every(v.Index(0), n)
		every(v.Index(1), n)
	case v.Kind() == reflect.Array:
		for i := range v.Len() {
			every(v.Index(i), n)
		}
	case v.Kind() == reflect.Bool:
		v.SetBool(true)
	case v.Kind() == reflect.String:
		v.SetString(strconv.Itoa(*n))
	case v.CanInt():
		v.SetInt(-int64(*n))
	default:
		v.SetUint(uint64(*n))
	}
}

// Every field of a list is read as it was written, and one that is not whole, or holds what
// would be lost, is refused. The list kept of each version is read, or refused where it is of
// before listLeast: that a release takes none of the last one's is then a decision.
func TestAListOfEachVersionIsReadOrRefused(t *testing.T) {
	full := &list{}
	every(reflect.ValueOf(full).Elem(), new(int))
	full.Version = listVersion
	for i := range full.Sessions { // which end with the hand-over, or are never told but as asked
		full.Sessions[i].Pane.Synced, full.Sessions[i].Pane.Reads, full.Sessions[i].Pane.NoEcho = false, false, false
	}
	for i := range full.Clients { // or goes as the message it was
		full.Clients[i].Search.Expr = false
	}
	b := full.bytes()
	if l, err := parseList(b); err != nil || !reflect.DeepEqual(l, full) {
		t.Errorf("a list of every field is read, %v, as\n%+v\nand was\n%+v", err, l, full)
	}
	for n := range b {
		if l, err := parseList(b[:n]); err == nil {
			t.Errorf("%d bytes of its %d are read as %+v", n, len(b), l)
		}
		for _, x := range []byte{1, 0x80, 0xff} {
			altered := slices.Clone(b)
			altered[n] ^= x
			if l, err := parseList(altered); err == nil && !bytes.Equal(l.bytes(), altered) {
				t.Errorf("with byte %d %#x it is read as another, %+v", n, altered[n], l)
			}
		}
	}
	if l, err := parseList(append(b, 0)); err == nil {
		t.Errorf("a byte past its end it is read as %+v", l)
	}
	for version := 1; version <= listVersion; version++ {
		name := fmt.Sprintf("testdata/list%d", version)
		kept, err := os.ReadFile(name)
		if err != nil && *keep && version == listVersion {
			kept, err = b, os.WriteFile(name, b, 0o644)
		}
		if err != nil {
			t.Fatalf("no list of version %d is kept: %v", version, err)
		}
		switch l, err := parseList(kept); {
		case (err == nil) != (version >= listLeast):
			t.Errorf("the list of version %d is read, %v, as %+v", version, err, l)
		case version == listVersion && !bytes.Equal(l.bytes(), kept):
			t.Errorf("the list of version %d is another now: a change of what is listed makes the next version", version)
		}
	}
}

// shown is an alterm that shows a session in a terminal of the test's
type shown struct {
	t    *testing.T
	p    *pty.PTY
	mu   sync.Mutex
	core core.Core
}

// showsIn has the binary named so attach to session id
func (s *stage) showsIn(t *testing.T, name string, id uint32) *shown {
	t.Helper()
	argv := []string{"env", "-u", "TMUX"}
	for _, v := range []string{"XDG_RUNTIME_DIR=", "XDG_STATE_HOME=", "HOME="} {
		i := slices.IndexFunc(s.env, func(is string) bool { return strings.HasPrefix(is, v) && strings.Contains(is, s.dir) })
		argv = append(argv, s.env[i])
	}
	p, err := pty.Start(append(argv, build(t, name), "-nested", "attach", strconv.Itoa(int(id))), "/", 60, 12)
	if err != nil {
		t.Fatal(err)
	}
	o := &shown{t: t, p: p, core: vt.New(60, 12, 100)}
	t.Cleanup(func() { p.Close() })
	go func() {
		for b := make([]byte, 1<<16); ; {
			n, err := p.Read(b)
			if err != nil {
				return
			}
			o.mu.Lock()
			o.core.Feed(b[:n])
			answers := o.core.Replies(nil)
			o.mu.Unlock()
			p.Write(answers)
		}
	}()
	return o
}

// shows waits until the terminal has each text, and none of those not
func (o *shown) shows(texts []string, not ...string) {
	o.t.Helper()
	screen := ""
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		o.mu.Lock()
		cells := make([]core.Cell, 60*12)
		o.core.Rows(cells, 0, 12)
		o.mu.Unlock()
		screen = ""
		for y := range 12 {
			screen += row(cells[y*60:(y+1)*60]) + "\n"
		}
		in := func(text string) bool { return strings.Contains(screen, text) }
		if !slices.ContainsFunc(texts, func(text string) bool { return !in(text) }) && !slices.ContainsFunc(not, in) {
			return
		}
	}
	o.t.Fatalf("it never shows %q and none of %q, but\n%s", texts, not, screen)
}

// A title goes with its program across a hand-over too: one of a program that ended stays gone, and one of a program
// that goes on ends with it
func TestATitleGoesWithItsProgramAcrossAReplacement(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	a := dial(t, s.socket(), true)
	id := a.attach(0, 60, 11, "sh", "-i") // whose own prompt sets no title
	title := "none told"
	is := func(what, want string) {
		t.Helper()
		if title == want {
			return
		}
		a.until(what, func(m wire.Message) bool {
			if m, ok := m.(*wire.Title); ok {
				title = m.Text
			}
			return title == want
		})
	}
	types := func(text string) {
		a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: text}})
		a.send(key(id, terminal.KeyEnter, 0))
	}
	far := func(name string) {
		types(`sh -c 'printf "\033]0;` + name + `\007in"; read x'`)
		is("the title of "+name, name)
	}
	far("one")
	types("")
	is("the shell's again", "")
	s.replaced("alterm")
	types("echo replaced")
	a.shows(id, "\nreplaced")
	far("two")
	s.replaced("alterm")
	types("")
	is("the shell's again, with another server", "")
	a.send(&wire.Look{Session: id})
	if f := a.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts); f.Title != "" {
		t.Errorf("its facts have the title %q", f.Title)
	}
}

// An alterm v0.44.0 as it was released never meets a message that it would refuse for bytes left over, nor
// does this one of it, though the two speak one version of the messages: it shows a session of this server's
// that reads with no echo, searches it and goes on, as this one does at a server of its; what a client asks by an
// expression that server looks for as it stands, and says so by what it does not say. Neither closes on the other,
// and a session with concealed text goes to that server and comes back
func TestAnAltermOfBeforeAndThisOneTellEachOther(t *testing.T) {
	const program = `echo here one; stty -echo; read x; stty echo; echo "[$x]"; i=0; while [ $i -lt 40 ]; do echo "line $i"; i=$((i + 1)); done; printf '\033]133;A\a$ '; read y; printf '<%s> \033[8mveiled\033[m.\n' "$y"; read z; echo "($z)"; read z`
	for _, c := range []struct{ server, client string }{{"alterm", of0440}, {of0440, "alterm"}, {"alterm", "alterm"}} {
		t.Run(c.client+" at a server "+c.server, func(t *testing.T) {
			t.Parallel()
			s := onStageWith(t, c.server, "", "") // the two spell their settings otherwise
			is := c.server == "alterm"
			a := dial(t, s.socket(), true)
			a.send(&wire.Watch{Reports: true, Answers: true, Hellos: true, Lines: true})
			id := a.attach(0, 60, 11, "sh", "-c", program)
			a.shows(id, "here one")
			facts := func() *wire.Facts {
				a.send(&wire.Look{Session: id})
				return a.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts)
			}
			within(t, "the echo is not off", func() bool { return facts().NoEcho == is })
			for is && a.states[id].Modes&wire.ModeNoEcho == 0 {
				a.update()
			}
			o := s.showsIn(t, c.client, id)
			o.shows([]string{"here one"})
			if out, err := s.run(c.client, "facts", "-pane", strconv.Itoa(int(id))); err != nil || !strings.Contains(out, "program") {
				t.Errorf("its facts are %q, %v", out, err)
			}
			o.p.Write([]byte("hidden\r"))
			o.shows([]string{"line 39", "$"}, "here one")
			a.shows(id, "$")
			if facts().NoEcho {
				t.Error("it is told of with no echo still")
			}
			for a.states[id].Modes&wire.ModeNoEcho != 0 { // a frame behind what it showed since, at the latest
				a.update()
			}
			o.p.Write([]byte(map[bool]string{true: "\x02", false: "`"}[c.client == of0440] + "[?here one\r")) // its prefix, the mode, and the search back there
			o.shows([]string{"here one", "[hidden]"}, "line 39")
			for n, q := range []wire.Search{{Back: true, Text: "line 1"}, {Back: true, Expr: true, Text: "^line 1$"}, {Expr: true, Text: `\[hid+en\]$`}, {Back: true, Expr: true, Text: "a(b"}, {Text: "none"}} {
				q.Session, q.N, q.Lines, q.From = id, uint32(n+1), a.states[id].Lines, wire.Spot{Row: -99, X: -1}
				if q.Back {
					q.From = wire.Spot{Row: 10, X: 60}
				}
				f := a.found(&q)
				at := int(int64(f.Lines)) + f.First.Row // 0 is the program's first line, and 2 on its lines by their number
				if want := map[int]int{0: 21, 1: 3, 2: 1}[n]; f.Expr != (is && q.Expr) || (f.Why != "") != (is && n == 3) || f.Cut ||
					(is || !q.Expr) && (f.Found != (n < 3) || f.Found && at != want) || !is && q.Expr && f.Found {
					t.Errorf("%+v is answered %+v", q, f)
				}
			}
			a.send(&wire.Mark{Session: id, N: 9, Kind: core.MarkPrompt, Back: true, Lines: a.states[id].Lines, From: wire.Spot{Row: 10, X: 60}})
			if f := a.until("a mark", isFound).(*wire.Found); !f.Found || f.Expr || f.Cut || f.Why != "" {
				t.Errorf("the prompt's mark is found as %+v", f)
			}
			o.p.Write([]byte("q")) // out of the mode, and it types on
			o.shows([]string{"line 39", "$"}, "here one")
			o.p.Write([]byte("typed\r"))
			veiled := map[bool]string{true: "<typed>       .", false: "<typed> veiled."}
			o.shows([]string{veiled[is && c.client == "alterm"]})
			if out, err := s.run(c.client, "ls"); err != nil || !strings.Contains(out, "main") {
				t.Errorf("it lists %q, %v", out, err)
			}
			a.shows(id, "<typed>")
			if is && c.client == "alterm" { // that one takes what is concealed, shows it, and hands it back as it was
				s.replaced(of0440)
				o.p.Write([]byte("on\r"))
				o.shows([]string{"(on)"})
				n := s.showsIn(t, of0440, id)
				n.shows([]string{"(on)", veiled[false]})
				n.p.Close()
				s.replaced("alterm")
				s.showsIn(t, "alterm", id).shows([]string{"(on)", veiled[true]})
			}
			if a.list(); a.eof {
				t.Error("the server let the client go")
			}
		})
	}
}
