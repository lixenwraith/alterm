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
	"strings"
	"syscall"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/server"
	"github.com/lixenwraith/terminal"
	"golang.org/x/term"
)

// The window, in a build that has it (gui.go), as the settings have it, an error beside it
// what of them it opened without; and whether that build opens it wherever it is started
// (gui_default.go)
var (
	openWindow      func(cfg config.Config, again *client.Again) (terminal.Terminal, error)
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
	{"new", "[-d] [-group name] [command]", "show a new tab running command, the shell with none, in the group shown last, or in the one named, made where there is none; with -d show nothing and print its session's id", fresh, begin},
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
	{"kill", "[group | id]", "end every session of a group, by its name, or session id, or the one it is run in", killed, end},
	{"update", "[server | client]", "put this alterm in the running server's place, its sessions kept, and then have every window and nested client start again as it; or the server alone, or the clients of a server that is this alterm already", updated, acts},
	{"settings", "[-n]", "make the settings file, or add to it the keys it lacks, and say what was done; with -n say it alone", func(_ *client.Ask, args []string) error {
		if dry = len(args) > 0 && args[0] == "-n"; dry {
			args = args[1:]
		}
		return none(nil, args)
	}, nil},

	// For a script, each on the pane it is run in or that -pane names by its session's id
	{"split", "[-pane id] [-d] <side> [command]", "start command, the shell with none, in a pane left, right, up or down of one, and print its session's id; with -d the focus stays, and the tab shown", splitArgs(), acts},
	{"type", "[-pane id] [-wait] [-enter] <text | ->", "type a text, its bytes as they are, or what comes in by standard input; with -wait once a shell reads a line there, with -enter and Enter behind it", typeArgs(), acts},
	{"press", "[-pane id] <key>...", "press keys, as the settings name them", onPane(nil, pressArgs), acts},
	{"read", "[-pane id] [-from n] [-to n] [-all] [-join] [-styles]", "print the screen's rows, or those from one to another, 0 the screen's first and history's below it, or all; with -join a line that wraps as one, with -styles what draws them", readArgs(), acts},
	{"facts", "[-pane id] [name]...", "print what there is to tell of a pane, a name and its value in a line, or of those named the values alone", onPane(nil, factsArgs), acts},
	{"focus", "[-pane id]", "give a pane the focus, and show its tab", onPane(nil, focusArgs), acts},
	{"swap", "[-pane id] <id>", "have two panes change places", onPane(nil, swapArgs), acts},
	{"send", "[-pane id] [-group name] [-tab n] | <side> <id>", "send a pane to a tab of its own, the last of its group or of the one named, or to the nth there, or to a side of another", sendArgs(), acts},
	{"layout", "[-pane id] <beside | below | tiled | main>", "have the panes of a tab lie side by side, one below another, in rows, or the pane at the left and the rest at its right", onPane(nil, layoutArgs), acts},
	{"sync", "[-pane id] <on | off>", "have what is typed in one pane of a tab typed in each, or no more", onPane(nil, syncArgs), acts},
}

