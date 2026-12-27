package client

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// set is the settings a file of text has
func set(t testing.TB, text string) config.Config {
	t.Helper()
	path := filepath.Join(t.TempDir(), "alterm.toml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// styled is the runs of cells of one style, each its text
func styled(cells []terminal.Cell) (runs []string, styles []terminal.Cell) {
	for i, c := range cells {
		text := string(max(c.Rune, ' '))
		if c.Rune = 0; i > 0 && c == styles[len(styles)-1] {
			runs[len(runs)-1] += text
		} else {
			runs, styles = append(runs, text), append(styles, c)
		}
	}
	return runs, styles
}

// The settings' pieces stand on the strip in their styles over its own: at its left and its
// right, the tabs between them by their texts, each with its program's name or its own and its marks,
// the one shown by its own text, one whose bell rang in the bell's style and one written in in its; the piece that waits for the prefix lights while that leads, and then the
// strip's end says nothing of it. A name with nothing to show takes what its braces hold along.
func TestTheSettingsPiecesStandOnTheStrip(t *testing.T) {
	const cols = 96
	cfg := set(t, `[strip]
style = "on #262626"
align = "center"
left = [{ text = " {group }{host}", style = "bold #ff87ff" }, { text = " {prefix} ", style = "#000000 on #87d787", when = "prefix" }]
tab = { text = " {number}:{name}{ marks} ", style = "#87d7d7" }
shown = { text = "[{number}{:title}{ marks}]", style = "#000000 on #87d787" }
bell = { style = "bold #ff8787" }
unseen = { style = "#0000ff" }
right = [{ text = "right" }]
`)
	term := newFake(cols, 3)
	c := newClient(term, io.Discard, cfg)
	tree := ofTabs(0, 1, 1, 2, 3)
	tree.Tabs[0].Name, tree.Panes[1].Title, tree.Panes[2].Program = strings.Repeat("long ", 6), "vim", "top"
	shows(c, tree)
	c.handle(arrives(update(2, 0, cols, 2, make([]core.Cell, 2*cols), 0)))
	host, _ := os.Hostname()
	host, _, _ = strings.Cut(host, ".")
	ground, green, black := color.RGB{R: 0x26, G: 0x26, B: 0x26}, color.RGB{R: 0x87, G: 0xd7, B: 0x87}, color.RGB{}
	own := terminal.Cell{Bg: ground, Attrs: terminal.AttrFgDefault}
	pink, teal := terminal.Cell{Fg: color.RGB{R: 0xff, G: 0x87, B: 0xff}, Bg: ground, Attrs: terminal.AttrBold}, terminal.Cell{Fg: color.RGB{R: 0x87, G: 0xd7, B: 0xd7}, Bg: ground}
	wrote := terminal.Cell{Fg: color.RGB{B: 0xff}, Bg: ground}
	rung, lit := terminal.Cell{Fg: color.RGB{R: 0xff, G: 0x87, B: 0x87}, Bg: ground, Attrs: terminal.AttrBold}, terminal.Cell{Fg: black, Bg: green}
	strip := func(what string, want ...any) {
		t.Helper()
		c.draw()
		frame, _ := term.last()
		runs, styles := styled(frame[2*cols:])
		var texts []string
		var of []terminal.Cell
		for i := 0; i < len(want); i += 2 {
			texts, of = append(texts, want[i].(string)), append(of, want[i+1].(terminal.Cell))
		}
		for i := range runs { // of the strip's own there are as many blanks as there is room for
			if styles[i] == own {
				runs[i] = strings.TrimSpace(runs[i])
			}
		}
		if !slices.Equal(runs, texts) || !slices.Equal(styles, of) {
			t.Errorf("%s the strip shows %q in %+v, want %q in %+v", what, runs, styles, texts, of)
		}
	}
	name := " main " + host
	first := " 1:" + strings.Repeat("long ", 6)[:24] + " "
	strip("at first", name, pink, "", own, first, teal, "[2:vim]", lit, " 3:top ", teal, "right", own)
	tree.Panes[2].Rang, tree.Panes[0].Wrote, tree.Groups[0].Before, tree.Groups[0].Name = true, true, 1, "dev"
	c.handle(tree)
	c.event(prefix)
	name = " dev " + host
	strip("a bell rung, a tab written in and the prefix pressed", name, pink, " ctrl_b ", lit, "", own, first[:len(first)-1]+" #- ", wrote, "[2:vim]", lit, " 3:top ! ", rung, "right", own)
	c.event(keyOf(terminal.KeyRune, 'z'))
	strip("the prefix dropped", name, pink, "", own, first[:len(first)-1]+" #- ", wrote, "[2:vim]", lit, " 3:top ! ", rung, "right", own)
	tree.Tabs[1] = wire.Tab{ID: 2, Focus: 4, Fill: true, Parts: []wire.Part{{ID: 1, Of: 2}, {ID: 2, Share: wire.Whole / 2}, {ID: 4, Share: wire.Whole / 2}}}
	tree.Panes = append(tree.Panes, wire.Pane{ID: 4, Rang: true, Program: "a b", Title: "of its own"})
	shows(c, tree)
	c.handle(arrives(update(4, 0, cols, 2, make([]core.Cell, 2*cols), 0)))
	strip("a pane filling the tab, its own bell seen", name, pink, "", own, first[:len(first)-1]+" #- ", wrote, "[2:of its own Z]", lit, " 3:top ! ", rung, "right", own)
}
