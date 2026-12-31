// Package configtest has the settings that tests run with, so that none goes by what the defaults are
package configtest

import (
	_ "embed"
	"slices"
	"strings"

	"github.com/lixenwraith/toml"
)

//go:embed plain.toml
var plain string

// Over is a settings file that has text's settings and the plain ones under them, as a file has its own over the
// defaults: a plain key that text has for something else is left out. A text that does not parse is it as it is.
func Over(text string) string {
	set, err := toml.NewParser([]byte(text)).Parse()
	under, wrong := toml.NewParser([]byte(plain)).Parse()
	if err != nil || wrong != nil {
		return text
	}
	taken := map[string]bool{}
	pressed(set, func(of map[string]any, name string, keys []string) {
		for _, k := range keys {
			taken[k] = true
		}
	})
	if keys, _ := set["keys"].(map[string]any); keys["prefix"] != nil {
		prefix, _ := keys["prefix"].(string)
		taken[prefix], taken["prefix "+prefix] = true, true
	}
	pressed(under, func(of map[string]any, name string, keys []string) {
		of[name] = slices.DeleteFunc(keys, func(k string) bool { return taken[k] })
	})
	is, err := toml.Marshal(laid(under, set))
	if err != nil {
		return text
	}
	return string(is)
}

// pressed has do take each command's keys in the tables of those behind the prefix or alone
func pressed(tree map[string]any, do func(of map[string]any, name string, keys []string)) {
	tables, _ := tree["keys"].(map[string]any)
	for table, of := range tables {
		of, _ := of.(map[string]any)
		if strings.Contains(" list text select ", " "+table+" ") {
			continue
		}
		for name, v := range of {
			switch v := v.(type) {
			case string:
				do(of, name, []string{v})
			case []any:
				keys := make([]string, len(v))
				for i := range v {
					keys[i], _ = v[i].(string)
				}
				do(of, name, keys)
			}
		}
	}
}

// laid is under with what over has laid over it
func laid(under, over map[string]any) map[string]any {
	for name, v := range over {
		in, table := v.(map[string]any)
		if was, there := under[name].(map[string]any); table && there {
			v = laid(was, in)
		}
		under[name] = v
	}
	return under
}
