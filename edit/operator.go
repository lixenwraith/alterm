package edit

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// region is what an operator acts on: from one place up to another, or the whole lines of both
type region struct {
	from, to Pos
	rows     bool
	turned   bool // it is of whole lines for where it ended, and not by its motion
}

// text is what a region holds of a text, whole lines without the last one's end
func (r region) text(t *Text) string {
	if r.rows {
		return t.of(Pos{r.from.Line, 0}, t.end(r.to.Line))
	}
	return t.of(r.from, r.to)
}

// shorts are the edits that are an operator and its motion, by those
var shorts = map[Command]struct{ do, by Command }{
	DeleteOne: {Delete, Right}, DeleteOneBack: {Delete, Left}, DeleteToEnd: {Delete, LineEnd}, ChangeToEnd: {Change, LineEnd},
	CopyToEnd: {Copy, LineEnd}, ChangeOne: {Change, Right}, ChangeRow: {Change, Change},
}

// wholly are the operators of visual mode that take whole lines
var wholly = map[Command]Command{DeleteRows: Delete, ChangeRows: Change, CopyRows: Copy, Replace: Change}

// edits does an edit: on what is selected, on what its motion or its object takes, or at the cursor. One that the
// dot does again types what was typed too.
func (e *Editor) edits(v *View, a act) {
	again := a.typed != nil || a.again
	if s, ok := shorts[a.do]; ok {
		a.do, a.by = s.do, s.by
	} else if do, ok := wholly[a.do]; ok && v.mode < Selecting && a.visual.mode < Selecting && a.do != Replace {
		a.do, a.by = do, do
	}
	var r region
	was := v.at
	on := v.mode >= Selecting || a.visual.mode >= Selecting
	switch {
	case v.mode >= Selecting:
		if do, ok := wholly[a.do]; ok {
			a.do, v.mode = do, SelectingRows
		}
		r, a.visual, a.by, was = v.region(), v.shape(), None, v.anchor
		v.unselect()
		v.at = r.from
	case a.visual.mode >= Selecting:
		r = v.shaped(a.visual)
	case commands[a.do].op:
		var ok bool
		if r, ok = e.reach(v, &a); !ok {
			v.settle()
			return
		}
	case !v.can(a):
		return
	default:
		r = region{from: v.at, to: v.at}
	}
	b := v.Buffer
	b.close()
	b.begin(was)
	typed := a.typed
	a.typed, a.again = nil, true
	doers[a.do](e, v, a, r, on)
	if v.types() {
		if v.typing = a; again {
			for _, k := range typed {
				e.typed(v, k)
			}
			e.typed(v, key{do: Leave})
		}
		return
	}
	b.close()
	v.settle()
	v.keep()
	if a.do != Copy {
		e.last = a
	}
}

// can reports whether there is what an edit at the cursor takes: a line to join, as many characters to replace
func (v *View) can(a act) bool {
	b, at := v.Buffer, v.at
	switch a.do {
	case Join:
		return at.Line < b.Lines()-1
	case ReplaceOne:
		for n := a.times(); n > 0; n-- {
			if at.At == len(b.Line(at.Line)) {
				return false
			}
			at = b.after(at)
		}
	}
	return true
}

// reach is what an operator's motion or object takes from the cursor on, or false for nothing
func (e *Editor) reach(v *View, a *act) (region, bool) {
	b, at := v.Buffer, v.at
	if a.by == a.do {
		last := at.Line + a.times() - 1
		if last > at.Line && at.Line == b.Lines()-1 {
			return region{}, false
		}
		if first := b.firstOn(at.Line); a.do != Copy && last <= at.Line && first.before(at) {
			at = first
		}
		return region{from: at, to: Pos{min(last, b.Lines()-1), 0}, rows: true}, true
	}
	if o := commands[a.by].object; o != nil {
		r, ok := o(&b.Text, at, a.times())
		return b.adjust(r, a.do), ok
	}
	m, ok := e.moves(v, a.by, a)
	if !ok {
		return region{}, false
	}
	r := region{from: at, to: m.at, rows: m.rows}
	if r.to.before(r.from) {
		r.from, r.to = r.to, r.from
	}
	a.large = m.large
	if m.inclusive {
		r.to = b.after(r.to)
		return b.blanks(r, a.do), true
	}
	return b.adjust(r, a.do), true
}

