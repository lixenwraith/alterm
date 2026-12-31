//go:build linux || freebsd

package server

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/lixenwraith/alterm/wire"
)

// tree is the groups, their tabs and the panes of those, each by its session's number, as the
// clients that read it are told. Rev counts its changes, and whatever one changed keeps its
// count: a client is owed what has a later one than the last it was told.
type tree struct {
	Rev, Order        uint64 // the changes, and the last that moved or ended a group
	Last              uint32 // the group a client showed last
	Group, Tab, Split uint32 // the last number of each
	Groups            []*group
	Pins              [wire.MaxPins]uint32 // the pane pinned at each place, 0 for none
	pinned            uint64               // the last change of those, which no hand-over nor a file has
}

type group struct {
	ID, Shown, Before uint32
	Name              string
	Rev               uint64
	Tabs              []*tab
}

type tab struct {
	wire.Tab
	Rev    uint64
	typist *conn // the client that typed in it last, whose sizes its sessions take
	sync   bool  // what is typed in one of its panes is typed in each: no hand-over, nor a file, has it
}

func gone(what string, id uint32) error { return fmt.Errorf("no %s %d", what, id) }

// group is where the group numbered id is, -1 where there is none
func (t *tree) group(id uint32) int {
	return slices.IndexFunc(t.Groups, func(g *group) bool { return g.ID == id })
}

// tab is the group of the tab that is reports, and where that is in it, nil where none is
func (t *tree) tab(is func(*tab) bool) (*group, int) {
	for _, g := range t.Groups {
		if i := slices.IndexFunc(g.Tabs, is); i >= 0 {
			return g, i
		}
	}
	return nil, -1
}

// part is the tab that has pane id, or the split numbered so, and where that is among its
// parts, nil where none has
func (t *tree) part(id uint32, split bool) (tb *tab, i int) {
	t.tab(func(of *tab) bool {
		if i = slices.IndexFunc(of.Parts, func(p wire.Part) bool { return p.ID == id && p.Of > 0 == split }); i >= 0 {
			tb = of
		}
		return i >= 0
	})
	return tb, i
}

// pane is the group and the tab pane id is in, nil where it is in none
func (t *tree) pane(id uint32) (*group, *tab) {
	tb, _ := t.part(id, false)
	g, _ := t.tab(func(of *tab) bool { return of == tb })
	return g, tb
}

// since is what a client is owed that was told of the changes as far as rev
func (t *tree) since(rev uint64) *wire.Tree {
	m := &wire.Tree{Last: t.Last}
	for _, g := range t.Groups {
		m.Order = append(m.Order, g.ID)
		of := wire.Group{ID: g.ID, Shown: g.Shown, Before: g.Before, Name: g.Name}
		for _, tb := range g.Tabs {
			if of.Tabs = append(of.Tabs, tb.ID); tb.Rev > rev {
				m.Tabs = append(m.Tabs, tb.Tab)
			}
		}
		if g.Rev > rev {
			m.Groups = append(m.Groups, of)
		}
	}
	return m
}

// does is what a Change does, to one of the four things there are: to the group at i, to the
// tab at i of g, or to the pane or the split at i of tb. It is done whole or refused with
// nothing done. The sessions of what a group's or a tab's took away are to be ended.
type does struct {
	group func(t *tree, i int, m *wire.Change) (ends []uint32, err error)
	tab   func(t *tree, g *group, i int, m *wire.Change) (ends []uint32, err error)
	pane  func(t *tree, tb *tab, i int, m *wire.Change) error
	split func(t *tree, tb *tab, i int, m *wire.Change) error
}

var changes = [...]does{
	wire.GroupName: {group: (*tree).nameGroup}, wire.GroupMove: {group: (*tree).moveGroup}, wire.GroupEnd: {group: (*tree).endGroup},
	wire.TabName: {tab: (*tree).nameTab}, wire.TabMove: {tab: (*tree).moveTab}, wire.TabShow: {tab: (*tree).showTab},
	wire.TabClose: {tab: (*tree).closeTab}, wire.TabRotate: {tab: (*tree).rotate}, wire.TabLay: {tab: (*tree).layTab}, wire.TabSync: {tab: (*tree).syncTab},
	wire.PaneFocus: {pane: (*tree).focusPane}, wire.PaneFill: {pane: (*tree).fill}, wire.PaneSwap: {pane: (*tree).swap}, wire.PaneSend: {pane: (*tree).send},
	wire.PanePin:    {pane: (*tree).pin},
	wire.SplitShare: {split: (*tree).share},
}

