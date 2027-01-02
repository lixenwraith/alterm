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
- `testing.AllocsPerRun` divides with integers: a few allocations in many runs
  read as none, so a leak a warm core grows slowly is found by testing its
  bound, not its allocations.
- A wide rune's padding, an erased cell where a row that wraps ends, reads as
  any erased cell from cells alone: a core needs its own bit, and a property
  read from outside compares the runes written, not the erased cells.
- Whether a case or a property holds anything is read from mutants: replace one
  snippet of a file of `core/vt`, run `go test ./core/vt`, and a mutant that
  passes names the case to add, or code that does nothing. Keep the file's copy
  outside the tree, never `git checkout` over uncommitted work: `go test -overlay`
  builds it from there, four at once. A mutant of
  recycling survived a case that fed ten lines through ten rows: the rows that
  came back were the ones the case had already erased.
- A case that names `rows` and not `cols` is 10 by 4: `Run` takes the size
  whole or not at all.
- tmux 3.4 takes no DECSTR, 1048 or CHT; inserts and deletes lines below a
  cursor outside the margins; repeats ASCII alone; leaves a wide rune under
  ASCII written over its spacer, and the halves an edit splits; moves a
  backspace at a row's start up a wrapped row; homes DECSTBM to the screen's
  top in origin mode; pushes the screen into history on ED 2 and RIS. Its
  capture skips a wide rune's padding, as `text` skips a spacer.
- tmux 3.4 moves its cursor down as it reads DECRQSS, answering nothing. On a
  resize it eats the rows below the cursor, even ones of text, before it
  reflows; it can leave the cursor's line in history; and leaving the
  alternate screen it puts a cursor back at a full row's end with no wrap
  pending, and splits a line that went on from history into the screen. A row
  it erases to its end still wraps, so a reflow joins the next to it or adds a
  blank one. `resize-window` takes effect before tmux's next command, and a
  pane's history is the `history-limit` set when the pane was made, held to only
  as it scrolls: a pane made shorter may hold more.
- tmux 3.4 joins and parts rows that `capture-pane -J` shows with no resize. Its IL of
  one line ends the wrap of the first row it moves, and of the row above the region's
  last, a count below 0 taken as unsigned; entering the alternate screen ends that of
  history's newest line. With IL's two put in a copy of the core, 2,400 random screens
  of rows erased whole, inserted and deleted leave no difference.
- tmux 3.4 brings back onto a taller pane as many lines as scrolled off since its
  last clear (`hscrolled` in its source): an ED 2, an RIS or an ED 0 from the
  first cell, which an inline program's redraw (fzf, zsh) is where the pane is no
  taller than what it draws. A clear of a blank screen counts as none.
- tmux 3.4 reads of DA1 its first number, and a 4 for sixels: 64 turns on side
  margins and DECFRA, 65 does not, as VTE claims it without them; of DA2 41, 61
  and 64 turn on both. `list-clients -F '#{client_termfeatures}'` shows it.
- The cases and vttest's walk are checked against tmux 3.8a, and pass on 3.4 as well. Take a
  figure of tmux from 3.8a or newer: 3.4 holds a history of long lines in five times as much.
  Ubuntu 24.04 has 3.4, and Debian's pool the source of 3.8a, which builds with libevent-dev,
  autoconf and automake. A tmux first on the path is the one that the tests and `bench` take.
- 3.7c, FreeBSD 15.1's package, wraps a pair another way, a case apart: a guest that has it for
  work by hand has it off the path for `make verify`. From it on a tab is captured as it was
  sent, which `captured` puts back at the pane's stops.
- DEC STD 070 says what each number of DA1 commits a terminal to: EL-00070-04
  lists them by level, EL-00070-05 marks each control with its extension.
- Random screens resized in tmux and in the core side by side, a session each,
  take 30 ms apiece, a long history in both: a difference that `core.md`'s list
  of tmux's does not explain is a fault.
- A core taken through random heights with output between, against one fed the
  same and never resized, finds in seconds what a rule of resizes forgets; `Check` on
  random programs (text that wraps, pairs, moves, erases, lines and cells in and out,
  margins) finds what the fuzzer's bytes take minutes to build, at 8,000 a second.
- xterm checks what tmux is `apart` on: Ubuntu's package, xterm 390, under Xvfb
  with `allowWindowOps`, `decTerminalID` 525 and `checksumExtension` 31. A
  script it runs sizes it by CSI 8 t, writes a case's bytes and reads each cell
  back by a DECRQCRA of that cell alone, all the cases in seconds.
- xterm 390 is no judge where a rectangle or a margin cuts a pair, half of which
  it may leave; of DECFRA's rune, which it writes past the character set; or of
  a RIS from the main screen, which keeps the alternate one. On rectangles
  esctest and the source of xterm 414 agree, and the cases follow them.
- A case whose later bytes erase, scroll or write over what an earlier one
  tested proves nothing, and mutants live behind it: test each effect in a row
  or a column the rest leaves alone.
- The fuzzer counts no execution while it minimizes a new input, up to a minute
  each: `-fuzzminimizetime=5s` shows the true rate. A hang stalls the count for
  good, and a fuzz target that runs `Check` on a goroutine and panics after a
  second turns it into a saved input.

- tmux 3.4 joins a rune of no column to the cell before, the rune past ASCII after a
  joiner and a skin tone after any rune past ASCII, and widens a cell at U+FE0F. Its
  capture shows the second column of a cell so widened as a space, where it skips a
  wide rune's own, and it drops the cell where that is a row's last.
- The suite reads a cell's text by `Cluster`, and a wide cell by its attribute: a
  cluster's number has no width of its own, and its first rune may be one of a column.
- A property of random bytes says little of what a loader refuses until a fuzzer runs: of 55
  mutants of `Load`'s checks 50 lived through the suite until it changed each byte of a rich
  saved core in turn. What no one byte reaches is a row of `TestACoreNoProgramLeavesIsRefused`.
- A mutant may loop for ever and take the machine's memory with it, other processes first:
  mutants run under `ulimit -v`.
- `vt`'s core of cells (`cellCore`) edits a screen by the code it is held to, so a fault of an
  edit shows on neither side. The core of the release before does show it: its files as package
  `vt0` beside a copy of the tree, both fed 1,500 random programs a second and exchanged saved.
  A fix of an edit goes into its copy too, or it is found again.
- Programs that hit a rule seldom prove little by their number: 300,000 of lines, a pair now and
  then, never took cells out from inside one pair to inside another of another style, and
  30,000 of pairs in changing colors with edits at any column did it forty times.
- What a program asks of a terminal is read by running it on a `pty.PTY` whose far end is a `vt` core that answers,
  and printing each DCS, OSC with a `?` and CSI that asks: each time `COLORTERM` unset too, as over SSH, where
  Neovim asks four capabilities more. A capability it asks for is found nowhere in its documents.
