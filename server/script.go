//go:build linux || freebsd

package server

import (
	"bytes"
	"fmt"
	"time"

	"github.com/lixenwraith/alterm/pty"
	"github.com/lixenwraith/alterm/wire"
	"github.com/lixenwraith/terminal"
)

// nobody is who typed last in a tab that a script made or changed and in which no client did: the
// first client that shows it gives it its sizes
var nobody = new(conn)

// typedMost is how long what a script types waits for a program that has taken nothing, with
// inputMax ahead of it: less than a command waits for its answer
const typedMost = 3 * time.Second

// start starts a session that no client asked to see, and answers with its number
func (c *conn) start(m *wire.Start) {
	put := c.s.tree.plant
	if m.Stay {
		put = c.s.tree.sow
	}
	ss, err := c.s.begin(&m.Attach, nobody, put)
	if err != nil {
		c.send(&wire.Error{Text: err.Error(), N: m.N})
		return
	}
	ss.mu.Lock()
	at := wire.Attached{Session: ss.id, Cols: int(ss.state.Cols), Rows: int(ss.state.Rows)}
	ss.run()
	ss.mu.Unlock()
	c.send(&at)
	c.s.mu.Lock()
	c.owed(m.N)
	c.s.mu.Unlock()
}

// sized gives the session a size that a script says, while no client typed in its tab
func (ss *session) sized(cols, rows int) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.srv.mu.Lock()
	_, tb := ss.srv.tree.pane(ss.id)
	free := tb != nil && (tb.typist == nil || tb.typist == nobody)
	ss.srv.mu.Unlock()
	if v := (&view{}); free {
		v.cols, v.rows = clamp(cols, rows)
		ss.fit(v)
	}
}

// typed gives a session's program what a script types there, whole or not at all: it waits for that
// to take what is ahead. n is the frame's bytes, which a hold has read again once it is over.
func (c *conn) typed(m *wire.Typed, n int) {
	c.s.mu.Lock()
	ss := c.s.sessions[m.Session]
	c.s.mu.Unlock()
	if ss == nil {
		c.lacks(m.Session)
		return
	}
	if asksEditor(&m.Event) && !ss.edits() {
		return
	}
	enc := ss.encoded(&m.Event, append(c.enc[:0], m.Text...))
	if c.enc = enc; cap(enc) > readSize {
		c.enc = nil
	}
	if len(enc) == 0 {
		return
	}
	ss.again.Store(false)
	if bytes.ContainsAny(enc, "\r\n") {
		ss.lined.Store(ss.fed.Load() + 1)
	}
	for end := time.Now().Add(typedMost); !ss.queue(enc); time.Sleep(againStep) {
		select {
		case <-ss.done:
			c.lacks(m.Session)
			return
		default:
		}
		if c.s.gate.shut.Load() {
			c.at -= n
			return
		}
		if time.Now().After(end) {
			c.send(&wire.Error{Text: fmt.Sprintf("the program in session %d takes no input", m.Session)})
			return
		}
	}
}

// asksEditor is whether ev is one of the four chords that doc/shell.md has a shell's editor answer
func asksEditor(ev *terminal.Event) bool {
	return ev.Type == terminal.EventKey && ev.Key >= terminal.KeyF9 && ev.Key <= terminal.KeyF12 && ev.Modifiers == terminal.ModCtrl|terminal.ModAlt|terminal.ModShift
}

// edits is whether an editor may have the session's terminal, by the kernel's word: one that gives whole lines has none. A
// client hears late of a line that was entered, and what it asks then would show among what the command prints, or be read by it.
func (ss *session) edits() bool {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	ss.inputs()
	return ss.tty == pty.InputRaw
}

// alike types what a client typed in session id in the other panes of its tab, where the tab has it
// so, each by the modes of its own program. The pointer and the focus are the one pane's.
func (s *server) alike(id uint32, ev *terminal.Event) {
	if ev.Type != terminal.EventKey && ev.Type != terminal.EventPaste {
		return
	}
	var all []*session
	s.mu.Lock()
	if _, tb := s.tree.pane(id); tb != nil && tb.sync {
		for _, of := range tb.panes() {
			if ss := s.sessions[of]; ss != nil && of != id {
				all = append(all, ss)
			}
		}
	}
	s.mu.Unlock()
	for _, ss := range all {
		if enc := ss.encoded(ev, nil); len(enc) > 0 {
			ss.again.Store(false)
			ss.queue(enc)
		}
	}
}

// resync has the tree tell of each pane whether what is typed in its tab is typed there, now that
// the tree changed; under mu
func (s *server) resync() {
	on := false
	s.tree.tab(func(tb *tab) bool {
		on = on || tb.sync
		return on
	})
	if !on && !s.synced.Load() {
		return
	}
	s.tree.tab(func(tb *tab) bool {
		for _, id := range tb.panes() {
			if ss := s.sessions[id]; ss != nil {
				p := ss.pane
				p.Synced = tb.sync
				s.tell(ss, p)
			}
		}
		return false
	})
	s.synced.Store(on)
}
