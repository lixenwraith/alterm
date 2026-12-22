# The client

What a client does between the server and the screen a front end opened, the
terminal alterm was started from or a window. Package `client` holds it, `view`
lays out its frames and `config` reads its settings.

## Reaching the server

- A client dials `config.Socket()`. Where nothing answers it starts this
  binary as `alterm -server`, leading a session of its own with no terminal,
  and waits up to 5 s for the socket: a server that ends first is reported in
  its own words, one that never answers by its pid.
- `Hello` each way, then for `alterm` alone a `List`, whose newest session it
  shows or else starts one, then the `Attach`: the screen's size less the
  strip's row, and the directory alterm was started in.

## A frame

- Each session's screen is kept by `Update.Apply`. An update of the session
  shown owes a frame; of another, one whose bell rang marks its tab, and any
  other is acknowledged at once.
- A frame is flushed only while the terminal's `Waits()` is false, and tried
  again every 4 ms while it is true. Every update a frame shows is acknowledged
  once it is flushed, and the server sends a session's next update only then:
  behind a slow terminal the server gathers what changes, and the terminal is
  sent fewer frames, each whole.
- `view` keeps the frame and copies into it the rows an update marks alone; a
  scroll, another session shown, a new size or a list draws it whole. The strip
  is drawn only when what it shows changes.
- What a terminal has beside a frame's cells is the shown session's too, by the
  `Terminal`'s own calls in both front ends; a terminal's own title and shape are
  given back by its `Fini`. The cursor goes ahead of the frame, which ends at it
  inside its own update: its place, and its shape (`State.Cursor`) where it
  changed. The title and the bell go behind it: a frame waits while the terminal
  has output to write, 4.4 ms with a title ahead of it for 0.06 behind.
- The terminal is rung for the shown session's bell, then not again for 200 ms: a
  program can ring without end. One that sets titles without end has one a frame,
  so a terminal that reads nothing is owed no more.
- The terminal reports the pointer only while the shown program's modes ask,
  so its own selection and wheel work otherwise. Pastes arrive whole.

## Keys

- The terminal is asked for each key in full, from any source it has, for as
  long as the client runs, and for releases too while the shown program's key
  flags ask. `EventKeyReport` answers what it does report: the client tests
  its bits and never what it asked for.
- A key crosses the wire as it was reported, and the server encodes it by the
  program's own modes: one that asks for nothing reads a legacy key.
- `config` matches a key by the character it types with Shift or AltGr, by the
  key itself, by the base layout's where the layout's character is not ASCII,
  then by the main block's twin of a keypad key; the first bound is the
  command. Matching by the base layout everywhere would take Ctrl+X from a
  Dvorak layout as `ctrl_b`.
- A key typed before the answer arrives in legacy form, so a chord matches
  both: `KeyCtrlC` is `c` with Ctrl.
- Each key the client takes, however many are down, keeps its repeats and its
  release from the program; a press the program saw is always released to it.
- A modifier or a lock alone goes to the program, drops no prefix, leaves a
  scrolled view where it is, and types nothing that would make its client the
  session's size.
- The client puts the terminal back as it ends, on SIGTERM, SIGHUP and SIGINT
  too. SIGKILL and SIGQUIT leave it raw, on the alternate screen and, where it
  has the protocol, still sending keys in full, so nothing typed there is read:
  `reset >/dev/pts/N </dev/pts/N 2>&1` from another terminal puts it back.

## History scrolled back

- A view scrolls back through the lines a core holds: rows asked for by
  `History`, each answer placed by the `Lines` its core had sent to history as
  it numbered them, so lines that arrive and heights that change meanwhile shift
  nothing. They are kept while the view shows them, a page past it each way, and
  while a selection being made or taken spans them; on the live screen they go.
- One `History` is out at a time, and none goes again until the session or the
  window changes or an answer brings lines. It asks for as many rows more as the
  window is ahead of the session's height, which may have moved them by then. A
  frame that shows rows on their way waits for them, 50 ms at most, so neither a
  scroll nor a drag of the window's edge draws blank rows.
