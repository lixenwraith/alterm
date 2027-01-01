package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	conf "github.com/lixenwraith/config"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

// Bound is a key as the settings have it: a chord, and where it is pressed
type Bound struct {
	Chord
	At Place
}

func (p Bound) String() string { return spelledPressed(p.Chord.String(), p.At) }

// NameOf is the chord that the settings name what ev presses by, none where they have no name for it, and those that the
// same press is too and that count ahead of it where they are bound. The character that Shift or AltGr has it type is the
// first choice, then its place on a US keyboard where the layout is not Latin, and then the key itself.
func NameOf(ev terminal.Event) (is Chord, ahead []Chord) {
	p := presses(ev)
	for _, i := range [...]int{0, 2, 1, 3} {
		if back, err := ParseChord(p[i].String()); p[i] != (Chord{}) && err == nil && back == p[i] {
			return p[i], slices.DeleteFunc(slices.Clone(p[:i]), func(c Chord) bool { return c == Chord{} || c == p[i] })
		}
	}
	return Chord{}, nil
}

// PrefixName is what a Binding of the prefix is called
const PrefixName = "keys.prefix"

// Rebinding is a change of the keys of a command, by its Binding's name: the key that goes, none for one more, and the one
// that comes, none for one less; or all of them for those it has by default. The prefix has one, which another takes the place of.
type Rebinding struct {
	Name    string
	Out, In Bound
	Ahead   []Chord // as NameOf gives them for In
	Default bool
}

// Rebound is what a Rebinding did, or would do: the names that lose a key by it, and the file it is written in
type Rebound struct {
	File    string
	Takes   []string
	was, is []byte
}

// Rebind changes the keys of a command in the settings file that cfg is of, or makes that where there is none: its line and
// the lines of those that it takes a key from, and nothing else of it. With dry nothing is written. It is refused where the
// file is, where anything but those keys would be another, and where it would leave no way back to the keys.
func (cfg *Config) Rebind(b Rebinding, dry bool) (Rebound, error) {
	return cfg.edits(dry, func(now *Config, was []byte) ([]byte, []string, error) { return now.rebound(b, was) })
}

// edits has by change the text of the settings file that cfg is of, none where there is no file, now being what that comes to
// with the script beside it; with dry nothing is written
func (cfg *Config) edits(dry bool, by func(now *Config, was []byte) (is []byte, takes []string, err error)) (r Rebound, err error) {
	now, err := cfg.Again()
	if err != nil {
		return r, fmt.Errorf("the settings file has a mistake, and is not changed: %w", err)
	}
	now.closes()
	if r.File = cmp.Or(now.File, Path()); r.File == "" {
		return r, errors.New("there is no directory for a settings file")
	}
	edit := func(was []byte) (is []byte, err error) {
		is, r.Takes, err = by(&now, was)
		r.was, r.is = was, is
		return is, err
	}
	store := conf.FileStore{Path: r.File}
	if !dry {
		return r, conf.Update(store, edit)
	}
	was, err := store.Load()
	if err == nil || errors.Is(err, conf.ErrConfigNotFound) {
		_, err = edit(was)
	}
	return r, err
}

// Undo has the settings file be what it was before, where nothing else changed it since
func (r *Rebound) Undo() error {
	store := conf.FileStore{Path: r.File}
	changed := errors.New("not undone: the file was changed since")
	if r.was == nil {
		if is, err := store.Load(); err != nil || !bytes.Equal(is, r.is) {
			return cmp.Or(err, changed)
		}
		return os.Remove(r.File)
	}
	return conf.Update(store, func(is []byte) ([]byte, error) {
		if !bytes.Equal(is, r.is) {
			return nil, changed
		}
		return r.was, nil
	})
}

// closes ends the script that cfg was read with, for one that nothing is run of
func (cfg *Config) closes() {
	if cfg.Script != nil {
		cfg.Script.Close()
	}
}

// ByScript reports whether the script beside the settings file has the keys of a Binding, by its name
func (cfg *Config) ByScript(name string) bool { return cfg.Script != nil && cfg.Script.keys[name] }

// PlaceOf is where the keys of a Binding are pressed, by its name: AfterPrefix for those pressed alone too, and Alone for the
// prefix; and whether Rebind changes them
func (cfg *Config) PlaceOf(name string) (at Place, ok bool) {
	if name == PrefixName {
		return Alone, true
	}
	_, as, ok := cfg.binding(name)
	return tables[as.in].at, ok
}

// binding is the command that a Binding's name is of, and that name
func (cfg *Config) binding(name string) (Command, named, bool) {
	for c := range Commands + Command(len(cfg.Programs)) {
		for _, as := range cfg.names(c) {
			if as.String() == name {
				return c, as, true
			}
		}
	}
	return None, named{}, false
}

