package coretest

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/terminal"
)

var keep = flag.Bool("keep", false, "keep a core saved in core.Form under testdata, where none is yet")

// One core of each version of the form is kept, saved the day that was new, and one of each block
// of parts that came to form 1 later: what a shell said, which commands its marks are of, and their
// lines. -keep saves one of a new name, and none is ever saved again
func TestACoreOfEachFormIsKept(t *testing.T) {
	name := filepath.Join("testdata", "lines"+strconv.Itoa(core.Form))
	if _, err := os.Stat(name + ".core"); err == nil {
		return
	} else if !*keep {
		t.Fatalf("%v: go test -run %s -keep saves one", err, t.Name())
	}
	new := New(func(cols, rows, history int) core.Core { return vt.New(cols, rows, history) }).shown(nil, core.MayPaste)
	for ext, b := range map[string][]byte{".in": []byte(wealth), ".core": join(save(t, wealthy(new, []byte(wealth)), []byte(wealth)))} {
		if err := os.WriteFile(name+ext, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// tmuxServer starts nothing yet: it gives a call that runs tmux's commands on a
// server of the test's own, ended with it, and what a shell runs them by there
func tmuxServer(t *testing.T) (run func(args ...string) string, shell string) {
	t.Helper()
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("no tmux")
	}
	sock := filepath.Join(t.TempDir(), "s")
	t.Cleanup(func() { exec.Command(tmux, "-S", sock, "kill-server").Run() })
	return func(args ...string) string {
		cmd := exec.Command(tmux, append([]string{"-u", "-S", sock, "-f", "/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "TERM=xterm-256color")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Errorf("tmux %v: %v: %s", args, err, out)
		}
		return strings.TrimRight(string(out), "\n")
	}, tmux + " -u -S " + sock + " -f /dev/null"
}

// captured is the rows a tmux run runs shows in its session name, less the blank ones below. A
// newer tmux gives a tab as the byte sent: here it is the columns to the stop it went to.
func captured(run func(args ...string) string, name string) []string {
	rows := strings.Split(run("capture-pane", "-p", "-t", name), "\n")
	for len(rows) > 0 && rows[len(rows)-1] == "" {
		rows = rows[:len(rows)-1]
	}
	if !slices.ContainsFunc(rows, func(row string) bool { return strings.Contains(row, "\t") }) {
		return rows
	}
	var last int
	said := strings.Fields(run("display-message", "-p", "-t", name, "#{pane_width} #{pane_tabs}"))
	fmt.Sscan(said[0], &last)
	stops := map[int]bool{last - 1: true} // no tab goes past the last column
	for _, stop := range strings.Split(strings.Join(said[1:], ""), ",") {
		var x int
		if fmt.Sscan(stop, &x); x > 0 {
			stops[x] = true
		}
	}
	for y, row := range rows {
		var b strings.Builder
		x := 0
		for _, r := range row {
			if r != '\t' {
				b.WriteRune(r)
				x += terminal.RuneWidth(r)
				continue
			}
			for x < last-1 {
				b.WriteByte(' ')
				if x++; stops[x] {
					break
				}
			}
		}
		rows[y] = b.String()
	}
	return rows
}

// Each case's bytes leave tmux's screen and cursor as the case says they leave
// a core's: the suite's reading of a terminal, checked against one of other
// hands. A case tmux is not expected to match says why in apart.
func TestTheCasesAreWhatTmuxShows(t *testing.T) {
	run, shell := tmuxServer(t)
	dir := t.TempDir()
	// A session open to the end: tmux leaves with its last one, and a case's
	// session started as it leaves finds no server. Its panes keep the history
	// the cases' cores keep.
	run("new-session", "-d", "-s", "kept", "sleep 600")
	run("set", "-g", "history-limit", "8")
	for i, c := range cases {
		if c.apart != "" {
			continue
		}
		cols, rows := c.cols, c.rows
		if cols == 0 {
			cols, rows = 10, 4
		}
		in, then, name := filepath.Join(dir, fmt.Sprint("in", i)), filepath.Join(dir, fmt.Sprint("then", i)), fmt.Sprint("c", i)
		if err := os.WriteFile(in, []byte(c.in), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(then, []byte(c.then), 0o600); err != nil {
			t.Fatal(err)
		}
		// The bytes as written: no line feed made a carriage return and line
		// feed. A case that resizes is resized once they are in, then fed the rest,
		// and where it is undone resized back once that is in.
		wait := shell + " wait-for"
		script := fmt.Sprintf("stty raw -echo; cat %s; %s -S %s; %s %s-resized; cat %s; %s -S %s; sleep 600",
			in, wait, name, wait, name, then, wait, name)
		run("new-session", "-d", "-s", name, "-x", fmt.Sprint(cols), "-y", fmt.Sprint(rows), script)
		run("wait-for", name)
		width := cols
		resize := func(cols, rows int) {
			width = cols
			run("resize-window", "-t", name, "-x", fmt.Sprint(cols), "-y", fmt.Sprint(rows))
		}
		if c.resize[0] > 0 {
			resize(c.resize[0], c.resize[1])
		}
		run("wait-for", "-S", name+"-resized")
		run("wait-for", name)
		if c.undone {
			resize(cols, rows)
		}
		got := captured(run, name)
		var x, y int
		fmt.Sscan(run("display-message", "-p", "-t", name, "#{cursor_x} #{cursor_y}"), &x, &y)
		if x = min(x, width-1); !equalRows(got, c.screen) || [2]int{x, y} != c.cursor {
			t.Errorf("%s: %q leaves tmux\n%s\nthe cursor at %d, %d; the case says\n%s\nand %v", c.name, c.in, show(got), x, y, show(c.screen), c.cursor)
		}
		run("kill-session", "-t", name)
	}
}
