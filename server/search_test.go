//go:build linux || freebsd

package server

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
	"weak"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

func isFound(m wire.Message) bool { _, ok := m.(*wire.Found); return ok }

// found is the answer to q, which has its number
func (c *client) found(q *wire.Search) *wire.Found {
	c.t.Helper()
	c.send(q)
	f := c.until("a search's answer", isFound).(*wire.Found)
	if f.Session != q.Session || f.N != q.N {
		c.t.Errorf("the search %d of session %d is answered as %d of session %d", q.N, q.Session, f.N, f.Session)
	}
	return f
}

// A search is answered by the lines its client has, however many came since and however many
// steps away, and finds none past either end; on the alternate screen it is of that alone,
// and of lines numbered anew since it says so
func TestASearchIsOfTheLinesItsClientHas(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f, line := <-programs, 0
	write := func(n int) {
		var b strings.Builder
		for range n {
			line++
			b.WriteString("line " + strconv.Itoa(line) + "\r\n")
		}
		f.write(b.String())
		a.shows(id, "line "+strconv.Itoa(line))
	}
	write(5 * stepRows)
	st, n := a.states[id], uint32(0) // as the client has them from here on
	search := func(back bool, row, x int, text string) string {
		t.Helper()
		n++
		f := a.found(&wire.Search{Session: id, N: n, Back: back, Lines: st.Lines, From: wire.Spot{Row: row, X: x}, Text: text})
		if !f.Found {
			return "none"
		}
		return fmt.Sprintf("line %d, %d to line %d, %d", int(f.Lines)+f.First.Row+1, f.First.X, int(f.Lines)+f.Last.Row+1, f.Last.X)
	}
	oldest := -int(st.History)
	for _, c := range []struct {
		back   bool
		row, x int
		text   string
		want   string
	}{
		{true, 4, 20, "LINE 7", "none"}, {true, 4, 20, "line 7", "line 799, 0 to line 799, 5"}, {true, 4, 20, "E 1280", "none"},
		{true, 4, 20, "e 1280", "line 1280, 3 to line 1280, 8"}, {true, oldest, 0, "line", "none"}, {true, oldest, 1, "line", "line 1, 0 to line 1, 3"},
		{false, oldest, -1, "line", "line 1, 0 to line 1, 3"}, {false, oldest, 0, "line", "line 2, 0 to line 2, 3"},
		{false, oldest - 9, 3, "1000", "line 1000, 5 to line 1000, 8"}, {false, 3, 0, "line", "none"}, {false, 90, 0, "line", "none"},
	} {
		if got := search(c.back, c.row, c.x, c.text); got != c.want {
			t.Errorf("%q, back %v, from row %d, %d: %s, want %s", c.text, c.back, c.row, c.x, got, c.want)
		}
	}
	write(3) // which the client's rows do not count
	if got := search(true, 3, 0, "line"); got != "line 1279, 0 to line 1279, 3" {
		t.Errorf("before what was row 3, line 1280: %s, want line 1279", got)
	}
	f.write("\x1b[?1049h\x1b[Halone")
	if in, above := search(true, 9, 0, "alone"), search(true, 9, 0, "line"); in == "none" || above != "none" {
		t.Errorf("on the alternate screen: what it shows is found on %s, and the main one's text on %s", in, above)
	}
	f.write("\x1b[?1049l")
	a.send(key(id, terminal.KeyRune, 'x'))
	a.send(&wire.Resize{Session: id, Cols: 30, Rows: 5})
	if f := a.found(&wire.Search{Session: id, N: 99, Back: true, Lines: st.Lines, From: wire.Spot{Row: 4}, Text: "line"}); f.Found || f.Lines < 1<<32 {
		t.Errorf("lines numbered anew since: %+v", f)
	}
}

