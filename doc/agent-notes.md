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
  written as vif's, which runs under both, and were run under GNU make alone.
