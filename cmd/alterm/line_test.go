//go:build linux || freebsd

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
)

// prompted are the shells whose lines doc/shell.md has, with the file those stand in and what sets a prompt of two rows
var prompted = []struct{ name, file, prompt, args string }{
	{"bash", ".bashrc", "PS1='two\\n$ '\nHISTFILE=\n", `--noprofile --rcfile "$HOME/.bashrc" -i`},
	{"zsh", ".zshrc", "PS1=$'two\\n$ '\n", "-d -i"}, // with none of the machine's own files, which may ask something
	{"fish", ".config/fish/config.fish", "function fish_greeting; end\nfunction fish_prompt; printf 'two\\n$ '; end\n", "-i"},
}

// linesOf are doc/shell.md's blocks of lines for a shell: those by which it marks its prompts, and those by which its line
// is edited here
func linesOf(t *testing.T, shell string) (marks, edits string) {
	t.Helper()
	page, err := os.ReadFile("../../doc/shell.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range strings.Split(string(page), "```"+shell+"\n")[1:] {
		b, _, _ = strings.Cut(b, "```")
		if strings.Contains(b, "133;A") {
			marks = b
		} else if strings.Contains(b, "133;E") {
			edits = b
		}
	}
	if marks == "" || edits == "" {
		t.Fatalf("doc/shell.md has not both of the lines for %s", shell)
	}
	return marks, edits
}

// edited is a terminal over a client over a shell whose line is edited here
type editedIn struct {
	*outer
	t     *testing.T
	home  string
	cfg   config.Config
	ended <-chan error
}

