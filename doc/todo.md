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

## The zoom has no size between 24 and 48 pixels

- Priority: P3, after terminal's font has a strike there
- Affected files: `config/`

Hack's tallest strike is 24 pixels a line, and the next size it draws whole twice
that, so one step of the zoom halves the grid each way. Closes with a strike of 32
or 36 pixels in terminal's font, and `config.TextSizes` the sizes it then draws whole.

## On a scaled Windows display the zoom lands between strikes

- Priority: P3, after terminal's window says how many pixels a dp is
- Affected files: `client/`, `config/`

A line there is its size times the display's scale: at 150 %, 16, 48 and 96 are
drawn whole and 12, 24 and 72 with gray edges. The window does not say its scale.
Closes with the steps chosen by it, in the display's own pixels.

## After a zoom the window's edge stops between cells

- Priority: P3, after terminal's window gives its manager the cell a zoom leaves
- Affected files: `cmd/alterm/`

On X11 the manager resizes the window by the cell it opened with: at 48 pixels a line
an edge dragged stops at each 24, and half a cell is black around the grid. Closes
with the manager told the cell as it changes, where that moves no window.

## A line is found again on a new width by its text

- Priority: P3
- Affected files: `core/`, `wire/`, `server/`, `client/`

No message says where a new width put a line, so a view scrolled back reads history
around where it should be and looks for what it showed, 16,384 rows either way at
most. Closes with the core answering, for a line numbered before a resize, its
number after it, and the view placed by that.

## A command has one key

- Priority: P3
- Affected files: `config/`

`zoom_in` is `ctrl_=`, which Ctrl with Shift and that key, the `+` it shows, does not
press, nor the keypad's. Closes with a command taking a list of keys.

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
