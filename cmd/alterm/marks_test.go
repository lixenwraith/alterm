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
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
)

// Of a shell with doc/shell.md's lines what a command printed reaches the terminal's clipboard as the
// bytes between its marks, less the last line's end, and with no sign of the shell's own; and so does
// its command line. That of one that failed is gone to.
func TestWhatAShellsCommandPrintedIsCopied(t *testing.T) {
	page, err := os.ReadFile("../../doc/shell.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, sh := range []struct{ name, file, prompt, args string }{
		{"bash", ".bashrc", "PS1='two\\n$ '\n", `--noprofile --rcfile "$HOME/.bashrc" -i`},
		{"zsh", ".zshrc", "PS1=$'two\\n$ '\n", "-d -i"}, // with none of the machine's own files, which may ask something
		{"fish", ".config/fish/config.fish", "function fish_greeting; end\nfunction fish_prompt; printf 'two\\n$ '; end\n", "-i"},
	} {
		t.Run(sh.name, func(t *testing.T) {
			exe, err := exec.LookPath(sh.name)
			if err != nil {
				t.Skip(err)
			}
			_, lines, _ := strings.Cut(string(page), "```"+sh.name+"\n__alterm")
			if sh.name == "fish" {
				_, lines, _ = strings.Cut(string(page), "```fish\nfunctions")
				lines = "functions" + lines
			} else {
				lines = "__alterm" + lines
			}
			lines, _, ok := strings.Cut(lines, "```")
			if !ok {
				t.Fatal("doc/shell.md has no lines for it")
			}
			home := t.TempDir()
			file := filepath.Join(home, sh.file)
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err == nil {
				err = os.WriteFile(file, []byte(sh.prompt+lines), 0o600)
			}
			if err == nil {
				err = os.MkdirAll(filepath.Join(home, noManuals), 0o700)
			}
			if err != nil {
				t.Fatal(err)
			}
			cfg := own(t, fmt.Sprintf("export HOME=%s LC_ALL=C.UTF-8 TERM=xterm-256color; unset ZDOTDIR XDG_CONFIG_HOME EDITOR VISUAL; exec %s %s\n", home, exe, sh.args),
				"keys.nested = true\n[keys.shell]\noutput_copy = \"alt_e\"\ncommand_copy = \"alt_g\"\nfailed_prev = \"alt_c\"\n")
			o, _ := nest(cfg, client.Ask{New: true})
			o.shows(t, "$ ")
			copied := func(key, what, want string) { // asked for again until the command is done
				t.Helper()
				got := ""
				for end := time.Now().Add(10 * time.Second); got != want && time.Now().Before(end); {
					o.keys <- []byte(key)
					time.Sleep(20 * time.Millisecond)
					o.mu.Lock()
					b, _ := o.core.Clipboard(nil, core.SelClipboard)
					o.mu.Unlock()
					got = string(b)
				}
				if got != want {
					t.Errorf("%s: %q is copied, not %q", what, got, want)
				}
			}
			forty := ""
			for i := range 40 {
				forty += fmt.Sprintf("\n%d", i+1)
			}
			for _, c := range []struct{ line, out string }{
				{"echo hello there", "hello there"}, {`printf 'no end'`, "no end"}, {`printf 'a\n\n  b\nc%%'`, "a\n\n  b\nc%"}, {"seq 1 40", forty[1:]},
				{`printf '%080d' 7`, strings.Repeat("0", 79) + "7"}, {`printf '%079d' 7`, strings.Repeat("0", 78) + "7"}, {`printf 'é日本 \n'`, "é日本 "},
			} {
				o.keys <- []byte(c.line + "\r")
				copied("\x1be", c.line, c.out)
				copied("\x1bg", c.line, c.line)
			}
			o.keys <- []byte("sh -c 'exit 3'\r")
			copied("\x1bg", "a command that fails", "sh -c 'exit 3'")
			o.keys <- []byte("\x1be")
			o.shows(t, "it printed nothing")
			o.keys <- []byte("\r\r") // each of which has some shells say the status again
			time.Sleep(100 * time.Millisecond)
			o.keys <- []byte("\x1bc")
			o.shows(t, "exit 3 after ") // and so the server knows which command it was
			o.await(t, "the cursor on that command's prompt", func(k *vt.VT) bool {
				st := k.State()
				row := make([]core.Cell, 2*80)
				k.Rows(row, int(st.CursorY), 2)
				text := ""
				for _, c := range row {
					text += string(max(c.Rune, ' '))
				}
				return st.CursorX == 0 && strings.HasPrefix(text, "two") && strings.HasPrefix(text[80:], "$ sh -c 'exit 3'")
			})
		})
	}
}
