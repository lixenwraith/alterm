package view

import (
	"math"
	"math/bits"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
)

// Search looks for a text in lines it is handed some at a time, those Next names, from a
// cell back or forth: the lines as Text has them, a row that wraps joined to the next, an
// erased cell a space but after a row's last rune. It is the one reader of a cell as what
// is searched, and does as much for each whatever the text: Knuth, Morris and Pratt's
// automaton over the first rune of each, and beside it the marks the text has.
type Search struct {
	want  []letter // the first rune of each cell the text is laid in, in the order the lines are read
	marks []marks  // and what joins those it does, none where the text has no marks
	fail  []int    // how many of want still match where one past so many does not
	back  bool
	from  Spot
	line  int64 // the line read next
	end   int64 // the line past the newest there was as the search began
	begun bool
	ahead bool // back: the runes a match may go on in from the cell on are counted still

	at    int    // how many of want the runes read last match
	trail []Spot // the cells of those, the newest at n-1, as a ring
	n     int
	past  int      // ahead: the runes from the cell on, so far
	names []string // the runes of the clusters in the lines being read, by number

	// Where the text has marks, a bit for each place in want: those the cell read last may have
	// in a match some cell of which so far lacks a mark; and those whose marks a cell of a lone
	// rune lacks, and one of each cluster met
	lacks, bare []uint64
	lack        map[rune][]uint64
}

// marks are the runes of a text that join one in its cell, the one at a place in want
type marks struct {
	at  int
	all []letter
}

// letter is what a rune of a text matches: itself, or whatever differs from it in case
// alone, four runes at most and most often two, the rest its first again. A space matches
// an erased cell too, which holds 0.
type letter [4]rune

func (l *letter) has(r rune) bool { return r == l[0] || r == l[1] || r == l[2] || r == l[3] }

// letterOf is r's letter, one for all that differ in case alone where fold is set
func letterOf(r rune, fold bool) letter {
	all := []rune{r}
	if r == ' ' {
		all = append(all, 0)
	}
	for f := unicode.SimpleFold(r); fold && f != r; f = unicode.SimpleFold(f) {
		all = append(all, f)
	}
	slices.Sort(all)
	l := letter{all[0], all[0], all[0], all[0]}
	copy(l[:], all)
	return l
}

// firstOf is the first rune of what a cell holds: r itself, or of the cluster names has by
// that number its first
func firstOf(r rune, names []string) rune {
	if i := int(r - core.ClusterFirst); i >= 0 && i < len(names) {
		r, _ = utf8.DecodeRuneInString(names[i])
	}
	return r
}

// next is the first cell of row from x on, back or forth to stop, whose rune is of l: stop
// where none is. It is what a search does to most cells, so it tests no more than it must.
func (l *letter) next(row []core.Cell, x, stop int) int {
	a, b := l[0], l[1]
	switch two := l[2] == a && l[3] == a; {
	case two && x < stop:
		for row = row[:stop]; x < len(row); x++ {
			if r := row[x].Rune; r == a || r == b {
				return x
			}
		}
	case two:
		for ; x > stop && x < len(row); x-- {
			if r := row[x].Rune; r == a || r == b {
				return x
			}
		}
	default:
		step := 1
		if x > stop {
			step = -1
		}
		for ; x != stop; x += step {
			if l.has(row[x].Rune) {
				return x
			}
		}
	}
	return stop
}

// nextOf is next where cells hold clusters, each its first rune
func (l *letter) nextOf(row []core.Cell, x, stop int, names []string) int {
	step := 1
	if x > stop {
		step = -1
	}
	for ; x != stop; x += step {
		r := row[x].Rune
		if r >= core.ClusterFirst {
			r = firstOf(r, names)
		}
		if l.has(r) {
			return x
		}
	}
	return stop
}

// NewSearch looks for text, of a rune at least, from the cell from: the match that begins
// nearest before it, back, or after it. Letters match in either case unless text holds a
// capital, and whatever marks theirs have, but for those a letter of text has, which are
// among them: so do all the runes that join one in a cell, as a core lays them.
func NewSearch(text string, from Spot, back bool) *Search {
	s := &Search{back: back, from: from, line: from.Line}
	fold := !slices.ContainsFunc([]rune(text), unicode.IsUpper)
	for text != "" {
		runes, _ := edit.Cell(text)
		text = text[len(runes):]
		for i, r := range runes {
			switch l := letterOf(r, fold); {
			case i == 0:
				s.want = append(s.want, l)
			case len(s.marks) == 0 || s.marks[len(s.marks)-1].at < len(s.want)-1:
				s.marks = append(s.marks, marks{len(s.want) - 1, []letter{l}})
			default:
				m := &s.marks[len(s.marks)-1]
				m.all = append(m.all, l)
			}
		}
	}
	if back {
		slices.Reverse(s.want)
		for i := range s.marks {
			s.marks[i].at = len(s.want) - 1 - s.marks[i].at
		}
	}
	s.ahead = back && len(s.want) > 1
	s.fail = make([]int, len(s.want)+1)
	for i, k := 1, 0; i < len(s.want); i++ {
		for k > 0 && s.want[i] != s.want[k] {
			k = s.fail[k]
		}
		if s.want[i] == s.want[k] {
			k++
		}
		s.fail[i+1] = k
	}
	s.trail = make([]Spot, 1<<bits.Len(uint(len(s.want))))
	if len(s.marks) > 0 {
		s.lacks, s.bare, s.lack = make([]uint64, (len(s.want)+63)>>6), s.short(""), make(map[rune][]uint64)
	}
	return s
}

