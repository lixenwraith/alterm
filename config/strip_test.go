package config

import (
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// spelledStrip is s as the settings file spells it
func spelledStrip(s *Strip) strip {
	side := func(pieces []Piece) (all []piece) {
		for _, p := range pieces {
			spelled := piece{Style: spelledStyle(p.Style), When: whens[p.When]}
			switch {
			case p.Run != nil:
				spelled.Run, spelled.Every = p.Run, new(int(p.Every/time.Second))
			case p.Time != Clock{}:
				spelled.Time, spelled.UTC = new(p.Time.Format), new(p.Time.UTC)
			case p.Began != Clock{}:
				spelled.Began, spelled.UTC = new(p.Began.Format), new(p.Began.UTC)
			default:
				spelled.Text = new(spelledText(p.Text))
			}
			all = append(all, spelled)
		}
		return all
	}
	tab := func(p Piece) texted { return texted{spelledText(p.Text), spelledStyle(p.Style), whens[p.When]} }
	t := strip{Row: stripRows[s.Row], At: stripAts[0], Align: aligns[0], Style: spelledStyle(s.Style), Left: side(s.Left), Right: side(s.Right),
		Tab: tab(s.Tab), Shown: tab(s.Shown), Bell: styled{spelledStyle(s.Bell)}, Unseen: styled{spelledStyle(s.Unseen)},
		Ended: marked{s.Ended.Mark, spelledStyle(s.Ended.Style)}, Failed: marked{s.Failed.Mark, spelledStyle(s.Failed.Style)}, Synced: marked{s.Synced.Mark, spelledStyle(s.Synced.Style)}, Hidden: marked{s.Hidden.Mark, spelledStyle(s.Hidden.Style)}}
	if s.Center {
		t.Align = aligns[1]
	}
	if s.Top {
		t.At = stripAts[1]
	}
	return t
}

func spelledText(t Text) string {
	var b strings.Builder
	for _, p := range t {
		if p.Name == NameNone {
			b.WriteString(strings.NewReplacer("{", "{{", "}", "}}").Replace(p.Before))
		} else {
			b.WriteString("{" + p.Before + names[p.Name] + p.After + "}")
		}
	}
	return b.String()
}

func spelledStyle(s Style) string {
	var words []string
	if s.Attrs&terminal.AttrBold != 0 {
		words = append(words, "bold")
	}
	if s.Attrs&terminal.AttrFgDefault == 0 {
		words = append(words, s.Fg.Hex())
	}
	if s.Attrs&terminal.AttrBgDefault == 0 {
		words = append(words, "on", s.Bg.Hex())
	}
	return strings.Join(words, " ")
}

// sound reports whether each text of s has the names of its place alone, and no control, and
// each command a program and a time within its bounds
func sound(s *Strip) bool {
	text := func(p Piece, first, last Name) bool {
		for _, part := range p.Text {
			if part.Name != NameNone && (part.Name < first || part.Name > last) || strings.ContainsFunc(part.Before+part.After, unicode.IsControl) {
				return false
			}
		}
		return true
	}
	for _, p := range append(append([]Piece{}, s.Left...), s.Right...) {
		if !text(p, NameHost, NameKeys) || parseClock(p.Time.Format) != nil || parseClock(p.Began.Format) != nil || p.Run != nil && (len(p.Run) == 0 || p.Run[0] == "" || p.Every < time.Second || p.Every > 24*time.Hour) {
			return false
		}
	}
	return !strings.ContainsFunc(s.Ended.Mark+s.Failed.Mark+s.Synced.Mark+s.Hidden.Mark, unicode.IsControl) && s.Tab.When <= WhenPrefix && s.Shown.When <= WhenPrefix &&
		text(s.Tab, NameNumber, NameMarks) && text(s.Shown, NameNumber, NameMarks)
}

// What the strip and its pieces cannot have is refused by its key, in a side by the piece's
// number too, and so is the strip as it was spelled before, saying where that went
func TestAPieceIsRefusedByItsKey(t *testing.T) {
	for text, want := range map[string]string{
		`strip = "tabs"`:                                                `unknown key "strip": alterm settings writes it as strip.row`,
		`strip = true`:                                                  `unknown key "strip": alterm settings writes it as strip.row`,
		"[strip]\nrow = \"never\"":                                      `strip.row: "never" is not always or tabs`,
		"[strip]\nat = \"bottom\"":                                      `strip.at: "bottom" is not foot or top`,
		"[strip]\nalign = \"right\"":                                    `strip.align: "right" is not left or center`,
		"[strip]\nleft = \"{host}\"":                                    "strip.left: ",
		"[strip]\nleft = [\"{host}\"]":                                  "strip.left[0]: ",
		"[strip]\nright = [{ text = 3 }]":                               "strip.right[0].text: ",
		"[strip]\nright = [{ text = \"a\" }, { style = \"bold\" }]":     "strip.right[1]: it has 0 of text, run, time and began, not one",
		"[strip]\nright = [{ text = \"a\", run = [\"b\"], every = 1 }]": "strip.right[0]: it has 2 of text, run, time and began, not one",
		"[strip]\nright = [{ run = \"date\", every = 1 }]":              "strip.right[0].run: ",
		"[strip]\nright = [{ run = [], every = 1 }]":                    "strip.right[0].run: no program is named",
		"[strip]\nright = [{ run = [\"\", \"a\"], every = 1 }]":         "strip.right[0].run: no program is named",
		"[strip]\nright = [{ run = [\"date\"] }]":                       "strip.right[0].every: a command has the seconds",
		"[strip]\nleft = [{ text = \"a\", every = 1 }]":                 "strip.left[0].every: it is a command's",
		"[strip]\nright = [{ run = [\"date\"], every = 0 }]":            "strip.right[0].every: 0 is not from 1 to 86400",
		"[strip]\nright = [{ run = [\"date\"], every = 86401 }]":        "strip.right[0].every: 86401 is not from 1 to 86400",
		"[strip]\nright = [{ run = [\"date\"], every = 0.5 }]":          "strip.right[0].every: ",
		"[strip]\nright = [{ time = \"%T\", text = \"a\" }]":            "strip.right[0]: it has 2 of text, run, time and began, not one",
		"[strip]\nright = [{ time = 3 }]":                               "strip.right[0].time: ",
		"[strip]\nright = [{ time = \"%H:%Q\" }]":                       `strip.right[0].time: "%Q" is no letter of a clock's`,
		"[strip]\nright = [{ time = \"%é\" }]":                          `strip.right[0].time: "%é" is no letter of a clock's`,
		"[strip]\nright = [{ time = \"%-d\" }]":                         `strip.right[0].time: "%-" is no letter of a clock's`,
		"[strip]\nright = [{ time = \"%%%\" }]":                         "strip.right[0].time: a % stands at its end",
		"[strip]\nright = [{ time = \"%H\\n%M\" }]":                     "strip.right[0].time: it holds a control character",
		"[strip]\nright = [{ time = \"%T\", utc = 1 }]":                 "strip.right[0].utc: ",
		"[strip]\nright = [{ text = \"a\", utc = false }]":              "strip.right[0].utc: it is a clock's",
		"[strip]\ntab = { time = \"%T\" }":                              `"strip.tab.time"`,
		"[strip]\ntab = { run = [\"date\"], every = 1 }":                `line 2: unknown key "strip.tab.run"`,
		"[strip]\nleft = [{ text = \"a\" }, { text = \"{hsot}\" }]":     `strip.left[1].text: "{hsot}" is not host, prefix, group, status, took, mode or keys`,
		"[strip]\nleft = [{ text = \"{title}\" }]":                      `strip.left[0].text: "{title}" is not host, prefix, group, status, took, mode or keys`,
		"[strip]\ntab = { text = \"{number}{host}\" }":                  `strip.tab.text: "{host}" is not number, title, name or marks`,
		"[strip]\nshown = { text = \"{}\" }":                            `strip.shown.text: "{}" is not number`,
		"[strip]\nshown = { text = \"{number title}\" }":                `strip.shown.text: "{number title}" is not number`,
		"[strip]\nshown = { text = \"{1number}\" }":                     `strip.shown.text: "{1number}" is not number`,
		"[strip]\ntab = { text = \"{number\" }":                         "strip.tab.text: a brace stands alone",
		"[strip]\ntab = { text = \"number}\" }":                         "strip.tab.text: a brace stands alone",
		"[strip]\ntab = { text = \"{({number}\" }":                      "strip.tab.text: a brace stands alone",
		"[strip]\ntab = { text = \"\\u001b[1m{number}\" }":              "strip.tab.text: it holds a control character",
		"[strip]\ntab = { text = \"{\\t number}\" }":                    "strip.tab.text: it holds a control character",
		"[strip]\nright = [{ text = \"a\", when = \"scrolled\" }]":      `strip.right[0].when: "scrolled" is not prefix, failed, runs, passed, insert, command, visual, replace or shell`,
		"[strip]\ntab = { text = \"a\", when = \"failed\" }":            `strip.tab.when: "failed" is not prefix`,
		"[strip]\ntab = { text = \"{status}\" }":                        `strip.tab.text: "{status}" is not number`,
		"[strip]\nright = [{ began = \"%T\", time = \"%T\" }]":          "strip.right[0]: it has 2 of text",
		"[strip]\nright = [{ began = \"%Q\" }]":                         `strip.right[0].began: "%Q" is no letter of a clock's`,
		"[strip]\nended = { mark = \"\\u001b\" }":                       "strip.ended.mark: it holds a control character",
		"[strip]\nfailed = { mark = \"x\", style = \"red\" }":           "strip.failed.style: ",
		"[strip]\nstyle = \"red\"":                                      `strip.style: "red" is no style as "bold #rrggbb on #rrggbb" is`,
		"[strip]\nleft = [{ text = \"\", style = \"#fff\" }]":           `strip.left[0].style: "#fff" is no style`,
		"[strip]\ntab = { style = \"#ffffff bold\" }":                   "strip.tab.style: ",
		"[strip]\nshown = { style = \"#ffffff #000000\" }":              "strip.shown.style: ",
		"[strip]\nbell = { style = \"#ffffff on\" }":                    "strip.bell.style: ",
		"[strip]\nunseen = { style = \"on #ffffff on #000000\" }":       "strip.unseen.style: ",
	} {
		if _, err := Load(settings(t, text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want it refused at %q", text, err, want)
		}
	}
}

// A style is any part of "bold #rrggbb on #rrggbb" by itself, and names no more than that part
func TestAStyleIsAnyPartOfItsWords(t *testing.T) {
	const fg, bg, bold = terminal.AttrFgDefault, terminal.AttrBgDefault, terminal.AttrBold
	ink, paper := color.RGB{R: 1, G: 2, B: 0xab}, color.RGB{R: 4, G: 5, B: 6}
	for spelled, want := range map[string]Style{
		"": Plain, "bold": {Attrs: bold | fg | bg}, "#0102aB": {Fg: ink, Attrs: bg}, "on #040506": {Bg: paper, Attrs: fg},
		"bold #0102ab": {Fg: ink, Attrs: bold | bg}, "bold on #040506": {Bg: paper, Attrs: bold | fg}, "#0102ab on #040506": {Fg: ink, Bg: paper},
		"bold #0102ab on #040506": {Fg: ink, Bg: paper, Attrs: bold}, " bold  on   #040506 ": {Bg: paper, Attrs: bold | fg},
	} {
		if got, ok := parseStyle(spelled); !ok || got != want {
			t.Errorf("%q is read as %+v, %v; want %+v", spelled, got, ok, want)
		}
	}
}

// A text holds what its names stand for, and beside one what its braces hold with it where that
// is anything; a brace typed twice is a brace
func TestWhatStandsBesideANameSharesItsFate(t *testing.T) {
	values := Values{NameNumber: "7", NameProgram: "vim", NameMarks: "!"}
	for text, want := range map[string]string{
		" {number}:{name}{ marks} ":      " 7:vim ! ",
		" {number}{ title}{marks} ":      " 7! ",
		"[{number}{: title}{ (name) }]":  "[7 (vim) ]",
		"{{{number}}}{{title}}{ title }": "{7}{title}",
		"{—name→}{…title}":               "—vim→",
		"":                               "",
	} {
		read, err := parseText(text, NameNumber, NameMarks)
		if got := read.Fill(&values); err != nil || got != want {
			t.Errorf("%q reads %q, %v; want %q", text, got, err, want)
		}
	}
}
