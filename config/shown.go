package config

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/lixenwraith/toml"
)

// Table is one of the settings' tables of keys as a user is shown it, each of its commands with the keys it has by now
type Table struct {
	Name string // as the settings have it, behind its [keys]
	Says string // what it is of
	Rows []Binding
}

// Binding is a command there
type Binding struct {
	Name string   // by which the settings call it
	Says string   // what it does
	Keys []Stroke // each of its keys, as they are pressed
	Does Command  // what it runs, None for one that is pressed at its place alone
	Set  string   // the line of the settings that has it so

	Switch Features // the feature that it is in the place of a command, which Switch turns on and off, 0 for none,
	On     bool     // and whether that is on
}

// Stroke is a key as it is pressed: its chords one behind another, the first of them the prefix where Led; and of a table of
// commands how the settings have it
type Stroke struct {
	Chords []Chord
	Led    bool
	Bound
}

// shownFirst are the tables of commands in the order that a user is shown them, those needed first ahead
var shownFirst = [...]table{inTab, inPane, inPin, inGroup, inAlterm, inView, inClipboard, inWindow, inLayout, inShow, inSend, inShell, inProgram, inList, inText, inSelect}

// Tables are the features and the settings' tables of keys, with those pressed alone where chorded says that they count here,
// and those of a shell's line where that is edited here. A command that Lacks says is not there with left is not among them.
func (cfg *Config) Tables(chorded bool, left Features) (all []Table) {
	says, plain := said(), cfg.Plain(left, chorded)
	switches := Table{Name: "features", Says: says.of["features"]}
	for i, name := range features {
		b := Binding{Name: "features." + name, Says: says.of["features."+name], Does: None, Switch: 1 << i, On: cfg.Off&(1<<i) == 0}
		b.Set = fmt.Sprintf("[features] %s = %t", name, b.On)
		switches.Rows = append(switches.Rows, b)
	}
	all = append(all, switches)
	lead := Binding{Name: PrefixName, Says: "what leads the keys behind it; pressed twice it is sent to the program", Does: None, Set: setting("keys", "prefix", []string{cfg.Prefix.String()})}
	if cfg.Prefix != (Chord{}) {
		lead.Keys = []Stroke{{Chords: []Chord{cfg.Prefix}, Bound: Bound{cfg.Prefix, Alone}}}
	}
	keys := Table{Name: "keys", Says: "the prefix, and how a key goes to the program", Rows: []Binding{{}}} // the first is a command's of below
	if !plain {
		keys.Rows = append(keys.Rows, lead)
	}
	all = append(all, keys)
	for _, in := range shownFirst {
		at := tables[in].at
		t := Table{Name: tables[in].name, Says: says.of["keys."+tables[in].name]}
		for c := range Commands + Command(len(cfg.Programs)) {
			for _, as := range cfg.names(c) {
				if as.in != in || cfg.Lacks(c, left) != 0 {
					continue
				}
				r, set := Binding{Name: as.String(), Says: says.of["keys."+as.String()], Does: None}, []string{}
				if c.everywhere() && at == AfterPrefix {
					r.Does = c
				}
				if c >= Commands {
					r.Says = cfg.Programs[c-Commands].says()
				}
				for _, k := range cfg.Keys[at][c] {
					by := Stroke{Chords: []Chord{k}, Bound: Bound{k, at}}
					if at == AfterPrefix && cfg.Prefix != (Chord{}) {
						by.Chords, by.Led = []Chord{cfg.Prefix, k}, true
					}
					if set = append(set, spelledPressed(k.String(), at)); !plain || at != AfterPrefix {
						r.Keys = append(r.Keys, by)
					}
				}
				if at == AfterPrefix {
					for _, k := range cfg.Keys[Alone][c] {
						if set = append(set, k.String()); chorded && cfg.direct(c) {
							r.Keys = append(r.Keys, Stroke{Chords: []Chord{k}, Bound: Bound{k, Alone}})
						}
					}
				}
				if r.Set = setting("keys."+t.Name, as.name, set); c == CommandPass { // looked for first
					keys.Rows[0] = r
				} else {
					t.Rows = append(t.Rows, r)
				}
			}
		}
		slices.SortStableFunc(t.Rows, func(a, b Binding) int { return says.at[a.Name] - says.at[b.Name] })
		if len(t.Rows) > 0 {
			all = append(all, t)
		}
	}
	if !cfg.Line.Vi {
		return all
	}
	for i, of := range lineTables {
		t := Table{Name: of.in + "." + of.of, Says: says.of[of.in+"."+of.of]}
		for _, a := range of.names {
			r, set := Binding{Name: t.Name + "." + a.name, Says: says.of[t.Name+"."+a.name], Does: None}, []string{}
			for _, k := range cfg.Line.Keys[i] {
				if k.Does == a.does || a.name == count && k.Does.Digit > 0 {
					r.Keys, set = append(r.Keys, Stroke{Chords: k.Keys}), append(set, spelledKeys(k.Keys))
				}
			}
			r.Set = setting(t.Name, a.name, set)
			t.Rows = append(t.Rows, r)
		}
		all = append(all, t)
	}
	return all
}

// says is what a program's key does
func (p *Program) says() string {
	switch {
	case p.By != nil:
		return "call the function of the script"
	case p.Tab:
		return "show the tab of " + strings.Join(p.Run, " ") + ", or open it"
	}
	return "run " + strings.Join(p.Run, " ")
}

// setting is the line of a table that gives a name these keys
func setting(table, name string, keys []string) string {
	v := any(keys)
	if len(keys) < 2 {
		v = strings.Join(keys, "")
	}
	line, _ := toml.Marshal(map[string]any{name: v})
	return fmt.Sprintf("[%s] %s", table, strings.TrimSpace(string(line)))
}

// saying is what the settings file that alterm comes with says of its tables of keys and of each name in one, by a line's
// comment or, where it has none, the one above, and the place of each name
type saying struct {
	of map[string]string
	at map[string]int
}

var said = sync.OnceValue(func() saying {
	s, table, above := saying{map[string]string{}, map[string]int{}}, "", ""
	for line := range strings.Lines(own) {
		is, says := commented(strings.TrimSpace(line))
		switch name, _, sets := strings.Cut(is, " = "); {
		case is == "":
			above = says
			continue
		case strings.HasPrefix(is, "["):
			table = strings.Trim(is, "[]")
			s.of[table] = says
		case sets && table != "":
			if says == "" {
				says = above
			}
			s.of[table+"."+name], s.at[strings.TrimPrefix(table, "keys.")+"."+name] = says, len(s.at)
		}
		above = ""
	}
	return s
})

// commented is a line of the file less the comment behind it, and that
func commented(line string) (is, says string) {
	if at := commentAt(line); at >= 0 {
		return strings.TrimSpace(line[:at]), strings.TrimSpace(line[at+1:])
	}
	return line, ""
}

// commentAt is where the comment of a line begins, -1 where it has none
func commentAt(line string) int {
	quoted := false
	for i := 0; i < len(line); i++ {
		switch {
		case quoted && line[i] == '\\':
			i++
		case line[i] == '"':
			quoted = !quoted
		case line[i] == '#' && !quoted:
			return i
		}
	}
	return -1
}
