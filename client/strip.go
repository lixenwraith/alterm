package client

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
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
	told       bool          // a piece tells of the last command,
	lines      bool          // and one of the line that is edited, or shows by that
	line       config.When   // whose or in what mode that is, as they tell it
	counts     time.Time     // when one that runs has run for another time, as a text has that; zero for no such

	// Its commands and clocks: whether it has a row for them, when one is due next, what the
	// commands' runs come to, and what runs those
	on      bool
	due     *time.Timer
	prints  chan printed
	execute func(argv []string, r *run, tell func(line []byte, err error))
	ids     []uint32 // the tabs that the frame has
}

// part is a piece as the settings have it, its style over the strip's own, and what it shows
type part struct {
	*config.Piece
	style terminal.Cell
	shows []view.Piece
	tells bool // it is of the last command of the pane with the focus,
	lines bool // or of the line edited there

	// A command's or a clock's: when it is due next, and was last, by the machine's clock; and a
	// command's settings' key, its last run, and whether the strip said why it did not start
	due, was time.Time
	key      string
	run      *run
	said     bool

	text, look function // what a function gives of it
}

// isText reports whether p shows a text that nothing but the group's name changes
func (p *part) isText() bool { return !p.isTimed() && !p.tells && !p.lines }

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
	if len(set.Shown.Text) == 0 {
		set.Shown.Text = set.Tab.Text
	}
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	st.values = config.Values{config.NameHost: host, config.NamePrefix: cfg.Prefix.String(), config.NameGroup: st.values[config.NameGroup]}
	st.sides, st.marked, st.told, st.lines, st.line = [2][]part{}, false, false, false, config.Always
	for i, side := range [...][]config.Piece{set.Left, set.Right} {
		for j := range side {
			p := part{Piece: &side[j], style: view.Over(side[j].Style, own), key: fmt.Sprintf("strip.%s[%d]", [...]string{"left", "right"}[i], j), text: function{by: side[j].TextBy}, look: function{by: side[j].StyleBy}}
			p.lines = p.Text.Has(config.NameMode, config.NameKeys)
			p.tells = p.When.OfLast() || p.Began.Format != "" || p.Text.Has(config.NameStatus, config.NameTook)
			st.sides[i], st.marked = append(st.sides[i], p), st.marked || p.When == config.WhenPrefix
			st.told, st.lines = st.told || p.tells, st.lines || p.lines || p.When.OfLine()
		}
	}
	st.grouped(st.values[config.NameGroup])
}

// lay gives the frame what each side shows, a piece that waits for the prefix blank but while
// that leads a command, and none that is for a line edited in another mode
func (c *client) lay() {
	c.strip.leading = c.leading
	for i, shows := range [...]*[]view.Piece{&c.frame.Left, &c.frame.Right} {
		*shows = nil // the view has the last to compare
		named := false
		for _, p := range c.strip.sides[i] {
			if c.cfg.Off&config.FeatureGroups != 0 { // a group's name has no place, nor has what parts it from the next piece
				of := p.Text.Has(config.NameGroup, config.NameGroup)
				if parts := (of || named && p.When == config.Always && p.isText()) && !saysAny(p.Text.Fill(&c.strip.values)); parts {
					named = of
					continue
				}
				named = false
			}
			if p.When.OfLine() && p.When != c.strip.line {
				continue
			}
			for _, piece := range p.shows {
				piece.Blank = p.When == config.WhenPrefix && !c.leading
				*shows = append(*shows, piece)
			}
		}
	}
}

// saysAny reports whether a text says anything, and does not but part two others
func saysAny(text string) bool {
	return strings.ContainsFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) })
}

