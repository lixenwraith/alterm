//go:build linux || freebsd

package server

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/core/vt"
	lines "github.com/lixenwraith/alterm/view"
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
// them in: to a match in the line furthest off, and to none; and how long a step holds the
// session, the median of all and the longest
func BenchmarkSearch(b *testing.B) {
	const most, cols = 1_000_000, 80
	rng, some := rand.New(rand.NewPCG(7, 7)), []byte(nil)
	for range 1000 {
		row := []byte(nil)
		for len(row) < cols {
			row = append(row, strings.Repeat(string(rune('a'+rng.IntN(26))), 1+rng.IntN(9))+" "...)
		}
		some = append(append(some, row[:cols-1]...), "z\r\n"...)
	}
	k := &timed{Core: vt.New(cols, 24, most)}
	ss := &session{core: k}
	k.Feed([]byte("the oldest line\r\n"))
	for range (most + 22) / 1000 {
		k.Feed(some)
	}
	k.Feed([]byte("\x1b[H\x1b[J" + strings.Repeat("\r\n", 23) + "the newest line"))
	ss.collect()
	st := ss.state
	for _, c := range []struct {
		name, text string
		back       bool
	}{{"back to the oldest line", "oldest line", true}, {"back to none", "no line", true}, {"forth to the newest line", "newest line", false}} {
		b.Run(c.name, func(b *testing.B) {
			var cells []core.Cell
			var wraps []uint64
			k.held = k.held[:0]
			b.ReportAllocs()
			for b.Loop() {
				from := lines.Spot{Line: int64(st.Rows)}
				if !c.back {
					from.Line = -int64(st.History)
				}
				var f *wire.Found
				q, s := &wire.Search{Lines: st.Lines}, lines.NewSearch(c.text, from, c.back)
				for f == nil {
					f, cells, wraps = ss.step(q, s, cells, wraps)
				}
				if f.Found != (c.text != "no line") {
					b.Fatalf("%q is found: %v", c.text, f.Found)
				}
			}
			slices.Sort(k.held)
			b.ReportMetric(float64(st.History+st.Rows)*float64(b.N)/b.Elapsed().Seconds()/1e6, "Mrows/s")
			b.ReportMetric(float64(k.held[len(k.held)/2].Nanoseconds())/1e3, "held-us")
			b.ReportMetric(float64(k.held[len(k.held)-1].Nanoseconds())/1e3, "held-us-max")
		})
	}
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
		s := newServer(config.Default(), nil) // no socket: its sessions are opened here
		b.SetBytes(int64(len(data)))
		for b.Loop() {
			ss, err := s.open(&wire.Attach{Cols: 240, Rows: 66, Argv: argv})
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
