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
- `Extras(dst, y, n)`, `Planes(dst, y, n)`: what cells hold beside their twelve
  bytes, and the rows that may hold any; `Link(dst, n)`: link `n`'s URI.
- `Cluster(dst, n)`: the runes of cluster `n`, a number a cell's rune holds.
- `Damage(dst)`: the rows changed and the lines scrolled since the last call.
- `Replies(dst)`: the bytes that answer the program since the last call.
- `State()`, `Title(dst)`: the size, the cursor, the modes, the counts; the title.
- `Palette(dst)`, `Clipboard(dst, sel)`: the colors the program set, and what
  it last put on a selection.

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
  shows in, and no other attribute, nor any extra. A space a program wrote is a
  rune.
- A screen starts erased on the terminal's own background.
- A rune two columns wide by terminal's `RuneWidth` is a pair: the rune under
  `AttrWide`, then its spacer under `AttrSpacer` with no rune, in its style.
  What would break a pair (a rune over either half, an edit that moves or
  erases one half alone, a cut at the alternate screen's edge) erases what it
  leaves of it.
- A rune of no width (a mark, a joiner, a selector, a format character) joins
  the cell before the cursor, the last column's while it waits to wrap: that
  cell's rune becomes a cluster's number, `ClusterFirst` (U+10FFFF and one) or
  more, and `Cluster` gives its runes as UTF-8. With no cell before it, it is
  dropped.
  - The rune past ASCII after a joiner (U+200D) goes on in the joiner's cell,
    and so does a skin tone after any rune past ASCII; a tone after anything
    else is a rune of two columns.
  - The emoji selector (U+FE0F) and a tone make a cell of one column a pair,
    where the row has the column: not in the last one.
  - A core numbers its clusters in the order it makes them, the same runes
    once, and never again otherwise: `State.Clusters` counts them, so a caller
    that has read that many names has them all. It makes `ClusterMost` at most
    (64,512; the numbers terminal has past those are a client's own) of 32
    runes at most, and drops the rune that would make one more or one longer.
  - These are tmux 3.4's joins. It keeps 21 bytes to a cell, loses a cell the
    selector widens in the last column, and joins no pair of flags' letters.

## Extras

What a cell cannot hold in twelve bytes lies in a plane beside its row: a
`core.Extra`, eight bytes, zero for nothing. It is the link the cell is part of
and its underline's color (`UnderRGB`, `UnderIndex`, or `UnderText`, the text's
own), the color kept where the cell is underlined. `Planes` marks the rows that
may hold an extra: a row not marked holds none, and a row erased whole is not
marked.

- An OSC 8 opens a link for the cells written after it, an empty URI closes
  it; a URI past 2,048 bytes, or cut where the string passes 4,096, opens none.
  Links of the same nonempty id, at most 250 bytes, and URI are one link.
- A link's number is never reused: numbers only go up, from 1, so a cell that
  outlives its link reads as no link, never as another's. A core holds the
  newest of them (`vt` 1,024) and `Link` names none for one it no longer holds.
- The link open and the underline's color are the pen's: DECSC keeps them, SGR
  0 drops the color and not the link, DECSTR and RIS both.

## Rows

- Row 0 is the screen's top row. Row -1 is the newest line of history, down to
  `-State().History`. A row past either end reads as blank.
- `State().Lines` numbers them: row `y` is line `Lines + y`. A line keeps its
  number as it moves into history and as long as history holds it, ED 3 and a
  resize that keeps the width and brings no line back keeping every number: a
  view scrolled back holds its place as lines arrive.
- A row wraps when its text goes on in the row below with no line end between:
  a copy joins the two. Text that wraps between side margins wraps no row.
- A row erased whole ends the wrap of the row above, history's newest line above
  the main screen's first row: by ED, EL, ECH, a rectangle or DCH of its every
  cell. So does another row put there by lines inserted, deleted or scrolled. An
  erase of a part of it, or a selective one that leaves a protected cell, does
  not.
- History is erased by ED 3, the screen kept.
- The alternate screen left by mode 47 is shown again as it was, a resize
  cutting it meanwhile; it is erased as 1049 shows it, as 1047 leaves it and by
  RIS.

A shorter screen loses the rows below the cursor's first, then its top ones,
which the main screen sends to history. A taller main screen takes history's
newest lines back above its rows, one for each row it gains, and is blank below
for the rest. A line that left before the screen lost rows below the cursor's
comes back only past the height it had then, blank rows standing for those lost:
the height alone, undone, leaves the screen as it was. The alternate screen
takes nothing back.

A resize that changes the width reflows the main screen and history as one run
of lines: a line's rows that wrap are joined and cut anew, a wide rune that does
not fit at a row's end goes whole to the next, its padding left there; blank
rows under a line's last rune are lines of their own. A width changed and
changed back so leaves the rows it found, but those the screen or a full history
had no room for. The screen shows the last of the rows its new height alone
would not lose, the blank ones below the cursor lines of their own, or keeps the
cursor at its row where what follows it outgrows the screen; a cursor past its
row's text goes to its line's end. The rows lost before below the cursor's are
forgotten. The alternate screen is cut; the main one behind it is resized with
the cursor leaving puts back, as though it were shown.

No resize brings back a line that left before the main screen was last erased
whole, by ED or DECSED 2, by either's 0 from the first cell or by RIS: history's
last line ends there.

A resize that changes the width or brings a line back numbers every row anew, as
a line written on again is not the one a client read: it adds 2^32 to every
number, so each is past all before, and rows a client read before (`wire`'s
`Rows.Lines`) fall behind history's oldest. That aside, `Lines` goes on counting
the lines the screen's top moves by: up as they leave it, down as they come back,
none for a new width. Two readings of it so say how often the rows were numbered
anew between them and how far the top moved, whatever resizes and lines came
between.

The cursor's line stands where tmux leaves it, but where tmux

- brings older lines back in place of the rows a shorter screen lost below the
  cursor's: a window made shorter and taller again would show another screen;
- brings back a line from before the screen was erased whole where a reflow
  leaves a row free;
- miscounts the lines a taller screen takes back, once a reflow has cut them
  anew;
- counts the rows a taller screen gains as lines of the reflow, and scrolls text
  into history to keep them blank;
- cuts the rows a shorter screen loses below the cursor before it reflows: here
  they stay where the reflow leaves them room;
- leaves the cursor's line in history as what follows it outgrows the screen;
- keeps a row erased to its end wrapping, and joins the row below to it or adds a
  blank one;
- drops a row left blank under one that still wraps, and the cell a wide rune left
  free as it wrapped though another rune was written where that one went;
- resizes the main screen behind the alternate one once, as it is left.

## Damage

`Damage` returns a bit for each screen row and a count of lines scrolled:

- The count is the lines the main screen moved up into history by: every row
  moved, as a line feed on the last row moves them. A scroll between margins,
  the side ones among them, or on the alternate screen, is changed rows instead.
- The bits are the rows as they lie after that move. A row not marked holds
  what the row that many lines below it held at the last call, its extras too.
- A row a scroll brings in is marked. After a resize every row is, and the count
  is the lines it moved into history, whichever screen shows, or none where it
  numbered every row anew.
- Nothing is reported twice: a second call with no bytes between reports none.

## Replies, state and title

- An answer is no longer than sixteen times the bytes that asked for it, and at
  most 2 MiB of answers wait to be taken: past that a core answers nothing more
  until they are. DECRQSS's report of the pen runs to 79 bytes for 7.
- Device attributes are answered `CSI ? 64 ; 6 ; 21 ; 22 ; 28 c`: level 4 with
  selective erase, horizontal scrolling (the side margins, DECIC, DECDC, DECBI
  and DECFI), color and rectangular editing. 132 columns are not named, and of
  level 4 the core has no pages, macros or DECRQCRA. tmux reads the 64: it then
  scrolls a pane between side margins and fills one by DECFRA, where it would
  draw either again.
- Secondary device attributes are answered `CSI > 1 ; v ; 0 c`, `v` the version
  as `major × 10000 + minor × 100 + patch`; XTVERSION `DCS > | alterm X.Y.Z ST`,
  the name alone and 0 where the build names no version. DECSCL changes none of
  it, nor of the level.
- DECRQM reports a mode on (1), off (2), always on or off (3, 4) or one the core
  does not take (0). XTSAVE keeps private modes and XTRESTORE puts them back,
  off where none was kept.
- DECRQSS reports the pen (`m`), the margins (`r`, `s`), the cursor's shape
  (` q`), the size (`t`, `$|`, `*|`), protection (`"q`), DECSACE (`*x`), the
  level (`"p`) and no status line (`$}`, `$~`), any other setting as one it does
  not have; XTREPORTSGR the style a rectangle's cells share, either with a color
  past the first sixteen in its colon form, as xterm reports it. XTGETTCAP knows
  `Co`, 256, alone.
- DECDSR reports the cursor, and that there is no printer, locator, keyboard to
  choose or macro.
- OSC 4, 10 and 11 set colors of the palette and the terminal's own foreground
  and background, and are answered `rgb:RRRR/GGGG/BBBB` in the string's own
  end; OSC 104, 110 and 111 reset them, and so does RIS. A color the program set
  none of is answered as xterm's palette and terminal's own colors have it.
  `Palette` gives what the program set, `State().Colors` counts the sets and
  resets.
- OSC 5 and 12 to 19, bold text's colors and the cursor's among them, are set,
  answered and reset the same way, but `Palette` holds none of them: a client
  cannot draw them.
- OSC 52 puts the bytes its base64 carries, a string of 1 MiB at most, on the
  clipboard (`c`, or none named) or the primary selection (`p`, `s`); data that
  is no base64 empties them. Its question is never answered: the system's
  selections are the client's. `State().Copies` counts the sets, and
  `Clipboard` gives each selection's with the count it was put at.
- `State().Modes` holds the modes a view and an input encoder read; `Keys` the
  key protocol's flags of the screen shown, each screen keeping its own and the
  alternate's starting empty each time it shows; `Cursor` the shape DECSCUSR
  asked for.
- `ModeReverseScreen` (DECSCNM, mode 5) changes no cell and marks no row: whoever
  draws the screen swaps its colors ([client.md](client.md)). A color set, asked for
  or reset meanwhile is the one the screen has put back, where xterm takes it for the
  one shown. DECSTR leaves the mode on and RIS turns it off, as xterm's do.
- `Titles` and `Bells` count: a caller that sees one move reads the title, or
  rings.

## Side margins, rectangles and protection

- DECLRMM (mode 69) turns the side margins on and DECSLRM sets them, CSI s
  saving the cursor while it is off. Text, tabs, scrolls, inserts and deletes
  from between them stay between them; from outside, a scroll, an insert or a
  delete does nothing. A resize, DECSTR and RIS take them to the screen's edges.
- A rectangle is counted from the margins in origin mode and cut at them, else
  at the screen's edges. An edge that cuts a pair erases what is left of it, but
  DECCARA and DECRARA change a pair whole. Those two change the text from the
  rectangle's first cell to its last, passing over erased cells, unless DECSACE
  asks for the rectangle.
- DECSCA protects cells from DECSED, DECSEL and DECSERA, and SPA from ED, EL and
  ECH too; whichever came last says which for all of them. Protection moves with
  its cell, and is the core's alone: no call hands it out.

## Tiers

Each tier holds the ones below it. A core says which it passes.

- Tier 0, what lixenwraith/terminal sends and a plain shell's lines: text,
  UTF-8, CR, LF, BS, HT, wrapping and DECAWM; CUP, CUU, CUD, CUF, CUB, CHA,
  VPA; ED and EL with the background in force; SGR's attributes (strikethrough
  and an underline's shapes among them) and colors in every form, an
  underline's color read; DECSTBM with LF and RI; REP; the alternate screen
  (1049); the modes of `core.Mode`; DSR 5 and 6, DA1; the key protocol's push,
  pop, set and query; DECSCUSR; titles; strings and sequences it does not act
  on read to their end; history.
- Tier 1, what full-screen programs edit the screen with: ICH, DCH, ECH, IL, DL,
  SU, SD and the damage they make; DECSC and DECRC, CSI s and u; origin, insert
  and newline modes; CNL, CPL, HPA, HPR and VPR; tab stops, HTS, TBC, CHT and
  CBT; IND and NEL; the special graphics and British sets, SO and SI; the side
  margins, DECIC, DECDC, DECBI and DECFI; reverse wraparound (45, 1045); DECALN;
  the rectangles of DECFRA, DECERA, DECSERA, DECCRA, DECCARA and DECRARA;
  DECSCA, SPA and the selective erases; the alternate screens of 47 and 1047,
  1048; DECSTR and RIS; a resize that keeps the cursor's row; wide runes in two
  cells and a cluster in its first rune's.
- Tier 2, reports and strings: OSC 4, 5, 10 to 19 and their resets, OSC 52 set,
  OSC 8, DECRQM, DECRQSS, DECDSR, XTSAVE, XTREPORTSGR, XTGETTCAP, XTVERSION,
  DA2; a link and an underline's color in the plane; history erased by ED 3; the
  key protocol's flags by screen; a screen reflowed on a resize that changes its
  width, and one made taller that takes its lines back from history.

## The suite

Package `core/coretest` is the contract as tests:

- `coretest.Run(t, tier, new)`, from a core's own test, runs every case up to
  `tier`, each a program's bytes, then a size and bytes after it where it names
  one, and the screen, cursor and answers they leave; `Check` on each case's
  bytes cut at every byte; and frames drawn through `terminal.NewWithBackend`
  onto the core and read back.
- `coretest.Check(t, tier, new, in, cut)`, from a core's fuzz target, holds any
  bytes to: the same end, extras and selections among it, however they are cut;
  rows not marked unchanged; nothing reported twice; a cursor on the screen;
  bounded answers and history; no pair split and no erased cell holding an
  extra; any size taken after, every row marked. At tier 2 a resize, of a side
  or of both, and its undoing double no line of the main screen and history and
  lose none but a full history's oldest and those that follow the cursor's row
  off the screen; bring in no blank row that a line of history could fill, but
  on a screen the bytes may have erased whole; keep the cursor on what it stood
  on before its line's end; change no cell where the height alone changes, and
  put the cursor's row back where that is undone; leave, where the width is
  undone and no rune was lost, each row as it was, and the screen where as many
  blank rows stood at its foot; number every row anew where the width changes or
  a line comes back; and leave the main screen behind the alternate one as they
  do shown.
- The cases' own test replays each through tmux, its history held to the
  cases' eight lines, resized and resized back as a case is, and compares the
  screen and the cursor, so a case is not one reading of a standard. A case tmux
  differs on by design says why in `apart`.
- tmux run on the Go core, a pane scrolled and one filled and edited, leaves the
  cells it leaves where the answer is a VT220's: but that DECFRA writes spaces
  where the other erases, which draw alike.
- A new case goes in a file of `core/coretest`, at the lowest tier a terminal
  needs it for.

## The core in Go

`core/vt` passes tier 2, and 522 of esctest's 640 tests where the core before
side margins, rectangles and protection passed 260, both under one harness;
[todo.md](todo.md) says what the rest ask for. It is made so:

- `Feed` walks DEC's state machine as Paul Williams drew it, a table of the
  action and the next state for each state and byte; a DCS is kept while it is
  short enough to be DECRQSS, and the strings no core reads (a longer DCS, SOS,
  PM, APC) are one state. Printable ASCII, found eight bytes at a time, and
  runes past it are written a run at a time, a CSI's parameters read in one
  loop.
- Every row, both screens' and history's, is a row of one pool, a screen the
  list of its rows' numbers: a scroll moves numbers, a line sent to history
  keeps its row, and once history is full its oldest comes back erased as the
  new bottom row.
- The pool holds at most 2 × rows + history rows as wide as the widest screen
  yet, 12 bytes a cell, and grows by doubling as history fills: 10,000 lines at
  120 columns are 14.5 MB. A resize wider than any before copies every row.
- The plane costs nothing until a cell first takes an extra; then four bytes a
  row of the pool, and a row of eight bytes a cell for each row that holds
  one, never more rows than the pool's, given back as the row is erased whole
  or comes back as a new one. 10,000 lines at 240 columns are 29.4 MB with no
  link and 49.0 MB with one in every line; at 120, 15.1 and 25.0 MB.
- Protection is a bit of a cell's extra that `Extras` hands out cleared, so a
  protected cell takes a row of the plane and the cell stays twelve bytes.
- Side margins cost a line one test of DECLRMM's bit: a scroll between them
  copies cells, where one of the screen's width moves row numbers.
- A reflow is two walks of the pool's rows, history's then the screen's: one
  counts the rows each line takes and finds the cursor's, the other cuts the
  lines kept into rows the pool gives, each old row given back once read. A
  row's bit says its last cell is the padding of a wide rune that went on, while
  one starts the next row, where an erased cell there would read the same. At
  240 by 66 with 10,000 lines of history a reflow takes 5.5 ms
  (`BenchmarkReflow`, the median of six, pinned) and allocates the two lists of
  row numbers, 84.5 KB. A taller screen takes history's rows back by number
  alone.
- Once history is full, the alternate screen has shown and every slot of the
  links has held one, `Feed`, `Rows`, `Wraps`, `Extras`, `Planes` and `Damage`
  allocate nothing (`TestAWarmCoreAllocatesNothing`).

`BenchmarkFeed` feeds each workload 64 KiB at a time to a screen of 120 by 40
with 10,000 lines of history, taking the damage after each: lines of words,
plain, styled as ls and compilers color them, and past ASCII; and what terminal
v0.27.0 writes for a full-screen effect and for a pager scrolling three rows a
frame. One cloud VM of four cores, the test binary of the core before side
margins, a copy of it as a control and this core's, in turn twelve rounds,
pinned to one core: benchstat's medians, MiB a second, and the millions of
instructions a pass takes under callgrind.

```
                 MiB a second                      instructions
                 before   control   this core      before   this core
plain             271.4     273.7       258.4       131.0       131.0
styled            102.6     100.8        99.2       259.6       260.0
utf8               55.8      54.0        52.7       570.4       574.7
frames, plasma    253.3     250.0       257.3       193.8       193.9
frames, scroll    240.2     249.4       226.8        45.9        45.9
```

Time cannot tell the builds apart: every row reads p ≥ 0.07, a row's rounds
spread 5 to 45 % about its median, and in another fourteen rounds the control
read 29 % from the binary it copies. Instructions can: none moves by more than
the 0.8 % of utf8, whose short runs each test DECLRMM's bit. With both margins
compared where that bit alone is read now, plain took 2.3 % more.

Clusters against the build before them, on the same terminal: instructions a
pass of each of `BenchmarkFeed`'s workloads under callgrind, five passes less
one, and a copy of the build before as the control:

```
                      before      control        after
plain            131,243,175  130,766,023  130,809,983
styled           259,900,371  259,897,445  259,878,632
utf8             574,718,443  574,715,605  575,298,704
frames-plasma    193,735,508  193,710,966  193,887,348
frames-scroll     45,976,857   45,934,259   45,851,084
```

- A run of runes past ASCII tests once whether its core has made a cluster: 0.1
  % of utf8 and of plasma's frames, and nothing a rune. A rune of no column is
  joined apart from that path, and a core that has named its clusters allocates
  for none again.

## Behind a C ABI

A core in another language exports one function a call, over a handle:

```
core_new(cols, rows, history) -> handle       core_free(handle)
core_feed(handle, bytes, len)                 core_resize(handle, cols, rows)
core_rows(handle, cells, y, n)                core_wraps(handle, words, y, n)
core_extras(handle, extras, y, n)             core_planes(handle, words, y, n)
core_link(handle, n, buf, cap) -> len         core_cluster(handle, n, buf, cap) -> len
core_damage(handle, words) -> scrolled
core_replies(handle, buf, cap) -> len         core_state(handle, state)
core_title(handle, buf, cap) -> len           core_palette(handle, words)
core_clipboard(handle, sel, buf, cap, &set) -> len
```

`core.State` and `core.Extra` are laid out as their C structs, and a wrapper in
Go that implements `core.Core` over those functions is held to the same suite.
