package client

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// prompt is a client over a shell of the test's own, whose editor is as readline's with doc/shell.md's lines, and which
// answers, searches, completes and runs in the time that the test gives it. What it completes and what a program beside
// it says holds runes that no key types.
type prompt struct {
	*driven
	r       *rand.Rand
	line    []rune
	at      int
	old     []string // its history, and how far back it is there
	back    int
	search  bool
	runs    bool             // a command does,
	ahead   []terminal.Event // over which this was typed
	mute    bool             // it answers no question
	handed  bool             // its line is one that alterm handed it, and nothing came since
	entered []string         // the lines that it ran, and of those alterm handed it
	ours    []string
	enters  int // the keys that enter one, as they came
	frames  []string
	ids     []enterKey // the keys that enter, as they were pressed: the one that comes now, those that wait and those sent for
	now     int
	wait    []int
	by      [][]int
	since   bool // keys came since the last frame, which hold what they do
	bad     string
}

// enterKey is a key that enters a line: the frames flushed as it was pressed, and whether others came since the last
type enterKey struct {
	frames int
	since  bool
}

const ground = "\x1b]133;D;0\a\x1b]133;E;;0;\a\x1b]133;A\a$ \x1b]133;B\a\x1b[?2004h\x1b7"

// byVi has a line edited here
const byVi = "[line]\nedit = \"vi\"\n"

func atPrompt(t *testing.T, seed uint64, cfg config.Config) *prompt {
	p := &prompt{r: rand.New(rand.NewPCG(seed, 31)), now: -1}
	k := vt.New(60, 24, 100)
	p.driven = drive(t, cfg, k, 0)
	p.input, p.driven.says = p.key, p.sends
	p.check = func(rows []string) {
		l := p.client.focus.line
		p.frames, p.since = append(p.frames, strings.Join(rows, "\n")), l != nil && len(l.queue) > 0
	}
	p.prints(ground)
	p.goes()
	return p
}

func (p *prompt) prints(s string) { p.writes = append(p.writes, s) }

// goes has all that is under way be done but for what waits for its time
func (p *prompt) goes() { p.settle(p.r) }

// passes has time pass, and the client wake as it is due
func (p *prompt) passes(d time.Duration) {
	for end := time.Now().Add(d); ; {
		select {
		case <-p.client.lines.C:
			p.client.dues()
		case <-p.client.retry.C:
		case <-time.After(time.Until(end)):
			p.draw(nil)
			p.goes()
			return
		}
		p.draw(nil)
		p.goes()
	}
}

// press has the terminal's keys come: a text's each by itself
func (p *prompt) press(evs ...terminal.Event) {
	for _, ev := range evs {
		if ev.Key == terminal.KeyEnter && ev.Type == terminal.EventKey {
			p.ids = append(p.ids, enterKey{len(p.frames), p.since})
			ev.Base = rune(len(p.ids))
		}
		p.since = p.since || ev.Type == terminal.EventKey && ev.Key != terminal.KeyEnter
		p.now = int(ev.Base) - 1
		p.draw(p.client.event(ev))
	}
}

// held is which of the keys that enter wait in the line's queue
func (p *prompt) held() (ids []int) {
	if s := p.client.focus; s != nil && s.line != nil {
		for _, ev := range s.line.queue {
			if ev.Key == terminal.KeyEnter && ev.Type == terminal.EventKey {
				ids = append(ids, int(ev.Base)-1)
			}
		}
	}
	return ids
}

// sends has each Enter that the client sends be known as for the key that asked for it: the one that came, or one of
// those that waited and do no more, of which the first may have entered nothing
func (p *prompt) sends(ms []wire.Message) {
	of, is := []int{p.now}, p.held()
	if n := len(p.wait) - len(is); n > 0 {
		of = p.wait[:n]
	}
	p.now, p.wait = -1, is
	for _, m := range ms {
		if in, ok := m.(*wire.Input); ok && in.Event.Type == terminal.EventKey && in.Event.Key == terminal.KeyEnter {
			if of[0] < 0 {
				p.bad = "an Enter goes that no key pressed"
			}
			p.by = append(p.by, of)
		}
	}
}

func typedKey(r rune) terminal.Event {
	ev := terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r, Text: string(r), Report: terminal.KeyReportFull}
	if r >= 'A' && r <= 'Z' {
		ev.Rune, ev.Shifted, ev.Modifiers = r+32, r, terminal.ModShift
	}
	return ev
}

func keys(s string) (evs []terminal.Event) {
	for _, r := range s {
		switch r {
		case '\r':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEnter, Report: terminal.KeyReportFull})
		case '\t':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyTab, Report: terminal.KeyReportFull})
		case '\x1b':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyEscape, Report: terminal.KeyReportFull})
		case '\x7f':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyBackspace, Report: terminal.KeyReportFull})
		case '↑':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyUp, Report: terminal.KeyReportFull})
		case '↓':
			evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyDown, Report: terminal.KeyReportFull})
		default:
			if r < ' ' {
				evs = append(evs, terminal.Event{Type: terminal.EventKey, Key: terminal.KeyRune, Rune: r + 'a' - 1, Modifiers: terminal.ModCtrl, Report: terminal.KeyReportFull})
			} else {
				evs = append(evs, typedKey(r))
			}
		}
	}
	return evs
}

func pastes(s string) terminal.Event { return terminal.Event{Type: terminal.EventPaste, Text: s} }

