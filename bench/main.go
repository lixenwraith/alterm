//go:build linux || freebsd

// Command bench measures alterm end to end: a program's bytes through its pseudo-terminal,
// the server, the socket and a client nested on a terminal that counts what it is sent and
// drops it; a key from that terminal to the screen; an idle session; the server updated.
// tmux nested alike is the reference, and the program alone on that terminal the floor.
// doc/bench.md holds what it measured.
package main

import (
	"cmp"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"runtime/pprof"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/lixenwraith/alterm/client"
	"github.com/lixenwraith/alterm/config"
	"github.com/lixenwraith/terminal"
)

// modes are the parts bench plays, by the word after its flags: the driver
// with none; the client, nested on a screen, and one that searches; the
// programs a session runs.
// The server is -server, as alterm's client and server start it.
var modes = map[string]func(args []string) error{
	"client": nested, "write": write, "echo": echo, "search": search, "fill": fill,
}

func main() {
	d := &driver{}
	serve := flag.Bool("server", false, "be alterm's server")
	flag.String("config", "", "ignored: the server and the client read no settings")
	flag.IntVar(&d.rounds, "rounds", 6, "the `rounds`, each running every row in turn, one row later than the last")
	rowNames := flag.String("rows", "pty,alterm,control,search,tmux", "the rows, of "+names(rows[:], func(r row) string { return r.name }))
	loads := flag.String("workloads", names(workloads[:], func(w workload) string { return w.name }), "the workloads")
	measures := flag.String("measure", "path,key,idle", "what to measure: the path's throughput, a key to the screen, an idle session; and update, the server updated to itself")
	size := flag.String("size", "240x66", "the screen's `columns x rows`")
	flag.IntVar(&d.mib, "mib", 128, "each workload's size, in MiB")
	flag.IntVar(&d.keys, "keys", 200, "the keys timed a run")
	flag.DurationVar(&d.idle, "idle", 20*time.Second, "an idle run's window")
	cpus := flag.String("cpus", "0,1,2,3", "the cores of the screen, the program, the server and the client; empty, none pinned")
	flag.StringVar(&d.profile, "profile", "", "write CPU profiles of alterm's processes over each timed window to `dir`")
	out := flag.String("o", "", "also write the benchmark lines to `file`, for benchstat")
	flag.Parse()
	if *serve {
		exit(serveMode())
	}
	if f, ok := modes[flag.Arg(0)]; ok {
		exit(f(flag.Args()[1:]))
	}
	if flag.NArg() > 0 {
		exit(fmt.Errorf("no mode %q", flag.Arg(0)))
	}
	var err error
	if _, terr := exec.LookPath("tmux"); terr != nil && !flagSet("rows") {
		*rowNames = strings.TrimSuffix(*rowNames, ",tmux") // no tmux here to be the reference
	}
	if d.rows, err = pick(rows[:], *rowNames, func(r row) string { return r.name }); err == nil {
		d.workloads, err = pick(workloads[:], *loads, func(w workload) string { return w.name })
	}
	if _, err2 := fmt.Sscanf(*size, "%dx%d", &d.width, &d.height); err == nil && err2 != nil {
		err = fmt.Errorf("-size %q: %w", *size, err2)
	}
	for _, c := range strings.FieldsFunc(*cpus, func(r rune) bool { return r == ',' }) {
		n, cerr := strconv.Atoi(c)
		if cerr != nil && err == nil {
			err = fmt.Errorf("-cpus %q: %w", *cpus, cerr)
		}
		d.cpus = append(d.cpus, n)
	}
	if len(d.cpus) != 0 && len(d.cpus) != 1+roles && err == nil {
		err = fmt.Errorf("-cpus names %d cores, not %d", len(d.cpus), 1+roles)
	}
	d.measures = strings.Split(*measures, ",")
	if err != nil {
		exit(err)
	}
	if len(d.cpus) > 0 && os.Getenv("BENCH_PINNED") == "" {
		// The driver is the screen: pinned before it starts a thread of its own
		os.Setenv("BENCH_PINNED", "1")
		argv := append(append(append([]string(nil), pinner...), strconv.Itoa(d.cpus[0]), self()), os.Args[1:]...)
		path, err := exec.LookPath(argv[0])
		if err == nil {
			err = syscall.Exec(path, argv, os.Environ())
		}
		exit(fmt.Errorf("pinning to core %d: %w", d.cpus[0], err))
	}
	d.lines = io.Discard
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			exit(err)
		}
		defer f.Close()
		d.lines = f
	}
	exit(d.drive())
}

