package view

import (
	"fmt"
	"math/rand/v2"
	"regexp"
	"regexp/syntax"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/terminal"
	"golang.org/x/text/unicode/norm"
)

// glyph is what a cell of a session's text holds, a rune and those that join it, and the
// cells it lies in, a line feed in none
type glyph struct {
	runes       string
	first, last Spot
}

// held is a session's lines as its core gives them, from the oldest on, line 0 its top row
type held struct {
	cols, history, n int
	cells            []core.Cell
	wraps            []uint64
	names            []string
}

func hold(k *vt.VT) held {
	st := k.State()
	h := held{cols: int(st.Cols), history: int(st.History), n: int(st.History + st.Rows)}
	h.cells, h.wraps = make([]core.Cell, h.n*h.cols), k.Wraps(nil, -h.history, h.n)
	k.Rows(h.cells, -h.history, h.n)
	for n := range rune(st.Clusters) {
		h.names = append(h.names, string(k.Cluster(nil, core.ClusterFirst+n)))
	}
	return h
}

func (h *held) on(y int) bool { return h.wraps[y>>6]>>(y&63)&1 != 0 }

// whole is h's text as a copy of all of it has it
func (h *held) whole() (all []glyph) {
	for y := range h.n {
		row, line := h.cells[y*h.cols:(y+1)*h.cols], int64(y-h.history)
		end := h.cols
		for end > 0 && row[end-1].Rune == 0 {
			end--
		}
		for x, c := range row[:end] {
			g := glyph{string(max(c.Rune, ' ')), Spot{line, x}, Spot{line, x}}
			if c.Rune >= core.ClusterFirst {
				g.runes = h.names[c.Rune-core.ClusterFirst]
			}
			if c.Attrs&terminal.AttrWide != 0 {
				g.last.X++
			}
			if c.Attrs&terminal.AttrSpacer == 0 {
				all = append(all, g)
			}
		}
		if !h.on(y) {
			all = append(all, glyph{runes: "\n"})
		}
	}
	return all
}

// laidOut is text as a core lays it, what each cell holds of it; a rune that joins, with none
// before it, is by itself, as it is in no cell
func laidOut(text string) (cells []string) {
	for r, n := utf8.DecodeRuneInString(text); n > 0 && terminal.RuneWidth(r) == 0; r, n = utf8.DecodeRuneInString(text) {
		cells, text = append(cells, text[:n]), text[n:]
	}
	k := vt.New(2*len(text)+2, 1, 0)
	k.Feed([]byte(text))
	h := hold(k)
	for _, g := range h.whole() {
		cells = append(cells, g.runes)
	}
	return cells[:len(cells)-1] // but the line's end
}

// apart is what a cell holds taken apart, each letter from its marks but Hangul's, whose parts
// are put together
func apart(cell string) []rune {
	runes := parts[cell]
	if runes == nil {
		if runes = []rune(norm.NFD.String(cell)); terminal.RuneWidth(runes[0]) == 2 && unicode.Is(unicode.Hangul, runes[0]) {
			runes = []rune(norm.NFC.String(cell))
		}
		parts[cell] = runes
	}
	return runes
}

var parts = map[string][]rune{}

// scanned is the match a plain scan of all finds: of every place text lies, the nearest to
// from. A cell is of text where its first rune is, and every other text has there is among
// its others, each cell's taken apart.
func scanned(all []glyph, text string, from Spot, back bool) (found Selection, ok bool) {
	var want, held [][]rune
	for _, cell := range laidOut(text) {
		want = append(want, apart(cell))
	}
	for _, g := range all {
		held = append(held, apart(g.runes))
	}
	capital := strings.ToLower(text) != text
	is := func(a, b rune) bool { return a == b || !capital && strings.EqualFold(string(a), string(b)) }
	for i := 0; i+len(want) <= len(all); i++ {
		same := true
		for j := 0; j < len(want) && same; j++ {
			has, asks := held[i+j], want[j]
			same = is(has[0], asks[0])
			for _, r := range asks[1:] {
				same = same && slices.ContainsFunc(has[1:], func(q rune) bool { return is(q, r) })
			}
		}
		at := all[i].first
		switch {
		case !same:
		case back && at.before(from):
			found, ok = Selection{at, all[i+len(want)-1].last}, true
		case !back && from.before(at):
			return Selection{at, all[i+len(want)-1].last}, true
		}
	}
	return found, ok
}

