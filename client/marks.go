package client

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
)

// mark is a shell's mark as the server found it: before a cell of its session's lines, with the
// status that a command's end gave, -1 for none; ok is false where there is no such mark
type mark struct {
	at     view.Spot
	status int
	ok     bool
}

// question is a wire.Mark not answered yet, by the client's number: take has its answer, and late is
// called for one of lines that this client was not sent yet, or that were numbered anew since
type question struct {
	n    uint32
	of   *session
	take func(m mark)
	late func()
}

// after and ahead are the cells beside p, whether they are a row's or not: a mark at p stands ahead of
// the one and behind the other
func after(p view.Spot) view.Spot { return view.Spot{Line: p.Line, X: p.X + 1} }
func ahead(p view.Spot) view.Spot { return view.Spot{Line: p.Line, X: p.X - 1} }

// behind reports whether p lies behind q
func behind(p, q view.Spot) bool { return p.Line > q.Line || p.Line == q.Line && p.X > q.X }

// asksMark asks for the mark of a kind that stands nearest to a cell of s's lines, ahead of that where
// back, else behind it, and returns the question's number
func (c *client) asksMark(s *session, kind uint8, from view.Spot, back bool, take func(m mark), late func()) uint32 {
	c.searches++
	c.questions = append(c.questions, question{c.searches, s, take, late})
	c.put(&wire.Mark{Session: s.id, N: c.searches, Kind: kind, Back: back, Lines: s.screen.State.Lines,
		From: wire.Spot{Row: int(from.Line - s.screen.Top()), X: from.X}})
	return c.searches
}

// answered takes f where it answers a question, and reports whether it does. Those asked before it
// have no answer to come, their session gone.
func (c *client) answered(f *wire.Found) bool {
	i := slices.IndexFunc(c.questions, func(q question) bool { return q.n == f.N })
	if i < 0 {
		return false
	}
	q, s := c.questions[i], c.questions[i].of
	if c.questions = slices.Delete(c.questions, 0, i+1); c.find(s.id) != s || !s.attached || !s.applied {
		return true
	}
	m := mark{status: f.Status}
	up, anew := view.Since(s.screen.State.Lines, f.Lines)
	m.at = view.Spot{Line: s.screen.Top() + up + int64(f.First.Row), X: f.First.X}
	if oldest, end := s.screen.Lines(); anew != 0 || f.Found && m.at.Line >= end {
		q.late()
	} else {
		m.ok = f.Found && m.at.Line >= oldest // and history has not let go of it since
		q.take(m)
	}
	return true
}

// lookMost bounds how long the command that looks for what failed looks at once, a var for a test
var lookMost = 100 * time.Millisecond

// look is a command that asks a session's marks one question after another, until it has what it is for.
// What is typed behind it waits for that a moment, but behind one that looks far, which it ends.
type look struct {
	of    *session
	does  func(l *look) // begins, and again where the lines were numbered anew
	n     uint32        // the question it has out, 0 for none
	since time.Time
	stale bool   // it is to begin again, behind an update that is not
	seq   uint32 // this one

	// One that looks far: whether it does, and rests, its time up; the line it began at; and the end
	// of a command it goes on from
	far, rests bool
	first      int64
	at         view.Spot
}

// What the strip says of a look that comes to nothing
const (
	noMarks   = "this shell marks no prompts"
	noCommand = "no command above"
	noFailed  = "no command failed"
	noOther   = "none failed above"
	noOutput  = "it printed nothing"
	noLine    = "its command line is not marked"
	notTaken  = "not copied: another key came first"
)

// noPrompt is what it says of a prompt looked for, by whether that went back
var noPrompt = map[bool]string{true: "no prompt above", false: "no prompt below"}

// looks begins a look over s, but where its shell never printed a mark
func (c *client) looks(s *session, far bool, does func(l *look)) {
	if st := &s.screen.State; !s.applied || st.Mark == 0 && st.Commands == 0 {
		c.message, c.owed = noMarks, true
		return
	}
	c.look = &look{of: s, does: does, since: time.Now(), far: far, stale: true, seq: s.seq - 1}
	c.looksAgain()
}

// seeks asks l's next question, whose answer take has unless l is over by then
func (c *client) seeks(l *look, kind uint8, from view.Spot, back bool, take func(m mark)) {
	n := uint32(0)
	is := func() bool { return c.look == l && l.n == n && !l.stale }
	n = c.asksMark(l.of, kind, from, back, func(m mark) {
		if is() {
			take(m)
		}
	}, func() {
		if is() {
			l.stale, l.seq = true, l.of.seq
		}
	})
	l.n = n
}

