package client

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// ran is a client with nothing to do but its strip, and what woke it, by what that was
type ran struct {
	*client
	term *fake
	woke map[string]int
}

// runs is one with a session and the settings text has, on a terminal cols wide
func runs(t *testing.T, cols int, text string) *ran {
	term := newFake(cols, 3)
	r := &ran{newClient(term, io.Discard, set(t, text)), term, map[string]int{}}
	r.joins(1)
	return r
}

// joins has it show the last of these sessions, each in a tab
func (r *ran) joins(ids ...uint32) {
	joins(r.client, ids...)
	at := r.focus.pane.Place
	r.handle(arrives(update(r.focus.id, 0, at.W, at.H, make([]core.Cell, at.W*at.H), 0)))
}

// goesOn has it take what wakes it as run does, for d or until done is
func (r *ran) goesOn(d time.Duration, done func() bool) bool {
	for end := time.After(d); ; {
		r.tend()
		r.draw()
		if done() {
			return true
		}
		select {
		case <-r.strip.due.C:
			r.woke["due"]++
			r.tick()
		case m := <-r.strip.prints:
			r.woke["told"]++
			r.takes(m)
		case <-end:
			return done()
		}
	}
}

func (r *ran) passes(d time.Duration) { r.goesOn(d, func() bool { return false }) }

// shows is the strip as the last frame has it, its blanks at the end cut
func (r *ran) shows() string { text, _ := stripOf(r.term); return text }

// played has a test play the strip's commands: "says" prints its arguments at once, "slow" after a
// second and a half, "hangs" nothing ever and "floods" its arguments and more without end,
// "silent" nothing and "missing" is no file. What it returns is when each was started.
func (r *ran) played(t *testing.T) func() map[string][]time.Duration {
	var mu sync.Mutex
	starts, out, began := map[string][]time.Duration{}, map[string]bool{}, time.Now()
	r.strip.execute = func(argv []string, run *run, tell func([]byte, error)) {
		name, said := strings.Join(argv, " "), []byte(strings.Join(argv[1:], " "))
		mu.Lock()
		if starts[name] = append(starts[name], time.Since(began)); out[name] {
			t.Errorf("%s is run twice at once", name)
		}
		out[name] = true
		mu.Unlock()
		switch argv[0] {
		case "says":
			tell(said, nil)
		case "slow":
			time.Sleep(1500 * time.Millisecond)
			tell(said, nil)
		case "silent":
			tell(nil, nil)
		case "missing":
			tell(nil, errors.New("no such file"))
		case "floods":
			tell(said, nil)
			fallthrough
		case "hangs":
			for !run.isEnded() {
				time.Sleep(10 * time.Millisecond)
			}
			time.Sleep(time.Millisecond) // which it ends within, and no sooner
			tell([]byte("what it printed last"), nil)
		}
		mu.Lock()
		out[name] = false
		mu.Unlock()
	}
	return func() map[string][]time.Duration { mu.Lock(); defer mu.Unlock(); return maps.Clone(starts) }
}

// each is the times in a minute, a third of a second past a whole one as it begins, at which what
// is due each n seconds is: as it begins, and at each whole multiple of them on the clock
func each(n int) (at []time.Duration) {
	at = []time.Duration{0}
	for s := n; s <= 60; s += n {
		at = append(at, time.Duration(s)*time.Second-time.Second/3)
	}
	return at
}

