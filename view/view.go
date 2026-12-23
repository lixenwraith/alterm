// Package view lays sessions out as a client shows them: a session's screen from
// the top left and a strip of tabs on the last row, drawn in cells, with lines
// such as the server's sessions shown in the screen's place. Tabs, windows and
// sessions differ in how they look here and in nothing they do. doc/todo.md has
// what is owed.
package view

import (
	"math/bits"
	"slices"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Tab is a session as its tab shows it
type Tab struct {
	ID     uint32
	Title  string
	Bell   bool // its program rang while another session was shown
	Copied bool // its program set what a selection of the system's holds
}

// Screen is a session's screen as a client keeps it: State.Cols by State.Rows
// cells, a bit for each row that wraps and the state beside them, its view
// scrolled Back lines into the History kept above it. Extras are the cells', none
// where no cell holds one, and Palette the colors its program set, nil for none.
type Screen struct {
	State   core.State
	Cells   []core.Cell
	Extras  []core.Extra
	Wraps   []uint64
	Palette *Palette
	Back    int
	History History
}

// Palette is colors a program set, as core's Palette gives them: 256 by index, then
// its own foreground and background, each 1<<24 | R<<16 | G<<8 | B, 0 for one it
// set none of
type Palette [258]uint32

// History is lines above a screen a client keeps while a view shows them, from
// line First on
type History struct {
	First int64
	Lines []Line
}

// Line is a line above a screen: cells of the screen's width, their extras where
// any may hold one, and whether its text goes on in the next
type Line struct {
	Cells  []core.Cell
	Extras []core.Extra
	Wraps  bool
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
// screen row from line Top on, a line its History holds above it; ok is false
// for a line neither holds
func (s *Screen) Row(line int64) (cells []core.Cell, wraps, ok bool) {
	cols, rows := int(s.State.Cols), int(s.State.Rows)
	if y := line - s.Top(); y >= 0 {
		if y >= int64(rows) || len(s.Cells) != cols*rows {
			return nil, false, false
		}
		i := int(y)
		return s.Cells[i*cols : (i+1)*cols], i>>6 < len(s.Wraps) && s.Wraps[i>>6]>>(i&63)&1 != 0, true
	}
	if l := s.History.line(line); l != nil {
		return l.Cells, l.Wraps, true
	}
	return nil, false, false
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
	cols, rows := int(s.State.Cols), int(s.State.Rows)
	if y := line - s.Top(); y >= 0 {
		if y >= int64(rows) || len(s.Extras) != cols*rows {
			return nil
		}
		return s.Extras[int(y)*cols : int(y+1)*cols]
	}
	if l := s.History.line(line); l != nil {
		return l.Extras
	}
	return nil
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
// Selected and those of Link, and its tab, Current, among Tabs; on the strip the
// prefix's name while it leads a command, and a message in the tabs' place
type Frame struct {
	Screen   *Screen
	Selected *Selection
	Link     uint32 // the link whose cells are marked, 0 for none
	Tabs     []Tab
	Current  int
	Prefix   string
	Message  string
	List     *List
}

// View is a frame W by H cells and what drawing the next one needs: the rows of
// the screen shown that changed since the last
type View struct {
	W, H  int
	Cells []terminal.Cell

	damaged    []uint64 // screen rows changed since the last Draw, a bit each
	whole      bool     // every cell is drawn at the next Draw
	shown      *Screen  // the screen the last Draw showed, and its size
	cols, rows int
	listed     bool
	back       int       // the lines it was scrolled back by
	sel        Selection // the cells selected, where selected is set
	selected   bool
	link       uint32   // the link marked
	palette    *Palette // and the colors its cells were drawn in
	turned     bool     // its program had the screen reversed
	stripped   stripped // what the strip shows, drawn at the next Draw where restrip is set
	restrip    bool
}

// stripped is what a strip shows: the tabs, the prefix's name, a message and,
// scrolled back, the lines back of those held
type stripped struct {
	tabs            []Tab
	current         int
	prefix, message string
	back, held      int
}

// The cells a view draws: the terminal's own colors, the strip in reverse
// video, and the tab shown and the prefix's name lit on it
const (
	plain = terminal.AttrFgDefault | terminal.AttrBgDefault
	bar   = plain | terminal.AttrReverse
	lit   = plain | terminal.AttrBold
)

// titleCells is the most of its title a tab shows
const titleCells = 24

// Resize makes the frame w by h cells, every one drawn at the next Draw
func (v *View) Resize(w, h int) {
	v.W, v.H = max(w, 0), max(h, 0)
	if n := v.W * v.H; cap(v.Cells) >= n {
		v.Cells = v.Cells[:n]
	} else {
		v.Cells = make([]terminal.Cell, n)
	}
	v.damaged = make([]uint64, (max(v.H-1, 0)+63)>>6)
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

// Draw makes Cells the frame f shows and returns its cursor. A screen is drawn
// whole when it is not the one drawn last, or its size, its palette or what is marked
// changed, a selection or a link, or its program reversed it or put it back, and
// else only its rows damaged since; scrolled back, every row is drawn, each line from
// the screen or the history kept.
func (v *View) Draw(f *Frame) terminal.Cursor {
	rows := max(v.H-1, 0)
	s, listed := f.Screen, f.List != nil
	cols, srows, back, palette, turned := 0, 0, 0, (*Palette)(nil), false
	if s != nil {
		cols, srows, back, palette = int(s.State.Cols), int(s.State.Rows), max(s.Back, 0), s.Palette
		turned = s.State.Modes&core.ModeReverseScreen != 0
	}
	remarked := (f.Selected != nil || v.selected) && v.reselect(f.Selected) || f.Link != v.link || palette != v.palette || turned != v.turned
	if v.whole || listed || listed != v.listed || s != v.shown || cols != v.cols || srows != v.rows || back != v.back || remarked {
		v.anew(f)
	}
	w, h := min(cols, v.W), min(srows, rows)
	switch {
	case listed:
		v.list(f.List, rows)
	case s != nil && len(s.Cells) == cols*srows && back == 0:
		for i, word := range v.damaged {
			for ; word != 0; word &= word - 1 {
				if y := i<<6 | bits.TrailingZeros64(word); y < h {
					copy(v.Cells[y*v.W:y*v.W+w], s.Cells[y*cols:y*cols+w])
				}
			}
		}
		if v.dressed() {
			v.dress(s, s.Top(), w, h)
		}
	case s != nil && len(s.Cells) == cols*srows:
		v.scrolled(s, s.Top()-int64(back), w, h)
	}
	clear(v.damaged)
	return v.finish(f)
}

// anew blanks the frame, has every row drawn and takes how f shows its screen, which a
// later frame is drawn whole for a change of
func (v *View) anew(f *Frame) {
	fill(v.Cells[:max(v.H-1, 0)*v.W], terminal.Cell{Attrs: plain})
	for i := range v.damaged {
		v.damaged[i] = ^uint64(0)
	}
	s := f.Screen
	v.whole, v.listed, v.shown, v.link = false, f.List != nil, s, f.Link
	v.cols, v.rows, v.back, v.palette, v.turned = 0, 0, 0, nil, false
	if s != nil {
		v.cols, v.rows, v.back, v.palette = int(s.State.Cols), int(s.State.Rows), max(s.Back, 0), s.Palette
		v.turned = s.State.Modes&core.ModeReverseScreen != 0
	}
}

// finish draws the strip of the frame f shows where it differs from the one
// drawn last, and returns its cursor: apart from Draw, so no more than the view
// and the frame are held across the copies of its rows
func (v *View) finish(f *Frame) terminal.Cursor {
	rows := max(v.H-1, 0)
	if v.H > 0 && v.restripped(f) {
		v.strip(f, v.Cells[rows*v.W:])
	}
	s := f.Screen
	if s == nil || f.List != nil || s.State.Modes&core.ModeCursorVisible == 0 {
		return terminal.Cursor{}
	}
	x, y := int(s.State.CursorX), int(s.State.CursorY)+v.back
	return terminal.Cursor{X: x, Y: y, Shape: terminal.CursorShape(s.State.Cursor),
		Visible: x >= 0 && y >= 0 && x < min(v.cols, v.W) && y < min(v.rows, rows)}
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
		out := v.Cells[y*v.W : y*v.W+w]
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
	for i, word := range v.damaged {
		for ; word != 0; word &= word - 1 {
			if y := i<<6 | bits.TrailingZeros64(word); y < h {
				if v.turned {
					turn(v.Cells[y*v.W : y*v.W+w])
				}
				v.mark(s, y, top+int64(y), w)
			}
		}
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

// paint draws cells in the colors their program set: those of an index it set, and
// those of the terminal's own foreground and background where it set one
func (p *Palette) paint(cells []terminal.Cell) {
	for i := range cells {
		c := &cells[i]
		if read := c.Attrs & terminal.AttrFgColor; read != 0 {
			fg := p[256]
			if read&terminal.AttrFgDefault == 0 {
				fg = p[c.Fg.R]
			}
			if fg != 0 {
				c.Fg, c.Attrs = color.RGB{R: uint8(fg >> 16), G: uint8(fg >> 8), B: uint8(fg)}, c.Attrs&^terminal.AttrFgColor
			}
		}
		if read := c.Attrs & terminal.AttrBgColor; read != 0 {
			bg := p[257]
			if read&terminal.AttrBgDefault == 0 {
				bg = p[c.Bg.R]
			}
			if bg != 0 {
				c.Bg, c.Attrs = color.RGB{R: uint8(bg >> 16), G: uint8(bg >> 8), B: uint8(bg)}, c.Attrs&^terminal.AttrBgColor
			}
		}
	}
}

// mark shows the cells of frame row y, which shows line of s, as far as w columns,
// as the frame has them beside what lies in them: in the colors their program set,
// the link's underlined, but where its program underlines them, and those selected
func (v *View) mark(s *Screen, y int, line int64, w int) {
	if v.palette != nil {
		v.palette.paint(v.Cells[y*v.W : y*v.W+w])
	}
	if v.link != 0 {
		for x, e := range s.extras(line) {
			if e.Link == v.link && x < w {
				v.Cells[y*v.W+x].Attrs ^= terminal.AttrUnderline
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
	row := v.Cells[y*v.W+x0 : y*v.W+x1+1]
	for i := range row {
		row[i].Attrs ^= terminal.AttrReverse
	}
}

// restripped reports whether what f's strip shows differs from what the strip
// drawn last showed, or every cell is to be drawn, and takes it as drawn
func (v *View) restripped(f *Frame) bool {
	now, last := stripped{current: f.Current, prefix: f.Prefix, message: f.Message}, &v.stripped
	if s := f.Screen; s != nil && s.Back > 0 && f.List == nil {
		now.back, now.held = s.Back, int(s.State.History)
	}
	if !v.restrip && now.current == last.current && now.prefix == last.prefix && now.message == last.message &&
		now.back == last.back && now.held == last.held && slices.Equal(f.Tabs, last.tabs) {
		return false
	}
	now.tabs = append(last.tabs[:0], f.Tabs...)
	*last, v.restrip = now, false
	return true
}

// strip draws the last row: the tabs from one that keeps the shown tab in view, a
// bell and a copy marked, or a message in their place, and at its end where the view
// stands scrolled back, the lines back of those held, and the prefix's name
func (v *View) strip(f *Frame, row []terminal.Cell) {
	fill(row, terminal.Cell{Rune: ' ', Attrs: bar})
	end := len(row)
	if f.Prefix != "" {
		end = max(end-columns(f.Prefix, end)-2, 0)
		fill(row[end:], terminal.Cell{Rune: ' ', Attrs: lit})
		put(row[min(end+1, len(row)):], f.Prefix, lit)
	}
	if s := f.Screen; s != nil && s.Back > 0 && f.List == nil {
		held := int(max(s.State.History, 0))
		at := max(end-digits(uint32(min(s.Back, 1<<31)))-digits(uint32(held))-3, 0)
		fill(row[at:end], terminal.Cell{Rune: ' ', Attrs: lit})
		n := number(row[min(at+1, end):end], s.Back)
		if at+1+n < end {
			row[at+1+n].Rune = '/'
			number(row[at+2+n:end], held)
		}
		end = at
	}
	row = row[:end]
	if f.Message != "" {
		put(row[min(1, len(row)):], f.Message, bar)
		return
	}
	titled, first := true, 0
	if width(f.Tabs, f.Current, true) > len(row) {
		titled = false
		for n := width(f.Tabs, f.Current, false); first < min(f.Current, len(f.Tabs)-1) && n > len(row); first++ {
			n -= tabCells(f.Tabs[first], false)
		}
	}
	at := 0
	for i := first; i < len(f.Tabs) && at < len(row); i++ {
		attrs := bar
		if i == f.Current {
			attrs = lit
		}
		at += tab(row[at:], f.Tabs[i], titled || i == f.Current, attrs)
	}
}

// width is the cells tabs take, each titled where titled is set, the current one always
func width(tabs []Tab, current int, titled bool) (n int) {
	for i, t := range tabs {
		n += tabCells(t, titled || i == current)
	}
	return n
}

// tabCells is the cells t takes: its number, its title where titled, its marks
func tabCells(t Tab, titled bool) int {
	n := 2 + digits(t.ID)
	if titled && t.Title != "" {
		n += 1 + columns(t.Title, titleCells)
	}
	if t.Bell {
		n++
	}
	if t.Copied {
		n++
	}
	return n
}

// tab draws t at the start of row in attrs and returns the cells it took
func tab(row []terminal.Cell, t Tab, titled bool, attrs terminal.Attr) int {
	n := min(tabCells(t, titled), len(row))
	cells := row[:n]
	fill(cells, terminal.Cell{Rune: ' ', Attrs: attrs})
	at := 1 + digits(t.ID)
	for i, id := at-1, t.ID; i > 0; i, id = i-1, id/10 {
		if i < n {
			cells[i].Rune = rune('0' + id%10)
		}
	}
	if titled && t.Title != "" {
		at++
		at += put(cells[min(at, n):min(at+titleCells, n)], t.Title, attrs)
	}
	if t.Bell && at < n {
		cells[at].Rune = '!'
		at++
	}
	if t.Copied && at < n {
		cells[at].Rune = '+'
	}
	return n
}

// list draws l in the screen's rows: its title, then its lines from one that
// keeps Selected in view, Selected marked
func (v *View) list(l *List, rows int) {
	if v.W == 0 {
		return
	}
	first := max(l.Selected-(rows-1)+1, 0)
	for y := range min(rows, len(l.Lines)-first+1) {
		row, text, attrs := v.Cells[y*v.W:(y+1)*v.W], l.Title, terminal.Attr(lit)
		if y > 0 {
			text, attrs = l.Lines[first+y-1], plain
		}
		if y > 0 && first+y-1 == l.Selected {
			attrs = bar
		}
		fill(row, terminal.Cell{Rune: ' ', Attrs: attrs &^ terminal.AttrBold})
		put(row[1:], text, attrs)
	}
}

// put writes s into cells from the first, as far as they go, and returns the
// cells written: a wide rune as a pair, a rune of no column in none
func put(cells []terminal.Cell, s string, attrs terminal.Attr) int {
	n := 0
	for _, r := range s {
		w := terminal.RuneWidth(r)
		if n+w > len(cells) {
			break
		}
		switch w {
		case 1:
			cells[n] = terminal.Cell{Rune: r, Attrs: attrs}
		case 2:
			cells[n], cells[n+1] = terminal.Cell{Rune: r, Attrs: attrs | terminal.AttrWide}, terminal.Cell{Attrs: attrs | terminal.AttrSpacer}
		}
		n += w
	}
	return n
}

// columns is the cells put writes s in, given most
func columns(s string, most int) int {
	n := 0
	for _, r := range s {
		w := terminal.RuneWidth(r)
		if n+w > most {
			break
		}
		n += w
	}
	return n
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

// digits is the digits id is written in
func digits(id uint32) int {
	n := 1
	for ; id >= 10; id /= 10 {
		n++
	}
	return n
}

// number writes n in decimal into cells from the first, as far as they go, and
// returns the cells it takes
func number(cells []terminal.Cell, n int) int {
	d := digits(uint32(min(n, 1<<31)))
	for i, m := d-1, n; i >= 0; i, m = i-1, m/10 {
		if i < len(cells) {
			cells[i].Rune = rune('0' + m%10)
		}
	}
	return d
}
