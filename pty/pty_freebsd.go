package pty

import (
	"math"
	"os"
	"unsafe"

	"golang.org/x/sys/unix"
)

// closeRangeCloexec is close_range(2)'s flag to mark rather than close
const closeRangeCloexec = 1 << 2

// open opens a pair: the master by posix_openpt(2), a system call here with no
// /dev/ptmx, made non-blocking, and its slave by the name the master's device has
func open() (master, slave *os.File, err error) {
	r, _, errno := unix.Syscall(unix.SYS_POSIX_OPENPT, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0, 0)
	if errno != 0 {
		return nil, nil, errno
	}
	m := int(r)
	name, err := devName(m)
	if err == nil {
		err = unix.SetNonblock(m, true)
	}
	s := 0
	if err == nil {
		s, err = unix.Open("/dev/"+name, unix.O_RDWR|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	}
	if err == nil {
		err = fast(s)
	}
	if err != nil {
		unix.Close(m)
		if s > 0 {
			unix.Close(s)
		}
		return nil, nil, err
	}
	return os.NewFile(uintptr(m), "/dev/ptmx"), os.NewFile(uintptr(s), "/dev/"+name), nil
}

// fast gives the terminal Linux's speed, 38400 baud, for its 9600: its output
// queue holds what two seconds send at its speed, and a master reads it 4 KiB
// at a time where it read 1.4
func fast(fd int) error {
	t, err := unix.IoctlGetTermios(fd, unix.TIOCGETA)
	if err != nil {
		return err
	}
	t.Ispeed, t.Ospeed = 38400, 38400
	return unix.IoctlSetTermios(fd, unix.TIOCSETA, t)
}

// devName is the name under /dev of the device fd is open on, as fdevname(3)
// asks for it
func devName(fd int) (string, error) {
	var buf [64]byte
	arg := struct {
		n   int32
		buf unsafe.Pointer
	}{int32(len(buf)), unsafe.Pointer(&buf[0])}
	fiodgname := 0x80000000 | uintptr(unsafe.Sizeof(arg))<<16 | 'f'<<8 | 120
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), fiodgname, uintptr(unsafe.Pointer(&arg))); errno != 0 {
		return "", errno
	}
	return unix.ByteSliceToString(buf[:]), nil
}

// closeOthers marks every descriptor past the three a program is handed to close
// as it starts: Go opens its own so, and one the server inherited is not
func closeOthers() error {
	if _, _, errno := unix.Syscall(unix.SYS_CLOSE_RANGE, 3, math.MaxUint32, closeRangeCloexec); errno != 0 {
		return errno
	}
	return nil
}
