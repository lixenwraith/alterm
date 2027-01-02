# Settings

alterm reads one file, `alterm.toml`. Every setting has a default, so the file may be missing or hold only the lines you
change. This page explains each setting; [alterm.toml.default](../alterm.toml.default) lists all of them at their
defaults, a comment on each. Beside it are [alterm.toml.tmux](../alterm.toml.tmux), with [tmux's keys](#tmuxs-keys) and
its look, and [alterm.toml](../alterm.toml), as alterm's author has it.

- [How do I…](#how-do-i): short answers
- [The file](#the-file): where it is, how it is read, what a mistake looks like
- `[features]` [what alterm adds](#what-alterm-does) to a plain terminal, each turned off by itself
- Look: `[window]` [window and text](#window-and-text), `[fonts]` [fonts](#fonts), `[colors]` [colors](#colors),
  `[cursor]` [cursor](#the-cursor), `[panes]` [panes](#the-panes),
  `[overlay]` [the keys window, lists and menus](#the-keys-window-lists-and-menus), `[strip]` [strip](#the-strip)
- Programs: `[session]` [programs in a pane](#programs-in-a-pane), `[clipboard]` [clipboard](#the-clipboard),
  `[pointer]` [pointer](#the-pointer), `[links]` [links](#links), `[programs]` [your own](#programs-that-keys-run),
  `[on]` [events](#run-something-when-something-happens), `[restore]` [sessions kept](#sessions-kept)
- Keys, `[keys]` and its tables: [how a key is written](#keys), [every command](#every-command),
  [keys without the prefix in a terminal](#keys-without-the-prefix-in-a-terminal)
- `[line]` and `[vi]`: [the shell's line](#the-shells-line)
- [Settings in Lua](#settings-in-lua)

## How do I…

Each of these is a complete example. TOML takes a `[table]`, and a key in it, once: so where your file has the table
already, as one made by `alterm settings` has every one, change the key there. Then
[read the file again](#settings-read-again).

**Stop the bell from ringing?**

```toml
[session]
bell = false
```

A tab whose bell rang is still marked with `!`. The `bell` in `[strip]` is another setting: it is only that tab's style.

**Find the key of something, or what a key does?** `f1` opens [the keys window](usage.md#the-keys-window).

**Give a program a key that alterm takes, as `f1`?** Once, by the prefix and `i` ahead of it
([more](usage.md#send-a-key-to-the-program)); and every key without the prefix, for good:

```toml
[features]
passthrough = true
```

**Have a plain terminal, for a tmux of my own say?** Turn off [what alterm adds](#what-alterm-does) to that:

```toml
[features]
groups = false
tabs = false
panes = false
strip = false
sessions = false
```

**Have several sets of tabs, as sessions of tmux's?** Those are [groups](usage.md#groups-tabs-and-panes): each has a name
and tabs of its own. The prefix and `C` makes one, `alt_down` and `alt_up` go to the others.

**Have the cursor always blink, or never?**

```toml
[cursor]
blink = "always" # or "never"; "program" leaves it to the program
blink_time = 500 # milliseconds shown, then as long hidden
blink_rest = 0   # never come to rest; 15 stops blinking 15 seconds after the cursor last moved
```

**Change the size of the text, or the font of what Hack lacks?**

```toml
[window]
text_size = 17

[fonts]
fallback = ["Noto Sans CJK SC"]
```

**Set colors?** These, and the sixteen of a [palette](#colors):

```toml
[colors]
foreground = "#383a42"
background = "#fafafa"
```

**Use tmux's keys?** Copy [the file that has them](#tmuxs-keys), or take the prefix alone:

```toml
[keys]
prefix = "ctrl_b"
```

**Reload the file with a key?** The prefix and `r` does.

**Give a command another key, or free one that alterm takes?** The line has all the keys of its command:

```toml
[keys.tab]
new = "prefix c" # and no more ctrl_shift_t
```

**Have the strip at the top, and only with two tabs or more?**

```toml
[strip]
row = "tabs"
at = "top"
```

**Keep programs away from the clipboard?**

```toml
[clipboard]
program_copy = false
```

**Not have the last sessions back after a reboot?**

```toml
[restore]
every = 0
```

**Change the title of the window?** It is the title that the program in the pane sets, and `alterm` where none does. A
title goes with the program that set it, so one that a shell on another machine set is gone once its `ssh` ends. Name a
tab yourself with the command `tab.name`.

**Find out what is wrong with my file?** The strip names the first line at fault as alterm starts. `alterm settings -n`
names them all, and changes nothing.

## The file

- **Where**: `~/.config/alterm/alterm.toml` on Linux and FreeBSD (`$XDG_CONFIG_HOME` is used),
  `%AppData%\alterm\alterm.toml` on Windows. `alterm -config FILE` reads another.
- **With none there**, and no `alterm.lua` either, alterm reads `alterm.toml` in the directory it is started in, to try
  one with no install, and the strip says so. That file may name programs to run: before you start alterm in a directory
  that others filled, have a file of your own, if an empty one. One that another user owns, or that anybody may write, is
  passed over. `alterm settings` makes and changes yours alone.
- **To make one**: `alterm settings` writes it with every key at its default and a comment on each.
- **A mistake**: a key alterm does not know, or a value it cannot use, is refused by its name and line. alterm starts
  all the same, without that and with all else the file has, and the strip says the first line at fault, until a key:
  `settings, line 41: keys.pane.close: prefix c is already tab.new's; the rest is used`. `alterm settings -n` tells
  each. A reload changes nothing then, but [in an older window](#settings-read-again), and a command for a script,
  `alterm ls`, ends with the lines.
- Of a file that does not parse, as with a bracket left open, **nothing** is used, and alterm has its defaults. What a
  wrong guess could not take back is not done: where the settings of `[restore]` are among those refused, the sessions
  from before are [left for the next start](usage.md#sessions-across-a-restart), and with `program_copy` refused no
  program sets the clipboard.
- **Order**: any. Each setting is in a table, and TOML gives every line below a `[table]` to that table. The same may be
  written in one line, `window.text_size = 17`, ahead of the first `[table]`.
- **Which one wins**: [alterm.lua](#settings-in-lua), then `alterm.toml`, then the defaults.

### Settings read again

An open window keeps the settings it began with. After [`alterm update server`](usage.md#an-update) it is an older alterm
than the server, to which a setting that only the newer one has is unknown: its strip says so, and a reload takes what it
knows. `alterm update client` has it be the new one, with the settings as they are by then.

As it gets the focus a window looks whether the file, or the [script](#settings-in-lua) beside it, is another than the one
it read, and reads it then; so does a nested client whose terminal tells of the focus. Nothing looks at any other time. The
command `alterm.reload` reads it at once. Edited in a pane of the same window, the file waits for that command's key,
`prefix r`, as the focus never left. This client is then as the file has it, but for these:

- after a restart of alterm: `[window]` `frontend`, `maximized` and `vsync`, and `[fonts]`
- as the server starts again, or by `alterm update`: `[session]` `shell` and `history`, `[clipboard]` `program_paste`,
  `[restore]`, and `[features]` `sessions`. The server says what of them it has not read, to a window that opens later
  too, and which file it read where that is another than the window's, as with `-config`: those settings are that one's.

The strip says what came of it, until a key:

```
settings read
settings read; after a restart of alterm: fonts.fallback
settings read; the server has not read these yet: session.history; it does when it restarts
settings read; no key opens the keys window here: see keys.prefix, keys.alterm in alterm.toml
settings refused, line 41: keys.pane.close: prefix c is already tab.new's
```

A `text_size` that did not change leaves a zoom as it is.

### A settings file brought up to date

After an update `alterm settings` adds each key your file lacks, at its default, and keeps all your values and comments.
It says what it did by line; `-n` says it and writes nothing:

```
/home/user/.config/alterm/alterm.toml:
  line 3: window.vsync added
  line 171: keys.window.zoom_out added, less what the file gives another
  line 212: links.old left, which alterm has no setting for and refuses
```

- The file means the same after it as before. Its lines end in LF from then on.
- A command is added with the keys it has in your file: where `split_down = "prefix -"` took a key of `zoom_out`, that is
  added with its other one.
- A file that is refused is left as it is.
- You never have to run it. But a file that has every key also keeps the old default of one that a later alterm changes;
  take the line out to follow alterm's.

**A file from before v0.50.0** had other tables, `[bindings]` and `[chords]` among them. alterm starts by what it meant,
and the strip says so until you run `alterm settings`, which writes it anew: alterm's own file, in its order and with its
comments, with every value yours had. The file as it was is kept beside, as `alterm.toml.old`, with your comments. A
script in Lua it leaves to you.

## What alterm does

`[features]` has what alterm adds to a plain terminal, each on by default but the last. The
[keys window](usage.md#the-keys-window) turns them on and off too, and
[usage.md](usage.md#alterm-as-a-plain-terminal) says how what is left goes on.

- `groups`: groups of tabs, like tmux's sessions. Without them each window has its own tabs.
- `tabs`: more than one tab in a window.
- `panes`: more than one pane in a tab.
- `strip`: the row with the tabs. Without it a message, or a text that is typed, stands over the last row until it is
  done with.
- `sessions`: programs keep running when a window closes, and a server that starts [brings back](#sessions-kept) what
  the last one had. Without it closing a window ends its programs, and `[restore]` does nothing.
- `passthrough`, off by default: keys without the prefix, as `f1`, `alt_1` and `ctrl_shift_t`, go to the program. A
  command that has no other key is run from the keys window. What opens that stays where nothing behind the prefix does.
  The keys in a list, while you type a text and while you select are none of these. Off, alterm takes each key that both
  it and the program have.

A command that needs what is off has no key: that goes to the program. It is in no menu and not in the keys window, and
a script that runs it is told `panes are turned off`. The commands of the shell, as `alterm split`, go by `alterm.toml`
alone, and not by the script beside it.

## Window and text

`[window]`:

- `frontend`, `"auto"`: `"window"`, `"nested"` in the terminal alterm is started from, or by where that is. The switches
  `-window` and `-nested` go before it. With `"window"` here alterm is nested all the same where it is started from a
  terminal and no display is there to open a window on, as over ssh, and on a text console always. Only `-window`
  insists.
- `maximized`, `false`: whether the window opens filling its screen. A compositor that tiles windows takes no word of
  it.
- `text_size`, `24`: how many pixels tall a line is, from 7 to 96. A cell is half as wide: 24 gives 12 by 24, and 17
  gives 8 by 17. On Wayland and Windows it is multiplied by the screen's scale.
- `zoom_modifier`, `"ctrl"`: held, the wheel zooms the text: `"ctrl"`, `"alt"`, `"shift"`, or `""` for none.
- `vsync`, `true`: whether a frame waits for the screen's refresh. With `false` a key shows up to 17 ms sooner at 60 Hz;
  a frame may tear on X11 with no compositor, and endless output costs more CPU. It is used where a GPU draws, and on
  Wayland.

Nested, the terminal has the size of its text, and these do nothing but `frontend`.

## Fonts

`[fonts]`: the window draws text in Hack, which it brings along with DejaVu Sans Mono. What both lack (CJK, a Nerd Font's icons,
other scripts) comes from the fonts installed on the system, with nothing set.

- `system`, `true`: whether those are looked for. Their directories are `~/.local/share/fonts`, `~/.fonts`,
  `fonts` under each of `$XDG_DATA_DIRS`, `/usr/local/share/fonts` and `/usr/share/fonts`. Fontconfig's files are not
  read.
- `fallback`, `[]`: fonts to ask first, in order. Each is a family's name in any case, or a file's whole path:
  `.ttf`, `.otf` or a collection of them.

```toml
[fonts]
fallback = ["Noto Sans CJK SC", "/home/user/.fonts/HackNerdFont-Regular.ttf"]
```

- The main font cannot be changed: it is Hack.
- A character no font has is ▯. Fonts are first looked for as such a character comes, so it may be ▯ for a moment. One
  installed since is found once alterm starts again.
- Of several fonts with a character [a rule](https://github.com/lixenwraith/font#the-fonts-of-a-system) takes one, the
  same each time. Ideographs have their Japanese form where Noto Sans CJK draws them; name another family for others.
- An emoji is drawn in the text's color, by a font with outlines, as Symbola. Noto Color Emoji has pictures alone and
  draws none.
- A number behind a collection's path, `/path/NotoSansCJK-Regular.ttc#2`, takes one of its faces, from 0.
  `fc-scan --format '%{index} %{fullname[0]}\n' FILE` lists them.
- A font that does not open is left out, and the strip says why.

## Colors

`[colors]` are the window's own. Nested, colors are the terminal's.

```toml
[colors]
foreground = "#a9b1d6"
background = "#1a1b26"
palette = [ # the 16 of a terminal: black, red, green, yellow, blue, magenta, cyan, white, then each of them bright
  "#32344a", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#ad8ee6", "#449dab", "#787c99",
  "#444b6a", "#ff7a93", "#b9f27c", "#ff9e64", "#7da6ff", "#bb9af7", "#0db9d7", "#acb0d0",
]
```

- These are the defaults, TokyoNight's. xterm's are in [alterm.toml.tmux](../alterm.toml.tmux).

- Everywhere a color is `"#rrggbb"`. A **style**, as the strip and the lines between panes have, is
  `"bold #rrggbb on #rrggbb"`: the text's color, then the ground's, or any part of that. What it leaves out is what lies
  under it.
- A program may set colors for its own session (OSC 4, 10 and 11). They are used until it gives them back.

## The cursor

A program asks for a shape: a block, a line under the cell, or a bar at its left. `[cursor]` says how each is drawn.

```toml
[cursor]
bar = { color = "#2ee66b", as = "block" } # what asks for a bar gets a green block
block = { color = "#ffb000" }             # and a block is orange
window_unfocused = { shape = "hollow" }
```

- `color`, `""`: for every shape that your file gives none of its own. Empty is the color of the text it is on, and nested the
  terminal's own. A color that the program sets (OSC 12) goes before these.
- `block`, `underline`, `bar`, each `{ color = "", as = "" }`: that shape's color, and the shape it is drawn as instead.
  By default a block, as Neovim has in normal mode, is `"#7dcfff"`, and a bar, as it has to insert, `"#9ece6a"`.
- `select`, `{ color = "#bb9af7" }`: the cursor's color in
  [the mode that selects](usage.md#select-with-the-keys-and-search); empty, as any other.
- `typing`, `{ color = "#ff9e64" }`: its color while you type a text to alterm, as a search, a name or in the keys window;
  empty, as any other. It is a block there and blinks, but with `blink = "never"`.
- `shape`, `"bar"`: the shape where a program asks for none, as a shell without vi mode. Empty is a block in the window, and
  nested the terminal's own.
- `blink`, `"program"`: as the program asks, `"always"` or `"never"`. Most programs, Neovim among them, ask for a steady
  cursor.
- `blink_time`, `530`: the milliseconds shown, and then hidden, from 100 to 5000. In the window alone.
- `blink_rest`, `15`: the seconds after the cursor last moved for which it blinks; `0` never rests. In the window alone.
- `pane_unfocused`, `{ shape = "none", color = "" }`: the cursors of the other panes: `none`, `block` or `underline`.
- `window_unfocused`, `{ shape = "", color = "" }`: while the window has not the focus: `none`, `block`, `underline`,
  `bar`, `hollow`, or empty for no change.
- `find`, `{ pane = "#1c2630", lines = "#6b5300", time = 500 }`: what the command `alterm.cursor_find` lights: the pane, the
  cursor's row and column, and for how many milliseconds.

A shell in vi mode can tell its modes by these. bash does with this in `~/.inputrc`, a bar to insert, a block for
commands, and a bar in emacs mode:

```
set show-mode-in-prompt on
set vi-ins-mode-string "\1\e[6 q\2"
set vi-cmd-mode-string "\1\e[2 q\2"
set emacs-mode-string "\1\e[6 q\2"
```

- bash then tells of `set -o vi` and `set -o emacs` as you type them. Without these lines it tells of neither, and the cursor
  stays as `shape` has it. `set +o vi` turns bash's line editing off, and its modes with that: it tells of nothing any more.
- A user with no `~/.inputrc`, as root may be, has those of `/etc/inputrc`, on FreeBSD `/usr/local/etc/inputrc`.
- What a full-screen program asked for, as Neovim, goes with it: the shell's own shape is back.
- Nested, the terminal blinks its cursor, at its own speed, and a color is used where it takes OSC 12, as xterm, kitty,
  Alacritty, tmux and those of VTE do.
- A program that hides the cursor and draws its own is reached by none of this.
- The cursor of the mode that selects, and of a text typed to alterm, keeps its shape whatever `as` says.

## The panes

`[panes]` says how the panes of a tab are told apart.

```toml
[panes]
line = { kind = "light", style = "#5a5a5a" }
focused = { kind = "band", style = "#00ffff" }
ground = "#14202c"
label = ["program", "dir"]
```

- `line`, `{ kind = "light", style = "#444b6a" }`: the lines between panes: `light`, `heavy`, `double` or `block`.
- `focused`, `{ kind = "band", nested = "", style = "bold #00ffff" }`: the lines at the pane with the focus. Beside those kinds
  there are `half`, half a cell at its side, and `band`, solid and as thick across as upright. An empty kind is
  `line`'s; `nested` is another kind for a terminal.
- `mark`, `"none"`: what points into that pane from the middle of its lines: `tee`, `wedge` or `arrow`.
- `arrows`, `{ up = "", down = "", left = "", right = "" }`: the characters of `arrow`, up to 5 each; empty, alterm's
  own.
- `dim`, `false`: whether the other panes are dimmed.
- `ground`, `"#202030"`: the background of the pane with the focus, and `ground_unfocused`, `""`, of the others.
- `prompt_failed`, `{ ground = "#3b1219" }`: a background for the prompt of each command that failed, of a shell that has
  [its lines](shell.md#a-shells-lines).
- `selection`, `"#1a1b26 on #f5c2e7"`: the style of what is selected. It is drawn in a window, and nested where the
  terminal has true color. Elsewhere, and empty, a selected cell has its own two colors swapped.
- `label`, `[]`: `"program"`, `"dir"` or both, written on that pane's line.
- `step`, `5`: how many cells `layout.border_left` and its like move a border by, from 1 to 100.

Good to know:

- The two default grounds are a dark theme's: with colors of a light one, your settings' or nested the terminal's, they
  are not drawn. A ground of your own always is.
- A ground is that of every cell a program gave none of its own. One that a program sets for its screen (OSC 11) is over
  it.
- Two kinds that Unicode has no joint for, as most of a light and a double line, end beside each other.
- `wedge` and `band` are drawn by the window; nested, and in a window that was open as you set them, a tee and half
  blocks stand in their place until alterm's next start.
- A terminal of 16 colors or `NO_COLOR` shows a band a whole cell thick. For one that has many colors and no half blocks
  set `nested = "block"`.
- A pane alone in its tab, or filling it, has no lines, and so no mark and no label; nor has one with panes only at its
  sides a label.

Arrows of your own:

```toml
[panes]
mark = "arrow"
arrows = { up = "^", down = "v", left = "<", right = ">" }             # any terminal at all
# arrows = { up = "▲", down = "▼", left = "◄", right = "►" }           # larger, at the text's edge
# arrows = { up = "◢◣", down = "◥◤", left = "\ue0b2", right = "\ue0b0" } # Powerline's at the sides, which Hack has
```

## The keys window, lists and menus

The keys window, the lists and the menus stand in a frame over the panes, which go on behind it. `[overlay]` has their
colors, each a style as [everywhere](#colors):

```toml
[overlay]
border = { kind = "double", style = "#87d787" }
text = "#d0d0d0 on #1c1c1c"
shadow = "" # none
```

- `border`, `{ kind = "rounded", style = "#7aa2f7" }`: the line around it: `rounded`, `light`, `heavy`, `double` or
  `ascii`.
- `text`, `"#c0caf5 on #1f2335"`: what it says, and the ground of all of it.
- `muted`, `"#9aa5ce"`: what is said beside; `accent`, `"bold #7dcfff"`: titles; `key`, `"bold #e0af68"`: a key.
- `selected`, `"on #2e3c64"`: the row chosen; `input`, `"on #292e42"`: the text typed.
- `thumb`, `"#7aa2f7"`, and `track`, `"#3b4261"`: the scroll bar's part in view, and the rest of it.
- `shadow`, `"#414868 on #15161e"`: the cells that it shades below and at the right.

What a pane in the list is told apart by has the strip's colors: `unseen` for output unseen, `failed` for a command that
failed, and `ended` for a program that is no shell.

What you leave empty is chosen for you: of the text's two colors, or with no `text` of the terminal's sixteen. Nested in
a terminal of 16 colors those alone are drawn, and with `NO_COLOR` none. There, as on a text console, a color of the
settings or of a program is the one of the sixteen that has its hue, and a text that would not be read on what is under it
is brighter, darker, black or white; one of the sixteen that a program names stays that.

## The strip

`[strip]` is the row with the tabs, and pieces of text at its left and right.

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
right = [{ time = "%F %T ", utc = true, style = "#afd7d7" }]
```

- `row`, `"always"`: or `"tabs"`, a row only while there are two tabs or more, or the one is synced. Over one the strip
  comes over the last line, or the first, only while it has something to say.
- `at`, `"foot"`: or `"top"`.
- `align`, `"left"`: where the tabs are: behind the left pieces, or `"center"`.
- `style`, `"#a9b1d6 on #262626"`: the strip's own; empty is the window's or the terminal's colors, swapped.
- `left`, `[]`, and `right`, `[]`: lists of [pieces](#pieces).
- `tab`, `{ text = " {number}{ title}{marks} ", style = "#87d7d7" }`: a tab, and `shown`,
  `{ style = "#000000 on #87d787" }`, the one shown. With no text that has `tab`'s, with an empty style the strip's
  colors in bold. What your file leaves out of a tab's `{ }` stays the default.
- Styles over a tab's own, for what happened there since it was shown:
  - `bell`, `{ style = "" }`: its bell rang. This is only the look; [`bell`](#programs-in-a-pane) in `[session]` turns
    the sound off.
  - `unseen`, `{ style = "bold #ff8787" }`: it has output you have not seen.
  - `ended`, `{ mark = "*", style = "#9ece6a" }`: a command ended there, and `failed`,
    `{ mark = "x", style = "#f7768e" }`: one that failed. A mark is any text among the tab's marks.
  - `synced`, `{ mark = "=", style = "bold #ffffff on #cd0000" }`: what is typed in one of its panes goes to each.
- `hidden`, `{ mark = "*", style = "bold #000000 on #d7af00" }`: over the shown tab's, while the terminal shows nothing of
  what is typed in the pane with the focus, as where a password is read. One asked for behind an `ssh` it cannot tell.

### Pieces

A piece is a table with one of these, and beside it a `style` and a `when` if you want them:

- `text`: any text. A name in braces is filled in; a brace that is text is typed twice.
  - anywhere: `{host}`, `{group}`, `{prefix}`; `{status}` and `{took}` of
    [the last command](#the-last-command-on-the-strip); `{mode}` and `{keys}` of [the line edited](#the-shells-line)
  - in `tab` and `shown`: `{number}`, `{title}` that the program set, `{name}`, yours or else the program's, and
    `{marks}`
  - A blank or a sign beside the name, `{ title}` or `{:name}`, shows only where the name has something to show.
- `time`: a clock, in `strftime`'s letters:
  `%Y %y %m %b %B %d %e %j %a %A %u %G %V %H %I %p %M %S %F %T %R %s %z %Z %%`. With `utc = true` in UTC.
- `began`: when the last command did, in the same letters.
- `run`: a program and its arguments, as a list, with `every`, the seconds between runs, from 1 to 86400. The piece is
  the first line it prints, with the colors that has.

`when` shows a piece only at times: `"prefix"`, while a command's key is waited for; `"runs"`, `"failed"` or `"passed"`,
by the last command; `"insert"`, `"command"`, `"visual"`, `"replace"` or `"shell"`, by the line edited. A tab's has
`"prefix"` alone.

As the strip narrows, first the other tabs lose their names, then the right side gives way from its first cell on, then
tabs, and the left side last. A message takes the tabs' place.

### The last command on the strip

Of a shell that has [its lines](shell.md#a-shells-lines) these tell of the last command in the pane with the focus, or
of the one you scrolled back to:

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

- `{status}` is the shell's number, 0 to 255. One that a signal ended has 128 and the signal's: 130 behind a Ctrl+C.
- `{took}` reads `340ms`, `3.4s`, `1m02s`, `2h05m` or `3d04h`, cut and not rounded.

### Commands on the strip

```toml
[strip]
right = [
  { run = ["/home/user/bin/status", "-sgr"], every = 1 },
  { run = ["sh", "-c", "uptime | sed 's/.*load/ load/'"], every = 60 },
]
```

- It has no shell but one it names, no terminal, and `~` is no directory to it.
- It runs as the strip comes and then at each whole multiple of `every`. One that still runs is not started twice, and
  one that takes more than 10 s is ended.
- Its place is empty until it prints. Where it does not start the strip says why. If a piece stays empty, run its
  command by hand.

## Programs in a pane

`[session]`:

- `shell`, `""`: the program a new session runs; empty, the user's shell.
- `history`, `100000`: how many lines a session keeps, up to 1000000. Memory is taken by what the lines hold:
  [figures](core.md#what-a-session-holds). It is used for new sessions.
- `bell`, `true`: whether a program's bell (`\a`) rings the window, or nested the terminal. With `false` nothing is
  heard; a tab whose bell rang is marked either way. A visual bell, terminfo's `flash`, is the program's own and shows
  still.

## The clipboard

`[clipboard]`:

- `program_copy`, `true`: whether a program may set the clipboard and the primary selection (OSC 52), as Neovim does
  over ssh.
- `program_paste`, `false`: whether a program may read them, in the pane and the window with the focus. Any program
  could then, on whatever machine an ssh reached.
- `kept`, `0`: how many of the last texts put on the clipboard alterm keeps, up to 100. The command `clipboard.list`
  lists them, by the prefix and `#`, and there `enter` pastes one, `y` puts it on the clipboard again.
- `kept_bytes`, `1048576`: how many bytes they may be together, up to 67108864. The oldest go first.

```toml
[clipboard]
kept = 20
```

**A copy may be a password**, one that a password manager made too. So none is kept until you say so. They are in this
client's memory alone, in no file, and go as it ends. [`alterm update`](usage.md#an-update) hands them on in memory.

## Links

A program prints a link (OSC 8), and a click with a key held opens it. `[links]`:

- `modifier`, `"ctrl"`: that key: `"ctrl"`, `"alt"` or `"shift"`.
- `schemes`, `["http", "https"]`: the links that open. A program wrote them, so think before adding to it.
- `opener`, `["xdg-open"]`: the program run, with the link behind its arguments. On Windows
  `["rundll32", "url.dll,FileProtocolHandler"]`.

```toml
[links]
schemes = ["http", "https", "mailto"]
opener = ["firefox", "--new-tab"]
```

## The pointer

`[pointer]`:

- `nested`, `"terminal"`: nested, who has the pointer. With `"alterm"` it selects, scrolls and opens links as in the
  window, and the terminal's own selection wants Shift.
- `modifier`, `"shift"`: held, it takes the pointer from a program that has it: `"ctrl"`, `"alt"` or `"shift"`.

## Sessions kept

The server keeps its groups, tabs and panes in a file and brings them back after a reboot, a crash or a logout
([how](usage.md#sessions-across-a-restart)). `[restore]`:

- `every`, `60`: the seconds from one save to the next, up to 86400. `0` keeps nothing.
- `history`, `0`: how many of the last lines of each pane are kept with them, up to 1000000. The file is then all that
  the panes showed, a password among it.

`[restore.programs]` has a program run again in its pane, by its name. alterm types the line given to the pane's new
shell:

```toml
[restore.programs]
nvim = [{ file = "Session.vim", run = ["nvim", "-S"] }, { run = ["nvim", "{args}"] }]
vim = { run = ["vim", "{args}"] }
htop = { run = ["htop"] }
ssh = [
  { args = ["[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "{1}"] },
  { args = ["-p", "[0-9]+", "[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "-p", "{2}", "{3}"] },
]
```

- `run`: the program and its arguments, each typed as it is. Of a list the first line that fits is used.
- `file`: the line is used only where this file is in the pane's directory.
- `args`: a [regular expression](https://pkg.go.dev/regexp/syntax) for each argument the program had. The line is used
  only where there are as many and each is matched whole, and `{1}` to `{64}` in `run` stand for them.
- With the lines above `ssh me@far.lan` and `ssh -p 2222 far` come back, and nothing is typed for `ssh far uptime`, for
  `ssh -oProxyCommand=…`, nor for any argument with a control character in it.
- `"{args}"`, a word of its own in a `run` without `args`, is every argument the program had. So `nvim -p a.txt b.txt`
  comes back on its two files. With `run = ["nvim"]` it comes back empty. A file opened later in the editor is none of
  its arguments: for those keep a session (`:mksession`), which the first line above takes.
- The pane's new shell begins in the directory that the program was started from, by which its files are named, though the
  program went to another since, as with `autochdir`.
- A program's arguments are kept only where a line has `args` or `"{args}"` that take them, so no password given to
  another on its command line is.

## Keys

A command is called by its table under `[keys]` and its name there: `new` in `[keys.tab]` is `tab.new`. Its line has all
the keys it has: one, a list, or none, `""`.

```toml
[keys]
prefix = "ctrl_a"

[keys.pane]
split_right = "prefix |"       # the prefix, and then |
close = ["prefix x", "prefix &"]

[keys.tab]
next = ["prefix n", "alt_right"] # or Alt+Right without it
```

- `"prefix c"` is `c` pressed behind the prefix, as in tmux. `prefix`, `` "`" ``, is that key; pressed twice it is
  typed. With `prefix = ""` those of your file work without it, and no default behind it is used.
- `f1` or the prefix and `?` opens [the keys window](usage.md#the-keys-window), with the keys they have by now and what
  each does, and `f2` there [changes them](usage.md#change-a-key).
- A key with no `prefix` ahead works without it, in the window, and inside another terminal only with
  [`nested`](#keys-without-the-prefix-in-a-terminal).
- `[keys.list]`, `[keys.text]` and `[keys.select]` have the keys in a list, while you type a name or a search on the
  strip, and while you [select text with the keys](usage.md#select-with-the-keys-and-search). There every key is
  alterm's, and none has the prefix.

`[line]` and `[vi]` have the keys of [the shell's line](#the-shells-line). Those and `[keys]` have all that alterm acts on.

**How a key is written**: a character, or a name (`enter`, `escape`, `tab`, `space`, `backspace`, `delete`, `insert`,
`up`, `down`, `left`, `right`, `home`, `end`, `page_up`, `page_down`, `f1`…), behind the modifiers held: `ctrl_`,
`alt_`, `shift_`, `super_`, `hyper_`, `meta_`. So `alt_n`, `ctrl_shift_c`, `super_1`.

- A character is what the key types with no Shift, and a capital is its letter with Shift. One that takes Shift or
  AltGr, as `&`, is written as it is typed.
- On a layout that is not Latin a letter is taken by its place on a US keyboard: `ctrl_b` is Ctrl+и on a Russian one.
- `ctrl_ctrl` is Ctrl tapped twice, and so `alt_alt`, `shift_shift`, `super_super`, `hyper_hyper` and `meta_meta`,
  within `tap_time`, `500`, milliseconds, from 100 to 2000.
- A key without the prefix must not be a character that a program would read as text.

**When two commands want one key**:

- What your file says goes before a default, and takes the key from the command that has it by default, without a word.
  So `split_down = "prefix n"` leaves `tab.next` its `alt_right` alone.
- Your file giving one key to two commands is refused, with the line. In a file that has every key, that happens when
  you take a key another line still has: take it from that one.
- A key may mean one thing behind the prefix, another while you select, and another in a list or while you type a text.

### A key that repeats

```toml
[keys]
repeats = ["layout.border_left", "layout.border_right", "tab.next"]

[keys.layout]
border_left = "prefix H"
border_right = "prefix L"
```

- `repeats`, `[]`: commands whose key you can press again without the prefix, as tmux's `bind-key -r`: the
  prefix and then `H H H`.
- `repeat_time`, `700`: the milliseconds within which the next press has to come, from 100 to 5000. X11 repeats a key
  held after 660, so a smaller one types the key held into the program.

### Every command

The keys are the defaults, ^ the prefix. Commands with none are yours to give one.

```
[keys.group]                       a group holds tabs, like a tmux session
  new          ^ C                 make a new one and name it
  name         ^ $                 rename it
  next         ^ ), alt_down       the next group
  prev         ^ (, alt_up         the previous
  last         ^ S                 the one shown before this one
  find         ^ g                 find one by part of its name
  close        ^ X                 close it; asks first

[keys.tab]                         a tab holds panes, like a tmux window
  new          ^ c, ctrl_shift_t   open a new one
  next         ^ n, alt_right      the next tab
  prev         ^ p, alt_left       the previous
  last         ^ l                 the one shown before this one
  name         ^ ,                 name it; empty: its program's name
  close        ^ &                 close it; asks first
  move_next, move_prev             move it one place right, or left
  move_group   ^ G                 move it to a group you name

[keys.show]
  tab_1 to tab_10                  go to the tab at that place
               alt_1 to alt_9, alt_0

[keys.pane]
  split_right, split_down  ^ \, ^ -
                                   open one there, same directory
  focus_left, focus_right, focus_up, focus_down
               alt_h, alt_l, alt_k, alt_j
                                   go to the one there
  fill         ^ z                 have it fill its tab, or stop that
  sync         ^ a                 type into all panes at once, or stop that
  menu         ^ >                 open its menu, as the right button does
  interrupt                        send Ctrl+C to its program
  respawn                          end what runs there and start a new shell
  pass         ^ i                 send the next key to its program
  close        ^ x                 close it and end its program

[keys.pin]                         ten places for panes you often go to
  toggle       ^ M                 pin it at a free number, or unpin it
  pane_1 to pane_10                go to the one pinned there, in whichever group it is
               ^ 1 to ^ 9, ^ 0

[keys.layout]                      how the panes of a tab are arranged
  border_left, border_right, border_up, border_down
               ctrl_alt_h, ctrl_alt_l, ctrl_alt_k, ctrl_alt_j
                                   move the pane's border
  swap_left, swap_right, swap_up, swap_down
               ^ H, ^ L, ^ K, ^ J  swap with the pane there
  rotate       alt_r               move every pane one place back
  beside       ^ v                 side by side
  below        ^ b                 one below another
  main         ^ m                 this pane left, the others on the right
  tiled        ^ t                 in rows and columns

[keys.send]                        send the pane to another tab
  tab_1 to tab_10                  to the one at that place
               alt_! alt_@ alt_# alt_$ alt_% alt_^ alt_& alt_* alt_( alt_)
  next, prev   alt_shift_right, alt_shift_left
                                   to the next, or the previous, and go along
  new          ^ !                 to a tab of its own
  group        ^ @                 to a group you name

[keys.view]
  page_up      ^ page_up, alt_page_up
  page_down    ^ page_down
  line_up      ^ up, ctrl_shift_up
  line_down    ^ down, ctrl_shift_down
  top          ^ home, shift_home  the oldest line
  live         ^ end, shift_end    back to the live screen
  select       ^ [, ctrl_shift_space, alt_page_down
                                   select text with the keys
  search_back  ctrl_shift_f        search older lines
  search_forth ^ /                 search newer lines

[keys.shell]                       for a shell set up as doc/shell.md says
  prompt_prev  ctrl_shift_page_up  the previous prompt
  prompt_next  ctrl_shift_page_down
                                   the next prompt
  failed_prev  ^ e                 the last command that failed
  output_select, output_copy  ^ o  select, or copy, what the last command printed
  command_select, command_copy     select, or copy, its command line

[keys.clipboard]
  copy         ^ y, ctrl_shift_c   copy the selection
  paste        ^ ], ctrl_shift_v   paste the clipboard
  paste_primary  ^ }, shift_insert paste the primary selection
  list         ^ #                 the last copies

[keys.window]
  zoom_in      ^ =, ctrl_=, ctrl_+ larger text
  zoom_out     ctrl_-              smaller text
  zoom_reset   ctrl_0              its first size again
  fullscreen   ^ f                 full screen, or back; on Windows f11 and alt_enter too

[keys.alterm]
  list         ^ s                 list all groups, tabs and panes
  keys         ^ ?, ^ :, f1        open the keys window
  cursor_find  ctrl_ctrl           show where the cursor is
  reload       ^ r                 read the settings again
  detach       ^ d                 leave; programs keep running

[keys.program]                     your own, by their names

[keys.list]                        in a list
  up, down     up or k, down or j
  page_up, page_down               a page, by those keys
  top, bottom  home, end           the first and the last
  choose       enter               open, paste or run it
  copy         y                   in the last copies: copy it again
  leave        escape, q           and so does the key that opened the list
  change       f2                  in the keys window: change a key

[keys.text]                        while you type a name or a search
  take         enter
  leave        escape
  erase        backspace
```

`[keys.select]` has the motions while you select text with the keys (`left`, `right`, `word_forth`, `word_back`,
`word_end`, `line_start`, `line_first`, `line_end`, `half_page_up`, `half_page_down`, `view_top`, `view_middle`,
`view_bottom`), `select_cells`, `select_lines`, `search_next`, `search_prev`, `drop` and `leave`, and `copy`, `top`,
`live` and others of the above again. [usage.md](usage.md#select-with-the-keys-and-search) says what each does.

### tmux's keys

[alterm.toml.tmux](../alterm.toml.tmux) has the keys that tmux has with no `tmux.conf`, `ctrl_b` ahead of them, its
strip, its lines of history and the terminal's own colors. To use it, copy it to `~/.config/alterm/alterm.toml`; it has
every setting, for you to go on from. Of its keys these are not as in tmux:

- tmux has no key for a new session: `C` is tmux-sessionist's. `r` reads the settings again, as many a `tmux.conf` has it.
- `{` and `}` change places with the pane at the left and the right, where tmux goes by the panes' order.
- `x` ends the pane's session and does not ask, and `&` asks for a word typed.
- Ctrl and Alt with an arrow both move a border by `panes.step` cells.
- The mode that selects has vi's keys, as tmux's has where `EDITOR` is vi.
- `m` pins a pane, which has a number, where tmux marks one, which has none. `pin.pane_1` and the like have no key, as
  the numbers show tabs.
- `f` is full screen, and `page_down`, `home`, `end`, `/` and `y` are alterm's own, as are the keys without the prefix.

### Keys without the prefix in a terminal

- `nested`, `true`: whether keys without the prefix work inside another terminal too. That keeps some for itself.
- `nested_form`, `"full"`: how alterm asks the terminal for keys: in full, by the kitty keyboard protocol, or
  `"legacy"`, as bytes.

A terminal with that protocol, as kitty and Alacritty, tells every chord apart. As bytes, with `"legacy"` or in one
without it, as tmux and xterm, only these arrive:

- the arrows, `home`, `end`, the paging keys, `insert`, `delete` and `f1` to `f12`, with any of Ctrl, Alt and Shift
- Alt with a letter, a digit, a mark or `space`, but for `alt_[` and `alt_shift_o`
- Ctrl, or Ctrl and Alt, with a letter but for `h`, `i`, `j` and `m`, or with `space`, `\`, `]`, `^` and `_`
- `shift_tab`, and Alt with `tab`, `enter`, `backspace` or `escape`

Any other comes as another key: `ctrl_shift_t` as `ctrl_t`, `ctrl_tab` as `tab`, `ctrl_alt_h` as `alt_backspace`. So:

- Alt+Shift+1 is written `alt_!`, which works everywhere.
- Where your file gives a command only keys that do not arrive the strip says so once. A list helps:
  `next = ["ctrl_tab", "alt_right"]`.
- xterm sends Alt with a letter so only with its `metaSendsEscape` on.
- In Alacritty a layout that is not Latin has no `ctrl_b` in full. Use `"legacy"`, and list that layout's letter or a
  Ctrl chord too: `new = ["prefix c", "prefix ctrl_c"]`.
- With `"legacy"` a program loses what bytes do not say: a key's release, a modifier alone, Super, the keypad from the
  main block, and `ctrl_i` from `tab`.

## Programs that keys run

```toml
[programs]
lock = { run = ["cmatrix", "-s"] }
shot = { run = ["import", "/tmp/shot.png"], place = "background" }

[keys.program]
lock = "prefix x"
shot = "alt_s"
```

- The name is yours, and `[keys.program]` gives it keys. Among commands it is called by both: `program.lock`.
- `run` is the program and its arguments, as a list. It has no shell but one it names, and starts in the directory that
  alterm was started in.
- `place = "tab"`, the default, shows it in a tab, which goes as it ends. Its key finds that tab again.
- `place = "background"` runs it with no terminal, once more for each press.
- It finds the pane its key was pressed over in `ALTERM_OVER`, and in the background in `ALTERM_SESSION` too, for
  [`alterm split` and its like](usage.md#panes-by-a-script).
- The strip says why one does not start, or in the background ends with an error.

## Run something when something happens

```toml
[on]
back = "alterm.cursor_find"
back_after = 600
```

`[on]` runs a command, or a program of yours, as something happens. Each is empty by default.

- `back`: at the first key or press of the pointer after `back_after`, `600`, seconds with neither, from 1 to 86400
- `focus`: as another pane has the focus
- `ended`: as a command ended in a pane that is shown, of a shell that has [its lines](shell.md#a-shells-lines), once a
  second at most

Nothing is run while you type a text on the strip, as a tab's name.

A program can say that a command ended when none did. So commands that paste, end something or type elsewhere are
refused here: `clipboard.paste`, `clipboard.paste_primary`, `clipboard.list`, `pane.sync`, `pane.close`, `tab.close`,
`group.close`.

## The shell's line

`[line]` has the line at a shell's prompt edited in alterm by vi's keys, where the shell has
[the lines for it](shell.md#a-line-edited-in-alterm).

- `edit`, `"shell"`: whose keys: the shell's own, as in any terminal, or `"vi"`.
- `begins`, `"insert"`: the mode a line begins in, or `"command"`.
- `clipboard`, `false`: whether what names no register goes to the clipboard.
- `cursor`, `{ insert = "bar", command = "block", visual = "block", replace = "underline" }`: the cursor's shape in each
  mode.

`[line.insert]` and `[line.command]` have the line's own keys (enter, complete, history, search), and `[vi.insert]`,
`[vi.command]`, `[vi.visual]` and `[vi.object]` vi's. [The settings file](../alterm.toml.default) has each with a
comment. There a key may be several, one behind another with a blank between: `"g u"`. One that begins as another does
is refused.

The strip can tell the mode:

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

`{mode}` is the word `when` has for it, `shell` while the line is lent to the shell, and `{keys}` what was pressed of a
command so far, `2d`.

## Settings in Lua

The settings may be a script in Lua too, `alterm.lua` beside `alterm.toml`, or beside a file that `-config` names one of
its name: `work.lua` for `work.toml`. It wins over that file where it sets a key, and neither needs the other. It is run
by the Lua the machine has, 5.4 or later (`lua5.4` on Ubuntu, `lua` on Arch, `lua54` on FreeBSD), which alterm does not
bring: where there is none the strip says that the script is not used, and the file stands.

[alterm.lua.default](../alterm.lua.default) has every setting as a line of Lua, at its default and with what it is.
Take the lines you change. Whole, it wins over all of your `alterm.toml`.

Its globals are the settings, by the same names and in the same shapes, a list in braces as a table is:

```lua
window.text_size = 28
fonts.fallback = { "Noto Sans CJK SC" }

keys.prefix = "ctrl_a"
keys.pane.split_right = "prefix |"
keys.pane.split_down = "prefix _"
keys.pane.focus_left = { "prefix h", "alt_h" }
keys.pane.focus_right = { "prefix l", "alt_l" }
keys.alterm.cursor_find = "ctrl_ctrl"
keys.alterm.reload = "prefix r"
keys.program.lock = "prefix x"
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

- A key read is as it stands so far: `window.text_size = window.text_size + 4`. A list is set whole, not by what is in it.
- A name of your own is `local`. Any other that no setting has is refused by its line, as is a value.
- A key it gives to a command is taken from one that has it in the file, as the file's is from a default.
- `session.shell`, `session.history`, `clipboard.program_copy`, `clipboard.program_paste` and `restore` are refused in
  it: the server goes by them, and reads the settings file alone.
- A script that is refused sets nothing: the file stands as alterm starts, and all is as it was as the settings are
  [read again](#settings-read-again), which runs it anew. The strip says why until a key:
  `alterm.lua, line 12: unknown key "cursor.colour"`.
- Beside a settings file that is refused no script is run until that is mended.

### A function in a setting's place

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

`alterm.cursor_find` by itself after a long idle, over programs that fill the screen alone:

```lua
local wide = { nvim = true, htop = true }
on.back = function(p) if wide[p.program] then alterm.run("alterm.cursor_find") end end
```

A key that runs commands of alterm's:

```lua
programs.work = { run = function(p)
  alterm.run("pane.split_right")
  if p.cols > 160 then alterm.run("pane.split_right") end
  alterm.run("layout.rotate")
end }
keys.program.work = "prefix W"
```

- For a color: `panes.ground`, `panes.ground_unfocused`, `cursor.color` and `color` of `block`, `underline` and `bar`.
  For a text and a style: `text` and `style` of a piece in `strip.left` and `strip.right`. For commands: `run` of a
  program of yours, and what [happens](#run-something-when-something-happens). Anywhere else a function is refused.
- It is given a table of what is known of the pane with the focus, for a ground of its own pane, by the names that
  [`alterm facts`](usage.md#panes-by-a-script) has: `pane`, `group`, `tab`, `tab_name`, `cols`, `rows`, `program`,
  `title`, `dir`, `host`, which a pane on this machine has empty, and of a shell that has
  [its lines](shell.md#a-shells-lines) `command`, `status`, `began` and `took`. A cursor's has `still` too, the
  milliseconds since it moved, and that of what happens `idle`, the seconds since the last key, or for `on.back` those
  between that key and the one before.
- It is called again as any of that is another, and with a second value after as many milliseconds, 16 at least. With no
  value the setting has the file's.
- A color is refused if it is none, as in the file. A text is shown as it is, its braces and all, less what no cell
  holds: a title is a program's own, and so may be anything. A host is what the shell there says it is.
- `alterm.run` runs a command by its name, `tab.next`, or a program of yours, `program.lock`, once the function is done,
  each behind what the one before did. What you type next waits for that, 50 ms at the most.
- No key and no frame waits for a function. One that takes half a second is ended, as is one that is wrong: the strip
  says its line, and its setting has the file's value until the settings are read again. One that cannot be stopped so
  is ended by force after a second, and its script with it.
- A script has Lua's own functions for texts, tables and numbers, and none that reaches a file, a program, the network,
  the clock or a pane's text. It and all it keeps have 64 MiB.
