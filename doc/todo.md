# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## FreeBSD is run in qemu alone

- Priority: P2
- Affected files: `core/coretest/`, `server/`

`make verify` passes on FreeBSD 15.1 in qemu under its own make, and the pty
and server tests with `-race`, as root and as a user. The cases' check against
tmux skips there with no tmux, and nothing is measured there but a terminal's
reads and a session's start, under emulation, where its leader nearly doubles it.
Closes with that check run on FreeBSD, and the benchmarks, bench and the start
on bare metal (lixenwraith/scratch's `alterm-eval/bench.sh`).

## A cluster keeps its first rune alone

- Priority: P2, after terminal's cell holds a cluster
- Affected files: `core/vt/`, `core/coretest/`

A cluster takes the cell, or the pair, of its first rune, and its marks are
dropped: terminal's cell holds one rune. Closes, once it holds a cluster as an
id past U+10FFFF, with the marks kept and their case in tier 1.

## The cursor's shape, the bell and a copy nested stop at the client

- Priority: P2
- Affected files: `client/`

`State.Cursor`, a bell rung in the session shown and, nested, a selection's
text reach no screen or clipboard: `terminal.Terminal` sets no cursor shape,
rings nothing and copies nothing to the terminal it runs in. Closes, once
terminal has the three, with the client passing on the shown program's shape
and bell, and a selection copied as in the window.

## The second tier

- Priority: P2
- Affected files: `core/vt/`, `core/coretest/`

OSC 4, 8, 10, 11 and 52, DECRQM, the key protocol's flags kept by screen,
history erased by ED 3 and a screen reflowed on resize have no case and no
code; a link and an underline's color need a plane beside the cells. Closes
with tier 2's cases and a core that passes them.

## What esctest and vttest find the core lacks

- Priority: P2
- Affected files: `core/vt/`, `core/coretest/`

The core in Go passes 233 of esctest's 640 tests, and each it fails asks for
what `esctestApart` in `core/coretest` names; vttest's walk differs from tmux
where `vttestApart` says. Owed, by the tests each holds back, past a window's
operations and attributes past a VT220's, which no core owes:

- left and right margins, DECLRMM and DECSLRM: 94
- DECRQSS, DECRQM, DECDSR, XTSAVE and XTREPORTSGR (DECRQM is tier 2's): 66
- the rectangular areas, DECCARA, DECRARA, DECCRA, DECFRA, DECERA, DECSERA: 51
- colors set and read, OSC 4, 5, 10 to 19, 104 to 119 (4, 10, 11 tier 2's): 47
- selective erase and protection, DECSCA, DECSED, DECSEL, SPA, EPA: 22
- CNL, CPL, HPA, HPR, VPR and CHT: 17
- DECALN, DECBI, DECFI, DECIC and DECDC: 14, and vttest's first screens
- reverse wraparound, modes 45 and 1045: 10
- 132 columns, DECCOLM and modes 40 and 41: 4, and vttest's clear leaving them
- newline mode, LNM: 1; VT52 mode: vttest's four screens of it
- tier 1, for the core's owner: the alternate screen of 47 is erased as it is
  shown, where xterm keeps what it held

Closes as each line's case lands at its tier and its row of `esctestApart` or
`vttestApart` goes.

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
