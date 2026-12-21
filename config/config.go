// Package config is alterm's settings, a default for every one, and the paths
// alterm finds by its roots: never by the directory it was started in.
package config

import (
	"fmt"
	"os"
	"path/filepath"
)

// Frontend is where a client draws
type Frontend uint8

const (
	FrontendAuto   Frontend = iota // nested from a terminal, the window from a desktop
	FrontendWindow                 // a window of its own
	FrontendNested                 // the terminal alterm was started from, as tmux draws
)

// Config is every setting
type Config struct {
	Frontend   Frontend
	Shell      string // the program a new session runs; empty for the user's shell
	History    int    // the lines of history a session keeps
	Cols, Rows int    // the grid a window opens with
}

// Default is alterm with no settings file
func Default() Config {
	return Config{History: 10000, Cols: 80, Rows: 24}
}

// Socket is the path of the server's socket: in a directory of alterm's under
// the user's runtime directory, or with none set, under the system's temporary
// one in a directory named for the user. The server makes the directory, the
// user's alone.
func Socket() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "alterm", "server.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("alterm-%d", os.Getuid()), "server.sock")
}
