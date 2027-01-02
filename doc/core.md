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
- `Mark(kind, y, x, back)`: the shell's mark nearest to a cell, ahead of it or behind it, with the
  command it is of; `Dir(dst)`: the directory the program told; `Line(dst, n)`: command `n`'s line
  ([A shell's marks](#a-shells-marks)).
- `Where(lines, y, x, rows)`: where a new width has taken a cell of the rows as they were numbered
  ([Where a row went](#where-a-row-went)).
- `Edit(dst, n)`: a line that a shell's editor said it holds ([The line of a shell's editor](#the-line-of-a-shells-editor)).
- `Damage(dst)`: the rows changed and the lines scrolled since the last call.
- `Replies(dst)`: the bytes that answer the program since the last call.
- `State()`, `Title(dst)`: the size, the cursor, the modes, the counts; the title.
- `Palette(dst)`, `Clipboard(dst, sel)`: the colors the program set, and what
  it last put on a selection.
- `Own(p, may)`: the terminal the core is shown in, for what a program asks of that: its colors, and
  whether the program may set a selection and ask for one. `Replies` may have the report of a change.
- `Answer(n, p)`: what the program's question `n` for a selection asked for.
- `Save(dst, n)`, `Load(p)`: all that a core is, a part after another, and a core just
  made given it ([A saved core](#a-saved-core)).

Nothing crosses but numbers, cells and bytes. A core keeps no slice it is handed
and hands out none it keeps: every `dst` is the caller's storage. Making a core
is each core's own call (`vt.New(cols, rows, history)`). A core is used from one
goroutine at a time. [`core/altcore.h`](../core/altcore.h) has the same calls in C.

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
    or the next that finds the cursor behind that cell yet, one between them
    dropped or written over the last column; and so does a skin tone after any
    rune past ASCII. A tone after anything else is a rune of two columns.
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
- What a program conceals (SGR 8) is there in its cell, for a copy and a search, and a bit of its extra's `Kind`,
  `Concealed`, says that it is not to be drawn, nor any underline: the extra has no color then. The bit is the core's and
  its callers': whoever hands an extra on to a terminal takes it out, as `terminal.Extra` has none. It is the pen's as the
  underline's color is, but that SGR 28 and DECSTR end it too.

## Rows

- Row 0 is the screen's top row. Row -1 is the newest line of history, down to
  `-State().History`. A row past either end reads as blank.
- The rows from `Behind` (65,536) on are the main screen's while the alternate one shows, for `Rows`,
  `Wraps`, `Extras` and `Planes`: what a program left there is read, and nothing of it changed.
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

### Where a row went

`Where` finds a cell by the numbers of before: row `y` as rows are counted from the screen's top while
`State().Lines` was `lines`, and its cell `x`. It answers with that cell's row and column as they are now, on
the main screen and in history whichever screen shows, or that it knows of none.

- A row of a width that was begins at some cell of the line it is of now. No table says which: the lines there
  are, cut again at that width, begin where the rows there were did, so from one row that is known the others are
  counted. A width takes some hundred bytes for that, and the last 64 that the main screen had are remembered.
- It is exact for each row that was history's then and has been since. Of one that was the screen's it tells where
  that would be had nothing been written there since, which is so right behind a resize.
- It knows nothing of a line whose beginning history let go of since, which is the oldest line there is at the most;
  of the lines that were the screen's, once all that stood above them is gone; from before ED 3 or a screen of one
  column, which loses pairs; nor past 1,024 blank rows that all wrap, which a program's edits alone leave.
- It is asked again while it answers `WhereMore`: a call looks at as many as `rows` rows, one whose cells it goes
  through counted as four. What a call found is kept till the next new width, so that another cell of that width is
  told at once or from there on, whoever asks. Nothing of this costs a line that is fed anything.

## A shell's marks

A shell says by OSC 133 where its prompt begins (`A`), where the command line does (`B`), where a
command begins and what it prints (`C`) and where it ended, with its status (`D;status`). Behind the `C`
it may say the command's line. By OSC 7 it says its directory. The lines that have one say them are in [shell.md](shell.md).

- A mark stands before a cell, the one that the text behind it goes to, or past its row's last. It is
  on the row and the cell its text is on wherever that goes: into history, through a resize, by lines
  and cells put in or taken out, by a scroll between margins. One past the end of its row's text goes
  to that end where a new width cuts its line anew, as the cursor does.
- Text that would go on where a mark stands and wraps takes the mark to the next row, but where the
  cell there holds other text: past the right margin, or a last column too narrow for a wide rune.
- Text over a mark's cell leaves the mark, and what is put in there comes behind it. An erase, or a
  deletion, that begins at a mark leaves it, and one that passes over it takes it: zsh erases from `B`
  on at every prompt, fish from the first cell on behind a `C` and a `D`, and bash puts a letter in
  at `B`. The rows of the screen that an ED erases beside the cursor's lose their marks, and one
  erased whole all of its own. Where a selective erase, or SPA, leaves a cell its mark stays too.
- A row holds one mark of a kind at a cell, the last told there, and 255 in all; one more is dropped.
- The alternate screen has marks of its own. A mark laid or gone marks no row changed.
- `Mark` finds one among the rows `Rows` gives, history's and the screen's shown, strictly ahead of
  the cell or behind it. X is the width where it stands past a row's last cell. Its status is a `D`'s,
  0 to 255, and -1 for any other, and where the `D` gave none or no such number.
- `Mark` tells which command a `C` began and a `D` ended, by `State().Commands` as that one began: the
  number stays with the mark, so what a caller keeps of a command by it is found from wherever that
  has gone. It is 0 for an `A` or a `B`, for a `D` that ended none, and for a mark of a core saved
  before there were any. Asked for `MarkFailed` it finds the `D`s alone that ended a command with a
  status but 0, those of such a core by their status.
- `State().Commands` counts the `C`s and `Mark` is the last mark's kind: `A` or `B`, the shell is at a
  prompt; `C`, a command runs. `Status` is the last command's, -1 while it runs and where none was
  told. A `D` ends the command that a `C` right ahead of it began. Any other, as bash and zsh print
  on an empty line and on a Ctrl+C at the prompt, leaves its mark and changes no status. Where it is
  the `D` right ahead of it said again, of the same status at the same cell, as zsh says every end with
  doc/shell.md's lines, the mark is still that of the command which ended.
- What follows a letter behind a semicolon is read past, but for `D`'s status, a `C`'s line and `A;k=s` or
  `A;k=c`, the prompt of a line that goes on, which is no mark. Other letters but `E` are none.
- A `C`'s line is the last behind it, `cmdline_url=` by `%XX`, as fish says it from 4 on, or `cmdline=` as
  `printf %q` of bash or zsh quotes one, as doc/shell.md's lines and kitty's do: a backslash ahead of a character,
  `'...'` and `$'...'`. One of no bytes, of more than `LineMost` (64 KiB), or whose quote is not closed is none.
- `Line` gives it by the command's number, the bytes as the shell had them, whatever they are. It goes with the
  marks: a line is held as long as a mark is of its command or of one before it, and the last command's always.
  Where a program moved the cursor up among prompts, so that a later command's mark is the oldest, those
  before that one have none. 1 MiB is held in all, each line counted with 32 bytes of its own, the oldest let go
  of first.
- `E` is no mark: `OSC 133 ; E ; n ; x ; text`, the line that the shell's editor [holds](#the-line-of-a-shells-editor).
- `Dir` is OSC 7's URI as it came, one past 4,096 bytes dropped, and `State().Dirs` counts them.
- RIS and DECSTR change nothing of what a shell said; RIS erases the screen, and its marks so.

### The line of a shell's editor

`OSC 133 ; E ; n ; x ; text`, ended by BEL or ST, says what the line is that a shell's editor holds.

- `n` is one digit, the question that the line answers, whoever put that. With none a line begins: `x` is 0 then and
  `text` empty.
- `x` is the cursor in runes from 0, 65,536 at most. A core does not hold it to the text.
- `text` is all the rest, a semicolon too: any byte may be `%XX`, and a `%`, a control character below U+0020 and
  DEL always are. As it is meant it is UTF-8 with no NUL, 64 KiB at most.
- One of any other form is dropped whole and not counted: no text is cut, and none is told by halves.
- `State().Edits` counts them, and `Edit` gives one of the last eight by that count: its question, -1 for none, its
  cursor, its text, and `State().Commands` as it was said, so that a caller knows whether a command began since.
- It lays no mark and changes no row. A saved core has none: one made of it counts from 0.
- Any program may print it. A core judges neither who did nor what the text is.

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
  and DECFI), color and rectangular editing; and `; 52` with them where the program may
  set a selection (`Own`'s `MayCopy`), as Neovim and tmux 3.8 ask whether it can. 132 columns are not named, and of
  level 4 the core has no pages, macros or DECRQCRA. tmux reads the 64: it then
  scrolls a pane between side margins and fills one by DECFRA, where it would
  draw either again.
- Secondary device attributes are answered `CSI > 1 ; v ; 0 c`, `v` the version
  as `major × 10000 + minor × 100 + patch`; XTVERSION `DCS > | alterm X.Y.Z ST`,
  the name alone and 0 where the build names no version. DECSCL changes none of
  it, nor of the level.
- X10's mouse mode (9) and DECBKM (67) are none of the core's, and never owed: alterm names itself
  `xterm-256color`, whose entry has a pointer asked for by 1000 and 1006 and says that backspace is `^?`. Of fifteen
  programs run here, editors, pagers and shells among them, none sets either.
- DECRQM reports a mode on (1), off (2), always on or off (3, 4) or one the core
  does not take (0). XTSAVE keeps private modes and XTRESTORE puts them back,
  off where none was kept.
- DECRQSS reports the pen (`m`), the margins (`r`, `s`), the cursor's shape
  (` q`), the size (`t`, `$|`, `*|`), protection (`"q`), DECSACE (`*x`), the
  level (`"p`) and no status line (`$}`, `$~`), any other setting as one it does
  not have; XTREPORTSGR the style a rectangle's cells share, either with a color
  past the first sixteen in its colon form, as xterm reports it.
- XTGETTCAP is answered for each name by itself, as kitty does, a value as a terminfo source spells
  it, and one the core does not have by `DCS 0 + r` and the name. A name that is no hex is not said
  again. It has what the programs met here ask:
  - `Ms`, how a selection is set, where the program may set one: Neovim 0.12, which with no other
    clipboard then copies by OSC 52;
  - `Tc`, `RGB` (8 bits each), `setrgbf` and `setrgbb`: Neovim with no `COLORTERM`, as over SSH;
  - `indn`, that `CSI n S` scrolls lines into history, and `query-os-name`, what uname(1) calls the
    system the core runs on: fish from 4.1 on;
  - `Co`, 256: Vim, whose keys, asked for next, it has not.
  Bash's readline, tmux 3.8a, htop and less ask for none.
- DECDSR reports the cursor, and that there is no printer, locator, keyboard to
  choose or macro.
- OSC 4, 10 and 11 set colors of the palette and the terminal's own foreground
  and background, and are answered `rgb:RRRR/GGGG/BBBB` in the string's own
  end; OSC 104, 110 and 111 reset them, and so does RIS. A color the program set
  none of is answered by what `Own` told, or else as xterm's palette and terminal's own colors
  have it. `Own` numbers them all: the palette, OSC 10's to 19's from 256 on, OSC 5's from 266; of
  those past 257 one not told is the foreground or the background, as the terminal draws it.
  Told, they are no color the program set, and no part of a saved core. Set to the same colors, xterm 390
  answers for each of them, and for `Co` and `RGB`, byte for byte as the core does.
  `Palette` gives what the program set, `State().Colors` counts the sets and
  resets.
- OSC 5 and 12 to 19, bold text's colors and the cursor's among them, are set,
  answered and reset the same way, but `Palette` holds none of them and `Colors` counts none. The cursor's,
  OSC 12's, is `State().CursorColor`, 0 where the program set none or gave it back.
- `CSI ? 996 n` asks whether the terminal is dark or light, and is answered `CSI ? 997 ; 1 n` or `; 2 n`: by the
  luminance of the background that `Own` told, as Neovim reads one, whatever the program set by OSC 11. With mode
  2031 on the same is said unasked as `Own` tells another of the colors that `Palette` has, though it be as dark as
  the one before, since a program asks for the colors again behind it; the first `Own` of a core tells of no
  change. RIS turns the mode off, and DECSTR leaves it.
- OSC 52 puts the bytes its base64 carries, a string of 1 MiB at most, on the
  clipboard (`c`, or none named) or the primary selection (`p`, `s`); data that
  is no base64 empties them. `State().Copies` counts the sets, and
  `Clipboard` gives each selection's with the count it was put at.
- OSC 52's question is for the system's selections, which are not the core's:
  - Where the program may not ask (`Own`'s `MayPaste`), and unless told so it may not, it is answered
    at once and in its turn, by a selection with nothing in it: `OSC 52 ; c ;` and the string's own
    end. That is how kitty tells a program that its user refused it. With no answer Neovim waits ten
    seconds.
  - Else `State().Asks` counts it, `Asked` says for each of the last eight which selection it is for,
    and `Answer` gives it what is there, 1 MiB at most, under the letter and with the end it was
    asked by. A question is answered once, and not at all past the eight after it.
- `State().Modes` holds the modes a view and an input encoder read; `Keys` the
  key protocol's flags of the screen shown, each screen keeping its own and the
  alternate's starting empty each time it shows; `Cursor` the shape DECSCUSR
  asked for, each screen keeping its own too, the alternate's starting as the main
  one's: Neovim asks for a block as it ends, and not for what was there before it.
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

## A saved core

A server that another version replaces hands its cores on saved ([server.md](server.md)).
What `Save` gives is all of a core: one that `Load` is given it goes on as the core saved
would have, whatever bytes, sizes and questions come. The form is the contract's, no
core's own, so a core takes what one of another version, or in another language, saved.

- A saved core is its parts, `Save(dst, n)` from 0 on until nothing is appended. No part is
  longer than `PartMost`, 4 MiB, so a buffer of as much holds any. Saving changes nothing:
  the core goes on, and is saved the same again.
- `Load` is given to a core just made: the parts in order, and then an empty one, which says
  that the last came. By that one a saved core that ends early is refused, at a part's end
  too, since its head counts what follows it.
- The size and the bound of history are the saved core's, whatever the core was made with
  and whatever the settings name since: those are a new session's.
- The parts from -1 down, `Save(dst, -1)` and on, are what a shell said: its marks, its commands' count
  and last status, its directory. They go behind the last of the others, all of them or none: a
  core made without them is the one saved as it would be had the shell said nothing. So one of a
  version before them, which refuses a part too many, takes the core of this one less its marks.
- The parts from `PartLate` down are, behind those, which commands the marks are of, and the questions
  for a selection not answered yet: all of them or none, for a core that has the marks alone.
- The parts from `PartLines` down are, behind those, the lines of its commands, mode 2031 and the widths that the
  main screen had: all of them or none again.
- A core that refused a part, or the end, is good for being let go of (`core_free`) and no
  other call: what it was is gone.
- Refused is what would have a core step out of its rows, half a pair, an extra in an erased
  cell, a cluster not among those saved, a link's number not given yet, and any bit, field
  or form the core does not know, which it would lose.

A server reads what another version of it wrote, so the form holds between versions:

- A field added goes at the head's end. A core takes a head that ends before one it knows,
  with that field as a new core has it, and refuses a head that goes on past those.
- Any other change makes another form and moves `Form`. `FormLeast` is the oldest taken.
- The number a shorter screen lost rows at is taken as `Lines` where it is past that, as the
  Go core of before v0.29.0 saved it once a taller screen had brought back lines from before.
- `core/coretest/testdata` keeps a core saved in each form, one with what a shell said, one with which
  commands its marks are of and one with their lines, which the suite has every core take, or refuse where it is older than `FormLeast`: letting go of one is
  a decision.

Every number is little-endian, its bytes ahead of it here. A string is 4 for its length and
its bytes; bits are named from the lowest.

```
part 0, the head
 4  "altc"                         2  the form, 1
 4  the columns, the rows, the bound of history, the lines of history to come
 8  Lines; the top row's number as the main screen was last erased whole, and as a shorter
    one last lost rows below the cursor's; the furthest end, one past its last row, it then had
 4  Titles, Bells, Colors, Copies, the last link's number, the links to come, the clusters to
    come, the lines scrolled and not told yet, Modes
 4  bits: insert mode, no wraparound, newline mode, reverse wraparound (45), that from any row
    (1045), DECLRMM, SPA's protection, the alternate screen holds rows
 1  DECSACE's extent, the cursor's shape on the main screen
 4  the rune REP repeats; the first and the last scrolling row; the left margin and the
    column past the right one
    three cursors, the one in force and those saved on the main and the alternate screen:
 4    the column, the row
 1    bits: a wrap pending, origin mode, what is written is protected
 1    1 where G1 is in force; what G0 holds, and G1: 0 ASCII, 1 special graphics, 2 British
12    the pen, a cell with no rune
 8    the link open and the underline's color, an extra
 1  how many key flags the main screen's stack has, and each; then the alternate one's
 1  how many private modes XTSAVE kept as on, and 2 for each
    the tab stops, a bit a column in as few bytes as hold them
 2  how many colors are set, and for each 2 its number and 4 the color as Palette has it: a
    palette's index, 256 and 257 OSC 10's and 11's, 258 to 265 OSC 12's to 19's, 266 on OSC 5's
    strings: the title, the answers not taken, the bytes of a sequence or a rune half read

the lists behind it, each part whole entries of one of them, what a shell said and its marks the
parts below 0, the two behind them those from PartLate down, and the rest those from PartLines down
    the selections, the clipboard's and the primary one's: 4 the count it was put at, a string
    the links held, the oldest first: 4 the number, the id and the URI, strings
    the clusters by number: 1 the length of the runes, and they as UTF-8
    the rows: the main screen's, the alternate one's where it holds any, history's from the oldest
    what a shell said, one entry: 4 Commands, 4 Dirs, 2 one more than Status, 1 Mark, a string the
      directory, 4 how many marks the main screen and history hold, 4 how many the alternate screen
    those marks, in the order of their rows, their columns and their kinds: 4 the row, its screen's
      first 0 and history's below, 2 the column, 2 the kind and from bit 3 up one more than the status
    the questions for a selection, one entry: 4 Asks, 1 for each of the last eight, the last first:
      0 where it is answered, or from bit 1 up 1 for c, 2 for p or 3 for s, and bit 0 set for a BEL
    for each of those marks in their order, 4 the command it is of, all ones where none knows it
    what came later, one entry: 1 bits: mode 2031; 4 how many lines of commands; 1 how many widths; 4 the high
      half of Lines as the width there is began; 8 the rows that history let go of at its far end
    those lines, in the order of their commands: 4 the command's number, a string
    those widths, the last one last: 4 and 4 the high half of Lines as it began and as it ended, 2 the columns, 8
      the rows let go of by then, 4 a row that began a line, the low half of its number then, 4 that of the row
      it begins at now, 1 bits: nothing is known above it

a row
 1  bits: it wraps, its last cell is the padding of a wide rune that went on, it changed since
    the last Damage, it may hold extras
 2  its cells up to the last that is not erased in the terminal's own colors, and those in runs:
 2    how many     1  the bytes a rune takes, 1 or 4
 8    the last eight of each cell, less AttrWide and AttrSpacer
      their runes; ffffffff is the second column of the wide rune before it
    where it may hold extras, those of all its columns in runs: 2 how many, 8 the extra, the
    top bit of its Kind set where the cell is protected
```

- A concealed cell's extra has the `Kind` `UnderText` and the color 0, 0, 1, where every other of that kind has none; and
  a pen that conceals has a rune, 1. A core of before there was any, v0.44.0's among them, takes both, draws the text, and
  hands them on.
- The bytes half read are fed to the core last. They are those that came, or any others that
  leave a core in the same place, less the controls it acted on between them. Ahead of them
  is a DECSCUSR where the alternate screen shows with another shape than the main one's: a core
  that has one shape for both, of before v0.61.0, has the one in force by it.
- A run has one cell at least. A run of runes in four bytes may hold ones that fit a byte:
  `vt` ends it where sixteen of those come one after another.
- `vt` puts at most 1,024 links, 8,192 clusters and rows of 16,384 cells in a part; a core
  takes any number of entries.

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
  OSC 7, 8 and 133, DECRQM, DECRQSS, DECDSR, mode 2031, XTSAVE, XTREPORTSGR, XTGETTCAP, XTVERSION,
  DA2; the main screen's rows behind the alternate one; a link and an underline's color in the plane; history erased by ED 3; the
  key protocol's flags by screen; a screen reflowed on a resize that changes its
  width, one made taller that takes its lines back from history, and where either has taken a row.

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
  bounded answers and history; every pair whole, its spacer in its style and with its extra; no
  erased cell holding an extra; the same again, through every size and on both screens, by a core
  made at the cut of the one saved there, and made anew at each size; any size taken after, every
  row marked. At tier 2 a resize, of a side or of both, and its undoing double no line of the
  main screen and history and lose none but a full history's oldest and those that follow
  the cursor's row off the screen; bring in no blank row that a line of history could fill, but
  on a screen the bytes may have erased whole; keep the cursor on what it stood
  on before its line's end; change no cell where the height alone changes, and
  put the cursor's row back where that is undone; leave, where the width is
  undone and no rune was lost, each row as it was, and the screen where as many
  blank rows stood at its foot; number every row anew where the width changes or
  a line comes back; and leave the main screen behind the alternate one as they
  do shown.
- `coretest.CheckLoad(t, new, in, at, put)`, from another fuzz target, holds any bytes taken
  for a saved core to be refused or to make one that is sound and goes on so, as `Run` does
  with every byte of one in turn another.
- Programs of marks, each with a rune behind it whose link names it, hold every mark to the cell its
  rune is at, after each of 1,500 programs' edits, scrolls, resizes and saves.
- Programs whose every rune has a link of its own hold `Where` to the cell that has the link now, after each of
  their edits, scrolls, resizes and saves, of cells as they were numbered at any time before, with looks left half
  done while the program writes on (`ALTERM_TEST_SEEDS` names how many programs).
- `coretest.FuzzCheck` and `coretest.FuzzLoad` are those two fuzz targets whole, their seeds
  with them.
- `coretest.Swap(t, a, b)` holds two cores to the one saved form: each goes on as what the
  other saved.
- `ALTERM_TEST_CORE=<library> go test -count=1 ./core/clib` is all of it on a core in
  another language ([A core in another language](#a-core-in-another-language)), with `-fuzz`
  either target. `ALTERM_TEST_TIER` names a tier below the highest; a core is saved and made
  anew at every one, as `Check` does it at each cut.
- The cases' own test replays each through tmux, its history held to the
  cases' eight lines, resized and resized back as a case is, and compares the
  screen and the cursor, so a case is not one reading of a standard. A case tmux
  differs on by design says why in `apart`.
- tmux run on the Go core, a pane scrolled and one filled and edited, leaves the
  cells it leaves where the answer is a VT220's: but that DECFRA writes spaces
  where the other erases, which draw alike.
- A new case goes in a file of `core/coretest`, at the lowest tier a terminal
  needs it for.

What `vt` packs is held to a core of its tests that keeps every row as cells, a screen's
and history's, and resizes them cell by cell by this file's rules (`cellCore`):
`TestPackedRowsReadAsRowsOfCells` feeds both six thousand random programs, of lines and of
all that edits a screen, with resizes, rows read and cores saved and made anew between, and
history's blocks at their size and at 200 bytes, and compares every row, its wraps, extras,
links and marks, the state, the damage and the answers.

## The core in Go

`core/vt` passes tier 2, and 523 of esctest's 640 tests where the core before
side margins, rectangles and protection passed 260, both under one harness;
[todo.md](todo.md) says what the rest ask for. It is made so:

- `Feed` walks DEC's state machine as Paul Williams drew it, a table of the
  action and the next state for each state and byte; a DCS is kept while it is
  short enough to be DECRQSS, and the strings no core reads (a longer DCS, SOS,
  PM, APC) are one state. Printable ASCII, found eight bytes at a time, and
  runes past it are written a run at a time, a CSI's parameters read in one
  loop.
- Every row of either screen is a row of one pool, a screen the list of its rows'
  numbers: a scroll moves numbers. The pool holds those rows alone, and one that a
  reflow writes, as wide as the widest screen yet, 12 bytes a cell.
- A row begins as text: the packed row that history would keep of it, laid where
  its cells would be. It stays so while each write goes on where the last ended, a
  mark that joins the last cell too, and while an erase is of what is past it. The
  first write elsewhere makes it cells, and so does a second read: most rows of a
  program's output are read once, by the update that has them, or never. A line of
  text is so written once, as bytes, and copied as it scrolls off; a row of cells
  is packed then, up to the last that holds anything. Links and the colors of
  underlines lie in the plane meanwhile, for either.
- A line that scrolls off leaves the pool: history keeps it packed, as [a saved
  core](#a-saved-core) has a row, so it takes what it holds. The lines lie one
  behind another in blocks of 64 KiB, the first of a history of 4, and from a
  block's end back lie two bytes a line that say where it starts. No block grows
  or moves, so a history leaves no copy of itself as it fills; once it is full,
  the block its oldest lines have left is the next its newest go to.
- ED 3 lets go of every block but two, for the system to have again, and so does
  a reflow of those it has over.
- The plane costs nothing until a cell of a screen first takes an extra; then a
  row of eight bytes a cell for each row that holds one, given back as the row is
  erased whole, scrolls off or comes back as a new one. A line of history has its
  extras packed behind its cells.
- Protection is a bit of a cell's extra that `Extras` hands out cleared, so a
  protected cell takes a row of the plane and the cell stays twelve bytes.
- A concealed cell takes one too, by a color that its underline has no use for (`veil`): `Feed` and `Damage` take no
  instruction more for that on any workload of `BenchmarkFeed`, within the 0.03 % that a copy of the build before is off.
- A shell's marks lie beside the rows, twelve bytes each, in one list for the main screen with history
  and one for the alternate: the low half of the line's number, the command's number, the column, the
  kind and the status.
  A line keeps its number as it scrolls off, so none is touched by that, and a packed row has nothing
  of them. An edit of rows with marks goes through theirs, and any other costs the one test whether
  there ever was a mark; a line fed takes none. History's oldest are let go of as the list fills. A
  mark is found by halving, and then one after another to the first of its kind.
- Side margins cost a line one test of DECLRMM's bit: a scroll between them
  copies cells, where one of the screen's width moves row numbers.
- A reflow packs the main screen's rows behind history's and walks them all twice:
  one walk counts the rows each line takes and finds the cursor's, the other cuts
  the lines kept into new ones, each block given over to the new history once it is
  read, so a history is held once. A line of one row that fits the new width is
  its bytes copied; any other is unpacked, cut as cells and packed. A mark says a
  row's last cell is the padding of a wide rune that went on, while one starts the
  next row, where an erased cell there would read the same. A taller screen unpacks
  the lines it takes back.
- A line of history is saved as it lies, and taken so once it is found sound.
- Once history is full, the alternate screen has shown and every slot of the
  links has held one, `Feed`, `Rows`, `Wraps`, `Extras`, `Planes` and `Damage`
  allocate nothing (`TestAWarmCoreAllocatesNothing`).

### What a line of history takes

Its packed row and the two bytes that say where it starts, however wide the screen
(`TestALineOfHistoryTakesWhatItHolds`), where rows of cells took 12 bytes a column:

```
                                                        bytes
a blank line                                                5
n cells of one style, each rune of a byte              16 + n
each further run, of another style                         11
a run with a rune past a byte in it          4 a cell, not 1
a wide rune, both its columns                               8
where any cell has a link or an underline's color:
  each run of cells alike in that, of none too             10
```

- A shell's mark takes twelve bytes beside the rows, so a prompt and its command 48: 240 KB for
  100,000 lines with one every twenty. A command's line that its shell says takes 24 and its own bytes. What the server keeps of a command is in
  [server.md](server.md#a-commands-time).
- A cell left blank between runes takes a byte as a space does. Those behind the last rune take
  none, but where they were erased in a color.
- A cell with a mark holds a cluster's number, past a byte, and the cells behind it in its run
  take four bytes with it till sixteen follow that fit one: those begin a run of their own.
- A line whose every cell has a style of its own takes 12 bytes a cell, as it did, and 15 where
  the runes are past a byte: a picture drawn in half blocks. No other kind takes more than its
  cells did, and the blocks waste less than one line in each.

### What a session holds

The server's resident size, MiB, with one session of 50 rows that `cat`s 300,000 lines and keeps
200,000, or 1,100,000 and keeps 1,000,000: of six characters, of 150, and `ls --color`'s in
columns. The build before (v0.28.0), this one and tmux 3.8a's server, as the program falls quiet;
a minute on each is as it was, within 2:

```
                          161 columns                240 columns
                      before    this    tmux      before    this    tmux
200,000 lines
  of six characters      757      13      51       1,124      13      72
  of 150                 757      41     167       1,124      41     243
  of ls --color          757      49     162       1,124      70     235
1,000,000 lines
  of six characters    4,877      30     240       7,265      30     347
  of 150               4,877     169     820       7,265     169   1,201
  of ls --color        4,877     210     798       7,265     313   1,161
```

- The server has 7 MiB before its first session. A history makes no garbage as it fills, so what
  else there is stays at a few MiB.
- tmux 3.4 took 393 MiB for the million short lines at 161 columns, and 4,177 and 3,611 for the
  others.
- With 100,000 lines kept, the default, at 161 columns, one session of each kind has the server at
  11, 25 and 29 MiB, where the 10,000 that were the default had the build before at 52. Ten filled
  by `ls` have it at 213 and at 281. A session that wrote nothing takes 0.3 for any `history`.
- Of 100,000 lines at 240 columns a new width takes 4 to 18 ms where most lines are one row, and
  25 to 63 where they are two.

### What reads it back

A million lines at 240 columns, of words, of words some of them styled, and of 150 letters, on
one core: the build before (v0.28.0) and this one, medians of three rounds in turn.

```
                                     words          styled      150 letters
                               before   this   before   this   before   this
a row fetched, ns                 258     76      256    167      258     86
a new width, ms   240 to 120    1,186     44    1,192     67    1,102    385
                  120 to 240      874     45      900     68      499    264
ED 3, ms                          3.0   0.01      3.3   0.01      2.4   0.01
```

And 10,000 lines at 240 columns, `BenchmarkReflow` and `BenchmarkSave`, a copy of the build before
as the control; medians of eight rounds in turn, and callgrind's count:

```
                                   ms                 millions of instructions
                          before   copy   this           before   copy   this
a new width                 4.29   4.30   0.44             61.3   61.3    7.5
saved       plain           2.70   2.66   0.15             46.1   44.9    2.3
            styled          3.51   3.44   0.16             52.0   52.0    2.4
            utf8            3.22   3.15   0.19             49.9   50.5    2.5
made anew   plain           8.49   8.16   0.35             35.8   35.8    5.0
            styled          9.40  10.14   0.70             41.4   41.7    8.6
            utf8            8.84   9.26   1.27             44.3   44.2   15.0
```

- A row is found by its block, most often the one looked in last, and unpacked: what a view
  scrolled back fetches, and a selection's text. A search reads every row so
  ([server.md](server.md#measured)).
- The lines a new width leaves whole are copied, and the others cut as cells: hence the 150
  letters, in two rows at 120 columns.
- A row that a shorter screen sends to history is packed, 0.2 to 0.4 us, where its number was
  moved. A taller screen takes one back in the microsecond it took.

### What `Feed` takes

`BenchmarkFeed` feeds each workload 64 KiB at a time to a screen of 120 by 40 with 10,000 lines
of history, taking the damage after each: lines of words, plain, styled as ls and compilers
color them, and past ASCII; and what terminal v0.27.0 writes for a full-screen effect and for a
pager scrolling three rows a frame. The build before, a copy of it as a control and this one:
millions of instructions a pass under callgrind, five passes less one, and MB a second, medians
of ten rounds in turn on one core of a cloud VM.

```
                      instructions                     MB a second
                  before    copy    this           before    copy    this
plain              130.8   130.9    96.9              498     505     718
styled             260.1   260.0   243.7              220     219     236
utf8               580.9   580.9   531.0              107     108     127
frames, plasma     194.5   194.5   189.1              500     500     505
frames, scroll      45.9    45.9    42.6              458     467     475
```

- What those have not, by instructions, a pass of 1 MiB: a line written over after a carriage
  return takes 19 % fewer, one with a tab 27, one with a mark 10. A line with a link or emoji takes
  1 % more, Devanagari 4 and a mark in every word 8: a cluster's cell has its text written as
  numbers, and each mark puts its last one right.
- Where the rows changed are read as each kilobyte of a stream comes, it takes 7 % more: a row half
  written is read as text, then made cells and written on so. Read each 64 KiB, the most that a
  session feeds at a time, it takes 25 % less.
- An update of one row takes 3,403 instructions for 3,497, one of all 66 takes 57,381 for 56,618:
  some ten a row to ask whether it is text (`BenchmarkUpdate`).

With a shell's marks, against the build before (v0.31.0) and a copy of it, medians of eleven rounds
in turn on another such machine; `marked` is `plain` with a prompt, a command line and their four
marks ahead of every twentieth line, which the build before read past:

```
                      instructions                     MB a second
                  before    copy    this           before    copy    this
plain               96.9    96.9    96.7              516     517     511
styled             243.8   243.8   243.4              170     167     172
utf8               530.9   530.9   529.2               90      89      90
marked             109.8   109.8   117.9              466     476     446
frames, plasma     189.1   189.1   189.0              337     335     338
frames, scroll     42.69   42.69   42.66              333     340     344
```

- No workload without marks takes more: a row that scrolls off is told by its own byte whether it
  wraps, which saves what the one test for marks costs. `plain` reads 1 % slower at that, its
  functions 32 bytes from where they lay in a cache line.
- A mark takes some 500 instructions, beside the 800 that its bytes are read in.
- An update carries 13 bytes more, 3,002 for 2,989 of one row, and takes 3,430 instructions for
  3,395.

With a command's line, its cursor's color told, what an editor holds and where a new width takes a row, against
v0.40.0 and a copy of it: millions of instructions a pass, of ten passes less one, forty for the last:

```
                    before      copy      this
plain                96.64     96.66     95.57
styled              243.36    243.38    240.70
utf8                529.04    529.08    527.26
marked              117.14    117.14    114.55
frames, plasma      188.86    188.87    187.81
frames, scroll       42.68     42.68     42.23
```

- An OSC's bytes are kept a run at a time and no longer one by one: hence `marked`. A prompt and a command with their
  four marks take 5,581 instructions for 5,959; with the command's line of 29 bytes behind its `C`, 8,099 by `cmdline=`
  and 8,333 by `cmdline_url=`, for 7,958 and 8,614 of a core that read past it.
- An editor's line of 29 bytes takes 1,872 instructions, and was read past in 2,111.
- Nothing is noted as a row is written or scrolls off for where a new width takes it.
- A million lines of 45 letters are at a new width in 35.6 ms for 35.8, and of 150, two rows at 120 columns, in 231 for
  228 and back in 273 for 271; the copy took 35.0, 231 and 273. The height alone takes 5 us as before.

## A core in another language

A core in another language is a library of the functions `core/altcore.h` declares: one for
each call of `core.Core`, over a handle, and `core_abi`, `core_new` and `core_free`. `go
test ./core` holds the header to the package: its constants and structs are written from
Go, by `-update` once one has moved, and a function that is missing, over or not of its
call's types is named. What the two sides keep to beside:

- `core_abi` is `CORE_ABI` as the library was built with it, one number that any change to
  the header moves. A caller asks it first and takes a library of its own number alone.
- Calls on a handle come one at a time, each after the last has returned, from any thread, so
  a library keeps nothing by thread. Calls on two handles may run at once.
- A pointer is to the caller's memory, lent for the call and as long as it says, `NULL` only
  where that is nothing. A library writes all of what the call names, and nothing beside it.
- A call with a buffer returns how many bytes it has and writes them only where all fit: one
  with no room asks how many there are. `core_replies` takes the answers it wrote, no others.
- A size is at least 1 each way, and a bound of history and a number of rows at least 0. Any
  row, link, cluster, selection or part may be asked for: one there is none of is erased
  cells, or nothing.
- `core_new` gives `NULL` where there is no memory for a core. Nothing else fails: a fault
  ends the process. A handle let go of names nothing, no call has it again, and a library
  need not check.
- A library calls nothing back and takes no signal: those are its program's.

### A library from Go

Package `core/clib` is a `core.Core` over any such library, on Linux and FreeBSD. It calls
through purego, so what imports it needs no cgo; nothing does yet but its tests, and it is in
no build with `alterm_nogui`.

- A library is code: `Open` runs it in this process, able to do all that the process is, and
  for good, as none is closed, nor one refused unloaded. So a path to one comes from whoever
  runs the tests, by `ALTERM_TEST_CORE`, and from no setting, program or client. A bare name
  is a file here, never looked for among the system's.
- `Open` refuses by name a path with no library, another version of the boundary and a
  function that is missing.
- A core is let go of once nothing in Go holds it, as one in Go is: `core.Core` has no call
  for it, and no one can use a core freed. Go's collector counts none of a library's memory,
  so a server with sessions on one wants a call that frees a core as its session ends.
- `Feed`, `Rows`, `Wraps`, `Extras`, `Planes`, `Damage` and `State` allocate nothing on their
  way (`TestAFramesPathAllocatesNothing`).

What a call costs on a screen of 120 by 40 with 10,000 lines of history: the core in Go
called as Go, the same in its library, and functions in C that do nothing, which is the way
there and back alone (`BenchmarkCall`, medians of twelve rounds pinned to one core of a cloud
VM).

```
                          as Go      its library    nothing, in C
Feed, 64 KiB         112,000 ns       118,000 ns            80 ns
Rows, the screen's        1,420            1,780               89
Damage                       42              192               81
```

### The core in Go as a library

`make core` builds `bin/libaltcore.so`, the core in Go behind the header: `core/capi`, by
cgo, under the tag `alterm_capi`, which no build of alterm's has. It is for the suite, which
`make verify` runs on it where there is a C compiler, and for a program in C: alterm has the
same core as Go. What it takes of the program that opens it:

- It is the one library that takes signals. It brings Go's runtime and threads, which stay for
  as long as the process does, and whose handlers for SIGSEGV, SIGBUS, SIGFPE, SIGPIPE and
  SIGURG go in over those they find; a fault that is not the library's is handed on to those.
- A host in Go is then preempted at its calls alone, as SIGURG is how Go interrupts a loop
  that makes none: a collection waits for such a loop to end. The suite has none.
- On FreeBSD a host in Go built without cgo is handed none of its faults, and dies of a nil
  dereference or a broken pipe it would have recovered from: it set its handlers by system
  calls, and the library asks libthr for them, which knows only those set through it. The
  suite so runs on this library with cgo on there, as `go test` has it with a C compiler.
- A program in C installs a handler of its own with `SA_ONSTACK`, as Go's threads need, and
  calls nothing here in a child it forked, which has none of those threads.
