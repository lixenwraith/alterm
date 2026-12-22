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

## A client killed outright leaves its terminal's keys in full

- Priority: P2, after terminal guards any terminal
- Affected files: `client/`

SIGKILL, SIGQUIT and a panic off the client's own goroutine leave the outer
terminal raw and its key protocol on, and a shell there reads no key. Closes
once terminal's guard, which restores a console alone, restores any terminal
(its item on a program's own panic), with the client asking for it.

## Nested in Alacritty, a layout that is not Latin has no Ctrl chords

- Priority: P2
- Affected files: `client/`, `server/`

Alacritty 0.13 reports a key in full with no base-layout key, so Ctrl+г is a
`г` with Ctrl: no legacy control byte is made of it and `ctrl_b` is not found,
where the legacy form it sent before was ^U and ^B. kitty reports the base key
and works. Closes with a setting that asks for legacy keys, or with Alacritty
reporting the key.

## The window's text has one size

- Priority: P2, after terminal's window takes a cell size from its program
- Affected files: `cmd/alterm/`, `client/`, `config/`

A line is 24 pixels tall on any display. terminal's window zooms by chords it
keeps for itself, which no setting moves, so it is given no range to zoom in.
Closes once it takes a cell size from its program, with `zoom_in`, `zoom_out` and
`zoom_reset` as commands bound like any other.

## On Windows no key fills the screen

- Priority: P3, after terminal's window does it by a call
- Affected files: `cmd/alterm/`, `client/`, `config/`

terminal's window fills the screen there by F11 and Alt+Enter, chords it keeps for
itself, which no setting moves, so it is told to leave them and they are the
program's. Closes once it does so by a call, with `fullscreen` a command bound like
any other.

## A cursor goes ahead of its frame where the last was under 1 ms before

- Priority: P2, after terminal keeps it for the frame
- Affected files: `client/`

terminal takes a cursor's call within a millisecond of a frame for that frame's
and sends it at once, so the next frame's goes alone, over the old cells, and
that frame waits for its write: 19 frames of 20 where a program writes without a
pause. Closes once the calls made ahead of a `Flush` go with it however soon it
comes.

## A copy past 512 KiB is made in neither front end

- Priority: P3, after terminal says what became of a copy
- Affected files: `client/`

terminal sends a terminal nothing of a longer text and does not say so, where a
window takes 16 MB on X11: the client bounds every copy by the smaller, one way
in both. Closes with `Copy` telling whether the text went, and the client's own
bound gone.

## An idle window wakes

- Priority: P3, after terminal waits for its X connection with no limit
- Affected files: `cmd/alterm/`

terminal's X window polls its connection every 100 ms to notice its close: 2 ms
of CPU a second in a client that nested never wakes. Closes with terminal's own
item on it, and an idle window measured beside the nested client.

## The window draws no wide rune

- Priority: P2, after terminal has faces to fall back on
- Affected files: `cmd/alterm/`

Hack holds none, so CJK and emoji show as U+FFFD across their two cells. Closes
once terminal draws a rune its face lacks from the system's fonts, with the
window asking for them.

## Terminal's folds of a key are written twice

- Priority: P3, after terminal exports them
- Affected files: `config/`

`Chord.full`, `twins` and `Lone` say again what terminal knows: the key a legacy
control byte folds, the main block's twin of a keypad key, and which keys are
modifiers or locks. Closes with terminal's own used in their place.

## A selection set as its program ends may reach no clipboard

- Priority: P3
- Affected files: `server/`

A session leaves the server as its program ends, ahead of its clients' `Exited`, so
a `Fetch` for what the last update counted is refused: 19 times in 60 where the
program set a selection and ended at once. Closes with an ended session answering
its clients until each is sent its `Exited`.

## A view scrolled back moves back as its screen is made taller

- Priority: P2
- Affected files: `client/`

A screen made taller takes lines back from history, and a view scrolled back that
stays as far from its top shows lines as much older: a window made nine rows
shorter and taller again leaves it nine lines back. Closes with the view moved
forth by the lines `State.History` fell by where the width stayed.

## Nested, the outer terminal shows no link of a program's

- Priority: P3, after terminal draws one
- Affected files: `client/`, `view/`

Nested, the terminal keeps the pointer unless the settings give it to alterm, and
would show and open a link itself were it sent one: terminal's cell has no place
for it. Closes, once terminal draws a link beside a cell, with the client passing on
the shown session's.

## A link stays shown as the pointer leaves the window

- Priority: P3, after terminal tells of it
- Affected files: `client/`

No event says the pointer left, so a link it was over at the window's edge keeps
its URI in the tabs' place until a key or the focus going. Closes with terminal
posting it and the client taking the link away.

## An underline's color draws nothing

- Priority: P3, after terminal draws one
- Affected files: `client/`, `view/`

The plane carries an underline's color (SGR 58) and terminal's cell holds
none. Closes, once terminal draws an underline's color beside a cell, with the
client passing on the shown session's.

## A program reads no selection

- Priority: P3
- Affected files: `server/`, `client/`, `core/`

OSC 52's question is never answered: the system's selections are the client's.
Closes with the question passed to the client, answered where a setting allows
it, and the answer sent the program.

## Colors are answered as terminal's own

- Priority: P3
- Affected files: `core/`, `server/`, `client/`

A color a program set none of is answered as xterm's palette and terminal's own
foreground and background have it, not as the client draws it. Closes with a
client telling the server its colors and the core answering by those of the
client that typed last.

## What esctest and vttest find the core lacks

- Priority: P3
- Affected files: `core/`, `server/`, `client/`

The core in Go passes 521 of esctest's 640 tests, and each it fails asks for
what `esctestApart` in `core/coretest` names; vttest's walk differs from tmux
where `vttestApart` says. Owed, past a window's operations and what a terminal
with no keyboard, printer or status line of its own answers:

- 132 columns, DECCOLM and modes 40 and 41: the core cannot ask for a size, so
  the boundary carries the question first; 5 tests, and vttest's clear
- the colors of OSC 5 and 12 to 19 reaching a client: `Palette` holds none, so
  no cursor is drawn in the color a program set
- a reversed screen, DECSCNM: terminfo's `flash` sets it for a visual bell, so
  it is the one worth a bit of `core.Mode`
- DECBKM and X10's mouse mode, a bit each too
- concealed text: `terminal.Cell` has no bit for it; 1 test
- colors by CIE, TekHVC and rgbi, which Xlib's color management reads: 21 tests
- VT52 mode, a second parser and its own keys: vttest's four screens, which no
  program met here sends

Closes with each line's case at its tier and its row of `esctestApart` or
`vttestApart` gone, or the line dropped as never owed.

## A row still wraps into one erased whole below it

- Priority: P3
- Affected files: `core/vt/`, `core/coretest/`

A line of two rows whose second a program erases whole and writes on joins the
text now there, in a copy and in a reflow, where tmux parts them. Closes with a
row erased whole ending the wrap of the row above, and `BenchmarkFeed` measured,
as every erase would test for it.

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
