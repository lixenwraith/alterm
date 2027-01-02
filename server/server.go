//go:build linux || freebsd

// Package server owns the sessions: each a program on a pseudo-terminal and the
// core that reads it. Clients reach it over a socket in a directory the user's
// alone and speak package wire; each is sent the rows that changed, one update
// in flight, and a program is sent its input as the modes it set ask. It ends
// with its last session. doc/server.md has its flow.
package server

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"golang.org/x/sys/unix"
)

const (
	readSize   = 64 << 10         // a connection's reads, and a session's: what its core is fed under the lock at a time
	startGrace = 10 * time.Second // how long a server no client has reached waits for one
)

// Run is the server from its socket's making to its last session's end. Run as
// `alterm -server`, it makes the socket, hands it to that command started again
// in a session of its own, detached from whoever started it, and returns: the
// copy serves. Where a server holds the socket already, it returns at once. A
// server that is to be another binary runs that with a role behind -server.
func Run(cfg config.Config, role ...string) error {
	path := config.Socket()
	if len(role) > 0 {
		return takeOver(cfg, path, role)
	}
	if ln, lock := inherited(path); ln != nil {
		defer lock.Close()
		s := newServer(cfg, ln, lock)
		s.back = make(chan struct{})
		go s.bringBack(path)
		return s.serve(path)
	}
	ln, lock, err := listen(path)
	if errors.Is(err, errServing) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	defer ln.Close()
	return detach(ln, lock, cfg)
}

// errServing is a server holding the socket's directory already
var errServing = errors.New("a server holds the socket")

// listen takes the socket's directory, and listens on the socket
func listen(path string) (*net.UnixListener, *os.File, error) {
	dir := filepath.Dir(path)
	if err := os.Mkdir(dir, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, nil, err
	}
	lock, err := own(dir)
	if err != nil {
		if !errors.Is(err, errServing) {
			err = fmt.Errorf("the socket's directory %s %w", dir, err)
		}
		return nil, nil, err
	}
	os.Remove(path) // left by a server that ended without removing it
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		lock.Close()
		return nil, nil, err
	}
	return ln, lock, nil
}

// own is dir locked against a second server for as long as it is held open, refused where it is
// not the user's alone
func own(dir string) (*os.File, error) {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("cannot be opened: %w", err)
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err == nil && (int(st.Uid) != os.Getuid() || st.Mode&0o077 != 0) {
		err = errors.New("is not the user's alone")
	}
	if err == nil {
		if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); errors.Is(err, unix.EWOULDBLOCK) {
			err = errServing
		}
	}
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), dir), nil
}

// inherited is the socket and the lock Run hands the server it starts, as its
// descriptors 3 and 4, or nil where this process was handed none
func inherited(path string) (*net.UnixListener, *os.File) {
	sa, err := unix.Getsockname(3)
	if un, ok := sa.(*unix.SockaddrUnix); err != nil || !ok || un.Name != path {
		return nil, nil
	}
	if on, err := unix.GetsockoptInt(3, unix.SOL_SOCKET, unix.SO_ACCEPTCONN); err != nil || on == 0 {
		return nil, nil
	}
	f := os.NewFile(3, path)
	ln, err := net.FileListener(f)
	f.Close()
	if err != nil {
		return nil, nil
	}
	unix.CloseOnExec(4)
	return ln.(*net.UnixListener), os.NewFile(4, filepath.Dir(path))
}

// detach starts this command again as the server, `alterm -server` reading
// the settings file read here, in a session of its own with no terminal,
// holding the socket and its lock
func detach(ln *net.UnixListener, lock *os.File, cfg config.Config) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	sock, err := ln.File()
	if err != nil {
		return err
	}
	defer sock.Close()
	ln.SetUnlinkOnClose(false) // the socket is the server's now
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer null.Close()
	argv := command(exe, cfg.File)
	if cfg.Refused != nil {
		argv = slices.Insert(argv, 1, "-anyway")
	}
	p, err := os.StartProcess(exe, argv, &os.ProcAttr{Dir: "/", Env: os.Environ(),
		Files: []*os.File{null, null, null, sock, lock}, Sys: &syscall.SysProcAttr{Setsid: true}})
	if err != nil {
		return err
	}
	return p.Release()
}

