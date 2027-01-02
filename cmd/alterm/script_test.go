//go:build linux || freebsd

package main

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// command runs alterm whole, with in on its standard input and, where id is not 0, in session id,
// and returns what it prints, with what it says of an error, and its status
func command(cfg config.Config, id uint32, in string, args ...string) (out, says string, status int) {
	var b, e bytes.Buffer
	cmd := exec.Command(os.Args[0], append([]string{"-config", cfg.File}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = strings.NewReader(in), &b, &e
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, "ALTERM_SESSION=") })
	if id != 0 {
		cmd.Env = append(cmd.Env, fmt.Sprintf("ALTERM_SESSION=%d", id))
	}
	if err := cmd.Run(); err != nil {
		status = -1
		if of, ok := errors.AsType[*exec.ExitError](err); ok {
			status = of.ExitCode()
		}
	}
	says, _, _ = strings.Cut(e.String(), "\n")
	return b.String(), says, status
}

// held is the server's tree, whole
func held(t testing.TB) *wire.Tree {
	t.Helper()
	nc, err := net.Dial("unix", config.Socket())
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	nc.SetDeadline(time.Now().Add(10 * time.Second))
	nc.Write(wire.Append(wire.Append(nil, &wire.Hello{}), &wire.Watch{}))
	var b []byte
	for {
		kind, payload, rest, err := wire.Next(b)
		if kind == wire.TypeTree {
			m, err := wire.Parse(kind, payload) // which refuses one that no server can hold
			if err != nil {
				t.Fatal(err)
			}
			return m.(*wire.Tree)
		}
		if err != nil {
			t.Fatal(err)
		}
		if b = rest; kind == 0 {
			more := make([]byte, 64<<10)
			n, err := nc.Read(more)
			if err != nil {
				t.Fatal(err)
			}
			b = append(b, more[:n]...)
		}
	}
}

// reads waits until what is read of a pane's screen begins with text
func reads(t testing.TB, cfg config.Config, id uint32, text string) {
	t.Helper()
	var b bytes.Buffer
	for end := time.Now().Add(10 * time.Second); !strings.HasPrefix(b.String(), text); time.Sleep(5 * time.Millisecond) {
		if b.Reset(); time.Now().After(end) {
			t.Fatalf("waited for %q", text)
		}
		client.Read(cfg, id, client.Rows{To: client.Newest}, &b)
	}
}

// drawn is a tree in a line: each group's tabs, * behind the one shown, and in each its panes, the one
// with the focus in < >, side by side at a | and one above another at a /
func drawn(m *wire.Tree) string {
	var b strings.Builder
	for i, g := range m.Groups {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(g.Name + ":")
		for _, id := range g.Tabs {
			tab := m.Tabs[slices.IndexFunc(m.Tabs, func(t wire.Tab) bool { return t.ID == id })]
			var part func(i int) int
			part = func(i int) int {
				p := tab.Parts[i]
				if i++; p.Of == 0 {
					if p.ID == tab.Focus {
						fmt.Fprintf(&b, "<%d>", p.ID)
					} else {
						fmt.Fprint(&b, p.ID)
					}
					return i
				}
				b.WriteByte('(')
				for k := range p.Of {
					if k > 0 {
						b.WriteString(map[bool]string{false: "|", true: "/"}[p.Down])
					}
					i = part(i)
				}
				b.WriteByte(')')
				return i
			}
			b.WriteByte(' ')
			if part(0); id == g.Shown {
				b.WriteByte('*')
			}
		}
	}
	return b.String()
}

// The facts of a pane have the color its program set for the cursor, and its shell's last command's line:
// on one line, with nothing in it for the terminal it is printed on to act on
func TestTheFactsPrintALineAndNothingItHolds(t *testing.T) {
	cfg := own(t, "", "")
	script := `printf '\033]12;rgb:f/8/0\007\033]133;C;cmdline_url=ls%%1b]0;owned%%07%%0aecho%%9b2J%%c2%%9bx%%09é\007run'; read x; printf '\033]112\007\033]133;C\007ran'; read x`
	if out, says, status := command(cfg, 0, "", "new", "-d", "sh", "-c", script); out != "1\n" {
		t.Fatalf("a session ends with %d and says %q, %q", status, out, says)
	}
	for _, want := range []string{"#ff8800\nls]0;owned echo2Jx é\nruns\n", "\n\nruns\n"} {
		out := ""
		for end := time.Now().Add(10 * time.Second); out != want && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			out, _, _ = command(cfg, 1, "", "facts", "cursor_color", "line", "command")
		}
		if out != want {
			t.Errorf("the facts are %q, want %q", out, want)
		}
		if all, _, _ := command(cfg, 1, "", "facts"); strings.ContainsFunc(all, func(r rune) bool { return r != '\n' && unicode.IsControl(r) || r == utf8.RuneError }) {
			t.Errorf("among the facts %q is what a terminal acts on", all)
		}
		command(cfg, 1, "", "press", "enter")
	}
}

