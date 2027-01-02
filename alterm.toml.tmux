# alterm with the keys and the look that tmux has with no tmux.conf: copy this file to ~/.config/alterm/alterm.toml.
# tmux's session is a group here, and its window a tab. A key that tmux has not is alterm's own, and [keys.select] has
# vi's, as tmux does where EDITOR is vi. Every setting is here; doc/settings.md explains each.
#
# ======================================== WHAT ALTERM DOES ========================================
# The keys window (F1) turns each on and off too.
[features] # what alterm adds to a plain terminal
groups = true        # groups of tabs, like tmux's sessions
tabs = true          # more than one tab in a window
panes = true         # more than one pane in a tab
strip = true         # the row with the tabs
sessions = true      # programs keep running when a window closes
passthrough = false  # programs get every key but the prefix

# ============================================ THE LOOK ============================================
[window] # the window; inside another terminal only frontend is used
# "window" (nested where there is no display), "nested", or "auto": nested if started from a terminal, else a window
frontend = "auto"
maximized = false    # whether the window opens filling its screen
text_size = 24       # the pixels a line is tall as the window opens, from 7 to 96
zoom_modifier = "ctrl" # held, the wheel zooms: ctrl, alt or shift; empty, never
vsync = true         # whether a frame waits for the screen's refresh

[fonts] # the window's text is in Hack; these draw the characters it lacks
fallback = []        # asked first, in order: a family's name, "Noto Sans CJK SC", or a file's whole path
system = true        # whether the system's fonts are used too

[colors] # the window's own, "#rrggbb" each; nested they are the terminal's
foreground = "#c0c0c0"
background = "#000000"
# the first sixteen: black, red, green, yellow, blue, magenta, cyan and white, then each of them bright
palette = [
  "#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
  "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff",
]

[cursor] # programs ask for a shape; these say how each looks
color = ""           # "#rrggbb"; empty, that of the text it is on, and nested the terminal's own
# over that, a shape's own color, and the shape it is drawn as: block, underline or bar; empty, as it is
block = { color = "", as = "" }
underline = { color = "", as = "" }
bar = { color = "", as = "" }
# the shape when a program asks for none: block, underline or bar; empty, a block, nested the terminal's own
shape = ""
blink = "program"    # whether it blinks: as its program asks, always or never
blink_time = 530     # in the window, the milliseconds it is shown, and then hidden, from 100 to 5000
blink_rest = 15      # in the window, the seconds it blinks for once it last moved, up to 3600; 0, without end
pane_unfocused = { shape = "none", color = "" } # in a pane without the focus: none, block or underline
window_unfocused = { shape = "", color = "" } # in a window without it: those, bar or hollow; empty, as it is
select = { color = "" } # while you select with the keys; empty, as any other
typing = { color = "" } # while you type to alterm, as a search or in the keys window; empty, as any other
# what alterm.cursor_find lights up, and for how many milliseconds, 100 to 10000
find = { pane = "#1c2630", lines = "#6b5300", time = 500 }

[panes] # how panes look, and how the one with the focus is told
# the lines between them: light, heavy, double or block; and with no style the window's or the terminal's own colors
line = { kind = "light", style = "" }
# over that, at the pane with the focus: half too, of a cell, at its side; or band, solid and as thick across as
# upright; empty, as the others are; and nested another kind, or empty that one
focused = { kind = "", nested = "", style = "#00cd00" }
# what points into that pane from the middle of each of its lines: none; wedge, drawn on the line in the window, and
# nested a tee with a light stem; tee, of the line's own kind; or arrow, by the characters below
mark = "none"
# an arrow's characters by where it points, up to 5 along the line; empty, alterm's own
arrows = { up = "", down = "", left = "", right = "" }
# the colors of selected text, where the terminal has true color; empty, its own two swapped
selection = ""
label = []            # what that pane's line says of it: "program", "dir" or both
ground = ""           # that pane's background, "#rrggbb"; empty, as any other's
ground_unfocused = "" # and that of the others; empty, the window's or the terminal's own
dim = false           # whether the others are dimmed
# the prompt of a command that failed, of a shell that marks its own: its lines' background, "#rrggbb"; empty, none
prompt_failed = { ground = "" }
step = 5              # the cells that keys.layout.border_left and its like move a border by, from 1 to 100

