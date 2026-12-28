//go:build (linux || freebsd || windows) && !alterm_nogui

package main

import (
	"math"
	"sync"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal/glyph"
)

// wedgeFace is a face of the window's font that draws view's wedges with the line each is on: the line as
// the font has it, going on through its cell, and a wedge from that to a tip that is clear of the pane it
// points into, as no character of a font is
type wedgeFace struct {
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
}

// Cover draws a wedge, on a block as cut out of it, and on a half, which is at the pane, from its far side
func (f *wedgeFace) Cover(mask []byte, runes []rune, width, height, _ int) bool {
	kind, way, ok := view.DrawnWedge(runes[0])
	if !ok || len(runes) != 1 {
		return false
	}
	f.mu.Lock()
	line := f.lines.Cover(ruled[kind][way], 0, width, height)
	f.mu.Unlock()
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
