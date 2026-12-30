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

// pace is how one that reads a session by steps lets its program write on between two: when the last
// step was, how often the session had been fed then, and whether since the step before
type pace struct {
	last time.Time
	fed  uint64
	busy bool
}

// rest waits till the next step may be: a session asleep on the lock is still to be fed
func (p *pace) rest(ss *session) {
	if p.busy || ss.fed.Load() != p.fed {
		time.Sleep(time.Until(p.last.Add(stepRest)))
	}
}

func (p *pace) stepped(fed uint64) { p.busy, p.fed, p.last = fed != p.fed, fed, time.Now() }

// seeker is a search as it goes on: its rows and their marks, copied into the same
// storage by each step, and how often its session had been fed as the last began
type seeker struct {
	q     *wire.Search
	s     finder
	cells []core.Cell
	wraps []uint64
	fed   uint64
}

// finder is what reads the rows of a search: it is handed those Next names, and with none named the search is
// over once Read had that too
type finder interface {
	Next(oldest, end int64, most int) (first int64, n int)
	Read(cells []core.Cell, cols int, first int64, wraps []uint64, names []string) (lines.Selection, bool)
}

// newSeeker is q's search, its lines numbered from the top row the client had, 0, or its answer where that is an
// expression to be refused
func newSeeker(q *wire.Search) (*seeker, *wire.Found) {
	from := lines.Spot{Line: int64(q.From.Row), X: q.From.X}
	if !q.Expr {
		return &seeker{q: q, s: lines.NewSearch(q.Text, from, q.Back)}, nil
	}
	e, err := lines.NewExpression(q.Text, from, q.Back, q.Lines)
	if err != nil {
		return nil, &wire.Found{Session: q.Session, N: q.N, Expr: true, Lines: q.Lines, Status: -1, Why: err.Error()}
	}
	return &seeker{q: q, s: e}, nil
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
		c.s.gate.join()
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
	defer c.s.gate.leave()
	for q := c.next(); q != nil; q = c.next() {
		s, f := newSeeker(q)
		for f == nil && c.asked.Load() == q {
			if c.s.gate.shut.Load() {
				c.s.gate.pass()
			}
			ss := c.session(q.Session)
			if ss == nil {
				break
			}
			c.pace.rest(ss)
			f = ss.step(s)
			c.pace.stepped(s.fed)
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
	first, n, most := int64(0), 0, max(min(stepRows, stepCells/cols), 1)
	if q.Expr { // whose matching leaves nothing of the last step's cells at hand: it is to hold no session longer
		most = (most + 1) / 2
	}
	if anew == 0 {
		first, n = s.s.Next(oldest, top+int64(st.Rows), most)
	}
	s.cells = slices.Grow(s.cells[:0], n*cols)[:n*cols]
	ss.core.Rows(s.cells, int(first-top), n)
	s.wraps = ss.core.Wraps(s.wraps, int(first-top), n)
	names := ss.names
	ss.mu.Unlock()
	var m lines.Selection
	ok := false
	if anew == 0 {
		if m, ok = s.s.Read(s.cells, cols, first, s.wraps, names); !ok && n > 0 {
			return nil
		}
	}
	f := &wire.Found{Session: q.Session, N: q.N, Found: ok, Expr: q.Expr, Lines: st.Lines, Status: -1}
	if e, is := s.s.(*lines.Expression); is {
		f.Cut = e.Cut()
	}
	if at := func(p lines.Spot) wire.Spot { return wire.Spot{Row: int(p.Line - top), X: p.X} }; ok {
		f.First, f.Last = at(m.Start), at(m.End)
	}
	return f
}

// wheresMost is how many cells a client may ask for ahead of the answers
const wheresMost = 256

// find has the cell that m asks for looked for behind those asked before it, and reports whether it
// is: not one past wheresMost
func (c *conn) find(m wire.Where) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.wheres) >= wheresMost {
		return false
	}
	c.wheres = append(c.wheres, m)
	c.finds()
	return true
}

// finds has a goroutine look for the cells asked for, where there are any and none does; under mu
func (c *conn) finds() {
	if len(c.wheres) > 0 && !c.finding {
		c.finding = true
		c.s.gate.join()
		go c.found()
	}
}

// found looks for the cells the client asks for, a step at a time, and answers each. One in a session
// let go of meanwhile is not answered: the client is told of that.
func (c *conn) found() {
	defer c.s.gate.leave()
	var p pace
	for {
		c.mu.Lock()
		if c.finding = len(c.wheres) > 0; !c.finding {
			c.mu.Unlock()
			return
		}
		m := c.wheres[0]
		c.mu.Unlock()
		if c.s.gate.shut.Load() {
			c.s.gate.pass()
		}
		var f *wire.Found
		ss := c.session(m.Session)
		if ss != nil {
			p.rest(ss)
			var fed uint64
			f, fed = ss.locate(&m)
			if p.stepped(fed); f == nil {
				continue
			}
		}
		c.mu.Lock()
		if len(c.wheres) > 0 { // the client is there
			c.wheres = c.wheres[1:]
		}
		c.mu.Unlock()
		if f != nil {
			c.send(f)
		}
	}
}

// locate goes a step on with looking for m's cell, and returns the answer once there is one, and how often
// the session had been fed. It has the core look at twice a search's rows, of which one whose cells that goes
// through counts as four, and so holds the session no longer than a search's step.
func (ss *session) locate(m *wire.Where) (f *wire.Found, fed uint64) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	st := ss.state
	at, is := ss.core.Where(m.Lines, m.At.Row, m.At.X, 2*max(min(stepRows, stepCells/int(st.Cols)), 1))
	if is == core.WhereMore {
		return nil, ss.fed.Load()
	}
	f = &wire.Found{Session: m.Session, N: m.N, Found: is == core.WhereFound, Lines: st.Lines, First: wire.Spot{Row: int(at.Y), X: int(at.X)}, Status: -1}
	f.Last = f.First
	return f, ss.fed.Load()
}
