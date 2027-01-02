package client

import (
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

const (
	block, underline, bar                   = terminal.CursorBlock, terminal.CursorUnderline, terminal.CursorBar
	blockBlinks, underlineBlinks, barBlinks = terminal.CursorBlockBlink, terminal.CursorUnderlineBlink, terminal.CursorBarBlink
)

// pointed is a client of four panes, nested or in a window, each with text of every kind of cell,
// and in the pane with the focus the cursor over it
type pointed struct {
	*client
	term *fake
	at   [5]*wire.Update // by its session's number
	has  [5][]core.Cell  // and the cells it has
}

func newPointed(t *testing.T, text string, window bool, seed uint64) *pointed {
	r := rand.New(rand.NewPCG(seed, 42))
	d := newDesk(40, 13)
	p := &pointed{term: d.fake}
	var on terminal.Terminal = p.term
	if window {
		on = d
	}
	p.client = newClient(on, io.Discard, set(t, text))
	shows(p.client, ofFour(0, 1, false))
	for _, s := range p.panes {
		w, h := s.pane.Place.W, s.pane.Place.H
		cells := make([]core.Cell, w*h)
		for i := range cells {
			cells[i] = core.Cell{Rune: rune('a' + r.IntN(26)), Fg: color.RGB{R: uint8(r.IntN(256))}, Bg: color.RGB{B: uint8(r.IntN(256))}, Attrs: terminal.Attr(r.IntN(1 << 10))}
			if x := i % w; x > 0 && r.IntN(4) == 0 && cells[i-1].Attrs&terminal.AttrWide == 0 {
				cells[i-1].Rune, cells[i-1].Attrs = '中', cells[i-1].Attrs&^terminal.AttrSpacer|terminal.AttrWide
				if cells[i].Rune, cells[i].Attrs = 0, terminal.AttrSpacer; x > 1 && cells[i-2].Attrs&terminal.AttrWide != 0 {
					cells[i-2].Rune, cells[i-2].Attrs = 'x', 0
				}
			}
		}
		for range 1 + r.IntN(w*h/4) { // and blanks, as most of a screen is
			if i := r.IntN(w * h); cells[i].Attrs&(terminal.AttrWide|terminal.AttrSpacer) == 0 {
				cells[i] = core.Cell{Rune: ' ', Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
			}
		}
		p.has[s.id] = cells
		u := update(s.id, 0, w, h, cells, core.ModeCursorVisible)
		u.State.CursorX, u.State.CursorY = int32(r.IntN(w)), int32(r.IntN(h))
		u.State.Cursor = uint8(r.IntN(7))
		p.at[s.id] = u
		p.handle(arrives(u))
	}
	p.draw()
	return p
}

// asks has session id's program ask for a cursor of a shape
func (p *pointed) asks(id uint32, shape terminal.CursorShape, visible bool) {
	u := p.at[id]
	u.State.Cursor, u.State.Modes = uint8(shape), core.ModeCursorVisible
	if !visible {
		u.State.Modes = 0
	}
	p.handle(arrives(u))
	p.draw()
}

// over is the cells of the last frame that a block at session id's cursor is over
func (p *pointed) over(id uint32) (from, to int) {
	u, at := p.at[id], p.find(id).pane.Place
	frame, _ := p.term.last()
	return terminal.Cursor{X: at.X + int(u.State.CursorX), Y: at.Y + int(u.State.CursorY), Visible: true, Shape: block}.Over(frame, p.term.w, p.term.h)
}

// Whatever of the cursor's the settings set, no cell of a frame differs from the one without but those
// under the cursors of the other panes, of a wide rune both, and with none of it set none; they are as
// they were again as those go; and the terminal's own cursor has the settings' shape and color
func TestTheCursorsSettingsChangeItsCellsAlone(t *testing.T) {
	const amber, dull = "#ffb000", "#555555"
	for _, c := range []struct {
		text   string
		own    bool                              // the terminal's cursor has a color
		idle   func(terminal.Cell) terminal.Cell // and those of the others anywhere, nil for not
		shapes map[terminal.CursorShape][2]terminal.CursorShape
	}{
		{"", false, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {terminal.CursorDefault, block}, bar: {bar, bar}, underlineBlinks: {underlineBlinks, underline}}},
		{`color = "` + amber + `"`, true, nil, map[terminal.CursorShape][2]terminal.CursorShape{bar: {bar, bar}, blockBlinks: {blockBlinks, block}}},
		{`color = "` + amber + `"` + "\nblink = \"never\"", true, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {terminal.CursorDefault, block}}},
		{`bar = { color = "` + amber + `", as = "block" }`, true, nil, map[terminal.CursorShape][2]terminal.CursorShape{bar: {block, block}, barBlinks: {blockBlinks, block}, underline: {underline, underline}}},
		{`shape = "underline"`, false, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {underline, underline}, bar: {bar, bar}}},
		{"shape = \"bar\"\nbar = { as = \"underline\" }", false, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {underline, underline}}},
		{`blink = "always"`, false, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {terminal.CursorDefault, block}, bar: {barBlinks, bar}, blockBlinks: {blockBlinks, block}}},
		{`blink = "never"`, false, nil, map[terminal.CursorShape][2]terminal.CursorShape{barBlinks: {bar, bar}, underline: {underline, underline}}},
		{`pane_unfocused = { shape = "block" }`, false, func(c terminal.Cell) terminal.Cell {
			c.Attrs ^= terminal.AttrReverse
			return c
		}, map[terminal.CursorShape][2]terminal.CursorShape{bar: {bar, bar}}},
		{`pane_unfocused = { shape = "underline", color = "` + dull + `" }`, false, func(c terminal.Cell) terminal.Cell {
			c.Attrs = (c.Attrs ^ terminal.AttrUnderline) &^ terminal.AttrDim
			if gray := (color.RGB{R: 0x55, G: 0x55, B: 0x55}); c.Attrs&terminal.AttrReverse != 0 {
				c.Bg, c.Attrs = gray, c.Attrs&^terminal.AttrBgColor
			} else {
				c.Fg, c.Attrs = gray, c.Attrs&^terminal.AttrFgColor
			}
			return c
		}, map[terminal.CursorShape][2]terminal.CursorShape{bar: {bar, bar}}},
	} {
		for seed := range uint64(40) {
			window := seed%2 == 0
			p, q := newPointed(t, "[cursor]\n"+c.text+"\n", window, seed), newPointed(t, "", window, seed)
			differs := func(what string, idle bool) {
				t.Helper()
				is, _ := p.term.last()
				was, _ := q.term.last()
				may := make([]bool, len(is))
				for id := uint32(1); id < 5; id++ {
					from, to := p.over(id)
					for i := from; i < to; i++ {
						want := was[i]
						if idle && id > 1 {
							want = c.idle(want)
						}
						if may[i] = id > 1; is[i] != want {
							t.Fatalf("%q, in a window %v, seed %d, %s: cell %d under the cursor of pane %d is %+v, was %+v", c.text, window, seed, what, i, id, is[i], was[i])
						}
					}
				}
				for i := range is {
					if is[i] != was[i] && !may[i] {
						t.Fatalf("%q, in a window %v, seed %d, %s: cell %d of no cursor is %+v, was %+v", c.text, window, seed, what, i, is[i], was[i])
					}
				}
			}
			for asked, want := range c.shapes {
				p.asks(1, asked, true)
				q.asks(1, asked, true)
				at := want[0]
				if window {
					at = want[1]
				}
				if got := p.term.cursor; got.Shape != at || !got.Visible || got.X != q.term.placed.X || got.Y != q.term.placed.Y {
					t.Fatalf("%q, in a window %v: a program's shape %d is the cursor %+v, want the shape %d", c.text, window, asked, got, at)
				}
				want := terminal.Cursor{}
				if want.Colored = c.own && (!strings.HasPrefix(c.text, "bar") || asked >= barBlinks); want.Colored {
					want.Color = color.RGB{R: 0xff, G: 0xb0}
				}
				if got := p.term.placed; got.Color != want.Color || got.Colored != want.Colored {
					t.Fatalf("%q, in a window %v: a program's shape %d is drawn in %v, %v, want %v", c.text, window, asked, got.Color, got.Colored, want.Color)
				}
				differs(fmt.Sprintf("shape %d", asked), c.idle != nil)
				p.asks(1, asked, false)
				q.asks(1, asked, false)
				if differs("the cursor hidden", c.idle != nil); p.term.cursor.Visible {
					t.Fatalf("%q: a cursor its program hides is shown", c.text)
				}
			}
			for id := uint32(2); id < 5; id++ {
				p.asks(id, block, false)
				q.asks(id, block, false)
			}
			if differs("every cursor hidden", false); !slices.Equal(p.view.Cells, q.view.Cells) {
				t.Fatalf("%q: the frame is not as it was", c.text)
			}
		}
	}
}

