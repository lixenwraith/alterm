package view

import (
	"strings"
	"unicode"

	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// Theme is what is raised over the panes is drawn in: tui's roles, a Key, and with Shadow the cells beside it in that role
type Theme struct {
	tui.Theme
	Key    tui.Style
	Shaded bool
}

// framedW and framedH are the least that has a frame
const framedW, framedH = 24, 5

// raise has w by h cells stand over the panes' rows until the next Draw, in the middle of them or with the corner of tui's
// frame at a cell as near as that has room, a title on it and in its foot a hint; and returns those, with a blank at each
// side, and all it took. With no room for a frame that is all there is, under the title.
func (v *View) raise(at *[2]int, w, h int, title, hint string) (in, box tui.Region) {
	rows, th := tui.NewRegion(v.Cells, v.W, 0, v.above, v.W, v.room), v.Theme.Full()
	if rows.W < framedW || rows.H < framedH {
		v.cover(rows)
		if th.Text = th.On(th.Raised); rows.H < 3 {
			rows.FillStyle(th.Text)
			return rows, rows
		}
		return rows.TitledPane(title, false, th), rows
	}
	if box = tui.Center(rows, w+4, h+2); at != nil {
		box = rows.Sub(max(min(at[0], rows.W-box.W), 0), max(min(at[1]-v.above, rows.H-box.H), 0), box.W, box.H)
	}
	if at := (tui.Region{X: box.X - rows.X, Y: box.Y - rows.Y}); v.Theme.Shaded {
		from := len(v.covered)
		v.cover(rows.Sub(at.X, at.Y, box.W+1, box.H+1))
		rows.Shadow(box, th.Shadow)
		for _, c := range v.covered[from:] { // tui has a rune a cell, and a wide one here has two
			v.Cells[c.at].Attrs |= c.cell.Attrs & (terminal.AttrWide | terminal.AttrSpacer)
		}
	} else {
		v.cover(box)
	}
	v.severs(box)
	in = box.Modal(tui.ModalOpts{Title: title, Theme: v.Theme.Theme})
	if n := columns(hint); n > 0 && n+4 <= box.W {
		v.text(box, (box.W-n-2)/2, box.H-1, " "+hint+" ", th.Faint(th.Muted, th.Raised))
	}
	return in.Sub(1, 0, in.W-2, in.H), box
}

// cover keeps the cells of r as they are for the next Draw
func (v *View) cover(r tui.Region) {
	v.raised = Rect{r.X, r.Y, r.W, r.H}
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			v.over(y*v.W + x)
		}
	}
}

// severs has the half of a wide rune beside r go blank whose other half that takes
func (v *View) severs(r tui.Region) {
	for y := r.Y; y < r.Y+r.H; y++ {
		if at := y*v.W + r.X; r.X > 0 && v.Cells[at].Attrs&terminal.AttrSpacer != 0 {
			c := v.over(at - 1)
			c.Rune, c.Attrs = ' ', c.Attrs&^terminal.AttrWide
		}
		if x := r.X + r.W; x < v.W && v.Cells[y*v.W+x].Attrs&terminal.AttrSpacer != 0 {
			c := v.over(y*v.W + x)
			c.Rune, c.Attrs = ' ', c.Attrs&^terminal.AttrSpacer
		}
	}
}

// rowOf is the cells of a row of r
func rowOf(r tui.Region, y int) []terminal.Cell { return r.Cells[(r.Y+y)*r.TotalW+r.X:][:r.W] }

// text writes s in style into row y of r from column x on, as far as that goes, and returns the column after it: as tui
// does, but a wide rune in two cells and a cluster by its number, which tui has as a rune each
func (v *View) text(r tui.Region, x, y int, s string, style tui.Style) int {
	for s != "" && x < r.W {
		runes, cols := edit.Cell(s)
		s = s[len(runes):]
		switch {
		case cols == 0:
		case x+cols > r.W:
			r.CellStyled(x, y, ' ', style)
		case cols == 1:
			r.CellStyled(x, y, v.runeOf(runes), style)
		default:
			lead, spacer := style, style
			lead.Attr, spacer.Attr = style.Attr|terminal.AttrWide, style.Attr|terminal.AttrSpacer
			r.CellStyled(x, y, v.runeOf(runes), lead)
			r.CellStyled(x+1, y, 0, spacer)
		}
		x += cols
	}
	return x
}

// marksIn underlines each of words where it stands in a row of r
func marksIn(r tui.Region, y int, words []string) {
	cells := rowOf(r, y)
	for _, word := range words {
		of := []rune(word)
		for at := 0; at+len(of) <= len(cells); at++ {
			i := 0
			for i < len(of) && unicode.ToLower(cells[at+i].Rune) == of[i] {
				i++
			}
			if i == len(of) {
				for ; i > 0; i-- {
					cells[at+i-1].Attrs |= terminal.AttrUnderline
				}
			}
		}
	}
}

// cut is s as far as it fits in n columns, with the theme's mark where that is not all of it
func (v *View) cut(s string, n int) string {
	if columns(s) <= n {
		return s
	} else if n < 1 {
		return ""
	}
	var b strings.Builder
	for cols := 0; ; {
		of, rest := first(s)
		if cols += columns(of); cols > n-1 {
			return strings.TrimRight(b.String(), " ") + string(v.Theme.Full().Glyphs.Cut)
		}
		b.WriteString(of)
		s = rest
	}
}