// command is exe run as a server that reads the settings file, in a role where it has one
func command(exe, settings string, role ...string) []string {
	argv := []string{exe, "-server"}
	if settings != "" {
		argv = append(argv, "-config", settings)
	}
	return append(argv, role...)
}

// server is the sessions and the clients connected
type server struct {
	cfg   config.Config
	uid   int           // the user served: a peer of any other is refused
	grace time.Duration // endGrace
	backs time.Duration // backWait
	ln    *net.UnixListener
	lock  *os.File // the socket's directory
	start func(id, over uint32, argv []string, dir string, cols, rows int) (program, error)

	served func() string // what a window is told of the settings as they were read (config.Served)
	colors []uint32      // the settings', as wire.Colors has a client's
	may    uint8         // what the settings let a program do with the system's selections

	gate      gate        // which a hand-over shuts
	replacing atomic.Bool // one is under way

	ends []os.Signal   // those that tell it to end
	back chan struct{} // closed once what was kept is brought back, nil in a server that brings back nothing
	kept *shelf        // where it keeps its sessions for the next one, nil for nowhere; under mu, as is
	says []wire.Report // all there was to tell of that, and how much of it alterm ls was told
	read int

	collect    func()      // debug.FreeOSMemory
	collecting atomic.Bool // it is to run

	sizing sync.Mutex // held as a client's sizes are given to a tab's sessions, ahead of any other

	mu       sync.Mutex
	tree     tree
	sessions map[uint32]*session // that of each of its panes
	past     map[uint32]*session // ended, with a selection set, while a client may yet fetch that
	conns    map[*conn]bool
	awaited  map[*conn]bool // those that left to come back as another binary (conn.leaves)
	last     uint32         // the last session's number
	closing  bool
	synced   atomic.Bool // a tab has what is typed in one of its panes typed in each: set under mu
}

func newServer(cfg config.Config, ln *net.UnixListener, lock *os.File) *server {
	read, stamp := cfg, cfg.Stamp()
	if cfg.Off&config.FeatureSessions != 0 { // what ends with its window is not brought back
		cfg.Restore.Every = 0
	}
	s := &server{cfg: cfg, uid: os.Getuid(), grace: endGrace, backs: backWait, ln: ln, lock: lock, start: startProgram, ends: ends(), collect: debug.FreeOSMemory,
		sessions: make(map[uint32]*session), past: make(map[uint32]*session), conns: make(map[*conn]bool), awaited: make(map[*conn]bool), colors: make([]uint32, core.PaletteLen),
		served: func() string { return read.Served(stamp).String() }}
	own := func(i int, c color.RGB) { s.colors[i] = 1<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B) }
	for i, c := range cfg.Colors.Palette {
		own(i, c)
	}
	own(256, cfg.Colors.Foreground)
	own(257, cfg.Colors.Background)
	if cfg.ProgramCopy {
		s.may |= core.MayCopy
	}
	if cfg.ProgramPaste {
		s.may |= core.MayPaste
	}
	return s
}

// serve accepts clients until no session and no client is left
func (s *server) serve(path string) error {
	defer os.Remove(path)
	defer s.leave()
	defer s.heed()()
	time.AfterFunc(startGrace, s.idle)
	s.gate.enter()
	defer s.gate.leave()
	for {
		nc, err := s.ln.AcceptUnix()
		switch {
		case errors.Is(err, net.ErrClosed):
			return nil
		case errors.Is(err, os.ErrDeadlineExceeded): // held
			s.gate.pass()
		case err != nil: // out of descriptors, say: the sessions go on
			time.Sleep(10 * time.Millisecond)
		default:
			s.gate.join()
			go s.serveConn(nc)
		}
	}
}

// handBack hands the memory that sessions let go of back to the system, which Go would do minutes
// later: in one collection for all that ask within lookNext, by when no timer holds a session that
// ended. It holds none of the server's locks.
func (s *server) handBack() {
	if s.collecting.CompareAndSwap(false, true) {
		time.AfterFunc(lookNext, func() {
			s.collecting.Store(false)
			s.collect()
		})
	}
}

