package pty

import (
	"math"
	"os"
	"strconv"

	"golang.org/x/sys/unix"
)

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
