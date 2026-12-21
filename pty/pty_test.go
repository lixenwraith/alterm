//go:build linux || freebsd

package pty

import (
	"io"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// linger keeps a program a moment past its last output: FreeBSD drops what a
// terminal holds unread as its session's leader exits (doc/todo.md)
const linger = "; sleep 0.1"

// out gathers what a program writes until it ends
type out struct {
	mu   sync.Mutex
	b    []byte
	err  error
	done chan struct{}
}

func start(t *testing.T, cols, rows int, argv ...string) (*PTY, *out) {
	t.Helper()
	p, err := Start(argv, t.TempDir(), cols, rows)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	o := &out{done: make(chan struct{})}
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := p.Read(buf)
			o.mu.Lock()
			o.b = append(o.b, buf[:n]...)
			o.mu.Unlock()
			if err != nil {
				o.err = err
				close(o.done)
				return
			}
		}
	}()
	return p, o
}

// wait waits until the program has written want
func (o *out) wait(t *testing.T, want string) {
	t.Helper()
	for range 1000 {
		o.mu.Lock()
		got := string(o.b)
		o.mu.Unlock()
		if strings.Contains(got, want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("waited for %q, the program wrote %q", want, o.b)
}

// end waits for the program's end and returns all it wrote
func (o *out) end(t *testing.T, p *PTY) (string, int) {
	t.Helper()
	select {
	case <-o.done:
	case <-time.After(10 * time.Second):
		t.Fatalf("the program never ended its output: %q", o.b)
	}
	if o.err != io.EOF {
		t.Errorf("its output ended with %v, want %v", o.err, io.EOF)
	}
	return string(o.b), p.Wait()
}

// A program reads what is written to it, and what it writes is read up to its end
func TestAProgramReadsWhatIsWrittenAndIsRead(t *testing.T) {
	p, o := start(t, 80, 24, "sh", "-c", `read x; echo "got $x"`+linger)
	if _, err := p.Write([]byte("abc\n")); err != nil {
		t.Fatal(err)
	}
	if got, status := o.end(t, p); !strings.Contains(got, "got abc\r\n") || status != 0 {
		t.Errorf("the program wrote %q and ended %d", got, status)
	}
}

// A program starts at the size it was given and reads a new one back
func TestAProgramReadsItsSize(t *testing.T) {
	p, o := start(t, 100, 30, "sh", "-c", "stty size; read x; stty size"+linger)
	o.wait(t, "30 100\r\n")
	if err := p.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	p.Write([]byte("\n"))
	if got, _ := o.end(t, p); !strings.Contains(got, "40 120\r\n") {
		t.Errorf("after a resize to 120x40 the program wrote %q", got)
	}
}

// A program's status is its exit code, or 128 and the signal that ended it
func TestAProgramsStatusIsAsAShellReportsIt(t *testing.T) {
	for script, want := range map[string]int{"exit 7": 7, "kill -TERM $$": 128 + 15} {
		p, o := start(t, 80, 24, "sh", "-c", script)
		if _, status := o.end(t, p); status != want {
			t.Errorf("%s: status %d, want %d", script, status, want)
		}
	}
}

// Closing the terminal hangs its program up, though its parent ignores hang-ups
// as nohup starts it
func TestClosingTheTerminalHangsItsProgramUp(t *testing.T) {
	signal.Ignore(unix.SIGHUP)
	defer signal.Reset(unix.SIGHUP)
	p, o := start(t, 80, 24, "sh", "-c", "echo ready; exec cat")
	o.wait(t, "ready")
	p.Close()
	if status := p.Wait(); status != 128+int(unix.SIGHUP) {
		t.Errorf("status %d, want %d", status, 128+int(unix.SIGHUP))
	}
}

// A program's output ends with it, though one it left behind holds the terminal
func TestAProgramsOutputEndsWithIt(t *testing.T) {
	p, o := start(t, 80, 24, "sh", "-c", "trap '' HUP; sleep 60 & echo left $!"+linger)
	got, status := o.end(t, p)
	_, pid, _ := strings.Cut(strings.TrimSpace(got), "left ")
	if n, err := strconv.Atoi(pid); err != nil || status != 0 {
		t.Errorf("the program wrote %q and ended %d", got, status)
	} else {
		unix.Kill(n, unix.SIGKILL)
	}
}

// A program's environment names its terminal and none it was started from
func TestAProgramsEnvironmentNamesItsTerminal(t *testing.T) {
	for _, kv := range []string{"TERM=screen", "COLORTERM=24bit", "TERM_PROGRAM=other", "TMUX=/tmp/s,1,0", "KITTY_WINDOW_ID=3", "ALTERM_KEPT=1"} {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	p, o := start(t, 80, 24, "sh", "-c", "env"+linger)
	got, _ := o.end(t, p)
	vars := strings.Split(strings.ReplaceAll(got, "\r\n", "\n"), "\n")
	for _, want := range []string{"TERM=xterm-256color", "COLORTERM=truecolor", "ALTERM_KEPT=1"} {
		if !contains(vars, want) {
			t.Errorf("%s is not in the program's environment", want)
		}
	}
	for _, v := range vars {
		if name, _, _ := strings.Cut(v, "="); name == "TERM_PROGRAM" || name == "TMUX" || name == "KITTY_WINDOW_ID" {
			t.Errorf("the program's environment holds %s", v)
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// A program is handed its terminal alone: a descriptor its parent did not mark
// to close is closed in it
func TestAProgramHasItsTerminalAlone(t *testing.T) {
	null, err := unix.Open("/dev/null", unix.O_RDONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(null)
	fd, err := unix.FcntlInt(uintptr(null), unix.F_DUPFD, 3) // F_DUPFD leaves the copy open across exec
	if err != nil {
		t.Fatal(err)
	}
	defer unix.Close(fd)
	if fd > 9 {
		t.Skipf("descriptor %d is past what a shell redirects", fd)
	}
	n := strconv.Itoa(fd)
	p, o := start(t, 80, 24, "sh", "-c", "(: <&"+n+") 2>/dev/null && echo open || echo closed"+linger)
	if got, _ := o.end(t, p); !strings.Contains(got, "closed") {
		t.Errorf("descriptor %s in the program: %q", n, got)
	}
}