// Each command for a script prints what it says it does and nothing else, ends with 0, or with 1 and
// why where the server does not do it, or with 2 where its arguments are none it takes, and leaves the
// tree as it says. The pane is the one -pane names, else the one it is run in.
func TestEachCommandForAScriptDoesWhatItSays(t *testing.T) {
	cfg := own(t, "stty -echo; echo here $ALTERM_SESSION; while read -r x; do echo \"$x\"; done\n", "")
	no := func(status int, says string, args ...string) {
		t.Helper()
		if out, got, is := command(cfg, 0, "", args...); out != "" || !strings.HasPrefix(got, "alterm: "+says) || is != status {
			t.Errorf("%q ends with %d and says %q, %q; want %d and %q", args, is, got, out, status, says)
		}
	}
	no(1, "not running (no server at", "facts", "-pane", "1")
	waited := make(chan string, 1)
	for i, s := range []struct {
		in   uint32 // the session it is run in
		args string // in words
		out  string
		tree string
	}{
		{0, "new -d", "1\n", "main: <1>*"},
		{0, "new -d", "2\n", "main: <1>* <2>"},
		{0, "new -d -group dev", "3\n", "main: <1>* <2>; dev: <3>*"},
		{3, "new -d", "4\n", "main: <1>* <2>; dev: <3>* <4>"},
		{3, "new -d -group main", "5\n", "main: <1>* <2> <5>; dev: <3>* <4>"},
		{0, "split -pane 2 -d right", "6\n", "main: <1>* (<2>|6) <5>; dev: <3>* <4>"},
		{2, "split down", "7\n", "main: <1> ((2/<7>)|6)* <5>; dev: <3>* <4>"},
		{7, "split -pane 6 left sh -c", "8\n", "main: <1> ((2/<7>)|6)* <5>; dev: <3>* <4>"}, // which ends at once
		{2, "split -d up", "9\n", "main: <1> ((9/2/<7>)|6)* <5>; dev: <3>* <4>"},
		{9, "focus", "", "main: <1> ((<9>/2/7)|6)* <5>; dev: <3>* <4>"},
		{0, "focus -pane 1", "", "main: <1>* ((<9>/2/7)|6) <5>; dev: <3>* <4>"},
		{9, "layout tiled", "", "main: <1>* ((<9>|2)/(7|6)) <5>; dev: <3>* <4>"},
		{0, "layout -pane 7 main", "", "main: <1>* (7|(<9>/2/6)) <5>; dev: <3>* <4>"},
		{9, "layout beside", "", "main: <1>* (7|<9>|2|6) <5>; dev: <3>* <4>"},
		{9, "layout below", "", "main: <1>* (7/<9>/2/6) <5>; dev: <3>* <4>"},
		{9, "swap 6", "", "main: <1>* (7/6/2/<9>) <5>; dev: <3>* <4>"},
		{0, "swap -pane 3 5", "", "main: <1>* (7/6/2/<9>) <3>; dev: <5>* <4>"},
		{9, "send", "", "main: <1> (7/6/<2>) <3> <9>*; dev: <5>* <4>"},
		{9, "send -tab 1", "", "main: (1/<9>)* (7/6/<2>) <3>; dev: <5>* <4>"},
		{9, "send -group dev -tab 2", "", "main: <1>* (7/6/<2>) <3>; dev: <5> (4/<9>)*"},
		{0, "send -pane 6 -group new", "", "main: <1>* (7/<2>) <3>; dev: <5> (4/<9>)*; new: <6>*"},
		{0, "send -pane 6 -group dev", "", "main: <1>* (7/<2>) <3>; dev: <5> (4/<9>) <6>*"},
		{3, "send left 2", "", "main: <1> (7/(<3>|2))*; dev: <5> (4/<9>) <6>*"},
		{3, "sync on", "", "main: <1> (7/(<3>|2))*; dev: <5> (4/<9>) <6>*"},
		{0, "facts -pane 7 pane group tab shown focus sync cols clients", "7\nmain\n2\nyes\nno\nyes\n80\n0\n", ""},
		{7, "sync off", "", ""},
		{7, "facts sync rows", "no\n12\n", ""}, // of 24 and a border, by its half
		{2, "facts cols rows", "39\n11\n", ""},
		{3, "kill", "", "main: <1> (7/<2>)*; dev: <5> (4/<9>) <6>*"},
		{3, "kill dev", "", "main: <1> (7/<2>)*"},
		{0, "kill 7", "", "main: <1> <2>*"},
		{2, "facts cols rows", "80\n24\n", ""},
	} {
		if out, says, status := command(cfg, s.in, "", strings.Fields(s.args)...); out != s.out || says != "" || status != 0 {
			t.Fatalf("%s, run in %d, ends with %d and prints %q, %q; want %q", s.args, s.in, status, out, says, s.out)
		}
		if i == 0 {
			go func() {
				_, says, status := command(cfg, 1, "", "type", "-wait", "x")
				waited <- fmt.Sprint(status, " ", says)
			}()
		}
		tree := drawn(held(t))
		for end := time.Now().Add(10 * time.Second); s.tree != "" && tree != s.tree && time.Now().Before(end); tree = drawn(held(t)) {
			time.Sleep(5 * time.Millisecond) // a program that ends is gone a moment later
		}
		if s.tree != "" && tree != s.tree {
			t.Fatalf("%s, run in %d, leaves\n%s\nand not\n%s", s.args, s.in, tree, s.tree)
		}
	}
	read := func(want string, args ...string) {
		t.Helper()
		out := ""
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			if out, _, _ = command(cfg, 1, "", args...); out == want {
				return
			}
		}
		t.Errorf("%q prints %q, want %q", args, out, want)
	}
	blank := strings.Repeat("\n", 23)
	read("here 1\n"+blank, "read")
	for _, args := range [][]string{{"type", "one\n"}, {"type", "-enter", "two"}, {"press", "t", "H", "!", "space", "x", "backspace", "é", "enter"}} {
		if out, says, status := command(cfg, 1, "", args...); out+says != "" || status != 0 {
			t.Errorf("%q ends with %d, %q, %q", args, status, out, says)
		}
	}
	command(cfg, 0, "four\nfive\n", "type", "-pane", "1", "-")
	read("here 1\none\ntwo\ntH! é\nfour\nfive\n", "read", "-to", "5")
	read("two\ntH! é\n", "read", "-from", "2", "-to", "3")
	command(cfg, 1, "", "type", strings.Repeat("line\n", 30)+strings.Repeat("wide ", 17)+"wide\n")
	last := strings.Repeat("wide ", 16) + "\n" + "wide wide\n"
	read("one\ntwo\ntH! é\n", "read", "-from", "-14", "-to", "-12")
	read("here 1\n", "read", "-from", "-900", "-to", "-15")
	read("line\n"+last+"\n", "read", "-from", "20")
	read("line\n"+strings.Repeat("wide ", 17)+"wide\n\n", "read", "-from", "20", "-join")
	read("here 1\none\ntwo\ntH! é\nfour\nfive\n"+strings.Repeat("line\n", 30)+last+"\n", "read", "-all")
	read("", "read", "-from", "30", "-to", "40")

	no(1, "no session 9", "facts", "-pane", "9")
	for _, args := range []string{"split -pane 9 right", "type -pane 9 x", "press -pane 9 x", "read -pane 9", "focus -pane 9", "swap -pane 9 1", "send -pane 9", "layout -pane 9 main", "sync -pane 9 on", "kill 9"} {
		no(1, "no session 9", strings.Fields(args)...)
	}
	no(1, "no pane 9", "swap", "-pane", "1", "9")
	no(1, "no pane 9", "send", "-pane", "1", "right", "9")
	no(1, "a pane has no place beside itself", "send", "-pane", "1", "right", "1")
	no(1, "group main has no tab 9", "send", "-pane", "1", "-tab", "9")
	no(1, "session 1 is in tab 1", "send", "-pane", "1", "-tab", "1")
	no(1, "no group x", "send", "-pane", "1", "-group", "x", "-tab", "1")
	no(1, "tab 1 has one pane, and no other to type in", "sync", "-pane", "1", "on")
	if says := <-waited; says != "1 alterm: no shell was at its prompt in session 1 within 10s" {
		t.Errorf("what waits for a shell where none reads a line says %q", says)
	}
	for says, all := range map[string][]string{
		"it is run in no pane, and takes one by -pane": {"split right", "type x", "press x", "read", "facts", "focus", "swap 2", "send", "layout main", "sync on"},
		"it takes a group's name or a session's id":    {"kill"},
		"it takes a side: left, right, up or down":     {"split -pane 1", "split -pane 1 x"},
		"it takes one text, or -":                      {"type -pane 1", "type -pane 1 a b"},
		"it takes a key or more":                       {"press -pane 1"},
		"\"nokey\" names no key":                       {"press -pane 1 nokey"},
		"\"ctrl_ctrl\" is no key":                      {"press -pane 1 ctrl_ctrl"},
		"x is none of what there is to tell":           {"facts -pane 1 dir x"},
		"it takes a layout":                            {"layout -pane 1", "layout -pane 1 wide"},
		"it takes on or off":                           {"sync -pane 1", "sync -pane 1 yes"},
		"it takes the id of the session":               {"swap -pane 1"},
		"it takes a side,":                             {"send -pane 1 right", "send -pane 1 -tab 1 right 2"},
		"flag provided but not defined: -x":            {"focus -x", "read -pane 1 -x", "new -x"},
		"\"x\" is past what it takes":                  {"focus -pane 1 x", "read -pane 1 x"},
		"x is no session's id":                         {"swap -pane 1 x", "send -pane 1 up x"},
		"0 is no session's id":                         {"swap -pane 1 0"},
	} {
		for _, args := range all {
			name, _, _ := strings.Cut(args, " ")
			no(2, name+": "+says, strings.Fields(args)...)
		}
	}
	if got := drawn(held(t)); got != "main: <1> <2>*" {
		t.Errorf("what was refused leaves %s", got)
	}
}

