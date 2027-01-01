package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// features named as a test has them, 0 for none
func featured(names string) (f Features) {
	for _, name := range strings.Fields(names) {
		f |= 1 << slices.Index(features[:], name)
	}
	return f
}

// A command is there with what it needs: with a feature off none of what that has is, but what goes through those there are
// more than one of yet, and makes no more; and whatever is off, alterm is a terminal still, with a way to the keys
func TestACommandIsThereWithWhatItNeeds(t *testing.T) {
	cfg := Default()
	cfg.Programs = []Program{{Name: "lock", Tab: true}, {Name: "shot"}}
	for at := range cfg.Keys {
		cfg.Keys[at] = append(cfg.Keys[at], nil, nil)
	}
	for _, c := range []struct {
		off, left, gone, there string
	}{
		{"", "", "", "tab.new group.new pane.split_right send.next pin.pane_1 alterm.list alterm.detach program.lock"},
		{"groups", "", "group.new group.next group.close tab.move_group send.group", "tab.new tab.next send.new pane.split_right pin.toggle alterm.list alterm.detach"},
		{"tabs", "", "tab.new tab.next tab.close tab.move_next show.tab_1 send.tab_1 send.new tab.move_group program.lock", "group.new group.next pane.split_down pane.fill send.group alterm.list pin.pane_3 program.shot"},
		{"tabs", "tabs", "tab.new send.new program.lock", "tab.next tab.close show.tab_1 send.tab_1 tab.move_group"},
		{"panes", "", "pane.split_right pane.focus_left pane.fill pane.sync layout.tiled layout.swap_up send.next send.new send.group", "pane.close pane.menu pane.respawn pane.interrupt tab.new tab.move_group pin.toggle"},
		{"panes", "panes", "pane.split_right pane.split_down send.next send.tab_2", "pane.focus_left pane.fill pane.sync layout.tiled send.new send.group"},
		{"groups tabs panes", "", "alterm.list pin.toggle pin.pane_1 tab.next group.next pane.fill send.new", "alterm.detach pane.close pane.menu"},
		{"groups tabs panes", "panes", "tab.next group.next send.new", "alterm.list pin.toggle pane.fill"},
		{"sessions", "", "alterm.detach", "tab.new alterm.list"},
		{"strip", "", "", "tab.new alterm.detach alterm.list"},
	} {
		cfg.Off = featured(c.off) | FeaturePassthrough // as it is by default
		for i, names := range [...]string{c.there, c.gone} {
			for _, name := range strings.Fields(names) {
				if is, ok := cfg.command(name); !ok || (cfg.Lacks(is, featured(c.left)) != 0) != (i == 1) {
					t.Errorf("with %q off, and %q left, %s lacks %q", c.off, c.left, name, cfg.Lacks(is, featured(c.left)))
				}
			}
		}
	}

	is := func(name string) []Chord { c, _ := cfg.command(name); return cfg.Keys[Alone][c] }
	if by := is("alterm.keys"); len(by) != 1 || by[0].String() != "f1" { // and by no key that programs have for more
		t.Errorf("the keys are opened by %v", by)
	}
	for off := range Features(1 << len(features)) {
		for left := range Features(1 << len(features)) {
			for _, chorded := range []bool{true, false} {
				if cfg.Off = off; left&^(off&(FeatureTabs|FeaturePanes)) != 0 {
					continue
				}
				keys, prefix := cfg.Counted(left, chorded)
				for c := range Commands + 2 {
					lacks, in := cfg.Lacks(c, left), cfg.names(c)[0].in
					if lacks&^off != 0 || lacks != 0 && (in == inView || in == inClipboard || in == inWindow || in == inShell || c == CommandKeys || c == CommandReload || !c.everywhere()) {
						t.Fatalf("with %q off, and %q left, %s lacks %q", off, left, cfg.name(c), lacks)
					}
					for at := range keys {
						gone := lacks != 0 || Place(at) == Alone && off&FeaturePassthrough == 0
						if want := cfg.Keys[at][c]; !gone && !slices.Equal(keys[at][c], want) || gone && len(keys[at][c]) > 0 {
							t.Fatalf("with %q off, and %q left, %s has %v at %d, of %v", off, left, cfg.name(c), keys[at][c], at, want)
						}
					}
				}
				if plain := prefix == (Chord{}); plain != cfg.Plain(left, chorded) || plain != (off&parted == parted && off&FeaturePassthrough != 0 && left == 0 && chorded) {
					t.Fatalf("with %q off, and %q left, the prefix is %s", off, left, prefix)
				}
				for _, tb := range cfg.Tables(chorded, left) {
					for _, r := range tb.Rows {
						if c, ok := cfg.command(r.Name); ok && cfg.Lacks(c, left) != 0 || prefix == (Chord{}) && slices.ContainsFunc(r.Keys, func(k Stroke) bool { return k.Led }) ||
							off&FeaturePassthrough == 0 && slices.ContainsFunc(r.Keys, func(k Stroke) bool { return k.At == Alone }) && r.Name != PrefixName {
							t.Fatalf("with %q off, and %q left, %s is shown with %v", off, left, r.Name, r.Keys)
						}
						if r.Switch != 0 && (r.Does != None || r.On != (off&r.Switch == 0) || !strings.HasSuffix(r.Set, map[bool]string{true: " = true", false: " = false"}[r.On])) {
							t.Fatalf("with %q off %s is shown as %+v", off, r.Name, r)
						}
					}
				}
			}
		}
	}

	// the prefix is no program's while it alone leads to the keys, whoever took the others away
	cfg.Off = parted | FeaturePassthrough
	for _, keys := range []string{"", "alt_shift_enter", "ctrl_1"} { // which not every terminal sends
		k, _ := ParseChord(keys)
		if cfg.Keys[Alone][CommandKeys] = []Chord{k}; cfg.Plain(0, true) {
			t.Errorf("with the keys opened by %q alone the prefix is the program's", keys)
		}
	}
	// nor do the keys pressed alone pass through all of them where none behind the prefix opens the keys
	cfg.Off = parted
	f1, _ := ParseChord("f1")
	question, _ := ParseChord("?")
	for _, of := range []struct {
		prefix, keys string
		behind       []Chord
		stays        bool
	}{{"`", "f1", []Chord{question}, false}, {"`", "f1", nil, true}, {"ctrl_enter", "f1", []Chord{question}, true}, {"", "f1", []Chord{f1}, true}} {
		cfg.Prefix, _ = ParseChord(of.prefix)
		cfg.Keys[Alone][CommandKeys], cfg.Keys[AfterPrefix][CommandKeys] = []Chord{f1}, of.behind
		keys, prefix := cfg.Counted(0, true)
		for c := range Commands {
			if n := len(keys[Alone][c]); n > 0 != (c == CommandKeys && of.stays) || of.prefix == "" && c != CommandKeys && len(keys[AfterPrefix][c]) > 0 {
				t.Errorf("with passthrough on, and %q ahead of %v, %s has %v", of.prefix, of.behind, cfg.name(c), keys[Alone][c])
			}
		}
		if prefix != cfg.Prefix {
			t.Errorf("with passthrough on the prefix is %s", prefix)
		}
	}
	if _, ok := cfg.command("features.tabs"); ok {
		t.Error("a script, or a key, may turn a feature off")
	}
}