// searched is what a Search finds in h, handed most lines at a time
func (h *held) searched(text string, from Spot, back bool, most int) (Selection, bool) {
	s := NewSearch(text, from, back)
	for steps := 0; ; steps++ {
		first, n := s.Next(-int64(h.history), int64(h.n-h.history), most)
		if n == 0 {
			return Selection{}, false
		}
		at, wraps := int(first)+h.history, make([]uint64, (n+63)>>6)
		for y := range n {
			if h.on(at + y) {
				wraps[y>>6] |= 1 << (y & 63)
			}
		}
		if m, ok := s.Read(h.cells[at*h.cols:(at+n)*h.cols], h.cols, first, wraps, h.names); ok {
			return m, true
		}
		if steps > 2*h.n+2 {
			panic("the search never ends")
		}
	}
}

// randomLines is a core of lines of random runes, some wide, some of another's case and some
// that join the one before, with erased cells among them, rows that wrap and rows that wrap
// though both their halves are erased
func randomLines(r *rand.Rand) held {
	runes := [][]rune{[]rune("aaAbBс ﬀСкК中Σσς  "), []rune("aaab"), []rune("a中"),
		[]rune("aab\u0301\u0301\u0308"), []rune("aA \u0301\u0345\u0399é中👩\u200d\u200d🚀🏽\ufe0f"),
		[]rune("eeéÉèẹ\u0301\u0323\u0300ӧӦо\u0308ﬀΩ\u2126kK\u212a"), []rune("가각까\u1100\u1100\u1161\u1161\u11a8\u0301e")}[r.IntN(7)]
	cols, ends := 1+r.IntN(12), r.IntN(4) > 0
	if !ends { // all is one line, a long one
		cols *= 3
	}
	k := vt.New(cols, 1+r.IntN(5), r.IntN(30))
	for range 1 + r.IntN(30) {
		for range r.IntN(3 * cols) {
			switch r.IntN(12) {
			case 0:
				fmt.Fprintf(feeder{k}, "\x1b[%dC", 1+r.IntN(3))
			case 1:
				fmt.Fprintf(feeder{k}, "\x1b[%dX", 1+r.IntN(4))
			default:
				k.Feed([]byte(string(runes[r.IntN(len(runes))])))
			}
		}
		if r.IntN(6) == 0 && cols > 1 { // the row under the cursor, half by half
			fmt.Fprintf(feeder{k}, "\x1b[1K\x1b[K")
		}
		if ends && r.IntN(4) > 0 {
			k.Feed([]byte("\r\n"))
		}
	}
	h := hold(k)
	for y := range h.n { // a resize may leave any row wrapping, the last among them
		if r.IntN(10) == 0 {
			h.wraps[y>>6] |= 1 << (y & 63)
		}
	}
	return h
}

type feeder struct{ k *vt.VT }

func (f feeder) Write(p []byte) (int, error) { f.k.Feed(p); return len(p), nil }