// ends ends the look, and has the strip say what came of it, "" for nothing
func (c *client) ends(says string) {
	c.look = nil
	if says != "" {
		c.message, c.owed = says, true
	}
}

// outrun has the look over s begin again, its lines counted from lines before an update that numbered
// them anew, or that shows the other screen, flipped
func (c *client) outrun(s *session, lines uint64, flipped bool) {
	l := c.look
	if _, anew := view.Since(lines, s.screen.State.Lines); l.of != s || anew == 0 && !flipped {
		return
	}
	if l.rests {
		c.look = nil // where it came to is no line of these
		return
	}
	l.stale, l.seq = true, s.seq-1
}

// looksAgain begins a look, and again one that lines it was not sent ended, once an update brought
// those and a view scrolled back is where a new width put it
func (c *client) looksAgain() {
	if l, s := c.look, c.look.of; l.stale && l.seq != s.seq && (s.sought.reach == 0 || !s.coming()) {
		l.stale, c.owed = false, true
		l.does(l)
	}
}

// waited reports whether what is typed waits for the look: a moment, but for one that looks far
func (l *look) waited() bool { return l != nil && !l.far && time.Since(l.since) < rowsWait }

// comesTo has the mode's cursor be on a mark's cell, and the view begin at its line where it did not
// show that
func (c *client) comesTo(s *session, at view.Spot) {
	first := c.first(s)
	if at.Line < first || at.Line >= first+int64(c.height(s)) {
		first = at.Line
	}
	c.afresh(s, first)
	c.place(s, view.Spot{Line: at.Line, X: min(at.X, max(int(s.screen.State.Cols)-1, 0))})
	c.keepColumn(s)
}

// prompts is the command that goes to the prompt before, back, or to the one after: the view, to begin
// with that, from its first line; or in the mode the cursor
func prompts(back bool) func(*client, *session) {
	return func(c *client, s *session) {
		c.looks(s, false, func(l *look) {
			from := view.Spot{Line: c.first(s)}
			if s.mode != nil {
				from = c.cursor(s)
			} else if !back {
				from.X = int(s.screen.State.Cols)
			}
			c.seeks(l, core.MarkPrompt, from, back, func(m mark) {
				was := s.screen.Back
				switch {
				case !m.ok:
					c.ends(noPrompt[back])
				case s.mode != nil:
					c.comesTo(s, m.at)
					c.ends("")
				default:
					if c.scroll(s, int(s.screen.Top()-m.at.Line)-was); s.screen.Back == was {
						c.ends(noPrompt[back]) // it is on the live screen, which the view does not go down
					} else {
						c.ends("")
					}
				}
			})
		})
	}
}

// bottom is the last cell a mark of s's lines may stand at, past their last
func (s *session) bottom() view.Spot {
	_, end := s.screen.Lines()
	return view.Spot{Line: end - 1, X: int(s.screen.State.Cols)}
}

// failedPrev is the command that goes, in the mode, to the prompt of the last command that failed above the
// cursor, or, entering that, above the view's end. It looks for lookMost, and goes on from there as it
// is asked again.
func (c *client) failedPrev(s *session) {
	if l := c.look; l != nil && l.of == s && l.rests {
		l.rests, l.since = false, time.Now()
		c.failedAbove(l, l.at)
		return
	}
	c.looks(s, true, func(l *look) {
		from := view.Spot{Line: c.first(s) + int64(c.height(s)) - 1, X: int(s.screen.State.Cols)}
		if s.mode != nil {
			from = c.cursor(s)
		}
		l.first = from.Line
		c.seeks(l, core.MarkEnd, from, false, func(end mark) { // of the command that from may lie in
			if end.ok {
				c.judges(l, end, from, after(from))
			} else {
				c.failedAbove(l, after(from))
			}
		})
	})
}

// failedAbove goes on with l from the nearest end of a command ahead of from
func (c *client) failedAbove(l *look, from view.Spot) {
	if time.Since(l.since) >= lookMost {
		l.rests, l.at, l.n = true, from, 0
		c.message, c.owed = fmt.Sprintf("none failed in %d lines: again looks on", l.first-from.Line), true
		return
	}
	c.seeks(l, core.MarkEnd, from, true, func(end mark) {
		if end.ok {
			c.judges(l, end, view.Spot{Line: l.first, X: int(l.of.screen.State.Cols)}, end.at)
		} else if l.of.mode != nil {
			c.ends(noOther)
		} else {
			c.ends(noFailed)
		}
	})
}

