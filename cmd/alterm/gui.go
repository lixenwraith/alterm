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
	"github.com/lixenwraith/font/system"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/atlas"
	"github.com/lixenwraith/terminal/glyph"
	"github.com/lixenwraith/terminal/window"
)

// The window is in every Linux, FreeBSD and Windows build but an alterm_nogui one, which
// links neither it nor purego; it opens 80 by 24 cells, or as large as its screen. No key
// is its own: it pastes, zooms and fills the screen as the client has it do alone. One that starts again is as it was,
// but with the text of settings that have another size by now.
func init() {
	openWindow = func(cfg config.Config, again *client.Again) (terminal.Terminal, error) {
		hack, others, opened := atlas.HackFamily(), &fallback{}, make(chan error, 1)
		if hack.Fallback = nil; cfg.Panes.Drawn {
			hack.Fallback = []glyph.Face{&lineFace{lines: glyph.NewTextures(hack)}}
		}
		if cfg.SystemFonts || len(cfg.FallbackFonts) > 0 {
			hack.Fallback = append(hack.Fallback, others)
		}
		go func() { opened <- others.open(cfg) }() // beside the window, which takes longer
		as := window.Config{Title: "alterm", Class: "alterm", Font: hack, Cols: 80, Rows: 24,
			Cell: float64(cfg.TextSize), Maximized: cfg.Maximized, Backdrop: cfg.Colors.Background,
			NoRefreshWait: !cfg.VSync, NoPasteChords: true, NoFullscreenChords: true, OddLines: true}
		if again != nil && again.Cols > 0 && again.Rows > 0 {
			as.Cols, as.Rows, as.Fullscreen = again.Cols, again.Rows, again.Fullscreen
			if again.TextSize == cfg.TextSize && again.Cell > 0 {
				as.Cell = again.Cell
			}
		}
		win, err := window.Open(as)
		lacks := <-opened
		if err != nil {
			return nil, err
		}
		others.window = win
		return windowed{terminal.NewWithHost(win), win}, lacks
	}
}

// fallback is the fonts for what the window's lacks, open ahead of its first frame: those the
// settings name, in their order, and then the system's, looked for as a rune first needs one
type fallback struct {
	*system.Later
	window *window.Window
}

// open says of the first font named that does not open why it did not, ahead of its name:
// the strip cuts an end
func (f *fallback) open(cfg config.Config) (lacks error) {
	var faces []*system.Face
	fonts, named := system.System(), system.Under()
	if cfg.SystemFonts {
		named = fonts
	}
	for _, spelled := range cfg.FallbackFonts {
		face, err := openFace(fonts, spelled)
		if err == nil {
			faces = append(faces, face)
		} else if lacks == nil {
			lacks = fmt.Errorf("fonts.fallback: %w: %s", err, filepath.Base(spelled))
		}
	}
	f.Later = named.Later(func() { f.window.AskAgain() }, faces...)
	return lacks
}

// openFace opens the face a setting spells: a file's by its whole path, or one of fonts by its
// family's name
func openFace(fonts *system.Fonts, spelled string) (*system.Face, error) {
	if !filepath.IsAbs(spelled) {
		return fonts.Named(spelled)
	}
	face, err := system.OpenFile(faceAt(spelled))
	if pathed, ok := errors.AsType[*fs.PathError](err); ok { // the caller has the path
		return nil, pathed.Err
	}
	return face, err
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
