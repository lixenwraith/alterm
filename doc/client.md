# The client

What a client does between the server and the screen a front end opened, the
terminal alterm was started from or a window. Package `client` holds it, `view`
lays out its frames and `config` reads its settings.

## Reaching the server

- A client dials `config.Socket()`. Where nothing answers it starts this
  binary as `alterm -server`, leading a session of its own with no terminal,
  and waits up to 5 s for the socket: a server that ends first is reported in
  its own words, one that never answers by its pid.
- Clients that start at once start a server each: the first to lock the socket's directory
  serves them all. One whose own left the socket to another asks again, twice at most, as
  that has its lock a moment before it listens.
- The server's `Hello` says which alterm it is. Of an older one than this (`wire.Older`) the strip names what puts this
  one in its place, until a key, or until another that takes the place says a `Hello` of its own (`client.serves`). Of a
  newer one, which `alterm update server` leaves an open window with, it names `alterm update client`; a file that is
  refused is read by that window as far as it knows it (`Config.Known`), as what it does not know may be the newer one's.
- Told to `Become` a binary (`client/again.go`) a client ends as by `alterm.detach`, its terminal given back, and becomes
  that by exec(2) (`Becomes.Exec`): the process a shell waits for, or a desktop started, is the same. What it was goes
  along in a file of memory (`pty.Memory`), as the copies kept are in memory alone, whose descriptor `-again` names. That
  is TOML, of which a binary takes the keys it knows, so that the two may be of any versions. It asks that binary for its
  version first, of which it reads the first line alone: one that cannot be run, or for a window a build with none, is
  named on the strip, and the client goes on.
- `Hello` each way, then a `Watch`, whose first `Tree` has every group. `alterm` shows the
  `Last`, or starts a session in `main` where there is none, and `attach` the group asked for,
  its tab and its pane where that is a session's; `new` starts one, whose group it shows once
  the tree has that.

## Groups, tabs and panes

- What a client shows is its copy of the server's tree (`wire.Tree.Apply`) and nothing beside:
  a command is a `Change`, or an `Attach` with a place, and what came of it is shown as the tree
  says so (`client.heed`), as what another client did is. None is drawn ahead of the server's word,
  a round trip of 0.2 ms. The client's own are the group it shows and the one before that.
- It is attached to the panes its frame shows and to no other (`client.arrange`), so a hidden one
  costs nothing. Of one that goes it keeps the view scrolled back, the mode and what is selected,
  for as long as there is one of these, and reads the rest again as it comes back.
- The panes take the sizes of the client that typed in the tab last, or changed it. So one that
  starts or changes its group shows the tab that is shown already (`client.lead`), and a program is
  told its size as the client comes, not at its first key.
- What is typed behind a change waits until the server has done or refused it, by the client's number
  for it (`client.later`), as it does behind a motion: so a key goes to the pane that has the focus
  by then, and the next command is of the tree that the one before left. 1,024 events wait at most.
- A tree is taken only where each group has a tab and shows one of its own, and all that is named
  is there once (`sound`): no alterm server sends another, and the client ends at one.
