//go:build unix

package lua

import (
	"fmt"
	"os/exec"
	"syscall"
)

// command is the Lua at path run by a shell that bounds its memory, for which Go has no word on every system, in a
// session of its own
func command(path string, bytes int64) *exec.Cmd {
	cmd := exec.Command("/bin/sh", "-c", fmt.Sprintf(`ulimit -v %d; ulimit -c 0; exec "$@"`, bytes>>10), "sh", path, "-E", "-e", boot)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return cmd
}
