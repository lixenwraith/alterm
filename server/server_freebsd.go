package server

import (
	"os"

	"golang.org/x/sys/unix"
)

// peer is the user of the process at the other end of the socket fd
func peer(fd int) (int, error) {
	cred, err := unix.GetsockoptXucred(fd, unix.SOL_LOCAL, unix.LOCAL_PEERCRED)
	if err != nil {
		return -1, err
	}
	return int(cred.Uid), nil
}

// memory is a file of memory alone, of no name: shm_open2(2)'s for SHM_ANON, which grows
// as it is written
func memory() (*os.File, error) {
	const shmOpen2, anonymous, grows = 571, 1, 2
	fd, _, errno := unix.Syscall6(shmOpen2, anonymous, unix.O_RDWR|unix.O_CLOEXEC, 0, grows, 0, 0)
	if errno != 0 {
		return nil, errno
	}
	return os.NewFile(fd, "memory"), nil
}

// expendable does nothing: the kernel ends the largest process where memory runs out, and
// takes no word of another
func expendable() (undo func()) { return func() {} }
