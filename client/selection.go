package client

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Desktop is what a window has beside its terminal, as window.Window has it. Nested, the terminal open gives has none.
type Desktop interface {
	Paste(sel terminal.Selection)                                // of what the system keeps, posted as the terminal's EventPaste
	AskSelection(sel terminal.Selection, most int) <-chan string // or for who asks: closed with none where it is not to be had
	Cell() float64                                               // the text's size, a line's height in dp
	SetCell(dp float64)                                          // whose grid comes as a resize
	Density() float64                                            // the display's pixels to a dp
	Fullscreen() bool                                            // as its manager says it is
	Maximized() bool                                             // and so, or goes back to that
	SetFullscreen(on bool)
	SetBackdrop(c color.RGB) // of its pixels past the last cell, which goes with the next frame
}

// The pointer alterm takes: how soon a press after another at its cell counts
// as a double or a triple, the lines a wheel's step scrolls, and how often a
// drag held at the view's edge scrolls on
const (
	pressWait  = 400 * time.Millisecond
	wheelLines = 3
	edgeEvery  = 50 * time.Millisecond
)

// Whose a button held is, as its press was: none is held; the program's; alterm's; a border's, or a tab's of
// the strip, which it moves; or no one's
const (
	grabNone = iota
	grabProgram
	grabAlterm
	grabBorder
	grabTab
	grabLost
)

// units are what a selection grows by after one, two and three presses
var units = [...]view.Unit{1: view.ByCell, 2: view.ByWord, 3: view.ByLine}

// selection is the cells selected on a session's lines: by the pointer, from a
// press's cell to its drag's, grown by the unit its presses ask, or by keys, from where one
// began it to the mode's cursor; or the match a search found
type selection struct {
	anchor, extent view.Spot
	by             view.Unit
	from           view.Selection // what by takes at anchor, as the lines there told while they were kept
	short          bool           // by goes on, at anchor or at extent, over lines not kept yet
	begins         bool           // and at anchor, which extent may leave only then
	reach          span           // which are asked for
	cells          view.Selection // what anchor, extent and by select
	at             [2]int         // the pointer's cell, which a scroll under a drag selects to
	some           bool           // cells are selected: a drag left the press's cell, or it took a word or a line
	found          bool           // it is a match, which no motion grows
	drag           bool           // the button that selects is held
	making         bool           // it is, or keys grow it
	taking         bool           // its text is being taken, a line after another as they are kept or come
	next           int64          // the line whose text is taken next
	taken          []byte         // the text taken so far
	clip           bool           // it is copied to the clipboard as well as the primary selection
	leaves         bool           // and the mode left then
	text           string         // the whole of what was taken
	said           string         // what is taken in the place of what these cells hold, "" for that
	stand          view.Selection // as long as they are these
	long           bool           // or it was longer than any terminal or window takes, and is not kept
	under          *unshown       // it is no selection of the user's, but how a command takes a text
}

// textMost bounds the text of a selection taken, past what a terminal is sent and an X
// server takes
var textMost = 16 << 20

// press is a left press of alterm's in a pane, from which the next there counts on
type press struct {
	of    uint32
	at    time.Time
	spot  view.Spot
	count int
}

// paneAt is the pane shown with the frame's cell x, y in it, nil where that is the strip's or a line's
func (c *client) paneAt(x, y int) *session {
	for _, s := range c.panes {
		if at := &s.pane.Place; x >= at.X && x < at.X+at.W && y >= at.Y && y < at.Y+at.H && !c.onStrip(y) {
			return s
		}
	}
	return nil
}

