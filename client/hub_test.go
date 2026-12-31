package client

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// hub is a server for the clients that a test drives itself: its tree, changed as server/tree.go
// has it but for the numbers of splits, and its answers, which the test hands on as it likes. The
// real one is what cmd/alterm's tests run.
type hub struct {
	groups   []*hubGroup
	last     uint32 // the numbers given so far, of whatever kind
	attached map[uint32]size
	told     map[uint32][]size             // each size it was told of a session, an Attach's first
	typed    []string                      // each key, by the session it was for
	pointed  []string                      // and each act of the pointer
	begun    [][]string                    // the programs of the sessions started
	program  map[uint32]string             // what the tree tells of each
	marks    map[uint32]func(p *wire.Pane) // what else
	first    func(id uint32, at size) *wire.Update
	pins     []uint32                          // the pane pinned at each place, nil for a server that has none
	refuses  string                            // each new session, "" for none
	beside   func(m wire.Message) wire.Message // what it says to what is asked beside a session's updates, nil for nothing
}

// acts are what the pointer does, as pointed has it
var acts = map[terminal.MouseAction]string{terminal.MouseActionPress: "down", terminal.MouseActionDrag: "on", terminal.MouseActionRelease: "up", terminal.MouseActionMove: "over"}

type hubGroup struct {
	wire.Group
	tabs []*hubTab
}

type hubTab struct {
	id, focus uint32
	name      string
	fill      bool
	sync      bool
	top       *hubPart
}

// hubPart is a pane, or a split of parts
type hubPart struct {
	id    uint32
	share int
	down  bool
	parts []*hubPart
}

func newHub() *hub {
	h := &hub{attached: map[uint32]size{}, told: map[uint32][]size{}, program: map[uint32]string{}, marks: map[uint32]func(*wire.Pane){}, pins: make([]uint32, wire.MaxPins)}
	h.first = func(id uint32, at size) *wire.Update {
		return update(id, 1, at[0], at[1], text(at[0], append([]string{fmt.Sprintf("s%d", id)}, make([]string, at[1]-1)...)...), core.ModeCursorVisible)
	}
	return h
}

func (p *hubPart) panes() (ids []uint32) {
	if p.parts == nil {
		return []uint32{p.id}
	}
	for _, of := range p.parts {
		ids = append(ids, of.panes()...)
	}
	return ids
}

func (p *hubPart) flat(share int) []wire.Part {
	all := []wire.Part{{ID: p.id, Share: uint16(share), Of: uint16(len(p.parts)), Down: p.down}}
	for _, of := range p.parts {
		all = append(all, of.flat(of.share)...)
	}
	return all
}

// in is the split that has pane id, and where, nil for one that is all its tab
func (p *hubPart) in(id uint32) (*hubPart, int) {
	for i, of := range p.parts {
		if of.parts == nil && of.id == id {
			return p, i
		}
		if at, j := of.in(id); at != nil {
			return at, j
		}
	}
	return nil, 0
}

// number is the next of any kind
func (h *hub) number() uint32 { h.last++; return h.last }

func (h *hub) tab(is func(t *hubTab) bool) (*hubGroup, int) {
	for _, g := range h.groups {
		if i := slices.IndexFunc(g.tabs, is); i >= 0 {
			return g, i
		}
	}
	return nil, 0
}

func (h *hub) with(id uint32) (*hubGroup, int) {
	return h.tab(func(t *hubTab) bool { return slices.Contains(t.top.panes(), id) })
}

func (h *hub) show(g *hubGroup, t *hubTab) {
	if g.Shown != t.id {
		g.Before, g.Shown = g.Shown, t.id
	}
}

// home is the group that a place names, made where there is none
func (h *hub) home(at wire.Place) *hubGroup {
	i := slices.IndexFunc(h.groups, func(g *hubGroup) bool {
		return at.To == g.ID || at.To == 0 && g.Name == cmp.Or(at.Name, wire.MainGroup)
	})
	if i < 0 {
		h.groups, i = append(h.groups, &hubGroup{Group: wire.Group{ID: h.number(), Name: cmp.Or(at.Name, wire.MainGroup)}}), len(h.groups)
	}
	return h.groups[i]
}

