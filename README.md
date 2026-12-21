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

v0.7.0 is a terminal emulator end to end, its shells behind the server and its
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
  shows its sessions as tabs, nested or in the window, scrolled back through
  history and selected by the pointer, its keys bound by one settings file
  ([doc/client.md](doc/client.md)).
- `cmd/alterm`: the command and its three builds.
- `bench`: the whole path measured, a program's bytes to a nested client's
  frames, a key to the screen and an idle session, beside tmux
  ([doc/bench.md](doc/bench.md)).

[doc/todo.md](doc/todo.md) holds what is owed: the rest of a terminal's
sequences, and what waits on terminal.

## Speed

Nested on a terminal that takes every byte at once, each process on a core of
its own of a 4-vCPU VM: a session takes a program's text as fast as the
pseudo-terminal carries it, 88 to 100 MB/s, 11 to 13 times tmux nested alike,
and a full-screen program's frames at 125 MB/s; a key reaches the screen in
0.74 ms, tmux's in 0.48; idle, neither the server nor the client wakes.
[doc/bench.md](doc/bench.md) holds the tables and where the time goes.

## Front ends

A client draws in one of two places and is the same program in both:

- In a window, on Linux and FreeBSD through X11 and on Windows.
- Nested: in the terminal alterm was started from, as tmux draws, so a session
  is reached over SSH from any terminal.

`alterm` picks by where it was started, a terminal or a desktop; `-window` and
`-nested` ask for one, as the `frontend` setting does. What differs:

- Nested, frames are sent only as fast as the terminal takes them, and the
  terminal reports the pointer only while the program shown asks for it, so its
  own selection and wheel work otherwise; `pointer = "alterm"` gives the pointer
  to alterm, as in the window.
- Nested, a paste is the terminal's own, and a copy reaches no clipboard: the
  copy and paste commands say so.
- Windows has no primary selection: a selection reaches the clipboard by the
  copy command alone, and the middle button pastes nothing.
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
its program set, the one shown lit, `!` where a bell rang in another; the
window takes the shown one's title. A client ends as its last tab goes; the
sessions it left go on, and `alterm` shows them again from any terminal. The
commands, after the prefix, `ctrl_b`:

- `c` a new session, `n` the next and `p` the one before
- `d` detach: the session shown goes on, its tab goes
- `&` kill: the session shown ends
- `s` the server's sessions, to show one: up and down, enter, escape
- `page_up` and `page_down` scroll history a page back and forth, `up` and
  `down` a line, `home` to the oldest line held, `end` back to the live screen
- `y` copies the selection to the clipboard, `]` pastes the clipboard and `}`
  the primary selection
- the prefix again sends it to the program; any other key drops it

The prefix's name shows at the strip's end while it waits for a command's key.
Scrolled back, the strip shows the lines back of those held, the view holds its
place as lines arrive, the keys that scroll need no prefix, and any key the
program reads takes the view back to the live screen on its way to it.

In the window, where the program shown does not take the pointer, or with
Shift held where it does: the wheel scrolls history; a drag selects by the
cell, a double press by the word and a triple by the line, scrolling on held at
the top or below the screen; a selection is the primary selection as it is
made; the middle button pastes the primary selection.

## Settings

One file, `alterm/alterm.toml` in the user's configuration directory
(`~/.config` on Linux and FreeBSD, `%AppData%` on Windows); `-config` reads
another. A key it does not set keeps its default, and a key alterm has no
setting for is refused by name. Every key, at its default:

```toml
frontend = "auto"    # auto, window or nested
pointer = "terminal" # nested, the pointer's taker: the terminal, or alterm
shell = ""           # the program a new session runs; empty, the user's shell
history = 10000      # the lines of history a session keeps, up to 1000000
prefix = "ctrl_b"    # the key that leads a command; empty, the bindings alone

[bindings]           # each command's key after the prefix; empty, none
new = "c"
next = "n"
prev = "p"
detach = "d"
kill = "&"
list = "s"
page_up = "page_up"
page_down = "page_down"
line_up = "up"
line_down = "down"
top = "home"
live = "end"
copy = "y"
paste = "]"
paste_primary = "}"
```

A key is terminal's name for it (`ctrl_b`, `f1`, `page_up`, `escape`) or one
character, after `ctrl_`, `alt_` or `shift_` for each modifier held: `alt_n`,
`ctrl_up`, `shift_f2`. With no prefix, a binding must be a chord, not a
character a program would read as text, and a key bound is the client's alone:
`shift_page_up` scrolls and leaves `page_up` to the program.

Ctrl+Shift+C reads as Ctrl+C, and Ctrl+Shift+V as Ctrl+V, until terminal
reports a key apart from the character it types: a binding of either is
refused, and `ctrl_insert` is a copy's chord today. Once terminal tells them
apart, `copy = "ctrl_shift_c"` binds the chord other terminals copy with. The
window pastes the clipboard on Ctrl+Shift+V and Shift+Insert itself.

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
- `bench`: the whole path's measurements

[AGENTS.md](AGENTS.md) holds the rules a change keeps to.
