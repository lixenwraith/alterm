# Agent notes

What earlier agents learned that neither `AGENTS.md` nor the docs state: traps and
techniques, a bullet each. Delete a note the code has since made impossible.

## The suite

- A `terminal.Terminal` over `NewWithBackend` sends no REP and asks for no
  status: terminal probes only a backend of its own. The suite's frames so
  exercise neither, and each has its cases.
- That Terminal writes on a goroutine of its own. A test that reads a core
  behind a backend locks around both, and waits by reading until the screen
  shows the frame: a frame that changes nothing writes nothing to wait for.
- tmux as the cases' check: the script runs `stty raw -echo` first, or the
  terminal's own line discipline makes each LF a CR LF; `wait-for` says the
  bytes are in; its capture gives a line-drawing rune as the byte sent; and it
  reports the cursor one past a full row.
- Whether a case or a property holds anything is read from mutants: `sed` one
  line of `core/vt/vt.go`, run `go test ./core/vt`, and a mutant that passes
  names the case to add. Keep the file's copy outside the tree, never `git
  checkout` over uncommitted work.

## Builds

- Until the terminal version `go.mod` names is tagged, build under a `go.work`
  outside the tree that uses alterm, terminal and `terminal/window` and has
  `replace github.com/lixenwraith/terminal vX.Y.Z => <its checkout>`: without
  the replace every build fails on `unknown revision`.
- No BSD make is installed in a cloud session: the Makefile's `!=` lines are
  written as vif's, which runs under both. FreeBSD's own make runs `make verify`
  in the machine terminal's notes describe, given `GO=` for Go's release
  tarball: the Makefile names `go127`, the package's binary.

## The server

- Under `-fuzz`, testing recovers a panic in the target and keeps the worker
  running for the minimizer: each panicking input leaks what it held, and once
  descriptors run out the input reported is whatever failed last (`accept4: too
  many open files` on an empty one). `-fuzzminimizetime=0` reports the panic.
- A test that calls `server.Run` detaches the test binary itself as the server,
  `TestMain` answering `-server`; it outlives the test until its last session
  and client are gone.
- A server test's client reads each update as it arrives: two clients compared
  are equal only once both have drawn the last, so wait for that, not for a
  string on one.
- `core/coretest`'s tmux cases fail now and then while the machine is loaded (a
  VM under TCG is): each case kills tmux's only session, and the next
  `new-session` can reach the server as it exits.

## FreeBSD in a machine here

- The cloud image's `nuageinit` takes `users:` from `user-data`: root with a key,
  and a user of the test's own, reached by `ssh` for a login's environment.
  `su -m` keeps `HOME`, so a session started in it fails on root's home.
- `kill -STOP` the qemu process while benchmarking on the host, and `-CONT`
  after: an idle guest under TCG still takes host CPU.
- Modules reach the guest as a `file://` `GOPROXY`: the host's
  `$GOMODCACHE/cache/download` of the modules `go.mod` names, with
  `GOSUMDB=off` and `GOTOOLCHAIN=local`. `make verify` there takes twenty
  minutes; under `nohup`, as a long run is started, SIGHUP is ignored.
