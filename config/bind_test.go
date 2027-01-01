package config

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/terminal"
)

// Whatever is pressed, each key that a terminal tells with whichever modifiers, a letter on another layout, a character that
// Shift or AltGr types and a modifier tapped twice, has a name that reads back, and that runs a command once it is given that;
// but a modifier or a lock alone, which goes with the next key
func TestEveryPressHasAName(t *testing.T) {
	mods := []terminal.Modifier{terminal.ModCtrl, terminal.ModAlt, terminal.ModShift, terminal.ModSuper, terminal.ModHyper, terminal.ModMeta}
	n := 0
	holds := func(ev terminal.Event) {
		t.Helper()
		n++
		is, ahead := NameOf(ev)
		back, err := ParseChord(is.String())
		if is == (Chord{}) || err != nil || back != is {
			t.Fatalf("%+v is named %q, which reads as %+v, %v", ev, is, back, err)
		}
		keys := make(Keys, 3)
		keys[1] = []Chord{is}
		if c, ok := keys.Command(ev); !ok || c != 1 {
			t.Fatalf("%+v, named %s, does not run what has that", ev, is)
		}
		if keys[0] = ahead; len(ahead) > 0 {
			if c, _ := keys.Command(ev); c != 0 {
				t.Fatalf("%+v, named %s: %v do not count ahead of it", ev, is, ahead)
			}
		}
	}
	for set := range 1 << len(mods) {
		held := terminal.Modifier(0)
		for i, m := range mods {
			if set>>i&1 != 0 {
				held |= m
			}
		}
		for _, locks := range []terminal.Modifier{0, terminal.ModCapsLock, terminal.ModNumLock} {
			for k := terminal.KeyEscape; terminal.KeyName(k) != ""; k++ {
				ev := terminal.Event{Type: terminal.EventKey, Key: k, Modifiers: held | locks}
				if terminal.LoneKey(k) {
					ev.Report = terminal.KeyReportFull
					if is, _ := NameOf(ev); is != (Chord{}) {
						t.Fatalf("%s alone is named %s", terminal.KeyName(k), is)
					}
					continue
				}
				holds(ev)
			}
			for r := ' '; r < 0x7f; r++ {
				holds(terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r, Modifiers: held | locks})
			}
			for i := 0; i+1 < len(shifts); i += 2 { // a digit or a mark, and what Shift types there
				ev := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: rune(shifts[i]), Shifted: rune(shifts[i+1]), Modifiers: held | locks | terminal.ModShift}
				holds(ev)
				if is, _ := NameOf(ev); is.Rune != rune(shifts[i+1]) || is.Mods&terminal.ModShift != 0 {
					t.Fatalf("Shift and %c is named %s", shifts[i], is)
				}
				ev.Text = string(shifts[i+1])
				holds(ev)
			}
			for _, r := range "\u0438\u0444\u00e9\u00df\u6f22" { // in Russian b is the first, and so on
				for _, base := range []rune{0, 'b'} {
					ev := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r, Base: base, Modifiers: held | locks}
					if holds(ev); base != 0 {
						if is, _ := NameOf(ev); is.Rune != base {
							t.Fatalf("%c, where b is, is named %s", r, is)
						}
					}
				}
			}
		}
	}
	for _, m := range mods {
		ev := Twice(m)
		if holds(ev); !IsTwice(ev) {
			t.Errorf("%+v is no modifier tapped twice", ev)
		}
	}
	if n < 40000 {
		t.Errorf("%d keys, too few to tell", n)
	}
	for ev, want := range map[string]string{"ctrl_enter": "ctrl_enter", "ctrl_ctrl": "ctrl_ctrl", "A": "shift_a", "alt_!": "alt_!", "kp_enter": "kp_enter", "shift_tab": "shift_tab", "ctrl_space": "ctrl_space", "f35": "f35"} {
		c, err := ParseChord(ev)
		if is, _ := NameOf(terminal.Event{Type: terminal.EventKey, Key: c.Key, Rune: c.Rune, Modifiers: c.Mods}); err != nil || is.String() != want {
			t.Errorf("%s is named %s, want %s", ev, is, want)
		}
	}
}