// pointed has the pointer be that of the pane under it: its program's, where that asks for it, or
// alterm's. Off every pane the wheel is the focused one's, and what a button held does goes on where its
// press was. Where the terminal keeps the pointer all of it but the focused pane's program's is no one's.
func (c *client) pointed(ev terminal.Event) error {
	if c.list != nil && c.list.first {
		c.welcomed(ev)
		return nil
	} else if c.list != nil {
		c.pointsAt(c.list, ev)
		return nil
	} else if c.focus == nil {
		return nil
	}
	s := c.paneAt(ev.MouseX, ev.MouseY)
	if c.pointing {
		c.at = [2]int{ev.MouseX, ev.MouseY}
		if of, link, _ := c.linkAt(); of != c.lit || of != nil && link != of.pane.Link {
			c.owed = true
		}
	} else if s != c.focus {
		s = nil
	}
	button := ev.MouseBtn >= terminal.MouseBtnLeft && ev.MouseBtn <= terminal.MouseBtnRight
	if button && ev.MouseAction == terminal.MouseActionPress {
		c.grabs(s, ev)
	}
	if c.grab != grabNone {
		s = c.held
	} else if s == nil && !button && ev.MouseAction == terminal.MouseActionPress {
		s = c.focus
	}
	switch {
	case c.grab == grabBorder:
		c.drags(ev)
	case c.grab == grabTab:
		c.haul.at = ev.MouseX
		c.hauls()
	case s == nil || c.grab == grabLost:
	case c.grab == grabAlterm || c.grab == grabNone && c.pointing && !c.programs(s, ev):
		c.point(s, ev)
	default:
		c.hands(s, ev)
	}
	if ev.MouseAction == terminal.MouseActionRelease {
		c.grab, c.held = grabNone, nil
	}
	return nil
}

// grabs takes a button's press on pane s, or off any: whose it is. On a pane without the focus it gives
// it that, and is not its program's; the left one on a line between two holds that, and on a tab shows it.
func (c *client) grabs(s *session, ev terminal.Event) {
	c.grab, c.held, c.look = grabLost, s, nil
	c.unlift(s)
	left, right := ev.MouseBtn == terminal.MouseBtnLeft && c.pointing, ev.MouseBtn == terminal.MouseBtnRight && c.pointing
	switch {
	case s != nil && c.pointing && !c.programs(s, ev):
		c.grab = grabAlterm
	case s != nil && s == c.focus:
		c.grab = grabProgram
	case s == nil && left && c.onStrip(ev.MouseY):
		if g, i := c.groupOf(c.group), c.view.Tab(ev.MouseX); i >= 0 && i < len(g.Tabs) {
			c.showTab(g.Tabs[i])
			c.grab, c.haul = grabTab, haul{tab: g.Tabs[i], from: ev.MouseX, at: ev.MouseX}
		}
	case s == nil && right && c.onStrip(ev.MouseY):
		if g, i := c.groupOf(c.group), c.view.Tab(ev.MouseX); i >= 0 && i < len(g.Tabs) {
			c.showTab(g.Tabs[i])
			c.opensMenu(target{tab: g.Tabs[i]}, c.focus, ofTab, [2]int{ev.MouseX, ev.MouseY})
		} else {
			c.opensMenu(target{group: c.group}, c.focus, ofGroup, [2]int{ev.MouseX, ev.MouseY})
		}
	case s == nil && left:
		if i := slices.IndexFunc(c.frame.Borders, func(b view.Border) bool {
			return ev.MouseX >= b.X && ev.MouseX < b.X+b.W && ev.MouseY >= b.Y && ev.MouseY < b.Y+b.H
		}); i >= 0 {
			c.grab, c.border = grabBorder, border{c.tab.Parts[c.edges[i].split].ID, c.edges[i].behind}
		}
	}
	if s != nil && s != c.focus {
		c.change(&wire.Change{Do: wire.PaneFocus, ID: s.id})
	}
}

// border is one between two panes for as long as a button holds it: the number of its split, and the one
// of its parts it is behind
type border struct {
	split  uint32
	behind int
}

// haul is a tab of the strip for as long as the button that took it holds it: the strip's cell it was taken at, how far
// into the tab that is, known once a frame has it as the one shown, which may be wider; and where the pointer is by now
type haul struct {
	tab          uint32
	from, in, at int
	known        bool
}

