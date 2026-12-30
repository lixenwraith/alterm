package view

import (
	"errors"
	"math"
	"math/bits"
	"regexp"
	"regexp/syntax"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
	"golang.org/x/text/unicode/norm"
)

// Search looks for a text in lines it is handed some at a time, those Next names, from a
// cell back or forth: the lines as Text has them, a row that wraps joined to the next, an
// erased cell a space but after a row's last rune. It is the one reader of a cell as what
// is searched, and does as much for each whatever the text: Knuth, Morris and Pratt's
// automaton over the first rune of each, and beside it the marks the text has.
type Search struct {
	want  []letter // the first rune of each cell the text is laid in, in the order the lines are read
	head  letter   // the first of those, or where it has marks the runes that have them alone
	marks []marks  // and what joins those it does, none where the text has no marks
	fail  []int    // how many of want still match where one past so many does not
	back  bool
	from  Spot
	line  int64 // the line read next
	end   int64 // the line past the newest there was as the search began
	begun bool
	ahead bool // back: the runes a match may go on in from the cell on are counted still

	at     int    // how many of want the runes read last match
	trail  []Spot // the cells of those, the newest at n-1, as a ring
	n      int
	past   int      // ahead: the runes from the cell on, so far
	names  []string // the runes of the clusters in the lines being read, by number,
	firsts []rune   // and the first of each in the one form,
	heads  []rune   // or for head whether it is one, unmet where it is not

	// Where the text has marks, a bit for each place in want: those the cell read last may have
	// in a match some cell of which so far lacks a mark; and those whose marks a cell with none
	// lacks, and one of each cluster and rune met that may have some
	lacks, bare []uint64
	lack        map[rune][]uint64
}

// marks are the runes of a text that join one in its cell, the one at a place in want
type marks struct {
	at  int
	all []letter
}

// letter is what a rune of a text matches: itself; one that differs from it in case alone and, as most
// pairs do, in one bit, which over is, or in none; and any other there is, all of those from least on.
// These are more of its cases, and the runes that are one with a mark behind it, as é is e with one.
// A space so matches an erased cell too, which holds 0.
type letter struct {
	is, over, least rune
	more            *others
}

// others are those by the 64 that each is among, the first of them first, and a bit for each and for the
// letter itself by the last ten of its own
type others struct {
	bits [16]uint64
	all  []among
}

// among are some of 64 runes, those whose number less its last six bits is of, by a bit each
type among struct {
	of   rune
	bits uint64
}

func (l *letter) same(m *letter) bool { return l.is == m.is && l.over == m.over }

func (l *letter) has(r rune) bool { return r|l.over == l.is || r >= l.least && l.more.has(r) }

func (o *others) has(r rune) bool {
	for i := range o.all {
		if o.all[i].of == r>>6 {
			return o.all[i].bits>>(r&63)&1 != 0
		}
	}
	return false
}

// letterOf is r's letter, one for all that differ in case alone where fold is set
func letterOf(r rune, fold bool) letter {
	cases, more := []rune{r}, new(others)
	if r == ' ' {
		cases = append(cases, 0)
	}
	for f := unicode.SimpleFold(r); fold && f != r; f = unicode.SimpleFold(f) {
		cases = append(cases, f)
	}
	slices.Sort(cases)
	l := letter{is: cases[0], least: math.MaxInt32, more: more}
	var all []rune
	for i, r := range cases {
		if d := r ^ cases[0]; i > 0 && l.over == 0 && d&(d-1) == 0 {
			l.is, l.over = l.is|d, d
		} else if i > 0 {
			all = append(all, r)
		}
		all = append(all, begun()[r]...)
	}
	l.of(all)
	for _, r := range cases {
		more.bits[r>>6&15] |= 1 << (r & 63)
	}
	return l
}

// of has l match all too
func (l *letter) of(all []rune) {
	slices.Sort(all)
	for i, r := range all {
		if i == 0 {
			l.least = r
		}
		if n := len(l.more.all); n == 0 || l.more.all[n-1].of != r>>6 {
			l.more.all = append(l.more.all, among{of: r >> 6})
		}
		l.more.all[len(l.more.all)-1].bits |= 1 << (r & 63)
		l.more.bits[r>>6&15] |= 1 << (r & 63)
	}
}

