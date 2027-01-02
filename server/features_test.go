//go:build linux || freebsd

package server

import (
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// Where no session outlasts its window, one that leaves takes along the group that it showed and no other window shows, and
// the last one all there are, with the server; a command of the command line's takes none, nor does a client that was told to
// come back as another binary, but where it is not back in time. Where they do outlast it none ends.
func TestSessionsEndWithTheirWindow(t *testing.T) { // with none beside it, as its windows are to be back in time
	const off = config.FeatureSessions
	window := func(t *testing.T, s *server, groups ...string) *client {
		c := dial(t, s.ln.Addr().String(), true)
		c.send(&wire.Watch{Reports: true, Follows: true})
		for _, g := range groups {
			c.send(&wire.Attach{Cols: 20, Rows: 5, Place: wire.Place{Name: g}})
			c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok })
		}
		return c
	}
	back := func(t *testing.T, s *server, shows ...uint32) *client {
		c := window(t, s)
		for _, id := range shows {
			c.send(&wire.Attach{Session: id, Cols: 20, Rows: 5})
			c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok })
		}
		return c
	}
	told := func(s *server, all ...*client) {
		s.leads("/bin/alterm")
		for _, c := range all {
			c.until("a Become", func(m wire.Message) bool { _, ok := m.(*wire.Become); return ok })
		}
	}
	led := func(s *server, all ...*client) { // each is told, and goes
		told(s, all...)
		for _, c := range all {
			c.nc.Close()
		}
	}
	until := func(t *testing.T, s *server, conns, awaited int) { // it knows who is there, and who is to come back
		within(t, "a window that left is there yet", func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return len(s.conns) == conns && len(s.awaited) == awaited
		})
	}
	for _, of := range []struct {
		name  string
		off   config.Features
		goes  func(t *testing.T, s *server, a, b, script *client)
		ends  []int // of the programs, two of the first window's, in two groups, and one of the second's
		alone bool  // whether the server ends
	}{
		{"a window of two", off, func(t *testing.T, _ *server, a, _, _ *client) { a.nc.Close() }, []int{1}, false},
		{"the other", off, func(t *testing.T, _ *server, _, b, _ *client) { b.nc.Close() }, []int{2}, false},
		{"both", off, func(t *testing.T, _ *server, a, b, script *client) { script.nc.Close(); a.nc.Close(); b.nc.Close() }, []int{0, 1, 2}, true},
		{"both at once", off, func(t *testing.T, s *server, _, _, _ *client) {
			s.mu.Lock()
			all := slices.Collect(maps.Keys(s.conns))
			s.mu.Unlock()
			for _, c := range all { // each while the other is among the server's yet
				c.leaves()
			}
		}, []int{0, 1, 2}, false},
		{"a script", off, func(t *testing.T, _ *server, _, _, script *client) { script.nc.Close() }, nil, false},
		{"one that comes back", off, func(t *testing.T, s *server, a, _, _ *client) {
			led(s, a)
			back(t, s, 2)
			time.Sleep(2 * s.backs)
		}, nil, false},
		{"one that comes back, and goes on to its other group", off, func(t *testing.T, s *server, a, _, _ *client) {
			led(s, a)
			back(t, s, 2, 1)
			time.Sleep(2 * s.backs)
		}, nil, false},
		{"one that is back, and goes on, before it is seen to leave", off, func(t *testing.T, s *server, a, _, _ *client) {
			told(s, a)
			back(t, s, 2, 1)
			a.nc.Close()
			time.Sleep(2 * s.backs)
		}, nil, false},
		{"one back and gone again before it is seen to leave", off, func(t *testing.T, s *server, a, _, _ *client) {
			told(s, a)
			back(t, s, 2).nc.Close()
			until(t, s, 3, 0)
			a.nc.Close()
			time.Sleep(2 * s.backs)
		}, []int{1}, false},
		{"one of two that showed a group is back, and goes on, as the other is seen to leave", off, func(t *testing.T, s *server, a, _, _ *client) {
			beside := back(t, s, 2)
			told(s, a, beside)
			a.nc.Close()
			until(t, s, 3, 1)
			back(t, s, 2, 1)
			beside.nc.Close()
			time.Sleep(2 * s.backs)
		}, []int{1}, false},
		{"one of two that showed a group is back, and goes on, before either is seen to leave", off, func(t *testing.T, s *server, a, _, _ *client) {
			beside := back(t, s, 2)
			told(s, a, beside)
			back(t, s, 2, 1)
			a.nc.Close()
			beside.nc.Close()
			time.Sleep(2 * s.backs)
		}, []int{1}, false},
		{"another that comes to another group before it is seen to leave", off, func(t *testing.T, s *server, a, _, _ *client) {
			told(s, a)
			back(t, s, 3)
			a.nc.Close()
			time.Sleep(2 * s.backs)
		}, []int{1}, false},
		{"one that is back leaves as what it was is among the server's yet", off, func(t *testing.T, s *server, a, _, _ *client) {
			told(s, a)
			back(t, s, 2)
			both := map[bool]*conn{}
			s.mu.Lock()
			for c := range s.conns {
				if c.mu.Lock(); c.views[2] != nil {
					both[c.led.IsZero()] = c
				}
				c.mu.Unlock()
			}
			s.mu.Unlock()
			both[false].leaves()
			both[true].leaves()
		}, []int{1}, false},
		{"one that shows its first group as it was told already", off, func(t *testing.T, s *server, a, _, _ *client) {
			late := window(t, s)
			late.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
			told(s, late)
			a.attach(1, 20, 5)
			late.attach(2, 20, 5)
			late.nc.Close()
			time.Sleep(2 * s.backs)
		}, []int{1}, false},
		{"one back at once, as the other is yet to be", off, func(t *testing.T, s *server, a, b, script *client) {
			script.nc.Close()
			led(s, a, b)
			back(t, s, 3).nc.Close()
			time.Sleep(s.backs / 2)
			back(t, s, 2)
			time.Sleep(2 * s.backs)
		}, []int{2}, false},
		{"one that is told again before it had its time", off, func(t *testing.T, s *server, a, b, script *client) {
			script.nc.Close()
			b.nc.Close()
			led(s, a)
			again := back(t, s, 2)
			time.Sleep(s.backs * 7 / 10)
			led(s, again)
			time.Sleep(s.backs * 6 / 10)
			back(t, s, 2)
			time.Sleep(2 * s.backs)
		}, []int{2}, false},
		{"one that was to come back", off, func(t *testing.T, s *server, a, _, _ *client) { led(s, a) }, []int{1}, false},
		{"both that were to", off, func(t *testing.T, s *server, a, b, script *client) { script.nc.Close(); led(s, a, b) }, []int{0, 1, 2}, true},
		{"both, with sessions", 0, func(t *testing.T, _ *server, a, b, script *client) { script.nc.Close(); a.nc.Close(); b.nc.Close() }, nil, false},
	} {
		t.Run(of.name, func(t *testing.T) {
			start, made := fakes(3)
			var s *server
			cfg := config.Default()
			cfg.Off = of.off
			path := serve(t, cfg, start, func(is *server) { s, is.backs = is, 200*time.Millisecond })
			a := window(t, s, "one", "two")
			b := window(t, s, "three")
			script := dial(t, path, true)
			script.send(&wire.Watch{Script: true})
			script.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
			programs := []*fake{<-made, <-made, <-made}
			of.goes(t, s, a, b, script)
			ended := func() (is []int) {
				for i, f := range programs {
					select {
					case <-f.ended:
						is = append(is, i)
					default:
					}
				}
				return is
			}
			within(t, "what is to end does not", func() bool { return slices.Equal(ended(), of.ends) })
			time.Sleep(20 * time.Millisecond)
			s.mu.Lock()
			left, closing := len(s.sessions), s.closing
			s.mu.Unlock()
			if got := ended(); !slices.Equal(got, of.ends) || left != 3-len(of.ends) || closing != of.alone {
				t.Errorf("%v end, and %d are left, the server's end %v; want %v, and its end %v", got, left, closing, of.ends, of.alone)
			}
		})
	}
	cfg := config.Default()
	if cfg.Off = off; newServer(cfg, nil, nil).cfg.Restore.Every != 0 {
		t.Error("what ends with its window is kept for the next server")
	}
}

