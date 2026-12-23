//go:build linux || freebsd

package main

import (
	"errors"
	"net"
	"os/exec"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// sought is a text no workload holds, so a search for it reads every line there is
const sought = "no line holds this"

// startSearch starts alterm, and beside its client one that searches the session's lines
// without end, on that one's core
func startSearch(r *run) error {
	if err := startAlterm(r); err != nil {
		return err
	}
	argv := r.pin(roleClient, self(), "search")
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait() // it ends as the server does
	for until := time.Now().Add(10 * time.Second); r.searches == 0; time.Sleep(time.Millisecond) {
		if r.searches, _ = r.announcement("search"); r.searches == 0 && time.Now().After(until) {
			cmd.Process.Kill()
			return errors.New("the client that searches never did")
		}
	}
	return nil
}

// search is a client of the run's server that attaches to its session, takes the first
// update and acknowledges none, and has all the session's lines searched back from the
// newest, again as each answer comes, until the server ends
func search([]string) error {
	conn, err := net.Dial("unix", config.Socket())
	if err != nil {
		return err
	}
	defer conn.Close()
	say := func(m wire.Message) error {
		_, err := conn.Write(wire.Append(nil, m))
		return err
	}
	if err := say(&wire.Hello{}); err != nil {
		return err
	}
	q := &wire.Search{N: 1, Back: true, Text: sought}
	var rows []byte
	for in := make([]byte, 64<<10); ; {
		kind, payload, rest, err := wire.Next(rows)
		if err != nil {
			return err
		}
		if kind == 0 {
			n, err := conn.Read(in)
			if err != nil {
				return nil // the run is over
			}
			rows = append(rows, in[:n]...)
			continue
		}
		m, err := wire.Parse(kind, payload)
		if err != nil {
			return err
		}
		switch m := m.(type) {
		case *wire.Hello:
			err = say(&wire.List{})
		case *wire.Sessions:
			if len(m.List) == 0 { // the first client's is still to come
				time.Sleep(time.Millisecond)
				err = say(&wire.List{})
				break
			}
			s := m.List[0]
			err = say(&wire.Attach{Session: s.ID, Cols: s.Cols, Rows: s.Rows})
		case *wire.Update:
			q.Session, q.From, q.Lines = m.Session, wire.Spot{Row: int(m.State.Rows)}, m.State.Lines
			err = say(q)
		case *wire.Found:
			if q.N == 1 {
				err = announce("search", 0)
			}
			if q.N, q.Lines = q.N+1, m.Lines; err == nil {
				err = say(q)
			}
		}
		if err != nil {
			return nil
		}
		rows = append(rows[:0], rest...)
	}
}
