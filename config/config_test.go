package config

import (
	"bytes"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

// settings is a settings file of the test's own holding text
func settings(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A key the file does not set keeps its default: no file, an empty one and one
// setting a key or two read as Default but for what they set
func TestAKeyNotSetKeepsItsDefault(t *testing.T) {
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, t.TempDir())
	}
	if cfg, err := Load(""); err != nil || !reflect.DeepEqual(cfg, Default()) {
		t.Errorf("no settings file: %+v, %v; want the defaults", cfg, err)
	}
	root := filepath.VolumeName(t.TempDir()) + "/" // which a whole path starts with on Windows
	empty := settings(t, "")
	some := settings(t, "session.history = 5\nclipboard.program_copy = false\nwindow.maximized = true\nwindow.vsync = false\nwindow.text_size = 20\nwindow.zoom_modifier = \"\"\n"+
		"fonts.fallback = [\""+root+"a.otf\", \"Noto Sans CJK SC\", \""+root+"b.ttc#2\"]\nfonts.system = false\n\n"+
		"[keys]\nnested_form = \"legacy\"\nnested = true\n[keys.tab]\nnext = \"prefix alt_n\"\nprev = [\"prefix alt_p\", \"prefix b\", \"f3\"]\n\n[keys.clipboard]\ncopy = \"\"\npaste = []\n\n[keys.select]\nleave = [\"q\", \"i\"]\n\n"+
		"[links]\nschemes = [\"gemini\"]\n\n[colors]\nforeground = \"#a9B1d6\"\n"+sixteen("#0a0B0c")+
		"\n[cursor]\ncolor = \"#ffb000\"\nbar = { color = \"#2ee66b\", as = \"block\" }\nblink_rest = 0\nwindow_unfocused = { shape = \"none\" }\n"+
		"\n[strip]\nrow = \"tabs\"\nat = \"top\"\nstyle = \"on #262627\"\nleft = [{ text = \"{host}: \" }, { text = \" PREFIX \", when = \"prefix\" }]\ntab = { style = \"bold\" }\n")
	for _, c := range []struct {
		path string
		set  func(*Config)
	}{
		{empty, func(*Config) {}},
		{some, func(cfg *Config) {
			behind, alone := cfg.Keys[AfterPrefix], cfg.Keys[Alone]
			behind[CommandNext], alone[CommandNext] = []Chord{{char, 'n', alt}}, nil // which is all it has then
			behind[CommandLayoutBelow] = nil
			behind[CommandPrev], alone[CommandPrev] = []Chord{{char, 'p', alt}, {char, 'b', 0}}, []Chord{{terminal.KeyF3, 0, 0}}
			behind[CommandCopy], behind[CommandPaste], alone[CommandCopy], alone[CommandPaste] = nil, nil, nil, nil
			cfg.Keys[InMode][CommandLeave] = []Chord{{char, 'q', 0}, {char, 'i', 0}}
			cfg.History, cfg.ProgramCopy, cfg.Links.Schemes = 5, false, []string{"gemini"}
			cfg.Maximized, cfg.VSync, cfg.TextSize, cfg.ZoomModifier, cfg.KeyForm, cfg.Nested = true, false, 20, 0, KeysLegacy, true
			cfg.Strip.Row, cfg.Strip.Top, cfg.Strip.Style = RowTabs, true, Style{Bg: color.RGB{R: 0x26, G: 0x26, B: 0x27}, Attrs: terminal.AttrFgDefault}
			cfg.Strip.Left = []Piece{{Text: Text{{Name: NameHost}, {Before: ": "}}, Style: Plain}, {Text: Text{{Before: " PREFIX "}}, Style: Plain, When: WhenPrefix}}
			cfg.Strip.Tab.Style = Style{Attrs: Plain.Attrs | terminal.AttrBold} // its text as it was
			cfg.FallbackFonts, cfg.SystemFonts = []string{root + "a.otf", "Noto Sans CJK SC", root + "b.ttc#2"}, false
			cfg.Colors.Foreground = color.RGB{R: 0xa9, G: 0xb1, B: 0xd6} // the background as it was
			every, bar := Ink{color.RGB{R: 0xff, G: 0xb0}, true}, Ink{color.RGB{R: 0x2e, G: 0xe6, B: 0x6b}, true}
			cfg.Cursor.Color, cfg.Cursor.Block.Color, cfg.Cursor.Underline.Color, cfg.Cursor.Bar = every, every, every, Drawn{As: terminal.CursorBlock, Color: bar}
			cfg.Cursor.BlinkRest, cfg.Cursor.Window.As = 0, NoCursor
			for i := range cfg.Colors.Palette {
				cfg.Colors.Palette[i] = color.RGB{R: 10, G: 11, B: 12}
			}
		}},
	} {
		want := Default()
		want.File = c.path
		c.set(&want)
		if cfg, err := Load(c.path); err != nil || !reflect.DeepEqual(cfg, want) {
			t.Errorf("%s: %+v, %v; want %+v", c.path, cfg, err, want)
		}
	}
}

// A default ground is a dark theme's: it is not drawn where it is nearer to the text's color than to what lies behind that,
// as in a light one, and any other is, as its user chose it
func TestADefaultGroundFitsItsTheme(t *testing.T) {
	set, own := Default().Colors, Default().Panes
	rgb := func(v uint32) color.RGB { return color.RGB{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v)} }
	for _, c := range []struct {
		text, behind color.RGB
		want         bool
	}{{set.Foreground, set.Background, true}, {rgb(0xc0c0c0), rgb(0), true}, {rgb(0x839496), rgb(0x002b36), true}, {rgb(0), rgb(0xffffff), false}, {rgb(0x657b83), rgb(0xfdf6e3), false}, {rgb(0x24292f), rgb(0xf6f8fa), false}} {
		for _, ground := range []Ink{own.Ground, own.PromptFailed} {
			if got := Fits(ground, c.text, c.behind); got != c.want {
				t.Errorf("%v under %v on %v fits: %v", ground.RGB, c.text, c.behind, got)
			}
		}
		if !Fits(Ink{rgb(0x303030), true}, c.text, c.behind) {
			t.Error("a ground that its user chose is not drawn")
		}
	}
}

// The color that a file gives the cursor is that of each shape it gives none, whatever theirs are by default, and an upgrade
// leaves it so
func TestACursorsColorIsEveryShapes(t *testing.T) {
	const text = "[cursor]\ncolor = \"#010203\"\nbar = { as = \"block\" }\nunderline = { color = \"#040506\" }\n"
	want, other := Ink{color.RGB{R: 1, G: 2, B: 3}, true}, Ink{color.RGB{R: 4, G: 5, B: 6}, true}
	is, _, err := upgraded(t, text)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{text, string(is)} {
		cfg, err := read([]byte(text), false)
		if c := cfg.Cursor; err != nil || c.Block.Color != want || c.Bar.Color != want || c.Underline.Color != other {
			t.Errorf("the shapes are in %v, %v and %v, %v:\n%s", c.Block.Color, c.Bar.Color, c.Underline.Color, err, text)
		}
	}
	if c := Default().Cursor; c.Block.Color == c.Bar.Color {
		t.Error("by default the shapes have no colors of their own: too little to tell")
	}
}

// sixteen is a palette of the one color c
func sixteen(c string) string {
	return "palette = [" + strings.TrimSuffix(strings.Repeat("\""+c+"\", ", 16), ", ") + "]\n"
}

// A key alterm has no setting for is refused by its name, under a table too, where a
// command of another table's is one
func TestAKeyWithNoSettingIsNamed(t *testing.T) {
	_, err := Load(settings(t, "histroy = 5\n\n[keys.tab]\nnew = \"prefix c\"\nnwe = \"prefix x\"\nword_end = \"prefix e\"\n\n[keys.show]\nzoom = \"f2\"\n\n"+
		"[keys.select]\nleave = \"q\"\nnew = \"c\"\n\n[links]\nscheme = \"http\"\n\n[window]\ncols = 80\n\n[colors]\ncursor = \"#ffffff\"\n\n"+
		"[strip]\ncolors = \"\"\nleft = [{ text = \"\", txt = \"\" }]\nbell = { text = \"!\" }\n"))
	for _, key := range []string{`"keys.tab.nwe"`, `"keys.tab.word_end"`, `"keys.show.zoom"`, `"keys.select.new"`, `"histroy"`, `"links.scheme"`, `"window.cols"`, `"colors.cursor"`,
		`"strip.colors"`, `"strip.left.txt"`, `"strip.bell.text"`} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("unknown key %s: refused with %v", key, err)
		}
	}
}

// A file -config names is read or refused, never passed over for the defaults: from the
// directory alterm was started in, and known or refused by its whole path
func TestANamedFileIsReadOrRefusedByItsWholePath(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	if err := os.WriteFile("there.toml", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load("there.toml"); err != nil || cfg.File != filepath.Join(dir, "there.toml") {
		t.Errorf("a file there is read as %q, %v", cfg.File, err)
	}
	for _, name := range []string{"none.toml", "."} { // a directory cannot be read either
		if _, err := Load(name); err == nil || !strings.Contains(err.Error(), filepath.Join(dir, name)+":") {
			t.Errorf("%s is refused with %v, want it named", name, err)
		}
	}
}

// Where the user has no settings file, nor a script in its place, one in the directory alterm was started in is read, last
// and by its whole path, and told of; not one that another may have written, nor its script, and it is not made or
// changed as the user's own is
func TestTheFileOfThisDirectoryIsReadLast(t *testing.T) {
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, t.TempDir())
	}
	dir := t.TempDir()
	t.Chdir(dir)
	there, history := filepath.Join(dir, "alterm.toml"), Default().History
	reads := func(what, file string, here bool, lines int) Config {
		t.Helper()
		cfg, err := Load("")
		if err != nil || cfg.File != file || cfg.Here != here || cfg.History != lines {
			t.Errorf("%s: %q is read, of this directory %v, with %d lines of history, %v; want %q", what, cfg.File, cfg.Here, cfg.History, err, file)
		}
		return cfg
	}
	write := func(path, text string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	reads("none anywhere", "", false, history)
	write(there, "session.history = 5\n")
	was := reads("one here alone", there, true, 5)
	t.Chdir(t.TempDir())
	if cfg, err := was.Again(); err != nil || cfg.File != there || cfg.History != 5 {
		t.Errorf("read again from elsewhere it is %q, %v", cfg.File, err)
	}
	t.Chdir(dir)
	if up, err := Upgrade("", true); err != nil || up.File != Path() || !up.Made {
		t.Errorf("an upgrade is of %q, %v", up.File, err)
	}
	write(there, "nothing = 5\nsession.history = 5\n")
	if _, err := Load(""); err == nil || !strings.Contains(err.Error(), there) {
		t.Errorf("refused it is told of as %v", err)
	} else if cfg := LoadRest("", err); cfg.File != there || !cfg.Here || cfg.History != 5 {
		t.Errorf("without what is refused it is %q, of this directory %v", cfg.File, cfg.Here)
	}
	write(there, "session.history = 5\n")
	if runtime.GOOS != "windows" {
		os.Chmod(there, 0o666)
		reads("one that anybody may write", "", false, history)
		os.Chmod(there, 0o644)
		script := filepath.Join(dir, "alterm.lua")
		write(script, "this is no Lua")
		os.Chmod(script, 0o666)
		if _, err := was.Scripted(); err != nil {
			t.Errorf("a script that anybody may write is run: %v", err)
		}
	}
	lua := strings.TrimSuffix(Path(), ".toml") + ".lua"
	write(lua, "")
	reads("the user has a script", "", false, history)
	os.Remove(lua)
	write(Path(), "session.history = 6\n")
	reads("the user has a file", Path(), false, 6)
}

