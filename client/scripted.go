package client

import (
	"cmp"
	"math"
	"slices"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/terminal"
)

// scripted is the settings' script as a client has it: a goroutine calls its functions, one behind another, so that
// neither a frame nor a key waits for what one takes
type scripted struct {
	of    *config.Script
	calls chan func()   // to be called there,
	gives chan func()   // and what came of it, for the client to take
	quit  chan struct{} // closed as the client lets go of it
	ends  bool          // it is ended past a bound,
	over  bool          // which was said, and none of its functions is called any more
	due   *time.Timer   // when a function is to be called next

	inks  map[*config.Func]*function // the cursor's colors
	at    [2]int                     // the cell that the cursor stood in at the last frame, since when,
	stood time.Time
	asked terminal.CursorShape // and as what it was asked for there
	keyed time.Time            // when a key's function was called that has given nothing yet, zero for none
	quiet bool                 // what is another now is by those, and so has nothing happen
	focus uint32               // the pane that had the focus,
	touch time.Time            // when a key or button was pressed last,
	idle  time.Duration        // how long none was ahead of that,
	ended time.Time            // and when a command's end last had something run
}

// function is one that gives a setting's value, and what it gave
type function struct {
	by    *config.Func
	last  facts     // those it was called with,
	when  time.Time // when,
	moved time.Time // and since when the cursor stood by then
	due   time.Time // when it is to be called again, zero for as its facts change alone
	out   bool      // it has given nothing yet
	over  bool      // it is called no more, as it went wrong

	set    bool // it gave a color,
	ink    config.Ink
	colors *view.Palette // which as a ground is of these
}

// facts are what a function is told of a pane, by the names that alterm facts has
type facts struct {
	pane                               uint32
	tab, cols, rows, status            int
	group, tabName                     string
	program, title, dir, host, command string
	began, took                        int64
}

// eventCommand is the type of an event that no terminal sends: a command to be run, Width by its number, ahead of what
// was typed since it was asked for
const eventCommand terminal.EventType = 0xff

// callEvery is the least time from one call of a function to the next, and endedEvery from one end of a command that
// has something run to the next, as a program can say of one without end
const callEvery, endedEvery = 16 * time.Millisecond, time.Second

// commandNames are what a pane's last mark says, as alterm facts has it
var commandNames = map[uint8]string{core.MarkPrompt: "prompt", core.MarkLine: "prompt", core.MarkOutput: "runs", core.MarkEnd: "ended"}

// factsOf are those of a pane that is shown
func (c *client) factsOf(s *session) (f facts) {
	p, g := c.paneOf(s.id), c.groupOf(c.group)
	if p == nil || g == nil {
		return f
	}
	f = facts{pane: s.id, group: g.Name, tab: slices.Index(g.Tabs, c.tab.ID) + 1, tabName: c.tab.Name, cols: s.pane.Place.W, rows: s.pane.Place.H,
		program: p.Program, title: p.Title, dir: p.Dir, host: p.Host, command: commandNames[p.Mark], status: p.Status, began: p.Began, took: p.Took}
	if s.titled {
		f.title = s.title
	}
	return f
}

// told is f as a function is given it, a fact that is not known left out
func (f *facts) told() map[string]any {
	all := map[string]any{"pane": int64(f.pane), "group": f.group, "tab": f.tab, "tab_name": f.tabName, "cols": f.cols, "rows": f.rows,
		"program": f.program, "title": f.title, "dir": f.dir, "host": f.host}
	if f.command != "" {
		all["command"] = f.command
	}
	if f.status >= 0 && f.command != "" {
		all["status"] = f.status
	}
	if f.began != 0 {
		all["began"] = float64(f.began) / 1e9
	}
	if f.took != 0 {
		all["took"] = float64(f.took) / 1e9
	}
	return all
}

// scripts has the client go by the functions of a script, nil for none, and by those of the one before no more
func (c *client) scripts(of *config.Script) {
	st := &c.script
	if of != st.of {
		st.end()
		if st.of = of; of != nil {
			st.calls, st.gives, st.quit = make(chan func(), 64), make(chan func(), 64), make(chan struct{})
			go func(calls chan func(), quit chan struct{}) {
				for {
					select {
					case does := <-calls:
						does()
					case <-quit:
						return
					}
				}
			}(st.calls, st.quit)
		}
	}
	st.inks, st.keyed, st.ends, st.over = map[*config.Func]*function{}, time.Time{}, false, false
	set := &c.cfg.Cursor
	for _, by := range [...]*config.Func{set.ColorBy, set.Block.By, set.Underline.By, set.Bar.By} {
		if by != nil {
			st.inks[by] = &function{by: by}
		}
	}
	for _, s := range c.sessions {
		s.grounds = [2]function{}
	}
}

