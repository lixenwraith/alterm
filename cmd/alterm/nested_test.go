//go:build linux || freebsd

package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/pty"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// tty is a pseudo-terminal a shell runs a test's script on, its far end an outer that
// answers what it is asked, as a terminal does
type tty struct {
	*outer
	t     *testing.T
	pty   *pty.PTY
	sends chan []byte // its answers and the keys typed at it, in their order
}

// onTTY runs script on a terminal of its own, where alterm is the command whole, nested, with
// the settings of cfg's file
func onTTY(t *testing.T, cfg config.Config, script string) *tty {
	t.Helper()
	return onSlowTTY(t, cfg, 0, script)
}

// onSlowTTY is onTTY on a terminal that is late with each answer, one after another, and with
// the keys typed at it, which go behind the answers to all that it shows by then
func onSlowTTY(t *testing.T, cfg config.Config, late time.Duration, script string) *tty {
	t.Helper()
	script = strings.ReplaceAll(script, "alterm", `"$0" -nested -config "$1"`)
	p, err := pty.Start([]string{"/bin/sh", "-c", script, os.Args[0], cfg.File}, "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	o := &tty{&outer{core: vt.New(80, 24, 1000)}, t, p, make(chan []byte, 1024)}
	go func() {
		for b := make([]byte, 1<<16); ; {
			n, err := p.Read(b)
			if err != nil {
				return
			}
			o.mu.Lock()
			for i := range n { // a byte at a time, to have each answer apart from the next
				o.core.Feed(b[i : i+1])
				if answer := o.core.Replies(nil); len(answer) > 0 {
					o.sends <- answer
				}
			}
			o.mu.Unlock()
		}
	}()
	go func() {
		for {
			select {
			case b := <-o.sends:
				time.Sleep(late)
				p.Write(b)
			case <-t.Context().Done():
				return
			}
		}
	}()
	t.Cleanup(func() { p.Close() })
	return o
}

func (o *tty) types(keys string) { o.sends <- []byte(keys) }

// Settings that ask for a window have alterm be nested in a terminal where there is no display to open one on, as on a text
// console, and where the one named is not there; but a flag that asks for one says why there is none
func TestAWindowOfTheSettingsIsNestedWhereNoneOpens(t *testing.T) {
	const run = `DISPLAY=%s WAYLAND_DISPLAY= TERMINAL_WINDOW= TERM=%s "$0" %s -config "$1"; echo "it ended with $?"`
	cfg := own(t, "echo ready\nread -r _\n", "window.frontend = \"window\"\n")
	for _, of := range [][2]string{{"", "xterm"}, {":9999", "xterm"}, {":9999", "linux"}} {
		o := onTTY(t, cfg, fmt.Sprintf(run, of[0], of[1], ""))
		o.says("ready")
		client.Kill(cfg, client.Ask{Group: "main"})
		o.says("it ended with 0")
	}
	o := onTTY(t, cfg, fmt.Sprintf(run, "", "linux", "-window"))
	o.says("it ended with 1")
}

// goes closes the far end as a terminal that goes away does, and returns the status the
// script ends with. PTY.Close may signal the client itself ahead of the hang-up, and a
// second signal that finds the first one's event unread ends a client by itself.
func (o *tty) goes() int {
	o.t.Helper()
	null, err := os.Open(os.DevNull)
	if err != nil {
		o.t.Fatal(err)
	}
	defer null.Close()
	if err := unix.Dup3(int(null.Fd()), o.pty.State().Terminal, unix.O_CLOEXEC); err != nil {
		o.t.Fatal(err)
	}
	return o.pty.Wait()
}

// says waits until text is on a line the terminal shows or has shown on its main screen
func (o *tty) says(text string) {
	o.t.Helper()
	o.await(o.t, fmt.Sprintf("%q", text), func(c *vt.VT) bool { return strings.Contains(said(c), text) })
}

// said is every line a terminal shows or has shown on its main screen, 80 columns each
func said(c *vt.VT) string {
	st := c.State()
	cells := make([]core.Cell, 80*(st.History+24))
	c.Rows(cells, -int(st.History), int(st.History)+24)
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(max(c.Rune, ' '))
	}
	return b.String()
}

