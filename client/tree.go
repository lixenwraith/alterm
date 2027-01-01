package client

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// record is what a client knows of a pane beside the tree, whether it shows that or not
type record struct {
	joins int    // the Attaches of it not answered yet
	used  uint64 // when it had the focus last, by the client's count

	// The selections its program sets: how many as was told last and as they were last asked for,
	// those not answered yet, and the count each was put at as it was taken; and whether none told
	// of is new yet, as the client has just started
	count, copies uint32
	asks          int
	looks         int // the Looks of it not answered yet
	copied        [core.Selections]uint32
	old           bool
}

// ask is a change of the tree asked for and not answered yet, by the client's number for it
type ask struct {
	n     uint32
	size  size                       // of the session it starts, none where it starts none
	id    uint32                     // that session, once that is joined
	leads string                     // what the strip says ahead of why it was refused
	then  func(c *client, id uint32) // what follows once the tree has that
}

// entry is the one of all that is id's, nil for none
func entry[T any](all []T, id uint32, of func(*T) uint32) *T {
	for i := range all {
		if of(&all[i]) == id {
			return &all[i]
		}
	}
	return nil
}

func (c *client) groupOf(id uint32) *wire.Group {
	return entry(c.tree.Groups, id, func(g *wire.Group) uint32 { return g.ID })
}

func (c *client) tabOf(id uint32) *wire.Tab {
	return entry(c.tree.Tabs, id, func(t *wire.Tab) uint32 { return t.ID })
}

func (c *client) paneOf(id uint32) *wire.Pane {
	return entry(c.tree.Panes, id, func(p *wire.Pane) uint32 { return p.ID })
}

// placeOf is the group and the tab of t that have pane id, nil where none do
func placeOf(t *wire.Tree, id uint32) (*wire.Group, *wire.Tab) {
	for i := range t.Tabs {
		if tab := &t.Tabs[i]; slices.ContainsFunc(tab.Parts, func(p wire.Part) bool { return p.Of == 0 && p.ID == id }) {
			for j := range t.Groups {
				if slices.Contains(t.Groups[j].Tabs, tab.ID) {
					return &t.Groups[j], tab
				}
			}
		}
	}
	return nil, nil
}

// sound reports whether each group of a tree has a tab and shows one of its own, and there is each
// group, tab and pane that is named, once
func sound(t *wire.Tree) bool {
	once := map[[2]uint32]bool{}
	is := func(kind, id uint32) bool {
		at := [2]uint32{kind, id}
		if id == 0 || once[at] {
			return false
		}
		once[at] = true
		return true
	}
	tabs, panes := 0, 0
	for _, g := range t.Groups {
		if tabs += len(g.Tabs); !is(0, g.ID) || !slices.Contains(g.Tabs, g.Shown) {
			return false
		}
		for _, id := range g.Tabs {
			if !is(1, id) {
				return false
			}
		}
	}
	for _, tab := range t.Tabs {
		for _, p := range tab.Parts {
			if p.Of == 0 {
				if panes++; !is(2, p.ID) {
					return false
				}
			}
		}
	}
	return len(t.Order) == len(t.Groups) && len(t.Tabs) == tabs && len(t.Panes) == panes
}

// keep takes what the tree is by now, and lets go of what is known of panes that are gone
func (c *client) keep(t *wire.Tree) error {
	for i := range t.Panes { // one whose program ended with a selection set is told of here alone
		of := &t.Panes[i]
		if c.counted(of.ID, of.Copies); c.wantsLast() && c.isPast(of.ID, &of.Command) {
			of.Command = c.paneOf(of.ID).Command
		}
	}
	if t.Apply(&c.tree); !sound(&c.tree) {
		return fmt.Errorf("the server sent what no alterm server sends: %w", wire.ErrPayload)
	}
	c.begun, c.untold = true, true
	c.sessions = slices.DeleteFunc(c.sessions, func(s *session) bool { return !s.attached && !s.shown && c.paneOf(s.id) == nil })
	if t := c.typing; t != nil && t.of != nil && c.find(t.of.id) != t.of {
		c.typing = nil
	}
	for id, r := range c.records {
		if r.asks == 0 && r.count == r.copies && c.paneOf(id) == nil && c.find(id) == nil {
			delete(c.records, id)
		}
	}
	return nil
}

// treed takes a change of the tree, and with it what the client asked for that is done: then it
// shows what the tree has it show, and does what was typed meanwhile
func (c *client) treed(m wire.Message) error {
	t := m.(*wire.Tree)
	if err := c.keep(t); err != nil {
		return err
	}
	c.sharesLines()
	for len(c.asks) > 0 && c.asks[0].n <= t.N {
		a := c.asks[0]
		if c.asks = c.asks[1:]; a.then != nil {
			a.then(c, a.id)
		}
	}
	if c.list != nil {
		c.relist()
	}
	c.heed()
	c.owed = c.retab() || c.owed || c.typing != nil // for what fits it
	c.label()
	c.retold()
	c.catchUp()
	return nil
}

