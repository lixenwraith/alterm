//go:build linux || freebsd

package server

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

var keep = flag.Bool("keep", false, "keep a list in listVersion under testdata, where none is yet")

// The binaries of the hand-over's tests, each alterm's own but for lines of it another:
// one whose saved form is of the next version, one whose messages are, one that fails
// where ALTERM_FAULT, which the server is started with, says, and that with short bounds
var variants = map[string]map[string][2]string{
	"alterm": {},
	"form":   {"core/core.go": {"	Form      = 1\n	FormLeast = 1\n", "	Form      = 2\n	FormLeast = 2\n"}},
	"wire":   {"wire/wire.go": {"const Version = 6\n", "const Version = 7\n"}},
	"faulty": {"server/handover.go": {}},
	"hasty":  {"server/handover.go": {}},
}

// faults are the lines of handover.go a fault comes before: its name, how it fails
var faults = [][2]string{
	{"here", "	if err = st.say(wire.WordHere, strconv.Itoa(wire.Version)); err == nil {\n"},
	{"trial", "	l, err := k.readList()\n	if err == nil {\n"},
	{"serving", "	if err = st.say(wire.WordServing, \"\"); err == nil {\n"},
	{"rebuild", "	s, err := rebuild(cfg, l, k)\n	if err != nil {\n		return err\n	}\n	st, err := newLine(l.StandIn)\n"},
	{"standing", "	if _, err = st.hear(wire.WordServing, bound); err == nil {\n"},
}