// termios is the terminal's, read at its far end
func (o *tty) termios() *term.State {
	o.t.Helper()
	tio, err := term.GetState(o.pty.State().Terminal)
	if err != nil {
		o.t.Fatal(err)
	}
	return tio
}

// restored waits until the terminal shows its main screen, its cursor in its own shape and no
// mode set, and sees that its termios is the one found
func (o *tty) restored(found *term.State) {
	o.t.Helper()
	o.await(o.t, "its main screen and no mode set", func(c *vt.VT) bool {
		st := c.State()
		return st.Modes == core.ModeCursorVisible && st.Keys == 0 && st.Cursor == 0
	})
	if left := o.termios(); !reflect.DeepEqual(left, found) {
		o.t.Errorf("the terminal is left the termios %+v, and had %+v", left, found)
	}
}

// processes are the parent of each process there is, by its pid, and the guards among them
func processes(t *testing.T) (parents map[int]int, guards []int) {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-o", "pid=", "-o", "ppid=", "-o", "stat=", "-o", "comm=").Output()
	if err != nil {
		t.Fatal(err)
	}
	parents = map[int]int{}
	for line := range strings.Lines(string(out)) {
		var pid, parent int
		var state, name string
		if fmt.Sscan(line, &pid, &parent, &state, &name); strings.HasPrefix(state, "Z") {
			continue // it ended, and nobody has asked yet
		}
		if parents[pid] = parent; name == "terminal-guard" {
			guards = append(guards, pid)
		}
	}
	return parents, guards
}

// client is the client that runs on the terminal and its guard, neither where it has none
func (o *tty) client() (pid, guard int) {
	o.t.Helper()
	parents, guards := processes(o.t)
	for _, guard := range guards {
		for up := parents[guard]; up > 1; up = parents[up] {
			if up == o.pty.State().Pid {
				return parents[guard], guard
			}
		}
	}
	return 0, 0
}

// guarded waits for the client on the terminal to have a guard, another than was
func (o *tty) guarded(was int) (pid, guard int) {
	o.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if pid, guard = o.client(); guard != 0 && guard != was {
			return pid, guard
		}
	}
	o.t.Fatal("the client has no guard")
	return 0, 0
}

// unguarded waits for the client on the terminal to have no guard
func (o *tty) unguarded() {
	o.t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if _, guard := o.client(); guard == 0 {
			return
		}
	}
	o.t.Fatal("the client has a guard still")
}

// busy is a session's program that has a client set all it sets of a terminal
const busy = `printf '\033[?1003;1006h\033[4 q\033]2;its title\007a session\n'; exec cat` + "\n"

// showsBusy waits until a client on the terminal shows busy, and text
func (o *tty) showsBusy(text string) {
	o.t.Helper()
	o.shows(o.t, text)
	o.await(o.t, "every mode a client sets", func(c *vt.VT) bool {
		const all = core.ModeAltScreen | core.ModeBracketedPaste | core.ModeFocusReports | core.ModeMouseMotion
		st := c.State()
		return st.Modes&all == all && st.Keys != 0 && st.Cursor == 4
	})
}