// In a window without the focus the cursor is as the settings have it there, and as it was once the
// focus is back; nested that is the terminal's to draw
func TestAWindowWithoutTheFocusHasACursorOfItsOwn(t *testing.T) {
	focus := func(on bool) terminal.Event { return terminal.Event{Type: terminal.EventFocus, Focused: on} }
	for text, want := range map[string]terminal.CursorShape{
		`window_unfocused = {}`:                                                                 bar,
		`window_unfocused = { shape = "underline" }`:                                            underline,
		`window_unfocused = { shape = "none" }`:                                                 0,
		`window_unfocused = { shape = "hollow" }`:                                               terminal.CursorHollow,
		`window_unfocused = { color = "#555555" }`:                                              bar,
		"bar = { as = \"block\" }\nwindow_unfocused = { shape = \"bar\", color = \"#555555\" }": bar,
		"blink = \"always\"\nwindow_unfocused = { shape = \"hollow\", color = \"#555555\" }":    terminal.CursorHollow, // steady, as terminal is given each
	} {
		for _, window := range []bool{true, false} {
			p := newPointed(t, "[cursor]\n"+text+"\n", window, 7)
			p.asks(1, bar, true)
			was, frame := p.term.cursor, slices.Clone(p.view.Cells)
			p.event(focus(false))
			p.draw()
			got, want := p.term.cursor, terminal.Cursor{X: was.X, Y: was.Y, Shape: want, Visible: want != 0}
			if strings.Contains(text, "color") {
				want.Color, want.Colored = color.RGB{R: 0x55, G: 0x55, B: 0x55}, true
			}
			if window && (got.Visible != want.Visible || want.Visible && got != want) || !window && got != was {
				t.Errorf("%q, in a window %v: without the focus the cursor is %+v, want %+v", text, window, got, want)
			}
			if !slices.Equal(p.view.Cells, frame) {
				t.Errorf("%q, in a window %v: without the focus a cell is another", text, window)
			}
			p.event(focus(true))
			if p.draw(); p.term.cursor != was || !slices.Equal(p.view.Cells, frame) {
				t.Errorf("%q, in a window %v: the focus back, the cursor is %+v, want %+v", text, window, p.term.cursor, was)
			}
		}
	}
}

// Nested the terminal is sent a color as the cursor comes to have another and at no other time, and its own
// again where the settings have none for a shape, once they are read again with none, and as the client ends
func TestNestedACursorsColorIsSentOnceAChange(t *testing.T) {
	const amber, green, own = "12;#ffb000", "12;#2ee66b", "112"
	colored := "[cursor]\nblock = { color = \"#ffb000\" }\nbar = { color = \"#2ee66b\" }\n"
	for _, c := range []struct {
		text, then string // the settings, and as they are read again
		want       []string
	}{
		{colored, colored, []string{green, amber, own, green, own}},
		{colored, "", []string{green, amber, own, green, own}},
		{"[cursor]\ncolor = \"#ffb000\"\nbar = { color = \"#2ee66b\" }\n", colored, []string{green, amber, green, own}},
		{"", "", nil},
	} {
		out := &sink{}
		term := terminal.NewWithBackend(out, terminal.ColorModeTrueColor)
		if err := term.Init(); err != nil {
			t.Fatal(err)
		}
		cl := newClient(term, io.Discard, set(t, c.text))
		shows(cl, ofTabs(0, 0, 1))
		draws := func() {
			for cl.owed = true; cl.owed; time.Sleep(time.Millisecond) {
				cl.draw()
			}
		}
		u := update(1, 0, 40, 2, make([]core.Cell, 80), core.ModeCursorVisible)
		for i, shape := range []terminal.CursorShape{bar, bar, barBlinks, block, blockBlinks, block, terminal.CursorDefault, bar} {
			u.State.Cursor, u.State.CursorX = uint8(shape), int32(i)
			cl.handle(arrives(u))
			draws()
		}
		cl.use(set(t, c.then))
		draws()
		draws()
		term.Fini()
		var got []string
		for _, sent := range strings.Split(out.out.String(), "\x1b]")[1:] {
			if osc, _, _ := strings.Cut(sent, "\x1b\\"); strings.HasPrefix(osc, "12;") || osc == own {
				got = append(got, osc)
			}
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%q, and then %q: the terminal is sent %q, want %q", c.text, c.then, got, c.want)
		}
	}
}