// Read again, the settings are those of the file they were read from, or where none was named of
// the one there is by now, the defaults where it is gone; one named that is gone, or is no file any
// more, is refused, and what no program writes to is not waited for
func TestSettingsAreReadAgainWhereTheyWereRead(t *testing.T) {
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, t.TempDir())
	}
	write := func(path, text string) {
		os.MkdirAll(filepath.Dir(path), 0o700)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	again := func(what string, was Config, file string, history int) Config {
		t.Helper()
		cfg, err := was.Again()
		if err != nil || cfg.File != file || cfg.History != history {
			t.Errorf("%s: read again from %q with %d lines of history, %v; want %q and %d", what, cfg.File, cfg.History, err, file, history)
		}
		return cfg
	}
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	write(Path(), "session.history = 5\n")
	cfg = again("a file come since", cfg, Path(), 5)
	os.Remove(Path())
	again("that gone", cfg, "", Default().History)

	named := settings(t, "session.history = 6\n")
	if cfg, err = Load(named); err != nil {
		t.Fatal(err)
	}
	write(named, "session.history = 7\n")
	again("a file named", cfg, named, 7)
	for what, how := range map[string]func() error{
		"gone":        func() error { return nil },
		"a directory": func() error { return os.Mkdir(named, 0o700) },
		"a pipe":      func() error { return exec.Command("mkfifo", named).Run() },
	} {
		os.Remove(named)
		if err := how(); err != nil {
			t.Logf("%s: %v", what, err) // no mkfifo here
			continue
		}
		if cfg, err := cfg.Again(); err == nil || !strings.Contains(err.Error(), named) {
			t.Errorf("a file named and now %s is read again as %+v, %v", what, cfg, err)
		}
	}
}

// What is wrong in a file is told by its line, the first first: a value by its key's, or where a
// default is refused for no prefix by that; one of a list by its own; and what does not parse by the
// line at fault, though the parser names another or none
func TestARefusalNamesItsLines(t *testing.T) {
	for text, want := range map[string]Refusal{
		"[colors]\nforeground = \"red\"\n[keys]\nalterm.list = \"prefix p\"\npane.close = \"prefix c\"\ntab.prev = \"prefix p\"\ntab.new = \"prefix c\"\n": {{2, `colors.foreground: "red" is no color as "#rrggbb" is`},
			{4, "keys.alterm.list: prefix p is already tab.prev's"}, {5, "keys.pane.close: prefix c is already tab.new's"}},
		"session.history = 5 # so few\n\n[strip]\nleft = [\n  { text = \"[,]\" }, # {one\n\n  { time = \"%Q\" },\n]\n": {{7, `strip.left[1].time: "%Q" is no letter of a clock's`}},
		"[[strip.right]]\ntext = \"a\"\n[[strip.right]]\nstyle = \"\"\ntxt = 1\n":                                      {{5, `unknown key "strip.right.txt"`}},
		"[strip]\nright = [{ text = \"\" },\n{ run = [\"a\"] }]\n":                                                     {{3, "strip.right[1].every: a command has the seconds from one run to the next, from 1 to 86400"}},
		"session.history = 5\n\nstrip.tab.txt = 1\nnwe = 1\n":                                                          {{3, `unknown key "strip.tab.txt"`}, {4, `unknown key "nwe"`}},
		"[keys.clipboard]\ncopy = \"\"\n[keys.select]\ncopy = \"y\"\ndrop = \"y\"\n":                                   {{5, "keys.select.drop: y is already clipboard.copy's"}},
		"[keys.tab]\nnew = [\"prefix c\",\n  3]\n":                                                                     {{3, "keys.tab.new[1]: cannot convert int64 to string"}},
		"\nstrip = \"tabs\"\n":                                           {{2, `unknown key "strip": alterm settings writes it as strip.row`}},
		"\ntext_size = 20\n[bindings]\nnew = \"c\"\n":                    {{2, `unknown key "text_size": alterm settings writes it as window.text_size`}}, // of them all the first is said
		"[keys]\nprefix = \"f1\"\n[bindings]\nnew = \"c\"\n":             {{3, `unknown key "bindings": alterm settings writes it as [keys] and its tables`}},
		"session.shell = \"\"\n[bindings\nnew = \"c\"\n":                 {{2, "expected closing bracket for table"}},
		"[keys.tab]\nnew = \"prefix c\"\nnew = \"prefix c\"\nnext = 1\n": {{3, `duplicate key "new"`}},
		"\nkeys.prefix = ctrl_b\n":                                       {{2, "unquoted value: strings need quotes"}},
		"history = 1\r\n[history]\r\nx = 1\r\n":                          {{2, `key conflict: "history" is not a table`}},
		"session.shell = \"\"\n# \xff\n\n":                               {{2, "invalid UTF-8"}},
	} {
		_, err := read([]byte(text), false)
		if got, ok := err.(Refusal); !ok || !slices.Equal(got, want) {
			t.Errorf("%q is refused as\n%v\nwant\n%v", text, err, want)
		}
	}
}

// A start goes on without what is refused in a file and with all else it has, as a file without it reads; one from before
// v0.50.0 has all it had, and one that does not parse, or is not there, nothing. Where the settings for the sessions kept
// are refused those are left alone, and where that for a copy is a program makes none
func TestAStartLeavesOutWhatIsRefused(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	const good = "[window]\ntext_size = 17\n[restore]\nevery = 5\nhistory = 7\n"
	for _, c := range []struct {
		text, as             string // what it is without what is refused
		rest, unread, copies bool
	}{
		{good + "[keys.tab]\nnwe = \"x\"\n", good, true, false, true},
		{good + "[strip]\nat = \"left\"\nalign = \"center\"\nright = [{ text = \"a\" }, { time = \"%Q\" }]\n", good + "[strip]\nalign = \"center\"\n", true, false, true},
		{good + "[colors]\npalette = \"red\"\nforeground = \"#102030\"\nbackground = \"red\"\n", good + "[colors]\nforeground = \"#102030\"\n", true, false, true}, // of another type
		{good + "[keys.tab]\nnew = \"prefix c\"\n[keys.pane]\nclose = \"prefix c\"\nfill = \"prefix z\"\n", good + "[keys.tab]\nnew = \"prefix c\"\n[keys.pane]\nfill = \"prefix z\"\n", true, false, true},
		{good + "[keys]\nprefix = \"\"\ntab.new = \"prefix e\"\n", good + "[keys]\nprefix = \"\"\n", true, false, true}, // for which that types
		{good + "[programs]\n\"a b\" = { run = [] }\nc = { run = [\"d\"] }\n[keys.program]\n\"a b\" = \"f1\"\nc = \"f2\"\n", good + "[programs]\nc = { run = [\"d\"] }\n[keys.program]\nc = \"f2\"\n", true, false, true},
		{good + "[foo]\nbar = { a = 1 }\n[[foo.b]]\nc = 1\n", good, true, false, true}, {good + "[clipboard]\nprogram_copy = \"no\"\nkept = 3\n", good + "[clipboard]\nkept = 3\n", true, false, false},
		{"clipboard = 3\n" + good, good, true, false, false},
		{"[restore]\nhistory = 7\n[restore.programs]\nvi = { run = [\"vi\"], args = [\"(\"] }\n", "[restore]\nhistory = 7\n", true, true, true},
		{"[restore]\nevery = -1\n[window]\ntext_size = 17\n", "[window]\ntext_size = 17\n", true, true, true},
		{"text_size = 17\nbell = false\n[bindings]\nsplit_down = \"-\"\n[restore]\nhistory = 7\n", "[window]\ntext_size = 17\n[session]\nbell = false\n[keys.pane]\nsplit_down = \"prefix -\"\n[restore]\nhistory = 7\n", true, false, true},
		{good + "[keys\n", "", false, true, false}, {good + "\xff", "", false, true, false},
	} {
		path := settings(t, c.text)
		_, why := Load(path)
		want, err := read([]byte(c.as), false)
		if why == nil || err != nil {
			t.Fatalf("%q is refused with %v, and without that %v", c.text, why, err)
		}
		want.File, want.Refused, want.Rest, want.Restore.Unread, want.ProgramCopy = path, why, c.rest, c.unread, c.copies
		if got := LoadRest(path, why); !reflect.DeepEqual(got, want) {
			t.Errorf("%q reads as\n%+v\nwant\n%+v", c.text, got, want)
		}
	}
	gone := filepath.Join(t.TempDir(), "gone.toml")
	_, why := Load(gone)
	if cfg := LoadRest(gone, why); cfg.File != gone || cfg.Rest || !cfg.Restore.Unread || cfg.TextSize != Default().TextSize {
		t.Errorf("of a file that is not there it is %+v", cfg)
	}
	if pipe := filepath.Join(t.TempDir(), "pipe"); exec.Command("mkfifo", pipe).Run() == nil && LoadRest(pipe, why).Rest { // nor is it waited for
		t.Error("a pipe is read again")
	}
	os.MkdirAll(Path(), 0o700)
	if _, why = Load(""); LoadRest("", why).File != Path() {
		t.Errorf("the user's own is not named, %v", why)
	}
}