// A client killed outright leaves its terminal as it found it, what a crash says on the main
// screen; its session goes on, and the next client shows it
func TestAKilledClientLeavesTheTerminalAsFound(t *testing.T) {
	for sig, says := range map[unix.Signal][]string{unix.SIGKILL: {"ended with 137"}, unix.SIGQUIT: {"SIGQUIT: quit", "ended with 2"}} {
		t.Run(sig.String(), func(t *testing.T) {
			o := onTTY(t, own(t, busy, ""), `stty intr '^G'; echo a shell; read -r _; alterm new; s=$?; read -r _; echo "ended with $s"; read -r _; alterm`)
			o.says("a shell")
			found := o.termios()
			o.types("\r")
			o.showsBusy("a session")
			o.types("typed\r")
			o.shows(t, "typed")
			pid, _ := o.guarded(0)
			unix.Kill(pid, sig)
			o.restored(found)
			o.says("a shell")
			o.types("\r")
			for _, text := range says {
				o.says(text)
			}
			o.types("\r")
			o.showsBusy("typed")
		})
	}
}

// A guard that ends first has another in its place, which gives the terminal back as it would
// have. Where something ends each a client asks for three more and no others, says so on the
// strip and goes on.
func TestAGuardThatEndsFirstIsAskedForAgain(t *testing.T) {
	o := onTTY(t, own(t, busy, ""), `echo a shell; read -r _; alterm new; read -r _; alterm`)
	o.says("a shell")
	found := o.termios()
	o.types("\r")
	o.showsBusy("a session")
	_, first := o.guarded(0)
	unix.Kill(first, unix.SIGKILL)
	pid, _ := o.guarded(first)
	unix.Kill(pid, unix.SIGKILL)
	o.restored(found)
	o.types("\r")
	o.showsBusy("a session")
	guard := 0
	for range 1 + 3 {
		_, guard = o.guarded(guard)
		unix.Kill(guard, unix.SIGKILL)
	}
	o.shows(t, "if alterm is killed this terminal needs `reset`: the guard ended: killed")
	if _, guard := o.client(); guard != 0 {
		t.Error("there is a guard all the same")
	}
	o.types("typed\r")
	o.shows(t, "typed")
	o.shows(t, " 1 its title")
}

// Where no guard starts the client goes on without one, and says so on the strip until a key
func TestAClientNoGuardStartsForGoesOn(t *testing.T) {
	cfg := own(t, busy, "")
	onTTY(t, cfg, `alterm new`).showsBusy("a session")
	o := onTTY(t, cfg, `ulimit -n 12; alterm`) // descriptors enough for a client, and not for a guard's start
	o.shows(t, "if alterm is killed this terminal needs `reset`: the guard")
	if _, guard := o.client(); guard != 0 {
		t.Error("there is a guard")
	}
	o.types("typed\r")
	o.shows(t, "typed")
	o.shows(t, " 1 its title")
}

// A terminal that is gone ends its client, whether the signal of its hang-up tells of it, a
// read or a write: with the same status and in the same words, its session there for the next
func TestATerminalThatIsGoneEndsItsClient(t *testing.T) {
	const draws = "while :; do echo a session; done\n"
	for name, c := range map[string]struct{ shell, script string }{
		"leading its session": {busy, `exec alterm 2>"$1.said"`},
		"under a shell":       {busy, `trap : HUP; alterm 2>"$1.said"; exit $?`},
		"as it draws":         {draws, `trap : HUP; alterm 2>"$1.said"; exit $?`},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := own(t, c.shell, "")
			for range 10 {
				o := onTTY(t, cfg, c.script)
				o.shows(t, "a session")
				status := o.goes()
				said, _ := os.ReadFile(cfg.File + ".said")
				if status != 1 || !strings.HasPrefix(string(said), "alterm: the terminal is gone") || strings.Count(string(said), "\n") != 1 {
					t.Errorf("the client ended with status %d, saying %q", status, said)
				}
			}
			if left := sessions(cfg); len(left) != 1 || !strings.HasPrefix(left[0], "1: ") {
				t.Errorf("of the first client's session, which each after it showed, there is %q", left)
			}
		})
	}
}