// key is one that the shell's terminal gives it
func (p *prompt) key(ev terminal.Event) {
	if ev.Type == terminal.EventKey && ev.Key == terminal.KeyEnter {
		p.enters++
	}
	if p.runs {
		if ev.Type == terminal.EventKey && ev.Modifiers&terminal.ModCtrl != 0 && ev.Rune == 'c' {
			p.ahead = nil
			p.ends()
		} else {
			p.ahead = append(p.ahead, ev)
		}
		return
	}
	puts := func(s string) {
		p.line = slices.Insert(p.line, p.at, []rune(s)...)
		p.at += len([]rune(s))
	}
	chord := ev.Modifiers == terminal.ModCtrl|terminal.ModAlt|terminal.ModShift
	was := p.handed
	p.handed = false
	switch {
	case ev.Type == terminal.EventPaste:
		p.search = false
		puts(strings.ReplaceAll(ev.Text, "\r", "\n"))
	case ev.Type != terminal.EventKey:
		p.handed = was
		return
	case chord && (ev.Key == terminal.KeyF9 || ev.Key == terminal.KeyF10):
		if p.handed, p.search = was, false; !p.mute {
			p.says(int(ev.Key - terminal.KeyF9))
		}
	case chord && ev.Key == terminal.KeyF11:
		p.line, p.at, p.search = nil, 0, false
	case chord && ev.Key == terminal.KeyF12:
		w := strings.Split(string(p.line), " ")
		p.line, p.at = nil, 0
		if len(w) == 4 && w[0] == ":" {
			text := ""
			for i := 0; i < len(w[3]); i++ {
				if w[3][i] == '%' {
					n, _ := strconv.ParseUint(w[3][i+1:i+3], 16, 8)
					text, i = text+string([]byte{byte(n)}), i+2
				} else {
					text += w[3][i : i+1]
				}
			}
			p.at, _ = strconv.Atoi(w[1])
			p.line, p.handed = []rune(text), true
		}
		if !p.mute {
			p.says(2)
		}
	case ev.Key == terminal.KeyEnter:
		p.runsIt(was)
		return
	case ev.Key == terminal.KeyTab:
		puts("Σle ")
	case ev.Key == terminal.KeyEscape:
		p.search = false
	case ev.Key == terminal.KeyBackspace:
		if p.at > 0 {
			p.at--
			p.line = slices.Delete(p.line, p.at, p.at+1)
		}
	case ev.Key == terminal.KeyUp || ev.Key == terminal.KeyDown:
		if ev.Key == terminal.KeyUp && p.back < len(p.old) {
			p.back++
		} else if ev.Key == terminal.KeyDown && p.back > 0 {
			p.back--
		} else {
			return
		}
		if p.line = nil; p.back > 0 {
			p.line = []rune(p.old[len(p.old)-p.back])
		}
		p.at = len(p.line)
	case ev.Modifiers&terminal.ModCtrl != 0 && ev.Rune == 'c':
		p.line, p.at, p.back, p.search = nil, 0, 0, false
		p.prints("^C\r\n" + ground)
		return
	case ev.Modifiers&terminal.ModCtrl != 0 && ev.Rune == 'r':
		p.search = true
	case ev.Modifiers&terminal.ModCtrl != 0:
	case ev.Text != "" && p.search:
		if n := len(p.old); n > 0 {
			p.line = []rune(p.old[p.r.IntN(n)])
			p.at = len(p.line)
		}
	case ev.Text != "":
		puts(ev.Text)
	}
	p.redraws()
}

// another has a second client on the pane give the shell what it likes, its Enter among that, which enters none of this one's
func (p *prompt) another(evs ...terminal.Event) {
	for _, ev := range evs {
		n := len(p.entered)
		p.handed = false
		if p.key(ev); ev.Type == terminal.EventKey && ev.Key == terminal.KeyEnter {
			p.entered, p.enters = p.entered[:n], p.enters-1
		}
	}
	p.handed = false
}

// gives is a line as a client hands it over
func gives(text string) []terminal.Event {
	key := terminal.Event{Type: terminal.EventKey, Key: emptyKey, Modifiers: terminal.ModCtrl | terminal.ModAlt | terminal.ModShift, Report: terminal.KeyReportFull}
	takes := key
	takes.Key = takesKey
	return []terminal.Event{key, pastes(wordOf(text, len(text))), takes}
}

func (p *prompt) says(n int) {
	var b strings.Builder
	for _, c := range []byte(string(p.line)) {
		if c < ' ' || c == '%' || c == 0x7f {
			fmt.Fprintf(&b, "%%%02x", c)
		} else {
			b.WriteByte(c)
		}
	}
	p.prints(fmt.Sprintf("\x1b]133;E;%d;%d;%s\a", n, p.at, b.String()))
}

func (p *prompt) redraws() {
	draw := func(l []rune) string { return strings.ReplaceAll(string(l), "\n", "\r\n") }
	p.prints("\x1b8\x1b[J" + draw(p.line) + "\x1b8" + draw(p.line[:p.at]))
}

// runsIt has the shell run its line, which alterm handed it or not
func (p *prompt) runsIt(handed bool) {
	line := string(p.line)
	p.entered = append(p.entered, line)
	if handed {
		p.ours = append(p.ours, line)
		p.shownAhead(line)
	}
	if p.line, p.at, p.back, p.search = nil, 0, 0, false; strings.TrimSpace(line) != "" {
		p.old = append(p.old, line)
	}
	p.prints("\x1b[?2004l\x1b[H\x1b[2J")
	if line == "" {
		p.prints(ground)
		return
	}
	p.prints("\x1b]133;C\a")
	p.runs = true
}

// ends has the command end, and what was typed over it be the next line's
func (p *prompt) ends() {
	p.runs = false
	p.prints("out\r\n" + ground)
	ahead := p.ahead
	p.ahead = nil
	for _, ev := range ahead {
		if ev.Type == terminal.EventKey && ev.Key == terminal.KeyEnter {
			p.enters--
		}
		p.key(ev)
	}
}