// Whatever a session's lines hold and wherever it goes from, a search finds what a plain
// scan of its whole text does, back and forth, however many lines it is handed at a time,
// and nothing where there is none: a letter whatever its marks, and one typed with some
// where they are among them, whether either was written as one rune or as several
func TestASearchFindsWhatAPlainScanFinds(t *testing.T) {
	t.Parallel()
	found, across, marked, without, long, other := 0, 0, 0, 0, 0, 0
	for seed := range uint64(60000) {
		r := rand.New(rand.NewPCG(seed, 1))
		h := randomLines(r)
		all := append(h.whole(), glyph{runes: "\n"})
		var text []rune
		switch at := r.IntN(len(all)); r.IntN(4) {
		case 0: // of the runes there are, but in an order that may be nowhere
			for range 1 + r.IntN(4) {
				some := []rune(all[r.IntN(len(all))].runes)
				text = append(text, some[r.IntN(len(some)):]...)
			}
		default: // what is there, whatever its case and its form, with all that joins it, some or none
			keeps := r.IntN(3)
			for _, g := range all[at:min(at+1+r.IntN(1+r.IntN([]int{40, 200}[r.IntN(2)])), len(all))] {
				for i, q := range []rune(g.runes) {
					if i > 0 && r.IntN(2) >= keeps {
						continue
					}
					if text = append(text, q); r.IntN(3) == 0 {
						text[len(text)-1] = []rune(strings.ToLower(string(q)))[0]
					}
				}
			}
		}
		if in := r.IntN(4); in < 2 {
			text = []rune([...]norm.Form{norm.NFC, norm.NFD}[in].String(string(text)))
		}
		if r.IntN(8) == 0 { // and one mark more than is there
			text = slices.Insert(text, 1+r.IntN(len(text)), '\u0301')
		}
		want := strings.ReplaceAll(string(text), "\n", "")
		if want == "" {
			continue
		}
		from := Spot{int64(r.IntN(h.n+4) - h.history - 2), r.IntN(h.cols+3) - 1}
		back, most := r.IntN(2) == 0, 1+r.IntN(1+r.IntN(20))
		m, ok := scanned(all, want, from, back)
		got, gotOK := h.searched(want, from, back, most)
		if ok != gotOK || got != m {
			t.Fatalf("seed %d: %q from %+v, back %v, %d lines at a time: found %+v, %v; a scan finds %+v, %v, in\n%q", seed, want, from, back, most,
				got, gotOK, m, ok, text)
		}
		if ok {
			if found++; m.End.Line/int64(most) != m.Start.Line/int64(most) {
				across++
			}
			there := ""
			for _, g := range all {
				if !g.first.before(m.Start) && !m.End.before(g.first) && g.runes != "\n" {
					there += g.runes
				}
			}
			if joins := strings.ContainsFunc(want, func(q rune) bool { return terminal.RuneWidth(q) == 0 }); joins {
				if marked++; len(laidOut(want)) > 64 { // the places of a word of bits
					long++
				}
			}
			if utf8.RuneCountInString(there) > utf8.RuneCountInString(want) {
				without++
			}
			if same := norm.NFD.String(there) == norm.NFD.String(want); same && there != want {
				other++
			}
		}
	}
	if found < 10000 || across < 1000 || marked < 2000 || without < 2000 || long < 20 || other < 500 {
		t.Errorf("%d searches found, %d of them across the lines of a step, %d of a text with marks, %d of a long one, %d where there are more, %d written otherwise: too few to tell",
			found, across, marked, long, without, other)
	}
}

// A search reads history that shrinks and grows meanwhile to its end: no line that came
// after it began, and none let go of since
func TestASearchEndsWhateverALineComesTo(t *testing.T) {
	cells := make([]core.Cell, 4*4)
	for _, back := range []bool{false, true} {
		s := NewSearch("x", Spot{-500, 2}, back)
		oldest, end, read := int64(-1000), int64(10), 0
		for {
			first, n := s.Next(oldest, end, 4)
			if n == 0 {
				break
			}
			if first < oldest || first+int64(n) > 10 {
				t.Fatalf("back %v: it reads from %d, %d lines, of those from %d to 10 as it began", back, first, n, oldest)
			}
			s.Read(cells[:n*4], 4, first, nil, nil)
			read, oldest, end = read+n, oldest+3, end+100
		}
		if most := 510; read == 0 || read > most {
			t.Errorf("back %v: it read %d lines, want some and %d at most", back, read, most)
		}
	}
}