// After a client its terminal shows what that ended with, though its guard had what alterm
// prints there go nowhere until then, and no more: an answer still on its way as it ends is
// the client's to read, not its shell's. One hung up on a terminal that is there still has
// nothing to say.
func TestAClientsLastWordsAreAllThatFollowsIt(t *testing.T) {
	for name, c := range map[string]struct {
		asks string
		sig  unix.Signal // sent once it shows a session
		says []string
	}{
		"refused": {"attach 99", 0, []string{"alterm: no session 99", "ended with 1"}},
		"hung up": {"new", unix.SIGHUP, []string{"ended with 0"}},
	} {
		t.Run(name, func(t *testing.T) {
			o := onSlowTTY(t, own(t, busy, ""), 20*time.Millisecond, `echo a shell; alterm `+c.asks+`; echo "ended with $?"; exec cat -v`)
			if c.sig != 0 {
				o.showsBusy("a session")
				pid, _ := o.guarded(0)
				unix.Kill(pid, c.sig)
			}
			o.says("ended with")
			o.types("typed\r")
			all := ""
			for _, line := range slices.Concat([]string{"a shell"}, c.says, []string{"typed", "typed"}) { // echoed, and read
				all += fmt.Sprintf("%-80s", line)
			}
			all += strings.Repeat(" ", 80*24-len(all))
			o.await(t, fmt.Sprintf("%q, what is typed behind it and no more", c.says), func(c *vt.VT) bool { return said(c) == all })
		})
	}
}

// The signal of a hang-up that comes once its client has ended by what a read told of it takes
// no words from alterm, which here wait for room in a pipe
func TestALateHangUpTakesNoWords(t *testing.T) {
	cfg := own(t, busy, "")
	if err := unix.Mkfifo(cfg.File+".said", 0o600); err != nil {
		t.Fatal(err)
	}
	pipe, err := os.OpenFile(cfg.File+".said", os.O_RDWR|unix.O_NONBLOCK, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	pipe.SetDeadline(time.Now().Add(50 * time.Millisecond))
	pipe.Write(make([]byte, 1<<20)) // as much as there is room for
	o := onTTY(t, cfg, `trap : HUP; alterm 2>"$1.said"; exit $?`)
	o.showsBusy("a session")
	pid, _ := o.guarded(0)
	ended := make(chan int, 1)
	go func() { ended <- o.goes() }()
	o.unguarded()                     // it let its guard go,
	time.Sleep(50 * time.Millisecond) // and comes to its words
	unix.Kill(pid, unix.SIGHUP)
	time.Sleep(50 * time.Millisecond)
	pipe.SetDeadline(time.Now().Add(5 * time.Second))
	text, _ := bufio.NewReader(pipe).ReadString('\n')
	if status, said := <-ended, strings.TrimLeft(text, "\x00"); status != 1 || !strings.HasPrefix(said, "alterm: the terminal is gone") {
		t.Errorf("the client ended with status %d, saying %q", status, said)
	}
}

// The settings alterm was started with are read again by the key they give that, as the file has
// them by then: a key bound anew counts, and one no longer bound is the program's. The front end
// a flag asked for is no setting's that waits, and a file refused leaves the last one's keys.
func TestTheSettingsAreReadAgainByTheirKey(t *testing.T) {
	cfg := own(t, "echo the shell of the settings\nstty -echo -icanon\nexec cat -v\n", "[keys.alterm]\nreload = \"prefix r\"\n[keys.tab]\nnew = \"prefix x\"\n")
	o := onTTY(t, cfg, "alterm new")
	o.shows(t, "the shell of the settings")
	first, err := os.ReadFile(cfg.File)
	if err != nil {
		t.Fatal(err)
	}
	reads := func(text, says string) {
		t.Helper()
		if err := os.WriteFile(cfg.File, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		o.types("\x02r")
		o.shows(t, says)
	}
	shell := fmt.Sprintf("session.shell = %q", cfg.Shell)
	reads(shell+"\nkeys.nested = true\nkeys.prefix = \"ctrl_b\"\n[keys.alterm]\nreload = [\"prefix r\", \"f5\"]\n[keys.pane]\nclose = \"\"\n[strip]\nright = [{ text = \"as read\" }]\n", " settings read      ")
	o.shows(t, "as read")
	o.types("\x02x") // no command's now, which drops the prefix
	o.types("\x1b[15;5~y")
	o.shows(t, "^[[15;5~y")
	reads(shell+"\n[keys.tab]\nnext = \"prefix c\"\nnew = \"prefix c\"\n", " settings refused, line 3: keys.tab.next: prefix c is already tab.new's ")
	o.types("z\x1b[15~") // by the chord of the file before, which stands
	o.shows(t, "yz")
	o.shows(t, " settings refused, line 3: ")
	reads(string(first), " settings read      ")
	o.types("\x02x")
	o.shows(t, " 1-  2 ")
}

// programs is settings of the test's own whose keys behind the prefix run a program each: e one
// that ends at a key, n one that never does, as f9 does alone, x no file, and b one in the
// background that prints without end; and the pid each of the second and the last had, once it is
// there
func programs(t *testing.T) (cfg config.Config, pid func(n int) int) {
	t.Helper()
	pids := filepath.Join(t.TempDir(), "pids")
	cfg = own(t, "echo the shell of the settings\nexec cat\n", fmt.Sprintf(`[programs]
ends = { run = ["sh", "-c", "echo it ends at a key; read x"] }
never = { run = ["sh", "-c", "echo $$ >> '%[1]s'; echo it never ends; exec sleep 1000"], place = "tab" }
none = { run = ["/none/there"] }
floods = { run = ["sh", "-c", "echo $$ >> '%[1]s'; while :; do echo a line; done"], place = "background" }
[keys.program]
ends = "prefix e"
never = ["prefix n", "f9"]
none = "prefix x"
floods = "prefix b"
[keys.tab]
next = "prefix o"
close = "prefix Q"
[keys.pane]
close = "prefix &"
`, pids))
	return cfg, func(n int) int {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			data, _ := os.ReadFile(pids)
			if all := strings.Fields(string(data)); len(all) >= n {
				pid, _ := strconv.Atoi(all[n-1])
				return pid
			}
		}
		t.Fatalf("no program %d started", n)
		return 0
	}
}

// ended waits for a program to be gone, and for the server to have the shell's session alone
func ended(t *testing.T, cfg config.Config, what string, pid int) {
	t.Helper()
	var lines []string
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		if lines = sessions(cfg); unix.Kill(pid, 0) == unix.ESRCH && len(lines) == 1 {
			return
		}
	}
	t.Errorf("%s: a program is there still, or its session: %q", what, lines)
}

