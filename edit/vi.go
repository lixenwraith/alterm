package edit

import "unicode/utf8"

// Command is what a key asks of a view
type Command uint8

const (
	None Command = iota

	// Motions: the cursor goes there, an operator that waits acts up to there, and visual mode grows to it
	Left
	Right
	RowUp
	RowDown
	WordForth
	WordBack
	WordEnd
	WordEndBack
	BlankWordForth // and by the words that blanks alone part
	BlankWordBack
	BlankWordEnd
	BlankWordEndBack
	LineStart
	LineFirst // the first character that is not blank
	LineEnd
	Column // that of the count
	Top    // the first line, or that of the count
	Bottom // the last, or that
	FindForth
	FindBack
	TillForth
	TillBack
	FindAgain
	FindOther // the other way
	Pair      // the bracket that the next one in the line is paired with

	// Objects: what stands around the cursor, for an operator and visual mode
	InnerWord
	AroundWord
	InnerBlankWord
	AroundBlankWord
	InnerDoubleQuotes
	AroundDoubleQuotes
	InnerSingleQuotes
	AroundSingleQuotes
	InnerBackQuotes
	AroundBackQuotes
	InnerParens
	AroundParens
	InnerBrackets
	AroundBrackets
	InnerBraces
	AroundBraces
	InnerAngles
	AroundAngles

	// Operators: each waits for a motion or an object, and twice is of whole lines; in visual mode of what is selected
	Delete
	Change
	Copy
	Lower
	Upper
	SwapCase

	// Edits, each as one operator and its motion
	DeleteOne
	DeleteOneBack
	DeleteToEnd
	ChangeToEnd
	CopyToEnd
	ChangeOne
	ChangeRow

	// Edits of their own
	SwapCaseOne
	ReplaceOne
	PutBehind
	PutAhead
	Join
	Again // the last edit, on what is here
	Undo
	Redo

	// The modes that type
	Insert
	InsertFirst
	Append
	AppendEnd
	OpenBelow
	OpenAbove
	Replace

	// Visual mode
	Visual
	VisualRows
	VisualAgain
	OtherEnd
	DeleteRows
	ChangeRows
	CopyRows

	Register // the next character names it
	Leave    // what was begun, visual mode, or a mode that types

	// In a mode that types, beside the motions of a character, a row, a word and a line
	Erase
	EraseWord
	EraseLine
	DeleteNext
	Literal     // the next character, whatever it does else
	RegisterPut // the text of the register that it names

	Commands // how many there are
)

// Mode is what a view does with what is typed
type Mode uint8

const (
	Commanding Mode = iota
	Inserting
	Replacing
	Selecting // in visual mode, by the character
	SelectingRows
)

// Place is where the next key is looked for among a user's settings
type Place uint8

const (
	AtText      Place = iota // it types, but for the commands of a mode that does
	AtCommand                // a motion, an edit or an operator
	AtMotion                 // an operator waits: a motion, an object or the operator again
	AtSelection              // a motion, an object or what to do with what is selected
	AtCharacter              // the character that a command waits for
)

// countMost bounds a count
const countMost = 1 << 20

// Editor is what the views of one user share: the registers, the last edit and the last find
type Editor struct {
	Registers Registers
	last      act
	find      find
}

// View is a cursor on a buffer, in a mode
type View struct {
	Buffer *Buffer
	mode   Mode
	at     Pos
	want   int // the column that the cursor keeps to from row to row
	anchor Pos // where what is selected begins

	asks  act     // the command begun
	op    Command // the operator that waits for a motion, and the count ahead of it
	ahead int
	waits Command // the command that waits for a character

	typing   act // what the mode that types is of, as the dot does it again
	times    int
	replaced []string // what each character typed stands in the place of, "\n" for none
	was      selected // visual mode as it was left
}

// act is an edit as it was asked for
type act struct {
	do     Command
	by     Command // an operator's motion or object, or itself for whole lines
	count  int     // 0 for none
	name   rune    // the register, 0 for none
	char   string  // the character that it waited for
	typed  []key
	visual selected // what it was done to in visual mode
	large  bool     // what it deletes is register 1's whatever it is
	again  bool     // it was done, and is asked for by the dot
}

// key is what was done in a mode that types: a command, or a text
type key struct {
	do   Command
	text string
}

// selected is what visual mode has: its ends, or for the dot as many lines, and columns in the last of them
type selected struct {
	mode        Mode
	anchor, at  Pos
	lines, cols int
}

// NewView is a view of a buffer, its cursor on the first character
func NewView(b *Buffer) *View { return &View{Buffer: b} }

func (v *View) Mode() Mode { return v.mode }

// Cursor is where the cursor is: on a character, or past its line's last where the mode types or selects
func (v *View) Cursor() Pos { return v.at }

