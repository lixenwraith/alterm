package config

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"go/format"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"github.com/lixenwraith/toml"
)

var update = flag.Bool("update", false, "write defaults.go anew, as alterm.toml has it by now")

// defaults.go is what alterm.toml reads as
func TestTheDefaultsAreTheSettingsFile(t *testing.T) {
	f, l := spelledOut(false)
	text := fmt.Sprintf("// Code generated from alterm.toml.default by TestTheDefaultsAreTheSettingsFile. DO NOT EDIT.\n\npackage config\n\n"+
		"func ownAs() (file, loose) {\nreturn %#v,\n%#v\n}\n", f, l)
	for _, short := range [][2]string{{"github.com/lixenwraith/alterm/config.", ""}, {"config.", ""}, {"interface {}", "any"}, {"}, \"", "},\n\""}, {", Keys:", ",\nKeys:"}, {", Strip:", ",\nStrip:"}} {
		text = strings.ReplaceAll(text, short[0], short[1])
	}
	want, err := format.Source([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile("defaults.go", want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if is, err := os.ReadFile("defaults.go"); err != nil || !bytes.Equal(is, want) {
		t.Errorf("defaults.go is not what alterm.toml.default reads as, %v: go test ./config -update writes it", err)
	}
}

// alterm.toml.default is the one source: it has every key alterm reads and no other, reads as the defaults
// with nothing for the strip to say. A comment stands by
// its key alone, above it or on its line, as an upgrade brings the two together.
func TestTheSettingsFileIsTheDefaults(t *testing.T) {
	for _, windows := range []bool{false, true} {
		f, _ := defaults(windows)
		want, faults := f.config([allTables]spelled{})
		if cfg, err := read([]byte(shipped(windows)), windows); err != nil || len(faults) > 0 || !reflect.DeepEqual(cfg, want) {
			t.Errorf("on Windows %v: it is refused with %v, or read otherwise than no file is", windows, err)
		}
		for i, keys := range f.keys() {
			if i >= len(tables) {
				of := lineTables[i-len(tables)]
				for _, a := range of.names {
					if _, there := (*keys)[a.name]; !there {
						t.Errorf("%v.%s is not there", tableOf(i), a.name)
					}
				}
				if len(*keys) != len(of.names) {
					t.Errorf("%v has %d keys, and alterm %d", tableOf(i), len(*keys), len(of.names))
				}
				continue
			}
			n := 0
			for _, names := range commands {
				for _, as := range names {
					if int(as.in) != i {
						continue
					}
					if _, there := (*keys)[as.name]; !there {
						t.Errorf("keys.%s is not there", as)
					}
					n++
				}
			}
			if len(*keys) != n {
				t.Errorf("%v has %d keys, and alterm %d", tableOf(i), len(*keys), n)
			}
		}
	}
	if shipped(true) == own || strings.Count(shipped(true), "\n") != strings.Count(own, "\n") {
		t.Error("Windows has no settings of its own")
	}
	tree, _ := toml.NewParser([]byte(own)).Parse()
	var keys func(at string, of reflect.Type, tree map[string]any)
	keys = func(at string, of reflect.Type, tree map[string]any) {
		for f := range of.Fields() {
			name := f.Tag.Get("toml")
			v, there := tree[name]
			if table, ok := v.(map[string]any); ok && f.Type.Kind() == reflect.Struct && (at == "" || isTable(toml.Key{strings.TrimSuffix(at, "."), name})) {
				keys(name+".", f.Type, table)
			} else if !there {
				t.Errorf("%s%s is not there", at, name)
			}
		}
	}
	keys("", reflect.TypeFor[file](), tree)
	above := ""
	for line := range strings.Lines(own) {
		if strings.HasPrefix(line, " ") && strings.HasPrefix(strings.TrimSpace(line), "#") || strings.HasPrefix(above, "#") && line == "\n" {
			t.Errorf("a comment stands by no key, at %q", line)
		}
		above = line
	}
}

// The files beside the defaults, one with tmux's keys and one as its author has it, are taken as they stand and have every
// setting there is, which -update adds with its default; and the colors of the first are those a window draws in by itself
func TestTheFilesBesideTheDefaultsHaveEverySetting(t *testing.T) {
	for _, name := range []string{"../alterm.toml", "../alterm.toml.tmux"} {
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		tree, _ := toml.NewParser(text).Parse()
		is, did, err := upgrade(text, tree, false)
		if err != nil {
			t.Errorf("%s is refused: %v", name, err)
		} else if len(did) > 0 && *update {
			err = os.WriteFile(name, is, 0o644)
		} else if len(did) > 0 {
			t.Errorf("%s: %v: go test ./config -update adds them", name, did)
		}
		if err != nil {
			t.Error(err)
		}
	}
	text, _ := os.ReadFile("../alterm.toml.tmux")
	cfg, err := read(text, false)
	if err != nil {
		t.Fatal(err)
	}
	drawn := Colors{}
	drawn.Foreground, drawn.Background = terminal.CellColors(terminal.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})
	for i := range drawn.Palette {
		drawn.Palette[i], _ = terminal.CellColors(terminal.Cell{Fg: color.RGB{R: uint8(i)}, Attrs: terminal.AttrFg256})
	}
	if cfg.Colors != drawn {
		t.Error("its [colors] are not those a window draws in by itself")
	}
}

// doc/settings.md has every key alterm reads, by its name, and those of a line edited here by their tables, as the
// settings file has each with what it is; and what the documents show of a settings file is taken as it stands
func TestTheDocumentsHaveEverySetting(t *testing.T) {
	page, err := os.ReadFile("../doc/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	family := regexp.MustCompile(`^(tab|pane)_[2-9]$`)
	var has func(at string, tree map[string]any)
	has = func(at string, tree map[string]any) {
		for name, v := range tree {
			if !regexp.MustCompile(`\b`+regexp.QuoteMeta(name)+`\b`).Match(page) && !family.MatchString(name) {
				t.Errorf("settings.md has nothing of %s%s", at, name)
			}
			if in, ok := v.(map[string]any); ok && at != "vi." && !(at == "line." && name != "cursor") {
				has(name+".", in)
			}
		}
	}
	tree, _ := toml.NewParser([]byte(own)).Parse()
	has("", tree)
	shown := 0
	for _, file := range []string{"../README.md", "../doc/settings.md", "../doc/usage.md", "../doc/shell.md"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, part := range strings.Split(string(text), "```toml\n")[1:] {
			src, _, _ := strings.Cut(part, "```")
			shown++
			if _, err := read([]byte(src), false); err != nil {
				t.Errorf("%s: %v:\n%s", file, err, src)
			}
		}
	}
	if shown < 20 {
		t.Errorf("%d settings files are shown: too few to tell", shown)
	}
}

// luaWords are the words of Lua's that no name in a table of its may be, as a script spells each key by that
var luaWords = strings.Fields("and break do else elseif end false for function global goto if in local nil not or repeat return then true until while")

// No key or table has a name that is a word of Lua's
func TestNoKeyIsAWordOfLuas(t *testing.T) {
	var keys func(at toml.Key, tree map[string]any) (named []string)
	keys = func(at toml.Key, tree map[string]any) (named []string) {
		for k, v := range tree {
			if slices.Contains(luaWords, k) {
				named = append(named, append(slices.Clip(at), k).String())
			}
			if in, ok := v.(map[string]any); ok {
				named = append(named, keys(append(slices.Clip(at), k), in)...)
			}
		}
		return named
	}
	tree, _ := toml.NewParser([]byte(own)).Parse()
	if named := keys(nil, tree); len(named) > 0 {
		t.Errorf("%q are words of Lua's", named)
	}
}

// others are values of each key but its default, spelled some of the ways TOML has for them
var others = map[string][]string{
	"window.frontend": {`"nested"`}, "window.maximized": {"true"}, "window.vsync": {"false"}, "window.text_size": {"32", "0x20"}, "window.zoom_modifier": {`""`, `'alt'`},
	"fonts.system": {"false"}, "fonts.fallback": {`["/a.ttf", "/b.ttc#1"]`, `["Hack Nerd Font"]`, "[\n  \"/a.ttf\", # icons\n]"}, "pointer.nested": {`"alterm"`}, "pointer.modifier": {`"alt"`},
	"session.shell": {`"/bin/sh"`}, "session.history": {"5", "1_000"}, "session.bell": {"false"}, "clipboard.program_copy": {"false"}, "clipboard.program_paste": {"true"},
	"keys.prefix": {`"ctrl_a"`, `"f12"`, `"c"`}, "keys.nested": {"true"}, "keys.nested_form": {`"legacy"`}, "keys.tap_time": {"300"}, "keys.repeats": {`["tab.next"]`, `[]`, "[\n  \"layout.border_left\", # a step\n]"}, "keys.repeat_time": {"1_000"},
	"keys.group": {`{ new = "prefix C", next = "alt_down" }`, "{}"}, "keys.tab": {`{ new = "prefix x" }`, `{ next = ["prefix n", "alt_right"], prev = "f5" }`, `{ close = "prefix &" }`}, "keys.show": {`{ tab_1 = "alt_1", tab_10 = ["alt_0", "prefix 0"] }`},
	"keys.pane": {`{ split_down = "prefix -" }`, `{ close = ["prefix x", "ctrl_tab"] }`}, "keys.layout": {`{ border_left = "prefix H" }`}, "keys.send": {`{ next = "alt_shift_right", group = "prefix g" }`}, "keys.view": {`{ search_back = "", select = "prefix [" }`, `{ top = "f1" }`},
	"keys.shell": {`{ output_copy = "prefix o" }`}, "keys.clipboard": {`{ list = "prefix =" }`, `{ copy = "ctrl_=" }`}, "keys.window": {`{ zoom_in = "ctrl_=" }`}, "keys.alterm": {`{ reload = "prefix r", cursor_find = "ctrl_ctrl" }`}, "keys.program": {"{}"},
	"keys.list": {`{ choose = "k" }`, `{ leave = "q" }`}, "keys.text": {`{ take = ["enter", "f1"] }`}, "keys.select": {`{ drop = "y" }`, `{ left = "x", leave = ["q", "i"] }`},
	"strip.row": {`"tabs"`}, "strip.at": {`"top"`}, "strip.align": {`"center"`}, "strip.style": {`"on #262626"`},
	"strip.left": {`[{ text = "a" }, { time = "%T", utc = true }]`}, "strip.tab": {`{ style = "bold" }`, "{}"}, "strip.shown": {`{ text = "[{number}]" }`}, "strip.bell": {"{}"}, "strip.unseen": {`{ style = "bold" }`},
	"strip.ended": {`{ mark = "*" }`, `{ mark = "", style = "#87d787" }`}, "strip.synced": {`{ mark = "S" }`, `{ style = "bold" }`}, "panes.prompt_failed": {`{ ground = "#4a1212" }`}, "strip.failed": {`{ mark = "x", style = "bold" }`, `{ style = "" }`},
	"strip.right": {`[{ run = ["a"], every = 5 }]`}, "panes.selection": {`"on #ffc0cb"`, `""`}, "overlay.border": {`{ kind = "double" }`, `{ style = "bold" }`}, "cursor.select": {`{ color = "#bb9af7" }`, `{}`}, "cursor.typing": {`{ color = "" }`},
	"overlay.text": {`"#ffffff on #000000"`}, "overlay.muted": {`"#808080"`}, "overlay.accent": {`"bold"`}, "overlay.key": {`"#ffff00"`}, "overlay.selected": {`"on #303030"`}, "overlay.input": {`"underline"`}, "overlay.thumb": {`"#ffffff"`}, "overlay.track": {`"#404040"`}, "overlay.shadow": {`""`},
	"panes.line": {`{ style = "#262626" }`, `{ kind = "heavy" }`}, "panes.focused": {"{}", `{ kind = "half" }`, `{ nested = "double" }`}, "panes.mark": {`"tee"`}, "panes.arrows": {`{ up = "^" }`}, "panes.step": {"9"}, "panes.dim": {"true"}, "panes.ground": {`"#14202c"`}, "panes.label": {`["dir", "program"]`, "[\n  \"program\", # which\n]"}, "cursor.color": {`"#2ee66b"`}, "cursor.block": {`{ color = "#ffb000" }`, "{}"}, "cursor.underline": {`{ as = "bar" }`}, "cursor.bar": {`{ color = "#2ee66b", as = "block" }`}, "cursor.shape": {`"bar"`},
	"cursor.blink": {`"always"`}, "cursor.blink_time": {"250"}, "cursor.blink_rest": {"0"}, "cursor.pane_unfocused": {`{ shape = "underline" }`}, "cursor.find": {`{ time = 1000 }`, `{ lines = "#d0b060" }`}, "cursor.window_unfocused": {`{ shape = "none", color = "#555555" }`}, "links.modifier": {`"alt"`}, "links.schemes": {"[]", `["gemini"]`},
	"line.edit": {`"vi"`}, "line.begins": {`"command"`}, "line.clipboard": {"true"}, "line.cursor": {"{}", `{ command = "underline" }`},
	"line.insert": {`{ enter = "ctrl_j" }`, `{ search = ["up", "ctrl_r"] }`}, "line.command": {`{ search = "k", complete = "" }`, "{}"}, "vi.insert": {`{ command = ["escape", "ctrl_c"] }`},
	"vi.command": {`{ undo = "d" }`, `{ count = "", delete_one = "1" }`, `{ replace_one = "3", redo = "g" }`}, "vi.visual": {`{ delete = "o" }`}, "vi.object": {`{ inner_word = "i" }`, `{ around_angles = "a t" }`},
	"on.back": {`"alterm.cursor_find"`}, "on.back_after": {"1_200"}, "on.ended": {`"tab.next"`}, "panes.ground_unfocused": {`"#101010"`}, "line.insert.eof": {`"ctrl_z"`},
	"clipboard.kept": {"20"}, "clipboard.kept_bytes": {"4_096"}, "restore.every": {"0", "900"}, "restore.history": {"2_000"},
	"restore.programs": {`{ htop = { run = ["htop"] } }`, `{ nvim = [{ file = "Session.vim", run = ["nvim", "-S"] }, { run = ["nvim"] }] }`},
	"links.opener":     {`["a", "b"]`}, "colors.foreground": {`"#a9b1d6"`}, "colors.background": {`"#1a1b26"`}, "colors.palette": {strings.TrimPrefix(sixteen("#0a0b0c"), "palette = ")},
}

// some is a settings file of some of the keys there are, in any order and any form TOML has for
// their tables, a few at another value than the default, with comments
func some(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 1))
	share, moved := r.Float64(), r.Float64()/16
	pick := func(of ...string) string { return of[r.IntN(len(of))] }
	comment := func() string { return pick("", "", "", "# mine", "# [not] = a \"table\"", "#") }
	chord := func() string {
		return strconv.Quote(pick("-", "c", "n", "p", "x", "z", "tab", "ctrl_a", "ctrl_b", "alt_left", "alt_h", "ctrl_shift_t", "ctrl_tab", "ctrl_+", "ctrl_=", "f1", "f5", "up", "enter", "escape", "space", "y", "q", "super_l", "ctrl_ctrl"))
	}
	statement := func(table, key string, v any) string {
		is, inline := "", false
		if _, inline = v.(map[string]any); !inline && r.Float64() > moved {
			text, _ := toml.Marshal(map[string]any{key: v})
			return strings.TrimSpace(string(text))
		} else if of := others[strings.TrimPrefix(table+"."+key, ".")]; of != nil {
			is = pick(of...)
		} else {
			is = pick(chord(), chord(), "["+chord()+", "+chord()+"]", `""`)
		}
		return key + " = " + strings.TrimSpace(is)
	}
	var root, headed []string
	tree, _ := toml.NewParser([]byte(own)).Parse()
	names := slices.Sorted(maps.Keys(tree))
	r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	bound := pick("", "", "lock", `"a b"`)
	for _, name := range names {
		table, ok := tree[name].(map[string]any)
		if !ok {
			if r.Float64() < share {
				root = append(root, statement("", name, tree[name]))
			}
			continue
		}
		var lines []string
		for _, k := range slices.Sorted(maps.Keys(table)) {
			if r.Float64() < share {
				lines = append(lines, statement(name, k, table[k]))
			}
		}
		switch {
		case bound != "" && name == "programs":
			lines = append(lines, bound+` = { run = ["a"] }`)
		case bound != "" && name == "keys":
			lines = append(slices.DeleteFunc(lines, func(l string) bool { return strings.HasPrefix(l, "program") }), `program = { `+bound+` = "ctrl_x" }`)
		}
		r.Shuffle(len(lines), func(i, j int) { lines[i], lines[j] = lines[j], lines[i] })
		switch form := r.IntN(8); {
		case len(lines) == 0 && r.IntN(2) == 0:
		case form == 0 && !strings.Contains(strings.Join(lines, ""), "\n"):
			root = append(root, name+" = { "+strings.Join(lines, ", ")+" }")
		case form == 1:
			for _, l := range lines {
				root = append(root, name+"."+l)
			}
		default:
			headed = append(append(headed, "["+name+"]"), lines...)
		}
	}
	r.Shuffle(len(root), func(i, j int) { root[i], root[j] = root[j], root[i] })
	var b strings.Builder
	for _, l := range append(root, headed...) {
		b.WriteString(strings.Repeat("\n", max(0, r.IntN(6)-3)))
		if c := comment(); c != "" {
			b.WriteString(c + "\n")
		}
		b.WriteString(strings.TrimSpace(l+" "+comment()) + "\n")
	}
	b.WriteString(comment())
	if r.IntN(10) == 0 {
		return strings.ReplaceAll(b.String(), "\n", "\r\n")
	}
	return b.String()
}

// upgraded is what upgrade makes of a settings file's text, which parses
func upgraded(t *testing.T, was string) ([]byte, []Change, error) {
	t.Helper()
	tree, err := toml.NewParser([]byte(was)).Parse()
	if err != nil {
		t.Fatal(err)
	}
	return upgrade([]byte(was), tree, false)
}

// upgradeHolds holds upgrade to its word on a settings file's text, and reports whether alterm
// takes that: the file is after it one that reads the same, with every comment and value it had and
// every key there is, each change at its line, and a second upgrade changes nothing
func upgradeHolds(t *testing.T, was []byte) bool {
	t.Helper()
	had, err := toml.NewParser(was).Parse()
	if err != nil || ofOlder(had) != nil {
		return false
	}
	before, err := take(was, false)
	is, did, refused := upgrade(was, had, false)
	if err != nil || len(before.faults) > 0 {
		if _, ok := refused.(Refusal); !ok || is != nil {
			t.Fatalf("%q is no settings, %v, and its upgrade is refused with %v", was, err, refused)
		}
		return false
	}
	if refused != nil {
		t.Fatalf("%q is taken, and its upgrade refused: %v", was, refused)
	}
	after, err := take(is, false)
	if err != nil || len(after.faults) > 0 || !slices.Equal(after.unknown, before.unknown) || !reflect.DeepEqual(after.cfg, before.cfg) {
		t.Fatalf("%q upgraded is\n%s\nand reads otherwise: %v", was, is, err)
	}
	comments := func(data []byte) map[string]int {
		n, lex := map[string]int{}, toml.NewLexer(data)
		for tok := lex.NextToken(); tok.Type != toml.TokenEOF; tok = lex.NextToken() {
			if tok.Type == toml.TokenComment {
				n[strings.TrimSpace(tok.Literal)]++
			}
		}
		return n
	}
	now := comments(is)
	for c, n := range comments(was) {
		if now[c] < n {
			t.Fatalf("%q upgraded is\n%s\nand its comment %q is gone", was, is, c)
		}
	}
	has, _ := toml.NewParser(is).Parse()
	ships, _ := toml.NewParser([]byte(own)).Parse()
	var within func(at toml.Key, a, b map[string]any, same bool)
	within = func(at toml.Key, a, b map[string]any, same bool) {
		for k, v := range a {
			key := append(slices.Clip(at), k)
			table, is := v.(map[string]any)
			under, there := b[k].(map[string]any)
			switch {
			case is && there && (same || len(key) == 1 || isTable(key)): // what [strip]'s tab holds is its value
				within(key, table, under, same)
			case is && len(table) == 0 && len(key) > 1 && !same: // no key, which a table spelled { } is not given
			case b[k] == nil, same && !reflect.DeepEqual(v, b[k]):
				t.Fatalf("%q upgraded has %s at %v, for %v", was, key, b[k], v)
			}
		}
	}
	within(nil, had, has, true)
	within(nil, ships, has, false)
	lines := strings.Split(string(is), "\n")
	for _, c := range did {
		name := c.Key
		if c.Line < 1 || c.Line > len(lines) || !strings.Contains(lines[c.Line-1], strings.Trim(name[strings.LastIndexByte(name, '.')+1:], "\"")) {
			t.Fatalf("%q upgraded: %s, which is %q", was, c, lines[max(0, min(c.Line, len(lines))-1)])
		}
	}
	again, more, err := upgrade(is, has, false)
	if more = slices.DeleteFunc(more, func(c Change) bool { return c.Left }); err != nil || len(more) > 0 || !bytes.Equal(again, is) {
		t.Fatalf("%q upgraded twice: %v, %v", was, more, err)
	}
	return true
}

// An upgrade keeps all that a file has and adds all that it lacks, whatever its order and form
func TestAnUpgradeAddsWhatIsLackingAndKeepsTheRest(t *testing.T) {
	t.Parallel()
	taken := 0
	for seed := range uint64(800) {
		if upgradeHolds(t, []byte(some(seed))) {
			taken++
		}
	}
	if taken < 200 {
		t.Errorf("of 800 files %d were taken", taken)
	}
}

func FuzzAnUpgradeAddsWhatIsLackingAndKeepsTheRest(f *testing.F) {
	for seed := range uint64(40) {
		f.Add([]byte(some(seed)))
	}
	f.Add([]byte("[strip]\nleft = [\n  { text = \"a\" }, # one\n]\n[[strip.right]]\ntext = \"b\"\n"))
	for _, text := range olderFiles {
		f.Add([]byte(text))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		if tree, err := toml.NewParser(data).Parse(); err == nil && ofOlder(tree) != nil {
			anewHolds(t, data, tree)
		} else {
			upgradeHolds(t, data)
		}
	})
}