// alike is whether two keys are pressed as one: with no prefix one behind it is pressed alone
func (cfg *Config) alike(p, q Bound) bool {
	at := func(at Place) Place {
		if at == Alone && cfg.Prefix == (Chord{}) {
			return AfterPrefix
		}
		return at
	}
	return p.Chord == q.Chord && at(p.At) == at(q.At)
}

// spells is the keys that a name has as the file spells them, or else those of its default ones that it kept
func (r *reading) spells(c Command, as named) (keys []string) {
	if given, set := r.given[as.in][as.name]; set {
		return slices.DeleteFunc(slices.Clone(given), func(s string) bool { return s == "" })
	}
	places := []Place{tables[as.in].at}
	if places[0] == AfterPrefix {
		places = append(places, Alone)
	}
	for _, at := range places {
		for _, k := range r.cfg.Keys[at][c] {
			keys = append(keys, spelledPressed(k.String(), at))
		}
	}
	return keys
}

// rebound is the text of a settings file with b done, cfg being what that and the script beside it come to by now, and the
// names it takes a key from
func (cfg *Config) rebound(b Rebinding, was []byte) (is []byte, takes []string, err error) {
	before, err := taken(was)
	if err != nil {
		return nil, nil, fmt.Errorf("the settings file has a mistake, and is not changed: %w", err)
	}
	set := map[string][]string{} // each command's by its name
	var gone []Bound             // which a default may have again
	loses := func(k Bound, but Command) error {
		for c := range Commands + Command(len(cfg.Programs)) {
			for _, as := range cfg.names(c) {
				at, name := tables[as.in].at, as.String()
				is := func(s string) bool {
					chord, place, err := parsePressed(s, at)
					return err == nil && cfg.alike(Bound{chord, place}, k)
				}
				bound := slices.Contains(cfg.Keys[k.At][c], k.Chord) || cfg.Prefix == (Chord{}) && k.At <= Alone && slices.Contains(cfg.Keys[Alone-k.At][c], k.Chord)
				if c == but || !bound || at != k.At && (at != AfterPrefix || k.At != Alone) {
					continue
				}
				if cfg.ByScript(name) {
					return fmt.Errorf("%s has it in alterm.lua", name)
				}
				keys, there := set[name]
				if !there {
					keys = before.spells(c, as)
				}
				set[name], gone = slices.DeleteFunc(keys, is), append(gone, k)
				takes = append(takes, name)
			}
		}
		return nil
	}
	var wants func(after *Config) bool // whether that has what is asked
	if b.Name == PrefixName {
		to := b.In.Chord
		if b.Default {
			to = Default().Prefix
		}
		switch {
		case cfg.ByScript(b.Name):
			return nil, nil, errors.New("alterm.lua sets it")
		case to == cfg.Prefix:
			return nil, nil, fmt.Errorf("it is %s", to)
		case to == Chord{} || unfitAlone(to) && !isMark(to):
			return nil, nil, fmt.Errorf("%s is typed too often to be the prefix", to)
		}
		for at := range Places {
			if at != InMode { // whose it may be
				if err = loses(Bound{to, at}, None); err != nil {
					return nil, nil, err
				}
			}
		}
		gone = append(gone, Bound{cfg.Prefix, AfterPrefix}, Bound{cfg.Prefix, Alone}, Bound{cfg.Prefix, OverList}, Bound{cfg.Prefix, OverText})
		set[b.Name] = []string{to.String()}
		wants = func(after *Config) bool { return after.Prefix == to }
	} else {
		c, as, ok := cfg.binding(b.Name)
		switch {
		case !ok:
			return nil, nil, fmt.Errorf("change %s in the file", b.Name)
		case cfg.ByScript(b.Name):
			return nil, nil, errors.New("alterm.lua sets it")
		}
		at := tables[as.in].at
		has := before.spells(c, as)
		where := func(k Bound) int {
			return slices.IndexFunc(has, func(s string) bool {
				chord, place, err := parsePressed(s, at)
				return err == nil && k.Chord != Chord{} && cfg.alike(Bound{chord, place}, k)
			})
		}
		keys, comes := slices.Clone(has), []Bound{b.In}
		if b.Default {
			keys, comes = slices.DeleteFunc(slices.Clone(before.own[as.in][as.name]), func(s string) bool { return s == "" }), nil
			for _, s := range keys {
				if chord, place, err := parsePressed(s, at); err == nil && where(Bound{chord, place}) < 0 {
					comes = append(comes, Bound{chord, place})
				}
			}
			if len(comes) == 0 && len(keys) == len(has) {
				return nil, nil, errors.New("it has its default")
			}
		} else {
			out := where(b.Out)
			switch {
			case b.Out.Chord != Chord{} && out < 0:
				return nil, nil, fmt.Errorf("%s is none of its keys any more", b.Out)
			case b.In.Chord == Chord{}:
				keys, comes = slices.Delete(keys, out, out+1), nil
			case where(b.In) >= 0:
				return nil, nil, errors.New("it has that key already")
			case b.In.At == Alone && at == AfterPrefix && unfitAlone(b.In.Chord):
				return nil, nil, fmt.Errorf("programs need %s; use it with the prefix or a modifier", b.In.Chord)
			case out >= 0:
				keys[out] = b.In.String()
			default:
				keys = append(keys, b.In.String())
			}
		}
		for _, k := range comes {
			for _, chord := range append([]Chord{k.Chord}, b.Ahead...) {
				if err = loses(Bound{chord, k.At}, c); err != nil {
					return nil, nil, err
				}
			}
		}
		for _, s := range has {
			chord, place, _ := parsePressed(s, at)
			gone = append(gone, Bound{chord, place})
		}
		set[b.Name] = keys
		wants = func(after *Config) bool {
			return !slices.ContainsFunc(keys, func(s string) bool {
				chord, place, err := parsePressed(s, at)
				return err != nil || !slices.Contains(after.Keys[place][c], chord)
			})
		}
	}

	var to []value
	for name, keys := range set {
		v := value{toml.Key{"keys", "prefix"}, any(keys)}
		switch len(keys) {
		case 0:
			v.is = ""
		case 1:
			v.is = keys[0]
		}
		if name != PrefixName {
			table, of, _ := strings.Cut(name, ".")
			if table == tables[inProgram].name { // whose name is spelled as TOML has it
				_, as, _ := cfg.binding(name)
				of = as.name
			}
			v.key = toml.Key{"keys", table, of}
		}
		to = append(to, v)
	}
	is, then, err := cfg.rewritten(was, to, func(after *reading) bool { return before.onlyKeys(after, set, gone) })
	if err != nil {
		return nil, nil, err
	}
	if !wants(&then) {
		return nil, nil, errOthers
	}
	if lost := then.lacks(cfg); lost != "" {
		return nil, nil, fmt.Errorf("%s would have no key that works in every terminal", lost)
	}
	slices.Sort(takes)
	return is, slices.Compact(takes), nil
}

