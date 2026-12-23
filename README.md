# alterm

A terminal emulator in Go, fast above all and small in settings. A server owns
the shells and their screens; a window, or the terminal alterm was started from,
is a client of it, so a session outlives the window that showed it and is found
again from another. Tabs, windows and sessions differ in how they look, not in
what they do.

It is built on [lixenwraith/terminal](https://github.com/lixenwraith/terminal):
the cell, the encoder that draws a client nested in another terminal, and the
window. The CPU draws; a GPU is used only where one is there already.

## Status

v0.17.0 is a terminal emulator end to end, its shells behind the server and its
client nested in a terminal or in the window:

- `core`: the boundary an emulator core is driven through, flat enough for a
  core in another language behind a C ABI ([doc/core.md](doc/core.md)).
- `core/coretest`: the conformance suite any core passes: cases by tier,
  checked against tmux, the properties any input holds a core to, and a
  terminal program's frames read back cell for cell.
- `core/vt`: a core in Go, which passes the suite to tier 2.
- `wire`: the messages of a client and the server ([doc/wire.md](doc/wire.md)).
- `pty`: a program on a pseudo-terminal on Linux and FreeBSD, read through Go's
  poller.
- `server`: the sessions, on a socket in a directory the user's alone, each
  client sent one update in flight and each program its input as its modes ask;
  `alterm -server` detaches it and it ends with its last session
  ([doc/server.md](doc/server.md)).
- `client`, `view`, `config`: a client that reaches or starts the server and
  shows its sessions as tabs, nested or in the window, scrolled back through
  history and selected by the pointer, its keys bound by one settings file
  ([doc/client.md](doc/client.md)).
- `cmd/alterm`: the command and its three builds.
- `bench`: the whole path measured, a program's bytes to a nested client's
  frames, a key to the screen and an idle session, beside tmux
  ([doc/bench.md](doc/bench.md)).

[doc/todo.md](doc/todo.md) holds what is owed: the rest of a terminal's
sequences, and what waits on terminal.

## Speed

Nested on a terminal that takes every byte at once, each process on a core of
its own of a 4-vCPU VM: a session takes a program's text as fast as the
pseudo-terminal carries it, 88 to 100 MB/s, 11 to 13 times tmux nested alike,
and a full-screen program's frames at 125 MB/s; a key reaches the screen in
0.74 ms, tmux's in 0.48; idle, neither the server nor the client wakes, nested or
in a window.
[doc/bench.md](doc/bench.md) holds the tables and where the time goes.

## Front ends

A client draws in one of two places and is the same program in both:

- In a window, on Linux and FreeBSD through X11 and on Windows.
- Nested: in the terminal alterm was started from, as tmux draws, so a session
  is reached over SSH from any terminal.

`alterm` picks by where it was started, a terminal or a desktop; `-window` and
`-nested` ask for one, as the `frontend` setting does. What differs:

- Nested, frames are sent only as fast as the terminal takes them, and the
  terminal reports the pointer only while the program shown asks for it, so its
  own selection and wheel work otherwise; `pointer = "alterm"` gives the pointer
  to alterm, as in the window, and only then are a program's links shown and opened.
  A link opens where alterm runs: over SSH, on the far machine. A terminal may keep
  Ctrl with a click for itself, as xterm does for a menu: `links.modifier` names
  another key.
- Nested, a paste is the terminal's own, and the paste commands say so. A copy is
  sent to the terminal (OSC 52), which may be set to refuse it and never says:
  tmux takes one with `set-clipboard on`, xterm with `allowWindowOps`.
- Nested, the size of the text and full screen are the terminal's own, and the
  commands for them do nothing. On X11 the window manager is asked for full screen,
  and one that has none leaves the window as it is.
- A cursor a program asks to blink is the terminal's to blink nested; in the
  window it blinks for 15 s after it last moved, then rests shown.
- The window draws every style in Hack, blinking text steady and a wide rune as
  U+FFFD across its two cells; nested, the terminal draws each its own way, and
  `fallback_fonts` is nothing to it.
- Windows has no primary selection: a selection reaches the clipboard by the
  copy command alone, `paste_primary` pastes the clipboard, and the middle button
  nothing.
- The commands follow a prefix key in both. A window also binds them to the
  chords other terminals have, which nested the outer terminal keeps; with
  `prefix` set empty the commands' keys are pressed alone, in both.
- Nested, the outer terminal is asked for its keys in full for as long as the
  client runs (the kitty keyboard protocol). One without it folds chords into
  a byte: `ctrl_i` is `tab`, `ctrl_shift_c` is `ctrl_c`.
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
alterm                 show the newest session, or a new one where none runs
alterm attach <id>     show session id
alterm new [command]   show a new session running command, the shell with none
alterm ls              list the sessions
alterm kill <id>       end session id
```

Each session shown is a tab on the strip at the foot: its number and the title
its program set, the one shown lit, `!` where a bell rang in another, and `+` where
its program, and not you, made the last copy to the clipboard or the primary
selection. The window, or the terminal alterm is nested in, takes the shown one's
title and its cursor's shape and rings with its bell, five times a second at most;
a terminal has its own title and shape back as the client ends. A visual bell,
terminfo's `flash`, reverses the screen of the session shown. A client ends as
its last tab goes, as its window is closed or as its X server goes away; the
sessions it left go on, and `alterm` shows them again from any terminal. A palette,
a foreground and a background a program sets (OSC 4, 10 and 11) color its own
session alone. The commands, after the prefix, `ctrl_b`:

- `c` a new session, `n` the next and `p` the one before
- `d` detach: the session shown goes on, its tab goes
- `&` kill: the session shown ends
- `s` the server's sessions, to show one: over them, with no prefix, `up` and
  `down` choose, `enter` shows the one chosen, and `escape` or `s` leaves
- `page_up` and `page_down` scroll history a page back and forth, `up` and
  `down` a line, `home` to the oldest line held, `end` back to the live screen
- `y` copies the selection to the clipboard, `]` pastes the clipboard and `}`
  the primary selection; the strip says so where a selection is too long to copy,
  over 512 KiB in a terminal or some 16 MB in the window on X11
- `=` and `-` the window's text a size larger and smaller, `0` the size it opened
  at, and `f` full screen and back
- the prefix again sends it to the program; any other key drops it

The prefix's name shows at the strip's end while it waits for a command's key.
Scrolled back, the strip shows the lines back of those held, the view holds its
place as lines arrive and as the window or its text changes size, the keys that
scroll need no prefix, and any key the program reads takes the view back to the
live screen on its way to it.

In the window these chords need no prefix:

- `ctrl_shift_t` a new session, `ctrl_tab` the next, `ctrl_shift_tab` the one
  before, `ctrl_shift_w` detach
- `ctrl_shift_c` copies the selection, `ctrl_shift_v` pastes the clipboard and
  `shift_insert` the primary selection
- `shift_page_up`, `shift_page_down`, `ctrl_shift_up`, `ctrl_shift_down`,
  `shift_home` and `shift_end` scroll, and are the program's on the alternate
  screen, which has no history
- `ctrl_=` or `ctrl_+`, which is Ctrl with Shift and that key, and `ctrl_-` step the
  text's size, `ctrl_0` takes it back to the one it opened at, and on Windows `f11` or
  `alt_enter` fills the screen

A line of the window's text is 24 pixels tall as it opens (`text_size`), and the zoom
steps through 12, 16, 24, 48, 72 and 96: those Hack is drawn at in whole pixels, a
size between two being the smaller stretched, its edges gray. A zoom lasts as long as
its window.

In the window, where the program shown does not take the pointer, or with Shift
held where it does (`pointer_modifier`): the wheel scrolls history, or with Ctrl
held (`zoom_modifier`) steps the text's size; a drag selects by the cell, a double
press by the word and a triple by the line, scrolling on held at the top or below
the screen; a selection is the primary selection as it is made; the middle button
pastes the primary selection; and a click with Ctrl held (`links.modifier`) opens
the link shown.

The link under the pointer, one a program prints as such (OSC 8), is shown until a
key: its cells underlined, or not where its program underlines them, and its URI
on the strip. A program wrote that URI, so a link opens only where `links.schemes`
lists its scheme, and `links.opener` is run with the URI as one argument, through no
shell. One that holds a control character opens nowhere, nor on Windows one that
holds a space or a quote, where each program splits its command line its own way. The
strip says why one does not open.

## Settings

One file, `alterm/alterm.toml` in the user's configuration directory
(`~/.config` on Linux and FreeBSD, `%AppData%` on Windows); `-config` reads
another. A key it does not set keeps its default, and a key alterm has no
setting for is refused by name. Every key, at its default:

```toml
frontend = "auto"    # auto, window or nested
text_size = 24       # the pixels a line is tall as the window opens, from 12 to 96
fallback_fonts = []  # font files for what Hack lacks, in the window; none opens yet
pointer = "terminal" # nested, the pointer's taker: the terminal, or alterm
pointer_modifier = "shift" # held, takes the pointer from a program: ctrl, alt or shift
zoom_modifier = "ctrl" # held in the window, the wheel zooms: ctrl, alt or shift; empty, never
key_form = "full"    # nested, how the terminal is asked for keys: full, or legacy, as bytes
shell = ""           # the program a new session runs; empty, the user's shell
history = 10000      # the lines of history a session keeps, up to 1000000
program_copy = true  # whether a program may set the clipboard and the primary selection
prefix = "ctrl_b"    # the key that leads a command; empty, the bindings alone

