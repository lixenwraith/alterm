//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui
// one, which links neither it nor purego; it opens 80 by 24 cells. No key is its
// own: it pastes, zooms and fills the screen as the client has it do alone.
func init() {
	openWindow = func(textSize int) (terminal.Terminal, error) {
		win, err := window.Open(window.Config{Title: "alterm", Font: atlas.HackFamily(), Cols: 80, Rows: 24,
			Cell: float64(textSize), NoPasteChords: true, NoFullscreenChords: true})
		if err != nil {
			return nil, err
		}
		return windowed{terminal.NewWithHost(win), win}, nil
	}
}

// windowed is the window's terminal and what the window alone has
type windowed struct {
	terminal.Terminal
	client.Desktop
}
