package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lixenwraith/terminal"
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
	if cfg, err := Load(""); err != nil || cfg != Default() {
		t.Errorf("no settings file: %+v, %v; want the defaults", cfg, err)
	}
	empty := settings(t, "")
	some := settings(t, "history = 5\n\n[bindings]\nnext = \"alt_n\"\n")
	for _, c := range []struct {
		path string
		set  func(*Config)
	}{
		{empty, func(*Config) {}},
		{some, func(cfg *Config) {
			cfg.History, cfg.Bindings[CommandNext] = 5, Chord{Key: terminal.KeyRune, Rune: 'n', Mods: terminal.ModAlt}
		}},
	} {
		want := Default()
		want.File = c.path
		c.set(&want)
		if cfg, err := Load(c.path); err != nil || cfg != want {
			t.Errorf("%s: %+v, %v; want %+v", c.path, cfg, err, want)
		}
	}
}

// A key alterm has no setting for is refused by its name, under a table too
func TestAKeyWithNoSettingIsNamed(t *testing.T) {
	_, err := Load(settings(t, "histroy = 5\n\n[bindings]\nnew = \"c\"\nnwe = \"x\"\n\n[window]\ncols = 80\n"))
	for _, key := range []string{`"bindings.nwe"`, `"histroy"`, `"window"`} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("unknown key %s: refused with %v", key, err)
		}
	}
}

// A file -config names is read or refused, never passed over for the defaults
func TestANamedFileMustBeThere(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "none.toml")); err == nil {
		t.Error("a settings file named that is not there is read as the defaults")
	}
}

// A value alterm cannot use is refused, naming its key; with no prefix, chords
// are bound alone
func TestAValueAltermCannotUseIsRefusedByItsKey(t *testing.T) {
	for text, key := range map[string]string{
		`frontend = "tab"`:                    "frontend: ",
		`pointer = "window"`:                  "pointer: \"window\" is not terminal or alterm",
		`history = -1`:                        "history: ",
		`history = "many"`:                    "history: ",
		`prefix = "ctrl_shift_b"`:             "prefix: ",
		`prefix = "hyper_b"`:                  "prefix: ",
		"[bindings]\nkill = \"c\"":            "bindings.kill: c is new's key",
		"[bindings]\nnew = \"ctrl_b\"":        "bindings.new: ctrl_b is the prefix",
		`prefix = ""`:                         "bindings.new: c types",
		"[bindings]\nlist = 3":                "bindings.list: ",
		"prefix = ":                           "",
		"prefix = \"\"\n[bindings]\n" + alone: "-",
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

// alone binds every command to a chord, as a window may with no prefix
const alone = "new = \"alt_c\"\nnext = \"alt_n\"\nprev = \"alt_p\"\ndetach = \"alt_d\"\nkill = \"\"\nlist = \"f2\"\n" +
	"page_up = \"shift_page_up\"\npage_down = \"shift_page_down\"\nline_up = \"shift_up\"\nline_down = \"shift_down\"\n" +
	"top = \"shift_home\"\nlive = \"shift_end\"\ncopy = \"ctrl_insert\"\npaste = \"\"\npaste_primary = \"alt_insert\"\n"

// A chord is pressed by the event a terminal and a window report for its keys,
// and its spelling reads back as itself
func TestAChordIsTheKeyATerminalReports(t *testing.T) {
	key := func(k terminal.Key, m terminal.Modifier) terminal.Event {
		return terminal.Event{Type: terminal.EventKey, Key: k, Modifiers: m}
	}
	char := func(r rune, m terminal.Modifier) terminal.Event {
		return terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r, Modifiers: m}
	}
	for spelled, ev := range map[string]terminal.Event{
		"ctrl_b":     key(terminal.KeyCtrlB, 0),
		"ctrl_h":     key(terminal.KeyBackspace, 0),
		"ctrl_[":     key(terminal.KeyEscape, 0),
		"alt_ctrl_x": key(terminal.KeyCtrlX, terminal.ModAlt),
		"ctrl_alt_x": key(terminal.KeyCtrlX, terminal.ModAlt),
		"ctrl_space": key(terminal.KeyCtrlSpace, 0),
		"ctrl_up":    key(terminal.KeyUp, terminal.ModCtrl),
		"shift_f1":   key(terminal.KeyF1, terminal.ModShift),
		"backtab":    key(terminal.KeyBacktab, terminal.ModShift),
		"alt_x":      char('x', terminal.ModAlt),
		"A":          char('A', 0),
		"&":          char('&', 0),
	} {
		c, err := ParseChord(spelled)
		if err != nil || !c.Is(ev) {
			t.Errorf("%s: %+v, %v; not pressed by %+v", spelled, c, err, ev)
		}
		if back, err := ParseChord(c.String()); err != nil || back != c {
			t.Errorf("%s spelled %q reads back as %+v, %v", spelled, c.String(), back, err)
		}
		released := ev
		released.Action = terminal.KeyRelease
		if c.Is(released) || c.Is(char(ev.Rune+1, ev.Modifiers)) {
			t.Errorf("%s is pressed by its release or by another key", spelled)
		}
	}
}
