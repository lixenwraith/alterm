//go:build linux || freebsd

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"golang.org/x/sys/unix"
)

// tabKeys are settings with a key alone, or behind the prefix, for each command these tests give
const tabKeys = `keys.nested = true
[keys.pane]
split_right = "prefix \\"
split_down = "prefix -"
fill = "prefix z"
close = "prefix x"
sync = "prefix a"
focus_left = "alt_h"
focus_down = "alt_j"
focus_up = "alt_k"
focus_right = "alt_l"
[keys.tab]
name = "prefix ,"
prev = "alt_left"
next = "alt_right"
[keys.group]
new = "prefix C"
prev = "alt_up"
[keys.layout]
swap_left = "prefix H"
beside = "prefix v"
below = "prefix b"
tiled = "prefix t"
main = "prefix m"
rotate = "alt_r"
border_left = "alt_H"
border_right = "alt_L"
[keys.send]
next = "alt_shift_right"
[strip]
left = [{ text = "{group}" }]
tab = { text = " {number}{:name}{marks} " }
`

// The keys of those pressed alone, as a terminal sends them
const (
	altLeft, altRight, altUp, altShiftRight = "\x1b[1;3D", "\x1b[1;3C", "\x1b[1;3A", "\x1b[1;4C"
)

// rests waits until what a terminal shows changes no more, and is that
func (o *outer) rests() shown {
	last := o.shown()
	for still := 0; still < 8; still++ {
		time.Sleep(10 * time.Millisecond)
		if now := o.shown(); !reflect.DeepEqual(now, last) {
			last, still = now, 0
		}
	}
	return last
}

// A program started beside a pane, or below one, starts at the size it has there and is told no other,
// whatever is split already: what the client asks for is what the server's tree then gives it
func TestASplitsProgramIsToldOneSize(t *testing.T) {
	dir := t.TempDir()
	cfg := own(t, "f="+dir+"/$$; trap 'stty size >>$f' WINCH; stty size >$f.new; mv $f.new $f; while :; do sleep 9 & wait; kill $!; done\n", tabKeys)
	o, _ := nest(cfg, client.Ask{New: true})
	told := func() map[string]string {
		all := map[string]string{}
		files, _ := os.ReadDir(dir)
		for _, f := range files {
			if text, _ := os.ReadFile(filepath.Join(dir, f.Name())); !strings.HasSuffix(f.Name(), ".new") {
				all[f.Name()] = strings.TrimSpace(string(text))
			}
		}
		return all
	}
	rng := rand.New(rand.NewPCG(61, 62))
	was := map[string]string{}
	for n := range 13 {
		if n > 0 {
			o.keys <- []byte([]string{"", "\x1bh", "\x1bk", "\x1bH"}[rng.IntN(4)] + "\x02" + []string{"\\", "-"}[rng.IntN(2)])
		}
		now := told()
		for end := time.Now().Add(10 * time.Second); len(now) <= n && time.Now().Before(end); now = told() {
			time.Sleep(5 * time.Millisecond)
		}
		time.Sleep(60 * time.Millisecond) // for one more to come
		now = told()
		for of, sizes := range now {
			if _, old := was[of]; !old && strings.Contains(sizes, "\n") {
				t.Errorf("split %d: its program is told %q", n, sizes)
			}
		}
		if was = now; len(now) != n+1 {
			t.Fatalf("after %d splits %d programs run", n, len(now))
		}
	}
	// Each session's size is what its program was told last
	for _, l := range sessions(cfg) {
		var cols, rows int
		if at := strings.Split(l, ", ")[1]; true {
			fmt.Sscanf(at, "%dx%d", &cols, &rows)
		}
		if !slices.ContainsFunc(slices.Collect(func(yield func(string) bool) {
			for _, s := range was {
				lines := strings.Split(s, "\n")
				if !yield(lines[len(lines)-1]) {
					return
				}
			}
		}), func(last string) bool { return last == fmt.Sprintf("%d %d", rows, cols) }) {
			t.Errorf("no program was told %q last, of %q", l, was)
		}
	}
}