// met is a cluster that may be a match's first cell, where unmet is one that may not, as is a rune with no marks
// where the text's first has some
const met, unmet = -1, 0

// headed is l with none but those of its runes that has takes, and what is met
func (l *letter) headed(has func(r rune) bool) letter {
	h := letter{is: met, least: math.MaxInt32, more: new(others)}
	var all []rune
	for _, a := range l.more.all {
		for b := a.bits; b != 0; b &= b - 1 {
			if r := a.of<<6 | rune(bits.TrailingZeros64(b)); has(r) {
				all = append(all, r)
			}
		}
	}
	h.of(all)
	h.more.bits[15] |= 1 << 63
	return h
}

// Hangul's syllables, which are one letter each though they decompose, and its first consonants,
// with which one that is written by its parts begins
const (
	hangulFirst, hangulLast = 0xac00, 0xd7a3
	jamoFirst, jamoLast     = 0x1100, 0x115f
)

// begun is the runes that a rune begins which are one with what joins it, by Unicode's canonical
// decompositions. No ideograph is any but those kept for another's sake.
var begun = sync.OnceValue(func() map[rune][]rune {
	of := make(map[rune][]rune)
	for _, in := range [...][2]rune{{0xc0, 0x33ff}, {0xa000, hangulFirst - 1}, {0xf900, 0x1ffff}, {0x2f800, 0x2ffff}} {
		for r := in[0]; r <= in[1]; r++ {
			if d := norm.NFD.PropertiesString(string(r)).Decomposition(); d != nil {
				first, _ := utf8.DecodeRune(d)
				of[first] = append(of[first], r)
			}
		}
	}
	return of
})

// form is what a cell holds in the one form that a search reads it in, whichever it was written in: a
// rune, and behind it all that joins it
func form(cell string) (first rune, joined string) {
	d := norm.NFD.String(cell)
	first, n := utf8.DecodeRuneInString(d)
	if first >= jamoFirst && first <= jamoLast {
		d = norm.NFC.String(cell)
		first, n = utf8.DecodeRuneInString(d)
	}
	return first, d[n:]
}

// firstOf is the first rune of what a cell holds, in the one form: r itself, or of the cluster that has
// that number its own
func firstOf(r rune, firsts []rune) rune {
	if i := uint(r - core.ClusterFirst); r >= core.ClusterFirst && i < uint(len(firsts)) {
		return firsts[i]
	}
	return r
}

// next is the first cell of row from x on, forth or back, that l matches: len(row) or -1 where none
// is, firsts being those of the clusters
func (l *letter) next(row []core.Cell, x int, back bool, firsts []rune) int {
	step, may := 1, (*letter).forth
	if back {
		step, may = -1, (*letter).back
	}
	for {
		if x = l.may(may(l, row, x), row, step, firsts); uint(x) >= uint(len(row)) || l.has(firstOf(row[x].Rune, firsts)) {
			return x
		}
		x += step
	}
}

// forth is the first cell of row from x on that is of l, or that begins four of which one may be a cluster
// or one of the others; back is the same back. They and may are what a search does to most cells, so they
// test no more than they must and call nothing.
func (l *letter) forth(row []core.Cell, x int) int {
	is, over, least := l.is, l.over, min(l.least, core.ClusterFirst)
	for ; x >= 0 && x < len(row)-3; x += 4 {
		a, b, c, d := row[x].Rune, row[x+1].Rune, row[x+2].Rune, row[x+3].Rune
		switch {
		case a|b|c|d >= least, a|over == is:
			return x
		case b|over == is:
			return x + 1
		case c|over == is:
			return x + 2
		case d|over == is:
			return x + 3
		}
	}
	return x
}

