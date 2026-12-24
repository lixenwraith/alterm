//go:build linux || freebsd

package pty

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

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
	p, o := start(t, 80, 24, "sh", "-c", `read x; echo "got $x"`)
	if _, err := p.Write([]byte("abc\n")); err != nil {
		t.Fatal(err)
	}
	if got, status := o.end(t, p); !strings.Contains(got, "got abc\r\n") || status != 0 {
		t.Errorf("the program wrote %q and ended %d", got, status)
	}
}

// A program starts at the size it was given and reads a new one back
func TestAProgramReadsItsSize(t *testing.T) {
	p, o := start(t, 100, 30, "sh", "-c", "stty size; read x; stty size")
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

// A key's signal reaches the program, and nothing that would end its session
func TestAKeysSignalReachesTheProgram(t *testing.T) {
	for key, sig := range map[string]string{"\x03": "INT", "\x1c": "QUIT"} {
		p, o := start(t, 80, 24, "sh", "-c", "trap 'exit 7' "+sig+"; echo ready; read x")
		o.wait(t, "ready")
		// A shell takes a trap between its commands: a key before its read blocks
		// leaves it reading, so the key goes again until the program ends
		go func() {
			for {
				p.Write([]byte(key))
				select {
				case <-o.done:
					return
				case <-time.After(200 * time.Millisecond):
				}
			}
		}()
		if _, status := o.end(t, p); status != 7 {
			t.Errorf("SIG%s: status %d, want the program's trap's 7", sig, status)
		}
	}
}

// A program takes the terminal's signals at their default, though the server
// started with them ignored, as nohup starts it with SIGHUP
func TestAProgramTakesTheTerminalsSignalsAtTheirDefault(t *testing.T) {
	const again = "PTY_TEST_SIGNALS_IGNORED"
	sigs := []string{"HUP", "INT", "QUIT", "TSTP", "TTIN", "TTOU"}
	if os.Getenv(again) == "" {
		cmd := exec.Command("sh", "-c", `trap "" `+strings.Join(sigs, " ")+`; exec "$0" -test.run '^`+t.Name()+`$'`, os.Args[0])
		cmd.Env = append(os.Environ(), again+"=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v, under signals ignored:\n%s", err, out)
		}
		return
	}
	var script string
	for _, sig := range sigs {
		script += "trap 'echo took " + sig + "' " + sig + "; kill -" + sig + " $$; "
	}
	p, o := start(t, 80, 24, "sh", "-c", script)
	got, _ := o.end(t, p)
	for _, sig := range sigs {
		if !strings.Contains(got, "took "+sig) {
			t.Errorf("the program ignores SIG%s", sig)
		}
	}
}

// Closing the terminal hangs its program up
func TestClosingTheTerminalHangsItsProgramUp(t *testing.T) {
	for script, want := range map[string]int{"echo ready; exec cat": 128 + int(unix.SIGHUP), "trap 'exit 3' HUP; echo ready; read x": 3} {
		p, o := start(t, 80, 24, "sh", "-c", script)
		o.wait(t, "ready")
		p.Close()
		if status := p.Wait(); status != want {
			t.Errorf("%s: status %d, want %d", script, status, want)
		}
	}
}

// A program's output ends with it, though one it left behind holds the terminal
func TestAProgramsOutputEndsWithIt(t *testing.T) {
	p, o := start(t, 80, 24, "sh", "-c", "trap '' HUP; sleep 60 & echo left $!")
	got, status := o.end(t, p)
	_, pid, _ := strings.Cut(strings.TrimSpace(got), "left ")
	if n, err := strconv.Atoi(pid); err != nil || status != 0 {
		t.Errorf("the program wrote %q and ended %d", got, status)
	} else {
		unix.Kill(n, unix.SIGKILL)
	}
}