// The cursor of the pane with the focus is in the color its program set, ahead of the settings' for its shape, from the
// update that says one to the next that does, and in the settings' or the terminal's again behind one that gives it back;
// but the mode's, a text's as it is typed and a window's without the focus that has a color of its own. A pane attached
// to anew has none till an update says one.
func TestTheCursorIsInTheColorItsProgramSet(t *testing.T) {
	const amber, dull, green, red = 0xffb000, 0x555555, 0x2ee66b, 0xff0000
	for _, c := range []struct {
		text      string
		own, away uint32 // the settings' own, and what a window without the focus has: 0 for the program's or none
	}{
		{"", 0, 0}, {`color = "#ffb000"`, amber, 0}, {`window_unfocused = { color = "#555555" }`, 0, dull}, {`block = { color = "#ffb000", as = "bar" }`, amber, 0},
	} {
		for _, window := range []bool{true, false} {
			p := newPointed(t, "[cursor]\n"+c.text+"\n", window, 3)
			is := func(what string, want uint32) {
				t.Helper()
				p.owed = true
				p.draw()
				got := uint32(0)
				if at := p.term.placed; at.Colored {
					got = uint32(at.Color.R)<<16 | uint32(at.Color.G)<<8 | uint32(at.Color.B)
				}
				if got != want {
					t.Errorf("%q, in a window %v, %s: the cursor is in #%06x, want #%06x", c.text, window, what, got, want)
				}
			}
			sets := func(id, of uint32) { // 0 gives it back
				if p.at[id].State.CursorColor, p.at[id].Recolored = of, true; of != 0 {
					p.at[id].State.CursorColor |= 1 << 24
				}
				p.asks(id, block, true)
				p.at[id].Recolored = false
			}
			for id := uint32(1); id < 5; id++ {
				p.asks(id, block, true)
			}
			is("none set", c.own)
			sets(1, green)
			sets(2, red)
			is("one set", green)
			p.at[1].State.CursorColor = 0
			p.asks(1, block, true)
			is("behind an update that says none", green)
			p.event(terminal.Event{Type: terminal.EventFocus})
			want := uint32(green)
			if window && c.away != 0 {
				want = c.away
			}
			is("without the focus", want)
			p.event(terminal.Event{Type: terminal.EventFocus, Focused: true})
			p.enter(p.focus)
			is("in the mode", c.own)
			p.leaveMode(p.focus)
			p.asksFor("a name", func(*client, string) {})
			is("a text typed", c.own)
			p.untyped()
			is("both left", green)
			shows(p.client, ofFour(1, 2, false))
			is("another pane's", red)
			shows(p.client, ofFour(2, 3, false))
			is("that of one that set none", c.own)
			sets(1, 0)
			shows(p.client, ofFour(3, 1, false))
			is("given back", c.own)
			sets(1, green)
			p.enter(p.find(2))                  // by which it is kept
			shows(p.client, ofFour(4, 1, true)) // the others are hidden
			shows(p.client, ofFour(5, 2, false))
			for id := uint32(2); id < 5; id++ {
				p.asks(id, block, true)
			}
			p.leaveMode(p.find(2))
			is("attached to anew", c.own)
			p.use(p.cfg)
			shows(p.client, ofFour(6, 1, false))
			is("the settings read again", green)
		}
	}
}

// A client tells the colors it draws in as it starts and as one of them is another, once: in a window the
// settings', nested the terminal's own as that answers, asked again as the settings are read, and in both the
// cursor's, as the program with the focus has it, whatever the mode's is and the focus of the window
func TestAClientTellsTheColorsItDrawsIn(t *testing.T) {
	const own, green, amber = `foreground = "#c0caf5"` + "\n", 0x12ee66b, 0x1ffb000
	colored := "[cursor]\nblock = { color = \"#ffb000\" }\nbar = { color = \"#2ee66b\" }\nwindow_unfocused = { color = \"#555555\" }\n[colors]\n" + own
	for _, window := range []bool{true, false} {
		d := newDesk(40, 13)
		var on terminal.Terminal = d.fake
		if window {
			on = d
		}
		c := newClient(on, io.Discard, set(t, colored))
		told := func(what string, fg, cursor uint32) {
			t.Helper()
			var got [][]uint32
			for _, m := range said(c) {
				if m, ok := m.(*wire.Colors); ok {
					got = append(got, m.Colors)
				}
			}
			if cursor == 1 { // nothing is to be told
				if len(got) > 0 {
					t.Errorf("in a window %v, %s: the server is told %x", window, what, got)
				}
				return
			}
			want := make([]uint32, 259)
			if want[258] = cursor; window {
				for i, of := range unthemed().Colors.Palette {
					want[i] = 1<<24 | uint32(of.R)<<16 | uint32(of.G)<<8 | uint32(of.B)
				}
				want[256], want[257] = fg, 1<<24
			}
			for which, of := range d.own {
				want[which] = 1<<24 | uint32(of.R)<<16 | uint32(of.G)<<8 | uint32(of.B)
			}
			for len(want) > 0 && want[len(want)-1] == 0 {
				want = want[:len(want)-1]
			}
			if len(got) != 1 || !slices.Equal(got[0], want) {
				t.Errorf("in a window %v, %s: the server is told %x, want %x", window, what, got, want)
			}
		}
		at := uint32(amber) // a window's own cursor is a block, and which a terminal has nobody knows
		if !window {
			at = 0
		}
		told("as it starts", 0x1c0caf5, at)
		shows(c, ofFour(0, 1, false))
		asks := func(id uint32, shape terminal.CursorShape) {
			place := c.find(id).pane.Place
			u := update(id, 0, place.W, place.H, make([]core.Cell, place.W*place.H), core.ModeCursorVisible)
			u.State.Cursor = uint8(shape)
			c.handle(arrives(u))
			c.draw()
		}
		for id := uint32(1); id < 5; id++ {
			asks(id, terminal.CursorDefault)
		}
		told("with four programs", 0, 1)
		asks(1, bar)
		told("a bar asked for", 0x1c0caf5, green)
		asks(1, barBlinks)
		asks(2, block)
		told("one that blinks, and a block without the focus", 0, 1)
		c.event(terminal.Event{Type: terminal.EventFocus})
		c.draw()
		c.enter(c.focus)
		c.draw()
		told("the window without the focus, and in the mode", 0, 1)
		c.leaveMode(c.focus)
		c.use(set(t, colored))
		c.draw()
		told("the settings read again", 0, 1)
		c.use(set(t, strings.Replace(colored, own, "", 1)))
		c.draw()
		if window {
			told("another foreground", 0x1c0c0c0, green)
		} else {
			told("another foreground", 0, 1)
		}
		c.use(set(t, ""))
		c.draw()
		told("none set", 0x1c0c0c0, 0)
		if window {
			if d.asks > 0 {
				t.Error("a window is asked for colors of its own")
			}
			continue
		}
		if d.asks != 4 {
			t.Errorf("the terminal was asked for its colors %d times, as it started and as its settings were read", d.asks)
		}
		answers := func(own map[terminal.TermColor]color.RGB) {
			d.own = own
			c.event(terminal.Event{Type: terminal.EventColors})
		}
		answers(map[terminal.TermColor]color.RGB{terminal.ColorForeground: {}, terminal.ColorBackground: {R: 0xff, G: 0xff, B: 0xf0}, 4: {B: 0xee}})
		told("the terminal's answer", 0, 0)
		answers(d.own)
		told("the same again", 0, 1)
		answers(map[terminal.TermColor]color.RGB{terminal.ColorForeground: {R: 9}, terminal.ColorBackground: {}, 4: {B: 0xee}})
		told("another theme of the terminal's", 0, 0)
	}
}