// errOthers is of a change that the settings file would read as more than
var errOthers = errors.New("that would change other settings too: change it in the file")

// taken is take of this system's, with why it cannot be used
func taken(data []byte) (r reading, err error) {
	r, err = take(data, onWindows)
	return r, r.refused(err)
}

// value is what a key of the settings file is to be
type value struct {
	key toml.Key
	is  any
}

// rewritten is the text of a settings file with these values, each line of theirs in its column, and what that comes to with
// the script beside cfg's; refused where the file reads as more than holds says that it may
func (cfg *Config) rewritten(was []byte, set []value, holds func(after *reading) bool) (is []byte, then Config, err error) {
	doc, err := toml.ParseDocument(was)
	if err != nil {
		return nil, then, err
	}
	var at []string
	for _, v := range set {
		if err = doc.Set(v.key, v.is); err != nil {
			return nil, then, err
		}
		at = append(at, v.key.String())
	}
	is = doc.Bytes()
	if lined := realigned(was, is, at); sameTOML(lined, is) {
		is = lined
	}
	after, err := taken(is)
	if err != nil {
		return nil, then, err
	}
	if !holds(&after) {
		return nil, then, errOthers
	}
	then = after.cfg
	then.File, then.Here = cfg.File, cfg.Here
	if then, err = then.scriptedOver(is); err == nil {
		then.closes()
	}
	return is, then, err
}

// onlyKeys is whether after is r but for the keys of the names in set, for the prefix where that is among them, and for a
// default that has one of those gone again
func (r *reading) onlyKeys(after *reading, set map[string][]string, gone []Bound) bool {
	was, is := r.cfg, after.cfg
	_, prefix := set[PrefixName]
	for at := range is.Keys {
		for c := range is.Keys[at] {
			if len(was.Keys[at]) != len(is.Keys[at]) {
				return false
			}
			named := slices.ContainsFunc(is.names(Command(c)), func(as named) bool { _, ok := set[as.String()]; return ok })
			for _, k := range is.Keys[at][c] {
				if !named && !slices.Contains(was.Keys[at][c], k) && was.Prefix != (Chord{}) && !slices.ContainsFunc(gone, func(g Bound) bool { return g.Chord == k }) {
					return false
				}
			}
			for _, k := range was.Keys[at][c] {
				if !named && !slices.Contains(is.Keys[at][c], k) {
					return false
				}
			}
		}
	}
	if was.Prefix != is.Prefix && !prefix {
		return false
	}
	was.Keys, was.Prefix, was.Unsent = is.Keys, is.Prefix, is.Unsent
	return reflect.DeepEqual(was, is) && slices.Equal(r.unknown, after.unknown)
}

