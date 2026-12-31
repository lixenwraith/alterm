package client

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
	"github.com/lixenwraith/alterm/wire"
)

// startWait bounds how long a server started takes to answer at its socket
const startWait = 5 * time.Second

// List is a line for each of the server's groups, their tabs and the sessions in those, as alterm ls
// prints them
func List(cfg config.Config) ([]string, error) {
	conn, _, tree, sessions, err := survey(cfg)
	if err != nil {
		return nil, err
	}
	conn.Close()
	var out []string
	lines(tree, func(_ target, line string) { out = append(out, line) }, func(p *wire.Pane) []string {
		s := entry(sessions, p.ID, func(s *wire.Session) uint32 { return s.ID })
		if s == nil {
			return nil // it ended since
		}
		p.Title = s.Title
		more := []string{fmt.Sprintf("%dx%d", s.Cols, s.Rows), fmt.Sprintf("%d attached", s.Clients)}
		if last := lastOf(&p.Command, time.Now()); last != "" {
			more = append(more, last)
		}
		return more
	})
	return out, nil
}

// lastOf says of the last command that a pane's shell told of how it ended, how long it took and when it
// began, with the day where that is not now's, or since when it runs; "" where there is none
func lastOf(c *wire.Command, now time.Time) string {
	began, layout := time.Unix(0, c.Began), "15:04:05"
	if began.Format(time.DateOnly) != now.Format(time.DateOnly) {
		layout = "Jan 2 15:04:05"
	}
	at, ended := began.Format(layout), "ended"
	switch {
	case c.Began == 0:
		return ""
	case c.Mark == core.MarkOutput:
		return "runs since " + at
	case c.Status >= 0:
		ended = fmt.Sprintf("exit %d", c.Status)
	}
	return fmt.Sprintf("%s after %s at %s", ended, tookFor(time.Duration(c.Took)), at)
}

// survey is a connection to the server that runs, the tree it has and its sessions
func survey(cfg config.Config) (net.Conn, *reader, *wire.Tree, []wire.Session, error) {
	conn, r, err := connect(false, cfg)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	tree := new(wire.Tree)
	first, err := request(conn, r, wire.TypeTree, &wire.Watch{})
	if err == nil {
		first.(*wire.Tree).Apply(tree)
		var list wire.Message
		if list, err = request(conn, r, wire.TypeSessions, &wire.List{}); err == nil {
			return conn, r, tree, list.(*wire.Sessions).List, nil
		}
	}
	conn.Close()
	return nil, nil, nil, nil, err
}

