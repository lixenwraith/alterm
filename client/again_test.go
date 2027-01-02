//go:build linux || freebsd

package client

import (
	"errors"
	"io"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

// written is a file of memory with b
func written(t *testing.T, b []byte) *os.File {
	t.Helper()
	f, err := pty.Memory()
	if err == nil {
		_, err = f.WriteAt(b, 0)
	}
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// Told to become a binary, a window ends as what it is: its group, its size, its zoom beside the settings', full screen or
// not, and the copies kept, whatever their bytes, which that reads again; and where none at that path can be run it goes on
func TestAClientBecomesAnotherAsItIs(t *testing.T) {
	c, d := windowed(set(t, "[clipboard]\nkept = 3\n"), 0)
	for _, path := range []string{filepath.Join(t.TempDir(), "none"), t.TempDir(), c.cfg.File, program(t, "\x7fELF for another machine")} {
		if err := c.handle(&wire.Become{Path: path}); err != nil || c.done || !strings.Contains(c.message, path+" is no alterm that can be run; this window goes on as it is") {
			t.Errorf("to become %s it says %q, is done %v, %v", path, c.message, c.done, err)
		}
	}
	r := rand.New(rand.NewPCG(9, 9))
	any := make([]byte, 5000)
	for i := range any {
		any[i] = byte(r.IntN(256))
	}
	pressed(t, c, "ctrl_= ctrl_=")
	c.event(terminal.Event{Type: terminal.EventResize, Width: d.w, Height: d.h})
	d.full, d.grown = true, true
	for _, text := range []string{"a \"text\"\n", string(any), "\x00\xff"} {
		c.keeps(text)
	}
	self, _ := os.Executable()
	if err := c.handle(&wire.Become{Path: self}); err != nil || !c.done || c.becomes == nil || c.becomes.Path != self || !c.becomes.Window {
		t.Fatalf("to become %s: %v, %+v", self, err, c.becomes)
	}
	text, err := toml.Marshal(c.becomes.Again)
	if err != nil {
		t.Fatal(err)
	}
	again, err := ReadAgain(written(t, append([]byte("later = [1, 2]\n"), text...))) // with what a newer one would add
	want := &Again{Group: "main", Cols: d.w, Rows: d.h, Cell: d.Cell(), TextSize: c.cfg.TextSize, Fullscreen: true, Maximized: new(true), Kept: c.kept}
	if err != nil || !reflect.DeepEqual(again, want) || again.Cell == float64(again.TextSize) || len(want.Kept) != 3 {
		if again == nil {
			t.Fatal(err)
		}
		t.Errorf("it is %+v again with %d copies, alike %v; want %+v", Again{again.Group, again.Cols, again.Rows, again.Cell, again.TextSize, again.Fullscreen, again.Maximized, nil}, len(again.Kept),
			reflect.DeepEqual(again.Kept, want.Kept), Again{want.Group, want.Cols, want.Rows, want.Cell, want.TextSize, want.Fullscreen, want.Maximized, nil})
	}
	for _, text := range []string{"group = ", "kept = [\"no quotes\"]"} {
		if again, err := ReadAgain(written(t, []byte(text))); err == nil {
			t.Errorf("%s: it is %+v again", text, again)
		}
	}
	if again, err := ReadAgain(os.NewFile(1<<20, "none")); err == nil {
		t.Errorf("of no file it is %+v again", again)
	}
}

// A build with no window says so, and a window told to become it goes on, while a client in a terminal becomes it: each once
// that line is there, as the one behind it, on the server, may wait for the client to end
func TestAWindowBecomesNoneWithout(t *testing.T) {
	path := program(t, "#!/bin/sh\necho 'alterm v0.61.0 (0123456, 2027-01-02)"+Windowless+"'\nexec sleep 60\n")
	began := time.Now()
	c, _ := windowed(config.Default(), 0)
	if err := c.handle(&wire.Become{Path: path}); err != nil || c.done || c.message != path+" has no window; this window goes on as it is" {
		t.Errorf("a window says %q, is done %v, %v", c.message, c.done, err)
	}
	n := newClient(newFake(80, 24), io.Discard, config.Default())
	if err := n.handle(&wire.Become{Path: path}); err != nil || !n.done || n.becomes == nil || n.becomes.Path != path {
		t.Errorf("a client in a terminal says %q, is done %v, and becomes %+v, %v", n.message, n.done, n.becomes, err)
	}
	if took := time.Since(began); took > saysWait {
		t.Errorf("both took %v", took)
	}
}

// program is a file of text that may be run
func program(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "alterm")
	if err := os.WriteFile(path, []byte(text), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// One that begins again shows the group it showed, or where that ended the one shown last, and has the copies there were as
// far as the settings keep them; and it returns what it is told to become once its terminal is given back
func TestAClientBeginsAgainAsItWas(t *testing.T) {
	self, _ := os.Executable()
	for group, want := range map[string]uint32{"beside": 2, "gone": 1} {
		term, cfg := newFake(40, 3), set(t, "[clipboard]\nkept = 1\n")
		played := listen(t, func(s *script) {
			s.expect(&wire.Hello{Alterm: thisAlterm})
			s.send(&wire.Hello{})
			s.expect(watch(cfg))
			tree := ofTabs(0, 0, 1)
			tree.Order = append(tree.Order, 2)
			tree.Groups = append(tree.Groups, wire.Group{ID: 2, Name: "beside", Tabs: []uint32{2}, Shown: 2})
			tree.Tabs = append(tree.Tabs, wire.Tab{ID: 2, Focus: 2, Parts: []wire.Part{{ID: 2}}})
			tree.Panes = append(tree.Panes, wire.Pane{ID: 2})
			s.send(tree)
			for {
				m, err := s.r.next()
				if err != nil {
					t.Error(err)
					return
				}
				if at, ok := m.(*wire.Attach); ok {
					if at.Session != want {
						t.Errorf("of group %s it shows session %d, want %d", group, at.Session, want)
					}
					break
				}
			}
			s.send(&wire.Attached{Session: want, Cols: 40, Rows: 2}, update(want, 0, 40, 2, make([]core.Cell, 80), 0), &wire.Become{Path: self})
			for { // its focus and its ack, and then its end
				if _, err := s.r.next(); err != nil {
					break
				}
			}
		})
		err := <-runningOn(t, term, func() (terminal.Terminal, error) { return term, nil }, cfg, played, Ask{Again: &Again{Group: group, Kept: []string{"older", "newer"}}})
		as, ok := errors.AsType[*Becomes](err)
		if !ok || as.Path != self || as.Window || !reflect.DeepEqual(as.Again.Kept, []string{`"newer"`}) {
			t.Errorf("told to become %s it ends with %v, %+v", self, err, as)
		}
	}
}
