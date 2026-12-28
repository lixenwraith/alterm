// Command alterm is the terminal emulator: a client of the server that owns its
// sessions, drawn in a window or nested in the terminal it was started from.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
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

// asked is the front end a flag asks for, ahead of the settings', FrontendAuto for none, and dry
// whether settings writes nothing
var (
	asked config.Frontend
	dry   bool
)

// verb is a command of alterm's, after its flags: the arguments it takes as
// usage shows them, what it does, how it reads them and what it runs, nil for settings, which
// is run with none read
type verb struct {
	name, args, does string
	parse            func(ask *client.Ask, args []string) error
	run              func(cfg config.Config, ask client.Ask) error
}

// verbs are alterm's commands; the first, of no name, is alterm alone
var verbs = [...]verb{
	{"", "", "show the group shown last, or a new one, main, where there is none", none, show},
	{"attach", "<group | id>", "show a group, by its name, or session id", named, show},
	{"new", "[-group name] [command]", "show a new tab running command, the shell with none, in the group shown last, or in the one named, made where there is none", fresh, show},
	{"ls", "", "list the groups, their tabs and the sessions in those, each with its shell's last command, and say once what a start brought back", none, func(cfg config.Config, _ client.Ask) error {
		lines, err := client.List(cfg)
		for _, l := range lines {
			fmt.Println(l)
		}
		// Told once, it is asked for where it is read: a completion lists the groups too
		if err == nil && term.IsTerminal(int(os.Stderr.Fd())) {
			if says := server.Report(); says != "" {
				fmt.Fprintln(os.Stderr, "alterm:", says)
			}
		}
		return err
	}},
	{"kill", "<group | id>", "end every session of a group, by its name, or session id", named, client.Kill},
	{"replace", "", "put this alterm in the running server's place, its sessions kept", none, func(cfg config.Config, _ client.Ask) error {
		said, err := client.Replace(cfg)
		if err == nil {
			fmt.Println(said)
		}
		return err
	}},
	{"settings", "[-n]", "make the settings file, or add to it the keys it lacks, and say what was done; with -n say it alone", func(_ *client.Ask, args []string) error {
		if dry = len(args) > 0 && args[0] == "-n"; dry {
			args = args[1:]
		}
		return none(nil, args)
	}, nil},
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
	if v.run == nil {
		if err := settle(*file); err != nil {
			fail(err)
		}
		return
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
		fmt.Fprintf(w, "  %-36s %s\n", strings.Join(strings.Fields("alterm "+v.name+" "+v.args), " "), v.does)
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

// named takes a group's name, or a session's id, which every number is
func named(ask *client.Ask, args []string) error {
	if len(args) != 1 || args[0] == "" {
		return errors.New("it takes a group's name or a session's id")
	}
	if strings.Trim(args[0], "0123456789") != "" {
		ask.Group = args[0]
		return nil
	}
	id, err := strconv.ParseUint(args[0], 10, 32)
	if err != nil || id == 0 {
		return fmt.Errorf("%s is no session's id", args[0])
	}
	ask.Session = uint32(id)
	return nil
}

// fresh takes a group's name behind -group, and a command
func fresh(ask *client.Ask, args []string) error {
	if len(args) > 0 && (args[0] == "-group" || args[0] == "--group") {
		if len(args) < 2 || args[1] == "" || len(args[1]) > wire.MaxName || !utf8.ValidString(args[1]) || strings.ContainsFunc(args[1], unicode.IsControl) {
			return errors.New("-group takes a group's name")
		}
		ask.Group, args = args[1], args[2:]
	}
	if ask.New = true; len(args) > 0 {
		ask.Argv = args
	}
	return nil
}

// settle brings the settings file named, or with "" the user's own, up to this alterm's, and says
// what that did, line by line
func settle(file string) error {
	file, made, did, err := config.Upgrade(file, dry)
	switch {
	case err != nil:
		return err
	case made:
		fmt.Println(file + ": made, every key at its default")
	case len(did) == 0:
		fmt.Println(file + ": it has every key")
	default:
		fmt.Println(file + ":")
		for _, c := range did {
			fmt.Println("  " + c.String())
		}
	}
	return nil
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
