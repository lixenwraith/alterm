package client

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// typing is a text as it is typed on the strip: what it is, what takes it once it is typed, and what
// it finds so far, shown beside it. Of a search's it is the session it is of, back or forth, whether the
// search entered the mode, which leaving the text then leaves, and the rows the strip came over then,
// above the view and under it.
type typing struct {
	asks, text   string
	take         func(c *client, text string)
	fits         func(c *client, text string) string // nil for nothing
	of           *session
	back         bool
	entered      bool
	above, under int
}

// asksFor has a text typed on the strip, which take then has
func (c *client) asksFor(what string, take func(c *client, text string)) {
	c.typing, c.owed = &typing{asks: what, take: take}, true
}

// searched is the text searched for last, by whom and in whatever session, and which way
type searched struct {
	text string
	back bool
}

// What the strip says of a search: what is typed, what is looked for, and which end was
// reached with no match, each by whether it goes back
var (
	asks    = map[bool]string{true: "search back", false: "search forth"}
	looks   = map[bool]string{true: "searching back: ", false: "searching forth: "}
	reaches = map[bool]string{true: "the oldest line was reached: no ", false: "the newest line was reached: no "}
)

const noSearch = "nothing was searched for yet"

// searches is the command that types a text to search for, back or forth, entering the mode
// where it is off
func searches(back bool) func(*client, *session) {
	return func(c *client, s *session) {
		t, shown := &typing{asks: asks[back], of: s, back: back, entered: s.mode == nil, take: (*client).searched}, c.height(s)
		if t.entered {
			if c.enter(s); s.mode == nil {
				return
			}
			if t.under = shown - c.height(s); c.cfg.Strip.Top {
				t.above, t.under = t.under, 0
			}
		} else if was := c.typing; was != nil && was.of == s {
			t.entered, t.above, t.under = was.entered, was.above, was.under
		}
		c.typing, c.owed = t, true
	}
}

// typed adds what a key types to the text
func (c *client) typed(ev terminal.Event) { c.types(typesOf(ev)) }

// typesOf is the text a key types, "" for one that types none or that a modifier makes another
func typesOf(ev terminal.Event) string {
	const chord = terminal.ModCtrl | terminal.ModAlt | terminal.ModSuper | terminal.ModHyper | terminal.ModMeta
	text := ev.Text
	if text == "" && ev.Key == terminal.KeyRune && ev.Rune != 0 && ev.Report&terminal.KeyReportFull == 0 {
		text = string(ev.Rune)
	}
	if ev.Modifiers&chord != 0 || strings.ContainsFunc(text, unicode.IsControl) {
		return ""
	}
	return text
}

// types adds text to the one typed, as far as its first line's end and as a Search takes it, or a name
func (c *client) types(text string) {
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	t := c.typing
	for _, r := range strings.ToValidUTF8(text, "") {
		most := wire.MaxName
		if t.of != nil {
			most = wire.MaxText
		}
		if !unicode.IsControl(r) && len(t.text)+utf8.RuneLen(r) <= most {
			t.text, c.owed = t.text+string(r), true
		}
	}
}

// erase takes the last character of the text typed away
func (c *client) erase() {
	t := c.typing
	_, n := utf8.DecodeLastRuneInString(t.text)
	t.text, c.owed = t.text[:len(t.text)-n], true
}

// untyped leaves a text typed, and the mode where its search entered that
func (c *client) untyped() {
	if t := c.typing; t != nil {
		if c.typing, c.owed = nil, true; t.entered {
			c.leaveMode(t.of)
		}
	}
}

// untypedName leaves a text typed that is no search's
func (c *client) untypedName() {
	if c.typing != nil && c.typing.of == nil {
		c.untyped()
	}
}

// takeText has the text typed be taken for what it was asked for
func (c *client) takeText() {
	t := c.typing
	if c.owed = true; t.of == nil {
		c.typing = nil
	}
	t.take(c, t.text)
}

// searched searches for the text typed, or with none for the last again: from the cursor, or
// where the search entered the mode from the end of what the view showed, so that all of it
// is searched first
func (c *client) searched(text string) {
	t := c.typing
	s := t.of
	if c.typing = nil; text != "" {
		c.last.text = text
	}
	c.last.back = t.back
	from := c.cursor(s)
	if t.entered {
		from = view.Spot{Line: c.first(s) - int64(t.above), X: -1}
		if t.back {
			from = view.Spot{Line: c.first(s) + int64(c.height(s)+t.under) - 1, X: int(s.screen.State.Cols)}
		}
	}
	c.search(s, from, t.back)
}

// again is the command that searches for the last text the way it went, or the other
func again(same bool) func(*client, *session) {
	return func(c *client, s *session) { c.search(s, c.cursor(s), c.last.back == same) }
}

// search has the server look for the last text from a cell, back or forth, in the place of
// what it looks for yet
func (c *client) search(s *session, from view.Spot, back bool) {
	if c.owed = true; c.last.text == "" {
		c.message = noSearch
		return
	}
	for _, of := range c.panes { // the server has one of a client's at most
		if of.mode != nil {
			of.mode.out, of.mode.late = 0, nil
		}
	}
	c.searches++
	s.mode.out, s.mode.back, s.mode.late, c.message = c.searches, back, nil, looks[back]+c.last.text
	c.put(&wire.Search{Session: s.id, N: c.searches, Back: back, Lines: s.screen.State.Lines,
		From: wire.Spot{Row: int(from.Line - s.screen.Top()), X: from.X}, Text: c.last.text})
}

// unsearch ends the search out in s's mode
func (c *client) unsearch(s *session) {
	if s.mode == nil || s.mode.out == 0 {
		return
	}
	s.mode.out, s.mode.late, c.message, c.owed = 0, nil, "", true
	c.put(&wire.Search{Session: s.id})
}

// found shows the match a search found as a selection is shown, with the cursor on it, or
// says which end was reached with none. One of lines numbered anew is asked for again as the
// update that says so comes, and one on a line this client has not been sent waits for that.
func (c *client) found(m wire.Message) error {
	f := m.(*wire.Found)
	if c.answered(f) || c.went(f) {
		return nil
	}
	s := c.find(f.Session)
	if s == nil || s.mode == nil || s.mode.out == 0 || f.N != s.mode.out {
		return nil // ended since
	}
	md := s.mode
	up, anew := view.Since(s.screen.State.Lines, f.Lines)
	oldest, end := s.screen.Lines()
	line := func(p wire.Spot) int64 { return s.screen.Top() + up + int64(p.Row) }
	if later := f.Found && line(f.Last) >= end; anew != 0 || later {
		if later {
			md.late = f
		}
		return nil
	}
	md.out, md.late, c.message, c.owed = 0, nil, "", true
	switch gone := f.Found && line(f.First) < oldest; { // history let go of it since
	case gone && !md.back:
		c.search(s, c.cursor(s), false)
		return nil
	case gone || !f.Found:
		c.message = reaches[md.back] + c.last.text
		return nil
	}
	match := view.Selection{Start: view.Spot{Line: line(f.First), X: f.First.X}, End: view.Spot{Line: line(f.Last), X: f.Last.X}}
	first, rows := c.first(s), int64(c.height(s))
	if match.Start.Line < first || match.End.Line >= first+rows {
		first = match.Start.Line - max(rows-(match.End.Line-match.Start.Line+1), 0)/2
	}
	c.afresh(s, first)
	c.place(s, match.Start)
	if c.keepColumn(s); s.sel == nil {
		s.sel = &selection{anchor: match.Start, extent: match.End, cells: match, some: true, found: true}
	}
	return nil
}
