//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"github.com/lixenwraith/alterm/client"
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
		return windowed{terminal.NewWithHost(win), win}, nil
	}
}

// windowed is the window's terminal and what the window has beside it, the
// client's Desktop: the system's selections and its title
type windowed struct {
	terminal.Terminal
	win *window.Window
}

// boards are the window's selections as the client names them
var boards = [...]window.Selection{client.Clipboard: window.Clipboard, client.Primary: window.Primary}

func (w windowed) Copy(b client.Board, text string) { w.win.Copy(boards[b], text) }
func (w windowed) Paste(b client.Board)             { w.win.Paste(boards[b]) }
func (w windowed) SetTitle(title string)            { w.win.SetTitle(title) }
