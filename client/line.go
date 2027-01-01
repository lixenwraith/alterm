package client

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/edit"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// whose is whose the keys are at a shell's prompt
type whose uint8

const (
	nobodys whose = iota // each goes to the program, as anywhere: a command runs there, or none knows of a line
	ours                 // the line is edited here, and none goes there
	lent                 // the shell's, which completes, up to the next that types
	given                // the shell's, which searches or does what has no command here, up to the one that leaves
)

// line is the line at a shell's prompt as it is edited here. The shell's own editor has none of it but where it is
// handed over, as doc/client.md has it, and what that holds is asked for by a question that the shell answers.
type line struct {
	text   *edit.View
	whose  whose
	shared bool // what is typed there is typed in other panes too: it is nobody's, and nothing is asked

	begins   bool   // the shell said that one begins, and does not read it yet
	fresh    bool   // it said so since the last update
	unknown  bool   // what it holds then is to be asked for: keys went there ahead of it, or the client came later
	enters   bool   // and one among those may have entered a line
	ahead    string // what those since then typed, or since a paste among them
	kept     bool   // the next line is this text undone, which was not entered as it stands
	moved    bool   // it changed by itself under its user's keys: the first that would enter it does not
	theirs   bool   // it is the shell's alone, with no key of this client's in it,
	own      string // and stands in the place of this, whose cursor is behind so many bytes
	ownAt    int
	astray   bool // the shell's cursor left it with no key here, as for another client's text: the next one has the shell asked
	looks    bool // it is asked whether the terminal shows what is typed, ahead of the first key here,
	looked   bool // and it does
	deaf     bool // the shell answers no question
	commands uint32

	view   view.Edited
	placed bool      // it is known where that lies,
	asks   uint32    // by a question that is out, 0 for none,
	since  time.Time // since when
	mark   view.Spot // the mark it lies at, or as many lines and cells past that
	past   view.Spot
	cursor view.Spot // the program's cursor where the shell said that it holds what it is known to,
	sure   bool      // which it did since the last update,
	stays  bool      // and it stayed there
	shell  string    // what it is known to hold, and its cursor, behind so many bytes
	x      int

	out        []query
	odd        bool          // the next question is the other of the two
	took       time.Duration // how long the last answer did
	returning  bool          // the line comes back with an answer, and then to the mode of commands
	leaves     bool
	interrupts bool    // it is handed over for an interrupt, and then
	broken     bool    // the one that comes next is waited for
	pauses     bool    // the shell does not read, which fish does not for a moment as it runs what a key is bound to
	settles    bool    // it was entered, and may go on, or be there still
	pulls      *pull   // the selection that a command puts, nil for none asked for
	queue      []early // the keys that wait for any of this
	step       step
	due, until time.Time // for that, and the last that keys wait for a line or a shell that reads
	lingers    time.Time // until when the text stays, for the shell's own to take its place

	keys     []config.Pressed // those of a command's so far
	operator config.Pressed   // the last key of the operator that waits, which again is that for whole lines
	op       edit.Command
	literal  bool   // the next key is as it types
	pressed  string // what was pressed of a command
	unseen   []bool // of each byte whether it came from elsewhere and no frame showed it yet, none for all seen,
	seen     int    // which they are since so many frames were flushed,
	asOf     int    // and the frames as the key came that is done now
	sized    bool   // this client had the session be of its size,
	touched  bool   // and a key did something in the line
}

// early is a key, or a paste, that waits, and the frames flushed as it came
type early struct {
	terminal.Event
	frames int
}

// query is a question the shell has not answered yet: its number, and what it is for
type query struct {
	n     int
	why   purpose
	text  string // what the shell is to have, but for a line that comes back
	since time.Time
}

type purpose uint8

const (
	comesBack purpose = iota
	looksAt           // it has what it is thought to
	handed            // it has what it was handed
)

// step is what comes next in its time
type step uint8

const (
	none     step = iota
	returns       // the line is asked for
	strays        // the shell's cursor is where its line does not end: it is asked what it has
	leavesIt      // what has the keys took the question for none of its keys: an escape leaves it
)

// How long is waited for what: a shell's answer; what follows the last a shell drew, where that may be a line again;
// its cursor to be back where its line has it, and, with that known, to stay where it is; an escape to have done what
// it does, and a question that may need one; and the shell's own text to take the place of the one here
const (
	sayMost     = 2 * time.Second
	settleAfter = 100 * time.Millisecond
	strayAfter  = 50 * time.Millisecond
	stayFor     = 10 * time.Millisecond
	escapeMost  = 600 * time.Millisecond
	leaveAfter  = 150 * time.Millisecond
	lingerMost  = 150 * time.Millisecond
)

// What the strip says of a line
const (
	notShown = "not run: part of it was not on the screen yet; press again to run it"
	lineLost = "the shell did not take the line; undo brings it back"
	changed  = "not run: the prompt or the line changed; press again to run it"
	noAnswer = "this shell is not set up for line editing: doc/shell.md"
	another  = "the shell's line changed; undo brings this one back"
)

// lineMost is the most bytes a line has here, as many as a shell can say of one
const lineMost = core.LineMost

// The keys that a shell's lines for its file bind, which no keyboard sends by chance: it says its line, in answer
// to 0 or 1; empties it; and makes of alterm's word there the line, in answer to 2
const (
	saysKey  = terminal.KeyF9
	emptyKey = terminal.KeyF11
	takesKey = terminal.KeyF12
	takenAs  = 2
)

// sends has the shell have a key
func (c *client) sends(s *session, key terminal.Key, char rune, mods terminal.Modifier) {
	c.put(&wire.Input{Session: s.id, Event: terminal.Event{Type: terminal.EventKey, Key: key, Rune: char, Modifiers: mods, Report: terminal.KeyReportFull}})
}

// tellsShell has the shell have a word of alterm's own, which goes to its pane alone though what is typed there does not
func (c *client) tellsShell(s *session, ev terminal.Event) {
	c.put(&wire.Typed{Session: s.id, Event: ev})
}

func (c *client) chord(s *session, key terminal.Key) {
	c.tellsShell(s, terminal.Event{Type: terminal.EventKey, Key: key, Modifiers: terminal.ModCtrl | terminal.ModAlt | terminal.ModShift, Report: terminal.KeyReportFull})
}

