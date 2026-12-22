package client

import (
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
)

// The bounds of history kept: how long a frame waits for the rows it shows, the rows one
// History asks for, and the lines each way a view's text is looked for among
const (
	rowsWait = 50 * time.Millisecond
	askRows  = 4096
	seekRows = 4 * askRows
)

// sought is what a view scrolled back showed as its lines were numbered anew, until it is
// scrolled. It is looked for as far as reach lines either way of where the view stands, 0
// once found: as far into the rows held as it did, from its first on, of total in all.
type sought struct {
	text               *view.Shown
	from, total, reach int64
}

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
	s.screen.Back, s.asked, s.sought, c.owed = back, false, sought{}, true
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

// leave notes what s's view shows, for seek to find, where the State to come counts lines
// numbered anew: a width cut them, though it may be the old one again
func (c *client) leave(s *session, lines uint64) {
	if _, anew := since(s.screen.State.Lines, lines); anew == 0 {
		return
	}
	m, top, back, rows := &s.sought, s.screen.Top(), int64(s.screen.Back), int64(s.screen.State.Rows)
	if m.reach == 0 { // else it is looked for still
		if m.text == nil {
			m.text = s.screen.Shown(top-back, rows)
		}
		m.from, m.total = back+rows, int64(held(s))+rows
	}
	m.reach = 2 * int64(c.page(s))
}

// arrived follows an update of s, which had cols, modes and lines before it: scrolled
// back the view holds its first line, never past the oldest held, or on a new width stands
// about where that lies, for seek to find; the alternate screen takes the view live and
// drops the selection, as a change to a line it spans, that line leaving history and the
// lines numbered anew do.
func (c *client) arrived(s *session, cols int32, modes core.Mode, lines uint64, dirty []uint64) {
	st := s.screen.State
	s.asked, s.past = false, false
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
		back, m := int64(s.screen.Back)+up, &s.sought
		if st.Cols != cols && m.total > 0 {
			back = m.from*int64(held(s)+int(st.Rows))/m.total - int64(st.Rows)
		}
		s.screen.Back = int(min(max(back, min(m.reach, 1)), int64(held(s))))
	}
	if s.screen.Back == 0 {
		s.sought = sought{}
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

// wanted is the lines of history s keeps: those its view shows, those what it showed is
// looked for among and those the selection being made or taken spans, from lo up to hi
func (c *client) wanted(s *session) (lo, hi int64) {
	lo, hi = c.shows(s)
	top := s.screen.Top()
	if reach := s.sought.reach; reach > 0 {
		lo, hi = max(lo-reach, top-int64(held(s))), min(hi+reach, top)
	}
	if sel := c.sel; sel != nil && (sel.making || sel.taking) && s == c.shown() {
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
// the view shows or its text is looked for among. That is looked for, and a selection's
// text taken, once those lines are kept, or once no answer can bring more.
func (c *client) waits(s *session) bool {
	for again := true; again; {
		lo, hi := c.wanted(s)
		short := missing(&s.screen.History, lo, hi) > 0
		if short && !s.asking && !s.asked {
			c.ask(s)
		}
		if again = !short || !s.asking; again {
			c.take(s)
			again = c.seek(s, short)
		}
	}
	lo, hi := c.shows(s)
	return (missing(&s.screen.History, lo, hi) > 0 || s.sought.reach > 0) && (s.asking || s.past) && time.Since(s.since) < rowsWait
}

// seek puts s's view where the lines kept show what it did before they were numbered anew,
// or where none do looks further off next; past seekRows, or all lines held, the view stays
// where it stands, and short of lines that did not come it is looked for as s changes. It
// reports whether s wants other lines now.
func (c *client) seek(s *session, short bool) bool {
	m, h, top := &s.sought, &s.screen.History, s.screen.Top()
	if m.reach == 0 {
		return false
	}
	at, from := top-int64(s.screen.Back), top
	if len(h.Lines) > 0 {
		from = h.First
	}
	line, ok := s.screen.Find(m.text, from, at)
	switch lo, hi := c.wanted(s); {
	case ok:
		s.screen.Back, m.reach = int(min(max(top-line, 0), int64(held(s)))), 0
	case short:
		return false
	case m.reach < seekRows && m.text != nil && (lo > top-int64(held(s)) || hi < top):
		m.reach = min(4*m.reach, seekRows)
	default:
		*m = sought{}
	}
	if s.screen.Back == 0 {
		*m = sought{}
	}
	s.asked = false
	c.trim(s)
	return true
}

// ask asks for the lines s's view shows that its history does not keep, else those
// s wants beside, and a page more each way, for lines may arrive before the answer, which
// starts at the oldest held. A height asked for and not shown yet may move them by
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
	lo, hi = lo-page, min(hi+page, top)
	_, rows := c.area()
	ahead := int64(rows) - int64(s.screen.State.Rows)
	lo, hi = lo+min(ahead, 0), hi+max(ahead, 0)
	s.asking, s.asked, s.since = true, true, time.Now()
	c.put(&wire.History{Session: s.id, Row: int(lo - top), N: int(min(max(hi-lo, 1), askRows))})
}

// rows keeps the history rows a History asked for, those that were history as its core
// answered, placed by the lines that had sent there. Rows numbered anew before this
// client's last update are not kept, as one may be written on since, nor any after it: the
// update that says so waits for the last one's Ack, whose frame would show rows gone since.
func (c *client) rows(m wire.Message) error {
	r := m.(*wire.Rows)
	i := c.find(r.Session)
	if i < 0 {
		return nil
	}
	s := c.sessions[i]
	s.asking, c.owed = false, c.owed || i == c.current
	up, anew := since(s.screen.State.Lines, r.Lines)
	cols, first, n := int(s.screen.State.Cols), s.screen.Top()+up+int64(r.Row), min(r.N(), -r.Row)
	if s.past = r.Cols != cols || anew > 0; s.past && s.owes {
		c.ack(s)
	}
	if s.past || anew < 0 || first < 0 || n <= 0 {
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