// A command is run as the strip comes and then at each whole multiple of its time on the clock,
// one run at a time, and one that goes on past its bound is ended and then run again as its time
// comes. The client wakes once each time any are due, however many, and once for what each run
// comes to; with no command it wakes for nothing.
func TestACommandIsRunAsItsTimeComes(t *testing.T) {
	for _, c := range []struct {
		does, pieces string
		starts       map[string][]time.Duration
		due, told    int // the client's wake-ups in that minute
	}{
		{"none", "", map[string][]time.Duration{}, 0, 0},
		{"four each second", `{ run = ["says", "a"], every = 1 }, { run = ["silent"], every = 1 }, { run = ["says", "b"], every = 1 }, { run = ["missing"], every = 1 }`,
			map[string][]time.Duration{"says a": each(1), "says b": each(1), "silent": each(1), "missing": each(1)}, 60, 4 * 61},
		{"three each some seconds", `{ run = ["says", "a"], every = 5 }, { run = ["silent"], every = 20 }, { run = ["missing"], every = 60 }`,
			map[string][]time.Duration{"says a": each(5), "silent": each(20), "missing": each(60)}, 12, 13 + 4 + 2},
		{"one slower than its time", `{ run = ["slow", "a"], every = 1 }`, map[string][]time.Duration{"slow a": each(2)}, 60, 30},
		{"one that never ends", `{ run = ["hangs"], every = 1 }`, map[string][]time.Duration{"hangs": each(11)}, 60, 5},
		{"one that prints without end", `{ run = ["floods", "a"], every = 1 }`, map[string][]time.Duration{"floods a": each(11)}, 60, 6 + 5},
	} {
		synctest.Test(t, func(t *testing.T) {
			time.Sleep(time.Second / 3) // the clock's at a whole minute
			r := runs(t, 80, "[strip]\nright = ["+c.pieces+"]\n")
			starts := r.played(t)
			r.passes(time.Minute)
			if got := starts(); !reflect.DeepEqual(got, c.starts) {
				t.Errorf("%s: started at %v, want %v", c.does, got, c.starts)
			}
			if _, frames := r.term.last(); frames > 1+2*len(c.starts) && len(c.starts) > 1 { // the same lines again are no other frame
				t.Errorf("%s: the client drew %d frames", c.does, frames)
			}
			if r.woke["due"] != c.due || r.woke["told"] != c.told {
				t.Errorf("%s: in a minute the client wakes %d times for what is due and %d for what it is told, want %d and %d", c.does, r.woke["due"], r.woke["told"], c.due, c.told)
			}
			r.strip.rest()
			time.Sleep(2 * time.Second) // by when all that was started ended
		})
	}
}

// A command's place is empty until it prints, and shows its line until the next: none where that
// is, and none once a run went past its bound. One that does not start is said why, once and
// until a key.
func TestACommandsPlaceShowsItsLastLine(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Second / 3)
		r := runs(t, 60, `[strip]
right = [{ run = ["slow", "late"], every = 5 }, { text = "|" }, { run = ["floods", "\u001b[1mfirst"], every = 1 }, { text = "|" }, { run = ["missing"], every = 1 }, { text = "|" }, { run = ["says", "said"], every = 1 }]
`)
		r.played(t)
		shows := func(what, want string) {
			t.Helper()
			if got := r.shows(); got != want {
				t.Errorf("%s the strip shows %q, want %q", what, got, want)
			}
		}
		at := func(left, right string) string { return left + strings.Repeat(" ", 60-len(left)-len(right)) + right }
		r.draw()
		shows("with nothing printed yet", at(" 1", "|||"))
		r.passes(time.Second)
		shows("with a command that does not start", at(" strip.right[4].run: no such file", "|first||said"))
		r.event(keyOf(terminal.KeyRune, 'x'))
		r.passes(time.Second)
		shows("a key later", at(" 1", "late|first||said"))
		r.passes(7*time.Second + 990*time.Millisecond)
		shows("just before the bound", at(" 1", "late|first||said"))
		r.passes(20 * time.Millisecond)
		shows("just past it", at(" 1", "late|||said"))
		r.passes(time.Second)
		shows("as its time came again", at(" 1", "late|first||said"))
		r.strip.rest()
		time.Sleep(time.Second)
	})
}