// sharesLines has the line at the prompt of each pane be the shell's own for as long as what is typed there is typed in
// others too, handed over as it stands, and be edited here again after. Those others would see nothing of one edited here
// till it is entered, and then a word of alterm's that a shell without its lines runs.
func (c *client) sharesLines() {
	for _, s := range c.sessions {
		l, p := s.line, c.paneOf(s.id)
		if l == nil || p == nil || p.Synced == l.shared {
			continue
		}
		if p.Synced {
			if l.whose == ours && !l.returning && prompted(&s.screen.State) && l.text.Buffer.String() != "" { // else another client may have some
				c.handsOver(s, true)
			}
			if s == c.focus {
				c.releases(s)
			}
		}
		s.line, s.pane.Edited, c.owed = &line{unknown: true, commands: s.screen.State.Commands, view: view.Edited{Shows: -1}, shared: p.Synced, odd: l.odd, deaf: l.deaf}, nil, true
		if s.line.fresh = !p.Synced; s.line.fresh && s.applied {
			c.keepsUp(s)
		}
	}
	c.winds()
}

// wordOf is a line as it is handed to a shell: a command that does nothing, should it be entered as it is, with the
// cursor in runes, the length of the word behind it, and the line as that word, each byte but those no shell reads
// anything in as %xx
func wordOf(text string, at int) string {
	var b strings.Builder
	for i := range len(text) {
		switch c := text[i]; {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '_', c == '.', c == '/', c == '-':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02x", c)
		}
	}
	return fmt.Sprintf(": %d %d %s", utf8.RuneCountInString(text[:at]), b.Len(), b.String())
}

// is is the text by now, and the byte its cursor is behind
func (l *line) is() (string, int) {
	return l.text.Buffer.String(), l.text.Buffer.Offset(l.text.Cursor())
}

// hands reports whether the shell is still to say that it has what it was handed
func (l *line) hands() bool {
	return slices.ContainsFunc(l.out, func(a query) bool { return a.why == handed })
}

// waits reports whether keys wait for the shell, or for the clipboard
func (l *line) waits() bool {
	return l.returning || l.interrupts || l.broken || l.pauses || l.looks || l.pulls != nil
}

// hidden reports whether the session's terminal shows nothing of what is typed, as where a password is read
func (s *session) hidden() bool { return s.applied && s.screen.State.Modes&wire.ModeNoEcho != 0 }

// glances asks what the terminal of a session does by now: an update tells that it shows nothing of what is typed once
// something was written, or typed there, and of a line that is edited here nothing is
func (c *client) glances(s *session) {
	s.of.looks++
	c.put(&wire.Look{Session: s.id})
}

// looksFirst has the keys of a line wait for that, as its first is pressed
func (c *client) looksFirst(s *session) {
	s.line.looks, s.line.until = true, time.Now().Add(sayMost)
	c.glances(s)
	c.winds()
}

// lookedAt takes the answer to the last that was asked
func (c *client) lookedAt(s *session, hidden bool) {
	l := s.line
	if l == nil || s.of.looks > 0 {
		return
	}
	if hidden && (l.looks || len(l.queue) > 0) {
		c.hides(s)
	} else if !hidden && l.looks {
		l.looks, l.looked, l.until = false, true, time.Time{}
		if l.astray {
			l.returning = true
			c.asksShell(s, looksAt, l.shell)
		}
		c.replays(s)
	}
	c.winds()
}

// hides gives the program all keys, with those that waited as they were pressed, where its terminal shows nothing of
// them: none is kept here. What was edited is back with the next line.
func (c *client) hides(s *session) {
	l := s.line
	queue := l.queue
	l.queue = nil
	c.lineOver(s)
	l.ahead, l.unknown, l.enters = "", true, true
	for _, ev := range queue {
		c.input(ev.Event)
	}
}

// readsLine reports whether a shell reads a line, by the state it left its terminal in: its prompt is the last thing it
// marked, and it takes a paste as one, which its editor asks for as it begins to read and takes back as it ends
func readsLine(st *core.State) bool {
	return prompted(st) && st.Mark == core.MarkLine && st.Modes&core.ModeBracketedPaste != 0 && st.Modes&wire.ModeNoEcho == 0
}

// prompted reports whether the prompt is, which a shell may just draw again, on the main screen
func prompted(st *core.State) bool {
	return (st.Mark == core.MarkPrompt || st.Mark == core.MarkLine) && st.Modes&core.ModeAltScreen == 0
}

// nowhereYet is no cell of a session's
var nowhereYet = view.Spot{Line: -1}

// at is the cell of the program's cursor
func (s *session) at() view.Spot {
	return view.Spot{Line: s.screen.Top() + int64(s.screen.State.CursorY), X: int(s.screen.State.CursorX)}
}

// said takes what an editor of s said, a line that begins or the answer to a question. Any program may have: a line
// begins as an empty one alone, and of answers that one counts which was asked for.
func (c *client) said(m wire.Message) error {
	is := m.(*wire.Line)
	s := c.find(is.Session)
	if s == nil || !s.attached || s.of.joins > 0 || !c.cfg.Line.Vi {
		return nil
	}
	l, came := s.line, s.seq <= 1 // what was said last, behind the first update
	if l == nil {
		p := c.paneOf(s.id)
		l = &line{unknown: true, commands: s.screen.State.Commands, view: view.Edited{Shows: -1}, shared: p != nil && p.Synced}
		s.line = l
	}
	if is.N >= 0 {
		if i := slices.IndexFunc(l.out, func(a query) bool { return a.n == is.N }); i >= 0 {
			a := l.out[i]
			l.out = slices.Delete(l.out, 0, i+1)
			at := len(is.Text)
			for i, n := 0, 0; i < len(is.Text); n++ {
				if n == is.X {
					at = i
					break
				}
				_, size := utf8.DecodeRuneInString(is.Text[i:])
				i += size
			}
			c.answersOf(s, a, is.Text, at)
			return nil
		} else if !came || l.text != nil {
			return nil
		}
	}
	if l.fresh = true; came {
		l.unknown = true
		c.keepsUp(s)
		l.theirs = true // no key of this client's went there
	}
	return nil
}