// change asks for a change of the tree, by a number of the client's: what is typed behind it waits
// until the server has done it, or refused
func (c *client) change(m *wire.Change) {
	c.untyped()
	c.numbers++
	m.N = c.numbers
	c.asks = append(c.asks, ask{n: m.N})
	c.put(m)
}

// start asks for a new session at p, running argv, the server's shell with none, and has then done
// once the tree has it. Its size is the one it is to have here. It starts where the pane beside it
// is, and in a tab of its own where alterm was started. A program is told the pane its key was pressed over.
func (c *client) start(argv []string, p wire.Place, leads string, then func(c *client, id uint32)) {
	c.untyped()
	c.numbers++
	tabs, dir, at := 1, c.dir, view.Rect{}
	if g := c.groupOf(p.To); p.Side == 0 && g != nil {
		tabs += len(g.Tabs)
	}
	if at = c.area(c.bare(tabs)); p.Side != 0 {
		dir, at = "", c.area(c.bared())
		if l, fits := lay(split(c.tab.Parts, p.To, p.Side == wire.SideBelow), at); fits && l.find(0) >= 0 {
			at = l.panes[l.find(0)].at
		}
	}
	over := uint32(0)
	if argv != nil && c.focus != nil {
		over = c.focus.id
	}
	c.asks = append(c.asks, ask{n: c.numbers, size: size{at.W, at.H}, leads: leads, then: then})
	c.put(&wire.Attach{Cols: at.W, Rows: at.H, Dir: dir, Argv: argv, N: c.numbers, Place: p, Over: over})
}

// refused says why the server refused what the client asked, or with no pane shown, as the start
// was refused, ends the client with it. What has no number it refuses only of a session that ended
// meanwhile, and the tree says so.
func (c *client) refused(m wire.Message) error {
	e := m.(*wire.Error)
	i := slices.IndexFunc(c.asks, func(a ask) bool { return a.n == e.N })
	if e.N == 0 || i < 0 {
		return nil
	}
	a := c.asks[i]
	c.asks = slices.Delete(c.asks, i, i+1)
	if c.focus == nil {
		return errors.New(a.leads + e.Text)
	}
	c.message, c.owed = a.leads+e.Text, true
	c.heed()
	c.catchUp()
	return nil
}

// attached takes the answer to an Attach: of a session that was started, which the tree has next,
// or of one there was, whose first update is to come
func (c *client) attached(m wire.Message) error {
	id := m.(*wire.Attached).Session
	c.looking.Close() // the server lists it there by now
	if r := c.records[id]; r != nil && r.joins > 0 {
		r.joins--
		return nil
	}
	if i := slices.IndexFunc(c.asks, func(a ask) bool { return a.size != size{} && a.id == 0 }); i >= 0 && c.find(id) == nil {
		s := c.session(id)
		s.attached, s.joined, s.told, c.asks[i].id = true, time.Now(), c.asks[i].size, id
	}
	return nil
}

// session is what the client has of pane id, made where it has nothing
func (c *client) session(id uint32) *session {
	s := c.find(id)
	if s == nil {
		s = &session{id: id, of: c.record(id)}
		s.pane.Screen = &s.screen
		c.sessions = append(c.sessions, s)
	}
	return s
}

func (c *client) record(id uint32) *record {
	r := c.records[id]
	if r == nil {
		r = &record{old: !c.begun}
		c.records[id] = r
	}
	return r
}

// heed has the client show its group as the tree has that, once all that it asked for is done or
// refused: with the group gone, the one it showed before, or else the one that takes its place, and
// with the last, or its own where there are no groups, it ends.
func (c *client) heed() {
	if len(c.asks) > 0 || !c.begun {
		return
	}
	g := c.groupOf(c.group)
	if g == nil {
		if len(c.tree.Groups) == 0 || c.cfg.Off&config.FeatureGroups != 0 { // the others are other clients'
			c.done = true
			return
		}
		if g = c.groupOf(c.before); g == nil {
			g = &c.tree.Groups[min(c.order, len(c.tree.Groups)-1)]
		}
		c.group, c.before = g.ID, 0
		c.lead(g)
	}
	c.order = slices.Index(c.tree.Order, g.ID)
	c.tab, c.tabs, c.untold = *c.tabOf(g.Shown), len(g.Tabs), true
	c.recounts()
	if synced := c.paneOf(c.tab.Focus).Synced; synced != c.synced {
		c.synced, c.frame.Synced, c.owed = synced, synced, true
	}
	c.arrange()
	for _, r := range c.records {
		r.old = r.old && r.joins > 0
	}
}

// lead has the panes of the tab that g shows take this client's sizes, which are those of who
// typed there last or changed the tab: to show it is a change, though it is shown
func (c *client) lead(g *wire.Group) { c.put(&wire.Change{Do: wire.TabShow, ID: g.Shown}) }

