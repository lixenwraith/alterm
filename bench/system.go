//go:build linux || freebsd

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/config"
	"golang.org/x/sys/unix"
)

// row is a system a program's bytes reach the screen through: the program on
// the screen's terminal alone, alterm's server and a client nested there, or
// tmux's. start runs it on a run's screen with the run's program; the pids of
// its server and client are 0 where it has none.
type row struct {
	name  string
	start func(r *run) error
	stop  func(r *run)
	bench bool // its processes are this command's, which a profile can be taken of
}

var rows = [...]row{
	{"pty", startAlone, func(*run) {}, false},
	{"alterm", startAlterm, func(*run) {}, true},
	{"control", startAlterm, func(*run) {}, true}, // alterm again, the A/A control
	{"search", startSearch, func(*run) {}, true},  // and with a client that searches its session
	{"tmux", startTmux, stopTmux, false},
}

// The roles of a run's processes, and the core each is pinned to after the
// screen's own
const (
	roleProgram = iota
	roleServer
	roleClient
	roles
)

var roleNames = [roles]string{"program", "server", "client"}

// run is one row's system on a screen of its own, in a directory of its own
type run struct {
	dir        string
	cols, rows int
	cpus       []int // the screen's, then each role's; none where unpinned
	argv       []string
	scr        *screen
	pids       [roles]int
	searches   int // the pid of the client that searches, 0 for none
	bytes      int // what the program will write
}

func newRun(cfg *driver, argv ...string) (*run, error) {
	dir, err := os.MkdirTemp("", "ab") // short: a socket's path is 104 bytes at most
	if err != nil {
		return nil, err
	}
	if err := unix.Mkfifo(filepath.Join(dir, "gate"), 0o600); err != nil {
		return nil, err
	}
	return &run{dir: dir, cols: cfg.width, rows: cfg.height, cpus: cfg.cpus, argv: argv}, nil
}

// pin is argv run on role's core
func (r *run) pin(role int, argv ...string) []string {
	if len(r.cpus) == 0 {
		return argv
	}
	return append(append(append([]string(nil), pinner...), strconv.Itoa(r.cpus[1+role])), argv...)
}

// prog is the run's program, pinned
func (r *run) prog() []string { return r.pin(roleProgram, append([]string{self()}, r.argv...)...) }

func startAlone(r *run) (err error) {
	r.scr, err = newScreen(r.prog(), r.dir, r.cols, r.rows)
	return err
}

// startAlterm starts the server, which detaches, and the client nested on the
// screen, which starts a session of the program
func startAlterm(r *run) error {
	err := startServer(r, r.pin(roleServer, self(), "-server"))
	if err != nil {
		return err
	}
	r.scr, err = newScreen(r.pin(roleClient, append([]string{self(), "client"}, r.prog()...)...), r.dir, r.cols, r.rows)
	return err
}

func startServer(r *run, argv []string) error {
	os.Setenv("XDG_RUNTIME_DIR", r.dir)
	os.Setenv("XDG_STATE_HOME", r.dir)
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("the server: %v: %s", err, out)
	}
	return nil
}

// tmuxConf is tmux's settings for the run: alterm's history, and the RGB an
// outer terminal of a user's has, so tmux sends colors as alterm does
var tmuxConf = fmt.Sprintf("set -g history-limit %d\nset -as terminal-features 'xterm*:RGB'\n", config.Default().History)

func (r *run) tmux(args ...string) []string {
	return append([]string{"tmux", "-u", "-S", filepath.Join(r.dir, "tmux"), "-f", filepath.Join(r.dir, "tmux.conf")}, args...)
}

// startTmux starts tmux's server with the program in a session of the
// screen's size, then its client nested on the screen
func startTmux(r *run) error {
	if err := os.WriteFile(filepath.Join(r.dir, "tmux.conf"), []byte(tmuxConf), 0o600); err != nil {
		return err
	}
	argv := r.pin(roleServer, r.tmux(append([]string{"new-session", "-d", "-x", strconv.Itoa(r.cols), "-y", strconv.Itoa(r.rows)}, r.prog()...)...)...)
	if out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput(); err != nil {
		return fmt.Errorf("tmux: %v: %s", err, out)
	}
	var err error
	r.scr, err = newScreen(r.pin(roleClient, r.tmux("attach")...), r.dir, r.cols, r.rows)
	return err
}

