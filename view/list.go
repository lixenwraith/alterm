package view

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lixenwraith/terminal/tui"
)

// List is lines over the panes under a title, or Rows, a Sheet's or a menu's Items, Selected marked, and in the frame's foot
// what its keys do
type List struct {
	Title, Hint string
	Lines       []string
	Rows        []Row  // nil for those
	Sheet       *Sheet // nil for those
	Items       []Item // nil for those
	Opens       [2]int // the frame's cell that those open at
	Under       *List  // what they stand over, nil for the panes alone
	Selected    int

	box   tui.Region // the frame's cells that it took as it was drawn last,
	body  tui.Region // those of its lines,
	bar   tui.Region // and of its scroll bar, none where every line is in view
	lines []int      // which of it each line is, below 0 for none,
	from  int        // and the first in view
	drag  tui.ScrollDrag
	items []tui.ListItem
}

// Sheet is what a List shows in the place of lines: parts, each a heading over its rows, narrowed by a text typed
type Sheet struct {
	Typed  string
	Words  []string // what the rows were looked for by, in lower case, for each to be marked where it stands
	Of     int      // how many rows there are with nothing typed
	Notes  []string // lines over the rows
	Foot   string   // and under them what the one chosen says, and this
	Parts  []Part
	keys   int // the columns that its rows' keys take,
	name   int // and their names
	search tui.TextFieldState
}

// Part is a heading, what it is of, and the rows under it
type Part struct {
	Name, Says string
	Rows       []SheetRow
}

// SheetRow is a row: keys, each what leads it and the key itself, what they do and by what name
type SheetRow struct {
	Keys       [][2]string
	Says, Name string
	Switch, On bool // it has no key, but is turned on and off, and which it is
}

// sheetMost is the columns a sheet takes at most, keysMost those of its keys, where a row with more of them has what it
// says begin behind, and saysLeast those that this keeps before the name goes
const (
	sheetMost = 120
	keysMost  = 26
	saysLeast = 40
)

// switched is the columns that a switch takes, ahead of the name of what it turns on and off
const switched = 7

// between and noKey are what stands between two keys, and in the place of any; and leads what does ahead of the text
// typed, and seeks what that is for
const between, noKey, leads, seeks = " \u00b7 ", "-", "/ ", "type what to look for"

// The numbers of the lines that are no row: a blank, and of each part from the first on its heading, one below another
const blank, headed = -1, -2

// Fit has the columns be those that the rows by now need, for as long as it is not called again
func (s *Sheet) Fit() {
	s.keys, s.name = 0, 0
	for _, p := range s.Parts {
		for i := range p.Rows {
			s.name = max(s.name, columns(p.Rows[i].Name))
			if n := p.Rows[i].width(); n <= keysMost {
				s.keys = max(s.keys, n)
			}
		}
	}
}

func (r *SheetRow) width() (n int) {
	if r.Switch {
		return switched + columns(r.switches())
	}
	for i, k := range r.Keys {
		if i > 0 {
			n += columns(between)
		}
		n += columns(k[0] + k[1])
	}
	return n
}

// switches is the name of what a switch turns on and off, less that of its table
func (r *SheetRow) switches() string {
	_, name, _ := strings.Cut(r.Name, ".")
	return name
}

// Size is how many there are to choose from
func (l *List) Size() int {
	if l.Sheet == nil {
		return max(len(l.Lines), len(l.Rows), len(l.Items))
	}
	n := 0
	for _, p := range l.Sheet.Parts {
		n += len(p.Rows)
	}
	return n
}

// At is which of them a cell of the frame showed last, -1 for none, and whether that is the list's at all
func (l *List) At(x, y int) (i int, in bool) {
	if in = l.box.Contains(x, y); !l.body.Contains(x, y) || l.from+y-l.body.Y >= len(l.lines) {
		return -1, in
	}
	return max(l.lines[l.from+y-l.body.Y], -1), in
}

// Below is the cell of the frame under the one chosen, a little in, as it was shown last: where a menu of that opens
func (l *List) Below() [2]int {
	for y := l.from; y < min(l.from+l.body.H, len(l.lines)); y++ {
		if l.lines[y] == l.Selected {
			return [2]int{l.body.X + 4, l.body.Y + y - l.from + 1}
		}
	}
	return [2]int{l.body.X, l.body.Y}
}

// Page is how many of them a page is, as the frame showed them last
func (l *List) Page() int {
	n := 0
	for _, i := range l.lines[min(l.from, len(l.lines)):min(l.from+l.body.H, len(l.lines))] {
		if i >= 0 {
			n++
		}
	}
	return max(n-1, 1)
}

// Grab has the pointer take hold of the scroll bar where it is pressed on that, and reports whether it did
func (l *List) Grab(x, y int) bool {
	if !l.bar.Contains(x, y) {
		return false
	}
	l.scroll(l.drag.Press(y-l.bar.Y, l.bar.H, l.from, l.body.H, len(l.lines)))
	return l.drag.Active
}

