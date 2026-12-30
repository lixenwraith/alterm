//go:build !unix

package lua

import "os/exec"

// command is nil where no shell bounds what a Lua takes
func command(string, int64) *exec.Cmd { return nil }
