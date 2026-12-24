//go:build linux || freebsd

package main

import (
	"fmt"
	"os"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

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
	t   *testing.T
	pty *pty.PTY
}

// onTTY runs script on a terminal of its own, where alterm is the command whole, nested, with
// the settings of cfg's file
func onTTY(t *testing.T, cfg config.Config, script string) *tty {
	t.Helper()
	script = strings.ReplaceAll(script, "alterm", `"$0" -nested -config "$1"`)
	p, err := pty.Start([]string{"/bin/sh", "-c", script, os.Args[0], cfg.File}, "", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	o := &tty{&outer{core: vt.New(80, 24, 1000)}, t, p}
	go func() {
		var answers []byte
		for b := make([]byte, 1<<16); ; {
			n, err := p.Read(b)
			if err != nil {
				return
			}
			o.mu.Lock()
			o.core.Feed(b[:n])
			answers = o.core.Replies(answers[:0])
			o.mu.Unlock()
			p.Write(answers)
		}
	}()
	t.Cleanup(func() { p.Close() })
	return o
}

func (o *tty) types(keys string) { o.pty.Write([]byte(keys)) }

// says waits until text is on a line the terminal shows or has shown on its main screen
func (o *tty) says(text string) {
	o.t.Helper()
	o.await(o.t, fmt.Sprintf("%q", text), func(c *vt.VT) bool {
		st := c.State()
		cells := make([]core.Cell, 80*(st.History+24))
		c.Rows(cells, -int(st.History), int(st.History)+24)
		var b strings.Builder
		for _, c := range cells {
			b.WriteRune(max(c.Rune, ' '))
		}
		return strings.Contains(b.String(), text)
	})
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
