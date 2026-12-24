//go:build linux || freebsd

package main

import (
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/lixenwraith/color"
	"github.com/lixenwraith/terminal"
	"golang.org/x/term"
)

// workload is what a program writes, made whole before the clock starts. One
// that draws frames, as a full-screen program does, has its terminal raw.
type workload struct {
	name, does string
	make       func(n, cols, rows int) []byte
	raw        bool
}

var workloads = [...]workload{
	{"plain", "lines of words of 1 to 9 letters, 20 to 200 columns", func(n, _, _ int) []byte { return lines(n, false) }, false},
	{"styled", "those lines, a word in six colored", func(n, _, _ int) []byte { return lines(n, true) }, false},
	{"scroll", "a number a line, as seq prints them", func(n, _, _ int) []byte { return numbers(n) }, false},
	{"frames", "plasma as terminal draws it, every cell's colors changing a frame", frames, true},
}

// lines is n bytes of lines as a build or a listing writes them, ended LF for
// the terminal's line discipline to end CR LF
func lines(n int, styled bool) []byte {
	rng := rand.New(rand.NewPCG(7, 7))
	b := make([]byte, 0, n+256)
	for len(b) < n {
		b = append(words(b, rng, 20+rng.IntN(180), styled), '\n')
	}
	return b[:n]
}

// words appends words of 1 to 9 letters, up to the one that reaches column end
func words(b []byte, rng *rand.Rand, end int, styled bool) []byte {
	for col := 0; col < end; {
		k, c := 1+rng.IntN(9), byte('a'+rng.IntN(26))
		colored := styled && rng.IntN(6) == 0
		if colored {
			b = append(b, "\x1b[3"...)
			b = append(b, byte('1'+rng.IntN(6)), 'm')
		}
		for range k {
			b = append(b, c)
		}
		if colored {
			b = append(b, "\x1b[m"...)
		}
		b = append(b, ' ')
		col += k + 1
	}
	return b
}

// numbers is n bytes of lines of a number each, from 1
func numbers(n int) []byte {
	b := make([]byte, 0, n+16)
	for i := 1; len(b) < n; i++ {
		b = append(strconv.AppendInt(b, int64(i), 10), '\n')
	}
	return b[:n]
}

// frames is what terminal writes, at least n bytes, for plasma at cols by rows,
// each frame written out before the next is drawn
func frames(n, cols, rows int) []byte {
	s := &sink{cols: cols, rows: rows, woken: make(chan struct{}, 1)}
	t := terminal.NewWithBackend(s, terminal.ColorModeTrueColor)
	if err := t.Init(); err != nil {
		panic(err)
	}
	wrote := func(writes int) {
		for until := time.Now().Add(5 * time.Second); s.count() == writes || t.Waits(); time.Sleep(10 * time.Microsecond) {
			if time.Now().After(until) {
				panic("terminal wrote no frame")
			}
		}
	}
	wrote(0)
	cells := make([]terminal.Cell, cols*rows)
	for f := 0; s.size() < n; f++ {
		plasma(cells, cols, f)
		writes := s.count()
		t.Flush(cells, cols, rows)
		wrote(writes)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out
}

// plasma changes every cell's colors every frame, as a full-screen effect does
func plasma(cells []terminal.Cell, cols, f int) {
	shades := [...]rune{' ', '░', '▒', '▓'}
	t := float64(f) * 0.1
	for i := range cells {
		x, y := float64(i%cols), float64(i/cols)
		v := (math.Sin(x*0.11+t) + math.Sin(y*0.23-t*1.3) + 2) / 4
		bg := color.RGB{R: uint8(30 + 200*v), G: uint8(40 + 100*(1-v)), B: uint8(80 + 150*v*v)}
		cells[i] = terminal.Cell{Rune: shades[int(v*3.99)], Fg: color.Scale(bg, 1.5), Bg: bg}
	}
}

// sink is a terminal that keeps what is written to it
type sink struct {
	cols, rows int
	mu         sync.Mutex
	out        []byte
	writes     int
	woken      chan struct{}
}

func (s *sink) Init() error                     { return nil }
func (s *sink) Fini()                           {}
func (s *sink) Size() (int, int)                { return s.cols, s.rows }
func (s *sink) SetResizeHandler(func(int, int)) {}

func (s *sink) Write(p []byte) error {
	s.mu.Lock()
	s.out = append(s.out, p...)
	s.writes++
	s.mu.Unlock()
	return nil
}

func (s *sink) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writes
}

func (s *sink) size() int {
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

// The marks a program writes for the screen to find: the end of a workload,
// and each key's echo, a Greek letter a key, which no workload, escape
// sequence or status line holds
const (
	endMark = 'Ω'
	keys    = 24 // a to x, echoed α to ω
)

func echoOf(key byte) rune { return 'α' + rune(key-'a') }

// write is the program a throughput run times: it makes its workload, then
// waits at the run's gate, writes it and the end's mark, and waits at the gate
// again to end, so no terminal drops what it wrote unread
func write(args []string) error {
	fs := flag.NewFlagSet("write", flag.ExitOnError)
	mib := fs.Int("mib", 64, "the workload's size, in MiB")
	fs.Parse(args)
	i := -1
	for k, w := range workloads {
		if w.name == fs.Arg(0) {
			i = k
		}
	}
	if i < 0 {
		return fmt.Errorf("no workload %q", fs.Arg(0))
	}
	w := workloads[i]
	cols, rows, err := term.GetSize(1)
	if err != nil {
		return err
	}
	data := w.make(*mib<<20, cols, rows)
	if w.raw {
		if _, err := term.MakeRaw(0); err != nil {
			return err
		}
	}
	if err := announce("program", len(data)); err != nil {
		return err
	}
	stop := profiled("program")
	defer stop()
	if err := gate(); err != nil {
		return err
	}
	for p := data; len(p) > 0; {
		n := min(len(p), 64<<10)
		if _, err := os.Stdout.Write(p[:n]); err != nil {
			return err
		}
		p = p[n:]
	}
	os.Stdout.WriteString(string(endMark))
	return gate()
}

// echo is the program a key's run and an idle one run: each key a to x it
// reads is echoed as its Greek letter at the screen's top left corner, until
// the run's gate opens
func echo([]string) error {
	if _, err := term.MakeRaw(0); err != nil {
		return err
	}
	if err := announce("program", 0); err != nil {
		return err
	}
	go func() {
		gate()
		os.Exit(0)
	}()
	in, out := make([]byte, 64), make([]byte, 0, 64)
	for {
		n, err := os.Stdin.Read(in)
		if err != nil {
			return err
		}
		out = out[:0]
		for _, b := range in[:n] {
			if b >= 'a' && b < 'a'+keys {
				out = append(append(out, "\x1b[H"...), string(echoOf(b))...)
			}
		}
		os.Stdout.Write(out)
	}
}

// gate waits for the run to open the gate, a FIFO in its directory, once
func gate() error {
	f, err := os.Open(filepath.Join(os.Getenv("BENCH_DIR"), "gate"))
	if err != nil {
		return err
	}
	defer f.Close()
	f.Read(make([]byte, 1))
	return nil
}

// announce tells the run, in the directory BENCH_DIR names, that a process of
// role is up, with its pid and a figure of its own: a program's, the bytes it
// will write
func announce(role string, n int) error {
	return os.WriteFile(filepath.Join(os.Getenv("BENCH_DIR"), role+".pid"), fmt.Appendf(nil, "%d %d\n", os.Getpid(), n), 0o600)
}
