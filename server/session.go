//go:build linux || freebsd

package server

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"
	"unsafe"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

const (
	inputMax = 1 << 20                // a program's input waiting past which more is dropped
	syncMax  = 150 * time.Millisecond // how long a synchronized update holds a session's updates
	sizeMax  = 1 << 11                // a screen's columns, and its rows
	endGrace = 10 * time.Second       // how long a session is kept past its program's end for a client that has not taken that
	lookSoon = 100 * time.Millisecond // how long after a session at rest writes what the tree tells of it is looked at
	lookNext = time.Second            // and how long from one look to the next at least
	feedMost = 100 * time.Millisecond // how long a client that asks for a session's facts waits for what its program wrote to be fed
	feedStep = 50 * time.Microsecond  // and from one look whether it was to the next
	shedMost = 1 << 12                // the lines of history a session lets go of for their memory to be handed back
)

// rounds is how many updates a client acknowledges, from the one that counts a
// selection on, before it can have none left to ask for: it asks behind the Ack of
// that one, or with a Fetch out behind the next's, and by the third's that was read
const rounds = 3

// frameCells is the cells a frame carries, each with its extras, beside an
// update's marks and state
const frameCells = (wire.MaxFrame - 1<<14) / int(unsafe.Sizeof(core.Cell{})+unsafe.Sizeof(core.Extra{}))

// program is what a session runs: a pty.PTY, or what a test stands in for one
type program interface {
	Read(p []byte) (int, error)
	Write(p []byte) (int, error)
	Resize(cols, rows int) error
	Wait() int
	Close() error
	Hold()
	Release()
	Input() pty.Input
	Turned() bool
	State() pty.State
	Settled() bool
	Reader() (name string, args []string)
	Foreground() (name, dir string, group int, again time.Duration)
	Arguments() (name string, args []string)
	Begun() string
	Group() int
	Above(group int, of []int) (found int, known bool)
	Lives(group int) bool
}

