//go:build linux || freebsd

package server

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"maps"
	"math"
	"math/bits"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	conf "github.com/lixenwraith/config"
	"github.com/lixenwraith/terminal"
)

// How soon after a change it is kept; how long a step that reads the lines of a session that writes
// is after the one before, more than a search's as no one waits for it; how long a session that
// ended by itself counts as there yet, as a machine that goes down may end the shells ahead of the
// server; and how far apart are the layouts kept for that
const (
	keptSoon  = time.Second
	keptRest  = 2 * time.Millisecond
	onceCells = 1 << 18 // read in one step at most
	missMost  = 5 * time.Second
	missApart = 250 * time.Millisecond
)

// What lies on a shelf: the layout, the one that was brought back or refused as the server started,
// and each session's lines, behind its number
const (
	keptNow   = "sessions"
	keptWas   = "sessions.last"
	keptLines = ".lines"
)

// A file of a shelf is its mark, what it holds and, last, the CRC-32 of all before. keptVersion is
// the version of the layout's form, of which this server reads those from keptLeast on: 1 had no
// program's arguments. linesVersion is that of a session's lines, and numbers past numMost are none
// that a server came to.
const (
	layoutMark             = "altk"
	linesMark              = "altl"
	keptVersion, keptLeast = 3, 1
	linesVersion           = 1
	numMost                = 1 << 31
)

// layoutMost bounds the layout's file, by what the most sessions, a group and a tab for each, take
// with every name at its longest, and linesMost one session's lines, of which the last are kept
const (
	layoutMost = 1<<10 + wire.MaxSessions*(6*8+wire.MaxName+wire.MaxDir+8+config.ArgCount*8+config.ArgsMost+6*8+wire.MaxName+7*8+wire.MaxName+2*4*8) + wire.MaxPins*8
	linesMost  = 256 << 20
)

// layout is what is kept of a server but its sessions' lines
type layout struct {
	At       int64  // when it was so, in nanoseconds since 1970
	Over     bool   // the server was told to end then
	Last     uint32 // the last session's number
	Sessions []placed
	Tree     tree
}

// placed is what is kept of a session: its size, the program in its foreground by its name, and
// that one's directory on this machine; and its arguments, where a line of the settings has them
// typed again, and so for no other program's to lie in a file
type placed struct {
	ID           uint32
	Cols, Rows   int
	Program, Dir string
	Args         []string
}

func (l *layout) bytes() []byte {
	p, version := &pack{b: []byte(layoutMark)}, keptVersion
	if !l.Tree.hasPins() {
		version-- // which an alterm of before reads
	}
	num(p, &version)
	l.walk(p, version)
	return summed(p.b)
}

// stamped is a layout's bytes, of no time yet, as of at, and with over of a server told to end
// then: the first two fields walk has, behind the mark and the version
func stamped(b []byte, at time.Time, over bool) []byte {
	b = slices.Clone(b[:len(b)-4])
	binary.LittleEndian.PutUint64(b[len(layoutMark)+8:], uint64(at.UnixNano()))
	if over {
		b[len(layoutMark)+16] = 1
	}
	return summed(b)
}

func (l *layout) walk(p *pack, version int) {
	num(p, &l.At)
	p.flag(&l.Over)
	num(p, &l.Last)
	several(p, &l.Sessions, func(at *placed) {
		num(p, &at.ID)
		num(p, &at.Cols, &at.Rows)
		p.text(&at.Program, &at.Dir)
		if version > 1 {
			several(p, &at.Args, func(arg *string) { p.text(arg) })
		}
	})
	l.Tree.walk(p, version > 2)
}

func summed(b []byte) []byte { return binary.LittleEndian.AppendUint32(b, crc32.ChecksumIEEE(b)) }

// unsummed is what lies in a file of a shelf behind its mark, refused where that or the sum is
// another
func unsummed(b []byte, mark string) ([]byte, error) {
	n := len(b) - 4
	if n < len(mark) || string(b[:len(mark)]) != mark {
		return nil, errors.New("it is no file of alterm's sessions")
	}
	if crc32.ChecksumIEEE(b[:n]) != binary.LittleEndian.Uint32(b[n:]) {
		return nil, errors.New("it is not as it was written")
	}
	return b[len(mark):n], nil
}