// of is the tab that m changes, nil where that is gone or m is a group's
func (t *tree) of(m *wire.Change) (tb *tab) {
	if int(m.Do) < len(changes) {
		if does := &changes[m.Do]; does.pane != nil || does.split != nil {
			tb, _ = t.part(m.ID, does.split != nil)
		} else if g, i := t.tab(func(tb *tab) bool { return tb.ID == m.ID }); g != nil && does.tab != nil {
			tb = g.Tabs[i]
		}
	}
	return tb
}

// change does m, and returns the sessions that ends
func (t *tree) change(m *wire.Change) ([]uint32, error) {
	if int(m.Do) >= len(changes) {
		return nil, fmt.Errorf("no change is numbered %d", m.Do)
	}
	t.Rev++
	switch does := &changes[m.Do]; {
	case does.group != nil:
		if i := t.group(m.ID); i >= 0 {
			ends, err := does.group(t, i, m)
			t.unpin(ends...)
			return ends, err
		}
		return nil, gone("group", m.ID)
	case does.tab != nil:
		if g, i := t.tab(func(tb *tab) bool { return tb.ID == m.ID }); g != nil {
			ends, err := does.tab(t, g, i, m)
			t.unpin(ends...)
			return ends, err
		}
		return nil, gone("tab", m.ID)
	case does.pane != nil:
		if tb, i := t.part(m.ID, false); tb != nil {
			return nil, does.pane(t, tb, i, m)
		}
		return nil, gone("pane", m.ID)
	case does.split != nil:
		if tb, i := t.part(m.ID, true); tb != nil {
			return nil, does.split(t, tb, i, m)
		}
		return nil, gone("split", m.ID)
	}
	return nil, fmt.Errorf("no change is numbered %d", m.Do)
}

// put is all with one more at place at, from 1, or as the last with 0 or past the end
func put[T any](all []T, one T, at int) []T {
	if at < 1 || at > len(all) {
		at = len(all) + 1
	}
	return slices.Insert(all, at-1, one)
}

func (t *tree) named(name string) int {
	return slices.IndexFunc(t.Groups, func(g *group) bool { return g.Name == name })
}

func (t *tree) nameGroup(i int, m *wire.Change) ([]uint32, error) {
	switch j := t.named(m.Name); {
	case m.Name == "":
		return nil, errors.New("a group has a name")
	case j >= 0 && j != i:
		return nil, fmt.Errorf("another group is named %s", m.Name)
	}
	t.Groups[i].Name, t.Groups[i].Rev = m.Name, t.Rev
	return nil, nil
}

func (t *tree) moveGroup(i int, m *wire.Change) ([]uint32, error) {
	g := t.Groups[i]
	t.Groups, t.Order = put(slices.Delete(t.Groups, i, i+1), g, m.At), t.Rev
	return nil, nil
}

func (t *tree) endGroup(i int, _ *wire.Change) (ends []uint32, _ error) {
	for _, tb := range t.Groups[i].Tabs {
		ends = append(ends, tb.panes()...)
	}
	if t.Last == t.Groups[i].ID {
		t.Last = 0
	}
	t.Groups, t.Order = slices.Delete(t.Groups, i, i+1), t.Rev
	return ends, nil
}

func (t *tree) nameTab(g *group, i int, m *wire.Change) ([]uint32, error) {
	g.Tabs[i].Name, g.Tabs[i].Rev = m.Name, t.Rev
	return nil, nil
}

func (t *tree) moveTab(g *group, i int, m *wire.Change) ([]uint32, error) {
	to, err := t.home(m.Place)
	if err != nil {
		return nil, err
	}
	tb := g.Tabs[i]
	if to == g {
		g.Tabs, g.Rev = put(slices.Delete(g.Tabs, i, i+1), tb, m.At), t.Rev
		return nil, nil
	}
	t.unlist(g, i)
	to.Tabs, to.Rev = put(to.Tabs, tb, m.At), t.Rev
	t.show(to, tb)
	return nil, nil
}