// startProgram runs argv as session id's program, which is told that number, and of the session
// that its key was pressed over, where one was
func startProgram(id, over uint32, argv []string, dir string, cols, rows int) (program, error) {
	vars := []string{"ALTERM_SESSION=" + strconv.FormatUint(uint64(id), 10)}
	if over != 0 {
		vars = append(vars, "ALTERM_OVER="+strconv.FormatUint(uint64(over), 10))
	}
	p, err := pty.Start(argv, dir, cols, rows, vars...)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// session is a program, the core that reads it and the clients attached
type session struct {
	id   uint32
	srv  *server
	prog program
	argv []string      // the program as it was started,
	dir  string        // and where
	done chan struct{} // the program ended

	pane wire.Pane // what the tree told of it last, under the server's mu,
	rev  uint64    // and the last change of the tree that it was part of
	at   placed    // and what is kept of it for a server after this one,
	keep leftBy    // what of its program is among that,
	line uint64    // how often its core was fed as its lines were kept last: the shelf's

	mu      sync.Mutex
	core    core.Core
	state   core.State // as of the core's last bytes
	names   []string   // each cluster's runes, by its number, which a search reads it as
	name    []byte     // and one's, as the core gives them
	title   string     // as its clients have it,
	retold  uint32     // how often that was told anew,
	front   int        // the process group in the foreground that it is for,
	titles  []titled   // and those that the programs which go on set, each its last
	views   []*view
	syncOn  bool      // the program holds a synchronized update open
	held    bool      // and its bound has not passed: updates wait
	tty     pty.Input // how its terminal takes what is typed, as that was looked at last
	syncGen uint32    // the one open, which the timer of an earlier one does not end
	ended   bool
	status  int
	wrote   bool         // it changed a row,
	rang    bool         // its bell rang,
	ran     bool         // or its shell's command ended,
	failed  bool         // with a status but 0, since a client was last attached
	fresh   time.Time    // when it was brought back, till freshMost after: its prompt is no news
	look    *time.Timer  // has the tree tell of it anew, once it wrote: none goes off while it rests
	looks   bool         // that one is to come,
	lookAt  time.Time    // and when
	looked  time.Time    // when the last did,
	seen    uint64       // and fed as it was then
	shed    int          // the lines its core let go of since their memory was last handed back
	command wire.Command // the one its shell began last, as its marks came,
	began   time.Time    // and when that was, by a clock that nothing sets
	times   times        // and those before it
	colors  *wire.Colors // what a program is told of its terminal's, nil for the settings'
	asks    uint32       // its questions for a selection so far
	said    said         // the directory its shell told last,
	group   int          // the process group the kernel had in the foreground last,
	local   string       // and the directory on this machine that a program there was in last
	dmg     []uint64
	wraps   []uint64
	planes  []uint64 // the rows that may hold an extra, and of them those an update sends
	sent    []uint64
	row     []core.Cell
	extras  []core.Extra
	u       wire.Update // made under the lock, its Row and Extra reading the core
	replies []byte      // the reader's

	again  atomic.Bool          // a line waits to be typed to its shell, unless something else is first
	lined  atomic.Uint64        // fed as a script last typed a line's end, and one more, of which a shell writes: till then it reads none
	fed    atomic.Uint64        // how often the core was fed, counted under the lock
	typist atomic.Pointer[view] // the client that typed last, whose size the session takes
	modes  atomic.Uint64        // State's modes, and its key flags above them, read by input without the lock

	inMu   sync.Mutex
	in     []byte // input the program has not taken
	inKick chan struct{}
}

// said is a directory that a shell told by OSC 7, the machine it is on, "" for this one, and the
// process group that had the terminal then: with that gone from it the word holds no more
type said struct {
	Dir, Host string
	Group     int
}

// titled is a title and the process group that had the terminal as it was set, 0 where that is not known
type titled struct {
	text  string
	group int
}

// view is a client's place in a session: what it is owed
type view struct {
	c          *conn
	ss         *session    // under c.mu: nil once one that ended is let go, and exited alone is owed
	exited     wire.Exited // the end of that one
	cols, rows int         // the client's size
	first      []byte      // what it is sent first, the session as it joined, until its writer takes it
	dirty      []uint64    // the rows changed since its last update, as they lie now
	scrolled   int         // the lines scrolled since then, at most a screen
	seq        uint32      // its last update
	waiting    bool        // that update is not acknowledged yet
	state      core.State  // the session's as that update had it
	titles     uint32      // the session's retold as of the title it was sent last
	asks       int         // the updates it acknowledges yet before it can have no selection left to ask for
	asked      []asking    // the program's questions that its client is to answer
	edits      uint32      // the lines its editor said, up to the last that the client was told or is to be told no more
	gone       bool        // detached, or sent the session's end
	late       *time.Timer // lets the session go endGrace after its end
}

// clamp is a size a session may take: a cell each way at least, and no more
// than an update of every row carries in a frame
func clamp(cols, rows int) (int, int) {
	cols, rows = min(max(cols, 1), sizeMax), min(max(rows, 1), sizeMax)
	return cols, min(rows, frameCells/cols)
}

// open starts a session, its pane at a's place: a's program, the user's shell where it
// names none, in a's directory, else that of the program it goes beside or the user's
// home, at a's size. run reads it. by, who asks, is the one that typed last in its tab.
func (s *server) open(a *wire.Attach, by *conn) (*session, error) {
	return s.begin(a, by, s.tree.plant)
}

// begin is open, the pane put where that is to go by put; by is nobody for a script
func (s *server) begin(a *wire.Attach, by *conn, put func(uint32, wire.Place) error) (*session, error) {
	s.mu.Lock()
	err, beside := s.takes(a.Place), s.sessions[a.To]
	if err == nil {
		s.last++ // the number is the session's from here on, and no other's where none comes of it
	}
	id, as := s.last, by
	if _, tb := s.tree.pane(a.To); by == nobody && a.Side != 0 && tb != nil {
		as = tb.typist
	}
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	argv, dir := a.Argv, a.Dir
	if len(argv) == 0 {
		argv = s.shell()
	}
	if dir == "" && a.Side != 0 {
		dir = beside.where()
	}
	if dir == "" {
		dir = home()
	}
	cols, rows := clamp(a.Cols, a.Rows)
	prog, err := s.start(id, a.Over, argv, dir, cols, rows)
	if err != nil {
		return nil, err
	}
	ss := s.newSession(prog, vt.New(cols, rows, s.cfg.History), as.drawn())
	ss.runs(id, argv, dir)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.takes(a.Place); err != nil { // no more, since it was asked first
		prog.Close()
		return nil, err
	}
	put(id, a.Place)
	if _, tb := s.tree.pane(id); by != nobody {
		tb.typist = by
	} else if tb.typist == nil {
		tb.typist = nobody
	}
	ss.rev = s.tree.Rev
	s.sessions[id] = ss
	s.resync()
	s.changed()
	return ss, nil
}

// shell is the program of a session that names none
func (s *server) shell() []string {
	return []string{cmp.Or(s.cfg.Shell, os.Getenv("SHELL"), "/bin/sh")}
}

// home is the directory of a session that has no other
func home() string {
	dir, _ := os.UserHomeDir()
	return cmp.Or(dir, "/")
}

// runs has the session, which nothing else knows of yet, be session id, argv started in dir
func (ss *session) runs(id uint32, argv []string, dir string) {
	ss.id, ss.argv, ss.dir = id, argv, dir
	ss.pane = wire.Pane{ID: id, Program: clean(filepath.Base(argv[0]), wire.MaxName), Command: ss.command}
	if len(dir) <= wire.MaxDir {
		ss.pane.Dir, ss.local = dir, dir
	}
	ss.keep.args = ss.srv.keeps(ss.pane.Program, argv[1:])
	ss.place()
}

// place notes what is kept of the session for a server after this one; under the lock and the
// server's mu
func (ss *session) place() {
	ss.at = placed{ID: ss.id, Cols: int(ss.state.Cols), Rows: int(ss.state.Rows), Program: ss.pane.Program, Args: ss.keep.args, Dir: cmp.Or(ss.keep.from, ss.local)}
	if ss.keep.rest && ss.srv.cfg.Restore.Programs[ss.at.Program] == nil {
		ss.at.Program = ""
	}
}

// takes is why no session can be started at p, nil where one can; under mu
func (s *server) takes(p wire.Place) error {
	if len(s.sessions)+len(s.past) >= wire.MaxSessions {
		return fmt.Errorf("a server has %d sessions at most", wire.MaxSessions)
	}
	return s.tree.takes(p)
}

// where is the directory on this machine that the session's program is in, as the kernel has it
// now or else as it was known last, "" where there is none
func (ss *session) where() string {
	_, dir, group, _ := ss.prog.Foreground()
	ss.mu.Lock()
	ss.dirOf(dir, group)
	dir = ss.local
	ss.mu.Unlock()
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}

// newSession is prog and the core that reads it, shown in colors, of no number yet
func (s *server) newSession(prog program, k core.Core, colors *wire.Colors) *session {
	ss := &session{srv: s, prog: prog, done: make(chan struct{}), core: k, colors: colors, inKick: make(chan struct{}, 1), command: wire.Command{Status: -1}}
	ss.u.Row, ss.u.Extra = ss.rowAt, ss.extraAt
	st := k.State() // what it was told before is no news
	ss.asks, ss.state.Commands, ss.state.Mark = st.Asks, st.Commands, st.Mark
	ss.collect()
	ss.owns()
	if prog != nil {
		ss.inputs()
	}
	return ss
}

// run reads the program and writes it its input, until it ends
func (ss *session) run() {
	go ss.read()
	go ss.write()
}

// join attaches c as a asks, and returns the session's size, or no view of one that
// ended. What c is sent first is every row and the state as they are now. The program
// of a session just made is read from here on, so all it does is news to c, which made it.
func (ss *session) join(c *conn, a *wire.Attach, made bool) (*view, int, int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.ended {
		return nil, 0, 0
	}
	v := &view{c: c, ss: ss}
	ss.inputs()
	v.cols, v.rows = clamp(a.Cols, a.Rows)
	if ss.shown(c, a.N) {
		ss.typist.Store(v)
		ss.own(c)
		ss.fit(v)
	}
	v.dirty = all(nil, int(ss.state.Rows))
	ss.views = append(ss.views, v)
	v.first, _ = ss.due(v, nil)
	if made {
		ss.run()
	}
	return v, int(ss.state.Cols), int(ss.state.Rows)
}

// shown notes that c, asking so by its number n, is attached, and so shows the session: its
// group is the last shown, and what it wrote is seen. It reports whether c is the client that
// typed last in the tab. Under the lock.
func (ss *session) shown(c *conn, n uint32) (typed bool) {
	s := ss.srv
	ss.wrote, ss.rang, ss.ran, ss.failed = false, false, false, false
	s.mu.Lock()
	defer s.mu.Unlock()
	g, tb := s.tree.pane(ss.id)
	if tb == nil { // killed meanwhile
		return false
	}
	if c.group == 0 && c.reports { // a window that comes: one awaited there is back, or one that is not seen to leave yet
		c.came, c.cameTo = time.Now(), g.ID
		for o := range s.awaited {
			if o.group == g.ID {
				o.watches, c.came = false, time.Time{}
				delete(s.awaited, o)
				break
			}
		}
	}
	if c.group = g.ID; s.tree.Last != g.ID {
		s.tree.Last = g.ID
		s.kept.moved()
	}
	c.owed(n)
	p := ss.pane
	p.Wrote, p.Rang, p.Ended, p.Failed = false, false, false, false
	s.tell(ss, p)
	if tb.typist == nobody { // the first that shows it gives it its size
		tb.typist, c.took = c, true
	}
	return tb.typist == c
}

// tell has the tree tell p of ss, where that is news; under mu
func (s *server) tell(ss *session, p wire.Pane) {
	if p != ss.pane {
		s.tree.Rev++
		ss.pane, ss.rev = p, s.tree.Rev
		s.changed()
	}
}

// drop takes v off the session, which goes on at its size
func (ss *session) drop(v *view) {
	ss.typist.CompareAndSwap(v, nil)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.leave(v)
}

// leave takes v off the session's views; under the lock
func (ss *session) leave(v *view) {
	v.gone = true
	ss.views = slices.DeleteFunc(ss.views, func(w *view) bool { return w == v })
	for _, a := range v.asked { // which it answers no more
		ss.reply(a, nil)
	}
	v.asked = nil
	if v.late != nil {
		v.late.Stop()
		v.late = nil // it holds the session
	}
	ss.spent()
}

// resize is v's client at a new size, which the session takes where that
// client typed last
func (ss *session) resize(v *view, cols, rows int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	v.cols, v.rows = clamp(cols, rows)
	if ss.typist.Load() == v {
		ss.fit(v)
	}
}

// fit gives the session v's size; under the lock
func (ss *session) fit(v *view) {
	if ss.ended || int(ss.state.Cols) == v.cols && int(ss.state.Rows) == v.rows {
		return
	}
	ss.core.Resize(v.cols, v.rows)
	ss.prog.Resize(v.cols, v.rows)
	ss.collect()
}

// pointerModes are the modes under which a program is sent each pointer action
var pointerModes = [...]core.Mode{
	terminal.MouseActionPress:   core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion,
	terminal.MouseActionRelease: core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion,
	terminal.MouseActionDrag:    core.ModeMouseDrag | core.ModeMouseMotion,
	terminal.MouseActionMove:    core.ModeMouseMotion,
}

// input sends the program an event of v's client as the modes it set ask,
// encoded in enc's storage, which it returns. A client whose key, paste or
// pointer reaches the program types, and gives the session its size first.
func (ss *session) input(v *view, ev *terminal.Event, enc []byte) []byte {
	if enc = ss.encoded(ev, enc); len(enc) > 0 {
		if ev.Type != terminal.EventFocus && ss.typist.Load() != v && !ss.srv.gate.shut.Load() { // a core saved keeps its size
			v.c.types(ss.id)
		}
		if ev.Type != terminal.EventFocus && ss.again.Load() {
			ss.again.Store(false)
		}
		ss.queue(enc)
	}
	if cap(enc) > readSize {
		return nil
	}
	return enc
}

// encoded is enc and behind it the bytes of ev as the modes the program set ask, none where they
// ask for none
func (ss *session) encoded(ev *terminal.Event, enc []byte) []byte {
	m := ss.modes.Load()
	modes, keys := core.Mode(m), uint8(m>>32)
	switch ev.Type {
	case terminal.EventKey:
		enc = terminal.AppendKey(enc, *ev, terminal.KeyModes{AppCursor: modes&core.ModeAppCursor != 0,
			AppKeypad: modes&core.ModeAppKeypad != 0, Protocol: keys})
	case terminal.EventMouse:
		if int(ev.MouseAction) < len(pointerModes) && modes&pointerModes[ev.MouseAction] != 0 {
			how := terminal.MouseEncodingX10
			if modes&core.ModeMouseSGR != 0 {
				how = terminal.MouseEncodingSGR
			}
			enc = terminal.AppendMouse(enc, *ev, how)
		}
	case terminal.EventPaste:
		enc = terminal.AppendPaste(enc, ev.Text, modes&core.ModeBracketedPaste != 0)
	case terminal.EventFocus:
		if modes&core.ModeFocusReports != 0 {
			enc = terminal.AppendFocus(enc, ev.Focused)
		}
	}
	return enc
}

// ack is v's client having drawn update seq: the next may go
func (ss *session) ack(v *view, seq uint32) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if v.waiting && seq == v.seq {
		v.waiting, v.asks = false, max(v.asks-1, 0)
		if ss.owes(v) || ss.ended {
			v.c.wake()
		}
	}
}

