package config

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lixenwraith/toml"
)

// A user is shown every command there is, each in its table and once for each name it has, with words of its own that fit
// a line of the keys window, the keys it has by now and the line of the settings that gives it those
func TestEveryCommandIsShown(t *testing.T) {
	cfg, err := Load(settings(t, "keys.prefix = \"ctrl_b\"\n[line]\nedit = \"vi\"\n[programs]\nlock = { run = [\"a\", \"b\"], place = \"background\" }\n[keys.program]\nlock = \"prefix X\"\n[keys.pane]\nsplit_down = [\"prefix -\", \"alt_enter\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	rows, heads := map[string]Binding{}, map[string]bool{}
	for _, of := range cfg.Tables(true, 0) {
		if heads[of.Name] || of.Says == "" {
			t.Errorf("the table %s is there twice, or of nothing: %q", of.Name, of.Says)
		}
		heads[of.Name] = true
		for _, r := range of.Rows {
			if _, twice := rows[r.Name]; twice || r.Says == "" || utf8.RuneCountInString(r.Says) > 100 {
				t.Errorf("%s is there twice, or it says too much or nothing: %q", r.Name, r.Says)
			}
			if rows[r.Name] = r; !strings.HasPrefix(r.Name, of.Name+".") && (r.Name != "pane.pass" || of.Name != "keys") {
				t.Errorf("%s is in the table %s", r.Name, of.Name)
			}
			table, line, _ := strings.Cut(r.Set, " ")
			tree, err := toml.NewParser([]byte(table + "\n" + line)).Parse()
			if key := append(toml.Key(strings.Split(strings.Trim(table, "[]"), ".")), r.Name[len(of.Name)+1:]); err != nil || held(tree, key) == nil {
				t.Errorf("%s is set by %q, %v", r.Name, r.Set, err)
			}
		}
	}
	for c := range Commands {
		for _, as := range commands[c] {
			if r, there := rows[as.String()]; !there || (r.Does == c) != c.everywhere() && as == commands[c][0] || r.Does != c && r.Does != None {
				t.Errorf("%s is shown: %v, and runs %d, not %d", as, there, r.Does, c)
			}
		}
	}
	for _, of := range lineTables {
		for _, a := range of.names {
			if _, there := rows[of.in+"."+of.of+"."+a.name]; !there {
				t.Errorf("%s of %s.%s is not shown", a.name, of.in, of.of)
			}
		}
	}
	spelled := func(r Binding) (all []string) {
		for _, k := range r.Keys {
			all = append(all, spelledKeys(k.Chords))
		}
		return all
	}
	for name, want := range map[string]Binding{
		"pane.split_down":       {Says: "ctrl_b -,alt_enter", Set: `[keys.pane] split_down = ["prefix -", "alt_enter"]`, Does: CommandSplitDown},
		"program.lock":          {Says: "ctrl_b shift_x", Set: `[keys.program] lock = "prefix shift_x"`, Does: Commands},
		"tab.move_next":         {Set: `[keys.tab] move_next = ""`, Does: CommandMoveNext},
		"select.page_up":        {Says: "ctrl_b,page_up", Set: `[keys.select] page_up = ["ctrl_b", "page_up"]`, Does: None},
		"vi.object.around_word": {Says: "a w", Set: `[vi.object] around_word = "a w"`, Does: None},
	} {
		if r := rows[name]; strings.Join(spelled(r), ",") != want.Says || r.Set != want.Set || r.Does != want.Does {
			t.Errorf("%s is shown as %q, %q, %d", name, spelled(r), r.Set, r.Does)
		}
	}
	if says := rows["program.lock"].Says; says != "run a b" {
		t.Errorf("a program is said to %q", says)
	}
	// nested, a chord that does not count is no key; and with the shell's own keys none of a line's is there
	plain := Default()
	for _, of := range plain.Tables(false, 0) {
		if strings.HasPrefix(of.Name, "vi.") || strings.HasPrefix(of.Name, "line.") {
			t.Errorf("%s is shown, with no line edited here", of.Name)
		}
		if i := slices.IndexFunc(of.Rows, func(r Binding) bool { return r.Name == "tab.next" }); i >= 0 && strings.Join(spelled(of.Rows[i]), ",") != "` n" {
			t.Errorf("nested, tab.next has %q", spelled(of.Rows[i]))
		}
	}
}
