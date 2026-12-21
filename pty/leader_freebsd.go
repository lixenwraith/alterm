package pty

import (
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// FreeBSD revokes a terminal as its session's leader exits, which drops what
// the terminal holds unread: a program's last output. The program so runs under
// a leader, this binary run again with leaderEnv set, which init catches before
// main and ps lists as leaderName: it leaves once the program's output is read.
const (
	leaderEnv  = "ALTERM_PTY_LEADER"
	leaderName = "alterm-leader"
)

func init() {
	if os.Getenv(leaderEnv) == "1" {
		os.Exit(lead())
	}
}

// start runs the program under a leader, which reports on a pipe, as
// StartProcess does, whether the program started
func (p *PTY) start(path string, argv []string, attr *os.ProcAttr) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	attr.Files = append(attr.Files, w)
	attr.Env = append(attr.Env, leaderEnv+"=1")
	err = p.run(exe, append([]string{leaderName, path}, argv...), attr)
	w.Close()
	if err != nil {
		return err
	}
	if msg, _ := io.ReadAll(r); len(msg) > 0 {
		return errors.New(string(msg))
	}
	return nil
}

// Close hangs the terminal up, which sends its foreground job SIGHUP first: the
// program, unless a job of its own holds the foreground, takes it before it can
// see its terminal gone, where the hang-up of the close reaches the leader alone
func (p *PTY) Close() error {
	p.conn.Control(func(fd uintptr) { unix.IoctlSetInt(int(fd), unix.TIOCSIG, int(unix.SIGHUP)) })
	return p.master.Close()
}

// lead runs the program its arguments name on the terminal at 0, 1 and 2, and
// returns its status once what it wrote there is read
func lead() int {
	const report = 3
	unix.CloseOnExec(report)
	os.Unsetenv(leaderEnv)
	if len(os.Args) < 3 {
		unix.Write(report, []byte("pty: a leader with no program"))
		return 127
	}
	// A caught signal starts at its default in the program: the leader catches
	// the keys' signals, which reach its group and would end or stop it, and a
	// hang-up, which reaches it alone and is the program's
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	signal.Notify(make(chan os.Signal, 1), append(jobControl[:], syscall.SIGINT, syscall.SIGQUIT)...)
	proc, err := os.StartProcess(os.Args[1], os.Args[2:], &os.ProcAttr{Env: os.Environ(), Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}})
	if err != nil {
		unix.Write(report, []byte(err.Error()))
		return 127
	}
	unix.Close(report)
	go func() {
		for range hup {
			proc.Signal(syscall.SIGHUP)
		}
	}()
	st, err := proc.Wait()
	if err != nil {
		return -1
	}
	// A drain from the background signals its group and waits for the
	// foreground, unless SIGTTOU is ignored; it ends once the terminal holds
	// nothing unread, or the terminal is gone
	signal.Ignore(syscall.SIGTTOU)
	for {
		if _, _, errno := unix.Syscall(unix.SYS_IOCTL, 0, unix.TIOCDRAIN, 0); errno != unix.EINTR {
			break
		}
	}
	return shellStatus(unix.WaitStatus(st.Sys().(syscall.WaitStatus)))
}