// A value alterm cannot use is refused, naming its key; a key pressed alone, the
// window's or with no prefix any, is a chord
func TestAValueAltermCannotUseIsRefusedByItsKey(t *testing.T) {
	for text, key := range map[string]string{
		`window.frontend = "tab"`:                                                    "window.frontend: ",
		"[restore]\nevery = 86401":                                                   "restore.every: 86401 is not from 0 to 86400",
		"[restore]\nhistory = 1000001":                                               "restore.history: 1000001 is not from 0 to 1000000",
		"[clipboard]\nkept = 101":                                                    "clipboard.kept: 101 is not from 0 to 100",
		"[clipboard]\nkept_bytes = 0":                                                "clipboard.kept_bytes: 0 is not from 1 to 67108864",
		"[keys.list]\nchoose = \"y\"\ncopy = \"y\"":                                  "keys.list.copy: y is already list.choose's",
		"[restore.programs]\nvi = \"vi\"":                                            "restore.programs.vi",
		"[restore.programs]\nvi = {}":                                                "restore.programs.vi[0].run: no program is named",
		"[restore.programs]\nvi = { run = [\"vi\", \"a\\nb\"] }":                     "restore.programs.vi[0].run: it holds a control character",
		"[restore.programs]\nvi = { run = [\"vi\"], file = \"../a\" }":               "restore.programs.vi[0].file: \"../a\" is no file of the pane's own directory",
		"[restore.programs]\nvi = { run = [\"vi\"], fle = \"a\" }":                   "unknown key \"restore.programs.vi.fle\"",
		"[restore.programs]\nvi = { run = [\"vi\"], args = [\"(\"] }":                "restore.programs.vi[0].args: error parsing regexp: missing closing ): `(`",
		"[restore.programs]\nvi = { run = [\"vi\"], args = [\"a)|(b\"] }":            "restore.programs.vi[0].args: error parsing regexp",
		"[restore.programs]\nvi = { run = [\"vi\", \"{2}\"], args = [\"a\"] }":       "restore.programs.vi[0].run: \"{2}\" is none of its 1 args",
		"[restore.programs]\nvi = { run = [\"vi\", \"{1\"], args = [\"a\"] }":        "restore.programs.vi[0].run: a brace stands alone in it",
		"[restore.programs]\nvi = { run = [\"{1}\"], args = [\"a\"] }":               "restore.programs.vi[0].run: \"{1}\" names no program by itself",
		"[restore.programs]\nvi = { run = [\"{args}\"] }":                            "restore.programs.vi[0].run: \"{args}\" names no program by itself",
		"[restore.programs]\nvi = { run = [\"vi\", \"{args}\"], args = [\"a\"] }":    "restore.programs.vi[0].run: \"{args}\" is of a line without args",
		`keys.nested_form = "kitty"`:                                                 "keys.nested_form: \"kitty\" is not full or legacy",
		`pointer.nested = "window"`:                                                  "pointer.nested: \"window\" is not terminal or alterm",
		`session.history = -1`:                                                       "session.history: ",
		`session.history = "many"`:                                                   "session.history: ",
		`window.maximized = "yes"`:                                                   "window.maximized: ",
		`window.text_size = 6`:                                                       "window.text_size: 6 is not from 7 to 96",
		`window.text_size = 97`:                                                      "window.text_size: 97 is not from 7 to 96",
		`window.zoom_modifier = "super"`:                                             "window.zoom_modifier: \"super\" is not ctrl, alt or shift",
		`fonts.fallback = "/a.ttf"`:                                                  "fonts.fallback: ",
		`fonts.fallback = ["Hack Nerd Font", "b.ttf"]`:                               "fonts.fallback: \"b.ttf\" is no family's name, nor a file's whole path",
		`fonts.fallback = ["b.TTC#2"]`:                                               "fonts.fallback: \"b.TTC#2\" is no family's name",
		`fonts.fallback = ["fonts/b"]`:                                               "fonts.fallback: \"fonts/b\" is no family's name",
		`fonts.fallback = [" "]`:                                                     "fonts.fallback: \" \" is no family's name",
		`fonts.system = "no"`:                                                        "fonts.system: ",
		`keys.prefix = "alt_alt_b"`:                                                  "keys.prefix: ",
		`keys.prefix = "fn_b"`:                                                       "keys.prefix: ",
		`keys.prefix = "alt_ctrl_ctrl"`:                                              "keys.prefix: \"alt_ctrl_ctrl\" names no key",
		`keys.prefix = "ctrl"`:                                                       "keys.prefix: \"ctrl\" names no key",
		`keys.tap_time = 99`:                                                         "keys.tap_time: 99 is not from 100 to 2000",
		`keys.prefix = "left_super"`:                                                 "keys.prefix: \"left_super\" is a modifier",
		"[on]\nback = \"program.nothing\"":                                           "on.back: there is no command \"program.nothing\"; commands are named as tab.next, programs as program.lock",
		"[on]\nended = \"clipboard.paste\"":                                          "on.ended: clipboard.paste is run by a key alone",
		"[on]\nback_after = 0":                                                       "on.back_after: 0 is not from 1 to 86400",
		"[panes]\nground_unfocused = \"red\"":                                        "panes.ground_unfocused: \"red\" is no color",
		`keys.repeat_time = 99`:                                                      "keys.repeat_time: 99 is not from 100 to 5000",
		`keys.repeats = "tab.next"`:                                                  "keys.repeats: ",
		`keys.repeats = ["tab.next", "program.border"]`:                              "keys.repeats: there is no command \"program.border\"",
		`keys.repeats = ["list.choose"]`:                                             "keys.repeats: there is no command \"list.choose\"",
		"[keys]\npane.close = \"prefix c\"\ntab.new = \"prefix c\"":                  "keys.pane.close: prefix c is already tab.new's",
		"[keys]\npane.close = [\"prefix &\", \"prefix p\"]\ntab.prev = \"prefix p\"": "keys.pane.close: prefix p is already tab.prev's",
		"[keys]\ntab.new = [\"prefix c\", 3]":                                        "keys.tab.new[1]: ",
		"[keys]\nprefix = \"ctrl_b\"\ntab.new = \"prefix ctrl_b\"":                   "keys.tab.new: ctrl_b is the prefix",
		"keys.prefix = \"\"\nkeys.tab.new = \"prefix c\"":                            "keys.tab.new: c is typed into programs",
		"[keys]\nalterm.list = 3":                                                    "keys.alterm.list: ",
		"[links]\nmodifier = \"super\"":                                              "links.modifier: \"super\" is not ctrl, alt or shift",
		"[links]\nschemes = [\"http://\"]":                                           "links.schemes: \"http://\" is no scheme",
		"[links]\nschemes = [\"-x\"]":                                                "links.schemes: \"-x\" is no scheme",
		"[links]\nopener = []":                                                       "links.opener: no program is named",
		"[colors]\nforeground = \"red\"":                                             "colors.foreground: \"red\" is no color",
		"[colors]\nforeground = \"#fff\"":                                            "colors.foreground: \"#fff\" is no color",
		"[colors]\nbackground = \"\"":                                                "colors.background: \"\" is no color",
		"[colors]\nbackground = \"00ff00\"":                                          "colors.background: \"00ff00\" is no color",
		"[colors]\nbackground = 0":                                                   "colors.background: ",
		"[colors]\npalette = []":                                                     "colors.palette: it has 0 colors, not 16",
		"[colors]\npalette = \"#000000\"":                                            "colors.palette: ",
		"[colors]\n" + sixteen("#00000g"):                                            "colors.palette: \"#00000g\" is no color",
		"[colors]\n" + strings.Replace(sixteen("#000000"), "]", ", \"#000000\"]", 1): "colors.palette: it has 17 colors, not 16",
		"[keys]\nalterm.list = \"L\"":                                                "keys.alterm.list: shift_l is typed into programs; write \"prefix shift_l\"",
		"[keys]\nalterm.list = \"prefix\"":                                           "keys.alterm.list: \"prefix\" names no key",
		"[keys]\nalterm.list = \"prefix \"":                                          "keys.alterm.list: \"prefix \" names no key",
		"[keys]\ntext.take = \"prefix f1\"":                                          "keys.text.take: \"prefix f1\": no prefix leads a key here",
		"[keys]\nalterm.list = \"ctrl_tab\"\ntab.next = \"ctrl_tab\"":                "keys.alterm.list: ctrl_tab is already tab.next's",
		"keys.prefix = \"ctrl_tab\"\n[keys.tab]\nnext = \"ctrl_tab\"":                "keys.tab.next: ctrl_tab is the prefix",
		"[keys]\nprefix = \"ctrl_b\"\ntext.take = \"ctrl_b\"":                        "keys.text.take: ctrl_b is the prefix",
		"[keys]\ntext.erase = \"x\"":                                                 "keys.text.erase: x types, which over a text typed is that text",
		"[keys]\ntext.leave = \"space\"":                                             "keys.text.leave: space types",
		"keys.prefix = ":                                                             "",
		"[keys]\nprefix = \"\"\n" + alone:                                            "-",
		"[keys]\nprefix = \"\"\n" + alone + "send.new = \"alt_c\"":                   "keys.send.new: alt_c is already tab.new's",
		"[keys]\nprefix = \"\"\n" + alone + "[panes]\nstep = 0":                      "panes.step: 0 is not from 1 to 100",
		"[panes]\nfocused = { style = \"green\" }":                                   "panes.focused.style: \"green\" is no style",
		"[panes]\nline = \"#000000\"":                                                "panes.line: ",
		"[panes]\nline = { kind = \"half\" }":                                        "panes.line.kind: \"half\" is not light, heavy, double or block",
		"[panes]\nfocused = { kind = \"thick\" }":                                    "panes.focused.kind: \"thick\" is not light, heavy, double, block, half or band",
		"[panes]\nfocused = { nested = \"thin\" }":                                   "panes.focused.nested: \"thin\" is not light, heavy, double, block, half or band",
		"[panes]\nmark = \"star\"":                                                   "panes.mark: \"star\" is not none, tee, arrow or wedge",
		"[panes]\narrows = { up = \"abcdef\" }":                                      "panes.arrows.up: it has 6 characters, and an arrow 5 at most",
		"[panes]\narrows = { down = \"中\" }":                                         "panes.arrows.down: \"中\" holds what takes no column, or two",
		"[panes]\narrows = { left = \"e\u0301\" }":                                   "panes.arrows.left: ",
		"[panes]\narrows = { right = \"\\u0007\" }":                                  "panes.arrows.right: ",
		"[panes]\nprompt_failed = { ground = \"red\" }":                              "panes.prompt_failed.ground: \"red\" is no color",
		"[panes]\nground = \"blue\"":                                                 "panes.ground: \"blue\" is no color",
		"[panes]\nlabel = [\"title\"]":                                               "panes.label: \"title\" is not program or dir",
		"[panes]\ndim = 1":                                                           "panes.dim: ",
		"[cursor]\ncolor = \"amber\"":                                                "cursor.color: \"amber\" is no color",
		"[cursor]\nbar = { as = \"none\" }":                                          "cursor.bar.as: \"none\" is not block, underline or bar",
		"[cursor]\nblock = { color = \"#fff\" }":                                     "cursor.block.color: \"#fff\" is no color",
		"[cursor]\nblock = \"#ffffff\"":                                              "cursor.block: ",
		"[cursor]\nshape = \"hollow\"":                                               "cursor.shape: \"hollow\" is not block, underline or bar",
		"[cursor]\nblink = true":                                                     "cursor.blink: ",
		"[cursor]\nblink = \"yes\"":                                                  "cursor.blink: \"yes\" is not program, always or never",
		"[cursor]\nblink_time = 99":                                                  "cursor.blink_time: 99 is not from 100 to 5000",
		"[cursor]\nblink_rest = -1":                                                  "cursor.blink_rest: -1 is not from 0 to 3600",
		"[cursor]\npane_unfocused = { shape = \"bar\" }":                             "cursor.pane_unfocused.shape: \"bar\" is not none, block or underline",
		"[cursor]\nfind = { pane = \"\" }":                                           "cursor.find.pane: \"\" is no color",
		"[cursor]\nfind = { time = 99 }":                                             "cursor.find.time: 99 is not from 100 to 10000",
		"[cursor]\nwindow_unfocused = { shape = \"thin\" }":                          "cursor.window_unfocused.shape: \"thin\" is not none, block, underline, bar or hollow",
		"[line]\nedit = \"emacs\"":                                                   "line.edit: \"emacs\" is not shell or vi",
		"[line]\nbegins = \"visual\"":                                                "line.begins: \"visual\" is not insert or command",
		"[line]\ncursor = { visual = \"none\" }":                                     "line.cursor.visual: \"none\" is not block, underline or bar",
		"[line.insert]\nsearch = \"x\"":                                              "line.insert.search: x types, which in a mode that types is that text",
		"[vi.insert]\ncommand = \"j k\"":                                             "vi.insert.command: j types",
		"[vi.command]\nundo = \"g d\"\nredo = \"g d\"":                               "vi.command.redo: g d is already undo's",
		"[vi.command]\nundo = \"g\"\ntop = \"g t\"":                                  "vi.command.undo: g begins as top's key does, g t",
		"[vi.command]\ncount = [\"1\", \"2\"]":                                       "vi.command.count: it has 2 keys, not one for each digit from 0 to 9",
		"[vi.object]\ninner_word = \"a b c d e\"":                                    "vi.object.inner_word: \"a b c d e\" is 5 keys, more than 4",
		"[vi.object]\ninner_word = \"i ctrl\"":                                       "vi.object.inner_word: \"ctrl\" names no key",
		"[vi.command]\nlist = \"l\"":                                                 "unknown key \"vi.command.list\"",
		"[vi]\ncommand = 3":                                                          "vi.command: ",
	} {
		_, err := Load(settings(t, text))
		switch {
		case key == "-" && err != nil:
			t.Errorf("%q: refused: %v", text, err)
		case key != "-" && (err == nil || !strings.Contains(err.Error(), key)):
			t.Errorf("%q: %v, want it refused at %q", text, err, key)
		}
	}
}

