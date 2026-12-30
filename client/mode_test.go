package client

import (
	"fmt"
	"io"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// search answers m as the server does, over the core's rows a few at a time
func (d *driven) search(m *wire.Search) {
	if m.Text == "" {
		return
	}
	st := d.core.State()
	top, anew := view.Since(m.Lines, st.Lines)
	f := &wire.Found{Session: m.Session, N: m.N, Lines: st.Lines}
	oldest := top - int64(st.History)
	if st.Modes&core.ModeAltScreen != 0 {
		oldest = top
	}
	for q := view.NewSearch(m.Text, view.Spot{Line: int64(m.From.Row), X: m.From.X}, m.Back); anew == 0; {
		first, n := q.Next(oldest, top+int64(st.Rows), 7)
		if n == 0 {
			break
		}
		if sel, ok := q.Read(d.rows(int(first-top), n), int(st.Cols), first, d.core.Wraps(nil, int(first-top), n), nil); ok {
			f.Found = true
			f.First, f.Last = wire.Spot{Row: int(sel.Start.Line - top), X: sel.Start.X}, wire.Spot{Row: int(sel.End.Line - top), X: sel.End.X}
			break
		}
	}
	d.send(f)
}

// stroke is the event of a key the settings spell, as a keyboard whose key types it does
func stroke(t testing.TB, spelled string) terminal.Event {
	t.Helper()
	k, err := config.ParseChord(spelled)
	if err != nil {
		t.Fatal(err)
	}
	if terminal.LoneKey(k.Key) {
		return config.Twice(k.Mods)
	}
	ev := terminal.Event{Type: terminal.EventKey, Key: k.Key, Rune: k.Rune, Modifiers: k.Mods, Report: terminal.KeyReportFull}
	if k.Types() {
		if ev.Text = string(k.Rune); k.Mods&terminal.ModShift != 0 {
			ev.Text = strings.ToUpper(ev.Text)
			ev.Shifted = []rune(ev.Text)[0]
		}
	}
	return ev
}

// keys has the client take the keys spelled, a space between two, one after another as they
// come, and everything they ask for done
func (d *driven) keys(r *rand.Rand, spelled string) {
	d.t.Helper()
	for _, k := range strings.Fields(spelled) {
		d.draw(d.client.event(stroke(d.t, k)))
	}
	d.settle(r)
}

// whole is the session's screen with every line of the core's kept, as a state of it has it
func (d *driven) whole(st core.State) *view.Screen {
	s := &view.Screen{State: st, Held: true}
	up, _ := view.Since(st.Lines, d.core.State().Lines)
	oldest, end := s.Lines()
	n, y := int(end-oldest), int(oldest-s.Top()-up)
	cells, wraps := d.rows(y, n), d.core.Wraps(nil, y, n)
	s.History.First = oldest
	for i := range n {
		s.History.Lines = append(s.History.Lines, view.Line{Cells: cells[i*int(st.Cols) : (i+1)*int(st.Cols)], Wraps: wraps[i>>6]>>(i&63)&1 != 0})
	}
	return s
}

// moves are the mode's keys that move its cursor, each with where a model that holds every
// line has it go from p, its column col, over a view of h lines from line first on
var moves = map[string]func(s *view.Screen, p view.Spot, col int, first int64, h int) view.Spot{
	"h left": motion(view.Left), "l right": motion(view.Right), "w ctrl_right": motion(view.WordForth), "b ctrl_left": motion(view.WordBack),
	"e": motion(view.WordEnd), "0 home": motion(view.LineStart), "^ _": motion(view.LineFirst), "$ end": motion(view.LineEnd),
	"k up": rows(func(int) int { return -1 }), "j down": rows(func(int) int { return 1 }),
	"ctrl_u": rows(func(h int) int { return -max(h/2, 1) }), "ctrl_d": rows(func(h int) int { return max(h/2, 1) }),
	"page_up": rows(func(h int) int { return -max(h-1, 1) }), "ctrl_f page_down": rows(func(h int) int { return max(h-1, 1) }),
	"g ctrl_home": to(func(oldest, _, _ int64, _ int) int64 { return oldest }), "G ctrl_end": to(func(_, end, _ int64, _ int) int64 { return end - 1 }),
	"H": to(func(_, _, first int64, _ int) int64 { return first }), "L": to(func(_, _, first int64, h int) int64 { return first + int64(h) - 1 }),
	"M": to(func(_, _, first int64, h int) int64 { return first + int64((h-1)/2) }),
}

type modelMove = func(s *view.Screen, p view.Spot, col int, first int64, h int) view.Spot

func motion(m view.Motion) modelMove {
	return func(s *view.Screen, p view.Spot, _ int, _ int64, _ int) view.Spot { q, _, _ := m(s, p); return q }
}

// rows goes down the column by as many rows as by has for a view of h
func rows(by func(h int) int) modelMove {
	return func(s *view.Screen, p view.Spot, col int, _ int64, h int) view.Spot {
		oldest, end := s.Lines()
		q, _, _ := view.On(s, view.Spot{Line: min(max(p.Line+int64(by(h)), oldest), end-1), X: col})
		return q
	}
}

// to goes to the first letter of a row
func to(line func(oldest, end, first int64, h int) int64) modelMove {
	return func(s *view.Screen, p view.Spot, _ int, first int64, h int) view.Spot {
		oldest, end := s.Lines()
		q, _, _ := view.RowFirst(s, view.Spot{Line: line(oldest, end, first, h)})
		return q
	}
}

// Each key of the mode takes its cursor where a model that holds every line has it go,
// whatever lines the client keeps, while lines arrive, and however the rows it asks for come;
// each frame has the terminal's cursor there, over the line it is on
func TestTheCursorGoesWhereEachKeyTakesIt(t *testing.T) {
	var spelled []string
	keys := 0
	for k := range moves {
		spelled = append(spelled, k)
		keys += len(strings.Fields(k))
	}
	slices.Sort(spelled)
	for i, bound := range config.Default().Keys[config.InMode] {
		if cmd := config.Command(i); cmd >= config.CommandLeft && cmd <= config.CommandViewBottom || commands[cmd].back && cmd < config.CommandPromptPrev {
			keys -= len(bound)
		}
	}
	if keys != -1 { // ctrl_b, which the prefix comes before
		t.Errorf("the settings bind %d keys more to motions than are pressed here, want 1", -keys)
	}
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(150) {
			r := rand.New(rand.NewPCG(seed, 3))
			cfg, cols, h := eitherStrip(seed), 3+r.IntN(20), 1+r.IntN(9) // of which the mode shows h rows
			high := h + int(cfg.Strip.Row)
			k := lettered(r, cols, high)
			d := drive(t, cfg, k, r.IntN(int(k.State().History)+1))
			d.keys(r, "ctrl_b [")
			c, s := d.client, d.client.focus
			if c.focus.mode == nil {
				t.Fatal("the mode is not entered")
			}
			was, col := c.cursor(s), c.focus.mode.x
			for step := range 40 {
				key := spelled[r.IntN(len(spelled))]
				names := strings.Fields(key)
				name := names[r.IntN(len(names))]
				for range r.IntN(3) * r.IntN(2) {
					d.writes = append(d.writes, "\r\n"+strings.Repeat(string(rune('a'+r.IntN(26))), r.IntN(cols)))
				}
				first, whole := c.first(s), d.whole(s.screen.State)
				want := moves[key](whole, was, col, first, h)
				d.keys(r, name)
				if got := c.cursor(s); got != want {
					t.Fatalf("seed %d, step %d: %s from %+v, of lines from %d on shown: to %+v, want %+v", seed, step, name, was, first, got, want)
				}
				was = want
				if by := key == "k up" || key == "j down" || strings.HasPrefix(key, "ctrl_u") || strings.HasPrefix(key, "ctrl_d") || strings.Contains(key, "page_"); !by {
					col = want.X
				}
				at := d.placed()
				if line := c.first(s) + int64(at.Y); !at.Visible || at.X != want.X || line != want.Line {
					t.Fatalf("seed %d, step %d: after %s the terminal's cursor is %+v, over line %d; want %+v", seed, step, name, at, line, want)
				}
				if got, row := d.shown()[at.Y], texts(d.rows(int(want.Line-int64(k.State().Lines)), 1), cols)[0]; got != row {
					t.Fatalf("seed %d, step %d: the cursor's line is shown as %q, want %q", seed, step, got, row)
				}
			}
		}
	})
}

// lettered is a core of cols by high rows full of lines of words, some wide, some blank and
// some that wrap over many rows, all in history but the last ones
func lettered(r *rand.Rand, cols, high int) *vt.VT {
	k := vt.New(cols, high, 5000)
	for line := range high + 40 + r.IntN(200) {
		if line > 0 {
			k.Feed([]byte("\r\n"))
		}
		n := []int{0, 0, cols, 3 * cols, 40 * cols}[min(r.IntN(6), 4)]
		for n > 0 {
			word := strings.Repeat(string([]rune("abc-./中é(")[r.IntN(9)]), 1+r.IntN(8))
			if r.IntN(3) > 0 {
				word += strings.Repeat(" ", 1+r.IntN(3))
			}
			k.Feed([]byte(word))
			n -= len(word)
		}
	}
	return k
}

