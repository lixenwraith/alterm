//go:build linux || freebsd

package server

import (
	"slices"
	"time"

	"github.com/lixenwraith/alterm/core"
	lines "github.com/lixenwraith/alterm/view" // the server's own view is a client's place in a session
	"github.com/lixenwraith/alterm/wire"
)

// What a step of a search copies while it holds its session: as many rows, and no more
// cells. It takes a tenth of the time a program's longest read is fed in. While the program
// writes, a client's next step is as long after its last at least: the session, made to wait
// for the lock, sleeps, and to wake costs it more than the step does.
const (
	stepRows  = 256
	stepCells = 1 << 15
	stepRest  = 400 * time.Microsecond
)

// seeker is a search as it goes on: its rows and their marks, copied into the same
// storage by each step, and how often its session had been fed as the last began
type seeker struct {
	q     *wire.Search
	s     *lines.Search
	cells []core.Cell
	wraps []uint64
	fed   uint64
}

// newSeeker is q's search, its lines numbered from the top row the client had, 0
func newSeeker(q *wire.Search) *seeker {
	return &seeker{q: q, s: lines.NewSearch(q.Text, lines.Spot{Line: int64(q.From.Row), X: q.From.X}, q.Back)}
}

// look makes m the client's search, in the place of any before it: with no text, of none
func (c *conn) look(m *wire.Search) {
	if m.Text == "" {
		c.asked.Store(nil)
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asked.Store(m); !c.searching {
		c.searching = true
		go c.search()
	}
}

// unlook ends the client's search where it is of session id
func (c *conn) unlook(id uint32) {
	if q := c.asked.Load(); q != nil && q.Session == id {
		c.asked.Store(nil)
	}
}

// next is the search asked for last: with none the goroutine that searches ends
func (c *conn) next() *wire.Search {
	c.mu.Lock()
	defer c.mu.Unlock()
	q := c.asked.Load()
	c.searching = q != nil
	return q
}

// search looks for what the client asks for, a step at a time while that is what it asked
// for last. One in a session let go of meanwhile ends unanswered: the client is told of that.
func (c *conn) search() {
	for q := c.next(); q != nil; q = c.next() {
		s := newSeeker(q)
		var f *wire.Found
		for f == nil && c.asked.Load() == q {
			ss := c.session(q.Session)
			if ss == nil {
				break
			}
			if c.busy || ss.fed.Load() != c.fed { // a session asleep on the lock is still to be fed
				time.Sleep(time.Until(c.stepped.Add(stepRest)))
			}
			f = ss.step(s)
			c.busy, c.fed, c.stepped = s.fed != c.fed, s.fed, time.Now()
		}
		if c.asked.CompareAndSwap(q, nil) && f != nil {
			c.send(f)
		}
	}
}

// step has s read the rows it does next, copied under the lock and read without it, and
// returns its answer once there is one
func (ss *session) step(s *seeker) *wire.Found {
	ss.mu.Lock()
	q, st := s.q, ss.state
	s.fed = ss.fed.Load()
	cols := int(st.Cols)
	top, anew := lines.Since(q.Lines, st.Lines)
	oldest := top
	if st.Modes&core.ModeAltScreen == 0 { // whose program draws every row
		oldest -= int64(st.History)
	}
	first, n := int64(0), 0
	if anew == 0 {
		first, n = s.s.Next(oldest, top+int64(st.Rows), max(min(stepRows, stepCells/cols), 1))
	}
	s.cells = slices.Grow(s.cells[:0], n*cols)[:n*cols]
	ss.core.Rows(s.cells, int(first-top), n)
	s.wraps = ss.core.Wraps(s.wraps, int(first-top), n)
	bases := ss.bases
	ss.mu.Unlock()
	if n == 0 {
		return &wire.Found{Session: q.Session, N: q.N, Lines: st.Lines}
	}
	if len(bases) != 0 { // a cluster is searched as its first rune
		for i := range s.cells {
			if r := s.cells[i].Rune - core.ClusterFirst; r >= 0 && int(r) < len(bases) {
				s.cells[i].Rune = bases[r]
			}
		}
	}
	m, ok := s.s.Read(s.cells, cols, first, s.wraps)
	if !ok {
		return nil
	}
	at := func(p lines.Spot) wire.Spot { return wire.Spot{Row: int(p.Line - top), X: p.X} }
	return &wire.Found{Session: q.Session, N: q.N, Found: true, Lines: st.Lines, First: at(m.Start), Last: at(m.End)}
}
