package coretest

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/terminal"
)

// relay runs a program on a pseudo-terminal of cols by rows and copies what
// the program writes to its standard output, and its standard input to the
// program: the terminal a core plays, with no package above core under it
const relay = `
import fcntl, os, select, struct, sys, termios

def main() -> int:
    cols, rows, argv = int(sys.argv[1]), int(sys.argv[2]), sys.argv[3:]
    master, slave = os.openpty()
    fcntl.ioctl(slave, termios.TIOCSWINSZ, struct.pack("HHHH", rows, cols, 0, 0))
    pid = os.fork()
    if pid == 0:
        os.close(master)
        os.login_tty(slave)
        os.execvp(argv[0], argv)
    os.close(slave)
    inp, out = sys.stdin.fileno(), sys.stdout.fileno()
    watched: list[int] = [master, inp]
    while True:
        ready, _, _ = select.select(watched, [], [])
        if master in ready:
            try:
                data = os.read(master, 65536)
            except OSError:
                data = b""
            if not data:
                break
            os.write(out, data)
        if inp in ready:
            data = os.read(inp, 65536)
            if data:
                os.write(master, data)
            else:
                watched.remove(inp)
    return os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])

sys.exit(main())
`

// conversation is a core playing the terminal a program runs on: what the
// program writes is fed to it and its answers written back. What a suite asks
// to read the screen, its size (CSI 18 t) and the sum of a rectangle's runes as
// xterm sums them (DECRQCRA), is answered from the core's state and rows, and a
// size asked for (CSI 8 t, DECSLPP, DECSNLS) is taken: no core need do either.
type conversation struct {
	k      core.Core
	w      io.Writer
	state  uint8
	params []byte
	out    []byte
	sent   []byte // every byte the program wrote
}

func (c *conversation) feed(p []byte) {
	c.sent = append(c.sent, p...)
	from := 0
	for i, b := range p {
		switch {
		case c.state == 0 && b == 0x1b:
			c.state = 1
		case c.state == 1:
			c.state, c.params = 0, c.params[:0]
			if b == '[' {
				c.state = 2
			}
		case c.state == 2 && b >= 0x20 && b < 0x40:
			c.params = append(c.params, b)
		case c.state == 2:
			c.state = 0
			if b == 't' || b == 'y' || b == '|' { // a reader's request, answered once what came before is fed
				c.k.Feed(p[from : i+1])
				from = i + 1
				c.reply()
				io.WriteString(c.w, c.read(string(c.params), b))
			}
		}
	}
	c.k.Feed(p[from:])
	c.reply()
}

func (c *conversation) reply() {
	if c.out = c.k.Replies(c.out[:0]); len(c.out) > 0 {
		c.w.Write(c.out)
	}
}

// setting is the first number of the core's answer to ask, of that form, 0 for
// none
func (c *conversation) setting(ask, form string) (n int) {
	c.k.Feed([]byte(ask))
	fmt.Sscanf(string(c.k.Replies(nil)), form, &n)
	return n
}

// read answers a request to read the screen, or takes a size asked for
func (c *conversation) read(params string, final byte) string {
	st := c.k.State()
	starred := strings.HasSuffix(params, "*")
	f := strings.Split(strings.TrimSuffix(params, "*"), ";")
	n := func(i, def int) int {
		if i < len(f) {
			if v, err := strconv.Atoi(f[i]); err == nil && v > 0 {
				return v
			}
		}
		return def
	}
	switch {
	case final == 't' && params == "18":
		return fmt.Sprintf("\x1b[8;%d;%dt", st.Rows, st.Cols)
	case final == 't' && len(f) == 3 && f[0] == "8":
		c.k.Resize(n(2, int(st.Cols)), n(1, int(st.Rows)))
	case final == 't' && len(f) == 1 && n(0, 0) >= 24, final == '|' && starred:
		c.k.Resize(int(st.Cols), n(0, int(st.Rows)))
	case final == 'y' && starred:
		top, left, bottom, right := 0, 0, int(st.Rows), int(st.Cols)
		if c.setting("\x1b[?6$p", "\x1b[?6;%d$y") == 1 { // origin mode counts from the margins
			top = max(c.setting("\x1bP$qr\x1b\\", "\x1bP1$r%d;")-1, 0)
			left = max(c.setting("\x1bP$qs\x1b\\", "\x1bP1$r%d;")-1, 0)
		}
		row, sum := make([]core.Cell, st.Cols), 0
		for y := top + n(2, 1); y <= min(top+n(4, bottom), bottom); y++ {
			c.k.Rows(row, y-1, 1)
			for x := left + n(3, 1); x <= min(left+n(5, right), right); x++ {
				sum += int(max(row[x-1].Rune, ' ')) // xterm sums an erased cell as a space
			}
		}
		return fmt.Sprintf("\x1bP%d!~%04X\x1b\\", n(0, 0), sum&0xffff)
	}
	return ""
}