// plays is a server of one pane, 80 by 24, that answers what it is asked by answers, or else by what it is, and closes on
// what there is no answer for
func plays(t *testing.T, answers func(wire.Message) wire.Message) {
	t.Helper()
	if err := os.Mkdir(filepath.Dir(config.Socket()), 0o700); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("unix", config.Socket())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	tree := &wire.Tree{Order: []uint32{1}, Groups: []wire.Group{{ID: 1, Shown: 1, Name: "main", Tabs: []uint32{1}}}, Tabs: []wire.Tab{{ID: 1, Focus: 1, Parts: []wire.Part{{ID: 1}}}}, Panes: []wire.Pane{{ID: 1}}}
	serve := func(nc net.Conn) {
		defer nc.Close()
		var b []byte
		for read := make([]byte, 4096); ; {
			kind, payload, rest, _ := wire.Next(b)
			if b = rest; kind == 0 {
				n, err := nc.Read(read)
				if b = append(b, read[:n]...); err != nil {
					return
				}
				continue
			}
			m, _ := wire.Parse(kind, payload)
			answer := answers(m)
			switch m.(type) {
			case *wire.Hello:
				answer = m
			case *wire.Watch:
				answer = tree
			case *wire.List:
				if answer == nil {
					answer = &wire.Sessions{List: []wire.Session{{ID: 1, Cols: 80, Rows: 24}}}
				}
			}
			if answer == nil {
				return
			}
			nc.Write(wire.Append(nil, answer))
		}
	}
	go func() {
		for nc, err := ln.Accept(); err == nil; nc, err = ln.Accept() {
			go serve(nc)
		}
	}()
}

