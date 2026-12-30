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

// sought is what a view scrolled back, or the mode's, showed as its lines were numbered
// anew, until it is scrolled: the cell it began with, which the server says where it went, and
// where it knows of none the text. That is looked for as far as reach lines either way of where the
// view stands, 0 once found: as far into the rows held as it did, from its first on, of
// total in all. The mode's view may begin above it, where fewer lines are left under it than
// it shows.
type sought struct {
	text               *view.Shown
	from, total, reach int64
	above              int

	cell  wire.Where  // it, as its row was numbered then, by the number of the question that is out, 0 for none
	since time.Time   // when the lines were cut anew last, zero once no answer is waited for
	went  *wire.Found // the answer
}

// span is lines a session is asked for past those kept, from lo up to hi: what a motion of
// the mode goes on over, or the line or the word a selection takes
type span struct{ lo, hi int64 }

// with is the lines from lo up to hi and those of r, where it has any
func (r span) with(lo, hi int64) (int64, int64) {
	if r.lo < r.hi {
		return min(lo, r.lo), max(hi, r.hi)
	}
	return lo, hi
}

// wants has r be the line lacks, come to from another, and more past it, the more the
// further off, and reports whether it may come yet: no line past seekRows does, nor one that
// no answer brings
func (c *client) wants(s *session, r *span, from, lacks int64) bool {
	if lacks >= r.lo && lacks < r.hi {
		return !s.asked || s.coming()
	}
	far := max(lacks-from, from-lacks)
	if far >= seekRows {
		return false
	}
	r.lo, r.hi, s.asked = min(lacks, from), max(lacks+1, from), false
	if more := min(max(2*far, int64(c.page(s))), askRows/2); lacks < from {
		r.lo -= more
	} else {
		r.hi += more
	}
	return true
}

// coming reports whether the lines s lacks may come yet though asked for: an answer is out,
// or was of an update still to come. In the mode that is any with more lines, for history may
// have let go of those lacking, and that says so.
func (s *session) coming() bool { return s.asking || s.past || s.screen.Held && s.ahead > 0 }

// seeking reports whether what s's view showed is looked for yet and may be found
func (s *session) seeking() bool {
	return s.sought.reach > 0 && (!s.sought.since.IsZero() || s.coming())
}

// scrolled reports whether the pane with the focus is scrolled back from its live screen
func (c *client) scrolled() bool { return c.focus != nil && c.focus.screen.Back > 0 }

// page is the lines a page scrolls by: the screen's rows shown scrolled back, less one kept
func (c *client) page(s *session) int {
	rows := s.pane.Place.H
	if c.under(s) {
		rows--
	}
	return max(min(int(s.screen.State.Rows), rows)-1, 1)
}

// held is the lines of history s's view may be scrolled back through: none on
// the alternate screen, whose program draws every row
func held(s *session) int {
	oldest, _ := s.screen.Lines()
	return int(s.screen.Top() - oldest)
}

// scroll moves s's view back n lines, forth for n below 0, between the live
// screen and the oldest line held; a drag selecting follows its pointer's cell
func (c *client) scroll(s *session, n int) {
	if s.mode != nil {
		c.wind(s, n)
		return
	}
	back := min(max(s.screen.Back+n, 0), held(s))
	if back == s.screen.Back {
		return
	}
	s.screen.Back, s.asked, s.sought, c.owed = back, false, sought{}, true
	if sel := s.sel; sel != nil && sel.drag {
		c.extend(s)
	}
	c.trim(s)
}

// leave notes what s's view shows, for seek to find, where the State to come counts lines
// numbered anew: a width cut them, though it may be the old one again
func (c *client) leave(s *session, lines uint64) {
	if _, anew := view.Since(s.screen.State.Lines, lines); anew == 0 {
		return
	}
	m, top, back, rows := &s.sought, s.screen.Top(), int64(s.screen.Back), int64(s.screen.State.Rows)
	if m.reach == 0 { // else it is looked for still
		if m.text == nil {
			m.text, m.cell = s.screen.Shown(top-back, rows), wire.Where{Session: s.id, Lines: s.screen.State.Lines, At: wire.Spot{Row: int(-back)}}
		}
		m.from, m.total = back+rows, int64(held(s))+rows
	}
	m.reach = 2 * int64(c.page(s))
}