// A key is one command's in each place it is pressed in, and may be another's in another:
// after the prefix, over the list, over a search's text, in the mode, alone in the window
func TestAKeyIsOneCommandsInEachPlace(t *testing.T) {
	for text, refused := range map[string]string{
		"":                                      "", // enter and escape are the list's and a search's text's both
		"[keys]\npane.close = \"prefix enter\"": "",
		"[keys]\ntext.erase = \"up\"":           "",
		"[keys.select]\nselect_lines = [\"V\", \"ctrl_shift_t\", \"c\"]":                  "",
		"[keys.select]\nleave = \"ctrl_b\"\npage_up = \"page_up\"":                        "", // the prefix, pressed twice
		"[keys]\nlist.choose = \"ctrl_tab\"":                                              "",
		"[keys.list]\nchoose = \"up\"\nup = \"up\"":                                       "keys.list.up: up is already list.choose's",
		"[keys]\nlist.choose = \"s\"\nview.line_up = \"prefix enter\"":                    "", // a list's keys are its own
		"[keys]\nlist.leave = \"s\"\nalterm.list = \"prefix s\"":                          "", // both leave it
		"[keys.text]\nerase = \"f2\"\ntake = \"f2\"":                                      "keys.text.erase: f2 is already text.take's",
		"[keys]\nview.search_back = \"prefix c\"\ntab.new = [\"prefix a\", \"prefix c\"]": "keys.view.search_back: prefix c is already tab.new's",
		"[keys.select]\ndrop = \"q\"\nleave = \"q\"":                                      "keys.select.leave: q is already select.drop's",
		"[keys]\nprefix = \"\"\n" + alone + "pane.close = \"prefix escape\"\n":            "",
	} {
		cfg, err := Load(settings(t, strings.Replace(text, "pane.close = \"\"\n", "", 1)))
		switch {
		case refused == "" && err != nil, refused != "" && (err == nil || !strings.Contains(err.Error(), refused)):
			t.Errorf("%q: %v, want %q", text, err, refused)
		case refused == "" && len(cfg.Keys[OverText][CommandTextTake]) == 0:
			t.Errorf("%q: taken with no key", text)
		}
	}
	cfg := Default()
	enter := event(terminal.KeyEnter, 0, 0, 0, "", 0)
	for at, want := range [Places]Command{AfterPrefix: Commands, Alone: Commands, OverList: CommandListChoose, OverText: CommandTextTake, InMode: CommandCopy} {
		if got, bound := cfg.Keys[at].Command(enter); bound != (want < Commands) || bound && got != want {
			t.Errorf("at %v enter runs %v, %v", at, got, bound)
		}
	}
}

// A key the file gives, to a command, to a program or as the prefix, is no other command's by
// default: one that has it so keeps the rest of its keys, and nothing is said
func TestTheFileWinsOverADefault(t *testing.T) {
	is := func(spelled ...string) (keys []Chord) {
		for _, s := range spelled {
			k, _ := ParseChord(s)
			keys = append(keys, k)
		}
		return keys
	}
	for text, set := range map[string]func(behind, alone Keys, cfg *Config){
		"[keys.pane]\nsplit_down = \"prefix n\"": func(behind, alone Keys, cfg *Config) {
			behind[CommandSplitDown], behind[CommandNext] = is("n"), nil // which keeps the one pressed alone
		},
		"[keys]\npane.close = [\"prefix shift_n\", \"prefix c\"]\nalterm.list = [\"f2\", \"ctrl_+\"]": func(behind, alone Keys, cfg *Config) {
			behind[CommandKill], behind[CommandNew], behind[CommandList] = is("N", "c"), nil, nil
			alone[CommandList], alone[CommandZoomIn] = is("f2", "ctrl_+"), is("ctrl_=")
		},
		"[keys.list]\nchoose = \"up\"": func(_, _ Keys, cfg *Config) {
			cfg.Keys[OverList][CommandListChoose], cfg.Keys[OverList][CommandLineUp] = is("up"), is("k")
		},
		"[keys.select]\ndrop = \"y\"": func(_, _ Keys, cfg *Config) {
			cfg.Keys[InMode][CommandDrop], cfg.Keys[InMode][CommandCopy] = is("y"), is("enter")
		},
		"[keys]\nprefix = \"\"\npane.close = [\"prefix f5\", \"f6\"]": func(behind, alone Keys, cfg *Config) { // pressed alone a default takes no key from a program
			clear(behind)
			cfg.Prefix, behind[CommandKill], alone[CommandKill] = Chord{}, is("f5"), is("f6")
		},
		"keys.prefix = \"c\"": func(behind, _ Keys, cfg *Config) { cfg.Prefix, behind[CommandNew] = is("c")[0], nil },
		"keys.prefix = \"k\"": func(_, _ Keys, cfg *Config) { cfg.Prefix, cfg.Keys[OverList][CommandLineUp] = is("k")[0], is("up") },
		"[programs]\nlock = { run = [\"a\"] }\n[keys.program]\nlock = [\"prefix c\", \"alt_right\"]": func(_, _ Keys, cfg *Config) {
			cfg.Programs = []Program{{Name: "lock", Run: []string{"a"}, Tab: true}}
			for at := range cfg.Keys {
				cfg.Keys[at] = append(cfg.Keys[at], nil)
			}
			cfg.Keys[AfterPrefix][Commands], cfg.Keys[AfterPrefix][CommandNew] = is("c"), nil
			cfg.Keys[Alone][Commands], cfg.Keys[Alone][CommandNext] = is("alt_right"), nil
		},
	} {
		want := Default()
		set(want.Keys[AfterPrefix], want.Keys[Alone], &want)
		cfg, err := Load(settings(t, text))
		for at := range cfg.Keys {
			if got, want := cfg.Keys[at], want.Keys[at]; err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%q: %v, and the keys at %d are\n%v\nwant\n%v", text, err, at, got, want)
			}
		}
	}
}

