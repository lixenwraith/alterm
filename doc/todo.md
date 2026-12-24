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

## A client that ends may crash under its guard on Linux

- Priority: P1, after terminal's guard
- Affected files: `go.mod`, `cmd/alterm/nested_test.go`

terminal v0.38.0 holds one descriptor in a thread with a table of its own, all others
closed there. Go's scheduler wakes its poller from whichever thread parks or ends, and from
that one it cannot: the program dies with status 2 and nothing said (`netpollBreak write
failed`), one client in some 2,000 as it ends, its terminal given back by then. Closes with
terminal keeping the poller's eventfd in that table, and `crashed` gone from the test.

## A client killed outright leaves its terminal's keys in full

- Priority: P2, after terminal guards any terminal
- Affected files: `client/`

SIGKILL, SIGQUIT and a panic off the client's own goroutine leave the outer
terminal raw and its key protocol on, and a shell there reads no key. Closes
once terminal's guard, which restores a console alone, restores any terminal
(its item on a program's own panic), with the client asking for it.

## The zoom has no size between 24 and 48 pixels

- Priority: P3, after terminal's font has a strike there
- Affected files: `config/`

Hack's tallest strike is 24 pixels a line, and the next size it draws whole twice
that, so one step of the zoom halves the grid each way. Closes with a strike of 32
or 36 pixels in terminal's font, and `config.TextSizes` the sizes it then draws whole.

## A line is found again on a new width by its text

- Priority: P3
- Affected files: `core/`, `wire/`, `server/`, `client/`

No message says where a new width put a line, so a view scrolled back reads history
around where it should be and looks for what it showed, 16,384 rows either way at
most. Closes with the core answering, for a line numbered before a resize, its
number after it, and the view placed by that.

## A search takes no regular expression

- Priority: P3
- Affected files: `view/`, `server/`, `wire/`, `client/`

`view.Search` matches a text rune by rune, back as well as forth, in rows that need not
hold the whole of a line. Go's `regexp` reads forth alone, a match may be as long as the
line, and all but a plain literal costs it 2 us a row of 80 columns for the search's
0.25. Closes with:

- a step that takes whole lines, bounded, and says so where one is longer: a line may be
  every row of a history
- back, the matches of a line found forth and the last before the cursor taken
- a flag in `Search` that says the text is one, and one that does not compile refused by an
  answer the strip shows, neither by the connection's end
- a key that types one, bound as the others are

## A search takes é for another letter than e with a mark

- Priority: P3
- Affected files: `view/`

Most keyboards type é as one rune, and where its program wrote e and a mark, as macOS
names files, a search finds none; nor the other way about. Closes with `view.Search`
reading both in one form, by Unicode's decompositions, which the standard library has not.

## Which runes join in a cell is written twice

- Priority: P3
- Affected files: `core/vt/`, `view/`

`view.cell` lays the texts alterm writes itself, and those it searches for, as `core/vt`
lays a program's, and says again which runes join: a test holds one to the other. Closes
with one function that both call, terminal's own beside its `RuneWidth` for one.

## The window draws no wide rune

- Priority: P2, after lixenwraith/font has an engine
- Affected files: `cmd/alterm/gui.go`, `config/`, `README.md`, `AGENTS.md`

Its font holds none, so CJK and emoji show as ▯ across their two cells, and a letter with
a mark as the letter alone. `fallback_fonts` names files to draw them from, and
lixenwraith/font opens none yet, which the strip says. Closes with font's engine and:

- a test that the window draws with the faces that open, and one that a number its file
  has no face for is refused on the strip by name, the first never taken for it;
- a family's name taken in a path's place, which an update of the font leaves as it is;
- the system's fonts found where the setting names none;
- terminal's GPU drawing their glyphs as its raster does, an item of its own.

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

The core in Go passes 522 of esctest's 640 tests, and each it fails asks for
what `esctestApart` in `core/coretest` names; vttest's walk differs from tmux
where `vttestApart` says. Owed, past a window's operations and what a terminal
with no keyboard, printer or status line of its own answers:

- 132 columns, DECCOLM and modes 40 and 41: the core cannot ask for a size, so
  the boundary carries the question first; 5 tests, and vttest's clear
- the colors of OSC 5 and 12 to 19 reaching a client: `Palette` holds none, so
  no cursor is drawn in the color a program set
- DECBKM and X10's mouse mode, a bit of `core.Mode` each
- concealed text: `terminal.Cell` has no bit for it; 1 test
- colors by CIE, TekHVC and rgbi, which Xlib's color management reads: 21 tests
- VT52 mode, a second parser and its own keys: vttest's four screens, which no
  program met here sends

Closes with each line's case at its tier and its row of `esctestApart` or
`vttestApart` gone, or the line dropped as never owed.

## Windows

- Priority: P2
- Affected files: `pty/`, `server/`, `cmd/alterm/`

Every package builds for Windows and nothing runs there: no ConPTY, no named
pipe, and a gui build linked with a console. Closes with a session on ConPTY,
the server on a named pipe of the user's own, and `make gui` linked
`-H=windowsgui`, taking its parent's console where it has one.

## A core in another language

- Priority: P3
- Affected files: `core/`, `doc/core.md`

The boundary is flat and nothing stands behind a C ABI yet. Closes with the
header of the functions `doc/core.md` names, a wrapper that implements
`core.Core` over them, and the suite run through it.