// arrived follows an update of s, which had cols, modes and lines before it: scrolled
// back, or in the mode, the view holds its first line, never past the oldest held, or stands
// about where a new width put that, for seek to find; the alternate screen takes it live.
// That, the lines numbered anew, and but in the mode a line it spans changed or let go of,
// drop the selection.
func (c *client) arrived(s *session, cols int32, modes core.Mode, lines uint64, dirty []uint64) {
	st := s.screen.State
	s.asked, s.past = false, false
	holds := s.screen.Held
	up, anew := view.Since(lines, st.Lines)
	flipped := (st.Modes^modes)&core.ModeAltScreen != 0
	if flipped {
		s.screen.Back, s.sought = 0, sought{}
	}
	if flipped || anew != 0 {
		s.sel = nil
	}
	switch {
	case holds && !flipped && anew == 0:
		s.screen.Back += int(up)
	case s.screen.Back > 0:
		back, m := int64(s.screen.Back)+up, &s.sought
		if st.Cols != cols && m.total > 0 {
			back = m.from*int64(held(s)+int(st.Rows))/m.total - int64(st.Rows)
		}
		s.screen.Back = int(min(max(back, min(m.reach, 1)), int64(held(s))))
	}
	if holds && (anew != 0 || s.mode.over != [2]int{c.height(s), int(st.Rows)}) {
		c.raise(s)
	}
	if s.screen.Back == 0 && !holds {
		s.sought = sought{}
	}
	if m := &s.sought; anew != 0 && m.reach > 0 && m.text != nil {
		if m.since = time.Now(); m.cell.N == 0 && m.went == nil {
			c.asksWhere(s)
		}
	}
	if holds {
		c.renewed(s, flipped || anew != 0)
		return
	}
	if sel := s.sel; sel != nil && !sel.making && !sel.taking {
		top := s.screen.Top()
		lo, hi := max(sel.cells.Start.Line-top, 0), min(sel.cells.End.Line-top, int64(st.Rows)-1)
		for y := lo; y <= hi && s.sel != nil; y++ {
			if int(y>>6) < len(dirty) && dirty[y>>6]>>(y&63)&1 != 0 {
				s.sel = nil
			}
		}
		if sel.cells.Start.Line < top-int64(max(st.History, 0)) {
			s.sel = nil
		}
	}
	c.trim(s)
}

// shows is the lines of history s's view shows, from lo up to hi
func (c *client) shows(s *session) (lo, hi int64) {
	oldest, end := s.screen.Lines()
	top := end - int64(s.screen.State.Rows)
	lo = top - int64(s.screen.Back)
	hi = min(lo+int64(c.height(s)), top)
	lo = max(lo, oldest)
	return lo, max(lo, hi)
}

// spans is the lines from lo up to hi with those the selection being made or taken spans,
// where an answer brings them all
func (c *client) spans(s *session, lo, hi int64) (int64, int64) {
	if sel := s.sel; sel != nil && (sel.making || sel.taking) {
		if a, b := min(lo, sel.cells.Start.Line), max(hi, sel.cells.End.Line+1); b-a <= askRows {
			return a, b
		}
	}
	return lo, hi
}

// wanted is the lines of history s keeps: those its view shows, those what it showed is
// looked for among and those the selection being made or taken spans or goes on over, from
// lo up to hi; and in the mode a page each way, for its motions, and those one goes on over
func (c *client) wanted(s *session) (lo, hi int64) {
	oldest, end := s.screen.Lines()
	top := end - int64(s.screen.State.Rows)
	lo = max(top-int64(s.screen.Back), oldest)
	hi = max(lo, top-int64(s.screen.Back)+int64(c.height(s)))
	if by := s.sought.reach; by > 0 {
		lo, hi = lo-by, hi+by
	}
	if m := s.mode; m != nil && s.screen.Held {
		page := int64(c.page(s))
		lo, hi = m.reach.with(lo-page, hi+page)
	}
	if lo, hi = c.spans(s, lo, hi); s.sel != nil {
		lo, hi = s.sel.reach.with(lo, hi)
	}
	lo, hi = max(lo, oldest), min(hi, top)
	return lo, max(lo, hi)
}