// Drag moves what it holds of that, and Drop lets go of it
func (l *List) Drag(y int) bool {
	if l.drag.Active {
		l.scroll(l.drag.Drag(y-l.bar.Y, l.bar.H, l.from, l.body.H, len(l.lines)))
	}
	return l.drag.Active
}

func (l *List) Drop() { l.drag.Release() }

// edge is how many lines stay in view beside the one chosen, of h, but at an end: its heading among them
func edge(h int) int { return min(2, max(h-1, 0)/2) }

// scroll has the first line in view be line from, and the row chosen the nearest to the one that was which leaves it so
func (l *List) scroll(from int) {
	h := l.body.H
	l.from = tui.ClampScroll(from, h, len(l.lines))
	lo, hi := l.from, min(l.from+h, len(l.lines))
	if lo > 0 {
		lo += edge(h)
	}
	if hi < len(l.lines) {
		hi -= edge(h)
	}
	first, last := -1, -1
	for _, i := range l.lines[min(lo, hi):hi] {
		if i >= 0 {
			if last = i; first < 0 {
				first = i
			}
		}
	}
	if first >= 0 {
		l.Selected = min(max(l.Selected, first), last)
	}
}

// lay has the lines in be l's body, the row chosen in view with its heading and the row beside it, and draws what they stand
// on, the mark of that row, and the scroll bar in box's edge where not all of them are in view
func (l *List) lay(in, box tui.Region, th tui.Theme) {
	chosen := 0
	for at, i := range l.lines {
		if i == l.Selected {
			chosen = at
		}
	}
	h, by := in.H, edge(in.H)
	l.from = tui.ClampScroll(max(min(l.from, chosen-by), chosen+by+1-h), h, len(l.lines))
	l.box, l.body, l.bar = box, in, tui.Region{}
	if len(l.lines) > h && h > 0 {
		l.bar = box.Sub(box.W-1, in.Y-box.Y, 1, h)
		l.bar.ScrollBar(0, l.from, h, len(l.lines), tui.ScrollBarOpts{Theme: th})
	}
	l.items = slices.Grow(l.items[:0], len(l.lines))[:len(l.lines)]
	clear(l.items)
	if l.Size() == 0 || l.Selected < 0 {
		chosen = -1
	} else {
		l.items[chosen].Icon, l.items[chosen].IconStyle = th.Glyphs.Pointer, th.Ink(th.Accent, th.Selected)
	}
	in.List(l.items, chosen, l.from, tui.ListOpts{Theme: th})
}

// list draws l over the panes, and returns the cursor of a text typed in it
func (v *View) list(l *List) (cursor Cursor) {
	if l.box, l.body, l.bar = (tui.Region{}), (tui.Region{}), (tui.Region{}); v.W == 0 || v.room == 0 {
		return cursor
	}
	th := v.Theme.Full()
	th.Text = th.On(th.Raised) // as the box is drawn on
	if l.Under != nil {
		v.list(l.Under)
	}
	switch {
	case l.Sheet != nil:
		cursor = v.sheet(l, th)
	case l.Items != nil:
		v.menu(l, th)
	default:
		w := max(columns(l.Title)+2, columns(l.Hint)+1)
		for _, line := range l.Lines {
			w = max(w, columns(line)+2)
		}
		if l.Selected < 0 { // with none to mark there is as much at the right
			w += 2
		}
		wide, needs := widthsOf(l.Rows)
		in, box := v.raise(nil, max(w, needs), l.Size(), l.Title, l.Hint)
		l.lines = l.lines[:0]
		for i := range l.Size() {
			l.lines = append(l.lines, i)
		}
		l.lay(in, box, th)
		if l.Rows != nil {
			v.rows(l, in, wide, max(needs-in.W, 0), th)
		} else {
			for y := range min(in.H, len(l.lines)-l.from) {
				i := l.from + y
				v.text(in, 2, y, v.cut(l.Lines[i], in.W-2), th.On(on(i == l.Selected, th)))
			}
		}
	}
	v.paintRaised()
	return cursor
}

// on is what a row stands on, one that is chosen or not
func on(chosen bool, th tui.Theme) tui.Style {
	if chosen {
		return th.Selected
	}
	return th.Raised
}

// paintRaised has what was raised be in the window's own colors where it names one of those
func (v *View) paintRaised() {
	r := v.raised
	for y := r.Y; y < r.Y+r.H; y++ {
		v.inOwn(v.Cells[y*v.W+r.X:][:r.W])
	}
}