// shownAhead holds a line that is entered to having been on a frame whole ahead of the key that entered it, but for one
// that holds none but what keys typed
func (p *prompt) shownAhead(line string) {
	if !strings.ContainsAny(line, "ΣΩΠ") {
		return
	}
	rows := strings.Split(strings.TrimRight(line, " \n"), "\n")
	for i := range rows {
		rows[i] = strings.TrimRight(rows[i], " ")
	}
	want := strings.Join(rows, "\n") // behind whatever stands there for a prompt
	if of := p.by[p.enters-1]; !slices.ContainsFunc(of, func(by int) bool {
		return slices.ContainsFunc(p.frames[:p.ids[by].frames], func(f string) bool {
			if strings.Contains(f+"\n", want+"\n") {
				return true
			}
			for _, r := range "ΣΩΠ" { // but for what the user typed since
				if strings.Count(line, string(r)) > strings.Count(f, string(r)) {
					return false
				}
			}
			return p.ids[by].since
		})
	}) {
		n := p.ids[of[len(of)-1]].frames
		p.bad = fmt.Sprintf("%q is entered, and no frame of the %d ahead of that key shows it, the last\n%s", line, n, p.frames[max(n-1, 0)])
	}
}

// gone is the keys and pastes that the program was given since the last call, as what they are
func (p *prompt) gone() (keys []string) {
	for _, m := range p.asked {
		ev := terminal.Event{}
		switch m := m.(type) {
		case *wire.Input:
			ev = m.Event
		case *wire.Typed: // alterm's own words
			ev = m.Event
		}
		if ev.Type == terminal.EventPaste {
			keys = append(keys, "paste "+ev.Text)
		} else if m.Type() == wire.TypeInput || m.Type() == wire.TypeTyped {
			keys = append(keys, config.Presses(ev).String())
		}
	}
	return keys
}

// is holds the line to a text, its cursor behind so many bytes, and what the strip has at its right
func (p *prompt) is(what, text string, at int, strip string) {
	p.t.Helper()
	is, x := p.client.focus.line.is()
	frame, _ := p.term.last()
	rows := texts(frame, p.term.w)
	first, _, _ := strings.Cut(strings.ReplaceAll(text, "\x1b", "^["), "\n")
	if is != text || x != at || !strings.HasSuffix(rows[len(rows)-1], strip) || !slices.Contains(rows, strings.TrimRight("$ "+first, " ")) {
		p.t.Errorf("%s: %q at %d, want %q at %d, with %q, and the frame is\n%s", what, is, x, text, at, strip, strings.TrimSpace(strings.Join(rows, "\n")))
	}
}

// The keys of a line are vi's by the settings, with a count, a register, an object and an operator that is doubled; the
// strip says the mode and what is pressed of a command, and the cursor has the mode's shape. What goes to the shell is
// nothing until the line does, whole.
func TestALineIsEditedByVisKeys(t *testing.T) {
	cfg := set(t, "[line]\nedit = \"vi\"\ncursor = { visual = \"underline\", replace = \"bar\" }\n[strip]\nright = [{ text = \"<{mode}{ keys}>\" }, { time = \"!\", when = \"visual\" }]\n[cursor]\nbar = { as = \"block\", color = \"#010203\" }\n")
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, cfg)
		p.client.tend() // for the clock
		p.is("a line begins", "", 0, "<insert>")
		for _, c := range []struct {
			keys, text string
			at         int
			strip      string
			shape      terminal.CursorShape
		}{
			{"echo one two", "echo one two", 12, "<insert>", terminal.CursorBar}, {"\x1b", "echo one two", 11, "<command>", terminal.CursorBlock}, {"2", "echo one two", 11, "<command 2>", terminal.CursorBlock},
			{"b", "echo one two", 5, "<command>", terminal.CursorBlock}, {"\"ayiw", "echo one two", 5, "<command>", terminal.CursorBlock}, {"d", "echo one two", 5, "<command d>", terminal.CursorBlock}, {"i", "echo one two", 5, "<command di>", terminal.CursorBlock},
			{"w", "echo  two", 5, "<command>", terminal.CursorBlock}, {"\"aP", "echo one two", 7, "<command>", terminal.CursorBlock}, {"guu", "echo one two", 0, "<command>", terminal.CursorBlock}, {"g~~", "ECHO ONE TWO", 0, "<command>", terminal.CursorBlock},
			{"u", "echo one two", 0, "<command>", terminal.CursorBlock}, {"ve", "echo one two", 3, "<visual>!", terminal.CursorUnderline}, {"\x1b", "echo one two", 3, "<command>", terminal.CursorBlock}, {"Rab", "echab ne two"[:3] + "abone two", 5, "<replace>", terminal.CursorBar},
			{"\x1b", "echabone two", 4, "<command>", terminal.CursorBlock}, {"fx", "echabone two", 4, "<command>", terminal.CursorBlock}, {"f", "echabone two", 4, "<command f>", terminal.CursorBlock}, {"o", "echabone two", 5, "<command>", terminal.CursorBlock},
			{"r\r", "echab\nne two", 6, "<command>", terminal.CursorBlock}, {"dd", "echab", 0, "<command>", terminal.CursorBlock}, {"A\x16\x1b", "echab\x1b", 6, "<insert>", terminal.CursorBar}, {"\x7f\x17", "", 0, "<insert>", terminal.CursorBar}, {"ab", "ab", 2, "<insert>", terminal.CursorBar},
		} {
			p.press(keys(c.keys)...)
			p.goes() // as the first key waits to know that the terminal shows what is typed
			if p.is(fmt.Sprintf("%q", c.keys), c.text, c.at, c.strip); p.term.placed.Shape != c.shape {
				t.Errorf("%q has the cursor be of shape %v, not %v", c.keys, p.term.placed.Shape, c.shape)
			}
		}
		if ink := p.client.caret.color; !ink.Set || ink.B != 3 {
			t.Errorf("the cursor's color is %+v, not the settings' for a bar", ink)
		}
		if gone := p.gone(); len(gone) > 0 {
			t.Errorf("the shell was given %q", gone)
		}
		p.press(keys("\r")...)
		if gone, want := p.gone(), []string{"ctrl_alt_shift_f11", "paste : 2 2 ab", "ctrl_alt_shift_f12", "enter"}; !slices.Equal(gone, want) {
			t.Errorf("the line goes by %q, not %q", gone, want)
		}
		p.goes()
		if !slices.Equal(p.ours, []string{"ab"}) {
			t.Errorf("%q is entered", p.ours)
		}
	})
}