// played is a program on a terminal a core plays, its output fed as it comes
type played struct {
	in   io.WriteCloser
	mu   sync.Mutex
	c    *conversation
	last time.Time // when the program last wrote, or was sent keys
	done chan struct{}
}

// play runs argv on the terminal k plays, of k's size
func play(t *testing.T, k core.Core, argv ...string) *played {
	t.Helper()
	st := k.State()
	cmd := exec.Command("python3", append([]string{"-c", relay, fmt.Sprint(st.Cols), fmt.Sprint(st.Rows)}, argv...)...)
	cmd.Env = append(os.Environ(), "TERM=xterm", "LC_ALL=C.UTF-8")
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p := &played{in: in, c: &conversation{k: k, w: in}, last: time.Now(), done: make(chan struct{})}
	go func() {
		defer close(p.done)
		buf := make([]byte, 64<<10)
		for {
			n, err := out.Read(buf)
			p.mu.Lock()
			p.c.feed(buf[:n])
			p.last = time.Now()
			p.mu.Unlock()
			if err != nil {
				return
			}
		}
	}()
	t.Cleanup(func() {
		in.Close()
		cmd.Process.Kill()
		cmd.Wait()
	})
	return p
}

// esctestApart are what the core lacks that esctest's tests ask for, each by
// the bytes a test sends to ask: a failing test that sends none of them is
// the core's to fix. doc/todo.md owes each, or the contract sets it.
var esctestApart = [...]struct{ lacks, sends string }{
	{"attributes but the contract's: DA1, DA2, DECID, DECSCL", `\x1b\[>0?c|\x1bZ|\x1b\[0?c|\x1b\[6[1-4];1"p|\$q"p`},
	{"modes with nothing behind them here: a keyboard's, a printer's, a smooth scroll and a reversed screen", `\x1b\[(2|12|\?(4|5|18|19|35|42|60|67))\$p`},
	{"concealed text, which terminal's cell has no bit for", `\x1b\[8m`},
	{"colors in a space Xlib reads, not RGB", `(CIE[A-Za-z]+|TekHVC|rgbi):`},
	{"a foreground of its own as black as the one esctest sets", `\x1b\]110\x1b`},
	{"window operations, a front end's, and title modes", `\x1b\[([0-9]|1[0-79]|2[0-9])(;[0-9]*)*t|\x1b\[>[0-9;]*[tT]`},
	{"132 columns: DECCOLM, modes 40 and 41", `\x1b\[\?(3|40|41)([hl]|\$p)`},
}

// esctest's reset of the terminal before each test holds this once its
// controls are 7-bit, and ends so: what a test sent of its own lies between
// an end and the next reset
const (
	esctestReset    = "\x1b[!p\x1b[8;25;80t"
	esctestResetEnd = "\x1b]11;#ffffff\x1b\\"
)