// flagSet is whether the flag name was given
func flagSet(name string) (set bool) {
	flag.Visit(func(f *flag.Flag) { set = set || f.Name == name })
	return set
}

func exit(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
	os.Exit(0)
}

func self() string {
	exe, err := os.Executable()
	if err != nil {
		exit(err)
	}
	return exe
}

func names[T any](all []T, name func(T) string) string {
	var s []string
	for _, x := range all {
		s = append(s, name(x))
	}
	return strings.Join(s, ",")
}

// pick is the entries of all list names, in all's order
func pick[T any](all []T, list string, name func(T) string) ([]T, error) {
	want := strings.Split(list, ",")
	var got []T
	for _, x := range all {
		if slices.Contains(want, name(x)) {
			got = append(got, x)
		}
	}
	if len(got) != len(want) {
		return nil, fmt.Errorf("%q names what is not one of %s", list, names(all, name))
	}
	return got, nil
}

// nested is alterm's client nested in the terminal it was started from, as
// `alterm new argv` runs it there, under its guard, with no settings read
func nested(argv []string) error {
	if err := announce("client", 0); err != nil {
		return err
	}
	stop := profiled("client")
	defer stop()
	open := func() (terminal.Terminal, error) {
		t := terminal.New()
		return t, client.Guard(t)
	}
	return client.Run(open, config.Default(), client.Ask{New: true, Argv: argv})
}

// profiled has a process of role take a CPU profile into the run's directory
// between the driver's SIGUSR1 and SIGUSR2, where BENCH_PROFILE asks; the stop
// it returns ends one still running
func profiled(role string) (stop func()) {
	if os.Getenv("BENCH_PROFILE") == "" {
		return func() {}
	}
	ch := make(chan os.Signal, 2)
	signal.Notify(ch, syscall.SIGUSR1, syscall.SIGUSR2)
	go func() {
		var f *os.File
		for sig := range ch {
			switch {
			case sig == syscall.SIGUSR1 && f == nil:
				f, _ = os.Create(filepath.Join(os.Getenv("BENCH_DIR"), role+".prof"))
				pprof.StartCPUProfile(f)
			case sig == syscall.SIGUSR2 && f != nil:
				pprof.StopCPUProfile()
				f.Close()
				f = nil
			}
		}
	}()
	return pprof.StopCPUProfile
}

// driver runs every row of every measure in turn, round after round, and
// reports their medians
type driver struct {
	rounds, mib, keys int
	width, height     int
	cpus              []int
	idle              time.Duration
	profile           string
	rows              []row
	workloads         []workload
	measures          []string
	lines             io.Writer
	results           map[string][]map[string]float64 // by table and row, each run's figures by unit
	current           atomic.Pointer[running]         // the run going, for an interrupt to end
}

type running struct {
	r   *run
	row row
}

// measure is a kind of run: its name, and what one run of a row takes
type measure struct {
	name  string
	runs  func(d *driver) []string // its tables: a workload each, or one
	run   func(d *driver, table string, row row, round int) (map[string]float64, error)
	units []unit
}

// unit is a figure a run gives, and its head in a table
type unit struct{ name, head string }

