package client

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// mark answers m as the server does
func (d *driven) mark(m *wire.Mark) {
	st := d.core.State()
	f := &wire.Found{Session: m.Session, N: m.N, Lines: st.Lines, Status: -1}
	top, anew := view.Since(m.Lines, st.Lines)
	y, x, alone := max(int64(m.From.Row)-top, math.MinInt32), m.From.X, st.Modes&core.ModeAltScreen != 0
	if alone && y < 0 {
		y, x = 0, -1
	}
	if at, ok := d.core.Mark(m.Kind, int(y), x, m.Back); ok && anew == 0 && !(alone && at.Y < 0) {
		f.Found, f.First, f.Status = true, wire.Spot{Row: int(at.Y), X: int(at.X)}, int(at.Status)
		if f.Last, f.Command = f.First, at.Command; at.Command != 0 {
			f.Began, f.Took = timeOf(at.Command)
		}
	}
	d.send(f)
}

// timeOf is when the server says that a session's nth command began, and how long it took
func timeOf(n uint32) (began, took int64) {
	return int64(n) * int64(time.Hour), int64(n) * int64(1100*time.Millisecond)
}

// last is the last command as the server tells of it
func (d *driven) last() (of wire.Command) {
	st := d.core.State()
	if of.Mark, of.Status = st.Mark, int(st.Status); st.Commands > 0 {
		of.Began, of.Took = timeOf(st.Commands)
	}
	if st.Mark == core.MarkOutput {
		of.Took = 0
	}
	return of
}

// markKeys bind the commands of a shell's marks, alone
const markKeys = "keys.nested = true\n[keys.shell]\nprompt_prev = \"alt_a\"\nprompt_next = \"alt_b\"\nfailed_prev = \"alt_c\"\noutput_select = \"alt_d\"\noutput_copy = \"alt_e\"\ncommand_select = \"alt_f\"\ncommand_copy = \"alt_g\"\n"

// marking is the settings of those, with a strip of either kind
func marking(t testing.TB, seed uint64) config.Config {
	cfg, either := set(t, markKeys), eitherStrip(seed)
	cfg.Strip.Row, cfg.Strip.Top = either.Strip.Row, either.Strip.Top
	return cfg
}

// entered is a line entered at a prompt: what was typed, none for an empty one, what it printed, the
// line's end behind that among it, and its status
type entered struct {
	line, out string
	status    int
	twice     bool // the shell says its end twice, as zsh does with doc/shell.md's lines
	says      bool // and says what line it is, which goes on behind a >
	right     bool // a prompt is at its right
}

// shell is a core that a shell with bash's marks wrote these to, each prompt with its number, and
// that one's prompt behind them, or with runs the last yet running
func shell(cols, rows int, all []entered, runs bool) *vt.VT {
	k := vt.New(cols, rows, 1000)
	for i, e := range all {
		if k.Feed([]byte(asPrompt(i))); runs && i == len(all)-1 {
			k.Feed([]byte(strings.Split(e.written(), "\x1b]133;D")[0]))
			return k
		}
		k.Feed([]byte(e.written()))
	}
	k.Feed([]byte(asPrompt(len(all))))
	return k
}

// written is what the terminal is sent of e behind its prompt
func (e entered) written() string {
	text := e.line + "\r\n"
	if e.says {
		text = map[bool]string{true: "\x1b7\x1b[999C\x1b[3D<at>\x1b8"}[e.right] + strings.ReplaceAll(e.line, "\n", "\r\n> ") + "\r\n\x1b]133;C;cmdline_url=" + url.PathEscape(e.line) + "\a" + strings.ReplaceAll(e.out, "\n", "\r\n")
	} else if e.line != "" {
		text += "\x1b]133;C\a" + strings.ReplaceAll(e.out, "\n", "\r\n")
	}
	return text + strings.Repeat(fmt.Sprintf("\x1b]133;D;%d\a", e.status), map[bool]int{false: 1, true: 2}[e.twice])
}

func promptOf(i int) string { return fmt.Sprintf("P%d$ ", i) }
func asPrompt(i int) string { return "\x1b]133;A\a" + promptOf(i) + "\x1b]133;B\a" }

// lines entered of r's own: some that fail, some empty, which say the last status again, or 130 where one
// was left by Ctrl+C, some that print nothing, and some whose output ends in no line's end; and by turns in
// a shell that says each end twice; and where it says each line some of more than one
func enteredBy(r *rand.Rand, says bool) (all []entered) {
	status, twice := 0, r.IntN(3) == 0
	for i := range 3 + r.IntN(12) {
		e := entered{line: fmt.Sprintf("run %d", i), twice: twice, says: says}
		e.right = says && (len(all) == 0 || all[len(all)-1].out == "" || strings.HasSuffix(all[len(all)-1].out, "\n")) // where there is room
		if r.IntN(5) == 0 {
			if r.IntN(3) == 0 {
				status = 130
			}
			all = append(all, entered{status: status, twice: twice})
			continue
		}
		if says && r.IntN(3) == 0 {
			e.line += "\n é|漢\ndone"
		}
		for j := range r.IntN(5) {
			e.out += fmt.Sprintf("out %d.%d%s\n", i, j, strings.Repeat(" more", r.IntN(4)))
		}
		if r.IntN(4) == 0 {
			e.out = strings.TrimSuffix(e.out, "\n")
		}
		if status = 0; r.IntN(3) == 0 {
			status = 1 + r.IntN(255)
		}
		e.status = status
		all = append(all, e)
	}
	return all
}

// spotOf is the cell a text begins at in s, which holds every line; ok is false where it has it nowhere
func spotOf(s *view.Screen, text string) (view.Spot, bool) {
	found, ok := scan(glyphs(s), text, view.Spot{Line: math.MinInt64}, false)
	return found.Start, ok
}