// The esctest tests the core in Go fails are those that ask for what it
// lacks, each logged with what that is
func TestEsctestFailsOnlyWhatTheCoreLacks(t *testing.T) {
	script := os.Getenv("ESCTEST")
	if script == "" {
		t.Skip("no esctest: ESCTEST names its esctest.py")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 to run esctest")
	}
	log := filepath.Join(t.TempDir(), "log")
	p := play(t, vt.New(80, 25, 100), "python3", script, "--expected-terminal=xterm", "--xterm-checksum=334", "--max-vt-level=5",
		"--xterm-margin-opts=5", "--xterm-reverse-wrap=383", "--timeout=0.1", "--no-print-logs", "--logfile="+log)
	<-p.done
	data, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	tests := strings.Split(string(p.c.sent), esctestReset)[1:]
	var lacks [len(esctestApart)]*regexp.Regexp
	var used [len(esctestApart)]int
	for i, a := range esctestApart {
		lacks[i] = regexp.MustCompile(a.sends)
	}
	name, why, n, failed, passed := "", "", -1, false, 0
	judge := func() {
		if !failed {
			return
		}
		_, sent, _ := strings.Cut(tests[n], esctestResetEnd)
		for i, re := range lacks {
			if re.MatchString(sent) {
				used[i]++
				t.Logf("%s: lacks %s", name, esctestApart[i].lacks)
				return
			}
		}
		t.Errorf("%s fails: %s", name, why)
	}
	for _, l := range strings.Split(string(data), "\n") {
		switch {
		case strings.HasPrefix(l, "Run test: "):
			judge()
			name, why, failed = strings.TrimPrefix(l, "Run test: "), "", false
			if n++; n == len(tests) {
				t.Fatalf("esctest ran %s past the %d tests it reset the terminal for", name, len(tests))
			}
		case l == "Passed.":
			passed++
		case strings.HasPrefix(l, "*** TEST "):
			failed = true
		case failed && strings.TrimSpace(l) != "":
			why = strings.TrimSpace(l)
		}
	}
	judge()
	for i, k := range used {
		if k == 0 {
			t.Errorf("no test fails for want of %s: the core has it, or esctestApart asks for it wrong", esctestApart[i].lacks)
		}
	}
	t.Logf("%d of %d passed", passed, n+1)
}

// vttestWalk is the choices vttest's walk makes at each menu it meets: the
// tests of cursor moves, of the screen's features, of character sets and of
// double-size ones, the status and attribute reports, VT52 mode, the VT102
// edits, RIS and DECSTR; then out. vttestVT100 first sets a terminal that
// answers as more than a VT100 to be tested as one, as tmux answers.
var (
	vttestWalk  = []string{"1", "2", "3", "4", "6", "3", "4", "0", "7", "8", "10", "1", "3", "0", "0"}
	vttestVT100 = []string{"12", "4", "0"}
)

// vttestApart are the screens of the walk the core and tmux differ on, named
// by the choices to them and their place after, and why; vttest 2.7 (20230201)
var vttestApart = map[string]string{
	"1#2":   "the core has no 132 columns",
	"1#3":   "xterm and tmux clear the screen as DECCOLM leaves 132 columns, the core takes no DECCOLM; tmux breaks rows the core keeps",
	"1#4":   "as 1#3",
	"2#11":  "tmux homes DECSTBM to the screen's top in origin mode",
	"3#1":   "tmux's capture shows the British pound as the '#' that chose it",
	"6.3#1": "tmux reports the cursor as though origin mode were off",
	"6.4#1": "the core answers as a terminal of level 4, by the contract, tmux as a VT100",
	"7#1":   "the core has no VT52 mode",
	"7#2":   "the core has no VT52 mode",
	"7#3":   "the core has no VT52 mode",
	"7#4":   "the core has no VT52 mode",
}

// player is a terminal vttest's walk is played on
type player interface {
	quiet() []string // the screen once vttest waits, nil once it ended
	send(keys string)
}

// walk makes the choices first names, then plays vttestWalk: at each pause it
// takes the screen and presses return, at a menu it makes the walk's next
// choice, a submenu's after its menu's
func walk(p player, first []string) (names []string, screens [][]string) {
	for _, k := range first {
		p.quiet()
		p.send(k)
	}
	var path []string
	keys, n := vttestWalk, 0
	for range 500 {
		scr := p.quiet()
		if scr == nil {
			break
		}
		n++
		names, screens = append(names, fmt.Sprintf("%s#%d", strings.Join(path, "."), n)), append(screens, scr)
		if !slices.ContainsFunc(scr, func(l string) bool { return strings.Contains(l, "Enter choice number") }) {
			p.send("")
			continue
		}
		if len(keys) == 0 {
			break
		}
		if slices.ContainsFunc(scr, func(l string) bool { return strings.Contains(l, "VT100 test program") }) {
			path = path[:0]
		}
		path = append(path[:min(len(path), 1)], keys[0])
		p.send(keys[0])
		keys, n = keys[1:], 0
	}
	return names, screens
}

// vttestPause is how long vttest writes nothing at a pause
const vttestPause = 500 * time.Millisecond

// corePlayer is vttest on the core's terminal
type corePlayer struct{ p *played }

