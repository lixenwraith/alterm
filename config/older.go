package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lixenwraith/toml"
)

// move is a setting that lay elsewhere in a file from before v0.50.0, or had another name; table says that it is one of
// keys, and not a value. Upgrade writes such a file anew, and LoadRest alone reads it beside.
type move struct {
	from, to toml.Key
	table    bool
}

var moves = [...]move{
	{from: toml.Key{"frontend"}, to: toml.Key{"window", "frontend"}},
	{from: toml.Key{"maximized"}, to: toml.Key{"window", "maximized"}},
	{from: toml.Key{"vsync"}, to: toml.Key{"window", "vsync"}},
	{from: toml.Key{"text_size"}, to: toml.Key{"window", "text_size"}},
	{from: toml.Key{"zoom_modifier"}, to: toml.Key{"window", "zoom_modifier"}},
	{from: toml.Key{"fallback_fonts"}, to: toml.Key{"fonts", "fallback"}},
	{from: toml.Key{"system_fonts"}, to: toml.Key{"fonts", "system"}},
	{from: toml.Key{"pointer"}, to: toml.Key{"pointer", "nested"}},
	{from: toml.Key{"pointer_modifier"}, to: toml.Key{"pointer", "modifier"}},
	{from: toml.Key{"shell"}, to: toml.Key{"session", "shell"}},
	{from: toml.Key{"history"}, to: toml.Key{"session", "history"}},
	{from: toml.Key{"bell"}, to: toml.Key{"session", "bell"}},
	{from: toml.Key{"program_copy"}, to: toml.Key{"clipboard", "program_copy"}},
	{from: toml.Key{"program_paste"}, to: toml.Key{"clipboard", "program_paste"}},
	{from: toml.Key{"copies", "kept"}, to: toml.Key{"clipboard", "kept"}},
	{from: toml.Key{"copies", "bytes"}, to: toml.Key{"clipboard", "kept_bytes"}},
	{from: toml.Key{"prefix"}, to: toml.Key{"keys", "prefix"}},
	{from: toml.Key{"nested_chords"}, to: toml.Key{"keys", "nested"}},
	{from: toml.Key{"key_form"}, to: toml.Key{"keys", "nested_form"}},
	{from: toml.Key{"repeats"}, to: toml.Key{"keys", "repeats"}},
	{from: toml.Key{"repeat_time"}, to: toml.Key{"keys", "repeat_time"}},
	{from: toml.Key{"tap_time"}, to: toml.Key{"keys", "tap_time"}},
	{from: toml.Key{"select"}, to: toml.Key{"keys", "select"}, table: true},
	{from: toml.Key{"strip"}, to: toml.Key{"strip", "row"}},
	{from: toml.Key{"line", "insert", "end"}, to: toml.Key{"line", "insert", "eof"}},
	{from: toml.Key{"line", "command", "end"}, to: toml.Key{"line", "command", "eof"}},
}

// of is what a tree has there, nil for nothing
func (m *move) of(tree map[string]any) any {
	v := held(tree, m.from)
	if _, table := v.(map[string]any); table != m.table {
		return nil
	}
	return v
}

// pressedTables are the tables of commands' keys that it had: those behind the prefix, and those pressed alone
var pressedTables = [...]string{AfterPrefix: "bindings", Alone: "chords"}

// calls are the tables of [keys] with the commands that those had, each by its name now, and behind a colon the one it
// had where that is another
const calls = `
group     new:group_new name:group_name next:group_next prev:group_prev last:group_last find:group_find close:group_end
tab       new next prev last:tab_last name:tab_name close:tab_close move_next move_prev move_group
show      tab_1 tab_2 tab_3 tab_4 tab_5 tab_6 tab_7 tab_8 tab_9 tab_10
pane      split_right split_down focus_left focus_right focus_up focus_down fill sync close:kill
layout    border_left border_right border_up border_down swap_left swap_right swap_up swap_down rotate
layout    beside:layout_beside below:layout_below tiled:layout_tiled main:layout_main
send      tab_1:send_1 tab_2:send_2 tab_3:send_3 tab_4:send_4 tab_5:send_5 tab_6:send_6 tab_7:send_7 tab_8:send_8
send      tab_9:send_9 tab_10:send_10 next:send_next prev:send_prev new:send_new group:send_group
view      page_up page_down line_up line_down top live select search_back search_forth
shell     prompt_prev prompt_next failed_prev output_select output_copy command_select command_copy
clipboard copy paste paste_primary list:copy_list
window    zoom_in zoom_out zoom_reset fullscreen
alterm    list cursor_find reload detach
list      choose:list_choose leave:list_leave
text      take:text_take leave:text_leave erase:text_erase
text      take:search_take leave:search_leave erase:search_erase`

