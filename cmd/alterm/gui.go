//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/font"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/glyph"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui one, which
// links neither it nor purego; it opens 80 by 24 cells, or as large as its screen. No key
// is its own: it pastes, zooms and fills the screen as the client has it do alone.
func init() {
	openWindow = func(cfg config.Config) (terminal.Terminal, error) {
		hack := atlas.HackFamily()
		faces, lacks := fallback(cfg.FallbackFonts)
		if hack.Fallback = faces; cfg.Panes.DrawnWedge {
			hack.Fallback = append([]glyph.Face{&wedgeFace{lines: glyph.NewTextures(hack)}}, faces...)
		}
		win, err := window.Open(window.Config{Title: "alterm", Class: "alterm", Font: hack, Cols: 80, Rows: 24,
			Cell: float64(cfg.TextSize), Maximized: cfg.Maximized, Backdrop: cfg.Colors.Background,
			NoRefreshWait: !cfg.VSync, NoPasteChords: true, NoFullscreenChords: true, OddLines: true})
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
func fallback(fonts []string) (faces []glyph.Face, lacks error) {
	for _, spelled := range fonts {
		face, err := openFace(spelled)
		if err == nil {
			faces = append(faces, face)
		} else if lacks == nil {
			lacks = fmt.Errorf("fallback_fonts: %w: %s", err, filepath.Base(spelled))
		}
	}
	return faces, lacks
}

// openFace opens the face a setting spells; a pipe or a device is not read, as one may
// never end
func openFace(spelled string) (*font.Face, error) {
	path, face := faceAt(spelled)
	var file []byte
	info, err := os.Stat(path)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > fontMost) {
		err = errors.New("no font file")
	} else if err == nil {
		file, err = os.ReadFile(path)
	}
	switch pathed, ok := errors.AsType[*fs.PathError](err); {
	case ok: // the caller has the path
		return nil, pathed.Err
	case err != nil:
		return nil, err
	}
	return font.Open(file, face)
}

// faceAt is the file a setting spells and the number of the face in it: the whole of it
// and its first face where there is such a file, so that a path may hold a #, else what
// comes before its last # and the number after
func faceAt(spelled string) (path string, face int) {
	if _, err := os.Stat(spelled); err == nil {
		return spelled, 0
	}
	if file, after, ok := strings.CutLast(spelled, "#"); ok {
		if number, err := strconv.ParseUint(after, 10, 31); err == nil {
			return file, int(number)
		}
	}
	return spelled, 0
}

// windowed is the window's terminal and what the window alone has
type windowed struct {
	terminal.Terminal
	client.Desktop
}
