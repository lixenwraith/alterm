//go:build linux || freebsd

package server

import (
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"golang.org/x/sys/unix"
)

// How long a hand-over waits: for the stand-in to say that it is one, for everything the
// server does to stop, for a client to end once told why, and for either of the new server
// and its stand-in to answer the other. What goes with the cores' size is waited for as
// long as that and ten times what it took before.
const (
	hereWait  = 5 * time.Second
	holdWait  = 5 * time.Second
	leaveWait = time.Second
	loadWait  = 10 * time.Second
)

// The roles a binary is run in behind -server, by the server it is to replace: beside it,
// and in its place with the descriptor of what it handed on
const (
	roleStandIn = "stand-in"
	roleHanded  = "handed"
)

// The descriptors a stand-in is started with
const (
	standInLine  = 3 // the socket to the server
	standInChest = 4 // the memory file
)

// gate is what each of a server's goroutines is inside of but while it waits for another
// or for a descriptor with no hold: shut, all that a hand-over carries stands still
type gate struct {
	mu     sync.Mutex
	inside int
	shut   atomic.Bool
	moved  chan struct{} // closed, and another made, as inside or shut moves
}

// wait waits until holds, under the lock, or until passed, and reports which
func (g *gate) wait(holds func() bool, passed <-chan time.Time) bool {
	for !holds() {
		if g.moved == nil {
			g.moved = make(chan struct{})
		}
		moved := g.moved
		g.mu.Unlock()
		select {
		case <-moved:
		case <-passed:
			g.mu.Lock()
			return holds()
		}
		g.mu.Lock()
	}
	return true
}

func (g *gate) move() {
	if g.moved != nil {
		close(g.moved)
		g.moved = nil
	}
}

// enter waits until the gate is open; join is for another goroutine, by one inside
func (g *gate) enter() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.wait(func() bool { return !g.shut.Load() }, nil)
	g.inside++
}

func (g *gate) join() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.inside++
}

func (g *gate) leave() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.inside--; g.inside == 0 {
		g.move()
	}
}

// pass is for one whose wait a hold cut short
func (g *gate) pass() {
	g.leave()
	g.enter()
}

// set shuts the gate or opens it, and empty waits until no one is inside, or for d
func (g *gate) set(shut bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.shut.Store(shut)
	g.move()
}

func (g *gate) empty(d time.Duration) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.wait(func() bool { return g.inside == 0 }, time.After(d))
}

// hold stops everything the server does where it waits next, and reports whether all did:
// what a program writes stays in its terminal, and what a client sends in its socket. From
// then on, or at once where something did not stop, release has it go on.
func (s *server) hold() bool {
	s.gate.set(true)
	s.cut(true)
	return s.gate.empty(holdWait)
}

func (s *server) release() {
	s.cut(false)
	s.gate.set(false)
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		c.wake() // what the hold kept from going
	}
	for _, ss := range s.sessions {
		ss.queue(nil)
	}
}

// cut has every wait for a descriptor end at once, or last again
func (s *server) cut(short bool) {
	var deadline time.Time
	if short {
		deadline = time.Unix(1, 0)
	}
	s.ln.SetDeadline(deadline)
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.conns {
		c.nc.SetDeadline(deadline)
	}
	for _, ss := range s.sessions {
		if short {
			ss.prog.Hold()
		} else {
			ss.prog.Release()
		}
	}
}

// listVersion is the version of list, which another version of the server reads, and listLeast the oldest this one does.
// Each lacks what the next one brought: 2 the tree, 3 what a shell says and the cores beside it, 4 when the commands before
// the last began, what a client draws in and answers, and what was told, 5 a cursor's color, and what a client hears of
// another alterm, of an editor's line and of where a cell went, and 6 the pins: with none of those it is a 5.
const listVersion, listLeast = 6, 1

// listFor is the version of list an alterm reads that speaks a version of the messages: up to
// 6 those had no tree, up to 7 nothing of a shell's marks, at 8 no time in a Found, and at 9 no
// cursor's color, and so has the list
func listFor(messages string) int {
	n, err := strconv.Atoi(messages)
	switch {
	case err == nil && n <= 6:
		return 1
	case err == nil && n == 7:
		return 2
	case err == nil && n == 8:
		return 3
	case err == nil && n == 9:
		return 4
	}
	return listVersion
}

// list is what a server hands on beside its cores: every descriptor by its number in the
// server that wrote it, -1 for none
type list struct {
	Version  int
	Held     int64  // when the hold began, by the clock both read
	Last     uint32 // the last session's number
	Socket   int
	Lock     int
	Asker    int // the client that asked, to be answered
	StandIn  int // the socket to the stand-in, and its process
	Pid      int
	Rest     []int // programs hung up that go on yet, to be reaped
	Sessions []listed
	Clients  []joined
	Tree     tree
	Says     []wire.Report // all there was to tell of the sessions kept, and how much of it
	Read     int           // alterm ls was told
}

// listed is a session of a list: one the server has, or, its terminal closed, one killed or
// ended whose clients are still to be told of its end, or may fetch a selection it set
type listed struct {
	ID      uint32
	Program pty.State
	Input   []byte    // what the program has not taken yet
	Core    []int64   // where each part of its core lies in the chest
	Argv    []string  // the program as it was started,
	Dir     string    // and where
	Pane    wire.Pane // what the tree told of it, and the last change that it was part of
	Rev     uint64
	Began   int64 // when its shell's last command did, by the clock both read, 0 for none
	Said    said  // the directory that told last, and what the session has beside that
	Group   int
	Local   string
	Times   times // when its shell's commands began, and what they took
	Draws   bool  // a client told of the terminal's colors, or else a program is told the settings'
	Colors  []uint32
	ss      *session // in the server that saved it, or was made of the list
}