// What one of two clients on a group does shows in the other, and either types in the pane that has
// the focus; a view scrolled back, the mode and the group shown are its own. As the last client is told
// to end all stays, and the next one shows it as it was.
func TestTwoClientsOnAGroupShowTheSame(t *testing.T) {
	cfg := own(t, "stty -echo; i=0; while [ $i -lt 40 ]; do i=$((i+1)); echo $$ line $i; done; while read -r x; do echo $x $x; done\n", tabKeys+"[strip]\nhidden = { mark = \"\" }\n")
	a, _ := nest(cfg, client.Ask{New: true})
	a.shows(t, "line 40")
	b, left := nest(cfg, client.Ask{})
	b.shows(t, "line 40")
	alike := func(what string) shown {
		t.Helper()
		at, of := a.rests(), b.rests()
		for end := time.Now().Add(3 * time.Second); !reflect.DeepEqual(at, of) && time.Now().Before(end); { // what a program is named is told a moment later
			at, of = a.rests(), b.rests()
		}
		if !reflect.DeepEqual(at, of) {
			t.Fatalf("%s: one shows\n%v\nthe other\n%v", what, at, of)
		}
		return at
	}
	last := alike("as they start")
	for _, step := range []struct {
		by   *outer
		keys string
		text string
	}{
		{a, "\x02\\", "│"}, {b, "\x02-", "├"}, {a, "typed\r", "typed typed"}, {b, "\x1bh", ""}, {b, "left\r", "left left"}, {a, "\x1bH", ""},
		{a, "\x1br", ""}, {b, "\x02z", "1:shZ"}, {a, "\x02z", "├"},
		{b, "\x02H", ""}, {a, "\x02b", ""}, {b, "\x02v", ""}, {a, "\x02t", "┴"}, {b, "\x02m", "├"}, {a, "\x02a\x02Q", "1:sh="}, {b, "all\r", "all all"}, {b, "\x02a\x02Q", "1:sh "}, {a, "\x02c", "2:sh"}, {b, "\x02,edit\r", "2:edit"}, {a, altLeft, "2:edit-"},
		{b, altShiftRight, ""}, {a, "\x02x", ""}, {b, altLeft, ""},
	} {
		step.by.keys <- []byte(step.keys)
		(map[bool]*outer{true: b, false: a}[step.by == a]).shows(t, step.text)
		if now := alike(fmt.Sprintf("after %q", step.keys)); reflect.DeepEqual(now, last) {
			t.Fatalf("%q does nothing:\n%v", step.keys, now)
		} else {
			last = now
		}
	}
	for what, keys := range map[string][2]string{"a view scrolled back": {"\x02\x1b[5~", "\x02\x1b[F"}, "the mode": {"\x02[kk", "q"}, "another group": {"\x02Cdev\r", altUp}} {
		was := b.rests()
		a.keys <- []byte(keys[0])
		if now := a.rests(); reflect.DeepEqual(now, was) || !reflect.DeepEqual(b.rests(), was) {
			t.Errorf("%s of one shows there as\n%v\nand in the other\n%v", what, now, b.rests())
		}
		a.keys <- []byte(keys[1])
		if alike("back from " + what); what == "another group" {
			break
		}
	}
	before := alike("at last")
	for _, o := range []*outer{a, b} {
		o.keys <- []byte("\x02d")
	}
	if err := <-left; err != nil {
		t.Errorf("told to end the client ends with %v", err)
	}
	if left := sessions(cfg); len(left) < 4 {
		t.Errorf("the clients gone there is %q", left)
	}
	c, _ := nest(cfg, client.Ask{Group: "main"})
	if after := c.rests(); !reflect.DeepEqual(after, before) {
		t.Errorf("the next client shows\n%v\nwant it as it was left\n%v", after, before)
	}
}

// A tab synced by a script is told of by each client on its group, whatever colors its terminal has: by the mark, and by
// the whole of each line lit where it has any; and a key typed at either goes to every pane, until it is not
func TestASyncedTabIsToldByEveryClient(t *testing.T) {
	cfg := own(t, "stty -echo; echo here; while read -r x; do echo $x $x; done\n", tabKeys+"[strip]\nhidden = { mark = \"\" }\n")
	var all []*outer
	for i, colors := range []terminal.ColorMode{terminal.ColorModeTrueColor, terminal.ColorMode16, terminal.ColorModeNone} {
		o, _ := nestIn(cfg, client.Ask{New: i == 0}, colors)
		o.shows(t, "here")
		all = append(all, o)
	}
	all[0].keys <- []byte("\x02\\")
	// tells waits until each shows the tab as it is to, with so many cells of the line between its panes lit
	tells := func(tab string, lit int) {
		t.Helper()
		for i, green := range []core.Cell{{Fg: color.RGB{G: 0xcd}, Attrs: terminal.AttrBgDefault}, {Fg: color.RGB{R: 2}, Attrs: terminal.AttrFg256 | terminal.AttrBgDefault}, {Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}} {
			all[i].shows(t, tab)
			all[i].await(t, fmt.Sprintf("client %d: %s, and %d cells lit", i, tab, lit), func(c *vt.VT) bool {
				cells, n := make([]core.Cell, 80*23), 0
				c.Rows(cells, 0, 23)
				for _, c := range cells {
					if green.Rune = '│'; c == green {
						n++
					}
				}
				return n == lit || i == 2 && n == 23
			})
		}
	}
	pane := held(t).Tabs[0].Focus
	tells("1:sh ", 11)
	if err := client.Sync(cfg, pane, true); err != nil {
		t.Fatal(err)
	}
	tells("1:sh=", 23)
	all[1].keys <- []byte("one\r")
	for _, o := range all {
		o.await(t, "what was typed in both", func(c *vt.VT) bool {
			cells, row := make([]core.Cell, 80*2), strings.Builder{}
			c.Rows(cells, 0, 2)
			for _, c := range cells {
				row.WriteRune(max(c.Rune, ' '))
			}
			return strings.Count(row.String(), "one one") == 2
		})
	}
	if err := client.Sync(cfg, pane, false); err != nil {
		t.Fatal(err)
	}
	tells("1:sh ", 11)
}

