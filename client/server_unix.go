//go:build unix

package client

import (
	"os"
	"syscall"
)

// detached starts the server leading a session of its own, with no controlling
// terminal: the terminal that started it closing ends nothing of it
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }

// kill ends a program that detached started, and what that started and has not left it
func kill(program *os.Process) { syscall.Kill(-program.Pid, syscall.SIGKILL) }