// A match is of lines that follow one another: none is made of those either side of what
// history let go of as they were read
func TestAMatchIsOfLinesThatFollowOneAnother(t *testing.T) {
	for _, oldest := range []int64{-9, -5} { // as the second line is read
		s := NewSearch("ab", Spot{-9, -1}, false)
		read := func(oldest int64, r rune) bool { // a line of r that wraps
			first, n := s.Next(oldest, 1, 1)
			_, found := s.Read([]core.Cell{{Rune: r}}[:n], 1, first, []uint64{1}, nil)
			return found
		}
		read(-9, 'a')
		if found := read(oldest, 'b'); found != (oldest == -9) {
			t.Errorf("a on line -9 and b on the oldest held then, %d: found %v", oldest, found)
		}
	}
}

// A letter written as one rune with its mark is one that has the mark behind it, whichever of the two is
// searched for, and is found by the letter alone; a syllable of Hangul is one letter, however written
func TestALetterAndItsMarkAreOneHoweverWritten(t *testing.T) {
	k := vt.New(60, 1, 0)
	k.Feed([]byte("caf\u00e9 cafe\u0301 caf\u00e8 cafe CAF\u00c9 \uac01 \u1100\u1161\u11a8 \uac00 \u0439 \u0438\u0306"))
	h := hold(k)
	for text, want := range map[string][]int{"caf\u00e9": {0, 5, 20}, "cafe\u0301": {0, 5, 20}, "cafe\u0300": {10}, "cafe": {0, 5, 10, 15, 20}, "CAFE\u0301": {20},
		"\uac01": {25, 28}, "\u1100\u1161\u11a8": {25, 28}, "\uac00": {31}, "\u0439": {34, 36}, "\u0438": {34, 36}, "\u0438\u0308": nil} {
		for _, back := range []bool{false, true} {
			var got []int
			from := Spot{0, -1}
			if back {
				from.X = 60
			}
			for m, ok := h.searched(text, from, back, 9); ok; m, ok = h.searched(text, from, back, 9) {
				got, from = append(got, m.Start.X), m.Start
			}
			if slices.Sort(got); !slices.Equal(got, want) {
				t.Errorf("%+q, back %v, is found at %v, want %v", text, back, got, want)
			}
		}
	}
}

// The letters of a text with no capital match in either case, past ASCII too, and those of
// one that holds a capital as they are
func TestACapitalMatchesAsItIs(t *testing.T) {
	k := vt.New(40, 1, 0)
	k.Feed([]byte("Ошибка ошибка ERROR Error error"))
	h := hold(k)
	for text, want := range map[string][]int{"ошибка": {0, 7}, "Ошибка": {0}, "error": {14, 20, 26}, "Error": {20}, "RROR": {15}, "ERRor": nil, "r e": {18, 24}, " ": {6, 13, 19, 25}} {
		var got []int
		for from := (Spot{0, -1}); ; {
			m, ok := h.searched(text, from, false, 9)
			if !ok {
				break
			}
			got, from = append(got, m.Start.X), m.Start
		}
		if !slices.Equal(got, want) {
			t.Errorf("%q is found at %v, want %v", text, got, want)
		}
	}
}

// anyExpression is one of depth at most, of the runes there are
func anyExpression(r *rand.Rand, all []glyph, depth int) string {
	some := func() string { return anyExpression(r, all, depth-1) }
	switch n := r.IntN(12); {
	case depth > 0 && n < 3:
		return some() + some()
	case depth > 0 && n < 7:
		return "(?:" + some() + ")" + []string{"*", "+", "?", "*?", "{2}", "{1,3}", "{2,}"}[r.IntN(7)]
	case depth > 0 && n == 7:
		return "(" + some() + "|" + some() + ")"
	}
	switch n := r.IntN(10); {
	case n < 6:
		of := all[r.IntN(len(all))].runes
		if r.IntN(3) == 0 {
			of = strings.ToLower(of)
		}
		return regexp.QuoteMeta(strings.ReplaceAll(of, "\n", "$"))
	case n == 6:
		return "[" + regexp.QuoteMeta(strings.ReplaceAll(all[r.IntN(len(all))].runes, "\n", "a")) + " b]"
	}
	return []string{".", "^", "$", `\s`, `\S`, `\b`, `\pL`, "[^a]", "(?-i)", "a", "é", ""}[r.IntN(12)]
}

