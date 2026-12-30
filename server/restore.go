//go:build linux || freebsd

package server

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
	conf "github.com/lixenwraith/config"
	"golang.org/x/sys/unix"
)

// How long what a session brought back writes is its shell's first prompt, and no news; and how
// long a program's line waits for that shell to read one, looked at so often
const (
	freshMost = 5 * time.Second
	againMost = 10 * time.Second
	againStep = 10 * time.Millisecond
	againRest = 50 * time.Millisecond // how long it reads one before that is typed: a file of its own may be at what turns the terminal so ahead of a program
)

// cellsMost bounds the cells of all the screens brought back, whose sizes a file may give as it
// likes: past it each has 80 by 24, until a client shows it and gives it its own
const cellsMost = 1 << 22

// stamp is a time as the user reads it
func stamp(t time.Time) string { return t.Format("2006-01-02 15:04:05") }

// saysMost is how many things a server has to tell at most: more than a start of the most
// sessions there are has
const saysMost = 1 << 14

// say has the server tell something of session id, or of none, 0: each client that asks for that
// once, and once who asks by a WordReport; tellOf is that under mu
func (s *server) say(id uint32, format string, v ...any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tellOf(id, format, v...)
}

func (s *server) tellOf(id uint32, format string, v ...any) {
	if len(s.says) == saysMost {
		return
	}
	s.says = append(s.says, wire.Report{Session: id, At: time.Now().UnixNano(), Text: clean(fmt.Sprintf(format, v...), wire.MaxReport)})
	for c := range s.conns {
		if c.reports {
			c.moved.Store(true)
			c.wake()
		}
	}
}

// report answers a client that asks what there is to tell
func (c *conn) report() {
	c.s.mu.Lock()
	var all []string
	for _, r := range c.s.says[c.s.read:] {
		if r.Session != 0 {
			r.Text = fmt.Sprintf("  session %d: %s", r.Session, r.Text)
		}
		all = append(all, r.Text)
	}
	c.s.read = len(c.s.says)
	c.s.mu.Unlock()
	c.wmu.Lock()
	defer c.wmu.Unlock()
	c.put(wire.AppendWord(nil, wire.WordDone, strings.Join(all, "\n")))
}

// Report is what the server that runs has to tell of the sessions it brought back and of those it
// keeps, "" for nothing: each thing once. A server of before there was any of this has nothing.
func Report() string { return reportOf(config.Socket()) }

func reportOf(path string) string {
	conn, err := net.Dial("unix", path)
	if err != nil {
		return ""
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(hereWait))
	if _, err := conn.Write(wire.AppendWord(nil, wire.WordReport, "")); err != nil {
		return ""
	}
	var buf []byte
	for read := make([]byte, 4096); ; {
		kind, payload, rest, err := wire.Next(buf)
		if kind == wire.TypeReplace {
			if w, text, err := wire.ParseWord(payload); err == nil && w == wire.WordDone {
				return text
			}
			return ""
		}
		if err != nil {
			return ""
		}
		if kind != 0 { // its Hello, of whatever version
			buf = rest
			continue
		}
		n, err := conn.Read(read)
		if buf = append(buf, read[:n]...); err != nil && n == 0 {
			return ""
		}
	}
}

// isBack is whether all that was kept is brought back
func (s *server) isBack() bool {
	select {
	case <-s.back:
		return true
	default:
		return s.back == nil
	}
}

// bringBack makes the groups, tabs and panes that the last server kept, each pane a new shell in
// the directory it had, and has the server keep its own from then on. Clients wait for that.
func (s *server) bringBack(path string) {
	defer time.AfterFunc(startGrace, s.idle)
	defer close(s.back)
	if s.cfg.Restore.Unread {
		if file := s.waiting(path); file != "" {
			s.say(0, "the sessions from before wait in %s, as the settings for them are refused", file)
		}
		return
	}
	k := s.shelve(path)
	if k == nil {
		return
	}
	run, ok := k.bring()
	if !ok {
		k.lock.Close()
		return
	}
	k.save(false) // from here on a server lost is brought back as it was now
	s.mu.Lock()
	s.kept = k
	s.mu.Unlock()
	for _, f := range run {
		f()
	}
}

// waiting is the file with the sessions of a server before, which this one has left for one that can read the settings
// for them, "" for none
func (s *server) waiting(path string) string {
	dir := config.State(path)
	if !s.cfg.Restore.Unread || dir == "" {
		return ""
	}
	file := filepath.Join(dir, keptNow)
	if _, err := os.Lstat(file); err != nil {
		return ""
	}
	return file
}

