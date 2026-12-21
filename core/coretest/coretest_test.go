package coretest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each case's bytes leave tmux's screen and cursor as the case says they leave
// a core's: the suite's reading of a terminal, checked against one of other
// hands. A case tmux is not expected to match says why in apart.
func TestTheCasesAreWhatTmuxShows(t *testing.T) {
	tmux, err := exec.LookPath("tmux")
	if err != nil {
		t.Skip("no tmux to show the cases")
	}
	dir := t.TempDir()
	run := func(args ...string) string {
		cmd := exec.Command(tmux, append([]string{"-u", "-S", filepath.Join(dir, "s"), "-f", "/dev/null"}, args...)...)
		cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "TERM=xterm-256color")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("tmux %v: %v: %s", args, err, out)
		}
		return strings.TrimRight(string(out), "\n")
	}
	defer exec.Command(tmux, "-S", filepath.Join(dir, "s"), "kill-server").Run()
	// A session open to the end: tmux leaves with its last one, and a case's
	// session started as it leaves finds no server
	run("new-session", "-d", "-s", "kept", "sleep 600")
	for i, c := range cases {
		if c.apart != "" {
			continue
		}
		cols, rows := c.cols, c.rows
		if cols == 0 {
			cols, rows = 10, 4
		}
		in, name := filepath.Join(dir, fmt.Sprint("in", i)), fmt.Sprint("c", i)
		if err := os.WriteFile(in, []byte(c.in), 0o600); err != nil {
			t.Fatal(err)
		}
		// The bytes as written: no line feed made a carriage return and line feed
		script := fmt.Sprintf("stty raw -echo; cat %s; %s -S %s wait-for -S %s; sleep 600", in, tmux, filepath.Join(dir, "s"), name)
		run("new-session", "-d", "-s", name, "-x", fmt.Sprint(cols), "-y", fmt.Sprint(rows), script)
		run("wait-for", name)
		got := strings.Split(run("capture-pane", "-p", "-t", name), "\n")
		for len(got) > 0 && got[len(got)-1] == "" {
			got = got[:len(got)-1]
		}
		var x, y int
		fmt.Sscan(run("display-message", "-p", "-t", name, "#{cursor_x} #{cursor_y}"), &x, &y)
		if x = min(x, cols-1); !equalRows(got, c.screen) || [2]int{x, y} != c.cursor {
			t.Errorf("%s: %q leaves tmux\n%s\nthe cursor at %d, %d; the case says\n%s\nand %v", c.name, c.in, show(got), x, y, show(c.screen), c.cursor)
		}
		run("kill-session", "-t", name)
	}
}