// A key's program is shown in a tab of the group's, and the shell's is back as the program ends, or is
// killed or its tab closed, once that is typed; one that is no file is said so, and one
// in the background holds the client up in nothing, whatever it prints
func TestAKeysProgramRunsOverTheShell(t *testing.T) {
	cfg, pid := programs(t)
	o, _ := nest(cfg, client.Ask{New: true})
	const shell, key = "the shell of the settings", "\x02"
	alone := func(text string) {
		t.Helper()
		o.shows(t, text)
		o.await(t, text+" alone", func(c *vt.VT) bool {
			cells := make([]core.Cell, 80)
			c.Rows(cells, 0, 1)
			var b strings.Builder
			for _, c := range cells {
				b.WriteRune(max(c.Rune, ' '))
			}
			return strings.TrimSpace(b.String()) == text
		})
	}
	alone(shell)
	o.keys <- []byte(key + "e")
	alone("it ends at a key")
	o.keys <- []byte("\r")
	alone(shell)
	for n, leaves := range []string{key + "&", key + "Qy\r"} {
		o.keys <- []byte(key + "n")
		alone("it never ends")
		never := pid(n + 1)
		o.keys <- []byte(key + "o" + key + "n") // and shown again
		alone("it never ends")
		o.keys <- []byte(leaves)
		alone(shell)
		ended(t, cfg, "its tab left by "+leaves, never)
	}
	o.keys <- []byte(key + "x")
	o.shows(t, "programs.none.run: exec: \"/none/there\": ")
	alone(shell)
	o.keys <- []byte(key + "b")
	floods := pid(3)
	defer unix.Kill(-floods, unix.SIGKILL)
	for n := range 20 {
		o.keys <- fmt.Appendf(nil, "%d and on\r", n)
		o.shows(t, fmt.Sprintf("%d and on", n))
	}
	if err := unix.Kill(floods, 0); err != nil {
		t.Errorf("the program in the background is gone: %v", err)
	}
	if tty, err := exec.Command("ps", "-o", "tty=", "-p", strconv.Itoa(floods)).Output(); err != nil || strings.Trim(string(tty), "?- \n") != "" {
		t.Errorf("the program in the background has the terminal %q, %v", tty, err)
	}
	o.keys <- []byte(key + "d")
}

