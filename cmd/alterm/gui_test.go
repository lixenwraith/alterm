//go:build (linux || freebsd) && !alterm_nogui

package main

import (
	"bufio"
	"cmp"
	"encoding/binary"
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
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/glyph"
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
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("TERMINAL_WINDOW", "")
	t.Setenv("LIBGL_ALWAYS_SOFTWARE", "1")
	return end
}

// swaying starts a compositor of the test's own, whose screen of 1280 by 800 pixels is at a scale and no machine's, and
// makes it the display until end is called or the test ends, a window of alterm's at its first pixel, or with tiled as
// large as the screen. A keyboard is there, by which one has the focus. A machine that lacks one of its programs skips.
func swaying(t *testing.T, scale float64, tiled bool) (end func()) {
	t.Helper()
	tools(t, "sway", "swaymsg", "grim", "wtype", "wl-copy", "wl-paste")
	dir, err := os.MkdirTemp("", "alt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	conf := fmt.Sprintf("output HEADLESS-1 mode 1280x800 position 0 0 scale %v\ndefault_border none\nxwayland disable\n", scale)
	if !tiled {
		conf += "for_window [app_id=alterm] floating enable, move position 0 0\n"
	}
	at, sock := filepath.Join(dir, "wayland-1"), filepath.Join(dir, "sway.sock")
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, is := range map[string]string{"DISPLAY": "", "WAYLAND_DISPLAY": "", "TERMINAL_WINDOW": "", "SWAYSOCK": sock, "LIBGL_ALWAYS_SOFTWARE": "1"} {
		t.Setenv(name, is)
	}
	cmd := exec.Command("sway", "-c", filepath.Join(dir, "config"))
	cmd.Env = append(slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "DISPLAY=") || strings.HasPrefix(v, "WAYLAND_DISPLAY=")
	}), "XDG_RUNTIME_DIR="+dir, "WLR_BACKENDS=headless", "WLR_RENDERER=pixman", "WLR_LIBINPUT_NO_DEVICES=1")
	if err := cmd.Start(); err != nil {
		t.Skip(err)
	}
	end = sync.OnceFunc(func() {
		cmd.Process.Signal(syscall.SIGTERM)
		cmd.Wait()
	})
	t.Cleanup(end)
	for by := time.Now().Add(10 * time.Second); exec.Command("swaymsg", "-t", "get_version").Run() != nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(by) {
			t.Skip("sway did not start")
		}
	}
	t.Setenv("WAYLAND_DISPLAY", at)
	keyboard := exec.Command("wtype", "-s", "600000")
	if err := keyboard.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		keyboard.Process.Kill()
		keyboard.Wait()
	})
	says(t, "keyboard", "swaymsg", "-r", "-t", "get_inputs")
	return end
}

// onEach runs a test on an X server with these tools and on a compositor, as far as the machine has them
func onEach(t *testing.T, test func(t *testing.T, on *stage), x11 ...string) {
	t.Run("X11", func(t *testing.T) {
		tools(t, x11...)
		test(t, &stage{end: xvfb(t)})
	})
	t.Run("Wayland", func(t *testing.T) { test(t, &stage{wayland: true, end: swaying(t, 1, false)}) })
}

// stage is the display that a test opens its windows on, its own, which end ends; and on X11 the window of another
// program, once the test asked for that
type stage struct {
	wayland bool
	end     func()
	other   *window.Window
}

// beside opens the window of another program that holds selections, which Wayland has programs without one do
func (on *stage) beside(t *testing.T) {
	t.Helper()
	if on.wayland {
		return
	}
	other, err := window.Open(window.Config{Title: "other", Font: atlas.Hack(), Cols: 20, Rows: 5})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(other.Close)
	on.other = other
}

// primary is what wl-copy and wl-paste are told of a selection
func primary(sel window.Selection) (args []string) {
	if sel == window.Primary {
		args = []string{"--primary"}
	}
	return args
}

// holds has the other program put a text on a selection
func (on *stage) holds(t *testing.T, sel window.Selection, text string) {
	t.Helper()
	if !on.wayland {
		on.other.Copy(sel, text)
		return
	}
	copies := exec.Command("wl-copy", append(primary(sel), "--type", "text/plain;charset=utf-8")...)
	copies.Stdin = strings.NewReader(text)
	if err := copies.Run(); err != nil {
		t.Fatal(err)
	}
}

