//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/font"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/glyph"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui
// one, which links neither it nor purego; it opens 80 by 24 cells. No key is its
// own: it pastes, zooms and fills the screen as the client has it do alone.
func init() {
	openWindow = func(cfg config.Config) (terminal.Terminal, error) {
		hack := atlas.HackFamily()
		faces, lacks := fallback(cfg.FallbackFonts)
		hack.Fallback = faces
		win, err := window.Open(window.Config{Title: "alterm", Font: hack, Cols: 80, Rows: 24,
			Cell: float64(cfg.TextSize), NoPasteChords: true, NoFullscreenChords: true})
		if err != nil {
			return nil, err
		}
		return windowed{terminal.NewWithHost(win), win}, lacks
	}
}

// fontMost is the most bytes a font file may have, each read before the window opens: no
// collection comes near it
const fontMost = 1 << 30

// fallback opens the faces the settings name, in their order, and says of the first that
// does not open why it did not, ahead of its name: the strip cuts an end
func fallback(fonts []config.Font) (faces []glyph.Face, lacks error) {
	for _, f := range fonts {
		face, err := openFace(f)
		if err == nil {
			faces = append(faces, face)
		} else if lacks == nil {
			lacks = fmt.Errorf("fallback_fonts: %w: %s", err, filepath.Base(f.File))
		}
	}
	return faces, lacks
}

// openFace opens a face from its file; a pipe or a device is not read, as one may never end
func openFace(f config.Font) (*font.Face, error) {
	var file []byte
	info, err := os.Stat(f.File)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > fontMost) {
		err = errors.New("no font file")
	} else if err == nil {
		file, err = os.ReadFile(f.File)
	}
	switch pathed, ok := errors.AsType[*fs.PathError](err); {
	case ok: // the caller has the path
		return nil, pathed.Err
	case err != nil:
		return nil, err
	}
	return font.Open(file, f.Face)
}

// windowed is the window's terminal and what the window alone has
type windowed struct {
	terminal.Terminal
	client.Desktop
}