// showGroup has the client show another group, which no other client is told of
func (c *client) showGroup(id uint32) {
	if g := c.groupOf(id); g != nil && id != c.group {
		c.untyped()
		c.before, c.group = c.group, id
		c.lead(g)
		c.heed()
	}
}

// goTo shows a group, of that a tab, and has the pane there have the focus, 0 for the ones that are
func (c *client) goTo(group, tab, pane uint32) {
	if tab == 0 {
		c.showGroup(group)
		return
	}
	if pane != 0 {
		c.change(&wire.Change{Do: wire.PaneFocus, ID: pane})
	}
	if c.change(&wire.Change{Do: wire.TabShow, ID: tab}); group != c.group {
		c.before, c.group = c.group, group
	}
}

// area is the panes' cells in the frame: all but a row of the strip's, where that is not bare
func (c *client) area(bare bool) view.Rect {
	at := view.Rect{W: max(c.view.W, 1), H: c.view.H}
	if !bare {
		if at.H--; c.cfg.Strip.Top {
			at.Y = 1
		}
	}
	at.H = max(at.H, 1)
	return at
}

// arrange lays the tab shown in the frame and has the client be attached to the panes that are shown
// and to no other, each told its size here where that is not what it was told last. A pane that
// fills its tab is shown alone, and so is the one with the focus where there is no cell for each.
func (c *client) arrange() {
	if len(c.tab.Parts) == 0 {
		return
	}
	at := c.area(c.bared())
	l, fits := lay(c.tab.Parts, at)
	if c.tab.Fill || !fits {
		l = layout{panes: []placed{{c.tab.Focus, at}}}
	}
	c.alone = len(c.tab.Parts) > 1 && len(l.panes) == 1
	was, focus, same := c.focus, (*session)(nil), len(l.panes) == len(c.panes)
	for _, s := range c.panes {
		s.shown = false
	}
	panes := make([]*session, 0, len(l.panes))
	for i, p := range l.panes {
		s := c.session(p.id)
		if same = same && s == c.panes[i] && s.pane.Place == p.at; p.id == c.tab.Focus {
			focus = s
		}
		s.shown, s.pane.Place = true, p.at
		panes = append(panes, s)
	}
	if was != focus {
		c.leavesLine(was)
	}
	if was != nil && was != focus && c.focused && was.attached && c.paneOf(was.id) != nil { // as a terminal tells its program
		c.put(&wire.Input{Session: was.id, Event: terminal.Event{Type: terminal.EventFocus}})
	}
	c.panes, c.focus, c.edges, c.frame.Borders = panes, focus, l.edges, l.borders
	c.sessions = slices.DeleteFunc(c.sessions, func(s *session) bool { return !s.shown && !c.hidden(s) })
	for _, s := range panes {
		c.meet(s)
	}
	if was != focus {
		c.uses++
		focus.of.used = c.uses
		if c.focused {
			c.put(&wire.Input{Session: focus.id, Event: terminal.Event{Type: terminal.EventFocus, Focused: true}})
			c.regains(focus)
		}
	}
	if !same || was != focus {
		c.frame.Panes, c.renames, c.owed = make([]*view.Pane, 0, len(panes)), true, true
		for i, s := range panes {
			if c.frame.Panes = append(c.frame.Panes, &s.pane); s == focus {
				c.frame.Focus = i
			}
		}
		if was != focus { // the strip may be over a row of one alone, and no update says so
			for _, s := range panes {
				c.reheight(s)
			}
		}
	}
	c.follow()
	c.label()
	c.ground()
}

// label has the frame say on the line of the pane with the focus what the settings have there
func (c *client) label() {
	says := ""
	if of := c.paneOf(c.tab.Focus); of != nil && len(c.panes) > 1 {
		for _, what := range c.cfg.Panes.Label {
			switch what {
			case config.LabelProgram:
				says += " " + of.Program
			case config.LabelDir:
				says += " " + dirOf(of)
			}
		}
	}
	if says != "" {
		says += " "
	}
	if says != c.frame.Label {
		c.frame.Label, c.owed = says, true
	}
}

// dirOf is where a pane's program is, as a line shows it: one in the user's own directory from ~ on, and
// one on another machine behind that one's name
func dirOf(p *wire.Pane) string {
	dir := shownPath(p.Dir)
	if p.Host != "" {
		return shownPath(p.Host) + ":" + dir
	}
	home, _ := os.UserHomeDir()
	if in, ok := strings.CutPrefix(dir, home); ok && home != "" && (in == "" || in[0] == '/') {
		return "~" + in
	}
	return dir
}

// shownPath is a path as a line shows it: it may hold what a terminal would act on
func shownPath(path string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) {
			return '?'
		}
		return r
	}, path)
}

