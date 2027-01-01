package config

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

// Line is how a shell's line at its prompt is edited: by the shell, or here by vi's keys
type Line struct {
	Vi         bool
	Commanding bool                        // it begins in command mode, else in insert mode
	Clipboard  bool                        // what names no register goes by the clipboard
	Shapes     [modes]terminal.CursorShape // the cursor's in each of edit's modes
	Keys       LineKeys                    // none where Vi is not set
}

const modes = edit.SelectingRows + 1

// lineEdits are who edits a line, and lineBegins the modes it begins in, as the settings file names them
var (
	lineEdits  = [...]string{"shell", "vi"}
	lineBegins = [...]string{"insert", "command"}
)

// LineCommand is what a key asks of a shell's line beside vi's commands
type LineCommand uint8

const (
	LineNone LineCommand = iota
	LineEnter
	LineRowNew
	LineComplete    // the shell has the line and the key, until the next key that types
	LineHistoryPrev // the shell's history, but over the line's rows
	LineHistoryNext
	LineSearch // the shell has the line and every key, until the one that leaves
	LineRedraw // the shell has the line and the key, and the line comes back
	LineInterrupt
	LineEnd // of an empty line alone
)

// Press is what keys pressed at a line ask: a thing of the line's own, a command of vi's, or a count's digit, one
// more than it is
type Press struct {
	Line  LineCommand
	Vi    edit.Command
	Digit int
}

// Keyed is keys, pressed one behind another, and what they ask
type Keyed struct {
	Keys []Chord
	Does Press
}

// LineKeys are the keys of each of the settings' tables of them, as lineTables has those
type LineKeys [len(lineTables)][]Keyed

// pressMost bounds the keys pressed one behind another
const pressMost = 4

// asked is a name of such a table and what its keys ask
type asked struct {
	name string
	does Press
}

func ofLine(c LineCommand) Press { return Press{Line: c} }
func ofVi(c edit.Command) Press  { return Press{Vi: c} }

// ownOfLine are what a line's keys ask of its own, in either mode
var ownOfLine = []asked{{"enter", ofLine(LineEnter)}, {"row_new", ofLine(LineRowNew)}, {"complete", ofLine(LineComplete)},
	{"history_prev", ofLine(LineHistoryPrev)}, {"history_next", ofLine(LineHistoryNext)}, {"search", ofLine(LineSearch)},
	{"redraw", ofLine(LineRedraw)}, {"interrupt", ofLine(LineInterrupt)}, {"eof", ofLine(LineEnd)}}

// count is the name whose keys are a count's digits, from 0 on
const count = "count"

