package client

import (
	"testing"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/terminal/tui"
)

// What stands over the panes is in the settings' styles where the terminal has the colors for them, black among them, in
// tui's of the terminal's own where they name none, and with a text alone in its two; and in fewer colors in tui's for that,
// of sixteen without the dark gray that a text console may show as black, and which is what is muted where there are more
func TestAnOverlayIsInTheSettingsStyles(t *testing.T) {
	const text = "[overlay]\nborder = { kind = \"heavy\", style = \"#0000ff\" }\n"
	whole := set(t, text+"text = \"#ffffff on #000000\"\nkey = \"bold #ffff00\"\nselected = \"on #202020\"\nshadow = \"#404040\"\n")
	bare, two := set(t, text), set(t, "[overlay]\nborder = { kind = \"ascii\" }\ntext = \"#ffffff on #000000\"\n[strip]\nunseen = { style = \"bold #ff0000 on #0000ff\" }\n")
	white, blue, grey := color.RGB{R: 0xff, G: 0xff, B: 0xff}, color.RGB{B: 0xff}, color.RGB{R: 0x20, G: 0x20, B: 0x20}
	for _, mode := range []terminal.ColorMode{terminal.ColorMode256, terminal.ColorModeTrueColor} {
		th := overlaid(&whole, mode, false)
		if th.Raised != (tui.Style{Fg: white}.Inked().Opaque()) || th.Border.Fg != blue || th.Selected.Bg != grey || !th.Shaded || th.Key != (tui.Style{Fg: color.RGB{R: 0xff, G: 0xff}, Attr: terminal.AttrBold}.Inked()) || th.Glyphs.Line != tui.LineHeavy {
			t.Errorf("colors %d: the theme is %+v", mode, th)
		}
		if th := overlaid(&bare, mode, false); th.Border.Fg != blue || th.Text != tui.Theme16.Text || th.Muted != tui.ANSI(color.ANSIBrightBlack, 0) || th.Track != th.Muted || th.Selected != tui.Theme16.Selected || th.Key != tui.Theme16.Warning || th.Shaded {
			t.Errorf("colors %d: with a border alone it is %+v", mode, th)
		}
		if th := overlaid(&two, mode, false); th.Selected.Attr&terminal.AttrReverse == 0 || th.Border.Fg != white || th.Accent.Fg != white || th.Glyphs.Cut != tui.GlyphsASCII.Cut || th.Glyphs.Line != tui.LineASCII || th.Glyphs.Pointer != '*' ||
			th.Warning != (tui.Style{Fg: color.RGB{R: 0xff}, Attr: terminal.AttrBold}.Inked()) || th.Key == th.Warning {
			t.Errorf("colors %d: with a text alone it is %+v", mode, th)
		}
	}
	for mode, want := range map[terminal.ColorMode]tui.Theme{terminal.ColorMode16: tui.Theme16, terminal.ColorModeNone: tui.MonoTheme} {
		if want.Glyphs.Line, want.Glyphs.Pointer = tui.LineHeavy, want.Glyphs.Focus; mode == terminal.ColorMode16 {
			white := tui.ANSI(color.ANSIBrightWhite, terminal.AttrBgDefault)
			want.Text, want.Raised = white, white
		}
		if th := overlaid(&whole, mode, false); th != (view.Theme{Theme: want.Full(), Key: want.Warning, Shaded: true}) {
			t.Errorf("colors %d: the theme is %+v, want tui's", mode, th)
		}
		if th := overlaid(&whole, mode, true); th.Glyphs.Line != tui.LineSingle || th.Glyphs.Cut != tui.GlyphsCP437.Cut || th.Glyphs.Pointer != tui.GlyphsCP437.Focus {
			t.Errorf("colors %d, on a console: the marks are %+v", mode, th.Glyphs)
		}
	}
}
