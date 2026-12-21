// Package server owns the sessions: each a program on a pseudo-terminal and the
// core that reads it. Clients reach it over a socket in the user's runtime
// directory, the user's alone, and speak package wire; it sends each client the
// rows that changed, one update in flight, and sends a session's program the
// input it is handed as the modes that program set ask. doc/todo.md has what is owed.
package server

import (
	"errors"

	"github.com/lixenwraith/alterm/config"
)

// Run is the server from its socket's making to its last session's end. It is
// not built yet.
func Run(cfg config.Config) error {
	return errors.New("the server is not built yet")
}
