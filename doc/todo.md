# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## The window neither scrolls back nor selects

- Priority: P1
- Affected files: `view/`, `client/`, `cmd/alterm/`

The window shows the client as the terminal does and no more: nothing scrolls
back, selects or copies, and its cursor is unseen on an erased cell, which it
draws reversed while a core erases a cell with no foreground. Closes with
history scrolled by the wheel and by keys, a selection by the pointer copied
through the window's `Copy`, a paste, and the cursor seen on any cell.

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

## A cluster keeps its first rune alone

- Priority: P2, after terminal's cell holds a cluster
- Affected files: `core/vt/`, `core/coretest/`

A cluster takes the cell, or the pair, of its first rune, and its marks are
dropped: terminal's cell holds one rune. Closes, once it holds a cluster as an
id past U+10FFFF, with the marks kept and their case in tier 1.

## Nothing is measured end to end

- Priority: P1
- Affected files: `bench/`

An update's making and a session's throughput to its core are measured
([server.md](server.md)), a core alone ([core.md](core.md)) and a client's frame
([client.md](client.md)). Closes with the throughput of the whole path from a
program's write to a client's frame, the time from a key to the screen, and the
figures kept in `doc/` beside what they measure.

## A frame of type 0 reads as none

- Priority: P2
- Affected files: `wire/`

`wire.Next` returns type 0 both for bytes that hold no whole frame yet and for a
whole frame whose type byte is 0, so a reader that reads on at 0 holds a frame
it will never act on; the server tells the two apart by the bytes Next took.
Closes with Next refusing a frame of type 0 as `ErrFrame`.

## A program is told of no key's release

- Priority: P2
- Affected files: `client/`

A client never asks its terminal for releases, so a program whose key flags
ask for event types gets presses alone. Closes with `SetKeyReport` asked for
releases while the shown program's flags ask for them, and given up after.

## The cursor's shape and the bell stop at the client

- Priority: P2
- Affected files: `client/`

`State.Cursor` and a bell rung in the session shown reach no screen:
`terminal.Terminal` sets no cursor shape and rings nothing. Closes, once
terminal has both, with the client passing on the shown program's.

## An update's parse allocates

- Priority: P2
- Affected files: `wire/`

`wire.Parse` makes the message and its marks anew: three allocations an
update, a client's only ones a frame. Closes with an update parsed into one
the receiver keeps.

## The second tier

- Priority: P2
- Affected files: `core/vt/`, `core/coretest/`

OSC 4, 8, 10, 11 and 52, DECRQM, the key protocol's flags kept by screen,
history erased by ED 3 and a screen reflowed on resize have no case and no
code; a link and an underline's color need a plane beside the cells. Closes
with tier 2's cases and a core that passes them.

## The cases are checked against tmux alone

- Priority: P2
- Affected files: `core/coretest/`

21 cases are marked `apart`, where tmux differs from xterm or its capture
cannot show the screen, and tmux reads no styles back. Closes with esctest and
vttest run against a core through a pseudo-terminal, as gates that skip where
they are not installed.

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