func editsIn(t *testing.T, name, prompt, more, by string) *editedIn {
	t.Helper()
	i := 0
	for ; prompted[i].name != name; i++ {
	}
	sh := prompted[i]
	exe, err := exec.LookPath(sh.name)
	if err != nil {
		t.Skip(err)
	}
	home, err := os.MkdirTemp("", "alt") // no TempDir, in which fish may write as that is taken away
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	os.MkdirAll(filepath.Join(home, noManuals), 0o700)
	file := filepath.Join(home, sh.file)
	marks, edits := linesOf(t, sh.name)
	if out, _ := exec.Command(exe, "--version").Output(); sh.name == "fish" && !strings.Contains(string(out), " 3.") && !strings.Contains(string(out), " 4.0") && !strings.Contains(string(out), " 4.1.") && !strings.Contains(string(out), " 4.2") {
		marks = "" // which it says by itself from 4.3 on
	}
	if prompt == "" {
		prompt = sh.prompt
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err == nil {
		err = os.WriteFile(file, []byte(prompt+marks+edits+more), 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	cfg := own(t, fmt.Sprintf("export HOME=%s LC_ALL=C.UTF-8 TERM=xterm-256color; cd; unset ZDOTDIR XDG_CONFIG_HOME SSH_TTY EDITOR VISUAL; exec %s %s\n", home, exe, sh.args), // the last two have zsh take vi's keys
		"[line]\nedit = \""+by+"\"\n[strip]\nright = [{ text = \"<{mode} {keys}>\" }]\n")
	o, ended := nest(cfg, client.Ask{New: true})
	e := &editedIn{outer: o, t: t, home: home, cfg: cfg, ended: ended}
	e.is(map[string]string{"vi": "insert"}[by], "$ ")
	return e
}

// noManuals is what a fish has in its home once it has read all of the manual's pages: one that lacks it reads them as it starts,
// for seconds, and writes there as the test takes that away
const noManuals = ".local/share/fish/generated_completions"

// types has the terminal send keys, one right behind another, but for an escape, which with a key right behind it is Alt with
// that: the strip says that it came, on a machine with more to do too
func (e *editedIn) types(keys ...string) {
	commands := func(is bool) {
		for range 5000 {
			if _, strip := e.rows(); strings.Contains(strip, "<command ") == is {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	for _, k := range keys {
		if k == "\x1b" {
			commands(false)
		}
		if e.keys <- []byte(k); k == "\x1b" {
			commands(true)
		}
	}
}

// rows are those the terminal shows, to the last with anything in it, less the strip
func (e *editedIn) rows() (rows []string, strip string) {
	cells := make([]core.Cell, 80*24)
	e.mu.Lock()
	e.core.Rows(cells, 0, 24)
	e.mu.Unlock()
	for y := range 24 {
		var b strings.Builder
		for _, c := range cells[y*80 : (y+1)*80] {
			b.WriteRune(max(c.Rune, ' '))
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	strip, rows = rows[23], rows[:23]
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	return rows, strip
}

// is waits until the strip says a mode and the last rows are these
func (e *editedIn) is(mode string, want ...string) {
	e.t.Helper()
	var rows []string
	var strip string
	if len(want) > 0 {
		want = strings.Split(strings.Join(want, "\n"), "\n")
	}
	for range 500 {
		rows, strip = e.rows()
		at := max(len(rows)-len(want), 0)
		same := strings.Contains(strip, "<"+mode+" ") || mode == "" && !strings.Contains(strip, "<")
		for i, w := range want {
			same = same && at+i < len(rows) && strings.TrimRight(w, " ") == rows[at+i]
		}
		if same {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatalf("not in mode %q with %q last, but\n%s\n%s", mode, want, strings.Join(rows, "\n"), strip)
}

// has waits until a row shown has text in it
func (e *editedIn) has(text string) {
	e.t.Helper()
	for range 500 {
		if rows, strip := e.rows(); strings.Contains(strings.Join(rows, "\n")+strip, text) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	rows, strip := e.rows()
	e.t.Fatalf("no %q shown, but\n%s\n%s", text, strings.Join(rows, "\n"), strip)
}

// line is the row that the terminal's cursor is in
func (e *editedIn) line() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	cells := make([]core.Cell, 80)
	e.core.Rows(cells, int(e.core.State().CursorY), 1)
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(max(c.Rune, ' '))
	}
	return strings.TrimRight(b.String(), " ")
}

// The owner's day of a line: typed and changed, completed, taken from history and searched for, pasted, typed ahead,
// interrupted and undone to. Each is entered as it is shown, by which the shell's line and the one here are the same.
func TestALineIsEditedInARealShell(t *testing.T) {
	for i := range 2 * len(prompted) {
		sh, vi, name := prompted[i/2], "", prompted[i/2].name
		if i%2 == 1 { // as its own editor is in vi's mode
			vi, name = map[string]string{"bash": "set -o vi\n", "zsh": "bindkey -v; bindkey '^R' history-incremental-search-backward\n",
				"fish": "fish_vi_key_bindings; function fish_mode_prompt; end\n"}[name], name+" by vi's keys"
		}
		t.Run(name, func(t *testing.T) {
			e := editsIn(t, sh.name, sh.prompt+vi, "", "vi")
			step := func(name string, do func()) { t.Log(name); do() }
			step("typed and changed", func() {
				e.types("echo hello world")
				e.is("insert", "two", "$ echo hello world")
				e.types("\x1b", "b", "c", "i", "w", "there", "\x1b", "0")
				e.is("command", "$ echo hello there")
				e.types("\r")
				e.is("insert", "$ echo hello there", "hello there", "two", "$ ")
			})
			step("history by its keys", func() {
				e.types("echo two\r")
				e.is("insert", "two", "two", "$ ")
				e.types("\x1b[A")
				e.is("insert", "$ echo two")
				e.types("\x1b[A")
				e.is("insert", "$ echo hello there")
				e.types(" and more")
				e.is("insert", "$ echo hello there and more")
				if e.types("\x1b"); sh.name != "fish" { // which looks for what begins as the line does
					e.types("j")
					e.is("command", "$ echo two")
					e.types("k") // changed there, it stays so
				}
				e.is("command", "$ echo hello there and more")
				e.types("b", "D", "\r")
				e.is("insert", "$ echo hello there and", "hello there and", "two", "$ ")
			})
			step("completion", func() {
				for _, name := range []string{"aa", "ab"} {
					os.WriteFile(filepath.Join(e.home, name), nil, 0o600)
				}
				if err := os.MkdirAll(filepath.Join(e.home, "longname", "inner"), 0o700); err != nil {
					t.Fatal(err)
				}
				e.types("true; echo longn\t")
				e.is("shell", "$ true; echo longname/"+map[bool]string{true: "inner/"}[sh.name == "fish"]) // which suggests that
				e.types("i")
				e.is("insert", "$ true; echo longname/i")
				e.types("\t")
				e.is("shell", "$ true; echo longname/inner/")
				e.types("\x1b", "0", "d", "f", ";", "x")
				e.is("command", "$ echo longname/inner/") // what the shell put there is sent once it was shown
				e.types("\r")
				e.is("insert", "$ echo longname/inner/", "longname/inner/", "two", "$ ")
			})
			step("a list of what there is", func() {
				e.types("echo a\t", "\t")
				e.has("aa  ab")
				e.types("b") // to what the list left there: that is what runs
				e.is("insert")
				line := e.line()
				e.types("\r")
				e.is("insert", strings.TrimPrefix(line, "$ echo "), "two", "$ ")
			})
			step("an interrupt, undone", func() {
				e.types("echo not entered\x03")
				e.is("insert", "$ ")
				e.types("\x1b", "u")
				e.is("command", "$ echo not entered")
				e.types("0", "f", "n", "d", "w", "\r")
				e.is("insert", "$ echo entered", "entered", "two", "$ ")
			})
			step("a paste of rows", func() {
				e.types("\x1b[200~echo a\recho b\x1b[201~")
				e.is("insert", "$ echo a", "echo b")
				e.types("c")
				e.is("insert", "$ echo a", "echo bc")
				e.types("\x1b", "k", "x", "\r")
				e.is("insert", map[bool]string{true: "  "}[sh.name == "fish"]+"echo bc", "", "bc", "two", "$ ") // which indents it
			})
			step("a line that goes on", func() {
				on := map[string]string{"bash": "> ", "zsh": "quote> "}[sh.name]
				e.types("echo 'a\r")
				e.is("insert", strings.TrimSpace("$ echo 'a\n"+on))
				e.types("b'")
				e.is("insert", "$ echo 'a", on+"b'")
				e.types("\r")
				e.is("insert", "a", "b", "two", "$ ")
			})
			step("typed ahead", func() {
				e.types("sleep 0.5\r")
				e.is("", "$ sleep 0.5")
				e.types("echo ahead")
				e.is("insert", "$ echo ahead")
				e.types("\x1b", "b", "~", "\r")
				e.is("insert", "$ echo Ahead", "Ahead", "two", "$ ")
				e.types("sleep 0.3\r")
				e.is("", "$ sleep 0.3")
				e.types("echo one\recho t")
				e.is("insert", "$ echo t")
				e.types("wo\r")
				e.is("insert", "two", "two", "$ ")
			})
			step("a password and a question", func() {
				if sh.name == "fish" {
					e.types("read -s -P 'pass? ' x; read -P 'go on? ' y; echo $x$y\r")
				} else {
					e.types("printf 'pass? '; read -s x; printf '\\ngo on? '; read y; echo $x$y\r")
				}
				e.is("", "pass? ")
				e.types("secret")
				time.Sleep(100 * time.Millisecond)
				if rows, strip := e.rows(); strings.Contains(strings.Join(rows, "\n")+strip, "secret") || strings.Contains(strip, "<insert") {
					t.Fatalf("a password is shown, or edited: %q %q", rows, strip)
				}
				e.types("\r")
				e.is("", "go on? ")
				e.types("y\r")
				e.is("insert", "secrety", "two", "$ ")
			})
			step("a search of the shell's", func() {
				if sh.name == "fish" {
					return // whose pager is its own
				}
				e.types("\x12", "hello")
				e.is("shell")
				e.has("hello there and")
				e.types("\x1b", "0", "w", "D")
				e.is("command", "$ echo")
				e.types("a", " found\r")
				e.is("insert", "$ echo  found", "found", "two", "$ ")
			})
		})
	}
}

// fzf in the place of a shell's search has every key until an escape or its choice, and the line comes back with either
func TestALineComesBackFromAProgramsSearch(t *testing.T) {
	if _, err := exec.LookPath("fzf"); err != nil {
		t.Skip(err)
	}
	for name, more := range map[string]string{
		"bash": "__pick() { local l; l=$(printf 'echo one\\necho two\\n' | fzf --height 5 $PICK) && READLINE_LINE=$l READLINE_POINT=${#l}; }\nbind -x '\"\\C-r\": __pick'\n",
		"zsh":  "__pick() { local l; l=$(printf 'echo one\\necho two\\n' | fzf --height 5 ${=PICK}) && BUFFER=$l CURSOR=$#l; zle reset-prompt; }\nzle -N __pick; bindkey '^R' __pick\n",
	} {
		t.Run(name, func(t *testing.T) {
			for _, pick := range []string{"", "--no-mouse"} { // which shows no other sign that it has the terminal
				e := editsIn(t, name, "", "PICK='"+pick+"'\n"+more, "vi")
				e.types("abc", "\x12")
				e.has("2/2")
				e.types("tw")
				e.has("1/2")
				e.types("\x1b", "0", "~")
				e.is("command", "$ Abc")
				e.types("/")
				e.has("2/2")
				e.types("tw")
				e.has("1/2")
				e.types("\r")
				e.is("command", "$ echo two")
				e.types("A", "!", "\r")
				e.is("insert", "$ echo two!", "two!", "two", "$ ")
			}
		})
	}
}

// What F12 takes is a line of alterm's own form. Any other goes: none of it is read as a number, which zsh and bash may
// run a command for, or runs by itself.
func TestAShellTakesNoLineButAltermsOwn(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			e := editsIn(t, sh.name, "", "", "shell")
			for _, line := range []string{": a[$(touch${IFS}hit)] 2 ls", ": 1 a[$(touch${IFS}hit)] ls", ": 1 2+0 ls", ": -1 2 ls", ": 1+1 2 ls", ": 99999999999999999999 2 ls", ": 2 3 ls", ": 0 2 ls ls", "x: 0 2 ls",
				": 0 2", ": 0 16 $(touch${IFS}hit)", ": 0 12 `touch\\x20hit`", ": 0 5 l%2", ": 0 0", ":", "touch hit", "HISTSIZE 2 ls", ": HISTSIZE 2 ls", "é 1 2"} {
				e.types(line)
				e.has(line)
				e.types("\x1b[24;8~", "echo ", "clear\r")
				e.is("", "$ echo clear", "clear", "two", "$ ")
				if _, err := os.Stat(filepath.Join(e.home, "hit")); err == nil {
					t.Fatalf("%q ran as it was taken", line)
				}
			}
			e.types(": 5 9 echo%20ok\x1b[24;8~")
			e.has("$ echo ok")
		})
	}
}

// A line that is left is the shell's: another client finds it there, and its keys go on with it. Two at once have a
// line each, and the one entered is what runs.
func TestALineLeftIsFoundInTheShell(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			e := editsIn(t, sh.name, "", "", "vi")
			e.types("echo half a line")
			e.is("insert", "$ echo half a line")
			e.types("\x02c") // another tab, and back
			e.is("insert", "two", "$ ")
			if rows, _ := e.rows(); len(rows) != 2 {
				t.Errorf("the other tab shows %q", rows)
			}
			e.types("\x02p")
			e.is("insert", "$ echo half a line")
			e.types("\x02d")
			if err := <-e.ended; err != nil {
				t.Fatal(err)
			}
			join := func() *editedIn {
				o, ended := nest(e.cfg, client.Ask{})
				return &editedIn{outer: o, t: t, home: e.home, cfg: e.cfg, ended: ended}
			}
			a := join()
			a.is("insert", "$ echo half a line")
			a.types("\x1b", "b", "b", "d", "w", "i", "one ")
			a.is("insert", "$ echo half one line")
			b := join()
			b.has("$")
			b.types("\x15", "echo other")
			b.is("insert", "$ echo other")
			a.is("insert", "$ echo half one line")
			b.types("\r")
			b.is("insert", "$ echo other", "other", "two", "$ ")
			a.is("insert", "other", "two", "$ echo half one line") // at a prompt that no key of its had come
			a.types("\r")
			a.has("press again to run it")
			a.types("\r")
			b.is("insert", "$ echo half one line", "half one line", "two", "$ ")
		})
	}
}

// Of two clients at a prompt, both with the focus by what their terminals say, the one with no key there shows what the
// shell has and asks it nothing: a search of the other's goes on. What either enters is over in both, a line that the focus
// left behind too, and a key goes to what the other left there.
func TestALineEnteredByAnotherClientIsOver(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			a := editsIn(t, sh.name, "", "", "vi")
			o, ended := nest(a.cfg, client.Ask{})
			b := &editedIn{outer: o, t: t, home: a.home, cfg: a.cfg, ended: ended}
			b.is("insert", "$ ")
			both := func(rows ...string) {
				t.Helper()
				a.is("insert", rows...)
				b.is("insert", rows...)
			}
			a.types("echo half a line")
			a.is("insert", "$ echo half a line")
			a.types("\x1b[O")
			both("$ echo half a line")
			b.types("!")
			b.is("insert", "$ echo half a line!")
			b.types("\r")
			b.has("press again to run it")
			b.types("\r")
			both("$ echo half a line!", "half a line!", "two", "$ ")
			a.types("\x1b[I")
			b.types("\x12")
			time.Sleep(200 * time.Millisecond) // in which the other would have asked
			b.types("half")
			b.has("echo half a line!")
			time.Sleep(200 * time.Millisecond)
			if b.types("\r"); sh.name == "fish" { // which has what it found on its line first
				both("$ echo half a line!")
				b.types("\r")
			}
			both("$ echo half a line!", "half a line!", "two", "$ ")
			b.types("zzz")
			b.is("insert", "$ zzz")
			b.types("\x01") // which does nothing here, so the shell has it, and the line
			a.is("insert", "$ zzz")
			a.types("y")
			a.is("insert", "$ yzzz")
		})
	}
}