// stood are the default keys that those commands had then, each by its name now; any other had none
const stood = `
tab.new:                 prefix c, ctrl_shift_t
tab.next:                prefix n, ctrl_tab
tab.prev:                prefix p, ctrl_shift_tab
pane.close:              prefix &
view.page_up:            prefix page_up, shift_page_up
view.page_down:          prefix page_down, shift_page_down
view.line_up:            prefix up, ctrl_shift_up
view.line_down:          prefix down, ctrl_shift_down
view.top:                prefix home, shift_home
view.live:               prefix end, shift_end
view.select:             prefix [, prefix space, ctrl_shift_space
view.search_back:        prefix ?, ctrl_shift_f
view.search_forth:       prefix /
clipboard.copy:          prefix y, ctrl_shift_c
clipboard.paste:         prefix ], ctrl_shift_v
clipboard.paste_primary: prefix }, shift_insert
window.zoom_in:          prefix =, ctrl_=, ctrl_+
window.zoom_out:         prefix -, ctrl_-
window.zoom_reset:       prefix 0, ctrl_0
alterm.list:             prefix s
alterm.detach:           prefix d`

// stands are the default keys that a command had then, where those are pressed behind the prefix or alone, or as own has
// them: a list's, a text's, and the one that is another on Windows
func stands(as named, own *file) []string {
	if tables[as.in].at != AfterPrefix || as == commands[CommandFullscreen][0] {
		return (*own.keys()[as.in])[as.name]
	}
	_, keys, had := strings.Cut(stood, "\n"+as.String()+":")
	if !had {
		return nil
	}
	keys, _, _ = strings.Cut(keys, "\n")
	return strings.Split(strings.TrimSpace(keys), ", ")
}

// called is each of those by the name it had
func called() map[string]named {
	all := map[string]named{}
	for line := range strings.Lines(calls) {
		words := strings.Fields(line)
		for _, word := range words[min(1, len(words)):] {
			in := slices.IndexFunc(tables[:], func(t tabled) bool { return t.name == words[0] })
			is, was, _ := strings.Cut(word, ":")
			all[cmp.Or(was, is)] = named{table(in), is}
		}
	}
	return all
}

// ofOlder is the fault of a file whose tree has any of that form, nil for one that has not
func ofOlder(tree map[string]any) faults {
	says := func(key toml.Key, now string) faults {
		return faults{{key: key.String(), why: fmt.Sprintf("unknown key %q: alterm settings writes it as %s", key, now)}}
	}
	for i := range moves {
		if m := &moves[i]; m.of(tree) != nil {
			return says(m.from, m.to.String())
		}
	}
	for _, name := range pressedTables {
		if tree[name] != nil {
			return says(toml.Key{name}, "[keys] and its tables")
		}
	}
	return nil
}

