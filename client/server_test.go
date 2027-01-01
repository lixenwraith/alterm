package client

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/core"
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
		{"older", []func(net.Conn){hello(wire.Version - 1)}, "`alterm update`"},
		{"newer", []func(net.Conn){hello(wire.Version + 1)}, "the server is a newer alterm than this one: use that alterm"},
		{"closed on, then there", []func(net.Conn){closes, hello(wire.Version)}, ""},
		{"closed on for ever", []func(net.Conn){closes, closes, closes}, "the server's hello: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			serves(t, c.answers...)
			conn, _, err := connect(false, unthemed())
			if conn != nil {
				conn.Close()
			}
			if c.want == "" && err != nil || c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("%v, want %q", err, c.want)
			}
		})
	}
}

// A client says nothing to a server whose directory is not the user's alone, nor starts one there: another user may have made
// it, under a name that anybody can tell
func TestASocketInAnothersDirectoryIsNotUsed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there the directory is in the user's own")
	}
	for name, theirs := range map[string]func(dir string) error{
		"open to others": func(dir string) error { return os.Chmod(dir, 0o755) },
		"a link":         func(dir string) error { return errors.Join(os.Rename(dir, dir+".2"), os.Symlink(dir+".2", dir)) },
	} {
		came := make(chan struct{}, 1)
		serves(t, func(net.Conn) { came <- struct{}{} })
		if err := theirs(filepath.Dir(config.Socket())); err != nil {
			t.Fatal(err)
		}
		for _, start := range []bool{false, true} {
			if _, _, err := connect(start, unthemed()); !errors.Is(err, errShared) {
				t.Errorf("%s: the client goes on with %v", name, err)
			}
		}
		if len(came) > 0 {
			t.Errorf("%s: the server there was reached", name)
		}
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
	conn, _, err := connect(true, unthemed())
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
			hello := wire.Append(nil, &wire.Hello{Alterm: "v0.55.0"})
			nc.Write(hello)
			b := make([]byte, 4096)
			n, _ := nc.Read(b)
			kind, payload, _, _ := wire.Next(b[:n])
			if w, text, _ := wire.ParseWord(payload); kind == wire.TypeWord && w == wire.WordBecome {
				asked <- text
			}
			nc.Write(wire.AppendWord(nil, w, text))
		}
	}
	serves(t, answer(wire.WordDone, "2 sessions kept"), answer(wire.WordRefused, "no room"), func(nc net.Conn) {
		nc.Write(wire.Append(nil, &wire.Hello{}))
		nc.Read(make([]byte, 1))
	})
	defer func(is string) { core.Build = is }(core.Build)
	core.Build = "v0.56.0"
	if said, err := UpdateServer(unthemed()); said != "the server was v0.55.0 and is v0.56.0\n2 sessions kept" || err != nil {
		t.Errorf("%q, %v", said, err)
	}
	if path := <-asked; !strings.HasPrefix(path, "/") {
		t.Errorf("the server is asked to become %q", path)
	}
	if _, err := UpdateServer(unthemed()); err == nil || !strings.Contains(err.Error(), "not updated: no room") {
		t.Errorf("refused: %v", err)
	}
	if _, err := UpdateServer(unthemed()); err == nil || !strings.Contains(err.Error(), "older than v0.21.0") {
		t.Errorf("closed on: %v", err)
	}
}

// The clients alone are updated of a server that says it is this very alterm: any other is asked nothing, and what to do
// is said
func TestTheClientsAreUpdatedOfTheSameAltermAlone(t *testing.T) {
	defer func(is string) { core.Build = is }(core.Build)
	for _, of := range []struct {
		build, server string
		version       byte
		want          string // of the refusal, "" for none
	}{
		{"v0.55.0+20270102030405.abcdefabcdef", "v0.55.0+20270102030405.abcdefabcdef", wire.Version, ""}, {"v0.55.0", "v0.55.0", wire.Version, ""},
		{"v0.55.0+20270102030405.abcdefabcdef", "v0.0.0-20261231054105-fd7b45465b7f", wire.Version, "the server is before v0.55.0 (fd7b454, 2026-12-31), and this alterm v0.55.0 (abcdefa, 2027-01-02): `alterm update` has both be this one"},
		{"v0.55.0+20270102030405.abcdefabcdef", "v0.55.0+20270102030406.0bcdefabcdef.dirty", wire.Version, "the server is v0.55.0 (0bcdefa with changes, 2027-01-02), and"},
		{"v0.55.0", "v0.55.0", wire.Version + 1, "the server is of a version whose messages this one does not speak, and this alterm v0.55.0"},
	} {
		hello := wire.Append(nil, &wire.Hello{Alterm: of.server})
		hello[9], core.Build = of.version, of.build
		asked := make(chan wire.Word, 1)
		serves(t, func(nc net.Conn) {
			nc.Write(hello)
			b := make([]byte, 4096)
			n, _ := nc.Read(b)
			_, payload, _, _ := wire.Next(b[:n])
			w, _, _ := wire.ParseWord(payload)
			asked <- w
			nc.Write(wire.AppendWord(nil, wire.WordDone, "1 client"))
		})
		said, err := UpdateClients(unthemed())
		if w := <-asked; of.want == "" && (err != nil || said != "1 client" || w != wire.WordClients) || of.want != "" && (err == nil || !strings.Contains(err.Error(), of.want) || w != 0) {
			t.Errorf("%+v: %q, %v, asked the word %d", of, said, err, w)
		}
	}
}

// ls says of a pane's last command its status, its time and its hour, with the day of one of another day,
// or since when it runs, and nothing where no shell told of any
func TestLsTellsOfTheLastCommand(t *testing.T) {
	now := time.Date(2026, 12, 28, 14, 5, 13, 0, time.Local)
	at := func(d time.Duration) int64 { return now.Add(-d).UnixNano() }
	for want, c := range map[string]wire.Command{
		"":                                      {Mark: core.MarkLine, Status: -1},
		"exit 2 after 3.4s at 14:05:10":         {Mark: core.MarkLine, Status: 2, Began: at(3 * time.Second), Took: int64(3456 * time.Millisecond)},
		"ended after 0ms at 14:05:13":           {Mark: core.MarkEnd, Status: -1, Began: at(0)},
		"runs since 14:02:41":                   {Mark: core.MarkOutput, Status: -1, Began: at(152 * time.Second)},
		"exit 0 after 2h05m at Dec 27 23:05:13": {Mark: core.MarkPrompt, Began: at(15 * time.Hour), Took: int64(125 * time.Minute)},
	} {
		if got := lastOf(&c, now); got != want {
			t.Errorf("of %+v it says %q, want %q", c, got, want)
		}
	}
}