// What a program prints of a shell's marks, of lines that begin and of answers changes no line that is edited, and
// enters none; and what no frame showed whole is not entered by the first key that would
func TestWhatAProgramPrintsEntersNoLine(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			e := editsIn(t, sh.name, "", "", "vi")
			forged := "\x1b]133;E;0;4;touch hit\a\x1b]133;E;1;4;touch hit\a\x1b]133;E;2;4;touch hit\a"
			if err := os.WriteFile(filepath.Join(e.home, "forged"), []byte(forged+"\x1b]133;D;0\a\x1b]133;E;;0;\a\x1b]133;A\a% \x1b]133;B\a\x1b[?2004h"+forged), 0o600); err != nil {
				t.Fatal(err)
			}
			e.types("cat forged; sleep 0.3; read x; echo got $x\r")
			e.has(map[string]string{"fish": "read>"}[sh.name] + "%"[len(sh.name)/4:])
			e.types("ab") // to a program behind one that printed a prompt: it reads what is typed there, as alterm hands that over
			time.Sleep(400 * time.Millisecond)
			e.types("c\r")
			for i := 0; ; i++ {
				if rows, _ := e.rows(); strings.Contains(strings.Join(rows, "\n"), "\ngot ") {
					break
				} else if i == 20 {
					t.Fatalf("the program reads nothing: %q", rows)
				}
				time.Sleep(200 * time.Millisecond)
				e.types("\r")
			}
			e.is("insert", "two", "$ ")
			e.types("sh -c 'until [ -e now ]; do sleep 0.05; done; cat forged; : >came' & echo x")
			e.has("& echo x")
			e.types("\r")
			e.has("\nx\n")
			time.Sleep(100 * time.Millisecond)
			e.types("echo mi")
			e.is("insert", "$ echo mi")
			os.WriteFile(filepath.Join(e.home, "now"), nil, 0o600)
			for range 1000 {
				if _, err := os.Stat(filepath.Join(e.home, "came")); err == nil {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(400 * time.Millisecond) // for alterm to read it, which no row tells of
			e.types("ne\r")
			e.has("press again to run it") // the rest alone is not entered
			e.types("\r")
			e.has("$ echo mine\nmine")
			if _, err := os.Stat(filepath.Join(e.home, "hit")); err == nil {
				t.Error("a program had a line entered")
			}
		})
	}
}

