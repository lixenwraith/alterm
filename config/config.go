// Package config is alterm's settings, a default for every one, and the paths
// alterm finds by its roots: never by the directory it was started in.
package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/color"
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

// Command is what a client's keys ask of it: one of alterm's, or from Commands on a program of the
// settings', as Config.Programs has them
type Command int

const (
	CommandNew     Command = iota // start a session in a tab of its own
	CommandNext                   // show the next tab
	CommandPrev                   // show the one before
	CommandTabLast                // show the one its group showed before
	CommandTab1                   // show the first tab by its place on the strip, and so on
	CommandTab2
	CommandTab3
	CommandTab4
	CommandTab5
	CommandTab6
	CommandTab7
	CommandTab8
	CommandTab9
	CommandTab10
	CommandTabName     // type the tab's name
	CommandTabClose    // end every session of the tab, once that is typed
	CommandMoveNext    // move the tab a place on along the strip
	CommandMovePrev    // or back
	CommandSplitRight  // start a session in a pane at the right of the one with the focus
	CommandSplitDown   // or below it
	CommandFocusLeft   // give the focus to the pane at the left
	CommandFocusRight  // at the right
	CommandFocusUp     // above
	CommandFocusDown   // below
	CommandBorderLeft  // move the pane's border a step to the left
	CommandBorderRight // to the right
	CommandBorderUp    // up
	CommandBorderDown  // down
	CommandFill        // have the pane fill its tab, or no more
	CommandRotate      // have each pane take the place of the one before
	CommandSend1       // send the pane to the first tab, the view staying, and so on
	CommandSend2
	CommandSend3
	CommandSend4
	CommandSend5
	CommandSend6
	CommandSend7
	CommandSend8
	CommandSend9
	CommandSend10
	CommandSendNext     // to the next tab, the view following
	CommandSendPrev     // to the one before
	CommandSendNew      // to a tab of its own
	CommandGroupNew     // type a new group's name, and start a session there
	CommandGroupName    // type the group's name
	CommandGroupEnd     // end every session of the group, once that is typed
	CommandGroupNext    // show the next group
	CommandGroupPrev    // the one before
	CommandGroupLast    // the one shown before this
	CommandGroupFind    // one by a part of its name
	CommandDetach       // end the client: every session goes on
	CommandKill         // end the session of the pane with the focus
	CommandList         // list the groups, their tabs and panes, to show one
	CommandListChoose   // show the one chosen, over the list alone
	CommandListLeave    // leave the list, over it alone
	CommandPageUp       // scroll history back a page
	CommandPageDown     // and forth
	CommandLineUp       // back a line
	CommandLineDown     // and forth
	CommandTop          // to the oldest line held
	CommandLive         // back to the live screen
	CommandCopy         // the selection to the clipboard
	CommandPaste        // the clipboard to the program shown
	CommandPastePrimary // the primary selection to it
	CommandZoomIn       // the window's text a size larger
	CommandZoomOut      // and smaller
	CommandZoomReset    // back to the size it opened at
	CommandFullscreen   // the window to full screen, or back
	CommandSelect       // enter the mode that selects by keys, or leave it
	CommandSearchBack   // type a text to search back for, in the mode
	CommandSearchForth  // or forth
	CommandTextTake     // take the text typed on the strip, over it alone
	CommandTextLeave    // leave it, over it alone
	CommandTextErase    // erase its last character, over it alone
	CommandReload       // read the settings again

	CommandLeft         // the mode's cursor back a cell; from here on, the mode's alone
	CommandRight        // and forth
	CommandWordForth    // to the next word
	CommandWordBack     // to the one before
	CommandWordEnd      // to a word's end
	CommandLineStart    // to its line's start
	CommandLineFirst    // to its first letter
	CommandLineEnd      // to its end
	CommandHalfPageUp   // back half a page
	CommandHalfPageDown // and forth
	CommandViewTop      // to the view's first line
	CommandViewMiddle   // to its middle one
	CommandViewBottom   // to its last
	CommandSelectCells  // begin a selection by cells, or drop one
	CommandSelectLines  // by lines
	CommandSearchNext   // the next match the way the search went
	CommandSearchPrev   // or the other way
	CommandDrop         // drop the selection, or the match shown; with neither, leave the mode
	CommandLeave        // leave the mode
	Commands            // how many alterm has
)

// Place is where a key is pressed, a bit each: in each a key is one command's
type Place uint8

const (
	AfterPrefix Place = 1 << iota // after the prefix, or with none set alone
	Alone                         // alone, in the window, and nested where the settings have it so
	OverList                      // over the list of groups, tabs and panes
	OverText                      // over a text as it is typed on the strip
	InMode                        // in the mode that selects by keys

	pressed = AfterPrefix | Alone
)

var places = [...]Place{AfterPrefix, Alone, OverList, OverText, InMode}

// tables are the settings file's tables of keys and where those of each are pressed
var tables = [...]struct {
	name string
	at   Place
}{{"bindings", AfterPrefix | OverList | OverText}, {"chords", Alone | OverList | OverText}, {"select", InMode}}

