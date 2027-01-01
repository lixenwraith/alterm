package client

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// change is a key of a command on its way to be another: of a row of the keys window, the one that goes for it, none for
// one more, whether the prefix was pressed, behind which the next key is the one, and why the last was none that can be
type change struct {
	of  *listing
	row config.Binding
	at  [2]int // where its menus open
	out config.Bound
	led bool
	why string
}

// allMods are the modifiers that may be tapped twice
const allMods = terminal.ModCtrl | terminal.ModAlt | terminal.ModShift | terminal.ModSuper | terminal.ModHyper | terminal.ModMeta

// echo is a key that goes on coming for as long as it is held, where no terminal says that it does: until its release, or for
// so long and as long as it comes, it is nobody's
type echo struct {
	key   heldKey
	mods  terminal.Modifier
	until time.Time
}

const echoFor, echoEvery = 700 * time.Millisecond, 150 * time.Millisecond

func (c *client) echoes(ev terminal.Event) bool {
	key, up := heldKey{ev.Key, ev.Rune}, ev.Action == terminal.KeyRelease
	if now := time.Now(); key != c.echo.key || !up && ev.Modifiers != c.echo.mods || now.After(c.echo.until) {
		if ev.Action == terminal.KeyPress {
			c.echo = echo{key: key, mods: ev.Modifiers}
		}
		return false
	} else if up {
		c.echo.until = time.Time{}
		return false
	} else if next := now.Add(echoEvery); next.After(c.echo.until) {
		c.echo.until = next
	}
	return true
}

// changes opens the menu of the row chosen of the keys window, which changes those
func (c *client) changes(l *listing) { c.changesAt(l, l.view.Below()) }

func (c *client) changesAt(l *listing, at [2]int) {
	if l.sheet == nil || l.view.Selected >= len(l.sheet.rows) {
		return
	}
	if b := l.sheet.rows[l.view.Selected]; b.Switch != 0 {
		c.switches(l, b)
		return
	}
	ch := &change{of: l, row: l.sheet.rows[l.view.Selected], at: at}
	var items []item
	does := func(says string, by func(c *client)) {
		items = append(items, item{says: says, does: config.None, by: func(c *client, _ *session) { by(c) }})
	}
	if run := ch.row.Does; run != config.None {
		items = append(items, item{says: "Run", does: config.None, by: func(c *client, s *session) { c.command(s, run) }}, item{})
	}
	switch _, ok := c.cfg.PlaceOf(ch.row.Name); {
	case !ok:
		items = append(items, note("change it in the settings file"))
	case c.cfg.ByScript(ch.row.Name):
		items = append(items, note("its keys are set in alterm.lua"))
	case ch.row.Name == config.PrefixName:
		does("Change", func(c *client) { c.asksKey(ch) })
		does("Back to default", func(c *client) { c.settles(ch, config.Rebinding{Name: ch.row.Name, Default: true}) })
	default:
		does("Add a key", func(c *client) { c.asksKey(ch) })
		for _, k := range ch.row.Keys {
			shown := shownKey(k)
			key := shown[0] + shown[1]
			does("Replace "+key, func(c *client) { ch.out = k.Bound; c.asksKey(ch) })
			does("Remove "+key, func(c *client) { c.settles(ch, config.Rebinding{Name: ch.row.Name, Out: k.Bound}) })
		}
		does("Back to default", func(c *client) { c.settles(ch, config.Rebinding{Name: ch.row.Name, Default: true}) })
	}
	if len(l.sheet.undo) > 0 {
		items = append(items, item{})
		does("Undo the last change", func(c *client) { c.undoes(l) })
	}
	c.opensOver(l, at, ch.row.Name, items)
}

// note is a line of a menu that says something and does nothing
func note(says string) item {
	return item{says: says, does: config.None, off: func(*client, *session) bool { return true }}
}

// opensOver opens a menu over the keys window, which is there again as it is left
func (c *client) opensOver(of *listing, at [2]int, title string, items []item) *listing {
	l := &listing{menu: &menu{items: items, up: of, apart: true}, view: view.List{Title: title, Opens: at, Under: &of.view}}
	l.menu.shows(c, c.focus, l)
	c.list, c.owed = l, true
	return l
}

// asksKey has the next key that is pressed be the one that ch is for, whatever that does else
func (c *client) asksKey(ch *change) {
	says := []string{"press the new key, with the prefix if you want it"}
	if ch.why != "" {
		says = []string{ch.why, "try another"}
	}
	if ch.led {
		says = []string{c.prefix + " and then \u2026"}
	}
	var items []item
	for _, s := range says {
		items = append(items, note(s))
	}
	l := c.opensOver(ch.of, ch.at, "a key for "+ch.row.Name, items)
	l.asks, l.view.Hint = ch, "nothing is saved yet"
	c.listens(true)
}

// listens has every modifier be told as it is tapped, for one tapped twice to be the key that is asked for, or those alone
// that the settings have a key of
func (c *client) listens(all bool) {
	if c.hears == all {
		return
	}
	c.hears, c.tap, c.tapped = all, tap{}, c.cfg.Taps(c.chorded)
	if all {
		c.tapped = allMods
	}
	c.follow()
}

