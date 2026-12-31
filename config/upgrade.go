package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	conf "github.com/lixenwraith/config"
	"github.com/lixenwraith/toml"
)

// Change is what Upgrade did at a key of a settings file, by its line there now, or where it is not there by the one it had
type Change struct {
	Line int
	Key  string
	Left bool // alterm has no setting for it, and it stays as it was
	Out  bool // nor for this, and the file written anew has it no more
	Less bool // added with less than its default keys, or none, as the file gives them to another
}

func (c Change) String() string {
	did := "added"
	switch {
	case c.Left:
		did = "left, which alterm has no setting for and refuses"
	case c.Out:
		did = "not taken along, which alterm has no setting for"
	case c.Less:
		did = "added, less what the file gives another"
	}
	return fmt.Sprintf("line %d: %s %s", c.Line, c.Key, did)
}

// Upgraded is what Upgrade did to a settings file
type Upgraded struct {
	File string
	Made bool   // there was none
	Was  string // the file it is kept in as it was, "" where it was not written anew
	Did  []Change
}

// Upgrade brings the settings file at path, or with "" the one Path names, up to this alterm's: each key it lacks is
// added, with its comment, and all else stays. Where there is none it is made, every key at its default, and one from
// before v0.50.0 is written anew with the values it has. With dry nothing is written. A file refused for more than keys
// unknown stays as it is, and so does one that would read as other settings.
func Upgrade(path string, dry bool) (up Upgraded, err error) {
	if path = cmp.Or(path, Path()); path == "" {
		return up, errors.New("settings: there is no directory for them: -config names a file")
	}
	if path, err = filepath.Abs(path); err != nil {
		return up, fmt.Errorf("settings: %w", err)
	}
	edit := func(was []byte) (is []byte, err error) {
		up = Upgraded{File: path, Made: was == nil}
		if up.Made {
			return []byte(shipped(onWindows)), nil
		}
		tree, err := toml.NewParser(was).Parse()
		switch {
		case err != nil:
			return nil, unparsed(was, err)
		case ofOlder(tree) == nil:
			is, up.Did, err = upgrade(was, tree, onWindows)
			return is, err
		}
		if is, up.Did, err = anew(was, tree, onWindows); err != nil {
			return nil, err
		}
		up.Was = path + ".old"
		return is, keep(up.Was, was, dry)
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
		return Upgraded{File: path}, fmt.Errorf("settings %s: %w", path, err)
	}
	return up, nil
}

// keep has a file of the user's alone hold data, where there is none with anything else in it; or with dry says whether
// it could
func keep(path string, data []byte, dry bool) error {
	switch is, err := os.ReadFile(path); {
	case err == nil && bytes.Equal(is, data):
		return nil
	case err == nil:
		return fmt.Errorf("it is to be kept as it is in %s, which has another: move that away", path)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	case dry:
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return cmp.Or(err, f.Close())
}

// upgrade is a settings file's text, whose tree is given, as Upgrade leaves it, on Windows or elsewhere, and what it did,
// line by line
func upgrade(was []byte, tree map[string]any, windows bool) (is []byte, did []Change, err error) {
	before, err := take(was, windows)
	if err == nil && len(before.faults) > 0 {
		err = before.faults
	}
	if err != nil {
		return nil, nil, inLines(was, err)
	}
	src, err := toml.ParseDocument([]byte(shipped(windows)))
	less, err := before.lessen(src, err)
	if err != nil {
		return nil, nil, err
	}
	doc, err := toml.ParseDocument(was)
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
	for _, key := range [...]toml.Key{{"programs"}, {"restore", "programs"}, {"keys", "program"}} { // a table of no key of its own is no key added
		if held(tree, key) == nil && at[key.String()].Line > 0 {
			added = append(added, key)
		}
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

// lessen has doc, alterm's own file, give each command that the one read does not name what it keeps of its default keys,
// and no more, and each default that yields to one of its values as none, where err is nil, and says which have less
func (r *reading) lessen(doc *toml.Document, err error) (less map[string]bool, _ error) {
	less = make(map[string]bool)
	bound := func(keys []string) int {
		return len(slices.DeleteFunc(slices.Clone(keys), func(s string) bool { return s == "" }))
	}
	for i := range allTables {
		for name, spelled := range r.kept(i) {
			own, there := r.own[i][name]
			if _, set := r.given[i][name]; err != nil || set || !there || bound(own) == bound(spelled) {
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
			err, less[key.String()] = doc.Set(key, v), true
		}
	}
	for _, key := range r.yields {
		if err == nil {
			err = doc.Set(key, "")
		}
	}
	return less, err
}

// held is the value tree has at key, nil for none
func held(tree map[string]any, key toml.Key) any {
	for _, k := range key[:len(key)-1] {
		tree, _ = tree[k].(map[string]any)
	}
	return tree[key[len(key)-1]]
}
