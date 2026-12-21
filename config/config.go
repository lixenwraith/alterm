// Package config is alterm's settings, a default for every one, and the paths
// alterm finds by its roots: never by the directory it was started in.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

// Frontend is where a client draws
type Frontend uint8

const (
	FrontendAuto   Frontend = iota // nested from a terminal, the window from a desktop
	FrontendWindow                 // a window of its own
	FrontendNested                 // the terminal alterm was started from, as tmux draws
)

// frontends are the front ends as the settings file names them
var frontends = [...]string{FrontendAuto: "auto", FrontendWindow: "window", FrontendNested: "nested"}

// Pointer is who takes the pointer nested: the terminal alterm was started
// from, for its own selection and wheel, or alterm, as in the window
type Pointer uint8

const (
	PointerTerminal Pointer = iota
	PointerAlterm
)

// pointers are the pointer's takers as the settings file names them
var pointers = [...]string{PointerTerminal: "terminal", PointerAlterm: "alterm"}

// Command is what a client's keys ask of it
type Command uint8

const (
	CommandNew          Command = iota // start a session and show it
	CommandNext                        // show the next session
	CommandPrev                        // show the one before
	CommandDetach                      // leave the session shown, which goes on
	CommandKill                        // end the session shown
	CommandList                        // list the server's sessions, to show one
	CommandPageUp                      // scroll history back a page
	CommandPageDown                    // and forth
	CommandLineUp                      // back a line
	CommandLineDown                    // and forth
	CommandTop                         // to the oldest line held
	CommandLive                        // back to the live screen
	CommandCopy                        // the selection to the clipboard
	CommandPaste                       // the clipboard to the program shown
	CommandPastePrimary                // the primary selection to it
	Commands                           // how many there are
)

// commands are each command's name in the settings file and its default key
var commands = [Commands]struct{ name, key string }{
	CommandNew: {"new", "c"}, CommandNext: {"next", "n"}, CommandPrev: {"prev", "p"},
	CommandDetach: {"detach", "d"}, CommandKill: {"kill", "&"}, CommandList: {"list", "s"},
	CommandPageUp: {"page_up", "page_up"}, CommandPageDown: {"page_down", "page_down"},
	CommandLineUp: {"line_up", "up"}, CommandLineDown: {"line_down", "down"},
	CommandTop: {"top", "home"}, CommandLive: {"live", "end"},
	CommandCopy: {"copy", "y"}, CommandPaste: {"paste", "]"}, CommandPastePrimary: {"paste_primary", "}"},
}

func (c Command) String() string { return commands[c].name }

// MaxHistory bounds the lines of history a session keeps
const MaxHistory = 1_000_000

// Config is every setting
type Config struct {
	Frontend Frontend
	Pointer  Pointer         // who takes the pointer nested
	Shell    string          // the program a new session runs; empty for the user's shell
	History  int             // the lines of history a session keeps
	Prefix   Chord           // the key that leads a command; none, the bindings are pressed alone
	Bindings [Commands]Chord // each command's key after the prefix; none leaves it unbound
	File     string          // the settings file read, "" for none
}

// file is the settings file's keys as it spells them
type file struct {
	Frontend string            `toml:"frontend"`
	Pointer  string            `toml:"pointer"`
	Shell    string            `toml:"shell"`
	History  int               `toml:"history"`
	Prefix   string            `toml:"prefix"`
	Bindings map[string]string `toml:"bindings"`
}

// defaults is every key as a file setting none reads
func defaults() file {
	f := file{Frontend: frontends[FrontendAuto], Pointer: pointers[PointerTerminal], History: 10000, Prefix: "ctrl_b",
		Bindings: make(map[string]string)}
	for _, c := range commands {
		f.Bindings[c.name] = c.key
	}
	return f
}

// Default is alterm with no settings file
func Default() Config {
	cfg, err := defaults().config()
	if err != nil {
		panic("config: a default is refused: " + err.Error())
	}
	return cfg
}

// Path is the settings file alterm reads unless -config names another:
// alterm.toml in alterm's directory of the user's configuration directory, ""
// where the user has none
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "alterm", "alterm.toml")
}

