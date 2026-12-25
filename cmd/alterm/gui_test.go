//go:build (linux || freebsd) && !alterm_nogui

package main

import (
	"bufio"
	"cmp"
	"fmt"
	"math/rand/v2"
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

// tools skips a test on a machine that lacks a program it drives its window with
func tools(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Skipf("no %s to drive the window with", name)
		}
	}
}

// managed has openbox manage the window open on the test's X server, whose id it returns: as
// it starts it takes a window that is there, and may miss one that opens. Its test has asked
// for openbox, and for xprop to ask it by.
func managed(t *testing.T) string {
	t.Helper()
	manager := exec.Command("openbox", "--sm-disable")
	if err := manager.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		manager.Process.Kill()
		manager.Wait()
	})
	return "0x" + strings.TrimSpace(says(t, "# 0x", "xprop", "-root", "_NET_CLIENT_LIST"))
}

// says waits until a program run says text, and returns what it says after that
func says(t *testing.T, text string, argv ...string) string {
	t.Helper()
	var out []byte
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		out, _ = exec.Command(argv[0], argv[1:]...).Output()
		if _, rest, ok := strings.Cut(string(out), text); ok {
			return rest
		}
	}
	t.Fatalf("%q says %q, never %q", argv, out, text)
	return ""
}

// windowOf runs a client in a window, showing a new session
func windowOf(t *testing.T, cfg config.Config) (terminal.Terminal, <-chan error) {
	t.Helper()
	terms, ended := windowsOf(t, cfg, 1)
	return terms[0], ended
}

// windowsOf runs n of them at once
func windowsOf(t *testing.T, cfg config.Config, n int) (terms []terminal.Terminal, ended <-chan error) {
	t.Helper()
	opened, ends := make(chan terminal.Terminal, n), make(chan error, n)
	for range n {
		go func() {
			ends <- client.Run(func() (terminal.Terminal, error) {
				term, err := openWindow(cfg)
				opened <- term
				return term, err
			}, cfg, client.Ask{New: true})
		}()
	}
	for range n {
		term := <-opened
		if term == nil {
			t.Skip("no window opens")
		}
		terms = append(terms, term)
	}
	return terms, ends
}

// press is a key pressed in a window, in full
func press(term terminal.Terminal, ev terminal.Event) {
	ev.Type, ev.Report = terminal.EventKey, terminal.KeyReportFull
	term.PostEvent(ev)
}

// The sizes the zoom steps through are those of all a window takes that its font draws in
// whole pixels of the display's, whatever its scale: a strike's own, or a whole multiple of
// the one drawing it. The size a window opens at with no setting is the font's own.
func TestTheZoomsSizesAreThoseTheFontDrawsWhole(t *testing.T) {
	font := atlas.HackFamily()
	strikes := font.Strikes()
	least, face := strikes[0].Height, strikes[len(strikes)-1].Height
	for _, density := range []float64{1, 110. / 96, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 3, 3.5} {
		var whole []int
		for size := least; float64(size) <= 4*float64(face)*density; size++ {
			if a, w, h := font.Cell(density, float64(size)/density); h == size && w%a.Width == 0 && h%a.Height == 0 && w/a.Width == h/a.Height {
				whole = append(whole, size)
			}
		}
		if steps := config.TextSizes(density); !slices.Equal(whole, steps) {
			t.Errorf("at %v of the display's pixels to one the font draws %v whole; the zoom steps through %v", density, whole, steps)
		}
	}
	if own := config.Default().TextSize; own != face {
		t.Errorf("the window opens at %d, the font's own size %d", own, face)
	}
}

