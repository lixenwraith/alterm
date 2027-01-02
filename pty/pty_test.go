//go:build linux || freebsd

package pty

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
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

// A program that reads by the line has a letter of two bytes, and one of three, erased whole
func TestAnEraseTakesALetterWhole(t *testing.T) {
	p, o := start(t, 80, 24, "sh", "-c", `read x; echo "got [$x]"`)
	p.Write([]byte("é\x7fa€\x7f\n"))
	if got, _ := o.end(t, p); !strings.Contains(got, "got [a]\r\n") {
		t.Errorf("é erased, and € behind an a, the program wrote %q", got)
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

// What a program wrote is settled once who reads it comes for more and there is none: not while
// it waits to be read, nor while what was read last is not done with
func TestWhatAProgramWroteIsSettledOnceReadAndDoneWith(t *testing.T) {
	p, err := Start([]string{"sh", "-c", "stty -echo; printf one; read x; printf two; read x"}, t.TempDir(), 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	gives, takes := make(chan string), make(chan bool)
	go func() { // a reader that a test lets go on
		for buf := make([]byte, 100); ; {
			n, err := p.Read(buf)
			if err != nil {
				close(gives)
				return
			}
			gives <- string(buf[:n])
			<-takes
		}
	}()
	for _, word := range []string{"one", "two"} {
		if got := <-gives; !strings.Contains(got, word) {
			t.Fatalf("the program writes %q, not %s", got, word)
		}
		time.Sleep(10 * time.Millisecond)
		if p.Settled() {
			t.Errorf("%s is settled as it is read", word)
		}
		takes <- true
		for end := time.Now().Add(10 * time.Second); !p.Settled(); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s is never settled", word)
			}
		}
		p.Write([]byte("x\n"))
	}
	for range gives { // to its end
		takes <- true
	}
	if !p.Settled() {
		t.Error("a program that ended writes on")
	}
}

// A program's environment names its terminal and none it was started from, and has what it is given in the place of what
// there was by that name, and not beside it
func TestAProgramsEnvironmentNamesItsTerminal(t *testing.T) {
	for _, kv := range []string{"TERM=screen", "COLORTERM=24bit", "TERM_PROGRAM=other", "TMUX=/tmp/s,1,0", "KITTY_WINDOW_ID=3", "ALTERM_KEPT=1", "ALTERM_GIVEN=before"} {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	p, err := Start([]string{"env"}, "", 80, 24, "ALTERM_GIVEN=now") // which prints all that it has, as it has it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	got, _ := io.ReadAll(p)
	vars := strings.Split(strings.ReplaceAll(string(got), "\r\n", "\n"), "\n")
	for _, want := range []string{"TERM=xterm-256color", "COLORTERM=truecolor", "ALTERM_KEPT=1", "ALTERM_GIVEN=now"} {
		if !contains(vars, want) {
			t.Errorf("%s is not in the program's environment", want)
		}
	}
	for _, v := range vars {
		if name, _, _ := strings.Cut(v, "="); name == "TERM_PROGRAM" || name == "TMUX" || name == "KITTY_WINDOW_ID" || v == "ALTERM_GIVEN=before" {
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

// tells waits until p's foreground is told as name in dir
func (p *PTY) tells(t testing.TB, what, name, dir string) {
	t.Helper()
	var got, in string
	for range 1000 {
		if got, in, _, _ = p.Foreground(); got == name && in == dir {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%s: the foreground is told as %q in %q, want %q in %q", what, got, in, name, dir)
}

// The arguments of the program in the foreground are told as it was given them, once it was told
// of, or none of them
func TestAProgramsArgumentsAreToldWhole(t *testing.T) {
	for _, c := range [][]string{{"sleep", "77"}, {"sh", "-c", "sleep 9; true", "it's", "", "a b\n"}, {"sh", "-c", "sleep 9; true", strings.Repeat("a", argumentsMost)}} {
		p, err := Start(c, "/", 80, 24)
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		if name, _ := p.Arguments(); name != "" {
			t.Errorf("%.30q: ahead of its name the arguments of %q are told", c, name)
		}
		name, args := "", []string(nil)
		for range 200 { // it may be what started it yet
			p.Foreground()
			if name, args = p.Arguments(); name == c[0] && len(args) == len(c)-1 {
				break
			}
			time.Sleep(5 * time.Millisecond)
		}
		if long := len(c[len(c)-1]) == argumentsMost; long && (name != "" || args != nil) || !long && (name != c[0] || !slices.Equal(args, c[1:])) {
			t.Errorf("%.30q: the program is told as %q with %.30q", c, name, args)
		}
	}
}

// The program in the foreground and its directory are told as a shell's jobs come and go: a
// pipeline's is its first, then the last of those that run on; a directory removed is not told,
// nor what a look through processes too soon after a long one would
func TestTheForegroundIsToldAsItChanges(t *testing.T) {
	p, _ := start(t, 80, 24, "sh", "-i")
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	const stop = "\x03"
	for _, s := range []struct{ typed, name, dir string }{
		{"cd " + dir + "\n", "sh", dir},
		{"sleep 60\n", "sleep", dir},
		{stop, "sh", dir},
		{"(cd /usr; exec tail -f /dev/null)\n", "tail", "/usr"},
		{stop, "sh", dir},
		{"sleep 61 | sleep 60 | tail -f /dev/null\n", "sleep", dir},
		{"", "tail", dir},
	} {
		if s.typed == "" { // the pipeline's first is told of though a look found the last, as that one began, until it ends
			all := p.members(p.job.group)
			p.job.pid = all[len(all)-1]
			p.tells(t, "its last was found", "sleep", dir)
			unix.Kill(p.job.pid, unix.SIGKILL)
		}
		p.Write([]byte(s.typed))
		p.tells(t, s.typed, s.name, s.dir)
	}
	p.job.next = time.Now().Add(lookRest)
	p.tells(t, "the one found, not looked for again", "tail", dir)
	p.job.pid = 0
	if name, in, _, again := p.Foreground(); name != "" || in != "" || again <= 0 || again > lookRest {
		t.Errorf("looked for too soon it is told as %q in %q, and to ask again in %v", name, in, again)
	}
	p.job.next = time.Time{}
	p.tells(t, "looked for anew", "tail", dir)
	p.Write([]byte(stop + "mkdir gone; cd gone; rmdir ../gone\n"))
	p.tells(t, "a directory removed", "sh", "")

	alone, _ := start(t, 80, 24, "cat") // with no shell, which on FreeBSD alterm's own process leads
	if _, dir, _, _ = alone.Foreground(); dir == "" {
		t.Error("a program run alone has no directory")
	}
	alone.tells(t, "a program run alone", "cat", dir)
	alone.Close()
	alone.Wait()
	if name, dir, _, _ := alone.Foreground(); name != "" || dir != "" {
		t.Errorf("a program that ended is told as %q in %q", name, dir)
	}
}

// Which of some process groups a program is in, or is the nearest above it, is told of one that a shell runs, of a
// pipeline whose first program ended and of a shell in that shell; and which of them go on
func TestTheProgramsAboveOneAreTold(t *testing.T) {
	p, _ := start(t, 80, 24, "sh", "-i")
	in := func(typed, name string, not ...int) (group int) {
		t.Helper()
		p.Write([]byte(typed))
		for range 1000 {
			got := ""
			if got, _, group, _ = p.Foreground(); got == name && !slices.Contains(not, group) {
				return group
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("%q brings no %s to the front", typed, name)
		return 0
	}
	above := func(what string, group int, of []int, want int) {
		t.Helper()
		if got, known := p.Above(group, of); got != want || !known {
			t.Errorf("%s: above %d among %v is %d, %v; want %d", what, group, of, got, known, want)
		}
	}
	outer := in("", "sh")
	job := in("sleep 60\n", "sleep")
	above("a program", job, []int{outer}, outer)
	above("a program among them itself", job, []int{outer, job}, job)
	above("a program with none", job, nil, 0)
	if in("\x03", "sh"); p.Lives(job) || !p.Lives(outer) {
		t.Error("a program that ended lives, or the shell does not")
	}
	inner := in("sh -i\n", "sh", outer)
	pipe := in("sleep 0.1 | tail -f /dev/null\n", "tail")
	above("a pipeline whose first program ended", pipe, []int{outer, inner}, inner)
	above("the same", pipe, []int{outer}, outer)
	above("a shell in a shell", inner, []int{outer, pipe}, outer)
}

// The program that takes a terminal's keys as they are typed is told of beside one of its group that has ended and that nobody
// asked after, of which a user is told no more than that it is there
func TestAReaderIsToldOfBesideWhatHasEnded(t *testing.T) {
	p, _ := start(t, 80, 24, "sh", "-c", "stty -icanon -echo; true & exec cat")
	name := ""
	for end := time.Now().Add(10 * time.Second); name != "cat" && time.Now().Before(end); time.Sleep(time.Millisecond) {
		name, _ = p.Reader()
	}
	if name != "cat" {
		t.Errorf("the terminal is read by %q", name)
	}
}

// A program's name is its path's last part, with nothing a login or the program put around it
func TestAProgramsNameIsItsPathsLastPart(t *testing.T) {
	for arg, want := range map[string]string{"vim": "vim", "/usr/bin/python3": "python3", "-bash": "bash",
		"tmux: client (/tmp/tmux-0/default)": "tmux", "nginx: worker": "nginx", "a b/c d": "c d", "/": "", "": ""} {
		if got := named(arg); got != want {
			t.Errorf("%q names %q, want %q", arg, got, want)
		}
	}
}

// What the foreground costs to ask for on a machine of 1,000 processes beside its own: of a
// shell, of a job, and of a pipeline whose first program ended, looked for each time, where
// those processes are no job of its session's and where all are
func BenchmarkForeground(b *testing.B) {
	run := func(b *testing.B, jobs int) *PTY { // each job stops as it reads the terminal, and so ends with its shell
		p, err := Start([]string{"sh", "-i"}, "/", 80, 24)
		if err != nil {
			b.Fatal(err)
		}
		b.Cleanup(func() { p.Close(); p.Wait() })
		io.WriteString(p, "i=0; while [ $i -lt "+strconv.Itoa(jobs)+" ]; do cat & i=$((i+1)); done 2>/dev/null; echo begun $i\n")
		for s := bufio.NewScanner(p); s.Scan() && !strings.Contains(s.Text(), "begun "+strconv.Itoa(jobs)); {
		}
		go io.Copy(io.Discard, p)
		return p
	}
	for _, c := range []struct {
		name, typed, tells string
		own                int // those of the 1,000 that are its session's
		look               bool
	}{
		{"a shell", "", "sh", 0, false},
		{"a job", "tail -f /dev/null\n", "tail", 0, false},
		{"looked for", "true | tail -f /dev/null\n", "tail", 0, true},
		{"looked for among them", "true | tail -f /dev/null\n", "tail", 1000, true},
	} {
		b.Run(c.name, func(b *testing.B) {
			run(b, 1000-c.own)
			p := run(b, c.own)
			io.WriteString(p, c.typed)
			p.tells(b, c.name, c.tells, "/")
			for b.Loop() {
				if c.look {
					p.job.pid, p.job.next = 0, time.Time{}
				}
				if name, _, _, _ := p.Foreground(); name != c.tells {
					b.Fatalf("told as %q", name)
				}
			}
		})
	}
}

// How the terminal takes what is typed is told ahead of a read's wait, once it is another than was told
// last, and to no one that never asked
func TestAReadTellsHowWhatIsTypedIsTaken(t *testing.T) {
	const script = "stty -echo; echo one; read x; stty -icanon; echo two; read x; stty icanon echo; echo three; read x"
	p, o := start(t, 80, 24, "sh", "-c", script)
	for _, w := range []string{"one", "two", "three"} {
		o.wait(t, w)
		p.Write([]byte("\n"))
	}
	o.end(t, p)
	p, err := Start([]string{"sh", "-c", "read x; " + script}, "/", 80, 24) // for the first question to be ahead of it
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if is := p.Input(); is != InputLine || p.Turned() {
		t.Errorf("a new terminal takes it by %d, and otherwise since: %v", is, p.Turned())
	}
	p.Write([]byte("\n"))
	is := InputLine
	for _, want := range []struct {
		says string
		is   Input
	}{{"one", InputHidden}, {"two", InputRaw}, {"three", InputLine}} {
		said := ""
		for buf := make([]byte, 99); !strings.Contains(said, want.says) || is != want.is; {
			n, err := p.Read(buf)
			if said += string(buf[:n]); err == ErrInput {
				is = p.Input()
			} else if err != nil {
				t.Fatalf("%v behind %q", err, said)
			}
		}
		if p.Turned() {
			t.Errorf("behind %q it is taken otherwise than was told", said)
		}
		p.Write([]byte("\n"))
	}
}