// idle ends the server where it holds no session and no client. Where a session ended by itself
// just now it waits: a machine that goes down may have taken that, and tells the server next.
func (s *server) idle() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sessions) > 0 || len(s.conns) > 0 || s.closing || !s.isBack() {
		return
	}
	if d := s.kept.missing(); d > 0 {
		time.AfterFunc(d, s.idle)
		return
	}
	s.closing = true
	s.ln.Close()
}

// session is session id, or while that may be asked of one that ended
func (s *server) session(id uint32) *session {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ss := s.sessions[id]; ss != nil {
		return ss
	}
	return s.past[id]
}

// peerUID is the user of the process at the other end of nc, as the kernel had
// it when that process connected
func peerUID(nc *net.UnixConn) (int, error) {
	raw, err := nc.SyscallConn()
	if err != nil {
		return 0, err
	}
	uid, perr := -1, error(nil)
	if err := raw.Control(func(fd uintptr) { uid, perr = peer(int(fd)) }); err != nil {
		return 0, err
	}
	return uid, perr
}

// conn is a client's connection: what it asks, read on one goroutine and
// answered there, and what it is owed, written on another
type conn struct {
	s    *server
	nc   *net.UnixConn
	wmu  sync.Mutex    // one frame on the socket at a time
	kept []byte        // what a hold kept from going, a frame's rest first; under wmu
	kick chan struct{} // something may be owed
	done chan struct{} // the connection ended

	mu    sync.Mutex
	views map[uint32]*view // the sessions attached, by number

	// What it is told of the tree, under the server's mu: whether it reads that, is owed it whole,
	// and is to hear of an Attached first; the change it was told as far as; the last of its own
	// numbers done, and told; and the group of the session it attached to last. And for its
	// writer, that it may be owed something.
	watches, whole, hears bool
	reports               bool // it is told what the server says too, of which it heard so much
	heard                 int
	served                string      // and is owed what the server read of its settings (server.served), "" for nothing
	lines                 atomic.Bool // it is told of what an editor said it holds
	hellos, greets        bool        // it is told by a Hello that another alterm serves, and is owed that
	is                    string      // the alterm it said that it is, "" where another server heard that
	follows               bool        // it takes a Become
	pins                  bool        // its Trees have the pins
	becomes               string      // and is owed one, of this path
	led                   time.Time   // and was told one then, or to come back to another server
	told                  uint64
	did, said             uint32
	group                 uint32
	cameTo                uint32    // the group that it showed first,
	came                  time.Time // and when, zero once one that was to come back there is back as it
	moved                 atomic.Bool
	script                bool // it shows nothing, and is no client that typed last

	took bool // the reader's: its Attach made it the one whose sizes a tab takes that no one had shown

	answers atomic.Bool                 // it answers a program's question for a selection
	colors  atomic.Pointer[wire.Colors] // those it draws in, nil where it told none

	asked     atomic.Pointer[wire.Search] // the search asked for last, nil once answered or ended
	searching bool                        // a goroutine looks for it; under mu
	pace      pace                        // that goroutine's
	wheres    []wire.Where                // the cells asked for and not answered, looked for one after another; under mu,
	finding   bool                        // as is that another goroutine does so

	// The reader's: whether a Hello came, the frames read, where the next of them
	// lies and the most of them held at once, an answer, an event encoded, history's
	// rows and their extras, a fetch's bytes
	hello  bool
	buf    []byte
	at     int
	most   int
	ans    []byte
	enc    []byte
	cells  []core.Cell
	wraps  []uint64
	planes []uint64
	extras []core.Extra
	data   []byte
	out    []byte // the writer's
}

// serveConn serves a client until it leaves, and returns its connection, nil
// for a peer refused. Its caller joined the gate for it.
func (s *server) serveConn(nc *net.UnixConn) *conn {
	if uid, err := peerUID(nc); err != nil || uid != s.uid {
		nc.Close()
		s.gate.leave()
		return nil
	}
	c := s.newConn(nc)
	s.mu.Lock()
	if s.closing {
		s.mu.Unlock()
		nc.Close()
		s.gate.leave()
		return nil
	}
	s.conns[c] = true
	s.mu.Unlock()
	s.attend(c, c.read)
	return c
}

func (s *server) newConn(nc *net.UnixConn) *conn {
	return &conn{s: s, nc: nc, kick: make(chan struct{}, 1), done: make(chan struct{}), views: make(map[uint32]*view)}
}

