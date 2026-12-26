package client

import (
	"bytes"
	"errors"
	"iter"
	"math"
	"os"
	"os/exec"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/view"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/toml"
)

// The bounds of a run of a command of the strip's: how long it may go on, the bytes of its first
// line that are read, and how long that is waited for before its program's own end is too
var (
	runMost   = 10 * time.Second
	lineBytes = 64 << 10
	lineWait  = time.Second
)

// run is a command of the strip's as it runs
type run struct {
	over    atomic.Bool // its program ended
	mu      sync.Mutex
	program *os.Process // while there is one
	ended   bool        // it was ended, past its bound or with the strip's row
}

// printed is what a run comes to: its first line, in pieces, why its program did not start, or
// that it went past its bound
type printed struct {
	by   *part
	run  *run
	line []view.Piece
	err  error
	late bool
}

// start has p's command run, and told to the client what it prints
func (st *strip) start(p *part) {
	r := new(run)
	p.run = r
	bound := time.AfterFunc(runMost, func() {
		r.end()
		st.prints <- printed{by: p, run: r, late: true}
	})
	go func() {
		st.execute(p.Run, r, func(line []byte, err error) {
			if m := (printed{by: p, run: r, line: view.Read(line, p.style), err: err}); !r.isEnded() {
				st.prints <- m
			}
		})
		bound.Stop()
		r.over.Store(true)
	}()
}

// execute runs a command in a session of its own, with no terminal, to its end. It tells its
// first line as that ends, or as the program does, and reads no more.
func execute(argv []string, r *run, tell func(line []byte, err error)) {
	out, in, err := os.Pipe()
	if err != nil {
		tell(nil, err)
		return
	}
	defer out.Close()
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.SysProcAttr = in, detached()
	err = cmd.Start()
	in.Close()
	if err != nil {
		tell(nil, err)
		return
	}
	r.has(cmd.Process)
	wait := sync.OnceFunc(func() {
		cmd.Wait()
		r.has(nil)
	})
	tell(first(out, wait), nil)
	wait()
}

// first is what comes out of a program up to the end of its first line, or up to the program's
// own, which wait waits for: what it started may hold its output open for longer
func first(out *os.File, wait func()) []byte {
	line, waits := make([]byte, 0, 4096), false
	out.SetReadDeadline(time.Now().Add(lineWait))
	for len(line) < lineBytes {
		line = slices.Grow(line, 1)
		at := len(line)
		n, err := out.Read(line[at:min(cap(line), lineBytes)])
		line = line[:at+n]
		if i := bytes.IndexByte(line[at:], '\n'); i >= 0 {
			return line[:at+i]
		}
		switch {
		case errors.Is(err, os.ErrDeadlineExceeded) && !waits:
			waits = true
			out.SetReadDeadline(time.Time{})
			go func() { // a wait takes a thread, which most runs have ended without
				wait()
				out.SetReadDeadline(time.Now().Add(10 * time.Millisecond)) // all it printed is there to be read
			}()
		case err != nil:
			return line
		}
	}
	return line
}

// has takes r's program as it starts, and nil as it ended. One of a run ended since is ended.
func (r *run) has(program *os.Process) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.program = program; r.ended && program != nil {
		kill(program)
	}
}

// end ends r's program and what that started
func (r *run) end() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.ended = true; r.program != nil {
		kill(r.program)
	}
}

func (r *run) isEnded() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.ended
}

// ofProgram leads what the strip says of one of the settings' programs, by its name there
func ofProgram(name string) string { return toml.Key{"programs", name, "run"}.String() + ": " }

// launch runs one of the settings' programs over s: with no terminal, as often as its key is
// pressed, or in a tab, of which it has one: that is shown over s where it is there, and waited
// for where it is on its way
func (c *client) launch(s *session, p *config.Program) {
	switch i := slices.IndexFunc(c.sessions, func(s *session) bool { return s.program == p.Name }); {
	case !p.Tab:
		c.spawn(p.Run, ofProgram(p.Name))
	case i >= 0 && i != c.current:
		c.lift(c.sessions[i])
		c.sessions[i].over = s.id
		c.show(i)
	case i < 0 && !slices.ContainsFunc(c.joins, func(j join) bool { return j.program == p.Name }):
		c.attach(0, p.Run)
		j := &c.joins[len(c.joins)-1]
		j.program, j.over = p.Name, s.id
	}
}