// A copy that a program makes in a pane no client shows reaches the terminal, and one that its program
// ends right behind
func TestACopyInAHiddenPaneReachesTheTerminal(t *testing.T) {
	cfg := own(t, "stty -echo; echo ready; read -r x; sleep 0.3; printf '\\033]52;c;%s\\a' \"$(printf %s \"$x\" | base64)\"; read -r x; sleep 0.3; printf '\\033]52;c;%s\\a' \"$(printf %s \"$x\" | base64)\"\n", tabKeys)
	o, _ := nest(cfg, client.Ask{New: true})
	copied := func(want string) {
		t.Helper()
		o.await(t, "the copy "+want, func(*vt.VT) bool {
			text, _ := o.core.Clipboard(nil, core.SelClipboard)
			return string(text) == want
		})
	}
	o.shows(t, "ready")
	o.keys <- []byte("\x02c")
	o.shows(t, "2:sh")
	o.keys <- []byte(altLeft + "one\r" + altRight)
	copied("one")
	o.shows(t, "1:sh-+")
	o.keys <- []byte(altLeft + "two\r" + altRight)
	copied("two")
	o.shows(t, "main 1:sh")
}

// Keys typed behind a command that moves the focus reach the pane that has it then, though the server
// answers late: a hundred runs, each with the server stopped as the keys come
func TestKeysWaitForAServerThatAnswersLate(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	cfg := own(t, "stty -echo; echo here; while read -r x; do echo $$ $x >>"+log+"; done\n", tabKeys)
	o, _ := nest(cfg, client.Ask{New: true})
	o.shows(t, "here")
	out, err := exec.Command("pgrep", "-f", "--", "-server -config "+cfg.File).Output()
	server, bad := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil || bad != nil {
		t.Skipf("no server is found: %q, %v", out, err)
	}
	o.keys <- []byte("1\r")
	want := []int{0} // the pane each number is typed for, of the three in the order they came
	o.keys <- []byte("\x02\\2\r")
	o.keys <- []byte("\x02-3\r")
	want = append(want, 1, 2)
	at := 2
	for n := range 100 {
		unix.Kill(server, unix.SIGSTOP)
		keys := ""
		for range 1 + rand.IntN(3) {
			switch {
			case at == 0:
				keys, at = keys+"\x1bl", want[len(want)-1] // the one that had it last, at the right
				if at == 0 {
					at = slices.IndexFunc([]int{1, 2}, func(p int) bool { return p == lastRight(want) }) + 1
				}
			case rand.IntN(2) == 0:
				keys, at = keys+"\x1bh", 0
			default:
				keys, at = keys+"\x1bj", 3-at // one above the other
			}
			want = append(want, at)
			keys += fmt.Sprintf("%d\r", len(want))
		}
		o.keys <- []byte(keys)
		time.Sleep(rand.N(2 * time.Millisecond))
		unix.Kill(server, unix.SIGCONT)
		if n%10 == 9 {
			time.Sleep(5 * time.Millisecond)
		}
	}
	var got []string
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && len(got) < len(want); time.Sleep(10 * time.Millisecond) {
		data, _ := os.ReadFile(log)
		got = strings.Split(strings.TrimSpace(string(data)), "\n")
	}
	pids := map[int]string{}
	of := map[int]string{}
	for _, l := range got {
		pid, n, _ := strings.Cut(l, " ")
		i, _ := strconv.Atoi(n)
		if of[i] = pid; i >= 1 && i <= 3 {
			pids[i-1] = pid
		}
	}
	for i, pane := range want {
		if of[i+1] != pids[pane] || of[i+1] == "" {
			t.Errorf("key %d reached the program %s, of %v; want pane %d", i+1, of[i+1], pids, pane)
		}
	}
	if t.Failed() {
		t.Logf("typed for %v", want)
	}
}

// lastRight is which of the two panes at the right a number was typed for last
func lastRight(want []int) int {
	for i := len(want) - 1; i >= 0; i-- {
		if want[i] > 0 {
			return want[i]
		}
	}
	return 2
}
