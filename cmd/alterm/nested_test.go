//go:build linux || freebsd

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"slices"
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
	o.shows(t, "a kill leaves this terminal raw: the guard ended: killed")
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
	o.shows(t, "a kill leaves this terminal raw: the guard")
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
			if left, err := client.List(cfg); len(left) != 1 || !strings.HasPrefix(left[0], "1: ") {
				t.Errorf("of the first client's session, which each after it showed, there is %q, %v", left, err)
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