// scribbles is what a program may write over its screen and past it, its size and its
// alternate screen aside
func scribbles(r *rand.Rand, cols, high int) string {
	switch r.IntN(8) {
	case 0:
		return "\x1b[H\x1b[2J"
	case 1:
		return "\x1b[3J"
	case 2:
		return fmt.Sprintf("\x1b[%d;%dH%s", 1+r.IntN(high), 1+r.IntN(cols), strings.Repeat("#", 1+r.IntN(3)))
	case 3:
		return fmt.Sprintf("\x1b[%d;1H\x1b[%d%c", 1+r.IntN(high), 1+r.IntN(3), "LMSTX"[r.IntN(5)])
	case 4:
		return "\x1b[?5h\x1b[?25l"
	default:
		return strings.Repeat("\r\nnew "+strconv.Itoa(r.IntN(100)), 1+r.IntN(2*high))
	}
}

// Whatever a program writes, over the rows shown too and past what history holds, the mode's
// view shows the lines it did as it was entered, and its cursor's cell is the one it was; its
// strip alone says that lines come. Left, the view is the live screen's.
func TestTheViewHoldsItsLinesInTheMode(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(2000) {
			r := rand.New(rand.NewPCG(seed, 4))
			k := scrolling(r, 2+r.IntN(9))
			st := k.State()
			d := drive(t, eitherStrip(seed), k, r.IntN(int(st.History)+1))
			d.keys(r, "ctrl_b [")
			before, cursor := d.shown(), d.placed()
			d.check = func(rows []string) {
				if !slices.Equal(rows, before) || d.placed() != cursor {
					t.Fatalf("seed %d: the view shows %q, the cursor %+v; as it was entered %q, %+v", seed, rows, d.placed(), before, cursor)
				}
			}
			for range 1 + r.IntN(10) {
				d.writes = append(d.writes, scribbles(r, 8, int(st.Rows)))
			}
			d.settle(r)
			d.check(d.shown())
			d.check = func([]string) {}
			d.keys(r, "q")
			if got, want := d.shown(), texts(d.rows(0, int(st.Rows)), 8); !slices.Equal(got, want) || d.client.focus.mode != nil {
				t.Fatalf("seed %d: left, the view shows %q, want the live screen, %q", seed, got, want)
			}
			if h := d.client.focus.screen.History; len(h.Lines) > 0 {
				t.Fatalf("seed %d: left, %d lines are kept", seed, len(h.Lines))
			}
		}
	})
}

// A line written on since is shown as it now is once the view comes back to it, and so are
// all it shows as the cursor goes to the newest
func TestALineComeBackToIsShownAsItIs(t *testing.T) {
	for keys, want := range map[string][]string{
		"j":                 {"7", "8", "9"},
		"ctrl_u ctrl_u j":   {"6", "7", "X"},
		"page_up page_down": {"7", "X", "9"},
		"j j j k k k k k":   {"7", "X", "9"},
		"? X enter":         {"7", "X", "9"},
		"G":                 {"7", "X", "9"},
		"g G":               {"7", "X", "9"},
	} {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(1, 1))
			k := vt.New(8, 3, 100)
			k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9"))
			d := drive(t, config.Default(), k, 0)
			d.keys(r, "ctrl_b [")
			d.writes = []string{"\x1b[2;1HX", "\x1b[3;1H\r\n10\r\n11\r\n12"}[:1+strings.Count(keys, "j j j")]
			d.settle(r)
			if got := d.shown(); !slices.Equal(got, []string{"7", "8", "9"}) {
				t.Errorf("written on, the view shows %q", got)
			}
			if d.keys(r, keys); !slices.Equal(d.shown(), want) {
				t.Errorf("after %s the view shows %q, want %q", keys, d.shown(), want)
			}
		})
	}
}

// So is one above a view that has gone down its screen, as with no row of the strip's own it
// does to show the last line: whatever is written there, though no frame is drawn after
func TestALineAboveAViewGoneDownIsShownAsItIs(t *testing.T) {
	for _, waits := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			r, k := rand.New(rand.NewPCG(1, 1)), vt.New(8, 3, 100)
			k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9"))
			d := drive(t, eitherStrip(1), k, 0)
			shows := func(what string, want ...string) {
				t.Helper()
				if got := d.shown(); !slices.Equal(got, want) {
					t.Errorf("the terminal waits %v, %s: the view shows %q, want %q", waits, what, got, want)
				}
			}
			d.keys(r, "ctrl_b [")
			shows("the mode begun", "7", "8")
			d.keys(r, "G")
			shows("at the newest line", "8", "9")
			d.writes, d.term.waits = []string{"\x1b[HX"}, waits
			d.settle(r)
			d.keys(r, "k k")
			d.term.waits = false
			d.draw(nil)
			shows("back at the first", "X", "8")
			d.keys(r, "k k k k")
			shows("and in history", "3", "4")
		})
	}
	synctest.Test(t, func(t *testing.T) { // and all from far above it down to a line longer than the screen is copied
		r, k, long := rand.New(rand.NewPCG(1, 1)), vt.New(8, 3, 1000), strings.Repeat("abcd", 40)
		want := long + strings.Repeat("\nx", 300) + "\n" + long
		k.Feed([]byte(strings.ReplaceAll(want, "\n", "\r\n")))
		d := drive(t, eitherStrip(1), k, 0)
		d.keys(r, "ctrl_b [ g")
		if d.keys(r, "V G G y"); !slices.Equal(d.term.copies(), []string{"1 " + want, "0 " + want}) || d.client.focus.mode != nil {
			t.Errorf("a selection down to the newest line is not copied, or the mode goes on: %v", d.client.focus.mode != nil)
		}
	})
}

// goTo takes the mode's cursor to a cell of the view by its keys for a cell and a line, or to
// the wide rune's cell where that is its spacer
func (d *driven) goTo(r *rand.Rand, row, x int) {
	d.t.Helper()
	c, s := d.client, d.client.focus
	for c.focus.mode.row != row {
		d.keys(r, map[bool]string{true: "j", false: "k"}[c.focus.mode.row < row])
	}
	to, _, _ := view.On(&s.screen, view.Spot{Line: c.first(s) + int64(row), X: x})
	for c.cursor(s) != to {
		d.keys(r, map[bool]string{true: "l", false: "h"}[c.focus.mode.x < to.X])
	}
}

// copies are the texts handed the terminal since last asked, by selection
func (f *fake) copies() (all []string) {
	for len(f.copied) > 0 {
		all = append(all, <-f.copied)
	}
	return all
}

// A selection by keys, by cells and by lines, is the pointer's from the same cell to the
// same: the cells shown, and the text, which copy hands to both selections as it leaves
func TestASelectionByKeysIsThePointers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(1500) {
			cfg := eitherStrip(seed)
			cfg.Pointer = config.PointerAlterm
			r := rand.New(rand.NewPCG(seed, 5))
			cols, high := 4+int(seed%9), 3+int(seed%7)
			k := lettered(r, cols, high)
			back := r.IntN(min(int(k.State().History), 300) + 1)
			byKeys, byPointer := drive(t, cfg, k, back), drive(t, cfg, k, back)
			byKeys.keys(r, "ctrl_b [")
			high = len(byKeys.shown()) // but for a row that the strip is over
			y0, x0, y1, x1 := r.IntN(high), r.IntN(cols), r.IntN(high), r.IntN(cols)
			byKeys.goTo(r, y0, x0)
			x0 = byKeys.client.focus.mode.x // a wide rune's cell where that is its spacer
			key, presses := "v", 1
			if r.IntN(2) == 0 {
				key, presses = "V", 3
			}
			byKeys.keys(r, key)
			byKeys.goTo(r, y1, x1)
			x1 = byKeys.client.focus.mode.x
			if presses == 1 && y0 == y1 && x0 == x1 {
				continue // of which a press alone selects nothing
			}
			at := func(x, y int, a terminal.MouseAction) {
				if cfg.Strip.Top { // the mode's rows are those under the strip, which is over the first else
					y++
				}
				byPointer.draw(byPointer.client.event(pointer(x, y, terminal.MouseBtnLeft, a, 0)))
			}
			for i := range presses {
				if at(x0, y0, terminal.MouseActionPress); i < presses-1 {
					at(x0, y0, terminal.MouseActionRelease)
				}
			}
			at(x1, y1, terminal.MouseActionDrag)
			byPointer.term.copies()
			at(x1, y1, terminal.MouseActionRelease)
			byPointer.settle(r) // its line may go on over lines still to come
			if got, want := byKeys.client.focus.sel.cells, byPointer.client.focus.sel.cells; got != want {
				t.Fatalf("seed %d: by %s from %d,%d to %d,%d of a view of %d by %d the cells %+v, by the pointer %+v", seed, key, x0, y0, x1, y1, cols, high, got, want)
			}
			byKeys.keys(r, "y")
			text := strings.TrimPrefix(byPointer.term.copies()[0], "1 ")
			if copies := byKeys.term.copies(); !slices.Equal(copies, []string{"1 " + text, "0 " + text}) || byKeys.client.focus.mode != nil {
				t.Fatalf("seed %d: copied by keys %q, in the mode %v; by the pointer %q", seed, copies, byKeys.client.focus.mode != nil, text)
			}
		}
	})
}

