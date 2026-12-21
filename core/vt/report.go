package vt

import (
	"bytes"
	"encoding/base64"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// replyMax bounds the answers waiting to be handed over: past it a core
// answers nothing more until they are
const replyMax = 2 << 20

// reply ends the answer begun at at with s, and drops it whole where it would
// take the answers waiting past replyMax
func (v *VT) reply(at int, s string) {
	if v.replies = append(v.replies, s...); len(v.replies) > replyMax {
		v.replies = v.replies[:at]
	}
}

// clipping is whether the OSC being read is OSC 52, which is kept to clipMax
func (v *VT) clipping() bool { return len(v.osc) >= 3 && string(v.osc[:3]) == "52;" }

// cut splits b at its first semicolon, and says whether it has one
func cut(b []byte) (before, after []byte, found bool) { return bytes.Cut(b, []byte{';'}) }

// oscEnd acts on an OSC string, answering in st as the string ended: 0 and 2
// set the title, 4, 10 and 11 set or ask for colors, 104, 110 and 111 reset
// them, 8 opens or closes a link and 52 sets a selection
func (v *VT) oscEnd(st string) {
	t := v.osc
	n, i := 0, 0
	for ; i < len(t) && t[i]-'0' <= 9 && n < 1000; i++ {
		n = n*10 + int(t[i]-'0')
	}
	if i == 0 || i < len(t) && t[i] != ';' {
		return
	}
	arg, args := t[min(i+1, len(t)):], i < len(t)
	switch n {
	case 0, 2:
		if args {
			v.title = append(v.title[:0], arg...)
			v.titles++
		}
	case 4:
		v.recolor(arg, st)
	case 10, 11:
		for k := n; args && k <= 11; k++ {
			var spec []byte
			spec, arg, args = cut(arg)
			v.setColor(k, k-10+256, spec, st)
		}
	case 104:
		if len(arg) == 0 {
			v.unset(v.colors[:256])
		}
		for args {
			var c []byte
			c, arg, args = cut(arg)
			if p, ok := index(c); ok {
				v.unset(v.colors[p : p+1])
			}
		}
	case 110, 111:
		v.unset(v.colors[n-110+256 : n-110+257])
	case 8:
		if params, uri, ok := cut(arg); ok {
			v.ink.Link = 0
			if len(uri) > 0 && len(uri) <= uriMax && !v.long {
				v.ink.Link = v.link(linkID(params), uri)
			}
			v.mix()
		}
	case 52:
		if sels, data, ok := cut(arg); ok && !v.long && string(data) != "?" {
			v.setSelections(sels, data)
		}
	}
	if cap(v.osc) > 64<<10 {
		v.osc = nil // what OSC 52 grew it to
	}
}

// linkID is the id an OSC 8's parameters, key=value pairs between colons, name,
// none where it is past idMax
func linkID(params []byte) []byte {
	for len(params) > 0 {
		var kv []byte
		kv, params, _ = bytes.Cut(params, []byte{':'})
		if id, ok := bytes.CutPrefix(kv, []byte("id=")); ok && len(id) <= idMax {
			return id
		}
	}
	return nil
}

// recolor sets or asks for the palette's colors OSC 4 names, by index and color
func (v *VT) recolor(arg []byte, st string) {
	for len(arg) > 0 {
		var c, spec []byte
		c, arg, _ = cut(arg)
		spec, arg, _ = cut(arg)
		if p, ok := index(c); ok {
			v.setColor(4, p, spec, st)
		}
	}
}

// setColor sets color i, as Palette numbers it, to spec, or answers as OSC osc
// where spec is a question
func (v *VT) setColor(osc, i int, spec []byte, st string) {
	if string(spec) != "?" {
		if c, ok := parseColor(spec); ok {
			v.colors[i] = 1<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
			v.colorsN++
		}
		return
	}
	c := own(i)
	if w := v.colors[i]; w != 0 {
		c = color.RGB{R: uint8(w >> 16), G: uint8(w >> 8), B: uint8(w)}
	}
	at := len(v.replies)
	v.replies = strconv.AppendInt(append(v.replies, "\x1b]"...), int64(osc), 10)
	if osc == 4 {
		v.replies = strconv.AppendInt(append(v.replies, ';'), int64(i), 10)
	}
	v.replies = append(v.replies, ";rgb:"...)
	const h = "0123456789abcdef"
	for k, ch := range [3]uint8{c.R, c.G, c.B} {
		if k > 0 {
			v.replies = append(v.replies, '/')
		}
		v.replies = append(v.replies, h[ch>>4], h[ch&15], h[ch>>4], h[ch&15])
	}
	v.reply(at, st)
}

// unset resets colors the program set to the terminal's own
func (v *VT) unset(colors []uint32) {
	for i, w := range colors {
		if w != 0 {
			colors[i] = 0
			v.colorsN++
		}
	}
}

// ownFg and ownBg are the terminal's own colors as terminal draws them
var ownFg, ownBg = terminal.CellColors(core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})