// joined is a client of a list that stays, its connection as it was left: what it sent
// that was not acted on yet, what is still to go to it, a frame's rest first, and the
// search it asked for, of no text where it did not, which begins again; and what it was
// told of the tree, as conn has it, with the tabs whose sessions take its sizes
type joined struct {
	Socket         int
	Hello          bool
	Read, Kept     []byte
	Search         wire.Search
	Views          []seen
	Watches, Whole bool
	Told           uint64
	Did, Said      uint32
	Group          uint32
	Typed          []uint32
	Reports        bool
	Heard          int
	Answers        bool
	Hellos         bool
	Lines          bool
	Wheres         []wire.Where // the cells it asked for and was not told of, each looked for from the start
	Draws          bool         // it told of the colors it draws in
	Colors         []uint32
	c              *conn // in the server made of the list
}

// noTab is no tab's number. Among those a client typed in last it says that the client takes a Become, for which the list
// has no place: an alterm of before that was reads the list by passing over it.
const noTab = 0

// seen is a client's place in a session, as view has it, or, Over, the end alone it is
// still to be told of one let go of
type seen struct {
	Session    uint32
	Over       bool
	Status     int
	Cols, Rows int
	First      []byte
	Dirty      []uint64
	Scrolled   int
	Seq        uint32
	Waiting    bool
	State      core.State
	Titles     uint32
	Asks       int
	Typist     bool
	Asked      []asking
}

// pack is a list as it is written, or read, by the same steps: a number, or a flag, in eight
// bytes, and what there may be several of behind its count
type pack struct {
	b    []byte
	read bool
	bad  bool // what is read ends early, or holds a number its field does not
}

func num[T ~int | ~int32 | ~int64 | ~uint8 | ~uint16 | ~uint32 | ~uint64](p *pack, fields ...*T) {
	for _, f := range fields {
		if !p.read {
			p.b = binary.LittleEndian.AppendUint64(p.b, uint64(*f))
		} else if p.bad = p.bad || len(p.b) < 8; !p.bad {
			n := binary.LittleEndian.Uint64(p.b)
			*f, p.b = T(n), p.b[8:]
			p.bad = uint64(*f) != n
		}
	}
}

func (p *pack) flag(fields ...*bool) {
	for _, f := range fields {
		n := 0
		if *f {
			n = 1
		}
		num(p, &n)
		*f, p.bad = n == 1, p.bad || n&^1 != 0
	}
}

func (p *pack) bytes(f *[]byte) {
	n := len(*f)
	if num(p, &n); !p.read {
		p.b = append(p.b, *f...)
	} else if p.bad = p.bad || uint(n) > uint(len(p.b)); !p.bad && n > 0 {
		*f, p.b = slices.Clone(p.b[:n]), p.b[n:]
	}
}

func (p *pack) text(fields ...*string) {
	for _, f := range fields {
		b := []byte(*f)
		p.bytes(&b)
		*f = string(b)
	}
}

func several[T any](p *pack, fields *[]T, walk func(*T)) {
	n := len(*fields)
	if num(p, &n); p.read {
		if p.bad = p.bad || uint(n) > uint(len(p.b))/8; !p.bad && n > 0 { // each a number at least
			*fields = make([]T, n)
		}
	}
	for i := range *fields {
		walk(&(*fields)[i])
	}
}

// drawn writes or reads the colors of a client, and whether it told of any
func drawn(p *pack, draws *bool, colors *[]uint32) {
	p.flag(draws)
	several(p, colors, func(w *uint32) { num(p, w) })
}

// colorsOf is them as a wire.Colors told them, nil for none told
func colorsOf(draws bool, colors []uint32) *wire.Colors {
	if !draws {
		return nil
	}
	return &wire.Colors{Colors: colors}
}

// walk writes or reads all of l but its version, which is ahead. Other fields, or another
// order, are another listVersion: a list of one before is read here by the fields that had.
func (l *list) walk(p *pack) {
	num(p, &l.Held)
	num(p, &l.Last)
	num(p, &l.Socket, &l.Lock, &l.Asker, &l.StandIn, &l.Pid)
	several(p, &l.Rest, func(pid *int) { num(p, pid) })
	several(p, &l.Sessions, func(is *listed) {
		num(p, &is.ID)
		num(p, &is.Program.Terminal, &is.Program.Pid, &is.Program.Status)
		p.flag(&is.Program.Ended, &is.Program.Foreign)
		p.bytes(&is.Input)
		several(p, &is.Core, func(at *int64) { num(p, at) })
		if l.Version > 1 {
			several(p, &is.Argv, func(arg *string) { p.text(arg) })
			p.text(&is.Dir, &is.Pane.Program, &is.Pane.Title, &is.Pane.Dir)
			num(p, &is.Pane.ID, &is.Pane.Copies)
			p.flag(&is.Pane.Wrote, &is.Pane.Rang)
			num(p, &is.Rev)
		}
		if c := &is.Pane.Command; l.Version > 2 {
			p.text(&is.Pane.Host)
			num(p, &c.Mark)
			num(p, &c.Status)
			num(p, &c.Began, &c.Took, &is.Began)
			p.text(&is.Said.Dir, &is.Said.Host, &is.Local)
			num(p, &is.Said.Group, &is.Group)
		} else if p.read {
			c.Status, is.Local = -1, is.Pane.Dir
		}
		if l.Version > 3 {
			p.flag(&is.Pane.Ended, &is.Pane.Failed)
			num(p, &is.Times.First)
			several(p, &is.Times.All, func(t *took) { num(p, &t.Began, &t.Took) })
			drawn(p, &is.Draws, &is.Colors)
		}
	})
	several(p, &l.Clients, func(j *joined) {
		num(p, &j.Socket)
		p.flag(&j.Hello)
		p.bytes(&j.Read)
		p.bytes(&j.Kept)
		q := &j.Search
		num(p, &q.Session, &q.N)
		p.flag(&q.Back)
		num(p, &q.Lines)
		num(p, &q.From.Row, &q.From.X)
		p.text(&q.Text)
		several(p, &j.Views, func(v *seen) {
			num(p, &v.Session, &v.Seq, &v.Titles)
			num(p, &v.Status, &v.Cols, &v.Rows, &v.Scrolled, &v.Asks)
			p.flag(&v.Over, &v.Waiting, &v.Typist)
			p.bytes(&v.First)
			several(p, &v.Dirty, func(w *uint64) { num(p, w) })
			st := &v.State
			num(p, &st.Cols, &st.Rows, &st.CursorX, &st.CursorY, &st.History)
			num(p, &st.Modes)
			num(p, &st.Lines)
			num(p, &st.Titles, &st.Bells, &st.Colors, &st.Copies, &st.Clusters)
			num(p, &st.Keys, &st.Cursor)
			if l.Version > 2 {
				num(p, &st.Commands, &st.Dirs)
				num(p, &st.Status)
				num(p, &st.Mark)
			}
			if l.Version > 3 {
				num(p, &st.Asked)
				num(p, &st.Asks)
				several(p, &v.Asked, func(a *asking) {
					num(p, &a.N)
					num(p, &a.Sel)
					num(p, &a.Group)
					p.flag(&a.Sent)
				})
			}
			if l.Version > 4 {
				num(p, &st.CursorColor, &st.Edits)
			}
		})
		if l.Version > 1 {
			p.flag(&j.Watches, &j.Whole)
			num(p, &j.Told)
			num(p, &j.Did, &j.Said, &j.Group)
			several(p, &j.Typed, func(tab *uint32) { num(p, tab) })
		}
		if l.Version > 3 {
			p.flag(&j.Reports, &j.Answers)
			num(p, &j.Heard)
			drawn(p, &j.Draws, &j.Colors)
		}
		if l.Version > 4 {
			p.flag(&j.Hellos, &j.Lines)
			several(p, &j.Wheres, func(w *wire.Where) {
				num(p, &w.Session, &w.N)
				num(p, &w.Lines)
				num(p, &w.At.Row, &w.At.X)
			})
		}
	})
	if l.Version > 1 {
		l.Tree.walk(p, l.Version > 5)
	}
	if l.Version > 3 {
		several(p, &l.Says, func(r *wire.Report) {
			num(p, &r.Session)
			num(p, &r.At)
			p.text(&r.Text)
		})
		num(p, &l.Read)
	}
}