// The command lights the pane with the focus for the settings' time, but for what a program gave a ground
// of its own, and in it whole the row and the column of the cursor, over the cells of a wide rune both,
// and has the cursor blink however it is; then all is as it was, cell for cell, and nothing wakes the
// client. A cursor that is not there has no row nor column: hidden.
func TestTheCursorIsFound(t *testing.T) {
	const ms = time.Millisecond
	pane, lines := color.RGB{R: 1, G: 2, B: 3}, color.RGB{R: 4, G: 5, B: 6}
	lit := 0
	for seed := range uint64(60) {
		synctest.Test(t, func(t *testing.T) {
			window, most := seed%2 == 0, []time.Duration{500 * ms, 250 * ms}[seed/2%2]
			text := fmt.Sprintf("[cursor]\nblink = %q\nfind = { pane = \"#010203\", lines = \"#040506\", time = %d }\n[keys.alterm]\ncursor_find = [\"f9\", \"prefix 9\"]\n",
				[]string{"never", "always", "program"}[seed%3], most.Milliseconds())
			if seed%5 == 0 {
				text += "[colors]\nbackground = \"#101010\"\n"
			}
			p := newPointed(t, text, window, seed)
			shown := seed%4 < 3
			p.at[1].State.Modes = 0
			p.at[1].State.Cursor = uint8(seed % 7)
			if shown {
				p.at[1].State.Modes = core.ModeCursorVisible
			}
			if seed%7 == 0 {
				p.at[1].State.Modes |= core.ModeReverseScreen
			}
			p.handle(arrives(p.at[1]))
			p.halves(time.Minute)
			was, at := slices.Clone(p.view.Cells), p.term.cursor
			said(p.client)
			for _, k := range [][]string{{"f9"}, {"ctrl_b", "9"}}[map[bool]int{true: 0, false: 1}[window]] {
				p.event(stroke(t, k))
			}
			p.draw()
			from, to := p.over(1)
			w := p.term.w
			place := p.focus.pane.Place
			for i, c := range p.view.Cells {
				x, y := i%w, i/w
				if x < place.X || x >= place.X+place.W || y < place.Y || y >= place.Y+place.H {
					if c != was[i] {
						t.Fatalf("seed %d: cell %d,%d of no pane with the focus is %+v, was %+v", seed, x, y, c, was[i])
					}
					continue
				}
				_, ground := terminal.CellColors(c)
				crossed := shown && (y == from/w || x >= from%w && x <= (to-1)%w)
				beside := shown && (x == from%w-1 && c.Attrs&terminal.AttrWide != 0 || x == (to-1)%w+1 && c.Attrs&terminal.AttrSpacer != 0)
				_, before := terminal.CellColors(was[i])
				free := before == color.RGB{} || seed%5 == 0 && window && before == color.RGB{R: 16, G: 16, B: 16}
				switch {
				case crossed && ground != lines, !crossed && ground != pane && ground != before && !(beside && ground == lines):
					t.Fatalf("seed %d: cell %d,%d of the pane is on %v, crossed %v, the cursor at %d,%d", seed, x, y, ground, crossed, from%w, from/w)
				case ground == pane && !free && seed%7 != 0:
					t.Fatalf("seed %d: cell %d,%d is lit, whose ground was %v", seed, x, y, before)
				}
				if blank := p.has[1][(y-place.Y)*place.W+x-place.X] == (core.Cell{Rune: ' ', Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}); blank && !crossed {
					if lit++; ground != pane {
						t.Fatalf("seed %d: cell %d,%d of the terminal's own ground is on %v", seed, x, y, ground)
					}
				}
				if x+1 < place.X+place.W && c.Attrs&terminal.AttrWide != 0 && p.view.Cells[i+1].Attrs&terminal.AttrSpacer != 0 {
					if _, half := terminal.CellColors(p.view.Cells[i+1]); (half == lines) != (ground == lines) {
						t.Fatalf("seed %d: half of the wide rune at %d,%d is lit", seed, x, y)
					}
				}
				if c.Rune != was[i].Rune {
					t.Fatalf("seed %d: cell %d,%d shows %q, not %q", seed, x, y, c.Rune, was[i].Rune)
				}
			}
			if now := p.term.cursor; now.Visible != shown || shown && now.Shape&1 != 0 || len(said(p.client)) > 0 {
				t.Fatalf("seed %d: the cursor is %+v as its marks come", seed, p.term.cursor)
			}
			turns, woke := p.halves(most + ms)
			want := 0
			if shown {
				want = int(most / (200 * ms) * 2)
			}
			if len(turns) != want || woke != want+1 {
				t.Fatalf("seed %d: in %v the cursor is shown or hidden at %v, woken %d", seed, most, turns, woke)
			}
			if !slices.Equal(p.view.Cells, was) || p.term.cursor != at {
				t.Fatalf("seed %d: past its time the cursor is %+v, was %+v, or a cell is another", seed, p.term.cursor, at)
			}
			if p.caret.at.Visible && window && p.caret.at.Shape&1 != 0 {
				if turns, _ := p.halves(time.Second); len(turns) == 0 || turns[0] != 529*ms {
					t.Fatalf("seed %d: past its time a cursor that blinks is hidden at %v", seed, turns)
				}
			}
		})
	}
	if lit < 200 {
		t.Errorf("%d cells were of the terminal's own ground: too few to tell", lit)
	}
}

