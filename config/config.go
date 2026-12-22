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
	"runtime"
	"slices"
	"strconv"
	"strings"
	"unicode"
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

// KeyForm is how the terminal alterm is nested in is asked for its keys: each in full, or
// by the bytes a legacy terminal sends, a Ctrl chord the control byte any layout sends
type KeyForm uint8

const (
	KeysFull KeyForm = iota
	KeysLegacy
)

// keyForms are the forms of a key as the settings file names them
var keyForms = [...]string{KeysFull: "full", KeysLegacy: "legacy"}

// Command is what a client's keys ask of it
type Command uint8

const (
	CommandNew          Command = iota // start a session and show it
	CommandNext                        // show the next session
	CommandPrev                        // show the one before
	CommandDetach                      // leave the session shown, which goes on
	CommandKill                        // end the session shown
	CommandList                        // list the server's sessions, to show one
	CommandListChoose                  // show the one chosen, over the list alone
	CommandListLeave                   // leave the list, over it alone
	CommandPageUp                      // scroll history back a page
	CommandPageDown                    // and forth
	CommandLineUp                      // back a line
	CommandLineDown                    // and forth
	CommandTop                         // to the oldest line held
	CommandLive                        // back to the live screen
	CommandCopy                        // the selection to the clipboard
	CommandPaste                       // the clipboard to the program shown
	CommandPastePrimary                // the primary selection to it
	CommandZoomIn                      // the window's text a size larger
	CommandZoomOut                     // and smaller
	CommandZoomReset                   // back to the size it opened at
	CommandFullscreen                  // the window to full screen, or back
	Commands                           // how many there are
)

// commands are each command's name in the settings file, its default keys after
// the prefix and its default chords in the window, those other terminals bind, a
// space from one to the next
var commands = [Commands]struct{ name, keys, chords string }{
	CommandNew:          {"new", "c", "ctrl_shift_t"},
	CommandNext:         {"next", "n", "ctrl_tab"},
	CommandPrev:         {"prev", "p", "ctrl_shift_tab"},
	CommandDetach:       {"detach", "d", "ctrl_shift_w"},
	CommandKill:         {"kill", "&", ""},
	CommandList:         {"list", "s", ""},
	CommandListChoose:   {"list_choose", "enter", ""},
	CommandListLeave:    {"list_leave", "escape", ""},
	CommandPageUp:       {"page_up", "page_up", "shift_page_up"},
	CommandPageDown:     {"page_down", "page_down", "shift_page_down"},
	CommandLineUp:       {"line_up", "up", "ctrl_shift_up"},
	CommandLineDown:     {"line_down", "down", "ctrl_shift_down"},
	CommandTop:          {"top", "home", "shift_home"},
	CommandLive:         {"live", "end", "shift_end"},
	CommandCopy:         {"copy", "y", "ctrl_shift_c"},
	CommandPaste:        {"paste", "]", "ctrl_shift_v"},
	CommandPastePrimary: {"paste_primary", "}", "shift_insert"},
	CommandZoomIn:       {"zoom_in", "=", "ctrl_= ctrl_+"},
	CommandZoomOut:      {"zoom_out", "-", "ctrl_-"},
	CommandZoomReset:    {"zoom_reset", "0", "ctrl_0"},
	CommandFullscreen:   {"fullscreen", "f", ""},
}

func (c Command) String() string { return commands[c].name }

// Lists reports whether c is a command of the list of sessions alone, whose key
// no program reads
func (c Command) Lists() bool { return c == CommandListChoose || c == CommandListLeave }

// MaxHistory bounds the lines of history a session keeps
const MaxHistory = 1_000_000

// TextSizes are the pixels a line is tall at each step of the window's zoom: those its
// font draws whole, a strike's or a whole multiple of the largest's. Any size between two
// is the strike below it stretched, its edges gray.
var TextSizes = [...]int{12, 16, 24, 48, 72, 96}

