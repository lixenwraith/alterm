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
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// PTY is a program on a pseudo-terminal, seen from the side its parent holds
type PTY struct {
	master *os.File        // non-blocking, so a read waits in Go's poller and holds no thread
	conn   syscall.RawConn // master's: File.Fd would make it blocking
	pid    int
	ended  chan struct{} // closed once the program has ended
	status int
	left   int // what may still be read once the program ended
}

// drainMax bounds what is read after a program's end: what its terminal still
// held is far less, and more is another program writing to the terminal it left
const drainMax = 1 << 20

// Start runs argv in dir on a pseudo-terminal of cols by rows
func Start(argv []string, dir string, cols, rows int) (*PTY, error) {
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
	if err = p.start(path, argv, &os.ProcAttr{Dir: dir, Env: env(os.Environ()), Files: []*os.File{slave, slave, slave},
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
	n, err := p.master.Read(b)
	switch {
	case errors.Is(err, os.ErrDeadlineExceeded):
		// The program ended and another holds the terminal: what is there is
		// read without waiting, up to drainMax
		var rerr error
		if err = p.conn.Control(func(fd uintptr) { n, rerr = unix.Read(int(fd), b[:min(len(b), p.left)]) }); err != nil {
			return 0, err
		}
		if n <= 0 || rerr != nil {
			return 0, io.EOF
		}
		p.left -= n
	case errors.Is(err, unix.EIO): // Linux's end: every holder closed the terminal
		err = io.EOF
	}
	return n, err
}

// Write sends the program b as typed, waiting in the poller while its input is full
func (p *PTY) Write(b []byte) (int, error) { return p.master.Write(b) }

// Resize sets the terminal's size, which sends its foreground programs SIGWINCH
func (p *PTY) Resize(cols, rows int) error {
	ws := unix.Winsize{Col: uint16(min(max(cols, 1), 1<<16-1)), Row: uint16(min(max(rows, 1), 1<<16-1))}
	var err error
	if cerr := p.conn.Control(func(fd uintptr) { err = unix.IoctlSetWinsize(int(fd), unix.TIOCSWINSZ, &ws) }); cerr != nil {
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
	ptys map[int]*PTY
	once sync.Once
	drop chan os.Signal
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
		}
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
		if got != pid && err == nil {
			continue
		}
		delete(reaper.ptys, pid)
		p.status = shellStatus(ws)
		close(p.ended)
		p.master.SetReadDeadline(time.Unix(1, 0)) // a read waiting on a terminal another holds returns
	}
}

// parentTerminal names what describes the terminal the server was started in,
// or the multiplexer or editor around it, which a program must not take for its
// own; a name ending in _ is a prefix
var parentTerminal = [...]string{"TERM", "COLORTERM", "TERM_", "TERMINFO", "TERMCAP", "COLUMNS", "LINES",
	"WINDOWID", "VTE_VERSION", "TMUX", "TMUX_PANE", "STY", "ZELLIJ", "ZELLIJ_", "NVIM", "VIM_TERMINAL",
	"INSIDE_EMACS", "KITTY_", "ALACRITTY_", "WEZTERM_", "GHOSTTY_", "KONSOLE_", "ITERM_", "LC_TERMINAL",
	"LC_TERMINAL_VERSION", "WT_SESSION", "WT_PROFILE_ID"}

// env is environ without what named the parent's terminal, naming this one
func env(environ []string) []string {
	out := make([]string, 0, len(environ)+2)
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
	return append(out, "TERM=xterm-256color", "COLORTERM=truecolor")
}