// lineTables are the settings file's tables of a line's keys, and what each of their names asks; typed says that a
// key which types is its text there
var lineTables = [...]struct {
	in, of string
	typed  bool
	names  []asked
}{
	{"line", "insert", true, ownOfLine},
	{"line", "command", false, ownOfLine},
	{"vi", "insert", true, []asked{{"command", ofVi(edit.Leave)}, {"erase", ofVi(edit.Erase)}, {"erase_word", ofVi(edit.EraseWord)}, {"erase_line", ofVi(edit.EraseLine)},
		{"delete", ofVi(edit.DeleteNext)}, {"left", ofVi(edit.Left)}, {"right", ofVi(edit.Right)}, {"row_up", ofVi(edit.RowUp)}, {"row_down", ofVi(edit.RowDown)},
		{"word_forth", ofVi(edit.WordForth)}, {"word_back", ofVi(edit.WordBack)}, {"line_start", ofVi(edit.LineStart)}, {"line_end", ofVi(edit.LineEnd)},
		{"literal", ofVi(edit.Literal)}, {"register", ofVi(edit.RegisterPut)}}},
	{"vi", "command", false, []asked{{count, Press{Digit: 1}}, {"left", ofVi(edit.Left)}, {"right", ofVi(edit.Right)}, {"row_up", ofVi(edit.RowUp)}, {"row_down", ofVi(edit.RowDown)},
		{"word_forth", ofVi(edit.WordForth)}, {"word_back", ofVi(edit.WordBack)}, {"word_end", ofVi(edit.WordEnd)}, {"word_end_back", ofVi(edit.WordEndBack)},
		{"blank_word_forth", ofVi(edit.BlankWordForth)}, {"blank_word_back", ofVi(edit.BlankWordBack)}, {"blank_word_end", ofVi(edit.BlankWordEnd)}, {"blank_word_end_back", ofVi(edit.BlankWordEndBack)},
		{"line_start", ofVi(edit.LineStart)}, {"line_first", ofVi(edit.LineFirst)}, {"line_end", ofVi(edit.LineEnd)}, {"column", ofVi(edit.Column)}, {"top", ofVi(edit.Top)}, {"bottom", ofVi(edit.Bottom)},
		{"find_forth", ofVi(edit.FindForth)}, {"find_back", ofVi(edit.FindBack)}, {"till_forth", ofVi(edit.TillForth)}, {"till_back", ofVi(edit.TillBack)},
		{"find_again", ofVi(edit.FindAgain)}, {"find_other", ofVi(edit.FindOther)}, {"pair", ofVi(edit.Pair)},
		{"delete", ofVi(edit.Delete)}, {"change", ofVi(edit.Change)}, {"copy", ofVi(edit.Copy)}, {"lower", ofVi(edit.Lower)}, {"upper", ofVi(edit.Upper)}, {"swap_case", ofVi(edit.SwapCase)},
		{"delete_one", ofVi(edit.DeleteOne)}, {"delete_one_back", ofVi(edit.DeleteOneBack)}, {"delete_to_end", ofVi(edit.DeleteToEnd)}, {"change_to_end", ofVi(edit.ChangeToEnd)}, {"copy_to_end", ofVi(edit.CopyToEnd)},
		{"change_one", ofVi(edit.ChangeOne)}, {"change_row", ofVi(edit.ChangeRow)}, {"swap_case_one", ofVi(edit.SwapCaseOne)}, {"replace_one", ofVi(edit.ReplaceOne)}, {"replace", ofVi(edit.Replace)},
		{"put_behind", ofVi(edit.PutBehind)}, {"put_ahead", ofVi(edit.PutAhead)}, {"join", ofVi(edit.Join)}, {"undo", ofVi(edit.Undo)}, {"redo", ofVi(edit.Redo)}, {"again", ofVi(edit.Again)},
		{"register", ofVi(edit.Register)}, {"insert", ofVi(edit.Insert)}, {"insert_first", ofVi(edit.InsertFirst)}, {"append", ofVi(edit.Append)}, {"append_end", ofVi(edit.AppendEnd)},
		{"open_below", ofVi(edit.OpenBelow)}, {"open_above", ofVi(edit.OpenAbove)}, {"visual", ofVi(edit.Visual)}, {"visual_rows", ofVi(edit.VisualRows)}, {"visual_again", ofVi(edit.VisualAgain)}, {"leave", ofVi(edit.Leave)}}},
	{"vi", "visual", false, []asked{{"other_end", ofVi(edit.OtherEnd)}, {"delete", ofVi(edit.Delete)}, {"delete_rows", ofVi(edit.DeleteRows)}, {"change", ofVi(edit.Change)}, {"change_rows", ofVi(edit.ChangeRows)},
		{"copy_rows", ofVi(edit.CopyRows)}, {"lower", ofVi(edit.Lower)}, {"upper", ofVi(edit.Upper)}, {"swap_case", ofVi(edit.SwapCase)}, {"leave", ofVi(edit.Leave)}}},
	{"vi", "object", false, []asked{{"inner_word", ofVi(edit.InnerWord)}, {"around_word", ofVi(edit.AroundWord)}, {"inner_blank_word", ofVi(edit.InnerBlankWord)}, {"around_blank_word", ofVi(edit.AroundBlankWord)},
		{"inner_double_quotes", ofVi(edit.InnerDoubleQuotes)}, {"around_double_quotes", ofVi(edit.AroundDoubleQuotes)}, {"inner_single_quotes", ofVi(edit.InnerSingleQuotes)}, {"around_single_quotes", ofVi(edit.AroundSingleQuotes)},
		{"inner_back_quotes", ofVi(edit.InnerBackQuotes)}, {"around_back_quotes", ofVi(edit.AroundBackQuotes)}, {"inner_parens", ofVi(edit.InnerParens)}, {"around_parens", ofVi(edit.AroundParens)},
		{"inner_brackets", ofVi(edit.InnerBrackets)}, {"around_brackets", ofVi(edit.AroundBrackets)}, {"inner_braces", ofVi(edit.InnerBraces)}, {"around_braces", ofVi(edit.AroundBraces)},
		{"inner_angles", ofVi(edit.InnerAngles)}, {"around_angles", ofVi(edit.AroundAngles)}}},
}

