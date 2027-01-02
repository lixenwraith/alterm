package main

import (
	"bytes"
	"cmp"
	"flag"
	"fmt"
	"io"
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
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/config/configtest"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// TestMain is the command where a client starts it as the server, as the client of the
// shell's test does, or a test runs it whole
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-test.") {
		main()
		os.Exit(0)
	}
	if flag.Parse(); os.Getenv(beside) != "" {
		os.Exit(m.Run())
	}
	os.Exit(sideBySide(m))
}

// beside is set for a process that runs one test beside the others
const beside = "ALTERM_TEST_BESIDE"

// sideBySide runs each test in a process of its own, as many at once as -parallel has: most wait for programs, and have
// the settings, the socket and the terminal that a process has one of. One alone, a benchmark and what is measured of a
// run are run here.
func sideBySide(m *testing.M) int {
	is := func(name string) string { return flag.Lookup("test." + name).Value.String() }
	for _, of := range []string{"list", "bench", "fuzz", "coverprofile", "cpuprofile", "memprofile", "blockprofile", "mutexprofile", "trace"} {
		if is(of) != "" {
			return m.Run()
		}
	}
	top, rest, _ := strings.Cut(is("run"), "/")
	out, err := exec.Command(os.Args[0], "-test.list="+cmp.Or(top, ".")).Output()
	names := regexp.MustCompile(`(?m)^(Test|Example|Fuzz)\S*$`).FindAllString(string(out), -1)
	if err != nil || len(names) < 2 {
		return m.Run()
	}
	log := is("testlogfile") // what go test goes by to run them again: the files and the variables that a test asked for
	var args []string
	flag.Visit(func(f *flag.Flag) {
		if f.Name != "test.run" && f.Name != "test.testlogfile" {
			args = append(args, "-"+f.Name+"="+f.Value.String())
		}
	})
	os.Setenv(beside, "1")
	most, err := strconv.Atoi(is("parallel"))
	if err != nil {
		panic(err)
	}
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	status, logs := 0, []byte("# test log\n")
	var all sync.WaitGroup
	var mu sync.Mutex
	room := make(chan bool, most)
	for _, name := range names {
		room <- true
		all.Go(func() {
			defer func() { <-room }()
			run := "^" + name + "$"
			if rest != "" {
				run += "/" + rest
			}
			own := append(slices.Clone(args), "-test.run="+run)
			if log != "" {
				own = append(own, "-test.testlogfile="+log+"."+name)
			}
			out, err := exec.Command(os.Args[0], own...).CombinedOutput()
			mu.Lock()
			defer mu.Unlock()
			said, _ := os.ReadFile(log + "." + name)
			_, said, _ = bytes.Cut(said, []byte("\n"))
			logs = append(append(logs, "chdir "+dir+"\n"...), said...) // each from where it began
			if os.Stdout.Write(bytes.TrimSuffix(out, []byte("PASS\n"))); err != nil {
				fmt.Printf("%s in a process of its own: %v\n", name, err)
				status = 1
			}
		})
	}
	all.Wait()
	if log != "" {
		os.WriteFile(log, logs, 0o600)
	}
	if status == 0 {
		fmt.Println("PASS")
	}
	return status
}

