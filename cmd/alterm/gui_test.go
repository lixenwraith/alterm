//go:build (linux || freebsd) && !alterm_nogui

package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/window"
)

// xvfb starts an X server of the test's own, 1280 by 800 with no window manager, and
// makes it the display until end is called or the test ends; a machine with none skips
func xvfb(t *testing.T) (end func()) {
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
	end = sync.OnceFunc(func() { // terminated, it takes its socket and lock along
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	t.Cleanup(end)
	r.SetReadDeadline(time.Now().Add(10 * time.Second))
	number, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Skipf("Xvfb named no display: %v", err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(number))
	t.Setenv("LIBGL_ALWAYS_SOFTWARE", "1")
	return end
}

// windowOf runs a client in a window, showing a new session
func windowOf(t *testing.T, cfg config.Config) (terminal.Terminal, <-chan error) {
	t.Helper()
	opened, ended := make(chan terminal.Terminal, 1), make(chan error, 1)
	go func() {
		ended <- client.Run(func() (terminal.Terminal, error) {
			term, err := openWindow(cfg)
			opened <- term
			return term, err
		}, cfg, client.Ask{New: true})
	}()
	term := <-opened
	if term == nil {
		t.Skip("no window opens")
	}
	return term, ended
}

// press is a key pressed in a window, in full
func press(term terminal.Terminal, ev terminal.Event) {
	ev.Type, ev.Report = terminal.EventKey, terminal.KeyReportFull
	term.PostEvent(ev)
}

// The sizes the zoom steps through are those of all a window takes that its font draws
// in whole pixels: a strike's own, or a whole multiple of the one drawing it. The size a
// window opens at with no setting is the font's own.
func TestTheZoomsSizesAreThoseTheFontDrawsWhole(t *testing.T) {
	font := atlas.HackFamily()
	strikes := font.Strikes()
	least, face := strikes[0].Height, strikes[len(strikes)-1].Height
	var whole []int
	for size := least; size <= 4*face; size++ {
		if a, w, h := font.Cell(1, float64(size)); h == size && w%a.Width == 0 && h%a.Height == 0 && w/a.Width == h/a.Height {
			whole = append(whole, size)
		}
	}
	if own := config.Default().TextSize; !slices.Equal(whole, config.TextSizes[:]) || own != face {
		t.Errorf("the font draws %v whole, its own %d; the zoom steps through %v from %d", whole, face, config.TextSizes, own)
	}
}

// Of the faces the settings name, the first that does not open is told of by why and then
// its file's name; one that is no file, whose reading may never end, is not read
func TestAFontThatDoesNotOpenIsToldOf(t *testing.T) {
	dir := t.TempDir()
	there, pipe := filepath.Join(dir, "there.ttf"), filepath.Join(dir, "pipe.ttf")
	if err := os.WriteFile(there, []byte("no font"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ file, why, name string }{
		{there + "x", "no such file or directory", "there.ttfx"},
		{there, "font: ", "there.ttf"},
		{pipe, "no font file", "pipe.ttf"},
		{"/dev/zero", "no font file", "zero"},
	} {
		faces, err := fallback([]config.Font{{File: c.file}, {File: "/second"}})
		if len(faces) > 0 || err == nil || !strings.HasPrefix(err.Error(), "fallback_fonts: "+c.why) || !strings.HasSuffix(err.Error(), ": "+c.name) {
			t.Errorf("%s opens %d faces: %v", c.file, len(faces), err)
		}
	}
	if faces, err := fallback(nil); faces != nil || err != nil {
		t.Errorf("no font named: %v, %v", faces, err)
	}
}

// The window opens without a face the settings name that does not, and says so beside it
func TestTheWindowOpensWithoutAFontThatDoesNot(t *testing.T) {
	xvfb(t)
	cfg := config.Default()
	cfg.FallbackFonts = []config.Font{{File: "/nowhere.ttf"}}
	term, err := openWindow(cfg)
	if term == nil {
		t.Skip("no window opens")
	}
	term.Fini()
	if err == nil || !strings.HasSuffix(err.Error(), ": nowhere.ttf") {
		t.Errorf("beside the window it says %v", err)
	}
}

// Under a window manager each zoom step gives the grid its cell leaves of the window, of
// which a program inside is told once, and full screen the screen's, the window saying so
// until it is back. The X server going away ends the client alone: its session is the
// next one's, here nested.
func TestTheWindowZoomsFillsTheScreenAndLeavesItsSessions(t *testing.T) {
	end := xvfb(t)
	openbox, err := exec.LookPath("openbox")
	if err != nil {
		t.Skip("no openbox to manage the window")
	}
	manager := exec.Command(openbox, "--sm-disable")
	if err := manager.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		manager.Process.Kill()
		manager.Wait()
	})
	told := filepath.Join(t.TempDir(), "told")
	cfg := own(t, "echo the session goes on\ntrap 'stty size >>\""+told+"\"' WINCH\nstty size >>\""+told+"\"\nwhile :; do sleep 9 & wait; kill $!; done\n",
		"[chords]\nfullscreen = \"f11\"\n")
	term, ended := windowOf(t, cfg)
	var want []string
	sized := func(what string, cols, rows int) {
		t.Helper()
		want = append(want, fmt.Sprintf("%d %d", rows-1, cols)) // the strip has a row
		var got []string
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			text, _ := os.ReadFile(told)
			if got = strings.Split(strings.TrimSpace(string(text)), "\n"); len(got) >= len(want) {
				break
			}
		}
		time.Sleep(100 * time.Millisecond) // for one more to come
		text, _ := os.ReadFile(told)
		got = strings.Split(strings.TrimSpace(string(text)), "\n")
		if w, h := term.Size(); w != cols || h != rows || !slices.Equal(got, want) {
			t.Fatalf("%s: the grid is %d by %d, want %d by %d, and the program was told %q, want %q", what, w, h, cols, rows, got, want)
		}
	}
	sized("as it opened", 80, 24)
	key := func(r rune) { press(term, terminal.Event{Key: terminal.KeyRune, Rune: r, Modifiers: terminal.ModCtrl}) }
	for _, step := range []struct {
		key  rune
		size int
	}{{'=', 48}, {'=', 72}, {'=', 96}, {'0', 24}, {'-', 16}, {'-', 12}, {'=', 16}, {'0', 24}} {
		key(step.key)
		sized(fmt.Sprintf("a line of %d pixels", step.size), 80*12/(step.size/2), 24*24/step.size)
	}
	for _, full := range []bool{true, false} {
		press(term, terminal.Event{Key: terminal.KeyF11})
		cols, rows := 80, 24
		if full {
			cols, rows = 1280/12, 800/24
		}
		sized(fmt.Sprintf("full screen %v", full), cols, rows)
		if got := term.(client.Desktop).Fullscreen(); got != full {
			t.Errorf("full screen %v asked for: the window says %v", full, got)
		}
	}
	end()
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("the client ended with %v as the X server went", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the client went on past its X server's end")
	}
	next, left := nest(cfg, client.Ask{})
	next.shows(t, "the session goes on")
	next.keys <- []byte("\x02d")
	if err := <-left; err != nil {
		t.Errorf("the next client ended with %v", err)
	}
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
	term, ended := windowOf(t, own(t, "printf 'selectme\\n\\033]2;ready\\007'\nexec /bin/sh\n", ""))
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
	press(term, terminal.Event{Key: terminal.KeyRune, Rune: 'c', Shifted: 'C', Modifiers: terminal.ModCtrl | terminal.ModShift})
	pasted(window.Clipboard, "selectme")
	paste := "printf '\\033]52;c;aGk=\\007\\033]2;pasted %s\\007' $((2+3))\n"
	other.Copy(window.Clipboard, paste)
	pasted(window.Clipboard, paste)
	press(term, terminal.Event{Key: terminal.KeyRune, Rune: 'b', Modifiers: terminal.ModCtrl})
	press(term, terminal.Event{Key: terminal.KeyRune, Rune: ']', Text: "]"})
	titled("pasted 5")
	pasted(window.Clipboard, "hi")
	for _, r := range "exit" {
		press(term, terminal.Event{Key: terminal.KeyRune, Rune: r, Text: string(r)})
	}
	press(term, terminal.Event{Key: terminal.KeyEnter})
	select {
	case err := <-ended:
		if err != nil {
			t.Errorf("the client ended with %v as its shell did", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("the client went on past its shell's end")
	}
}
