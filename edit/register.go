package edit

import "strings"

// Registers are the texts that were copied and deleted, for every buffer: by their names, the unnamed one the
// last written
type Registers struct {
	held map[rune]held
	last rune

	// System is whether what names no register goes by the system's clipboard, and Tell is told each text put
	// on that, '+', or on its primary selection, '*': what they hold else is told by Hold
	System bool
	Tell   func(name rune, text string)
}

// held is a register's text: whole lines, or a part of them
type held struct {
	text string
	rows bool
}

// Named reports whether r names a register
func Named(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("\"-_+*", r)
}

// Hold has a register hold a text that is not of a buffer: whole lines where it ends with one
func (rs *Registers) Hold(name rune, text string) {
	whole, rows := strings.CutSuffix(clean(text), "\n")
	rs.set(name, held{whole, rows})
}

func (rs *Registers) set(name rune, h held) {
	if rs.held == nil {
		rs.held = make(map[rune]held)
	}
	rs.held[name] = h
}

// name is the register that a command which named r, 0 for none, goes by
func (rs *Registers) name(r rune) rune {
	switch {
	case r != 0:
		return r
	case rs.System:
		return '+'
	}
	return '"'
}

// get is what a register holds
func (rs *Registers) get(name rune) (held, bool) {
	if name = rs.name(name); name == '"' {
		name = rs.last
	} else if name >= 'A' && name <= 'Z' {
		name += 'a' - 'A'
	}
	h, ok := rs.held[name]
	return h, ok
}

// write puts a text in the register named, a capital's behind what is there, and has the unnamed one be that
func (rs *Registers) write(name rune, h held) {
	if name >= 'A' && name <= 'Z' {
		name += 'a' - 'A'
		if was, ok := rs.held[name]; ok {
			switch {
			case was.rows || h.rows:
				h = held{was.text + "\n" + h.text, true}
			default:
				h.text = was.text + h.text
			}
		}
	}
	rs.last = name
	rs.set(name, h)
	if (name == '+' || name == '*') && rs.Tell != nil {
		if h.rows {
			h.text += "\n"
		}
		rs.Tell(name, h.text)
	}
}

// copied takes a text that was copied: with no register named it is 0's
func (rs *Registers) copied(name rune, h held) {
	switch name = rs.name(name); name {
	case '_':
	case '"':
		rs.write('0', h)
	default:
		rs.write(name, h)
	}
}

// deleted takes a text that was deleted: whole lines, more than one, or what a large motion passed over are 1's,
// and those from 1 on the next ones'; a smaller one with no register named is -'s
func (rs *Registers) deleted(name rune, h held, large bool) {
	if name = rs.name(name); name == '_' {
		return
	}
	named, lines := name != '"', h.rows || strings.Contains(h.text, "\n")
	if named {
		rs.write(name, h)
	}
	if large || lines {
		for r := '9'; r > '1'; r-- {
			if was, ok := rs.held[r-1]; ok {
				rs.held[r] = was
			}
		}
		rs.set('1', h)
		if !named {
			rs.last = '1'
		}
	}
	if !named && !lines {
		rs.write('-', h)
	}
}