// A program of the settings' is bound by its name in [keys.program], behind the prefix and alone but not in the mode,
// runs in a tab where nothing is said of that, and may have a command's name
func TestAProgramIsBoundByItsName(t *testing.T) {
	cfg, err := Load(settings(t, "[programs]\nshot = { run = [\"import\", \"/tmp/a b.png\"], place = \"background\" }\nlock = { run = [\"cmatrix\", \"-s\"] }\n"+
		"\"a b\" = { run = [\"top\"], place = \"tab\" }\nnew = { run = [\"b\"] }\n[keys.program]\nlock = [\"prefix x\", \"alt_x\", \"f5\"]\nshot = \"alt_s\"\nnew = \"f7\"\n[on]\nback = \"program.new\"\nfocus = \"tab.new\"\nended = \"program.\\\"a b\\\"\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if want := []Program{{Name: "a b", Run: []string{"top"}, Tab: true}, {Name: "lock", Run: []string{"cmatrix", "-s"}, Tab: true}, {Name: "new", Run: []string{"b"}, Tab: true}, {Name: "shot", Run: []string{"import", "/tmp/a b.png"}}}; !reflect.DeepEqual(cfg.Programs, want) {
		t.Errorf("the programs are %+v, want %+v", cfg.Programs, want)
	}
	if on := cfg.On; on.Back.Command != Commands+2 || on.Focus.Command != CommandNew || on.Ended.Command != Commands {
		t.Errorf("what happens runs %+v", on)
	}
	for spelled, want := range map[string][2]string{"x": {"lock", ""}, "alt_x": {"", "lock"}, "f5": {"", "lock"}, "f7": {"", "new"}, "alt_s": {"", "shot"}, "f6": {}} {
		k, _ := ParseChord(spelled)
		ev := event(k.Key, k.Rune, 0, 0, "", k.Mods)
		for i, at := range [...]Place{AfterPrefix, Alone} {
			got := ""
			if c, bound := cfg.Keys[at].Command(ev); bound {
				got = cfg.Programs[c-Commands].Name
			}
			if got != want[i] {
				t.Errorf("%s at %d runs %q, want %q", spelled, at, got, want[i])
			}
		}
	}
	const lock = "[programs]\nlock = { run = [\"cmatrix\"] }\n"
	for text, want := range map[string]string{
		"[programs]\nlock = {}\n":                                                                                      "line 2: programs.lock.run: no program is named",
		"[programs]\n\"a b\" = { run = [\"\"] }\n":                                                                     "line 2: programs.\"a b\".run: no program is named",
		"[programs]\nlock = { run = [\"a\"], place = \"window\" }\n":                                                   "line 2: programs.lock.place: \"window\" is not tab or background",
		"[programs]\nlock = { run = [\"a\"], place = \"\" }\n":                                                         "line 2: programs.lock.place: \"\" is not tab or background",
		"[programs]\nlock = { run = [\"a\"], key = \"x\" }\n":                                                          "line 2: unknown key \"programs.lock.key\"",
		"[programs.lock]\nrun = \"cmatrix\"\n":                                                                         "line 2: programs.lock.run: ",
		"[keys.program]\nlock = \"prefix x\"\n":                                                                        "line 2: unknown key \"keys.program.lock\"",
		lock + "[keys.select]\nlock = \"x\"\n":                                                                         "line 4: unknown key \"keys.select.lock\"",
		lock + "[keys.program]\nlock = \"prefix c\"\n[keys.tab]\nnew = \"prefix c\"\n":                                 "line 4: keys.program.lock: prefix c is already tab.new's",
		lock + "[keys.program]\nlock = \"x\"\n":                                                                        "line 4: keys.program.lock: x is typed into programs",
		lock + "top_ = { run = [\"a\"] }\n[keys.program]\ntop_ = \"prefix x\"\nlock = [\"prefix f1\", \"prefix x\"]\n": "line 5: keys.program.top_: prefix x is already program.lock's",
	} {
		if _, err := Load(settings(t, text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want it refused as %q", text, err, want)
		}
	}
}

// A program run again has one line or a list of them, and the server's state directory is named for
// its socket's: no two have one, and a server that starts after a reboot finds the one before's
func TestASessionIsKeptByItsSettings(t *testing.T) {
	cfg, err := Load(settings(t, "[restore]\nevery = 5\nhistory = 2000\n[restore.programs]\nhtop = { run = [\"htop\", \"-d\"] }\n"+
		"nvim = [{ file = \"Session.vim\", run = [\"nvim\", \"-S\"] }, { run = [\"nvim\"] }]\n"))
	want := Restore{Every: 5 * time.Second, History: 2000, Programs: map[string][]Again{"htop": {{Run: []string{"htop", "-d"}}}, "nvim": {{File: "Session.vim", Run: []string{"nvim", "-S"}}, {Run: []string{"nvim"}}}}}
	if err != nil || !reflect.DeepEqual(cfg.Restore, want) {
		t.Errorf("the settings are %+v, %v; want %+v", cfg.Restore, err, want)
	}
	if runtime.GOOS == "windows" {
		return
	}
	t.Setenv("HOME", "/home/user")
	for _, c := range [][3]string{{"", "/run/user/1000/alterm/server.sock", "/home/user/.local/state/alterm/%run%user%1000%alterm"}, {"state", "/tmp/alterm-1001/server.sock", "/home/user/.local/state/alterm/%tmp%alterm-1001"},
		{"/state", "/a%b/alterm/server.sock", "/state/alterm/%a%%b%alterm"}, {"/state", "/a/b/alterm/server.sock", "/state/alterm/%a%b%alterm"}} {
		if t.Setenv("XDG_STATE_HOME", c[0]); State(c[1]) != c[2] {
			t.Errorf("with the state directory %q a server at %s keeps its sessions in %s, not in %s", c[0], c[1], State(c[1]), c[2])
		}
	}
	if t.Setenv("HOME", ""); State("/a/server.sock") != "/state/alterm/%a" {
		t.Error("a state directory that is set wants a home")
	}
	if t.Setenv("XDG_STATE_HOME", ""); State("/a/server.sock") != "" {
		t.Error("with no home there is a state directory")
	}
}

// A program's arguments are typed again where a line has an expression for each that matches it
// whole, and are put where its words say; and none is that a line of text cannot hold, or that a
// program may take for an option where the line says no option
func TestALineTakesTheArgumentsItsExpressionsMatch(t *testing.T) {
	const host = "[A-Za-z0-9_][A-Za-z0-9_.@-]*"
	for _, c := range []struct {
		args, run, had, typed []string // typed nil where the line takes them not
	}{
		{[]string{host}, []string{"ssh", "{1}"}, []string{"me@far.lan"}, []string{"ssh", "me@far.lan"}},
		{[]string{host}, []string{"ssh", "-t", "{1}", "tmux new -A -s {1}{{}}"}, []string{"far"}, []string{"ssh", "-t", "far", "tmux new -A -s far{}"}},
		{[]string{"-p", "[0-9]+", host}, []string{"ssh", "{3}", "-p{2}"}, []string{"-p", "22", "far"}, []string{"ssh", "far", "-p22"}},
		{nil, []string{"nvim", "{1}"}, []string{"a", "\n"}, []string{"nvim", "{1}"}},
		{nil, []string{"nvim", "{args}", "x{args}"}, []string{"-O", "a b", "+{1}"}, []string{"nvim", "-O", "a b", "+{1}", "x{args}"}},
		{nil, []string{"nvim", "{args}"}, nil, []string{"nvim"}},
		{nil, []string{"nvim", "{args}"}, []string{"a\rid"}, nil},
		{nil, []string{"nvim", "{args}"}, []string{"a\xff"}, nil},
		{nil, []string{"nvim", "{args}"}, []string{strings.Repeat("a", ArgMost+1)}, nil},
		{nil, []string{"nvim", "{args}"}, slices.Repeat([]string{"a"}, ArgCount), append([]string{"nvim"}, slices.Repeat([]string{"a"}, ArgCount)...)},
		{nil, []string{"nvim", "{args}"}, slices.Repeat([]string{"a"}, ArgCount+1), nil},
		{[]string{}, []string{"htop"}, nil, []string{"htop"}},
		{[]string{}, []string{"htop"}, []string{"-d"}, nil},
		{[]string{host}, []string{"ssh", "{1}"}, nil, nil},
		{[]string{host}, []string{"ssh", "{1}"}, []string{"far", "uptime"}, nil},
		{[]string{host}, []string{"ssh", "{1}"}, []string{"-oProxyCommand=id", "far"}, nil},
		{[]string{host}, []string{"ssh", "{1}"}, []string{"far;id"}, nil},
		{[]string{host}, []string{"ssh", "{1}"}, []string{"a b"}, nil},
		{[]string{host}, []string{"ssh", "{1}"}, []string{""}, nil},
		{[]string{"a|b"}, []string{"x", "{1}"}, []string{"ab"}, nil},
		{[]string{"(?m)^a$"}, []string{"x", "{1}"}, []string{"a\nid"}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{"-v"}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{"a\rid"}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{"a\u009bid"}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{"a\xff"}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{strings.Repeat("a", ArgMost+1)}, nil},
		{[]string{"(?s).*"}, []string{"x", "{1}"}, []string{"it's $HOME"}, []string{"x", "it's $HOME"}},
		{[]string{"-.*"}, []string{"x", "{1}"}, []string{"-v"}, []string{"x", "-v"}},
		{slices.Repeat([]string{".*"}, 5), []string{"x", "{5}"}, slices.Repeat([]string{strings.Repeat("a", ArgMost)}, 5), nil},
	} {
		var text strings.Builder
		q := func(words []string) string { return strings.ReplaceAll(fmt.Sprintf("%q", words), "\" \"", "\", \"") }
		fmt.Fprintf(&text, "[restore.programs]\nx = { run = %s", q(c.run))
		if c.args != nil {
			fmt.Fprintf(&text, ", args = %s", q(c.args))
		}
		cfg, err := Load(settings(t, text.String()+" }\n"))
		if err != nil {
			t.Errorf("%s: %v", &text, err)
			continue
		}
		line := cfg.Restore.Programs["x"][0]
		if fits := line.Fits(c.had); fits != (c.typed != nil) || fits && !slices.Equal(line.Typed(c.had), c.typed) {
			t.Errorf("%s: of %.40q %q is typed, %v", &text, c.had, line.Typed(append(c.had, "", "", "")), fits)
		}
	}
}

// alone binds every command to a chord, as a window may with no prefix, but one
// of the list's, which no program reads, to a character
const alone = "tab.new = \"alt_c\"\ntab.next = \"alt_n\"\ntab.prev = \"alt_p\"\nalterm.detach = \"alt_d\"\npane.close = \"\"\nalterm.list = \"f2\"\nlist.leave = \"q\"\n" +
	"view.page_up = \"shift_page_up\"\nview.page_down = \"shift_page_down\"\nview.line_up = \"shift_up\"\nview.line_down = \"shift_down\"\n" +
	"view.top = \"shift_home\"\nview.live = \"shift_end\"\nclipboard.copy = \"ctrl_insert\"\nclipboard.paste = \"\"\nclipboard.paste_primary = \"alt_insert\"\n" +
	"window.zoom_in = \"ctrl_=\"\nwindow.zoom_out = \"ctrl_-\"\nwindow.zoom_reset = \"ctrl_0\"\nwindow.fullscreen = \"f11\"\n" +
	"view.select = \"ctrl_space\"\nview.search_back = \"alt_f\"\nview.search_forth = \"\"\n"

// Windows' defaults, which no test runs there to read, are taken, and a chord fills
// the screen there alone
func TestAChordFillsTheScreenOnWindowsAlone(t *testing.T) {
	for windows, want := range map[bool][]Chord{true: {{Key: terminal.KeyF11}, {Key: terminal.KeyEnter, Mods: alt}}, false: nil} {
		f, _ := defaults(windows)
		cfg, faults := f.config([allTables]spelled{})
		if got := cfg.Keys[Alone][CommandFullscreen]; len(faults) > 0 || !slices.Equal(got, want) {
			t.Errorf("on Windows %v: %v, and full screen by %q, want %q", windows, faults, got, want)
		}
	}
}

// Each key of a command's list runs it, whichever form the terminal reports it in, and
// a list of none unbinds it
func TestEachKeyOfAListRunsItsCommand(t *testing.T) {
	cfg, err := Load(settings(t, "[keys.tab]\nnew = [\"prefix c\", \"prefix ctrl_c\", \"prefix с\"]\n[keys.pane]\nclose = []\n")) // the last Cyrillic
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at   Place
		ev   terminal.Event
		want Command // Commands for none
	}{
		{AfterPrefix, event(char, 'c', 0, 0, "c", 0), CommandNew}, {AfterPrefix, folded(terminal.KeyCtrlC, 0, 0), CommandNew},
		{AfterPrefix, folded(char, 'с', 0), CommandNew}, {AfterPrefix, folded(char, 'x', 0), Commands},
		{Alone, event(char, '=', 0, 0, "", ctrl), CommandZoomIn}, {Alone, event(char, '=', '+', 0, "", ctrl|shift), CommandZoomIn},
		{Alone, event(char, '+', 0, 0, "", ctrl), CommandZoomIn}, {Alone, event(char, '=', '+', 0, "+", shift), Commands},
	} {
		if got, bound := cfg.Keys[c.at].Command(c.ev); bound != (c.want < Commands) || bound && got != c.want {
			t.Errorf("%+v runs %v, %v; want command %d of %d", c.ev, got, bound, c.want, Commands)
		}
	}
}

// Whatever a settings file holds, it is taken or refused, and one taken holds what the
// client rests on: a key is one command's in each place it is pressed in, none pressed
// alone or over a search's text types, the lists, the colors and the strip written as they are
// spelled read back the same, and the numbers are within their bounds
func FuzzAnySettingsAreTakenOrRefused(f *testing.F) {
	for _, text := range []string{"", "[keys]\nprefix = \"\"\n" + alone, "window.text_size = 12\nsession.history = 0\nwindow.zoom_modifier = \"\"\nkeys.nested = true\n",
		"[keys.tab]\nnew = [\"prefix c\", \"prefix ctrl_c\", \"\"]\n[keys.pane]\nclose = []\n[keys.window]\nzoom_in = \"ctrl_+\"\nfullscreen = [\"f11\", \"alt_enter\"]\n", "fonts.fallback = [\"/a.ttc#2\", \"/b\"]\n",
		"[keys.pane]\nsplit_down = \"prefix -\"\n[keys.text]\nleave = \"s\"\n[panes]\nline = { style = \"#262626\" }\nfocused = {}\nstep = 9\n", "[panes]\nline = { kind = \"double\" }\nfocused = { kind = \"band\", nested = \"half\", style = \"bold\" }\nmark = \"arrow\"\narrows = { up = \"╾▴╼\", left = \"\ue0b2\", down = \"^\" }\n", "[panes]\ndim = true\nground = \"#14202c\"\nlabel = [\"program\", \"dir\"]\nprompt_failed = { ground = \"#4a1212\" }\n",
		"[keys.alterm]\nreload = \"prefix r\"\nreload = [\"f5\", \"ctrl_shift_r\"]\n[keys.pane]\nclose = \"prefix c\"\n", "a.b = 1\n[[strip.left]]\n[a\n",
		"[programs]\nlock = { run = [\"cmatrix\", \"-s\"] }\n\"a b\" = { run = [\"b\"], place = \"background\" }\n[keys.program]\nlock = \"prefix x\"\n\"a b\" = [\"alt_x\", \"f5\"]\nlock = \"\"\n",
		"[programs]\nnew = { run = [] }\n[keys.select]\nnew = \"x\"\n", "[keys.select]\nleave = [\"q\", \"ctrl_b\"]\npage_up = []\nword_end = \"\"\n[keys.text]\ntake = \"enter\"\n[keys.list]\nchoose = [\"enter\", \"x\"]\n", "keys.repeats = [\"layout.border_left\", \"program.lock\", \"tab.next\"]\nkeys.repeat_time = 5_000\n[programs]\nlock = { run = [\"a\"] }\n[keys.layout]\nborder_left = \"prefix H\"\nswap_up = \"prefix K\"\nmain = \"prefix m\"\n[keys.pane]\nsync = \"prefix a\"\n[keys.send]\ngroup = \"prefix g\"\n[keys.tab]\nmove_group = [\"prefix G\", \"prefix alt_g\"]\n", "[on]\nback = \"alterm.cursor_find\"\nback_after = 0x10\nended = \"program.lock\"\n[programs]\nlock = { run = [\"a\"] }\n[panes]\nground_unfocused = \"#102030\"\n", "[clipboard]\nkept = 20\nkept_bytes = 0x1000\n[keys.clipboard]\nlist = [\"prefix #\", \"prefix =\"]\ncopy = \"prefix enter\"\n", "keys.tap_time = 300\nkeys.prefix = \"alt_alt\"\n[keys.alterm]\ncursor_find = [\"ctrl_ctrl\", \"super_super\"]\n[keys.select]\nleave = \"shift_shift\"\n", "keys.prefix = \"f12\"\n[links]\nopener = [\"a\", \"b\"]\nschemes = []\n",
		"window.maximized = true\n[colors]\nforeground = \"#c0CAf5\"\nbackground = \"#1a1b26\"\n" + sixteen("#f7768e"), "[colors]\npalette = [\"#000000\", \"#fff\"]\n",
		"[strip]\nrow = \"tabs\"\nat = \"top\"\nalign = \"center\"\nstyle = \"on #262626\"\nleft = [{ text = \" {group}\", style = \"bold #87d787\" }, { text = \"{{{ host}: }}\" }, { text = \" PREFIX \", style = \"#000000 on #87d787\", when = \"prefix\" }]\n" +
			"tab = { text = \" {number}:{name}{ marks} \", style = \"#87d7d7\" }\nshown = { text = \"[{number}{(title)}]\" }\nbell = { style = \"bold\" }\nunseen = { style = \"bold #ff8787\" }\n",
		"[[strip.right]]\ntext = \"{prefix}\"\n[[strip.right]]\ntext = \"{\"\n",
		"[strip]\nright = [{ run = [\"/a/status.sh\", \"-sgr\", \"\"], every = 1, style = \"#afd7d7\" }, { run = [\"b\"], every = 86400, when = \"prefix\" }, { time = \"%F %T+00:00 \", utc = true }, { time = \"%% %s\" }]\n", "strip.row = \"tabs\"\n",
		"[strip]\nright = [{ text = \" {status}{ took}\", when = \"failed\" }, { began = \" %H:%M\", utc = true, when = \"passed\" }, { text = \"{took}\", when = \"runs\" }]\nended = { mark = \"*\" }\nfailed = { mark = \"\\u2717\", style = \"bold\" }\nsynced = { mark = \"both\", style = \"\" }\n",
		"[keys.shell]\nprompt_prev = \"prefix [\"\noutput_copy = \"prefix o\"\nprompt_prev = \"alt_[\"\nfailed_prev = \"f9\"\n[keys.view]\nselect = \"prefix space\"\n[keys.select]\nprompt_next = [\"]\", \"}\"]\noutput_select = \"o\"\n",
		"[cursor]\ncolor = \"#ffb000\"\nbar = { color = \"#2ee66b\", as = \"block\" }\nunderline = {}\nshape = \"bar\"\nblink = \"always\"\nblink_time = 100\nblink_rest = 0\n" +
			"pane_unfocused = { shape = \"underline\", color = \"#555555\" }\nwindow_unfocused = { shape = \"hollow\" }\nfind = { lines = \"#d0b060\", time = 900 }\n[keys.alterm]\ncursor_find = \"f9\"\n",
		"[line]\nedit = \"vi\"\n", "[line]\nedit = \"vi\"\nbegins = \"command\"\nclipboard = true\ncursor = { insert = \"block\", replace = \"bar\" }\n[line.insert]\nenter = [\"enter\", \"ctrl_j\"]\nsearch = \"\"\n[line.command]\nsearch = \"space s\"\n",
		"line.edit = \"vi\"\n[vi]\ninsert = { command = [\"escape\", \"ctrl_[\"] }\n[vi.command]\nundo = \"d\"\nredo = [\"g\", \"U\"]\ncount = \"\"\n[vi.visual]\ndelete = \"o\"\n[vi.object]\ninner_word = [\"i w\", \"i space\"]\n",
		"[line]\nedit = \"vi\"\n[vi.command]\ndelete_one = \"1\"\nleave = \"ctrl_ctrl\"\ncount = [\"0\", \"!\", \"@\", \"#\", \"$\", \"%\", \"^\", \"&\", \"*\", \"\"]\n",
		"[strip]\nright = [{ text = \" {mode}{ keys} \", when = \"command\" }, { text = \"{keys}\", when = \"shell\" }]\n"} {
		f.Add([]byte(text))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		cfg, err := read(data, false)
		if err != nil {
			why, ok := err.(Refusal)
			if last := 1 + bytes.Count(data, []byte("\n")); !ok || len(why) == 0 || slices.ContainsFunc(why, func(f Fault) bool { return f.Line < 0 || f.Line > last || f.Why == "" }) {
				t.Fatalf("refused, of %d lines, as %#v", last, err)
			}
			if rest, left, some := rest(data, false); !some && !reflect.DeepEqual(rest, Default()) {
				t.Fatalf("with nothing of it read it is %+v", rest)
			} else if tree, err := toml.NewParser(data).Parse(); some && (err != nil || len(left) == 0 && ofOlder(tree) == nil) {
				t.Fatalf("refused, and read without a thing left out, %v", err)
			}
			return
		}
		if cfg.TextSize < 7 || cfg.TextSize > 96 || cfg.History < 0 || cfg.History > MaxHistory || len(cfg.Links.Opener) == 0 {
			t.Fatalf("taken with %+v", cfg)
		}
		if i := slices.IndexFunc(cfg.FallbackFonts, func(font string) bool { return !filepath.IsAbs(font) && strings.Contains(font, "/") }); i >= 0 {
			t.Fatalf("%q is taken as a font", cfg.FallbackFonts[i])
		}
		f, _ := defaults(false)
		f.Keys.Prefix = cfg.Prefix.String()
		if !slices.IsSortedFunc(cfg.Programs, func(a, b Program) int { return strings.Compare(a.Name, b.Name) }) {
			t.Fatalf("the programs are %+v", cfg.Programs)
		}
		for _, p := range cfg.Programs {
			if len(p.Run) == 0 || p.Run[0] == "" {
				t.Fatalf("%+v is taken as a program", p)
			}
			spelled := f.Programs[p.Name]
			spelled.Run, spelled.Place = p.Run, &programPlaces[map[bool]int{true: 0, false: 1}[p.Tab]]
			f.Programs = maps.Collect(maps.All(f.Programs))
			f.Programs[p.Name] = spelled
		}
		owner, tabled := map[Place]map[Chord]Command{}, f.keys()
		for c := range Commands + Command(len(cfg.Programs)) {
			for _, as := range cfg.names(c) {
				(*tabled[as.in])[as.name] = []string{}
			}
		}
		for i, keys := range cfg.Keys {
			at := Place(i)
			if len(keys) != int(Commands)+len(cfg.Programs) {
				t.Fatalf("at %d there are the keys of %d commands, of %d and %d programs", at, len(keys), Commands, len(cfg.Programs))
			}
			for n, bound := range keys {
				c := Command(n)
				in := slices.IndexFunc(cfg.names(c), func(as named) bool {
					return tables[as.in].at == at || at == Alone && tables[as.in].at == AfterPrefix
				})
				if in < 0 && len(bound) > 0 {
					t.Fatalf("%s has the keys %v at %d", cfg.name(c), bound, at)
				}
				for _, k := range bound {
					as, alone := cfg.names(c)[in], at == Alone || at == AfterPrefix && cfg.Prefix == (Chord{})
					(*tabled[as.in])[as.name] = append((*tabled[as.in])[as.name], spelledPressed(k.String(), at))
					p := at
					if alone { // whichever table's way it is spelled
						p = Alone
					}
					if owner[p] == nil {
						owner[p] = map[Chord]Command{}
					}
					if was, taken := owner[p][k]; k == (Chord{}) || k == cfg.Prefix && p != InMode || taken && was != c || (alone || p == OverText) && k.Types() {
						t.Fatalf("%v is taken as %s's key at %v, the prefix %v", k, cfg.name(c), p, cfg.Prefix)
					}
					owner[p][k] = c
				}
			}
		}
		f.Colors.Foreground, f.Colors.Background = cfg.Colors.Foreground.Hex(), cfg.Colors.Background.Hex()
		for i, c := range cfg.Colors.Palette {
			f.Colors.Palette[i] = c.Hex()
		}
		if f.Clipboard.Kept, f.Clipboard.KeptBytes = cfg.Copies.Kept, cfg.Copies.Bytes; cfg.Copies.Kept < 0 || cfg.Copies.Kept > 100 || cfg.Copies.Bytes < 1 || cfg.Copies.Bytes > 64<<20 {
			t.Fatalf("taken with %+v", cfg.Copies)
		}
		if f.Strip = spelledStrip(&cfg.Strip); !sound(&cfg.Strip) {
			t.Fatalf("taken with the strip %+v", cfg.Strip)
		}
		f.Panes.Line = ruled{lineKinds[cfg.Panes.LineKind], spelledStyle(cfg.Panes.Line)}
		f.Panes.Focused.Kind, f.Panes.Focused.Nested, f.Panes.Focused.Style = lineKinds[cfg.Panes.FocusedKind], lineKinds[cfg.Panes.NestedKind], spelledStyle(cfg.Panes.Focused)
		f.Panes.Mark, f.Panes.Step = marks[cfg.Panes.Mark], cfg.Panes.Step
		f.Panes.Arrows.Up, f.Panes.Arrows.Down, f.Panes.Arrows.Left, f.Panes.Arrows.Right = cfg.Panes.Arrows[0], cfg.Panes.Arrows[1], cfg.Panes.Arrows[2], cfg.Panes.Arrows[3]
		f.Panes.Dim, f.Panes.Ground, f.Panes.Unfocused, f.Panes.Label = cfg.Panes.Dim, spelledInk(cfg.Panes.Ground), spelledInk(cfg.Panes.Unfocused), nil
		f.Panes.PromptFailed.Ground = spelledInk(cfg.Panes.PromptFailed)
		for _, l := range cfg.Panes.Label {
			f.Panes.Label = append(f.Panes.Label, paneLabels[l])
		}
		spellCursor(&f, &cfg.Cursor)
		spellLine(t, &f, &cfg.Line)
		f.Keys.TapTime, f.Keys.RepeatTime, f.Keys.Repeats = int(cfg.TapTime/time.Millisecond), int(cfg.RepeatTime/time.Millisecond), nil
		for _, c := range cfg.Repeats {
			if !c.everywhere() {
				t.Fatalf("%s is taken as one that repeats", cfg.name(c))
			}
			f.Keys.Repeats = append(f.Keys.Repeats, cfg.name(c))
		}
		f.On.BackAfter = int(cfg.On.After / time.Second)
		for _, d := range [...]struct {
			does Does
			name *string
		}{{cfg.On.Back, &f.On.Back}, {cfg.On.Focus, &f.On.Focus}, {cfg.On.Ended, &f.On.Ended}} {
			if d.does.By != nil || d.does.Set() && (!d.does.Command.everywhere() || slices.Contains(byHand[:], d.does.Command)) {
				t.Fatalf("%+v is taken as what an event runs", d.does)
			} else if d.does.Set() {
				*d.name = cfg.name(d.does.Command)
			}
		}
		text, err := toml.Marshal(f)
		if err != nil {
			t.Fatal(err)
		}
		if back, err := read(text, false); err != nil || back.Prefix != cfg.Prefix || back.TapTime != cfg.TapTime || back.RepeatTime != cfg.RepeatTime || back.Copies != cfg.Copies || back.On != cfg.On || !slices.Equal(back.Repeats, cfg.Repeats) || back.Colors != cfg.Colors || !reflect.DeepEqual(back.Strip, cfg.Strip) || !reflect.DeepEqual(back.Panes, cfg.Panes) || back.Cursor != cfg.Cursor || !reflect.DeepEqual(back.Line, cfg.Line) ||
			!reflect.DeepEqual(back.Keys, cfg.Keys) || !reflect.DeepEqual(back.Programs, cfg.Programs) {
			t.Fatalf("written as\n%s\nthe keys read back as %v, %v, the strip as %+v, %v", text, back.Prefix, back.Keys, back.Strip, err)
		}
	})
}