// grouped has the texts at the sides be of a group of this name
func (st *strip) grouped(name string) {
	st.values[config.NameGroup] = name
	for i := range st.sides {
		for j := range st.sides[i] {
			if p := &st.sides[i][j]; p.isText() {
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
	name, ids := g.Name, g.Tabs
	if c.cfg.Off&config.FeatureGroups != 0 {
		name = ""
	}
	if c.isOff(config.FeatureTabs) && !c.synced && (c.focus == nil || !c.focus.hidden()) { // the one there is, but as who types there is to know of it
		ids = nil
	}
	named := name != c.strip.values[config.NameGroup]
	if named {
		c.strip.grouped(name)
		c.retell(time.Now())
		c.lay()
	}
	tabs, f, was := make([]view.Tab, 0, len(ids)), &c.frame, c.frame.Current
	c.strip.ids = ids
	for i, id := range ids {
		tabs = append(tabs, c.tells(g, c.tabOf(id), i+1))
	}
	if f.Current = slices.Index(ids, g.Shown); slices.Equal(tabs, f.Tabs) {
		return named || f.Current != was
	}
	f.Tabs = tabs
	return true
}

// tells is the tab t of g, the one at a place, as the settings have it: its name, or its program's,
// the title of that and its marks. What its panes shown here did is seen. That it is synced, or that the pane with the
// focus shows nothing of what is typed, shows whatever its text is and whenever that does, as who types there is to know.
func (c *client) tells(g *wire.Group, t *wire.Tab, at int) view.Tab {
	p, name, title, style, marks, pins := &c.strip.tab, t.Name, "", c.strip.tab.style, "", ""
	rang, wrote, ended, failed, copied, synced, hidden := false, false, false, false, false, false, false
	for _, part := range t.Parts {
		if part.Of > 0 {
			continue
		}
		of, s := c.paneOf(part.ID), c.find(part.ID)
		if at := c.pinOf(part.ID); at > 0 {
			pins += "@" + strconv.Itoa(at)
		}
		synced = synced || of.Synced
		if s == nil || !s.shown {
			rang, wrote, ended, failed = rang || of.Rang, wrote || of.Wrote, ended || of.Ended, failed || of.Failed
		}
		copied = copied || c.setBy[0] == part.ID || c.setBy[1] == part.ID
		if part.ID == t.Focus {
			hidden = t.ID == g.Shown && s != nil && s.shown && s.hidden()
			if name = cmp.Or(name, of.Program); s != nil && s.titled {
				title = s.title
			} else {
				title = of.Title
			}
		}
	}
	set, ends, syncs := &c.cfg.Strip, "", ""
	if synced {
		syncs = set.Synced.Mark
	}
	if hidden {
		syncs += set.Hidden.Mark
	}
	if ended {
		ends = set.Ended.Mark
	}
	if failed {
		ends = cmp.Or(set.Failed.Mark, ends)
	}
	for _, m := range [...]struct {
		is   bool
		mark string
	}{{pins != "", pins}, {rang, "!"}, {wrote, "#"}, {ended, ends}, {t.ID == g.Before, "-"}, {t.Fill || t.ID == g.Shown && c.alone, "Z"}, {synced || hidden, syncs}, {copied, "+"}} {
		if m.is {
			marks += m.mark
		}
	}
	if t.ID == g.Shown {
		p, style = &c.strip.shown, c.strip.shown.style
	} else {
		for _, over := range [...]struct {
			is    bool
			style config.Style
		}{{rang || wrote, set.Unseen}, {ended, set.Ended.Style}, {failed, set.Failed.Style}, {rang, set.Bell}} {
			if over.is {
				style = view.Over(over.style, style)
			}
		}
	}
	if hidden {
		style = view.Over(set.Hidden.Style, style)
	}
	if synced {
		style = view.Over(set.Synced.Style, style)
	}
	values := config.Values{config.NameNumber: strconv.Itoa(at), config.NameMarks: marks}
	if p.Text.Has(config.NameMarks, config.NameMarks) { // else it stands behind the text
		syncs = ""
	}
	short := p.Text.Fill(&values) + syncs
	values[config.NameTitle], values[config.NameProgram] = view.Cut(title, titleCells), view.Cut(name, titleCells)
	return view.Tab{Piece: view.Piece{Text: p.Text.Fill(&values) + syncs, Style: style, Blank: p.When == config.WhenPrefix && !c.leading && !synced && !hidden}, Short: short}
}

// retell has the pieces that tell of the last command of the pane with the focus, or of the one its view
// stands at, tell of it as it is now, and reports whether any shows another text. How long one runs is
// counted while the strip has a row of its own.
func (c *client) retell(now time.Time) (another bool) {
	st, of := &c.strip, wire.Command{}
	if !st.told {
		return false
	}
	if c.focus != nil {
		if p := c.paneOf(c.focus.id); p != nil {
			of = p.Command
		}
		if h := c.focus.there; h != nil && !h.last {
			of = h.of
		}
	}
	began, when, status, took := time.Unix(0, of.Began), config.Always, "", ""
	st.counts = time.Time{}
	switch {
	case of.Mark == 0, of.Began == 0 && of.Status < 0: // none yet
	case of.Mark == core.MarkOutput:
		if when = config.WhenRuns; st.on {
			var next time.Duration
			took, next = runsFor(now.Sub(began))
			st.counts = began.Add(next)
		}
	default:
		if of.Began != 0 { // else one from before what the server knows of
			took = tookFor(time.Duration(of.Took))
		}
		if of.Status >= 0 {
			status = strconv.Itoa(of.Status)
		}
		switch {
		case of.Status > 0:
			when = config.WhenFailed
		case of.Status == 0:
			when = config.WhenPassed
		}
	}
	st.values[config.NameStatus], st.values[config.NameTook] = status, took
	for i := range st.sides {
		for j := range st.sides[i] {
			p := &st.sides[i][j]
			if !p.tells {
				continue
			}
			text := ""
			switch {
			case p.When.OfLast() && p.When != when:
			case p.Began.Format == "":
				text = p.Text.Fill(&st.values)
			case of.Began != 0:
				text = p.Began.At(began)
			}
			if was := p.shows; text == "" {
				p.shows = nil
				another = another || was != nil
			} else if len(was) == 0 || was[0].Text != text {
				p.shows, another = []view.Piece{{Text: text, Style: p.style}}, true
			}
		}
	}
	return another
}

// relines has the pieces that tell of the line edited in the pane with the focus tell of it as it is now
func (c *client) relines() {
	st := &c.strip
	when, keys := c.lineTold()
	if when == st.line && keys == st.values[config.NameKeys] {
		return
	}
	st.line, st.values[config.NameMode], st.values[config.NameKeys] = when, when.String(), keys
	if when == config.Always {
		st.values[config.NameMode] = ""
	}
	for i := range st.sides {
		for j := range st.sides[i] {
			if p := &st.sides[i][j]; p.lines && !p.When.OfLast() {
				if p.shows = nil; p.Text.Fill(&st.values) != "" {
					p.shows = []view.Piece{{Text: p.Text.Fill(&st.values), Style: p.style}}
				}
			}
		}
	}
	c.lay()
}

// retold follows what may be news of that command: the pieces tell it, and one that runs is counted
func (c *client) retold() {
	switch st := &c.strip; {
	case !st.told:
	case st.on:
		c.tick()
	case c.retell(time.Now()):
		c.lay()
		c.owed = true
	}
}

// tookFor is how long a command took as the strip has it: 340ms, 3.4s, 37s, 1m02s, 2h05m, 3d04h
func tookFor(d time.Duration) string {
	switch {
	case d < time.Second:
		return fmt.Sprintf("%dms", max(d, 0).Milliseconds())
	case d < 10*time.Second:
		return fmt.Sprintf("%d.%ds", d/time.Second, d%time.Second/(time.Second/10))
	}
	text, _ := runsFor(d)
	return text
}

// runsFor is how long one has run by now, its seconds whole, and after how long that is another
func runsFor(d time.Duration) (text string, next time.Duration) {
	d = max(d, 0)
	unit := time.Second
	switch s, m, h := d/time.Second, d/time.Minute, d/time.Hour; {
	case m == 0:
		text = fmt.Sprintf("%ds", s)
	case h == 0:
		text = fmt.Sprintf("%dm%02ds", m, s%60)
	case h < 24:
		text, unit = fmt.Sprintf("%dh%02dm", h, m%60), time.Minute
	default:
		text, unit = fmt.Sprintf("%dd%02dh", h/24, h%24), time.Hour
	}
	return text, (d/unit + 1) * unit
}

// looksUp takes of an update of s, a pane shown, what the tree has not told of its shell's last command,
// as that tells once a second at most: one that began runs from now on, until the tree says since when;
// and of one that ended it asks for the facts
func (c *client) looksUp(s *session, u *wire.Update) {
	p, st, was := c.paneOf(s.id), &u.State, &s.screen.State
	if _, anew := view.Since(was.Lines, st.Lines); anew != 0 || (st.Modes^was.Modes)&core.ModeAltScreen != 0 {
		if s.finds = nil; s.there != nil { // told of until another is found
			s.there.gone = true
		}
	}
	if p == nil || !s.shown {
		return
	}
	switch runs := p.Mark == core.MarkOutput; {
	case st.Mark != core.MarkOutput:
		if s.applied && endsOf(st) != endsOf(was) || !s.applied && runs {
			c.glances(s)
		}
	case !s.applied || st.Commands != was.Commands:
		told := runs && (!s.applied || p.Began > s.began) // of this one, by a tree that came ahead of the update
		if s.began = time.Now().UnixNano(); !told {
			p.Command = wire.Command{Mark: core.MarkOutput, Status: -1, Began: s.began}
		}
		if s == c.focus {
			c.retold()
		}
	}
}

// isPast reports whether what the server told of pane id's last command is from before the one that its
// updates say runs
func (c *client) isPast(id uint32, of *wire.Command) bool {
	s := c.find(id)
	return s != nil && c.paneOf(id) != nil && s.shown && s.applied && s.screen.State.Mark == core.MarkOutput && of.Mark != core.MarkOutput && of.Began+of.Took <= s.began
}

// facts takes what a pane's shell said of its last command, ahead of the tree
func (c *client) facts(m wire.Message) error {
	f := m.(*wire.Facts)
	if p := c.paneOf(f.ID); p != nil && !c.isPast(f.ID, &f.Command) {
		p.Command = f.Command
		c.retold()
	}
	if r := c.records[f.ID]; r != nil && r.looks > 0 {
		if r.looks--; c.find(f.ID) != nil {
			c.lookedAt(c.find(f.ID), f.NoEcho)
		}
	}
	return nil
}
