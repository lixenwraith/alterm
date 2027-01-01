package client

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// lacks is why a command of the command line's is not done, where it needs a feature that is off
func lacks(cfg *config.Config, f config.Features) error {
	if off := cfg.Off & f; off != 0 {
		return errors.New(off.Lacking())
	}
	return nil
}

// lacks is why no tab is started as is asked for, where a feature is off: in a group that is named, or as a second one
func (a Ask) lacks(cfg *config.Config, t *wire.Tree) error {
	switch named := func(g wire.Group) bool { return a.Group == "" || g.Name == a.Group }; {
	case !a.New:
		return nil
	case a.Group != "" && cfg.Off&config.FeatureGroups != 0:
		return lacks(cfg, config.FeatureGroups)
	case cfg.Off&config.FeatureGroups == 0 && slices.ContainsFunc(t.Groups, named):
		return lacks(cfg, config.FeatureTabs)
	}
	return nil
}

// ownGroup is the group of a client that shows none but its own, by its name: of those there are one that no client shows,
// that shown last ahead of any, or else, and for a new tab, one to be made
func ownGroup(cfg config.Config, fresh bool) string {
	name := fmt.Sprintf("window-%d", os.Getpid())
	conn, _, tree, sessions, err := survey(cfg)
	if err != nil { // which who shows the group is told as well
		return name
	}
	conn.Close()
	order := slices.Clone(tree.Order)
	if i := slices.Index(order, tree.Last); i > 0 {
		order = slices.Insert(slices.Delete(order, i, i+1), 0, tree.Last)
	}
	shown := map[uint32]bool{}
	for _, s := range sessions {
		if g, _ := placeOf(tree, s.ID); g != nil && s.Clients > 0 {
			shown[g.ID] = true
		}
	}
	for _, id := range order {
		if g := entry(tree.Groups, id, func(g *wire.Group) uint32 { return g.ID }); !fresh && g != nil && !shown[id] {
			return g.Name
		}
	}
	for slices.ContainsFunc(tree.Groups, func(g wire.Group) bool { return g.Name == name }) { // of one with this number before
		name += "-"
	}
	return name
}

// isOff reports whether a feature is off, and nothing left of it from before that
func (c *client) isOff(f config.Features) bool { return c.cfg.Off&^c.remains&f != 0 }

// whole is the settings with every key they have, and with the features as the file has them by now
func (c *client) whole() config.Config {
	cfg := c.cfg
	cfg.Keys, cfg.Prefix, cfg.Off = c.given, c.leads, cfg.Off^c.unread
	return cfg
}

// remain is of what is off that there is more than one of yet, tabs, or panes in the one shown
func (c *client) remain() (left config.Features) {
	if c.tabs > 1 {
		left |= c.cfg.Off & config.FeatureTabs
	}
	if len(c.tab.Parts) > 1 {
		left |= c.cfg.Off & config.FeaturePanes
	}
	return left
}

// counts has the client go by the keys that there are: one of a command that needs what is off is its program's, but while
// there is more than one tab, or pane in a tab, from before that
func (c *client) counts() {
	c.remains = c.remain()
	cfg := c.cfg
	cfg.Keys, cfg.Prefix = c.given, c.leads
	c.plain = cfg.Plain(c.remains, c.chorded)
	c.cfg.Keys, c.cfg.Prefix = cfg.Counted(c.remains, c.chorded)
	c.prefix, c.leading = c.cfg.Prefix.String(), c.leading && !c.plain
	c.tapped, c.tap = c.cfg.Taps(c.chorded), tap{}
}

// recounts is counts where what is left of a feature that is off is another by now, and else nothing: a modifier may be
// tapped the first of two times
func (c *client) recounts() {
	if c.remain() == c.remains {
		return
	}
	was := c.prefix
	c.counts()
	if c.untold = true; c.prefix != was {
		c.strip.values[config.NamePrefix] = c.prefix
		c.strip.grouped(c.strip.values[config.NameGroup])
		c.lay()
	}
	if c.list != nil && c.list.sheet != nil {
		c.resheet(c.list)
	}
}

// has is a menu less what needs a feature that is off, and what parted that from the rest
func (c *client) has(items []item, s *session) (all []item) {
	if c.cfg.Off.Usual() {
		return items
	}
	for _, it := range items {
		switch {
		case it.says == "" && (len(all) == 0 || all[len(all)-1].says == ""):
			continue
		case it.more != nil:
			if of := it.more(c, s); len(of) > 0 && len(c.has(of, s)) == 0 {
				continue
			}
		case it.says != "" && it.does != config.None && c.cfg.Lacks(it.does, c.remains) != 0:
			continue
		}
		all = append(all, it)
	}
	if n := len(all); n > 0 && all[n-1].says == "" {
		all = all[:n-1]
	}
	return all
}