[overlay] # the keys window, lists and menus
# the line around it: rounded, light, heavy, double or ascii; and its style
border = { kind = "light", style = "" }
text = ""            # what it says, and the ground of all; empty, the sixteen and the terminal's own two
muted = ""           # less important text
accent = ""          # its title and headings
key = ""             # a key
selected = ""        # the row chosen
input = ""           # a text typed
thumb = ""           # the scroll bar's part in view
track = ""           # and the rest of it
shadow = ""          # the cells beside that it shades; empty, none

[strip] # the row of tabs, and pieces of text beside them
row = "always"          # always, or "tabs": only with two tabs or more, or while typing goes to all panes
at = "foot"             # where: foot, or top
align = "left"          # the tabs: left, behind what is there, or center
# its colors: "bold #rrggbb on #rrggbb" or any part of that; empty, the window's or the terminal's own, swapped
style = "#000000 on #00cd00"
# the pieces at its left, each { text = " {group} " }, { time = "%H:%M" }, { began = "%H:%M" }, when the last command
# did, or { run = ["a program", "its argument"], every = 1 }, a style and when beside
left = [{ text = "[{group}] " }]
right = [
  { text = "\"{host}\" " },
  { time = "%H:%M %d-%b-%y" },
] # the pieces at its right
tab = { text = "{number}:{name}{marks} ", style = "" } # a tab: its {number}, {title}, {name} and {marks}
shown = { text = "{number}:{name}*{marks} ", style = "#000000 on #00cd00" } # the one shown
bell = { style = "" }   # a tab whose bell rang; session.bell turns the sound off
unseen = { style = "" } # a tab with output you have not seen
ended = { mark = "", style = "" } # a tab where a command ended; the mark is added to the tab
failed = { mark = "", style = "" } # a tab where one failed
# a tab whose panes all get what you type; the mark is added to the tab
synced = { mark = "=", style = "bold #ffffff on #cd0000" }
# while you type something that is not shown, as a password
hidden = { mark = "*", style = "bold #000000 on #d7af00" }

# ==================================== PROGRAMS, AND WHAT THEY MAY ====================================
[session] # a program and its screen, most often your shell: each pane has one
shell = ""           # the program a new one runs; empty, the user's shell
history = 2000       # the lines of history it keeps, up to 1000000: history-limit
bell = true          # whether a program's bell is heard; its tab is marked either way

[clipboard]
program_copy = true   # whether a program may set the clipboard and the primary selection
program_paste = false # whether it may read them, in the window that has the focus, in the pane that has it
kept = 0              # how many copies alterm remembers, up to 100; only in memory, as one may be a password
kept_bytes = 1048576  # and of how many bytes in all, up to 67108864: the oldest go first, and a longer one is not kept

[pointer]
nested = "terminal"  # inside another terminal, who gets the pointer: "terminal" or "alterm"
modifier = "shift"   # held, takes it from a program that has it: ctrl, alt or shift

[links] # a program's links, opened by a click
modifier = "ctrl"           # the key held with the click: ctrl, alt or shift
schemes = ["http", "https"] # the links opened; empty, none
opener = ["xdg-open"]       # the program run, its arguments, and last the link's URI

# programs of your own, each by a name that [keys.program] then gives a key:
# name = { run = ["a program", "its argument"], place = "tab" }, or in the "background"
[programs]

# a command to run by itself when something happens: by its name, as "alterm.cursor_find", or a program of yours, as
# "program.lock"; empty, none
[on]
back = ""            # the first key, or press of the pointer, after so long with neither:
back_after = 600     # the seconds of that, from 1 to 86400
focus = ""           # another pane has the focus
ended = ""           # a command ended in a pane that is shown, of a shell that marks its own

[restore] # after a reboot or a crash alterm opens the same groups, tabs and panes again
every = 60           # the seconds from one save to the next, up to 86400; 0, nothing is saved nor brought back
history = 0          # the last lines of each session kept with them, up to 1000000; 0, none

# programs run again in their panes, by name: what is typed to the pane's new shell, or a list, of which the first
# whose file is in the pane's directory, and whose args match those the program had, an expression for each; "{args}" is
# all that it had, as the files it was given:
# nvim = [{ file = "Session.vim", run = ["nvim", "-S"] }, { run = ["nvim", "{args}"] }]
# ssh = { args = ["[A-Za-z0-9_][A-Za-z0-9_.@-]*"], run = ["ssh", "{1}"] }
[restore.programs]