// graphics is DEC's special graphics as the core draws them, from '_' on:
// tmux's capture shows the byte that chose each
const graphics = "\u00a0◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·"

func (c corePlayer) quiet() []string {
	p := c.p
	for {
		p.mu.Lock()
		if time.Since(p.last) > vttestPause {
			scr := screen(p.c.k)
			p.mu.Unlock()
			for i, l := range scr {
				scr[i] = strings.Map(func(r rune) rune {
					if k := strings.IndexRune(graphics, r); k >= 0 {
						return '_' + rune(utf8.RuneCountInString(graphics[:k]))
					}
					return r
				}, l)
			}
			return scr
		}
		p.mu.Unlock()
		select {
		case <-p.done:
			return nil
		case <-time.After(vttestPause / 4):
		}
	}
}

func (c corePlayer) send(keys string) {
	c.p.mu.Lock()
	c.p.last = time.Now()
	c.p.mu.Unlock()
	io.WriteString(c.p.in, keys+"\r")
}

// tmuxPlayer is vttest in a tmux session of its own
type tmuxPlayer struct {
	t    *testing.T
	tmux func(args ...string) string
}

func (m tmuxPlayer) quiet() []string {
	for last, i := m.tmux("capture-pane", "-p", "-t", "vt"), 0; i < 100; i++ {
		time.Sleep(vttestPause)
		if m.tmux("display-message", "-p", "-t", "vt", "#{pane_dead}") == "1" {
			return nil
		}
		if now := m.tmux("capture-pane", "-p", "-t", "vt"); now != last {
			last = now
		} else if rows := strings.Split(now, "\n"); len(rows) > 0 {
			for len(rows) > 0 && rows[len(rows)-1] == "" {
				rows = rows[:len(rows)-1]
			}
			return rows
		}
	}
	m.t.Error("vttest in tmux never paused")
	return nil
}

func (m tmuxPlayer) send(keys string) {
	if keys != "" {
		m.tmux("send-keys", "-t", "vt", "-l", keys)
	}
	m.tmux("send-keys", "-t", "vt", "Enter")
}

// The screens vttest leaves at each pause of a walk through its tests are
// tmux's, but where vttestApart says why not
func TestVttestShowsWhatTmuxShows(t *testing.T) {
	vttest, err := exec.LookPath("vttest")
	if err != nil {
		t.Skip("no vttest")
	}
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 to run vttest on the core's terminal")
	}
	run, _ := tmuxServer(t)
	run("new-session", "-d", "-s", "vt", "-x", "80", "-y", "24", "env", "LC_ALL=C", vttest)
	run("set-option", "-t", "vt", "remain-on-exit", "on")
	var theirs, ours []string
	var want, got [][]string
	var wg sync.WaitGroup
	wg.Go(func() { theirs, want = walk(tmuxPlayer{t, run}, nil) })
	ours, got = walk(corePlayer{play(t, vt.New(80, 24, 100), "env", "LC_ALL=C", vttest)}, vttestVT100)
	wg.Wait()
	if !slices.Equal(ours, theirs) {
		t.Fatalf("the walk met these screens on the core and in tmux:\n%v\n%v", ours, theirs)
	}
	for i, name := range ours {
		why, apart := vttestApart[name]
		switch same := equalRows(got[i], want[i]); {
		case !same && !apart:
			t.Errorf("vttest's screen %s on the core:\n%s\nin tmux:\n%s", name, show(got[i]), show(want[i]))
		case same && apart:
			t.Errorf("vttest's screen %s is tmux's, though vttestApart says %s", name, why)
		}
	}
}

// tmuxLeft and tmuxRight are what the panes of a tmux on the core's terminal
// show, W its wait-for: the left one's lines scroll; the right one is filled,
// scrolls, and is edited between margins of its own
const (
	tmuxLeft = `for i in $(seq 24); do printf '\r\n%03d before' $i; done; W -S ready; W scroll
for i in $(seq 40); do printf '\r\n\033[3%dm%03d\033[0m scrolled 漢字 in the left pane' $((i % 8)) $i; sleep 0.02; done
sleep 600`
	tmuxRight = `printf right; W fill; printf '\033[44m\033[2J\033[3;5Hfilled 漢字'; W edit
for i in $(seq 30); do printf '\r\n%d in the right pane 漢字' $i; sleep 0.02; done
printf '\033[5;12r\033[5;1H\033M\033M\033Mup\033[8;3H\033[2Ladded\033[10;1H\033[M\033[12;1H\n\nend\033[r'
printf '\033[20;4H\033[0m\033[3Pcut\033[2@\033[21;9H\033[K\033[22;5H\033[J'; sleep 600`
)

