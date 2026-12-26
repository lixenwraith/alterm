//go:build linux || freebsd

package server

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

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
	State() pty.State
	Foreground() (name, dir string, again time.Duration)
}

func startProgram(argv []string, dir string, cols, rows int) (program, error) {
	p, err := pty.Start(argv, dir, cols, rows)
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

	pane wire.Pane // what the tree tells of it, under the server's mu,
	rev  uint64    // and the last change that it was part of

	mu      sync.Mutex
	core    core.Core
	state   core.State // as of the core's last bytes
	names   []string   // each cluster's runes, by its number, which a search reads it as
	name    []byte     // and one's, as the core gives them
	title   []byte
	views   []*view
	syncOn  bool   // the program holds a synchronized update open
	held    bool   // and its bound has not passed: updates wait
	syncGen uint32 // the one open, which the timer of an earlier one does not end
	ended   bool
	status  int
	dmg     []uint64
	wraps   []uint64
	planes  []uint64 // the rows that may hold an extra, and of them those an update sends
	sent    []uint64
	row     []core.Cell
	extras  []core.Extra
	u       wire.Update // made under the lock, its Row and Extra reading the core
	replies []byte      // the reader's

	fed    atomic.Uint64        // how often the core was fed, counted under the lock
	typist atomic.Pointer[view] // the client that typed last, whose size the session takes
	modes  atomic.Uint64        // State's modes, and its key flags above them, read by input without the lock

	inMu   sync.Mutex
	in     []byte // input the program has not taken
	inKick chan struct{}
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
	titles     uint32      // the session's titles as of the last it was sent
	asks       int         // the updates it acknowledges yet before it can have no selection left to ask for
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
// home, at a's size. run reads it.
func (s *server) open(a *wire.Attach) (*session, error) {
	s.mu.Lock()
	err, beside := s.takes(a.Place), s.sessions[a.To]
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	argv, dir := a.Argv, a.Dir
	if len(argv) == 0 {
		argv = []string{s.cfg.Shell}
		if argv[0] == "" {
			argv[0] = os.Getenv("SHELL")
		}
		if argv[0] == "" {
			argv[0] = "/bin/sh"
		}
	}
	if dir == "" && a.Side != 0 {
		dir = beside.where()
	}
	if dir == "" {
		if dir, _ = os.UserHomeDir(); dir == "" {
			dir = "/"
		}
	}
	cols, rows := clamp(a.Cols, a.Rows)
	prog, err := s.start(argv, dir, cols, rows)
	if err != nil {
		return nil, err
	}
	ss := s.newSession(prog, vt.New(cols, rows, s.cfg.History))
	ss.argv, ss.dir = argv, dir
	ss.pane = wire.Pane{Program: filepath.Base(argv[0]), Dir: dir}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err = s.takes(a.Place); err != nil { // no more, since it was asked first
		prog.Close()
		return nil, err
	}
	s.last++
	s.tree.plant(s.last, a.Place)
	ss.id, ss.pane.ID, ss.rev = s.last, s.last, s.tree.Rev
	s.sessions[ss.id] = ss
	s.changed()
	return ss, nil
}

// takes is why no session can be started at p, nil where one can; under mu
func (s *server) takes(p wire.Place) error {
	if len(s.sessions) >= wire.MaxSessions {
		return fmt.Errorf("a server has %d sessions at most", wire.MaxSessions)
	}
	return s.tree.takes(p)
}

// where is the directory the session's program is in, as the kernel has it now or else as
// it was told last, "" where there is none
func (ss *session) where() string {
	_, dir, _ := ss.prog.Foreground()
	if dir == "" {
		ss.srv.mu.Lock()
		dir = ss.pane.Dir
		ss.srv.mu.Unlock()
	}
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return ""
	}
	return dir
}

// newSession is prog and the core that reads it, of no number yet
func (s *server) newSession(prog program, k core.Core) *session {
	ss := &session{srv: s, prog: prog, done: make(chan struct{}), core: k, inKick: make(chan struct{}, 1)}
	ss.u.Row, ss.u.Extra = ss.rowAt, ss.extraAt
	ss.collect()
	return ss
}

// run reads the program and writes it its input, until it ends
func (ss *session) run() {
	go ss.read()
	go ss.write()
}

