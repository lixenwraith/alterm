package client

import (
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// caret is the terminal's cursor as the client gave it last
type caret struct {
	shape terminal.CursorShape
	set   bool // the settings have a word in how it is drawn here

	// Where alterm has it blink: the cursor as the last frame had it, since when that is so, and when
	// it is shown or hidden next, where the client waits for that
	at    terminal.Cursor
	since time.Time
	due   *time.Timer
	waits bool
	inked bool // its cells take a color while it is shown

	found time.Time // when the command that marks it was given, zero for no marks
}

// findHalf is how long the cursor is shown, and hidden, while it is marked
const findHalf = 100 * time.Millisecond

// idle is a setting's cursor as a view draws it in cells, nil for none
func idle(d config.Drawn) *view.Idle {
	switch d.As {
	case terminal.CursorBlock:
		return &view.Idle{Attr: terminal.AttrReverse, Ink: d.Color.RGB, Colored: d.Color.Set}
	case terminal.CursorUnderline:
		return &view.Idle{Attr: terminal.AttrUnderline, Ink: d.Color.RGB, Colored: d.Color.Set}
	}
	return nil
}

// styles reports whether the settings have a word in how the cursor is drawn: in a window they do, where
// alterm blinks it
func (c *client) styles() bool {
	set := &c.cfg.Cursor
	return c.desktop != nil || set.Shape|set.Block.As|set.Underline.As|set.Bar.As != terminal.CursorDefault || set.Blink != config.BlinkProgram
}

// styled is the frame's cursor as the settings have that drawn and as it blinks now, the cells beneath it
// of its color
func (c *client) styled(cursor terminal.Cursor) terminal.Cursor {
	ink := config.Ink{}
	if cursor.Visible {
		cursor.Shape, ink = c.drawn(cursor.Shape)
		cursor.Visible = cursor.Shape != config.NoCursor
	}
	c.caret.inked = ink.Set
	if cursor = c.blink(cursor); cursor.Visible && ink.Set {
		c.view.Ink(cursor, ink.RGB)
	}
	return cursor
}

// drawn is the shape a cursor asked for as asked is drawn in, blinking or not, and its color. That of
// the mode, and of a text typed, is alterm's own, whose shape says something: it stays. Nested the
// terminal has a color of its own, and it draws its own cursor as its window loses the focus.
func (c *client) drawn(asked terminal.CursorShape) (shape terminal.CursorShape, ink config.Ink) {
	set, blinks := &c.cfg.Cursor, asked&1 != 0 // as DECSCUSR numbers them, a steady one the next
	if shape = asked + asked&1; shape == terminal.CursorDefault {
		if shape = set.Shape; shape == terminal.CursorDefault && c.desktop != nil {
			shape = terminal.CursorBlock
		}
	}
	as := config.Drawn{}
	switch shape {
	case terminal.CursorBlock:
		as = set.Block
	case terminal.CursorUnderline:
		as = set.Underline
	case terminal.CursorBar:
		as = set.Bar
	}
	if as.As != terminal.CursorDefault && c.typing == nil && c.focus.mode == nil {
		shape = as.As
	}
	if c.desktop != nil {
		if ink = as.Color; !c.focused {
			if set.Window.As != terminal.CursorDefault {
				shape = set.Window.As
			}
			if set.Window.Color.Set {
				ink = set.Window.Color
			}
		}
	}
	if set.Blink != config.BlinkProgram {
		blinks = set.Blink == config.BlinkAlways
	}
	if blinks && shape != terminal.CursorDefault && shape != config.NoCursor {
		shape--
	}
	return shape, ink
}

// finds reports whether the cursor is marked still, and as that ends has it blink from there on
func (c *client) finds() bool {
	if time.Since(c.caret.found) < c.cfg.Cursor.Find.Time {
		return true
	}
	c.caret.found, c.caret.at = time.Time{}, terminal.Cursor{}
	c.wait(0)
	return false
}

// blink is a window's cursor as it is now, or any that is marked: one that blinks is steady, and shown
// and hidden in turn from when it was last another, until it rests shown. Marked, it blinks whatever it
// is, by a time that a terminal's own may be past.
func (c *client) blink(cursor terminal.Cursor) terminal.Cursor {
	if cursor != c.caret.at {
		c.caret.at, c.caret.since = cursor, time.Time{}
	}
	if c.frame.Finds {
		gone, next := time.Since(c.caret.found), c.cfg.Cursor.Find.Time
		if half := gone / findHalf; cursor.Visible {
			cursor.Shape, cursor.Visible, next = cursor.Shape+cursor.Shape&1, half%2 == 0, min((half+1)*findHalf, next)
		}
		c.wait(next - gone)
		return cursor
	}
	if !cursor.Visible || cursor.Shape&1 == 0 || c.desktop == nil { // which has its terminal blink it
		c.wait(0)
		return cursor
	}
	cursor.Shape++
	now, set := time.Now(), &c.cfg.Cursor
	if c.caret.since.IsZero() {
		c.caret.since = now
	}
	half := now.Sub(c.caret.since) / set.BlinkTime
	if set.BlinkRest > 0 && half >= set.BlinkRest/set.BlinkTime {
		c.wait(0)
		return cursor
	}
	cursor.Visible = half%2 == 0
	c.wait(c.caret.since.Add((half + 1) * set.BlinkTime).Sub(now))
	return cursor
}

// flip shows or hides the cursor as the time for that comes: by itself where no cell is another for it
func (c *client) flip() {
	if c.owed = c.owed || c.caret.inked || c.frame.Finds; !c.owed {
		c.term.SetCursorVisible(c.blink(c.caret.at).Visible)
	}
}

// wait has the client draw again after d, or for the cursor's sake no more with 0
func (c *client) wait(d time.Duration) {
	if d > 0 {
		c.caret.due.Reset(d)
	} else if c.caret.waits {
		c.caret.due.Stop()
	}
	c.caret.waits = d > 0
}