// judges goes to the prompt of the command that end ended, where it failed and that lies ahead of most,
// and else goes on ahead of next
func (c *client) judges(l *look, end mark, most, next view.Spot) {
	if end.status <= 0 {
		c.failedAbove(l, next)
		return
	}
	asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) { c.seeks(l, kind, from, back, take) }
	commandOf(asks, end, func(prompt, output mark) {
		if !prompt.ok {
			prompt = output
		}
		if s := l.of; !prompt.ok || !behind(most, prompt.at) {
			c.failedAbove(l, next)
		} else {
			if s.mode == nil {
				c.enter(s)
			}
			c.comesTo(s, prompt.at)
			c.ends(fmt.Sprintf("exit %d", end.status))
		}
	})
}

// commandOf finds by asks the command that end ended: its prompt, and where its output begins. A shell
// says a status on an empty line too, and on one left by Ctrl+C, which ends none: a prompt then stands
// between the end and the last output ahead of it.
func commandOf(asks func(kind uint8, from view.Spot, back bool, take func(m mark)), end mark, then func(prompt, output mark)) {
	asks(core.MarkOutput, after(end.at), true, func(output mark) {
		if !output.ok {
			then(mark{}, mark{})
			return
		}
		asks(core.MarkPrompt, ahead(output.at), false, func(next mark) {
			if next.ok && behind(end.at, next.at) {
				then(mark{}, mark{})
				return
			}
			asks(core.MarkPrompt, output.at, true, func(prompt mark) { then(prompt, output) })
		})
	})
}

// commandAt finds where the output begins of the command meant: live the last one's, and else that of
// the prompt the cell at is behind, or, where that ran none, of the command before it
func (c *client) commandAt(l *look, at view.Spot, live bool, then func(output mark)) {
	c.seeks(l, core.MarkOutput, after(at), true, func(above mark) {
		if live {
			then(above)
			return
		}
		c.seeks(l, core.MarkPrompt, after(at), true, func(prompt mark) {
			if !prompt.ok || above.ok && behind(above.at, prompt.at) { // at is in its output
				then(above)
				return
			}
			c.seeks(l, core.MarkOutput, prompt.at, false, func(below mark) {
				c.seeks(l, core.MarkPrompt, prompt.at, false, func(next mark) {
					if below.ok && !(next.ok && behind(below.at, next.at)) {
						above = below
					}
					then(above)
				})
			})
		})
	})
}

// written is the row behind the last one with a rune of s's screen, where the output of a command that
// runs yet ends
func (s *session) written() view.Spot {
	cells, cols := s.screen.Cells, max(int(s.screen.State.Cols), 1)
	n := len(cells)
	for n > 0 && cells[n-1].Rune <= ' ' {
		n--
	}
	return view.Spot{Line: s.screen.Top() + int64((n+cols-1)/cols)}
}

// partOf finds the cells of the command whose output begins at output, from up to to: its command
// line's, or those it printed, up to its end, or to the next prompt of a shell that marks none, or as
// far as it came
func (c *client) partOf(l *look, output mark, line bool, then func(from, to view.Spot)) {
	if line {
		c.seeks(l, core.MarkLine, output.at, true, func(begins mark) {
			if begins.ok {
				then(begins.at, output.at)
			} else {
				c.ends(noLine)
			}
		})
		return
	}
	c.seeks(l, core.MarkEnd, ahead(output.at), false, func(end mark) {
		c.seeks(l, core.MarkPrompt, ahead(output.at), false, func(next mark) {
			switch {
			case next.ok && (!end.ok || behind(end.at, next.at)):
				then(output.at, next.at)
			case end.ok:
				then(output.at, end.at)
			default:
				then(output.at, l.of.written())
			}
		})
	})
}

// takes is the command that takes a command's output, or its line: the last one's live, that of the
// view's first line scrolled back, and in the mode the cursor's. It selects it in the mode, or hands it
// to the clipboard and leaves all else as it is.
func takes(line, copied bool) func(*client, *session) {
	return func(c *client, s *session) {
		c.looks(s, false, func(l *look) {
			at, live := s.bottom(), s.mode == nil && s.screen.Back == 0
			if s.mode != nil {
				at = c.cursor(s)
			} else if !live {
				at = view.Spot{Line: c.first(s), X: int(s.screen.State.Cols)}
			}
			c.commandAt(l, at, live, func(output mark) {
				if !output.ok {
					c.ends(noCommand)
					return
				}
				c.partOf(l, output, line, func(from, to view.Spot) {
					end, whole := upTo(s, to)
					switch {
					case behind(from, end):
						c.ends(noOutput)
					case copied:
						c.lifts(l, view.Selection{Start: from, End: end}, line)
					default:
						c.selects(s, from, end, whole)
						c.ends("")
					}
				})
			})
		})
	}
}

