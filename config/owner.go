//go:build !windows

package config

import (
	"io/fs"
	"os"
	"syscall"
)

// trusted reports whether nobody but its user, or root, may have written a file
func trusted(info fs.FileInfo) bool {
	of, ok := info.Sys().(*syscall.Stat_t)
	return ok && (int(of.Uid) == os.Geteuid() || of.Uid == 0) && info.Mode().Perm()&0o002 == 0
}