// A shell's mark is found from where the client has it, back and forth, as a search's match is, with
// a D's status; none past either end, none of the main screen from the alternate one, and none of
// lines numbered anew since
func TestAMarkIsFoundAsASearchFinds(t *testing.T) {
	start, programs := fakes(1)
	a := dial(t, serve(t, config.Default(), start), true)
	id := a.attach(0, 20, 5)
	f := <-programs
	command := func(n int) {
		f.write(fmt.Sprintf("\x1b]133;D;%d\a\x1b]133;A\a$ \x1b]133;B\ac%d\r\n\x1b]133;C\aline\r\nline\r\n", n, n))
		a.shows(id, "c"+strconv.Itoa(n))
	}
	for n := range 100 {
		command(n)
	}
	st, n := a.states[id], uint32(0) // as the client has them from here on: the cursor's row is line 300
	find := func(kind uint8, back bool, row, x int) string {
		t.Helper()
		n++
		a.send(&wire.Mark{Session: id, N: n, Kind: kind, Back: back, Lines: st.Lines, From: wire.Spot{Row: row, X: x}})
		f := a.until("a mark's answer", isFound).(*wire.Found)
		if f.Session != id || f.N != n || f.Last != f.First {
			t.Errorf("mark %d is answered by %+v", n, f)
		}
		if !f.Found {
			return "none"
		}
		return fmt.Sprintf("line %d, %d, status %d", int(f.Lines)+f.First.Row, f.First.X, f.Status)
	}
	oldest := -int(st.History)
	for _, c := range []struct {
		kind   uint8
		back   bool
		row, x int
		want   string
	}{
		{core.MarkPrompt, true, 4, 0, "line 297, 0, status -1"}, {core.MarkPrompt, true, 1, 0, "line 294, 0, status -1"}, {core.MarkPrompt, true, 1, 1, "line 297, 0, status -1"},
		{core.MarkLine, true, 4, 0, "line 297, 2, status -1"}, {core.MarkEnd, true, 1, 0, "line 294, 0, status 98"}, {core.MarkOutput, false, oldest, 0, "line 1, 0, status -1"},
		{core.MarkEnd, false, oldest, -1, "line 0, 0, status 0"}, {core.MarkEnd, false, oldest, 0, "line 3, 0, status 1"}, {core.MarkEnd, true, oldest, 0, "none"},
		{core.MarkOutput, false, 2, 0, "none"}, {core.MarkOutput, false, 2, -1, "line 298, 0, status -1"}, {9, true, 4, 0, "none"},
		{core.MarkPrompt, true, 1<<31 - 1, 0, "line 297, 0, status -1"}, {core.MarkPrompt, false, -1 << 31, 0, "line 0, 0, status -1"},
	} {
		if got := find(c.kind, c.back, c.row, c.x); got != c.want {
			t.Errorf("mark %d, back %v, from row %d, %d: %s, want %s", c.kind, c.back, c.row, c.x, got, c.want)
		}
	}
	command(100) // which the client's rows do not count
	if got := find(core.MarkPrompt, false, 1, 0); got != "line 300, 0, status -1" {
		t.Errorf("behind the last prompt the client had is %s", got)
	}
	f.write("\x1b[?1049h\x1b[2;3H\x1b]133;A\aalone")
	if in, above, below := find(core.MarkPrompt, true, 9, 0), find(core.MarkEnd, true, 9, 0), find(core.MarkPrompt, false, oldest, 0); in == "none" || above != "none" || below != in {
		t.Errorf("on the alternate screen its mark is found on %s and %s, and the main one's on %s", in, below, above)
	}
	f.write("\x1b[?1049l")
	a.send(key(id, terminal.KeyRune, 'x'))
	a.send(&wire.Resize{Session: id, Cols: 30, Rows: 5})
	if got := find(core.MarkPrompt, true, 4, 0); got != "none" {
		t.Errorf("of lines numbered anew since: %s", got)
	}
	for _, m := range []wire.Message{&wire.Mark{Session: 9}, &wire.Look{Session: 9}} {
		a.send(m)
		if e := a.until("a refusal", func(m wire.Message) bool { _, ok := m.(*wire.Error); return ok }).(*wire.Error); e.Text != "no session 9" {
			t.Errorf("%T of no session is answered %q", m, e.Text)
		}
	}
}

// stepped is a core a search, or a look for a cell, reads as a test lets it: each step says it reads,
// its session held, and waits to go on
type stepped struct {
	core.Core
	reads, goes chan struct{}
	most        int // the most rows that one was to read
}