func (t *tree) showTab(g *group, i int, _ *wire.Change) ([]uint32, error) {
	t.show(g, g.Tabs[i])
	return nil, nil
}

func (t *tree) closeTab(g *group, i int, _ *wire.Change) ([]uint32, error) {
	ends := g.Tabs[i].panes()
	t.unlist(g, i)
	return ends, nil
}

// rotate moves each pane to the place after its own, or back to the one before, round the
// tab's end. The focus stays at its place, with the pane that comes there.
func (t *tree) rotate(g *group, i int, m *wire.Change) ([]uint32, error) {
	tb := g.Tabs[i]
	was, by, k, focus := tb.panes(), 1, 0, 0
	if m.At != 0 {
		by = len(was) - 1
	}
	for j := range tb.Parts {
		if p := &tb.Parts[j]; p.Of == 0 {
			if p.ID == tb.Focus {
				focus = j
			}
			p.ID = was[(k+len(was)-by)%len(was)]
			k++
		}
	}
	tb.Rev = t.Rev
	t.focus(tb, tb.Parts[focus].ID)
	return nil, nil
}

// layouts are the parts of a tab of panes ids, by the layout: the first is the one LayMain gives its half
var layouts = [...]func(t *tree, ids []uint32) []wire.Part{
	wire.LayBeside: func(t *tree, ids []uint32) []wire.Part { return t.evenly(false, each(ids)...) },
	wire.LayBelow:  func(t *tree, ids []uint32) []wire.Part { return t.evenly(true, each(ids)...) },
	wire.LayTiled: func(t *tree, ids []uint32) []wire.Part {
		rows, cols := 1, 1
		for rows*cols < len(ids) {
			if rows++; rows*cols < len(ids) {
				cols++
			}
		}
		var of [][]wire.Part
		for row := range slices.Chunk(ids, cols) {
			of = append(of, t.evenly(false, each(row)...))
		}
		return t.evenly(true, of...)
	},
	wire.LayMain: func(t *tree, ids []uint32) []wire.Part {
		return t.evenly(false, append(each(ids[:1]), t.evenly(true, each(ids[1:])...))...)
	},
}

// each is a part of each pane
func each(ids []uint32) (parts [][]wire.Part) {
	for _, id := range ids {
		parts = append(parts, []wire.Part{{ID: id}})
	}
	return parts
}

// evenly is a split of parts of a like share each, or the one there is
func (t *tree) evenly(down bool, of ...[]wire.Part) []wire.Part {
	if len(of) == 1 {
		return of[0]
	}
	t.Split++
	parts := []wire.Part{{ID: t.Split, Of: uint16(len(of)), Down: down}}
	for k, part := range of {
		part[0].Share = uint16((k+1)*wire.Whole/len(of) - k*wire.Whole/len(of))
		parts = append(parts, part...)
	}
	return parts
}

// layTab has a tab's panes lie by a layout, in the order they have, each shown and the focus where
// it is: with LayMain the one that To names is ahead of the rest
func (t *tree) layTab(g *group, i int, m *wire.Change) ([]uint32, error) {
	tb := g.Tabs[i]
	ids := tb.panes()
	if m.At < 1 || m.At >= len(layouts) {
		return nil, fmt.Errorf("no layout is numbered %d", m.At)
	}
	if m.At == wire.LayMain {
		k := slices.Index(ids, m.To)
		if k < 0 {
			return nil, fmt.Errorf("tab %d has no pane %d", tb.ID, m.To)
		}
		ids = slices.Insert(slices.Delete(ids, k, k+1), 0, m.To)
	}
	if len(ids) > 1 {
		tb.Parts, tb.Fill, tb.Rev = layouts[m.At](t, ids), false, t.Rev
	}
	return nil, nil
}