// adjust is a region that ends at a line's start as it is taken: up to the end of the line before, and as whole
// lines where nothing stands ahead of it
func (b *Buffer) adjust(r region, do Command) region {
	if !r.rows && r.to.Line > r.from.Line && r.to.At == 0 {
		r.to = b.end(r.to.Line - 1)
		r.rows = !b.first(r.from.Line).before(r.from)
		r.turned = r.rows
	}
	return b.blanks(r, do)
}

// blanks has a deletion over a line's end that would leave a line of blanks take whole lines
func (b *Buffer) blanks(r region, do Command) region {
	if do == Delete && !r.rows && r.to.Line > r.from.Line && !b.first(r.from.Line).before(r.from) &&
		strings.TrimLeft(b.Line(r.to.Line)[r.to.At:], " \t") == "" {
		r.rows = true
	}
	return r
}

// region is what is selected
func (v *View) region() region {
	r := region{from: v.anchor, to: v.at, rows: v.mode == SelectingRows}
	if r.to.before(r.from) {
		r.from, r.to = r.to, r.from
	}
	if r.rows {
		if v.at.Line >= v.anchor.Line {
			r.from.At = 0
		}
		return r
	}
	r.to = v.Buffer.over(r.to)
	return r
}

// over is the place past the character at p, or at its line's end past that
func (b *Buffer) over(p Pos) Pos {
	if p.At == len(b.Line(p.Line)) && p.Line+1 < b.Lines() {
		return Pos{p.Line + 1, 0}
	}
	return b.after(p)
}

// shape is what is selected as the dot has it: so many lines, and columns in the one there is or in the last
func (v *View) shape() selected {
	from, to := v.anchor, v.at
	if to.before(from) {
		from, to = to, from
	}
	s := selected{mode: v.mode, lines: to.Line - from.Line + 1, cols: v.Buffer.column(to) + 1}
	if s.lines == 1 {
		s.cols -= v.Buffer.column(from)
	}
	if v.want == math.MaxInt {
		s.cols = math.MaxInt
	}
	return s
}

// shaped is as much from the cursor on
func (v *View) shaped(s selected) region {
	b, last := v.Buffer, min(v.at.Line+s.lines-1, v.Buffer.Lines()-1)
	if s.mode == SelectingRows {
		return region{from: v.at, to: Pos{last, 0}, rows: true}
	}
	r, col := region{from: v.at}, s.cols-1
	if s.lines == 1 && s.cols != math.MaxInt {
		col += b.column(v.at)
	}
	to := b.at(last, col)
	if to.before(r.from) { // of fewer lines than there were
		r.from, to = to, r.from
	}
	r.to = b.over(to)
	return r
}

