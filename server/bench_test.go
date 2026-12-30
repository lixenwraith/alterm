//go:build linux || freebsd

package server

import (
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	"github.com/lixenwraith/alterm/wire"
)

// text is n bytes of lines as a build or a listing writes them: words of the
// length text has, some colored, to a line's end at 20 to 200 columns
func text(n int) []byte {
	rng := rand.New(rand.NewPCG(7, 7))
	var b strings.Builder
	for b.Len() < n {
		for line := 0; line < 20+rng.IntN(180); {
			word := strings.Repeat(string(rune('a'+rng.IntN(26))), 1+rng.IntN(9))
			if rng.IntN(6) == 0 {
				word = fmt.Sprintf("\x1b[3%dm%s\x1b[m", 1+rng.IntN(6), word)
			}
			b.WriteString(word + " ")
			line += len(word) + 1
		}
		b.WriteString("\r\n")
	}
	return []byte(b.String()[:n])
}

// An update's making at 240x66, from what its client is owed to its frame: one
// row changed, every row, a scroll of one line
func BenchmarkUpdate(b *testing.B) {
	for _, c := range []struct {
		name string
		owe  func(v *view)
	}{
		{"row", func(v *view) { v.dirty[0] |= 1 << 33 }},
		{"screen", func(v *view) { v.dirty = all(v.dirty, 66) }},
		{"scroll", func(v *view) { v.scrolled, v.dirty[1] = 1, 1<<(65-64) }},
	} {
		b.Run(c.name, func(b *testing.B) {
			ss := &session{core: vt.New(240, 66, 1000)}
			ss.u.Row, ss.u.Extra = ss.rowAt, ss.extraAt
			ss.core.Feed(text(240 * 66))
			ss.collect()
			v := &view{ss: ss, dirty: make([]uint64, 2)}
			var frame []byte
			b.ReportAllocs()
			for b.Loop() {
				c.owe(v)
				ss.mu.Lock()
				v.waiting = false
				frame = ss.update(v, frame[:0])
				ss.mu.Unlock()
			}
			b.ReportMetric(float64(len(frame)), "bytes/update")
		})
	}
}

// timed is a core that keeps how long each step of a search read it, its session held
type timed struct {
	core.Core
	began time.Time
	held  []time.Duration
}

func (t *timed) Rows(dst []core.Cell, y, n int) {
	t.began = time.Now()
	t.Core.Rows(dst, y, n)
}

func (t *timed) Wraps(dst []uint64, y, n int) []uint64 {
	dst = t.Core.Wraps(dst, y, n)
	t.held = append(t.held, time.Since(t.began))
	return dst
}

