package edit

import "strings"

// objects are what each takes around a place, n of them or the nth one out, or false where there is none
var objects = map[Command]func(t *Text, at Pos, n int) (region, bool){
	InnerWord:       wordsAt(false, false),
	AroundWord:      wordsAt(false, true),
	InnerBlankWord:  wordsAt(true, false),
	AroundBlankWord: wordsAt(true, true),

	InnerDoubleQuotes: quotes('"', false), AroundDoubleQuotes: quotes('"', true),
	InnerSingleQuotes: quotes('\'', false), AroundSingleQuotes: quotes('\'', true),
	InnerBackQuotes: quotes('`', false), AroundBackQuotes: quotes('`', true),

	InnerParens: blocks(0, false), AroundParens: blocks(0, true),
	InnerBrackets: blocks(2, false), AroundBrackets: blocks(2, true),
	InnerBraces: blocks(4, false), AroundBraces: blocks(4, true),
	InnerAngles: blocks(6, false), AroundAngles: blocks(6, true),
}

// wordsAt is n words, or runs of blanks, from the one at a place on; around, each with the blanks behind it, and
// where the last has none those ahead of the first
func wordsAt(big, around bool) func(t *Text, at Pos, n int) (region, bool) {
	return func(t *Text, at Pos, n int) (region, bool) {
		w := walk{t, at, big}
		for class := w.class(); w.at.At > 0; {
			was := w.at
			if w.backward(); w.class() != class {
				w.at = was
				break
			}
		}
		from, white, ok := w.at, false, true
		for i := range n {
			if i > 0 && w.rest() == "" && w.forth() == stuck {
				return region{}, false
			}
			if white, ok = w.takes(around); !ok {
				return region{}, false
			}
		}
		if around && !white && from.At > 0 {
			if back := (walk{t, from, big}); back.backward() == went && back.class() == blank {
				for back.at.At > 0 && back.class() == blank {
					if back.backward(); back.class() != blank {
						back.forth()
						break
					}
				}
				if back.at.At > 0 {
					from = back.at
				}
			}
		}
		return region{from: from, to: w.at}, true
	}
}

// takes goes past the run of characters of one class it is at; around, past the word and the blanks behind it, or
// the blanks and the word behind them, and reports whether there were any behind the word: not ok where blanks have
// no word behind them
func (w *walk) takes(around bool) (white, ok bool) {
	past := func() {
		for class := w.class(); w.rest() != "" && w.class() == class; {
			w.forth()
		}
	}
	began := w.class()
	if past(); !around {
		return false, true
	}
	if began == blank {
		for w.class() == blank {
			if w.forth() == stuck {
				return false, false
			}
			if w.empty() { // which is a word here
				break
			}
		}
		past()
		return true, true
	}
	if w.rest() != "" && w.class() == blank {
		past()
		return true, true
	}
	return false, true
}

// quotes is the text between two quotes of its line, that the place is within or that is the next: around, with
// those and the blanks behind them, or else ahead
func quotes(quote byte, around bool) func(t *Text, at Pos, n int) (region, bool) {
	return func(t *Text, at Pos, n int) (region, bool) {
		s := t.lines[at.Line]
		from, to := quoted(s, quote, at.At)
		if from < 0 {
			return region{}, false
		}
		switch {
		case around:
			end := len(s) - len(strings.TrimLeft(s[to+1:], " \t"))
			if end == to+1 {
				from = len(strings.TrimRight(s[:from], " \t"))
			}
			to = end
		case n > 1: // the quotes, and no blanks
			to++
		default:
			from++
		}
		return region{from: Pos{at.Line, from}, to: Pos{at.Line, to}}, true
	}
}

