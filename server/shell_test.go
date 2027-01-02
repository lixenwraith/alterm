//go:build linux || freebsd

package server

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// noManuals is what a fish has in its home once it has read all of the manual's pages: one that lacks it reads them as it starts,
// for seconds, and holds the terminal meanwhile
const noManuals = ".local/share/fish/generated_completions"

// shells are those doc/shell.md has lines for: where a test's settings go, how one is run on them,
// what is ahead of doc/shell.md's lines, a prompt of two lines, and what is behind them, by which the
// shell writes to $own the status and the microseconds of each command as it has them itself
var shells = []struct {
	name, file, ahead, behind string
	argv                      []string
}{
	{"bash", ".bashrc", "PS1='two\\n$ '\nHISTCONTROL=ignoreboth\nset +H\n", `PS0+='${own:$((t0=${EPOCHREALTIME/./},0)):0}'
__own() { local s=$?; echo "$s $((t0 ? ${EPOCHREALTIME/./} - t0 : 0))" >> "$own"; t0=0; return "$s"; }
PROMPT_COMMAND=(__own "${PROMPT_COMMAND[@]}")
`, []string{"bash", "--noprofile", "--rcfile", "$HOME/.bashrc", "-i"}},
	{"zsh", ".zshrc", "PS1=$'two\\n$ '\nsetopt hist_ignore_space interactive_comments\nunsetopt bang_hist\n", `zmodload zsh/datetime
__ownt() { t0=$EPOCHREALTIME; }
__own() { local s=$?; printf '%d %.0f\n' $s $((t0 ? (EPOCHREALTIME - t0) * 1e6 : 0)) >> $own; t0=0; }
preexec_functions+=(__ownt); precmd_functions=(__own $precmd_functions)
`, []string{"zsh", "-d", "-i"}}, // with none of the machine's own files, which may ask something
	{"fish", ".config/fish/config.fish", "function fish_greeting; end\nfunction fish_prompt; printf 'two\\n$ '; end\n", `function __own --on-event fish_postexec; set -l s $status; echo $s (math $CMD_DURATION x 1000) >> $own; end
`, []string{"fish", "-i"}},
}