// A selection of more lines than an answer brings is copied whole, none of it kept as cells,
// and one longer than any terminal takes is not: the strip says so, and the mode goes on with
// it selected
func TestALongSelectionIsCopiedWhole(t *testing.T) {
	defer func(most int) { textMost = most }(textMost)
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(30, 4, 3*askRows)
		var want strings.Builder
		for i := range 2*askRows + 500 {
			line := fmt.Sprintf("line %d", i)
			if i%7 == 0 {
				line += strings.Repeat(" that wraps", 4)
			}
			if i > 0 {
				line = "\r\n" + line
			}
			k.Feed([]byte(line))
			want.WriteString(strings.TrimPrefix(line, "\r"))
		}
		d := drive(t, config.Default(), k, 0)
		d.keys(r, "ctrl_b [ V g")
		if n := len(d.client.focus.screen.History.Lines); n > 100 {
			t.Errorf("%d lines are kept, of a selection of %d", n, k.State().History)
		}
		textMost = 1000
		asks := 0
		d.took = func() { asks++ }
		if d.keys(r, "y"); asks > 1 {
			t.Errorf("the rows of a text too long are asked for %d times", asks)
		}
		if d.client.focus.mode == nil || d.client.focus.sel == nil || d.client.message != notCopied || len(d.term.copied) > 0 {
			t.Errorf("too long a selection: the strip says %q, copied %d times, the mode goes on: %v", d.client.message, len(d.term.copied), d.client.focus.mode != nil)
		}
		textMost = 1 << 20
		time.Sleep(time.Second)
		d.keys(r, "y j") // which waits, and is the program's
		if got := d.term.copies(); len(got) != 2 || got[1] != "0 "+want.String() || d.client.focus.mode != nil || len(d.typed) != 1 {
			t.Errorf("copied %d texts, want the %d bytes of all lines to both selections; the program is handed %v", len(got), want.Len(), d.typed)
		}
	})
}

// A selection by lines holds the whole line it was begun on, whose rows come from the server,
// though the next key takes the cursor further than lines are kept: at once, and once it is
// long out of view, with no more lines kept than those the view is among
func TestASelectionHoldsTheLineItWasBegunOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(4, 4, 3*seekRows)
		first := strings.Repeat("abcd", 40) // rows
		k.Feed([]byte(first + strings.Repeat("\r\nx", 2*seekRows)))
		within := "ctrl_b [ g" + strings.Repeat(" page_down", 8)
		for i, keys := range [][]string{{within, "V G"}, {within + " V", "G"}, {within, "V", "G"}} {
			d := drive(t, config.Default(), k, 0)
			d.keys(r, keys[0])
			time.Sleep(time.Second)
			slow := len(keys) > 2
			if slow { // the server, for which the last key waits no longer
				d.draw(d.client.event(stroke(t, keys[1])))
				time.Sleep(time.Second)
			}
			d.keys(r, keys[len(keys)-1])
			time.Sleep(time.Second)
			if n := len(d.client.focus.screen.History.Lines); n > 100 {
				t.Errorf("%d: %d lines are kept", i, n)
			}
			d.keys(r, "y")
			got := d.term.copies()
			if len(got) != 2 || strings.Count(got[1], "x") != 2*seekRows {
				t.Fatalf("%d: copied %d texts, want two of all the lines under it", i, len(got))
			}
			if whole := strings.HasPrefix(got[1], "0 "+first+"\nx\n"); !whole && !slow {
				t.Errorf("%d: copied a text that begins %.200q, want the line whole", i, got[1])
			}
		}

		cfg := config.Default() // and by a drag, outside the mode, over a line of more rows than an answer brings
		cfg.Pointer = config.PointerAlterm
		k = vt.New(4, 4, 4*seekRows)
		k.Feed([]byte(strings.Repeat("abcd", 3*askRows) + strings.Repeat("\r\nx", 2*seekRows)))
		d := drive(t, cfg, k, int(k.State().History)-2*askRows)
		c, s := d.client, d.client.focus
		for _, a := range []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionRelease, terminal.MouseActionPress, terminal.MouseActionRelease, terminal.MouseActionPress} {
			d.draw(c.event(pointer(1, 1, terminal.MouseBtnLeft, a, 0)))
		}
		c.scroll(s, 100-s.screen.Back)
		d.draw(nil)
		d.settle(r)
		if n := len(s.screen.History.Lines); n > 100 || !slices.Equal(d.shown(), []string{"x", "x", "x", "x"}) {
			t.Errorf("by a drag: %d lines are kept, and the view shows %q", n, d.shown())
		}
		d.draw(c.event(pointer(1, 1, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0)))
		d.settle(r)
		if got := d.term.copies(); len(got) != 1 || strings.Count(got[0], "x") < 2*seekRows-110 {
			t.Errorf("by a drag: copied %d texts, want one of all the lines it went over", len(got))
		}
	})
}

// A copy of lines of which history let go of some since is of those left
func TestACopyOfLinesGoneIsOfThoseLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(8, 4, 2*askRows)
		for i := range 3 * askRows {
			k.Feed(fmt.Appendf(nil, "\r\n%d", i))
		}
		d := drive(t, config.Default(), k, 0)
		d.keys(r, "ctrl_b [ g V G")
		d.writes = []string{strings.Repeat("\r\nnew", 10)}
		d.settle(r)
		d.keys(r, "y")
		want := fmt.Sprintf("0 %d\n", 3*askRows-2*askRows-4+10)
		if got := d.term.copies(); len(got) != 2 || !strings.HasPrefix(got[1], want) || !strings.HasSuffix(got[1], fmt.Sprintf("\n%d", 3*askRows-1)) {
			t.Errorf("copied %d texts, that begin %.40q, want %q", len(got), got, want)
		}
	})
}

// A copy asked for as the button is held is made as it is let go, and outside the mode there
// is none to leave
func TestACopyAskedForInADragIsMadeAsItEnds(t *testing.T) {
	c, d := windowed(config.Default(), 0)
	c.event(pointer(0, 0, terminal.MouseBtnLeft, terminal.MouseActionPress, 0))
	c.event(pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionDrag, 0))
	if c.event(chord('c', terminal.ModCtrl|terminal.ModShift)); len(d.copied) > 0 {
		t.Errorf("copied %d texts with the button held", len(d.copied))
	}
	c.event(pointer(3, 0, terminal.MouseBtnLeft, terminal.MouseActionRelease, 0))
	d.awaitCopy(t, terminal.SelectionPrimary, "line")
	d.awaitCopy(t, terminal.SelectionClipboard, "line")
}

// pressed is c, a client of windowed's, given the keys spelled, a space between two, and what
// it says to the server, but the history it asks for, which is answered
func pressed(t testing.TB, c *client, spelled string) []wire.Message {
	t.Helper()
	for _, k := range strings.Fields(spelled) {
		c.event(stroke(t, k))
	}
	return served(c)
}

// served is c given the history it asks for until it asks for none, told that nobody knows where a cell went, and
// what else it says
func served(c *client) (rest []wire.Message) {
	for asks := true; asks; {
		asks = false
		c.draw()
		for _, m := range said(c) {
			if h, ok := m.(*wire.History); ok {
				n := numbered{cols: 80, rows: 24, lines: 100, held: 100}
				c.handle(arrives(n.answer(h, 100)))
				asks = true
			} else if w, ok := m.(*wire.Where); ok {
				c.handle(arrives(&wire.Found{Session: w.Session, N: w.N, Lines: c.focus.screen.State.Lines, Status: -1}))
				asks = true
			} else {
				rest = append(rest, m)
			}
		}
	}
	return rest
}

