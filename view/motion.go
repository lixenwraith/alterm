package view

import (
	"strings"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/terminal"
)

// Motion is the cell a cursor at p goes to over s's lines, as far as those s holds tell:
// short where its session has the line lacks, which it would go on to and s does not hold
type Motion func(s *Screen, p Spot) (to Spot, lacks int64, short bool)

// Lines are the lines s's session holds, from the oldest up to end: history's and the
// screen's, or on the alternate screen, whose program draws every row, its own alone
func (s *Screen) Lines() (oldest, end int64) {
	oldest, end = s.Top(), s.Top()+int64(s.State.Rows)
	if s.State.Modes&core.ModeAltScreen == 0 {
		oldest -= int64(max(s.State.History, 0))
	}
	return oldest, end
}

// walk goes over the cells of a screen's lines from one of them on, a wide rune's pair one
type walk struct {
	s     *Screen
	at    Spot
	row   []core.Cell
	wraps bool  // the row goes on in the next
	lacks int64 // the line it was to go on to and could not, where short
	short bool
}

// walk is a walk of s from p, over no cell where s does not hold its line
func (s *Screen) walk(p Spot) walk {
	w := walk{s: s, at: p}
	if w.goes(p.Line) {
		w.at.X = min(max(p.X, 0), len(w.row)-1)
		w.pair()
	}
	return w
}

// goes has the walk on a line, and reports whether s holds it
func (w *walk) goes(line int64) bool {
	row, wraps, ok := w.s.Row(line)
	if !ok || len(row) == 0 {
		oldest, end := w.s.Lines()
		w.lacks, w.short = line, line >= oldest && line < end
		return false
	}
	w.row, w.wraps, w.at.Line = row, wraps, line
	return true
}

// pair has the walk on a wide rune's cell where it is on its spacer
func (w *walk) pair() {
	if w.at.X > 0 && w.row[w.at.X].Attrs&terminal.AttrSpacer != 0 {
		w.at.X--
	}
}

// within goes to the next cell of the row, d 1, or the one before, -1, where there is one
func (w *walk) within(d int) bool {
	x := w.at.X + d
	if d > 0 && x < len(w.row) && w.row[x].Attrs&terminal.AttrSpacer != 0 {
		x++
	}
	if x < 0 || x >= len(w.row) {
		return false
	}
	w.at.X = x
	w.pair()
	return true
}

// step goes to the next cell or the one before, over the rows' ends too, and reports whether
// there is one, and whether it is of the same line, through a row that wraps
func (w *walk) step(d int) (went, joined bool) {
	if w.within(d) {
		return true, true
	}
	joined = w.wraps
	if len(w.row) == 0 || !w.goes(w.at.Line+int64(d)) {
		return false, false
	}
	if w.at.X = 0; d < 0 {
		w.at.X, joined = len(w.row)-1, w.wraps
		w.pair()
	}
	return true, joined
}

// on is a step that stays in the line, and reports whether it went
func (w *walk) on(d int) bool {
	if w.within(d) {
		return true
	}
	if d > 0 && !w.wraps {
		return false
	}
	was := *w
	went, joined := w.step(d)
	if went && !joined {
		*w = was
	}
	return went && joined
}

func (w *walk) class() rune { return classAt(w.row, w.at.X) }

// Along is the motion from the first of the cells that a text of one line is in to the last, its rows joined where
// they wrap; or to another cell, where another text is there
func Along(text string, other Spot) Motion {
	return func(s *Screen, p Spot) (to Spot, lacks int64, short bool) {
		w, rest := s.walk(p), text
		for is := rest != "" && len(w.row) > 0; is; is = w.on(1) {
			runes := string(Selection{Start: w.at, End: w.at}.Append(nil, w.at.Line, w.row, w.wraps, s.Names))
			if runes == "" && (!w.wraps || w.at.X < len(w.row)-1 || rest[0] == ' ') { // else a wide rune left it erased
				runes = " "
			}
			if rest, is = strings.CutPrefix(rest, runes); !is {
				return other, 0, false
			}
			if rest == "" {
				return w.at, 0, false
			}
		}
		return other, w.lacks, w.short
	}
}

// run goes to the end, the way d goes, of the run of cells of one class it is in, through
// the rows that wrap
func (w *walk) run(d int) {
	if len(w.row) == 0 {
		return
	}
	for class := w.class(); ; {
		was := *w
		if !w.on(d) {
			return
		}
		if w.class() != class {
			*w = was
			return
		}
	}
}

func (w *walk) end() (Spot, int64, bool) { return w.at, w.lacks, w.short }

// Left and Right are the cells beside, through a row that wraps
func Left(s *Screen, p Spot) (Spot, int64, bool)  { return s.beside(p, -1) }
func Right(s *Screen, p Spot) (Spot, int64, bool) { return s.beside(p, 1) }

func (s *Screen) beside(p Spot, d int) (Spot, int64, bool) {
	w := s.walk(p)
	w.on(d)
	return w.end()
}

// WordForth is the start of the next word, p itself where there is none. A word is a run of
// cells a double press selects, but for blanks.
func WordForth(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(p)
	if len(w.row) == 0 {
		return w.end()
	}
	for in, class := true, w.class(); ; {
		went, joined := w.step(1)
		if !went {
			return p, w.lacks, w.short
		}
		if in = in && joined && w.class() == class; !in && w.class() != ' ' {
			return w.end()
		}
	}
}

// WordBack is the start of the word p is in, or of the one before where that is p
func WordBack(s *Screen, p Spot) (Spot, int64, bool) { return s.wordEnd(p, -1) }

// WordEnd is the last cell of the word p is in, or of the next where that is p
func WordEnd(s *Screen, p Spot) (Spot, int64, bool) { return s.wordEnd(p, 1) }

func (s *Screen) wordEnd(p Spot, d int) (Spot, int64, bool) {
	w := s.walk(p)
	for first := true; first || w.class() == ' '; first = false {
		if went, _ := w.step(d); !went {
			return p, w.lacks, w.short
		}
	}
	w.run(d)
	return w.end()
}

// LineStart is the first cell of p's line, over the rows that wrap into p's
func LineStart(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(Spot{p.Line, 0})
	for w.on(-1) {
		w.at.X = 0
	}
	return w.end()
}

// LineFirst is the first of its line's cells that is not blank, its first cell where none is
func LineFirst(s *Screen, p Spot) (Spot, int64, bool) {
	start, lacks, short := LineStart(s, p)
	if short {
		return start, lacks, short
	}
	w := s.walk(start)
	for len(w.row) > 0 && w.class() == ' ' {
		if !w.on(1) {
			return start, w.lacks, w.short
		}
	}
	return w.end()
}

// LineEnd is the cell of its line's last rune
func LineEnd(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(p)
	for w.wraps && w.goes(w.at.Line+1) {
	}
	w.at.X = max(written(w.row)-1, 0)
	return w.end()
}

// RowLast is the cell of its row's last rune
func RowLast(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(p)
	w.at.X = max(written(w.row)-1, 0)
	return w.end()
}

// RowFirst is the first cell of p's row that is not blank, its first where none is
func RowFirst(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(Spot{p.Line, 0})
	for len(w.row) > 0 && w.class() == ' ' {
		if !w.within(1) {
			w.at.X = 0
			break
		}
	}
	return w.end()
}

// On is p, or the wide rune's cell where p is on its spacer
func On(s *Screen, p Spot) (Spot, int64, bool) {
	w := s.walk(p)
	return w.end()
}
