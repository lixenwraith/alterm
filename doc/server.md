# The server

What `alterm -server` does between its socket and its sessions. Package `server`
holds it, package `pty` the programs it runs; [wire.md](wire.md) holds what it
says.

## Its socket and its life

- The socket's directory is made the user's alone, mode 0700; one that exists
  owned by another user, or that its group or others can reach, is refused. The
  server holds the directory open and locked (`flock`) while it runs, so a second
  server finds it and leaves.
- Each peer's user is read from the kernel (`SO_PEERCRED` on Linux,
  `LOCAL_PEERCRED` on FreeBSD) and any other user's is closed before a Hello.
- `alterm -server` makes the socket, then starts itself again in a session of its
  own, with no terminal, `/` its directory and nothing open but the socket, the
  lock and `/dev/null`, and returns: a client that ran it can connect at once.
  Where a server holds the socket already, it returns at once.
- It ends once it holds no session and no client, or ten seconds after it starts
  where no client came.

## Sessions

- A session is a program on a pseudo-terminal and a core of `cfg.History` lines.
  Its program is the terminal's foreground job, in a session of its own with the
  terminal as its controlling one, nothing else open, its signals at their
  default though the server ignores some (as under `nohup`),
  `TERM=xterm-256color` and `COLORTERM=truecolor`, and none of what named the
  terminal the server was started in (`TMUX`, `TERM_PROGRAM`).
- On Linux the program leads its session. FreeBSD drops what a terminal holds
  unread as its session's leader exits, so there the server's binary, run again,
  leads it, and the program is its child, in its group: the leader leaves once
  the program has ended and the terminal holds nothing unread (`TIOCDRAIN`), with
  the program's status, and passes it the hang-up that reaches the leader alone.
- One reader a session reads the terminal through Go's poller, so no thread
  waits in a read, and feeds the core 64 KiB at most under the session's lock.
  The core's answers and the clients' input queue for the program, past 1 MiB
  waiting dropped, and a writer sends them as the program takes them.
- A session takes the size of the client that typed last: one that joins keeps
  it until it types.
- Its program's end, by its exit or a `Kill`'s hang-up, is sent each client once
  the rows it is owed are, as an `Exited` with the status a shell reports.

## Updates

- Each client is owed, for each session, the rows changed since its last update
  and the lines scrolled since. A scroll moves those marks up with the rows, so a
  row changed and then scrolled is owed where it lies.
- An update reads the owed rows from the core as it is made. One is in flight a
  client: the next goes once an `Ack` names it, carrying all that changed
  meanwhile, so a client that never acknowledges is sent nothing more and costs
  its marks alone.
- While the program holds a synchronized update open (mode 2026) the updates
  wait, up to 150 ms.

## Input

A client's events are sent through terminal's encoders as the modes the program
set ask: keys by `AppendKey` with its cursor-key mode and key-protocol flags,
pastes by `AppendPaste` bracketed or not, focus by `AppendFocus` with mode 1004
alone, and pointer events by `AppendMouse`, in SGR's form with 1006, only as
1000, 1002 or 1003 ask: presses and releases, drags, every move.

## Measured

Linux, 4 vCPUs of a Xeon at 2.1 GHz, `go test -bench`, the median of five runs.

An update's making at 240x66, `BenchmarkUpdate`, no allocation:

```
change          ns/update   bytes/update
one row               252          2,975
every row           8,155        190,175
a line scrolled       277          2,975
```

A session's throughput from its terminal's read to its core, `BenchmarkThroughput`:
a program writing 16 MiB of text, words of 1 to 9 letters, one in six colored, in
lines of 20 to 200 columns, at 240x66. v0.3.0's core took 80 % of it in `Feed`,
most of that moving every row at each line feed; v0.4.0's moves row numbers. On
4 vCPUs of a Xeon at 2.3 GHz, the two builds and a copy of the first in turn six
rounds, benchstat's medians in MB/s:

```
client                    v0.3.0   v0.4.0
none                       11.99    44.90
one acknowledging each     11.18    45.98
```

A session's start, from an `Attach` to the update that first shows `/bin/sh`'s
prompt, the median of four rounds of 60 with the two builds in turn: on FreeBSD
15.1 in qemu under emulation, 133 ms where the shell leads its session and 244 ms
under the leader, which adds a start of Go and a fork; on Linux, 1.4 ms.

A FreeBSD terminal starts at 38400 baud, Linux's, where its own is 9600: its
output queue holds two seconds at its speed. On FreeBSD 15.1 in qemu, 4 MiB that
`cat` writes take a master 2,995 reads at 9600 and 958 at 38400 (Linux: 928).