// end lets go of the script
func (st *scripted) end() {
	if st.of != nil {
		close(st.quit)
		st.of.Close()
		st.of, st.gives, st.inks = nil, nil, nil
	}
	st.due.Stop()
}

// call has the script's goroutine do what gives what the client then does, where the script is still the one there is.
// Of a, nil for a key's or what happens', it is known then that it was called.
func (c *client) call(a *function, does func() func()) {
	of, gives, quit := c.script.of, c.script.gives, c.script.quit
	select {
	case c.script.calls <- func() {
		then := does()
		over := of.Ended()
		select {
		case gives <- func() {
			if c.script.of == of {
				c.script.ends = over
				then()
			}
		}:
		case <-quit:
		}
	}:
		if a != nil {
			a.out = true
		}
	default: // as many wait as may
	}
}

// wrong has the strip say what is wrong with a function. One that is ended by force ends its script, of which that is
// said once, and all that the others gave is as with none.
func (c *client) wrong(err error) {
	st := &c.script
	if st.over {
		return
	}
	c.message, c.owed = err.Error(), true
	if st.over = st.ends; !st.over {
		return
	}
	for _, s := range c.sessions {
		s.grounds = [2]function{}
	}
	for _, a := range st.inks {
		a.set = false
	}
	for _, side := range c.strip.sides {
		for i := range side {
			c.reads(&side[i], "")
			c.dresses(&side[i], config.Plain)
		}
	}
	c.ground()
	c.inked()
}

// waited reports whether what is typed waits for a key's function: a moment
func (st *scripted) waited() bool { return !st.keyed.IsZero() && time.Since(st.keyed) < rowsWait }

// ink is a cursor's color as the settings have it, or as their function gave it
func (st *scripted) ink(as config.Drawn) config.Ink {
	if a := st.inks[as.By]; a != nil && a.set {
		return a.ink
	}
	return as.Color
}

// fits reports whether there is a ground, and it suits the colors that a pane is drawn in: the settings' in a window, and
// nested the terminal's, as far as that told them
func (c *client) fits(ground config.Ink) bool {
	text, behind := c.cfg.Colors.Foreground, c.cfg.Colors.Background
	if c.desktop == nil {
		var a, b bool
		text, a = c.term.Color(terminal.ColorForeground)
		if behind, b = c.term.Color(terminal.ColorBackground); !a || !b {
			return ground.Set
		}
	}
	return ground.Set && config.Fits(ground, text, behind)
}

// on is the view's colors on a ground, nil for none and for one that does not fit
func (c *client) on(ground config.Ink) *view.Palette {
	if !c.fits(ground) {
		return nil
	}
	return c.view.Own.On(ground.RGB)
}

// grounded takes the settings' grounds that fit
func (c *client) grounded() {
	set := &c.cfg.Panes
	for i, is := range [...]*view.Palette{c.on(set.Unfocused), c.on(set.Ground)} {
		if was := c.grounds[i]; was == nil || is == nil || *was != *is { // else no pane is drawn for it
			c.grounds[i] = is
		}
	}
	c.fails = c.fits(set.PromptFailed)
	for _, s := range c.sessions {
		if !c.fails && s.fails != nil {
			s.fails, s.pane.Failed, c.owed = nil, nil, true
		}
	}
}

// ground has each pane shown be on the ground that the settings have for it, or their function gave
func (c *client) ground() {
	for _, s := range c.panes {
		i := 0
		if s == c.focus {
			i = 1
		}
		is := c.grounds[i]
		if a := &s.grounds[i]; a.set {
			is = a.colors
		}
		if s.pane.Ground != is {
			s.pane.Ground, c.owed = is, true
		}
	}
}

// wantsLast reports whether anything asks what a pane's last command is as soon as that is another
func (c *client) wantsLast() bool { return c.strip.told || c.script.of != nil || c.cfg.On.Ended.Set() }