// selects selects in the mode the cells from one to end, on whose last rune its cursor then is where
// they are the whole of that row
func (c *client) selects(s *session, from, end view.Spot, whole bool) {
	if s.mode == nil {
		c.enter(s)
	}
	c.afresh(s, c.first(s))
	s.sel = &selection{anchor: from, extent: from, by: view.ByCell, from: view.Selection{Start: from, End: from}, some: true}
	s.mode.since = time.Now()
	c.place(s, end)
	last := view.On
	if whole {
		last = view.RowLast
	}
	c.move(s, last, (*client).keepColumn)
}

// lifts hands the clipboard the text of cells, taken as a selection's is and shown by none. The one
// there is stays, and l goes on until it has the text.
func (c *client) lifts(l *look, cells view.Selection, line bool) {
	s, was := l.of, l.of.sel
	l.n, s.asked, c.owed = 0, false, true
	s.sel = &selection{anchor: cells.Start, extent: cells.End, from: cells, cells: cells, some: true, taking: true, clip: true,
		under: &unshown{was: was, seq: s.seq, line: line}}
	c.take(s, 0, nil)
}

// unshown is what a selection is that a command takes a text by and the view does not show: the one
// that is shown, as of an update of its session, and whether the text is a command line's
type unshown struct {
	was  *selection
	seq  uint32
	line bool
}

// unlift has s's own selection be there again where a command takes a text by another, which is not
// copied then: the user goes on to something else
func (c *client) unlift(s *session) {
	if s != nil && s.sel != nil && s.sel.under != nil {
		s.sel, c.message, c.owed = s.sel.under.was, notTaken, true
	}
}

// handed follows the text of an unshown selection, once the clipboard took it or did not: the one it
// stood before is s's again, unless its lines may be others since
func (c *client) handed(s *session, sel *selection, took bool) {
	if s.sel = sel.under.was; s.mode == nil && s.seq != sel.under.seq {
		s.sel = nil
	}
	says := ""
	switch text := sel.text; {
	case !took:
	case sel.under.line:
		says, _, _ = strings.Cut(text, "\n")
		says = "command copied: " + says
	case strings.Trim(text, "\n") == "":
		says = noOutput
	case !strings.Contains(text, "\n"):
		says = "output copied: 1 line"
	default:
		says = fmt.Sprintf("output copied: %d lines", 1+strings.Count(text, "\n"))
	}
	if c.look != nil && c.look.of == s {
		c.look = nil
	}
	if c.owed = true; says != "" {
		c.message = says
	}
}

// fails is what a client knows of the commands that failed among a session's lines, the cells of each
// one's prompt and command line: of those that ended on the lines from lo up to hi, and of the first
// behind each part of them it asked for, whose prompt may be among them. With live there is none behind
// hi yet, as no command ended since.
type fails struct {
	all    []view.Selection // by where they begin
	lo, hi int64
	live   bool
	n      uint32     // of the walk over their ends that asks now, 0 for none
	walks  uint32     // how many there were
	seq    uint32     // the update a walk came to lines past, behind which there is another
	late   bool       // and none is before
	was    core.State // the session's ahead of an update
}

// endsOf is how many commands a session's shell said the end of, by what a state has of its marks
func endsOf(st *core.State) uint32 {
	if st.Mark == core.MarkOutput {
		return st.Commands - 1
	}
	return st.Commands
}

// asksFailed asks for the commands that failed on the lines s's pane shows, but those known: no frame
// waits for them, and each prompt has its ground in the one behind the answers
func (c *client) asksFailed(s *session) {
	f, st := s.fails, &s.screen.State
	if f == nil {
		f = new(fails)
		s.fails, s.pane.Fails = f, c.cfg.Panes.PromptFailed.RGB
	}
	if f.n != 0 || f.late && f.seq == s.seq || !s.applied || st.Mark == 0 && st.Commands == 0 || st.Modes&core.ModeAltScreen != 0 || s.sought.reach > 0 {
		return
	}
	oldest, end := s.screen.Lines()
	lo := max(c.first(s), oldest)
	hi := min(lo+int64(c.height(s)), end)
	switch {
	case f.hi <= f.lo || hi < f.lo || lo > f.hi && !f.live || f.hi-f.lo > seekRows: // none is known beside
		f.all, f.lo, f.hi, f.live = nil, lo, lo, false
		c.regrounds(s)
	case lo < f.lo:
		hi = f.lo
	case hi > f.hi && !f.live:
		lo = f.hi
	default:
		return
	}
	f.walks, f.late = f.walks+1, false
	f.n = f.walks
	w := &walk{of: s, f: f, n: f.n, lo: lo, hi: hi, all: hi == end}
	c.walkOn(w, view.Spot{Line: lo, X: -1})
}

