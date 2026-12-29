# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## A pane is swapped with no other, and nothing goes to another group

- Priority: P2
- Affected files: `client/`, `config/`

The server swaps two panes (`PaneSwap`) and moves a tab or sends a pane to any group (`TabMove`,
`PaneSend`), and no key asks for it: `rotate` turns all of a tab, and `send_1` and `move_next` stay in
the group. A script has `alterm swap` and `alterm send`. Closes with a command of the settings for each, the
other pane chosen by its side and the group by its name as typed.

## No key lays a tab, nor syncs one, and nothing shows that one is

- Priority: P2
- Affected files: `client/`, `config/`, `view/`

A tab is laid (`TabLay`) and synced (`TabSync`) by `alterm layout` and `alterm sync` alone, and a client passes
over what says that what is typed goes to each pane (`Pane.Synced`): who types there may not know. Closes with:

- a mark on the strip of a tab that is, one that `[strip]` can style as it does `Z`, and each of its panes' borders
  lit as the focus's is
- a command of the settings that turns it on and off, and one for each layout, `main` for the pane with the focus

## What tmux has and alterm has not

- Priority: P3
- Affected files: `client/`, `config/`

- a key repeated behind one prefix, as for a border's steps
- paste buffers: more than one copy kept, and one chosen
- two clients on one group with a tab each

Each closes with a command. For the last a client keeps the tab it shows, and the one before, as it does its group:
the server and the wire need nothing. Open is which of the two the next client finds, and what `alterm focus` then
does for a client that goes its own way.

## A letter of more bytes than one is erased by the byte

- Priority: P3
- Affected files: `pty/`

A program that reads by the line (`cat`, `read` in dash) has the terminal erase, and that takes a byte of é and
leaves another, as no terminal of alterm's has `IUTF8`, which tmux and xterm set. Closes with it set as the pair is
opened, on Linux and on FreeBSD.

## A command line is taken as the screen has it

- Priority: P3
- Affected files: `core/`, `wire/`, `server/`, `client/marks.go`

`command_copy` takes the cells from the line's mark to the output's, with the `>` ahead of a line that goes on
and a prompt at the right. fish from 4 on says the line itself behind its `C` (`cmdline_url=`), as kitty's lines
for bash and zsh do, which the core reads past. Closes with that kept and told, and the README's lines saying it.

## The window's edge keeps its color as the settings are read again

- Priority: P3, after terminal's window has the call
- Affected files: `client/`, `cmd/alterm/gui.go`

A window takes the color of its pixels past the last whole cell as it opens (`Backdrop`), so a
`background` read again is theirs at alterm's next start alone. Closes with a call of terminal's
window that sets it, its owner's to add, and the client making that as it takes its settings.

## What a pane had is not all kept

- Priority: P3
- Affected files: `server/`, `config/`

- the main screen behind a program on the alternate one, where links lead and an underline's color, in the
  lines kept: the first asks for a call of `core.Core`

Closes with each line, or the line dropped as never owed.

## FreeBSD is run in qemu alone

- Priority: P2
- Affected files: `core/coretest/`, `server/`, `pty/`

