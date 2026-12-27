package vt

import (
	"cmp"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// cellCore is a core that keeps every row as cells, for the packed ones to be held to: the rows
// of its screens are made cells behind each byte, the lines that leave lie in past, and a resize
// of the main screen is its own, cell by cell as doc/core.md has it
type cellCore struct {
	*VT
	past *cellRows
}

// cellRow is a row kept as cells, cols of them and as many extras, and a shell's marks by column
type cellRow struct {
	cells         []core.Cell
	extras        []core.Extra
	wraps, padded bool
	marks         []mark
}

// sign puts mark m at column x of the row, over one of its kind there
func (k *cellRow) sign(m mark, x int) {
	m.line, m.x = 0, uint16(x)
	k.marks = append(slices.DeleteFunc(k.marks, func(o mark) bool { return o.x == m.x && o.kind() == m.kind() }), m)
}

// cellRows is history as rows of cells, the oldest first, most at most
type cellRows struct {
	v    *VT
	rows []cellRow
	most int
}

func newCells(cols, rows, history int) *cellCore {
	v := New(cols, rows, 0)
	c := &cellCore{v, &cellRows{v: v, most: history}}
	v.past = c.past
	return c
}

// row is row r of the pool as it is
func (h *cellRows) row(r int32) cellRow {
	s, k := &h.v.slots[r], cellRow{cells: slices.Clone(h.v.cellsOf(r)[:h.v.cols]), extras: make([]core.Extra, h.v.cols)}
	if s.plane != 0 {
		copy(k.extras, h.v.extraRow(r))
	}
	k.wraps, k.padded = s.ends != 0, s.ends&markPadded != 0
	return k
}

// signed is row r of the pool, the main screen's row y, with its marks
func (h *cellRows) signed(r int32, y int) cellRow {
	k := h.row(r)
	for _, m := range h.v.marksOf[0] {
		if m.line == uint32(h.v.lines)+uint32(y) {
			k.sign(m, int(m.x))
		}
	}
	return k
}

func (h *cellRows) keep(r int32) {
	h.rows = append(h.rows, h.signed(r, -1))
	h.rows = h.rows[max(len(h.rows)-h.most, 0):]
}

func (h *cellRows) unwrap() {
	if n := len(h.rows); n > 0 {
		h.rows[n-1].wraps = false
	}
}

func (h *cellRows) clear() { h.rows = nil }

func (c *cellCore) Feed(p []byte) {
	for i := range p {
		c.VT.Feed(p[i : i+1])
		for _, r := range slices.Concat(c.screens[0], c.screens[1]) {
			c.cellsOf(r)
		}
	}
}

// held is line y of history, counted back from -1, and whether there is one
func (c *cellCore) held(y int) (cellRow, bool) {
	if n := len(c.past.rows); y < 0 && y >= -n {
		return c.past.rows[n+y], true
	}
	return cellRow{}, false
}

func (c *cellCore) Rows(dst []core.Cell, y, n int) {
	for i := range n {
		if k, ok := c.held(y + i); ok {
			copy(dst[i*c.cols:], k.cells)
		} else {
			c.VT.Rows(dst[i*c.cols:(i+1)*c.cols], y+i, 1)
		}
	}
}

func (c *cellCore) Extras(dst []core.Extra, y, n int) {
	for i := range n {
		out := dst[i*c.cols : (i+1)*c.cols]
		if k, ok := c.held(y + i); ok {
			for x := range copy(out, k.extras) {
				out[x].Kind &^= guarded
			}
		} else {
			c.VT.Extras(out, y+i, 1)
		}
	}
}

func (c *cellCore) Wraps(dst []uint64, y, n int) []uint64 {
	dst = c.VT.Wraps(dst, y, n)
	for i := range n {
		if k, ok := c.held(y + i); ok && k.wraps {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

// Mark looks through history's rows, and leaves the screen's marks to VT
func (c *cellCore) Mark(kind uint8, y, x int, back bool) (at core.Mark, ok bool) {
	if back {
		if at, ok = c.VT.Mark(kind, y, x, back); ok {
			return at, ok
		}
	}
	for r, k := range c.past.rows {
		for _, m := range k.marks {
			f := core.Mark{Y: int32(r - len(c.past.rows)), X: int32(m.x), Status: int32(m.what>>kindBits) - 1}
			ahead, here := int(f.Y) < y || int(f.Y) == y && int(f.X) < x, int(f.Y) == y && int(f.X) == x
			nearer := !ok || (f.Y > at.Y || f.Y == at.Y && f.X > at.X) == back
			if m.kind() == kind && !here && ahead == back && nearer {
				at, ok = f, true
			}
		}
	}
	if !back && !ok {
		return c.VT.Mark(kind, y, x, back)
	}
	return at, ok
}

func (c *cellCore) State() core.State {
	st := c.VT.State()
	st.History = int32(len(c.past.rows))
	return st
}

// Resize leaves the alternate screen and what the two share to VT, and puts the main one's rows
// in the place of those it has then
func (c *cellCore) Resize(cols, rows int) {
	v := c.VT
	if cols == v.cols && rows == v.rows {
		return
	}
	cur := &v.cursor
	if v.alt == 1 {
		cur = &v.saved[0] // what leaving the alternate screen puts back
	}
	m := mainScreen{rows: c.past.rows, held: len(c.past.rows), most: c.past.most, cols: v.cols, x: cur.x, y: min(cur.y, v.rows-1),
		pending: cur.wrapNext && cur.x == v.cols-1, lines: v.lines, cleared: v.cleared, lost: v.lost, foot: v.foot, scrolled: v.scrolled}
	for y, r := range v.screens[0] {
		m.rows = append(m.rows, c.past.signed(r, y))
	}
	v.past = nil
	v.Resize(cols, rows)
	v.past = c.past
	if m.cols == cols {
		m.heighten(rows)
	} else {
		m.reflow(cols, rows)
	}
	c.past.rows = m.rows[:m.held]
	for y, r := range v.screens[0] {
		k, s := m.rows[m.held+y], &v.slots[r]
		v.unplane(r)
		copy(v.cellsOf(r), k.cells)
		if s.n, s.pairs, s.ends = int32(cols), true, 0; k.wraps {
			s.ends = markWraps
		}
		if k.wraps && k.padded {
			s.ends |= markPadded
		}
		if slices.ContainsFunc(k.extras, func(e core.Extra) bool { return e != core.Extra{} }) {
			copy(v.extraRow(r), k.extras)
		}
	}
	cur.x, cur.y, cur.wrapNext = m.x, m.y, m.pending
	v.lines, v.cleared, v.lost, v.foot, v.scrolled = m.lines, m.cleared, m.lost, m.foot, m.scrolled
	v.marksOf[0] = nil
	for y, k := range m.rows[m.held:] {
		for _, m := range k.marks {
			m.line = uint32(v.lines) + uint32(y)
			v.marksOf[0] = append(v.marksOf[0], m)
		}
	}
	v.marksOf[0] = tidy(v.marksOf[0], uint32(v.lines)) // in order
}

// mainScreen is the main screen and the lines above it as one run of rows, the first held of
// them history's, with the cursor on the screen and what a resize goes by
type mainScreen struct {
	rows                       []cellRow
	held, most, cols           int
	x, y                       int
	pending                    bool
	lines, cleared, lost, foot uint64
	scrolled                   int
}

func blankCells(cols int) cellRow {
	k := cellRow{cells: make([]core.Cell, cols), extras: make([]core.Extra, cols)}
	clearCells(k.cells)
	return k
}

// blank is whether the row holds no rune
func (k cellRow) blank() bool {
	return !slices.ContainsFunc(k.cells, func(c core.Cell) bool { return c.Rune != 0 })
}

// stays is how many rows, history's and the screen's, a screen of rows leaves: it loses those
// below the cursor's first
func (m *mainScreen) stays(rows int) int { return min(len(m.rows), m.held+max(rows, m.y+1)) }

func (m *mainScreen) heighten(rows int) {
	if n, height := m.stays(rows), len(m.rows)-m.held; n < len(m.rows) {
		m.lost, m.foot = m.lines, max(m.foot, m.lines+uint64(height))
		m.rows = m.rows[:n]
	}
	for len(m.rows)-m.held > rows {
		m.held, m.lines, m.scrolled, m.y = m.held+1, m.lines+1, m.scrolled+1, m.y-1
	}
	if over := m.held - m.most; over > 0 {
		m.rows, m.held = m.rows[over:], m.most
	}
	// The screen's end stays where it was, or where it was before it lost rows: above that as
	// many lines come back as there are, none from before an erase
	end := int64(m.lines) + int64(len(m.rows)-m.held)
	top := min(max(end-int64(rows), int64(m.lost)), max(end, int64(m.foot))-int64(rows))
	if back := int(int64(m.lines) - max(top, int64(m.cleared), int64(m.lines)-int64(m.held))); back > 0 {
		m.held, m.y, m.scrolled, m.lines = m.held-back, m.y+back, 0, m.lines-uint64(back)
		m.lost = min(m.lost, m.lines)
		for _, p := range []*uint64{&m.lines, &m.cleared, &m.lost, &m.foot} {
			*p += anew
		}
	}
	for len(m.rows)-m.held < rows {
		m.rows = append(m.rows, blankCells(m.cols))
	}
}

func (m *mainScreen) reflow(cols, rows int) {
	var out []cellRow
	now, col := blankCells(cols), 0 // the row begun, and its cells
	end := func(wraps, padded bool) {
		now.wraps, now.padded = wraps, padded
		out, now, col = append(out, now), blankCells(cols), 0
	}
	stay, part, on := m.stays(rows), m.held-int(m.lines-m.cleared), m.held+m.y
	kept, parted, row, x, pending := 0, 0, -1, 0, false // the new rows ahead of stay and of part, and the cursor's place
	for i := 0; i < len(m.rows); i++ {
		last := i
		for last+1 < len(m.rows) && m.rows[last].wraps {
			last++
		}
		for ; last > i && m.rows[last].blank(); last-- {
			m.rows[last-1].wraps = false // under the line's last rune, a line of its own
			m.rows[last].wraps = false
		}
		was := -1      // the cells of the line ahead of the cursor's, once its row comes
		var due []mark // the marks to come, and as many cells ahead of each
		var ahead []int
		sign := func(cell int) { // those that stand before that cell of the line
			for ; len(due) > 0 && ahead[0] <= cell; due, ahead = due[1:], ahead[1:] {
				now.sign(due[0], col)
			}
		}
		for at := 0; ; i++ {
			if i == part {
				parted = len(out)
			}
			if i == stay {
				kept = len(out) + min(col, 1)
			}
			k := m.rows[i]
			n := m.cols
			if c := k.cells[n-1]; i < last && k.padded && c.Rune == 0 && c.Attrs&terminal.AttrSpacer == 0 && m.rows[i+1].cells[0].Attrs&terminal.AttrWide != 0 {
				n--
			}
			for i == last && n > 0 && k.cells[n-1].Rune == 0 && k.cells[n-1].Attrs&terminal.AttrSpacer == 0 {
				n--
			}
			if i == on {
				if was = at + min(m.x, n); m.pending {
					was = at + n
				}
			}
			slices.SortStableFunc(k.marks, func(a, b mark) int { return cmp.Compare(a.x, b.x) })
			for _, m := range k.marks {
				due, ahead = append(due, m), append(ahead, at+min(int(m.x), n))
			}
			for from := 0; from < n; {
				w := 1
				if k.cells[from].Attrs&terminal.AttrWide != 0 {
					w = 2
				}
				if w <= cols { // no row holds a pair at one column
					if col+w > cols {
						end(true, true)
					}
					if was >= at && was < at+w {
						row, x = len(out), col+was-at
					}
					sign(at)
					copy(now.cells[col:], k.cells[from:from+w])
					copy(now.extras[col:], k.extras[from:from+w])
					if col++; w == 2 { // a mark may stand in the middle of a pair
						sign(at + 1)
						col++
					}
				}
				from, at = from+w, at+w
				if col == cols && (from < n || i < last) {
					end(true, false)
				}
			}
			if i == last {
				break
			}
		}
		sign(math.MaxInt)
		if was >= 0 && row < 0 { // past the line's text
			if row, x = len(out), col; col == cols {
				x, pending = cols-1, true
			}
		}
		end(false, false)
	}
	if stay == len(m.rows) {
		kept = len(out)
	}
	top := max(kept, row+1) - rows
	if row < top {
		top = row - min(m.y, rows-1)
	}
	top = max(top, parted)
	for len(out) < top+rows {
		out = append(out, blankCells(cols))
	}
	m.held = min(top, m.most)
	m.rows, m.cols = out[top-m.held:top+rows], cols
	m.x, m.y, m.pending = x, row-top, pending
	m.lines += anew
	m.cleared, m.foot, m.scrolled = m.lines-uint64(top-parted), 0, 0
}

// step is what a program of the property's does: a kind of kinds, with bytes or two numbers
type step struct {
	kind string
	in   string
	a, b int
}

func (s step) String() string {
	if s.kind == "feed" {
		return fmt.Sprintf("%q", s.in)
	}
	return strings.TrimSuffix(fmt.Sprintf("%s %d by %d", s.kind, s.a, s.b), " 0 by 0")
}

// trial is a screen, the lines its history keeps and what comes to it
type trial struct {
	cols, rows, history int
	steps               []step
}

// trialWords are what lines are made of: runes of a byte, of more, of two columns and of none
var trialWords = []string{"a", "x", "ok ", "the", "lines of", "abcdefghijklmnop", "  ", "é", "ÿ", "Ā", "─│", "привет", "漢字", "字",
	"e\u0301", "\u0301", "\u200d", "👨\u200d👩", "❤\ufe0f", "👍\U0001f3fd", "\U0001f3fd"}

// writes are what a program writes, each as often as it stands here, and behind them those that
// edit a screen, whose numbers may be any row, column or count of it
var writes, edits = []string{"%w", "%w", "%w%w", "%w%w%w", "%w%w%w%w", "%w", "%w", "\r\n", "\r\n", "\r\n", "\r\n", "\r\n", "\n", "\t", "\r", "\x1b[K",
	"\x1b[%nb", "\x1b[m", "\x1b[m", "\x1b[1m", "\x1b[4m", "\x1b[7;31m", "\x1b[44m", "\x1b[49m", "\x1b[38;2;%n;2;3m", "\x1b[38;2;0;0;0;48;2;0;0;0m", "\x1b[4;58;5;%nm", "\x1b]8;id=%n;u%n\a", "\x1b]8;;\a",
	"\x1b]133;A\a%w\x1b]133;B\a", "\x1b]133;C\a", "\x1b]133;D;%n\a"},
	[]string{"\x1b[%n;%nH", "\x1b[%n;%nH", "\x1b[%n;%nH", "\x1b[%nA", "\x1b[%nC", "\x1b[%nD", "\x1b[%n@", "\x1b[%nP", "\x1b[%nX", "\x1b[%nL", "\x1b[%nM", "\x1b[%nS", "\x1b[%nT",
		"\x1b[J", "\x1b[1J", "\x1b[2J", "\x1b[3J", "\x1b[1K", "\x1b[2K", "\x1b[?J", "\x1b[%n;%nr", "\x1b[r", "\x1b[?7l", "\x1b[?7h", "\x1b[?6h", "\x1b[?6l", "\x1b[?69h", "\x1b[?69l", "\x1b[%n;%ns",
		"\x1b[?47h", "\x1b[?47l", "\x1b[?1049h", "\x1b[?1049l", "\x1b[?1045h", "\b\b", "\x1b[4h", "\x1b[4l", "\x1b7", "\x1b8", "\x1bM", "\x1bD", "\x1b6", "\x1b9", "\x1b[1\"q", "\x1b[0\"q",
		"\x1b[%n;%n;%n;%n;1;%n;%n;1$v", "\x1b[%n;%n;%n;%n;%n$x", "\x1b[88;%n;%n;%n;%n$x", "\x1b[%n;%n;%n;%n$z", "\x1b[%n;%n;%n;%n${", "\x1b[%n;%n;%n;%n;1$r",
		"\x1b['}", "\x1b['~", "\x1b(0", "\x1b(B", "\x1b#8", "\x1b[!p", "\x1bc"}

// newTrial is the trial of seed: half of them write lines alone
func newTrial(seed uint64) trial {
	r := rand.New(rand.NewPCG(seed, 1))
	cols, rows := 1+r.IntN(24), 1+r.IntN(8)
	if r.IntN(8) == 0 {
		cols = 60 + r.IntN(200)
	}
	t := trial{cols, rows, []int{0, 1, 4, 30, 200}[r.IntN(5)], nil}
	edited := r.IntN(2) == 0
	for range 6 + r.IntN(20) {
		var in strings.Builder
		for range 1 + r.IntN(60) {
			w := writes[r.IntN(len(writes))]
			if edited && r.IntN(5) < 2 {
				w = edits[r.IntN(len(edits))]
			}
			for {
				at := strings.IndexByte(w, '%')
				if at < 0 {
					break
				}
				in.WriteString(w[:at])
				if w[at+1] == 'w' {
					in.WriteString(trialWords[r.IntN(len(trialWords))])
				} else {
					fmt.Fprint(&in, 1+r.IntN(max(rows, 1+r.IntN(cols))))
				}
				w = w[at+2:]
			}
			in.WriteString(w)
		}
		t.steps = append(t.steps, step{kind: "feed", in: in.String()})
		switch r.IntN(8) {
		case 0, 1:
			if r.IntN(3) > 0 {
				cols = max(cols+r.IntN(17)-8, 1)
			}
			if r.IntN(2) > 0 {
				rows = max(rows+r.IntN(7)-3, 1)
			}
			t.steps = append(t.steps, step{kind: "resize", a: cols, b: rows})
		case 2:
			t.steps = append(t.steps, step{kind: "saved and made anew"})
		case 3:
			for range 1 + r.IntN(4) {
				t.steps = append(t.steps, step{kind: "read", a: r.IntN(rows)})
			}
		case 4:
			t.steps = append(t.steps, step{kind: "damage"})
		case 5, 6:
			t.steps = append(t.steps, step{kind: "compared"})
		}
	}
	return t
}

// differs is where the packed core and the one of cells part in t, "" where they do nowhere
func (t trial) differs() (where string) {
	defer func() {
		if e := recover(); e != nil {
			where = fmt.Sprint("a panic: ", e)
		}
	}()
	v, c := New(t.cols, t.rows, t.history), newCells(t.cols, t.rows, t.history)
	for i, s := range append(slices.Clip(t.steps), step{kind: "compared"}) {
		switch s.kind {
		case "feed":
			v.Feed([]byte(s.in))
			c.Feed([]byte(s.in))
		case "resize":
			v.Resize(s.a, s.b)
			c.Resize(s.a, s.b)
		case "saved and made anew":
			w := New(1, 1, 0)
			for n, p := range parts(v) {
				if !w.Load(p) {
					return fmt.Sprintf("step %d: part %d of the core saved is refused", i, n)
				}
			}
			if !slices.EqualFunc(parts(v), parts(w), slices.Equal) {
				return fmt.Sprintf("step %d: a core made of the one saved is saved as another", i)
			}
			v = w
		case "read": // as an update does, which the core of cells knows nothing of
			v.Rows(make([]core.Cell, v.cols), min(s.a, v.rows-1), 1)
		case "damage":
			a, n := v.Damage(nil)
			if b, m := c.Damage(nil); !slices.Equal(a, b) || n != m {
				return fmt.Sprintf("step %d: rows %b changed and %d scrolled, for %b and %d", i, a, n, b, m)
			}
		case "compared":
			if d := parted(v, c); d != "" {
				return fmt.Sprintf("step %d: %s", i, d)
			}
		}
	}
	return ""
}

// parted is what core v has another way than c, "" for nothing
func parted(v *VT, c *cellCore) string {
	st := c.State()
	for _, back := range []bool{false, true} {
		for kind := core.MarkPrompt; kind <= core.MarkEnd; kind++ {
			y, x := -int(st.History), -1
			if back {
				y, x = int(st.Rows), 0
			}
			for ok := true; ok; {
				a, held := v.Mark(kind, y, x, back)
				b, is := c.Mark(kind, y, x, back)
				if a != b || held != is {
					return fmt.Sprintf("the mark %d nearest to column %d of row %d, back %v, is %+v, for %+v", kind, x, y, back, a, b)
				}
				y, x, ok = int(a.Y), int(a.X), held
			}
		}
	}
	if got := v.State(); got != st {
		return fmt.Sprintf("the state is %+v, for %+v", got, st)
	}
	cols, held, n := int(st.Cols), int(st.History), int(st.History+st.Rows)
	got, want := make([]core.Cell, n*cols), make([]core.Cell, n*cols)
	v.Rows(got, -held, n)
	c.Rows(want, -held, n)
	ext, extWant := make([]core.Extra, n*cols), make([]core.Extra, n*cols)
	v.Extras(ext, -held, n)
	c.Extras(extWant, -held, n)
	planes := v.Planes(nil, -held, n)
	for i := range got {
		y := i / cols
		switch at := fmt.Sprintf("at column %d of row %d", i%cols, y-held); {
		case got[i] != want[i]:
			return fmt.Sprintf("%s is %+v, for %+v", at, got[i], want[i])
		case ext[i] != extWant[i] || string(v.Link(nil, ext[i].Link)) != string(c.Link(nil, ext[i].Link)):
			return fmt.Sprintf("%s is the extra %+v, for %+v", at, ext[i], extWant[i])
		case ext[i] != core.Extra{} && planes[y>>6]>>(y&63)&1 == 0:
			return fmt.Sprintf("%s is an extra, in a row marked as one of none", at)
		}
	}
	if a, b := v.Wraps(nil, -held, n), c.Wraps(nil, -held, n); !slices.Equal(a, b) {
		return fmt.Sprintf("the rows that wrap are %b, for %b", a, b)
	}
	if a, b := string(v.Replies(nil)), string(c.Replies(nil)); a != b {
		return fmt.Sprintf("the answers are %q, for %q", a, b)
	}
	return ""
}

// shrunk is t with no more than it takes to part the two
func (t trial) shrunk() trial {
	for n := len(t.steps); n > 0; n /= 2 {
		for i := 0; i+n <= len(t.steps); {
			if try := (trial{t.cols, t.rows, t.history, slices.Concat(t.steps[:i], t.steps[i+n:])}); try.differs() != "" {
				t = try
			} else {
				i++
			}
		}
	}
	for k := range t.steps {
		for n := len(t.steps[k].in); n > 0; n /= 2 {
			for i := 0; i+n <= len(t.steps[k].in); {
				try := trial{t.cols, t.rows, t.history, slices.Clone(t.steps)}
				if try.steps[k].in = t.steps[k].in[:i] + t.steps[k].in[i+n:]; try.differs() != "" {
					t = try
				} else {
					i++
				}
			}
		}
	}
	return t
}

// Whatever is fed, resized, read or saved between, every row of history and of the screen reads
// as it does in a core that keeps each as cells, its wraps, extras and links with it; and so where
// history's blocks end every few lines
func TestPackedRowsReadAsRowsOfCells(t *testing.T) {
	size, first := blockSize, firstSize
	t.Cleanup(func() { blockSize, firstSize = size, first })
	for _, small := range []bool{false, true} {
		if small {
			blockSize, firstSize = 200, 100
		}
		t.Run(fmt.Sprintf("blocks of %d", blockSize), func(t *testing.T) {
			for part := range uint64(4) {
				t.Run(fmt.Sprint(part), func(t *testing.T) {
					t.Parallel()
					for seed := part; seed < trials; seed += 4 {
						if tr := newTrial(seed); tr.differs() != "" {
							tr = tr.shrunk()
							t.Fatalf("seed %d: %d by %d with %d lines of history, %v: %s", seed, tr.cols, tr.rows, tr.history, tr.steps, tr.differs())
						}
					}
				})
			}
		})
	}
}

// trials is how many the property holds, a few seconds of them: a change to how rows are packed,
// to history or to a resize wants a hundred times as many once, from an overlay of this file
const trials = 3000

// Rows no seed makes are kept as well: one longer than a block, each of its cells a run, which
// has a block of its own; text that fills its row's room to the byte as a mark widens its last cell;
// and one of a byte's last rune alone, as a pair's second column is packed, behind a wide rune's padding
func TestRowsAtTheirBoundsAreKept(t *testing.T) {
	var long, dense strings.Builder
	for x := range 9000 {
		fmt.Fprintf(&long, "\x1b[38;2;%d;%d;0m─", x%251, x/251)
	}
	for x := range 8 {
		fmt.Fprintf(&dense, "\x1b[38;5;%dm%s", x, []string{"п", "a"}[x/5])
	}
	for _, tr := range []trial{
		{9000, 2, 3, []step{{kind: "feed", in: "one\r\n" + long.String() + "\r\n\x1b[mthree\r\n" + long.String()}, {kind: "compared"},
			{kind: "feed", in: "\r\n\x1b[mfive\r\nsix"}, {kind: "compared"}, {kind: "saved and made anew"}, {kind: "resize", a: 5000, b: 2},
			{kind: "compared"}, {kind: "resize", a: 9000, b: 4}}},
		{12, 2, 3, []step{{kind: "feed", in: dense.String() + "\x1b[mxy\ufe0f"}, {kind: "feed", in: "\r\n\r\n"}}},
		{9, 2, 3, []step{{kind: "feed", in: "abcdefgh漢\x1b[2;1Hÿÿÿÿÿÿÿÿÿ"}, {kind: "resize", a: 12, b: 2}}},
	} {
		if d := tr.differs(); d != "" {
			t.Errorf("%d columns: %s", tr.cols, d)
		}
	}
	// A saved core has no screen so wide: history keeps as much of its rows as a packed one counts
	v, row, ext := New(70000, 1, 2), make([]core.Cell, 70000), make([]core.Extra, 70000)
	v.Feed([]byte(strings.Repeat("x", 70000) + "\r\n\x1b]8;;u\a" + strings.Repeat("─", 70000) + "\r\n"))
	for y, want := range map[int]rune{-2: 'x', -1: '─'} {
		v.Rows(row, y, 1)
		v.Extras(ext, y, 1)
		if link := uint32(y + 2); row[0].Rune != want || row[cellMost-1].Rune != want || row[cellMost] != empty ||
			ext[0].Link != link || ext[cellMost-1].Link != link || ext[cellMost] != (core.Extra{}) {
			t.Errorf("row %d of 70,000 columns holds %+v, %+v and past what it counts %+v; links %d, %d and %d", y,
				row[0], row[cellMost-1], row[cellMost], ext[0].Link, ext[cellMost-1].Link, ext[cellMost].Link)
		}
	}
}