[bindings]           # each command's key after the prefix, or a list of keys; empty, none
new = "c"
next = "n"
prev = "p"
detach = "d"
kill = "&"
list = "s"
list_choose = "enter" # over the list alone, with no prefix, as line_up and
list_leave = "escape" # line_down there
page_up = "page_up"
page_down = "page_down"
line_up = "up"
line_down = "down"
top = "home"
live = "end"
copy = "y"
paste = "]"
paste_primary = "}"
zoom_in = "="
zoom_out = "-"
zoom_reset = "0"
fullscreen = "f"

[chords]             # each command's key alone, in the window, or a list; empty, none
new = "ctrl_shift_t"
next = "ctrl_tab"
prev = "ctrl_shift_tab"
detach = "ctrl_shift_w"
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
copy = "ctrl_shift_c"
paste = "ctrl_shift_v"
paste_primary = "shift_insert"
zoom_in = ["ctrl_=", "ctrl_+"]
zoom_out = "ctrl_-"
zoom_reset = "ctrl_0"
fullscreen = ""

[links]              # a program's links, opened by a click
modifier = "ctrl"    # the key held with the click: ctrl, alt or shift
schemes = ["http", "https"] # the links opened; empty, none
opener = ["xdg-open"] # the program run, its arguments, and last the link's URI
```

On Windows `opener` is `["rundll32", "url.dll,FileProtocolHandler"]`, the chords of
`fullscreen` are `["f11", "alt_enter"]`, and a line is `text_size` pixels times the
display's scale.

`[bindings]` and `[chords]` hold every key alterm acts on but the prefix. A command
takes one key or a list of them, `new = ["c", "ctrl_c"]`, in place of those it has by
default, and a key two commands name is refused.

`fallback_fonts` names each file by its whole path, on Windows with `/` or `\\`, and a
character Hack lacks is drawn by the first that has it. A collection holds several faces:
`#` and a number after the path take one, counted from 0, and without them the first is
taken. A path may hold a `#` of its own, as the whole of it is tried as a file first. Noto
Sans CJK's first face draws Japanese forms, and its Simplified Chinese is
`"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc#2"`. The number is the file's own
order, which an update of the font can change. Fontconfig's `fc-scan` lists a file's
faces by it; one from 65536 up is a style of a variable font, and no face:

