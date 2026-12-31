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
	leaderEnv    = "ALTERM_PTY_LEADER"
	leaderName   = "alterm-leader"
	leaderReport = 3 // the descriptor it says on whether its program started
)

// leaderForm is what leaderEnv is set to, the form of a leader's start: its arguments
// and its report, which is leaderForm once its program started, and else why not. The
// binary's file may be another version's than its server, so a leader of another form
// refuses, and one that reports nothing is none: its end alone holds between versions.
const leaderForm = "2"

// another is why a server starts no session with a file that is no longer its own
const another = "alterm's file is another version now: `alterm update server` makes the server that one, its sessions kept"

// self is this binary's path, read as the process starts: once another file has taken
// its place the system has no name for it
var self, selfErr = os.Executable()

func init() {
	switch os.Getenv(leaderEnv) {
	case "":
	case leaderForm:
		os.Exit(lead())
	default:
		unix.Write(leaderReport, []byte(another))
		os.Exit(127)
	}
}

// start runs the program under a leader, which reports on a pipe, as
// StartProcess does, whether the program started
func (p *PTY) start(path string, argv []string, attr *os.ProcAttr) error {
	if selfErr != nil {
		return selfErr
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	attr.Files = append(attr.Files, w)
	attr.Env = append(attr.Env, leaderEnv+"="+leaderForm)
	err = p.run(self, append([]string{leaderName, path}, argv...), attr)
	w.Close()
	if err != nil {
		return err
	}
	switch said, _ := io.ReadAll(r); string(said) {
	case leaderForm:
		return nil
	case "":
		return errors.New(another)
	default:
		return errors.New(string(said))
	}
}

// Close hangs the terminal up, which sends its foreground job SIGHUP first: the
// program, unless a job of its own holds the foreground, takes it before it can
// see its terminal gone, where the hang-up of the close reaches the leader alone
func (p *PTY) Close() error {
	p.control(func(fd uintptr) { unix.IoctlSetInt(int(fd), unix.TIOCSIG, int(unix.SIGHUP)) })
	return p.master.Close()
}

// lead runs the program its arguments name on the terminal at 0, 1 and 2, and
// returns its status once what it wrote there is read
func lead() int {
	unix.CloseOnExec(leaderReport)
	os.Unsetenv(leaderEnv)
	if len(os.Args) < 3 {
		unix.Write(leaderReport, []byte("pty: a leader with no program"))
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
		unix.Write(leaderReport, []byte(err.Error()))
		return 127
	}
	unix.Write(leaderReport, []byte(leaderForm))
	unix.Close(leaderReport)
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
