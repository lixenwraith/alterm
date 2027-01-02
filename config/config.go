// Package config is alterm's settings, a default for every one, and the paths
// alterm finds by its roots: by the directory it was started in the settings file
// alone, and that last.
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
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm"
	"github.com/lixenwraith/color"
	conf "github.com/lixenwraith/config"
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
	CommandTabName      // type the tab's name
	CommandTabClose     // end every session of the tab, once that is typed
	CommandMoveNext     // move the tab a place on along the strip
	CommandMovePrev     // or back
	CommandMoveGroup    // type the name of a group, and move the tab there, the view staying
	CommandSplitRight   // start a session in a pane at the right of the one with the focus
	CommandSplitDown    // or below it
	CommandFocusLeft    // give the focus to the pane at the left
	CommandFocusRight   // at the right
	CommandFocusUp      // above
	CommandFocusDown    // below
	CommandSwapLeft     // have the pane change places with the one at the left
	CommandSwapRight    // at the right
	CommandSwapUp       // above
	CommandSwapDown     // below
	CommandBorderLeft   // move the pane's border a step to the left
	CommandBorderRight  // to the right
	CommandBorderUp     // up
	CommandBorderDown   // down
	CommandFill         // have the pane fill its tab, or no more
	CommandRotate       // have each pane take the place of the one before
	CommandLayoutBeside // have the tab's panes lie side by side
	CommandLayoutBelow  // one below another
	CommandLayoutTiled  // in rows of as many
	CommandLayoutMain   // the one with the focus in the left half, the rest one below another beside it
	CommandSync         // have what is typed in one of them typed in each, or no more
	CommandMenu         // open the menu of the pane with the focus
	CommandInterrupt    // type Ctrl+C in it
	CommandRespawn      // start a session in its place, and end its own
	CommandPass         // give its program the next key, whatever that is here
	CommandPin          // pin it at the first place that is free, or no more
	CommandPin1         // go to the pane pinned at the first place, and so on
	CommandPin2
	CommandPin3
	CommandPin4
	CommandPin5
	CommandPin6
	CommandPin7
	CommandPin8
	CommandPin9
	CommandPin10
	CommandSend1 // send the pane to the first tab, the view staying, and so on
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
	CommandSendGroup    // to one in the group whose name is typed, the view staying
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
	CommandKeys         // list every command with its keys and what it does, to run one
	CommandListChoose   // show the one chosen, over the list alone
	CommandListLeave    // leave the list, over it alone
	CommandListChange   // change the keys of the one chosen, over the keys window alone
	CommandPageUp       // scroll history back a page
	CommandPageDown     // and forth
	CommandLineUp       // back a line
	CommandLineDown     // and forth
	CommandTop          // to the oldest line held
	CommandLive         // back to the live screen
	CommandCopy         // the selection to the clipboard
	CommandPaste        // the clipboard to the program shown
	CommandPastePrimary // the primary selection to it
	CommandCopyList     // list the copies kept, to paste one
	CommandZoomIn       // the window's text a size larger
	CommandZoomOut      // and smaller
	CommandZoomReset    // back to the size it opened at
	CommandFullscreen   // the window to full screen, or back
	CommandSelect       // enter the mode that selects by keys, or leave it
	CommandSearchBack   // type a text to search back for, in the mode
	CommandSearchForth  // or forth
	CommandPromptPrev   // to the shell's prompt before
	CommandPromptNext   // or to the one after
	CommandFailedPrev   // to the last command that failed, in the mode, and then to the one before it
	CommandOutputSelect // select there what the last command printed, or the one shown or at the cursor
	CommandOutputCopy   // that to the clipboard
	CommandLineSelect   // select its command line
	CommandLineCopy     // that to the clipboard
	CommandTextTake     // take the text typed on the strip, over it alone
	CommandTextLeave    // leave it, over it alone
	CommandTextErase    // erase its last character, over it alone
	CommandCursorFind   // mark where the cursor is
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

// Place is where a key is pressed: in each a key is one command's
type Place uint8

const (
	AfterPrefix Place = iota // after the prefix, or with none set alone
	Alone                    // alone, in the window, and nested where the settings have it so
	OverList                 // over the list of groups, tabs and panes, or of copies
	OverText                 // over a text as it is typed on the strip
	InMode                   // in the mode that selects by keys
	Places                   // how many there are
)

// table is one of the settings file's tables of keys under [keys], by its place in tables
type table uint8

const (
	inGroup table = iota
	inTab
	inShow
	inPane
	inLayout
	inSend
	inPin
	inView
	inShell
	inClipboard
	inWindow
	inAlterm
	inProgram // the settings' own
	inList
	inText
	inSelect
)

// tabled is a table's name, and where its keys are pressed: at AfterPrefix behind the prefix where a key's spelling says
// so, and else alone
type tabled struct {
	name string
	at   Place
}

var tables = [...]tabled{inGroup: {"group", AfterPrefix}, inTab: {"tab", AfterPrefix}, inShow: {"show", AfterPrefix}, inPane: {"pane", AfterPrefix}, inLayout: {"layout", AfterPrefix},
	inSend: {"send", AfterPrefix}, inPin: {"pin", AfterPrefix}, inView: {"view", AfterPrefix}, inShell: {"shell", AfterPrefix}, inClipboard: {"clipboard", AfterPrefix}, inWindow: {"window", AfterPrefix},
	inAlterm: {"alterm", AfterPrefix}, inProgram: {"program", AfterPrefix}, inList: {"list", OverList}, inText: {"text", OverText}, inSelect: {"select", InMode}}

// named is a command's name in a table of keys
type named struct {
	in   table
	name string
}