// answersOf takes the answer to one of the questions: what the shell's editor holds
func (c *client) answersOf(s *session, a query, text string, at int) {
	l := s.line
	was, deaf, waited := l.shell, l.deaf, a.why == looksAt && l.returning && len(l.out) == 0
	l.took, l.deaf, l.returning = time.Since(a.since), false, l.returning && !waited
	if !l.hands() { // else that is what it has by now
		l.shell, l.x, l.sure = text, at, true
	}
	switch {
	case a.why == handed:
		if text != a.text {
			l.kept, c.message, c.owed = true, lineLost, true
		}
		if l.interrupts {
			c.interrupted(s)
		}
	case a.why == comesBack && l.broken:
		if is, _ := l.is(); text == is && text != "" { // it was at something else as that came
			l.returning, l.step, l.due = false, returns, time.Now().Add(settleAfter)
			c.shells(s, config.LineInterrupt)
			c.winds()
			return
		}
		queue := l.queue
		l.returning, l.broken, l.settles, l.unknown, l.until, l.queue = false, false, false, false, time.Time{}, nil
		l.step, l.due = none, time.Time{} // what was drawn since has the line asked for again, in the place of what is typed by then
		c.lineBegins(s)                   // which it says of none, as it goes on with the one it has
		l.queue = queue
		c.comes(s, text, at, was)
	case a.why == comesBack:
		l.returning, l.step, l.due = false, none, time.Time{}
		c.comes(s, text, at, was)
	case l.whose == nobodys && deaf:
		if l.unknown {
			c.asksShell(s, looksAt, "")
			l.unknown = false
			return
		}
		l.whose = ours
		c.comes(s, text, at, was)
	case l.whose == ours && !l.hands() && text != a.text:
		is, x := l.is()
		if is != was {
			c.message = another
		}
		if !l.theirs {
			l.own, l.ownAt, l.theirs = is, x, true
		}
		c.comes(s, text, at, was)
		l.moved = true
	case waited:
		l.astray = false
		c.replays(s)
	}
	c.empties(s)
}

// comes has the line be what the shell has, and keeps what it takes the place of where that is another than the shell had
func (c *client) comes(s *session, text string, at int, had string) {
	l := s.line
	if l.astray && text != "" { // it begins where the shell's does
		l.past, l.placed = view.Spot{}, false
		c.places(s)
	}
	l.astray = false
	if was, x := l.is(); text == "" && l.moved {
		// which is what the shell of any new prompt has, and the text here goes on
	} else if text != was {
		if l.moved = l.moved || !strings.HasSuffix(text[:at], l.ahead); was != had {
			l.own, l.ownAt, l.theirs = was, x, true
		}
		l.text.Take(text, at)
		if l.unseen = nil; text != l.ahead { // else it is what the user typed
			l.unseen = slices.Repeat([]bool{true}, len(text)) // and parts of it that the one before had
		}
	} else if x != at {
		l.text.SetCursor(l.text.Buffer.At(at))
	}
	if l.whose, l.settles, l.ahead, c.owed = ours, false, "", true; l.leaves {
		l.leaves = false
		if at := l.text.Place(); at == edit.AtText || at == edit.AtCharacter {
			c.vi.Do(l.text, edit.Leave)
		}
	}
	c.replays(s)
}

// asksShell asks what the shell's editor holds, by one of two questions in turn, so that no answer to the one before is
// taken for one to this
func (c *client) asksShell(s *session, why purpose, text string) {
	l, key := s.line, terminal.Key(saysKey)
	a := query{why: why, text: text, since: time.Now()}
	if l.odd {
		key, a.n = saysKey+1, 1
	}
	l.odd, l.out = !l.odd, append(l.out, a)
	c.chord(s, key)
	c.winds()
}

// asksBack has the line come back from the shell
func (c *client) asksBack(s *session) {
	l := s.line
	l.returning, l.settles, l.step, l.due = true, false, none, time.Time{}
	c.asksShell(s, comesBack, "")
}

// handsOver gives the shell's editor the text as it is, where that has another or, for a key that may enter it, always:
// its own is emptied, alterm's word pasted and made the line, and what that is then is said
func (c *client) handsOver(s *session, always bool) {
	l := s.line
	text, at := l.is()
	if !always && text == l.shell && (at == l.x || text == "") {
		return
	}
	c.chord(s, emptyKey)
	if text != "" {
		c.tellsShell(s, terminal.Event{Type: terminal.EventPaste, Text: wordOf(text, at)})
		c.chord(s, takesKey)
		l.out = append(l.out, query{n: takenAs, why: handed, text: text, since: time.Now()})
	}
	if text != l.shell {
		l.lingers = time.Now().Add(lingerMost)
	}
	l.shell, l.x, l.cursor, l.sure = text, at, nowhereYet, false
	c.winds()
}

// empties has the shell's editor hold nothing as soon as the text here is another than it has
func (c *client) empties(s *session) {
	l := s.line
	if l.whose != ours || l.returning || l.shell == "" || len(l.out) > 0 {
		return
	}
	if text, _ := l.is(); text != l.shell {
		c.chord(s, emptyKey)
		c.asksShell(s, looksAt, "")
	}
}

// leavesLine gives the shell the line where another may be typing in it from now on: the pane has the focus no more,
// or the client ends
func (c *client) leavesLine(s *session) {
	if s == nil || s.line == nil || !s.attached || s.line.whose != ours {
		return
	}
	if l := s.line; l.looks { // nothing is here but what waits
		l.looks, l.until = false, time.Time{}
		c.releases(s)
	} else if !l.waits() && prompted(&s.screen.State) {
		c.handsOver(s, false)
		l.theirs = true
	}
}

func (c *client) leavesLines() {
	for _, s := range c.sessions {
		c.leavesLine(s)
	}
}

// regains looks after the line of a pane that has the focus again, in which another may have typed
func (c *client) regains(s *session) {
	if l := s.line; l != nil && s.attached && l.whose == ours && !l.waits() {
		if l.unknown {
			c.knows(s)
		} else {
			c.places(s)
		}
	}
}

// interrupted sends the interrupt that the line was handed over for, so that it stands there: what goes with one is
// lost, as the system lets go of what is not read yet
func (c *client) interrupted(s *session) {
	l := s.line
	text, _ := l.is()
	l.out, l.returning, l.leaves, l.interrupts, l.pulls, l.step, l.due = nil, false, false, false, nil, none, time.Time{}
	l.whose, l.kept, l.moved, l.broken, l.settles, l.until = nobodys, text != "", false, true, true, time.Now().Add(sayMost)
	l.step, l.due = returns, time.Now().Add(settleAfter) // as a shell may see to it with the next key alone
	c.shells(s, config.LineInterrupt)
	c.winds()
}