// join attaches c as a asks, and returns the session's size, or no view of one that
// ended. What c is sent first is every row and the state as they are now; the client
// that made the session is its typist, and its program is read from here on, so all
// it does is news to that client.
func (ss *session) join(c *conn, a *wire.Attach, made bool) (*view, int, int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if ss.ended {
		return nil, 0, 0
	}
	v := &view{c: c, ss: ss}
	v.cols, v.rows = clamp(a.Cols, a.Rows)
	if typed := ss.shown(c, a.N); typed || made {
		ss.typist.Store(v)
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
// group is the last shown. It reports whether c is the client that typed last in the tab.
func (ss *session) shown(c *conn, n uint32) (typed bool) {
	s := ss.srv
	s.mu.Lock()
	defer s.mu.Unlock()
	g, tb := s.tree.pane(ss.id)
	if tb == nil { // killed meanwhile
		return false
	}
	c.group, s.tree.Last = g.ID, g.ID
	c.owed(n)
	return tb.typist == c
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
	if v.late != nil {
		v.late.Stop()
		v.late = nil // it holds the session
	}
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
	if len(enc) > 0 {
		if ev.Type != terminal.EventFocus && ss.typist.Load() != v && !ss.srv.gate.shut.Load() { // a core saved keeps its size
			v.c.types(ss.id)
		}
		ss.queue(enc)
	}
	if cap(enc) > readSize {
		return nil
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
	return wire.Session{ID: ss.id, Cols: int(ss.state.Cols), Rows: int(ss.state.Rows), Clients: len(ss.views), Title: string(ss.title)}
}

// owed appends to dst what v may be sent now: a title that moved; the rows
// changed, unless its last update waits for an Ack or a synchronized update
// holds them; and once the program ended and v is behind no more, its status,
// after which v is done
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
	if v.titles != ss.state.Titles {
		v.titles = ss.state.Titles
		dst = wire.Append(dst, &wire.Title{Session: ss.id, Text: string(ss.title)})
	}
	if ss.owes(v) {
		dst = ss.update(v, dst)
	}
	if !ss.ended || ss.behind(v) {
		return dst, false
	}
	ss.leave(v)
	return wire.Append(dst, &wire.Exited{Session: ss.id, Status: ss.status}), true
}

// owes is whether v may be sent an update now; under the lock
func (ss *session) owes(v *view) bool { return !v.waiting && !ss.held && !v.gone && ss.behind(v) }

// behind is whether v has an update to come: of rows changed, of a state it was not
// sent, or, the program ended, of neither, for its client to acknowledge while it may
// ask for a selection yet; under the lock
func (ss *session) behind(v *view) bool {
	return v.damaged() || v.state != ss.state || ss.ended && v.asks > 0
}

// update appends v's update: the lines scrolled and the rows marked since its
// last, read from the core now with the extras of those that may hold one. v
// is owed nothing then, and waits for its Ack.
func (ss *session) update(v *view, dst []byte) []byte {
	if v.state.Copies != ss.state.Copies {
		v.asks = rounds
	}
	v.seq++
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
	u := &ss.u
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
	ss.replies = ss.core.Replies(ss.replies[:0])
	ss.collect()
	ss.mu.Unlock()
	if len(ss.replies) > 0 {
		ss.queue(ss.replies)
	}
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
		ss.title = ss.core.Title(ss.title[:0])
	}
	if resized {
		ss.row, ss.extras = make([]core.Cell, st.Cols), make([]core.Extra, st.Cols)
	}
	for n := rune(len(ss.names)); n < rune(st.Clusters); n++ {
		ss.name = ss.core.Cluster(ss.name[:0], core.ClusterFirst+n)
		ss.names = append(ss.names, string(ss.name))
	}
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
		if titled || ss.owes(v) {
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
	srv.mu.Lock()
	if srv.sessions[ss.id] == ss {
		delete(srv.sessions, ss.id)
		srv.tree.close(ss.id)
		srv.changed()
	}
	srv.mu.Unlock()
	ss.mu.Lock()
	ss.ended, ss.status, ss.held = true, status, false
	ss.syncGen++
	for _, v := range ss.views {
		v.late = time.AfterFunc(srv.grace, func() { ss.expire(v) })
		v.c.wake()
	}
	ss.mu.Unlock()
	srv.idle()
}

// expire lets the ended session go for v, whose client is owed the end alone from
// here on: whatever holds v holds the session no more
func (ss *session) expire(v *view) {
	ss.srv.gate.enter()
	defer ss.srv.gate.leave()
	ss.drop(v)
	v.c.mu.Lock()
	v.ss, v.exited = nil, wire.Exited{Session: ss.id, Status: ss.status}
	v.c.mu.Unlock()
	v.c.wake()
}

// queue sends p to the program after what it has not taken: with inputMax
// waiting, more is dropped, as a program that reads nothing would never take it
func (ss *session) queue(p []byte) {
	ss.inMu.Lock()
	if len(ss.in) < inputMax {
		ss.in = append(ss.in, p...)
	}
	ss.inMu.Unlock()
	select {
	case ss.inKick <- struct{}{}:
	default:
	}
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