// matched is what regexp finds of nearest to from in the lines of h, a match's cells from the one that has its
// first byte to the one with its last. A line of more than most rows is parted at each whose number is a multiple
// of that, the first screen row's being base.
func (h *held) matched(re *regexp.Regexp, from Spot, back bool, most int, base int64) (found Selection, ok bool) {
	rows := make([][]glyph, h.n)
	for _, g := range h.whole() {
		if g.runes != "\n" {
			rows[int(g.first.Line)+h.history] = append(rows[int(g.first.Line)+h.history], g)
		}
	}
	for lo := 0; lo < h.n; {
		end := lo + 1
		for end < h.n && h.on(end-1) {
			end++
		}
		for long := end-lo > most; lo < end; {
			text, of := "", []Selection(nil)
			for y := lo; lo < end && (lo == y || !long || (int64(lo-h.history)+base)%int64(most) != 0); lo++ {
				for _, g := range rows[lo] {
					is := norm.NFC.String(g.runes)
					text += is
					of = append(of, slices.Repeat([]Selection{{g.first, g.last}}, len(is))...)
				}
			}
			for _, m := range re.FindAllStringIndex(text, -1) {
				switch {
				case m[0] == m[1]:
				case back && of[m[0]].Start.before(from):
					found, ok = Selection{of[m[0]].Start, of[m[1]-1].End}, true
				case !back && from.before(of[m[0]].Start):
					return Selection{of[m[0]].Start, of[m[1]-1].End}, true
				}
			}
		}
	}
	return found, ok
}

// Whatever a session's lines hold and wherever it goes from, an expression finds what regexp does in the lines
// joined, back and forth, however many rows it is handed at a time and however they wrap; a line longer than it
// reads as one it reads in parts, the same ones each way, and says so
func TestAnExpressionFindsWhatRegexpDoes(t *testing.T) {
	t.Parallel()
	found, across, none, cut := 0, 0, 0, 0
	for seed := range uint64(40000) {
		r := rand.New(rand.NewPCG(seed, 2))
		h := randomLines(r)
		all := append(h.whole(), glyph{runes: "\n"})
		text := anyExpression(r, all, r.IntN(4))
		from := Spot{int64(r.IntN(h.n+4) - h.history - 2), r.IntN(h.cols+3) - 1}
		back, most, rows, base := r.IntN(2) == 0, 1+r.IntN(1+r.IntN(20)), 1+r.IntN(1+r.IntN(40)), uint64(1000+r.IntN(50))
		if r.IntN(2) == 0 {
			rows = 1000
		}
		e, err := NewExpression(text, from, back, base)
		if err != nil {
			t.Fatalf("seed %d: %q is refused: %v", seed, text, err)
		}
		e.longest = rows * h.cols
		folds := "(?i)"
		if strings.ContainsFunc(regexp.MustCompile(`\\pL|\\S`).ReplaceAllString(text, ""), unicode.IsUpper) {
			folds = ""
		}
		want, ok := h.matched(regexp.MustCompile(folds+norm.NFC.String(text)), from, back, rows, int64(base))
		got, gotOK := Selection{}, false
		for steps := 0; ; steps++ {
			first, n := e.Next(-int64(h.history), int64(h.n-h.history), most)
			at, wraps := int(first)+h.history, make([]uint64, (n+63)>>6)
			for y := range n {
				if h.on(at + y) {
					wraps[y>>6] |= 1 << (y & 63)
				}
			}
			if got, gotOK = e.Read(h.cells[at*h.cols:(at+n)*h.cols], h.cols, first, wraps, h.names); gotOK || n == 0 {
				break
			}
			if steps > 2*h.n+2 {
				t.Fatalf("seed %d: %q never ends", seed, text)
			}
		}
		if ok != gotOK || got != want {
			t.Fatalf("seed %d: %q from %+v, back %v, %d rows at a time, a line of %d at most from %d on: found %+v, %v; regexp finds %+v, %v, in\n%v", seed, text, from, back, most, rows,
				base, got, gotOK, want, ok, all)
		}
		if found++; !ok {
			found--
			none++
		} else if want.Start.Line != want.End.Line {
			across++
		}
		if e.Cut() {
			cut++
		}
	}
	if found < 10000 || none < 5000 || across < 700 || cut < 2000 {
		t.Errorf("%d expressions found something, %d of them across rows, and %d nothing; %d had a line cut: too few to tell", found, across, none, cut)
	}
}

