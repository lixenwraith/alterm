# TODO

Each item states what is owed and the smallest thing that would close it. Delete
an item when it lands; this file is not a changelog.

Priorities: P1 is wanted next, P2 is convenient follow-up, P3 is an idea.

## A window whose settings are refused does not open, and says so nowhere

- Priority: P1
- Affected files: `cmd/alterm/main.go`, `client/server.go`, `config/`

A settings file that is refused ends alterm with a line on its standard error, which a desktop shows to nobody: after an
update that changed a setting's name a click opens nothing. Closes with a client that has a window opening on the
defaults, the strip saying the line at fault and `alterm settings`, and a word what a server started so runs with.

## An open window does not know that its settings file changed

- Priority: P2
- Affected files: `client/client.go`

A client reads the file as it starts and by `alterm.reload`, so one that was open goes on with what it had, and a desktop
that brings the open window to the front makes that look like a setting that does nothing. Closes with a look at the
file's time as the window gets the focus, no timer, and the strip saying that it is newer, with the key that reads it.

## Splitting, groups and more have no key by default

- Priority: P2
- Affected files: `config/alterm.toml`, `README.md`

Of the commands of groups, tabs and panes few have a default key, so who starts with no file finds neither a second pane
nor a second group. Closes with tmux's behind the prefix where none of alterm's is in the way (`%`, `"`, `z`, `x`, `,`, `$`,
`(`, `)`, `!`), and a word on `&`, which ends a pane here and a window there.

## No key shows the keys

- Priority: P2
- Affected files: `client/tree.go`, `config/`, `view/`

tmux's `?` lists what is bound. Closes with a command that lists each command that has a key, with its keys as they are by
now, in the list there is, and `enter` on a line running it, which would be a prompt for commands too.

## The list is long with many groups

- Priority: P2
- Affected files: `client/tree.go`, `config/`

It has a line for each group, tab and pane: with four groups of seven tabs over a hundred, past any screen. Closes with
the groups alone at first and a key that opens one, or a text typed that leaves the lines that have it, or both; and the
group and the tab shown told from the others.

## What else tmux's keys do

- Priority: P3
- Affected files: `client/`, `config/`

Each closes by itself: the pane that had the focus last (`;`), and the next one in order (`o`); the next layout (`space`)
and even shares (`E`); a tab to a place by its number (`.`); a message that goes by itself after a time (`display-time`); the
directory of a pane to the clipboard, as tmux-yank's `Y`.

## Files from before v0.50.0 are still written anew

- Priority: P3
- Affected files: `config/older.go`, `config/upgrade.go`

`alterm settings` knows the tables that a file had until v0.50.0. Closes with `config/older.go` gone, and what calls it,
once no machine has such a file.

## The mode that selects has keys of its own beside vi's

- Priority: P3
- Affected files: `config/`, `client/mode.go`

`[keys.select]` has `h`, `w`, `0` and the like for itself, and `[vi.command]` has them again for a line that is edited: a
user who binds one binds two. The mode's motions are of a screen's rows and not a text's lines, and it has `y`, `v` and
`space` for what vi has others for. Closes with a word whether `[keys.select]` takes the motions it has no key for from
`[vi.command]`, its own ahead of them, and what a file that has `[keys.select]` whole means then.

## A shell's line has not all that an editor has

- Priority: P3
- Affected files: `client/line.go`, `edit/`

The pointer's press moves no cursor in it, `/` is the shell's search and none in the line, and it has no marks, no
macros, no `Ctrl+A` and no colors: zsh's highlighting and fish's suggestions are gone from the first key that changes a
line. What was typed is lost with a client that is killed, where the shell had it. Each closes by itself, the press
first (`view.Edited` knows the cell of each character).

## A client edits a line where a password is read

- Priority: P2
- Affected files: `client/line.go`, `client/strip.go`, `config/`, `doc/client.md`

A state says that the terminal shows nothing of what is typed (`wire.ModeNoEcho`), and a pane's facts say it as it is then
(`Pane.NoEcho`), and a client passes over both: a program that prints a prompt's marks and then has another read a
password has that shown as a line that is edited. Closes with:

