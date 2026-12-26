package client

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// typing is a search's text as it is typed on the strip: back or forth, whether the search
// entered the mode, which leaving the text then leaves, and the rows the strip came over then,
// above the view and under it
type typing struct {
	back         bool
	text         string
	entered      bool
	above, under int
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
		t, shown := &typing{back: back, entered: c.mode == nil}, c.height(s)
		if t.entered {
			if c.enter(s); c.mode == nil {
				return
			}
			if t.under = shown - c.height(s); c.cfg.Strip.Top {
				t.above, t.under = t.under, 0
			}
		} else if was := c.mode.text; was != nil {
			t.entered, t.above, t.under = was.entered, was.above, was.under
		}
		c.mode.text, c.owed = t, true
	}
}

// typed adds what a key types to the text
func (c *client) typed(ev terminal.Event) {
	const chord = terminal.ModCtrl | terminal.ModAlt | terminal.ModSuper | terminal.ModHyper | terminal.ModMeta
	text := ev.Text
	if text == "" && ev.Key == terminal.KeyRune && ev.Rune != 0 && ev.Report&terminal.KeyReportFull == 0 {
		text = string(ev.Rune)
	}
	if ev.Modifiers&chord == 0 {
		c.types(text)
	}
}

// types adds text to the one typed, as far as its first line's end and as a Search takes it
func (c *client) types(text string) {
	if i := strings.IndexAny(text, "\r\n"); i >= 0 {
		text = text[:i]
	}
	t := c.mode.text
	for _, r := range strings.ToValidUTF8(text, "") {
		if !unicode.IsControl(r) && len(t.text)+utf8.RuneLen(r) <= wire.MaxText {
			t.text, c.owed = t.text+string(r), true
		}
	}
}

// erase takes the last character of the text typed away
func (c *client) erase(*session) {
	if t := c.mode.text; t != nil {
		_, n := utf8.DecodeLastRuneInString(t.text)
		t.text, c.owed = t.text[:len(t.text)-n], true
	}
}

// untype leaves the text typed, and the mode where its search entered that
func (c *client) untype(*session) {
	if t := c.mode.text; t != nil {
		if c.mode.text, c.owed = nil, true; t.entered {
			c.leaveMode()
		}
	}
}

// takeText searches for the text typed, or with none for the last again: from the cursor, or
// where the search entered the mode from the end of what the view showed, so that all of it
// is searched first
func (c *client) takeText(s *session) {
	t := c.mode.text
	if t == nil {
		return
	}
	if c.mode.text, c.owed = nil, true; t.text != "" {
		c.last.text = t.text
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
	c.searches++
	c.mode.out, c.mode.back, c.mode.late, c.message = c.searches, back, nil, looks[back]+c.last.text
	c.put(&wire.Search{Session: s.id, N: c.searches, Back: back, Lines: s.screen.State.Lines,
		From: wire.Spot{Row: int(from.Line - s.screen.Top()), X: from.X}, Text: c.last.text})
}

// unsearch ends the search out
func (c *client) unsearch(s *session) {
	if c.mode.out == 0 {
		return
	}
	c.mode.out, c.mode.late, c.message, c.owed = 0, nil, "", true
	if s != nil {
		c.put(&wire.Search{Session: s.id})
	}
}

// found shows the match a search found as a selection is shown, with the cursor on it, or
// says which end was reached with none. One of lines numbered anew is asked for again as the
// update that says so comes, and one on a line this client has not been sent waits for that.
func (c *client) found(m wire.Message) error {
	f := m.(*wire.Found)
	s, md := c.shown(), c.mode
	if md == nil || md.out == 0 || f.N != md.out {
		return nil // ended since
	}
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
	if c.keepColumn(s); c.sel == nil {
		c.sel = &selection{anchor: match.Start, extent: match.End, cells: match, some: true, found: true}
	}
	return nil
}