- Scrolled back, a view shows the same lines as `State.Lines` moves, never past
  the oldest held: as output arrives, and as a height sends lines to history and
  takes them back. A new width cuts other rows and leaves the view as many rows
  from the screen's top, and so does a change of both: the view goes with the
  screen, to newer lines as that gets smaller and older ones as it gets larger,
  and back with it. A drag of the window's corner takes the height alone at some
  steps, and may so leave the view a line or two off. Lines numbered anew let the
  rows kept and a selection go. The alternate screen, whose program draws every
  row, takes the view live.

## The pointer and a selection

- A window reports the pointer always, as a terminal does nested where
  `pointer = "alterm"`. The program shown takes it on the live screen where its
  modes ask and `pointer_modifier` is not held; a press's drags and release go where
  it went.
- A selection is cells of a session's lines, numbered from the first ever sent
  to history, so it holds its place as lines arrive. A change to a line it
  spans, the alternate screen or another session shown drops it.
- Its text is taken as it is made, once the lines it spans are kept: a row that
  wraps joins the next, the erased cells after a row's last rune are cut, and a
  line feed ends each other row but the last.
- A copy is the `Terminal`'s own in both front ends, 512 KiB at most: terminal
  sends a terminal nothing of a longer one and says nothing of it, so the client
  keeps the bound, and the strip says so.
- `Desktop` is what a window has beside its terminal, a paste from a selection,
  which the window's terminal carries for the client to find; nested there is
  none, and the outer terminal pastes.

## What a program sets beside its screen

A state counts it and a `Fetch` brings it.

- A selection a program sets, in any session a client shows a tab of, goes to the
  terminal as the user's do. As `Copies` moves past the count the session's first
  update showed, the client asks for both selections and hands on each put at a
  count past the last it took: once, and never one set before it attached.
- It goes behind the frame that marks the session's tab, and the next is asked for
  behind that frame, so a program that sets them without end is held to what the
  terminal takes: the client held 26 MB at most as one set 400 KB at a time.
- The tab is marked until the user, or another session's program, copies to that
  selection. A copy made by another program of the desktop is not seen.
- The settings' `program_copy` off, none is asked for.
- A cell's link is in its extras. A client keeps a screen's (`ApplyExtras`) only
  while a row of it may hold one, a bit a row saying which, and those of the history
  it keeps: a session with no link costs an update a test of two lengths.
- The link under the pointer is found as each frame is drawn, so it is the one there
  as the screen moves under a pointer at rest; a key or the focus lost takes it away
  until the pointer moves. Its URI is asked for once, and it is shown once that is
  here: a link the session holds no more is not.
- The pointer's every move is asked of the terminal only once a session has sent an
  extra, and is its program's only where that asks for it.
- A click opens the link the last frame showed and no other, so what opens is what
  the strip said. The opener runs in a session of its own with no terminal, the URI
  its last argument; one refused by what it holds or by its scheme, or an opener that
  fails, is said on the strip.
- On Windows an argument is part of one line the program it starts splits itself: Go
  quotes one that holds a space, a tab or a quote for the C library's rules, which
  `rundll32` does not follow, so a URI that Go would quote is not opened there.
- The colors a program sets are its session's alone. As `Colors` moves past the
  count the shown session's were read at, the frame asks for them and waits, 50 ms at
  most, so it is drawn with those its update was written in; another session's are
  read once it is shown. A cell of an index set, or of the terminal's own foreground
  or background where one is, is drawn in that color as it is copied into the frame,
  which a session whose program set none pays nothing for.
- What is asked of a session whose program ended meanwhile is refused, and the
  strip says nothing of it: only an `Attach`'s refusal is the user's.

## Measured

`BenchmarkFrame` in `client`: an update of the session shown parsed and
applied and the frame composed, at 240x66, its screen 240x65; the terminal's
own diff and encoding left out. Go 1.27.5 on a shared 4-vCPU VM, the median
of six rounds, the two builds in turn:

```
                               each update parsed anew    into one kept
                                  ns/op    allocs/op     ns/op  allocs/op
one row                             531            3       333          0
every row                         13619            3     14205          0
one row, every row composed        4754            3      4607          0
```

- Parsing each update into one the client keeps (`Update.Parse`) takes a
  one-row frame from 531 to 333 ns and its allocations, the message and its
  marks, to none. With every row the copies dominate, and the two builds are
  within the rounds' spread.