// bound is a key as a settings file spells it behind the prefix or alone, or at another place
func bound(t testing.TB, s string, at Place) Bound {
	t.Helper()
	k, place, err := parsePressed(s, at)
	if err != nil {
		t.Fatal(err)
	}
	return Bound{k, place}
}

// A command is given another key in the settings file, by its line alone: where another has that, its line has it no more.
// What a program has to have, the prefix, the last way back to the keys and what a script has are refused.
func TestAKeyIsGivenInTheFile(t *testing.T) {
	const file = "# mine\n[keys]\nprefix = \"`\"      # a backtick\nnested = true\n\n[keys.tab]\nnew = [\"prefix c\", \"ctrl_shift_t\"] # one more\nnext = \"prefix n\"  # and on\n[keys.program]\n\"a b\" = \"f5\"\n[programs]\n\"a b\" = { run = [\"x\"] }\n"
	for _, c := range []struct {
		name, out, in string // of what key
		all           bool   // all its default ones
		lines         string // what the file has in the place of its own, a line's beginning each
		takes         string
		why           string
	}{
		{"tab.new", "", "prefix j", false, "new = [\"prefix c\", \"ctrl_shift_t\", \"prefix j\"] # one more", "", ""},
		{"tab.new", "prefix c", "ctrl_enter", false, "new = [\"ctrl_enter\", \"ctrl_shift_t\"] # one more", "", ""},
		{"tab.new", "ctrl_shift_t", "", false, "new = \"prefix c\"                   # one more", "", ""},
		{"tab.new", "", "prefix n", false, "new = [\"prefix c\", \"ctrl_shift_t\", \"prefix n\"] # one more|next = \"\"          # and on", "tab.next", ""},
		{"tab.next", "prefix n", "ctrl_shift_t", false, "new = \"prefix c\"                   # one more|next = \"ctrl_shift_t\" # and on", "tab.new", ""},
		{"tab.next", "", "", true, "next = [\"prefix n\", \"alt_right\"] # and on", "", ""},
		{"program.\"a b\"", "f5", "prefix c", false, "new = \"ctrl_shift_t\"               # one more|\"a b\" = \"prefix c\"", "tab.new", ""},
		{"pane.fill", "", "prefix c", false, "new = \"ctrl_shift_t\"               # one more|[keys.pane]|fill = [\"prefix z\", \"prefix c\"]", "tab.new", ""},
		{"alterm.cursor_find", "ctrl_ctrl", "alt_alt", false, "[keys.alterm]|cursor_find = \"alt_alt\"", "", ""},
		{PrefixName, "", "ctrl_shift_t", false, "prefix = \"ctrl_shift_t\" # a backtick|new = \"prefix c\"                   # one more", "tab.new", ""},
		{PrefixName, "", "ctrl_a", false, "prefix = \"ctrl_a\" # a backtick", "", ""},
		{PrefixName, "", ";", false, "prefix = \";\"      # a backtick", "", ""},
		{"alterm.keys", "f1", "", false, "[keys.alterm]|keys = [\"prefix ?\", \"prefix :\"]", "", ""},
		{"list.leave", "escape", "", false, "", "", "list.leave would have no key that works in every terminal"}, // q is of what is looked for
		{"list.choose", "enter", "ctrl_enter", false, "", "", "list.choose would have no key that works in every terminal"},
		{"list.leave", "escape", "f3", false, "[keys.list]|leave = [\"f3\", \"q\"]", "", ""},
		{"list.choose", "", "escape", false, "", "", "list.leave would have no key that works in every terminal"},
		{"tab.new", "", "enter", false, "", "", "programs need enter; use it with the prefix or a modifier"},
		{"tab.new", "", "x", false, "", "", "programs need x; use it with the prefix or a modifier"},
		{"tab.new", "", "shift_space", false, "", "", "programs need shift_space; use it with the prefix or a modifier"},
		{"tab.new", "", "up", false, "", "", "programs need up; use it with the prefix or a modifier"},
		{"tab.new", "", "f6", false, "new = [\"prefix c\", \"ctrl_shift_t\", \"f6\"] # one more", "", ""},
		{"tab.new", "", "prefix c", false, "", "", "it has that key already"},
		{"tab.new", "", "`", false, "", "", "programs need `; use it with the prefix or a modifier"},
		{PrefixName, "", "e", false, "", "", "e is typed too often to be the prefix"},
		{PrefixName, "", "enter", false, "", "", "enter is typed too often to be the prefix"},
		{PrefixName, "", "`", false, "", "", "it is `"},
		{"vi.command.undo", "", "x", false, "", "", "change vi.command.undo in the file"},
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "alterm.toml")
		os.WriteFile(path, []byte(file), 0o600)
		cfg, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		at := AfterPrefix
		if strings.HasPrefix(c.name, "list.") {
			at = OverList
		}
		b := Rebinding{Name: c.name, Default: c.all}
		if c.out != "" {
			b.Out = bound(t, c.out, at)
		}
		if c.in != "" {
			b.In = bound(t, c.in, at)
		}
		dry, wrong := cfg.Rebind(b, true)
		if is, _ := os.ReadFile(path); string(is) != file {
			t.Errorf("%s: asked alone what it would do it writes the file", c.name)
		}
		r, err := cfg.Rebind(b, false)
		is, _ := os.ReadFile(path)
		what := fmt.Sprintf("%s, %q to %q", c.name, c.out, c.in)
		if (err == nil) != (c.why == "") || err != nil && err.Error() != c.why || (wrong == nil) != (err == nil) {
			t.Errorf("%s: refused with %v, and asked alone %v; want %q", what, err, wrong, c.why)
			continue
		}
		if err != nil {
			if string(is) != file {
				t.Errorf("%s: refused, it writes\n%s", what, is)
			}
			continue
		}
		if strings.Join(r.Takes, " ") != c.takes || !slices.Equal(r.Takes, dry.Takes) || r.File != path {
			t.Errorf("%s: it takes from %q, and asked alone from %q, want %q", what, r.Takes, dry.Takes, c.takes)
		}
		var other []string
		had := strings.Split(file, "\n")
		for line := range strings.SplitSeq(string(is), "\n") {
			if !slices.Contains(had, line) {
				other = append(other, line)
			}
		}
		if got := strings.Join(other, "|"); got != c.lines {
			t.Errorf("%s: the lines that are others are\n%s\nwant\n%s", what, got, c.lines)
		}
		if err := r.Undo(); err != nil {
			t.Errorf("%s: undone with %v", what, err)
		}
		if is, _ := os.ReadFile(path); string(is) != file {
			t.Errorf("%s: undone it is\n%s", what, is)
		}
	}
}

