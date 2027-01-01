package client

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// errand is a command of the command line's that acts on a pane: its connection, which shows
// nothing, the server's tree as far as it was told of that, the sessions as they were when it asked
// last, the cells each tab had as it came, and the last of its changes by its number
type errand struct {
	conn     net.Conn
	r        *reader
	tree     wire.Tree
	sessions []wire.Session
	areas    map[uint32]size
	n        uint32
}

// How long a script waits for a shell to read a line, how often it looks, and how much it types at a time
const (
	promptMost = 10 * time.Second
	promptStep = 20 * time.Millisecond
	typeBytes  = 64 << 10
)

// unsized is the cells of a tab where no session tells of any
var unsized = size{80, 24}

// errOlder is of a server from before there was what a script asks
var errOlder = errors.New("the server is an older alterm: `alterm update` puts this one in its place, its sessions kept")

// enter connects a script to the server, one started where start is set and none runs
func enter(cfg config.Config, start bool) (*errand, error) {
	conn, r, err := connect(start, cfg)
	if err != nil {
		return nil, err
	}
	s := &errand{conn: conn, r: r, areas: map[uint32]size{}}
	if _, err = s.ask(ofType(wire.TypeTree), &wire.Watch{Script: true}); err == nil {
		err = s.asks()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	for i := range s.tree.Tabs {
		s.areas[s.tree.Tabs[i].ID] = s.area(&s.tree.Tabs[i])
	}
	return s, nil
}

// errandAt is a script at a pane, with the group and the tab that have it
func errandAt(cfg config.Config, pane uint32) (*errand, *wire.Group, *wire.Tab, error) {
	s, err := enter(cfg, false)
	if err != nil {
		return nil, nil, nil, err
	}
	g, tab := placeOf(&s.tree, pane)
	if tab == nil {
		s.conn.Close()
		return nil, nil, nil, fmt.Errorf("no session %d", pane)
	}
	return s, g, tab, nil
}

func ofType(t wire.Type) func(wire.Message) bool {
	return func(m wire.Message) bool { return m.Type() == t }
}

// ask sends ms and returns the server's next message that done holds of, which it has to send in
// answerWait, or why it refused one. What it tells of the tree meanwhile is taken.
func (s *errand) ask(done func(wire.Message) bool, ms ...wire.Message) (wire.Message, error) {
	var out []byte
	for _, m := range ms {
		out = wire.Append(out, m)
	}
	s.conn.SetDeadline(time.Now().Add(answerWait))
	defer s.conn.SetDeadline(time.Time{})
	_, err := s.conn.Write(out)
	for err == nil {
		var m wire.Message
		if m, err = s.r.next(); err != nil {
			break
		}
		switch m := m.(type) {
		case *wire.Tree:
			m.Apply(&s.tree)
		case *wire.Error:
			err = errors.New(m.Text)
		}
		if err == nil && done(m) {
			return m, nil
		}
	}
	return nil, older(err)
}

// asks has the server do ms, and returns once it did, with the sessions as they are then, or why it
// refused one
func (s *errand) asks(ms ...wire.Message) error {
	m, err := s.ask(ofType(wire.TypeSessions), append(ms, &wire.List{})...)
	if err == nil {
		s.sessions = m.(*wire.Sessions).List
	}
	return err
}

// older is err, or where a server closed on a word it does not know or refused a change there was not
// before, that it is older
func older(err error) error {
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, syscall.ECONNRESET), errors.Is(err, syscall.EPIPE):
		return fmt.Errorf("the server closed the connection: it ended, or %w", errOlder)
	case errors.Is(err, os.ErrDeadlineExceeded):
		return fmt.Errorf("the server did not answer in %v", answerWait)
	case err != nil && strings.HasPrefix(err.Error(), "no change is numbered "):
		return errOlder
	}
	return err
}

// changes has a script change the tree as of says for the group and the tab of a pane
func changes(cfg config.Config, pane uint32, of func(s *errand, g *wire.Group, tab *wire.Tab) ([]*wire.Change, error)) error {
	s, g, tab, err := errandAt(cfg, pane)
	if err != nil {
		return err
	}
	defer s.conn.Close()
	in := append(panesOf(tab), pane) // of each tab that is another by it a pane
	all, err := of(s, g, tab)
	if err != nil {
		return err
	}
	var ms []wire.Message
	for _, m := range all {
		if s.n++; m.Do == wire.PaneSwap || m.Side != 0 {
			in = append(in, m.To)
		}
		m.N = s.n
		ms = append(ms, m)
	}
	if _, err := s.ask(s.did, ms...); err != nil {
		return err
	}
	return s.settle(in...)
}

