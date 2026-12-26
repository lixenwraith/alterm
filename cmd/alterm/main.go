// Command alterm is the terminal emulator: a client of the server that owns its
// sessions, drawn in a window or nested in the terminal it was started from.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/server"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
	"golang.org/x/term"
)

// The window, in a build that has it (gui.go), as the settings have it, an error beside it
// what of them it opened without; and whether that build opens it wherever it is started
// (gui_default.go)
var (
	openWindow      func(cfg config.Config) (terminal.Terminal, error)
	windowByDefault bool
)

// asked is the front end a flag asks for, ahead of the settings', FrontendAuto for none
var asked config.Frontend

// verb is a command of alterm's, after its flags: the arguments it takes as
// usage shows them, what it does, how it reads them and what it runs
type verb struct {
	name, args, does string
	parse            func(ask *client.Ask, args []string) error
	run              func(cfg config.Config, ask client.Ask) error
}

// verbs are alterm's commands; the first, of no name, is alterm alone
var verbs = [...]verb{
	{"", "", "show the newest session, or a new one where none runs", none, show},
	{"attach", "<id>", "show session id", session, show},
	{"new", "[command]", "show a new session running command, the shell with none", func(ask *client.Ask, args []string) error {
		if ask.New = true; len(args) > 0 {
			ask.Argv = args
		}
		return nil
	}, show},
	{"ls", "", "list the groups, their tabs and the sessions in those", none, func(cfg config.Config, _ client.Ask) error {
		lines, err := list(cfg)
		for _, l := range lines {
			fmt.Println(l)
		}
		return err
	}},
	{"kill", "<id>", "end session id", session, func(cfg config.Config, ask client.Ask) error {
		return client.Kill(cfg, ask.Session)
	}},
	{"replace", "", "put this alterm in the running server's place, its sessions kept", none, func(cfg config.Config, _ client.Ask) error {
		said, err := client.Replace(cfg)
		if err == nil {
			fmt.Println(said)
		}
		return err
	}},
}

func main() {
	window := flag.Bool("window", false, "open a window")
	nested := flag.Bool("nested", false, "draw in the terminal alterm was started from")
	serve := flag.Bool("server", false, "be the server: a client starts one where none runs")
	file := flag.String("config", "", "read the settings from `file`, not "+config.Path())
	flag.Usage = usage
	flag.Parse()
	args := flag.Args()
	if *serve {
		args = nil // the server's own, where another starts it
	}
	v, ask, err := parse(args)
	switch {
	case err != nil:
		fmt.Fprintln(os.Stderr, "alterm:", err)
		usage()
		os.Exit(2)
	case *window && *nested:
		fail(errors.New("-window and -nested are one or the other"))
	}
	cfg, err := config.Load(*file)
	if err != nil {
		fail(err)
	}
	run := v.run
	switch {
	case *serve:
		run = func(cfg config.Config, _ client.Ask) error { return server.Run(cfg, flag.Args()...) }
	case *window:
		asked = config.FrontendWindow
	case *nested:
		asked = config.FrontendNested
	}
	if err := run(cfg, ask); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "alterm:", err)
	os.Exit(1)
}

func usage() {
	w := flag.CommandLine.Output()
	fmt.Fprintln(w, "usage: alterm [-config file] [-window | -nested] [command]")
	for _, v := range verbs {
		fmt.Fprintf(w, "  %-22s %s\n", strings.Join(strings.Fields("alterm "+v.name+" "+v.args), " "), v.does)
	}
	flag.PrintDefaults()
}

// parse is the verb args name and what it asks of the server
func parse(args []string) (verb, client.Ask, error) {
	name := ""
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	i := slices.IndexFunc(verbs[:], func(v verb) bool { return v.name == name })
	if i < 0 {
		return verb{}, client.Ask{}, fmt.Errorf("no command %q", name)
	}
	var ask client.Ask
	if err := verbs[i].parse(&ask, args); err != nil {
		return verb{}, client.Ask{}, fmt.Errorf("%s: %w", name, err)
	}
	return verbs[i], ask, nil
}

// none takes no argument
func none(_ *client.Ask, args []string) error {
	if len(args) > 0 {
		return fmt.Errorf("%q is past what it takes", args[0])
	}
	return nil
}

// session takes a session's id, a number from 1
func session(ask *client.Ask, args []string) error {
	if len(args) != 1 {
		return errors.New("it takes a session's id")
	}
	id, err := strconv.ParseUint(args[0], 10, 32)
	if err != nil || id == 0 {
		return fmt.Errorf("%q is no session's id", args[0])
	}
	ask.Session = uint32(id)
	return nil
}

// listWait bounds how long the server takes to tell of its sessions
const listWait = 5 * time.Second

