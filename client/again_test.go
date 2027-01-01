//go:build linux || freebsd

package client

import (
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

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
// not, and the copies kept, whatever their bytes, which that reads again; and where no program is at that path it goes on
func TestAClientBecomesAnotherAsItIs(t *testing.T) {
	c, d := windowed(set(t, "[clipboard]\nkept = 3\n"), 0)
	for _, path := range []string{filepath.Join(t.TempDir(), "none"), t.TempDir(), c.cfg.File} {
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
	d.full = true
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
	want := &Again{Group: "main", Cols: d.w, Rows: d.h, Cell: d.Cell(), TextSize: c.cfg.TextSize, Fullscreen: true, Kept: c.kept}
	if err != nil || !reflect.DeepEqual(again, want) || again.Cell == float64(again.TextSize) || len(want.Kept) != 3 {
		if again == nil {
			t.Fatal(err)
		}
		t.Errorf("it is %+v again with %d copies, alike %v; want %+v", Again{again.Group, again.Cols, again.Rows, again.Cell, again.TextSize, again.Fullscreen, nil}, len(again.Kept),
			reflect.DeepEqual(again.Kept, want.Kept), Again{want.Group, want.Cols, want.Rows, want.Cell, want.TextSize, want.Fullscreen, nil})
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
