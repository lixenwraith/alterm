package client

import (
	"encoding/binary"
	"os/exec"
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
	wire.FetchLink:      (*client).resolved,
	wire.FetchSelection: (*client).selected,
	wire.FetchColors:    (*client).recolored,
	wire.FetchClusters:  (*client).learned,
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
// before s was attached, for the terminal behind the next frame. The next is asked
// for behind it too: a program can set them without end.
func (c *client) selected(s *session, f *wire.Fetched) {
	if s.asks == 0 || f.N >= core.Selections {
		return // never asked for
	}
	if s.asks--; int32(f.Set-s.copied[f.N]) > 0 {
		s.copied[f.N], c.offered[f.N], c.offers = f.Set, offered{&f.Data, s.id}, true
	}
	c.owed = true
}

// offer hands the terminal the selections programs set since the last frame, and has
// the next mark the tab of each handed on: one that was not leaves its tab as it was
func (c *client) offer() {
	c.offers = false
	for sel, o := range c.offered {
		c.offered[sel] = offered{}
		if o.text != nil && c.term.Copy(terminal.Selection(sel), *o.text) && c.setBy[sel] != o.by {
			c.setBy[sel], c.owed = o.by, true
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
	if s.linked = true; len(s.screen.Extras) != n || len(s.planes) != words {
		s.screen.Extras, s.planes = slices.Grow(s.screen.Extras[:0], n)[:n], make([]uint64, words)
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
	for i := range s.planes { // the marks go up with their rows
		s.planes[i] = (word(s.planes, i+up)>>by|word(s.planes, i+up+1)<<(64-by))&^word(u.Dirty, i) | word(u.Planes, i)
		any |= s.planes[i]
	}
	if any == 0 {
		s.screen.Extras = s.screen.Extras[:0]
	}
}

// under is the link under the pointer and its URI, which is asked for once: none
// where s holds it no more and while cells are being selected
func (c *client) under(s *session) (link uint32, uri string) {
	if !s.linked || c.sel != nil && c.sel.drag || c.at[1] >= c.view.H-1 {
		return 0, ""
	}
	link = s.screen.Link(view.Spot{Line: s.screen.Top() - int64(s.screen.Back) + int64(c.at[1]), X: c.at[0]})
	if link == 0 {
		return 0, ""
	}
	uri, asked := s.uris[link]
	if !asked {
		c.askURI(s, link)
	}
	if uri == "" {
		return 0, ""
	}
	return link, uri
}

// showLink has f show the link under the pointer, its URI on the strip, but where
// that says what came of opening it
func (c *client) showLink(s *session, f *view.Frame) {
	link, uri := c.under(s)
	if link != 0 && link != f.Link {
		c.message = ""
	}
	if f.Link, f.Message = link, c.message; c.message == "" {
		f.Message = uri
	}
}

// resolved takes the URI of a link asked for
func (c *client) resolved(s *session, f *wire.Fetched) {
	if _, asked := s.uris[f.N]; asked {
		if s.uris[f.N], c.owed = f.Data, true; s == c.clustered {
			c.link(f.N, f.Data)
		}
	}
}

// opens reports whether ev, a press, opens a link: with the settings' modifier
// held, over the one the last frame showed
func (c *client) opens(s *session, ev terminal.Event) bool {
	link, _ := c.under(s)
	return link != 0 && link == c.frame.Link && c.holds(ev, c.cfg.Links.Modifier)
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
		return "links.schemes has no " + scheme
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
	links := &c.cfg.Links
	cmd := exec.Command(links.Opener[0], append(slices.Clone(links.Opener[1:]), uri)...)
	cmd.SysProcAttr = detached()
	go func() {
		if err := cmd.Run(); err != nil {
			select {
			case c.failed <- err:
			default: // one is on its way to the strip
			}
		}
	}()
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
	s.naming, c.owed = false, true
	for d := f.Data; len(d) > 0 && len(d) > int(d[0]) && len(s.screen.Names) < core.ClusterMost; d = d[1+int(d[0]):] {
		s.screen.Names = append(s.screen.Names, d[1:1+int(d[0])])
	}
}

// rename has the terminal name its clusters and links as s's are, the session
// shown: sessions number theirs alike, so what another named otherwise is named
// again, and what s has not is named nothing
func (c *client) rename(s *session) {
	var names []string
	var uris map[uint32]string
	if s != nil {
		names, uris = s.screen.Names, s.uris
	}
	if s != c.clustered {
		for n, uri := range c.links {
			if uris[n] != uri {
				c.link(n, "")
			}
		}
		for n, uri := range uris {
			c.link(n, uri)
		}
	}
	c.clustered = s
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
		s.uris = make(map[uint32]string)
	}
	s.uris[n] = ""
	c.put(&wire.Fetch{Session: s.id, Kind: wire.FetchLink, N: n})
}