// needed are the commands without which a user has no way back to the keys, or is held where every key is alterm's
var needed = [...]struct {
	Command
	at Place
}{{CommandKeys, AfterPrefix}, {CommandLineUp, OverList}, {CommandLineDown, OverList}, {CommandListChoose, OverList}, {CommandListLeave, OverList}, {CommandListChange, OverList},
	{CommandTextTake, OverText}, {CommandTextLeave, OverText}, {CommandLeave, InMode}}

// arrives is whether a key comes from every terminal, a window and one that sends bytes alike
func arrives(k Chord) bool { return k != Chord{} && k.InBytes(KeysLegacy) == "" }

// lacks is the first of those that has no key any more which arrives from every terminal, a window and one that sends bytes
// alike, and in that window types nothing, where it had one in was; "" for none
func (cfg *Config) lacks(was *Config) string {
	has := func(cfg *Config, c Command, at Place) bool {
		ok := func(at Place) bool {
			return slices.ContainsFunc(cfg.Keys[at][c], func(k Chord) bool { return arrives(k) && (at != OverList || !k.Types()) })
		}
		if at != AfterPrefix {
			return ok(at)
		}
		return ok(at) && (cfg.Prefix == Chord{} || arrives(cfg.Prefix)) || cfg.Nested && ok(Alone)
	}
	for _, n := range needed {
		if has(was, n.Command, n.at) && !has(cfg, n.Command, n.at) {
			for _, as := range commands[n.Command] {
				if tables[as.in].at == n.at {
					return as.String()
				}
			}
		}
	}
	return ""
}

// unfitAlone is whether a key pressed alone is one that a program has to have, or that comes by itself as a text is typed: any
// with no modifier but the function keys and those past them, and with Shift those that type or go with typing
func unfitAlone(k Chord) bool {
	switch shifted := k.Mods == terminal.ModShift; {
	case k.Mods&^terminal.ModShift != 0 || terminal.LoneKey(k.Key):
		return false
	case k.Key == terminal.KeyRune, k.Key == terminal.KeyEscape, k.Key == terminal.KeyEnter, k.Key == terminal.KeyTab, k.Key == terminal.KeyBacktab, k.Key == terminal.KeyBackspace, k.Key == terminal.KeyKPEnter:
		return true
	default:
		twin, _ := terminal.KeypadTwin(k.Key)
		return !shifted && (twin != terminal.KeyNone || k.Key >= terminal.KeyDelete && k.Key <= terminal.KeyInsert || k.Key == terminal.KeyKPBegin)
	}
}

// isMark is whether a key alone types a mark, as ` or ;, and no letter, digit or blank
func isMark(k Chord) bool {
	return k.Key == terminal.KeyRune && k.Mods == 0 && strings.ContainsRune("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", k.Rune)
}

// sameTOML is whether two texts have the same values
func sameTOML(a, b []byte) bool {
	x, err := toml.NewParser(a).Parse()
	y, wrong := toml.NewParser(b).Parse()
	return err == nil && wrong == nil && reflect.DeepEqual(x, y)
}

// realigned is a text that is was but for the values of these keys, with the comment behind each of those at the column where
// it was, or as near behind the value as there is room
func realigned(was, is []byte, keys []string) []byte {
	from, to := lines(was), lines(is)
	before, after := strings.Split(string(was), "\n"), strings.Split(string(is), "\n")
	for _, key := range keys {
		i, j := from[key].Line-1, to[key].Line-1
		if i < 0 || j < 0 || i >= len(before) || j >= len(after) || before[i] == after[j] {
			continue
		}
		had, has := commentAt(before[i]), commentAt(after[j])
		if had < 0 || has < 0 {
			continue
		}
		code := strings.TrimRight(after[j][:has], " \t")
		gap := max(utf8.RuneCountInString(before[i][:had])-utf8.RuneCountInString(code), 1)
		after[j] = code + strings.Repeat(" ", gap) + after[j][has:]
	}
	return []byte(strings.Join(after, "\n"))
}

// Stamp is what tells the settings file that cfg is of, and the script beside it, from what they come to be once written
// anew: when each was and its size
func (cfg *Config) Stamp() string {
	path := cfg.File
	if path == Path() || path == "" {
		path, _ = found()
	}
	says := ""
	for _, file := range [...]string{path, beside(path)} {
		switch info, err := os.Stat(file); {
		case err == nil:
			says += fmt.Sprintf("%s %d %d\n", file, info.ModTime().UnixNano(), info.Size())
		case !errors.Is(err, fs.ErrNotExist):
			says += file + " " + err.Error() + "\n"
		}
	}
	return says
}