// doers are what each edit does with its region, on what was selected or not: a mode that types has it go on
var doers = map[Command]func(e *Editor, v *View, a act, r region, on bool){
	Delete: func(e *Editor, v *View, a act, r region, _ bool) {
		if text := r.text(&v.Buffer.Text); text != "" || r.rows && v.Buffer.Lines() > 1 {
			e.Registers.deleted(a.name, held{text, r.rows}, a.large)
			v.takes(r)
		}
	},
	Change: func(e *Editor, v *View, a act, r region, _ bool) {
		b := v.Buffer
		if text := r.text(&b.Text); text != "" || r.rows && b.Lines() > 1 {
			e.Registers.deleted(a.name, held{text, r.rows}, a.large)
		}
		if r.rows {
			r.from, r.to = Pos{r.from.Line, 0}, b.end(r.to.Line)
		}
		b.change(r.from, r.to, "")
		v.at = r.from
		v.begins(Inserting, 1)
	},
	Copy: func(e *Editor, v *View, a act, r region, _ bool) {
		if text := r.text(&v.Buffer.Text); text != "" || r.rows {
			e.Registers.copied(a.name, held{text, r.rows})
		}
		v.at = r.from
	},
	Lower:    cases(unicode.ToLower),
	Upper:    cases(unicode.ToUpper),
	SwapCase: cases(swapped),
	SwapCaseOne: func(e *Editor, v *View, a act, r region, on bool) {
		if on {
			cases(swapped)(e, v, a, r, on)
			return
		}
		b := v.Buffer
		for n := a.times(); n > 0 && r.to.At < len(b.Line(r.to.Line)); n-- {
			r.to = b.after(r.to)
		}
		if end, ok := b.change(r.from, r.to, strings.Map(swapped, b.of(r.from, r.to))); ok {
			v.at = end
		}
	},
	ReplaceOne: func(_ *Editor, v *View, a act, r region, on bool) {
		b := v.Buffer
		if r.rows {
			r.from, r.to = Pos{r.from.Line, 0}, b.end(r.to.Line)
		}
		for n := a.times(); n > 0 && !on; n-- {
			r.to = b.after(r.to)
		}
		var in strings.Builder
		for s := b.of(r.from, r.to); s != ""; {
			runes, _ := Char(s)
			if s = s[len(runes):]; runes == "\n" {
				in.WriteString(runes)
			} else {
				in.WriteString(a.char)
			}
		}
		if end, ok := b.change(r.from, r.to, in.String()); ok && !on {
			v.at = b.ahead(end)
		} else {
			v.at = r.from
		}
	},
	PutBehind: puts,
	PutAhead:  puts,
	Join: func(_ *Editor, v *View, a act, r region, on bool) {
		n := max(a.times(), 2)
		if on {
			v.at, n = r.from, max(r.to.Line-r.from.Line+1, 2)
		}
		v.joins(n)
	},
	Insert: func(_ *Editor, v *View, a act, r region, _ bool) { v.inserts(r.from, a) },
	InsertFirst: func(_ *Editor, v *View, a act, r region, on bool) {
		if !on {
			r.from = v.Buffer.first(v.at.Line)
		} else if r.rows {
			r.from.At = 0
		}
		v.inserts(r.from, a)
	},
	Append: func(_ *Editor, v *View, a act, r region, _ bool) { v.inserts(v.Buffer.after(r.to), a) },
	AppendEnd: func(_ *Editor, v *View, a act, r region, on bool) {
		if !on || r.rows {
			r.to = v.Buffer.end(r.to.Line)
		}
		v.inserts(r.to, a)
	},
	OpenBelow: func(_ *Editor, v *View, a act, _ region, _ bool) {
		end := v.Buffer.end(v.at.Line)
		if at, ok := v.Buffer.change(end, end, "\n"); ok {
			v.at = at
		}
		v.begins(Inserting, a.times())
	},
	OpenAbove: func(_ *Editor, v *View, a act, _ region, _ bool) {
		at := Pos{v.at.Line, 0}
		v.Buffer.change(at, at, "\n")
		v.at = at
		v.begins(Inserting, a.times())
	},
	Replace: func(_ *Editor, v *View, a act, _ region, _ bool) {
		v.begins(Replacing, a.times())
	},
}

// takes deletes a region and has the cursor go where it was, or into the line that comes there, in the column it
// keeps to
func (v *View) takes(r region) {
	b := v.Buffer
	if !r.rows {
		b.change(r.from, r.to, "")
		v.at = r.from
		return
	}
	from, to := Pos{r.from.Line, 0}, b.end(r.to.Line)
	switch {
	case to.Line+1 < b.Lines():
		to = Pos{to.Line + 1, 0}
	case from.Line > 0:
		from = b.end(from.Line - 1)
	}
	b.change(from, to, "")
	if v.at = v.toRow(r.from.Line).at; r.turned {
		v.at = b.firstOn(v.at.Line)
	}
}

// cases is the operator that has each letter be as to has it
func cases(to func(rune) rune) func(e *Editor, v *View, a act, r region, on bool) {
	return func(_ *Editor, v *View, _ act, r region, _ bool) {
		b := v.Buffer
		if v.at = r.from; r.rows {
			r.from, r.to = Pos{r.from.Line, 0}, b.end(r.to.Line)
		}
		b.change(r.from, r.to, strings.Map(to, b.of(r.from, r.to)))
	}
}

// swapped is a letter in the other case
func swapped(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	return unicode.ToUpper(r)
}