// attend serves c, one of s's, by read, which returns as the client leaves
func (s *server) attend(c *conn, read func()) {
	defer s.gate.leave()
	go c.write()
	read()
	c.close()
	c.leaves()
	s.mu.Lock()
	delete(s.conns, c)
	s.mu.Unlock()
	s.idle()
}

// backWait is how long a client told to become another binary has to be back as that
const backWait = 10 * time.Second

// leaves ends, where the settings have no session outlast the window that shows it, the sessions of the group that the
// client showed and no other does, and with the last client all there are. A command of the command line's shows none. One
// told to come back as another binary counts as there until a window shows its group (session.shown), or for so long.
func (c *conn) leaves() {
	s := c.s
	if s.cfg.Off&config.FeatureSessions == 0 {
		return
	}
	c.alter(0, func(t *tree) (ends []uint32, _ []*tab, _ error) {
		if !c.watches || !c.reports {
			return nil, nil, nil
		}
		if d := s.backs - time.Since(c.led); d > 0 {
			for o := range s.conns {
				if o != c && o.cameTo == c.group && o.came.After(c.led) { // it is back before it was seen to leave
					o.came, c.watches = time.Time{}, false
					return nil, nil, nil
				}
			}
			s.awaited[c] = true
			time.AfterFunc(d, func() {
				s.gate.enter()
				defer s.gate.leave()
				c.leaves()
				s.idle()
			})
			return nil, nil, nil
		}
		last, shown, group := true, false, c.shows()
		for _, all := range [...]map[*conn]bool{s.conns, s.awaited} {
			for o := range all {
				if o != c && o.watches && o.reports {
					last, shown = false, shown || o.shows() == group
				}
			}
		}
		c.watches = false // for one that leaves beside it to be the last
		delete(s.awaited, c)
		for _, g := range slices.Clone(t.Groups) {
			if last || g.ID == group && !shown {
				of, _ := t.change(&wire.Change{Do: wire.GroupEnd, ID: g.ID})
				ends = append(ends, of...)
			}
		}
		return ends, nil, nil
	})
}

// shows is the group that the client shows: that of the session it attached to last, or the one that those it is attached to
// were sent to since, as it goes along and attaches to none anew; under the server's mu
func (c *conn) shows() (group uint32) {
	c.mu.Lock()
	defer c.mu.Unlock()
	group = c.group
	for id := range c.views {
		if g, _ := c.s.tree.pane(id); g != nil && g.ID == c.group {
			return g.ID
		} else if g != nil {
			group = g.ID
		}
	}
	return group
}

// wake tells the writer something may be owed
func (c *conn) wake() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

// view is the client's place in session id and that session, nil where one that
// ended was let go; nil both where it is not attached
func (c *conn) view(id uint32) (*session, *view) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v := c.views[id]; v != nil {
		return v.ss, v
	}
	return nil, nil
}

// session is session id as the client may ask of it: the one it is attached to, which
// it has past the program's end until it is sent that, or any the server lists
func (c *conn) session(id uint32) *session {
	if ss, _ := c.view(id); ss != nil {
		return ss
	}
	return c.s.session(id)
}

// drop takes v, no view of the client's any longer, off its session
func (c *conn) drop(v *view) {
	c.mu.Lock()
	ss := v.ss
	c.mu.Unlock()
	if ss != nil {
		ss.drop(v)
	}
}

// close ends the connection and its search, and takes it off every session it was
// attached to. The group it showed is the last one shown.
func (c *conn) close() {
	c.nc.Close()
	c.asked.Store(nil)
	close(c.done)
	c.s.mu.Lock()
	if c.group = c.shows(); c.s.tree.group(c.group) >= 0 {
		c.s.tree.Last = c.group
		c.s.kept.moved()
	}
	c.s.tree.tab(func(tb *tab) bool {
		if tb.typist == c {
			tb.typist = nil
		}
		return false
	})
	c.s.mu.Unlock()
	c.mu.Lock()
	views := c.views
	c.views, c.wheres = nil, nil
	c.mu.Unlock()
	for _, v := range views {
		c.drop(v)
	}
}

// send writes m to the client from the reader: an answer, which waits while the
// client reads nothing, and so does what it would ask next
func (c *conn) send(m wire.Message) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.ans = wire.Append(c.ans[:0], m)
	c.put(c.ans)
	if cap(c.ans) > readSize {
		c.ans = nil
	}
}

