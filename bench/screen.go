//go:build linux || freebsd

package main

import (
	"sync/atomic"
	"time"

	"github.com/lixenwraith/alterm/pty"
)

// screen is the terminal a row is nested in: a pseudo-terminal whose master it
// reads, counting what it is sent and dropping it. It answers as a terminal
// that takes every byte at once: a status, the device's attributes, a cursor
// with no REP behind it. It counts the frames terminal ends, synchronized
// updates, and hands on the marks programs write.
type screen struct {
	p      *pty.PTY
	bytes  atomic.Int64
	reads  atomic.Int64
	frames atomic.Int64
	last   atomic.Int64 // when the last read returned, in nanoseconds of the clock below
	marks  chan mark
	done   chan struct{} // the terminal was let go: the row ended

	// the reader's: the sequence or the rune a read cut
	state  uint8
	params []byte
	lead   byte
}

// mark is a rune a program wrote as a mark, and when the read that held it returned
type mark struct {
	r  rune
	at time.Time
}

var epoch = time.Now()

// answers are what a terminal says to the requests its programs make of it,
// by the request's parameters and final byte
var answers = map[string]string{
	"5n": "\x1b[0n",      // a status: well
	"c":  "\x1b[?62;22c", // the device's attributes: a VT220 with color
	"6n": "\x1b[1;2R",    // the cursor, one past the space terminal's REP probe wrote: no REP
}

const (
	ground = iota
	escape
	csi
)

func newScreen(argv []string, dir string, cols, rows int) (*screen, error) {
	p, err := pty.Start(argv, dir, cols, rows)
	if err != nil {
		return nil, err
	}
	s := &screen{p: p, marks: make(chan mark, 1024), done: make(chan struct{}), params: make([]byte, 0, 16)}
	s.last.Store(int64(time.Since(epoch)))
	go s.read()
	return s, nil
}

func (s *screen) read() {
	defer close(s.done)
	buf := make([]byte, 64<<10)
	for {
		n, err := s.p.Read(buf)
		now := time.Now()
		s.last.Store(int64(now.Sub(epoch)))
		s.bytes.Add(int64(n))
		s.reads.Add(1)
		s.scan(buf[:n], now)
		if err != nil {
			return
		}
	}
}

// scan follows the sequences and the two-byte runes in p
func (s *screen) scan(p []byte, now time.Time) {
	for _, b := range p {
		switch {
		case s.lead != 0:
			if r := rune(s.lead&0x1f)<<6 | rune(b&0x3f); b&0xc0 == 0x80 && (r == endMark || r >= 'α' && r < 'α'+keys) {
				select {
				case s.marks <- mark{r, now}:
				default:
				}
			}
			s.lead = 0
		case s.state == ground:
			if b == 0x1b {
				s.state = escape
			} else if b == 0xce || b == 0xcf {
				s.lead = b
			}
		case s.state == escape:
			s.state, s.params = ground, s.params[:0]
			if b == '[' {
				s.state = csi
			}
		case b >= 0x20 && b < 0x40:
			if len(s.params) < cap(s.params) {
				s.params = append(s.params, b)
			}
		default:
			s.state = ground
			if b < 0x40 || b > 0x7e {
				break
			}
			s.params = append(s.params, b)
			if string(s.params) == "?2026l" {
				s.frames.Add(1)
			} else if a, ok := answers[string(s.params)]; ok {
				s.p.Write([]byte(a))
			}
		}
	}
}

// quiet waits until up returns true and the screen has been sent nothing for d
func (s *screen) quiet(d time.Duration, up func() bool) bool {
	for until := time.Now().Add(20 * time.Second); time.Now().Before(until); time.Sleep(10 * time.Millisecond) {
		if time.Since(epoch.Add(time.Duration(s.last.Load()))) > d && up() {
			return true
		}
	}
	return false
}

// await is the time the screen was sent r, after the marks before it
func (s *screen) await(r rune, wait time.Duration) (time.Time, bool) {
	deadline := time.After(wait)
	for {
		select {
		case m := <-s.marks:
			if m.r == r {
				return m.at, true
			}
		case <-deadline:
			return time.Time{}, false
		case <-s.done:
			return time.Time{}, false
		}
	}
}

// drop forgets the marks sent so far
func (s *screen) drop() {
	for {
		select {
		case <-s.marks:
		default:
			return
		}
	}
}