// asks is a session's program that asks a terminal by these OSCs, spelled as printf has them, and keeps all
// it is told in a file; and told waits until that is as long as want, and returns it
func asks(t *testing.T, oscs string) (script string, told func(want string) string) {
	file := filepath.Join(t.TempDir(), "told")
	return "stty raw -echo\nprintf '" + oscs + "'\nexec cat >'" + file + "'\n", func(want string) string {
		var data []byte
		for end := time.Now().Add(10 * time.Second); len(data) < len(want) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			data, _ = os.ReadFile(file)
		}
		return string(data)
	}
}

// Nested a program that asks for a color is told the cursor's that the settings have, and none that is the window's
func TestAProgramNestedIsToldNoColorOfTheWindows(t *testing.T) {
	const want = "\x1b]4;1;rgb:cdcd/0000/0000\a\x1b]11;rgb:0000/0000/0000\a\x1b]12;rgb:2e2e/e6e6/6b6b\a"
	script, told := asks(t, `\033]4;1;?\007\033]11;?\007\033]12;?\007`)
	o, _ := nest(own(t, script, "[cursor]\ncolor = \"#2ee66b\"\n[colors]\nbackground = \"#fdf6e3\"\n"+
		`palette = ["#073642", "#dc322f", "#859900", "#b58900", "#268bd2", "#d33682", "#2aa198", "#eee8d5", "#002b36", "#cb4b16", "#586e75", "#657b83", "#839496", "#6c71c4", "#93a1a1", "#fdf6e3"]`+"\n"), client.Ask{New: true})
	if got := told(want); got != want {
		t.Errorf("a program is told %q, want %q", got, want)
	}
	o.keys <- []byte("\x02d")
}

// Nested a program that asks for a color is told the one that the terminal alterm is in has, once that answered, and as
// it changes where that tells of it
func TestAProgramNestedIsToldTheTerminalsColors(t *testing.T) {
	file := filepath.Join(t.TempDir(), "told")
	o := onTTY(t, own(t, `stty raw -echo
while :; do printf '\033]4;1;?\007\033]10;?\007\033]11;?\007'; sleep .02; done &
exec cat >'`+file+"'\n", ""), "alterm new")
	for _, is := range []struct {
		red, ink, paper uint32
		want            string
	}{
		{0xb00000, 0x101010, 0xfffff0, "\x1b]4;1;rgb:b0b0/0000/0000\a\x1b]10;rgb:1010/1010/1010\a\x1b]11;rgb:ffff/ffff/f0f0\a"},
		{0xff0000, 0xeeeeee, 0x202020, "\x1b]4;1;rgb:ffff/0000/0000\a\x1b]10;rgb:eeee/eeee/eeee\a\x1b]11;rgb:2020/2020/2020\a"},
	} {
		colors := make([]uint32, 258)
		colors[1], colors[256], colors[257] = 1<<24|is.red, 1<<24|is.ink, 1<<24|is.paper
		o.mu.Lock()
		o.core.Own(colors, 0)
		told := o.core.Replies(nil) // that they are others, where alterm has asked for that by now
		o.mu.Unlock()
		o.sends <- told
		var data []byte
		for end := time.Now().Add(10 * time.Second); !strings.Contains(string(data), is.want); time.Sleep(5 * time.Millisecond) {
			if data, _ = os.ReadFile(file); time.Now().After(end) {
				t.Fatalf("a program is told %q last, want %q", data[max(len(data)-200, 0):], is.want)
			}
		}
	}
	o.types("\x02d")
}