// The front end is the one asked for, where the build and the start have it;
// unasked, a build that has both nests from a terminal and opens the window
// from a desktop, and a desktop's build opens the window either way
func TestTheFrontEndFollowsTheAskTheBuildAndTheStart(t *testing.T) {
	const auto, window, nested = config.FrontendAuto, config.FrontendWindow, config.FrontendNested
	for _, c := range []struct {
		name                                         string
		asked, set                                   config.Frontend
		hasWindow, byDefault, onTerminal, hasDisplay bool
		want                                         config.Frontend
		refused                                      bool
	}{
		{"both, from a terminal", auto, auto, true, false, true, true, nested, false},
		{"both, from a desktop", auto, auto, true, false, false, true, window, false},
		{"both, from neither", auto, auto, true, false, false, false, 0, true},
		{"the desktop's, from a terminal", auto, auto, true, true, true, true, window, false},
		{"the desktop's, asked to nest", nested, auto, true, true, true, true, nested, false},
		{"nested alone, from a terminal", auto, auto, false, false, true, true, nested, false},
		{"nested alone, from a desktop", auto, auto, false, false, false, true, 0, true},
		{"nested alone, asked for the window", window, auto, false, false, true, true, 0, true},
		{"both, asked for the window from a terminal", window, auto, true, false, true, true, window, false},
		{"both, asked to nest from a desktop", nested, auto, true, false, false, true, 0, true},
		{"both, set to the window, from a terminal", auto, window, true, false, true, true, window, false},
		{"both, set to the window, from a text console", auto, window, true, false, true, false, nested, false},
		{"both, asked for the window from a text console", window, window, true, false, true, false, window, false},
		{"nested alone, set to the window, from a text console", auto, window, false, false, true, false, nested, false},
		{"nested alone, set to the window, from a terminal", auto, window, false, false, true, true, nested, false},
		{"both, set to the window, from neither", auto, window, true, false, false, false, window, false},
		{"both, set to nest, asked for the window", window, nested, true, false, true, true, window, false},
		{"the desktop's, from a text console", auto, auto, true, true, true, false, nested, false},
	} {
		got, err := choose(c.asked, c.set, c.hasWindow, c.byDefault, c.onTerminal, c.hasDisplay)
		if got != c.want || (err != nil) != c.refused {
			t.Errorf("%s: front end %d, %v; want %d, refused %v", c.name, got, err, c.want, c.refused)
		}
	}
}

// A build with no window says so behind its version, where a window that is to become it looks for that
func TestTheVersionSaysThatThereIsNoWindow(t *testing.T) {
	defer func(open func(config.Config, *client.Again) (terminal.Terminal, error)) { openWindow = open }(openWindow)
	openWindow = nil
	without := spoken()
	openWindow = func(config.Config, *client.Again) (terminal.Terminal, error) { return nil, nil }
	if with := spoken(); without != with+client.Windowless || with != core.Spoken(core.Build) {
		t.Errorf("without a window it is %q, and with one %q", without, with)
	}
}

// The arguments after the flags name a command and what it asks of the server,
// or are refused
func TestTheArgumentsNameACommand(t *testing.T) {
	for _, c := range []struct {
		args []string
		verb string
		ask  client.Ask
	}{
		{nil, "", client.Ask{}},
		{[]string{"attach", "12"}, "attach", client.Ask{Session: 12}},
		{[]string{"attach", "dev 2"}, "attach", client.Ask{Group: "dev 2"}},
		{[]string{"new"}, "new", client.Ask{New: true}},
		{[]string{"new", "-group", "dev"}, "new", client.Ask{New: true, Group: "dev"}},
		{[]string{"new", "--group", "dev", "vim", "-group"}, "new", client.Ask{New: true, Group: "dev", Argv: []string{"vim", "-group"}}},
		{[]string{"new", "vim", "-u", "NONE"}, "new", client.Ask{New: true, Argv: []string{"vim", "-u", "NONE"}}},
		{[]string{"ls"}, "ls", client.Ask{}},
		{[]string{"kill", "3"}, "kill", client.Ask{Session: 3}},
		{[]string{"kill", "dev"}, "kill", client.Ask{Group: "dev"}},
		{[]string{"update"}, "update", client.Ask{}}, {[]string{"update", "server"}, "update", client.Ask{}}, {[]string{"update", "client"}, "update", client.Ask{}},
	} {
		if v, ask, err := parse(c.args); err != nil || v.name != c.verb || !reflect.DeepEqual(ask, c.ask) {
			t.Errorf("%q: %q, %+v, %v; want %q, %+v", c.args, v.name, ask, err, c.verb, c.ask)
		}
	}
	for _, args := range [][]string{{"attach"}, {"attach", ""}, {"attach", "0"}, {"kill", "4294967296"}, {"kill", "1", "2"}, {"new", "-group"}, {"new", "-group", "a\n"}, {"ls", "-l"}, {"run"}, {"update", "all"}, {"update", ""}, {"update", "server", "client"}, {"replace"}} {
		if v, _, err := parse(args); err == nil {
			t.Errorf("%q: read as %q", args, v.name)
		}
	}
}

