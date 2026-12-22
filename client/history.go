package client

import (
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
)

// The bounds of history kept: how long a frame waits for the rows it shows, and
// the rows one History asks for
const (
	rowsWait = 50 * time.Millisecond
	askRows  = 4096
)

// scrolled reports whether the session shown is scrolled back from its live screen
func (c *client) scrolled() bool { s := c.shown(); return s != nil && s.screen.Back > 0 }

// page is the lines a page scrolls by: the screen's rows shown, less one kept
func (c *client) page(s *session) int {
	return max(min(int(s.screen.State.Rows), c.view.H-1)-1, 1)
}

// held is the lines of history s's view may be scrolled back through: none on
// the alternate screen, whose program draws every row
func held(s *session) int {
	if s.screen.State.Modes&core.ModeAltScreen != 0 {
		return 0
	}
	return int(max(s.screen.State.History, 0))
}

// scroll moves s's view back n lines, forth for n below 0, between the live
// screen and the oldest line held; a drag selecting follows its pointer's cell
func (c *client) scroll(s *session, n int) {
	back := min(max(s.screen.Back+n, 0), held(s))
	if back == s.screen.Back {
		return
	}
	s.screen.Back, s.asked, c.owed = back, false, true
	if sel := c.sel; sel != nil && sel.making {
		c.extend(s)
	}
	c.trim(s)
}

// since is how far a screen's top moved up from one State's Lines to another's, down
// below 0, and how often its lines were numbered anew between: a core adds 2^32 to
// Lines each time, so the lines it held then are none of those it holds now
func since(from, to uint64) (up, anew int64) {
	moved := int64(to - from)
	up = int64(int32(moved))
	return up, (moved - up) >> 32
}

// arrived follows an update of s, which had modes and lines before it: scrolled
// back the view holds its lines, never past the oldest held; the alternate screen
// takes the view live and drops the selection, as a change to a line it spans, that
// line leaving history and the lines numbered anew do.
func (c *client) arrived(s *session, modes core.Mode, lines uint64, dirty []uint64) {
	st := s.screen.State
	s.asked = false
	shown := s == c.shown()
	up, anew := since(lines, st.Lines)
	flipped := (st.Modes^modes)&core.ModeAltScreen != 0
	if flipped {
		s.screen.Back = 0
	}
	if shown && (flipped || anew != 0) {
		c.sel = nil
	}
	if s.screen.Back > 0 {
		s.screen.Back = int(min(max(int64(s.screen.Back)+up, 0), int64(held(s))))
	}
	if sel := c.sel; shown && sel != nil && !sel.making && !sel.taking {
		top := s.screen.Top()
		lo, hi := max(sel.cells.Start.Line-top, 0), min(sel.cells.End.Line-top, int64(st.Rows)-1)
		for y := lo; y <= hi && c.sel != nil; y++ {
			if int(y>>6) < len(dirty) && dirty[y>>6]>>(y&63)&1 != 0 {
				c.sel = nil
			}
		}
		if sel.cells.Start.Line < top-int64(max(st.History, 0)) {
			c.sel = nil
		}
	}
	c.trim(s)
}

// shows is the lines of history s's view shows, from lo up to hi
func (c *client) shows(s *session) (lo, hi int64) {
	top := s.screen.Top()
	lo = max(top-int64(s.screen.Back), top-int64(held(s)))
	return lo, max(min(lo+int64(min(int(s.screen.State.Rows), c.view.H-1)), top), lo)
}

// wanted is the lines of history s keeps: those its view shows and those the
// selection being made or taken spans, from lo up to hi
func (c *client) wanted(s *session) (lo, hi int64) {
	lo, hi = c.shows(s)
	if sel := c.sel; sel != nil && (sel.making || sel.taking) && s == c.shown() {
		top := s.screen.Top()
		lo = max(min(lo, sel.cells.Start.Line), top-int64(max(s.screen.State.History, 0)))
		hi = max(hi, min(sel.cells.End.Line+1, top), lo)
	}
	return lo, hi
}

// missing is the lines from lo up to hi that h does not keep
func missing(h *view.History, lo, hi int64) int64 {
	end := h.First + int64(len(h.Lines))
	return max(hi-lo, 0) - max(min(hi, end)-max(lo, h.First), 0)
}

// waits asks for the history lines s wants and does not keep, and reports
// whether the frame waits for them: a moment, while an answer is out for lines
// the view shows. A selection's text is taken once the lines it spans are kept,
// or once no answer can bring more.
func (c *client) waits(s *session) bool {
	lo, hi := c.wanted(s)
	if missing(&s.screen.History, lo, hi) > 0 && !s.asking && !s.asked {
		c.ask(s)
	}
	if missing(&s.screen.History, lo, hi) == 0 || !s.asking {
		c.take(s)
	}
	vlo, vhi := c.shows(s)
	return missing(&s.screen.History, vlo, vhi) > 0 && s.asking && time.Since(s.since) < rowsWait
}