// In the mode the prefix comes before the mode's own keys, and those before the window's
// chords: pressed twice it is the mode's key it is bound as. The commands it leads and the
// chords do there what the mode's own of that name do. No key bound to nothing, and no
// modifier alone, is any program's.
func TestTheModesKeysComeInTheirOrder(t *testing.T) {
	cfg := config.Default()
	cfg.Keys[config.InMode][config.CommandSelectLines] = append(cfg.Keys[config.InMode][config.CommandSelectLines], config.Chord{Key: terminal.KeyRune, Rune: 't', Mods: terminal.ModCtrl | terminal.ModShift})
	const lines, page = 100 + 24, 23
	for _, c := range []struct {
		keys  string
		line  int  // the cursor's then, from the oldest on, 1; 0 where the mode is left
		by    int  // the unit selected by, -1 for nothing
		sends bool // the server is told something, and so what it is asked for beside history
	}{
		{"", lines, -1, false},
		{"ctrl_b ctrl_b", lines - page, -1, false},
		{"page_up", lines - page, -1, false}, {"ctrl_b page_up", lines - page, -1, false}, {"shift_page_up", lines - page, -1, false},
		{"ctrl_shift_up", lines - 1, -1, false}, {"ctrl_shift_up ctrl_shift_up", lines - 2, -1, false},
		{"ctrl_b home", 1, -1, false}, {"shift_home shift_end", lines, -1, false},
		{"ctrl_shift_t", lines, int(view.ByLine), false}, // a chord's too, and the mode's first
		{"ctrl_b n", lines, -1, false}, {"ctrl_b o", lines, -1, false}, {"x z 5 ctrl_x f9 left_shift", lines, -1, false},
		{"ctrl_b c", lines, -1, true},
		{"ctrl_b [", 0, -1, false}, {"ctrl_b space", 0, -1, false}, {"ctrl_shift_space", 0, -1, false}, {"q", 0, -1, false},
		{"v k ctrl_b y", 0, -1, false}, {"v ctrl_shift_c", 0, -1, false},
	} {
		cl, _ := windowed(cfg, 0)
		cl.reports |= terminal.KeyReportReleases
		cl.focus.screen.State.CursorY = 23
		pressed(t, cl, "ctrl_b [")
		sent := pressed(t, cl, strings.ReplaceAll(c.keys, "left_shift", ""))
		if strings.Contains(c.keys, "left_shift") {
			shift := keyOf(terminal.KeyLeftShift, 0)
			cl.event(shift)
			shift.Action = terminal.KeyRelease
			cl.event(shift)
			sent = append(sent, said(cl)...)
		}
		line, by := 0, -1
		if cl.focus.mode != nil {
			line = int(cl.cursor(cl.focus).Line) + 1
		}
		if cl.focus.sel != nil {
			by = int(cl.focus.sel.by)
		}
		if line != c.line || by != c.by || len(sent) > 0 != c.sends {
			t.Errorf("%q: on line %d, selected by %d, and the server is sent %v; want line %d, by %d, told something %v", c.keys, line, by, sent, c.line, c.by, c.sends)
		}
	}
}

// With no prefix set the bindings are pressed alone in the mode too, after the mode's own
func TestWithNoPrefixTheBindingsComeAfterTheModes(t *testing.T) {
	cfg := config.Default()
	cfg.Prefix = config.Chord{}
	f9, f3 := config.Chord{Key: terminal.KeyF9}, config.Chord{Key: terminal.KeyF3}
	bound := cfg.Keys[config.AfterPrefix]
	bound[config.CommandNew], bound[config.CommandKill], bound[config.CommandSelect] = []config.Chord{f9}, []config.Chord{f3}, []config.Chord{{Key: terminal.KeyF8}}
	term := newFake(30, 5)
	c := newClient(term, io.Discard, cfg)
	joins(c, 1)
	c.handle(arrives(update(1, 0, 30, 4, make([]core.Cell, 120), 0)))
	said(c)
	c.event(keyOf(terminal.KeyF8, 0))
	c.event(keyOf(terminal.KeyF3, 0))
	if ms := said(c); c.focus.mode == nil || len(ms) > 0 || c.message != noSearch {
		t.Errorf("a key both are bound to does %v, and the strip says %q; want the mode's, the next match", ms, c.message)
	}
	c.event(keyOf(terminal.KeyF9, 0))
	if ms := said(c); c.focus.mode == nil || len(ms) != 1 || ms[0].Type() != wire.TypeAttach {
		t.Errorf("a key of the bindings alone does %v, want a new session", ms)
	}
}

// drop drops what is selected, or the match shown, or ends a search, and leaves the mode only
// with none of them; leave leaves it at once, whatever there is. Neither drop costs the place.
func TestDropAndLeavePartWays(t *testing.T) {
	match := func(c *client) {
		c.handle(arrives(&wire.Found{Session: 1, N: c.searches, Found: true, Lines: 100, First: wire.Spot{Row: 3}, Last: wire.Spot{Row: 3, X: 3}}))
	}
	for name, begin := range map[string]func(c *client){
		"cells":    func(c *client) { pressed(t, c, "v h") },
		"lines":    func(c *client) { pressed(t, c, "V k") },
		"a match":  func(c *client) { pressed(t, c, "? l enter"); match(c) },
		"a search": func(c *client) { pressed(t, c, "? l enter") },
		"by a drag": func(c *client) {
			c.event(pointer(3, 3, 1, terminal.MouseActionPress, 0))
			c.event(pointer(6, 3, 1, terminal.MouseActionDrag, 0))
			c.event(pointer(6, 3, 1, terminal.MouseActionRelease, 0))
		},
	} {
		c, _ := windowed(config.Default(), 0)
		s := c.focus
		pressed(t, c, "ctrl_b [ ctrl_u")
		if begin(c); c.focus.sel == nil && c.focus.mode.out == 0 {
			t.Fatalf("%s: nothing is begun", name)
		}
		at, back := c.cursor(s), s.screen.Back
		if pressed(t, c, "escape"); c.focus.mode == nil || c.focus.sel != nil || c.focus.mode.out != 0 || c.cursor(s) != at || s.screen.Back != back || c.message != "" {
			t.Errorf("%s: after drop the mode is on %v with %+v selected, the cursor on %+v, the strip saying %q; want it on, nothing, and %+v", name, c.focus.mode != nil, c.focus.sel, at, c.message, at)
		}
		if pressed(t, c, "escape"); c.focus.mode != nil {
			t.Errorf("%s: dropped, a second drop does not leave", name)
		}
		pressed(t, c, "ctrl_b [")
		begin(c)
		if pressed(t, c, "q"); c.focus.mode != nil || c.focus.sel != nil || s.screen.Back != 0 {
			t.Errorf("%s: leave leaves the mode on %v, %+v selected, the view %d back", name, c.focus.mode != nil, c.focus.sel, s.screen.Back)
		}
	}
}

// The mode stays with its pane as another is shown, with what is selected and the lines it holds, and
// is there as that is again, though its program wrote on meanwhile and history let go of some; so does
// a view scrolled back. A search is ended by it. What ends the pane ends the mode, and a live pane that
// is shown no more is let go of.
func TestTheModeStaysWithItsPane(t *testing.T) {
	n := numbered{cols: 80, rows: 24, lines: 100, held: 100}
	back := func(c *client, lines int) { // the first pane, shown again with so many lines more
		joins(c, 2, 1)
		m := n
		m.lines += lines
		u := m.update(1, 0)
		u.Scrolled = 0
		c.handle(arrives(u))
		c.draw()
	}
	for _, c := range []struct {
		name, keys string
		does       func(c *client)
		stays      bool
	}{
		{"selecting", "ctrl_b [ v k k", func(c *client) { joins(c, 1, 2) }, true},
		{"scrolled back", "shift_page_up", func(c *client) { joins(c, 1, 2) }, true},
		{"a search under way", "ctrl_b [ v k k ? l enter", func(c *client) { joins(c, 1, 2) }, true},
		{"a text typed", "ctrl_b [ v k k ? l", func(c *client) { pressed(t, c, "ctrl_b c"); c.asks = nil; joins(c, 1, 2) }, true},
		{"live", "x", func(c *client) { joins(c, 1, 2) }, false},
		{"its end", "ctrl_b [ v k k", func(c *client) { joins(c, 2); c.handle(&wire.Exited{Session: 1}) }, false},
		{"its end as it is searched", "ctrl_b [ ? l enter", func(c *client) { joins(c, 2); c.handle(&wire.Exited{Session: 1}) }, false},
		{"its end while another is shown", "ctrl_b [", func(c *client) { joins(c, 1, 2); joins(c, 3, 2) }, false},
	} {
		cl, d := windowed(config.Default(), 0)
		s := cl.focus
		pressed(t, cl, c.keys)
		frame, _ := d.last()
		sel, was := s.sel, texts(frame, 80)[:24]
		for _, m := range said(cl) {
			if h, ok := m.(*wire.History); ok {
				cl.handle(arrives(n.answer(h, 100)))
				cl.draw()
				frame, _ = d.last()
				was = texts(frame, 80)[:24]
			}
		}
		c.does(cl)
		if kept := slices.Contains(cl.sessions, s); kept != c.stays || cl.focus.mode != nil || cl.focus.id != 2 || cl.typing != nil || cl.message != "" || kept && s.attached {
			t.Errorf("%s: it is kept %v, the client attached to it %v, the pane shown in the mode %v, a text typed %v, the strip saying %q", c.name, kept, s.attached, cl.focus.mode != nil, cl.typing, cl.message)
		}
		if !c.stays {
			continue
		}
		back(cl, 7)
		frame, _ = d.last()
		if got := texts(frame, 80)[:24]; cl.focus != s || s.sel != sel || s.mode != nil && (!s.screen.Held || s.busy()) || !slices.Equal(got, was) {
			t.Errorf("%s: come back to, %+v is selected, was %+v, and it shows\n%q\nwant\n%q", c.name, s.sel, sel, got, was)
		}
	}
}

