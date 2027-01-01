//go:build linux || freebsd

package pty

import (
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// A look through the session's processes that took longer than lookLong is not had again
// for lookRest
const (
	lookLong = time.Millisecond
	lookRest = 5 * time.Second
)

// job is the terminal's foreground job as Foreground found it last: its process group, the
// process of that it tells of, and when the processes may be looked through again
type job struct {
	sync.Mutex
	group, pid int
	next       time.Time
}

// Group is the process group in the terminal's foreground, 0 where the kernel does not tell
func (p *PTY) Group() int {
	group, err := 0, error(nil)
	if cerr := p.control(func(fd uintptr) { group, err = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) }); cerr != nil || err != nil {
		return 0
	}
	return group
}

// Reader is the program, by its name and its arguments, that takes the terminal's keys as they are
// typed, as a shell's line editor does for as long as it waits for a line; "" while they come by the
// line, or while it does not sleep, as one that is yet to start another. It is the last begun of the
// foreground's process group that holds the terminal: a script, and a shell as it reads its own
// files, runs a program in its own group and leaves the terminal to that.
func (p *PTY) Reader() (name string, args []string) {
	raw := false
	p.control(func(fd uintptr) { raw = inputOf(fd) == InputRaw })
	if !raw {
		return "", nil
	}
	p.Foreground()
	j := &p.job
	j.Lock()
	defer j.Unlock()
	if group := p.Group(); group == 0 || group != j.group {
		return "", nil
	}
	pid := p.last(j.group, j.pid)
	if !sleeps(pid) {
		return "", nil
	}
	return program(pid)
}

// Foreground is the name of the program in the terminal's foreground, its directory, each
// "" where the kernel does not tell, and its process group. Of a pipeline that is its first program, and once that has
// ended the last of the others, which takes a look through the session's processes: while the
// last look forbids another nothing is told, and again is how long that is yet.
func (p *PTY) Foreground() (name, dir string, group int, again time.Duration) {
	j := &p.job
	j.Lock()
	defer j.Unlock()
	if group = p.Group(); group == 0 {
		return "", "", 0, 0
	}
	pid, arg := group, ""
	reads := func(of int) {
		if is, err := unix.Getpgid(of); err == nil && is == group && of != p.leader() {
			pid, arg = of, argument(of)
		}
	}
	if reads(group); arg == "" && j.pid != group { // found while the first had no arguments yet, or since that ended
		reads(j.pid)
	}
	if arg == "" {
		at := time.Now()
		if wait := j.next.Sub(at); wait > 0 {
			return "", "", group, wait
		}
		for _, m := range slices.Backward(p.members(group)) {
			if arg = argument(m); arg != "" {
				pid = m
				break
			}
		}
		if time.Since(at) > lookLong {
			j.next = at.Add(lookRest)
		}
	}
	j.group, j.pid = group, pid
	return named(arg), directory(pid), group, 0
}

// Above is the process group among of that group is, or else that of the nearest program above it in the session, going
// by who began which; 0 for none, and known is false where the kernel does not tell of one on the way
func (p *PTY) Above(group int, of []int) (found int, known bool) {
	if slices.Contains(of, group) {
		return group, true
	}
	from := []int{group}
	if _, err := unix.Getpgid(group); err != nil { // a pipeline whose first program ended: one of the others may be init's
		from = p.members(group)
	}
	known = len(from) > 0
	for _, pid := range from {
		for pid != p.pid && pid > 1 {
			pid = parent(pid)
			is, err := unix.Getpgid(pid)
			if known = known && pid > 0 && err == nil; pid > 0 && err == nil && slices.Contains(of, is) {
				return is, true
			}
		}
	}
	return 0, known
}

// Lives is whether process group group has a process yet
func (p *PTY) Lives(group int) bool { return unix.Kill(-group, 0) != unix.ESRCH }

// argumentsMost is how many bytes of a program's arguments are asked for: one with more is told none
const argumentsMost = 8 << 10

// Arguments are those of the program that Foreground told of last, where that is in the foreground
// yet, less the first, which is its name; none where the kernel does not tell them all
func (p *PTY) Arguments() (name string, args []string) {
	j := &p.job
	j.Lock()
	defer j.Unlock()
	if group := p.Group(); group == 0 || group != j.group {
		return "", nil
	}
	return program(j.pid)
}

// Begun is the directory that the program Foreground told of last was begun in: that of the process which began it, a
// shell's most often, as its own may be another by now, "" where the kernel does not tell
func (p *PTY) Begun() string {
	j := &p.job
	j.Lock()
	defer j.Unlock()
	if group := p.Group(); group == 0 || group != j.group || j.pid == p.pid {
		return ""
	}
	return directory(parent(j.pid))
}

// program is process pid's name and its arguments, none where the kernel does not tell them all
func program(pid int) (name string, args []string) {
	b := arguments(pid, make([]byte, argumentsMost))
	if len(b) == argumentsMost || len(b) == 0 || b[len(b)-1] != 0 {
		return "", nil
	}
	all := strings.Split(string(b[:len(b)-1]), "\x00")
	return named(all[0]), all[1:]
}

// argument is process pid's first, "" of one that has ended
func argument(pid int) string {
	var b [1024]byte
	return unix.ByteSliceToString(arguments(pid, b[:]))
}

// named is the name of a program by its first argument: the last part of its path, less the
// dash a login shell has before it and what a program writes of itself behind a colon
func named(arg string) string {
	arg, _, _ = strings.Cut(arg, ": ")
	return strings.TrimPrefix(arg[strings.LastIndexByte(arg, '/')+1:], "-")
}