// own is color i as the terminal has it where the program set none: xterm's
// palette, and the foreground and background terminal draws
func own(i int) color.RGB {
	switch i {
	case 256:
		return ownFg
	case 257:
		return ownBg
	}
	return color.Xterm256(uint8(i))
}

// index is a palette index, 0 to 255, as one to three decimal digits
func index(b []byte) (int, bool) {
	n := 0
	for _, c := range b {
		if c-'0' > 9 {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, len(b) >= 1 && len(b) <= 3 && n <= 255
}

// parseColor reads a color in the forms programs send, as XParseColor does:
// rgb:R/G/B of one to four hex digits each, or # and three runs of one to four
func parseColor(s []byte) (color.RGB, bool) {
	var c [3]uint8
	switch {
	case bytes.HasPrefix(s, []byte("rgb:")):
		s = s[4:]
		for k := range c {
			p, rest, found := bytes.Cut(s, []byte{'/'})
			h, ok := hex(p)
			if !ok || found == (k == 2) {
				return color.RGB{}, false
			}
			top := 1<<(4*len(p)) - 1
			c[k], s = uint8((h*255+top/2)/top), rest
		}
	case len(s) > 1 && s[0] == '#' && (len(s)-1)%3 == 0 && len(s) <= 13:
		n := (len(s) - 1) / 3
		for k := range c {
			h, ok := hex(s[1+k*n : 1+(k+1)*n])
			if !ok {
				return color.RGB{}, false
			}
			if n <= 2 {
				c[k] = uint8(h << (8 - 4*n))
			} else {
				c[k] = uint8(h >> (4*n - 8))
			}
		}
	default:
		return color.RGB{}, false
	}
	return color.RGB{R: c[0], G: c[1], B: c[2]}, true
}

// hex is one to four hex digits' value
func hex(b []byte) (int, bool) {
	n := 0
	for _, c := range b {
		switch {
		case c-'0' <= 9:
			n = n<<4 | int(c-'0')
		case c|0x20-'a' <= 5:
			n = n<<4 | int(c|0x20-'a'+10)
		default:
			return 0, false
		}
	}
	return n, len(b) >= 1 && len(b) <= 4
}

// setSelections puts the bytes base64 data carries on the selections sels
// names: c, and none named, the clipboard; p and s the primary. Data that is
// no base64 empties them.
func (v *VT) setSelections(sels, data []byte) {
	var on [core.Selections]bool
	on[core.SelClipboard] = len(sels) == 0
	for _, c := range sels {
		switch c {
		case 'c':
			on[core.SelClipboard] = true
		case 'p', 's':
			on[core.SelPrimary] = true
		}
	}
	if on == [core.Selections]bool{} {
		return
	}
	data = bytes.TrimRight(data, "=")
	v.copies++
	for sel := range on {
		if !on[sel] {
			continue
		}
		n := base64.RawStdEncoding.DecodedLen(len(data))
		b := slices.Grow(v.clip[sel][:0], n)[:n]
		n, err := base64.RawStdEncoding.Decode(b, data)
		if err != nil {
			n = 0
		}
		v.clip[sel], v.clipAt[sel] = b[:n], v.copies
	}
}

// dcsEnd answers a DCS that is DECRQSS's question for the pen (m), the margins
// (r) or the cursor's shape ( q); a question for another setting is answered
// as one a core does not have
func (v *VT) dcsEnd() {
	t := v.osc
	if len(t) < 2 || t[0] != '$' || t[1] != 'q' {
		return
	}
	at := len(v.replies)
	v.replies = append(v.replies, "\x1bP1$r"...)
	switch string(t[2:]) {
	case "m":
		v.replies = append(v.sgrOf(v.replies), 'm')
	case "r":
		v.replies = strconv.AppendInt(v.replies, int64(v.top+1), 10)
		v.replies = append(strconv.AppendInt(append(v.replies, ';'), int64(v.bot+1), 10), 'r')
	case " q":
		v.replies = append(strconv.AppendInt(v.replies, int64(v.shape), 10), " q"...)
	default:
		v.replies = append(v.replies[:at], "\x1bP0$r"...)
	}
	v.reply(at, "\x1b\\")
}

// sgrNames are the attributes a pen's SGR reports, each where its bits under
// mask are its own
var sgrNames = [...]struct {
	attr, mask terminal.Attr
	sgr        string
}{
	{terminal.AttrBold, terminal.AttrBold, ";1"}, {terminal.AttrDim, terminal.AttrDim, ";2"},
	{terminal.AttrItalic, terminal.AttrItalic, ";3"},
	{terminal.AttrUnderline, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4"},
	{terminal.AttrUnderlineDouble, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:2"},
	{terminal.AttrUnderlineCurly, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:3"},
	{terminal.AttrUnderlineDotted, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:4"},
	{terminal.AttrBlink, terminal.AttrBlink, ";5"}, {terminal.AttrReverse, terminal.AttrReverse, ";7"},
	{terminal.AttrStrikethrough, terminal.AttrStrikethrough, ";9"},
}

// sgrOf appends the pen and the ink's underline color as SGR's parameters
func (v *VT) sgrOf(b []byte) []byte {
	b = append(b, '0')
	a := v.pen.Attrs
	for _, s := range sgrNames {
		if a&s.mask == s.attr {
			b = append(b, s.sgr...)
		}
	}
	b = sgrColor(b, v.pen.Fg, a&terminal.AttrFg256 != 0, a&terminal.AttrFgDefault != 0, 30)
	b = sgrColor(b, v.pen.Bg, a&terminal.AttrBg256 != 0, a&terminal.AttrBgDefault != 0, 40)
	return sgrColor(b, v.ink.Under, v.ink.Kind == core.UnderIndex, v.ink.Kind == core.UnderText, 50)
}

// sgrColor appends c as SGR sets it from base (30 a foreground, 40 a
// background, 50 an underline): nothing for the terminal's own, the sixteen
// colors as 30 to 37 and 90 to 97 or their like, an index or RGB after base+8
func sgrColor(b []byte, c color.RGB, indexed, own bool, base int) []byte {
	switch {
	case own:
		return b
	case indexed && c.R < 8 && base < 50:
		return strconv.AppendInt(append(b, ';'), int64(base+int(c.R)), 10)
	case indexed && c.R < 16 && base < 50:
		return strconv.AppendInt(append(b, ';'), int64(base+60+int(c.R)-8), 10)
	case indexed:
		b = strconv.AppendInt(append(b, ';'), int64(base+8), 10)
		return strconv.AppendInt(append(b, ";5;"...), int64(c.R), 10)
	}
	b = append(strconv.AppendInt(append(b, ';'), int64(base+8), 10), ";2"...)
	for _, ch := range [3]uint8{c.R, c.G, c.B} {
		b = strconv.AppendInt(append(b, ';'), int64(ch), 10)
	}
	return b
}

// identify answers XTVERSION (q) with alterm's name and version, and secondary
// device attributes (c) as a VT220 of that version
func (v *VT) identify(b byte) {
	at := len(v.replies)
	if b == 'q' {
		v.replies = append(v.replies, "\x1bP>|alterm"...)
		if version != "" {
			v.replies = append(append(v.replies, ' '), version...)
		}
		v.reply(at, "\x1b\\")
		return
	}
	v.replies = strconv.AppendInt(append(v.replies, "\x1b[>1;"...), int64(versionNumber), 10)
	v.reply(at, ";0c")
}

// version is alterm's as the build names it, major.minor.patch, "" where it
// names none; versionNumber is it as major*10000 + minor*100 + patch
var version, versionNumber = func() (string, int) {
	const module = "github.com/lixenwraith/alterm"
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return "", 0
	}
	ver := ""
	if bi.Main.Path == module {
		ver = bi.Main.Version
	}
	for _, d := range bi.Deps {
		if d.Path == module {
			ver = d.Version
		}
	}
	ver, _, _ = strings.Cut(strings.TrimPrefix(ver, "v"), "-")
	ver, _, _ = strings.Cut(ver, "+")
	parts, n := strings.Split(ver, "."), 0
	if len(parts) != 3 {
		return "", 0
	}
	for _, p := range parts {
		k, err := strconv.Atoi(p)
		if err != nil || k < 0 {
			return "", 0
		}
		n = n*100 + min(k, 99)
	}
	return ver, n
}()