// With no row of the strip's own nothing is run and the client wakes for nothing, though the
// strip is over the last for what it says: a command's place is empty then. Each is run as the
// row comes, and its run ended as that goes.
func TestNothingIsRunWhileTheStripHasNoRow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := runs(t, 40, `[strip]
row = "tabs"
left = [{ run = ["floods", "ever"], every = 3600 }]
right = [{ run = ["says", "said"], every = 1 }]
`)
		starts := r.played(t)
		none := func(what string) {
			t.Helper()
			was := starts()
			r.passes(time.Hour)
			if got := starts(); !reflect.DeepEqual(got, was) || len(r.woke) > 0 {
				t.Errorf("%s: in an hour the client starts %v of %v, and wakes %v", what, got, was, r.woke)
			}
		}
		none("one tab")
		r.event(prefix)
		none("one tab, the prefix pressed")
		if got := r.shows(); got != " 1"+strings.Repeat(" ", 31)+"ctrl_b" {
			t.Errorf("over the last row the strip shows %q", got)
		}
		r.event(keyOf(terminal.KeyRune, 'z'))
		r.joins(1, 2)
		r.passes(time.Second / 2)
		if got := r.shows(); got != "ever 1  2"+strings.Repeat(" ", 27)+"said" {
			t.Errorf("over two tabs the strip shows %q", got)
		}
		r.joins(1)
		said := &r.strip.sides[1][0]
		r.goesOn(0, func() bool { return true })
		r.takes(printed{by: said, run: said.run, line: []view.Piece{{Text: "told as the row went"}}})
		clear(r.woke)
		none("one tab again")
		r.message, r.owed = "no", true
		r.passes(time.Second)
		if got := r.shows(); got != " no" {
			t.Errorf("over the last row again the strip shows %q", got)
		}
		r.message = ""
		for n := range 2 { // and each time the row comes, though the command's own is far off
			r.joins(1, uint32(3+n))
			r.passes(time.Millisecond)
			if got := len(starts()["floods ever"]); got != 2+n || !strings.HasPrefix(r.shows(), "ever 1  2") {
				t.Errorf("as the row comes again it was started %d times, want %d, and the strip shows %q", got, 2+n, r.shows())
			}
			r.joins(1)
			r.passes(time.Second)
		}
		r.strip.rest()
		time.Sleep(time.Second)
	})
}

// A command is due at each whole multiple of its time on the machine's clock and a clock as its
// text is another, and both at once as that is set back, or forth past it
func TestWhatIsDueIsDueByTheClock(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 3, 1, h, m, s, 5e8, time.UTC) }
	for _, piece := range []config.Piece{{Run: []string{"a"}, Every: time.Minute}, {Time: config.Clock{Format: "%R", UTC: true}}} {
		p := part{Piece: &piece}
		for _, c := range []struct {
			now, next time.Time
			due       bool
		}{
			{at(10, 0, 20), at(10, 1, 0), true}, {at(10, 0, 59), at(10, 1, 0), false}, {at(10, 1, 0), at(10, 2, 0), true}, {at(9, 1, 20), at(9, 2, 0), true},
			{at(9, 1, 59), at(9, 2, 0), false}, {at(9, 2, 0), at(9, 3, 0), true}, {at(12, 0, 1), at(12, 1, 0), true},
		} {
			if due, next := p.isDue(c.now), c.next.Truncate(time.Second); due != c.due || !p.due.Equal(next) {
				t.Errorf("%+v: at %v it is due %v and then at %v; want %v, and %v", piece, c.now, due, p.due, c.due, next)
			}
		}
	}
}

