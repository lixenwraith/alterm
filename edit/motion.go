package edit

import (
	"math"
	"strings"
	"unicode"
	"unicode/utf8"
)

// moved is where a motion goes, and how an operator takes that: up to it, with the character there, or by whole
// lines; large, what it deletes is register 1's; and the column that the cursor keeps to from there on, where it
// is not the one it is in
type moved struct {
	at                     Pos
	inclusive, rows, large bool
	want                   int
}

// find is the last one of a character in the line
type find struct {
	char       string
	back, till bool
}

// motions are where each goes, or false where it does not and an operator does nothing
var motions = map[Command]func(e *Editor, v *View, a *act) (moved, bool){
	Left: func(_ *Editor, v *View, a *act) (moved, bool) {
		at := v.at
		for n := a.times(); n > 0 && at.At > 0; n-- {
			at = v.Buffer.ahead(at)
		}
		return v.beside(at), true
	},
	Right: func(_ *Editor, v *View, a *act) (moved, bool) {
		at, b := v.at, v.Buffer
		for n := a.times(); n > 0 && at.At < len(b.Line(at.Line)); n-- {
			at = b.after(at)
		}
		return v.beside(at), true
	},
	RowUp:            func(_ *Editor, v *View, a *act) (moved, bool) { return v.row(-a.times()) },
	RowDown:          func(_ *Editor, v *View, a *act) (moved, bool) { return v.row(a.times()) },
	WordForth:        words((*walk).forthWord, false),
	WordBack:         words((*walk).backWord, false),
	WordEnd:          words((*walk).endWord, false),
	WordEndBack:      words((*walk).endBackWord, false),
	BlankWordForth:   words((*walk).forthWord, true),
	BlankWordBack:    words((*walk).backWord, true),
	BlankWordEnd:     words((*walk).endWord, true),
	BlankWordEndBack: words((*walk).endBackWord, true),
	LineStart:        func(_ *Editor, v *View, _ *act) (moved, bool) { return moved{at: Pos{v.at.Line, 0}}, true },
	LineFirst:        func(_ *Editor, v *View, _ *act) (moved, bool) { return moved{at: v.Buffer.firstOn(v.at.Line)}, true },
	LineEnd: func(_ *Editor, v *View, a *act) (moved, bool) {
		y := v.at.Line + a.times() - 1
		if y > v.at.Line && v.at.Line == v.Buffer.Lines()-1 {
			return moved{want: math.MaxInt}, false
		}
		return moved{at: v.on(v.Buffer.end(min(y, v.Buffer.Lines()-1))), inclusive: true, want: math.MaxInt}, true
	},
	Column: func(_ *Editor, v *View, a *act) (moved, bool) {
		return moved{at: v.on(v.Buffer.at(v.at.Line, a.times()-1)), want: a.times() - 1}, true
	},
	Top: func(_ *Editor, v *View, a *act) (moved, bool) { return v.toRow(a.times() - 1), true },
	Bottom: func(_ *Editor, v *View, a *act) (moved, bool) {
		if a.count == 0 {
			return v.toRow(v.Buffer.Lines() - 1), true
		}
		return v.toRow(a.count - 1), true
	},
	FindForth: finds(false, false),
	FindBack:  finds(true, false),
	TillForth: finds(false, true),
	TillBack:  finds(true, true),
	FindAgain: func(e *Editor, v *View, a *act) (moved, bool) { return e.find.from(v, a.times(), true) },
	FindOther: func(e *Editor, v *View, a *act) (moved, bool) {
		f := e.find
		f.back = !f.back
		return f.from(v, a.times(), true)
	},
	Pair: func(_ *Editor, v *View, a *act) (moved, bool) {
		if a.count > 0 { // so many hundredths of the text on
			return v.toRow((a.count*v.Buffer.Lines()+99)/100 - 1), a.count <= 100
		}
		at, ok := v.Buffer.pair(v.at)
		return moved{at: at, inclusive: true, large: true}, ok
	},
}

// beside is the cursor at a place in its line, which keeps to its column where it is there already
func (v *View) beside(at Pos) moved {
	if v.Buffer.on(at) == v.at {
		return moved{at: at, want: v.want}
	}
	return moved{at: at}
}

// times is the count, 1 for none
func (a *act) times() int { return max(a.count, 1) }

// moves is where a motion takes the cursor of v
func (e *Editor) moves(v *View, c Command, a *act) (moved, bool) { return commands[c].move(e, v, a) }

// on is p, or the last character of its line where p is past that
func (t *Text) on(p Pos) Pos {
	if p.At == len(t.lines[p.Line]) {
		return t.ahead(p)
	}
	return p
}

// firstOn is the first character of a line that is not blank, or its last where all are
func (t *Text) firstOn(y int) Pos { return t.on(t.first(y)) }

