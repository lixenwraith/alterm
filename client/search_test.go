package client

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// stripOf is what the strip of the last frame shows, its blanks at the end cut, and the
// terminal's cursor on it, -1 where that is elsewhere
func stripOf(f *fake) (text string, cursor int) {
	frame, _ := f.last()
	if cursor = -1; f.placed.Visible && f.placed.Y == f.h-1 {
		cursor = f.placed.X
	}
	return texts(frame[len(frame)-f.w:], f.w)[0], cursor
}

// A search's text is typed on the strip, the terminal's cursor behind it, in whichever form a
// terminal reports a key; a paste adds its first line, and neither goes past what a Search
// takes. The keys bound to erase, leave and take it do that, and no other key does anything.
func TestASearchsTextIsTypedOnTheStrip(t *testing.T) {
	cfg := unthemed()
	cfg.Keys[config.OverText][config.CommandTextErase] = []config.Chord{{Key: terminal.KeyBackspace}, {Key: terminal.KeyRune, Rune: 'h', Mods: terminal.ModCtrl}}
	c, d := windowed(cfg, 0)
	typed := func(what, want string) {
		t.Helper()
		if ms := served(c); len(ms) > 0 {
			t.Errorf("%s: the server is sent %v", what, ms)
		}
		text, cursor := stripOf(d.fake)
		if want = " " + want; !strings.HasPrefix(text, want+"  ") || cursor != len([]rune(want)) || !strings.HasSuffix(want, ": "+c.typing.text) {
			t.Errorf("%s: the strip shows %q, the cursor at %d, of the text %q; want %q before it", what, text, cursor, c.typing.text, want)
		}
	}
	pressed(t, c, "ctrl_shift_f")
	typed("begun", "search older lines: ")
	pressed(t, c, "e r r O")
	typed("typed", "search older lines: errO")
	pressed(t, c, "ctrl_x f5 up alt_x")
	c.event(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x', Report: terminal.KeyReportFull})
	c.event(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'x', Modifiers: terminal.ModAlt})
	typed("keys that type nothing", "search older lines: errO")
	c.event(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'ё'})
	c.event(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyKP7, Text: "7", Report: terminal.KeyReportFull})
	typed("a key as a legacy terminal has it, and the keypad's", "search older lines: errOё7")
	pressed(t, c, "backspace ctrl_h backspace")
	typed("erased", "search older lines: err")
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "or\x1b: \xffno\r\nsuch file"})
	typed("a paste", "search older lines: error: no")
	pressed(t, c, "ctrl_b /")
	typed("another begun", "search newer lines: ")
	d.boards[terminal.SelectionClipboard] = strings.Repeat("ab ", 400)
	pressed(t, c, "ctrl_shift_v")
	for len(d.events) > 0 {
		c.event(<-d.events)
	}
	if served(c); len(c.typing.text) != wire.MaxText {
		t.Errorf("a paste of 1200 bytes makes a text of %d, want %d", len(c.typing.text), wire.MaxText)
	}
	if pressed(t, c, "z é"); len(c.typing.text) != wire.MaxText {
		t.Errorf("a key types past that, to %d", len(c.typing.text))
	}
	if text, cursor := stripOf(d.fake); !strings.HasPrefix(text, " search newer lines: ") || !strings.HasSuffix(text[:cursor], c.typing.text[wire.MaxText-9:]) || text[cursor] != ' ' {
		t.Errorf("of a long text the strip shows %q, the cursor at %d; want its end before that", text, cursor)
	}
	if pressed(t, c, "escape"); c.focus.mode != nil {
		t.Error("a search that entered the mode, its text left, leaves the mode on")
	}
	pressed(t, c, "ctrl_b [ ? x")
	if pressed(t, c, "escape"); c.focus.mode == nil || c.typing != nil {
		t.Error("a text left that was typed in the mode leaves that too, or is typed still")
	}
}