// short is the places in want whose marks are not all among joined, what joins a cell's
// first rune
func (s *Search) short(joined string) []uint64 {
	places := make([]uint64, (len(s.want)+63)>>6)
	for _, m := range s.marks {
		if slices.ContainsFunc(m.all, func(l letter) bool { return !strings.ContainsFunc(joined, l.has) }) {
			places[m.at>>6] |= 1 << (m.at & 63)
		}
	}
	return places
}

// mark goes on with lacks to a cell of a match, which holds r: a match that lacked a mark
// lacks it a place on, and so does one with this cell at a place whose marks it lacks
func (s *Search) mark(r rune) {
	own := s.bare
	if i := int(r - core.ClusterFirst); i >= 0 && i < len(s.names) {
		if own = s.lack[r]; own == nil {
			_, n := utf8.DecodeRuneInString(s.names[i])
			own = s.short(s.names[i][n:])
			s.lack[r] = own
		}
	}
	over := uint64(0)
	for i, places := range s.lacks {
		s.lacks[i], over = places<<1|over|own[i], places>>63
	}
}

// Next is the lines to be read next, n from first on and most at most, of a session that
// holds those from oldest up to end: none once all there were are read, with no match
func (s *Search) Next(oldest, end int64, most int) (first int64, n int) {
	if !s.begun {
		if s.begun, s.end = true, end; s.from.Line >= end { // the newest is not as far on as it was
			s.from = Spot{end - 1, math.MaxInt32}
		}
		s.line = s.from.Line
	}
	if end = min(end, s.end); s.ahead && s.line >= end {
		s.ahead, s.line = false, end-1
	}
	if s.back && !s.ahead {
		first = max(s.line-int64(most)+1, oldest)
		return first, int(max(min(s.line, end-1)-first+1, 0))
	}
	if s.line < oldest { // history let go of those before
		s.line, s.at = oldest, 0
	}
	return s.line, int(max(min(int64(most), end-s.line), 0))
}

// Read takes the lines Next named, cols cells each, with a bit for each that wraps and the
// runes of the clusters they hold, as a Screen's Names, and reports the match among them and
// those before
func (s *Search) Read(cells []core.Cell, cols int, first int64, wraps []uint64, names []string) (Selection, bool) {
	s.names = names
	n := len(cells) / max(cols, 1)
	row := func(y int) []core.Cell { return cells[y*cols : (y+1)*cols] }
	on := func(y int) bool { return y>>6 < len(wraps) && wraps[y>>6]>>(y&63)&1 != 0 }
	switch {
	case s.ahead:
		for y := 0; y < n && s.ahead; y++ {
			s.line = first + int64(y)
			if s.count(row(y)); s.past >= len(s.want)-1 || !on(y) {
				s.ahead = false
			}
		}
		if s.ahead {
			s.line++
		}
	case s.back:
		for y := n - 1; y >= 0; y-- {
			if !on(y) {
				s.at = 0
			}
			if m, ok := s.match(row(y), first+int64(y)); ok {
				return m, true
			}
		}
		s.line = first - 1
	default:
		for y := range n {
			if m, ok := s.match(row(y), first+int64(y)); ok {
				return m, true
			}
			if !on(y) {
				s.at = 0
			}
		}
		s.line = first + int64(n)
	}
	return Selection{}, false
}

// count counts the runes of the row read, from the cell the search goes from on
func (s *Search) count(row []core.Cell) {
	x := 0
	if s.line == s.from.Line {
		x = max(s.from.X, 0)
	}
	for end := written(row); x < end; x++ {
		if row[x].Attrs&terminal.AttrSpacer == 0 {
			s.past++
		}
	}
}

// match goes through a row's runes, back or forth, to the one that ends a match
func (s *Search) match(row []core.Cell, line int64) (Selection, bool) {
	x, stop, step := 0, written(row), 1
	if s.back {
		x, stop, step = stop-1, -1, -1
	} else if line == s.from.Line {
		x = max(min(s.from.X, stop-1)+1, 0)
	}
	want := s.want
	for ; x != stop; x += step {
		if s.at == 0 {
			if len(s.names) > 0 {
				x = want[0].nextOf(row, x, stop, s.names)
			} else {
				x = want[0].next(row, x, stop)
			}
			if x == stop {
				break
			}
		}
		c := &row[x]
		if c.Attrs&terminal.AttrSpacer != 0 {
			continue
		}
		at, r := s.at, c.Rune
		if r >= core.ClusterFirst {
			r = firstOf(r, s.names)
		}
		for at > 0 && !want[at].has(r) {
			at = s.fail[at]
		}
		if !want[at].has(r) {
			s.at = 0
			continue
		}
		at++
		last := x // the match's last cell, were this rune its last
		if c.Attrs&terminal.AttrWide != 0 {
			last++
		}
		here, mask := Spot{line, x}, len(s.trail)-1
		if s.back {
			here.X = last
		}
		s.trail[s.n&mask] = here
		s.n++
		if s.lacks != nil {
			s.mark(c.Rune)
		}
		if at < len(want) {
			s.at = at
			continue
		}
		s.at = s.fail[at]
		m := Selection{s.trail[(s.n-at)&mask], Spot{line, last}}
		if s.back {
			m = Selection{Spot{line, x}, m.Start}
		}
		if k := at - 1; (!s.back || m.Start.before(s.from)) && (s.lacks == nil || s.lacks[k>>6]>>(k&63)&1 == 0) {
			return m, true
		}
	}
	return Selection{}, false
}

// written is the cells of a row up to its last rune, past which none is any line's text
func written(row []core.Cell) int {
	n := len(row)
	for n > 0 && row[n-1].Rune == 0 {
		n--
	}
	return n
}
