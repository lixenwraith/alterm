package view

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
)

// Piece is a part of the strip: a text in the style of a cell of no rune, or with Blank as many
// blank cells of the strip's own
type Piece struct {
	Text  string
	Style terminal.Cell
	Under core.Extra // its underline's color
	Blank bool
}

// Tab is a session's tab: its piece, and the text that has where there is no room for the name
// of any but the one shown
type Tab struct {
	Piece
	Short string
}

// Bar is the strip's own style where a View is given none, the terminal's own colors swapped, and
// Lit that of what is lit on it, bold in those colors as they are
var Bar, Lit = terminal.Cell{Attrs: bar}, terminal.Cell{Attrs: lit}

// Over is a style over another: the colors it names, those of the other in the place of the rest,
// and the styles of both. A style reversed has its text's color where its ground's would be: of
// the terminal's own two, neither is named as the other but so.
func Over(style, under terminal.Cell) terminal.Cell {
	reversed := under.Attrs&terminal.AttrReverse != 0
	if reversed {
		under = swapped(under)
	}
	if read := style.Attrs & terminal.AttrFgColor; read&terminal.AttrFgDefault == 0 {
		under.Fg, under.Attrs = style.Fg, under.Attrs&^terminal.AttrFgColor|read
	}
	if read := style.Attrs & terminal.AttrBgColor; read&terminal.AttrBgDefault == 0 {
		under.Bg, under.Attrs = style.Bg, under.Attrs&^terminal.AttrBgColor|read
	}
	if reversed {
		under = swapped(under)
	}
	if style.Attrs&terminal.AttrUnderline != 0 {
		under.Attrs &^= terminal.AttrUnderlineShape
	}
	under.Attrs = (under.Attrs | style.Attrs&(terminal.AttrStyle&^terminal.AttrReverse)) ^ style.Attrs&terminal.AttrReverse
	return under
}

// swapped is a cell with its two colors, and how each is read, the other way about
func swapped(c terminal.Cell) terminal.Cell {
	const fg, bg, next = terminal.AttrFgColor, terminal.AttrBgColor, terminal.AttrBgColor / terminal.AttrFgColor
	a := c.Attrs
	return terminal.Cell{Rune: c.Rune, Fg: c.Bg, Bg: c.Fg, Attrs: a&^(fg|bg) | a&fg*next | a&bg/next}
}

// Cut is what of a text another writes a piece's may hold: its first cells, most of them at most,
// and at neither end a rune that would join what stands beside it there
func Cut(s string, most int) string {
	end := 0
	for n := 0; end < len(s); {
		runes, cols := edit.Cell(s[end:])
		if first, _ := utf8.DecodeRuneInString(runes); n == 0 && (cols == 0 || edit.IsTone(first)) {
			s = s[len(runes):]
			continue
		}
		if n += cols; n > most {
			break
		}
		end += len(runes)
	}
	return strings.TrimRight(s[:end], "\u200d")
}

// lineCells is the most cells of a line that Read reads
const lineCells = 1024

// Read is what a program printed on a line, as a core shows it: a piece for each run of cells in
// one style, over the style under it. All else those bytes do goes with that core.
func Read(line []byte, under terminal.Cell) (pieces []Piece) {
	k, row, extras := vt.New(lineCells, 1, 0), make([]core.Cell, lineCells), make([]core.Extra, lineCells)
	k.Feed([]byte("\x1b[?7l")) // text past the last cell goes on in no other row
	k.Feed(line)
	k.Rows(row, 0, 1)
	k.Extras(extras, 0, 1)
	end := len(row)
	for end > 0 && row[end-1].Rune == 0 { // what was erased there, or a pair's second cell
		end--
	}
	text := func(r rune) rune { // a core keeps a control in a cluster, and no cell shows it
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}
	was, last := terminal.Cell{}, "" // the style of the last piece, and the runes of its last cell
	for i, c := range row[:end] {
		if c.Attrs&terminal.AttrSpacer != 0 {
			continue
		}
		runes := string(max(c.Rune, ' '))
		if c.Rune >= core.ClusterFirst {
			runes = strings.Map(text, string(k.Cluster(nil, c.Rune)))
		}
		extra := core.Extra{Under: extras[i].Under, Kind: extras[i].Kind &^ core.Concealed}
		if extras[i].Kind&core.Concealed != 0 {
			if runes = " "; c.Attrs&terminal.AttrWide != 0 {
				runes = "  "
			}
			conceal(&c)
		}
		c.Rune, c.Attrs = 0, c.Attrs&^terminal.AttrWide
		n := len(pieces)
		joined := ""
		if n > 0 && runes[0] >= utf8.RuneSelf {
			joined, _ = edit.Cell(last + runes)
		}
		if n == 0 || c != was || extra != pieces[n-1].Under || len(joined) > len(last) { // the last beside a rune the core had apart
			pieces = append(pieces, Piece{Style: Over(c, under), Under: extra})
			n++
		}
		pieces[n-1].Text += runes
		was, last = c, runes
	}
	return pieces
}

