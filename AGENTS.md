This is a contract, not a suggestion.

This file holds what agents need to know of alterm alone. The rules every
lixenwraith repository shares are in [AGENTS-COMMON.md](AGENTS-COMMON.md), and
they bind every repository in the task: read them before this file. Line 1 of each
copy is its version; `head -n1 ../*/AGENTS-COMMON.md` lists the copies in the
task's checkouts, and where another lixenwraith repository's copy is higher than
this one's, read that copy first. Where this file and AGENTS-COMMON.md disagree,
this file holds for alterm.

# alterm

A terminal emulator, fast above all: a server owns the shells and their cores,
and a window or the terminal alterm was started from is its client.
[doc/todo.md](doc/todo.md) says what is owed.

## Scope

- The module imports the standard library, `lixenwraith/terminal` and its
  `window` module, `ebitengine/purego`, which the window brings and `core/clib`
  alone names, `lixenwraith/font`, `lixenwraith/color`, `lixenwraith/toml`,
  `lixenwraith/config`, `golang.org/x/sys`,
  `golang.org/x/term` and `golang.org/x/text` alone. A change terminal or font needs
  lands in that module, under its own rules, and alterm takes its tag.
- What stands over the panes, a list, a menu or a box, is drawn with the components
  and the theme of `terminal/tui`, and none is made here that tui has.
- cgo is `core/capi`'s alone, the core in Go as a C library, behind the tag
  `alterm_capi`: no build of alterm has the tag, and none links cgo.
- The core boundary is flat: nothing crosses `core.Core` but numbers, cells and
  bytes in the caller's slices. No pointer is kept, nothing is called back, and
  no type crosses that a C ABI cannot carry, so a core in another language
  sits behind the same calls. A change to the boundary changes
  [doc/core.md](doc/core.md) and `core/coretest` in the same PR.
- One cell: a core's cell, the wire's and the screen's are `terminal.Cell`,
  twelve bytes, and nothing converts between them.
- A client sends events and the server encodes them, with terminal's encoders,
  as the modes the session's program set ask: the modes live with the core.
- Packages import downward: `cmd/alterm` over `client` and `server`, those over
  `view`, `wire` and `pty`, those over `core`. `server` and `client` never
  import each other, and `core` and `wire` import nothing above them. `lua`, which `config`
  is over, imports nothing of alterm's and no module: it is to be one of its own. The
  package at the root is the settings' text alone, for `config` to read.
- The CPU draws: a GPU is used only where one is there already, never required.
- terminal must not get slower for alterm. A change to a hot path, here a core's
  `Feed` and `Damage`, an update's bytes and a client's frame, there the ones
  its own `AGENTS.md` and this task name, is measured before and after.

## Platforms

- Production is FreeBSD on bare metal, development is Linux, Windows comes
  second.
- A client draws in a window or nested in the terminal alterm was started from,
  and is one program in both. [doc/usage.md](doc/usage.md#in-a-window-or-in-a-terminal)
  holds what a front end forces to differ.
- Three builds: `make release`, both front ends; `make gui`, the window by
  default (`alterm_gui`); `make nested`, the terminal alone (`alterm_nogui`),
  which links neither the window, purego nor font.

## The version

`core.Version` is the version that the PR makes, the one its title begins with, and is raised in the same commit: a build
says by it which alterm it is. A test holds it to the last commit's subject.

## Gates

`go build ./...`, `gofmt -l` on changed files, `go test` on the packages the
change touches, `go build` with `-tags alterm_nogui` and with `-tags alterm_gui`,
and the cross builds: `CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build
-gcflags=github.com/ebitengine/purego/internal/fakecgo=-std ./...` and
`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./...`. `make verify` runs them
all, with the checks of what each build links, and says at its end which tests
were skipped and why. GitHub runs it for every pull request, on Linux and on
FreeBSD 15.1 (`.github/workflows/gates.yml`). With no zsh, or nothing to drive a
window with, it passes too: so before a push it runs with what that file installs,
and `SKIPS=<expression>` has a skip for any other reason fail it.
- A change to a core or to `core/coretest` runs `go test ./core/...`, whose cases
  are checked against tmux where it is installed, and the core's fuzz target and
  its loader's a minute each (`go test -run '^$' -fuzz
  '^FuzzAnyBytesLeaveASoundScreen$' -fuzztime=1m ./core/vt`, and again with
  `'^FuzzAnyBytesLoadASoundCoreOrNone$'`).
- A change to the boundary, `core/clib` or `core/capi` runs the suite and both
  targets on the core in Go's library too: `make core`, then
  `ALTERM_TEST_CORE=$PWD/bin/libaltcore.so go test -count=1 ./core/clib`, and with
  each `-fuzz` for its minute. `make verify` does all but the minutes where there
  is a C compiler.
- A change to `wire` runs its fuzz target a minute.
- A change to `lua`, or to what a script sets, is tested where there is a Lua 5.4 or later: with none its tests are
  skipped. `lua`'s fuzz target runs a minute too.