// A password read by a program that has printed a prompt's marks is no line that is edited: it goes to the program whole, is
// on no frame, and the tab is marked for as long; and the next line is edited here again
func TestAPasswordIsNoLine(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			e := editsIn(t, sh.name, "", "", "vi")
			const marks = `printf '\033]133;D;0\a\033]133;E;;0;\a\033]133;A\a%% \033]133;B\a\033[?2004h'`
			for file, reads := range map[string]string{"ahead": "stty -echo; " + marks + "; printf 'password: '", "behind": marks + "; printf 'password: '; sleep 0.2; stty -echo"} {
				if err := os.WriteFile(filepath.Join(e.home, file), []byte(reads+"; read x; stty echo; echo; echo \"got [$x]\"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				e.types("sh ./" + file + "\r")
				e.has("password: ")
				time.Sleep(300 * time.Millisecond) // as a hand takes to come to it
				for i, k := range []string{"o", "p", "e", "n", " ", "0", "S"} {
					e.types(k)
					time.Sleep(20 * time.Millisecond)
					rows, strip := e.rows()
					if all := strings.Join(rows, "\n"); strings.Contains(all, "password: o") {
						t.Fatalf("%s: a password is shown:\n%s\n%s", file, all, strip)
					} else if i == 6 && !strings.Contains(strip, "* ") {
						t.Errorf("%s: the strip does not tell of it: %q", file, strip)
					}
				}
				e.types("\r")
				e.has("\ngot [open 0S]\n")
				e.is("insert", "two", "$ ")
				if _, strip := e.rows(); strings.Contains(strip, "* ") {
					t.Errorf("%s: and it tells of it still: %q", file, strip)
				}
				e.types("echo x", "\x7f", "y\r")
				e.is("insert", "$ echo y", "y", "two", "$ ")
			}
		})
	}
}