// A clock shows the time in its letters, the machine's or UTC, and wakes the client as its text
// is another and no more, once with all else that is due then; with no row of the strip's own
// there is none
func TestAClockGoesAsItsTextChanges(t *testing.T) {
	defer func(was *time.Location) { time.Local = was }(time.Local)
	time.Local = time.FixedZone("HERE", -90*60)
	for _, c := range []struct {
		does, pieces string
		long         time.Duration
		due, told    int
		from, to     string // what it shows at first, and after that long
	}{
		{"seconds", `{ time = "%F %T+00:00 ", utc = true }`, time.Minute, 60, 0, "2000-01-01 00:00:00+00:00", "2000-01-01 00:01:00+00:00"},
		{"minutes, where it is", `{ time = "%a %H:%M" }`, time.Hour, 60, 0, "Fri 22:30", "Fri 23:30"},
		{"days, where it is", `{ time = "%F" }`, 48 * time.Hour, 2, 0, "1999-12-31", "2000-01-02"},
		{"a zone", `{ time = "%Z %z" }`, 1000 * time.Hour, 0, 0, "HERE -0130", "HERE -0130"},
		{"no letter", `{ time = "50 %%" }`, 1000 * time.Hour, 0, 0, "50 %", "50 %"},
		{"two, and commands", `{ time = "%R", utc = true }, { run = ["says", " a "], every = 1 }, { time = "%T", utc = true }, { run = ["silent"], every = 1 }`, time.Minute, 60, 2 * 61, "00:0000:00:00", "00:01 a 00:01:00"},
	} {
		synctest.Test(t, func(t *testing.T) {
			time.Sleep(time.Second / 3) // the clock's at a whole minute
			r := runs(t, 80, "[strip]\nright = ["+c.pieces+"]\n")
			r.played(t)
			shows := func(want string) {
				t.Helper()
				if got := strings.TrimLeft(strings.TrimPrefix(r.shows(), " 1"), " "); got != want {
					t.Errorf("%s: at %v the strip shows %q, want %q", c.does, time.Now().UTC(), got, want)
				}
			}
			r.tend()
			r.draw()
			shows(c.from)
			_, before := r.term.last()
			r.passes(c.long)
			shows(c.to)
			if _, frames := r.term.last(); r.woke["due"] != c.due || r.woke["told"] != c.told || c.told == 0 && frames-before != c.due {
				t.Errorf("%s: the client wakes %d times for what is due and %d for what it is told, for %d frames; want %d and %d", c.does, r.woke["due"], r.woke["told"], frames-before, c.due, c.told)
			}
			r.strip.rest()
			time.Sleep(time.Second)
		})
	}
	synctest.Test(t, func(t *testing.T) {
		r := runs(t, 40, "[strip]\nrow = \"tabs\"\nleft = [{ time = \"%T\" }]\n")
		r.message, r.owed = "no", true
		r.passes(time.Hour)
		if got := r.shows(); got != " no" || len(r.woke) > 0 {
			t.Errorf("with no row of its own the strip shows %q, and the client wakes %v", got, r.woke)
		}
	})
}

// commanded is a client in the time there is, with a piece at the strip's left for each script,
// a bar between two of them
func commanded(t *testing.T, scripts ...string) *ran {
	if runtime.GOOS == "windows" {
		t.Skip("no sh to run")
	}
	text := "[strip]\nleft = ["
	for _, script := range scripts {
		text += fmt.Sprintf("{ run = [\"sh\", \"-c\", %q], every = 1 }, { text = \"|\" }, ", script)
	}
	r := runs(t, 200, strings.ReplaceAll(text, "\\x1b", "\\u001b")+"]\n")
	t.Cleanup(r.strip.rest)
	return r
}

// until has the client go on until its strip shows text, for as long as it may take
func (r *ran) until(t *testing.T, text string) {
	t.Helper()
	if !r.goesOn(20*time.Second, func() bool { return strings.HasPrefix(r.shows(), text) }) {
		t.Fatalf("the strip shows %q, want %q", r.shows(), text)
	}
}