// What a command has by default is added less the keys the file gives another, and what alterm has no setting for is
// left, by its line
func TestAnUpgradeSaysWhatItDid(t *testing.T) {
	is, did, err := upgraded(t, "[strip]\nrow = \"tabs\" # mine\n[keys.pane]\nsplit_down = \"prefix n\"\n[keys.window]\n"+
		"zoom_reset = \"ctrl_=\"\n[links]\nold = 3 # gone\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"\nrow = \"tabs\" # mine\n", "\nnext = \"alt_right\"", "\nzoom_in = [\"prefix =\", \"ctrl_+\"]", "\nold = 3 # gone\n"} {
		if !strings.Contains("\n"+string(is), line) {
			t.Errorf("the file has no %q:\n%s", line, is)
		}
	}
	var said strings.Builder
	for _, c := range did {
		said.WriteString(c.String() + "\n")
	}
	for _, want := range []string{": keys.tab.next added, less what the file gives another\n", ": keys.window.zoom_in added, less what the file gives another\n",
		": links.old left, which alterm has no setting for and refuses\n", ": programs added\n", ": restore.programs added\n", ": keys.program added\n", ": session.history added\n"} {
		if strings.Count(said.String(), want) != 1 {
			t.Errorf("it does not say %q once:\n%s", want, said.String())
		}
	}
}

