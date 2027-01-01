package config

import (
	"errors"
	"math/bits"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/lixenwraith/toml"
)

// Features are of what alterm does beside being a terminal those that a user may turn off, a bit each
type Features uint8

const (
	FeatureGroups Features = 1 << iota
	FeatureTabs
	FeaturePanes
	FeatureStrip    // the strip has a row, and is not shown for what it has to say alone
	FeatureSessions // programs go on with no window that shows them, and are brought back by the next server

	FeaturePassthrough // the keys pressed alone, with no prefix, are the program's: the one that is off by default
)

// parted are those that part what alterm shows, which the prefix and the list of all of it are for
const parted = FeatureGroups | FeatureTabs | FeaturePanes

// features are each one's name in the settings file, in the order of their bits
var features = [...]string{"groups", "tabs", "panes", "strip", "sessions", "passthrough"}

// Usual reports whether f, as what is off, leaves every command and key there
func (f Features) Usual() bool { return f == FeaturePassthrough }

// name is what the settings call f, one of them
func (f Features) name() string { return features[bits.TrailingZeros8(uint8(f))] }

// String is the names of those in f, as a sentence has them
func (f Features) String() string {
	var all []string
	for i, name := range features {
		if f&(1<<i) != 0 {
			all = append(all, name)
		}
	}
	if n := len(all); n > 1 {
		return strings.Join(all[:n-1], ", ") + " and " + all[n-1]
	}
	return strings.Join(all, "")
}

// Is says that those in f are on, or off
func (f Features) Is(on bool) string {
	is := map[bool]string{true: "on", false: "off"}[on]
	switch f {
	case FeatureStrip:
		return "the strip is " + is
	case FeaturePassthrough:
		return "passthrough is " + is
	}
	return f.String() + " are " + is
}

// Lacking is Is of one that is off as a command says it that is not done for that
func (f Features) Lacking() string { return strings.TrimSuffix(f.Is(false), "off") + "turned off" }

// off is the features that f turns off
func (f *file) off() (off Features) {
	is := &f.Features
	for i, on := range [...]bool{is.Groups, is.Tabs, is.Panes, is.Strip, is.Sessions, is.Passthrough} {
		if !on {
			off |= 1 << i
		}
	}
	return off
}

// needs is the features that a command makes one more of, and those whose it goes through or changes, of which there may be
// more than one from before the feature was turned off. The list of all, and the pins, are there with any of theirs.
func (cfg *Config) needs(c Command) (makes, of Features, any bool) {
	if c >= Commands {
		if p := &cfg.Programs[c-Commands]; p.Tab && p.By == nil {
			makes = FeatureTabs
		}
		return makes, 0, false
	}
	switch c {
	case CommandNew:
		return FeatureTabs, 0, false
	case CommandSplitRight, CommandSplitDown:
		return FeaturePanes, 0, false
	case CommandSendNew:
		return FeatureTabs, FeaturePanes, false
	case CommandSendGroup:
		return FeatureGroups, FeaturePanes, false
	case CommandMoveGroup:
		return FeatureGroups, FeatureTabs, false
	case CommandMenu, CommandInterrupt, CommandRespawn, CommandPass, CommandKill:
		return 0, 0, false
	case CommandList:
		return 0, parted, true
	case CommandDetach:
		return FeatureSessions, 0, false
	}
	switch commands[c][0].in {
	case inGroup:
		return FeatureGroups, 0, false
	case inTab, inShow:
		return 0, FeatureTabs, false
	case inPane, inLayout:
		return 0, FeaturePanes, false
	case inSend:
		return FeaturePanes, FeatureTabs, false
	case inPin:
		return 0, parted, true
	}
	return 0, 0, false
}

// Lacks is the features that a command needs and that are off, 0 for one that is there: left are those off of which a
// client has more than one yet, whose commands are there until it has not, but for what makes more
func (cfg *Config) Lacks(c Command, left Features) Features {
	makes, of, any := cfg.needs(c)
	lost := makes&cfg.Off | of&cfg.Off&^left
	if any && lost != of {
		return 0
	}
	return lost
}

// led reports whether the keys are opened behind the prefix, by what every terminal sends
func (cfg *Config) led() bool {
	return arrives(cfg.Prefix) && slices.ContainsFunc(cfg.Keys[AfterPrefix][CommandKeys], arrives)
}