- Neovim 0.12 runs here on Arch's packages unpacked beside their own glibc, its `interpreter` and `rpath` set to
  that by `patchelf`: called through that glibc's loader it starts itself anew as the loader, and ends.
- A run of mutants begins with none: while a case of the suite fails by itself each one reads as caught.
- What goes by steps is left half done for turns on end too, the program writing meanwhile. Asked to its end each
  time, `Where` passed 6,000 programs with either of its guards for that taken out.
- A property whose programs come from ranging over a map finds a fault under a seed that then has none.
- `for i := range in` over a string steps by runes: a harness that fed `in[i:i+1]` so wrote no
  wide rune at all, and found nothing.

- What says where a shell's mark belongs, whatever moves it, is a rune behind it under a link of its
  own: a link goes with its cell by code the marks have none of (`stands`). It found in seconds what
  the core of cells cannot, which edits a screen by the code it is held to: text that wraps between
  side margins, or from a last column too narrow, past a mark that is another text's.

## The suite's conformance runs

- esctest takes eight seconds: `ESCTEST=<ThomasDickey/esctest2>/esctest/esctest.py go
  test -v -run Esctest ./core/coretest`, whose last lines count what passed.
- esctest reads every cell by DECRQCRA and the size by CSI 18 t, at each
  test's reset too: a harness answering them from `Rows` feeds the bytes before
  the request first, or answers for the screen the test has not yet drawn.
  `--xterm-checksum=334` sums an erased cell as a space, as the harness does.
- `--xterm-margin-opts` says where a carriage return goes under side margins: 5,
  the left one from anywhere right of it, is xterm 390's and the core's; 7, the
  default of 414, takes the cursor from past the right one to column 1.
  `--xterm-reverse-wrap=383` tests by mode 1045 what 45 did before.
- 44 of esctest's 640 tests are marked as failing on xterm, by a bug or an
  option off, and count neither as passed nor as failed.
- An `esctestApart` pattern that matches what every test sends explains every
  failure: `"p` alone did, as each reset ends in a DECSCL. After a change to the
  table, count what each row explains.
- esctest's `--test-case-dir` leaves out what a test writes past its side
  channel (window operations, reports): split the stream at the reset's
  `CSI ! p CSI 8;25;80 t` instead. After an S8C1T test the reset's first
  DECSCL comes in 8-bit form, so it cannot mark the split.
- vttest takes its level from DA: the core's level 4 shows menus tmux's VT100
  does not, and the walks part. Menu 12's item 4 steps the level down to a VT100.

## The core

- Go's `|` binds as tightly as `+` and `-`: an eight-byte scan written as C
  groups it spun `Feed` forever on a printable byte until parenthesized.
- Go writes a struct cell field by field and a color byte by byte, about twenty
  instructions a cell; the same run written as `[3]uint32` words is two stores.
- Code under `GOEXPERIMENT=simd` leaves the upper halves of the AVX registers
  set, and the SSE that `memmove` runs after waits on them: `Feed` ran at half
  speed until `archsimd.ClearAVXUpperBits` ran after the scan.
- A cloud VM moves `Feed`'s benchmarks by up to 1.8 times run to run: compare
  builds in rotated rounds with a copy as the A/A control, or count
  instructions with callgrind, which needs `GODEBUG=asyncpreemptoff=1` and
  `GOMAXPROCS=1` to run a Go binary at all.
- `--toggle-collect='*VT).Feed'` and `'*VT).Damage'` count those two alone, so that two passes tell a copy apart by 0.03 %;
  `'*session).step'` does a search's steps, over 50,000 lines in place of a million, in seconds.
- A call in a loop has every register of that spilled about it: a loop over cells that calls nothing, and hands what it stops
  at to one that may, took a third of the instructions of the one that asked each cell by a call.
- A workload of 1 MiB is counted over twenty passes, not five: its copy's count is then within
  1 or 2 % and not 5, as what the runtime does beside it is the same for any length.
- A slice moved along (`p = p[8:]`) costs a mask that keeps an empty one's pointer inside, and
  registers: the loops of `packed.go` took half the instructions by pointers. Where a loop waits
  on its stores that buys no time: one written by pointers for nothing is written by slices.
- A count of instructions does not tell of stores. The loop that unpacks bytes as cells, two stores
  a cell, held a search's step 10 us on a quiet machine and 14 to 18 while another's thread shared
  the core, where a copy of cells lost little. Three stores for two cells, at the same count, had
  it back at the copy's.
- A cloud VM has hours at half its speed. Rounds are kept where a probe of one binary, run before
  and after each, reads as in a quiet hour. A probe that waits on its core does not see memory's
  own crowding: a reflow of 29 MB of cells read twice its time in rounds kept so.
- A pointer moved along ends one past its allocation, which `unsafe` forbids: each step is placed
  from the start by its index, for as many instructions. `-race` ends a test for it (`checkptr`),
  which no gate runs: run `go test -race ./core/... ./server` after a change to such a loop.
- Any function of `core/vt` that changes size may move all of them by 32 bytes,
  half a cache line, and terminal's frames then feed 3 to 6 % slower on the same
  instructions. Where `go tool nm` gives `Feed` another address modulo 64 in the
  two builds, pad one with a function of a file named to sort first.

- A function whose frame passes 128 bytes checks its stack by one instruction more, at each call:
  `csiDispatch` took 0.1 % more of `styled` by a string put together in an answer inlined there. `go tool objdump`
  shows it in the first three lines.
- A field of `slot` is written once a line, and a test of one read there shows in `BenchmarkFeed`:
  what a row's packed form begins with is kept as that byte (`ends`), and paid for the marks' test.
- A list that is asked for its end nearly always is looked at from there, a few entries one after
  another: a search by halving, four a mark, took 2,000 instructions where that takes 500.

## A core from a library

- The core in Go's library is a second Go runtime in the test binary. The suite, the fuzzer's
  workers and goroutines side by side pass on it, on Linux and on FreeBSD in qemu, under
  `GOGC=10`, on one processor and with `GODEBUG=clobberfree=1` too.
- What a host in Go loses to it is in core.md: the signal that preempts its loops, and on
  FreeBSD without cgo its own faults as well, where a nil dereference ends the test binary
  with no trace. The suite runs on it with cgo on there, as `go test` has it by itself.
- A fuzzer sees no coverage inside a library: a minute through one tests the boundary, and
  the core by chance alone. The core in Go is fuzzed as Go, in `core/vt`.
- Go keeps a test's pass by the variables it reads and the files it looks at by `os`: a library that the loader alone
  opens may be built again at the same path and the pass stays `(cached)`, so a test of one calls `os.Stat` on it.
- purego's `SyscallN` allocates its list of arguments, since a pointer written there escapes.
  A list that lies on the heap, passed on as `args...`, allocates nothing, and what it points
  to is then the caller's to keep there and alive: a field that holds the pointer does both.
  `go build -gcflags=-m` says `leaking param` of each slice kept so.
