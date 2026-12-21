//go:build unix

package client

import "syscall"

// detached starts the server leading a session of its own, with no controlling
// terminal: the terminal that started it closing ends nothing of it
func detached() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setsid: true} }