`make verify` passes on FreeBSD 15.1 in qemu under its own make, and the pty
and server tests with `-race`, as root and as a user, but for
`TestWhatAProgramWroteIsSettledOnceReadAndDoneWith`: a master whose program ended
polls as readable, so `Settled` says it writes on. The cases' check against
tmux skips there with no tmux, and nothing is measured there but a terminal's
reads and a session's start, under emulation, where its leader nearly doubles it.
Closes with that end told apart, that check run on FreeBSD, and the benchmarks,
bench and the start on bare metal (lixenwraith/scratch's `alterm-eval/bench.sh`).

## Nothing says that the server is an older alterm

- Priority: P2
- Affected files: `wire/`, `server/`, `client/`

A server goes on as the alterm it was started as, whatever is installed since. A client
names `alterm replace` only where the two speak other versions of the messages. Where they
speak the same it shows the sessions and nothing of that, so a fix in the server reaches
who thinks of the command. Closes with the version of each end's alterm in its `Hello`, and
the strip naming the command where the server's is the older.

## A start pays for lixenwraith/config

- Priority: P2, after config's next version
- Affected files: `config/`, `doc/client.md`

A nested client shows its first frame 0.4 ms later since its settings are read by config v0.8.1, and 0.6
where the file has every key. Closes with a start timed again on config's next version, as
[client.md](client.md#measured) has it, and with `config.loose` gone if a path of a list's own type costs no
more there.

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

## A selection turned to lines takes one row of its first line

- Priority: P3
- Affected files: `client/selection.go`

`V` pressed a page or more from where `v` began a selection takes the row that was, and not
the rest of a line that wraps over others: they are kept no more by then, and rows are asked
for only beside those that are. Closes with the line it began on asked for by itself, and
kept apart from the view's.

## Which runes join in a cell is written twice

- Priority: P3
- Affected files: `core/vt/`, `view/`

`view.cell` lays the texts alterm writes itself, and those it searches for, as `core/vt`
lays a program's, and says again which runes join: a test holds one to the other. Closes
with one function that both call, terminal's own beside its `RuneWidth` for one.

## A wide rune takes a font file named by its path

- Priority: P2
- Affected files: `cmd/alterm/gui.go`, `config/`, `README.md`

Hack and DejaVu hold no wide rune, so CJK and emoji are ▯ but where `fallback_fonts` names a
file that has them, by a path an update of the font may move, read whole into each window's
memory. Closes with:

- a file mapped and not read: Noto Sans CJK's 19 MB are open in 1 ms so, and in 8 as they are;
- a family's name taken in a path's place, found by font's `Names`;
- the system's fonts found where the setting names none.

## Nested, a program is told xterm's colors and not the terminal's

- Priority: P3, after terminal has the call
- Affected files: `client/cursor.go`

The client says none of the colors of the terminal it is nested in, as it cannot ask for them, so a program that goes
by the background takes a light terminal for a dark one. Closes with a call of terminal's that asks (OSC 4, 10 and 11)
and hands on what is answered, and `client.tellColors` saying it.

## A window's paste says not whom it is for

- Priority: P3, after terminal's window has the call
- Affected files: `client/selection.go`

A selection that a program asked for comes as any paste does, and one that is empty not at all: the program then waits
a second to be told so, and the user's own paste behind it as long. Closes with a call of terminal's window that hands
a selection's text to who asked, an empty one's too, and `client.reads` gone.

## A program is not told that its terminal's colors changed

- Priority: P3
- Affected files: `core/`

Another client that types may draw in others, and a program that asked before keeps those it was told.
Neovim asks for mode 2031, by which a terminal tells it of a change, and tmux for the scheme itself
(`CSI ? 996 n`), and the core takes neither. Closes with both, told as `Own` brings a background that is dark where
the one before was light, or the other way.

## The system's name is the server's

- Priority: P3
- Affected files: `core/vt/`, `wire/`

fish asks a terminal by XTGETTCAP what its system is called (`query-os-name`), for the keys a Mac has, and is told
that of the machine the server runs on. A client on another would have its own. Closes with that one saying
it, once there is one, and `Own` handing it on.

## XTGETTCAP gives no key

- Priority: P3
- Affected files: `core/vt/`

Vim asks for the bytes of 28 keys by their names in termcap, one after another as each is answered, and is told
that the core has none: it goes by its own table for `xterm-256color`, which is right for all that alterm sends.
Closes with them answered as terminal's encoder sends each, or the item dropped as never owed.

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
- Affected files: a library of its own

Behind `core/altcore.h` stands the core in Go alone. Closes with one in jai: a library of
the header's functions that passes the suite to tier 2, run as
[core.md](core.md#the-suite) has it.
