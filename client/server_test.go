package client

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/wire"
)

// serves answers each connection that comes to l in turn as one of answers does, and then
// closes it, as a server of another version might
func serves(t *testing.T, answers ...func(net.Conn)) {
	t.Helper()
	dir, err := os.MkdirTemp("", "at")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_RUNTIME_DIR", dir)
	if err := os.Mkdir(filepath.Dir(config.Socket()), 0o700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", config.Socket())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close(); os.RemoveAll(dir) })
	go func() {
		for _, answer := range answers {
			nc, err := l.Accept()
			if err != nil {
				return
			}
			answer(nc)
			nc.Close()
		}
	}()
}

// hello says a Hello of version once the client said its own
func hello(version byte) func(net.Conn) {
	return func(nc net.Conn) {
		io.ReadFull(nc, make([]byte, len(wire.Append(nil, &wire.Hello{}))))
		b := wire.Append(nil, &wire.Hello{})
		b[9] = version
		nc.Write(b)
	}
}

// A client that finds a server of another version tells an older one, whose place the
// command it names takes, from a newer; and one closed on as a server hands its sessions
// on finds the next
func TestAClientTellsAnOlderServerFromANewer(t *testing.T) {
	closes := func(net.Conn) {}
	for _, c := range []struct {
		name    string
		answers []func(net.Conn)
		want    string
	}{
		{"older", []func(net.Conn){hello(wire.Version - 1)}, "`alterm replace`"},
		{"newer", []func(net.Conn){hello(wire.Version + 1)}, "leave its sessions or use that version"},
		{"closed on, then there", []func(net.Conn){closes, hello(wire.Version)}, ""},
		{"closed on for ever", []func(net.Conn){closes, closes, closes}, "the server's hello: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			serves(t, c.answers...)
			conn, _, err := connect(false, config.Default())
			if conn != nil {
				conn.Close()
			}
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("%v, want %q", err, c.want)
			}
		})
	}
}

// A client started beside another finds that one's server: its own leaves the socket to it,
// which has the lock a moment before it listens
func TestAClientsServerLeavesTheSocketToAnother(t *testing.T) {
	serves(t, hello(wire.Version))
	path := config.Socket()
	if err := os.Rename(path, path+".2"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(serverLeaves, path)
	conn, _, err := connect(true, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

// A server that ends the connection says why by its last message, an Error, which is then
// what the client ends with; one before other messages is not
func TestAConnectionEndsForTheReasonTheServerGave(t *testing.T) {
	why, more := string(wire.Append(nil, &wire.Error{Text: "another alterm serves now"})), string(wire.Append(nil, &wire.Title{Session: 1, Text: "t"}))
	for sent, want := range map[string]string{why: "another alterm serves now", why + more: io.EOF.Error()} {
		r := &reader{src: strings.NewReader(sent), buf: make([]byte, 0, 4096)}
		var err error
		for err == nil {
			_, err = r.next()
		}
		if err.Error() != want || want != io.EOF.Error() && errors.Is(err, io.EOF) {
			t.Errorf("after %q the connection ends with %v, want %s", sent, err, want)
		}
	}
}

// A server asked to become this binary is told its path and believed what it answers, its
// Hello of any version passed over; one that closes on that knows no such ask
func TestAServerAskedToBeReplacedIsBelieved(t *testing.T) {
	asked := make(chan string, 1)
	answer := func(w wire.Word, text string) func(net.Conn) {
		return func(nc net.Conn) {
			hello := wire.Append(nil, &wire.Hello{})
			hello[9] = 200
			nc.Write(hello)
			b := make([]byte, 4096)
			n, _ := nc.Read(b)
			kind, payload, _, _ := wire.Next(b[:n])
			if w, text, _ := wire.ParseWord(payload); kind == wire.TypeReplace && w == wire.WordReplace {
				asked <- text
			}
			nc.Write(wire.AppendWord(nil, w, text))
		}
	}
	serves(t, answer(wire.WordDone, "2 sessions kept"), answer(wire.WordRefused, "no room"), func(nc net.Conn) {
		nc.Write(wire.Append(nil, &wire.Hello{}))
		nc.Read(make([]byte, 1))
	})
	if said, err := Replace(config.Default()); said != "2 sessions kept" || err != nil {
		t.Errorf("%q, %v", said, err)
	}
	if path := <-asked; !strings.HasPrefix(path, "/") {
		t.Errorf("the server is asked to become %q", path)
	}
	if _, err := Replace(config.Default()); err == nil || !strings.Contains(err.Error(), "goes on as it was: no room") {
		t.Errorf("refused: %v", err)
	}
	if _, err := Replace(config.Default()); err == nil || !strings.Contains(err.Error(), "older than v0.21.0") {
		t.Errorf("closed on: %v", err)
	}
}
