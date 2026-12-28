package pty

import (
	"math"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

const getTermios = unix.TCGETS // which a master answers for its terminal

// open opens a pair: the master non-blocking, unlocked, and its slave by number
func open() (master, slave *os.File, err error) {
	m, err := unix.Open("/dev/ptmx", unix.O_RDWR|unix.O_NOCTTY|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, nil, err
	}
	n, err := unix.IoctlGetUint32(m, unix.TIOCGPTN)
	if err == nil {
		err = unix.IoctlSetPointerInt(m, unix.TIOCSPTLCK, 0)
	}
	name, s := "/dev/pts/"+strconv.FormatUint(uint64(n), 10), 0
	if err == nil {
		s, err = unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	}
	if err != nil {
		unix.Close(m)
		return nil, nil, err
	}
	return os.NewFile(uintptr(m), "/dev/ptmx"), os.NewFile(uintptr(s), name), nil
}

// closeOthers marks every descriptor past the three a program is handed to close
// as it starts: Go opens its own so, and one the server inherited is not
func closeOthers() error { return unix.CloseRange(3, math.MaxUint32, unix.CLOSE_RANGE_CLOEXEC) }

// start runs the program as its session's leader
func (p *PTY) start(path string, argv []string, attr *os.ProcAttr) error {
	return p.run(path, argv, attr)
}

// Close hangs the terminal up, which sends its program SIGHUP
func (p *PTY) Close() error { return p.master.Close() }

// leader is a process of alterm's own that leads the session: none here
func (p *PTY) leader() int { return 0 }

func proc(pid int) string { return "/proc/" + strconv.Itoa(pid) }

// arguments are process pid's, a NUL behind each, as much as b holds, and none of one that has ended
func arguments(pid int, b []byte) []byte {
	fd, err := unix.Open(proc(pid)+"/cmdline", unix.O_RDONLY|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil
	}
	defer unix.Close(fd)
	n, _ := unix.Read(fd, b)
	return b[:max(n, 0)]
}

// directory is process pid's, "" where the kernel tells it to none but root, as a setuid
// program's, and where it was removed or lies outside of what this process sees
func directory(pid int) string {
	var b [unix.PathMax]byte
	n, err := unix.Readlink(proc(pid)+"/cwd", b[:])
	if err != nil || n == 0 || b[0] != '/' {
		return ""
	}
	dir := string(b[:n])
	if strings.HasSuffix(dir, " (deleted)") {
		if _, err := os.Stat(dir); err != nil {
			return ""
		}
	}
	return dir
}

// members are the processes of group that one of another group began, the last of them last:
// looked for from the session's first process down, as a scan of all there are takes 30 us each
func (p *PTY) members(group int) (pids []int) {
	for look := []int{p.pid}; len(look) > 0; look = look[1:] {
		if of, err := unix.Getpgid(look[0]); err == nil && of == group {
			pids = append(pids, look[0])
			continue
		}
		tasks, _ := os.ReadDir(proc(look[0]) + "/task")
		for _, t := range tasks { // a process is the child of the thread that began it
			b, _ := os.ReadFile(proc(look[0]) + "/task/" + t.Name() + "/children")
			for pid := range strings.FieldsSeq(string(b)) {
				if n, err := strconv.Atoi(pid); err == nil {
					look = append(look, n)
				}
			}
		}
	}
	return pids
}