// open puts pane id in a tab of its own
func (h *hub) open(id uint32, at wire.Place) {
	g, t := h.home(at), &hubTab{id: h.number(), focus: id, top: &hubPart{id: id}}
	g.tabs = append(g.tabs, t)
	h.show(g, t)
}

// move has the tab at i of g go to a place
func (h *hub) move(g *hubGroup, i int, at wire.Place) {
	to, t := h.home(at), g.tabs[i]
	if to == g {
		g.tabs = slices.Delete(g.tabs, i, i+1)
	} else {
		h.close(g, i)
	}
	if at.At < 1 || at.At > len(to.tabs) {
		at.At = len(to.tabs) + 1
	}
	if to.tabs = slices.Insert(to.tabs, at.At-1, t); to != g {
		h.show(to, t)
	}
}

// lays has a tab's panes lie by a layout, id first where one is
func (h *hub) lays(t *hubTab, layout int, id uint32) {
	ids := t.top.panes()
	evenly := func(down bool, of ...*hubPart) *hubPart {
		if len(of) == 1 {
			return of[0]
		}
		for k, part := range of {
			part.share = (k+1)*wire.Whole/len(of) - k*wire.Whole/len(of)
		}
		return &hubPart{id: h.number(), down: down, parts: of}
	}
	each := func(ids []uint32) (of []*hubPart) {
		for _, id := range ids {
			of = append(of, &hubPart{id: id})
		}
		return of
	}
	switch layout {
	case wire.LayBeside, wire.LayBelow:
		t.top = evenly(layout == wire.LayBelow, each(ids)...)
	case wire.LayTiled:
		rows, cols := 1, 1
		for rows*cols < len(ids) {
			if rows++; rows*cols < len(ids) {
				cols++
			}
		}
		var of []*hubPart
		for row := range slices.Chunk(ids, cols) {
			of = append(of, evenly(false, each(row)...))
		}
		t.top = evenly(true, of...)
	case wire.LayMain:
		rest := slices.DeleteFunc(slices.Clone(ids), func(of uint32) bool { return of == id })
		t.top = evenly(false, &hubPart{id: id}, evenly(true, each(rest)...))
	}
	t.fill = false
}

// put puts pane id at the right of another or below it
func (h *hub) put(id uint32, at wire.Place) {
	g, i := h.with(at.To)
	t, down := g.tabs[i], at.Side == wire.SideBelow
	of, j := t.top.in(at.To)
	one := t.top
	if of != nil {
		one = of.parts[j]
	}
	if of != nil && of.down == down {
		half := one.share / 2
		one.share -= half
		of.parts = slices.Insert(of.parts, j+1, &hubPart{id: id, share: half})
	} else {
		one.id, one.down, one.parts = h.number(), down, []*hubPart{{id: at.To, share: wire.Whole / 2}, {id: id, share: wire.Whole / 2}}
	}
	t.focus, t.fill = id, false
	h.show(g, t)
}

// take takes pane id out of its tab
func (h *hub) take(id uint32) {
	g, i := h.with(id)
	if g == nil {
		return
	}
	t := g.tabs[i]
	of, j := t.top.in(id)
	if of == nil {
		h.close(g, i)
		return
	}
	ids := t.top.panes()
	k := slices.Index(ids, id)
	heir := j + 1
	if j > 0 {
		heir = j - 1
	}
	of.parts[heir].share += of.parts[j].share
	t.sync = t.sync && len(ids) > 2
	if of.parts = slices.Delete(of.parts, j, j+1); len(of.parts) == 1 {
		one := *of.parts[0]
		one.share = of.share
		*of = one
	}
	if t.focus == id {
		t.fill = false
		if t.focus = ids[max(k-1, 0)]; k == 0 {
			t.focus = ids[1]
		}
	}
}

func (h *hub) close(g *hubGroup, i int) {
	id := g.tabs[i].id
	if g.tabs = slices.Delete(g.tabs, i, i+1); len(g.tabs) == 0 {
		h.groups = slices.DeleteFunc(h.groups, func(of *hubGroup) bool { return of == g })
		return
	}
	if g.Before == id {
		g.Before = 0
	}
	if g.Shown == id {
		g.Shown, g.Before = cmp.Or(g.Before, g.tabs[min(i, len(g.tabs)-1)].id), 0
	}
}