- cgo exports a function under a header's own declaration where the file includes it: the C
  compiler refuses one that differs. A `const` is a typedef in the preamble, and a handle
  that is a number a pointer to a struct left incomplete, which the collector passes over.
- A library, and a test binary with cgo, is built for FreeBSD on Linux in seconds: `CC` a
  script that runs `clang --target=x86_64-unknown-freebsd15.1 --sysroot=<dir> -fuse-ld=lld`,
  `<dir>` the guest's `/usr/include`, `/usr/lib` and `/lib`. The suite on it takes the guest
  some five minutes; a test binary run by itself there wants `go` on its path, or the tests
  that ask it for a C compiler skip.

## The client

- A test's socket goes under `os.MkdirTemp("", ...)` named in
  `XDG_RUNTIME_DIR`: `t.TempDir()` holds the test's name, and a Unix socket's
  path is at most 104 bytes on FreeBSD.
- The client's tests start their own binary as the server where none answers:
  `TestMain` plays a server that ends, saying `ALTERM_TEST_SERVER_SAYS`, or that leaves
  the socket to another, `ALTERM_TEST_SERVER_LEAVES` its path.
- A client is driven by hand in tmux (`new-session -d -x -y`, `send-keys`,
  `capture-pane -e`) against the real server, its `XDG_RUNTIME_DIR` a scratch
  directory; `send-keys -l $'\e[<64;5;5M'` is the wheel, as an SGR report. The
  window under Xvfb takes xdotool's keys and clicks with no window manager,
  warning of `XGetInputFocus`; xclip reads its selections, xprop its title, and
  `import -window root` takes its picture. tmux `kill-server` races a
  `new-session` right after it.
- A client scrolled back draws a frame only once the history rows it shows
  arrive, 50 ms at most, so a test answers each `History` before it waits for
  the `Ack`; the fuzz target zeroes each session's `since` between two draws
  to draw what it asked for and a fuzzed server never sends.
- Every value `view.Pane.draw` holds across its row copies is reloaded after each
  `memmove`, so code added around them cost every-row frames up to 4 %: the strip
  and the cursor are drawn apart, in `finish`, what a frame drawn whole takes in
  `anew`, and the copies hold the view and the frame alone. Instructions a frame
  under callgrind settle what timings on a cloud VM leave open, a run's total over
  its frames.
- openbox may miss a window that opens as it starts, and takes one that is there: open the
  window first, or once the root has a `_NET_CLIENT_LIST`, the last openbox sets as it starts.
- A window test may end, or skip, in any order: an X server lost as a window closes ends no
  process, but with a libX11 before 1.7, whose last words are `X connection to :1 broken`. A
  close meets that loss within half a millisecond of the server's SIGTERM, and hardly after.
- The window is dragged by its edge under Xvfb with openbox: press three pixels
  under the client area and move in small steps. `xdotool search --class alterm`
  finds it, as the root's `_NET_CLIENT_LIST` names it, and `compare -metric AE`
  counts the pixels two `import` pictures differ by.
- What the window draws is read by `import -window root -depth 8 rgb:-`, three bytes a pixel
  (`seen`). A test waits for a pixel that nothing else gives its color: the cursor's block
  on a screen still blank is the foreground's. A font for a test is made in it (`halfFaces`).
- A window is tried on Wayland under `sway` with no screen (`swaying`): `WAYLAND_DISPLAY` may be a whole path, so alterm
  keeps an `XDG_RUNTIME_DIR` of its own; `wtype -s` held open is the keyboard without which no window has the focus;
  `swaymsg` tells titles, app ids and places, and `grim` takes the picture, resampled at a scale that is not whole.
  An event that a test posts brings no serial, so a copy behind one after another program's is dropped: type it.
- Under Xvfb a test drives a client by `PostEvent` on the window's terminal,
  and a second `window.Window` pastes what it copied back through the server.
- A client slower than a drag is sent a shorter screen and its undoing in one update,
  the same size and rows, and an answer read ahead of the update that numbers it or
  overtaken by one: a property of resizes has the window, the client and the server's
  reader and writer go in any order (`driven`). Against the real server, a terminal
  that keeps every frame shows what one resize at a time never does.
- `shows` right after an event proves nothing where the strip read the same before
  it: post Ctrl alone and take its `Input` first, by when every frame before it is
  flushed. What runs apart, as a link's opener, is told by the whole list of its
  runs, the last of them unlike the one a fault would add.
- A link's opener is the test binary itself, `TestMain` writing its arguments to the
  file `ALTERM_TEST_OPENS_TO` names. The fuzz target lists no scheme, so it runs none.
- callgrind's count of a one-row frame moves by 0.5 % from run to run, by 0.1 of a whole
  one, what the runtime does beside it: set it against a copy's, as a time is.
- Where a frame's cost went is read by function: `callgrind_annotate` of a long run
  less that of a short one. A loop put in a longer function lost a register, 10 % of
  a selection's row, and had it back in a function of its own. With
  `--toggle-collect='*client).draw'` it counts what `draw` does alone, the same to 5
  instructions from run to run.
- A field of `view.View` moved past its first 128 bytes takes a longer instruction wherever it is
  read, and the padding that then fell in `reverse`'s loop cost an instruction a cell: what
  each row reads stands first.
- That the strip looks as it did is read from the build before: its `view` copied into a module
  outside the tree, and random tabs, messages and widths drawn by both. Where the shown tab has no
  room and a wide rune is cut, the two may differ.
- Of the strip's commands, starting all that are due from one goroutine has the client's threads
  sleep more often, 73 times a second for 57, and one frame for all their lines, 53 for 56, is
  within what one run and the next differ by.
- A bound of time is tested in a `testing/synctest` bubble over a client the test
  drives itself, `handle` then `draw`; one over a socket never idles there.
- An answer to a `History` may lack its first rows while the client's state still counts
  them: a full history let go of them and the update that says so is behind the answer.
  Taken as all there is, it left a blank row in a held view and ended a motion short
  (`session.coming`).
- A property of what the client shows is held against a model with every line of the core
  (`driven.whole`), in small and full histories, of lines that wrap over pages and of
  blank ones, on heights and widths undone. A line's number there is `State.Lines` whole,
  2^32 more each time the lines are numbered anew.
- The test terminal keeps each frame, so a test that steps for ever takes the machine's
  memory before its time is up: run a new one under `ulimit -v`.
- xdotool ends on an X error, its keys still down, where a key it types closes the
  window, and the server repeats them into the next one: end a session by `alterm
  kill`. Alacritty started with `-T` takes no title of its program's.
- What an idle client costs is read from outside: `clock_gettime` on the clock
  `(~pid << 3) | 2` gives a process's CPU in ns, where `/proc`'s ticks show none.
  Go's runtime wakes some 60 times in the 14 s after any one frame, so a blink is
  set against a plain character printed in its place.
- After a change to `client/history.go` the two properties of views, and those of the
  mode's, run 300,000 seeds more each, from an overlay of the test files, three parts at
  once in two minutes: faults came there at one seed in 100,000 and at none of the
  suite's own. A harness
  that plays the server sends `Wraps` as it does: without them nothing is found on a
  new width, and the fault reads as the client's.
