package vt

import (
	"bytes"
	"math"
	"math/rand/v2"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
)

// A common window, the history a shell keeps, and the bytes a text workload holds
const benchCols, benchRows, benchHistory, benchBytes = 120, 40, 10000, 4 << 20

// Feed's throughput, a workload fed 64 KiB at a time and its damage taken after
// each, as a server reads a program and sends an update, on a core warmed by one
// pass: lines of words as cat shows them, plain, styled as ls and compilers color
// them, and past ASCII; plain ones with a shell's marks every twenty; and what terminal writes
// for full-screen programs
func BenchmarkFeed(b *testing.B) {
	for _, w := range []struct {
		name string
		in   func() []byte
	}{
		{"plain", func() []byte { return lines(benchBytes, false, plainWords) }},
		{"styled", func() []byte { return lines(benchBytes, true, plainWords) }},
		{"utf8", func() []byte { return lines(benchBytes, false, utf8Words) }},
		{"marked", func() []byte { return prompts(lines(benchBytes, false, plainWords)) }},
		{"frames-plasma", func() []byte { return frames(benchBytes, plasma) }},
		{"frames-scroll", func() []byte { return frames(benchBytes/4, scroll) }},
	} {
		b.Run(w.name, func(b *testing.B) {
			in := w.in()
			v := New(benchCols, benchRows, benchHistory)
			var dirty []uint64
			feed := func() {
				for p := in; len(p) > 0; {
					n := min(len(p), 64<<10)
					v.Feed(p[:n])
					dirty, _ = v.Damage(dirty)
					p = p[n:]
				}
			}
			feed()
			b.SetBytes(int64(len(in)))
			b.ReportAllocs()
			for b.Loop() {
				feed()
			}
		})
	}
}

// A reflow's time: a screen of 240 by 66 and a full history of 10,000 lines of
// words, styled as ls and compilers color them, made 120 columns wide and 240
// again, a reflow each
func BenchmarkReflow(b *testing.B) {
	v := New(240, 66, benchHistory)
	for v.State().History < benchHistory {
		v.Feed(lines(benchBytes, true, plainWords))
	}
	cols := 120
	b.ReportAllocs()
	for b.Loop() {
		v.Resize(cols, 66)
		cols = 360 - cols
	}
}

// A core saved, and one made of that: a screen of 240 by 66 and a full history of 10,000
// lines of words, plain, styled as ls and compilers color them, and past ASCII
func BenchmarkSave(b *testing.B) {
	for name, in := range map[string][]byte{"plain": lines(benchBytes, false, plainWords), "styled": lines(benchBytes, true, plainWords),
		"utf8": lines(benchBytes, false, utf8Words)} {
		v := New(240, 66, benchHistory)
		for v.State().History < benchHistory {
			v.Feed(in)
		}
		var saved [][]byte
		size := 0
		for p := []byte{0}; len(p) > 0; saved = append(saved, p) {
			p = v.Save(nil, len(saved))
			size += len(p)
		}
		b.Run(name+"/save", func(b *testing.B) {
			var p []byte
			for b.Loop() {
				for n := range saved {
					p = v.Save(p[:0], n)
				}
			}
			b.ReportMetric(float64(size)/1e6, "MB")
		})
		b.Run(name+"/load", func(b *testing.B) {
			for b.Loop() {
				w := New(1, 1, 0)
				for _, p := range saved {
					if !w.Load(p) {
						b.Fatal("the core saved is refused")
					}
				}
			}
		})
	}
}

var (
	plainWords = []string{"the", "quick", "brown", "fox", "func", "return", "err", "!=", "nil", "{", "}", "if", "for",
		"range", "INFO", "2026-12-21T08:32:20Z", "core/vt/vt.go:142:", "0x7f3a2c", "connection", "established", "--",
		"a", "of", "to", "and", "value", "unexpected", "token", "=>", "[]byte", "(42)", "#", "src/main.rs", "ok"}
	utf8Words = []string{"привет", "мир", "λόγος", "καλημέρα", "naïve", "café", "€42", "日本語", "漢字", "テスト",
		"한국어", "─┼─", "│", "😀", "🚀", "straße", "Ωmega", "ação", "中文字", "the", "and", "to", "ok", "…"}
	styles = []string{"\x1b[1m", "\x1b[31m", "\x1b[1;32m", "\x1b[34m", "\x1b[38;5;208m", "\x1b[38;2;250;120;30m",
		"\x1b[48;5;236m", "\x1b[4m", "\x1b[7m", "\x1b[1;4;35m", "\x1b[38;5;75;48;5;234m", "\x1b[2;3m"}
)