// pastes waits until the other program is given a text by a selection
func (on *stage) pastes(t *testing.T, sel window.Selection, want string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); {
		if on.wayland {
			if out, _ := exec.Command("wl-paste", append(primary(sel), "--no-newline")...).Output(); string(out) == want {
				return
			}
			time.Sleep(20 * time.Millisecond)
			continue
		}
		on.other.Paste(sel)
		for wait := time.After(500 * time.Millisecond); ; {
			var ev terminal.Event
			select {
			case ev = <-on.other.Events():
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

// titled waits until alterm's window has a title
func (on *stage) titled(t *testing.T, title string) {
	t.Helper()
	argv := []string{"xprop", "-name", title, "_NET_WM_NAME"}
	if on.wayland {
		argv = []string{"swaymsg", "-r", "-t", "get_tree"}
	}
	says(t, strconv.Quote(title), argv...)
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

// manager has openbox manage the windows of the test's X server: as it starts it takes one that
// is there, and may miss one that opens, so it has started once this returns. Its test has asked
// for openbox, and for xprop to ask it by.
func manager(t *testing.T) {
	t.Helper()
	manager := exec.Command("openbox", "--sm-disable")
	if err := manager.Start(); err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() {
		manager.Process.Kill()
		manager.Wait()
	})
	says(t, "(WINDOW)", "xprop", "-root", "_NET_CLIENT_LIST")
}

// managed is the id of the one window that openbox manages
func managed(t *testing.T) string {
	t.Helper()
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
				term, err := openWindow(cfg, nil)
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

// wide is how wide the window's cell of so many pixels a line is
func wide(h int) int {
	if h < 12 {
		return (h + 1) / 2
	}
	return h / 2
}

// A wedge that the window draws is on its line, at any size of the text: the line goes on whole through the
// cell, and what stands on it begins there, narrows to a tip that points into the pane and ends clear of
// that, the same to either side of its middle; a block has it cut out and a half from behind
func TestTheWindowsWedgeIsOnItsLineAndClearOfThePane(t *testing.T) {
	hack := atlas.HackFamily()
	lines, face := glyph.NewTextures(hack), &lineFace{lines: glyph.NewTextures(hack)}
	if face.Cover(nil, []rune{'a'}, 8, 16, 13) {
		t.Error("it draws a letter")
	}
	drawn := 0
	for r := rune(0xf0000); r < 0xf0100; r++ {
		kind, way, ok := view.DrawnWedge(r)
		if !ok {
			continue
		}
		drawn++
		band := kind == view.Band // which is a half across, and else a block
		if band && way < view.PointsLeft {
			kind = view.Half
		} else if band {
			kind = view.Block
		}
		for h := 7; h <= 96; h++ {
			w := wide(h)
			fails := func(why string, v ...any) {
				t.Helper()
				t.Fatalf("on a line of kind %d, pointing %d, %d pixels a line: "+why, append([]any{kind, way, h}, v...)...)
			}
			mask, line := make([]byte, w*h), lines.Cover(ruled[kind][way], 0, w, h)
			if band && kind == view.Half {
				face.band(line, way, view.Kinds, w, h)
			}
			if !face.Cover(mask, []rune{r}, w, h, 0) {
				fails("it is not drawn")
			}
			across, along := h, w
			if way >= view.PointsLeft {
				across, along = w, h
			}
			at := func(of []byte, u, v int) int { // u pixels across the line from behind, v along it
				if way == view.PointsUp || way == view.PointsLeft {
					u = across - 1 - u
				}
				if way >= view.PointsLeft {
					u, v = v, u
				}
				return int(of[u*w+v])
			}
			wide, first, last, end := make([]int, across), -1, -1, 0
			for u := range across {
				for v := range along {
					is, was := at(mask, u, v), at(line, u, v)
					if kind == view.Block {
						is, was = 255-is, 255-was
					} else if was > 127 {
						end = u + 1
					}
					if wide[u] += is - was; is < was {
						fails("the line is broken at %d,%d", u, v)
					}
					if d := is - was - (at(mask, u, along-1-v)-at(line, u, along-1-v))*map[bool]int{true: -1, false: 1}[kind == view.Block]; kind != view.Half && (d > 2 || d < -2) {
						fails("it is another to either side of its middle, at %d,%d", u, v)
					}
				}
				if wide[u] > 0 {
					if last = u; first < 0 {
						first = u
					}
				}
			}
			if first < 0 && kind < view.Block && end >= across-1 {
				continue // the line leaves its cell one pixel there, the pane's margin
			}
			if first < 1 || last >= across-1 {
				fails("it goes from %d to %d of %d", first, last, across)
			}
			if kind < view.Block && first != end {
				fails("it begins at %d, and the line ends at %d", first, end)
			}
			for u := first + 1; u <= last; u++ {
				if wide[u] > wide[u-1] || wide[u] == 0 {
					fails("it is %v wide", wide[first:last+1])
				}
			}
		}
	}
	if drawn != int(view.Kinds)*4 {
		t.Errorf("%d wedges are drawn", drawn)
	}
}

// A band that the window draws is as thick across as upright, where it fills its cell, at any size of the text: that
// lies at the side of the pane, a line that goes on from there does so as the font has it, and one beside its corner
// touches it
func TestTheWindowsBandIsOfOneThickness(t *testing.T) {
	hack := atlas.HackFamily()
	lines, face := glyph.NewTextures(hack), &lineFace{lines: glyph.NewTextures(hack)}
	drawn := 0
	for r := rune(0xf0100); r < 0xf0200; r++ {
		way, on, ok := view.DrawnBand(r)
		if !ok {
			continue
		}
		drawn++
		for h := 7; h <= 96; h++ {
			w := wide(h)
			mask, want := make([]byte, w*h), make([]byte, w*h)
			if on < view.Kinds {
				copy(want, lines.Cover(ruled[on][view.PointsLeft], 0, w, h))
			}
			first := 0 // the band's first row
			if way == view.PointsDown {
				first = h - w
			}
			for i := range w * w {
				want[first*w+i] = 255
			}
			if !face.Cover(mask, []rune{r}, w, h, 0) || !slices.Equal(mask, want) {
				t.Fatalf("%x at %d pixels a line is no band of %d rows from %d on", r, h, w, first)
			}
			for _, beside := range [...]view.Kind{view.Light, view.Heavy, view.Double} {
				line, touches := lines.Cover(ruled[beside][view.PointsUp], 0, w, h), false
				for y := max(first-1, 0); y <= min(first+w, h-1); y++ {
					touches = touches || line[y*w] > 0
				}
				if !touches {
					t.Fatalf("at %d pixels a line one of kind %d is parted from a band's corner", h, beside)
				}
			}
		}
	}
	if drawn != 2*4 {
		t.Errorf("%d bands are drawn", drawn)
	}
}

// The sizes the zoom steps through are those of all a window takes that its font draws in a
// cell twice as tall as it is wide, whatever the display's scale: every even one, from the
// font's smallest to four times its own. The size a window opens at with no setting is the
// font's own.
func TestTheZoomsSizesAreThoseTheFontDrawsWhole(t *testing.T) {
	font := atlas.HackFamily()
	least, own := font.Sizes()
	for _, density := range []float64{1, 110. / 96, 1.25, 1.5, 1.75, 2, 2.25, 2.5, 3, 3.5} {
		var whole []int
		for size := least; float64(size) <= 4*float64(own)*density; size++ {
			if font.Cell(density, float64(size)/density).Height == size {
				whole = append(whole, size)
			}
		}
		if steps := config.TextSizes(density); !slices.Equal(whole, steps) {
			t.Errorf("at %v of the display's pixels to one the font draws %v whole; the zoom steps through %v", density, whole, steps)
		}
	}
	if opens := config.Default().TextSize; opens != own {
		t.Errorf("the window opens at %d, the font's own size %d", opens, own)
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
// its file's name, or its own; one that is no file, whose reading may never end, or past any
// font's size is not read
func TestAFontThatDoesNotOpenIsToldOf(t *testing.T) {
	dir := t.TempDir()
	there, huge, pipe, halves := filepath.Join(dir, "there.ttf"), filepath.Join(dir, "huge.ttf"), filepath.Join(dir, "pipe.ttf"), filepath.Join(dir, "halves.ttc")
	if err := cmp.Or(os.WriteFile(there, []byte("no font"), 0o600), os.WriteFile(huge, nil, 0o600), os.Truncate(huge, 1<<30+1), syscall.Mkfifo(pipe, 0o600),
		os.WriteFile(halves, halfFaces('中', "Halves"), 0o600)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ font, why, name string }{
		{there + "x", "no such file or directory", "there.ttfx"},
		{there, "font: ", "there.ttf"},
		{there + "#7", "font: ", "there.ttf#7"},
		{halves + "#2", "font: no face 2 in a file of 2", "halves.ttc#2"},
		{huge, "font: no font file", "huge.ttf"},
		{pipe, "font: no font file", "pipe.ttf"},
		{"/dev/zero", "font: no font file", "zero"},
		{"A Family No Machine Has", "font: no font of that name", "A Family No Machine Has"},
	} {
		err := (&fallback{}).open(config.Config{FallbackFonts: []string{c.font, "/second"}})
		if err == nil || !strings.HasPrefix(err.Error(), "fonts.fallback: "+c.why) || !strings.HasSuffix(err.Error(), ": "+c.name) {
			t.Errorf("%s opens: %v", c.font, err)
		}
	}
	if err := (&fallback{}).open(config.Config{}); err != nil {
		t.Errorf("no font named: %v", err)
	}
}

// halfFaces is a collection of two TrueType faces of a family that draw r alone: a block over the
// left half of its em, and one over the right
func halfFaces(r rune, family string) []byte {
	numbers := func(n any) []byte { b, _ := binary.Append(nil, binary.BigEndian, n); return b }
	words, longs := func(n ...uint16) []byte { return numbers(n) }, func(n ...uint32) []byte { return numbers(n) }
	const faces, em = 2, 1000
	file := append(append([]byte("ttcf"), longs(0x10000, faces)...), make([]byte, 4*faces)...)
	for i := range faces {
		block := slices.Concat(words(1, 0, 0, 0, 0, 3, 0), []byte{1, 1, 1, 1}, words(uint16(i)*em/2, 0, em/2, 0, 0, em, 0, 0x10000-em))
		tables := []struct {
			tag   string
			bytes []byte
		}{
			{"cmap", slices.Concat(words(0, 1, 3, 10), longs(12), words(12, 0), longs(28, 0, 1, uint32(r), uint32(r), 1))},
			{"glyf", block},
			{"head", slices.Concat(make([]byte, 18), words(em), make([]byte, 30), words(1, 0))},
			{"hhea", append(make([]byte, 34), words(2)...)},
			{"hmtx", words(em, 0, em, 0)},
			{"loca", longs(0, 0, uint32(len(block)))},
			{"maxp", append(words(1, 0, 2), make([]byte, 26)...)},
			{"name", append(words(0, 1, 18, 1, 0, 0, 1, uint16(len(family)), 0), family...)},
		}
		binary.BigEndian.PutUint32(file[12+4*i:], uint32(len(file)))
		at := len(file) + 12
		file = append(append(file, longs(0x10000)...), words(uint16(len(tables)), 0, 0, 0)...)
		file = append(file, make([]byte, 16*len(tables))...)
		for j, table := range tables {
			file = append(file, make([]byte, -len(file)&3)...)
			copy(file[at+16*j:], slices.Concat([]byte(table.tag), longs(0, uint32(len(file)), uint32(len(table.bytes)))))
			file = append(file, table.bytes...)
		}
	}
	return file
}

// seen waits until the test's display shows the color want at a pixel of its screen, and
// returns the color it then shows at any other. On X11 its test has asked for import.
func seen(t *testing.T, x, y int, want color.RGB) func(x, y int) color.RGB {
	t.Helper()
	const width, height = 1280, 800
	argv, head := []string{"import", "-window", "root", "-depth", "8", "rgb:-"}, 0
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		argv, head = []string{"grim", "-t", "ppm", "-"}, len("P6\n1280 800\n255\n")
	}
	var got color.RGB
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		out, _ := exec.Command(argv[0], argv[1:]...).Output()
		if len(out) != head+3*width*height {
			continue
		}
		out = out[head:]
		at := func(x, y int) color.RGB { p := out[3*(y*width+x):]; return color.RGB{R: p[0], G: p[1], B: p[2]} }
		if got = at(x, y); got == want {
			return at
		}
	}
	t.Fatalf("the pixel at %d, %d is %v, never %v", x, y, got, want)
	return nil
}

// The window draws a rune that Hack lacks by the first face the settings name that opens and
// has it, a collection's first with no number and else the one of that number, or a family's by
// its name; then by one of the system's, where the settings have them asked; and as ▯, whose middle
// is clear, where none has it
func TestTheWindowDrawsWhatHackLacksWithTheFacesThatOpen(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		dir := t.TempDir()
		halves, other, right := filepath.Join(dir, "halves.ttc"), filepath.Join(dir, "other.ttc"), filepath.Join(dir, "right.ttf")
		t.Setenv("XDG_DATA_HOME", dir)
		if err := cmp.Or(os.WriteFile(halves, halfFaces('中', "A"), 0o600), os.WriteFile(other, halfFaces('文', "B"), 0o600), os.WriteFile(right, halfFaces('\uf8fd', "C"), 0o600),
			os.Mkdir(filepath.Join(dir, "fonts"), 0o700), os.WriteFile(filepath.Join(dir, "fonts/halves.ttc"), halfFaces('中', "alterm's Halves"), 0o600),
			os.WriteFile(filepath.Join(dir, "fonts/icon.ttf"), halfFaces('\uf8fd', "alterm's Nerd Font"), 0o600)); err != nil {
			t.Fatal(err)
		}
		ink, none := color.RGB{R: 0xc0, G: 0xc0, B: 0xc0}, color.RGB{}
		const han, icon = '中', '\uf8fd' // the second a private one, which no Nerd Font has
		for _, c := range []struct {
			r           rune
			fonts       []string
			system      bool
			left, right color.RGB
		}{
			{han, nil, false, none, none}, {han, []string{other}, false, none, none}, {han, []string{halves + "#2"}, false, none, none},
			{han, []string{halves}, false, ink, none}, {han, []string{halves + "#1", halves}, false, none, ink},
			{han, []string{filepath.Join(dir, "gone.ttf"), other, halves + "#1"}, false, none, ink},
			{han, []string{"alterm's halves"}, false, ink, none}, {han, []string{halves + "#1", "alterm's halves"}, true, none, ink},
			{icon, nil, false, none, none}, {icon, nil, true, ink, none}, {icon, []string{other, right + "#1"}, true, none, ink},
		} {
			cfg := config.Default()
			cfg.FallbackFonts, cfg.SystemFonts = c.fonts, c.system
			term, _ := openWindow(cfg, nil)
			if term == nil {
				t.Skip("no window opens")
			}
			if err := term.Init(); err != nil {
				t.Fatal(err)
			}
			const own = terminal.AttrFgDefault | terminal.AttrBgDefault
			cells := make([]terminal.Cell, 80*24)
			cells[0], cells[1], cells[2] = terminal.Cell{Rune: c.r, Attrs: own | terminal.AttrWide}, terminal.Cell{Attrs: own | terminal.AttrSpacer}, terminal.Cell{Rune: '█', Attrs: own}
			term.Flush(cells, 80, 24)
			at := seen(t, 2*12+6, 12, ink) // the block behind it, drawn with it, and ahead of a font that is looked for
			near, far := 9, 14             // in either half, across a pair or in an icon's one column
			if c.r == icon {
				near, far = 4, 7
			}
			if c.left == ink {
				at = seen(t, near, 12, ink)
			} else if c.right == ink {
				at = seen(t, far, 12, ink)
			}
			if left, right := at(near, 12), at(far, 12); left != c.left || right != c.right {
				t.Errorf("with %q, and the system's %v, the halves of %U are drawn %v and %v, want %v and %v", c.fonts, c.system, c.r, left, right, c.left, c.right)
			}
			term.Fini()
		}
	}, "import")
}

// The window opens without a face the settings name that does not, and says so beside it
func TestTheWindowOpensWithoutAFontThatDoesNot(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		cfg := config.Default()
		cfg.FallbackFonts = []string{"/nowhere.ttf"}
		term, err := openWindow(cfg, nil)
		if term == nil {
			t.Skip("no window opens")
		}
		term.Fini()
		if err == nil || !strings.HasSuffix(err.Error(), ": nowhere.ttf") {
			t.Errorf("beside the window it says %v", err)
		}
	})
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
	onEach(t, func(t *testing.T, on *stage) {
		open, opened, drawn := openWindow, false, make(chan []terminal.Cell, 1)
		defer func() { openWindow = open }()
		openWindow = func(cfg config.Config, _ *client.Again) (terminal.Terminal, error) {
			term, err := open(cfg, nil)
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
		client.Kill(cfg, client.Ask{Session: 1})
		if err := <-ended; err != nil {
			t.Errorf("the client ended with %v", err)
		}
	})
}

// A window and a terminal alterm is nested in, of a size and on one group, show the same whichever of the
// two did it: a pane beside another, what is typed there, a border moved, a pane alone and a tab
func TestAWindowAndATerminalShowOneGroup(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		cfg := own(t, "stty -echo; echo ready; while read -r x; do echo $x $x; done\n", tabKeys)
		o, _ := nest(cfg, client.Ask{New: true})
		o.shows(t, "ready")
		drawn, opened := make(chan []terminal.Cell, 1), make(chan terminal.Terminal, 1)
		go client.Run(func() (terminal.Terminal, error) {
			term, err := openWindow(cfg, nil)
			if err != nil {
				opened <- nil
				return nil, err
			}
			w := &watched{term.(windowed), drawn}
			opened <- w
			return w, nil
		}, cfg, client.Ask{})
		win := <-opened
		if win == nil {
			t.Skip("no window opens")
		}
		read := func(cells []terminal.Cell) string {
			var b strings.Builder
			for i, c := range cells {
				if b.WriteRune(max(c.Rune, ' ')); i%80 == 79 {
					b.WriteByte('\n')
				}
			}
			return b.String()
		}
		var last string
		alike := func(what, text string) {
			t.Helper()
			var other string
			for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
				select {
				case cells := <-drawn:
					last = read(cells)
				default:
				}
				if other = read(o.shown().cells); last == other && strings.Contains(last, text) {
					return
				}
			}
			t.Fatalf("%s: the window shows\n%s\nand the terminal\n%s\nwant %q in both", what, last, other, text)
		}
		alt := func(r rune) terminal.Event {
			return terminal.Event{Key: terminal.KeyRune, Rune: r, Modifiers: terminal.ModAlt}
		}
		typed := func(text string) {
			for _, r := range text {
				ev := terminal.Event{Key: terminal.KeyRune, Rune: r, Text: string(r)}
				if r == '\r' {
					ev = terminal.Event{Key: terminal.KeyEnter}
				}
				press(win, ev)
			}
		}
		alike("as it opens", "main 1:sh")
		o.keys <- []byte("\x02\\nested\r")
		alike("a pane beside, by the terminal", "│nested nested")
		press(win, alt('h'))
		typed("window\r")
		alike("typed in the first, by the window", "window window")
		o.keys <- []byte("\x1bL")
		alike("the border moved, by the terminal", strings.Repeat(" ", 40)+"    │")
		press(win, terminal.Event{Key: terminal.KeyRune, Rune: 'b', Modifiers: terminal.ModCtrl})
		typed("z")
		alike("the pane alone, by the window", "1:shZ")
		o.keys <- []byte("\x02c")
		alike("a tab, by the terminal", "2:sh")
		alike("what its program prints", "ready") // which behind it would mark the tab
		press(win, terminal.Event{Key: terminal.KeyLeft, Modifiers: terminal.ModAlt})
		alike("the first again, by the window", "2:sh-")
	})
}