// parseLayout is the layout b holds, refused whole where it is none that a server had. Its tree
// counts its changes anew.
func parseLayout(b []byte) (*layout, error) {
	b, err := unsummed(b, layoutMark)
	if err != nil {
		return nil, err
	}
	p, l, version := &pack{b: b, read: true}, &layout{}, 0
	if num(p, &version); !p.bad && (version < keptLeast || version > keptVersion) {
		return nil, fmt.Errorf("it is of form %d, and this alterm reads %d to %d", version, keptLeast, keptVersion)
	}
	if l.walk(p, version); p.bad || len(p.b) > 0 {
		return nil, errors.New("it is not whole")
	}
	t, ids := &l.Tree, make([]uint32, 0, len(l.Sessions))
	t.Rev, t.Order = 1, 1
	for _, g := range t.Groups {
		g.Rev = 1
		for _, tb := range g.Tabs {
			tb.Rev = 1
		}
	}
	for _, at := range l.Sessions {
		if ids = append(ids, at.ID); at.ID == 0 || at.ID > l.Last {
			return nil, fmt.Errorf("it numbers a session %d", at.ID)
		}
	}
	if max(l.Last, t.Group, t.Tab, t.Split) >= numMost {
		return nil, errors.New("it numbers more than a server came to")
	}
	return l, t.holds(ids)
}

// holds is why t is no tree that a server has with the sessions ids, nil where it is: of one that
// comes from without all is asked that the changes keep to
func (t *tree) holds(ids []uint32) error {
	none := errors.New("its groups, tabs and panes are none that a server has")
	var groups, tabs, splits, panes []uint32
	var names []string
	for _, g := range t.Groups {
		of := make([]uint32, 0, len(g.Tabs))
		for _, tb := range g.Tabs {
			of, panes = append(of, tb.ID), append(panes, tb.panes()...)
			if tb.Rev == 0 || tb.Rev > t.Rev || tb.Fill && len(tb.Parts) == 1 {
				return none
			}
			for _, p := range tb.Parts {
				if p.Of > 0 {
					splits = append(splits, p.ID)
				}
			}
		}
		if g.Name == "" || g.Rev == 0 || g.Rev > t.Rev || !slices.Contains(of, g.Shown) || g.Before != 0 && !slices.Contains(of, g.Before) || g.Before == g.Shown {
			return none
		}
		groups, tabs, names = append(groups, g.ID), append(tabs, of...), append(names, g.Name)
	}
	if len(ids) > wire.MaxSessions || len(panes) != len(ids) || len(splits) > len(ids) || t.Last != 0 && !slices.Contains(groups, t.Last) ||
		t.Order > t.Rev || !numbered(groups, t.Group) || !numbered(tabs, t.Tab) || !numbered(splits, t.Split) || !numbered(panes, math.MaxUint32) {
		return none
	}
	slices.Sort(names)
	if slices.Sort(panes); len(slices.Compact(names)) != len(groups) || !slices.Equal(panes, slices.Sorted(slices.Values(ids))) {
		return none
	}
	for i, id := range t.Pins {
		if id != 0 && (!slices.Contains(ids, id) || slices.Contains(t.Pins[:i], id)) {
			return none
		}
	}
	all := t.since(0)
	if m, err := wire.Parse(wire.TypeTree, wire.Append(nil, all)[5:]); err != nil || !reflect.DeepEqual(m, all) {
		return none
	}
	return nil
}

// numbered is whether ids are from 1 to last, and each there once
func numbered(ids []uint32, last uint32) bool {
	ids = slices.Sorted(slices.Values(ids))
	return len(ids) == 0 || ids[0] > 0 && ids[len(ids)-1] <= last && len(slices.Compact(slices.Clone(ids))) == len(ids)
}

// shelf is the directory in which a server keeps its sessions for the next one, its own while it
// runs
type shelf struct {
	s     *server
	dir   string
	lock  *os.File
	every time.Duration // from one save to the next at least
	lines int           // of each session, how many are kept

	// Under the server's mu: when the next save is, nil for none to come, and the soonest it may be;
	// the layouts as they were ahead of each session's end by itself, missMost at most; and that
	// the server is told to end, or did, so that what was kept stays
	timer  *time.Timer
	next   time.Time
	missed []missed
	over   bool

	// Under this, which one save holds at a time: the layout written last, no time in it; whether
	// the last save came to nothing; and that the file as the server started is another's to look at
	saving  sync.Mutex
	last    []byte
	failed  bool
	refused bool
}