- What a window shows is read from outside, on Xvfb and on a desktop alike: a key by
  `XSendEvent` needs no focus, and one pixel read each 0.4 ms tells a frame from the one
  before where each line of a log starts in a color of its own (scratch's
  `alterm-eval/window.py`). Its refs may be a tree not committed: `git stash create`.
- Every second seed of those properties has no row for the strip (`eitherStrip`), so that the
  mode's view is a row shorter than its screen: what goes wrong with a view gone down its
  screen, `Back` below 0, shows there at one seed in 100, and with the strip's row at none.
  Of each four two have the strip at the top, where a frame's row and its view's differ.
- The client's fuzz target stops counting at some 80 runs while the fuzzer
  minimizes: `-fuzzminimizetime=20x` runs it 570,000 times in its minute.
- A mark is typed into tmux as its bytes, `send-keys -l $'cafe\xcc\x81'`: bash leaves a
  `\u0301` as it is written in a C locale, and the search then looks for a backslash.
- A range over extras copies each field by field, 25 instructions a cell where one read in
  place by its index takes 13.
- A frame's instructions are counted by building the benchmark before and after
  (`go test -c`, `GOEXPERIMENT=simd`) and running each under callgrind at two
  `-test.benchtime=Nx`: the difference over the frames between is a frame's, whatever the
  set-up cost. The build before needs the test terminal's new calls to build on a newer
  terminal: add them in a worktree outside the tree.
- tmux started with `-u` and `terminal-features 'xterm*:hyperlinks:usstyle:RGB'` shows what
  a nested client hands on: `capture-pane -e` gives a link's OSC 8 and an underline's color.
- alterm whole runs in a test by `onTTY` (cmd/alterm): the test binary is the command for
  any first argument but a test's own, and the guard of itself. What `make` builds goes
  through the same tests by an overlay with its path in `os.Args[0]`'s place there.
- A far end that answers all it read in one write hides an answer that an end did not wait
  for: `onTTY`'s has each apart, and `onSlowTTY`'s each late too. One that comes as the termios
  is given back is echoed by nobody, so what runs after the client reads by `cat -v`. Under
  tmux and in real terminals lixenwraith/scratch's `render-eval/strays` counts them.
- An end that goes wrong once in 500 is found by counting ends by the thousand, status and
  words, a few runs at once. strace slows a client past such a race; the kernel's trace does
  not (`/sys/kernel/tracing`: `signal_generate`, `sys_enter_exit_group`, `sys_enter_write`,
  by `comm`), and words written to a closed descriptor are read in the binary, by address.
- `bench` opens its client's terminal itself (`nested`): what `show` comes to do beside is in
  its rows only once that does it too. The same tree without a thing is built by an overlay
  of `bench/main.go`, and runs in turn with its copy.
- A client's CPU in a run of 64 MiB is two to four of `/proc`'s ticks, and medians of twelve
  parted by a fifth on nothing: `-mib 512` tells.
- A nested client's first frame comes 4 ms later in half of its starts, tried again
  (`retryAfter`) as the terminal had yet to answer: medians of one binary part by that, so
  builds are compared by the starts that had it at once.

- A client is driven against a tree by `hub` (client/hub_test.go), a stand-in server that does each
  `Change` and answers when it is told to. Where a test sends its own trees they are those a server
  sends, or `sound` ends the client.
- `terminal.EventKey` is 0. `hub` took a key for an event whose type is not that and so noted none, and a property that
  compared what two of them had been typed held on two empty lists: count what was noted, and not what was pressed.
- What a client hands a shell, or asks of it, is tried with a second client on the same pane, whose own line is empty: it
  undid what the first had handed over, and its question ended a search of the first's. Both have the focus in the tests, as
  two windows on two machines do.
- The properties of a line run over 700 seeds (`client/line_test.go`), and what is left is one in 10,000 or rarer: after a
  change of `client/line.go` they are run once over 100,000 others.
- That keys typed behind a focus wait is found with the server stopped as they come (SIGSTOP), a hundred
  times: one that answers at once hides it.
- A program's name follows its shell's by a moment, `shell` and then `sh`: two clients are compared once
  both rest, and again where they part.
- `view` compares a frame's lists by where they lie (`same`): what changes one gives it another slice.
- What a frame pays with one pane is paid per pane by all: a map looked up in `client.update` cost 31
  instructions, and what the strip shows, copied to be compared, 55.
- A row of `BenchmarkFrame` slower at the same instructions may be where the linker put its functions: 10 %
  on a selection's or a link's row, in either build. Eight builds of each with
  `go test -c -ldflags=-randlayout=<n>`, their medians compared, tell that from a cost. A whole frame's row wants
  thirty: one with a link ran from 25 to 31 us by its layout in either build, and six of each had them 6 % apart
  at p < 0.001, as rounds of one layout are no rounds of their own.
- A script (`listen`) that ends as it posts the client's last key closes the connection under that: it ends
  by what the client sends, or by `hangsUp`.
- toml's parser says the line after for what ends with its line (a key set twice, a bracket left
  open) and none for a key it takes for no key: `config.unparsed` asks it of the file's first lines.
- A key is added to `alterm.toml.default` with its comment above it or on its line, then to `document`, or a command's to
  `commands` by its table and its name there; `go test ./config -update` writes `defaults.go` and `alterm.lua.default` and adds the key to the two files beside, and one that
  `doc/settings.md` does not name fails there. A command's comment is on its line and says by itself what it does, with
  no word of the line above: the keys window shows it so, and whole in 80 columns, which is some 40 letters
  (`TestTheKeysWindowFitsIn80Columns`).
- A test's settings are laid over those of `config/configtest`, tmux's keys and no colors, and not over the defaults.
- A test's settings are put together of texts: ahead of the first header a key is written whole (`keys.nested = true`), and
  a table that two of them have is refused as twice there. `[keys]` behind such a line is too, and `[keys.tab]` is not.
- An alterm as it was released, in a test beside this one, refuses this one's settings: the two run with an empty file.
- An upgrade adds a comment with the key it is of, by toml's rule: one that goes on under its key is the
  next key's, or is lost where the file has the header it was behind.
- A change to how settings are read is checked by the reader before it: its `config` as a package beside a
  copy of the tree, both given `some`'s files and a fuzzer's, their `Config`s compared by `%+v`. Of several
  values of a wrong type in one table either names any, as a map has no order.
- That two clients are alike is read from what their terminals and servers were told, key by key
  (`played`, `like`): each line taken out of `client.use` shows there within a few seeds.

- A config struct with another field does not build beside the `defaults.go` it is written to: put
  `func ownAs() (file, loose) { return spelledOut(false) }` there first, and `-update` then writes it.
- A benchmark of a pane without the focus draws nothing until every pane had its rows: `BenchmarkFrame` ends
  where a frame is owed still.