// list is a line for each of the server's groups, tabs and sessions, as alterm ls prints them
func list(cfg config.Config) ([]string, error) {
	if _, err := client.List(cfg); err != nil { // in whose words it is said that the server cannot be asked
		return nil, err
	}
	conn, err := net.Dial("unix", config.Socket())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(listWait))
	var buf []byte
	for _, m := range []wire.Message{&wire.Hello{}, &wire.Watch{}, &wire.List{}} {
		buf = wire.Append(buf, m)
	}
	if _, err := conn.Write(buf); err != nil {
		return nil, err
	}
	var tree *wire.Tree
	var sessions *wire.Sessions
	for buf = buf[:0]; tree == nil || sessions == nil; {
		kind, payload, rest, err := wire.Next(buf)
		if kind == 0 && err == nil {
			read := make([]byte, 64<<10)
			n, err := conn.Read(read)
			if buf = append(buf, read[:n]...); err != nil {
				return nil, fmt.Errorf("the server's sessions: %w", err)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		m, err := wire.Parse(kind, payload)
		if err != nil {
			return nil, err
		}
		switch m := m.(type) {
		case *wire.Tree:
			tree = m
		case *wire.Sessions:
			sessions = m
		}
		buf = rest
	}
	return lines(tree, sessions.List), nil
}

// lines are those of ls: a group's its name, a tab's its place in that and its name, and a
// session's its number first, as attach and kill take it
func lines(all *wire.Tree, sessions []wire.Session) (out []string) {
	var tree wire.Tree
	all.Apply(&tree) // each group's tabs behind one another then, and each tab's panes
	for _, g := range tree.Groups {
		out = append(out, g.Name)
		for i, t := range tree.Tabs[:len(g.Tabs)] {
			says := []string{strings.TrimRight(fmt.Sprintf("  %d %s", i+1, t.Name), " ")}
			if t.ID == g.Shown {
				says = append(says, "shown")
			}
			out = append(out, strings.Join(says, ", "))
			for _, part := range t.Parts {
				if part.Of == 0 {
					out = append(out, entry(&tree.Panes[0], &t, sessions))
					tree.Panes = tree.Panes[1:]
				}
			}
		}
		tree.Tabs = tree.Tabs[len(g.Tabs):]
	}
	return out
}

// entry is the line of session p of tab t
func entry(p *wire.Pane, t *wire.Tab, sessions []wire.Session) string {
	dir := strings.Map(func(r rune) rune { // a path may hold what a terminal would act on
		if r == utf8.RuneError || unicode.IsControl(r) {
			return '?'
		}
		return r
	}, p.Dir)
	says, title := []string{fmt.Sprintf("    %d: %s in %s", p.ID, p.Program, dir)}, ""
	if i := slices.IndexFunc(sessions, func(s wire.Session) bool { return s.ID == p.ID }); i >= 0 { // it has not ended since
		s := sessions[i]
		says = append(says, fmt.Sprintf("%dx%d", s.Cols, s.Rows), fmt.Sprintf("%d attached", s.Clients))
		if s.Title != "" {
			title = ": " + s.Title
		}
	}
	for _, mark := range [...]struct {
		is   bool
		says string
	}{{t.Focus == p.ID && len(t.Parts) > 1, "focused"}, {t.Focus == p.ID && t.Fill, "filling its tab"}, {p.Wrote, "output unseen"}, {p.Rang, "its bell rang"}} {
		if mark.is {
			says = append(says, mark.says)
		}
	}
	return strings.Join(says, ", ") + title
}

// show is a client in the front end the settings, the flags, this build and
// this start choose, a terminal it is nested in under a guard
func show(cfg config.Config, ask client.Ask) error {
	onTerminal := func() bool { return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) }
	display := runtime.GOOS == "windows" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	front, err := choose(cmp.Or(asked, cfg.Frontend), openWindow != nil, windowByDefault, onTerminal(), display)
	if err != nil {
		return err
	}
	if front == config.FrontendWindow {
		return client.Run(func() (terminal.Terminal, error) { return openWindow(cfg) }, cfg, ask)
	}
	// A terminal that goes is a read or a write that fails, and a signal, in any order. The
	// signal is held: one that comes last would end alterm ahead of its words.
	if !signal.Ignored(syscall.SIGHUP) {
		signal.Notify(make(chan os.Signal, 1), syscall.SIGHUP)
	}
	err = client.Run(func() (terminal.Terminal, error) {
		t := terminal.New()
		return t, client.Guard(t)
	}, cfg, ask)
	if err == nil && !onTerminal() {
		err = client.ErrGone // the signal came first, which ends a client in silence, as a kill does
	}
	return err
}

// choose is the front end a client draws in: the one asked for where this build
// and this start have it, else the window in a build that opens it by default,
// else nested from a terminal and the window from a desktop
func choose(asked config.Frontend, hasWindow, windowDefault, onTerminal, display bool) (config.Frontend, error) {
	switch {
	case asked == config.FrontendWindow && !hasWindow:
		return 0, errors.New("this build has no window")
	case asked == config.FrontendNested && !onTerminal:
		return 0, errors.New("not started from a terminal to nest in")
	case asked != config.FrontendAuto:
		return asked, nil
	case hasWindow && windowDefault, hasWindow && !onTerminal && display:
		return config.FrontendWindow, nil
	case onTerminal:
		return config.FrontendNested, nil
	}
	return 0, errors.New("started from no terminal, and no display to open a window on")
}