// A font is the file it spells whole, which may hold a #, and where there is none the face
// numbered after its last #: that number goes on as it is, never made the first's, and
// what is no number leaves a path with no file
func TestAFontIsAFileFirstAndThenAFacesNumber(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.ttc", "b.ttc", "b.ttc#2"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type face struct {
		file   string
		number int
	}
	for spelled, want := range map[string]face{"a.ttc": {"a.ttc", 0}, "a.ttc#12": {"a.ttc", 12}, "a.ttc#65536": {"a.ttc", 65536},
		"b.ttc#1": {"b.ttc", 1}, "b.ttc#2": {"b.ttc#2", 0}, "b.ttc#2#1": {"b.ttc#2", 1},
		"a.ttc#": {"a.ttc#", 0}, "a.ttc#sc": {"a.ttc#sc", 0}, "a.ttc#-1": {"a.ttc#-1", 0}, "a.ttc#4294967296": {"a.ttc#4294967296", 0}} {
		file, number := faceAt(filepath.Join(dir, spelled))
		if got := (face{filepath.Base(file), number}); got != want || filepath.Dir(file) != dir {
			t.Errorf("%s is face %d of %s, want %+v", spelled, number, file, want)
		}
	}
}

// Of the faces the settings name, the first that does not open is told of by why and then
// its file's name; one that is no file, whose reading may never end, or past any font's
// size is not read
func TestAFontThatDoesNotOpenIsToldOf(t *testing.T) {
	dir := t.TempDir()
	there, huge, pipe := filepath.Join(dir, "there.ttf"), filepath.Join(dir, "huge.ttf"), filepath.Join(dir, "pipe.ttf")
	if err := cmp.Or(os.WriteFile(there, []byte("no font"), 0o600), os.WriteFile(huge, nil, 0o600), os.Truncate(huge, fontMost+1), syscall.Mkfifo(pipe, 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ font, why, name string }{
		{there + "x", "no such file or directory", "there.ttfx"},
		{there, "font: ", "there.ttf"},
		{there + "#7", "font: ", "there.ttf#7"},
		{huge, "no font file", "huge.ttf"},
		{pipe, "no font file", "pipe.ttf"},
		{"/dev/zero", "no font file", "zero"},
	} {
		faces, err := fallback([]string{c.font, "/second"})
		if len(faces) > 0 || err == nil || !strings.HasPrefix(err.Error(), "fallback_fonts: "+c.why) || !strings.HasSuffix(err.Error(), ": "+c.name) {
			t.Errorf("%s opens %d faces: %v", c.font, len(faces), err)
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
	cfg.FallbackFonts = []string{"/nowhere.ttf"}
	term, err := openWindow(cfg)
	if term == nil {
		t.Skip("no window opens")
	}
	term.Fini()
	if err == nil || !strings.HasSuffix(err.Error(), ": nowhere.ttf") {
		t.Errorf("beside the window it says %v", err)
	}
}

// watched is a window that keeps the last frame drawn in it
type watched struct {
	windowed
	drawn chan []terminal.Cell
}

func (w *watched) Flush(cells []terminal.Cell, width, height int) {
	select {
	case <-w.drawn:
	default:
	}
	w.drawn <- slices.Clone(cells)
	w.windowed.Flush(cells, width, height)
}

// A window goes with its client, which starts no guard for it and has nothing to say of one
func TestAWindowHasNoGuard(t *testing.T) {
	xvfb(t)
	open, opened, drawn := openWindow, false, make(chan []terminal.Cell, 1)
	defer func() { openWindow = open }()
	openWindow = func(cfg config.Config) (terminal.Terminal, error) {
		term, err := open(cfg)
		if opened = term != nil; !opened {
			return nil, err
		}
		return &watched{term.(windowed), drawn}, err
	}
	cfg := own(t, "echo a shell\nread -r _\n", "")
	cfg.Frontend = config.FrontendWindow
	ended := make(chan error, 1)
	go func() { ended <- show(cfg, client.Ask{New: true}) }()
	for rows := []string(nil); len(rows) == 0 || !strings.HasPrefix(rows[0], "a shell"); {
		select {
		case err := <-ended:
			if !opened {
				t.Skip("no window opens")
			}
			t.Fatalf("the client ended with %v", err)
		case cells := <-drawn:
			rows = rows[:0]
			for row := range slices.Chunk(cells, 80) {
				var b strings.Builder
				for _, c := range row {
					b.WriteRune(max(c.Rune, ' '))
				}
				rows = append(rows, strings.TrimRight(b.String(), " "))
			}
			if strip := rows[len(rows)-1]; strip != "" && strip != " 1" {
				t.Errorf("the strip shows %q", strip)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("the window shows %q", rows)
		}
	}
	parents, guards := processes(t)
	for _, guard := range guards {
		if parents[guard] == os.Getpid() {
			t.Error("the client in a window has a guard")
		}
	}
	client.Kill(cfg, 1)
	if err := <-ended; err != nil {
		t.Errorf("the client ended with %v", err)
	}
}

// Under a window manager each zoom step gives the grid its cell leaves of the window, of
// which a program inside is told once, and full screen the screen's, the window saying so
// until it is back. The X server going away ends the client alone: its session is the
// next one's, here nested.
func TestTheWindowZoomsFillsTheScreenAndLeavesItsSessions(t *testing.T) {
	tools(t, "openbox", "xprop")
	end := xvfb(t)
	told := filepath.Join(t.TempDir(), "told")
	cfg := own(t, "echo the session goes on\ntrap 'stty size >>\""+told+"\"' WINCH\nstty size >>\""+told+"\"\nwhile :; do sleep 9 & wait; kill $!; done\n",
		"[chords]\nfullscreen = \"f11\"\n")
	term, ended := windowOf(t, cfg)
	managed(t)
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

// An X server that ends as a client closes its window has the client end as at any close, its
// session going on, and the process it is in go on: a hundred windows, ten to a server that is
// told to end in the moment they are closed in
func TestAnXServerThatEndsAsAWindowClosesEndsNothingElse(t *testing.T) {
	const servers, windows = 10, 10
	cfg := own(t, "exec cat\n", "")
	for range servers {
		end := xvfb(t)
		terms, ended := windowsOf(t, cfg, windows)
		go end()
		for _, term := range terms {
			go func() {
				time.Sleep(rand.N(500 * time.Microsecond))
				term.PostEvent(terminal.Event{Type: terminal.EventClosed})
			}()
		}
		for range terms {
			select {
			case err := <-ended:
				if err != nil {
					t.Errorf("a client ended with %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("a client goes on past its window's close")
			}
		}
	}
	if left, err := client.List(cfg); len(left) != servers*windows {
		t.Errorf("of %d sessions %d go on, %v", servers*windows, len(left), err)
	}
}

// After a zoom the window's corner, dragged, stops at whole cells: its manager resizes it by
// the cell the zoom left, and nothing is black around the grid
func TestAnEdgeDraggedAfterAZoomStopsAtWholeCells(t *testing.T) {
	tools(t, "xdotool", "xwininfo", "openbox", "xprop")
	xvfb(t)
	term, _ := windowOf(t, own(t, "exec sleep 60\n", ""))
	id := managed(t)
	place := func(name string) (n int) {
		fmt.Sscan(says(t, name+":", "xwininfo", "-id", id), &n)
		return n
	}
	for _, line := range []int{48, 72} {
		press(term, terminal.Event{Key: terminal.KeyRune, Rune: '=', Modifiers: terminal.ModCtrl})
		says(t, fmt.Sprintf("resize increment: %d by %d", line/2, line), "xprop", "-id", id, "WM_NORMAL_HINTS")
		width, height := place("Width"), place("Height")
		x, y := place("Absolute upper-left X")+width-4, place("Absolute upper-left Y")+height+3 // the grip of the frame's corner
		drag := []string{"mousemove", strconv.Itoa(x), strconv.Itoa(y), "sleep", "0.1", "mousedown", "1", "sleep", "0.1"}
		for i := range 10 {
			drag = append(drag, "mousemove", strconv.Itoa(x+11*(i+1)), strconv.Itoa(y+9*(i+1)), "sleep", "0.02")
		}
		if err := exec.Command("xdotool", append(drag, "mouseup", "1", "sleep", "0.2")...).Run(); err != nil {
			t.Fatal(err)
		}
		if w, h := place("Width"), place("Height"); w == width || h == height || w%(line/2) != 0 || h%line != 0 {
			t.Errorf("a line of %d pixels: dragged from %d by %d the window is %d by %d, want another size of whole cells", line, width, height, w, h)
		}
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