// Config is every setting
type Config struct {
	Frontend        Frontend
	TextSize        int               // the pixels a line is tall as the window opens
	FallbackFonts   []Font            // the faces the window asks for what Hack lacks, the first that has it
	Pointer         Pointer           // who takes the pointer nested
	PointerModifier terminal.Modifier // held, gives alterm the pointer a program takes
	ZoomModifier    terminal.Modifier // held, has the wheel zoom the window; 0, it never does
	KeyForm         KeyForm           // how keys are asked for nested
	Shell           string            // the program a new session runs; empty for the user's shell
	History         int               // the lines of history a session keeps
	ProgramCopy     bool              // a program may set the clipboard and the primary selection
	Prefix          Chord             // the key that leads a command; none, the bindings are pressed alone
	Bindings        Keys              // each command's keys after the prefix
	Chords          Keys              // each command's keys pressed alone in the window
	Links           Links
	File            string // the settings file read, "" for none
}

// Font is a face the settings name by the file that holds it
type Font struct {
	File string // its whole path
	Face int    // the face's number in a collection, 0 for the first and for a file of one
}

// parseFont reads a font as the settings spell it: a file's whole path, then for a face
// of a collection past its first a # and its number, counted from 0
func parseFont(s string) (Font, error) {
	f := Font{File: s}
	if file, number, ok := strings.CutLast(s, "#"); ok {
		if face, err := strconv.ParseUint(number, 10, 31); err == nil {
			f = Font{file, int(face)}
		}
	}
	if !filepath.IsAbs(f.File) {
		return Font{}, fmt.Errorf("%q is not a file's whole path", s)
	}
	return f, nil
}

// Links is how the links a program prints are opened
type Links struct {
	Modifier terminal.Modifier // held with the click that opens the one under the pointer
	Schemes  []string          // the schemes opened
	Opener   []string          // the program run, its arguments and, after them, the link's URI
}

// modifiers are those a pointer's event tells of, as the settings name them and in
// the order mods has them
var modifiers = [...]string{"ctrl", "alt", "shift"}

// scheme reports whether s is what a URI may start with: a letter, then letters,
// digits, pluses, dashes and dots
func scheme(s string) bool {
	for i, r := range s {
		if letter := r|0x20 >= 'a' && r|0x20 <= 'z'; !letter && (i == 0 || !strings.ContainsRune("0123456789+-.", r)) {
			return false
		}
	}
	return s != ""
}

// Opens reports whether uri is of a scheme listed, in any case: one that starts as
// no scheme does, with a dash an opener reads as an option's, is of none
func (l *Links) Opens(uri string) bool {
	return slices.ContainsFunc(l.Schemes, func(s string) bool {
		return len(uri) > len(s) && uri[len(s)] == ':' && strings.EqualFold(uri[:len(s)], s)
	})
}

// Keys are the keys of each command, none where it is unbound
type Keys [Commands][]Chord

// file is the settings file's keys as it spells them
type file struct {
	Frontend        string              `toml:"frontend"`
	TextSize        int                 `toml:"text_size"`
	FallbackFonts   []string            `toml:"fallback_fonts"`
	Pointer         string              `toml:"pointer"`
	PointerModifier string              `toml:"pointer_modifier"`
	ZoomModifier    string              `toml:"zoom_modifier"`
	KeyForm         string              `toml:"key_form"`
	Shell           string              `toml:"shell"`
	History         int                 `toml:"history"`
	ProgramCopy     bool                `toml:"program_copy"`
	Prefix          string              `toml:"prefix"`
	Bindings        map[string][]string `toml:"bindings"`
	Chords          map[string][]string `toml:"chords"`
	Links           struct {
		Modifier string   `toml:"modifier"`
		Schemes  []string `toml:"schemes"`
		Opener   []string `toml:"opener"`
	} `toml:"links"`
}

// onWindows is whether this build's defaults are Windows' own
const onWindows = runtime.GOOS == "windows"