// meet has the client be attached to a pane that is shown, at the size it has here
func (c *client) meet(s *session) {
	is := size{s.pane.Place.W, s.pane.Place.H}
	if is == s.told && s.attached {
		return
	}
	if s.told, s.asked = is, false; s.attached { // its view shows other lines
		c.put(&wire.Resize{Session: s.id, Cols: is[0], Rows: is[1]})
		return
	}
	s.attached, s.applied, s.joined, s.ink = true, false, time.Now(), 0 // which the first update says
	s.of.joins++
	c.put(&wire.Attach{Session: s.id, Cols: is[0], Rows: is[1]})
}

// hidden has the client leave a pane that is shown no more, and reports whether it keeps what it has
// of that: a view of its own, scrolled back, in the mode that selects or with cells selected, or
// one whose program ended, for what is yet to come of it
func (c *client) hidden(s *session) (kept bool) {
	if c.look != nil && c.look.of == s {
		c.look = nil
	}
	c.unlift(s)
	if c.held == s { // and what a button does there ends
		if c.grab, c.held = grabLost, nil; s.sel != nil && s.sel.drag {
			c.made(s)
		}
	}
	if c.unsearch(s); c.paneOf(s.id) == nil {
		if c.typing != nil && c.typing.of == s {
			c.typing = nil
		}
		return s.attached && s.of.joins == 0 // else the server, which tells of that first, refuses it
	}
	if s.attached {
		if s.mode != nil {
			s.mode.goes, s.mode.then = nil, nil
		}
		s.attached, s.owes, s.asking, s.coloring, s.naming, s.told = false, false, false, false, false, size{}
		s.fails, s.pane.Failed, s.there, s.finds, s.line, s.pane.Edited = nil, nil, nil, nil, nil, nil
		c.put(&wire.Detach{Session: s.id})
	}
	return s.mode != nil || s.screen.Back > 0 || s.sel != nil
}

// exited lets go of a session whose program ended
func (c *client) exited(m wire.Message) error {
	if s := c.find(m.(*wire.Exited).Session); s != nil {
		if s.attached = false; !s.shown { // else the tree says so, which waits for what was asked
			c.sessions = slices.DeleteFunc(c.sessions, func(of *session) bool { return of == s })
		}
	}
	return nil
}

// step shows the tab d places on, round the strip's ends
func (c *client) step(d int) { c.showTab(c.around(d)) }

// around is the tab of the group shown that is d places on from its own, round the strip's ends
func (c *client) around(d int) uint32 {
	g := c.groupOf(c.group)
	return g.Tabs[(slices.Index(g.Tabs, g.Shown)+d+len(g.Tabs))%len(g.Tabs)]
}

func (c *client) showTab(id uint32) {
	if id != c.tab.ID && id != 0 {
		c.change(&wire.Change{Do: wire.TabShow, ID: id})
	}
}

// tab is the command that shows the nth tab on the strip, where there is one
func tab(n int) func(*client, *session) {
	return func(c *client, _ *session) {
		if g := c.groupOf(c.group); n <= len(g.Tabs) {
			c.showTab(g.Tabs[n-1])
		}
	}
}

// send is the command that sends the pane to the nth tab, which stays hidden
func send(n int) func(*client, *session) {
	return func(c *client, s *session) {
		if g := c.groupOf(c.group); n <= len(g.Tabs) && g.Tabs[n-1] != c.tab.ID {
			c.sendTo(s, g.Tabs[n-1])
			if len(c.tab.Parts) > 1 { // else its tab goes with it
				c.change(&wire.Change{Do: wire.TabShow, ID: c.tab.ID})
			}
		}
	}
}

// sendTo sends s's pane to another tab, below the one with the focus there. The server shows it.
func (c *client) sendTo(s *session, tab uint32) {
	if tab != c.tab.ID {
		c.change(&wire.Change{Do: wire.PaneSend, ID: s.id, Place: wire.Place{Side: wire.SideBelow, To: c.tabOf(tab).Focus}})
	}
}

// sendNew sends s's pane to a tab of its own, the last on the strip, where it is not alone in one
func (c *client) sendNew(s *session) {
	if len(c.tab.Parts) > 1 {
		c.change(&wire.Change{Do: wire.PaneSend, ID: s.id, Place: wire.Place{To: c.group}})
	}
}

// moveTab moves the tab d places on along the strip, round its ends
func (c *client) moveTab(d int) {
	if g := c.groupOf(c.group); len(g.Tabs) > 1 {
		at := (slices.Index(g.Tabs, c.tab.ID)+d+len(g.Tabs))%len(g.Tabs) + 1
		c.change(&wire.Change{Do: wire.TabMove, ID: c.tab.ID, Place: wire.Place{To: c.group, At: at}})
	}
}

// splits is the command that starts a session on a side of the pane
func splits(side uint8) func(*client, *session) {
	return func(c *client, s *session) { c.start(nil, wire.Place{Side: side, To: s.id}, "", nil) }
}