// hauls moves the tab held to where the pointer has it, as soon as its near end is past the middle of another. The strip as
// it was drawn last tells where those are, which move by nothing but this one, and are in the order they have among
// themselves whatever became of it since.
func (c *client) hauls() {
	h, g := &c.haul, c.groupOf(c.group)
	i := slices.Index(c.laid, h.tab)
	if i < 0 || g == nil || len(c.asks) > 0 {
		return
	}
	if start := c.view.Start(i); !h.known && c.laidShown == h.tab && start >= 0 {
		h.in, h.known = h.from-start, true
	}
	if !h.known {
		return
	}
	if at := c.view.Slot(i, h.at-h.in); at != slices.Index(g.Tabs, h.tab) && slices.Contains(g.Tabs, h.tab) {
		c.change(&wire.Change{Do: wire.TabMove, ID: h.tab, Place: wire.Place{To: c.group, At: at + 1}})
	}
}

// drags moves the border held to the pointer, as far as the panes beside it each keep a cell
func (c *client) drags(ev terminal.Event) {
	for i, e := range c.edges {
		if ev.MouseAction == terminal.MouseActionDrag && c.border == (border{c.tab.Parts[e.split].ID, e.behind}) {
			by := ev.MouseY - c.frame.Borders[i].Y
			if c.frame.Borders[i].Upright {
				by = ev.MouseX - c.frame.Borders[i].X
			}
			if of, shares := e.shifted(c.tab.Parts, by); shares != nil {
				c.change(&wire.Change{Do: wire.SplitShare, ID: of, Shares: shares})
			}
			return
		}
	}
}

// hands gives the pointer to s's program where it is on its screen, or with a button of its own held at
// the cell of that nearest by; as a text is typed a release alone
func (c *client) hands(s *session, ev terminal.Event) {
	line, _ := c.line(s, ev.MouseY)
	x, y := ev.MouseX-s.pane.Place.X, int(line-s.screen.Top())+s.screen.Back
	cols, rows := int(s.screen.State.Cols), int(s.screen.State.Rows)
	if c.grab == grabProgram {
		x, y = min(max(x, 0), cols-1), min(max(y, 0), rows-1)
	}
	if x >= 0 && x < cols && y >= 0 && y < rows && (c.typing == nil && s.mode == nil || ev.MouseAction == terminal.MouseActionRelease) {
		ev.MouseX, ev.MouseY = x, y
		c.put(&wire.Input{Session: s.id, Event: ev})
	}
}

// programs reports whether ev is the program's: the live screen is shown, and not in
// the mode, its modes ask for the pointer, for every move where it is a bare one, and the
// modifier that gives alterm the pointer is not held
func (c *client) programs(s *session, ev terminal.Event) bool {
	asks := core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion
	if ev.MouseAction == terminal.MouseActionMove {
		asks = core.ModeMouseMotion
	}
	return s.mode == nil && s.screen.Back == 0 && s.screen.State.Modes&asks != 0 && ev.Modifiers&c.cfg.PointerModifier == 0
}

// holds reports whether the modifier the settings give a gesture is held with ev, 0 for
// none ever, and no other but the one that takes the pointer from a program
func (c *client) holds(ev terminal.Event, want terminal.Modifier) bool {
	return want != 0 && ev.Modifiers&want == want && ev.Modifiers&^(want|c.cfg.PointerModifier) == 0
}

// wheel zooms the window's text by a size, d up or down, with the settings' modifier held,
// and else scrolls history back or forth
func (c *client) wheel(s *session, ev terminal.Event, d int) {
	if c.desktop != nil && c.holds(ev, c.cfg.ZoomModifier) {
		c.zoom(d)
	} else {
		c.scroll(s, d*wheelLines)
	}
}

