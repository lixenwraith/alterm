package client

import (
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// fetches are what a client does with each kind of answer to a Fetch
var fetches = [...]func(*client, *session, *wire.Fetched){
	wire.FetchSelection: (*client).selected,
}

// fetched takes what the client asked for beside a session's updates
func (c *client) fetched(m wire.Message) error {
	f := m.(*wire.Fetched)
	if i := c.find(f.Session); i >= 0 && int(f.Kind) < len(fetches) && fetches[f.Kind] != nil {
		fetches[f.Kind](c, c.sessions[i], f)
	}
	return nil
}

// askCopies asks for both selections of s: its program set one, and nothing says which
func (c *client) askCopies(s *session) {
	s.copies, s.asks = s.screen.State.Copies, core.Selections
	for sel := range uint32(core.Selections) {
		c.put(&wire.Fetch{Session: s.id, Kind: wire.FetchSelection, N: sel})
	}
}

// selected takes a selection s's program set, unless it was taken already or set
// before s was attached, for the terminal behind the next frame, which marks s's
// tab. The next is asked for behind it too: a program can set them without end.
func (c *client) selected(s *session, f *wire.Fetched) {
	if s.asks == 0 || f.N >= core.Selections {
		return // never asked for
	}
	if s.asks--; int32(f.Set-s.copied[f.N]) > 0 {
		if s.copied[f.N] = f.Set; c.fits(f.Data) {
			c.offered[f.N], c.setBy[f.N] = &f.Data, s.id
		}
	}
	c.owed = true
}

// offer hands the terminal the selections programs set since the last frame
func (c *client) offer() {
	for sel, text := range c.offered {
		if text != nil {
			c.offered[sel] = nil
			c.term.Copy(terminal.Selection(sel), *text)
		}
	}
}
