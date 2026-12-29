//go:build linux || freebsd

package server

import (
	"math"
	"slices"
	"time"

	"github.com/lixenwraith/alterm/core"
	lines "github.com/lixenwraith/alterm/view" // the server's own view is a client's place in a session
	"github.com/lixenwraith/alterm/wire"
)

// times are when a session's shell began its commands and how long each took, by the number the
// core gives it, All's first First. They are of the last commands, no more than the session has
// lines: each has one of its own, so that every one that a mark is found of is among them.
type times struct {
	First uint32
	All   []took
}

// took is a command as wire.Command has it: when it began, and how long it took
type took struct{ Began, Took int64 }

// of is command n's, zero for one there is none of any more
func (t *times) of(n uint32) *took {
	if i := n - t.First; n != 0 && i < uint32(len(t.All)) {
		return &t.All[i]
	}
	return new(took)
}

// timed has the commands that the session's shell began by its marks, now that they moved from
// what the state had to those of st: a command is timed from its C's coming to its D's, or to that
// of any mark there is in a D's place. Both in one read, it took 0. The last is the one told of.
// Under the lock.
func (ss *session) timed(st core.State) {
	c, was, over := &ss.command, ss.state, uint32(0)
	if was.Mark == core.MarkOutput && (st.Mark != core.MarkOutput || st.Commands != was.Commands) {
		over, c.Took = was.Commands, int64(time.Since(ss.began))
		ss.times.of(over).Took = c.Took
	}
	if n := st.Commands - was.Commands; n > 0 {
		if over == 0 && (n > 1 || st.Mark != core.MarkOutput) {
			over = was.Commands + 1
		}
		ss.began = time.Now()
		c.Began, c.Took = ss.began.UnixNano(), 0
		ss.begins(st, n)
	}
	if c.Mark, c.Status = st.Mark, int(st.Status); over != 0 && len(ss.views) == 0 && !ss.isFresh() { // no one sees it
		ss.ran, ss.failed = true, ss.failed || st.Status > 0 || ss.failedFrom(over, st)
	}
}

// endsMost is how many ends of commands a read is looked through for one that failed
const endsMost = 1 << 10

// failedFrom is whether one of the commands from number n on that ended failed, but for the last of
// st, whose status that has: where a read brought more ends than one, from the last mark back
func (ss *session) failedFrom(n uint32, st core.State) bool {
	if n == st.Commands {
		return false
	}
	m := core.Mark{Y: st.Rows - 1, X: st.Cols + 1}
	for range endsMost {
		ok := false
		if m, ok = ss.core.Mark(core.MarkEnd, int(m.Y), int(m.X), true); !ok || m.Command != 0 && (m.Command < n || m.Status > 0) {
			return ok && m.Command >= n
		}
	}
	return false
}

// begins notes when the last n commands of st began, now
func (ss *session) begins(st core.State, n uint32) {
	t, most := &ss.times, uint32(max(st.History, 0)+st.Rows)
	if next := t.First + uint32(len(t.All)); next != st.Commands-n+1 { // none before is known
		t.First, t.All = st.Commands-n+1, t.All[:0]
	}
	if over := max(n, most) - most; over > 0 { // as many in one read as there are lines for
		n, t.First, t.All = most, st.Commands-most+1, t.All[:0]
	}
	if len(t.All)+int(n) > cap(t.All) {
		ss.forget(st, most-n)
		t.All = slices.Grow(t.All, max(len(t.All)/2, int(n), 16))
	}
	for range n {
		t.All = append(t.All, took{Began: ss.command.Began})
	}
}

// forget lets go of the times of commands from before the oldest that has a mark in history, whose
// marks are in the order of their commands, and of all past the last most
func (ss *session) forget(st core.State, most uint32) {
	t, gone := &ss.times, uint32(0)
	if n := uint32(len(t.All)); n > most {
		gone = n - most
	}
	// The one before may have its end alone there yet
	if m, ok := ss.core.Mark(core.MarkOutput, -int(st.History), -1, false); ok && m.Y < 0 && m.Command > t.First+gone+1 {
		gone = min(m.Command-1-t.First, uint32(len(t.All)))
	}
	t.First += gone
	if t.All = t.All[:copy(t.All, t.All[gone:])]; cap(t.All) > 1024 && len(t.All) < cap(t.All)/4 {
		t.All = slices.Clone(t.All)
	}
}

// mark finds the shell's mark m asks for among the lines a client may read now
func (ss *session) mark(m *wire.Mark) *wire.Found {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	st := ss.state
	f := &wire.Found{Session: ss.id, N: m.N, Lines: st.Lines, Status: -1}
	top, anew := lines.Since(m.Lines, st.Lines)
	if anew != 0 {
		return f
	}
	y, x, alone := max(int64(m.From.Row)-top, math.MinInt32), m.From.X, st.Modes&core.ModeAltScreen != 0
	if alone && y < 0 { // the alternate screen, whose program draws every row
		y, x = 0, -1
	}
	at, ok := ss.core.Mark(m.Kind, int(y), x, m.Back)
	if !ok || alone && at.Y < 0 {
		return f
	}
	f.Found, f.First, f.Status = true, wire.Spot{Row: int(at.Y), X: int(at.X)}, int(at.Status)
	f.Last = f.First
	is := ss.times.of(at.Command)
	f.Began, f.Took, f.Command = is.Began, is.Took, at.Command
	return f
}