func (t *tree) syncTab(g *group, i int, m *wire.Change) ([]uint32, error) {
	tb := g.Tabs[i]
	if m.At != 0 && len(tb.Parts) == 1 {
		return nil, fmt.Errorf("tab %d has one pane, and no other to type in", tb.ID)
	}
	tb.sync = m.At != 0
	return nil, nil
}

func (t *tree) focusPane(tb *tab, _ int, m *wire.Change) error {
	t.focus(tb, m.ID)
	return nil
}

// fill has a pane take the focus and all of its tab's room, or, that pane, no more
func (t *tree) fill(tb *tab, _ int, m *wire.Change) error {
	fill := m.At != 0 && len(tb.Parts) > 1
	if fill {
		t.focus(tb, m.ID)
	}
	if tb.Focus == m.ID && tb.Fill != fill {
		tb.Fill, tb.Rev = fill, t.Rev
	}
	return nil
}

// pin has a pane be pinned at a place, and no more at the one it was, whatever was there, or at none
func (t *tree) pin(_ *tab, _ int, m *wire.Change) error {
	if m.At < 0 || m.At > len(t.Pins) {
		return fmt.Errorf("no pane is pinned at %d", m.At)
	}
	if t.unpin(m.ID); m.At > 0 {
		t.Pins[m.At-1], t.pinned = m.ID, t.Rev
	}
	return nil
}

func (t *tree) unpin(ids ...uint32) {
	for i, id := range t.Pins {
		if id != 0 && slices.Contains(ids, id) {
			t.Pins[i], t.pinned = 0, t.Rev
		}
	}
}

// swap has two panes change places. In one tab the focus stays with its pane, and of two each
// has its focus at the place it had it.
func (t *tree) swap(tb *tab, i int, m *wire.Change) error {
	to, j := t.part(m.To, false)
	if to == nil {
		return gone("pane", m.To)
	}
	tb.Parts[i].ID, to.Parts[j].ID = m.To, m.ID
	if tb.Rev, to.Rev = t.Rev, t.Rev; tb == to {
		return nil
	}
	if tb.Focus == m.ID {
		t.focus(tb, m.To)
	}
	if to.Focus == m.To {
		t.focus(to, m.ID)
	}
	return nil
}

// send has a pane leave its place for another. One that has its tab to itself goes to a tab
// of its own with that.
func (t *tree) send(tb *tab, i int, m *wire.Change) error {
	if m.Side == 0 {
		if len(tb.Parts) == 1 {
			g, i := t.tab(func(of *tab) bool { return of == tb })
			_, err := t.moveTab(g, i, m)
			return err
		}
		to, err := t.home(m.Place)
		if err == nil {
			t.leave(tb, i)
			t.open(to, m.ID, m.At)
		}
		return err
	}
	to, j := t.part(m.To, false)
	switch {
	case to == nil:
		return gone("pane", m.To)
	case m.To == m.ID:
		return errors.New("a pane has no place beside itself")
	}
	parts := to.Parts
	if to == tb {
		parts, _ = without(parts, i)
		j = slices.IndexFunc(parts, func(p wire.Part) bool { return p.ID == m.To && p.Of == 0 })
	}
	parts, err := beside(parts, j, m.Side, m.ID, t.Split+1)
	if err != nil {
		return err
	}
	if to != tb {
		t.leave(tb, i)
	}
	t.join(to, parts, m.ID)
	return nil
}

func (t *tree) share(tb *tab, i int, m *wire.Change) error {
	sum := 0
	for _, s := range m.Shares {
		sum += int(s)
	}
	if of := int(tb.Parts[i].Of); len(m.Shares) != of || sum != wire.Whole || slices.Contains(m.Shares, 0) {
		return fmt.Errorf("split %d takes %d shares, of 1 at least and %d in all", m.ID, of, wire.Whole)
	}
	j := i + 1
	for _, s := range m.Shares {
		tb.Parts[j].Share = s
		j = past(tb.Parts, j)
	}
	tb.Rev = t.Rev
	return nil
}

// takes is why no pane can go to p, nil where one can
func (t *tree) takes(p wire.Place) error {
	if p.Side == 0 {
		if p.To != 0 && t.group(p.To) < 0 {
			return gone("group", p.To)
		}
		return nil
	}
	tb, i := t.part(p.To, false)
	if tb == nil {
		return gone("pane", p.To)
	}
	_, err := beside(tb.Parts, i, p.Side, 0, 0)
	return err
}

