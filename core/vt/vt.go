// Package vt is alterm's core in Go: the parser of what a program writes, the
// screen it writes to and the history its lines scroll into, behind the
// boundary of package core. It passes core/coretest's first tier, what
// lixenwraith/terminal sends and a plain shell needs; doc/todo.md has the rest.
package vt

import (
	"strconv"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// VT is a core.Core
type VT struct {
	cols, rows int
	cells      []core.Cell // the screen in use, row-major
	wraps      []bool      // by screen row: its text goes on in the row below
	other      []core.Cell // the screen not in use: the main one while the alternate shows
	history    ring

	x, y     int
	wrapNext bool      // the cursor stands past the last column: the next rune wraps first
	pen      core.Cell // the colors and attributes new cells take
	top, bot int       // the scrolling rows, first and last
	saved    [3]int    // the main screen's cursor and its wrapNext, kept by 1049
	last     rune      // the last rune printed, REP's
	nowrap   bool      // DECAWM is off: the cursor stays in the last column
	modes    core.Mode
	keys     []uint8 // the key protocol's flags, the last in force
	shape    uint8
	lines    uint64
	titles   uint32
	bells    uint32
	title    []byte

	// The parser: its state, a CSI's private marker, intermediate and parameters,
	// each with whether a colon set it apart, a string's bytes, and a rune's
	state         uint8
	marker, inter byte
	params        []int32
	subs          []bool
	text          []byte
	partial       []byte

	replies  []byte
	dirty    []bool
	scrolled int
}

// ring is the lines that scrolled off the screen, at most max: once full, the
// oldest lies at start and a new line takes its place
type ring struct {
	lines [][]core.Cell
	wraps []bool
	start int
	max   int
}

// at is where the i-th line from the oldest lies
func (h *ring) at(i int) int { return (h.start + i) % len(h.lines) }

// Parser states
const (
	ground  = iota
	escape  // after ESC
	charset // after ESC ( and its like: one byte names a character set
	csi     // after CSI: parameters, then a final byte
	osc     // in an OSC string, kept for a title
	str     // in a string no core reads: DCS, APC, PM, SOS
	strEsc  // ESC inside a string: \ ends it
)

// stringMax bounds an OSC's bytes kept, and paramMax a CSI's parameters
const stringMax, paramMax = 4096, 32

// New is a screen of cols by rows, at least one each, that keeps up to history
// lines scrolled off it
func New(cols, rows, history int) *VT {
	v := &VT{history: ring{max: max(history, 0)}, modes: core.ModeCursorVisible, keys: []uint8{0}}
	v.pen.Attrs = terminal.AttrFgDefault | terminal.AttrBgDefault
	v.Resize(cols, rows)
	return v
}

// empty is a cell of no row: no rune, on the terminal's own background
var empty = core.Cell{Attrs: terminal.AttrBgDefault}

// bits is dst as n bits, all clear
func bits(dst []uint64, n int) []uint64 {
	if w := (n + 63) >> 6; cap(dst) < w {
		dst = make([]uint64, w)
	} else {
		dst = dst[:w]
	}
	clear(dst)
	return dst
}

// blank is an erased cell: no rune, on the pen's background
func (v *VT) blank() core.Cell {
	return core.Cell{Bg: v.pen.Bg, Attrs: v.pen.Attrs & terminal.AttrBgColor}
}

// Resize keeps what fits from the top left, and moves the screen up into history
// where the cursor's row would fall off it
func (v *VT) Resize(cols, rows int) {
	cols, rows = max(cols, 1), max(rows, 1)
	if cols == v.cols && rows == v.rows {
		return
	}
	for v.y >= rows {
		v.scrollUp(0, v.rows-1)
		v.y--
	}
	fit := func(old []core.Cell) []core.Cell {
		cells := make([]core.Cell, cols*rows)
		for i := range cells {
			cells[i] = v.blank()
		}
		for y := 0; y < min(rows, v.rows); y++ {
			copy(cells[y*cols:y*cols+min(cols, v.cols)], old[y*v.cols:])
		}
		return cells
	}
	v.cells, v.wraps = fit(v.cells), append(v.wraps[:min(len(v.wraps), rows)], make([]bool, max(rows-len(v.wraps), 0))...)
	if v.other != nil {
		v.other = fit(v.other)
	}
	v.cols, v.rows = cols, rows
	v.x, v.wrapNext = min(v.x, cols-1), false
	v.top, v.bot = 0, rows-1
	v.dirty = make([]bool, rows)
	v.touch(0, rows-1)
	v.scrolled = 0
}

// touch marks rows first to last changed
func (v *VT) touch(first, last int) {
	for y := first; y <= last; y++ {
		v.dirty[y] = true
	}
}

// Rows copies n rows from row y on, history's below 0, cut or filled to the
// screen's width
func (v *VT) Rows(dst []core.Cell, y, n int) {
	for i := range n {
		row, out := y+i, dst[i*v.cols:(i+1)*v.cols]
		switch at := len(v.history.lines) + row; {
		case row >= 0 && row < v.rows:
			copy(out, v.cells[row*v.cols:])
		case row < 0 && at >= 0:
			fill(out[copy(out, v.history.lines[v.history.at(at)]):])
		default:
			fill(out)
		}
	}
}

func fill(cells []core.Cell) {
	for i := range cells {
		cells[i] = empty
	}
}

// Wraps marks the rows whose text goes on in the row below
func (v *VT) Wraps(dst []uint64, y, n int) []uint64 {
	dst = bits(dst, n)
	for i := range n {
		row := y + i
		at := len(v.history.lines) + row
		if row >= 0 && row < v.rows && v.wraps[row] || row < 0 && at >= 0 && v.history.wraps[v.history.at(at)] {
			dst[i>>6] |= 1 << (i & 63)
		}
	}
	return dst
}

// Damage hands over the rows changed and the lines scrolled, and forgets both
func (v *VT) Damage(dst []uint64) ([]uint64, int) {
	dst = bits(dst, v.rows)
	for y, d := range v.dirty {
		if d {
			dst[y>>6] |= 1 << (y & 63)
		}
	}
	scrolled := v.scrolled
	clear(v.dirty)
	v.scrolled = 0
	return dst, scrolled
}

// Replies hands over the answers gathered, and forgets them
func (v *VT) Replies(dst []byte) []byte {
	dst = append(dst, v.replies...)
	v.replies = v.replies[:0]
	return dst
}

func (v *VT) State() core.State {
	return core.State{Cols: int32(v.cols), Rows: int32(v.rows), CursorX: int32(v.x), CursorY: int32(v.y),
		History: int32(len(v.history.lines)), Modes: v.modes, Lines: v.lines, Titles: v.titles, Bells: v.bells,
		Keys: v.keys[len(v.keys)-1], Cursor: v.shape}
}

func (v *VT) Title(dst []byte) []byte { return append(dst, v.title...) }

// Feed parses p a byte at a time; a rune's bytes are gathered across calls
func (v *VT) Feed(p []byte) {
	for _, b := range p {
		if len(v.partial) > 0 {
			if b&0xc0 == 0x80 {
				if v.partial = append(v.partial, b); utf8.FullRune(v.partial) {
					r, _ := utf8.DecodeRune(v.partial)
					v.partial = v.partial[:0]
					v.print(r)
				}
				continue
			}
			v.partial = v.partial[:0]
			v.print(utf8.RuneError)
		}
		v.step(b)
	}
}

// step takes one byte in the parser's state. A control acts in any state but a
// string's, where only what ends the string does.
func (v *VT) step(b byte) {
	switch {
	case v.state == osc || v.state == str || v.state == strEsc:
		v.inString(b)
	case b == 0x1b:
		v.state = escape
	case b == 0x18 || b == 0x1a: // CAN and SUB end a sequence where it stands
		v.state = ground
	case b < 0x20:
		v.control(b)
	case b == 0x7f:
	case v.state == ground:
		if b < 0x80 {
			v.print(rune(b))
		} else if b >= 0xc2 && b <= 0xf4 {
			v.partial = append(v.partial, b)
		} else {
			v.print(utf8.RuneError)
		}
	case v.state == escape:
		v.escaped(b)
	case v.state == charset:
		v.state = ground
	case v.state == csi:
		v.inCSI(b)
	}
}

// inString gathers an OSC's bytes, and ends any string at BEL or ST
func (v *VT) inString(b byte) {
	switch {
	case b == 0x07, v.state == strEsc && b == '\\':
		if v.text != nil {
			v.osc()
		}
		v.state, v.text = ground, nil
	case v.state == strEsc: // ESC then another byte: a new sequence
		v.state, v.text = escape, nil
		v.step(b)
	case b == 0x1b:
		v.state = strEsc
	case b == 0x18 || b == 0x1a:
		v.state, v.text = ground, nil
	case v.text != nil && len(v.text) < stringMax:
		v.text = append(v.text, b)
	}
}

// osc acts on an OSC string: 0 and 2 set the title
func (v *VT) osc() {
	if len(v.text) >= 2 && (v.text[0] == '0' || v.text[0] == '2') && v.text[1] == ';' {
		v.title = append(v.title[:0], v.text[2:]...)
		v.titles++
	}
}

func (v *VT) control(b byte) {
	switch b {
	case 0x07:
		v.bells++
	case 0x08:
		v.x, v.wrapNext = max(v.x-1, 0), false
	case 0x09:
		v.x, v.wrapNext = min(v.x|7+1, v.cols-1), false
	case 0x0a, 0x0b, 0x0c:
		v.lineFeed()
	case 0x0d:
		v.x, v.wrapNext = 0, false
	}
}

func (v *VT) escaped(b byte) {
	v.state = ground
	switch b {
	case '[':
		v.state, v.marker, v.inter = csi, 0, 0
		v.params, v.subs = append(v.params[:0], 0), append(v.subs[:0], false)
	case ']':
		v.state, v.text = osc, []byte{}
	case 'P', '_', '^', 'X':
		v.state = str
	case '(', ')', '*', '+', '-', '.', '/', '#', '%', ' ':
		v.state = charset
	case 'D':
		v.lineFeed()
	case 'E':
		v.x = 0
		v.lineFeed()
	case 'M':
		if v.wrapNext = false; v.y == v.top {
			v.scrollDown(v.top, v.bot)
		} else {
			v.y = max(v.y-1, 0)
		}
	case '=':
		v.modes |= core.ModeAppKeypad
	case '>':
		v.modes &^= core.ModeAppKeypad
	}
}

// inCSI gathers a CSI's marker, parameters and intermediate, and acts at its
// final byte; a sequence past paramMax parameters is read to its end and dropped
func (v *VT) inCSI(b byte) {
	n := len(v.params) - 1
	switch {
	case b >= '0' && b <= '9':
		v.params[n] = min(v.params[n]*10+int32(b-'0'), 1<<20)
	case b == ';' || b == ':':
		if n+1 < paramMax {
			v.params, v.subs = append(v.params, 0), append(v.subs, b == ':')
		} else {
			v.marker = 0xff
		}
	case b >= '<' && b <= '?':
		v.marker = b
	case b >= 0x20 && b <= 0x2f:
		v.inter = b
	case b >= 0x40 && b <= 0x7e:
		v.state = ground
		if v.marker != 0xff {
			v.final(b)
		}
	default:
		v.state = ground
	}
}

// arg is parameter i, or def where it is absent or zero
func (v *VT) arg(i int, def int) int {
	if i < len(v.params) && v.params[i] != 0 {
		return int(v.params[i])
	}
	return def
}

// final acts on a CSI sequence
func (v *VT) final(b byte) {
	switch {
	case v.marker == '?' && (b == 'h' || b == 'l'):
		for _, p := range v.params {
			v.mode(int(p), b == 'h')
		}
		return
	case v.marker == '?' && b == 'u':
		v.replies = append(strconv.AppendInt(append(v.replies, "\x1b[?"...), int64(v.keys[len(v.keys)-1]), 10), 'u')
		return
	case v.marker == '>' && b == 'u':
		if len(v.keys) < 16 {
			v.keys = append(v.keys, uint8(v.arg(0, 0)&31))
		}
		return
	case v.marker == '<' && b == 'u':
		if n := v.arg(0, 1); n < len(v.keys) {
			v.keys = v.keys[:len(v.keys)-n]
		} else {
			v.keys = append(v.keys[:0], 0)
		}
		return
	case v.marker == '=' && b == 'u':
		flags, at := uint8(v.arg(0, 0)&31), len(v.keys)-1
		switch v.arg(1, 1) {
		case 1:
			v.keys[at] = flags
		case 2:
			v.keys[at] |= flags
		case 3:
			v.keys[at] &^= flags
		}
		return
	case v.marker != 0:
		return
	case v.inter == ' ' && b == 'q':
		v.shape = uint8(min(v.arg(0, 0), 6))
		return
	case v.inter != 0:
		return
	}
	n := v.arg(0, 1)
	switch b {
	case 'A':
		v.move(v.x, max(v.y-n, v.limit(v.top, 0)))
	case 'B':
		v.move(v.x, min(v.y+n, v.limit(v.bot, v.rows-1)))
	case 'C':
		v.move(min(v.x+n, v.cols-1), v.y)
	case 'D':
		v.move(max(v.x-n, 0), v.y)
	case 'G':
		v.move(min(n, v.cols)-1, v.y)
	case 'd':
		v.move(v.x, min(n, v.rows)-1)
	case 'H', 'f':
		v.move(min(v.arg(1, 1), v.cols)-1, min(n, v.rows)-1)
	case 'J':
		v.erase(v.arg(0, 0), true)
	case 'K':
		v.erase(v.arg(0, 0), false)
	case 'b':
		for range min(n, v.cols*v.rows) {
			if v.last != 0 {
				v.print(v.last)
			}
		}
	case 'm':
		v.sgr()
	case 'r':
		top, bot := n-1, v.arg(1, v.rows)-1
		if top < bot && bot < v.rows {
			v.top, v.bot = top, bot
			v.move(0, 0)
		}
	case 'n':
		switch v.arg(0, 0) {
		case 5:
			v.replies = append(v.replies, "\x1b[0n"...)
		case 6:
			v.replies = strconv.AppendInt(append(v.replies, "\x1b["...), int64(v.y+1), 10)
			v.replies = append(strconv.AppendInt(append(v.replies, ';'), int64(v.x+1), 10), 'R')
		}
	case 'c':
		if v.arg(0, 0) == 0 {
			v.replies = append(v.replies, "\x1b[?62;22c"...) // a VT220 with color
		}
	}
}

// limit is a margin where the cursor is inside the scrolling rows, else the
// screen's own edge
func (v *VT) limit(margin, edge int) int {
	if v.y >= v.top && v.y <= v.bot {
		return margin
	}
	return edge
}

func (v *VT) move(x, y int) { v.x, v.y, v.wrapNext = x, y, false }

// mode turns a private mode on or off
func (v *VT) mode(p int, on bool) {
	var bit core.Mode
	switch p {
	case 1:
		bit = core.ModeAppCursor
	case 7:
		v.nowrap, v.wrapNext = !on, false
	case 25:
		bit = core.ModeCursorVisible
	case 1000:
		bit = core.ModeMouseClick
	case 1002:
		bit = core.ModeMouseDrag
	case 1003:
		bit = core.ModeMouseMotion
	case 1004:
		bit = core.ModeFocusReports
	case 1006:
		bit = core.ModeMouseSGR
	case 2004:
		bit = core.ModeBracketedPaste
	case 2026:
		bit = core.ModeSynchronized
	case 47, 1047, 1049:
		v.alternate(on, p == 1049)
	}
	if on {
		v.modes |= bit
	} else {
		v.modes &^= bit
	}
}

// alternate shows the alternate screen, erased, or the main one as it was left;
// 1049 keeps the main screen's cursor across the visit
func (v *VT) alternate(on, cursor bool) {
	if on == (v.modes&core.ModeAltScreen != 0) {
		return
	}
	if on {
		v.modes |= core.ModeAltScreen
		v.other, v.cells = v.cells, make([]core.Cell, len(v.cells))
		for i := range v.cells {
			v.cells[i] = v.blank()
		}
		if cursor {
			v.saved = [3]int{v.x, v.y, 0}
		}
	} else {
		v.modes &^= core.ModeAltScreen
		v.cells, v.other = v.other, nil
		if cursor {
			v.move(min(v.saved[0], v.cols-1), min(v.saved[1], v.rows-1))
		}
	}
	clear(v.wraps)
	v.top, v.bot, v.wrapNext = 0, v.rows-1, false
	v.touch(0, v.rows-1)
}

// erase clears part of the screen, or of the cursor's row: from the cursor on
// (0), up to it (1) or the whole (2), each cell erased to the pen's background
func (v *VT) erase(part int, screen bool) {
	at, row := v.y*v.cols+v.x, v.y*v.cols
	first, last := row, row+v.cols
	if screen {
		first, last = 0, len(v.cells)
	}
	switch part {
	case 0:
		first = at
	case 1:
		last = at + 1
	case 2:
	default:
		return
	}
	for i := first; i < last; i++ {
		v.cells[i] = v.blank()
	}
	for y := first / v.cols; y <= (last-1)/v.cols; y++ {
		v.dirty[y], v.wraps[y] = true, false
	}
}

// print puts r at the cursor in the pen's style and moves on, wrapping first
// where the last rune filled the row
func (v *VT) print(r rune) {
	if r < 0x20 || r >= 0x7f && r < 0xa0 {
		return
	}
	if v.wrapNext {
		v.wraps[v.y] = true
		v.x, v.wrapNext = 0, false
		v.lineFeed()
	}
	c := v.pen
	c.Rune, v.last = r, r
	v.cells[v.y*v.cols+v.x] = c
	v.dirty[v.y] = true
	if v.x < v.cols-1 {
		v.x++
	} else {
		v.wrapNext = !v.nowrap
	}
}

// lineFeed moves down a row, scrolling the rows between the margins up at the last
func (v *VT) lineFeed() {
	switch v.wrapNext = false; {
	case v.y == v.bot:
		v.scrollUp(v.top, v.bot)
	case v.y < v.rows-1:
		v.y++
	}
}

// scrollUp moves rows top+1 to bot up one and erases bot. The main screen's top
// row goes to history, and its every row moving is a scroll, not changed rows.
func (v *VT) scrollUp(top, bot int) {
	main := v.modes&core.ModeAltScreen == 0
	if top == 0 && main {
		v.history.push(v.cells[:v.cols], v.wraps[0])
		v.lines++
	}
	copy(v.cells[top*v.cols:], v.cells[(top+1)*v.cols:(bot+1)*v.cols])
	copy(v.wraps[top:], v.wraps[top+1:bot+1])
	for i := bot * v.cols; i < (bot+1)*v.cols; i++ {
		v.cells[i] = v.blank()
	}
	v.wraps[bot] = false
	if top == 0 && bot == v.rows-1 && main {
		copy(v.dirty, v.dirty[1:])
		v.dirty[bot] = true
		v.scrolled++
	} else {
		v.touch(top, bot)
	}
}

// scrollDown moves rows top to bot-1 down one and erases top
func (v *VT) scrollDown(top, bot int) {
	copy(v.cells[(top+1)*v.cols:(bot+1)*v.cols], v.cells[top*v.cols:])
	copy(v.wraps[top+1:bot+1], v.wraps[top:])
	for i := top * v.cols; i < (top+1)*v.cols; i++ {
		v.cells[i] = v.blank()
	}
	v.wraps[top] = false
	v.touch(top, bot)
}

// push keeps a copy of line as the newest, in the oldest's storage once full
func (h *ring) push(line []core.Cell, wraps bool) {
	switch {
	case h.max == 0:
	case len(h.lines) < h.max:
		h.lines, h.wraps = append(h.lines, append([]core.Cell(nil), line...)), append(h.wraps, wraps)
	default:
		h.lines[h.start], h.wraps[h.start] = append(h.lines[h.start][:0], line...), wraps
		h.start = (h.start + 1) % h.max
	}
}

// sgrBits are the attributes SGR turns on and, 20 higher, off; 22 turns off
// bold and dim both
var sgrBits = [...]terminal.Attr{1: terminal.AttrBold, 2: terminal.AttrDim, 3: terminal.AttrItalic,
	4: terminal.AttrUnderline, 5: terminal.AttrBlink, 7: terminal.AttrReverse}

// sgr sets the pen from an SGR's parameters
func (v *VT) sgr() {
	for i := 0; i < len(v.params); i++ {
		switch p := int(v.params[i]); {
		case p == 0:
			v.pen = core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
		case p == 4 && i+1 < len(v.params) && v.subs[i+1]: // 4:n, an underline's shape: none is off
			if i++; v.params[i] == 0 {
				v.pen.Attrs &^= terminal.AttrUnderline
			} else {
				v.pen.Attrs |= terminal.AttrUnderline
			}
		case p < len(sgrBits) && sgrBits[p] != 0:
			v.pen.Attrs |= sgrBits[p]
		case p == 22:
			v.pen.Attrs &^= terminal.AttrBold | terminal.AttrDim
		case p > 22 && p-20 < len(sgrBits) && sgrBits[p-20] != 0:
			v.pen.Attrs &^= sgrBits[p-20]
		case p >= 30 && p <= 37, p >= 90 && p <= 97:
			v.pen.Fg, v.pen.Attrs = palette(p-30), v.pen.Attrs&^terminal.AttrFgColor|terminal.AttrFg256
		case p >= 40 && p <= 47, p >= 100 && p <= 107:
			v.pen.Bg, v.pen.Attrs = palette(p-40), v.pen.Attrs&^terminal.AttrBgColor|terminal.AttrBg256
		case p == 39:
			v.pen.Fg, v.pen.Attrs = color.RGB{}, v.pen.Attrs&^terminal.AttrFgColor|terminal.AttrFgDefault
		case p == 49:
			v.pen.Bg, v.pen.Attrs = color.RGB{}, v.pen.Attrs&^terminal.AttrBgColor|terminal.AttrBgDefault
		case p == 38 || p == 48:
			c, indexed, used := v.color(i + 1)
			if i += used; used < 2 {
				continue
			}
			if p == 38 {
				v.pen.Fg, v.pen.Attrs = c, v.pen.Attrs&^terminal.AttrFgColor
				if indexed {
					v.pen.Attrs |= terminal.AttrFg256
				}
			} else {
				v.pen.Bg, v.pen.Attrs = c, v.pen.Attrs&^terminal.AttrBgColor
				if indexed {
					v.pen.Attrs |= terminal.AttrBg256
				}
			}
		}
	}
}

// palette is one of the first sixteen colors by its place among SGR 30 to 37,
// the bright ones 60 higher, as an index in R
func palette(p int) color.RGB {
	if p >= 60 {
		p -= 52
	}
	return color.RGB{R: uint8(p)}
}

// color reads what follows 38 or 48 from parameter i on: 5 and an index, held
// in R, or 2 and red, green and blue, after a color space where colons hold
// one. used is the parameters it read, one where they name no color.
func (v *VT) color(i int) (c color.RGB, indexed bool, used int) {
	rest := v.params[min(i, len(v.params)):]
	switch {
	case len(rest) >= 2 && rest[0] == 5:
		return color.RGB{R: uint8(rest[1])}, true, 2
	case len(rest) >= 5 && rest[0] == 2 && v.subs[i+4]: // 2:space:r:g:b
		return color.RGB{R: uint8(rest[2]), G: uint8(rest[3]), B: uint8(rest[4])}, false, 5
	case len(rest) >= 4 && rest[0] == 2:
		return color.RGB{R: uint8(rest[1]), G: uint8(rest[2]), B: uint8(rest[3])}, false, 4
	}
	return c, false, min(len(rest), 1)
}