// lift has the tabs opened over s be over what that was opened over
func (c *client) lift(s *session) {
	for _, t := range c.sessions {
		if t.over == s.id {
			t.over = s.over
		}
	}
}

// spawn runs a program in a session of its own with no terminal, and has the strip say why it
// failed, behind what leads that
func (c *client) spawn(argv []string, leads string) {
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.SysProcAttr = detached()
	go func() {
		if err := cmd.Run(); err != nil {
			select {
			case c.failed <- errors.New(leads + err.Error()):
			default: // one is on its way to the strip
			}
		}
	}()
}

// endPrograms ends, as the client does, the programs that have a tab, and those whose tab is on
// its way: only the answer says which session one is, which the server would keep for good
func (c *client) endPrograms(msgs <-chan wire.Message, handled chan<- struct{}) {
	for _, s := range c.sessions {
		if s.program != "" {
			c.put(&wire.Kill{Session: s.id})
		}
	}
	for late := time.After(answerWait); slices.ContainsFunc(c.joins, func(j join) bool { return j.program != "" }); {
		select {
		case m, ok := <-msgs:
			switch m := m.(type) {
			case *wire.Attached:
				if c.joined().program != "" {
					c.put(&wire.Kill{Session: m.Session})
				}
			case *wire.Error:
				c.joined()
			}
			if !ok {
				return
			}
			handled <- struct{}{}
		case <-late:
			return
		}
	}
	c.write()
}

// timed are the strip's pieces that go by the clock, its commands and its clocks
func (st *strip) timed() iter.Seq[*part] {
	return func(yield func(*part) bool) {
		for _, side := range st.sides {
			for i := range side {
				if side[i].isTimed() && !yield(&side[i]) {
					return
				}
			}
		}
	}
}

// tend has the strip's commands run and its clocks go while it has a row of its own, from as soon
// as it has one, and neither while it has none
func (c *client) tend() {
	st, on := &c.strip, len(c.sessions) > 0 && !c.bare(len(c.sessions))
	switch {
	case on == st.on:
	case on:
		st.on = true
		c.tick()
	default:
		st.rest()
		c.lay()
	}
}

// rest ends the runs out, and has no command's piece nor clock's show anything
func (st *strip) rest() {
	st.on = false
	st.due.Stop()
	for p := range st.timed() {
		if p.shows, p.due = nil, (time.Time{}); p.run != nil {
			p.run.end()
		}
	}
}

// isTimed reports whether p goes by the clock
func (p *part) isTimed() bool { return p.Run != nil || p.Time.Format != "" }

// isDue reports whether p's command is to be run, or its clock's text another, and when that is
// next: a command at the whole multiples of its time. As the machine's clock is set back both are.
func (p *part) isDue(now time.Time) bool {
	if now.Before(p.due) && !now.Before(p.was) {
		return false
	}
	p.was = now.Round(0)
	if p.Run != nil {
		p.due = now.Truncate(p.Every).Add(p.Every)
	} else if p.due = p.Time.Next(now); p.due.IsZero() {
		p.due = now.AddDate(100, 0, 0) // its text is the same for ever
	}
	return true
}

// tick starts the commands that are due and have no run out and reads the clocks that are, and
// has itself called as the next is: all that are due at once take one wake-up
func (c *client) tick() {
	st, now, next := &c.strip, time.Now(), time.Duration(math.MaxInt64)
	for p := range st.timed() {
		if p.isDue(now) {
			switch {
			case p.Run == nil:
				p.shows, c.owed = []view.Piece{{Text: p.Time.At(now), Style: p.style}}, true
				c.lay()
			case p.run == nil || p.run.over.Load():
				st.start(p)
			}
		}
		next = min(next, p.due.Sub(now))
	}
	if next < math.MaxInt64 {
		st.due.Reset(next)
	}
}

// takes has a command's piece show what its run came to, nothing where that went past its bound,
// and says once why a command did not start
func (c *client) takes(m printed) {
	p := m.by
	if m.run.isEnded() && !m.late {
		return // it was as that was on its way
	}
	if m.err != nil && !p.said {
		p.said, c.message, c.owed = true, p.key+".run: "+m.err.Error(), true
	}
	if !slices.Equal(p.shows, m.line) {
		p.shows, c.owed = m.line, true
		c.lay()
	}
}