// walk goes from one end of a command to the next over the lines from lo up to hi, and to the first
// behind them, all where those are the last there are, and has found what failed so far
type walk struct {
	of     *session
	f      *fails
	n      uint32
	lo, hi int64
	all    bool
	found  []view.Selection
}

// asksOn asks w's next question, whose answer take has unless w is over by then
func (c *client) asksOn(w *walk, kind uint8, from view.Spot, back bool, take func(m mark)) {
	is := func() bool { return w.of.fails == w.f && w.f.n == w.n }
	c.asksMark(w.of, kind, from, back, func(m mark) {
		if is() {
			take(m)
		}
	}, func() {
		if is() {
			w.f.n, w.f.late, w.f.seq = 0, true, w.of.seq
		}
	})
}

// walkOn goes on with w to the first end behind a cell, and with none there, or one behind hi, to its own
func (c *client) walkOn(w *walk, from view.Spot) {
	c.asksOn(w, core.MarkEnd, from, false, func(end mark) {
		if !end.ok {
			c.walked(w)
			return
		}
		next := func() {
			if end.at.Line >= w.hi {
				c.walked(w)
			} else {
				c.walkOn(w, end.at)
			}
		}
		if end.status <= 0 {
			next()
			return
		}
		asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) { c.asksOn(w, kind, from, back, take) }
		commandOf(asks, end, func(prompt, output mark) {
			if prompt.ok {
				last, _ := upTo(w.of, output.at)
				w.found = append(w.found, view.Selection{Start: prompt.at, End: last})
			}
			next()
		})
	})
}

// upTo is the last cell of s's ahead of one, and whether that is the last of the row above
func upTo(s *session, to view.Spot) (last view.Spot, above bool) {
	if to.X > 0 {
		return ahead(to), false
	}
	return view.Spot{Line: to.Line - 1, X: max(int(s.screen.State.Cols)-1, 0)}, true
}

// walked has w's session know what w found
func (c *client) walked(w *walk) {
	f, n := w.f, len(w.f.all)
	for _, is := range w.found {
		if i, known := slices.BinarySearchFunc(f.all, is, func(a, b view.Selection) int {
			return cmp.Or(cmp.Compare(a.Start.Line, b.Start.Line), cmp.Compare(a.Start.X, b.Start.X))
		}); !known {
			f.all = slices.Insert(f.all, i, is)
		}
	}
	f.n, f.lo, f.hi, f.live = 0, min(f.lo, w.lo), max(f.hi, w.hi), f.live || w.all
	if len(f.all) > n {
		c.regrounds(w.of)
	}
	c.asksFailed(w.of)
}

// regrounds has s's pane show the prompts of the commands that are known to have failed
func (c *client) regrounds(s *session) {
	s.pane.Failed, c.owed = slices.Clone(s.fails.all), true
}

// follows has what is known of s's commands be what holds behind an update u of it: of lines numbered
// anew, or of the other screen, nothing, and else all but a prompt that was written on. With one, or a
// command ended since, those that ended on the screen's lines are asked for again.
func (c *client) follows(s *session, u *wire.Update) {
	f, st, was, top := s.fails, &s.screen.State, &s.fails.was, s.screen.Top()
	up, anew := view.Since(was.Lines, st.Lines)
	if anew != 0 || (st.Modes^was.Modes)&core.ModeAltScreen != 0 {
		s.fails, s.pane.Failed = nil, nil
		return
	}
	n := len(f.all)
	for i := n - 1; i >= 0 && f.all[i].End.Line >= top; i-- {
		for line := max(f.all[i].Start.Line, top); line <= f.all[i].End.Line; line++ {
			if marks(u.Dirty, int(line-top)) {
				f.all = slices.Delete(f.all, i, i+1)
				break
			}
		}
	}
	if len(f.all) < n {
		c.regrounds(s)
	} else if endsOf(st) == endsOf(was) {
		return
	}
	f.n, f.live, f.hi = 0, false, max(min(f.hi, top-up), f.lo)
}
