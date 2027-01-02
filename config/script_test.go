package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/lua"
	"github.com/lixenwraith/toml"
)

// How long a script may take is lua's to test: here it is one more that a machine does, with much else
func init() { lua.Own.Time, lua.Own.Work = time.Minute, time.Minute }

// needsLua skips a test where the machine has no Lua
func needsLua(t testing.TB) {
	if _, err := lua.Find(); err != nil {
		t.Skip(err)
	}
}

// inLua is a value of TOML's as a script spells it
func inLua(v any) string {
	switch v := v.(type) {
	case []any:
		all := []string{}
		for _, v := range v {
			all = append(all, inLua(v))
		}
		return "{ " + strings.Join(all, ", ") + " }"
	case map[string]any:
		all := []string{}
		for name, v := range v {
			all = append(all, name+" = "+inLua(v))
		}
		return "{ " + strings.Join(all, ", ") + " }"
	case string:
		return fmt.Sprintf("%q", v)
	}
	return fmt.Sprint(v)
}

// is is cfg less what tells that a script gave it
func is(cfg Config) Config {
	cfg.Script.Close()
	cfg.Script = nil
	return cfg
}

// A script that sets a key gives what TOML with that key gives, or is refused as that is and by its line, whichever
// key it is and whatever its value; but the server's keys, which it may not set
func TestAScriptsKeyIsTOMLs(t *testing.T) {
	needsLua(t)
	type one struct {
		key toml.Key
		v   any
	}
	var all []one
	var walk func(key toml.Key, v any)
	walk = func(key toml.Key, v any) {
		if in, ok := v.(map[string]any); ok && len(in) > 0 {
			for name, v := range in {
				walk(append(slices.Clip(key), name), v)
			}
			if len(key) > 1 {
				all = append(all, one{key, in})
			}
			return
		}
		others := []any{v, map[string]any{"no": 1}, []any{"x", int64(3)}}
		switch v := v.(type) {
		case bool:
			others = append(others, !v)
		case int64:
			others = append(others, v+1, v-1, int64(-5), "5")
		case string:
			others = append(others, "", "#102030", "block", "f9", "bold", "no such", int64(7), []any{"f8", "f9"}, []any{})
		case []any:
			others = append(others, []any{}, "f7")
		}
		for _, v := range others {
			all = append(all, one{key, v})
		}
	}
	tree, err := toml.NewParser([]byte(own)).Parse()
	if err != nil {
		t.Fatal(err)
	}
	walk(nil, tree)
	for _, of := range []string{"[{ text = \"{host}\", when = \"prefix\" }, { time = \"%H\", utc = true }]", "[{ run = [\"a\"], every = 5 }, { began = \"%H\", style = \"bold\" }]", "[{}]", "[{ text = \"a\", time = \"%H\" }]", "[{ txt = \"a\" }]"} {
		in, err := toml.NewParser([]byte("a = " + of)).Parse()
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, one{toml.Key{"strip", "right"}, in["a"]})
	}
	for _, v := range []any{map[string]any{"run": []any{"a"}}, map[string]any{"run": []any{"a"}, "place": "background"}, map[string]any{"run": []any{}}, map[string]any{"run": []any{"a"}, "place": "x"}} {
		all = append(all, one{toml.Key{"programs", "mine"}, v}, one{toml.Key{"programs", "new"}, v})
	}
	t.Parallel()
	taken := make(chan bool, len(all))
	t.Run("each", func(t *testing.T) {
		for part := range 4 {
			t.Run("", func(t *testing.T) {
				t.Parallel()
				for i := part; i < len(all); i += 4 {
					o := all[i]
					doc := o.v
					for _, name := range slices.Backward(o.key) {
						doc = map[string]any{name: doc}
					}
					data, err := toml.Marshal(doc)
					if err != nil {
						t.Fatal(err)
					}
					want, werr := read(data, false)
					got, gerr := scripted(nil, "\n"+o.key.String()+" = "+inLua(o.v), "a.lua", false)
					switch why := (*ScriptError)(nil); {
					case serversIn(o.key, o.v) != "":
						if gerr == nil || !strings.HasSuffix(gerr.Error(), "it is the server's, which reads the settings file alone") {
							t.Errorf("%s = %v is taken: %v", o.key, o.v, gerr)
						}
					case werr != nil:
						if !errors.As(gerr, &why) || why.Line != 2 {
							t.Errorf("%s = %v: %v of TOML's, %v of a script's", o.key, o.v, werr, gerr)
						}
					case gerr != nil:
						t.Errorf("%s = %v: %v of a script's alone", o.key, o.v, gerr)
					default:
						if got = is(got); !reflect.DeepEqual(got, want) {
							t.Errorf("%s = %v differs:\n%+v\n%+v", o.key, o.v, got, want)
						}
						taken <- true
					}
				}
			})
		}
	})
	if n := len(taken); n < 700 || len(all)-n < 700 {
		t.Errorf("%d of %d are taken: too few of either to tell", n, len(all))
	}
}