// releases gives the program the keys that waited, as typed ahead: those that type, and none that is a command here
func (c *client) releases(s *session) {
	l := s.line
	queue := l.queue
	l.queue = nil
	for _, ev := range queue {
		if typed := typesOf(ev.Event); ev.Type == terminal.EventPaste {
			l.unknown, l.ahead = true, ""
			c.input(ev.Event)
		} else if typed != "" {
			l.unknown, l.ahead = true, l.ahead+typed
			c.input(ev.Event)
		}
	}
}

// replays does what the keys that waited ask, until one has the next wait
func (c *client) replays(s *session) {
	l := s.line
	for len(l.queue) > 0 && s == c.focus && !l.waits() {
		if l.whose == ours && !readsLine(&s.screen.State) {
			c.pauses(s)
			return
		} else if l.whose == ours && !l.looked {
			c.looksFirst(s)
			return
		}
		ev := l.queue[0]
		if l.queue = l.queue[1:]; ev.Type == terminal.EventPaste {
			c.pasteEdited(ev.Event)
		} else if !c.edited(s, ev.Event, ev.frames) {
			c.input(ev.Event)
		}
	}
}

// keepsUp has the line of s be as the last update has its shell
func (c *client) keepsUp(s *session) {
	l, st := s.line, &s.screen.State
	if l.shared {
		return
	}
	if l.fresh || st.Commands != l.commands {
		c.lineOver(s)
		l.begins, l.fresh, l.commands = l.fresh && st.Mark != core.MarkOutput, false, st.Commands
	}
	if s.hidden() && (l.whose != nobodys || l.waits() || len(l.queue) > 0) {
		c.hides(s)
	}
	if l.sure {
		l.cursor, l.sure = s.at(), false
	}
	now := time.Now()
	switch is := readsLine(st); {
	case !is:
		if l.settles && l.step == returns && !l.broken {
			l.step, l.due = none, time.Time{}
		}
		return
	case l.begins:
		c.lineBegins(s)
	case l.settles:
		l.step, l.due = returns, now.Add(settleAfter)
	case l.pauses:
		l.pauses, l.until = false, time.Time{}
		c.replays(s)
	case l.whose == ours && l.unknown && !l.waits():
		c.knows(s)
	case l.step == returns && l.returning && st.Modes&asksPointer == 0: // what was left is gone
		l.due = now.Add(strayAfter)
	}
	if !l.lingers.IsZero() && l.whose != ours && !l.hands() && s.at() != l.view.At {
		l.lingers, c.owed = time.Time{}, true
	}
	if l.whose == ours || !l.lingers.IsZero() {
		c.places(s)
	}
	c.winds()
}

// lineOver ends the line, as a command began or another line does. One that no key here ended goes on at the next prompt,
// since what is typed yet is the rest of it: a program may print a shell's marks, and so have a line's beginning go. But one
// that is the shell's alone is over with it, whoever entered that, and what it took the place of is back.
func (c *client) lineOver(s *session) {
	l := s.line
	if l.text == nil {
		return
	}
	text, _ := l.is()
	if l.hands() && text != "" {
		l.kept, l.deaf, c.message = true, true, lineLost
	}
	if l.interrupts { // the shell has the line for that alone
		c.shells(s, config.LineInterrupt)
	}
	if on := l.whose != nobodys && !l.settles && text != ""; on && l.theirs && text == l.shell {
		if l.moved, l.kept = l.own != "", l.own == ""; l.moved {
			l.text.Take(l.own, l.ownAt)
			l.marks(text, false)
		}
		if c.message == another {
			c.message = ""
		}
	} else {
		l.moved = l.moved || on
	}
	l.theirs = false
	l.whose, l.out, l.returning, l.leaves, l.interrupts, l.pauses, l.settles, l.pulls, l.looks = nobodys, nil, false, false, false, false, false, nil, false
	l.step, l.due, l.lingers, l.placed, l.asks, c.owed = none, time.Time{}, time.Time{}, false, 0, true
	if l.broken = l.broken && l.fresh && s.screen.State.Mark != core.MarkOutput; !l.broken { // else what waits behind the interrupt does until the prompt is there
		l.until = time.Time{}
	}
	if !l.fresh { // else they are the next line's
		c.releases(s)
	}
}

// lineBegins begins to edit the line that the shell began to read
func (c *client) lineBegins(s *session) {
	l := s.line
	l.begins, l.broken, l.until = false, false, time.Time{}
	if l.moved {
		text, _ := l.is()
		l.moved = text != ""
	}
	switch commands := l.text != nil && l.text.Place() != edit.AtText; {
	case l.moved:
		l.unknown = true
	case l.text != nil && !l.kept && !l.touched: // it begins twice, as fish may say
	case l.kept:
		if l.text.Take("", 0); c.cfg.Line.Commanding && !commands {
			c.vi.Do(l.text, edit.Leave)
		} else if !c.cfg.Line.Commanding && commands {
			c.vi.Do(l.text, edit.Leave)
			c.vi.Insert(l.text)
		}
	default:
		if l.text = edit.NewView(edit.NewBuffer("", lineMost)); !c.cfg.Line.Commanding {
			c.vi.Insert(l.text)
		}
	}
	if l.text.Buffer.String() == "" { // else what is left of it was shown, or not, as before
		l.unseen, l.seen = nil, 0
	}
	l.looked, l.astray, l.own = false, false, ""
	l.kept, l.touched, l.sized, l.keys, l.pressed, l.literal, l.shell, l.x, l.cursor, l.mark = false, false, false, nil, "", false, "", 0, nowhereYet, nowhereYet
	switch {
	case l.deaf:
		l.unknown = false
		c.asksShell(s, looksAt, "")
	case l.enters: // of which any may run yet
		l.enters, l.settles, l.step, l.due = false, true, returns, time.Now().Add(settleAfter)
	default:
		l.whose = ours
		c.knows(s)
		c.replays(s)
	}
	c.owed = true
}

// knows has the line of the pane with the focus be asked for where it is not known, and any other when that has it
func (c *client) knows(s *session) {
	if l := s.line; s == c.focus && l != nil && l.whose == ours && l.unknown && readsLine(&s.screen.State) {
		l.unknown = false
		c.asksBack(s)
	}
}

// places asks where the line begins, at the mark that the shell printed for that
func (c *client) places(s *session) {
	l := s.line
	n := uint32(0)
	n = c.asksMark(s, core.MarkLine, after(s.at()), true, func(m mark) {
		if s.line == l && l.asks == n {
			l.asks = 0
			c.lies(s, m)
		}
	}, func() {
		if s.line == l && l.asks == n {
			l.asks, l.placed = 0, false // another update is to come
		}
	})
	l.asks, l.since = n, time.Now()
}

