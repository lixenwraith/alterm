package edit

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// sound is what is wrong with a view and its text, "" for nothing: valid lines, none with an end in it, as many
// bytes as are counted, and the cursor on a character, or past the last where the mode types or selects
func (v *View) sound() string {
	b, at := v.Buffer, v.at
	switch text := b.String(); {
	case !utf8.ValidString(text) || strings.Contains(text, "\x00"):
		return "no valid text"
	case len(b.lines) == 0 || len(b.lines) != strings.Count(text, "\n")+1:
		return "a line with an end in it, or none"
	case b.size != len(text) || b.size > b.most:
		return "its size is another"
	case at.Line < 0 || at.Line >= len(b.lines) || at.At < 0 || at.At > len(b.Line(at.Line)):
		return "the cursor is off it"
	case b.within(at) != at:
		return "the cursor is within a character"
	case v.mode == Commanding && at.At == len(b.Line(at.Line)) && at.At > 0:
		return "the cursor is past the last character"
	}
	if from, to, ok := v.Selection(); ok && (to.before(from) || b.within(from) != from || b.within(to) != to) {
		return "what is selected is off it"
	}
	return ""
}

// anyKey does a command, a digit or a text, whatever the view waits for
func anyKey(r *rand.Rand, e *Editor, v *View) {
	switch r.IntN(20) {
	case 0:
		if r.IntN(4) == 0 {
			v.Count()
		} else {
			v.Take(anyText(r), r.IntN(60))
		}
	case 1, 2, 3:
		e.Digit(v, r.IntN(10))
	case 4, 5, 6, 7:
		e.Type(v, anyOf(r, []string{"a", "b", " ", "(", "\"", "\n", "漢", "\u0301", "\u200d", "👍", "🏽", "\t", "\x01", "x y\nz", "\xff", "\u202e", "\u0085"}))
	default:
		e.Do(v, Command(r.IntN(int(Commands))))
	}
}

// anyText is some lines
func anyText(r *rand.Rand) string {
	lines := []string{anyLine(r)}
	for range r.IntN(4) {
		lines = append(lines, anyLine(r))
	}
	return strings.Join(lines, "\n")
}

func TestAnyKeysLeaveASoundText(t *testing.T) {
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 3))
		b := NewBuffer(anyText(r), 200)
		e, views := new(Editor), []*View{NewView(b), NewView(NewBuffer(anyText(r), 200))}
		for i := range 60 {
			v := views[r.IntN(len(views))]
			if anyKey(r, e, v); v.sound() != "" {
				t.Fatalf("seed %d, key %d: %s: %q at %v in mode %d", seed, i, v.sound(), v.Buffer.String(), v.at, v.mode)
			}
		}
	}
}

func TestUndoingAnyChangeGivesTheTextBefore(t *testing.T) {
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 4))
		e, v := new(Editor), NewView(NewBuffer(anyText(r), 1000))
		b := v.Buffer
		for range 60 {
			was, groups := b.String(), len(b.done)
			anyKey(r, e, v)
			if v.types() || v.mode >= Selecting || v.Begun() {
				e.Do(v, Leave)
				e.Do(v, Leave)
			}
			n, is := len(b.done)-groups, b.String()
			if n <= 0 {
				continue // nothing was changed, or something undone
			}
			for range n {
				e.Do(v, Undo)
			}
			if b.String() != was {
				t.Fatalf("seed %d: %q, not %q, behind undoing %q", seed, b.String(), was, is)
			}
			e.Digit(v, n)
			if e.Do(v, Redo); b.String() != is {
				t.Fatalf("seed %d: %q, not %q, done again", seed, b.String(), is)
			}
		}
	}
}

func TestACountTimesAMotionIsTheMotionThatOften(t *testing.T) {
	motions := []Command{Left, Right, RowUp, RowDown, WordForth, WordBack, WordEnd, WordEndBack, BlankWordForth, BlankWordBack, BlankWordEnd, BlankWordEndBack}
	for seed := range uint64(5000) {
		r := rand.New(rand.NewPCG(seed, 5))
		text, m, n := anyText(r), anyOf(r, motions), 1+r.IntN(9)
		one, many := plays(text, Pos{r.IntN(4), r.IntN(40)}), plays(text, Pos{})
		many.v.SetCursor(one.v.at)
		from := one.v.at
		many.e.Digit(many.v, n)
		many.e.Do(many.v, m)
		for range n {
			one.e.Do(one.v, m)
		}
		if one.v.at != many.v.at {
			t.Fatalf("seed %d: motion %d from %v of %q: %d at once to %v, and one by one to %v", seed, m, from, text, n, many.v.at, one.v.at)
		}
	}
}