// functions are those that give what is shown now, each with the pane it is of
func (c *client) functions() func(yield func(*function, *session) bool) {
	return func(yield func(*function, *session) bool) {
		panes := &c.cfg.Panes
		for _, s := range c.panes {
			for i, by := range [...]*config.Func{panes.UnfocusedBy, panes.GroundBy} {
				if a := &s.grounds[i]; by != nil {
					if a.by == nil {
						a.by = by
					}
					if !yield(a, s) {
						return
					}
				}
			}
		}
		if c.focus == nil {
			return
		}
		if c.strip.on {
			for _, side := range c.strip.sides {
				for i := range side {
					for _, a := range [...]*function{&side[i].text, &side[i].look} {
						if a.by != nil && !yield(a, c.focus) {
							return
						}
					}
				}
			}
		}
		if _, as := c.setting(c.script.asked); as.By != nil && c.focused && !c.script.stood.IsZero() {
			yield(c.script.inks[as.By], c.focus)
		}
	}
}

// consult calls each function whose facts are others than those it was called with, or whose time has come, no sooner
// than callEvery behind its last call, and has the client wake for the next. What it gives comes behind this frame.
func (c *client) consult() {
	c.happened()
	st := &c.script
	if st.of == nil || st.over {
		return
	}
	now, next := time.Now(), time.Duration(math.MaxInt64)
	for a, s := range c.functions() {
		if a.out || a.over {
			continue
		}
		f, cursor := c.factsOf(s), st.inks[a.by] == a
		switch wait := a.when.Add(callEvery).Sub(now); {
		case a.when.IsZero(), f != a.last, cursor && a.moved != st.stood, !a.due.IsZero() && !now.Before(a.due):
			if wait > 0 {
				next = min(next, wait)
				continue
			}
			a.last, a.when, a.moved, a.due = f, now, st.stood, time.Time{}
			told := f.told()
			if cursor {
				told["still"] = now.Sub(st.stood).Milliseconds()
			}
			if c.evaluate(a, told); !a.out { // as many wait as may, and it is asked for once they went
				a.due, next = now.Add(callEvery), min(next, callEvery)
			}
		case !a.due.IsZero():
			next = min(next, a.due.Sub(now))
		}
	}
	if !st.keyed.IsZero() {
		next = min(next, max(st.keyed.Add(rowsWait).Sub(now), callEvery))
	}
	if next < math.MaxInt64 {
		st.due.Reset(next)
	} else {
		st.due.Stop()
	}
}

// evaluate has a function called for a value, and that taken: with none what stands without the script
func (c *client) evaluate(a *function, told map[string]any) {
	took := func(next time.Duration, err error) {
		if a.out = false; err != nil {
			a.over = true
			c.wrong(err)
		} else if next > 0 {
			a.due = time.Now().Add(next)
		}
	}
	p := c.pieceOf(a)
	switch {
	case p != nil && a == &p.text:
		c.call(a, func() func() {
			text, next, err := a.by.Text(told)
			return func() {
				took(next, err)
				c.reads(p, text)
			}
		})
	case p != nil:
		c.call(a, func() func() {
			style, next, err := a.by.Style(told)
			return func() {
				took(next, err)
				c.dresses(p, style)
			}
		})
	default:
		c.call(a, func() func() {
			ink, set, next, err := a.by.Color(told)
			return func() {
				took(next, err)
				if set == a.set && ink == a.ink {
					return
				}
				a.ink, a.set, a.colors = ink, set, c.on(ink)
				if c.script.inks[a.by] == a {
					c.inked()
				} else {
					c.ground()
				}
			}
		})
	}
}

// textCells is the most cells of a text that a function gives
const textCells = 1024

// pieceOf is the piece of the strip that a is of, nil for none
func (c *client) pieceOf(a *function) *part {
	for _, side := range c.strip.sides {
		for i := range side {
			if a == &side[i].text || a == &side[i].look {
				return &side[i]
			}
		}
	}
	return nil
}

// reads has a piece whose text a function gives be of that text, and dresses one whose style one does in that style
func (c *client) reads(p *part, text string) {
	if text = view.Cut(text, textCells); p.text.by != nil && (len(p.Text) != 1 || p.Text[0].Before != text) {
		p.Text = config.Text{{Before: text}}
		c.refill(p)
	}
}

func (c *client) dresses(p *part, style config.Style) {
	if style = view.Over(style, *c.view.Bar); p.look.by != nil && style != p.style {
		p.style = style
		c.refill(p)
	}
}

