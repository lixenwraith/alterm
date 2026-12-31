//go:build linux || freebsd

package client

import (
	"fmt"
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/toml"
	"golang.org/x/sys/unix"
)

// follows is whether a client here can become another binary
const follows = true

// reapWait bounds how long the processes this one started are waited for that end with it: the terminal's guard and the
// strip's commands
const reapWait = 200 * time.Millisecond

// reaps waits so long for each of this process's children to end, which the binary that it becomes knows nothing of: one
// that ended would stay as a zombie of its. A program of the user's goes on.
func reaps(most time.Duration) {
	for end := time.Now().Add(most); time.Now().Before(end); {
		switch pid, err := unix.Wait4(-1, nil, unix.WNOHANG, nil); {
		case err != nil && err != unix.EINTR: // there is none
			return
		case pid == 0:
			time.Sleep(time.Millisecond)
		}
	}
}

// Exec makes this process the binary at b's path, run with args and, behind -again, the descriptor of a file of memory with
// what the client was. It returns where that is not done.
func (b *Becomes) Exec(args ...string) error {
	reaps(reapWait)
	args = slices.Concat([]string{b.Path}, args)
	text, err := toml.Marshal(b.Again)
	if err == nil {
		var f *os.File
		if f, err = pty.Memory(); err == nil {
			defer f.Close()
			_, err = f.WriteAt(text, 0)
		}
		if err == nil {
			if _, err = unix.FcntlInt(f.Fd(), unix.F_SETFD, 0); err == nil {
				args = append(args, "-again", strconv.Itoa(int(f.Fd())))
			}
		}
	}
	return fmt.Errorf("becoming %s: %w", b.Path, syscall.Exec(b.Path, args, os.Environ())) // with less of what it was where that has no room
}