// With no settings file one is made that has the one key, and gone again as that is undone; one that changed since is not
// taken back; one that cannot be written stays, and one that is refused, or a key that a script has, changes nothing
func TestAKeyGivenWhereTheFileIsAnother(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Chdir(t.TempDir())
	path := Path()
	b := Rebinding{Name: "tab.new", In: bound(t, "f7", AfterPrefix)}
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	r, err := cfg.Rebind(b, false)
	now, wrong := Load("")
	if err != nil || wrong != nil || !slices.ContainsFunc(now.Keys[Alone][CommandNew], func(k Chord) bool { return k.Key == terminal.KeyF7 }) || len(now.Keys[AfterPrefix][CommandNew]) != 1 {
		t.Errorf("with no file: %v, %v, and then %v", err, wrong, now.Keys[Alone][CommandNew])
	}
	if err = r.Undo(); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("undone the file made is there: %v", err)
	}

	os.MkdirAll(filepath.Dir(path), 0o700)
	write := func(name, text string) { os.WriteFile(filepath.Join(filepath.Dir(path), name), []byte(text), 0o600) }
	write("alterm.toml", "panes.step = 3\n")
	if r, err = cfg.Rebind(b, false); err != nil {
		t.Fatal(err)
	}
	if now, _ = Load(""); now.Panes.Step != 3 || len(now.Keys[Alone][CommandNew]) != 2 {
		t.Errorf("a file written since is not the one that is changed: %+v", now.Keys[Alone][CommandNew])
	}
	write("alterm.toml", "panes.step = 4\n")
	if err = r.Undo(); err == nil || err.Error() != "not undone: the file was changed since" {
		t.Errorf("changed since it is undone with %v", err)
	}
	write("alterm.toml", "panes.step = \"no\"\n")
	if _, err = cfg.Rebind(b, false); err == nil || !strings.HasPrefix(err.Error(), "the settings file has a mistake, and is not changed") {
		t.Errorf("a file that is refused is changed: %v", err)
	}

	needsLua(t)
	write("alterm.toml", "panes.step = 4\n")
	write("alterm.lua", "keys.tab.next = \"prefix f6\"\n")
	for name, in := range map[string]string{"tab.next": "f7", "tab.new": "prefix f6"} {
		if _, err = cfg.Rebind(Rebinding{Name: name, In: bound(t, in, AfterPrefix)}, false); err == nil || !strings.Contains(err.Error(), "alterm.lua") {
			t.Errorf("%s, of the script's or for a key of that, is changed: %v", name, err)
		}
	}
	if _, err = cfg.Rebind(b, false); err != nil {
		t.Errorf("beside a script another is refused: %v", err)
	}
}

