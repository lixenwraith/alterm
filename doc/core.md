# The core boundary

What a core is to its callers, the contract they rely on, and the suite that
holds a core to it. Package `core` declares the calls; this file says what they
mean.

## The calls

A core is one terminal's parser and screen, with the lines that scrolled off it:

- `Feed(p)`: the bytes a program wrote. A sequence cut at the end of `p` goes on
  with the next call's bytes, so however a stream is cut, a core ends the same.
- `Resize(cols, rows)`: a new size, at least one cell each way.
- `Rows(dst, y, n)`, `Wraps(dst, y, n)`: cells, and the rows that wrap.
- `Damage(dst)`: the rows changed and the lines scrolled since the last call.
- `Replies(dst)`: the bytes that answer the program since the last call.
- `State()`, `Title(dst)`: the size, the cursor, the modes, the counts; the title.

Nothing crosses but numbers, cells and bytes. A core keeps no slice it is handed
and hands out none it keeps: every `dst` is the caller's storage. Making a core
is each core's own call (`vt.New(cols, rows, history)`). A core is used from one
goroutine at a time.

## Cells

A cell is `terminal.Cell`, twelve bytes with no padding: the rune (four bytes,
little-endian), the foreground and the background (three bytes each, red, green,
blue), the attributes (two bytes). It is the cell a `terminal.Surface` draws and
liblxt's `lxt_cell`, so a core's rows reach a screen unconverted.

- A color is RGB; or a palette index, held in the red byte, where `AttrFg256` or
  `AttrBg256` is set; or the terminal's own, where `AttrFgDefault` or
  `AttrBgDefault` is set and the three bytes mean nothing.
- SGR 30 to 37 and 40 to 47 are indexes 0 to 7; 90 to 97 and 100 to 107 are 8
  to 15.
- An erased cell has no rune (0), the background in force when it was erased,
  the terminal's own foreground, which a cursor drawn as its cell reversed
  shows in, and no other attribute. A space a program wrote is a rune.
- A screen starts erased on the terminal's own background.
- A rune two columns wide by terminal's `RuneWidth` is a pair: the rune under
  `AttrWide`, then its spacer under `AttrSpacer` with no rune, in its style.
  What would break a pair (a rune over either half, an edit that moves or
  erases one half alone, a resize that cuts it) erases what it leaves of it.
- A rune of no width (a mark, a joiner, a format character) joins the cell
  before, which holds one rune and so keeps its own.

## Rows

- Row 0 is the screen's top row. Row -1 is the newest line of history, down to
  `-State().History`. A row past either end reads as blank.
- A line of history keeps the cells it left the screen with, cut or filled to
  the screen's width when read: a pair the cut splits reads erased.
- A row wraps when its text goes on in the row below with no line end between:
  a copy joins the two.

## Damage

`Damage` returns a bit for each screen row and a count of lines scrolled:

- The count is the lines the main screen moved up into history by: every row
  moved, as a line feed on the last row moves them. A scroll between margins,
  or on the alternate screen, is changed rows instead.
- The bits are the rows as they lie after that move. A row not marked holds
  what the row that many lines below it held at the last call.
- A row a scroll brings in is marked. After a resize every row is, and the
  lines it moved into history are counted.
- Nothing is reported twice: a second call with no bytes between reports none.

`State().Lines` counts every line sent to history, kept or not, so a view
scrolled back holds its place as lines arrive.

## Replies, state and title

- An answer is no longer than eight times the bytes that asked for it.
- Device attributes are answered `CSI ? 62 ; 22 c`, a VT220 with color,
  whatever the core.
- `State().Modes` holds the modes a view and an input encoder read; `Keys` the
  key protocol's flags; `Cursor` the shape DECSCUSR asked for.
- `Titles` and `Bells` count: a caller that sees one move reads the title, or
  rings.

## Tiers

Each tier holds the ones below it. A core says which it passes.

- Tier 0, what lixenwraith/terminal sends and a plain shell's lines: text,
  UTF-8, CR, LF, BS, HT, wrapping and DECAWM; CUP, CUU, CUD, CUF, CUB, CHA,
  VPA; ED and EL with the background in force; SGR's attributes (strikethrough
  and an underline's shapes among them) and colors in every form, an
  underline's color read and dropped; DECSTBM with LF and RI; REP; the
  alternate screen (1049); the
  modes of `core.Mode`; DSR 5 and 6, DA1; the key protocol's push, pop, set and
  query; DECSCUSR; titles; strings and sequences it does not act on read to
  their end; history.