// step has a step of so many rows wait: an update reads a row at a time
func (s *stepped) step(rows int) {
	if s.most = max(s.most, rows); rows > 1 {
		s.reads <- struct{}{}
		<-s.goes
	}
}

func (s *stepped) Rows(dst []core.Cell, y, n int) {
	s.step(n)
	s.Core.Rows(dst, y, n)
}

func (s *stepped) Where(lines uint64, y, x, rows int) (core.Place, uint8) {
	s.step(rows)
	return s.Core.Where(lines, y, x, rows)
}

// steps has session ss read as a test lets it
func steps(ss *session) *stepped {
	k := &stepped{reads: make(chan struct{}), goes: make(chan struct{})}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	k.Core, ss.core = ss.core, k
	return k
}

// longer is how long the n-th step in turn holds its session where another waits for that: twice as long
// as the one before, so that few go by before that has it, however slow the machine
func longer(n int) time.Duration { return time.Millisecond << min(n, 10) }

// goOn lets the step held go, and those after it, each held as long as holds has it, until c looks for
// nothing any more, and counts them
func (s *stepped) goOn(c *conn, holds func(n int) time.Duration) (n int) {
	for s.goes <- struct{}{}; ; {
		select {
		case <-s.reads:
			time.Sleep(holds(n))
			n++
			s.goes <- struct{}{}
		case <-time.After(time.Millisecond):
			c.mu.Lock()
			over := !c.searching
			c.mu.Unlock()
			if over {
				return n
			}
		}
	}
}

// held is a server whose session 1, attached by a, holds lines for 40 steps, which a search
// reads as k lets it: the first of those that a, whose connection is c, asked for is read, and a is owed nothing
func held(t *testing.T) (a *client, c *conn, s *server, f *fake, k *stepped) {
	t.Helper()
	start, programs := fakes(1)
	path := serve(t, config.Config{History: 10_000}, start, func(made *server) { s = made })
	a = dial(t, path, true)
	a.attach(0, 20, 5)
	f = <-programs
	f.write(strings.Repeat("a line\r\n", 5000))
	f.write(strings.Repeat("a line\r\n", 5500) + "the last")
	a.shows(1, "the last")
	a.list() // and has its acks taken
	s.mu.Lock()
	for c = range s.conns {
	}
	s.mu.Unlock()
	k = steps(s.session(1))
	a.ask(1, "none")
	<-k.reads
	return a, c, s, f, k
}

// ask has the server take the search n, which finds nothing where it has a text
func (c *client) ask(n uint32, text string) {
	c.t.Helper()
	c.send(&wire.Search{Session: 1, N: n, Back: true, Lines: c.states[1].Lines, From: wire.Spot{Row: 4, X: 20}, Text: text})
	c.send(&wire.Fetch{Session: 9})
	c.until("a refusal", func(m wire.Message) bool { _, ok := m.(*wire.Error); return ok })
}

