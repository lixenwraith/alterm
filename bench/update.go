//go:build linux || freebsd

package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/alterm/server"
	"github.com/lixenwraith/alterm/wire"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// filled is what a server that is replaced holds: sessions of so many columns, the history
// of each full
type filled struct {
	name                  string
	sessions, lines, cols int
}

var fills = [...]filled{{"ten", 10, 10_000, 240}, {"million", 1, 1_000_000, 80}}

// standIn is the role a server gives the binary it runs beside itself, whose descriptor
// chest is what crosses
const (
	standIn = "stand-in"
	chest   = 4
)

// serveMode is alterm's server, as `alterm -server` is: once to detach it, once as the
// server detached, and where that is replaced once as its stand-in and once in its place
func serveMode() error {
	role, cfg := "server", config.Default()
	if n, err := strconv.Atoi(os.Getenv("BENCH_HISTORY")); err == nil {
		cfg.History = n
	}
	crossed := -1
	if flag.Arg(0) == standIn {
		role = standIn
		crossed, _ = unix.FcntlInt(chest, unix.F_DUPFD_CLOEXEC, 0)
	}
	if err := announce(role, 0); err != nil {
		return err
	}
	stop := profiled(role)
	defer stop()
	err := server.Run(cfg, flag.Args()...)
	var st unix.Stat_t
	if unix.Fstat(crossed, &st) == nil {
		announce("crossed", int(st.Size))
	}
	return err
}

// update has the server updated to itself, on any of the run's cores, its sessions full
// and a client attached to them all that stays: how long a program waited at most for its
// terminal's answer, how long it was from the ask to the answer, and the memory
func (d *driver) update(table string, row row, _ int) (map[string]float64, error) {
	f := fills[0]
	for _, g := range fills {
		if g.name == table {
			f = g
		}
	}
	r, err := newRun(d)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(r.dir)
	os.Setenv("BENCH_DIR", r.dir)
	os.Setenv("BENCH_HISTORY", strconv.Itoa(f.lines))
	d.current.Store(&running{r, row})
	argv := []string{self(), "-server"}
	if len(d.cpus) > 0 {
		argv = slices.Concat(pinner, []string{names(d.cpus, strconv.Itoa)}, argv)
	}
	if err := startServer(r, argv); err != nil {
		return nil, err
	}
	conn, err := net.Dial("unix", config.Socket())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	asks := wire.Append(nil, &wire.Hello{})
	for range f.sessions {
		asks = wire.Append(asks, &wire.Attach{Cols: f.cols, Rows: 66, Argv: []string{self(), "fill", strconv.Itoa(f.lines)}})
	}
	if _, err := conn.Write(asks); err != nil {
		return nil, err
	}
	gone := make(chan struct{})
	go func() { // an update a session: it acknowledges none
		io.Copy(io.Discard, conn)
		close(gone)
	}()
	if _, err := r.each("filled-*", f.sessions); err != nil {
		return nil, err
	}
	r.meet()
	time.Sleep(500 * time.Millisecond)
	fig := map[string]float64{"server-MiB": float64(resident(r.pids[roleServer])) / (1 << 20)}

	most, stop := make(chan int), make(chan struct{})
	go func() { // what both hold, looked at each millisecond
		peak := 0
		for {
			select {
			case <-stop:
				most <- peak
				return
			case <-time.After(time.Millisecond):
				beside, _ := r.announcement(standIn)
				peak = max(peak, resident(r.pids[roleServer])+resident(beside))
			}
		}
	}()
	t0 := time.Now()
	said, err := client.UpdateServer(config.Default())
	fig["whole-ms"] = time.Since(t0).Seconds() * 1000
	close(stop)
	peak := <-most
	if err != nil {
		return nil, err
	}
	if want := fmt.Sprintf("this alterm serves now: %d session", f.sessions); !strings.HasPrefix(said, want) {
		return nil, fmt.Errorf("the server says %q", said)
	}
	crossed, err := r.each("crossed", 1)
	if err != nil {
		return nil, err
	}
	fig["crossed-MiB"], fig["peak-MiB"] = float64(crossed)/(1<<20), float64(peak+crossed)/(1<<20)
	select {
	case <-gone:
		return nil, errors.New("the client did not stay")
	case <-time.After(100 * time.Millisecond): // and what its programs wait for comes meanwhile
	}
	if err := r.open(); err != nil {
		return nil, err
	}
	waited, err := r.each("waited-*", f.sessions)
	fig["waits-ms"] = float64(waited) / 1e6
	conn.Close()
	for until := time.Now().Add(5 * time.Second); syscall.Kill(r.pids[roleServer], 0) == nil; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(until) {
			r.signal(syscall.SIGKILL)
			break
		}
	}
	return fig, err
}

// each waits for n announcements of roles that match, and is the most of their figures
func (r *run) each(role string, n int) (most int, err error) {
	for until := time.Now().Add(5 * time.Minute); time.Now().Before(until); time.Sleep(time.Millisecond) {
		came := 0
		all, _ := filepath.Glob(filepath.Join(r.dir, role+".pid"))
		for _, name := range all {
			if pid, x := r.announcement(strings.TrimSuffix(filepath.Base(name), ".pid")); pid > 0 { // written whole
				came, most = came+1, max(most, x)
			}
		}
		if came == n {
			return most, nil
		}
	}
	return 0, fmt.Errorf("%d processes never were %s", n, role)
}

// fill is the program of a session whose server is replaced: it writes the lines it is told,
// a word in six colored, none as wide as its terminal, and from then on asks that for its
// status each millisecond, until the run's gate opens. The longest an answer took it was not
// read.
func fill(args []string) error {
	n, err := strconv.Atoi(strings.Join(args, " "))
	if err != nil {
		return err
	}
	cols, _, err := term.GetSize(1)
	if err != nil {
		return err
	}
	if _, err := term.MakeRaw(0); err != nil {
		return err
	}
	rng := rand.New(rand.NewPCG(7, uint64(os.Getpid())))
	b := make([]byte, 0, 64<<10+1024)
	for range n {
		if b = append(words(b, rng, 20+rng.IntN(min(180, cols-30)), true), "\r\n"...); len(b) > 64<<10 {
			os.Stdout.Write(b)
			b = b[:0]
		}
	}
	os.Stdout.Write(b)
	ask := func() (took time.Duration, err error) {
		t0, in := time.Now(), make([]byte, 64)
		_, err = os.Stdout.WriteString("\x1b[5n")
		for got := byte(0); got != 'n' && err == nil; {
			var k int
			if k, err = os.Stdin.Read(in); k > 0 {
				got = in[k-1]
			}
		}
		return time.Since(t0), err
	}
	if _, err := ask(); err != nil {
		return err
	}
	open := make(chan struct{})
	go func() {
		gate()
		close(open)
	}()
	me := strconv.Itoa(os.Getpid())
	if err := announce("filled-"+me, 0); err != nil {
		return err
	}
	for most := time.Duration(0); ; time.Sleep(time.Millisecond) {
		took, err := ask()
		if err != nil {
			return err
		}
		most = max(most, took)
		select {
		case <-open:
			return announce("waited-"+me, int(most))
		default:
		}
	}
}