// history is h's rows, as many as the session holds from h.Row on and a frame
// carries, and their extras where any may hold one, in the storage of cells,
// wraps, planes and extras
func (ss *session) history(h *wire.History, cells []core.Cell, wraps, planes []uint64, extras []core.Extra) *wire.Rows {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	cols := int(ss.state.Cols)
	first := max(h.Row, -int(ss.state.History))
	n := min(max(min(h.Row+h.N, int(ss.state.Rows))-first, 0), frameCells/cols)
	cells = slices.Grow(cells[:0], n*cols)[:n*cols]
	ss.core.Rows(cells, first, n)
	r := &wire.Rows{Session: ss.id, Row: first, Cols: cols, Lines: ss.state.Lines, Wraps: ss.core.Wraps(wraps, first, n),
		Cells: cells, Planes: ss.core.Planes(planes, first, n), Extras: extras[:0]}
	if slices.ContainsFunc(r.Planes, func(w uint64) bool { return w != 0 }) {
		r.Extras = slices.Grow(r.Extras, n*cols)[:n*cols]
		ss.core.Extras(r.Extras, first, n)
	} else {
		r.Planes = r.Planes[:0]
	}
	return r
}

// fetchers read what a Fetch asks for of the core, by its kind: the bytes and
// the count they were set at, in dst's storage
var fetchers = [...]func(k core.Core, n uint32, dst []byte) ([]byte, uint32){
	wire.FetchLink: func(k core.Core, n uint32, dst []byte) ([]byte, uint32) { return k.Link(dst, n), 0 },
	wire.FetchSelection: func(k core.Core, n uint32, dst []byte) ([]byte, uint32) {
		return k.Clipboard(dst, int(min(n, core.Selections)))
	},
	wire.FetchColors: func(k core.Core, _ uint32, dst []byte) ([]byte, uint32) {
		for _, w := range k.Palette(make([]uint32, 0, 258)) {
			dst = binary.LittleEndian.AppendUint32(dst, w)
		}
		return dst, k.State().Colors
	},
	wire.FetchClusters: func(k core.Core, n uint32, dst []byte) ([]byte, uint32) {
		made := k.State().Clusters
		for ; n < made; n++ {
			at := len(dst)
			if dst = k.Cluster(append(dst, 0), core.ClusterFirst+rune(n)); len(dst) > wire.MaxClusters {
				return dst[:at], made
			}
			dst[at] = byte(len(dst) - at - 1)
		}
		return dst, made
	},
	wire.FetchLine: func(k core.Core, n uint32, dst []byte) ([]byte, uint32) { return k.Line(dst, n), 0 },
}