func (l *letter) back(row []core.Cell, x int) int {
	is, over, least := l.is, l.over, min(l.least, core.ClusterFirst)
	for x -= 3; x >= 0 && x < len(row)-3; x -= 4 {
		a, b, c, d := row[x].Rune, row[x+1].Rune, row[x+2].Rune, row[x+3].Rune
		switch {
		case a|b|c|d >= least, d|over == is:
			return x + 3
		case c|over == is:
			return x + 2
		case b|over == is:
			return x + 1
		case a|over == is:
			return x
		}
	}
	return x + 3
}

// may is the first cell of row from x on by step whose rune's bit is one of l's
func (l *letter) may(x int, row []core.Cell, step int, firsts []rune) int {
	bits := &l.more.bits
	if len(firsts) > 0 {
		for ; uint(x) < uint(len(row)); x += step {
			if r := firstOf(row[x].Rune, firsts); bits[r>>6&15]>>(r&63)&1 != 0 {
				break
			}
		}
		return x
	}
	for ; uint(x) < uint(len(row)); x += step {
		if r := row[x].Rune; bits[r>>6&15]>>(r&63)&1 != 0 {
			break
		}
	}
	return x
}

// NewSearch looks for text, of a rune at least, from the cell from: the match that begins
// nearest before it, back, or after it. Letters match in either case unless text holds a
// capital, and whatever marks theirs have, but for those a letter of text has, which are
// among them: so do all the runes that join one in a cell, as a core lays them. A letter that
// is one rune with its marks is read as one that has them behind it.
func NewSearch(text string, from Spot, back bool) *Search {
	s := &Search{back: back, from: from, line: from.Line}
	fold := !slices.ContainsFunc([]rune(text), unicode.IsUpper)
	for text != "" {
		runes, _ := edit.Cell(text)
		text = text[len(runes):]
		first, joined := form(runes)
		s.want = append(s.want, letterOf(first, fold))
		if joined != "" {
			m := marks{at: len(s.want) - 1}
			for _, r := range joined {
				m.all = append(m.all, letterOf(r, fold))
			}
			s.marks = append(s.marks, m)
		}
	}
	if back {
		slices.Reverse(s.want)
		for i := range s.marks {
			s.marks[i].at = len(s.want) - 1 - s.marks[i].at
		}
	}
	s.ahead = back && len(s.want) > 1
	s.fail, s.head = make([]int, len(s.want)+1), s.want[0]
	for i, k := 1, 0; i < len(s.want); i++ {
		for k > 0 && !s.want[i].same(&s.want[k]) {
			k = s.fail[k]
		}
		if s.want[i].same(&s.want[k]) {
			k++
		}
		s.fail[i+1] = k
	}
	s.trail = make([]Spot, 1<<bits.Len(uint(len(s.want))))
	if len(s.marks) > 0 {
		s.lacks, s.bare, s.lack = make([]uint64, (len(s.want)+63)>>6), s.short(""), make(map[rune][]uint64)
		if s.bare[0]&1 != 0 {
			s.head = s.want[0].headed(func(r rune) bool { return s.begins(string(r)) })
		}
	}
	return s
}