# ============================================ THE KEYS ============================================
# A command has a key, "ctrl_tab", a list of them, or none, "". One behind the prefix is "prefix c": the prefix, then c.
# One with no "prefix" works without it, in the window, and inside another terminal where [keys] nested says so.
# A key: ctrl_, alt_, shift_ or super_, then a character or a name, as enter, escape, space, up, page_up or f1.
# The keys window (F1) changes the prefix and every key of [keys.*] too. The rest of [keys], [line] and [vi] are
# changed here.
[keys]
prefix = "ctrl_b"    # press it, then a key; twice to type it. Empty: the keys of a file behind it work without it
nested = false       # whether keys without the prefix work inside another terminal too
nested_form = "full" # how the terminal alterm is nested in is asked for keys: full, or legacy, as bytes
# the commands whose keys repeat behind one prefix, by name
repeats = [
  "pane.focus_left", "pane.focus_right", "pane.focus_up", "pane.focus_down",
  "layout.border_left", "layout.border_right", "layout.border_up", "layout.border_down",
]
repeat_time = 500    # the milliseconds the next press may take, from 100 to 5000
tap_time = 500       # the milliseconds ctrl_ctrl, Ctrl tapped twice, and its like may take, from 100 to 2000

[keys.group] # a group holds tabs, like a tmux session
new = "prefix C"  # make a new group and name it
name = "prefix $" # rename the group
next = "prefix )" # go to the next group
prev = "prefix (" # go to the previous group
last = "prefix L" # go back to the group shown before this one
find = ""         # find a group by part of its name
close = ""        # close the group; asks first

[keys.tab] # a tab holds panes, like a tmux window
new = ["prefix c", "ctrl_shift_t"]    # open a new tab
name = "prefix ,"                     # name the tab; empty: its program's name
next = ["prefix n", "ctrl_tab"]       # go to the next tab
prev = ["prefix p", "ctrl_shift_tab"] # go to the previous tab
last = "prefix l"                     # go back to the tab shown before this one
close = "prefix &"                    # close the tab; asks first
move_next = ""                        # move the tab one place right
move_prev = ""                        # move the tab one place left
move_group = ""                       # move the tab to a group you name

[keys.show] # the tab at a place on the strip
tab_1 = "prefix 1"  # go to tab 1
tab_2 = "prefix 2"  # go to tab 2
tab_3 = "prefix 3"  # go to tab 3
tab_4 = "prefix 4"  # go to tab 4
tab_5 = "prefix 5"  # go to tab 5
tab_6 = "prefix 6"  # go to tab 6
tab_7 = "prefix 7"  # go to tab 7
tab_8 = "prefix 8"  # go to tab 8
tab_9 = "prefix 9"  # go to tab 9
tab_10 = "prefix 0" # go to tab 10

[keys.pane] # a pane shows one program, often your shell
split_right = "prefix %"     # open a pane on the right, same directory
split_down = "prefix \""     # open a pane below, same directory
focus_left = "prefix left"   # go to the pane on the left
focus_right = "prefix right" # go to the pane on the right
focus_up = "prefix up"       # go to the pane above
focus_down = "prefix down"   # go to the pane below
fill = "prefix z"            # have the pane fill its tab, or stop that
sync = ""                    # type into all panes at once, or stop that
menu = "prefix >"            # open the pane's menu
interrupt = ""               # send Ctrl+C to the pane's program
respawn = ""                 # end what runs here and start a new shell
pass = "prefix i"            # send the next key to the program
close = "prefix x"           # close the pane and end its program

[keys.layout] # how the panes of a tab are arranged
border_left = ["prefix ctrl_left", "prefix alt_left"]    # move the pane's border left
border_right = ["prefix ctrl_right", "prefix alt_right"] # move the pane's border right
border_up = ["prefix ctrl_up", "prefix alt_up"]          # move the pane's border up
border_down = ["prefix ctrl_down", "prefix alt_down"]    # move the pane's border down
swap_left = "prefix {"                                   # swap with the pane on the left
swap_right = "prefix }"                                  # swap with the pane on the right
swap_up = ""                                             # swap with the pane above
swap_down = ""                                           # swap with the pane below
rotate = "prefix ctrl_o"                                 # move every pane one place back
beside = "prefix alt_1"                                  # put the panes side by side
below = "prefix alt_2"                                   # put the panes one below another
tiled = "prefix alt_5"                                   # put the panes in rows and columns
main = "prefix alt_4"                                    # this pane left, the others on the right

