// Package view lays sessions out as a client shows them: the screens of a tab's panes, a line
// between each two, and below or above them a strip of tabs and what stands beside those, drawn in
// cells, with a list such as the server's groups shown in the panes' place. Which panes there are
// and where is the client's to say. doc/todo.md has what is owed.
package view

import (
	"math/bits"
	"slices"
	"sort"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Screen is a session's screen as a client keeps it: State.Cols by State.Rows cells, a bit for each row that
// wraps and the state beside them, its view scrolled Back lines into the History kept above it. Extras are the
// cells', none where no cell holds one, Palette the colors its program set, nil for none, and Names its
// clusters' runes, by their number less core.ClusterFirst. Numbers, where another session in the frame numbers
// clusters too, is what each has there, and Links that of its links.
type Screen struct {
	State   core.State
	Cells   []core.Cell
	Extras  []core.Extra
	Wraps   []uint64
	Palette *Palette
	Names   []string
	Numbers []rune
	Links   map[uint32]uint32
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

// On is p with a background, for the pane that has the focus
func (p *Palette) On(background color.RGB) *Palette {
	on := new(Palette)
	if p != nil {
		*on = *p
	}
	on[257] = 1<<24 | uint32(background.R)<<16 | uint32(background.G)<<8 | uint32(background.B)
	return on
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
	_, extras, _ := s.row(line)
	return extras
}

// row is a line's cells and their extras, as Row and extras have them
func (s *Screen) row(line int64) (cells []core.Cell, extras []core.Extra, ok bool) {
	y := line - s.Top()
	if y < 0 || s.Held {
		if l := s.History.line(line); l != nil {
			return l.Cells, l.Extras, true
		}
	}
	cols, rows := int(s.State.Cols), int(s.State.Rows)
	if y < 0 || y >= int64(rows) {
		return nil, nil, false
	}
	i := int(y)
	if len(s.Extras) == cols*rows {
		extras = s.Extras[i*cols : (i+1)*cols]
	}
	if len(s.Cells) != cols*rows {
		return nil, extras, false
	}
	return s.Cells[i*cols : (i+1)*cols], extras, true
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

// Rect is cells of a frame, W by H of them from column X and row Y on
type Rect struct{ X, Y, W, H int }

// Border is the line between two parts of a tab: a cell wide and Upright between two side by side,
// or else a cell high
type Border struct {
	Rect
	Upright bool
}

// Frame is what a frame shows: a tab's panes and the lines between them, of the panes the one with
// the focus; the tab, Current, among Tabs; on the strip the pieces at its sides, the prefix's name,
// and in the tabs' place a message, or a text as it is typed and what that is. Bare, the strip has
// no row of its own, and is over one of the panes' while it has more to say, as that the prefix Leads.
type Frame struct {
	Panes       []*Pane // nor do these change once a frame had them, nor their places
	Borders     []Border
	Focus       int
	Left, Right []Piece // neither these nor Tabs change once a frame had them: a change is another list
	Tabs        []Tab
	Current     int
	Leads       bool
	Prefix      string // "" too where a piece shows that it leads a command
	Message     string
	Asks, Text  string // what is typed on the strip, "" for nothing, and what of it is
	Fits        string // what that finds, beside it
	List        *List
	Bare        bool
	Finds       bool   // the pane with the focus is lit, and in it its cursor's row and column
	Label       string // what stands on that one's line, "" for nothing
	Synced      bool   // what is typed in one pane is typed in each, and every line is lit as that one's are
}

// focused is the pane with the focus, nil where there is none
func (f *Frame) focused() *Pane {
	if f.Focus < len(f.Panes) {
		return f.Panes[f.Focus]
	}
	return nil
}

// room is how many of a frame's h rows are its panes' or its list's: all but the strip's, which
// says nothing of a pane but p, the one with the focus
func (f *Frame) room(h int, p *Pane) int {
	if f.Bare && !f.Leads && f.Message == "" {
		if f.List != nil || f.Asks == "" && (p == nil || p.Mode == nil && p.Screen.Back <= 0) {
			return h
		}
	}
	return max(h-1, 0)
}

// Mode is what a frame shows of the mode that selects by keys: its cursor, the terminal's
// in the place of the program's, and which line that is on
type Mode struct {
	Row, X      int // the cursor's cell in the view
	Line, Lines int // its line, from the oldest on, 1, of as many
}

// Pane is a session's screen at its Place in a frame, what is marked on it, and what drawing the
// next needs: the rows of it that changed since the last
type Pane struct {
	Screen   *Screen
	Selected *Selection // the cells selected, nil for none
	Link     uint32     // the link whose cells are marked, 0 for none

	whole      bool            // every cell is drawn at the next Draw
	over       bool            // the strip is over a row of its
	selected   bool            // cells were, sel
	dim        bool            // it is without the focus, and dimmed for that
	body       []terminal.Cell // the frame's cells from the pane's first on,
	stride     int             // as many to a row,
	w, h       int             // the pane's, but for a row that the strip is over
	damaged    []uint64        // screen rows changed since the last Draw, a bit each
	cols, rows int             // the size of the screen it showed
	lead       int             // how many of its first rows the strip is over
	back       int             // the lines it was scrolled back by
	held       bool            // it held its lines, from line first on
	turned     bool            // its program had the screen reversed
	marked     *terminal.Cell  // what is selected is in this style, or with nil reversed
	numbered   bool            // its clusters were by Numbers
	link       uint32          // the link marked
	first      int64           // which is 0 where it held none
	shown      *Screen
	sel        Selection
	set        *Palette       // the colors its program set
	palette    *Palette       // those its cells were drawn in, its program's over the window's own
	under      [][]core.Extra // a row's extras where an underline's index is read otherwise by those two, else none
	x, y       int            // the frame's cell its first is

	Mode   *Mode   // the mode that selects by keys, nil where it is off
	Edited *Edited // the text that is edited over the screen, nil for none
	down   int     // the rows that a live view has gone down for that
	Place  Rect
	Planes []uint64 // the screen's rows that may hold an extra, a bit each
	mixed  Palette  // where there are colors of its program's and the window's
	// Failed is the prompts of commands that failed, with their command lines, on the ground of their
	// own Fails where their program gave a cell none: a change is another list, as failed was the last
	Failed, failed []Selection
	Fails          color.RGB
	// Ground is the colors the pane has in the place of the view's Own, nil for those, as ground was at the last
	Ground, ground *Palette
	veiled         []uint64 // the pane's rows drawn that have a concealed cell, a bit each, none where none has
}

// View is a frame W by H cells and what drawing the next one needs
type View struct {
	W, H  int
	Cells []terminal.Cell
	body  []terminal.Cell // of those the rows of the panes or the list, all but the strip's
	// Name tells the terminal what runes a number in a cell stands for, "" for none, for the
	// clusters in the texts a view writes itself; nil, each of those is drawn as its first rune
	Name func(n rune, runes string)
	// Own is the colors of a window's own, nil for none: under those a program sets, and alone
	// where no program draws, on the strip, in a list, on a line and past a screen
	Own *Palette
	// Bar is the strip's own style and Lit that of what is lit on it, nil for this package's;
	// with Center the tabs stand in its middle, and else behind what is at its left; Top has it
	// be the frame's first row, and else its last
	Bar, Lit    *terminal.Cell
	Center, Top bool
	// Line is the style of the lines between panes, and Focused that of those at the one with the
	// focus, nil for the terminal's own colors
	Line, Focused *terminal.Cell
	// Lines is how those are drawn beside their styles
	Lines Lines
	// Dim has the panes without the focus dimmed
	Dim bool
	// Theme is that of what stands over the panes, as a list
	Theme Theme
	// Marked is the style of what is selected, nil for its own colors the other way about
	Marked *terminal.Cell
	// Console has every cell be in the sixteen colors of a text console, each text to be read there
	Console bool
	// Idle is the cursor of a pane without the focus, drawn in its cells: a block, or else a line
	// under them; nil for none
	Idle *Idle
	// Found is the ground of a pane lit as its cursor is found, and that of the cursor's row and column
	Found [2]color.RGB

	whole    bool    // every cell is drawn at the next Draw
	listed   bool    // the last Draw had a list,
	raised   Rect    // which took these cells,
	room     int     // these rows but for the strip's,
	above    int     // as many of the strip's above them,
	focus    int     // the focus here,
	synced   bool    // each pane typed in with that one or not,
	panes    []*Pane // and these
	label    string  // and this on the line
	planes   [][]core.Extra
	stripped stripped // what the strip shows, drawn at the next Draw where restrip is set
	restrip  bool
	inks     []core.Extra         // its cells' underlines, none where none has a color
	typed    int                  // the strip's cell a text typed on it goes on at
	tabbed   []int                // the strip's cells its tabs begin at, from the first drawn on, and the last ends at
	first    int                  // which that is
	covered  []covered            // cells drawn over since the panes were, as they were
	rims     bool                 // the panes' grounds may be others since Rim was asked
	own      map[string]*owned    // the clusters in the strip and a list, by their runes
	taken    [ownMost / 64]uint64 // a bit for each number they have
}

// Idle is how a cursor is drawn in cells alone: Reverse for a block, or Underline for a line under
// them, and with Colored in the color Ink, else in the text's
type Idle struct {
	Attr    terminal.Attr
	Ink     color.RGB
	Colored bool
}

// covered is a cell of a frame as it was before it was drawn over
type covered struct {
	at   int
	cell terminal.Cell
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
	v.whole, v.restrip, v.covered = true, true, v.covered[:0]
}

// Damage marks the rows of the screen that changed, as an update marks them: after a scroll
// every row moved, so each is drawn at the next Draw
func (p *Pane) Damage(rows []uint64, scrolled int) {
	for i := range p.damaged {
		switch {
		case scrolled != 0:
			p.damaged[i] = ^uint64(0)
		case i < len(rows):
			p.damaged[i] |= rows[i]
		}
	}
}

// Cursor is a frame's: where it is, whether it is shown and its shape. Terminal's own has a color
// beside, of which a view has no word, and with that is too large to be handed on in registers.
type Cursor struct {
	X, Y    int
	Visible bool
	Shape   terminal.CursorShape
}

// under is the frame's cells that c is drawn over, from the first up to the second
func (v *View) under(c Cursor) (from, to int) {
	return terminal.Cursor{X: c.X, Y: c.Y, Visible: c.Visible, Shape: c.Shape}.Over(v.Cells, v.W, v.H)
}

// Draw makes Cells the frame f shows and returns its cursor. The panes are drawn whole where
// they, their places, the focus or the rows they have are others than at the last, and else each
// as it changed. What the cursors of other panes and the marks that find one are laid over is put back first.
func (v *View) Draw(f *Frame) Cursor {
	cursor := v.draw(f)
	if v.Console {
		legible(v.Cells)
	}
	return cursor
}

func (v *View) draw(f *Frame) Cursor {
	if len(v.covered) > 0 {
		v.uncover()
	}
	p, listed := f.focused(), f.List != nil
	rows := f.room(v.H, p)
	if v.whole || rows != v.room || f.Focus != v.focus || f.Synced != v.synced || !same(f.Panes, v.panes) {
		v.arrange(f, rows)
	}
	if len(f.Label)+len(v.label) > 0 && f.Label != v.label {
		v.restrip = true
	}
	for _, of := range f.Panes {
		if of.Edited == nil && of.down == 0 {
			of.draw(v, of == p)
			continue
		}
		of.goDown(v)
		if of.draw(v, of == p); of.Edited != nil {
			v.edits(of)
		}
	}
	v.restrip, v.listed, v.raised = v.restrip || listed || v.listed, listed, Rect{} // whose clusters are taken back with the strip's
	if v.Idle == nil && !f.Finds && !listed {
		return v.finish(f, p)
	}
	cursor := v.finish(f, p)
	if v.Idle != nil {
		v.idle(f, p)
	}
	if f.Finds && p != nil && !listed {
		v.find(p)
	}
	if listed {
		v.list(f.List)
		v.takeBack()
	}
	return cursor
}

// uncover puts back the cells drawn over, the last first, as one may be there twice
func (v *View) uncover() {
	for i := len(v.covered) - 1; i >= 0; i-- {
		v.Cells[v.covered[i].at] = v.covered[i].cell
	}
	v.covered = v.covered[:0]
}

// over is the frame's cell i, to be drawn over until the next Draw
func (v *View) over(i int) *terminal.Cell {
	v.covered = append(v.covered, covered{i, v.Cells[i]})
	return &v.Cells[i]
}

// idle draws the cursor of each pane but p, the one with the focus
func (v *View) idle(f *Frame, p *Pane) {
	for _, of := range f.Panes {
		if of == p {
			continue
		}
		at := of.cursor()
		at.Shape = terminal.CursorBlock // as wide as a block is
		for i, to := v.under(at); i < to; i++ {
			cell := v.over(i)
			if v.Idle.Colored { // which a line takes of its text, and a block of that as its ground
				cell.Attrs ^= terminal.AttrReverse
				light(cell, v.Idle.Ink)
				cell.Attrs = (cell.Attrs ^ terminal.AttrReverse) &^ terminal.AttrDim // which has it at half
			}
			cell.Attrs ^= v.Idle.Attr
		}
	}
}

// find lights p: the row and the column of its cursor, where the pane shows that, and beside them the
// cells on a ground no program gave them
func (v *View) find(p *Pane) {
	at, own := p.cursor(), groundOf(p.blank())
	at.Shape = terminal.CursorBlock // as wide as a block is
	from, to := v.under(at)
	x0, x1 := from%max(v.W, 1), from%max(v.W, 1)+to-from
	for y := p.y; y < p.y+p.h; y++ {
		row := v.Cells[y*v.W:][:v.W]
		lo, hi := x0, x1
		if lo < hi && lo > p.x && row[lo].Attrs&terminal.AttrSpacer != 0 { // a wide rune is lit whole
			lo--
		}
		if lo < hi && hi < p.x+p.w && row[hi].Attrs&terminal.AttrSpacer != 0 {
			hi++
		}
		for x := p.x; x < p.x+p.w; x++ {
			switch crosses := from < to && y == at.Y || x >= lo && x < hi; {
			case crosses:
				light(v.over(y*v.W+x), v.Found[1])
			case groundOf(row[x]) == own:
				light(v.over(y*v.W+x), v.Found[0])
			}
		}
	}
}

// light has a cell's ground be of a color
func light(c *terminal.Cell, of color.RGB) {
	if c.Attrs&terminal.AttrReverse != 0 {
		c.Fg, c.Attrs = of, c.Attrs&^terminal.AttrFgColor
	} else {
		c.Bg, c.Attrs = of, c.Attrs&^terminal.AttrBgColor
	}
}

// ground is a cell's as it is read: a color, an index or one of the terminal's own two
type ground struct {
	color.RGB
	read terminal.Attr
}

func groundOf(c terminal.Cell) ground {
	g := ground{c.Bg, c.Attrs & terminal.AttrBgColor}
	if c.Attrs&terminal.AttrReverse != 0 {
		g = ground{c.Fg, c.Attrs & terminal.AttrFgColor}
	}
	if g.read&plain != 0 { // whatever color lies there
		g.RGB = color.RGB{}
	}
	return g
}

// arrange blanks the frame's rows but the strip's, draws the lines there and has each pane be
// drawn whole at its place
func (v *View) arrange(f *Frame, rows int) {
	v.restrip = v.restrip || rows != v.room || f.Label != "" // with a label, which holds numbers too
	v.whole, v.room, v.focus, v.synced, v.panes, v.rims = false, rows, f.Focus, f.Synced, f.Panes, true
	if v.above = 0; v.Top && rows < v.H {
		v.above = 1
	}
	v.body = v.Cells[v.above*v.W:][:rows*v.W]
	fill(v.body, v.Own.blank())
	for _, p := range f.Panes {
		p.dim = v.Dim && p != f.focused()
		p.put(v)
	}
	v.rule(f)
}

// blank is a cell past a screen, in the colors p
func (p *Palette) blank() terminal.Cell {
	c := [1]terminal.Cell{{Attrs: plain}}
	if p != nil {
		p.paint(c[:])
	}
	return c[0]
}

// blank is a cell that its program wrote nothing in, as the pane draws one
func (p *Pane) blank() terminal.Cell {
	c := [1]terminal.Cell{{Attrs: plain}}
	if p.turned {
		turn(c[:])
	}
	if p.palette != nil {
		p.palette.paint(c[:])
	}
	return c[0]
}

// Rim is the ground beside the last frame, for the pixels of a window that no cell of it has: of a pane that is alone
// there its own, and else what lies past a pane. It may be another than at the last call where told.
func (v *View) Rim() (of color.RGB, told bool) {
	if !v.rims {
		return of, false
	}
	v.rims = false
	cell := v.Own.blank()
	if len(v.panes) == 1 {
		cell = v.panes[0].blank()
	}
	_, of = terminal.CellColors(cell)
	return of, true
}

// put has the pane be drawn whole at its place in v's frame, but for a row the strip is over
func (p *Pane) put(v *View) {
	x, y := min(max(p.Place.X, 0), v.W), min(max(p.Place.Y, 0), v.H)
	w, h := max(min(p.Place.X+p.Place.W, v.W)-x, 0), max(min(p.Place.Y+p.Place.H, v.H)-y, 0)
	if bar := v.barred(); v.room < v.H && y <= bar && bar < y+h {
		h--
		p.over = true
		if v.Top {
			y++
		}
	} else {
		p.over = false
	}
	if w == 0 || h == 0 {
		w, h = 0, 0
	}
	p.x, p.y, p.w, p.h, p.stride, p.whole = x, y, w, h, v.W, true
	p.body = v.Cells[min(y*v.W+x, len(v.Cells)):]
	p.damaged = slices.Grow(p.damaged[:0], (h+64)>>6)[:(h+64)>>6]
}

// draw draws the pane as its screen changed: whole where that is not the one drawn last, or its
// size, its palette, its clusters' numbers or what is marked changed, a selection or a link, or its
// program reversed it or put it back, and else only its rows damaged since; scrolled back, every
// row is drawn, each line from the screen or the history kept, but where those are held and none
// was damaged.
func (p *Pane) draw(v *View, focused bool) {
	s := p.Screen
	cols, rows, back, turned := int(s.State.Cols), int(s.State.Rows), p.goneBack(), s.State.Modes&core.ModeReverseScreen != 0
	moved, held := back != p.back, s.Held
	if held || p.held {
		moved = held != p.held || s.first() != p.first
	}
	lead := 0
	if p.over && v.Top && (!focused || !held && back == 0) { // the strip is over the first, and nothing moves
		lead = 1
	}
	remarked := (p.Selected != nil || p.selected) && p.reselect() || p.Link != p.link || s.Palette != p.set || turned != p.turned || (s.Numbers != nil) != p.numbered ||
		len(p.Failed)+len(p.failed) > 0 && !same(p.Failed, p.failed) || p.Ground != p.ground
	if p.whole || s != p.shown || cols != p.cols || rows != p.rows || lead != p.lead || moved || remarked {
		p.anew(v, lead)
	}
	w, h := min(cols, p.w), min(rows-lead, p.h)
	switch {
	case len(s.Cells) != cols*rows || w <= 0:
	case held:
		if marked(p.damaged) {
			p.scrolled(s.first()+int64(lead), w, h)
		}
	case back == 0 && lead == 0:
		for i, word := range p.damaged {
			for ; word != 0; word &= word - 1 {
				if y := i<<6 | bits.TrailingZeros64(word); y < h {
					copy(p.body[y*p.stride:y*p.stride+w], s.Cells[y*cols:y*cols+w])
				}
			}
		}
		if len(s.Extras) > 0 || len(p.veiled) > 0 {
			for i, word := range p.damaged {
				for ; word != 0; word &= word - 1 {
					if y := i<<6 | bits.TrailingZeros64(word); y < h {
						p.conceals(y, w, s.extras(s.Top()+int64(y)))
					}
				}
			}
		}
		if p.dressed() {
			p.dress(s.Top(), w, h)
		}
	default:
		p.scrolled(s.Top()-int64(back-lead), w, h)
	}
	clear(p.damaged)
}

// conceals draws the first w cells of the pane's row y blank that the program has concealed, by the row's extras:
// they are there yet, for a copy and a search
func (p *Pane) conceals(y, w int, extras []core.Extra) {
	i, bit := y>>6, uint64(1)<<(y&63)
	if i < len(p.veiled) {
		p.veiled[i] &^= bit
	}
	if extras = extras[:min(len(extras), w)]; !concealed(extras) {
		return
	}
	if i >= len(p.veiled) {
		p.veiled = append(p.veiled, make([]uint64, i+1-len(p.veiled))...)
	}
	p.veiled[i] |= bit
	for x := range extras {
		if extras[x].Kind&core.Concealed != 0 {
			conceal(&p.body[y*p.stride+x])
		}
	}
}

// veil is an extra that conceals alone, as the word it is
var veil = [1]core.Extra{{Kind: core.Concealed}}

// concealed is whether any extra conceals its cell: read as words, eight at once, as it is asked of each row that
// changed and has any extra
func concealed(extras []core.Extra) bool {
	w := unsafe.Slice((*uint64)(unsafe.Pointer(unsafe.SliceData(extras))), len(extras))
	all, x := uint64(0), 0
	for ; x >= 0 && x < len(w)-7; x += 8 {
		all |= w[x] | w[x+1] | w[x+2] | w[x+3] | w[x+4] | w[x+5] | w[x+6] | w[x+7]
	}
	for ; x >= 0 && x < len(w); x++ {
		all |= w[x]
	}
	return all&*(*uint64)(unsafe.Pointer(&veil)) != 0
}

// conceal has a cell drawn as one with nothing in it, on its own ground
func conceal(c *terminal.Cell) {
	c.Rune, c.Attrs = ' ', c.Attrs&^(terminal.AttrWide|terminal.AttrSpacer|terminal.AttrUnderline|terminal.AttrUnderlineShape|terminal.AttrStrikethrough)
}

// goneBack is how many lines the view is scrolled back by, below 0 where it has gone down
func (p *Pane) goneBack() int {
	if p.down > 0 {
		return -p.down
	}
	return max(p.Screen.Back, 0)
}

// Extras is, in dst's storage, the extras of each row of the frame the last Draw
// made, as the terminal takes a plane beside its cells, an underline's index read as
// its cells' are: nil for a row that holds none. Of a live screen no row is read but those
// its pane's Planes mark.
func (v *View) Extras(dst [][]core.Extra) [][]core.Extra {
	dst = slices.Grow(dst[:0], v.H)[:v.H]
	clear(dst)
	for _, p := range v.panes {
		p.extras(v, dst)
	}
	for y := v.raised.Y; y < v.raised.Y+v.raised.H; y++ { // what is raised has none
		if v.raised.W == v.W {
			dst[y] = nil
		} else if row := slices.Clone(dst[y]); row != nil { // which may be the screen's own
			dst[y] = nil
			v.beside(dst, 0, y, row, nil)
			clear(dst[y][v.raised.X:][:v.raised.W])
		}
	}
	if v.Inked() {
		dst[v.barred()] = v.inks
	}
	return dst
}

// extras puts the pane's into dst, the frame's rows
func (p *Pane) extras(v *View, dst [][]core.Extra) {
	s, n := p.shown, min(p.rows-p.lead, p.h)
	if s == nil {
		return
	}
	if p.held || p.back != 0 || p.lead > 0 {
		top := s.Top() - int64(p.back-p.lead)
		if p.held {
			top = p.first + int64(p.lead)
		}
		for y := range n {
			if e := s.extras(top + int64(y)); e != nil {
				p.extra(v, dst, y, e)
			}
		}
		return
	}
	if len(s.Extras) != p.cols*p.rows {
		return
	}
	for i, word := range p.Planes {
		for ; word != 0; word &= word - 1 {
			if y := i<<6 | bits.TrailingZeros64(word); y < n {
				p.extra(v, dst, y, s.Extras[y*p.cols:])
			}
		}
	}
}

// extra puts those of the pane's row y into dst: as they lie where it has the whole of the frame's
// row and its session's links their own numbers
func (p *Pane) extra(v *View, dst [][]core.Extra, y int, e []core.Extra) {
	if (p.palette != nil || p.turned) && y < len(p.under) && len(p.under[y]) > 0 {
		e = p.under[y]
	}
	w := min(p.cols, p.w, len(e))
	if of := p.Edited; of != nil && of.drawn && y >= of.row && y < of.row+of.rows { // the text has none
		if w = 0; y == of.row {
			w = min(of.At.X, p.cols, p.w, len(e))
		}
		p.lay(v, dst, y, e[:w])
		return
	}
	if p.w == v.W && p.shown.Links == nil && !p.isVeiled(y) {
		dst[p.y+y] = e[:w]
	} else {
		p.lay(v, dst, y, e[:w])
	}
}

func (p *Pane) isVeiled(y int) bool { return y>>6 < len(p.veiled) && p.veiled[y>>6]>>(y&63)&1 != 0 }

// lay puts extras into the pane's row y of dst, beside the other panes', with no word of what is concealed:
// that is no terminal's
func (p *Pane) lay(v *View, dst [][]core.Extra, y int, extras []core.Extra) {
	v.beside(dst, p.x, p.y+y, extras, p.shown.Links)
	if p.isVeiled(y) {
		for i := range extras {
			dst[p.y+y][p.x+i].Kind &^= core.Concealed
		}
	}
}

// beside puts extras from column x on into row y of a plane, beside those of the other panes
// there, their links by the numbers they have in the frame
func (v *View) beside(dst [][]core.Extra, x, y int, extras []core.Extra, links map[uint32]uint32) {
	if len(v.planes) != v.H {
		v.planes = make([][]core.Extra, v.H)
	}
	row := v.planes[y]
	if len(row) != v.W {
		row = make([]core.Extra, v.W)
		v.planes[y] = row
	} else if dst[y] == nil {
		clear(row)
	}
	dst[y] = row
	copy(row[x:], extras)
	if links == nil {
		return
	}
	for i := range extras {
		if e := &row[x+i]; e.Link != 0 {
			e.Link = links[e.Link]
		}
	}
}

// anew blanks the pane, has every row drawn and takes how it shows its screen, which a later
// frame is drawn whole for a change of
func (p *Pane) anew(v *View, lead int) {
	s, own := p.Screen, v.Own
	if p.ground = p.Ground; p.ground != nil {
		own = p.ground
	}
	blank := own.blank()
	if p.w == p.stride {
		fill(p.body[:p.h*p.stride], blank)
	} else {
		for y := range p.h {
			fill(p.body[y*p.stride:][:p.w], blank)
		}
	}
	for i := range p.damaged {
		p.damaged[i] = ^uint64(0)
	}
	p.whole, p.lead, p.shown, p.link, p.numbered = false, lead, s, p.Link, s.Numbers != nil
	p.cols, p.rows, p.back, p.set, p.first = int(s.State.Cols), int(s.State.Rows), p.goneBack(), s.Palette, 0
	p.palette, p.failed, v.rims = p.set.over(own, &p.mixed), p.Failed, true
	p.turned, p.marked = s.State.Modes&core.ModeReverseScreen != 0, v.Marked
	if p.held = s.Held; p.held {
		p.first = s.first()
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

// finish draws the strip of the frame f shows, p with the focus, where it differs from the one
// drawn last, and returns its cursor: apart from Draw, so no more than the view
// and the frame are held across the copies of its rows
func (v *View) finish(f *Frame, p *Pane) Cursor {
	if v.H > 0 && v.restripped(f, p) {
		if v.room < v.H {
			row := v.Cells[v.barred()*v.W:][:v.W]
			v.strip(row)
			v.inOwn(row)
		}
		if f.Label+v.label != "" {
			v.rule(f)
		}
		if f.List == nil {
			v.takeBack()
		}
	}
	switch {
	case f.List != nil || v.H == 0:
		return Cursor{}
	case f.Asks != "":
		return Cursor{X: v.typed, Y: v.barred(), Shape: terminal.CursorBlock, Visible: v.typed < v.W}
	case p == nil:
		return Cursor{}
	}
	return p.cursor()
}

// cursor is the pane's, as it was drawn: its program's, or the mode's
func (p *Pane) cursor() Cursor {
	st, m := &p.Screen.State, p.Mode
	if m == nil && p.Edited != nil && p.Edited.drawn {
		return p.Edited.cursor
	}
	if m == nil && st.Modes&core.ModeCursorVisible == 0 {
		return Cursor{}
	}
	x, y, shape := int(st.CursorX), int(st.CursorY)+p.back-p.lead, terminal.CursorShape(st.Cursor)
	if m != nil {
		x, y, shape = m.X, m.Row, terminal.CursorBlock
		if at := (Spot{p.first + int64(y), x}); p.marked == nil && p.selected && !at.before(p.sel.Start) && !p.sel.End.before(at) {
			shape = terminal.CursorUnderline // a block would show a reversed cell as any other
		}
	}
	return Cursor{X: p.x + x, Y: p.y + y, Shape: shape,
		Visible: x >= 0 && y >= 0 && x < min(p.cols, p.w) && y < min(p.rows-p.lead, p.h)}
}

// reselect takes the cells selected as those drawn, and reports whether they changed
func (p *Pane) reselect() bool {
	was, wasSelected := p.sel, p.selected
	if p.selected = p.Selected != nil; p.selected {
		p.sel = *p.Selected
	}
	return p.selected != wasSelected || p.selected && p.sel != was
}

// scrolled draws every row of the pane, w by h, from line top on: the lines kept above its
// screen, then that one's own, the cells selected and a link's marked
func (p *Pane) scrolled(top int64, w, h int) {
	s := p.Screen
	for y := range h {
		out := p.body[y*p.stride : y*p.stride+w]
		cells, extras, ok := s.row(top + int64(y))
		if ok && len(cells) >= w {
			copy(out, cells)
		} else {
			fill(out, terminal.Cell{Attrs: plain})
		}
		if len(extras) > 0 || len(p.veiled) > 0 {
			p.conceals(y, w, extras)
		}
	}
	if p.dressed() {
		for i := range p.damaged {
			p.damaged[i] = ^uint64(0)
		}
		p.dress(top, w, h)
	}
}

// dressed reports whether a row is drawn otherwise than as its cells lie
func (p *Pane) dressed() bool {
	return p.selected || p.link != 0 || p.palette != nil || p.turned || p.numbered || p.dim || p.cols > p.w || len(p.failed) > 0
}

// dress turns the rows damaged, w by h from line top on, where the screen's program reversed it,
// and marks them
func (p *Pane) dress(top int64, w, h int) {
	s := p.Screen
	reads := (p.palette != nil || p.turned) && (len(s.Extras) > 0 || len(s.History.Lines) > 0)
	if reads && len(p.under) < h {
		p.under = append(p.under, make([][]core.Extra, h-len(p.under))...)
	}
	for i, word := range p.damaged {
		for ; word != 0; word &= word - 1 {
			if y := i<<6 | bits.TrailingZeros64(word); y < h {
				row := p.body[y*p.stride : y*p.stride+w]
				if len(p.failed) > 0 {
					p.fail(row, top+int64(y))
				}
				if p.turned {
					turn(row)
				}
				p.mark(row, top+int64(y))
				if reads {
					e := s.extras(top + int64(y))
					p.under[y] = p.indexed(p.under[y][:0], e[:min(len(e), w)])
				}
			}
		}
	}
}

// indexed is extras, in dst's storage, with the index of each underline's color read as a
// cell's is: turned where the screen is, and the color its program set in its place; none
// where no color is by index
func (p *Pane) indexed(dst, extras []core.Extra) []core.Extra {
	for x := range extras {
		if extras[x].Kind != core.UnderIndex {
			continue
		}
		if len(dst) == 0 {
			dst = append(dst, extras...)
		}
		e := &dst[x]
		if p.turned {
			e.Under.R = opposite(e.Under.R)
		}
		p.palette.under(e)
	}
	return dst
}

// under has e, whose color is an index, be the color p sets for that where it does
func (p *Palette) under(e *core.Extra) {
	if p != nil {
		if set := p[e.Under.R]; set != 0 {
			e.Under, e.Kind = rgb(set), core.UnderRGB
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

// mark shows the cells of a row, which shows line, as the pane has them beside what lies in them:
// their clusters by the frame's numbers, half a wide rune at its edge as a blank; in the colors
// their program and the window set, the link's underlined, but where its program does, and those
// selected reversed
func (p *Pane) mark(row []terminal.Cell, line int64) {
	if p.numbered {
		renumber(row, p.Screen.Numbers)
	}
	if last := &row[len(row)-1]; p.cols > p.w && last.Attrs&terminal.AttrWide != 0 {
		last.Rune, last.Attrs = 0, last.Attrs&^terminal.AttrWide
	}
	if p.palette != nil {
		p.palette.paint(row)
	}
	if p.link != 0 {
		for x, e := range p.Screen.extras(line) {
			if e.Link == p.link && x < len(row) {
				row[x].Attrs ^= terminal.AttrUnderline
			}
		}
	}
	if p.selected {
		p.reverse(row, line)
	}
	if p.dim {
		for i := range row {
			row[i].Attrs |= terminal.AttrDim
		}
	}
}

// renumber gives each cluster in cells the number it has in the frame, and one that has none yet
// that of none
func renumber(cells []terminal.Cell, numbers []rune) {
	for i := range cells {
		if n := cells[i].Rune - core.ClusterFirst; n >= 0 {
			if cells[i].Rune = utf8.RuneError; int(n) < len(numbers) {
				cells[i].Rune = numbers[n]
			}
		}
	}
}

// fail has the cells of a row, which shows line, that are of the prompt of a command that failed be on
// the ground of that, but those that have one of their own
func (p *Pane) fail(row []terminal.Cell, line int64) {
	i := sort.Search(len(p.failed), func(i int) bool { return p.failed[i].End.Line >= line })
	for ; i < len(p.failed) && p.failed[i].Start.Line <= line; i++ {
		x0, x1, of := 0, len(row), &p.failed[i]
		if line == of.Start.Line {
			x0 = min(max(of.Start.X, 0), x1)
		}
		if line == of.End.Line {
			x1 = max(min(of.End.X+1, x1), x0)
		}
		for x := range row[x0:x1] {
			if c := &row[x0+x]; c.Attrs&(terminal.AttrBgDefault|terminal.AttrReverse) == terminal.AttrBgDefault {
				c.Bg, c.Attrs = p.Fails, c.Attrs&^terminal.AttrBgColor
			}
		}
	}
}

// reverse shows the cells selected of a row, which shows line, as such
func (p *Pane) reverse(row []terminal.Cell, line int64) {
	if line < p.sel.Start.Line || line > p.sel.End.Line {
		return
	}
	x0, x1 := 0, len(row)-1
	if line == p.sel.Start.Line {
		x0 = max(p.sel.Start.X, 0)
	}
	if line == p.sel.End.Line {
		x1 = min(p.sel.End.X, x1)
	}
	if x0 > x1 {
		return
	}
	row = row[x0 : x1+1]
	if p.marked == nil {
		for i := range row {
			row[i].Attrs ^= terminal.AttrReverse
		}
		return
	}
	for i := range row {
		pick(&row[i], p.marked)
	}
}

// pick has a cell be one that is selected, in a style, which is for bright text, or with nil in reverse video
func pick(c *terminal.Cell, style *terminal.Cell) {
	if style == nil {
		c.Attrs ^= terminal.AttrReverse
		return
	}
	*c = Over(*style, *c)
	c.Attrs &^= terminal.AttrDim
}

// put writes s in style into cells from the one at on, which may lie before the first, as far as
// they go, and returns the cell after it: a wide rune or cluster as a pair, a blank where an end
// of cells cuts one, and a rune of no column in none
func (v *View) put(cells []terminal.Cell, at int, s string, style terminal.Cell) int {
	for s != "" && at < len(cells) {
		runes, cols := edit.Cell(s)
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
		runes, cols := edit.Cell(s)
		n, s = n+cols, s[len(runes):]
	}
	return n
}

// first is what s begins with that takes cells of its own, and the rest
func first(s string) (of, rest string) {
	runes, _ := edit.Cell(s)
	return s[:len(runes)], s[len(runes):]
}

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
