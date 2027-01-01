package client

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// sheet is every command listed with its keys, for the user to look one up or run it
type sheet struct {
	tables []config.Table
	undo   []config.Rebound // what was changed since it was opened, the last at the end
	typed  string           // what they are narrowed to
	rows   []config.Binding // those shown
	hints  [3]string        // what the foot says of the keys over a command, and over a feature that is off and on
	later  bool             // what the settings have of sessions is not read by the server yet
}

// What the strip says as a line is chosen that no command is run by from there
const itsPlaceAlone = "only a key pressed at its own place does that: "

// listKeys lists the keys, the first of them chosen
func (c *client) listKeys(*session) {
	c.list, c.owed = &listing{sheet: &sheet{}}, true
	c.list.view.Title, c.list.view.Sheet = "keys", &view.Sheet{}
	c.resheet(c.list)
}

// welcomes says over the first start how alterm is controlled, until a key, which does what it does ever, or a press
func (c *client) welcomes() {
	lines := []string{"Most controls are [prefix] + <key>, pressed in sequence.", "The prefix is the " + c.prefix + " key.",
		"Full list of keys and controls: press and release " + c.prefix + ", then press "}
	switch by := c.keyOf(config.CommandKeys); {
	case by[1] == "":
		return
	case by[0] == "":
		lines = []string{"Full list of keys and controls: press " + named(c.cfg.Keys[config.Alone][config.CommandKeys][0]) + "."}
	default:
		lines[2] += by[1]
	}
	c.list, c.owed = &listing{first: true, view: view.List{Title: "alterm", Lines: lines, Hint: "any key closes this", Selected: -1}}, true
}

// welcomed takes that away
func (c *client) welcomed(ev terminal.Event) {
	press := ev.Action == terminal.KeyPress && !terminal.LoneKey(ev.Key)
	if ev.Type == terminal.EventMouse {
		press = ev.MouseAction == terminal.MouseActionPress
	}
	if c.list != nil && c.list.first && press {
		c.list, c.owed = nil, true
	}
}

// resheet has the list of the keys be of those there are by now, narrowed as it was and with the same one chosen
func (c *client) resheet(l *listing) {
	s, to := l.sheet, l.view.Sheet
	whole := c.whole()
	s.tables, s.later, to.Notes, to.Of = whole.Tables(c.chorded, c.remains), c.unread != 0, []string{c.wayPast()}, 0
	for _, t := range s.tables {
		to.Of += len(t.Rows)
	}
	choose, leave := c.untypedKey(config.CommandListChoose), does{c.untypedKey(config.CommandListLeave), "close"}
	s.hints = [...]string{hint(does{choose, "run"}, does{c.untypedKey(config.CommandListChange), "change"}, leave), hint(does{choose, "turn on"}, leave), hint(does{choose, "turn off"}, leave)}
	if c.plain {
		to.Notes = append(to.Notes, fmt.Sprintf("%s, and the keys behind it, go to the program: groups, tabs and panes are off.", c.leads))
	} else if c.cfg.Prefix != (config.Chord{}) {
		to.Notes = append(to.Notes, fmt.Sprintf("%s c: press %[1]s, let go, then c. The settings write %[1]s as prefix.", c.prefix))
	}
	typed := s.typed
	s.narrows(&l.view, "")
	to.Fit()
	if typed != "" {
		s.narrows(&l.view, typed)
	}
}

// wayPast says how a program gets a key that is alterm's: the one that opens this list, where one pressed alone does. With no
// key for that, it is the row that the list opens at.
func (c *client) wayPast() string {
	which, more := "a key", "that key, whatever it does here"
	if opens := c.cfg.Keys[config.Alone][config.CommandKeys]; len(opens) > 0 && c.chorded {
		which = named(opens[0])
		more = which + ", or whichever key you press"
	}
	if by := c.keyOf(config.CommandPass); by != [2]string{} {
		return fmt.Sprintf("%s%s, then %s: the program gets %s.", by[0], by[1], which, more)
	}
	return fmt.Sprintf("%s here, then %s: the program gets %s.", named(c.untypedKey(config.CommandListChoose)), which, more)
}

