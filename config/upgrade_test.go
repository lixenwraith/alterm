package config

import (
	"bytes"
	"cmp"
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
	text := fmt.Sprintf("// Code generated from alterm.toml by TestTheDefaultsAreTheSettingsFile. DO NOT EDIT.\n\npackage config\n\n"+
		"func ownAs() (file, loose) {\nreturn %#v,\n%#v\n}\n", f, l)
	for _, short := range [][2]string{{"github.com/lixenwraith/alterm/config.", ""}, {"config.", ""}, {"interface {}", "any"}, {"}, \"", "},\n\""}, {", Bindings:", ",\nBindings:"}, {", Strip:", ",\nStrip:"}} {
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
		t.Errorf("defaults.go is not what alterm.toml reads as, %v: go test ./config -update writes it", err)
	}
}

// alterm.toml is the one source: it has every key alterm reads and no other, reads as the defaults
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
			for _, c := range commands {
				if _, there := (*keys)[c.name]; there != (c.at&tables[i].at != 0) {
					t.Errorf("%s.%s is there: %v", tables[i].name, c.name, there)
				}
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
			if table, ok := v.(map[string]any); ok && f.Type.Kind() == reflect.Struct && at == "" {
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
	drawn := Colors{}
	drawn.Foreground, drawn.Background = terminal.CellColors(terminal.Cell{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault})
	for i := range drawn.Palette {
		drawn.Palette[i], _ = terminal.CellColors(terminal.Cell{Fg: color.RGB{R: uint8(i)}, Attrs: terminal.AttrFg256})
	}
	if Default().Colors != drawn {
		t.Error("[colors] are not those a window draws in by itself")
	}
}

// doc/settings.md has every key alterm reads, by its name, and those of a line edited here by their tables, as the
// settings file has each with what it is; and what the documents show of a settings file is taken as it stands
func TestTheDocumentsHaveEverySetting(t *testing.T) {
	page, err := os.ReadFile("../doc/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	family := regexp.MustCompile(`^(tab|send)_([2-9])$`)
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
	"frontend": {`"nested"`}, "maximized": {"true"}, "vsync": {"false"}, "text_size": {"32", "0x20"}, "system_fonts": {"false"}, "fallback_fonts": {`["/a.ttf", "/b.ttc#1"]`, `["Hack Nerd Font"]`, "[\n  \"/a.ttf\", # icons\n]"},
	"pointer": {`"alterm"`}, "pointer_modifier": {`"alt"`}, "zoom_modifier": {`""`, `'alt'`}, "key_form": {`"legacy"`}, "nested_chords": {"true"}, "shell": {`"/bin/sh"`}, "history": {"5", "1_000"},
	"program_copy": {"false"}, "prefix": {`"ctrl_a"`, `"f12"`, `"c"`}, "tap_time": {"300"}, "repeats": {`["next"]`, `[]`, "[\n  \"border_left\", # a step\n]"}, "repeat_time": {"1_000"}, "strip.row": {`"tabs"`}, "strip.at": {`"top"`}, "strip.align": {`"center"`}, "strip.style": {`"on #262626"`},
	"strip.left": {`[{ text = "a" }, { time = "%T", utc = true }]`}, "strip.tab": {`{ style = "bold" }`, "{}"}, "strip.shown": {`{ text = "[{number}]" }`}, "strip.bell": {"{}"}, "strip.unseen": {`{ style = "bold" }`},
	"strip.ended": {`{ mark = "*" }`, `{ mark = "", style = "#87d787" }`}, "strip.synced": {`{ mark = "S" }`, `{ style = "bold" }`}, "panes.prompt_failed": {`{ ground = "#4a1212" }`}, "strip.failed": {`{ mark = "x", style = "bold" }`, `{ style = "" }`},
	"strip.right": {`[{ run = ["a"], every = 5 }]`}, "panes.line": {`{ style = "#262626" }`, `{ kind = "heavy" }`}, "panes.focused": {"{}", `{ kind = "half" }`, `{ nested = "double" }`}, "panes.mark": {`"tee"`}, "panes.arrows": {`{ up = "^" }`}, "panes.step": {"9"}, "panes.dim": {"true"}, "panes.ground": {`"#14202c"`}, "panes.label": {`["dir", "program"]`, "[\n  \"program\", # which\n]"}, "cursor.color": {`"#2ee66b"`}, "cursor.block": {`{ color = "#ffb000" }`, "{}"}, "cursor.underline": {`{ as = "bar" }`}, "cursor.bar": {`{ color = "#2ee66b", as = "block" }`}, "cursor.shape": {`"bar"`},
	"cursor.blink": {`"always"`}, "cursor.blink_time": {"250"}, "cursor.blink_rest": {"0"}, "cursor.pane_unfocused": {`{ shape = "underline" }`}, "cursor.find": {`{ time = 1000 }`, `{ lines = "#d0b060" }`}, "cursor.window_unfocused": {`{ shape = "none", color = "#555555" }`}, "links.modifier": {`"alt"`}, "links.schemes": {"[]", `["gemini"]`},
	"line.edit": {`"vi"`}, "line.begins": {`"command"`}, "line.clipboard": {"true"}, "line.cursor": {"{}", `{ command = "underline" }`},
	"line.insert": {`{ enter = "ctrl_j" }`, `{ search = ["up", "ctrl_r"] }`}, "line.command": {`{ search = "k", complete = "" }`, "{}"}, "vi.insert": {`{ command = ["escape", "ctrl_c"] }`},
	"vi.command": {`{ undo = "d" }`, `{ count = "", delete_one = "1" }`, `{ replace_one = "3", redo = "g" }`}, "vi.visual": {`{ delete = "o" }`}, "vi.object": {`{ inner_word = "i" }`, `{ around_angles = "a t" }`},
	"on.back": {`"cursor_find"`}, "on.back_after": {"1_200"}, "on.ended": {`"next"`}, "panes.ground_unfocused": {`"#101010"`}, "line.insert.eof": {`"ctrl_z"`},
	"copies.kept": {"20"}, "copies.bytes": {"4_096"}, "restore.every": {"0", "900"}, "restore.history": {"2_000"},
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
		case bound != "" && (name == "bindings" || name == "chords"):
			lines = append(lines, bound+` = "ctrl_x"`)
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

// upgradeHolds holds upgrade to its word on a settings file's text, and reports whether alterm
// takes that: the file is after it one that reads the same, with every comment and value it had and
// every key there is, each change at its line, and a second upgrade changes nothing
func upgradeHolds(t *testing.T, was []byte) bool {
	t.Helper()
	before, err := take(was, false)
	is, did, refused := upgrade(was, false)
	if slices.ContainsFunc(did, func(c Change) bool { return c.To != "" }) {
		tree, _ := toml.NewParser(was).Parse()
		renamed, _ := rename(slices.Clone(was), tree)
		before, err = take(renamed, false)
	}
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
	had, _ := toml.NewParser(was).Parse()
	has, _ := toml.NewParser(is).Parse()
	ships, _ := toml.NewParser([]byte(own)).Parse()
	var within func(at toml.Key, a, b map[string]any, same bool)
	within = func(at toml.Key, a, b map[string]any, same bool) {
		for k, v := range a {
			key := append(slices.Clip(at), k)
			table, is := v.(map[string]any)
			under, there := b[k].(map[string]any)
			switch {
			case is && there && (same || len(key) == 1): // what [strip]'s tab holds is its value
				within(key, table, under, same)
			case is && len(table) == 0 && len(key) > 1 && !same: // no key, which a table spelled { } is not given
			case b[k] == nil && !slices.ContainsFunc(did, func(c Change) bool { return c.To != "" && c.Key == key.String() }), same && b[k] != nil && !reflect.DeepEqual(v, b[k]) && key.String() != "strip":
				t.Fatalf("%q upgraded has %s at %v, for %v", was, key, b[k], v)
			}
		}
	}
	within(nil, had, has, true)
	within(nil, ships, has, false)
	lines := strings.Split(string(is), "\n")
	for _, c := range did {
		name := cmp.Or(c.To, c.Key)
		if c.Line < 1 || c.Line > len(lines) || !strings.Contains(lines[c.Line-1], strings.Trim(name[strings.LastIndexByte(name, '.')+1:], "\"")) {
			t.Fatalf("%q upgraded: %s, which is %q", was, c, lines[max(0, min(c.Line, len(lines))-1)])
		}
	}
	again, more, err := upgrade(is, false)
	if more = slices.DeleteFunc(more, func(c Change) bool { return c.Left }); err != nil || len(more) > 0 || !bytes.Equal(again, is) {
		t.Fatalf("%q upgraded twice: %v, %v", was, more, err)
	}
	return true
}

// An upgrade keeps all that a file has and adds all that it lacks, whatever its order and form
func TestAnUpgradeAddsWhatIsLackingAndKeepsTheRest(t *testing.T) {
	taken := 0
	for seed := range uint64(500) {
		if upgradeHolds(t, []byte(some(seed))) {
			taken++
		}
	}
	if taken < 200 {
		t.Errorf("of 500 files %d were taken", taken)
	}
}

func FuzzAnUpgradeAddsWhatIsLackingAndKeepsTheRest(f *testing.F) {
	for seed := range uint64(40) {
		f.Add([]byte(some(seed)))
	}
	f.Add([]byte("[strip]\nleft = [\n  { text = \"a\" }, # one\n]\n[[strip.right]]\ntext = \"b\"\n"))
	f.Add([]byte("strip = \"tabs\" # mine\n[bindings]\nsearch_take = \"f5\"\nold = 1\n"))
	f.Fuzz(func(t *testing.T, data []byte) { upgradeHolds(t, data) })
}

// A key with another name since has that in its place, its value and its comment kept, and one the
// file has by both names stays and is said; what a command has by default is added less the keys
// the file gives another; and what alterm has no setting for is left, by its line
func TestAnUpgradeSaysWhatItDid(t *testing.T) {
	is, did, err := upgrade([]byte("strip = \"tabs\" # mine\n[bindings]\nsplit_down = \"-\"\nsearch_take = \"f5\" # over a text\n[chords]\nsearch_leave = \"f6\"\ntext_leave = \"f7\"\n"+
		"zoom_reset = \"ctrl_=\"\n[links]\nold = 3 # gone\n[line.insert]\nend = \"ctrl_z\" # mine too\n"), false)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"strip.row = \"tabs\" # mine\n", "\ntext_take = \"f5\" # over a text\n", "\nzoom_out = \"\"\n", "\nzoom_in = \"ctrl_+\"\n", "\nsearch_leave = \"f6\"\n", "\nold = 3 # gone\n", "\neof = \"ctrl_z\" # mine too\n"} {
		if !strings.Contains("\n"+string(is), line) {
			t.Errorf("the file has no %q:\n%s", line, is)
		}
	}
	var said strings.Builder
	for _, c := range did {
		said.WriteString(c.String() + "\n")
	}
	for _, want := range []string{"line 1: strip renamed, strip.row now\n", ": bindings.search_take renamed, bindings.text_take now\n", ": line.insert.end renamed, line.insert.eof now\n", ": bindings.zoom_out added, less what the file gives another\n",
		": chords.zoom_in added, less what the file gives another\n", ": chords.search_leave left, which alterm has no setting for and refuses\n", ": links.old left, ", ": programs added\n", ": restore.programs added\n", ": history added\n"} {
		if strings.Count(said.String(), want) != 1 {
			t.Errorf("it does not say %q once:\n%s", want, said.String())
		}
	}
	for text, want := range map[string]string{
		"strip = \"tabs\"\n":                    `line 1: strip: it is a table now, [strip], and in that row = "tabs", which alterm settings writes`,
		"[bindings]\nsearch_take = \"enter\"\n": `line 2: unknown key "bindings.search_take": it is text_take now, which alterm settings writes`,
	} {
		if _, err := read([]byte(text), false); err == nil || err.Error() != want {
			t.Errorf("%q is refused with %v, want %s", text, err, want)
		}
	}
}

// A settings file is made where there is none and else brought up to date where it lies, through
// a link and with its mode; dry it is told the same and nothing is written, nor over a file refused
func TestASettingsFileIsUpgradedWhereItLies(t *testing.T) {
	for _, home := range []string{"XDG_CONFIG_HOME", "HOME", "AppData"} {
		t.Setenv(home, t.TempDir())
	}
	if file, made, did, err := Upgrade("", true); err != nil || file != Path() || !made || did != nil {
		t.Errorf("dry with no file: %s, %v, %v, %v", file, made, did, err)
	}
	if _, err := os.Stat(filepath.Dir(Path())); !errors.Is(err, fs.ErrNotExist) {
		t.Error("dry it made a directory")
	}
	if _, made, _, err := Upgrade("", false); err != nil || !made {
		t.Errorf("with no file: made %v, %v", made, err)
	}
	if text, err := os.ReadFile(Path()); err != nil || string(text) != shipped(onWindows) {
		t.Errorf("the file made is %q, %v", text, err)
	}
	if _, made, did, err := Upgrade("", false); err != nil || made || len(did) > 0 {
		t.Errorf("at once again: %v, %v, %v", made, did, err)
	}

	const text = "history = 5 # few\n"
	path := settings(t, text)
	if err := os.Chmod(path, 0o640); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.Symlink(path, link); err != nil {
		link = path // no links here
	}
	_, _, would, err := Upgrade(link, true)
	if is, _ := os.ReadFile(path); err != nil || string(is) != text {
		t.Errorf("dry, with %v, the file is %q", err, is)
	}
	_, _, did, err := Upgrade(link, false)
	is, _ := os.ReadFile(path)
	info, _ := os.Stat(path)
	if err != nil || len(did) == 0 || !slices.Equal(did, would) || !strings.HasPrefix(string(is), text) || !strings.Contains(string(is), "[colors]") || !onWindows && info.Mode().Perm() != 0o640 {
		t.Errorf("%v: %d changes, dry %d, and the file is %v\n%s", err, len(did), len(would), info.Mode(), is)
	}
	if to, err := os.Lstat(link); err != nil || link != path && to.Mode()&fs.ModeSymlink == 0 {
		t.Error("the link is gone")
	}

	const refused = "[bindings]\nnew = \"c\"\nkill = \"c\"\n"
	path = settings(t, refused)
	if _, _, did, err := Upgrade(path, false); err == nil || !strings.Contains(err.Error(), path+": line 3: bindings.kill: c is new's key") || did != nil {
		t.Errorf("a file refused is upgraded: %v, %v", did, err)
	}
	if is, _ := os.ReadFile(path); string(is) != refused {
		t.Errorf("a file refused is now %q", is)
	}
}