func spelledInk(i Ink) string {
	if i.Set {
		return i.Hex()
	}
	return ""
}

// spellLine has f spell how a line is edited, in which no key begins as another of its table does
func spellLine(t *testing.T, f *file, l *Line) {
	f.Line.Edit, f.Line.Begins, f.Line.Clipboard = lineEdits[map[bool]int{true: 1}[l.Vi]], lineBegins[map[bool]int{true: 1}[l.Commanding]], l.Clipboard
	shape := func(m edit.Mode) string { return cursorNames[slices.Index(cursorShapes[:], l.Shapes[m])] }
	set := &f.Line.Cursor
	set.Insert, set.Command, set.Visual, set.Replace = shape(edit.Inserting), shape(edit.Commanding), shape(edit.SelectingRows), shape(edit.Replacing)
	if !l.Vi {
		return
	}
	for i, of := range lineTables {
		table := spelled{}
		for _, a := range of.names {
			if table[a.name] = []string{}; a.name == count {
				table[count] = make([]string, 10)
			}
		}
		for n, k := range l.Keys[i] {
			for _, o := range l.Keys[i][:n] {
				if least := min(len(k.Keys), len(o.Keys)); slices.Equal(k.Keys[:least], o.Keys[:least]) {
					t.Fatalf("%v and %v are both taken in %v", k, o, tableOf(len(tables)+i))
				}
			}
			if len(k.Keys) == 0 || of.typed && k.Keys[0].Types() {
				t.Fatalf("%v is taken in %v", k, tableOf(len(tables)+i))
			}
			if d := k.Does.Digit; d > 0 {
				table[count][d-1] = spelledKeys(k.Keys)
				continue
			}
			name := of.names[slices.IndexFunc(of.names, func(a asked) bool { return a.does == k.Does })].name
			table[name] = append(table[name], spelledKeys(k.Keys))
		}
		*f.keys()[len(tables)+i] = table
	}
}