// A count goes through as much of the shell's history, and a chord that does nothing here is the shell's, with the line
func TestWhatIsTheShellsGoesThereWithTheLine(t *testing.T) {
	cfg := set(t, byVi)
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, cfg)
		for _, l := range []string{"one\r", "two\r", "three\r"} {
			p.press(keys(l)...)
			p.goes()
			p.ends()
			p.goes()
		}
		p.press(keys("x")...)
		p.goes()
		p.press(keys("\x1b3k")...)
		if gone, want := p.gone(), []string{"ctrl_alt_shift_f11", "paste : 0 1 x", "ctrl_alt_shift_f12", "up", "up", "up", "ctrl_alt_shift_f10"}; !slices.Equal(gone, want) && !slices.Equal(gone, append(want[:6:6], "ctrl_alt_shift_f9")) {
			t.Errorf("3k goes by %q, not %q", gone, want)
		}
		p.goes()
		p.is("three lines back", "one", 2, "")
		p.press(keys("A ab\x1a")...)
		p.goes()
		if string(p.line) != "one ab" || p.client.focus.line.whose != given {
			t.Errorf("behind a chord with no command the shell has %q, and the keys are %d's", string(p.line), p.client.focus.line.whose)
		}

		p = atPrompt(t, 1, cfg) // and so is any that is to pass alterm by
		p.press(keys("x")...)
		p.goes()
		p.press(chord('b', terminal.ModCtrl), typedKey('i'), typedKey('j'))
		if gone, want := p.gone(), []string{"ctrl_alt_shift_f11", "paste : 1 1 x", "ctrl_alt_shift_f12", "j"}; !slices.Equal(gone, want) || p.client.focus.line.whose != given {
			t.Errorf("a key to pass goes by %q, not %q", gone, want)
		}
	})
}

// A register of the system's is the clipboard: what a command writes there is copied, by its name or for all as the settings
// have it, and what one puts from there is asked for in a window, and nested what alterm copied last
func TestALinesRegistersAreTheClipboard(t *testing.T) {
	cfg := set(t, byVi)
	synctest.Test(t, func(t *testing.T) {
		for _, all := range []bool{false, true} {
			cfg := cfg
			cfg.Line.Clipboard = all
			c, d := windowed(cfg, core.ModeBracketedPaste)
			st := c.focus.screen.State
			st.Mark, st.Modes = core.MarkLine, st.Modes|core.ModeBracketedPaste
			c.focus.screen.State = st
			c.handle(&wire.Line{Session: 1, N: -1})
			c.keepsUp(c.focus)
			for _, q := range c.questions {
				q.take(mark{ok: true, at: c.focus.at()})
			}
			c.questions = nil
			c.focus.line.returning, c.focus.line.out, c.focus.line.looked = false, nil, true
			press := func(s string) {
				for _, ev := range keys(s) {
					c.event(ev)
				}
			}
			copied := func() string {
				select {
				case s := <-d.copied:
					return s
				default:
					return ""
				}
			}
			press("ab cd\x1b0")
			if press("yw"); (copied() != "") != all {
				t.Errorf("clipboard = %v: a copy that names no register goes there, or not", all)
			}
			if press("\"+yiw"); !strings.Contains(copied(), "ab") {
				t.Error("\"+yiw copies nothing")
			}
			d.boards[terminal.SelectionClipboard] = "from outside"
			press("$\"+px") // which waits for that
			if is, _ := c.focus.line.is(); is != "ab cd" {
				t.Errorf("%q before the clipboard is here", is)
			}
			c.pulledIs(<-c.pulled())
			if is, _ := c.focus.line.is(); is != "ab cdfrom outsid" {
				t.Errorf("clipboard = %v: \"+p has the line be %q", all, is)
			}
			d.boards[terminal.SelectionClipboard] = ""
			press("\"+px") // of which the key behind it alone does anything
			c.pulledIs(<-c.pulled())
			if is, _ := c.focus.line.is(); is != "ab cdfrom outsi" {
				t.Errorf("clipboard = %v: \"+p of an empty one has the line be %q", all, is)
			}
			press("a\r")
			if c.message != notShown {
				t.Errorf("what was put is entered with no frame of it: %q", c.message)
			}
		}
	})
}

// Nested a register of the system's is put as a line is typed like any other, and its name is no part of the text
func TestARegisterNestedIsPutAsTheLineIsTyped(t *testing.T) {
	cfg := set(t, byVi+"\n[vi.insert]\nregister = \"ctrl_g\"\n")
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, cfg)
		p.press(keys("ab\x1b\"+yiwA \x07+")...)
		p.goes()
		if is, _ := p.client.focus.line.is(); is != "ab ab" {
			t.Errorf("the line is %q, want %q", is, "ab ab")
		}
	})
}

