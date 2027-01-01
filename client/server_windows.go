package client

import (
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

// detached starts the server with no console, in a process group of its own:
// the console that started it closing ends nothing of it
func detached() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}

// kill ends a program that detached started, and nothing that started
func kill(program *os.Process) { program.Kill() }

// owned is nil: the socket is in the user's own temporary directory
func owned(string) error { return nil }

// locked is nil: no server runs here yet
func locked(string, time.Duration) *os.File { return nil }