type missed struct {
	at     time.Time
	layout []byte
}

// moved has the tree saved soon, every after the last save at the soonest: with nothing that moves
// no timer is set. As the rest up to miss it is under the server's mu, and does nothing with no
// shelf.
func (k *shelf) moved() {
	if k != nil && k.timer == nil && !k.over {
		k.timer = time.AfterFunc(max(keptSoon, time.Until(k.next)), k.tick)
	}
}

// wrote has a session's lines saved, where any are kept
func (k *shelf) wrote() {
	if k != nil && k.lines > 0 {
		k.moved()
	}
}

// missing is how long yet a session that ended by itself counts as there, 0 where none does
func (k *shelf) missing() time.Duration {
	if k == nil || k.over {
		return 0
	}
	k.missed = slices.DeleteFunc(k.missed, func(m missed) bool { return time.Since(m.at) >= missMost })
	if len(k.missed) == 0 {
		return 0
	}
	return missMost - time.Since(k.missed[len(k.missed)-1].at)
}

// miss keeps the layout as it is ahead of the end of a session that no client asked for
func (k *shelf) miss() {
	if d := k.missing(); k != nil && !k.over && missMost-d >= missApart {
		k.missed = append(k.missed, missed{time.Now(), k.s.layout().bytes()})
	}
}

// layout is the server's as it is, its sessions as they were looked at last; under mu
func (s *server) layout() *layout {
	l := &layout{Last: s.last, Tree: s.tree}
	for _, ss := range s.sessions {
		l.Sessions = append(l.Sessions, ss.at)
	}
	slices.SortFunc(l.Sessions, func(a, b placed) int { return cmp.Compare(a.ID, b.ID) })
	return l
}

// tick is a save by the clock, put off while a session that ended just now counts as there
func (k *shelf) tick() {
	k.s.mu.Lock()
	if d := k.missing(); d > 0 {
		k.timer = time.AfterFunc(d, k.tick)
		k.s.mu.Unlock()
		return
	}
	k.timer, k.next = nil, time.Now().Add(k.every)
	k.s.mu.Unlock()
	k.save(false)
}

// save writes the layout as it is by now where it is another than was written last, and the lines
// of each session that wrote since. With over the server is told to end, and what ended just ahead
// of it is kept too.
func (k *shelf) save(over bool) {
	k.saving.Lock()
	defer k.saving.Unlock()
	s := k.s
	s.gate.enter()
	s.mu.Lock()
	all := slices.Collect(maps.Values(s.sessions))
	s.mu.Unlock()
	for _, ss := range all {
		ss.located(over)
	}
	s.mu.Lock()
	if k.over && !over {
		s.mu.Unlock()
		s.gate.leave()
		return
	}
	l := s.layout()
	if len(k.missed) > 0 && over {
		now := l.Sessions
		if was, err := parseLayout(k.missed[0].layout); err == nil {
			for i := range was.Sessions {
				if j := slices.IndexFunc(now, func(p placed) bool { return p.ID == was.Sessions[i].ID }); j >= 0 {
					was.Sessions[i] = now[j]
				}
			}
			l = was
		}
	}
	b := l.bytes()
	s.mu.Unlock()
	s.gate.leave()

	if len(l.Sessions) == 0 {
		k.clear()
		k.last = nil
		return
	}
	var err error
	if over || !bytes.Equal(b, k.last) {
		if err = k.put(keptNow, stamped(b, time.Now(), over), layoutMost); err == nil {
			k.last = b
		}
	}
	if k.lines > 0 {
		w := &scribe{}
		for _, ss := range all {
			if fed := ss.fed.Load(); fed != ss.line {
				lost := k.put(strconv.FormatUint(uint64(ss.id), 10)+keptLines, w.lines(ss, k.lines, over), linesMost)
				if err = cmp.Or(err, lost); lost == nil {
					ss.line = fed
				}
			}
		}
		if cap(w.out) > readSize {
			s.handBack()
		}
	}
	k.sweep(l.Sessions)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		if !k.failed {
			s.tellOf(0, "since %s the sessions are not kept, and the file from before is as it was: %v", stamp(time.Now()), err)
		}
		k.moved()
	}
	k.failed = err != nil
}