// newer is the tree of such a file in the form of today. What it has for a command is now all that has: its keys there,
// and where one of the two tables does not name it those it has by default, less what the file gives another. What
// alterm has no setting for stays as it is.
func newer(was map[string]any, windows bool) map[string]any {
	now := cloned(was)
	for i := range moves {
		m := &moves[i]
		if v := m.of(now); v != nil {
			if drop(now, m.from); held(now, m.to) == nil {
				put(now, m.to, v)
			}
		}
	}
	programs, _ := now["programs"].(map[string]any)
	names := called()
	name := func(was any) any {
		s, _ := was.(string)
		if is, ok := names[s]; ok {
			return is.String()
		} else if programs[s] != nil {
			return named{inProgram, s}.String()
		}
		return was
	}
	for _, key := range [...]toml.Key{{"on", "back"}, {"on", "focus"}, {"on", "ended"}} {
		if v := held(now, key); v != nil {
			put(now, key, name(v))
		}
	}
	if all, ok := held(now, toml.Key{"keys", "repeats"}).([]any); ok {
		for i := range all {
			all[i] = name(all[i])
		}
	}

	own, _ := defaults(windows)
	prefix := own.Keys.Prefix
	if s, ok := held(now, toml.Key{"keys", "prefix"}).(string); ok {
		prefix = s
	}
	led, _ := ParseChord(prefix)
	var by [len(pressedTables)]map[string]any
	given, all := [len(pressedTables)]map[Chord]bool{{led: true}, {led: true}}, map[string]bool{}
	for at, table := range pressedTables {
		listed(now, table)
		by[at], _ = now[table].(map[string]any)
		for was, keys := range by[at] {
			keys, _ := keys.([]any)
			for all[was] = true; len(keys) > 0; keys = keys[1:] {
				s, _ := keys[0].(string)
				k, _ := ParseChord(s)
				for other := range given {
					if other == at || prefix == "" { // both are pressed alone
						given[other][k] = true
					}
				}
			}
		}
	}
	for _, was := range slices.Sorted(maps.Keys(all)) {
		as, ok := names[was]
		if !ok && programs[was] != nil {
			as, ok = named{inProgram, was}, true
		}
		if !ok {
			continue
		}
		pressed, stands := tables[as.in].at == AfterPrefix, stands(as, &own)
		keys, alone := []any{}, []any{}
		for at := range by {
			of, there := by[at][was].([]any)
			if delete(by[at], was); !there && pressed {
				for _, s := range stands {
					if k, place, _ := parsePressed(s, AfterPrefix); int(place) == at && !given[at][k] {
						of = append(of, k.String())
					}
				}
			}
			for _, k := range of {
				if s, ok := k.(string); ok && s == "" {
					continue
				} else if alone = append(alone, k); ok && pressed {
					k = spelledPressed(s, Place(at))
				}
				keys = append(keys, k)
			}
		}
		put(now, toml.Key{"keys", tables[as.in].name, as.name}, brief(keys))
		// Over a list, which has keys of its own now, those of these three were pressed too
		if over := map[string]string{"line_up": "up", "line_down": "down", "copy": "copy"}[was]; over != "" && fmt.Sprint(keys) != fmt.Sprint(stands) {
			put(now, toml.Key{"keys", "list", over}, brief(alone))
		}
	}
	for at, table := range pressedTables {
		if len(by[at]) == 0 {
			delete(now, table)
		}
	}
	return now
}

// brief is a list as a file has it: one alone as that, and none as ""
func brief(list []any) any {
	switch len(list) {
	case 0:
		return ""
	case 1:
		return list[0]
	}
	return list
}

// cloned is a tree of its own, but for what its lists hold
func cloned(tree map[string]any) map[string]any {
	is := maps.Clone(tree)
	for k, v := range is {
		switch v := v.(type) {
		case map[string]any:
			is[k] = cloned(v)
		case []any:
			is[k] = slices.Clone(v)
		}
	}
	return is
}

// put gives key of a tree a value, and drop takes it out, with each table that has nothing else
func put(tree map[string]any, key toml.Key, v any) {
	for _, k := range key[:len(key)-1] {
		in, ok := tree[k].(map[string]any)
		if !ok {
			in = map[string]any{}
			tree[k] = in
		}
		tree = in
	}
	tree[key[len(key)-1]] = v
}

func drop(tree map[string]any, key toml.Key) {
	if in, _ := tree[key[0]].(map[string]any); len(key) > 1 {
		if drop(in, key[1:]); len(in) > 0 {
			return
		}
	}
	delete(tree, key[0])
}

// eachSetting does with each setting of a tree, by its key: a value, what is in braces among them, and never a table
func eachSetting(tree map[string]any, do func(key toml.Key, v any)) {
	var of func(under toml.Key, tree map[string]any)
	of = func(under toml.Key, tree map[string]any) {
		for _, name := range slices.Sorted(maps.Keys(tree)) {
			key := append(slices.Clip(under), name)
			in, ok := tree[name].(map[string]any)
			if ok && (len(key) == 1 || key.String() == "restore.programs" || isTable(key)) {
				of(key, in)
			} else {
				do(key, tree[name])
			}
		}
	}
	of(nil, tree)
}