// A text said to be an expression is looked for as one, in whole lines wherever they wrap, both ways, and the answer
// says so; one that is none is refused by an answer that says why, and one that is too large, and the client goes on.
// A line too long to be read as one is read in parts, which is told, and a plain text is told of as it was
func TestAnExpressionIsAnsweredAsOne(t *testing.T) {
	start, programs := fakes(1)
	a := dial(t, serve(t, config.Config{History: 20_000}, start), true)
	id := a.attach(0, 20, 5)
	f, n := <-programs, uint32(0)
	ask := func(back, expr bool, text string) string {
		t.Helper()
		n++
		q := &wire.Search{Session: id, N: n, Back: back, Expr: expr, Lines: a.states[id].Lines, From: wire.Spot{Row: 4, X: 20}, Text: text}
		if !back {
			q.From = wire.Spot{Row: -20_000, X: -1}
		}
		f := a.found(q)
		if f.Expr != expr || f.Status != -1 || !expr && (f.Cut || f.Why != "") {
			t.Errorf("%q, an expression: %v, is answered %+v", text, expr, f)
		}
		cut := ""
		if f.Cut {
			cut = ", a line in parts"
		}
		if !f.Found {
			return f.Why + cut
		}
		return fmt.Sprintf("%d,%d to %d,%d%s", int(f.Lines)+f.First.Row, f.First.X, int(f.Lines)+f.Last.Row, f.Last.X, cut)
	}
	f.write("one Error: 12 of a line\r\ntwo error: 7 of another\r\nand cafe\u0301\r\nend")
	a.shows(id, "end")
	for _, c := range []struct {
		back, expr bool
		text, want string
	}{
		{false, true, `error: \d+ of a line$`, "0,4 to 1,2"}, {false, true, `error: \d+ OF a`, ""}, {true, true, `^\w+ error: \d of.*r$`, "2,0 to 3,2"}, {true, true, `line$|\d`, "2,11 to 2,11"},
		{true, true, `caf\x{e9}`, "4,4 to 4,7"}, {true, true, `\bcaf[é]$`, "4,4 to 4,7"}, {false, true, "x*", ""}, {false, true, "a(b", "missing closing ): `a(b`"},
		{true, true, "(abc){900}", "too large an expression"}, {true, true, "end", "5,0 to 5,2"}, {true, false, `d+`, ""}, {true, false, "err", "2,4 to 2,6"},
	} {
		if got := ask(c.back, c.expr, c.text); got != c.want {
			t.Errorf("%q, back %v, an expression: %v: %q, want %q", c.text, c.back, c.expr, got, c.want)
		}
	}
	f.write("\r\n" + strings.Repeat("0123456789", 5_000))
	f.write(strings.Repeat("0123456789", 5_000) + "\r\nlast")
	a.shows(id, "last")
	if one, other, none := ask(true, true, "0123456789$"), ask(true, true, "^0"), ask(true, true, "l.st"); !strings.HasSuffix(one, "a line in parts") || !strings.HasSuffix(other, "a line in parts") || none != "5006,0 to 5006,3" {
		t.Errorf("of a line of 100,000 cells: %q and %q, and beneath it %q", one, other, none)
	}
}

// A search has the runes of each cluster its session made, one made since the last among
// them: a letter is found with its mark typed and without, and not with another
func TestASearchHasTheRunesOfTheClusters(t *testing.T) {
	start, programs := fakes(1)
	path := serve(t, config.Default(), start)
	a := dial(t, path, true)
	id := a.attach(0, 20, 5)
	f, n := <-programs, uint32(0)
	finds := func(text string, want wire.Spot, cells int) {
		t.Helper()
		n++
		st := a.states[id]
		f := a.found(&wire.Search{Session: id, N: n, Lines: st.Lines, From: wire.Spot{Row: 0, X: -1}, Text: text})
		if f.Found != (cells > 0) || f.Found && (f.First != want || f.Last != wire.Spot{Row: want.Row, X: want.X + cells - 1}) {
			t.Errorf("%+q is found %v from %+v to %+v; want %d cells from %+v", text, f.Found, f.First, f.Last, cells, want)
		}
	}
	f.write("a cafe\u0301 in\r\nend")
	a.shows(id, "end")
	finds("cafe i", wire.Spot{Row: 0, X: 2}, 6)
	finds("cafe\u0301 i", wire.Spot{Row: 0, X: 2}, 6)
	finds("cafe\u0300 i", wire.Spot{}, 0)
	f.write(" \U0001f469\u200d\U0001f680 here")
	a.shows(id, "here")
	finds("d \U0001f469\u200d\U0001f680 h", wire.Spot{Row: 1, X: 2}, 6)
}

