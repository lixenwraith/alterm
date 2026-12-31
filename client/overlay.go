package client

import (
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// overlaid is the theme of what stands over the panes as the settings have it, in a terminal of these colors: with 16 or
// none tui's own for that, and where the settings name no text tui's of the terminal's own colors, under what they name
func overlaid(set *config.Overlay, mode terminal.ColorMode) (th view.Theme) {
	named := mode == terminal.ColorMode256 || mode == terminal.ColorModeTrueColor
	switch {
	case mode == terminal.ColorModeNone:
		th.Theme = tui.MonoTheme
	case !named || set.Text == config.Plain:
		th.Theme = tui.Theme16
	}
	if named {
		for _, of := range [...]struct {
			role *tui.Style
			is   config.Style
		}{
			{&th.Text, set.Text}, {&th.Raised, set.Text}, {&th.Muted, set.Muted}, {&th.Accent, set.Accent}, {&th.Border, set.Border}, {&th.Key, set.Key},
			{&th.Selected, set.Selected}, {&th.Input, set.Input}, {&th.Thumb, set.Thumb}, {&th.Track, set.Track}, {&th.Shadow, set.Shadow},
		} {
			if of.is != config.Plain {
				*of.role = roleOf(of.is)
			}
		}
	}
	th.Theme, th.Shaded = th.Full(), set.Shadow != config.Plain
	if th.Key == (tui.Style{}) {
		th.Key = th.Warning
	}
	if th.Glyphs.Line = linesOf[set.Line]; set.Line == config.OverlayASCII {
		th.Glyphs = tui.GlyphsASCII
	}
	return th
}

// linesOf are tui's of the settings'
var linesOf = [...]tui.LineType{config.OverlayRounded: tui.LineRounded, config.OverlayLight: tui.LineSingle, config.OverlayHeavy: tui.LineHeavy, config.OverlayDouble: tui.LineDouble, config.OverlayASCII: tui.LineASCII}

// roleOf is a style of the settings' as tui has one: what that does not name it has as it is beneath, and black is told of it
func roleOf(s config.Style) tui.Style {
	is := tui.Style{Attr: s.Attrs & terminal.AttrStyle}
	if fg := s.Attrs & terminal.AttrFgColor; fg&terminal.AttrFgDefault == 0 {
		is.Fg, is.Attr = s.Fg, is.Attr|fg
		is = is.Inked()
	}
	if bg := s.Attrs & terminal.AttrBgColor; bg&terminal.AttrBgDefault == 0 {
		is.Bg, is.Attr = s.Bg, is.Attr|bg
		is = is.Opaque()
	}
	return is
}