// The window is drawn in the settings' colors: a program's text and an index of it, the cells
// around them and the strip; in the program's once it sets its own, but for the strip, and in the
// settings' again as it resets those
func TestTheWindowIsDrawnInTheSettingsColors(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		fg, bg, red := color.RGB{R: 0xc0, G: 0xca, B: 0xf5}, color.RGB{R: 0x1a, G: 0x1b, B: 0x26}, color.RGB{R: 0xf7, G: 0x76, B: 0x8e}
		palette := slices.Repeat([]string{"#808080"}, 16)
		palette[1] = red.Hex()
		cfg := own(t, "printf '█\\033[31m█\\033[m'\nread -r _\nprintf '\\033]4;1;#010101\\007\\033]10;#020202\\007\\033]11;#030303\\007'\nread -r _\nprintf '\\033]104\\007\\033]110\\007\\033]111\\007'\nread -r _\n",
			fmt.Sprintf("[colors]\nforeground = %q\nbackground = %q\npalette = %s\n", fg.Hex(), bg.Hex(), strings.ReplaceAll(fmt.Sprintf("%q", palette), " ", ", ")))
		term, ended := windowOf(t, cfg)
		shows := func(what string, fg, red, bg color.RGB) {
			t.Helper()
			at := seen(t, 12+6, 12, red)
			if text, beside := at(6, 12), at(5*12, 12); text != fg || beside != bg {
				t.Errorf("%s: text is drawn %v and a cell of nothing %v, want %v and %v", what, text, beside, fg, bg)
			}
			if strip := at(40*12, 23*24+12); strip != cfg.Colors.Foreground {
				t.Errorf("%s: the strip is %v, want the settings' foreground, %v", what, strip, cfg.Colors.Foreground)
			}
		}
		shows("the program set none", fg, red, bg)
		press(term, terminal.Event{Key: terminal.KeyEnter})
		shows("it set its own", color.RGB{R: 2, G: 2, B: 2}, color.RGB{R: 1, G: 1, B: 1}, color.RGB{R: 3, G: 3, B: 3})
		press(term, terminal.Event{Key: terminal.KeyEnter})
		shows("it reset them", fg, red, bg)
		on.end()
		<-ended
	}, "import")
}

