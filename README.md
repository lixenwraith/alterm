# alterm: Alternative Terminal

A terminal emulator in Go, fast above all and small in settings. A server owns
the shells and their screens, in groups of tabs of panes; a window, or the terminal
alterm was started from, is a client of it, so what a window showed outlives that and
is found again, as it was left, from another.

It is built on [lixenwraith/terminal](https://github.com/lixenwraith/terminal):
the cell, the encoder that draws a client nested in another terminal, and the
window. The CPU draws; a GPU is used only where one is there already.

## Status

v0.30.0 is a terminal emulator end to end, its shells behind the server in groups, tabs
and panes, and its client nested in a terminal or in the window:

- `core`: the boundary an emulator core is driven through, flat enough for a
  core in another language: `core/altcore.h` is it in C
  ([doc/core.md](doc/core.md)).
- `core/coretest`: the conformance suite any core passes: cases by tier,
  checked against tmux, the properties any input holds a core to, and a
  terminal program's frames read back cell for cell.
- `core/vt`: a core in Go, which passes the suite to tier 2.
- `core/clib`: a core in another language, from a C library with the header's
  functions, on which the suite runs too; no build of alterm uses one yet.
  `core/capi` is the core in Go as such a library.
- `wire`: the messages of a client and the server ([doc/wire.md](doc/wire.md)).
- `pty`: a program on a pseudo-terminal on Linux and FreeBSD, read through Go's
  poller.
- `server`: the sessions, on a socket in a directory the user's alone, each
  client sent one update in flight and each program its input as its modes ask,
  and a session's lines searched for a client; `alterm -server` detaches it, it ends
  with its last session, a newer one takes its place and its sessions, and one that
  starts after it brings back its groups, tabs and panes ([doc/server.md](doc/server.md)).
- `client`, `view`, `config`: a client that reaches or starts the server and
  shows a group, its tabs on a strip and the panes of one side by side, nested or in the
  window, each scrolled back through history, searched, and selected by the pointer or by
  keys, its keys bound by one settings file ([doc/client.md](doc/client.md)).
- `cmd/alterm`: the command and its three builds.
- `bench`: the whole path measured, a program's bytes to a nested client's
  frames, a key to the screen and an idle session, beside tmux
  ([doc/bench.md](doc/bench.md)).

[doc/todo.md](doc/todo.md) holds what is owed: the rest of a terminal's
sequences, and what waits on terminal.

## Speed

Nested on a terminal that takes every byte at once, each process on a core of
its own of a 4-vCPU VM: a session takes a program's text as fast as the
pseudo-terminal carries it, 111 to 114 MB/s, 4 to 6 times tmux 3.8a nested alike,
and a full-screen program's frames at 120 MB/s; a key reaches the screen in 1.0 ms,
tmux's in 0.9; idle, neither the server nor the client wakes, nested or in a
window. A search reads a million lines of 80 columns in 0.13 s, and holds the
session 11 us at a time.
[doc/bench.md](doc/bench.md) holds the tables and where the time goes.

History takes what its lines hold: a million of 150 characters are 169 MiB, for tmux
3.8a's 820, and of six 30, for 240 ([doc/core.md](doc/core.md#what-a-session-holds)).

## Front ends

A client draws in one of two places and is the same program in both:

- In a window, on Linux and FreeBSD through Wayland or X11, and on Windows.
- Nested: in the terminal alterm was started from, as tmux draws, so a session
  is reached over SSH from any terminal.

`alterm` picks by where it was started, a terminal or a desktop; `-window` and
`-nested` ask for one, as the `frontend` setting does. What differs:

- Nested, frames are sent only as fast as the terminal takes them, and the
  terminal reports the pointer only while the program shown asks for it, so its
  own selection and wheel work otherwise. A program's links are sent on to the
  terminal, which shows and opens them as its own; `pointer = "alterm"` gives the
  pointer to alterm, as in the window, and alterm then shows and opens them: where
  it runs, so over SSH on the far machine. A terminal may keep Ctrl with a click
  for itself, as xterm does for a menu: `links.modifier` names another key. None says
  that the pointer left it, so a link it was over at the edge stays shown until a key
  or its next move.
- A window goes with alterm, whatever ends it. Nested, alterm killed outright, or ended by a
  crash of its own, leaves the terminal as it was found, with what the crash said on it, up
  to 16 KB, and its sessions go on: on Linux and FreeBSD a second process, `terminal-guard`,
  gives the terminal back. Where none runs the strip says so. Now and then it comes too
  late, by terminal's own count: on Linux after none of 780 kills under a shell and none of
  300 over `ssh -t`, on FreeBSD after 35 of 160 with no shell between, as over `ssh -t`, and
  after 14 of 80 where alterm is a container's first process.
  [doc/client.md](doc/client.md#how-a-client-ends) has how to put the terminal back then.
- Nested, a paste is the terminal's own, and the paste commands say so; nor is a program told what
  the terminal's clipboard holds, whatever `program_paste` says. A copy is
  sent to the terminal (OSC 52), which may be set to refuse it and never says:
  tmux takes one with `set-clipboard on`, xterm with `allowWindowOps`.
- Nested, the size of the text, full screen and a maximized window are the terminal's own,
  and what asks for them does nothing. On X11 the window manager is asked for full screen
  and for a maximized window, and one that has neither leaves the window as it is.
- The window's app id on Wayland is `alterm`, and on X11 its class, both parts of its `WM_CLASS`,
  whatever name its binary has. A window manager's rules match it, and a desktop has the window and its
  entry be one by it: the file `alterm.desktop`, which [`make install`](#installing) puts, or one of
  another name that says `StartupWMClass=alterm`.
- Where a Wayland compositor is there the window is a [Wayland window](#a-window-on-wayland).
- Nested, colors are the terminal's own, and the window's (`[colors]`) are nothing to it.
- A cursor that blinks is the terminal's to blink nested, at its own speed; in the
  window it blinks for 15 s after it last moved, then rests shown, or as [`[cursor]`](#the-cursor)
  has it. That gives it a color in both (nested by OSC 12, given back by 112), and a look of its own
  as the window loses the focus: nested the terminal has that.
- The wedge that [`mark`](#the-panes) puts on the lines of the pane with the focus is drawn by the
  window. Nested it is a tee with a light stem. A `band` there is as thick across as upright to the pixel, and
  nested to half a cell, or on a terminal of few colors a whole one.
- The window draws every style in Hack, blinking text steady, and signs and letters that
  Hack lacks, such as ❤ ☀ ✔ ➜, in DejaVu Sans Mono. What neither has, as CJK, a Nerd Font's
  icons and a letter with its marks, [the fonts of the system](#fonts) draw, once found. Until then,
  and where none has it, a rune is ▯, a wide one across its two cells, and of a rune with marks or
  of joined runes the first is drawn. Nested, the terminal draws each its own way, and
  `fallback_fonts` and `system_fonts` are nothing to it. A terminal that joins fewer runes than
  alterm shows the first of them.
- Windows has no primary selection: a selection reaches the clipboard by the
  copy command alone, `paste_primary` pastes the clipboard, and the middle button
  nothing.
- The commands follow a prefix key in both. A window also binds them to the
  chords other terminals have, which count nested with `nested_chords = true` alone, as
  the outer terminal may keep them; with `prefix` set empty the commands' keys are
  pressed alone, in both.
- Nested, the outer terminal is asked for its keys in full for as long as the
  client runs (the kitty keyboard protocol). One without it folds chords into
  a byte: `ctrl_i` is `tab`, `ctrl_shift_c` is `ctrl_c` ([below](#chords-in-a-terminal)).
- `key_form = "legacy"` asks it for nothing, for a terminal that has the protocol and
  not a key's place in the US layout: in Alacritty, 0.17 the newest tried, a layout that
  is not Latin has no `ctrl_b` in full, and in the legacy form Ctrl+и is its byte. The
  key after the prefix is then what the layout types, so a letter's command lists that
  layout's letter or a Ctrl chord too: `new = ["c", "ctrl_c"]`.
- In that form a program loses what those bytes do not say, whatever it asks for: a
  key's release, and its repeat from its press; a modifier alone; Super, Hyper and Meta;
  the keypad's keys from the main block's; and the chords folded into another key:
  `ctrl_i`, `ctrl_m` and `ctrl_[` are `tab`, `enter` and `escape`, a Ctrl chord has no
  Shift, and Ctrl with most digits and marks is the character alone.

## Using it

```
alterm                               show the group shown last, or a new one, main, where there is none
alterm attach <group | id>           show a group, by its name, or session id
alterm new [-d] [-group name] [command]
                                     show a new tab running command, the shell with none, in the group shown
                                     last, or in the one named, made where there is none; with -d show nothing
                                     and print its session's id
alterm ls                            list the groups, their tabs and the sessions in those, each with its shell's
                                     last command, and say once what a start brought back
alterm kill [group | id]             end every session of a group, by its name, or session id, or the one it
                                     is run in
alterm replace                       put this alterm in the running server's place, its sessions kept
alterm settings [-n]                 make the settings file, or add to it the keys it lacks, and say what was
                                     done; with -n say it alone
```

Those that split a pane, type into one and read one, for a script, are [below](#panes-by-a-script).

A session is a program and its screen, and has a pane. Panes lie side by side and one above
another in a tab, and tabs in a group, which has a name. A number is a session's, and anything else
the name of a group. The server holds all of it, so whoever closes a window or a terminal finds it
as it was, from any other.

A client shows one group: its tabs on the strip, at the foot, and the panes of one of them, a line
between each two, green at the pane with the focus, whose program reads what is typed. A tab is on the
strip by its place and the title that program set, the one shown lit, and behind them these marks:

- `!` a bell rang there, and `#` its output changed, since it was shown
- `-` the group showed it before this one
- `Z` one pane of several is shown alone: it fills the tab
- `=` it is synced: what is typed in one of its panes is [typed in each](#panes-by-a-script). The tab is red for as
  long, shown or not, and each line between its panes is lit as those at the pane with the focus are
- `+` its program, and not you, made the last copy to the clipboard or the primary selection

The settings add marks for a command that ended there and one that failed
([below](#the-last-command-on-the-strip)), and [`[strip]`](#the-strip) has the strip at the top, and
other texts and colors stand there.
The window, or the terminal alterm is nested in, takes the title of the pane with the focus
and its cursor's shape, and rings with the bell of any that is shown, five times a second at most;
a terminal has its own title and shape back as the client ends. A visual bell,
terminfo's `flash`, reverses the screen of its own pane. A client ends as it is told to, as the
last group ends, as its window or its terminal is closed or as its X server goes away. A palette,
a foreground and a background a program sets (OSC 4, 10 and 11) color its own
session alone.

Clients that show one group show the same tab of it, the same pane with the focus and the same one
filling its tab, and either types there. A client's own are the group it shows, a view scrolled back,
the mode that selects, what is selected and a zoom. The panes have the size of the client that typed
last in the tab, or showed it: one that starts takes it.

The commands, after the prefix, `ctrl_b`:

- `c` a new tab, `n` the next and `p` the one before; `tab_1` to `tab_10` the tab at that
  place on the strip, and `tab_last` the one the group showed before
- `d` detach: the client ends, and all it showed goes on
- `&` kill: the session of the pane with the focus ends, and its pane goes; the last takes the tab with
  it, and the last tab the group
- `s` the groups, their tabs and their panes, to show one: over them, with no prefix, `up` and
  `down` choose, `enter` shows the one chosen, and `escape` or `s` leaves
- `page_up` and `page_down` scroll history a page back and forth, `up` and
  `down` a line, `home` to the oldest line held, `end` back to the live screen
- `y` copies the selection to the clipboard, `]` pastes the clipboard and `}`
  the primary selection; the strip says so where a selection is too long to copy,
  over 512 KiB in a terminal or some 16 MB in the window on X11
- `copy_list` the last copies, to paste one again ([below](#the-last-copies)), where the settings have any kept
- `[` or `space` a selection by keys, and `?` and `/` a search of the session's lines,
  back and forth ([below](#a-selection-by-keys-and-a-search))
- `=` and `-` the window's text a size larger and smaller, `0` the size it opened
  at, and `f` full screen and back
- `cursor_find` where the cursor is: for half a second its pane is lit, in that its row and its column, and
  it blinks ([below](#the-cursor))
- `reload` the settings read again ([below](#settings-read-again))
- those of [tabs, panes and groups](#tabs-panes-and-groups)
- a program of your own, over what is shown or with no terminal, by the key the settings give it
  ([below](#programs-that-keys-run))
- the prefix again sends it to the program; any other key drops it
- the key of a command that `repeats` names [does it again](#a-key-that-repeats) with no prefix ahead of it, for a moment

`tab_1` to `tab_10`, `tab_last`, `cursor_find`, `reload` and those of tabs, panes and groups have the keys that the
settings give them, and none else.

The server goes on as the alterm it was started as, whatever is installed since, until
its last session ends. `alterm replace` puts the alterm it is given to in its place: a
program in a session sees a pause and nothing else, and so does a client. Only where the
two speak other versions of the messages do the clients end, and `alterm` shows the
sessions again. A server of before v0.21.0 hands nothing on. A client that finds the
server speaks an older version than its own says so and does no more, as the clients of
that one would end with it. Where the two speak one version and the server is the older
alterm all the same, the strip names `alterm replace` until a key.

After a reboot, a logout or a crash the next server brings the groups, tabs and panes back, each pane a
new shell in the directory it had ([below](#sessions-across-a-restart)).

The prefix's name shows at the strip's end while it waits for a command's key, or a piece
of the settings' does (`when`).
Scrolled back, the strip shows the lines back of those held, the view holds its
place as lines arrive and as the window or its text changes size, the keys that
scroll need no prefix, and any key the program reads takes the view back to the
live screen on its way to it.

With `row = "tabs"` in `[strip]` the strip has its row only while the group has two tabs or more, or its one is
synced. Over one the screen has every row, and the strip comes over the last, or at the top the first,
for as long as it has something to say: the prefix pressed, a message, a text typed, where a
view scrolled back or the mode's cursor stands, a link's URI. A program is told its new size as
a second tab comes and as it goes, or as the one is synced and no more, and of nothing that the strip says.

In the window, and nested with `nested_chords = true`, these chords need no prefix:

- `ctrl_shift_t` a new tab, `ctrl_tab` the next and `ctrl_shift_tab` the one before
- `ctrl_shift_c` copies the selection, `ctrl_shift_v` pastes the clipboard and
  `shift_insert` the primary selection
- `shift_page_up`, `shift_page_down`, `ctrl_shift_up`, `ctrl_shift_down`,
  `shift_home` and `shift_end` scroll, and are the program's on the alternate
  screen, which has no history
- `ctrl_shift_space` begins a selection by keys, and `ctrl_shift_f` a search back
- `ctrl_=` or `ctrl_+`, which is Ctrl with Shift and that key, and `ctrl_-` step the
  text's size, `ctrl_0` takes it back to the one it opened at, and on Windows `f11` or
  `alt_enter` fills the screen

The window opens 80 columns by 24 rows, or filling its screen (`maximized`). A line of its
text is 24 pixels tall as it opens (`text_size`), any from 7 to 96, and Hack is drawn for
each: its strokes on whole pixels, its edges in shades. A cell is half as wide as an even
line is tall, and an odd line's is as wide as the one a pixel less, or under 12 a pixel more: 17
gives a cell of 8 by 17, and 9 one of 5 by 9. The zoom steps by 2 pixels through the even sizes, from
an odd one to the next even. On a scaled screen, on Windows and on Wayland, a line is that many pixels times
the scale, and the steps are the screen's own pixels and go on to 144 at 150 %: a line
that opens there at 36 steps to 38 or 34. A zoom lasts as long as its window.

In the window the pointer is that of the pane under it, and what a button held does that of the pane
its press was on, wherever it goes. A press on a pane without the focus gives it that, and is not its
program's. A drag of the line between two panes moves that, and a press on a tab shows the tab. Where
the pane's program does not take the pointer, or with Shift held where it does
(`pointer_modifier`): the wheel scrolls history, or with Ctrl held (`zoom_modifier`) steps the text's
size; a drag selects by the cell, a double press by the word and a triple by the line, scrolling on
held at the top or below the pane; a selection is the primary selection as it is made; the middle
button pastes the primary selection; and a click with Ctrl held (`links.modifier`) opens the link shown.

The link under the pointer, one a program prints as such (OSC 8), is shown until a key
or until the pointer leaves the window: its cells underlined, or not where its program
underlines them, and its URI on the strip. A program wrote that URI, so a link opens only
where `links.schemes` lists its scheme, and `links.opener` is run with the URI as one
argument, through no shell. One that holds a control character opens nowhere, nor on
Windows one that holds a space or a quote, where each program splits its command line its
own way. The strip says why one does not open.

### A window on Wayland

Where `WAYLAND_DISPLAY` names a compositor that has what a window needs, and the libraries of a desktop on it are
there (`libwayland-client` from 1.20 on and `libxkbcommon`), the window is Wayland's own, and else X11's, through
XWayland where that runs. It is drawn pixel for pixel at any scale of its screen, one that is no whole number too,
where a window through XWayland is stretched and its letters with it.

- `TERMINAL_WINDOW=x11` in the environment that alterm is started from has the window on X11, and `wayland` on
  Wayland and nowhere else: where that is not to be had alterm says why.
- A line is `text_size` times the screen's scale in the screen's own pixels: 24 are 30 at 125 % and 36 at 150 %, as
  tall to the eye as 24 at 100 %. On X11 a line is `text_size` pixels whatever the scale, so a size
  chosen for one that was stretched may want to be another.
- A program that is told the clipboard, `paste` and `paste_primary` need the window to have the keyboard's focus, as
  a compositor tells no other what a selection holds: without it a paste does nothing. A copy made meanwhile, as by
  a program in it, is on the clipboard once the focus is back.
- GNOME draws no title bar of its own, so the window has one, in `background` made brighter: its title, the buttons
  that minimize, maximize and close, and a drag that moves it.
- What an input method composes stands at the cursor, underlined, until it is typed.
- Where a window opens is the compositor's to say, and one that tiles its windows, as sway, takes no word of
  `maximized`.

### The last copies

```toml
[copies]
kept = 20

[bindings]
copy_list = "#"
```

With `kept` set alterm keeps that many of the last texts that it put on the clipboard, and `copy_list` lists them, the
newest first and of each its first characters. Over them `up` and `down` choose, `enter` pastes the one chosen to the pane
with the focus, nested as in the window, `y` puts it on the clipboard again, and `escape` or the list's own key leaves.

- **A copy may be a password.** With nothing set none is kept. With `kept` set each is, one that a program made (OSC 52)
  as one of yours: what a password manager copies in a pane is among them and in the list, though the manager clears the
  clipboard later. `kept = 0`, and the settings [read again](#settings-read-again), let go of all of them, and
  `program_copy = false` keeps programs from the clipboard and so from the list.
- They are in the client's memory alone and in no file. They go as it ends or is detached, and no other client has them.
- One is there once, as the last it was made. The oldest go past `kept`, or past `bytes` in all, and one longer than that
  by itself is not kept. What selecting alone puts on the primary selection is no copy, nor is what another program than
  those in alterm put on the clipboard.

### Tabs, panes and groups

- `split_right` and `split_down` a new session in a pane at the right of the one with the focus, or below
  it, with half its room, started where its program is
- `focus_left`, `focus_right`, `focus_up` and `focus_down` the pane on that side: of several the one that
  had the focus last, and past the tab's edge round to the other
- `border_left`, `border_right`, `border_up` and `border_down` the pane's border a step that way
  ([`[panes]`](#settings)): its right one or its lower, or of the last in a row or a column its left one
  or its upper
- `swap_left`, `swap_right`, `swap_up` and `swap_down` the pane in the place of the one that `focus_left` and its
  like go to, and that one in its place; the focus goes along. In a tab that a pane fills nothing
- `fill` the pane alone, over all of its tab, and back
- `rotate` each pane in the place of the one before
- `layout_beside`, `layout_below`, `layout_tiled` and `layout_main` the tab's panes side by side, one below another, in
  rows of as many, or the one with the focus in the left half and the rest below one another beside it
  ([pictures](doc/wire.md#a-layout))
- `sync` what is typed in one of the tab's panes typed in each, as by [`alterm sync`](#panes-by-a-script), until it is
  given again or one pane is left
- `send_1` to `send_10` the pane sent to the tab at that place, below the one with the focus there, and
  this tab shown still; `send_next` and `send_prev` to the tab after or before, which is shown then; and
  `send_new` to a tab of its own
- `send_group` the pane to a tab of its own in the group whose name is typed, and `move_group` the tab to that group,
  whole as typed and made where there is none; the group shown stays that, for as long as it has a tab
- `tab_name` a name for the tab, or with none typed its program's again; `move_next` and `move_prev`
  the tab a place on or back along the strip; `tab_close` every session of the tab ended
- `group_new` a new group, by the name typed, or the one there is of that name; `group_name` another name
  for it; `group_next`, `group_prev` and `group_last` the group after it, before it, and the one shown
  before it; `group_end` every session of the group ended
- `group_find` the group that has a text in its name, which the strip shows beside that as it is typed: one
  named so, else one whose name begins so, else any, and of several the next after the one shown; in either
  case but where the text has a capital

A text is typed on the strip: `enter` takes it, `escape` leaves it and `backspace` erases. `tab_close` and
`group_end` ask there first, and are done where that is `y`. A key typed behind any of these waits until
the server has done it, and so reaches the pane that has the focus by then. With the last tab of
a group gone the client shows the group it showed before, or else the one that comes to its place, and
with the last group gone it ends.

tmux's keys, or near them, each command with no prefix where that has one so:

```toml
nested_chords = true

[bindings]
split_right = "\\"
split_down = "-"
fill = "z"
kill = "x"
tab_last = "l"
tab_name = ","
group_name = "$"
group_new = "C"
group_end = "X"
group_last = "S"
group_find = "g"
swap_left = "H"             # and J, K and L
layout_beside = "alt_1"
layout_below = "alt_2"
layout_main = "alt_4"
layout_tiled = "alt_5"

[chords]
prev = "alt_left"
next = "alt_right"
group_prev = "alt_up"
group_next = "alt_down"
focus_left = "alt_h"        # and alt_j, alt_k and alt_l
rotate = "alt_r"
border_left = "ctrl_alt_h"  # and ctrl_alt_j, ctrl_alt_k and ctrl_alt_l
tab_1 = "alt_1"             # to tab_10 = "alt_0"
send_1 = "alt_!"            # to send_10 = "alt_)"
send_prev = "alt_shift_left"
send_next = "alt_shift_right"
```

In a terminal that sends its keys as bytes `ctrl_alt_h` comes as `alt_backspace` and `ctrl_alt_j` as
`alt_enter` ([below](#chords-in-a-terminal)).

### A selection by keys, and a search

`[` or `space` after the prefix, or `ctrl_shift_space` in the window, enters a mode over
the pane with the focus, live or scrolled back. The view holds its lines while the program
writes on, the terminal's cursor is the mode's, and these keys need no prefix:

- `h`, `j`, `k` and `l`, or the arrows, go a cell or a row each way
- `w` or `ctrl_right` to the next word, `b` or `ctrl_left` back a word and `e` to a word's
  end, a word being what a double press takes
- `0` or `home` to a line's start, `^` or `_` to its first letter and `$` or `end` to its
  end, over all the rows it wraps on
- `page_up` or `ctrl_b` a page back, `page_down` or `ctrl_f` forth, and `ctrl_u` and
  `ctrl_d` half of one
- `H`, `M` and `L` to the view's first, middle and last line
- `g` or `ctrl_home` to history's oldest line, `G` or `ctrl_end` to the newest
- `[` and `]` to the shell's prompt before and the one after ([below](#a-shells-commands))
- `v` or `space` begins a selection by cells and `V` by lines, which every motion grows;
  the same key drops it, and the other has it go by the other
- `y` or `enter` copies what is selected and leaves the mode
- `escape` drops what is selected, or the match shown, and stays where it is; with
  neither it leaves the mode. `q` leaves at once
- `?` and `/` type a text to search for, back or forth; `n` or `f3` goes to the next match
  that way, and `N` or `shift_f3` to the one before

The strip says ` select 8990/10023 17 `: the mode, the line its cursor is on of those
there are, 0 for one history let go of since, and the column. In the mode:

- No key and no press of the pointer is the program's. It writes on under the view, whose
  lines stay as they were though history lets go of them; its bell rings; and the view is
  live again as the mode is left.
- A line come back to is shown as it is then, and so are those beside a match and, by `G`,
  the newest.
- The prefix leads the commands as ever, and comes first: pressed twice it is the mode's
  own key, `ctrl_b` a page back, and not sent to the program. The commands that scroll and
  `copy` do as the mode's keys do, and `[` leaves it. So does a paste, which is the program's.
- It stays with its pane, as a view scrolled back does and what is selected, while the focus is
  another's or its tab is hidden.
- The pointer, where alterm has it: a press moves the cursor, a drag, a double and a
  triple press select as ever, the motions growing that on, and the wheel scrolls.
  Nested with the pointer the terminal's, that stays so.
- A new size keeps the text the view begins with, and its cursor there. What is selected
  goes as the lines are cut anew, or as a taller screen takes some back from history.

A search is of every line the session keeps, history's and the screen's, as they are, or
on the alternate screen of its rows alone:

- Its text is typed on the strip, or pasted, 1 KiB at most. `enter` searches for it, or
  with none typed for the last again; `backspace` erases; `escape` leaves it, and the mode
  too where the search entered that.
- It finds the text across a row's wrap, not from one line into the next, and in either
  case unless it holds a capital.
- A letter is found whatever marks it has, and one typed with a mark only where it has that
  mark. An emoji joined of several is found by its first, or by as many as are typed. é
  is found as one character and as the e and a mark some programs print, typed either way.
- In the mode it goes from the cursor. After the prefix `?` and `/` enter the mode and go
  over all the view shows first, back from its end or forth from its start.
- A match is shown as a selection is, the cursor on its first cell: `y` copies it, `v`
  begins a selection there, and one begun before grows to it.
- It does not go round: the strip says the oldest or the newest line was reached.
- The keys pressed as it goes on wait for it, but `escape` and `q`, which end it.

Of the motions `e`, `ctrl_u`, `ctrl_d`, `H`, `M`, `L`, `[` and `]` have a character alone, and so
have `V` and `q`; every other command has a key that is none beside it. On a layout that is not
Latin a letter counts by its place in the US layout, in the window and in a terminal that
reports it. Alacritty reports none, so there:

- with either `key_form` the letters do nothing, and those commands have no key but what
  the settings give them, as the layout's own letter: `view_top = ["H", "Р"]`
- with `key_form = "legacy"` `ctrl_u`, `ctrl_d`, `ctrl_b` and `ctrl_f` work, as bytes
- the arrows, with Ctrl too, `home`, `end`, the paging keys, `space`, `enter`, `escape`
  and `f3` do all the rest, and `0`, `_`, `?` and `/` where the layout types them

### Sessions across a restart

The server keeps its groups, tabs and panes in a file, and one that starts where none runs brings them
back as they were: their names, shares and focus, and in each pane a new shell, in the directory that the
program in front there was in. That shell's first line says from when it is, and the next what the pane
lost:

```
[alterm: back from 2026-12-28 14:05:10, as the server was ended]
[ssh ran in it]
```

- The strip of the client that started the server, and of any that comes within ten seconds, says until a key how
  many are back and from when, or why none is, `3 sessions are back of 3, from 2026-12-28 14:05:10, as the server
  was ended`; and any strip says it as the sessions come to be kept no more. `alterm ls` tells of each pane too,
  once.
- It is saved a second after a change, but no sooner than `every` seconds after the save before, and as the
  server is told to end, by a shutdown or a `kill`. A crash, or a machine that lost its power, so loses what
  changed in those seconds, 60 by default, and the line says `a save: the server was not ended`.
- Who ends the last session, by its shell's `exit` or by `alterm kill`, is brought back nothing. A machine
  that goes down may end the shells ahead of the server: one told to end within five seconds of a shell's
  end brings that back too. So the server and the file stay for five seconds behind the last shell's end.
- Not kept are a program's arguments, unless [a line of the settings](#a-programs-arguments) has them typed
  again, its title, what a shell had set, and the lines, unless `history` in
  `[restore]` says how many of each pane's last ones are. They then stand above the new shell with their
  colors, links less where they lead. The file is the user's alone, but holds all that the panes showed,
  a password printed among it, and so does every backup of it. With `history = 0` again they go.
- With `every = 0` nothing is kept, and what was goes as the server starts.

A program is run again only where `[restore.programs]` names it, by the line given there, typed to the
pane's new shell once that reads one; so it has that shell's environment, and the shell is there as it ends:

```toml
[restore.programs]
nvim = [{ file = "Session.vim", run = ["nvim", "-S"] }, { run = ["nvim"] }]
htop = { run = ["htop"] }
ssh = [
  { args = ["[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "{1}"] },
  { args = ["-p", "[0-9]+", "[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "-p", "{2}", "{3}"] },
]
```

- The name is that of the program in the pane's foreground, as `alterm ls` lists it. Of a list the first
  counts that names no `file`, or one that is in the pane's directory and the user's own.
- `run` is the program and its arguments, each typed as it is, whatever a shell would make of it.
- It is typed to a shell at its prompt, whatever `shell` in the settings names: a script that sets the
  environment and then runs or becomes the shell is as good as that. It is not typed where the user typed
  something first, to a shell with no line editor, as dash is, nor where the script, or the shell's own
  file, runs another program, as tmux: `alterm ls` says so.
- Every pane's line is typed as the server starts, so all that ran an `ssh` dial at once, and ask for what
  keys no agent holds.

#### A program's arguments

`args` is a [regular expression](https://pkg.go.dev/regexp/syntax) for each argument the program had, in their
order. A line with them counts where there are as many and each is matched whole, and `{1}` to `{64}` in the words of
its `run`, behind the program's own name, is the argument of that number; a brace that is text is typed
twice. With the lines above `ssh far`, `ssh me@far.lan` and `ssh -p 2222 far` come back, and nothing is typed for

- `ssh far uptime`, or `ssh -o ProxyCommand=... far`: more arguments than any line has;
- `ssh 'far;id'`: one that no expression matches whole;
- `ssh -oProxyCommand=...`: one that begins with a dash, which counts only where its expression does too, `.*`
  as little as any.

Whatever an expression lets through, no argument is typed that holds a control character, as a line's end, or is
no UTF-8 or past 1,024 bytes. Any other is typed as one word: one of other characters than letters, digits
and `_+:,./-` stands between single quotes, in which bash, zsh and fish read a space, `$`, `*` or a double
quote as it is, and a single quote or a backslash in it outside of those, behind a backslash.

They are asked of the kernel, and lie in the file, for a program that has a line with `args`, and there only
where one takes them: no password that another was given on its command line is kept. As the file is read they
are held to the settings again, so whoever writes there has nothing typed that a line does not take.

The file is under `~/.local/state/alterm`, or `alterm` in `$XDG_STATE_HOME`, in a directory named for the
server's socket: `%run%user%1000%alterm` on Linux, and where no runtime directory is set, as on
FreeBSD, `%tmp%alterm-1001`. To start clean once, with no server running:

```bash
rm -r "${XDG_STATE_HOME:-$HOME/.local/state}/alterm"
```

A file that alterm does not take, or that ended the server as it was brought back, is left there as
`sessions.last` and not tried again; `alterm ls` says so.

### Panes by a script

```
alterm split [-pane id] [-d] <left | right | up | down> [command]
alterm type [-pane id] [-wait] [-enter] <text | ->
alterm press [-pane id] <key>...
alterm read [-pane id] [-from n] [-to n] [-all] [-join] [-styles]
alterm facts [-pane id] [name]...
alterm focus [-pane id]
alterm swap [-pane id] <id>
alterm send [-pane id] [-group name] [-tab n]
alterm send [-pane id] <left | right | up | down> <id>
alterm layout [-pane id] <beside | below | tiled | main>
alterm sync [-pane id] <on | off>
```

Keys do the same to the pane with the focus ([above](#tabs-panes-and-groups)). Each of these acts on the pane that
`-pane` names by its session's id, and with none on the one it is run in (`ALTERM_SESSION`). Four panes with a program in each, whoever looks on or none does:

```bash
#!/bin/sh -e
a=$(alterm new -d -group work)
pane=$a
for run in htop 'tail -f /var/log/syslog' 'make watch'; do
  pane=$(alterm split -d -pane "$pane" right)
  alterm type -pane "$pane" -wait -enter "$run"
done
alterm layout -pane "$a" tiled
alterm type -pane "$a" -wait -enter 'git status'
alterm type -pane "$a" -wait ''        # till that has run
alterm read -pane "$a"
alterm focus -pane "$a"
```

- `split` and `new -d` print the id of the session they start, in the directory they are run in, and the others
  nothing but what they read. Each ends with 0 once the server has done it; with 1 where it does not, as for
  a session that is gone, and says why; and with 2 where its arguments are none it takes.
- `split` gives the pane the focus and shows its tab, as the keys do, and with `-d` leaves both as they are.
  `new -d` opens its tab in the group of the pane it is run in, or that `-group` names, and starts the server
  where none runs. `focus` shows a pane.
- `type` types a text, each byte as it is, or what comes in by its standard input, and `press` keys by the names
  that the settings have for them, `ctrl_c` or `f5`, as the pane's program asks for its keys. Behind text goes
  Enter with `-enter`. With `-wait` it is typed once a shell reads a line there, or not at all and with 1 after ten
  seconds; so with no text it waits for that alone. A text that begins with a dash goes behind `--`.
- `read` prints the screen's rows, once all that the program wrote is there, or with `-from` and `-to` others: 0 is
  the screen's first, history's newest is -1, and `-all` is all there are. A line that wraps is one with `-join`.
  With `-styles` it has its colors, attributes and links, by the sequences that draw them.
- `facts` prints a name and its value in each line, or of names given the values alone:
  - where the pane is: `pane`, `group`, `tab` by its place, `tab_name`, `shown` by its group, `focus`, `fill`,
    `sync`, `cols`, `rows`, and how many `clients` show it
  - what is there: `program`, `title`, `dir` and the `host` that is on, whether a shell `reads` a line, and the
    `cursor_color` that a program set, as `#ff8800`
  - what the shell's last command did, where that [says](#a-shells-lines): `command`, one of `prompt`, `runs`
    and `ended`, its `status`, when it `began`, how long it `took`, in seconds, and its `line`, on one line and with
    no character that a terminal acts on
  - whether it `wrote` or `rang` with no client there
- `send` takes a pane to a tab of its own, the last of its group or of the one that `-group` names, made where there
  is none, or with `-tab` below the pane with the focus in the one at that place; or to a side of another pane.
  `swap` has two panes change places.
- `layout` has the panes of the pane's tab lie side by side, one below another, in rows of as many, or that pane in
  the left half and the rest below one another beside it ([pictures](doc/wire.md#a-layout)).
- With `sync on` a key and a paste typed in one pane of the tab are typed in each, by whichever client, until
  `sync off`, one pane is left or `alterm replace` is run. Every client that shows the group tells of it, by the tab's
  mark and by its lines. What `type` and `press` type goes to their pane alone.
- A script shows nothing, and leaves to each client what is the client's: the group it shows, how far it is
  scrolled back, what is selected. The panes keep the size that who typed last gave them, and those of a tab where
  none did have the room they will be shown with, or 80 by 24 where no client is there.
- No script reaches a session of another user's: the server asks the kernel whose each connection is. One that is an
  older alterm says so, and `alterm replace` brings it up to date.

In the settings a program of yours may be such a script, which finds the pane its key was pressed over in
`ALTERM_SESSION`: a tab of three panes with a program in each, in that pane's directory.

```toml
[programs]
work = { run = ["sh", "-ec", "cd \"$(alterm facts dir)\"; a=$(alterm new -d nvim); b=$(alterm split -d -pane $a right htop); alterm split -d -pane $b down make watch; alterm focus -pane $a"], place = "background" }

[bindings]
work = "W"
```

tmux's commands for the same: `new-window -d`, `split-window`, `send-keys`, `capture-pane -p`, `display-message -p`,
`select-pane`, `swap-pane`, `join-pane` and `break-pane`, `select-layout`, and `synchronize-panes`.

### A shell's lines

A shell that says where its prompt stands, where a command begins and how it ended has alterm keep
those places in the session's lines, as they scroll into history and as the window changes width, each
command's line and its status with them, when it began and how long it took. It says so
by OSC 133, and by OSC 7 the directory it is in, which alterm asks of it only for a shell on another
machine. Without the lines a session is as it was: its program and its directory are the kernel's to
tell. With them alterm goes from prompt to prompt and takes what a command printed
([below](#a-shells-commands)).

bash, from 5.1 on, at the end of `~/.bashrc`, behind whatever sets the prompt, starship's line among
them:

```bash
__alterm_end() { local s=$?; printf '\e]133;D;%s\a\e]7;file://%s%s\a' "$s" "$HOSTNAME" "${PWD//%/%25}"; return "$s"; }
__alterm_prompt() { __alterm_n=$HISTCMD; [[ $PS1 == *'133;A'* ]] || PS1='\[\e]133;A\a\]'$PS1'\[\e]133;B\a\]'; }
__alterm_begin() {
    local line=; ((HISTCMD == __alterm_n)) || line=$(HISTTIMEFORMAT= history 1)
    printf '\e]133;C;cmdline=%q\a' "${line#*[0-9][* ] }"
}
PROMPT_COMMAND=(__alterm_end "${PROMPT_COMMAND[@]}" __alterm_prompt)
PS0+='$(__alterm_begin)'
```

zsh, at the end of `~/.zshrc`:

```zsh
__alterm_end() { local s=$?; print -n "\e]133;D;$s\a\e]7;file://$HOST${PWD//\%/%25}\a"; }
__alterm_prompt() { [[ $PS1 == *'133;A'* ]] || PS1=$'%{\e]133;A\a%}'$PS1$'%{\e]133;B\a%}'; }
__alterm_begin() { [[ -o hist_ignore_space && $1 == ' '* ]] && set --; print -nf '\e]133;C;cmdline=%q\a' -- "$1"; }
precmd_functions=(__alterm_end $precmd_functions __alterm_prompt)
preexec_functions+=(__alterm_begin)
PROMPT_EOL_MARK=$'%{\e]133;D;%?\a%}'${PROMPT_EOL_MARK-%B%S%#%s%b}
```

fish says all of it by itself from 4.3 on. One before that takes these at the end of
`~/.config/fish/config.fish`:

```fish
functions -c fish_prompt __alterm_prompt
function __alterm_status; return $argv[1]; end
function fish_prompt
    set -l s $status
    printf '\e]7;file://%s%s\a\e]133;A\a' $hostname (string escape --style=url -- $PWD)
    __alterm_status $s; __alterm_prompt
    printf '\e]133;B\a'
end
function __alterm_begin --on-event fish_preexec
    string match -q ' *' -- $argv[1]; and set argv ''
    printf '\e]133;C;cmdline_url=%s\a' (string escape --style=url -- $argv[1])
end
function __alterm_end --on-event fish_postexec; printf '\e]133;D;%s\a' $status; end
```

- The first line of each says how the command ended before anything else runs for the prompt, so its
  time is its own and not the prompt's too.
- zsh's last line says it ahead of its sign for output that ends in no newline (`PROMPT_EOL_MARK`, a `%`),
  which comes before its hooks: without that line the sign is taken for the command's output.
- A command's line is as its shell has it, without the prompts of a line that goes on over several, which
  the screen has between. A shell that says none leaves the screen's.
- bash's is the one that its history took, a loop typed over several lines joined by `;`. It says none that
  history leaves out: a line behind a space with `ignorespace` in `HISTCONTROL`, the one before typed again
  with `ignoredups`, one that `HISTIGNORE` names, and any with history off. alterm then never has it as a
  command's line, to keep, to tell or to save. What was typed was on the screen all the same, and is among
  the session's lines as all text there is.
- zsh with `hist_ignore_space`, and fish by the lines above, say none for a line behind a space either.
  fish from 4.3 on says that one too.
- On another machine they go in the files there: what that shell says comes over ssh. A terminal
  multiplexer between, as tmux, keeps them to itself.
- A program that a shell runs has its session's number in `ALTERM_SESSION`.

### A shell's commands

With those lines these commands go by the shell's prompts. In the mode that selects `[` and `]` are the
first two; elsewhere each has the keys that the settings give it, and none else:

- `prompt_prev` and `prompt_next` scroll to the prompt above the view's first line, or below it, which is the
  first then. Scrolled back their keys need no prefix, as those that scroll, and a key the program reads
  takes the view back to the live screen. In the mode they take the cursor to the prompt, and what is
  selected grows to it.
- `failed_prev` goes to the prompt of the last command that failed, and pressed again to the one before it: in the
  mode, which it enters as a search does. The strip says how that ended, how long it took and when it began,
  `exit 2 after 3.4s at 14:05:10`. Such a prompt can have [a ground of its own](#the-panes) too.
- `output_select` selects in the mode what the last command printed, and `command_select` its command line;
  `output_copy` and `command_copy` hand them to the clipboard at once, and nothing moves. Of a command that runs
  yet it is what it has printed by then.
- Scrolled back the command is not the last but that of the view's first line, and in the mode the one its cursor
  is at. So `output_copy` behind `prompt_prev` takes the output that is shown.
- What is taken has no last line's end, as a copy never has.
- A command line is what the shell said that it ran, as [those lines](#a-shells-lines) have it: no `>` ahead of a line
  that goes on is in it, and no prompt that the shell puts at the right. `command_select` selects the cells there
  are, and copied as they stand they are that line. Of a shell that says none, and of a line that it leaves out, as
  one begun with a blank, it is what the screen has. The strip says what was copied, as any program may print a line.
- `alterm ls` says of each pane how its last command ended, how long it took and when it began, `exit 2 after 3.4s
  at 14:05:10`, or `runs since 14:02:41`.
- Where there is nothing to go to or to take the strip says so until a key, and nothing moves: `this shell marks
  no prompts` where it has none of those lines, or `no prompt above`, `no command failed`, `it printed nothing`.

### A line edited in alterm

With `edit = "vi"` in [`[line]`](#settings) and the shell's lines below, the line at a shell's prompt is alterm's to
edit: by vi's keys, in the client, so that no key waits for the shell or for the machine it is on. Enter sends the line
whole. With the setting off, as it is with nothing set, or at a shell without the lines, every key goes to the shell as
it always did.

- It begins in insert mode, and Escape goes to command mode: motions, operators and text objects, counts, registers,
  `.`, `u` and `ctrl_r`, and visual mode by characters and by rows. The keys are those of [`[vi.*]`](#settings), and
  ahead of them the line's own of `[line.*]`. The cursor has a shape for each mode, and the strip a piece that tells it
  where [`[strip]`](#the-strip) has one.
- What is the shell's stays its own. It is handed the line for that, and the line comes back as the shell has it then:
  - `complete` (Tab) completes, and Tab again lists or goes through what there is, by the shell's own keys, until the
    next key that types.
  - `history_prev` and `history_next` go through its history: in a line of several rows a row first.
  - `search` (`ctrl_r`, and `/` in command mode) is its own search, fzf's where that is bound: every key is its own
    until Escape, which brings the line back, or Enter. So it is with a chord that has no command here, as `ctrl_z`.
  - What was typed ahead of a prompt is in the line that begins there. A line that the shell finds unfinished goes on at
    its `>`, or in fish as it stands.
- `ctrl_c` leaves the line where it is and begins another, on which `u` has it back.
- A paste is put in at the cursor, a row for each of its lines, and a control character shows as `^[` or `<202e>`.
- Enter sends nothing from elsewhere that was not shown: with a part of a paste, of a completion or of a line of
  history not seen yet it shows that, and the strip says so. Pressed again it sends the line.
- A prompt that came by itself, as another client's Enter has one come, leaves the line as it is, and the first Enter
  there does nothing but have the strip say so.
- A password's prompt, a program that asks, a shell within the shell and one with no marks are typed to as always. But
  a prompt's marks are any program's to print: behind a file that holds them, shown by the same command, a line may be
  edited where a program reads. What is typed there shows, and goes to it with Enter alone.
- The shell has the line where the pane loses the focus or the client ends. Two clients on a pane have a line each: the
  one entered is what runs.
- In a tab that is synced each key goes to the shells as it is pressed, as with the setting off, and the line is alterm's
  again once it is not. What stood there as that began is with the shell of its own pane alone.

Each goes behind [the lines above](#a-shells-lines), at the end of the file, and fish's from 4.3 on alone. bash, from
5.1 on:

```bash
if [[ $ALTERM_SESSION$SSH_TTY && $- == *i* ]]; then
  __alterm_begins() { local s=$?; printf '\e]133;E;;0;\a'; return "$s"; }
  __alterm_says() {
    local l=${READLINE_LINE//%/%25} o= i c n
    if [[ $l == *[[:cntrl:]]* ]]; then
      for ((i = 0; i < ${#l}; i++)); do
        c=${l:i:1}; printf -v n %d "'$c"; ((n < 32 || n == 127)) && printf -v c %%%02x "$n"; o+=$c
      done; l=$o
    fi
    printf '\e]133;E;%s;%s;%s\a' "$1" "$READLINE_POINT" "$l"
  }
  __alterm_takes() {
    local no at n text; read -r no at n text <<<"$READLINE_LINE"
    READLINE_LINE= READLINE_POINT=0
    [[ $no == : && $at == +([0-9]) && ${#at} -lt 6 && $n == +([0-9]) && ${#text} == "$n" && $text != *[!A-Za-z0-9_./%-]* ]] &&
      printf -v READLINE_LINE %b "${text//%/\\x}" && READLINE_POINT=$at
    __alterm_says 2
  }
  __alterm_none() { READLINE_LINE= READLINE_POINT=0; }
  for m in emacs-standard vi-insert; do # each given $_ last, which so stays the user's
    bind -m $m -x '"\e[20;8;1~": __alterm_says 0 "$_"'; bind -m $m -x '"\e[21;8;1~": __alterm_says 1 "$_"'
    bind -m $m -x '"\e[23;8;1~": __alterm_none "$_"'; bind -m $m -x '"\e[24;8;1~": __alterm_takes "$_"'
    for k in 20 21 23 24; do bind -m $m "\"\e[$k;8~\": \"\e[$k;8;1~\""; done # as a search ends by a macro alone
  done
  for k in 20 21 23; do bind -m vi-command "\"\e[$k;8~\": \"i\e[$k;8~\""; done; unset m k
  PROMPT_COMMAND+=(__alterm_begins)
fi
```

zsh:

```zsh
if [[ -n $ALTERM_SESSION$SSH_TTY ]]; then
  __alterm_begins() { print -n '\e]133;E;;0;\a'; }
  __alterm_say() {
    local l=${BUFFER//\%/%25} o= c
    if [[ $l == *[[:cntrl:]]* ]]; then
      for c in ${(s::)l}; do (( #c < 32 || #c == 127 )) && printf -v c %%%02x $(( #c )); o+=$c; done; l=$o
    fi
    print -rn -- $'\e]133;E;'"$1;$CURSOR;$l"$'\a'
  }
  __alterm_say0() { __alterm_say 0; }; __alterm_say1() { __alterm_say 1; }; __alterm_none() { BUFFER= CURSOR=0; }
  __alterm_take() {
    local -a w=(${=BUFFER}); BUFFER= CURSOR=0
    [[ $#w == 4 && $w[1] == : && $w[2] == <0-65536> && $w[3] == ${#w[4]} && $w[4] != *[^A-Za-z0-9_./%-]* ]] &&
      printf -v BUFFER %b "${w[4]//\%/\\x}" && CURSOR=$w[2]
    __alterm_say 2
  }
  () { local w m; for w in say0 say1 none take; do zle -N __alterm_$w; done
    for m in emacs viins vicmd; do bindkey -M $m '\e[20;8~' __alterm_say0 '\e[21;8~' __alterm_say1 '\e[23;8~' __alterm_none '\e[24;8~' __alterm_take; done; }
  precmd_functions+=(__alterm_begins)
fi
```

fish:

```fish
if test -n "$ALTERM_SESSION$SSH_TTY"
    function __alterm_begins --on-event fish_prompt; printf '\e]133;E;;0;\a'; end
    function __alterm_say
        printf '\e]133;E;%s;%s;%s\a' $argv[1] (commandline -C) (string join %0a -- (string escape --style=url -- (commandline -b)))
    end
    function __alterm_take
        set -l l (commandline -b); commandline -r ''
        if test (count $l) = 1; and string match -qr '^: [0-9]{1,5} [0-9]{1,6} [A-Za-z0-9_./%-]+$' -- $l
            set -l w (string split ' ' -- $l)
            if test (string length -- $w[4]) = $w[3]
                commandline -r -- (string unescape --style=url -- $w[4]); commandline -C $w[2]
            end
        end
        __alterm_say 2
    end
    function __alterm_keys --on-event fish_prompt
        functions -e __alterm_keys # once, behind what sets the keys
        for m in default insert visual paste
            bind -M $m \e\[20\;8~ '__alterm_say 0'; bind -M $m \e\[21\;8~ '__alterm_say 1'
            bind -M $m \e\[23\;8~ 'commandline -r ""'; bind -M $m \e\[24\;8~ __alterm_take
        end
    end
end
```

- They bind `Ctrl+Alt+Shift` with `F9` to `F12` in the shell's editor, by which alterm asks for its line (`F9` and
  `F10`), empties it (`F11`) and has it take the one pasted (`F12`). A key of your own there gives way.
- They do nothing in a terminal that is not alterm's, but in a login over ssh, on a host that has them, whatever
  terminal that comes from: the shell there cannot tell. There they print at each prompt what other terminals pass over,
  and the four chords are bound.
- `set -o vi` or `editing-mode vi` may stay, and `enable-bracketed-paste` has to be on, as it is by itself. What tells
  that editor's mode in the prompt, `show-mode-in-prompt` with its two strings, may go: it is in insert mode always.

### What a program asks of alterm

- A color it did not set (OSC 4 and 10 to 19), a dark background or a light one by them, is that of the client
  that typed last in its pane. In a window those are `[colors]` and the cursor's, as `[cursor]` has it for the
  shape the program asked for, and new ones once the settings are read again. Nested it is the terminal's own, of
  its text, its background and its first sixteen: alterm asks for them as it starts and as the settings are read
  again, and is told of others where the terminal tells of a change. Of one that answers none, and for a program
  that asks before the answer is there, it is xterm's, light on black.
- That it may set the clipboard, as long as `program_copy` is on: so Neovim, from 0.12 on and with no other tool
  for it there, copies by OSC 52 with no setting of its own, over SSH too. That goes by the settings as the server
  read them, where the client has a `program_copy` read again at once.
- What the clipboard or the primary selection holds (OSC 52's question) is asked of the client that typed last in
  its pane, where `program_paste` is on: so Neovim's `"+p` pastes, over SSH too. Any program may then ask, on
  whatever machine an `ssh` reached, so it is off with nothing set. With it on a program is told that nothing is
  there, as with it off,
  - in a pane or a window without the focus: what is copied elsewhere meanwhile, as from a password manager, is
    none of its;
  - nested, as alterm asks no terminal for what it holds;
  - of a selection past 1 MiB, as a part of one is worse than none, and of one whose owner gives nothing within a
    second.

  What alterm pastes itself (`paste`) needs none of this.
- That it has RGB colors, scrolls lines into history and what its system is called: what Neovim over SSH and fish
  go by.

## Settings

One file, `alterm/alterm.toml` in the user's configuration directory
(`~/.config` on Linux and FreeBSD, `%AppData%` on Windows); `-config` reads
another, named from the directory alterm is started in. A key it does not set keeps its
default, and one alterm has no setting for, or a value it cannot use, is refused by name
and by its line. [`alterm settings`](#a-settings-file-brought-up-to-date) makes the file or
brings it up to date. Every key, at its default:

```toml
frontend = "auto"    # auto, window or nested
maximized = false    # whether the window opens filling its screen
vsync = true         # whether the window's frames wait for the screen's refresh
text_size = 24       # the pixels a line is tall as the window opens, from 7 to 96
fallback_fonts = []  # fonts for what Hack and DejaVu lack, in the window: a family's name each, or a file's whole path
system_fonts = true  # whether the system's fonts, found as a character first needs one, draw what those lack
pointer = "terminal" # nested, the pointer's taker: the terminal, or alterm
pointer_modifier = "shift" # held, takes the pointer from a program: ctrl, alt or shift
zoom_modifier = "ctrl" # held in the window, the wheel zooms: ctrl, alt or shift; empty, never
key_form = "full"    # nested, how the terminal is asked for keys: full, or legacy, as bytes
nested_chords = false # nested, whether [chords] count too; false, in the window alone
shell = ""           # the program a new session runs; empty, the user's shell
history = 100000     # the lines of history a session keeps, up to 1000000
program_copy = true  # whether a program may set the clipboard and the primary selection
program_paste = false # whether it may read them, in the window that has the focus, in the pane that has it
prefix = "ctrl_b"    # the key that leads a command; empty, the bindings alone
tap_time = 500       # the milliseconds ctrl_ctrl, Ctrl tapped twice, and its like may take, from 100 to 2000
repeats = []         # the commands of [bindings] whose keys repeat behind one prefix, by name: ["border_left", "border_right"]
repeat_time = 700    # the milliseconds the next press may take, from 100 to 5000

[bindings]           # each command's key after the prefix, or a list of keys; empty, none
new = "c"
next = "n"
prev = "p"
tab_last = ""        # the tab its group showed before
tab_1 = ""           # the first tab on the strip, and so on; past the last, nothing
tab_2 = ""
tab_3 = ""
tab_4 = ""
tab_5 = ""
tab_6 = ""
tab_7 = ""
tab_8 = ""
tab_9 = ""
tab_10 = ""
tab_name = ""
tab_close = ""
move_next = ""       # the tab a place on along the strip
move_prev = ""
move_group = ""      # the tab to the group typed, made where there is none; this one is shown still
split_right = ""
split_down = ""
focus_left = ""
focus_right = ""
focus_up = ""
focus_down = ""
swap_left = ""       # the pane and the one that focus_left goes to change places
swap_right = ""
swap_up = ""
swap_down = ""
border_left = ""
border_right = ""
border_up = ""
border_down = ""
fill = ""
rotate = ""
layout_beside = ""   # the tab's panes side by side
layout_below = ""    # one below another
layout_tiled = ""    # in rows of as many
layout_main = ""     # that with the focus in the left half, and the rest one below another beside it
sync = ""            # what is typed in one of the tab's panes typed in each, or no more
send_1 = ""          # the pane to the first tab on the strip, and so on
send_2 = ""
send_3 = ""
send_4 = ""
send_5 = ""
send_6 = ""
send_7 = ""
send_8 = ""
send_9 = ""
send_10 = ""
send_next = ""
send_prev = ""
send_new = ""        # the pane to a tab of its own
send_group = ""      # and to one in the group typed, as move_group has it
group_new = ""
group_name = ""
group_end = ""
group_next = ""
group_prev = ""
group_last = ""
group_find = ""
detach = "d"
kill = "&"
list = "s"
list_choose = "enter" # over the list alone, with no prefix, as line_up and line_down there
list_leave = "escape" # over the list alone too
page_up = "page_up"
page_down = "page_down"
line_up = "up"
line_down = "down"
top = "home"
live = "end"
select = ["[", "space"]
search_back = "?"
search_forth = "/"
prompt_prev = ""     # to the prompt before, where the shell marks its own, and to the one after
prompt_next = ""
failed_prev = ""     # to the last command that failed, and then to the one before it
output_select = ""   # what the last command printed selected, or the one scrolled back to
output_copy = ""     # that to the clipboard
command_select = ""  # its command line selected
command_copy = ""    # that to the clipboard
text_take = "enter"  # over a text typed on the strip alone, with no prefix
text_leave = "escape" # over that alone too
text_erase = "backspace" # over that alone too
copy = "y"
paste = "]"
paste_primary = "}"
copy_list = ""       # lists the copies kept, for one to be pasted, or by copy's key put on the clipboard
zoom_in = "="
zoom_out = "-"
zoom_reset = "0"
fullscreen = "f"
cursor_find = ""     # marks where the cursor is, for a moment
reload = ""          # reads this file again

# each command's key alone, in the window, and nested with nested_chords; or a list; empty, none
[chords]
new = "ctrl_shift_t"
next = "ctrl_tab"
prev = "ctrl_shift_tab"
tab_last = ""
tab_1 = ""
tab_2 = ""
tab_3 = ""
tab_4 = ""
tab_5 = ""
tab_6 = ""
tab_7 = ""
tab_8 = ""
tab_9 = ""
tab_10 = ""
tab_name = ""
tab_close = ""
move_next = ""
move_prev = ""
move_group = ""
split_right = ""
split_down = ""
focus_left = ""
focus_right = ""
focus_up = ""
focus_down = ""
swap_left = ""
swap_right = ""
swap_up = ""
swap_down = ""
border_left = ""
border_right = ""
border_up = ""
border_down = ""
fill = ""
rotate = ""
layout_beside = ""
layout_below = ""
layout_tiled = ""
layout_main = ""
sync = ""
send_1 = ""
send_2 = ""
send_3 = ""
send_4 = ""
send_5 = ""
send_6 = ""
send_7 = ""
send_8 = ""
send_9 = ""
send_10 = ""
send_next = ""
send_prev = ""
send_new = ""
send_group = ""
group_new = ""
group_name = ""
group_end = ""
group_next = ""
group_prev = ""
group_last = ""
group_find = ""
detach = ""
kill = ""
list = ""
list_choose = ""
list_leave = ""
page_up = "shift_page_up"
page_down = "shift_page_down"
line_up = "ctrl_shift_up"
line_down = "ctrl_shift_down"
top = "shift_home"
live = "shift_end"
select = "ctrl_shift_space"
search_back = "ctrl_shift_f"
search_forth = ""
prompt_prev = ""
prompt_next = ""
failed_prev = ""
output_select = ""
output_copy = ""
command_select = ""
command_copy = ""
text_take = ""
text_leave = ""
text_erase = ""
copy = "ctrl_shift_c"
paste = "ctrl_shift_v"
paste_primary = "shift_insert"
copy_list = ""
zoom_in = ["ctrl_=", "ctrl_+"]
zoom_out = "ctrl_-"
zoom_reset = "ctrl_0"
fullscreen = ""
cursor_find = ""
reload = ""

[select]             # each command's key in the mode that selects, or a list; empty, none
left = ["h", "left"]
right = ["l", "right"]
line_up = ["k", "up"]
line_down = ["j", "down"]
word_forth = ["w", "ctrl_right"]
word_back = ["b", "ctrl_left"]
word_end = "e"
line_start = ["0", "home"]
line_first = ["^", "_"]
line_end = ["$", "end"]
page_up = ["ctrl_b", "page_up"]
page_down = ["ctrl_f", "page_down"]
half_page_up = "ctrl_u"
half_page_down = "ctrl_d"
view_top = "H"
view_middle = "M"
view_bottom = "L"
top = ["g", "ctrl_home"]
live = ["G", "ctrl_end"]
select_cells = ["v", "space"]
select_lines = "V"
copy = ["y", "enter"]
drop = "escape"
leave = "q"
search_back = "?"
search_forth = "/"
search_next = ["n", "f3"]
search_prev = ["N", "shift_f3"]
prompt_prev = "["
prompt_next = "]"
failed_prev = ""
output_select = ""
output_copy = ""
command_select = ""
command_copy = ""

[line]               # a shell's line at its prompt, edited here and sent whole, where the shell has the README's lines for it
edit = "shell"       # by whose keys: the shell's own, or vi, those below
begins = "insert"    # the mode a line begins in: insert or command
clipboard = false    # whether what names no register goes by the clipboard
# the cursor's shape in each mode, drawn as [cursor] has that shape: block, underline or bar
cursor = { insert = "bar", command = "block", visual = "block", replace = "underline" }

[line.insert]        # keys ahead of [vi.insert]'s; a chord that neither has is the shell's
enter = "enter"
row_new = "alt_enter" # one more row
complete = "tab"     # the shell completes, and the line is back with the next key that types
history_prev = "up"  # a row up, and from the first one the line before in the shell's history
history_next = "down"
search = "ctrl_r"    # the shell's search: every key is its own until escape
redraw = "ctrl_l"    # the shell's, and the line is back at once
interrupt = "ctrl_c"
eof = "ctrl_d"       # of an empty line alone

[line.command]       # keys ahead of [vi.command]'s
enter = "enter"
row_new = ""
complete = ""
history_prev = ["k", "up"]
history_next = ["j", "down"]
search = ["/", "?"]
redraw = "ctrl_l"
interrupt = "ctrl_c"
eof = "ctrl_d"

[vi.insert]          # vi's keys, each one or several with a blank between, pressed one behind another
command = "escape"
erase = ["backspace", "ctrl_h"]
erase_word = "ctrl_w"
erase_line = "ctrl_u"
delete = "delete"
left = "left"
right = "right"
row_up = "up"
row_down = "down"
word_forth = "ctrl_right"
word_back = "ctrl_left"
line_start = "home"
line_end = "end"
literal = "ctrl_v"   # the next key as it types, a tab too
register = ""        # puts the one named behind it; vi's own, ctrl_r, is the search above

[vi.command]         # motions count behind an operator and in visual mode too
# a count's digits in their order, the first of them line_start where no count is begun
count = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9"]
left = ["h", "left", "backspace"]
right = ["l", "right", "space"]
row_up = ["k", "up"]
row_down = ["j", "down"]
word_forth = ["w", "ctrl_right"]
word_back = ["b", "ctrl_left"]
word_end = "e"
word_end_back = "g e"
blank_word_forth = "W" # a word up to the next blank
blank_word_back = "B"
blank_word_end = "E"
blank_word_end_back = "g E"
line_start = "home"
line_first = ["^", "_"]
line_end = ["$", "end"]
column = "|"
top = "g g"
bottom = "G"
find_forth = "f"     # and a character, as the three below
find_back = "F"
till_forth = "t"
till_back = "T"
find_again = ";"
find_other = ","
pair = "%"
delete = "d"         # an operator: a motion or an object behind it, or its last key again for whole rows
change = "c"
copy = "y"
lower = "g u"
upper = "g U"
swap_case = "g ~"
delete_one = ["x", "delete"]
delete_one_back = "X"
delete_to_end = "D"
change_to_end = "C"
copy_to_end = "Y"    # as Neovim has it; vi's own is the row
change_one = "s"
change_row = "S"
swap_case_one = "~"
replace_one = "r"
replace = "R"
put_behind = "p"
put_ahead = "P"
join = "J"
undo = "u"
redo = "ctrl_r"
again = "."
register = "\""      # and its name: a to z, A to Z, 0 to 9, -, _, + the clipboard, * the primary selection
insert = "i"
insert_first = "I"
append = "a"
append_end = "A"
open_below = "o"
open_above = "O"
visual = "v"
visual_rows = "V"
visual_again = "g v"
leave = "escape"     # what was begun of a command

[vi.visual]          # keys ahead of [vi.command]'s
other_end = "o"
delete = ["d", "x", "delete"]
delete_rows = ["D", "X"]
change = ["c", "s"]
change_rows = ["C", "S", "R"]
copy_rows = "Y"
lower = "u"
upper = "U"
swap_case = "~"
leave = "escape"

[vi.object]          # behind an operator and in visual mode
inner_word = "i w"
around_word = "a w"
inner_blank_word = "i W"
around_blank_word = "a W"
inner_double_quotes = "i \""
around_double_quotes = "a \""
inner_single_quotes = "i '"
around_single_quotes = "a '"
inner_back_quotes = "i `"
around_back_quotes = "a `"
inner_parens = ["i (", "i )", "i b"] # those around the cursor, or else the next ones
around_parens = ["a (", "a )", "a b"]
inner_brackets = ["i [", "i ]"]
around_brackets = ["a [", "a ]"]
inner_braces = ["i {", "i }", "i B"]
around_braces = ["a {", "a }", "a B"]
inner_angles = ["i <", "i >"]
around_angles = ["a <", "a >"]

# programs of your own, each by a name that [bindings] and [chords] then bind as a command's:
# name = { run = ["a program", "its argument"], place = "tab" }
[programs]

[on]                 # a command of [bindings], or a program of yours, run as something happens; empty, none
back = ""            # the first key, or press of the pointer, after so long with neither:
back_after = 600     # the seconds of that, from 1 to 86400
focus = ""           # another pane has the focus
ended = ""           # a command ended in a pane that is shown, of a shell that marks its own

[restore]            # the groups, tabs and panes, kept in a file and brought back by a server started where none runs
every = 60           # the seconds from one save to the next, up to 86400; 0, nothing is saved nor brought back
history = 0          # the last lines of each session kept with them, up to 1000000; 0, none

# programs run again in their panes, by name: what is typed to the pane's new shell, or a list,
# of which the first whose file is in the pane's directory, and whose args match those the program
# had, an expression for each: those are kept for no other, and {1} in run is the first of them:
# nvim = [{ file = "Session.vim", run = ["nvim", "-S"] }, { run = ["nvim"] }]
# ssh = { args = ["[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "{1}"] }
[restore.programs]

[copies]             # the last texts put on the clipboard, by you or a program, kept in memory alone, as one may be a password
kept = 0             # how many, up to 100; 0, none
bytes = 1048576      # and of how many bytes in all, up to 67108864: the oldest go first, and a longer one is not kept

[strip]              # the strip of tabs, and pieces of text beside them
row = "always"       # its row: always, or tabs, while there are two or more, or the one is synced
at = "foot"          # where that is: foot, or top
align = "left"       # the tabs: left, behind what is there, or center
# its colors: "bold #rrggbb on #rrggbb" or any part of that; empty, the window's or the
# terminal's own, swapped
style = ""
# the pieces at its left, each { text = "a text" }, { time = "%H:%M" }, { began = "%H:%M" }, when the
# last command did, or { run = ["a program", "its argument"], every = 1 }, a style and when beside
left = []
tab = { text = " {number}{ title}{marks} " } # a tab's piece
# the shown one's: with no text tab's; with no style the window's or the terminal's own
# colors, bold
shown = {}
bell = { style = "" } # over a tab's, where a bell rang
unseen = { style = "" } # over a tab's with output unseen, under the bell's
ended = { mark = "", style = "" } # over that, where a command ended unseen; the mark is among the tab's
failed = { mark = "", style = "" } # over that, where one did that failed
# over any tab's, the shown one's too, where what is typed in one of its panes is typed in each; the mark is among the
# tab's, or behind its text where that has none
synced = { mark = "=", style = "bold #ffffff on #cd0000" }
right = []           # the pieces at its right

[panes]              # the panes of a tab
# the lines between them: light, heavy, double or block; and with no style the window's or the terminal's own colors
line = { kind = "light", style = "" }
# over that, where one is at the pane with the focus: half too, of a cell, at its side; or band, solid and as thick
# across as upright; empty, as the others are; and nested another kind, or empty that one
focused = { kind = "", nested = "", style = "#00cd00" }
# what points into that pane from the middle of each of its lines: none; wedge, drawn on the line in the window, and
# nested a tee with a light stem; tee, of the line's own kind; or arrow, by the characters below
mark = "none"
# an arrow's characters by where it points, up to 5 along the line; empty, alterm's own
arrows = { up = "", down = "", left = "", right = "" }
dim = false          # whether the panes without the focus are dimmed
ground = ""          # the background of the one with the focus, "#rrggbb"; empty, as any other's
ground_unfocused = "" # and of the others; empty, the window's or the terminal's own
# the prompt of a command that failed, of a shell that marks its own: its lines' background, "#rrggbb"; empty, none
prompt_failed = { ground = "" }
label = []           # that one's program and dir, or either, on the line above it, or else on the one below
step = 5             # the cells a border moves by, from 1 to 100

[cursor]             # the cursor, as its program asks for it but for these
color = ""           # "#rrggbb"; empty, that of the text it is on, and nested the terminal's own
# over that, a shape's own color, and the shape it is drawn as: block, underline or bar; empty, as it is
block = { color = "", as = "" }
underline = { color = "", as = "" }
bar = { color = "", as = "" }
shape = ""           # where a program names none: block, underline or bar; empty, the terminal's own, in the window a block
blink = "program"    # whether it blinks: as its program asks, always or never
blink_time = 530     # in the window, the milliseconds it is shown, and then hidden, from 100 to 5000
blink_rest = 15      # in the window, the seconds it blinks for once it last moved, up to 3600; 0, without end
pane_unfocused = { shape = "none", color = "" } # in a pane without the focus: none, block or underline
window_unfocused = { shape = "", color = "" } # in a window without it: none, block, underline, bar or hollow; empty, as it is
# what cursor_find lights: the pane, and in it the cursor's row and column; and the milliseconds it does, from 100 to 10000
find = { pane = "#1c2630", lines = "#6b5300", time = 500 }

[links]              # a program's links, opened by a click
modifier = "ctrl"    # the key held with the click: ctrl, alt or shift
schemes = ["http", "https"] # the links opened; empty, none
opener = ["xdg-open"] # the program run, its arguments, and last the link's URI

[colors]             # the window's own, "#rrggbb" each
foreground = "#c0c0c0"
background = "#000000"
# the first sixteen: black to white, then each of them bright
palette = [
  "#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
  "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff",
]
```

On Windows `opener` is `["rundll32", "url.dll,FileProtocolHandler"]`, the chords of
`fullscreen` are `["f11", "alt_enter"]`. There, and on Wayland, a line is `text_size` pixels times the
screen's scale.

`[bindings]`, `[chords]`, `[select]` and, at [a line edited here](#a-line-edited-in-alterm), the tables of `[line]`
and `[vi]` hold every key alterm acts on but the prefix. A
command takes one key or a list of them, `new = ["c", "ctrl_c"]`, in place of those it
has by default. A key is one command's in each place it is pressed, and refused where the file has
two for the same:

- after the prefix, or alone where none is set: `[bindings]`
- alone, in the window and nested: `[chords]` where they count, and `[bindings]` where no
  prefix is set
- over a list: `line_up`, `line_down`, `list`, `copy_list`, `list_choose`, `list_leave` and `copy`
  of either
- over a text typed: `text_take`, `text_leave` and `text_erase` of either
- in the mode that selects by keys: `[select]`
- at a shell's line, `[line.insert]` and behind it `[vi.insert]` as it types, else `[line.command]` and
  `[vi.command]`. Behind an operator and in visual mode `[vi.object]` counts, there ahead of both `[vi.visual]`, and
  last what the line has of its own.

In those last a key may be several, one behind another with a blank between, `"g u"`, and none waits by the clock: so
one that begins as another does in the same table is refused too. An operator's own last key again is whole rows, `d d`
and `g u u`, which no setting has.

So `n` is `next` after the prefix and `search_next` in the mode, and `enter` chooses from
the list, takes a text and copies; `next = "c"` beside `new = "c"` is refused.

The file wins over a default: a key it gives, to a command, to a program or as the prefix, is taken
from any command that has it by default alone, and nothing is said. So `split_down = "-"` leaves
`zoom_out` none behind the prefix, and `next = "c"` alone leaves `new` none. In a file that has
[every key](#a-settings-file-brought-up-to-date) `zoom_out = "-"` is the file's own, and so refused. A
key that counts in two places at once goes to the first of these: the prefix, the mode's
own, `[bindings]` where no prefix is set, `[chords]`.

With `vsync = false` what a key changed is on the screen up to a whole refresh sooner, 17 ms at
60 Hz. A frame may then be shown torn where no compositor runs, and output without end costs
more CPU, as up to 250 frames a second are drawn whatever the screen shows. It counts on X11
where a GPU draws the window, though a GPU's driver may not heed it, and on Wayland, where it tears
nothing and helps a key that comes as other output is drawn alone. Elsewhere no frame waits.

`fallback_fonts` and `system_fonts` are [what draws](#fonts) a character that Hack and DejaVu lack.

`[colors]` are the window's own: those of text whose program names no color, or one of the
palette's first sixteen by its number, and of a list, a selection and, where `[strip]` names
none, the strip. A color a
program sets lies over them in its own session, and gives way to them once it is reset
(OSC 104, 110 and 111). A program that asks for one it did not set is told
[these](#what-a-program-asks-of-alterm). The window is all `background` until its first frame, and past its whole cells after
that, whatever a program sets.

A key is terminal's name for it (`ctrl_b`, `f1`, `page_up`, `escape`), `space`
or one character, after `ctrl_`, `alt_`, `shift_`, `super_`, `hyper_` or `meta_`
for each modifier held: `alt_n`, `ctrl_shift_c`, `super_1`. It matches so:

- A character is the one its key types unshifted, and a capital its letter with
  Shift; one typed only with Shift or AltGr, as `&`, matches as typed.
- Where the layout's own character is not ASCII, the key matches by its place
  in the US layout: `ctrl_b` is Ctrl+и on a Russian one.
- Caps Lock and Num Lock change nothing, the keypad's arrows, Enter and paging
  keys match as the main block's, and a modifier alone is no key.
- A modifier tapped twice is one, `ctrl_ctrl`, and so are `alt_alt`, `shift_shift`, `super_super`,
  `hyper_hyper` and `meta_meta`. Its second tap ends within `tap_time` of the first one's start, the left key
  or the right, with no other key, button or modifier pressed between or held with it. It may be bound
  wherever a chord may, `cursor_find = "ctrl_ctrl"`. The program sees the taps as it would without, and one
  that reads modifiers alone, as a game, does what it does by them besides. Nested, only a terminal that
  sends its keys in full tells of one.

A key pressed alone, a chord or any binding with no prefix, must not be a
character a program would read as text, and is the client's alone: `shift_page_up`
scrolls and leaves `page_up` to the program. Over the list and in the mode that selects
by keys any key may be bound, and over a text typed none that types.

### A key that repeats

```toml
repeats = ["border_left", "border_down", "border_up", "border_right", "next"]

[bindings]
border_left = "H"
border_down = "J"
border_up = "K"
border_right = "L"
```

Behind one prefix the keys of the commands that `repeats` names, or of [programs](#programs-that-keys-run), do them again
and again, as those that tmux's `bind-key -r` binds: `ctrl_b` and then `H H J` are three steps of a border.

- It ends `repeat_time` after the last step was done, or at any other key, which is as with no prefix: the program's, a
  chord's, or the prefix again. Till then the prefix shows on the strip, as it does ahead of any command.
- A key held repeats it too. So 700 ms are the default: X11 repeats a key held for 660, and past the time what it goes on
  with is typed to the program.
- A list and a text typed on the strip have every key as they come, whatever command asked for them.
- A chord of `[chords]` has no prefix and repeats by itself.

### Chords in a terminal

With `nested_chords = true` the keys of `[chords]` count nested too, in any terminal and over
SSH, those they have by default among them, and the program shown is sent none of them. The outer
terminal keeps some for itself, and which of the rest it can tell apart goes by how it sends them:

- In full, by the kitty keyboard protocol, which kitty and Alacritty have, asked for with
  `key_form = "full"`: every one.
- As bytes, with `key_form = "legacy"` in every terminal, and with `"full"` in one that lacks the
  protocol, as tmux and xterm do:
  - the arrows, `home`, `end`, the paging keys, `insert`, `delete` and `f1` to `f12`, with any of
    Ctrl, Alt and Shift: `alt_left`; but from kitty no `f3` with one of them
  - Alt with a letter, a digit, a mark or `space`, but `alt_[`, and with Shift and a letter, but
    `alt_shift_o`: `alt_x`, `alt_1`, `alt_shift_n`
  - Ctrl, or Ctrl and Alt, with a letter but `h`, `i`, `j` and `m`, or with `space`, `\`, `]`, `^`
    and `_`: `ctrl_alt_x`
  - `shift_tab`, and Alt with `tab`, `enter`, `backspace` or `escape`

As bytes any other comes as another key, or not at all. Alt, Shift and a digit come as what they
type, so the settings write `alt_!` for Alt+Shift+1, which counts in full and in the window as
well. `ctrl_shift_t` comes as `ctrl_t`, `ctrl_tab` as `tab` and `ctrl_alt_i` as `alt_tab`; `alt_[`
and `alt_shift_o` are lost, and Super is left out of any chord. A modifier tapped twice does not come.

Where the file binds a command in `[chords]` to keys none of which comes, the strip says so, once
and until a key: `chords.next: ctrl_shift_n comes as ctrl_n in this terminal`. It is not refused, as the
file is the window's too, and a list has a key for each: `next = ["ctrl_tab", "alt_right"]`. Of a
command left with the chords it has by default nothing is said, whether the file writes them or not. xterm
sends Alt with a letter as that only where its `metaSendsEscape` is on; and Escape is Alt with a
letter that comes at once behind it.

### Programs that keys run

```toml
[programs]
lock = { run = ["cmatrix", "-s"] }
shot = { run = ["import", "/tmp/shot.png"], place = "background" }

[bindings]
lock = "x"

[chords]
shot = "alt_s"
```

- A program has a name of yours, by which `[bindings]` and `[chords]` give it a key or a list of
  them, as they do a command. A name that is a command's is refused.
- `run` is the program and its arguments, as a list. It has no shell but one it names, and starts
  in the directory alterm was started in.
- `place = "tab"`, which it is where nothing is said, shows it in a tab of the group shown, named as
  the program is in the settings. By that name its key finds the tab where the group has it, from any
  client, and does nothing over it. As the program ends the tab goes, and the one shown before comes back;
  as alterm ends both stay, as every tab does.
- `place = "background"` runs it with no terminal, as a link's opener is run, and what it prints
  goes nowhere. Each press runs it once more, though the last run goes on, and none ends with
  alterm.
- One in a tab has its session's number in `ALTERM_SESSION`, and in `ALTERM_OVER` that of the pane its key was
  pressed over. One in the background has no session, and that pane's number in both.
- The strip says why one does not start, or in the background ends with an error, until a key:
  `programs.shot.run: exit status 1`.

So `x` after the prefix has cmatrix over the screen until any key is pressed.

### Settings read again

`reload = "r"` in `[bindings]` has `r` after the prefix read the file again, and the client be as
that has it by now: that client alone, and at once, but for these:

- `frontend`, `maximized`, `vsync`, `fallback_fonts` and `system_fonts` wait for alterm's next start, and
  `shell`, `history`, `program_paste` and `[restore]` for the server's, which `alterm replace` is too. The strip names
  those the file has otherwise than what runs.
- A `text_size` that is another is the text's at once; while it is the same a zoom stays.

A file that is refused changes nothing. The strip says what came of it until a key, and of a file
with more than one thing wrong the first:

```
settings read
settings read; at alterm's next start: fallback_fonts; at the server's: history
settings refused, line 41: bindings.kill: c is new's key
```

### Settings in Lua

The settings may be a script in Lua too, `alterm.lua` beside `alterm.toml`, or beside a file that `-config` names one
of its name: `work.lua` for `work.toml`. It wins over that file where it sets a key, and neither needs the other. It
is run by the Lua the machine has, 5.4 or later (`lua5.4` on Ubuntu, `lua` on Arch, `lua54` on FreeBSD), which alterm
does not bring: where there is none the strip says that the script is there and not read, and the file stands.

Its globals are the settings, by the same names and in the same shapes, a list in braces as a table is:

```lua
text_size = 28
prefix = "ctrl_a"
fallback_fonts = { "Noto Sans CJK SC" }

bindings.split_right = "|"
bindings.split_down = "_"
bindings.focus_left = "h"
bindings.focus_right = "l"
bindings.cursor_find = "ctrl_ctrl"
bindings.reload = "r"
bindings.lock = "x"
programs.lock = { run = { "cmatrix", "-s" } }

panes.line = { kind = "light", style = "#5a5a5a" }
panes.focused = { kind = "heavy", nested = "double", style = "#00ffff" }
panes.mark = "wedge"
panes.label = { "program", "dir" }

cursor.bar = { color = "#2ee66b", as = "block" }
cursor.block = { color = "#ffb000" }
cursor.window_unfocused = { shape = "hollow" }

strip.align = "center"
strip.style = "on #262626"
strip.left = {
  { text = " {group} ", style = "bold #87d787" },
  { text = " PREFIX ", style = "#000000 on #87d787", when = "prefix" },
}
strip.tab = { text = " {number}{:name}{ marks} ", style = "#87d7d7" }
strip.shown = { text = "[{number}{:name}]", style = "#000000 on #87d787" }
strip.right = { { time = "%F %T ", utc = true, style = "#afd7d7" } }
```

- A key read is as it stands so far: `text_size = text_size + 4`. A list is set whole, not by what is in it.
- A name of your own is `local`. Any other that no setting has is refused by its line, as is a value.
- A key it gives to a command is taken from one that has it in the file, as the file's is from a default.
- `shell`, `history`, `program_copy`, `program_paste` and `[restore]` are refused in it: the server goes by them, and
  reads the settings file alone.
- A script that is refused sets nothing: the file stands as alterm starts, and all is as it was as the settings are
  [read again](#settings-read-again), which runs it anew. The strip says why until a key:
  `alterm.lua, line 12: unknown key "cursor.colour"`.

#### A function in a setting's place

Where one of these takes a value a script may give a function, which alterm calls for it. A cursor whose color changes
as it stands, and rests after 15 s:

```lua
local colors = { "#ff5f5f", "#ffaf5f", "#ffff5f", "#5fff87", "#5fafff", "#af87ff" }
cursor.color = function(p)
  if p.still > 15000 then return colors[1] end
  return colors[p.still // 120 % #colors + 1], 120   -- asked again in 120 ms
end
```

A ground for each host:

```lua
local grounds = { db1 = "#2a1414", web1 = "#14202c", web2 = "#14202c" }
panes.ground = function(p) return grounds[p.host] end
```

A piece of the strip, in red where the last command failed:

```lua
strip.right = {
  { text = function(p) return " " .. p.program .. " " .. p.dir:match("[^/]*$") .. " " end,
    style = function(p) return (p.status or 0) > 0 and "bold #ffffff on #af0000" or "#87d7d7" end },
  { time = "%H:%M " },
}
```

`cursor_find` by itself after a long idle, over programs that fill the screen alone:

```lua
local wide = { nvim = true, htop = true }
on.back = function(p) if wide[p.program] then alterm.run("cursor_find") end end
```

A key that runs commands of alterm's:

```lua
programs.work = { run = function(p)
  alterm.run("split_right")
  if p.cols > 160 then alterm.run("split_right") end
  alterm.run("rotate")
end }
bindings.work = "W"
```

- For a color: `panes.ground`, `panes.ground_unfocused`, `cursor.color` and `color` of `block`, `underline` and `bar`.
  For a text and a style: `text` and `style` of a piece in `strip.left` and `strip.right`. For commands: `run` of a
  program of yours, and what [happens](#what-happens). Anywhere else a function is refused.
- It is given a table of what is known of the pane with the focus, for a ground of its own pane, by the names that
  [`alterm facts`](#panes-by-a-script) has: `pane`, `group`, `tab`, `tab_name`, `cols`, `rows`, `program`, `title`,
  `dir`, `host`, which a pane on this machine has empty, and of a shell that has [its lines](#a-shells-lines)
  `command`, `status`, `began` and `took`. A cursor's has `still` too, the milliseconds since it moved, and that of
  what happens `idle`, the seconds since the last key.
- It is called again as any of that is another, and with a second value after as many milliseconds, 16 at least.
  With no value the setting has the file's.
- A color is refused if it is none, as in the file. A text is shown as it is, its braces and all, less what no cell
  holds: a title is a program's own, and so may be anything. A host is what the shell there says it is.
- `alterm.run` runs a command by its name in `[bindings]`, or a program of yours, once the function is done, each
  behind what the one before did. What you type next waits for that.
- No key and no frame waits for a function. One that takes half a second is ended, as is one that is wrong: the strip
  says its line, and its setting has the file's value until the settings are read again. One that cannot be stopped so
  is ended by force after a second, and its script with it.
- A script has Lua's own functions for texts, tables and numbers, and none that reaches a file, a program, the network,
  the clock or a pane's text. It and all it keeps have 64 MiB.

#### What happens

```toml
[on]
back = "cursor_find"
back_after = 600
```

- `back` runs a command, or a program of yours, at the first key or press of the pointer after `back_after` seconds
  with neither, `focus` as another pane has the focus, and `ended` as a command ended in a pane that is shown, once a
  second at most.
- A program in a pane can say that a command ended when none did. So no command that pastes, ends something or has what
  is typed go to other panes is taken: `paste`, `paste_primary`, `copy_list`, `sync`, `kill`, `tab_close`, `group_end`.
- What is run so has nothing else happen.

### A settings file brought up to date

`alterm settings` makes the file where there is none, every key at its default and with its comment, and
adds to one that is there each key it lacks, where the list above has it. The file reads after it as it
did before, and it says what it did by the lines the file has then, or with `-n` what it would do:

```
/home/user/.config/alterm/alterm.toml:
  line 3: vsync added
  line 40: bindings.search_take renamed, bindings.text_take now
  line 71: bindings.zoom_out added, less what the file gives another
  line 212: links.old left, which alterm has no setting for and refuses
```

- Each value and each comment of the file's stays, though its lines end in LF from then on, and a key that
  has another name by now has that in its place. What alterm has no setting for is left as it is, to be
  taken out by hand.
- A command comes with the keys it has in that file: where `split_down = "-"` has taken `zoom_out`'s that
  is added as `zoom_out = ""`.
- A file refused for anything else is left as it is, and what is wrong is told by its line.
- No other command writes the file, and none needs it up to date: a key it lacks has its default.

What a file with every key means:

- A default that a later alterm changes does not reach it: it has the old one, as a value of its own. A
  key taken out of the file has alterm's default again, whatever that is by then.
- A key given to two commands is refused by its line, where one of them has it only as the default the
  file writes too: `split_down = "-"` beside `zoom_out = "-"`. Which of them is to have it is for the file
  to say, as with `zoom_out = ""`.
- So the bindings of [tabs, panes and groups](#tabs-panes-and-groups) go in the lines that are there, and
  not behind them in a table of their own, which the file has already.

### Fonts

What Hack and DejaVu lack, CJK, a Nerd Font's icons, or another script, is drawn by the fonts that are
installed, with nothing set. The first such character has them looked for, never a start: it is ▯ for
some hundredths of a second, longer where the disk is to be read, and then drawn. The fonts are those in
`~/.local/share/fonts` and `~/.fonts`, in `fonts` under each of `$XDG_DATA_DIRS`, and in
`/usr/local/share/fonts` and `/usr/share/fonts`; on Windows the user's and the machine's. Fontconfig's
`fonts.conf` is not read. One installed since is found at alterm's next start.

- An icon is a Nerd Font's, whichever is there, each in its one column and as large as fits it.
- Of many fonts that have a character
  [a rule](https://github.com/lixenwraith/font#the-fonts-of-a-system) takes one, the same each time: one that
  has most of the characters beside it too, upright, of a regular weight and with no serifs.
- An ideograph has its Japanese form where Noto Sans CJK draws it. `fallback_fonts` names another.
- An emoji is drawn in the text's color, by a font that has an outline for it, as Symbola. Noto Color
  Emoji, whose glyphs are all pictures, draws none.

`fallback_fonts` names those to be asked first, in their order, each by its family's name, in whatever
case, or by its file's whole path, on Windows with `/` or `\\`: a TrueType or an OpenType font, `.ttf` or
`.otf`, or a collection of them. A character is drawn by the first that has it, in the one style of its
face, of a family the one nearest to a regular. For Chinese in its Simplified forms:

```toml
fallback_fonts = ["Noto Sans CJK SC"]
```

`system_fonts = false` leaves the system's out: only those of `fallback_fonts` are asked, and nothing is
looked for. A family that `fallback_fonts` names is looked for among them all the same, as the window
opens.

A collection holds several faces: `#` and a number after the path take one, counted from 0,
and without them the first is taken. A path may hold a `#` of its own, as the whole of it is
tried as a file first. The number is the file's own order, which an update of the font can change, as a
name does not. Fontconfig's `fc-scan` lists a file's faces by it; one from 65536 up is a style of a
variable font, and no face:

```
fc-scan --format '%{index} %{fullname[0]}\n' /usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc
```

A font that does not open is left out, and a number its file has no face for never takes
the first: the strip names it and says why, of the first such font alone and until a key.

### The panes

The lines at the pane with the focus are in a style of their own, `focused`, and may be of another kind than
the others, with a mark in the middle of each that points into that pane. A kind and a mark are told apart
with no color at all:

```toml
[panes]
line = { kind = "light", style = "#5a5a5a" }
focused = { kind = "heavy", nested = "double", style = "#00ffff" }
mark = "wedge" # or tee, or arrow
```

- The kinds are `light`, `heavy`, `double`, `block`, all of a cell, and at that pane `half`, the half of the cell
  at its side. Lines of two kinds are joined where Unicode has a rune for both. Where it has none, as for most
  joints of a light line and a double one, the lines of that pane close at its corner, and the other ends beside.
- `band`, for that pane too, is solid and of one thickness: a whole cell upright, and across half of one, the half at
  the pane's side, which the window draws to the pixel. The others go on from it. Between two panes side by side it is
  the same whichever has the focus: there `ground` or a mark tells.
- Nested a band is of half blocks, and a line that goes on from it begins as one in its own color. Where `TERM` names
  a console or a VT, of 16 colors at most, or `NO_COLOR` is set, it is a whole cell across too. That is a blank in
  reverse video, so a terminal of plain ASCII shows it as well, and with `line = { kind = "block" }` every line. No
  terminal says that it has many colors and no half block: `nested = "block"` is for one.
- `nested` is a kind for that pane's lines nested alone: a console's font may draw a heavy line as a light one.
- A mark stands in the middle of its line, or right beside what is there: where another line joins it, or `label`.
  A side too short for one has none. Of two panes the line between is that pane's alone with a mark, a `half` or a
  `band`, and else either's by its halves.
- `tee` is a tee of the line's own kind, whose stem touches the pane.
- `wedge` stands on the line and ends clear of the text beside it, at any size: the window draws it with the line,
  as no character does both. Nested it is a tee with a light stem, `╧` on a double line, which any font has; and so
  it is in a window that was open as the settings came to have it, until alterm's next start.
- `arrow` is a character, by itself a small triangle, to which a heavy line thins. `arrows` has your own in its
  place, one or up to 5 that lie along the line, from the left or from the top: `up` stands on the line below
  the pane, `right` on the one at its left. The window has them where Hack, DejaVu or a file of
  [a font of the system's](#fonts) does, and shows them in an editor as it does on the line.

```toml
arrows = { up = "^", down = "v", left = "<", right = ">" }          # any terminal at all
arrows = { up = "▲", down = "▼", left = "◄", right = "►" }          # larger, at the text's edge
arrows = { up = "┷", down = "┯", left = "┨", right = "┠" }          # a light stem on a heavy line
arrows = { up = "◢◣", down = "◥◤", left = "\ue0b2", right = "\ue0b0" } # Powerline's at the sides, which Hack has
arrows = { up = "🭯", down = "🭭", left = "🭮", right = "🭬" }          # half a cell: Noto Sans Symbols 2, or a terminal that draws them
```

`[panes]` has more that tells that pane from the others, off until it is set:

```toml
[panes]
dim = true                 # the text of the others at half its brightness, or as the terminal dims it
ground = "#14202c"         # a background for the one
label = ["program", "dir"] # on its line, " vim ~/src "
```

- `ground` is that of every cell a program gave no background of its own, written or not, and of a pane that is
  alone in its tab too; `ground_unfocused` is the others'. One a program sets for its screen (OSC 11) is over it. The window's pixels past its last
  whole cell are of the ground of a pane that is alone there, and beside others in the window's `background`.
- `label` stands on the line above the pane, or else on the one below. A pane that has others at its sides
  alone has neither, and so no label.
- A pane alone in its tab, or filling it, has no label, and none beside it to dim.

Of a shell that has [its lines](#a-shells-lines) the prompt of each command that failed can have a ground of its
own, in every pane, live and scrolled back:

```toml
[panes]
prompt_failed = { ground = "#4a1212" }
```

- It is that of the prompt's lines and the command line's, to the pane's edge. What the prompt gives a ground of its
  own keeps that.
- A line is shown as it is and has its ground some milliseconds later, as the server is asked for it.
- A clear takes the ends of the commands on the screen with it, and so what is known of those above it.

### The cursor

A cursor is a block, a line under its cell or a bar at its left, as its program asks (DECSCUSR), and
`[cursor]` says how each is drawn. So a shell in vi's mode tells which one by a color. bash does with this
in `~/.inputrc`, a bar while it inserts and a block for its commands:

```
set show-mode-in-prompt on
set vi-ins-mode-string "\1\e[6 q\2"
set vi-cmd-mode-string "\1\e[2 q\2"
```

```toml
[cursor]
bar = { color = "#2ee66b", as = "block" } # a bar is two pixels wide at the default text_size, and a block all of its cell
block = { color = "#ffb000" }
pane_unfocused = { shape = "block", color = "#555555" }
window_unfocused = { shape = "hollow" }
```

- A program may set the color itself (OSC 12), which is then its cursor's ahead of these, till it gives it back.
- `color` is every shape's that has none of its own. The text beside a bar, or over a line, stays as it is, and
  a block's is in its background's color, or white or black where that would hide it. With none set the cursor
  is of the text's color, or in the window white or black where that is too near its background.
- Nested, `color` counts in a terminal that takes OSC 12, as xterm, kitty, Alacritty, those of VTE and tmux do:
  another keeps its own. Of a shape that is the terminal's own to choose it is `color` alone.
- `shape` is that of a program that names none, as most: with it empty a block in the window, and nested
  whatever the terminal has, which `blink` then leaves as it is.
- `blink = "always"` or `"never"` counts nested too, and its times in the window alone. It blinks there from
  its last move on, for `blink_rest` seconds, and costs nothing once it rests.
- `pane_unfocused` shows where the cursors of the other panes are, as one does in no other way; their color
  counts nested too.
- `window_unfocused` is over all of that while the window has not the focus: `hollow`, a line around the cell, is
  what most terminals show then.
- The cursor of the mode that selects by keys, and of a text typed on the strip, is alterm's own: it has the
  colors, blinks as `blink` says and is no other shape.
- A program that hides the cursor and draws one of its own, as some that fill the screen do, is not reached by
  any of this.

`cursor_find`, bound as any command is, shows where it is for the time `find` has, in a window and nested
alike. Its pane is lit but where a program gave cells a background of their own, as a theme does; the row and
the column of the cursor are lit over whatever is there; and it blinks, whatever `blink` says. Then all is as
it was. Hidden by its program, or above a view scrolled back, it has neither, and the pane alone is lit.

### The strip

What stands on the strip is pieces, `left`'s from its first cell on, `right`'s up to its last,
side by side with nothing between, and the tabs between them, each `tab`'s piece and the one
shown `shown`'s. A piece is a table with one of `text`, `run`, `time` and `began`, and those of the tabs
have `text`:

- `text`, which may hold names in braces: `{host}`, the machine's name up to its first dot,
  `{prefix}`, the key that leads a command, `{group}`, the name of the group shown, `{status}` and
  `{took}`, of [the last command](#the-last-command-on-the-strip), and `{mode}` and `{keys}`, of
  [the line edited](#the-mode-of-a-line-on-the-strip). In `tab` and
  `shown` they are `{number}`, the tab's place, by which `tab_1` shows it, `{title}`, the title set by the
  program of its pane with the focus, `{name}`, the name the tab was given or else that program's, each 24
  cells of it at most, and `{marks}`, the `!`, `#`, `-`, `Z`, `=` and `+` above.
- `run`, a program and its arguments, and with it `every`, the seconds from one time it is run
  to the next, from 1 to 86400: the piece is the first line it prints, as a terminal shows it, in
  the colors and styles SGR gives it there ([below](#commands-on-the-strip)).
- `time`, a clock, by the machine's own zone or with `utc = true` UTC. It has these of `strftime`'s
  letters: `%Y` and `%y` the year, `%m`, `%b` and `%B` the month, `%d`, `%e` and `%j` the day, `%a`,
  `%A` and `%u` the weekday, `%G` and `%V` ISO 8601's year and week, `%H`, `%I` and `%p` the hour,
  `%M`, `%S`, `%F` for `%Y-%m-%d`, `%T` for `%H:%M:%S`, `%R` for `%H:%M`, `%s` the seconds since
  1970, `%z` and `%Z` the zone, and `%%` a percent sign. No program is run for it, and alterm wakes
  for it as its text changes and no more.
- `began`, when the last command did, in the same letters.
- `style`, `"bold #rrggbb on #rrggbb"`, the text's color and then its ground's, or any part of
  that alone. A color it leaves out is the strip's own, and one that the strip's `style` leaves
  out the window's or the terminal's.
- `when = "prefix"`: the piece shows while the prefix waits for a command's key, and is blank
  cells of its width otherwise, so that nothing beside it moves. With no such piece the
  prefix's name shows then, before what is at the right. `when = "failed"`, `"passed"` or `"runs"`: it
  shows as the last command did or does, and otherwise takes no cell; and so by a line that is edited
  `"insert"`, `"command"`, `"visual"`, `"replace"` or `"shell"`. A tab's has `prefix` alone.

`synced` is a tab's in which what is typed in one pane is typed in each: its style lies over any other the tab has, the
shown one's too, and its mark is among `{marks}`, or behind a text that has none. Such a tab shows whatever its `when`
is. With `mark = ""` the style alone tells, and with neither the lines between its panes.

A blank or a sign beside a name in its braces shows only as the name has something to show:
`{ title}` leaves no blank where a tab has no title, and `{ marks}` parts them from the text
before. A brace that is text is typed twice.

```toml
[strip]
align = "center"
style = "on #262626"
left = [
  { text = " {group} ", style = "bold #87d787" },
  { text = " PREFIX ", style = "#000000 on #87d787", when = "prefix" },
]
tab = { text = " {number}{:name}{ marks} ", style = "#87d7d7" }
shown = { text = "[{number}{:name}]", style = "#000000 on #87d787" }
bell = { style = "bold #ff8787" }
right = [{ time = "%F %T ", utc = true, style = "#afd7d7" }]
```

- `center` is the middle of the whole strip, from which the tabs move only where what is at a
  side needs their cells.
- As it narrows, the tabs but the one shown lose their title and name, then what is at the right
  gives way from its first cell on, so that its last piece stays the longest, then tabs do, and
  what is at the left last.
- A message or a text typed takes the tabs' place, behind the number and the marks of the one shown where that is
  synced, and what it needs of the right's. Where the
  view stands, scrolled back or in the mode, is said before what is at the right, in the shown
  tab's style.

#### The last command on the strip

Where the shell has [its lines](#a-shells-lines) these tell of the last command in the pane with the focus, or of
the one that is scrolled back to:

```toml
[strip]
right = [
  { text = " {took} ", when = "runs", style = "#000000 on #d7af5f" },
  { text = " {status} ", when = "failed", style = "bold #ffffff on #af0000" },
  { text = " {took}", when = "failed", style = "#ff8787" },
  { text = " {took}", when = "passed", style = "#87d787" },
  { began = " from %H:%M ", style = "#808080" },
]
ended = { mark = "*", style = "#87d787" }
failed = { mark = "x", style = "#ff8787" }
```

- `{status}` is the shell's number, 0 to 255, and nothing while a command runs. One that a signal ended has 128
  and the signal's: 130 behind a Ctrl+C, 137 behind a `kill -9`. It has no name, as a program may end with such a
  number by itself, and git does with 129.
- `{took}` reads `340ms`, `3.4s`, `37s`, `1m02s`, `2h05m` and `3d04h`, cut and not rounded. While a command runs it
  counts in whole seconds, and from an hour on in minutes, and alterm wakes for that and no more.
- One that runs shows so in the frame that has its start.
- Scrolled back they tell of the command that the view's first line is of, and in the mode of the one its cursor is
  at: how it ended, how long it took and when it began, as far back as history goes. Live they are the last one's.
- `ended` is for a tab in which a command ended while no client showed it, before this one started among them, and
  `failed` over that where one failed: a style over the tab's, under `bell`'s, and a mark behind the `#`, any text,
  of which there is none until it is set. Both go as any client shows the tab.

#### The mode of a line on the strip

Where [a shell's line is edited in alterm](#a-line-edited-in-alterm) these tell of the one in the pane with the focus:

```toml
[strip]
right = [
  { text = " {keys} ", when = "command", style = "#87d7d7" },
  { text = " {mode} ", when = "insert", style = "bold #000000 on #2ee66b" },
  { text = " {mode} ", when = "command", style = "bold #000000 on #ffb000" },
  { text = " {mode} ", when = "visual", style = "bold #000000 on #87afff" },
  { text = " {mode} ", when = "shell", style = "bold #ffffff on #5f5f5f" },
]
```

- `{mode}` is the word that `when` has for it: `shell` while the line is lent to the shell, as it completes or searches.
- `{keys}` is what was pressed of a command so far, `2d` or `"a`.

#### Commands on the strip

```toml
[strip]
right = [
  { run = ["/home/user/bin/status", "-sgr"], every = 1 },
  { run = ["sh", "-c", "uptime | sed 's/.*load/ load/'"], every = 60 },
]
```

- A command is run as the strip comes, and then as the clock comes to each whole multiple of its
  `every`: one of 60 as each minute begins.
- It has no shell but one it names, no terminal and nothing to read, and what it says of errors
  goes nowhere. It is found as a shell finds one, but a `~` is no directory to it.
- Its place is empty until it prints, and shows a line once that ends or the program does. What
  goes on after that line is not read.
- One still running as its time comes again is not started twice. One that runs for more than
  10 s is ended, and with it what it started: its place is then empty until it prints.
- Where one does not start its place is empty, and the strip says why, once and until a key.
- Nothing is run while the strip has no row of its own, nor does a clock go then, and each client
  runs its own.

## Building

Go 1.27.5 or later, and no C compiler: every build of alterm has cgo off.

```
make release   bin/alterm           both front ends
make gui       bin/alterm-gui       the window wherever it is started
make nested    bin/alterm-nested    the terminal alone: no window, no purego
make core      bin/libaltcore.so    the core in Go as a C library: takes a C compiler
make install                        what release built, put where it is found: below
make verify    the gates: every build, vet, the tests, what each build links,
               and where there is a C compiler the core's suite on its library
```

`SIMD=0` leaves out `GOEXPERIMENT=simd`, under which terminal compares cells as
vectors.

## Installing

For the machine, on Linux and FreeBSD, by GNU make or FreeBSD's:

```bash
make release
```

```bash
sudo make install
```

A script of [settings in Lua](#settings-in-lua) needs Lua 5.4 or later, which is installed apart from alterm.

`make install` compiles nothing, and puts `bin/alterm` and what goes with it under `PREFIX`, which is
`/usr/local`; `DESTDIR=<directory>` has it under that, for a package. Then, or after any update:

- `alterm settings`, by each user, has their settings file made, or
  [brought up to date](#a-settings-file-brought-up-to-date): an install as root touches no user's.
- `alterm replace` puts the alterm installed in the place of one's server that runs, its sessions kept.

`make install` by a user who is not root is for that user alone: `PREFIX` is `~/.local` then, and their
settings file is seen to as well. zsh looks for a completion in no directory of a user's own: the install
says what `~/.zshrc` takes. Under `PREFIX`:

```
bin/alterm
share/applications/alterm.desktop                    the entry that a desktop starts alterm by, in a window
share/icons/hicolor/scalable/apps/alterm.svg         its icon
share/bash-completion/completions/alterm
share/zsh/site-functions/_alterm
share/fish/vendor_completions.d/alterm.fish
share/man/man1/alterm.1
share/licenses/alterm/                               alterm's license, and that of the window's fonts
```

`make uninstall`, with the same `PREFIX` and `DESTDIR` and by the same user, takes away all of that and
leaves every settings file. On Windows there is no install: `alterm settings` makes the settings file there
too.

## Layout

- `core`: the boundary; `core/coretest`: its suite; `core/vt`: the core in Go;
  `core/clib`: a core from a C library; `core/capi`: the core in Go as one
- `wire`: the protocol's messages and their bytes
- `pty`: a program on a pseudo-terminal
- `server`: the sessions and the socket
- `client`: a connection, the tree of groups, tabs and panes, and its copy of each screen shown
- `view`: the screens of a tab's panes and the strip of tabs, laid out in cells
- `edit`: texts, and vi's commands on them
- `lua`: a script of settings, run by the machine's Lua
- `config`: the settings, `alterm.toml` with every one at its default, and the paths
- `cmd/alterm`: the command
- `bench`: the whole path's measurements
- `package`: what an install puts beside the binary

[AGENTS.md](AGENTS.md) holds the rules a change keeps to.
