package vt

import (
	"bytes"
	"encoding/binary"
	"math/bits"
	"strconv"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// parser is DEC's state machine for what a program writes, as Paul Williams
// drew it, and the sequence it is in
type parser struct {
	state         uint8
	marker, inter byte // a CSI's private marker; the intermediate, 0xff for two
	drop          bool // the sequence holds more than paramMax parameters
	n             int  // its parameters so far
	params        [paramMax]int32
	colons        uint32 // bit i: parameter i follows a colon, a part of the one before
	osc           []byte // an OSC's bytes, or a DCS's
	long          bool   // more of the string came than was kept

	// A rune cut short: the bytes it still needs, its bits so far, and the
	// range its next byte lies in
	need   int
	cp     rune
	lo, hi byte
}

// The states, Williams's but that a DCS is kept whole as a string for DECRQSS
// while it is short, and every string a core does not read (a DCS past that,
// SOS, PM, APC) is one
const (
	ground    uint8 = iota
	escape          // after ESC
	escInter        // after ESC and an intermediate
	csiEntry        // after CSI
	csiParam        // in a CSI's parameters
	csiInter        // after a CSI's intermediate
	csiIgnore       // in a CSI no core takes, to its final byte
	oscString       // in an OSC, kept to be acted on at its end
	dcsString       // in a DCS, kept to be answered at its end
	strIgnore       // in a string no core reads
	nstates
)

// What a byte does, beside taking the parser to its next state
const (
	none        uint8 = iota
	execute           // a C0 control
	clearSeq          // a sequence starts, with nothing gathered
	collect           // an intermediate or a private marker
	param             // a digit or a separator
	escDispatch       // an escape sequence ends
	csiDispatch       // a CSI ends
	oscStart          // an OSC starts
	oscPut            // a byte of it
	oscEnd            // it ends
	oscEsc            // it ends at an ESC, which starts a sequence
	plain             // printable ASCII in ground, which starts a run of it
	runes             // a byte past ASCII in ground, which starts a rune
	dcsPut            // a byte of a DCS
	dcsEsc            // it ends at an ESC
)

// stringMax bounds an OSC's bytes kept but those longest names, clipMax OSC 52's, dcsMax a
// DCS's, paramMax a CSI's parameters and paramCap a parameter
const stringMax, clipMax, dcsMax, paramMax, paramCap = 4096, 1 << 20, 64, 32, 1 << 20

// table holds, for each state and byte, the action the byte takes in the high
// four bits and the state it leads to in the low four
var table = func() (t [nstates][256]uint8) {
	on := func(s uint8, lo, hi int, act, next uint8) {
		for b := lo; b <= hi; b++ {
			t[s][b] = act<<4 | next
		}
	}
	for s := range nstates {
		on(s, 0x00, 0xff, none, s)
		if s != oscString && s != dcsString && s != strIgnore {
			on(s, 0x00, 0x17, execute, s)
			on(s, 0x19, 0x19, execute, s)
			on(s, 0x1c, 0x1f, execute, s)
		}
		on(s, 0x18, 0x18, execute, ground)
		on(s, 0x1a, 0x1a, execute, ground)
		on(s, 0x1b, 0x1b, clearSeq, escape)
	}
	on(ground, 0x20, 0x7e, plain, ground)
	on(ground, 0x80, 0xff, runes, ground)

	on(escape, 0x20, 0x2f, collect, escInter)
	on(escape, 0x30, 0x7e, escDispatch, ground)
	on(escape, '[', '[', none, csiEntry)
	on(escape, ']', ']', oscStart, oscString)
	on(escape, 'P', 'P', oscStart, dcsString)
	for _, b := range []int{'X', '^', '_'} {
		on(escape, b, b, none, strIgnore)
	}
	on(escInter, 0x20, 0x2f, collect, escInter)
	on(escInter, 0x30, 0x7e, escDispatch, ground)

	on(csiEntry, 0x20, 0x2f, collect, csiInter)
	on(csiEntry, 0x30, 0x3b, param, csiParam)
	on(csiEntry, 0x3c, 0x3f, collect, csiParam)
	on(csiEntry, 0x40, 0x7e, csiDispatch, ground)
	on(csiParam, 0x20, 0x2f, collect, csiInter)
	on(csiParam, 0x30, 0x3b, param, csiParam)
	on(csiParam, 0x3c, 0x3f, none, csiIgnore)
	on(csiParam, 0x40, 0x7e, csiDispatch, ground)
	on(csiInter, 0x20, 0x2f, collect, csiInter)
	on(csiInter, 0x30, 0x3f, none, csiIgnore)
	on(csiInter, 0x40, 0x7e, csiDispatch, ground)
	on(csiIgnore, 0x40, 0x7e, none, ground)

	on(oscString, 0x00, 0x17, oscPut, oscString)
	on(oscString, 0x19, 0x19, oscPut, oscString)
	on(oscString, 0x1c, 0xff, oscPut, oscString)
	on(oscString, 0x07, 0x07, oscEnd, ground)
	on(oscString, 0x1b, 0x1b, oscEsc, escape)
	on(dcsString, 0x20, 0x7e, dcsPut, dcsString)
	on(dcsString, 0x1b, 0x1b, dcsEsc, escape)
	return t
}()

// Feed parses p through the state table, a run of printable ASCII and a rune
// past it at a time in ground; a sequence or a rune cut at p's end goes on with
// the next call's bytes
func (v *VT) Feed(p []byte) {
	for i := 0; i < len(p); {
		if v.need > 0 {
			i += v.utf8(p[i:])
			continue
		}
		b := p[i]
		t := table[v.state][b]
		v.state = t & 15
		switch t >> 4 {
		case plain:
			n := printable(p[i:])
			if v.g[v.gl] == ascii {
				text(v, p[i:i+n])
			} else {
				v.translated(p[i : i+n])
			}
			i += n
			continue
		case runes:
			i += v.utf8(p[i:])
			continue
		case execute:
			v.control(b)
		case clearSeq:
			v.clearSeq()
		case collect:
			v.collect(b)
		case param:
			i += v.param(p[i:])
			continue
		case escDispatch:
			v.escDispatch(b)
		case csiDispatch:
			v.csiDispatch(b)
		case oscStart:
			v.osc, v.long = v.osc[:0], false
		case oscPut:
			i += v.gather(p[i:])
			continue
		case oscEnd:
			v.oscEnd("\a")
		case oscEsc:
			v.oscEnd("\x1b\\")
			v.clearSeq()
		case dcsPut:
			if v.osc = append(v.osc, b); len(v.osc) == dcsMax {
				v.state = strIgnore // no DCS a core answers is so long
			}
		case dcsEsc:
			v.dcsEnd()
			v.clearSeq()
		}
		i++
	}
}

// gather keeps the run of an OSC's bytes that p starts with, as far as those are kept, and returns
// its length. A control character is passed over, but in a line of an editor's, which is none by that.
func (v *VT) gather(p []byte) int {
	if p[0] < ' ' && !bytes.HasPrefix(v.osc, editing) {
		return 1
	}
	n := 1
	for n < len(p) && p[n] >= ' ' {
		n++
	}
	k := min(n, max(stringMax-len(v.osc), 0))
	if v.osc = append(v.osc, p[:k]...); k < n { // what it is shows by now
		more := min(n-k, max(v.longest()-len(v.osc), 0))
		v.osc = append(v.osc, p[k:k+more]...)
		v.long = v.long || k+more < n
	}
	return n
}

// printable is how many bytes p starts with that are printable ASCII, from a
// space to a tilde: eight at a time, where a byte below a space borrows into
// its top bit, one past a tilde carries into it, and one past ASCII has it set
func printable(p []byte) int {
	i := 0
	for ; i+8 <= len(p); i += 8 {
		w := binary.LittleEndian.Uint64(p[i:])
		if m := ((w - 0x2020202020202020) | (w + 0x0101010101010101) | w) & 0x8080808080808080; m != 0 {
			return i + bits.TrailingZeros64(m)>>3
		}
	}
	for i < len(p) && p[i]-' ' < 0x7f-' ' {
		i++
	}
	return i
}

// utf8 writes the runes past ASCII p starts with, those of one column a run at a
// time and one of none into the cell before it, and returns the bytes it read. A
// rune cut at p's end is held for the next bytes; bytes that make no rune are
// U+FFFD, one for each most bytes that could start one.
func (v *VT) utf8(p []byte) int {
	i, k := 0, 0
	if len(v.names) != 0 && (v.nowrap || v.cols < 2) {
		// One at a time: a rune written over the last column, or in none, leaves the cursor
		// behind the cell it was, and one that ends in a joiner takes the next rune too
		n := v.need
		if n == 0 {
			_, n = utf8.DecodeRune(p)
		}
		p = p[:min(n, len(p))]
	}
	if len(v.names) != 0 && v.need == 0 {
		i = v.goesOn(p)
	}
	for i < len(p) {
		r, b := utf8.RuneError, p[i]
		switch {
		case v.need > 0 && (b < v.lo || b > v.hi):
			v.need = 0 // b is read again, as a rune's first byte
		case v.need > 0:
			v.cp, v.lo, v.hi = v.cp<<6|rune(b&0x3f), 0x80, 0xbf
			i++
			if v.need--; v.need > 0 {
				continue
			}
			if r = v.cp; len(v.names) != 0 && width(r) != 0 {
				text(v, v.buf[:k])
				if k = 0; v.joins() && v.join(r) {
					continue
				}
			}
		case b < 0x80:
			text(v, v.buf[:k])
			return i
		default:
			var n int
			if r, n = utf8.DecodeRune(p[i:]); n == 1 {
				if v.need, v.lo, v.hi, v.cp = lead(b); v.need > 0 {
					i++
					continue
				}
			}
			i += n
		}
		switch width(r) {
		case 1:
			v.buf[k] = r
			if k++; k == len(v.buf) {
				text(v, v.buf[:k])
				k = 0
			}
		case 2:
			if k > 0 {
				text(v, v.buf[:k])
				k = 0
			}
			v.wide(r)
		default:
			text(v, v.buf[:k])
			k = 0
			if joined := v.join(r); !joined && toned(r) {
				v.wide(r)
			} else if joined && (v.nowrap || v.cols < 2) {
				return i // for the runes behind it to be read so
			} else if joined && r == joiner {
				i += v.goesOn(p[i:])
			}
		}
	}
	text(v, v.buf[:k])
	return i
}

// lead is what a rune's first byte b, of a rune cut short or none, leaves to
// read: the bytes it needs, the range the next lies in and the bits so far
func lead(b byte) (need int, lo, hi byte, cp rune) {
	switch {
	case b >= 0xc2 && b <= 0xdf:
		return 1, 0x80, 0xbf, rune(b & 0x1f)
	case b == 0xe0:
		return 2, 0xa0, 0xbf, 0
	case b == 0xed:
		return 2, 0x80, 0x9f, rune(b & 0x0f)
	case b >= 0xe1 && b <= 0xef:
		return 2, 0x80, 0xbf, rune(b & 0x0f)
	case b == 0xf0:
		return 3, 0x90, 0xbf, 0
	case b == 0xf4:
		return 3, 0x80, 0x8f, 4
	case b >= 0xf1 && b <= 0xf3:
		return 3, 0x80, 0xbf, rune(b & 0x07)
	}
	return 0, 0, 0, 0
}

// control acts on a C0 control
func (v *VT) control(b byte) {
	switch b {
	case 0x07:
		v.bells++
	case 0x08:
		v.back(1)
	case 0x09:
		v.tab(1)
	case 0x0a, 0x0b, 0x0c:
		v.lineFeed()
		if v.newline {
			v.carriageReturn()
		}
	case 0x0d:
		v.carriageReturn()
	case 0x0e:
		v.gl = 1
	case 0x0f:
		v.gl = 0
	}
}

func (v *VT) clearSeq() {
	v.marker, v.inter, v.drop, v.n, v.colons, v.params[0] = 0, 0, false, 0, 0, 0
}

func (v *VT) collect(b byte) {
	switch {
	case b >= 0x3c:
		v.marker = b
	case v.inter == 0:
		v.inter = b
	default:
		v.inter = 0xff
	}
}

// param gathers the run of parameter bytes p starts with, digits and the
// separators between parameters and their parts, and returns its length
func (v *VT) param(p []byte) int {
	if v.n == 0 {
		v.n, v.params[0] = 1, 0
	}
	acc, i := v.params[v.n-1], 0
	for ; i < len(p); i++ {
		switch b := p[i]; {
		case b-'0' <= 9:
			acc = min(acc*10+int32(b-'0'), paramCap)
		case b != ';' && b != ':':
			v.params[v.n-1] = acc
			return i
		case v.n == paramMax:
			v.drop = true
		default:
			if v.params[v.n-1], acc = acc, 0; b == ':' {
				v.colons |= 1 << v.n
			}
			v.n++
		}
	}
	v.params[v.n-1] = acc
	return i
}

// arg is parameter i, or def where it is absent or zero
func (v *VT) arg(i int, def int) int {
	if i < v.n && v.params[i] != 0 {
		return int(v.params[i])
	}
	return def
}

// parts is how many parameters after parameter i are parts of it
func (v *VT) parts(i int) int { return bits.TrailingZeros32(^(v.colons >> (i + 1))) }

// Character sets, by what designates them: each maps a byte from a space to a
// tilde to the rune it shows
const (
	ascii    uint8 = iota
	graphics       // DEC's special graphics, lines and boxes: 0
	british        // the UK set, a pound sign for #: A
)

var sets = func() (s [3][0x7f - ' ']rune) {
	for i := range s {
		for b := range s[i] {
			s[i][b] = rune(' ' + b)
		}
	}
	copy(s[graphics]['_'-' ':], []rune("\u00a0◆▒␉␌␍␊°±␤␋┘┐┌└┼⎺⎻─⎼⎽├┤┴┬│≤≥π≠£·"))
	s[british]['#'-' '] = '£'
	return s
}()

func (v *VT) escDispatch(b byte) {
	switch v.inter {
	case 0:
		switch b {
		case '6':
			if v.inside() && v.x == v.lft {
				v.shiftColumns(v.lft, 1)
			} else {
				v.back(1)
			}
		case '7':
			v.save()
		case '8':
			v.restore()
		case '9':
			if v.x == v.rgt-1 {
				v.shiftColumns(v.lft, -1)
			} else {
				v.moveTo(min(v.x+1, v.end()-1), v.y)
			}
		case 'D':
			v.lineFeed()
		case 'E':
			v.lineFeed()
			v.carriageReturn()
		case 'H':
			v.tabs[v.x>>6] |= 1 << (v.x & 63)
		case 'M':
			v.reverseIndex()
		case 'V', 'W':
			v.guard, v.shield = b == 'V', v.shield || b == 'V'
			v.mix()
		case 'c':
			v.fullReset()
		case '=':
			v.modes |= core.ModeAppKeypad
		case '>':
			v.modes &^= core.ModeAppKeypad
		}
	case '#':
		if b == '8' {
			v.align()
		}
	case '(', ')':
		v.g[v.inter-'('] = ascii
		if b == '0' {
			v.g[v.inter-'('] = graphics
		} else if b == 'A' {
			v.g[v.inter-'('] = british
		}
	}
}

// csiDispatch acts on a CSI sequence. One of more parameters than paramMax is no
// sequence a core takes, and a part of a parameter is SGR's alone.
func (v *VT) csiDispatch(b byte) {
	if v.drop || v.colons != 0 && b != 'm' {
		return
	}
	switch {
	case v.marker == '?' && v.inter == 0:
		v.private(b)
		return
	case v.marker != 0 && b == 'u':
		v.keyFlags()
		return
	case v.inter == '$' && b == 'p' && (v.marker == 0 || v.marker == '?'):
		v.reportMode(v.arg(0, 0), v.marker == '?')
		return
	case v.marker == '>' && v.inter == 0 && v.arg(0, 0) == 0 && (b == 'c' || b == 'q'):
		v.identify(b)
		return
	case v.marker != 0:
		return
	case v.inter != 0:
		v.intermediate(b)
		return
	}
	n := v.arg(0, 1)
	switch b {
	case '@':
		v.insertCells(v.y, v.x, n)
		v.wrapNext = false
	case 'A':
		v.up(n)
	case 'B':
		v.down(n)
	case 'C':
		v.moveTo(min(v.x+n, v.end()-1), v.y)
	case 'D':
		v.back(n)
	case 'E':
		v.down(n)
		v.carriageReturn()
	case 'F':
		v.up(n)
		v.carriageReturn()
	case 'G', '`':
		_, y := v.at()
		v.place(n-1, y)
	case 'H', 'f':
		v.place(v.arg(1, 1)-1, n-1)
	case 'I':
		v.tab(n)
	case 'J':
		v.eraseDisplay(v.arg(0, 0), false)
	case 'K':
		v.eraseLine(v.arg(0, 0), false)
	case 'L', 'M':
		if v.y < v.top || v.y > v.bot || !v.inside() {
			return
		}
		if b == 'L' {
			v.scrollDown(v.y, v.bot, n)
		} else {
			v.scrollUp(v.y, v.bot, n, false)
		}
		v.x, v.wrapNext = v.lft, false
	case 'P':
		v.deleteCells(v.y, v.x, n)
		v.wrapNext = false
	case 'S':
		v.scrollUp(v.top, v.bot, n, true)
	case 'T':
		if v.n <= 1 {
			v.scrollDown(v.top, v.bot, n)
		}
	case 'X':
		v.wipe(v.y, v.x, min(v.x+n, v.cols), false)
		v.wrapNext = false
	case 'Z':
		v.backTab(n)
	case 'a':
		x, y := v.at()
		v.place(x+n, y)
	case 'b':
		v.repeat(n)
	case 'c':
		if v.arg(0, 0) == 0 {
			v.attributes()
		}
	case 'd':
		x, _ := v.at()
		v.place(x, n-1)
	case 'e':
		x, y := v.at()
		v.place(x, y+n)
	case 'g':
		switch v.arg(0, 0) {
		case 0:
			v.tabs[v.x>>6] &^= 1 << (v.x & 63)
		case 3:
			clear(v.tabs)
		}
	case 'h', 'l':
		for i := range max(v.n, 1) {
			switch v.params[i] {
			case 4:
				v.insert = b == 'h'
			case 20:
				v.newline = b == 'h'
			}
		}
	case 'm':
		v.sgr()
	case 'n':
		switch at := len(v.replies); v.arg(0, 0) {
		case 5:
			v.reply(at, "\x1b[0n")
		case 6:
			x, y := v.at()
			v.replies = append(v.replies, "\x1b["...)
			v.numbers(y+1, x+1)
			v.reply(at, "R")
		}
	case 'r':
		if top, bot := n-1, min(v.arg(1, v.rows), v.rows)-1; top < bot {
			v.top, v.bot = top, bot
			v.place(0, 0)
		}
	case 's':
		if !v.sides {
			v.save()
		} else if lft, rgt := n-1, min(v.arg(1, v.cols), v.cols); lft < rgt-1 {
			v.lft, v.rgt = lft, rgt
			v.place(0, 0)
		}
	case 'u':
		v.restore()
	}
}

// private acts on a CSI sequence with a question mark and no intermediate
func (v *VT) private(b byte) {
	switch b {
	case 'h', 'l':
		for i := range max(v.n, 1) {
			v.mode(int(v.params[i]), b == 'h')
		}
	case 's', 'r':
		for i := range max(v.n, 1) {
			v.keepMode(int(v.params[i]), b == 's')
		}
	case 'J':
		v.eraseDisplay(v.arg(0, 0), true)
	case 'K':
		v.eraseLine(v.arg(0, 0), true)
	case 'n':
		v.reportDevice(v.arg(0, 0))
	case 'u':
		v.keyFlags()
	}
}

// intermediate acts on a CSI sequence with an intermediate and no marker
func (v *VT) intermediate(b byte) {
	switch string([]byte{v.inter, b}) {
	case " q":
		if n := v.arg(0, 0); n <= 6 {
			v.shape[v.alt] = uint8(n)
		}
	case "!p":
		v.softReset()
	case "'}":
		v.shiftColumns(v.x, v.arg(0, 1))
	case "'~":
		v.shiftColumns(v.x, -v.arg(0, 1))
	case "\"q":
		switch v.shield = false; v.arg(0, 0) {
		case 0, 2:
			v.guard = false
		case 1:
			v.guard = true
		}
		v.mix()
	case "*x":
		if n := v.arg(0, 0); n <= 2 {
			v.extent = uint8(n)
		}
	case "$v":
		v.copyArea()
	case "$x":
		v.fillArea()
	case "$z", "${":
		v.eraseArea(b == '{')
	case "$r", "$t":
		v.markArea(b == 't')
	case "#|":
		v.reportStyle()
	}
}

// within is margin where in holds, else edge
func (v *VT) within(margin, edge int, in bool) int {
	if in {
		return margin
	}
	return edge
}

// place moves the cursor to column x and row y as programs count them: from the
// margins and no further than them in origin mode
func (v *VT) place(x, y int) {
	if v.origin {
		v.moveTo(min(v.lft+x, v.rgt-1), min(v.top+y, v.bot))
	} else {
		v.moveTo(min(x, v.cols-1), min(y, v.rows-1))
	}
}

// at is the cursor's column and row as programs count them
func (v *VT) at() (x, y int) {
	if v.origin {
		return max(v.x-v.lft, 0), max(v.y-v.top, 0)
	}
	return v.x, v.y
}

func (v *VT) moveTo(x, y int) { v.x, v.y, v.wrapNext = x, y, false }

// privateModes are the private modes a core takes, by number: each a bit of
// core.Mode, or set and on where it is more, which DECRQM and XTSAVE read
var privateModes = [...]struct {
	p   int
	bit core.Mode
	set func(v *VT, on bool)
	on  func(v *VT) bool
}{
	{p: 1, bit: core.ModeAppCursor}, {p: 25, bit: core.ModeCursorVisible}, {p: 66, bit: core.ModeAppKeypad},
	{p: 1000, bit: core.ModeMouseClick}, {p: 1002, bit: core.ModeMouseDrag}, {p: 1003, bit: core.ModeMouseMotion},
	{p: 1004, bit: core.ModeFocusReports}, {p: 1006, bit: core.ModeMouseSGR}, {p: 2004, bit: core.ModeBracketedPaste},
	{p: 2026, bit: core.ModeSynchronized}, {p: 5, bit: core.ModeReverseScreen},
	{p: 6, set: func(v *VT, on bool) { v.origin = on; v.place(0, 0) }, on: func(v *VT) bool { return v.origin }},
	{p: 7, set: func(v *VT, on bool) { v.nowrap, v.wrapNext = !on, false }, on: func(v *VT) bool { return !v.nowrap }},
	{p: 45, set: func(v *VT, on bool) { v.rewrap = on }, on: func(v *VT) bool { return v.rewrap }},
	{p: 69, set: func(v *VT, on bool) {
		if v.sides = on; !on {
			v.lft, v.rgt = 0, v.cols
		}
	}, on: func(v *VT) bool { return v.sides }},
	{p: 1045, set: func(v *VT, on bool) { v.rewrapTo = on }, on: func(v *VT) bool { return v.rewrapTo }},
	{p: 2031, set: func(v *VT, on bool) { v.notices = on }, on: func(v *VT) bool { return v.notices }},
	{p: 47, set: (*VT).show, on: shown},
	{p: 1047, set: func(v *VT, on bool) {
		if !on && v.alt == 1 {
			v.eraseRows(0, v.rows-1)
		}
		v.show(on)
	}, on: shown},
	{p: 1049, set: func(v *VT, on bool) {
		if on {
			if v.save(); v.alt == 0 {
				v.show(true)
				v.eraseRows(0, v.rows-1)
			}
		} else {
			v.show(false)
			v.restore()
		}
	}, on: shown},
	{p: 1048, set: func(v *VT, on bool) {
		if on {
			v.save()
		} else {
			v.restore()
		}
	}},
}

func shown(v *VT) bool { return v.alt == 1 }

// findMode is private mode p's place among privateModes, -1 for none
func findMode(p int) int {
	for i := range privateModes {
		if privateModes[i].p == p {
			return i
		}
	}
	return -1
}

// mode turns a private mode on or off
func (v *VT) mode(p int, on bool) {
	i := findMode(p)
	if i < 0 {
		return
	}
	switch m := &privateModes[i]; {
	case m.set != nil:
		m.set(v, on)
	case on:
		v.modes |= m.bit
	default:
		v.modes &^= m.bit
	}
}

// isOn is whether private mode i of privateModes is on
func (v *VT) isOn(i int) bool {
	if m := &privateModes[i]; m.on != nil {
		return m.on(v)
	} else {
		return v.modes&m.bit != 0
	}
}

// keepMode keeps private mode p as it is (XTSAVE), or puts it back as it was
// last kept (XTRESTORE), off where it never was: 1048's is the cursor, and the
// alternate screen's go back with no cursor
func (v *VT) keepMode(p int, keep bool) {
	i := findMode(p)
	switch {
	case i < 0:
	case p == 1048:
		v.mode(p, keep)
	case keep:
		v.kept &^= 1 << i
		if v.isOn(i) {
			v.kept |= 1 << i
		}
	case p == 1049:
		v.show(v.kept>>i&1 != 0)
	default:
		v.mode(p, v.kept>>i&1 != 0)
	}
}

// ansiOff are the ANSI modes no terminal turns on, a bit each: 1 to 3, 5, 7, 10,
// 11 and 13 to 19
const ansiOff = 0b1111_1110_1100_1010_1110

// reportMode answers DECRQM for mode p, a private one or not: 1 where it is on,
// 2 off, 3 always on, 4 always off and 0 for one a core does not take
func (v *VT) reportMode(p int, private bool) {
	on, state := false, 2
	switch i := findMode(p); {
	case private && i >= 0 && p != 1048:
		on = v.isOn(i)
	case !private && p == 4:
		on = v.insert
	case !private && p == 20:
		on = v.newline
	case !private && p == 12: // SRM: what is typed is never echoed here
		state = 3
	case !private && ansiOff>>p&1 != 0:
		state = 4
	default:
		state = 0
	}
	if on {
		state = 1
	}
	at := len(v.replies)
	v.replies = append(v.replies, "\x1b["...)
	if private {
		v.replies = append(v.replies, '?')
	}
	v.numbers(p, state)
	v.reply(at, "$y")
}

// keyFlags pushes (>), pops (<), sets (=) or reports (?) the key protocol's
// flags, on the stack of the screen shown
func (v *VT) keyFlags() {
	keys, depth := &v.keys[v.alt], &v.depth[v.alt]
	top := &keys[*depth-1]
	switch v.marker {
	case '?':
		at := len(v.replies)
		v.replies = strconv.AppendInt(append(v.replies, "\x1b[?"...), int64(*top), 10)
		v.reply(at, "u")
	case '>':
		if *depth < len(keys) {
			keys[*depth] = uint8(v.arg(0, 0) & 31)
			*depth++
		}
	case '<':
		if n := v.arg(0, 1); n < *depth {
			*depth -= n
		} else {
			keys[0], *depth = 0, 1
		}
	case '=':
		switch flags := uint8(v.arg(0, 0) & 31); v.arg(1, 1) {
		case 1:
			*top = flags
		case 2:
			*top |= flags
		case 3:
			*top &^= flags
		}
	}
}

// sgrAttrs are the attributes each SGR parameter turns on and off: 4 a single
// underline, 21 a double, 22 neither bold nor dim
var sgrAttrs = [...]struct{ on, off terminal.Attr }{
	1: {on: terminal.AttrBold}, 2: {on: terminal.AttrDim}, 3: {on: terminal.AttrItalic},
	4: {on: terminal.AttrUnderline, off: terminal.AttrUnderlineShape}, 5: {on: terminal.AttrBlink},
	6: {on: terminal.AttrBlink}, 7: {on: terminal.AttrReverse}, 9: {on: terminal.AttrStrikethrough},
	21: {on: terminal.AttrUnderlineDouble, off: terminal.AttrUnderlineShape}, 22: {off: terminal.AttrBold | terminal.AttrDim},
	23: {off: terminal.AttrItalic}, 24: {off: terminal.AttrUnderline | terminal.AttrUnderlineShape},
	25: {off: terminal.AttrBlink}, 27: {off: terminal.AttrReverse}, 29: {off: terminal.AttrStrikethrough},
}

// shapes are an underline's by 4's part: none, single, double, curly, dotted, and
// dashed drawn dotted
var shapes = [...]terminal.Attr{0, terminal.AttrUnderline, terminal.AttrUnderlineDouble, terminal.AttrUnderlineCurly,
	terminal.AttrUnderlineDotted, terminal.AttrUnderlineDotted}

// sgr sets the pen from an SGR's parameters, and the ink's underline color
func (v *VT) sgr() {
	for i := 0; i < max(v.n, 1); i++ {
		p, parts := int(v.params[i]), v.parts(i)
		switch {
		case p == 0:
			v.pen = core.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
			v.ink.Under, v.ink.Kind = color.RGB{}, core.UnderText
		case p == 4 && parts > 0:
			v.pen.Attrs = v.pen.Attrs&^(terminal.AttrUnderline|terminal.AttrUnderlineShape) | shapes[min(v.params[i+1], 5)]
		case p < len(sgrAttrs) && sgrAttrs[p].on|sgrAttrs[p].off != 0:
			v.pen.Attrs = v.pen.Attrs&^sgrAttrs[p].off | sgrAttrs[p].on
		case p >= 30 && p <= 37, p >= 90 && p <= 97:
			v.pen.Fg, v.pen.Attrs = palette(p-30), v.pen.Attrs&^terminal.AttrFgColor|terminal.AttrFg256
		case p >= 40 && p <= 47, p >= 100 && p <= 107:
			v.pen.Bg, v.pen.Attrs = palette(p-40), v.pen.Attrs&^terminal.AttrBgColor|terminal.AttrBg256
		case p == 39:
			v.pen.Fg, v.pen.Attrs = color.RGB{}, v.pen.Attrs&^terminal.AttrFgColor|terminal.AttrFgDefault
		case p == 49:
			v.pen.Bg, v.pen.Attrs = color.RGB{}, v.pen.Attrs&^terminal.AttrBgColor|terminal.AttrBgDefault
		case p == 59:
			v.ink.Under, v.ink.Kind = color.RGB{}, core.UnderText
		case p == 38 || p == 48 || p == 58:
			c, indexed, ok, used := v.color(i+1, parts)
			if i += used; !ok {
				continue
			}
			switch {
			case p == 38:
				v.pen.Fg, v.pen.Attrs = c, v.pen.Attrs&^terminal.AttrFgColor
				if indexed {
					v.pen.Attrs |= terminal.AttrFg256
				}
			case p == 48:
				v.pen.Bg, v.pen.Attrs = c, v.pen.Attrs&^terminal.AttrBgColor
				if indexed {
					v.pen.Attrs |= terminal.AttrBg256
				}
			case indexed:
				v.ink.Under, v.ink.Kind = c, core.UnderIndex
			default:
				v.ink.Under, v.ink.Kind = c, core.UnderRGB
			}
			continue
		case p == 8: // concealed: the pen has a rune
			v.pen.Rune = 1
			v.mix()
		case p == 28:
			v.pen.Rune = 0
			v.mix()
		}
		i += parts
	}
	if v.inked || !dry(&v.ink) {
		v.mix() // what a cell takes moves with the pen only where there is ink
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

// color reads what follows 38, 48 or 58 from parameter i on: 5 and an index, or
// 2 and red, green and blue, as parts of it (2's maybe after a color space) or
// as parameters of their own. ok is false where they name no color, and used
// is how many they are.
func (v *VT) color(i, parts int) (c color.RGB, indexed, ok bool, used int) {
	p := v.params[min(i, v.n):v.n]
	if parts > 0 {
		p, used = p[:parts], parts
	}
	switch {
	case len(p) >= 2 && p[0] == 5:
		if parts == 0 {
			used = 2
		}
		return color.RGB{R: uint8(p[1])}, true, p[1] <= 255, used
	case len(p) >= 4 && p[0] == 2:
		rgb := p[1:4]
		if parts >= 5 {
			rgb = p[2:5]
		}
		if parts == 0 {
			used = 4
		}
		return color.RGB{R: uint8(rgb[0]), G: uint8(rgb[1]), B: uint8(rgb[2])}, false, rgb[0]|rgb[1]|rgb[2] <= 255, used
	case parts == 0:
		used = min(len(p), 1)
	}
	return c, false, false, used
}