// pointsAt does what the pointer asks over a list where alterm takes it: the wheel goes through it, and the left button
// takes its scroll bar along, chooses a line, or shows, pastes or runs the one that is, and beside the list leaves it
func (c *client) pointsAt(l *listing, ev terminal.Event) {
	if l.menu != nil && c.pointing && ev.MouseBtn != terminal.MouseBtnWheelUp && ev.MouseBtn != terminal.MouseBtnWheelDown {
		if c.grab = grabLost; ev.MouseAction == terminal.MouseActionRelease {
			c.grab, c.held = grabNone, nil
		}
		l.menu.points(c, l, ev)
		return
	}
	switch ev.MouseAction {
	case terminal.MouseActionRelease:
		c.grab, c.held = grabNone, nil
		l.view.Drop()
	case terminal.MouseActionDrag:
		if l.view.Drag(ev.MouseY) {
			c.moves(l, 0)
			c.owed = true
		}
	}
	if ev.MouseAction != terminal.MouseActionPress || !c.pointing {
		return
	}
	if c.message, c.owed = "", true; ev.MouseBtn == terminal.MouseBtnLeft {
		c.grab = grabLost // its release is no program's, which the list left may show by then
	}
	switch at, in := l.view.At(ev.MouseX, ev.MouseY); {
	case ev.MouseBtn == terminal.MouseBtnWheelUp:
		c.moves(l, -wheelLines)
	case ev.MouseBtn == terminal.MouseBtnWheelDown:
		c.moves(l, wheelLines)
	case ev.MouseBtn == terminal.MouseBtnRight && l.sheet != nil && at >= 0:
		c.moves(l, at-l.view.Selected)
		c.grab = grabLost
		c.changesAt(l, [2]int{ev.MouseX, ev.MouseY})
	case ev.MouseBtn != terminal.MouseBtnLeft:
	case !in:
		c.list = nil
	case l.view.Grab(ev.MouseX, ev.MouseY):
		c.moves(l, 0)
	case at < 0:
	case at == l.view.Selected:
		c.enters(l)
	default:
		c.moves(l, at-l.view.Selected)
	}
}

// point does what the pointer alterm takes asks: the wheel scrolls history or zooms,
// the left button opens the link shown, with the settings' modifier held, or selects, a
// press by the cell, a double by the word and a triple by the line, and the middle
// pastes the primary selection
func (c *client) point(s *session, ev terminal.Event) {
	press := ev.MouseAction == terminal.MouseActionPress
	switch {
	case press && ev.MouseBtn == terminal.MouseBtnWheelUp:
		c.wheel(s, ev, 1)
	case press && ev.MouseBtn == terminal.MouseBtnWheelDown:
		c.wheel(s, ev, -1)
	case press && ev.MouseBtn == terminal.MouseBtnLeft && c.opens(s, ev):
		c.open(s.uris[s.pane.Link])
	case press && ev.MouseBtn == terminal.MouseBtnLeft:
		c.begin(s, ev.MouseX, ev.MouseY)
	case press && ev.MouseBtn == terminal.MouseBtnRight:
		c.opensMenu(target{pane: s.id}, s, ofPane, [2]int{ev.MouseX, ev.MouseY})
	case press && ev.MouseBtn == terminal.MouseBtnMiddle && c.desktop != nil:
		c.desktop.Paste(terminal.SelectionPrimary)
	case ev.MouseAction == terminal.MouseActionDrag && s.sel != nil && s.sel.drag:
		s.sel.at = [2]int{ev.MouseX, ev.MouseY}
		c.extend(s)
	case ev.MouseAction == terminal.MouseActionRelease && ev.MouseBtn == terminal.MouseBtnLeft && s.sel != nil && s.sel.drag:
		c.made(s)
	}
}

// spot is the cell of s's lines under the pointer at x, y; from a strip beneath them
// down, the last row's last cell, and from one above them up, the first row's first
func (c *client) spot(s *session, x, y int) view.Spot {
	cols, rows := max(int(s.screen.State.Cols), 1), c.height(s)
	switch y -= c.above(s); {
	case y >= rows:
		x, y = s.pane.Place.X+cols-1, rows-1
	case y < 0:
		x, y = 0, 0
	}
	return view.Spot{Line: c.first(s) + int64(y), X: min(max(x-s.pane.Place.X, 0), cols-1)}
}

