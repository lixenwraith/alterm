package client

import (
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// mode is the mode that selects by keys, over the session shown, whose view holds the lines
// it shows as they were (view.Screen's Held). Its cursor is a cell of the view, so it keeps
// its row where the lines there are numbered anew.
type mode struct {
	row, x int
	col    int    // the column it keeps to from row to row
	over   [2]int // the rows of the view it was raised over last, and of its screen

	// A motion that goes on over lines not kept yet, what follows it, when its key came, and
	// the lines it wants
	goes  view.Motion
	then  func(*client, *session)
	since time.Time
	reach span

	text *typing     // a search's text as it is typed, nil while none is
	out  uint32      // the search not answered yet, by its number, 0 for none
	back bool        // it goes back
	late *wire.Found // its answer, on a line of an update still to come
	anew bool        // it is to be asked for again, of lines numbered anew

	frame view.Mode // as the last frame had it
}

// first is the line on the first row of s's view: of a live screen the strip is over the first
// row of, the next
func (c *client) first(s *session) int64 {
	first := s.screen.Top() - int64(s.screen.Back)
	if c.over(s) && c.room(s) < c.view.H {
		first++
	}
	return first
}

// over reports whether the strip, where it is there, is over the first row of s's live screen, at
// the top with no row of its own
func (c *client) over(s *session) bool {
	return c.cfg.Strip.Top && c.bare(len(c.sessions)) && c.mode == nil && s.screen.Back <= 0
}

// height is the rows of s its view shows
func (c *client) height(s *session) int {
	return max(min(int(s.screen.State.Rows), c.room(s)), 1)
}

// cursor is the cell of s's lines the mode's cursor is on: of a view smaller than it was, one
// that is there
func (c *client) cursor(s *session) view.Spot {
	return view.Spot{Line: c.first(s) + int64(min(c.mode.row, c.height(s)-1)), X: min(c.mode.x, max(int(s.screen.State.Cols)-1, 0))}
}

// enter begins the mode over s, its cursor the program's where the view shows that, else on
// the line it shows that is the nearest. A selection made before is none of the mode's.
func (c *client) enter(s *session) {
	if !s.applied {
		return // there is no line to be on yet
	}
	st, over := &s.screen.State, c.over(s)
	c.mode, c.sel, c.owed, s.screen.Held = &mode{}, nil, true, true
	c.mode.over = [2]int{c.height(s), int(st.Rows)} // in the mode the strip has one of the rows
	if over {                                       // the first, for which no other moves
		s.screen.Back = c.mode.over[0] - c.mode.over[1]
	}
	c.hold(s)
	c.follow()
	if y := int(st.CursorY) + s.screen.Back; y >= 0 && y < c.height(s) {
		c.mode.row, c.mode.x = y, int(st.CursorX)
		c.move(s, view.On, (*client).keepColumn)
	} else {
		c.toRow(s, min(max(y, 0), c.height(s)-1))
	}
}

// leaveMode ends the mode and takes its session live, where there is one
func (c *client) leaveMode() {
	s := c.shown()
	c.unsearch(s)
	c.mode, c.sel, c.owed = nil, nil, true
	if s != nil {
		s.screen.Held, s.screen.History, s.screen.Back, s.sought = false, view.History{}, 0, sought{}
	}
	c.follow()
}

// busy reports whether what a key asked in the mode is under way still: a search, or for a
// moment a motion, the line or word a selection begins with, or a copy, whose lines are on
// their way
func (c *client) busy() bool {
	m, sel := c.mode, c.sel
	return m != nil && (m.out != 0 || (m.goes != nil || sel != nil && (sel.taking || sel.begins)) && time.Since(m.since) < rowsWait)
}

// queueMost bounds the events that wait for what a key asked in the mode
const queueMost = 1 << 10

// later keeps an event of the user's for when what is under way is done, so that each does
// what it would have had it been waited for. A search may be long: the key that drops or
// leaves ends it at once, with the keys pressed since.
func (c *client) later(ev terminal.Event) bool {
	if !c.busy() || ev.Type != terminal.EventKey && ev.Type != terminal.EventPaste && ev.Type != terminal.EventMouse && ev.Type != terminal.EventMouseLeave {
		return false
	}
	if cmd, bound := c.cfg.Select.Command(ev, config.InMode); bound && c.mode.out != 0 && c.list == nil &&
		(cmd == config.CommandDrop || cmd == config.CommandLeave) {
		c.queue = c.queue[:0]
		return false
	}
	if len(c.queue) < queueMost {
		c.queue = append(c.queue, ev)
	}
	return true
}

// catchUp does what the events kept ask, until one is under way again, and reports whether
// there were any
func (c *client) catchUp() bool {
	n := 0
	for ; n < len(c.queue) && !c.busy() && !c.done; n++ {
		c.event(c.queue[n])
	}
	c.queue = append(c.queue[:0], c.queue[n:]...)
	return n > 0
}

// hold has the mode's view keep the lines it shows of the screen as they are, and let go of
// those it kept so and shows no more: come back to, they are shown as they are then. Those of
// the screen above a view that has gone down it are kept too, for history's lines to go on in
// them, and as they are at each call but for what is selected.
func (c *client) hold(s *session) {
	h, lo, top := &s.screen.History, c.first(s), s.screen.Top()
	hi := lo + int64(c.height(s))
	s.screen.Hold(min(lo, top), hi)
	from, to := c.spans(s, lo, hi)
	if from > top {
		s.screen.Renew(top, from)
		from = top
	}
	cut, end := h.First, h.First+int64(len(h.Lines))
	for i, l := range h.Lines {
		if line := h.First + int64(i); l.Live && line < from {
			cut = min(from, end)
		} else if l.Live && line >= to {
			end = max(to, cut)
			break
		}
	}
	h.First, h.Lines = cut, h.Lines[cut-h.First:end-h.First]
}

// renewed follows an update of the mode's session: where the lines are others now, those are
// shown as they are and what was under way over them is let go, but a search, which is asked
// for again; a match that waited for its line may have it, and a view that asked for lines
// history let go of meanwhile is at the oldest
func (c *client) renewed(s *session, others bool) {
	m := c.mode
	switch {
	case others:
		m.goes, m.then, m.reach, m.late, m.anew = nil, nil, span{}, nil, m.out != 0
		s.screen.History = view.History{}
		c.view.Damage(nil, 1)
	case m.late != nil:
		c.found(m.late)
	}
	c.hold(s)
	if oldest, _ := s.screen.Lines(); c.first(s) < oldest {
		c.wind(s, 0)
	}
	c.trim(s)
}

// raise has the mode's view, of another height or of lines numbered anew, begin with the text
// it holds, or as far above it as shows no row past the screen's last; its cursor stays on
// the line it was on
func (c *client) raise(s *session) {
	m, at := c.mode, &s.sought
	m.over = [2]int{c.height(s), int(s.screen.State.Rows)}
	n := max(m.over[0]-m.over[1]-(s.screen.Back-at.above), 0) - at.above
	s.screen.Back, m.row, at.above = s.screen.Back+n, max(m.row+n, 0), at.above+n
}

// turn has the mode's view begin at a line, or as near it as there are lines to show. Those
// history let go of are shown as long as they are kept, and no longer.
func (c *client) turn(s *session, first int64) {
	oldest, end := s.screen.Lines()
	rows := int64(c.height(s))
	if first < oldest && s.screen.History.Lacks(first, min(first+rows, oldest)) > 0 {
		first = oldest
	}
	if first = min(first, end-rows); first != c.first(s) {
		s.screen.Back, s.asked, s.sought, c.owed = int(s.screen.Top()-first), false, sought{}, true
	}
	c.hold(s)
}

// afresh has the mode's view begin at a line, every line shown as it is now
func (c *client) afresh(s *session, first int64) {
	s.screen.History, s.asked, c.owed = view.History{}, false, true
	c.view.Damage(nil, 1)
	c.turn(s, first)
}

// place puts the mode's cursor on p, or as near it as there are lines, the view turned no
// further than shows it, and what is selected grown to it
func (c *client) place(s *session, p view.Spot) {
	first, rows := c.first(s), int64(c.height(s))
	switch {
	case p.Line < first:
		c.turn(s, p.Line)
	case p.Line >= first+rows:
		c.turn(s, p.Line-rows+1)
	}
	first = c.first(s)
	c.mode.row, c.mode.x, c.owed = int(min(max(p.Line-first, 0), rows-1)), p.X, true
	c.grow(s)
}

// grow has what is selected end at the mode's cursor, but a search's match, which goes
func (c *client) grow(s *session) {
	switch sel := c.sel; {
	case sel == nil:
	case sel.found:
		c.sel = nil
	default:
		sel.extent, sel.making, sel.taking = c.cursor(s), true, false
		c.reselect(s)
	}
}

// move has the mode's cursor go as m does, and then does what follows: at once where the
// lines that takes are kept, else as they come, and as far as they tell once rowsWait passed
func (c *client) move(s *session, m view.Motion, then func(*client, *session)) {
	md := c.mode
	md.goes, md.then, md.since, md.reach = m, then, time.Now(), span{}
	c.goOn(s)
}

// goOn goes on with the motion under way over the lines kept by now
func (c *client) goOn(s *session) {
	m := c.mode
	if m.goes == nil {
		return
	}
	c.owed = true
	from := c.cursor(s)
	to, lacks, short := m.goes(&s.screen, from)
	if short && time.Since(m.since) < rowsWait && c.wants(s, &m.reach, from.Line, lacks) {
		return
	}
	then := m.then
	m.goes, m.then, m.reach = nil, nil, span{}
	if c.place(s, to); then != nil {
		then(c, s)
	}
}

func (c *client) keepColumn(*session) { c.mode.col = c.mode.x }

// goes is the command that has the mode's cursor go as m does
func goes(m view.Motion) func(*client, *session) {
	return func(c *client, s *session) { c.move(s, m, (*client).keepColumn) }
}

// oldest puts the cursor on the first letter of history's oldest line, and newest on that of
// the screen's last, which it shows as it is now
func (c *client) oldest(s *session) {
	first, _ := s.screen.Lines()
	c.turn(s, first)
	c.toRow(s, 0)
}

func (c *client) newest(s *session) {
	_, end := s.screen.Lines()
	c.afresh(s, end-int64(c.height(s)))
	c.toRow(s, c.height(s)-1)
}

// down is the command that takes the cursor down its column by the rows of n, up below 0,
// and with turned the view with it
func down(n func(*client, *session) int, turned bool) func(*client, *session) {
	return func(c *client, s *session) {
		by, at := int64(n(c, s)), c.cursor(s)
		oldest, _ := s.screen.Lines()
		if turned {
			c.turn(s, c.first(s)+by)
		}
		to := at.Line + by
		if by < 0 {
			to = max(to, min(oldest, c.first(s)))
		} else if to < oldest && s.screen.History.Lacks(to, to+1) > 0 {
			to = oldest // past what history let go of
		}
		c.place(s, view.Spot{Line: to, X: c.mode.col})
		c.move(s, view.On, nil)
	}
}

// toRow puts the cursor on the first letter of a row of the view
func (c *client) toRow(s *session, y int) {
	c.mode.row, c.mode.x = y, 0
	c.move(s, view.RowFirst, (*client).keepColumn)
}

// wind scrolls the mode's view back n lines, forth below 0. Its cursor stays on its line
// while that is shown and then on the row nearest it, and the pointer's drag selects on.
func (c *client) wind(s *session, n int) {
	m, was := c.mode, c.cursor(s)
	c.turn(s, c.first(s)-int64(n))
	if c.sel != nil && c.sel.drag {
		c.extend(s)
		return
	}
	m.row = int(min(max(was.Line-c.first(s), 0), int64(c.height(s)-1)))
	if c.cursor(s) != was && m.goes == nil {
		m.x = m.col
		c.move(s, view.On, nil)
	}
}

// selects is the command that begins a selection by a unit at the mode's cursor, drops one
// by that unit, and has any other be by it
func selects(by view.Unit) func(*client, *session) {
	return func(c *client, s *session) {
		switch sel := c.sel; {
		case sel == nil || sel.found:
			at := c.cursor(s)
			c.sel = &selection{anchor: at, extent: at, by: by, from: view.Selection{Start: at, End: at}, some: true}
		case sel.by == by:
			c.sel, c.owed = nil, true
		default:
			sel.by, sel.from = by, view.Selection{Start: sel.anchor, End: sel.anchor}
		}
		c.mode.since = time.Now()
		c.grow(s)
	}
}

// copies copies what is selected and leaves the mode once that is handed on
func (c *client) copies(*session) {
	if sel := c.sel; sel != nil && sel.some {
		sel.clip, sel.leaves, c.mode.since = true, true, time.Now()
		c.made()
	}
}

// drops ends the search out, or drops what is selected or the match shown, and leaves the
// mode where there is none of them
func (c *client) drops(s *session) {
	switch {
	case c.mode.out != 0:
		c.unsearch(s)
	case c.sel != nil:
		c.sel, c.owed = nil, true
	default:
		c.leaveMode()
	}
}

// press does what a key asks in the mode, none of which is the program's: over a search's
// text the keys bound there, in it its own, then with no prefix set the bindings, and in the
// window its chords; and over a text any other is typed
func (c *client) press(s *session, ev terminal.Event) {
	keys := &c.cfg.Bindings
	var cmd config.Command
	bound := false
	if c.mode.text == nil {
		cmd, bound = c.cfg.Select.Command(ev, config.InMode)
	} else if cmd, bound = keys.Command(ev, config.OverText); !bound && c.desktop != nil {
		cmd, bound = c.cfg.Chords.Command(ev, config.OverText)
	}
	if !bound && c.cfg.Prefix == (config.Chord{}) {
		cmd, bound = keys.Command(ev, config.AfterPrefix)
	}
	if !bound && c.desktop != nil {
		cmd, bound = c.cfg.Chords.Command(ev, config.InWindow)
	}
	switch {
	case bound:
		c.command(s, cmd)
	case c.mode.text != nil:
		c.typed(ev)
	}
}

// shown is how the frame has the mode: its cursor and the line that is on, of those there are,
// 0 for one history let go of, and a search's text
func (m *mode) shown(c *client, s *session) *view.Mode {
	oldest, end := s.screen.Lines()
	at := c.cursor(s)
	m.frame = view.Mode{Row: int(at.Line - c.first(s)), X: at.X, Line: int(max(at.Line-oldest+1, 0)), Lines: int(end - oldest)}
	if m.text != nil {
		m.frame.Asks, m.frame.Text = asks[m.text.back], m.text.text
	}
	return &m.frame
}
