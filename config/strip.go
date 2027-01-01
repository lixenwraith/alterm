package config

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// Strip is the strip of tabs, and what stands on it beside them
type Strip struct {
	Row          Row
	Top          bool  // it is above a session's screen, else beneath
	Center       bool  // the tabs stand in its middle, else behind what is at its left
	Style        Style // its own; Plain, the terminal's own colors swapped
	Left, Right  []Piece
	Tab          Piece // a tab's
	Shown        Piece // the one shown's: with no text a tab's, and Plain the terminal's own colors, bold
	Bell, Unseen Style // over a tab's, where a bell rang and where it has output unseen
	Ended        Badge // over those of output unseen, where a command ended unseen,
	Failed       Badge // and over that, where one did that failed
	Hidden       Badge // over the shown one's, where its pane with the focus shows nothing of what is typed
	Synced       Badge // over all of those, the shown one's too, where what is typed in one of its panes is typed in each
}

// Badge is what tells a tab from the others: a text among its marks, "" for none, and a style
type Badge struct {
	Mark  string
	Style Style
}

// When is when a piece shows: always, or while the prefix waits for a key, and else as blank cells of
// its width; or by the last command, as it failed, as it runs or as it ended well, or by a line that alterm edits, and
// else in no cell
type When uint8

const (
	Always When = iota
	WhenPrefix
	WhenFailed
	WhenRuns
	WhenPassed
	WhenInsert // from here on by who edits the line of the shell with the focus: alterm, in a mode,
	WhenCommand
	WhenVisual
	WhenReplace
	WhenShell // or, lent it, the shell
)

// whens are those the settings file names
var whens = [...]string{WhenPrefix: "prefix", WhenFailed: "failed", WhenRuns: "runs", WhenPassed: "passed",
	WhenInsert: "insert", WhenCommand: "command", WhenVisual: "visual", WhenReplace: "replace", WhenShell: "shell"}

// OfLast and OfLine report whether w is by the last command, and by a line that alterm edits
func (w When) OfLast() bool   { return w >= WhenFailed && w <= WhenPassed }
func (w When) OfLine() bool   { return w >= WhenInsert }
func (w When) String() string { return whens[w] }

// Row is when the strip has a row of its own: always, or while there are two tabs or more, or the one is synced
type Row uint8

const (
	RowAlways Row = iota
	RowTabs
)

// The strip's row, where that is and where its tabs stand, as the settings file names them
var (
	stripRows = [...]string{RowAlways: "always", RowTabs: "tabs"}
	stripAts  = [...]string{"foot", "top"}
	aligns    = [...]string{"left", "center"}
)

// Piece is a part of the strip in a style: a text, the first line a program prints, or a clock, of the
// time it is or of when the last command began
type Piece struct {
	Text    Text
	TextBy  *Func         // what gives it,
	StyleBy *Func         // and its style
	Run     []string      // the command, nil for none, and its arguments
	Every   time.Duration // from one time it is run at to the next
	Time    Clock
	Began   Clock
	Style   Style
	When    When
}

// everyMost bounds the seconds from one run of a command to the next, a day of them
const everyMost = 24 * 60 * 60

// Style is how a text is drawn, as a cell of no rune: a color it does not name is the
// terminal's own
type Style = terminal.Cell

// Plain is the style that names nothing
var Plain = Style{Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}

// parseStyle reads a style as the settings spell it, "bold #rrggbb on #rrggbb" or any part of
// that, and reports whether s is one
func parseStyle(s string) (Style, bool) {
	style, words, ground := Plain, strings.Fields(s), false
	for i, word := range words {
		c, colored := parseColor(word)
		switch {
		case word == "bold" && i == 0:
			style.Attrs |= terminal.AttrBold
		case word == "on" && i == len(words)-2:
			ground = true
		case colored && ground:
			style.Bg, style.Attrs = c, style.Attrs&^terminal.AttrBgDefault
		case colored && style.Attrs&terminal.AttrFgDefault != 0:
			style.Fg, style.Attrs = c, style.Attrs&^terminal.AttrFgDefault
		default:
			return Plain, false
		}
	}
	return style, true
}

// parseColor reads a color as "#rrggbb", and reports whether s is one
func parseColor(s string) (color.RGB, bool) {
	c, err := color.ParseHex(s)
	return c, err == nil && len(s) == len("#rrggbb")
}

// Text is a text with names in it, a part each
type Text []Part