// refill has a piece show what it has by now, but one that a program gives, which has its next line so
func (c *client) refill(p *part) {
	switch {
	case p.Run != nil:
		return
	case p.isTimed():
		p.due = time.Time{}
		c.tick()
	default:
		if p.shows = nil; p.tells {
			c.retell(time.Now())
		} else if text := p.Text.Fill(&c.strip.values); text != "" {
			p.shows = []view.Piece{{Text: text, Style: p.style}}
		}
	}
	c.lay()
	c.owed = true
}

// inked gives the terminal the cursor's color as it is by now, where no frame is to take it
func (c *client) inked() {
	if c.owed || c.focus == nil || !c.caret.at.Visible {
		return
	}
	if _, ink := c.drawn(c.script.asked); ink != c.caret.color {
		c.caret.color = ink
		c.term.SetCursorColor(ink.RGB, ink.Set)
	}
}

// calls has a key's function called, or with happened that of what happens, and the commands it runs be run
func (c *client) calls(by *config.Func, s *session, happened bool) {
	f := c.factsOf(s)
	told := f.told()
	if happened {
		idle := c.script.idle // up to the key that is back
		if last := cmp.Or(c.script.touch, c.came); by != c.cfg.On.Back.By {
			idle = time.Since(last)
		}
		told["idle"] = idle.Seconds()
	}
	c.script.keyed = time.Now()
	c.call(nil, func() func() {
		runs, err := by.Runs(told, happened)
		return func() {
			if c.script.keyed = (time.Time{}); err != nil {
				c.wrong(err)
			}
			if !happened || c.typing == nil {
				c.does(runs...)
			}
		}
	})
}

// does has commands be run, each once what the one before asked for is done, ahead of what was typed since
func (c *client) does(commands ...config.Command) {
	evs := make([]terminal.Event, len(commands))
	for i, cmd := range commands {
		evs[i] = terminal.Event{Type: eventCommand, Width: int(cmd)}
		if cmd >= config.Commands { // by its name, as one ahead of it may read other settings
			evs[i].Text = c.cfg.Programs[cmd-config.Commands].Name
		}
	}
	if len(evs) > 0 {
		c.script.quiet = true
	}
	c.queue = append(evs, c.queue...) // which the frame to come sees to
}

// happens has what the settings have for something that happens run, a function told of s, but while a text is typed
// on the strip, which a command would leave: what is typed next would be the program's
func (c *client) happens(what config.Does, s *session) {
	switch {
	case s == nil, c.typing != nil:
	case what.By != nil:
		c.calls(what.By, s, true)
	case what.Command != config.None:
		c.does(what.Command)
	}
}

// isBack reports whether ev is the first key or press of the pointer for as long as the settings have it
func (c *client) isBack(ev terminal.Event) bool {
	if (ev.Type != terminal.EventKey || ev.Action == terminal.KeyRelease) && (ev.Type != terminal.EventMouse || ev.MouseAction != terminal.MouseActionPress) {
		return false
	}
	st, now := &c.script, time.Now()
	was := st.touch
	if st.touch = now; was.IsZero() {
		was = c.came
	}
	st.idle = now.Sub(was)
	return !was.IsZero() && st.idle >= c.cfg.On.After
}

// happened has run what the settings have for another pane with the focus, and for a command that ended, but where
// what they ran before brought that about
func (c *client) happened() {
	st, on := &c.script, &c.cfg.On
	if c.focus == nil {
		return
	}
	was := st.focus
	if st.focus = c.focus.id; was != st.focus && was != 0 && on.Focus.Set() && !st.quiet {
		c.happens(on.Focus, c.focus)
	}
	if on.Ended.Set() {
		for _, s := range c.panes {
			p := c.paneOf(s.id)
			if p == nil {
				continue
			}
			ends := int64(0)
			if of := &p.Command; of.Mark != core.MarkOutput && of.Status >= 0 {
				ends = of.Began + of.Took + 1
			}
			was := s.ends
			if ends != 0 || was == 0 {
				s.ends = max(ends, 1)
			}
			if now := time.Now(); was != 0 && ends != 0 && ends != was && !st.quiet && now.Sub(st.ended) >= endedEvery {
				st.ended = now
				c.happens(on.Ended, s)
			}
		}
	}
	if st.quiet && !c.waiting() && !slices.ContainsFunc(c.queue, func(ev terminal.Event) bool { return ev.Type == eventCommand }) {
		st.quiet = false
	}
}