// begin starts a selection at the pointer's cell, by the unit its presses ask
func (c *client) begin(s *session, x, y int) {
	spot, now, p := c.spot(s, x, y), time.Now(), &c.pressed
	if now.Sub(p.at) < pressWait && s.id == p.of && spot == p.spot {
		p.count = p.count%3 + 1
	} else {
		p.count = 1
	}
	p.of, p.at, p.spot = s.id, now, spot
	by := units[p.count]
	s.sel = &selection{anchor: spot, extent: spot, by: by, from: view.Selection{Start: spot, End: spot}, at: [2]int{x, y},
		some: by != view.ByCell, drag: true, making: true}
	c.reselect(s)
}

// extend selects to the pointer's cell; held at the view's top with lines above, or scrolled
// back at the strip below it, or at its last row where that is above, the view scrolls on under it
func (c *client) extend(s *session) {
	sel := s.sel
	sel.extent = c.spot(s, sel.at[0], sel.at[1])
	sel.some = sel.some || sel.extent != sel.anchor
	c.reselect(s)
	if to := c.beyond(s, sel.at[1]); to > 0 && s.screen.Back < held(s) || to < 0 && s.screen.Back > 0 {
		c.edge.Reset(edgeEvery)
	} else {
		c.edge.Stop()
	}
}

// beyond is which way a drag held at the frame's row y scrolls s's view: back, 1, above its first row,
// forth, -1, below its last, and at either where the frame ends with that; 0 nowhere
func (c *client) beyond(s *session, y int) int {
	first := c.above(s)
	switch last := first + c.height(s) - 1; {
	case y < first, y == 0 && first == 0:
		return 1
	case y > last, y == last && last == c.view.H-1:
		return -1
	}
	return 0
}

// creep scrolls a drag held above the view a line back, or one held below
// it a line forth
func (c *client) creep() {
	if s := c.held; s != nil && s.sel != nil && s.sel.drag {
		c.scroll(s, c.beyond(s, s.sel.at[1]))
	}
}

// reselect takes the cells selected anew from the lines kept now, and wants those its line
// or word goes on over; the mode's cursor is on the pointer's cell while that selects
func (c *client) reselect(s *session) {
	sel := s.sel
	sel.short, c.owed = false, true
	takes := func(p view.Spot) view.Selection {
		cells, lacks, short := s.screen.Unit(p, sel.by)
		if short && lacks != p.Line && !sel.short { // its own line gone, it takes what it did
			sel.short = c.wants(s, &sel.reach, p.Line, lacks)
		}
		return cells
	}
	sel.from = sel.from.Join(takes(sel.anchor))
	sel.begins = sel.short
	if sel.cells = sel.from.Join(takes(sel.extent)); !sel.short {
		sel.reach = span{}
	}
	if s.mode != nil && sel.drag {
		s.mode.row, s.mode.x, s.mode.col = int(sel.extent.Line-c.first(s)), sel.extent.X, sel.extent.X
	}
}

// made ends a drag: a press that selected nothing drops the selection, and any
// other's text is taken, at once where the history it spans is kept
func (c *client) made(s *session) {
	c.edge.Stop()
	sel := s.sel
	if sel.drag, sel.making, sel.taking, c.owed = false, false, sel.some, true; !sel.some {
		s.sel = nil
		return
	}
	sel.taken, sel.long, s.asked = nil, false, false
	c.take(s, 0, nil)
}