// walk writes or reads all of t, which hangs on nothing else of a list, with its pins or without
func (t *tree) walk(p *pack, pins bool) {
	for i := range t.Pins[:map[bool]int{true: len(t.Pins)}[pins]] {
		num(p, &t.Pins[i])
	}
	num(p, &t.Rev, &t.Order)
	num(p, &t.Last, &t.Group, &t.Tab, &t.Split)
	several(p, &t.Groups, func(at **group) {
		if p.read {
			*at = &group{}
		}
		g := *at
		num(p, &g.ID, &g.Shown, &g.Before)
		p.text(&g.Name)
		num(p, &g.Rev)
		several(p, &g.Tabs, func(at **tab) {
			if p.read {
				*at = &tab{}
			}
			tb := *at
			num(p, &tb.ID, &tb.Focus)
			p.flag(&tb.Fill)
			p.text(&tb.Name)
			num(p, &tb.Rev)
			several(p, &tb.Parts, func(part *wire.Part) {
				num(p, &part.ID)
				num(p, &part.Share, &part.Of)
				p.flag(&part.Down)
			})
		})
	})
}

func (t *tree) hasPins() bool { return t.Pins != [wire.MaxPins]uint32{} }

// descriptors are those a list names, in the order the stand-in is sent them
func (l *list) descriptors() []*int {
	all := []*int{&l.Socket, &l.Lock, &l.Asker}
	for i := range l.Sessions {
		all = append(all, &l.Sessions[i].Program.Terminal)
	}
	for i := range l.Clients {
		all = append(all, &l.Clients[i].Socket)
	}
	return slices.DeleteFunc(all, func(fd *int) bool { return *fd < 0 })
}

// chest is the memory file that carries the cores and the list: it has no name, and is
// read by who holds its descriptor alone. Its first 16 bytes are where the list lies and
// its length; a core's parts lie each behind its length in four.
type chest struct {
	*os.File
	mu  sync.Mutex
	end int64
}

const chestHead = 16

func newChest() (*chest, error) {
	f, err := pty.Memory()
	if err != nil {
		return nil, fmt.Errorf("memory for the sessions: %w", err)
	}
	return &chest{File: f, end: chestHead}, nil
}

// write puts b at the chest's end, and returns where that was: one after another, as
// FreeBSD's memory loses writes where two make it longer at once
func (k *chest) write(b []byte) (int64, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	at := k.end
	k.end += int64(len(b))
	_, err := k.WriteAt(b, at)
	return at, err
}

// save puts a core's parts in the chest, for a list of version: up to 2 without those below 0,
// what a shell said, up to 3 without those from core.PartLate down, and up to 4 without those from
// core.PartLines down, which an alterm of before they were does not take
func (k *chest) save(c core.Core, version int) (parts []int64, err error) {
	buf := make([]byte, 4, 1<<20)
	all := []int{0, -1, core.PartLate, core.PartLines}
	for i, n := range all[:min(max(version-1, 1), len(all))] {
		for step := []int{1, -1, -1, -1}[i]; ; n += step {
			if buf = c.Save(buf[:4], n); len(buf) == 4 {
				break
			}
			binary.LittleEndian.PutUint32(buf, uint32(len(buf)-4))
			at, err := k.write(buf)
			if err != nil {
				return nil, err
			}
			parts = append(parts, at)
		}
	}
	return parts, nil
}

// errForm is a core saved that this alterm does not take
var errForm = errors.New("its screen is saved in a form this alterm does not take")