// The tables by their places in lineTables, and which of them a key is looked for in, one behind another, by where
// it is pressed
const (
	lineInsert = iota
	lineCommand
	viInsert
	viCommand
	viVisual
	viObject
)

var pressedAt = [...][]int{
	edit.AtText:      {lineInsert, viInsert},
	edit.AtCommand:   {lineCommand, viCommand},
	edit.AtMotion:    {viObject, viCommand, lineCommand},
	edit.AtSelection: {viVisual, viObject, viCommand, lineCommand},
	edit.AtCharacter: {},
}

// Pressed is a key's event as the chords it may be, the one meant first
type Pressed [4]Chord

// Presses is ev as that
func Presses(ev terminal.Event) Pressed { return presses(ev) }

// String is the name of the one meant
func (p Pressed) String() string {
	for _, k := range p {
		if k != (Chord{}) {
			return k.String()
		}
	}
	return ""
}

// Asks is what keys pressed one behind another at a place ask, in the first of its tables that has them; or with
// begins, that they lead to others there yet
func (k *LineKeys) Asks(keys []Pressed, at edit.Place) (does Press, begins bool) {
	for _, i := range pressedAt[at] {
		best := -1
		for _, of := range k[i] {
			switch rank := of.fits(keys); {
			case rank < 0:
			case len(of.Keys) > len(keys):
				begins = true
			case best < 0 || rank < best:
				best, does = rank, of.Does
			}
		}
		if best >= 0 {
			return does, false
		}
		if begins {
			break
		}
	}
	return Press{}, begins
}

// fits is how far from the chord meant the keys are that k begins with, or below 0 where it does not begin so
func (k *Keyed) fits(keys []Pressed) (rank int) {
	if len(keys) > len(k.Keys) {
		return -1
	}
	for i, p := range keys {
		at := slices.Index(p[:], k.Keys[i])
		if at < 0 {
			return -1
		}
		rank += at
	}
	return rank
}