// take takes the text of the selection made on from where it came to, over the lines kept
// and came, those of an answer from line first on, as far as they go: one more is asked for.
// It is for the primary selection, silent where that takes none of it, and the clipboard
// where a copy waited for it, which done leaves the mode if it began there.
func (c *client) take(s *session, first int64, came []view.Line) {
	sel := s.sel
	if sel == nil || !sel.taking || sel.short {
		return
	}
	if sel.taken == nil {
		sel.taken, sel.next = []byte{}, sel.cells.Start.Line
		if sel.said != "" && sel.cells == sel.stand {
			sel.taken, sel.next = []byte(sel.said), sel.cells.End.Line+1
		}
	}
	oldest := s.screen.Top() - int64(max(s.screen.State.History, 0))
	for ; sel.next <= sel.cells.End.Line && len(sel.taken) <= textMost; sel.next++ {
		cells, wraps, ok := s.screen.Row(sel.next)
		if i := sel.next - first; !ok && i >= 0 && i < int64(len(came)) {
			cells, wraps, ok = came[i].Cells, came[i].Wraps, true
		}
		switch {
		case ok:
			sel.taken = sel.cells.Append(sel.taken, sel.next, cells, wraps, s.screen.Names)
		case sel.next >= oldest: // and not let go of
			return
		}
	}
	sel.long = len(sel.taken) > textMost
	if sel.taking = false; !sel.long {
		sel.text = string(sel.taken)
		c.copy(terminal.SelectionPrimary, sel.text)
	}
	sel.taken = nil
	if took := sel.clip && c.clip(sel); sel.under != nil {
		c.handed(s, sel, took)
	} else if took && sel.leaves {
		c.leaveMode(s)
		return
	}
	c.trim(s)
}

// What the strip says of a paste asked for nested, and of a copy asked for that the
// terminal or the window took none of
const (
	noPaste   = "paste with your terminal's own keys"
	notCopied = "not copied: too long"
)

// copied hands the selection's text to the clipboard, once it is taken
func (c *client) copied(s *session) {
	switch sel := s.sel; {
	case sel == nil || !sel.some:
	case sel.making || sel.taking:
		sel.clip = true
	default:
		c.clip(sel)
	}
}

// clip hands the clipboard the copy its user asked for, and says so where it was not taken, and what it is where a shell
// said that: any program may say another line than the cells selected show
func (c *client) clip(sel *selection) bool {
	if !sel.long && c.copy(terminal.SelectionClipboard, sel.text) {
		if sel.said != "" && sel.text == sel.said {
			c.message, c.owed = lineCopied(sel.said), true
		}
		return true
	}
	c.message, c.owed = notCopied, true
	return false
}

// copy hands text to sel, one way in both front ends, in the place of what a program
// put there, and reports whether it was handed on
func (c *client) copy(sel terminal.Selection, text string) bool {
	if !c.term.Copy(sel, text) {
		return false
	}
	if c.setBy[sel] != 0 {
		c.owed, c.untold = true, true
	}
	c.offered[sel], c.setBy[sel] = offered{}, 0
	c.holdsText(sel, text)
	return true
}

// What the strip says where there is no copy to list
const (
	noneKept   = "copies are not remembered: clipboard.kept is 0"
	noneCopied = "nothing was copied yet"
)

// keeps has a text that the clipboard was given be the last of the copies kept, and there once, where the settings
// have any kept
func (c *client) keeps(text string) {
	if text != "" && c.cfg.Copies.Kept > 0 && len(text) <= c.cfg.Copies.Bytes {
		c.kept = append(slices.DeleteFunc(c.kept, func(of string) bool { return of == text }), text)
		c.forgets()
	}
}

// forgets lets go of the oldest copies past as many, and as many bytes, as the settings have
func (c *client) forgets() {
	most, bytes := c.cfg.Copies, 0
	c.kept = slices.DeleteFunc(c.kept, func(of string) bool { return len(of) > most.Bytes })
	n := len(c.kept)
	for n > 0 && len(c.kept)-n < most.Kept && bytes+len(c.kept[n-1]) <= most.Bytes {
		n--
		bytes += len(c.kept[n])
	}
	c.kept = slices.Delete(c.kept, 0, n)
}

