package client

import (
	"fmt"
	"path"
	"slices"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// What the strip says of pins
const (
	noPins    = "the server is an older alterm that pins no pane: `alterm update`"
	allPinned = "every place has a pane pinned: the menu of the pane gives it one of them"
	unpinned  = "the pane is pinned no more"
)

// pinOf is the place that a pane is pinned at, 0 for none
func (c *client) pinOf(id uint32) int { return slices.Index(c.tree.Pins, id) + 1 }

// pinned is the command that goes to the pane pinned at a place
func pinned(at int) func(*client, *session) {
	return func(c *client, _ *session) {
		if !c.pins() {
			return
		}
		if g, tab := placeOf(&c.tree, c.tree.Pins[at-1]); tab != nil && g.ID != c.group && c.cfg.Off&config.FeatureGroups != 0 {
			c.message, c.owed = fmt.Sprintf("the pane pinned at %d is in another window", at), true
			return
		} else if tab != nil {
			c.goTo(g.ID, tab.ID, c.tree.Pins[at-1])
			return
		}
		c.message, c.owed = fmt.Sprintf("no pane is pinned at %d", at), true
		if by := c.keyOf(config.CommandPin); by != [2]string{} {
			c.message += fmt.Sprintf(": %s%s pins the one with the focus", by[0], by[1])
		}
	}
}

// pin has the pane be pinned at the first place that is free, or no more where it is
func (c *client) pin(s *session) {
	if !c.pins() {
		return
	}
	at := slices.Index(c.tree.Pins, 0) + 1
	switch {
	case c.pinOf(s.id) > 0:
		c.pinsAt(s.id, 0)
	case at == 0:
		c.message, c.owed = allPinned, true
	default:
		c.pinsAt(s.id, at)
	}
}

// pins is whether the server keeps pins, and has the strip say so where it does not
func (c *client) pins() bool {
	if len(c.tree.Pins) == wire.MaxPins {
		return true
	}
	c.message, c.owed = noPins, true
	return false
}

// pinsAt pins a pane at a place, or with 0 at none, and says which key comes back to it
func (c *client) pinsAt(id uint32, at int) {
	c.change(&wire.Change{Do: wire.PanePin, ID: id, Place: wire.Place{At: at}})
	if c.message, c.owed = unpinned, true; at > 0 {
		c.message = fmt.Sprintf("pinned at %d", at)
		if by := c.keyOf(config.CommandPin1 + config.Command(at-1)); by != [2]string{} {
			c.message += fmt.Sprintf(": %s%s comes back here", by[0], by[1])
		}
	}
}

// pinsOf is the menu of the places, each with what is pinned there
func pinsOf(c *client, s *session) (items []item) {
	for i := range wire.MaxPins {
		at, says, id := i+1, "free", uint32(0)
		if i < len(c.tree.Pins) {
			id = c.tree.Pins[i]
		}
		switch p := c.paneOf(id); {
		case id == s.id:
			at, says = 0, "this pane, unpin it"
		case p != nil:
			says = p.Program + " in " + path.Base(shownPath(p.Dir))
		}
		items = append(items, item{says: fmt.Sprintf("%2d  %s", i+1, says), does: config.CommandPin1 + config.Command(i), by: func(c *client, s *session) { c.pinsAt(s.id, at) }})
	}
	return items
}