// stripped is what a strip shows, as a Frame has it: scrolled back the lines back of those held,
// or in the mode that selects its own
type stripped struct {
	left, right     []Piece
	tabs            []Tab
	current         int
	prefix, message string
	asks, text      string
	fits            string
	synced          bool // which a tab tells of though those have its place
	back, held      int
	moded           bool
	mode            Mode
}

// restripped reports whether what f's strip shows differs from what the strip
// drawn last showed, or every cell is to be drawn, and takes it as drawn
func (v *View) restripped(f *Frame, p *Pane) bool {
	last, back, held, mode := &v.stripped, 0, 0, (*Mode)(nil)
	if p != nil && f.List == nil {
		if mode = p.Mode; mode == nil && p.Screen.Back > 0 {
			back, held = p.Screen.Back, int(p.Screen.State.History)
		}
	}
	moded, says, said := mode != nil, len(f.Prefix)+len(f.Message)+len(f.Asks) > 0, len(last.prefix)+len(last.message)+len(last.asks) > 0
	if !v.restrip && f.Current == last.current && back == last.back && held == last.held &&
		(!says && !said || f.Prefix == last.prefix && f.Message == last.message && f.Asks == last.asks && f.Text == last.text && f.Fits == last.fits && f.Synced == last.synced) &&
		moded == last.moded && (!moded || *mode == last.mode) && same(f.Tabs, last.tabs) && same(f.Left, last.left) && same(f.Right, last.right) {
		return false
	}
	v.restrip = false
	*last = stripped{left: f.Left, right: f.Right, tabs: f.Tabs, current: f.Current, prefix: f.Prefix, message: f.Message,
		asks: f.Asks, text: f.Text, fits: f.Fits, synced: f.Synced, back: back, held: held, moded: moded}
	if moded {
		last.mode = *mode
	}
	if f.List != nil { // under which no text is typed
		last.asks = ""
	}
	return true
}

// same reports whether two lists are one: none is changed once a frame had it
func same[T any](a, b []T) bool { return len(a) == len(b) && (len(a) == 0 || &a[0] == &b[0]) }

// ModeName is what the strip calls the mode that selects by keys
const ModeName = "select"

// place is what a strip of w cells says of where the view stands: in the mode that selects its cursor's
// line, of those there are, and column, in words where they take no third of it, and scrolled back the lines back, of those held
func (s *stripped) place(w int) string {
	switch {
	case s.moded:
		if says := fmt.Sprintf(" %s: line %d of %d, column %d ", ModeName, s.mode.Line, s.mode.Lines, s.mode.X+1); 3*len(says) <= w {
			return says
		}
		return fmt.Sprintf(" %s %d/%d ", ModeName, s.mode.Line, s.mode.Lines)
	case s.back > 0:
		return fmt.Sprintf(" %d/%d ", s.back, max(s.held, 0))
	}
	return ""
}

// strip draws the strip's row: the pieces at its left; the tabs, or what alterm says in their
// place, behind the one shown where that is synced; where the view stands and the prefix's name, lit; and the pieces at its right. As it
// narrows the tabs but the one shown lose their names, what is at the right gives way from its
// first cell on, and then tabs do, the one shown kept in view.
func (v *View) strip(row []terminal.Cell) {
	s, own, lit := &v.stripped, Bar, Lit
	if v.Bar != nil {
		own = *v.Bar
	}
	if v.Lit != nil {
		lit = *v.Lit
	}
	blank := own
	blank.Rune = ' '
	fill(row, blank)

	place, prefix := s.place(len(row)), ""
	if s.prefix != "" {
		prefix = " " + s.prefix + " "
	}
	prefixed := min(columns(prefix), len(row))
	placed := min(columns(place), len(row)-prefixed)
	room := len(row) - prefixed - placed

	// The cells the middle wants, and the least it has before what is at the left gives way
	asks, names, wants, least := s.asks != "", false, 0, 0
	left, right := width(s.left), width(s.right)
	kept := Piece{} // of the tabs, ahead of what is said
	if (asks || s.message != "") && s.synced && s.current < len(s.tabs) {
		kept = s.tabs[s.current].Piece
		kept.Text = s.tabs[s.current].Short
	}
	led := columns(kept.Text)
	switch {
	case asks:
		wants = led + columns(asked(s.asks)) + columns(s.text) + 1 // and the cursor's
		if s.fits != "" {
			wants += 1 + columns(s.fits)
		}
		least = min(wants, room/2)
	case s.message != "":
		wants = led + 1 + columns(s.message) + 1 // and a blank ahead of what is at the right
		least = min(wants, room/2)
	default:
		named := 0
		for i, t := range s.tabs {
			cols := columns(t.Text)
			if named += cols; i == s.current {
				wants, least = wants+cols, cols
			} else {
				wants += columns(t.Short)
			}
		}
		if names = left+named+right <= room; names {
			wants = named
		}
	}
	left = min(left, max(room-least, 0))
	shown := min(right, max(room-left-wants, 0)) // of what is at the right

	end := len(row) - shown
	v.lay(row[end:], shown-right, s.right)
	v.put(row[end-prefixed:end], 0, prefix, lit)
	end -= prefixed
	v.put(row[end-placed:end], 0, place, lit)
	v.lay(row[:left], 0, s.left)
	v.inks, v.tabbed = v.inks[:0], v.tabbed[:0]
	v.ink(s.left, 0, 0, left)
	v.ink(s.right, len(row)-right, len(row)-shown, len(row))
	middle := row[left : end-placed]
	if led > 0 {
		n := v.piece(middle, 0, &kept)
		left, middle = left+n, middle[n:]
	}
	switch {
	case asks:
		if v.typed = left + v.ask(middle, own); v.typed >= left+len(middle) {
			v.typed = v.W // there is no room for it
		}
		v.put(middle, v.typed-left+2, s.fits, own)
	case s.message != "":
		v.put(middle, 1, s.message, own)
	default:
		v.tabs(middle, left, wants, names)
	}
}