// Each command goes where a model that reads the prompts as text has it go, and takes what the shell was given
// and printed, whatever comes meanwhile, a new width too: the view begins with the prompt before its first line
// or the one after, or in the mode the cursor is on it; that of the last command that failed, whose status and
// time the strip says; and the last command's text, or the one's scrolled back to. Where there is none nothing
// moves, and the strip says so.
func TestAShellsMarksAreGoneTo(t *testing.T) {
	t.Parallel()
	did := map[string]int{}
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 44))
			all := enteredBy(r, seed%2 == 1)
			d := drive(t, marking(t, seed), shell(24+r.IntN(30), 3+r.IntN(6), all, false), 0)
			c := d.client
			prompt := func(i int) view.Spot {
				at, ok := spotOf(d.whole(c.focus.screen.State), promptOf(i))
				if !ok {
					t.Fatalf("seed %d: prompt %d is nowhere", seed, i)
				}
				return at
			}
			lost := false // a new width came ahead of the rows a view scrolled to has, which are then found by none
			d.hears = func(m wire.Message) {
				if u, ok := m.(*wire.Update); ok && c.focus.screen.Back > 0 && u.State.Lines>>32 != c.focus.screen.State.Lines>>32 {
					_, _, held := c.focus.screen.Row(c.first(c.focus))
					lost = lost || !held
				}
			}
			ran := func(i int) bool { return i >= 0 && i < len(all) && all[i].line != "" }
			for range 6 {
				s := c.focus
				c.message = "" // as the key has it, over the first row or the last
				moded, back := s.mode != nil, s.screen.Back
				first := view.Spot{Line: c.first(s)}
				at, end := first, view.Spot{Line: first.Line + int64(c.height(s)) - 1, X: int(s.screen.State.Cols)}
				if moded {
					at = c.cursor(s)
					end = at
				}
				key := r.IntN(7)
				name := [...]string{"prompt_prev", "prompt_next", "failed_prev", "output_select", "output_copy", "command_select", "command_copy"}[key]
				want := -1 // the prompt it goes to, or the command it takes
				switch key {
				case 0:
					for i := range len(all) + 1 {
						if behind(at, prompt(i)) {
							want = i
						}
					}
				case 1:
					if !moded {
						at.X = int(s.screen.State.Cols)
					}
					for i := len(all); i >= 0; i-- {
						if behind(prompt(i), at) {
							want = i
						}
					}
				case 2:
					for i := range all {
						if ran(i) && all[i].status > 0 && behind(end, prompt(i)) {
							want = i
						}
					}
				default:
					if at.X = int(s.screen.State.Cols); moded {
						at = c.cursor(s)
					}
					in := len(all)
					for i := range all {
						if (moded || back > 0) && behind(prompt(i+1), at) {
							in = i
							break
						}
					}
					for want = in; want >= 0 && !ran(want); want-- {
					}
				}
				for len(d.term.copied) > 0 {
					<-d.term.copied
				}
				lost = false
				sized := r.IntN(4) == 0
				if sized {
					d.sizes = append(d.sizes, [2]int{24 + r.IntN(30), int(d.core.State().Rows)})
				}
				d.keys(r, "alt_"+string(rune('a'+key)))
				s = c.focus
				fails := func(format string, v ...any) {
					t.Fatalf("seed %d, a new width %v, in the mode %v, %d lines back: %s: %s, for %d of\n%+v\nand the strip %q:\n%s", seed, sized, moded, back, name, fmt.Sprintf(format, v...),
						want, all, c.message, strings.Join(d.shown(), "\n"))
				}
				if c.look != nil || len(c.questions) > 0 {
					fails("it looks yet")
				}
				did[name]++
				switch {
				case sized && (moded || key == 2): // the mode's cursor then keeps its row and not its text, and the view ends elsewhere
				case key > 2 && sized && !moded && back > 0 && s.screen.Back <= 0: // the new width took it live, or in the mode a row down its screen, where the last is meant
				case want < 0:
					did["none"]++
					if says := noOther; key == 2 && moded {
						if c.message != says {
							fails("the strip says otherwise than %q", says)
						}
					} else if says := []string{noPrompt[true], noPrompt[false], noFailed, noCommand, noCommand, noCommand, noCommand}[key]; c.message != says {
						fails("the strip says otherwise than %q", says)
					}
					if !sized && (s.screen.Back != back || (s.mode != nil) != moded) {
						fails("the view moved, to %d lines back", s.screen.Back)
					}
				case key < 2 && !moded && (lost || sized && (s.screen.Back == 0 || back == 0)): // or the live screen, which it was or went to, begins elsewhere
				case key < 2 && !moded:
					if to := prompt(want); to.Line < s.screen.Top() && c.first(s) != to.Line || to.Line >= s.screen.Top() && s.screen.Back != 0 {
						fails("the view begins at line %d, and the prompt is on %d of %d", c.first(s), to.Line, s.screen.Top())
					}
				case key <= 2:
					if s.mode == nil || c.cursor(s) != prompt(want) {
						fails("the cursor is not on the prompt at %v", prompt(want))
					}
					n := uint32(0)
					for i := range min(want+1, len(all)) {
						if ran(i) {
							n++
						}
					}
					began, took := timeOf(n)
					says := fmt.Sprintf("exit %d after %s at %s", all[max(min(want, len(all)-1), 0)].status, tookFor(time.Duration(took)), time.Unix(0, began).Format("Jan 2 15:04:05"))
					if key == 2 && c.message != says {
						fails("the strip says otherwise than %q", says)
					}
				default:
					text := strings.TrimSuffix(all[want].out, "\n")
					if key > 4 {
						text = all[want].line
					}
					copies := d.term.copies()
					switch selects := key == 3 || key == 5; {
					case text == "":
						did["nothing"]++
						if len(copies) > 0 || c.message != noOutput {
							fails("%q is copied", copies)
						}
					case selects && sized && s.sel == nil: // which goes as the lines are cut anew behind it
					case selects:
						cells := text // but where a line that goes on is with its > and the prompt at the right
						if goes := s.sel != nil && strings.Contains(text, "\n") && key == 5; goes {
							cells = view.Text(d.whole(s.screen.State), s.sel.cells)
							goes = strings.HasPrefix(cells, "run ") && strings.HasSuffix(cells, "\n> done")
							cells = map[bool]string{true: cells, false: text}[goes]
						}
						if s.mode == nil || s.sel == nil || view.Text(d.whole(s.screen.State), s.sel.cells) != cells {
							fails("other cells are selected than those of %q", text)
						}
						if at := c.cursor(s); at != s.sel.cells.End || view.Text(d.whole(s.screen.State), view.Selection{Start: at, End: at}) != text[len(text)-1:] {
							fails("the cursor is at %v", at)
						}
						if keys := []string{"", "y", "h y"}[r.IntN(3)]; keys != "" && cells == text { // and what is copied of it is that text, or as much as the cursor leaves
							if keys != "y" {
								text = text[:len(text)-1]
							}
							if d.keys(r, keys); !slices.Equal(d.term.copies(), []string{"1 " + text, "0 " + text}) {
								fails("%s copies other than %q", keys, text)
							}
						} else if keys == "y" {
							if d.keys(r, keys); !slices.Equal(d.term.copies(), []string{"1 " + text, "0 " + text}) {
								fails("y copies other than the line said, %q", text)
							}
						}
					case !slices.Equal(copies, []string{"1 " + text, "0 " + text}):
						fails("%q is copied, and not %q", copies, text)
					case (s.mode != nil) != moded || !sized && s.screen.Back != back || s.sel != nil && s.sel.under != nil:
						fails("something moved")
					}
				}
				if s.mode != nil && r.IntN(3) == 0 {
					d.keys(r, "q")
				}
			}
		})
	}
	for _, name := range []string{"prompt_prev", "prompt_next", "failed_prev", "output_select", "output_copy", "command_select", "command_copy", "none", "nothing"} {
		if did[name] < 40 {
			t.Errorf("%s came %d times: too few to tell", name, did[name])
		}
	}
}

