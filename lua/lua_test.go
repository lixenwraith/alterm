package lua

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// some is settings for a script to set
var some = map[string]any{"text_size": int64(24), "prefix": "ctrl_b", "ratio": 0.5, "dim": false,
	"cursor":   map[string]any{"color": "", "time": int64(5), "bar": map[string]any{"as": "", "color": ""}},
	"programs": map[string]any{}, "strip": map[string]any{"right": []any{}, "left": []any{map[string]any{"text": "a"}}},
	"bindings": map[string]any{"new": "c"}, "select": map[string]any{"left": "h"}}

// options are of a script that runs to its end, or that its own time ends: the clock's is long, as a machine with more to do
// has that go on meanwhile
func options() Options {
	return Options{Global: "alterm", Calls: map[string]func([]any) error{"run": func([]any) error { return nil }}, Bounds: Bounds{Bytes: Own.Bytes, Time: time.Minute, Work: 100 * time.Millisecond}}
}

// hasty are of one that may have to be ended by force
func hasty() Options {
	o := options()
	o.Bounds.Time = 200 * time.Millisecond
	return o
}

// needsLua skips a test where the machine has no Lua
func needsLua(t testing.TB) {
	if _, err := Find(); err != nil {
		t.Skip(err)
	}
}

// slack is what a machine with more to do takes beside a script's time
const slack = 10 * time.Second

// inTime runs f and fails where it is not back in the time that the options leave a script
func inTime(t testing.TB, src string, f func()) {
	start := time.Now()
	f()
	if took := time.Since(start); took > hasty().Bounds.Time+slack {
		t.Errorf("it is back after %v: %.200s", took, src)
	}
}

// gone reports whether the process of a script that is over is gone
func gone(s *Script) bool {
	_, err := os.Stat(fmt.Sprintf("/proc/%d", s.child.Process.Pid))
	return err != nil
}

// harm is scripts that never end or never stop growing, by what each does so with
var harm = map[string]string{
	"loop":               `while true do end`,
	"goto":               `::a:: goto a`,
	"pcall":              `while true do pcall(function() while true do end end) end`,
	"handler":            `while true do xpcall(error, function() while true do end end) end`,
	"error in handler":   `local function h() error("x") end while true do xpcall(h, h) end`,
	"error deep":         `local function f(n) if n == 0 then error("x") end return 1 + f(n - 1) end while true do pcall(f, 9000) end`,
	"close":              `local x <close> = setmetatable({}, {__close = function() while true do end end}) error("x")`,
	"closes":             `local function f(n) local x <close> = setmetatable({}, {__close = function() while true do end end}) if n > 0 then f(n - 1) end while true do end end f(150)`,
	"collected":          `setmetatable({}, {__gc = function() while true do end end}) while true do local x = {} end`,
	"sort":               `table.sort({3, 2, 1}, function() while true do end end)`,
	"text doubled":       `local s = "x" while true do s = s .. s end`,
	"text by gsub":       `string.gsub(string.rep("a", 1e6), "a", string.rep("b", 1e4))`,
	"text doubled again": `while true do pcall(function() local s = "x" while true do s = s .. s end end) end`,
	"list":               `local t = {} for i = 1, 1e12 do t[i] = i end`,
	"names":              `local t = {} for i = 1, 1e12 do t["k" .. i] = i end`,
	"tables":             `local t = {} while true do t = {t} end`,
	"tail calls":         `local function f(...) return f(1, 2, 3, ...) end f()`,
	"recursion in pcall": `local function f() pcall(f) pcall(f) end f()`,
	"pattern lazy":       `string.find(string.rep("a", 3000), string.rep("a-", 12) .. "b")`,
	"pattern greedy":     `string.find(string.rep("a", 400), string.rep("a*", 9) .. "b")`,
	"concat of nothing":  `table.concat(setmetatable({}, {__index = function() return "" end}), "", 1, 1 << 62)`,
	"move":               `table.move({}, 1, 1 << 62, 2)`,
	"insert of no end":   `table.insert(setmetatable({}, {__len = function() return 1 << 62 end}), 1, 1)`,
	"ipairs":             `for _ in ipairs(setmetatable({}, {__index = function() return 1 end})) do end`,
	"digits":             `local a = string.rep("1", 7e6) while true do local x = a + 0 end`,
	"bytes":              `local s = string.rep("a", 9e5) while true do pcall(string.byte, s, 1, -1) end`,
	"runes":              `local s = string.rep("a", 7e6) while true do utf8.len(s) end`,
	"settings":           `while true do cursor.color = "a" end`,
	"settings of any":    `for i = 1, 1e12 do programs["p" .. i] = "a" end`,
	"setting wide":       `local a = {} for i = 1, 200 do a[i] = 1 end for i = 1, 20 do local b = {} for j = 1, 200 do b[j] = a end a = b end while true do pcall(function() cursor.color = a end) end`,
	"setting read":       `strip.right = {1, 2, 3} while true do local x = strip.right[1] end`,
	"calls":              `while true do alterm.run("a") end`,
}