// What a window shows is where its panes are: sent to another group, with their tab or without, they have it go along, and end as
// neither of two windows shows them any more and not as the one leaves that came to them there
func TestAWindowGoesAlongToAnotherGroup(t *testing.T) {
	for name, sends := range map[string]*wire.Change{
		"a pane": {Do: wire.PaneSend, ID: 1, Place: wire.Place{Name: "other"}},
		"a tab":  {Do: wire.TabMove, ID: 1, Place: wire.Place{Name: "other"}},
	} {
		start, made := fakes(1)
		var s *server
		cfg := config.Default()
		cfg.Off = config.FeatureSessions
		path := serve(t, cfg, start, func(is *server) { s = is })
		stays := dial(t, path, true)
		stays.send(&wire.Watch{Reports: true})
		stays.attach(0, 20, 5)
		program := <-made
		was := stays.tree.Order
		stays.send(sends)
		stays.until("another group", func(m wire.Message) bool {
			_, ok := m.(*wire.Tree)
			return ok && len(stays.tree.Order) == 1 && !slices.Equal(stays.tree.Order, was)
		})
		comes := dial(t, path, true)
		comes.send(&wire.Watch{Reports: true})
		comes.attach(1, 20, 5)
		comes.nc.Close()
		within(t, "the server does not know that it left", func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.conns) == 1 })
		time.Sleep(20 * time.Millisecond)
		select {
		case <-program.ended:
			t.Errorf("%s sent to another group ends as another window leaves it", name)
		default:
		}
		stays.nc.Close()
		within(t, name+" goes on with no window", func() bool {
			select {
			case <-program.ended:
				return true
			default:
				return false
			}
		})
	}
}