// What a program prints is its first line, once that ends or the program does, whatever it goes
// on to print or how it ends, though something it started holds its output open; it runs with no
// terminal and no shell but the one named, its words as they are, and what it says of errors is
// no one's
func TestAProgramsFirstLineIsShown(t *testing.T) {
	defer func(wait time.Duration) { lineWait = wait }(lineWait)
	lineWait = 50 * time.Millisecond
	r := commanded(t, "echo one; echo two", "printf 'no line end'", "echo it fails; exit 3", "echo said >&2", "(sleep 60; echo late) & printf held",
		"tty; test -t 2 || echo so", "read -r line || echo \"nothing to read$line\"", "printf 'some of it'; sleep 0.1; echo ' and the rest'")
	r.until(t, "one|no line end|it fails||held|not a tty|nothing to read|some of it and the rest| 1")
	r = runs(t, 80, "[strip]\nleft = [{ run = [\"printf\", \"%s \", \"$HOME\", \"*\", \"a b\"], every = 60 }]\n")
	t.Cleanup(r.strip.rest)
	r.until(t, "$HOME * a b  1")
}

// A program that never ends is ended past its bound with what it started, whether it prints
// nothing, a line and more, or one line without end, of which no more is read than any strip has
// cells for; and all of them are as the client ends
func TestAProgramThatNeverEndsIsEnded(t *testing.T) {
	defer func(most time.Duration) { runMost = most }(runMost)
	at := time.Now()
	exec.Command("sh", "-c", "sleep 0; echo").Run()
	runMost = max(400*time.Millisecond, 12*time.Since(at)) // or a slow machine ends a program ahead of its first line
	pids := filepath.Join(t.TempDir(), "pids")
	script := func(does string) string { return fmt.Sprintf("echo $$ >> %s; %s", pids, does) }
	r := commanded(t, script("sleep 1000"), script("sleep 1000 & echo $! >> "+pids+"; echo first; while :; do echo more; done"), script("while :; do printf 'xy'; done"))
	r.until(t, "|first|xyxyxy")
	r.until(t, "||| 1")
	r.strip.rest()
	late, held := new(run), exec.Command("sleep", "1000") // one ended before its program was there
	held.SysProcAttr = detached()
	if err := held.Start(); err != nil {
		t.Fatal(err)
	}
	late.end()
	if late.has(held.Process); held.Wait() == nil {
		t.Error("a program of a run ended before it started went on to its end")
	}
	alive := func() (all []string) {
		data, _ := os.ReadFile(pids)
		for _, pid := range strings.Fields(string(data)) {
			if out, _ := exec.Command("ps", "-o", "stat=", "-p", pid).Output(); len(out) > 0 && out[0] != 'Z' {
				all = append(all, pid)
			}
		}
		return all
	}
	for end := time.Now().Add(10 * time.Second); len(alive()) > 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if left := alive(); len(left) > 0 {
		t.Errorf("the programs %v go on", left)
	}
}