// Each command asks for its marks one after another, each from where the one before stands: the view
// or the cursor then stands by the last. On the alternate screen, whose marks alone are found, and
// where no prompt is, nothing moves; and of a session with no marks nothing is asked.
func TestEachCommandAsksForItsMarks(t *testing.T) {
	const prompt, line, output, end, failed = core.MarkPrompt, core.MarkLine, core.MarkOutput, core.MarkEnd, core.MarkFailed
	began := time.Date(2020, 1, 2, 3, 4, 5, 0, time.Local).UnixNano()
	type step struct {
		kind   uint8
		back   bool
		from   wire.Spot
		found  bool
		at     wire.Spot
		status int
		n      int64 // the command that it began or ended, where that is known
	}
	at := func(y, x int) wire.Spot { return wire.Spot{Row: y, X: x} }
	for _, c := range []struct {
		what, keys string
		back       int       // the lines the view is scrolled back
		mode       core.Mode // the session's, beside
		steps      []step
		stands     int // the lines it is back then
		cursor     string
		says       string
		copied     string
	}{
		{"the prompt before", "alt_a", 0, 0, []step{{prompt, true, at(0, 0), true, at(-7, 0), -1, 0}}, 7, "", "", ""},
		{"and before that", "alt_a", 7, 0, []step{{prompt, true, at(-7, 0), true, at(-60, 9), -1, 0}}, 60, "", "", ""},
		{"with none", "alt_a", 7, 0, []step{{prompt, true, at(-7, 0), false, at(0, 0), -1, 0}}, 7, "", "no older prompt", ""},
		{"the one after", "alt_b", 7, 0, []step{{prompt, false, at(-7, 80), true, at(-3, 0), -1, 0}}, 3, "", "", ""},
		{"on the live screen", "alt_b", 3, 0, []step{{prompt, false, at(-3, 80), true, at(20, 0), -1, 0}}, 0, "", "", ""},
		{"which shows it", "alt_b", 0, 0, []step{{prompt, false, at(0, 80), true, at(20, 0), -1, 0}}, 0, "", "no newer prompt", ""},
		{"let go of since", "alt_a", 7, 0, []step{{prompt, true, at(-7, 0), true, at(-101, 0), -1, 0}}, 7, "", "no older prompt", ""},
		{"on the alternate screen", "ctrl_b a", 0, core.ModeAltScreen, []step{{prompt, true, at(0, 0), false, at(0, 0), -1, 0}}, 0, "", "no older prompt", ""},
		{"by the mode's own key", "ctrl_b [ k k [", 0, 0, []step{{prompt, true, at(21, 0), true, at(12, 0), -1, 0}}, 0, "12 0", "", ""},
		{"out of its view", "ctrl_b [ H ]", 60, 0, []step{{prompt, false, at(-60, 0), true, at(-30, 2), -1, 0}}, 30, "-30 2", "", ""},
		{"what failed", "alt_c", 0, 0, []step{{failed, false, at(23, 80), false, at(0, 0), -1, 0}, {failed, true, at(23, 81), true, at(15, 0), 3, 2},
			{output, true, at(15, 1), true, at(5, 0), -1, 2}, {prompt, true, at(5, 0), true, at(4, 0), -1, 0}}, 0, "4 0", "exit 3 after 2.4s at Jan 2 03:04:07", ""},
		{"at a time that is not known", "alt_c", 0, 0, []step{{failed, false, at(23, 80), false, at(0, 0), -1, 0}, {failed, true, at(23, 81), true, at(15, 0), 3, 0},
			{output, true, at(15, 1), true, at(5, 0), -1, 0}, {prompt, true, at(5, 0), true, at(4, 0), -1, 0}}, 0, "4 0", "exit 3", ""},
		{"none", "alt_c", 0, 0, []step{{failed, false, at(23, 80), false, at(0, 0), -1, 0}, {failed, true, at(23, 81), false, at(0, 0), -1, 0}}, 0, "", "no command failed", ""},
		{"the one before a clear that failed", "alt_c", 0, 0, []step{{failed, false, at(23, 80), false, at(0, 0), -1, 0}, {failed, true, at(23, 81), true, at(0, 0), 1, 3},
			{output, true, at(0, 1), true, at(-9, 0), -1, 1}, {failed, true, at(0, 0), true, at(-5, 0), 2, 1}, {output, true, at(-5, 1), true, at(-9, 0), -1, 1}, {prompt, true, at(-9, 0), true, at(-10, 0), -1, 0}}, 10, "-10 0", "exit 2 after 1.2s at Jan 2 03:04:06", ""},
		{"the one the view ends in", "alt_c", 30, 0, []step{{failed, false, at(-7, 80), true, at(9, 0), 1, 1}, {output, true, at(9, 1), true, at(-49, 0), -1, 1},
			{prompt, true, at(-49, 0), true, at(-50, 0), -1, 0}}, 50, "-50 0", "exit 1 after 1.2s at Jan 2 03:04:06", ""},
		{"and not one that begins below it", "alt_c", 30, 0, []step{{failed, false, at(-7, 80), true, at(9, 0), 1, 9}, {output, true, at(9, 1), true, at(5, 0), -1, 9}, {prompt, true, at(5, 0), true, at(4, 0), -1, 0},
			{failed, true, at(-7, 81), true, at(-20, 0), 7, 1}, {output, true, at(-20, 1), true, at(-24, 0), -1, 1}, {prompt, true, at(-24, 0), true, at(-25, 0), -1, 0}}, 30, "-25 0", "exit 7 after 1.2s at Jan 2 03:04:06", ""},
		{"the last output", "alt_e", 0, 0, []step{{output, true, at(23, 81), true, at(10, 0), -1, 0}, {end, false, at(10, -1), true, at(12, 0), 0, 0}, {prompt, false, at(10, -1), true, at(12, 0), -1, 0}}, 0, "", "output copied: 2 lines", "line 110\nline 111"},
		{"of a shell that marks no end", "alt_e", 0, 0, []step{{output, true, at(23, 81), true, at(10, 0), -1, 0}, {end, false, at(10, -1), false, at(0, 0), -1, 0}, {prompt, false, at(10, -1), true, at(11, 0), -1, 0}}, 0, "", "output copied: 1 line", "line 110"},
		{"of one that runs", "alt_e", 0, 0, []step{{output, true, at(23, 81), true, at(22, 0), -1, 0}, {end, false, at(22, -1), false, at(0, 0), -1, 0}, {prompt, false, at(22, -1), false, at(0, 0), -1, 0}}, 0, "", "output copied: 2 lines", "line 122\nline 123"},
		{"that printed nothing", "alt_d", 0, 0, []step{{output, true, at(23, 81), true, at(10, 0), -1, 0}, {end, false, at(10, -1), true, at(10, 0), 0, 0}, {prompt, false, at(10, -1), true, at(10, 0), -1, 0}}, 0, "", "it printed nothing", ""},
		{"of the one scrolled back to", "alt_e", 20, 0, []step{{output, true, at(-20, 81), true, at(-40, 0), -1, 0}, {prompt, true, at(-20, 81), true, at(-20, 0), -1, 0}, {output, false, at(-20, 0), true, at(-19, 0), -1, 0},
			{prompt, false, at(-20, 0), true, at(-18, 0), -1, 0}, {end, false, at(-19, -1), true, at(-18, 0), 0, 0}, {prompt, false, at(-19, -1), true, at(-18, 0), -1, 0}}, 20, "", "output copied: 1 line", "line 81"},
		{"of the one before an empty prompt", "alt_e", 20, 0, []step{{output, true, at(-20, 81), true, at(-40, 0), -1, 0}, {prompt, true, at(-20, 81), true, at(-20, 0), -1, 0}, {output, false, at(-20, 0), true, at(-9, 0), -1, 0},
			{prompt, false, at(-20, 0), true, at(-19, 0), -1, 0}, {end, false, at(-40, -1), true, at(-39, 0), 0, 0}, {prompt, false, at(-40, -1), true, at(-39, 0), -1, 0}}, 20, "", "output copied: 1 line", "line 60"},
		{"its command line", "alt_g", 0, 0, []step{{output, true, at(23, 81), true, at(10, 0), -1, 0}, {line, true, at(10, 0), true, at(9, 5), -1, 0}}, 0, "", "command copied: 109", "109"},
		{"that is not marked", "alt_f", 0, 0, []step{{output, true, at(23, 81), true, at(10, 0), -1, 0}, {line, true, at(10, 0), false, at(0, 0), -1, 0}}, 0, "", "its command line is not known", ""},
	} {
		cfg := set(t, strings.Replace(markKeys, "\"alt_a\"", "[\"prefix a\", \"alt_a\"]", 1))
		cl, d := windowed(cfg, c.mode|core.ModeCursorVisible)
		s := cl.focus
		s.screen.State.Mark, s.screen.State.Commands, s.screen.State.CursorY = line, 2, 23
		cl.scroll(s, c.back)
		served(cl)
		var got, want []string
		spelled := func(m *wire.Mark) string { return fmt.Sprintf("%d %v %+v", m.Kind, m.Back, m.From) }
		for i, asks := 0, pressed(t, cl, c.keys); len(asks) > 0; i++ {
			m, ok := asks[0].(*wire.Mark)
			if !ok || len(asks) > 1 || i == len(c.steps) || m.Lines != 100 || m.Session != 1 {
				t.Errorf("%s: behind %v the server is asked %+v", c.what, got, asks)
				break
			}
			got = append(got, spelled(m))
			by := c.steps[i]
			f := &wire.Found{Session: 1, N: m.N, Found: by.found, Lines: 100, First: by.at, Last: by.at, Status: by.status}
			if by.n > 0 {
				f.Began, f.Took = began+by.n*int64(time.Second), by.n*int64(1200*time.Millisecond)
			}
			cl.handle(arrives(f))
			asks = served(cl)
		}
		for _, by := range c.steps {
			want = append(want, spelled(&wire.Mark{Kind: by.kind, Back: by.back, From: by.from}))
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: the marks asked for are\n%q, want\n%q", c.what, got, want)
		}
		cursor, copied := "", ""
		if s.mode != nil {
			at := cl.cursor(s)
			cursor = fmt.Sprint(at.Line-s.screen.Top(), at.X)
		}
		if all := d.copies(); len(all) > 0 {
			copied = strings.TrimPrefix(all[len(all)-1], "0 ")
		}
		if s.screen.Back != c.stands || cursor != c.cursor || cl.message != c.says || copied != c.copied || cl.look != nil {
			t.Errorf("%s: the view stands %d back, the cursor at %q, the strip says %q and %q is copied; want %d, %q, %q and %q", c.what, s.screen.Back, cursor, cl.message, copied, c.stands, c.cursor, c.says, c.copied)
		}
	}

	cl, _ := windowed(set(t, markKeys), 0)
	served(cl)
	for _, key := range strings.Fields("alt_a alt_b alt_c alt_d alt_e alt_f alt_g") {
		if asks := pressed(t, cl, key); len(asks) > 0 || cl.message != noMarks || cl.focus.screen.Back != 0 || cl.focus.mode != nil {
			t.Errorf("with no marks %s asks %v and says %q", key, asks, cl.message)
		}
	}
	cl, _ = windowed(set(t, markKeys), core.ModeAltScreen)
	cl.focus.screen.State.Mark = output
	served(cl)
	if asks := pressed(t, cl, "alt_a"); len(asks) != 1 || asks[0].Type() != wire.TypeInput {
		t.Errorf("over the alternate screen a chord that goes to a prompt is not its program's, as one that scrolls is: %v", asks)
	}
}