// fetch answers f from the core, in dst's storage; a kind no Fetch names is
// answered with nothing
func (ss *session) fetch(f *wire.Fetch, dst []byte) (*wire.Fetched, []byte) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	m := &wire.Fetched{Session: ss.id, Kind: f.Kind, N: f.N}
	if int(f.Kind) < len(fetchers) && fetchers[f.Kind] != nil {
		dst, m.Set = fetchers[f.Kind](ss.core, f.N, dst[:0])
		m.Data = string(dst)
	}
	return m, dst
}

// answered notes that v's client was sent a selection: its terminal has that once the
// client acknowledges an update made since, the one after any now in flight
func (ss *session) answered(v *view) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	v.asks = max(v.asks, rounds-1)
}

func (ss *session) entry() wire.Session {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return wire.Session{ID: ss.id, Cols: int(ss.state.Cols), Rows: int(ss.state.Rows), Clients: len(ss.views), Title: clean(ss.title, wire.MaxName)}
}

// owed appends to dst what v may be sent now: a title that moved, and the rows
// changed, unless its last update waits for an Ack or a synchronized update
// holds them. v is done, and off the session, once the program ended and v is
// behind no more: its client is owed the end alone.
func (ss *session) owed(v *view, dst []byte) (_ []byte, done bool) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	return ss.due(v, dst)
}

// due is owed under the lock
func (ss *session) due(v *view, dst []byte) (_ []byte, done bool) {
	if v.gone {
		return dst, false
	}
	if v.titles != ss.retold {
		v.titles = ss.retold
		dst = wire.Append(dst, &wire.Title{Session: ss.id, Text: ss.title})
	}
	for i := range v.asked {
		if a := &v.asked[i]; !a.Sent {
			a.Sent = true
			dst = wire.Append(dst, &wire.Asked{Session: ss.id, N: a.N, Sel: a.Sel})
		}
	}
	if v.seq > 0 && v.edits != ss.state.Edits && v.c.lines.Load() {
		dst = ss.lines(v, dst)
	}
	if ss.owes(v) {
		first := v.seq == 0
		if dst = ss.update(v, dst); first {
			dst = ss.last(v, dst)
		}
	}
	if !ss.ended || ss.behind(v) {
		return dst, false
	}
	ss.leave(v)
	return dst, true
}

// owes is whether v may be sent an update now; under the lock
func (ss *session) owes(v *view) bool { return !v.waiting && !ss.held && !v.gone && ss.behind(v) }

// behind is whether v has an update to come: of rows changed, of a state it was not
// sent, or, the program ended, of neither, for its client to acknowledge while it may
// ask for a selection yet; under the lock
func (ss *session) behind(v *view) bool {
	return v.damaged() || v.state != ss.state && ss.news(v) || ss.ended && v.asks > 0
}