// A client's search ends at the step it is in, unanswered, as it asks for another, for none,
// or leaves the session; the other goes on alone
func TestANewerSearchEndsTheOlder(t *testing.T) {
	const whole = 40
	none := func(int) time.Duration { return 0 }
	for _, c := range []struct {
		name  string
		ends  func(a *client, c *conn)
		steps int
		want  []uint32 // the searches answered
	}{
		{"another", func(a *client, _ *conn) { a.ask(2, "none"); a.ask(3, "none") }, whole, []uint32{3}},
		{"of no text", func(a *client, _ *conn) { a.ask(2, "") }, 0, nil},
		{"a detach", func(a *client, c *conn) { // which waits for the session once the search has ended
			a.send(&wire.Detach{Session: 1})
			within(t, "the search goes on", func() bool { return c.asked.Load() == nil })
		}, 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			a, of, _, _, k := held(t)
			c.ends(a, of)
			steps, answered := k.goOn(of, none), []uint32(nil)
			for m := a.next(50 * time.Millisecond); m != nil; m = a.next(50 * time.Millisecond) {
				if f, ok := m.(*wire.Found); ok {
					answered = append(answered, f.N)
				}
			}
			if steps != c.steps || !slices.Equal(answered, c.want) {
				t.Errorf("after the step it was in %d are read, and the searches %v answered; want %d, and %v", steps, answered, c.steps, c.want)
			}
		})
	}
}

// A search outlives neither its session, once that is let go, nor its client: it ends, no
// goroutine is left of it, and nothing holds the session
func TestASearchOutlivesNeitherItsSessionNorItsClient(t *testing.T) {
	for name, ends := range map[string]func(a *client, f *fake){
		"the session": func(a *client, f *fake) { f.Close() },
		"the client":  func(a *client, f *fake) { a.nc.Close() },
	} {
		t.Run(name, func(t *testing.T) {
			a, c, s, f, k := held(t)
			kept, before := weak.Make(s.session(1)), runtime.NumGoroutine()-1 // with no search
			ends(a, f)
			if steps := k.goOn(c, longer); steps > 20 {
				t.Errorf("%d steps are read after the end", steps)
			}
			for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before-2; time.Sleep(time.Millisecond) { // the session's two or the client's go
				if time.Now().After(end) {
					t.Fatalf("%d goroutines are left of %d, two of which end", runtime.NumGoroutine(), before)
				}
			}
			for end := time.Now().Add(5 * time.Second); s.session(1) == nil && kept.Value() != nil; runtime.GC() {
				a.next(time.Millisecond) // the session's end, which it is told
				if time.Now().After(end) {
					t.Fatal("the session that ended is held")
				}
			}
		})
	}
}

// written is a core whose session is fed as each step reads its rows, where it is on, and when
// each did
type written struct {
	core.Core
	ss   *session
	on   bool
	read []time.Time
}

func (w *written) Rows(dst []core.Cell, y, n int) {
	if w.Core.Rows(dst, y, n); w.on {
		w.ss.fed.Add(1)
	}
	w.read = append(w.read, time.Now())
}

// While its program writes a session is left alone between a client's steps, of one search
// or of the next, and while it does not one follows another
func TestASearchRestsWhileItsProgramWrites(t *testing.T) {
	for writes, rest := range map[bool]time.Duration{false: 0, true: stepRest} {
		synctest.Test(t, func(t *testing.T) {
			k := vt.New(8, 4, 20*stepRows)
			k.Feed([]byte(strings.Repeat("a line\r\n", 3*stepRows)))
			ss := &session{}
			w := &written{Core: k, ss: ss, on: writes}
			ss.core = w
			ss.fed.Add(1)
			ss.collect()
			c := &conn{s: newServer(config.Default(), nil, nil), nc: new(net.UnixConn), views: map[uint32]*view{1: {ss: ss}}, pace: pace{fed: 1}} // which takes no answer
			for n := range uint32(3) {
				c.look(&wire.Search{Session: 1, N: n + 1, Back: true, Lines: ss.state.Lines, From: wire.Spot{Row: 4}, Text: "none"})
				for c.asked.Load() != nil {
					time.Sleep(time.Microsecond)
				}
			}
			ss.mu.Lock()
			steps := w.read
			ss.mu.Unlock()
			for i := 1; i < len(steps); i++ {
				if took := steps[i].Sub(steps[i-1]); took < rest || took > rest+10*time.Microsecond {
					t.Errorf("a program that writes %v: %v from step %d to the next, want %v", writes, took, i, rest)
				}
			}
			if len(steps) < 9 {
				t.Errorf("three searches take %d steps", len(steps))
			}
		})
	}
}