// A command's line is asked for by the number that its output's mark has, and goes to both selections as its shell said
// it, byte for byte, while the strip says it in one line, with nothing that a terminal acts on. One of another
// command, or that comes behind another key, is none; and where the shell said none the cells are taken.
func TestACommandsLineIsCopiedAsItsShellSaidIt(t *testing.T) {
	const said = "echo \x1b[31m\ta \xff\u009b\necho b"
	asks := func(c *client) (*wire.Mark, *wire.Fetch) {
		m := pressed(t, c, "alt_g")[0].(*wire.Mark)
		c.handle(arrives(&wire.Found{Session: 1, N: m.N, Found: true, Lines: 100, First: wire.Spot{Row: 10}, Last: wire.Spot{Row: 10}, Status: -1, Command: 7}))
		ms := served(c)
		f, ok := ms[0].(*wire.Fetch)
		if !ok || len(ms) > 1 || *f != (wire.Fetch{Session: 1, Kind: wire.FetchLine, N: 7}) {
			t.Fatalf("behind the output's mark the server is asked %+v", ms)
		}
		return m, f
	}
	c, d := windowed(set(t, markKeys), core.ModeCursorVisible)
	c.focus.screen.State.Mark, c.focus.screen.State.Commands = core.MarkLine, 9
	served(c)
	answers := func(n uint32, line string) []wire.Message {
		c.handle(arrives(&wire.Fetched{Session: 1, Kind: wire.FetchLine, N: n, Data: line}))
		return served(c)
	}
	asks(c)
	if answers(6, "another"); c.look == nil || len(d.copies()) > 0 {
		t.Error("the line of another command is taken")
	}
	answers(7, said)
	if got := d.copies(); !slices.Equal(got, []string{"1 " + said, "0 " + said}) || c.message != "command copied: echo [31m a  echo b" || c.look != nil {
		t.Errorf("copied %q, and the strip says %q", got, c.message)
	}
	asks(c)
	time.Sleep(rowsWait)
	pressed(t, c, "x") // which waited for it as long as one does
	if answers(7, said); len(d.copies()) > 0 || c.message != "" {
		t.Error("a line that comes behind another key is copied")
	}
	asks(c)
	d.refuses = [core.Selections]bool{true, true}
	if answers(7, said); c.message != notCopied {
		t.Errorf("one that is not taken is said to be %q", c.message)
	}
	asks(c)
	if ms := answers(7, ""); len(ms) != 1 || ms[0].(*wire.Mark).Kind != core.MarkLine {
		t.Errorf("with none said the server is asked %+v, want the line's mark", ms)
	}
}