// begins is whether a cell may be a match's first
func (s *Search) begins(cell string) bool {
	first, joined := form(cell)
	return s.want[0].has(first) && (len(s.marks) == 0 || s.short(joined)[0]&1 == 0)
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
	if r >= 0xc0 { // from where on one may have marks of its own
		if own = s.lack[r]; own == nil {
			cell := string(r)
			if i := int(r - core.ClusterFirst); i >= 0 && i < len(s.names) {
				cell = s.names[i]
			}
			_, joined := form(cell)
			own = s.short(joined)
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
	for _, cell := range names[min(len(s.firsts), len(names)):] {
		first, _ := form(cell)
		if s.firsts = append(s.firsts, first); s.head.is == met {
			if first = unmet; s.begins(cell) {
				first = met
			}
		}
		s.heads = append(s.heads, first)
	}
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
	end := written(row)
	x, stop, step := 0, end, 1
	if s.back {
		x, stop, step = stop-1, -1, -1
	} else if line == s.from.Line {
		x = max(min(s.from.X, stop-1)+1, 0)
	}
	want := s.want
	for ; x != stop; x += step {
		if s.at == 0 {
			if x = s.head.next(row[:end], x, s.back, s.heads); x == stop {
				break
			}
		}
		c := &row[x]
		if c.Attrs&terminal.AttrSpacer != 0 {
			continue
		}
		at, r := s.at, c.Rune
		if r >= core.ClusterFirst {
			r = firstOf(r, s.firsts)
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

// longest is the cells of a line that an Expression reads as one: a longer one is read in parts of as many. And
// sizeMost bounds what an expression makes of each rune, by size
const (
	longest  = 1 << 16
	sizeMost = 1 << 11
)

// Expression looks for what a regular expression of Go's finds in lines it is handed some at a time, those
// Next names, as a Search is handed them: the match that begins nearest to a cell, back or forth, of all that
// regexp finds in each whole line from its first cell on, but those of no rune. So both ways go over the same
// ones. A line is what a Search reads, in Unicode's composed form.
type Expression struct {
	re   *regexp.Regexp
	back bool
	from Spot
	base int64 // the number line 0 has in its session, by which a line too long is parted alike whoever asks

	end, oldest int64 // the line past the newest there was as it began, and the oldest there is
	begun       bool
	seeks       bool // the line from is in is looked for its first row yet, or back for its last

	// The rows held, of cols cells each, from lo up to hi: at lo something to be read begins, or back at hi
	// it ends. Those of a step before lie in the storage that the next one's come to
	lo, hi     int64
	cols, most int // and how many rows a line is read as one of
	cells      []core.Cell
	held, room []core.Cell // their storage, and the other
	wraps      []bool
	longest    int
	cut        bool // a line was read in parts

	names  []string // the clusters' runes, composed
	text   []byte   // what is matched, and where each cell's of it begins
	places []place
}

type place struct{ at, cell int32 }

// NewExpression looks for what text, an expression, matches: the match that begins nearest before from, back,
// or after it, line 0 being number base of its session. As with a Search letters match in either case but where
// text has a capital, one that is no part of how an expression is written; and (?i) and (?-i) say otherwise. One
// that regexp does not take, or that asks for more of each rune than sizeMost, is refused.
func NewExpression(text string, from Spot, back bool, base uint64) (*Expression, error) {
	text = norm.NFC.String(text)
	is, err := syntax.Parse(text, syntax.Perl)
	if err != nil {
		return nil, errors.New(strings.TrimPrefix(err.Error(), "error parsing regexp: "))
	}
	if size(is) > sizeMost {
		return nil, errors.New("too large an expression")
	}
	if !capital(text) {
		text = "(?i)" + text
	}
	re, err := regexp.Compile(text)
	if err != nil {
		return nil, err
	}
	return &Expression{re: re, back: back, from: from, base: int64(base), cols: 1, most: 1, longest: longest}, nil
}

// size is at least the instructions that an expression comes to, each of which may look at a rune: Go
// bounds how often one is said to be repeated, and not what comes of that
func size(e *syntax.Regexp) (n int) {
	for _, of := range e.Sub {
		n += size(of)
	}
	switch e.Op {
	case syntax.OpLiteral:
		n = len(e.Rune)
	case syntax.OpRepeat:
		n = (n + 1) * max(e.Min+1, e.Max)
	case syntax.OpCapture, syntax.OpStar: // of what may be nothing one is a plus that may be left out
		n += 2
	case syntax.OpPlus, syntax.OpQuest:
		n++
	case syntax.OpAlternate:
		n += len(e.Sub) - 1
	}
	return max(n, 1)
}

// capital is whether an expression has an upper-case letter that it is to match: none behind a backslash, nor
// in the name of a class or a group, nor among a group's flags
func capital(text string) bool {
	for text != "" {
		r, n := utf8.DecodeRuneInString(text)
		if strings.HasPrefix(text, `\Q`) {
			said, rest, _ := strings.Cut(text[2:], `\E`)
			if strings.ContainsFunc(said, unicode.IsUpper) {
				return true
			}
			text = rest
			continue
		}
		skip := ofSyntax.FindString(text)
		if skip == "" && unicode.IsUpper(r) {
			return true
		}
		text = text[max(n, len(skip)):]
	}
	return false
}

// ofSyntax is what of an expression is how it is written, where that may hold a capital
var ofSyntax = regexp.MustCompile(`^(?:\\[pP]\{[^}]*\}|\\[pP].|\\x\{[^}]*\}|\\x..|\\.|\(\?P?<[^>]*>|\(\?[a-zA-Z-]*)`)

// Cut is whether a line was too long to be read as one, so that a match over a cut in it is not found
func (e *Expression) Cut() bool { return e.cut }

// Next is as a Search's: once it names none, and Read had that, there is no match
func (e *Expression) Next(oldest, end int64, most int) (first int64, n int) {
	if !e.begun {
		if e.begun, e.seeks, e.end = true, true, end; e.from.Line >= end { // the newest is not as far on as it was
			e.from = Spot{end - 1, math.MaxInt32}
		}
		if e.lo = e.from.Line; e.lo < oldest {
			e.lo, e.seeks = oldest, false
		} else if !e.back {
			e.lo++
		}
		e.hi = e.lo
	}
	e.oldest, e.end = oldest, min(end, e.end)
	if e.seeks && (!e.back && e.lo <= oldest || e.back && e.hi >= e.end) {
		e.sought()
	}
	if e.back != e.seeks {
		first = max(e.lo-int64(most), oldest)
		return first, int(max(e.lo-first, 0))
	}
	if e.hi < oldest { // history let go of those between, and back of all there was to read
		e.lo, e.hi, e.cells, e.wraps = oldest, oldest, nil, nil
		if e.back {
			e.seeks = false
			return oldest, 0
		}
	}
	return e.hi, int(max(min(int64(most), e.end-e.hi), 0))
}

// Read is as a Search's, and is to be had the none that Next named last too
func (e *Expression) Read(cells []core.Cell, cols int, first int64, wraps []uint64, names []string) (Selection, bool) {
	e.cols, e.most = cols, max(e.longest/cols, 1)
	n, on := len(cells)/cols, make([]bool, 0, len(cells)/cols+len(e.wraps))
	for y := range n {
		on = append(on, y>>6 < len(wraps) && wraps[y>>6]>>(y&63)&1 != 0)
	}
	ahead, behind := e.cells, cells
	if e.back != e.seeks {
		ahead, behind = cells, e.cells
		e.lo, e.wraps = e.lo-int64(n), append(on, e.wraps...)
	} else {
		e.hi, e.wraps = e.hi+int64(n), append(e.wraps, on...)
	}
	held := append(append(e.room[:0], ahead...), behind...)
	e.cells, e.room = held, e.held
	e.held = held
	for _, cell := range names[min(len(e.names), len(names)):] {
		e.names = append(e.names, norm.NFC.String(cell))
	}
	if e.seeks && !e.sought() {
		return Selection{}, false
	}
	for from, to := e.part(n == 0); from < to; from, to = e.part(n == 0) {
		m, ok := e.match(from, to)
		if at := int(to - e.lo); e.back {
			at = int(from - e.lo)
			e.hi, e.cells, e.wraps = from, e.cells[:at*e.cols], e.wraps[:at]
		} else {
			e.lo, e.cells, e.wraps = to, e.cells[at*e.cols:], e.wraps[at:]
		}
		if ok {
			return m, true
		}
	}
	return Selection{}, false
}

// on is whether row y, one of those held, wraps
func (e *Expression) on(y int64) bool { return e.wraps[y-e.lo] }

// parted is the first row past y at which a line too long is parted, by its number in the session
func (e *Expression) parted(y int64) int64 {
	most := int64(e.most)
	return y + most - ((y+e.base)%most+most)%most
}

// sought ends the look for where the line begins that from is in, or back where it ends, and lets go of the
// rows past that, once that is held: or it is too long, and is parted there
func (e *Expression) sought() bool {
	y, most := e.from.Line, int64(e.most)
	if e.back {
		for ; y < e.hi && e.on(y); y++ {
		}
		switch {
		case y < e.hi:
			y++
		case y-e.from.Line > most:
			y, e.cut = e.parted(e.from.Line), true
		case e.hi < e.end:
			return false
		}
		at := int(y - e.lo)
		e.hi, e.seeks, e.cells, e.wraps = y, false, e.cells[:at*e.cols], e.wraps[:at]
		return true
	}
	for ; y > e.lo && e.on(y-1); y-- {
	}
	switch {
	case y > e.lo:
	case e.hi-y > most:
		y, e.cut = e.parted(e.from.Line)-most, true
	case e.lo > e.oldest:
		return false
	}
	at := int(y - e.lo)
	e.lo, e.seeks, e.cells, e.wraps = y, false, e.cells[at*e.cols:], e.wraps[at:]
	return true
}

// part is the rows of the next line, from one up to another, or of a part of one too long: none where more of
// it is to be read first, which last says there is none of
func (e *Expression) part(last bool) (from, to int64) {
	from, to = e.lo, e.hi
	if from == to {
		return 0, 0
	}
	whole, long := last, false
	if e.back {
		for from = to - 1; from > e.lo && e.on(from-1); from-- {
		}
		whole = whole || from > e.lo || from <= e.oldest
		if long = to-from > int64(e.most); long {
			from = e.parted(to-1) - int64(e.most)
		}
	} else {
		for to = from; to < e.hi && e.on(to); to++ {
		}
		if whole = whole || to < e.hi || e.hi >= e.end; to < e.hi {
			to++
		}
		if long = to-from > int64(e.most); long {
			to = e.parted(from)
		}
	}
	if e.cut = e.cut || long; !whole && !long {
		return 0, 0
	}
	return from, to
}

// match is the match in the rows held from one up to another, a line or a part of one
func (e *Expression) match(from, to int64) (m Selection, ok bool) {
	e.text, e.places = e.text[:0], e.places[:0]
	for y := from; y < to; y++ {
		at := int(y-e.lo) * e.cols
		row := e.cells[at : at+e.cols]
		for x, c := range row[:written(row)] {
			if c.Attrs&terminal.AttrSpacer != 0 {
				continue
			}
			e.places = append(e.places, place{int32(len(e.text)), int32(int(y-from)*e.cols + x)})
			switch i := int(c.Rune - core.ClusterFirst); {
			case c.Rune == 0:
				e.text = append(e.text, ' ')
			case c.Rune < 0x340: // none before is another one composed
				e.text = utf8.AppendRune(e.text, c.Rune)
			case i >= 0 && i < len(e.names):
				e.text = append(e.text, e.names[i]...)
			default:
				if is := composed()[c.Rune]; is != "" {
					e.text = append(e.text, is...)
				} else {
					e.text = utf8.AppendRune(e.text, c.Rune)
				}
			}
		}
	}
	spot := func(at int) (Spot, bool) { // that of the cell byte at is of, and whether that is wide
		p := e.places[sort.Search(len(e.places), func(i int) bool { return int(e.places[i].at) > at })-1]
		y := from + int64(int(p.cell)/e.cols)
		x := int(p.cell) % e.cols
		return Spot{y, x}, e.cells[int(y-e.lo)*e.cols+x].Attrs&terminal.AttrWide != 0
	}
	for _, most := range [...]int{1, -1} { // most often there is none, or the first is it
		if e.back {
			most = -1
		}
		all := e.re.FindAllIndex(e.text, most)
		for _, at := range all {
			if at[0] == at[1] {
				continue
			}
			var is Selection
			is.Start, _ = spot(at[0])
			if e.back && !is.Start.before(e.from) {
				return m, ok
			}
			var wide bool
			if is.End, wide = spot(at[1] - 1); wide {
				is.End.X++
			}
			if !e.back && !e.from.before(is.Start) {
				continue
			}
			if m, ok = is, true; !e.back {
				return m, ok
			}
		}
		if e.back || len(all) == 0 {
			break
		}
	}
	return m, ok
}

// composed is the runes that are another, or several, composed: those kept for another's sake
var composed = sync.OnceValue(func() map[rune]string {
	of := make(map[rune]string)
	for _, all := range begun() {
		for _, r := range all {
			if is := norm.NFC.String(string(r)); is != string(r) {
				of[r] = is
			}
		}
	}
	return of
})