var measures = [...]measure{
	{"path", func(d *driver) []string {
		return strings.Split(names(d.workloads, func(w workload) string { return w.name }), ",")
	}, (*driver).path, []unit{
		{"MB/s", "MB/s in"}, {"frames/s", "frames/s"}, {"out-MB/s", "MB/s out"}, {"B/read", "B/read"},
		{"program-%cpu", "program"}, {"server-%cpu", "server"}, {"server-%sys", "its sys"}, {"client-%cpu", "client"}}},
	{"key", func(*driver) []string { return []string{"key"} }, (*driver).key, []unit{
		{"p50-ms", "p50"}, {"p90-ms", "p90"}, {"p99-ms", "p99"}, {"max-ms", "max"}}},
	{"idle", func(*driver) []string { return []string{"idle"} }, (*driver).idleRun, []unit{
		{"server-wakeups/s", "server wakeups/s"}, {"client-wakeups/s", "client wakeups/s"},
		{"server-us/s", "server CPU µs/s"}, {"client-us/s", "client CPU µs/s"}}},
	{"update", func(*driver) []string {
		return strings.Split(names(fills[:], func(f filled) string { return f.name }), ",")
	},
		(*driver).update, []unit{{"waits-ms", "a program waits, ms"}, {"whole-ms", "asked to done, ms"},
			{"server-MiB", "server, MiB"}, {"peak-MiB", "both at the peak"}, {"crossed-MiB", "crossed, MiB"}}},
}

func (d *driver) drive() error {
	os.Setenv("LC_ALL", "C.UTF-8")
	if d.profile != "" {
		if err := os.MkdirAll(d.profile, 0o755); err != nil {
			return err
		}
		os.Setenv("BENCH_PROFILE", "1")
	}
	d.results = make(map[string][]map[string]float64)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	go func() {
		<-stop
		if c := d.current.Load(); c != nil {
			c.row.stop(c.r)
			c.r.meet() // it may be as they start
			c.r.signal(syscall.SIGKILL)
			os.RemoveAll(c.r.dir)
		}
		exit(errors.New("interrupted"))
	}()
	fmt.Print(d.shape())
	for round := range d.rounds {
		for _, m := range measures {
			if !slices.Contains(d.measures, m.name) {
				continue
			}
			for _, table := range m.runs(d) {
				for k := range d.rows {
					row := d.rows[(round+k)%len(d.rows)]
					if m.name == "idle" && (row.name == "pty" || row.name == "search") {
						continue // no server and no client to idle, or none that does
					}
					if m.name == "update" && row.name != "alterm" && row.name != "control" {
						continue
					}
					fig, err := m.run(d, table, row, round)
					if err != nil {
						return fmt.Errorf("%s %s, round %d: %w", table, row.name, round+1, err)
					}
					key := table + "/" + row.name
					d.results[key] = append(d.results[key], fig)
					d.line(m, table, row.name, fig)
				}
			}
		}
		fmt.Fprintf(os.Stderr, "bench: round %d of %d done\n", round+1, d.rounds)
	}
	fmt.Print(d.report())
	return nil
}

// line writes a run's figures as a benchmark line benchstat reads
func (d *driver) line(m measure, table, row string, fig map[string]float64) {
	name := "Benchmark" + strings.ToUpper(m.name[:1]) + m.name[1:]
	if table != m.name {
		name += "/" + table
	}
	fmt.Fprintf(d.lines, "%s/%s 1", name, row)
	for _, u := range m.units {
		if v, ok := fig[u.name]; ok {
			fmt.Fprintf(d.lines, " %.4g %s", v, u.name)
		}
	}
	fmt.Fprintln(d.lines)
}

// start runs row with argv as its program on a screen of its own, settled
func (d *driver) start(row row, argv ...string) (*run, error) {
	r, err := newRun(d, argv...)
	if err != nil {
		return nil, err
	}
	os.Setenv("BENCH_DIR", r.dir)
	d.current.Store(&running{r, row})
	if err = row.start(r); err == nil {
		err = r.settle(row)
	}
	if err != nil && r.scr != nil {
		r.end(row)
	}
	return r, err
}