func (k *shelf) put(name string, b []byte, most int64) error {
	return conf.FileStore{Path: filepath.Join(k.dir, name), Mode: 0o600, DirMode: 0o700, Security: conf.SecurityOptions{MaxFileSize: most}}.Store(b)
}

// take reads a file that no one but the user may have written, nor read
func (k *shelf) take(name string, most int64) ([]byte, error) {
	return conf.FileStore{Path: filepath.Join(k.dir, name), Security: conf.SecurityOptions{EnforceFileOwnership: true, RefusePerm: 0o077, MaxFileSize: most}}.Load()
}

// sweep takes away the lines of sessions that are gone, of all where none are to be kept, and what
// a save cut short left
func (k *shelf) sweep(kept []placed) {
	files, _ := os.ReadDir(k.dir)
	for _, f := range files {
		of, lines := strings.CutSuffix(f.Name(), keptLines)
		id, err := strconv.ParseUint(of, 10, 32)
		gone := lines && err == nil && (k.lines == 0 || !slices.ContainsFunc(kept, func(p placed) bool { return uint64(p.ID) == id }))
		if gone || strings.HasSuffix(f.Name(), ".tmp") {
			os.Remove(filepath.Join(k.dir, f.Name()))
		}
	}
}

// clear leaves nothing to be brought back. A file that was refused is the user's to look at.
func (k *shelf) clear() {
	if os.Remove(filepath.Join(k.dir, keptNow)); !k.refused {
		os.Remove(filepath.Join(k.dir, keptWas))
	}
	k.sweep(nil)
}

// located has the directory of the session's program, and its name, as the kernel has them now.
// With over the machine may be going down: a program that is gone from in front of its shell by now
// is the one that was there.
func (ss *session) located(over bool) {
	name, dir, group, _ := ss.prog.Foreground()
	is := ss.runsNow(name)
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if over && ss.group != 0 && group != ss.group {
		name, dir, group = "", "", 0
	}
	ss.tells(name, is, dir, group)
}

// ends are the signals by which a server is told to end: those that end a program and that this one
// was not started ignoring, as nohup starts it with SIGHUP
func ends() (all []os.Signal) {
	for _, sig := range [...]os.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(sig) {
			all = append(all, sig)
		}
	}
	return all
}

// heed has the server end once it is told to, until the function it returns is called
func (s *server) heed() func() {
	told, done := make(chan os.Signal, 1), make(chan struct{})
	if len(s.ends) > 0 { // Notify takes none for all
		signal.Notify(told, s.ends...)
	}
	go func() {
		select {
		case <-told:
			s.told()
		case <-done:
		}
	}()
	return func() {
		signal.Stop(told)
		close(done)
	}
}

// told ends the server as it was told to, its sessions kept
func (s *server) told() {
	if s.back != nil {
		<-s.back
	}
	s.mu.Lock()
	k, closing := s.kept, s.closing
	if s.closing = true; k != nil && !closing {
		if k.missing() == 0 { // and what ended longer ago is let go of
			k.miss() // for what ends from here on till it is saved
		}
		k.over = true
	}
	s.mu.Unlock()
	if closing {
		return
	}
	if k != nil {
		k.save(true)
	}
	s.ln.Close()
}

// leave lets go of the shelf as the server ends: with its last session, nothing is left on it
func (s *server) leave() {
	s.mu.Lock()
	k, told := s.kept, false
	if k != nil {
		told, k.over = k.over, true
	}
	empty := len(s.sessions) == 0
	s.mu.Unlock()
	if k == nil {
		return
	}
	k.saving.Lock() // one under way comes to its end
	defer k.saving.Unlock()
	if !told && empty {
		k.clear()
		os.Remove(k.dir)
	}
	k.lock.Close()
}

// scribe writes sessions' lines as they are kept: text as UTF-8, a line feed behind each line,
// however many rows it wraps over, and ahead of each run of another style a byte 1 and that, with
// which no line begins but in the terminal's own colors
type scribe struct {
	out    []byte
	cells  []core.Cell
	wraps  []uint64
	planes []uint64 // the rows that may hold an extra, and one's
	extras []core.Extra
	starts []int // where in out a line begins, one of some hundred
}