// bring makes what lies on the shelf, and returns what has each session run. The file is read by
// another name: a start that it ends finds none, and is not ended by it again. Where no shell at
// all starts it is not ok: the settings may be at fault, and the file stays for the next start.
func (k *shelf) bring() (run []func(), ok bool) {
	s, was := k.s, filepath.Join(k.dir, keptWas)
	k.refused = true
	err := os.Rename(filepath.Join(k.dir, keptNow), was)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Lstat(was); err == nil {
			s.say(0, "what a start before could not bring back is not tried again: %s", was)
		} else {
			k.refused = false
		}
		k.sweep(nil)
		return nil, true
	}
	var b []byte
	if err == nil {
		b, err = k.take(keptWas, layoutMost)
	}
	var l *layout
	if err == nil {
		l, err = parseLayout(b)
	}
	if err != nil {
		s.say(0, "what was kept is not brought back: %v: %s", err, was)
		k.sweep(nil)
		return nil, true
	}
	k.refused = false
	if k.sweep(l.Sessions); len(l.Sessions) == 0 {
		return nil, true
	}
	from := stamp(time.Unix(0, l.At)) + ", as the server was ended"
	if !l.Over {
		from = stamp(time.Unix(0, l.At)) + ", a save: the server was not ended"
	}
	cells := 0
	for i := range l.Sessions {
		at := &l.Sessions[i]
		at.Cols, at.Rows = clamp(at.Cols, at.Rows)
		if cells += at.Cols * at.Rows; cells > cellsMost {
			at.Cols, at.Rows = 80, 24
		}
	}
	makes := make([]making, len(l.Sessions))
	side(len(makes), func(i int) { makes[i] = k.make(&l.Sessions[i], from) })
	s.mu.Lock()
	s.last, s.tree = l.Last, l.Tree
	s.mu.Unlock()
	for i := range makes {
		m := &makes[i]
		if ss, err := s.remake(m); err != nil {
			m.lost = append(m.lost, fmt.Sprintf("it is not back: %v", err))
		} else {
			run = append(run, func() {
				if ss.run(); m.again != nil {
					ss.again.Store(true)
					go s.retype(ss, m)
				}
			})
		}
	}
	if len(run) == 0 {
		s.say(0, "what was kept is not brought back, and is for the next start: %s", makes[0].lost[len(makes[0].lost)-1])
		os.Rename(was, filepath.Join(k.dir, keptNow))
		return nil, false
	}
	if len(run) == 1 {
		s.say(0, "1 session is back of %d, from %s", len(makes), from)
	} else {
		s.say(0, "%d sessions are back of %d, from %s", len(run), len(makes), from)
	}
	for _, m := range makes {
		for _, lost := range m.lost {
			s.say(m.id, "%s", lost)
		}
	}
	return run, true
}

// making is a session as it is brought back: its number, its shell and the directory for that, the
// core with what stands above the shell, the program's line to be typed there, and what is lost
type making struct {
	id        uint32
	argv      []string
	dir, name string
	core      core.Core
	again     []string
	lost      []string
}

// make reads what of a session does not hang on the others. The pane says itself, above its shell,
// from when it is and what it lost.
func (k *shelf) make(at *placed, from string) making {
	m, why := making{id: at.ID, argv: k.s.shell(), dir: at.Dir, name: at.Program}, ""
	if err := enterable(at.Dir); err != nil {
		m.dir = home()
		m.lost = append(m.lost, fmt.Sprintf("%s: %v: its shell starts at home", clean(at.Dir, wire.MaxDir), err))
	} else {
		m.again, why = k.s.again(at)
	}
	if shell := filepath.Base(m.argv[0]); m.again == nil && at.Program != "" && at.Program != shell {
		m.lost = append(m.lost, clean(at.Program, wire.MaxName)+" ran in it"+why)
	}
	m.core = vt.New(at.Cols, at.Rows, k.s.cfg.History)
	if k.lines > 0 {
		b, err := k.take(strconv.FormatUint(uint64(at.ID), 10)+keptLines, linesMost)
		if err == nil {
			err = feedLines(m.core, b)
		}
		if err != nil && !errors.Is(err, conf.ErrConfigNotFound) { // which one has that wrote nothing
			m.core = vt.New(at.Cols, at.Rows, k.s.cfg.History)
			m.lost = append(m.lost, fmt.Sprintf("its lines are not back: %v", err))
		}
	}
	m.core.Feed([]byte("\x1b[0;2m[alterm: back from " + from + "]\r\n"))
	for _, lost := range m.lost {
		m.core.Feed([]byte("[" + lost + "]\r\n"))
	}
	m.core.Feed([]byte("\x1b[m"))
	return m
}

// enterable is why no program can be started in dir
func enterable(dir string) error {
	if dir == "" {
		return errors.New("a directory that was not told")
	}
	st, err := os.Stat(dir)
	if err == nil && !st.IsDir() {
		err = unix.ENOTDIR
	}
	if err == nil {
		err = unix.Access(dir, unix.X_OK)
	}
	if reason, ok := errors.AsType[syscall.Errno](err); ok {
		return reason
	}
	return err
}