- Two clients of one test are at other halves of a cursor's blink: `played.serve` has it begin anew.
- What goes by a shell's marks is held to the text alone (`shell`, `spotOf`): each prompt has a number that no line
  else has. The lines that found faults there are an empty one, one left by Ctrl+C (130 behind a command that
  passed), output that ends in no line's end, and a clear that takes a command's end and leaves its output's mark.
- A key that waits behind a look or a change is done inside `draw`: of the fuzz target's keys a zoom so draws one
  frame of the grid it left.
- Ubuntu has zsh and fish as packages, fish 3.7, which takes doc/shell.md's lines: without them the shells' tests skip.
  zsh is the one that finds most: with those lines it says each command's end twice, at one cell where the output
  ended in a line's end (`entered.twice`), and what passes in bash alone is not done.
- A struct of more than four fields is no value of registers to Go: one that a frame hands on by value is copied in
  memory at each call. callgrind's lines (`callgrind_annotate`) show it at the braces and the returns.
- Neovim asks for a selection by OSC 52 from 0.10 on alone (`let g:clipboard = "osc52"`), which Ubuntu's is before:
  its release's tarball runs from any directory.
- scratch's `alterm-eval/start` ends each client half a second late, as its far end leaves an ask unanswered: 200
  rounds of three take five minutes, of which nothing is in the figures. It answers only a question that one read holds
  whole: one cut in two is never answered, and that client waits for ever. Given each byte as it comes, and answering
  while it ends a client, it runs 400 rounds of three in 17 s and stalls at none.
- What a cursor's settings draw is read as a frame against the one a client without them has, cell by cell
  (`newPointed`), over cells of every kind, wide ones among them.

- Which fonts have a rune is asked by `fontTools` (`getBestCmap`), and what the window draws of it by a
  `glyph.Raster` over `atlas.HackFamily()`, pixel for pixel, with no display: a scene of cells is a picture in
  1 ms. Whether a mark touches the text beside it is counted there.
- Debian's console fonts draw heavy and double lines as light ones, and have `▴` and `▸` and neither `►` nor
  any half block: `psfgettable` lists what one has.
- vi's commands are held to Neovim by a Lua script of its (`nvim --clean --headless -l`), text, cursor, mode and
  registers behind each row of a table: a command fed alone, `silent!` and with `ttimeoutlen=0`, as one that fails drops
  the keys behind it and a message waits for a key.
- A shell's editor is tried in alterm whole, a client over its server in a terminal of the test's (`editsIn`), and at
  once with every other test on the machine: what a shell does 100 ms late, or not until the next key, shows under load
  alone.
- What shells' editors do that their manuals do not say: bash's `bind -x` finds no command where a search replays its
  key, but for one behind a macro; readline and zsh take Escape and a chord behind it for `\e\e[...`; fish runs what a
  key is bound to with bracketed paste off, lets go of a Ctrl+C that comes then, and has Enter right behind a paste be
  of the paste now and then; zsh evaluates what is assigned to `CURSOR`, and bash what is compared by `-eq`.
- A person's Escape is a write of its own: with a key right behind it, it is Alt with that key.

## Keys by hand

- A real terminal's state is read from inside it: `CSI ? u` for its key flags,
  DECRQM for each mode, `tcgetattr`, ended by a DA; asked before the client and
  after it, whatever ended it. kitty and Alacritty run under Xvfb with
  `LIBGL_ALWAYS_SOFTWARE=1`, a display each so both run at once, and answer all
  three; tmux 3.4 has no key flags.
- A letter typed comes unshifted with keys in full, Shift beside it, from a terminal of
  bytes too: a line put in to act on `ev.Rune == 'P'` never does.
- A kernel console is there to try: `/dev/tty8`, on FreeBSD `/dev/ttyv9`, as the controlling
  terminal of a session of its own, its keyboard's mode read by `KDGKBMODE`.
- xdotool given raw keycodes locks xkb's group 0 first, so a second layout is
  never pressed: lock the group with `XkbLockGroup` and send the keycodes by
  XTest, some forty lines of Python's `ctypes`. A layout alone (`-layout ru`) has no
  Latin group for a Ctrl chord to fall back on: `us,ru`. Xvfb forgets its layout as its
  last client leaves, `setxkbmap` itself, unless run with `-noreset`, and Alacritty
  reads no key until a window manager gives it the focus: openbox.
- `xdotool type` presses no Return for a line's end: `xdotool key Return`.
- What a terminal makes of a chord is read by pressing it for a program that writes each event down,
  and behind it `z`, F5 and two letters that number it: a chord that begins a sequence takes the `z`
  along, and one that the terminal keeps for itself, as Alacritty's vi mode, shifts no other's line.
  Openbox is given a file with no keys of its own, kitty `clear_all_shortcuts=yes` and xterm
  `metaSendsEscape: true`; the X server keeps Ctrl+Alt+F1 to F12 whatever runs.