// Back from a line that goes on for ever, whose end is looked for first, a search ends with nothing found once history
// let go of all that it went by
func TestAnExpressionEndsAsHistoryLetsGoOfItsLine(t *testing.T) {
	const cols, most = 10, 128
	e, err := NewExpression("x", Spot{Line: 5, X: 3}, true, 0)
	if err != nil {
		t.Fatal(err)
	}
	wraps := []uint64{^uint64(0), ^uint64(0)}
	for oldest := range int64(4) {
		first, n := e.Next(oldest*400, 1000+oldest*400, most)
		if m, ok := e.Read(make([]core.Cell, n*cols), cols, first, wraps, nil); ok {
			t.Fatalf("it finds %+v", m)
		} else if n == 0 {
			return
		}
	}
	t.Error("it goes on")
}

// An expression's letters match in either case unless one that it is to match is a capital: none of how it is
// written. One that regexp does not take is refused by what it says, and one that asks for too much of each
// rune by its size, which is no less than what regexp makes of any
func TestAnExpressionIsReadAsItIsWritten(t *testing.T) {
	for text, want := range map[string]bool{`error`: false, `Error`: true, `\S+\W\D\B`: false, `\Sa\SB`: true, `\pL\PN`: false, `\pLX`: true, `\p{Greek}\P{Lu}`: false, `\p{Greek}A`: true,
		`(?P<Name>a)(?<B>b)`: false, `(?P<n>A)`: true, `(?U)a+`: false, `(?U)A`: true, `(?U:a)`: false, `\x4A`: false, `\x{4A}`: false, `\x4AB`: true, `\Qa.\E`: false, `\QA`: true, `\Qa\EA`: true,
		`[^A]`: true, `[a-z]`: false, `Ω`: true, `ω`: false, ``: false, `\`: false} {
		if got := capital(text); got != want {
			t.Errorf("%q has a capital: %v, want %v", text, got, want)
		}
	}
	for text, want := range map[string]string{`a(b`: "missing closing ): `a(b`", `*a`: "missing argument to repetition operator: `*`", `a\`: "trailing backslash at end of expression: ``",
		strings.Repeat("a", 900) + `{9}` + strings.Repeat("(b{999})", 3): "too large an expression", `a{1,1000}`: ""} {
		said := ""
		if _, err := NewExpression(text, Spot{}, false, 0); err != nil {
			said = err.Error()
		}
		if said != want {
			t.Errorf("%.20q is answered %q, want %q", text, said, want)
		}
	}
	all := []glyph{{runes: "a"}, {runes: "中"}, {runes: "Ab"}}
	for seed := range uint64(20000) {
		text := anyExpression(rand.New(rand.NewPCG(seed, 3)), all, 5)
		is, err := syntax.Parse(text, syntax.Perl)
		if err != nil {
			continue
		}
		prog, err := syntax.Compile(is.Simplify())
		if err != nil {
			t.Fatal(err)
		}
		if n := len(prog.Inst) - 2; n > size(is) { // its first and its last are of all
			t.Fatalf("%q comes to %d instructions, and is said to be of %d", text, n, size(is))
		}
	}
}
