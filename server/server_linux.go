package server

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

// peer is the user of the process at the other end of the socket fd
func peer(fd int) (int, error) {
	cred, err := unix.GetsockoptUcred(fd, unix.SOL_SOCKET, unix.SO_PEERCRED)
	if err != nil {
		return -1, err
	}
	return int(cred.Uid), nil
}

// memory is a file of memory alone, of no name and of no program's to run
func memory() (*os.File, error) {
	fd, err := unix.MemfdCreate("alterm", unix.MFD_CLOEXEC|unix.MFD_NOEXEC_SEAL)
	if errors.Is(err, unix.EINVAL) { // a kernel before 6.3 seals none so
		fd, err = unix.MemfdCreate("alterm", unix.MFD_CLOEXEC)
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), "memory"), nil
}

// expendable has the kernel end this process ahead of any other where memory runs out,
// until undo is called
func expendable() (undo func()) {
	const score = "/proc/self/oom_score_adj"
	was, err := os.ReadFile(score)
	if err == nil {
		err = os.WriteFile(score, []byte("1000"), 0)
	}
	return func() {
		if err == nil {
			os.WriteFile(score, was, 0)
		}
	}
}