// told is the whole tree, n the client's number done last
func (h *hub) tells(n uint32) *wire.Tree {
	t := &wire.Tree{N: n, Pins: slices.Clone(h.pins)}
	for _, g := range h.groups {
		of := g.Group
		for _, tab := range g.tabs {
			of.Tabs = append(of.Tabs, tab.id)
			t.Tabs = append(t.Tabs, wire.Tab{ID: tab.id, Focus: tab.focus, Fill: tab.fill, Name: tab.name, Parts: tab.top.flat(0)})
			for _, id := range tab.top.panes() {
				p := wire.Pane{ID: id, Program: cmp.Or(h.program[id], "sh"), Dir: "/", Synced: tab.sync}
				if h.marks[id] != nil {
					h.marks[id](&p)
				}
				t.Panes = append(t.Panes, p)
			}
		}
		t.Order, t.Groups, t.Last = append(t.Order, of.ID), append(t.Groups, of), of.ID
	}
	return t
}

// takes does what a client's message asks, and is what the server says to that
func (h *hub) takes(m wire.Message) []wire.Message {
	switch m := m.(type) {
	case *wire.Attach:
		id, at := m.Session, size{m.Cols, m.Rows}
		if id == 0 {
			if h.refuses != "" {
				return []wire.Message{&wire.Error{Text: h.refuses, N: m.N}}
			}
			id = h.number()
			if h.begun = append(h.begun, m.Argv); m.Side == 0 {
				h.open(id, m.Place)
			} else {
				h.put(id, m.Place)
			}
		} else if g, _ := h.with(id); g == nil {
			return []wire.Message{&wire.Error{Text: fmt.Sprintf("no session %d", id), N: m.N}}
		}
		h.attached[id], h.told[id] = at, append(h.told[id], at)
		if m.Session == 0 {
			return []wire.Message{&wire.Attached{Session: id, Cols: m.Cols, Rows: m.Rows}, h.tells(m.N), h.first(id, at)}
		}
		return []wire.Message{&wire.Attached{Session: id, Cols: m.Cols, Rows: m.Rows}, h.first(id, at)}
	case *wire.Detach:
		delete(h.attached, m.Session)
	case *wire.Resize:
		if at := (size{m.Cols, m.Rows}); h.attached[m.Session] != (size{}) {
			h.attached[m.Session], h.told[m.Session] = at, append(h.told[m.Session], at)
			return []wire.Message{h.first(m.Session, at)}
		}
	case *wire.Input:
		if h.attached[m.Session] != (size{}) && m.Event.Text != "" { // a key's or a paste's
			h.typed = append(h.typed, fmt.Sprintf("%d:%s", m.Session, m.Event.Text))
		} else if m.Event.Type == terminal.EventMouse {
			h.pointed = append(h.pointed, fmt.Sprintf("%d %v %v at %d,%d", m.Session, m.Event.MouseBtn, acts[m.Event.MouseAction], m.Event.MouseX, m.Event.MouseY))
		}
	case *wire.Kill:
		g, _ := h.with(m.Session)
		if g == nil {
			return []wire.Message{&wire.Error{Text: "no session to kill", N: m.N}}
		}
		return h.ends(m.N, m.Session)
	case *wire.Change:
		return h.changes(m)
	case *wire.History, *wire.Fetch:
		if h.beside != nil {
			return []wire.Message{h.beside(m)}
		}
	}
	return nil
}

// ends ends sessions, and says so to a client that asked by n
func (h *hub) ends(n uint32, ids ...uint32) (says []wire.Message) {
	for _, id := range ids {
		h.take(id)
		h.unpin(id)
		if h.attached[id] != (size{}) {
			says = append(says, &wire.Exited{Session: id})
		}
		delete(h.attached, id)
	}
	return append([]wire.Message{h.tells(n)}, says...)
}

func (h *hub) unpin(id uint32) {
	if at := slices.Index(h.pins, id); at >= 0 {
		h.pins[at] = 0
	}
}

