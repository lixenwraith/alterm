# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## A pane is swapped with no other, and nothing goes to another group

- Priority: P2
- Affected files: `client/`, `config/`

The server swaps two panes (`PaneSwap`) and moves a tab or sends a pane to any group (`TabMove`,
`PaneSend`), and no command asks for it: `rotate` turns all of a tab, and `send_1` and `move_next` stay in
the group. Closes with a command for each, the other pane chosen by its side and the group by its name as
typed.

## What tmux has and alterm has not

- Priority: P3
- Affected files: `client/`, `config/`, `wire/`, `server/`, `cmd/alterm/`

- layouts: a tab's panes set even or tiled at once
- a key repeated behind one prefix, as for a border's steps
- what is typed sent to every pane of a tab
- paste buffers: more than one copy kept, and one chosen
- panes driven from a script: split, typed into and read by the command line
- two clients on one group with a tab each

Each closes with a command, or the last two with messages of their own.

## A key's program is not told the session shown

- Priority: P3
- Affected files: `wire/`, `server/`, `client/run.go`

One of the settings' `[programs]` runs in a tab with that tab's own number (`ALTERM_SESSION`), and in
the background with none: neither knows the session its key was pressed over, by whose number
`alterm kill` takes it and a `Look` tells its directory. Closes with an `Attach` that names that
session, which the server puts in the program's environment beside its own, and the client giving
one in the background the same.

## A command in history has no time

- Priority: P3
- Affected files: `core/`, `server/`, `wire/`

A `D`'s mark keeps its status, so a command that failed is found in history. When it began and how
long it took are told of the last command alone. Closes with the server keeping both for each `D` that
history holds, by its line's number, and `Found` telling them: `failed_prev` then says them beside the status
in the place of `exit 2` alone, and the strip's pieces, scrolled back or in the mode, tell of the command there.

## What failed is looked for one end after another

- Priority: P2, once the wire has a `Mark` for it
- Affected files: `client/marks.go`

`failed_prev` asks for each end of a command in turn, 45 us each, and rests after a tenth of a second, some 2,000
of the 40,000 a full history may hold. The grounds of `prompt_failed` ask 36 questions for a page of 21 commands
and come 4 ms behind it. Closes with a `Mark` for the end of a command that failed alone, in the place of
`client.failedAbove`, `judges` and `commandOf`, `lookMost` gone, and `client.walkOn` over those ends alone.

## A tab tells of a command that ended by its own client's clock

- Priority: P2, once the tree has the fact
- Affected files: `client/tree.go`, `client/strip.go`

A client marks a tab by when it showed that last itself, so one that starts later marks nothing that ended before,
and a tab another client showed since is marked all the same. Closes with a pane's fact that a command ended with
no client attached, and one that failed, as `Wrote` and `Rang` are, in the place of `record.left`.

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

## The cursor's color is that of the text beneath it

- Priority: P2, after terminal's `Cursor` has a color
- Affected files: `client/cursor.go`, `view/`, `config/`

terminal draws a cursor in its cell's own color, so the letter beside a bar or over an underline takes
theirs, and nested, where a terminal has a color of its own (OSC 12), `[cursor]`'s is nothing to it. A window
without the focus has no hollow block, as most terminals have. Closes with a color on terminal's `Cursor`,
and a shape for that, which `client.draw` hands on in both front ends, and `view.View.Ink` gone.

## The strip says nothing of what a start brought back

- Priority: P2
- Affected files: `client/`, `wire/`, `server/`

A server tells once what it brought back and what it could not, or that it can keep nothing, to `alterm ls`
alone; a pane says its own part on its first line. Closes with a message by which a client is told it, the
wire's next version, and the strip showing that once, until a key.

## What a pane had is not all kept

- Priority: P3
- Affected files: `server/`, `config/`

- a program's arguments, as an `ssh`'s host: the kernel tells them, but a file that names what is run is one
  that another may have run, so they need a place in the settings' line and a bound on what they may be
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

## A program reads no selection

- Priority: P3
- Affected files: `server/`, `client/`, `core/`

OSC 52's question is never answered: the system's selections are the client's.
Closes with the question passed to the client, answered where a setting allows
it, and the answer sent the program.

## Colors are answered as terminal's own

- Priority: P3
- Affected files: `core/`, `server/`, `client/`

A program that asks for a color it did not set (OSC 4, 10 and 11) is told xterm's palette
and terminal's own foreground and background, and not the settings' (`[colors]`) that the
window draws in: on a light background it is told a dark one. Closes with a client telling
the server its colors and the core answering by those of the client that typed last.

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