// sheet draws l's, in as many of the panes' rows as there are but one over it and one under: the text typed, whose cursor
// it returns, a rule that says how many rows that leaves of how many, the rows, and under a rule what the one chosen says
func (v *View) sheet(l *List, th tui.Theme) (cursor Cursor) {
	s, h, head, foot := l.Sheet, max(v.room-2, 1), 2, 0
	if v.room >= 20 {
		h = v.room - 4
	}
	in, box := v.raise(nil, min(v.W-6, sheetMost), h, l.Title, l.Hint)
	if in.H < 1 || in.W < 1 {
		return cursor
	}
	if in.H >= 12 {
		foot, head = 3, 2+min(len(s.Notes), in.H-11)
		in.Rule(in.H-foot, "", "", th)
	} else if in.H < 5 {
		head = 1
	}
	if s.search.Value() != s.Typed {
		s.search.SetValue(s.Typed)
		s.search.MoveToEnd()
	}
	in.TextField(&s.search, tui.TextFieldOpts{Placeholder: seeks, Prefix: leads, Theme: th}) // the frame's cursor is its own
	x := len(leads) + s.search.Cursor - s.search.Scroll
	cursor = typing(in.X+x, in.Y, x < in.W)
	for i := range head - 2 {
		v.text(in, 0, 1+i, v.cut(s.Notes[i], in.W), th.Faint(th.Muted, th.Raised))
	}
	if head > 1 {
		in.Rule(head-1, "", fmt.Sprintf("%d of %d", l.Size(), s.Of), th)
	}

	l.lines = l.lines[:0]
	n := 0
	for i := range s.Parts {
		if i > 0 {
			l.lines = append(l.lines, blank)
		}
		l.lines = append(l.lines, headed-i)
		for range s.Parts[i].Rows {
			l.lines, n = append(l.lines, n), n+1
		}
	}
	body := in.Sub(0, head, in.W, in.H-head-foot)
	l.lay(body, box, th)
	at := 0 // the part of the row to come, and its place there
	for y := range min(body.H, len(l.lines)-l.from) {
		switch line := l.lines[l.from+y]; {
		case line <= headed:
			p := &s.Parts[headed-line]
			to := v.text(body, 0, y, v.cut(p.Name, body.W), th.Ink(th.Accent, th.Raised)) + 2
			v.text(body, to, y, v.cut(p.Says, body.W-to), th.Faint(th.Muted, th.Raised))
			marksIn(body, y, s.Words)
		case line >= 0:
			i := line
			for at = 0; i >= len(s.Parts[at].Rows); at++ {
				i -= len(s.Parts[at].Rows)
			}
			r := &s.Parts[at].Rows[i]
			if v.sheetRow(s, r, body, y, line == l.Selected, th); foot > 0 && line == l.Selected {
				v.text(in, 0, in.H-2, v.cut(r.Says, in.W), th.Text)
				v.text(in, 0, in.H-1, v.cut(s.Foot, in.W), th.Faint(th.Muted, th.Raised))
				marksIn(in, in.H-2, s.Words)
				marksIn(in, in.H-1, s.Words)
			}
		}
	}
	if n == 0 {
		v.text(body, 0, 0, v.cut("nothing found", body.W), th.Text)
	}
	return cursor
}

// sheetRow draws a row: its keys, what they do, and at the right its name where there is room for that
func (v *View) sheetRow(s *Sheet, r *SheetRow, in tui.Region, y int, chosen bool, th tui.Theme) {
	surface := on(chosen, th)
	lead, key, says := th.Faint(th.Muted, surface), th.Ink(v.Theme.Key, surface), th.On(surface)
	if len(r.Keys) == 0 && !chosen && !r.Switch {
		says = lead
	}
	at, wide, last := min(2, in.W), r.width(), in.W-1
	end := min(at+min(max(s.keys, wide), in.W/2), in.W)
	if r.Switch {
		is := th
		is.Accent, is.Muted = th.Ink(th.Accent, surface), lead
		of := in.Sub(0, y, end, 1)
		of.Toggle(at, 0, r.On, is)
		v.text(of, at+switched, 0, r.switches(), says)
	} else if len(r.Keys) == 0 {
		v.text(in, at, y, noKey, lead)
	}
	left := in.Sub(0, y, end, 1)
	for i, k := range r.Keys {
		if i > 0 && 2+wide > end && at+columns(between+k[0]+k[1])+2 > end { // and there is more than fits
			v.text(left, at, 0, " \u2026", lead)
			break
		} else if i > 0 {
			at = v.text(left, at, 0, between, lead)
		}
		at = v.text(left, v.text(left, at, 0, k[0], lead), 0, k[1], key)
	}
	if name := last - s.name; name-s.keys-7 >= saysLeast {
		v.text(in, last-columns(r.Name), y, r.Name, lead)
		last -= columns(r.Name) + 2
	}
	v.text(in, end+3, y, v.cut(r.Says, last-end-3), says)
	marksIn(in, y, s.Words)
}