// A script wins over the file: a key it gives is taken from what has it there, as the file's is from a default, and
// what it leaves is as the file has it. It reads what stands without it.
func TestAScriptWinsOverTheFile(t *testing.T) {
	needsLua(t)
	cfg, err := scripted([]byte("window.text_size = 20\nkeys.prefix = \"f1\"\n[keys.tab]\nnew = \"prefix x\"\nnext = [\"prefix n\", \"prefix f2\"]\n[keys.pane]\nclose = \"prefix k\"\n[cursor]\nbar = { color = \"#102030\", as = \"block\" }\n[programs]\na = { run = [\"b\"], place = \"background\" }\n[line]\nedit = \"vi\"\n[vi.command]\nundo = \"U\"\n"),
		"window.text_size = window.text_size + 4 keys.pane.close = 'prefix x' keys.prefix = 'f2' cursor.bar.color = '#405060' programs.a.run = { 'c' } keys.program.a = 'prefix z' vi.command.redo = 'U'", "a.lua", false)
	if err != nil {
		t.Fatal(err)
	}
	want, err := read([]byte("window.text_size = 24\nkeys.prefix = \"f2\"\n[keys.tab]\nnew = \"\"\nnext = \"prefix n\"\n[keys.pane]\nclose = \"prefix x\"\n[keys.program]\na = \"prefix z\"\n[cursor]\nbar = { color = \"#405060\", as = \"block\" }\n[programs]\na = { run = [\"c\"], place = \"background\" }\n[line]\nedit = \"vi\"\n[vi.command]\nundo = \"\"\nredo = \"U\"\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	if got := is(cfg); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// facts are a pane's, for a function
var facts = map[string]any{"program": "nvim", "dir": "/home/user/src/alterm", "host": "db1", "status": 1, "cols": 200, "still": 250, "title": "a{b\x1b[2J"}

// A function stands in a setting's place where that takes one, and else is refused by its key. What it gives is a
// color, a style, a text less what no cell holds, or the commands it runs, or is refused by its key and its line.
func TestAFunctionStandsInASettingsPlace(t *testing.T) {
	needsLua(t)
	cfg, err := scripted([]byte("panes.ground = \"#010203\"\ncursor.bar = { color = \"#040506\" }\n"), `
panes.ground = function(p) return p.host == "db1" and "#2a1414" or nil end
panes.ground_unfocused = function() return "red" end
cursor.color = function(p) return "", 16 end
cursor.block = { color = function() return "#ffffff", 1 end }
strip.right = { { text = "a" }, { text = function(p) return p.title end, style = function(p) return "bold" end, when = "failed" } }
programs.work = { run = function(p) alterm.run("pane.split_right") alterm.run("program.lock") alterm.run("clipboard.paste") end }
programs.lock = { run = { "a" } }
keys.program.work = "prefix W"
on.ended = function() alterm.run("tab.next") alterm.run("pane.close") end
on.focus = function() alterm.run("program.work") end
on.back = function() alterm.run("no such") end`, "a.lua", false)
	if err != nil {
		t.Fatal(err)
	}
	defer cfg.Script.Close()
	if cfg.Panes.Ground.Hex() != "#010203" || cfg.Cursor.Bar.By != nil || cfg.Cursor.Underline.By != cfg.Cursor.ColorBy || cfg.Cursor.Block.By == cfg.Cursor.ColorBy {
		t.Errorf("what stands without them is %+v, %+v", cfg.Panes, cfg.Cursor)
	}
	piece, work := &cfg.Strip.Right[1], &cfg.Programs[1]
	if piece.When != WhenFailed || work.Name != "work" || cfg.Programs[0].By != nil || cfg.Strip.Right[0].TextBy != nil {
		t.Fatalf("they stand in %+v, %+v", cfg.Strip.Right, cfg.Programs)
	}
	for _, c := range []struct {
		of   string
		f    func() (any, error)
		gave string
	}{
		{"ground", func() (any, error) {
			c, set, next, err := cfg.Panes.GroundBy.Color(facts)
			return []any{c.Hex(), set, next}, err
		}, "[#2a1414 true 0s]"},
		{"no ground", func() (any, error) { _, set, _, err := cfg.Panes.GroundBy.Color(nil); return set, err }, "false"},
		{"others'", func() (any, error) { _, _, _, err := cfg.Panes.UnfocusedBy.Color(facts); return nil, err }, `a.lua: panes.ground_unfocused: it gives no color as "#rrggbb" is`},
		{"cursor", func() (any, error) {
			c, set, next, err := cfg.Cursor.ColorBy.Color(facts)
			return []any{c.Set, set, next}, err
		}, "[false true 16ms]"},
		{"block", func() (any, error) { _, _, _, err := cfg.Cursor.Block.By.Color(facts); return nil, err }, "a.lua: cursor.block.color: its second value is no number of milliseconds from 16 to 86400000"},
		{"text", func() (any, error) { s, _, err := piece.TextBy.Text(facts); return s, err }, "a{b[2J"},
		{"style", func() (any, error) {
			s, _, err := piece.StyleBy.Style(facts)
			return s == Style{Attrs: Plain.Attrs | 1<<0} || s != Plain, err
		}, "true"},
		{"key", func() (any, error) { c, err := work.By.Runs(facts, false); return c, err }, fmt.Sprint([]Command{CommandSplitRight, Commands, CommandPaste})},
		{"ended", func() (any, error) { c, err := cfg.On.Ended.By.Runs(facts, true); return c, err }, "a.lua, line 10: on.ended: pane.close is run by a key alone"},
		{"itself", func() (any, error) { c, err := cfg.On.Focus.By.Runs(facts, true); return c, err }, "a.lua, line 11: on.focus: program.work is a function itself"},
		{"unknown", func() (any, error) { c, err := cfg.On.Back.By.Runs(facts, true); return c, err }, `a.lua, line 12: on.back: there is no command "no such"; commands are named as tab.next, programs as program.lock`},
	} {
		if gave, err := c.f(); err != nil && err.Error() != c.gave || err == nil && fmt.Sprintf("%v", gave) != c.gave && !strings.Contains(c.gave, fmt.Sprintf("%d", gave)) {
			t.Errorf("%s gives %v, %v, not %s", c.of, gave, err, c.gave)
		}
	}
	named, err := scripted(nil, "programs.work = { run = function() alterm.run('clipboard.paste') end } on.ended = 'program.work'", "a.lua", false)
	if err != nil {
		t.Fatal(err)
	}
	defer named.Script.Close()
	if _, err := named.On.Ended.By.Runs(facts, true); err == nil || err.Error() != "a.lua, line 1: programs.work.run: clipboard.paste is run by a key alone" {
		t.Errorf("a program that happens runs what its key does: %v", err)
	}
	for src, want := range map[string]string{
		"\nwindow.text_size = function() end":              "a.lua, line 2: window.text_size: it takes no function",
		"strip.right = { { run = function() end } }":       "a.lua, line 1: strip.right[0].run: it takes no function",
		"strip.left = { { text = 'a', when = print } }":    "a.lua, line 1: print is not there for a script",
		"programs.a = { run = { function() end } }":        "a.lua, line 1: programs.a.run[0]: it takes no function",
		"\n\nstrip.left = { { text = 'a', style = 'x' } }": "a.lua, line 3: strip.left[0].style: \"x\" is no style as \"bold #rrggbb on #rrggbb\" is, or a part of that",
		"\nkeys.prefix = ''\nkeys.tab.new = 'prefix c'":    "a.lua, line 3: keys.tab.new: c is typed into programs, and there is no prefix to lead it",
		"session.history = 5":                              "a.lua, line 1: session.history: it is the server's, which reads the settings file alone",
		"\nsession = { shell = 'sh' }":                     "a.lua, line 2: session.shell: it is the server's, which reads the settings file alone",
		"cursor.colour = 1":                                "a.lua, line 1: unknown key \"cursor.colour\"",
		"alterm.run('tab.next')":                           "a.lua, line 1: alterm.run is for the function of a key or of what happens",
		"line.insert['end'] = 'a'":                         "a.lua, line 1: unknown key \"line.insert.end\": alterm settings writes it as line.insert.eof",
	} {
		if _, err := scripted(nil, src, "a.lua", false); err == nil || err.Error() != want {
			t.Errorf("%q: %v, not %s", src, err, want)
		}
	}
}

// The script is the file beside the settings', of its name with .lua at its end, whether that is there or not; and where
// there is no Lua that is said
func TestTheScriptIsBesideTheSettings(t *testing.T) {
	needsLua(t)
	dir := t.TempDir()
	put := func(name, text string) string {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, dir)
	}
	size := func(path string) (int, error) {
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		if cfg, err = cfg.Scripted(); err == nil {
			defer cfg.Script.Close()
		}
		return cfg.TextSize, err
	}
	other := put("other.toml", "window.text_size = 30\n")
	if n, err := size(other); n != 30 || err != nil {
		t.Error(n, err)
	}
	put("other.lua", "window.text_size = window.text_size + 1")
	if n, err := size(other); n != 31 || err != nil {
		t.Error(n, err)
	}
	beside := strings.TrimSuffix(Path(), ".toml") + ".lua"
	if rel, err := filepath.Rel(dir, beside); err != nil {
		t.Fatal(err)
	} else {
		put(rel, "window.text_size = 40")
	}
	if n, err := size(""); n != 40 || err != nil {
		t.Error(n, err)
	}
	t.Setenv("PATH", dir)
	if _, err := size(""); err == nil || err.Error() != "alterm.lua is not used: Lua 5.4 or later is not installed" {
		t.Error(err)
	}
}

// doc/settings.md's scripts are taken, and each function in them gives something
func TestTheDocumentsScriptsAreTaken(t *testing.T) {
	needsLua(t)
	text, err := os.ReadFile("../doc/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(text), "```lua\n")[1:]
	if len(parts) < 6 {
		t.Fatalf("it has %d", len(parts))
	}
	for _, part := range parts {
		src, _, _ := strings.Cut(part, "```")
		cfg, err := scripted(nil, src, "alterm.lua", false)
		if err != nil {
			t.Errorf("%v:\n%s", err, src)
			continue
		}
		at := maps.Clone(facts)
		by := []*Func{cfg.Panes.GroundBy, cfg.Panes.UnfocusedBy, cfg.Cursor.ColorBy, cfg.On.Back.By}
		for _, p := range slices.Concat(cfg.Strip.Left, cfg.Strip.Right) {
			by = append(by, p.TextBy, p.StyleBy)
		}
		for _, p := range cfg.Programs {
			by = append(by, p.By)
		}
		for _, f := range by {
			if f == nil {
				continue
			}
			is, _, err := f.gives(at)
			if runs, _ := f.Runs(at, false); err != nil && len(runs) == 0 || is == nil && len(runs) == 0 {
				t.Errorf("%s gives %v, %v:\n%s", f.key, is, err, src)
			}
		}
		cfg.Script.Close()
	}
}

// theDefaultsInLua is alterm.toml.default as a script: each key by its whole name, for its line to stand alone, with the
// comments of that; and the server's, which no script sets, as comments
func theDefaultsInLua() string {
	const wide = 120
	var b strings.Builder
	b.WriteString(`-- alterm's settings in Lua, each at its default: alterm.toml.default as a script. A script is ~/.config/alterm/alterm.lua,
-- which needs no more than the lines you change, and wins over the alterm.toml beside it where both have a setting.
-- The server's settings are comments here, as it reads alterm.toml alone. doc/settings.md has what a script can do beyond.
--
`)
	// apart is a line's TOML in Lua, and the comment behind it
	apart := func(line string) (code, says string) {
		quoted := false
		is := []byte(line)
		for i, c := range is {
			switch {
			case c == '"' && !(i > 0 && is[i-1] == '\\' && !(i > 1 && is[i-2] == '\\')):
				quoted = !quoted
			case quoted:
			case c == '[':
				is[i] = '{'
			case c == ']':
				is[i] = '}'
			case c == '#':
				return string(is[:i]), strings.TrimPrefix(line[i+1:], " ")
			}
		}
		return string(is), ""
	}
	_, text, _ := strings.Cut(own, "\n#\n") // the words of that file on itself
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	table := func(at int) string { // the one that line is of, or stands above
		for _, line := range lines[at:] {
			if name, _, ok := strings.Cut(line, "]"); ok && line[0] == '[' {
				return name[1:] + "."
			}
		}
		return ""
	}
	in, example := "", regexp.MustCompile(`^# (\w+ = [{\[].*)`)
	for i, line := range lines {
		name, says, _ := strings.Cut(line, "]")
		switch m := example.FindStringSubmatch(line); {
		case m != nil:
			code, _ := apart(m[1])
			line = "-- " + table(i) + code
		case line == "":
		case line[0] == '#':
			line = "--" + line[1:]
		case line[0] == '[':
			if in = name[1:] + "."; says == "" {
				continue
			}
			line = "-- " + name[1:] + ": " + strings.TrimPrefix(says, " # ")
		default:
			code, says := apart(line)
			if key, _, ok := strings.Cut(code, " = "); ok && line[0] != ' ' {
				if code = in + code; serversIn(toml.Key(strings.Split(in+key, ".")), nil) != "" {
					code = "-- " + code
				}
			}
			if line = strings.TrimRight(code, " "); says != "" && len(code)+3+len(says) > wide {
				line = "-- " + says + "\n" + line
			} else if says != "" {
				line = code + "-- " + says
			}
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// alterm.lua.default is the defaults as a script, as alterm.toml.default has them by now: run beside no file, or beside that,
// it gives the settings that there are with neither
func TestTheDefaultsInLuaAreTheDefaults(t *testing.T) {
	const name = "../alterm.lua.default"
	want := theDefaultsInLua()
	if *update {
		if err := os.WriteFile(name, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if is, err := os.ReadFile(name); err != nil || string(is) != want {
		t.Errorf("%s is not alterm.toml.default in Lua, %v: go test ./config -update writes it", name, err)
	}
	needsLua(t)
	for what, file := range map[string]string{"no file": "", "alterm.toml.default": own} {
		cfg, err := scripted([]byte(file), want, "alterm.lua.default", false)
		if err != nil {
			t.Fatalf("beside %s it is refused: %v", what, err)
		}
		n := len(cfg.Script.ran.Values())
		if cfg = is(cfg); !reflect.DeepEqual(cfg, Default()) {
			t.Errorf("beside %s it gives other settings than no file does", what)
		}
		tree, _ := toml.NewParser([]byte(own)).Parse()
		keys := 0
		var count func(at toml.Key, tree map[string]any)
		count = func(at toml.Key, tree map[string]any) {
			for name, v := range tree {
				key := append(slices.Clone(at), name)
				if in, ok := v.(map[string]any); ok && len(in) > 0 {
					count(key, in)
				} else if serversIn(key, v) == "" && !ok {
					keys++
				}
			}
		}
		if count(nil, tree); n < keys {
			t.Errorf("beside %s it sets %d of %d keys", what, n, keys)
		}
	}
}