// switches turns the feature of a row of the keys window on, or off, in the settings file. It takes effect at once, but for
// sessions, which the server has read: a menu says so, and has it read them again.
func (c *client) switches(l *listing, b config.Binding) {
	at := l.view.Below()
	r, err := c.cfg.Switch(b.Switch, !b.On)
	if c.owed = true; err != nil {
		c.message = err.Error()
		return
	}
	l.sheet.undo = append(l.sheet.undo, r)
	if !c.rereads() {
		return
	}
	is := b.Switch.Is(!b.On)
	if c.message = is; b.Switch != config.FeatureSessions || c.unread == 0 {
		return
	}
	if c.served.Other(&c.cfg) { // where a start of it changes nothing
		c.message = is + " in this file; " + c.readsAnother()
		return
	}
	c.message = ""
	warns, says := note("takes effect when alterm's server restarts"), note("your programs keep running")
	warns.warns = true
	c.opensOver(l, at, is, []item{warns, says, {},
		{says: "Restart the server now", does: config.None, by: func(c *client, _ *session) { c.list = l; c.restarts() }},
		{says: "Later", does: config.None, by: func(c *client, _ *session) {
			c.list, c.message = l, fmt.Sprintf("sessions will be %s after the server restarts", map[bool]string{true: "on", false: "off"}[!b.On])
		}}})
}

// restarts has the server read its settings again, by becoming the alterm that this one is, its sessions kept, as `alterm
// update server` has it. No shell is asked, nor any program run by this client: the server is, over its socket, by a message
// that has the path this process was started from as the system tells it, and nothing of what a pane, a script or the settings
// say. It is a menu's alone, no command that a key or a script runs, and is asked for once at a time.
func (c *client) restarts() {
	if c.restarting {
		return
	}
	c.restarting, c.message, c.owed = true, "restarting the server \u2026", true
	cfg, by, done := c.cfg, c.restart, c.restarted
	go func() {
		_, err := by(cfg)
		done <- err // it has room for the one there is
	}()
}

// anew takes what became of that. Once it did the server says by its own word what it goes by.
func (c *client) anew(err error) {
	if c.restarting, c.owed = false, true; err != nil {
		c.message = err.Error()
		return
	}
	c.message, c.rebegun = "", true
	c.put(watch(c.cfg))
}

// readsAnother is which file the server read, where that is none of this client's
func (c *client) readsAnother() string {
	if _, err := os.Stat(c.served.File); errors.Is(err, fs.ErrNotExist) {
		return "the server reads no settings file"
	}
	return "the server reads another settings file: " + c.served.File
}

// goesBy takes what the server read of its settings as it started (config.Served): programs go on with no window or not by
// that, whatever this client's own file has. The strip says what of that is another, as the client starts, as it reads its
// settings on its own, and once it had the server start again.
func (c *client) goesBy(text string) {
	is, ok := config.ParseServed(text)
	if !ok {
		return
	}
	first, rebegun := c.served.File == "", c.rebegun
	file := c.cfg.Off ^ c.unread
	c.served, c.rebegun, c.cfg.Off = is, false, file&^config.FeatureSessions
	if !is.Sessions {
		c.cfg.Off |= config.FeatureSessions
	}
	c.unread = c.cfg.Off ^ file
	if c.counts(); c.list != nil && c.list.sheet != nil {
		c.resheet(c.list)
		c.owed = true
	}
	if rebegun {
		c.adds("the server has restarted: " + config.FeatureSessions.Is(is.Sessions))
	}
	switch says := first || rebegun || strings.HasPrefix(c.message, settingsRead); {
	case !says:
	case is.Other(&c.cfg):
		c.adds(c.readsAnother())
	case len(is.Later) > 0:
		c.adds("the server has not read these yet: " + strings.Join(is.Later, ", ") + "; it does when it restarts")
	}
}

// notYet is why what the settings file has of sessions does not count, as the foot of their row has it, "" where it does
func (c *client) notYet() string {
	switch {
	case c.unread == 0:
		return ""
	case c.served.Other(&c.cfg):
		return ", but the server reads another settings file"
	}
	return ", after the server restarts"
}