// untypedKey is the first key that a command has over a list and that types nothing, as a sheet looks for what is typed
func (c *client) untypedKey(cmd config.Command) (k config.Chord) {
	if keys := c.cfg.Keys[config.OverList][cmd]; slices.ContainsFunc(keys, func(k config.Chord) bool { return !k.Types() }) {
		k = keys[slices.IndexFunc(keys, func(k config.Chord) bool { return !k.Types() })]
	}
	return k
}

// narrows has l show those that have each word typed, in what they do, their name, a key or their table, and the one
// chosen stay so where it is among them, or else be the first command: a feature is turned off by who goes to it alone
func (s *sheet) narrows(l *view.List, typed string) {
	was := ""
	if l.Selected < len(s.rows) {
		was = s.rows[l.Selected].Name
	}
	to := l.Sheet
	s.typed, s.rows, l.Selected = typed, nil, -1
	first := 0
	to.Typed, to.Words, to.Parts = typed, strings.Fields(strings.ToLower(typed)), nil
	for _, t := range s.tables {
		part := view.Part{Name: t.Name, Says: t.Says}
		for _, b := range t.Rows {
			row, has := view.SheetRow{Says: b.Says, Name: b.Name, Switch: b.Switch != 0, On: b.On}, t.Name+" "+t.Says+" "+b.Says+" "+b.Name
			for _, k := range b.Keys {
				of := shownKey(k)
				row.Keys, has = append(row.Keys, of), has+" "+of[0]+of[1]
			}
			has = strings.ToLower(has)
			all := true
			for _, word := range to.Words {
				all = all && strings.Contains(has, word)
			}
			if !all {
				continue
			}
			if b.Name == was {
				l.Selected = len(s.rows)
			}
			if b.Switch != 0 {
				first = len(s.rows) + 1
			}
			part.Rows, s.rows = append(part.Rows, row), append(s.rows, b)
		}
		if len(part.Rows) > 0 {
			to.Parts = append(to.Parts, part)
		}
	}
	if l.Selected < 0 && first < len(s.rows) {
		l.Selected = first
	}
	l.Selected = max(l.Selected, 0)
	s.tells(l)
}

// tells has the last row say what the settings have for the one chosen, and the foot what the keys do to that
func (s *sheet) tells(l *view.List) {
	l.Sheet.Foot, l.Hint = "", s.hints[0]
	if l.Selected >= len(s.rows) {
		return
	}
	b := &s.rows[l.Selected]
	if l.Sheet.Foot = "in the settings: " + b.Set; b.Switch != 0 {
		if l.Hint = s.hints[1]; b.On {
			l.Hint = s.hints[2]
		}
		if s.later && b.Switch == config.FeatureSessions {
			l.Sheet.Foot += ", at the server's next start"
		}
	}
}

// shownKey is a key as it is shown: what leads it, and the last of its chords
func shownKey(k config.Stroke) (is [2]string) {
	for _, chord := range k.Chords[:len(k.Chords)-1] {
		is[0] += typedAs(chord) + " "
	}
	is[1] = typedAs(k.Chords[len(k.Chords)-1])
	return is
}

// pressed takes a key over the sheet, where one that types is of the text looked for, and reports whether it was that:
// any other is a list's. The one that leaves takes that text away first.
func (s *sheet) pressed(c *client, l *listing, ev terminal.Event, cmd config.Command, bound bool) bool {
	erase, erases := c.cfg.Keys[config.OverText].Command(ev)
	typed := s.typed
	switch text := typesOf(ev); {
	case text != "":
		if typed += text; strings.TrimSpace(typed) == "" {
			typed = ""
		}
	case erases && erase == config.CommandTextErase:
		_, n := utf8.DecodeLastRuneInString(typed)
		typed = typed[:len(typed)-n]
	case bound && cmd == config.CommandListLeave && typed != "":
		typed = ""
	default:
		return false
	}
	s.narrows(&l.view, typed)
	c.owed = true
	return true
}

// runs does what is chosen of the sheet
func (s *sheet) runs(c *client, l *listing) {
	if l.view.Selected >= len(s.rows) {
		return
	}
	b := s.rows[l.view.Selected]
	if b.Name == config.PrefixName || b.Switch != 0 { // which does nothing but lead, and is turned on or off
		c.changes(l)
		return
	} else if b.Does == config.None {
		c.message = itsPlaceAlone + b.Name
		return
	}
	c.list = nil
	c.command(c.focus, b.Does)
}