// quoted is where the two quotes of s are that byte at stands between, or on one of; or that come behind it, where
// none stands ahead. From is below 0 for none.
func quoted(s string, quote byte, at int) (from, to int) {
	next := func(i int, escapes bool) int {
		for ; i < len(s); i++ {
			if s[i] == '\\' && escapes {
				i++
			} else if s[i] == quote {
				return i
			}
		}
		return -1
	}
	if at < len(s) && s[at] == quote { // which may open or close: counted from the line's start
		for from = 0; ; from = to + 1 {
			if from = next(from, false); from < 0 || from > at {
				return -1, 0
			}
			if to = next(from+1, true); to < 0 {
				return -1, 0
			}
			if at <= to {
				return from, to
			}
		}
	}
	for from = at - 1; from >= 0; from-- {
		if s[from] == quote && (len(s[:from])-len(strings.TrimRight(s[:from], `\`)))&1 == 0 {
			break
		}
	}
	if from < 0 {
		if from = next(at, false); from < 0 {
			return -1, 0
		}
	}
	if to = next(from+1, true); to < 0 {
		return -1, 0
	}
	return from, to
}

// blocks is what stands between two brackets of a kind, the nth pair out, or where none is around it, the next
// one: around, with those
func blocks(kind int, around bool) func(t *Text, at Pos, n int) (region, bool) {
	return func(t *Text, at Pos, n int) (region, bool) {
		from, ok := at, true
		for i := range n {
			s := t.lines[from.Line]
			if i == 0 && from.At < len(s) && s[from.At] == brackets[kind] && !t.escaped(from) {
				continue
			}
			if from, ok = t.bracket(from, kind, true, false); ok {
				continue
			}
			if from, ok = t.next(at, brackets[kind]); i > 0 || !ok {
				return region{}, false
			}
		}
		to, ok := t.bracket(from, kind, false, false)
		if !ok {
			return region{}, false
		}
		if around {
			return region{from: from, to: t.after(to)}, true
		}
		if from = t.after(from); from.At == len(t.lines[from.Line]) && from.Line < to.Line {
			from = Pos{from.Line + 1, 0}
		}
		if s := t.lines[to.Line][:to.At]; kind == 4 && strings.TrimLeft(s, " \t") == "" && from.Line < to.Line {
			to.At = 0 // a brace behind its line's indent alone
		}
		if to.before(from) {
			to = from
		}
		return region{from: from, to: to}, true
	}
}

// extend has what is selected be an object, or grow by one where something is selected already
func (v *View) extend(object func(t *Text, at Pos, n int) (region, bool), n int) {
	b, was := v.Buffer, v.region()
	if v.at.before(v.anchor) { // it grows backwards
		at := b.ahead(v.at)
		if at == v.at && at.Line > 0 {
			at = b.end(at.Line - 1)
		}
		if r, ok := object(&b.Text, at, n); ok && r.from.before(v.at) {
			v.mode, v.at = Selecting, r.from
			v.keep()
		}
		return
	}
	r, ok := object(&b.Text, v.at, n)
	if !ok {
		return
	}
	if v.anchor != v.at {
		if r.from = v.anchor; !was.to.before(r.to) { // it is selected already: the next one behind it, or out
			at := was.to
			if at.At == len(b.Line(at.Line)) && at.Line+1 < b.Lines() {
				at = Pos{at.Line + 1, 0}
			}
			next, ok := object(&b.Text, at, n)
			if !ok || !was.to.before(next.to) {
				return
			}
			if r.to = next.to; next.from.before(r.from) {
				r.from = next.from
			}
		}
	}
	if v.mode = Selecting; r.from == r.to {
		return
	}
	v.anchor, v.at = r.from, b.ahead(r.to)
	if r.to.At == 0 && r.to.Line > 0 {
		v.at = b.end(r.to.Line - 1)
	}
	v.settle()
	v.keep()
}

// next is where the first of a character is from p on
func (t *Text) next(p Pos, c byte) (Pos, bool) {
	for ; p.Line < len(t.lines); p = (Pos{p.Line + 1, 0}) {
		if i := strings.IndexByte(t.lines[p.Line][p.At:], c); i >= 0 {
			return Pos{p.Line, p.At + i}, true
		}
	}
	return p, false
}
