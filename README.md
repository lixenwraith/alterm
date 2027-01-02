# alterm: Alternative Terminal

A terminal emulator in Go, fast above all. A server owns the shells and their screens, in groups of tabs of panes. A
window, or the terminal alterm was started from, is a client of it: close it, and what it showed goes on and is found
again from another. So it does what a terminal and tmux do together.

- **In a window**, on Linux and FreeBSD, through Wayland or X11, drawn pixel for pixel at any scale; and **nested** in
  any terminal, so over ssh too.
- **Sessions last**: past the window, past an update of alterm, and their layout past a reboot.
- **A long history**, a million lines if you like, searched in 0.13 s.
- **The shell's commands are known**, with a few lines in its file: go to the last one that failed, copy what it
  printed, see how long it took.
- **Everything has a setting**, every key among them, in one file, or a script in Lua over it.

It is built on [lixenwraith/terminal](https://github.com/lixenwraith/terminal). The CPU draws; a GPU is used only where
one is there already.

## Install

It takes Go 1.27.5 or later and no C compiler.

```bash
make release
```

```bash
sudo make install
```

That puts `bin/alterm` with its manual page, its completions for bash, zsh and fish, its icon and its desktop entry
under `/usr/local`; `PREFIX` names another directory and `DESTDIR` one for a package. Run by a user who is not root it
installs under `~/.local`, for that user alone. `make uninstall` with the same takes all of it away and leaves your
settings.

Then, or after an update:

```bash
alterm settings
```

makes your settings file, with every setting and what it is, or adds what the new alterm brings, and

```bash
alterm update
```

puts the new alterm in the place of the one that runs, the server and then every window, with all that runs in them kept.

[Settings in Lua](doc/settings.md#settings-in-lua) need Lua 5.4 or later, installed apart. On Windows alterm builds, and
runs no session yet ([doc/todo.md](doc/todo.md)).

## Start

```bash
alterm
```

shows a shell: in a window from a desktop, or in the terminal you typed it in. A command's key follows the prefix, the
backtick, which pressed twice is typed:

- `?`, or `F1` without the prefix, the keys window: every key and what it does. Type to look for one, Enter runs it. At
  its top groups, tabs, panes, the strip and sessions are [turned off](doc/usage.md#alterm-as-a-plain-terminal), each by
  itself, and programs are given every key but the prefix
- `i` sends the next key to the program, whatever it does here: so `F1`
- `\` and `-` a pane on the right and below, `x` closes it; Alt with `h`, `j`, `k`, `l` goes to another
- `c` a new tab, `n` and `p` the next and the previous, and so Alt with the right and the left arrow
- `C` a new group of tabs, as a second session of tmux's; Alt with the arrows down and up goes to another
- `s` a list of all there is, to go to
- `[` select text with the keys, `/` search, `y` copy, `]` paste
- `d` leave; programs keep running. `alterm` brings you back

Your settings go in `~/.config/alterm/alterm.toml`, which `alterm settings` makes. Three files here have every one:

- [alterm.toml.default](alterm.toml.default): what alterm does by itself, and what that command writes
- [alterm.toml.tmux](alterm.toml.tmux): tmux's keys, Ctrl+B ahead of them, and its look
- [alterm.toml](alterm.toml): the author's own

[alterm.lua.default](alterm.lua.default) is the first of them as [a script](doc/settings.md#settings-in-lua).

To keep one, copy it there. With none there alterm takes the `alterm.toml` of the directory it is started in, so a build
is tried from a checkout with no install: `make release && bin/alterm`, for the author's, or with
`-config alterm.toml.tmux`.

## Documents

- [doc/usage.md](doc/usage.md): the keys and commands, groups, tabs and panes, for who comes from tmux, selecting and
  searching, restarts, scripts
- [doc/settings.md](doc/settings.md): every setting, with short answers first
- [doc/shell.md](doc/shell.md): the lines for bash, zsh and fish, and the line edited by vi's keys
- [doc/todo.md](doc/todo.md): what is owed

For who works on alterm: [doc/client.md](doc/client.md), [doc/server.md](doc/server.md), [doc/core.md](doc/core.md) and
[doc/wire.md](doc/wire.md) say how it is made, [doc/bench.md](doc/bench.md) what was measured, and
[doc/agent-notes.md](doc/agent-notes.md) what was learned. [AGENTS.md](AGENTS.md) holds the rules a change keeps to.

## Speed

Nested on a terminal that takes every byte at once, each process on a core of its own of a 4-vCPU VM: a session takes a
program's text as fast as the pseudo-terminal carries it, 111 to 114 MB/s, 4 to 6 times tmux 3.8a nested alike, and a
full-screen program's frames at 120 MB/s. A key reaches the screen in 1.0 ms, tmux's in 0.9. Idle, neither the server
nor the client wakes, but for what the settings have ticking. A million lines of 150 characters take 169 MiB, for tmux's
820. [doc/bench.md](doc/bench.md) and [doc/core.md](doc/core.md#what-a-session-holds) have the tables.

## Building

```
make release   bin/alterm           both front ends
make gui       bin/alterm-gui       the window wherever it is started
make nested    bin/alterm-nested    the terminal alone: no window, no purego
make core      bin/libaltcore.so    the core in Go as a C library: takes a C compiler
make verify    the gates, as GitHub runs them on Linux and on FreeBSD for each
               pull request: every build, vet, the tests, what each build links,
               and where there is a C compiler the core's suite on its library
```

`SIMD=0` leaves out `GOEXPERIMENT=simd`, under which terminal compares cells as vectors.

- `core`: the boundary; `core/coretest`: its suite; `core/vt`: the core in Go; `core/clib`: a core from a C library;
  `core/capi`: the core in Go as one
- `wire`: the protocol's messages and their bytes
- `pty`: a program on a pseudo-terminal, and a file of memory for one to be handed
- `server`: the sessions and the socket
- `client`: a connection, the tree of groups, tabs and panes, and its copy of each screen shown
- `view`: the screens of a tab's panes and the strip of tabs, laid out in cells
- `edit`: texts, and vi's commands on them
- `lua`: a script of settings, run by the machine's Lua
- `config`: the settings and the paths. It reads `alterm.toml.default`, which `embed.go` beside that puts into alterm
- `cmd/alterm`: the command
- `bench`: the whole path's measurements
- `internal/tested`: `go test`, and behind it what was skipped and why, for `make test`
- `package`: what an install puts beside the binary
