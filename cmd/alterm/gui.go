//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui
// one, which links neither it nor purego; it opens 80 by 24 cells
func init() {
	openWindow = func() (terminal.Terminal, error) {
		win, err := window.Open(window.Config{Title: "alterm", Font: atlas.Hack(), Cols: 80, Rows: 24})
		if err != nil {
			return nil, err
		}
		return terminal.NewWithHost(win), nil
	}
}
