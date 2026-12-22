//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/glyph"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui
// one, which links neither it nor purego; it opens 80 by 24 cells of the height
// the settings name and leaves its paste chords to them
func init() {
	openWindow = func(cfg config.Config) (terminal.Terminal, error) {
		win, err := window.Open(window.Config{Title: "alterm", Font: atlas.HackFamily(), Cols: 80, Rows: 24, Cell: float64(cfg.Cell),
			Zoom: glyph.Zoom{Least: config.LeastCell, Most: config.MostCell, Step: config.CellStep}, NoPasteChords: true})
		if err != nil {
			return nil, err
		}
		return windowed{terminal.NewWithHost(win), win}, nil
	}
}

// windowed is the window's terminal and what the window alone has, a paste from
// a selection
type windowed struct {
	terminal.Terminal
	client.Desktop
}