// style is how a run of cells looks: its colors and attributes, less the width of its runes
type style struct {
	fg, bg color.RGB
	attrs  terminal.Attr
}

const styleMark, styleSize = 1, 8

var ownColors = style{attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}

// lines are the last of ss's rows, most at most: history's and the main screen's as far as it is
// written, though a program has the alternate one. They are read as a
// search reads them, a step at a time, and with a rest between two while the program writes, but
// where the server is about to end. Where history lets go of lines faster than they are read, which
// steps would never catch up with, the last are read in one.
func (w *scribe) lines(ss *session, most int, over bool) []byte {
	w.out = binary.LittleEndian.AppendUint32(append(w.out[:0], linesMark...), linesVersion)
	head, gate, is, blank := len(w.out), &ss.srv.gate, ownColors, 0
	var next, end int64 // the line that comes next, by its number, and the one past the last
	var st core.State
	var fed uint64
	var done time.Time // when the step before was
	for begun, once := false, false; ; begun = true {
		gate.enter()
		if once { // ahead of the lock: so much memory made is a wait of its own
			w.cells = make([]core.Cell, onceCells)
		} else if !over && begun && ss.fed.Load() != fed {
			time.Sleep(time.Until(done.Add(keptRest)))
		}
		ss.mu.Lock()
		was := st
		st, fed = ss.state, ss.fed.Load()
		top, cols := int64(st.Lines), int(st.Cols)
		oldest, rows := top-int64(st.History), min(stepRows, max(stepCells/cols, 1))
		if !once && begun && next < oldest {
			ss.mu.Unlock()
			gate.leave()
			once = true
			continue
		}
		if once {
			rows = max(onceCells/cols, 1)
		}
		if !begun || once || was.Cols != st.Cols || was.Lines>>32 != st.Lines>>32 { // or they are numbered anew
			end = top + int64(st.Rows)
			if next = end - int64(most); once {
				next = max(next, end-int64(rows))
			}
			w.out, w.starts, is, blank, next = w.out[:head], w.starts[:0], ownColors, 0, max(next, oldest)
		}
		n := min(rows, int(max(end-next, 0)))
		w.read(ss.core, &st, int(next-top), n)
		names := ss.names
		ss.mu.Unlock()
		gate.leave()
		if n == 0 {
			break
		}
		if w.ended(head) {
			w.starts = append(w.starts, len(w.out))
		}
		for i := range n {
			is, blank = w.row(w.cells[i*cols:][:cols], names, w.wraps[i>>6]>>(i&63)&1 != 0, is, blank, head)
		}
		if next, done = next+int64(n), time.Now(); once {
			break
		}
	}
	if !w.ended(head) { // the last row wraps, below a program's margins
		w.row(nil, nil, false, is, 0, head)
	}
	if more := len(w.out) - linesMost + 4; more > 0 { // the last of them, from a line's start on
		w.starts = append(w.starts, len(w.out))
		i := slices.IndexFunc(w.starts, func(at int) bool { return at >= head+more || at == len(w.out) })
		w.out = slices.Delete(w.out, head, w.starts[i])
	}
	return summed(w.out)
}

// read copies n rows from row y on, history's and the main screen's, whichever screen shows
func (w *scribe) read(k core.Core, st *core.State, y, n int) {
	cols, above, behind := int(st.Cols), n, 0
	if st.Modes&core.ModeAltScreen != 0 {
		above = min(max(-y, 0), n)
		behind = n - above
	}
	w.cells = slices.Grow(w.cells[:0], n*cols)[:n*cols]
	k.Rows(w.cells[:above*cols], y, above)
	w.hides(k, w.cells[:above*cols], cols, y, above)
	w.wraps = k.Wraps(w.wraps, y, above)
	if behind == 0 {
		return
	}
	k.Rows(w.cells[above*cols:], core.Behind+y+above, behind)
	w.hides(k, w.cells[above*cols:], cols, core.Behind+y+above, behind)
	for i, word := range k.Wraps(nil, core.Behind+y+above, behind) {
		for ; word != 0; word &= word - 1 {
			at := above + (i<<6 | bits.TrailingZeros64(word))
			w.wraps = append(w.wraps, make([]uint64, max(at>>6+1-len(w.wraps), 0))...)
			w.wraps[at>>6] |= 1 << (at & 63)
		}
	}
	w.wraps = append(w.wraps, make([]uint64, max((n+63)>>6-len(w.wraps), 0))...)
}

