package main

import (
	"reflect"
	"testing"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
)

// The front end is the one asked for, where the build and the start have it;
// unasked, a build that has both nests from a terminal and opens the window
// from a desktop, and a desktop's build opens the window either way
func TestTheFrontEndFollowsTheAskTheBuildAndTheStart(t *testing.T) {
	const auto, window, nested = config.FrontendAuto, config.FrontendWindow, config.FrontendNested
	for _, c := range []struct {
		name                                         string
		asked                                        config.Frontend
		hasWindow, byDefault, onTerminal, hasDisplay bool
		want                                         config.Frontend
		refused                                      bool
	}{
		{"both, from a terminal", auto, true, false, true, true, nested, false},
		{"both, from a desktop", auto, true, false, false, true, window, false},
		{"both, from neither", auto, true, false, false, false, 0, true},
		{"the desktop's, from a terminal", auto, true, true, true, true, window, false},
		{"the desktop's, asked to nest", nested, true, true, true, true, nested, false},
		{"nested alone, from a terminal", auto, false, false, true, true, nested, false},
		{"nested alone, from a desktop", auto, false, false, false, true, 0, true},
		{"nested alone, asked for the window", window, false, false, true, true, 0, true},
		{"both, asked for the window from a terminal", window, true, false, true, true, window, false},
		{"both, asked to nest from a desktop", nested, true, false, false, true, 0, true},
	} {
		got, err := choose(c.asked, c.hasWindow, c.byDefault, c.onTerminal, c.hasDisplay)
		if got != c.want || (err != nil) != c.refused {
			t.Errorf("%s: front end %d, %v; want %d, refused %v", c.name, got, err, c.want, c.refused)
		}
	}
}

// The arguments after the flags name a command and what it asks of the server,
// or are refused
func TestTheArgumentsNameACommand(t *testing.T) {
	for _, c := range []struct {
		args []string
		verb string
		ask  client.Ask
	}{
		{nil, "", client.Ask{}},
		{[]string{"attach", "12"}, "attach", client.Ask{Session: 12}},
		{[]string{"new"}, "new", client.Ask{New: true}},
		{[]string{"new", "vim", "-u", "NONE"}, "new", client.Ask{New: true, Argv: []string{"vim", "-u", "NONE"}}},
		{[]string{"ls"}, "ls", client.Ask{}},
		{[]string{"kill", "3"}, "kill", client.Ask{Session: 3}},
	} {
		if v, ask, err := parse(c.args); err != nil || v.name != c.verb || !reflect.DeepEqual(ask, c.ask) {
			t.Errorf("%q: %q, %+v, %v; want %q, %+v", c.args, v.name, ask, err, c.verb, c.ask)
		}
	}
	for _, args := range [][]string{{"attach"}, {"attach", "x"}, {"attach", "0"}, {"kill", "1", "2"}, {"ls", "-l"}, {"run"}} {
		if v, _, err := parse(args); err == nil {
			t.Errorf("%q: read as %q", args, v.name)
		}
	}
}