// defaults is every key as a file setting none reads, on Windows or elsewhere. Only
// there has full screen chords: an X window's manager has its own, and programs read F11.
func defaults(windows bool) file {
	f := file{Frontend: frontends[FrontendAuto], TextSize: 24, Pointer: pointers[PointerTerminal], PointerModifier: "shift",
		ZoomModifier: "ctrl", KeyForm: keyForms[KeysFull], History: 10000, ProgramCopy: true, Prefix: "ctrl_b",
		Bindings: make(map[string][]string), Chords: make(map[string][]string)}
	for _, c := range commands {
		f.Bindings[c.name], f.Chords[c.name] = strings.Fields(c.keys), strings.Fields(c.chords)
	}
	f.Links.Modifier, f.Links.Schemes, f.Links.Opener = "ctrl", []string{"http", "https"}, []string{"xdg-open"}
	if windows {
		f.Links.Opener = []string{"rundll32", "url.dll,FileProtocolHandler"}
		f.Chords[commands[CommandFullscreen].name] = []string{"f11", "alt_enter"}
	}
	return f
}

// Default is alterm with no settings file
func Default() Config {
	cfg, err := defaults(onWindows).config()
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
	cfg, err := defaults(onWindows).read(data)
	if err != nil {
		return Config{}, fmt.Errorf("settings %s: %w", path, err)
	}
	cfg.File = path
	return cfg, nil
}

// read is f with what data sets over it: each key it names over the default
func (f file) read(data []byte) (Config, error) {
	tree, err := toml.NewParser(data).Parse()
	if err != nil {
		return Config{}, err
	}
	for _, name := range [...]string{"bindings", "chords"} { // one key is a list of one
		keys, _ := tree[name].(map[string]any)
		for command, key := range keys {
			if key, ok := key.(string); ok {
				keys[command] = []any{key}
			}
		}
	}
	was := f
	f.Bindings, f.Chords = nil, nil
	if err := toml.Decode(tree, &f); err != nil {
		return Config{}, err
	}
	unknown := toml.Unmapped(tree, &f)
	for _, t := range [...]struct {
		name     string
		was, set map[string][]string
	}{{"bindings", was.Bindings, f.Bindings}, {"chords", was.Chords, f.Chords}} {
		for name := range t.set {
			if _, ok := t.was[name]; !ok {
				unknown = append(unknown, toml.Key{t.name, name})
			}
		}
		maps.Copy(t.was, t.set)
	}
	if len(unknown) > 0 {
		slices.SortFunc(unknown, slices.Compare)
		return Config{}, toml.UnknownKeys(unknown)
	}
	f.Bindings, f.Chords = was.Bindings, was.Chords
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
	within := func(key string, v, least, most int) {
		if v < least || v > most {
			refuse(key, "%d is not from %d to %d", v, least, most)
		}
	}
	cfg := Config{Shell: f.Shell, History: f.History, ProgramCopy: f.ProgramCopy, TextSize: f.TextSize,
		Frontend: Frontend(pick("frontend", f.Frontend, frontends[:])), Pointer: Pointer(pick("pointer", f.Pointer, pointers[:])),
		KeyForm: KeyForm(pick("key_form", f.KeyForm, keyForms[:]))}
	within("history", f.History, 0, MaxHistory)
	within("text_size", f.TextSize, TextSizes[0], TextSizes[len(TextSizes)-1])
	held := func(key, name string) terminal.Modifier { return mods[pick(key, name, modifiers[:])].mod }
	cfg.PointerModifier = held("pointer_modifier", f.PointerModifier)
	if f.ZoomModifier != "" {
		cfg.ZoomModifier = held("zoom_modifier", f.ZoomModifier)
	}
	cfg.Links = Links{held("links.modifier", f.Links.Modifier), f.Links.Schemes, f.Links.Opener}
	for _, s := range f.Links.Schemes {
		if !scheme(s) {
			refuse("links.schemes", "%q is no scheme", s)
		}
	}
	if len(f.Links.Opener) == 0 || f.Links.Opener[0] == "" {
		refuse("links.opener", "it names no program")
	}
	for _, spelled := range f.FallbackFonts {
		font, err := parseFont(spelled)
		if err != nil {
			refuse("fallback_fonts", "%v", err)
		}
		cfg.FallbackFonts = append(cfg.FallbackFonts, font)
	}
	var err error
	if cfg.Prefix, err = ParseChord(f.Prefix); err != nil {
		refuse("prefix", "%v", err)
	}
	for _, t := range [...]struct {
		name    string
		spelled map[string][]string
		keys    *Keys
		alone   bool
	}{{"bindings", f.Bindings, &cfg.Bindings, f.Prefix == ""}, {"chords", f.Chords, &cfg.Chords, true}} {
		for c := range Commands {
			key := t.name + "." + commands[c].name
			for _, spelled := range t.spelled[commands[c].name] {
				k, err := ParseChord(spelled)
				if err == nil && k == (Chord{}) {
					continue
				}
				of, taken := t.keys.of(k)
				if !taken && t.keys == &cfg.Chords && f.Prefix == "" { // the bindings are pressed alone too
					of, taken = cfg.Bindings.of(k)
				}
				switch {
				case err != nil:
					refuse(key, "%v", err)
				case k == cfg.Prefix:
					refuse(key, "%s is the prefix, which pressed twice is sent to the program", k)
				case t.alone && k.Types() && !c.Lists():
					refuse(key, "%s types, which a key pressed alone must not", k)
				case taken && of != c:
					refuse(key, "%s is %s's key", k, of)
				default:
					t.keys[c] = append(t.keys[c], k)
				}
			}
		}
	}
	return cfg, errors.Join(errs...)
}

