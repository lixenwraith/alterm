# The whole path

What `bench` measures from a program's write to the screen, how its rows are
kept comparable, what they do not say, and what it measured. Package `bench` is
the command; the parts' own benchmarks are in [core.md](core.md),
[server.md](server.md) and [client.md](client.md).

## What it runs

The screen is a pseudo-terminal whose master `bench` reads, counting what it is
sent and dropping it: the terminal each row is nested in. It answers as a
terminal that takes every byte at once: a status (`DSR 5`), the device's
attributes, a cursor one past the space terminal's REP probe wrote, so no REP.
It counts the frames terminal ends (synchronized updates) and the marks the
programs write: an `Ω` after a workload, a Greek letter for each key echoed.

The rows:

- `pty`: the program on the screen's terminal alone, the floor any nested
  terminal stands on.
- `alterm`: its server (`-server`) and a client nested on the screen as `alterm
  new` runs it, under its guard, with no settings read, the session running the program.
- `control`: `alterm` again, the A/A control.
- `search`: `alterm` with a second client on the client's core, which has every line of the
  session searched for a text none holds, again as each answer comes. It takes one update
  and acknowledges none, so it costs the server its searches alone. It never idles, and
  `idle` leaves it out.
- `tmux`: its server with the program in a session of the screen's size, and its
  client nested on the screen; a `history-limit` of as many lines as alterm keeps
  by default, and `RGB` in `terminal-features`, so it sends colors as alterm does.
  The tmux on the path; left out where there is none.

The measures:

- `path`: a workload from the program's first byte to the screen's read of the
  `Ω` after it: the bytes a second in and out, the frames a second, the bytes a
  read of the program's terminal brings its reader (the screen's in `pty`, the
  server's otherwise), and each process's CPU over that time, the server's
  system part beside it. The workloads, 128 MiB each:
  - `plain`: lines of words of 1 to 9 letters, 20 to 200 columns, ended LF for
    the line discipline to end CR LF, as the server's `BenchmarkThroughput`
    writes them;
  - `styled`: those lines, a word in six colored, its workload;
  - `scroll`: a number a line, as `seq` prints them;
  - `frames`: plasma as terminal draws it at the program's size, every cell's
    colors changing a frame, its terminal raw.
- `key`: a key written to the screen's terminal, which the client reads, to the
  read that brings the echo of the program's: 200 keys after 10, 20 to 30 ms
  apart; the median, the 90th and 99th percentiles and the most.
- `idle`: the server's and the client's wakeups (the times a thread slept) and
  CPU a second over 20 s with the program waiting for a key, 11 s after the
  server started: past its wait for a first client and a terminal's probes.
