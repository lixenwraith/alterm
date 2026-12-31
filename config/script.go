package config

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/lua"
	"github.com/lixenwraith/toml"
)

// Script is the script beside a settings file as it ran, and what a function of its runs as it is called
type Script struct {
	Name string // its file's
	ran  *lua.Script
	may  func(c Command) error // why it may not run one now, nil at any other time
	runs []Command
	cfg  *Config
	keys map[string]bool // the names whose keys it has
}

// Func is a function of a script's in a setting's place
type Func struct {
	s   *Script
	key string
	f   *lua.Func
}

// ScriptError is why a script is not read, or a function of its gave nothing that its setting takes
type ScriptError struct {
	Name string // its file's
	Key  string // the function's setting, "" for the script
	Line int    // 0 for none known
	Err  error
}

func (e *ScriptError) Unwrap() error { return e.Err }

func (e *ScriptError) Error() string {
	at, key := "", ""
	if e.Line > 0 {
		at = fmt.Sprintf(", line %d", e.Line)
	}
	if e.Key != "" {
		key = e.Key + ": "
	}
	if errors.Is(e.Err, lua.ErrNone) {
		return fmt.Sprintf("%s is there and not read: %v", e.Name, e.Err)
	}
	return fmt.Sprintf("%s%s: %s%v", e.Name, at, key, e.Err)
}

// servers are the settings that the server goes by, which reads no script
var servers = [...]toml.Key{{"session", "shell"}, {"session", "history"}, {"clipboard", "program_copy"}, {"clipboard", "program_paste"}, {"restore"}, {"features", "sessions"}}

// serversIn is the first of those that is in what a script gives a key, "" for none
func serversIn(key toml.Key, is any) string {
	for _, k := range servers {
		n := min(len(k), len(key))
		if !slices.Equal(k[:n], key[:n]) {
			continue
		}
		in, table := is.(map[string]any)
		if n == len(k) {
			return key.String()
		} else if table && held(in, k[n:]) != nil {
			return k.String()
		}
	}
	return ""
}

// runsMost bounds the commands that one call of a function runs
const runsMost = 64

// settableAt is a setting that a function may stand in: what does there until it gives something, nil for what stands
// without the script, and where the Config has it, of a list's by its place there
type settableAt struct {
	stands any
	of     func(cfg *Config, i int) **Func
}

// settable are those by their keys, with no number of a list's and no name of a program's
var settable = map[string]settableAt{
	"panes.ground":           {nil, func(cfg *Config, _ int) **Func { return &cfg.Panes.GroundBy }},
	"panes.ground_unfocused": {nil, func(cfg *Config, _ int) **Func { return &cfg.Panes.UnfocusedBy }},
	"cursor.color":           {nil, func(cfg *Config, _ int) **Func { return &cfg.Cursor.ColorBy }},
	"cursor.block.color":     {nil, func(cfg *Config, _ int) **Func { return &cfg.Cursor.Block.By }},
	"cursor.underline.color": {nil, func(cfg *Config, _ int) **Func { return &cfg.Cursor.Underline.By }},
	"cursor.bar.color":       {nil, func(cfg *Config, _ int) **Func { return &cfg.Cursor.Bar.By }},
	"strip.left[].text":      {"", func(cfg *Config, i int) **Func { return &cfg.Strip.Left[i].TextBy }},
	"strip.left[].style":     {"", func(cfg *Config, i int) **Func { return &cfg.Strip.Left[i].StyleBy }},
	"strip.right[].text":     {"", func(cfg *Config, i int) **Func { return &cfg.Strip.Right[i].TextBy }},
	"strip.right[].style":    {"", func(cfg *Config, i int) **Func { return &cfg.Strip.Right[i].StyleBy }},
	"programs[].run":         {[]any{"lua"}, func(cfg *Config, i int) **Func { return &cfg.Programs[i].By }},
	"on.back":                {nil, func(cfg *Config, _ int) **Func { return &cfg.On.Back.By }},
	"on.focus":               {nil, func(cfg *Config, _ int) **Func { return &cfg.On.Focus.By }},
	"on.ended":               {nil, func(cfg *Config, _ int) **Func { return &cfg.On.Ended.By }},
}