// A feature is turned off by its line in the settings file, whatever else that has, and on again; and where that would not
// have it so, or would change more, nothing is written
func TestAFeatureIsSwitchedInTheFile(t *testing.T) {
	files := map[string]string{"nothing": "", "a line of its own": "features.tabs = true # mine\n", "a table with less": "[features]\npanes = true\n\n[panes]\nstep = 3\n"}
	for _, name := range []string{"alterm.toml", "alterm.toml.default", "alterm.toml.tmux"} {
		text, err := os.ReadFile("../" + name)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = string(text)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	os.MkdirAll(filepath.Dir(Path()), 0o700)
	for name, was := range files {
		for i, f := range features {
			os.WriteFile(Path(), []byte(was), 0o600)
			cfg, err := Load("")
			if err != nil {
				t.Fatal(err)
			}
			on := cfg.Off&(1<<i) != 0 // to what it is not
			if on != (f == "passthrough") {
				t.Errorf("%s: by default %s is on: %v", name, f, !on)
			}
			r, err := cfg.Switch(1<<i, on)
			now, wrong := Load("")
			if err != nil || wrong != nil || now.Off != cfg.Off^1<<i {
				t.Errorf("%s: %s is turned to %v with %v, %v, and off are %q", name, f, on, err, wrong, now.Off)
				continue
			}
			text, _ := os.ReadFile(Path())
			if had, has := strings.Split(was, "\n"), strings.Split(string(text), "\n"); strings.HasPrefix(name, "alterm.") {
				for j := range has {
					if had[j] != has[j] && (!strings.HasPrefix(has[j], fmt.Sprintf("%s = %t", f, on)) || strings.Index(had[j], "#") != strings.Index(has[j], "#") || len(had) != len(has)) {
						t.Errorf("%s: %s %v, the line %q is %q", name, f, on, had[j], has[j])
					}
				}
			}
			if _, err = now.Switch(1<<i, !on); err != nil {
				t.Error(err)
			}
			if back, _ := os.ReadFile(Path()); strings.HasPrefix(name, "alterm.") && string(back) != was {
				t.Errorf("%s: %s turned and back, the file is another", name, f)
			}
			os.WriteFile(Path(), text, 0o600)
			if err = r.Undo(); err != nil {
				t.Error(err)
			}
			if back, _ := os.ReadFile(Path()); string(back) != was {
				t.Errorf("%s: %s undone, the file is\n%s", name, f, back)
			}
		}
	}

	refused := func(what, text, why string) {
		t.Helper()
		os.WriteFile(Path(), []byte(text), 0o600)
		cfg := Default()
		if _, err := cfg.Switch(FeatureTabs, false); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%s: turned off with %v", what, err)
		}
		if is, _ := os.ReadFile(Path()); string(is) != text {
			t.Errorf("%s: the file is changed to\n%s", what, is)
		}
	}
	refused("a file that is refused", "features.tabs = 3\n", "has a mistake")
	needsLua(t)
	script := filepath.Join(filepath.Dir(Path()), "alterm.lua")
	os.WriteFile(script, []byte("features.tabs = true\n"), 0o600)
	refused("a script that sets it", "features.tabs = true\n", "alterm.lua sets it")
	os.WriteFile(script, []byte("features.sessions = false\n"), 0o600)
	if cfg, _ := Load(""); true {
		if _, err := cfg.Scripted(); err == nil || !strings.Contains(err.Error(), "features.sessions: it is the server's") {
			t.Errorf("a script turns sessions off, which the server does not hear of: %v", err)
		}
	}
}

// A user's first start is the one with no settings of theirs, once, and none where that cannot be noted
func TestAStartIsTheFirstOnce(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	first := func() bool {
		t.Helper()
		cfg, err := Load("")
		if err != nil {
			t.Fatal(err)
		}
		return cfg.First()
	}
	os.MkdirAll(filepath.Dir(Path()), 0o700)
	os.WriteFile(Path(), nil, 0o600)
	if first() {
		t.Error("a user with settings starts for the first time")
	}
	os.Remove(Path())
	os.WriteFile(fileName, nil, 0o600) // which is no settings of theirs
	if !first() {
		t.Error("no start is the first")
	}
	if os.Remove(fileName); first() {
		t.Error("another is the first as well")
	}
	state := filepath.Join(t.TempDir(), "file")
	os.WriteFile(state, nil, 0o600)
	if t.Setenv("XDG_STATE_HOME", state); first() {
		t.Error("one that cannot be noted is the first")
	}
}