// Whatever is asked for, one change after another, over each of the files that alterm comes with: a change that is taken gives
// the command what was asked, no other command another key but that it lost one, nor any other setting another value; there is
// always a way to the keys and out of each place where every key is alterm's, by keys that every terminal sends; and what is
// typed goes to the program. Undone, the file is the one before.
func TestNoKeysLockAUserOut(t *testing.T) {
	t.Parallel()
	var pool []Chord
	for _, s := range strings.Fields("a c x Z 1 ; ` ? : space enter tab escape backspace up down left home f1 f2 f3 f9 f13 menu kp_enter kp_5 kp_up ctrl_a ctrl_b ctrl_c ctrl_enter ctrl_space ctrl_ctrl alt_alt shift_shift alt_x alt_enter shift_enter shift_tab shift_up super_a ctrl_shift_c ctrl_up delete") {
		k, err := ParseChord(s)
		if err != nil {
			t.Fatal(err)
		}
		pool = append(pool, k)
	}
	taken, refused := 0, map[string]int{}
	for seed := range uint64(24) {
		rng := rand.New(rand.NewPCG(seed, 8))
		file, _ := os.ReadFile([]string{"../alterm.toml", "../alterm.toml.default", "../alterm.toml.tmux", "nothing"}[seed%4])
		path := filepath.Join(t.TempDir(), "alterm.toml")
		os.WriteFile(path, file, 0o600)
		first, err := Load(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg := first
		for step := range 40 {
			if f := Features(1) << rng.IntN(len(features)); rng.IntN(3) == 0 { // and what is on as it comes
				if _, err := cfg.Switch(f, rng.IntN(4) == 0); err != nil {
					t.Fatal(err)
				}
				if cfg, err = Load(path); err != nil {
					t.Fatal(err)
				}
				for _, chorded := range []bool{true, cfg.Nested} { // in the window, and nested
					keys, prefix := cfg.Counted(0, chorded)
					if !(chorded && slices.ContainsFunc(keys[Alone][CommandKeys], arrives)) && !(arrives(prefix) && slices.ContainsFunc(keys[AfterPrefix][CommandKeys], arrives)) {
						t.Fatalf("seed %d, step %d: with %q off nothing opens the keys", seed, step, cfg.Off)
					}
				}
			}
			whole := cfg
			whole.Off = 0
			tables := whole.Tables(true, 0)
			tb := tables[rng.IntN(len(tables))]
			if rng.IntN(3) == 0 { // those that matter most
				name := []string{"keys", "list", "text", "alterm"}[rng.IntN(4)]
				tb = tables[slices.IndexFunc(tables, func(of Table) bool { return of.Name == name })]
			}
			row := tb.Rows[rng.IntN(len(tb.Rows))]
			b := Rebinding{Name: row.Name, Default: rng.IntN(8) == 0}
			if len(row.Keys) > 0 && rng.IntN(2) == 0 {
				b.Out = row.Keys[rng.IntN(len(row.Keys))].Bound
			}
			if b.Out.Chord == (Chord{}) || rng.IntN(2) == 0 {
				at := AfterPrefix
				if len(row.Keys) > 0 {
					at = row.Keys[0].At
				} else if place := slices.IndexFunc(tablesOfKeys(), func(of tabled) bool { return of.name == tb.Name }); place >= 0 {
					at = tablesOfKeys()[place].at
				}
				if at <= Alone {
					at = Place(rng.IntN(2))
				}
				b.In = Bound{pool[rng.IntN(len(pool))], at}
			}
			before, _ := os.ReadFile(path)
			r, err := cfg.Rebind(b, false)
			after, _ := os.ReadFile(path)
			if err != nil {
				refused[strings.TrimLeft(err.Error(), "abcdefghijklmnopqrstuvwxyz_.;:?`0123456789Z")]++
				if string(before) != string(after) {
					t.Fatalf("seed %d, step %d: %+v, refused with %v, changes the file", seed, step, b, err)
				}
				continue
			}
			now, err := Load(path)
			if err != nil {
				t.Fatalf("seed %d, step %d: with %+v the file is refused: %v", seed, step, b, err)
			}
			taken++
			spells := func(cfg Config) map[string]string {
				all := map[string]string{}
				cfg.Off = 0
				for _, of := range cfg.Tables(true, 0) {
					for _, r := range of.Rows {
						all[r.Name] = r.Set
					}
				}
				return all
			}
			was, is := spells(cfg), spells(now)
			for name := range maps.Keys(is) {
				if name != b.Name && !slices.Contains(r.Takes, name) && was[name] != is[name] && len(is[name]) < len(was[name]) {
					t.Fatalf("seed %d, step %d: %+v, which takes from %v, has %s be %s of %s", seed, step, b, r.Takes, name, is[name], was[name])
				}
			}
			if lost := now.lacks(&first); lost != "" {
				t.Fatalf("seed %d, step %d: with %+v there is no key for %s", seed, step, b, lost)
			}
			for _, r := range "abcxyzAZ019 .,;/" {
				ev := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r}
				if c, ok := now.Keys[Alone].Command(ev); ok {
					t.Fatalf("seed %d, step %d: with %+v %q typed runs %s", seed, step, b, r, c)
				}
			}
			for _, k := range []terminal.Key{terminal.KeyEnter, terminal.KeyTab, terminal.KeyBackspace, terminal.KeyEscape, terminal.KeyUp, terminal.KeyLeft} {
				if c, ok := now.Keys[Alone].Command(terminal.Event{Type: terminal.EventKey, Key: k}); ok {
					t.Fatalf("seed %d, step %d: with %+v %s runs %s", seed, step, b, terminal.KeyName(k), c)
				}
			}
			if rng.IntN(4) == 0 {
				if err := r.Undo(); err != nil {
					t.Fatal(err)
				}
				if back, _ := os.ReadFile(path); string(back) != string(before) {
					t.Fatalf("seed %d, step %d: %+v undone, the file is another", seed, step, b)
				}
				continue
			}
			cfg = now
		}
	}
	if taken < 300 || len(refused) < 6 {
		t.Errorf("%d changes were taken, too few to tell; refused: %v", taken, refused)
	}
}

func tablesOfKeys() []tabled { return tables[:] }