// row is the cursor by rows down, up below 0, in the column it keeps to: as far as there are any
func (v *View) row(by int) (moved, bool) {
	y := min(max(v.at.Line+by, 0), v.Buffer.Lines()-1)
	return v.toRow(y), y != v.at.Line
}

// toRow is the cursor in line y, or the last, in that column
func (v *View) toRow(y int) moved {
	return moved{at: v.on(v.Buffer.at(min(y, v.Buffer.Lines()-1), v.want)), rows: true}
}

// on is p as the cursor may be there: past its line's last character in visual mode alone
func (v *View) on(p Pos) Pos {
	if v.mode >= Selecting {
		return p
	}
	return v.Buffer.on(p)
}

// finds is the motion that looks for a character in the line
func finds(back, till bool) func(e *Editor, v *View, a *act) (moved, bool) {
	return func(e *Editor, v *View, a *act) (moved, bool) {
		e.find = find{a.char, back, till}
		return e.find.from(v, a.times(), false)
	}
}

// from is the nth one of the character from the cursor on. Again, one right beside a cursor that was brought up
// to it is passed over.
func (f find) from(v *View, n int, again bool) (moved, bool) {
	s, at := v.Buffer.Line(v.at.Line), v.at
	if f.char == "" {
		return moved{}, false
	}
	for skip := again && f.till && n == 1; n > 0; skip = false {
		to := v.Buffer.after(at)
		if f.back {
			to = v.Buffer.ahead(at)
		}
		if to == at || to.At == len(s) {
			return moved{}, false
		}
		if runes, _ := Char(s[to.At:]); runes == f.char && !skip {
			n--
		}
		at = to
	}
	if f.till && f.back {
		at = v.Buffer.after(at)
	} else if f.till {
		at = v.Buffer.ahead(at)
	}
	return moved{at: at, inclusive: !f.back}, true
}

// The classes of a character: what a word is of, by its script where that writes no blanks
const (
	blank = iota
	sign
	letter
	han
	hiragana
	katakana
	hangul
	emoji
)

func classOf(r rune) int {
	switch {
	case r == ' ' || r == '\t' || r == 0xa0 || r > 0xff && unicode.IsSpace(r):
		return blank
	case r < utf8.RuneSelf:
		if r == '_' || r >= '0' && r <= '9' || r|0x20 >= 'a' && r|0x20 <= 'z' {
			return letter
		}
		return sign
	case unicode.Is(unicode.Han, r):
		return han
	case unicode.Is(unicode.Hiragana, r):
		return hiragana
	case unicode.Is(unicode.Katakana, r):
		return katakana
	case unicode.Is(unicode.Hangul, r):
		return hangul
	case unicode.In(r, unicode.L, unicode.N, unicode.M):
		return letter
	case r >= 0x1f000:
		return emoji
	}
	return sign
}

// walk goes over the places of a text, a line's end among them, for the motions of words
type walk struct {
	t   *Text
	at  Pos
	big bool // blanks alone part words
}

// step is what a step of a walk came to
type step uint8

const (
	stuck  step = iota // there was none
	went               // to a character
	ended              // over a line's end: to that forth, and back to the end of the line before
	turned             // forth from a line's end to the next line
)

// words is the motion that goes does, as far as there are words: one that began at the text's start has an operator do nothing
func words(goes func(w *walk, a *act) (m moved, ok bool), big bool) func(e *Editor, v *View, a *act) (moved, bool) {
	return func(_ *Editor, v *View, a *act) (moved, bool) {
		w := walk{&v.Buffer.Text, v.at, big}
		return goes(&w, a)
	}
}

func (w *walk) rest() string { return w.t.lines[w.at.Line][w.at.At:] }

// class is that of the character it is at, a blank at a line's end
func (w *walk) class() int {
	s := w.rest()
	if s == "" {
		return blank
	}
	r, _ := utf8.DecodeRuneInString(s)
	if c := classOf(r); !w.big || c == blank {
		return c
	}
	return letter
}

// empty reports whether it is at a line of nothing
func (w *walk) empty() bool { return w.t.lines[w.at.Line] == "" }

func (w *walk) forth() step {
	if w.rest() != "" {
		if w.at = w.t.after(w.at); w.rest() == "" {
			return ended
		}
		return went
	}
	if w.at.Line == len(w.t.lines)-1 {
		return stuck
	}
	w.at = Pos{w.at.Line + 1, 0}
	return turned
}

func (w *walk) backward() step {
	if w.at.At > 0 {
		w.at = w.t.ahead(w.at)
		return went
	}
	if w.at.Line == 0 {
		return stuck
	}
	w.at = w.t.end(w.at.Line - 1)
	return ended
}

// run goes to where characters of a class end, and reports whether there is a place past them
func (w *walk) run(class int, goes func() step) bool {
	for w.class() == class {
		if goes() == stuck {
			return false
		}
	}
	return true
}

