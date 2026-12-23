package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// TestMain is the command where a client starts it as the server, as the
// client of the shell's test does
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == "-server" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// The front end is the one asked for, where the build and the start have it;
// unasked, a build that has both nests from a terminal and opens the window
// from a desktop, and a desktop's build opens the window either way
func TestTheFrontEndFollowsTheAskTheBuildAndTheStart(t *testing.T) {
	const auto, window, nested = config.FrontendAuto, config.FrontendWindow, config.FrontendNested
	for _, c := range []struct {
		name                                         string
		asked                                        config.Frontend
		hasWindow, byDefault, onTerminal, hasDisplay bool
		want                                         config.Frontend
		refused                                      bool
	}{
		{"both, from a terminal", auto, true, false, true, true, nested, false},
		{"both, from a desktop", auto, true, false, false, true, window, false},
		{"both, from neither", auto, true, false, false, false, 0, true},
		{"the desktop's, from a terminal", auto, true, true, true, true, window, false},
		{"the desktop's, asked to nest", nested, true, true, true, true, nested, false},
		{"nested alone, from a terminal", auto, false, false, true, true, nested, false},
		{"nested alone, from a desktop", auto, false, false, false, true, 0, true},
		{"nested alone, asked for the window", window, false, false, true, true, 0, true},
		{"both, asked for the window from a terminal", window, true, false, true, true, window, false},
		{"both, asked to nest from a desktop", nested, true, false, false, true, 0, true},
	} {
		got, err := choose(c.asked, c.hasWindow, c.byDefault, c.onTerminal, c.hasDisplay)
		if got != c.want || (err != nil) != c.refused {
			t.Errorf("%s: front end %d, %v; want %d, refused %v", c.name, got, err, c.want, c.refused)
		}
	}
}

// The arguments after the flags name a command and what it asks of the server,
// or are refused
func TestTheArgumentsNameACommand(t *testing.T) {
	for _, c := range []struct {
		args []string
		verb string
		ask  client.Ask
	}{
		{nil, "", client.Ask{}},
		{[]string{"attach", "12"}, "attach", client.Ask{Session: 12}},
		{[]string{"new"}, "new", client.Ask{New: true}},
		{[]string{"new", "vim", "-u", "NONE"}, "new", client.Ask{New: true, Argv: []string{"vim", "-u", "NONE"}}},
		{[]string{"ls"}, "ls", client.Ask{}},
		{[]string{"kill", "3"}, "kill", client.Ask{Session: 3}},
	} {
		if v, ask, err := parse(c.args); err != nil || v.name != c.verb || !reflect.DeepEqual(ask, c.ask) {
			t.Errorf("%q: %q, %+v, %v; want %q, %+v", c.args, v.name, ask, err, c.verb, c.ask)
		}
	}
	for _, args := range [][]string{{"attach"}, {"attach", "x"}, {"attach", "0"}, {"kill", "1", "2"}, {"ls", "-l"}, {"run"}} {
		if v, _, err := parse(args); err == nil {
			t.Errorf("%q: read as %q", args, v.name)
		}
	}
}

// own is settings of the test's own, whose server listens in a directory of its own and
// whose shell is script, with text's keys beside; the sessions a test leaves are ended with it
func own(t *testing.T, script, text string) config.Config {
	t.Helper()
	dir, err := os.MkdirTemp("", "alt")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("XDG_RUNTIME_DIR", dir)
	shell, settings := filepath.Join(dir, "shell"), filepath.Join(dir, "alterm.toml")
	if err := os.WriteFile(shell, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte(fmt.Sprintf("shell = %q\n%s", shell, text)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		lines, _ := client.List(cfg)
		for _, l := range lines {
			if id, err := strconv.ParseUint(l[:strings.IndexByte(l, ':')], 10, 32); err == nil {
				client.Kill(cfg, uint32(id))
			}
		}
	})
	return cfg
}

// outer is the terminal alterm is nested in: what it is written is fed to a
// core, whose screen a test reads, and what a test types is read from it
type outer struct {
	mu   sync.Mutex
	core *vt.VT
	keys chan []byte
	wake chan struct{}
}

func (o *outer) Init() error                     { return nil }
func (o *outer) Fini()                           {}
func (o *outer) Size() (int, int)                { return 80, 24 }
func (o *outer) SetResizeHandler(func(int, int)) {}

func (o *outer) Write(p []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.core.Feed(p)
	return nil
}

func (o *outer) Read(wait time.Duration) ([]byte, error) {
	var passed <-chan time.Time
	if wait >= 0 {
		passed = time.After(wait)
	}
	select {
	case p := <-o.keys:
		return p, nil
	case <-o.wake:
	case <-passed:
	}
	return nil, nil
}

