package view

import (
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// legible has cells be in the sixteen colors of a text console, each of its own hue, and a text in one that is read on
// what lies under it: a console shows no bright background, and in VGA's text mode with 512 glyphs no bright text either. One of
// the sixteen is its program's own word, and a cell that draws and says nothing, as half a block, stays the picture it is.
func legible(cells []terminal.Cell) {
	const none, words = terminal.AttrFgDefault | terminal.AttrBgDefault, terminal.AttrFg256 | terminal.AttrBg256
	for i := range cells {
		c := &cells[i]
		if of := c.Attrs & (none | words); of == none || of == words && c.Fg.R|c.Bg.R < 16 || draws(c.Rune) {
			continue // as most are, which the last frame had
		}
		sixteen(c)
	}
}

// ink is a color of a cell with how that is read, by the bits of a text's, and the one of the sixteen that a terminal has
// where the cell names none
type ink struct {
	rgb  color.RGB
	read terminal.Attr
	own  uint8
}

const toGround = terminal.AttrBgColor / terminal.AttrFgColor // from a text's bits to a background's

func sixteen(c *terminal.Cell) {
	fg, bg := ink{c.Fg, c.Attrs & terminal.AttrFgColor, color.ANSIWhite}, ink{c.Bg, c.Attrs & terminal.AttrBgColor / toGround, color.ANSIBlack}
	text, ground := &fg, &bg
	if c.Attrs&terminal.AttrReverse != 0 {
		text, ground = ground, text
	}
	unseen := text.rgb == ground.rgb && text.read == ground.read && text.read&terminal.AttrFgDefault == 0 // which its program wants
	if !ground.isWord() {
		ground.is(ground.index() & 7)
	}
	switch {
	case unseen:
		text.is(ground.index())
	case !text.isWord() || text.read&terminal.AttrFgDefault != 0:
		text.is(color.Legible16(text.index(), ground.index()))
	}
	c.Fg, c.Bg = fg.rgb, bg.rgb
	c.Attrs = c.Attrs&^(terminal.AttrFgColor|terminal.AttrBgColor) | fg.read | bg.read*toGround
}

// isWord is whether its program named one of the sixteen, or none
func (i *ink) isWord() bool {
	return i.read&terminal.AttrFgDefault != 0 || i.read&terminal.AttrFg256 != 0 && i.rgb.R < 16
}

// index is it as one of the sixteen
func (i *ink) index() uint8 {
	switch {
	case i.read&terminal.AttrFgDefault != 0:
		return i.own
	case i.read&terminal.AttrFg256 != 0:
		return color.Xterm256To16(i.rgb.R)
	}
	return color.RGBTo16(i.rgb)
}

// is has it be that one
func (i *ink) is(index uint8) {
	if i.read&terminal.AttrFgDefault == 0 || index != i.own {
		i.rgb, i.read = color.RGB{R: index}, terminal.AttrFg256
	}
}

// draws is whether r fills a part of its cell, as the blocks and braille do
func draws(r rune) bool {
	return r >= 0x2580 && r <= 0x259f || r >= 0x2800 && r <= 0x28ff || r >= 0x1fb00 && r <= 0x1fbae
}
