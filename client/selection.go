package client

import (
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// Desktop is what a window has beside its terminal: a paste of what the system
// keeps in sel, posted as the terminal's EventPaste. A client finds it on the
// terminal open gives; nested, there is none.
type Desktop interface {
	Paste(sel terminal.Selection)
}

// The pointer alterm takes: how soon a press after another at its cell counts
// as a double or a triple, the lines a wheel's step scrolls, and how often a
// drag held at the view's edge scrolls on
const (
	pressWait  = 400 * time.Millisecond
	wheelLines = 3
	edgeEvery  = 50 * time.Millisecond
)

// Whose a button held is: no one's, the program's, or alterm's, as its press was
const (
	grabNone = iota
	grabProgram
	grabAlterm
)

// units are what a selection grows by after one, two and three presses
var units = [...]view.Unit{1: view.ByCell, 2: view.ByWord, 3: view.ByLine}

// selection is the cells the pointer selects on the shown session's lines,
// from a press's cell to its drag's, grown by the unit its presses ask
type selection struct {
	anchor, extent view.Spot
	by             view.Unit
	cells          view.Selection // what anchor, extent and by select
	at             [2]int         // the pointer's cell, which a scroll under a drag selects to
	some           bool           // cells are selected: a drag left the press's cell, or it took a word or a line
	making         bool           // the button is held
	taking         bool           // its text is to be taken, once the history it spans is kept
	clip           bool           // and copied to the clipboard as well as the primary selection
	text           string         // what was taken
}

// press is a left press of alterm's, from which the next counts on
type press struct {
	at    time.Time
	spot  view.Spot
	count int
}

// programs reports whether ev is the shown program's: the live screen is shown,
// its modes ask for the pointer, for every move where it is a bare one, and the
// modifier that gives alterm the pointer is not held
func (c *client) programs(s *session, ev terminal.Event) bool {
	asks := core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion
	if ev.MouseAction == terminal.MouseActionMove {
		asks = core.ModeMouseMotion
	}
	return s.screen.Back == 0 && s.screen.State.Modes&asks != 0 && ev.Modifiers&c.cfg.PointerModifier == 0
}

// point does what the pointer alterm takes asks: the wheel scrolls history, the
// left button opens the link shown, with the settings' modifier held, or selects, a
// press by the cell, a double by the word and a triple by the line, and the middle
// pastes the primary selection
func (c *client) point(s *session, ev terminal.Event) {
	press := ev.MouseAction == terminal.MouseActionPress
	switch {
	case press && ev.MouseBtn == terminal.MouseBtnWheelUp:
		c.scroll(s, wheelLines)
	case press && ev.MouseBtn == terminal.MouseBtnWheelDown:
		c.scroll(s, -wheelLines)
	case press && ev.MouseBtn == terminal.MouseBtnLeft && c.opens(s, ev):
		c.open(s.uris[c.frame.Link])
	case press && ev.MouseBtn == terminal.MouseBtnLeft:
		c.begin(s, ev.MouseX, ev.MouseY)
	case press && ev.MouseBtn == terminal.MouseBtnMiddle && c.desktop != nil:
		c.desktop.Paste(terminal.SelectionPrimary)
	case ev.MouseAction == terminal.MouseActionDrag && c.sel != nil && c.sel.making:
		c.sel.at = [2]int{ev.MouseX, ev.MouseY}
		c.extend(s)
	case ev.MouseAction == terminal.MouseActionRelease && ev.MouseBtn == terminal.MouseBtnLeft && c.sel != nil && c.sel.making:
		c.made()
	}
}

// spot is the cell of s's lines under the pointer at x, y; from the strip
// down, the last row's last cell
func (c *client) spot(s *session, x, y int) view.Spot {
	cols, rows := max(int(s.screen.State.Cols), 1), max(min(int(s.screen.State.Rows), c.view.H-1), 1)
	if y >= rows {
		x, y = cols-1, rows-1
	}
	return view.Spot{Line: s.screen.Top() - int64(s.screen.Back) + int64(max(y, 0)), X: min(max(x, 0), cols-1)}
}

// begin starts a selection at the pointer's cell, by the unit its presses ask
func (c *client) begin(s *session, x, y int) {
	spot, now, p := c.spot(s, x, y), time.Now(), &c.pressed
	if now.Sub(p.at) < pressWait && spot == p.spot {
		p.count = p.count%3 + 1
	} else {
		p.count = 1
	}
	p.at, p.spot = now, spot
	by := units[p.count]
	c.sel = &selection{anchor: spot, extent: spot, by: by, at: [2]int{x, y}, some: by != view.ByCell, making: true}
	c.reselect(s)
}

// extend selects to the pointer's cell; held at the view's top with lines above,
// or below it scrolled back, the view scrolls on under it
func (c *client) extend(s *session) {
	sel := c.sel
	sel.extent = c.spot(s, sel.at[0], sel.at[1])
	sel.some = sel.some || sel.extent != sel.anchor
	c.reselect(s)
	rows := min(int(s.screen.State.Rows), c.view.H-1)
	if y := sel.at[1]; y <= 0 && s.screen.Back < held(s) || y >= rows && s.screen.Back > 0 {
		c.edge.Reset(edgeEvery)
	} else {
		c.edge.Stop()
	}
}

// creep scrolls a drag held at the view's top a line back, or one held below
// it a line forth
func (c *client) creep() {
	if s, sel := c.shown(), c.sel; s != nil && sel != nil && sel.making {
		if sel.at[1] <= 0 {
			c.scroll(s, 1)
		} else {
			c.scroll(s, -1)
		}
	}
}

func (c *client) reselect(s *session) {
	sel := c.sel
	sel.cells, c.owed = view.Select(&s.screen, sel.anchor, sel.extent, sel.by), true
}

// made ends a drag: a press that selected nothing drops the selection, and any
// other's text is taken, at once where the history it spans is kept
func (c *client) made() {
	c.edge.Stop()
	sel, s := c.sel, c.shown()
	if sel.making, sel.taking, c.owed = false, sel.some, true; !sel.some {
		c.sel = nil
	} else if lo, hi := c.wanted(s); missing(&s.screen.History, lo, hi) == 0 {
		c.take(s)
	}
}

// take takes the text of the selection made, for the primary selection, and the
// clipboard where a copy waited for it
func (c *client) take(s *session) {
	sel := c.sel
	if sel == nil || !sel.taking {
		return
	}
	sel.taking, sel.text = false, view.Text(&s.screen, sel.cells)
	c.copy(terminal.SelectionPrimary, sel.text)
	if sel.clip {
		c.copy(terminal.SelectionClipboard, sel.text)
	}
	c.trim(s)
}

// What the strip says of a paste asked for nested, and of a copy too long
const (
	noPaste = "in a terminal, paste with its own keys"
	tooLong = "not copied: over 512 KiB"
)

// copied hands the selection's text to the clipboard, once it is taken
func (c *client) copied() {
	switch sel := c.sel; {
	case sel == nil || !sel.some:
	case sel.making || sel.taking:
		sel.clip = true
	default:
		c.copy(terminal.SelectionClipboard, sel.text)
	}
}

// copy hands text to sel, one way in both front ends, in the place of what a
// program put there
func (c *client) copy(sel terminal.Selection, text string) {
	if c.fits(text) {
		c.owed = c.owed || c.setBy[sel] != 0
		c.offered[sel], c.setBy[sel] = nil, 0
		c.term.Copy(sel, text)
	}
}

// fits reports whether text is copied: no terminal is sent one past copyBytes,
// and the strip says so
func (c *client) fits(text string) bool {
	if len(text) > copyBytes {
		c.message, c.owed = tooLong, true
		return false
	}
	return true
}

// primary is the selection paste_primary pastes: the clipboard on Windows, which
// has no primary selection
func (c *client) primary() terminal.Selection {
	if c.windows {
		return terminal.SelectionClipboard
	}
	return terminal.SelectionPrimary
}

// pasted has sel's text pasted to the program shown, as a paste that arrives
func (c *client) pasted(sel terminal.Selection) {
	if c.desktop == nil {
		c.message, c.owed = noPaste, true
		return
	}
	c.desktop.Paste(sel)
}