// aside is the pane on a side of s's, 0 for none: of several the one that had the focus last, or else
// the first
func (c *client) aside(s *session, side int) (to uint32) {
	l, used := whole(c.tab.Parts, c.area(c.bared())), uint64(0)
	for _, id := range l.beside(s.id, side) {
		if r := c.record(id); to == 0 || r.used > used {
			to, used = id, r.used
		}
	}
	return to
}

// focuses is the command that gives the focus to the pane on a side
func focuses(side int) func(*client, *session) {
	return func(c *client, s *session) {
		if to := c.aside(s, side); to != 0 {
			c.change(&wire.Change{Do: wire.PaneFocus, ID: to})
		}
	}
}

// swaps is the command that has the pane change places with that one, where both are shown. The focus goes along.
func swaps(side int) func(*client, *session) {
	return func(c *client, s *session) {
		if to := c.aside(s, side); to != 0 && len(c.panes) > 1 {
			c.change(&wire.Change{Do: wire.PaneSwap, ID: s.id, Place: wire.Place{To: to}})
		}
	}
}

// lays is the command that has the tab's panes lie by a layout, that pane first where one is
func lays(layout int) func(*client, *session) {
	return func(c *client, s *session) {
		if len(c.tab.Parts) > 1 {
			c.change(&wire.Change{Do: wire.TabLay, ID: c.tab.ID, Place: wire.Place{At: layout, To: s.id}})
		}
	}
}

// syncTab has what is typed in one of the tab's panes typed in each, or no more, and says which, as a key pressed by
// mistake does that too
func (c *client) syncTab(*session) {
	m, says := &wire.Change{Do: wire.TabSync, ID: c.tab.ID}, "typing goes to one pane again"
	if len(c.tab.Parts) < 2 {
		return
	}
	if !c.synced {
		n := 0
		for _, p := range c.tab.Parts {
			n += max(1-int(p.Of), 0)
		}
		if m.At, says = 1, "typing goes to both panes"; n > 2 {
			says = fmt.Sprintf("typing goes to all %d panes", n)
		}
		if by := c.keyOf(config.CommandSync); by != [2]string{} {
			says += fmt.Sprintf(": %s%s ends that", by[0], by[1])
		}
	}
	c.change(m)
	c.message, c.owed = says, true
}

// borders is the command that moves the pane's border a step to a side, where the borders show
func borders(side int) func(*client, *session) {
	return func(c *client, s *session) {
		if len(c.panes) > 1 {
			if of, shares := moved(c.tab.Parts, c.area(c.bared()), s.id, side, c.cfg.Panes.Step); shares != nil {
				c.change(&wire.Change{Do: wire.SplitShare, ID: of, Shares: shares})
			}
		}
	}
}

// fillTab has the pane fill its tab, or no more
func (c *client) fillTab(s *session) {
	if m := (&wire.Change{Do: wire.PaneFill, ID: s.id}); len(c.tab.Parts) > 1 {
		if !c.tab.Fill {
			m.At = 1
		}
		c.change(m)
	}
}

func (c *client) rotate(*session) {
	if len(c.tab.Parts) > 1 {
		c.change(&wire.Change{Do: wire.TabRotate, ID: c.tab.ID, Place: wire.Place{At: 1}}) // back, each to the place before
	}
}

// stepGroup shows the group d places on, round the last; where there is one alone the strip says what makes another
func (c *client) stepGroup(d int) {
	n := len(c.tree.Order)
	if n == 1 {
		how := "alterm new -group name"
		if behind, alone := c.cfg.Keys[config.AfterPrefix][config.CommandGroupNew], c.cfg.Keys[config.Alone][config.CommandGroupNew]; len(behind) > 0 {
			how = strings.TrimSpace(c.prefix + " " + typedAs(behind[0]))
		} else if len(alone) > 0 && c.chorded {
			how = typedAs(alone[0])
		}
		c.message, c.owed = fmt.Sprintf("%s is the only group: %s makes another", c.groupOf(c.group).Name, how), true
		return
	}
	c.showGroup(c.tree.Order[(slices.Index(c.tree.Order, c.group)+d+n)%n])
}

// typedAs is a key as the strip names it: a capital as that, and any other as the settings spell it
func typedAs(k config.Chord) string {
	if k.Key == terminal.KeyRune && k.Mods == terminal.ModShift {
		return string(unicode.ToUpper(k.Rune))
	}
	return k.String()
}

// nameTab types a name for the tab, none for its program's again
func (c *client) nameTab(*session) {
	id := c.tab.ID
	c.asksFor("tab's name", func(c *client, name string) {
		c.change(&wire.Change{Do: wire.TabName, ID: id, Place: wire.Place{Name: name}})
	})
}

func (c *client) nameGroup(*session) {
	id := c.group
	c.asksFor("group's name", func(c *client, name string) {
		if name != "" {
			c.change(&wire.Change{Do: wire.GroupName, ID: id, Place: wire.Place{Name: name}})
		}
	})
}