// lies has the line begin at a mark. Where the shell's cursor is not where its line has it, it is asked for that; and
// where it has the one it is known to have, the line lies as far on as the cursor does: a job wrote over the prompt. One
// with nothing in it lies where that cursor is.
func (c *client) lies(s *session, m mark) {
	l, st := s.line, &s.screen.State
	at, cols, is := m.at, int(st.Cols), s.at()
	if !m.ok {
		at = is
	} else if at.X >= cols {
		at = view.Spot{Line: at.Line + 1}
	}
	if at != l.mark {
		l.mark, l.past = at, view.Spot{}
	}
	if l.whose == ours && !l.waits() && len(l.out) == 0 && l.shell == "" && l.text.Buffer.String() == "" {
		row, _, _ := s.screen.Row(is.Line)
		l.past = view.Spot{Line: is.Line - at.Line, X: is.X - at.X}
		l.astray = l.past != view.Spot{} || is.X < len(row) && row[is.X].Rune > ' ' // or the cursor is ahead of something
		l.looked = l.looked && !l.astray
	}
	at.Line, at.X = at.Line+l.past.Line, min(max(at.X+l.past.X, 0), cols-1)
	row, x := view.Behind(l.shell[:l.x], at.X, cols)
	if ends := (view.Spot{Line: at.Line + int64(row), X: x}); ends == is || l.whose != ours || l.returning || len(l.out) > 0 {
		if l.step == strays {
			l.step, l.due = none, time.Time{}
		}
	} else if l.cursor == is && l.stays {
		l.stays = false
		by := view.Spot{Line: is.Line - ends.Line}
		if row == 0 {
			by.X = is.X - ends.X
		}
		l.past.Line, l.past.X = l.past.Line+by.Line, l.past.X+by.X
		at.Line, at.X = at.Line+by.Line, min(max(at.X+by.X, 0), cols-1)
	} else if wait := strayAfter; l.step == none && s == c.focus && c.focused {
		if l.cursor == is {
			wait = stayFor
		}
		l.step, l.due = strays, time.Now().Add(wait)
		c.winds()
	}
	if !l.placed || l.view.At != at {
		l.placed, l.view.At, c.owed = true, at, true
	}
}

// winds has the client wake as the first of what its lines wait for is due
func (c *client) winds() {
	next := time.Time{}
	sooner := func(t time.Time) {
		if !t.IsZero() && (next.IsZero() || t.Before(next)) {
			next = t
		}
	}
	for _, s := range c.sessions {
		if l := s.line; l != nil {
			sooner(l.due)
			sooner(l.lingers)
			sooner(l.until)
			if len(l.out) > 0 {
				sooner(l.out[0].since.Add(sayMost))
			}
		}
	}
	if next.IsZero() {
		c.lines.Stop()
	} else {
		c.lines.Reset(max(time.Until(next), 0))
	}
}

// dues does what is due of each line
func (c *client) dues() {
	now := time.Now()
	past := func(t time.Time) bool { return !t.IsZero() && !now.Before(t) }
	for _, s := range c.sessions {
		l := s.line
		if l == nil || !s.attached {
			continue
		}
		if past(l.lingers) {
			l.lingers, c.owed = time.Time{}, true
		}
		if past(l.until) { // nothing took the interrupt
			l.until = time.Time{}
			if l.looks { // as well be one that says nothing
				c.hides(s)
			} else if l.broken || l.pauses {
				text, _ := l.is()
				l.moved = l.moved || l.pauses && text != ""
				l.whose, l.broken, l.returning, l.pauses = nobodys, false, false, false
				c.releases(s)
			}
		}
		if len(l.out) > 0 && past(l.out[0].since.Add(sayMost)) {
			c.unanswered(s)
		}
		if !past(l.due) {
			continue
		}
		do := l.step
		l.step, l.due = none, time.Time{}
		switch is := readsLine(&s.screen.State); {
		case do == returns && l.broken:
			c.asksShell(s, comesBack, "")
		case do == returns && (is || l.returning):
			if l.whose == nobodys && s != c.focus {
				l.settles, l.unknown, l.whose = false, true, ours
				break
			}
			if l.whose == given {
				c.tries(s)
			} else {
				c.asksBack(s)
			}
		case do == strays && is && l.whose == ours && !l.waits() && len(l.out) == 0 && s == c.focus:
			if l.stays = l.cursor == s.at(); l.stays { // the shell said what it has with it there: it is the line that lies elsewhere
				c.places(s)
			} else if l.touched && !l.theirs {
				c.asksShell(s, looksAt, l.shell)
			} else { // maybe for another client's search, which a question ends
				l.astray, l.looked = true, false
			}
		case do == leavesIt:
			l.out = nil
			c.sends(s, terminal.KeyEscape, 0, 0)
			l.step, l.due = returns, now.Add(escapeMost)
		}
	}
	c.winds()
}

// unanswered has the keys be the shell's own from here on, which does not answer: until it does, as each line begins
func (c *client) unanswered(s *session) {
	l := s.line
	l.deaf, l.out, l.step, l.due = true, nil, none, time.Time{}
	if l.whose == nobodys {
		return
	}
	c.message, c.owed = noAnswer, true
	if l.interrupts {
		c.interrupted(s)
		return
	}
	text, _ := l.is()
	l.whose, l.returning, l.leaves, l.moved, l.lingers = nobodys, false, false, text != "", time.Time{}
	c.releases(s)
}

// tries has the line come back from a shell that may have something open. A search of its own ends with a key that is
// none of its, as the question is, which is answered then. A program that has the terminal, as fzf, takes no such
// key: where one asks for the pointer, as no shell does, or none answers in a while, an escape leaves it first, and
// the question goes as that is gone, since the two in one would be a key.
func (c *client) tries(s *session) {
	l := s.line
	if s.screen.State.Modes&asksPointer != 0 {
		c.sends(s, terminal.KeyEscape, 0, 0)
		l.returning, l.step, l.due = true, returns, time.Now().Add(escapeMost)
	} else {
		c.asksBack(s)
		l.step, l.due = leavesIt, time.Now().Add(max(leaveAfter, 3*l.took))
	}
	c.winds()
}

