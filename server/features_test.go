//go:build linux || freebsd

package server

import (
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// Where no session outlasts its window, one that leaves takes along the group that it showed and no other window shows, and
// the last one all there are, with the server; a command of the command line's takes none, nor does a client that was told to
// come back as another binary. Where they do outlast it none ends.
func TestSessionsEndWithTheirWindow(t *testing.T) {
	const off = config.FeatureSessions
	for _, of := range []struct {
		name  string
		off   config.Features
		goes  func(s *server, a, b, script *client)
		ends  []int // of the programs, two of the first window's, in two groups, and one of the second's
		alone bool  // whether the server ends
	}{
		{"a window of two", off, func(_ *server, a, _, _ *client) { a.nc.Close() }, []int{1}, false},
		{"the other", off, func(_ *server, _, b, _ *client) { b.nc.Close() }, []int{2}, false},
		{"both", off, func(_ *server, a, b, script *client) { script.nc.Close(); a.nc.Close(); b.nc.Close() }, []int{0, 1, 2}, true},
		{"both at once", off, func(s *server, _, _, _ *client) {
			s.mu.Lock()
			all := slices.Collect(maps.Keys(s.conns))
			s.mu.Unlock()
			for _, c := range all { // each while the other is among the server's yet
				c.leaves()
			}
		}, []int{0, 1, 2}, false},
		{"a script", off, func(_ *server, _, _, script *client) { script.nc.Close() }, nil, false},
		{"one that comes back", off, func(s *server, a, _, _ *client) {
			s.leads("/bin/alterm")
			a.until("a Become", func(m wire.Message) bool { _, ok := m.(*wire.Become); return ok })
			a.nc.Close()
		}, nil, false},
		{"both, with sessions", 0, func(_ *server, a, b, script *client) { script.nc.Close(); a.nc.Close(); b.nc.Close() }, nil, false},
	} {
		start, made := fakes(3)
		var s *server
		cfg := config.Default()
		cfg.Off = of.off
		path := serve(t, cfg, start, func(is *server) { s = is })
		window := func(groups ...string) *client {
			c := dial(t, path, true)
			c.send(&wire.Watch{Reports: true, Follows: true})
			for _, g := range groups {
				c.send(&wire.Attach{Cols: 20, Rows: 5, Place: wire.Place{Name: g}})
				c.until("an Attached", func(m wire.Message) bool { _, ok := m.(*wire.Attached); return ok })
			}
			return c
		}
		a := window("one", "two")
		b := window("three")
		script := dial(t, path, true)
		script.send(&wire.Watch{Script: true})
		script.until("the tree", func(m wire.Message) bool { _, ok := m.(*wire.Tree); return ok })
		programs := []*fake{<-made, <-made, <-made}
		of.goes(s, a, b, script)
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
		within(t, of.name+": what is to end does not", func() bool { return slices.Equal(ended(), of.ends) })
		time.Sleep(20 * time.Millisecond)
		s.mu.Lock()
		left, closing := len(s.sessions), s.closing
		s.mu.Unlock()
		if got := ended(); !slices.Equal(got, of.ends) || left != 3-len(of.ends) || closing != of.alone {
			t.Errorf("%s: %v end, and %d are left, the server's end %v; want %v, and its end %v", of.name, got, left, closing, of.ends, of.alone)
		}
	}
	cfg := config.Default()
	if cfg.Off = off; newServer(cfg, nil, nil).cfg.Restore.Every != 0 {
		t.Error("what ends with its window is kept for the next server")
	}
}
