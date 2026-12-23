//go:build linux || freebsd

package server

import (
	"slices"

	"github.com/lixenwraith/alterm/core"
	lines "github.com/lixenwraith/alterm/view" // the server's own view is a client's place in a session
	"github.com/lixenwraith/alterm/wire"
)

// What a step of a search copies while it holds its session: as many rows, and no more
// cells. It takes a tenth of the time a program's longest read is fed in.
const (
	stepRows  = 256
	stepCells = 1 << 15
)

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
		s := lines.NewSearch(q.Text, lines.Spot{Line: int64(q.From.Row), X: q.From.X}, q.Back)
		var f *wire.Found
		var cells []core.Cell
		var wraps []uint64
		for f == nil && c.asked.Load() == q {
			ss := c.session(q.Session)
			if ss == nil {
				break
			}
			f, cells, wraps = ss.step(q, s, cells, wraps)
		}
		if c.asked.CompareAndSwap(q, nil) && f != nil {
			c.send(f)
		}
	}
}

// step hands s the rows it reads next, copied into the storage of cells and wraps under the
// lock and read without it, and returns q's answer once there is one. The session's lines
// are numbered for s from the top row the client had, 0.
func (ss *session) step(q *wire.Search, s *lines.Search, cells []core.Cell, wraps []uint64) (*wire.Found, []core.Cell, []uint64) {
	ss.mu.Lock()
	st := ss.state
	cols := int(st.Cols)
	top, anew := lines.Since(q.Lines, st.Lines)
	oldest := top
	if st.Modes&core.ModeAltScreen == 0 { // whose program draws every row
		oldest -= int64(st.History)
	}
	first, n := int64(0), 0
	if anew == 0 {
		first, n = s.Next(oldest, top+int64(st.Rows), max(min(stepRows, stepCells/cols), 1))
	}
	cells = slices.Grow(cells[:0], n*cols)[:n*cols]
	ss.core.Rows(cells, int(first-top), n)
	wraps = ss.core.Wraps(wraps, int(first-top), n)
	ss.mu.Unlock()
	if n == 0 {
		return &wire.Found{Session: q.Session, N: q.N, Lines: st.Lines}, cells, wraps
	}
	m, ok := s.Read(cells, cols, first, wraps)
	if !ok {
		return nil, cells, wraps
	}
	at := func(p lines.Spot) wire.Spot { return wire.Spot{Row: int(p.Line - top), X: p.X} }
	return &wire.Found{Session: q.Session, N: q.N, Found: true, Lines: st.Lines, First: at(m.Start), Last: at(m.End)}, cells, wraps
}