// asksPointer is that a program asks for the pointer
const asksPointer = core.ModeMouseClick | core.ModeMouseDrag | core.ModeMouseMotion

// charOf is the character that a key is to a command which waits for one: as it types, and as a line's end, a tab
// or, where that is to be literal, any other that a byte says
func charOf(ev terminal.Event, literal bool) string {
	switch text := typesOf(ev); {
	case text != "":
		return text
	case ev.Key == terminal.KeyTab && ev.Modifiers == 0:
		return "\t"
	case ev.Key == terminal.KeyEnter && !literal:
		return "\n"
	case literal:
		ev.Report = 0
		if b := terminal.AppendKey(nil, ev, terminal.KeyModes{}); len(b) == 1 && b[0] != 0 {
			return string(rune(b[0]))
		}
	}
	return ""
}

// edits has a key be the line's at a prompt where that is edited here, and reports whether it is. Of any other it
// keeps that the shell was typed to.
func (c *client) edits(ev terminal.Event) bool {
	s := c.focus
	if s == nil || s.line == nil || c.list != nil || c.modal() || terminal.LoneKey(ev.Key) || ev.Action == terminal.KeyRelease {
		return false
	}
	c.passes(s)
	return c.edited(s, ev, c.frames)
}

// passes gives the program the keys that waited for a line which has not begun, ahead of one that comes now
func (c *client) passes(s *session) {
	if s.line.whose == nobodys && !s.line.waits() {
		c.releases(s)
	}
}

// edited is that of a key which came as so many frames were flushed
func (c *client) edited(s *session, ev terminal.Event, frames int) bool {
	l, reads, text := s.line, readsLine(&s.screen.State), ""
	if l.text != nil {
		text, _ = l.is()
	}
	if s.hidden() {
		l.ahead, l.unknown, l.enters = "", true, true
		return false
	}
	switch l.asOf = frames; {
	case l.waits():
		if c.interrupts(ev) && !l.looks {
			l.queue = nil
			c.interrupted(s)
		} else if len(l.queue) < queueMost {
			l.queue = append(l.queue, early{ev, c.frames})
		}
		return true
	case l.whose == ours && reads && !l.looked:
		l.queue = append(l.queue, early{ev, frames})
		c.looksFirst(s)
		return true
	case l.whose == ours && reads:
		c.lineKey(s, ev)
		return true
	case l.whose == ours && !c.interrupts(ev):
		l.queue = append(l.queue, early{ev, frames})
		c.pauses(s)
		return true
	case c.interrupts(ev): // what the shell has goes with it, and the text here
		if l.moved, l.kept = false, text != ""; l.whose == ours {
			l.whose = nobodys
		}
	}
	switch l.whose {
	case lent:
		return c.lentTo(s, ev)
	case given:
		return c.givenTo(s, ev)
	}
	typed := typesOf(ev)
	if l.moved && typed == "" && c.mayEnter(ev) {
		l.moved, l.kept, c.message, c.owed = false, true, changed, true
		return true
	}
	if l.ahead += typed; typed == "" {
		l.enters, l.ahead = true, ""
	}
	l.unknown = true
	return false
}

// pauses has the keys wait for the shell to read again, for a moment
func (c *client) pauses(s *session) {
	l := s.line
	l.pauses, l.until = true, time.Now().Add(settleAfter)
	c.winds()
}

// mayEnter reports whether a key that types nothing may have a shell enter its line: any with no command that edits one
func (c *client) mayEnter(ev terminal.Event) bool {
	does, _ := c.cfg.Line.Keys.Asks([]config.Pressed{config.Presses(ev)}, edit.AtText)
	return does.Vi == edit.None && does.Line != config.LineInterrupt && does.Line != config.LineHistoryPrev && does.Line != config.LineHistoryNext
}

// interrupts reports whether a key is the one for that
func (c *client) interrupts(ev terminal.Event) bool {
	does, _ := c.cfg.Line.Keys.Asks([]config.Pressed{config.Presses(ev)}, edit.AtText)
	return does.Line == config.LineInterrupt
}

// lentTo has the shell that completes have a key, and with the next that types or erases, or that leaves the mode
// which types, the line come back
func (c *client) lentTo(s *session, ev terminal.Event) bool {
	l := s.line
	does, _ := c.cfg.Line.Keys.Asks([]config.Pressed{config.Presses(ev)}, edit.AtText)
	switch {
	case does.Vi == edit.Leave:
		l.leaves = true
		c.asksBack(s)
	case does.Line != config.LineNone:
		if does.Line == config.LineSearch {
			l.whose = given
		}
		l.settles = l.settles || does.Line == config.LineEnter || does.Line == config.LineInterrupt
		c.shells(s, does.Line)
	case typesOf(ev) != "" || does.Vi == edit.Erase || does.Vi == edit.EraseWord || does.Vi == edit.EraseLine || does.Vi == edit.DeleteNext:
		c.input(ev)
		c.asksBack(s)
	default:
		return false
	}
	return true
}

// givenTo has the shell that searches have every key but the one that leaves: a search ends by an escape, and of what
// else has the keys, if anything, that is seen by whether the shell answers first
func (c *client) givenTo(s *session, ev terminal.Event) bool {
	l := s.line
	does, _ := c.cfg.Line.Keys.Asks([]config.Pressed{config.Presses(ev)}, edit.AtText)
	if does.Vi != edit.Leave {
		l.settles = l.settles || does.Line == config.LineEnter || does.Line == config.LineInterrupt
		return false
	}
	l.leaves = true
	c.tries(s)
	return true
}

// shells are the keys by which a shell does what a line's own commands ask of it
func (c *client) shells(s *session, does config.LineCommand) {
	switch does {
	case config.LineEnter:
		c.sends(s, terminal.KeyEnter, 0, 0)
	case config.LineComplete:
		c.sends(s, terminal.KeyTab, 0, 0)
	case config.LineHistoryPrev:
		c.sends(s, terminal.KeyUp, 0, 0)
	case config.LineHistoryNext:
		c.sends(s, terminal.KeyDown, 0, 0)
	case config.LineSearch:
		c.sends(s, terminal.KeyRune, 'r', terminal.ModCtrl)
	case config.LineRedraw:
		c.sends(s, terminal.KeyRune, 'l', terminal.ModCtrl)
	case config.LineInterrupt:
		c.sends(s, terminal.KeyRune, 'c', terminal.ModCtrl)
	case config.LineEnd:
		c.sends(s, terminal.KeyRune, 'd', terminal.ModCtrl)
	}
}