// Part is a run of a text, Before, or a name in it with what its braces hold beside that,
// which shows only as the name has something to show
type Part struct {
	Name          Name
	Before, After string
}

// Name is a name in a text: down to NameKeys a side's, and from NameNumber on a tab's
type Name uint8

const (
	NameNone    Name = iota
	NameHost         // the machine's name, up to its first dot
	NamePrefix       // the key that leads a command
	NameGroup        // the tabs' group, by its name
	NameStatus       // the last command's status
	NameTook         // and how long it took
	NameMode         // the mode of the line that alterm edits, as a when names it
	NameKeys         // and what was pressed there of a command
	NameNumber       // the tab's number
	NameTitle        // the title its program set
	NameProgram      // its program's name
	NameMarks        // what happened there since it was shown
	Names            // how many there are
)

// names are the names as a text has them in its braces
var names = [Names]string{NameHost: "host", NamePrefix: "prefix", NameGroup: "group", NameStatus: "status", NameTook: "took", NameMode: "mode", NameKeys: "keys",
	NameNumber: "number", NameTitle: "title", NameProgram: "name", NameMarks: "marks"}

// Values are what each name of a text stands for, "" for nothing
type Values [Names]string

// Has reports whether t has a name among those from first to last
func (t Text) Has(first, last Name) bool {
	return slices.ContainsFunc(t, func(p Part) bool { return p.Name >= first && p.Name <= last })
}

// Fill is t with v's values in its names' places
func (t Text) Fill(v *Values) string {
	var b strings.Builder
	for _, p := range t {
		if p.Name == NameNone || v[p.Name] != "" {
			b.WriteString(p.Before)
			b.WriteString(v[p.Name])
			b.WriteString(p.After)
		}
	}
	return b.String()
}