// load makes a core of the parts that lie at parts
func (k *chest) load(parts []int64) (core.Core, error) {
	c := vt.New(1, 1, 0)
	var size [4]byte
	var buf []byte
	for _, at := range parts {
		if _, err := k.ReadAt(size[:], at); err != nil {
			return nil, err
		}
		n := int(binary.LittleEndian.Uint32(size[:]))
		if n > core.PartMost {
			return nil, errForm
		}
		buf = slices.Grow(buf[:0], n)[:n]
		if _, err := k.ReadAt(buf, at+4); err != nil {
			return nil, err
		}
		if !c.Load(buf) {
			return nil, errForm
		}
	}
	if !c.Load(nil) {
		return nil, errForm
	}
	return c, nil
}

// writeList puts l in the chest as the list that holds from now on
func (k *chest) writeList(l *list) error {
	b := l.bytes()
	at, err := k.write(b)
	if err == nil {
		var head [chestHead]byte
		binary.LittleEndian.PutUint64(head[:], uint64(at))
		binary.LittleEndian.PutUint64(head[8:], uint64(len(b)))
		_, err = k.WriteAt(head[:], 0)
	}
	return err
}

func (k *chest) readList() (*list, error) {
	var head [chestHead]byte
	if _, err := k.ReadAt(head[:], 0); err != nil {
		return nil, err
	}
	n := binary.LittleEndian.Uint64(head[8:])
	if st, err := k.Stat(); err != nil || n > uint64(st.Size()) {
		return nil, errors.New("no list of sessions")
	}
	b := make([]byte, n)
	if _, err := k.ReadAt(b, int64(binary.LittleEndian.Uint64(head[:]))); err != nil {
		return nil, err
	}
	return parseList(b)
}

func (l *list) bytes() []byte {
	p := &pack{}
	num(p, &l.Version)
	l.walk(p)
	return p.b
}

// parseList is the list b holds: one of a version this alterm does not read is refused, and
// so is one that is not whole
func parseList(b []byte) (*list, error) {
	p, l := &pack{b: b, read: true}, &list{}
	if num(p, &l.Version); !p.bad && (l.Version < listLeast || l.Version > listVersion) {
		return nil, fmt.Errorf("the sessions are listed in form %d, and this alterm reads %d to %d", l.Version, listLeast, listVersion)
	}
	if l.walk(p); p.bad || len(p.b) > 0 {
		return nil, errors.New("the sessions' list is not whole")
	}
	return l, nil
}

// each runs f for every session of l, side by side, and returns the first's error there is
func (l *list) each(f func(is *listed) error) error {
	errs := make([]error, len(l.Sessions))
	var all sync.WaitGroup
	for i := range l.Sessions {
		all.Go(func() { errs[i] = f(&l.Sessions[i]) })
	}
	all.Wait()
	for i, err := range errs {
		if err != nil {
			return fmt.Errorf("session %d: %w", l.Sessions[i].ID, err)
		}
	}
	return nil
}

// line is the socket between a server and its stand-in, which say words over it
type line struct{ *net.UnixConn }

// newLine is the socket fd, which it takes
func newLine(fd int) (line, error) {
	f := os.NewFile(uintptr(fd), "line")
	defer f.Close()
	nc, err := net.FileConn(f)
	if err != nil {
		return line{}, err
	}
	return line{nc.(*net.UnixConn)}, nil
}

func (l line) say(w wire.Word, text string) error {
	_, err := l.Write(wire.AppendWord(nil, w, text))
	return err
}

// hear is what the other end says within wait, where that is want: else an error, of its
// reason where it refuses, and where it is no alterm of these words of what it wrote. It
// reads no byte past the word, as descriptors may follow it.
func (l line) hear(want wire.Word, wait time.Duration) (string, error) {
	if wait > 0 {
		l.SetReadDeadline(time.Now().Add(wait))
		defer l.SetReadDeadline(time.Time{})
	}
	buf := make([]byte, 4, 4096)
	n, err := io.ReadFull(l, buf)
	if err != nil && n == 0 {
		return "", err
	}
	if size := int(binary.LittleEndian.Uint32(buf)); err == nil && size > 0 && size <= cap(buf)-4 {
		buf = buf[:4+size]
		if _, err = io.ReadFull(l, buf[4:]); err != nil {
			return "", err
		}
		if kind, payload, _, _ := wire.Next(buf); kind == wire.TypeWord {
			switch w, text, err := wire.ParseWord(payload); {
			case err != nil:
				return "", err
			case w == want:
				return text, nil
			case w == wire.WordRefused:
				return "", errors.New(text)
			}
		}
		return "", errors.New("it answers in words this alterm does not know")
	}
	rest, _ := io.ReadAll(io.LimitReader(l, 4096))
	said, _, _ := strings.Cut(string(append(buf[:n], rest...)), "\n")
	return "", fmt.Errorf("it takes no server's place: %s", strings.TrimPrefix(strings.TrimSpace(said), "alterm: "))
}

// send hands the other end the descriptor fd, and receive takes one
func (l line) send(fd int) error {
	_, _, err := l.WriteMsgUnix([]byte{0}, unix.UnixRights(fd), nil)
	return err
}

func (l line) receive() (int, error) {
	var b [1]byte
	oob := make([]byte, unix.CmsgSpace(4))
	n, oobn, _, _, err := l.ReadMsgUnix(b[:], oob)
	if err != nil {
		return -1, err
	}
	msgs, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil || n != 1 || len(msgs) != 1 {
		return -1, errors.New("no descriptor came")
	}
	fds, err := unix.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 {
		return -1, errors.New("no descriptor came")
	}
	return fds[0], nil
}

// standIn is the new binary run beside the server it is to replace: it loads the cores
// first, and then holds all that the server hands on, to serve in the new server's place
// where that does not
type standIn struct {
	line
	pid  int
	wire string // the version of the messages it speaks
}