[keys.send] # send the pane to another tab
tab_1 = ""       # send the pane to tab 1, and stay here
tab_2 = ""       # send the pane to tab 2, and stay here
tab_3 = ""       # send the pane to tab 3, and stay here
tab_4 = ""       # send the pane to tab 4, and stay here
tab_5 = ""       # send the pane to tab 5, and stay here
tab_6 = ""       # send the pane to tab 6, and stay here
tab_7 = ""       # send the pane to tab 7, and stay here
tab_8 = ""       # send the pane to tab 8, and stay here
tab_9 = ""       # send the pane to tab 9, and stay here
tab_10 = ""      # send the pane to tab 10, and stay here
next = ""        # send the pane to the next tab and go along
prev = ""        # send it to the previous tab and go along
new = "prefix !" # send the pane to a tab of its own
group = ""       # send it to a group you name, and stay here

[keys.pin] # ten places for panes you often go to
toggle = "prefix m" # pin the pane at a free number, or unpin it
pane_1 = ""         # go to the pane pinned at 1
pane_2 = ""         # go to the pane pinned at 2
pane_3 = ""         # go to the pane pinned at 3
pane_4 = ""         # go to the pane pinned at 4
pane_5 = ""         # go to the pane pinned at 5
pane_6 = ""         # go to the pane pinned at 6
pane_7 = ""         # go to the pane pinned at 7
pane_8 = ""         # go to the pane pinned at 8
pane_9 = ""         # go to the pane pinned at 9
pane_10 = ""        # go to the pane pinned at 10

[keys.view] # scroll, select and search the pane's history
page_up = ["prefix page_up", "shift_page_up"]       # scroll up a page
page_down = ["prefix page_down", "shift_page_down"] # scroll down a page
line_up = "ctrl_shift_up"                           # scroll up a line
line_down = "ctrl_shift_down"                       # scroll down a line
top = ["prefix home", "shift_home"]                 # scroll back to the oldest line
live = ["prefix end", "shift_end"]                  # go back to the live screen
select = ["prefix [", "ctrl_shift_space"]           # select text, or stop that
search_back = "ctrl_shift_f"                        # search older lines
search_forth = "prefix /"                           # search newer lines

[keys.shell] # for a shell set up as doc/shell.md says
prompt_prev = ""    # go to the previous prompt
prompt_next = ""    # go to the next prompt
failed_prev = ""    # go to the last command that failed
output_select = ""  # select what the last command printed
output_copy = ""    # copy what the last command printed
command_select = "" # select the last command line
command_copy = ""   # copy the last command line

[keys.clipboard] # copy and paste
copy = ["prefix y", "ctrl_shift_c"]  # copy the selection
paste = ["prefix ]", "ctrl_shift_v"] # paste the clipboard
paste_primary = "shift_insert"       # paste the primary selection
list = ["prefix =", "prefix #"]      # list the last copies, to paste one

[keys.window] # alterm's own window
zoom_in = ["ctrl_=", "ctrl_+"] # make the text larger
zoom_out = "ctrl_-"            # make the text smaller
zoom_reset = "ctrl_0"          # give the text its first size again
fullscreen = "prefix f"        # full screen, or back

[keys.alterm] # alterm itself
list = ["prefix s", "prefix w"]       # list all groups, tabs and panes
keys = ["prefix ?", "prefix :", "f1"] # open the keys window
cursor_find = ""                      # show where the cursor is
reload = "prefix r"                   # read the settings again
detach = "prefix d"                   # leave alterm; programs keep running

[keys.program] # [programs], each by its name: lock = "ctrl_x"

[keys.list] # in a list; in the keys window letters search
up = ["up", "k"]        # go up a line
down = ["down", "j"]    # go down a line
page_up = "page_up"     # go up a page
page_down = "page_down" # go down a page
top = "home"            # go to the first line
bottom = "end"          # go to the last line
choose = "enter"        # open, paste or run the chosen one
copy = "y"              # in the last copies: copy it again
leave = ["escape", "q"] # close the list
change = "f2"           # in the keys window: change a key

[keys.text] # while you type a name or a search
take = "enter"      # accept the text
leave = "escape"    # cancel
erase = "backspace" # erase the last character