// olderFiles are settings files from before v0.50.0
var olderFiles = []string{
	"text_size = 20\n", "strip = \"tabs\" # mine\n[bindings]\nsearch_take = \"f5\"\nold = 1\n", "[copies]\nkept = 0x14\n[line.insert]\nend = \"ctrl_z\"\n",
	"prefix = \"`\"\nfallback_fonts = [\n  \"/a.ttf\", # icons\n]\nnested_chords = true\nrepeats = [\"border_left\", \"lock\"]\n[bindings]\nsplit_down = \"-\"\nkill = \"x\"\ntab_close = \"&\"\nlock = \"X\"\n[chords]\nnext = \"alt_right\"\n" +
		"lock = \"ctrl_x\"\nline_up = \"alt_up\"\n[select]\nleave = [\"q\", \"i\"]\n[programs]\nlock = { run = [\"a\"] }\n[on]\nback = \"cursor_find\"\nended = \"lock\"\n[strip]\nright = [\n  # the time\n  { time = \"%T\" },\n]\n",
	"[strip]\nrow = \"tabs\"\n[[strip.right]]\ntext = \"b\"\n[bindings]\nzoom_in = []\n[cursor.bar]\ncolor = \"#102030\"\n[links]\nold = 3\n[chords]\nnwe = \"f1\"\n",
	"history = 5\r\nshell = \"/bin/sh\"\r\n\r\n[bindings]\r\nlist_leave = \"q\"\r\n[chords]\r\ntext_erase = \"ctrl_h\"\r\nzoom_out = \"\"\r\n",
}