// Selection is what is selected, from its first place to the one past its last, or false for nothing
func (v *View) Selection() (from, to Pos, ok bool) {
	if v.mode < Selecting {
		return Pos{}, Pos{}, false
	}
	r := v.region()
	if r.rows {
		return Pos{r.from.Line, 0}, v.Buffer.end(r.to.Line), true
	}
	return r.from, r.to, true
}

// SetCursor has the cursor go to a place, as a pointer has it, and what was begun of a command be left
func (v *View) SetCursor(p Pos) {
	if v.types() {
		v.breaks()
	}
	v.at = v.Buffer.within(p)
	v.forget()
	v.settle()
	v.keep()
}

// Place is where the next key is looked for
func (v *View) Place() Place {
	switch {
	case v.waits != None:
		return AtCharacter
	case v.types():
		return AtText
	case v.mode >= Selecting:
		return AtSelection
	case v.op != None:
		return AtMotion
	}
	return AtCommand
}

func (v *View) types() bool { return v.mode == Inserting || v.mode == Replacing }

// Begun reports whether a command is begun and waits for the rest of it
func (v *View) Begun() bool {
	return v.waits != None || v.op != None || v.asks.count > 0 || v.asks.name != 0
}

// Count is the count that is begun, 1 for none, which with what else is of the command is done with: for a key that is
// no command of these
func (v *View) Count() int {
	n := v.asks.times()
	v.forget()
	return n
}

// Take has the view's text be another, which came from elsewhere, with its cursor behind so many bytes, as a change
// that is undone by itself, and reports whether there was room for it. A mode that types stays, and no other but the
// one of commands.
func (v *View) Take(text string, at int) bool {
	b := v.Buffer
	if v.forget(); v.mode >= Selecting {
		v.mode = Commanding
	}
	b.close()
	b.begin(v.at)
	_, ok := b.change(Pos{}, b.end(b.Lines()-1), clean(text))
	if v.breaks(); ok {
		v.at = b.At(at)
	}
	v.settle()
	v.keep()
	return ok
}

// Reads is the register that a command which puts one reads, as it is begun
func (e *Editor) Reads(v *View) rune { return e.Registers.name(v.asks.name) }

func (v *View) forget() { v.asks, v.op, v.ahead, v.waits = act{}, None, 0, None }

// settle has the cursor be on a character, or where the mode allows it past its line's last
func (v *View) settle() {
	if v.at = v.Buffer.within(v.at); v.mode == Commanding && v.at.At == len(v.Buffer.Line(v.at.Line)) {
		v.at = v.Buffer.ahead(v.at)
	}
	if v.mode >= Selecting {
		v.anchor = v.Buffer.within(v.anchor)
	}
}

// keep has the cursor keep to the column it is in
func (v *View) keep() { v.want = v.Buffer.column(v.at) }

// Digit is a digit of a count, 0 the start of the line where none is begun
func (e *Editor) Digit(v *View, d int) {
	switch {
	case v.types() || v.waits != None:
	case d == 0 && v.asks.count == 0:
		e.Do(v, LineStart)
	default:
		v.asks.count = min(v.asks.count*10+d, countMost)
	}
}

// Type is a text typed: in a mode that types it is put in, and to a command that waits for a character the first of
// it is that
func (e *Editor) Type(v *View, text string) {
	if text = clean(text); text == "" {
		return
	}
	if v.waits == None {
		if v.types() {
			e.typed(v, key{text: text})
		}
		return
	}
	do := v.waits
	v.waits = None
	char, _ := Char(text)
	switch do {
	case Literal:
		e.typed(v, key{text: char})
	case Register:
		if r, _ := utf8.DecodeRuneInString(char); Named(r) {
			v.asks.name = r
		} else {
			v.forget()
		}
	case RegisterPut:
		if h, ok := e.held(char); ok {
			if h.rows {
				h.text += "\n"
			}
			e.typed(v, key{text: h.text})
		}
	default:
		v.asks.char = char
		e.acts(v, do)
	}
}

// held is what the register that char names holds
func (e *Editor) held(char string) (held, bool) {
	r, _ := utf8.DecodeRuneInString(char)
	if !Named(r) {
		return held{}, false
	}
	return e.Registers.get(r)
}

// Do is a command as its key asks it: a motion or an operator by its row of the table, in a mode that types what
// that has for it
func (e *Editor) Do(v *View, c Command) {
	switch {
	case c == None || c >= Commands:
	case v.waits != None: // which a character alone ends
		if v.waits = None; !v.types() {
			v.forget()
		}
	case v.types():
		if c == Literal || c == RegisterPut {
			v.waits = c
		} else {
			e.typed(v, key{do: c})
		}
	case commands[c].char:
		v.waits = c
	default:
		e.acts(v, c)
	}
}