// listCopies lists the copies kept, the newest first, for one to be pasted or put on the clipboard again
func (c *client) listCopies(*session) {
	if c.owed = true; len(c.kept) == 0 {
		if c.message = noneCopied; c.cfg.Copies.Kept == 0 {
			c.message = noneKept
		}
		return
	}
	l := &listing{texts: slices.Clone(c.kept)}
	slices.Reverse(l.texts)
	l.view.Title = "copies"
	l.view.Hint = hint(does{c.listKey(config.CommandListChoose), "paste"}, does{c.listKey(config.CommandCopy), "copy again"}, does{c.listKey(config.CommandListLeave), "close"})
	for i, text := range l.texts {
		says := lineOf(text)
		if n := strings.Count(strings.TrimRight(text, "\n"), "\n"); n > 0 {
			says = fmt.Sprintf("%d lines: %s", n+1, says)
		}
		l.view.Lines = append(l.view.Lines, fmt.Sprintf("%3d: %s", i+1, says))
	}
	c.list = l
}

// lineOf is the beginning of a text as a list has it, on one line: the blanks ahead of it left out, and whatever has no
// look of its own by its number, as a program may have made it
func lineOf(text string) string {
	var b strings.Builder
	for text = strings.TrimSpace(text); text != "" && b.Len() < titleBytes; {
		runes, _ := edit.Cell(text)
		text = text[len(runes):]
		switch shown := edit.Shown(runes); {
		case strings.TrimSpace(runes) == "":
			b.WriteByte(' ')
		case shown != "":
			b.WriteString(shown)
		default:
			b.WriteString(strings.ToValidUTF8(runes, "?"))
		}
	}
	return b.String()
}

// copiesAgain puts the one chosen of the copies listed on the clipboard
func (c *client) copiesAgain(l *listing) {
	if l.texts != nil {
		if c.list = nil; !c.copy(terminal.SelectionClipboard, l.texts[l.view.Selected]) {
			c.message = notCopied
		}
	}
}

// primary is the selection paste_primary pastes: the clipboard on Windows, which
// has no primary selection
func (c *client) primary() terminal.Selection {
	if c.windows {
		return terminal.SelectionClipboard
	}
	return terminal.SelectionPrimary
}

// pasted has sel's text pasted to the program shown, as a paste that arrives
func (c *client) pasted(sel terminal.Selection) {
	if c.desktop == nil {
		c.message, c.owed = noPaste, true
		return
	}
	c.desktop.Paste(sel)
}

// pullMost is the most bytes of a selection that is asked for by itself, as no paste
const pullMost = 1 << 20

// pull is a selection asked for by itself, and what takes its text once that is here: "" where it holds none, or
// one too long, or its owner says nothing
type pull struct {
	text <-chan string
	take func(text string)
}

// pull asks a window's system for a selection
func (c *client) pull(sel terminal.Selection, take func(text string)) *pull {
	p := &pull{c.desktop.AskSelection(sel, pullMost), take}
	c.pulls = append(c.pulls, p)
	return p
}

// pulled brings the text of the first selection asked for, nil where none is
func (c *client) pulled() <-chan string {
	if len(c.pulls) == 0 {
		return nil
	}
	return c.pulls[0].text
}

// pulledIs hands that on: those asked for behind it are in their order
func (c *client) pulledIs(text string) {
	p := c.pulls[0]
	c.pulls = slices.Delete(c.pulls, 0, 1)
	p.take(text)
}

// lets reports whether a program of session id may be told a selection: not where its pane, or the window,
// has not the focus, as what is copied elsewhere meanwhile is none of its; nor nested, where no terminal
// is asked for what it holds
func (c *client) lets(id uint32) bool {
	return c.desktop != nil && c.cfg.ProgramPaste && c.focused && c.focus != nil && c.focus.id == id
}

// questioned takes a program's question for a selection, which is told nothing where it may not be as it asks,
// or by when the text is here
func (c *client) questioned(m wire.Message) error {
	a := m.(*wire.Asked)
	answers := func(text string) {
		if !c.lets(a.Session) {
			text = ""
		}
		c.put(&wire.Answer{Session: a.Session, N: a.N, Data: text})
	}
	if !c.lets(a.Session) || a.Sel >= core.Selections {
		answers("")
		return nil
	}
	sel := terminal.SelectionClipboard
	if a.Sel == core.SelPrimary {
		sel = c.primary()
	}
	c.pull(sel, answers)
	return nil
}
