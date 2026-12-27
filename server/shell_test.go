//go:build linux || freebsd

package server

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// shells are those the README has lines for: where a test's settings go, how one is run on them,
// what is ahead of the README's lines, a prompt of two lines, and what is behind them, by which the
// shell writes to $own the status and the microseconds of each command as it has them itself
var shells = []struct {
	name, file, ahead, behind string
	argv                      []string
}{
	{"bash", ".bashrc", "PS1='two\\n$ '\n", `PS0+='${own:$((t0=${EPOCHREALTIME/./},0)):0}'
__own() { local s=$?; echo "$s $((t0 ? ${EPOCHREALTIME/./} - t0 : 0))" >> "$own"; t0=0; return "$s"; }
PROMPT_COMMAND=(__own "${PROMPT_COMMAND[@]}")
`, []string{"bash", "--noprofile", "--rcfile", "$HOME/.bashrc", "-i"}},
	{"zsh", ".zshrc", "PS1=$'two\\n$ '\n", `zmodload zsh/datetime
__ownt() { t0=$EPOCHREALTIME; }
__own() { local s=$?; printf '%d %.0f\n' $s $((t0 ? (EPOCHREALTIME - t0) * 1e6 : 0)) >> $own; t0=0; }
preexec_functions+=(__ownt); precmd_functions=(__own $precmd_functions)
`, []string{"zsh", "-i"}},
	{"fish", ".config/fish/config.fish", "function fish_greeting; end\nfunction fish_prompt; printf 'two\\n$ '; end\n", `function __own --on-event fish_postexec; set -l s $status; echo $s (math $CMD_DURATION x 1000) >> $own; end
`, []string{"fish", "-i"}},
}

// readmeLines are the lines that the README has for a shell
func readmeLines(t *testing.T, shell string) string {
	t.Helper()
	text, err := os.ReadFile("../README.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(text), "### A shell's lines\n")
	_, lines, ok := strings.Cut(section, "```"+shell+"\n")
	if lines, _, _ = strings.Cut(lines, "```"); !ok {
		t.Fatalf("the README has no lines for %s", shell)
	}
	return lines
}

// Each shell with the README's lines has the pane tell of a command as the shell has it itself: its
// status and its time, one that ends, fails or is interrupted, a pipeline and a line that wraps,
// and nothing new of an empty line. Its marks stand at the prompt, at the line typed and about the
// command's output; and another machine's word is told as long as what brought it is in front.
func TestAShellsLinesTellOfItsCommands(t *testing.T) {
	for _, sh := range shells {
		t.Run(sh.name, func(t *testing.T) {
			t.Parallel()
			exe, err := exec.LookPath(sh.name)
			if err != nil {
				t.Skip(err)
			}
			home := shortDir(t)
			own, lines := filepath.Join(home, "own"), readmeLines(t, sh.name)
			if out, _ := exec.Command(exe, "--version").Output(); sh.name == "fish" && regexp.MustCompile(`version (4\.([3-9]|\d\d)|[5-9])`).Match(out) {
				lines = "" // it needs none
			}
			file := filepath.Join(home, sh.file)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err == nil {
				err = os.WriteFile(file, []byte(sh.ahead+lines+sh.behind), 0o600)
			}
			if err != nil {
				t.Fatal(err)
			}
			argv := append([]string{"env", "-u", "ZDOTDIR", "-u", "XDG_CONFIG_HOME", "HOME=" + home, "own=" + own, "LC_ALL=C.UTF-8"}, sh.argv...)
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
			prompt := func(mark uint8, commands uint32) { // the shell says so, its command line empty
				t.Helper()
				for end := time.Now().Add(20 * time.Second); a.states[id].Mark != mark || a.states[id].Commands != commands; a.next(100 * time.Millisecond) {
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
				last = facts().Command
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