// acts does a command with what it waited for: a motion of an operator does that
func (e *Editor) acts(v *View, c Command) {
	row := &commands[c]
	switch {
	case v.op != None && (row.move != nil || row.object != nil || c == v.op):
		a := v.asks
		if a.do, a.by = v.op, c; v.ahead > 0 {
			a.count = min(v.ahead*max(a.count, 1), countMost)
		}
		v.forget()
		e.edits(v, a)
	case v.op != None:
		v.forget()
	case row.move != nil:
		a := v.asks
		v.forget()
		to, ok := e.moves(v, c, &a)
		if ok {
			v.at = to.at
			if v.settle(); !to.rows {
				v.keep()
			}
		}
		if to.want > 0 {
			v.want = to.want
		}
	case row.object != nil:
		if a := v.asks; v.mode >= Selecting {
			v.forget()
			v.extend(row.object, max(a.count, 1))
		}
	case row.op && v.mode < Selecting:
		v.op, v.ahead, v.asks.count = c, v.asks.count, 0
	case row.run != nil:
		a := v.asks
		v.forget()
		row.run(e, v, a)
	case row.edits:
		a := v.asks
		a.do = c
		v.forget()
		e.edits(v, a)
	}
}

// commands is what each command is: a motion; an object; an operator; an edit,
// which the dot does again; or a thing of its own; and whether it waits for a character first
var commands [Commands]struct {
	move   func(e *Editor, v *View, a *act) (moved, bool)
	object func(t *Text, at Pos, n int) (region, bool)
	op     bool
	edits  bool
	run    func(e *Editor, v *View, a act)
	char   bool
}

func init() {
	for c, m := range motions {
		commands[c].move = m
	}
	for c, o := range objects {
		commands[c].object = o
	}
	for _, c := range []Command{Delete, Change, Copy, Lower, Upper, SwapCase} {
		commands[c].op, commands[c].edits = true, true
	}
	for c := DeleteOne; c <= Join; c++ {
		commands[c].edits = true
	}
	for c := Insert; c <= Replace; c++ {
		commands[c].edits = true
	}
	for _, c := range []Command{DeleteRows, ChangeRows, CopyRows} {
		commands[c].edits = true
	}
	for _, c := range []Command{FindForth, FindBack, TillForth, TillBack, ReplaceOne, Register} {
		commands[c].char = true
	}
	for c, run := range runs {
		commands[c].run = run
	}
}

// runs are the commands of their own
var runs = map[Command]func(e *Editor, v *View, a act){
	Undo: func(e *Editor, v *View, a act) { v.undoes(max(a.count, 1), false) },
	Redo: func(e *Editor, v *View, a act) { v.undoes(max(a.count, 1), true) },
	Again: func(e *Editor, v *View, a act) {
		again := e.last
		if again.do == None || v.mode >= Selecting {
			return
		}
		switch was := &again.visual; {
		case a.count == 0:
		case was.mode < Selecting:
			again.count = a.count
		case was.mode == SelectingRows: // as many times what was selected
			was.lines = min(was.lines*a.count, countMost)
		case was.lines == 1 && was.cols < countMost:
			was.cols = min(was.cols*a.count, countMost)
		}
		if again.name >= '1' && again.name < '9' && (again.do == PutBehind || again.do == PutAhead) {
			again.name++ // so that each dot puts an older one
		}
		e.edits(v, again)
	},
	Visual:     func(_ *Editor, v *View, _ act) { v.selects(Selecting) },
	VisualRows: func(_ *Editor, v *View, _ act) { v.selects(SelectingRows) },
	VisualAgain: func(_ *Editor, v *View, _ act) {
		if was := v.was; was.mode >= Selecting {
			if v.mode >= Selecting {
				v.was = selected{mode: v.mode, anchor: v.anchor, at: v.at}
			}
			v.mode, v.anchor, v.at = was.mode, was.anchor, was.at
			v.settle()
			v.keep()
		}
	},
	OtherEnd: func(_ *Editor, v *View, _ act) {
		if v.mode >= Selecting {
			v.at, v.anchor = v.anchor, v.at
			v.keep()
		}
	},
	Leave: func(_ *Editor, v *View, _ act) {
		if v.mode >= Selecting {
			v.unselect()
			v.settle()
		}
	},
}

func (v *View) undoes(n int, again bool) {
	if v.mode >= Selecting {
		return
	}
	for ; n > 0; n-- {
		p, inLine, ok := v.Buffer.undo(again)
		if !ok {
			return
		}
		if v.at = p; inLine {
			v.at = v.toRow(p.Line).at
		}
		v.settle()
		v.keep()
	}
}

// selects begins visual mode, leaves it, or has it be by the character or by lines
func (v *View) selects(by Mode) {
	switch v.mode {
	case by:
		v.unselect()
		v.settle()
	case Selecting, SelectingRows:
		v.mode = by
	default:
		v.mode, v.anchor = by, v.at
	}
}

// unselect leaves visual mode, which VisualAgain has again
func (v *View) unselect() {
	v.was = selected{mode: v.mode, anchor: v.anchor, at: v.at}
	v.mode = Commanding
}
