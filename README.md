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

v0.3.0 runs shells behind the server, which no client draws yet:

- `core`: the boundary an emulator core is driven through, flat enough for a
  core in another language behind a C ABI ([doc/core.md](doc/core.md)).
- `core/coretest`: the conformance suite any core passes: cases by tier,
  checked against tmux, the properties any input holds a core to, and a
  terminal program's frames read back cell for cell.
- `core/vt`: a first core in Go, which passes the suite's first tier.
- `wire`: the messages of a client and the server ([doc/wire.md](doc/wire.md)).
- `pty`: a program on a pseudo-terminal on Linux and FreeBSD, read through Go's
  poller.
- `server`: the sessions, on a socket in a directory the user's alone, each
  client sent one update in flight and each program its input as its modes ask;
  `alterm -server` detaches it and it ends with its last session
  ([doc/server.md](doc/server.md)).
- `cmd/alterm`: the command and its three builds, which choose a front end and
  then say the client is not built.

[doc/todo.md](doc/todo.md) holds what is owed: the client and its views, and the
rest of a terminal's sequences.

## Front ends

A client draws in one of two places and is the same program in both:

- In a window, on Linux and FreeBSD through X11 and on Windows.
- Nested: in the terminal alterm was started from, as tmux draws, so a session
  is reached over SSH from any terminal.

`alterm` picks by where it was started, a terminal or a desktop; `-window` and
`-nested` ask for one.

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
- `view`: sessions laid out as tabs, history and selections
- `config`: the settings and the paths
- `cmd/alterm`: the command

[AGENTS.md](AGENTS.md) holds the rules a change keeps to.