// refuses reports whether something in the line came from elsewhere and no frame had shown it as the key came: with
// that no key does what may enter it. The view goes there, so that the next one may.
func (c *client) refuses(s *session) bool {
	l := s.line
	i := slices.Index(l.unseen, true)
	if i < 0 && l.asOf >= l.seen && !l.moved {
		return false
	}
	if c.message, c.owed = notShown, true; l.moved {
		c.message = changed
	}
	l.moved, l.view.Shows = false, max(i, 0)
	return true
}

// saw has what the last frame showed of a line be seen, as so many were flushed
func (l *line) saw(frames int) {
	if l.unseen != nil && l.view.To > l.view.From {
		clear(l.unseen[l.view.From:min(l.view.To, len(l.unseen))])
		if !slices.Contains(l.unseen, true) {
			l.unseen, l.seen = nil, frames
		}
	}
}

// marks keeps, behind a change from the text that was, which bytes no frame has shown yet: what came from elsewhere,
// and what is in the place of any such. What the user typed is none.
func (l *line) marks(was string, typed bool) {
	is := l.text.Buffer.String()
	if is == was || typed && l.unseen == nil {
		return
	}
	lo, hi, least := 0, 0, min(len(was), len(is))
	for lo < least && was[lo] == is[lo] {
		lo++
	}
	for hi < least-lo && was[len(was)-1-hi] == is[len(is)-1-hi] {
		hi++
	}
	unseen, came := make([]bool, len(is)), !typed
	if l.unseen != nil {
		copy(unseen, l.unseen[:lo])
		copy(unseen[len(is)-hi:], l.unseen[len(was)-hi:])
		came = came || slices.Contains(l.unseen[lo:len(was)-hi], true)
	}
	for i := lo; i < len(is)-hi; i++ {
		unseen[i] = came
	}
	if l.unseen = nil; slices.Contains(unseen, true) {
		l.unseen = unseen
	}
}

// lineKey does what a key asks of the line
func (c *client) lineKey(s *session, ev terminal.Event) {
	l, e := s.line, &c.vi
	c.look, l.touched, l.theirs = nil, true, false
	c.scroll(s, -s.screen.Back)
	if l.view.Shows, c.owed = -1, true; !l.sized {
		if l.sized = true; s.told != (size{int(s.screen.State.Cols), int(s.screen.State.Rows)}) {
			if g := c.groupOf(c.group); g != nil {
				c.lead(g) // as a key has the session be of this client's size, and none goes yet
			}
		}
	}
	at, was := l.text.Place(), l.text.Buffer.String()
	if at == edit.AtCharacter {
		literal := l.literal
		if l.literal = false; charOf(ev, literal) != "" {
			c.typesIn(s, charOf(ev, literal))
			l.marks(was, literal || !l.puts())
			l.says(ev)
			c.empties(s)
			return
		}
		e.Do(l.text, edit.Leave)
		at = l.text.Place()
		if does, _ := c.cfg.Line.Keys.Asks([]config.Pressed{config.Presses(ev)}, at); does.Vi == edit.Leave {
			l.says(ev)
			return
		}
	}
	p, does, begins := config.Presses(ev), config.Press{}, false
	if len(l.keys) == 0 && at == edit.AtMotion && p == l.operator {
		does.Vi = l.op
	} else if l.keys = append(l.keys, p); true {
		if does, begins = c.cfg.Line.Keys.Asks(l.keys, at); begins {
			l.pressed += nameOf(ev)
			return
		}
	}
	first := len(l.keys) <= 1
	l.keys = l.keys[:0]
	typed := true
	switch text := typesOf(ev); {
	case does.Line != config.LineNone:
		if !c.lineDoes(s, does.Line) {
			l.says(ev)
			return
		}
	case does.Digit > 0:
		e.Digit(l.text, does.Digit-1)
	case does.Vi == edit.PutBehind || does.Vi == edit.PutAhead:
		if typed = false; c.pullsFor(s, e.Reads(l.text), func() { e.Do(l.text, does.Vi) }) {
			l.says(ev)
			return
		}
	case does.Vi != edit.None:
		typed = does.Vi != edit.Undo && does.Vi != edit.Redo && does.Vi != edit.Again
		if e.Do(l.text, does.Vi); l.text.Place() == edit.AtMotion {
			l.operator, l.op = p, does.Vi
		}
		l.literal = does.Vi == edit.Literal
	case first && at == edit.AtText && text != "":
		e.Type(l.text, text)
	case first && text == "":
		if !c.refuses(s) {
			c.handsOver(s, true)
			l.whose = given
			c.input(ev)
		}
		l.text.Count()
		l.says(ev)
		return
	default:
		l.text.Count() // it is no command
	}
	l.marks(was, typed)
	l.says(ev)
	if text, _ := l.is(); text == "" { // by its user's own keys
		l.moved = false
	}
	c.empties(s)
}

// typesIn has the text of a character typed, with what is on the clipboard for one that names that
func (c *client) typesIn(s *session, char string) {
	l := s.line
	if r := []rune(char)[0]; l.puts() && (r == '+' || r == '*') {
		c.pullsFor(s, r, func() { c.vi.Type(l.text, char) })
		return
	}
	c.vi.Type(l.text, char)
}

// puts reports whether the character that the line waits for names a register to be put
func (l *line) puts() bool { return l.text.Mode() == edit.Inserting || l.text.Mode() == edit.Replacing }

// pullsFor has what a register of the system's holds be asked for, in a window, and do done once it is here: with
// nothing there the command is let go of
func (c *client) pullsFor(s *session, r rune, do func()) bool {
	sel := terminal.SelectionClipboard
	switch {
	case c.desktop == nil || r != '+' && r != '*':
		do()
		return false
	case r == '*':
		sel = c.primary()
	}
	l := s.line
	var asked *pull
	asked = c.pull(sel, func(text string) {
		if s.line != l || l.pulls != asked {
			return // the line went meanwhile
		}
		if l.pulls = nil; text == "" {
			l.text.Count()
		} else {
			was := l.text.Buffer.String()
			c.vi.Registers.Hold(r, strings.ReplaceAll(text, "\r\n", "\n"))
			do()
			l.marks(was, false)
			l.pressed, c.owed = "", true
			c.empties(s)
		}
		c.replays(s)
	})
	l.pulls = asked
	return true
}