// parseKeys reads the keys that a setting has for one thing: chords with a blank between, pressed one behind another
func parseKeys(s string) (keys []Chord, err error) {
	words := strings.Fields(s)
	if len(words) == 0 && s != "" {
		words = []string{s}
	}
	if len(words) > pressMost {
		return nil, fmt.Errorf("%q is %d keys, more than %d", s, len(words), pressMost)
	}
	for _, w := range words {
		k, err := ParseChord(w)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}

// spelledKeys is keys as a setting has them
func spelledKeys(keys []Chord) string {
	words := make([]string, len(keys))
	for i, k := range keys {
		words[i] = k.String()
	}
	return strings.Join(words, " ")
}

// lineKeys binds the keys of f's tables of them: those given, a file's, and then of the defaults each that does not
// begin with one of the file's, nor one with it. As those one of the file's own is refused. Of several given the first
// is so over the next.
func (f *file) lineKeys(refuse func(key, format string, v ...any), given ...[allTables]spelled) (all LineKeys) {
	for i, t := range lineTables {
		at := len(tables) + i
		names := map[Press]string{}
		bind := func(a asked, first bool) {
			key := toml.Key{t.in, t.of, a.name}.String()
			spelled := (*f.keys()[at])[a.name]
			if a.name == count && len(spelled) != 10 && !(len(spelled) == 1 && spelled[0] == "") && len(spelled) > 0 {
				refuse(key, "it has %d keys, not one for each digit from 0 to 9", len(spelled))
				return
			}
			for n, s := range spelled {
				does := a.does
				if a.name == count {
					does.Digit += n
				}
				keys, err := parseKeys(s)
				if err == nil && len(keys) == 0 {
					continue
				}
				taken := slices.IndexFunc(all[i], func(k Keyed) bool {
					n := min(len(k.Keys), len(keys))
					return slices.Equal(k.Keys[:n], keys[:n])
				})
				switch {
				case err != nil:
					refuse(key, "%v", err)
				case t.typed && keys[0].Types():
					refuse(key, "%s types, which in a mode that types is that text", keys[0])
				case taken >= 0 && !first: // the file has it for something else
				case taken >= 0 && len(all[i][taken].Keys) == len(keys):
					refuse(key, "%s is already %s's", spelledKeys(keys), names[all[i][taken].Does])
				case taken >= 0:
					refuse(key, "%s begins as %s's key does, %s", spelledKeys(keys), names[all[i][taken].Does], spelledKeys(all[i][taken].Keys))
				default:
					all[i], names[does] = append(all[i], Keyed{keys, does}), a.name
				}
			}
		}
		for n := range len(given) + 1 {
			for _, a := range t.names {
				if giver(given, at, a.name) == n {
					bind(a, n == 0)
				}
			}
		}
		slices.SortStableFunc(all[i], func(a, b Keyed) int { // as the table has them, whoever gave them
			place := func(k Keyed) int {
				return slices.IndexFunc(t.names, func(a asked) bool { return a.name == names[k.Does] })
			}
			return cmp.Or(cmp.Compare(place(a), place(b)), cmp.Compare(a.Does.Digit, b.Does.Digit))
		})
	}
	return all
}

// giver is which of those given has a name of table i, their number where none does
func giver(given [][allTables]spelled, i int, name string) int {
	for n, of := range given {
		if _, set := of[i][name]; set {
			return n
		}
	}
	return len(given)
}

// line is the Line f spells
func (f *file) line(pick func(key, value string, names []string) int, refuse func(key, format string, v ...any), given ...[allTables]spelled) (l Line) {
	l.Vi, l.Commanding, l.Clipboard = pick("line.edit", f.Line.Edit, lineEdits[:]) == 1, pick("line.begins", f.Line.Begins, lineBegins[:]) == 1, f.Line.Clipboard
	set := &f.Line.Cursor
	for _, c := range [...]struct {
		name, shape string
		at          []edit.Mode
	}{{"insert", set.Insert, []edit.Mode{edit.Inserting}}, {"command", set.Command, []edit.Mode{edit.Commanding}},
		{"visual", set.Visual, []edit.Mode{edit.Selecting, edit.SelectingRows}}, {"replace", set.Replace, []edit.Mode{edit.Replacing}}} {
		shape := cursorShapes[1+pick("line.cursor."+c.name, c.shape, cursorNames[1:4])]
		for _, m := range c.at {
			l.Shapes[m] = shape
		}
	}
	// Of tables that the file has nothing in every key is a default, none of which is refused
	if l.Vi || slices.ContainsFunc(given, func(of [allTables]spelled) bool {
		return slices.ContainsFunc(of[len(tables):], func(s spelled) bool { return len(s) > 0 })
	}) {
		if keys := f.lineKeys(refuse, given...); l.Vi {
			l.Keys = keys
		}
	}
	return l
}

// kept is what each name of table i has of its keys, those of the file and the defaults that it has kept: of a
// count's digits "" for one that has none
func (r *reading) kept(i int) map[string][]string {
	all := map[string][]string{}
	if i < len(tables) {
		for c, names := range commands {
			for _, as := range names {
				if int(as.in) != i {
					continue
				}
				all[as.name] = []string{}
				places := []Place{tables[i].at}
				if places[0] == AfterPrefix {
					places = append(places, Alone)
				}
				for _, at := range places {
					for _, k := range r.cfg.Keys[at][c] {
						all[as.name] = append(all[as.name], spelledPressed(k.String(), at))
					}
				}
			}
		}
		return all
	}
	keys := r.file.lineKeys(func(string, string, ...any) {}, r.given)[i-len(tables)]
	for _, a := range lineTables[i-len(tables)].names {
		if all[a.name] = []string{}; a.name == count {
			all[count] = make([]string, 10)
		}
		for _, k := range keys {
			if k.Does == a.does && a.name != count {
				all[a.name] = append(all[a.name], spelledKeys(k.Keys))
			} else if a.name == count && k.Does.Digit > 0 {
				all[count][k.Does.Digit-1] = spelledKeys(k.Keys)
			}
		}
	}
	return all
}

// allTables is how many tables of keys there are, a line's behind the others
const allTables = len(tables) + len(lineTables)

// tableOf is the key of table i
func tableOf(i int) toml.Key {
	if i < len(tables) {
		return toml.Key{"keys", tables[i].name}
	}
	t := lineTables[i-len(tables)]
	return toml.Key{t.in, t.of}
}

// isTable reports whether one of them has that key
func isTable(key toml.Key) bool {
	for i := range allTables {
		if slices.Equal(tableOf(i), key) {
			return true
		}
	}
	return false
}