// What is typed behind a command that looks for marks waits until that is done, a moment at most, and a
// command more takes the place of one that looks yet
func TestALookHoldsNoKeyForLong(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, _ := windowed(set(t, markKeys), core.ModeCursorVisible)
		s := c.focus
		s.screen.State.Mark, s.screen.State.Commands = core.MarkLine, 9
		served(c)
		typed := func(keys string, want ...wire.Type) []wire.Message {
			t.Helper()
			ms := pressed(t, c, keys)
			var got []wire.Type
			for _, m := range ms {
				got = append(got, m.Type())
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s has the client say %v, want %v", keys, got, want)
			}
			return ms
		}
		for _, key := range []string{"alt_a", "alt_c"} {
			m := typed(key+" x", wire.TypeMark)[0].(*wire.Mark) // behind which x waits
			c.handle(arrives(&wire.Found{Session: 1, N: m.N, Found: key == "alt_a", Lines: 100, First: wire.Spot{Row: -5}}))
			if key == "alt_c" { // none behind the view's end, and none ahead of it
				m = typed("", wire.TypeMark)[0].(*wire.Mark)
				c.handle(arrives(&wire.Found{Session: 1, N: m.N, Lines: 100}))
			}
			if typed("", wire.TypeInput); s.screen.Back != 0 || c.look != nil {
				t.Errorf("a key typed behind %s leaves the view %d lines back", key, s.screen.Back)
			}
			first := typed(key, wire.TypeMark)[0].(*wire.Mark)
			time.Sleep(rowsWait)
			if typed("x", wire.TypeInput); c.look != nil {
				t.Errorf("a key that waited for %s for as long as one does has it look on", key)
			}
			typed(key, wire.TypeMark)
			time.Sleep(rowsWait)
			again := typed(key, wire.TypeMark)[0].(*wire.Mark)
			if again.N == first.N || again.From != first.From || again.Kind != first.Kind {
				t.Errorf("%s asked for again asks %+v, and did %+v", key, again, first)
			}
			c.handle(arrives(&wire.Found{Session: 1, N: first.N, Found: true, Lines: 100, Status: 1}))
			if typed(""); s.mode != nil || s.screen.Back != 0 {
				t.Errorf("an answer to %s that another took the place of moves the view", key)
			}
			c.look = nil
		}
	})
}