// newStandIn starts exe as one, which has to say that it is
func newStandIn(exe, settings string, k *chest) (*standIn, error) {
	null, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	defer null.Close()
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	l, err := newLine(pair[0])
	if err != nil {
		unix.Close(pair[1])
		return nil, err
	}
	// What it writes as it ends, its settings refused or itself no alterm, is heard as its
	// words are: its standard error is the socket too
	pid, err := syscall.ForkExec(exe, command(exe, settings, roleStandIn), &syscall.ProcAttr{Dir: "/", Env: os.Environ(),
		Files: []uintptr{null.Fd(), null.Fd(), uintptr(pair[1]), uintptr(pair[1]), k.Fd()}})
	unix.Close(pair[1]) // the stand-in's alone: its end is heard
	if err != nil {
		l.Close()
		return nil, err
	}
	st := &standIn{line: l, pid: pid}
	if st.wire, err = st.hear(wire.WordHere, hereWait); err != nil {
		if st.dismiss(); errors.Is(err, io.EOF) || errors.Is(err, os.ErrDeadlineExceeded) {
			err = errors.New("it says nothing, and is no alterm that takes a server's place")
		}
		return nil, err
	}
	return st, nil
}

// dismiss ends the stand-in, of no more use
func (st *standIn) dismiss() {
	unix.Kill(st.pid, unix.SIGKILL)
	unix.Wait4(st.pid, nil, 0, nil)
	st.Close()
}

// word answers who asks the server for what is no message's, as to become another binary: where it does,
// the new one answers.
func (c *conn) word(payload []byte) {
	w, path, err := wire.ParseWord(payload)
	if err == nil && w == wire.WordReport {
		c.report()
		return
	}
	if err == nil && w == wire.WordClients && filepath.IsAbs(path) {
		says := c.s.leads(path)
		c.wmu.Lock()
		defer c.wmu.Unlock()
		c.put(wire.AppendWord(nil, wire.WordDone, says))
		return
	}
	if err == nil && w != wire.WordBecome {
		err = errors.New("the server does not know what it is asked")
	}
	if err == nil {
		if file := c.s.waiting(config.Socket()); file != "" { // which the next one's first save would be written over
			err = fmt.Errorf("the sessions from before wait in %s for a server that starts: end this one's for that, or move the file away", file)
		} else if !c.s.replacing.CompareAndSwap(false, true) {
			err = errors.New("another alterm is taking the server's place")
		} else {
			err = fmt.Errorf("%s: %w", path, c.s.become(c, path))
			c.s.replacing.Store(false)
		}
	}
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.put(wire.AppendWord(nil, wire.WordRefused, err.Error()))
}

// become is the server becoming the binary at path, for asker: it returns only where it
// did not, and goes on then as it was. The stand-in is started, and has said that it is
// one, before anything is held.
func (s *server) become(asker *conn, path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("no whole path")
	}
	was, err := os.Stat(path)
	if perr, ok := errors.AsType[*fs.PathError](err); ok {
		return perr.Err
	}
	k, err := newChest()
	if err != nil {
		return err
	}
	defer k.Close()
	st, err := newStandIn(path, s.cfg.File, k)
	if err != nil {
		return err
	}
	defer st.dismiss()

	s.gate.leave() // the asker's goroutine is this one
	defer s.gate.enter()
	defer s.release()
	l := &list{Version: listFor(st.wire), Held: clock(), Pid: st.pid}
	if !s.hold() {
		return errors.New("the server is in the middle of what does not end")
	}
	if l.Version > 5 && !s.tree.hasPins() {
		l.Version = 5 // which has all else
	}
	defer pty.Still()()
	asker.nc.SetDeadline(time.Time{})
	stay := st.wire == strconv.Itoa(wire.Version)
	if stay {
		l.Clients = s.staying(asker)
	}
	if err = s.save(l, k); err != nil {
		return err
	}
	if err = st.say(wire.WordTry, ""); err == nil {
		_, err = st.hear(wire.WordDone, loadWait+10*time.Duration(clock()-l.Held))
	}
	if err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, os.ErrDeadlineExceeded) {
			err = errors.New("it ended, or took too long, as it loaded the sessions")
		}
		return err
	}
	if now, err := os.Stat(path); err != nil || !os.SameFile(was, now) || was.Size() != now.Size() || !was.ModTime().Equal(now.ModTime()) {
		return errors.New("another file took its place meanwhile")
	}
	if !stay {
		s.dismiss(asker, path, "another version of alterm serves now, its sessions kept: that one shows them")
	}
	for i := range l.Sessions { // with what a client let go of had typed yet
		l.Sessions[i].Input = l.Sessions[i].ss.in
	}
	l.Socket, l.Lock, l.Asker, l.StandIn = descriptor(s.ln), descriptor(s.lock), descriptor(asker.nc), descriptor(st)
	if err = k.writeList(l); err == nil {
		err = st.say(wire.WordYours, "")
	}
	for _, fd := range l.descriptors() {
		if err == nil {
			err = st.send(*fd)
		}
	}
	if err != nil {
		return fmt.Errorf("its stand-in: %w", err)
	}
	return s.exec(path, l, int(k.Fd()))
}

// exec makes this process the binary at path, with the descriptors l names, the socket to
// the stand-in and the chest open
func (s *server) exec(path string, l *list, chest int) error {
	kept := append(l.descriptors(), &l.StandIn, &chest)
	for _, fd := range kept {
		unix.FcntlInt(uintptr(*fd), unix.F_SETFD, 0)
	}
	var files unix.Rlimit
	unix.Getrlimit(unix.RLIMIT_NOFILE, &files)
	err := syscall.Exec(path, command(path, s.cfg.File, roleHanded, strconv.Itoa(chest)), os.Environ())
	// Exec put back the limit this process was started with, for the other; set by the
	// system call, as Go's hands what it sets to every program started from then on
	unix.RawSyscall(unix.SYS_SETRLIMIT, unix.RLIMIT_NOFILE, uintptr(unsafe.Pointer(&files)), 0)
	for _, fd := range kept {
		unix.CloseOnExec(*fd)
	}
	return err
}