// ls prints each group, its tabs by their places, and their sessions by the numbers attach and
// kill take, with what the server tells of each; a server that is not there is said not to be
func TestLsPrintsTheTree(t *testing.T) {
	cfg := own(t, "exit", "")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		out, _ := exec.Command(self, append([]string{"-config", cfg.File}, args...)...).CombinedOutput()
		return strings.TrimSpace(string(out))
	}
	if got := run("ls"); !strings.HasPrefix(got, "alterm: not running (no server at ") {
		t.Errorf("with no server ls says %q", got)
	}
	if got := run("-server"); got != "" {
		t.Fatalf("the server says %q", got)
	}
	conn, err := net.Dial("unix", config.Socket())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	go io.Copy(io.Discard, conn)
	dir := t.TempDir() + "/a\x1b]b"
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	starts := func(script, dir string, p wire.Place) *wire.Attach {
		return &wire.Attach{Cols: 40, Rows: 9, Dir: dir, Argv: []string{"sh", "-c", script}, Place: p}
	}
	var ask []byte
	for _, m := range []wire.Message{&wire.Hello{},
		starts(`printf '\033]2;a title\a'; read x`, "/", wire.Place{Name: "one"}),
		starts(`printf '\033]133;C\a'; read x`, "/usr", wire.Place{Side: wire.SideRight, To: 1}),
		&wire.Change{Do: wire.PaneFill, ID: 2, Place: wire.Place{At: 1}},
		starts(`printf '\033]133;C\a'; sleep 0.3; printf '\033]133;D;2\a'; read x`, dir, wire.Place{Name: "one"}),
		&wire.Change{Do: wire.TabName, ID: 2, Place: wire.Place{Name: "logs"}},
		starts(`sleep 0.3; printf 'x\a'; read x`, "/", wire.Place{Name: "two"}), &wire.Detach{Session: 4},
	} {
		ask = wire.Append(ask, m)
	}
	if _, err := conn.Write(ask); err != nil {
		t.Fatal(err)
	}
	want := `one
  1
    1: sh in /, 40x9, 1 attached: a title
    2: sh in /usr, 40x9, 1 attached, runs since 00:00:00, focused, filling its tab
  2 logs, shown
    3: sh in ` + filepath.Dir(dir) + `/a?]b, 40x9, 1 attached, exit 2 after 300ms at 00:00:00
two
  1, shown
    4: sh in /, 40x9, 0 attached, output unseen, its bell rang`
	got := ""
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		got = regexp.MustCompile(` \d\d:\d\d:\d\d`).ReplaceAllString(run("ls"), " 00:00:00")
		if got = regexp.MustCompile(` after \d[\d.]*m?s`).ReplaceAllString(got, " after 300ms"); got == want { // a busy server reads late
			break
		}
	}
	if got != want {
		t.Errorf("ls prints\n%s\nwant\n%s", got, want)
	}
	for _, c := range []struct{ of, says, left string }{{"three", "alterm: no group three", "one two"}, {"9", "alterm: no session 9", "one two"}, {"4", "", "one"}, {"one", "", ""}} {
		says, left := run("kill", c.of), ""
		for _, l := range strings.Split(run("ls"), "\n") {
			if l != "" && !strings.HasPrefix(l, " ") {
				left = strings.TrimSpace(left + " " + l)
			}
		}
		if says != c.says || left != c.left {
			t.Errorf("kill %s says %q and leaves the groups %q, want %q and %q", c.of, says, left, c.says, c.left)
		}
	}
}

// own is settings of the test's own, whose server listens in a directory of its own, where
// FreeBSD's guards run from too, and whose shell is script, with text's keys beside; the
// sessions a test leaves are ended with it
func own(t *testing.T, script, text string) config.Config {
	t.Helper()
	dir, err := os.MkdirTemp("", "alt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("TMPDIR", dir)
	shell, settings := filepath.Join(dir, "shell"), filepath.Join(dir, "alterm.toml")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(configtest.Over(fmt.Sprintf("session.shell = %q\n%s", shell, text))), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, l := range sessions(cfg) {
			if id, err := strconv.ParseUint(l[:strings.IndexByte(l, ':')], 10, 32); err == nil {
				client.Kill(cfg, client.Ask{Session: uint32(id)})
			}
		}
	})
	return cfg
}