// A line longer than the pane, taken back by a redraw, and a paste with more rows than it has: Enter shows what was not
// shown, row by row, and with all of it seen enters it
func TestALineLargerThanThePaneIsShownWhole(t *testing.T) {
	for _, sh := range prompted {
		t.Run(sh.name, func(t *testing.T) {
			e := editsIn(t, sh.name, "", "", "vi")
			long := "echo " + strings.Repeat("abcdefghi ", 12)
			e.types(long)
			want := "$ " + long
			e.is("insert", want[:80], want[80:])
			e.types("\x0c")
			e.is("insert", want[:80], want[80:])
			if rows, _ := e.rows(); len(rows) > 3 {
				t.Errorf("behind a redraw there are %q", rows)
			}
			e.types("\x15")
			e.is("insert", "$ ")
			var text strings.Builder
			for i := range 60 {
				fmt.Fprintf(&text, "echo r%d >>rows\n", i)
			}
			e.types("\x1b[200~" + text.String() + "grep -c r rows\x1b[201~")
			e.is("insert", "grep -c r rows")
			for _, shows := range []string{"echo r0 >>rows", "echo r30 >>rows"} { // a key that would enter it shows what was not on the screen yet
				e.types("\r")
				e.has(shows)
				e.has("press again to run it")
			}
			if _, err := os.Stat(filepath.Join(e.home, "rows")); err == nil {
				t.Error("it is entered with part of it not shown")
			}
			e.types("\r")
			e.is("insert", "60", "two", "$ ")
		})
	}
}