// A client is told where a new width took each cell it asks of, each by its number and once: the row
// there reads on from that cell as it did, though the program wrote on. A cell there never was is
// answered as not known.
func TestAClientIsToldWhereANewWidthTookACell(t *testing.T) {
	start, programs := fakes(1)
	a := dial(t, serve(t, config.Default(), start), true)
	id := a.attach(0, 40, 6)
	f, rng := <-programs, rand.New(rand.NewPCG(8, 8))
	for i := range 60 {
		var b []byte
		for range 50 {
			b = fmt.Appendf(b, "%d:%s\r\n", i, strings.Repeat(string(rune('a'+rng.IntN(26)))+strconv.Itoa(rng.IntN(1e6))+"漢", rng.IntN(9)))
		}
		f.write(string(b))
	}
	f.write("last")
	a.shows(id, "last")
	rows := func(row, n int) *wire.Rows {
		a.send(&wire.History{Session: id, Row: row, N: n})
		return a.until("rows", func(m wire.Message) bool { _, ok := m.(*wire.Rows); return ok }).(*wire.Rows)
	}
	was, before := a.states[id], rows(-3000, 3000)
	a.send(&wire.Resize{Session: id, Cols: 27, Rows: 9})
	a.until("the new width", func(wire.Message) bool { return a.states[id].Cols == 27 })
	f.write("\r\nmore\r\nof it")
	asked := map[uint32]wire.Spot{}
	for n := uint32(1); n <= 200; n++ {
		at := wire.Spot{Row: before.Row + rng.IntN(before.N()), X: rng.IntN(20)}
		if before.Cells[(at.Row-before.Row)*40+at.X].Rune == 0 {
			continue
		}
		asked[n] = at
		a.send(&wire.Where{Session: id, N: n, Lines: was.Lines, At: at})
	}
	var told []*wire.Found
	for range asked {
		told = append(told, a.until("a cell's place", isFound).(*wire.Found))
	}
	for _, w := range told {
		at, ok := asked[w.N]
		if delete(asked, w.N); !ok || !w.Found || w.First != w.Last || w.Session != id {
			t.Fatalf("asked for %v the client is told %+v", at, w)
		}
		text := func(r *wire.Rows, at wire.Spot) (s string) {
			for _, c := range r.Cells[(at.Row-r.Row)*r.Cols:][at.X:r.Cols] {
				if c.Attrs&terminal.AttrSpacer == 0 {
					s += string(max(c.Rune, ' '))
				}
			}
			return strings.TrimRight(s, " ")
		}
		now := rows(w.First.Row-int(a.states[id].Lines-w.Lines), 2)
		one, two := text(before, at), text(now, wire.Spot{Row: now.Row, X: w.First.X})
		if n := min(len(one), len(two)); one[:n] != two[:n] || n == 0 {
			t.Errorf("the cell at %v, of %q, is told at %v, where %q is", at, one, w.First, two)
		}
	}
	for range 3 {
		a.send(&wire.Where{Session: id, N: 1000, Lines: was.Lines - 1<<40, At: wire.Spot{}})
		if w := a.until("no place", isFound).(*wire.Found); w.Found || w.N != 1000 {
			t.Errorf("a cell there never was is told as %+v", w)
		}
	}
	a.send(&wire.Where{Session: 9, N: 1})
	if e, ok := a.next(10 * time.Second).(*wire.Error); !ok || e.Text != "no session 9" {
		t.Errorf("a cell of no session is answered %+v", e)
	}
}

// A search of a million lines holds no session, nor does a cell looked for among as many: no step reads
// more than it may, each line that the program writes while one holds the session is shown before a few more
// have gone by, all are there after it, and it ends
func TestASearchOfAMillionLinesHoldsNoSession(t *testing.T) {
	t.Run("a text", func(t *testing.T) { holdsNone(t, stepRows, false, wire.Search{Text: "none"}) })
	t.Run("a text of its lines", func(t *testing.T) { holdsNone(t, stepRows, false, wire.Search{Text: strings.Repeat("line", 256)}) })
	t.Run("an expression", func(t *testing.T) { holdsNone(t, stepRows/2, false, wire.Search{Text: "none$", Expr: true}) })
	t.Run("one as dear as is taken", func(t *testing.T) { // of which a row takes 0.2 ms: another ends it
		holdsNone(t, stepRows/2, false, wire.Search{Text: "(?:(a|l|i)*(n|e| )*){1,180}z", Expr: true})
	})
	t.Run("a cell of another width", func(t *testing.T) { holdsNone(t, 2*stepRows, true, wire.Search{}) })
}