- `replace`, where it is asked for, its figures in [server.md](server.md#measured):
  alterm's server replaced by itself, on any of the four cores, with a client that
  stays. `ten` is ten sessions of 10,000 lines at 240 columns and `million` one of a
  million at 80, of `styled`'s words, no line as wide as its terminal. Each program asks
  its terminal for a status each millisecond: the longest an answer takes is how long
  the program was not read. Beside that the time from the ask to the server's answer,
  the server's memory before it, that of the server, its stand-in and what crosses at
  the peak, looked at each millisecond, and the bytes that cross.

Every process is pinned to a core of its own (`-cpus`: the screen, the program,
the server, the client), by `taskset` on Linux and `cpuset` on FreeBSD; each
workload is made in full before the clock starts; the rows run in turn, each
round starting one row later. A process's CPU is read from `/proc` on Linux,
in ticks of 10 ms, and from `procstat` on FreeBSD; reads are Linux's alone.
`-o` writes each run as a benchmark line for benchstat; `-profile` writes a CPU
profile of each of alterm's processes over each timed window.

```
CGO_ENABLED=0 GOEXPERIMENT=simd go build -trimpath -o /tmp/bench ./bench
/tmp/bench -o /tmp/runs.txt                     every row, measure and workload
/tmp/bench -rows alterm -measure path -rounds 3 -profile /tmp/prof
/tmp/bench -rows alterm,control -measure replace
```

lixenwraith/scratch's `alterm-eval/bench.sh` builds it at refs of a checkout and
runs them in turn, with a copy of the first as the control, for a desktop or
bare metal.

## What it does not say

- tmux writes as it parses and holds a synchronized update around a whole
  redraw alone: its frames read 0.
- The screen takes every byte at once and draws nothing: a real terminal's own
  parsing and drawing come on top, and a slow one holds alterm's frames back,
  where terminal paces them.
- The client's guard is in no figure. It is on the client's core and sleeps through every
  window: what it does falls in the client's start and its end.
- The window is not measured, nor more than one client that draws, nor one session's
  load on another.

## Measured

On Linux, 4 vCPUs of a Xeon at 2.1 GHz in a cloud VM; go1.27.5 with
`GOEXPERIMENT=simd`, as `make release` builds; this version, and tmux 3.8a, each
with 100,000 lines of history. Every process pinned to a core of its own (the
screen 0, the program 1, the server 2, the client 3), the rows in turn six
rounds, each round one row later; medians of the six. A frame's figure is `-`
where the row sends none:

```
                                                              CPU, % of a core
               MB/s in    out frames/s  B/read  program  server its sys client
plain  pty        97.1   98.0        -   2,341     97.0
       alterm      114   4.42      471   3,679     86.0    66.5    50.8   11.8
       control     118   4.74      506   3,813     87.9    67.7    48.5   12.5
       tmux       27.4   28.4        -   4,089     25.5    99.3    19.8    0.0
styled pty        95.0   95.7        -   2,378     98.2
       alterm      111   2.60      232   4,384     88.9    85.0    36.3    6.9
       control     108   2.64      234   4,157     88.2    83.3    37.5    6.8
       tmux       18.2   19.5        -   4,092     22.2    99.6    12.4    0.0
scroll pty        17.7   19.9        -     186     99.5
       alterm     23.4   0.57      824     377     99.3    59.8    34.8   13.9
       control    24.3   0.53      770     405     99.1    60.8    34.8   14.2
       tmux       12.8   3.24        -   3,756     73.8    99.6     9.3    0.0
frames pty         142    142      288   6,615     38.5
       alterm      120   27.7     64.0   5,335     31.1    94.7    55.5    9.9
       control     116   25.6     59.3   5,580     32.5    94.6    52.8    9.8
       tmux       18.4   2.45        -   4,093      7.5    98.3    10.1    0.0
```

The control's median is within 4 % of alterm's in MB/s in, 8 % in frames a second and in bytes a
read, and 5 % in the server's system time: a difference within those is none. Runs apart differ
by more than rows in turn: on one at 2.3 GHz alterm's rows read a fifth to a third higher.

A key to the screen, in milliseconds:

```
          p50    p90    p99    max
pty      0.41   0.53   1.02   1.35
alterm   1.04   1.25   2.44   3.80
control  1.04   1.24   2.28   4.03
tmux     0.85   1.06   2.60   3.44
```

The control's median is within 1 % of alterm's, and its 99th percentile and most within 7 %.

Idle, over 20 s each round: neither alterm's server nor its client woke once,
nor the control's, nor spent a tick of `/proc`'s 10 ms (500 µs a second);
tmux's server woke twice, for its status line, and its client never.

- alterm takes text at the speed of the terminal it reads: 111 to 114 MB/s, 4 times
  tmux's where it is plain and 6 where it is styled, and 1.8 times its short lines.
  tmux's server is a whole core on every workload, and writes every long line it is
  sent on to the screen. The program alone runs slower than under alterm's server: a
  reader that takes the terminal's bytes as they come, the screen here, gets 2.3 KB of
  text a read and wakes its writer the more often.
- tmux 3.4, which this page had until then, took them at 10.2 MB/s, 9.5, 10.2 and 20.6
  on the machine at 2.3 GHz.
- A key reaches the screen 0.6 ms later than on the terminal alone, 0.2 ms
  later than through tmux, whose server writes to the outer terminal itself:
  alterm's goes client, server, program, server, client.

### With a row kept as text and history packed

The build before (v0.28.0), a copy of it and this one ([core.md](core.md#the-core-in-go)), each
with 10,000 lines of history, in turn, pinned, at 2.3 GHz: ten rounds of 64 MiB, eight of keys and
two idle; medians:

```
                                 before      copy      this
plain, MB/s in                      139       132       145
       frames/s                     232       161       543
       server, % of a core         79.2      84.4      62.7
styled, MB/s in                     120       118       142
       frames/s                     120       105       254
       server, % of a core         92.9      94.3      80.6
scroll, MB/s in                    30.6      30.8      31.1
       frames/s                     198       194       800
       server, % of a core         73.9      74.8      54.6
frames, MB/s in                     145       143       146
       server, % of a core         95.3      94.3      94.9
a key to the screen, ms            0.54      0.60      0.59
idle, wakeups/s                       0         0         0
```

- Text comes as fast as the program writes it, which is at 90 to 99 % of its core, and the
  server has a fifth to two fifths of its own to spare: more of its updates find the client
  ready, so the screen is drawn two to four times as often.
- A key costs what it did: fourteen rounds more had 0.75 ms, 0.72 and 0.70.

And this one with 10,000 lines of history, a copy, and with 100,000, the default since; eight
rounds in turn, in a slower hour:

```
                                 10,000      copy   100,000
plain, MB/s in                      113       114       118
       server, % of a core         66.0      68.2      69.2
styled, MB/s in                     106       108       108
       server, % of a core         80.2      80.0      80.6
scroll, MB/s in                    22.4      22.5      22.8
       server, % of a core         60.7      59.1      61.2
frames, MB/s in                     117       113       118
a key to the screen, ms            1.01      1.01      1.03
```

### The client under its guard

This build without the guard, a copy of that, and with it, in turn: twelve rounds of 64 MiB
and three idle, pinned; medians, in which benchstat finds nothing slower with it (MB/s p ≥
0.23, frames/s p ≥ 0.29, a key p = 0.81):

```
                              without      copy      with
plain, MB/s in                    110       108       109
       frames/s                   186       202       203
styled, MB/s in                  94.3      94.4      94.6
       frames/s                   138       118       137
scroll, MB/s in                  19.0      19.1      19.4
       frames/s                   274       280       280
frames, MB/s in                   121       119       120
       frames/s                  51.3      53.8      44.3
a key to the screen, ms          1.00      0.99      1.01
idle, wakeups/s                     0         0         0
```

- Nor does the client spend more. Over 512 MiB a run, as at 64 it is a few of `/proc`'s
  ticks, a frame of `plain` took it 325 us, 318 and 316, and one of `styled` 378, 380 and
  374.

`BenchmarkFrame` of package `client`, which composes a frame and writes none: the build
before, on terminal v0.38.2, a copy of it, and this one, on v0.38.4, twenty rounds in turn on
one core; medians in ns:

```
                                 before      copy      this
one row                             339       337       338
every row                        14,390    14,390    14,380
one row, every row composed       4,943     4,944     4,931
one row, a selection                517       516       512
one row, scrolled back            5,011     5,096     4,968
one row, a link                     745       743       739
every row, a link                23,290    23,320    23,380
one row, colors set                 872       881       873
every row, colors set            47,720    47,610    47,710
one row, underlines by index        994       994       977
every row, underlines by index   45,300    45,460    44,840
one row, reversed                   964       966       971
every row, reversed              54,380    54,570    54,570
every row, in the mode            9,907     9,907     9,913
```

- No frame is slower by more than 0.7 %, where the copy is by up to 1.7, and none allocates.

### A session searched without end

The `search` row beside `alterm`, with 10,000 lines of history, of the build before (v0.28.0)
and of this one: medians of six rounds of 64 MiB in turn, each process on a core of its own and
then on any (`-cpus ''`), where the server has several:

```
                    a core each                      any core
                before          this            before          this
MB/s in     alterm search   alterm search   alterm search   alterm search
plain          136    138      144    147     91.4   83.5      117    103
styled         116    118      147    144     92.8   82.3      121    111
scroll        30.6   30.3     30.6   30.6     24.8   24.1     31.9   30.6
frames         141    143      144    144      132    126      134    127
a key, ms     0.50   0.42     0.63   0.49     0.60   0.47     0.62   0.47
```

- On one core the searches take what the server has to spare. With more they run beside the
  session: `plain` loses 12 % of its speed to the lock their steps hold and `styled` 8, `scroll`
  4 and `frames` 5, and each is faster with them than the build before was without, but `frames`.
- A key loses nothing: a step holds the session some 10 us at 80 columns, where history is no
  longer than this. It comes 0.1 ms sooner even, as the searches keep the server awake. One
  build's runs of it part by as much, and so do the two builds here.

## Where the time goes

CPU profiles of alterm's processes over three more timed rounds of each
workload (`-profile`), as shares of each process's samples, at 2.3 GHz with
10,000 lines of history:

- The program writes every workload in `write(2)` alone: the line discipline
  turning each LF into CR LF and waking the reader. It holds a core on text
  alone on the terminal (99 %) and 90 % of one or more under alterm, so no
  reader of a pseudo-terminal takes text much faster here, and on short lines it
  caps every row at 22 to 32 MB/s.
- The server's read of the program's terminal, a system call a read: 72 % of
  its samples on `plain`, 45 % on `styled`, 50 % on `scroll`, 58 % on `frames`,
  which come raw, 6 KB a read. There the server is the bound, at 95 % of its
  core and over half of it in the kernel, and alterm takes frames at 144 MB/s to
  the 169 of the program alone.
- The core's `Feed`: 23 % on `plain`, 52 % on `styled`, 42 % on `frames` (SGR's
  parameters, `param`, 13 %) and on `scroll`, where a line feed is half of it:
  the row packed into history (`keep`) 12 %, the screen's row numbers moved and a
  row erased the rest. The session's collection, its updates and the socket are
  6 % or less; the client 3 to 8 % of a core, on `frames` over half of that in its
  writes.

`BenchmarkThroughput` ([server.md](server.md)) runs unpinned, `cat`, the server and the test
sharing four cores, and takes `styled`'s kind of text at 94 to 116 MB/s, for the 147 of a server
on a core of its own, 43 % of which is `Feed`.