// of is the command c is a key of
func (k *Keys) of(c Chord) (Command, bool) {
	at := slices.IndexFunc(k[:], func(keys []Chord) bool { return slices.Contains(keys, c) })
	return Command(max(at, 0)), at >= 0
}

// Command is the command one of whose keys ev presses
func (k *Keys) Command(ev terminal.Event) (Command, bool) {
	for _, p := range presses(ev) {
		if c, bound := k.of(p); bound {
			return c, true
		}
	}
	return 0, false
}

// Chord is a key as a setting names it and a terminal reports it in full: a
// named key or a character unshifted, with the modifiers held, a character no
// key types unshifted (&) as itself
type Chord struct {
	Key  terminal.Key
	Rune rune // for terminal.KeyRune
	Mods terminal.Modifier
}

// mods are the modifiers a chord's spelling leads with, in the order it is spelled
var mods = [...]struct {
	name string
	mod  terminal.Modifier
}{{"ctrl_", terminal.ModCtrl}, {"alt_", terminal.ModAlt}, {"shift_", terminal.ModShift},
	{"super_", terminal.ModSuper}, {"hyper_", terminal.ModHyper}, {"meta_", terminal.ModMeta}}

// controls are the characters of the keys a legacy terminal folds Ctrl into,
// from terminal.KeyCtrlA on
const controls = `abcdefghijklmnopqrstuvwxyz \[]^_`

// twins are the keypad's keys that type nothing, as the main block has them: a
// chord of the main block's is pressed by either
var twins = [...]terminal.Key{
	terminal.KeyKPEnter: terminal.KeyEnter, terminal.KeyKPLeft: terminal.KeyLeft, terminal.KeyKPRight: terminal.KeyRight,
	terminal.KeyKPUp: terminal.KeyUp, terminal.KeyKPDown: terminal.KeyDown, terminal.KeyKPPageUp: terminal.KeyPageUp,
	terminal.KeyKPPageDown: terminal.KeyPageDown, terminal.KeyKPHome: terminal.KeyHome, terminal.KeyKPEnd: terminal.KeyEnd,
	terminal.KeyKPInsert: terminal.KeyInsert, terminal.KeyKPDelete: terminal.KeyDelete,
}

// Lone reports whether k is a modifier or a lock, which goes with the next key
// and is no chord by itself
func Lone(k terminal.Key) bool {
	return k >= terminal.KeyCapsLock && k <= terminal.KeyNumLock || k >= terminal.KeyLeftShift && k <= terminal.KeyISOLevel5Shift
}

