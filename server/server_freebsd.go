package server

import "golang.org/x/sys/unix"

// peer is the user of the process at the other end of the socket fd
func peer(fd int) (int, error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return -1, err
	}
	return int(cred.Uid), nil
}

// expendable does nothing: the kernel ends the largest process where memory runs out, and
// takes no word of another
func expendable() (undo func()) { return func() {} }