// save puts every session's core in the chest, and the sessions in l, for the stand-in:
// those there are, and those that clients are still to be told the end of
func (s *server) save(l *list, k *chest) error {
	var all []*session
	s.mu.Lock()
	for _, some := range [...]map[uint32]*session{s.sessions, s.past} {
		for _, ss := range some {
			all = append(all, ss)
		}
	}
	for c := range s.conns {
		for _, v := range c.views {
			if v.ss != nil && !slices.Contains(all, v.ss) {
				all = append(all, v.ss)
			}
		}
	}
	l.Last = s.last
	s.mu.Unlock()
	slices.SortFunc(all, func(a, b *session) int { return int(a.id) - int(b.id) })
	l.Rest = pty.Running()
	for _, ss := range all {
		group := ss.prog.Group()
		ss.entitle(group) // so the title is that group's, as the next server takes it
		ss.mu.Lock()
		ss.tells("", leftBy{}, "", group) // what it did since it was looked at last
		ss.mu.Unlock()
		st, began := ss.prog.State(), int64(0)
		if ss.command.Began != 0 {
			began = clock() - int64(time.Since(ss.began))
		}
		var colors []uint32
		if ss.colors != nil {
			colors = ss.colors.Colors
		}
		l.Sessions = append(l.Sessions, listed{ID: ss.id, Program: st, Argv: ss.argv, Dir: ss.dir, Pane: ss.pane, Rev: ss.rev, Began: began,
			Said: ss.said, Group: ss.group, Local: ss.local, Times: ss.times, Draws: ss.colors != nil, Colors: colors, ss: ss})
		l.Rest = slices.DeleteFunc(l.Rest, func(pid int) bool { return pid == st.Pid && !st.Ended })
	}
	l.Tree, l.Says, l.Read = s.tree, s.says, s.read
	for i := range l.Sessions { // what is typed goes to one pane again there, and the clients are told
		if is := &l.Sessions[i]; is.Pane.Synced {
			l.Tree.Rev++
			is.Pane.Synced, is.Rev = false, l.Tree.Rev
		}
	}
	err := l.each(func(is *listed) (err error) {
		is.ss.mu.Lock()
		defer is.ss.mu.Unlock()
		is.Core, err = k.save(is.ss.core, l.Version)
		return err
	})
	if err == nil {
		err = k.writeList(l)
	}
	return err
}

// staying is every client but asker as it is left
func (s *server) staying(asker *conn) (all []joined) {
	for c := range s.conns {
		if c == asker {
			continue
		}
		j := joined{Socket: descriptor(c.nc), Hello: c.hello, Read: c.buf[c.at:], Kept: c.kept,
			Watches: c.watches, Whole: c.whole, Told: c.told, Did: c.did, Said: c.said, Group: c.group,
			Reports: c.reports, Heard: c.heard, Answers: c.answers.Load(), Hellos: c.hellos, Lines: c.lines.Load(), Wheres: c.wheres}
		if m := c.colors.Load(); m != nil {
			j.Draws, j.Colors = true, m.Colors
		}
		if c.follows {
			j.Typed = append(j.Typed, noTab)
		}
		s.tree.tab(func(tb *tab) bool {
			if tb.typist == c {
				j.Typed = append(j.Typed, tb.ID)
			}
			return false
		})
		if q := c.asked.Load(); q != nil && q.Expr { // a list has no such: it is asked for once more
			j.Read = append(wire.Append(nil, q), j.Read...)
		} else if q != nil {
			j.Search = *q
		}
		for id, v := range c.views {
			n := seen{Session: id, Cols: v.cols, Rows: v.rows, First: v.first, Dirty: v.dirty, Scrolled: v.scrolled, Seq: v.seq,
				Waiting: v.waiting, State: v.state, Asks: v.asks, Asked: v.asked}
			if n.Over, n.Status = v.ss == nil, v.exited.Status; !n.Over {
				if n.Titles = v.ss.state.Titles; v.titles != v.ss.retold { // by the core's count, which goes along
					n.Titles--
				}
				n.Typist = v.ss.typist.Load() == v
				if says := v.ss.unsaid(v); n.First != nil { // the next core has none of them
					n.First = slices.Concat(n.First, says)
				} else if says != nil {
					j.Kept = slices.Concat(j.Kept, says)
				}
			}
			j.Views = append(j.Views, n)
		}
		all = append(all, j)
	}
	return all
}

// leads has each client become the binary at path but one that said it is this alterm, and says how many do, and how many
// know no such word
func (s *server) leads(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	follow, are, stay := 0, 0, 0
	for c := range s.conns {
		switch {
		case !c.watches || !c.reports: // a command's
		case wire.Same(c.is, core.Build):
			are++
		case c.follows:
			follow++
			c.becomes = path
			c.moved.Store(true)
			c.wake()
		default:
			stay++
		}
	}
	var says []string
	for _, of := range [...]struct {
		n         int
		one, more string
	}{
		{follow, "1 client starts again as this alterm", "%d clients start again as this alterm"},
		{are, "1 client is this alterm already", "%d clients are this alterm already"},
		{stay, "1 client is from before v0.54.0 and cannot start again by itself: close it, and start alterm again", "%d clients are from before v0.54.0 and cannot start again by themselves: close them, and start alterm again"},
	} {
		if of.n == 1 {
			says = append(says, of.one)
		} else if of.n > 1 {
			says = append(says, fmt.Sprintf(of.more, of.n))
		}
	}
	return cmp.Or(strings.Join(says, "\n"), "no client is here to start again")
}

// dismiss has every client but asker become the binary at path, or tells one that knows no such word why it is let go of,
// and takes what each had sent until it ends: a key typed is its program's still
func (s *server) dismiss(asker *conn, path, why string) {
	s.mu.Lock()
	var all sync.WaitGroup
	for c := range s.conns {
		var last wire.Message = &wire.Error{Text: why}
		if c.follows {
			last = &wire.Become{Path: path}
		}
		if c != asker {
			c.watches = false // its programs stay, whoever serves them
			all.Go(func() { c.farewell(last) })
		}
	}
	s.mu.Unlock()
	all.Wait()
}