// put writes whole frames to the client, behind what a hold kept of those before, and
// keeps what one keeps of them; under wmu
func (c *conn) put(b []byte) error {
	if len(c.kept) > 0 {
		b, c.kept = append(c.kept, b...), nil
	}
	if len(b) == 0 {
		return nil
	}
	n, err := c.nc.Write(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		c.kept, err = slices.Clone(b[n:]), nil
	}
	return err
}

// lacks tells the client that there is no such session
func (c *conn) lacks(id uint32) { c.send(&wire.Error{Text: gone("session", id).Error()}) }

// read reads the client's frames, a Hello first, and acts on each until the
// client leaves or sends what wire refuses
func (c *conn) read() {
	c.send(&wire.Hello{})
	c.serve()
}

// serve is read past the server's own Hello. What the client asks waits until all that was kept is
// brought back.
func (c *conn) serve() {
	if c.s.back != nil {
		<-c.s.back
	}
	for {
		if c.s.gate.shut.Load() {
			c.s.gate.pass()
		}
		kind, payload, err := c.frame()
		if errors.Is(err, os.ErrDeadlineExceeded) { // held
			continue
		}
		if err != nil || !c.handle(kind, payload) {
			return
		}
	}
}

// frame is the client's next frame, valid until the next call. It holds no more than a
// frame of the client's bytes: its buffer grows toward one only as that arrives.
func (c *conn) frame() (wire.Type, []byte, error) {
	for {
		kind, payload, rest, err := wire.Next(c.buf[c.at:])
		if err != nil || kind != 0 {
			c.at = len(c.buf) - len(rest)
			return kind, payload, err
		}
		// What is left is a frame begun: it moves to the front, into a buffer of
		// the usual size once the one a long frame needed is let go
		left := c.buf[c.at:]
		if cap(c.buf) != readSize && len(left) < readSize {
			c.buf = make([]byte, 0, readSize)
		}
		c.buf, c.at = c.buf[:copy(c.buf[:cap(c.buf)], left)], 0
		if len(c.buf) == cap(c.buf) {
			need := 4 + int(binary.LittleEndian.Uint32(c.buf)) // Next checked it is a frame's
			grown := make([]byte, len(c.buf), min(need, 2*cap(c.buf)))
			c.buf = grown[:copy(grown, c.buf)]
			c.most = max(c.most, cap(c.buf))
		}
		n, err := c.nc.Read(c.buf[len(c.buf):cap(c.buf)])
		c.buf = c.buf[:len(c.buf)+n]
		if err != nil {
			return 0, nil, err
		}
	}
}

