// Package view lays sessions out as a client shows them: a session's screen from
// the top left and a strip of tabs on the last row, drawn in cells, with lines
// such as the server's sessions shown in the screen's place. Tabs, windows and
// sessions differ in how they look here and in nothing they do. doc/todo.md has
// what is owed.
package view

import (
	"math/bits"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// Tab is a session as its tab shows it
type Tab struct {
	ID    uint32
	Title string
	Bell  bool // its program rang while another session was shown
}

// Screen is a session's screen as a client keeps it: State.Cols by State.Rows
// cells and the state beside them
type Screen struct {
	State core.State
	Cells []core.Cell
}

// List is lines shown in the screen's place under a title, Selected marked
type List struct {
	Title    string
	Lines    []string
	Selected int
}

// Frame is what a frame shows: a session's screen, nil for none, and its tab,
// Current, among Tabs; on the strip the prefix's name while it leads a command,
// and a message in the tabs' place
type Frame struct {
	Screen  *Screen
	Tabs    []Tab
	Current int
	Prefix  string
	Message string
	List    *List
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
	v.whole = true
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

// Draw makes Cells the frame f shows and returns where its cursor is. A screen
// is drawn whole when it is not the one drawn last or its size changed, and
// else only its rows damaged since.
func (v *View) Draw(f *Frame) terminal.Cursor {
	rows := max(v.H-1, 0)
	s, listed := f.Screen, f.List != nil
	cols, srows := 0, 0
	if s != nil {
		cols, srows = int(s.State.Cols), int(s.State.Rows)
	}
	if v.whole || listed || listed != v.listed || s != v.shown || cols != v.cols || srows != v.rows {
		fill(v.Cells[:rows*v.W], terminal.Cell{Attrs: plain})
		for i := range v.damaged {
			v.damaged[i] = ^uint64(0)
		}
	}
	v.whole, v.listed, v.shown, v.cols, v.rows = false, listed, s, cols, srows
	w, h := min(cols, v.W), min(srows, rows)
	switch {
	case listed:
		v.list(f.List, rows)
	case s != nil && len(s.Cells) == cols*srows:
		for i, word := range v.damaged {
			for ; word != 0; word &= word - 1 {
				if y := i<<6 | bits.TrailingZeros64(word); y < h {
					copy(v.Cells[y*v.W:y*v.W+w], s.Cells[y*cols:y*cols+w])
				}
			}
		}
	}
	clear(v.damaged)
	if v.H > 0 {
		v.strip(f, v.Cells[rows*v.W:])
	}
	if s == nil || listed || s.State.Modes&core.ModeCursorVisible == 0 {
		return terminal.Cursor{}
	}
	x, y := int(s.State.CursorX), int(s.State.CursorY)
	return terminal.Cursor{X: x, Y: y, Visible: x >= 0 && y >= 0 && x < w && y < h}
}

// strip draws the last row: the tabs from one that keeps the shown tab in view,
// a bell marked, or a message in their place, and the prefix's name at its end
func (v *View) strip(f *Frame, row []terminal.Cell) {
	fill(row, terminal.Cell{Rune: ' ', Attrs: bar})
	end := len(row)
	if f.Prefix != "" {
		end = max(end-columns(f.Prefix, end)-2, 0)
		fill(row[end:], terminal.Cell{Rune: ' ', Attrs: lit})
		put(row[min(end+1, len(row)):], f.Prefix, lit)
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

// tabCells is the cells t takes: its number, its title where titled, its bell
func tabCells(t Tab, titled bool) int {
	n := 2 + digits(t.ID)
	if titled && t.Title != "" {
		n += 1 + columns(t.Title, titleCells)
	}
	if t.Bell {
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
