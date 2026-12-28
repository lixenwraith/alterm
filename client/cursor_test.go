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

// Whatever of the cursor's the settings set, a frame differs from the one without in the cells of
// the cursors alone, of a wide rune in both, and with none of it set nowhere; it is of those cells
// again as the cursor goes; and the terminal's own is drawn as the settings have it
func TestTheCursorsSettingsChangeItsCellsAlone(t *testing.T) {
	const amber, dull = "#ffb000", "#555555"
	for _, c := range []struct {
		text   string
		own    bool                              // the cells of the terminal's cursor differ in a window
		idle   func(terminal.Cell) terminal.Cell // and those of the others anywhere, nil for not
		shapes map[terminal.CursorShape][2]terminal.CursorShape
	}{
		{"", false, nil, map[terminal.CursorShape][2]terminal.CursorShape{terminal.CursorDefault: {terminal.CursorDefault, block}, bar: {bar, bar}, underlineBlinks: {underlineBlinks, underline}}},
		{`color = "` + amber + `"`, true, nil, map[terminal.CursorShape][2]terminal.CursorShape{bar: {bar, bar}, blockBlinks: {blockBlinks, block}}},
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
			differs := func(what string, own, idle bool) {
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
						if may[i] = true; id > 1 && is[i] != want {
							t.Fatalf("%q, in a window %v, seed %d, %s: cell %d under the cursor of pane %d is %+v, was %+v", c.text, window, seed, what, i, id, is[i], was[i])
						}
					}
				}
				for i := range is {
					if is[i] != was[i] && !may[i] {
						t.Fatalf("%q, in a window %v, seed %d, %s: cell %d of no cursor is %+v, was %+v", c.text, window, seed, what, i, is[i], was[i])
					}
				}
				at1, _ := p.over(1)
				if ink, _ := terminal.CellColors(is[at1]); own && window && ink != (color.RGB{R: 0xff, G: 0xb0}) {
					t.Fatalf("%q, seed %d, %s: the cursor is drawn in %v", c.text, seed, what, ink)
				}
				from, to := p.term.placed.Over(is, p.term.w, p.term.h)
				same := slices.Equal(is[from:to], was[from:to])
				if from < to && same == (own && window) {
					t.Fatalf("%q, in a window %v, seed %d, %s: the cells of the cursor are %+v, were %+v", c.text, window, seed, what, is[from:to], was[from:to])
				}
			}
			for asked, want := range c.shapes {
				p.asks(1, asked, true)
				q.asks(1, asked, true)
				at := want[0]
				if window {
					at = want[1]
				}
				if got := p.term.placed; got.Shape != at || !got.Visible || got.X != q.term.placed.X || got.Y != q.term.placed.Y {
					t.Fatalf("%q, in a window %v: a program's shape %d is the cursor %+v, want the shape %d", c.text, window, asked, got, at)
				}
				differs(fmt.Sprintf("shape %d", asked), c.own && (!strings.HasPrefix(c.text, "bar") || asked >= barBlinks), c.idle != nil)
				p.asks(1, asked, false)
				q.asks(1, asked, false)
				if differs("the cursor hidden", false, c.idle != nil); p.term.placed.Visible {
					t.Fatalf("%q: a cursor its program hides is shown", c.text)
				}
			}
			for id := uint32(2); id < 5; id++ {
				p.asks(id, block, false)
				q.asks(id, block, false)
			}
			if differs("every cursor hidden", false, false); !slices.Equal(p.view.Cells, q.view.Cells) {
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
		`window_unfocused = {}`:                      bar,
		`window_unfocused = { shape = "underline" }`: underline,
		`window_unfocused = { shape = "none" }`:      0,
		`window_unfocused = { color = "#555555" }`:   bar,
		"bar = { as = \"block\" }\nwindow_unfocused = { shape = \"bar\", color = \"#555555\" }": bar,
	} {
		for _, window := range []bool{true, false} {
			p := newPointed(t, "[cursor]\n"+text+"\n", window, 7)
			p.asks(1, bar, true)
			was, frame := p.term.placed, slices.Clone(p.view.Cells)
			p.event(focus(false))
			p.draw()
			got := p.term.placed
			if want := (terminal.Cursor{X: was.X, Y: was.Y, Shape: want, Visible: want != 0}); window && (got.Visible != want.Visible || want.Visible && got != want) || !window && got != was {
				t.Errorf("%q, in a window %v: without the focus the cursor is %+v, want %+v", text, window, got, want)
			}
			if colored := strings.Contains(text, "color") && window; slices.Equal(p.view.Cells, frame) == colored {
				t.Errorf("%q, in a window %v: its cells take a color %v", text, window, !colored)
			}
			p.event(focus(true))
			if p.draw(); p.term.placed != was || !slices.Equal(p.view.Cells, frame) {
				t.Errorf("%q, in a window %v: the focus back, the cursor is %+v, want %+v", text, window, p.term.placed, was)
			}
		}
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
			text := fmt.Sprintf("[cursor]\nblink = %q\nfind = { pane = \"#010203\", lines = \"#040506\", time = %d }\n[chords]\ncursor_find = \"f9\"\n[bindings]\ncursor_find = \"9\"\n",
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
			was, at := slices.Clone(p.view.Cells), p.term.placed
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
			if now := p.term.placed; now.Visible != shown || shown && now.Shape&1 != 0 || len(said(p.client)) > 0 {
				t.Fatalf("seed %d: the cursor is %+v as its marks come", seed, p.term.placed)
			}
			turns, woke := p.halves(most + ms)
			want := 0
			if shown {
				want = int(most / (200 * ms) * 2)
			}
			if len(turns) != want || woke != want+1 {
				t.Fatalf("seed %d: in %v the cursor is shown or hidden at %v, woken %d", seed, most, turns, woke)
			}
			if !slices.Equal(p.view.Cells, was) || p.term.placed != at {
				t.Fatalf("seed %d: past its time the cursor is %+v, was %+v, or a cell is another", seed, p.term.placed, at)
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
		p := play(set(t, "[cursor]\nfind = { pane = \"#010203\", lines = \"#040506\" }\n[chords]\ncursor_find = \"f9\"\n"), true)
		for _, c := range []struct {
			keys string
			x, y int // the cursor's cell, x -1 for none
		}{{"f9", 3, 0}, {"shift_page_up f9", 3, 23}, {"shift_page_up f9", -1, 0}, {"shift_end ctrl_shift_space j l ctrl_b ctrl_f f9", -1, 0}} {
			for _, k := range strings.Fields(c.keys) {
				p.event(stroke(t, k))
				p.serve()
			}
			if p.focus.mode != nil {
				if at := p.term.placed; c.x < 0 {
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
		at := p.term.placed
		if ink, _ := terminal.CellColors(p.view.Cells[at.Y*p.term.w+at.X]); at.Shape != of.want || !at.Visible || ink != (color.RGB{R: 0xff, G: 0xb0}) {
			t.Errorf("after %s the cursor is %+v in %v, want the shape %d", of.keys, at, ink, of.want)
		}
	}
}

// halves runs a client for a time as its loop does for the cursor alone, and returns when the cursor
// was shown or hidden, from the first frame on, and how often that woke it
func (p *pointed) halves(d time.Duration) (at []time.Duration, woke int) {
	began, end := time.Now(), time.After(d)
	p.owed = true
	p.draw()
	for was := p.term.placed.Visible; ; {
		select {
		case <-end:
			return at, woke
		case <-p.caret.due.C:
			woke++
			p.owed = true
			p.draw()
			if is := p.term.placed.Visible; is != was {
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
			if len(at) != c.most || woke != c.most || !p.term.placed.Visible && c.most%2 == 0 {
				t.Fatalf("%q: in a minute the cursor is shown or hidden %d times, woken %d, and shown last %v; want %d", c.text, len(at), woke, p.term.placed.Visible, c.most)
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
			if p.term.placed.Visible || !slices.Equal(p.view.Cells, bare) {
				t.Fatalf("%q: hidden, its cells are not as without a cursor", c.text)
			}
			p.asks(1, c.asked, false)
			if at, woke := p.halves(time.Minute); len(at)+woke > 0 {
				t.Fatalf("%q: hidden by its program the cursor wakes the client %d times", c.text, woke)
			}
		})
	}
}
