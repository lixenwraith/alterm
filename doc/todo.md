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

## No program runs

- Priority: P1
- Affected files: `pty/`, `server/`

Nothing opens a pseudo-terminal or owns a session. Closes with a program
started on one on Linux and FreeBSD, read through Go's poller; the server on
its socket, the directory the user's alone and each peer's user checked;
sessions listed, attached, detached and killed; one update in flight a client;
input encoded by terminal's encoders; the server started by the first client
and gone with the last session.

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

## Nothing is run on FreeBSD

- Priority: P1
- Affected files: `Makefile`, `pty/`, `server/`

Every build crosses to FreeBSD and none has run there; the Makefile has run
under GNU make alone. Closes with `make verify` and the tests on FreeBSD 15,
and what the run finds as items of their own.

## A wide rune takes one cell

- Priority: P1, after terminal's cell bits
- Affected files: `core/vt/`, `core/coretest/`

A core gives every rune one cell: terminal's cell has no bit yet for a wide
rune or its spacer. Closes, once terminal has them, with wide runes in two
cells and a cluster in one, by the width table terminal draws by, and their
cases in tier 1.

## Nothing is measured

- Priority: P1
- Affected files: `bench/`

No benchmark holds a hot path. Closes with the throughput of a core alone and
of the whole path from a program's write to a client's frame, the time from a
key to the screen, and the figures kept in `doc/` beside what they measure.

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