// beside is the script of a settings file, "" for that of none
func beside(file string) string {
	if file == "" {
		return ""
	}
	return strings.TrimSuffix(file, filepath.Ext(file)) + ".lua"
}

// Scripted is cfg with the settings of the script beside its file over it, which has the file's name with .lua at its
// end, or cfg itself where there is none. What is wrong is a *ScriptError.
func (cfg *Config) Scripted() (Config, error) { return cfg.scriptedOver(nil) }

// scriptedOver is that over a text in the place of what the file holds, nil for that
func (cfg *Config) scriptedOver(data []byte) (Config, error) {
	file := cmp.Or(cfg.File, Path())
	path := beside(file)
	if file == "" || path == file {
		return *cfg, nil
	}
	name := filepath.Base(path)
	src, err := regular(path)
	if errors.Is(err, fs.ErrNotExist) {
		return *cfg, nil
	} else if info, lost := os.Stat(path); cfg.Here && lost == nil && !trusted(info) {
		return *cfg, nil
	}
	if err == nil && data == nil && cfg.File != "" {
		data, err = os.ReadFile(cfg.File)
	}
	if err != nil {
		return Config{}, &ScriptError{Name: name, Err: err}
	}
	over, err := scripted(data, string(src), name, onWindows)
	if err != nil {
		return Config{}, err
	}
	over.File, over.Here = cfg.File, cfg.Here
	return over, nil
}