// Cells selected in a pane stay so while another is shown, as long as none of their lines changed
func TestASelectionStaysWhileItsLinesDo(t *testing.T) {
	for what, c := range map[string]struct {
		lines int
		text  string
		stays bool
	}{"nothing written": {0, "", true}, "lines come": {3, "", true}, "one selected written on": {0, "x", false}, "one of the rest": {0, "y", true}} {
		cl, _ := windowed(config.Default(), 0)
		for _, ev := range []terminal.MouseAction{terminal.MouseActionPress, terminal.MouseActionDrag, terminal.MouseActionRelease} {
			cl.event(pointer(3+int(ev), 5, terminal.MouseBtnLeft, ev, 0))
		}
		sel := cl.focus.sel
		if sel == nil || !sel.some {
			t.Fatal("nothing is selected")
		}
		joins(cl, 1, 2)
		joins(cl, 2, 1)
		n := numbered{cols: 80, rows: 24, lines: 100 + c.lines, held: 100}
		u := n.update(1, 0)
		cells := n.screen()
		if y := map[string]int{"x": 5, "y": 6}[c.text]; y > 0 {
			cells[y*80+40].Rune = 'x'
		}
		u.Row = func(y int) []core.Cell { return cells[y*80:] }
		cl.handle(arrives(u))
		if got := cl.focus.sel; (got == sel) != c.stays {
			t.Errorf("%s: %+v is selected, was %+v; want it to stay %v", what, got, sel, c.stays)
		}
	}
}

// In the mode the pointer is alterm's whatever the program asks for: a press takes the cursor
// to its cell, presses and a drag select as ever, for the primary selection, and the motions
// after grow that by its unit; the wheel scrolls under a cursor that keeps to its line while
// that is shown. Nested, the outer terminal is asked for none, so its own selection works.
func TestInTheModeThePointerIsNoPrograms(t *testing.T) {
	const asks = core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion
	c, d := windowed(config.Default(), asks)
	s := c.focus
	left := func(x, y int, a terminal.MouseAction) { c.event(pointer(x, y, terminal.MouseBtnLeft, a, 0)) }
	click := func(x, y int) { left(x, y, terminal.MouseActionPress); left(x, y, terminal.MouseActionRelease) }
	wheel := func(btn terminal.MouseButton, n int) {
		for range n {
			c.event(pointer(5, 5, btn, terminal.MouseActionPress, 0))
		}
	}
	at := func(what string, line int64, x int) {
		t.Helper()
		if ms := served(c); len(ms) > 0 {
			t.Errorf("%s: the server is sent %v", what, ms)
		}
		if got := c.cursor(s); got != (view.Spot{Line: line, X: x}) {
			t.Errorf("%s: the cursor is on %+v, want line %d, %d", what, got, line, x)
		}
	}
	pressed(t, c, "ctrl_b [")
	if m := d.mode(); m != terminal.MouseModeClick|terminal.MouseModeDrag {
		t.Errorf("in the mode the window reports the pointer as %v", m)
	}
	pressed(t, c, "v")
	click(9, 3)
	at("a press", 103, 9)
	if c.focus.sel != nil {
		t.Errorf("a press alone leaves %+v selected", c.focus.sel)
	}
	click(1, 4)
	click(1, 4)
	d.awaitCopy(t, terminal.SelectionPrimary, "line")
	at("a double press", 104, 1)
	pressed(t, c, "w")
	at("and a word on", 104, 5)
	pressed(t, c, "y")
	d.awaitCopy(t, terminal.SelectionPrimary, "line 104")
	d.awaitCopy(t, terminal.SelectionClipboard, "line 104")
	if m := d.mode(); m&terminal.MouseModeMotion == 0 {
		t.Errorf("the mode left, the window reports the pointer as %v", m)
	}

	pressed(t, c, "ctrl_b [")
	left(2, 10, terminal.MouseActionPress)
	left(4, 12, terminal.MouseActionDrag)
	at("a drag", 112, 4)
	left(4, 12, terminal.MouseActionRelease)
	d.awaitCopy(t, terminal.SelectionPrimary, "ne 110\nline 111\nline ")
	pressed(t, c, "k k k")
	if got, want := c.focus.sel.cells, (view.Selection{Start: view.Spot{Line: 109, X: 4}, End: view.Spot{Line: 110, X: 2}}); got != want {
		t.Errorf("a drag grown by keys selects %+v, want %+v", got, want)
	}
	pressed(t, c, "escape")
	wheel(terminal.MouseBtnWheelUp, 2)
	at("the wheel, the cursor's line shown", 109, 4)
	wheel(terminal.MouseBtnWheelUp, 10)
	at("and gone below", 100-36+23, 4)
	wheel(terminal.MouseBtnWheelDown, 11)
	at("and above, scrolled forth", 97, 4)
	left(2, 1, terminal.MouseActionPress)
	left(3, 0, terminal.MouseActionDrag)
	c.creep()
	at("a drag held at the view's top, which scrolls", 96, 3)
	wheel(terminal.MouseBtnWheelUp, 1)
	at("and the wheel under it", 93, 3)
	wheel(terminal.MouseBtnWheelDown, 2)
	left(4, 0, terminal.MouseActionDrag)
	at("and back", 99, 4)
	left(4, 0, terminal.MouseActionRelease)
	d.awaitCopy(t, terminal.SelectionPrimary, "ne 98\nline ")

	term := newFake(30, 4)
	nested := newClient(term, io.Discard, config.Default())
	joins(nested, 1)
	nested.handle(arrives(update(1, 0, 30, 3, make([]core.Cell, 90), asks)))
	nested.event(prefix)
	nested.event(stroke(t, "["))
	if m := term.mode(); m != terminal.MouseModeNone {
		t.Errorf("nested, in the mode the terminal is asked for %v", m)
	}
	said(nested)
	nested.event(pointer(2, 1, terminal.MouseBtnLeft, terminal.MouseActionPress, 0)) // on its way as the mode began
	if ms := said(nested); len(ms) > 0 {
		t.Errorf("nested, a press in the mode sends the server %v", ms)
	}
}

// The program is told of the focus its terminal gains and loses in the mode and over the list
func TestTheProgramIsToldOfTheFocusInTheMode(t *testing.T) {
	c, _ := windowed(config.Default(), 0)
	for what, keys := range map[string]string{"in the mode": "ctrl_b [", "over the list": "ctrl_b s"} {
		pressed(t, c, keys)
		for _, on := range []bool{false, true} {
			ev := terminal.Event{Type: terminal.EventFocus, Focused: on}
			c.event(ev)
			if ms := served(c); len(ms) != 1 || !reflect.DeepEqual(ms[0], &wire.Input{Session: 1, Event: ev}) {
				t.Errorf("%s, the focus %v: the server is sent %v", what, on, ms)
			}
		}
		pressed(t, c, "escape")
	}
}

// A paste leaves the mode and is the program's; a key held repeats what it does there though
// the program asked for releases, and its release is not told that
func TestAPasteAndAHeldKeyInTheMode(t *testing.T) {
	c, _ := windowed(config.Default(), 0)
	c.reports, c.focus.screen.State.Keys = terminal.KeyReportFull|terminal.KeyReportReleases, keyReleases|1
	c.follow()
	pressed(t, c, "ctrl_b [")
	k := stroke(t, "k")
	for _, a := range []terminal.KeyAction{terminal.KeyPress, terminal.KeyRepeat, terminal.KeyRepeat, terminal.KeyRelease} {
		k.Action = a
		c.event(k)
	}
	if ms, line := served(c), c.cursor(c.focus).Line; line != 97 || len(ms) > 0 {
		t.Errorf("a key held for three lines takes the cursor to line %d, want 97, and the server is sent %v", line, ms)
	}
	c.handle(ofTabs(0, 0, 1, 2, 3))
	pressed(t, c, "ctrl_b s")
	pressed(t, c, "down")
	k = stroke(t, "down")
	k.Action = terminal.KeyRepeat
	c.event(k)
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "no program's"})
	if ms := served(c); c.focus.mode == nil || c.cursor(c.focus).Line != 97 || c.list.view.Selected != 3 || len(ms) > 0 {
		t.Errorf("over the list a key held and a paste leave the mode on %v, the list at %d, and the server is sent %v", c.focus.mode != nil, c.list.view.Selected, ms)
	}
	pressed(t, c, "escape")
	c.event(terminal.Event{Type: terminal.EventPaste, Text: "ls\n"})
	if ms := served(c); c.focus.mode != nil || len(ms) != 1 || !reflect.DeepEqual(ms[0], &wire.Input{Session: 1, Event: terminal.Event{Type: terminal.EventPaste, Text: "ls\n"}}) {
		t.Errorf("after a paste the mode is on %v, and the server is sent %v", c.focus.mode != nil, ms)
	}
}