// anewHolds holds anew to its word on an older file's text, and reports whether alterm takes that: it is today's file with
// every setting there is once, reads as its tree in today's form does, and an upgrade has nothing to add to it
func anewHolds(t *testing.T, was []byte, tree map[string]any) bool {
	t.Helper()
	is, did, err := anew(was, tree, false)
	if err != nil {
		if is != nil || did != nil {
			t.Fatalf("%q is refused with %v and is\n%s", was, err, is)
		}
		return false
	}
	has, err := toml.NewParser(is).Parse()
	if err != nil || ofOlder(has) != nil {
		t.Fatalf("%q is\n%s\n%v", was, is, err)
	}
	again, more, err := upgrade(is, has, false)
	if err != nil || len(more) > 0 || !bytes.Equal(again, is) {
		t.Fatalf("%q is\n%s\nand once more %v, %v", was, is, more, err)
	}
	return true
}

// A file from before v0.50.0 is refused by the first thing in it that has another place, and written anew it has every
// value it had, a list's as it was written, and says what had no setting
func TestAnOlderFileIsWrittenAnew(t *testing.T) {
	for _, text := range olderFiles {
		tree, err := toml.NewParser([]byte(text)).Parse()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := read([]byte(text), false); err == nil || !strings.Contains(err.Error(), ": alterm settings writes it as ") || strings.Contains(err.Error(), "\n") {
			t.Errorf("%q is refused with %v", text, err)
		}
		if !anewHolds(t, []byte(text), tree) {
			_, _, err := anew([]byte(text), tree, false)
			t.Errorf("%q is refused anew: %v", text, err)
		}
	}
	tree, _ := toml.NewParser([]byte(olderFiles[3])).Parse()
	is, _, err := anew([]byte(olderFiles[3]), tree, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"prefix = \"`\"  ", "fallback = [\n  \"/a.ttf\", # icons\n]", "nested = true  ", "\nrepeats = [\"layout.border_left\", \"program.lock\"] ", "split_down = \"prefix -\"",
		"zoom_out = \"ctrl_-\"", "close = \"prefix x\"", "close = \"prefix &\"", "next = [\"prefix n\", \"alt_right\"]", "lock = [\"prefix X\", \"ctrl_x\"]", "line_up = [\"prefix up\", \"alt_up\"]", "\nup = [\"up\", \"alt_up\"]",
		"back = \"alterm.cursor_find\"", "ended = \"program.lock\"", "leave = [\"q\", \"i\"]", "right = [\n  # the time\n  { time = \"%T\" },\n]"} {
		if !strings.Contains(string(is), line) {
			t.Errorf("it has no %q:\n%s", line, is)
		}
	}
	for _, c := range []struct {
		text string
		want []Change
	}{{olderFiles[1], []Change{{Line: 4, Key: "bindings.old", Out: true}}}, {olderFiles[4], []Change{{Line: 10, Key: "links.old", Out: true}, {Line: 12, Key: "chords.nwe", Out: true}}}, {olderFiles[0], nil}} {
		tree, _ := toml.NewParser([]byte(c.text)).Parse()
		if _, did, err := anew([]byte(c.text), tree, false); err != nil || !slices.Equal(did, c.want) {
			t.Errorf("%q: it says %v, %v; want %v", c.text, did, err, c.want)
		}
	}
}

