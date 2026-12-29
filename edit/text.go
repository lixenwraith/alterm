// Package edit is alterm's vi: texts, the changes made to them and undone, and the commands that make those. It
// knows no key, which the settings bind to its commands, no screen and no shell: a shell's line is one buffer of
// many. doc/client.md has what it takes of vi.
package edit

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/terminal"
)

// Pos is a place in a text: ahead of byte At of a line, both from 0 on
type Pos struct{ Line, At int }

func (p Pos) before(q Pos) bool { return p.Line < q.Line || p.Line == q.Line && p.At < q.At }

// Text is lines of valid UTF-8, one at least, each without its end
type Text struct{ lines []string }

// Lines is how many lines there are
func (t *Text) Lines() int { return len(t.lines) }

func (t *Text) Line(y int) string { return t.lines[y] }

func (t *Text) String() string { return strings.Join(t.lines, "\n") }

// of is what lies between two places, the first no later than the second
func (t *Text) of(from, to Pos) string {
	if from.Line == to.Line {
		return t.lines[from.Line][from.At:to.At]
	}
	var b strings.Builder
	b.WriteString(t.lines[from.Line][from.At:])
	for _, l := range t.lines[from.Line+1 : to.Line] {
		b.WriteString("\n" + l)
	}
	b.WriteString("\n" + t.lines[to.Line][:to.At])
	return b.String()
}

// put has in stand in the place of what lies between two places, and returns where it ends
func (t *Text) put(from, to Pos, in string) Pos {
	head, tail := t.lines[from.Line][:from.At], t.lines[to.Line][to.At:]
	lines := strings.Split(head+in, "\n")
	last := len(lines) - 1
	end := Pos{from.Line + last, len(lines[last])}
	lines[last] += tail
	t.lines = slices.Replace(t.lines, from.Line, to.Line+1, lines...)
	return end
}

// clean is s as a text may hold it
func clean(s string) string {
	return strings.ReplaceAll(strings.ToValidUTF8(s, string(utf8.RuneError)), "\x00", "")
}

// Cell is the runes of the first character of s, as a core lays one in a cell (doc/core.md), and the columns they
// take: a rune and the marks after it, a rune past ASCII after a joiner, or a skin tone after any past ASCII. A
// rune of no column with none before it is one by itself.
func Cell(s string) (runes string, cols int) {
	if s[0] >= ' ' && s[0] < 0x7f && (len(s) == 1 || s[1] < utf8.RuneSelf) { // as most text is
		return s[:1], 1
	}
	first, n := utf8.DecodeRuneInString(s)
	cols = terminal.RuneWidth(first)
	for last := first; cols > 0; {
		r, size := utf8.DecodeRuneInString(s[n:])
		tone := IsTone(r)
		switch {
		case size < 2 || unicode.IsControl(r), // s ends, or goes on with ASCII or bytes of no rune
			tone && first < utf8.RuneSelf, !tone && terminal.RuneWidth(r) > 0 && last != joiner:
			return s[:n], cols
		case tone || r == '\ufe0f':
			cols = 2
		}
		n, last = n+size, r
	}
	return s[:n], cols
}

const joiner = '\u200d'

// IsTone reports whether r is a skin tone, which joins the rune before
func IsTone(r rune) bool { return r >= 0x1f3fb && r <= 0x1f3ff }

// begins is where the character that holds byte i of s does
func begins(s string, i int) int {
	at := min(i, len(s))
	for at > 0 && (at == len(s) || !leads(s, at)) {
		at--
	}
	for at < len(s) {
		runes, _ := Cell(s[at:])
		if at+len(runes) > i {
			return at
		}
		at += len(runes)
	}
	return at
}

// leads reports whether a character begins at byte i of s whatever stands ahead of it
func leads(s string, i int) bool {
	if !utf8.RuneStart(s[i]) {
		return false
	}
	r, _ := utf8.DecodeRuneInString(s[i:])
	last, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsControl(r) || last != joiner && !IsTone(r) && terminal.RuneWidth(r) > 0
}

// tabStop is the columns from one of a tab's stops to the next
const tabStop = 8

// Columns are those that a character takes from column col of its line on: a tab goes to its stop, and a control
// character is shown as two
func Columns(runes string, cols, col int) int {
	switch {
	case runes == "\t":
		return tabStop - col%tabStop
	case runes[0] < ' ' || runes[0] == 0x7f:
		return 2
	}
	return cols
}

// column is the one that the character at p begins in
func (t *Text) column(p Pos) (col int) {
	for s := t.lines[p.Line][:p.At]; s != ""; {
		runes, cols := Cell(s)
		col, s = col+Columns(runes, cols, col), s[len(runes):]
	}
	return col
}

// at is the place in line y whose character is in column col, past its last where it has none there
func (t *Text) at(y, col int) Pos {
	s, at := t.lines[y], 0
	for x := 0; at < len(s); {
		runes, cols := Cell(s[at:])
		if x += Columns(runes, cols, x); x > col {
			break
		}
		at += len(runes)
	}
	return Pos{y, at}
}

// end is the place past the last character of line y
func (t *Text) end(y int) Pos { return Pos{y, len(t.lines[y])} }

// first is the place of the first character of line y that is not blank, or past its last
func (t *Text) first(y int) Pos {
	p := Pos{Line: y}
	for s := t.lines[y]; p.At < len(s); {
		runes, _ := Cell(s[p.At:])
		if runes != " " && runes != "\t" {
			break
		}
		p.At += len(runes)
	}
	return p
}

// after is the place past the character at p, p itself at its line's end
func (t *Text) after(p Pos) Pos {
	if s := t.lines[p.Line][p.At:]; s != "" {
		runes, _ := Cell(s)
		p.At += len(runes)
	}
	return p
}

// ahead is the place of the character ahead of p in its line, p itself at that one's start
func (t *Text) ahead(p Pos) Pos {
	if p.At > 0 {
		p.At = begins(t.lines[p.Line], p.At-1)
	}
	return p
}

// within is p as a place there is: on a character's start, or past its line's last
func (t *Text) within(p Pos) Pos {
	p.Line = min(max(p.Line, 0), len(t.lines)-1)
	s := t.lines[p.Line]
	if p.At = min(max(p.At, 0), len(s)); p.At < len(s) {
		p.At = begins(s, p.At)
	}
	return p
}