// next goes to the start of the nth word from here, or with ends for an operator no further than its line's end
func (w *walk) next(n int, ends bool) {
	for ; n > 0; n-- {
		class, stops, last := w.class(), ends && n == 1, w.at.Line == len(w.t.lines)-1
		if s := w.forth(); s == stuck || s != went && (last || stops) {
			return
		}
		for class != blank && w.class() == class {
			if s := w.forth(); s == stuck || s != went && stops {
				return
			}
		}
		for w.class() == blank && !w.empty() {
			if s := w.forth(); s == stuck || s != went && last {
				return
			}
		}
	}
}

// forthWord is the motion to a word's start, which changing takes from within a word as to its end
func (w *walk) forthWord(a *act) (m moved, ok bool) {
	if a.do != Change || w.class() == blank {
		from := w.at.Line
		if w.next(a.times(), a.do != None); a.do != None && w.at.At == 0 && w.at.Line > from && w.t.lines[from] != "" {
			w.at = w.t.end(w.at.Line - 1) // of a line's last word an operator takes no more than the line
		}
		return moved{at: w.at}, true
	}
	w.end(a.times(), true)
	return moved{at: w.at, inclusive: true}, true
}

func (w *walk) endWord(a *act) (m moved, ok bool) {
	w.end(a.times(), false)
	return moved{at: w.at, inclusive: true}, true
}

func (w *walk) backWord(a *act) (m moved, ok bool) {
	ok = w.back(a.times())
	return moved{at: w.at}, ok || a.do == None
}

func (w *walk) endBackWord(a *act) (m moved, ok bool) {
	ok = w.endBack(a.times())
	return moved{at: w.at, inclusive: true}, ok || a.do == None
}

// back goes to the start of the word it is in, or of the one before, n of them, and reports false where it was at
// the text's start with one to go; it stops at a line of nothing
func (w *walk) back(n int) bool {
	for ; n > 0; n-- {
		if w.backward() == stuck {
			return false
		}
		for w.class() == blank && !w.empty() {
			if w.backward() == stuck {
				return true
			}
		}
		if !w.empty() {
			if !w.run(w.class(), w.backward) {
				return true
			}
			w.forth()
		}
	}
	return true
}

// end goes to the last character of the word it is in, or of the next where it is on that, n of them; stays says
// that the first may be the one it is on
func (w *walk) end(n int, stays bool) {
	for ; n > 0; n, stays = n-1, false {
		class := w.class()
		if w.forth() == stuck {
			return
		}
		if class == blank || w.class() != class && !stays {
			for w.class() == blank {
				if w.forth() == stuck {
					return
				}
			}
			class = w.class()
		}
		if !w.run(class, w.forth) {
			return
		}
		w.backward()
	}
}

// endBack goes to the last character of the word before, n of them, and reports as back does
func (w *walk) endBack(n int) bool {
	for ; n > 0; n-- {
		class := w.class()
		if w.backward() == stuck {
			return false
		}
		if class != blank && !w.run(class, w.backward) {
			return true
		}
		for w.class() == blank && !w.empty() {
			if w.backward() == stuck {
				return true
			}
		}
	}
	return true
}

// brackets are those that pair, an opening one ahead of its own
const brackets = "()[]{}<>"

// pair is the bracket that the first one in the line from p on is paired with
func (t *Text) pair(p Pos) (Pos, bool) {
	i := strings.IndexAny(t.lines[p.Line][p.At:], brackets[:6])
	if i < 0 {
		return p, false
	}
	p.At += i
	return t.paired(p)
}

// paired is where the bracket is that the one at p pairs with
func (t *Text) paired(p Pos) (Pos, bool) {
	kind := strings.IndexByte(brackets, t.lines[p.Line][p.At])
	return t.bracket(p, kind&^1, kind&1 == 1, t.escaped(p))
}

// bracket is the first bracket of a kind on from p, or back, that pairs with none between: one behind a backslash
// counts only where that is asked for
func (t *Text) bracket(p Pos, kind int, back, escaped bool) (Pos, bool) {
	open, closes := brackets[kind], brackets[kind+1]
	if back {
		open, closes = closes, open
	}
	for depth := 0; ; {
		s := t.lines[p.Line]
		if back {
			if p.At--; p.At < 0 {
				if p.Line--; p.Line < 0 {
					return p, false
				}
				p.At = len(t.lines[p.Line])
				continue
			}
		} else if p.At++; p.At >= len(s) {
			if p.Line++; p.Line == len(t.lines) {
				return p, false
			}
			p.At = -1
			continue
		}
		switch s[p.At] {
		case open:
			if t.escaped(p) == escaped {
				depth++
			}
		case closes:
			if t.escaped(p) != escaped {
				continue
			}
			if depth == 0 {
				return p, true
			}
			depth--
		}
	}
}

// escaped reports whether the character at p stands behind an odd number of backslashes
func (t *Text) escaped(p Pos) bool {
	s := t.lines[p.Line][:p.At]
	return (len(s)-len(strings.TrimRight(s, `\`)))&1 == 1
}