// ask asks for the lines s's view shows that its history does not keep, else those
// the selection spans, and a page more each way where history holds them, for lines
// may arrive before the answer. A height asked for and not shown yet may move them by
// as many rows, which it asks for too. Until s or the window changes, or an answer
// brings lines, it asks no more.
func (c *client) ask(s *session) {
	lo, hi := c.shows(s)
	if missing(&s.screen.History, lo, hi) == 0 {
		lo, hi = c.wanted(s)
	}
	h, top, page := &s.screen.History, s.screen.Top(), int64(c.page(s))
	switch end := h.First + int64(len(h.Lines)); {
	case len(h.Lines) == 0:
	case h.First <= lo && lo < end:
		lo = end
	case h.First < hi && hi <= end:
		hi = h.First
	}
	lo, hi = max(lo-page, top-int64(max(s.screen.State.History, 0))), min(hi+page, top)
	_, rows := c.area()
	ahead := int64(rows) - int64(s.screen.State.Rows)
	lo, hi = lo+min(ahead, 0), hi+max(ahead, 0)
	s.asking, s.asked, s.since = true, true, time.Now()
	c.put(&wire.History{Session: s.id, Row: int(lo - top), N: int(min(max(hi-lo, 1), askRows))})
}

// rows keeps the history rows a History asked for, placed by the lines the
// core had sent to history as it answered: of its rows, those that were history
// to it, which lines arriving since may not yet have made history to this client.
// Numbered anew after this client's, any of them is kept, as all go with its next
// update; numbered so before, none is, as one may be written on since.
func (c *client) rows(m wire.Message) error {
	r := m.(*wire.Rows)
	i := c.find(r.Session)
	if i < 0 {
		return nil
	}
	s := c.sessions[i]
	s.asking, c.owed = false, c.owed || i == c.current
	up, anew := since(s.screen.State.Lines, r.Lines)
	cols, first, n := int(s.screen.State.Cols), s.screen.Top()+up+int64(r.Row), r.N()
	if anew == 0 {
		n = min(n, -r.Row)
	}
	if r.Cols != cols || anew < 0 || first < 0 || n <= 0 {
		return nil
	}
	cells, held := make([]core.Cell, n*cols), make([]view.Line, n)
	r.Copy(cells)
	var extras []core.Extra
	if len(r.Planes) > 0 {
		extras, s.linked = make([]core.Extra, n*cols), true
		r.CopyExtras(extras)
		c.follow()
	}
	for y := range held {
		at, end := y*cols, (y+1)*cols
		held[y] = view.Line{Cells: cells[at:end:end], Wraps: marks(r.Wraps, y)}
		if marks(r.Planes, y) {
			held[y].Extras = extras[at:end:end]
		}
	}
	lo, hi := c.wanted(s)
	before := missing(&s.screen.History, lo, hi)
	keep(&s.screen.History, first, held)
	if missing(&s.screen.History, lo, hi) < before {
		s.asked = false
	}
	c.trim(s)
	return nil
}

// marks reports whether m, a bit a row as wire has them, marks row y
func marks(m []uint64, y int) bool { return y>>6 < len(m) && m[y>>6]>>(y&63)&1 != 0 }

// keep takes lines from first on into h: joined to what it holds where they meet
// or overlap, in its place where they do not
func keep(h *view.History, first int64, lines []view.Line) {
	end, kept := first+int64(len(lines)), h.First+int64(len(h.Lines))
	if len(h.Lines) == 0 || first > kept || end < h.First {
		h.First, h.Lines = first, lines
		return
	}
	lo, hi := min(first, h.First), max(end, kept)
	joined := make([]view.Line, hi-lo)
	copy(joined[h.First-lo:], h.Lines)
	copy(joined[first-lo:], lines)
	h.First, h.Lines = lo, joined
}

// trim lets go of the history s keeps that it no longer wants: all of it on
// the live screen with no selection's lines to take, else what lies two pages
// past the lines wanted, and every line history no longer holds
func (c *client) trim(s *session) {
	h := &s.screen.History
	if len(h.Lines) == 0 {
		return
	}
	wlo, whi := c.wanted(s)
	page := 2 * int64(c.page(s))
	lo := max(wlo-page, s.screen.Top()-int64(max(s.screen.State.History, 0)), h.First)
	hi := min(whi+page, h.First+int64(len(h.Lines)))
	if lo >= hi || s.screen.Back == 0 && wlo == whi {
		*h = view.History{}
		return
	}
	h.First, h.Lines = lo, h.Lines[lo-h.First:hi-h.First]
}