// An output of more lines than an answer brings is copied whole, none of it kept as cells and none of
// it shown as selected; what was selected is so behind it, and too long a text is said to be
func TestALongOutputIsCopiedWhole(t *testing.T) {
	defer func(most int) { textMost = most }(textMost)
	synctest.Test(t, func(t *testing.T) {
		r, out := rand.New(rand.NewPCG(1, 1)), ""
		for i := range 2*askRows + 500 {
			out += fmt.Sprintf("line %d%s\n", i, strings.Repeat(" that wraps", i%7/6*4))
		}
		k := vt.New(30, 4, 4*askRows)
		k.Feed([]byte(asPrompt(0) + "seq\r\n\x1b]133;C\a" + strings.ReplaceAll(out, "\n", "\r\n") + "\x1b]133;D;0\a" + asPrompt(1)))
		d := drive(t, set(t, markKeys), k, 0)
		c, s := d.client, d.client.focus
		d.keys(r, "ctrl_b [ V k")
		was, seen := s.sel.cells, 0
		d.check = func([]string) {
			if p := s.pane.Selected; p == nil || *p != was {
				seen++
			}
		}
		textMost = 1000
		if d.keys(r, "alt_e"); c.message != notCopied || len(d.term.copied) > 0 {
			t.Errorf("of too long an output the strip says %q", c.message)
		}
		textMost = 1 << 20
		d.keys(r, "alt_e")
		if got, want := d.term.copies(), "0 "+strings.TrimSuffix(out, "\n"); len(got) != 2 || got[1] != want {
			t.Errorf("copied %d texts, want the %d bytes of the output to both selections", len(got), len(want))
		}
		if want := fmt.Sprintf("output copied: %d lines", 2*askRows+500); c.message != want {
			t.Errorf("the strip says %q, want %q", c.message, want)
		}
		if n := len(s.screen.History.Lines); n > 100 || seen > 0 || s.sel == nil || s.sel.cells != was {
			t.Errorf("%d lines are kept, and %d frames show other cells selected than were", n, seen)
		}
	})
}

// A program may say another command line than the screen shows: as that is copied where the shown one is selected,
// the strip has what the clipboard was given
func TestACommandLineCopiedIsSaid(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		k := vt.New(40, 8, 100)
		k.Feed([]byte("\x1b]133;A\a$ \x1b]133;B\als -l\r\n\x1b]133;C;cmdline_url=other%20than%20that\aout\r\n\x1b]133;D;0\a\x1b]133;A\a$ \x1b]133;B\a"))
		d, r := drive(t, marking(t, 0), k, 0), rand.New(rand.NewPCG(0, 0))
		d.keys(r, "alt_f")
		d.keys(r, "y")
		if got := d.term.copies(); d.client.message != lineCopied("other than that") || !slices.Contains(got, fmt.Sprintf("%d other than that", terminal.SelectionClipboard)) {
			t.Errorf("the strip says %q, and what was copied is %q", d.client.message, got)
		}
	})
}