// sessions is the lines ls has of the server's sessions
func sessions(cfg config.Config) (of []string) {
	lines, _ := client.List(cfg)
	for _, l := range lines {
		if l, ok := strings.CutPrefix(l, "    "); ok {
			of = append(of, l)
		}
	}
	return of
}

// outer is the terminal alterm is nested in: what it is written is fed to a
// core, whose screen a test reads, and what a test types is read from it
type outer struct {
	mu   sync.Mutex
	core *vt.VT
	keys chan []byte
	wake chan struct{}
}

func (o *outer) Init() error                     { return nil }
func (o *outer) Fini()                           {}
func (o *outer) Size() (int, int)                { return 80, 24 }
func (o *outer) SetResizeHandler(func(int, int)) {}

func (o *outer) Write(p []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.core.Feed(p)
	return nil
}

func (o *outer) Read(wait time.Duration) ([]byte, error) {
	var passed <-chan time.Time
	if wait >= 0 {
		passed = time.After(wait)
	}
	select {
	case p := <-o.keys:
		return p, nil
	case <-o.wake:
	case <-passed:
	}
	return nil, nil
}

func (o *outer) Wake() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// nest runs a client nested in a terminal of the test's own
func nest(cfg config.Config, ask client.Ask) (*outer, <-chan error) {
	return nestIn(cfg, ask, terminal.ColorModeTrueColor)
}

// nestIn is nest in a terminal of so many colors
func nestIn(cfg config.Config, ask client.Ask, colors terminal.ColorMode) (*outer, <-chan error) {
	o, ended := &outer{core: vt.New(80, 24, 0), keys: make(chan []byte, 8), wake: make(chan struct{}, 1)}, make(chan error, 1)
	go func() {
		ended <- client.Run(func() (terminal.Terminal, error) {
			return terminal.NewWithBackend(o, colors), nil
		}, cfg, ask)
	}()
	return o, ended
}

