// Package client is a connection to the server and the copy it keeps of each
// session's screen, drawn through package view on the terminal.Terminal a front
// end opened: the terminal alterm was started from, or a window.
package client

import (
	"errors"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
)

// Run is a client from start to end: it reaches the server, starting one where
// none runs, opens the front end's screen and shows the sessions on it until its
// user leaves. It is not built yet, and opens nothing.
func Run(open func() (terminal.Terminal, error), cfg config.Config) error {
	return errors.New("the client is not built yet")
}
