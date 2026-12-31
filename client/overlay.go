package client

import (
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// overlaid is the theme of what stands over the panes as the settings have it, in a terminal of these colors: with 16 or
// none tui's own for that, and where the settings name no text tui's of the terminal's own colors, under what they name.
// What is to be told apart has the colors that the strip has for it. A text console's font has not every line and mark.
func overlaid(cfg *config.Config, mode terminal.ColorMode, console bool) (th view.Theme) {
	set := &cfg.Overlay
	named := mode == terminal.ColorMode256 || mode == terminal.ColorModeTrueColor
	switch {
	case mode == terminal.ColorModeNone:
		th.Theme = tui.MonoTheme
	case !named: // the text told from what is muted, which is in the terminal's own color
		th.Theme = tui.Theme16
		th.Text = tui.ANSI(color.ANSIBrightWhite, terminal.AttrBgDefault)
		th.Raised = th.Text
	case set.Text == config.Plain: // where a dark gray is read, as it may not be in 16 colors, and tells the same
		th.Theme = tui.Theme16
		th.Muted, th.Track = tui.ANSI(color.ANSIBrightBlack, 0), tui.ANSI(color.ANSIBrightBlack, 0)
	}
	type part struct {
		role *tui.Style
		is   config.Style
	}
	names := func(parts ...part) {
		for _, of := range parts {
			if named && of.is != config.Plain {
				*of.role = roleOf(of.is)
			}
		}
	}
	names(part{&th.Text, set.Text}, part{&th.Raised, set.Text}, part{&th.Muted, set.Muted}, part{&th.Accent, set.Accent}, part{&th.Border, set.Border}, part{&th.Key, set.Key},
		part{&th.Selected, set.Selected}, part{&th.Input, set.Input}, part{&th.Thumb, set.Thumb}, part{&th.Track, set.Track}, part{&th.Shadow, set.Shadow})
	if th.Key == (tui.Style{}) {
		th.Key = th.Full().Warning
	}
	names(part{&th.Warning, inkOf(cfg.Strip.Unseen)}, part{&th.Error, inkOf(cfg.Strip.Failed.Style)}, part{&th.Success, inkOf(cfg.Strip.Ended.Style)})
	th.Theme, th.Shaded = th.Full(), set.Shadow != config.Plain
	switch th.Glyphs.Line = linesOf[set.Line]; {
	case set.Line == config.OverlayASCII:
		th.Glyphs = tui.GlyphsASCII
	case console:
		if th.Glyphs = tui.GlyphsCP437; set.Line == config.OverlayDouble {
			th.Glyphs.Line = tui.LineDouble
		}
	}
	if th.Glyphs.Pointer = th.Glyphs.Focus; set.Line == config.OverlayASCII { // a bar, as an arrow is of what opens and folds
		th.Glyphs.Pointer = '*'
	}
	return th
}

// inkOf is the color of a style's text alone
func inkOf(s config.Style) config.Style {
	return config.Style{Fg: s.Fg, Attrs: s.Attrs&(terminal.AttrFgColor|terminal.AttrBold) | terminal.AttrBgDefault}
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