func (o *outer) Wake() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// nest runs a client nested in a terminal of the test's own
func nest(cfg config.Config, ask client.Ask) (*outer, <-chan error) {
	o, ended := &outer{core: vt.New(80, 24, 0), keys: make(chan []byte, 8), wake: make(chan struct{}, 1)}, make(chan error, 1)
	go func() {
		ended <- client.Run(func() (terminal.Terminal, error) {
			return terminal.NewWithBackend(o, terminal.ColorModeTrueColor), nil
		}, cfg, ask)
	}()
	return o, ended
}

// await waits until the terminal is as is has it, what it is awaited for
func (o *outer) await(t *testing.T, what string, is func(*vt.VT) bool) {
	t.Helper()
	for range 1000 {
		o.mu.Lock()
		ok := is(o.core)
		o.mu.Unlock()
		if ok {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the terminal never had %s", what)
}

// shows waits until the screen shows text
func (o *outer) shows(t *testing.T, text string) {
	t.Helper()
	cells := make([]core.Cell, 80*24)
	o.await(t, strconv.Quote(text), func(c *vt.VT) bool {
		c.Rows(cells, 0, 24)
		var b strings.Builder
		for _, c := range cells {
			b.WriteRune(max(c.Rune, ' '))
		}
		return strings.Contains(b.String(), text)
	})
}

// The server a client starts, which runs in `/`, reads the settings file named from the
// directory alterm was started in
func TestTheServerReadsAFileNamedFromWhereAltermStarted(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	whole := own(t, "echo the shell of the settings\nexec sleep 60\n", "").File
	t.Chdir(filepath.Dir(whole))
	cfg, err := config.Load(filepath.Base(whole))
	if err != nil {
		t.Fatal(err)
	}
	o, ended := nest(cfg, client.Ask{New: true})
	o.shows(t, "the shell of the settings")
	o.keys <- []byte("\x02d")
	if err := <-ended; err != nil {
		t.Errorf("the client ended with %v", err)
	}
}

// A shell runs end to end: the client, nested in a terminal, starts the
// server, which runs the shell its settings file names; what is typed reaches
// the shell, and what it writes the terminal, its cursor's shape, title, bell,
// copy and colors too, as a selection made there; its end ends both, the terminal's
// own shape given back
func TestAShellRunsEndToEnd(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "freebsd" {
		t.Skip("the server runs on Linux and FreeBSD")
	}
	cfg := own(t, "echo the shell of the settings\nexec /bin/sh\n", "pointer = \"alterm\"\n")
	o, ended := nest(cfg, client.Ask{New: true})
	o.shows(t, "the shell of the settings")
	o.keys <- []byte("echo end to $((1+1))\r")
	o.shows(t, "end to 2")
	o.keys <- []byte("printf '\\033[6 q\\033]2;its title\\007\\007'\r")
	o.await(t, "a bar, a title and a bell", func(c *vt.VT) bool {
		st := c.State()
		return st.Cursor == uint8(terminal.CursorBar) && string(c.Title(nil)) == "its title" && st.Bells == 1
	})
	o.keys <- []byte("\x1b[<0;1;1M\x1b[<32;9;1M\x1b[<0;9;1m")
	o.await(t, "a copy of the cells selected", func(c *vt.VT) bool {
		text, _ := c.Clipboard(nil, core.SelPrimary)
		return string(text) == "the shell"
	})
	o.keys <- []byte("printf '\\033]52;c;aGk=\\007'\r")
	o.await(t, "a program's copy", func(c *vt.VT) bool {
		text, _ := c.Clipboard(nil, core.SelClipboard)
		return string(text) == "hi"
	})
	o.shows(t, "1 its title+")
	o.keys <- []byte("printf '\\033]11;#102030\\007'\r")
	o.await(t, "a program's background", func(c *vt.VT) bool {
		cell := make([]core.Cell, 80)
		c.Rows(cell, 0, 1)
		return cell[79].Bg == color.RGB{R: 0x10, G: 0x20, B: 0x30} && cell[79].Attrs&terminal.AttrBgColor == 0
	})
	o.keys <- []byte("exit\r")
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("the client ended with %v as its shell did", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the client went on past its shell's end")
	}
	if shape := o.core.State().Cursor; shape != 0 {
		t.Errorf("the client left the terminal the cursor's shape %d", shape)
	}
	for range 500 {
		conn, err := net.Dial("unix", config.Socket())
		if err != nil {
			return
		}
		conn.Close()
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the server went on past its last session")
}