// again is what the settings have typed for the program that ran at, nil for nothing, and why that
// is where only its arguments, whatever the file says those were, are none that a line takes
func (s *server) again(at *placed) (argv []string, why string) {
	for _, a := range s.cfg.Restore.Programs[at.Program] {
		if a.File != "" && !usersOwn(filepath.Join(at.Dir, a.File)) {
			continue
		}
		if a.Fits(at.Args) {
			return a.Typed(at.Args), ""
		}
		why = ", with arguments that no line of restore.programs takes"
	}
	return nil, why
}

// usersOwn is whether a file is there that the user has, and no link of another's to it: a
// program run again may do what it says
func usersOwn(file string) bool {
	link, err := os.Lstat(file)
	if err != nil {
		return false
	}
	st, err := os.Stat(file)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	of := func(st fs.FileInfo) int { return int(st.Sys().(*syscall.Stat_t).Uid) }
	return of(link) == os.Getuid() && of(st) == os.Getuid()
}

// remake starts the shell of m, and puts its session in the server, or takes its pane out of the
// tree
func (s *server) remake(m *making) (*session, error) {
	st := m.core.State()
	prog, err := s.start(m.id, 0, m.argv, m.dir, int(st.Cols), int(st.Rows))
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.tree.close(m.id)
		return nil, err
	}
	ss := s.newSession(prog, m.core, nil)
	ss.runs(m.id, m.argv, m.dir)
	ss.rev, ss.fresh = s.tree.Rev, time.Now()
	s.sessions[m.id] = ss
	return ss, nil
}

// retype types a program's line to the new shell of a pane, once that reads one as its line editor
// does: ahead of that the line would show twice, or answer what the shell asks as it starts
func (s *server) retype(ss *session, m *making) {
	line, why, rest := quoted(m.again), "", time.Now()
	for end := rest.Add(againMost); why == ""; time.Sleep(againStep) {
		s.gate.enter()
		name, args := ss.prog.Reader()
		s.gate.leave()
		shell, quotes := readsLine(name, args)
		reads := shell && (quotes || line == strings.Join(m.again, " "))
		if !reads {
			rest = time.Now()
		}
		switch {
		case !ss.again.Load():
			why = "something else was typed first"
		case time.Since(rest) >= againRest && ss.again.CompareAndSwap(true, false):
			ss.queue([]byte(line + "\r"))
			return
		case time.Now().Before(end):
		case name == "":
			why = "its shell came to read no line"
		case shell:
			why = clean(name, wire.MaxName) + " reads a word in quotes in a way of its own"
		default:
			why = clean(name, wire.MaxName) + " is in front there, and no shell at its prompt"
		}
		select {
		case <-ss.done:
			return
		default:
		}
	}
	ss.again.Store(false)
	s.say(m.id, "%s ran in it, and is not run again: %s", clean(m.name, wire.MaxName), why)
}

// shellNames are the programs that a line is typed to, by the names the kernel has them under, and
// whether each reads words that are quoted as quoted does
var shellNames = map[string]bool{"ash": true, "bash": true, "dash": true, "fish": true, "ksh": true, "ksh93": true, "mksh": true, "sh": true, "zsh": true,
	"csh": false, "elvish": false, "nu": false, "tcsh": false}

// readsLine is whether the program that takes the terminal's keys, by its name and its arguments, is
// a shell at its prompt, and whether one that reads words in quotes as quoted writes them
func readsLine(name string, args []string) (shell, quotes bool) {
	quotes, shell = shellNames[name]
	return shell && prompts(args), quotes
}

// prompts is whether a shell run with args reads its commands from the terminal: from no script
// nor, by -c, from its arguments. An option of a value it does not know it takes for a script's.
func prompts(args []string) bool {
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case slices.Contains([]string{"--rcfile", "--init-file", "--init-command", "--emulate", "-C", "-o", "+o", "-O", "+O"}, arg):
			i++
		case !strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "+"), strings.HasPrefix(arg, "--command"),
			!strings.HasPrefix(arg, "--") && strings.Contains(arg, "c"):
			return false
		}
	}
	return true
}

// quoted is argv as any shell reads it: what may mean something to one is in single quotes, and
// these and a backslash, which fish reads there too, each behind a backslash outside of them
func quoted(argv []string) string {
	words := make([]string, 0, len(argv))
	for _, arg := range argv {
		if arg != "" && strings.Trim(arg, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_+:,./-") == "" {
			words = append(words, arg)
			continue
		}
		words = append(words, "'"+strings.NewReplacer(`'`, `'\''`, `\`, `'\\'`).Replace(arg)+"'")
	}
	return strings.Join(words, " ")
}
