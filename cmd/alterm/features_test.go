//go:build linux || freebsd

package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// gone waits until no server answers
func gone(t *testing.T) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		conn, err := net.Dial("unix", config.Socket())
		if err != nil {
			return
		}
		conn.Close()
	}
	t.Fatal("the server goes on")
}

// The menu of the keys restarts the server with no shell and no word of anybody's between: from a directory whose name a
// shell would run a part of it is this very file that serves then, the sessions kept, and it goes by the settings as they
// are written by then: the program ends with its window, and the server with that
func TestTheMenuRestartsTheServerItself(t *testing.T) {
	cfg := own(t, "echo ready $$\nexec /bin/sh\n", "keys.nested = true\n[keys.alterm]\nkeys = \"f1\"\n[features]\nsessions = true\n")
	in := filepath.Join(t.TempDir(), "a b;touch run;$(touch run)`touch run`'\"&|*")
	if err := os.Mkdir(in, 0o700); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(in, "alterm $(touch run)")
	if out, err := exec.Command("cp", self, exe).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	t.Setenv("THE_ALTERM", exe)
	t.Chdir(in)
	o := onTTY(t, cfg, `exec "$THE_ALTERM" -nested -config "$1"`)
	o.says("ready")
	o.types("echo kept=$((40+2))\r")
	o.says("kept=42")
	was, _ := serverOf(t, cfg)
	o.types("\x1bOP") // f1
	o.says("the row with the tabs")
	for range 2 { // to the row of the sessions
		o.types("\x1b[A")
		time.Sleep(50 * time.Millisecond)
	}
	o.types("\r")
	o.says("Restart the server now")
	if text, _ := os.ReadFile(cfg.File); !strings.Contains(string(text), "sessions = false") {
		t.Errorf("the file has\n%s", text)
	}
	time.Sleep(800 * time.Millisecond) // past what goes on coming of a key that is held
	o.types("\r")
	o.says("the server has restarted: sessions are off")
	if is, file := serverOf(t, cfg); is != was || file != exe {
		t.Errorf("the server is %s, %q, and was %s", is, file, was)
	}
	o.types("\x1bOP") // which leaves the list as well
	time.Sleep(100 * time.Millisecond)
	o.types("echo still=$((6*7))\r")
	o.says("still=42")
	all, _ := os.ReadDir(in)
	if len(all) != 1 {
		t.Errorf("a part of the directory's name was run: %v", all)
	}
	o.goes()
	gone(t)
}

// A window that opens as the file has sessions off by now, which the server has not read, says so, can be left with its
// programs, and ends none as it closes; and one that reads another file than the server says that, and goes by the server too
func TestAWindowSaysWhatTheServerHasNotRead(t *testing.T) {
	cfg := own(t, "echo ready $ALTERM_SESSION\nexec cat\n", "[features]\nsessions = true\n")
	text, err := os.ReadFile(cfg.File)
	if err != nil {
		t.Fatal(err)
	}
	off := []byte(strings.Replace(string(text), "sessions = true", "sessions = false", 1))
	first := onTTY(t, cfg, "alterm")
	first.says("ready 1")
	another := cfg
	another.File = filepath.Join(t.TempDir(), "alterm.toml")
	for _, of := range []struct {
		file config.Config
		says string
	}{{another, "the server reads another settings file: "}, {cfg, "the server has not read these yet: features.sessions"}} {
		if err := os.WriteFile(of.file.File, off, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"\x02d", ""} { // the prefix and d, or its terminal is closed
			o := onTTY(t, of.file, "alterm")
			o.says("ready 1")
			if o.says(of.says); key == "" {
				o.goes()
			} else if o.types(key); o.pty.Wait() != 0 {
				t.Errorf("with %q it does not end as it is left", of.says)
			}
			if left := sessions(cfg); len(left) != 1 {
				t.Errorf("with %q and %q there is %q", of.says, key, left)
			}
		}
	}
}

// serverOf is the server that reads cfg's file, its pid and the file that it runs
func serverOf(t *testing.T, cfg config.Config) (pid, file string) {
	t.Helper()
	out, err := exec.Command("ps", "-A", "-ww", "-o", "pid=", "-o", "command=").Output()
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(out)) {
		pid, runs, _ := strings.Cut(strings.TrimSpace(line), " ")
		if file, args, ok := strings.Cut(strings.TrimSpace(runs), " -server "); ok && strings.Contains(args, cfg.File) {
			return pid, file
		}
	}
	t.Fatal("no server runs")
	return "", ""
}