[keys.select] # while you select text with the keys
left = ["h", "left"]                # go left a cell
right = ["l", "right"]              # go right a cell
line_up = ["k", "up"]               # go up a row
line_down = ["j", "down"]           # go down a row
word_forth = ["w", "ctrl_right"]    # go to the next word
word_back = ["b", "ctrl_left"]      # go back a word
word_end = "e"                      # go to the end of the word
line_start = ["0", "home"]          # go to the start of the line
line_first = ["^", "_"]             # go to the first letter of the line
line_end = ["$", "end"]             # go to the end of the line
half_page_up = "ctrl_u"             # go up half a page
half_page_down = "ctrl_d"           # go down half a page
page_up = ["ctrl_b", "page_up"]     # go up a page
page_down = ["ctrl_f", "page_down"] # go down a page
view_top = "H"                      # go to the first line in view
view_middle = "M"                   # go to the middle line in view
view_bottom = "L"                   # go to the last line in view
top = ["g", "ctrl_home"]            # go to the oldest line
live = ["G", "ctrl_end"]            # go to the newest line
select_cells = ["v", "space"]       # start or drop a selection of characters
select_lines = "V"                  # start or drop a selection of lines
copy = ["y", "enter"]               # copy the selection, and leave
drop = "escape"                     # drop the selection; with none, leave
leave = "q"                         # leave the mode
search_back = "?"                   # search older lines
search_forth = "/"                  # search newer lines
search_next = ["n", "f3"]           # next match, in the same direction
search_prev = ["N", "shift_f3"]     # next match, in the other direction
prompt_prev = "["                   # go to the previous prompt
prompt_next = "]"                   # go to the next prompt
failed_prev = ""                    # go to the last command that failed
output_select = ""                  # select what the command here printed
output_copy = ""                    # copy what the command here printed
command_select = ""                 # select the line of the command here
command_copy = ""                   # copy the line of the command here

# ========================================== THE SHELL'S LINE ==========================================
# With edit = "vi" alterm edits the shell's line with vi's keys. The shell has to be set up as doc/shell.md says.
# Without it the tables below do nothing.
[line]
edit = "shell"       # by whose keys: the shell's own, or vi, those below
begins = "insert"    # the mode a line begins in: insert or command
clipboard = false    # whether what names no register goes by the clipboard
# the cursor's shape in each mode, drawn as [cursor] has that shape: block, underline or bar
cursor = { insert = "bar", command = "block", visual = "block", replace = "underline" }

[line.insert] # as you type, before [vi.insert]; other keys are the shell's
enter = "enter"       # run the line
row_new = "alt_enter" # begin one more row
complete = "tab"      # have the shell complete
history_prev = "up"   # go up a row, or to the previous command
history_next = "down" # go down a row, or to the next command
search = "ctrl_r"     # search the shell's history
redraw = "ctrl_l"     # have the shell draw its prompt again
interrupt = "ctrl_c"  # interrupt, as ctrl_c does
eof = "ctrl_d"        # end the shell, with nothing on the line

[line.command] # in command mode, ahead of [vi.command]
enter = "enter"              # run the line
row_new = ""                 # begin one more row
complete = ""                # have the shell complete
history_prev = ["k", "up"]   # go up a row, or to the previous command
history_next = ["j", "down"] # go down a row, or to the next command
search = ["/", "?"]          # search the shell's history
redraw = "ctrl_l"            # have the shell draw its prompt again
interrupt = "ctrl_c"         # interrupt, as ctrl_c does
eof = "ctrl_d"               # end the shell, with nothing on the line

[vi.insert] # as you type; a key may be several, as "g e": g, then e
command = "escape"              # go to command mode
erase = ["backspace", "ctrl_h"] # erase the character before
erase_word = "ctrl_w"           # erase the word before
erase_line = "ctrl_u"           # erase the line up to here
delete = "delete"               # delete the character here
left = "left"                   # go left a character
right = "right"                 # go right a character
row_up = "up"                   # go up a row
row_down = "down"               # go down a row
word_forth = "ctrl_right"       # go to the next word
word_back = "ctrl_left"         # go back a word
line_start = "home"             # go to the start of the row
line_end = "end"                # go to the end of the row
literal = "ctrl_v"              # type the next key as it is, a tab too
# vi's own key for it, ctrl_r, is the search above
register = ""                   # paste the register that the next key names