// The prompt of each command that failed, with its command line, has the settings' ground on every line
// shown, and no other cell has it, once all that was asked is answered: live and scrolled back, as more
// commands end, as the screen is cleared, on new sizes, over the alternate screen and in the mode. A cell
// that has a ground of its own keeps that. Unset, no mark is asked for.
func TestTheCommandsThatFailedHaveAGround(t *testing.T) {
	t.Parallel()
	of, own, grounds, asked := color.RGB{R: 0x4a, G: 0x12, B: 0x12}, "\x1b[48;5;4m", 0, 0
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 45))
			all := enteredBy(r, false)
			cfg := marking(t, seed)
			unset := seed%8 == 7
			cfg.Panes.PromptFailed = config.Ink{RGB: of, Set: !unset}
			d := drive(t, cfg, shell(24+r.IntN(30), 3+r.IntN(9), all, false), 0)
			c := d.client
			lost := map[int]bool{} // the ends that a clear took, which a client that asked before knows of yet
			holds := func(what string) {
				t.Helper()
				s, whole := c.focus, d.whole(c.focus.screen.State)
				want, either := map[view.Spot]bool{}, map[view.Spot]bool{}
				for i, e := range all {
					text := promptOf(i) + e.line
					from, ok := spotOf(whole, text)
					if !ok && e.line != "" { // its last letter may be at the row's end, where the erase behind it takes that
						text = text[:len(text)-1]
						from, ok = spotOf(whole, text)
					}
					if !ok || e.line == "" || e.status == 0 {
						continue
					}
					found, _ := scan(glyphs(whole), text, view.Spot{Line: math.MinInt64}, false)
					for at := from; at.Line <= found.End.Line; at.X++ {
						if at.X == int(s.screen.State.Cols) {
							at.Line, at.X = at.Line+1, -1
							continue
						}
						want[at] = !lost[i]
						either[at] = lost[i]
					}
				}
				frame, _ := d.term.last()
				at := s.pane.Place
				for y := range at.H {
					line, on := c.line(s, y+at.Y)
					if !on || s.screen.State.Modes&core.ModeAltScreen != 0 {
						line = math.MinInt64
					}
					cells, _, _ := whole.Row(line)
					for x := range min(at.W, int(s.screen.State.Cols)) {
						cell := frame[(y+at.Y)*d.term.w+at.X+x]
						is := cell.Attrs&(terminal.AttrBgColor|terminal.AttrReverse) == 0 && cell.Bg == of
						should := want[view.Spot{Line: line, X: x}] && !unset && x < len(cells) && cells[x].Attrs&terminal.AttrBgDefault != 0
						if should {
							grounds++
						}
						if is != should && !either[view.Spot{Line: line, X: x}] && !(s.screen.Held && s.sel != nil) {
							t.Fatalf("seed %d, %s: cell %d of line %d has the ground: %v, want %v, %d lines back, the frame\n%s\nof\n%+v", seed, what, x, line, is, should, s.screen.Back, strings.Join(d.shown(), "\n"), all)
						}
					}
				}
			}
			holds("as it begins")
			alt := false
			for range 12 {
				what := ""
				switch n := r.IntN(9); {
				case n < 3 && !alt:
					what = "commands more"
					for range 1 + r.IntN(3) {
						if r.IntN(4) == 0 {
							d.writes, all = append(d.writes, entered{status: 130}.written()+asPrompt(len(all)+1)), append(all, entered{status: 130})
						}
						e := entered{line: fmt.Sprintf("more %d", len(all)), status: max(r.IntN(6)-3, 0), twice: all[0].twice}
						for j := range r.IntN(3) * r.IntN(6) {
							e.out += fmt.Sprintf("out %d\n", j)
						}
						if all = append(all, e); r.IntN(4) == 0 {
							d.writes = append(d.writes, own+e.line+"\x1b[m\x1b[K")
							e.line = "\r\x1b[" + fmt.Sprint(len(promptOf(len(all)-1))+len(e.line)) + "C"
						}
						d.writes = append(d.writes, e.written()+asPrompt(len(all)))
					}
				case n == 3 && !alt:
					what = "a screen cleared"
					for whole, i := d.whole(d.core.State()), 0; i < len(all); i++ { // with the ends on it, and what they said
						if next, ok := spotOf(whole, promptOf(i+1)); !ok || next.Line >= whole.Top() {
							lost[i] = true
						}
					}
					d.writes = append(d.writes, "\x1b[H\x1b[2J"+asPrompt(len(all)))
				case n == 4:
					what, alt = "the other screen", !alt
					d.writes = append(d.writes, map[bool]string{true: "\x1b[?1049h\x1b[Hfull", false: "\x1b[?1049l"}[alt])
				case n == 5:
					what = "a new size"
					d.sizes = append(d.sizes, [2]int{24 + r.IntN(30), 3 + r.IntN(9)})
				case n == 6 && !alt:
					what = "the mode"
					keys := []string{"ctrl_b [", "q", "ctrl_b [ g", "ctrl_b [ ["}
					if unset {
						keys = keys[:3] // the last asks for a mark
					}
					d.keys(r, keys[r.IntN(len(keys))])
				default:
					what = "scrolled"
					c.scroll(c.focus, r.IntN(40)-20)
					d.draw(nil)
				}
				d.settle(r)
				if c.focus.mode != nil && what != "scrolled" && what != "the mode" { // whose lines are as they were
					d.keys(r, "q")
				}
				holds(what)
			}
			if asked += len(d.marks); unset && len(d.marks) > 0 {
				t.Fatalf("seed %d: with the key unset %d marks are asked for", seed, len(d.marks))
			}
		})
	}
	if grounds < 10000 {
		t.Errorf("%d cells had a ground: too few to tell", grounds)
	}
	t.Logf("%d marks asked for", asked)
}