// Rows that take more answers than one are each read once and in their order though lines come between
// any two, and where more come than are read it is told that some are gone
func TestRowsAreReadThoughLinesComeBetweenAnswers(t *testing.T) {
	for _, come := range []int{0, 7, 29, 5000} {
		cfg := own(t, "", "")
		lines, held := 1000, 400
		plays(t, func(m wire.Message) wire.Message {
			switch m := m.(type) {
			case *wire.Look:
				return &wire.Facts{Pane: wire.Pane{ID: 1}}
			case *wire.History: // each row its line's number, 60 of them at most
				first := max(m.Row, -held)
				r := &wire.Rows{Session: 1, Row: first, Cols: 80, Lines: uint64(lines), Cells: make([]core.Cell, 80*max(min(m.N-(first-m.Row), 60, 24-first), 0))}
				for i := range r.Cells {
					if n := fmt.Sprintf("%-80d", lines+first+i/80); n[i%80] != ' ' {
						r.Cells[i].Rune = rune(n[i%80])
					}
				}
				lines += come
				return r
			}
			return nil
		})
		var b bytes.Buffer
		err := client.Read(cfg, 1, client.Rows{From: -300, To: client.Newest}, &b)
		got := strings.Split(strings.TrimSuffix(b.String(), "\n"), "\n")
		for i, line := range got {
			if line != fmt.Sprint(700+i) {
				t.Fatalf("with %d lines between two answers row %d reads %q", come, i, line)
			}
		}
		if gone := come == 5000; gone != (err != nil) || !gone && len(got) < 324 || gone && !strings.Contains(err.Error(), "from row -240 on lines are missing") {
			t.Errorf("with %d lines between two answers %d rows are read, %v", come, len(got), err)
		}
	}
}