// anew is a file of that form, whose tree is given, in the form of today: this alterm's own file with each value of
// that one's, and what that had which is no setting
func anew(was []byte, tree map[string]any, windows bool) (is []byte, did []Change, err error) {
	now := newer(tree, windows)
	text, err := toml.Marshal(now)
	if err != nil {
		return nil, nil, err
	}
	before, err := take(text, windows)
	if err == nil && len(before.faults) > 0 {
		err = before.faults
	}
	if err != nil { // by its key of today, which is on no line yet
		return nil, nil, err
	}
	doc, err := toml.ParseDocument([]byte(shipped(windows)))
	if err != nil {
		return nil, nil, err
	}
	at := lines(was)
	eachSetting(now, func(key toml.Key, v any) {
		if slices.ContainsFunc(before.unknown, func(f fault) bool { return f.key == key.String() || strings.HasPrefix(key.String(), f.key+".") }) {
			had := olderKey(key, tree).String()
			did = append(did, Change{Line: at[had].Line, Key: had, Out: true})
		} else if err == nil {
			err = doc.Set(key, v)
		}
	})
	if _, err = before.lessen(doc, err); err != nil {
		return nil, nil, err
	}
	is = aligned(asWritten(doc, was, tree), []byte(shipped(windows)))
	if after, err := take(is, windows); err != nil || len(after.unknown)+len(after.faults) > 0 || !reflect.DeepEqual(after.cfg, before.cfg) {
		return nil, nil, errors.New("written anew it would read as other settings, and it is left as it was")
	}
	slices.SortStableFunc(did, func(a, b Change) int { return cmp.Compare(a.Line, b.Line) })
	return is, did, nil
}

// olderKey is the key that a setting of today's form had in the older one, whose tree is given
func olderKey(key toml.Key, tree map[string]any) toml.Key {
	for i := range moves {
		if m := &moves[i]; len(key) >= len(m.to) && slices.Equal(key[:len(m.to)], m.to) && m.of(tree) != nil && held(tree, key) == nil {
			return slices.Concat(m.from, key[len(m.to):])
		}
	}
	return key
}

// asWritten is doc with each value that the older file has too, whose tree is given, as that spells it: a list over its
// lines, with the comments in it
func asWritten(doc *toml.Document, older []byte, tree map[string]any) []byte {
	type edit struct {
		from, to int
		text     []byte
	}
	var edits []edit
	is, was := lines(doc.Bytes()), lines(older)
	eachSetting(doc.Tree(), func(key toml.Key, v any) {
		from := olderKey(key, tree)
		at, by := is[key.String()], was[from.String()]
		if at.to > 0 && by.to > 0 && reflect.DeepEqual(held(tree, from), v) {
			edits = append(edits, edit{at.from, at.to, bytes.ReplaceAll(older[by.from:by.to], []byte("\r\n"), []byte("\n"))})
		}
	})
	slices.SortFunc(edits, func(a, b edit) int { return b.from - a.from })
	data := slices.Clone(doc.Bytes())
	for _, e := range edits {
		data = slices.Replace(data, e.from, e.to, e.text...)
	}
	return data
}

// aligned is a settings file's data with the comment behind each setting in the column that it has in alterm's own file,
// or as near behind the value as it can be
func aligned(data, own []byte) []byte {
	// behind is where a value's line goes on with a comment, and the columns up to the value's end and the comment
	behind := func(data []byte, at spot) (from, col, to int) {
		for from = at.to; from < len(data) && data[from] == ' '; from++ {
		}
		if at.to == 0 || from == len(data) || data[from] != '#' {
			return 0, 0, 0
		}
		line := bytes.LastIndexByte(data[:at.to], '\n') + 1
		col = utf8.RuneCount(data[line:at.to])
		return from, col, col + from - at.to
	}
	is, was := lines(data), lines(own)
	for _, key := range slices.SortedFunc(maps.Keys(was), func(a, b string) int { return is[b].to - is[a].to }) {
		_, _, to := behind(own, was[key])
		if from, col, _ := behind(data, is[key]); from > 0 && to > 0 {
			data = slices.Replace(data, is[key].to, from, bytes.Repeat([]byte(" "), max(to-col, 1))...)
		}
	}
	return data
}