func main() {
	window := flag.Bool("window", false, "open a window")
	nested := flag.Bool("nested", false, "draw in the terminal alterm was started from")
	serve := flag.Bool("server", false, "be the server: a client starts one where none runs")
	anyway := flag.Bool("anyway", false, "with -server, go on without what the settings are refused for, as the client that started it does")
	again := flag.Int("again", 0, "be the client that an update starts again, which was as the file at this `descriptor` says")
	file := flag.String("config", "", "read the settings from `file`, not "+config.Path()+", nor where there is none ./alterm.toml")
	version := flag.Bool("version", false, "say which alterm this is, and which the server is that runs")
	flag.Usage = usage
	flag.Parse()
	if *version {
		fmt.Println("alterm " + core.Spoken(core.Build))
		if is := client.Server(config.Default()); is != "" {
			fmt.Println("server " + is)
		}
		return
	}
	args := flag.Args()
	if *serve {
		args = nil // the server's own, where another starts it
	}
	v, ask, err := parse(args)
	switch {
	case err != nil:
		if fmt.Fprintln(os.Stderr, "alterm:", err); v.name != "" {
			fmt.Fprintln(os.Stderr, "usage:", v)
		} else {
			usage()
		}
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
	switch shows := act == nil && slices.Contains([]string{"", "attach", "new"}, v.name); {
	case err == nil:
	case *serve && *anyway, !*serve && shows: // the strip says why: a desktop shows nobody the words of what does not start
		cfg = config.LoadRest(*file, err)
	default:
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
	if *again > 0 {
		if ask.Again, err = client.ReadAgain(os.NewFile(uintptr(*again), "again")); err != nil {
			ask.Again, cfg.Says = new(client.Again), err.Error()
		}
	}
	err = run(cfg, ask)
	if as, ok := errors.AsType[*client.Becomes](err); ok {
		args := []string{map[bool]string{true: "-window", false: "-nested"}[as.Window]}
		if *file != "" {
			args = append(args, "-config", *file)
		}
		err = as.Exec(args...)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "alterm:", err)
	os.Exit(1)
}

// String is how v is given
func (v verb) String() string { return strings.Join(strings.Fields("alterm "+v.name+" "+v.args), " ") }

func usage() {
	w := flag.CommandLine.Output()
	fmt.Fprintln(w, "usage: alterm [-config file] [-window | -nested] [command]")
	for _, v := range verbs {
		if fmt.Fprintf(w, "  %-36s", v); len(v.String()) > 36 {
			fmt.Fprintf(w, "\n  %36s", "")
		}
		fmt.Fprintf(w, " %s\n", v.does)
	}
	flag.PrintDefaults()
}

// parse is the verb args name, where there is one, and what it asks of the server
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
		return verbs[i], client.Ask{}, fmt.Errorf("%s: %w", name, err)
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
	id, err := numbered(args[0])
	ask.Session = id
	return err
}

// updated takes what of alterm is updated, the server and then its clients where nothing is named
func updated(_ *client.Ask, args []string) error {
	steps := []func(config.Config) (string, error){client.UpdateServer, client.UpdateClients}
	switch what := strings.Join(args, " "); {
	case len(args) == 0:
	case what == "server":
		steps = steps[:1]
	case what == "client":
		steps = steps[1:]
	default:
		return errors.New("it takes server, client or nothing")
	}
	act = func(cfg config.Config) error {
		for _, step := range steps {
			said, err := step(cfg)
			if err != nil {
				return err
			}
			fmt.Println(said)
		}
		return nil
	}
	return nil
}

// killed is named, or with nothing named the session it is run in
func killed(ask *client.Ask, args []string) error {
	if ask.Session = here(); len(args) == 0 && ask.Session != 0 {
		return nil
	}
	ask.Session = 0
	return named(ask, args)
}

// fresh takes a group's name behind -group, whether nothing is to be shown, and a command
func fresh(ask *client.Ask, args []string) error {
	hidden := false
	args, err := options(args, func(f *flag.FlagSet) {
		f.BoolVar(&hidden, "d", false, "")
		f.Func("group", "", func(name string) error {
			ask.Group = name
			return groupName(name)
		})
	})
	if ask.New = true; len(args) > 0 {
		ask.Argv = args
	}
	if act = nil; hidden {
		act = func(cfg config.Config) error { return started(client.New(cfg, ask.Group, here(), ask.Argv)) }
	}
	return err
}

// end ends the sessions of a group, or one
func end(cfg config.Config, ask client.Ask) error {
	if ask.Session != 0 {
		return client.End(cfg, ask.Session)
	}
	return client.Kill(cfg, ask)
}

// begin is show, or what fresh found for a script to do
func begin(cfg config.Config, ask client.Ask) error {
	if act != nil {
		return act(cfg)
	}
	return show(cfg, ask)
}

// settle brings the settings file named, or with "" the user's own, up to this alterm's, and says
// what that did, line by line
func settle(file string) error {
	up, err := config.Upgrade(file, dry)
	switch {
	case err != nil:
		return err
	case up.Made:
		fmt.Println(up.File + ": made, every key at its default")
	case up.Was != "":
		fmt.Printf("%s: written anew, as alterm has its settings since v0.50.0, with the values it had; as it was it is %s\n", up.File, up.Was)
	case len(up.Did) == 0:
		fmt.Println(up.File + ": it has every key")
	default:
		fmt.Println(up.File + ":")
	}
	for _, c := range up.Did {
		fmt.Println("  " + c.String())
	}
	return nil
}

// show is a client in the front end the settings, the flags, this build and
// this start choose, a terminal it is nested in under a guard
func show(cfg config.Config, ask client.Ask) error {
	if cfg.Refused != nil { // a script goes over a file that is taken whole
	} else if over, err := cfg.Scripted(); err == nil {
		cfg = over
	} else {
		cfg.Says = err.Error()
	}
	if ask.Again == nil && !ask.New && ask.Group == "" && ask.Session == 0 {
		ask.First = cfg.First
	}
	onTerminal := func() bool { return term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd())) }
	display := runtime.GOOS == "windows" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	if onTerminal() && os.Getenv("TERM") == "linux" { // a text console, whose user may have a display named that is on another
		display = false
	}
	front, err := choose(asked, cfg.Frontend, openWindow != nil, windowByDefault, onTerminal(), display)
	if err != nil {
		return err
	}
	if front == config.FrontendWindow {
		none := false
		err := client.Run(func() (terminal.Terminal, error) {
			t, err := openWindow(cfg, ask.Again)
			none = t == nil
			return t, err
		}, cfg, ask)
		if !none || asked == config.FrontendWindow || !onTerminal() {
			return err
		} // else the display it names is not there, and the terminal is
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

// choose is the front end a client draws in: the one a flag asks for, or else the settings, where this build
// and this start have it, else the window in a build that opens it by default,
// else nested from a terminal and the window from a desktop. The settings are one user's wherever they log in: a window
// of theirs is no word against a text console, which has no display, nor against a build that has none.
func choose(flag, set config.Frontend, hasWindow, windowDefault, onTerminal, display bool) (config.Frontend, error) {
	if flag == config.FrontendAuto && set == config.FrontendWindow && (!display || !hasWindow) && onTerminal {
		return config.FrontendNested, nil
	}
	switch asked := cmp.Or(flag, set); {
	case asked == config.FrontendWindow && !hasWindow:
		return 0, errors.New("this build has no window")
	case asked == config.FrontendNested && !onTerminal:
		return 0, errors.New("not started from a terminal to nest in")
	case asked != config.FrontendAuto:
		return asked, nil
	case hasWindow && windowDefault && (display || !onTerminal), hasWindow && !onTerminal && display:
		return config.FrontendWindow, nil
	case onTerminal:
		return config.FrontendNested, nil
	}
	return 0, errors.New("started from no terminal, and no display to open a window on")
}