// handle acts on one message, and reports whether the connection goes on: a
// message only a server sends, or none before a Hello, ends it, and so does the
// ask to become another binary, which stands in a Hello's place
func (c *conn) handle(kind wire.Type, payload []byte) bool {
	if kind == wire.TypeWord && !c.hello {
		c.word(payload)
		return false
	}
	m, err := wire.Parse(kind, payload)
	if err != nil {
		return false
	}
	if !c.hello {
		var hello *wire.Hello
		if hello, c.hello = m.(*wire.Hello); c.hello {
			c.s.mu.Lock()
			c.is = hello.Alterm
			c.s.mu.Unlock()
		}
		return c.hello
	}
	switch m := m.(type) {
	case *wire.Attach:
		c.attach(m)
	case *wire.Detach:
		c.unlook(m.Session)
		c.mu.Lock()
		v := c.views[m.Session]
		delete(c.views, m.Session)
		c.mu.Unlock()
		if v != nil {
			c.drop(v)
		}
	case *wire.Kill:
		c.alter(m.N, func(t *tree) (ends []uint32, used []*tab, err error) {
			if c.s.sessions[m.Session] == nil {
				return nil, nil, fmt.Errorf("no session %d to kill", m.Session)
			}
			return []uint32{m.Session}, []*tab{t.close(m.Session)}, nil
		})
	case *wire.Watch:
		served := ""
		if m.Reports {
			served = clean(c.s.served(), wire.MaxReport)
		}
		c.s.mu.Lock()
		c.served = served
		c.watches, c.whole, c.told, c.reports, c.script, c.hellos, c.follows, c.pins = true, true, 0, m.Reports, m.Script, m.Hellos, m.Follows, m.Pins
		c.answers.Store(m.Answers)
		c.lines.Store(m.Lines)
		c.owed(c.did)
		c.s.mu.Unlock()
	case *wire.Colors:
		c.drawsIn(m)
	case *wire.Answer:
		if ss, v := c.view(m.Session); ss != nil {
			ss.answer(v, m)
		}
	case *wire.Change:
		c.alter(m.N, func(t *tree) (ends []uint32, used []*tab, err error) {
			was := t.of(m)
			ends, err = t.change(m)
			return ends, []*tab{was, t.of(m)}, err
		})
	case *wire.Resize:
		if ss, v := c.view(m.Session); ss != nil {
			ss.resize(v, m.Cols, m.Rows)
		} else if ss := c.s.session(m.Session); ss != nil && c.script {
			ss.sized(m.Cols, m.Rows)
		}
	case *wire.Input:
		if ss, v := c.view(m.Session); ss != nil {
			if c.enc = ss.input(v, &m.Event, c.enc[:0]); c.s.synced.Load() {
				c.s.alike(ss.id, &m.Event)
			}
		}
	case *wire.Typed:
		c.typed(m, 5+len(payload))
	case *wire.Start:
		c.start(m)
	case *wire.Ack:
		if ss, v := c.view(m.Session); ss != nil {
			ss.ack(v, m.Seq)
		}
	case *wire.History:
		if ss := c.session(m.Session); ss != nil {
			r := ss.history(m, c.cells, c.wraps, c.planes, c.extras)
			c.send(r)
			if c.cells, c.wraps, c.planes, c.extras = r.Cells, r.Wraps, r.Planes, r.Extras; cap(c.cells) > readSize {
				c.cells, c.extras = nil, nil
			}
		} else {
			c.lacks(m.Session)
		}
	case *wire.Fetch:
		ss := c.session(m.Session)
		if ss == nil {
			c.lacks(m.Session)
			break
		}
		var f *wire.Fetched
		if f, c.data = ss.fetch(m, c.data); cap(c.data) > readSize {
			c.data = nil
		}
		c.send(f)
		// Looked for again: the send may have outlasted the session's grace
		if ss, v := c.view(m.Session); ss != nil && m.Kind == wire.FetchSelection {
			ss.answered(v)
		}
	case *wire.Search:
		if c.look(m); m.Text != "" && c.session(m.Session) == nil {
			c.lacks(m.Session)
		}
	case *wire.Mark:
		if ss := c.session(m.Session); ss != nil {
			c.send(ss.mark(m))
		} else {
			c.lacks(m.Session)
		}
	case *wire.Where:
		if c.session(m.Session) == nil {
			c.lacks(m.Session)
		} else if !c.find(*m) {
			c.send(&wire.Found{Session: m.Session, N: m.N, Lines: m.Lines, Status: -1})
		}
	case *wire.Look:
		if ss := c.session(m.Session); ss != nil {
			c.send(ss.asked())
		} else {
			c.lacks(m.Session)
		}
	case *wire.List:
		c.send(c.s.list())
	default:
		return false
	}
	return true
}

// attach joins the connection to a session, a new one for session 0, and owes
// the client every row; an Attached goes first, and ahead of the tree that has it
func (c *conn) attach(a *wire.Attach) {
	c.hear(true)
	ss, made, err := c.s.session(a.Session), a.Session == 0, error(nil)
	if made {
		ss, err = c.s.open(a, c)
	} else if ss == nil {
		err = gone("session", a.Session)
	}
	var v *view
	var cols, rows int
	if err == nil {
		if v, cols, rows = ss.join(c, a, made); v == nil { // its program ended meanwhile
			err = gone("session", ss.id)
		}
	}
	if err != nil {
		c.send(&wire.Error{Text: err.Error(), N: a.N})
		c.hear(false)
		return
	}
	if made || c.took { // ahead of the answer: who types there from then on has typed last
		c.took = false
		c.fits(ss.id)
	}
	// The view is the session's, marked and counted, before the client hears of
	// it, and its writer's after: its every row then follows the Attached, and the tree
	c.send(&wire.Attached{Session: ss.id, Cols: cols, Rows: rows})
	c.hear(false)
	c.mu.Lock()
	old := c.views[ss.id]
	c.views[ss.id] = v
	c.mu.Unlock()
	if old != nil {
		c.drop(old)
	}
	c.wake()
}