// Each command of an older file has the keys it had there: the file's in each of its two tables, and what that leaves of
// the defaults, whatever the file names in either
func TestAnOlderFilesKeysAreThoseItHad(t *testing.T) {
	names := called()
	olds := slices.Sorted(maps.Keys(names))
	olds = slices.DeleteFunc(olds, func(old string) bool { return tables[names[old].in].at != AfterPrefix })
	commandOf := map[named]Command{}
	for c, as := range commands {
		commandOf[as[0]] = Command(c)
	}
	for _, old := range olds {
		if _, there := commandOf[names[old]]; !there {
			t.Errorf("%s is %s now, which is no command", old, names[old])
		}
	}
	taken := 0
	spelled, _ := defaults(false)
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 9))
		pool := strings.Fields("c n p x - = 0 f s d & [ up down end enter alt_a alt_b alt_c alt_h f1 f2 f3 f4 f5 ctrl_tab ctrl_= ctrl_+ ctrl_- ctrl_shift_t shift_end ctrl_shift_up")
		var given [2]map[Command][]Chord
		own, want := Default(), Default()
		text := "prefix = \"f1\"\n"
		want.Prefix, _ = ParseChord("f1")
		clash, hads := false, [2]map[Chord]Command{}
		for at, table := range pressedTables {
			given[at] = map[Command][]Chord{}
			text += "[" + table + "]\n"
			had := map[Chord]Command{want.Prefix: Commands}
			for _, old := range olds {
				if r.IntN(40) > 0 {
					continue
				}
				c, keys := commandOf[names[old]], []string{}
				given[at][c] = nil
				for range r.IntN(3) {
					s := pool[r.IntN(len(pool))]
					k, _ := ParseChord(s)
					if keys = append(keys, strconv.Quote(s)); Place(at) == Alone && k.Types() {
						clash = true
					} else if by, there := had[k]; there && by != c {
						clash = true
					}
					had[k] = c
					given[at][c] = append(given[at][c], k)
				}
				text += old + " = [" + strings.Join(keys, ", ") + "]\n"
			}
			hads[at] = had
		}
		for at := range given {
			had := hads[at]
			for c := range want.Keys[at] { // one named in the other table alone has here what it had then
				if _, there := given[at][Command(c)]; there {
					continue
				} else if _, named := given[1-at][Command(c)]; named {
					var keys []Chord
					for _, s := range stands(commands[c][0], &spelled) {
						if k, place, _ := parsePressed(s, AfterPrefix); place == Place(at) {
							if _, there := had[k]; !there {
								keys = append(keys, k)
							}
						}
					}
					given[at][Command(c)] = keys
				}
			}
			for _, keys := range given[at] {
				for _, k := range keys {
					had[k] = Commands
				}
			}
			for c := range want.Keys[at] {
				if of, there := given[at][Command(c)]; there {
					want.Keys[at][c] = of
				} else if want.Keys[at][c] = slices.DeleteFunc(slices.Clone(own.Keys[at][c]), func(k Chord) bool { _, there := had[k]; return there }); len(want.Keys[at][c]) == 0 {
					want.Keys[at][c] = nil
				}
			}
		}
		tree, _ := toml.NewParser([]byte(text)).Parse()
		is, _, err := anew([]byte(text), tree, false)
		if (err != nil) != clash {
			t.Fatalf("%s\nclashes: %v, and it is refused with %v", text, clash, err)
		} else if clash {
			continue
		}
		taken++
		got, err := read(is, false)
		if err != nil {
			t.Fatal(err)
		}
		for at := range pressedTables {
			for c := range want.Keys[at] {
				if !slices.Equal(got.Keys[at][c], want.Keys[at][c]) {
					t.Fatalf("%s\n%s has %v at %d, and had %v", text, Command(c), got.Keys[at][c], at, want.Keys[at][c])
				}
			}
		}
	}
	if taken < 30 {
		t.Errorf("of 300 files %d were taken", taken)
	}
}