// commands are each command's names in the settings file, the first of them the one it is called by. Its default keys
// are in alterm.toml.default: in the window those other terminals bind, in the mode vi's, beside any that does the same and is
// no letter.
var commands = [Commands][]named{
	CommandNew:          {{inTab, "new"}},
	CommandNext:         {{inTab, "next"}},
	CommandPrev:         {{inTab, "prev"}},
	CommandTabLast:      {{inTab, "last"}},
	CommandTab1:         {{inShow, "tab_1"}},
	CommandTab2:         {{inShow, "tab_2"}},
	CommandTab3:         {{inShow, "tab_3"}},
	CommandTab4:         {{inShow, "tab_4"}},
	CommandTab5:         {{inShow, "tab_5"}},
	CommandTab6:         {{inShow, "tab_6"}},
	CommandTab7:         {{inShow, "tab_7"}},
	CommandTab8:         {{inShow, "tab_8"}},
	CommandTab9:         {{inShow, "tab_9"}},
	CommandTab10:        {{inShow, "tab_10"}},
	CommandTabName:      {{inTab, "name"}},
	CommandTabClose:     {{inTab, "close"}},
	CommandMoveNext:     {{inTab, "move_next"}},
	CommandMovePrev:     {{inTab, "move_prev"}},
	CommandMoveGroup:    {{inTab, "move_group"}},
	CommandSplitRight:   {{inPane, "split_right"}},
	CommandSplitDown:    {{inPane, "split_down"}},
	CommandFocusLeft:    {{inPane, "focus_left"}},
	CommandFocusRight:   {{inPane, "focus_right"}},
	CommandFocusUp:      {{inPane, "focus_up"}},
	CommandFocusDown:    {{inPane, "focus_down"}},
	CommandSwapLeft:     {{inLayout, "swap_left"}},
	CommandSwapRight:    {{inLayout, "swap_right"}},
	CommandSwapUp:       {{inLayout, "swap_up"}},
	CommandSwapDown:     {{inLayout, "swap_down"}},
	CommandBorderLeft:   {{inLayout, "border_left"}},
	CommandBorderRight:  {{inLayout, "border_right"}},
	CommandBorderUp:     {{inLayout, "border_up"}},
	CommandBorderDown:   {{inLayout, "border_down"}},
	CommandFill:         {{inPane, "fill"}},
	CommandRotate:       {{inLayout, "rotate"}},
	CommandLayoutBeside: {{inLayout, "beside"}},
	CommandLayoutBelow:  {{inLayout, "below"}},
	CommandLayoutTiled:  {{inLayout, "tiled"}},
	CommandLayoutMain:   {{inLayout, "main"}},
	CommandSync:         {{inPane, "sync"}},
	CommandMenu:         {{inPane, "menu"}},
	CommandInterrupt:    {{inPane, "interrupt"}},
	CommandRespawn:      {{inPane, "respawn"}},
	CommandPass:         {{inPane, "pass"}},
	CommandPin:          {{inPin, "toggle"}},
	CommandPin1:         {{inPin, "pane_1"}},
	CommandPin2:         {{inPin, "pane_2"}},
	CommandPin3:         {{inPin, "pane_3"}},
	CommandPin4:         {{inPin, "pane_4"}},
	CommandPin5:         {{inPin, "pane_5"}},
	CommandPin6:         {{inPin, "pane_6"}},
	CommandPin7:         {{inPin, "pane_7"}},
	CommandPin8:         {{inPin, "pane_8"}},
	CommandPin9:         {{inPin, "pane_9"}},
	CommandPin10:        {{inPin, "pane_10"}},
	CommandSend1:        {{inSend, "tab_1"}},
	CommandSend2:        {{inSend, "tab_2"}},
	CommandSend3:        {{inSend, "tab_3"}},
	CommandSend4:        {{inSend, "tab_4"}},
	CommandSend5:        {{inSend, "tab_5"}},
	CommandSend6:        {{inSend, "tab_6"}},
	CommandSend7:        {{inSend, "tab_7"}},
	CommandSend8:        {{inSend, "tab_8"}},
	CommandSend9:        {{inSend, "tab_9"}},
	CommandSend10:       {{inSend, "tab_10"}},
	CommandSendNext:     {{inSend, "next"}},
	CommandSendPrev:     {{inSend, "prev"}},
	CommandSendNew:      {{inSend, "new"}},
	CommandSendGroup:    {{inSend, "group"}},
	CommandGroupNew:     {{inGroup, "new"}},
	CommandGroupName:    {{inGroup, "name"}},
	CommandGroupEnd:     {{inGroup, "close"}},
	CommandGroupNext:    {{inGroup, "next"}},
	CommandGroupPrev:    {{inGroup, "prev"}},
	CommandGroupLast:    {{inGroup, "last"}},
	CommandGroupFind:    {{inGroup, "find"}},
	CommandDetach:       {{inAlterm, "detach"}},
	CommandKill:         {{inPane, "close"}},
	CommandList:         {{inAlterm, "list"}},
	CommandKeys:         {{inAlterm, "keys"}},
	CommandListChoose:   {{inList, "choose"}},
	CommandListLeave:    {{inList, "leave"}},
	CommandListChange:   {{inList, "change"}},
	CommandPageUp:       {{inView, "page_up"}, {inList, "page_up"}, {inSelect, "page_up"}},
	CommandPageDown:     {{inView, "page_down"}, {inList, "page_down"}, {inSelect, "page_down"}},
	CommandLineUp:       {{inView, "line_up"}, {inList, "up"}, {inSelect, "line_up"}},
	CommandLineDown:     {{inView, "line_down"}, {inList, "down"}, {inSelect, "line_down"}},
	CommandTop:          {{inView, "top"}, {inList, "top"}, {inSelect, "top"}},
	CommandLive:         {{inView, "live"}, {inList, "bottom"}, {inSelect, "live"}},
	CommandCopy:         {{inClipboard, "copy"}, {inList, "copy"}, {inSelect, "copy"}},
	CommandPaste:        {{inClipboard, "paste"}},
	CommandPastePrimary: {{inClipboard, "paste_primary"}},
	CommandCopyList:     {{inClipboard, "list"}},
	CommandZoomIn:       {{inWindow, "zoom_in"}},
	CommandZoomOut:      {{inWindow, "zoom_out"}},
	CommandZoomReset:    {{inWindow, "zoom_reset"}},
	CommandFullscreen:   {{inWindow, "fullscreen"}},
	CommandSelect:       {{inView, "select"}},
	CommandSearchBack:   {{inView, "search_back"}, {inSelect, "search_back"}},
	CommandSearchForth:  {{inView, "search_forth"}, {inSelect, "search_forth"}},
	CommandPromptPrev:   {{inShell, "prompt_prev"}, {inSelect, "prompt_prev"}},
	CommandPromptNext:   {{inShell, "prompt_next"}, {inSelect, "prompt_next"}},
	CommandFailedPrev:   {{inShell, "failed_prev"}, {inSelect, "failed_prev"}},
	CommandOutputSelect: {{inShell, "output_select"}, {inSelect, "output_select"}},
	CommandOutputCopy:   {{inShell, "output_copy"}, {inSelect, "output_copy"}},
	CommandLineSelect:   {{inShell, "command_select"}, {inSelect, "command_select"}},
	CommandLineCopy:     {{inShell, "command_copy"}, {inSelect, "command_copy"}},
	CommandTextTake:     {{inText, "take"}},
	CommandTextLeave:    {{inText, "leave"}},
	CommandTextErase:    {{inText, "erase"}},
	CommandCursorFind:   {{inAlterm, "cursor_find"}},
	CommandReload:       {{inAlterm, "reload"}},
	CommandLeft:         {{inSelect, "left"}},
	CommandRight:        {{inSelect, "right"}},
	CommandWordForth:    {{inSelect, "word_forth"}},
	CommandWordBack:     {{inSelect, "word_back"}},
	CommandWordEnd:      {{inSelect, "word_end"}},
	CommandLineStart:    {{inSelect, "line_start"}},
	CommandLineFirst:    {{inSelect, "line_first"}},
	CommandLineEnd:      {{inSelect, "line_end"}},
	CommandHalfPageUp:   {{inSelect, "half_page_up"}},
	CommandHalfPageDown: {{inSelect, "half_page_down"}},
	CommandViewTop:      {{inSelect, "view_top"}},
	CommandViewMiddle:   {{inSelect, "view_middle"}},
	CommandViewBottom:   {{inSelect, "view_bottom"}},
	CommandSelectCells:  {{inSelect, "select_cells"}},
	CommandSelectLines:  {{inSelect, "select_lines"}},
	CommandSearchNext:   {{inSelect, "search_next"}},
	CommandSearchPrev:   {{inSelect, "search_prev"}},
	CommandDrop:         {{inSelect, "drop"}},
	CommandLeave:        {{inSelect, "leave"}},
}

// String is what the settings call n's command: its table and its name there, tab.new
func (n named) String() string { return toml.Key{tables[n.in].name, n.name}.String() }

func (c Command) String() string { return commands[c][0].String() }

// names are c's in cfg's tables of keys, a program's its own
func (cfg *Config) names(c Command) []named {
	if c < Commands {
		return commands[c]
	}
	return []named{{inProgram, cfg.Programs[c-Commands].Name}}
}

// name is what the settings call c
func (cfg *Config) name(c Command) string { return cfg.names(c)[0].String() }

// everywhere reports whether c is run whatever is shown, and so by its name too: a program is, and each command but those
// of a list's, a text's and the mode's alone
func (c Command) everywhere() bool {
	return c >= Commands || tables[commands[c][0].in].at == AfterPrefix
}

// Program is one of the settings' that keys run, by its name there: in a tab of its own, or with
// no terminal
type Program struct {
	Name string
	Run  []string // the program and its arguments
	Tab  bool
	By   *Func // what its key calls in its place, nil for none
}

// programPlaces are where one runs as the settings file names them
var programPlaces = [...]string{"tab", "background"}

// MaxHistory bounds the lines of history a session keeps
const MaxHistory = 1_000_000

// textLeast and textMost bound text_size, as the window does: its font's smallest cell, and
// four times its own
const textLeast, textMost = 7, 96

// TextSizes are the pixels a line is tall at each step of the window's zoom, the display's
// own, of which density make one of text_size's: every even one, as far as the window takes
// them. Its font draws each for itself, and an odd one that text_size names too.
func TextSizes(density float64) (sizes []int) {
	for size := textLeast + textLeast&1; float64(size) <= textMost*density; size += 2 {
		sizes = append(sizes, size)
	}
	return sizes
}

// Config is every setting
type Config struct {
	Off             Features // of what alterm does beside being a terminal, what is turned off
	Frontend        Frontend
	Maximized       bool              // the window opens filling its screen
	VSync           bool              // each frame of the window's waits for the screen's refresh
	TextSize        int               // the pixels a line is tall as the window opens, on Windows and Wayland times its screen's scale
	FallbackFonts   []string          // the window's fonts for what Hack lacks: families' names, and whole paths, some with a # and a face's number
	SystemFonts     bool              // the system's draw what those lack
	Strip           Strip             // when the strip of tabs has a row of its own, and what stands on it
	Panes           Panes             // how a tab's panes are told apart, and how far a line between them moves
	Overlay         Overlay           // how what stands over them is drawn
	Cursor          Cursor            // how the cursor is drawn
	Pointer         Pointer           // who takes the pointer nested
	PointerModifier terminal.Modifier // held, gives alterm the pointer a program takes
	ZoomModifier    terminal.Modifier // held, has the wheel zoom the window; 0, it never does
	KeyForm         KeyForm           // how keys are asked for nested
	Nested          bool              // the keys pressed alone count nested too
	Unsent          string            // what the strip says of those of the file's that do not arrive as bytes, "" for nothing
	Shell           string            // the program a new session runs; empty for the user's shell
	History         int               // the lines of history a session keeps
	ProgramCopy     bool              // a program may set the clipboard and the primary selection
	ProgramPaste    bool              // and may ask for them
	Bell            bool              // its bell rings the window, or the terminal nested
	Prefix          Chord             // the key that leads a command; none, the keys behind it are pressed alone
	TapTime         time.Duration     // what a modifier tapped twice may take, from its first press on
	Repeats         []Command         // those whose keys repeat behind one prefix,
	RepeatTime      time.Duration     // each within this of the one before
	Keys            [Places]Keys      // each command's keys, by where they are pressed
	Programs        []Program         // those that keys run, by their names' order
	On              On                // what is run as something happens
	Restore         Restore           // how the sessions are kept for a server after this one
	Copies          Copies            // the last texts put on the clipboard, kept by the client
	Line            Line              // how a shell's line is edited
	Links           Links
	Colors          Colors
	File            string  // the settings file read, its whole path, "" for none
	Here            bool    // it is that of the directory alterm was started in, which nobody named
	Refused         error   // why that is refused, where a start has gone on without what is, nil else,
	Rest            bool    // and whether what else it has counts
	Script          *Script // that beside it, nil for none,
	Says            string  // and why it was not read as a client started, for the strip to say
}

// On is what is run as something happens: at the first key or press of the pointer that is After behind the last, as
// another pane has the focus, and as a command ended in a pane that is shown
type On struct {
	Back, Focus, Ended Does
	After              time.Duration
}

// Does is a command of alterm's or a program of the settings', None for neither, or in its place what a function runs
type Does struct {
	Command Command
	By      *Func
}

// None is no command
const None Command = -1

// Set reports whether d is anything
func (d Does) Set() bool { return d.Command != None || d.By != nil }