// asVT220 is a core that answers primary device attributes as a VT220 with color
type asVT220 struct{ core.Core }

func (k asVT220) Replies(dst []byte) []byte {
	return bytes.ReplaceAll(k.Core.Replies(dst), []byte("\x1b[?64;6;21;22;28c"), []byte("\x1b[?62;22c"))
}

// tmux in a session of the core, told of level 4, scrolls a pane between side
// margins and fills one by DECFRA, and leaves the cells it leaves where it was
// told of a VT220 and so draws the pane again: but that DECFRA writes spaces
// where the other erases, which are drawn alike.
func TestTmuxLeavesTheSameScreenAtLevelFour(t *testing.T) {
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("no python3 to run tmux on the core's terminal")
	}
	type left struct {
		cells        []core.Cell
		state        core.State
		sent         string
		scroll, fill int // the bytes tmux wrote for each
	}
	draw := func(k core.Core, run func(args ...string) string, shell string) (l left) {
		pane := func(s string) []string { return []string{"sh", "-c", strings.ReplaceAll(s, "W ", shell+" wait-for ")} }
		argv := append([]string{"new-session", "-d", "-x", "80", "-y", "24"}, pane(tmuxLeft)...)
		argv = append(append(argv, ";", "set", "status", "off", ";", "split-window", "-h"), pane(tmuxRight)...)
		run(argv...)
		run("wait-for", "ready")
		p := play(t, k, append([]string{"env", "-u", "TMUX", "TERM=xterm-256color"}, append(strings.Fields(shell), "attach")...)...)
		drawn := func(shows string) int { // the bytes written once tmux has drawn that and is done
			for range 100 {
				time.Sleep(vttestPause / 4)
				if strings.Contains(strings.Join(corePlayer{p}.quiet(), "\n"), shows) {
					p.mu.Lock()
					defer p.mu.Unlock()
					return len(p.c.sent)
				}
			}
			t.Errorf("tmux never drew %q", shows)
			return 0
		}
		from := drawn("right")
		run("wait-for", "-S", "scroll")
		l.scroll = drawn("040") - from
		run("wait-for", "-S", "fill")
		l.fill = drawn("filled") - from - l.scroll
		run("wait-for", "-S", "edit")
		drawn("cut")
		p.mu.Lock()
		defer p.mu.Unlock()
		l.state, l.sent = k.State(), string(p.c.sent)
		l.cells = make([]core.Cell, l.state.Cols*l.state.Rows)
		k.Rows(l.cells, 0, int(l.state.Rows))
		for i := range l.cells {
			if c := &l.cells[i]; c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 {
				c.Rune = ' '
			}
		}
		return l
	}
	run, shell := tmuxServer(t)
	run220, shell220 := tmuxServer(t)
	var four, two left
	var wg sync.WaitGroup
	wg.Go(func() { four = draw(vt.New(80, 24, 100), run, shell) })
	wg.Go(func() { two = draw(asVT220{vt.New(80, 24, 100)}, run220, shell220) })
	wg.Wait()
	t.Logf("tmux writes %d bytes for 40 lines scrolled and %d for a pane filled, as a VT220 %d and %d", four.scroll, four.fill, two.scroll, two.fill)
	for _, by := range []string{`\x1b\[\d+;\d+s`, `\x1b\[32;[\d;]+\$x`} {
		if re := regexp.MustCompile(by); !re.MatchString(four.sent) || re.MatchString(two.sent) {
			t.Errorf("tmux draws by %s at level 4: %t, as a VT220: %t; want it at level 4 alone", by, re.MatchString(four.sent), re.MatchString(two.sent))
		}
	}
	if four.state != two.state {
		t.Errorf("tmux leaves at level 4 the state\n%+v\nas a VT220\n%+v", four.state, two.state)
	}
	for i, c := range four.cells {
		if w := two.cells[i]; c != w {
			t.Errorf("tmux leaves at level 4 the cell at %d, %d %+v, as a VT220 %+v", i%80, i/80, c, w)
		}
	}
}
