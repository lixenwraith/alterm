package view

import (
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// screenOf is h's screen as a client keeps it, with its history's lines from lo up to hi
func screenOf(h held, lo, hi int64) *Screen {
	rows := h.n - h.history
	s := &Screen{State: core.State{Cols: int32(h.cols), Rows: int32(rows), History: int32(h.history), Lines: uint64(h.history)},
		Cells: h.cells[h.history*h.cols:], Wraps: make([]uint64, (rows+63)>>6)}
	for y := range rows {
		if h.on(h.history + y) {
			s.Wraps[y>>6] |= 1 << (y & 63)
		}
	}
	s.History.First = lo
	for y := int(lo); y < min(int(hi), h.history); y++ {
		s.History.Lines = append(s.History.Lines, Line{Cells: h.cells[y*h.cols : (y+1)*h.cols], Wraps: h.on(y)})
	}
	return s
}

// flat is a cell of a session's, a wide rune's pair one, in the order they are read
type flat struct {
	at    Spot
	class rune
	joins bool // it follows the one before in the same line
}

func flatten(h held) (all []flat) {
	for y := range h.n {
		row := h.cells[y*h.cols : (y+1)*h.cols]
		for x := range row {
			if row[x].Attrs&terminal.AttrSpacer == 0 {
				all = append(all, flat{Spot{int64(y), x}, classAt(row, x), x > 0 || y > 0 && h.on(y-1)})
			}
		}
	}
	return all
}

// Each motion goes where a plain reading of every cell says, a word begun wherever a class
// of cells or a line does; and over the lines around it alone, asking for those it lacks one
// after another, it comes to the same
func TestAMotionGoesWhereEveryCellSays(t *testing.T) {
	begins := func(all []flat, i int) bool {
		return all[i].class != ' ' && (!all[i].joins || all[i-1].class != all[i].class)
	}
	ends := func(all []flat, i int) bool {
		return all[i].class != ' ' && (i+1 == len(all) || !all[i+1].joins || all[i+1].class != all[i].class)
	}
	line := func(all []flat, i int) (from, to int) { // the cells of i's line
		for from = i; all[from].joins; from-- {
		}
		for to = i + 1; to < len(all) && all[to].joins; to++ {
		}
		return from, to
	}
	next := func(is func([]flat, int) bool, d int) func([]flat, held, int) int {
		return func(all []flat, _ held, i int) int {
			for j := i + d; j >= 0 && j < len(all); j += d {
				if is(all, j) {
					return j
				}
			}
			return i
		}
	}
	motions := []struct {
		name string
		goes Motion
		want func(all []flat, h held, i int) int
	}{
		{"left", Left, func(all []flat, _ held, i int) int {
			if all[i].joins {
				return i - 1
			}
			return i
		}},
		{"right", Right, func(all []flat, _ held, i int) int {
			if i+1 < len(all) && all[i+1].joins {
				return i + 1
			}
			return i
		}},
		{"word forth", WordForth, next(begins, 1)}, {"word back", WordBack, next(begins, -1)}, {"word end", WordEnd, next(ends, 1)},
		{"line start", LineStart, func(all []flat, _ held, i int) int { from, _ := line(all, i); return from }},
		{"line first", LineFirst, func(all []flat, _ held, i int) int {
			from, to := line(all, i)
			for j := from; j < to; j++ {
				if all[j].class != ' ' {
					return j
				}
			}
			return from
		}},
		{"line end", LineEnd, func(all []flat, h held, i int) int {
			_, to := line(all, i)
			last := to - 1 // the last rune of its last row, or that row's first cell
			for ; all[last].at.X > 0 && h.cells[int(all[last].at.Line)*h.cols+all[last].at.X].Rune == 0; last-- {
			}
			return last
		}},
		{"row first", RowFirst, func(all []flat, _ held, i int) int {
			from := slices.IndexFunc(all, func(c flat) bool { return c.at.Line == all[i].at.Line })
			for j := from; j < len(all) && all[j].at.Line == all[i].at.Line; j++ {
				if all[j].class != ' ' {
					return j
				}
			}
			return from
		}},
	}
	moved := 0
	for seed := range uint64(20000) {
		r := rand.New(rand.NewPCG(seed, 2))
		h := randomLines(r)
		all := flatten(h)
		i, m := r.IntN(len(all)), motions[r.IntN(len(motions))]
		p, want := all[i].at, all[m.want(all, h, i)].at
		if got, _, short := m.goes(screenOf(h, 0, int64(h.history)), p); got != want || short {
			t.Fatalf("seed %d: %s from %+v: %+v, short %v, want %+v", seed, m.name, p, got, short, want)
		}
		if got := want; got != p {
			moved++
		}
		lo, hi := p.Line-int64(r.IntN(3)), p.Line+1+int64(r.IntN(3))
		for asks := 0; ; asks++ {
			lo, hi = max(lo, 0), max(hi, lo)
			got, lacks, short := m.goes(screenOf(h, lo, hi), p)
			if !short {
				if got != want {
					t.Fatalf("seed %d: %s from %+v over lines %d to %d: %+v, want %+v", seed, m.name, p, lo, hi, got, want)
				}
				break
			}
			if lacks >= lo && lacks < hi || lacks < 0 || lacks >= int64(h.n) || asks > h.n {
				t.Fatalf("seed %d: %s from %+v lacks line %d, of %d, given %d to %d", seed, m.name, p, lacks, h.n, lo, hi)
			}
			lo, hi = min(lo, lacks), max(hi, lacks+1)
		}
	}
	if moved < 10000 {
		t.Errorf("%d motions moved: the lines hold too little", moved)
	}
}

// The cells that a line's text is in are gone over to the last, over rows that wrap and wide runes and as far as the
// lines held tell, and where another text is there to the cell named for that
func TestALinesTextIsGoneOver(t *testing.T) {
	over, other := 0, Spot{Line: -9}
	const seeds = 20000
	for seed := range uint64(seeds) {
		r := rand.New(rand.NewPCG(seed, 5))
		h := randomLines(r)
		all := flatten(h)
		i := r.IntN(len(all))
		end := i + 1
		for end < len(all) && all[end].joins {
			end++
		}
		j := i + r.IntN(end-i)
		if all[j].class == ' ' {
			continue
		}
		s := screenOf(h, 0, int64(h.history))
		text := Text(s, Selection{Start: all[i].at, End: all[j].at})
		got, _, short := Along(text, other)(s, all[i].at)
		if got == all[j].at {
			over++
		} else if got != other || short {
			t.Fatalf("seed %d: %q from %+v ends at %+v, short %v, want %+v", seed, text, all[i].at, got, short, all[j].at)
		}
		if to, _, _ := Along(text+"~", other)(s, all[i].at); to != other {
			t.Fatalf("seed %d: %q is found from %+v to %+v", seed, text+"~", all[i].at, to)
		}
		if _, lacks, short := Along(text, other)(screenOf(h, all[i].at.Line, all[i].at.Line+1), all[i].at); short && lacks != all[i].at.Line+1 {
			t.Fatalf("seed %d: %q from %+v lacks line %d", seed, text, all[i].at, lacks)
		}
	}
	if over < seeds/3 {
		t.Errorf("%d texts alone were gone over", over)
	}
}