// panesOf are the sessions of a tab
func panesOf(tab *wire.Tab) (ids []uint32) {
	for _, p := range tab.Parts {
		if p.Of == 0 {
			ids = append(ids, p.ID)
		}
	}
	return ids
}

// did is whether m tells of the tree with the last of the script's changes done
func (s *errand) did(m wire.Message) bool { return m.Type() == wire.TypeTree && s.tree.N >= s.n }

// settle gives each pane of the tabs that have those of ids the cells it is drawn with, where no client
// is attached there: the server takes none of a tab that a client typed in, which gives it its own
func (s *errand) settle(ids ...uint32) error {
	if err := s.asks(); err != nil {
		return err
	}
	var done []uint32
	var ms []wire.Message
	for _, id := range ids {
		g, tab := placeOf(&s.tree, id)
		if tab == nil || slices.Contains(done, tab.ID) || s.attended(tab) || tab.Fill { // of which one is drawn
			continue
		}
		done = append(done, tab.ID)
		for _, p := range s.lays(tab.Parts, s.room(g, tab.ID)).panes {
			if is := (size{p.at.W, p.at.H}); is != s.sized(p.id) {
				ms = append(ms, &wire.Resize{Session: p.id, Cols: is[0], Rows: is[1]})
			}
		}
	}
	if len(ms) == 0 {
		return nil
	}
	return s.asks(ms...)
}

func (s *errand) lays(parts []wire.Part, is size) layout {
	return whole(parts, view.Rect{W: is[0], H: is[1]})
}

// attended is whether a client is attached to a pane of a tab, and so shows it
func (s *errand) attended(tab *wire.Tab) bool {
	panes := panesOf(tab)
	return slices.ContainsFunc(s.sessions, func(of wire.Session) bool { return of.Clients > 0 && slices.Contains(panes, of.ID) })
}

// room is the cells of a tab, or of one to come with 0, in group g, nil for one to come: those it is
// shown with, or that the group's shown tab is, or that of the group shown last, and where no client
// shows any what it had, no fewer than unsized
func (s *errand) room(g *wire.Group, tab uint32) size {
	of := func(id uint32) *wire.Tab { return entry(s.tree.Tabs, id, func(t *wire.Tab) uint32 { return t.ID }) }
	shown := []*wire.Tab{of(tab)}
	for _, g := range []*wire.Group{g, entry(s.tree.Groups, s.tree.Last, func(g *wire.Group) uint32 { return g.ID })} {
		if g != nil {
			shown = append(shown, of(g.Shown), of(g.Before)) // a tab made just now is as large as the one before it
		}
	}
	for i, t := range shown {
		if t != nil && s.attended(t) {
			for _, t := range shown[i:] {
				if t != nil && s.areas[t.ID] != (size{}) {
					return s.areas[t.ID]
				}
			}
		}
	}
	is := s.areas[tab]
	return size{max(is[0], unsized[0]), max(is[1], unsized[1])}
}

// sized is the cells of session id, as who showed it last gave them
func (s *errand) sized(id uint32) size {
	if of := entry(s.sessions, id, func(s *wire.Session) uint32 { return s.ID }); of != nil {
		return size{of.Cols, of.Rows}
	}
	return unsized
}

// area is the cells of all of a tab, by those of its panes
func (s *errand) area(tab *wire.Tab) size {
	if tab.Fill {
		return s.sized(tab.Focus)
	}
	var of func(i int) size
	of = func(i int) (all size) {
		if tab.Parts[i].Of == 0 {
			return s.sized(tab.Parts[i].ID)
		}
		goes := 0
		if tab.Parts[i].Down {
			goes = 1
		}
		all[goes] = int(tab.Parts[i].Of) - 1
		for _, j := range within(tab.Parts, i) {
			part := of(j)
			all[goes] += part[goes]
			all[1-goes] = max(all[1-goes], part[1-goes])
		}
		return all
	}
	return of(0)
}