// A search asks the server for its text from the cursor, or where it entered the mode from
// the end of what the view shows, back from its last cell or forth from its first; next and
// prev go on from the cursor, the way the search went and the other, and a text taken empty
// is the last again. One not answered is ended as the mode is.
func TestASearchAsksFromWhereItIsBegun(t *testing.T) {
	c, _ := windowed(unthemed(), 0)
	asked := func(keys string, want ...*wire.Search) {
		t.Helper()
		var got []*wire.Search
		for _, m := range pressed(t, c, keys) {
			if m, ok := m.(*wire.Search); ok {
				m.N = 0
				got = append(got, m)
			}
		}
		for _, w := range want {
			if w.Session = 1; w.Text != "" {
				w.Lines = 100
			}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the server is asked %+v, want %+v", keys, got, want)
		}
	}
	ends := &wire.Search{}
	c.focus.screen.State.CursorY, c.focus.screen.State.CursorX = 20, 7
	asked("ctrl_shift_f enter")
	if text, _ := stripOf(c.term.(*desk).fake); !strings.HasPrefix(text, " "+noSearch) {
		t.Errorf("with no text yet the strip says %q", text)
	}
	asked("q ctrl_shift_f a enter", &wire.Search{Back: true, From: wire.Spot{Row: 23, X: 80}, Text: "a"})
	asked("q", ends)
	asked("ctrl_b / a b enter", &wire.Search{From: wire.Spot{X: -1}, Text: "ab"})
	asked("escape", ends)
	asked("n", &wire.Search{From: wire.Spot{Row: 20, X: 7}, Text: "ab"})
	asked("escape N", ends, &wire.Search{Back: true, From: wire.Spot{Row: 20, X: 7}, Text: "ab"})
	asked("escape k k ? enter", ends, &wire.Search{Back: true, From: wire.Spot{Row: 18, X: 7}, Text: "ab"})
	asked("escape n", ends, &wire.Search{Back: true, From: wire.Spot{Row: 18, X: 7}, Text: "ab"})
	asked("escape / c enter", ends, &wire.Search{From: wire.Spot{Row: 18, X: 7}, Text: "c"})
	asked("escape f3 escape shift_f3", ends, &wire.Search{From: wire.Spot{Row: 18, X: 7}, Text: "c"}, ends, &wire.Search{Back: true, From: wire.Spot{Row: 18, X: 7}, Text: "c"})
}

// glyph is a rune of a session's text and the cells it lies in, a line feed in none
type glyph struct {
	r           rune
	first, last view.Spot
}

// glyphs are the lines of s, which holds every one, as one text
func glyphs(s *view.Screen) []glyph {
	line, end := s.Lines()
	all := make([]glyph, 0, int(end-line)*int(s.State.Cols+1))
	for ; line < end; line++ {
		cells, wraps, _ := s.Row(line)
		for len(cells) > 0 && cells[len(cells)-1].Rune == 0 {
			cells = cells[:len(cells)-1]
		}
		for x, c := range cells {
			first, last := view.Spot{Line: line, X: x}, view.Spot{Line: line, X: x}
			if c.Attrs&terminal.AttrWide != 0 {
				last.X++
			}
			if c.Attrs&terminal.AttrSpacer == 0 {
				all = append(all, glyph{max(c.Rune, ' '), first, last})
			}
		}
		if !wraps {
			all = append(all, glyph{r: '\n'})
		}
	}
	return all
}

func before(a, b view.Spot) bool { return a.Line < b.Line || a.Line == b.Line && a.X < b.X }

// scan is the match nearest the cell from of all places text lies in all
func scan(all []glyph, text string, from view.Spot, back bool) (found view.Selection, ok bool) {
	want := []rune(text)
	for i := 0; i+len(want) <= len(all); i++ {
		n := 0
		for n < len(want) && all[i+n].r == want[n] {
			n++
		}
		switch at := all[i].first; {
		case n < len(want):
		case back && before(at, from):
			found, ok = view.Selection{Start: at, End: all[i+n-1].last}, true
		case !back && before(from, at):
			return view.Selection{Start: at, End: all[i+n-1].last}, true
		}
	}
	return found, ok
}

