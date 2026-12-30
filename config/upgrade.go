package config

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"

	conf "github.com/lixenwraith/config"
	"github.com/lixenwraith/toml"
)

// writes is what a refusal says of a key that Upgrade renames
const writes = ", which alterm settings writes"

// renamed are the keys that have another name since, the last of each its own
var renamed = [...]struct{ from, to toml.Key }{
	{toml.Key{"strip"}, toml.Key{"strip", "row"}},
	{toml.Key{"bindings", "search_take"}, toml.Key{"bindings", "text_take"}},
	{toml.Key{"bindings", "search_leave"}, toml.Key{"bindings", "text_leave"}},
	{toml.Key{"bindings", "search_erase"}, toml.Key{"bindings", "text_erase"}},
	{toml.Key{"chords", "search_take"}, toml.Key{"chords", "text_take"}},
	{toml.Key{"chords", "search_leave"}, toml.Key{"chords", "text_leave"}},
	{toml.Key{"chords", "search_erase"}, toml.Key{"chords", "text_erase"}},
	{toml.Key{"line", "insert", "end"}, toml.Key{"line", "insert", "eof"}},
	{toml.Key{"line", "command", "end"}, toml.Key{"line", "command", "eof"}},
}

// now is what a refusal says beside of an unknown key, where it has another name since
func now(key string) string {
	for _, r := range renamed {
		if r.from.String() == key {
			return fmt.Sprintf(": it is %s now%s", r.to[len(r.to)-1], writes)
		}
	}
	return ""
}

// Change is what Upgrade did at a key of a settings file, by its line in the file as it is after
type Change struct {
	Line int
	Key  string // the one added, or the one there was
	To   string // the name it has now, "" for the same
	Left bool   // alterm has no setting for it, and it stays as it was
	Less bool   // added with less than its default keys, or none, as the file gives them to another
}

func (c Change) String() string {
	did := "added"
	switch {
	case c.To != "":
		did = "renamed, " + c.To + " now"
	case c.Left:
		did = "left, which alterm has no setting for and refuses"
	case c.Less:
		did = "added, less what the file gives another"
	}
	return fmt.Sprintf("line %d: %s %s", c.Line, c.Key, did)
}

// Upgrade brings the settings file at path, or with "" the one Path names, up to this alterm's:
// each key it lacks is added, with its comment, one with another name since has that, and all else
// stays. Where there is none it is made, every key at its default, and made is true. With dry
// nothing is written. A file refused for more than keys unknown stays as it is, and so does one
// that would read as other settings.
func Upgrade(path string, dry bool) (file string, made bool, did []Change, err error) {
	if path = cmp.Or(path, Path()); path == "" {
		return "", false, nil, errors.New("settings: there is no directory for them: -config names a file")
	}
	if path, err = filepath.Abs(path); err != nil {
		return "", false, nil, fmt.Errorf("settings: %w", err)
	}
	edit := func(was []byte) (is []byte, err error) {
		if made = was == nil; made {
			return []byte(shipped(onWindows)), nil
		}
		is, did, err = upgrade(was, onWindows)
		return is, err
	}
	store := conf.FileStore{Path: path}
	if !dry {
		err = conf.Update(store, edit)
	} else if was, lost := store.Load(); lost == nil || errors.Is(lost, conf.ErrConfigNotFound) {
		_, err = edit(was)
	} else {
		err = lost
	}
	if err != nil {
		return path, false, nil, fmt.Errorf("settings %s: %w", path, err)
	}
	return path, made, did, nil
}

// upgrade is a settings file's text as Upgrade leaves it, on Windows or elsewhere, and what it
// did, line by line
func upgrade(was []byte, windows bool) (is []byte, did []Change, err error) {
	tree, err := toml.NewParser(was).Parse()
	if err != nil {
		return nil, nil, unparsed(was, err)
	}
	is, did = rename(slices.Clone(was), tree)
	before, err := take(is, windows)
	if err == nil && len(before.faults) > 0 {
		err = before.faults
	}
	if err != nil {
		return nil, nil, inLines(is, err)
	}
	src, err := toml.ParseDocument([]byte(shipped(windows)))
	if err != nil {
		return nil, nil, err
	}
	less := make(map[string]bool)
	bound := func(keys []string) int {
		return len(slices.DeleteFunc(slices.Clone(keys), func(s string) bool { return s == "" }))
	}
	for i := range allTables { // what each name keeps of its keys, and no more
		for name, spelled := range before.kept(i) {
			own, there := before.own[i][name]
			if _, set := before.given[i][name]; set || !there || bound(own) == bound(spelled) {
				continue
			}
			var v any = spelled
			switch len(spelled) {
			case 0:
				v = ""
			case 1:
				v = spelled[0]
			}
			key := append(tableOf(i), name)
			if err := src.Set(key, v); err != nil {
				return nil, nil, err
			}
			less[key.String()] = true
		}
	}
	doc, err := toml.ParseDocument(is)
	if err != nil {
		return nil, nil, err
	}
	added, err := doc.Fill(src)
	if err != nil {
		return nil, nil, err
	}
	is = doc.Bytes()
	if after, err := take(is, windows); err != nil || len(after.faults) > 0 || !slices.Equal(after.unknown, before.unknown) || !reflect.DeepEqual(after.cfg, before.cfg) {
		return nil, nil, errors.New("with the keys it lacks it would read as other settings, and it is left as it was")
	}
	at := lines(is)
	for _, key := range [...]toml.Key{{"programs"}, {"restore", "programs"}} { // a table of no key of its own is no key added
		if held(tree, key) == nil && at[key.String()].Line > 0 {
			added = append(added, key)
		}
	}
	for i := range did {
		did[i].Line = at[did[i].To].Line
	}
	for _, key := range added {
		did = append(did, Change{Line: at[key.String()].Line, Key: key.String(), Less: less[key.String()]})
	}
	for _, f := range before.unknown {
		did = append(did, Change{Line: at[f.key].Line, Key: f.key, Left: true})
	}
	slices.SortStableFunc(did, func(a, b Change) int { return cmp.Compare(a.Line, b.Line) })
	return is, did, nil
}

// rename has each key of data, which reads as tree, by the name it has now, where the file does
// not have that too: its value and its comments stand as they did
func rename(data []byte, tree map[string]any) ([]byte, []Change) {
	var did []Change
	for _, r := range renamed {
		_, old := held(tree, r.from).(map[string]any)
		if v := held(tree, r.from); v == nil || old || held(tree, r.to) != nil {
			continue
		}
		at := lines(data)[r.from.String()]
		data = slices.Replace(data, at.Pos, at.End, []byte(r.to[len(r.from)-1:].String())...)
		did = append(did, Change{Key: r.from.String(), To: r.to.String()})
	}
	return data, did
}

// held is the value tree has at key, nil for none
func held(tree map[string]any, key toml.Key) any {
	for _, k := range key[:len(key)-1] {
		tree, _ = tree[k].(map[string]any)
	}
	return tree[key[len(key)-1]]
}