// farewell tells the client the last it is told, and hands its programs what it sent until it left
func (c *conn) farewell(last wire.Message) {
	c.nc.SetDeadline(time.Now().Add(leaveWait))
	c.wmu.Lock()
	c.put(wire.Append(nil, last))
	c.wmu.Unlock()
	c.nc.CloseWrite()
	for {
		kind, payload, err := c.frame()
		if err != nil {
			break
		}
		if m, err := wire.Parse(kind, payload); err != nil {
			break
		} else if m, ok := m.(*wire.Input); ok {
			if ss, v := c.view(m.Session); ss != nil {
				c.enc = ss.input(v, &m.Event, c.enc[:0])
			}
		}
	}
	c.nc.Close()
}

// takeOver is a binary run by the server it is to replace: its stand-in, or itself in its
// place
func takeOver(cfg config.Config, path string, role []string) error {
	switch {
	case len(role) == 1 && role[0] == roleStandIn:
		return standBy(cfg, path)
	case len(role) == 2 && role[0] == roleHanded:
		if fd, err := strconv.Atoi(role[1]); err == nil {
			return handed(cfg, path, fd)
		}
	}
	return fmt.Errorf("-server takes no %q", strings.Join(role, " "))
}

// handed is the new server, in the process of the one before: it has all of it before the
// stand-in lets it serve. An error, or its end, leaves the sessions to the stand-in.
func handed(cfg config.Config, path string, fd int) error {
	unix.CloseOnExec(fd)
	k := &chest{File: os.NewFile(uintptr(fd), "chest")}
	l, err := k.readList()
	if err != nil {
		return err
	}
	for _, fd := range append(l.descriptors(), &l.StandIn) {
		unix.CloseOnExec(*fd)
	}
	s, err := rebuild(cfg, l, k)
	if err == nil {
		err = s.adopt(l)
	}
	if err != nil {
		return err
	}
	st, err := newLine(l.StandIn)
	if err != nil {
		return err
	}
	if err = st.say(wire.WordServing, ""); err == nil {
		_, err = st.hear(wire.WordServe, loadWait)
	}
	if errors.Is(err, os.ErrDeadlineExceeded) { // it is stopped, and must not go on beside this one
		unix.Kill(l.Pid, unix.SIGKILL)
	}
	st.Close()
	k.Close()
	for _, pid := range append(l.Rest, l.Pid) { // to be reaped
		pty.Adopt(pty.State{Terminal: -1, Pid: pid})
	}
	return s.goOn(path, l, "this alterm serves now")
}

// standBy is the stand-in's part
func standBy(cfg config.Config, path string) error {
	unix.CloseOnExec(standInLine)
	unix.CloseOnExec(standInChest)
	undo, server := expendable(), os.Getppid()
	st, err := newLine(standInLine)
	if err != nil {
		return err
	}
	k := &chest{File: os.NewFile(standInChest, "chest")}
	if err = st.say(wire.WordHere, strconv.Itoa(wire.Version)); err == nil {
		_, err = st.hear(wire.WordTry, 0)
	}
	if err != nil { // the server ended, or thought better of it
		return nil
	}
	at := time.Now()
	l, err := k.readList()
	if err == nil {
		_, err = rebuild(cfg, l, k) // all that the new server is to do but take the descriptors
	}
	if err != nil {
		return st.say(wire.WordRefused, err.Error())
	}
	bound := loadWait + 10*time.Since(at)
	st.say(wire.WordDone, "")
	debug.FreeOSMemory() // for the new server, which makes them again
	if _, err = st.hear(wire.WordYours, 0); err != nil {
		return nil
	}
	if l, err = k.readList(); err != nil {
		return err
	}
	for _, fd := range l.descriptors() {
		if *fd, err = st.receive(); err != nil {
			return err
		}
	}
	if _, err = st.hear(wire.WordServing, bound); err == nil {
		return st.say(wire.WordServe, "")
	}
	// The new server ended before it served, or does neither: ended by this one it has
	// read nothing of a terminal, and once the socket to it is closed it is gone
	if errors.Is(err, os.ErrDeadlineExceeded) && os.Getppid() == server {
		unix.Kill(server, unix.SIGKILL)
		io.Copy(io.Discard, st)
	}
	st.Close()
	undo()
	for i := range l.Sessions {
		l.Sessions[i].Program.Foreign = true
	}
	s, err := rebuild(cfg, l, k)
	if err == nil {
		err = s.adopt(l)
	}
	if err != nil {
		return err
	}
	k.Close()
	return s.goOn(path, l, "the new server did not serve, and its stand-in does: how a program running now ends is not told")
}