// sendToGroup types the name of a group and sends the pane to a tab of its own there, and moveToGroup the tab: the
// server makes the group where there is none, and this client shows the one it did. In the group it is in already the
// pane goes to a tab of its own, and the tab nowhere.
func (c *client) sendToGroup(s *session) {
	id := s.id
	c.asksFor("send pane to group", func(c *client, name string) {
		if g, tab := placeOf(&c.tree, id); name != "" && (g == nil || g.Name != name || len(tab.Parts) > 1) {
			c.change(&wire.Change{Do: wire.PaneSend, ID: id, Place: wire.Place{Name: name}})
		}
	})
}

func (c *client) moveToGroup(*session) {
	id, from := c.tab.ID, c.group
	c.asksFor("move tab to group", func(c *client, name string) {
		if g := c.groupOf(from); name != "" && (g == nil || g.Name != name) {
			c.change(&wire.Change{Do: wire.TabMove, ID: id, Place: wire.Place{Name: name}})
		}
	})
}

// newGroup types the name of a new group, and shows it with a session started there, or the one
// there is of that name
func (c *client) newGroup(*session) {
	c.asksFor("new group", func(c *client, name string) {
		if i := slices.IndexFunc(c.tree.Groups, func(g wire.Group) bool { return g.Name == name }); i >= 0 {
			c.showGroup(c.tree.Groups[i].ID)
		} else if name != "" {
			c.start(nil, wire.Place{Name: name}, "", (*client).showStarted)
		}
	})
}

// findGroup types a part of a group's name, the first that has it shown beside, and shows that group
func (c *client) findGroup(*session) {
	c.asksFor("find group", func(c *client, text string) {
		if g := c.fitting(text); g != nil {
			c.showGroup(g.ID)
		} else if text != "" {
			c.message = "no group " + text
		}
	})
	c.typing.fits = func(c *client, text string) string {
		if g := c.fitting(text); g != nil {
			return g.Name
		}
		return ""
	}
}

// fitting is the group that has a text in its name, nil where none or there is no text: one that is
// named so, else one whose name begins with it, else any, and of several the next after the one shown,
// round to that. A text with no capital is had in either case.
func (c *client) fitting(text string) (g *wire.Group) {
	n, fits := len(c.tree.Groups), 0
	at, lower := slices.Index(c.tree.Order, c.group)+1, text == strings.ToLower(text)
	for i := range n {
		of := &c.tree.Groups[(at+i)%n]
		name, how := of.Name, 0
		if lower {
			name = strings.ToLower(name)
		}
		switch {
		case text == "":
		case name == text:
			how = 3
		case strings.HasPrefix(name, text):
			how = 2
		case strings.Contains(name, text):
			how = 1
		}
		if how > fits {
			g, fits = of, how
		}
	}
	return g
}

// showStarted has the group shown be that of the session id, just started
func (c *client) showStarted(id uint32) {
	if g, _ := placeOf(&c.tree, id); g != nil && g.ID != c.group {
		c.before, c.group = c.group, g.ID
	}
}

// yes is what is typed for what ends every program of a tab or a group
const yes = "y"

// closeTab ends every program in the tab, and endGroup in the group, once that is typed
func (c *client) closeTab(*session) {
	id, g := c.tab.ID, c.groupOf(c.group)
	c.asksFor(fmt.Sprintf("close tab %d, %s for yes", slices.Index(g.Tabs, id)+1, yes), func(c *client, text string) {
		if text == yes {
			c.change(&wire.Change{Do: wire.TabClose, ID: id})
		}
	})
}

func (c *client) endGroup(*session) {
	id, name := c.group, c.groupOf(c.group).Name
	c.asksFor(fmt.Sprintf("end group %s, %s for yes", name, yes), func(c *client, text string) {
		if text == yes {
			c.change(&wire.Change{Do: wire.GroupEnd, ID: id})
		}
	})
}

// launch runs one of the settings' programs over s's pane: with no terminal, as often as its key is
// pressed, which having no session of its own is told that one's number for both, or in a tab of the
// group's, which has its name and is shown where it is there
func (c *client) launch(p *config.Program, s *session) {
	if p.By != nil {
		c.calls(p.By, s, false)
		return
	}
	if !p.Tab {
		over := strconv.FormatUint(uint64(s.id), 10)
		c.spawn(p.Run, ofProgram(p.Name), "ALTERM_SESSION="+over, "ALTERM_OVER="+over)
		return
	}
	for _, id := range c.groupOf(c.group).Tabs {
		if c.tabOf(id).Name == p.Name {
			c.showTab(id)
			return
		}
	}
	c.start(p.Run, wire.Place{To: c.group}, ofProgram(p.Name), func(c *client, id uint32) {
		if _, tab := placeOf(&c.tree, id); tab != nil { // it has not ended since
			c.change(&wire.Change{Do: wire.TabName, ID: tab.ID, Place: wire.Place{Name: p.Name}})
		}
	})
}

// target is a line of the list: a group, or of that a tab, or of that a pane
type target struct{ group, tab, pane uint32 }