// drawsIn takes the colors the client draws in, which the sessions it typed in last are told
func (c *conn) drawsIn(m *wire.Colors) {
	c.colors.Store(m)
	c.mu.Lock()
	views := slices.Collect(maps.Values(c.views))
	c.mu.Unlock()
	for _, v := range views {
		c.mu.Lock()
		ss := v.ss
		c.mu.Unlock()
		if ss == nil {
			continue
		}
		ss.mu.Lock()
		if ss.typist.Load() == v {
			ss.own(c)
		}
		ss.mu.Unlock()
	}
}

// hear has the client told of the tree no more until an answer went, or again
func (c *conn) hear(first bool) {
	c.s.mu.Lock()
	defer c.s.mu.Unlock()
	if c.hears = first; !first {
		c.owed(0)
	}
}

// alter has do change the tree for the client, n being its number for that: the sessions that
// ends are hung up, the tabs used take the client's sizes, as where it typed there, and whoever
// reads the tree is told. Where do refuses, the client is.
func (c *conn) alter(n uint32, do func(t *tree) (ends []uint32, used []*tab, err error)) {
	s := c.s
	s.sizing.Lock()
	s.mu.Lock()
	ends, used, err := do(&s.tree)
	if err != nil {
		s.mu.Unlock()
		s.sizing.Unlock()
		c.send(&wire.Error{Text: err.Error(), N: n}) // which waits where the client reads nothing
		return
	}
	defer s.sizing.Unlock()
	var ended []*session
	for _, id := range ends {
		ended = append(ended, s.sessions[id])
		delete(s.sessions, id)
	}
	var ids []uint32
	for _, tb := range slices.Compact(used) {
		if g, _ := s.tree.tab(func(of *tab) bool { return of == tb }); g == nil {
			continue
		}
		if !c.script {
			tb.typist, ids = c, append(ids, tb.panes()...)
		} else if tb.typist == nil {
			tb.typist = nobody
		}
	}
	s.resync()
	c.owed(n)
	s.changed()
	s.mu.Unlock()
	for _, ss := range ended {
		ss.prog.Close() // its clients are told once the program ends
	}
	c.fit(ids)
}

// types makes the client the one that typed last in session id's tab, whose sizes the
// sessions there take
func (c *conn) types(id uint32) {
	s, ids := c.s, []uint32{id}
	s.sizing.Lock()
	defer s.sizing.Unlock()
	s.mu.Lock()
	if _, tb := s.tree.pane(id); tb != nil { // one killed is in none
		tb.typist, ids = c, tb.panes()
	}
	s.mu.Unlock()
	c.fit(ids)
}

// fits gives the sessions beside id, which the client started, its sizes, unless another
// typed in their tab since
func (c *conn) fits(id uint32) {
	s, ids := c.s, []uint32(nil)
	s.sizing.Lock()
	defer s.sizing.Unlock()
	s.mu.Lock()
	if _, tb := s.tree.pane(id); tb != nil && tb.typist == c {
		ids = tb.panes()
	}
	s.mu.Unlock()
	c.fit(ids)
}

// fit gives those sessions the client's sizes that it is attached to; under sizing
func (c *conn) fit(ids []uint32) {
	for _, id := range ids {
		if ss, v := c.view(id); ss != nil {
			ss.mu.Lock()
			ss.typist.Store(v)
			ss.own(c)
			ss.fit(v)
			ss.mu.Unlock()
		}
	}
}

// changed has the writers of all that read the tree see what they are owed, and the tree kept;
// under mu
func (s *server) changed() {
	s.kept.moved()
	for c := range s.conns {
		if c.watches {
			c.moved.Store(true)
			c.wake()
		}
	}
}

// owed has the client told, where it reads the tree, that what it numbered n is done, 0 being
// no number; under the server's mu
func (c *conn) owed(n uint32) {
	if n != 0 {
		c.did = n
	}
	if c.watches {
		c.moved.Store(true)
		c.wake()
	}
}