// A server that a command of a script asks what it does not know says so, one that does not answer
// is told of in its time, and either is no hang: status 1
func TestAServerThatDoesNotKnowAScriptIsToldOf(t *testing.T) {
	t.Setenv("ALTERM_SESSION", "1")
	const older = "the server is an older alterm: `alterm update` replaces it and keeps the sessions"
	for _, of := range []struct{ name, args, says string }{
		{"older", "split right", "the server closed the connection: it ended, or " + older},
		{"older", "new -d", "the server closed the connection: it ended, or " + older},
		{"older", "type -wait x", "the server closed the connection: it ended, or " + older},
		{"older", "layout main", older},
		{"older", "sync on", older},
		{"silent", "facts", "the server did not answer in 5s"},
	} {
		t.Run(of.args, func(t *testing.T) {
			cfg := own(t, "", "")
			plays(t, func(m wire.Message) wire.Message { // as v0.39.1 does
				switch m := m.(type) {
				case *wire.Look:
					if of.name == "silent" {
						return &wire.Title{}
					}
					return &wire.Facts{}
				case *wire.Change:
					return &wire.Error{Text: fmt.Sprintf("no change is numbered %d", m.Do)}
				}
				return nil
			})
			if out, says, status := command(cfg, 1, "", strings.Fields(of.args)...); out != "" || says != "alterm: "+of.says || status != 1 {
				t.Errorf("it ends with %d and says %q, %q", status, says, out)
			}
		})
	}
}

// Any commands of scripts, in any order and side by side, leave a tree that a server can hold, with
// each session in it once, and are done or say why they are not
func TestAnyCommandsOfScriptsLeaveATreeTheServerCanHold(t *testing.T) {
	cfg := own(t, "exec sleep 1000\n", "")
	if _, err := client.New(cfg, "", 0, nil); err != nil {
		t.Fatal(err)
	}
	var all sync.WaitGroup
	for by := range uint64(4) {
		all.Go(func() {
			rng := rand.New(rand.NewPCG(by, 45))
			did, last := 0, ""
			for range 150 {
				pane := func() uint32 { return 1 + uint32(rng.IntN(30)) }
				group, side := []string{"", "a", "b"}[rng.IntN(3)], uint8(1+rng.IntN(4))
				var err error
				switch rng.IntN(12) {
				case 0:
					_, err = client.New(cfg, group, pane(), nil)
				case 1, 2, 3:
					_, err = client.Split(cfg, pane(), side, rng.IntN(2) == 0, nil)
				case 4:
					err = client.Kill(cfg, client.Ask{Session: 2 + pane()})
				case 5:
					err = client.Focus(cfg, pane())
				case 6:
					err = client.Swap(cfg, pane(), pane())
				case 7:
					err = client.Send(cfg, pane(), side, pane(), "", 0)
				case 8:
					err = client.Send(cfg, pane(), 0, 0, group, rng.IntN(4))
				case 9, 10:
					err = client.Lay(cfg, pane(), 1+rng.IntN(4))
				case 11:
					err = client.Sync(cfg, pane(), rng.IntN(2) == 0)
				}
				if err == nil {
					did++
				} else if last = err.Error(); strings.Contains(last, "closed the connection") || strings.Contains(last, "older") {
					t.Error(last)
				}
			}
			if did < 40 {
				t.Errorf("%d commands of 150 were done, the last refused by %q", did, last)
			}
		})
	}
	all.Wait()
	m := held(t)
	in := map[uint32]int{}
	for _, tab := range m.Tabs {
		for _, p := range tab.Parts {
			if p.Of == 0 {
				in[p.ID]++
			}
		}
	}
	for _, p := range m.Panes {
		if in[p.ID] != 1 {
			t.Errorf("session %d has %d panes", p.ID, in[p.ID])
		}
		delete(in, p.ID)
	}
	if len(in) > 0 || len(m.Panes) != len(sessions(cfg)) || len(m.Panes) < 5 {
		t.Errorf("panes %v have no session, of %d there are and %d that are listed", in, len(m.Panes), len(sessions(cfg)))
	}
}

