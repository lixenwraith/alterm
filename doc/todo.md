# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## The core passes the first tier alone

- Priority: P1
- Affected files: `core/vt/`, `core/coretest/`

`core/vt` parses a byte at a time, 36 MB of plain text a second, moves every row
at a scroll and passes tier 0. Closes with a table-driven parser that takes
plain text a run at a time, the screen as a ring of rows, tier 1 passed, no
allocation in `Feed`, and its throughput measured on text, on styled text and
on a full-screen program's frames.

## No client draws

- Priority: P1
- Affected files: `client/`, `view/`, `cmd/alterm/`, `config/`

`client.Run` returns an error. Closes with a client that reaches or starts the
server, keeps each session's screen by `Update.Apply`, draws it with a strip of
tabs nested in a terminal, sends its keys, pointer and pastes as events, and
reads its settings from one TOML file through `lixenwraith/toml`.

## The window shows no session

- Priority: P1, after the client
- Affected files: `view/`, `cmd/alterm/`

The window opens and has no client behind it; nothing scrolls back, selects or
copies. Closes with the client in the window, history scrolled by the wheel and
by keys, a selection by the pointer copied through the window's `Copy`, and a
paste.

## A program's last output can be lost on FreeBSD

- Priority: P1
- Affected files: `pty/`

FreeBSD revokes a terminal as its session's leader exits, and flushes the output
of a terminal revoked: what the leader wrote and the master has not read yet is
dropped. In qemu, under load, `sh -c 'echo hello'` lost it 2 runs in 200, and
none where it slept 50 ms after; Linux keeps it. Closes with the program
started under a leader of the server's that leaves the session only once the
terminal's output is read (`TIOCOUTQ` at 0).

## FreeBSD is run in qemu alone

- Priority: P2
- Affected files: `core/coretest/`, `server/`

`make verify` passes on FreeBSD 15.1 in qemu under its own make, and the pty
and server tests with `-race`, as root and as a user. The cases' check against
tmux skips there with no tmux, and nothing is measured there but a terminal's
reads. Closes with that check run on FreeBSD, and the benchmarks on bare metal.

## A wide rune takes one cell

- Priority: P1, after terminal's cell bits
- Affected files: `core/vt/`, `core/coretest/`

A core gives every rune one cell: terminal's cell has no bit yet for a wide
rune or its spacer. Closes, once terminal has them, with wide runes in two
cells and a cluster in one, by the width table terminal draws by, and their
cases in tier 1.

## Nothing is measured past the server

- Priority: P1
- Affected files: `bench/`

An update's making and a session's throughput to its core are measured
([server.md](server.md)); no benchmark holds a core alone or a client. Closes
with the throughput of a core alone and of the whole path from a program's
write to a client's frame, the time from a key to the screen, and the figures
kept in `doc/` beside what they measure.

## A frame of type 0 reads as none

- Priority: P2
- Affected files: `wire/`

`wire.Next` returns type 0 both for bytes that hold no whole frame yet and for a
whole frame whose type byte is 0, so a reader that reads on at 0 holds a frame
it will never act on; the server tells the two apart by the bytes Next took.
Closes with Next refusing a frame of type 0 as `ErrFrame`.

## The second tier

- Priority: P2
- Affected files: `core/vt/`, `core/coretest/`

OSC 4, 8, 10, 11 and 52, DECRQM, the key protocol's flags kept by screen, and a
screen reflowed on resize have no case and no code; a link and an underline's
color need a plane beside the cells. Closes with tier 2's cases and a core that
passes them.

## The cases are checked against tmux alone

- Priority: P2
- Affected files: `core/coretest/`

tmux differs from xterm on three cases, marked `apart`, and reads no styles
back. Closes with esctest and vttest run against a core through a
pseudo-terminal, as gates that skip where they are not installed.

## Windows

- Priority: P2
- Affected files: `pty/`, `server/`, `cmd/alterm/`

Every package builds for Windows and nothing runs there: no ConPTY, no named
pipe, and a gui build linked with a console. Closes with a session on ConPTY,
the server on a named pipe of the user's own, and `make gui` linked
`-H=windowsgui`, taking its parent's console where it has one.

## A server is replaced only by ending its sessions

- Priority: P3
- Affected files: `server/`

A new version of the server starts with no session of the old one's. Closes
with the old server handing its pseudo-terminals and each core's screen to the
new one over the socket.

## A core in another language

- Priority: P3
- Affected files: `core/`, `doc/core.md`

The boundary is flat and nothing stands behind a C ABI yet. Closes with the
header of the functions `doc/core.md` names, a wrapper that implements
`core.Core` over them, and the suite run through it.