- Composing only the rows an update marks takes a one-row frame from 4.6 µs
  to 0.33 µs.

History and selection against the build before them, the same benchmark with
a selection being made over 21 rows and a view scrolled back half a page:
twenty rounds pinned to one core, the two builds in turn and a copy of the
first as the control; benchstat's medians, and callgrind's instructions a
frame over 20,000:

```
                                  ns/op              instructions
                              before    after       before    after
one row                          390      330         3955     3021
every row                      12390    12510        53831    52836
one row, every row composed     4285     4187        29386    28328
one row, a selection               -      458            -     5575
one row, scrolled back             -     4236            -    30467
```

- Drawing the strip again took a one-row frame about 1,000 instructions; drawn
  only when what it shows changes, the frame runs 15 % faster than before
  history and selection (p=0.000). Every row is within noise, and composing
  every row 2.3 % faster (p=0.000).
- That pays for what a live frame now does beside: the screen's wraps kept for
  a selection's text, and checks that nothing is scrolled, selected or kept.
- A selection reverses its cells in the rows drawn; scrolled back, every row
  is composed, from history and the screen.

Keys in full against the build before them, the builds in turn and a copy of
the first as the control: a key to the screen 1.02 ms before, 1.04 after, the
control 1.04, twelve rounds, on an outer terminal with no key protocol. A
one-row frame takes 336 ns for 329 on as many instructions, 2874 for 2881;
the other frames but a selection's, 483 ns for 476, are within noise.

The cursor in its frame, with the title, the bell and a copy nested, against the
build before them: `bench`'s rows, the two builds and a copy of the first in turn
eight rounds, two of them idle, pinned; medians, in which benchstat finds no
change (p ≥ 0.1):

```
                               before     after   control
plain, MB/s in                   70.9      73.8      76.1
       frames/s                   207       205       205
styled, MB/s in                  64.9      65.4      66.0
       frames/s                   154       158       156
scroll, MB/s in                  12.7      13.0      12.8
       frames/s                  66.6      63.4      64.3
frames, MB/s in                  85.2      89.0      87.1
       frames/s                  68.4      64.9      65.9
a key to the screen, ms          1.37      1.38      1.37
idle, wakeups/s                     0         0         0
```

- `BenchmarkFrame`, twenty-four rounds: every row within 1.1 % of the build
  before, the control within 1.7, and no allocation.
- The frames that moved the cursor outside their own update, of those a terminal
  that takes every byte at once was sent. The rest that do came within 1 ms of
  the frame before ([todo.md](todo.md)):

```
                               before     after
typing, a key every 25 ms    61 of 61   1 of 61
ls -la of a long directory     8 of 8   6 of 10
a dot a write, 3000 of them  45 of 45  19 of 20
```

- A cursor that blinks wakes the window's client: 2.5 ms of CPU a second, a 400th
  of a core, for the 15 s after it last moved, then nothing. A steady one adds
  nothing to the window's own 2.0. Nested, the terminal blinks it: a program
  asking for one cost the client 1.0 ms once, as printing a character in its
  place did, and neither woke it after.

A program's selections, links and colors against the build before them, the two
builds and a copy of the first in turn twenty-four rounds, pinned to one core: the
least of each, and callgrind's instructions a frame. benchstat finds no change in a
row both have (p ≥ 0.34), and none allocates.

```
                                      ns/op              instructions
                              before  control   after     before    after
one row                          370      393     365       2944     2935
every row                      15614    16000   15575      52777    52622
one row, every row composed     5504     5476    5461      28297    28109
one row, a selection             547      528     542       5488     5529
one row, scrolled back          5302     5263    5265      30382    30518
one row, a link marked             -        -     561          -     5916
every row, a link marked           -        -   25067          -   167169
one row, colors set                -        -     923          -    13874
every row, colors set              -        -   51090          -   759983
```

- What a frame with none of them tests for is paid by what the terminal is asked for
  (`follow`) being worked out only as the program's modes move.
- Colors a program set cost 2 to 3 ns a cell of each row drawn. A link costs the
  extras of each row changed, copied or cleared, and while one is marked a look at
  each of its row's cells.