- Keys pressed in xterm for alterm in tmux are tmux's first, whose prefix is `ctrl_b` as well: `set
  -g prefix None`. `send-keys` goes past it.
- What shows for 100 ms, as a `flash` does, is caught by reading one pixel each half
  millisecond (`XGetImage`) and keeping the frame it first changed in.
- Alacritty keeps Ctrl+Shift+Space for a mode of its own, so nested in it a chord bound to
  that is never read.
- The window on Windows is tried under Wine, set up as terminal's notes have it: a
  scratch test over `openWindow`, built by `GOOS=windows go test -c -overlay`, prints
  what xdotool's keys bring under openbox. `Browsers`, a value of the registry's
  `HKCU\Software\Wine\WineBrowser`, names the program `rundll32` hands a link to.
- What a Wayland window hands on is read from `WAYLAND_DEBUG=client`, frame by frame with its rows, and what GNOME then
  shows from `org.gnome.Shell.Screenshot`, 30 pictures a second under `gnome-shell --headless --unsafe-mode`: a cursor's
  blink is told so to the 30 ms. GL's cells are had with no GPU where `software` of `ximage.go` says false.
- A GNOME newer than the machine's is run from a root of its own: `debootstrap` of that Ubuntu (resolute has GNOME Shell
  50), `gnome-shell` put in by `chroot`, `/proc`, `/dev`, `/dev/pts` and `/sys` bound there, and a `dbus-daemon
  --system` inside. `/run/systemd` is moved away in it, as the shell else asks for logind and ends.
  `org.gnome.Shell.Eval` clicks the launcher by `Shell.AppSystem.get_default().lookup_app('alterm.desktop').activate()`,
  which shows the window there is and starts no second alterm; a played keyboard's backend is
  `global.stage.context.get_backend()` there. Unmount all four before the root is removed.
- A title that sticks behind an `ssh` is tried with an `sshd` of one's own on a high port (`-f /dev/null -h key -o
  AuthorizedKeysFile=...`) and `bash --rcfile` with a title in its `PS1`; `xdotool getwindowname` reads it.
- What the window shows is read as text through a second client of the same
  server, in tmux with `capture-pane`; it takes the size only once it types.
- The first key sent to a window just mapped is lost under Xvfb with no window
  manager: wait a second, or click it.
- `xdotool key ctrl`, twice within the time, is a double tap. In xterm and tmux it is nothing at all.
- Shift or Ctrl alone is an event of its own, so a hand-made `Input` of a chord
  is not what the client sees: down Ctrl, down `b`, up `b`, up Ctrl.

## Builds

- A session's container lacks most of what `.github/workflows/gates.yml` installs, and is root's: install the same, and run
  `make verify` as a plain user too, with `XDG_RUNTIME_DIR` set, as a desktop and GitHub have it. What root never saw: of a
  variable that a program is given twice a shell takes the last, and Go and Python the first, so the tests' clients went to
  that user's own server; and `/proc/<pid>/fd` of a process that has ended is root's alone until it is asked after.
- What a test's shell finds on its machine is not the test's: GitHub's leaves zsh's directories to all, at which
  `/etc/zsh/zshrc` stops to ask (`zsh -d` reads none of it); FreeBSD's `~/.profile` sets `EDITOR=vi`, by which zsh has vi's
  keys and no search at Ctrl+R; and fish, as it first starts in a home, has a python read every manual page, which holds the
  terminal meanwhile.
- vttest's walk takes 45 s, and beside the other suites it takes a pause of the program's for its end now and then. It is run
  by hand, as `go test -run Vttest ./core/coretest`.
- A test binary started in the background of a script (`&`) ignores SIGINT, and one under `nohup` SIGHUP: a window's
  test then waits for ever. `env --default-signal=INT,HUP` ahead of it has them back.
- `make verify` under `nohup` waits for ever in `TestAWindowAskedToEndLeavesItsTabs`: a client heeds a SIGHUP
  that was ignored as it started, and the test asks it to end by one.

- The module proxy lists a terminal v0.40.0, v0.26.0's code under a tag since taken
  back, which `@latest` and `-u` took until terminal v0.41.0 retracted it: name the version
  to `go get` all the same.
- The module proxy keeps a version's absence for up to 30 minutes, so a tag
  pushed after someone asked for it stays `unknown revision`: `GONOSUMDB` for
  the module takes it from the repository meanwhile, and sum.golang.org's
  lookup gives the same hash once it has it.
- Until the terminal version `go.mod` names is tagged, build under a `go.work`
  outside the tree that uses alterm, terminal and `terminal/window` and has
  `replace github.com/lixenwraith/terminal vX.Y.Z => <its checkout>`: without
  the replace every build fails on `unknown revision`. font, and `terminal/window` at a version of its own to
  come, take a `use` and a `replace` each likewise.
- Run the gates on the commit: a build of a tree with nothing edited names that, and an update takes two such for one alterm;
  of any other tree it says `dirty`, and is the same as none. A test that passed while it was edited may fail from then on.
- No BSD make is installed in a cloud session: the Makefile's `!=` lines are
  written as vif's, which runs under both. FreeBSD's own make runs `make verify`
  in the machine terminal's notes describe, given `GO=` for Go's release
  tarball: the Makefile names `go127`, the package's binary.

- `make install` is tried with `bmake` on Linux, FreeBSD's own make. `FOR_USER=yes` has root lay out a
  user's install, `HOME` a directory of the try's own.
- That a desktop takes alterm for its entry is seen under Xvfb with `XDG_DATA_DIRS` at the `share` of an
  install: `rofi -show drun` finds it by its name, and `plank`, whose bamf is asked on D-Bus for the
  `ApplicationForXid` of the window, names the entry's file.
- bash's `compgen -W` expands the words it is given: a group's name goes to it never.

## The server

- A goroutine that takes a session's lock over and over starves it, however short it holds
  it: `sync.Mutex` puts the waiter to sleep and lets one that runs take the lock again
  first. `bench` pinned to a core each hides most of it, as the two share one: run
  `-cpus ''` as well.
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
- An order of the server's goroutines is forced by a client that does not read: once
  a byte of an update larger than a socket holds has come, nothing else goes to that
  client until it reads on.
- That nothing waits on a session is held by steps, not by time: a test holds each step in turn twice as long as
  the one before (`longer`) and counts those that go by, which few are on any machine.
- What a slow machine fails is found in a minute or two by a suite with `-parallel 64` on two CPUs (`taskset -c 0,1`), and
  for a test alone by 16 copies of it on each, 30 for one that takes under a second. Of what comes there, a tree that a server
  had and would not take again was no race; a program that writes until the test ends writes more than a history holds; and
  `TestAClientsLastWordsAreAllThatFollowsIt` and `TestAHandOverUnderWayTakesNoOther` fail as a terminal's answer comes past
  the 2 s, and a command's past the 10, that are waited for it.
- One case that fails by chance where its sisters never do is no slow machine: a window back before the server had seen it
  leave failed one in some ten runs, and more time over it would have hidden that. A test whose time is the thing tested is not
  `t.Parallel`: so it runs ahead of those that are, with nothing beside it.
- A temporary directory's name has up to ten digits, and by how many a row that shows it breaks elsewhere: with seven, 1 of
  430, one broke at a blank, which a test that joins rows trimmed of theirs loses.
- A test of `cmd/alterm` has the settings, the socket and the terminal by its process's environment, so `TestMain` runs each
  in a process of its own, as many at once as `-parallel` says. One named alone by `-run` is run in the test binary itself.
- A bound of time that a test needs to be met is one of the processor's (`lua.Bounds.Work`), or is waited for by what shows:
  a mode on the strip, a row, `1 attached`. A key typed behind what a shell puts on a line waits for that to be shown.
- What keeps a session in memory is asked of a `weak.Pointer` to it and `runtime.GC`:
  a stopped `time.AfterFunc` holds what its function does for as long as the timer is
  held, and a slice cut to `[:0]` what it had.
- A hand-over's tests run alterm's own binaries, `variants` of it built with lines put in by
  an overlay: a line of `handover.go` changed there is changed in `faults` too. A fault
  that waits makes the file `at` and goes on once there is one named `on`: a test that
  sleeps to be in the middle of a hand-over is not, under emulation.
- Those binaries are built of the tree, so a mutant of the server is a copy of the tree, not
  an overlay of the test. Their races are seen where a copy builds them with `-race`, by
  `GORACE=log_path=<file>`: a server's standard error is `/dev/null`, and `go test -race`
  watches the tests alone.
- The hand-over's tests build alterm of the tree they run in, as they come to it: edited meanwhile, it
  fails them in ways that name no build. A fault that shows once in ten runs is hunted in a copy
  (`git archive`), two builds at once.
- What a client asks by the socket may overtake what a program wrote before: 3 times in 400 with
  eight processes spinning on four cores. A `poll` of the master has the kernel hand on what it holds.
- A shell takes a line's end in a paste as text (bracketed paste): Enter is a key of its own.
- `TestAShellsLinesTellOfItsCommands` takes the shells on the path, so newer ones are put first on
  it: fish 4 from the archive its PPA has, bash from ftp.gnu.org, both reached from a cloud session.
  What each prints around a prompt is read by a recorder on a pseudo-terminal, a line a read.
- A test that puts an entry of its own among `s.past` or `s.sessions` gives it a number no session
  had: one's end takes out its own, late.
- A test that ends by its timeout, as a mutant's does, leaves its servers and what they run,
  one of which may write without end: `pgrep -f alterm-builds` before any timing.
- A client ends on a message of a type it does not know, so the server sends a new one only to a client that
  asked for it: one that the client's part of comes later needs no change of it meanwhile.
- `lines` of the hand-over's tests reads history by the state the client had, which may be from ahead of its
  program's last line feed: the oldest line is then missed, at one run in some forty under load.
- `encoding/json` adds 0.8 MB to the binary, a sixth of it: the list a server hands on is
  written and read by one walk of its fields, which its test holds to every field there is
  by reflection.
- An end of a socket pair that a parent keeps open hides that its child ended: a failure is
  then seen by its bound alone, seconds late, and every test still passes.
- `syscall.Exec` puts back the descriptor limit the process was started with, and a call
  that fails leaves it so; Go's own `Setrlimit` would hand the new one to every child.
- The client and the server are tried whole, a copy counted at the outer terminal, by
  `alterm new` on a `pty.PTY` whose far end is a `vt` core that answers, late where a
  link is meant: 12 ms a run, and faults of order showed there at 1 run in 100.

- The server's suite takes a minute in one process and 25 s in three: `go test -c`, and each run in `server/`
  with every third of the names that `-test.list .` gives. Many of its tests wait and few compute.
- `anyChange` made the layouts that `testdata` keeps of each version: a draw more or less in it is another tree,
  and those tests fail. What else there is to do to a tree is `anyLay`'s.
- `TestAShellRunsBehindTheServer` ends with status 0 for 129 at one run in 100 under load, in v0.39.1 as well: the
  shell reads its terminal's end ahead of the hang-up.
- What is typed to a shell by one command of a script is not read yet as the next asks: a shell at its prompt looks
  as one that has the line still to read. The next is typed ahead, or a read comes too soon, once in a while.
- The rows of a program that writes on are read in several answers: a screen's blank row in one is text in
  the next, so the answer that has the screen's last row is the last.
- What a program is typed in a shell's place is tried with `stty -icanon -echo; exec cat > file`, which takes keys
  as a line editor does, and the file has them: as the shell, behind `.bashrc`'s last line, and behind a pipe.
- fish leaves a python in its own process group as it first starts in a home, and once that ended its zombie, till
  a key comes. bash gives what its files leave behind (`&`) `/dev/null` for its input, fish and zsh the terminal.
- `TestClosingTheTerminalHangsItsProgramUp` of `pty` fails now and then beside other packages'
  tests: the shell's `read` ends with its terminal ahead of the trap the hang-up is to run.
- A session with a fake program and no socket (`alone`) runs in a `testing/synctest` bubble: what
  a server does in an hour of rest is seen at once, to the millisecond.
- What is sent while a lock is held that another client's keys take holds that client up for as
  long as this one reads nothing: send once it is let go of. A client with a large update unread
  (`io.ReadFull` of its first bytes) shows it, and any order of the reader's answer and the writer.
- The tree's rules are written in the notation of its `String` in the tests: a rule's example is a
  line, and a run that fails prints both trees.
- What an older alterm makes of this one's messages is asked of that one as it was released: `build(t, of0440)` makes it
  of its commit in the repository's history, and a checkout without that, a guest's or a shallow one, skips unless
  `ALTERM_TEST_V0440` names the binary. alterm's versions may have no tag yet: none is asked of the module proxy.
- When a program changes its terminal's settings is seen by a probe that asks for them 20,000 times a second beside the
  output it reads: what looks fine by a look 100 ms later is there by a millisecond's race with one at the read.
- What a server does while a game plays is counted by `strace -f -c` and by its threads' voluntary switches: `bench`'s
  frames written 60 times a second, as those that `bench` writes as fast as they go never have a reader wait.
- An alterm of before a form of the list is a `variants` entry with the versions put back, and
  speaks the messages of today under the number of then; the binary of a release is built from a
  worktree and tried by hand.
- Of a pipeline whose first program ended a scan of `/proc` finds the rest at 30 us a process: a
  walk down from the session's first process, by `task/*/children`, passes over the machine's.
- A job of an interactive shell outlives the shell where nothing ends it: one that reads the
  terminal in the background stops, and a stopped job is hung up as its shell goes.

- What becomes of a window between a `Become` and its next Hello is tried by a binary that is slow to start, a script of `sleep
  2; exec alterm "$@"`, and by one that cannot be run, a text file made executable, each named to the server by `WordClients`.
- What two windows do that start at once shows in one try of twenty by real binaries, and in each where the server is slow to
  attach them (`plays` in cmd/alterm).
- A test that ends a server has it as its own child: `serves` hands `alterm -server` a socket and a lock as
  its descriptors 3 and 4, as the command that detaches it does, so the pid is known and its end waited for.
- What a server keeps lies under `XDG_STATE_HOME`: a test or a script that names another `XDG_RUNTIME_DIR`
  names that too, or it leaves a directory with the user's own.
- What a Linux console shows is seen on one, not in xterm under `TERM=linux`: qemu boots a kernel of `linux-image` with
  `vga=791` and an initramfs of busybox, `setfont`, a font and alterm in half a minute without KVM, `sendkey` types and
  `screendump` is the picture. Without `vga=` it is VGA's text mode, which with a font of 512 glyphs (`Uni2-Terminus16`)
  has no bright text. `setfont` says nothing where it did not: look at the glyphs.
- A shell hung up tells nothing by its status: bash ends by the signal, zsh exits with 1, fish and dash as they
  like. What a shutdown took is known by when alone.
- Text that wraps at the screen's foot has the row it goes on to filled with the ground in force, and one that
  wraps higher up has not: lines fed anew under a ground of their own so need that row's end erased (`unfill`).
- A fuzz target over files that bring sessions back stands at 0 runs a second where an input's sizes take the
  memory: look at the workers' resident size before calling it a hang.
- What works through a session while its program writes is tried with one that writes as `yes` does, with no
  pause: a pass that begins again each time it is outrun never ends, and a slower writer hides it.
- What a timer does may set it again: a server at rest is counted from outside, its threads'
  `voluntary_ctxt_switches` over a minute, with each setting that has it do something.
- zsh has a paste bracketed only from behind its prompt on, where bash asks ahead of it: a test that types at the
  prompt's mark waits for `ModeBracketedPaste` too, or a tab in its line completes. fish takes the space ahead of
  a pasted line and the tabs in it away.
- bash's `HISTCMD` stays as it was behind a line that its history leaves out: by that alone a hook knows that
  `history 1` is the line before.
- A suite started by `&` from a script has SIGINT ignored, and its programs too: a test that interrupts one waits for
  ever. `env --default-signal=INT` ahead of it puts that right.
- A size, a color or a count kept as bytes may hold a line feed's: a cut is made where a line was begun, never
  at the next byte that is one.

## bench

- A pseudo-terminal's read brings what its line discipline has passed on: 1.4
  to 1.7 KB of cooked text to a reader that keeps up, 100 B of a number a
  line, 8 KB raw; a slower reader gets more a read. A benchmark that feeds 64
  KiB at a time is not the session's path.
- `taskset` pins a process only when it starts pinned: Go's
  `SchedSetaffinity(0)` pins the calling thread alone, so bench starts itself
  again under `taskset` or `cpuset`, and each process it runs under its own.
- This kernel's `/proc/<pid>/schedstat` reads 0 (no schedstats): CPU comes
  from `stat`'s ticks, which keep an ended thread's time, and wakeups from each
  thread's `voluntary_ctxt_switches` under `task/`, which `status` gives the
  main thread's alone.
- tmux 3.4 holds a synchronized update around a whole redraw alone, and writes
  each line as it parses it: its frames cannot be counted from its output.
- Its lines for benchstat go to `-o` alone.
- SIGUSR1 ends a process that has not asked for it: bench signals for a
  profile only its own processes, which register before they announce.

## FreeBSD in a machine here

- GitHub's job has it in minutes, by hardware: a machine here is for what that does not tell.
- What a test starts on a terminal there is the child of the session's leader, which is alterm's own and what `State().Pid`
  names: its arguments are the leader's (`nested.pid`).
- The cloud image's `nuageinit` takes `users:` from `user-data`: root with a key,
  and a user of the test's own, reached by `ssh` for a login's environment.
  `su -m` keeps `HOME`, so a session started in it fails on root's home.
- `kill -STOP` the qemu process while benchmarking on the host, and `-CONT`
  after: an idle guest under TCG still takes host CPU.
- Modules reach the guest as a `file://` `GOPROXY`: the host's
  `$GOMODCACHE/cache/download` of the modules `go.mod` names, with
  `GOSUMDB=off` and `GOTOOLCHAIN=local`. `make verify` there takes twenty
  minutes; under `nohup`, as a long run is started, SIGHUP is ignored. Run it a
  package at a time, each test alone (`GOFLAGS=-p=1`, `TEST='go test -parallel 1 ./...'`):
  with others beside them the tests that hold alterm to a time fail under emulation.
- The tests that build alterm need no Go in the guest: the binaries are built on the host by `compile` with
  `GOOS=freebsd` in its environment, and a script named `go` on the guest's path copies the one that `-o` names.
  The server's tests take half a minute so, from a tree of `wire`, `core`, `server` and `doc`.
- So does every package: `go test -c` for it here, run there in its directory of the whole tree. No variable of such a run
  begins with `ALTERM_`, which a test counts. FreeBSD's own make wants the go command as `go127`, and `client`'s tests
  take a quarter of an hour there, past the ten minutes that Go gives a package (`-timeout`).
- A run of tests cut off by `timeout` leaves the servers it started, and a program that writes without end in one of them:
  each takes a CPU from all that is measured or tested after. `ps` is looked at first.
- The guest rebooted (`shutdown -r now`) is back in a minute, and shows what no signal sent by a test does: in
  which order a machine ends a server and its shells.
- FreeBSD's `head` and `tr` write a terminal a line at a time, a system call each:
  a test that fills a session has `cat` write a file.
- A cloud session's image has no qemu: apt's `qemu-system-x86`, `qemu-utils`,
  `genisoimage` and `openssh-client` (for `ssh-keygen`) bring the machine up, and
  Go's FreeBSD tarball from go.dev goes in over `ssh`. The guest has no python.
- A command over `ssh` starts with SIGTSTP, SIGTTIN and SIGTTOU ignored, and
  `signal.Ignored` reports none of the three: Go sees an inherited ignore of
  SIGHUP and SIGINT alone. A test of a program's signals runs itself again
  under `trap ''`, as an ignore set in the process is one Go sees.
- `PTY.Close` signals the foreground job there itself, and the leader passes the hang-up on:
  a client gets two SIGHUPs and dies of one that finds the first's event unread. A test
  that closes a far end puts `/dev/null` over the master instead (`dup3`).
- FreeBSD flags a process group orphaned only as one becomes so: a group that
  `setsid` made is not, so a typed stop at its default stops a session's leader,
  and `TIOCDRAIN` from the background signals its group unless SIGTTOU is
  ignored. A master's close sends SIGHUP to the session's leader alone; `TIOCSIG`
  on the master signals the foreground group at once. The release's own source,
  freebsd-src at `releng/15.1`, settles what a terminal does.
- A reader that starts only once the program's pid is gone (`kill -0` fails)
  finds the program's last output lost on every run where nothing waits for it,
  where readers racing the program lost 0.2 to 1.6 % of runs under load.
- Under emulation a Go binary's start and a fork of a Go process take about 25 ms
  each: the session leader's cost, where a shell's start to its prompt is 130.
- FreeBSD 15.1 loses writes to a file of memory that two threads make longer at once, 1 in
  9 (`shm_open2` with its flag to grow): one thread at a time loses none.
- The guest's disk is one file laid over another (`qemu-img create -b`), set up once: a
  machine that runs out of memory ends qemu first, and leaves a file system that no `fsck`
  of the boot repairs.
- FreeBSD's `tail` is two processes, the second one of init's in its group (`tail: system.fileargs`): the last begun of a
  group is no way to its parents.
- What FreeBSD tells of a process is asked by `sysctl` numbers under `KERN_PROC`, `sysctl
  kern.proc.args.<pid>` by hand: its arguments of whoever may see it, its directory of who may
  debug it alone, and a process group by a pass over all there are.
- FreeBSD names a process's file (`os.Executable`) only while it is there: once another
  has taken its place the call fails, where Linux goes on naming the path. No file is run
  by its descriptor alone there either: `/dev/fd` holds 0 to 2 and `/proc` is not mounted.
- So a client's guards there all run from one file, `$TMPDIR/terminal-guard<n>/terminal-guard`
  (`ps -o args`), which a client killed with no guard beside it leaves: tests have a `$TMPDIR`
  of their own (`own`). An upgrade is played by another build renamed over alterm's file.

## A script of settings

- A Lua interpreter in Go was tried and left: two of them ran past a bound of 1 s by up to 80 on work that they count
  as one step however long it is, as `utf8.len` of 7 MB. A process ends when it is killed.
- `string.rep(s, n)` is charged by some for its copies too, so a test's long text is made of parts, or it is refused
  for its size and the test shows nothing.
- An error raised in `host.lua` by level names that file's line, or none where `table.insert` called it: `refuse` looks
  for the nearest line of the script's.
- The client's tests of a script take real time, as another process has none of `testing/synctest`'s.