// commands are each command's name in the settings file, where its keys are pressed, and
// its default ones in each table, a space from one to the next: in the window those other
// terminals bind, in the mode vi's, beside any that does the same and is no letter
var commands = [Commands]struct {
	name                 string
	at                   Place
	keys, chords, inMode string
}{
	CommandNew:          {"new", pressed, "c", "ctrl_shift_t", ""},
	CommandNext:         {"next", pressed, "n", "ctrl_tab", ""},
	CommandPrev:         {"prev", pressed, "p", "ctrl_shift_tab", ""},
	CommandTabLast:      {"tab_last", pressed, "", "", ""},
	CommandTab1:         {"tab_1", pressed, "", "", ""},
	CommandTab2:         {"tab_2", pressed, "", "", ""},
	CommandTab3:         {"tab_3", pressed, "", "", ""},
	CommandTab4:         {"tab_4", pressed, "", "", ""},
	CommandTab5:         {"tab_5", pressed, "", "", ""},
	CommandTab6:         {"tab_6", pressed, "", "", ""},
	CommandTab7:         {"tab_7", pressed, "", "", ""},
	CommandTab8:         {"tab_8", pressed, "", "", ""},
	CommandTab9:         {"tab_9", pressed, "", "", ""},
	CommandTab10:        {"tab_10", pressed, "", "", ""},
	CommandTabName:      {"tab_name", pressed, "", "", ""},
	CommandTabClose:     {"tab_close", pressed, "", "", ""},
	CommandMoveNext:     {"move_next", pressed, "", "", ""},
	CommandMovePrev:     {"move_prev", pressed, "", "", ""},
	CommandSplitRight:   {"split_right", pressed, "", "", ""},
	CommandSplitDown:    {"split_down", pressed, "", "", ""},
	CommandFocusLeft:    {"focus_left", pressed, "", "", ""},
	CommandFocusRight:   {"focus_right", pressed, "", "", ""},
	CommandFocusUp:      {"focus_up", pressed, "", "", ""},
	CommandFocusDown:    {"focus_down", pressed, "", "", ""},
	CommandBorderLeft:   {"border_left", pressed, "", "", ""},
	CommandBorderRight:  {"border_right", pressed, "", "", ""},
	CommandBorderUp:     {"border_up", pressed, "", "", ""},
	CommandBorderDown:   {"border_down", pressed, "", "", ""},
	CommandFill:         {"fill", pressed, "", "", ""},
	CommandRotate:       {"rotate", pressed, "", "", ""},
	CommandSend1:        {"send_1", pressed, "", "", ""},
	CommandSend2:        {"send_2", pressed, "", "", ""},
	CommandSend3:        {"send_3", pressed, "", "", ""},
	CommandSend4:        {"send_4", pressed, "", "", ""},
	CommandSend5:        {"send_5", pressed, "", "", ""},
	CommandSend6:        {"send_6", pressed, "", "", ""},
	CommandSend7:        {"send_7", pressed, "", "", ""},
	CommandSend8:        {"send_8", pressed, "", "", ""},
	CommandSend9:        {"send_9", pressed, "", "", ""},
	CommandSend10:       {"send_10", pressed, "", "", ""},
	CommandSendNext:     {"send_next", pressed, "", "", ""},
	CommandSendPrev:     {"send_prev", pressed, "", "", ""},
	CommandSendNew:      {"send_new", pressed, "", "", ""},
	CommandGroupNew:     {"group_new", pressed, "", "", ""},
	CommandGroupName:    {"group_name", pressed, "", "", ""},
	CommandGroupEnd:     {"group_end", pressed, "", "", ""},
	CommandGroupNext:    {"group_next", pressed, "", "", ""},
	CommandGroupPrev:    {"group_prev", pressed, "", "", ""},
	CommandGroupLast:    {"group_last", pressed, "", "", ""},
	CommandGroupFind:    {"group_find", pressed, "", "", ""},
	CommandDetach:       {"detach", pressed, "d", "", ""},
	CommandKill:         {"kill", pressed, "&", "", ""},
	CommandList:         {"list", pressed | OverList, "s", "", ""},
	CommandListChoose:   {"list_choose", OverList, "enter", "", ""},
	CommandListLeave:    {"list_leave", OverList, "escape", "", ""},
	CommandPageUp:       {"page_up", pressed | InMode, "page_up", "shift_page_up", "ctrl_b page_up"},
	CommandPageDown:     {"page_down", pressed | InMode, "page_down", "shift_page_down", "ctrl_f page_down"},
	CommandLineUp:       {"line_up", pressed | OverList | InMode, "up", "ctrl_shift_up", "k up"},
	CommandLineDown:     {"line_down", pressed | OverList | InMode, "down", "ctrl_shift_down", "j down"},
	CommandTop:          {"top", pressed | InMode, "home", "shift_home", "g ctrl_home"},
	CommandLive:         {"live", pressed | InMode, "end", "shift_end", "G ctrl_end"},
	CommandCopy:         {"copy", pressed | InMode, "y", "ctrl_shift_c", "y enter"},
	CommandPaste:        {"paste", pressed, "]", "ctrl_shift_v", ""},
	CommandPastePrimary: {"paste_primary", pressed, "}", "shift_insert", ""},
	CommandZoomIn:       {"zoom_in", pressed, "=", "ctrl_= ctrl_+", ""},
	CommandZoomOut:      {"zoom_out", pressed, "-", "ctrl_-", ""},
	CommandZoomReset:    {"zoom_reset", pressed, "0", "ctrl_0", ""},
	CommandFullscreen:   {"fullscreen", pressed, "f", "", ""},
	CommandSelect:       {"select", pressed, "[ space", "ctrl_shift_space", ""},
	CommandSearchBack:   {"search_back", pressed | InMode, "?", "ctrl_shift_f", "?"},
	CommandSearchForth:  {"search_forth", pressed | InMode, "/", "", "/"},
	CommandTextTake:     {"text_take", OverText, "enter", "", ""},
	CommandTextLeave:    {"text_leave", OverText, "escape", "", ""},
	CommandTextErase:    {"text_erase", OverText, "backspace", "", ""},
	CommandReload:       {"reload", pressed, "", "", ""},
	CommandLeft:         {"left", InMode, "", "", "h left"},
	CommandRight:        {"right", InMode, "", "", "l right"},
	CommandWordForth:    {"word_forth", InMode, "", "", "w ctrl_right"},
	CommandWordBack:     {"word_back", InMode, "", "", "b ctrl_left"},
	CommandWordEnd:      {"word_end", InMode, "", "", "e"},
	CommandLineStart:    {"line_start", InMode, "", "", "0 home"},
	CommandLineFirst:    {"line_first", InMode, "", "", "^ _"},
	CommandLineEnd:      {"line_end", InMode, "", "", "$ end"},
	CommandHalfPageUp:   {"half_page_up", InMode, "", "", "ctrl_u"},
	CommandHalfPageDown: {"half_page_down", InMode, "", "", "ctrl_d"},
	CommandViewTop:      {"view_top", InMode, "", "", "H"},
	CommandViewMiddle:   {"view_middle", InMode, "", "", "M"},
	CommandViewBottom:   {"view_bottom", InMode, "", "", "L"},
	CommandSelectCells:  {"select_cells", InMode, "", "", "v space"},
	CommandSelectLines:  {"select_lines", InMode, "", "", "V"},
	CommandSearchNext:   {"search_next", InMode, "", "", "n f3"},
	CommandSearchPrev:   {"search_prev", InMode, "", "", "N shift_f3"},
	CommandDrop:         {"drop", InMode, "", "", "escape"},
	CommandLeave:        {"leave", InMode, "", "", "q"},
}