// Kill ends session a names, or every one of its group, once the server says so
func Kill(cfg config.Config, a Ask) error {
	conn, r, tree, _, err := survey(cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := a.within(tree); err != nil {
		return err
	}
	var ends wire.Message = &wire.Kill{Session: a.Session}
	if i := slices.IndexFunc(tree.Groups, func(g wire.Group) bool { return g.Name == a.Group }); a.Session == 0 {
		ends = &wire.Change{Do: wire.GroupEnd, ID: tree.Groups[i].ID}
	}
	_, err = request(conn, r, wire.TypeSessions, ends, &wire.List{})
	return err
}

// UpdateServer has the server that runs become this binary, its sessions kept, and returns what
// it says of that
func UpdateServer(cfg config.Config) (string, error) {
	was := ""
	said, err := says(cfg, wire.WordBecome, func(m wire.Message, err error) error {
		was = spokenOf(m, err)
		return nil
	})
	if is := core.Spoken(core.Build); err == nil && was != is {
		said = "the server was " + was + " and is " + is + "\n" + said
	} else if err == nil {
		said = "the server is " + is + ", as it was\n" + said
	}
	return said, err
}

// spokenOf is which alterm a server is by its Hello, or by why that is refused
func spokenOf(m wire.Message, err error) string {
	if hello, ok := m.(*wire.Hello); ok && err == nil {
		return core.Spoken(hello.Alterm)
	}
	return "of a version whose messages this one does not speak"
}

// Server is which alterm the server that runs is, as Spoken has it, "" where none does
func Server(cfg config.Config) string {
	is := ""
	says(cfg, wire.WordReport, func(m wire.Message, err error) error {
		is = spokenOf(m, err)
		return errors.New("that is all")
	})
	return is
}

// UpdateClients has every client of the server that runs become this binary, and returns what it says of that. A server
// that is another alterm than this keeps its clients: they would be none of its own.
func UpdateClients(cfg config.Config) (string, error) {
	return says(cfg, wire.WordClients, func(m wire.Message, err error) error {
		if hello, ok := m.(*wire.Hello); ok && err == nil && hello.Alterm == core.Build {
			return nil
		}
		return fmt.Errorf("the server is %s, and this alterm %s: `alterm update` has both be this one", spokenOf(m, err), core.Spoken(core.Build))
	})
}

// says asks the server that runs for what w has it do with this binary, once its Hello, of whatever version, is taken, and
// returns what it answers
func says(cfg config.Config, w wire.Word, takes func(hello wire.Message, err error) error) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	conn, err := reach(false, cfg)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	// It answers once it did that, or says why it did not: each thing it waits for has its bound
	var buf []byte
	for asked := false; ; {
		kind, payload, rest, err := wire.Next(buf)
		switch {
		case err != nil:
			return "", err
		case kind == wire.TypeHello && !asked:
			if err := takes(wire.Parse(kind, payload)); err != nil {
				return "", err
			}
			if _, err := conn.Write(wire.AppendWord(nil, w, self)); err != nil {
				return "", err
			}
			asked, buf = true, rest
			continue
		case kind == wire.TypeWord:
			w, text, err := wire.ParseWord(payload)
			if err == nil && w != wire.WordDone {
				err = fmt.Errorf("the server goes on as it was: %s", text)
			}
			return text, err
		case kind != 0:
			buf = rest
			continue
		}
		read := make([]byte, 4096)
		n, err := conn.Read(read)
		if buf = append(buf, read[:n]...); err != nil {
			return "", errors.New("the server hands no sessions on: it is older than v0.21.0, or ended. Leave its sessions, and the next is this alterm")
		}
	}
}