// In the window a program that asks for the clipboard and the primary selection is told what another
// program put there, where the settings let it, and is told nothing where they do not, or where a
// selection is no one's; and of a color the one that the window draws it in
func TestAProgramInTheWindowIsToldTheSelections(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		on.beside(t)
		const none, colors = "\x1b]52;c;\a\x1b]52;p;\a", "\x1b]11;rgb:fdfd/f6f6/e3e3\a\x1b]12;rgb:2e2e/e6e6/6b6b\a"
		is := func(paste bool, want string) {
			t.Helper()
			script, told := asks(t, `\033]11;?\007\033]12;?\007\033]52;c;?\007\033]52;p;?\007`)
			term, ended := windowOf(t, own(t, script, fmt.Sprintf("clipboard.program_paste = %v\n[cursor]\nblock = { color = \"#2ee66b\" }\n[colors]\nbackground = \"#fdf6e3\"\n", paste)))
			if got := told(colors + want); got != colors+want {
				t.Errorf("program_paste %v: a program is told %q, want %q", paste, got, colors+want)
			}
			term.PostEvent(terminal.Event{Type: terminal.EventClosed})
			<-ended
		}
		is(true, none)
		on.holds(t, window.Clipboard, "é a\nb")
		on.holds(t, window.Primary, "c")
		is(true, "\x1b]52;c;w6kgYQpi\a\x1b]52;p;Yw==\a")
		is(false, none)
	})
}