// joins joins n lines from the cursor's on, each to the one before by a blank, but where that ends in one, or the
// next is of nothing or begins with a bracket that closes
func (v *View) joins(n int) {
	b, y := v.Buffer, v.at.Line
	if n = min(n, b.Lines()-y); n < 2 {
		return
	}
	joined, at := b.Line(y), 0
	for _, l := range slices.Clone(b.lines[y+1 : y+n]) {
		l = strings.TrimLeft(l, " \t")
		at = len(joined)
		if l != "" && l[0] != ')' && joined != "" && !strings.HasSuffix(joined, " ") && !strings.HasSuffix(joined, "\t") {
			joined += " "
		}
		joined += l
	}
	if _, ok := b.change(Pos{y, 0}, b.end(y+n-1), joined); ok {
		v.at = Pos{y, at}
	}
}

// puts puts a register's text behind the cursor, or ahead of it, as often as the count says; or in the place of
// what was selected, which behind then is what is deleted
func puts(e *Editor, v *View, a act, r region, on bool) {
	h, ok := e.Registers.get(a.name)
	b, n := v.Buffer, a.times()
	if ok = ok && (h.text != "" || h.rows); !ok && !on || (len(h.text)+1)*n > b.most {
		return
	}
	in, sep, y := h.text, "", v.at.Line
	if h.rows {
		sep = "\n"
	}
	in = strings.Repeat(in+sep, n-1) + in
	if on {
		if a.do == PutBehind {
			e.Registers.deleted(0, held{r.text(&b.Text), r.rows}, false)
		}
		if !ok {
			v.takes(r)
			return
		}
		switch {
		case r.rows:
			r.from, r.to = Pos{r.from.Line, 0}, b.end(r.to.Line)
			y, h.rows = r.from.Line, true
		case h.rows:
			y, in = r.from.Line+1, "\n"+in+"\n"
		}
	} else {
		switch {
		case !h.rows && a.do == PutBehind:
			r.from = b.after(v.at)
		case h.rows && a.do == PutBehind:
			y, r.from, in = y+1, b.end(y), "\n"+in
		case h.rows:
			r.from, in = Pos{y, 0}, in+"\n"
		}
		r.to = r.from
	}
	end, done := b.change(r.from, r.to, in)
	switch {
	case !done:
	case h.rows:
		v.at = b.firstOn(y)
	case strings.Contains(in, "\n"):
		v.at = r.from
	default:
		v.at = b.ahead(end)
	}
}

// inserts begins to type at p
func (v *View) inserts(p Pos, a act) {
	v.at = p
	v.begins(Inserting, a.times())
}

// begins has the view be in a mode that types, whose text is there as often as times says once that is left
func (v *View) begins(m Mode, times int) {
	v.at = v.Buffer.within(v.at) // where a deletion had what stood behind it join what is ahead
	v.mode, v.times, v.replaced = m, times, nil
	v.keep()
}

// Insert has a view type from where its cursor is, as a user's command does
func (e *Editor) Insert(v *View) {
	if v.mode == Commanding {
		v.forget()
		e.edits(v, act{do: Insert})
	}
}

// breaks has what is typed from here on be undone by itself
func (v *View) breaks() {
	v.Buffer.close()
	v.times, v.replaced = 1, nil
}

// typed does what is done in a mode that types
func (e *Editor) typed(v *View, k key) {
	b := v.Buffer
	switch k.do {
	case Leave:
		e.leaves(v)
		return
	case Left, Right, RowUp, RowDown, WordForth, WordBack, LineStart, LineFirst, LineEnd:
		if v.steps(e, k.do) {
			v.typing.typed = append(v.typing.typed, k)
		}
		return
	case None, Erase, EraseWord, EraseLine, DeleteNext:
	default:
		return
	}
	if k.do == EraseWord || k.do == EraseLine {
		b.close() // so that undoing has it back by itself
	}
	if !b.open {
		b.begin(v.at)
	}
	size, at := b.size, v.at
	v.puts(k)
	if v.at != at || b.size != size { // else the dot has nothing of it to do again
		v.typing.typed = append(v.typing.typed, k)
	}
	v.keep()
}