func (c Command) String() string { return commands[c].name }

// at is where c's keys are pressed: a program's as most commands' are
func (c Command) at() Place {
	if c < Commands {
		return commands[c].at
	}
	return pressed
}

// Program is one of the settings' that keys run, by its name there: in a tab of its own, or with
// no terminal
type Program struct {
	Name string
	Run  []string // the program and its arguments
	Tab  bool
}

// programPlaces are where one runs as the settings file names them
var programPlaces = [...]string{"tab", "background"}

// MaxHistory bounds the lines of history a session keeps
const MaxHistory = 1_000_000

// textLeast and textMost bound text_size, as the window does: its font's smallest strike,
// and four times its largest
const textLeast, textMost = 12, 96

// TextSizes are the pixels a line is tall at each step of the window's zoom, the display's
// own, of which density make one of text_size's: those its font draws whole, a strike's or
// a whole multiple of the largest's, as far as the window takes them. Any size between two
// is the strike below it stretched, its edges gray.
func TextSizes(density float64) []int {
	sizes := []int{textLeast, 16}
	for size := 24; float64(size) <= textMost*density; size += 24 {
		sizes = append(sizes, size)
	}
	return sizes
}

// Config is every setting
type Config struct {
	Frontend        Frontend
	Maximized       bool              // the window opens filling its screen
	VSync           bool              // each frame of the window's waits for the screen's refresh
	TextSize        int               // the pixels a line is tall as the window opens, on Windows times its display's scale
	FallbackFonts   []string          // the window's fonts for what Hack lacks: whole paths, some with a # and a face's number
	Strip           Strip             // when the strip of tabs has a row of its own, and what stands on it
	Panes           Panes             // how the lines between a tab's panes are drawn, and how far one moves
	Pointer         Pointer           // who takes the pointer nested
	PointerModifier terminal.Modifier // held, gives alterm the pointer a program takes
	ZoomModifier    terminal.Modifier // held, has the wheel zoom the window; 0, it never does
	KeyForm         KeyForm           // how keys are asked for nested
	NestedChords    bool              // Chords count nested too
	Unsent          string            // what the strip says of those of the file's that do not arrive as bytes, "" for nothing
	Shell           string            // the program a new session runs; empty for the user's shell
	History         int               // the lines of history a session keeps
	ProgramCopy     bool              // a program may set the clipboard and the primary selection
	Prefix          Chord             // the key that leads a command; none, the bindings are pressed alone
	Bindings        Keys              // each command's keys after the prefix
	Chords          Keys              // each command's keys pressed alone, in the window, and nested with NestedChords
	Select          Keys              // each command's keys in the mode that selects, pressed alone
	Programs        []Program         // those that keys run, by their names' order
	Links           Links
	Colors          Colors
	File            string // the settings file read, its whole path, "" for none
}