// piece is some of a line of all, or a text that is in none
func piece(r *rand.Rand, all []glyph) string {
	text := ""
	for i, n := r.IntN(len(all)), 1+r.IntN(9); i < len(all) && len(text) < n && all[i].r != '\n'; i++ {
		text += string(all[i].r)
	}
	if text == "" || r.IntN(8) == 0 {
		text += "z"
	}
	return text
}

// Every search, of a text typed or the next or the one before, shows the match a plain scan
// of the lines finds as the server takes it, whatever comes meanwhile and in whichever order:
// its cells lit, the mode's cursor on the first, and the view moved only to show it. With
// none the strip says so and nothing moves; on a new width it is asked for again.
func TestASearchShowsWhatAPlainScanFinds(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		found, none, again := 0, 0, 0
		for seed := range uint64(120) {
			r := rand.New(rand.NewPCG(seed, 8))
			cfg := eitherStrip(seed)
			cfg.Keys[config.AfterPrefix][config.CommandSearchBack], cfg.Keys[config.AfterPrefix][config.CommandKeys] = []config.Chord{{Key: terminal.KeyRune, Rune: '?'}}, nil
			cols, high := 3+r.IntN(20), 1+r.IntN(9)+int(cfg.Strip.Row)
			k := lettered(r, cols, high)
			d := drive(t, cfg, k, r.IntN(int(k.State().History)+1))
			c, s := d.client, d.client.focus
			var want view.Selection
			var is bool
			var from view.Spot
			var at uint64 // how the session counted its lines as the server took the search
			d.seeks = func(m *wire.Search) {
				switch st := k.State(); {
				case m.Text == "":
				case m.Lines>>32 != st.Lines>>32:
					again++
				default:
					at, from = st.Lines, view.Spot{Line: int64(m.Lines) + int64(m.From.Row), X: m.From.X}
					want, is = scan(glyphs(d.whole(st)), m.Text, from, m.Back)
				}
			}
			words := glyphs(d.whole(s.screen.State))
			text, typed := "", false
			for step := range 10 {
				first, rows, sel, back := c.first(s), int64(c.height(s)), c.focus.sel, r.IntN(2) == 0
				starts := view.Spot{Line: first, X: -1}
				if back {
					starts = view.Spot{Line: first + rows - 1, X: int(s.screen.State.Cols)}
				}
				if c.focus.mode != nil {
					starts = c.cursor(s)
				}
				if rows = min(rows, int64(d.term.h-1)); c.over(s) { // in the mode the last is the strip's, or the first
					first++
				}
				sized := r.IntN(6) == 0
				if sized {
					d.sizes = append(d.sizes, [2]int{3 + r.IntN(20), high})
					if r.IntN(2) == 0 { // and the server has taken it as the search comes
						d.term.w, d.sizes = d.sizes[0][0], nil
						d.draw(c.event(terminal.Event{Type: terminal.EventResize, Width: d.term.w, Height: d.term.h}))
					}
				}
				if text != "" && c.focus.mode != nil && r.IntN(4) > 0 {
					key := "n"
					if back != typed {
						key = "N"
					}
					d.draw(c.event(stroke(t, key)))
				} else {
					text, typed = piece(r, words), back
					keys := []string{"ctrl_b", "/"}
					if back {
						keys[1] = "?"
					}
					if c.focus.mode != nil {
						keys = keys[1:]
					} else if r.IntN(3) == 0 { // having begun to type one the other way
						keys = append([]string{"ctrl_b", map[bool]string{true: "/", false: "?"}[back]}, keys...)
					}
					for _, key := range keys {
						d.draw(c.event(stroke(t, key)))
					}
					d.draw(c.event(terminal.Event{Type: terminal.EventPaste, Text: text}))
					d.draw(c.event(stroke(t, "enter")))
				}
				cursor := c.cursor(s)
				for range r.IntN(3) * r.IntN(2) {
					d.writes = append(d.writes, "\r\n"+piece(r, words))
				}
				d.settle(r)
				oldest, _ := s.screen.Lines()
				name := fmt.Sprintf("seed %d, step %d: %q from %+v, back %v, on a new width %v", seed, step, text, starts, back, sized)
				switch {
				case c.focus.mode.out != 0 || !sized && from != starts:
					t.Fatalf("%s: asked for from %+v, answered %v", name, from, c.focus.mode.out == 0)
				case at>>32 != k.State().Lines>>32: // answered before that came
					if c.focus.sel != nil {
						t.Fatalf("%s: %+v stays selected", name, c.focus.sel)
					}
				case is && want.Start.Line < oldest: // history let go of it, as it was shown or before
					if c.focus.sel != nil && c.focus.sel != sel && c.focus.sel.cells != want {
						t.Fatalf("%s: selected %+v, want %+v or nothing", name, c.focus.sel, want)
					}
				case is:
					found++
					if c.focus.sel == nil || !c.focus.sel.found || c.focus.sel.cells != want || c.cursor(s) != want.Start || c.message != "" {
						t.Fatalf("%s: selected %+v, the cursor on %+v, the strip says %q; want %+v", name, c.focus.sel, c.cursor(s), c.message, want)
					}
					if at := c.first(s); !sized && want.Start.Line >= first && want.End.Line < first+rows && (at < first || at > max(first, oldest)) {
						t.Fatalf("%s: found at %+v, shown from line %d, the view goes to line %d", name, want, first, at)
					}
					if at := c.first(s); want.End.Line-want.Start.Line < rows && (want.Start.Line < at || want.End.Line >= at+rows) {
						t.Fatalf("%s: found at %+v, which %d rows from line %d do not show", name, want, rows, at)
					}
					frame, _ := d.term.last()
					if cfg.Strip.Top {
						frame = append(frame[d.term.w:len(frame):len(frame)], frame[:d.term.w]...)
					}
					for i, cell := range frame[:len(frame)-d.term.w] {
						p := view.Spot{Line: c.first(s) + int64(i/d.term.w), X: i % d.term.w}
						if lit := !before(p, want.Start) && !before(want.End, p); lit != (cell.Attrs&terminal.AttrReverse != 0) {
							t.Fatalf("%s: found at %+v, the cell %+v is lit %v", name, want, p, !lit)
						}
						if y := int(p.Line - s.screen.Top()); p.X == 0 && p.Line >= want.Start.Line && p.Line <= want.End.Line {
							if got, row := texts(frame[i:i+d.term.w], d.term.w)[0], texts(d.rows(y, 1), d.term.w)[0]; got != row {
								t.Fatalf("%s: found at %+v, line %d is shown as %q, want %q", name, want, p.Line, got, row)
							}
						}
					}
				default:
					none++
					if c.message != "no "+text+reaches[back] || !sized && (c.focus.sel != sel || c.cursor(s) != cursor) {
						t.Fatalf("%s: there is none, the strip says %q, %+v is selected, was %+v, the cursor goes from %+v to %+v", name, c.message, c.focus.sel, sel, cursor, c.cursor(s))
					}
				}
				if r.IntN(8) == 0 {
					d.keys(r, "q")
				} else if r.IntN(3) == 0 {
					d.keys(r, []string{"escape", "g", "G", "ctrl_u", "w w w"}[r.IntN(5)])
				}
				if c.focus.mode == nil {
					text = ""
				}
			}
		}
		if found < 500 || none < 100 || again < 10 {
			t.Errorf("%d searches found a match, %d none, and %d were asked for again: too few to tell", found, none, again)
		}
	})
}