// ink takes the colors of the underlines of pieces that lie on the strip from a cell on, for its
// cells from one up to another
func (v *View) ink(pieces []Piece, at, from, to int) {
	for i := range pieces {
		p, end := &pieces[i], at+columns(pieces[i].Text)
		if lo, hi := max(at, from), min(end, to); p.Under.Kind != core.UnderText && !p.Blank && lo < hi {
			if len(v.inks) == 0 {
				v.inks = slices.Grow(v.inks, v.W)[:v.W]
				clear(v.inks)
			}
			under := p.Under
			if under.Kind == core.UnderIndex {
				v.Own.under(&under)
			}
			for x := lo; x < hi; x++ {
				v.inks[x] = under
			}
		}
		at = end
	}
}

// Inked reports whether an underline on the strip has a color of its own, which Extras gives
func (v *View) Inked() bool { return len(v.inks) > 0 && v.room < v.H }

// asked is what stands ahead of a text typed on the strip, what it is
func asked(asks string) string { return " " + asks + ": " }

// ask draws what is typed on the strip after what it is, as much of its end as there is
// room for, and returns the cell it goes on at
func (v *View) ask(row []terminal.Cell, own terminal.Cell) int {
	at, text := v.put(row, 0, asked(v.stripped.asks), own), v.stripped.text
	for over := columns(text) - max(len(row)-at-1, 0); over > 0 && text != ""; {
		runes, cols := edit.Cell(text)
		over, text = over-cols, text[len(runes):]
	}
	return v.put(row, at, text, own)
}

// tabs draws the tabs, which want so many cells, in those from cell left of the strip on: each by
// its name, or the one shown alone
func (v *View) tabs(row []terminal.Cell, left, wants int, names bool) {
	s, at, first := &v.stripped, 0, 0
	if v.Center {
		at = max(min((v.W-wants)/2-left, len(row)-wants), 0)
	}
	for ; first < min(s.current, len(s.tabs)-1) && wants > len(row); first++ {
		wants -= columns(s.tabs[first].Short)
	}
	v.first = first
	for i, t := range s.tabs[first:] {
		if !names && first+i != s.current {
			t.Text = t.Short
		}
		v.tabbed = append(v.tabbed, left+min(at, len(row)))
		at = v.piece(row, at, &t.Piece)
	}
	v.tabbed = append(v.tabbed, left+min(at, len(row)))
}

// Tab is the one of the frame's tabs that the strip last drawn has at its cell x, -1 for none
func (v *View) Tab(x int) int {
	for i := range max(len(v.tabbed)-1, 0) {
		if x >= v.tabbed[i] && x < v.tabbed[i+1] {
			return v.first + i
		}
	}
	return -1
}

// Start is the cell that tab i has first on the strip last drawn, -1 where it is not there
func (v *View) Start(i int) int {
	if i -= v.first; i < 0 || i >= len(v.tabbed)-1 {
		return -1
	}
	return v.tabbed[i]
}

// Slot is the place that tab i has among the others with its first cell at x of the strip: behind each whose middle that is
// past, where they lie side by side without it. It is so the same wherever the tab is by now. Before the first of those in
// view it is one on toward those that are not.
func (v *View) Slot(i, x int) int {
	if len(v.tabbed) < 2 {
		return i
	} else if x < v.tabbed[0] && v.first > 0 {
		return v.first - 1
	}
	at, slot := v.tabbed[0], v.first
	for k := range len(v.tabbed) - 1 {
		cols := v.tabbed[k+1] - v.tabbed[k]
		if v.first+k == i {
			continue
		}
		if 2*x <= 2*at+cols {
			break
		}
		at, slot = at+cols, slot+1
	}
	return slot
}

// width is the cells pieces take
func width(pieces []Piece) (n int) {
	for i := range pieces {
		n += columns(pieces[i].Text)
	}
	return n
}

// lay draws pieces side by side from a cell of row on, which may lie before its first
func (v *View) lay(row []terminal.Cell, at int, pieces []Piece) {
	for i := range pieces {
		at = v.piece(row, at, &pieces[i])
	}
}

// piece draws one from a cell of row on, and returns the cell after it
func (v *View) piece(row []terminal.Cell, at int, p *Piece) int {
	if p.Blank {
		return at + columns(p.Text)
	}
	return v.put(row, at, p.Text, p.Style)
}