// odd is scripts that Lua refuses, or that mean to be let in where they are not
var odd = []string{
	`local function f() f() return 1 end f()`, `local t = {} setmetatable(t, {__index = t}) return t.a`, `error({})`, `error()`, `local s = string.rep("x", 1 << 40)`, `error(string.rep("a", 1e6))`,
	`local t = {} t[1] = t cursor.color = t`, `cursor[string.rep("a", 1e6)] = 1`, `alterm.run(string.rep("a", 1e6))`, `cursor[1] = 1`, `cursor[nil] = 1`,
	`getmetatable("").__index = function() return error end`, `string.format = nil table.concat = nil next = 1`, `_ENV = {} x = 1`, `cursor.color = 0/0`, `cursor.time = 1/0`,
	`local x = ` + strings.Repeat("(", 30000), strings.Repeat("goto a ", 90000) + "::a::", strings.Repeat("a", sourceMost+1), "\x1bLua", "\x00", "\xff", "-- \xff",
}

// A script that never ends, or never stops growing, is ended past a bound as it is read and in a function of its, and
// once it is over there is no process of its
func TestARunawayIsEnded(t *testing.T) {
	needsLua(t)
	for _, name := range slices.Sorted(maps.Keys(harm)) {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var err error
			inTime(t, name, func() { _, err = Run(harm[name], some, hasty()) })
			if f, ok := err.(*Fault); !ok || !f.Over {
				t.Errorf("it is no runaway: %v", err)
			}
			s, err := Run("cursor.color = function() "+harm[name]+" end", some, options())
			if err != nil {
				t.Fatal(err)
			}
			does := s.Values()[0].Is.(*Func)
			s.bounds = hasty().Bounds
			inTime(t, name, func() { _, err = does.Call(nil) })
			if f, ok := err.(*Fault); !ok || !f.Over {
				t.Errorf("in a function it is no runaway: %v", err)
			}
			if s.Close(); !gone(s) {
				t.Error("its Lua is there still")
			}
		})
	}
}

// Whatever a script is, who runs it has it back in its time, and what it set has its line
func FuzzAnyScriptEnds(f *testing.F) {
	needsLua(f)
	for _, src := range slices.Concat(slices.Sorted(maps.Values(harm)), odd) {
		f.Add(src)
	}
	f.Add("cursor.color = function(p) return p.host, 5 end strip.right = {{text = 'a'}, {text = strip.left[1].text}} text_size = text_size + 4 select.left = 'x'")
	f.Fuzz(func(t *testing.T, src string) {
		inTime(t, src, func() {
			s, err := Run(src, some, hasty())
			if err != nil {
				if _, ok := err.(*Fault); !ok || strings.ContainsAny(err.Error(), "\n\x1b") || len(err.Error()) > 2*saysMost {
					t.Errorf("%q: %q", src, err)
				}
				return
			}
			defer s.Close()
			for _, v := range s.Values() {
				if v.Line < 1 || v.Line > strings.Count(src, "\n")+1 {
					t.Errorf("%q: %v is of line %d", src, v.Path, v.Line)
				}
				if f, ok := v.Is.(*Func); ok {
					f.Call(map[string]any{"host": "db1", "cols": 80})
					break
				}
			}
		})
	})
}