// Each command that a mark is found of has the time it took, whatever commands and resizes came
// between, and its end is found as a failed one's where it is one: in a history of any size, in one
// that lost lines by ED 3, and in the session that a hand-over makes. A D that ended none has no
// time. The times held are bounded by the session's lines.
func TestEachCommandFoundHasTheTimeItTook(t *testing.T) {
	const a, b, c = "\x1b]133;A\a", "\x1b]133;B\a", "\x1b]133;C\a"
	for seed := range uint64(60) {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 52))
			start, programs := fakes(1)
			s := newServer(config.Config{History: []int{0, 5, 60, 3000}[r.IntN(4)]}, nil, nil)
			s.start = start
			ss, err := s.open(&wire.Attach{Cols: 20, Rows: 5}, nil)
			if err != nil {
				t.Fatal(err)
			}
			v, _, _ := ss.join(s.newConn(nil), &wire.Attach{Cols: 20, Rows: 5}, true)
			ss.typist.Store(v)
			f := <-programs
			defer f.Close()
			f.state = pty.State{Terminal: 9, Pid: 9}
			all, trace, running, n, peak := map[uint32]took{}, "", false, uint32(0), 0
			write := func(in string) {
				f.write(in)
				trace += in
			}
			begins := func() string {
				if n++; running {
					is := all[n-1]
					is.Took = time.Now().UnixNano() - is.Began
					all[n-1] = is
				}
				all[n], running = took{Began: time.Now().UnixNano()}, true
				return c
			}
			ends := func(status int) string {
				if running {
					is := all[n]
					is.Took = time.Now().UnixNano() - is.Began
					all[n], running = is, false
				}
				if status < 0 {
					return ""
				}
				return fmt.Sprintf("\x1b]133;D;%d\a", status)
			}
			check := func(ss *session, how string) {
				t.Helper()
				top := ss.state.Lines
				var failed, want []wire.Spot
				for kind := core.MarkOutput; kind <= core.MarkFailed; kind++ {
					for at := (wire.Spot{Row: -int(ss.state.History), X: -1}); ; {
						m := ss.mark(&wire.Mark{Session: ss.id, Kind: kind, Lines: top, From: at})
						if !m.Found {
							break
						}
						at = m.First
						is, _ := ss.core.Mark(kind, at.Row, at.X-1, false)
						if got := (took{m.Began, m.Took}); got != all[is.Command] || is.Command != 0 && got.Began == 0 {
							t.Fatalf("seed %d: %s behind %q command %d, whose mark %d is at %v, is told as %+v, and was %+v", seed, how, trace, is.Command, kind, at, got, all[is.Command])
						}
						if kind == core.MarkFailed {
							failed = append(failed, at)
						} else if kind == core.MarkEnd && is.Command != 0 && m.Status > 0 {
							want = append(want, at)
						}
					}
				}
				if !slices.Equal(failed, want) {
					t.Fatalf("seed %d: %s behind %q the ends of commands that failed are found at %v, and are at %v", seed, how, trace, failed, want)
				}
				// The list grows by half, once the commands it has none of any more are let go of
				peak = max(peak, int(ss.state.History+ss.state.Rows))
				if held := len(ss.times.All); held > 2*peak+16 {
					t.Fatalf("seed %d: %d times are held, of %d lines at most", seed, held, peak)
				}
			}
			for range 20 + r.IntN(200) {
				switch r.IntN(12) {
				case 0, 1, 2, 3, 4, 5:
					write(a + "$ " + b + "command\r\n" + begins())
					time.Sleep(time.Duration(r.IntN(5)) * 700 * time.Millisecond)
					write(strings.Repeat("output\r\n", r.IntN(8)))
					time.Sleep(time.Duration(r.IntN(2)) * time.Second)
					write(ends(r.IntN(3)))
				case 6: // an empty line, and Ctrl+C at the prompt
					write(ends(r.IntN(256)) + a + "$ " + b + "\r\n")
				case 7: // no D, a prompt in its place
					write(a + "$ " + b + "x\r\n" + begins())
					time.Sleep(time.Second)
					ends(-1)
					write(a)
				case 8: // some in a read
					for in, k := "", 1+r.IntN(9); ; k-- {
						if in += a + b + "\r\n" + begins(); k == 0 {
							write(in)
							break
						}
						in += "x\r\n" + ends(k&1)
					}
				case 9, 10:
					v.c.mu.Lock()
					v.c.views[ss.id] = v
					v.c.mu.Unlock()
					cols, rows := 2+r.IntN(40), 1+r.IntN(12)
					ss.resize(v, cols, rows)
					trace += fmt.Sprintf("<%d by %d>", cols, rows)
				case 11:
					if r.IntN(4) == 0 {
						write("\x1b[3J")
					}
				}
				check(ss, "a session")
			}
			k, err := newChest()
			if err != nil {
				t.Fatal(err)
			}
			defer k.Close()
			l := &list{Version: listVersion}
			ss.leave(v)
			if err := s.save(l, k); err != nil {
				t.Fatal(err)
			}
			made, err := rebuild(config.Default(), l, k)
			if err != nil {
				t.Fatal(err)
			}
			check(made.sessions[ss.id], "one handed on")
		})
	}
}

// A pane tells that a command of its shell's ended with no client attached, and that one of those
// failed, until one is
func TestAPaneTellsThatACommandEndedUnseen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const a, c = "\x1b]133;A\a", "\x1b]133;C\a"
		ss, f := alone(t)
		var v *view
		for _, s := range []struct {
			in            string
			ended, failed bool
			attached      bool
		}{
			{a, false, false, false}, {c, false, false, false}, {"out", false, false, false}, {"\x1b]133;D;0\a" + a, true, false, false},
			{"\x1b]133;D;3\a" + a, true, false, false}, // it ends none
			{c + "\x1b]133;D;3\a" + a, false, false, true}, {c, false, false, false}, {a, true, false, false},
			{"\x1b[3J", false, false, true}, {c + "\x1b]133;D;3\a" + a + "\r\n" + c + "\x1b]133;D;0\a" + a + c, true, true, false},
			{"\x1b]133;D;0\a", true, true, false}, {"", false, false, true}, {c + "\x1b]133;D;1\a\x1b[2J" + a, true, true, false},
			{c + "\x1b]133;D;7\a" + a, false, false, true}, {"\r\n" + c + "\x1b]133;D;0\a" + a + "\r\n" + c + "\x1b]133;D;0\a" + a, true, false, false},
		} {
			if s.attached {
				v, _, _ = ss.join(ss.srv.newConn(nil), &wire.Attach{Cols: 20, Rows: 5}, false)
			}
			f.write(s.in)
			if s.attached {
				ss.drop(v)
			}
			if p := ss.asked().Pane; p.Ended != s.ended || p.Failed != s.failed {
				t.Errorf("%q: a command ended unseen: %v, and failed: %v", s.in, p.Ended, p.Failed)
			}
			if time.Sleep(2 * lookNext); ss.pane.Ended != s.ended || ss.pane.Failed != s.failed {
				t.Errorf("%q: the tree tells that one ended: %v, and failed: %v", s.in, ss.pane.Ended, ss.pane.Failed)
			}
		}
		f.Close()
	})
}