// With no groups each window has tabs of its own: a second one starts with a shell of its own, one closed leaves its tabs for
// the next to open, and what a command of the command line's would make that is off is refused by name
func TestAWindowHasTabsOfItsOwn(t *testing.T) {
	cfg := own(t, "echo ready $ALTERM_SESSION\nexec cat\n", "features.groups = false\nfeatures.panes = false\n")
	first := onTTY(t, cfg, "alterm")
	first.says("ready 1")
	second := onTTY(t, cfg, "alterm")
	second.says("ready 2")
	first.types("typed in one\r")
	first.says("typed in one")
	second.rests()
	second.mu.Lock()
	if strings.Contains(said(second.core), "typed in one") {
		t.Error("two windows show one shell")
	}
	second.mu.Unlock()
	first.goes()
	third := onTTY(t, cfg, "alterm")
	third.says("typed in one")
	fourth := onTTY(t, cfg, "alterm")
	fourth.says("ready 3")
	third.types("\x04") // its last program ends, and it with that, whatever others there are
	third.pty.Wait()

	is := func(what, want string, err error) {
		t.Helper()
		if err == nil || err.Error() != want {
			t.Errorf("%s is refused with %v, want %s", what, err, want)
		}
	}
	_, err := client.New(cfg, "work", 0, nil)
	is("a group", "groups are turned off", err)
	_, err = client.Split(cfg, 2, 1, false, nil)
	is("a pane", "panes are turned off", err)
	is("a pane sent to another", "panes are turned off", client.Send(cfg, 2, 1, 3, "", 0))
	is("a pane sent to a group", "groups are turned off", client.Send(cfg, 2, 0, 0, "work", 0))
	is("a window of a group", "groups are turned off", client.Run(nil, cfg, client.Ask{New: true, Group: "work"}))
	cfg.Off = config.FeatureTabs
	_, err = client.New(cfg, "", 2, nil)
	is("a tab", "tabs are turned off", err)
	is("a window of a tab", "tabs are turned off", client.Run(nil, cfg, client.Ask{New: true}))
	client.Kill(cfg, client.Ask{Session: 2})
	client.Kill(cfg, client.Ask{Session: 3})
	gone(t)
	cfg.Off = config.FeatureSessions
	_, err = client.New(cfg, "", 0, nil)
	is("a program that no window shows", "sessions are turned off", err)
}

// Of two windows that start at once, with no groups, one takes the group that no window shows, and the other makes its own: it
// looks for one once the first is attached there, however long the server takes for that
func TestWindowsThatStartAtOnceShareNoGroup(t *testing.T) {
	cfg := own(t, "", "features.groups = false\n")
	var shown atomic.Int32
	asked := make(chan *wire.Attach, 2)
	plays(t, func(m wire.Message) wire.Message {
		switch m := m.(type) {
		case *wire.List:
			return &wire.Sessions{List: []wire.Session{{ID: 1, Cols: 80, Rows: 24, Clients: int(shown.Load())}}}
		case *wire.Attach:
			asked <- m
			time.Sleep(200 * time.Millisecond)
			shown.Add(1)
			return &wire.Attached{Session: max(m.Session, 1)}
		}
		return &wire.Title{Session: 1}
	})
	nest(cfg, client.Ask{})
	nest(cfg, client.Ask{})
	var of []string
	for range 2 {
		select {
		case a := <-asked:
			of = append(of, fmt.Sprintf("%d %t", a.Session, strings.HasPrefix(a.Place.Name, "window-")))
		case <-time.After(10 * time.Second):
			t.Fatalf("of two windows %q ask for a session", of)
		}
	}
	if slices.Sort(of); !slices.Equal(of, []string{"0 true", "1 false"}) {
		t.Errorf("two windows that start at once ask for the sessions %q", of)
	}
}

// Who starts alterm for the first time, with no settings, is told how it is controlled, once: what is typed goes to the shell
// all the same, and no settings file is made of it
func TestTheFirstStartWelcomes(t *testing.T) {
	cfg := own(t, "", "") // for its directories
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("SHELL", "/bin/sh")
	t.Chdir(t.TempDir())
	for n, welcomes := range []bool{true, false} {
		o := onTTY(t, cfg, `exec "$0" -nested`)
		if welcomes {
			o.says("one after the other")
		}
		o.types(fmt.Sprintf("echo typed$((%d+5))\r", n))
		o.says(fmt.Sprintf("typed%d", n+5))
		o.mu.Lock()
		if text := said(o.core); strings.Contains(text, "one after the other") {
			t.Errorf("start %d says so, or goes on:\n%s", n+1, text)
		}
		o.mu.Unlock()
		o.goes()
	}
	if all, _ := os.ReadDir(dir); len(all) > 0 {
		t.Errorf("the user's settings are made: %v", all)
	}
}
