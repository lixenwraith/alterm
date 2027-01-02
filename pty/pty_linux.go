package pty

import (
	"bytes"
	"errors"
	"io/fs"
	"math"
	"os"
	"slices"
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
	name, err := devName(m)
	if err == nil {
		err = unix.IoctlSetPointerInt(m, unix.TIOCSPTLCK, 0)
	}
	s := 0
	if err == nil {
		s, err = unix.Open(name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	}
	if err == nil {
		err = letters(s)
	}
	if err != nil {
		unix.Close(m)
		if s > 0 {
			unix.Close(s)
		}
		return nil, nil, err
	}
	return os.NewFile(uintptr(m), "/dev/ptmx"), os.NewFile(uintptr(s), name), nil
}

// letters has the terminal, where a program leaves the line to it, erase a rune whole and not its
// last byte, as FreeBSD's does from the start
func letters(fd int) error {
	t, err := unix.IoctlGetTermios(fd, getTermios)
	if err != nil {
		return err
	}
	t.Iflag |= unix.IUTF8
	return unix.IoctlSetTermios(fd, unix.TCSETS, t)
}

// devName is the slave's of the master fd
func devName(fd int) (string, error) {
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	return "/dev/pts/" + strconv.FormatUint(uint64(n), 10), err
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
		look = append(look, children(look[0])...)
	}
	return pids
}

// children are the processes that pid began, the last of them last
func children(pid int) (pids []int) {
	tasks, _ := os.ReadDir(proc(pid) + "/task")
	for _, t := range tasks { // a process is the child of the thread that began it
		b, _ := os.ReadFile(proc(pid) + "/task/" + t.Name() + "/children")
		for child := range strings.FieldsSeq(string(b)) {
			if n, err := strconv.Atoi(child); err == nil {
				pids = append(pids, n)
			}
		}
	}
	return pids
}

// last is the process that pid, one of group's, began last in its group and that holds the
// terminal, and that one in turn; pid itself where it began none
func (p *PTY) last(group, pid int) int {
	tty := ""
	p.control(func(fd uintptr) { tty, _ = devName(int(fd)) })
	for {
		of := slices.DeleteFunc(children(pid), func(n int) bool {
			g, err := unix.Getpgid(n)
			return err != nil || g != group || !holds(n, tty)
		})
		if len(of) == 0 {
			return pid
		}
		pid = of[len(of)-1]
	}
}

// is is whether process pid is in a state, by the kernel's letter for that: it is behind its name, in parentheses
func is(pid int, state string) bool {
	b, _ := os.ReadFile(proc(pid) + "/stat")
	return bytes.HasPrefix(b[bytes.LastIndexByte(b, ')')+1:], []byte(" "+state+" "))
}

// sleeps is whether process pid waits for something
func sleeps(pid int) bool { return is(pid, "S") }

// parent is the process that began pid, 0 where the kernel does not tell: behind its state
func parent(pid int) int {
	b, _ := os.ReadFile(proc(pid) + "/stat")
	if f := bytes.Fields(b[bytes.LastIndexByte(b, ')')+1:]); len(f) > 1 {
		n, _ := strconv.Atoi(string(f[1]))
		return n
	}
	return 0
}

// holds is whether process pid may read the terminal tty: that is its standard input, or open beside
// its three, or the kernel does not tell, as of another user's. One that has ended holds nothing, though the kernel tells that
// to root alone until the program that began it asks how it ended, as a shell may not for as long as no key comes.
func holds(pid int, tty string) bool {
	fds, err := os.ReadDir(proc(pid) + "/fd")
	return errors.Is(err, fs.ErrPermission) && !is(pid, "Z") || slices.ContainsFunc(fds, func(f os.DirEntry) bool {
		of, _ := os.Readlink(proc(pid) + "/fd/" + f.Name())
		return (of == tty || of == "/dev/tty") && f.Name() != "1" && f.Name() != "2"
	})
}

// Memory is a file of memory alone, of no name and of no program's to run
func Memory() (*os.File, error) {
	fd, err := unix.MemfdCreate("alterm", unix.MFD_CLOEXEC|unix.MFD_NOEXEC_SEAL)
	if errors.Is(err, unix.EINVAL) { // a kernel before 6.3 seals none so
		fd, err = unix.MemfdCreate("alterm", unix.MFD_CLOEXEC)
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "memory"), nil
}
