package client

import (
	"fmt"
	"slices"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// item is a line of a menu: a command under a name of its own, or a menu that it opens; one with no name parts those
// over it from those under it
type item struct {
	says string
	does config.Command
	by   func(c *client, s *session)        // what it does in the place of that, under that one's key
	more func(c *client, s *session) []item // the menu that it opens
	off  func(c *client, s *session) bool   // whether it does nothing for that pane by now, nil for never

	warns bool // it says what is to be minded
}

// menu is what a list of commands is of, a pane, a tab or a group, and the one that opened it
type menu struct {
	of    target
	items []item
	up    *listing
	apart bool // it is of no pane, tab or group, and runs whatever has the focus
	armed bool // the pointer chose a line of it, for a button that comes up to run
	led   bool // the prefix was pressed: the next key is a line's ahead of a list's
}

// The menus of a pane, of a tab and of a group
var (
	ofPane = []item{
		{says: "Copy", does: config.CommandCopy, off: func(_ *client, s *session) bool { return s.sel == nil || !s.sel.some }},
		{says: "Paste", does: config.CommandPaste},
		{says: "Select with keys", does: config.CommandSelect},
		{says: "Search", does: config.CommandSearchBack},
		{},
		{says: "Split right", does: config.CommandSplitRight},
		{says: "Split down", does: config.CommandSplitDown},
		{says: "Fill the tab", does: config.CommandFill, off: isAlone},
		{says: "Swap with", off: isAlone, more: these([]item{
			{says: "Left", does: config.CommandSwapLeft, off: noneAt(toLeft)},
			{says: "Right", does: config.CommandSwapRight, off: noneAt(toRight)},
			{says: "Up", does: config.CommandSwapUp, off: noneAt(toUp)},
			{says: "Down", does: config.CommandSwapDown, off: noneAt(toDown)},
		})},
		{says: "Send to", more: these([]item{
			{says: "New tab", does: config.CommandSendNew, off: isAlone},
			{says: "Next tab", does: config.CommandSendNext, off: isOneTab},
			{says: "Previous tab", does: config.CommandSendPrev, off: isOneTab},
			{says: "Group", does: config.CommandSendGroup},
		})},
		{says: "Pin at", more: pinsOf, off: func(c *client, _ *session) bool { return len(c.tree.Pins) == 0 }},
		{},
		{says: "Send Ctrl+C", does: config.CommandInterrupt},
		{says: "Restart with a new shell", does: config.CommandRespawn},
		{says: "Close", does: config.CommandKill},
	}
	ofTab = []item{
		{says: "New tab", does: config.CommandNew},
		{says: "Rename", does: config.CommandTabName},
		{says: "Move right", does: config.CommandMoveNext, off: isOneTab},
		{says: "Move left", does: config.CommandMovePrev, off: isOneTab},
		{says: "Move to group", does: config.CommandMoveGroup},
		{},
		{says: "Close", does: config.CommandTabClose},
	}
	ofGroup = []item{
		{says: "New group", does: config.CommandGroupNew},
		{says: "Next group", does: config.CommandGroupNext, off: isOneGroup},
		{says: "Previous group", does: config.CommandGroupPrev, off: isOneGroup},
		{says: "Rename", does: config.CommandGroupName},
		{says: "List all", does: config.CommandList},
		{},
		{says: "Close", does: config.CommandGroupEnd},
	}
)

// these is a menu that is ever the same
func these(items []item) func(*client, *session) []item {
	return func(*client, *session) []item { return items }
}

func isAlone(c *client, _ *session) bool    { return len(c.tab.Parts) < 2 }
func isOneTab(c *client, _ *session) bool   { return len(c.groupOf(c.group).Tabs) < 2 }
func isOneGroup(c *client, _ *session) bool { return len(c.tree.Order) < 2 }

// noneAt is whether swaps finds no pane on a side
func noneAt(side int) func(*client, *session) bool {
	return func(c *client, s *session) bool { return len(c.panes) < 2 || c.aside(s, side) == 0 }
}

// menuOf opens the menu of the pane with the focus under its cursor
func (c *client) menuOf(s *session) {
	st, at := &s.screen.State, &s.pane.Place
	c.opensMenu(target{pane: s.id}, s, ofPane, [2]int{at.X + min(int(st.CursorX), at.W-1), at.Y + min(int(st.CursorY)+1, at.H-1)})
}

// opensMenu opens a menu of what of names at a cell of the frame, as it is for s
func (c *client) opensMenu(of target, s *session, items []item, at [2]int) {
	if items = c.has(items, s); len(items) == 0 {
		return
	}
	l := &listing{menu: &menu{of: of, items: items}, view: view.List{Opens: at}}
	switch {
	case of.pane != 0:
		l.view.Title = c.paneOf(of.pane).Program
	case of.tab != 0:
		l.view.Title = fmt.Sprintf("tab %d", slices.Index(c.groupOf(c.group).Tabs, of.tab)+1)
	default:
		l.view.Title = lineOf(c.groupOf(of.group).Name)
	}
	l.menu.shows(c, s, l)
	c.list, c.owed = l, true
}

// shows has l's lines be the menu's items for s, each with the first key that its command has, and the first that does
// something chosen
func (m *menu) shows(c *client, s *session, l *listing) {
	l.view.Items, l.view.Selected = make([]view.Item, len(m.items)), -1
	for i := range m.items {
		it, to := &m.items[i], &l.view.Items[i]
		*to = view.Item{Says: it.says, More: it.more != nil, Off: it.off != nil && it.off(c, s), Warns: it.warns}
		if it.does == config.CommandFill && c.tab.Fill {
			to.Says = "Show all panes"
		}
		if it.says != "" && !to.More && it.does != config.None {
			to.Key = c.keyOf(it.does)
		}
		if l.view.Selected < 0 && it.says != "" && !to.Off {
			l.view.Selected = i
		}
	}
}

// keyOf is the first key that a command has by the settings, and ahead of it what leads that, both empty for none
func (c *client) keyOf(cmd config.Command) (by [2]string) {
	if behind, alone := c.cfg.Keys[config.AfterPrefix][cmd], c.cfg.Keys[config.Alone][cmd]; len(behind) > 0 && !c.plain {
		if by[1] = typedAs(behind[0]); c.prefix != "" {
			by[0] = c.prefix + " "
		}
	} else if len(alone) > 0 && c.chorded {
		by[1] = typedAs(alone[0])
	}
	return by
}

// moves chooses the line that does something d on from the one chosen, a step past either end the one at the other
func (m *menu) moves(l *view.List, d int) {
	var can []int
	for i := range l.Items {
		if it := &l.Items[i]; it.Says != "" && !it.Off {
			can = append(can, i)
		}
	}
	if len(can) == 0 {
		return
	}
	at := slices.Index(can, l.Selected) + d
	if n := len(can); d == 1 || d == -1 {
		at = (at + n) % n
	}
	l.Selected = can[max(min(at, len(can)-1), 0)]
}

// pressed takes a key over the menu that a command of it has, as its line shows it, or that of one behind the prefix without,
// where no list has it, and the one that leaves for the menu that opened this, and reports whether it was one of those: any
// other is a list's
func (m *menu) pressed(c *client, l *listing, ev terminal.Event, cmd config.Command, bound bool) bool {
	runs := func(at config.Place) bool {
		cmd, ok := c.cfg.Keys[at].Command(ev)
		if !ok {
			return false
		}
		it := c.among(m.items, cmd)
		if s := c.menuFor(m); it != nil && (s == nil || it.off == nil || !it.off(c, s)) {
			m.does(c, it)
		}
		return it != nil
	}
	led := m.led
	m.led = !led && !bound && c.cfg.Prefix.Is(ev)
	switch {
	case m.led:
		return true
	case led:
		return runs(config.AfterPrefix)
	case bound && cmd == config.CommandListLeave:
		if m.up != nil {
			c.list, c.owed = m.up, true
		}
		return m.up != nil
	}
	return c.chorded && runs(config.Alone) || (!bound || cmd == config.CommandCopy) && runs(config.AfterPrefix)
}

// among is the item of a menu, or of one that it opens, that has a command, nil for none. One that does another thing under
// that one's key is found in its own menu alone.
func (c *client) among(items []item, cmd config.Command) *item {
	for i := range items {
		if it := &items[i]; it.says != "" && it.more == nil && it.does == cmd {
			return it
		} else if it.more != nil && c.focus != nil {
			if of := c.among(it.more(c, c.focus), cmd); of != nil && of.by == nil {
				return of
			}
		}
	}
	return nil
}

// menuFor is the pane with the focus where that is the menu's, or is in the tab or the group that it is of, else nil
func (c *client) menuFor(m *menu) *session {
	if s := c.focus; s != nil && (m.apart || m.of == target{pane: s.id} || m.of == target{tab: c.tab.ID} || m.of == target{group: c.group}) {
		return s
	}
	return nil
}

// runs does what is chosen of the menu
func (m *menu) runs(c *client, l *listing) {
	if l.view.Selected < 0 {
		return
	}
	it, to := &m.items[l.view.Selected], &l.view.Items[l.view.Selected]
	if s := c.menuFor(m); it.more != nil && !to.Off && s != nil {
		c.opensMenu(m.of, s, it.more(c, s), l.view.Opens)
		c.list.menu.up, c.list.view.Title = l, it.says
	} else if !to.Off {
		m.does(c, it)
	}
}

// does runs an item's command, where its pane, tab or group is still the one that a command is for
func (m *menu) does(c *client, it *item) {
	c.list, c.owed = nil, true
	switch s := c.menuFor(m); {
	case s == nil:
		c.message = menuGone
	case it.by != nil:
		it.by(c, s)
	default:
		c.command(s, it.does)
	}
}

const menuGone = "nothing done: another pane has the focus now"

// points is what the pointer does over a menu, all of it but the wheel: the line under it is chosen, a button that comes up
// there runs it, and one pressed beside it leaves it, the right one for another menu
func (m *menu) points(c *client, l *listing, ev terminal.Event) {
	at, in := l.view.At(ev.MouseX, ev.MouseY)
	on := at >= 0 && l.view.Items[at].Says != "" && !l.view.Items[at].Off
	switch press := ev.MouseAction == terminal.MouseActionPress; {
	case press && !in:
		if c.list, c.owed = nil, true; m.apart {
			c.list = m.up
		} else if ev.MouseBtn == terminal.MouseBtnRight {
			c.pointed(ev)
		}
	case ev.MouseAction == terminal.MouseActionRelease:
		if on && m.armed {
			m.runs(c, l)
		}
	case on && (press || at != l.view.Selected):
		m.armed, l.view.Selected, c.owed = true, at, true
	}
}

// interrupt types Ctrl+C in the pane
func (c *client) interrupt(s *session) {
	ev := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: 'c', Modifiers: terminal.ModCtrl, Action: terminal.KeyPress}
	c.input(ev)
	if c.release {
		ev.Action = terminal.KeyRelease
		c.input(ev)
	}
}