// starts starts argv, the server's shell with none, at p in this directory and at is cells, and
// returns its session's number. With stay the focus, and the tab shown, stay as they are.
func (s *errand) starts(argv []string, p wire.Place, is size, stay bool) (id uint32, err error) {
	dir, _ := os.Getwd()
	s.n++
	_, err = s.ask(func(m wire.Message) bool {
		if m, ok := m.(*wire.Attached); ok {
			id = m.Session
		}
		return id != 0 && s.tree.N >= s.n
	}, &wire.Start{Attach: wire.Attach{Cols: is[0], Rows: is[1], Dir: dir, Argv: argv, N: s.n, Place: p}, Stay: stay})
	return id, err
}

// New starts argv in a tab of its own, which its group does not show where it shows another, and
// returns its session's number: in the group named, made where there is none, or with "" in that of
// pane near, or where there is none in the one shown last. It starts the server where none runs.
func New(cfg config.Config, group string, near uint32, argv []string) (uint32, error) {
	if group != "" {
		if err := lacks(&cfg, config.FeatureGroups); err != nil {
			return 0, err
		}
	}
	s, err := enter(cfg, true)
	if err != nil {
		return 0, err
	}
	defer s.conn.Close()
	if len(s.tree.Groups) == 0 { // and no window, whose programs end with it
		if err = lacks(&cfg, config.FeatureSessions); err != nil {
			return 0, err
		}
	}
	p, g := wire.Place{Name: group}, (*wire.Group)(nil)
	i := slices.IndexFunc(s.tree.Groups, func(g wire.Group) bool { return g.Name == group })
	if group == "" && len(s.tree.Groups) > 0 {
		in, _ := placeOf(&s.tree, near)
		i = max(slices.IndexFunc(s.tree.Groups, func(g wire.Group) bool { return in != nil && g.ID == in.ID || in == nil && g.ID == s.tree.Last }), 0)
	}
	if i >= 0 {
		if err = lacks(&cfg, config.FeatureTabs); err != nil {
			return 0, err
		}
		g = &s.tree.Groups[i]
		p = wire.Place{To: g.ID}
	}
	return s.starts(argv, p, s.room(g, 0), true)
}

// Split starts argv in a pane on a side of another, with half its room, and returns its session's
// number. The tab is shown and the pane has the focus, unless they are to stay as they are.
func Split(cfg config.Config, pane uint32, side uint8, stay bool, argv []string) (uint32, error) {
	if err := lacks(&cfg, config.FeaturePanes); err != nil {
		return 0, err
	}
	s, g, tab, err := errandAt(cfg, pane)
	if err != nil {
		return 0, err
	}
	defer s.conn.Close()
	parts := split(tab.Parts, pane, side >= wire.SideAbove)
	i := slices.IndexFunc(parts, func(p wire.Part) bool { return p.Of == 0 && p.ID == pane })
	if side == wire.SideLeft || side == wire.SideAbove {
		parts[i], parts[i+1] = parts[i+1], parts[i]
	}
	l := s.lays(parts, s.room(g, tab.ID))
	of := l.panes[l.find(0)].at
	id, err := s.starts(argv, wire.Place{Side: side, To: pane}, size{of.W, of.H}, stay)
	if err == nil {
		err = s.settle(pane, id)
	}
	return id, err
}

// Type types what text holds in a pane, each byte as it is, and behind it keys. With wait it does so
// once a shell reads a line there.
func Type(cfg config.Config, pane uint32, text io.Reader, keys []terminal.Event, wait bool) error {
	s, _, _, err := errandAt(cfg, pane)
	if err != nil {
		return err
	}
	defer s.conn.Close()
	if err := s.asks(&wire.Typed{Session: pane}); err != nil { // an older server says so ahead of a wait
		return err
	}
	if wait {
		if err := s.prompts(pane); err != nil {
			return err
		}
	}
	buf, typed := make([]byte, typeBytes), 0
	for read := error(nil); read == nil; {
		var n int
		if n, read = text.Read(buf); n > 0 {
			if err := s.asks(&wire.Typed{Session: pane, Text: string(buf[:n])}); err != nil {
				return fmt.Errorf("%w, behind %d bytes that were typed", err, typed)
			}
			typed += n
		}
		if read != nil && read != io.EOF {
			return read
		}
	}
	for _, key := range keys {
		if err := s.asks(&wire.Typed{Session: pane, Event: key}); err != nil {
			return err
		}
	}
	return nil
}

