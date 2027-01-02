//go:build linux || freebsd

// Package pty runs a program on a pseudo-terminal: it opens the pair, starts the
// program in a session of its own with the terminal as its controlling one and
// nothing else, led by the program or, on FreeBSD, by this binary run again, and
// hands the server the side it reads and writes through Go's poller, the
// program's size to set and its end to wait for.
package pty

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// PTY is a program on a pseudo-terminal, seen from the side its parent holds
type PTY struct {
	master  *os.File        // non-blocking, so a read waits in Go's poller and holds no thread
	conn    syscall.RawConn // master's: File.Fd would make it blocking
	pid     int
	foreign bool          // it is another process's child
	ended   chan struct{} // closed once the program has ended
	status  int
	left    int // what may still be read once the program ended
	job     job

	// A read's: take, which the poller calls, what it is to fill and what came of it; and whether
	// the reader waits, all that was read before done with, and was told that nothing comes any more
	take   func(fd uintptr) bool
	b      []byte
	n      int
	err    error
	waits  atomic.Bool
	atLast atomic.Bool
	input  atomic.Uint32 // one more than the Input that Input told last, 0 for none
}

// What a read or a write returns that Hold kept from waiting; and a read of nothing, to one that asked for
// Input and is about to wait, once that is another than it told last
var (
	ErrHeld  = errors.New("pty: the program is held")
	ErrInput = errors.New("pty: the terminal takes what is typed otherwise")
)

// Input is how a terminal hands its program what is typed, as that program has it do
type Input uint8

const (
	InputRaw    Input = iota // as it comes, which an editor, a game and an ssh read it by
	InputLine                // by the line, shown as it is typed
	InputHidden              // by the line, and not shown, as a password is read
)

// State is what a process takes over a program by that another ran: its terminal, a
// descriptor of the process that asks or -1 once closed, its process, or its status where
// it has ended, and whether it is no child of the process that takes it over
type State struct {
	Terminal, Pid, Status int
	Ended, Foreign        bool
}

// drainMax bounds what is read after a program's end: what its terminal still
// held is far less, and more is another program writing to the terminal it left
const drainMax = 1 << 20

// Start runs argv in dir on a pseudo-terminal of cols by rows, with vars in its environment, in the place of what this
// process has by their names
func Start(argv []string, dir string, cols, rows int, vars ...string) (*PTY, error) {
	if len(argv) == 0 {
		return nil, errors.New("pty: no program to run")
	}
	path, err := exec.LookPath(argv[0])
	if err != nil {
		return nil, err
	}
	master, slave, err := open()
	if err != nil {
		return nil, err
	}
	defer slave.Close()
	p := &PTY{master: master, ended: make(chan struct{}), left: drainMax}
	if p.conn, err = master.SyscallConn(); err == nil {
		err = p.Resize(cols, rows)
	}
	if err == nil {
		err = closeOthers()
	}
	if err != nil {
		master.Close()
		return nil, err
	}
	watch()
	if err = p.start(path, argv, &os.ProcAttr{Dir: dir, Env: env(os.Environ(), vars), Files: []*os.File{slave, slave, slave},
		Sys: &syscall.SysProcAttr{Setsid: true, Setctty: true}}); err != nil {
		master.Close()
		return nil, err
	}
	return p, nil
}

// run starts exe as the leader of p's session, reaped as p's program
func (p *PTY) run(exe string, args []string, attr *os.ProcAttr) error {
	// It may end before it is watched: its reaping waits on the lock
	reaper.Lock()
	defer reaper.Unlock()
	proc, err := os.StartProcess(exe, args, attr)
	if err != nil {
		return err
	}
	p.pid = proc.Pid
	proc.Release()
	reaper.ptys[p.pid] = p
	return nil
}

