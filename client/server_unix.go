//go:build unix

package client

import (
	"fmt"
	"os"
	"syscall"
)

// detached starts the server leading a session of its own, with no controlling
// terminal: the terminal that started it closing ends nothing of it
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// kill ends a program that detached started, and what that started and has not left it
func kill(program *os.Process) { syscall.Kill(-program.Pid, syscall.SIGKILL) }

// owned is why the socket's directory is not to be used, nil for one that is the user's alone: that the server holds it to as
// well, which may be another user's
func owned(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || !info.IsDir() || int(st.Uid) != os.Getuid() || info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("the socket's directory %s %w", dir, errShared)
	}
	return nil
}
