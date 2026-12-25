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
- The client's guard is in no figure. It is on the client's core and sleeps through every
  window: what it does falls in the client's start and its end.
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
plain  pty        96.0   96.8        -   2,192     96.5
       alterm      102   1.61      172   4,609     84.4    88.5    37.5    5.1
       control     104   1.53      163   4,933     85.5    88.9    35.3    5.0
       tmux       7.68   8.02        -   4,090     12.6    99.6     7.3    0.0
styled pty        82.5   83.1        -   2,129     97.5
       alterm     89.2   1.31      116   4,994     83.0    93.3    34.7    4.0
       control    90.9   1.45      130   4,886     82.9    92.3    28.9    4.1
       tmux       7.07   7.67        -   4,090     12.0    99.7     6.9    0.0
scroll pty        15.5   17.3        -     153     99.0
       alterm     18.6   0.20      287     512     98.8    79.3    16.5    6.2
       control    18.6   0.17      246     520     98.2    79.9    15.4    5.7
       tmux       6.58   1.52        -   4,048     56.4    99.6     7.8    0.0
frames pty         135    135      274   6,366     36.5
       alterm      114   28.4     64.8   5,464     30.6    93.6    55.1   11.0
       control     113   27.7     65.9   5,463     31.0    92.6    53.5   11.7
       tmux       15.0   15.7        -   4,092      7.0    99.3     9.7    0.0
```

The control's median is within 2.2 % of alterm's in MB/s in, 14 % in frames a second
(`scroll`), 7 % in bytes a read and 17 % in the server's system time: a difference within
those is none. Runs apart differ by more than rows in turn: on another such machine the
program alone had a key on the screen in 0.27 ms, for 0.44 below.

A key to the screen, in milliseconds:

```
          p50    p90    p99    max
pty      0.44   0.57   0.83   1.64
alterm   1.11   1.34   1.90   2.77
control  1.10   1.35   2.02   2.91
tmux     0.69   0.91   1.44   2.52
```

The control's median is within 1 % of alterm's, and its 99th percentile and most within 7 %.

Idle, over 20 s each round: neither alterm's server nor its client woke once,
nor the control's, nor spent a tick of `/proc`'s 10 ms (500 µs a second);
tmux's server woke twice, for its status line, and its client never.

- alterm takes text at the speed of the terminal it reads: 89 to 102 MB/s, 13
  times tmux's, whose server is a whole core on every workload, as it writes
  every line it is sent on to the screen. The program alone runs slower than
  under alterm's server: a reader that takes the terminal's bytes as they come,
  the screen here, gets 2.1 to 2.2 KB of text a read and wakes its writer the
  more often.
- A key reaches the screen 0.7 ms later than on the terminal alone, 0.4 ms
  later than through tmux, whose server writes to the outer terminal itself:
  alterm's goes client, server, program, server, client.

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

The `search` row beside `alterm` and its control, with 10,000 lines of history: medians of
eight rounds of 64 MiB, each process on a core of its own and then on any (`-cpus ''`),
where the server has several:

```
              a core each              any core
MB/s in    alterm control search   alterm control search
plain        99.3     100    100     70.8    69.2   60.4
styled       82.3    82.7   82.6     66.6    67.6   58.9
scroll       18.0    17.5   17.9     15.7    15.5   14.4
frames        107     112    110     94.8    94.9   93.1
a key, ms    1.08    1.09   0.75     0.87    0.88   0.60
```

- On one core the searches take what the server has to spare, and no workload reads outside
  what the control does. With more they run beside the session: `plain` and `styled` lose
  12 to 15 % of their speed to the lock their steps hold, `scroll` 8 and `frames` 2.
- A key loses nothing: a step holds the session 23 us at 80 columns, 40 at these 240. It
  comes 0.3 ms sooner even, as the searches keep the server awake.

## Where the time goes

CPU profiles of alterm's processes over three more timed rounds of each
workload (`-profile`), as shares of each process's samples:

- The program writes every workload in `write(2)` alone: the line discipline
  turning each LF into CR LF and waking the reader. It holds a core on text
  alone on the terminal (97 to 99 %) and 83 % of one or more under alterm, so
  no reader of a pseudo-terminal takes text much faster here, and on short
  lines it caps every row at 16 to 19 MB/s.
- The server's read of the program's terminal, a system call a read: 27 % of
  its samples on `styled`, 37 % on `plain`, 20 % on `scroll`, 60 % on `frames`,
  which come raw, 5.5 KB a read. There the server is the bound, at 94 % of its
  core and over half of it in the kernel, and alterm takes frames at 114 MB/s
  to the program's 135 alone.
- The core's `Feed`: 60 % on `plain` (`put`, writing cells, 39 %), 71 % on
  `styled`, 38 % on `frames` (SGR's parameters, `param`, 10 %), 77 % on
  `scroll`, where a line feed's moving of the screen's row numbers and the row
  it erases (`scrollUp` with `recycle`) are 47 %. The session's collection, its
  updates and the socket are 3 % or less; the client 4 to 11 % of a core, up to
  half of it in its reads and writes.

The session that took 45 MB/s from its terminal to its core over a core of 130
to 370 (`BenchmarkThroughput`, [server.md](server.md)) is a server whose time
goes to `Feed` and its terminal's reads, behind a writer that holds a core
itself: the core parses `styled` at about 135 MB/s in the session, 66 % of a
core for 89 MB/s. That benchmark runs unpinned, `cat`, the server and the test
sharing four cores, and here took 45 to 58 MB/s. Unpinned (`-cpus ''`), three
rounds of `styled`: the program alone 97 MB/s; alterm 69 MB/s, its server at 95
% of a core and its client drawing 673 frames a second for 116 pinned.