// A window hears behind the tree, each time that it asks for that, what the server read of its settings as it started: whether
// sessions outlast it, the file, and by its name what that has otherwise by now; of one that is refused by then nothing is
func TestAWindowHearsWhatTheServerRead(t *testing.T) {
	file := filepath.Join(shortDir(t), "a b.toml")
	write := func(text string) {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	const was = "session.history = 1000\nclipboard.kept = 3\n"
	write(was)
	cfg, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	c := dial(t, serve(t, cfg, nil), true)
	c.send(&wire.Watch{})
	c.until("the tree", func(m wire.Message) bool {
		if _, ok := m.(*wire.Report); ok {
			t.Error("one that asks for no reports is told")
		}
		_, ok := m.(*wire.Tree)
		return ok
	})
	for _, of := range []struct {
		is    string
		later []string
	}{
		{was, nil},
		{"session.history = 2000\nclipboard.kept = 9\n", []string{"session.history"}},
		{"session = { shell = \"/bin/a b\", history = 1000 }\nclipboard.program_paste = true\nrestore.every = 7\nfeatures.sessions = false\n",
			[]string{"session.shell", "clipboard.program_paste", "restore", "features.sessions"}},
		{"session.history = \"no\"\n", nil},
		{was + "\n", nil},
	} {
		write(of.is)
		c.send(&wire.Watch{Reports: true})
		tree := false
		r := c.until("what it read", func(m wire.Message) bool {
			_, is := m.(*wire.Tree)
			tree = tree || is
			_, ok := m.(*wire.Report)
			return ok
		}).(*wire.Report)
		want := config.Served{Sessions: true, Later: of.later, File: file}
		if got, ok := config.ParseServed(r.Text); !ok || !tree || r.At != 0 || r.Session != 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("with the file\n%sa window is told %q at %d, behind a tree %v; want %+v", of.is, r.Text, r.At, tree, want)
		}
	}
}