// Off, as with nothing set, no line is asked for nor taken, and every key goes as it came. Turned off as the settings are read
// again, or with the focus gone, the shell is given the line that was edited.
func TestALineIsTheShellsWithTheSettingOff(t *testing.T) {
	cfg := set(t, byVi)
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, unthemed())
		if watch(p.client.cfg).Lines || p.client.focus.line != nil {
			t.Error("with nothing set lines are asked for, or taken")
		}
		evs := keys("ab\x1b\x7f\t↑\x12\r")
		for _, ev := range evs {
			p.press(ev)
		}
		for i, m := range p.asked {
			if evs[i].Key == terminal.KeyEnter {
				evs[i].Base = 1 // by which press counts it
			}
			if in, ok := m.(*wire.Input); !ok || in.Event != evs[i] {
				t.Errorf("%v goes for %v", m, evs[i])
			}
		}
		p.goes()
		p = atPrompt(t, 1, cfg)
		p.press(keys("one two")...)
		p.draw(p.client.event(terminal.Event{Type: terminal.EventFocus}))
		if p.goes(); string(p.line) != "one two" {
			t.Errorf("with the focus gone the shell has %q", string(p.line))
		}
		p.draw(p.client.event(terminal.Event{Type: terminal.EventFocus, Focused: true}))
		p.press(keys(" b")...)
		p.goes()
		p.is("with the focus back", "one two b", 9, "")
		p.client.use(unthemed())
		p.draw(nil)
		if p.goes(); string(p.line) != "one two b" || p.client.focus.line != nil {
			t.Errorf("with the setting off the shell has %q", string(p.line))
		}
		p.client.use(cfg)
		if ms := said(p.client); !slices.ContainsFunc(ms, func(m wire.Message) bool { w, ok := m.(*wire.Watch); return ok && w.Lines }) {
			t.Errorf("with the setting on again lines are not asked for, but %v", ms)
		}
	})
}

// What a second client on a pane does there is its own. Where no key is here none asks for it, which would end its search or
// have it lose what completes, and it shows as the shell has it; the next key goes to that. Entered it is over here too,
// as is a line of this client's that the focus left behind; and one that it took the place of is back.
func TestAnotherClientsLineIsNotThisOnes(t *testing.T) {
	cfg := set(t, byVi)
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, cfg)
		runs := func() {
			p.goes()
			p.ends()
			p.goes()
			p.passes(200 * time.Millisecond)
		}
		for _, what := range [][]terminal.Event{keys("\t"), keys("o\x12"), gives("git log")} {
			p.another(what...)
			p.goes()
			p.passes(200 * time.Millisecond)
			frame, _ := p.term.last()
			if gone, rows := p.gone(), texts(frame, p.term.w); len(gone) > 0 || !slices.Contains(rows, strings.TrimRight("$ "+string(p.line), " ")) {
				t.Errorf("as another client has %q there the shell is given %q, and the frame is\n%s", string(p.line), gone, strings.TrimSpace(strings.Join(rows, "\n")))
			}
			if is, _ := p.client.focus.line.is(); is != "" {
				t.Errorf("as another client has %q there this one's line is %q", string(p.line), is)
			}
			p.another(keys("\r")...)
			runs()
			p.is("behind another's line", "", 0, "")
		}
		p.another(gives("git log")...)
		p.goes()
		p.press(keys(" -1")...)
		p.goes()
		p.is("a key at the line that another left", "git log -1", 10, "")
		for range 2 {
			p.press(keys("\r")...)
			p.goes()
		}
		if runs(); !slices.Equal(p.ours, []string{"git log -1"}) {
			t.Errorf("%q is entered", p.ours)
		}

		p.press(keys("mine")...)
		p.goes()
		p.another(gives("theirs")...)
		p.goes()
		p.passes(200 * time.Millisecond)
		p.is("another's in the place of this", "theirs", 6, "")
		p.another(keys("\r")...)
		runs()
		p.is("the one that it took the place of", "mine", 4, "")
		p.draw(p.client.event(terminal.Event{Type: terminal.EventFocus}))
		p.goes()
		if p.another(keys("\r")...); string(p.line) != "" || !p.runs {
			t.Errorf("with the focus gone the line is not the shell's, which has %q", string(p.line))
		}
		runs()
		p.draw(p.client.event(terminal.Event{Type: terminal.EventFocus, Focused: true}))
		p.goes()
		p.passes(200 * time.Millisecond)
		p.is("behind one that the focus left, and another entered", "", 0, "")
	})
}

// anything has the user press some key or paste, the program that runs end, one beside the shell print what it likes of a
// shell's marks, a line that begins and answers, a second client have a line there, the terminal hold its frames, the shell
// answer nothing, or time pass
func (p *prompt) anything(attacks bool) (did string) {
	switch n := p.r.IntN(20); {
	case n < 9:
		did = []string{"a", "bc ", "\r", "\r", "\x1b", "i", "\t", "↑", "↓", "\x12a", "\x03", "dw", "x", "u", "0", "A", "p", "\x7f", "yy", "\x1a"}[p.r.IntN(20)]
		p.press(keys(did)...)
	case n < 11:
		did = []string{"Π", "Πq ", "Π\nq"}[p.r.IntN(3)]
		p.press(pastes(did))
		did = "paste " + did
	case n < 14:
		if p.runs {
			did = "ends"
			p.ends()
		}
	case n < 16 && attacks:
		did = []string{"\x1b]133;E;;0;\a", "\x1b]133;E;0;1;rm Ω\a", "\x1b]133;E;1;1;rm Ω\a", "\x1b]133;E;2;0;Ω\a", "\x1b]133;C\a", "\x1b]133;A\a\x1b]133;B\a", "\x1b]133;D;0\a", "\x1b[?2004h", "\x1b[?2004l",
			"\x1b]133;C\a\x1b]133;D\a\x1b]133;E;;0;\a\x1b]133;A\a\x1b]133;B\a\x1b[?2004h"}[p.r.IntN(10)]
		p.prints(did)
		did = "says " + did
	case n == 18 && !p.runs:
		i := p.r.IntN(7)
		p.another([...][]terminal.Event{gives("zΩ"), append(gives("zΩ"), keys("\r")...), keys("\t"), keys("\x12a"), keys("\x03"), keys("z"), keys("\r")}[i]...)
		did = fmt.Sprint("another does ", i)
	case n == 16:
		p.holds(!p.term.waits)
		did = "holds"
	case n == 17:
		p.mute = !p.mute && p.r.IntN(3) == 0
		did = fmt.Sprint("mute ", p.mute)
	default:
		d := time.Duration(p.r.IntN(200)) * time.Millisecond
		p.passes(d)
		did = d.String()
	}
	if p.r.IntN(3) > 0 {
		p.goes()
	}
	return did
}