// Load reads the settings file at path, which must be there, or with path "" the
// one Path names where there is one. A key the file does not set keeps its
// default, and one alterm has no setting for is refused by name.
func Load(path string) (Config, error) {
	named := path != ""
	if !named {
		if path = Path(); path == "" {
			return Default(), nil
		}
	}
	data, err := os.ReadFile(path)
	if !named && errors.Is(err, fs.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("settings: %w", err)
	}
	cfg, err := defaults().read(data)
	if err != nil {
		return Config{}, fmt.Errorf("settings %s: %w", path, err)
	}
	cfg.File = path
	return cfg, nil
}

// read is f with what data sets over it: each binding it names over the default
func (f file) read(data []byte) (Config, error) {
	tree, err := toml.NewParser(data).Parse()
	if err != nil {
		return Config{}, err
	}
	bindings := f.Bindings
	f.Bindings = nil
	if err := toml.Decode(tree, &f); err != nil {
		return Config{}, err
	}
	unknown := toml.Unmapped(tree, &f)
	for name := range f.Bindings {
		if _, ok := bindings[name]; !ok {
			unknown = append(unknown, toml.Key{"bindings", name})
		}
	}
	if len(unknown) > 0 {
		slices.SortFunc(unknown, slices.Compare)
		return Config{}, toml.UnknownKeys(unknown)
	}
	maps.Copy(bindings, f.Bindings)
	f.Bindings = bindings
	return f.config()
}

// config is the Config f spells, each value it cannot be refused by its key
func (f file) config() (Config, error) {
	var errs []error
	refuse := func(key, format string, v ...any) {
		errs = append(errs, errors.New(key+": "+fmt.Sprintf(format, v...)))
	}
	pick := func(key, value string, names []string) int {
		i := slices.Index(names, value)
		if i < 0 {
			refuse(key, "%q is not %s or %s", value, strings.Join(names[:len(names)-1], ", "), names[len(names)-1])
		}
		return max(i, 0)
	}
	cfg := Config{Shell: f.Shell, History: f.History,
		Frontend: Frontend(pick("frontend", f.Frontend, frontends[:])), Pointer: Pointer(pick("pointer", f.Pointer, pointers[:]))}
	if f.History < 0 || f.History > MaxHistory {
		refuse("history", "%d is not from 0 to %d", f.History, MaxHistory)
	}
	var err error
	if cfg.Prefix, err = ParseChord(f.Prefix); err != nil {
		refuse("prefix", "%v", err)
	}
	for c := range Commands {
		key := "bindings." + commands[c].name
		k, err := ParseChord(f.Bindings[commands[c].name])
		switch at := slices.Index(cfg.Bindings[:c], k); {
		case err != nil:
			refuse(key, "%v", err)
		case k == (Chord{}):
		case k == cfg.Prefix:
			refuse(key, "%s is the prefix, which pressed twice is sent to the program", k)
		case f.Prefix == "" && k.Types():
			refuse(key, "%s types, and with no prefix a binding must not", k)
		case at >= 0:
			refuse(key, "%s is %s's key", k, Command(at))
		}
		cfg.Bindings[c] = k
	}
	return cfg, errors.Join(errs...)
}

// Command is the command whose key ev presses
func (cfg *Config) Command(ev terminal.Event) (Command, bool) {
	for c, k := range cfg.Bindings {
		if k.Is(ev) {
			return Command(c), true
		}
	}
	return 0, false
}

// Chord is a key as a setting names it, and as a terminal and a window report it:
// a named key or a character, with the modifiers held
type Chord struct {
	Key  terminal.Key
	Rune rune // for terminal.KeyRune
	Mods terminal.Modifier
}

// mods are the modifiers a chord's spelling leads with, in the order it is spelled
var mods = [...]struct {
	name string
	mod  terminal.Modifier
}{{"ctrl_", terminal.ModCtrl}, {"alt_", terminal.ModAlt}, {"shift_", terminal.ModShift}}