// Alterm run from a file of another name opens a window of its own class all the same, by which
// a desktop finds its entry and a window manager its rules
func TestTheWindowsClassIsAltermWhateverTheFileIsNamed(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		if !on.wayland {
			manager(t)
		}
		cfg := own(t, "exec cat\n", "")
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		binary, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		another := filepath.Join(t.TempDir(), "another")
		if err := os.WriteFile(another, binary, 0o700); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(another, "-window", "-config", cfg.File)
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		defer cmd.Wait()
		defer cmd.Process.Signal(syscall.SIGTERM)
		if on.wayland {
			says(t, `"app_id": "alterm"`, "swaymsg", "-r", "-t", "get_tree")
		} else if class := says(t, "= ", "xprop", "-id", managed(t), "WM_CLASS"); class != "\"alterm\", \"alterm\"\n" {
			t.Errorf("the window's class is %s", class)
		}
	}, "openbox", "xprop")
}

// Asked for so the window opens maximized, as its manager has it, and the program in it starts
// on a screen of that size and is told no other; else it opens 80 by 24. The pixels it then has
// past its whole cells are the settings' background.
func TestTheWindowOpensMaximized(t *testing.T) {
	tools(t, "openbox", "xprop", "import")
	bg := color.RGB{R: 0x1a, G: 0x1b, B: 0x26}
	for _, maximized := range []bool{false, true} {
		end := xvfb(t)
		manager(t)
		told := filepath.Join(t.TempDir(), "told")
		cfg := own(t, "trap 'stty size >>\""+told+"\"' WINCH\nstty size >>\""+told+"\"\nprintf '\\033]2;ready\\007'\nwhile :; do sleep 9 & wait; kill $!; done\n",
			fmt.Sprintf("window.maximized = %v\n[colors]\nbackground = %q\n", maximized, bg.Hex()))
		term, ended := windowOf(t, cfg)
		id := managed(t)
		says(t, `"ready"`, "xprop", "-id", id, "_NET_WM_NAME")
		cols, rows := term.Size()
		if state := says(t, "_NET_WM_STATE", "xprop", "-id", id, "_NET_WM_STATE"); maximized != strings.Contains(state, "MAXIMIZED_VERT") || maximized != strings.Contains(state, "MAXIMIZED_HORZ") {
			t.Errorf("maximized %v: the window's state is %s", maximized, state)
		}
		if fills := cols == 1280/12 && rows > 800/24-3; fills != maximized || !fills && (cols != 80 || rows != 24) {
			t.Errorf("maximized %v: the window opens %d by %d", maximized, cols, rows)
		}
		time.Sleep(100 * time.Millisecond) // for one more to come
		if text, _ := os.ReadFile(told); string(text) != fmt.Sprintf("%d %d\n", rows-1, cols) {
			t.Errorf("maximized %v: the program is told %q, on a grid of %d by %d", maximized, text, cols, rows)
		}
		if maximized { // 106 columns of 12 pixels, centered in 1280
			seen(t, 1280-2, 400, bg)
		}
		end()
		<-ended
	}
}

