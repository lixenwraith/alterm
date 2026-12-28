//go:build !linux && !freebsd

package server

import (
	"errors"

	"github.com/lixenwraith/alterm/config"
)

// Report is what a server that runs has to tell, of which there is none here yet
func Report() string { return "" }

// Run is the server, which runs on Linux and FreeBSD alone for now
func Run(config.Config, ...string) error {
	return errors.New("the server runs on Linux and FreeBSD, not here yet")
}