// ParseChord reads a chord as the settings spell it: terminal's name of a key
// (ctrl_b, f1, page_up), space or one character, after ctrl_, alt_, shift_,
// super_, hyper_ or meta_ for each modifier held. "" is none.
func ParseChord(s string) (Chord, error) {
	var c Chord
	for spelled := s; spelled != ""; {
		k, named := terminal.KeyByName(spelled)
		r, n := utf8.DecodeRuneInString(spelled)
		switch {
		case named && Lone(k):
			return Chord{}, fmt.Errorf("%q is a modifier or a lock, no key by itself", s)
		case named:
			c.Key = k
			return c.full(), nil
		case spelled == "space":
			c.Key, c.Rune = terminal.KeyRune, ' '
			return c, nil
		case n == len(spelled) && r != utf8.RuneError:
			c.Key, c.Rune = terminal.KeyRune, r
			return c.full(), nil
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

// full is c, spelled or pressed as a legacy terminal folds a key, as one in
// full names it: a control key its character with Ctrl, backtab Tab with Shift,
// a capital its letter with Shift
func (c Chord) full() Chord {
	lower := unicode.ToLower(c.Rune)
	switch {
	case c.Key >= terminal.KeyCtrlA && c.Key <= terminal.KeyCtrlUnderscore:
		c.Key, c.Rune, c.Mods = terminal.KeyRune, rune(controls[c.Key-terminal.KeyCtrlA]), c.Mods|terminal.ModCtrl
	case c.Key == terminal.KeyBacktab:
		c.Key, c.Mods = terminal.KeyTab, c.Mods|terminal.ModShift
	case c.Key == terminal.KeyRune && lower != c.Rune:
		c.Rune, c.Mods = lower, c.Mods|terminal.ModShift
	}
	return c
}

// presses are the chords ev presses, the first that is bound the one meant, the
// locks left out: the character Shift or AltGr makes it type; its key; where
// that key's layout is not Latin, the one it is in the base layout; and a
// keypad key's twin. A Latin layout's own keys stay where they are: Ctrl+X on
// Dvorak is no ctrl_b.
func presses(ev terminal.Event) (p [4]Chord) {
	if ev.Type != terminal.EventKey || ev.Action == terminal.KeyRelease {
		return p
	}
	held := ev.Modifiers &^ (terminal.ModCapsLock | terminal.ModNumLock)
	typed, n := utf8.DecodeRuneInString(ev.Text)
	if n == 0 || n < len(ev.Text) {
		typed = ev.Shifted
	}
	if typed != 0 && unicode.ToLower(typed) != unicode.ToLower(ev.Rune) {
		p[0] = Chord{terminal.KeyRune, typed, held &^ terminal.ModShift}
	}
	p[1] = Chord{ev.Key, ev.Rune, held}.full()
	if ev.Base != 0 && ev.Rune > unicode.MaxASCII {
		p[2] = Chord{terminal.KeyRune, ev.Base, held}
	}
	if int(ev.Key) < len(twins) && twins[ev.Key] != terminal.KeyNone {
		p[3] = Chord{twins[ev.Key], 0, held}
	}
	return p
}

// Is reports whether ev presses c
func (c Chord) Is(ev terminal.Event) bool {
	p := presses(ev)
	return c != Chord{} && slices.Contains(p[:], c)
}

// Types reports whether c is a character typed, which a program reads as text
func (c Chord) Types() bool { return c.Key == terminal.KeyRune && c.Mods&^terminal.ModShift == 0 }

// String is c as the settings spell it, which ParseChord reads back as c
func (c Chord) String() string {
	var b strings.Builder
	for _, m := range mods {
		if c.Mods&m.mod != 0 {
			b.WriteString(m.name)
		}
	}
	switch {
	case c.Key != terminal.KeyRune:
		b.WriteString(terminal.KeyName(c.Key))
	case c.Rune == ' ':
		b.WriteString("space")
	default:
		b.WriteRune(c.Rune)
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
