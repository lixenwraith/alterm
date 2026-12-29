//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"math"
	"sync"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal/glyph"
)

// lineFace is a face of the window's font that draws what no character of a font is of view's lines: its bands
// that lie across, and its wedges with the line each is on: the line as the font has it, going on through its
// cell, and a wedge from that to a tip that is clear of the pane it points into
type lineFace struct {
	mu    sync.Mutex
	lines *glyph.Textures
}

// ruled are the runes of a line of each kind, by where the wedge on it points
var ruled = [view.Kinds][4]rune{
	view.Light:  {'─', '─', '│', '│'},
	view.Heavy:  {'━', '━', '┃', '┃'},
	view.Double: {'═', '═', '║', '║'},
	view.Block:  {'█', '█', '█', '█'},
	view.Half:   {'▀', '▄', '▌', '▐'},
	view.Band:   {0, 0, '█', '█'},
}

// line is the mask of a line's rune
func (f *lineFace) line(r rune, width, height int) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lines.Cover(r, 0, width, height)
}

// band draws a band that lies across at the side of the pane, as many pixels high as a cell is wide, on the line
// that goes on from it, if any does
func (f *lineFace) band(mask []byte, way view.Way, on view.Kind, width, height int) {
	from := 0
	if way == view.PointsDown {
		from = height - width
	}
	if clear(mask); on < view.Kinds {
		copy(mask, f.line(ruled[on][view.PointsLeft], width, height))
	}
	for i := range mask[from*width:][:width*width] {
		mask[from*width+i] = 255
	}
}

// Cover draws a band, or a wedge: on a block as cut out of it, and on a half, which is at the pane, from its far
// side, as on a band that is either
func (f *lineFace) Cover(mask []byte, runes []rune, width, height, _ int) bool {
	if way, on, ok := view.DrawnBand(runes[0]); ok && len(runes) == 1 {
		f.band(mask, way, on, width, height)
		return true
	}
	kind, way, ok := view.DrawnWedge(runes[0])
	if !ok || len(runes) != 1 {
		return false
	}
	var line []byte
	if kind == view.Band && way < view.PointsLeft {
		line, kind = make([]byte, len(mask)), view.Half
		f.band(line, way, view.Kinds, width, height)
	} else if line = f.line(ruled[kind][way], width, height); kind == view.Band {
		kind = view.Block
	}
	upright, across, w := way >= view.PointsLeft, height, float64(width)
	if upright {
		across = width
	}
	at := func(i int) int { // how far pixel i is across the line, toward the pane
		u := i / width
		if upright {
			u = i % width
		}
		if way == view.PointsUp || way == view.PointsLeft {
			u = across - 1 - u
		}
		return u
	}
	from, to := across, 0 // where the line lies
	for i, share := range line {
		if share > 127 {
			from, to = min(from, at(i)), max(to, at(i)+1)
		}
	}
	margin := max(1, math.Round(w/10))
	base, tip, half := float64(to), min(float64(across)-margin, float64(to)+w*.55), w/2
	switch kind {
	case view.Block:
		base, tip = math.Floor((float64(across)-w)/2)+margin, (float64(across)+w)/2-margin
	case view.Half:
		base, tip, half = max(margin, math.Floor(float64(from)-w/2)), float64(from)+1, w*.45
	}
	if upright { // broader, for its depth is little
		half = w * .7
	}
	const fine = 8 // samples of a pixel, across and along
	for i := range mask {
		in, u, v := 0, float64(at(i)), float64(i%width)-w/2
		if upright {
			v = float64(i/width) - float64(height)/2
		}
		for s := range fine * fine {
			deep, off := u+(float64(s%fine)+.5)/fine, math.Abs(v+(float64(s/fine)+.5)/fine)
			if deep >= base && deep <= tip && off*(tip-base) <= half*(tip-deep) {
				in++
			}
		}
		share := byte(in * 255 / (fine * fine))
		if kind == view.Block {
			mask[i] = line[i] - min(share, line[i])
		} else {
			mask[i] = max(share, line[i])
		}
	}
	return true
}