// listing is the groups, their tabs and their panes listed for the user to choose one, or the copies kept, the keys or a menu
type listing struct {
	to    []target
	texts []string // nil for the tree's
	sheet *sheet   // nil for any but the keys'
	menu  *menu    // nil for any but one
	asks  *change  // the one that a key is pressed for, nil for any but that
	first bool     // it says how alterm is controlled, over the first start
	view  view.List
}

// listed lists the tree, the pane with the focus chosen
func (c *client) listed(*session) {
	c.list, c.owed = &listing{}, true
	c.relist()
	if i := slices.Index(c.list.to, target{c.group, c.tab.ID, c.tab.Focus}); i >= 0 {
		c.list.view.Selected = i
	}
}

// listKey is the first key that a command has over a list, none where it has none
func (c *client) listKey(cmd config.Command) (k config.Chord) {
	if keys := c.cfg.Keys[config.OverList][cmd]; len(keys) > 0 {
		k = keys[0]
	}
	return k
}

// does is what a key does, as a hint has it
type does struct {
	key  config.Chord
	says string
}

// hint is what the foot of a list says of its keys, but those that nothing is bound to
func hint(keys ...does) string {
	var says []string
	for _, k := range keys {
		if k.key != (config.Chord{}) {
			says = append(says, named(k.key)+": "+k.says)
		}
	}
	return strings.Join(says, ", ")
}

// named is a key as a sentence has it: Enter, F1, Esc, and one that types as it is
func named(k config.Chord) string {
	switch by := k.String(); {
	case k == config.Chord{Key: terminal.KeyEscape}:
		return "Esc"
	case !k.Types() && by != "":
		return strings.ToUpper(by[:1]) + by[1:]
	default:
		return by
	}
}

// relist has a list of the tree be of that as it is by now, the same line of it chosen
func (c *client) relist() {
	l, was := c.list, target{}
	if l.menu != nil && l.menu.of.pane != 0 && c.paneOf(l.menu.of.pane) == nil {
		c.list, c.owed = nil, true
		return
	}
	if l.texts != nil || l.sheet != nil || l.menu != nil || l.first {
		return
	}
	if len(l.to) > 0 {
		was = l.to[l.view.Selected]
	}
	l.to, l.view.Rows, l.view.Title = nil, nil, "groups, tabs and panes"
	if groups, tabs := !c.isOff(config.FeatureGroups), !c.isOff(config.FeatureTabs); !groups && !tabs {
		l.view.Title = "panes"
	} else if !groups {
		l.view.Title = "tabs and panes"
	} else if !tabs {
		l.view.Title = "groups and panes"
	}
	l.view.Hint = hint(does{c.listKey(config.CommandListChoose), "select"}, does{c.listKey(config.CommandListLeave), "close"})
	c.rowsOf(func(to target, row view.Row) { l.to, l.view.Rows = append(l.to, to), append(l.view.Rows, row) })
	if i := slices.Index(l.to, was); i >= 0 {
		l.view.Selected = i
	}
	l.view.Selected, c.owed = max(min(l.view.Selected, len(l.to)-1), 0), true
}

// shells are the programs that a pane has most often, whose name tells it from no other
var shells = []string{"ash", "bash", "csh", "dash", "elvish", "fish", "ksh", "mksh", "nu", "sh", "tcsh", "zsh"}

// rowsOf has do take a row for each group, each tab and each pane, in their order: of a pane its session's number, where
// its program is and which that is, a shell's muted as most are one, and the title that another set; and at the end what
// tells it from the others
func (c *client) rowsOf(do func(to target, row view.Row)) {
	tabs, panes := c.tree.Tabs, c.tree.Panes // as lines has them
	digits := 1
	for i := range panes {
		digits = max(digits, len(strconv.Itoa(int(panes[i].ID))))
	}
	each := do // of what is on, and with no groups of this client's alone
	for _, g := range c.tree.Groups {
		n := 0
		do = func(to target, row view.Row) {
			up := 0
			for i, f := range [...]config.Features{config.FeatureGroups, config.FeatureTabs} {
				if off := c.isOff(f); off && (row.Depth == i || i == 0 && g.ID != c.group) {
					return
				} else if off && row.Depth > i {
					up++
				}
			}
			row.Depth -= up
			each(to, row)
		}
		for _, tab := range tabs[:len(g.Tabs)] {
			for _, part := range tab.Parts {
				n += min(1, max(1-int(part.Of), 0))
			}
		}
		do(target{group: g.ID}, view.Row{Cells: []view.Field{{Text: g.Name, As: view.RoleAccent}}, Ends: []view.Field{{Text: counted(len(g.Tabs), "tab") + ", " + counted(n, "pane"), As: view.RoleMuted}}})
		for i, tab := range tabs[:len(g.Tabs)] {
			row := view.Row{Depth: 1, Cells: []view.Field{{Text: fmt.Sprintf("tab %d", i+1), As: view.RoleKey}, {Text: tab.Name}}}
			if tab.ID == g.Shown {
				row.Ends = []view.Field{{Text: "shown", As: view.RoleGood}}
			}
			do(target{group: g.ID, tab: tab.ID}, row)
			for _, part := range tab.Parts {
				if part.Of > 0 {
					continue
				}
				p := &panes[0]
				panes = panes[1:]
				do(target{g.ID, tab.ID, p.ID}, c.rowOf(&tab, p, digits))
			}
		}
		tabs = tabs[len(g.Tabs):]
	}
}