// regular is what a file holds, where it is one: a read of a pipe might never end
func regular(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err == nil && !info.Mode().IsRegular() {
		err = &fs.PathError{Op: "read", Path: path, Err: errors.New("it is no file")}
	}
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// scripted is the settings of data, a settings file's, with those of a script over them: read as a file that has both is
func scripted(data []byte, src, name string, windows bool) (cfg Config, err error) {
	own, err := toml.NewParser([]byte(shipped(windows))).Parse()
	if err != nil {
		panic("config: alterm.toml.default is refused: " + err.Error())
	}
	file, err := toml.NewParser(data).Parse()
	if err != nil {
		return cfg, &ScriptError{Name: name, Err: err}
	}
	s := &Script{Name: name}
	s.ran, err = lua.Run(src, over(own, file), lua.Options{Global: "alterm", Calls: map[string]func([]any) error{"run": s.run}})
	if err != nil {
		return cfg, s.wrong("", err)
	}
	defer func() {
		if err != nil {
			s.ran.Close()
		}
	}()
	set, by := map[string]any{}, []standing(nil)
	for _, v := range s.ran.Values() {
		key := toml.Key(v.Path).String()
		if key := serversIn(v.Path, v.Is); key != "" {
			return cfg, &ScriptError{name, "", v.Line, fmt.Errorf("%s: it is the server's, which reads the settings file alone", key)}
		}
		at := standing{key: key, in: key}
		if v.Path[0] == "programs" && len(v.Path) > 1 {
			at.in, at.program = strings.Join(append([]string{"programs[]"}, v.Path[2:]...), "."), v.Path[1]
		}
		is, gone, why := s.stood(at, v.Is, &by)
		if why != nil {
			return cfg, &ScriptError{name, "", v.Line, why}
		}
		if !gone {
			in := set
			for _, name := range v.Path[:len(v.Path)-1] {
				next, ok := in[name].(map[string]any)
				if !ok {
					next = map[string]any{}
					in[name] = next
				}
				in = next
			}
			in[v.Path[len(v.Path)-1]] = is
		}
	}
	both, err := toml.Marshal(over(file, set))
	if err != nil {
		return cfg, &ScriptError{Name: name, Err: err}
	}
	r, err := take(both, windows, ahead(set))
	if err = r.refused(err); err != nil {
		f, ok := err.(faults)
		if !ok {
			return cfg, &ScriptError{Name: name, Err: err}
		}
		line := cmp.Or(s.ran.Line(f[0].key), s.ran.Line(f[0].beside))
		return cfg, &ScriptError{name, "", line, errors.New(f[0].why)}
	}
	cfg = r.cfg
	for _, at := range by {
		if at.program != "" {
			at.i = slices.IndexFunc(cfg.Programs, func(p Program) bool { return p.Name == at.program })
		}
		*settable[at.in].of(&cfg, at.i) = at.f
	}
	for _, d := range [...]struct {
		d   *Drawn
		own string
	}{{&cfg.Cursor.Block, r.file.Cursor.Block.Color}, {&cfg.Cursor.Underline, r.file.Cursor.Underline.Color}, {&cfg.Cursor.Bar, r.file.Cursor.Bar.Color}} {
		if d.d.By == nil && d.own == "" {
			d.d.By = cfg.Cursor.ColorBy
		}
	}
	for _, d := range [...]*Does{&cfg.On.Back, &cfg.On.Focus, &cfg.On.Ended} {
		if c := d.Command; d.By == nil && c >= Commands && cfg.Programs[c-Commands].By != nil { // which runs less so than by its key
			d.By = cfg.Programs[c-Commands].By
		}
	}
	s.keys = map[string]bool{}
	for i, names := range ahead(set) {
		for name := range names {
			if i >= len(tables) { // of a line's keys
				break
			}
			s.keys[named{table(i), name}.String()] = true
		}
	}
	if keys, _ := set["keys"].(map[string]any); keys["prefix"] != nil {
		s.keys[PrefixName] = true
	}
	cfg.Script, s.cfg = s, &cfg
	return cfg, nil
}

// standing is a function where the script has it: its key, that as settable have it, and of a list's or a program's which
type standing struct {
	key, in string
	i       int
	program string
	f       *Func
}

// stood is a value of the script's with what does in its functions' place, which it notes in by, or gone where that is
// what stands without it
func (s *Script) stood(at standing, v any, by *[]standing) (is any, gone bool, err error) {
	switch v := v.(type) {
	case *lua.Func:
		p, ok := settable[at.in]
		if !ok {
			return nil, false, fmt.Errorf("%s: it takes no function", at.key)
		}
		at.f = &Func{s, at.key, v}
		*by = append(*by, at)
		return p.stands, p.stands == nil, nil
	case []any:
		all := make([]any, len(v))
		for i := range v {
			in := standing{key: fmt.Sprintf("%s[%d]", at.key, i), in: at.in + "[]", i: i, program: at.program}
			if all[i], _, err = s.stood(in, v[i], by); err != nil {
				return nil, false, err
			}
		}
		return all, false, nil
	case map[string]any:
		all := map[string]any{}
		for name, of := range v {
			in := standing{key: at.key + "." + toml.Key{name}.String(), in: at.in + "." + name, i: at.i, program: at.program}
			is, gone, err := s.stood(in, of, by)
			if err != nil {
				return nil, false, err
			}
			if !gone {
				all[name] = is
			}
		}
		return all, false, nil
	}
	return v, false, nil
}

// over is a tree of settings with another's over it, name by name, both as they were
func over(under, set map[string]any) map[string]any {
	all := make(map[string]any, len(under)+len(set))
	for name, is := range under {
		all[name] = is
	}
	for name, is := range set {
		if in, ok := is.(map[string]any); ok {
			if was, ok := all[name].(map[string]any); ok {
				is = over(was, in)
			}
		}
		all[name] = is
	}
	return all
}

// ahead is the names that a tree has in each table of keys
func ahead(set map[string]any) (all [allTables]spelled) {
	for i := range all {
		in, _ := held(set, tableOf(i)).(map[string]any)
		all[i] = spelled{}
		for name := range in {
			all[i][name] = nil
		}
	}
	return all
}

// wrong is an error of the script's as a *ScriptError, of the function at key or of the script
func (s *Script) wrong(key string, err error) error {
	if f, ok := errors.AsType[*lua.Fault](err); ok {
		return &ScriptError{s.Name, key, f.Line, errors.New(f.Why)}
	}
	return &ScriptError{s.Name, key, 0, err}
}

// Close ends the script, whose functions give nothing from then on
func (s *Script) Close() {
	if s != nil {
		s.ran.Close()
	}
}

// Ended reports whether the script runs no more, as it was ended past a bound
func (s *Script) Ended() bool { return s.ran.Ended() }

// run is alterm.run: it has a command, or a program of the settings', be run once the function that is called is done
func (s *Script) run(args []any) error {
	if len(args) != 1 {
		return errors.New("alterm.run takes the name of a command")
	}
	name, _ := args[0].(string)
	if s.may == nil {
		return errors.New("alterm.run is for the function of a key or of what happens")
	}
	c, ok := s.cfg.command(name)
	switch {
	case !ok:
		return fmt.Errorf("%q %s", name, noCommand)
	case c >= Commands && s.cfg.Programs[c-Commands].By != nil:
		return fmt.Errorf("%s is a function itself", name)
	case len(s.runs) == runsMost:
		return fmt.Errorf("it runs more than %d commands", runsMost)
	}
	if err := s.may(c); err != nil {
		return err
	}
	s.runs = append(s.runs, c)
	return nil
}

// Runs calls a function of a key's, or with happened of what happens, which may run less, and is the commands it runs
func (f *Func) Runs(facts map[string]any, happened bool) ([]Command, error) {
	s := f.s
	s.runs, s.may = nil, func(c Command) error {
		if happened && slices.Contains(byHand[:], c) {
			return fmt.Errorf("%s is run by a key alone", s.cfg.name(c))
		}
		return nil
	}
	defer func() { s.may = nil }()
	if _, err := f.f.Call(facts); err != nil {
		return nil, s.wrong(f.key, err)
	}
	return s.runs, nil
}

// nextLeast and nextMost bound when a function is asked again
const nextLeast, nextMost = 16 * time.Millisecond, 24 * time.Hour

// gives calls f for its setting's value, nil for what stands without it, and is after how long to call it again, 0
// for as its facts change alone
func (f *Func) gives(facts map[string]any) (is any, next time.Duration, err error) {
	gave, err := f.f.Call(facts)
	if err != nil {
		return nil, 0, f.s.wrong(f.key, err)
	}
	if len(gave) > 1 && gave[1] != nil {
		ms := 0.0
		switch n := gave[1].(type) {
		case int64:
			ms = float64(n)
		case float64:
			ms = n
		}
		if !(ms >= float64(nextLeast/time.Millisecond) && ms <= float64(nextMost/time.Millisecond)) {
			return nil, 0, f.takes("its second value is no number of milliseconds from %d to %d", nextLeast/time.Millisecond, nextMost/time.Millisecond)
		}
		next = time.Duration(ms * float64(time.Millisecond))
	}
	if len(gave) > 0 {
		is = gave[0]
	}
	return is, next, nil
}

func (f *Func) takes(format string, v ...any) error {
	return &ScriptError{f.s.Name, f.key, 0, fmt.Errorf(format, v...)}
}

// Color is the color f gives, and whether it gives any: with none what stands without it does
func (f *Func) Color(facts map[string]any) (c Ink, set bool, next time.Duration, err error) {
	is, next, err := f.gives(facts)
	text, ok := is.(string)
	if is == nil || err != nil || ok && text == "" {
		return Ink{}, is != nil, next, err
	}
	if c.RGB, c.Set = parseColor(text); !c.Set {
		return Ink{}, false, 0, f.takes("it gives no color as \"#rrggbb\" is")
	}
	return c, true, next, nil
}

// Style is the style f gives, Plain for none
func (f *Func) Style(facts map[string]any) (style Style, next time.Duration, err error) {
	is, next, err := f.gives(facts)
	text, ok := is.(string)
	if is == nil || err != nil {
		return Plain, next, err
	}
	if style, ok2 := parseStyle(text); ok && ok2 {
		return style, next, nil
	}
	return Plain, 0, f.takes("it gives no style as \"bold #rrggbb on #rrggbb\" is, or a part of that")
}

// givenMost bounds the bytes of a text that a function gives
const givenMost = 1 << 10

// clean is a text as a cell may hold it, in one line and with no more of it than givenMost
func clean(text string) string {
	return strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) {
			return -1
		}
		return r
	}, text[:min(len(text), givenMost)])
}

// Text is the text f gives, "" for none, as it is: its braces are text, and no more of it is than a name may hold
func (f *Func) Text(facts map[string]any) (text string, next time.Duration, err error) {
	is, next, err := f.gives(facts)
	switch is := is.(type) {
	case string:
		text = clean(is)
	case int64, float64:
		text = fmt.Sprint(is)
	case nil:
	default:
		return "", 0, f.takes("it gives no text")
	}
	return text, next, err
}