func stopTmux(r *run) {
	argv := r.tmux("kill-server")
	exec.Command(argv[0], argv[1:]...).Run()
}

// settle waits until the program is up, each process has said who it is, and
// the screen has drawn what it starts with, then reads the pids
func (r *run) settle(row row) error {
	if !r.scr.quiet(300*time.Millisecond, func() bool { return r.announced(row) }) {
		return errors.New("the row never settled")
	}
	r.meet()
	_, r.bytes = r.announcement("program")
	if row.name == "tmux" {
		r.pids[roleServer] = r.tmuxPid("display", "-p", "#{pid}")
		r.pids[roleClient] = r.tmuxPid("list-clients", "-F", "#{client_pid}")
	}
	return nil
}

// meet reads the pid of each of the row's processes that announced itself
func (r *run) meet() {
	for role := range roles {
		r.pids[role], _ = r.announcement(roleNames[role])
	}
}

// announced is whether every process of the row that announces itself has
func (r *run) announced(row row) bool {
	for role := range roles {
		if role == roleProgram || row.bench {
			if pid, _ := r.announcement(roleNames[role]); pid == 0 {
				return false
			}
		}
	}
	return true
}

// announcement is the pid a process of role wrote, and its figure
func (r *run) announcement(role string) (pid, n int) {
	data, err := os.ReadFile(filepath.Join(r.dir, role+".pid"))
	if err == nil {
		fmt.Sscan(string(data), &pid, &n)
	}
	return pid, n
}

func (r *run) tmuxPid(args ...string) int {
	argv := r.tmux(args...)
	out, _ := exec.Command(argv[0], argv[1:]...).Output()
	pid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return pid
}

// open opens the gate the program waits at
func (r *run) open() error {
	for until := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		f, err := os.OpenFile(filepath.Join(r.dir, "gate"), os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			f.Write([]byte{1})
			return f.Close()
		}
		if !errors.Is(err, syscall.ENXIO) || time.Now().After(until) {
			return fmt.Errorf("the program never came to its gate: %w", err)
		}
	}
}

// signal sends each of the row's processes sig
func (r *run) signal(sig syscall.Signal) {
	for _, pid := range r.pids {
		if pid > 0 {
			syscall.Kill(pid, sig)
		}
	}
}

// usage is each process's
func (r *run) usage() (u [roles]usage) {
	for role, pid := range r.pids {
		if pid > 0 {
			u[role], _ = usageOf(pid)
		}
	}
	return u
}

// end lets the program end, which ends the row, and makes sure every process
// of it has ended, so none is left to take a core from the next
func (r *run) end(row row) {
	r.open()
	select {
	case <-r.scr.done:
	case <-time.After(5 * time.Second):
	}
	row.stop(r)
	r.scr.p.Close()
	for until := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		alive := false
		for _, pid := range append(r.pids[:], r.searches) {
			alive = alive || pid > 0 && syscall.Kill(pid, 0) == nil
		}
		if !alive {
			break
		}
		if time.Now().After(until) {
			r.signal(syscall.SIGKILL)
			break
		}
	}
	r.scr.p.Wait()
	os.RemoveAll(r.dir)
}

// usage is what a process has spent: CPU, the times its threads slept, a
// wakeup each, and its reads and their bytes where the system counts them
type usage struct {
	user, sys          time.Duration
	slept, reads, read uint64
}

func (u usage) cpu() time.Duration { return u.user + u.sys }

func (u usage) sub(v usage) usage {
	return usage{u.user - v.user, u.sys - v.sys, u.slept - v.slept, u.reads - v.reads, u.read - v.read}
}