// news is whether a state that is another is so to v's client: how many lines an editor said is none
// to one that is told of no line
func (ss *session) news(v *view) bool {
	st := v.state
	if !v.c.lines.Load() {
		st.Edits = ss.state.Edits
	}
	return st != ss.state
}

// lines appends to dst those that an editor said since v's client was told of one, as many as the core
// holds
func (ss *session) lines(v *view, dst []byte) []byte {
	if ss.state.Edits-v.edits > core.EditsHeld {
		v.edits = ss.state.Edits - core.EditsHeld
	}
	for v.edits != ss.state.Edits {
		v.edits++
		text, e := ss.core.Edit(nil, v.edits)
		dst = wire.Append(dst, &wire.Line{Session: ss.id, N: int(e.Asked), X: int(e.X), Text: string(text)})
	}
	return dst
}

// last appends to dst the last of them, for a client just attached, where no command began since
func (ss *session) last(v *view, dst []byte) []byte {
	if v.edits = ss.state.Edits; v.edits > 0 && v.c.lines.Load() {
		if _, e := ss.core.Edit(nil, v.edits); e.Commands == ss.state.Commands {
			v.edits--
			return ss.lines(v, dst)
		}
	}
	return dst
}

// unsaid is the lines that v's client is still to be told, for the server after this one, whose core has
// none: v stays as it is, should there be no such server
func (ss *session) unsaid(v *view) []byte {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if v.seq == 0 || v.edits == ss.state.Edits || !v.c.lines.Load() {
		return nil
	}
	was := *v
	return ss.lines(&was, nil)
}

// update appends v's update: the lines scrolled and the rows marked since its
// last, read from the core now with the extras of those that may hold one. v
// is owed nothing then, and waits for its Ack.
func (ss *session) update(v *view, dst []byte) []byte {
	if v.state.Copies != ss.state.Copies {
		v.asks = rounds
	}
	v.seq++
	u := &ss.u
	u.Recolored = v.state.CursorColor != ss.state.CursorColor
	u.Edited = v.state.Edits != ss.state.Edits && v.c.lines.Load()
	v.waiting, v.state = true, ss.state
	rows := int(ss.state.Rows)
	ss.wraps, ss.planes = ss.core.Wraps(ss.wraps, 0, rows), ss.core.Planes(ss.planes, 0, rows)
	ss.sent = slices.Grow(ss.sent[:0], len(v.dirty))[:len(v.dirty)]
	held := 0 // the words up to the last that marks a row: none where no row sent may hold an extra
	for i, w := range v.dirty {
		if ss.sent[i] = w & ss.planes[i]; ss.sent[i] != 0 {
			held = i + 1
		}
	}
	u.Session, u.Seq, u.Scrolled, u.State, u.Wraps, u.Dirty, u.Planes = ss.id, v.seq, v.scrolled, ss.state, ss.wraps, v.dirty, ss.sent[:held]
	dst = wire.Append(dst, u)
	clear(v.dirty)
	v.scrolled = 0
	return dst
}

func (ss *session) rowAt(y int) []core.Cell {
	ss.core.Rows(ss.row, y, 1)
	return ss.row
}

func (ss *session) extraAt(y int) []core.Extra {
	ss.core.Extras(ss.extras, y, 1)
	return ss.extras
}

// read feeds the core what the program writes, a read at a time under the
// lock, until the program ends
func (ss *session) read() {
	gate := &ss.srv.gate
	buf := make([]byte, readSize)
	gate.enter()
	for {
		n, err := ss.prog.Read(buf)
		if n > 0 {
			ss.feed(buf[:n])
		}
		if err == pty.ErrHeld {
			gate.pass()
		} else if err == pty.ErrInput {
			ss.mu.Lock()
			ss.inputs()
			ss.mu.Unlock()
		} else if err != nil {
			break
		}
	}
	gate.leave()
	status := ss.prog.Wait()
	gate.enter()
	ss.end(status)
	gate.leave()
}

func (ss *session) feed(p []byte) {
	ss.mu.Lock()
	ss.fed.Add(1)
	ss.core.Feed(p)
	bells, dirs := ss.state.Bells, ss.state.Dirs
	ss.collect()
	ss.replies = ss.core.Replies(ss.replies[:0]) // with those collect had it make
	if ss.state.Dirs != dirs {
		ss.said = heard(string(ss.core.Dir(nil)))
		ss.said.Group = ss.prog.Group() // which asks of the terminal alone, and waits for nothing
	}
	if len(ss.views) == 0 && !ss.isFresh() { // no one sees it
		ss.wrote = ss.wrote || slices.ContainsFunc(ss.dmg, func(w uint64) bool { return w != 0 })
		ss.rang = ss.rang || ss.state.Bells != bells
	}
	if !ss.looks || ss.mayHide() && time.Until(ss.lookAt) > lookSoon {
		ss.lookIn(lookSoon)
	}
	ss.mu.Unlock()
	if len(ss.replies) > 0 {
		ss.queue(ss.replies)
	}
}

// isFresh is whether the session was brought back just now, so that what it writes is its shell's
// first prompt; under the lock
func (ss *session) isFresh() bool {
	if !ss.fresh.IsZero() && time.Since(ss.fresh) > freshMost {
		ss.fresh = time.Time{}
	}
	return !ss.fresh.IsZero()
}

// inputs asks the kernel how the terminal takes what is typed, and has the clients told where that is
// with no echo, or is so no more. It tells of no change by itself: so it is asked as the reader has read all
// there is and is about to wait, with each look behind what was written, and as something is typed. Under
// the lock, which it holds for one system call.
func (ss *session) inputs() {
	was := ss.tty
	if ss.ended { // and its terminal is closed
		return
	}
	if ss.tty = ss.prog.Input(); (ss.tty == pty.InputHidden) != (was == pty.InputHidden) {
		ss.collect()
	}
	if ss.tty != was && ss.mayHide() {
		ss.lookIn(lookSoon)
	}
}

