package edit

import "strings"

// Buffer is a text and what was done to it: groups of changes, each undone and done again as one
type Buffer struct {
	Text
	most         int // the bytes it holds at most
	size         int
	done, undone []group
	open         bool // the last group takes the next change
}

// group is changes undone as one, and where the cursor was ahead of them
type group struct {
	at      Pos
	changes []change
}

// change is in put in the place of out
type change struct {
	at      Pos
	out, in string
}

// NewBuffer is a buffer of a text, which holds most bytes at most: what would pass that is not done
func NewBuffer(text string, most int) *Buffer {
	b := &Buffer{most: most}
	b.lines = []string{""}
	if text = clean(text); len(text) <= most {
		b.lines, b.size = strings.Split(text, "\n"), len(text)
	}
	return b
}

// begin has the changes from here on be a group of their own, made with the cursor at p
func (b *Buffer) begin(p Pos) {
	b.done, b.open = append(b.done, group{at: p}), true
}

// close ends the group, which goes where it changed nothing
func (b *Buffer) close() {
	if n := len(b.done); b.open && n > 0 && len(b.done[n-1].changes) == 0 {
		b.done = b.done[:n-1]
	}
	b.open = false
}

// change has in stand in the place of what lies between two places, and returns where it ends, or false for one
// that the buffer has no room for
func (b *Buffer) change(from, to Pos, in string) (Pos, bool) {
	out := strings.Clone(b.of(from, to)) // which would hold the line it was cut from
	if out == in {
		return to, true
	}
	if b.size+len(in)-len(out) > b.most {
		return from, false
	}
	if !b.open {
		b.begin(from)
	}
	g := &b.done[len(b.done)-1]
	g.changes, b.undone = append(g.changes, change{from, out, in}), nil
	b.size += len(in) - len(out)
	return b.put(from, to, in), true
}

// past is where a text that begins at p ends
func past(p Pos, text string) Pos {
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		return Pos{p.Line + strings.Count(text, "\n"), len(text) - i - 1}
	}
	return Pos{p.Line, p.At + len(text)}
}

// undo undoes the last group, or does the last one undone again, and returns where the cursor was ahead of it, or
// that the first line it changed is where that is another; false for none
func (b *Buffer) undo(again bool) (at Pos, inLine, ok bool) {
	b.close()
	from, to := &b.done, &b.undone
	if again {
		from, to = to, from
	}
	n := len(*from)
	if n == 0 {
		return Pos{}, false, false
	}
	g := (*from)[n-1]
	*from, *to = (*from)[:n-1], append(*to, g)
	top, last := len(b.lines), 0
	for i := range g.changes {
		c := g.changes[i]
		if !again {
			c = g.changes[len(g.changes)-1-i]
			c.out, c.in = c.in, c.out
		}
		b.size += len(c.in) - len(c.out)
		end := b.put(c.at, past(c.at, c.out), c.in)
		top, last = min(top, c.at.Line), max(last, end.Line)
	}
	if g.at.Line < top-1 || g.at.Line > last+1 {
		return Pos{min(top, len(b.lines)-1), 0}, true, true
	}
	return b.within(g.at), false, true
}