// path times a workload from the program's first byte to the screen's
// showing its end, and each process's CPU over that time
func (d *driver) path(table string, row row, round int) (map[string]float64, error) {
	r, err := d.start(row, "write", "-mib", strconv.Itoa(d.mib), table)
	if err != nil {
		return nil, err
	}
	defer r.end(row)
	profile := d.profile != "" && row.bench
	before, bytes, reads, frames := r.usage(), r.scr.bytes.Load(), r.scr.reads.Load(), r.scr.frames.Load()
	if profile {
		r.signal(syscall.SIGUSR1)
	}
	t0 := time.Now()
	if err := r.open(); err != nil {
		return nil, err
	}
	t1, ok := r.scr.await(endMark, 5*time.Minute)
	if !ok {
		return nil, fmt.Errorf("the screen never showed the end")
	}
	if profile {
		r.signal(syscall.SIGUSR2)
	}
	after := r.usage()
	took := t1.Sub(t0).Seconds()
	fig := map[string]float64{
		"MB/s":     float64(r.bytes) / took / 1e6,
		"frames/s": float64(r.scr.frames.Load()-frames) / took,
		"out-MB/s": float64(r.scr.bytes.Load()-bytes) / took / 1e6,
	}
	// What a read of the program's terminal brings its reader: the screen's
	// own, or the server's, where the system counts them
	if u := after[roleServer].sub(before[roleServer]); r.pids[roleServer] == 0 {
		fig["B/read"] = float64(r.scr.bytes.Load()-bytes) / float64(max(r.scr.reads.Load()-reads, 1))
	} else if u.reads > 0 {
		fig["B/read"] = float64(u.read) / float64(u.reads)
	}
	for role := range roles {
		if r.pids[role] > 0 {
			u := after[role].sub(before[role])
			fig[roleNames[role]+"-%cpu"] = 100 * u.cpu().Seconds() / took
			if role == roleServer {
				fig["server-%sys"] = 100 * u.sys.Seconds() / took
			}
		}
	}
	if profile {
		time.Sleep(100 * time.Millisecond) // the profiles' writing
		for role := range roles {
			os.Rename(filepath.Join(r.dir, roleNames[role]+".prof"),
				filepath.Join(d.profile, fmt.Sprintf("%s-%s-%s-%d.prof", table, row.name, roleNames[role], round+1)))
		}
	}
	return fig, nil
}

// key times keys typed at the screen, each echoed by the program, to the read
// that brings the screen its echo, a key at a time at irregular gaps
func (d *driver) key(_ string, row row, round int) (map[string]float64, error) {
	r, err := d.start(row, "echo")
	if err != nil {
		return nil, err
	}
	defer r.end(row)
	rng := rand.New(rand.NewPCG(uint64(round), 9))
	const warm = 10
	var took []float64
	for i := range warm + d.keys {
		time.Sleep(20*time.Millisecond + time.Duration(rng.IntN(10_000))*time.Microsecond)
		k := byte('a' + i%keys)
		r.scr.drop()
		t0 := time.Now()
		r.scr.p.Write([]byte{k})
		t1, ok := r.scr.await(echoOf(k), 2*time.Second)
		if !ok {
			return nil, fmt.Errorf("key %c was never echoed", k)
		}
		if i >= warm {
			took = append(took, t1.Sub(t0).Seconds()*1000)
		}
	}
	slices.Sort(took)
	at := func(q float64) float64 { return took[min(int(q*float64(len(took))), len(took)-1)] }
	return map[string]float64{"p50-ms": at(0.5), "p90-ms": at(0.9), "p99-ms": at(0.99), "max-ms": took[len(took)-1]}, nil
}

// idleSettle outlasts what a session's start leaves running: the server's
// wait for its first client, ten seconds, and a terminal's probes
const idleSettle = 11 * time.Second

// idleRun counts what the server and the client spend with nothing changing
func (d *driver) idleRun(_ string, row row, _ int) (map[string]float64, error) {
	start := time.Now()
	r, err := d.start(row, "echo")
	if err != nil {
		return nil, err
	}
	defer r.end(row)
	time.Sleep(time.Until(start.Add(idleSettle)))
	before := r.usage()
	time.Sleep(d.idle)
	after := r.usage()
	s := d.idle.Seconds()
	fig := map[string]float64{}
	for _, role := range []int{roleServer, roleClient} {
		u := after[role].sub(before[role])
		fig[roleNames[role]+"-wakeups/s"] = float64(u.slept) / s
		fig[roleNames[role]+"-us/s"] = float64(u.cpu().Microseconds()) / s
	}
	return fig, nil
}