// Of all that a script can come by, by any way through what it has, no function is one that reaches the machine, runs
// a text as code or sees into another function
func TestAScriptReachesNothing(t *testing.T) {
	needsLua(t)
	o, found := options(), []string{}
	o.Calls["run"] = func(args []any) error { found = append(found, args[0].(string)); return nil }
	s, err := Run(`local seen = {}
local function walk(v, name)
	if type(v) == "string" then v = getmetatable(v) name = name .. "'s meta" end
	if type(v) ~= "table" and type(v) ~= "function" or seen[v] then return end
	seen[v] = true
	if type(v) == "function" then alterm.run(name) return end
	for k, e in next, v do walk(e, name .. "." .. tostring(k)) end
	walk(getmetatable(v), name .. "'s meta")
end
for _, v in ipairs({_ENV, "", alterm, cursor, strip.left, assert, error, getmetatable, ipairs, math, next, pairs, pcall, rawequal, rawget, rawlen, rawset,
	select, setmetatable, string, table, tonumber, tostring, type, utf8, xpcall}) do walk(v, "it") end`, some, o)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if len(found) < 60 {
		t.Errorf("it came by %d functions alone: %q", len(found), found)
	}
	for _, name := range found {
		for _, no := range []string{"dump", "load", "execute", "popen", "open", "getinfo", "sethook", "require", "exit", "getenv"} {
			if strings.HasSuffix(name, "."+no) {
				t.Errorf("it came by %s", name)
			}
		}
	}
}

