package client

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/config/configtest"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/lua"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// acted is a client of settings with a script, in a window, at a hub
type acted struct {
	*client
	h    *hub
	term *fake
}

// withScript is the settings of a file and the script beside it
func withScript(t testing.TB, text, src string) (config.Config, error) {
	t.Helper()
	if _, err := lua.Find(); err != nil {
		t.Skip(err)
	}
	path := filepath.Join(t.TempDir(), "alterm.toml")
	for name, text := range map[string]string{path: configtest.Over(text), strings.TrimSuffix(path, ".toml") + ".lua": src} {
		if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Scripted()
}

func acting(t testing.TB, text, src string) *acted {
	t.Helper()
	cfg, err := withScript(t, text, src)
	if err != nil {
		t.Fatal(err)
	}
	d := newDesk(60, 9)
	p := &acted{client: newClient(d, io.Discard, cfg), h: newHub(), term: d.fake}
	t.Cleanup(p.script.end)
	first := p.h.first
	p.h.first = func(id uint32, at size) *wire.Update {
		u := first(id, at)
		row := u.Row
		u.Row = func(y int) []core.Cell { // which names no color, as most of a program's
			cells := slices.Clone(row(y))
			for i := range cells {
				cells[i].Attrs |= terminal.AttrFgDefault | terminal.AttrBgDefault
			}
			return cells
		}
		return u
	}
	p.h.open(p.h.number(), wire.Place{})
	p.h.serves(p.client, Ask{})
	p.settles()
	return p
}

// turn is what the client's loop does behind each thing that comes, and what the server says to it
func (p *acted) turn() {
	p.tend()
	p.consult()
	p.draw()
	p.h.answers(p.client)
}

// settles has the client take what its functions give until none is called and nothing waits, but for one whose time
// is to come
func (p *acted) settles() {
	for till := time.Now().Add(5 * time.Second); time.Now().Before(till); {
		p.turn()
		select {
		case took := <-p.script.gives:
			took()
			continue
		case <-time.After(callEvery + 4*time.Millisecond):
		}
		p.consult()
		out := !p.script.keyed.IsZero() || p.owed || len(p.queue) > 0
		for a := range p.functions() {
			out = out || a.out
		}
		if !out {
			return
		}
	}
	panic("it never settles")
}

// told has the server tell its tree anew
func (p *acted) told() {
	p.handle(arrives(p.h.tells(0)))
	p.settles()
}

// strip is the text of the strip's row
func (p *acted) foot() string {
	frame, _ := p.term.last()
	var b strings.Builder
	for _, c := range frame[len(frame)-p.view.W:] {
		b.WriteRune(max(c.Rune, ' '))
	}
	return strings.TrimSpace(b.String())
}

// The cursor's color goes by its function as it stands, with no frame of its own: by the time that asks for, from the
// start again as it moves, and no more once that asks for none or the window has not the focus
func TestTheCursorsColorGoesByAFunction(t *testing.T) {
	p := acting(t, "cursor.color = \"#010203\"\n", `cursor.color = function(p)
	if p.still >= 200 then return "#0000ff" end
	return p.still < 100 and "#ff0000" or "#00ff00", 20
end`)
	watch := func(d time.Duration) (seen []string) {
		for till := time.Now().Add(d); time.Now().Before(till); {
			if is := p.term.cursor; is.Colored && (len(seen) == 0 || seen[len(seen)-1] != is.Color.Hex()) {
				seen = append(seen, is.Color.Hex())
			}
			p.turn()
			select {
			case took := <-p.script.gives:
				took()
			case <-p.script.due.C:
			case <-time.After(5 * time.Millisecond):
			}
		}
		return seen
	}
	watch(400 * time.Millisecond)
	flushed := p.term.flushes
	if seen := watch(100 * time.Millisecond); !slices.Equal(seen, []string{"#0000ff"}) || !p.script.inks[p.cfg.Cursor.ColorBy].due.IsZero() {
		t.Errorf("at rest it goes on through %v", seen)
	}
	u := p.h.first(p.focus.id, p.h.attached[p.focus.id])
	u.Seq, u.State.CursorX = 9, 5
	p.handle(arrives(u))
	p.draw()
	if seen := watch(400 * time.Millisecond); !slices.Equal(seen, []string{"#0000ff", "#ff0000", "#00ff00", "#0000ff"}) {
		t.Errorf("as it moved it goes through %v", seen)
	}
	if n := p.term.flushes - flushed; n > 1 {
		t.Errorf("%d frames were flushed for it", n)
	}
	p.event(terminal.Event{Type: terminal.EventFocus})
	was := p.script.inks[p.cfg.Cursor.ColorBy].when
	u.Seq, u.State.CursorX = 10, 7
	p.handle(arrives(u))
	if watch(150 * time.Millisecond); p.script.inks[p.cfg.Cursor.ColorBy].when != was {
		t.Error("it is called in a window without the focus")
	}
}

// The defaults' ground is a dark theme's: a window whose own colors are a light one's has none, nor a terminal that tells
// of such, once it does
func TestADefaultGroundIsNoLightThemes(t *testing.T) {
	light, dark := [2]color.RGB{{}, {R: 255, G: 255, B: 255}}, [2]color.RGB{{R: 200, G: 200, B: 200}, {}}
	for name, c := range map[string]struct {
		told, set [2]color.RGB
		window    bool
		want      bool
	}{"a dark window": {set: dark, window: true, want: true}, "a light window": {set: light, window: true}, "a dark terminal": {told: dark, set: light, want: true}, "a light terminal": {told: light, set: dark}} {
		cfg := config.Default()
		cfg.Colors.Foreground, cfg.Colors.Background = c.set[0], c.set[1]
		d := newDesk(30, 4)
		var on terminal.Terminal = d.fake
		if c.window {
			on = d
		}
		o := newClient(on, io.Discard, cfg)
		joins(o, 1)
		if o.ground(); (o.focus.pane.Ground != nil) != (!c.window || c.want) {
			t.Errorf("%s: as it starts there is a ground: %v", name, o.focus.pane.Ground != nil)
		}
		if !c.window {
			d.own = map[terminal.TermColor]color.RGB{terminal.ColorForeground: c.told[0], terminal.ColorBackground: c.told[1]}
			o.event(terminal.Event{Type: terminal.EventColors})
		}
		if (o.focus.pane.Ground != nil) != c.want || o.fails != c.want {
			t.Errorf("%s: there is a ground: %v, and one for a prompt that failed: %v; want %v", name, o.focus.pane.Ground != nil, o.fails, c.want)
		}
	}
}

// A pane with the focus has its ground and each of the others theirs, by a value or by a function of its own facts,
// which stands as the focus moves with no frame between that has another; and one whose function gives none, or goes
// wrong, has the file's
func TestEachPaneHasItsGround(t *testing.T) {
	for _, window := range []string{"", `panes.ground = function(p) return ({ db1 = "#200000", web1 = "#002000" })[p.host] end
panes.ground_unfocused = function(p) if p.host == "bad" then error("no") end return ({ db1 = "#400000" })[p.host] end`} {
		p := acting(t, "panes.ground = \"#000020\"\npanes.ground_unfocused = \"#000040\"\n[keys.pane]\nsplit_right = \"prefix |\"\nfocus_left = \"prefix h\"\nfocus_right = \"prefix l\"\n", window)
		p.event(prefix)
		p.event(keyOf(terminal.KeyRune, '|'))
		p.settles()
		left, right := p.panes[0].id, p.panes[1].id
		host := map[uint32]string{left: "db1", right: "web1"}
		for _, id := range []uint32{left, right} {
			p.h.marks[id] = func(of *wire.Pane) { of.Host = host[id] }
		}
		p.told()
		of := func(id uint32) string {
			at := p.find(id).pane.Place
			frame, _ := p.term.last()
			_, bg := terminal.CellColors(frame[(at.Y+1)*p.view.W+at.X+1])
			return bg.Hex()
		}
		want := [][2]string{{"#000040", "#000020"}, {"#000020", "#000040"}}
		if window != "" {
			want = [][2]string{{"#400000", "#002000"}, {"#200000", "#000040"}}
		}
		if got := [2]string{of(left), of(right)}; got != want[0] {
			t.Errorf("%q: the grounds are %v, not %v", window, got, want[0])
		}
		p.event(prefix)
		p.event(keyOf(terminal.KeyRune, 'h'))
		p.turn()
		if got := [2]string{of(left), of(right)}; got != want[1] {
			t.Errorf("%q: with the focus moved the grounds are %v, not %v", window, got, want[1])
		}
		if window == "" {
			continue
		}
		host[right] = "bad"
		if p.told(); of(right) != "#000040" || !strings.Contains(p.message, "alterm.lua, line 2: panes.ground_unfocused: no") {
			t.Errorf("gone wrong it is %s, and the strip says %q", of(right), p.message)
		}
	}
}

// A piece of the strip shows the text and the style that its functions give, whatever a program put in what they were
// told: no more than text is ever a cell's. They are called as the facts are others, and not again for the same.
func TestAPieceGoesByAFunction(t *testing.T) {
	p := acting(t, "", `local n = 0
strip.right = { { text = function(p) n = n + 1 return n .. " " .. p.title .. " " .. p.program end,
	style = function(p) return p.program == "vim" and "bold #ff0000" or "" end }, { text = "{host}" and "end" } }`)
	id := p.focus.id
	title := "a{host}\x1b[31m\u200b{"
	p.h.marks[id] = func(of *wire.Pane) { of.Program = "vim" }
	p.handle(&wire.Title{Session: id, Text: title})
	p.told()
	if s := p.foot(); !strings.Contains(s, " 2 a{host}[31") || !strings.HasSuffix(s, "{ vimend") {
		t.Errorf("the strip is %q", s)
	}
	frame, _ := p.term.last()
	red := 0
	for _, c := range frame[len(frame)-p.view.W:] {
		if fg, _ := terminal.CellColors(c); fg == (color.RGB{R: 255}) && c.Attrs&terminal.AttrBold != 0 {
			red++
		}
	}
	if red < 15 {
		t.Errorf("%d cells are in its style", red)
	}
	for range 5 {
		p.told()
	}
	if s := p.foot(); !strings.Contains(s, " 2 a{") {
		t.Errorf("told the same again it was called: %q", s)
	}
}

// However many functions there are each is called: more than may wait at once once those did
func TestEveryFunctionIsCalled(t *testing.T) {
	const n = 150
	p := acting(t, "", "strip.left = {}\nlocal all = {}\nfor i = 1, "+strconv.Itoa(n)+" do all[i] = { text = function() return \"x\" end } end\nstrip.left = all")
	given := func() (n int) {
		for i := range p.strip.sides[0] {
			if of := p.strip.sides[0][i].Text; len(of) > 0 && of[0].Before != "" {
				n++
			}
		}
		return n
	}
	for end := time.Now().Add(5 * time.Second); given() < n && time.Now().Before(end); {
		time.Sleep(callEvery)
		p.settles()
	}
	if is := given(); is != n {
		t.Errorf("%d of %d pieces have their text", is, n)
	}
}

// A key bound to a function runs the commands that calls for, each behind what the one before asked for, and what is
// typed next goes where they leave the focus
func TestAKeyRunsAFunctionsCommands(t *testing.T) {
	p := acting(t, "", `programs.work = { run = function(p)
	alterm.run("pane.split_right")
	if p.cols > 50 then alterm.run("pane.split_down") end
	alterm.run("program.shot")
	alterm.run("tab.name")
end }
programs.shot = { run = { "true" }, place = "background" }
keys.program.work = "prefix W"`)
	p.event(prefix)
	p.event(typedKey('W'))
	p.event(typedKey('x')) // the tab's name
	p.settles()
	if len(p.panes) != 3 || len(p.h.begun) != 2 || p.typing == nil || p.typing.text != "x" || len(p.h.typed) > 0 {
		t.Errorf("there are %d panes, %d begun, %+v is typed on the strip and %v in a pane", len(p.panes), len(p.h.begun), p.typing, p.h.typed)
	}
}

// What happens runs what the settings have for it, a command or a function, but where that itself brought it about: the
// first key after long, another pane with the focus, and a command that ended, once a second at most
func TestWhatHappensRunsItsCommand(t *testing.T) {
	for _, src := range []string{`on.back = "alterm.cursor_find" on.focus = "pane.focus_right" on.ended = "alterm.cursor_find"`,
		`on.back = function(p) if p.idle > 1000 then alterm.run("alterm.cursor_find") end end
on.focus = function() alterm.run("pane.focus_right") end
on.ended = function(p) if p.status == 3 then alterm.run("alterm.cursor_find") end end`} {
		p := acting(t, "[keys.pane]\nsplit_right = \"prefix |\"\nfocus_left = \"prefix h\"\n", src)
		found := func() bool {
			p.settles()
			is := !p.caret.found.IsZero()
			p.caret.found = time.Time{}
			return is
		}
		p.event(typedKey('a'))
		if found() {
			t.Errorf("%s\na first key finds the cursor", src)
		}
		p.script.touch = time.Now().Add(-time.Hour)
		if p.event(terminal.Event{Type: terminal.EventFocus, Focused: true}); found() {
			t.Errorf("%s\nthe focus back alone finds it", src)
		}
		if p.event(typedKey('b')); !found() {
			t.Errorf("%s\na key after an hour does not find it", src)
		}
		if p.event(typedKey('c')); found() || !slices.Equal(p.h.typed, []string{"1:a", "1:b", "1:c"}) {
			t.Errorf("%s\nthe next finds it, or %v was typed", src, p.h.typed)
		}
		p.event(prefix)
		p.event(typedKey('|'))
		p.settles()
		if p.focus != p.panes[0] { // the focus came to the new one, past which is this
			t.Errorf("%s\na split leaves the focus at pane %d", src, p.focus.id)
		}
		p.event(prefix)
		p.event(typedKey('h'))
		p.settles()
		if p.focus != p.panes[0] || p.script.quiet {
			t.Errorf("%s\nthe focus moved is at pane %d, quiet %v", src, p.focus.id, p.script.quiet)
		}
		ends := int64(1)
		p.h.marks[p.panes[0].id] = func(of *wire.Pane) {
			of.Command = wire.Command{Mark: core.MarkEnd, Status: 3, Began: ends, Took: 1}
		}
		for i, want := range []bool{true, false, true} { // the second at once behind the first
			if ends += 10; i == 2 {
				p.script.ended = time.Now().Add(-endedEvery)
			}
			if p.told(); found() != want {
				t.Errorf("%s\nend %d has something run: %v", src, i, !want)
			}
		}
	}
}

// A function of what happens is told for how long no key was pressed: up to now, whatever else the settings have, and up to
// the key that is back
func TestWhatHappensIsToldTheIdleTime(t *testing.T) {
	const say = `error(p.idle >= 60 and p.idle < 70 and "a minute" or p.idle)`
	for _, back := range []string{"", ` on.back = "alterm.cursor_find"`, ` on.back_after = 1 on.back = function(p) ` + say + ` end`} {
		p := acting(t, "", `on.ended = function(p) `+say+` end`+back)
		p.event(typedKey('a'))
		p.settles()
		p.message, p.script.touch = "", time.Now().Add(-time.Minute)
		if strings.Contains(back, "error") {
			p.event(typedKey('b'))
		} else {
			p.h.marks[p.panes[0].id] = func(of *wire.Pane) {
				of.Command = wire.Command{Mark: core.MarkEnd, Began: 50, Took: 1}
			}
			p.told()
		}
		if p.settles(); !strings.Contains(p.message, "a minute") {
			t.Errorf("a minute behind the last key, with%q beside it, it is told %q", back, p.message)
		}
	}
}

// While a text is typed on the strip nothing that happens has anything run: it stays, and what is typed goes on in it
func TestWhatHappensLeavesATextTyped(t *testing.T) {
	for _, src := range []string{`on.ended = "alterm.cursor_find"`, `on.ended = function() alterm.run("alterm.cursor_find") end`} {
		p := acting(t, "[keys.tab]\nname = \"prefix ,\"\n", src)
		ends := int64(1)
		p.h.marks[p.panes[0].id] = func(of *wire.Pane) {
			of.Command = wire.Command{Mark: core.MarkEnd, Began: ends, Took: 1}
		}
		p.told()
		p.settles()
		p.caret.found, p.script.ended = time.Time{}, time.Time{} // the next end has it run again
		p.event(prefix)
		p.event(typedKey(','))
		p.event(typedKey('a'))
		ends += 10
		p.told()
		p.settles()
		p.event(typedKey('b'))
		if p.settles(); p.typing == nil || p.typing.text != "ab" || len(p.h.typed) > 0 || !p.caret.found.IsZero() {
			t.Errorf("%s: %+v is typed on the strip and %v in the pane", src, p.typing, p.h.typed)
		}
	}
}

// A function that has the settings read again runs what it names behind that by its name in those: another program than
// it was, or none; and the time since the last key is known to settings that ask for it only now
func TestAFunctionGoesOnBehindSettingsReadAgain(t *testing.T) {
	work := `programs.work = { run = function() alterm.run("alterm.reload") alterm.run("program.shot") end }
keys.program.work = "prefix W"`
	for after, want := range map[string]int{"": 0, "[programs]\nother = { run = [\"false\"], place = \"background\" }\n": 0,
		"[programs]\na = { run = [\"false\"] }\nshot = { run = [\"true\"] }\n": 1} {
		p := acting(t, "[programs]\nshot = { run = [\"true\"], place = \"background\" }\n", work)
		p.came = time.Now().Add(-time.Hour)
		p.event(typedKey('a'))
		if err := os.WriteFile(p.cfg.File, []byte(configtest.Over(after+"[on]\nback = \"alterm.cursor_find\"\n")), 0o600); err != nil {
			t.Fatal(err)
		}
		os.Remove(strings.TrimSuffix(p.cfg.File, ".toml") + ".lua")
		p.event(prefix)
		p.event(typedKey('W'))
		p.settles()
		if p.cfg.Script != nil || len(p.h.begun) != want || want > 0 && !slices.Equal(p.h.begun[0], []string{"true"}) {
			t.Errorf("behind %q read again it began %q", after, p.h.begun)
		}
		p.event(typedKey('b'))
		if p.settles(); !p.caret.found.IsZero() {
			t.Error("a key right behind another is the first after long")
		}
	}
}

// While a function goes on without end each key goes to its program and each frame to the screen at once; then it is
// over, the strip says which it was, and the rest is as it is with no script
func TestAFunctionWithoutEndHoldsNothing(t *testing.T) {
	p := acting(t, "", `strip.right = { { text = function(p) if p.program == "vim" then while true do pcall(function() while true do end end) end end return "well" end } }
panes.ground = "#102030"
cursor.color = function() return "#ff0000" end`)
	if !strings.HasSuffix(p.foot(), "well") || !p.term.cursor.Colored {
		t.Fatalf("the strip is %q, the cursor %+v", p.foot(), p.term.cursor)
	}
	p.h.marks[p.focus.id] = func(of *wire.Pane) { of.Program = "vim" }
	p.handle(arrives(p.h.tells(0)))
	p.turn()
	keys, most := 0, time.Duration(0)
	for till := time.Now().Add(lua.Own.Time * 3 / 4); time.Now().Before(till); keys++ {
		start, flushed := time.Now(), p.term.flushes
		p.event(typedKey('a'))
		u := p.h.first(p.focus.id, p.h.attached[p.focus.id])
		u.Seq, u.State.CursorX = uint32(keys+2), int32(keys%10)
		p.handle(arrives(u))
		if p.turn(); p.term.flushes == flushed {
			t.Fatal("a frame waits for it")
		}
		most = max(most, time.Since(start))
		time.Sleep(5 * time.Millisecond)
	}
	if len(p.h.typed) != keys || most > 200*time.Millisecond {
		t.Errorf("of %d keys %d were typed, and one took %v", keys, len(p.h.typed), most)
	}
	p.settles()
	if want := "alterm.lua: strip.right[0].text: it takes too long"; p.message != want {
		t.Errorf("the strip says %q, not %q", p.message, want)
	}
	p.event(typedKey('a'))
	p.settles()
	if frame, _ := p.term.last(); strings.Contains(p.foot(), "well") || p.message != "" || p.term.cursor.Colored {
		t.Errorf("then the strip is %q, it says %q, the cursor is %+v, of a frame %d", p.foot(), p.message, p.term.cursor, len(frame))
	}
}

// Whatever a script is, a client goes on: with its settings, or as the file has them where it is refused, a key goes to
// the program and a frame to the screen in no more than the time a script has
func FuzzAnyScriptLeavesTheClientDrawing(f *testing.F) {
	for _, src := range []string{"", "while true do end", "window.text_size = 9", "x = 1", "cursor.color = function() while true do end end", "strip.right = {{ text = function(p) return p.title end, style = function() return 5 end }}",
		"panes.ground = function() return '#102030', 16 end", "panes.ground = function() return {}, {} end", "cursor.color = function(p) return p end", "strip.left = {{ text = function() return string.rep('中', 1e5), 16 end }}",
		"programs.a = { run = function() for i = 1, 100 do pcall(alterm.run, 'pane.split_down') end end } keys.program.a = 'prefix a' keys.prefix = ''", "on.focus = function() alterm.run('tab.new') end on.ended = 'alterm.detach' on.back = 'tab.next' on.back_after = 1",
		"strip.row = 'tabs' strip.right = {{ text = function() error({}) end, when = 'failed' }, { time = '%S', style = function() return 'bold' end }}"} {
		f.Add(src, "a\x1b{")
	}
	f.Fuzz(func(t *testing.T, src, title string) {
		cfg, err := withScript(t, "", src)
		if err != nil {
			cfg = unthemed()
			if cfg.Says = err.Error(); strings.ContainsAny(cfg.Says, "\n\x1b") {
				t.Fatalf("%q", err)
			}
		}
		if cfg.Script != nil && cfg.Prefix == (config.Chord{}) {
			cfg.Script.Close()
			t.Skip()
		}
		d := newDesk(40, 6)
		p := &acted{client: newClient(d, io.Discard, cfg), h: newHub(), term: d.fake}
		defer p.script.end()
		p.h.open(p.h.number(), wire.Place{})
		p.h.marks[1] = func(of *wire.Pane) {
			of.Command = wire.Command{Mark: core.MarkEnd, Began: int64(len(p.h.typed)) + 5, Took: 1}
		}
		p.h.serves(p.client, Ask{})
		p.handle(&wire.Title{Session: 1, Text: title})
		for i := range 6 {
			typed, flushed, start := len(p.h.typed), p.term.flushes, time.Now()
			p.event(typedKey('q'))
			p.handle(arrives(p.h.tells(0)))
			for (len(p.h.typed) == typed || p.term.flushes == flushed) && time.Since(start) < 2*lua.Own.Time && !p.done && p.typing == nil && p.list == nil {
				p.owed = true
				p.turn()
				select {
				case took := <-p.script.gives:
					took()
				case <-time.After(time.Millisecond):
				}
			}
			if took := time.Since(start); took > 300*time.Millisecond {
				t.Fatalf("%q: key %d took %v", src, i, took)
			}
		}
		if len(p.term.wrong) > 0 {
			t.Fatalf("%q: %v", src, p.term.wrong)
		}
	})
}