// ParseChord reads a chord as the settings spell it: terminal's name of a key
// (ctrl_b, f1, page_up) or one character, after ctrl_, alt_ or shift_ for each
// modifier held. "" is none.
func ParseChord(s string) (Chord, error) {
	var c Chord
	for spelled := s; spelled != ""; {
		if k, ok := terminal.KeyByName(spelled); ok {
			c.Key = k
			return c.pressable(s)
		}
		if r, n := utf8.DecodeRuneInString(spelled); n == len(spelled) && r != utf8.RuneError {
			c.Key, c.Rune = terminal.KeyRune, r
			return c.pressable(s)
		}
		i := len(mods) - 1
		for i >= 0 && !strings.HasPrefix(spelled, mods[i].name) {
			i--
		}
		if i < 0 || c.Mods&mods[i].mod != 0 {
			break
		}
		c.Mods |= mods[i].mod
		spelled = spelled[len(mods[i].name):]
	}
	if s == "" {
		return Chord{}, nil
	}
	return Chord{}, fmt.Errorf("%q names no key", s)
}

// pressable is c as a terminal and a window report it, or why neither can: Ctrl
// with a character is the control key its byte is read as (ctrl_h a backspace),
// Shift with one the character it types, and backtab carries Shift
func (c Chord) pressable(s string) (Chord, error) {
	switch {
	case c.Key == terminal.KeyRune && c.Mods&terminal.ModCtrl != 0:
		k, ok := terminal.ControlKey(c.Rune)
		if !ok {
			return Chord{}, fmt.Errorf("%q: no terminal sends Ctrl with %q", s, c.Rune)
		}
		c.Key, c.Rune, c.Mods = k, 0, c.Mods&^terminal.ModCtrl
	case c.Key >= terminal.KeyCtrlA && c.Key <= terminal.KeyCtrlZ:
		c.Key, _ = terminal.ControlKey(rune('a' + c.Key - terminal.KeyCtrlA))
	case c.Key == terminal.KeyCtrlBracketLeft:
		c.Key = terminal.KeyEscape
	}
	switch control := c.Key >= terminal.KeyCtrlA && c.Key <= terminal.KeyCtrlUnderscore; {
	case c.Key == terminal.KeyRune && c.Mods&terminal.ModShift != 0:
		return Chord{}, fmt.Errorf("%q: Shift with a character is the character it types", s)
	case control && c.Mods&^terminal.ModAlt != 0:
		return Chord{}, fmt.Errorf("%q: a control key is reported with Alt alone", s)
	case c.Key == terminal.KeyBacktab:
		c.Mods |= terminal.ModShift
	}
	return c, nil
}

// Is reports whether ev presses c
func (c Chord) Is(ev terminal.Event) bool {
	return c.Key != terminal.KeyNone && ev.Type == terminal.EventKey && ev.Action != terminal.KeyRelease &&
		ev.Key == c.Key && (c.Key != terminal.KeyRune || ev.Rune == c.Rune) &&
		ev.Modifiers&(terminal.ModShift|terminal.ModAlt|terminal.ModCtrl) == c.Mods
}

// Types reports whether c is a character typed, which a program reads as text
func (c Chord) Types() bool { return c.Key == terminal.KeyRune && c.Mods&^terminal.ModShift == 0 }

// String is c as the settings spell it, which ParseChord reads back as c
func (c Chord) String() string {
	var b strings.Builder
	for _, m := range mods {
		if c.Mods&m.mod != 0 && (c.Key != terminal.KeyBacktab || m.mod != terminal.ModShift) {
			b.WriteString(m.name)
		}
	}
	if c.Key == terminal.KeyRune {
		b.WriteRune(c.Rune)
	} else {
		b.WriteString(terminal.KeyName(c.Key))
	}
	return b.String()
}

// Socket is the path of the server's socket: in a directory of alterm's under
// the user's runtime directory, or with none set, under the system's temporary
// one in a directory named for the user. The server makes the directory, the
// user's alone.
func Socket() string {
	if dir := os.Getenv("XDG_RUNTIME_DIR"); dir != "" {
		return filepath.Join(dir, "alterm", "server.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("alterm-%d", os.Getuid()), "server.sock")
}