// Scrolled back past the cursor's line no row nor column is lit, and in the mode those of its cursor are
func TestTheCursorIsFoundWhereItsViewIs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := play(set(t, "[cursor]\nfind = { pane = \"#010203\", lines = \"#040506\" }\n[keys.alterm]\ncursor_find = \"f9\"\n"), true)
		for _, c := range []struct {
			keys string
			x, y int // the cursor's cell, x -1 for none
		}{{"f9", 3, 0}, {"shift_page_up f9", 3, 23}, {"shift_page_up f9", -1, 0}, {"shift_end ctrl_shift_space j l ctrl_b ctrl_f f9", -1, 0}} {
			for _, k := range strings.Fields(c.keys) {
				p.event(stroke(t, k))
				p.serve()
			}
			if p.focus.mode != nil {
				if at := p.term.cursor; c.x < 0 {
					c.x, c.y = at.X, at.Y
				}
			}
			for i, cell := range p.view.Cells[:80*24] {
				crossed := c.x >= 0 && (i%80 == c.x || i/80 == c.y) // its program gave every other a ground
				if (cell.Bg == color.RGB{R: 4, G: 5, B: 6}) != crossed {
					t.Fatalf("after %s cell %d,%d is on %v, crossed %v", c.keys, i%80, i/80, cell.Bg, crossed)
				}
			}
			p.event(stroke(t, "ctrl_b"))
			p.event(stroke(t, "s"))
			if p.serve(); slices.ContainsFunc(p.view.Cells, func(c terminal.Cell) bool { return c.Bg == color.RGB{R: 4, G: 5, B: 6} }) {
				t.Fatalf("after %s the list is lit", c.keys)
			}
			p.event(stroke(t, "escape"))
			time.Sleep(time.Second)
			p.owed = true
			p.serve()
		}
	})
}

// The cursor of the mode, and of a text typed, takes the settings' color and is no other shape: a line
// under a cell selected tells it from a block
func TestTheModesCursorKeepsItsShape(t *testing.T) {
	p := newPointed(t, "[cursor]\ncolor = \"#ffb000\"\nblock = { as = \"bar\" }\nunderline = { as = \"block\" }\n", true, 1)
	for _, of := range []struct {
		keys string
		want terminal.CursorShape
	}{{"ctrl_shift_space", block}, {"v", underline}, {"?", block}} {
		p.event(stroke(t, of.keys))
		p.draw()
		at := p.term.cursor
		if at.Shape != of.want || !at.Visible || !at.Colored || at.Color != (color.RGB{R: 0xff, G: 0xb0}) {
			t.Errorf("after %s the cursor is %+v, want the shape %d", of.keys, at, of.want)
		}
	}
}

// The cursor of that mode has a color of its own where the settings give it one, and a text typed there that of any other;
// and in a style of its own, which true color alone draws, a cell selected leaves it a block
func TestTheModeHasColorsOfItsOwn(t *testing.T) {
	const text = "keys.nested = true\n[cursor]\ncolor = \"#ffb000\"\nselect = { color = \"#bb9af7\" }\n[panes]\nselection = \"#1a1b26 on #f5c2e7\"\n"
	amber, purple, pink := color.RGB{R: 0xff, G: 0xb0}, color.RGB{R: 0xbb, G: 0x9a, B: 0xf7}, color.RGB{R: 0xf5, G: 0xc2, B: 0xe7}
	for _, mode := range []terminal.ColorMode{terminal.ColorModeTrueColor, terminal.ColorMode256, terminal.ColorMode16, terminal.ColorModeNone} {
		d := newFake(80, 25)
		d.depth = mode
		c := newClient(d, io.Discard, set(t, text))
		joins(c, 1)
		n := numbered{cols: 80, rows: 24, lines: 100, held: 100}
		u := n.update(0, 0)
		u.State.Modes = core.ModeCursorVisible
		c.handle(arrives(u))
		c.draw()
		if d.cursor.Color != amber {
			t.Errorf("colors %d: before the mode the cursor is %v", mode, d.cursor.Color)
		}
		pressed(t, c, "ctrl_shift_space V")
		frame, _ := d.last()
		at := frame[d.cursor.Y*80+1]
		styled := at.Bg == pink && at.Attrs&terminal.AttrReverse == 0
		if colored := mode == terminal.ColorModeTrueColor; d.cursor.Color != purple || styled != colored || (at.Attrs&terminal.AttrReverse != 0) == colored || (d.cursor.Shape == underline) == colored {
			t.Errorf("colors %d: in the mode the cursor is %+v, a cell selected %+v", mode, d.cursor, at)
		}
		if pressed(t, c, "?"); c.typing == nil || d.cursor.Color != amber {
			t.Errorf("colors %d: over a text typed the cursor is %v", mode, d.cursor.Color)
		}
	}
	p := newPointed(t, "keys.nested = true\n[cursor]\nselect = { color = \"#bb9af7\" }\n", false, 1) // nested, with no color but that
	for _, of := range []struct {
		key     string
		colored bool
	}{{"ctrl_shift_space", true}, {"q", false}} {
		p.event(stroke(t, of.key))
		if p.draw(); p.term.cursor.Colored != of.colored || of.colored && p.term.cursor.Color != purple {
			t.Errorf("behind %s the cursor is %+v", of.key, p.term.cursor)
		}
	}
}

// Where a text is typed to alterm, on the strip for a search or a name and in the keys window, the cursor is a block that
// blinks, in the color the settings have for that or else a block's, and no shape of a block's; and once that is left it is
// the program's again, as it asked for it
func TestATextTypedToAltermHasACursorOfItsOwn(t *testing.T) {
	const text = "keys.nested = true\n[keys.alterm]\nkeys = \"f1\"\n[keys.tab]\nname = \"f2\"\n[cursor]\nblock = { color = \"#9ece6a\", as = \"underline\" }\nbar = { color = \"#7dcfff\" }\n"
	green, blue, orange := color.RGB{R: 0x9e, G: 0xce, B: 0x6a}, color.RGB{R: 0x7d, G: 0xcf, B: 0xff}, color.RGB{R: 0xff, G: 0x9e, B: 0x64}
	for set, want := range map[string]color.RGB{"": green, "typing = { color = \"#ff9e64\" }\n": orange} {
		for _, window := range []bool{true, false} {
			for _, keys := range [][2]string{{"ctrl_shift_space ? a", "escape escape"}, {"f2 a", "escape"}, {"f1 a", "escape escape"}} {
				synctest.Test(t, func(t *testing.T) {
					p := newPointed(t, text+set, window, 1)
					p.asks(1, bar, true)
					is := func(what string, shape terminal.CursorShape, of color.RGB) {
						t.Helper()
						if at := p.term.cursor; at.Shape != shape || !at.Colored || at.Color != of || !at.Visible {
							t.Errorf("%q, in a window %v, %s: the cursor is %+v, want the shape %d in %v", set, window, what, at, shape, of)
						}
					}
					is("a program's", bar, blue)
					pressed(t, p.client, keys[0])
					if window { // which alterm blinks itself
						is("behind "+keys[0], block, want)
						if at, _ := p.halves(1100 * time.Millisecond); len(at) != 2 || at[0] != 530*time.Millisecond {
							t.Errorf("behind %s it is shown or hidden at %v", keys[0], at)
						}
					} else {
						is("behind "+keys[0], blockBlinks, want)
					}
					pressed(t, p.client, keys[1])
					is("behind "+keys[1], bar, blue)
				})
			}
		}
	}
}