// Panes are the lines between a tab's panes: their style, that over it of those at the pane with
// the focus, and the cells a border moves by
type Panes struct {
	Line, Focused Style
	Step          int
}

// stepMost bounds the cells a border moves by
const stepMost = 100

// Colors are the window's own, under those a program sets: its foreground and background, and
// the first sixteen of its palette
type Colors struct {
	Foreground, Background color.RGB
	Palette                [16]color.RGB
}

// drawn are the colors a window draws in by itself
func drawn() (c Colors) {
	c.Foreground, c.Background = terminal.CellColors(terminal.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})
	for i := range c.Palette {
		c.Palette[i], _ = terminal.CellColors(terminal.Cell{Fg: color.RGB{R: uint8(i)}, Attrs: terminal.AttrFg256})
	}
	return c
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

// Keys are the keys of each command, and behind alterm's of each of the settings' programs, none
// where it is unbound
type Keys [][]Chord

// file is the settings file's keys as it spells them
type file struct {
	Frontend        string   `toml:"frontend"`
	Maximized       bool     `toml:"maximized"`
	VSync           bool     `toml:"vsync"`
	TextSize        int      `toml:"text_size"`
	FallbackFonts   []string `toml:"fallback_fonts"`
	Pointer         string   `toml:"pointer"`
	PointerModifier string   `toml:"pointer_modifier"`
	ZoomModifier    string   `toml:"zoom_modifier"`
	KeyForm         string   `toml:"key_form"`
	NestedChords    bool     `toml:"nested_chords"`
	Shell           string   `toml:"shell"`
	History         int      `toml:"history"`
	ProgramCopy     bool     `toml:"program_copy"`
	Prefix          string   `toml:"prefix"`
	Bindings        spelled  `toml:"bindings"`
	Chords          spelled  `toml:"chords"`
	Select          spelled  `toml:"select"`
	Programs        map[string]struct {
		Run   []string `toml:"run"`
		Place *string  `toml:"place"`
	} `toml:"programs"`
	Strip strip `toml:"strip"`
	Panes struct {
		Line    styled `toml:"line"`
		Focused styled `toml:"focused"`
		Step    int    `toml:"step"`
	} `toml:"panes"`
	Links struct {
		Modifier string   `toml:"modifier"`
		Schemes  []string `toml:"schemes"`
		Opener   []string `toml:"opener"`
	} `toml:"links"`
	Colors struct {
		Foreground string   `toml:"foreground"`
		Background string   `toml:"background"`
		Palette    []string `toml:"palette"`
	} `toml:"colors"`
}

// spelled is a table of keys as the settings file has it: each command's by its name
type spelled map[string][]string

// keys are f's tables of keys, as tables names them
func (f *file) keys() [len(tables)]*spelled { return [...]*spelled{&f.Bindings, &f.Chords, &f.Select} }

// onWindows is whether this build's defaults are Windows' own
const onWindows = runtime.GOOS == "windows"

// defaults is every key as a file setting none reads, on Windows or elsewhere. Only
// there has full screen chords: an X window's manager has its own, and programs read F11.
func defaults(windows bool) file {
	f := file{Frontend: frontends[FrontendAuto], VSync: true, TextSize: 24, Pointer: pointers[PointerTerminal], PointerModifier: "shift",
		ZoomModifier: "ctrl", KeyForm: keyForms[KeysFull], History: 100000, ProgramCopy: true, Prefix: "ctrl_b"}
	for i, keys := range f.keys() {
		*keys = make(spelled)
		for _, c := range commands {
			if c.at&tables[i].at != 0 {
				(*keys)[c.name] = strings.Fields([...]string{c.keys, c.chords, c.inMode}[i])
			}
		}
	}
	f.Strip.Row, f.Strip.At, f.Strip.Align, f.Strip.Tab.Text = stripRows[RowAlways], stripAts[0], aligns[0], " {number}{ title}{marks} "
	f.Panes.Focused.Style, f.Panes.Step = "#00cd00", 5
	f.Links.Modifier, f.Links.Schemes, f.Links.Opener = "ctrl", []string{"http", "https"}, []string{"xdg-open"}
	own := drawn()
	f.Colors.Foreground, f.Colors.Background = own.Foreground.Hex(), own.Background.Hex()
	for _, c := range own.Palette {
		f.Colors.Palette = append(f.Colors.Palette, c.Hex())
	}
	if windows {
		f.Links.Opener = []string{"rundll32", "url.dll,FileProtocolHandler"}
		f.Chords[commands[CommandFullscreen].name] = []string{"f11", "alt_enter"}
	}
	return f
}

