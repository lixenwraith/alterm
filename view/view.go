// Package view lays sessions out as a client shows them: a session's screen and, below or above
// it, a strip of tabs and what stands beside those, drawn in cells, with lines such as the
// server's sessions shown in the screen's place. Tabs, windows and sessions differ in how they
// look here and in nothing they do. doc/todo.md has what is owed.
package view

import (
	"math/bits"
	"slices"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Screen is a session's screen as a client keeps it: State.Cols by State.Rows
// cells, a bit for each row that wraps and the state beside them, its view
// scrolled Back lines into the History kept above it. Extras are the cells', none
// where no cell holds one, Palette the colors its program set, nil for none, and
// Names its clusters' runes, by their number less core.ClusterFirst.
type Screen struct {
	State   core.State
	Cells   []core.Cell
	Extras  []core.Extra
	Wraps   []uint64
	Palette *Palette
	Names   []string
	Back    int // below 0 where Held, by as many rows as a view shorter than the screen has gone down it
	History History
	Held    bool // the view shows the lines History keeps, the screen's own among them as they were
}

// Palette is colors a program set, as core's Palette gives them, or a window's own: 256
// by index, then its foreground and background, each 1<<24 | R<<16 | G<<8 | B, 0 for one
// that is not set
type Palette [258]uint32

// Own is a window's own colors, its foreground, its background and the palette's first, but
// those the terminal draws so by itself: nil where that is each of them
func Own(foreground, background color.RGB, first []color.RGB) *Palette {
	p := new(Palette)
	set := func(i int, c, drawn color.RGB) {
		if c != drawn {
			p[i] = 1<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
		}
	}
	fg, bg := terminal.CellColors(terminal.Cell{Attrs: plain})
	set(256, foreground, fg)
	set(257, background, bg)
	for i, c := range first {
		fg, _ := terminal.CellColors(terminal.Cell{Fg: color.RGB{R: uint8(i)}, Attrs: terminal.AttrFg256})
		set(i, c, fg)
	}
	if *p == (Palette{}) {
		return nil
	}
	return p
}

// over is the colors p sets over those of under, either nil for none; both lie in dst
func (p *Palette) over(under, dst *Palette) *Palette {
	switch {
	case p == nil:
		return under
	case under == nil:
		return p
	}
	for i, c := range p {
		if c == 0 {
			c = under[i]
		}
		dst[i] = c
	}
	return dst
}

// History is lines above a screen a client keeps while a view shows them, from
// line First on
type History struct {
	First int64
	Lines []Line
}

// Line is a line above a screen: cells of the screen's width, their extras where
// any may hold one, and whether its text goes on in the next; Live, it was the screen's own
// as it was kept, and its program may have written on it since
type Line struct {
	Cells  []core.Cell
	Extras []core.Extra
	Wraps  bool
	Live   bool
}

// lastLine bounds the lines a view numbers, so no count a server sends overflows
const lastLine = 1 << 62

// Top is the line of the screen's top row: the lines sent to history before it
func (s *Screen) Top() int64 { return int64(min(s.State.Lines, lastLine)) }

// Since is how far a screen's top moved up from one State's Lines to another's, down
// below 0, and how often its lines were numbered anew between: a core adds 2^32 to
// Lines each time, so the lines it held then are none of those it holds now
func Since(from, to uint64) (up, anew int64) {
	moved := int64(to - from)
	up = int64(int32(moved))
	return up, (moved - up) >> 32
}

// Row is a line's cells and whether its text goes on in the line below: a
// screen row from line Top on, a line its History holds above it, or in its place where
// Held; ok is false for a line neither holds
func (s *Screen) Row(line int64) (cells []core.Cell, wraps, ok bool) {
	y := line - s.Top()
	if y < 0 || s.Held {
		if l := s.History.line(line); l != nil {
			return l.Cells, l.Wraps, true
		}
	}
	cols, rows := int(s.State.Cols), int(s.State.Rows)
	if y < 0 || y >= int64(rows) || len(s.Cells) != cols*rows {
		return nil, false, false
	}
	i := int(y)
	return s.Cells[i*cols : (i+1)*cols], i>>6 < len(s.Wraps) && s.Wraps[i>>6]>>(i&63)&1 != 0, true
}

// Lacks is how many of the lines from lo up to hi h does not keep
func (h *History) Lacks(lo, hi int64) int64 {
	end := h.First + int64(len(h.Lines))
	return max(hi-lo, 0) - max(min(hi, end)-max(lo, h.First), 0)
}

// Keep takes lines from first on into h: joined to those it keeps, which stay as they are,
// where they meet or overlap, and in their place where they do not
func (h *History) Keep(first int64, lines []Line) {
	end, kept := first+int64(len(lines)), h.First+int64(len(h.Lines))
	if len(h.Lines) == 0 || first > kept || end < h.First {
		h.First, h.Lines = first, lines
		return
	}
	lo := min(first, h.First)
	joined := make([]Line, max(end, kept)-lo)
	copy(joined[first-lo:], lines)
	copy(joined[h.First-lo:], h.Lines)
	h.First, h.Lines = lo, joined
}

// line is the line numbered so of those h holds, nil for none
func (h *History) line(line int64) *Line {
	if line < h.First || line-h.First >= int64(len(h.Lines)) {
		return nil
	}
	return &h.Lines[line-h.First]
}

// extras is the extras of a line's cells, as Row has the cells, none where none is
// known to hold one
func (s *Screen) extras(line int64) []core.Extra {
	y := line - s.Top()
	if y < 0 || s.Held {
		if l := s.History.line(line); l != nil {
			return l.Extras
		}
	}
	cols, rows := int(s.State.Cols), int(s.State.Rows)
	if y >= 0 && y < int64(rows) && len(s.Extras) == cols*rows {
		return s.Extras[int(y)*cols : int(y+1)*cols]
	}
	return nil
}

// Hold has History keep the screen's own lines from lo up to hi as they are now, but those
// it keeps already
func (s *Screen) Hold(lo, hi int64) {
	if lo, hi = s.own(lo, hi); s.History.Lacks(lo, hi) > 0 {
		s.History.Keep(lo, s.lines(lo, hi))
	}
}

// Renew has History keep them as they are now though it keeps some already: what it keeps
// holds them, or meets them
func (s *Screen) Renew(lo, hi int64) {
	if lo, hi = s.own(lo, hi); lo < hi {
		lines := s.lines(lo, hi)
		s.History.Keep(lo, lines)
		copy(s.History.Lines[lo-s.History.First:], lines)
	}
}

// own is the lines from lo up to hi that are the screen's own, none where it has no cells
func (s *Screen) own(lo, hi int64) (int64, int64) {
	if top := s.Top(); len(s.Cells) == int(s.State.Cols)*int(s.State.Rows) {
		return max(lo, top), min(hi, top+int64(s.State.Rows))
	}
	return 0, 0
}

// lines is copies of the screen's own from lo up to hi
func (s *Screen) lines(lo, hi int64) []Line {
	lines, at, cols := make([]Line, hi-lo), int(lo-s.Top()), int(s.State.Cols)
	cells := slices.Clone(s.Cells[at*cols : (at+len(lines))*cols])
	var extras []core.Extra
	if len(s.Extras) == len(s.Cells) {
		extras = slices.Clone(s.Extras[at*cols : (at+len(lines))*cols])
	}
	for i := range lines {
		y, from, to := at+i, i*cols, (i+1)*cols
		lines[i] = Line{Cells: cells[from:to:to], Wraps: y>>6 < len(s.Wraps) && s.Wraps[y>>6]>>(y&63)&1 != 0, Live: true}
		if extras != nil {
			lines[i].Extras = extras[from:to:to]
		}
	}
	return lines
}

// Link is the number of the link the cell at p is part of, 0 for none
func (s *Screen) Link(p Spot) uint32 {
	if e := s.extras(p.Line); p.X >= 0 && p.X < len(e) {
		return e[p.X].Link
	}
	return 0
}

// List is lines shown in the screen's place under a title, Selected marked
type List struct {
	Title    string
	Lines    []string
	Selected int
}

// Frame is what a frame shows: a session's screen, nil for none, the cells
// Selected and those of Link, and its tab, Current, among Tabs; on the strip the pieces at its
// sides, the prefix's name, and a message in the tabs' place. Bare, the strip has no row of its
// own, and is over one of the screen's while it has more to say, as that the prefix Leads.
type Frame struct {
	Screen      *Screen
	Selected    *Selection
	Link        uint32  // the link whose cells are marked, 0 for none
	Left, Right []Piece // neither these nor Tabs change once a frame had them: a change is another list
	Tabs        []Tab
	Current     int
	Leads       bool
	Prefix      string // "" too where a piece shows that it leads a command
	Message     string
	List        *List
	Mode        *Mode // the mode that selects by keys, nil where it is off
	Bare        bool
}

// room is how many of a frame's h rows are its screen's or its list's: all but the strip's
func (f *Frame) room(h int) int {
	if f.Bare && !f.Leads && f.Message == "" && (f.List != nil || f.Mode == nil && (f.Screen == nil || f.Screen.Back <= 0)) {
		return h
	}
	return max(h-1, 0)
}

// Mode is what a frame shows of the mode that selects by keys: its cursor, the terminal's
// in the place of the program's, which line that is on, and a text as it is typed
type Mode struct {
	Row, X      int    // the cursor's cell in the view
	Line, Lines int    // its line, from the oldest on, 1, of as many
	Asks, Text  string // what is typed on the strip, "" for nothing, and what of it is
}

// View is a frame W by H cells and what drawing the next one needs: the rows of
// the screen shown that changed since the last
type View struct {
	W, H  int
	Cells []terminal.Cell
	// Name tells the terminal what runes a number in a cell stands for, "" for none, for the
	// clusters in the texts a view writes itself; nil, each of those is drawn as its first rune
	Name func(n rune, runes string)
	// Own is the colors of a window's own, nil for none: under those a program sets, and alone
	// where no program draws, on the strip, in a list and past a screen
	Own *Palette
	// Bar is the strip's own style and Lit that of what is lit on it, nil for this package's;
	// with Center the tabs stand in its middle, and else behind what is at its left; Top has it
	// be the frame's first row, and else its last
	Bar, Lit    *terminal.Cell
	Center, Top bool

	damaged    []uint64        // screen rows changed since the last Draw, a bit each
	whole      bool            // every cell is drawn at the next Draw
	room       int             // the rows the last Draw had but for the strip's,
	body       []terminal.Cell // their cells,
	above      int             // how many lie above them, the strip's at the top,
	lead       int             // and how many of the live screen's first the strip is over
	shown      *Screen         // the screen it showed, and its size
	cols, rows int
	listed     bool
	held       bool      // it held its lines, from line first on
	first      int64     // which is 0 where it did not
	back       int       // the lines it was scrolled back by
	sel        Selection // the cells selected, where selected is set
	selected   bool
	link       uint32         // the link marked
	set        *Palette       // the colors its program set
	palette    *Palette       // those its cells were drawn in, its program's over the window's own
	mixed      Palette        // where there are both
	turned     bool           // its program had the screen reversed
	under      [][]core.Extra // a row's extras where an underline's index is read otherwise by those two, else none
	stripped   stripped       // what the strip shows, drawn at the next Draw where restrip is set
	restrip    bool
	inks       []core.Extra         // its cells' underlines, none where none has a color
	typed      int                  // the strip's cell a text typed on it goes on at
	own        map[string]*owned    // the clusters in the strip and a list, by their runes
	taken      [ownMost / 64]uint64 // a bit for each number they have
}

// owned is a cluster in a text the view writes itself: its number, and whether what was
// drawn since numbers were last taken back holds it
type owned struct {
	n     rune
	drawn bool
}

// ownFirst and ownMost are the numbers a view gives, past those of any core's clusters
const ownFirst, ownMost = core.ClusterFirst + core.ClusterMost, terminal.ClusterMost - core.ClusterMost

// The cells a view draws: the terminal's own colors, a list's line chosen in reverse
// video, and its title bold
const (
	plain = terminal.AttrFgDefault | terminal.AttrBgDefault
	bar   = plain | terminal.AttrReverse
	lit   = plain | terminal.AttrBold
)

// Resize makes the frame w by h cells, every one drawn at the next Draw
func (v *View) Resize(w, h int) {
	v.W, v.H = max(w, 0), max(h, 0)
	if n := v.W * v.H; cap(v.Cells) >= n {
		v.Cells = v.Cells[:n]
	} else {
		v.Cells = make([]terminal.Cell, n)
	}
	v.damaged = make([]uint64, (v.H+63)>>6)
	v.whole, v.restrip = true, true
}

// Damage marks the rows of the screen shown that changed, as an update marks
// them: after a scroll every row moved, so each is drawn at the next Draw
func (v *View) Damage(rows []uint64, scrolled int) {
	for i := range v.damaged {
		switch {
		case scrolled != 0:
			v.damaged[i] = ^uint64(0)
		case i < len(rows):
			v.damaged[i] |= rows[i]
		}
	}
}

// Draw makes Cells the frame f shows and returns its cursor. A screen is drawn whole when it
// is not the one drawn last, or its size, the rows it has, its palette or what is marked
// changed, a selection or a link, or its program reversed it or put it back, and else only
// its rows damaged since; scrolled back, every row is drawn, each line from the screen or
// the history kept, but where those are held and none was damaged.
func (v *View) Draw(f *Frame) terminal.Cursor {
	rows := f.room(v.H)
	s, listed := f.Screen, f.List != nil
	cols, srows, back, palette, turned := 0, 0, 0, (*Palette)(nil), false
	if s != nil {
		cols, srows, back, palette = int(s.State.Cols), int(s.State.Rows), max(s.Back, 0), s.Palette
		turned = s.State.Modes&core.ModeReverseScreen != 0
	}
	moved := back != v.back
	held := s != nil && s.Held
	if held || v.held {
		moved = held != v.held || s.first() != v.first
	}
	lead := 0
	if v.Top && f.Bare && rows < v.H && !listed && !held && back == 0 { // the strip is over the first, and nothing moves
		lead = 1
	}
	remarked := (f.Selected != nil || v.selected) && v.reselect(f.Selected) || f.Link != v.link || palette != v.set || turned != v.turned
	if v.whole || listed || listed != v.listed || rows != v.room || s != v.shown || cols != v.cols || srows != v.rows || lead != v.lead || moved || remarked {
		v.anew(f, rows, lead)
	}
	w, h := min(cols, v.W), min(srows-lead, rows)
	switch {
	case listed:
		v.list(f.List, rows)
		v.inOwn(v.body)
	case held:
		if len(s.Cells) == cols*srows && marked(v.damaged) {
			v.scrolled(s, s.first(), w, h)
		}
	case s != nil && len(s.Cells) == cols*srows && back == 0 && lead == 0:
		for i, word := range v.damaged {
			for ; word != 0; word &= word - 1 {
				if y := i<<6 | bits.TrailingZeros64(word); y < h {
					copy(v.body[y*v.W:y*v.W+w], s.Cells[y*cols:y*cols+w])
				}
			}
		}
		if v.dressed() {
			v.dress(s, s.Top(), w, h)
		}
	case s != nil && len(s.Cells) == cols*srows:
		v.scrolled(s, s.Top()-int64(back-lead), w, h)
	}
	clear(v.damaged)
	return v.finish(f)
}

// Extras is, in dst's storage, the extras of each row of the frame the last Draw
// made, as the terminal takes a plane beside its cells, an underline's index read as
// its cells' are: nil for a row that holds none. may marks the screen's rows that may hold
// one, a bit each: of the live screen no other row is read.
func (v *View) Extras(dst [][]core.Extra, may []uint64) [][]core.Extra {
	dst = v.kept(dst, may)
	if v.palette != nil || v.turned {
		for y, e := range dst[min(v.above, v.H):] {
			if e != nil && y < len(v.under) && len(v.under[y]) > 0 {
				dst[v.above+y] = v.under[y]
			}
		}
	}
	if v.Inked() {
		dst[v.barred()] = v.inks
	}
	return dst
}

// kept is Extras as the session keeps them
func (v *View) kept(dst [][]core.Extra, may []uint64) [][]core.Extra {
	dst = slices.Grow(dst[:0], v.H)[:v.H]
	clear(dst)
	s := v.shown
	if s == nil || v.listed {
		return dst
	}
	n, w := min(v.rows-v.lead, v.room), min(v.cols, v.W)
	if !v.held && v.back == 0 && v.lead == 0 {
		if len(s.Extras) != v.cols*v.rows {
			return dst
		}
		for y := range n {
			if y>>6 < len(may) && may[y>>6]>>(y&63)&1 != 0 {
				dst[v.above+y] = s.Extras[y*v.cols:][:w]
			}
		}
		return dst
	}
	top := s.Top() - int64(v.back-v.lead)
	if v.held {
		top = v.first
	}
	for y := range n {
		if e := s.extras(top + int64(y)); e != nil {
			dst[v.above+y] = e[:min(len(e), w)]
		}
	}
	return dst
}

// anew blanks the frame's rows but the strip's, has every one drawn and takes how f shows
// its screen, which a later frame is drawn whole for a change of
func (v *View) anew(f *Frame, rows, lead int) {
	if v.above, v.lead = 0, lead; v.Top && rows < v.H {
		v.above = 1
	}
	v.body = v.Cells[v.above*v.W:][:rows*v.W]
	blank := []terminal.Cell{{Attrs: plain}}
	v.inOwn(blank)
	fill(v.body, blank[0])
	for i := range v.damaged {
		v.damaged[i] = ^uint64(0)
	}
	s := f.Screen
	v.restrip = v.restrip || f.List != nil || v.listed || rows != v.room // with a list, which holds numbers too
	v.whole, v.listed, v.room, v.shown, v.link = false, f.List != nil, rows, s, f.Link
	v.cols, v.rows, v.back, v.set, v.palette, v.turned, v.held, v.first = 0, 0, 0, nil, nil, false, false, 0
	if s != nil {
		v.cols, v.rows, v.back, v.set = int(s.State.Cols), int(s.State.Rows), max(s.Back, 0), s.Palette
		v.palette = v.set.over(v.Own, &v.mixed)
		v.turned = s.State.Modes&core.ModeReverseScreen != 0
		if v.held = s.Held; v.held {
			v.first = s.first()
		}
	}
}

// first is the line on s's view's first row
func (s *Screen) first() int64 { return s.Top() - int64(s.Back) }

// marked reports whether m marks a row
func marked(m []uint64) bool { return slices.ContainsFunc(m, func(w uint64) bool { return w != 0 }) }

// barred is the frame's row that is the strip's, where it has one
func (v *View) barred() int {
	if v.above > 0 {
		return 0
	}
	return v.room
}

// finish draws the strip of the frame f shows where it differs from the one
// drawn last, and returns its cursor: apart from Draw, so no more than the view
// and the frame are held across the copies of its rows
func (v *View) finish(f *Frame) terminal.Cursor {
	rows := v.room
	if v.H > 0 && v.restripped(f) {
		if rows < v.H {
			row := v.Cells[v.barred()*v.W:][:v.W]
			v.strip(row)
			v.inOwn(row)
		}
		v.takeBack()
	}
	s, m := f.Screen, f.Mode
	if s == nil || f.List != nil || v.H == 0 || m == nil && s.State.Modes&core.ModeCursorVisible == 0 {
		return terminal.Cursor{}
	}
	x, y, shape := int(s.State.CursorX), int(s.State.CursorY)+v.back-v.lead, terminal.CursorShape(s.State.Cursor)
	switch {
	case m != nil && m.Asks != "":
		return terminal.Cursor{X: v.typed, Y: v.barred(), Shape: terminal.CursorBlock, Visible: v.typed < v.W}
	case m != nil:
		x, y, shape = m.X, m.Row, terminal.CursorBlock
		if at := (Spot{v.first + int64(y), x}); v.selected && !at.before(v.sel.Start) && !v.sel.End.before(at) {
			shape = terminal.CursorUnderline // a block would show a reversed cell as any other
		}
	}
	return terminal.Cursor{X: x, Y: v.above + y, Shape: shape,
		Visible: x >= 0 && y >= 0 && x < min(v.cols, v.W) && y < min(v.rows-v.lead, rows)}
}

// reselect takes sel as the cells selected, nil for none, and reports whether
// they changed
func (v *View) reselect(sel *Selection) bool {
	was, wasSelected := v.sel, v.selected
	if v.selected = sel != nil; v.selected {
		v.sel = *sel
	}
	return v.selected != wasSelected || v.selected && v.sel != was
}

// scrolled draws every row of a screen w by h scrolled back to line top: the
// lines kept above it, then its own, the cells selected and a link's marked
func (v *View) scrolled(s *Screen, top int64, w, h int) {
	for y := range h {
		out := v.body[y*v.W : y*v.W+w]
		if cells, _, ok := s.Row(top + int64(y)); ok && len(cells) >= w {
			copy(out, cells)
		} else {
			fill(out, terminal.Cell{Attrs: plain})
		}
	}
	if v.dressed() {
		for i := range v.damaged {
			v.damaged[i] = ^uint64(0)
		}
		v.dress(s, top, w, h)
	}
}

// dressed reports whether a row is drawn otherwise than as its cells lie
func (v *View) dressed() bool { return v.selected || v.link != 0 || v.palette != nil || v.turned }

// dress turns the rows damaged, w by h of screen s from line top on, where its program
// reversed it, and marks them
func (v *View) dress(s *Screen, top int64, w, h int) {
	reads := (v.palette != nil || v.turned) && (len(s.Extras) > 0 || len(s.History.Lines) > 0)
	if reads && len(v.under) < h {
		v.under = append(v.under, make([][]core.Extra, h-len(v.under))...)
	}
	for i, word := range v.damaged {
		for ; word != 0; word &= word - 1 {
			if y := i<<6 | bits.TrailingZeros64(word); y < h {
				if v.turned {
					turn(v.body[y*v.W : y*v.W+w])
				}
				v.mark(s, y, top+int64(y), w)
				if reads {
					e := s.extras(top + int64(y))
					v.under[y] = v.indexed(v.under[y][:0], e[:min(len(e), w)])
				}
			}
		}
	}
}

// indexed is extras, in dst's storage, with the index of each underline's color read as a
// cell's is: turned where the screen is, and the color its program set in its place; none
// where no color is by index
func (v *View) indexed(dst, extras []core.Extra) []core.Extra {
	for x := range extras {
		if extras[x].Kind != core.UnderIndex {
			continue
		}
		if len(dst) == 0 {
			dst = append(dst, extras...)
		}
		e := &dst[x]
		if v.turned {
			e.Under.R = opposite(e.Under.R)
		}
		v.palette.under(e)
	}
	return dst
}

// under has e be the color p sets where it is by an index that p does set
func (p *Palette) under(e *core.Extra) {
	if p != nil && e.Kind == core.UnderIndex && p[e.Under.R] != 0 {
		e.Under, e.Kind = rgb(p[e.Under.R]), core.UnderRGB
	}
}

// turn draws cells as xterm does those of a reversed screen: the terminal's own
// foreground and background change places, as the palette's 0 and 7 do and its 8 and
// 15, and no other color. No cell names the terminal's background as its foreground,
// so one in either of the two has its colors swapped and is reversed.
func turn(cells []terminal.Cell) {
	const fg, bg, next = terminal.AttrFgColor, terminal.AttrBgColor, terminal.AttrBgColor / terminal.AttrFgColor
	for i := range cells {
		c := &cells[i]
		if c.Attrs&terminal.AttrFg256 != 0 {
			c.Fg.R = opposite(c.Fg.R)
		}
		if c.Attrs&terminal.AttrBg256 != 0 {
			c.Bg.R = opposite(c.Bg.R)
		}
		if a := c.Attrs; a&plain != 0 {
			c.Fg, c.Bg = c.Bg, c.Fg
			c.Attrs = (a&^(fg|bg) | a&fg*next | a&bg/next) ^ terminal.AttrReverse
		}
	}
}

// opposite is the palette's index a reversed screen draws index i as
func opposite(i uint8) uint8 {
	if i < 16 && (i&7 == 0 || i&7 == 7) {
		return i ^ 7
	}
	return i
}

// paint draws cells in the colors p sets: those of an index it sets, and those of the
// terminal's own foreground and background where it sets one
func (p *Palette) paint(cells []terminal.Cell) {
	for i := range cells {
		c := &cells[i]
		if read := c.Attrs & terminal.AttrFgColor; read != 0 {
			fg := p[256]
			if read&terminal.AttrFgDefault == 0 {
				fg = p[c.Fg.R]
			}
			if fg != 0 {
				c.Fg, c.Attrs = rgb(fg), c.Attrs&^terminal.AttrFgColor
			}
		}
		if read := c.Attrs & terminal.AttrBgColor; read != 0 {
			bg := p[257]
			if read&terminal.AttrBgDefault == 0 {
				bg = p[c.Bg.R]
			}
			if bg != 0 {
				c.Bg, c.Attrs = rgb(bg), c.Attrs&^terminal.AttrBgColor
			}
		}
	}
}

// inOwn draws cells of no program's in the window's own colors
func (v *View) inOwn(cells []terminal.Cell) {
	if v.Own != nil {
		v.Own.paint(cells)
	}
}

// rgb is a color of a Palette's that is set
func rgb(set uint32) color.RGB {
	return color.RGB{R: uint8(set >> 16), G: uint8(set >> 8), B: uint8(set)}
}

// mark shows the cells of frame row y, which shows line of s, as far as w columns,
// as the frame has them beside what lies in them: in the colors their program and the
// window set, the link's underlined, but where its program does, and those selected
func (v *View) mark(s *Screen, y int, line int64, w int) {
	if v.palette != nil {
		v.palette.paint(v.body[y*v.W : y*v.W+w])
	}
	if v.link != 0 {
		for x, e := range s.extras(line) {
			if e.Link == v.link && x < w {
				v.body[y*v.W+x].Attrs ^= terminal.AttrUnderline
			}
		}
	}
	if v.selected {
		v.reverse(y, line, w)
	}
}

// reverse shows the cells selected of frame row y, which shows line, in reverse
// video, as far as w columns
func (v *View) reverse(y int, line int64, w int) {
	sel := v.sel
	if line < sel.Start.Line || line > sel.End.Line {
		return
	}
	x0, x1 := 0, w-1
	if line == sel.Start.Line {
		x0 = max(sel.Start.X, 0)
	}
	if line == sel.End.Line {
		x1 = min(sel.End.X, w-1)
	}
	if x0 > x1 {
		return
	}
	row := v.body[y*v.W+x0 : y*v.W+x1+1]
	for i := range row {
		row[i].Attrs ^= terminal.AttrReverse
	}
}

// list draws l in the screen's rows: its title, then its lines from one that
// keeps Selected in view, Selected marked
func (v *View) list(l *List, rows int) {
	if v.W == 0 {
		return
	}
	first := max(l.Selected-(rows-1)+1, 0)
	for y := range min(rows, len(l.Lines)-first+1) {
		row, text, attrs := v.body[y*v.W:(y+1)*v.W], l.Title, terminal.Attr(lit)
		if y > 0 {
			text, attrs = l.Lines[first+y-1], plain
		}
		if y > 0 && first+y-1 == l.Selected {
			attrs = bar
		}
		fill(row, terminal.Cell{Rune: ' ', Attrs: attrs &^ terminal.AttrBold})
		v.put(row, 1, text, terminal.Cell{Attrs: attrs})
	}
}

// put writes s in style into cells from the one at on, which may lie before the first, as far as
// they go, and returns the cell after it: a wide rune or cluster as a pair, a blank where an end
// of cells cuts one, and a rune of no column in none
func (v *View) put(cells []terminal.Cell, at int, s string, style terminal.Cell) int {
	for s != "" && at < len(cells) {
		runes, cols := cell(s)
		s = s[len(runes):]
		switch {
		case at+cols <= max(at, 0): // it is in no cell, or in none of these
		case at < 0 || at+cols > len(cells):
			cells[max(at, 0)] = style
			cells[max(at, 0)].Rune = ' '
		case cols == 1:
			cells[at] = style
			cells[at].Rune = v.runeOf(runes)
		default:
			cells[at], cells[at+1] = style, style
			cells[at].Rune = v.runeOf(runes)
			cells[at].Attrs |= terminal.AttrWide
			cells[at+1].Attrs |= terminal.AttrSpacer
		}
		at += cols
	}
	return min(at, len(cells))
}

// columns is the cells put writes s in, given as many
func columns(s string) (n int) {
	for s != "" {
		runes, cols := cell(s)
		n, s = n+cols, s[len(runes):]
	}
	return n
}

// cell is the runes of the first cell a core lays s in (doc/core.md) and the columns they
// take: a rune and the marks after it, a rune past ASCII after a joiner, or a skin tone
// after any past ASCII. A rune of no column with none before it is in no cell.
func cell(s string) (runes string, cols int) {
	if s[0] >= ' ' && s[0] < 0x7f && (len(s) == 1 || s[1] < utf8.RuneSelf) { // as most text is
		return s[:1], 1
	}
	first, n := utf8.DecodeRuneInString(s)
	cols = terminal.RuneWidth(first)
	for last := first; cols > 0; {
		r, size := utf8.DecodeRuneInString(s[n:])
		tone := toned(r)
		switch {
		case size < 2 || unicode.IsControl(r), // s ends, or goes on with ASCII or bytes of no rune
			tone && first < utf8.RuneSelf, !tone && terminal.RuneWidth(r) > 0 && last != '\u200d':
			return s[:n], cols
		case tone || r == '\ufe0f':
			cols = 2
		}
		n, last = n+size, r
	}
	return s[:n], cols
}

// toned reports whether r is a skin tone, which joins the rune before
func toned(r rune) bool { return r >= 0x1f3fb && r <= 0x1f3ff }

// runeOf is what a cell of runes holds: the one there is, or the number of a cluster of more,
// the first of them where there is no number left or none to tell of it
func (v *View) runeOf(runes string) rune {
	first, n := utf8.DecodeRuneInString(runes)
	if n == len(runes) || v.Name == nil {
		return first
	}
	c := v.own[runes]
	if c == nil {
		i := slices.IndexFunc(v.taken[:], func(w uint64) bool { return w != ^uint64(0) })
		if i < 0 {
			return first
		}
		if v.own == nil {
			v.own = make(map[string]*owned)
		}
		bit := bits.TrailingZeros64(^v.taken[i])
		c = &owned{n: ownFirst + rune(i<<6|bit)}
		v.own[runes], v.taken[i] = c, v.taken[i]|1<<bit
		v.Name(c.n, runes)
	}
	c.drawn = true
	return c.n
}

// takeBack takes back the numbers of the clusters nothing drawn since the last call holds
func (v *View) takeBack() {
	for runes, c := range v.own {
		if !c.drawn {
			i := c.n - ownFirst
			delete(v.own, runes)
			v.taken[i>>6] &^= 1 << (i & 63)
			v.Name(c.n, "")
		}
		c.drawn = false
	}
}

// fill sets every cell of cells to c
func fill(cells []terminal.Cell, c terminal.Cell) {
	if len(cells) == 0 {
		return
	}
	cells[0] = c
	for n := 1; n < len(cells); n *= 2 {
		copy(cells[n:], cells[:n])
	}
}