// nextPasses is what the strip says until then
const nextPasses = "the next key goes to the program"

// passesNext has the next key be the program's, whatever is bound to it here, the prefix too, as one that another alterm in
// the pane has as well. The key that asked for it behind the prefix is not that one, as long as it is held.
func (c *client) passesNext(*session) {
	c.passing, c.message, c.owed = true, nextPasses, true
	c.echo.until = time.Now().Add(echoFor)
}

// passed gives the program a key where the last one asked for that, and reports whether it did: a modifier goes with the
// next, or is the one itself once tapped twice, which the program saw. Its repeats and its release are the program's as well,
// as those of any key are that is not among the client's. A line that is edited here is the shell's from there on.
func (c *client) passed(ev terminal.Event) bool {
	twice := config.IsTwice(ev)
	if !c.passing || c.list != nil || ev.Action != terminal.KeyPress || terminal.LoneKey(ev.Key) && !twice {
		return false
	}
	c.passing, c.message, c.owed, c.at = false, "", true, nowhere
	s := c.focus
	if twice || s == nil {
		return true
	}
	if s.mode != nil {
		c.leaveMode(s)
	}
	switch l := s.line; {
	case l == nil:
		c.input(ev)
	case l.whose == ours && !l.waits() && l.looked && readsLine(&s.screen.State):
		if !c.refuses(s) {
			c.handsOver(s, true)
			l.whose = given
			c.input(ev)
		}
	case !c.edits(ev):
		c.input(ev)
	}
	return true
}

// respawn starts a shell in the pane's place and directory, and once that is there ends the pane's session. The two share
// a split of their own until then, so that the new one has at last the very room that the pane had.
func (c *client) respawn(s *session) {
	old, filled, pin, side := s.id, c.tab.Fill, c.pinOf(s.id), wire.SideBelow
	i := slices.IndexFunc(c.tab.Parts, func(p wire.Part) bool { return p.Of == 0 && p.ID == old })
	for up, p := range c.tab.Parts[:max(i, 0)] {
		if p.Of > 0 && past(c.tab.Parts, up) > i { // the last of these is the one that it is in
			if side = wire.SideBelow; p.Down {
				side = wire.SideRight
			}
		}
	}
	c.start(nil, wire.Place{Side: side, To: old}, "", func(c *client, id uint32) {
		c.numbers++
		c.asks = append(c.asks, ask{n: c.numbers})
		c.put(&wire.Kill{Session: old, N: c.numbers})
		if pin > 0 {
			c.change(&wire.Change{Do: wire.PanePin, ID: id, Place: wire.Place{At: pin}})
		}
		if filled {
			c.change(&wire.Change{Do: wire.PaneFill, ID: id, Place: wire.Place{At: 1}})
		}
	})
}