// waits asks for the history lines s wants and does not keep, and reports
// whether the frame waits for them: a moment, while an answer is out for lines
// the view shows, its text is looked for among or a motion goes over. That is looked for, and
// a selection's text taken, once those lines are kept, or once no answer can bring more.
func (c *client) waits(s *session) bool {
	for again := true; again; {
		if s.sought.reach > 0 && c.goes(s) {
			return true
		}
		if s.mode != nil {
			c.goOn(s)
		}
		if s.sel != nil && s.sel.short {
			c.reselect(s)
		}
		lo, hi := c.wanted(s)
		short := s.screen.History.Lacks(lo, hi) > 0
		if short && !s.asking && !s.asked {
			c.ask(s)
		}
		if again = !short || !s.asking; again {
			c.take(s, 0, nil)
			again = c.seek(s, short)
		}
	}
	if s.screen.Held {
		c.hold(s)
		if s.mode.anew && !s.seeking() { // its view is found, or is not to be
			s.mode.anew = false
			c.search(s, c.cursor(s), s.mode.back)
		}
	}
	if sel := s.sel; sel != nil && sel.taking && !s.asking && !s.asked {
		c.fetch(s, sel.next, min(sel.cells.End.Line+1, sel.next+askRows))
	}
	lo, hi := c.shows(s)
	return (s.screen.History.Lacks(lo, hi) > 0 || s.sought.reach > 0) && s.coming() && time.Since(s.since) < rowsWait ||
		s.mode != nil && s.mode.goes != nil
}

// asksWhere asks where the cell went that s's view began with
func (c *client) asksWhere(s *session) {
	c.searches++
	s.sought.cell.N = c.searches
	c.put(&s.sought.cell)
}

// went takes f where it says so of a view's, and reports whether it does. One that numbers the lines as an
// update still to come does has the last one acknowledged, behind whose Ack that comes, with no frame drawn.
func (c *client) went(f *wire.Found) bool {
	s := c.find(f.Session)
	if s == nil || f.N == 0 || s.sought.cell.N != f.N {
		return false
	}
	m := &s.sought
	if m.cell.N, m.went, c.owed = 0, f, true; !f.Found {
		m.went, m.since = nil, time.Time{}
	} else if _, anew := view.Since(s.screen.State.Lines, f.Lines); anew > 0 && s.owes {
		c.ack(s)
	}
	return true
}

// goes puts s's view where its first cell went, once the server said so of the lines as they are numbered now, and
// reports whether that is waited for yet: a moment, behind which the text is looked for
func (c *client) goes(s *session) bool {
	m := &s.sought
	if m.since.IsZero() {
		return false
	}
	if m.went != nil {
		up, anew := view.Since(s.screen.State.Lines, m.went.Lines)
		switch {
		case anew == 0:
			c.begins(s, s.screen.Top()+up+int64(m.went.First.Row))
			return false
		case anew < 0: // and cut anew since
			m.went = nil
			c.asksWhere(s)
		}
	}
	if time.Since(m.since) < rowsWait {
		return true
	}
	m.cell.N, m.went, m.since = 0, nil, time.Time{}
	return false
}

// begins has s's view begin with the line that what it showed is on now
func (c *client) begins(s *session, line int64) {
	m := &s.sought
	back := int(min(s.screen.Top()-line, int64(held(s))))
	if m.reach, m.went, m.since = 0, nil, (time.Time{}); s.screen.Held {
		s.screen.Back = back + m.above
		c.raise(s)
	} else if s.screen.Back = max(back, 0); s.screen.Back == 0 {
		*m = sought{}
	}
	s.asked = false
	c.trim(s)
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
		c.begins(s, line)
		return true
	case short:
		return false
	case m.reach < seekRows && m.text != nil && (lo > top-int64(held(s)) || hi < top):
		m.reach = min(4*m.reach, seekRows)
	default:
		*m = sought{}
	}
	if s.screen.Back == 0 && !s.screen.Held {
		*m = sought{}
	}
	s.asked = false
	c.trim(s)
	return true
}

// ask asks for the lines s's view shows that its history does not keep, else those
// s wants beside. Until s or the window changes, or an answer brings lines, it asks no more.
func (c *client) ask(s *session) {
	lo, hi := c.shows(s)
	if s.screen.History.Lacks(lo, hi) == 0 {
		lo, hi = c.wanted(s)
	}
	h := &s.screen.History
	switch end := h.First + int64(len(h.Lines)); {
	case len(h.Lines) == 0:
	case h.First <= lo && lo < end:
		lo = end
	case h.First < hi && hi <= end:
		hi = h.First
	}
	c.fetch(s, lo, hi)
}