// The pixels a window has past its whole cells are of the ground of the one pane there: the settings' background, then
// as they are read again the ground they have for the pane with the focus, over that what its program sets, and of two
// panes the settings' background; under a manager that maximizes it, and as a tile of a screen at a scale of 1.25, whose
// own pixels the text's size and the zoom's steps are then of
func TestTheWindowsEdgeIsOfTheGroundBesideIt(t *testing.T) {
	const x, y = 1280 - 2, 400 // in either the cells leave more than that
	paper, ground, sets := color.RGB{R: 0x1a, G: 0x1b, B: 0x26}, color.RGB{R: 0x20, G: 0x20, B: 0x30}, color.RGB{R: 1, G: 2, B: 3}
	edges := func(t *testing.T) (terminal.Terminal, func()) {
		text := "window.maximized = true\n[keys.alterm]\nreload = \"f5\"\n[keys.pane]\nsplit_down = \"f6\"\n[colors]\nbackground = \"" + paper.Hex() + "\"\n"
		cfg := own(t, "while read -r _; do printf '\\033]11;#010203\\007'; done\n", text)
		term, _ := windowOf(t, cfg)
		return term, func() {
			t.Helper()
			seen(t, x, y, paper)
			if err := os.WriteFile(cfg.File, fmt.Appendf(nil, "session.shell = %q\n%s[panes]\nground = %q\n", cfg.Shell, text, ground.Hex()), 0o600); err != nil {
				t.Fatal(err)
			}
			press(term, terminal.Event{Key: terminal.KeyF5})
			seen(t, x, y, ground)
			press(term, terminal.Event{Key: terminal.KeyEnter})
			seen(t, x, y, sets)
			press(term, terminal.Event{Key: terminal.KeyF6})
			seen(t, x, y, paper)
		}
	}
	t.Run("X11", func(t *testing.T) {
		tools(t, "openbox", "xprop", "import")
		xvfb(t)
		manager(t)
		_, follow := edges(t)
		follow()
	})
	t.Run("Wayland", func(t *testing.T) {
		swaying(t, 1.25, true)
		term, follow := edges(t)
		is := func(line int) {
			t.Helper()
			for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
				cols, rows := term.Size()
				if cols == 1280/(line/2) && rows == 800/line {
					return
				}
				if time.Now().After(end) {
					t.Fatalf("a line of %d pixels: the grid is %d by %d", line, cols, rows)
				}
			}
		}
		is(24 * 5 / 4)
		if density := term.(client.Desktop).Density(); density != 1.25 {
			t.Errorf("a dp is %v pixels", density)
		}
		follow()
		for _, step := range []struct {
			key  rune
			line int
		}{{'=', 32}, {'=', 34}, {'0', 30}, {'-', 28}} {
			press(term, terminal.Event{Key: terminal.KeyRune, Rune: step.key, Modifiers: terminal.ModCtrl})
			is(step.line)
		}
	})
}

// Under a window manager each zoom step gives the grid its cell leaves of the window, of
// which a program inside is told once, and full screen the screen's, the window saying so
// until it is back. The X server going away ends the client alone: its session is the
// next one's, here nested.
func TestTheWindowZoomsFillsTheScreenAndLeavesItsSessions(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		told := filepath.Join(t.TempDir(), "told")
		cfg := own(t, "echo the session goes on\ntrap 'stty size >>\""+told+"\"' WINCH\nstty size >>\""+told+"\"\nwhile :; do sleep 9 & wait; kill $!; done\n",
			"[keys.window]\nfullscreen = \"f11\"\n")
		term, ended := windowOf(t, cfg)
		if !on.wayland {
			manager(t)
			managed(t)
		}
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
		}{{'=', 26}, {'=', 28}, {'=', 30}, {'0', 24}, {'-', 22}, {'-', 20}, {'=', 22}, {'0', 24}} {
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
		on.end()
		select {
		case err := <-ended:
			if err != nil {
				t.Errorf("the client ended with %v as its display went", err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the client went on past its display's end")
		}
		next, left := nest(cfg, client.Ask{})
		next.shows(t, "the session goes on")
		next.keys <- []byte("\x02d")
		if err := <-left; err != nil {
			t.Errorf("the next client ended with %v", err)
		}
	}, "openbox", "xprop")
}