// parseText reads a text that may hold the names from first to last, each in braces with the
// blanks and signs that share its fate. A brace that is text is typed twice.
func parseText(s string, first, last Name) (Text, error) {
	if strings.ContainsFunc(s, unicode.IsControl) {
		return nil, errors.New("it holds a control character")
	}
	var t Text
	run := ""
	flush := func() {
		if run != "" {
			t, run = append(t, Part{Before: run}), ""
		}
	}
	for s != "" {
		i := strings.IndexAny(s, "{}")
		if i < 0 {
			i = len(s)
		}
		if run, s = run+s[:i], s[i:]; s == "" {
			break
		}
		if strings.HasPrefix(s[1:], s[:1]) {
			run, s = run+s[:1], s[2:]
			continue
		}
		braced, rest, closed := strings.Cut(s[1:], "}")
		if s[0] == '}' || !closed || strings.Contains(braced, "{") {
			return nil, errors.New("a brace stands alone in it, where one that is text is typed twice")
		}
		name := strings.TrimFunc(braced, func(r rune) bool { return r != '_' && !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		n := slices.Index(names[first:last+1], name)
		if n < 0 {
			return nil, fmt.Errorf("\"{%s}\" is not %s", braced, spoken(names[first:last+1]))
		}
		flush()
		before, after, _ := strings.Cut(braced, name)
		t, s = append(t, Part{first + Name(n), before, after}), rest
	}
	flush()
	return t, nil
}

// spoken is names as a sentence has them
func spoken(names []string) string {
	if len(names) == 1 {
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// strip is the strip's table as the settings file spells it
type strip = stripped[[]piece]

type stripped[pieces any] struct {
	Row    string `toml:"row"`
	At     string `toml:"at"`
	Align  string `toml:"align"`
	Style  string `toml:"style"`
	Left   pieces `toml:"left"`
	Tab    texted `toml:"tab"`
	Shown  texted `toml:"shown"`
	Bell   styled `toml:"bell"`
	Unseen styled `toml:"unseen"`
	Ended  marked `toml:"ended"`
	Failed marked `toml:"failed"`
	Synced marked `toml:"synced"`
	Hidden marked `toml:"hidden"`
	Right  pieces `toml:"right"`
}

// piece is a side's piece as the settings file spells it, texted a tab's, and styled what one
// has over its own, or marked with a mark beside
type (
	piece struct {
		Text  *string  `toml:"text"`
		Run   []string `toml:"run,omitempty"`
		Every *int     `toml:"every"`
		Time  *string  `toml:"time"`
		Began *string  `toml:"began"`
		UTC   *bool    `toml:"utc"`
		Style string   `toml:"style"`
		When  string   `toml:"when"`
	}
	texted struct {
		Text  string `toml:"text"`
		Style string `toml:"style"`
		When  string `toml:"when"`
	}
	styled struct {
		Style string `toml:"style"`
	}
	marked struct {
		Mark  string `toml:"mark"`
		Style string `toml:"style"`
	}
)

// styleOf is the style p spells, refused by its key where it is none
func styleOf(refuse func(key, format string, v ...any), key string, p styled) Style {
	s, ok := parseStyle(p.Style)
	if !ok {
		refuse(key+".style", "%q is no style as \"bold #rrggbb on #rrggbb\" is, or a part of that", p.Style)
	}
	return s
}

// readStrip is the Strip t spells, each value it cannot be refused by its key
func readStrip(t *strip, refuse func(key, format string, v ...any), pick func(key, value string, names []string) int, within func(key string, v, least, most int)) Strip {
	style := func(key, spelled string) Style { return styleOf(refuse, key, styled{spelled}) }
	text := func(key, spelled string, first, last Name) Text {
		t, err := parseText(spelled, first, last)
		if err != nil {
			refuse(key+".text", "%v", err)
		}
		return t
	}
	shows := func(key, when string, last When) When {
		if when == "" {
			return Always
		}
		i := slices.Index(whens[:last+1], when)
		if i < 0 {
			refuse(key+".when", "%q is not %s", when, spoken(whens[WhenPrefix:last+1]))
		}
		return When(max(i, 0))
	}
	badge := func(key string, m marked) Badge {
		if strings.ContainsFunc(m.Mark, unicode.IsControl) {
			refuse(key+".mark", "it holds a control character")
		}
		return Badge{m.Mark, style(key, m.Style)}
	}
	side := func(key string, pieces []piece) (side []Piece) {
		for i, p := range pieces {
			key := fmt.Sprintf("%s[%d]", key, i)
			read, kinds := Piece{Style: style(key, p.Style), When: shows(key, p.When, WhenShell)}, 0
			if p.Text != nil {
				read.Text = text(key, *p.Text, NameHost, NameKeys)
				kinds++
			}
			if p.Run != nil {
				if read.Run = p.Run; len(p.Run) == 0 || p.Run[0] == "" {
					refuse(key+".run", "no program is named")
				}
				kinds++
			}
			for _, clock := range [...]struct {
				name   string
				format *string
				read   *Clock
			}{{".time", p.Time, &read.Time}, {".began", p.Began, &read.Began}} {
				if clock.format != nil {
					if err := parseClock(*clock.format); err != nil {
						refuse(key+clock.name, "%v", err)
					}
					*clock.read = Clock{*clock.format, p.UTC != nil && *p.UTC}
					kinds++
				}
			}
			if p.UTC != nil && p.Time == nil && p.Began == nil {
				refuse(key+".utc", "it is a clock's, which time or began writes")
			}
			switch {
			case kinds != 1:
				refuse(key, "it has %d of text, run, time and began, not one", kinds)
			case p.Run == nil && p.Every != nil:
				refuse(key+".every", "it is a command's, which run names")
			case p.Run != nil && p.Every == nil:
				refuse(key+".every", "a command has the seconds from one run to the next, from 1 to %d", everyMost)
			case p.Every != nil:
				within(key+".every", *p.Every, 1, everyMost)
				read.Every = time.Duration(*p.Every) * time.Second
			}
			side = append(side, read)
		}
		return side
	}
	tab := func(key string, p texted) Piece {
		return Piece{Text: text(key, p.Text, NameNumber, NameMarks), Style: style(key, p.Style), When: shows(key, p.When, WhenPrefix)}
	}
	return Strip{Row: Row(pick("strip.row", t.Row, stripRows[:])), Top: pick("strip.at", t.At, stripAts[:]) == 1, Center: pick("strip.align", t.Align, aligns[:]) == 1, Style: style("strip", t.Style),
		Left: side("strip.left", t.Left), Right: side("strip.right", t.Right), Tab: tab("strip.tab", t.Tab), Shown: tab("strip.shown", t.Shown),
		Bell: style("strip.bell", t.Bell.Style), Unseen: style("strip.unseen", t.Unseen.Style), Ended: badge("strip.ended", t.Ended), Failed: badge("strip.failed", t.Failed), Synced: badge("strip.synced", t.Synced), Hidden: badge("strip.hidden", t.Hidden)}
}