// byHand are the commands that nothing but a key runs, as they put a text in a pane, have what is typed go elsewhere
// or end something, and what happens in a pane is its program's to say
var byHand = [...]Command{CommandPaste, CommandPastePrimary, CommandCopyList, CommandSync, CommandPass, CommandKill, CommandTabClose, CommandGroupEnd}

// backMost bounds the seconds of On's After
const backMost = 86400

// Copies is how many of the last texts put on the clipboard a client keeps, 0 for none, and of how many
// bytes in all
type Copies struct{ Kept, Bytes int }

// copiesMost and copyBytesMost bound those
const copiesMost, copyBytesMost = 100, 64 << 20

// Restore is how the server keeps its groups, tabs and panes in a file, for one that starts where
// none runs to bring back
type Restore struct {
	Every    time.Duration      // from one save to the next at least; 0, nothing is kept nor brought back
	History  int                // the last lines of each session kept with them
	Programs map[string][]Again // those run again, by the name of the program that was in a pane's foreground
	Unread   bool               // the file's own are refused: what is kept is left as it is, for a server that has them
}

// Again is a line that runs a program again, typed to its pane's new shell: the first of its
// program's whose File is in the pane's directory, "" for whatever is there, and whose Args, a
// regular expression each, fit the arguments the program had, nil for whatever it had. With Args a
// word of Run has the n-th argument in the place of {n}, and a brace that is text typed twice; with none the word AllArgs
// is every argument it had, each a word.
type Again struct {
	File string   `toml:"file"`
	Args []string `toml:"args"`
	Run  []string `toml:"run"`
}

// ArgMost and ArgsMost bound an argument that is typed again, and all of a program's, in bytes, and
// ArgCount how many
const ArgMost, ArgsMost, ArgCount = 1 << 10, 4 << 10, 64

// AllArgs is the word of a line's Run that every argument the program had stands in the place of
const AllArgs = "{args}"

// all is whether the line takes whatever arguments the program had
func (a *Again) all() bool { return a.Args == nil && slices.Contains(a.Run, AllArgs) }

// Takes is whether the line has arguments of the program's typed, which are kept for no other
func (a *Again) Takes() bool { return a.Args != nil || a.all() }

// Fits is whether args are ones the line has typed again: as many as its Args, each of which that
// one's matches whole, or any with AllArgs, with none that a line cannot hold as it is, for a control character or as it
// is no UTF-8, and one that begins with a dash, which a program may take for an option, only where
// its expression begins with that too
func (a *Again) Fits(args []string) bool {
	if !a.Takes() || a.Args != nil && len(args) != len(a.Args) {
		return !a.Takes()
	}
	size := 0
	for i, arg := range args {
		if size += len(arg); len(arg) > ArgMost || size > ArgsMost || i >= ArgCount || !utf8.ValidString(arg) || strings.ContainsFunc(arg, unicode.IsControl) {
			return false
		}
		if a.Args == nil {
			continue
		}
		if strings.HasPrefix(arg, "-") && !strings.HasPrefix(a.Args[i], "-") {
			return false
		}
		if whole, err := wholly(a.Args[i]); err != nil || !whole.MatchString(arg) {
			return false
		}
	}
	return true
}

// wholly is expr as it matches a whole text alone
func wholly(expr string) (*regexp.Regexp, error) {
	if _, err := regexp.Compile(expr); err != nil { // as it is, for what follows not to make it another
		return nil, err
	}
	return regexp.Compile(`\A(?:` + expr + `)\z`)
}

// Typed is the words of Run for a program that had args, which Fit
func (a *Again) Typed(args []string) []string {
	if a.Args == nil {
		words := []string{}
		for _, w := range a.Run {
			if w == AllArgs {
				words = append(words, args...)
			} else {
				words = append(words, w)
			}
		}
		return words
	}
	words := make([]string, len(a.Run))
	for i, w := range a.Run {
		words[i], _ = filled(w, args)
	}
	return words
}

// filled is word with the n-th of args in the place of each {n}, and why it is none that can be
func filled(word string, args []string) (string, error) {
	var b strings.Builder
	for {
		i := strings.IndexAny(word, "{}")
		if i < 0 {
			b.WriteString(word)
			return b.String(), nil
		}
		b.WriteString(word[:i])
		if word = word[i:]; strings.HasPrefix(word[1:], word[:1]) {
			b.WriteByte(word[0])
			word = word[2:]
			continue
		}
		in, rest, closed := strings.Cut(word[1:], "}")
		if word[0] == '}' || !closed {
			return "", errors.New("a brace stands alone in it, where one that is text is typed twice")
		}
		n, err := strconv.Atoi(in)
		if err != nil || n < 1 || n > len(args) {
			return "", fmt.Errorf("\"{%s}\" is none of its %d args", in, len(args))
		}
		b.WriteString(args[n-1])
		word = rest
	}
}

// keepMost bounds the seconds from one save to the next
const keepMost = 86400

// Panes is how a tab's panes are told apart: the lines between them and those at the one with the focus,
// their kinds and their styles, the second over the first; what points into that one; whether the others are
// dimmed, the background of that one, and what stands on its line; and the cells a border moves by
type Panes struct {
	LineKind, FocusedKind LineKind
	NestedKind            LineKind // FocusedKind's place, nested
	Line, Focused         Style
	Mark                  Mark
	Arrows                [4]string // an arrow's characters, up, down, left and right; "" for alterm's own
	Drawn                 bool      // a wedge and a band are drawn by a window opened so, and else are characters
	Dim                   bool
	Ground, Unfocused     Ink // of the pane with the focus, and of the others
	GroundBy, UnfocusedBy *Func
	PromptFailed          Ink   // the background of the prompt of a command that failed
	Selection             Style // of what is selected, where every color can be drawn; Plain, its own colors the other way about
	Label                 []Label
	Step                  int
}

// Overlay is the look of what stands over the panes, as the lists and the keys: each style is a role of a theme of
// terminal's tui, of which Plain names none
type Overlay struct {
	Line                 OverlayLine
	Border               Style // of the line around it, and those in it
	Text, Muted, Accent  Style // what it says, on the ground it has; what is said beside; titles
	Key                  Style // a key
	Selected, Input      Style // the row chosen, and a text typed
	Thumb, Track, Shadow Style // a scroll bar's two, and the cells beside that it shades
}

// OverlayLine is the line around it
type OverlayLine uint8

const (
	OverlayRounded OverlayLine = iota
	OverlayLight
	OverlayHeavy
	OverlayDouble
	OverlayASCII
)

var overlayLines = [...]string{OverlayRounded: "rounded", OverlayLight: "light", OverlayHeavy: "heavy", OverlayDouble: "double", OverlayASCII: "ascii"}

// LineKind is how a line between panes is drawn, in view's order
type LineKind uint8

const (
	LineLight LineKind = iota
	LineHeavy
	LineDouble
	LineBlock
	LineHalf // for the pane with the focus alone, at whose side it is, as the next is
	LineBand
)

var lineKinds = [...]string{LineLight: "light", LineHeavy: "heavy", LineDouble: "double", LineBlock: "block", LineHalf: "half", LineBand: "band"}

// Mark is what points into the pane with the focus, in view's order
type Mark uint8

const (
	MarkNone Mark = iota
	MarkTee
	MarkArrow
	MarkWedge
)

var marks = [...]string{MarkNone: "none", MarkTee: "tee", MarkArrow: "arrow", MarkWedge: "wedge"}

// arrowMost bounds the characters of an arrow, along its line
const arrowMost = 5

// Label is what a pane's line says of it
type Label uint8

const (
	LabelProgram Label = iota
	LabelDir
)

var paneLabels = [...]string{LabelProgram: "program", LabelDir: "dir"}

// Ink is a color a setting names, or none
type Ink struct {
	color.RGB
	Set bool
}

// Cursor is how the cursor is drawn, beside what its program asks for
type Cursor struct {
	Shape                 terminal.CursorShape // where a program names none, steady; CursorDefault, the terminal's own
	Color                 Ink                  // every shape's that has none of its own
	ColorBy               *Func                // and what gives it
	Block, Underline, Bar Drawn                // each shape there is, with that color where it has no other
	Blink                 Blink
	BlinkTime, BlinkRest  time.Duration // in the window: how long it is shown, and hidden; and after what it rests shown, 0 never
	Pane, Window          Drawn         // in a pane without the focus, and in a window without it
	Select                Ink           // in the mode that selects by keys, none as any other's
	Typing                Ink           // and of a text typed to alterm
	Find                  Find
}

// Drawn is a cursor as it is drawn: in another shape, or CursorDefault in its own, and in a color
type Drawn struct {
	As    terminal.CursorShape
	Color Ink
	By    *Func // what gives that color
}

// NoCursor is the shape of a cursor that is not drawn
const NoCursor terminal.CursorShape = 0xff

// The shapes a cursor has as the settings file names them, none ahead of the rest and behind them what a
// window without the focus alone is given
var (
	cursorNames  = [...]string{"none", "block", "underline", "bar", "hollow"}
	cursorShapes = [...]terminal.CursorShape{NoCursor, terminal.CursorBlock, terminal.CursorUnderline, terminal.CursorBar, terminal.CursorHollow}
)

// Blink is whether a cursor blinks: as its program asks, or whatever that does
type Blink uint8

const (
	BlinkProgram Blink = iota
	BlinkAlways
	BlinkNever
)

var blinks = [...]string{BlinkProgram: "program", BlinkAlways: "always", BlinkNever: "never"}

// Find is what the command that marks the cursor lights, and for how long
type Find struct {
	Pane, Lines color.RGB // the pane, and there the cursor's row and column
	Time        time.Duration
}

// stepMost bounds the cells a border moves by
const stepMost = 100