func TestTheDotDoesWhatTheKeysDid(t *testing.T) {
	edits := []string{"x", "3x", "X", "D", "J", "~", "ryy", "dw", "d2e", "dd", "dj", "df ", "diw", "daw", "di(", "ci\"x<Esc>", "cwnew<Esc>", "C a<BS>b<Esc>", "ccx<Esc>",
		"ix y<Esc>", "3iab<Esc>", "A z<C-W>c<Esc>", "ox<Esc>", "2Oy<Esc>", "Rab<Esc>", "gUw", "g~iw", "guu", "p", "P", "vwd", "vey", "Vd", "vecx<Esc>", "vwU", "ia<Left>b<Esc>"}
	for seed := range uint64(5000) {
		r := rand.New(rand.NewPCG(seed, 6))
		text, at, keys := anyText(r), Pos{r.IntN(4), r.IntN(40)}, anyOf(r, edits)
		first, again := plays(text, at), plays(text, at)
		first.press("yw" + keys)
		again.press("yw")
		again.e.last = first.e.last
		if again.press("."); keys != "vey" && first.e.last.do != None && again.shows() != first.shows() {
			t.Fatalf("seed %d: %s at %v of %q: %q, and by the dot %q", seed, keys, at, text, first.shows(), again.shows())
		}
	}
}

func TestACharacterBeginsWhereALineReadForthHasIt(t *testing.T) {
	runes := []rune("aé漢\u0301\u200d\ufe0f👍🏽👩💻\t\x01 \u200b\u202e\u0085")
	for seed := range uint64(3000) {
		r := rand.New(rand.NewPCG(seed, 7))
		var s string
		for range 1 + r.IntN(12) {
			s += string(anyOf(r, runes))
		}
		for at := 0; at < len(s); {
			c, _ := Char(s[at:])
			for i := range c {
				if begins(s, at+i) != at {
					t.Fatalf("%q: byte %d is of the character at %d, not %d", s, at+i, at, begins(s, at+i))
				}
			}
			at += len(c)
		}
	}
}

// The system's registers: what goes there is told, what they hold is told of, and with System they are those of
// every command that names none
func TestTheSystemsRegistersAreTold(t *testing.T) {
	p := plays("one two", Pos{})
	var told []string
	p.e.Registers.Tell = func(name rune, text string) { told = append(told, string(name)+text) }
	p.press(`yw"+yw"*yy`)
	p.e.Registers.System = true
	p.press("dw")
	if want := []string{"+one ", "*one two\n", "+one "}; !slices.Equal(told, want) {
		t.Errorf("told %q, not %q", told, want)
	}
	p.e.Registers.Hold('+', "a\nb\n")
	if p.press("p"); p.shows() != "two\n‸a\nb" {
		t.Errorf("%q", p.shows())
	}
}

// A line is begun in the mode that types, whose text is undone and done again as any
func TestALineBegunIsAnEdit(t *testing.T) {
	p := plays("", Pos{})
	p.e.Insert(p.v)
	if p.press("ls -l<Esc>u"); p.v.Mode() != Commanding || p.shows() != "‸" {
		t.Errorf("%q in mode %d", p.shows(), p.v.Mode())
	}
	if p.press("<C-R>."); p.shows() != "ls -‸lls -l" {
		t.Errorf("%q", p.shows())
	}
}

// What a buffer has no room for is not done, whatever its count says
func TestABufferHoldsNoMoreThanItsMost(t *testing.T) {
	p := &player{e: new(Editor), v: NewView(NewBuffer("ab", 10))}
	for _, keys := range []string{"yy99p", "yl99p", "99ixyz<Esc>", "99oq<Esc>", "A123456789<Esc>"} {
		if p.press(keys); p.v.sound() != "" {
			t.Errorf("%s: %s", keys, p.v.sound())
		}
	}
}