// A program's key opens a tab for it in the group shown, which has its name in the settings, and shows
// that where it is there, though another client opened it, and does nothing over it. As the program
// ends the tab shown before comes back; one that does not start is said why; and it stays as the client
// ends. So it is behind the prefix nested and by a chord in the window.
func TestAProgramHasOneTabOfItsNameInTheGroup(t *testing.T) {
	cfg := set(t, "[programs]\nlock = { run = [\"cmatrix\", \"-s\"] }\nnotes = { run = [\"vi\"], place = \"tab\" }\n[bindings]\nlock = \"x\"\nnotes = \"e\"\n[chords]\nlock = \"alt_x\"\nnotes = \"alt_e\"\n")
	for window, keys := range map[bool]map[string]string{false: {"lock": "ctrl_b x", "notes": "ctrl_b e"}, true: {"lock": "alt_x", "notes": "alt_e"}} {
		synctest.Test(t, func(t *testing.T) {
			p := play(cfg, window)
			p.opens(1)
			does := func(what, tabs string, begun int, act func()) {
				t.Helper()
				p.hub.begun = nil
				act()
				p.serve()
				got := ""
				for _, tab := range p.hub.groups[0].tabs {
					if name := cmp.Or(tab.name, "-") + " "; tab.id == p.tab.ID {
						got += "*" + name
					} else {
						got += name
					}
				}
				if strings.TrimSpace(got) != tabs || len(p.hub.begun) != begun {
					t.Errorf("in a window %v, %s: the tabs are %q and %q was started; want %q and %d", window, what, got, p.hub.begun, tabs, begun)
				}
			}
			press := func(names ...string) func() {
				return func() {
					for _, name := range names {
						for _, k := range strings.Fields(keys[name]) {
							p.event(stroke(t, k))
						}
					}
				}
			}
			ends := func(name string) func() {
				_, i := p.hub.tab(func(t *hubTab) bool { return t.name == name })
				id := p.hub.groups[0].tabs[i].focus
				return func() { p.hands(p.hub.ends(0, id)) }
			}
			does("the key twice at once", "- - *lock", 1, press("lock", "lock"))
			if want := [][]string{{"cmatrix", "-s"}}; !reflect.DeepEqual(p.hub.begun, want) {
				t.Errorf("the key started %q, want %q", p.hub.begun, want)
			}
			does("the key over its tab", "- - *lock", 0, press("lock"))
			does("the program's end", "- *-", 0, ends("lock"))
			does("one over another", "- - lock *notes", 2, press("lock", "notes"))
			does("the first shown from the second", "- - *lock notes", 0, press("lock"))
			does("the first's end", "- - *notes", 0, ends("lock"))
			q := newClient(newFake(80, 25), io.Discard, cfg)
			q.keep(arrives(p.hub.tells(0)).(*wire.Tree)) // another client
			q.group = p.group
			q.heed()
			q.launch(&cfg.Programs[1], q.focus)
			if len(q.asks) > 0 {
				t.Error("another client starts one that has its tab shown")
			}
			p.hub.refuses = "exec: \"cmatrix\": executable file not found in $PATH"
			does("one that does not start", "- - *notes", 0, press("lock"))
			if want := "programs.lock.run: " + p.hub.refuses; p.message != want {
				t.Errorf("the strip says %q, want %q", p.message, want)
			}
			p.told = nil
			for _, k := range []string{"ctrl_b", "d"} {
				p.event(stroke(t, k))
			}
			if ms := said(p.client); !p.done || len(ms) > 0 {
				t.Errorf("told to end the client ends %v and sends %v", p.done, ms)
			}
		})
	}
}