// A program's last write is read, though its session ends with it and its
// reader comes only once it is gone: many at once, to load the machine, one in
// two ending in the foreground it took for a group of its own
func TestAProgramsLastWriteIsRead(t *testing.T) {
	const runs = 200
	dir := t.TempDir()
	var lost atomic.Int32
	var wg sync.WaitGroup
	slots := make(chan struct{}, 4*runtime.GOMAXPROCS(0))
	for i := range runs {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			pidFile := filepath.Join(dir, strconv.Itoa(i))
			argv := []string{"sh", "-c", "echo $$ >" + pidFile + "; echo hello"}
			if i%2 == 1 {
				argv = []string{"sh", "-m", "-c", argv[2] + "; kill -9 $$"}
			}
			p, err := Start(argv, dir, 80, 24)
			if err != nil {
				t.Error(err)
				return
			}
			defer p.Close()
			if !gone(pidFile) {
				t.Errorf("the program of run %d never ended", i)
				return
			}
			hung := time.AfterFunc(10*time.Second, func() { p.Close() })
			var got []byte
			buf := make([]byte, 256)
			for err == nil {
				var n int
				n, err = p.Read(buf)
				got = append(got, buf[:n]...)
			}
			if !hung.Stop() {
				t.Errorf("the terminal of run %d never ended", i)
			}
			if p.Wait(); !strings.Contains(string(got), "hello\r\n") {
				lost.Add(1)
			}
		})
	}
	wg.Wait()
	if n := lost.Load(); n > 0 {
		t.Errorf("%d of %d runs lost their output", n, runs)
	}
}

// gone waits until the process whose pid is in file has ended and been reaped
func gone(file string) bool {
	for range 10000 {
		b, _ := os.ReadFile(file)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && unix.Kill(pid, 0) == unix.ESRCH {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// A program held at any moment loses nothing: every number it counts is read once, in
// order, and every byte typed reaches it once
func TestAProgramHeldLosesNothing(t *testing.T) {
	p, err := Start([]string{"sh", "-c", "stty raw -echo; echo ready; i=0; while [ $i -lt 3000 ]; do i=$((i+1)); echo $i; done; head -c 300000 | cksum"}, "/", 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	typed := []byte(strings.Repeat("0123456789abcdef\n", 20000)[:300000])
	stop, held := make(chan struct{}), 0
	go func() { // held and let go again and again, over its output and its input
		for {
			select {
			case <-stop:
				return
			case <-time.After(300 * time.Microsecond):
				p.Hold()
				time.Sleep(100 * time.Microsecond)
				p.Release()
			}
		}
	}()
	ready, wrote := make(chan struct{}), make(chan int, 1)
	go func(ready chan struct{}) {
		<-ready
		n := 0
		for n < len(typed) {
			k, err := p.Write(typed[n:])
			if n += k; err == ErrHeld {
				time.Sleep(50 * time.Microsecond)
			} else if err != nil {
				break
			}
		}
		wrote <- n
	}(ready)
	var got []byte
	buf := make([]byte, 4096)
	for err = nil; err == nil || err == ErrHeld; {
		var n int
		if n, err = p.Read(buf); err == ErrHeld {
			held++
			time.Sleep(50 * time.Microsecond)
		}
		if got = append(got, buf[:n]...); ready != nil && strings.Contains(string(got), "ready\n") {
			close(ready)
			ready = nil
		}
	}
	close(stop)
	lines := strings.Fields(string(got))[1:]
	for i := range 3000 {
		if i >= len(lines) || lines[i] != strconv.Itoa(i+1) {
			t.Fatalf("held %d times, line %d of %d is not %d", held, i, len(lines), i+1)
		}
	}
	cmd := exec.Command("cksum")
	cmd.Stdin = strings.NewReader(string(typed))
	want, _ := cmd.Output()
	if n := <-wrote; n != len(typed) || len(lines) < 3002 || lines[3000] != strings.Fields(string(want))[0] || lines[3001] != "300000" {
		t.Errorf("%d of %d bytes are typed, and the program sums them as %v, not %s", n, len(typed), lines[3000:], want)
	}
	if status := p.Wait(); status != 0 || held == 0 {
		t.Errorf("status %d, held %d times", status, held)
	}
}

// A program's environment names its terminal and none it was started from
func TestAProgramsEnvironmentNamesItsTerminal(t *testing.T) {
	for _, kv := range []string{"TERM=screen", "COLORTERM=24bit", "TERM_PROGRAM=other", "TMUX=/tmp/s,1,0", "KITTY_WINDOW_ID=3", "ALTERM_KEPT=1"} {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	p, o := start(t, 80, 24, "sh", "-c", "env")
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

// A program is handed its terminal alone: no descriptor past the three is open
// in it, though its parent left one open across exec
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
	p, o := start(t, 80, 24, "sh", "-c", "for n in 3 4 5 6 7 8 9; do (: <&$n) 2>/dev/null && echo open $n; done; echo checked")
	if got, _ := o.end(t, p); !strings.Contains(got, "checked") || strings.Contains(got, "open") {
		t.Errorf("the program wrote %q", got)
	}
}