// Scrolled back the strip's pieces tell of the command of the view's first line, and in the mode of the one its
// cursor is at, as a model that reads the prompts as text has it: its status, its time and whether it runs;
// live, and over the other screen, of the last. So it is once all that was asked is answered, whatever comes
// meanwhile, and a view that stands still asks for nothing more. With no piece that tells of a command no
// mark is asked for.
func TestTheStripTellsOfTheCommandTheViewStandsAt(t *testing.T) {
	t.Parallel()
	did, none := map[string]int{}, 0
	for seed := range uint64(400) {
		synctest.Test(t, func(t *testing.T) {
			r := rand.New(rand.NewPCG(seed, 46))
			all, runs := enteredBy(r, false), r.IntN(4) == 0
			if n := len(all) - 1; all[n].line == "" {
				runs = false
			}
			unset := seed%8 == 7
			cfg, either := set(t, "[strip]\nright = [{ text = \"{status}|{took}\" }, { text = \"RUNS\", when = \"runs\" }]\n"), eitherStrip(seed)
			if unset {
				cfg = unthemed()
			}
			cfg.Strip.Row, cfg.Strip.Top = either.Strip.Row, either.Strip.Top
			d := drive(t, cfg, shell(24+r.IntN(30), 3+r.IntN(9), all, runs), 0)
			c := d.client
			defer func() { c.strip.rest() }()
			tree := ofTabs(0, 0, 1)
			tree.Panes[0].Command = d.last()
			d.draw(c.handle(arrives(tree)))
			d.settle(r)
			alt := false
			holds := func(what string) {
				t.Helper()
				if unset {
					return
				}
				s, whole := c.focus, d.whole(c.focus.screen.State)
				in, where := len(all)-1, "live"
				if at := (view.Spot{Line: c.first(s), X: int(s.screen.State.Cols)}); !alt && (s.mode != nil || s.screen.Back > 0) {
					if where = "scrolled back"; s.mode != nil {
						at, where = c.cursor(s), "in the mode"
					}
					for in = 0; in < len(all)-1; in++ {
						if next, ok := spotOf(whole, promptOf(in+1)); ok && behind(next, at) {
							break
						}
					}
					if last, ok := spotOf(whole, promptOf(len(all))); ok && !behind(last, at) {
						in = len(all) - 1
					}
				}
				for in >= 0 && all[in].line == "" {
					in--
				}
				n, want := uint32(0), "|"
				for i := range in + 1 {
					if all[i].line != "" {
						n++
					}
				}
				if _, took := timeOf(n); in >= 0 {
					want = fmt.Sprintf("%d|%s", all[in].status, tookFor(time.Duration(took)))
				}
				if in == len(all)-1 && runs {
					want = "RUNS"
				}
				got := ""
				for _, p := range c.frame.Right {
					got += p.Text
				}
				if did[where]++; in < 0 {
					none++
				}
				if want == "RUNS" && !strings.HasSuffix(got, want) || want != "RUNS" && got != want {
					t.Fatalf("seed %d, %s, %s, %d lines back: the strip tells %q, want %q of command %d, the frame\n%s\nof, the last running %v,\n%+v", seed, what, where, s.screen.Back, got, want, in, strings.Join(d.shown(), "\n"), runs, all)
				}
				asked := len(d.marks)
				c.owed = true
				d.draw(nil)
				if d.settle(r); len(d.marks) > asked {
					t.Fatalf("seed %d, %s, %s: a view that stands still asks for %d marks", seed, what, where, len(d.marks)-asked)
				}
			}
			holds("as it begins")
			for range 12 {
				what := ""
				switch n := r.IntN(8); {
				case n < 2 && !alt:
					what = "commands more"
					if runs {
						last := &all[len(all)-1]
						last.out += "and on"
						d.writes = append(d.writes, "and on"+fmt.Sprintf("\x1b]133;D;%d\a", last.status)+asPrompt(len(all)))
					}
					for range 1 + r.IntN(3) {
						e := entered{line: fmt.Sprintf("more %d", len(all)), status: max(r.IntN(6)-3, 0), twice: all[0].twice}
						for j := range r.IntN(3) * r.IntN(6) {
							e.out += fmt.Sprintf("out %d\n", j)
						}
						all = append(all, e)
						d.writes = append(d.writes, e.written()+asPrompt(len(all)))
					}
					if runs = r.IntN(4) == 0; runs {
						all = append(all, entered{line: "runs", out: "yet\n", status: 1})
						d.writes = append(d.writes, "runs\r\n\x1b]133;C\ayet\r\n")
					}
				case n == 2:
					what, alt = "the other screen", !alt
					d.writes = append(d.writes, map[bool]string{true: "\x1b[?1049h\x1b[Hfull", false: "\x1b[?1049l"}[alt])
				case n == 3:
					what = "a new size"
					d.sizes = append(d.sizes, [2]int{24 + r.IntN(30), 3 + r.IntN(9)})
				case n < 6 && !alt:
					what = "the mode"
					d.keys(r, []string{"ctrl_b [", "q", "ctrl_b [ g", "ctrl_b [ k k", "ctrl_b [ ctrl_b ctrl_b k"}[r.IntN(5)])
				default:
					what = "scrolled"
					c.scroll(c.focus, r.IntN(40)-20)
					d.draw(nil)
				}
				d.settle(r)
				if c.focus.mode != nil && what != "scrolled" && what != "the mode" { // whose lines are as they were
					d.keys(r, "q")
				}
				holds(what)
			}
			if unset && len(d.marks) > 0 {
				t.Fatalf("seed %d: with no piece that tells of a command %d marks are asked for", seed, len(d.marks))
			}
		})
	}
	if did["scrolled back"] < 300 || did["in the mode"] < 300 || none < 10 {
		t.Errorf("%v, and %d times none: too few to tell", did, none)
	}
}

// A motion that comes ahead of the last lines of an output being copied, a moment after its key, is of
// what the user selected, which is there again; and the strip says that nothing was copied
func TestAKeyAheadOfALongOutputEndsItsCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, d := windowed(set(t, markKeys), core.ModeCursorVisible)
		s := c.focus
		s.screen.State.Mark, s.screen.State.Commands = core.MarkLine, 1
		pressed(t, c, "ctrl_b [ v")
		was, asks := s.sel, pressed(t, c, "alt_e")
		for len(asks) == 1 && asks[0].Type() == wire.TypeMark {
			m, at := asks[0].(*wire.Mark), wire.Spot{Row: 9}
			if m.Kind == core.MarkOutput {
				at.Row = -90
			}
			c.handle(arrives(&wire.Found{Session: 1, N: m.N, Found: m.Kind != core.MarkPrompt || !m.Back, Lines: 100, First: at, Last: at}))
			c.draw()
			asks = said(c)
		}
		if s.sel == was || len(asks) != 1 || asks[0].Type() != wire.TypeHistory {
			t.Fatalf("the output's lines are not asked for, but %v, and the strip says %q", asks, c.message)
		}
		time.Sleep(rowsWait)
		pressed(t, c, "l")
		if s.sel != was || c.message != notTaken || len(d.copies()) > 0 || s.sel.extent == s.sel.anchor {
			t.Errorf("the selection is %+v, the strip says %q and %q is copied", s.sel, c.message, d.copies())
		}
	})
}