// A program that runs in the background is run by each press of its key, its arguments as they
// are, and one that fails or is no file is said why, once, by its name in the settings
func TestAProgramInTheBackgroundIsRunByEachPress(t *testing.T) {
	file := filepath.Join(t.TempDir(), "runs")
	t.Setenv(opensTo, file)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	c, _ := windowed(set(t, fmt.Sprintf("[programs]\nshot = { run = [%[1]q, \"-opens\", \"$HOME\", \"a b\"], place = \"background\" }\n"+
		"fails = { run = [%[1]q, \"-opens\", \"it fails\"], place = \"background\" }\n\"a b\" = { run = [\"/none/there\"], place = \"background\" }\n"+
		"[chords]\nshot = \"alt_s\"\nfails = \"alt_f\"\n\"a b\" = \"alt_n\"\n", self)), 0)
	if ms := pressed(t, c, "alt_s alt_s alt_s"); slices.ContainsFunc(ms, func(m wire.Message) bool { return m.Type() == wire.TypeAttach }) {
		t.Error("the server is asked for a session")
	}
	var ran string
	for range 1000 {
		data, _ := os.ReadFile(file)
		if ran = string(data); strings.Count(ran, "\n") >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if want := strings.Repeat("[\"$HOME\" \"a b\"]\n", 3); ran != want {
		t.Errorf("three presses ran\n%swant\n%s", ran, want)
	}
	for key, want := range map[string]string{"alt_f": "programs.fails.run: exit status 3", "alt_n": `programs."a b".run: fork/exec /none/there: no such file or directory`} {
		pressed(t, c, key)
		select {
		case err := <-c.failed:
			if err.Error() != want {
				t.Errorf("the strip is to say %q, want %q", err, want)
			}
		case <-time.After(10 * time.Second):
			t.Errorf("nothing is said of %s", want)
		}
	}
}

// What a command prints is drawn in the colors and styles it has there, over its piece's own,
// and those over the strip's
func TestACommandsColorsAreKept(t *testing.T) {
	cfg := `[strip]
style = "on #262626"
right = [{ run = ["says", "\u001b[38;5;252;48;5;238m RAM \u001b[0m \u001b[4:3;58;5;1mu"], every = 1, style = "#afd7d7" }]
`
	r := runs(t, 12, cfg)
	r.played(t)
	r.until(t, " 1    RAM  u")
	frame, _ := r.term.last()
	texts, styles := styled(frame[2*12+5:])
	ground, own := color.RGB{R: 0x26, G: 0x26, B: 0x26}, color.RGB{R: 0xaf, G: 0xd7, B: 0xd7}
	want := []terminal.Cell{{Fg: color.RGB{R: 252}, Bg: color.RGB{R: 238}, Attrs: terminal.AttrFg256 | terminal.AttrBg256}, {Fg: own, Bg: ground}, {Fg: own, Bg: ground, Attrs: terminal.AttrUnderlineCurly}}
	if !slices.Equal(texts, []string{" RAM ", " ", "u"}) || !slices.Equal(styles, want) {
		t.Errorf("the strip shows %q in %+v, want %+v", texts, styles, want)
	}
	if plane := r.term.planes[len(r.term.planes)-1]; len(plane) != 3 || len(plane[2]) != 12 || plane[2][11] != (core.Extra{Under: color.RGB{R: 1}, Kind: core.UnderIndex}) {
		t.Errorf("the underline's color is %v", plane)
	}
	r.strip.rest()
}

// A frame in which the strip alone changed, at 240x66: a title set, or the line another run of a
// command printed, three blocks each in colors of its own, beside three commands' and a clock's;
// and that line read, as its run does beside the client
func BenchmarkStrip(b *testing.B) {
	const w, h = 240, 66
	drawn := func(name string, cfg config.Config, change func(c *client, i int)) {
		b.Run(name, func(b *testing.B) {
			term := newFake(w, h)
			term.keep = false
			c := newClient(term, io.Discard, cfg)
			joins(c, 1)
			c.handle(arrives(update(1, 0, w, h-1, make([]core.Cell, w*(h-1)), core.ModeCursorVisible)))
			c.draw()
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				change(c, i)
				c.draw()
				c.out = c.out[:0]
			}
		})
	}
	titles := [...]string{"a title of thirty letters or so", "another title of as many letters"}
	drawn("a title", config.Default(), func(c *client, i int) { c.handle(&wire.Title{Session: 1, Text: titles[i&1]}) })

	var lines [2][]byte
	for i, text := range [...]string{"41", "42"} {
		lines[i] = []byte("\x1b[38;5;252;48;5;238m RAM  7% \x1b[0m \x1b[1;38;5;255;48;5;160m CPU " + text + "% \x1b[0m \x1b[38;5;232;48;5;114m BAT 62% \x1b[0m ")
	}
	cfg := config.Default()
	cfg.Strip.Right = append(slices.Repeat([]config.Piece{{Run: []string{"none"}, Every: time.Hour, Style: config.Plain}}, 4),
		config.Piece{Time: config.Clock{Format: "%F %T"}, Style: config.Plain})
	read := [...][]view.Piece{view.Read(lines[0], view.Bar), view.Read(lines[1], view.Bar)}
	drawn("a command's line", cfg, func(c *client, i int) {
		if parts := c.strip.sides[1]; i == 0 {
			for j := range parts[1:] {
				parts[1+j].shows = read[0]
			}
		}
		c.takes(printed{by: &c.strip.sides[1][0], run: new(run), line: read[i&1]})
	})
	b.Run("that line read", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; b.Loop(); i++ {
			view.Read(lines[i&1], view.Bar)
		}
	})
}