```
fc-scan --format '%{index} %{fullname[0]}\n' /usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc
```

A font that does not open is left out, and a number its file has no face for never takes
the first: the strip names it and says why, of the first such font alone and until a key.
Today that is every one, as the engine that reads them is not built yet.

A key is terminal's name for it (`ctrl_b`, `f1`, `page_up`, `escape`), `space`
or one character, after `ctrl_`, `alt_`, `shift_`, `super_`, `hyper_` or `meta_`
for each modifier held: `alt_n`, `ctrl_shift_c`, `super_1`. It matches so:

- A character is the one its key types unshifted, and a capital its letter with
  Shift; one typed only with Shift or AltGr, as `&`, matches as typed.
- Where the layout's own character is not ASCII, the key matches by its place
  in the US layout: `ctrl_b` is Ctrl+и on a Russian one.
- Caps Lock and Num Lock change nothing, the keypad's arrows, Enter and paging
  keys match as the main block's, and a modifier alone is no key.

A key pressed alone, a chord or any binding with no prefix, must not be a
character a program would read as text, but over the list, and is the client's
alone: `shift_page_up` scrolls and leaves `page_up` to the program.

## Building

Go 1.27.5 or later, and no C compiler: every build has cgo off.

```
make release   bin/alterm          both front ends
make gui       bin/alterm-gui      the window wherever it is started
make nested    bin/alterm-nested   the terminal alone: no window, no purego
make verify    the gates: every build, vet, the tests, what each build links
```

`SIMD=0` leaves out `GOEXPERIMENT=simd`, under which terminal compares cells as
vectors.

## Layout

- `core`: the boundary; `core/coretest`: its suite; `core/vt`: the core in Go
- `wire`: the protocol's messages and their bytes
- `pty`: a program on a pseudo-terminal
- `server`: the sessions and the socket
- `client`: a connection and its copy of each screen
- `view`: a session's screen and the strip of tabs, laid out in cells
- `config`: the settings and the paths
- `cmd/alterm`: the command
- `bench`: the whole path's measurements

[AGENTS.md](AGENTS.md) holds the rules a change keeps to.