[vi.command] # in command mode; motions work in visual mode too
# the first of them is line_start where no count is begun
count = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9"] # the digits of a count, in order
# motions
left = ["h", "left", "backspace"] # go left a character
right = ["l", "right", "space"]   # go right a character
row_up = ["k", "up"]              # go up a row
row_down = ["j", "down"]          # go down a row
word_forth = ["w", "ctrl_right"]  # go to the next word
word_back = ["b", "ctrl_left"]    # go back a word
word_end = "e"                    # go to the end of the word
word_end_back = "g e"             # go back to the end of the word before
blank_word_forth = "W"            # go to the next word between blanks
blank_word_back = "B"             # go back a word between blanks
blank_word_end = "E"              # go to the end of the word between blanks
blank_word_end_back = "g E"       # back to the end of a word between blanks
line_start = "home"               # go to the start of the row
line_first = ["^", "_"]           # go to the first letter of the row
line_end = ["$", "end"]           # go to the end of the row
column = "|"                      # go to the column of the count
top = "g g"                       # go to the first row, or the count's
bottom = "G"                      # go to the last row, or the count's
find_forth = "f"                  # go to the character you type
find_back = "F"                   # go back to the character you type
till_forth = "t"                  # go to just before the character you type
till_back = "T"                   # back to just after the character you type
find_again = ";"                  # find that character again
find_other = ","                  # find that character the other way
pair = "%"                        # go to the bracket that this one pairs with
# operators: a motion or an object behind one, or its last key again for whole rows
delete = "d"      # delete what a motion spans; twice, the row
change = "c"      # change what a motion spans; twice, the row
copy = "y"        # copy what a motion spans; twice, the row
lower = "g u"     # turn that to lower case
upper = "g U"     # turn that to upper case
swap_case = "g ~" # turn lower case to upper and upper to lower
# what changes the text at once
delete_one = ["x", "delete"] # delete the character here
delete_one_back = "X"        # delete the character before
delete_to_end = "D"          # delete to the end of the row
change_to_end = "C"          # change to the end of the row
copy_to_end = "Y"            # copy to the end of the row, like Neovim
change_one = "s"             # change the character here
change_row = "S"             # change the whole row
swap_case_one = "~"          # swap the case of the character here
replace_one = "r"            # replace the character here by the next key
put_behind = "p"             # put a copy behind the cursor
put_ahead = "P"              # put a copy ahead of the cursor
join = "J"                   # join the next row to this one
undo = "u"                   # undo the last change
redo = "ctrl_r"              # do again what was undone
again = "."                  # repeat the last change
# a to z, A to Z, 0 to 9, -, _, + the clipboard and * the primary selection
register = "\""              # use the register that the next key names
# to another mode
insert = "i"         # type ahead of the cursor
insert_first = "I"   # type ahead of the first letter of the row
append = "a"         # type behind the cursor
append_end = "A"     # type at the end of the row
open_below = "o"     # open a row below, and type
open_above = "O"     # open a row above, and type
replace = "R"        # type over what is there
visual = "v"         # select by characters
visual_rows = "V"    # select by rows
visual_again = "g v" # select again what was selected last
leave = "escape"     # drop what was begun of a command

[vi.visual] # with a selection, ahead of [vi.command]
other_end = "o"               # go to the other end of the selection
delete = ["d", "x", "delete"] # delete the selection
delete_rows = ["D", "X"]      # delete its whole rows
change = ["c", "s"]           # change the selection
change_rows = ["C", "S", "R"] # change its whole rows
copy_rows = "Y"               # copy its whole rows
lower = "u"                   # turn the selection to lower case
upper = "U"                   # turn the selection to upper case
swap_case = "~"               # swap the case of the selection
leave = "escape"              # drop the selection

[vi.object] # behind an operator and in visual mode
inner_word = "i w"                    # a word
around_word = "a w"                   # a word, with the blanks beside it
inner_blank_word = "i W"              # a word between blanks
around_blank_word = "a W"             # a word between blanks, and those blanks
inner_double_quotes = "i \""          # the text in double quotes
around_double_quotes = "a \""         # the text in double quotes, the quotes too
inner_single_quotes = "i '"           # the text in single quotes
around_single_quotes = "a '"          # the text in single quotes, the quotes too
inner_back_quotes = "i `"             # the text in back quotes
around_back_quotes = "a `"            # the text in back quotes, the quotes too
inner_parens = ["i (", "i )", "i b"]  # the text in parentheses
around_parens = ["a (", "a )", "a b"] # the parentheses and the text in them
inner_brackets = ["i [", "i ]"]       # the text in brackets
around_brackets = ["a [", "a ]"]      # the text in brackets, the brackets too
inner_braces = ["i {", "i }", "i B"]  # the text in braces
around_braces = ["a {", "a }", "a B"] # the text in braces, the braces too
inner_angles = ["i <", "i >"]         # the text in angle brackets
around_angles = ["a <", "a >"]        # the angle brackets and the text in them