// Keys pressed faster than the lines they go over come do what each would have had it been
// waited for: in the mode, as they leave it, and for the program after
func TestKeysPressedAtOnceDoWhatEachWould(t *testing.T) {
	spelled := []string{"v", "V"}
	for k := range moves {
		spelled = append(spelled, strings.Fields(k)[0])
	}
	slices.Sort(spelled)
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(300) {
			r := rand.New(rand.NewPCG(seed, 6))
			cols, high := 3+r.IntN(20), 2+r.IntN(9)
			k := lettered(r, cols, high)
			at := r.IntN(int(k.State().History) + 1)
			once, each := drive(t, eitherStrip(seed), k, at), drive(t, eitherStrip(seed), k, at)
			for range 5 {
				// A key that drops or leaves ends a search at once, so there is one or there are such keys
				keys, others := "ctrl_b [ ? a enter", []string{"n", "N"}
				if r.IntN(2) == 0 {
					keys, others = "ctrl_b [", []string{"escape", "y", "q"}
				}
				once.keys(r, keys)
				each.keys(r, keys)
				time.Sleep(time.Second) // what they asked is long done
				keys, others = "", append(others, spelled...)
				for range r.IntN(8) {
					keys += " " + others[r.IntN(len(others))]
				}
				once.keys(r, keys)
				for _, key := range strings.Fields(keys) {
					each.keys(r, key)
				}
				a, b := once.client, each.client
				if (a.focus.mode == nil) != (b.focus.mode == nil) || a.focus.mode != nil && a.cursor(a.focus) != b.cursor(b.focus) || (a.focus.sel == nil) != (b.focus.sel == nil) ||
					a.focus.sel != nil && a.focus.sel.cells != b.focus.sel.cells || !slices.Equal(once.shown(), each.shown()) || !reflect.DeepEqual(once.typed, each.typed) {
					t.Fatalf("seed %d: %s at once: the mode %+v, %+v selected, shown %q;\neach after the last: %+v, %+v, %q", seed, keys, a.focus.mode, a.focus.sel, once.shown(), b.focus.mode, b.focus.sel, each.shown())
				}
				for _, d := range []*driven{once, each} {
					if d.client.focus.mode != nil {
						d.keys(r, "q")
					}
				}
				if a, b := once.term.copies(), each.term.copies(); !slices.Equal(a, b) {
					t.Fatalf("seed %d: %s at once copies %q, each after the last %q", seed, keys, a, b)
				}
			}
		}
	})
}

// On a new width what is selected goes, and the view begins with the text it did, or above it
// where there are not as many lines under it; the cursor is as many rows under that, and at
// the first width again all is where it was
func TestTheModeKeepsItsPlaceOnANewWidth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		same := 0
		for seed := range uint64(1500) {
			r := rand.New(rand.NewPCG(seed, 7))
			cols, high := 4+int(seed%9), 4+int(seed%7)
			k := flowing(r, cols, high)
			d := drive(t, eitherStrip(seed), k, r.IntN(int(k.State().History))*r.IntN(2))
			d.keys(r, "ctrl_b [ H")
			for range r.IntN(len(d.shown())) {
				d.keys(r, "j")
			}
			d.keys(r, []string{"v l", "V $"}[r.IntN(2)])
			c, s := d.client, d.client.focus
			row, before, cursor := c.focus.mode.row, d.shown(), d.placed()
			d.check = func([]string) {
				if at := d.placed(); int(s.screen.State.Cols) == d.term.w && (!at.Visible || at.Y != min(row+s.sought.above, c.height(s)-1)) {
					t.Fatalf("seed %d: at %d columns the cursor is %+v, want it on row %d and %d more", seed, d.term.w, at, row, s.sought.above)
				}
			}
			d.sizes = [][2]int{{cols + 1 + r.IntN(8), high}, {cols - 1, high}, {cols, high}}[r.IntN(2):]
			d.settle(r)
			if c.focus.mode == nil || c.focus.sel != nil || !s.screen.Held {
				t.Fatalf("seed %d: the mode is on %v, %+v selected", seed, c.focus.mode != nil, c.focus.sel)
			}
			if at := d.placed(); slices.Equal(d.shown(), before) && at.X == cursor.X && at.Y == cursor.Y {
				same++
			}
		}
		if same < 1450 {
			t.Errorf("%d modes of 1500 are where they were at their first size again", same)
		}
	})
}

// The mode begins on the program's cursor where the view shows it, else on the last line's
// first letter, with nothing selected
func TestTheModeBeginsWhereTheProgramsCursorIsShown(t *testing.T) {
	for back, want := range map[int]view.Spot{0: {Line: 107, X: 3}, 5: {Line: 107, X: 3}, 16: {Line: 107, X: 3}, 17: {Line: 106}, 50: {Line: 73}} {
		c, _ := windowed(config.Default(), 0)
		s := c.focus
		s.screen.State.CursorX, s.screen.State.CursorY = 3, 7
		c.scroll(s, back)
		served(c)
		c.focus.sel = &selection{cells: view.Selection{Start: view.Spot{Line: 100}, End: view.Spot{Line: 101}}, some: true}
		if pressed(t, c, "ctrl_b ["); c.cursor(s) != want || c.focus.sel != nil {
			t.Errorf("%d lines back the mode begins on %+v with %+v selected, want %+v and nothing", back, c.cursor(s), c.focus.sel, want)
		}
	}
	c, _ := windowed(config.Default(), 0)
	joins(c, 1, 2)
	if pressed(t, c, "ctrl_b [ ctrl_shift_f"); c.focus.mode != nil {
		t.Error("the mode begins over a session whose rows are still to come")
	}
}

// In a window made smaller the cursor is on the last row there is, and as it is made as tall
// again on the one it was on; and over a session made narrower in its last column
func TestTheModesCursorIsInASmallerWindow(t *testing.T) {
	c, d := windowed(config.Default(), 0)
	s := c.focus
	pressed(t, c, "ctrl_b [ L k")
	for _, high := range []struct{ window, row int }{{10, 8}, {2, 0}, {24, 22}, {25, 22}} {
		d.w, d.h = 80, high.window
		c.event(terminal.Event{Type: terminal.EventResize, Width: 80, Height: high.window})
		served(c)
		if at := d.placed; at.Y != high.row || !at.Visible || c.cursor(s).Line != c.first(s)+int64(high.row) {
			t.Errorf("in a window of %d rows the cursor is %+v, the mode's on line %d; want row %d", high.window, at, c.cursor(s).Line, high.row)
		}
	}
	for range 7 {
		pressed(t, c, "l")
	}
	c.handle(arrives(update(1, 9, 5, 24, make([]core.Cell, 5*24), 0)))
	if c.draw(); d.placed.X != 4 || !d.placed.Visible {
		t.Errorf("over 5 columns the cursor is %+v, want it in the last", d.placed)
	}
}

// What is selected is copied as it was as it was selected, whatever its program writes there
// since, though its lines are out of view
func TestWhatIsSelectedIsCopiedAsItWas(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(8, 3, 100)
		k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9"))
		d := drive(t, config.Default(), k, 0)
		d.keys(r, "ctrl_b [ V k k k k k k")
		d.writes = []string{"\x1b[2;1HX", "\x1b[3;1H\r\n10"}
		d.settle(r)
		d.keys(r, "k y")
		if got := d.term.copies(); len(got) != 2 || got[0] != "1 2\n3\n4\n5\n6\n7\n8\n9" {
			t.Errorf("copied %q", got)
		}
	})
}

// A view read anew as its first lines leave history begins at the oldest there is then, and
// has no row of one that is gone
func TestTheModesViewHasNoRowOfALineGone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(300) {
			r := rand.New(rand.NewPCG(seed, 9))
			k := vt.New(10, 5, 20)
			for i := range 60 {
				k.Feed(fmt.Appendf(nil, "\r\n  line %d", i))
			}
			d := drive(t, eitherStrip(seed), k, 0)
			d.check = func(rows []string) {
				if slices.Contains(rows, "") {
					t.Fatalf("seed %d: a frame on the way shows %q", seed, rows)
				}
			}
			d.keys(r, "ctrl_b [ $")
			d.writes = slices.Repeat([]string{"\r\n  more"}, 1+r.IntN(4))
			d.keys(r, "g")
			if at := d.client.cursor(d.client.focus); at.X != 2 || at.Line > int64(k.State().Lines)-20 {
				t.Fatalf("seed %d: the oldest line's first letter is gone to as lines leave, and the cursor is on %+v", seed, at)
			}
			d.writes = slices.Repeat([]string{"\r\n  more"}, 1+r.IntN(4))
			d.keys(r, "j / l i enter")
		}
	})
}

// A search may be long, and what its user presses meanwhile waits for it, but only so much
func TestTheKeysThatWaitAreBounded(t *testing.T) {
	c, _ := windowed(config.Default(), 0)
	pressed(t, c, "ctrl_shift_f a enter")
	for range 3 * queueMost {
		c.event(stroke(t, "k"))
	}
	if len(c.queue) != queueMost {
		t.Errorf("%d keys wait, want %d", len(c.queue), queueMost)
	}
	c.handle(arrives(&wire.Found{Session: 1, N: c.searches, Lines: 100}))
	if served(c); len(c.queue) > 0 || c.cursor(c.focus).Line != 0 {
		t.Errorf("answered, %d wait still, the cursor on line %d", len(c.queue), c.cursor(c.focus).Line)
	}
}