// heard takes a key where one is asked for, and reports whether it is. One is whole as it goes down: a modifier alone goes with
// the next, or is one itself once it was tapped twice, and the prefix waits for the one behind it, however long that takes.
func (c *client) heard(ev terminal.Event) bool {
	if c.list == nil || c.list.asks == nil {
		return false
	}
	ch, held := c.list.asks, heldKey{ev.Key, ev.Rune}
	switch at := slices.Index(c.taken, held); {
	case ev.Action == terminal.KeyRelease:
		if at >= 0 {
			c.taken = slices.Delete(c.taken, at, at+1)
		}
		return true
	case ev.Action != terminal.KeyPress || terminal.LoneKey(ev.Key) && !config.IsTwice(ev):
		return true
	case at < 0 && c.reports&terminal.KeyReportReleases != 0 && !config.IsTwice(ev):
		c.taken = append(c.taken, held)
	}
	c.echo = echo{held, ev.Modifiers, time.Now().Add(echoFor)}
	at, _ := c.cfg.PlaceOf(ch.row.Name)
	leads := at == config.AfterPrefix && c.cfg.Prefix.Is(ev)
	if leads && !ch.led {
		ch.led, ch.why = true, ""
		c.asksKey(ch)
		return true
	}
	if at == config.AfterPrefix && !ch.led {
		at = config.Alone
	}
	is, ahead := config.NameOf(ev)
	b := config.Rebinding{Name: ch.row.Name, Out: ch.out, In: config.Bound{Chord: is, At: at}, Ahead: ahead}
	if ch.led = false; leads {
		ch.why = c.prefix + " pressed twice is sent to the program"
	} else if r, err := c.cfg.Rebind(b, true); err != nil {
		ch.why = err.Error()
	} else {
		ch.why = ""
		c.confirms(ch, b, r)
		return true
	}
	c.asksKey(ch)
	return true
}

// boundAs is a key as the strip and the lists show it, behind the prefix
func (c *client) boundAs(k config.Bound) string {
	if k.At == config.AfterPrefix && c.prefix != "" {
		return c.prefix + " " + typedAs(k.Chord)
	}
	return typedAs(k.Chord)
}

// confirms says what a change comes to, and has it be saved, or another key be pressed, or none
func (c *client) confirms(ch *change, b config.Rebinding, r config.Rebound) {
	key, title := b.In.Chord, "its default keys"
	if !b.Default {
		title = c.boundAs(b.In)
	}
	var items []item
	for _, name := range r.Takes {
		items = append(items, note(name+" uses it now"))
	}
	if place, _ := c.cfg.PlaceOf(b.Name); !b.Default {
		alone := place == config.AfterPrefix && b.In.At == config.Alone
		if alone && c.cfg.Off&config.FeaturePassthrough == 0 {
			items = append(items, note("it works once passthrough is off"))
		} else if alone && len(r.Takes) == 0 {
			items = append(items, note("programs will not get this key any more"))
		}
		if alone && !c.chorded {
			items = append(items, note("it works in a window, not inside another terminal"))
		}
		if as, other := strings.CutPrefix(key.InBytes(config.KeysLegacy), "comes as "); other {
			items = append(items, note("some terminals send "+strings.TrimSuffix(as, ",")+" instead"))
		} else if as != "" {
			items = append(items, note("some terminals do not send it"))
		}
	}
	if len(items) > 0 {
		items = append(items, item{})
	}
	save := "Save"
	if len(r.Takes) > 0 {
		save = "Save, and take it from " + strings.Join(r.Takes, ", ")
	}
	items = append(items, item{says: save, does: config.None, by: func(c *client, _ *session) { c.saves(ch, b) }})
	if !b.Default {
		items = append(items, item{says: "Press another", does: config.None, by: func(c *client, _ *session) { c.asksKey(ch) }})
	}
	items = append(items, item{says: "Cancel", does: config.None, by: func(c *client, _ *session) { c.list = ch.of }})
	c.opensOver(ch.of, ch.at, title+" for "+ch.row.Name, items)
}

// settles makes a change that no key is pressed for, once it is confirmed where it takes one from another command
func (c *client) settles(ch *change, b config.Rebinding) {
	r, err := c.cfg.Rebind(b, true)
	switch {
	case err != nil:
		c.list, c.message = ch.of, err.Error()
	case len(r.Takes) > 0:
		c.confirms(ch, b, r)
	default:
		c.saves(ch, b)
	}
}

// saves writes a change to the settings file and has it count, and goes back to the keys window
func (c *client) saves(ch *change, b config.Rebinding) {
	c.list, c.owed = ch.of, true
	r, err := c.cfg.Rebind(b, false)
	if err != nil {
		c.message = err.Error()
		return
	}
	if ch.of.sheet.undo = append(ch.of.sheet.undo, r); !c.rereads() {
		return
	}
	switch c.message = b.Name + " has " + c.boundAs(b.In) + " now"; {
	case b.Default:
		c.message = b.Name + " has its default keys again"
	case b.In.Chord == config.Chord{}:
		c.message = b.Name + " has " + c.boundAs(b.Out) + " no more"
	}
	if n := len(r.Takes); n > 0 {
		c.message += fmt.Sprintf("; %s %s it no more", strings.Join(r.Takes, ", "), map[bool]string{true: "has", false: "have"}[n == 1])
	}
}

// undoes takes back the last change that was made over the keys window
func (c *client) undoes(l *listing) {
	s := l.sheet
	last := s.undo[len(s.undo)-1]
	c.list, c.owed, s.undo = l, true, s.undo[:len(s.undo)-1]
	if err := last.Undo(); err != nil {
		c.message = err.Error()
	} else if c.rereads() {
		c.message = "the last change is undone"
	}
}
