// Package lua reads a program's settings from a script in Lua: its globals are the settings, by the names and the
// shapes that a tree of them has, as one parsed from TOML. What it sets comes back by its path, a function as one to
// call, and what is wrong by its line. The Lua is the machine's own, in a process that has two pipes and little
// memory, and is ended where it is not done in its time; host.lua is what a script finds there.
package lua

import (
	"bufio"
	"bytes"
	"cmp"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// Options are what a script has beside the settings, and what it is held to
type Options struct {
	Global string                            // the one global that is no setting, "" for none,
	Calls  map[string]func(args []any) error // whose functions these are: each is given what the script gives it, as a Value holds that
	Bounds Bounds                            // zero, Own
}

// Bounds are what a script may take: memory, for all that it keeps and the Lua it runs in, and time, for its run and
// for each call of a function of its. Nothing in it can keep it from being ended past that.
type Bounds struct {
	Bytes int64
	Time  time.Duration
	Work  time.Duration // of the processor's, past which it is refused at its line and goes on being there
}

// Own are the Bounds of Options that name none
var Own = Bounds{Bytes: 64 << 20, Time: time.Second, Work: time.Second / 2} // a machine with more to do takes the rest

// sourceMost bounds a script's text, in bytes, heardMost all that it says in a run or a call, and saysMost what a
// Fault has of its words
const (
	sourceMost = 1 << 20
	heardMost  = 4 << 20
	saysMost   = 200
)

// Value is what a script set at a path: a string, bool, int64, float64 or *Func, or a list ([]any) or a
// table (map[string]any) of such
type Value struct {
	Path []string
	Is   any
	Line int // of the statement that set it
}

// Script is one that ran to its end, and its Lua, which waits for a function of its to be called. All but Close is
// for one goroutine at a time.
type Script struct {
	bounds Bounds
	base   map[string]any
	set    node // what it set
	calls  map[string]func(args []any) error
	child  *exec.Cmd
	in     *os.File // what that reads,
	out    *os.File // and what it says
	heard  *bufio.Reader
	ended  *Fault // why it runs no more
	close  func()
}

// node is what a script set at a path, a table's names each by itself, and the line that did
type node struct {
	is    any
	names map[string]*node
	line  int
}

// Func is a function that a script set
type Func struct {
	s *Script
	n int64 // its number there
}

// Fault is what is wrong in a script, on a line of it, 0 for none that is known
type Fault struct {
	Line int
	Why  string
	Over bool // it went past a bound
}

func (f *Fault) Error() string {
	if f.Line > 0 {
		return fmt.Sprintf("line %d: %s", f.Line, f.Why)
	}
	return f.Why
}

//go:embed host.lua
var host string

// boot has a Lua run what it reads first, but one that is too old, which ends with a status of its own, as host.lua does
// once it has gone on four times as long as it may
const (
	boot            = `if _VERSION < "Lua 5.4" then os.exit(3) end load(io.read((io.read("n", 1))), "=host")()`
	tooOld, tooLate = 3, 4
)

// names are those that systems give a Lua that will do
var names = [...]string{"lua5.4", "lua54", "lua5.5", "lua55", "lua"}

// ErrNone is of a machine with no Lua, by which a script is no fault of its own
var ErrNone = errors.New("Lua 5.4 or later is not installed")

// Find is the machine's Lua, by its path
func Find() (string, error) {
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", ErrNone
}

// Run runs a script over a tree of settings as they stand without it, which is only read: each table is a
// map[string]any, one with nothing in it a table of any names. What is wrong is a *Fault, or ErrNone.
func Run(src string, tree map[string]any, o Options) (*Script, error) {
	if o.Bounds == (Bounds{}) {
		o.Bounds = Own
	}
	if len(src) > sourceMost {
		return nil, &Fault{Why: fmt.Sprintf("it has %d bytes, more than %d", len(src), sourceMost)}
	}
	s := &Script{bounds: o.Bounds, base: tree, calls: o.Calls}
	path, err := Find()
	if err == nil {
		err = s.start(path)
	}
	if err == ErrNone {
		return nil, err
	} else if err != nil {
		return nil, &Fault{Why: err.Error()}
	}
	calls := []any{}
	for name := range o.Calls {
		calls = append(calls, name)
	}
	b := encode(encode(encode(encode(encode(nil, o.Bounds.Work.Seconds()), tree), o.Global), calls), src)
	if _, err := s.ask(fmt.Appendf(nil, "%d\n%s%d\n%s", len(host), host, len(b), b)); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// start starts the Lua at path with no more of the program's than its two pipes
func (s *Script) start(path string) error {
	if s.child = command(path, s.bounds.Bytes); s.child == nil {
		return errors.New("no script is run on this system yet")
	}
	theirs, in, err := os.Pipe()
	if err != nil {
		return err
	}
	out, said, err := os.Pipe()
	if err != nil {
		return errors.Join(err, theirs.Close(), in.Close())
	}
	s.child.Env, s.child.Stdin, s.child.Stdout = []string{}, theirs, said
	err = s.child.Start()
	s.in, s.out, s.heard = in, out, bufio.NewReader(out)
	s.close = sync.OnceFunc(func() {
		if err == nil {
			s.child.Process.Kill()
			s.child.Wait()
		}
		in.Close()
		out.Close()
	})
	theirs.Close()
	said.Close()
	if err != nil {
		s.close()
	}
	return err
}

// Ended reports whether the script was ended past a bound, and no function of its is called any more
func (s *Script) Ended() bool { return s.ended != nil }

// Close ends the script, whatever it does
func (s *Script) Close() { s.close() }

// Call calls f with facts, a table of strings, bools, numbers and more such tables, and gives what it gives, as a
// Value holds that, a nil for Lua's. What is wrong is a *Fault.
func (f *Func) Call(facts map[string]any) ([]any, error) {
	b := encode(encode(nil, f), facts)
	return f.s.ask(append(fmt.Appendf(nil, "%d\n", len(b)), b...))
}

// ask gives the child a message, does what it asks until it answers, and ends it where it has not in its time
func (s *Script) ask(message []byte) ([]any, error) {
	if s.ended != nil {
		return nil, s.ended
	}
	till, room := time.Now().Add(s.bounds.Time), heardMost
	s.in.SetWriteDeadline(till)
	s.out.SetReadDeadline(till)
	_, err := s.in.Write(message)
	for err == nil {
		var kind byte
		var m []any
		if kind, m, err = s.hear(&room); err != nil {
			break
		}
		switch path, line, is, why := said(m); {
		case kind == 'S' && path != nil:
			was, _ := held(s.base, path)
			s.put(path, fit(is, was), was, line)
		case kind == 'C' && s.calls[why] != nil:
			b := encode(nil, nil)
			if err := s.calls[why](m[1:]); err != nil {
				b = encode(nil, says(err.Error()))
			}
			_, err = s.in.Write(append(fmt.Appendf(nil, "%d\n", len(b)), b...))
		case kind == 'R':
			return m, nil
		case kind == 'E':
			return nil, s.fault(why)
		default:
			err = errSaid
		}
	}
	s.Close()
	s.ended = &Fault{Why: tooLong, Over: true}
	switch ends := s.child.ProcessState; {
	case errors.Is(err, os.ErrDeadlineExceeded), ends != nil && ends.ExitCode() == tooLate:
	case ends != nil && ends.ExitCode() == tooOld:
		s.ended = &Fault{Why: s.child.Args[4] + " is older than Lua 5.4"}
	case err == errSaid:
		s.ended.Why = err.Error()
	default:
		s.ended.Why = fmt.Sprintf("its Lua ended: %v", ends)
	}
	return nil, s.ended
}

// The words that Lua, and host.lua, have for a bound
const tooLong, noMemory = "it took too long", "not enough memory"

var errSaid = errors.New("it says more than any setting is")

// said is a message's path, line and value, or its first text, of those that it has
func said(m []any) (path []string, line int, is any, why string) {
	if len(m) > 0 {
		why, _ = m[0].(string)
	}
	if len(m) == 3 {
		in, _ := m[0].([]any)
		for _, name := range in {
			text, _ := name.(string)
			path = append(path, text)
		}
		at, _ := m[1].(int64)
		line, is = int(at), m[2]
	}
	return path, line, is, why
}

// fault is an error of the script's, behind its line where it has one
func (s *Script) fault(why string) *Fault {
	f := &Fault{}
	if after, ok := strings.CutPrefix(why, "script:"); ok {
		if at, rest, ok := strings.Cut(after, ": "); ok {
			if line, err := strconv.Atoi(at); err == nil {
				f.Line, why = line, rest
			}
		}
	}
	if f.Over = why == tooLong || why == noMemory; why == noMemory {
		why = fmt.Sprintf("it takes more than %d MiB", s.bounds.Bytes>>20)
	}
	f.Why = says(why)
	return f
}

// says is a text of a script's own as a Fault has it, on one line and no longer than that is
func says(text string) string {
	short := strings.Map(func(r rune) rune {
		if r == utf8.RuneError || unicode.IsControl(r) {
			return -1
		}
		return r
	}, text[:min(len(text), saysMost)])
	if len(text) > saysMost {
		short += "..."
	}
	return short
}

// encode puts a value behind b as host.lua reads one
func encode(b []byte, v any) []byte {
	switch v := v.(type) {
	case nil:
		return append(b, 'n')
	case bool:
		if v {
			return append(b, 't')
		}
		return append(b, 'f')
	case int:
		return fmt.Appendf(b, "i%d;", v)
	case int64:
		return fmt.Appendf(b, "i%d;", v)
	case float64:
		return fmt.Appendf(b, "d%.17g;", v)
	case string:
		return append(fmt.Appendf(b, "s%d:", len(v)), v...)
	case *Func:
		return fmt.Appendf(b, "F%d;", v.n)
	case []any:
		b = fmt.Appendf(b, "l%d:", len(v))
		for _, v := range v {
			b = encode(b, v)
		}
		return b
	case map[string]any:
		b = fmt.Appendf(b, "m%d:", len(v))
		for name, v := range v {
			b = encode(encode(b, name), v)
		}
		return b
	}
	panic(fmt.Sprintf("a setting is a %T", v))
}

// hear is the next message of the child's, its kind and its values, of no more than room bytes, which it takes them from
func (s *Script) hear(room *int) (kind byte, m []any, err error) {
	line, err := s.heard.ReadSlice('\n')
	if err != nil {
		return 0, nil, err
	}
	n, err := strconv.Atoi(string(line[:len(line)-1]))
	if *room -= n + len(line); err != nil || n < 1 || *room < 0 {
		return 0, nil, errSaid
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(s.heard, b); err != nil {
		return 0, nil, err
	}
	for kind, b = b[0], b[1:]; len(b) > 0; {
		var v any
		if v, b, err = s.decode(b); err != nil {
			return 0, nil, err
		}
		m = append(m, v)
	}
	return kind, m, nil
}

// decode is the value that b begins with, as host.lua says one, and the rest of it
func (s *Script) decode(b []byte) (v any, rest []byte, err error) {
	if len(b) == 0 {
		return nil, nil, errSaid
	}
	switch b[0] {
	case 'n':
		return nil, b[1:], nil
	case 't', 'f':
		return b[0] == 't', b[1:], nil
	}
	at := bytes.IndexAny(b, ":;")
	if at < 0 {
		return nil, nil, errSaid
	}
	kind, number, b := b[0], string(b[1:at]), b[at+1:]
	if kind == 'd' {
		f, err := strconv.ParseFloat(number, 64)
		if err != nil { // -nan
			f = math.NaN()
		}
		return f, b, nil
	}
	n, err := strconv.ParseInt(number, 10, 64)
	if err != nil || kind != 'i' && (n < 0 || n > int64(len(b)) && kind != 'F') {
		return nil, nil, errSaid
	}
	switch kind {
	case 'i':
		return n, b, nil
	case 'F':
		return &Func{s, n}, b, nil
	case 's':
		return string(b[:n]), b[n:], nil
	case 'l':
		all := make([]any, n)
		for i := range all {
			if all[i], b, err = s.decode(b); err != nil {
				return nil, nil, err
			}
		}
		return all, b, nil
	case 'm':
		all := make(map[string]any, n)
		for range n {
			var name, is any
			if name, b, err = s.decode(b); err == nil {
				is, b, err = s.decode(b)
			}
			text, ok := name.(string)
			if err != nil || !ok {
				return nil, nil, errSaid
			}
			all[text] = is
		}
		return all, b, nil
	}
	return nil, nil, errSaid
}

// fit is a value for where was stands: a table with nothing in it is a list but where that is a table, and a number
// that is whole has no point where that has none
func fit(v, was any) any {
	switch v := v.(type) {
	case float64:
		if _, ok := was.(int64); ok && v == math.Trunc(v) && math.Abs(v) < 1<<53 {
			return int64(v)
		}
	case map[string]any:
		names, isTable := was.(map[string]any)
		if len(v) == 0 && !isTable {
			return []any{}
		}
		for name, is := range v {
			v[name] = fit(is, names[name])
		}
	case []any:
		for i := range v {
			v[i] = fit(v[i], nil)
		}
	}
	return v
}

// Values are what the script set, by their paths' order: each setting of the tree's by itself, though the script set
// several with one table, and of a table of any names each name
func (s *Script) Values() (all []Value) {
	var walk func(n *node, path []string, base any)
	walk = func(n *node, path []string, base any) {
		under, isTable := base.(map[string]any)
		if len(n.names) == 0 || !isTable { // one set to nothing too
			all = append(all, Value{path, n.value(), n.line})
			return
		}
		for _, name := range slices.Sorted(maps.Keys(n.names)) {
			walk(n.names[name], append(slices.Clip(path), name), under[name])
		}
	}
	if s.set.names != nil {
		walk(&s.set, nil, s.base)
	}
	return all
}

// Line is the line that set the value at a path, or what that is in, as strip.right[0].text is in strip.right, 0
// where the script did not. A name that is no bare key of TOML's stands in quotes there.
func (s *Script) Line(path string) (line int) {
	for n := &s.set; n != nil; {
		line = cmp.Or(n.line, line)
		var next *node
		for name, in := range n.names {
			if name == "" || strings.ContainsFunc(name, func(r rune) bool { return !strings.ContainsRune(bare, r) }) {
				name = strconv.Quote(name)
			}
			if rest, ok := strings.CutPrefix(path, name); ok && (rest == "" || rest[0] == '.' || rest[0] == '[') {
				next, path = in, strings.TrimPrefix(rest, ".")
				break
			}
		}
		n = next
	}
	return line
}

const bare = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-"

// value is n's as a Value holds it
func (n *node) value() any {
	if n.names == nil {
		return n.is
	}
	all := make(map[string]any, len(n.names))
	for name, in := range n.names {
		all[name] = in.value()
	}
	return all
}

// of is a value as a node, set by a line
func of(is any, line int) *node {
	n := &node{is: is, line: line}
	if in, ok := is.(map[string]any); ok {
		n.is, n.names = nil, make(map[string]*node, len(in))
		for name, is := range in {
			n.names[name] = of(is, line)
		}
	}
	return n
}

// held is what a tree has at a path
func held(tree map[string]any, path []string) (any, bool) {
	var v any = tree
	for _, name := range path {
		in, _ := v.(map[string]any)
		is, ok := in[name]
		if !ok {
			return nil, false
		}
		v = is
	}
	return v, true
}

// put has the script's value at a path be is, or with a table, where was has names, each of its at theirs
func (s *Script) put(path []string, is, was any, line int) {
	in, ok := is.(map[string]any)
	if names, _ := was.(map[string]any); ok && len(names) > 0 {
		for name, is := range in {
			s.put(append(slices.Clip(path), name), is, names[name], line)
		}
		return
	}
	n := &s.set
	for i, name := range path {
		if n.names == nil {
			n.is, n.names = nil, map[string]*node{}
		}
		if i == len(path)-1 {
			n.names[name] = of(is, line)
			return
		}
		if n.names[name] == nil {
			n.names[name] = &node{names: map[string]*node{}}
		}
		n = n.names[name]
	}
}