// An answer counts for the search asked last alone, over the session shown. One on a line
// this client was sent none of yet waits for that, one on a line history let go of since is
// none back, and forth is asked for again from the cursor; and one of lines numbered anew is
// asked for again as they come.
func TestASearchsAnswerIsOfTheLinesThereAre(t *testing.T) {
	c, _ := windowed(unthemed(), 0)
	s, n := c.focus, numbered{cols: 80, rows: 24, lines: 100, held: 100}
	answer := func(m *wire.Found) []wire.Message {
		m.Session = 1
		c.handle(arrives(m))
		return served(c)
	}
	at := func(row, first, last int) *wire.Found {
		return &wire.Found{N: c.searches, Found: true, Lines: uint64(n.lines), First: wire.Spot{Row: row, X: first}, Last: wire.Spot{Row: row, X: last}}
	}
	pressed(t, c, "ctrl_shift_f l enter")
	was := c.cursor(s)
	old := at(3, 1, 2)
	old.N--
	for name, m := range map[string]*wire.Found{"an older search's": old, "a newer one's": {N: c.searches + 1}} {
		if answer(m); c.focus.mode.out == 0 || c.focus.sel != nil || c.cursor(s) != was {
			t.Errorf("%s answer is taken for the one asked for", name)
		}
	}
	late := at(24, 0, 1) // one line more than the client has
	if ms := answer(late); c.focus.mode.out == 0 || c.focus.sel != nil || len(ms) > 0 {
		t.Errorf("an answer on a line still to come selects %+v, and the server is told %v", c.focus.sel, ms)
	}
	n.lines, n.held = 101, 101
	c.handle(arrives(n.update(2, 1)))
	if served(c); c.focus.sel == nil || c.focus.sel.cells.Start != (view.Spot{Line: 124}) || c.focus.mode.out != 0 {
		t.Errorf("the line come, %+v is selected, want its first two cells", c.focus.sel)
	}

	if pressed(t, c, "l l k"); c.cursor(s) != (view.Spot{Line: 123, X: 2}) {
		t.Errorf("two cells on and a line up, the cursor is on %+v", c.cursor(s))
	}
	pressed(t, c, "0 j")
	pressed(t, c, "ctrl_shift_f l enter")
	answer(at(23, 1, 2))
	if pressed(t, c, "k"); c.cursor(s) != (view.Spot{Line: 123, X: 1}) {
		t.Errorf("a line up from a match the cursor is on %+v, want its column", c.cursor(s))
	}
	pressed(t, c, "0 j N") // forth, from there
	gone := at(-200, 0, 1)
	want := &wire.Search{Session: 1, N: c.searches + 1, Lines: 101, From: wire.Spot{Row: 23, X: c.cursor(s).X}, Text: "l"}
	if ms := answer(gone); len(ms) != 1 || !reflect.DeepEqual(ms[0], want) || c.focus.mode.out != want.N {
		t.Errorf("forth to a line let go of, the server is told %v, want %v", ms, want)
	}
	pressed(t, c, "n")
	pressed(t, c, "escape n")
	gone = at(-200, 0, 1)
	if ms := answer(gone); len(ms) > 0 || c.message != "no l up to the oldest line" || c.focus.mode.out != 0 {
		t.Errorf("back to a line let go of, the server is told %v and the strip says %q", ms, c.message)
	}

	pressed(t, c, "n")
	anew := at(-3, 0, 1)
	anew.Lines = 1<<32 + 90
	if ms := answer(anew); c.focus.mode.out == 0 || c.focus.sel != nil {
		t.Errorf("an answer of lines numbered anew is taken: %+v is selected, the server told %v", c.focus.sel, ms)
	}
	n = numbered{cols: 80, rows: 24, lines: 1<<32 + 90, held: 90}
	c.handle(arrives(n.update(3, 1<<32+90)))
	ms := served(c)
	if i := slices.IndexFunc(ms, func(m wire.Message) bool { return m.Type() == wire.TypeSearch }); i < 0 ||
		ms[i].(*wire.Search).Lines != uint64(n.lines) || !ms[i].(*wire.Search).Back || c.focus.mode.out != c.searches {
		t.Errorf("the lines numbered anew come, the server is told %v, want the search again", ms)
	}
	if pressed(t, c, "escape q"); c.focus.mode != nil {
		t.Fatal("the mode is on")
	}
	if ms := answer(at(3, 1, 2)); len(ms) > 0 || c.focus.sel != nil || c.focus.mode != nil {
		t.Errorf("an answer as the mode is left selects %+v", c.focus.sel)
	}
}