// spellCursor has f spell the cursor c
func spellCursor(f *file, c *Cursor) {
	shape := func(s terminal.CursorShape) string {
		if i := slices.Index(cursorShapes[:], s); i >= 0 {
			return cursorNames[i]
		}
		return ""
	}
	set, ink := &f.Cursor, spelledInk
	set.Shape, set.Color, set.Blink, set.BlinkTime, set.BlinkRest = shape(c.Shape), ink(c.Color), blinks[c.Blink], int(c.BlinkTime/time.Millisecond), int(c.BlinkRest/time.Second)
	set.Block, set.Underline, set.Bar = drawn{ink(c.Block.Color), shape(c.Block.As)}, drawn{ink(c.Underline.Color), shape(c.Underline.As)}, drawn{ink(c.Bar.Color), shape(c.Bar.As)}
	set.Find.Pane, set.Find.Lines, set.Find.Time = c.Find.Pane.Hex(), c.Find.Lines.Hex(), int(c.Find.Time/time.Millisecond)
	set.PaneUnfocused, set.WindowUnfocused = shaped{shape(c.Pane.As), ink(c.Pane.Color)}, shaped{shape(c.Window.As), ink(c.Window.Color)}
}

// event is a key in full: its character unshifted or its name, what it types
// with Shift and in the base layout, and its text
func event(k terminal.Key, r, shifted, base rune, text string, m terminal.Modifier) terminal.Event {
	return terminal.Event{Type: terminal.EventKey, Key: k, Rune: r, Shifted: shifted, Base: base, Text: text, Modifiers: m, Report: terminal.KeyReportFull}
}

// folded is a key as a legacy terminal sends it, which one asked for keys in
// full sends until it has answered
func folded(k terminal.Key, r rune, m terminal.Modifier) terminal.Event {
	return terminal.Event{Type: terminal.EventKey, Key: k, Rune: r, Modifiers: m}
}

const (
	shift, ctrl, alt = terminal.ModShift, terminal.ModCtrl, terminal.ModAlt
	locks            = terminal.ModCapsLock | terminal.ModNumLock
	char             = terminal.KeyRune
)

// A chord is pressed by each event a terminal reports for its key, the locks
// left out, and by no other's; its spelling reads back as itself
func TestAChordIsTheKeyATerminalReports(t *testing.T) {
	for spelled, evs := range map[string]struct{ pressed, not []terminal.Event }{
		"ctrl_b": {[]terminal.Event{event(char, 'b', 0, 0, "", ctrl), event(char, 'b', 0, 0, "", ctrl|locks),
			event(char, 'и', 0, 'b', "", ctrl), folded(terminal.KeyCtrlB, 0, 0)},
			[]terminal.Event{event(char, 'b', 'B', 0, "", ctrl|shift), event(char, 'b', 0, 0, "b", 0), event(char, 'x', 0, 'b', "", ctrl)}}, // Dvorak's x
		"ctrl_shift_c": {[]terminal.Event{event(char, 'c', 'C', 0, "", ctrl|shift), event(char, 'с', 'С', 'c', "", ctrl|shift)},
			[]terminal.Event{event(char, 'c', 0, 0, "", ctrl), folded(terminal.KeyCtrlC, 0, 0)}},
		"ctrl_1": {[]terminal.Event{event(char, '1', 0, 0, "", ctrl)},
			[]terminal.Event{event(char, '1', '!', 0, "", ctrl|shift), event(terminal.KeyKP1, 0, 0, 0, "", ctrl)}},
		"ctrl_h":      {[]terminal.Event{event(char, 'h', 0, 0, "", ctrl)}, []terminal.Event{event(terminal.KeyBackspace, 0, 0, 0, "", 0)}},
		"shift_alt_x": {[]terminal.Event{event(char, 'x', 'X', 0, "X", alt|shift), folded(char, 'X', alt)}, []terminal.Event{event(char, 'x', 0, 0, "", alt)}},
		"super_v":     {[]terminal.Event{event(char, 'v', 0, 0, "v", terminal.ModSuper)}, []terminal.Event{event(char, 'v', 0, 0, "v", 0)}},
		"ctrl_ctrl": {[]terminal.Event{Twice(ctrl)}, []terminal.Event{event(terminal.KeyLeftCtrl, 0, 0, 0, "", ctrl), event(terminal.KeyRightCtrl, 0, 0, 0, "", ctrl), Twice(alt),
			event(char, 'b', 0, 0, "", ctrl)}},
		"meta_meta":       {[]terminal.Event{Twice(terminal.ModMeta)}, nil},
		"hyper_meta_f1":   {[]terminal.Event{event(terminal.KeyF1, 0, 0, 0, "", terminal.ModHyper|terminal.ModMeta)}, nil},
		"ctrl_space":      {[]terminal.Event{event(char, ' ', 0, 0, "", ctrl), folded(terminal.KeyCtrlSpace, 0, 0)}, nil},
		"ctrl_backslash":  {[]terminal.Event{event(char, '\\', 0, 0, "", ctrl)}, nil},
		"ctrl_underscore": {[]terminal.Event{event(char, '-', '_', 0, "", ctrl|shift), folded(terminal.KeyCtrlUnderscore, 0, 0)}, nil},
		"backtab":         {[]terminal.Event{event(terminal.KeyTab, 0, 0, 0, "", shift), folded(terminal.KeyBacktab, 0, shift)}, nil},
		"page_up": {[]terminal.Event{event(terminal.KeyPageUp, 0, 0, 0, "", locks), event(terminal.KeyKPPageUp, 0, 0, 0, "", 0)},
			[]terminal.Event{event(terminal.KeyPageUp, 0, 0, 0, "", shift), event(terminal.KeyKP9, 0, 0, 0, "9", terminal.ModNumLock)}},
		"kp_enter": {[]terminal.Event{event(terminal.KeyKPEnter, 0, 0, 0, "", 0)}, []terminal.Event{event(terminal.KeyEnter, 0, 0, 0, "", 0)}},
		"n":        {[]terminal.Event{event(char, 'n', 0, 0, "N", terminal.ModCapsLock)}, []terminal.Event{event(char, 'n', 'N', 0, "n", shift|terminal.ModCapsLock)}},
		"A":        {[]terminal.Event{event(char, 'a', 'A', 0, "A", shift), folded(char, 'A', 0)}, []terminal.Event{event(char, 'a', 0, 0, "a", 0)}},
		"Ꭰ":        {[]terminal.Event{event(char, 'Ꭰ', 0, 0, "Ꭰ", 0)}, []terminal.Event{event(char, 'ꭰ', 0, 0, "ꭰ", 0)}}, // a capital typed with no Shift
		"&": {[]terminal.Event{event(char, '7', '&', 0, "&", shift), event(char, '&', 0, '1', "&", 0), folded(char, '&', 0)}, // US's, then French
			[]terminal.Event{event(char, '7', 0, 0, "7", 0), event(char, '7', '&', 0, "", ctrl|shift)}},
		"]": {[]terminal.Event{event(char, '9', 0, 0, "]", 0), event(char, 'ъ', 0, ']', "ъ", 0)}, nil}, // German's AltGr+9, then Russian
	} {
		c, err := ParseChord(spelled)
		if back, again := ParseChord(c.String()); err != nil || again != nil || back != c {
			t.Errorf("%s: %+v, %v; spelled %q reads back as %+v, %v", spelled, c, err, c.String(), back, again)
		}
		for _, ev := range evs.pressed {
			released := ev
			if released.Action = terminal.KeyRelease; !c.Is(ev) || c.Is(released) {
				t.Errorf("%s is not pressed by %+v, or is by its release", spelled, ev)
			}
		}
		for _, ev := range evs.not {
			if c.Is(ev) {
				t.Errorf("%s is pressed by %+v", spelled, ev)
			}
		}
	}
}

// sent is a terminal that sends its keys as the bytes a test gives it, and has no key protocol
type sent struct {
	keys chan []byte
	wake chan struct{}
}