func (h *hub) changes(m *wire.Change) []wire.Message {
	refuse := func() []wire.Message {
		return []wire.Message{&wire.Error{Text: fmt.Sprintf("%d is gone", m.ID), N: m.N}}
	}
	switch m.Do {
	case wire.GroupName, wire.GroupEnd:
		i := slices.IndexFunc(h.groups, func(g *hubGroup) bool { return g.ID == m.ID })
		if i < 0 {
			return refuse()
		}
		if m.Do == wire.GroupEnd {
			var ids []uint32
			for _, t := range h.groups[i].tabs {
				ids = append(ids, t.top.panes()...)
			}
			return h.ends(m.N, ids...)
		}
		h.groups[i].Name = m.Name
	case wire.TabName, wire.TabMove, wire.TabShow, wire.TabClose, wire.TabRotate, wire.TabLay, wire.TabSync:
		g, i := h.tab(func(t *hubTab) bool { return t.id == m.ID })
		if g == nil {
			return refuse()
		}
		switch t := g.tabs[i]; m.Do {
		case wire.TabName:
			t.name = m.Name
		case wire.TabShow:
			h.show(g, t)
		case wire.TabMove:
			h.move(g, i, m.Place)
		case wire.TabLay:
			if t.top.parts != nil {
				h.lays(t, m.At, m.To)
			}
		case wire.TabSync:
			if m.At != 0 && t.top.parts == nil {
				return refuse()
			}
			t.sync = m.At != 0
		case wire.TabClose:
			return h.ends(m.N, t.top.panes()...)
		case wire.TabRotate:
			ids := t.top.panes()
			at := slices.Index(ids, t.focus)
			now := append(slices.Clone(ids[1:]), ids[0])
			var set func(p *hubPart)
			next := 0
			set = func(p *hubPart) {
				if p.parts == nil {
					p.id = now[next]
					next++
				}
				for _, of := range p.parts {
					set(of)
				}
			}
			set(t.top)
			if t.focus != now[at] {
				t.focus, t.fill = now[at], false
			}
		}
	case wire.PaneFocus, wire.PaneFill, wire.PaneSend, wire.PaneSwap:
		g, i := h.with(m.ID)
		if g == nil {
			return refuse()
		}
		switch t := g.tabs[i]; m.Do {
		case wire.PaneFocus:
			if t.focus != m.ID {
				t.focus, t.fill = m.ID, false
			}
		case wire.PaneFill:
			t.focus, t.fill = m.ID, m.At != 0
		case wire.PaneSend:
			if m.Side == 0 && t.top.parts == nil {
				h.move(g, i, m.Place)
				break
			}
			if h.take(m.ID); m.Side == 0 {
				h.open(m.ID, m.Place)
			} else {
				h.put(m.ID, m.Place)
			}
		case wire.PaneSwap:
			a, j := t.top.in(m.ID)
			b, k := t.top.in(m.To)
			if a == nil || b == nil {
				return refuse()
			}
			a.parts[j].id, b.parts[k].id = m.To, m.ID
		}
	case wire.PanePin:
		if g, _ := h.with(m.ID); g == nil {
			return refuse()
		}
		if h.unpin(m.ID); m.At > 0 {
			h.pins[m.At-1] = m.ID
		}
	case wire.SplitShare:
		var set func(p *hubPart) bool
		set = func(p *hubPart) bool {
			if p.parts != nil && p.id == m.ID {
				for i, of := range p.parts {
					of.share = int(m.Shares[i])
				}
				return true
			}
			return slices.ContainsFunc(p.parts, set)
		}
		if g, _ := h.tab(func(t *hubTab) bool { return set(t.top) }); g == nil {
			return refuse()
		}
	}
	if m.N == 0 {
		return nil // nothing that anyone asked to be told of
	}
	return []wire.Message{h.tells(m.N)}
}

// answers has c be told all that the hub says to what it asks, until it asks nothing more
func (h *hub) answers(c *client) {
	for ms := said(c); len(ms) > 0; ms = said(c) {
		for _, m := range ms {
			for _, answer := range h.takes(m) {
				if err := c.handle(arrives(answer)); err != nil {
					panic(err)
				}
			}
		}
		if !c.done {
			c.draw()
		}
	}
}

// serves is a client of a window or nested in a terminal, w by h, that shows a new hub's first tab
func (h *hub) serves(c *client, a Ask) {
	if err := c.enlist(arrives(h.tells(0)).(*wire.Tree), a); err != nil {
		panic(err)
	}
	h.answers(c)
}
