package pty

import (
	"cmp"
	"math"
	"os"
	"slices"
	"unsafe"

	"golang.org/x/sys/unix"
)

// closeRangeCloexec is close_range(2)'s flag to mark rather than close
const closeRangeCloexec = 1 << 2

const getTermios = unix.TIOCGETA // which a master answers for its terminal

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

// leader is a process of alterm's own that leads the session, and is no program in it
func (p *PTY) leader() int { return p.pid }

// What the kernel is asked of processes, by sysctl(3)'s numbers under KERN_PROC, and where a
// kinfo_file has its path
const (
	procGroup     = 2  // KERN_PROC_PGRP, a kinfo_proc for each process of a group
	procArguments = 7  // KERN_PROC_ARGS
	procDirectory = 42 // KERN_PROC_CWD, a kinfo_file
	pathAt        = 368
)

// kernel is what sysctl(3) tells of id, as much as b holds, and whether that is all
func kernel(what, id int, b []byte) (_ []byte, all bool) {
	mib := [...]int32{unix.CTL_KERN, 14, int32(what), int32(id)} // KERN_PROC
	n := uintptr(len(b))
	_, _, errno := unix.Syscall6(unix.SYS___SYSCTL, uintptr(unsafe.Pointer(&mib[0])), uintptr(len(mib)),
		uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&n)), 0, 0)
	if errno != 0 && errno != unix.ENOMEM {
		return nil, true
	}
	return b[:n], errno == 0
}

// arguments are process pid's, a NUL behind each, as much as b holds, and none of one that has ended
func arguments(pid int, b []byte) []byte {
	args, _ := kernel(procArguments, pid, b)
	return args
}

// directory is process pid's, "" where it was removed or this process may not know it, as of
// a setuid program, or of any where security.bsd.unprivileged_proc_debug is 0
func directory(pid int) string {
	var b [pathAt + unix.PathMax]byte
	file, _ := kernel(procDirectory, pid, b[:])
	return unix.ByteSliceToString(file[min(pathAt, len(file)):])
}

// process is a kinfo_proc as far as when it started
type process struct {
	size, _     int32
	_           [8]uintptr
	pid, parent int32
	_           [44]int32 // its group to its user's groups
	_           [6]uintptr
	_           [6]int32
	_           int64
	start       unix.Timeval
}

// members are the processes of group that one of another group began, the last of them last,
// the session's leader being none
func (p *PTY) members(group int) (pids []int) {
	var b []byte
	for all, size := false, 64<<10; !all && size < 16<<20; size *= 2 {
		b, all = kernel(procGroup, group, make([]byte, size))
	}
	var found []*process
	of := map[int32]bool{}
	for len(b) >= int(unsafe.Sizeof(process{})) {
		k := (*process)(unsafe.Pointer(&b[0]))
		if int(k.size) < int(unsafe.Sizeof(*k)) || int(k.size) > len(b) {
			break
		}
		if b = b[k.size:]; int(k.pid) != p.pid {
			found, of[k.pid] = append(found, k), true
		}
	}
	slices.SortFunc(found, func(a, b *process) int { return cmp.Compare(a.start.Nano(), b.start.Nano()) })
	for _, k := range found {
		if !of[k.parent] {
			pids = append(pids, int(k.pid))
		}
	}
	return pids
}