// prompts waits until a shell reads a line in a pane. It looks twice: between a line's end and what
// that runs a shell that has written the one takes keys yet for the other.
func (s *errand) prompts(pane uint32) error {
	for end, was := time.Now().Add(promptMost), false; ; time.Sleep(promptStep) {
		f, err := s.looks(pane)
		if err != nil || was && f.Reads {
			return err
		}
		if was = f.Reads; time.Now().After(end) {
			return fmt.Errorf("no shell came to read a line in session %d in %v", pane, promptMost)
		}
	}
}

// looks is a pane's facts as they are now, with all that its program has written
func (s *errand) looks(pane uint32) (*wire.Facts, error) {
	m, err := s.ask(ofType(wire.TypeFacts), &wire.Look{Session: pane})
	if err != nil {
		return nil, err
	}
	return m.(*wire.Facts), nil
}

// End ends a session, and with that its pane
func End(cfg config.Config, pane uint32) error {
	s, _, tab, err := errandAt(cfg, pane)
	if err != nil {
		return err
	}
	defer s.conn.Close()
	beside := panesOf(tab)
	s.n++
	if _, err := s.ask(s.did, &wire.Kill{Session: pane, N: s.n}); err != nil {
		return err
	}
	return s.settle(beside...)
}

// Focus gives a pane its tab's focus and has its group show the tab
func Focus(cfg config.Config, pane uint32) error {
	return changes(cfg, pane, func(_ *errand, _ *wire.Group, tab *wire.Tab) ([]*wire.Change, error) {
		return []*wire.Change{{Do: wire.PaneFocus, ID: pane}, {Do: wire.TabShow, ID: tab.ID}}, nil
	})
}

// Swap has two panes change places
func Swap(cfg config.Config, pane, with uint32) error {
	return changes(cfg, pane, func(*errand, *wire.Group, *wire.Tab) ([]*wire.Change, error) {
		return []*wire.Change{{Do: wire.PaneSwap, ID: pane, Place: wire.Place{To: with}}}, nil
	})
}

// Lay has the tab of a pane lie by a layout, the pane first where that is wire.LayMain, and Sync has
// what is typed in one of its panes typed in each, or no more
func Lay(cfg config.Config, pane uint32, layout int) error {
	return tabs(cfg, pane, wire.TabLay, wire.Place{At: layout, To: pane})
}

func Sync(cfg config.Config, pane uint32, on bool) error {
	p := wire.Place{}
	if on {
		p.At = 1
	}
	return tabs(cfg, pane, wire.TabSync, p)
}

// tabs has a script change the tab of a pane
func tabs(cfg config.Config, pane uint32, do uint8, p wire.Place) error {
	return changes(cfg, pane, func(_ *errand, _ *wire.Group, tab *wire.Tab) ([]*wire.Change, error) {
		return []*wire.Change{{Do: do, ID: tab.ID, Place: p}}, nil
	})
}

// Send sends a pane to a side of another, or with no side to the group named, its own with "", and there
// below the pane with the focus in its nth tab, or with 0 to a tab of its own, the last
func Send(cfg config.Config, pane uint32, side uint8, to uint32, group string, nth int) error {
	makes := config.FeatureTabs
	if side != 0 || nth != 0 {
		makes = config.FeaturePanes
	}
	if group != "" {
		makes = makes&^config.FeatureTabs | config.FeatureGroups
	}
	if err := lacks(&cfg, makes); err != nil {
		return err
	}
	return changes(cfg, pane, func(s *errand, g *wire.Group, tab *wire.Tab) ([]*wire.Change, error) {
		p := wire.Place{Side: side, To: to}
		if group != "" {
			if g = nil; slices.ContainsFunc(s.tree.Groups, func(of wire.Group) bool { return of.Name == group }) {
				g = &s.tree.Groups[slices.IndexFunc(s.tree.Groups, func(of wire.Group) bool { return of.Name == group })]
			}
		}
		switch {
		case side != 0:
		case nth == 0 && g == nil:
			p.Name = group
		case nth == 0:
			p.To = g.ID
		case g == nil:
			return nil, fmt.Errorf("no group %s", group)
		case nth > len(g.Tabs):
			return nil, fmt.Errorf("group %s has no tab %d", g.Name, nth)
		case g.Tabs[nth-1] == tab.ID:
			return nil, fmt.Errorf("session %d is in tab %d", pane, nth)
		default:
			p = wire.Place{Side: wire.SideBelow, To: entry(s.tree.Tabs, g.Tabs[nth-1], func(t *wire.Tab) uint32 { return t.ID }).Focus}
		}
		return []*wire.Change{{Do: wire.PaneSend, ID: pane, Place: p}}, nil
	})
}