// tree appends to dst what the client is owed of the tree: what changed since it was told
// last, whole where it asked for that, and the last of its numbers done; and what the server says
// that it did not hear yet, where it asks for that, and ahead of it all a Hello that it is owed. It is
// not told where it is to hear of an Attached first, whose going wakes its writer.
func (c *conn) tree(dst []byte) (_ []byte, told bool) {
	s := c.s
	s.mu.Lock()
	defer s.mu.Unlock()
	if !c.watches || c.hears {
		return dst, !c.watches
	}
	if c.greets {
		c.greets, dst = false, wire.Append(dst, &wire.Hello{})
	}
	if c.becomes != "" {
		c.becomes, c.led, dst = "", time.Now(), wire.Append(dst, &wire.Become{Path: c.becomes})
	}
	m := s.tree.since(c.told)
	for _, all := range [...]map[uint32]*session{s.sessions, s.past} {
		for _, ss := range all {
			if ss.rev > c.told {
				m.Panes = append(m.Panes, ss.pane)
			}
		}
	}
	slices.SortFunc(m.Panes, func(a, b wire.Pane) int { return cmp.Compare(a.ID, b.ID) })
	if c.pins {
		m.Pins = slices.Clone(s.tree.Pins[:])
	}
	due := c.whole || c.pins && s.tree.pinned > c.told || c.did != c.said || s.tree.Order > c.told || len(m.Groups)+len(m.Tabs)+len(m.Panes) > 0
	c.whole, c.told, c.said, m.N = false, s.tree.Rev, c.did, c.did
	if due {
		dst = wire.Append(dst, m)
	}
	if c.served != "" { // behind the tree, which a client that starts waits for; and of no time, as it is no news
		c.served, dst = "", wire.Append(dst, &wire.Report{Text: c.served})
	}
	for ; c.reports && c.heard < len(s.says); c.heard++ {
		dst = wire.Append(dst, &s.says[c.heard])
	}
	return dst, true
}

// list is every session, by number
func (s *server) list() *wire.Sessions {
	s.mu.Lock()
	all := make([]*session, 0, len(s.sessions))
	for _, ss := range s.sessions {
		all = append(all, ss)
	}
	s.mu.Unlock()
	l := &wire.Sessions{List: make([]wire.Session, 0, len(all))}
	for _, ss := range all {
		l.List = append(l.List, ss.entry())
	}
	slices.SortFunc(l.List, func(a, b wire.Session) int { return cmp.Compare(a.ID, b.ID) })
	return l
}

// write sends the client what each session it is attached to owes it, each
// time it is woken, one session's at a time. It keeps their numbers alone: held
// while the client reads nothing, a session that ended would outlast its grace.
func (c *conn) write() {
	var ids []uint32
	for {
		select {
		case <-c.kick:
		case <-c.done:
			return
		}
		c.s.gate.enter()
		c.mu.Lock()
		ids = ids[:0]
		for id := range c.views {
			ids = append(ids, id)
		}
		c.mu.Unlock()
		c.wmu.Lock()
		err := c.put(nil) // what a hold kept
		c.wmu.Unlock()
		if err == nil && c.moved.Swap(false) {
			c.out, _ = c.tree(c.out[:0])
			c.wmu.Lock()
			err = c.put(c.out)
			c.wmu.Unlock()
		}
		for i := 0; i < len(ids) && err == nil; i++ {
			if c.due(ids[i]); len(c.out) > 0 {
				c.wmu.Lock()
				err = c.put(c.out)
				c.wmu.Unlock()
			}
		}
		if c.s.gate.leave(); err != nil {
			return
		}
	}
}

// due makes c.out what session id owes the client now, and with its end takes the client
// off it. The end goes behind the tree that has its pane no more, and waits where that does.
func (c *conn) due(id uint32) {
	ss, v := c.view(id)
	if c.out = c.out[:0]; v == nil {
		return
	}
	if ss != nil {
		if v.first != nil {
			c.out, v.first = v.first, nil
		}
		done := false
		if c.out, done = ss.owed(v, c.out); !done {
			return
		}
		ss.over(v)
	}
	tree, told := c.tree(nil)
	if !told {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.out = wire.Append(append(tree, c.out...), &v.exited)
	if c.views[id] == v {
		delete(c.views, id)
	}
}