// await waits until the terminal is as is has it, what it is awaited for
func (o *outer) await(t *testing.T, what string, is func(*vt.VT) bool) {
	t.Helper()
	for range 1000 {
		o.mu.Lock()
		ok := is(o.core)
		o.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the terminal never had %s, and shows\n%v", what, o.shown())
}

// shows waits until the screen shows text
func (o *outer) shows(t *testing.T, text string) {
	t.Helper()
	cells := make([]core.Cell, 80*24)
	o.await(t, strconv.Quote(text), func(c *vt.VT) bool {
		c.Rows(cells, 0, 24)
		var b strings.Builder
		for _, c := range cells {
			b.WriteRune(max(c.Rune, ' '))
		}
		return strings.Contains(b.String(), text)
	})
}

// settings is run with a file alterm refuses for its older form, writes it anew and says so, with what it did not take
// along by its line, and with -n the same with nothing written
func TestSettingsMendsAFileThatIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.WriteFile(path, []byte("history = 5 # mine\n[bindings]\nsplit_right = \"|\"\nold = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	says := func(args ...string) string {
		out, _ := exec.Command(os.Args[0], append([]string{"-config", path}, args...)...).CombinedOutput()
		return string(out)
	}
	const refused = `line 1: unknown key "history": alterm settings writes it as session.history`
	if got := says("ls"); !strings.Contains(got, refused) {
		t.Errorf("the file is refused with %q", got)
	}
	would := says("settings", "-n")
	if got := says("ls"); !strings.Contains(got, refused) {
		t.Errorf("-n wrote the file: %q", got)
	}
	did := says("settings")
	if want := path + ": written anew, as alterm has its settings since v0.50.0, with the values it had; as it was it is " + path + ".old\n" +
		"  line 4: bindings.old not taken along, which alterm has no setting for\n"; did != want || did != would {
		t.Errorf("settings says\n%s\nand -n\n%s\nwant\n%s", did, would, want)
	}
	if is, err := os.ReadFile(path); err != nil || !strings.Contains(string(is), "\nhistory = 5 ") || !strings.Contains(string(is), "\nsplit_right = \"prefix |\" ") {
		t.Errorf("the file is %v\n%s", err, is)
	}
	if got := says("settings"); got != path+": it has every key\n" {
		t.Errorf("at once again it says %q", got)
	}
}

// The server a client starts, which runs in `/`, reads the settings file named from the
// directory alterm was started in
func TestTheServerReadsAFileNamedFromWhereAltermStarted(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	whole := own(t, "echo the shell of the settings\nexec sleep 60\n", "").File
	t.Chdir(filepath.Dir(whole))
	cfg, err := config.Load(filepath.Base(whole))
	if err != nil {
		t.Fatal(err)
	}
	o, ended := nest(cfg, client.Ask{New: true})
	o.shows(t, "the shell of the settings")
	o.keys <- []byte("\x02d")
	if err := <-ended; err != nil {
		t.Errorf("the client ended with %v", err)
	}
}

// A shell runs end to end: the client, nested in a terminal, starts the
// server, which runs the shell its settings file names; what is typed reaches
// the shell, and what it writes the terminal, its cursor's shape, title, bell,
// copy and colors too, as a selection made there; its end ends both, the terminal's
// own shape given back
func TestAShellRunsEndToEnd(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	cfg := own(t, "echo the shell of the settings\nexec /bin/sh\n", "pointer.nested = \"alterm\"\n")
	o, ended := nest(cfg, client.Ask{New: true})
	o.shows(t, "the shell of the settings")
	o.keys <- []byte("echo end to $((1+1))\r")
	o.shows(t, "end to 2")
	o.keys <- []byte("printf '\\033[6 q\\033]2;its title\\007\\007'\r")
	o.await(t, "a bar, a title and a bell", func(c *vt.VT) bool {
		st := c.State()
		return st.Cursor == uint8(terminal.CursorBar) && string(c.Title(nil)) == "its title" && st.Bells == 1
	})
	o.keys <- []byte("\x1b[<0;1;1M\x1b[<32;9;1M\x1b[<0;9;1m")
	o.await(t, "a copy of the cells selected", func(c *vt.VT) bool {
		text, _ := c.Clipboard(nil, core.SelPrimary)
		return string(text) == "the shell"
	})
	o.keys <- []byte("printf '\\033]52;c;aGk=\\007'\r")
	o.await(t, "a program's copy", func(c *vt.VT) bool {
		text, _ := c.Clipboard(nil, core.SelClipboard)
		return string(text) == "hi"
	})
	o.shows(t, "1 its title+")
	o.keys <- []byte("printf '\\033]11;#102030\\007'\r")
	o.await(t, "a program's background", func(c *vt.VT) bool {
		cell := make([]core.Cell, 80)
		c.Rows(cell, 0, 1)
		return cell[79].Bg == color.RGB{R: 0x10, G: 0x20, B: 0x30} && cell[79].Attrs&terminal.AttrBgColor == 0
	})
	o.keys <- []byte("exit\r")
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("the client ended with %v as its shell did", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the client went on past its shell's end")
	}
	if shape := o.core.State().Cursor; shape != 0 {
		t.Errorf("the client left the terminal the cursor's shape %d", shape)
	}
	for range 500 {
		conn, err := net.Dial("unix", config.Socket())
		if err != nil {
			return
		}
		conn.Close()
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the server went on past its last session")
}

// With strip = "tabs" a program has every row of the terminal while its session is the one tab,
// and is told one row less as another comes and that row again as it goes, and nothing as
// alterm has something to say
func TestAProgramIsToldItsSizeAsTabsComeAndGo(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	cfg := own(t, "stty -echo\ntrap 'stty size' WINCH\nstty size\nwhile :; do sleep 9 & wait; kill $!; done\n", "[strip]\nrow = \"tabs\"\nhidden = { mark = \"\" }\n")
	o, ended := nest(cfg, client.Ask{New: true})
	has := func(what, strip string, sizes ...string) { // each size the program shown was told, and the last row
		t.Helper()
		rows := make([]string, 24)
		copy(rows, sizes)
		rows[23] = strip
		cells, got := make([]core.Cell, 80*24), []string(nil)
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && !slices.Equal(got, rows); time.Sleep(5 * time.Millisecond) {
			o.mu.Lock()
			o.core.Rows(cells, 0, 24)
			o.mu.Unlock()
			got = got[:0]
			for row := range slices.Chunk(cells, 80) {
				var b strings.Builder
				for _, c := range row {
					b.WriteRune(max(c.Rune, ' '))
				}
				got = append(got, strings.TrimRight(b.String(), " "))
			}
		}
		if !slices.Equal(got, rows) {
			t.Fatalf("%s: the terminal shows %q, want %q", what, got, rows)
		}
	}
	keys := func(keys string) { o.keys <- []byte(keys) }
	lit := func(left, right string) string { return left + strings.Repeat(" ", 80-len(left)-1-len(right)) + right }
	has("one tab", "", "24 80")
	keys("\x02")
	has("the prefix pressed", lit(" 1", "ctrl_b"), "24 80")
	keys("[")
	has("the mode", lit(" 1", "select 2/24"), "24 80")
	keys("?abc")
	has("a text typed", lit(" search older lines: abc", "select 2/24"), "24 80")
	keys("\x1b")
	has("that left", lit(" 1", "select 2/24"), "24 80")
	keys("q")
	has("nothing said", "", "24 80")
	keys("\x02c")
	has("another tab", " 1-  2", "23 80")
	keys("\x02p")
	has("the first beside it, told as it is shown", " 1  2-", "24 80", "23 80")
	keys("\x02n\x02x")
	has("the first alone", "", "24 80", "23 80", "24 80")
	keys("\x02d")
	if err := <-ended; err != nil {
		t.Errorf("the client ended with %v", err)
	}
}

// shown is what a terminal shows and was given
type shown struct {
	cells       []core.Cell
	extras      []core.Extra
	x, y        int32
	modes       core.Mode
	shape       uint8
	title       string
	copied, own string
}

func (o *outer) shown() shown {
	o.mu.Lock()
	defer o.mu.Unlock()
	st := o.core.State()
	s := shown{cells: make([]core.Cell, 80*24), extras: make([]core.Extra, 80*24), x: st.CursorX, y: st.CursorY,
		modes: st.Modes &^ core.ModeSynchronized, shape: st.Cursor, title: string(o.core.Title(nil))}
	o.core.Rows(s.cells, 0, 24)
	o.core.Extras(s.extras, 0, 24)
	// A frame's blanks are erased or written as what it draws over asks, and its links
	// numbered as they come: neither shows
	for i := range s.cells {
		c := &s.cells[i]
		if c.Rune&^' ' == 0 && c.Attrs&(terminal.AttrUnderline|terminal.AttrReverse|terminal.AttrStrikethrough) == 0 {
			c.Rune, c.Fg, c.Attrs = 0, color.RGB{}, c.Attrs&terminal.AttrBgColor
		}
		s.extras[i].Link = min(s.extras[i].Link, 1)
	}
	a, _ := o.core.Clipboard(nil, core.SelClipboard)
	b, _ := o.core.Clipboard(nil, core.SelPrimary)
	s.copied, s.own = string(a), string(b)
	return s
}

func (s shown) String() string {
	var b strings.Builder
	for y := range 24 {
		for _, c := range s.cells[y*80 : (y+1)*80] {
			b.WriteRune(max(c.Rune, ' '))
		}
		b.WriteByte('\n')
	}
	return fmt.Sprintf("%scursor %d, %d, shape %d, modes %b, title %q, copies %q and %q", b.String(), s.x, s.y, s.shape, s.modes, s.title, s.copied, s.own)
}

// A client whose server is replaced shows what any other does, whatever it is in the
// middle of: a view scrolled back, a selection held by keys or by a button, a search and
// its match, another session's tab and two panes of one, a program that writes and one that ends
func TestAClientWhoseServerIsReplacedShowsWhatAnyOtherDoes(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	const lines = `i=0; while [ $i -lt 90 ]; do i=$((i+1)); printf 'line %d of \033[3%dmsome\033[m words\n' $i $((i%8)); done; `
	const script = "stty -echo\n" + lines + "echo ready\n" + `while read -r x; do case $x in
more) ` + lines + `echo more of them;;
link) printf '\033]8;;https://example.org/\033\\a link\033]8;;\033\\ \033[4:3;58:5:9mcurly\033[m\n';;
*) exit 3;; esac; done`
	steps := []struct{ name, keys, text string }{ // each changes what is shown, at last to hold the text
		{"started", "", "ready"}, {"a page back", "\x02\x1b[5~", ""}, {"a page more", "\x1b[5~", ""}, {"a line forth", "\x1b[B", ""},
		{"the mode", "\x02[", ""}, {"up in it", "kkk", ""}, {"a selection by keys", "v", ""}, {"it grown", "kkww", ""}, {"it copied", "y", ""},
		{"a search", "\x02?line 4 \r", ""}, {"the match before", "n", ""}, {"a selection from it", "vj", ""}, {"back live", "q\x02\x1b[F", "ready"},
		{"a program that writes", "more\r", "more of them"}, {"a link", "link\r", "curly"},
		{"the pointer pressed and dragged", "\x1b[<0;6;3M\x1b[<32;20;7M", ""}, {"and dragged on", "\x1b[<32;30;5M", ""},
		{"and let go", "\x1b[<0;30;5m", ""}, {"the wheel", "\x1b[<64;5;5M\x1b[<64;5;5M", ""},
		{"another session", "\x02c", "ready"}, {"a pane beside it", "\x02|", "│"}, {"a page back in that", "\x02\x1b[5~", ""}, {"the other pane", "\x02o", ""},
		{"a program that writes there", "more\r", "more of them"}, {"which ended", "end\r", ""}, {"and the other", "end\r", ""},
		{"a session once more", "\x02c", "ready"}, {"the first again", "\x02n", ""}, {"its program ended", "end\r", "ready"},
	}
	var want []shown
	run := func(t *testing.T, moves bool) {
		cfg := own(t, script, "pointer.nested = \"alterm\"\n[keys.pane]\nsplit_right = \"prefix |\"\nfocus_right = \"prefix o\"\n[keys.view]\nsearch_back = \"prefix ?\"\nline_down = \"prefix down\"\n")
		o, ended := nest(cfg, client.Ask{New: true})
		last := o.shown()
		o.shows(t, "ready") // from here on there is a server to update
		for i, s := range steps {
			replaced := make(chan error, 1)
			if after := time.Duration(rand.IntN(12000)) * time.Microsecond; moves {
				go func() {
					time.Sleep(after)
					_, err := client.UpdateServer(cfg)
					replaced <- err
				}()
			}
			select {
			case err := <-ended:
				t.Fatalf("before %s the client ended with %v, showing\n%v", s.name, err, o.shown())
			case o.keys <- []byte(s.keys):
			}
			if !moves { // what it comes to rest on
				o.shows(t, s.text)
				before := last
				for end, still := time.Now().Add(10*time.Second), 0; still < 10 || reflect.DeepEqual(last, before); still++ {
					time.Sleep(10 * time.Millisecond)
					if now := o.shown(); !reflect.DeepEqual(now, last) {
						last, still = now, 0
					} else if time.Now().After(end) {
						t.Fatalf("%s changes nothing it shows:\n%v", s.name, last)
					}
				}
				want = append(want, last)
				continue
			}
			if err := <-replaced; err != nil {
				t.Fatalf("%s: the server is not replaced: %v", s.name, err)
			}
			for end, still := time.Now().Add(10*time.Second), 0; still < 20; still++ { // what it is to show, and goes on showing
				if time.Sleep(time.Millisecond); reflect.DeepEqual(o.shown(), want[i]) {
					continue
				}
				if still = 0; time.Now().After(end) {
					t.Fatalf("%s: across a hand-over it shows\n%v\nand else\n%v", s.name, o.shown(), want[i])
				}
			}
		}
		select {
		case o.keys <- []byte("end\r"):
		case <-time.After(time.Second):
		}
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("the client ended with %v", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the client goes on past its last session, and shows\n%v", o.shown())
		}
	}
	t.Run("left alone", func(t *testing.T) { run(t, false) })
	for n := range 3 {
		if !t.Failed() {
			t.Run(fmt.Sprint("replaced at every step, ", n), func(t *testing.T) { run(t, true) })
		}
	}
}