// plant puts pane id, which is in no tab, at p
func (t *tree) plant(id uint32, p wire.Place) error {
	if err := t.takes(p); err != nil {
		return err
	}
	t.Rev++
	if p.Side == 0 {
		to, _ := t.home(p)
		t.open(to, id, p.At)
		return nil
	}
	tb, i := t.part(p.To, false)
	parts, _ := beside(tb.Parts, i, p.Side, id, t.Split+1)
	t.join(tb, parts, id)
	return nil
}

// sow is plant with no one to see it: the tab has its focus, and the group shows its tab, as they
// were ahead of it, where there were any
func (t *tree) sow(id uint32, p wire.Place) error {
	i := t.named(cmp.Or(p.Name, wire.MainGroup))
	if p.To != 0 {
		i = t.group(p.To)
	}
	var g *group
	var tb *tab
	if p.Side != 0 {
		g, tb = t.pane(p.To)
	} else if i >= 0 {
		g = t.Groups[i]
	}
	var shows group
	var has wire.Tab
	if g != nil {
		shows = *g
	}
	if tb != nil {
		has = tb.Tab
	}
	err := t.plant(id, p)
	if g != nil {
		g.Shown, g.Before = shows.Shown, shows.Before
	}
	if tb != nil {
		tb.Focus, tb.Fill = has.Focus, has.Fill
	}
	return err
}

// close takes pane id out of the tab it is in, which it returns, nil where that is none
func (t *tree) close(id uint32) *tab {
	tb, i := t.part(id, false)
	if tb != nil {
		t.Rev++
		t.leave(tb, i)
		t.unpin(id)
	}
	return tb
}

// home is the group a tab goes to, made where it is named and there is none
func (t *tree) home(p wire.Place) (*group, error) {
	if p.Side != 0 {
		return nil, errors.New("a tab has no place beside a pane")
	}
	if p.To != 0 {
		if i := t.group(p.To); i >= 0 {
			return t.Groups[i], nil
		}
		return nil, gone("group", p.To)
	}
	name := cmp.Or(p.Name, wire.MainGroup)
	if i := t.named(name); i >= 0 {
		return t.Groups[i], nil
	}
	t.Group++
	g := &group{ID: t.Group, Name: name}
	t.Groups = append(t.Groups, g)
	return g, nil
}

// open makes a tab of to's of pane id
func (t *tree) open(to *group, id uint32, at int) {
	t.Tab++
	tb := &tab{Tab: wire.Tab{ID: t.Tab, Focus: id, Parts: []wire.Part{{ID: id}}}, Rev: t.Rev}
	to.Tabs, to.Rev = put(to.Tabs, tb, at), t.Rev
	t.show(to, tb)
}

// join has tb be parts, pane id new among them
func (t *tree) join(tb *tab, parts []wire.Part, id uint32) {
	t.Split++ // where no split was made its number is passed over
	tb.Parts, tb.Rev = parts, t.Rev
	t.focus(tb, id)
	g, _ := t.tab(func(of *tab) bool { return of == tb })
	t.show(g, tb)
}

func (t *tree) focus(tb *tab, id uint32) {
	if tb.Focus != id {
		tb.Focus, tb.Fill, tb.Rev = id, false, t.Rev
	}
}

func (t *tree) show(g *group, tb *tab) {
	if g.Shown != tb.ID {
		g.Shown, g.Before, g.Rev = tb.ID, g.Shown, t.Rev
	}
}

// unlist takes the tab at i out of g, which ends with its last. Where that was the one
// shown the one before it is, or else the one that comes to its place.
func (t *tree) unlist(g *group, i int) {
	id := g.Tabs[i].ID
	if g.Tabs, g.Rev = slices.Delete(g.Tabs, i, i+1), t.Rev; len(g.Tabs) == 0 {
		t.endGroup(t.group(g.ID), nil)
		return
	}
	if g.Before == id {
		g.Before = 0
	}
	if g.Shown == id {
		g.Shown, g.Before = cmp.Or(g.Before, g.Tabs[min(i, len(g.Tabs)-1)].ID), 0
	}
}

