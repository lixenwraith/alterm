// Command alterm is the terminal emulator: a client of the server that owns its
// sessions, drawn in a window or nested in the terminal it was started from.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"runtime"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/server"
	"github.com/lixenwraith/terminal"
	"golang.org/x/term"
)

// The window, in a build that has it (gui.go), and whether that build opens it
// wherever it is started (gui_default.go)
var (
	openWindow      func(config.Config) (terminal.Terminal, error)
	windowByDefault bool
)

func main() {
	window := flag.Bool("window", false, "open a window")
	nested := flag.Bool("nested", false, "draw in the terminal alterm was started from")
	serve := flag.Bool("server", false, "be the server: a client starts one where none runs")
	flag.Parse()
	cfg := config.Default()
	switch {
	case *serve:
		if err := server.Run(cfg); err != nil {
			fail(err)
		}
		return
	case *window && *nested:
		fail(errors.New("-window and -nested are one or the other"))
	case *window:
		cfg.Frontend = config.FrontendWindow
	case *nested:
		cfg.Frontend = config.FrontendNested
	}
	onTerminal := term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))
	display := runtime.GOOS == "windows" || os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""
	front, err := choose(cfg.Frontend, openWindow != nil, windowByDefault, onTerminal, display)
	if err != nil {
		fail(err)
	}
	open := func() (terminal.Terminal, error) { return terminal.New(), nil }
	if front == config.FrontendWindow {
		open = func() (terminal.Terminal, error) { return openWindow(cfg) }
	}
	if err := client.Run(open, cfg); err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "alterm:", err)
	os.Exit(1)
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