// A key's program is told the pane that its key was pressed over: one in a tab beside its own number, and one
// in the background, which has none, in that one's place
func TestAKeysProgramIsToldWhatItsKeyWasPressedOver(t *testing.T) {
	file := filepath.Join(t.TempDir(), "told")
	says := func(who string) string {
		return fmt.Sprintf(`["sh", "-c", "echo %s $ALTERM_SESSION over $ALTERM_OVER >> '%s'"]`, who, file)
	}
	cfg := own(t, "echo session $ALTERM_SESSION over ${ALTERM_OVER-none}\nexec cat\n", "[programs]\ntab = { run = "+says("tab")+" }\nback = { run = "+says("back")+", place = \"background\" }\n"+
		"[keys.program]\ntab = \"prefix t\"\nback = \"prefix b\"\n[keys.pane]\nsplit_right = \"prefix r\"\n")
	t.Setenv("ALTERM_SESSION", "77") // of an alterm that this one is nested in
	o, _ := nest(cfg, client.Ask{New: true})
	o.shows(t, "session 1 over none")
	told := func(key, want string) {
		t.Helper()
		o.keys <- []byte("\x02" + key)
		var lines []string
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			data, _ := os.ReadFile(file)
			if lines = strings.Split(strings.TrimSpace(string(data)), "\n"); lines[len(lines)-1] == want {
				return
			}
		}
		t.Errorf("by the key %s the programs were told %q, want %q last", key, lines, want)
	}
	told("t", "tab 2 over 1")
	o.keys <- []byte("\x02s") // the list of all, which waits for that tab, and is left once it has ended
	o.await(t, "the first tab alone in the list", func(c *vt.VT) bool {
		cells := make([]core.Cell, 80*24)
		c.Rows(cells, 0, 24)
		var b strings.Builder
		for _, c := range cells {
			b.WriteRune(max(c.Rune, ' '))
		}
		return strings.Contains(b.String(), "tab 1") && !strings.Contains(b.String(), "tab 2")
	})
	o.keys <- []byte("q")
	told("b", "back 1 over 1")
	o.keys <- []byte("\x02r")
	o.shows(t, "session 3 over none")
	told("b", "back 3 over 3")
	told("t", "tab 4 over 3")
	o.keys <- []byte("\x02d")
}

// A program in a tab stays as the client ends, asked to or its terminal gone, and is what the next one
// shows, whose key for it starts no other
func TestAProgramInATabOutlivesItsClient(t *testing.T) {
	cfg, pid := programs(t)
	for n, end := range []struct {
		how string
		ask string
		do  func(o *tty)
	}{
		{"asked to end", "new", func(o *tty) { client, _ := o.guarded(0); unix.Kill(client, unix.SIGTERM); o.pty.Wait() }},
		{"its terminal gone", "", func(o *tty) { o.goes() }},
		{"told to detach", "", func(o *tty) { o.types("\x02d"); o.pty.Wait() }},
	} {
		o := onTTY(t, cfg, "alterm "+end.ask)
		o.shows(t, map[bool]string{true: "the shell of the settings", false: "it never ends"}[n == 0])
		o.types("\x02n")
		o.shows(t, "it never ends")
		never := pid(1)
		end.do(o)
		if left := sessions(cfg); len(left) != 2 || unix.Kill(never, 0) != nil {
			t.Fatalf("the client %s, there is %q", end.how, left)
		}
	}
}