// Whatever asks alterm to end, a signal or the X server as it goes, ends it in order, and a program in a
// tab goes on, which the next window shows
func TestAWindowAskedToEndLeavesItsTabs(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		cfg, pid := programs(t)
		for _, ends := range []struct {
			how string
			do  func(p *os.Process)
		}{
			{"SIGTERM", func(p *os.Process) { p.Signal(syscall.SIGTERM) }}, {"SIGHUP", func(p *os.Process) { p.Signal(syscall.SIGHUP) }},
			{"SIGINT", func(p *os.Process) { p.Signal(syscall.SIGINT) }}, {"its display's end", func(*os.Process) { on.end() }},
		} {
			alterm := exec.Command(os.Args[0], "-window", "-config", cfg.File) // the group there is, or a new one at first
			if err := alterm.Start(); err != nil {
				t.Fatal(err)
			}
			defer alterm.Process.Kill()
			pressed := make(chan struct{})
			go func() { // a window just mapped loses the first keys, and over its tab the program's does nothing
				for {
					select {
					case <-pressed:
						return
					case <-time.After(200 * time.Millisecond):
						key := []string{"xdotool", "key", "F9"}
						if on.wayland {
							key = []string{"wtype", "-k", "F9"}
						}
						exec.Command(key[0], key[1:]...).Run()
					}
				}
			}()
			never := pid(1)
			for range 1000 { // till it shows that tab, however long it takes to start
				if slices.ContainsFunc(sessions(cfg), func(of string) bool { return strings.Contains(of, "1 attached") }) {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(500 * time.Millisecond) // for its tab to be named, and its key to be pressed over it
			close(pressed)
			ends.do(alterm.Process)
			if err := alterm.Wait(); err != nil {
				t.Errorf("asked to end by %s, alterm ends with %v", ends.how, err)
			}
			if left := sessions(cfg); len(left) != 2 || syscall.Kill(never, 0) != nil {
				t.Fatalf("alterm asked to end by %s, there is %q", ends.how, left)
			}
		}
	}, "xdotool")
}

// A window that starts again opens as the one before was, whatever the settings open one as: maximized, in full screen, or
// else at its size; and as they have it where a binary from before v0.61.1 says nothing of that
func TestAWindowOpensAgainAsItWas(t *testing.T) {
	for _, c := range []struct {
		set, full  bool
		grown      *bool
		max        bool
		cols, rows int
	}{
		{true, false, new(false), false, 120, 40}, {true, false, new(true), true, 80, 24}, {false, false, new(true), true, 80, 24}, {false, false, new(false), false, 120, 40},
		{true, true, new(false), false, 80, 24}, {true, false, nil, true, 80, 24}, {false, false, nil, false, 120, 40},
	} {
		as := window.Config{Cols: 80, Rows: 24, Cell: 17, Maximized: c.set}
		resume(&as, &client.Again{Cols: 120, Rows: 40, Cell: 21, TextSize: 17, Fullscreen: c.full, Maximized: c.grown}, 17)
		if as.Maximized != c.max || as.Fullscreen != c.full || as.Cols != c.cols || as.Rows != c.rows || as.Cell != 21 {
			t.Errorf("of %+v it opens %d by %d at %v, maximized %v, in full screen %v", c, as.Cols, as.Rows, as.Cell, as.Maximized, as.Fullscreen)
		}
	}
	as := window.Config{Cols: 80, Rows: 24, Cell: 19, Maximized: true}
	if resume(&as, new(client.Again), 19); as.Cols != 80 || as.Rows != 24 || as.Cell != 19 || !as.Maximized {
		t.Errorf("of one that nothing is known of it opens %d by %d at %v, maximized %v", as.Cols, as.Rows, as.Cell, as.Maximized)
	}
}

// An update has the window that is open begin again in the process it was, on its group, with its zoom and its grid, so that
// the program there is told no other size, and the next key typed is that one's
func TestAnUpdateOpensTheWindowAsItWas(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		told := filepath.Join(t.TempDir(), "told")
		cfg := own(t, fmt.Sprintf("trap 'stty size >>\"%[1]s\"' WINCH\nstty size >>\"%[1]s\"\nwhile :; do read -r x && echo \"read $x\" >>\"%[1]s\"; done\n", told), "")
		alterm := exec.Command(os.Args[0], "-window", "-config", cfg.File)
		if err := alterm.Start(); err != nil {
			t.Fatal(err)
		}
		defer alterm.Process.Kill()
		says := func() []string {
			text, _ := os.ReadFile(told)
			return strings.Split(strings.TrimSpace(string(text)), "\n")
		}
		until := func(line string, again bool, x11, wayland []string) { // with keys pressed once, or again as a window just mapped loses the first
			t.Helper()
			key := map[bool][]string{false: append([]string{"xdotool", "key"}, x11...), true: append([]string{"wtype"}, wayland...)}[on.wayland]
			for end, press := time.Now().Add(20*time.Second), true; !slices.Contains(says(), line); time.Sleep(200 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatalf("the program was told %q, want %q", says(), line)
				}
				if press && says()[0] != "" {
					exec.Command(key[0], key[1:]...).Run()
					press = again
				}
			}
		}
		smaller, wayland := []string{"ctrl+minus"}, []string{"-M", "ctrl", "-k", "minus"}
		until("read a", true, []string{"a", "Return"}, []string{"a", "-k", "Return"})
		until("25 87", false, smaller, wayland) // a line of 22 pixels
		sizes := func() []string {
			return slices.DeleteFunc(says(), func(l string) bool { return strings.HasPrefix(l, "read") })
		}
		was := sizes()
		out, err := exec.Command(os.Args[0], "-config", cfg.File, "update").CombinedOutput()
		if err != nil || !strings.HasSuffix(strings.TrimSpace(string(out)), "\n1 client starts again as this alterm") {
			t.Fatalf("the update says %q, %v", out, err)
		}
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			is, _ := exec.Command("ps", "-ww", "-o", "args=", "-p", strconv.Itoa(alterm.Process.Pid)).Output()
			if strings.Contains(string(is), " -window -config "+cfg.File+" -again ") {
				break
			}
			if time.Now().After(end) {
				t.Fatalf("the window's process is %q", is)
			}
		}
		until("read b", true, []string{"b", "Return"}, []string{"b", "-k", "Return"})
		if after := sizes(); !slices.Equal(after, was) {
			t.Errorf("the program was told the sizes %q as it began again, and %q before", after, was)
		}
		until("27 95", false, smaller, wayland) // a line of 20 pixels, in as many as 87 by 26 of 22 took
		alterm.Process.Signal(syscall.SIGTERM)
		if err := alterm.Wait(); err != nil {
			t.Errorf("begun again and asked to end it ends with %v", err)
		}
	}, "xdotool")
}