// Text that comes in by a command's standard input is what the pane's program reads, byte for byte,
// and so is a text in its arguments that a command line can carry
func TestATextTypedByACommandIsWhatTheProgramReads(t *testing.T) {
	cfg := own(t, "stty raw -echo; echo ready; exec cat >\"$XDG_RUNTIME_DIR/$ALTERM_SESSION\"\n", "")
	command(cfg, 0, "", "new", "-d")
	reads(t, cfg, 1, "ready\n")
	rng, want := rand.New(rand.NewPCG(5, 45)), ""
	for range 12 {
		b := make([]byte, rng.IntN(1<<rng.IntN(22)))
		for i := range b {
			b[i] = byte(rng.Uint32())
		}
		text, args, in := string(b), []string{"type", "-"}, string(b)
		if rng.IntN(2) == 0 {
			text = strings.ReplaceAll(text[:min(len(text), 1000)], "\x00", "")
			args, in = []string{"type", "--", text}, ""
			if text == "-" {
				continue
			}
		}
		if _, says, status := command(cfg, 1, in, args...); status != 0 {
			t.Fatal(says)
		}
		want += text
	}
	var got []byte
	for end := time.Now().Add(10 * time.Second); len(got) < len(want) && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		got, _ = os.ReadFile(filepath.Join(filepath.Dir(cfg.File), "1"))
	}
	if string(got) != want {
		t.Errorf("of %d bytes typed the program read %d", len(want), len(got))
	}
}

// painting is what a program may write: text of every width, wide, joined and in any style, links, and
// cells erased in a color, in lines that wrap and rows the cursor comes back to
func painting(rng *rand.Rand, cols, rows int) string {
	var b strings.Builder
	for range 30 + rng.IntN(300) {
		switch rng.IntN(12) {
		case 0:
			b.WriteString("\r\n")
		case 1:
			fmt.Fprintf(&b, "\x1b[%d;%dH", 1+rng.IntN(rows), 1+rng.IntN(cols))
		case 2:
			fmt.Fprintf(&b, "\x1b[%d%s", rng.IntN(3), []string{"K", "J", "X", "@", "P"}[rng.IntN(5)])
		case 3, 4:
			b.WriteString([]string{"\x1b[m", "\x1b[1m", "\x1b[2;3m", "\x1b[4m", "\x1b[4:2m", "\x1b[4:3m", "\x1b[4:4m", "\x1b[5;7m", "\x1b[9m", "\x1b[58;2;1;2;3m", "\x1b[58;5;9m", "\x1b[59m", "\x1b[8m", "\x1b[28m"}[rng.IntN(14)])
		case 5:
			fmt.Fprintf(&b, "\x1b[%d8;5;%dm", 3+rng.IntN(2), rng.IntN(256))
		case 6:
			fmt.Fprintf(&b, "\x1b[%d8;2;%d;%d;%dm", 3+rng.IntN(2), rng.IntN(256), rng.IntN(256), rng.IntN(256))
		case 7:
			fmt.Fprintf(&b, "\x1b]8;;%s\x1b\\", []string{"", "https://a/b?c", "file:///x y", "a\u009bb"}[rng.IntN(4)])
		default:
			b.WriteString(strings.Repeat([]string{"word ", "漢字", "e\u0301", "👩‍👩‍👧", "~", " "}[rng.IntN(6)], 1+rng.IntN(30)))
		}
	}
	return b.String()
}

// rowsOf is what of a core's rows is shown: a blank where nothing was written, and links by where they lead
func rowsOf(c *vt.VT, y, n int) []string {
	cols := int(c.State().Cols)
	cells, extras := make([]core.Cell, n*cols), make([]core.Extra, n*cols)
	c.Rows(cells, y, n)
	c.Extras(extras, y, n)
	out := make([]string, n)
	for i, cell := range cells {
		text, e := string(max(cell.Rune, ' ')), extras[i]
		if cell.Rune >= core.ClusterFirst {
			text = string(c.Cluster(nil, cell.Rune))
		}
		if cell.Attrs&terminal.AttrFgDefault != 0 || text == " " && cell.Attrs&(terminal.AttrUnderline|terminal.AttrStrikethrough|terminal.AttrReverse) == 0 {
			cell.Fg, cell.Attrs = core.Cell{}.Fg, cell.Attrs&^terminal.AttrFg256|terminal.AttrFgDefault
		}
		if cell.Attrs&terminal.AttrBgDefault != 0 {
			cell.Bg = core.Cell{}.Bg
		}
		if cell.Attrs&terminal.AttrUnderline == 0 {
			e.Kind, e.Under = e.Kind&core.Concealed, core.Extra{}.Under
		}
		link := string(c.Link(nil, e.Link))
		if strings.ContainsFunc(link, unicode.IsControl) { // which is handed on to no terminal
			link = ""
		}
		out[i/cols] += fmt.Sprintf("%s %v %v %x %d %v %s\n", text, cell.Fg, cell.Bg, uint16(cell.Attrs), e.Kind, e.Under, link)
	}
	return out
}