// A client starts though its settings are refused, and a server for it: without what is at fault, by all else the file
// has, or by none of it where that does not parse. The strip says why until a key, and a command for a script ends so
func TestAStartGoesOnWithoutWhatIsRefused(t *testing.T) {
	cfg := own(t, "echo the shell of the settings\nexec cat\n", "")
	t.Setenv("SHELL", cfg.Shell)
	first := fmt.Sprintf("session.shell = %q\n", cfg.Shell)
	for _, c := range []struct{ text, says, title string }{
		{first + "[keys.tab]\nnwe = \"x\"\n[strip]\nleft = [{ text = \"mine \" }]\n", ` settings, line 3: unknown key "keys.tab.nwe"; the rest is used `, "mine "},
		{first + "[strip\n", " settings, line 2: expected closing bracket for table; the defaults are used ", " 1 "},
	} {
		if err := os.WriteFile(cfg.File, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		o := onTTY(t, cfg, "alterm; echo ended $?")
		o.shows(t, c.says)
		o.shows(t, "the shell of the settings")
		o.types("\x7f") // which cat's line has nothing to take for
		o.shows(t, c.title)
		out, err := exec.Command(os.Args[0], "-config", cfg.File, "ls").CombinedOutput()
		if err == nil || !strings.HasPrefix(string(out), "alterm: settings "+cfg.File+": line ") {
			t.Errorf("a command goes on too: %q, %v", out, err)
		}
		o.types("\x03")
		o.shows(t, "ended 0")
	}
}

// The help asked for, alterm's or a command's, is an answer, and in color on a terminal that has any and where color is not
// refused: the same words as in a pipe, and there those alone. To who gives alterm what it does not take it is none.
func TestTheHelpIsInColorOnATerminalAlone(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"split", "-h"}, {"split", "-pane", "1", "--help"}, {"ls", "-help"}} {
		plain, err := exec.Command(os.Args[0], args...).Output()
		if err != nil || !bytes.HasPrefix(plain, []byte("usage: alterm ")) || !bytes.Contains(plain, []byte("\n    \t")) || bytes.ContainsRune(plain, 0x1b) {
			t.Fatalf("%q in a pipe: %v\n%q", args, err, plain)
		}
		for _, c := range []struct {
			sets           string
			piped, inColor bool // piped, what it reads is the terminal yet
		}{{"TERM=linux", false, true}, {"TERM=dumb", false, false}, {"NO_COLOR=1", false, false}, {"TERM=linux", true, false}} {
			argv := slices.Concat(os.Args[:1], args)
			if c.piped {
				argv = append([]string{"sh", "-c", `"$0" "$@" | cat`}, argv...)
			}
			p, err := pty.Start(argv, "", 80, 24, c.sets)
			if err != nil {
				t.Fatal(err)
			}
			said, _ := io.ReadAll(p)
			p.Close()
			said = bytes.ReplaceAll(said, []byte("\r\n"), []byte("\n"))
			if words := regexp.MustCompile(`\x1b\[[0-9;]*m`).ReplaceAll(said, nil); !bytes.Equal(words, plain) || c.inColor == bytes.Equal(said, words) {
				t.Errorf("%q on a terminal, %+v: %.200q, want %.200q", args, c, said, plain)
			}
		}
	}
	for _, args := range [][]string{{"-x"}, {"split", "-x"}, {"nothing"}} {
		cmd := exec.Command(os.Args[0], args...)
		cmd.Stderr = new(bytes.Buffer)
		if out, err := cmd.Output(); cmd.ProcessState.ExitCode() != 2 || len(out) > 0 || !strings.Contains(fmt.Sprint(cmd.Stderr), "\nusage: alterm ") {
			t.Errorf("%q: %v, %q, and on the standard error\n%s", args, err, out, cmd.Stderr)
		}
	}
}