// halves runs a client for a time as its loop does for the cursor alone, and returns when the cursor
// was shown or hidden, from the first frame on, and how often that woke it
func (p *pointed) halves(d time.Duration) (at []time.Duration, woke int) {
	began, end := time.Now(), time.After(d)
	p.owed = true
	p.draw()
	for was := p.term.cursor.Visible; ; {
		select {
		case <-end:
			return at, woke
		case <-p.caret.due.C:
			woke++
			p.flip()
			if drawn := p.owed; drawn != !p.caret.found.IsZero() {
				panic("a frame is drawn for a cursor alone, or none for its marks")
			}
			p.draw()
			if is := p.term.cursor.Visible; is != was {
				at, was = append(at, time.Since(began)), is
			}
		}
	}
}

// In a window a cursor that blinks is shown for a half and hidden for one, from its last move on, and
// rests shown after that, when nothing wakes the client; so it is with nothing set as a terminal's
// host has one blink. A steady one and a hidden one wake nothing, nor does any nested.
func TestACursorBlinksAsTheSettingsHaveIt(t *testing.T) {
	const ms = time.Millisecond
	for _, c := range []struct {
		text   string
		asked  terminal.CursorShape
		window bool
		half   time.Duration // 0 for none
		most   int           // how often it changes in a minute
	}{
		{"", barBlinks, true, 530 * ms, 28}, {"", bar, true, 0, 0}, {"", terminal.CursorDefault, true, 0, 0}, {"", barBlinks, false, 0, 0},
		{"blink = \"always\"", bar, true, 530 * ms, 28}, {"blink = \"always\"", terminal.CursorDefault, true, 530 * ms, 28}, {"blink = \"never\"", barBlinks, true, 0, 0},
		{"blink_time = 250\nblink_rest = 3", blockBlinks, true, 250 * ms, 12}, {"blink_time = 1000\nblink_rest = 0", blockBlinks, true, 1000 * ms, 59},
		{"blink = \"always\"\nblink_time = 100", bar, false, 0, 0}, {"color = \"#ffb000\"", underlineBlinks, true, 530 * ms, 28},
	} {
		synctest.Test(t, func(t *testing.T) {
			p, q := newPointed(t, "[cursor]\n"+c.text+"\n", c.window, 3), newPointed(t, "", c.window, 3)
			p.asks(1, c.asked, true)
			q.asks(1, c.asked, true)
			bare := q.view.Cells
			at, woke := p.halves(time.Minute - ms)
			if len(at) != c.most || woke != c.most || !p.term.cursor.Visible && c.most%2 == 0 {
				t.Fatalf("%q: in a minute the cursor is shown or hidden %d times, woken %d, and shown last %v; want %d", c.text, len(at), woke, p.term.cursor.Visible, c.most)
			}
			for i, d := range at {
				if d != time.Duration(i+1)*c.half {
					t.Fatalf("%q: it is shown or hidden at %v, want every %v", c.text, at, c.half)
				}
			}
			if c.most == 0 {
				return
			}
			p.halves(c.half + ms) // and hidden or not, a move shows it for a whole half
			p.at[1].State.CursorX ^= 1
			p.handle(arrives(p.at[1]))
			if at, _ := p.halves(c.half + ms); len(at) != 1 || at[0] != c.half {
				t.Fatalf("%q: moved, it is hidden at %v, want %v", c.text, at, c.half)
			}
			if p.term.cursor.Visible || !slices.Equal(p.view.Cells, bare) {
				t.Fatalf("%q: hidden, its cells are not as without a cursor", c.text)
			}
			p.asks(1, c.asked, false)
			if at, woke := p.halves(time.Minute); len(at)+woke > 0 {
				t.Fatalf("%q: hidden by its program the cursor wakes the client %d times", c.text, woke)
			}
		})
	}
}

// A frame drawn as the marks' time runs out has the client wake for the end of them, though that is past by then:
// with no wake they would stay, and the cursor steady, until something else is drawn
func TestTheMarksEndThoughAFrameTookTheRestOfTheirTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newPointed(t, "[cursor]\nblink = \"always\"\n[keys.alterm]\ncursor_find = \"f9\"\n", true, 3)
		p.asks(1, bar, true)
		p.event(stroke(t, "f9"))
		p.draw()
		time.Sleep(p.cfg.Cursor.Find.Time)
		if p.blink(p.caret.at); !p.caret.waits {
			t.Fatal("the client waits for nothing")
		}
		<-p.caret.due.C
		p.flip()
		if p.draw(); p.frame.Finds || !p.caret.waits {
			t.Errorf("the marks are there: %v, and the cursor blinks on: %v", p.frame.Finds, p.caret.waits)
		}
	})
}

// taken is what a client does with events of its terminal, each at its time: "ctrl", "x" and the like
// go down, "-ctrl" comes up, "=ctrl" repeats, "~ctrl" is lost, and "@120" is 120 ms from the first
func taken(t *testing.T, c *client, spelled string, after func()) {
	t.Helper()
	keys := map[string]terminal.Event{"ctrl": {Key: terminal.KeyLeftCtrl, Modifiers: terminal.ModCtrl}, "right": {Key: terminal.KeyRightCtrl, Modifiers: terminal.ModCtrl},
		"alt": {Key: terminal.KeyLeftAlt, Modifiers: terminal.ModAlt}, "shift": {Key: terminal.KeyLeftShift, Modifiers: terminal.ModShift}, "caps": {Key: terminal.KeyLeftCtrl, Modifiers: terminal.ModCtrl | terminal.ModCapsLock},
		"shifted": {Key: terminal.KeyLeftCtrl, Modifiers: terminal.ModCtrl | terminal.ModShift}, "x": {Key: terminal.KeyRune, Rune: 'x', Text: "x"}, "ctrl_c": {Key: terminal.KeyRune, Rune: 'c', Modifiers: terminal.ModCtrl},
		"page": {Key: terminal.KeyPageUp, Modifiers: terminal.ModShift}}
	others := map[string]terminal.Event{"move": pointer(1, 1, terminal.MouseBtnNone, terminal.MouseActionMove, terminal.ModCtrl), "click": pointer(1, 1, terminal.MouseBtnLeft, terminal.MouseActionPress, terminal.ModCtrl),
		"wheel": pointer(1, 1, terminal.MouseBtnWheelUp, terminal.MouseActionPress, terminal.ModCtrl), "paste": {Type: terminal.EventPaste, Text: "p"}, "blur": {Type: terminal.EventFocus}, "focus": {Type: terminal.EventFocus, Focused: true}}
	began := time.Now()
	for _, k := range strings.Fields(spelled) {
		if at, ok := strings.CutPrefix(k, "@"); ok {
			ms, _ := time.ParseDuration(at + "ms")
			time.Sleep(time.Until(began.Add(ms)))
			continue
		}
		ev, ok := others[k]
		if !ok {
			ev = keys[strings.TrimLeft(k, "-=~")]
			ev.Type, ev.Report = terminal.EventKey, terminal.KeyReportFull
			switch k[0] {
			case '-', '~':
				ev.Action, ev.Lost = terminal.KeyRelease, k[0] == '~'
			case '=':
				ev.Action = terminal.KeyRepeat
			}
		}
		if err := c.event(ev); err != nil {
			t.Fatal(err)
		}
		after()
	}
}