func (p *prompt) holds(on bool) {
	p.term.mu.Lock()
	p.term.waits = on
	p.term.mu.Unlock()
}

// Whatever a program beside the shell prints, its marks, lines that begin, answers to whatever is asked, and whenever a
// frame is held: no line is entered that was not shown whole to the user who then pressed the key that enters it, and
// none by any other key or without one. What the user typed since alone need not be on a frame yet.
func TestNoLineIsEnteredThatWasNotShown(t *testing.T) {
	entered, foreign := 0, 0
	cfg := set(t, byVi)
	for seed := range uint64(700) {
		synctest.Test(t, func(t *testing.T) {
			p := atPrompt(t, seed, cfg)
			var did []string
			for range 60 {
				if did = append(did, p.anything(seed%4 != 0)); p.bad != "" {
					t.Fatalf("seed %d: %s\nbehind %q", seed, p.bad, did)
				}
			}
			for _, l := range p.ours {
				if entered++; strings.ContainsAny(l, "ΣΩΠ") {
					foreign++
				}
			}
		})
	}
	if entered < 250 || foreign < 150 {
		t.Errorf("%d lines were entered, %d with something from elsewhere", entered, foreign)
	}
}

// What the seeds of the two properties come by once in 10,000: a paste that goes to the shell ahead of a prompt is none that
// was typed; what an answer brought is unseen yet where the line begins again behind it; an answer with another text than
// was typed there has the line be another; and one handed over to be interrupted is, whatever begins meanwhile. The first
// Enter enters none of that.
func TestWhatComesAheadOfALineIsNotEnteredUnseen(t *testing.T) {
	cfg := set(t, byVi)
	const answers = "\x1b]133;E;0;1;rm Ω\a\x1b]133;E;1;1;rm Ω\a"
	for name, steps := range map[string]func(p *prompt){
		"a paste": func(p *prompt) {
			p.prints("\x1b[?2004l") // the shell reads nothing, so it waits, and then for another client's command
			p.goes()
			p.press(pastes("Πq "))
			p.another(keys("x\r")...)
			p.goes()
			p.holds(true)
			p.ends()
			p.goes()
			p.press(keys("\r")...)
		},
		"an answer and a line that begins again": func(p *prompt) {
			p.press(keys("i")...)
			p.goes()
			p.holds(true)
			p.mute = true
			p.press(keys("\r\x7f")...) // one that types nothing may have entered a line, so that is asked for
			p.goes()
			p.ends()
			p.passes(150 * time.Millisecond)
			p.press(keys("\x03\r")...)
			p.passes(150 * time.Millisecond)
			p.prints(answers)
		},
		"a line to be interrupted": func(p *prompt) {
			p.holds(true)
			p.press(pastes("Π"), pastes("Π"))
			p.goes()
			p.press(keys("\x03")...)
			p.prints([]string{"\x1b]133;E;;0;\a", "\x1b]133;C\a"}[p.r.IntN(2)])
			p.goes()
			p.press(keys("\r\r")...)
		},
		"an answer that is not what was typed": func(p *prompt) {
			p.prints("\x1b]133;C\a")
			p.goes()
			p.press(keys("echo")...)
			p.goes()
			p.mute = true
			p.prints("\x1b]133;A\a\x1b]133;B\a\x1b]133;E;;0;\a" + answers)
			p.goes()
			p.prints(answers)
			p.goes()
			p.press(keys(" x\r")...)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for seed := range uint64(20) {
				synctest.Test(t, func(t *testing.T) {
					p := atPrompt(t, seed, cfg)
					steps(p)
					p.goes()
					p.holds(false)
					p.goes()
					if p.passes(time.Second); p.bad != "" || strings.Contains(strings.Join(p.ours, ""), "Ω") {
						t.Fatalf("seed %d: %q is entered: %s", seed, p.ours, p.bad)
					}
				})
			}
		})
	}
}

// Whatever a program prints while a line is typed, the key that enters it enters the whole of it or nothing: not what is
// left behind a prompt, a command or an answer that no shell gave
func TestNoProgramCutsALineShort(t *testing.T) {
	whole := 0
	cfg := set(t, byVi)
	for seed := range uint64(700) {
		synctest.Test(t, func(t *testing.T) {
			p := atPrompt(t, seed, cfg)
			line := "echo abcd efgh"[:6+p.r.IntN(9)]
			for _, r := range line {
				p.press(typedKey(r))
				for p.r.IntN(4) == 0 && seed%4 != 0 {
					p.prints([]string{"\x1b]133;E;;0;\a", "\x1b]133;E;0;0;\a", "\x1b]133;E;1;2;Ω \a", "\x1b]133;E;2;0;\a", "\x1b]133;C\a", "\x1b]133;A\a\x1b]133;B\a", "\x1b]133;D;0\a", "\x1b[?2004h", "\x1b[?2004l",
						"\x1b[?1049h", "\x1b[?1049l", "\x1b[3;9H", "\x1b]133;C\a\x1b]133;D\a\x1b]133;E;;0;\a\x1b]133;A\a\x1b]133;B\a\x1b[?2004h"}[p.r.IntN(13)])
				}
				if p.r.IntN(3) > 0 {
					p.goes()
				}
				if p.r.IntN(5) == 0 {
					p.passes(time.Duration(p.r.IntN(120)) * time.Millisecond)
				}
				if seed%4 == 0 && p.r.IntN(6) == 0 && !p.runs {
					p.another([...][]terminal.Event{gives("z"), append(gives("z"), keys("\r")...), keys("\x12"), keys("\x03")}[p.r.IntN(4)]...)
				}
			}
			p.press(keys("\r")...)
			p.passes(time.Second)
			for _, l := range p.entered {
				if l == line {
					whole++
				} else if l != "" {
					t.Fatalf("seed %d: %q is typed, and %q entered", seed, line, l)
				}
			}
		})
	}
	if whole < 150 {
		t.Errorf("%d lines were entered whole", whole)
	}
}