// mayHide is whether a client may take what is typed for a shell's line though a program that is about to
// read a password has it: a prompt was marked last, and no shell's editor has the terminal. Under the lock.
func (ss *session) mayHide() bool {
	return ss.tty == pty.InputLine && !ss.ended && (ss.state.Mark == core.MarkPrompt || ss.state.Mark == core.MarkLine)
}

// lookIn has the tree tell of the session anew in d, and lookNext after it last did at the
// soonest, but where a password may be read next; under the lock
func (ss *session) lookIn(d time.Duration) {
	ss.looks = true
	if !ss.mayHide() {
		d = max(d, time.Until(ss.looked.Add(lookNext)))
	}
	if ss.lookAt = time.Now().Add(d); ss.look == nil {
		ss.look = time.AfterFunc(d, ss.tally)
	} else {
		ss.look.Reset(d)
	}
}

// tally has the tree tell of the session anew, the kernel asked of its program with nothing
// held
func (ss *session) tally() {
	ss.srv.gate.enter()
	defer ss.srv.gate.leave()
	ss.mu.Lock()
	ss.looks, ss.looked = false, time.Now()
	ss.inputs()
	ss.mu.Unlock()
	name, dir, group, again := ss.prog.Foreground()
	is := ss.runsNow(name)
	ss.entitle(group)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if again > 0 && !ss.looks && !ss.ended {
		ss.lookIn(again)
	}
	if ss.seen != ss.fed.Load() && !ss.looks && ss.mayHide() { // and once with nothing written for so long
		ss.lookIn(lookSoon)
	}
	ss.tells(name, is, dir, group)
	ss.srv.mu.Lock()
	ss.srv.kept.wrote()
	ss.srv.mu.Unlock()
	ss.settle()
}

// settle has the memory of the lines its core let go of handed back, where they are as many as
// shedMost: once a look finds nothing came since the one before; under the lock
func (ss *session) settle() {
	was := ss.seen
	ss.seen = ss.fed.Load()
	switch {
	case ss.shed < shedMost:
	case ss.seen == was:
		ss.shed = 0
		ss.srv.handBack()
	case !ss.looks:
		ss.lookIn(lookSoon)
	}
}

// leftBy is what is kept of a session's program for a server after this one beside its name: its arguments, where the settings
// have them typed again; the directory it was begun in, where they name it, "" else; and whether it is a shell at its
// prompt, with which nothing is lost
type leftBy struct {
	args []string
	from string
	rest bool
}

// runsNow is that of the program in the foreground, of name. A shell's arguments are looked at and not kept; no other's
// are looked at. The kernel is asked with nothing held.
func (ss *session) runsNow(name string) (is leftBy) {
	name = clean(name, wire.MaxName)
	lines, again := ss.srv.cfg.Restore.Programs[name]
	_, shell := shellNames[name]
	if again {
		is.from = ss.prog.Begun()
	}
	if !shell && !slices.ContainsFunc(lines, func(a config.Again) bool { return a.Takes() }) {
		return is
	}
	of, args := ss.prog.Arguments()
	if clean(of, wire.MaxName) != name { // another came meanwhile
		return leftBy{}
	}
	is.args, is.rest = ss.srv.keeps(name, args), shell && prompts(args)
	return is
}

// keeps is args, a program's of name, where a line of the settings has them typed again
func (s *server) keeps(name string, args []string) []string {
	if slices.ContainsFunc(s.cfg.Restore.Programs[name], func(a config.Again) bool { return a.Takes() && a.Fits(args) }) {
		return args
	}
	return nil
}

// tells has the tree tell of the session as it is, name, is, dir and group its program's; under the lock
func (ss *session) tells(name string, is leftBy, dir string, group int) {
	s := ss.srv
	s.mu.Lock()
	defer s.mu.Unlock()
	if name != "" {
		ss.keep = is
	}
	if p := ss.facts(name, dir, group); s.sessions[ss.id] == ss { // neither killed meanwhile nor ended
		s.tell(ss, p)
		ss.place()
	}
}

// facts is what there is to tell of the session, name, dir and group its program's, or as they
// were known last where they are not; under the lock and the server's mu
func (ss *session) facts(name, dir string, group int) wire.Pane {
	p := wire.Pane{ID: ss.id, Copies: ss.state.Copies, Wrote: ss.wrote, Rang: ss.rang, Ended: ss.ran, Failed: ss.failed, Synced: ss.pane.Synced, Command: ss.command,
		Program: clean(name, wire.MaxName), Title: clean(ss.title, wire.MaxName)}
	if p.Program == "" {
		p.Program = ss.pane.Program
	}
	p.Dir, p.Host = ss.dirOf(dir, group)
	return p
}

// dirOf is the directory of the program of process group group, 0 for the one known last, and the
// machine that is on, "" for this one. On this one it is dir, the kernel's word, which holds for
// any program; that knows of another machine only where its ssh runs, so there it is the shell's,
// and here as well where the kernel says nothing. Under the lock.
func (ss *session) dirOf(dir string, group int) (path, host string) {
	if group > 0 {
		ss.group = group
	}
	word := said{}
	if ss.said.Group == ss.group {
		word = ss.said
	}
	if dir != "" && len(dir) <= wire.MaxDir {
		ss.local = dir
	} else if dir == "" && word.Dir != "" && word.Host == "" {
		ss.local = word.Dir
	}
	if word.Host != "" {
		return word.Dir, word.Host
	}
	return ss.local, ""
}

// entitles takes the title that was just set for that of the program in the foreground; under the lock
func (ss *session) entitles() {
	ss.title, ss.retold = string(ss.core.Title(nil)), ss.retold+1
	if ss.front = 0; ss.prog != nil {
		ss.front = ss.prog.Group()
	}
	ss.titles = slices.DeleteFunc(ss.titles, func(t titled) bool { return t.group == ss.front })
	ss.titles = append(ss.titles, titled{ss.title, ss.front})
}

