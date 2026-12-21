# alterm

A terminal emulator in Go, fast above all and small in settings. A server owns
the shells and their screens; a window, or the terminal alterm was started from,
is a client of it, so a session outlives the window that showed it and is found
again from another. Tabs, windows and sessions differ in how they look, not in
what they do.

It is built on [lixenwraith/terminal](https://github.com/lixenwraith/terminal):
the cell, the encoder that draws a client nested in another terminal, and the
window. The CPU draws; a GPU is used only where one is there already.

## Status

v0.5.0 is a terminal emulator end to end, its shells behind the server and its
client nested in a terminal or in the window:

- `core`: the boundary an emulator core is driven through, flat enough for a
  core in another language behind a C ABI ([doc/core.md](doc/core.md)).
- `core/coretest`: the conformance suite any core passes: cases by tier,
  checked against tmux, the properties any input holds a core to, and a
  terminal program's frames read back cell for cell.
- `core/vt`: a core in Go, which passes the suite to tier 1.
- `wire`: the messages of a client and the server ([doc/wire.md](doc/wire.md)).
- `pty`: a program on a pseudo-terminal on Linux and FreeBSD, read through Go's
  poller.
- `server`: the sessions, on a socket in a directory the user's alone, each
  client sent one update in flight and each program its input as its modes ask;
  `alterm -server` detaches it and it ends with its last session
  ([doc/server.md](doc/server.md)).
- `client`, `view`, `config`: a client that reaches or starts the server and
  shows its sessions as tabs, nested or in the window, its keys bound by one
  settings file ([doc/client.md](doc/client.md)).
- `cmd/alterm`: the command and its three builds.

[doc/todo.md](doc/todo.md) holds what is owed: history and selection, and the
rest of a terminal's sequences.

## Front ends

A client draws in one of two places and is the same program in both:

- In a window, on Linux and FreeBSD through X11 and on Windows.
- Nested: in the terminal alterm was started from, as tmux draws, so a session
  is reached over SSH from any terminal.

`alterm` picks by where it was started, a terminal or a desktop; `-window` and
`-nested` ask for one, as the `frontend` setting does. What differs:

- Nested, frames are sent only as fast as the terminal takes them, and the
  terminal reports the pointer only while the program shown asks for it, so its
  own selection and wheel work otherwise.
- The commands follow a prefix key, since an outer terminal keeps most chords.
  A window has every chord, and with `prefix` set empty the commands are bound
  to chords alone, in both.

## Using it

```
alterm                 show the newest session, or a new one where none runs
alterm attach <id>     show session id
alterm new [command]   show a new session running command, the shell with none
alterm ls              list the sessions
alterm kill <id>       end session id
```

Each session shown is a tab on the strip at the foot: its number and the title
its program set, the one shown lit, `!` where a bell rang in another. A client
ends as its last tab goes; the sessions it left go on, and `alterm` shows them
again from any terminal. The commands, after the prefix, `ctrl_b`:

- `c` a new session, `n` the next and `p` the one before
- `d` detach: the session shown goes on, its tab goes
- `&` kill: the session shown ends
- `s` the server's sessions, to show one: up and down, enter, escape
- the prefix again sends it to the program; any other key drops it

The prefix's name shows at the strip's end while it waits for a command's key.

## Settings

One file, `alterm/alterm.toml` in the user's configuration directory
(`~/.config` on Linux and FreeBSD, `%AppData%` on Windows); `-config` reads
another. A key it does not set keeps its default, and a key alterm has no
setting for is refused by name. Every key, at its default:

```toml
frontend = "auto"   # auto, window or nested
shell = ""          # the program a new session runs; empty, the user's shell
history = 10000     # the lines of history a session keeps, up to 1000000
prefix = "ctrl_b"   # the key that leads a command; empty, the bindings alone

[bindings]          # each command's key after the prefix; empty, none
new = "c"
next = "n"
prev = "p"
detach = "d"
kill = "&"
list = "s"
```

A key is terminal's name for it (`ctrl_b`, `f1`, `page_up`, `escape`) or one
character, after `ctrl_`, `alt_` or `shift_` for each modifier held: `alt_n`,
`ctrl_up`, `shift_f2`. With no prefix, a binding must be a chord, not a
character a program would read as text.

## Building

Go 1.27.5 or later, and no C compiler: every build has cgo off.

```
make release   bin/alterm          both front ends
make gui       bin/alterm-gui      the window wherever it is started
make nested    bin/alterm-nested   the terminal alone: no window, no purego
make verify    the gates: every build, vet, the tests, what each build links
```

`SIMD=0` leaves out `GOEXPERIMENT=simd`, under which terminal compares cells as
vectors.

## Layout

- `core`: the boundary; `core/coretest`: its suite; `core/vt`: the core in Go
- `wire`: the protocol's messages and their bytes
- `pty`: a program on a pseudo-terminal
- `server`: the sessions and the socket
- `client`: a connection and its copy of each screen
- `view`: a session's screen and the strip of tabs, laid out in cells
- `config`: the settings and the paths
- `cmd/alterm`: the command

[AGENTS.md](AGENTS.md) holds the rules a change keeps to.