// A search of a million lines of 80 columns, words of 1 to 9 letters, in the steps it reads
// them in: to a match in the line furthest off, and to none; and the same of words that begin
// with a marked letter, one of the text's marked too; and each of an expression. How long a step holds the
// session, the median of all and the longest
func BenchmarkSearch(b *testing.B) {
	const most, cols = 1_000_000, 80
	for _, marked := range []bool{false, true} {
		mark, of := "", ""
		if marked {
			mark, of = "\u0301", ", marked"
		}
		rng, some := rand.New(rand.NewPCG(7, 7)), []byte(nil)
		for range 1000 {
			row := []byte(nil)
			for len(row) < cols {
				row = append(row, strings.Repeat(string(rune('a'+rng.IntN(26))), 1+rng.IntN(9))+" "...)
			}
			for i, letter := range row[:cols-1] {
				if some = append(some, letter); letter != ' ' && (i == 0 || row[i-1] == ' ') {
					some = append(some, mark...)
				}
			}
			some = append(some, "z\r\n"...)
		}
		k := &timed{Core: vt.New(cols, 24, most)}
		ss := &session{core: k}
		k.Feed([]byte("the o" + mark + "ldest line\r\n"))
		for range (most + 22) / 1000 {
			k.Feed(some)
		}
		k.Feed([]byte("\x1b[H\x1b[J" + strings.Repeat("\r\n", 23) + "the n" + mark + "ewest line"))
		ss.collect()
		st := ss.state
		for _, c := range []struct {
			name, text string
			back, expr bool
		}{{"back to the oldest line", "o" + mark + "ldest line", true, false}, {"back to none", "no" + mark + " line", true, false}, {"forth to the newest line", "n" + mark + "ewest line", false, false},
			{"an expression, back to none", "no" + mark + " +line", true, true}, {"an expression, forth to the newest line", "n" + mark + "ewest +line$", false, true}} {
			b.Run(c.name+of, func(b *testing.B) {
				k.held = k.held[:0]
				b.ReportAllocs()
				for b.Loop() {
					from := int(st.Rows)
					if !c.back {
						from = -int(st.History)
					}
					var f *wire.Found
					s, _ := newSeeker(&wire.Search{Back: c.back, Expr: c.expr, Lines: st.Lines, From: wire.Spot{Row: from}, Text: c.text})
					for f == nil {
						f = ss.step(s)
					}
					if f.Found == strings.HasSuffix(c.name, "to none") {
						b.Fatalf("%q is found: %v", c.text, f.Found)
					}
				}
				slices.Sort(k.held)
				held := func(at int) float64 { return float64(k.held[at].Nanoseconds()) / 1e3 }
				b.ReportMetric(float64(st.History+st.Rows)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mrows/s")
				b.ReportMetric(held(len(k.held)/2), "held-us")
				b.ReportMetric(held(len(k.held)*999/1000), "held-us-p99.9")
				b.ReportMetric(held(len(k.held)-1), "held-us-max")
			})
		}
	}
}

// How fast a session of a million lines is fed, 64 KiB of a screen drawn over at a time as fast as it takes
// them, with no one reading its lines, while a cell of another width is looked for among all of them, one
// after another, and while a text is
func BenchmarkFedMeanwhile(b *testing.B) {
	const most, cols = 1_000_000, 80
	ss := &session{core: vt.New(cols, 24, most)}
	for some := []byte(strings.Repeat(strings.Repeat("word ", 9)+"\r\n", 1000)); ss.core.State().Lines < most; {
		ss.core.Feed(some)
	}
	var widths []uint64 // of each numbering, that a look at one be no help to the next
	for i := range 40 {
		widths = append(widths, ss.core.State().Lines)
		ss.core.Resize(cols+1+i, 24)
	}
	ss.collect()
	frame := []byte(strings.Repeat("\x1b[H"+strings.Repeat(strings.Repeat("plain text ", 7)+"\r\n", 23), 40))[:64<<10]
	n := 0
	for _, c := range []struct {
		name string
		step func() bool // and whether it is done
	}{{"no one reading", nil}, {"a cell looked for", func() bool {
		f, _ := ss.locate(&wire.Where{Lines: widths[n%len(widths)], At: wire.Spot{Row: 100 - most}})
		return f != nil
	}}, {"a text looked for", nil}} {
		if c.name == "a text looked for" {
			s, _ := newSeeker(&wire.Search{Back: true, Lines: ss.state.Lines, Text: "none"})
			c.step = func() bool {
				if ss.step(s) != nil {
					s, _ = newSeeker(&wire.Search{Back: true, Lines: ss.state.Lines, Text: "none"})
					return true
				}
				return false
			}
		}
		b.Run(c.name, func(b *testing.B) {
			stop, stopped := make(chan struct{}), make(chan int)
			go func() {
				var p pace
				steps, from := 0, n
				for ; c.step != nil; steps++ {
					select {
					case <-stop:
						if n-from > len(widths) {
							b.Error("a width is looked for twice")
						}
						stopped <- steps
						return
					default:
						p.rest(ss)
						if c.step() {
							n++
						}
						p.stepped(ss.fed.Load())
					}
				}
				<-stop
				stopped <- 0
			}()
			b.SetBytes(int64(len(frame)))
			for b.Loop() {
				ss.mu.Lock()
				ss.fed.Add(1)
				ss.core.Feed(frame)
				ss.collect()
				ss.mu.Unlock()
			}
			took := b.Elapsed()
			close(stop)
			b.ReportMetric(float64(<-stopped)/took.Seconds(), "steps/s")
		})
	}
}

// Where a cell a million rows back is, at another width: plain lines, a row each at both, and ones that
// wrap over two; and how long a step holds the session
func BenchmarkWhere(b *testing.B) {
	const most, cols = 1_000_000, 80
	for name, text := range map[string]string{"a row each": strings.Repeat("word ", 9), "two rows each": strings.Repeat("word ", 27)} {
		ss := &session{core: vt.New(cols, 24, most)}
		for some := []byte(strings.Repeat(text+"\r\n", 1000)); ss.core.State().Lines < most; {
			ss.core.Feed(some)
		}
		ss.collect()
		var held []time.Duration
		looks := func() (steps int) {
			m := &wire.Where{Lines: ss.state.Lines, At: wire.Spot{Row: 100 - int(ss.state.History)}}
			ss.mu.Lock()
			ss.core.Resize(cols+61-int(ss.state.Cols)+cols, 24)
			ss.collect()
			ss.mu.Unlock()
			for f := (*wire.Found)(nil); f == nil; steps++ {
				at := time.Now()
				f, _ = ss.locate(m)
				held = append(held, time.Since(at))
			}
			return steps
		}
		b.Run(name, func(b *testing.B) {
			held = held[:0]
			var took time.Duration
			for b.Loop() {
				n := len(held)
				looks()
				for _, d := range held[n:] {
					took += d
				}
			}
			slices.Sort(held)
			us := func(at int) float64 { return float64(held[at].Nanoseconds()) / 1e3 }
			b.ReportMetric(took.Seconds()*1e3/float64(b.N), "ms/cell")
			b.ReportMetric(us(len(held)/2), "held-us")
			b.ReportMetric(us(len(held)*999/1000), "held-us-p99.9")
			b.ReportMetric(us(len(held)-1), "held-us-max")
		})
	}
}

// The collection that hands memory back, with thirty sessions of 100,000 lines of text held and
// one that let go of as many: its time, and the longest that one of the thirty waits meanwhile
// for a line to be fed, beside the longest in the same time with none
func BenchmarkHandBack(b *testing.B) {
	lines, all := text(12<<20), make([]*session, 31)
	for i := range all {
		all[i] = &session{core: vt.New(161, 50, 100_000), looks: true} // for no timer to look at it
		if all[i].feed(lines); all[i].state.History != 100_000 {
			b.Fatalf("%d lines are held", all[i].state.History)
		}
	}
	longest := func(meanwhile func()) (most time.Duration) {
		done := make(chan struct{})
		go func() {
			meanwhile()
			close(done)
		}()
		for {
			select {
			case <-done:
				return most
			default:
				at := time.Now()
				all[0].feed([]byte("a line\r\n"))
				most = max(most, time.Since(at))
			}
		}
	}
	var with, without time.Duration
	for b.Loop() {
		b.StopTimer()
		all[30].feed(lines)
		all[30].feed([]byte("\x1b[3J"))
		at := time.Now()
		b.StartTimer()
		with += longest(debug.FreeOSMemory)
		b.StopTimer()
		took := time.Since(at)
		without += longest(func() { time.Sleep(took) })
		b.StartTimer()
	}
	b.ReportMetric(float64(with.Nanoseconds())/1e3/float64(b.N), "longest-us")
	b.ReportMetric(float64(without.Nanoseconds())/1e3/float64(b.N), "longest-us-without")
}

// What thirty sessions of 100,000 lines of text cost to be kept, and to be brought back as shells,
// with none of their lines and with so many of each: the time, the bytes written, and what the
// process holds more at its peak; and what one that is fed 4 KiB at a time has of that, and waits
// for a read to be fed, the 99th of a hundred, while its last 10,000 are kept over and over
func BenchmarkShelf(b *testing.B) {
	data := text(12 << 20)
	s := newServer(config.Default(), nil, nil)
	for id := range uint32(30) {
		ss := s.newSession(nil, vt.New(161, 50, 100_000), nil)
		ss.prog = &fake{ended: make(chan struct{})}
		ss.runs(id+1, []string{"/bin/sh"}, "/usr/lib")
		ss.core.Feed(data)
		ss.collect()
		s.tree.plant(id+1, wire.Place{Name: fmt.Sprint(id % 4)})
		s.sessions[id+1], s.last = ss, id+1
	}
	for _, lines := range []int{0, 1000, 10_000, 100_000} {
		k := &shelf{s: s, dir: b.TempDir(), lines: lines}
		save := func() {
			k.last = nil
			for _, ss := range s.sessions {
				ss.line = ^uint64(0)
			}
			k.save(false)
		}
		b.Run(fmt.Sprintf("kept/%d", lines), func(b *testing.B) {
			debug.FreeOSMemory()
			before, stop, most := resident(b), make(chan struct{}), make(chan int)
			go func() {
				peak := 0
				for {
					select {
					case <-stop:
						most <- peak
						return
					case <-time.After(time.Millisecond):
						peak = max(peak, resident(b))
					}
				}
			}()
			for b.Loop() {
				save()
			}
			close(stop)
			size := 0
			files, _ := os.ReadDir(k.dir)
			for _, f := range files {
				st, _ := f.Info()
				size += int(st.Size())
			}
			b.ReportMetric(float64(size)/1e6, "MB")
			b.ReportMetric(float64(<-most-before)/(1<<20), "MiB-peak")
		})
		b.Run(fmt.Sprintf("back/%d", lines), func(b *testing.B) {
			for b.Loop() {
				b.StopTimer()
				cfg := config.Default()
				cfg.Shell, cfg.Restore.History = "/bin/sh", lines
				of := newServer(cfg, nil, nil)
				is := &shelf{s: of, dir: k.dir, lines: lines}
				b.StartTimer()
				run, _ := is.bring()
				for _, f := range run {
					f()
				}
				b.StopTimer()
				if len(run) != 30 {
					b.Fatalf("%d sessions are back: %+v", len(run), of.says)
				}
				of.mu.Lock()
				all := slices.Collect(maps.Values(of.sessions))
				of.mu.Unlock()
				for _, ss := range all {
					ss.prog.Close()
					<-ss.done
				}
				os.Rename(filepath.Join(k.dir, keptWas), filepath.Join(k.dir, keptNow))
				b.StartTimer()
			}
		})
	}
	for _, kept := range []bool{false, true} {
		b.Run(fmt.Sprintf("fed/kept=%v", kept), func(b *testing.B) {
			ss, stop, done := s.sessions[1], make(chan struct{}), make(chan struct{})
			go func() {
				defer close(done)
				for w := (&scribe{}); kept; w.lines(ss, 10_000, false) {
					select {
					case <-stop:
						return
					default:
					}
				}
			}()
			b.SetBytes(4096)
			var took []time.Duration
			at := 0
			for b.Loop() {
				began := time.Now()
				ss.mu.Lock()
				ss.fed.Add(1)
				ss.core.Feed(data[at : at+4096])
				ss.collect()
				ss.mu.Unlock()
				took, at = append(took, time.Since(began)), (at+4096)%(8<<20)
			}
			close(stop)
			<-done
			slices.Sort(took)
			b.ReportMetric(float64(took[len(took)*99/100].Nanoseconds())/1e3, "us-p99")
			b.ReportMetric(float64(took[len(took)-1].Nanoseconds())/1e3, "us-most")
		})
	}
}

// resident is the bytes of memory this process holds, 0 where the system does not say as Linux does
func resident(b *testing.B) int {
	var all, held int
	text, _ := os.ReadFile("/proc/self/statm")
	fmt.Sscan(string(text), &all, &held)
	return held * os.Getpagesize()
}

// A session's throughput from its pseudo-terminal's read to its core: a program
// writes 16 MiB of text at 240x66, read and fed to its end, with no client
// attached and with one that acknowledges each update as it comes
func BenchmarkThroughput(b *testing.B) {
	file := filepath.Join(b.TempDir(), "text")
	data := text(16 << 20)
	if err := os.WriteFile(file, data, 0o600); err != nil {
		b.Fatal(err)
	}
	argv := []string{"cat", file}
	b.Run("unattached", func(b *testing.B) {
		s := newServer(config.Default(), nil, nil) // no socket: its sessions are opened here
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			ss, err := s.open(&wire.Attach{Cols: 240, Rows: 66, Argv: argv}, nil)
			if err != nil {
				b.Fatal(err)
			}
			ss.run()
			<-ss.done
		}
	})
	b.Run("attached", func(b *testing.B) {
		path := serve(b, config.Default(), nil)
		a := dial(b, path, true)
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			a.attach(0, 240, 66, argv...)
			a.until("its end", func(m wire.Message) bool { _, ok := m.(*wire.Exited); return ok })
		}
	})
}