// Read reads what the program wrote: io.EOF once every holder of the terminal
// let it go, or the program ended and what it wrote is read
func (p *PTY) Read(b []byte) (int, error) {
	n, err := p.read(b)
	if err != nil { // nothing more is on its way to who reads
		p.waits.Store(true)
	}
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded) && !p.over():
		err = ErrHeld
	case errors.Is(err, os.ErrDeadlineExceeded):
		// The program ended and another holds the terminal: what is there is
		// read without waiting, up to drainMax
		var rerr error
		if err = p.control(func(fd uintptr) { n, rerr = unix.Read(int(fd), b[:min(len(b), p.left)]) }); err != nil {
			return 0, err
		}
		if p.left -= max(n, 0); n <= 0 || rerr != nil {
			n, err = 0, io.EOF
		}
	case errors.Is(err, unix.EIO): // Linux's end: every holder closed the terminal
		err = io.EOF
	}
	if err == io.EOF {
		p.atLast.Store(true)
	}
	return n, err
}

// read is a read of the terminal through the poller
func (p *PTY) read(b []byte) (int, error) {
	if p.conn == nil {
		return 0, os.ErrClosed
	}
	if p.take == nil {
		p.take = p.taken
	}
	p.b, p.n, p.err = b, 0, nil
	if err := p.conn.Read(p.take); err != nil {
		return 0, err
	}
	if p.n == 0 && p.err == nil {
		return 0, io.EOF
	}
	return max(p.n, 0), p.err
}

// taken reads what there is, and has the poller wait where that is nothing
func (p *PTY) taken(fd uintptr) bool {
	p.waits.Store(false) // ahead of the read, for Settled to miss none
	for p.err = unix.EINTR; p.err == unix.EINTR; {
		p.n, p.err = unix.Read(int(fd), p.b)
	}
	if p.err != unix.EAGAIN {
		return true
	}
	p.waits.Store(true)
	if p.turned(fd) {
		p.err = ErrInput
		return true
	}
	return false
}

// Input is how the terminal takes what is typed now, asked of the kernel, which tells of no change
func (p *PTY) Input() (is Input) {
	p.control(func(fd uintptr) { is = inputOf(fd) })
	p.input.Store(uint32(is) + 1)
	return is
}

// Turned is whether Input told one, and would tell another now
func (p *PTY) Turned() (is bool) {
	p.control(func(fd uintptr) { is = p.turned(fd) })
	return is
}

func (p *PTY) turned(fd uintptr) bool {
	was := p.input.Load()
	return was != 0 && uint32(inputOf(fd)) != was-1
}

func inputOf(fd uintptr) Input {
	switch t, err := unix.IoctlGetTermios(int(fd), getTermios); {
	case err != nil || t.Lflag&unix.ICANON == 0:
		return InputRaw
	case t.Lflag&unix.ECHO == 0:
		return InputHidden
	}
	return InputLine
}

// Settled is whether all that the program has written by now was read, and is done with: who reads
// has come for more, and there is none. FreeBSD polls a terminal whose program ended as readable for
// good, so there the reader's word is asked.
func (p *PTY) Settled() bool {
	if p.atLast.Load() {
		return true
	}
	unread := false
	waits := p.waits.Load()
	p.control(func(fd uintptr) { // a poll has the kernel hand on what it holds yet, as a read has
		of := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		n, _ := unix.Poll(of, 0)
		unread = n > 0 && of[0].Revents&unix.POLLIN != 0
	})
	return waits && !unread && p.waits.Load()
}

// Write sends the program b as typed, waiting in the poller while its input is full
func (p *PTY) Write(b []byte) (int, error) {
	n, err := p.master.Write(b)
	if errors.Is(err, os.ErrDeadlineExceeded) {
		err = ErrHeld
	}
	return n, err
}

// past is a deadline gone by: what would wait returns at once
var past = time.Unix(1, 0)

// Hold has every read and write that waits, or would, return ErrHeld until Release: what
// the program writes meanwhile stays in its terminal
func (p *PTY) Hold() { p.master.SetDeadline(past) }

