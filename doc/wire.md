# The wire

What a client and the server say to each other. Package `wire` holds the
messages and their bytes.

## The socket

A Unix stream socket at `config.Socket()`: `$XDG_RUNTIME_DIR/alterm/server.sock`,
or with no runtime directory set, `alterm-<uid>/server.sock` under the system's
temporary one. Both ends are one user's processes on one machine: the server
makes the directory the user's alone and checks the user of whoever connects.

## Frames

A frame is a length, a type and a payload:

```
offset  size  field
0       4     n, the bytes that follow, little-endian: 1 to 16 MiB
4       1     the message's type
5       n-1   its payload
```

Every number in a payload is little-endian. Cells cross as they lie in memory,
twelve bytes each, and their extras eight, which a `Hello` checks: it carries a
known cell and a known extra beside the version, 10, and a peer that lays either
out otherwise, or speaks another version, is refused. An extra may say that its cell is
[concealed](core.md#extras), which a client of before v0.48.0 draws as any. The version is told of one refused, so
a client knows an older server from a newer.

The version moves where a peer of before would read another thing than is meant. A message to the server
alone, a `Do` of a `Change` and a flag that a peer passes over move none: a server of before v0.40.0 closes
on a `Start` and a `Typed`, and refuses the two changes there were not, and who asks says that it is older.
v0.48.0's mode of no echo and its search by an expression are such bits (`TestAnAltermOfBeforeAndThisOneTellEachOther`).

### Which alterm it is

Behind those a `Hello` has the version of the alterm that says it, as its build names it: a line of 64 bytes at
most, none where the build names none. Two that speak one version of the messages may be of two builds, and a
server goes on as the one it was started as.

- `core.Build` is the version that the source says it is (`core.Version`), and behind a `+` the commit's time, the first
  of its hash, and `dirty` for files changed since: `v0.55.0+20270102030405.abcdefabcdef`. A build Go knows no commit of
  has the version alone. One of before v0.55.0 has what Go names a commit without a tag, `v0.0.0-20270102030405-…`.
- `Older` tells which of two was made first, by the version, and of one version by the commit's time. One of no name is
  neither older nor newer than any. `Same` tells whether they are one: with no commit, or with files changed, it cannot.
- A client stays as `alterm update server` puts another in its server's place, and knows by its `Watch` (`Hellos`): that
  one says `Hello` to it, once, ahead of anything it tells of the tree. One that did not ask is sent none.

A frame of type 255 is no message, and none will be of that type: it asks a server, in the
place of a `Hello`, to become another binary, its sessions kept ([server.md](server.md)), and
answers it. The two may speak any versions, so its payload is one between all of them: `altm`,
a word of one byte and a text up to its end. 1 asks, by the binary's whole path; 2 refuses,
and says why; 3 says what was done. The server's `Hello` comes ahead of the answer, whatever
its version. Words 4 to 8 pass between a server and its stand-in, and one that either does not
know it refuses. 9 asks a server what it has to tell of the sessions it
[brought back](server.md#kept-for-the-next-server) and of those it keeps, and is answered by a 3,
each thing once. A server of before it, up to v0.34.0, refuses it as any word it does not know, and
has nothing to tell. 10 asks it to have its clients become the binary at a path, each by a `Become`, and is answered by a 3
that says how many do, how many are that alterm by their `Hello`, and how many know no `Become`.

## Messages

To the server:

- `Hello`: first, each way.
- `Attach`: join a session, or with session 0 start one: a command in a
  directory, the user's shell with none, at a place in [the tree](#the-tree). It
  carries the client's size, and for a program that a key starts the session that key was pressed
  over, which the program finds in `ALTERM_OVER`.
- `Start`: start a session as an `Attach` does, and join none to it; `Stay` has the tab keep its focus, and
  the group show the tab it did. An `Attached` answers. [By a script](#by-a-script).
- `Typed`: what a script types in a session: a text, its bytes as they are, and behind it a key or a paste
  as an `Input` has it.
- `Detach`, `Kill`: leave a session, which goes on; end it, and close its pane.
- `Resize`: the client's size, which the session takes once that client types; or by a `Script` that is not
  attached, one that it takes for as long as no client typed in its tab.
- `Input`: a key, a pointer event, a paste or a focus change, as an event. The
  server sends the program its bytes as the modes that program set ask. A key
  goes in full, as terminal's `Event` has it: unshifted, with Shift and in the
  base layout, its text, every modifier, its action, and `Report`, which says so.
- `Ack`: an update is drawn.
- `History`: rows asked for, numbered as a core numbers them.
- `List`: the sessions asked for.
- `Fetch`: a session's link by its number, a selection, its colors, its
  clusters from one on, or a command's line by its number.
- `Search`: the match of a text nearest a cell, back or forth, by the client's own
  number: the text 1,024 bytes at most, the cell a `Spot`, its row numbered as with
  `Lines` sent to history.
- `Mark`: the [shell's mark](core.md#a-shells-marks) of a kind nearest to a cell, ahead of it or
  behind it, by the client's own number: a `Spot` as a `Search` has it. One kind is the end of a
  command that failed.
- `Where`: the cell that one of the main screen or of history [went to](#a-cell-on-a-new-width), by the
  client's own number, as its row was numbered with `Lines` sent to history.
- `Look`: a pane's facts, as they are then.
- `Watch`: the tree asked for whole, and each change of it from then on; and by a flag each what the
  server has to tell, by a `Report`, that the client answers an `Asked`, that it is a `Script`, which shows
  nothing, that it hears [which alterm serves](#which-alterm-it-is), each line that
  [a shell's editor holds](#an-editors-line), that it follows a `Become`, and that its `Tree`s have the [pins](#pins).
- `Colors`: the [colors](#colors-and-selections) the client draws in.
- `Answer`: what a selection holds that an `Asked` was for.
- `Change`: a change of the tree, one of [those there are](#a-change).

To the client:

- `Attached`: the session an `Attach` joined, and its size.
- `Update`: the lines the screen scrolled by, the rows that changed, the state
  and the rows that wrap, and the extras of the rows changed that may hold one.
  The color that a program set for the cursor goes with it as that changes alone, four bytes behind the
  cursor's shape, whose highest bit says so (`Recolored`): 0 gives it back. How many lines an editor said goes
  behind that alike, by the next bit (`Edited`), to a client that asked for [those](#an-editors-line). Behind an
  `Attached` there is none of either until an update says one.
  `Update.Parse` reads one into an update a receiver keeps, allocating nothing,
  and `Update.Apply` and `ApplyExtras` bring a client's copy of the cells and
  of their extras up to date.
- `Rows`: the answer to a `History`, with the `Lines` the core had sent to
  history as it numbered them, which places them while output flows, and the
  extras of its rows that may hold one beside their cells.
- `Fetched`: the answer to a `Fetch`, and sent only so: a link's URI, empty
  where the session holds no link of that number; a selection's bytes with the
  `Copies` it was put at; the 258 colors `Palette` gives, four bytes each, with
  the state's `Colors`; the clusters from the one asked for on that fit 32 KiB,
  each a byte of its length and its runes, with the state's `Clusters`, so a
  client asks on from where an answer ends; [a command's line](#a-commands-line).
- `Found`: the answer to a `Search`, a `Mark` or a `Where`, by its number: whether there is a match, and the
  `Spot`s of its first cell and its last, their rows numbered as with `Lines`. Of a mark both are
  its cell, `Status` what a `D` said, -1 for any other, and `Began`, `Took` and `Command` of the command that
  a `C` began or a `D` ended: the first two as a [`Pane`](#a-pane) has them, and its number, each 0 where
  none is known.
- `Facts`: the answer to a `Look`: a [`Pane`](#a-pane), as a `Tree` has one, the color its program set for the
  cursor, and the last command's line.
- `Tree`: the groups, tabs and panes, to a client that sent a `Watch`: all there are, and
  after that those that changed. `Tree.Apply` brings a client's copy up to date.
- `Report`: a thing the server has to tell, in a line, the session it is of, or 0, and when it came
  to be so: what a start [brought back](server.md#as-one-starts) and what it could not, and since when
  the sessions are not kept. A client that asked by its `Watch` is told each once, those from before
  it came too, behind the first `Tree`; so it may pass over one by its time. One of no time, 0, is an answer to each
  such `Watch`: what the server read of its settings, as `config.Served` has it. A client of before v0.60.1 passes it over.
- `Asked`: a program's question for a selection, by its number in the session, to a client that said
  in its `Watch` that it answers one.
- `Line`: [a line](#an-editors-line) that a shell's editor holds, to a client that asked by its `Watch`.
- `Become`: the path of a binary, to a client that said by its `Watch` that it follows. It leaves, becomes that, and
  comes again. One whose messages the next server speaks is sent it by that server, and any other by the one before.
- `Title`: what a session is called from now on, "" for nothing: [whose title that is](server.md#what-it-tells-of-a-session).
- `Sessions`, `Exited`, `Error`.

A client ends where it is sent a message of a type it does not know, so `Report`, `Asked`, `Line` and
`Become` go to those alone that asked for them.

The state in an `Update` has what a shell said so far: the last mark's kind, the commands begun and
the last one's status. So a client that shows a session knows with the rows whether its shell is
at a prompt; when a command began and how long it took is its pane's to tell.

Its modes have one that is no core's, `ModeNoEcho`, the highest bit: the session's terminal reads by the line and shows
nothing of what is typed, as where a password is read. The server [looks for it](server.md#what-is-typed-and-not-shown).
It is a bit where there was none, so a client of before passes over it, and it is never set by a server of before.

A client places history's rows by `State.Lines`, row `y` line `Lines + y`. A
resize that changes the width, or a height that brings lines back from history,
numbers every row anew by adding 2^32, so rows a client holds are behind the
oldest line held after it: it drops them and asks again. That aside, `Lines`
moves with the screen's top, so a client knows how far that went however many
resizes an update gathers, and places an answer numbered after the state it has.

## The tree

- The server's groups, in an order, have each a name and its tabs, in an order. A tab is a
  pane, or a split, whose parts lie side by side or one above another, each a pane or a split
  again. A pane is one session's, and every session has one.
- Numbers name them, from 1 on and none twice for as long as a server goes on, replaced or
  not: a group, a tab and a split one of its kind's, and a pane its session's. No two groups
  have one name; a tab has a name only where it was given one.
- A `Tree` holds what is and not what was done: each group, tab and pane that changed, as it
  is now, and every group's number in order. What no order, group or tab names any more is
  gone. So a client needs no rule of what a change does, and one slow to read is sent
  what there is by then: two changes as one, and never half of one.
- One for every client are the tab a group shows and the one it showed before that, a tab's
  focus, and whether that has all the tab's room (`Fill`), which ends as the focus moves. The
  next client then finds them as they were left, keys go to a pane that is seen, and a pane
  is as large in one client's tab as in another's. The group a client shows is its own.
- `Last` is the group a client showed last, which one that starts may show. No message says
  what a client shows: it attaches to that. So the group is that of the session a client
  attached to last, and once a client leaves, the one that client had shown.

### A tab's parts

- `Parts` has each split ahead of its own, `Of` of them; a pane has none. A pane beside two
  that lie one above the other is a split of two, the pane, a split `Down` of two, a pane and
  a pane.
- `Share` is a part's of its split, and those of a split come to 65,536. They are no
  cells, as clients of two sizes show one tree. A client gives a split's parts the cells that
  what it draws between them leaves: with the shares of the first k parts added up, those
  end at that sum times the cells over 65,536, rounded, a half up. Two clients of a size so
  lay a tab alike, and up to 2,048 cells a border told in shares is at the same cell again.
- A part has at least what its panes, a cell each, and what is drawn between them take. From the
  first part on each ends no nearer to the end of the one before than that, and then from the last
  back no nearer to the end of the one behind it. Where the tab has no room for that, its pane with
  the focus is shown alone.

### A place

Where an `Attach` that starts a session puts its pane, or a `Change` sends one:

- On a `Side` of pane `To`, left, right, above or below, with half of its room.
- With no `Side`, in a tab of its own, the `At`-th of its group, or with 0 the last. The group
  is `To`, or with 0 the one that `Name` names, made where there is none. With no name either
  that is `main`, where the sessions of an `Attach` that says nothing of a place go.

The group shows the tab it comes to, and that has it in focus. A session started beside a
pane with no directory starts where that pane's program is, one in a tab of its own in the
user's home.

### A change

What a `Change` does (`Do`) to the group, tab, pane or split of its `ID`:

- A group: name it (`Name`), move it (`At`, its place from 1, or 0 for the last), end it.
- A tab: name it (`Name`, or none), move it (`To` and `At`, as a place's), show it, close it,
  rotate it, each pane to the place of the next or of the one before (`At`), lay it anew by one of the
  [layouts](#a-layout) (`At`), have what is typed in one of its panes [typed in each](#by-a-script), or no
  more (`At`).
- A pane: focus it, have it fill its tab or no more (`At`), swap it with another (`To`), send
  it to a place, or [pin](#pins) it (`At`).
- A split: set its shares (`Shares`).

An `Attach` makes a group, a tab or a split with the session it starts there. A `Kill`
closes a pane, and so does the end of its program; the last pane closes its tab, and the last
tab its group.

- `N` is the client's own number for an `Attach`, a `Kill` or a `Change`, from 1 up, or 0 for
  none. The server does them one after another, whoever asks. One that names what is gone, or
  a group by a name another has, is refused by an `Error` with its number.
- `Tree.N` is the last of the client's own that was done, and comes behind the `Error` of any
  before it. So a client knows what became of each, and may hold until then the keys typed
  behind one that moves the focus.
- For a session started the `Attached` comes first, then the `Tree` that has its pane, then
  its first `Update`. For one that ended or was killed the `Tree` that has its pane no more
  comes ahead of its `Exited`, and rows of it may come between the two.

### Pins

`Pins` is the pane pinned at each of ten places (`MaxPins`), 0 for none. They are one for every client.

- `PanePin` has a pane be pinned at the place `At`, from 1 on, and no more where it was; the pane that was pinned there is
  no more. With 0 it is pinned nowhere. A pane that ends leaves its place.
- They lie behind all else of a `Tree`, the ten whole each time, and only in those for a client whose `Watch` asked (`Pins`):
  one of before v0.56.0 would refuse what it does not know. A server of before sends none, and refuses a `PanePin`.
- A client asks again by its `Watch` once another alterm serves, as the one before may not have known what it asked for.

### A layout

`TabLay` has a tab's panes, in the order they have, lie by `At`, each split's parts of like shares, and shows all
of them. The focus stays with its pane.

```
1 beside      2 below       3 tiled       4 main
┌─┬─┬─┬─┬─┐   ┌─────────┐   ┌────┬────┐   ┌────┬────┐
│1│2│3│4│5│   │1        │   │1   │2   │   │1   │2   │
│ │ │ │ │ │   ├─────────┤   │    │    │   │    ├────┤
│ │ │ │ │ │   │2        │   ├────┼────┤   │    │3   │
│ │ │ │ │ │   ├─────────┤   │3   │4   │   │    ├────┤
│ │ │ │ │ │   │3        │   │    │    │   │    │4   │
│ │ │ │ │ │   ├─────────┤   ├────┴────┤   │    ├────┤
│ │ │ │ │ │   │4        │   │5        │   │    │5   │
│ │ │ │ │ │   ├─────────┤   │         │   │    │    │
│ │ │ │ │ │   │5        │   │         │   │    │    │
└─┴─┴─┴─┴─┘   └─────────┘   └─────────┘   └────┴────┘
```

- `tiled` has as many rows as columns or one more, the last row of what is left. tmux's `tiled` is the same.
- `main` gives pane `To` the left half and has it come first: tmux's `main-vertical`. Its `main-horizontal`,
  the one pane above and the rest beside one another, has none here: of five panes at 160 columns four are of 39.

### A pane

What the server knows of a session, attached to or not, a program's name, its title and its
directory, `Copies`, two marks and its shell's last command, is told once a second at most. A
`Look` is answered at once, of any session, by `Facts` that hold all this as it is then, with
what the program had written when it came: a program that a shell runs for its prompt asks for
its own, by the number in `ALTERM_SESSION`, right behind the `D` that ended the command.

- `Wrote`, `Rang`, `Ended` and `Failed` say that it changed a row, that its bell rang, that a command
  of its shell's ended, and that one of those did with a status but 0, with no client attached. They
  go as one attaches.
- `Synced` says that what is typed in another pane of its tab is typed there too. `Reads`, which `Facts` alone
  have, says that a shell [reads a line](server.md#what-a-panes-shell-is) there: with that a script knows a
  prompt of a shell that prints no marks. Behind a line that a script typed it says so only once the shell wrote.
- `NoEcho`, which `Facts` alone have too, is `ModeNoEcho` as the terminal is then. A state may be behind that, so a client
  that keeps what is typed asks as the first key of a line comes.
- `Copies` counts the selections its program set. As it moves a client fetches both, attached
  or not, and one put at a count past the last it took is new. What the first `Tree` counts
  was set before, and a pane that comes later began at 0.
- `Mark` is the kind of the last mark its shell printed, as `core` numbers them: 1 or 2, it is at a
  prompt; 3, a command runs; 4, one ended; 0, it printed none. `Status` is the last command's, -1
  while it runs and where none was told. `Began` is when it began, by the server's clock, in
  nanoseconds since 1970, 0 for none yet, and `Took` the nanoseconds from there to its end, 0
  while it runs: a client counts those itself, and is told nothing meanwhile. A command whose
  beginning and end the server read at once took 0 too.
- A program that set one as it ended has its pane in one `Tree` more, though no tab names it,
  and what it set can be fetched for ten seconds.
- `Host` is the machine that the directory is on, where the program in front brought a shell on
  another one that says so, and empty for the server's own. It is a name to show: no path of it
  is one here.
- A name, a title and a machine's hold no control character. A directory is a path's bytes, whatever
  they are.

## By a script

What the command line's commands ask (`client/script.go`), each on a connection of its own, which shows nothing.

- Reading needs no word of its own: a `Look` waits for what the program wrote, and a `History` is answered to one
  that is attached to nothing, as a `Fetch` is of the clusters and links there.
- A client that types gives a tab its sizes, one that attaches is shown, and what it saw is news no more. So a
  script does neither: a session it starts is by `Start`, and what it types by `Typed`, which goes to the one
  pane whatever the tab has. A `Start` and a `Change` are done once a `Tree` has their number, and a `Typed`, which
  has none, once a `List` behind it is answered; or an `Error` says why one is not.
- What a `Script` changes makes it no client that typed last. A tab in which none did takes the sizes of the
  first that shows it. Till then the script gives its panes those it will be shown with, by the rule that
  [each client](#a-tabs-parts) has: a program started where nobody looks so hears of one size.
- A `Typed` is its program's whole or is refused. With 1 MiB ahead of it that is not taken yet it waits 3 s, and
  so does what the connection sent behind it. But the chords by which [a shell's editor](client.md) is asked, `Ctrl+Alt+Shift`
  with `F9` to `F12`, go nowhere while the terminal gives whole lines (`session.edits`): no editor reads there.
- With a tab synced (`TabSync`) the server types a client's key and its paste in each pane, as the modes of that
  one's program ask. The pointer and the focus are the one pane's. It holds for whichever client types, and is
  off again with the tab's last pane but one, with `alterm update` and with the server.

## Colors and selections

- A program that asks for a color that it did not set is told that of the client which typed last in
  its pane's tab, until another types, though it left. `Colors` has them as [the core](core.md) numbers
  them, behind a count: the palette's 256, OSC 10's to 19's from 256 on, the cursor's among them at
  258, and OSC 5's from 266, 271 at most; each is `1<<24 | R<<16 | G<<8 | B`, or 0 where the client does
  not know it, as any past the count is. A client sends it at any time, and again as they change.
- Until a client says any the program is told the server's settings' `[colors]`; of one that says 0
  the terminal's own.
- A program's question for a selection (OSC 52) goes to the client that typed last in the pane, where
  `program_paste` allows one and that client answers any: an `Asked`, `Sel` 0 for the clipboard and 1
  for the primary. Its `Answer`, by the same `N`, goes to the program once, 1 MiB at most: more, as
  none, is told as a selection with nothing in it. A client that will not say sends that.
- Everywhere else it is answered at once, with nothing: where the setting is off, where that client
  answers none, and as it leaves with a question open. So no program waits, but for a client that
  says nothing and stays.
- An answer that comes with another program in the terminal's foreground than the one that asked is
  dropped, as that would read it as typed. Of questions that wait the last eight are held.

## A search

- A `Spot` is a row and an X, four bytes each and signed, in a `Search` and a `Found`
  alike. X is the row's column; -1 is before its first cell, so a match that begins in
  that cell is after it; and the session's width, or more, is past its last. A `Found`
  gives columns alone.
- A match that begins at the cell searched from is passed over: back, the last that
  begins before it is found, though it may run past it, and forth the first after it.
- The text is matched with the session's lines as a copy of them has them, history and
  the screen as one, or the alternate screen alone where that shows: rows that wrap are
  joined, an erased cell before a row's last rune is a space, and one after it nothing.
  Letters match in either case, as Unicode folds one to one, unless the text holds a
  capital. The search does not go round.
- A client has one search at most. A later one ends it, as do one of no text, a `Detach`
  from its session and the end of the connection, and it is then not answered; any other
  is, once. Its number tells a client the answer to one it has ended since.
- Where a `Found` numbers the rows anew since the `Search`, by `Lines`, the search was cut
  short: the client asks again from where its cursor is once the update that numbers them
  so has come.

### By an expression

- With `Expr`, a bit beside `Back`, the text is an expression of Go's `regexp`. Of what that finds in each whole line,
  rows that wrap joined, from the line's first cell on, the match is found that begins nearest, by the same two rules, a
  match of no character passed over. So back and forth go over the same matches. `^` and `$` are a line's ends.
- Letters match in either case unless one that the expression is to match is a capital: that of `\S`, `\pL`, `(?P<Name>`
  or `(?U)` is none. `(?i)` and `(?-i)` overrule it. The expression and the lines are read composed, so an é is one
  character of each however it was written.
- The `Found` says by `Expr`, a bit beside its own `Found`, that the text was read so. A server of before v0.48.0 passes
  over that of a `Search`, looks for the text as it stands and says nothing by the other: so a client knows of an answer
  without it that the server is older, and says that instead.
- `Cut`, a bit more, says that a line of more than 65,536 cells was read in parts of as many: a match over a cut is not
  found. The parts are the same whoever asks, and whichever way.
- `Why` says why an expression was refused, by `regexp`'s own words, or as too large where it would have regexp do some 2,000
  steps for each character. It lies behind the rest, and only there: no other answer has a byte more than it had, and
  only a client that asked by an expression is ever sent one.

## A shell's mark

- `Kind` is 1 for a prompt, 2 for a command line, 3 for a command's output, 4 for its end, 5 for the
  end of one alone that ended with a status but 0, which is found by one pass over the marks between.
  The mark found stands strictly before the cell asked from, back, or behind it, forth. An X of -1 is before
  a row's first cell, so one at a row's first is found forth from there.
- The last command's output is from the last 3 to the 4 after it. That is asked for forth from the
  column before the 3's own, as a command that printed nothing has both at one cell.
- One that stands past a row's last cell has the session's width as its X, till text comes to wrap
  there and takes it to the next row.
- On the alternate screen its marks alone are found. Where a `Found` numbers the rows anew since the
  `Mark`, by `Lines`, none was looked for, and the client asks again as for a search.
- It is answered in the order asked, and ends no search.

## A command's line

- A shell that says it has its line kept with the command's marks ([core.md](core.md#a-shells-marks)). A `Fetch` of
  the kind `FetchLine` asks for it by the command's number, a `Found`'s, or the state's `Commands` for the last. The
  `Fetched` has nothing where the shell said none, or the session holds it no more: the cells from the `B` to the
  `C` are then all there is of it.
- It is a program's bytes, 64 KiB at most: whoever writes to the terminal says what it is, `cat` of a file among
  them. Line ends, escapes and bytes of no rune come as they were said, so a client draws none of it as it is, and
  pastes it, or types it, by an event alone, whose text the server makes safe. `alterm facts` prints it with a
  space for a line's end and a tab, and less every other control character.

## An editor's line

- A shell may say what line its editor holds, by [an OSC](core.md#the-line-of-a-shells-editor). A client whose `Watch`
  has `Lines` is sent each as a `Line`, of every session it is attached to, whoever typed there: the session, `N`, the
  question it answers, -1 where a line begins, `X`, its cursor in runes, and the text.
- Each goes once and in order, ahead of the `Update` whose state counts it (`Edits`), and does not wait for that where
  one is not acknowledged. The core holds eight: of more, said since a client last took any, it has the last.
- Behind an attach's first `Update` goes the last one said, whatever that is, where no command began since: so a tab
  shown later has its line. That update counts all there were.
- A client that did not ask is sent none, and no update for one.
- A server that took another's place [counts from 0](server.md#a-server-updated), as an update says, and has none to
  send behind an attach until the shell says one. What a client was still to be told it is told.
- Any program may print one, a file shown by `cat` too. The server says what came, and it is the client that judges
  whether it asked, and of whom: a pane's facts say what is in front. The text may hold any control character but NUL.

## A cell on a new width

- A resize that changes the width, or brings a line back, numbers every row anew. A client that held a row by its
  number asks for it by a `Where` as it had it: `Lines` as its state had that then, and the `Spot`. A `Found` has the
  cell now, as its first and its last, numbered with the `Lines` it says; or none, where history let go of it or
  [the core](core.md#where-a-row-went) knows it no more: the client then looks for the text.
- It is asked of any numbering, not of the last alone, so that an update which gathers many resizes takes one. Where
  a `Found` numbers the rows by another than the client's state, that is of an update still to come.
- A client may ask for several, 256 at a time, and is answered in their order, each once. It may type meanwhile: they
  are looked for apart, a step at a time.
- A cell of a row that was on the screen is told as if nothing had been written there since: asked for right behind
  the resize that is so.

## A session's flow

- An `Attach` is answered by an `Attached` and an `Update` of every row, the
  session as it was joined: a new one's program is read only after, so what that
  update counts was set before the client came, and what the next counts since.
- An update goes where rows changed or the state alone moved: a cursor, a mode,
  a count. A session no byte reaches sends nothing.
- The server sends a session's next `Update` to a client only once that client
  acknowledged the one before, so one is in flight: what changes meanwhile is
  gathered into the next. A slow client is sent fewer frames, each whole, and
  none queue.
- While the program holds a synchronized update open, the server holds the
  session's updates until it closes or a bound passes.
- A session whose program ended answers the clients attached to it until each is
  sent its `Exited`, and is kept for no other but one that may yet
  [fetch a selection](#a-pane) it set. The `Exited` goes once the client was sent the
  last rows and state and can have no selection left to ask for: an update that counts
  one is followed by two more to acknowledge, of no rows where none changed, and so is
  a selection `Fetched`. A client asks behind the `Ack` of the first, or, with a
  `Fetch` out, of the next, and its terminal has a selection before its next `Ack`.
- Ten seconds after the end the `Exited` goes whatever the client did not take, so one
  that acknowledges or reads nothing keeps the session no longer.

## What is refused

A frame of no length, of no type or past 16 MiB; a `Hello` whose alterm is past 64 bytes or no line; `Facts`
of a longer line than there is, or, as an `Update`, of a cursor's color that is none; a `Line` that no core
keeps; a payload cut short or with
bytes left over; an `Update` whose marks lie off its screen, whose extras are of
rows it does not mark, or whose cells and extras are not its marked rows'; a
`Rows` whose extras are of rows it does not hold; a `Search` whose text is past 1,024
bytes, is not UTF-8 or holds a control character, or a `Report` or a `Found` that says why with one past 4,096, or else
such a one; `Colors` past the last there is, or of a word that is no color; a name of a group or a tab past 256
bytes, or else such a one; a `Tree` with a tab whose parts are not one whole, of 256 panes at
most, with its focus among them. A peer that sends one is disconnected.

No `Tree` is past 16 MiB: a server has 4,096 sessions at most, a tab 256 panes, a program's
name, its title and a machine's are cut at 256 bytes, and a directory of more than 1,024 is not told.