const failing = `
// fail does at a point what ALTERM_FAULT, point=what, says: kill, hang, refuse, or wait,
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
	if err != nil {
		t.Fatalf("building %s: %v", name, err)
	}
	return path
}

// compile builds the variant named so into dir, its lines put in by an overlay
func compile(dir, name string) error {
	root, err := filepath.Abs("..")
	if err != nil {
		return err
	}
	replace := map[string]string{}
	for file, lines := range variants[name] {
		b, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			return err
		}
		src := string(b)
		edit := func(old, new string) {
			if n := strings.Count(src, old); n != 1 {
				err = fmt.Errorf("%s has %d of the lines %q", file, n, old)
			}
			src = strings.Replace(src, old, new, 1)
		}
		if lines[0] != "" {
			edit(lines[0], lines[1])
		} else {
			for _, f := range faults {
				edit(f[1], "	fail(\""+f[0]+"\")\n"+f[1])
			}
			src += failing
		}
		if name == "hasty" {
			edit("	hereWait  = 5 * time.Second\n", "	hereWait  = 2 * time.Second\n")
			edit("	loadWait  = 10 * time.Second\n", "	loadWait  = time.Second\n")
		}
		if err != nil {
			return err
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
	cmd := exec.Command("go", "build", "-tags", "alterm_nogui", "-overlay", over, "-o", filepath.Join(dir, name), "./cmd/alterm")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w\n%s", err, out)
	}
	return nil
}

// stage is a server of one of those binaries, on a socket in a directory of its own
type stage struct {
	t   testing.TB
	dir string
	env []string
}

// onStage starts the server named so, which keeps lines enough for a test to read whole
func onStage(t testing.TB, name, fault string) *stage {
	t.Helper()
	s := &stage{t: t, dir: shortDir(t)}
	s.env = append(os.Environ(), "XDG_RUNTIME_DIR="+s.dir, "SHELL=/bin/sh", "ALTERM_FAULT="+fault)
	settings := filepath.Join(s.dir, "alterm.toml")
	if err := os.WriteFile(settings, []byte("history = 1000000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := s.run(name, "-server", "-config", settings); err != nil {
		t.Fatalf("the server %s: %v: %s", name, err, out)
	}
	t.Cleanup(func() { // the server ends with its last session
		for _, id := range s.sessions("alterm", "wire") {
			s.run(id[1], "kill", id[0])
		}
	})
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
		for line := range strings.Lines(out) {
			id, _, _ := strings.Cut(line, ":")
			all = append(all, [2]string{id, name})
		}
		return all
	}
	return nil
}

func (s *stage) socket() string { return filepath.Join(s.dir, "alterm", "server.sock") }

// replaced has the server become the binary named so, and returns what that says
func (s *stage) replaced(name string) string {
	s.t.Helper()
	out, err := s.run(name, "replace")
	if err != nil {
		s.t.Fatalf("replacing the server by %s: %v: %s", name, err, out)
	}
	return out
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
	nc.Write(wire.AppendWord(nil, wire.WordReplace, path))
	b, _ := io.ReadAll(nc)
	for {
		kind, payload, rest, err := wire.Next(b)
		if err != nil || kind == 0 {
			return 0, fmt.Sprintf("no answer, %v", err)
		}
		if kind == wire.TypeReplace {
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
	for row := -int(st.History); row < int(st.Rows); {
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

const counter = `i=0; while [ ! -e "$0" ]; do i=$((i+1)); echo $i; done; echo end; stty size; read x`

// A server replaced loses nothing of its sessions: each number a program counts is read
// once and in order, each byte typed reaches its program once, no signal does, the
// terminal has its size, an alternate screen is left for the main one behind it, and a
// program's last words and its status are told as ever
func TestAServerReplacedLosesNothing(t *testing.T) {
	t.Parallel()
	s := onStage(t, "alterm", "")
	stop, typed := filepath.Join(s.dir, "stop"), filepath.Join(s.dir, "typed")
	a := dial(t, s.socket(), true)
	var counted []uint32
	for range 6 {
		counted = append(counted, a.attach(0, 30, 10, "sh", "-c", counter, stop))
	}
	quiet := a.attach(0, 40, 6, "sh", "-c", `for s in HUP INT QUIT TERM WINCH CONT TSTP TTIN TTOU USR1 USR2 PIPE ALRM; do trap "echo got $s" $s; done; echo armed; read x; echo "read $x"; read x`)
	a.shows(quiet, "armed")
	echo := a.attach(0, 80, 24, "sh", "-c", "stty raw -echo; echo ready; exec cat >"+typed)
	a.shows(echo, "ready")
	full := a.attach(0, 40, 6, "sh", "-c", `echo main; printf '\033[?1049h\033[2;3Halternate'; read x; printf '\033[?1049l'; echo back; stty size; read x`)
	a.shows(full, "alternate")
	last := a.attach(0, 20, 5, "sh", "-c", "read x; i=0; while [ $i -lt 2000 ]; do i=$((i+1)); echo $i; done; echo last words; exit 7")
	n := 0
	for hop := range 3 { // each time by another file, and back
		k := s.types(echo, n)
		time.Sleep(20 * time.Millisecond)
		said := s.replaced("alterm")
		if !strings.Contains(said, "10 sessions kept") {
			t.Errorf("hand-over %d: %q", hop, said)
		}
		n = k.ended(false)
	}
	k := s.types(echo, n)
	time.Sleep(20 * time.Millisecond)
	n = k.ended(true)

	b := dial(t, s.socket(), true)
	b.attach(last, 20, 5)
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
	var got []byte
	want := ""
	for i := range n {
		want += strconv.Itoa(i+1) + "\n"
	}
	for end := time.Now().Add(10 * time.Second); len(got) < len(want) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		got, _ = os.ReadFile(typed)
	}
	if want = strings.ReplaceAll(want, "\n", "\r"); string(got) != want {
		i := 0
		for i < len(got) && i < len(want) && got[i] == want[i] {
			i++
		}
		t.Errorf("%d numbers typed are %d bytes, read as %d, apart from byte %d on: %q", n, len(want), len(got), i, got[i:min(i+40, len(got))])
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

	s.replaced("wire")
	if _, err := s.run("alterm", "ls"); err == nil {
		t.Error("a client of other messages is taken by the new server")
	}
	if got := s.sessions("wire"); len(got) != 1 || got[0][0] != strconv.Itoa(int(id)) {
		t.Errorf("the new server has the sessions %v, want %d alone", got, id)
	}
	if out, err := s.run("alterm", "ls"); err == nil || !strings.Contains(out, "another version of alterm") {
		t.Errorf("a client older than the server says %q, %v", out, err)
	}
	s.replaced("alterm")
	if out, err := s.run("wire", "ls"); err == nil || !strings.Contains(out, "`alterm replace`") {
		t.Errorf("a client newer than the server says %q, %v; want the command to give", out, err)
	}
	b := dial(t, s.socket(), true)
	b.attach(id, 30, 6)
	b.shows(id, "still")
}

// Whatever becomes of the new binary, no session is lost: refused, killed or silent before
// the server is it, the server goes on, its clients told nothing; and after, its stand-in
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
				a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "attached\n"}})
				a.shows(id, "attached") // told nothing, and served on
			}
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
			b.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: "x\ny\n"}})
			if m := b.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok }).(*wire.Exited); m.Status != want {
				t.Errorf("a program ends %d after it, want %d", m.Status, want)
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

// A list of sessions of another version is refused, and one that has what this alterm
// would lose; the one kept of each version there was, by -keep the day that was new and
// never since, is read as it was written
func TestAListOfEachVersionIsReadOrRefused(t *testing.T) {
	for version := 1; version <= listVersion; version++ {
		name := fmt.Sprintf("testdata/list%d.json", version)
		b, err := os.ReadFile(name)
		if err != nil && *keep && version == listVersion {
			b, _ = json.MarshalIndent(&list{Version: listVersion, Held: 1 << 50, Last: 9, Socket: 3, Lock: 4, Asker: 11, StandIn: 12, Pid: 4711, Rest: []int{99},
				Sessions: []listed{{ID: 2, Program: pty.State{Terminal: 7, Pid: 101}, Input: []byte("typed\x00\xff"), Core: []int64{16, 1 << 33}},
					{ID: 9, Program: pty.State{Terminal: 8, Pid: 102, Status: 143, Ended: true, Foreign: true}}}}, "", "\t")
			b = append(b, '\n')
			err = os.WriteFile(name, b, 0o644)
		}
		if err != nil {
			t.Fatalf("no list of version %d is kept: %v", version, err)
		}
		l, err := parseList(b)
		if version < listLeast {
			if err == nil {
				t.Errorf("a list of version %d is taken: %+v", version, l)
			}
			continue
		}
		if err != nil {
			t.Errorf("the list of version %d: %v", version, err)
			continue
		}
		if again, _ := json.MarshalIndent(l, "", "\t"); !bytes.Equal(append(again, '\n'), b) {
			t.Errorf("the list of version %d is read as\n%s", version, again)
		}
	}
	for _, b := range []string{"", "{}", `{"Version":1000}`, `{"Version":1,"Sessions":[{"ID":1,"Nested":true}]}`} {
		if l, err := parseList([]byte(b)); err == nil {
			t.Errorf("%s is read as %+v", b, l)
		}
	}
}
