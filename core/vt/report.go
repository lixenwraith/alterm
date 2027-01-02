package vt

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"runtime"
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

// editing is what the OSC of a line that a shell's editor holds begins with
var editing = []byte("133;E;")

// longest is how many bytes of the OSC being read are kept: of a selection, of a command that
// begins, whose line may take four for each of its own, and of an editor's line, which may take three,
// more than of any other
func (v *VT) longest() int {
	switch {
	case bytes.HasPrefix(v.osc, []byte("52;")):
		return clipMax
	case bytes.HasPrefix(v.osc, []byte("133;C;")):
		return 4*core.LineMost + stringMax
	case bytes.HasPrefix(v.osc, editing):
		return 3*core.LineMost + stringMax
	}
	return stringMax
}

// cut splits b at its first semicolon, and says whether it has one
func cut(b []byte) (before, after []byte, found bool) { return bytes.Cut(b, []byte{';'}) }

// oscEnd acts on an OSC string, answering in st as the string ended: 0 and 2
// set the title, 4, 5 and 10 to 19 set or ask for colors, 104, 105 and 110 to
// 119 reset them, 7 tells a directory, 8 opens or closes a link, 52 sets a selection
// and 133 is a shell's mark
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
	case 4, 5:
		v.recolor(n, arg, st)
	case 10, 11, 12, 13, 14, 15, 16, 17, 18, 19:
		for k := n; args && k <= 19; k++ {
			var spec []byte
			spec, arg, args = cut(arg)
			v.setColor(k, k-10+256, spec, st)
		}
	case 104, 105:
		if len(arg) == 0 && n == 104 {
			v.unset(0, 256)
		} else if len(arg) == 0 {
			v.unset(shades, len(v.colors))
		}
		for args {
			var c []byte
			c, arg, args = cut(arg)
			if i, ok := index(n-100, c); ok {
				v.unset(i, i+1)
			}
		}
	case 110, 111, 112, 113, 114, 115, 116, 117, 118, 119:
		v.unset(n-110+256, n-110+257)
	case 8:
		if params, uri, ok := cut(arg); ok {
			v.ink.Link = 0
			if len(uri) > 0 && len(uri) <= uriMax && !v.long {
				v.ink.Link = v.link(linkID(params), uri)
			}
			v.mix()
		}
	case 7:
		if args && !v.long {
			v.dir = append(v.dir[:0], arg...)
			v.dirs++
		}
	case 133:
		v.shell(arg)
	case 52:
		if sels, data, ok := cut(arg); ok && !v.long && string(data) == "?" {
			v.ask(sels, st)
		} else if ok && !v.long {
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

// The colors kept by number: the palette's 256, OSC 10 to 19's, the first two of
// which Palette has with them, and from shades on OSC 5's, which OSC 4 numbers
// from 256: those of bold, underlined, blinking, reversed and italic text
const paletteMax, shades = core.PaletteLen, 256 + 10

// recolor sets or asks for the colors OSC 4 or 5 names, by index and color
func (v *VT) recolor(osc int, arg []byte, st string) {
	for len(arg) > 0 {
		var c, spec []byte
		c, arg, _ = cut(arg)
		spec, arg, _ = cut(arg)
		if i, ok := index(osc, c); ok {
			v.setColor(osc, i, spec, st)
		}
	}
}

// setColor sets color i, as colors has it, to spec, or answers as OSC osc where
// spec is a question
func (v *VT) setColor(osc, i int, spec []byte, st string) {
	if string(spec) != "?" {
		if c, ok := parseColor(spec); ok {
			v.colors[i] = 1<<24 | uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
			if i < paletteMax {
				v.colorsN++
			}
		}
		return
	}
	c := v.own(i)
	if w := v.colors[i]; w != 0 {
		c = rgb(w)
	}
	at := len(v.replies)
	v.replies = append(v.replies, "\x1b]"...)
	switch v.numbers(osc); {
	case osc == 4 && i >= shades:
		v.replies = append(v.replies, ';')
		v.numbers(i - shades + 256)
	case osc == 4:
		v.replies = append(v.replies, ';')
		v.numbers(i)
	case osc == 5:
		v.replies = append(v.replies, ';')
		v.numbers(i - shades)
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

// unset resets the colors from from to to that the program set to the
// terminal's own
func (v *VT) unset(from, to int) {
	for i := from; i < to; i++ {
		if v.colors[i] != 0 && i < paletteMax {
			v.colorsN++
		}
		v.colors[i] = 0
	}
}

// ownFg and ownBg are the terminal's own colors as terminal draws them
var ownFg, ownBg = terminal.CellColors(core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})

// rgb is a color as Palette has it
func rgb(w uint32) color.RGB { return color.RGB{R: uint8(w >> 16), G: uint8(w >> 8), B: uint8(w)} }

// own is color i as the terminal has it where the program set none: the one Own told, or else
// xterm's palette, terminal's own foreground and background, and for the rest either of the two
// as the terminal has it: the background for the pointer's (OSC 14), Tektronix's (16) and
// selected text (19)
func (v *VT) own(i int) color.RGB {
	if w := v.owns[i]; w != 0 {
		return rgb(w)
	}
	switch osc := i - 256 + 10; {
	case osc < 10:
		return color.Xterm256(uint8(i))
	case osc == 10:
		return ownFg
	case osc == 11:
		return ownBg
	case osc == 14, osc == 16, osc == 19:
		return v.own(257)
	}
	return v.own(256)
}

// Own keeps the terminal's colors, and what the program may do with its selections, and reports
// a change of those Palette has to a program that asked for that
func (v *VT) Own(p []uint32, may uint8) {
	was, told := v.owns, v.owned
	clear(v.owns[copy(v.owns[:], p):])
	if v.may, v.owned = may, true; told && v.notices && !slices.Equal(was[:paletteMax], v.owns[:paletteMax]) {
		v.reportScheme()
	}
}

// reportScheme says whether the terminal is dark or light, by its own background's luminance as
// Neovim reads that: what a program asks by CSI ? 996 n, and is told by mode 2031
func (v *VT) reportScheme() {
	scheme, c := "\x1b[?997;1n", v.own(257)
	if 299*int(c.R)+587*int(c.G)+114*int(c.B) >= 1000*255/2 {
		scheme = "\x1b[?997;2n"
	}
	v.reply(len(v.replies), scheme)
}

// index is where colors has the color OSC osc, 4 or 5, numbers b, one to three
// decimal digits
func index(osc int, b []byte) (int, bool) {
	n := 0
	for _, c := range b {
		if c-'0' > 9 {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	ok := len(b) >= 1 && len(b) <= 3
	switch {
	case osc == 5:
		return n + shades, ok && n < 5
	case n >= 256:
		return n - 256 + shades, ok && n < 256+5
	}
	return n, ok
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
			h, ok := digits(p)
			if !ok || found == (k == 2) {
				return color.RGB{}, false
			}
			top := 1<<(4*len(p)) - 1
			c[k], s = uint8((h*255+top/2)/top), rest
		}
	case len(s) > 1 && s[0] == '#' && (len(s)-1)%3 == 0 && len(s) <= 13:
		n := (len(s) - 1) / 3
		for k := range c {
			h, ok := digits(s[1+k*n : 1+(k+1)*n])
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

// digits is one to four hex digits' value
func digits(b []byte) (int, bool) {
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

// question is one for a selection by the letter that named it, a place in letters and one, over
// a bit for a string that BEL ended: its answer takes both. 0 is none.
type question uint8

const letters = "cps"

func (q question) selection() int {
	if q>>1 > 1 {
		return core.SelPrimary
	}
	return core.SelClipboard
}

// asksHeld is how many questions are held to be answered, the last ones
const asksHeld = 8

// ask takes OSC 52's question for the first selection of sels there is here, the clipboard where
// it names none. A program that may not ask is told at once that nothing is there, as kitty tells
// one the user refuses: it would wait for an answer, Neovim ten seconds.
func (v *VT) ask(sels []byte, st string) {
	i := 0
	if len(sels) > 0 {
		at := bytes.IndexAny(sels, letters)
		if at < 0 {
			return
		}
		i = strings.IndexByte(letters, sels[at])
	}
	q := question(i+1) << 1
	if st == "\a" {
		q |= 1
	}
	if v.may&core.MayPaste == 0 {
		v.answer(q, nil)
		return
	}
	v.asks++
	v.asked[v.asks%asksHeld] = q
}

// Answer answers question n where it is held still
func (v *VT) Answer(n uint32, p []byte) {
	if q := &v.asked[n%asksHeld]; n != 0 && v.asks-n < asksHeld && *q != 0 {
		v.answer(*q, p)
		*q = 0
	}
}

// answer answers q with p, or with nothing where that is past clipMax
func (v *VT) answer(q question, p []byte) {
	if len(p) > clipMax {
		p = nil
	}
	at, st := len(v.replies), "\x1b\\"
	if q&1 != 0 {
		st = "\a"
	}
	v.replies = append(append(v.replies, "\x1b]52;"...), letters[q>>1-1], ';')
	v.replies = base64.StdEncoding.AppendEncode(v.replies, p)
	v.reply(at, st)
}

// numbers appends ns to the answer begun, semicolons between them
func (v *VT) numbers(ns ...int) {
	for i, n := range ns {
		if i > 0 {
			v.replies = append(v.replies, ';')
		}
		v.replies = strconv.AppendInt(v.replies, int64(n), 10)
	}
}

// deviceReports are DECDSR's answers, by what it asks for, of what a core does
// not have: a printer, keys a program sets, a keyboard to choose, a locator and
// its kind, room for macros, a line that fails and sessions to switch
var deviceReports = [...]struct {
	ask    int
	answer string
}{
	{15, "\x1b[?13n"}, {25, "\x1b[?20n"}, {26, "\x1b[?27;1n"}, {53, "\x1b[?53n"}, {55, "\x1b[?53n"}, {56, "\x1b[?57;0n"},
	{62, "\x1b[0*{"}, {75, "\x1b[?70n"}, {85, "\x1b[?83n"},
}

// reportDevice answers DECDSR's question ask: 6 the cursor, 63 the macros' sum
// under the number that came with it, 996 whether the terminal is dark or light
func (v *VT) reportDevice(ask int) {
	at := len(v.replies)
	switch ask {
	case 6:
		x, y := v.at()
		v.replies = append(v.replies, "\x1b[?"...)
		v.numbers(y+1, x+1)
		v.reply(at, "R")
	case 63:
		v.replies = append(v.replies, "\x1bP"...)
		v.numbers(v.arg(1, 0))
		v.reply(at, "!~0000\x1b\\")
	case 996:
		v.reportScheme()
	}
	for _, r := range deviceReports {
		if r.ask == ask {
			v.reply(at, r.answer)
		}
	}
}

// capabilities are those XTGETTCAP is answered, by their names in terminfo or termcap, as a
// terminfo source spells them: how many colors the palette has, that RGB has eight bits each and
// how it is set, how the screen scrolls up, how a selection is set, and as fish asks it
// what uname(1) calls the system
var capabilities = [...]struct {
	name, value string
	may         uint8 // what the program must be allowed for it to be known
}{
	{"Co", "256", 0}, {"RGB", "8", 0}, {"Tc", "", 0},
	{"setrgbf", `\E[38;2;%p1%d;%p2%d;%p3%dm`, 0}, {"setrgbb", `\E[48;2;%p1%d;%p2%d;%p3%dm`, 0},
	{"indn", `\E[%p1%dS`, 0}, {"Ms", `\E]52;%p1%s;%p2%s\007`, core.MayCopy},
	{"query-os-name", map[string]string{"linux": "Linux", "freebsd": "FreeBSD", "windows": "Windows"}[runtime.GOOS], 0},
}

// tell answers XTGETTCAP's question for a capability by its name in hex, one not known so
func (v *VT) tell(name []byte) {
	at := len(v.replies)
	var plain [dcsMax]byte
	n, err := hex.Decode(plain[:], name)
	if err != nil { // what is no name is not said again
		n, name = 0, nil
	}
	for _, c := range capabilities {
		if string(plain[:n]) != c.name || c.may&^v.may != 0 {
			continue
		}
		v.replies = append(append(v.replies, "\x1bP1+r"...), name...)
		if c.value != "" {
			v.replies = hex.AppendEncode(append(v.replies, '='), []byte(c.value))
		}
		v.reply(at, "\x1b\\")
		return
	}
	v.replies = append(append(v.replies, "\x1bP0+r"...), name...)
	v.reply(at, "\x1b\\")
}

// dcsEnd answers a DCS that is DECRQSS's question for a setting by the final
// bytes that set it, a setting a core does not have so, or XTGETTCAP's for
// capabilities, one after another
func (v *VT) dcsEnd() {
	at, t := len(v.replies), v.osc
	switch {
	case bytes.HasPrefix(t, []byte("+q")):
		for name := range bytes.SplitSeq(t[2:], []byte{';'}) {
			if len(name) > 0 {
				v.tell(name)
			}
		}
		return
	case !bytes.HasPrefix(t, []byte("$q")):
		return
	}
	v.replies = append(v.replies, "\x1bP1$r"...)
	switch string(t[2:]) {
	case "m":
		v.replies = sgrOf(v.replies, v.pen, v.ink)
	case "r":
		v.numbers(v.top+1, v.bot+1)
	case "s":
		v.numbers(v.lft+1, v.rgt)
	case " q":
		v.numbers(int(v.shape[v.alt]))
	case "t", "*|": // the rows of a page, and of a screen
		v.numbers(v.rows)
	case "$|":
		v.numbers(v.cols)
	case "\"q":
		n := 0
		if v.guard {
			n = 1
		}
		v.numbers(n)
	case "*x":
		v.numbers(int(v.extent))
	case "$}", "$~": // no status line, nor text sent to one
		v.numbers(0)
	case "\"p": // the level, as DA1 names it, and 7-bit controls
		v.numbers(64, 1)
	default:
		v.replies, t = append(v.replies[:at], "\x1bP0$r"...), t[:2]
	}
	v.replies = append(v.replies, t[2:]...)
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
	{terminal.AttrUnderlineDouble, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";21"},
	{terminal.AttrUnderlineCurly, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:3"},
	{terminal.AttrUnderlineDotted, terminal.AttrUnderline | terminal.AttrUnderlineShape, ";4:4"},
	{terminal.AttrBlink, terminal.AttrBlink, ";5"}, {terminal.AttrReverse, terminal.AttrReverse, ";7"},
	{terminal.AttrStrikethrough, terminal.AttrStrikethrough, ";9"},
}

// AppendAttrs appends what SGR sets for a style to have these attributes, a ; ahead of each
func AppendAttrs(b []byte, a terminal.Attr) []byte {
	for _, s := range sgrNames {
		if a&s.mask == s.attr {
			b = append(b, s.sgr...)
		}
	}
	return b
}

// sgrOf appends the style of pen and ink's underline color as SGR's parameters
func sgrOf(b []byte, pen core.Cell, ink core.Extra) []byte {
	a := pen.Attrs
	b = AppendAttrs(append(b, '0'), a)
	if pen.Rune != 0 {
		b = append(b, ";8"...)
	}
	b = sgrColor(b, pen.Fg, a&terminal.AttrFg256 != 0, a&terminal.AttrFgDefault != 0, 30)
	b = sgrColor(b, pen.Bg, a&terminal.AttrBg256 != 0, a&terminal.AttrBgDefault != 0, 40)
	return sgrColor(b, ink.Under, ink.Kind == core.UnderIndex, ink.Kind == core.UnderText, 50)
}

// sgrColor appends c as SGR sets it from base (30 a foreground, 40 a
// background, 50 an underline): nothing for the terminal's own, the sixteen
// colors as 30 to 37 and 90 to 97 or their like, an index or RGB as parts of
// base+8, by which programs asking for a color they set tell it from the rest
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
		return strconv.AppendInt(append(b, ":5:"...), int64(c.R), 10)
	}
	b = append(strconv.AppendInt(append(b, ';'), int64(base+8), 10), ":2:"...)
	for _, ch := range [3]uint8{c.R, c.G, c.B} {
		b = strconv.AppendInt(append(b, ':'), int64(ch), 10)
	}
	return b
}

// attributes answers DA1: level 4, with selective erase, horizontal scrolling, color and rectangles,
// and where the program may set a selection OSC 52
func (v *VT) attributes() {
	at := len(v.replies)
	if v.replies = append(v.replies, "\x1b[?64;6;21;22;28"...); v.may&core.MayCopy != 0 {
		v.replies = append(v.replies, ";52"...)
	}
	v.reply(at, "c")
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
	ver, _, _ := strings.Cut(strings.TrimPrefix(core.Version, "v"), "-")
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