// direct reports whether the keys that a command has with no prefix count. Where they pass through it is the ones alone that
// open the keys, and they where nothing else does.
func (cfg *Config) direct(c Command) bool {
	return cfg.Off&FeaturePassthrough != 0 || c == CommandKeys && !cfg.led()
}

// Plain reports whether the prefix, and the keys behind it, are the program's: where nothing is parted that they are for. It
// is so only with a key pressed alone that opens the keys, and that every terminal sends, as there each command is run: with
// none, or where those pass through, the prefix is alterm's.
func (cfg *Config) Plain(left Features, chorded bool) bool {
	return cfg.Off&(parted|FeaturePassthrough) == parted|FeaturePassthrough && left == 0 && cfg.Prefix != Chord{} && chorded && slices.ContainsFunc(cfg.Keys[Alone][CommandKeys], arrives)
}

// Opens reports whether a key opens the keys for a client that goes by cfg, whose keys are as Counted has them: one that
// arrives there, in bytes or not, behind the prefix, or alone where such count
func (cfg *Config) Opens(chorded, bytes bool) bool {
	comes := func(k Chord) bool { return !bytes || k.InBytes(cfg.KeyForm) == "" }
	return chorded && slices.ContainsFunc(cfg.Keys[Alone][CommandKeys], comes) ||
		(cfg.Prefix == Chord{} || comes(cfg.Prefix)) && slices.ContainsFunc(cfg.Keys[AfterPrefix][CommandKeys], comes)
}

// Counted is the keys and the prefix that a client goes by: none of a command that is not there, nor with no prefix where such
// pass through, whose key is the program's; and no prefix where that is
func (cfg *Config) Counted(left Features, chorded bool) (keys [Places]Keys, prefix Chord) {
	if keys, prefix = cfg.Keys, cfg.Prefix; cfg.Off.Usual() {
		return keys, prefix
	}
	for _, at := range [...]Place{AfterPrefix, Alone} {
		keys[at] = slices.Clone(keys[at])
		for c := range keys[at] {
			if alone := at == Alone || cfg.Prefix == (Chord{}); cfg.Lacks(Command(c), left) != 0 || alone && !cfg.direct(Command(c)) {
				keys[at][c] = nil
			}
		}
	}
	if cfg.Plain(left, chorded) {
		prefix = Chord{}
	}
	return keys, prefix
}

// First reports whether alterm starts for the first time for this user, who has no settings yet, and notes that it did: in a
// file of the user's state, as no start writes the settings. Of two at once it is the one, and where nothing can be noted none.
func (cfg *Config) First() bool {
	dir := State(Socket())
	if cfg.File != "" && !cfg.Here || cfg.Script != nil || dir == "" {
		return false
	}
	dir = filepath.Dir(dir)
	if os.MkdirAll(dir, 0o700) != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(dir, "started"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	return err == nil && f.Close() == nil
}

// Switch turns a feature on or off in the settings file that cfg is of, or makes that where there is none: its line, and
// nothing else of it, as Rebind does
func (cfg *Config) Switch(f Features, on bool) (Rebound, error) {
	return cfg.edits(false, func(now *Config, was []byte) (is []byte, takes []string, err error) {
		before, err := taken(was)
		if err != nil {
			return nil, nil, err
		}
		doc, err := toml.ParseDocument(was)
		if err != nil {
			return nil, nil, err
		}
		key := toml.Key{"features", f.name()}
		if err = doc.Set(key, on); err != nil {
			return nil, nil, err
		}
		is = doc.Bytes()
		if lined := realigned(was, is, []string{key.String()}); sameTOML(lined, is) {
			is = lined
		}
		after, err := taken(is)
		if err != nil {
			return nil, nil, err
		}
		want := before.cfg
		if want.Off |= f; on {
			want.Off &^= f
		}
		if !reflect.DeepEqual(want, after.cfg) || !slices.Equal(before.unknown, after.unknown) {
			return nil, nil, errOthers
		}
		then, err := now.with(is)
		if err != nil {
			return nil, nil, err
		}
		if then.closes(); then.Off&f != want.Off&f {
			return nil, nil, errors.New("alterm.lua sets it")
		}
		return is, nil, nil
	})
}
