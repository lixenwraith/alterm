package client

import (
	"cmp"
	"slices"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// caret is the terminal's cursor as the client gave it last
type caret struct {
	shape terminal.CursorShape
	color config.Ink
	told  config.Ink // what the server was told is the color of the program's with the focus
	set   bool       // the settings have a word in how it is drawn here, or a program had

	// Where alterm has it blink: the cursor as the last frame had it, since when that is so, and when
	// it is shown or hidden next, where the client waits for that
	at    view.Cursor
	since time.Time
	due   *time.Timer
	waits bool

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
	return c.desktop != nil || set.ColorBy != nil || set.Block.By != nil || set.Underline.By != nil || set.Bar.By != nil || set.Shape|set.Block.As|set.Underline.As|set.Bar.As != terminal.CursorDefault || set.Blink != config.BlinkProgram ||
		set.Color.Set || set.Block.Color.Set || set.Underline.Color.Set || set.Bar.Color.Set || set.Select.Set || set.Typing.Set
}

// styled is the frame's cursor as the settings have that drawn and as it blinks now, the terminal's given
// its color
func (c *client) styled(cursor view.Cursor) view.Cursor {
	if c.inks() != c.caret.told {
		c.tellColors()
	}
	if cursor.Visible {
		ink := config.Ink{}
		if at := [2]int{cursor.X, cursor.Y}; at != c.script.at || c.script.stood.IsZero() {
			c.script.at, c.script.stood = at, time.Now()
		}
		c.script.asked = cursor.Shape
		if cursor.Shape, ink = c.drawn(cursor.Shape); ink != c.caret.color {
			c.caret.color = ink
			c.term.SetCursorColor(ink.RGB, ink.Set)
		}
		cursor.Visible = cursor.Shape != config.NoCursor
	}
	return c.blink(cursor)
}

// setting is the shape, steady, of a cursor that a program asked for as asked, and how the settings have
// that drawn
func (c *client) setting(asked terminal.CursorShape) (shape terminal.CursorShape, as config.Drawn) {
	set := &c.cfg.Cursor
	if shape = asked + asked&1; shape == terminal.CursorDefault { // as DECSCUSR numbers them, a steady one behind one that blinks
		if shape = set.Shape; shape == terminal.CursorDefault && c.desktop != nil {
			shape = terminal.CursorBlock
		}
	}
	switch shape {
	case terminal.CursorBlock:
		return shape, set.Block
	case terminal.CursorUnderline:
		return shape, set.Underline
	case terminal.CursorBar:
		return shape, set.Bar
	}
	return shape, config.Drawn{Color: set.Color, By: set.ColorBy} // of a shape that is the terminal's to know
}

// inks is the color of the cursor of the program with the focus, whether it is shown now or the mode's is
func (c *client) inks() config.Ink {
	asked := terminal.CursorDefault
	if c.focus != nil {
		asked = terminal.CursorShape(c.focus.screen.State.Cursor)
	}
	_, as := c.setting(asked)
	return as.Color
}

// nesting is what the terminal alterm is nested in is asked for of its own colors: its text's, its background
// and the sixteen that its settings have, as past those a palette is xterm's
var nesting = [...]terminal.TermColor{terminal.ColorForeground, terminal.ColorBackground, 0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}

// colored tells the server what the terminal answered, or that one of its colors is another
func (c *client) colored(terminal.Event) error {
	c.tellColors()
	c.grounded()
	c.ground()
	return nil
}

// tellColors tells the server the colors that the client draws in, where they are others than it told last,
// for a program that asks for one: in a window the settings', past whose sixteen it draws in xterm's, as it
// is taken to where it says none; nested the terminal's, as far as that answered, and the settings' cursor's
func (c *client) tellColors() {
	own := make([]uint32, 259)
	set := func(i int, of color.RGB) { own[i] = 1<<24 | uint32(of.R)<<16 | uint32(of.G)<<8 | uint32(of.B) }
	if c.desktop != nil {
		for i, of := range c.cfg.Colors.Palette {
			set(i, of)
		}
		set(256, c.cfg.Colors.Foreground)
		set(257, c.cfg.Colors.Background)
	} else {
		for _, which := range nesting {
			if of, known := c.term.Color(which); known {
				set(int(which), of)
			}
		}
	}
	if c.caret.told = c.inks(); c.caret.told.Set {
		set(258, c.caret.told.RGB)
	}
	for len(own) > 0 && own[len(own)-1] == 0 {
		own = own[:len(own)-1]
	}
	if c.owned == nil || !slices.Equal(own, c.owned) {
		c.owned = own
		c.put(&wire.Colors{Colors: own})
	}
}

// drawn is the shape a cursor asked for as asked is drawn in, blinking or not, and its color, which its program
// may have set. That of the mode, of a line edited and of a text typed is alterm's own, whose shape says
// something: it stays. Nested the terminal draws its own cursor as its window loses the focus.
func (c *client) drawn(asked terminal.CursorShape) (shape terminal.CursorShape, ink config.Ink) {
	set, blinks := &c.cfg.Cursor, asked&1 != 0
	shape, as := c.setting(asked)
	ink = c.script.ink(as)
	switch s := c.focus; {
	case c.typing != nil || c.list != nil: // which has one where a text is typed in it
		ink = cmp.Or(set.Typing, ink)
	case s.mode != nil:
		ink = cmp.Or(set.Select, ink)
	default:
		if as.As != terminal.CursorDefault && s.pane.Edited == nil {
			shape = as.As
		}
		if s.ink != 0 {
			ink = config.Ink{RGB: color.RGB{R: uint8(s.ink >> 16), G: uint8(s.ink >> 8), B: uint8(s.ink)}, Set: true}
		}
	}
	if c.desktop != nil && !c.focused {
		if set.Window.As != terminal.CursorDefault {
			shape = set.Window.As
		}
		if set.Window.Color.Set {
			ink = set.Window.Color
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
	c.caret.found, c.caret.at = time.Time{}, view.Cursor{}
	c.wait(0)
	return false
}

// blink is a window's cursor as it is now, or any that is marked: one that blinks is steady, and shown
// and hidden in turn from when it was last another, until it rests shown. Marked, it blinks whatever it
// is, by a time that a terminal's own may be past.
func (c *client) blink(cursor view.Cursor) view.Cursor {
	if cursor != c.caret.at {
		c.caret.at, c.caret.since = cursor, time.Time{}
	}
	if c.frame.Finds {
		gone, next := time.Since(c.caret.found), c.cfg.Cursor.Find.Time
		if half := gone / findHalf; cursor.Visible {
			cursor.Shape, cursor.Visible, next = cursor.Shape+cursor.Shape&1, half%2 == 0, min((half+1)*findHalf, next)
		}
		c.wait(max(next-gone, 1)) // which this frame may have taken the rest of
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

// flip shows or hides the cursor as the time for that comes: by itself, but with the marks that find it
func (c *client) flip() {
	if c.owed = c.owed || c.frame.Finds; !c.owed {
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