// fetch asks for the lines from lo up to hi, and a page more each way, for lines may arrive
// before the answer, which starts at the oldest held: or as many more as came by the last
// one, twice over. A height asked for and not shown yet may move them by as many rows,
// which it asks for too.
func (c *client) fetch(s *session, lo, hi int64) {
	top, page := s.screen.Top(), int64(c.page(s))
	more := min(max(page, 2*s.ahead), max(askRows-page-(hi-lo), page))
	lo, hi = lo-more, min(hi+page, top)
	ahead := int64(s.pane.Place.H) - int64(s.screen.State.Rows)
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
	s := c.find(r.Session)
	if s == nil || !s.attached || s.of.joins > 0 {
		return nil // left, with this on its way
	}
	s.asking, c.owed = false, c.owed || s.shown
	up, anew := view.Since(s.screen.State.Lines, r.Lines)
	cols, first, n := int(s.screen.State.Cols), s.screen.Top()+up+int64(r.Row), min(r.N(), -r.Row)
	if s.past = r.Cols != cols || anew > 0; (s.past || s.screen.Held && up > 0) && s.owes {
		c.ack(s)
	}
	if s.past || anew < 0 || first < 0 || n <= 0 {
		return nil
	}
	s.ahead = max(up, 0)
	cells, held := make([]core.Cell, n*cols), make([]view.Line, n)
	r.Copy(cells)
	var extras []core.Extra
	if len(r.Planes) > 0 {
		extras, s.linked = make([]core.Extra, n*cols), true
		r.CopyExtras(extras)
		if c.follow(); c.desktop == nil {
			c.resolve(s, extras)
		}
	}
	for y := range held {
		at, end := y*cols, (y+1)*cols
		held[y] = view.Line{Cells: cells[at:end:end], Wraps: marks(r.Wraps, y)}
		if marks(r.Planes, y) {
			held[y].Extras = extras[at:end:end]
		}
	}
	if sel := s.sel; sel != nil && sel.taking {
		if next := sel.next; !sel.short {
			c.take(s, first, held)
			s.asked = s.asked && sel.next == next
		}
	}
	lo, hi := c.wanted(s)
	h, before := &s.screen.History, s.screen.History.Lacks(lo, hi)
	from, high := c.first(s), int64(c.height(s))
	meets := first <= h.First+int64(len(h.Lines)) && h.First <= first+int64(n)
	if !s.screen.Held || meets || h.Lacks(from, from+high) == high { // else of where the mode's view was, which keeps what it shows
		h.Keep(first, held)
	}
	if h.Lacks(lo, hi) < before {
		if s.asked = false; s.screen.Held { // whose rows are drawn as they come alone
			s.pane.Damage(nil, 1)
		}
		if s.sel != nil && s.sel.making {
			c.reselect(s)
		}
	}
	c.trim(s)
	return nil
}

// marks reports whether m, a bit a row as wire has them, marks row y
func marks(m []uint64, y int) bool { return y>>6 < len(m) && m[y>>6]>>(y&63)&1 != 0 }

// trim lets go of the history s keeps that it no longer wants: all of it on
// the live screen with no selection's lines to take, else what lies two pages
// past the lines wanted, and every line history no longer holds; in the mode none that
// its view shows
func (c *client) trim(s *session) {
	h := &s.screen.History
	if len(h.Lines) == 0 {
		return
	}
	wlo, whi := c.wanted(s)
	page, oldest := 2*int64(c.page(s)), s.screen.Top()-int64(max(s.screen.State.History, 0))
	if s.screen.Held {
		first := c.first(s)
		wlo, whi = c.spans(s, min(wlo, first), max(whi, first+int64(c.height(s))))
		oldest = h.First
	}
	lo := max(wlo-page, oldest, h.First)
	hi := min(whi+page, h.First+int64(len(h.Lines)))
	if lo >= hi || s.screen.Back == 0 && wlo == whi {
		*h = view.History{}
		return
	}
	h.First, h.Lines = lo, h.Lines[lo-h.First:hi-h.First]
}