// leave has the pane at i leave tb, which closes with its last
func (t *tree) leave(tb *tab, i int) {
	if len(tb.Parts) == 1 {
		t.unlist(t.tab(func(of *tab) bool { return of == tb }))
		return
	}
	id, heir := tb.Parts[i].ID, uint32(0)
	if tb.Parts, heir = without(tb.Parts, i); tb.Focus == id {
		t.focus(tb, heir)
	}
	if tb.Rev = t.Rev; len(tb.Parts) == 1 {
		tb.Fill, tb.sync = false, false
	}
}

// panes are the sessions of tb, in the order of its parts
func (tb *tab) panes() (ids []uint32) {
	for _, p := range tb.Parts {
		if p.Of == 0 {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// past is where the parts go on behind the one at i and all that is in it
func past(parts []wire.Part, i int) int {
	for left := 1; left > 0; i++ {
		left += int(parts[i].Of) - 1
	}
	return i
}

// above is where the split is that the part at i is one of, -1 for a tab's first
func above(parts []wire.Part, i int) int {
	up := i - 1
	for up >= 0 && past(parts, up) <= i {
		up--
	}
	return up
}

// beside is parts with pane id on a side of the one at i, with half its share: in the split
// that one is in where it goes that way, else in one of the two, numbered split
func beside(parts []wire.Part, i int, side uint8, id, split uint32) ([]wire.Part, error) {
	if side > wire.SideBelow {
		return nil, fmt.Errorf("a pane has no side %d", side)
	}
	panes := 0
	for _, p := range parts {
		if p.Of == 0 {
			panes++
		}
	}
	down, first, up, p := side >= wire.SideAbove, side == wire.SideLeft || side == wire.SideAbove, above(parts, i), parts[i]
	along := up >= 0 && parts[up].Down == down
	if panes >= wire.MaxPanes || along && p.Share < 2 {
		return nil, errors.New("there is no room for another pane beside it")
	}
	parts = slices.Clone(parts)
	if along {
		half := wire.Part{ID: id, Share: p.Share / 2}
		parts[up].Of++
		if parts[i].Share -= half.Share; !first {
			i++
		}
		return slices.Insert(parts, i, half), nil
	}
	of := []wire.Part{{ID: split, Share: p.Share, Of: 2, Down: down}, {ID: p.ID, Share: wire.Whole / 2}, {ID: id, Share: wire.Whole / 2}}
	if first {
		of[1], of[2] = of[2], of[1]
	}
	return slices.Replace(parts, i, i+1, of...), nil
}

// without is parts less the pane at i, whose share the part before it has, or the first's the
// one after, and the pane beside it there. A split left with one part is that part.
func without(parts []wire.Part, i int) (_ []wire.Part, heir uint32) {
	parts = slices.Clone(parts)
	up, to, next := above(parts, i), i+1, i+1
	for j := up + 1; j < i; j = past(parts, j) {
		to, next = j, i-1 // a part ends in a pane
	}
	for parts[next].Of > 0 {
		next++
	}
	heir = parts[next].ID
	parts[to].Share += parts[i].Share
	parts = slices.Delete(parts, i, i+1)
	if parts[up].Of--; parts[up].Of == 1 {
		parts[up+1].Share = parts[up].Share
		parts = lifted(slices.Delete(parts, up, up+1), up)
	}
	return parts, heir
}

// lifted is parts with those of the split at i in the split that it is in, where both go the
// same way and each is left a share
func lifted(parts []wire.Part, i int) []wire.Part {
	up, of := above(parts, i), parts[i]
	if up < 0 || of.Of == 0 || parts[up].Down != of.Down {
		return parts
	}
	sum, was, j := 0, 0, i+1
	out := slices.Clone(parts)
	for range of.Of {
		sum += int(parts[j].Share)
		at := sum * int(of.Share) / wire.Whole
		if at == was {
			return parts
		}
		out[j].Share, was = uint16(at-was), at
		j = past(parts, j)
	}
	out[up].Of += of.Of - 1
	return slices.Delete(out, i, i+1)
}
