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
- `search`: `alterm` with a second client on the client's core, which has every line of the
  session searched for a text none holds, again as each answer comes. It takes one update
  and acknowledges none, so it costs the server its searches alone. It never idles, and
  `idle` leaves it out.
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
- The window is not measured, nor more than one client that draws, nor one session's
  load on another.

## Measured

On Linux, 4 vCPUs of a Xeon at 2.1 GHz in a cloud VM; go1.27.5 with
`GOEXPERIMENT=simd`, as `make release` builds; this version, and tmux 3.4.
Every process pinned to a core of its own (the screen 0, the program 1, the
server 2, the client 3), the rows in turn six rounds, each round one row later;
medians of the six. A frame's figure is `-` where the row sends none:

```
                                                              CPU, % of a core
               MB/s in    out frames/s  B/read  program  server its sys client
plain  pty        79.1   79.8        -   1,508     97.5
       alterm      100   3.08      328   2,537     92.3    68.7    31.7    6.4
       control    96.7   3.20      341   2,661     91.7    70.6    29.2    7.8
       tmux       7.91   8.27        -   4,090     15.6    99.1     6.3    0.0
styled pty        75.6   76.1        -   1,615     97.9
       alterm     88.4   1.84      164   3,165     87.7    85.8    24.2    4.7
       control    92.7   2.22      198   3,019     90.4    86.0    23.0    4.6
       tmux       7.69   8.34        -   4,090     14.1    99.2     5.8    0.0
scroll pty        15.6   17.5        -      98     99.2
       alterm     21.5   0.27      386     423     98.0    65.1    20.6    5.5
       control    20.6   0.28      404     421     98.0    65.2    21.8    6.1
       tmux       7.96   1.88        -   3,957     63.3    99.3     7.0    0.0
frames pty         148    148      301   8,404     44.2
       alterm      125   26.3     57.4   6,223     37.4    93.7    47.1    8.5
       control     139   25.8     58.6   6,670     39.0    95.8    53.8    8.1
       tmux       14.9   15.7        -   4,092      5.6    98.7     9.9    0.0
```

The control's median is 3.3 to 4.9 % from alterm's in MB/s in on text and 11 %
on `frames`, up to 21 % in frames a second (`styled`), 7 % in bytes a read and
14 % in the server's system time: a difference within those is none. A run of
v0.5.0's packages an hour before read alterm's text at 79 to 94 MB/s: runs
apart differ by more than rows in turn.

A key to the screen, in milliseconds:

```
          p50    p90    p99    max
pty      0.27   0.38   1.03   1.89
alterm   0.74   0.99   2.48   2.77
control  0.74   0.93   2.06   2.72
tmux     0.48   0.64   1.35   2.60
```

The control's median is within 6 % of alterm's but for the 99th percentile,
17 %.

Idle, over 20 s each round: neither alterm's server nor its client woke once,
nor the control's, nor spent a tick of `/proc`'s 10 ms (500 µs a second);
tmux's server woke twice, for its status line, and its client never.

- alterm takes text at the speed of the terminal it reads: 88 to 100 MB/s, 11
  to 13 times tmux's, whose server is a whole core on every workload, as it
  writes every line it is sent on to the screen. The program alone runs slower
  than under alterm's server: a reader that takes the terminal's bytes as they
  come, the screen here, gets 1.5 to 1.6 KB of text a read and wakes its writer
  the more often.
- A key reaches the screen 0.5 ms later than on the terminal alone, 0.3 ms
  later than through tmux, whose server writes to the outer terminal itself:
  alterm's goes client, server, program, server, client.

### A session searched without end

The `search` row beside `alterm` and its control, on a Xeon at 2.3 GHz with 10,000 lines of
history: medians of eight rounds of 64 MiB, each process on a core of its own and then on
any (`-cpus ''`), where the server has several:

```
              a core each              any core
MB/s in    alterm control search   alterm control search
plain         102    87.8   91.0     67.6    63.7   54.4
styled       90.5    89.8   91.4     61.2    63.7   58.1
scroll       24.2    25.6   22.9     16.8    16.7   15.9
frames        108     119    124      106     102   98.6
a key, ms    0.72    0.79   0.65     0.76    0.74   0.69
```

- On one core the searches take what the server has to spare, and no workload reads outside
  what the control does. With more they run beside the session, and `plain` loses 15 to 20
  % of its speed to the lock their steps hold, the rest some 5 %.
- A key loses nothing: a step holds the session 23 us at 80 columns, 40 at these 240.

## Where the time goes

CPU profiles of alterm's processes over three more timed rounds of each
workload (`-profile`), as shares of each process's samples:

- The program writes every workload in `write(2)` alone: the line discipline
  turning each LF into CR LF and waking the reader. It holds a core on text
  (98 %), so no reader of a pseudo-terminal takes text faster here, and on
  short lines it caps every row at 16 to 22 MB/s.
- The server's read of the program's terminal, a system call a read: 24 % of
  its samples on `styled`, 32 % on `plain`, 26 % on `scroll`, 55 % on `frames`,
  which come raw, 6.2 KB a read. There the server is the bound, at 94 % of its
  core and half of it in the kernel, and alterm takes frames at 125 MB/s to the
  program's 148 alone.
- The core's `Feed`: 65 % on `plain` (`put`, writing cells, 41 %), 75 % on
  `styled`, 45 % on `frames` (SGR's parameters, `param`, 14 %), 70 % on
  `scroll`, where a line feed's moving of the screen's row numbers and the row
  it erases (`scrollUp` with `recycle`) are 40 %. The session's collection, its
  updates and the socket are 3 % or less; the client 4 to 9 % of a core, a third
  to two thirds of it in its reads and writes.

The session that took 45 MB/s from its terminal to its core over a core of 130
to 370 (`BenchmarkThroughput`, [server.md](server.md)) is a server whose time
goes to `Feed` and its terminal's reads, behind a writer that holds a core
itself: the core parses `styled` at about 140 MB/s in the session, 64 % of a
core for 88 MB/s. That benchmark runs unpinned, `cat`, the server and the test
sharing four cores, and here took 42 to 63 MB/s. Unpinned (`-cpus ''`), three
rounds of `styled`: the program alone 82 MB/s; alterm 62 MB/s, its server at 93
% of a core and its client drawing 664 frames a second for 164 pinned.