// A script's settings are those of its tree, each by its path, and an empty table of its is what stands there
func TestValues(t *testing.T) {
	needsLua(t)
	s, err := Run(`text_size = text_size / 2
ratio = 1
cursor.bar = { as = "block" }
cursor = { color = "#ff8800", time = 7 }
programs.work = { run = { "a", "b" } }
programs.work.place = "tab"
programs["a.b"] = {}
bindings = { new = {}, work = "W" }
strip.right = { strip.left[1], { text = "b", on = true } }
select.left = "x"
prefix = "a" prefix = "b"
local n = 0 for name, is in pairs(cursor) do n = n + 1 end
assert(n == 3 and #strip.right == 2 and strip.right[1].text == "a" and cursor.bar.as == "block" and cursor.time == 7)`, some, options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	want := []Value{{[]string{"bindings", "new"}, []any{}, 8}, {[]string{"bindings", "work"}, "W", 8},
		{[]string{"cursor", "bar", "as"}, "block", 3}, {[]string{"cursor", "color"}, "#ff8800", 4}, {[]string{"cursor", "time"}, int64(7), 4},
		{[]string{"prefix"}, "b", 11}, {[]string{"programs", "a.b"}, []any{}, 7},
		{[]string{"programs", "work"}, map[string]any{"run": []any{"a", "b"}, "place": "tab"}, 5}, {[]string{"ratio"}, int64(1), 2},
		{[]string{"select", "left"}, "x", 10},
		{[]string{"strip", "right"}, []any{map[string]any{"text": "a"}, map[string]any{"text": "b", "on": true}}, 9}, {[]string{"text_size"}, int64(12), 1}}
	if got := s.Values(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %v\nwant %v", got, want)
	}
	for path, line := range map[string]int{"strip.right[1].text": 9, "programs.work.place": 6, "programs.work.run": 5, `programs."a.b".run`: 7, "strip.left": 0, "cursor.find": 0, "text_size": 1} {
		if got := s.Line(path); got != line {
			t.Errorf("%s is of line %d, not %d", path, got, line)
		}
	}
}

// What is wrong is told by its line, and in what
func TestFaults(t *testing.T) {
	needsLua(t)
	for src, want := range map[string]string{
		"\nx = = 1":                             `line 2: unexpected symbol near '='`,
		"\n\nlocal t t.x = 1":                   `line 3: attempt to index a nil value (local 't')`,
		"\nlocal x = colour":                    `line 2: colour is no setting`,
		"local x = cursor.colour":               `line 1: cursor.colour is no setting`,
		"\nprint(1)":                            `line 2: print is not there for a script`,
		"cursor.color = nil":                    `line 1: cursor.color: it is nil`,
		"cursor.bar = cursor":                   `line 1: cursor.bar: it is a table of the settings': name what is in it that is meant`,
		"\nstrip.left[1] = {}":                  `line 2: a list is set whole, and not by what is in it`,
		"\ntable.insert(strip.left, {})":        `line 2: a list is set whole, and not by what is in it`,
		"strip.left[1].text = 'b'":              `line 1: a list is set whole, and not by what is in it`,
		"rawset(cursor, 'color', 'b')":          `line 1: a setting is set by its name`,
		"strip.right = {{ text = '\\xff' }}":    `line 1: strip.right: [1]: text: it is no text, as its bytes are no UTF-8`,
		"strip.right = { 1, a = 2 }":            `line 1: strip.right: it is neither a list nor a table of names`,
		"local t = {} t[1] = t strip.right = t": `line 1: strip.right: its tables lie more than 32 deep, or in themselves`,
		"strip.right = {1} for i = 1, 20 do strip.right = {strip.right, strip.right} end": `line 1: strip.right: it holds more than any setting does`,
		"\nerror('a\\27[2Jb\\nc')":         `line 2: a[2Jbc`,
		"alterm.run(1)":                    `line 1: no such command`,
		"\nwhile true do end":              `line 2: it took too long`,
		"\nlocal s = string.rep('a', 1e9)": `it takes more than 64 MiB`,
	} {
		o := options()
		o.Calls["run"] = func(args []any) error { return fmt.Errorf("no such command") }
		if _, err := Run(src, some, o); err == nil || err.Error() != want {
			t.Errorf("%q: %v, not %s", src, err, want)
		}
	}
}

// A function has its facts, keeps what is its own from one call to the next, and gives values or what is wrong, which
// leaves the others as they are. One that is ended by force ends them all.
func TestFuncs(t *testing.T) {
	needsLua(t)
	s, err := Run(`local n = 0
strip.right = { { text = function(p) n = n + 1 return p.host .. n, 20 end } }
cursor.color = function(p) return p.no.such end
cursor.time = function() return end
cursor.bar = function() return function() end end
prefix = function() while true do end end
ratio = function() while true do pcall(function() while true do end end) end end`, some, options())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	does := map[string]*Func{}
	for _, v := range s.Values() {
		if list, ok := v.Is.([]any); ok {
			v.Is = list[0].(map[string]any)["text"]
		}
		does[strings.Join(v.Path, ".")] = v.Is.(*Func)
	}
	facts := map[string]any{"host": "db"}
	for _, c := range []struct {
		of   string
		gave []any
		err  string
	}{{"strip.right", []any{"db1", int64(20)}, ""}, {"cursor.color", nil, "line 3: attempt to index a nil value (field 'no')"}, {"cursor.time", nil, ""},
		{"cursor.bar", nil, "it gives no setting: it is a function"}, {"prefix", nil, "line 6: it took too long"}, {"strip.right", []any{"db2", int64(20)}, ""},
		{"ratio", nil, "it took too long"}, {"strip.right", nil, "it took too long"}} {
		if got, err := does[c.of].Call(facts); !slices.Equal(got, c.gave) || fmt.Sprint(err) != cmpOr(c.err) {
			t.Errorf("%s gives %v, %v", c.of, got, err)
		}
	}
	if !gone(s) {
		t.Error("its Lua is there still")
	}
}

func cmpOr(err string) string {
	if err == "" {
		return "<nil>"
	}
	return err
}

// Where there is no Lua, or an old one, that is said
func TestNoLua(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if _, err := Run("", some, options()); !errors.Is(err, ErrNone) {
		t.Error(err)
	}
	if err := os.WriteFile(dir+"/lua", []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := Run("", some, options()); err == nil || err.Error() != dir+"/lua is older than Lua 5.4" {
		t.Error(err)
	}
}

func BenchmarkRun(b *testing.B) {
	needsLua(b)
	b.ReportAllocs()
	for b.Loop() {
		s, err := Run("cursor.color = '#ff8800'", some, Options{})
		if err != nil {
			b.Fatal(err)
		}
		s.Close()
	}
}

func BenchmarkCall(b *testing.B) {
	needsLua(b)
	b.ReportAllocs()
	s, err := Run(`cursor.color = function(p) return p.still // 120 % 6 + 1, 120 end`, some, Options{})
	if err != nil {
		b.Fatal(err)
	}
	defer s.Close()
	does := s.Values()[0].Is.(*Func)
	facts := map[string]any{"program": "nvim", "title": "a", "dir": "/a", "host": "db1", "group": "main", "status": 0, "still": 250}
	for b.Loop() {
		if _, err := does.Call(facts); err != nil {
			b.Fatal(err)
		}
	}
}