// facts are what a script is told of a pane, each by the name it asks for it by
func (s *errand) facts(g *wire.Group, tab *wire.Tab, f *wire.Facts) [][2]string {
	p, cursor := &f.Pane, ""
	yes := func(is bool) string { return map[bool]string{true: "yes", false: "no"}[is] }
	seconds := func(ns int64) string {
		if ns == 0 {
			return ""
		}
		return fmt.Sprintf("%d.%09d", ns/1e9, ns%1e9)
	}
	is, clients, status := s.sized(p.ID), 0, ""
	if of := entry(s.sessions, p.ID, func(s *wire.Session) uint32 { return s.ID }); of != nil {
		clients = of.Clients
	}
	if p.Status >= 0 {
		status = strconv.Itoa(p.Status)
	}
	if f.CursorColor != 0 {
		cursor = fmt.Sprintf("#%06x", f.CursorColor&0xffffff)
	}
	return [][2]string{
		{"pane", fmt.Sprint(p.ID)}, {"group", g.Name}, {"tab", fmt.Sprint(slices.Index(g.Tabs, tab.ID) + 1)}, {"tab_name", tab.Name},
		{"shown", yes(g.Shown == tab.ID)}, {"focus", yes(tab.Focus == p.ID)}, {"fill", yes(tab.Fill && tab.Focus == p.ID)}, {"sync", yes(p.Synced)},
		{"cols", fmt.Sprint(is[0])}, {"rows", fmt.Sprint(is[1])}, {"clients", fmt.Sprint(clients)},
		{"program", p.Program}, {"title", p.Title}, {"dir", p.Dir}, {"host", p.Host}, {"reads", yes(p.Reads)}, {"hidden", yes(p.NoEcho)}, {"cursor_color", cursor},
		{"command", map[uint8]string{core.MarkPrompt: "prompt", core.MarkLine: "prompt", core.MarkOutput: "runs", core.MarkEnd: "ended"}[p.Mark]},
		{"status", status}, {"began", seconds(p.Began)}, {"took", seconds(p.Took)}, {"line", oneLine(f.Line)}, {"wrote", yes(p.Wrote)}, {"rang", yes(p.Rang)},
	}
}

// oneLine is a program's bytes as a line shows them, a terminal's or the strip's, which is to act on none
func oneLine(text string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n', r == '\t':
			return ' '
		case r == utf8.RuneError, unicode.IsControl(r):
			return -1
		}
		return r
	}, text)
}

// FactNames are the names of what Facts tells of a pane, in its order
func FactNames() (names []string) {
	for _, f := range new(errand).facts(new(wire.Group), new(wire.Tab), new(wire.Facts)) {
		names = append(names, f[0])
	}
	return names
}

