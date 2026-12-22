//go:build (linux || freebsd) && !alterm_nogui

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/window"
)

// xvfb starts an X server of the test's own, with no window manager, and makes
// it the display; a machine with none to start skips
func xvfb(t *testing.T) {
	t.Helper()
	path, err := exec.LookPath("Xvfb")
	if err != nil {
		t.Skip("no Xvfb to open a window on")
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	// -noreset: a server that starts over as its last client goes refuses the next
	cmd := exec.Command(path, "-displayfd", "3", "-noreset", "-screen", "0", "1280x800x24", "-nolisten", "tcp")
	cmd.ExtraFiles = []*os.File{w}
	err = cmd.Start()
	w.Close()
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	r.SetReadDeadline(time.Now().Add(10 * time.Second))
	number, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Skipf("Xvfb named no display: %v", err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(number))
	t.Setenv("LIBGL_ALWAYS_SOFTWARE", "1")
}

// In the window, the text a double press selects is the primary selection, and
// Ctrl+Shift+C's the clipboard, which another window pastes back through the X
// server; the paste command pastes the clipboard another window copied to the
// program shown; and the clipboard and the window's title are what that program
// sets them to
func TestTheWindowCopiesPastesAndTakesTheTitle(t *testing.T) {
	xvfb(t)
	xprop, err := exec.LookPath("xprop")
	if err != nil {
		t.Skip("no xprop to read a window's title with")
	}
	other, err := window.Open(window.Config{Title: "other", Font: atlas.Hack(), Cols: 20, Rows: 5})
	if err != nil {
		t.Skip(err)
	}
	defer other.Close()
	dir, err := os.MkdirTemp("", "alt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	shell, settings := filepath.Join(dir, "shell"), filepath.Join(dir, "alterm.toml")
	script := "#!/bin/sh\nprintf 'selectme\\n\\033]2;ready\\007'\nexec /bin/sh\n"
	if err := os.WriteFile(shell, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(fmt.Sprintf("shell = %q\n", shell)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // a test that fails leaves no server behind
		lines, _ := client.List(cfg)
		for _, l := range lines {
			if id, err := strconv.ParseUint(l[:strings.IndexByte(l, ':')], 10, 32); err == nil {
				client.Kill(cfg, uint32(id))
			}
		}
	})
	opened, ended := make(chan terminal.Terminal, 1), make(chan error, 1)
	go func() {
		ended <- client.Run(func() (terminal.Terminal, error) {
			term, err := openWindow()
			opened <- term
			return term, err
		}, cfg, client.Ask{New: true})
	}()
	term := <-opened
	if term == nil {
		t.Skip("no window opens")
	}
	titled := func(title string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if out, err := exec.Command(xprop, "-name", title, "_NET_WM_NAME").Output(); err == nil && strings.Contains(string(out), strconv.Quote(title)) {
				return
			}
		}
		t.Fatalf("no window is titled %q", title)
	}
	pasted := func(sel window.Selection, want string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
			other.Paste(sel)
			for wait := time.After(500 * time.Millisecond); ; {
				var ev terminal.Event
				select {
				case ev = <-other.Events():
				case <-wait:
				}
				if ev.Type == terminal.EventPaste && ev.Text == want {
					return
				}
				if ev.Type != terminal.EventFocus && ev.Type != terminal.EventResize {
					break
				}
			}
		}
		t.Fatalf("selection %d never pasted %q", sel, want)
	}
	titled("ready")
	for range 2 {
		for _, action := range []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionRelease} {
			term.PostEvent(terminal.Event{Type: terminal.EventMouse, MouseX: 2, MouseBtn: terminal.MouseBtnLeft, MouseAction: action})
		}
	}
	pasted(window.Primary, "selectme")
	press := func(ev terminal.Event) {
		ev.Type, ev.Report = terminal.EventKey, terminal.KeyReportFull
		term.PostEvent(ev)
	}
	press(terminal.Event{Key: terminal.KeyRune, Rune: 'c', Shifted: 'C', Modifiers: terminal.ModCtrl | terminal.ModShift})
	pasted(window.Clipboard, "selectme")
	paste := "printf '\\033]52;c;aGk=\\007\\033]2;pasted %s\\007' $((2+3))\n"
	other.Copy(window.Clipboard, paste)
	pasted(window.Clipboard, paste)
	press(terminal.Event{Key: terminal.KeyRune, Rune: 'b', Modifiers: terminal.ModCtrl})
	press(terminal.Event{Key: terminal.KeyRune, Rune: ']', Text: "]"})
	titled("pasted 5")
	pasted(window.Clipboard, "hi")
	for _, r := range "exit" {
		press(terminal.Event{Key: terminal.KeyRune, Rune: r, Text: string(r)})
	}
	press(terminal.Event{Key: terminal.KeyEnter})
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("the client ended with %v as its shell did", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the client went on past its shell's end")
	}
}