// entitle has the session's title be that of process group group, which has the terminal now, or else of the
// nearest above it that set one, "" for none: so a title goes with its program, as an ssh's far shell sets one and
// none takes it back, and comes again with one that was stopped. The kernel is asked with nothing held.
func (ss *session) entitle(group int) {
	ss.mu.Lock()
	all, set, same := slices.Clone(ss.titles), ss.state.Titles, group == 0 || group == ss.front || len(ss.titles) == 0
	ss.mu.Unlock()
	if same {
		return
	}
	all = slices.DeleteFunc(all, func(t titled) bool { return t.group != 0 && !ss.prog.Lives(t.group) })
	of := make([]int, len(all))
	for i, t := range all {
		of[i] = t.group
	}
	found, known := ss.prog.Above(group, of)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if !known || set != ss.state.Titles { // one set meanwhile is its title, and has another look come
		return
	}
	ss.front, ss.titles = group, all
	text := ""
	if i := slices.Index(of, found); i >= 0 {
		text = all[i].text
	}
	if text != ss.title {
		ss.title, ss.retold = text, ss.retold+1
		for _, v := range ss.views {
			v.c.wake()
		}
	}
}

// heard is the directory an OSC 7 tells, and its machine: a file's URI, whose path is its bytes
// as they are or by %XX. Any other tells none, nor does one longer than is told.
func heard(uri string) (w said) {
	rest, ok := strings.CutPrefix(uri, "file://")
	at := strings.IndexByte(rest, '/')
	if !ok || at < 0 {
		return w
	}
	var path []byte
	for b := []byte(rest[at:]); len(b) > 0; b = b[1:] {
		if b[0] == '%' && len(b) > 2 {
			if n, err := strconv.ParseUint(string(b[1:3]), 16, 8); err == nil {
				b, path = b[2:], append(path, byte(n))
				continue
			}
		}
		path = append(path, b[0])
	}
	if len(path) > wire.MaxDir || slices.Contains(path, 0) {
		return w
	}
	name, _ := os.Hostname()
	if w.Dir = string(path); !sameHost(rest[:at], name) {
		w.Host = cmp.Or(clean(rest[:at], wire.MaxName), "?")
	}
	return w
}

// sameHost is whether host is this machine, name: a shell gives a machine's name whole or as far
// as its first dot, and none, or localhost, for its own
func sameHost(host, name string) bool {
	if host == "" || strings.EqualFold(host, "localhost") || strings.EqualFold(host, name) {
		return true
	}
	a, _, whole := strings.Cut(host, ".")
	b, _, too := strings.Cut(name, ".")
	return whole != too && strings.EqualFold(a, b)
}

// asked is the session's facts as they are now, for the client alone that asked, with all that its
// program wrote before: a prompt's program asks as soon as its shell has said how a command ended,
// and may be here ahead of that
func (ss *session) asked() *wire.Facts {
	for end := time.Now().Add(feedMost); !ss.prog.Settled() && time.Now().Before(end); {
		time.Sleep(feedStep)
	}
	reads, _ := readsLine(ss.prog.Reader())
	reads = reads && ss.lined.Load() != ss.fed.Load()+1
	name, dir, group, _ := ss.prog.Foreground()
	ss.entitle(group)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.inputs()
	ss.srv.mu.Lock()
	defer ss.srv.mu.Unlock()
	p := ss.facts(name, dir, group)
	p.Reads, p.NoEcho = reads, ss.tty == pty.InputHidden
	return &wire.Facts{Pane: p, CursorColor: ss.state.CursorColor, Line: string(ss.core.Line(nil, ss.state.Commands))}
}

// clean is text as a line may hold it, most bytes at most
func clean(text string, most int) string {
	text = strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	if len(text) > most {
		for !utf8.RuneStart(text[most]) {
			most--
		}
		text = text[:most]
	}
	return text
}

// collect takes the core's damage into every view and wakes the clients that
// may be sent something; under the lock
func (ss *session) collect() {
	var scrolled int
	ss.dmg, scrolled = ss.core.Damage(ss.dmg)
	st := ss.core.State()
	resized := st.Cols != ss.state.Cols || st.Rows != ss.state.Rows
	titled := st.Titles != ss.state.Titles
	if titled {
		ss.entitles()
	}
	if resized {
		ss.row, ss.extras = make([]core.Cell, st.Cols), make([]core.Extra, st.Cols)
	}
	if st.Cols == ss.state.Cols { // the lines that left the screen and are not held: of a new width none is told
		ss.shed += int(int32(st.Lines-ss.state.Lines)) + int(ss.state.History-st.History)
	}
	for n := rune(len(ss.names)); n < rune(st.Clusters); n++ {
		ss.name = ss.core.Cluster(ss.name[:0], core.ClusterFirst+n)
		ss.names = append(ss.names, string(ss.name))
	}
	if st.Commands != ss.state.Commands || st.Mark != ss.state.Mark {
		ss.timed(st)
	}
	if st.Asks != ss.asks {
		ss.asksFor(st)
	}
	st.Asks, st.Asked = 0, 0 // no client's to know, who would be owed an update
	if ss.tty == pty.InputHidden {
		st.Modes |= wire.ModeNoEcho
	}
	edited := st.Edits != ss.state.Edits
	ss.state = st
	ss.modes.Store(uint64(st.Modes) | uint64(st.Keys)<<32)
	if on := st.Modes&core.ModeSynchronized != 0; on != ss.syncOn {
		ss.syncOn, ss.held = on, on
		ss.syncGen++
		if gen := ss.syncGen; on {
			time.AfterFunc(syncMax, func() { ss.release(gen) })
		}
	}
	rows := int(st.Rows)
	for _, v := range ss.views {
		if resized {
			v.dirty, v.scrolled = all(v.dirty, rows), 0
		} else {
			v.owe(ss.dmg, scrolled, rows)
		}
		if edited && !v.c.lines.Load() {
			v.edits = st.Edits
		}
		if titled || edited && v.edits != st.Edits || ss.owes(v) {
			v.c.wake()
		}
	}
}