- no line edited with the mode on, one that is begun put away and its keys the program's, and the facts asked for as the
  first key of a line comes, ahead of keeping it
- a mark on the strip while the pane with the focus is so, that `[strip]` can style
- a line of `alterm facts` that says it

## FreeBSD is run in qemu alone

- Priority: P2
- Affected files: `core/coretest/`, `server/`

`make verify` passes on FreeBSD 15.1 in qemu under its own make, and the pty
and server tests with `-race`, as root and as a user. The cases' check against
tmux skips there with no tmux, and nothing is measured there but a terminal's
reads and a session's start, under emulation, where its leader nearly doubles it.
Closes with that check run on FreeBSD, and the benchmarks, bench and the start on
bare metal (lixenwraith/scratch's `alterm-eval/bench.sh`).

## What is selected is dropped on a new width

- Priority: P3
- Affected files: `client/history.go`, `client/mode.go`, `client/selection.go`

A view is placed by where a new width put its first cell (`wire.Where`), and what is selected goes, a search that is
out is asked for again, and the mode's cursor stays as many rows from the view's first. Closes with the mode's cursor, a
selection's two ends and the match a search is at asked for beside that cell, and kept.

## No key searches by an expression

- Priority: P2
- Affected files: `client/search.go`, `config/`, `doc/usage.md`, `doc/client.md`

The server takes a regular expression ([wire.md](wire.md#by-an-expression)) and no client sends one. Closes with:

- a key that types one, bound as `?` and `/` are, and `n` and `N` that go on by it
- on the strip why one was refused (`Found.Why`), that a line was read in parts (`Found.Cut`), and, of an answer that does
  not say `Expr`, that the server is an older alterm and `alterm replace` what mends it
- a line's worst bounded first: `a.*z|a` in a line of 32,768 cells took 4 to 15 s, by the square of its length, and a step is
  not broken off, so what is searched next and `alterm replace` wait for it

## A selection turned to lines takes one row of its first line

- Priority: P3
- Affected files: `client/selection.go`

`V` pressed a page or more from where `v` began a selection takes the row that was, and not
the rest of a line that wraps over others: they are kept no more by then, and rows are asked
for only beside those that are. Closes with the line it began on asked for by itself, and
kept apart from the view's.

## Which runes join in a cell is written twice

- Priority: P3
- Affected files: `core/vt/`, `edit/`

`edit.Cell` lays the texts alterm writes itself, and those it searches for, as `core/vt`
lays a program's, and says again which runes join: a test holds one to the other. Closes
with one function that both call, terminal's own beside its `RuneWidth` for one.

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

The core in Go passes 523 of esctest's 640 tests, and each it fails asks for
what `esctestApart` in `core/coretest` names; vttest's walk differs from tmux
where `vttestApart` says. Owed, past a window's operations and what a terminal
with no keyboard, printer or status line of its own answers:

- 132 columns, DECCOLM and modes 40 and 41: the core cannot ask for a size, so
  the boundary carries the question first; 5 tests, and vttest's clear
- colors by CIE, TekHVC and rgbi, which Xlib's color management reads: 21 tests
- VT52 mode, a second parser and its own keys: vttest's four screens, which no
  program met here sends

Closes with each line's case at its tier and its row of `esctestApart` or
`vttestApart` gone, or the line dropped as never owed.

## A screen read by a script says nothing of concealed text

- Priority: P3
- Affected files: `client/script.go`

`alterm read -styles` prints what a program concealed with no word that it is: an extra's `Kind` has `core.Concealed`.
Closes with SGR 8 ahead of it and 28 behind, and a word whether `alterm read` with no styles leaves it out.

## A script is not run on Windows

- Priority: P3
- Affected files: `lua/`

`lua.command` bounds a Lua's memory by a shell's `ulimit`, and a pipe there has no deadline. Closes with a job object
that bounds both and ends it, and a Lua found by the names it has there.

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