- A tab is laid by the shares of its parts and the least that each takes, a cell for each pane and each
  line ([wire.md](wire.md#a-tabs-parts)), so clients of a size draw the lines at the same cells
  (`lay`). Where there is no cell for each the pane with the focus is shown alone, marked as one that
  fills its tab is, and all are back as there is room.
- A session beside a pane is asked for at the size it has once it is there (`split`), so its program
  starts at that and is told no other.
- To a side is the pane whose edge the line there touches; of several the one that had the focus last by
  the client's count; past the tab's edge those at the other (`client.aside`), and so for a swap. A border's step goes as far as the panes
  on either side of it each keep a cell, and is told in shares that give the same cells again.
- A pane or a tab sent to a group by its name is asked for by that name and not by a number (`wire.Place`), so the server
  tells whether there is one and makes it. The group sent to shows what came, and the client the group it did.
- What a script does by `alterm swap`, `send`, `layout` and `sync` a key does by the same change of the tree, and a refusal
  is in the server's words.
- With the group gone the client shows the one it showed before, or else the one that comes to its place,
  and with the last it ends.

## A frame

- Each shown session's screen is kept by `Update.Apply`, and an update owes a frame. A bell and
  output in a pane not shown are told by the tree, and mark its tab.
- A frame is flushed only while the terminal's `Waits()` is false, and tried
  again every 4 ms while it is true. Every update a frame shows is acknowledged
  once it is flushed, and the server sends a session's next update only then:
  behind a slow terminal the server gathers what changes, and the terminal is
  sent fewer frames, each whole.
- `view` keeps the frame and copies into it the rows an update marks alone, of the pane it
  is of: one of four costs its own cells. A scroll or a new size draws its pane whole, and panes
  laid otherwise the frame. The strip is drawn only when what it shows changes.
- What stands over the panes, a list or the keys, is raised (`view/raise.go`): the panes are drawn as ever, then the
  cells it takes are kept (`View.over`) and drawn over, and the next frame puts them back first. So whatever a program
  does behind it is there once it goes. `raise` gives a `tui.Region` on the frame's own cells.
- Its frame, rules, scroll bar, field and rows are `terminal/tui`'s, in a `tui.Theme` of `[overlay]`'s styles
  (`client.overlaid`). What tui lacks for alterm is a rune of two columns and a cluster, so text that may have either is
  written by `View.text`. A gap in tui is closed in tui.
- The list of the groups is `view.Row`s: fields in roles of the theme, each column as wide as the widest of its depth
  (`view/rows.go`). Where all is too wide the path gives way first, at its beginning. tui's `Tree` has the lines and the
  row chosen. The mark of that is a bar at its side, `*` in ASCII: an arrow is of what opens and folds.
- With 16 colors `terminal` has each cell of a frame be read on a text console, by the hue of its colors: a view draws as it
  does with more. What is muted over the panes is in the terminal's own color there, beside a text in bright white.
- On a text console (`TERM=linux`) the marks and the frame are tui's of code page 437, which its font has.
- Each pane (`view.Pane`) has its own rows drawn, its view, its selection, its colors and its
  extras, and its cells are those of a frame of its own. A wide rune cut by its edge, as by a program
  not told its new size yet, is a blank.
- A line between two panes is drawn as the frame is laid, and its joints as the lines that meet there
  (`view.View.rule`). It has the focused style and kind where it touches that pane, corners among it, but
  between two panes alone half of it does, the upper or the left one for the first, unless a mark or a half
  block says whose it is, or it is a band, which is whole.
- Of a synced tab (`wire.Pane.Synced`) every line is in the focused style and kind (`view.Frame.Synced`), so that who types
  there sees it where the eyes are, on a terminal of eight colors too. A half and a band are at one pane's side: with those
  the other lines keep their own kind, in that style. Which pane has the focus a mark, a ground and the cursor tell still.
- What goes on from a cell each way is two bits of a number (`view.joints`), by which the rune is found: 109 of
  the 256 there are. Light and heavy have all their joints, light and double 18 of 50, and heavy and double none.
- A block is a blank cell in the line's color, which needs no rune of any font and leaves no seam.
- A band is that upright, and across the half of a cell at the pane (`view.View.band`). A cell has two colors, and one
  where the band turns or a line goes on from it would need its own, the line's and none: nested that has the band as its
  ground and on it the other half, blank or in the line's color, as a font's half block may end short of its cell and
  part the band. The window has a face draw it, as it does a wedge: as many rows as a cell is wide, where half of 17
  is 9 above and 8 below for 8 upright, and the line on to it from the cell's edge, in the band's color.
- A terminal's half blocks are asked of nobody: the client goes by the colors that terminal reads of `TERM`,
  under 256 of which a band nested is a whole cell across too (`view.Lines.Whole`).
- A mark that leaves its line whole and does not touch the pane is in no font: at 16 pixels a cell is 8 wide, and
  a tee's stem and `►` reach its edge, `▸` leaves 10 rows of the line empty, and `🭬` 8. So the window draws a wedge
  (`lineFace`), as a face of its font asked for runes of a private plane (`view.DrawnWedge`): the font's own line at
  that size, and on it a tip that ends a tenth of the cell's width from its edge. A block has it cut out, and a half
  from behind. A line that leaves one pixel of its cell has no room for one: a double line at the pane's left in a
  cell of 6 pixels, a text of 11 to 13, and more that are upright in one of 5 or 4, a text of 10 and under. The face is there only where the settings ask for such a mark or a band as the window opens, as with any the
  window's GPU holds room for 8 MiB of glyphs.
- Panes are dimmed, and the one with the focus given a ground of its own, as their rows are drawn
  (`view.Pane.dress`): a frame costs that for the rows an update marks and no more. The ground is one of the
  colors a pane is drawn in, the window's own with another background, under the program's. What stands on
  its line is written with that, and again as the strip is, whose clusters it shares numbers with.
- What a terminal has beside a frame's cells is that of the pane with the focus, by the
  `Terminal`'s own calls in both front ends; a terminal's own title and shape are
  given back by its `Fini`. The cursor goes ahead of the frame, which ends at it
  inside its own update: its place, and its shape (`State.Cursor`) where it
  changed. The title and the bell go behind it: a frame waits while the terminal
  has output to write, 4.4 ms with a title ahead of it for 0.06 behind.
- The terminal is rung for the bell of any pane shown, where `bell` in the settings has that heard, then not again for
  200 ms: a program can ring without end. One that sets titles without end has one a frame,
  so a terminal that reads nothing is owed no more.
- The terminal reports the pointer only while the modes of the focused pane's program ask,
  so its own selection and wheel work otherwise. Pastes arrive whole.

## The strip

- What stands on the strip is pieces, each a text in a style (`view.Piece`). The client makes
  the settings' (`config.Piece`) into them, their names filled in, and `view` lays them with no
  word of what they were: those at the left, a tab each, or what alterm says in the tabs' place,
  and those at the right.
- The tabs are put together again as the tree changes, or a title does, and the strip drawn again as a
  piece does: a frame compares them and no more. A title is cut to its cells first, with no rune
  at its ends that would join what the settings have beside it.
- A tab's title and program are those of its pane with the focus, and its marks tell of any of its panes.
- That a tab is synced shows as the tree says it, ahead of any key typed since, in the shown tab and in another: its style
  goes over the bell's, its mark stands behind a text with no `{marks}`, its pieces do not wait for the prefix, and the
  shown one's stand ahead of what alterm says, as a client that comes may have a message until its first key.
- A style lies over the strip's own as it is drawn (`view.Over`). The strip's own with none set is
  the terminal's two colors swapped, which is a cell reversed with neither named: a color set
  over that is the other one of the cell's.
- The cells are the prefix's name's first and where the view stands, then the tab's shown, then
  the left's, the other tabs' numbers and marks, the right's, and the names of the tabs. What
  alterm says has the tabs' place, and half the strip before the left gives way.

### What the server tells

- What a start brought back, and since when the sessions are not kept, comes by a `Report` to a client that asked
  for that by its `Watch`: everything there was since the server started, once to each client. The strip has what
  is of no one session, behind whatever it says already, until a key (`client.news`).
- One from more than ten seconds before the client was started is passed over (`newsFor`), as another had it. The
  time is that of the client's start and not of its window's, which a slow manager may have open late.

### The last command

- Its status, its time and when it began are those of the pane with the focus as the tree tells them, which is once
  a second at most. As an update says that a command ended in a pane shown the client asks for its facts (`Look`),
  where a piece tells of any: they come 0.3 ms behind the update, for 0.7 s, the tree's at the median.
- That one began an update says too (`State.Commands` and `Mark`), so the frame that shows it has it run, from when
  the update came (`client.looksUp`): the tree says by some 0.1 to 1 s later when that was by the server, a
  millisecond before. Nothing is asked, as a program that writes without end would hold that answer, and with it
  the client's keys, for a tenth of a second; and nothing is waited for, so a client at rest wakes for none of it.
- What was told ahead of the update, by a tree or by facts on their way, is of the command before
  (`client.isPast`), and changes nothing.
- Scrolled back or in the mode, the command is that of the view's first line or the cursor's (`client.asksThere`),
  found by four to six marks, whose answers have its status and times. It is the one of every cell from its prompt
  up to the next, so nothing is asked until the view or the cursor leaves those; one walk is out at a time, no
  frame waits for it, and what was told stays until it is done. One that runs is the last, told of as live.
- One that runs is counted by the timer of the strip's clocks, from when it began by the machine's clock. While the
  strip has no row of its own nothing is, and its time shows nowhere.
- A tab tells of a command that ended, and of one that failed, as the server says of its panes (`wire.Pane`'s
  `Ended` and `Failed`): with no client attached, so what another client showed is seen.

### Its commands and clocks

- A command's first line is fed to a core of one row (`view.Read`), and the cells that lays are
  the piece's, a run for each style in them, with what those leave to the terminal's own colors
  in the piece's and the strip's. So any bytes may come: what they do past those cells they do to
  that core, which is let go of. 1,024 cells of a line are read, and 64 KB of its bytes.
- One timer goes off as the next of them is due, so that all due at once take one wake-up: a
  command at a whole multiple of its time on the machine's clock, and a clock as its text is
  another. Each line, or that there was none, is another wake-up, and one that is the last one
  again draws no frame.
- When a clock's text is next another is looked for from the start of one unit to the next, that
  of the finest of its letters, and at its zone's end (`config.Clock.Next`): `%p` wakes the client
  twice a day, and `%Y` once a year.
- A run is a session of its own (`setsid`) and is ended as one, by SIGKILL to its group, 10 s
  after it began (`runMost`), as the strip loses its row and as the client ends: on Windows its
  program alone. A client killed outright leaves its runs to end by themselves.
- A program is waited for once its line is in, or after a second without it: a wait holds a
  thread, and to have Go take the processor back from that costs 40 wake-ups. Its end ends its
  line too, though what it started holds its output open.

### Its row

- With `row = "tabs"` the strip has a row of its own while its group has two tabs or more, or the one is synced
  (`client.bared`), as a pane that fills that would tell of it nowhere else. As they go
  from one to two and back each pane shown is told its new size, once, and for nothing that the
  strip says. A new session is asked for at the size it has beside the tabs there are, so a
  second one's program starts at that and is told no other.
- Over one tab no row is the strip's (`view.Frame.Bare`): it is drawn over the last while it
  has more to say than its tab, the program's cursor hidden beneath it. The frame is drawn
  whole as it comes and as it goes.
- So a view scrolled back and the mode's, which always say where they stand, are a row
  shorter than the screen (`client.room`), and a page is by that. The mode begins on the last
  row shown where the program's cursor is beneath the strip; `j` or `G` bring up the line
  there, and a search back begins at it.
- With `at = "top"` the strip is the frame's first row, and what it is over the live screen's
  first: no line moves as it comes, nor as the mode begins, whose view is then a row down its
  screen. A view scrolled back begins under it. Where the frame's rows and the session's part
  is known to `client.line` alone, for the pointer, and to `view.View.body`.
- The row it comes over is the pointer's while it is not there, and beneath a link's URI too:
  the link may be in that row, and else would come and go from frame to frame.

## The cursor

- `view` gives the cursor of the pane with the focus as its program has it, or the mode's, and the client
  makes of that the settings' (`client.styled`): its shape, its color and whether it is shown now.
- The color its program set goes ahead of the settings' for its shape, but for the mode's cursor, a text's as it is typed
  and a window's without the focus. An update says it as it changes alone, so it is kept with the session (`session.ink`),
  and is none behind an attach till one says it.
- Where a text is typed to alterm, on the strip or in the keys window's field, the frame's cursor is there, a block that
  blinks: tui's field is drawn without a cursor of its own, whose cell has neither that nor the settings' color.
- Its color is terminal's to draw (`SetCursorColor`), told ahead of the frame that shows it as it comes to be
  another, so nested it goes in that frame's update, once a change. The cursors of panes without the focus are
  laid in cells (`view.View.idle`) for one frame, a block as they are reversed and a line as they are
  underlined, and those are put back as the next begins. No row is drawn for any of it.
- In the window alterm blinks it, and terminal is given a steady one: a timer of the client's goes off as it
  is to be shown or hidden next. With nothing set that is when terminal would, 530 ms each for 28 of them. It
  stops at rest, and for a steady cursor or a hidden one there is none. The cursor goes to terminal alone then,
  of whatever color: no frame is drawn.
- Nested the terminal blinks its own, which a frame each half second over a slow link would do no better.
- `cursor_find` has the frame light the pane (`view.View.find`), over its cells as above, so the frame behind
  it is the one ahead of it cell for cell. The cursor then blinks by the same timer nested too, 100 ms each,
  as a terminal's own half may be longer than the marks are there.

## Keys

- The terminal is asked for each key in full, from any source it has, for as
  long as the client runs, and for releases too while the shown program's key
  flags ask. `EventKeyReport` answers what it does report: the client tests
  its bits and never what it asked for.
- Nested with `nested_form = "legacy"` in `[keys]` it is asked for neither. A terminal that reports a
  key in full and no base layout's leaves Ctrl+и a `и` with Ctrl, which no byte and no
  binding is made of; asked for nothing it sends the byte `ctrl_b` is, on any layout.
  Alacritty is one, through 0.17.0, as winit does not tell it that key; kitty is not.
- A key crosses the wire as it was reported, and the server encodes it by the
  program's own modes: one that asks for nothing reads a legacy key.
- `config` matches a key by the character it types with Shift or AltGr, by the
  key itself, by the base layout's where the layout's character is not ASCII,
  then by the main block's twin of a keypad key; the first bound is the
  command. Matching by the base layout everywhere would take Ctrl+X from a
  Dvorak layout as `ctrl_b`.
- A key typed before the answer arrives in legacy form, so a chord matches
  both: `KeyCtrlC` is `c` with Ctrl.
- Where a key is pressed is a place (`config.Place`): after the prefix, alone,
  over the list, over a text typed, in the mode that selects. `Config.Keys` has each command's at each, and a
  key the file gives two is refused for one place alone, so vi's letters stand beside a prefix's.
- Each place but the first two has a table of its own in the file, and those share the rest, a table for each kind of
  command: there a key says that it is behind the prefix, `"prefix c"`. So a command is on one line with all its keys,
  and what that has is all it has.
- Over a list the key that opens one leaves it too, though it is in no table of a list's (`client.choose`), and the
  chords of the window's own commands count (`client.ofWindow`): not their keys behind the prefix, which are the list's. No key is
  written in code: one with no binding at its place does nothing, or is the program's.
- A menu (`client/menu.go`) is lines of commands, each with the key that `Config.Keys` has for it: no menu has a key of its
  own. Over one a key counts without the prefix too, but where a list has it (`menu.led`), and so does that of a line in a
  menu that this opens. It is a `view.List` of `Item`s at a cell, or as near as there is room. It is of a pane, a tab or a
  group, and with the focus elsewhere by the time that a line is run nothing is.
- While one is shown the terminal is asked for every move of the pointer (`client.hovered`), and no longer.
- A tab that the left button holds (`client.hauls`) is sent on by a `TabMove` for each place that it comes to. `View.Slot`
  tells the place by the others alone, as they lie side by side without it: it is the same wherever the tab is by then, so
  one between two does not go to and fro, and a strip drawn before the last change tells it too.
- `client.respawn` starts the new session in a split of its own with the old one, the way that the split they are in does not
  go, and kills that once it is there: the tree without it is then as it was, share for share.
- A key is changed over the keys window by menus that stand over that (`client/rebind.go`, `view.List.Under`), and in
  the file by `Config.Rebind`: it sets the lines of those commands alone, reads the outcome with the script beside it,
  and writes nothing where any other setting would be another, or where `Config.lacks` finds no key that every terminal
  sends for a command of `needed`. So a new command that a user must have to get out of somewhere goes in there.
- While a key is asked for (`listing.asks`) `client.heard` has every one ahead of all else, and each modifier is told as it is
  tapped. `config.NameOf` is the name it is written by. A key that is held is told once (`client.echo`): with no terminal that
  says so, one that comes again in 700 ms, and each 150 ms from then on, is the same press.
- Over the keys window (`client/keys.go`) one that types is of the text looked for, whatever a list binds it to, so that
  list has the keys of `[keys.list]` that type nothing alone. What each command does is said once, by the comment of its
  line in `alterm.toml.default`, which `Config.Tables` reads as the list is opened: a command with none fails a test.
  The list is a `view.Sheet`, laid out anew for each frame that has it.
- The file's keys are bound first and then the defaults, a command at a time, each but where its key
  is taken by then: so the file wins, and what a default lost is not told of. A default
  pressed alone would be one that a program had, so a command new to alterm has none such, and with `prefix = ""` those
  behind the prefix are nobody's.
- Behind a command that repeats the prefix leads on (`client.repeats`) for the keys of such commands alone, till a timer
  of the client's goes off (`client.tired`). That counts from when the step was done: while the client waits for the
  server's word it begins again, so a slow server ends none, and the keys that wait are done as they would have been. A
  key held, whose repeats a program that asks for releases would be told as such, is one pressed there.
- The keys pressed alone count in a window, and nested with `nested` in `[keys]` (`client.chorded`): the same
  keys at the same places, so that one is another command's in neither.
- Which chords a terminal that sends bytes tells apart `config.Chord.InBytes` says. A test holds it
  to terminal's encoder and parser, over each key of a US keyboard with whatever is held. Of 568
  chords pressed in xterm 390, in tmux 3.4 in that, in kitty 0.32 and in Alacritty 0.13, it is
  wrong on two kinds that reached them: xterm sends `alt_shift_tab` as `shift_tab`, and kitty F3
  with a modifier in a form (`CSI 13 ; 2 ~`) that terminal's parser has no key for.
- A terminal is known to send bytes as it is asked for them, or once it answers an ask for its keys
  in full from no source. The strip then says once, and again as the settings are read, to which
  command the file gives keys pressed alone none of which comes. One with a key that does, and one the file
  leaves as it is, are not told of.
- Each key the client takes, however many are down, keeps its repeats and its
  release from the program; a press the program saw is always released to it.
- A modifier tapped twice is a key by when its two taps came (`client.taps`), noted as each event does and
  not as what was asked before is done. It is one as it comes up the second time: `ctrl_c` typed twice is
  none, nor is Ctrl held, which Windows repeats as more presses. So the terminal is asked for releases while
  the settings have such a key, and where the program asks for none a key's repeats are presses to all else
  and its release goes nowhere (`client.key`). What it costs is what a release takes on the way: 8 bytes a
  key and some, nested.
- A modifier or a lock alone goes to the program, drops no prefix, leaves a
  scrolled view where it is, and types nothing that would make its client the
  session's size.

## Programs that keys run

- One in a tab is a session the client asks of the server as it does a shell's, by an `Attach` with
  the program for its command, and once the tree has it the client gives its tab the program's name in
  the settings. The server knows no more of it, so it goes on as the client ends, and any client finds it.
- A key held down comes as press after press, but where the program shown asks for releases. So a
  program has one tab in a group, found by that name, and over it its key does nothing: passed on, the
  second press would end a `cmatrix -s` as it begins.
- The pane that its key was pressed over is the `Attach`'s `Over`, which the server puts in the environment. One
  with no terminal is given that by the client, for `ALTERM_SESSION` as well: it has no session, and the number
  that alterm itself may have there, nested in another, is of none of this server's.
- As it ends the server shows the tab its group showed before.
- One with no terminal is run as a link's opener is (`client.spawn`), in a session of its own with
  nothing to read and nowhere to print, so nothing it does holds the client up. It is not ended with
  the client, nor kept from running twice: a key that turns the sound up is pressed again at once.

## The settings

- `alterm.toml.default` is every key at its default and what each is: the one source of the defaults, of
  the file `alterm settings` makes. `config/defaults.go` is what it reads as,
  written by `go test ./config -update`, so that a start does not read it first (0.13 ms). Tests hold the
  defaults and the keys alterm reads to it, and [settings.md](settings.md) to have each of them and only settings that are taken.
- lixenwraith/config holds the file as a source over the defaults: it reads it, names the keys it has no
  path for and refuses a value of another type. A key is a path of its own. A list or a table of names is
  one path of any value: toml reads that as its type and names the element it refuses, which config does
  not, and the tables of `[keys]` and `[programs]` are laid over the defaults key by key.
- That file is at the root of the repository, beside the two that a user may copy: a package embeds from its own
  directory alone, so the one there (`embed.go`) has it and `config` imports that. The two are held to have every
  setting too, which `-update` adds. `alterm.lua.default` is the first of them as a script, which `-update` writes line
  by line, and a test holds what that gives to `config.Default`. The tests that press keys or look at colors run with settings of their own
  (`config/configtest`), so that another default changes none.
- The defaults are a dark theme's and are laid under what a file has, so they give way where that would show: a shape's
  color to `cursor.color` (`reading.yields`), and a ground that is nearer to the text's color than to what lies behind
  that is not drawn (`config.Fits`), by the colors of the settings or nested by those the terminal tells.
- The directory alterm is started in is looked at last (`config.found`), and by a start alone: a reload reads the file it
  began with, the server is told its whole path, and `alterm settings` writes the user's own. Its file names programs to
  run, so one that another user may have written is passed over, and the strip tells of any that is read.
- No setting is in no table: one at the top of a file would belong to the table above it as soon as it is written
  further down.
- It is read as alterm starts and by `reload`, and nothing watches it. The environment is no source of it:
  what alterm starts with every session's programs have too. The flags are none either: `-window` and
  `-nested` ask for a front end ahead of `frontend`, and leave that as it is for `reload` to compare.
- `alterm settings` (`config.Upgrade`) adds by toml's `Fill` what the file lacks, in config's `Update`,
  which locks the file's directory and puts the new file in the old one's place, its mode, its owner and a
  link to it kept. config's own `Upgrade` takes out what it does not know and what it refuses.
- What it adds has the value that the file has it at already: of a command's default keys those that no
  other command took. The text is read before it is written, and one that is not the settings the file
  was, `Config` for `Config`, is not written.
- A file from before v0.50.0 had its keys in two tables and some settings in none (`config/older.go`). It is read as it
  meant, and each value of it laid over the text of `alterm.toml.default`, a list's as it was written, so that the file made is in
  order and has today's comments; it was no use to move 200 keys one by one, each behind the last of a table that was not
  there. The two are compared as above, `Config` for `Config`, and a test holds each command to the keys that the older
  rules gave it. A start reads that form too, and says by its first line what writes it anew; a reload and a script's
  commands refuse it.

- What is turned off (`Config.Off`) is a command's to need (`config.Lacks`): what it makes one more of, and what it goes
  through, of which there may be more than one yet from before (`client.remains`). `client.command` asks that, whoever
  runs it, and `config.Counted` leaves such a command no key, so that no other place has to know.
- The prefix is the program's (`config.Plain`) only while a key pressed alone opens the keys window, one that every
  terminal sends; and with `passthrough` on those pressed alone that open it stay where nothing behind the prefix does
  (`config.direct`). So neither a setting nor a change of the keys leaves a user with no way to them.
- A key that is to pass (`client.passed`) is looked at ahead of every other use of it. What waits for it is no list, no
  mode and no text typed: those are left. A line that is edited here is handed over first, as for any key that has no
  command there. The key that asked for it is held off as one that is recorded is (`client.echo`).
- With no groups a client looks for a group whose sessions no client is attached to (`ownGroup`), once its window is
  open, on a connection of its own; and makes one named by its pid where there is none. One client does so at a time, by a
  lock beside the socket that it holds until it is attached there (`client.looking`). It shows no other, and ends with it.
- The switches write the file as a key's change does (`config.Switch`): the line, compared `Config` for `Config`.
- `Restart the server now` (`client.restarts`) calls what `alterm update server` calls, `UpdateServer`: a word on the
  server's socket with the path this process was started from, as the kernel has it. There is no shell and no program
  run on the way, and nothing that a pane, a title, a script or the settings say is in it. It is a menu's line and no
  command: no key and no script has a name for it. One is asked for at a time, by the client and by the server.

## The settings' script

- `Config.Scripted` runs the script beside the file and lays what it sets over that. The text of `alterm.toml.default` is read
  first and is refused as with none. The two are then written as one file and read as any is (`config.scripted`), so
  that a key means the same from either, which a test holds every key to; of the keys of commands the script's are
  bound first, then the file's, then the defaults (`file.config`). A client alone runs one: not the server, nor
  `alterm split` and its like.
- The Lua is the machine's own (`lua.Find`), a process that a shell starts with a bound on its memory (`ulimit -v`) and
  that has two pipes, an empty environment and a session of its own. In it `lua/host.lua` reads messages and answers
  them, and gives the script the settings as tables that tell of each key set, by its line, and the functions of Lua's
  that reach nothing. A test walks all that a script can come by from those. No text is run as code but the script's,
  and no fact ever is one: each is a value of a message, by its length.
- It is ended twice: past half of its time by a count of instructions (`debug.sethook`), which is an error of its line
  and leaves the rest of the script as it is, and past all of it by SIGKILL, whatever it does. With its client killed
  its input ends and so does it, and one that never reads that by its own clock.
- A goroutine of the client's calls its functions, one behind another (`client.call`), and what one gave comes to the
  client's loop as a program's line for the strip does. The loop looks before each frame whose facts are others than
  they were called with, or whose time has come (`client.consult`), at least 16 ms behind the last call of it. A
  frame draws what was given last and never waits.
- A pane's two grounds are both asked for as it is shown, so that the focus comes to one that is known.
- The commands of a key's function are events of the client's own at the head of those that wait (`eventCommand`), so
  each is done once the one before is, as typed keys are, and what is typed since behind them. What they bring about
  has nothing happen (`scripted.quiet`), or two could answer each other without end.
- A color of the cursor's goes to the terminal by itself, as a blink does. The server is told the file's, for a
  program that asks: a color that changes ten times a second would be as many messages.

## The settings read again

- All that a client takes of its settings and may take anew it takes in one place, `client.use`: as
  it starts, and as they are read again. So one that read a file and then another is as one that
  read the second alone, which a test holds any two files to, in each front end.
- A wedge and a band are drawn by a face that the window opened with. In one that opened without, a tee with a light
  stem and half blocks stand in their place, and `panes.mark` or `panes.focused.kind` is named as waiting.
- What waits for a start stays in the client's settings as it started (`config.Config.Keep`), and is
  named each time they are read while the file has it otherwise. What the server read is for that to
  say, as it may have been there before this client, or read another file: each time that the client
  reads its settings it watches anew, and goes by the answer (`client.goesBy`). So whether sessions are
  off is never what this client's file has, but what the server read.
- The focus has the files looked at (`client.event`), by their time and size. Over a menu or a text typed they wait
  until that is left: read under it, they would change what stands there.
- Where no key that arrives opens the keys window the strip says so (`config.Config.Opens`), as alterm starts and
  each time that the settings are read: the file alone can have that, as every change made here keeps one.
- The file is the one read as alterm started, by its whole path, or where none was named the one
  there is by now, the defaults where there is none. What has become a pipe is refused, as a read of
  it might never end, and the client with it.
- What is wrong is told by its line: of a value its key's, found among the file's tokens, or where a
  default is refused for it that of what it is refused for; of a file that does not parse the first
  line with which what comes before fails alike, as the parser names the line after for some.
- A start goes on where a reload does not (`config.LoadRest`): a client that ends with its words on standard error says
  them to nobody on a desktop, and to who logs in by it nothing more at all. What is at fault is taken out of the file's
  tree and that read anew, until nothing is: of a clash the key refused, and of what only a default is refused for that
  which it is refused for, as `prefix` where that is empty. A test holds what is left to a file without those lines.
- The view stays where it is, scrolled back or in the mode, and so do what is selected and a zoom.
  A session is told its new size where the strip's row comes or goes. The strip's commands are ended
  and run again, their places empty until each has printed; and a drag held as the pointer is the
  terminal's again ends there, as nothing more is told of it.

- The words over a user's first start (`client.welcomes`) are a list that any key takes away ahead of whatever that key
  does (`client.welcomed`), so that none is lost. That it was is noted by an empty file, `started` in alterm's directory
  of the user's state (`Config.First`), and never in the settings, which alterm writes only as it is asked to.

## How a client ends

- The client ends as the last group goes, as its window is closed, and as the X server or the compositor
  the window is on goes away, which the window posts as its close. One that goes in the
  middle of a close changes nothing of it. (With a libX11 before 1.7 Xlib ends the process
  in both.) Each ends the client alone: the server is a process of its own, and its
  sessions are there for the next client, nested or in a window on another display.
- SIGTERM, SIGHUP and SIGINT end the client in order, in a window too, whose terminal takes none
  of them.
- The client puts its terminal back as it ends, by those three as well. What
  ends it outright, SIGKILL, SIGQUIT or a crash, leaves that to its guard, a second process
  that terminal's `Guard` starts (its doc/guard.md has what it does): alterm's own binary
  run again as `terminal-guard`, asked for as the terminal is opened to nest in, in each
  build that nests. The terminal then has the termios and the main screen it was found with,
  no mode set, and what the crash said. An answer of the terminal's on its way by then is
  typed into the shell, as over a link: the guard reads none.
- A window, which goes with its client, has no guard, nor has Windows: nothing is said of
  either.
- A guard that ends first, or does not start, is asked for again, and nothing is said where
  another is there. A client asks for three more in its life (`guardsMost`), so what ends
  every one has none started without end. A kernel console reports its keys in full under a
  guard alone, so with another they are asked for again.
- An upgrade under a client takes no guard from it: another is of the client's own version,
  whatever file has alterm's name by then. Linux runs the binary the client is, and FreeBSD
  the file the first guard ran from, which stays in `$TMPDIR` for that.
- Where none starts, or past the last, the client goes on without one, and the strip says
  why until a key. Killed then, or where a guard comes too late, it leaves the terminal raw,
  on the alternate screen and, where it has the protocol, still sending keys in full, so
  nothing typed there is read. From another terminal `reset >/dev/pts/N </dev/pts/N 2>&1`
  puts it back.
- What alterm says as it ends it says once `Run` has given the terminal back: under a guard
  a standard error that is the terminal goes nowhere until then. Each answer the terminal
  still owes is read first, which takes the rest of a round trip. Past half a second none is
  waited for, and it is typed into the shell.
- A terminal that is gone ends the client with status 1 and `the terminal is gone`, every
  session going on, whichever tells of it first: a read or a write that failed (terminal's
  `EventError`, whose reason goes behind those words) or the signal of the hang-up (its
  `EventClosed`). That is a kill's as well, which ends a client in silence with status 0, so
  alterm looks as it ends whether its terminal is there; and it may come last of the three,
  so alterm holds it until it has said why it ended.

## History scrolled back

- A view scrolls back through the lines a core holds: rows asked for by
  `History`, each answer placed by the `Lines` its core had sent to history as
  it numbered them, so lines that arrive and heights that change meanwhile shift
  nothing. They are kept while the view shows them, a page past it each way, and
  while a selection being made or taken spans them; on the live screen they go.
- One `History` is out at a time, and none goes again until the session or the
  window changes or an answer brings lines. It asks for as many rows more as the
  window is ahead of the session's height, which may have moved them by then. A
  frame that shows rows on their way waits for them, 50 ms at most an answer, so
  neither a scroll, a zoom nor a drag of the window's edge draws blank rows.
- An answer whose rows were numbered anew since the last update, or cut in other
  columns, is of an update the server holds until that one is acknowledged: it is
  acknowledged with no frame drawn, as that would show rows gone since.
- Scrolled back, a view keeps the text it begins with on its first line, never past
  the oldest held: by `State.Lines` as output arrives, and as a height sends lines to
  history and takes them back. A new width cuts the lines into other rows, so the client asks
  where the cell went that the view began with (`Where`, `client.goes`), and the view begins with
  the row that has it. It is asked for by the numbers it had first, though many widths come behind
  one another, until the view is scrolled: so a zoom, or a drag of the window's corner, leaves the text
  where it was, and once undone the lines that were there.
- The frame waits for that answer as for history's rows, 50 ms at most, and asks for those behind it, once. One of
  lines numbered as an update still to come has them has the last one acknowledged with no frame drawn, and of lines
  numbered anew since it is asked again.
- Where the server knows of none, as of a line whose beginning history let go of, or does not say in time, the
  client looks for what the view showed (`view.Shown`): the runes drawn and where each line ends, which no width
  changes. It starts as far into the rows held as the view was and goes outward, 16,384 rows
  either way at most, the nearest place first; the screen's rows under a view a few
  lines back tell two such places apart, but where a prompt was drawn again since. Text found nowhere,
  written over or off the end of a full history, leaves the view as far into the rows as it was.
- Lines numbered anew let the rows kept and a selection go. The alternate screen,
  whose program draws every row, takes the view live, as a taller screen does that
  holds all the view showed.

## The pointer and a selection

- A window reports the pointer always, as a terminal does nested where
  `nested = "alterm"` in `[pointer]`, by whatever modes the programs of the panes shown ask for. It is that of the pane
  under it (`client.paneAt`), whose program takes it on the live screen where its modes ask and
  `pointer_modifier` is not held, and in the mode that selects by keys never. Off every pane, on a line
  or the strip, the wheel is that of the pane with the focus.
- A selection is cells of a session's lines, numbered from the first ever sent
  to history, so it holds its place as lines arrive, and while its pane is hidden. A change to a
  line it spans or the alternate screen drops it.
- Its text is taken as it is made, once the lines it spans are kept: a row that
  wraps joins the next, the erased cells after a row's last rune are cut, and a
  line feed ends each other row but the last.
- A copy is the `Terminal`'s own in both front ends, which says whether it handed it
  on: a terminal is sent none past 512 KiB, a window takes none past a request of its
  X server's, 16 MB on most, and Windows none to the primary selection it has not. The
  strip says so of one its user asked for, and nothing of one that selecting made.
- The copies kept (`client.kept`) are what the clipboard was given by a call that the terminal or the window took, a
  program's as the user's: one place notes both (`client.holdsText`), which a line's registers go by too. They are the
  client's alone, as the server would need words for them, and another client would have a password it never showed. The
  list is of them as it was opened, so none moves under the key that chooses, and one chosen goes as a paste does: into a
  text typed, a line edited or to the program.
- `Desktop` is what a window has beside its terminal, which the window's terminal
  carries for the client to find: a paste from a selection, the size of its text and
  full screen. Nested there is none: the outer terminal pastes and zooms.

- Whose a button held is its press says (`client.grabs`), and so are the drags and the release. A
  program is told those past its pane's edge at the nearest cell, so none has a button down for ever; a
  press that brings a pane the focus is no program's, nor is what follows it; and a pane that is hidden
  as one is held has its selection made as the button's release would.
- The keys and the pointer behind a press that brings the focus wait for the server, as behind any
  change: a paste of the middle button's goes to the pane it was pressed on.
- A line is held by its split's number and its place there, as other clients may change the tab meanwhile.
  Each move is a change by the shares, and one alone is out: of the drags that wait for it the last
  takes the place of those before.
- Nested with the pointer the terminal's, only what the focused pane's program asks for is reported, and
  nothing of it is another pane's.

## The mode that selects by keys

- It is one client's over a pane, left by its commands, as its session ends, and by a paste, and stays
  while the focus is another's or the pane is hidden. Its cursor is a cell of the view and the
  terminal's own is placed there, so no cell changes for it: a steady block, or on a cell
  that is selected and reversed a line under it, as a block there shows the cell as one that is not.
- The view holds its lines (`view.Screen.Held`): those it shows of the screen are kept as
  they were beside history's, and an update is applied and acknowledged with a frame that
  changes the strip alone. A view that went on with its program would move the text under a
  cursor on its way to it. A line out of view is let go of and read again as it is then,
  but one that a selection of 4,096 lines or fewer spans, which is copied as it was shown.
  A view shorter than its screen goes down it to the last line, and the screen's lines above
  it are then kept too, taken anew with each update, as history's are kept joined to them.
- A motion (`view.Motion`) is a function over the rows kept that says which row it lacks
  where a line or a run of blanks goes on past them. The client asks for that row and more,
  the more the further off, and the motion is done as they come: 16,384 rows off at most,
  and after 50 ms as far as those there tell. A page each way is kept for the next motion,
  so few of them ask.
- A key pressed as a motion, a copy or a search is under way waits for it, 1,024 at most:
  keys typed ahead do what each would have had the one before been waited for. A search may
  be long, so the key that drops and the one that leaves end it at once.
- What is selected is the pointer's selection, its cells, its text and its copy the same
  code, its far end the mode's cursor. The line or word it begins with is whole before the
  cursor goes on from there.
- A text is taken a line after another as they come, 4,096 rows an answer, and no more of
  them kept as cells than the view wants. One past 16 MiB, more than any terminal or window
  takes, is left there, and the strip says it was not copied.
- On a new size the view begins with the text it did, placed as a view scrolled back is,
  or above it where there are not as many lines under it, and its cursor stays as many
  rows from it: the size undone, both are where they were.
- A search's answer (`Found`) is by its number, and one ended since is dropped. On a line of
  an update still to come it waits for that; on a line history let go of since it is none
  back, and forth is asked for again from the cursor; of lines numbered anew, it is asked
  for again as the update that says so comes. The view reads its lines anew for a match,
  which is of the lines as they are.

## vi's commands

- Package `edit` is a text and vi's commands on it, and knows of no key, no screen and no shell. A client has one
  `Editor` for [the lines it edits](#a-shells-line).
- `Text` is lines; `Buffer` a text, the changes made to it, undone and done again in vi's groups, and the bytes it holds at
  most; `View` a cursor on a buffer, in a mode; `Editor` what a user's views share: the registers, the last edit, that the
  dot does again, and the last find. So one line is a buffer as any other is.
- A command comes as its number and a character that it waits for as a text. `View.Place` says where the next key is to be
  looked for: at a text typed, among the commands, behind an operator, in visual mode, or as a character.
- An edit is kept as it was asked for (`act`), with its motion, its count and what was typed, so the dot asks it again.
- It is as Neovim is by itself, whose `Y` goes to the line's end and whose `dd` keeps the column, but for:
  - a line begun by `o` has no indent, and erasing goes on past where typing began;
  - an operator that finds nothing does not move the cursor;
  - `%` and the brackets' objects count a bracket between quotes as any other;
  - a line of nothing deleted leaves the registers as they are.
- Not in it: marks, macros, searches, ex commands, visual mode by block, shifts and filters, sentences, paragraphs and tags,
  and `Ctrl+A`.
- `edit.Cell` says which runes are one character, for the texts that alterm writes itself too, and `edit.Char` the same
  of a text that is edited, in which what no terminal draws is one by itself and is shown by its number (`edit.Shown`).

## A shell's marks

- What a command of the marks' looks for it asks of the server, one `Mark` behind another, each from where the
  one before was found (`client.look`): 45 us each, and three to seven for a command and what it printed. Nothing
  waits for it but what is typed behind, and that as behind a motion, 50 ms at most.
- What failed is asked for as such (`core.MarkFailed`): the server passes over the ends of commands that did not,
  and over the status that bash and zsh print again on an empty line, or 130 on one left by Ctrl+C, 40,000 of
  them in 0.3 ms. A command is then that of the last output (`C`) ahead of its end (`client.commandOf`), but where
  the two tell of other times: a clear that failed takes its own output's mark, and the one before that is
  another's.
- Where the lines are numbered anew under a look, or a mark is on a line of an update still to come, it begins
  again behind that update, from the view as a new width has it.
- A command's line is asked for by the number its output's mark has (`client.asksLine`), a `Fetch` behind the marks, and
  handed on as it is; the strip shows it with nothing in it that a terminal acts on. In the mode the cells are selected
  that hold it, where it is of one line (`view.Along`), else all there are up to the output, and as long as they are the
  ones selected their text is that line (`selection.said`). With none said it is what the cells hold.
- A text is handed to the clipboard by a selection that no frame shows (`unshown`), so it is taken as any is: its
  lines as they come, 4,096 an answer, and none kept. The one there was is back behind it, or as another command
  comes first, some 50 ms on: nothing is copied then, and the strip says so.
- With `prompt_failed` set the commands that failed on the lines a pane shows are asked for behind the frame that
  shows them (`client.asksFailed`): each failed end there in turn and the first behind, whose prompt may be among
  them, and two marks more for each. What is known stays so for lines above, whatever comes: a page beside asks
  for its own lines alone, and the screen's are asked for again as a command ends there. A prompt written on, lines
  numbered anew and the other screen are known no more.

## A shell's line

`client/line.go` has the line at a shell's prompt where `edit = "vi"`: whose the keys are, what the shell has of it, and
what it was asked.

### Whose the keys are

- The client's (`ours`): no byte of it goes out, so a key is as fast as one of the mode that selects, and as fast
  over ssh. It is so where the shell said that a line begins (`OSC 133 ; E`,
  [core.md](core.md#the-line-of-a-shells-editor)), its last mark is the prompt's, it is on the main screen and bracketed
  paste is on, which bash, zsh and fish turn on as their editor begins to read. What runs behind a `C` never is: `read
  -s`, `read -e`, `vared`, a Python, a shell within the shell.
- Lent (`lent`) as it completes, up to the next key that types, and given (`given`) as it searches or a chord with no
  command here opens what it likes, up to Escape.
- Nobody's (`nobodys`) behind Enter and as a command runs: each key goes as anywhere.
- Nobody's while the tab is synced (`line.shared`), and nothing is asked: a line edited here would reach the other panes
  with Enter alone, as a word that a shell without doc/shell.md's lines runs. As the tree says that it is, the shell is
  handed what is here (`client.sharesLines`), and as it is no more the line begins as one does behind an attach.
- fish 4 takes bracketed paste back for a moment as it runs what a key is bound to: a key that comes then waits for it,
  100 ms at most.
- Another client's at the same prompt, where no key is pressed here: the shell is asked nothing, as a question ends a search
  there. A line with nothing in it lies where the shell's cursor is, any other shows as the shell has it, and the next key
  waits until the shell has said what that is (`line.astray`).
- Over with the shell's, whoever entered that, where it is the shell's alone (`line.theirs`): one that the focus left behind,
  or that a client found as it came. One of this client's whose place another's took is back at the next prompt (`line.own`).

### How it is handed over

- To the shell (`client.handsOver`): `F11` empties its line, a paste of `: 12 27 git%20commit...`, the cursor in
  characters, the length and the line as one word of letters, digits, `_./-` and `%XX`, and `F12`, by which the shell
  makes its line of that and says what it has. The key that asked for it goes behind, in the same write. So no byte of a
  line ends a paste or is a key, and no shell drops or escapes one, as fish does a tab.
- Those words of alterm's, the questions among them, go as what a script types does (`wire.Typed`), to the one pane, though
  the tab was synced a moment before this client is told. What a key asks of the shell goes as any key.
- From the shell: `F9` or `F10`, in turn, which it answers by 0 or 1. An answer counts by the number asked last. The server
  types none while the terminal gives whole lines: a client hears late that a line was entered, and what it asks then would
  show among what the command prints.
- A lost byte shows: of the text the length does not fit, the shell's line stays empty and Enter runs nothing; of `F12`
  what is entered is `: 12 27 git%20commit...`, which does nothing in any of the three. The shell's word is held to what
  was sent, the strip says where they differ, and undo has the line.
- As soon as the line here is another than the shell has its own is emptied, so that no more of it is drawn beneath.
- `ctrl_c` goes once the shell has the line, or as a command or a line begins there first: sent with it the system
  lets go of both. bash and fish may see to it with the next key alone, or let go of it as they run a function, so the
  question goes 100 ms on, and it once more where the line is there still. What is typed meanwhile waits for the next
  line, until its prompt is drawn: bash says that it begins ahead of that, and fish says of none, so there the answer
  is where it begins.
- A search of bash's or zsh's ends with a question. fzf takes none, and takes Escape with a key right behind it for
  another key: where the program asks for the pointer, or nothing answers in 150 ms, Escape goes alone and the question
  as fzf is gone.
- A shell that answers nothing for 2 s has its own keys from there on, and is asked again as each line begins.

### Where it lies

- The text is laid over the frame's cells (`view.Edited`), as an idle cursor is, and those are put back as the next
  frame begins: a frame without one pays for a test. It begins at the last `B`, asked for (`Mark`) with each update that
  comes meanwhile, which the frame waits for, 45 us. Where the shell has what it is known to and its cursor is elsewhere
  the line lies as much further: a job wrote over the prompt, or it goes on at a `>`.
- What the shell draws behind its end goes, a suggestion or a prompt at the right that the text meets: what is shown
  there is no part of what is sent. A live view goes down past the screen's last row for a line that has more rows.
- Handed over it stays for as long as the shell's own takes to be there, 150 ms at most.

### What any program may print

Marks, a line that begins, answers: a client cannot tell who did.

- A line begins empty, whoever says so, and only the answer to a question that is out is taken, in the shell's name.
- What came from elsewhere, an answer, a paste, a register put, is unseen until a frame that holds it is flushed
  (`line.unseen`), and of a line larger than the pane the rows that were not shown. No key that may enter the line does
  with any unseen as it was pressed, one that waited among them: the view goes there, and the next one may. What its
  user typed is none.
- A prompt, a command or an answer that came by itself while a line is edited leaves the text (`line.moved`), and the
  first key that would enter it does not. Else a program that prints a prompt as `echo rm x` is typed would have `rm x`
  entered. So it is with an answer that does not hold, ahead of the cursor, what was typed to the shell before it.
- Enter goes only for a key pressed. So a program that prints all of a shell's marks has what its user typed, saw and
  entered.
- Where the terminal [shows nothing of what is typed](server.md#what-is-typed-and-not-shown) no line is edited: one begun
  is put away, and every key goes on as it was pressed (`client.hides`). An update may be behind that, so the first
  key of each line, with those behind it, waits for the pane's facts (`client.looksFirst`), a round trip to the server,
  and nothing of a password is kept nor on a frame. With no answer in 2 s the keys are the program's.
- It may have a line edited where a program that printed those marks reads by each key, as fish's `read -s` does: there
  the terminal says nothing.

## The window's size, and its text's

- No key is the window's own: it opens with its paste's and full screen's chords
  off and no range to zoom in, and `SetCell`, `SetFullscreen` and `Paste` are called
  by commands bound as any other is.
- `maximized` asks the window's manager for that ahead of its map, and `Open` returns once
  the size it gives has held for 100 ms, or after a second: a session's program starts at
  that size. Under a slower manager it is told the size as it comes, though that be while
  the server is asked for the session.
- Hack is outlines since terminal v0.43.0, drawn for the cell of each size: its strokes
  on whole pixels, its edges in shades. No size is another stretched. A cell is half as
  wide as its line is tall, and the window is asked for odd lines too
  (`window.Config.OddLines`): one of 17 pixels has the cell of 16, 8 wide, with a row
  more between lines.
- The zoom steps through every even size from 8 to 96, `config.TextSizes`, which a test
  holds to the font: every size a window takes whose cell is twice as tall as wide.
  `text_size` opens it at any from 7 to 96; a step from an odd one lands on the next
  even one, and `zoom_reset` goes back to it. Under 12 an odd line has the cell of the even one above it, 5 wide by 9.
- The steps are the display's own pixels, which a line is `Density` times its size of. The scale of a
  Windows display is in that, and on Wayland that of the screen the window is on, and the window takes 96 times it:
  at 150 % one that opens at 24 is 36 pixels a line, and the steps go on from 96 to 144. On X11 it is 1.
- The font holds no wide rune. Signs and letters of one column that Hack lacks are in
  it from DejaVu Sans Mono, and a rune in neither is drawn by the first face of
  `fallback` in `[fonts]` that has it, then by one of the system's (font's `system.Later`), asked at the
  cell's size, or is ▯. A frame reads no file: the first rune whose face is not at hand is ▯ in it, and a
  goroutine finds the face, reads its file through and has the window ask again (`AskAgain`).
- Each file is mapped, and those the settings name are opened beside the window: the one a path
  spells whole, else the one before its last `#`, or a family's by its name, for which the system's fonts are
  searched. The first that does not open is said on the strip, why and then its name, number and all, and
  the window opens all the same, since a setting is mended in a terminal: what is no file, a pipe or a
  device, is not read at all.
- The window's grid follows as one `EventResize`, for a zoom as for a drag's step: the
  client gives each session one `Resize`, and a program that fills the screen is told
  its new size once. The pointer is over another cell then, which its next move tells.
- The window's manager resizes it by the cell a zoom left, so an edge dragged stops at
  whole cells at any size, with nothing around the grid.
- `fullscreen` asks for the state the window does not say it is in, on X11 its
  manager's word and on Wayland the compositor's: pressed again before that answered it asks for the same.

### On Wayland

Which of the two a window is on is terminal's to choose, and nothing here goes by it: a compositor where one is, or
what `TERMINAL_WINDOW` names, `x11` or `wayland` (terminal's doc/window.md). What a client meets there alone:

- A screen's scale that is no whole number, as Hyprland's 1.6: the cells are whole pixels of the screen, with none
  stretched, and what they leave of the window is under a cell and the few pixels that a scale's step is.
- As the window comes to a screen of another scale its cell and its grid follow, a resize as any other.
- The app id is the class, `alterm`, by which a desktop has the window and `alterm.desktop` be one, and sway's
  `[app_id="alterm"]` and Hyprland's `match = { class = "alterm" }` find it.
- Without the keyboard's focus nothing is told of a selection, so a paste asked for then brings nothing and a program
  is told of none, as [it is not](#what-a-program-sets-beside-its-screen) in any window; a copy waits for the focus.
- A selection is taken by a key or a button of the compositor's own: two copies behind one key are one with the second
  text, which a clipboard's history may have the first of.
- The tests of windows run on both, on Xvfb and on a sway with no screen of a machine's (`onEach`), each where it is
  installed.

## What a program sets beside its screen

A state counts it and a `Fetch` brings it.

- A selection a program sets, in any session there is, goes to the terminal as the user's do. The
  tree counts those of each (`wire.Pane.Copies`), and an update those of a pane shown. As that moves
  past the count the client first knew, it asks for both selections and hands on each put at a
  count past the last it took: once, and never one set before it started.
- It goes behind a frame, and the next is asked for behind that frame, so a program
  that sets them without end is held to what the terminal takes: the client held 26 MB
  at most as one set 400 KB at a time.
- A program's question for a selection (`Asked`) is answered by the window's: `Desktop.AskSelection`, whose text comes
  by a channel of its own and is no paste, at once where the selection is empty, and never where its owner says nothing
  for a second or it is past 1 MiB, which closes that. Those asked for are answered in their order (`client.pull`), and
  so is a register of the system's that [a line](#a-shells-line) puts. Where the client refuses it answers nothing at
  once, and asks the system for nothing.
- One the terminal took marks the session's tab in the frame after, until the user, or
  another session's program, copies to that selection. A copy made by another program
  of the desktop is not seen.
- The settings' `program_copy` off, none is asked for.
- A cell's link is in its extras. A client keeps a screen's (`ApplyExtras`) only
  while a row of it may hold one, a bit a row saying which, and those of the history
  it keeps: a session with no link costs an update a test of two lengths.
- The link under the pointer is found as each frame is drawn, so it is the one there
  as the screen moves under a pointer at rest; a key, the focus lost or the pointer
  leaving the window takes it away until that moves over it again. Its URI is asked for
  once, and it is shown once that is here: a link the session holds no more is not.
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
- The window's own colors, the settings' `[colors]`, are such colors too (`view.View.Own`):
  under the session's for its cells, and alone for the strip, a list and what is blank past
  the screen, as none of these is any program's. Only those that differ from what the window
  draws by itself are, so with none set there is nothing to pay for either. The background
  is what the window opens in as well.
- The window's pixels past its last cell are of the ground beside them (`view.View.Rim`): of a pane that is alone in the
  frame what a cell of it with nothing written has, its program's background, the focus's `ground` or the window's own,
  and its foreground where the screen is reversed; with more panes the window's own. As it is another it is
  told ahead of the frame (`SetBackdrop`), which takes it along.
- What is selected has a style of its own (`View.Marked`) with true color alone. In fewer it would be the nearest of a
  palette that is not alterm's, so there the cell's own two colors are swapped, which differ by themselves.
- What a program that asks is told of the colors it did not set the client says by `Colors` (`client.tellColors`),
  as it starts, ahead of its first `Attach`, and as one is another: with the settings read again, and with the
  cursor's as the program with the focus asks for another shape, but not for the mode's cursor nor for a window
  without the focus, which are alterm's. A window tells the settings' eighteen and leaves the palette past them,
  where it draws xterm's, unsaid.
- Nested they are the terminal's own eighteen (`Terminal.AskColors`), asked for as the client starts and as the settings
  are read, and by terminal again where the terminal tells of a change: a round trip, which no frame waits for, so one
  that never answers, and a program that asks ahead of it, has xterm's. The cursor's is the settings', which is not asked.
- A screen its program reversed (DECSCNM), as terminfo's `flash` does for 100 ms where
  bash, vim or less is set to a visual bell, is drawn in the colors xterm draws one in:
  the terminal's own foreground and background change places, as the palette's 0 and 7
  do and its 8 and 15; any other index stays, and so does every RGB color. A color the
  program set goes with its place. No cell names the terminal's background as its
  text's color, so one in either of the terminal's own has its two colors swapped and
  is reversed.
- The history of a session scrolled back is reversed with its screen; the strip, a list
  and the cells past the screen are not, and what is selected is reversed over it.
  xterm, its selection's color left out of the swap, also draws a cell that SGR 7
  reverses over a background of its own in none of that color: here it keeps it.
- What is asked of a session the server let go of meanwhile, its program ended, is
  refused, and the strip says nothing of it: only a refusal by a number of the client's is the user's.
- A cluster is a number in a cell, and the terminal draws it by the runes that number is
  named (`SetCluster`). As `Clusters` moves past the names a session's screen has, the
  frame asks for the rest and waits, 50 ms at most; a selection reads them. Sessions
  number alike: one shown alone has its own numbers, and of several one does, the others' clusters
  taking numbers from the last down, by their runes (`client.rename`), written as their cells are
  copied. As another is shown each number is named as it has it, or nothing.
- The texts alterm writes itself, a tab's title, a list, a message and a text typed, are
  laid in cells as a core lays them, and their clusters take the numbers past
  `core.ClusterMost`, which no session's has: one each as long as the strip or the list
  shows it, named nothing after. A terminal has 1,024 of them; a cluster past those is
  its first rune.
- A frame of a session that has sent an extra goes with its plane (`FlushExtras`): each
  row's extras as the view shows the row, history's among them. The terminal draws an
  underline in its color, in the window too.
- What a program conceals is drawn blank on its ground (`Pane.conceals`), by a bit of its extra that the plane handed to
  the terminal has no more: a copy and a search have the text. A row that changed and holds extras is looked through for
  it, some 600 instructions at 240 columns, and one that holds none is not.
- An underline's color by index is read as a cell's is, turned on a reversed screen and in
  the color its program set: with the cells of each row drawn, where a program set colors
  or reversed its screen, so no other session's frame is looked at for it.
- Nested, a link's URI is asked for as an update or history brings its cells, once, and
  named to the terminal (`SetLink`), which shows the link itself, by numbers taken as the clusters'
  are. A window is named none: its links are alterm's.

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
- A cursor that blinks wakes the window's client: 2.5 ms of CPU a second, a 400th
  of a core, for the 15 s after it last moved, then nothing. A steady one adds
  nothing. Nested, the terminal blinks it: a program asking for one cost the client
  1.0 ms once, as printing a character in its place did, and neither woke it after.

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

On terminal v0.33.0, with the zoom and a view that keeps its text on a new width,
against the build before them on v0.31.0. The frames that moved the cursor outside
their own update, of those a terminal that takes every byte at once was sent, five
rounds in turn (scratch's `render-eval/cursorout.py`):

```
                                before       after     control
typing, a key every 25 ms     0 of 300    0 of 300    0 of 300
ls -la of a long directory    24 of 83     0 of 78    28 of 86
a dot a write, 3000 of them 136 of 153    0 of 143  146 of 167
```

`bench`'s rows, eight rounds, sixteen of plain, two of them idle, pinned, and the
window at 1920x1080 on Xvfb, where the X server copies what the CPU drew, six rounds
of `alterm-eval/window.py`; medians, in which benchstat finds no change in a row both
have (p ≥ 0.08):

```
                                       before     after   control
plain, MB/s in                           91.9      92.0      90.9
       frames/s                           153       166       163
styled, MB/s in                          74.5      72.2      79.2
       frames/s                           145       148       144
scroll, MB/s in                          18.1      18.2      18.2
       frames/s                           179       233       217
frames, MB/s in                           101      98.8      99.0
       frames/s                          59.7      59.2      58.5
a key to the screen, ms                  1.08      1.10      1.10
nested at rest, wakeups/s                   0         0         0

a log as fast as read, frames/s           177       173       179
       client, % of a core                 64        63        64
       X server, % of a core               36        36        35
a line every 16 ms, frames/s               62        62        62
       client, % of a core                 17        17        17
       X server, % of a core               17        17        17
the window at rest, wakeups/s              30         0        30
       client, us of CPU a second        1583         0      1830
a zoom step, key to the new grid, ms        -        22         -
```

- A window at rest costs what a nested client does: nothing.
- A zoom step is timed from its key to a program's screen painted at its new size, 90 %
  within 32 ms.
- `alterm-eval/window.py <out> <checkout> <ref>...` measures the same on a desktop with
  a GPU, which draws the cells itself from v0.32.0 on.
- `BenchmarkFrame`, twenty-four rounds, pinned: the least of every row within 2.6 % of
  the build before, the control within 2.7, and benchstat finds no change (p ≥ 0.28);
  2,970 instructions for a one-row frame, 2,940 before, and no allocation.
- To find a view's text again took the client 0.12 to 0.18 ms, 45 to 9,000 lines back in
  10,000 of `ls -la`, from 160 columns to 80 and back, in one or two answers.

On terminal v0.33.1, which stores an SGR's colors with no bounds check, and with a
reversed screen, against the build before them on v0.33.0: `bench`'s rows, that
build, a copy of it, it on v0.33.1 alone and this one in turn eight rounds, two of
them idle, pinned; medians. A frame's CPU is the client's share of its core over the
frames a second:

```
                                before   control   v0.33.1      this
plain, MB/s in                    99.9       100       107       101
       client, us a frame          253       260       269       256
styled, MB/s in                   89.6      85.5      90.8      88.7
       client, us a frame          312       320       311       290
scroll, MB/s in                   20.5      22.0      20.9      21.2
       client, us a frame          207       213       214       204
frames, MB/s in                    106       107       106       106
       frames/s                   64.4      59.8      63.5      62.5
       client, us a frame         1669      1734      1517      1453
a key to the screen, ms           0.92      0.91      0.92      0.93
idle, wakeups/s                      0         0         0         0
```

- A truecolor frame that changes every cell costs the client 1.52 ms of CPU on v0.33.1
  for 1.67 before it, the control 1.73 (p = 0.005), and 1.59 for 1.70 in eight rounds
  before those. The server, at 95 % of its core, bounds the frames a second, so
  neither they nor a key's way change.
- `BenchmarkFrame` and `BenchmarkFeed`, fourteen rounds: benchstat finds no change in
  any row, and no frame allocates. The instructions a frame, where the control's lie
  within 0.5 % of a one-row frame's and 0.1 % of a whole one's:

```
                               before      this
one row                         2,947     2,944
every row                      52,627    52,570
one row, every row composed    28,129    28,066
one row, a selection            5,576     5,567
one row, scrolled back         30,565    30,256
one row, a link                 5,921     5,945
every row, a link             167,200   167,159
one row, colors set            13,887    13,887
every row, colors set         760,148   759,848
one row, reversed                   -    15,315
every row, reversed                 -   853,445
```

- A reversed screen costs a little more than colors its program set, 0.75 us a frame of
  one row for 0.67 and 42 for 37 of every row, the least of fourteen rounds; the
  frames that turn it and put it back draw every row.

A key of the mode that selects, written to the terminal alterm is nested in, to the read
that brings the frame with its cursor moved: 240x66, 10,000 lines of history, three runs
of 60 to 150 keys each, ms:

```
                                  p50    p90
a cell, a word, a line           0.38   0.50
a line past the view's edge      0.41   0.53
a page back                      0.41   0.75
the newest line                  0.56   0.77
history's oldest line            1.03   1.50
a key bash echoes, for scale     0.62   0.87
```

- A motion ends in the client, but where it needs rows the session has: a page each way is
  kept, and history's top asks for its own.

With the mode off, against the build before it and a copy of that: instructions a frame of
`BenchmarkFrame`, and `bench`'s rows, medians of ten rounds in turn:

```
                              before      copy      this
one row                        2,962     2,952     2,992
every row                     52,559    52,581    52,716
one row, a selection           5,554     5,586     5,748
one row, scrolled back        30,236    30,279    30,541
every row, in the mode             -         -    29,456

plain, MB/s                     94.3       105       101
styled                          92.5      91.3      96.4
scroll                          22.9      23.8      23.1
frames                           111       123       115
a key to the screen, ms         0.71      0.68      0.60
```

- The tests for the mode are 30 to 300 instructions a frame, which no clock here tells from
  the copy's spread; `bench` tells none of its rows apart either, p ≥ 0.14, and no frame
  allocates. In the mode an update draws no row.

Clusters and the plane, against the build before them on the same terminal and a copy of
that: instructions a frame of `BenchmarkFrame` under callgrind, 2,200 frames less 200:

```
                              before      copy      this
one row                        3,011     3,018     3,080
every row                     52,685    52,610    52,812
one row, scrolled back        30,517    30,570    30,608
one row, a link                5,948     6,018     8,575
every row, a link            167,456   167,407   170,016
```

- An update's state is four bytes longer, the clusters' count, and a frame tests whether
  its session's names and plane are the terminal's: 50 instructions, and 18 more in the
  test terminal's own.
- A session that has sent an extra pays 2,600 a frame for its plane's rows and, nested,
  for the links in the rows an update brings, each asked for once.

On terminal v0.37.0, with an underline's index read by its session's palette and a title's
clusters numbered, against the build before them on v0.36.0 and a copy of that:
instructions a frame of `BenchmarkFrame` under callgrind, a long run less a short one:

```
                                  before      copy      this
one row                            3,122     3,137     3,057
every row                         52,732    52,797    52,776
one row, scrolled back            30,564    30,671    30,677
one row, a link                    8,680     8,623     8,642
every row, a link                170,059   170,303   170,496
one row, colors set               14,076    14,045    13,976
every row, colors set            760,334   760,086   760,013
one row, underlines by index       9,275     9,264    12,920
every row, underlines by index   365,538   365,396   574,671
```

- A frame with neither pays for neither: the other rows lie within the copy's spread, 0.4 %.
  An index is looked for in each row drawn that holds extras, in a session whose program set
  colors or reversed its screen alone: 15 instructions a cell where the row has one.
- In time, sixteen rounds, benchstat finds no change in them (p ≥ 0.1) but in one row with
  a link, 2.5 % slower at p = 0.03, which 25 rounds more put between the build before and
  its copy.
- Clusters are looked for as the strip or a list is drawn again: 0.3 us more a strip of
  three titles of 24 letters.

`bench`'s rows, those three in turn, eight rounds of 64 MiB and two idle, pinned; medians,
in which benchstat finds no change (p ≥ 0.2):

```
                               before      copy      this
plain, MB/s in                    107       103       112
       frames/s                   343       372       323
styled, MB/s in                    98      95.7        95
       frames/s                   121       112       180
scroll, MB/s in                  20.5      20.6        21
       frames/s                   311       292       279
frames, MB/s in                   120       117       119
       frames/s                  54.8        49      52.4
a key to the screen, ms          0.95     0.965     0.925
idle, wakeups/s                     0         0         0
```

The window's own colors and a strip with no row of its own, on terminal v0.39.1, against
the build before them on v0.38.4 and a copy of that: instructions a frame of
`BenchmarkFrame` under callgrind, and medians of 24 rounds in turn on one core:

```
                                      instructions                  ns/op
                                 before    copy     this   before    copy    this
one row                           3,066   3,092    3,101      304     319     300
every row                        52,647  52,787   52,837   12,710  12,680  12,280
every row, in the mode           29,508  29,480   30,547    8,569   9,096   8,592
one row, the settings' colors         -       -   14,085        -       -     775
every row, the settings' colors       -       -  760,436        -       -  43,760
```

- With no color set benchstat finds no change in any row both builds have (p ≥ 0.13), and no
  frame allocates. Set, they cost what a program's do, 2 ns a cell of each row drawn.
- In the mode the lines its view holds are looked over at each update: 1,000 instructions.

The guard: a nested client from its exec to its first whole frame, its server and session
there already, without the guard, a copy of that build and with it, medians in ms by
lixenwraith/scratch's `alterm-eval/start`; and the memory the guard holds, in MB. Linux in
400 rounds in turn, of those whose frame the terminal took at once, and FreeBSD 15.1 in
qemu, emulated, in 100:

```
                              without    copy    with    resident    its own
Linux, make nested                3.4     3.4     4.1         3.8        1.0
       make release               4.6     4.5     5.2         6.6        1.3
FreeBSD, make nested               57      58      77         5.3          -
         make release             108     108     127         9.0          -
```

- Half the starts of every build have their first frame 4 ms later, tried again as the
  terminal had yet to answer.
- On FreeBSD the guard runs from a link in `$TMPDIR`, or from a copy where that is another
  file system, which has the start take 148 ms or 208. A copy holds as much as alterm's file,
  4.3 MB or 5.2, and a link nothing until another file takes that one's place. Either is there
  as long as the terminal is the client's, and is left there only by a client killed with no
  guard beside it.
- `BenchmarkFrame` against the build before (v0.21.0) and a copy of it, twenty rounds:
  benchstat finds no change in any row (p ≥ 0.12), and no frame allocates.

`bench`'s rows with the guard, without it and with a copy of that are in
[bench.md](bench.md#the-client-under-its-guard): none is slower for it.

The strip's pieces, with nothing set, against the build before them and a copy of that: a
frame's instructions under callgrind, a long run less a short one, and the least of forty rounds
in turn on one core. The strip alone is `BenchmarkStrip`'s:

```
                                      instructions                  ns/op
                                 before    copy     this   before    copy    this
one row                           3,137   3,079    3,108      283     284     285
every row                        52,856  52,912   52,818   11,545  11,572  11,726
one row, every row composed      28,416  28,382   28,296    3,972   3,957   4,070
one row, a selection              5,861   5,822    5,822      412     414     422
one row, scrolled back           30,603  30,635   30,572    3,933   3,994   3,970
every row, in the mode           30,526  30,555   30,666    8,020   8,004   7,998
the strip alone, a title set      7,898   7,934   11,995      490     499     766
the strip alone, a command's line     -       -   46,323        -       -   3,037
```

- The rank test of Mann and Whitney finds no change in any row of `BenchmarkFrame` (p ≥ 0.2), and
  no frame of its allocates. A title's texts are put together as it is set, in 5 allocations.
- A command's line is one of four on the strip beside a clock. To read it takes a goroutine of its
  own 8 us and 28 KB, for the core it is fed to.

A nested client at 240x66 with an idle session, over a minute: the times its loop wakes for what
is due and for what runs print, and a second the times its threads sleep and its CPU in ms:

```
                                   due   printed    sleeps       CPU
nothing set, the build before        0         0         0         0
nothing set                          0         0         0         0
a clock by the minute                1         0       0.1      0.01
a clock by the second               60         0      11.7      0.36
a command each second               60        60      26.0      0.90
four commands each second           60       240      54.9      2.12
one that never ends                 60         5       8.6      0.22
one that prints without end         60        11      13.3      0.27
one that prints nothing             60        60      21.9      0.80
one that is no file                 60        60      18.8      0.61
```

The settings read again, programs on keys and chords nested, against the build before them and a
copy of that. `BenchmarkFrame`'s instructions under callgrind, a long run less a short one, and the
least of 24 rounds in turn, where medians part by a half on this VM; what the client does of a key
typed at the program, from the terminal's event to the message for the server, the least of twelve;
and `bench`'s row for a key, medians of six rounds in turn:

```
                                      instructions                  ns/op
                                 before    copy     this   before    copy    this
one row                           3,102   3,101    3,092      292     293     294
every row                        52,775  52,842   52,838   12,237  12,205  12,242
one row, every row composed      28,366  28,297   28,339    4,262   4,268   4,272
one row, a selection              5,840   5,841    5,832      438     437     438
one row, scrolled back           30,601  30,626   30,599    4,158   4,166   4,151
every row, in the mode           30,729  30,733   30,716    8,457   8,435   8,425

                                 before    copy     this     this, chords nested
a key in the client, ns             297       -       85      195
a key to the screen, ms            0.88    0.88        -     0.88
```

- No frame does more than it did, and none allocates.
- A key is looked up among the commands' only where one may be bound to it: behind the prefix, with
  none set, or scrolled back, and among the chords where those count.

Groups, tabs and panes, against the build before them and a copy of that: `BenchmarkFrame`'s
instructions under callgrind, a long run less a short one, and medians of 24 rounds in turn on one
core; and `bench`'s rows on 64 MiB, medians of seven rounds in turn, a key's of fourteen:

```
                                      instructions                  ns/op
                                 before    copy     this   before    copy    this
one row                           3,061   3,080    3,018      330     332     332
every row                        52,834  52,850   52,761   12,158  12,161  12,058
one row, a selection              5,804   5,895    5,915      440     439     436
one row, scrolled back           30,574  30,605   30,246    4,414   4,393   4,396
one row, a link                   8,772   8,703    7,938      635     635     578
every row, in the mode           30,717  30,653   30,810    8,352   8,388   8,374
one row, of one of four panes         -       -    3,438        -       -     198
every row, of one of four panes       -       -   19,115        -       -   2,175

                                 before    copy     this
plain, MB/s in                      132     138      134
styled, MB/s in                     113     113      110
a key to the screen, ms            0.52    0.50     0.50
```

- With one pane no row is slower than the copy's spread, and no frame allocates.
- Of four panes with one writing its cells alone are drawn: a row of it takes 40 % less time than one of
  the screen's width, and all of it less than a fifth of the screen's.
- A link's rows are found by their plane's bits, and no more by a look at each.

The pointer over every pane, against the build before it: 3,110 instructions for a one-row frame, 3,060
before and 3,101 a copy of that, and 422 ns for 422, the median of eight builds of each whose functions
the linker laid in orders of their own.

The settings read through lixenwraith/config, against the build before it and a copy of that: a nested
client from its exec to the first frame with its strip, medians of 40 to 110 rounds in turn, its server
there already but where it says otherwise; and the reading alone:

```
                                          ms                 us
                                 before    copy    this   before    this
a file of 14 keys                  6.86    6.78    7.23      120     300
a file of every key                6.96    6.86    7.59      260     640
14 keys, and the server started   15.20   15.25   16.44        -       -
```

- Two thirds of the reading is config's: its paths registered, and each value copied as it is taken.
- The binary is 7.37 MB for 6.57.

On config v0.10.1 and toml v0.17.0, against the build before on v0.8.1 and v0.13.0 and a copy of that: the same start,
nested, medians of 700 rounds in turn, and the reading alone:

```
                                          ms                 us
                                 before    copy    this   before    this
a file of 14 keys                  6.60    6.74    6.28      810     220
a file of every key                7.80    8.04    7.16     1940     870
```

- So the reading is what it was before config, or less. The binary is 8.69 MB for 8.77, and nested alone 6.87 for 6.96.
- A path of each list's own type, by config's marks for one key as a list of one and a table laid over its defaults,
  reads 14 keys in 420 us for 220: `config.loose` stays.
- 46,000 files, those of the tests and of the documents, `some`'s and as many with a part changed, read, refuse by key and
  line, and are brought up to date as before.

The cursor's settings and the panes', on terminal v0.43.0, against the build before them and a copy of that:
`BenchmarkFrame`, medians in ns of 14 to 16 rounds in turn, where the copy's lie up to 3.4 % from the build's,
and of the first two rows over eight layouts of the linker's, five rounds each, where this one is 1 % slower:

```
                                       before      copy      this
one row                                   362       362       366
one row, of one of four panes             256       256       259
every row                               14552     14386     14441
every row, of one of four panes          2572      2578      2602
one row, of another of four panes           -         -       255
every row, of another of four panes         -         -      2552
one row, dimmed, of another                 -         -       347
every row, dimmed, of another               -         -      4948
```

- With none of it set a one-row frame's `draw` is 1,439 instructions for 1,414: whether any is set, and what
  lies over the last frame.
- The lines are drawn as the focus moves or a tab is laid, and by no other frame. A focus's move draws all four
  panes: 27.0 us for 24.8 with none of it set, and 29 with a heavy line and a wedge. Nested at 128x38 it is 642
  bytes, 670 with a mark, and of blocks 553.
- A pane dimmed costs 0.6 ns a cell of the rows an update marks, 3,808 cells in the last row.
- A window whose cursor blinks takes 0.7 to 1.4 ms of CPU a second for its 15 s, the build before 0.9 to 1.1,
  three windows of each at once; then neither wakes. With `blink_rest = 0` it goes on taking that.

A page scrolled back through 4,000 commands of two lines each at 240x66, one in five of them failed, nested on a
terminal that takes every byte at once, from its key to the page and to the last ground on it, ms, 230 pages each,
the build that asked for each end of a command (v0.38.0) and the one that asks for those that failed in turn:

```
                                      before                        this
                               the page    its grounds     the page    its grounds
                              p50   p90     p50   p90     p50   p90     p50   p90
prompt_failed unset          0.67  1.29       -     -    0.67  1.23       -     -
prompt_failed set            0.71  1.54    3.17  4.97    0.72  1.50    1.96  3.35
```

- No frame waits for the grounds. `failed_prev` to the first of 40,000 commands takes 2.0 ms from its key, for 2.1 s
  and 21 presses before.

With a shell's marks shown and nothing of it set, against the build before (v0.36.0) and a copy of that:
`BenchmarkFrame`, ns, the median of thirty layouts of the linker's, three rounds each, and callgrind's
instructions a frame:

```
                                       ns/op                   instructions
                             before    copy    this      before    copy    this
one row                         548     548     547       3,228   3,255   3,270
every row                     15768   15728   15739      52,958  53,031  52,982
one row, scrolled back         5232    5190    5502      30,393  30,432  30,492
every row, a link             29328   30106   27764     187,852 187,816 187,983
one row, of one of four panes   387     390     386       3,580   3,617   3,642
```

- Of the 22 rows none is slower past the copy's spread: the view scrolled back, 5 % here, was 0.5 % faster and
  2.8 % slower as it was asked again.
- A client at rest wakes for nothing, as before, with every piece and the grounds set too.

On terminal v0.44.0 and with the wire's 9 used, against the build before (v0.38.0) and a copy of that, with nothing
set: `BenchmarkFrame`, ns, medians over eight layouts of the linker's, four rounds each, and callgrind's
instructions a frame. A client's start is from its exec to its first whole frame, ms, 200 rounds nested and 40 in
the window on Xvfb:

```
                                       ns/op                   instructions
                             before    copy    this      before    copy    this
one row                         423     416     424       3,283   3,307   3,285
every row                     15365   15261   15690      52,611  53,124  53,168
one row, a selection            615     611     635       6,102   6,071   6,079
one row, scrolled back         5415    5362    5349      30,553  30,538  30,537
every row, a link             26367   25934   28185     188,267 188,246 188,233
one row, of one of four panes   300     296     306       3,677   3,677   3,725

a start nested                 5.78    5.99    5.80
a start in the window         127.4   127.7   127.8
```

- What the rows differ by in time is the linker's layout: a link's was 2 % faster in the rounds before.
- terminal's own `Cursor` has a color since v0.44.0, which had a frame hand it on in memory for 88 instructions
  more: a view's (`view.Cursor`) has none.
- A client at rest wakes for nothing, nested and in the window, with every piece, the grounds and `program_paste`
  set too: what it is told comes with an update, or is asked for as a view moves.

A key typed at bash's prompt, from its byte at the nested client's terminal to the first byte of the frame that shows
it: 40 rounds of 20 keys in turn, the build before (v0.41.0), a copy of it, this one with nothing set and with `edit =
"vi"`; 4 vCPUs:

```
                          p50, ms   p90, ms   the rounds' medians
before                       0.67      0.90          0.58 to 0.91
control                      0.66      0.87          0.59 to 0.87
edit = "shell"               0.66      0.87          0.57 to 0.84
edit = "vi"                  0.34      0.45          0.28 to 0.40
```

- With it off a one-row frame of `BenchmarkFrame` runs 3358 instructions for 3303, and every row 53099 for 53021: timed,
  both are within the rounds' spread. At rest neither client nor server wakes, off or on.
- A line handed over is there in 2 ms in bash, 2.5 in zsh and 3 to 4 in fish, and a question answered in 0.4, 0.4 and
  0.8.

On terminal v0.49.0, config v0.10.1 and toml v0.17.0 and with the wire's 10 used, against the build before (v0.43.0) and
a copy of that: `BenchmarkFrame`, ns, medians over eight layouts of the linker's, six rounds each, and callgrind's
instructions a frame. A start is from the client's exec to its first whole frame, ms, 550 rounds nested, on a server that
none of the three is, and 60 in the window on Xvfb:

```
                                       ns/op                   instructions
                             before    copy    this      before    copy    this
one row                         386     392     383       3,291   3,334   3,304
every row                     14894   14855   14879      53,095  53,005  53,039
one row, a selection            565     564     568       6,156   6,142   6,151
one row, scrolled back         5289    5293    5272      30,498  30,548  30,609
one row, the settings' colors   941     940     947      14,432  14,440  14,489
one row, of one of four panes   288     292     291       3,760   3,815   3,810

a start nested, no settings    5.98    6.13    6.25
a start nested, 14 keys        6.71    6.75    6.60
a start in the window         158.7   159.4   159.6
```

- Of the 22 rows none is slower past the copy's spread. The window's edge is looked at as a pane's ground may be another,
  and at no other frame; a cursor's color costs a frame nothing until a program set one.
- The terminal's colors are asked for ahead of the first frame, 177 bytes: that start is within 0.1 ms of one without.
- A width's change with the view scrolled back, from the terminal's new size to the last frame for it, takes 7.0 ms a page
  back for 7.4, and 10,000 lines back 9.1 for 7.2: the server goes through those lines for the cell.

A script of settings, against the build before it and a copy of that. `BenchmarkFrame`, ns, the least of fourteen
rounds in turn on one core of a shared VM, and a start nested from its exec to its first whole frame, ms, the median of
150 on a server that runs, with no settings and with 30 keys of them, as TOML and as a script:

```
                                 before     after      copy
one row                           332.4     344.3     337.9
every row                          8698      8759      8775
one row, colors set               954.9     975.8     973.0
one row, of one of four panes     351.3     362.5     353.2
a start, no settings               7.38      7.42      7.40
a start, 30 keys, TOML             8.03      8.14         -
a start, 30 keys, a script            -     14.35         -
```

- With no script nothing is started, and neither a goroutine nor a timer is there. The binary is 148 KB larger.
- Of a script's 6 ms its Lua's start is 1.7, and the shell's ahead of it 1.2.
- A function's call takes 70 to 85 us, there and back, and none is in a frame.
- The Lua holds 0.4 MB of its own at rest and wakes for nothing.

A window with the system's fonts drawn with, against the build before it and a copy of that, on Xvfb with four cores at
2.1 GHz: from its exec to its first frame, by the server's copy, with nothing set and 1,001 fonts there, medians of 55
rounds in turn and the quartiles:

```
                  before           copy           this
ms                 180.6          179.4          180.6
           177.3 - 190.2  177.6 - 186.2  177.1 - 188.9
```

- Nothing is looked for in a start, and a program that draws no rune that Hack lacks looks for nothing at all.

From the frame that shows a rune as ▯ to the one with its glyph, the search with it, in ms, medians of 8 rounds, and of
5 with the system's cache dropped ahead of the window's exec:

```
                              402 fonts   1,001
an icon                              14      22
an ideograph                         19      29
an icon, off the disk               186     439
an ideograph, off the disk          217     464
```

- The frame that asks for it takes 0.3 ms for that and no page off the disk, and neither do the 3,000 ideographs after
  the first, off a cache dropped ahead of it.

A window's memory, its share of what others have too, with 400 ideographs drawn by Noto Sans CJK, 19 MB, medians of 3:

```
                                               MB    its own alone
with no font, before and this          72.2, 72.4       26.6, 26.8
by its path, read whole, before              92.3             46.7
by its path, mapped                          78.6             28.6
by its name, looked for among 402            83.2             33.3
the system's, found among 402                87.0             37.1
```

- What a search keeps is 0.8 MB of that: the rest is room that the heap grew to for it.

A change of a pane that is not shown, as another title: its tree taken, the strip's tabs made anew and a frame drawn
(`BenchmarkTree`), with 4 panes, 100 and 1,000 in tabs of four: 3.6 µs, 48 and 950.
