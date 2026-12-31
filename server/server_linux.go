package server

import (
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