// says keeps what was pressed of a command, for the strip, until it is done
func (l *line) says(ev terminal.Event) {
	if l.text.Begun() || l.text.Place() == edit.AtCharacter {
		l.pressed += nameOf(ev)
	} else {
		l.pressed = ""
	}
}

// nameOf is a key as the strip has it: what it types, or its name
func nameOf(ev terminal.Event) string {
	if text := typesOf(ev); text != "" && text != " " {
		return text
	}
	return config.Presses(ev).String()
}

// lineDoes does one of a line's own commands, and reports whether the text here may be another for it
func (c *client) lineDoes(s *session, does config.LineCommand) bool {
	l := s.line
	text, _ := l.is()
	switch does {
	case config.LineRowNew:
		if l.text.Place() == edit.AtText {
			c.vi.Type(l.text, "\n")
		} else {
			c.vi.Do(l.text, edit.OpenBelow)
		}
		return true
	case config.LineHistoryPrev, config.LineHistoryNext:
		y, by := l.text.Cursor().Line, edit.RowUp
		if does == config.LineHistoryNext {
			y, by = l.text.Buffer.Lines()-1-y, edit.RowDown
		}
		if y > 0 {
			c.vi.Do(l.text, by)
			return true
		}
		n := l.text.Count()
		c.handsOver(s, false)
		for range min(n, 1000) {
			c.shells(s, does)
		}
		c.asksBack(s)
		return false
	case config.LineRedraw:
		c.shells(s, does)
		return false
	}
	l.text.Count()
	switch does {
	case config.LineInterrupt:
		if c.handsOver(s, false); l.hands() {
			l.interrupts = true
		} else {
			c.interrupted(s)
		}
	case config.LineEnd:
		if text == "" {
			c.handsOver(s, false)
			c.shells(s, does)
		}
	case config.LineEnter, config.LineComplete, config.LineSearch:
		if c.refuses(s) {
			return false
		}
		c.handsOver(s, true)
		c.shells(s, does)
		switch does {
		case config.LineEnter:
			l.whose, l.unknown, l.enters, l.ahead, l.settles = nobodys, false, false, "", true
		case config.LineComplete:
			l.whose = lent
		default:
			l.whose = given
		}
	}
	return false
}

// pastesIn has a text be the line's as a paste is: at the cursor, a row for each of its lines. One that the line has
// no room for is the shell's own.
func (c *client) pastesIn(s *session, text string) {
	l := s.line
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	was := l.text.Buffer.String()
	c.look, l.touched, l.theirs = nil, true, false
	c.scroll(s, -s.screen.Back)
	if l.view.Shows, c.owed = -1, true; len(was)+len(text) > lineMost {
		if !c.refuses(s) {
			c.handsOver(s, true)
			l.whose = given
			c.pastesTo(text)
		}
		return
	}
	commands := l.text.Place() != edit.AtText
	if commands {
		if l.text.Count(); l.text.Place() == edit.AtSelection {
			c.vi.Do(l.text, edit.Change)
		} else {
			c.vi.Insert(l.text)
		}
	}
	c.vi.Type(l.text, text)
	if commands {
		c.vi.Do(l.text, edit.Leave)
	}
	l.marks(was, false)
	c.empties(s)
}

// pasteEdited has a paste be the line's of the pane with the focus, where it is edited here, and reports whether
// it is
func (c *client) pasteEdited(ev terminal.Event) bool {
	s := c.focus
	if s == nil || s.line == nil {
		return false
	}
	switch l := s.line; {
	case s.hidden():
		l.ahead, l.unknown, l.enters = "", true, true
		return false
	case l.waits():
		if len(l.queue) < queueMost {
			l.queue = append(l.queue, early{ev, c.frames})
		}
	case l.whose == ours && readsLine(&s.screen.State) && !l.looked:
		l.queue = append(l.queue, early{ev, c.frames})
		c.looksFirst(s)
	case l.whose == ours && readsLine(&s.screen.State):
		c.pastesIn(s, ev.Text)
	case l.whose == ours:
		l.queue = append(l.queue, early{ev, c.frames})
		c.pauses(s)
	case l.whose == lent:
		c.pastesTo(ev.Text)
		c.asksBack(s)
	default:
		l.unknown, l.ahead = true, ""
		return false
	}
	return true
}

// systems are the registers of the system's clipboard and its primary selection
var systems = map[terminal.Selection]rune{terminal.SelectionClipboard: '+', terminal.SelectionPrimary: '*'}

// tellsSystem puts on the system's what a command wrote to a register of its
func (c *client) tellsSystem(name rune, text string) {
	sel := terminal.SelectionClipboard
	if name == '*' {
		sel = c.primary()
	}
	if !c.copy(sel, text) {
		c.message, c.owed = notCopied, true
	}
}

// holdsText has the registers have what was put on the system's, which nested nothing else tells, and the copies kept
// what the clipboard was given, whoever made it
func (c *client) holdsText(sel terminal.Selection, text string) {
	if c.vi.Registers.Hold(systems[sel], text); sel == terminal.SelectionClipboard {
		c.keeps(text)
	}
}

// overlays gives a pane of the frame the line that is edited over it, and takes away one that is not
func (c *client) overlays(s *session) {
	l := s.line
	s.pane.Edited, l.view.From, l.view.To = nil, 0, 0
	if l.text == nil || !l.placed || !prompted(&s.screen.State) && l.lingers.IsZero() || l.lingers.IsZero() && (l.whose != ours || s != c.focus) {
		return
	} else if l.astray && l.shell != "" && l.shell == l.text.Buffer.String() { // what the shell has by now shows
		return
	}
	l.view.Text, l.view.Shape, l.view.Under = l.text, c.cfg.Line.Shapes[l.text.Mode()], l.shell
	s.pane.Edited = &l.view
}

// lineTold is what the strip tells of the line with the focus: whose it is, or the mode it is in, and what was
// pressed of a command
func (c *client) lineTold() (when config.When, keys string) {
	if c.focus == nil || c.focus.line == nil || c.focus.line.whose == nobodys || !prompted(&c.focus.screen.State) {
		return config.Always, ""
	}
	l := c.focus.line
	if l.whose != ours {
		return config.WhenShell, ""
	}
	return [...]config.When{edit.Commanding: config.WhenCommand, edit.Inserting: config.WhenInsert, edit.Replacing: config.WhenReplace,
		edit.Selecting: config.WhenVisual, edit.SelectingRows: config.WhenVisual}[l.text.Mode()], l.pressed
}