func holdsNone(t *testing.T, most int, cell bool, q wire.Search) {
	const lines, writes, waits = 1_000_000, 50, 12
	start, programs := fakes(1)
	cfg := config.Default()
	cfg.History = lines
	var s *server
	path := serve(t, cfg, start, func(made *server) { s = made })
	a, b := dial(t, path, true), dial(t, path, true)
	id := a.attach(0, 10, 5)
	f, ss := <-programs, s.session(id)
	ss.mu.Lock()
	for some := []byte(strings.Repeat("a line\r\n", 1000)); ss.core.State().Lines < lines; {
		ss.core.Feed(some)
	}
	ss.collect()
	ss.mu.Unlock()
	a.shows(id, "a line")
	was := a.states[id]
	if cell {
		a.send(&wire.Resize{Session: id, Cols: 9, Rows: 5})
		a.until("the new width", func(wire.Message) bool { return a.states[id].Cols == 9 })
	}
	k := steps(ss)
	if cell {
		b.send(&wire.Where{Session: id, N: 1, Lines: was.Lines, At: wire.Spot{Row: -900_000, X: 3}})
	} else {
		q.Session, q.N, q.Back, q.Lines, q.From.Row = id, 1, true, was.Lines, 4
		b.send(&q)
	}
	ended := make(chan wire.Message, 1)
	go func() { ended <- b.next(time.Minute) }()
	var went atomic.Int32 // the steps since a line was written
	written, over := make(chan struct{}), make(chan wire.Message)
	go func() {
		for {
			select {
			case <-k.reads:
				if n := went.Add(1); n > 0 {
					time.Sleep(longer(int(n)))
				}
				k.goes <- struct{}{}
			case <-written:
				went.Store(math.MinInt32) // none waits any more
				written = nil
			case m := <-ended:
				over <- m
				return
			}
		}
	}()
	for n := 1; n <= writes; n++ {
		went.Store(0)
		f.write(strconv.Itoa(n) + ".\r\n")
		a.shows(id, strconv.Itoa(n)+".")
		if by := went.Load(); by > waits {
			t.Errorf("line %d is shown once %d steps have gone by, want %d at most", n, by, waits)
		}
	}
	select {
	case m := <-over:
		t.Fatalf("it ends by %+v as %d lines are written", m, writes)
	case written <- struct{}{}:
	}
	if q.N = 1; strings.Contains(q.Text, "{") {
		q = wire.Search{Session: id, N: 2, Back: true, Expr: true, Lines: was.Lines, Text: "none$"}
		b.send(&q)
	}
	answer, ok := (<-over).(*wire.Found)
	if !ok || answer.Found != cell || answer.N != q.N || answer.Expr != q.Expr || answer.Why != "" || cell && (answer.First.X != 3 || answer.First.Row != -900_000-writes) {
		t.Errorf("%d lines later it is told %+v", writes, answer)
	}
	ss.mu.Lock()
	ss.core = k.Core
	ss.mu.Unlock()
	if k.most > most {
		t.Errorf("a step reads %d rows, want %d at most", k.most, most)
	}
	a.send(&wire.History{Session: id, Row: 4 - writes, N: writes})
	r := a.until("the lines written", func(m wire.Message) bool { _, ok := m.(*wire.Rows); return ok }).(*wire.Rows)
	for y := range r.N() {
		if got, want := row(r.Cells[y*r.Cols:(y+1)*r.Cols]), strconv.Itoa(y+1)+"."; got != want {
			t.Fatalf("line %d written reads %q", y+1, got)
		}
	}
}

// row is the text of a row's cells, its blanks at the end cut
func row(cells []core.Cell) string {
	var b strings.Builder
	for _, c := range cells {
		b.WriteRune(max(c.Rune, ' '))
	}
	return strings.TrimRight(b.String(), " ")
}