// hides puts spaces for the concealed ones of n rows' cells from row y on: a file has none, nor does the next
// server show what no client did
func (w *scribe) hides(k core.Core, cells []core.Cell, cols, y, n int) {
	w.planes = k.Planes(w.planes, y, n)
	for i, word := range w.planes {
		for ; word != 0; word &= word - 1 {
			at := i<<6 | bits.TrailingZeros64(word)
			w.extras = slices.Grow(w.extras[:0], cols)[:cols]
			k.Extras(w.extras, y+at, 1)
			for x := range w.extras {
				if c := &cells[at*cols+x]; w.extras[x].Kind&core.Concealed != 0 {
					c.Rune, c.Attrs = ' ', c.Attrs&^(terminal.AttrWide|terminal.AttrSpacer)
				}
			}
		}
	}
}

// ended is whether no line is begun in what is written from head on
func (w *scribe) ended(head int) bool { return len(w.out) == head || w.out[len(w.out)-1] == '\n' }

// row writes a row's cells behind what has the style is. blank is the lines before that hold
// nothing: they are written once one comes that does, so that none is behind the last.
func (w *scribe) row(row []core.Cell, names []string, wraps bool, is style, blank, head int) (style, int) {
	n := len(row)
	if wraps && row[n-1].Rune == 0 && row[n-1].Attrs&terminal.AttrSpacer == 0 { // where a wide rune did not fit
		n--
	}
	for n > 0 && row[n-1].Rune == 0 && row[n-1].Attrs == ownColors.attrs {
		n--
	}
	if n == 0 && !wraps && w.ended(head) {
		return is, blank + 1
	}
	for ; blank > 0; blank-- {
		w.out = append(w.out, '\n')
	}
	for i := range row[:n] {
		c := &row[i]
		if c.Attrs&terminal.AttrSpacer != 0 {
			continue
		}
		if st := (style{c.Fg, c.Bg, c.Attrs &^ terminal.AttrWide}); st != is {
			w.style(st)
			is = st
		}
		switch {
		case c.Rune == 0:
			w.out = append(w.out, ' ')
		case c.Rune >= core.ClusterFirst:
			w.out = append(w.out, names[c.Rune-core.ClusterFirst]...)
		default:
			w.out = utf8.AppendRune(w.out, c.Rune)
		}
	}
	if !wraps {
		if is != ownColors {
			w.style(ownColors)
		}
		w.out, is = append(w.out, '\n'), ownColors
	}
	return is, 0
}

func (w *scribe) style(st style) {
	w.out = append(w.out, styleMark, st.fg.R, st.fg.G, st.fg.B, st.bg.R, st.bg.G, st.bg.B)
	w.out = binary.LittleEndian.AppendUint16(w.out, uint16(st.attrs))
}

// feedLines feeds k the lines that b, a session's file, holds, and reports why it does not: k is
// then to be let go of. What is fed is text, line ends and styles, whatever b is.
func feedLines(k core.Core, b []byte) error {
	b, err := unsummed(b, linesMark)
	if err != nil {
		return err
	}
	if len(b) < 4 || binary.LittleEndian.Uint32(b) != linesVersion {
		return errors.New("it is of another form")
	}
	bad := errors.New("it holds what no line does")
	out, cols := make([]byte, 0, readSize), int(k.State().Cols)
	long, filled := 0, false // the line's bytes so far, and whether any has a ground of its own
	for b = b[4:]; len(b) > 0; {
		if len(out) > readSize-64 {
			k.Feed(out)
			out = out[:0]
		}
		switch r, n := utf8.DecodeRune(b); {
		case b[0] == '\n':
			if filled && long > cols {
				k.Feed(out)
				out = unfill(out[:0], k)
			}
			out, b, long, filled = append(out, "\r\n"...), b[1:], 0, false
		case b[0] == styleMark && len(b) > styleSize:
			st := style{color.RGB{R: b[1], G: b[2], B: b[3]}, color.RGB{R: b[4], G: b[5], B: b[6]}, terminal.Attr(binary.LittleEndian.Uint16(b[7:]))}
			if st.attrs&^(terminal.AttrStyle|terminal.AttrFgColor|terminal.AttrBgColor) != 0 {
				return bad
			}
			out, b, filled = st.appendSGR(out), b[1+styleSize:], filled || st.attrs&terminal.AttrBgDefault == 0
		case r < ' ', r >= 0x7f && r < 0xa0, r == utf8.RuneError && n <= 1:
			return bad
		default:
			out, b, long = append(out, b[:n]...), b[n:], long+n
		}
	}
	k.Feed(out)
	return nil
}