// Default is alterm with no settings file
func Default() Config {
	cfg, faults := defaults(onWindows).config([len(tables)]spelled{})
	if len(faults) > 0 {
		panic("config: a default is refused: " + faults[0].why)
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
// default, and one alterm has no setting for is refused by name. The path is made
// whole, as the server that reads the file again runs in another directory.
func Load(path string) (Config, error) {
	named := path != ""
	if !named {
		if path = Path(); path == "" {
			return Default(), nil
		}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return Config{}, fmt.Errorf("settings: %w", err)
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

// Again is the settings as a start would read them now: of the file cfg is of, or where that was
// not named the one there is by now. What is no file any more, as a pipe, may never end: it is refused.
func (cfg *Config) Again() (Config, error) {
	path := cfg.File
	if path == Path() {
		path = ""
	}
	if info, err := os.Stat(cmp.Or(path, Path())); err == nil && !info.Mode().IsRegular() {
		return Config{}, fmt.Errorf("settings: %w", &fs.PathError{Op: "read", Path: cmp.Or(path, Path()), Err: errors.New("it is no file")})
	}
	return Load(path)
}

// Keep has cfg, read as a client runs, hold what waits for a start as was, which that runs with,
// has it, and names what of it is another now: alterm's own settings, and the server's
func (cfg *Config) Keep(was *Config) (own, servers []string) {
	for _, s := range [...]struct {
		name string
		same bool
		of   *[]string
	}{
		{"frontend", cfg.Frontend == was.Frontend, &own}, {"maximized", cfg.Maximized == was.Maximized, &own},
		{"vsync", cfg.VSync == was.VSync, &own},
		{"fallback_fonts", slices.Equal(cfg.FallbackFonts, was.FallbackFonts), &own},
		{"shell", cfg.Shell == was.Shell, &servers}, {"history", cfg.History == was.History, &servers},
	} {
		if !s.same {
			*s.of = append(*s.of, s.name)
		}
	}
	cfg.Frontend, cfg.Maximized, cfg.VSync, cfg.FallbackFonts, cfg.Shell, cfg.History = was.Frontend, was.Maximized, was.VSync, was.FallbackFonts, was.Shell, was.History
	return own, servers
}

// Refusal is why a settings file is refused: what is wrong there, from its first line on
type Refusal []Fault

// Fault is what is wrong on a line of a settings file, 0 for what stands on none
type Fault struct {
	Line int
	Why  string
}

func (r Refusal) Error() string {
	var b strings.Builder
	for i, f := range r {
		if i > 0 {
			b.WriteByte('\n')
		}
		if f.Line > 0 {
			fmt.Fprintf(&b, "line %d: ", f.Line)
		}
		b.WriteString(f.Why)
	}
	return b.String()
}

// fault is a setting refused: its key, that of the one it is refused for, "" for none, and why
type fault struct{ key, beside, why string }

// refusal is faults of the settings in data, by the line of each one's key, or where that is not
// set of the one beside it, or of what holds it
func refusal(data []byte, faults []fault) (r Refusal) {
	at := lines(data)
	for _, f := range faults {
		line := cmp.Or(at[f.key], at[f.beside])
		for key, i := f.key, 0; line == 0 && i >= 0; line = at[key] {
			if i = strings.LastIndexAny(key, ".["); i >= 0 {
				key = key[:i]
			}
		}
		r = append(r, Fault{line, f.why})
	}
	slices.SortStableFunc(r, func(a, b Fault) int {
		return cmp.Compare(cmp.Or(a.Line, math.MaxInt), cmp.Or(b.Line, math.MaxInt))
	})
	return r
}

// numbers are those of a list's elements in a key's path, which an unknown key is named without
var numbers = regexp.MustCompile(`\[\d+\]`)

// lines is the line each key stands on first of settings that parse, by its path, as strip.left[0].text
func lines(data []byte) map[string]int {
	at, tables, lex, t := map[string]int{}, map[string]int{}, toml.NewLexer(data), toml.Token{}
	next := func() {
		for t = lex.NextToken(); t.Type == toml.TokenComment; t = lex.NextToken() {
		}
	}
	note := func(path string) string {
		for _, p := range [...]string{path, numbers.ReplaceAllString(path, "")} {
			at[p] = cmp.Or(at[p], t.Line)
		}
		return path
	}
	key := func(under string) string {
		for {
			under = note(strings.TrimPrefix(under+"."+toml.Key{t.Literal}.String(), "."))
			if next(); t.Type != toml.TokenDot {
				return under
			}
			next()
		}
	}
	var value func(path string)
	value = func(path string) {
		if open := t.Type; open == toml.TokenLBracket || open == toml.TokenLBrace {
			next()
			for n := 0; t.Type != toml.TokenRBracket && t.Type != toml.TokenRBrace && t.Type != toml.TokenEOF; {
				switch {
				case t.Type == toml.TokenComma || t.Type == toml.TokenNewline:
					next()
				case open == toml.TokenLBrace:
					k := key(path)
					next() // past the =
					value(k)
				default:
					value(note(fmt.Sprintf("%s[%d]", path, n)))
					n++
				}
			}
		}
		next()
	}
	under := ""
	for next(); t.Type != toml.TokenEOF; {
		switch t.Type {
		case toml.TokenNewline:
			next()
		case toml.TokenLBracket:
			next()
			listed := t.Type == toml.TokenLBracket
			if listed {
				next()
			}
			if under = key(""); listed {
				tables[under]++
				under = note(fmt.Sprintf("%s[%d]", under, tables[under]-1))
			}
			for t.Type == toml.TokenRBracket {
				next()
			}
		default:
			k := key(under)
			next()
			value(k)
		}
	}
	return at
}

// itsLine is the line in what the parser says of a file, which for some is the one after, and for
// some is not said
var itsLine = regexp.MustCompile(` (?:at )?line \d+`)

// unparsed is why settings do not parse, by the first of their lines with which they do not for that
func unparsed(data []byte, why error) Refusal {
	lines := bytes.SplitAfter(data, []byte("\n"))
	n := sort.Search(len(lines)-1, func(n int) bool {
		_, err := toml.NewParser(bytes.Join(lines[:n+1], nil)).Parse()
		return err != nil && err.Error() == why.Error()
	})
	return Refusal{{n + 1, itsLine.ReplaceAllString(why.Error(), "")}}
}

// read is f with what data sets over it: each key it names over the default
func (f file) read(data []byte) (Config, error) {
	tree, err := toml.NewParser(data).Parse()
	if err != nil {
		return Config{}, unparsed(data, err)
	}
	if was, ok := tree["strip"].(string); ok {
		return Config{}, refusal(data, []fault{{key: "strip", why: fmt.Sprintf("strip: it is a table now, [strip], and in that row = %q", was)}})
	}
	for _, t := range tables { // one key is a list of one
		keys, _ := tree[t.name].(map[string]any)
		for command, key := range keys {
			if key, ok := key.(string); ok {
				keys[command] = []any{key}
			}
		}
	}
	was := f
	for _, keys := range f.keys() {
		*keys = nil
	}
	if err := toml.Decode(tree, &f); err != nil {
		key, _, _ := strings.Cut(err.Error(), ": ")
		return Config{}, refusal(data, []fault{{key: key, why: err.Error()}})
	}
	unknown, given := toml.Unmapped(tree, &f), [len(tables)]spelled{f.Bindings, f.Chords, f.Select} // as the file has them, with no default beside
	for i, keys := range was.keys() {
		set := f.keys()[i]
		for name := range *set {
			_, ok := (*keys)[name]
			if _, program := f.Programs[name]; !ok && (!program || tables[i].at&pressed == 0) {
				unknown = append(unknown, toml.Key{tables[i].name, name})
			}
		}
		maps.Copy(*keys, *set)
		*set = *keys
	}
	if len(unknown) > 0 {
		slices.SortFunc(unknown, slices.Compare)
		var faults []fault
		for _, key := range unknown {
			faults = append(faults, fault{key: key.String(), why: toml.UnknownKeys{key}.Error()})
		}
		return Config{}, refusal(data, faults)
	}
	cfg, faults := f.config(given)
	if len(faults) > 0 {
		return Config{}, refusal(data, faults)
	}
	cfg.Unsent = cfg.unsent(given[1])
	return cfg, nil
}

// config is the Config f spells, and each value it cannot be. Of its keys those given are a
// file's, which come ahead of any that a command has by default.
func (f file) config(given [len(tables)]spelled) (Config, []fault) {
	var faults []fault
	clash := func(key, beside, format string, v ...any) {
		faults = append(faults, fault{key, beside, key + ": " + fmt.Sprintf(format, v...)})
	}
	refuse := func(key, format string, v ...any) { clash(key, "", format, v...) }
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
	cfg := Config{Shell: f.Shell, History: f.History, ProgramCopy: f.ProgramCopy, Maximized: f.Maximized, VSync: f.VSync, TextSize: f.TextSize, FallbackFonts: f.FallbackFonts, NestedChords: f.NestedChords,
		Frontend: Frontend(pick("frontend", f.Frontend, frontends[:])), Pointer: Pointer(pick("pointer", f.Pointer, pointers[:])),
		KeyForm: KeyForm(pick("key_form", f.KeyForm, keyForms[:])), Strip: f.Strip.read(refuse, pick, within)}
	within("history", f.History, 0, MaxHistory)
	within("text_size", f.TextSize, textLeast, textMost)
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
	for _, font := range f.FallbackFonts {
		if !filepath.IsAbs(font) {
			refuse("fallback_fonts", "%q is not a file's whole path", font)
		}
	}
	colored := func(key, spelled string) color.RGB {
		c, ok := parseColor(spelled)
		if !ok {
			refuse(key, "%q is no color as \"#rrggbb\" is", spelled)
		}
		return c
	}
	cfg.Colors.Foreground, cfg.Colors.Background = colored("colors.foreground", f.Colors.Foreground), colored("colors.background", f.Colors.Background)
	if n := len(f.Colors.Palette); n != len(cfg.Colors.Palette) {
		refuse("colors.palette", "it has %d colors, not %d", n, len(cfg.Colors.Palette))
	}
	for i, spelled := range f.Colors.Palette[:min(len(f.Colors.Palette), len(cfg.Colors.Palette))] {
		cfg.Colors.Palette[i] = colored("colors.palette", spelled)
	}
	within("panes.step", f.Panes.Step, 1, stepMost)
	cfg.Panes = Panes{styleOf(refuse, "panes.line", f.Panes.Line), styleOf(refuse, "panes.focused", f.Panes.Focused), f.Panes.Step}
programs:
	for _, name := range slices.Sorted(maps.Keys(f.Programs)) {
		p, key, place := f.Programs[name], toml.Key{"programs", name}.String(), 0
		for c := range Commands {
			if commands[c].name == name {
				refuse(key, "it is a command's name")
				continue programs
			}
		}
		if p.Place != nil {
			place = pick(key+".place", *p.Place, programPlaces[:])
		}
		if len(p.Run) == 0 || p.Run[0] == "" {
			refuse(key+".run", "it names no program")
		}
		cfg.Programs = append(cfg.Programs, Program{name, p.Run, place == 0})
	}
	var err error
	if cfg.Prefix, err = ParseChord(f.Prefix); err != nil {
		refuse("prefix", "%v", err)
	}
	type key struct {
		Chord
		at Place
	}
	owner := make(map[key]Command)
	for _, keys := range cfg.keys() {
		*keys = make(Keys, int(Commands)+len(cfg.Programs))
	}
	bind := func(i int, c Command, given bool) {
		name, at := toml.Key{tables[i].name, cfg.name(c)}.String(), c.at()&tables[i].at
		if at&AfterPrefix != 0 && f.Prefix == "" { // pressed alone, as the window's chords are
			at |= Alone
		}
		for _, spelled := range (*f.keys()[i])[cfg.name(c)] {
			k, err := ParseChord(spelled)
			if err == nil && k == (Chord{}) {
				continue
			}
			taken := slices.IndexFunc(places[:], func(p Place) bool {
				o, ok := owner[key{k, p}]
				return at&p != 0 && ok && o != c
			})
			leads := k == cfg.Prefix && at != InMode // there, pressed twice it is the mode's
			switch {
			case err != nil:
				refuse(name, "%v", err)
			case !given && (leads || taken >= 0): // the file has it for something else
			case leads:
				clash(name, "prefix", "%s is the prefix, which pressed twice is sent to the program", k)
			case at&Alone != 0 && k.Types():
				clash(name, "prefix", "%s types, which a key pressed alone must not", k)
			case at&OverText != 0 && k.Types():
				refuse(name, "%s types, which over a text typed is that text", k)
			case taken >= 0:
				refuse(name, "%s is %s's key", k, cfg.name(owner[key{k, places[taken]}]))
			default:
				keys := *cfg.keys()[i]
				keys[c] = append(keys[c], k)
				for _, p := range places {
					if at&p != 0 {
						owner[key{k, p}] = c
					}
				}
			}
		}
	}
	for _, byFile := range [...]bool{true, false} {
		for i := range tables {
			for c := range Commands + Command(len(cfg.Programs)) {
				if _, set := given[i][cfg.name(c)]; set == byFile {
					bind(i, c, byFile)
				}
			}
		}
	}
	return cfg, faults
}

// keys are cfg's keys, as tables names those the settings file has
func (cfg *Config) keys() [len(tables)]*Keys {
	return [...]*Keys{&cfg.Bindings, &cfg.Chords, &cfg.Select}
}

// Command is the command of those whose keys are pressed at the place at that ev is a key of
func (k Keys) Command(ev terminal.Event, at Place) (Command, bool) {
	for _, p := range presses(ev) {
		if p == (Chord{}) {
			continue
		}
		for c, keys := range k {
			if slices.Contains(keys, p) && Command(c).at()&at != 0 {
				return Command(c), true
			}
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

// ParseChord reads a chord as the settings spell it: terminal's name of a key
// (ctrl_b, f1, page_up), space or one character, after ctrl_, alt_, shift_,
// super_, hyper_ or meta_ for each modifier held. "" is none.
func ParseChord(s string) (Chord, error) {
	var c Chord
	for spelled := s; spelled != ""; {
		k, named := terminal.KeyByName(spelled)
		r, n := utf8.DecodeRuneInString(spelled)
		switch {
		case named && terminal.LoneKey(k):
			return Chord{}, fmt.Errorf("%q is a modifier or a lock, no key by itself", s)
		case named:
			return unfolded(k, 0, c.Mods), nil
		case spelled == "space":
			return Chord{terminal.KeyRune, ' ', c.Mods}, nil
		case n == len(spelled) && r != utf8.RuneError:
			return unfolded(terminal.KeyRune, r, c.Mods), nil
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

// unfolded is the chord a key is with the modifiers held, spelled or pressed, as one in full
// names it where a legacy terminal folds it. A key reported in full is unfolded as well: some
// layouts type a capital with no Shift, and its spelling names the letter with it.
func unfolded(k terminal.Key, r rune, held terminal.Modifier) Chord {
	ev := terminal.UnfoldKey(terminal.Event{Key: k, Rune: r, Modifiers: held})
	return Chord{ev.Key, ev.Rune, ev.Modifiers}
}

// presses are the chords ev presses, the first that is bound the one meant, the
// locks left out: the character Shift or AltGr makes it type; its key; where
// that key's layout is not Latin, the one it is in the base layout; and the
// twin of a keypad key that types nothing. A Latin layout's own keys stay where
// they are: Ctrl+X on Dvorak is no ctrl_b.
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
	p[1] = unfolded(ev.Key, ev.Rune, held)
	if ev.Base != 0 && ev.Rune > unicode.MaxASCII {
		p[2] = Chord{terminal.KeyRune, ev.Base, held}
	}
	if twin, types := terminal.KeypadTwin(ev.Key); twin != terminal.KeyNone && types == 0 {
		p[3] = Chord{twin, 0, held}
	}
	return p
}

// shifts is each digit and mark of a US keyboard, and behind it what Shift types there
const shifts = "1!2@3#4$5%6^7&8*9(0)-_=+[{]}\\|;:'\",<.>/?`~"

// InBytes is how c arrives from a terminal that sends its keys as bytes, asked for them in form:
// "" for as itself. It names another chord where every such terminal sends that one.
func (c Chord) InBytes(form KeyForm) string {
	const lost, another = "does not come", "comes as another key"
	alt, ctrl, shift := c.Mods&terminal.ModAlt, c.Mods&terminal.ModCtrl, c.Mods&terminal.ModShift
	if c.Mods != alt|ctrl|shift {
		return lost
	}
	as := c
	switch key, char := terminal.KeypadTwin(c.Key); {
	case key != terminal.KeyNone:
		if as = unfolded(key, char, c.Mods); as.InBytes(form) != "" {
			return another
		}
	case c.Key == terminal.KeyMenu, c.Key == terminal.KeyKPBegin: // which only a key in full has a name for
		if form == KeysLegacy || c.Mods != 0 {
			return lost
		}
	case c.Key == terminal.KeyEscape, c.Key == terminal.KeyEnter, c.Key == terminal.KeyBackspace:
		as.Mods = alt
	case c.Key == terminal.KeyTab:
		as.Mods = alt | shift
	case c.Key > terminal.KeyF12:
		return lost
	case c.Key != terminal.KeyRune:
	case c.Rune == ' ':
		as.Mods = alt | ctrl
	case ctrl != 0 && c.Rune >= 'a' && c.Rune <= 'z':
		k, _ := terminal.ControlKey(c.Rune)
		as = unfolded(k, 0, alt)
	case ctrl != 0 && (shift != 0 || !strings.ContainsRune(`\]^_`, c.Rune)):
		return another
	case alt != 0 && (c.Rune == '[' || c.Rune == 'o' && shift != 0): // which begin a sequence
		return lost
	case shift != 0 && unicode.ToUpper(c.Rune) == c.Rune:
		types := "comes as what Shift types"
		if i := strings.IndexRune(shifts, c.Rune); i >= 0 && i%2 == 0 {
			types += ", as " + Chord{c.Key, rune(shifts[i+1]), alt}.String() + ","
		}
		return types
	}
	if as == c {
		return ""
	}
	return "comes as " + as.String()
}

// unsent is what the strip says of the first command, or program, that the settings file binds in
// [chords], as bound has it, and none of whose keys there arrives from a terminal that sends them
// as bytes. Those a command has by default are a window's, and are not told of.
func (cfg *Config) unsent(bound spelled) string {
	for c, keys := range cfg.Chords {
		name := cfg.name(Command(c))
		if _, set := bound[name]; set && len(keys) > 0 && !slices.ContainsFunc(keys, func(k Chord) bool { return k.InBytes(cfg.KeyForm) == "" }) {
			return fmt.Sprintf("%s: %s %s in this terminal", toml.Key{"chords", name}, keys[0], keys[0].InBytes(cfg.KeyForm))
		}
	}
	return ""
}

// name is c's in the settings file, a program's as that has it
func (cfg *Config) name(c Command) string {
	if c < Commands {
		return commands[c].name
	}
	return cfg.Programs[c-Commands].Name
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