// shape is what the figures were taken on and how, ahead of them
func (d *driver) shape() string {
	var b strings.Builder
	uname, _ := exec.Command("uname", "-srm").Output()
	fmt.Fprintf(&b, "%s, %s; %s\n", strings.TrimSpace(string(uname)), machine(), runtime.Version())
	rev := "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "vcs.revision" {
				rev = s.Value[:min(12, len(s.Value))]
			}
			if s.Key == "vcs.modified" && s.Value == "true" {
				rev += "+"
			}
		}
	}
	tmux, _ := exec.Command("tmux", "-V").Output()
	fmt.Fprintf(&b, "alterm %s; %s\n", rev, strings.TrimSpace(string(cmp.Or(string(tmux), "no tmux"))))
	pin := "unpinned"
	if len(d.cpus) > 0 {
		pin = fmt.Sprintf("pinned: the screen %d, the program %d, the server %d, the client %d", d.cpus[0], d.cpus[1], d.cpus[2], d.cpus[3])
	}
	fmt.Fprintf(&b, "a screen of %dx%d; %s; %d rounds, each row in turn, one later each round\n", d.width, d.height, pin, d.rounds)
	fmt.Fprintf(&b, "path: %d MiB a workload; key: %d keys after 10, 20 to 30 ms apart; idle: %v after %v\n", d.mib, d.keys, d.idle, idleSettle)
	fmt.Fprintf(&b, "the screen answers a status, DA1 and a cursor with no REP; tmux: %s\n\n", strings.ReplaceAll(strings.TrimSpace(tmuxConf), "\n", "; "))
	return b.String()
}

// report is every table: each row's median over the rounds, and under them
// the control's spread, how far its median is from alterm's, in percent
func (d *driver) report() string {
	var b strings.Builder
	for _, m := range measures {
		if !slices.Contains(d.measures, m.name) {
			continue
		}
		for _, table := range m.runs(d) {
			fmt.Fprintf(&b, "%s, medians of %d rounds\n%-10s", table, d.rounds, "")
			for _, u := range m.units {
				fmt.Fprintf(&b, " %*s", width(u), u.head)
			}
			b.WriteString("\n")
			for _, row := range d.rows {
				if runs := d.results[table+"/"+row.name]; len(runs) > 0 {
					fmt.Fprintf(&b, "%-10s", row.name)
					for _, u := range m.units {
						fmt.Fprintf(&b, " %*s", width(u), figure(median(runs, u.name)))
					}
					b.WriteString("\n")
				}
			}
			a, c := d.results[table+"/alterm"], d.results[table+"/control"]
			if len(a) > 0 && len(c) > 0 {
				fmt.Fprintf(&b, "%-10s", "spread %")
				for _, u := range m.units {
					spread := -1.0
					if x, y := median(a, u.name), median(c, u.name); x > 0 && y >= 0 {
						spread = 100 * max(x-y, y-x) / x
					}
					fmt.Fprintf(&b, " %*s", width(u), figure(spread))
				}
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func width(u unit) int { return max(8, len(u.head)) }

// median is the median of the runs' figure of unit, -1 where none has it
func median(runs []map[string]float64, unit string) float64 {
	var v []float64
	for _, r := range runs {
		if x, ok := r[unit]; ok {
			v = append(v, x)
		}
	}
	if len(v) == 0 {
		return -1
	}
	slices.Sort(v)
	if n := len(v); n%2 == 0 {
		return (v[n/2-1] + v[n/2]) / 2
	}
	return v[len(v)/2]
}

// figure shows a figure to three digits or more, a dash for none
func figure(x float64) string {
	switch {
	case x < 0:
		return "-"
	case x >= 100:
		return strconv.FormatFloat(x, 'f', 0, 64)
	case x >= 10:
		return strconv.FormatFloat(x, 'f', 1, 64)
	}
	return strconv.FormatFloat(x, 'f', 2, 64)
}
