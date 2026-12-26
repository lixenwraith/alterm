package client

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// titleCells is the most cells of a title that a tab shows
const titleCells = 24

// strip is what stands on the strip, as the settings have it
type strip struct {
	sides      [2][]part       // the pieces at its left, and at its right
	shows      [2][]view.Piece // what those show, one beside another
	leading    bool            // whether the prefix led as that was put together
	marked     bool            // a piece shows while it does, for which the strip's end shows it else
	tab, shown part            // a tab's piece, and the shown one's
	belled     terminal.Cell   // a tab's style where its bell rang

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

// tells is what a tab tells of its session, whose texts are put together again as that changes
type tells struct {
	made, shown, blank, bell, copied bool
	title                            string
}

// newStrip is the strip as cfg has it, whose styles it gives v
func newStrip(cfg *config.Config, v *view.View) (st strip) {
	set, own, lit := &cfg.Strip, view.Bar, view.Lit
	if set.Style != config.Plain {
		own = set.Style
	}
	if set.Shown.Style != config.Plain {
		lit = view.Over(set.Shown.Style, own)
	}
	v.Bar, v.Lit, v.Center = &own, &lit, set.Center
	st.tab, st.shown = part{Piece: &set.Tab, style: view.Over(set.Tab.Style, own)}, part{Piece: &set.Shown, style: lit}
	if st.belled = view.Over(set.Bell, st.tab.style); len(set.Shown.Text) == 0 {
		set.Shown.Text = set.Tab.Text
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	values := config.Values{config.NameHost: host, config.NamePrefix: cfg.Prefix.String()}
	for i, side := range [...][]config.Piece{set.Left, set.Right} {
		for j := range side {
			p := part{Piece: &side[j], style: view.Over(side[j].Style, own), key: fmt.Sprintf("strip.%s[%d]", [...]string{"left", "right"}[i], j)}
			if !p.isTimed() {
				p.shows = []view.Piece{{Text: p.Text.Fill(&values), Style: p.style}}
			}
			st.sides[i], st.marked = append(st.sides[i], p), st.marked || p.Waits
		}
	}
	st.lay(false)
	st.due, st.prints, st.execute = time.NewTimer(time.Hour), make(chan printed, len(set.Left)+len(set.Right)), execute
	st.due.Stop()
	return st
}

// lay puts what each side shows together, a piece that waits for the prefix blank but while
// that leads a command
func (st *strip) lay(leading bool) {
	st.leading = leading
	for i, side := range st.sides {
		st.shows[i] = nil // the frame before has the last
		for _, p := range side {
			for _, piece := range p.shows {
				piece.Blank = p.Waits && !leading
				st.shows[i] = append(st.shows[i], piece)
			}
		}
	}
}

// tabs is the sessions' tabs as a frame has them, the last one's where none tells anything else
func (c *client) tabs() []view.Tab {
	tabs, same := c.frame.Tabs, len(c.frame.Tabs) == len(c.sessions)
	for i, s := range c.sessions {
		p, t, shown, copied := &c.strip.tab, &s.tells, i == c.current, s.id == c.setBy[0] || s.id == c.setBy[1]
		if shown {
			p = &c.strip.shown
		}
		blank := p.Waits && !c.leading
		if t.made && t.shown == shown && t.blank == blank && t.bell == s.bell && t.copied == copied && t.title == s.title {
			continue
		}
		*t, same = tells{true, shown, blank, s.bell, copied, s.title}, false
		s.tab = c.strip.told(s.id, p, t)
	}
	if same {
		return tabs
	}
	tabs = make([]view.Tab, 0, len(c.sessions))
	for _, s := range c.sessions {
		tabs = append(tabs, s.tab)
	}
	return tabs
}

// told is the tab of session id that tells t, by the piece p
func (st *strip) told(id uint32, p *part, t *tells) view.Tab {
	style, marks := p.style, ""
	if t.bell {
		style, marks = st.belled, "!"
	}
	if t.copied {
		marks += "+"
	}
	values := config.Values{config.NameNumber: strconv.FormatUint(uint64(id), 10), config.NameMarks: marks}
	short := p.Text.Fill(&values)
	values[config.NameTitle] = view.Cut(t.title, titleCells)
	values[config.NameProgram] = values[config.NameTitle] // until the server tells of that
	return view.Tab{Piece: view.Piece{Text: p.Text.Fill(&values), Style: style, Blank: t.blank}, Short: short}
}