// A settings file is made where there is none and else brought up to date where it lies, through
// a link and with its mode; dry it is told the same and nothing is written, nor over a file refused
func TestASettingsFileIsUpgradedWhereItLies(t *testing.T) {
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, t.TempDir())
	}
	if up, err := Upgrade("", true); err != nil || !reflect.DeepEqual(up, Upgraded{File: Path(), Made: true}) {
		t.Errorf("dry with no file: %+v, %v", up, err)
	}
	if _, err := os.Stat(filepath.Dir(Path())); !errors.Is(err, fs.ErrNotExist) {
		t.Error("dry it made a directory")
	}
	if up, err := Upgrade("", false); err != nil || !up.Made {
		t.Errorf("with no file: %+v, %v", up, err)
	}
	if text, err := os.ReadFile(Path()); err != nil || string(text) != shipped(onWindows) {
		t.Errorf("the file made is %q, %v", text, err)
	}
	if up, err := Upgrade("", false); err != nil || !reflect.DeepEqual(up, Upgraded{File: Path()}) {
		t.Errorf("at once again: %+v, %v", up, err)
	}

	const text = "session.history = 5 # few\n"
	path := settings(t, text)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.Symlink(path, link); err != nil {
		link = path // no links here
	}
	would, err := Upgrade(link, true)
	if is, _ := os.ReadFile(path); err != nil || string(is) != text {
		t.Errorf("dry, with %v, the file is %q", err, is)
	}
	up, err := Upgrade(link, false)
	is, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if err != nil || len(up.Did) == 0 || !reflect.DeepEqual(up, would) || !strings.HasPrefix(string(is), text) || !strings.Contains(string(is), "[colors]") || !onWindows && info.Mode().Perm() != 0o640 {
		t.Errorf("%v: %d changes, dry %d, and the file is %v\n%s", err, len(up.Did), len(would.Did), info.Mode(), is)
	}
	if to, err := os.Lstat(link); err != nil || link != path && to.Mode()&fs.ModeSymlink == 0 {
		t.Error("the link is gone")
	}

	for text, why := range map[string]string{"[keys]\ntab.new = \"prefix c\"\npane.close = \"prefix c\"\n": ": line 3: keys.pane.close: prefix c is already tab.new's",
		"[bindings]\nnew = \"c\"\nkill = \"c\"\n": ": keys.pane.close: prefix c is already tab.new's"} {
		path = settings(t, text)
		if up, err := Upgrade(path, false); err == nil || !strings.Contains(err.Error(), path+why) || !reflect.DeepEqual(up, Upgraded{File: path}) {
			t.Errorf("a file refused is upgraded: %+v, %v", up, err)
		}
		if is, _ := os.ReadFile(path); string(is) != text {
			t.Errorf("a file refused is now %q", is)
		}
		if _, err := os.Stat(path + ".old"); err == nil {
			t.Error("and one is kept of it")
		}
	}
}