// Colors are the window's own, under those a program sets: its foreground and background, and
// the first sixteen of its palette
type Colors struct {
	Foreground, Background color.RGB
	Palette                [16]color.RGB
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

// family reports whether s may be a font's family's name: what a path has in it is in none, so that a
// path that is not whole is refused, and not looked for as a name
func family(s string) bool {
	file := strings.ToLower(strings.TrimRight(s, "#0123456789"))
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, `/\`) && !slices.ContainsFunc([]string{".ttf", ".otf", ".ttc", ".otc"},
		func(end string) bool { return strings.HasSuffix(file, end) })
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

// document is the settings file's keys as it spells them, its lists and its tables of names as
// file has them, for which toml names the element it refuses, or as loose does
type document[list, keys, programs, lines, pieces any] struct {
	Features struct {
		Groups   bool `toml:"groups"`
		Tabs     bool `toml:"tabs"`
		Panes    bool `toml:"panes"`
		Strip    bool `toml:"strip"`
		Sessions bool `toml:"sessions"`

		Passthrough bool `toml:"passthrough"`
	} `toml:"features"`
	Window struct {
		Frontend     string `toml:"frontend"`
		Maximized    bool   `toml:"maximized"`
		TextSize     int    `toml:"text_size"`
		ZoomModifier string `toml:"zoom_modifier"`
		VSync        bool   `toml:"vsync"`
	} `toml:"window"`
	Fonts struct {
		Fallback list `toml:"fallback"`
		System   bool `toml:"system"`
	} `toml:"fonts"`
	Session struct {
		Shell   string `toml:"shell"`
		History int    `toml:"history"`
		Bell    bool   `toml:"bell"`
	} `toml:"session"`
	Clipboard struct {
		ProgramCopy  bool `toml:"program_copy"`
		ProgramPaste bool `toml:"program_paste"`
		Kept         int  `toml:"kept"`
		KeptBytes    int  `toml:"kept_bytes"`
	} `toml:"clipboard"`
	Pointer struct {
		Nested   string `toml:"nested"`
		Modifier string `toml:"modifier"`
	} `toml:"pointer"`
	Programs programs `toml:"programs"`

	Keys struct {
		Prefix     string `toml:"prefix"`
		Nested     bool   `toml:"nested"`
		NestedForm string `toml:"nested_form"`
		Repeats    list   `toml:"repeats"`
		RepeatTime int    `toml:"repeat_time"`
		TapTime    int    `toml:"tap_time"`
		Group      keys   `toml:"group"`
		Tab        keys   `toml:"tab"`
		Show       keys   `toml:"show"`
		Pane       keys   `toml:"pane"`
		Layout     keys   `toml:"layout"`
		Send       keys   `toml:"send"`
		Pin        keys   `toml:"pin"`
		View       keys   `toml:"view"`
		Shell      keys   `toml:"shell"`
		Clipboard  keys   `toml:"clipboard"`
		Window     keys   `toml:"window"`
		Alterm     keys   `toml:"alterm"`
		Program    keys   `toml:"program"`
		List       keys   `toml:"list"`
		Text       keys   `toml:"text"`
		Select     keys   `toml:"select"`
	} `toml:"keys"`

	Line struct {
		Edit      string `toml:"edit"`
		Begins    string `toml:"begins"`
		Clipboard bool   `toml:"clipboard"`
		Cursor    struct {
			Insert  string `toml:"insert"`
			Command string `toml:"command"`
			Visual  string `toml:"visual"`
			Replace string `toml:"replace"`
		} `toml:"cursor"`
		Insert  keys `toml:"insert"`
		Command keys `toml:"command"`
	} `toml:"line"`
	Vi struct {
		Insert  keys `toml:"insert"`
		Command keys `toml:"command"`
		Visual  keys `toml:"visual"`
		Object  keys `toml:"object"`
	} `toml:"vi"`

	On struct {
		Back      string `toml:"back"`
		BackAfter int    `toml:"back_after"`
		Focus     string `toml:"focus"`
		Ended     string `toml:"ended"`
	} `toml:"on"`

	Restore struct {
		Every    int   `toml:"every"`
		History  int   `toml:"history"`
		Programs lines `toml:"programs"`
	} `toml:"restore"`

	Strip stripped[pieces] `toml:"strip"`

	Panes struct {
		Line    ruled `toml:"line"`
		Focused struct {
			Kind   string `toml:"kind"`
			Nested string `toml:"nested"`
			Style  string `toml:"style"`
		} `toml:"focused"`
		Mark   string `toml:"mark"`
		Arrows struct {
			Up    string `toml:"up"`
			Down  string `toml:"down"`
			Left  string `toml:"left"`
			Right string `toml:"right"`
		} `toml:"arrows"`
		Dim          bool   `toml:"dim"`
		Ground       string `toml:"ground"`
		Unfocused    string `toml:"ground_unfocused"`
		PromptFailed struct {
			Ground string `toml:"ground"`
		} `toml:"prompt_failed"`
		Selection string `toml:"selection"`
		Label     list   `toml:"label"`
		Step      int    `toml:"step"`
	} `toml:"panes"`
	Overlay struct {
		Border   ruled  `toml:"border"`
		Text     string `toml:"text"`
		Muted    string `toml:"muted"`
		Accent   string `toml:"accent"`
		Key      string `toml:"key"`
		Selected string `toml:"selected"`
		Input    string `toml:"input"`
		Thumb    string `toml:"thumb"`
		Track    string `toml:"track"`
		Shadow   string `toml:"shadow"`
	} `toml:"overlay"`
	Cursor struct {
		Color           string `toml:"color"`
		Block           drawn  `toml:"block"`
		Underline       drawn  `toml:"underline"`
		Bar             drawn  `toml:"bar"`
		Shape           string `toml:"shape"`
		Blink           string `toml:"blink"`
		BlinkTime       int    `toml:"blink_time"`
		BlinkRest       int    `toml:"blink_rest"`
		PaneUnfocused   shaped `toml:"pane_unfocused"`
		WindowUnfocused shaped `toml:"window_unfocused"`
		Select          inked  `toml:"select"`
		Typing          inked  `toml:"typing"`
		Find            struct {
			Pane  string `toml:"pane"`
			Lines string `toml:"lines"`
			Time  int    `toml:"time"`
		} `toml:"find"`
	} `toml:"cursor"`
	Links struct {
		Modifier string `toml:"modifier"`
		Schemes  list   `toml:"schemes"`
		Opener   list   `toml:"opener"`
	} `toml:"links"`
	Colors struct {
		Foreground string `toml:"foreground"`
		Background string `toml:"background"`
		Palette    list   `toml:"palette"`
	} `toml:"colors"`
}

type (
	file document[[]string, spelled, map[string]program, map[string][]Again, []piece]
	// loose is what config takes a path for each key from, a list's and a table of names' of any
	// value, which costs a start half of what their types do
	loose document[any, any, any, any, any]
)

// ruled is a line between panes, or around what stands over them, as the settings file spells it, drawn a cursor's shape,
// how that is drawn, shaped a cursor without the focus, and inked one that alterm gives its shape
type (
	ruled struct {
		Kind  string `toml:"kind"`
		Style string `toml:"style"`
	}
	drawn struct {
		Color string `toml:"color"`
		As    string `toml:"as"`
	}
	shaped struct {
		Shape string `toml:"shape"`
		Color string `toml:"color"`
	}
	inked struct {
		Color string `toml:"color"`
	}
)

// program is one of [programs] as the settings file spells it
type program struct {
	Run   []string `toml:"run"`
	Place *string  `toml:"place"`
}

// spelled is a table of keys as the settings file has it: each command's by its name
type spelled map[string][]string

// keys are f's tables of keys, as tables names them and behind those lineTables
func (f *file) keys() [allTables]*spelled {
	k := &f.Keys
	return [...]*spelled{&k.Group, &k.Tab, &k.Show, &k.Pane, &k.Layout, &k.Send, &k.Pin, &k.View, &k.Shell, &k.Clipboard, &k.Window, &k.Alterm, &k.Program, &k.List, &k.Text, &k.Select,
		&f.Line.Insert, &f.Line.Command, &f.Vi.Insert, &f.Vi.Command, &f.Vi.Visual, &f.Vi.Object}
}

// onWindows is whether this build's defaults are Windows' own
const onWindows = runtime.GOOS == "windows"

// own is the settings file with every key at its default, and what each is: the one source of
// the defaults
var own = alterm.Defaults

// onWindowsAlone are the lines of own that Windows has otherwise. Only there has full screen
// chords: an X window's manager has its own, and programs read F11.
var onWindowsAlone = strings.NewReplacer("\nopener = [\"xdg-open\"]", "\nopener = [\"rundll32\", \"url.dll,FileProtocolHandler\"]",
	"\nfullscreen = \"prefix f\"", "\nfullscreen = [\"prefix f\", \"f11\", \"alt_enter\"]")

// shipped is own as this build's platform has it, on Windows or elsewhere
func shipped(windows bool) string {
	if windows {
		return onWindowsAlone.Replace(own)
	}
	return own
}

// defaults is every key as a file setting none reads, on Windows or elsewhere, and as config
// takes it. Elsewhere a start does not read own for them: defaults.go has what it reads as.
func defaults(windows bool) (file, loose) {
	if windows {
		return spelledOut(windows)
	}
	return ownAs()
}

// spelledOut is what own reads as. The tables of names are no defaults to config: those a file has
// are laid over them key by key.
func spelledOut(windows bool) (f file, l loose) {
	tree, err := toml.NewParser([]byte(shipped(windows))).Parse()
	for i := range allTables {
		listed(tree, tableOf(i)...)
	}
	if err = cmp.Or(err, toml.Decode(tree, &f), toml.Decode(tree, &l)); err != nil {
		panic("config: alterm.toml.default is refused: " + err.Error())
	}
	k := &l.Keys
	k.Group, k.Tab, k.Show, k.Pane, k.Layout, k.Send, k.Pin, k.View, k.Shell, k.Clipboard, k.Window, k.Alterm, k.Program, k.List, k.Text, k.Select = nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil
	l.Programs, l.Restore.Programs = nil, nil
	l.Line.Insert, l.Line.Command, l.Vi.Insert, l.Vi.Command, l.Vi.Visual, l.Vi.Object = nil, nil, nil, nil, nil, nil
	return f, l
}

// listed has each key of tree's table name that is spelled alone, a string or a table, be a list
// of one
func listed(tree map[string]any, name ...string) {
	keys, _ := held(tree, name).(map[string]any)
	for key, v := range keys {
		switch v.(type) {
		case string, map[string]any:
			keys[key] = []any{v}
		}
	}
}

// Default is alterm with no settings file
func Default() Config {
	f, _ := defaults(onWindows)
	cfg, faults := f.config([allTables]spelled{})
	if len(faults) > 0 {
		panic("config: a default is refused: " + faults[0].why)
	}
	return cfg
}

// grounds are those that a pane and a failed command's prompt have by default
var grounds = sync.OnceValue(func() [2]Ink {
	p := Default().Panes
	return [...]Ink{p.Ground, p.PromptFailed}
})

// Fits reports whether a ground is to be drawn where text and what lies behind it have these colors: each is but one of
// the defaults, which are a dark theme's, that is nearer to the text's
func Fits(ground Ink, text, behind color.RGB) bool {
	light := func(c color.RGB) int { return 299*int(c.R) + 587*int(c.G) + 114*int(c.B) }
	from := func(c color.RGB) int { d := light(ground.RGB) - light(c); return max(d, -d) }
	own := grounds()
	return !slices.Contains(own[:], ground) || from(behind) <= from(text)
}

// Path is the settings file alterm reads unless -config names another:
// alterm.toml in alterm's directory of the user's configuration directory, ""
// where the user has none
func Path() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "alterm", fileName)
}

// fileName is the settings file's, in alterm's directory of the user's and in the one it is started in
const fileName = "alterm.toml"

// found is the settings file that is read where none is named: the one Path names, or where the user has neither that nor
// a script beside it, one in the directory alterm was started in, so that a checkout is tried with no install. What
// another user may have written there is passed over, as a settings file names programs to run.
func found() (path string, here bool) {
	path = Path()
	for _, own := range [...]string{path, beside(path)} {
		if _, err := os.Stat(own); own != "" && !errors.Is(err, fs.ErrNotExist) {
			return path, false
		}
	}
	if is, err := filepath.Abs(fileName); err == nil {
		if info, err := os.Stat(is); err == nil && info.Mode().IsRegular() && trusted(info) {
			return is, true
		}
	}
	return path, false
}

// Load reads the settings file at path, which must be there, or with path "" the
// one found where there is one. A key the file does not set keeps its
// default, and one alterm has no setting for is refused by name. The path is made
// whole, as the server that reads the file again runs in another directory.
func Load(path string) (Config, error) {
	named, here := path != "", false
	if !named {
		if path, here = found(); path == "" {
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
	cfg, err := read(data, onWindows)
	if err != nil {
		return Config{}, fmt.Errorf("settings %s: %w", path, err)
	}
	cfg.File, cfg.Here = path, here
	return cfg, nil
}

// restMost bounds how often LoadRest reads a file, less what was refused the time before
const restMost = 100

// LoadRest is the settings that Load refuses, for why, with each at fault left out: a client starts by them. Where the
// file does not parse none counts. What a wrong setting could not take back is not done: with none known for them the
// sessions kept are left alone, and a program sets no clipboard.
func LoadRest(path string, why error) Config {
	here := false
	if path == "" {
		path, here = found()
	}
	path, _ = filepath.Abs(path)
	data, err := regular(path) // which Load has read once, and a pipe gives no more
	cfg, left, read := Default(), []string(nil), false
	if err == nil {
		cfg, left, read = rest(data, onWindows)
	}
	cfg.File, cfg.Here, cfg.Refused, cfg.Rest = path, here, why, read
	at := func(key string) bool {
		return !read || slices.ContainsFunc(left, func(l string) bool { return within(key, l) || within(l, key) })
	}
	cfg.Restore.Unread = at("restore")
	cfg.ProgramCopy = cfg.ProgramCopy && !at("clipboard.program_copy")
	return cfg
}

// within reports whether a key's path is another's, or one of what that holds
func within(key, of string) bool {
	in, ok := strings.CutPrefix(key, of)
	return ok && (in == "" || in[0] == '.' || in[0] == '[')
}

// rest is the settings of data less those at fault, which left names, or not read where none can be
func rest(data []byte, windows bool) (cfg Config, left []string, read bool) {
	tree, err := toml.NewParser(data).Parse()
	if err != nil {
		return Default(), nil, false
	}
	if ofOlder(tree) != nil {
		tree = newer(tree, windows)
	}
	leave := func(fault string) bool {
		var gone []toml.Key
		eachSetting(tree, func(key toml.Key, _ any) {
			if is := key.String(); within(fault, is) || within(is, fault) {
				gone = append(gone, key)
			}
		})
		for _, key := range gone {
			drop(tree, key)
			left = append(left, key.String())
		}
		return len(gone) > 0
	}
	for range restMost {
		text, err := toml.Marshal(tree)
		if err != nil {
			break
		}
		r, err := take(text, windows)
		wrong, ok := err.(faults)
		if err == nil {
			wrong = slices.Concat(r.unknown, r.faults)
		} else if !ok {
			break
		}
		if len(wrong) == 0 {
			return r.cfg, left, true
		}
		fewer := false
		for _, f := range wrong {
			fewer = leave(f.key) || f.beside != "" && leave(f.beside) || fewer
		}
		if !fewer {
			break
		}
	}
	return Default(), nil, false
}

// Again is the settings as a start would read them now, with their script: of the file cfg is of, or where that was
// not named the one there is by now. What is no file any more, as a pipe, may never end: it is refused.
func (cfg *Config) Again() (Config, error) {
	now, err := cfg.again()
	if err != nil {
		return now, err
	}
	return now.Scripted()
}

// again is Again less the script, which a server reads none of
func (cfg *Config) again() (Config, error) {
	path, is := cfg.File, cfg.File
	if path == Path() || path == "" {
		path = ""
		is, _ = found()
	}
	if info, err := os.Stat(is); err == nil && !info.Mode().IsRegular() {
		return Config{}, fmt.Errorf("settings: %w", &fs.PathError{Op: "read", Path: is, Err: errors.New("it is no file")})
	}
	return Load(path)
}

// Known is what Again refuses for why less what is at fault, as LoadRest has it, and whether that leaves anything: with a
// script, which has the whole file or none, it does not
func (cfg *Config) Known(why error) (Config, bool) {
	path := cfg.File
	if path == Path() {
		path = ""
	}
	rest := LoadRest(path, why)
	with, err := rest.Scripted()
	return with, err == nil && rest.Rest
}

// Keep has cfg, read as a client runs, hold what waits for a start as was, which that runs with, has it, and names
// what of it is another now: alterm's own settings, as those that the server read are for that to tell (Served). Whether a
// window draws a mark it does not name, which is one either way.
func (cfg *Config) Keep(was *Config) (own []string) {
	own = differing([]same{{"window.frontend", cfg.Frontend == was.Frontend}, {"window.maximized", cfg.Maximized == was.Maximized},
		{"window.vsync", cfg.VSync == was.VSync}, {"fonts.fallback", slices.Equal(cfg.FallbackFonts, was.FallbackFonts)},
		{"fonts.system", cfg.SystemFonts == was.SystemFonts}})
	cfg.Frontend, cfg.Maximized, cfg.VSync, cfg.FallbackFonts, cfg.SystemFonts = was.Frontend, was.Maximized, was.VSync, was.FallbackFonts, was.SystemFonts
	cfg.Off = cfg.Off&^FeatureSessions | was.Off&FeatureSessions
	cfg.Panes.Drawn = was.Panes.Drawn // by the face its window opened with
	return own
}

// Served is what a window is to know of the settings that its server read as it started: whether programs go on with no
// window, the names of what their file has otherwise by now, and that file. A line has it (String, ParseServed).
type Served struct {
	Sessions bool
	Later    []string
	File     string
}

// Served is that of a server that read cfg, whose file had a stamp then. One that is refused by now has nothing that counts later.
func (cfg *Config) Served(stamp string) Served {
	s := Served{Sessions: cfg.Off&FeatureSessions == 0, File: cmp.Or(cfg.File, Path())}
	if cfg.Stamp() == stamp {
		return s
	}
	if now, err := cfg.again(); err == nil {
		s.Later = differing([]same{{"session.shell", now.Shell == cfg.Shell}, {"session.history", now.History == cfg.History},
			{"clipboard.program_paste", now.ProgramPaste == cfg.ProgramPaste}, {"restore", reflect.DeepEqual(now.Restore, cfg.Restore)},
			{"features.sessions", (now.Off^cfg.Off)&FeatureSessions == 0}})
	}
	return s
}

// same is a setting's name, and whether it is as it was; differing are the names of those that are not
type same struct {
	name string
	is   bool
}

func differing(all []same) (names []string) {
	for _, s := range all {
		if !s.is {
			names = append(names, s.name)
		}
	}
	return names
}

func (s Served) String() string {
	return fmt.Sprintf("%t %s %s", s.Sessions, cmp.Or(strings.Join(s.Later, ","), "-"), s.File)
}

// ParseServed is String undone
func ParseServed(text string) (s Served, ok bool) {
	f := strings.SplitN(text, " ", 3)
	if len(f) < 3 || f[0] != "true" && f[0] != "false" {
		return s, false
	}
	if s = (Served{Sessions: f[0] == "true", File: f[2]}); f[1] != "-" {
		s.Later = strings.Split(f[1], ",")
	}
	return s, true
}

// Other reports whether the server read another file than the one that cfg is of, as far as it told of any
func (s Served) Other(cfg *Config) bool {
	own := cmp.Or(cfg.File, Path())
	if s.File == "" || s.File == own {
		return false
	}
	a, err := os.Stat(s.File)
	b, berr := os.Stat(own)
	return err != nil || berr != nil || !os.SameFile(a, b)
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

// faults are those of settings whose text is not at hand
type faults []fault

func (f faults) Error() string { return f[0].why }

// inLines is why settings are refused, with each fault on its line of data
func inLines(data []byte, why error) error {
	if f, ok := why.(faults); ok {
		return refusal(data, f)
	}
	return why
}

// refusal is faults of the settings in data, by the line of each one's key, or where that is not
// set of the one beside it, or of what holds it
func refusal(data []byte, faults []fault) (r Refusal) {
	at := lines(data)
	for _, f := range faults {
		line := cmp.Or(at[f.key].Line, at[f.beside].Line)
		for key, i := f.key, 0; line == 0 && i >= 0; line = at[key].Line {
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

// numbers are those of a list's elements in a key's path, which an unknown key is named without.
// It is compiled as a file is refused, and not at every start.
var numbers = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(`\[\d+\]`) })

// spot is where a key stands in a file, and of one that a statement sets where its value does, from one byte up to another
type spot struct {
	toml.Token
	from, to int
}

// lines is where each key stands first of settings that parse, by its path, as strip.left[0].text
func lines(data []byte) map[string]spot {
	at, tables, lex, t, end := map[string]spot{}, map[string]int{}, toml.NewLexer(data), toml.Token{}, 0
	next := func() {
		end = t.End
		for t = lex.NextToken(); t.Type == toml.TokenComment; t = lex.NextToken() {
		}
	}
	note := func(path string) string {
		for _, p := range [...]string{path, numbers().ReplaceAllString(path, "")} {
			at[p] = cmp.Or(at[p], spot{Token: t})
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
			from := t.Pos
			value(k)
			at[k] = spot{at[k].Token, from, end}
		}
	}
	return at
}

// itsLine is the line in what the parser says of a file, which for some is the one after, and for
// some is not said
var itsLine = sync.OnceValue(func() *regexp.Regexp { return regexp.MustCompile(` (?:at )?line \d+`) })

// unparsed is why settings do not parse, by the first of their lines with which they do not for that
func unparsed(data []byte, why error) Refusal {
	lines := bytes.SplitAfter(data, []byte("\n"))
	n := sort.Search(len(lines)-1, func(n int) bool {
		_, err := toml.NewParser(bytes.Join(lines[:n+1], nil)).Parse()
		return err != nil && err.Error() == why.Error()
	})
	return Refusal{{n + 1, itsLine().ReplaceAllString(why.Error(), "")}}
}

// text is a settings file's as a store of lixenwraith/config's, whose own of a file takes no pipe
type text []byte

func (t text) Load() ([]byte, error) { return t, nil }
func (t text) Store([]byte) error    { return errors.ErrUnsupported }

// reading is what a settings file's text reads as
type reading struct {
	cfg        Config
	file       file
	given, own [allTables]spelled // its keys as it has them, and those that stand by default
	yields     []toml.Key         // what a value of the file's has a default be none
	unknown    faults             // each key alterm has no setting for, which cfg is read without,
	older      faults             // and the first of those that a file from before v0.50.0 had
	faults     faults             // each value it cannot use
}

// read is the settings of data, refused where any of them is unknown or cannot be used
func read(data []byte, windows bool) (Config, error) {
	r, err := take(data, windows)
	if err = r.refused(err); err != nil {
		return Config{}, inLines(data, err)
	}
	return r.cfg, nil
}

// refused is why r cannot be used: err, or what is wrong in it
func (r *reading) refused(err error) error {
	switch {
	case err != nil:
		return err
	case r.older != nil:
		return r.older
	case len(r.unknown) > 0:
		return r.unknown
	case len(r.faults) > 0:
		return r.faults
	}
	return nil
}

// take reads data over the defaults, on Windows or elsewhere, by lixenwraith/config, and refuses
// what does not parse and a value of another type than its key's. The keys of ahead, a script's among those of data,
// come ahead of the rest, as a file's do of the defaults.
func take(data []byte, windows bool, ahead ...[allTables]spelled) (r reading, err error) {
	f, l := defaults(windows)
	kept, tree := conf.New(), map[string]any{}
	if err := kept.RegisterStruct("", &l); err != nil {
		panic("config: a key is refused: " + err.Error())
	}
	if err := cmp.Or(kept.LoadStore(text(data)), kept.Scan(&tree)); err != nil {
		return r, untaken(data, err)
	}
	was := f
	for i, keys := range f.keys() { // one key is a list of one
		listed(tree, tableOf(i)...)
		*keys = nil
	}
	listed(tree, "restore", "programs")
	if err := toml.Decode(tree, &f); err != nil {
		key, _, _ := strings.Cut(err.Error(), ": ")
		return r, faults{{key: key, why: err.Error()}}
	}
	if of, _ := kept.GetSource("cursor.color", conf.SourceFile); of != nil && of != "" { // a cursor's is every shape's that the file gives none
		for shape, color := range map[string]*string{"block": &f.Cursor.Block.Color, "underline": &f.Cursor.Underline.Color, "bar": &f.Cursor.Bar.Color} {
			key := toml.Key{"cursor", shape, "color"}
			if _, set := kept.GetSource(key.String(), conf.SourceFile); !set {
				*color, r.yields = "", append(r.yields, key)
			}
		}
	}
	unknown := kept.UnknownKeys(conf.SourceFile)
	for _, key := range toml.Unmapped(tree, &f) {
		unknown = append(unknown, key.String())
	}
	for i, keys := range was.keys() {
		set := f.keys()[i]
		r.given[i], r.own[i] = *set, *keys
		for name := range *set {
			_, ok := (*keys)[name]
			if _, program := f.Programs[name]; !ok && (!program || i != int(inProgram)) {
				unknown = append(unknown, append(tableOf(i), name).String())
			}
		}
		*set = maps.Clone(*keys)
		maps.Copy(*set, r.given[i])
	}
	slices.Sort(unknown)
	for _, key := range unknown {
		r.unknown = append(r.unknown, fault{key: key, why: fmt.Sprintf("unknown key %q", key)})
	}
	if len(unknown) > 0 {
		if was, err := toml.NewParser(data).Parse(); err == nil {
			r.older = ofOlder(was)
		}
	}
	r.cfg, r.faults = f.config(append(ahead, r.given)...)
	r.file = f
	r.cfg.Unsent = r.cfg.unsent(&r.given, &r.own)
	return r, nil
}

// untaken is why config takes no settings of data: they do not parse, or the value of a key is of
// another type
func untaken(data []byte, err error) error {
	tree, why := toml.NewParser(data).Parse()
	if why != nil {
		return unparsed(data, why)
	}
	if older := ofOlder(tree); older != nil {
		return older
	}
	f := fault{why: err.Error()}
	if at, ok := errors.AsType[*conf.KeyError](err); ok { // whose own words have its line
		f = fault{key: at.Path, why: fmt.Sprintf("%s: %v", at.Path, at.Err)}
	}
	return faults{f}
}

// config is the Config f spells, and each value it cannot be. Of its keys those given are a
// file's, which come ahead of any that a command has by default, and of several given the first ahead of the next.
func (f file) config(given ...[allTables]spelled) (Config, faults) {
	var wrong faults
	clash := func(key, beside, format string, v ...any) {
		wrong = append(wrong, fault{key, beside, key + ": " + fmt.Sprintf(format, v...)})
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
	cfg := Config{Off: f.off(), Shell: f.Session.Shell, History: f.Session.History, Bell: f.Session.Bell, ProgramCopy: f.Clipboard.ProgramCopy, ProgramPaste: f.Clipboard.ProgramPaste,
		Maximized: f.Window.Maximized, VSync: f.Window.VSync, TextSize: f.Window.TextSize, FallbackFonts: f.Fonts.Fallback, SystemFonts: f.Fonts.System, Nested: f.Keys.Nested,
		Frontend: Frontend(pick("window.frontend", f.Window.Frontend, frontends[:])), Pointer: Pointer(pick("pointer.nested", f.Pointer.Nested, pointers[:])),
		KeyForm: KeyForm(pick("keys.nested_form", f.Keys.NestedForm, keyForms[:])), Strip: readStrip(&f.Strip, refuse, pick, within)}
	within("session.history", f.Session.History, 0, MaxHistory)
	within("window.text_size", f.Window.TextSize, textLeast, textMost)
	held := func(key, name string) terminal.Modifier { return mods[pick(key, name, modifiers[:])].mod }
	cfg.PointerModifier = held("pointer.modifier", f.Pointer.Modifier)
	if f.Window.ZoomModifier != "" {
		cfg.ZoomModifier = held("window.zoom_modifier", f.Window.ZoomModifier)
	}
	cfg.Links = Links{held("links.modifier", f.Links.Modifier), f.Links.Schemes, f.Links.Opener}
	for _, s := range f.Links.Schemes {
		if !scheme(s) {
			refuse("links.schemes", "%q is no scheme", s)
		}
	}
	if len(f.Links.Opener) == 0 || f.Links.Opener[0] == "" {
		refuse("links.opener", "no program is named")
	}
	for _, font := range f.Fonts.Fallback {
		if !filepath.IsAbs(font) && !family(font) {
			refuse("fonts.fallback", "%q is no family's name, nor a file's whole path", font)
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
	inked := func(key, spelled string) Ink {
		if spelled == "" {
			return Ink{}
		}
		return Ink{colored(key, spelled), true}
	}
	within("panes.step", f.Panes.Step, 1, stepMost)
	cfg.Panes = Panes{LineKind: LineKind(pick("panes.line.kind", f.Panes.Line.Kind, lineKinds[:LineHalf])),
		Line: styleOf(refuse, "panes.line", styled{f.Panes.Line.Style}), Focused: styleOf(refuse, "panes.focused", styled{f.Panes.Focused.Style}),
		Mark: Mark(pick("panes.mark", f.Panes.Mark, marks[:])), Dim: f.Panes.Dim, Ground: inked("panes.ground", f.Panes.Ground), Unfocused: inked("panes.ground_unfocused", f.Panes.Unfocused),
		PromptFailed: inked("panes.prompt_failed.ground", f.Panes.PromptFailed.Ground), Step: f.Panes.Step}
	look := func(key, spelled string) Style {
		s, ok := parseStyle(spelled)
		if !ok {
			refuse(key, "%q is no style as \"bold #rrggbb on #rrggbb\" is, or a part of that", spelled)
		}
		return s
	}
	cfg.Panes.Selection = look("panes.selection", f.Panes.Selection)
	o := &f.Overlay
	cfg.Overlay = Overlay{Line: OverlayLine(pick("overlay.border.kind", o.Border.Kind, overlayLines[:])), Border: look("overlay.border.style", o.Border.Style),
		Text: look("overlay.text", o.Text), Muted: look("overlay.muted", o.Muted), Accent: look("overlay.accent", o.Accent), Key: look("overlay.key", o.Key), Selected: look("overlay.selected", o.Selected),
		Input: look("overlay.input", o.Input), Thumb: look("overlay.thumb", o.Thumb), Track: look("overlay.track", o.Track), Shadow: look("overlay.shadow", o.Shadow)}
	if cfg.Panes.FocusedKind = cfg.Panes.LineKind; f.Panes.Focused.Kind != "" {
		cfg.Panes.FocusedKind = LineKind(pick("panes.focused.kind", f.Panes.Focused.Kind, lineKinds[:]))
	}
	cfg.Panes.Drawn = cfg.Panes.Mark == MarkWedge || cfg.Panes.FocusedKind == LineBand
	if cfg.Panes.NestedKind = cfg.Panes.FocusedKind; f.Panes.Focused.Nested != "" {
		cfg.Panes.NestedKind = LineKind(pick("panes.focused.nested", f.Panes.Focused.Nested, lineKinds[:]))
	}
	for i, text := range [...]string{f.Panes.Arrows.Up, f.Panes.Arrows.Down, f.Panes.Arrows.Left, f.Panes.Arrows.Right} {
		key := "panes.arrows." + [...]string{"up", "down", "left", "right"}[i]
		if n := utf8.RuneCountInString(text); n > arrowMost {
			refuse(key, "it has %d characters, and an arrow %d at most", n, arrowMost)
		} else if strings.ContainsFunc(text, func(r rune) bool {
			return r == utf8.RuneError || !unicode.IsPrint(r) && !unicode.Is(unicode.Co, r) || terminal.RuneWidth(r) != 1
		}) {
			refuse(key, "%q holds what takes no column, or two", text)
		}
		cfg.Panes.Arrows[i] = text
	}
	for _, name := range f.Panes.Label {
		cfg.Panes.Label = append(cfg.Panes.Label, Label(pick("panes.label", name, paneLabels[:])))
	}
	cfg.Cursor = f.cursor(pick, within, colored, inked)
	cfg.Line = f.line(pick, refuse, given...)
	within("keys.tap_time", f.Keys.TapTime, 100, 2000)
	cfg.TapTime = time.Duration(f.Keys.TapTime) * time.Millisecond
	within("keys.repeat_time", f.Keys.RepeatTime, 100, 5000)
	cfg.RepeatTime = time.Duration(f.Keys.RepeatTime) * time.Millisecond
	for _, name := range slices.Sorted(maps.Keys(f.Programs)) {
		p, key, place := f.Programs[name], toml.Key{"programs", name}.String(), 0
		if p.Place != nil {
			place = pick(key+".place", *p.Place, programPlaces[:])
		}
		if len(p.Run) == 0 || p.Run[0] == "" {
			refuse(key+".run", "no program is named")
		}
		cfg.Programs = append(cfg.Programs, Program{Name: name, Run: p.Run, Tab: place == 0})
	}
	does := func(key, name string) Does {
		c, ok := cfg.command(name)
		switch {
		case name == "":
		case !ok:
			refuse(key, noCommand, name)
		case slices.Contains(byHand[:], c):
			refuse(key, "%s is run by a key alone", name)
		}
		return Does{Command: c}
	}
	within("on.back_after", f.On.BackAfter, 1, backMost)
	cfg.On = On{Back: does("on.back", f.On.Back), Focus: does("on.focus", f.On.Focus), Ended: does("on.ended", f.On.Ended), After: time.Duration(f.On.BackAfter) * time.Second}
	for _, name := range f.Keys.Repeats {
		if c, ok := cfg.command(name); ok {
			cfg.Repeats = append(cfg.Repeats, c)
		} else {
			refuse("keys.repeats", noCommand, name)
		}
	}
	within("restore.every", f.Restore.Every, 0, keepMost)
	within("restore.history", f.Restore.History, 0, MaxHistory)
	for _, name := range slices.Sorted(maps.Keys(f.Restore.Programs)) {
		key := toml.Key{"restore", "programs", name}.String()
		for i, line := range f.Restore.Programs[name] {
			at := fmt.Sprintf("%s[%d]", key, i)
			if len(line.Run) == 0 || line.Run[0] == "" {
				clash(at+".run", key, "no program is named")
			}
			if slices.ContainsFunc(line.Run, func(word string) bool { return strings.ContainsFunc(word, unicode.IsControl) }) {
				clash(at+".run", key, "it holds a control character, which a shell would act on")
			}
			if len(line.Args) > ArgCount {
				clash(at+".args", key, "it has %d expressions, more than %d", len(line.Args), ArgCount)
			}
			for _, expr := range line.Args {
				if _, err := wholly(expr); err != nil {
					clash(at+".args", key, "%v", err)
				}
			}
			if len(line.Run) > 0 && line.Run[0] == AllArgs {
				clash(at+".run", key, "%q names no program by itself", AllArgs)
			}
			if line.Args != nil && slices.Contains(line.Run, AllArgs) {
				clash(at+".run", key, "%q is of a line without args", AllArgs)
			}
			for k, word := range line.Run {
				if line.Args == nil || word == AllArgs {
					break
				}
				if _, err := filled(word, line.Args); err != nil {
					clash(at+".run", key, "%v", err)
				} else if k == 0 && word != line.Typed(line.Args)[0] {
					clash(at+".run", key, "%q names no program by itself", word)
				}
			}
			if line.File != "" && !filepath.IsLocal(line.File) {
				clash(at+".file", key, "%q is no file of the pane's own directory", line.File)
			}
		}
	}
	within("clipboard.kept", f.Clipboard.Kept, 0, copiesMost)
	within("clipboard.kept_bytes", f.Clipboard.KeptBytes, 1, copyBytesMost)
	cfg.Copies = Copies{f.Clipboard.Kept, f.Clipboard.KeptBytes}
	cfg.Restore = Restore{Every: time.Duration(f.Restore.Every) * time.Second, History: f.Restore.History, Programs: f.Restore.Programs}
	var err error
	if cfg.Prefix, err = ParseChord(f.Keys.Prefix); err != nil {
		refuse("keys.prefix", "%v", err)
	}
	type key struct {
		Chord
		at Place
	}
	owner, all := make(map[key]Command), f.keys()
	for at := range cfg.Keys {
		cfg.Keys[at] = make(Keys, int(Commands)+len(cfg.Programs))
	}
	bind := func(c Command, as named, n int) {
		name := func() string { return "keys." + as.String() }
		for _, spelled := range (*all[as.in])[as.name] {
			k, at, err := parsePressed(spelled, tables[as.in].at)
			if err == nil && k == (Chord{}) {
				continue
			}
			first, places := n == 0, [...]Place{at, at}
			if at == AfterPrefix && f.Keys.Prefix == "" { // pressed alone, as those that are
				if n == len(given) && n > 0 { // a default is to take no key from a program but behind the prefix
					continue
				}
				places[1] = Alone
			}
			taken := slices.IndexFunc(places[:], func(p Place) bool {
				o, ok := owner[key{k, p}]
				return ok && o != c
			})
			leads := k == cfg.Prefix && at != InMode // there, pressed twice it is the mode's
			switch {
			case err != nil:
				refuse(name(), "%v", err)
			case !first && (leads || taken >= 0): // the file has it for something else
			case leads:
				clash(name(), "keys.prefix", "%s is the prefix, which pressed twice is sent to the program", k)
			case at == Alone && k.Types():
				refuse(name(), "%s is typed into programs; write %q", k, prefixed+k.String())
			case places[1] == Alone && k.Types():
				clash(name(), "keys.prefix", "%s is typed into programs, and there is no prefix to lead it", k)
			case at == OverText && k.Types():
				refuse(name(), "%s types, which over a text typed is that text", k)
			case taken >= 0:
				refuse(name(), "%s is already %s's", spelledPressed(k.String(), at), cfg.name(owner[key{k, places[taken]}]))
			default:
				cfg.Keys[at][c] = append(cfg.Keys[at][c], k)
				for _, p := range places {
					owner[key{k, p}] = c
				}
			}
		}
	}
	for n := range len(given) + 1 {
		for c := range Commands + Command(len(cfg.Programs)) {
			for _, as := range cfg.names(c) {
				if giver(given, int(as.in), as.name) == n {
					bind(c, as, n)
				}
			}
		}
	}
	return cfg, wrong
}

// prefixed leads the spelling of a key that is pressed behind the prefix
const prefixed = "prefix "

// parsePressed reads a key as a table has it whose keys are pressed at a place, and where it is: one behind the prefix
// says so, and any other that such a table has is pressed alone
func parsePressed(spelled string, at Place) (Chord, Place, error) {
	rest, led := strings.CutPrefix(spelled, prefixed)
	switch {
	case led && at != AfterPrefix:
		return Chord{}, at, fmt.Errorf("%q: no prefix leads a key here", spelled)
	case led && rest == "":
		return Chord{}, at, fmt.Errorf("%q names no key", spelled)
	case !led && at == AfterPrefix:
		at = Alone
	}
	k, err := ParseChord(rest)
	return k, at, err
}

// spelledPressed is a key pressed at a place as a table has it, which parsePressed reads
func spelledPressed(key string, at Place) string {
	if at == AfterPrefix {
		return prefixed + key
	}
	return key
}

// noCommand is what a refusal says of a name that is no command's
const noCommand = "there is no command %q; commands are named as tab.next, programs as program.lock"

// command is the one of alterm's or of cfg's programs that a key runs whatever is shown, by its name
func (cfg *Config) command(name string) (Command, bool) {
	for c := range Commands + Command(len(cfg.Programs)) {
		if c.everywhere() && cfg.name(c) == name {
			return c, true
		}
	}
	return None, false
}

// cursor is the Cursor f spells, each value it cannot be refused by its key
func (f *file) cursor(pick func(key, value string, names []string) int, within func(key string, v, least, most int),
	colored func(key, spelled string) color.RGB, inked func(key, spelled string) Ink) (c Cursor) {
	set := &f.Cursor
	shape := func(key, name string, from, to int) terminal.CursorShape { // of cursorNames' from one up to another
		return cursorShapes[from+pick(key, name, cursorNames[from:to])]
	}
	orOwn := func(key, name string, from, to int) terminal.CursorShape {
		if name == "" {
			return terminal.CursorDefault
		}
		return shape(key, name, from, to)
	}
	every := inked("cursor.color", set.Color)
	draws := func(key string, d drawn) Drawn {
		c := Drawn{As: orOwn(key+".as", d.As, 1, 4), Color: inked(key+".color", d.Color)}
		if !c.Color.Set {
			c.Color = every
		}
		return c
	}
	c = Cursor{Shape: orOwn("cursor.shape", set.Shape, 1, 4), Color: every, Block: draws("cursor.block", set.Block), Underline: draws("cursor.underline", set.Underline), Bar: draws("cursor.bar", set.Bar),
		Blink: Blink(pick("cursor.blink", set.Blink, blinks[:])), BlinkTime: time.Duration(set.BlinkTime) * time.Millisecond, BlinkRest: time.Duration(set.BlinkRest) * time.Second,
		Pane:   Drawn{As: shape("cursor.pane_unfocused.shape", set.PaneUnfocused.Shape, 0, 3), Color: inked("cursor.pane_unfocused.color", set.PaneUnfocused.Color)},
		Window: Drawn{As: orOwn("cursor.window_unfocused.shape", set.WindowUnfocused.Shape, 0, len(cursorNames)), Color: inked("cursor.window_unfocused.color", set.WindowUnfocused.Color)},
		Select: inked("cursor.select.color", set.Select.Color),
		Typing: inked("cursor.typing.color", set.Typing.Color),
		Find:   Find{colored("cursor.find.pane", set.Find.Pane), colored("cursor.find.lines", set.Find.Lines), time.Duration(set.Find.Time) * time.Millisecond}}
	within("cursor.blink_time", set.BlinkTime, 100, 5000)
	within("cursor.blink_rest", set.BlinkRest, 0, 3600)
	within("cursor.find.time", set.Find.Time, 100, 10000)
	return c
}

// Command is the command that ev is a key of
func (k Keys) Command(ev terminal.Event) (Command, bool) {
	for _, p := range presses(ev) {
		if p == (Chord{}) {
			continue
		}
		for c, keys := range k {
			if slices.Contains(keys, p) {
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

// mods are the modifiers a chord's spelling leads with, in the order it is spelled, and the key each
// is as it is tapped twice, whichever of its two that was
var mods = [...]struct {
	name string
	mod  terminal.Modifier
	key  terminal.Key
}{{"ctrl_", terminal.ModCtrl, terminal.KeyLeftCtrl}, {"alt_", terminal.ModAlt, terminal.KeyLeftAlt}, {"shift_", terminal.ModShift, terminal.KeyLeftShift},
	{"super_", terminal.ModSuper, terminal.KeyLeftSuper}, {"hyper_", terminal.ModHyper, terminal.KeyLeftHyper}, {"meta_", terminal.ModMeta, terminal.KeyLeftMeta}}

// ModifierOf is the modifier that key k is, the left or the right one, 0 for any other key
func ModifierOf(k terminal.Key) terminal.Modifier {
	if k >= terminal.KeyRightShift && k <= terminal.KeyRightMeta {
		k -= terminal.KeyRightShift - terminal.KeyLeftShift
	}
	for _, m := range mods {
		if m.key == k {
			return m.mod
		}
	}
	return 0
}

// Twice is the event of a modifier tapped twice, which no terminal sends: a modifier alone comes in
// full, and this is not
func Twice(mod terminal.Modifier) terminal.Event {
	i := 0
	for mods[i].mod != mod {
		i++
	}
	return terminal.Event{Type: terminal.EventKey, Key: mods[i].key, Modifiers: mod}
}

// IsTwice reports whether ev is one
func IsTwice(ev terminal.Event) bool {
	return ev.Type == terminal.EventKey && terminal.LoneKey(ev.Key) && ev.Report&terminal.KeyReportFull == 0
}

// Taps are the modifiers that cfg has a key of tapped twice, those pressed alone among them where they count
func (cfg *Config) Taps(chorded bool) (taps terminal.Modifier) {
	of := func(k Chord) {
		if terminal.LoneKey(k.Key) {
			taps |= k.Mods
		}
	}
	of(cfg.Prefix)
	for _, table := range cfg.Line.Keys {
		for _, k := range table {
			for _, c := range k.Keys {
				of(c)
			}
		}
	}
	for at, keys := range cfg.Keys {
		if Place(at) == Alone && !chorded {
			continue
		}
		for _, bound := range keys {
			for _, k := range bound {
				of(k)
			}
		}
	}
	return taps
}

// ParseChord reads a chord as the settings spell it: terminal's name of a key
// (ctrl_b, f1, page_up), space or one character, after ctrl_, alt_, shift_,
// super_, hyper_ or meta_ for each modifier held; or a modifier tapped twice,
// ctrl_ctrl. "" is none.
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
		for _, m := range mods {
			if spelled+"_" == m.name && c.Mods == m.mod {
				return Chord{Key: m.key, Mods: m.mod}, nil
			}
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
	if ev.Type != terminal.EventKey || ev.Action == terminal.KeyRelease || terminal.LoneKey(ev.Key) && !IsTwice(ev) {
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

// unsent is what the strip says of the first command, or program, that the settings file gives keys pressed alone, as
// given has them, none of which arrives from a terminal that sends keys as bytes. Those that are all among its default
// ones, as own has these, are a window's, and not told of.
func (cfg *Config) unsent(given, own *[allTables]spelled) string {
	for c, keys := range cfg.Keys[Alone] {
		as := cfg.names(Command(c))[0]
		if _, set := given[as.in][as.name]; !set || len(keys) == 0 || slices.ContainsFunc(keys, func(k Chord) bool { return k.InBytes(cfg.KeyForm) == "" }) {
			continue
		}
		if slices.ContainsFunc(keys, func(k Chord) bool {
			return !slices.ContainsFunc(own[as.in][as.name], func(s string) bool { d, _ := ParseChord(s); return d == k })
		}) {
			return fmt.Sprintf("keys.%s: %s %s in this terminal", as, keys[0], keys[0].InBytes(cfg.KeyForm))
		}
	}
	return ""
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
	twice := ""
	for _, m := range mods {
		if c.Mods&m.mod != 0 {
			b.WriteString(m.name)
			twice = strings.TrimSuffix(m.name, "_")
		}
	}
	switch {
	case terminal.LoneKey(c.Key):
		b.WriteString(twice)
	case c.Key != terminal.KeyRune:
		b.WriteString(terminal.KeyName(c.Key))
	case c.Rune == ' ':
		b.WriteString("space")
	default:
		b.WriteRune(c.Rune)
	}
	return b.String()
}

// State is the directory in which the server at socket keeps its sessions for the next one: under
// alterm's in the user's state directory, named for the socket's own, each / a % and each % two,
// as an editor names an undo file. "" where the user has none.
func State(socket string) string {
	dir := os.Getenv("XDG_STATE_HOME")
	if !filepath.IsAbs(dir) {
		home, err := os.UserHomeDir()
		if err != nil || !filepath.IsAbs(home) {
			return ""
		}
		dir = filepath.Join(home, ".local", "state")
	}
	return filepath.Join(dir, "alterm", strings.NewReplacer("%", "%%", string(filepath.Separator), "%").Replace(filepath.Dir(socket)))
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
