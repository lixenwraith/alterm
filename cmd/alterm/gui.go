//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui
// one, which links neither it nor purego
func init() {
	openWindow = func(cfg config.Config) (terminal.Terminal, error) {
		win, err := window.Open(window.Config{Title: "alterm", Font: atlas.Hack(), Cols: cfg.Cols, Rows: cfg.Rows})
		if err != nil {
			return nil, err
		}
		return terminal.NewWithHost(win), nil
	}
}