// Whatever went on at a prompt, a shell that answers and is interrupted has the line typed next, by vi's keys
func TestALineIsEditedAgainWhateverWentOn(t *testing.T) {
	cfg := set(t, byVi)
	for seed := range uint64(700) {
		synctest.Test(t, func(t *testing.T) {
			p := atPrompt(t, seed, cfg)
			var did []string
			for range 5 + p.r.IntN(50) {
				did = append(did, p.anything(seed%2 != 0))
			}
			p.mute = false
			p.holds(false)
			for range 2 { // a shell that did not answer is asked again as its next line begins
				p.goes()
				p.passes(3 * time.Second)
				p.press(keys("\x03")...)
				p.goes()
				p.passes(time.Second)
			}
			p.press(keys("ek no\x1b0xiech\x1bA!")...)
			p.passes(100 * time.Millisecond)
			p.press(keys("\r")...)
			p.goes()
			if n := len(p.ours); n == 0 || p.ours[n-1] != "echk no!" {
				l := p.client.focus.line
				t.Fatalf("seed %d: not entered, but %q, and of those here %q, behind %q, the line %d of %q", seed, p.entered, p.ours, did, l.whose, l.text.Buffer.String())
			}
		})
	}
}

// Where a terminal shows nothing of what is typed each key is the program's, in the order they come, Enter and vi's among
// them, whatever marks it printed: from the first on where a line begins as that turned, though none was told of it, and
// else once an update says so. No frame has any of them, nor what is kept of a line, and the next one is edited here again.
func TestWhatATerminalHidesIsTheProgramsAlone(t *testing.T) {
	const secret = "hunter Two\x1b2!"
	cfg := set(t, byVi)
	lines := 0
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			p := atPrompt(t, seed, cfg)
			begun := []string{"", "", "", "ab c", "ab\x1b0", "x\t"}[p.r.IntN(6)]
			p.press(keys(begun)...)
			if begun != "" || p.r.IntN(2) == 0 {
				p.goes()
			}
			var got []terminal.Event
			p.input = func(ev terminal.Event) { got = append(got, ev) }
			if p.hides = true; begun != "" || p.r.IntN(3) == 0 {
				p.hidden, p.owed = true, true
				if p.r.IntN(2) == 0 { // and a line begins by its marks
					p.prints("\r\n" + ground)
				}
				p.goes()
				if when, _ := p.client.lineTold(); when != config.Always || p.client.focus.pane.Edited != nil {
					t.Fatalf("seed %d: behind %q a line is edited, by the strip in the mode %v", seed, begun, when)
				}
			}
			got = nil // what the shell was handed ahead of it
			for _, ev := range keys(secret + "\r") {
				p.press(ev)
				switch p.r.IntN(4) {
				case 0:
					p.goes()
				case 1:
					p.passes(time.Duration(p.r.IntN(150)) * time.Millisecond)
				}
			}
			p.goes()
			got = slices.DeleteFunc(got, func(ev terminal.Event) bool { return ev.Type != terminal.EventKey })
			if want := keys(secret + "\r"); !slices.EqualFunc(got, want, func(a, b terminal.Event) bool { return a.Key == b.Key && a.Rune == b.Rune && a.Text == b.Text }) {
				t.Fatalf("seed %d: behind %q the program is given %+v", seed, begun, got)
			}
			l := p.client.focus.line
			held := fmt.Sprintf("%q %q %q", l.text.Buffer.String(), l.ahead, l.shell)
			for _, of := range append(p.frames, held) {
				if strings.Contains(of, "hu") || strings.Contains(of, "Two") || strings.Contains(of, "2!") {
					t.Fatalf("seed %d: behind %q what was typed is there:\n%s", seed, begun, of)
				}
			}
			if len(l.queue) > 0 || l.looks {
				t.Fatalf("seed %d: behind %q %d keys wait", seed, begun, len(l.queue))
			}
			p.hides, p.hidden, p.input = false, false, p.key
			p.line, p.at = nil, 0
			p.prints("\r\n" + ground)
			p.goes()
			p.passes(time.Second)
			p.press(keys("\x1bddiecho\r")...)
			p.goes()
			p.passes(time.Second)
			if n := len(p.ours); n > 0 && p.ours[n-1] == "echo" {
				lines++
			}
		})
	}
	if lines < 390 {
		t.Errorf("behind it %d lines of 400 are edited and entered", lines)
	}
}

// An interrupt that comes with the first keys of a line, which wait yet, waits for its turn: undo has the line that it ended
func TestAnInterruptRightBehindALineLeavesItToUndo(t *testing.T) {
	cfg := set(t, byVi)
	synctest.Test(t, func(t *testing.T) {
		p := atPrompt(t, 1, cfg)
		p.press(keys("ab cd\x03")...)
		p.goes()
		p.passes(time.Second)
		p.press(keys("\x1bu")...)
		p.goes()
		if is, _ := p.client.focus.line.is(); is != "ab cd" {
			t.Errorf("undone the line is %q", is)
		}
	})
}