func (p *PTY) Release() {
	if p.master.SetDeadline(time.Time{}); p.over() {
		p.master.SetReadDeadline(past) // as reap set it
	}
}

// over is whether the program has ended
func (p *PTY) over() bool {
	select {
	case <-p.ended:
		return true
	default:
		return false
	}
}

// control has f act on the terminal, unless that is closed
func (p *PTY) control(f func(fd uintptr)) error {
	if p.conn == nil {
		return os.ErrClosed
	}
	return p.conn.Control(f)
}

// State is p's, for Adopt in the process this one is about to be, or in another that holds
// the terminal too
func (p *PTY) State() State {
	st := State{Terminal: -1, Pid: p.pid, Foreign: p.foreign}
	p.control(func(fd uintptr) { st.Terminal = int(fd) })
	if p.over() {
		st.Ended, st.Status = true, p.status
	}
	return st
}

// Adopt is the program st tells of, run by this process before it was another binary, or
// by another process. One whose terminal is closed is waited for alone: nothing is read of
// it, and a write to it fails.
func Adopt(st State) (*PTY, error) {
	p := &PTY{pid: st.Pid, foreign: st.Foreign, status: st.Status, ended: make(chan struct{}), left: drainMax}
	if st.Terminal >= 0 {
		p.master = os.NewFile(uintptr(st.Terminal), "/dev/ptmx")
		err := p.master.SetDeadline(time.Time{}) // nothing but what a read may wait on takes one
		if err == nil {
			p.conn, err = p.master.SyscallConn()
		}
		if err != nil {
			return nil, err
		}
	}
	watch()
	if st.Ended {
		close(p.ended)
		p.master.SetReadDeadline(past)
		return p, nil
	}
	reaper.Lock()
	reaper.ptys[p.pid] = p
	if p.foreign && !reaper.polls {
		reaper.polls = true
		go poll()
	}
	reaper.Unlock()
	reap() // it may have ended while no one waited for it
	return p, nil
}

// Resize sets the terminal's size, which sends its foreground programs SIGWINCH
func (p *PTY) Resize(cols, rows int) error {
	ws := unix.Winsize{Col: uint16(min(max(cols, 1), 1<<16-1)), Row: uint16(min(max(rows, 1), 1<<16-1))}
	var err error
	if cerr := p.control(func(fd uintptr) { err = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &ws) }); cerr != nil {
		return cerr
	}
	return err
}

// Wait waits for the program's end and returns its status as a shell reports
// one: its exit code, or 128 and the signal that ended it
func (p *PTY) Wait() int {
	<-p.ended
	return p.status
}

func shellStatus(ws unix.WaitStatus) int {
	switch {
	case ws.Exited():
		return ws.ExitStatus()
	case ws.Signaled():
		return 128 + int(ws.Signal())
	}
	return -1
}

// reaper reaps the programs started, by pid, on each SIGCHLD: no thread waits
// for each, and no child of anyone else is taken
var reaper struct {
	sync.Mutex
	ptys    map[int]*PTY
	once    sync.Once
	drop    chan os.Signal
	ignored []os.Signal // those dropped that this process was started ignoring
	polls   bool        // poll runs
}

// The signals a program on a terminal takes at their default. An ignored one
// stays ignored across exec, where a caught one starts at its default: each is
// caught, and dropped, where this process ignores it, as nohup starts it with
// SIGHUP, and jobControl always, as Go cannot tell an inherited ignore of them.
var (
	defaulted  = [...]os.Signal{syscall.SIGHUP, syscall.SIGINT}
	jobControl = [...]os.Signal{syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU}
)

