package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// act is what a command for a script does, as its arguments say, and acts runs it
var act func(cfg config.Config) error

func acts(cfg config.Config, _ client.Ask) error { return act(cfg) }

// sides and layouts are what a script calls them
var (
	sides   = map[string]uint8{"left": wire.SideLeft, "right": wire.SideRight, "up": wire.SideAbove, "down": wire.SideBelow}
	layouts = map[string]int{"beside": wire.LayBeside, "below": wire.LayBelow, "tiled": wire.LayTiled, "main": wire.LayMain}
)

// here is the session a command is run in, 0 for none
func here() uint32 {
	id, _ := strconv.ParseUint(os.Getenv("ALTERM_SESSION"), 10, 32)
	return uint32(id)
}

// numbered is the session id names, which every number but 0 is
func numbered(id string) (uint32, error) {
	n, err := strconv.ParseUint(id, 10, 32)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("%s is no session's id", id)
	}
	return uint32(n), nil
}

// options reads the options that set names, which are ahead of the other arguments, and returns those
func options(args []string, set func(f *flag.FlagSet)) ([]string, error) {
	f := flag.NewFlagSet("", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	set(f)
	err := f.Parse(args)
	return f.Args(), err
}

// onPane is the parse of a command on a pane, which -pane names, or that it is run in: options of
// its own that set names, and what it does with the rest
func onPane(set func(f *flag.FlagSet), does func(pane uint32, args []string) (func(cfg config.Config) error, error)) func(*client.Ask, []string) error {
	return func(_ *client.Ask, args []string) error {
		pane := here()
		args, err := options(args, func(f *flag.FlagSet) {
			f.Func("pane", "", func(id string) (err error) {
				pane, err = numbered(id)
				return err
			})
			if set != nil {
				set(f)
			}
		})
		if err != nil {
			return err
		}
		if pane == 0 {
			return errors.New("it is run in no pane, and takes one by -pane")
		}
		act, err = does(pane, args)
		return err
	}
}

// groupName is why name can be none of a group's
func groupName(name string) error {
	if name == "" || len(name) > wire.MaxName || !utf8.ValidString(name) || strings.ContainsFunc(name, unicode.IsControl) {
		return errors.New("-group takes a group's name")
	}
	return nil
}

// started prints the number of a session that a script started
func started(id uint32, err error) error {
	if err == nil {
		_, err = fmt.Println(id)
	}
	return err
}

func splitArgs() func(*client.Ask, []string) error {
	stay := false
	return onPane(func(f *flag.FlagSet) { f.BoolVar(&stay, "d", false, "") }, func(pane uint32, args []string) (func(config.Config) error, error) {
		if len(args) == 0 || sides[args[0]] == 0 {
			return nil, errors.New("it takes a side: left, right, up or down")
		}
		return func(cfg config.Config) error { return started(client.Split(cfg, pane, sides[args[0]], stay, args[1:])) }, nil
	})
}

func typeArgs() func(*client.Ask, []string) error {
	enter, wait := false, false
	return onPane(func(f *flag.FlagSet) {
		f.BoolVar(&enter, "enter", false, "")
		f.BoolVar(&wait, "wait", false, "")
	}, func(pane uint32, args []string) (func(config.Config) error, error) {
		if len(args) != 1 {
			return nil, errors.New("it takes one text, or - for its standard input")
		}
		var text io.Reader = strings.NewReader(args[0])
		if args[0] == "-" {
			text = os.Stdin
		}
		var keys []terminal.Event
		if enter {
			keys = append(keys, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEnter})
		}
		return func(cfg config.Config) error { return client.Type(cfg, pane, text, keys, wait) }, nil
	})
}