func (c *client) rowOf(tab *wire.Tab, p *wire.Pane, digits int) view.Row {
	program, title := view.Field{Text: p.Program, As: view.RoleGood}, view.Field{Text: p.Title, As: view.RoleMuted}
	if slices.Contains(shells, p.Program) {
		program.As, title.Text = view.RoleMuted, "" // its own says where it is once more
	}
	row := view.Row{Depth: 2, Cells: []view.Field{{Text: fmt.Sprintf("%*d", digits, p.ID), As: view.RoleMuted}, {Text: dirOf(p), Path: true}, program, title}}
	pin, heard, failed, focus := view.Field{As: view.RoleKey}, view.Field{As: view.RoleAlert}, view.Field{As: view.RoleWrong}, view.Field{As: view.RoleMuted}
	if at := c.pinOf(p.ID); at > 0 {
		pin.Text = fmt.Sprintf("pin %d", at)
	}
	switch {
	case p.Rang:
		heard.Text = "bell"
	case p.Wrote:
		heard.Text = "unseen"
	}
	if p.Command.Status > 0 && p.Command.Mark != core.MarkOutput {
		failed.Text = fmt.Sprintf("exit %d", p.Command.Status)
	}
	switch {
	case tab.Focus == p.ID && tab.Fill:
		focus.Text = "fills"
	case tab.Focus == p.ID && len(tab.Parts) > 1:
		focus.Text = "focus"
	}
	row.Ends = []view.Field{pin, failed, heard, focus}
	return row
}

func counted(n int, of string) string {
	if n == 1 {
		return "1 " + of
	}
	return fmt.Sprintf("%d %ss", n, of)
}

// moves has the list's line d on from the one chosen be that, or the last there is that way
func (c *client) moves(l *listing, d int) {
	if l.menu != nil {
		l.menu.moves(&l.view, d)
		return
	}
	if l.view.Selected = max(min(l.view.Selected+d, l.view.Size()-1), 0); l.sheet != nil {
		l.sheet.tells(&l.view)
	}
}

// steps is a command that moves so by as many as by says
func steps(by func(l *listing) int) func(*client, *listing) {
	return func(c *client, l *listing) { c.moves(l, by(l)) }
}

// chosen shows what is chosen of the list, or pastes it
func (c *client) chosen(l *listing) {
	if c.list = nil; l.texts != nil {
		c.paste(terminal.Event{Type: terminal.EventPaste, Text: l.texts[l.view.Selected]})
	} else if len(l.to) > 0 {
		to := l.to[l.view.Selected]
		c.goTo(to.group, to.tab, to.pane)
	}
}

// lines has do take a line for each group of a tree, each tab and each pane, in their order: a group's
// its name, a tab's its place and its name, and a pane's its session's number, its program and where
// that is, what more says of it, and its title last
func lines(t *wire.Tree, do func(to target, line string), more func(p *wire.Pane) []string) {
	tabs, panes := t.Tabs, t.Panes // as a copy has them: each group's behind one another, and each tab's
	for _, g := range t.Groups {
		do(target{group: g.ID}, g.Name)
		for i, tab := range tabs[:len(g.Tabs)] {
			says := []string{strings.TrimRight(fmt.Sprintf("  %d %s", i+1, tab.Name), " ")}
			if tab.ID == g.Shown {
				says = append(says, "shown")
			}
			do(target{group: g.ID, tab: tab.ID}, strings.Join(says, ", "))
			for _, part := range tab.Parts {
				if part.Of > 0 {
					continue
				}
				p := &panes[0]
				panes = panes[1:]
				says := append([]string{fmt.Sprintf("    %d: %s in %s", p.ID, p.Program, shownPath(p.Dir))}, more(p)...)
				for _, mark := range [...]struct {
					is   bool
					says string
				}{{tab.Focus == p.ID && len(tab.Parts) > 1, "focused"}, {tab.Focus == p.ID && tab.Fill, "filling its tab"}, {p.Wrote, "output unseen"}, {p.Rang, "its bell rang"}} {
					if mark.is {
						says = append(says, mark.says)
					}
				}
				line := strings.Join(says, ", ")
				if p.Title != "" {
					line += ": " + p.Title
				}
				do(target{g.ID, tab.ID, p.ID}, line)
			}
		}
		tabs = tabs[len(g.Tabs):]
	}
}