// A modifier tapped twice within the settings' time is a key as it comes up, the left or the right one,
// and none where the second is past that, where another key or button was down since or a modifier with
// it, where the focus was gone, and held, however it repeats. The program's own keys are none the less its.
func TestAModifierTappedTwiceIsAKey(t *testing.T) {
	for _, c := range []struct {
		what, keys string
		found      int
	}{
		{"twice within the time", "ctrl @60 -ctrl @200 ctrl @260 -ctrl", 1},
		{"twice, up as the time is", "ctrl @60 -ctrl @200 ctrl @400 -ctrl", 1},
		{"twice, up past it", "ctrl @60 -ctrl @200 ctrl @401 -ctrl", 0},
		{"twice outside it, and a third within it of the second", "ctrl @60 -ctrl @380 ctrl @450 -ctrl @600 ctrl @650 -ctrl", 1},
		{"once", "ctrl @60 -ctrl", 0},
		{"three times", "ctrl -ctrl @90 ctrl -ctrl @180 ctrl -ctrl", 1},
		{"four times", "ctrl -ctrl @90 ctrl -ctrl @180 ctrl -ctrl @270 ctrl -ctrl", 2},
		{"once and then another key", "ctrl -ctrl @90 x -x @120 ctrl -ctrl", 0},
		{"with another key each time", "ctrl ctrl_c -ctrl_c -ctrl @90 ctrl ctrl_c -ctrl_c -ctrl", 0},
		{"as a key pressed before comes up", "x @20 ctrl -x -ctrl @90 ctrl -ctrl", 1},
		{"held", "ctrl @3000 -ctrl", 0},
		{"held, and repeated as Windows does", "ctrl @250 =ctrl @300 =ctrl @350 =ctrl -ctrl @380 ctrl @450 -ctrl", 0},
		{"the left and the right", "ctrl -ctrl @90 right -right", 1},
		{"both at once", "ctrl right -right -ctrl", 0},
		{"with Shift between", "ctrl -ctrl shift -shift ctrl -ctrl", 0},
		{"with Shift held", "shift shifted -shifted shifted -shifted -shift", 0},
		{"with Caps Lock on", "caps -caps caps -caps", 1},
		{"the pointer moving", "ctrl move -ctrl move @90 ctrl move -ctrl", 1},
		{"with a click", "ctrl click -ctrl @90 ctrl -ctrl", 0},
		{"with the wheel", "ctrl -ctrl @90 ctrl wheel -ctrl", 0},
		{"a paste between", "ctrl -ctrl paste ctrl -ctrl", 0},
		{"the focus gone", "ctrl ~ctrl blur @90 focus ctrl -ctrl", 0},
		{"its release lost", "ctrl ~ctrl @90 ctrl -ctrl", 0},
		{"another modifier", "alt -alt @90 alt -alt", 0},
	} {
		for seed, flags := range []uint32{0, 1, keyReleases | 1, keyReleases | 1<<3} {
			synctest.Test(t, func(t *testing.T) {
				p := newPointed(t, "keys.tap_time = 400\nkeys.nested = true\n[keys.alterm]\ncursor_find = \"ctrl_ctrl\"\n", seed%2 == 0, 1)
				p.at[1].State.Keys = uint8(flags)
				p.handle(arrives(p.at[1]))
				p.term.PollEvent() // the first answer
				found := 0
				taken(t, p.client, c.keys, func() {
					if !p.caret.found.IsZero() {
						found++
						p.caret.found = time.Time{}
					}
				})
				if found != c.found {
					t.Errorf("Ctrl %s: found %d times, want %d", c.what, found, c.found)
				}
			})
		}
	}
}

// The releases that a tap is told by are asked for while such a key is bound, and where it counts, and
// make nothing else of a key: a program that asks for none is sent none, and has a key held down as more
// presses, as the client's own commands do; one that asks has all of both taps, and the client's keys
// kept from it as ever
func TestTheReleasesOfTapsAreNobodyElses(t *testing.T) {
	const full, releases = "Presses|Full Console|Protocol|Host", "Releases|Full Console|Protocol|Host"
	last := func(p *pointed) string { return p.term.reports[len(p.term.reports)-1] }
	bound := "[keys.alterm]\ncursor_find = \"ctrl_ctrl\"\n"
	for text, want := range map[string]string{"": full, bound: full, "keys.nested = true\n" + bound: releases, "[keys.alterm]\ncursor_find = \"prefix alt_alt\"\n": releases,
		"[keys.select]\nleave = \"shift_shift\"\n": releases, "keys.prefix = \"ctrl_ctrl\"\n": releases} {
		if p := newPointed(t, text, false, 1); last(p) != want {
			t.Errorf("nested, %q has the terminal asked for %s, want %s", text, last(p), want)
		}
	}
	if p := newPointed(t, "keys.nested_form = \"legacy\"\n[keys.alterm]\ncursor_find = \"prefix alt_alt\"\n", false, 1); len(p.term.reports) > 0 {
		t.Errorf("in the legacy form the terminal is asked for %q", p.term.reports)
	}
	synctest.Test(t, func(t *testing.T) {
		p := newPointed(t, bound, true, 1)
		if last(p) != releases {
			t.Fatalf("the window is asked for %s", last(p))
		}
		sent := func(flags uint8) (says string) {
			p.at[1].State.Keys, p.at[1].State.Lines, p.at[1].State.History = flags, 100, 100
			p.handle(arrives(p.at[1]))
			p.reported(terminal.Event{Report: terminal.KeyReportReleases | terminal.KeyReportFull, Source: terminal.KeySourceHost})
			said(p.client)
			back := p.focus.screen.Back
			taken(t, p.client, "ctrl -ctrl ctrl -ctrl x =x =x -x page =page =page -page", func() {})
			for _, m := range said(p.client) {
				if in, ok := m.(*wire.Input); ok {
					says += map[terminal.KeyAction]string{terminal.KeyRelease: "-", terminal.KeyRepeat: "="}[in.Event.Action] + map[terminal.Key]string{terminal.KeyLeftCtrl: "ctrl ", terminal.KeyRune: "x "}[in.Event.Key]
				}
			}
			says += fmt.Sprintf("back %d pages", (p.focus.screen.Back-back)/p.page(p.focus))
			p.scroll(p.focus, -p.focus.screen.Back)
			if p.caret.found.IsZero() {
				t.Errorf("with the program's flags %d the cursor is not found", flags)
			}
			p.caret.found = time.Time{}
			return says
		}
		const plain, whole = "ctrl ctrl x x x back 3 pages", "ctrl -ctrl ctrl -ctrl x =x =x -x back 1 pages"
		for _, of := range []struct {
			flags uint8
			want  string
		}{{0, plain}, {1, plain}, {keyReleases | 1, whole}, {0, plain}} {
			if got := sent(of.flags); got != of.want {
				t.Errorf("with the program's flags %d it is sent %q, want %q", of.flags, got, of.want)
			}
		}
	})
}