// Facts writes what the server knows of a pane, as it is now: each name and its value in a line, a
// line's end and a backslash in it as C has them, which a directory may hold; or of those named, which
// are some of FactNames, the values alone, as they are
func Facts(cfg config.Config, pane uint32, names []string, out io.Writer) error {
	s, g, tab, err := errandAt(cfg, pane)
	if err != nil {
		return err
	}
	defer s.conn.Close()
	f, err := s.looks(pane)
	if err != nil {
		return err
	}
	all, b := s.facts(g, tab, f), []byte(nil)
	for _, name := range names {
		b = append(append(b, all[slices.IndexFunc(all, func(f [2]string) bool { return f[0] == name })][1]...), '\n')
	}
	if len(names) == 0 {
		for _, f := range all {
			b = append(b, f[0]+"="+strings.NewReplacer(`\`, `\\`, "\n", `\n`).Replace(f[1])+"\n"...)
		}
	}
	_, err = out.Write(b)
	return err
}

// Rows are those a script reads of a pane: From one To another, as a core numbers them, 0 the screen's
// first and history's below it; with Join a line that wraps over several as the one it is, and with
// Styles their colors, attributes and links, by the sequences that draw them
type Rows struct {
	From, To     int
	Join, Styles bool
}

// The rows past the oldest line held, and past the screen's last
const (
	Oldest = -1 << 30
	Newest = 1 << 30
)

// Read writes rows of a pane, a line each, less the cells behind its text in which nothing is written,
// once all that its program wrote is there. They are numbered as its first answer has them: what
// scrolls meanwhile is asked for by where it is by then. The screen is as the one answer has it that
// comes to its last row.
func Read(cfg config.Config, pane uint32, rows Rows, out io.Writer) error {
	s, _, _, err := errandAt(cfg, pane)
	if err != nil {
		return err
	}
	defer s.conn.Close()
	if _, err := s.looks(pane); err != nil {
		return err
	}
	d := drawer{errand: s, pane: pane, Rows: rows, style: plain, links: map[uint32]string{}}
	var base, seen uint64
	slack := 0 // rows ahead of the next, for as many lines to come as it is asked for
	for next, begun := rows.From, false; next <= rows.To; {
		from := next - int(seen-base) - slack
		m, err := s.ask(ofType(wire.TypeRows), &wire.History{Session: pane, Row: from, N: min(rows.To-next+1, 1<<14) + slack})
		if err != nil {
			return err
		}
		r := m.(*wire.Rows)
		if !begun {
			base = r.Lines
		}
		if r.Lines>>32 != base>>32 {
			return errors.New("the pane was given another width as it was read")
		}
		more, most := int(r.Lines-seen), wire.MaxFrame/32/r.Cols // a frame has more rows than that
		seen = r.Lines
		at := r.Row + int(seen-base) // the first of these
		switch {
		case at <= next && r.N() <= next-at: // the screen's last was the one before
			return d.ends(out)
		case at > next && begun && (r.Row > from || more > most/2):
			return errors.Join(d.ends(out), fmt.Errorf("its program wrote faster than it was read: from row %d on lines are missing", next))
		case at > next && begun:
			slack = 2 * more
			continue
		case at > next:
			next = at
		}
		begun = true
		upto := min(at+r.N(), rows.To+1)
		if err := d.draw(r, next-at, upto-at, out); err != nil {
			return err
		}
		if next = upto; r.Row+r.N() >= s.sized(pane)[1] {
			break
		}
	}
	return d.ends(out)
}

// drawer writes rows as text, or with Styles as what draws them
type drawer struct {
	*errand
	pane uint32
	Rows
	names []string          // the pane's clusters
	links map[uint32]string // and its links, as they are met
	style style             // that a terminal that reads on is at
	open  bool              // a line is begun, which goes on in the next row
	out   []byte
}

// style is how a cell is drawn, but for its rune
type style struct {
	cell  core.Cell
	under core.Extra
}

const styleBits = terminal.AttrStyle | terminal.AttrFgColor | terminal.AttrBgColor

var plain = style{cell: core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}}

func styleOf(c core.Cell, e core.Extra) style {
	c.Rune, c.Attrs = 0, c.Attrs&styleBits
	if c.Attrs&terminal.AttrFgDefault != 0 {
		c.Fg = plain.cell.Fg
	}
	if c.Attrs&terminal.AttrBgDefault != 0 {
		c.Bg = plain.cell.Bg
	}
	return style{c, e}
}

// draw writes the rows of r from one to ahead of another
func (d *drawer) draw(r *wire.Rows, from, to int, out io.Writer) error {
	cells, extras := make([]core.Cell, r.N()*r.Cols), make([]core.Extra, r.N()*r.Cols)
	r.Copy(cells)
	r.CopyExtras(extras)
	for _, c := range cells {
		for c.Rune >= core.ClusterFirst+rune(len(d.names)) {
			f, err := d.fetch(wire.FetchClusters, uint32(len(d.names)))
			if err != nil || f == "" {
				return cmp.Or(err, errors.New("the server names a cell nothing"))
			}
			for ; len(f) > int(f[0]); f = f[1+int(f[0]):] {
				if d.names = append(d.names, f[1:1+int(f[0])]); len(f) == 1+int(f[0]) {
					break
				}
			}
		}
	}
	every := view.Selection{End: view.Spot{Line: 2}} // of which line 1 is whole
	for y := from; y < to; y++ {
		row, wraps := cells[y*r.Cols:(y+1)*r.Cols], d.Join && y>>6 < len(r.Wraps) && r.Wraps[y>>6]>>(y&63)&1 != 0
		if d.open = wraps; !d.Styles {
			d.out = every.Append(d.out, 1, row, wraps, d.names)
			continue
		}
		if err := d.paint(row, extras[y*r.Cols:(y+1)*r.Cols]); err != nil {
			return err
		}
		if !wraps {
			d.out = append(d.turn(plain, ""), '\n')
		}
	}
	_, err := out.Write(d.out)
	d.out = d.out[:0]
	return err
}

// ends ends a line that is begun, and the style it is in
func (d *drawer) ends(out io.Writer) error {
	if !d.open {
		return nil
	}
	_, err := out.Write(append(d.turn(plain, ""), '\n'))
	return err
}

func (d *drawer) fetch(kind uint8, n uint32) (string, error) {
	m, err := d.ask(ofType(wire.TypeFetched), &wire.Fetch{Session: d.pane, Kind: kind, N: n})
	if err != nil {
		return "", err
	}
	return m.(*wire.Fetched).Data, nil
}

// paint appends what draws a row, as far as anything there is drawn
func (d *drawer) paint(row []core.Cell, extras []core.Extra) error {
	n := len(row)
	for n > 0 && row[n-1].Rune == 0 && styleOf(row[n-1], extras[n-1]) == plain {
		n--
	}
	for x, c := range row[:n] {
		if c.Attrs&terminal.AttrSpacer != 0 {
			continue
		}
		is := styleOf(c, extras[x])
		if link := is.under.Link; link != 0 {
			uri, known := d.links[link]
			if !known {
				var err error
				if uri, err = d.fetch(wire.FetchLink, link); err != nil {
					return err
				}
				if strings.ContainsFunc(uri, unicode.IsControl) {
					uri = ""
				}
				d.links[link] = uri
			}
			if uri == "" {
				is.under.Link = 0
			}
		}
		if is != d.style {
			d.out = d.turn(is, d.links[is.under.Link])
		}
		switch {
		case c.Rune == 0:
			d.out = append(d.out, ' ')
		case c.Rune >= core.ClusterFirst:
			d.out = append(d.out, d.names[c.Rune-core.ClusterFirst]...)
		default:
			d.out = utf8.AppendRune(d.out, c.Rune)
		}
	}
	return nil
}

// turns is each attribute's number in an SGR, and shapes an underline's
var (
	turns = [...]struct {
		attr terminal.Attr
		sgr  string
	}{{terminal.AttrBold, ";1"}, {terminal.AttrDim, ";2"}, {terminal.AttrItalic, ";3"}, {terminal.AttrBlink, ";5"}, {terminal.AttrReverse, ";7"}, {terminal.AttrStrikethrough, ";9"}}
	shapes = [...]string{";4", ";4:2", ";4:3", ";4:4"}
)

// turn is out and what has a terminal go from the style it is at to another, whose link leads to uri
func (d *drawer) turn(to style, uri string) []byte {
	out, was := d.out, d.style
	if d.style = to; to.under.Link != was.under.Link {
		out = append(append(append(out, "\x1b]8;;"...), uri...), "\x1b\\"...)
	}
	if to.under.Link = was.under.Link; to == was {
		return out
	}
	out = append(out, "\x1b[0"...)
	attrs := to.cell.Attrs
	for _, t := range turns {
		if attrs&t.attr != 0 {
			out = append(out, t.sgr...)
		}
	}
	if attrs&terminal.AttrUnderline != 0 {
		out = append(out, shapes[attrs&terminal.AttrUnderlineShape>>11]...)
	}
	if to.under.Kind == core.Concealed {
		out = append(out, ";8"...)
	}
	colored := func(base int, palette, own bool, c color.RGB) {
		switch {
		case own:
		case palette:
			out = fmt.Appendf(out, ";%d;5;%d", base, c.R)
		default:
			out = fmt.Appendf(out, ";%d;2;%d;%d;%d", base, c.R, c.G, c.B)
		}
	}
	colored(38, attrs&terminal.AttrFg256 != 0, attrs&terminal.AttrFgDefault != 0, to.cell.Fg)
	colored(48, attrs&terminal.AttrBg256 != 0, attrs&terminal.AttrBgDefault != 0, to.cell.Bg)
	colored(58, to.under.Kind == core.UnderIndex, to.under.Kind&^core.Concealed == core.UnderText, to.under.Under)
	return append(out, 'm')
}
