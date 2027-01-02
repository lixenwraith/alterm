# Using alterm

What alterm does and the keys and commands for it. [settings.md](settings.md) says how to change each, and
[shell.md](shell.md) what a few lines in your shell's own file add.

- [The idea](#the-idea) and [the first keys](#the-first-keys)
- [Commands of the shell](#commands-of-the-shell)
- [The strip and the title](#the-strip-and-the-title), [the window](#the-window)
- [Groups, tabs and panes](#groups-tabs-and-panes), [from tmux](#from-tmux)
- [Select with the keys, and search](#select-with-the-keys-and-search)
- [Sessions across a restart](#sessions-across-a-restart), [an update](#an-update)
- [Panes by a script](#panes-by-a-script)
- [In a window or in a terminal](#in-a-window-or-in-a-terminal): what differs
- [What a program asks of alterm](#what-a-program-asks-of-alterm)

## The idea

A **group** has a name and holds **tabs**; a tab holds **panes**, beside each other; and a pane shows a **session**, a
program and its screen, most often your shell. There may be many of each:

```
group work                    group mail
  tab 1 nvim    two panes       tab 1 mutt    one pane
  tab 2 logs    four panes
```

A server owns all of them. A window, or a terminal alterm runs in, is a **client** that shows one group. Close it, and
everything goes on; start alterm again, from there or over ssh, and you find it as it was.

Clients that show one group see the same tab, the same pane with the focus, and either types there. Each has its own
view scrolled back, selection and zoom. The panes take the size of the client that typed last.

## The first keys

A command's key follows the prefix, the backtick unless you set another. So a new tab is `` ` ``, then `c`; pressed twice
the prefix types a backtick. alterm says so itself the first time that you start it, with no settings of yours, until
any key.

- `?`, or `F1` without the prefix, opens [the keys window](#the-keys-window): every key and what it does, to look one up
  or run it
- `\` a pane on the right, `-` one below, `z` has it fill the tab, or stop that, `x` closes it
- `c` a new tab, `n` the next, `p` the previous, `l` the one shown before, `,` names it, `&` closes it
- `C` a new group, `)` the next, `(` the previous, `S` the one shown before, `g` finds one, `$` names it
- `s` list all [groups, tabs and panes](#the-list-of-all): `up` and `down` choose, `enter` shows one, `escape` leaves
- `page_up`, `page_down`, `up` and `down` scroll, `home` goes to the oldest line, `end` back to the live screen;
  scrolled back these work without the prefix
- `[` selects text with the keys, `/` searches
- `y` copy the selection, `]` paste the clipboard, `}` the primary selection, `#` the last copies
- `v`, `b`, `t` and `m` put the panes side by side, one below another, in rows and columns, or beside this one
- `=` larger text, `f` full screen, `r` reads the settings again
- `d` leaves; programs keep running. `alterm` brings you back

These work without the prefix, in a window and in
[a terminal that tells them apart](settings.md#keys-without-the-prefix-in-a-terminal):

- Alt with `h`, `j`, `k`, `l` goes to the pane there, and with Ctrl too moves its border
- Alt with the arrows: right and left the next tab and the previous, down and up the groups. With Shift too, right and
  left take the pane along
- Alt with `1` to `9` and `0` the tab at that place, and with Shift too sends the pane there
- `ctrl_shift_t` a new tab, `ctrl_shift_c` and `ctrl_shift_v` copy and paste, `ctrl_shift_f` search, `alt_page_up`
  scrolls, `alt_page_down` selects with the keys, `ctrl_+`, `ctrl_-` and `ctrl_0` the text's size
- Ctrl tapped twice lights up the cursor

Each is [yours to change](settings.md#keys), and for tmux's keys there is [a file](../alterm.toml.tmux) to copy.

### The keys window

`F1`, or the prefix and `?` or `:`, shows every command with the keys it has by now, those of your settings, what it
does, and its name in them. One with no key has a dash.

- Type, and what has each of your words stays: `split`, `tab new`, `alt_h`. `escape` takes that away, and pressed again
  leaves.
- `up`, `down`, `page_up`, `page_down`, `home` and `end` choose one. Where alterm takes the pointer so do the wheel, a
  press and the scroll bar, and a press beside the frame leaves.
- `enter`, or a press on the one chosen, runs it, one with no key too.
- At the top is what alterm [adds to a plain terminal](#alterm-as-a-plain-terminal), a line each. `enter` turns the one
  chosen on or off. The window opens with a command chosen, so no `enter` pressed too soon does.
- A program that wants `F1` for itself, as htop, [gets it](#send-a-key-to-the-program).
- The last rows say what the one chosen does, and the line of the settings that gives it its keys.
- What works only in a list, while you type a text or while you select is done by its key there, and not from here.

### Send a key to the program

The prefix and `i` send the next key to the program, whatever alterm does by it: `F1` is htop's then, and the prefix,
or any key, that of another alterm or a tmux in the pane.

- The strip says so until that key comes, however long you take. The next one is alterm's again.
- The [keys window](#the-keys-window) says it in its first line, and opens at the command for it, `pane.pass`: so `F1`,
  `enter` and `F1` does the same, with no prefix to know.
- Give `pane.pass` a key without the prefix, as `ctrl_v`, and that key pressed twice is the program's.
- To give programs every key without the prefix, for good, turn on `passthrough` at the top of that window.

### Change a key

In that window `F2`, or the right button, opens a menu of the command: add a key, replace or remove one it has, or give
it its default ones back. The first row is the prefix, which is changed alike.

**Press the new key, with the prefix if you want it**: the prefix and then `v`, or `alt_v` without it. Whatever it does
else, it is the one asked for:

- It is whole as it goes down, with the modifiers held then: Ctrl+Enter is `ctrl_enter`. There is no time to wait out.
- Behind the prefix the next key is the one, however long you take.
- A modifier alone goes with the next key. Tapped twice, with nothing between, it is a key itself: `ctrl_ctrl`.
- What does not show does not reach alterm: the desktop, or the terminal that alterm is nested in, keeps it.

Then a menu says what that comes to, as which command has the key by now, and nothing is changed before you choose `Save`.

- A change takes effect at once, and is written to your settings file: the command's line, and that of the one the key
  is taken from. All else there stays, the comments too. With no file one is made.
- `Undo the last change` is in the menu until you close the window.
- Every other window reads the file [as it gets the focus](settings.md#settings-read-again).
- **You cannot lock yourself out.** A key that programs need, as Enter or a letter, is refused without the prefix; and
  so is what would leave this window, a way through it or a way out with no key that works in every terminal, one that
  sends bytes alone too.
- What a [script](settings.md#settings-in-lua) sets is the script's to change. The other settings of `[keys]`, and the keys of
  a shell's line, are changed in the file.

### A pane's menu

The right button of the pointer, or the prefix and `>`, opens a menu of the pane: copy, paste, split, fill the tab,
swap, send it to another tab, [pin](#panes-pinned), send Ctrl+C, restart with a new shell and close. On a tab, or on the
strip beside them, it opens that of the tab, or of the group.

- Each line has its key beside it. Over the menu that works without the prefix too, but for one that a list has for
  itself, as `j`: `z` fills the tab.
- `up`, `down` and `enter` choose too, and `escape` goes back or leaves. What does nothing by now is dim, and passed over.
- A program that asked for the pointer, as nvim or htop, has the right button. With Shift held it is alterm's.
- In a terminal of its own alterm has the pointer only where the [settings](settings.md#the-pointer) give it that.

### The list of all

The prefix and `s` shows every group with its tabs and their panes. A pane has its number, by which `alterm attach` and
the commands for a script know it, its directory, the last name of which says most, and its program, which stands out
where it is no shell. At the end is what tells it from the others: `exit 1` where its last command failed so,
`unseen` or `bell`, and `focus` in each tab, or `fills`.

The chords of the window's text and of full screen (`ctrl_+`, `ctrl_-`, `ctrl_0`) do over any list what they do anywhere.

## Commands of the shell

```
alterm                                   show the group shown last; with none, start one
alterm attach <group | id>               show a group, by its name or a session's id
alterm new [-d] [-group name] [command]  open a tab, running command or your shell;
                                         -d opens it unseen and prints its id
alterm ls                                list groups, tabs and sessions
alterm kill [group | id]                 end a group's sessions, or one session, or this one
alterm update [server | client]          have the running server and every window be this alterm;
                                         sessions are kept
alterm settings [-n]                     make the settings file, or add what yours lacks;
                                         -n only says what it would do
```

`alterm -h` lists them with those for a script, and `-h` behind one says what that takes: in color on a terminal, but with
`NO_COLOR` set.

A number is a session's, and anything else the name of a group. `-window` and `-nested` ahead of a command ask for one
or the other, and `-config FILE` reads other settings. Those for a script are [below](#panes-by-a-script).

## The strip and the title

The strip has a tab each, by its place and the title its program set, the one shown lit. Behind them stand marks:

- `@3` a pane of it is [pinned](#panes-pinned) at 3
- `!` a bell rang there, and `#` it has output you have not seen
- `-` the tab shown before this one
- `Z` one pane fills the tab, over the others
- `=` you type into all of its panes; the tab is red for as long
- `+` its program, and not you, made the last copy

Where alterm has [the pointer](settings.md#the-pointer) a press on a tab shows it, and with the button held it goes along:
take the fourth to between the first two and it is the second, and the rest go on by one. The right button opens
[its menu](#a-panes-menu).

The window, or the terminal, has the **title** of the program in the pane with the focus:

- A program that sets none has that of the shell it was started from, and where there is none it is `alterm`.
- A title goes with the program that set it. So one that a shell on another machine set goes as its `ssh` ends, and an
  editor's as you leave that. One that was stopped has its title back as it goes on.
- One that a script sets goes with the script. To name a tab for good use the command `tab.name`.
- For a shell to have one say so in its prompt: in bash `PS1='\[\e]0;\u@\h:\w\a\]'"$PS1"`, behind what sets `PS1`.
- From one machine to a next over ssh, and back: alterm knows the first `ssh` alone. The title there is what the shells
  there set, as in any terminal.

A bell rings the window for any pane shown, five times a second at most.
[`bell = false`](settings.md#programs-in-a-pane) silences it.

The strip also says what went wrong or was read, until you press a key.

## The window

- The wheel scrolls, and with Ctrl zooms. A zoom lasts as long as the window.
- A drag selects; a double press takes a word, a triple one a line. What is selected is the primary selection at once,
  which the middle button pastes.
- Ctrl and a click open the link under the pointer. Its address is on the strip.
- A press gives a pane the focus, a drag of the line between two moves it, and a press on a tab shows it.
- Where a program takes the pointer, as an editor may, hold Shift to have it.

## Groups, tabs and panes

A command is called by the table of its key in the settings and its name there:
[every command, and its keys](settings.md#every-command).

**A group**, `group.`:

- `new` asks for a name and shows a new group of it, with a shell in its first tab. A script, or a shell, has
  `alterm new -group mail`
- `next` and `prev` go to the next and the previous, round the last; with one group alone the strip says what makes
  another
- `last` goes back to the one shown before, and `find` to the one that has a text in its name, shown as you type: one
  named so, else one that begins so, else any
- `name` renames it, and `close` closes it and ends every program in it

**A tab**, `tab.`:

- `new`, `next`, `prev`, `last`, `name` and `close` are the same for tabs, and `show.tab_1` to `show.tab_10` go to the
  one at that place on the strip
- `move_next` and `move_prev` move it along the strip, as the pointer does, and `move_group` to another group

**A pane**, `pane.`:

- `split_right`, `split_down`: a new pane beside it, in half its room and its directory
- `focus_left`, `focus_right`, `focus_up`, `focus_down`: the pane on that side, and past the tab's edge round to the
  other. Of several, the one that had the focus last
- `fill`: it alone over its tab, or no longer
- `sync`: you type into all panes of the tab at once, until it is given again or one pane is left. The strip says so as
  it begins, and the tab is red until it ends
- `menu` opens [its menu](#a-panes-menu), and `interrupt` sends Ctrl+C to its program
- `respawn`: ends what runs there and starts a new shell in its place and directory. Where none starts it stays as it
  was
- `pass`: the next key goes to its program, [whatever it does here](#send-a-key-to-the-program)
- `close` closes it and ends its program. A tab goes with its last pane, and a group with its last tab

**How the panes are arranged**, `layout.`:

- `border_left` and its like move the pane's border by [`step`](settings.md#the-panes) cells
- `swap_left` and its like swap it with the pane on that side; the focus goes along
- `rotate`: every pane one place back
- `beside`, `below`, `tiled`, `main`: side by side, one below another, in rows of as many, or the pane in the left half
  and the others on the right ([pictures](wire.md#a-layout))

**A pane sent to another tab**, `send.`:

- `tab_1` to `tab_10`: to the tab at that place, and you stay. With `next` and `prev` you go along
- `new` gives it a tab of its own, and `group` one in the group whose name you type

**The list**, `alterm.list`, has all of them, a line each: `up`, `down` or `k`, `j` choose, `enter` goes there, whichever
group that is in, `escape` leaves.

A text is typed on the strip: `enter` takes it, `escape` leaves it. `tab.close` and `group.close` ask first, and `y` is
yes.

### Panes pinned

Ten panes can be kept at hand by a number, as Harpoon keeps files in Neovim. The prefix and `M` pins the pane with the focus
at the first number that is free, and pressed there again takes the pin away. The prefix and `1` to `9`, or `0` for the
tenth, goes to the one pinned there, in whichever group and tab it is.

- The strip says which was given, and the tab has it among its marks: `@3`.
- The menu of a pane has `Pin at`, which shows what is pinned where and gives the pane any number, another's too.
- The list of all says of each pane its pin.
- The server keeps them: every window has the same, and they are there after [a restart](#sessions-across-a-restart). A
  pin goes with its pane, and one restarted with a new shell keeps it.

### From tmux

What tmux calls a session is a **group** here, its window a **tab**, and its pane a pane. A session, here, is what runs
in one pane.

```
tmux                                    alterm
new-session -s mail                     alterm new -group mail, or the command group.new
attach -t mail                          alterm attach mail
switch-client -n, -p, -l                group.next, group.prev, group.last
choose-tree                             alterm.list
rename-session, kill-session            group.name, group.close
new-window, next-window, last-window    tab.new, tab.next, tab.last
select-window -t :3                     show.tab_3
rename-window, kill-window              tab.name, tab.close
split-window -h, -v                     pane.split_right, pane.split_down
select-pane -L                          pane.focus_left
resize-pane -L, -Z                      layout.border_left, pane.fill
respawn-pane -k, display-menu           pane.respawn, pane.menu
select-pane -m                          pin.toggle, and then pin.pane_1
swap-pane, rotate-window                layout.swap_left, layout.rotate
break-pane, join-pane -t :3             send.new, send.tab_3
select-layout tiled                     layout.tiled
setw synchronize-panes                  pane.sync
copy-mode, choose-buffer                view.select, clipboard.list
list-keys, command-prompt               alterm.keys
detach-client, source-file              alterm.detach, alterm.reload
```

For tmux's own keys and its look copy [alterm.toml.tmux](settings.md#tmuxs-keys). What `tmux-resurrect` and
`tmux-continuum` do alterm does [by itself](#sessions-across-a-restart), and a script has [commands
too](#panes-by-a-script). Not there: a command for the pane that had the focus last, and a message that goes by itself
([todo.md](todo.md)).

## Alterm as a plain terminal

Groups, tabs, panes, the strip and sessions are each [turned off](settings.md#what-alterm-does) by themselves, in
`[features]` or at the top of the [keys window](#the-keys-window). What is left goes on as it was.

- **A key of what is off goes to the program**, and no menu and no list has the command any more.
- **Without groups** each window has its own tabs and closes with the last one. A new window shows tabs that no window
  shows, if there are any, and starts a shell if not.
- **Without groups, tabs and panes** the prefix goes to the program too, so a tmux in the window has the backtick. What
  has a key behind the prefix alone, as `alterm.reload`, is run from the keys window, which `F1` opens.
- **With `passthrough` on** programs get every key but the prefix, `F1` and Ctrl+Shift+C among them. A command that has
  no other key is run from the keys window, or [given one](#change-a-key) behind the prefix, which is alterm's then
  whatever else is off.
- **Tabs and panes there are more than one of** as they are turned off stay, and so do their keys, but for those that
  make another, until one is left.
- **Without sessions** closing a window ends its programs, at once and unasked, and the last window the server. It takes
  effect when alterm's server restarts. The keys window offers that, and no program ends by it. A program started by
  `alterm new -d` with no window open is refused.

## Select with the keys, and search

`[` after the prefix, or `ctrl_shift_space`, enters a mode over the pane with the focus. The
view holds still while the program writes on, and these keys work without the prefix:

- `h`, `j`, `k`, `l` or the arrows a cell or a row; `w`, `b`, `e` by words; `0`, `^`, `$` along the line
- `ctrl_b` and `ctrl_f` or the paging keys a page, `ctrl_u` and `ctrl_d` half of one; `H`, `M`, `L` within the view; `g`
  and `G` to the oldest line and the newest
- `[` and `]` to the shell's previous and next prompt, where it is [set up for that](shell.md)
- `v` or `space` starts a selection of characters, `V` of lines; the motions grow it
- `y` or `enter` copies and leaves; `escape` drops the selection, or else leaves; `q` leaves
- `?` and `/` search older and newer lines; `n` or `f3` goes on in that direction, `N` or `shift_f3` in the other

The strip says where you are: `select: line 8990 of 10023, column 17`, of the lines there are with those of history. A
narrow one has `select 8990/10023`.

- No key is the program's in the mode. The prefix leads commands as ever.
- The view stays with its pane when the focus or the tab changes. A new size keeps the text the view begins with, and
  drops what is selected.

**A search** goes over every line the session keeps:

- `enter` searches, and with nothing typed for the last text again. It finds a text across a wrap, not from one line
  into the next.
- Either case counts, unless the text has a capital. A letter is found whatever marks it has; one typed with a mark only
  with that mark.
- It does not go round: the strip says that the oldest or the newest line was reached.
- After the prefix it goes over what the view shows first. A match is shown as a selection is: `y` copies it.

On a layout that is not Latin a letter counts by its place in the US layout. Alacritty tells none: use the arrows,
`home`, `end`, the paging keys, `space`, `enter` and `f3` there, or bind the layout's own letters.

## Sessions across a restart

After a reboot, a logout or a crash the server that starts next brings the groups, tabs and panes back. Each pane has a
new shell in the directory it had, and says from when it is and what was lost:

```
[alterm: back from 2026-12-28 14:05:10, as the server was ended]
[ssh ran in it]
```

- It is saved at most once in `every` seconds, 60 by default, and as the server is told to end. A crash loses what
  changed since the last save.
- Who ends the last session, by `exit` or `alterm kill`, is brought back nothing.
- Lines are kept only if you [ask for them](settings.md#sessions-kept), as they may hold a password. The file is yours
  alone.
- A program runs again only where [`[restore.programs]`](settings.md#sessions-kept) names it. Its line is typed to the
  pane's new shell once that is at its prompt, but not where you typed first, nor to a shell with no line editor, as
  dash.
- All of them start at once: so many an `ssh` dials at once too, and asks for what keys no agent holds.

The strip and `alterm ls` say what came back and what did not. The file is in `~/.local/state/alterm`, or `alterm` in
`$XDG_STATE_HOME`. To start clean, with no server running:

```bash
rm -r "${XDG_STATE_HOME:-$HOME/.local/state}/alterm"
```

A file that alterm cannot use is left there as `sessions.last` and not tried again.

Where your settings for this, `[restore]`, are [refused](settings.md#the-file) as the server starts, it leaves what was
kept as it is, brings nothing back and keeps nothing. Mend them, end the shells you have, and start alterm again: all is
back then. `alterm update` is refused meanwhile, as the next server would write over it.

## An update

The server is the alterm it was started as, and so is each window, whatever is installed since. `alterm update`, run from
anywhere, a pane of alterm's among them, puts the one you run in their place:

```
$ alterm update
the server was v0.55.0 (fd7b454, 2026-12-31) and is v0.56.0 (0a1b2c3, 2027-01-09)
this alterm serves now: 5 sessions kept, held 6ms
2 clients start again as this alterm
```

- **The server first.** Its sessions go on: a program sees a pause and nothing else. `alterm update server` ends there.
- **Then each client**, a window or one nested in a terminal, over ssh too. It closes and opens again, the same process,
  as large as it was, maximized or in full screen if it was, with its zoom, on its group, and with the
  [last copies](settings.md#the-clipboard). What was scrolled back is at the live screen again, a selection is gone, and
  what a window alone held for the clipboard goes with it, as when you close one. The settings are read anew.
- A window is a new one to your desktop: it opens on the workspace you are on, whichever it was on, and where several
  open, the last may come to lie on top and have the keyboard.
- A window goes on as it is, and says why, where the new alterm cannot be run or has no window, as `make nested` builds it.
- `alterm update client` does that alone. The server has to be the very alterm you run, or it is refused:
  `the server is v0.55.0, and this alterm v0.56.0`. A client that is that one already is left as it is.
- A client from before v0.54.0 cannot start again by itself, whichever command you run. The update says how many there
  are: close each, and start alterm again. A click on its icon may only bring the old window to the front.

`alterm -version` says which alterm it is, whether it was built with no window, and which the server is that runs. Where a client is another than its server
its strip has both, and the command: ``the server is v0.56.0, this alterm v0.55.0: `alterm update client` ``.

Where the two speak other versions of the messages no client can stay as it is at the new server: each starts again as
the new one, after `alterm update server` too. One from before v0.54.0 ends, and `alterm` shows the sessions again.

## Panes by a script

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

Each acts on the pane of session `-pane`, and with none on the one it is run in (`ALTERM_SESSION`). It ends with 0 once
that is done, with 1 where it is not, and says why, and with 2 for arguments it does not take. Four panes with a program
in each:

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

- `split` and `new -d` print the id of the session they start. `split` gives it the focus, and with `-d` leaves that as
  it is.
- `type` types a text as it is, or its standard input with `-`; `press` presses keys by [their names](settings.md#keys).
  `-enter` adds Enter. `-wait` waits until a shell reads a line there, ten seconds at most. A text that begins with a
  dash goes behind `--`.
- `read` prints the screen, or the rows `-from` and `-to`: 0 is the screen's first, -1 history's newest. `-all` is all
  there are, `-join` has a line that wraps as one, and `-styles` keeps its colors, attributes and links, and says what
  is concealed, which without it reads as any text.
- `facts` prints a name and its value in each line, or of the names given the values alone:
  - where the pane is: `pane`, `group`, `tab`, `tab_name`, `shown`, `focus`, `fill`, `sync`, `cols`, `rows`, `clients`
  - what is there: `program`, `title`, `dir`, `host`, whether a shell `reads` a line, whether what is typed is
    `hidden`, as a password's is, `cursor_color`
  - of the shell's last command, where that [says](shell.md#a-shells-lines): `command` (`prompt`, `runs` or `ended`),
    `status`, `began`, `took` in seconds, and its `line`
  - whether it `wrote` or `rang` with no client there
- `send` takes a pane to a tab of its own, of its group or `-group`'s, or with `-tab` to the tab at that place, or to a
  side of another pane.
- What `type` and `press` type goes to their pane alone, whatever `sync` says.
- A script leaves to each client what is the client's: the group it shows, how far it is scrolled back, what is
  selected.
- No script reaches another user's sessions: the server asks the kernel whose each connection is.

A program that a key runs may be such a script. This one opens a tab of three panes, in the directory of the pane its
key was pressed over:

```toml
[programs]
work = { run = ["sh", "-ec", "cd \"$(alterm facts dir)\"; a=$(alterm new -d nvim); b=$(alterm split -d -pane $a right htop); alterm split -d -pane $b down make watch; alterm focus -pane $a"], place = "background" }

[keys.program]
work = "prefix W"
```

tmux's commands for the same: `new-window -d`, `split-window`, `send-keys`, `capture-pane -p`, `display-message -p`,
`select-pane`, `swap-pane`, `join-pane` and `break-pane`, `select-layout`, `synchronize-panes`.

## In a window or in a terminal

alterm draws in a window, on Linux and FreeBSD through Wayland or X11, or **nested**, in the terminal it was started
from, as tmux does: so over ssh too. It picks by where it is started; `-window`, `-nested` and
[`frontend`](settings.md#window-and-text) ask for one. It is one program in both, but for what the terminal has to
itself:

- **Text, size, colors, fonts** are the terminal's. Zoom, full screen, `[colors]` and the font settings do nothing
  nested.
- **The pointer** is the terminal's, so its own selection and wheel work. With
  [`nested = "alterm"`](settings.md#the-pointer) in `[pointer]` it is alterm's as in the window, and links open where alterm runs,
  over ssh on the far machine.
- **A paste** is the terminal's own. A copy is sent to it (OSC 52), which it may refuse without a word: tmux takes one
  with `set-clipboard on`, xterm with `allowWindowOps`.
- **Keys without the prefix** work only with
  [`nested = true`](settings.md#keys-without-the-prefix-in-a-terminal) in `[keys]`, as the terminal keeps some.
- **The cursor** blinks at the terminal's speed.
- **A `wedge` and a `band`** at the focused pane are drawn by characters.
- **A crash**, or a `kill -9`, gives the terminal back as it was, by a second process, `terminal-guard`, and says what
  happened. Now and then that comes too late: [how to put the terminal back](client.md#how-a-client-ends).

On Windows there is no primary selection: `paste_primary` pastes the clipboard, and the middle button nothing.

The window's app id is `alterm`, and on X11 so is its class, for a window manager's rules. The entry
[`make install`](../README.md#install) puts matches it.

### A window on Wayland

Where `WAYLAND_DISPLAY` names a compositor and `libwayland-client`, from 1.20 on, and `libxkbcommon` are there the
window is Wayland's own, and else X11's. It is drawn pixel for pixel at any scale of the screen.

- `TERMINAL_WINDOW=x11` or `wayland` in alterm's environment asks for one of the two, to see whether a fault is in one
  alone.
- A line is `text_size` times the screen's scale: 24 is 36 pixels at 150 %. On X11 it is `text_size` whatever the scale.
- A program that asks for the clipboard, and a paste, need the window to have the focus. A copy made without it is on
  the clipboard once the focus is back.
- GNOME draws no title bar for a window, so alterm draws one, in `background` made brighter.
- What an input method composes stands at the cursor, underlined, until it is typed.

## What a program asks of alterm

- **Colors** (OSC 4, 10 to 19) it did not set are those of the client that typed last in its pane: in a window
  `[colors]`, nested the terminal's own. Where that tells none they are xterm's, light on black.
- **To set the clipboard** (OSC 52) it may with [`program_copy`](settings.md#the-clipboard): Neovim, from 0.12 on,
  copies so over ssh with no setting of its own.
- **To read it** only with `program_paste`, in the pane and the window with the focus. Else it is told that there is
  nothing. A text past 1 MiB is not given, and nested none is.
- **RGB colors, scrolling into history and the system's name** are told to who asks, as Neovim over ssh and fish do.