func pressArgs(pane uint32, args []string) (func(config.Config) error, error) {
	var keys []terminal.Event
	for _, arg := range args {
		k, err := config.ParseChord(arg)
		if err != nil {
			return nil, err
		}
		if (k == config.Chord{}) || terminal.LoneKey(k.Key) {
			return nil, fmt.Errorf("%q is no key that a program reads", arg)
		}
		ev := terminal.Event{Type: terminal.EventKey, Key: k.Key, Rune: k.Rune, Modifiers: k.Mods}
		if up := unicode.ToUpper(k.Rune); k.Mods&terminal.ModShift != 0 && up != k.Rune { // as a keyboard types it
			ev.Rune, ev.Modifiers = up, k.Mods&^terminal.ModShift
		}
		keys = append(keys, ev)
	}
	if len(keys) == 0 {
		return nil, errors.New("it takes a key or more, as the settings name them")
	}
	return func(cfg config.Config) error { return client.Type(cfg, pane, strings.NewReader(""), keys, false) }, nil
}

func readArgs() func(*client.Ask, []string) error {
	rows, all := client.Rows{}, false
	return onPane(func(f *flag.FlagSet) {
		f.IntVar(&rows.From, "from", 0, "")
		f.IntVar(&rows.To, "to", client.Newest, "")
		f.BoolVar(&all, "all", false, "")
		f.BoolVar(&rows.Join, "join", false, "")
		f.BoolVar(&rows.Styles, "styles", false, "")
	}, func(pane uint32, args []string) (func(config.Config) error, error) {
		if all {
			rows.From, rows.To = client.Oldest, client.Newest
		}
		rows.From, rows.To = max(rows.From, client.Oldest), min(rows.To, client.Newest)
		return func(cfg config.Config) error { return client.Read(cfg, pane, rows, os.Stdout) }, none(nil, args)
	})
}

func factsArgs(pane uint32, args []string) (func(config.Config) error, error) {
	for _, name := range args {
		if names := client.FactNames(); !slices.Contains(names, name) {
			return nil, fmt.Errorf("%s is none of what there is to tell: %s", name, strings.Join(names, ", "))
		}
	}
	return func(cfg config.Config) error { return client.Facts(cfg, pane, args, os.Stdout) }, nil
}

func focusArgs(pane uint32, args []string) (func(config.Config) error, error) {
	return func(cfg config.Config) error { return client.Focus(cfg, pane) }, none(nil, args)
}

func swapArgs(pane uint32, args []string) (func(config.Config) error, error) {
	if len(args) != 1 {
		return nil, errors.New("it takes the id of the session to change places with")
	}
	with, err := numbered(args[0])
	return func(cfg config.Config) error { return client.Swap(cfg, pane, with) }, err
}

func sendArgs() func(*client.Ask, []string) error {
	group, tab := "", 0
	return onPane(func(f *flag.FlagSet) {
		group, tab = "", 0
		f.Func("group", "", func(name string) error {
			group = name
			return groupName(name)
		})
		f.Func("tab", "", func(n string) (err error) {
			if tab, err = strconv.Atoi(n); err != nil || tab < 1 {
				err = errors.New("-tab takes a tab's place, from 1")
			}
			return err
		})
	}, func(pane uint32, args []string) (func(config.Config) error, error) {
		if len(args) == 0 {
			return func(cfg config.Config) error { return client.Send(cfg, pane, 0, 0, group, tab) }, nil
		}
		if len(args) != 2 || sides[args[0]] == 0 || group != "" || tab != 0 {
			return nil, errors.New("it takes a side, left, right, up or down, and a session's id, or else -group, -tab or both")
		}
		to, err := numbered(args[1])
		return func(cfg config.Config) error { return client.Send(cfg, pane, sides[args[0]], to, "", 0) }, err
	})
}

func layoutArgs(pane uint32, args []string) (func(config.Config) error, error) {
	if len(args) != 1 || layouts[args[0]] == 0 {
		return nil, errors.New("it takes a layout: beside, below, tiled or main")
	}
	return func(cfg config.Config) error { return client.Lay(cfg, pane, layouts[args[0]]) }, nil
}

func syncArgs(pane uint32, args []string) (func(config.Config) error, error) {
	if len(args) != 1 || args[0] != "on" && args[0] != "off" {
		return nil, errors.New("it takes on or off")
	}
	return func(cfg config.Config) error { return client.Sync(cfg, pane, args[0] == "on") }, nil
}
