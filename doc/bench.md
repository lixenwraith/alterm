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
  new` runs it, with no settings read, the session running the program.
- `control`: `alterm` again, the A/A control.
- `tmux`: its server with the program in a session of the screen's size, and its
  client nested on the screen; `history-limit 10000`, as alterm keeps, and `RGB`
  in `terminal-features`, so it sends colors as alterm does. Left out where no
  tmux is installed.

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
- The window is not measured, nor more than one client or session.

## Measured

On Linux, 4 vCPUs of a Xeon at 2.1 GHz in a cloud VM; go1.27.5 with
`GOEXPERIMENT=simd`, as `make release` builds; v0.5.0's packages and tmux 3.4.
Every process pinned to a core of its own (the screen 0, the program 1, the
server 2, the client 3), the rows in turn six rounds, each round one row later;
medians of the six. A frame's figure is `-` where the row sends none:

```
                                                              CPU, % of a core
               MB/s in    out frames/s  B/read  program  server its sys client
plain  pty        76.5   77.2        -   1,445     98.6
       alterm     90.6   2.40      256   2,944     91.4    76.0    27.5    6.2
       control    94.4   2.37      254   2,891     90.3    76.1    30.5    6.5
       tmux       7.37   7.71        -   4,089     14.9    98.6     6.3    0.0
styled pty        72.7   73.2        -   1,722     98.2
       alterm     82.9   2.23      197   2,933     89.9    84.1    24.4    5.1
       control    79.5   1.86      166   3,531     87.1    86.8    23.0    5.0
       tmux       7.22   7.83        -   4,090     14.5    98.7     5.6    0.0
scroll pty        15.0   16.9        -     100     98.8
       alterm     20.1   0.25      360     403     98.1    65.6    20.7    5.9
       control    19.9   0.27      389     422     98.0    64.8    21.1    6.4
       tmux       6.75   1.60        -   3,878     62.2    98.9     6.6    0.0
frames pty         159    159      322   7,884     45.1
       alterm      128   27.0     59.6   6,296     38.8    94.6    50.8    9.0
       control     129   26.4     59.0   6,284     39.5    93.9    56.0    9.7
       tmux       14.0   14.7        -   4,091      5.6    98.7     9.3    0.0
```

The control's median is 1.0 to 4.2 % from alterm's in MB/s in, up to 16 % in
frames a second and 20 % in bytes a read (`styled`), up to 11 % in the server's
system time: a difference within those is none.

A key to the screen, in milliseconds:

```
          p50    p90    p99    max
pty      0.21   0.34   0.74   1.52
alterm   0.84   1.05   2.68   3.54
control  0.81   1.04   2.85   3.05
tmux     0.51   0.70   2.19   2.77
```

The control's median is 1.7 to 6.3 % from alterm's but for the most, 14 %.

Idle, over 20 s each round: neither alterm's server nor its client woke once,
nor the control's, nor spent a tick of `/proc`'s 10 ms (500 µs a second);
tmux's server woke twice, for its status line, and spent a tick in two rounds
of six; its client never woke.

- alterm takes text at the speed of the terminal it reads: 83 to 91 MB/s, 11
  to 12 times tmux's, whose server is a whole core on every workload, as it
  writes every line it is sent on to the screen. The program alone runs slower
  than under alterm's server: a reader that takes the terminal's bytes as they
  come, the screen here, gets 1.4 to 1.7 KB of text a read and wakes its writer
  the more often.
- A key reaches the screen 0.6 ms later than on the terminal alone, 0.3 ms
  later than through tmux, whose server writes to the outer terminal itself:
  alterm's goes client, server, program, server, client.

## Where the time goes

CPU profiles of alterm's processes over three more timed rounds of each
workload (`-profile`), as shares of each process's samples:

- The program writes every workload in `write(2)` alone: the line discipline
  turning each LF into CR LF and waking the reader. It holds a core on text
  (98 %), so no reader of a pseudo-terminal takes text faster here, and on
  short lines it caps every row at 15 to 20 MB/s.
- The server's read of the program's terminal, a system call a read: 22 % of
  its samples on `styled`, 34 % on `plain`, 32 % on `scroll`, 56 % on `frames`,
  which come raw, 6.3 KB a read. There the server is the bound, at 95 % of its
  core and half of it in the kernel, and alterm takes frames at 128 MB/s to the
  program's 159 alone.
- The core's `Feed`: 64 % on `plain` (`put`, writing cells, 42 %), 77 % on
  `styled`, 44 % on `frames` (SGR's parameters, `param`, 13 %), 63 % on
  `scroll`, where a line feed's moving of the screen's row numbers and the row
  it erases (`scrollUp`, `recycle`) are 47 %. The session's collection, its
  updates and the socket are under 5 %; the client 4 to 11 % of a core, half
  of it in its reads and writes.

The session that took 45 MB/s from its terminal to its core over a core of 130
to 370 (`BenchmarkThroughput`, [server.md](server.md)) is a server whose time
goes to `Feed` and its terminal's reads, behind a writer that holds a core
itself: the core parses `styled` at 130 MB/s in the session, 64 % of a core for
83 MB/s. That benchmark runs unpinned, `cat`, the server and the test sharing
four cores, and here took 42 to 63 MB/s. Unpinned (`-cpus ''`), three rounds of
`styled`: the program alone 97 MB/s; alterm 68 MB/s, its server at 96 % of a
core and its client drawing 623 frames a second for 197 pinned.