// A window opens though its settings are refused, as a desktop's entry starts it, by what else the file has
func TestAWindowOpensThoughItsSettingsAreRefused(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		cfg := own(t, "exec cat\n", "")
		first, _ := os.ReadFile(cfg.File)
		if err := os.WriteFile(cfg.File, append(first, "[keys.tab]\nnwe = \"x\"\n"...), 0o600); err != nil {
			t.Fatal(err)
		}
		alterm := exec.Command(os.Args[0], "-window", "-config", cfg.File)
		if err := alterm.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- alterm.Wait() }()
		for len(sessions(cfg)) == 0 {
			select {
			case err := <-ended:
				t.Fatalf("no window opens: %v", err)
			case <-time.After(20 * time.Millisecond):
			}
		}
		alterm.Process.Signal(syscall.SIGTERM)
		if err := <-ended; err != nil {
			t.Error(err)
		}
	})
}

// An X server or a compositor that ends as a client closes its window has the client end as at any close, its
// session going on, and the process it is in go on: a hundred windows, ten to a display that is told to end in the
// moment they are closed in
func TestADisplayThatEndsAsAWindowClosesEndsNothingElse(t *testing.T) {
	const displays, windows = 10, 10
	for name, on := range map[string]func(t *testing.T) (end func()){"X11": xvfb, "Wayland": func(t *testing.T) func() { return swaying(t, 1, false) }} {
		t.Run(name, func(t *testing.T) {
			cfg := own(t, "exec cat\n", "")
			for range displays {
				end := on(t)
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
			if left := sessions(cfg); len(left) != displays*windows {
				t.Errorf("of %d sessions %d go on", displays*windows, len(left))
			}
		})
	}
}

// After a zoom the window's corner, dragged, stops at whole cells: its manager resizes it by
// the cell the zoom left, and nothing is black around the grid
func TestAnEdgeDraggedAfterAZoomStopsAtWholeCells(t *testing.T) {
	tools(t, "xdotool", "xwininfo", "openbox", "xprop")
	xvfb(t)
	term, _ := windowOf(t, own(t, "exec sleep 60\n", ""))
	manager(t)
	id := managed(t)
	place := func(name string) (n int) {
		fmt.Sscan(says(t, name+":", "xwininfo", "-id", id), &n)
		return n
	}
	for _, line := range []int{26, 28} {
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
// Ctrl+Shift+C's the clipboard, which another program is given back by the
// display; the paste command pastes the clipboard another program copied to the
// program shown; and the clipboard and the window's title are what that program
// sets them to
func TestTheWindowCopiesPastesAndTakesTheTitle(t *testing.T) {
	onEach(t, func(t *testing.T, on *stage) {
		on.beside(t)
		term, ended := windowOf(t, own(t, "printf 'selectme\\n\\033]2;ready\\007'\nexec /bin/sh\n", ""))
		types := func(ev terminal.Event, wayland ...string) { // which has a selection set by a key of the compositor's own alone
			t.Helper()
			if !on.wayland {
				press(term, ev)
			} else if err := exec.Command("wtype", wayland...).Run(); err != nil {
				t.Fatal(err)
			}
		}
		on.titled(t, "ready")
		types(terminal.Event{Key: terminal.KeyLeftCtrl}, "-M", "ctrl", "-m", "ctrl")
		for range 2 {
			for _, action := range []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionRelease} {
				term.PostEvent(terminal.Event{Type: terminal.EventMouse, MouseX: 2, MouseBtn: terminal.MouseBtnLeft, MouseAction: action})
			}
		}
		on.pastes(t, window.Primary, "selectme")
		types(terminal.Event{Key: terminal.KeyRune, Rune: 'c', Shifted: 'C', Modifiers: terminal.ModCtrl | terminal.ModShift}, "-M", "ctrl", "-M", "shift", "c", "-m", "shift", "-m", "ctrl")
		on.pastes(t, window.Clipboard, "selectme")
		paste := "printf '\\033]52;c;aGk=\\007\\033]2;pasted %s\\007' $((2+3))\n"
		on.holds(t, window.Clipboard, paste)
		on.pastes(t, window.Clipboard, paste)
		types(terminal.Event{Key: terminal.KeyRune, Rune: 'b', Modifiers: terminal.ModCtrl}, "-M", "ctrl", "b", "-m", "ctrl")
		types(terminal.Event{Key: terminal.KeyRune, Rune: ']', Text: "]"}, "]")
		on.titled(t, "pasted 5")
		on.pastes(t, window.Clipboard, "hi")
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
	}, "xprop")
}
