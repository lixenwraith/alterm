package client

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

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
		if sel, ok := q.Read(d.rows(int(first-top), n), int(st.Cols), first, d.core.Wraps(nil, int(first-top), n)); ok {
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

// whole is the session's screen with every line of the core's kept, as the client's state has it
func (d *driven) whole() *view.Screen {
	st, k := d.client.shown().screen.State, d.core.State()
	s := &view.Screen{State: st, Held: true}
	up, _ := view.Since(st.Lines, k.Lines)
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
	for k := range moves {
		spelled = append(spelled, k)
	}
	slices.Sort(spelled)
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(400) {
			r := rand.New(rand.NewPCG(seed, 3))
			cols, high := 3+r.IntN(20), 1+r.IntN(9)
			k := lettered(r, cols, high)
			d := drive(t, config.Default(), k, r.IntN(int(k.State().History)+1))
			d.keys(r, "ctrl_b [")
			c, s := d.client, d.client.shown()
			if c.mode == nil {
				t.Fatal("the mode is not entered")
			}
			was, col := c.cursor(s), c.mode.x
			for step := range 40 {
				key := spelled[r.IntN(len(spelled))]
				names := strings.Fields(key)
				name := names[r.IntN(len(names))]
				for range r.IntN(3) * r.IntN(2) {
					d.writes = append(d.writes, "\r\n"+strings.Repeat(string(rune('a'+r.IntN(26))), r.IntN(cols)))
				}
				h, first, whole := c.height(s), c.first(s), d.whole()
				want := moves[key](whole, was, col, first, h)
				d.keys(r, name)
				if got := c.cursor(s); got != want {
					t.Fatalf("seed %d, step %d: %s from %+v, of lines from %d on shown: to %+v, want %+v", seed, step, name, was, first, got, want)
				}
				was = want
				if by := key == "k up" || key == "j down" || strings.HasPrefix(key, "ctrl_u") || strings.HasPrefix(key, "ctrl_d") || strings.Contains(key, "page_"); !by {
					col = want.X
				}
				at := d.term.placed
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
			d := drive(t, config.Default(), k, r.IntN(int(st.History)+1))
			d.keys(r, "ctrl_b [")
			before, cursor := d.shown(), d.term.placed
			d.check = func(rows []string) {
				if !slices.Equal(rows, before) || d.term.placed != cursor {
					t.Fatalf("seed %d: the view shows %q, the cursor %+v; as it was entered %q, %+v", seed, rows, d.term.placed, before, cursor)
				}
			}
			for range 1 + r.IntN(10) {
				d.writes = append(d.writes, scribbles(r, 8, int(st.Rows)))
			}
			d.settle(r)
			d.check(d.shown())
			d.check = func([]string) {}
			d.keys(r, "q")
			if got, want := d.shown(), texts(d.rows(0, int(st.Rows)), 8); !slices.Equal(got, want) || d.client.mode != nil {
				t.Fatalf("seed %d: left, the view shows %q, want the live screen, %q", seed, got, want)
			}
			if h := d.client.shown().screen.History; len(h.Lines) > 0 {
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
		"G":                 {"7", "X", "9"},
		"g G":               {"7", "X", "9"},
	} {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(1, 1))
			k := vt.New(8, 3, 100)
			k.Feed([]byte("1\r\n2\r\n3\r\n4\r\n5\r\n6\r\n7\r\n8\r\n9"))
			d := drive(t, config.Default(), k, 0)
			d.keys(r, "ctrl_b [")
			d.writes = []string{"\x1b[2;1HX"}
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

// goTo takes the mode's cursor to a cell of the view by its keys for a cell and a line, or to
// the wide rune's cell where that is its spacer
func (d *driven) goTo(r *rand.Rand, row, x int) {
	d.t.Helper()
	c, s := d.client, d.client.shown()
	for c.mode.row != row {
		d.keys(r, map[bool]string{true: "j", false: "k"}[c.mode.row < row])
	}
	to, _, _ := view.On(&s.screen, view.Spot{Line: c.first(s) + int64(row), X: x})
	for c.cursor(s) != to {
		d.keys(r, map[bool]string{true: "l", false: "h"}[c.mode.x < to.X])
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
	cfg := config.Default()
	cfg.Pointer = config.PointerAlterm
	synctest.Test(t, func(t *testing.T) {
		for seed := range uint64(1500) {
			r := rand.New(rand.NewPCG(seed, 5))
			cols, high := 4+int(seed%9), 3+int(seed%7)
			k := lettered(r, cols, high)
			back := r.IntN(min(int(k.State().History), 300) + 1)
			byKeys, byPointer := drive(t, cfg, k, back), drive(t, cfg, k, back)
			byKeys.keys(r, "ctrl_b [")
			y0, x0, y1, x1 := r.IntN(high), r.IntN(cols), r.IntN(high), r.IntN(cols)
			byKeys.goTo(r, y0, x0)
			x0 = byKeys.client.mode.x // a wide rune's cell where that is its spacer
			key, presses := "v", 1
			if r.IntN(2) == 0 {
				key, presses = "V", 3
			}
			byKeys.keys(r, key)
			byKeys.goTo(r, y1, x1)
			x1 = byKeys.client.mode.x
			if presses == 1 && y0 == y1 && x0 == x1 {
				continue // of which a press alone selects nothing
			}
			at := func(x, y int, a terminal.MouseAction) {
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
			if got, want := byKeys.client.sel.cells, byPointer.client.sel.cells; got != want {
				t.Fatalf("seed %d: by %s from %d,%d to %d,%d of a view of %d by %d the cells %+v, by the pointer %+v", seed, key, x0, y0, x1, y1, cols, high, got, want)
			}
			byKeys.keys(r, "y")
			text := strings.TrimPrefix(byPointer.term.copies()[0], "1 ")
			if copies := byKeys.term.copies(); !slices.Equal(copies, []string{"1 " + text, "0 " + text}) || byKeys.client.mode != nil {
				t.Fatalf("seed %d: copied by keys %q, in the mode %v; by the pointer %q", seed, copies, byKeys.client.mode != nil, text)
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
		if n := len(d.client.shown().screen.History.Lines); n > 100 {
			t.Errorf("%d lines are kept, of a selection of %d", n, k.State().History)
		}
		textMost = 1000
		if d.keys(r, "y"); d.client.mode == nil || d.client.sel == nil || d.client.message != notCopied || len(d.term.copied) > 0 {
			t.Errorf("too long a selection: the strip says %q, copied %d times, the mode goes on: %v", d.client.message, len(d.term.copied), d.client.mode != nil)
		}
		textMost = 1 << 20
		d.keys(r, "y")
		if got := d.term.copies(); len(got) != 2 || got[1] != "0 "+want.String() || d.client.mode != nil {
			t.Errorf("copied %d texts, want the %d bytes of all lines to both selections", len(got), want.Len())
		}
	})
}