// release lets the updates go, though the synchronized update gen is open still
func (ss *session) release(gen uint32) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if gen != ss.syncGen || !ss.held {
		return
	}
	ss.held = false
	for _, v := range ss.views {
		if ss.owes(v) {
			v.c.wake()
		}
	}
}

// end follows the program's: the session leaves the server, kept for each client
// attached until that is sent what it is owed and the status, endGrace at most
func (ss *session) end(status int) {
	ss.prog.Close()
	close(ss.done)
	srv := ss.srv
	ss.mu.Lock()
	ss.ended, ss.status, ss.held = true, status, false
	ss.syncGen++
	srv.part(ss)
	for _, v := range ss.views {
		v.late = time.AfterFunc(srv.grace, func() { ss.expire(v) })
		v.c.wake()
	}
	ss.spent()
	ss.mu.Unlock()
	srv.idle()
}

// spent is settle for a session that ended: all its lines go once the server keeps it for no
// client. Called as each of those lets it go, under the lock.
func (ss *session) spent() {
	if !ss.ended || len(ss.views) > 0 || ss.shed+int(ss.state.History) < shedMost {
		return
	}
	s := ss.srv
	s.mu.Lock()
	kept := s.past[ss.id] == ss // for one that reads the tree
	s.mu.Unlock()
	if !kept {
		ss.shed = 0
		s.handBack()
	}
}

// part takes ss, whose program ended, off the server, and its pane out of the tree. Where it
// set a selection and a client reads the tree, that may fetch it yet: it is kept for that,
// grace at most, and told of once more where the tree did not tell of the selection. Under
// ss's lock.
func (s *server) part(ss *session) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if delete(s.past, ss.id); s.sessions[ss.id] == ss {
		s.kept.miss()
		delete(s.sessions, ss.id)
		s.tree.close(ss.id)
		s.resync()
		s.changed()
	}
	read := false
	for c := range s.conns {
		read = read || c.watches
	}
	if ss.state.Copies == 0 || !read {
		return
	}
	s.past[ss.id] = ss
	time.AfterFunc(s.grace, func() {
		s.mu.Lock()
		delete(s.past, ss.id)
		s.mu.Unlock()
		ss.mu.Lock()
		defer ss.mu.Unlock()
		ss.spent()
	})
	p := ss.pane
	p.Copies = ss.state.Copies
	s.tell(ss, p)
}

// expire lets the ended session go for v
func (ss *session) expire(v *view) {
	ss.srv.gate.enter()
	defer ss.srv.gate.leave()
	ss.drop(v)
	ss.over(v)
	v.c.wake()
}

// over has the client of v, which is off the ended session, owed the end alone from here on:
// whatever holds v holds the session no more
func (ss *session) over(v *view) {
	v.c.mu.Lock()
	defer v.c.mu.Unlock()
	v.ss, v.exited = nil, wire.Exited{Session: ss.id, Status: ss.status}
}

// queue sends p to the program after what it has not taken, and reports whether it did: with
// inputMax waiting, more is dropped, as a program that reads nothing would never take it
func (ss *session) queue(p []byte) bool {
	ss.inMu.Lock()
	takes := len(ss.in) < inputMax
	if takes {
		ss.in = append(ss.in, p...)
	}
	ss.inMu.Unlock()
	select {
	case ss.inKick <- struct{}{}:
	default:
	}
	return takes
}

// write writes the input queued as the program takes it, waiting in the poller
// while its terminal's input is full
func (ss *session) write() {
	for {
		select {
		case <-ss.inKick:
		case <-ss.done:
			return
		}
		ss.srv.gate.enter()
		for {
			ss.inMu.Lock()
			p := ss.in
			ss.inMu.Unlock()
			if len(p) == 0 {
				break
			}
			if ss.prog.Turned() {
				ss.mu.Lock()
				ss.inputs()
				ss.mu.Unlock()
			}
			n, err := ss.prog.Write(p)
			ss.inMu.Lock()
			if ss.in = ss.in[n:]; err != nil && err != pty.ErrHeld || len(ss.in) == 0 && cap(ss.in) > readSize {
				ss.in = nil
			}
			ss.inMu.Unlock()
			if err != nil {
				break
			}
		}
		ss.srv.gate.leave()
	}
}

// all is m as n bits, every one set
func all(m []uint64, n int) []uint64 {
	m = slices.Grow(m[:0], (n+63)>>6)[:(n+63)>>6]
	for i := range m {
		m[i] = ^uint64(0)
	}
	if n&63 != 0 {
		m[len(m)-1] = 1<<(n&63) - 1
	}
	return m
}

// owe adds damage to what v is owed: its marks move up by the lines the screen
// scrolled, so they stay those of the rows as they lie, and the rows changed
// are marked
func (v *view) owe(rows []uint64, scrolled, n int) {
	if scrolled > 0 {
		w, b := scrolled>>6, uint(scrolled&63)
		for i := range v.dirty {
			var lo, hi uint64
			if i+w < len(v.dirty) {
				lo = v.dirty[i+w]
			}
			if i+w+1 < len(v.dirty) {
				hi = v.dirty[i+w+1]
			}
			v.dirty[i] = lo>>b | hi<<(64-b) // past 63, a shift is 0
		}
		v.scrolled = min(v.scrolled+scrolled, n)
	}
	for i, w := range rows {
		v.dirty[i] |= w
	}
}

// damaged is whether v is owed rows
func (v *view) damaged() bool {
	return v.scrolled > 0 || slices.ContainsFunc(v.dirty, func(w uint64) bool { return w != 0 })
}
