package client

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// titleCells is the most cells of a title, or a name, that a tab shows
const titleCells = 24

// strip is what stands on the strip, as the settings have it
type strip struct {
	sides      [2][]part     // the pieces at its left, and at its right
	leading    bool          // whether the prefix led as the frame was given what those show
	marked     bool          // a piece shows while it does, for which the strip's end shows it else
	tab, shown part          // a tab's piece, and the shown one's
	values     config.Values // what the names of the sides' texts stand for
	belled     terminal.Cell // a tab's style where its bell rang,
	unseen     terminal.Cell // and where it has output unseen

	// Its commands and clocks: whether it has a row for them, when one is due next, what the
	// commands' runs come to, and what runs those
	on      bool
	due     *time.Timer
	prints  chan printed
	execute func(argv []string, r *run, tell func(line []byte, err error))
}

// part is a piece as the settings have it, its style over the strip's own, and what it shows
type part struct {
	*config.Piece
	style terminal.Cell
	shows []view.Piece

	// A command's or a clock's: when it is due next, and was last, by the machine's clock; and a
	// command's settings' key, its last run, and whether the strip said why it did not start
	due, was time.Time
	key      string
	run      *run
	said     bool
}

// newStrip is a strip of no settings yet
func newStrip() strip {
	st := strip{due: time.NewTimer(time.Hour), prints: make(chan printed, 16), execute: execute}
	st.due.Stop()
	return st
}

// set has the strip be as cfg has it, whose styles it gives v. The runs of the settings before are
// ended, and what they tell since is of no piece it has.
func (st *strip) set(cfg *config.Config, v *view.View) {
	st.rest()
	set, own, lit := &cfg.Strip, view.Bar, view.Lit
	if set.Style != config.Plain {
		own = set.Style
	}
	if set.Shown.Style != config.Plain {
		lit = view.Over(set.Shown.Style, own)
	}
	v.Bar, v.Lit, v.Center, v.Top = &own, &lit, set.Center, set.Top
	st.tab, st.shown = part{Piece: &set.Tab, style: view.Over(set.Tab.Style, own)}, part{Piece: &set.Shown, style: lit}
	st.unseen = view.Over(set.Unseen, st.tab.style)
	if st.belled = view.Over(set.Bell, st.unseen); len(set.Shown.Text) == 0 {
		set.Shown.Text = set.Tab.Text
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	st.values = config.Values{config.NameHost: host, config.NamePrefix: cfg.Prefix.String(), config.NameGroup: st.values[config.NameGroup]}
	st.sides, st.marked = [2][]part{}, false
	for i, side := range [...][]config.Piece{set.Left, set.Right} {
		for j := range side {
			p := part{Piece: &side[j], style: view.Over(side[j].Style, own), key: fmt.Sprintf("strip.%s[%d]", [...]string{"left", "right"}[i], j)}
			if !p.isTimed() {
				p.shows = []view.Piece{{Text: p.Text.Fill(&st.values), Style: p.style}}
			}
			st.sides[i], st.marked = append(st.sides[i], p), st.marked || p.Waits
		}
	}
}

// lay gives the frame what each side shows, a piece that waits for the prefix blank but while
// that leads a command
func (c *client) lay() {
	c.strip.leading = c.leading
	for i, shows := range [...]*[]view.Piece{&c.frame.Left, &c.frame.Right} {
		*shows = nil // the view has the last to compare
		for _, p := range c.strip.sides[i] {
			for _, piece := range p.shows {
				piece.Blank = p.Waits && !c.leading
				*shows = append(*shows, piece)
			}
		}
	}
}

// grouped has the texts at the sides be of a group of this name
func (st *strip) grouped(name string) {
	st.values[config.NameGroup] = name
	for i := range st.sides {
		for j := range st.sides[i] {
			if p := &st.sides[i][j]; !p.isTimed() {
				p.shows = []view.Piece{{Text: p.Text.Fill(&st.values), Style: p.style}}
			}
		}
	}
}

// retab has the frame have the tabs of the group shown as they are by now, and its sides that one's
// name, and reports whether any of that is another
func (c *client) retab() bool {
	g := c.groupOf(c.group)
	if !c.untold || g == nil {
		return false
	}
	c.untold = false
	named := g.Name != c.strip.values[config.NameGroup]
	if named {
		c.strip.grouped(g.Name)
		c.lay()
	}
	tabs, f, was := make([]view.Tab, 0, len(g.Tabs)), &c.frame, c.frame.Current
	for i, id := range g.Tabs {
		tabs = append(tabs, c.tells(g, c.tabOf(id), i+1))
	}
	if f.Current = slices.Index(g.Tabs, g.Shown); slices.Equal(tabs, f.Tabs) {
		return named || f.Current != was
	}
	f.Tabs = tabs
	return true
}

// tells is the tab t of g, the one at a place, as the settings have it: its name, or its program's,
// the title of that and its marks. What its panes shown here did is seen.
func (c *client) tells(g *wire.Group, t *wire.Tab, at int) view.Tab {
	p, name, title, style, marks := &c.strip.tab, t.Name, "", c.strip.tab.style, ""
	rang, wrote, copied := false, false, false
	for _, part := range t.Parts {
		if part.Of > 0 {
			continue
		}
		of, s := c.paneOf(part.ID), c.find(part.ID)
		if s == nil || !s.shown {
			rang, wrote = rang || of.Rang, wrote || of.Wrote
		}
		copied = copied || c.setBy[0] == part.ID || c.setBy[1] == part.ID
		if part.ID == t.Focus {
			if name = cmp.Or(name, of.Program); s != nil && s.titled {
				title = s.title
			} else {
				title = of.Title
			}
		}
	}
	for _, m := range [...]struct {
		is   bool
		mark string
	}{{rang, "!"}, {wrote, "#"}, {t.ID == g.Before, "-"}, {t.Fill || t.ID == g.Shown && c.alone, "Z"}, {copied, "+"}} {
		if m.is {
			marks += m.mark
		}
	}
	switch {
	case t.ID == g.Shown:
		p, style = &c.strip.shown, c.strip.shown.style
	case rang:
		style = c.strip.belled
	case wrote:
		style = c.strip.unseen
	}
	values := config.Values{config.NameNumber: strconv.Itoa(at), config.NameMarks: marks}
	short := p.Text.Fill(&values)
	values[config.NameTitle], values[config.NameProgram] = view.Cut(title, titleCells), view.Cut(name, titleCells)
	return view.Tab{Piece: view.Piece{Text: p.Text.Fill(&values), Style: style, Blank: p.Waits && !c.leading}, Short: short}
}