// The key a modifier tapped twice is counts wherever one may be bound: as the prefix, behind it, over the
// list, in the mode and over a text typed; and by the time of its taps, though the server answers what was
// asked before them late
func TestAModifierTappedTwiceCountsWhereverItIsBound(t *testing.T) {
	const once = "ctrl -ctrl @90 ctrl -ctrl"
	none := func() {}
	synctest.Test(t, func(t *testing.T) {
		p := play(set(t, "[keys.alterm]\nlist = [\"prefix s\", \"prefix alt_alt\"]\ncursor_find = \"prefix ctrl_ctrl\"\n[keys.text]\nleave = \"alt_alt\"\n[keys.select]\nleave = \"ctrl_ctrl\"\n"), true)
		p.serve()
		alone := func() { taken(t, p.client, once, none) }
		if alone(); !p.caret.found.IsZero() {
			t.Error("a binding needs no prefix")
		}
		p.event(stroke(t, "ctrl_b"))
		if alone(); p.caret.found.IsZero() || p.leading {
			t.Error("behind the prefix it is no key")
		}
		p.event(stroke(t, "ctrl_b"))
		if taken(t, p.client, "alt -alt alt -alt", none); p.list == nil {
			t.Error("the list is not shown")
		}
		if taken(t, p.client, "alt -alt alt -alt", none); p.list != nil {
			t.Error("the list is not left")
		}
		p.event(stroke(t, "ctrl_shift_space"))
		if alone(); p.focus.mode != nil {
			t.Error("the mode is not left")
		}
		p.event(stroke(t, "ctrl_shift_f"))
		if taken(t, p.client, "alt -alt x alt -alt alt -alt", none); p.typing != nil {
			t.Error("a text typed is not left")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		p := play(set(t, "keys.prefix = \"ctrl_ctrl\"\n[keys.alterm]\ncursor_find = \"alt_alt\"\n"), true)
		p.serve()
		if taken(t, p.client, once, none); !p.leading {
			t.Error("the prefix does not lead")
		}
		p.event(stroke(t, "escape"))
		if p.draw(); p.leading {
			t.Error("a key behind the prefix does not drop it")
		}
		p.event(stroke(t, "ctrl_shift_t")) // and until the server has shown the tab
		if taken(t, p.client, "alt -alt @300 alt -alt", none); len(p.queue) == 0 || !p.caret.found.IsZero() {
			t.Error("the taps do not wait")
		}
		if p.serve(); p.caret.found.IsZero() {
			t.Error("taps that waited are none")
		}
		p.caret.found = time.Time{}
		p.event(stroke(t, "ctrl_shift_t"))
		taken(t, p.client, "alt -alt @900 alt -alt", none)
		if p.serve(); !p.caret.found.IsZero() {
			t.Error("taps too long apart that waited are taken at once, as though they were none")
		}
	})
}

// The line of the pane with the focus says what the settings have of it: its program and where that is, by
// ~ for the user's own directory and with another machine's name, as either comes to be another and as the
// focus moves, and nothing of a pane alone
func TestALineSaysWhatItsPaneIs(t *testing.T) {
	t.Setenv("HOME", "/home/u")
	t.Setenv("USERPROFILE", "/home/u")
	p := newPointed(t, "[panes]\nlabel = [\"program\", \"dir\"]\n", false, 1)
	for _, c := range []struct {
		focus           uint32
		prog, dir, host string
		want            string
	}{{2, "vim", "/home/u/src", "", " vim ~/src "}, {2, "sh", "/home/u", "", " sh ~ "}, {3, "sh", "/home/user", "", " sh /home/user "}, {4, "sh", "/a\x1b\u009b", "far", " sh far:/a?? "}} {
		tree := ofFour(p.numbers, c.focus, false)
		of := &tree.Panes[slices.IndexFunc(tree.Panes, func(p wire.Pane) bool { return p.ID == c.focus })]
		of.Program, of.Dir, of.Host = c.prog, c.dir, c.host
		p.handle(arrives(tree))
		p.draw()
		if rows := texts(p.view.Cells, p.term.w); p.frame.Label != c.want || !strings.Contains(strings.Join(rows, "\n"), c.want[:min(len(c.want), p.focus.pane.Place.W-2)]) {
			t.Errorf("%+v: the line says %q, want %q, on\n%s", c, p.frame.Label, c.want, strings.Join(rows, "\n"))
		}
	}
	if p.handle(arrives(ofFour(p.numbers, 4, true))); p.frame.Label != "" {
		t.Errorf("of a pane alone it says %q", p.frame.Label)
	}
}

// The lines at the pane with the focus are of the settings' kind in a window, whose own wedge is on them, and
// nested of the kind they have for that, with a stem
func TestTheLinesHaveAKindInAWindowAndNested(t *testing.T) {
	for text, want := range map[string][2]string{
		"":                             {"│", "│"},
		`focused = { kind = "heavy" }`: {"┃", "┃"},
		"focused = { kind = \"heavy\", nested = \"double\" }\nmark = \"wedge\"": {"┃\U000f0006", "║╢"},
		"focused = { nested = \"double\" }\nmark = \"tee\"":                     {"│┤", "║╣"},
	} {
		for i, window := range []bool{true, false} {
			p := newPointed(t, "[panes]\n"+text+"\n", window, 1) // the first pane has the focus, and one line at its right
			at := p.focus.pane.Place
			shown := ""
			for y := range at.H {
				shown += string(p.view.Cells[(at.Y+y)*p.term.w+at.X+at.W].Rune)
			}
			for _, r := range want[i] {
				if !strings.ContainsRune(shown, r) {
					t.Errorf("%q, in a window %v: the line is %q, with no %c", text, window, shown, r)
				}
			}
		}
	}
}
