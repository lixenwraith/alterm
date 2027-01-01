package client

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// mark is a shell's mark as the server found it: before a cell of its session's lines, with the
// status that a command's end gave, -1 for none, and when the command that it began or ended did and
// how long that took, as wire.Command has them, and its number, 0 for none known; ok is false where
// there is no such mark
type mark struct {
	at          view.Spot
	status      int
	began, took int64
	command     uint32
	ok          bool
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
	m := mark{status: f.Status, began: f.Began, took: f.Took, command: f.Command}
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

// look is a command that asks a session's marks one question after another, until it has what it is for.
// What is typed behind it waits for that a moment.
type look struct {
	of    *session
	does  func(l *look) // begins, and again where the lines were numbered anew
	n     uint32        // the question it has out, 0 for none; or else the command whose line it asked for,
	line  uint32        // and what has that
	said  func(line string)
	since time.Time
	stale bool   // it is to begin again, behind an update that is not
	seq   uint32 // this one
}

// What the strip says of a look that comes to nothing
const (
	noMarks   = "this shell is not set up for that: doc/shell.md"
	noCommand = "no older command"
	noFailed  = "no command failed"
	noOther   = "no older one failed"
	noOutput  = "it printed nothing"
	noLine    = "its command line is not known"
	notTaken  = "not copied, as you pressed another key"
)

// noPrompt is what it says of a prompt looked for, by whether that went back
var noPrompt = map[bool]string{true: "no older prompt", false: "no newer prompt"}

// looks begins a look over s, but where its shell never printed a mark
func (c *client) looks(s *session, does func(l *look)) {
	if st := &s.screen.State; !s.applied || st.Mark == 0 && st.Commands == 0 {
		c.message, c.owed = noMarks, true
		return
	}
	c.look = &look{of: s, does: does, since: time.Now(), stale: true, seq: s.seq - 1}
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
	l.stale, l.seq = true, s.seq-1
}

// looksAgain begins a look, and again one that lines it was not sent ended, once an update brought
// those and a view scrolled back is where a new width put it
func (c *client) looksAgain() {
	if l, s := c.look, c.look.of; l.stale && l.seq != s.seq && !s.seeking() {
		l.stale, l.said, c.owed = false, nil, true
		l.does(l)
	}
}

// waited reports whether what is typed waits for the look: a moment
func (l *look) waited() bool { return l != nil && time.Since(l.since) < rowsWait }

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
		c.looks(s, func(l *look) {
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
// cursor, or, entering that, above the view's end
func (c *client) failedPrev(s *session) {
	c.looks(s, func(l *look) {
		from := view.Spot{Line: c.first(s) + int64(c.height(s)) - 1, X: int(s.screen.State.Cols)}
		if s.mode != nil {
			from = c.cursor(s)
		}
		c.goesToFailed(l, from, from, false) // the command that from may lie in ends behind it
	})
}

// goesToFailed goes to the prompt of the first command that failed whose end lies behind from, or back
// ahead of it, where that prompt lies ahead of most; and else goes on back
func (c *client) goesToFailed(l *look, most, from view.Spot, back bool) {
	asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) { c.seeks(l, kind, from, back, take) }
	asks(core.MarkFailed, from, back, func(end mark) {
		next := after(most)
		if back {
			next = end.at
		}
		switch s := l.of; {
		case end.ok:
			commandOf(asks, end, func(prompt, output mark) {
				if !prompt.ok {
					prompt = output
				}
				if !prompt.ok || !behind(most, prompt.at) {
					c.goesToFailed(l, most, next, true)
					return
				}
				if s.mode == nil {
					c.enter(s)
				}
				c.comesTo(s, prompt.at)
				c.ends(end.says())
			})
		case !back:
			c.goesToFailed(l, most, next, true)
		case s.mode != nil:
			c.ends(noOther)
		default:
			c.ends(noFailed)
		}
	})
}

// says is how the command that m ended did: its status, and where that is known its time
func (m mark) says() string {
	if last := lastOf(&wire.Command{Mark: core.MarkEnd, Status: m.status, Began: m.began, Took: m.took}, time.Now()); last != "" {
		return last
	}
	return fmt.Sprintf("exit %d", m.status)
}

// commandOf finds by asks the command that end ended: its prompt, and where its output begins. Neither is
// there where a clear took them, and the last output ahead of the end is another's.
func commandOf(asks asker, end mark, then func(prompt, output mark)) {
	asks(core.MarkOutput, after(end.at), true, func(output mark) {
		if !output.ok || output.began != end.began {
			then(mark{}, mark{})
			return
		}
		asks(core.MarkPrompt, output.at, true, func(prompt mark) { then(prompt, output) })
	})
}

// asker asks for a mark of a kind nearest to a cell, ahead of it where back, whose answer take has unless
// what asks is over by then
type asker func(kind uint8, from view.Spot, back bool, take func(m mark))

// commandAt finds by asks the command meant: live the last one, and else that of the prompt the cell at is
// behind, or, where that ran none, the one before it. Then has that prompt and where its output begins.
func commandAt(asks asker, at view.Spot, live bool, then func(prompt, output mark)) {
	asks(core.MarkOutput, after(at), true, func(above mark) {
		if live {
			then(mark{}, above)
			return
		}
		asks(core.MarkPrompt, after(at), true, func(prompt mark) {
			if !prompt.ok || above.ok && behind(above.at, prompt.at) { // at is in its output
				then(prompt, above)
				return
			}
			asks(core.MarkOutput, prompt.at, false, func(below mark) {
				asks(core.MarkPrompt, prompt.at, false, func(next mark) {
					if below.ok && !(next.ok && behind(below.at, next.at)) {
						above = below
					}
					then(prompt, above)
				})
			})
		})
	})
}

// there is the command that the strip's pieces tell of in the last one's place: that of a view's first line
// scrolled back, or in the mode of its cursor. It is the one of every cell from one prompt up to the next,
// where there is one yet, with so many commands begun and this mark the shell's last.
type there struct {
	from, to view.Spot
	ends     bool // to is there: else a command more, or that one's end, may have it be another
	gone     bool // the lines are numbered anew since, or the other screen shown: no cell is one of these
	commands uint32
	mark     uint8
	of       wire.Command // of no mark where there is none
	last     bool         // it runs, so that it is the last, and told of as that is
	late     bool         // the walk that asks for it came to lines past update seq, behind which there is another
	seq      uint32
}

// holds reports whether h is what there is to tell of the cell at yet
func (h *there) holds(st *core.State, at view.Spot) bool {
	return !h.gone && !behind(h.from, at) && (h.ends && behind(h.to, at) || !h.ends && h.mark == st.Mark && h.commands == st.Commands)
}

// asksThere has the strip's pieces tell of the command that the view of s, the pane with the focus, begins
// with or that the mode's cursor is at, and asks for it where that is another than is known. Live, and on
// the other screen, they tell of the last. No frame waits for it, and one walk is out at a time.
func (c *client) asksThere(s *session) {
	st := &s.screen.State
	if s.mode == nil && s.screen.Back <= 0 || st.Modes&core.ModeAltScreen != 0 || st.Mark == 0 && st.Commands == 0 {
		if s.finds = nil; s.there != nil {
			s.there = nil
			c.retold()
		}
		return
	}
	at := view.Spot{Line: c.first(s), X: int(st.Cols)}
	if s.mode != nil {
		at = c.cursor(s)
	}
	if h := s.finds; h != nil && !(h.late && h.seq != s.seq) || !s.applied || s.sought.reach > 0 || s.there != nil && s.there.holds(st, at) {
		return
	}
	h := &there{from: at, to: at, commands: st.Commands, mark: st.Mark}
	s.finds = h
	asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) {
		c.asksMark(s, kind, from, back, func(m mark) {
			if s.finds == h {
				take(m)
			}
		}, func() { h.late, h.seq = true, s.seq })
	}
	commandAt(asks, at, false, func(prompt, output mark) {
		asks(core.MarkPrompt, at, false, func(next mark) {
			if h.ends = next.ok; next.ok {
				h.to = next.at
			}
			told := func() {
				switch {
				case prompt.ok:
					h.from = prompt.at
				case output.ok: // of a shell that marks no prompt, each cell by itself
					h.ends, h.to = true, after(at)
				default:
					h.from = view.Spot{Line: math.MinInt64}
				}
				s.there, s.finds = h, nil
				if s == c.focus {
					c.retold()
					c.asksThere(s) // which may be elsewhere by now
				}
			}
			if !output.ok {
				told()
				return
			}
			asks(core.MarkEnd, ahead(output.at), false, func(end mark) {
				if prompt.ok && behind(prompt.at, output.at) { // which ran none
					next = prompt
				}
				h.of = wire.Command{Mark: core.MarkEnd, Status: -1, Began: output.began, Took: output.took}
				if end.ok && !(next.ok && behind(end.at, next.at)) {
					h.of.Status = end.status
				} else {
					h.last = !next.ok
				}
				told()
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

// asksLine asks for the line of the command that output began, as its shell said it, "" where it said none or
// that is kept no more
func (c *client) asksLine(l *look, output mark, then func(line string)) {
	if output.command == 0 {
		then("")
		return
	}
	l.n, l.line, l.said = 0, output.command, then
	c.put(&wire.Fetch{Session: l.of.id, Kind: wire.FetchLine, N: output.command})
}

// lined takes the line of a command of s's that a look asked for
func (c *client) lined(s *session, f *wire.Fetched) {
	if l := c.look; l != nil && l.of == s && !l.stale && l.said != nil && l.line == f.N {
		then := l.said
		l.said = nil
		then(f.Data)
	}
}

// takes is the command that takes a command's output, or its line, as its shell said that and else as the
// screen has it: the last one's live, that of the view's first line scrolled back, and in the mode the
// cursor's. It selects it in the mode, or hands it to the clipboard and leaves all else as it is.
func takes(line, copied bool) func(*client, *session) {
	return func(c *client, s *session) {
		c.looks(s, func(l *look) {
			at, live := s.bottom(), s.mode == nil && s.screen.Back == 0
			if s.mode != nil {
				at = c.cursor(s)
			} else if !live {
				at = view.Spot{Line: c.first(s), X: int(s.screen.State.Cols)}
			}
			asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) { c.seeks(l, kind, from, back, take) }
			commandAt(asks, at, live, func(_, output mark) {
				if !output.ok {
					c.ends(noCommand)
					return
				}
				cells := func(said string) {
					if said != "" && copied {
						c.ends(c.copiesLine(said))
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
							c.selects(s, from, end, whole, said)
							c.ends("")
						}
					})
				}
				if line {
					c.asksLine(l, output, cells)
				} else {
					cells("")
				}
			})
		})
	}
}

// copiesLine hands both selections a command's line as its shell said it, and is what the strip says of that
func (c *client) copiesLine(line string) string {
	if c.copy(terminal.SelectionPrimary, line); !c.copy(terminal.SelectionClipboard, line) {
		return notCopied
	}
	return lineCopied(line)
}

// lineCopied says that a command's line was copied, and what line
func lineCopied(line string) string { return "command copied: " + oneLine(line) }

// selects selects in the mode the cells from one to end, on whose last rune its cursor then is where
// they are the whole of that row, and which stand for a text said, "" for their own: of one line those that hold it,
// with no prompt at their right
func (c *client) selects(s *session, from, end view.Spot, whole bool, said string) {
	if s.mode == nil {
		c.enter(s)
	}
	c.afresh(s, c.first(s))
	s.sel = &selection{anchor: from, extent: from, by: view.ByCell, from: view.Selection{Start: from, End: from}, some: true}
	ends := func(c *client, s *session) {
		last := view.On
		if whole && c.cursor(s) == end {
			last = view.RowLast
		}
		c.move(s, last, func(c *client, s *session) {
			if c.keepColumn(s); s.sel != nil {
				s.sel.said, s.sel.stand = said, s.sel.cells
			}
		})
	}
	s.mode.since = time.Now()
	if said == "" || strings.Contains(said, "\n") {
		c.place(s, end)
		ends(c, s)
	} else {
		c.place(s, from)
		c.move(s, view.Along(said, end), ends)
	}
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
		says = lineCopied(text)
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
// one's prompt and command line: of those that ended on the lines from lo up to hi, or behind them with
// their prompt among them. With live there is no end behind hi yet, as no command ended since.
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

// walk goes from one end of a command that failed to the next over the lines from lo up to hi, and to the
// first behind them, all where those are the last there are, and has found what failed so far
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
	asks := func(kind uint8, from view.Spot, back bool, take func(m mark)) { c.asksOn(w, kind, from, back, take) }
	asks(core.MarkFailed, from, false, func(end mark) {
		if !end.ok {
			c.walked(w)
			return
		}
		commandOf(asks, end, func(prompt, output mark) {
			if prompt.ok && prompt.at.Line < w.hi {
				last, _ := upTo(w.of, output.at)
				w.found = append(w.found, view.Selection{Start: prompt.at, End: last})
			}
			if end.at.Line >= w.hi {
				c.walked(w)
			} else {
				c.walkOn(w, end.at)
			}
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