func FuzzAnyKeysLeaveASoundText(f *testing.F) {
	f.Add("echo \"a b\" c", []byte{byte(Delete), byte(InnerWord), byte(Undo), byte(Again)})
	f.Add("for x\n  漢字 e\u0301\ndone", []byte{byte(Visual), byte(RowDown), byte(ChangeRows), 200, 230, byte(Leave), byte(Undo), byte(Redo)})
	f.Add("👩\u200d💻 (a [b] {c})\t", []byte{209, 209, byte(Append), 220, byte(EraseWord), byte(Leave), byte(PutAhead), byte(Pair)})
	f.Fuzz(func(t *testing.T, text string, keys []byte) {
		e, v := new(Editor), NewView(NewBuffer(text, 1<<12))
		typed := []string{"a", "é", "漢", " ", "\u0301", "\u200d", "🏽", "👍", "\n", "\t", "(", "\"", "\x01", "\xff", "+", "x y\nz"}
		for i, k := range keys[:min(len(keys), 200)] {
			switch {
			case k < byte(Commands):
				e.Do(v, Command(k))
			case k >= 240:
				e.Type(v, typed[k-240])
			case k >= 230:
				e.Digit(v, int(k-230))
			default:
				e.Type(v, text)
			}
			if v.sound() != "" {
				t.Fatalf("key %d: %s: %q at %v in mode %d", i, v.sound(), v.Buffer.String(), v.at, v.mode)
			}
		}
	})
}

// A key typed at the end of a line, and a word deleted in the middle of one and undone
func BenchmarkKey(b *testing.B) {
	line := strings.Repeat("git commit -m \"a word\" ", 4)
	b.Run("typed", func(b *testing.B) {
		p := plays(line, Pos{})
		p.press("A")
		for b.Loop() {
			p.e.Type(p.v, "x")
			p.e.Do(p.v, Erase)
		}
	})
	b.Run("a word deleted and undone", func(b *testing.B) {
		p := plays(line, Pos{0, 40})
		for b.Loop() {
			p.e.Do(p.v, Delete)
			p.e.Do(p.v, InnerWord)
			p.e.Do(p.v, Undo)
		}
	})
}

// A text that came from elsewhere takes the place of the one there as one change, and a place in it is as many
// bytes on as it says
func TestATextTakenIsUndoneByItself(t *testing.T) {
	for seed := range uint64(2000) {
		r := rand.New(rand.NewPCG(seed, 8))
		e, v := new(Editor), NewView(NewBuffer(anyText(r), 1000))
		for range r.IntN(20) {
			anyKey(r, e, v)
		}
		was, is, at := v.Buffer.String(), anyText(r), r.IntN(60)
		if !v.Take(is, at) || v.Buffer.String() != is || v.sound() != "" {
			t.Fatalf("seed %d: %q taken is %q at %v, %s", seed, is, v.Buffer.String(), v.at, v.sound())
		}
		if off := v.Buffer.Offset(v.at); off > at || v.Buffer.At(off) != v.at {
			t.Fatalf("seed %d: behind %d bytes of %q is %v, which %d lie ahead of", seed, at, is, v.at, off)
		}
		if e.Do(v, Leave); was != is {
			if e.Do(v, Undo); v.Buffer.String() != was {
				t.Fatalf("seed %d: %q is undone to %q, not %q", seed, is, v.Buffer.String(), was)
			}
		}
	}
	if v := NewView(NewBuffer("ab", 3)); v.Take("abcd", 0) || v.Buffer.String() != "ab" {
		t.Error("a text there is no room for is taken")
	}
}

// What no terminal draws is shown by its number, in as many columns, and is a character by itself
func TestWhatHasNoLookIsShown(t *testing.T) {
	for runes, want := range map[string]string{"\x1b": "^[", "\x7f": "^?", "\u0085": "<85>", "\u202e": "<202e>", "\u200b": "<200b>", "\U000e0001": "<e0001>", "\t": "", "a": "", "漢": "", "\u200d": "<200d>", "\u0301": "<0301>", "👩\u200d💻": ""} {
		if got := Shown(runes); got != want {
			t.Errorf("%q is shown as %q, not %q", runes, got, want)
		} else if first, cols := Char(runes + "a"); want != "" && runes != "\u200d" && (first != runes || Columns(first, cols, 3) != len(want)) {
			t.Errorf("%q is a character of %q in %d columns", runes, first, Columns(first, cols, 3))
		}
	}
	v := NewView(NewBuffer("ls\u202e x", 100))
	e := new(Editor)
	e.Digit(v, 2)
	if e.Do(v, Right); v.Buffer.Offset(v.Cursor()) != 2 {
		t.Error("the cursor passes over what is behind the second character")
	}
}