// What a command reads of a pane is what a client would be shown of it: as text its runes, each row's
// as far as something is written there, and with -styles what draws the same cells, any rows of the
// screen and of history, whatever a program wrote
func TestWhatIsReadIsWhatIsShown(t *testing.T) {
	cfg := own(t, "stty -echo -onlcr; echo ready; while read -r x; do cat \"$x\"; printf '\\033]2;%s\\007' \"$x\"; done\n", "")
	id, err := client.New(cfg, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	const cols, high = 80, 24
	reads(t, cfg, id, "ready\n")
	c := vt.New(cols, high, 1<<14)
	c.Feed([]byte("ready\n"))
	for seed := range uint64(60) {
		rng := rand.New(rand.NewPCG(seed, 46))
		file, text := filepath.Join(t.TempDir(), fmt.Sprint(seed)), painting(rng, cols, high)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		c.Feed([]byte(text))
		if err := client.Type(cfg, id, strings.NewReader(file+"\n"), nil, false); err != nil {
			t.Fatal(err)
		}
		var title bytes.Buffer
		for end := time.Now().Add(10 * time.Second); title.String() != file+"\n" && time.Now().Before(end); {
			title.Reset()
			client.Facts(cfg, id, []string{"title"}, &title)
		}
		from := -rng.IntN(int(c.State().History) + 1)
		to := from + rng.IntN(high-from)
		var plain, joined, styled bytes.Buffer
		for out, rows := range map[*bytes.Buffer]client.Rows{&plain: {From: from, To: to}, &joined: {From: from, To: to, Join: true}, &styled: {From: from, To: to, Styles: true}} {
			if err := client.Read(cfg, id, rows, out); err != nil {
				t.Fatal(err)
			}
		}
		cells := make([]core.Cell, cols)
		want, one := "", ""
		wraps := c.Wraps(nil, from, to-from+1)
		for y := from; y <= to; y++ {
			c.Rows(cells, y, 1)
			row, n := "", 0
			for _, cell := range cells {
				if cell.Attrs&terminal.AttrSpacer != 0 {
					continue
				}
				switch {
				case cell.Rune >= core.ClusterFirst:
					row += string(c.Cluster(nil, cell.Rune))
				default:
					row += string(max(cell.Rune, ' '))
				}
				if cell.Rune != 0 {
					n = len(row)
				}
			}
			want, one = want+row[:n]+"\n", one+row[:n]
			if k := y - from; wraps[k>>6]>>(k&63)&1 == 0 || y == to {
				one += "\n"
			}
		}
		if plain.String() != want || joined.String() != one || !utf8.ValidString(want) {
			t.Fatalf("seed %d: rows %d to %d are read as\n%q\nand joined as\n%q\nand are\n%q", seed, from, to, plain.String(), joined.String(), want)
		}
		if out := styled.String(); strings.ContainsFunc(out, func(r rune) bool { return unicode.IsControl(r) && r != '\n' && r != '\x1b' }) {
			t.Fatalf("seed %d: a program's own control characters are printed, by %q", seed, out)
		}
		again := vt.New(cols, to-from+2, 0)
		again.Feed([]byte(strings.ReplaceAll(styled.String(), "\n", "\r\n")))
		if got, want := rowsOf(again, 0, to-from+1), rowsOf(c, from, to-from+1); !slices.Equal(got, want) {
			for y := range got {
				if got[y] != want[y] {
					t.Fatalf("seed %d: row %d of %d to %d is drawn by %q as\n%s\nand is\n%s", seed, from+y, from, to, styled.String(), got[y], want[y])
				}
			}
		}
	}
}

// Lines read while more come are each there once and in their order, or it is told that some are gone
func TestRowsReadWhileAProgramWritesAreInTheirOrder(t *testing.T) {
	cfg := own(t, "i=0; while :; do i=$((i+1)); echo $i; [ $((i % 500)) -gt 0 ] || sleep 0.002; done\n", "session.history = 40000\n")
	id, err := client.New(cfg, "", 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	reads(t, cfg, id, "")
	const answers = 5_000 // more lines than one answer has
	whole := 0            // those of the longest read that missed none, of which a machine with more to do has few
	for begun := time.Now(); time.Since(begun) < 3*time.Second || whole < answers && time.Since(begun) < time.Minute; {
		var b bytes.Buffer
		err := client.Read(cfg, id, client.Rows{From: client.Oldest, To: client.Newest}, &b)
		if err != nil && !strings.Contains(err.Error(), "wrote faster than it was read") {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimRight(b.String(), "\n"), "\n")
		if err == nil {
			whole = max(whole, len(lines))
		}
		for i := 1; i < len(lines); i++ {
			var a, b int
			fmt.Sscan(lines[i-1], &a)
			if fmt.Sscan(lines[i], &b); b != a+1 {
				t.Fatalf("line %d of %d reads %q behind %q", i, len(lines), lines[i], lines[i-1])
			}
		}
	}
	if whole < answers {
		t.Errorf("the longest read that missed none has %d lines", whole)
	}
}

// What a script types with -wait is typed to a shell that reads a line, and a wait behind a line ends once
// that has run, in shells side by side: what it wrote is there to be read
func TestAScriptWaitsForAShellsPrompt(t *testing.T) {
	var all sync.WaitGroup
	defer all.Wait()
	for _, shell := range []string{"bash --norc --noprofile", "zsh -f", "fish -N", "ksh", "sh"} {
		name, _, _ := strings.Cut(shell, " ")
		if _, err := exec.LookPath(name); err != nil || name == "sh" && runtime.GOOS == "linux" { // which edits no line there
			continue
		}
		cfg := own(t, "PS1='$ ' exec "+shell+"\n", "")
		id, err := client.New(cfg, "", 0, nil)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 30 {
			for _, text := range []string{fmt.Sprintf("clear; sleep 0.0%d; echo ran %d", i%5, i), ""} {
				var keys []terminal.Event
				if text != "" {
					keys = []terminal.Event{{Type: terminal.EventKey, Key: terminal.KeyEnter}}
				}
				if err := client.Type(cfg, id, strings.NewReader(text), keys, true); err != nil {
					t.Fatalf("%s: %v", shell, err)
				}
			}
			var b bytes.Buffer
			if err := client.Read(cfg, id, client.Rows{To: client.Newest}, &b); err != nil || !strings.HasPrefix(b.String(), fmt.Sprintf("ran %d\n", i)) {
				t.Fatalf("%s: behind line %d the screen reads, %v\n%s", shell, i, err, b.String())
			}
		}
	}
}

// A program that a script starts beside a pane that a client shows, or in a tab hidden there or shown,
// is told the one size it is drawn with, and so is each that is there once a script lays the tab
func TestAScriptsProgramsAreToldTheSizeTheyAreDrawnWith(t *testing.T) {
	dir := t.TempDir()
	cfg := own(t, "f="+dir+"/$ALTERM_SESSION; trap 'stty size >>$f' WINCH; stty size >$f; while :; do sleep 9 & wait; kill $!; done\n", "")
	nest(cfg, client.Ask{New: true})
	told := func(id uint32, want ...string) {
		t.Helper()
		got := ""
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
			b, _ := os.ReadFile(filepath.Join(dir, fmt.Sprint(id)))
			if got = string(b); got == strings.Join(want, "\n")+"\n" {
				time.Sleep(50 * time.Millisecond) // for one more to come
				if b, _ = os.ReadFile(filepath.Join(dir, fmt.Sprint(id))); string(b) == got {
					return
				}
			}
		}
		t.Errorf("program %d is told %q, want %q", id, got, want)
	}
	told(1, "23 80")
	split := func(pane uint32, side uint8, stay bool) uint32 {
		t.Helper()
		id, err := client.Split(cfg, pane, side, stay, nil)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	two := split(1, wire.SideRight, true)
	told(two, "23 39")
	told(1, "23 80", "23 40")
	told(split(1, wire.SideAbove, false), "11 40")
	hidden, err := client.New(cfg, "", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	told(hidden, "23 80")
	other, err := client.New(cfg, "other", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	told(other, "23 80")
	told(split(other, wire.SideBelow, false), "11 80")
	four := split(hidden, wire.SideLeft, true)
	told(four, "23 40")
	told(hidden, "23 80", "23 39")
	if err := client.Lay(cfg, four, wire.LayBelow); err != nil {
		t.Fatal(err)
	}
	told(four, "23 40", "11 80")
	if err := client.Focus(cfg, hidden); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); held(t).Groups[0].Shown == 1 && time.Now().Before(end); {
	}
	told(four, "23 40", "11 80")
	told(hidden, "23 80", "23 39", "11 80")
}