func watch() {
	reaper.once.Do(func() {
		reaper.ptys, reaper.drop = make(map[int]*PTY), make(chan os.Signal, 1)
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, syscall.SIGCHLD)
		go func() {
			for range ch {
				reap()
			}
		}()
	})
	signal.Notify(reaper.drop, jobControl[:]...)
	for _, sig := range defaulted {
		if signal.Ignored(sig) {
			signal.Notify(reaper.drop, sig)
			reaper.ignored = append(reaper.ignored, sig)
		}
	}
}

// Running is the processes started that have not ended, those whose terminal is closed
// among them, asked while Still holds
func Running() (pids []int) {
	for pid := range reaper.ptys {
		pids = append(pids, pid)
	}
	return pids
}

// Still has no program reaped until resume is called, for a process about to be another
// binary: whichever of the two goes on reaps those that end. A signal this process was
// started ignoring is ignored again, for the other to be started so.
func Still() (resume func()) {
	reaper.Lock()
	if len(reaper.ignored) > 0 { // Ignore takes none for all
		signal.Ignore(reaper.ignored...)
	}
	return func() {
		if len(reaper.ignored) > 0 {
			signal.Notify(reaper.drop, reaper.ignored...)
		}
		reaper.Unlock()
	}
}

// poll looks for the end of programs that are another's children, of which no signal
// tells, while there are any
func poll() {
	for polls := true; polls; {
		time.Sleep(100 * time.Millisecond)
		reap()
		reaper.Lock()
		polls = false
		for _, p := range reaper.ptys {
			polls = polls || p.foreign
		}
		reaper.polls = polls
		reaper.Unlock()
	}
}

func reap() {
	reaper.Lock()
	defer reaper.Unlock()
	for pid, p := range reaper.ptys {
		var ws unix.WaitStatus
		got, err := unix.Wait4(pid, &ws, unix.WNOHANG, nil)
		for errors.Is(err, unix.EINTR) {
			got, err = unix.Wait4(pid, &ws, unix.WNOHANG, nil)
		}
		if got != pid && err == nil || p.foreign && unix.Kill(pid, 0) != unix.ESRCH {
			continue
		}
		delete(reaper.ptys, pid)
		if p.status = shellStatus(ws); p.foreign {
			p.status = -1 // its parent's to know
		}
		close(p.ended)
		p.master.SetReadDeadline(past) // a read waiting on a terminal another holds returns
	}
}

// parentTerminal names what describes the terminal the server was started in,
// or the multiplexer or editor around it, which a program must not take for its
// own; a name ending in _ is a prefix
var parentTerminal = [...]string{"TERM", "COLORTERM", "TERM_", "TERMINFO", "TERMCAP", "COLUMNS", "LINES",
	"WINDOWID", "VTE_VERSION", "TMUX", "TMUX_PANE", "STY", "ZELLIJ", "ZELLIJ_", "NVIM", "VIM_TERMINAL",
	"INSIDE_EMACS", "KITTY_", "ALACRITTY_", "WEZTERM_", "GHOSTTY_", "KONSOLE_", "ITERM_", "LC_TERMINAL",
	"LC_TERMINAL_VERSION", "WT_SESSION", "WT_PROFILE_ID", "ALTERM_SESSION", "ALTERM_OVER"}

// env is environ without what named the parent's terminal, naming this one, and with vars in the place of its own: of two by
// one name a shell takes the last, and a program in Go or Python the first
func env(environ, vars []string) []string {
	out := make([]string, 0, len(environ)+len(vars)+2)
next:
	for _, kv := range environ {
		name, _, _ := strings.Cut(kv, "=")
		for _, n := range parentTerminal {
			if name == n || strings.HasSuffix(n, "_") && strings.HasPrefix(name, n) {
				continue next
			}
		}
		out = append(out, kv)
	}
	out = append(out, "TERM=xterm-256color", "COLORTERM=truecolor")
	for _, kv := range vars {
		name, _, _ := strings.Cut(kv, "=")
		out = slices.DeleteFunc(out, func(own string) bool { return strings.HasPrefix(own, name+"=") })
	}
	return append(out, vars...)
}