// unfill appends what erases the row past the text k was fed last: one that a line wrapped on to at
// the screen's foot came filled with the ground in force there
func unfill(out []byte, k core.Core) []byte {
	st := k.State()
	row := make([]core.Cell, st.Cols)
	if k.Rows(row, int(st.CursorY), 1); st.CursorX < st.Cols-1 || row[st.Cols-1].Rune == 0 && row[st.Cols-1].Attrs&terminal.AttrSpacer == 0 {
		out = append(out, "\x1b[m\x1b[K"...)
	}
	return out
}

// sgrs are the attributes SGR sets, each where its bits under mask are its own
var sgrs = [...]struct {
	attr, mask terminal.Attr
	sgr        string
}{
	{terminal.AttrBold, terminal.AttrBold, ";1"}, {terminal.AttrDim, terminal.AttrDim, ";2"}, {terminal.AttrItalic, terminal.AttrItalic, ";3"},
	{terminal.AttrUnderline, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4"},
	{terminal.AttrUnderlineDouble, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";21"},
	{terminal.AttrUnderlineCurly, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:3"},
	{terminal.AttrUnderlineDotted, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:4"},
	{terminal.AttrBlink, terminal.AttrBlink, ";5"}, {terminal.AttrReverse, terminal.AttrReverse, ";7"},
	{terminal.AttrStrikethrough, terminal.AttrStrikethrough, ";9"},
}

// appendSGR appends the sequence that has what follows look so
func (st style) appendSGR(b []byte) []byte {
	b = append(b, "\x1b[0"...)
	for _, s := range sgrs {
		if st.attrs&s.mask == s.attr {
			b = append(b, s.sgr...)
		}
	}
	for i, c := range [...]color.RGB{st.fg, st.bg} {
		base := 38 + 10*i
		switch {
		case st.attrs&[...]terminal.Attr{terminal.AttrFgDefault, terminal.AttrBgDefault}[i] != 0:
		case st.attrs&[...]terminal.Attr{terminal.AttrFg256, terminal.AttrBg256}[i] != 0:
			b = fmt.Appendf(b, ";%d;5;%d", base, c.R)
		default:
			b = fmt.Appendf(b, ";%d;2;%d;%d;%d", base, c.R, c.G, c.B)
		}
	}
	return append(b, 'm')
}

// shelve opens the server's shelf, nil where there is none: with every 0 what lies there goes, so
// that nothing old is brought back once it is another. Why there is none is told.
func (s *server) shelve(path string) *shelf {
	dir, on := config.State(path), s.cfg.Restore.Every > 0
	if dir == "" {
		if on {
			s.say(0, "the sessions are not kept: the user has no home, and no XDG_STATE_HOME")
		}
		return nil
	}
	var err error
	if on {
		err = os.MkdirAll(dir, 0o700)
	}
	var lock *os.File
	if err == nil {
		lock, err = own(dir)
	}
	switch {
	case errors.Is(err, fs.ErrNotExist) && !on:
		return nil
	case errors.Is(err, errServing):
		s.say(0, "the sessions are not kept: another server that runs keeps its own in %s", dir)
		return nil
	case err != nil:
		s.say(0, "the sessions are not kept: %s %v", dir, err)
		return nil
	}
	k := &shelf{s: s, dir: dir, lock: lock, every: s.cfg.Restore.Every, lines: s.cfg.Restore.History}
	if !on {
		k.clear()
		os.Remove(dir)
		lock.Close()
		return nil
	}
	return k
}

// keep has a server that took over another's sessions keep them from here on
func (s *server) keep(path string) {
	if k := s.shelve(path); k != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.kept = k
		k.moved()
	}
}

// side runs f for each number below n, as many side by side as there are processors
func side(n int, f func(i int)) {
	var all sync.WaitGroup
	turn := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range n {
		turn <- struct{}{}
		all.Go(func() {
			f(i)
			<-turn
		})
	}
	all.Wait()
}
