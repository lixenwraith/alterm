package client

import (
	"encoding/binary"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// fetches are what a client does with each kind of answer to a Fetch
var fetches = [...]func(*client, *session, *wire.Fetched){
	wire.FetchLink:     (*client).resolved,
	wire.FetchColors:   (*client).recolored,
	wire.FetchClusters: (*client).learned,
	wire.FetchLine:     (*client).lined,
}

// fetched takes what the client asked for beside a session's updates
func (c *client) fetched(m wire.Message) error {
	f := m.(*wire.Fetched)
	if f.Kind == wire.FetchSelection {
		c.selected(f)
	} else if s := c.find(f.Session); s != nil && int(f.Kind) < len(fetches) && fetches[f.Kind] != nil {
		fetches[f.Kind](c, s, f)
	}
	return nil
}

// counted takes how many selections pane id's program set by now, as its updates tell it or, once a
// second at most and shown or not, the tree. What was set before the client came is none of its.
func (c *client) counted(id, n uint32) {
	r := c.record(id)
	switch {
	case r.old || !c.cfg.ProgramCopy:
		r.count, r.copies, r.copied = n, n, [core.Selections]uint32{n, n} // the terminal is given none of them
	case int32(n-r.count) > 0:
		r.count, c.sets, c.owed = n, true, true
	}
}

// askCopies asks for both selections of each pane whose program set one since they were asked for
// last: nothing says which
func (c *client) askCopies() {
	c.sets = false
	for id, r := range c.records {
		if r.count != r.copies && r.asks == 0 {
			r.copies, r.asks = r.count, core.Selections
			for sel := range uint32(core.Selections) {
				c.put(&wire.Fetch{Session: id, Kind: wire.FetchSelection, N: sel})
			}
		}
	}
}

// selected takes a selection a pane's program set, unless it was taken already or set
// before the client came, for the terminal behind the next frame. The next is asked
// for behind it too: a program can set them without end.
func (c *client) selected(f *wire.Fetched) {
	r := c.records[f.Session]
	if r == nil || r.asks == 0 || f.N >= core.Selections {
		return // never asked for
	}
	if r.asks--; int32(f.Set-r.copied[f.N]) > 0 {
		r.copied[f.N], c.offered[f.N], c.offers = f.Set, offered{&f.Data, f.Session}, true
	}
	c.owed, c.sets = true, c.sets || r.count != r.copies
}

// offer hands the terminal the selections programs set since the last frame, and has
// the next mark the tab of each handed on: one that was not leaves its tab as it was
func (c *client) offer() {
	c.offers = false
	for sel, o := range c.offered {
		c.offered[sel] = offered{}
		if o.text == nil || !c.term.Copy(terminal.Selection(sel), *o.text) {
			continue
		}
		if c.holdsText(terminal.Selection(sel), *o.text); c.setBy[sel] != o.by {
			c.setBy[sel], c.owed, c.untold = o.by, true, true
			c.retry.Reset(retryAfter)
		}
	}
}

// nowhere is no cell the pointer is at
var nowhere = [2]int{-1, -1}

// maxURIs bounds the links whose URIs a session keeps, as many as a core holds
const maxURIs = 1024

// notOpened leads what the strip says of a link that did not open
const notOpened = "not opened: "

// plane brings s's extras up to date as u's Apply does its cells. They are kept
// while a row may hold one alone: a session with none pays nothing for them.
func (s *session) plane(u *wire.Update) {
	n, words := int(u.State.Cols)*int(u.State.Rows), (int(u.State.Rows)+63)>>6
	if s.linked = true; len(s.screen.Extras) != n || len(s.pane.Planes) != words {
		s.screen.Extras, s.pane.Planes = slices.Grow(s.screen.Extras[:0], n)[:n], make([]uint64, words)
		clear(s.screen.Extras)
	}
	u.ApplyExtras(s.screen.Extras)
	word := func(m []uint64, i int) uint64 {
		if i < len(m) {
			return m[i]
		}
		return 0
	}
	any, up, by := uint64(0), u.Scrolled>>6, u.Scrolled&63
	planes := s.pane.Planes
	for i := range planes { // the marks go up with their rows
		planes[i] = (word(planes, i+up)>>by|word(planes, i+up+1)<<(64-by))&^word(u.Dirty, i) | word(u.Planes, i)
		any |= planes[i]
	}
	if any == 0 {
		s.screen.Extras = s.screen.Extras[:0]
	}
}

// linkAt is the link under the pointer, the pane it is in, nil for none, and its URI, which is asked
// for once: none where that pane holds it no more and while cells are being selected
func (c *client) linkAt() (s *session, link uint32, uri string) {
	if s = c.paneAt(c.at[0], c.at[1]); s == nil || !s.linked || s.sel != nil && s.sel.drag {
		return nil, 0, ""
	}
	line, on := c.line(s, c.at[1])
	if link = s.screen.Link(view.Spot{Line: line, X: c.at[0] - s.pane.Place.X}); link == 0 || !on {
		return nil, 0, ""
	}
	uri, asked := s.uris[link]
	if !asked {
		c.askURI(s, link)
	}
	if uri == "" {
		return nil, 0, ""
	}
	return s, link, uri
}

// showLink has the frame show the link under the pointer, its URI on the strip, but where
// that says what came of opening it
func (c *client) showLink() {
	s, link, uri := c.linkAt()
	if s != nil && (s != c.lit || link != s.pane.Link) {
		c.message = ""
	}
	if c.lit != nil {
		c.lit.pane.Link = 0
	}
	if c.lit = s; s != nil {
		s.pane.Link = link
	}
	if c.frame.Message = c.message; c.message == "" {
		c.frame.Message = uri
	}
}

// resolved takes the URI of a link asked for
func (c *client) resolved(s *session, f *wire.Fetched) {
	if _, asked := s.uris[f.N]; asked {
		s.uris[f.N], c.owed, c.renames = f.Data, true, true
	}
}

// opens reports whether ev, a press, opens a link: with the settings' modifier
// held, over the one the last frame showed
func (c *client) opens(s *session, ev terminal.Event) bool {
	of, link, _ := c.linkAt()
	return of == s && link == s.pane.Link && c.holds(ev, c.cfg.Links.Modifier)
}

// barred is why uri opens nowhere, "" where it may: it holds a control character,
// be it one of eight bits, or its scheme is not listed; or on Windows it holds a
// space or a quote, since a program there splits its own command line, and rundll32
// not by the rules Go quotes those for
func (c *client) barred(uri string) string {
	for i, r := range uri {
		switch {
		case unicode.IsControl(r), r == utf8.RuneError && uri[i] < 0xa0:
			return "its URI holds a control character"
		case c.windows && (r == ' ' || r == '"'):
			return "its URI holds a space or a quote"
		}
	}
	if !c.cfg.Links.Opens(uri) {
		scheme, _, _ := strings.Cut(uri, ":")
		return scheme + " is not in links.schemes"
	}
	return ""
}

// open runs the settings' opener on uri, its last argument, in a session of its own
// with no terminal. The strip says why uri opens nowhere, or why the opener failed.
func (c *client) open(uri string) {
	if why := c.barred(uri); why != "" {
		c.message, c.owed = notOpened+why, true
		return
	}
	c.spawn(append(slices.Clone(c.cfg.Links.Opener), uri), notOpened+"links.opener: ")
}

// recolor asks for the colors s's program set since its screen's were read, and
// reports whether the frame waits for them, as it does for history's rows
func (c *client) recolor(s *session) bool {
	if int32(s.screen.State.Colors-s.colors) <= 0 {
		return false // read past what the last update counts
	}
	if !s.coloring {
		s.coloring, s.colored = true, time.Now()
		c.put(&wire.Fetch{Session: s.id, Kind: wire.FetchColors})
	}
	return time.Since(s.colored) < rowsWait
}

// recolored takes the colors s's program set, none where it reset them all
func (c *client) recolored(s *session, f *wire.Fetched) {
	if !s.coloring {
		return // never asked for
	}
	s.coloring, s.colors, s.screen.Palette, c.owed = false, f.Set, nil, true
	p, set := new(view.Palette), uint32(0)
	if data := []byte(f.Data); len(data) == 4*len(p) {
		for i := range p {
			p[i] = binary.LittleEndian.Uint32(data[4*i:])
			set |= p[i]
		}
	}
	if set != 0 {
		s.screen.Palette = p
	}
}

// learn asks for the clusters s's program made since its names were read, and
// reports whether the frame waits for them, as it does for colors
func (c *client) learn(s *session) bool {
	if int(s.screen.State.Clusters) <= len(s.screen.Names) {
		return false
	}
	if !s.naming {
		s.naming, s.named = true, time.Now()
		c.put(&wire.Fetch{Session: s.id, Kind: wire.FetchClusters, N: uint32(len(s.screen.Names))})
	}
	return time.Since(s.named) < rowsWait
}

// learned takes the clusters asked for, each a byte of its length and its runes,
// from the first s has not on; the next frame asks for those that did not fit
func (c *client) learned(s *session, f *wire.Fetched) {
	if !s.naming || int(f.N) != len(s.screen.Names) {
		return // never asked for
	}
	s.naming, c.owed, c.renames = false, true, true
	for d := f.Data; len(d) > 0 && len(d) > int(d[0]) && len(s.screen.Names) < core.ClusterMost; d = d[1+int(d[0]):] {
		s.screen.Names = append(s.screen.Names, d[1:1+int(d[0])])
	}
}

// rename has the terminal name the clusters and the links of the panes shown. Sessions number theirs
// alike: those of one, alone in the frame or the first with any, are as they are, and each other's
// have numbers of their own from the last down, its clusters by their runes. What the terminal has
// otherwise is named again, and what no pane shown has is named nothing.
func (c *client) rename() {
	c.renames = false
	of := c.clustered
	if of == nil || !of.shown || len(c.panes) > 1 && len(of.screen.Names) == 0 && len(of.uris) == 0 {
		of = c.focus
		for _, s := range c.panes {
			if len(of.screen.Names) == 0 && len(of.uris) == 0 {
				of = s
			}
		}
	}
	c.clustered, of.screen.Numbers, of.screen.Links = of, nil, nil
	names := of.screen.Names
	for k := range max(len(names), len(c.clusters)) {
		want := ""
		if k < len(names) {
			want = names[k]
		}
		if k == len(c.clusters) {
			c.clusters = append(c.clusters, "")
		}
		if c.clusters[k] != want {
			c.clusters[k] = want
			c.term.SetCluster(core.ClusterFirst+rune(k), want)
		}
	}
	c.clusters = c.clusters[:len(names)]
	was, links := c.others, make(map[uint32]string, len(of.uris))
	for n, uri := range of.uris {
		links[n] = uri
	}
	taken := make(map[rune]bool, len(was))
	for runes, n := range was {
		if taken[n] = int(n-core.ClusterFirst) >= len(names); !taken[n] {
			delete(was, runes)
		}
	}
	next, others := core.ClusterFirst+rune(core.ClusterMost), map[string]rune(nil)
	for _, s := range c.panes {
		if s == of {
			continue
		}
		numbers := s.screen.Numbers
		for _, runes := range s.screen.Names[len(numbers):] {
			n, named := others[runes]
			if n0, had := was[runes]; !named && had {
				n = n0
			} else if !named {
				for next--; taken[next]; next-- {
				}
				if n = next; int(n-core.ClusterFirst) < len(names) {
					n = utf8.RuneError // none is left
				} else {
					c.term.SetCluster(n, runes)
				}
			}
			numbers = append(numbers, n)
		}
		if len(numbers) != len(s.screen.Numbers) {
			s.screen.Numbers = numbers
			s.pane.Damage(nil, 1)
		}
		for k, runes := range s.screen.Names {
			if others == nil {
				others = make(map[string]rune)
			}
			others[runes] = numbers[k]
		}
		if s.screen.Links == nil && len(s.uris) > 0 {
			s.screen.Links = make(map[uint32]uint32, len(s.uris))
		}
		for n, uri := range s.uris {
			if s.screen.Links[n] == 0 {
				c.linkNext--
				s.screen.Links[n] = c.linkNext
			}
			links[s.screen.Links[n]] = uri
		}
	}
	for runes, n := range was {
		if _, kept := others[runes]; !kept {
			c.term.SetCluster(n, "")
		}
	}
	c.others = others
	for n, uri := range c.links {
		if links[n] != uri {
			c.link(n, "")
		}
	}
	for n, uri := range links {
		c.link(n, uri)
	}
}

// link has the terminal name link n uri, "" for nothing, where it names it
// otherwise: nested alone, as a window's links are alterm's to show
func (c *client) link(n uint32, uri string) {
	if c.desktop != nil || c.links[n] == uri {
		return
	}
	if c.links == nil {
		c.links = make(map[uint32]string)
	}
	if c.term.SetLink(n, uri); uri == "" {
		delete(c.links, n)
	} else {
		c.links[n] = uri
	}
}

// resolve asks for the URI of each link extras hold that s has not asked for, for
// the terminal to show nested
func (c *client) resolve(s *session, extras []core.Extra) {
	last := uint32(0)
	for i := range extras {
		if n := extras[i].Link; n != last {
			if _, asked := s.uris[n]; n != 0 && !asked {
				c.askURI(s, n)
			}
			last = n
		}
	}
}

// askURI asks for the URI of s's link n, once: it is "" until its answer
func (c *client) askURI(s *session, n uint32) {
	if s.uris == nil || len(s.uris) == maxURIs {
		s.uris, s.screen.Links = make(map[uint32]string), nil
	}
	s.uris[n], c.renames = "", true
	c.put(&wire.Fetch{Session: s.id, Kind: wire.FetchLink, N: n})
}
