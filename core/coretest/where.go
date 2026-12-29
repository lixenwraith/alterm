package coretest

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// where asks a core for a cell of the rows as they were numbered, rows rows at a time, until it answers
func where(k core.Core, lines uint64, y, x, rows int) (at core.Place, is uint8) {
	for is = core.WhereMore; is == core.WhereMore; {
		at, is = k.Where(lines, y, x, rows)
	}
	return at, is
}

// spotted is a cell of the main screen or of history as its rows were numbered once, by the link that is
// its own, and how it holds: for good in history, else until the program writes again
type spotted struct {
	core.Place
	lines     uint64
	link      uint32
	held      bool
	forgotten bool // the core may know nothing of it any more
}

// ownPlaces is where each link's cell is, the last of history and of the main screen, whichever screen shows
func ownPlaces(k core.Core) (at map[uint32]core.Place, wraps func(y int) bool) {
	st := k.State()
	above := backOf(k, -int(st.History), int(st.History))
	from := 0
	if st.Modes&core.ModeAltScreen != 0 {
		from = core.Behind
	}
	main := backOf(k, from, int(st.Rows))
	at = map[uint32]core.Place{}
	cells := append(slices.Clip(above.cells), main.cells...)
	for i, e := range append(slices.Clip(above.extras), main.extras...) {
		if e.Link != 0 && cells[i].Attrs&terminal.AttrSpacer == 0 {
			at[e.Link] = core.Place{Y: int32(i/int(st.Cols)) - st.History, X: int32(i % int(st.Cols))}
		}
	}
	return at, func(y int) bool {
		if y >= 0 {
			return main.wraps[y>>6]>>(y&63)&1 != 0
		}
		y += int(st.History)
		return above.wraps[y>>6]>>(y&63)&1 != 0
	}
}

// follows holds a core to tell where a new width has taken each cell there was, through any commands,
// resizes, scrolls and saves: the one that has its link now. It may not know that of the oldest line it
// holds, whose start history let go of, and of as many behind it as were the screen's when all above was
// let go of; of one from before the last 64 widths, before ED 3 or a width of one column; and it is not
// asked of a row that was the screen's once a program wrote again.
func follows(t *testing.T, new New) {
	seeds := uint64(300)
	if n, err := strconv.ParseUint(os.Getenv("ALTERM_TEST_SEEDS"), 10, 64); err == nil {
		seeds = n
	}
	edits := []string{"\x1b[%n;%nH", "\x1b[%nA", "\x1b[%nC", "\x1b[%nP", "\x1b[%nX", "\x1b[%nL", "\x1b[%nM", "\x1b[%nS", "\x1b[%nT", "\x1b[%n@", "\x1b[J", "\x1b[1J", "\x1b[2J",
		"\x1b[K", "\x1b[1K", "\x1b[2K", "\x1b[%n;%nr", "\x1b[r", "\x1b[?47h", "\x1b[?47l", "\x1b[?1049h", "\x1b[?1049l", "\x1bM", "\x1bD", "\x1b7", "\x1b8", "\r", "\x1bc"}
	found, unknown := 0, 0
	for seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 64))
		cols, rows, history := 2+r.IntN(20), 1+r.IntN(8), []int{0, 5, 60, 500}[r.IntN(4)]
		k, all, edited, uri := new(cols, rows, history), "", r.IntN(3) > 0, 0
		var spots []spotted
		tallest := 0
		feed := func(in string) {
			k.Feed([]byte(in))
			all += in
			spots = slices.DeleteFunc(spots, func(s spotted) bool { return !s.held })
		}
		line := func(cells int) (in string) {
			for range cells {
				uri++
				in += "\x1b]8;;" + strconv.Itoa(uri) + "\a" + []string{"x", "x", "x", "字"}[r.IntN(4)]
			}
			return in + "\x1b]8;;\a"
		}
		for range 20 + r.IntN(40) {
			switch n := r.IntN(20); {
			case n < 10:
				in := ""
				for range 1 + r.IntN(6) {
					in += line(r.IntN(1+r.IntN(3*cols))) + "\r\n"
				}
				feed(in)
			case n < 13 && edited:
				w := edits[r.IntN(len(edits))]
				for strings.Contains(w, "%n") {
					w = strings.Replace(w, "%n", strconv.Itoa(1+r.IntN(max(rows, 1+r.IntN(cols)))), 1)
				}
				feed(w)
			case n < 14 && edited && r.IntN(4) == 0:
				feed("\x1b[3J")
				for i := range spots {
					spots[i].forgotten = true
				}
			case n < 18:
				if r.IntN(4) > 0 {
					cols = max(cols+r.IntN(17)-8, 2)
				}
				if r.IntN(60) == 0 {
					cols = 1
				}
				if r.IntN(2) > 0 {
					rows = max(rows+r.IntN(9)-4, 1)
				}
				k.Resize(cols, rows)
				all += fmt.Sprintf("<%d by %d>", cols, rows)
				for i := range spots {
					spots[i].forgotten = spots[i].forgotten || cols == 1
				}
			case n == 18:
				k = made(t, new, save(t, k, []byte(all)), []byte(all))
				all += "<saved>"
			}
			st := k.State()
			now, wraps := ownPlaces(k)
			for link := range uint32(uri + 1) {
				if at, ok := now[link]; ok && len(spots) < 60 && r.IntN(1+len(now)/8) == 0 {
					spots = append(spots, spotted{Place: at, lines: st.Lines, link: link})
				}
			}
			tallest = max(tallest, rows)
			oldest := -int(st.History) // the last row of the oldest line, and of as many as a screen had
			for n := 0; oldest+1 < int(st.Rows) && (n < tallest || wraps(oldest)); oldest++ {
				if !wraps(oldest) {
					n++
				}
			}
			within := r.IntN(3) == 0
			for i := range spots {
				s := &spots[i]
				want, there := now[s.link]
				s.held = there && want.Y < 0 // what a resize brought to the screen is the program's again
				if within {                  // a look that the program writes on within
					k.Where(s.lines, int(s.Y), int(s.X), 1+r.IntN(9))
					continue
				}
				got, is := where(k, s.lines, int(s.Y), int(s.X), 1+r.IntN(40))
				switch {
				case !there:
				case is == core.WhereFound && got != want:
					t.Fatalf("seed %d: %q leaves the cell that was at %v of lines %#x at %v, and it is told at %v", seed, all, s.Place, s.lines, want, got)
				case is == core.WhereFound:
					found++
				case !s.forgotten && int(want.Y) > oldest && st.Lines>>32-s.lines>>32 <= 64:
					t.Fatalf("seed %d: %q leaves the cell that was at %v of lines %#x at %v, of which nothing is known", seed, all, s.Place, s.lines, want)
				default:
					unknown++
				}
			}
			spots = slices.DeleteFunc(spots, func(s spotted) bool { _, there := now[s.link]; return !there || r.IntN(40) == 0 })
		}
	}
	if t.Logf("%d cells are found, and nothing known of %d", found, unknown); found < 5*unknown {
		t.Errorf("%d cells are found, and nothing known of %d", found, unknown)
	}
}