// connect reaches the server, starting one where start is set and none
// answers, and exchanges hellos with it. One that an alterm of another version replaces
// may close a client it took just then: that one is there at once, and says what it is.
// So is one that another client started just then, or this one's own once that is gone.
func connect(start bool, cfg config.Config) (net.Conn, *reader, error) {
	for more := 2; ; more-- {
		conn, err := reach(start, cfg)
		if errors.Is(err, errLeft) && more > 0 {
			time.Sleep(10 * time.Millisecond)
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		r := &reader{src: conn, buf: make([]byte, 0, 64<<10)}
		hello, err := request(conn, r, wire.TypeHello, &wire.Hello{})
		if err == nil {
			r.alterm = hello.(*wire.Hello).Alterm
			return conn, r, nil
		}
		conn.Close()
		peer, other := errors.AsType[wire.PeerError](err)
		switch {
		case other && peer.Version > 0 && peer.Version < wire.Version:
			return nil, nil, errors.New("the server is an older alterm: `alterm update` puts this one in its place, its sessions kept")
		case other:
			return nil, nil, errors.New("the server is another version of alterm: leave its sessions or use that version")
		case more == 0 || !errors.Is(err, io.EOF) && !errors.Is(err, syscall.ECONNRESET) && !errors.Is(err, syscall.EPIPE):
			return nil, nil, fmt.Errorf("the server's hello: %w", err)
		}
	}
}

// request sends ms and returns the server's next message of type want, which
// it must send in answerWait; an Error before it is returned as an error
func request(conn net.Conn, r *reader, want wire.Type, ms ...wire.Message) (wire.Message, error) {
	var out []byte
	for _, m := range ms {
		out = wire.Append(out, m)
	}
	conn.SetDeadline(time.Now().Add(answerWait))
	defer conn.SetDeadline(time.Time{})
	if _, err := conn.Write(out); err != nil {
		return nil, err
	}
	for {
		m, err := r.next()
		switch {
		case err != nil:
			return nil, err
		case m.Type() == want:
			return m, nil
		case m.Type() == wire.TypeError:
			return nil, errors.New(m.(*wire.Error).Text)
		}
	}
}

// reader splits what the server sends into its messages
type reader struct {
	src    io.Reader
	buf    []byte // read and not yet split, from at on
	at     int
	update wire.Update // each update is parsed into, its marks' storage kept
	last   string      // the last message's text, where that was an Error
	alterm string      // the version of the alterm that serves, as it said first
}

// told is why the server let go of its client, as it said last
type told string

func (t told) Error() string { return string(t) }

// next is the server's next message, valid until the next call
func (r *reader) next() (wire.Message, error) {
	for {
		kind, payload, rest, err := wire.Next(r.buf[r.at:])
		if err != nil {
			return nil, err
		}
		if kind != 0 {
			r.at, r.last = len(r.buf)-len(rest), ""
		}
		if kind == wire.TypeUpdate {
			if err := r.update.Parse(payload); err != nil {
				return nil, err
			}
			return &r.update, nil
		}
		if kind != 0 {
			m, err := wire.Parse(kind, payload)
			if e, ok := m.(*wire.Error); ok {
				r.last = e.Text
			}
			return m, err
		}
		n := copy(r.buf, r.buf[r.at:])
		r.buf, r.at = r.buf[:n], 0
		if n >= 4 {
			r.buf = slices.Grow(r.buf, 4+int(binary.LittleEndian.Uint32(r.buf))-n)
		}
		got, err := r.src.Read(r.buf[n:cap(r.buf)])
		r.buf = r.buf[:n+got]
		if got == 0 && err == io.EOF && r.last != "" {
			return nil, told(r.last)
		}
		if got == 0 && err != nil {
			return nil, err
		}
	}
}

// reach connects to the server at config.Socket, starting one where start is
// set and none answers
func reach(start bool, cfg config.Config) (net.Conn, error) {
	path := config.Socket()
	conn, err := dial(path)
	switch {
	case err == nil:
		return conn, nil
	case errors.Is(err, errShared):
		return nil, err
	case errors.Is(err, fs.ErrPermission):
		return nil, fmt.Errorf("the server's socket: %w", err)
	case !start:
		return nil, fmt.Errorf("no sessions: no server answers at %s", path)
	}
	return serve(cfg, path)
}

// errShared is of a directory of the socket's that is not the user's alone: under the system's temporary one another user may
// have made it first, whose server would be told all that is typed
var errShared = errors.New("is not the user's alone")

// dial connects to the server at path, in a directory that is the user's alone
func dial(path string) (net.Conn, error) {
	if err := owned(filepath.Dir(path)); err != nil {
		return nil, err
	}
	return net.Dial("unix", path)
}

// errLeft is of a server that left the socket to another, whose lock it found and which
// does not answer there: it has yet to listen, or has ended since
var errLeft = errors.New("the server left the socket to another, which does not answer")

// serve starts this binary as the server, detached in a session of its own,
// and connects once its socket answers. Where it never does it says why: what
// the server wrote as it ended, or that it did not answer in time.
func serve(cfg config.Config, path string) (net.Conn, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("starting the server: %w", err)
	}
	said, err := os.CreateTemp("", "alterm-server-")
	if err != nil {
		return nil, fmt.Errorf("starting the server: %w", err)
	}
	defer said.Close()
	defer os.Remove(said.Name()) // the server writes on to it, unnamed
	args := []string{"-server"}
	if cfg.Refused != nil {
		args = append(args, "-anyway")
	}
	if cfg.File != "" {
		args = append(args, "-config", cfg.File)
	}
	cmd := exec.Command(self, args...)
	cmd.Stderr, cmd.SysProcAttr = said, detached()
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("starting the server: %w", err)
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	tick, deadline := time.NewTicker(10*time.Millisecond), time.After(startWait)
	defer tick.Stop()
	for {
		if conn, err := dial(path); err == nil {
			return conn, nil
		}
		select {
		case err := <-ended:
			if conn, derr := dial(path); derr == nil {
				return conn, nil // another client's server took the socket
			}
			if err == nil {
				return nil, errLeft
			}
			return nil, fmt.Errorf("the server ended as it started: %s", why(said, err))
		case <-deadline:
			return nil, fmt.Errorf("the server started, pid %d, and answered at %s in no %v: %s",
				cmd.Process.Pid, path, startWait, why(said, nil))
		case <-tick.C:
		}
	}
}

// why is what the server wrote to its standard error, or else err
func why(said *os.File, err error) string {
	buf := make([]byte, 4096)
	n, _ := said.ReadAt(buf, 0)
	text := strings.TrimPrefix(strings.TrimSpace(string(buf[:n])), "alterm: ")
	switch {
	case text != "":
		return text
	case err != nil:
		return err.Error()
	}
	return "it wrote nothing"
}