// linesFor are the lines that doc/shell.md has for a shell
func linesFor(t *testing.T, shell string) string {
	t.Helper()
	text, err := os.ReadFile("../doc/shell.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(text), "## A shell's lines\n")
	_, lines, ok := strings.Cut(section, "```"+shell+"\n")
	if lines, _, _ = strings.Cut(lines, "```"); !ok {
		t.Fatalf("doc/shell.md has no lines for %s", shell)
	}
	return lines
}

// Each shell with doc/shell.md's lines has the pane tell of a command as the shell has it itself: its
// status, its time and its line, one that ends, fails or is interrupted, a pipeline and a line that
// wraps, and nothing new of an empty line; and by doc/shell.md's lines none that it was told to forget.
// Its marks stand at the prompt, at the line typed and about the command's output; and another
// machine's word is told as long as what brought it is in front.
func TestAShellsLinesTellOfItsCommands(t *testing.T) {
	for _, sh := range shells {
		t.Run(sh.name, func(t *testing.T) {
			t.Parallel()
			exe, err := exec.LookPath(sh.name)
			if err != nil {
				t.Skip(err)
			}
			home := shortDir(t)
			own, lines := filepath.Join(home, "own"), linesFor(t, sh.name)
			if out, _ := exec.Command(exe, "--version").Output(); sh.name == "fish" && regexp.MustCompile(`version (4\.([3-9]|\d\d)|[5-9])`).Match(out) {
				lines = "" // it needs none
			}
			forgets := lines != ""
			file := filepath.Join(home, sh.file)
			os.MkdirAll(filepath.Join(home, noManuals), 0o700)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err == nil {
				err = os.WriteFile(file, []byte(sh.ahead+lines+sh.behind), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			argv := append([]string{"env", "-u", "ZDOTDIR", "-u", "XDG_CONFIG_HOME", "-u", "EDITOR", "-u", "VISUAL", "HOME=" + home, "own=" + own, "LC_ALL=C.UTF-8"}, sh.argv...)
			for i := range argv {
				argv[i] = strings.Replace(argv[i], "$HOME", home, 1)
			}
			a := dial(t, serve(t, config.Default(), nil), true)
			a.send(&wire.Attach{Cols: 40, Rows: 12, Dir: home, Argv: argv})
			id := a.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok }).(*wire.Attached).Session
			facts := func() *wire.Facts {
				a.send(&wire.Look{Session: id})
				return a.until("the facts", func(m wire.Message) bool { _, ok := m.(*wire.Facts); return ok }).(*wire.Facts)
			}
			find := func(kind uint8, back bool, y, x int) wire.Spot {
				t.Helper()
				a.send(&wire.Mark{Session: id, Kind: kind, Back: back, Lines: a.states[id].Lines, From: wire.Spot{Row: y, X: x}})
				f := a.until("a mark's answer", isFound).(*wire.Found)
				if !f.Found {
					t.Fatalf("no mark %d from %d, %d, back %v; the screen is\n%s", kind, y, x, back, a.text(id))
				}
				return f.First
			}
			prompt := func(mark uint8, commands uint32) { // the shell says so, its command line empty and open to a paste
				t.Helper()
				ready := func() bool { // zsh takes a paste as one only from behind its prompt on
					st := a.states[id]
					return st.Mark == mark && st.Commands == commands && (mark != core.MarkLine || st.Modes&core.ModeBracketedPaste != 0)
				}
				for end := time.Now().Add(20 * time.Second); !ready(); a.next(100 * time.Millisecond) {
					if a.eof || time.Now().After(end) {
						t.Fatalf("waited for mark %d behind %d commands; the state is %+v and the screen\n%s", mark, commands, a.states[id], a.text(id))
					}
				}
			}
			types := func(text string) { // and Enter behind it, which a paste has not
				a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventPaste, Text: text}})
				a.send(key(id, terminal.KeyEnter, 0))
			}
			prompt(core.MarkLine, 0)
			if f := facts(); f.Command != (wire.Command{Mark: core.MarkLine, Status: -1}) || f.Dir != home || f.Host != "" {
				t.Errorf("at its first prompt the pane is told of as %+v", f.Pane)
			}
			long := strings.Repeat("wrapped ", 9)
			var n uint32
			var last wire.Command
			for _, c := range []struct {
				line, out string
				status    int
				least     time.Duration
			}{
				{"echo hello", "hello", 0, 0}, {"sh -c 'exit 3'", "", 3, 0}, {"sleep .3", "", 0, 300 * time.Millisecond}, {"", "", 0, 0},
				{"echo one | sh -c 'cat; exit 4'", "one", 4, 0}, {"sh -c 'sleep 9'", "^C", 128 + 2, 100 * time.Millisecond}, {"echo " + long, strings.TrimSpace(long), 0, 0},
				{"printf unended", "unended", 0, 0},
			} {
				at := find(core.MarkLine, true, 1<<20, 0)
				if row := strings.Split(a.text(id), "\n"); at.X != 2 || !strings.HasPrefix(row[at.Row], "$") || row[at.Row-1] != "two" || find(core.MarkPrompt, true, at.Row, 0) != (wire.Spot{Row: at.Row - 1}) {
					t.Errorf("ahead of %q the command line is marked at %v of\n%s", c.line, at, a.text(id))
				}
				types(c.line)
				if c.line == "" {
					a.shows(id, "$\ntwo\n$")
					if got := facts().Command; got != last {
						t.Errorf("an empty line has the last command told as %+v, for %+v", got, last)
					}
					continue
				}
				n++
				if c.out == "^C" {
					prompt(core.MarkOutput, n)
					time.Sleep(2 * c.least) // a shell may time it from later on
					a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'c', Modifiers: terminal.ModCtrl}})
				}
				prompt(core.MarkLine, n)
				told := facts()
				if last = told.Command; told.Line != c.line {
					t.Errorf("the line %q is told as %q", c.line, told.Line)
				}
				b, _ := os.ReadFile(own)
				var status, us int
				all := strings.Split(strings.TrimSpace(string(b)), "\n")
				fmt.Sscan(all[len(all)-1], &status, &us)
				if took := time.Duration(us) * time.Microsecond; last.Status != c.status || status != c.status || took < c.least ||
					(time.Duration(last.Took)-took).Abs() > 150*time.Millisecond || // each mark is timed as it is read
					time.Since(time.Unix(0, last.Began)) > time.Minute {
					t.Errorf("%q ended %d after %v, by the shell, and is told as %+v", c.line, status, took, last)
				} else {
					t.Logf("%-24.24q %3d: %9v by the shell, %9v told", c.line, status, took, time.Duration(last.Took).Round(time.Microsecond))
				}
				from := find(core.MarkOutput, true, 1<<20, 0)
				to := find(core.MarkEnd, false, from.Row, from.X-1)
				var out strings.Builder
				for y, row := range strings.Split(a.text(id), "\n") {
					row = fmt.Sprintf("%-40s", row)
					if y >= from.Row && y <= to.Row {
						first, end := 0, len(row)
						if y == from.Row {
							first = from.X
						}
						if y == to.Row {
							end = to.X
						}
						out.WriteString(row[first:max(end, first)])
					}
				}
				got := strings.Join(strings.Fields(out.String()), " ")
				if sh.name == "zsh" && c.out == "unended" { // zsh's own sign for that comes ahead of its hooks
					got = strings.TrimRight(got, "#%")
				}
				if got != c.out {
					t.Errorf("between the marks of %q is %q, want %q, from %v to %v of\n%s", c.line, got, c.out, from, to, a.text(id))
				}
			}
			// Any line is told as it was typed, but one behind a space where doc/shell.md's lines are what tells
			words := []string{"a", "é漢", "'q  \"q'", `"d 'd"`, `\;`, `\\`, "%41", "$HOME", "$'\\t'", "\t", "  ", ";:", "&& :", "| :", "~", "*", "# c", "'\n'", `"\\"`, "👍🏽", "e\u0301"}
			rng := rand.New(rand.NewPCG(4, 133))
			for i := range 30 {
				line := ": " + strconv.Itoa(i)
				for range rng.IntN(8) {
					w := words[rng.IntN(len(words))]
					if sh.name == "fish" && (w[0] == '$' && w[1] == '\'' || w == "\t") {
						continue // which has no such quotes, and pastes no tab
					}
					line += " " + w
				}
				want := line
				if i%5 == 4 { // by a key, as fish takes the space from a paste
					if want = " " + line; forgets {
						want = ""
					}
					a.send(&wire.Input{Session: id, Event: terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: ' '}})
				}
				types(line)
				n++
				prompt(core.MarkLine, n)
				if got := facts().Line; got != want {
					t.Errorf("the line %q is told as %q, want %q", line, got, want)
				}
			}
			types(`sh -c 'printf "\033]7;file://far.lan/srv\007th%s" ere; read x'`)
			a.shows(id, "there")
			if f := facts(); f.Dir != "/srv" || f.Host != "far.lan" || f.Mark != core.MarkOutput {
				t.Errorf("with a shell on another machine in front the pane is told of as %+v", f.Pane)
			}
			types("")
			prompt(core.MarkLine, n+1)
			if f := facts(); f.Dir != home || f.Host != "" {
				t.Errorf("with that gone the pane is in %s of %q", f.Dir, f.Host)
			}
			types("echo $ALTERM_SESSION in")
			a.shows(id, strconv.Itoa(int(id))+" in\n")
		})
	}
}