// An older file is kept beside as it was, its user's alone, and never over another that is there
func TestAnOlderFileIsKept(t *testing.T) {
	const text = "history = 5 # few\n"
	path := settings(t, text)
	want := Upgraded{File: path, Was: path + ".old"}
	if up, err := Upgrade(path, true); err != nil || !reflect.DeepEqual(up, want) {
		t.Errorf("dry it is %+v, %v", up, err)
	}
	if _, err := os.Stat(want.Was); !errors.Is(err, fs.ErrNotExist) {
		t.Error("dry it is kept")
	}
	if err := os.WriteFile(want.Was, []byte("mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, dry := range []bool{true, false} {
		if _, err := Upgrade(path, dry); err == nil || !strings.HasSuffix(err.Error(), "which has another: move that away") {
			t.Errorf("over another file it is %v", err)
		}
	}
	if is, _ := os.ReadFile(path); string(is) != text {
		t.Errorf("and the file is now %q", is)
	}
	os.Remove(want.Was)
	if up, err := Upgrade(path, false); err != nil || !reflect.DeepEqual(up, want) {
		t.Errorf("it is %+v, %v", up, err)
	}
	info, err := os.Stat(want.Was)
	if was, _ := os.ReadFile(want.Was); err != nil || string(was) != text || !onWindows && info.Mode().Perm() != 0o600 {
		t.Errorf("%q is kept, %v", was, err)
	}
	if cfg, err := Load(path); err != nil || cfg.History != 5 {
		t.Errorf("it reads as %d lines, %v", cfg.History, err)
	}
}