// The pointer's leave waits for a search in its turn, behind the moves that came before it:
// a link it was over then is not shown once that is answered
func TestThePointersLeaveWaitsBehindItsMoves(t *testing.T) {
	for _, leaves := range []bool{false, true} {
		c, d := windowed(config.Default(), 0)
		s := c.focus
		s.linked, s.screen.Extras, s.uris = true, slices.Repeat([]core.Extra{{Link: 1}}, len(s.screen.Cells)), map[uint32]string{1: "x://1"}
		pressed(t, c, "ctrl_shift_f a enter")
		c.event(pointer(3, 3, terminal.MouseBtnNone, terminal.MouseActionMove, 0))
		if leaves {
			c.event(terminal.Event{Type: terminal.EventMouseLeave})
		}
		c.handle(arrives(&wire.Found{Session: 1, N: c.searches, Lines: 100}))
		served(c)
		if strip, _ := stripOf(d.fake); c.focus.pane.Link != 0 == leaves || strings.Contains(strip, "x://1") == leaves {
			t.Errorf("the pointer moved over a link, then gone %v: link %d is shown, and the strip says %q", leaves, c.focus.pane.Link, strip)
		}
	}
}

// A motion over lines that do not come waits for them no longer than a frame does, and goes
// as far as the lines there are tell; a key pressed meanwhile comes after it
func TestAMotionWaitsForItsLinesNoLongerThanAFrame(t *testing.T) {
	c, _ := windowed(config.Default(), 0)
	s := c.focus
	pressed(t, c, "ctrl_b [")
	c.event(stroke(t, "g"))
	c.event(stroke(t, "j"))
	if c.draw(); c.focus.mode.goes == nil || len(c.queue) != 1 {
		t.Fatalf("the motion is under way %v, %d keys wait; want it, and one", c.focus.mode.goes != nil, len(c.queue))
	}
	for range 2 {
		c.focus.mode.since, s.since = time.Time{}, time.Time{}
		c.draw()
	}
	if got := c.cursor(s); c.focus.mode.goes != nil || len(c.queue) > 0 || got != (view.Spot{Line: 1}) {
		t.Errorf("waited so long, the cursor is on %+v, %d keys wait; want the line under the oldest", got, len(c.queue))
	}
}

// No line moves as the mode begins over a live screen, though with no row of the strip's own that
// is over one from then on, at the foot the last and at the top the first. The cursor begins on
// the program's, or beside that row where it was in it, and the line there comes into view as
// the cursor goes on to it
func TestNoLineMovesAsTheModeBegins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		for _, c := range []struct {
			seed        uint64 // of eitherStrip's
			strip, over int    // the frame's row it has, and the screen's it is over, -1 for none
			beside      int    // the screen's row beside that
			on, line    string // the key towards it, and what is written there
		}{{0, 4, -1, 0, "", ""}, {1, 3, 3, 2, "j", "12"}, {2, 0, -1, 0, "", ""}, {3, 0, 0, 1, "k", "9"}} {
			for y := range 4 {
				r, k := rand.New(rand.NewPCG(1, 1)), vt.New(8, 4, 100)
				k.Feed(fmt.Appendf(nil, "1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9\r\n10\r\n11\r\n12\x1b[%dH", y+1))
				cfg := eitherStrip(c.seed)
				d := drive(t, cfg, k, 0)
				rows := func() []string {
					frame, _ := d.term.last()
					return slices.Delete(texts(frame, 8), c.strip, c.strip+1)
				}
				before, at := rows(), d.term.placed
				if d.keys(r, "ctrl_b ["); !slices.Equal(rows(), before) {
					t.Errorf("seed %d: as the mode begins the rows %q are %q", c.seed, before, rows())
				}
				if y == c.over {
					at.Y = c.beside
				}
				if got := d.term.placed; got.X != at.X || got.Y != at.Y || !got.Visible {
					t.Errorf("seed %d: with the program's cursor on row %d the mode's is %+v, want row %d", c.seed, y, got, at.Y)
				}
				if y == c.over {
					if d.keys(r, c.on); !slices.Contains(d.shown(), c.line) {
						t.Errorf("seed %d: the cursor gone on to it, the line under the strip is not shown: %q", c.seed, d.shown())
					}
				}
				if d.keys(r, "q"); !slices.Equal(rows(), before) {
					t.Errorf("seed %d: the mode left, the rows are %q, want %q", c.seed, rows(), before)
				}
			}
		}
	})
}

// Over lines its history let go of the view shows them as long as it is there, and the
// cursor goes over them; past those it goes to the oldest there are, and never back
func TestTheCursorGoesOverLinesHistoryLetGoOf(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(8, 4, 20)
		write := func(from, to int) (s string) {
			for i := from; i < to; i++ {
				s += fmt.Sprintf("\r\n%d", i)
			}
			return s
		}
		k.Feed([]byte(write(1, 60)))
		d := drive(t, config.Default(), k, 0)
		on := func() string {
			row, _, _ := d.client.focus.screen.Row(d.client.cursor(d.client.focus).Line)
			return texts(row, 8)[0]
		}
		at := func(what, line string, shown ...string) {
			t.Helper()
			if got := on(); got != line || !slices.Equal(d.shown(), shown) {
				t.Errorf("%s: the cursor is on %q of %q, want %q of %q", what, got, d.shown(), line, shown)
			}
		}
		d.keys(r, "ctrl_b [ g L")
		d.writes = []string{write(60, 62)}
		d.settle(r)
		at("two lines gone", "39", "36", "37", "38", "39")
		d.keys(r, "k k k k")
		at("up over them", "36", "36", "37", "38", "39")
		if f := d.client.focus.pane.Mode; f.Line != 0 || f.Lines != 24 {
			t.Errorf("the strip has the cursor on line %d of %d, want 0, for one gone, of 24", f.Line, f.Lines)
		}
		d.writes = []string{write(62, 80)}
		d.settle(r)
		d.keys(r, "L")
		at("all gone", "39", "36", "37", "38", "39")
		for was, now := "39", ""; now != "56"; was = now {
			if d.keys(r, "j"); on() <= was || on() > "56" {
				t.Fatalf("a line down from %q the cursor is on %q", was, on())
			}
			now = on()
		}
		at("down past them", "56", "56", "57", "58", "59")
		d.keys(r, "k page_up")
		at("and up", "56", "56", "57", "58", "59")
	})
}

// Scrolled off its line the cursor goes to the nearest one shown, in the column it keeps to
// from line to line
func TestTheWheelKeepsTheCursorsColumn(t *testing.T) {
	cfg := config.Default()
	cfg.Pointer = config.PointerAlterm
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(12, 3, 100)
		for range 30 {
			k.Feed([]byte("\r\nabcdefgh\r\nabcdefgh\r\n中中中中"))
		}
		d := drive(t, cfg, k, 0)
		d.keys(r, "ctrl_b [ k 0 l l l j") // to a wide rune's second cell
		if c := d.client; c.focus.mode.x != 2 || c.focus.mode.col != 3 {
			t.Fatalf("the cursor is at %d, its column %d", c.focus.mode.x, c.focus.mode.col)
		}
		d.draw(d.client.event(pointer(0, 0, terminal.MouseBtnWheelUp, terminal.MouseActionPress, 0)))
		d.settle(r)
		if c := d.client; c.focus.mode.row != 2 || c.focus.mode.x != 2 {
			t.Errorf("a wheel's three lines up the cursor is on row %d, %d", c.focus.mode.row, c.focus.mode.x)
		}
		d.client.scroll(d.client.focus, 1)
		d.draw(nil)
		d.settle(r)
		if c := d.client; c.focus.mode.row != 2 || c.focus.mode.x != 3 {
			t.Errorf("a line more, over letters, the cursor is on row %d, %d; want its column, 3", c.focus.mode.row, c.focus.mode.x)
		}
	})
}

// The key that begins a selection drops one by its unit and has one by the other be by it,
// from the cell it was begun on; a match shown is none, and one begins at the cursor on it
func TestTheKeysThatSelectBeginTurnAndDrop(t *testing.T) {
	cells := func(y0, x0, y1, x1 int64) *view.Selection {
		return &view.Selection{Start: view.Spot{Line: y0, X: int(x0)}, End: view.Spot{Line: y1, X: int(x1)}}
	}
	for keys, want := range map[string]*view.Selection{
		"v": cells(110, 2, 110, 2), "V": cells(110, 0, 110, 79), "v l l": cells(110, 2, 110, 4), "V k": cells(109, 0, 110, 79),
		"v v": nil, "V V": nil, "v l v": nil, "V k k V": nil, "v l V": cells(110, 0, 110, 79), "V k v": cells(109, 2, 110, 2),
		"v k V j j j": cells(110, 0, 112, 79), "v v v": cells(110, 2, 110, 2),
		"? l enter FOUND": cells(105, 0, 105, 3), "? l enter FOUND v": cells(105, 0, 105, 0), "? l enter FOUND V k": cells(104, 0, 105, 79),
		"? l enter FOUND l": nil, "v ? l enter FOUND": cells(105, 0, 110, 2), "V ? l enter FOUND n FOUND": cells(105, 0, 110, 79),
	} {
		c, _ := windowed(config.Default(), 0)
		c.focus.screen.State.CursorX, c.focus.screen.State.CursorY = 2, 10
		pressed(t, c, "ctrl_b [")
		for part := range strings.SplitSeq(keys, "FOUND") {
			if pressed(t, c, part); c.focus.mode.out != 0 {
				c.handle(arrives(&wire.Found{Session: 1, N: c.searches, Found: true, Lines: 100, First: wire.Spot{Row: 5}, Last: wire.Spot{Row: 5, X: 3}}))
			}
		}
		switch sel := c.focus.sel; {
		case sel == nil || want == nil:
			if (sel == nil) != (want == nil) {
				t.Errorf("%s: %+v is selected, want %+v", keys, sel, want)
			}
		case sel.cells != *want:
			t.Errorf("%s: %+v is selected, want %+v", keys, sel.cells, *want)
		}
	}
}