- Tier 1, what full-screen programs edit the screen with: ICH, DCH, ECH, IL,
  DL, SU, SD and the damage they make; DECSC and DECRC, CSI s and u; origin and
  insert modes; tab stops, HTS, TBC and CBT; IND and NEL; the special graphics
  and British sets, SO and SI; the alternate screens of 47 and 1047, 1048;
  DECSTR and RIS; a resize that keeps the cursor's row; wide runes in two cells
  and a cluster in its first rune's.
- Tier 2: reports and strings (OSC 4, 8, 10, 11, 52, DECRQM), history erased
  by ED 3, a screen reflowed on resize.

## The suite

Package `core/coretest` is the contract as tests:

- `coretest.Run(t, tier, new)`, from a core's own test, runs every case up to
  `tier`, each a program's bytes and the screen, cursor and answers they leave;
  `Check` on each case's bytes cut at every byte; and frames drawn through
  `terminal.NewWithBackend` onto the core and read back.
- `coretest.Check(t, new, in, cut)`, from a core's fuzz target, holds any bytes
  to: the same end however they are cut; rows not marked unchanged; nothing
  reported twice; a cursor on the screen; bounded answers and history; any
  size taken after.
- The cases' own test replays each through tmux and compares the screen and
  the cursor, so a case is not one reading of a standard. A case tmux differs
  on by design says why in `apart`.
- A new case goes in a file of `core/coretest`, at the lowest tier a terminal
  needs it for.

## The core in Go

`core/vt` passes tier 1:

- `Feed` walks DEC's state machine as Paul Williams drew it, a table of the
  action and the next state for each state and byte; the strings no core reads
  (DCS, SOS, PM, APC) are one state. Printable ASCII, found eight bytes at a
  time, and runes past it are written a run at a time, a CSI's parameters read
  in one loop.
- Every row, both screens' and history's, is a row of one pool, a screen the
  list of its rows' numbers: a scroll moves numbers, a line sent to history
  keeps its row, and once history is full its oldest comes back erased as the
  new bottom row.
- The pool holds at most 2 × rows + history rows as wide as the widest screen
  yet, 12 bytes a cell, and grows by doubling as history fills: 10,000 lines at
  120 columns are 14.5 MB. A resize wider than any before copies every row.
- Once history is full and the alternate screen has shown, `Feed`, `Rows`,
  `Wraps` and `Damage` allocate nothing (`TestAWarmCoreAllocatesNothing`).

`BenchmarkFeed` feeds each workload 64 KiB at a time to a screen of 120 by 40
with 10,000 lines of history, taking the damage after each: lines of words,
plain, styled as ls and compilers color them, and past ASCII; and what terminal
v0.26.0 writes for a full-screen effect and for a pager scrolling three rows a
frame. One cloud VM of four cores, the first core's test binary, a copy of it
as a control and this core's, in turn twelve rounds, pinned to one core;
benchstat's medians, MiB a second:

```
                 first core   this core
plain               27.18      368.81
styled              36.79      132.46
utf8                31.28       67.00
frames, plasma     150.80      408.70
frames, scroll      81.38      321.28
```

Every row is p=0.000, and the control read no change. The first core allocated
once a pass of frames, this one never. A scan of the same runs thirty-two bytes
at a time with AVX2, under `GOEXPERIMENT=simd`, ran 9 % fewer instructions on
plain text and no faster, plasma's frames 19 % slower: it is not kept.

## Behind a C ABI

A core in another language exports one function a call, over a handle:

```
core_new(cols, rows, history) -> handle       core_free(handle)
core_feed(handle, bytes, len)                 core_resize(handle, cols, rows)
core_rows(handle, cells, y, n)                core_wraps(handle, words, y, n)
core_damage(handle, words) -> scrolled        core_replies(handle, buf, cap) -> len
core_state(handle, state)                     core_title(handle, buf, cap) -> len
```

`core.State` is laid out as its C struct, and a wrapper in Go that implements
`core.Core` over those functions is held to the same suite.