// lines is at least n bytes of lines of up to 16 words, ended CR LF as a line
// discipline ends them; styled colors a word in three and ends a line in four
// with EL, as grep and git do
func lines(n int, styled bool, words []string) []byte {
	r := rand.New(rand.NewPCG(1, 2))
	b := make([]byte, 0, n+256)
	for len(b) < n {
		for k := r.IntN(17); k > 0; k-- {
			w := words[r.IntN(len(words))]
			if styled && r.IntN(3) == 0 {
				b = append(append(append(b, styles[r.IntN(len(styles))]...), w...), "\x1b[0m"...)
			} else {
				b = append(b, w...)
			}
			b = append(b, ' ')
		}
		if styled && r.IntN(4) == 0 {
			b = append(b, "\x1b[K"...)
		}
		b = append(b, '\r', '\n')
	}
	return b
}

// prompts puts a prompt, a command line and their marks ahead of every twentieth line of in
func prompts(in []byte) (b []byte) {
	for i, line := range bytes.SplitAfter(in, []byte{'\n'}) {
		if i%20 == 0 {
			b = append(b, "\x1b]133;D;0\a\x1b]133;A\a$ \x1b]133;B\als\r\n\x1b]133;C\a"...)
		}
		b = append(b, line...)
	}
	return b
}

// frames is what terminal writes, at least n bytes, for the frames scene draws
// one after another, each changing a cell and so written out before the next
func frames(n int, scene func(cells []terminal.Cell, f int)) []byte {
	s := &sink{woken: make(chan struct{}, 1)}
	term := terminal.NewWithBackend(s, terminal.ColorModeTrueColor)
	if err := term.Init(); err != nil {
		panic(err)
	}
	idle := func(writes uint64) {
		for until := time.Now().Add(5 * time.Second); s.writes.Load() == writes || term.Waits(); runtime.Gosched() {
			if time.Now().After(until) {
				panic("terminal wrote no frame")
			}
		}
	}
	idle(0)
	cells := make([]terminal.Cell, benchCols*benchRows)
	for f := 0; s.len() < n; f++ {
		scene(cells, f)
		writes := s.writes.Load()
		term.Flush(cells, benchCols, benchRows)
		idle(writes)
	}
	term.Fini()
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out
}

// plasma changes every cell's colors every frame, as a full-screen effect does
func plasma(cells []terminal.Cell, f int) {
	shades := [...]rune{' ', '░', '▒', '▓'}
	t := float64(f) * 0.1
	for i := range cells {
		x, y := float64(i%benchCols), float64(i/benchCols)
		v := (math.Sin(x*0.11+t) + math.Sin(y*0.23-t*1.3) + 2) / 4
		bg := color.RGB{R: uint8(30 + 200*v), G: uint8(40 + 100*(1-v)), B: uint8(80 + 150*v*v)}
		cells[i] = terminal.Cell{Rune: shades[int(v*3.99)], Fg: color.Scale(bg, 1.5), Bg: bg}
	}
}

// page is a pager's text: a row of it comes again only len(page) rows on, as
// the step it takes a row is prime to its length
const page = "a pager shows a file a screen at a time and an editor moves its text up as the cursor goes down; "

// scroll moves a page of text up three rows a frame, a word in five bold and
// colored, over a status line that counts the rows, as a pager or an editor does
func scroll(cells []terminal.Cell, f int) {
	for y := range benchRows - 1 {
		line := 3*f + y
		for x := range benchCols {
			c := terminal.Cell{Rune: rune(page[(line*7+x)%len(page)]), Attrs: terminal.AttrFgDefault | terminal.AttrBgDefault}
			if (x/6+line)%5 == 0 {
				c.Fg, c.Attrs = color.RGB{R: 4}, terminal.AttrFg256|terminal.AttrBgDefault|terminal.AttrBold
			}
			cells[y*benchCols+x] = c
		}
	}
	status := strconv.AppendInt([]byte(" -- rows "), int64(3*f), 10)
	for x := range benchCols {
		c := terminal.Cell{Rune: ' ', Fg: color.RGB{R: 230, G: 230, B: 230}, Bg: color.RGB{R: 40, G: 60, B: 110}}
		if x < len(status) {
			c.Rune = rune(status[x])
		}
		cells[(benchRows-1)*benchCols+x] = c
	}
}

// sink is a terminal that keeps what is written to it
type sink struct {
	mu     sync.Mutex
	out    []byte
	writes atomic.Uint64
	woken  chan struct{}
}

func (s *sink) Init() error                     { return nil }
func (s *sink) Fini()                           {}
func (s *sink) Size() (int, int)                { return benchCols, benchRows }
func (s *sink) SetResizeHandler(func(int, int)) {}

func (s *sink) Write(p []byte) error {
	s.mu.Lock()
	s.out = append(s.out, p...)
	s.mu.Unlock()
	s.writes.Add(1)
	return nil
}

func (s *sink) len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.out)
}

func (s *sink) Read(wait time.Duration) ([]byte, error) {
	var passed <-chan time.Time
	if wait >= 0 {
		passed = time.After(wait)
	}
	select {
	case <-s.woken:
	case <-passed:
	}
	return nil, nil
}

func (s *sink) Wake() {
	select {
	case s.woken <- struct{}{}:
	default:
	}
}