// Whatever heights its window goes by, the mode's view and cursor are where they were once
// it is as tall as it was; on the way the view begins with the text it did, or above it where
// there are not as many lines under it, and then ends with the last, the cursor on its line
// where that is shown. What is selected goes only where the lines are numbered anew.
func TestTheModesViewIsAsItWasOnceAHeightIsUndone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		views := 0
		for seed := range uint64(2000) {
			r := rand.New(rand.NewPCG(seed, 10))
			high := 2 + r.IntN(9)
			k := scrolling(r, high)
			d := drive(t, eitherStrip(seed), k, r.IntN(int(k.State().History)+1))
			d.keys(r, "ctrl_b [ v k")
			c, s := d.client, d.client.focus
			before, cursor, sel, numbered := d.shown(), d.placed(), c.focus.sel.cells, k.State().Lines>>32
			// The core loses blank rows for good, and lines a full history has no room for
			history, lines := int(k.State().History), uint32(k.State().Lines)
			lost := func() int { return history + int(int32(uint32(k.State().Lines)-lines)) - int(k.State().History) }
			most := 0
			d.took = func() { most = max(most, lost()) }
			on := before[cursor.Y]
			for i := range 1 + r.IntN(4) {
				for range 1 + r.IntN(2) {
					d.sizes = append(d.sizes, [2]int{8, 2 - d.strip + r.IntN(20)}) // of a row but the strip's
				}
				if d.settle(r); most > 0 || slices.Contains(before, "") {
					break
				}
				_, end := s.screen.Lines()
				first, high, got, at := c.first(s), c.height(s), d.shown(), d.placed()
				if got[0] != before[0] && first+int64(high) != end || first+int64(high) > end {
					t.Fatalf("seed %d, %d rows, the size %d: the view shows %q, was %q, of lines up to %d from %d on", seed, high, i, got, before, end, first)
				}
				if rows := texts(d.rows(int(first-s.screen.Top()), high), 8); !slices.Equal(got, rows) {
					t.Fatalf("seed %d, %d rows, the size %d: the view shows %q, want %q", seed, high, i, got, rows)
				}
				if !at.Visible || got[at.Y] != on && (at.Y != high-1 || slices.Contains(got, on)) {
					t.Fatalf("seed %d, %d rows, the size %d: the cursor is %+v on %q, was on %q", seed, high, i, at, got, on)
				}
				if anew := k.State().Lines>>32 != numbered; (c.focus.sel == nil) != anew || !anew && c.focus.sel.cells != sel {
					t.Fatalf("seed %d, %d rows, the size %d: %+v is selected, was %+v, the lines numbered anew: %v", seed, high, i, c.focus.sel, sel, anew)
				}
			}
			d.sizes = [][2]int{{8, high}}
			if d.settle(r); most > 0 || slices.Contains(before, "") {
				continue
			}
			views++
			if got, at := d.shown(), d.placed(); !slices.Equal(got, before) || at.X != cursor.X || at.Y != cursor.Y {
				t.Fatalf("seed %d: the view shows %q, the cursor %+v; want %q, %+v", seed, got, at, before, cursor)
			}
		}
		if views < 1000 {
			t.Errorf("%d views of 2000 lost no row, too few to tell", views)
		}
	})
}

// A view that begins above its text, for a window made taller, stays where it is as lines
// arrive under it, and begins with the text again as the window is as tall as it was
func TestLinesUnderATallerViewDoNotMoveIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(8, 3, 100)
		k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9"))
		d := drive(t, config.Default(), k, 0)
		d.keys(r, "ctrl_b [ k")
		is := func(what string, row int, want ...string) {
			t.Helper()
			if got := d.shown(); !slices.Equal(got, want) || d.placed().Y != row {
				t.Errorf("%s the view shows %q, the cursor on row %d; want %q, row %d", what, got, d.placed().Y, want, row)
			}
		}
		d.sizes = [][2]int{{8, 5}}
		d.settle(r)
		is("made taller", 3, "5", "6", "7", "8", "9")
		d.writes = []string{"\r\n10"}
		d.settle(r)
		is("a line on", 3, "5", "6", "7", "8", "9")
		d.sizes = [][2]int{{8, 3}}
		d.settle(r)
		is("as tall as it was", 1, "7", "8", "9")
	})
}

// Rows that come once a frame waited for them no longer are drawn as they come. An answer
// that brings none of those asked for is asked for no more, and what goes on over them, a
// line selected or a copy of it, is as far as those there tell.
func TestLinesThatComeLateOrNever(t *testing.T) {
	c, d := windowed(config.Default(), 0)
	s := c.focus
	pressed(t, c, "ctrl_b [")
	c.event(stroke(t, "g"))
	c.draw()
	said(c)
	c.focus.mode.since, s.since = time.Time{}, time.Time{}
	c.draw()
	if frame, _ := d.last(); texts(frame, 80)[0] != "" {
		t.Fatalf("lines not come yet are shown as %q", texts(frame, 80)[:2])
	}
	c.handle(arrives(numbered{cols: 80, rows: 24, lines: 100, held: 100}.answer(&wire.History{Session: 1, Row: -100, N: 60}, 100)))
	c.draw()
	if frame, _ := d.last(); texts(frame, 80)[0] != "line 0" {
		t.Errorf("come late, they are shown as %q", texts(frame, 80)[:2])
	}

	c, d = windowed(config.Default(), 0)
	s = c.focus
	cells := make([]core.Cell, 80*24)
	copy(cells, text(80, "the end of a line"))
	wrapped := update(1, 9, 80, 24, cells, 0)
	wrapped.State.Lines, wrapped.State.History = 100, 100
	c.handle(arrives(wrapped))
	c.draw()
	said(c)
	asks := 0
	c.event(prefix)
	for _, key := range strings.Fields("[ H V y") {
		c.event(stroke(t, key))
		for range 10 {
			c.draw()
			for _, m := range said(c) {
				if m.Type() == wire.TypeHistory {
					asks++
					c.handle(arrives(&wire.Rows{Session: 1, Row: -100, Cols: 80, Lines: 100}))
				}
			}
		}
	}
	d.awaitCopy(t, terminal.SelectionPrimary, "the end of a line")
	d.awaitCopy(t, terminal.SelectionClipboard, "the end of a line")
	if asks == 0 || asks > 8 || c.focus.mode != nil {
		t.Errorf("lines that never come are asked for %d times, and the mode is on %v", asks, c.focus.mode != nil)
	}

	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(4, 4, 3*askRows)
		k.Feed([]byte(strings.Repeat("x\r\n", 2*askRows)))
		d := drive(t, config.Default(), k, 0)
		d.keys(r, "ctrl_b [ G V g") // more lines than are kept for a selection
		c := d.client
		for _, key := range []string{"L", "page_down", "y"} {
			asks := 0
			c.event(stroke(t, key))
			for range 10 {
				c.draw()
				for _, m := range said(c) {
					if m.Type() == wire.TypeHistory { // answered by a line of none of those
						asks++
						c.handle(arrives(&wire.Rows{Session: 1, Row: -1, Cols: 4, Lines: k.State().Lines, Cells: make([]core.Cell, 4)}))
					}
				}
			}
			time.Sleep(time.Second)
			c.draw()
			if want := map[string]int{"L": 0, "page_down": 1, "y": 1}[key]; asks != want || c.focus.mode == nil {
				t.Errorf("%s over lines that do not come asks for them %d times, want %d, and the mode is on %v", key, asks, want, c.focus.mode != nil)
			}
		}
	})
}

// Over a line of more rows than are looked through a motion goes that far and no further, and
// asks for the rows in few parts
func TestAMotionGoesOnlySoFarOverALine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := rand.New(rand.NewPCG(1, 1))
		k := vt.New(4, 4, 2*seekRows)
		k.Feed([]byte("top\r\n" + strings.Repeat("abcd", seekRows+2*askRows) + "\r\nend"))
		d := drive(t, config.Default(), k, 0)
		c, s := d.client, d.client.focus
		d.keys(r, "ctrl_b [ k")
		from := c.cursor(s).Line
		asks := 0
		d.took = func() { asks++ }
		d.keys(r, "0")
		if to := c.cursor(s).Line; from-to < seekRows/2 || from-to > seekRows+askRows || asks > 20 {
			t.Errorf("the start of a line of %d rows is looked for as far as %d back, the rows asked for %d times", seekRows+2*askRows, from-to, asks)
		}
	})
}