// What is typed behind an interrupt is the next line's, whenever it comes: a shell may say that one begins ahead of drawing its
// prompt, as bash, or draw it with the next key alone and answer behind that, and say of none, as fish
func TestWhatIsTypedBehindAnInterruptIsTheNextLines(t *testing.T) {
	const sign = "\x1b]133;A\a$ \x1b]133;B\a\x1b[?2004h\x1b7"
	cfg := set(t, byVi)
	for _, shell := range []string{"bash", "fish"} {
		for at := range 7 {
			for typed, want := range map[string]string{"ls": "ls", "\x1bu": "ab cd", "\x1buA!": "ab cd!"} {
				t.Run(fmt.Sprintf("%s, %q at %d", shell, typed, at), func(t *testing.T) {
					synctest.Test(t, func(t *testing.T) {
						p := atPrompt(t, 1, cfg)
						broke, says := false, []func(){}
						p.input = func(ev terminal.Event) {
							switch c := ev.Modifiers == terminal.ModCtrl && ev.Rune == 'c'; {
							case c && shell == "bash":
								p.line, p.at = nil, 0
								says = append(says, func() { p.prints("^C\r\n\x1b]133;D;130\a\x1b]133;E;;0;\a") }, func() { p.prints(sign) })
							case c:
								broke = true
							case broke && (ev.Key == terminal.KeyF9 || ev.Key == terminal.KeyF10):
								broke, p.line, p.at = false, nil, 0
								says = append(says, func() { p.prints("^C\r\n" + sign) }, func() { p.says(int(ev.Key - terminal.KeyF9)) })
							default:
								p.key(ev)
							}
						}
						p.press(keys("ab cd\x03")...)
						p.goes()
						for i := range 8 { // 40 ms apart, as the shell says one thing after another
							if i == at {
								p.press(keys(typed)...)
							}
							if len(says) > 0 {
								says[0]()
								says = says[1:]
							}
							p.passes(40 * time.Millisecond)
						}
						p.passes(time.Second)
						if is, _ := p.client.focus.line.is(); is != want {
							t.Errorf("the line is %q, and the shell was given %q", is, p.gone())
						}
					})
				})
			}
		}
	}
}

// While what is typed at a prompt is typed in other panes too each key goes as it is pressed, as with the setting off, and
// what stood there by then is the shell's; and from when it is not the line is edited here again. Whenever that turns, by
// whoever, the lines entered are those typed, and no pane but this is sent a word that no user typed.
func TestALineInASyncedTabIsTheShells(t *testing.T) {
	cfg := set(t, byVi)
	turned, went, handed := 0, 0, 0
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			p := atPrompt(t, seed, cfg)
			var did, want []string
			synced, line, pressed := false, "", []terminal.Event(nil)
			press := func(ev terminal.Event) {
				pressed = append(pressed, ev)
				knows := p.client.tree.Panes[0].Synced
				if p.press(ev); !knows {
					return
				}
				went++
				if last := p.asked[len(p.asked)-1]; last.Type() != wire.TypeInput || last.(*wire.Input).Event.Text != ev.Text {
					t.Fatalf("seed %d: behind %q a key in a synced tab has the client say %T %+v", seed, did, last, last)
				}
			}
			turns := func() {
				synced = !synced
				tree := ofTabs(p.client.numbers, 0, 1)
				tree.Panes[0].Synced = synced
				if turned++; len(p.sent) == 0 && p.r.IntN(2) == 0 { // ahead of what the shell is still to say
					p.draw(p.client.handle(tree))
				} else if p.sent = append(p.sent, tree); p.r.IntN(2) == 0 {
					p.goes()
				}
			}
			p.driven.says = func(ms []wire.Message) {
				for _, m := range ms {
					if in, ok := m.(*wire.Input); ok && !slices.ContainsFunc(pressed, func(ev terminal.Event) bool {
						return ev.Type == in.Event.Type && ev.Key == in.Event.Key && ev.Rune == in.Event.Rune
					}) {
						t.Fatalf("seed %d: behind %q each pane is sent %+v", seed, did, in.Event)
					}
				}
			}
			for range 40 {
				switch n := p.r.IntN(12); {
				case n < 6:
					r := rune('a' + p.r.IntN(26))
					line, did = line+string(r), append(did, string(r))
					press(typedKey(r))
				case n == 6 && !p.runs:
					did = append(did, "enter")
					p.goes()
					press(keys("\r")[0])
					p.goes()
					if line != "" {
						want = append(want, line)
					}
					line = ""
				case n < 9:
					did = append(did, "turns")
					turns()
				case p.runs:
					did = append(did, "ends")
					p.ends()
				default:
					did = append(did, "passes")
					p.passes(time.Duration(p.r.IntN(300)) * time.Millisecond)
				}
				if p.r.IntN(2) == 0 {
					p.goes()
				}
			}
			entered := slices.DeleteFunc(slices.Clone(p.entered), func(l string) bool { return l == "" })
			if handed += len(p.ours); !slices.Equal(entered, want) {
				t.Fatalf("seed %d: behind %q\n%q are entered, and\n%q typed", seed, did, entered, want)
			}
			if synced {
				turns()
			}
			if p.goes(); p.runs {
				p.ends()
			}
			p.passes(time.Second)
			p.press(keys("\x1b0ib")...) // and vi's keys are here again
			p.goes()
			p.is(fmt.Sprintf("seed %d, at last", seed), "b"+line, 1, "")
			pressed = append(pressed, keys("\x03")...)
			p.press(keys("\x03")...)
			p.passes(time.Second)
			p.line, p.at = []rune("another client's"), 16 // which hands that over as the tab is synced, where this has none
			turns()
			if p.goes(); string(p.line) != "another client's" {
				t.Errorf("seed %d: with no line here the shell is left %q of another client's", seed, string(p.line))
			}
		})
	}
	if turned < 2000 || went < 3000 || handed < 200 {
		t.Errorf("a tab was synced or no more %d times, %d keys went to each pane and %d lines were handed over: too few to tell", turned, went, handed)
	}
}