func (s *sent) Init() error                     { return nil }
func (s *sent) Fini()                           {}
func (s *sent) Size() (int, int)                { return 80, 24 }
func (s *sent) Write([]byte) error              { return nil }
func (s *sent) SetResizeHandler(func(int, int)) {}
func (s *sent) Wake()                           { s.wake <- struct{}{} }

func (s *sent) Read(time.Duration) ([]byte, error) {
	select {
	case p := <-s.keys:
		return p, nil
	case <-s.wake:
		return nil, nil
	}
}

// Each key of a US keyboard, whatever is held with it, arrives from a terminal that sends bytes as
// a chord it presses in full, or as another, by terminal's own encoder and parser as InBytes has
// it: as xterm 390, tmux 3.4 in it, kitty 0.32 and Alacritty 0.13 sent 568 of them in the forms
// they are read in here. An Escape alone is left out, which is one by the time that passes behind it.
func TestAChordArrivesInBytesAsItIsSaidTo(t *testing.T) {
	keys := []terminal.Event{event(char, ' ', 0, 0, "", 0)}
	for r := 'a'; r <= 'z'; r++ {
		keys = append(keys, event(char, r, unicode.ToUpper(r), 0, "", 0))
	}
	for i := 0; i < len(shifts); i += 2 {
		keys = append(keys, event(char, rune(shifts[i]), rune(shifts[i+1]), 0, "", 0))
	}
	for k := terminal.KeyEscape; k <= terminal.KeyISOLevel5Shift; k++ {
		if !terminal.LoneKey(k) && k != terminal.KeyBacktab && (k <= terminal.KeyF12 || k > terminal.KeyCtrlUnderscore) {
			keys = append(keys, event(k, 0, 0, 0, "", 0))
		}
	}
	end := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyF12}
	for form := range keyForms {
		s := &sent{make(chan []byte), make(chan struct{}, 8)}
		term := terminal.NewWithBackend(s, terminal.ColorModeTrueColor)
		if err := term.Init(); err != nil {
			t.Fatal(err)
		}
		defer term.Fini()
		if KeyForm(form) == KeysFull {
			term.SetKeyReport(terminal.KeyReportFull, terminal.KeySourceProtocol)
			if ev := term.PollEvent(); ev.Type != terminal.EventKeyReport || ev.Source != 0 {
				t.Fatalf("asked for keys in full, a terminal of bytes answers %+v", ev)
			}
		}
		arrive := 0
		for _, ev := range keys {
			for held := range terminal.ModSuper << 1 {
				if ev.Modifiers = held; ev.Key == terminal.KeyEscape && held&alt == 0 || ev.Key == terminal.KeyF12 && held&^terminal.ModSuper == 0 {
					continue
				}
				full := ev
				if held&shift == 0 {
					full.Shifted = 0
				}
				s.keys <- terminal.AppendKey(terminal.AppendKey(terminal.AppendKey(nil, full, terminal.KeyModes{}), event(char, 'z', 0, 0, "z", 0), terminal.KeyModes{}), end, terminal.KeyModes{})
				var came []Chord // but the z, which is lost with a sequence
				for got := term.PollEvent(); got.Key != terminal.KeyF12 || got.Modifiers != 0; got = term.PollEvent() {
					p := presses(got)
					came = append(came, p[:]...)
				}
				for _, c := range presses(full) {
					as, itself := c.InBytes(KeyForm(form)), slices.Contains(came, c)
					other, isNamed := strings.CutPrefix(as, "comes as ")
					named, err := ParseChord(other)
					if c == (Chord{}) || c == (Chord{char, 'z', 0}) {
						continue
					}
					if (as == "") != itself || isNamed && err == nil && !slices.Contains(came, named) {
						t.Errorf("%s in the %s form is said to be %q, and came as %v", c, keyForms[form], as, came)
					}
					if itself {
						arrive++
					}
				}
			}
		}
		if arrive < 250 {
			t.Errorf("in the %s form %d chords arrive", keyForms[form], arrive)
		}
	}
	for spelled, want := range map[string]string{"alt_left": "", "alt_x": "", "alt_1": "", "alt_!": "", "ctrl_alt_x": "", "alt_shift_n": "", "alt_shift_1": "comes as what Shift types, as alt_!,",
		"alt_shift_é": "", "alt_shift_و": "comes as what Shift types", "ctrl_tab": "comes as tab", "ctrl_shift_t": "comes as ctrl_t", "ctrl_alt_i": "comes as alt_tab", "ctrl_1": "comes as another key",
		"ctrl_-": "comes as another key", "ctrl_и": "comes as another key", "alt_[": "does not come", "alt_O": "does not come", "super_a": "does not come", "f13": "does not come"} {
		if c, err := ParseChord(spelled); err != nil || c.InBytes(KeysFull) != want {
			t.Errorf("%s is said to be %q, want %q", spelled, c.InBytes(KeysFull), want)
		}
	}
}

// The strip names the first command, or program, that the file binds to keys none of which arrives
// from a terminal of bytes, and none that it leaves with those it has by default, written or not
func TestACommandWhoseChordsDoNotArriveIsNamed(t *testing.T) {
	for text, want := range map[string]string{
		"": "",
		"[keys.tab]\nnew = \"ctrl_shift_t\"\n[keys.window]\nzoom_in = \"ctrl_+\"\n":                                                                            "", // as they have by default
		"[keys.tab]\nnext = [\"ctrl_tab\", \"ctrl_1\"]\n":                                                                                                      "keys.tab.next: ctrl_tab comes as tab in this terminal",
		"[keys.tab]\nnext = [\"ctrl_tab\", \"alt_right\"]\nnew = \"\"\n[keys.pane]\nclose = \"alt_!\"\n":                                                       "",
		"[keys.tab]\nprev = \"ctrl_shift_n\"\nnext = [\"ctrl_1\", \"ctrl_shift_n\"]\nprev = \"f1\"\n":                                                          "refused",
		"[keys.tab]\nprev = \"ctrl_shift_n\"\nnext = [\"ctrl_shift_x\", \"ctrl_1\"]\n":                                                                         "keys.tab.next: ctrl_shift_x comes as ctrl_x in this terminal",
		"[programs]\n\"a b\" = { run = [\"a\"] }\n[keys.program]\n\"a b\" = \"alt_shift_1\"\n":                                                                 "keys.program.\"a b\": alt_shift_1 comes as what Shift types, as alt_!, in this terminal",
		"[keys.tab]\nnew = \"prefix ctrl_shift_c\"\n[programs]\nlock = { run = [\"a\"] }\n[keys.program]\nlock = \"super_l\"\n[keys.clipboard]\ncopy = \"\"\n": "keys.program.lock: super_l does not come in this terminal",
	} {
		cfg, err := Load(settings(t, text))
		if (err != nil) != (want == "refused") || err == nil && cfg.Unsent != want {
			t.Errorf("%q: %v, and the strip is to say %q, want %q", text, err, cfg.Unsent, want)
		}
	}
}

// A link opens by its scheme's leave, in any case, and one that names none, as an
// option of the opener's would be, by no setting's
func TestALinkOpensByItsScheme(t *testing.T) {
	links := Links{Schemes: []string{"http", "https", "Gemini"}}
	for uri, want := range map[string]bool{"http://a": true, "HTTPS://a b": true, "gemini:": true, "http:-x": true, "": false, "http": false,
		"://a": false, "httpx://a": false, " http://a": false, "-http://a": false, "--http:a": false, "file:///http:": false, "http\u017f://a": false} {
		if got := links.Opens(uri); got != want {
			t.Errorf("%q opens: %v, want %v", uri, got, want)
		}
	}
}

// A key bound by its own name runs its command, not its twin's nor the one of
// the character it types
func TestAKeysOwnBindingComesBeforeItsTwins(t *testing.T) {
	cfg, err := Load(settings(t, "[keys.view]\npage_up = \"prefix page_up\"\nlive = \"prefix kp_page_up\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[terminal.Key]Command{terminal.KeyPageUp: CommandPageUp, terminal.KeyKPPageUp: CommandLive} {
		if got, ok := cfg.Keys[AfterPrefix].Command(event(k, 0, 0, 0, "", 0)); !ok || got != want {
			t.Errorf("%s runs %v, %v; want %v", terminal.KeyName(k), got, ok, want)
		}
	}
}

// typedKeys are the events of keys as the settings spell them, one behind another, as a terminal in full reports them
func typedKeys(t *testing.T, spelled string) (keys []Pressed) {
	t.Helper()
	parsed, err := parseKeys(spelled)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range parsed {
		ev := terminal.Event{Type: terminal.EventKey, Key: k.Key, Rune: k.Rune, Modifiers: k.Mods, Report: terminal.KeyReportFull}
		if k.Mods == shift {
			ev.Shifted = unicode.ToUpper(k.Rune)
			ev.Text = string(ev.Shifted)
		}
		keys = append(keys, Presses(ev))
	}
	return keys
}

// A key of a line's is looked for in the tables of where it is pressed, the line's own ahead of vi's, and one that
// leads to others waits for them
func TestALinesKeysAreLookedForWhereTheyArePressed(t *testing.T) {
	cfg, err := Load(settings(t, "[line]\nedit = \"vi\"\n[line.command]\nsearch = \"g s\"\n[vi.command]\nundo = \"d\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		at     edit.Place
		keys   string
		does   Press
		begins bool
	}{
		{edit.AtText, "enter", ofLine(LineEnter), false}, {edit.AtText, "up", ofLine(LineHistoryPrev), false}, {edit.AtText, "ctrl_w", ofVi(edit.EraseWord), false}, {edit.AtText, "k", Press{}, false},
		{edit.AtCommand, "k", ofLine(LineHistoryPrev), false}, {edit.AtCommand, "w", ofVi(edit.WordForth), false}, {edit.AtCommand, "W", ofVi(edit.BlankWordForth), false},
		{edit.AtMotion, "k", ofVi(edit.RowUp), false}, {edit.AtSelection, "k", ofVi(edit.RowUp), false}, {edit.AtSelection, "u", ofVi(edit.Lower), false},
		{edit.AtCommand, "g", Press{}, true}, {edit.AtCommand, "g s", ofLine(LineSearch), false}, {edit.AtCommand, "g g", ofVi(edit.Top), false}, {edit.AtCommand, "g x", Press{}, false},
		{edit.AtCommand, "/", Press{}, false}, {edit.AtCommand, "d", ofVi(edit.Undo), false}, {edit.AtCommand, "u", Press{}, false}, // the file gave its own to d
		{edit.AtCommand, "i", ofVi(edit.Insert), false}, {edit.AtMotion, "i", Press{}, true}, {edit.AtMotion, "i w", ofVi(edit.InnerWord), false}, {edit.AtSelection, "a )", ofVi(edit.AroundParens), false},
		{edit.AtCommand, "0", Press{Digit: 1}, false}, {edit.AtCommand, "9", Press{Digit: 10}, false}, {edit.AtMotion, "enter", ofLine(LineEnter), false}, {edit.AtCharacter, "enter", Press{}, false},
	} {
		if does, begins := cfg.Line.Keys.Asks(typedKeys(t, c.keys), c.at); does != c.does || begins != c.begins {
			t.Errorf("%s at %d asks %+v, %v; want %+v, %v", c.keys, c.at, does, begins, c.does, c.begins)
		}
	}
	if cfg := Default(); cfg.Line.Vi || !reflect.DeepEqual(cfg.Line.Keys, LineKeys{}) {
		t.Error("with nothing set a line is alterm's")
	}
}