// steps has the cursor of a mode that types go as a motion does, and reports whether it went. What is typed behind it
// is undone by itself, and none of it comes as often as a count says.
func (v *View) steps(e *Editor, c Command) bool {
	b, at := v.Buffer, v.at
	switch c {
	case Left:
		at = b.ahead(at)
	case Right:
		at = b.after(at)
	case LineEnd:
		at = b.end(at.Line)
	case RowUp, RowDown:
		y := at.Line + 1
		if c == RowUp {
			y = at.Line - 1
		}
		if y >= 0 && y < b.Lines() {
			at = b.at(y, v.want)
		}
	case WordForth, WordBack:
		if w := (walk{&b.Text, at, false}); c == WordForth {
			w.next(1, false)
			at = w.at
		} else {
			w.back(1)
			at = w.at
		}
	default:
		m, _ := e.moves(v, c, &act{})
		at = m.at
	}
	went := at != v.at || c == LineStart || c == LineEnd
	if went {
		v.breaks()
	}
	if v.at = at; c == LineEnd {
		v.want = math.MaxInt
	} else if c != RowUp && c != RowDown {
		v.keep()
	}
	return went
}

// puts does one key of a mode that types
func (v *View) puts(k key) {
	b, at := v.Buffer, v.at
	switch k.do {
	case None:
		for s := k.text; s != "" && v.mode == Replacing; {
			runes, _ := Char(s)
			if s = s[len(runes):]; runes == "\n" || at.At == len(b.Line(at.Line)) {
				v.replaced, v.at = append(v.replaced, "\n"), v.puts1(at, at, runes)
			} else {
				to := b.after(at)
				v.replaced, v.at = append(v.replaced, b.of(at, to)), v.puts1(at, to, runes)
			}
			at = v.at
		}
		if v.mode == Inserting {
			v.at = v.puts1(at, at, k.text)
		}
	case DeleteNext:
		to := b.after(at)
		if to == at && at.Line+1 < b.Lines() {
			to = Pos{at.Line + 1, 0}
		}
		b.change(at, to, "")
		v.at = b.within(at)
	default:
		to := v.erases(k.do)
		if v.mode == Inserting {
			b.change(to, at, "")
			v.at = b.within(to)
			return
		}
		for to.before(v.at) {
			was, n := v.at, len(v.replaced)
			if v.at = b.ahead(v.at); v.at == was {
				if n == 0 {
					return
				}
				v.at = b.end(was.Line - 1)
			}
			if n > 0 {
				old := v.replaced[n-1]
				v.replaced = v.replaced[:n-1]
				if old == "\n" {
					old = ""
				}
				b.change(v.at, was, old)
			}
		}
	}
}

// puts1 has in stand in the place of what lies between two places, and returns where the cursor goes on: past the
// character that in ends in, whatever joined that
func (v *View) puts1(from, to Pos, in string) Pos {
	end, ok := v.Buffer.change(from, to, in)
	if !ok {
		return from
	}
	if p := v.Buffer.within(end); p != end {
		return v.Buffer.after(p)
	}
	return end
}

// erases is how far back an erasing key goes: a character, a word with the blanks behind it, or the line; from a
// line's start to the end of the one before
func (v *View) erases(c Command) Pos {
	b, at := v.Buffer, v.at
	switch {
	case at.At == 0 && at.Line == 0:
		return at
	case at.At == 0:
		return b.end(at.Line - 1)
	case c == Erase:
		return b.ahead(at)
	case c == EraseLine:
		return Pos{at.Line, 0}
	}
	s := b.Line(at.Line)
	class := func(p Pos) int {
		r, _ := utf8.DecodeRuneInString(s[p.At:])
		return classOf(r)
	}
	for at.At > 0 && class(b.ahead(at)) == blank {
		at = b.ahead(at)
	}
	if at.At > 0 {
		for of := class(b.ahead(at)); at.At > 0 && class(b.ahead(at)) == of; {
			at = b.ahead(at)
		}
	}
	return at
}

// leaves ends a mode that types: what was typed comes as often as its count says, and the cursor goes on the last
// character of it
func (e *Editor) leaves(v *View) {
	b := v.Buffer
	for n := v.times; n > 1; n-- {
		size, at := b.size, v.at
		if v.typing.do == OpenBelow || v.typing.do == OpenAbove {
			v.puts(key{text: "\n"})
		}
		for _, k := range v.typing.typed {
			v.puts(k)
		}
		if b.size == size && v.at == at {
			break
		}
	}
	b.close()
	e.last, v.mode, v.replaced = v.typing, Commanding, nil
	v.at = b.ahead(v.at)
	v.settle()
	v.keep()
}