// rebuild is the server l tells of, each session's core made of the chest's and each client
// at its place, but for what descriptors give: the socket, the programs and the connections
func rebuild(cfg config.Config, l *list, k *chest) (*server, error) {
	s := newServer(cfg, nil, nil)
	s.last = l.Last
	if err := l.each(func(is *listed) error {
		c, err := k.load(is.Core)
		if err != nil {
			return err
		}
		is.ss = s.newSession(nil, c, colorsOf(is.Draws, is.Colors))
		is.ss.id, is.ss.in, is.ss.argv, is.ss.dir = is.ID, is.Input, is.Argv, is.Dir
		is.ss.pane, is.ss.rev, is.ss.wrote, is.ss.rang = is.Pane, is.Rev, is.Pane.Wrote, is.Pane.Rang
		is.ss.said, is.ss.group, is.ss.local = is.Said, is.Group, is.Local
		if l.Version > 1 && is.Pane.Title != clean(is.ss.title, wire.MaxName) { // the last set was let go of
			is.ss.title = is.Pane.Title
		}
		is.ss.front, is.ss.titles = is.Group, []titled{{is.ss.title, is.Group}} // whose it was goes in no list
		is.ss.command, is.ss.began = is.Pane.Command, time.Now().Add(-time.Duration(clock()-is.Began))
		is.ss.ran, is.ss.failed, is.ss.times = is.Pane.Ended, is.Pane.Failed, is.Times
		is.ss.place()
		return nil
	}); err != nil {
		return nil, err
	}
	s.tree, s.says, s.read = l.Tree, l.Says, min(l.Read, len(l.Says))
	byID := map[uint32]*session{}
	for _, is := range l.Sessions {
		switch byID[is.ID] = is.ss; {
		case is.Program.Terminal >= 0:
			if s.sessions[is.ID] = is.ss; l.Version == 1 { // which had no tree
				s.tree.plant(is.ID, wire.Place{})
				is.ss.pane.ID, is.ss.rev = is.ID, s.tree.Rev
			}
		case is.Program.Ended:
			s.past[is.ID] = is.ss
		}
	}
	if err := s.tree.holds(slices.Collect(maps.Keys(s.sessions))); err != nil {
		return nil, fmt.Errorf("the sessions' list: %w", err)
	}
	for i := range l.Clients {
		j := &l.Clients[i]
		c := s.newConn(nil)
		j.c, c.hello, c.buf, c.kept = c, j.Hello, j.Read, j.Kept
		c.watches, c.whole, c.told, c.did, c.said, c.group = j.Watches, j.Whole, j.Told, j.Did, j.Said, j.Group
		c.reports, c.heard = j.Reports, min(j.Heard, len(s.says))
		c.hellos, c.greets, c.wheres, c.follows = j.Hellos, j.Hellos, j.Wheres, slices.Contains(j.Typed, noTab)
		c.answers.Store(j.Answers)
		c.lines.Store(j.Lines)
		c.colors.Store(colorsOf(j.Draws, j.Colors))
		c.moved.Store(c.watches)
		s.tree.tab(func(tb *tab) bool {
			if slices.Contains(j.Typed, tb.ID) {
				tb.typist = c
			}
			return false
		})
		if j.Search.Text != "" {
			c.asked.Store(&j.Search)
		}
		for _, n := range j.Views {
			v := &view{c: c, cols: n.Cols, rows: n.Rows, first: n.First, dirty: n.Dirty, scrolled: n.Scrolled, seq: n.Seq,
				waiting: n.Waiting, state: n.State, asks: n.Asks, asked: n.Asked}
			c.views[n.Session] = v
			if n.Over {
				v.exited = wire.Exited{Session: n.Session, Status: n.Status}
				continue
			}
			ss := byID[n.Session]
			if ss == nil || len(v.dirty) != len(all(nil, int(ss.state.Rows))) {
				return nil, fmt.Errorf("a client is at no place of session %d", n.Session)
			}
			if v.titles = ss.retold; n.Titles != ss.state.Titles {
				v.titles--
			}
			ss.mu.Lock() // the end of a synchronized update's hold may come already
			v.ss, ss.views = ss, append(ss.views, v)
			ss.mu.Unlock()
			if n.Typist {
				ss.typist.Store(v)
			}
		}
	}
	return s, nil
}

// adopt gives s, rebuilt of l, its descriptors. A client whose connection it cannot have is
// told why, and let go of.
func (s *server) adopt(l *list) error {
	f := os.NewFile(uintptr(l.Socket), "socket")
	ln, err := net.FileListener(f)
	f.Close()
	if err != nil {
		return err
	}
	s.ln, s.lock = ln.(*net.UnixListener), os.NewFile(uintptr(l.Lock), "lock")
	for _, is := range l.Sessions {
		prog, err := pty.Adopt(is.Program)
		if err != nil {
			return fmt.Errorf("session %d: %w", is.ID, err)
		}
		is.ss.mu.Lock()
		is.ss.prog = prog
		is.ss.inputs() // which its clients were told as it was
		is.ss.mu.Unlock()
	}
	for _, j := range l.Clients {
		f := os.NewFile(uintptr(j.Socket), "client")
		if nc, err := net.FileConn(f); err == nil {
			j.c.nc = nc.(*net.UnixConn)
			s.conns[j.c] = true
		} else {
			f.Write(wire.Append(j.Kept, &wire.Error{Text: "another alterm serves now, its sessions kept, and could not take this client: " + err.Error()}))
			for _, v := range j.c.views {
				j.c.drop(v)
			}
		}
		f.Close()
	}
	return nil
}

// goOn serves the sessions handed on, and answers who asked for it, with what became of
// the server
func (s *server) goOn(path string, l *list, what string) error {
	defer s.lock.Close()
	said := fmt.Sprintf("%s: %d sessions kept", what, len(s.sessions))
	if len(s.sessions) == 1 {
		said = what + ": 1 session kept"
	}
	held := time.Duration(clock() - l.Held).Round(time.Millisecond)
	s.keep(path)
	for _, is := range l.Sessions { // as one was to be, or its server knew of none
		is.ss.mu.Lock()
		is.ss.lookIn(lookSoon)
		is.ss.mu.Unlock()
	}
	s.mu.Lock() // what runs from here on may end at once
	for _, is := range l.Sessions {
		is.ss.run()
		is.ss.queue(nil)
	}
	for c := range s.conns {
		if q := c.asked.Load(); q != nil { // before a later one is read
			c.look(q)
		}
		c.mu.Lock()
		c.finds()
		c.mu.Unlock()
		s.gate.join()
		go s.attend(c, c.serve)
		c.wake()
	}
	alone := len(s.conns) == 0
	s.mu.Unlock()
	if alone { // those of other messages were told to come back as this alterm: one stands for them for as long as they have
		c := s.newConn(nil)
		c.watches, c.reports, c.led = true, true, time.Now()
		c.leaves()
	}
	if asker, err := newLine(l.Asker); err == nil {
		asker.say(wire.WordDone, fmt.Sprintf("%s, held %v", said, held))
		asker.Close()
	}
	return s.serve(path)
}

// descriptor is the number of c's
func descriptor(c syscall.Conn) int {
	n := -1
	if raw, err := c.SyscallConn(); err == nil {
		raw.Control(func(fd uintptr) { n = int(fd) })
	}
	return n
}

// clock is the system's time since it started, in nanoseconds: the same in any process
func clock() int64 {
	var ts unix.Timespec
	unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts)
	return ts.Nano()
}
