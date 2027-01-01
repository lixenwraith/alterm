# alterm with the keys and the look that tmux has with no tmux.conf: copy this file to ~/.config/alterm/alterm.toml.
# tmux's session is a group here, and its window a tab. A key that tmux has not is alterm's own, and [keys.select] has
# vi's, as tmux does where EDITOR is vi. Every setting is here; doc/settings.md explains each.
#
# ======================================== WHAT ALTERM DOES ========================================
# The help (F1) turns each on and off too, over its keys.
[features] # what alterm does beside being a terminal; with none, it is a plain one
groups = true        # groups of tabs, as tmux's sessions
tabs = true          # more than one tab in a window
panes = true         # more than one pane in a tab
strip = true         # the row of tabs and text at the foot
sessions = true      # programs go on when the window closes
passthrough = false  # do not use non-prefix key bindings: those keys go to the program

# ============================================ THE LOOK ============================================
[window] # the window alterm opens; nested in a terminal, frontend alone counts
frontend = "auto"    # where alterm draws: window, but nested where no display is; nested; or auto, by where it is started
maximized = false    # whether the window opens filling its screen
text_size = 24       # the pixels a line is tall as the window opens, from 7 to 96
zoom_modifier = "ctrl" # held, the wheel zooms: ctrl, alt or shift; empty, never
vsync = true         # whether a frame waits for the screen's refresh

[fonts] # the window's: Hack and DejaVu are in alterm, and these draw what both lack
fallback = []        # asked first, in order: a family's name, "Noto Sans CJK SC", or a file's whole path
system = true        # whether the system's fonts, found as a character first needs one, draw what those lack

[colors] # the window's own, "#rrggbb" each; nested they are the terminal's
foreground = "#c0c0c0"
background = "#000000"
# the first sixteen: black, red, green, yellow, blue, magenta, cyan and white, then each of them bright
palette = [
  "#000000", "#cd0000", "#00cd00", "#cdcd00", "#0000ee", "#cd00cd", "#00cdcd", "#e5e5e5",
  "#7f7f7f", "#ff0000", "#00ff00", "#ffff00", "#5c5cff", "#ff00ff", "#00ffff", "#ffffff",
]

[cursor] # the cursor, as its program asks for it but for these
color = ""           # "#rrggbb"; empty, that of the text it is on, and nested the terminal's own
# over that, a shape's own color, and the shape it is drawn as: block, underline or bar; empty, as it is
block = { color = "", as = "" }
underline = { color = "", as = "" }
bar = { color = "", as = "" }
shape = ""           # where a program names none: block, underline or bar; empty, a block, nested the terminal's own
blink = "program"    # whether it blinks: as its program asks, always or never
blink_time = 530     # in the window, the milliseconds it is shown, and then hidden, from 100 to 5000
blink_rest = 15      # in the window, the seconds it blinks for once it last moved, up to 3600; 0, without end
pane_unfocused = { shape = "none", color = "" } # in a pane without the focus: none, block or underline
window_unfocused = { shape = "", color = "" } # in a window without it: those, bar or hollow; empty, as it is
select = { color = "" } # in the mode that selects by keys; empty, as any other's
# what keys.alterm.cursor_find lights: the pane, the cursor's row and column, and the milliseconds it does, 100 to 10000
find = { pane = "#1c2630", lines = "#6b5300", time = 500 }

[panes] # the panes of a tab, and what tells the one with the focus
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
# what is selected, in a window and a terminal of true color; empty, and in any other terminal, its own colors swapped
selection = ""
label = []            # what that pane's line says of it: "program", "dir" or both
ground = ""           # that pane's background, "#rrggbb"; empty, as any other's
ground_unfocused = "" # and that of the others; empty, the window's or the terminal's own
dim = false           # whether the others are dimmed
# the prompt of a command that failed, of a shell that marks its own: its lines' background, "#rrggbb"; empty, none
prompt_failed = { ground = "" }
step = 5              # the cells that keys.layout.border_left and its like move a border by, from 1 to 100

[overlay] # what stands over the panes, as the keys; a terminal of 16 colors draws it in those, one of none in its two
# the line around it: rounded, light, heavy, double or ascii; and its style
border = { kind = "light", style = "" }
text = ""            # what it says, and the ground of all; empty, the sixteen and the terminal's own two
muted = ""           # what is said beside
accent = ""          # its title and headings
key = ""             # a key
selected = ""        # the row chosen
input = ""           # a text typed
thumb = ""           # the scroll bar's part in view
track = ""           # and the rest of it
shadow = ""          # the cells beside that it shades; empty, none

[strip] # the row of tabs, and pieces of text beside them
row = "always"          # when there is one: always, or tabs, while there are two or more, or the one is synced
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
bell = { style = "" }   # over a tab's, where a bell rang; what silences one is session.bell
unseen = { style = "" } # over a tab's with output unseen, under the bell's
ended = { mark = "", style = "" } # over that, where a command ended unseen; the mark is among the tab's
failed = { mark = "", style = "" } # over that, where one did that failed
# over any tab's, the shown one's too, where what is typed in one of its panes is typed in each; the mark is among the
# tab's, or behind its text where that has none
synced = { mark = "=", style = "bold #ffffff on #cd0000" }
# over the shown one's, where the terminal shows nothing of what is typed in the pane with the focus, as of a password
hidden = { mark = "*", style = "bold #000000 on #d7af00" }

# ==================================== PROGRAMS, AND WHAT THEY MAY ====================================
[session] # a program and its screen, most often your shell: each pane has one
shell = ""           # the program a new one runs; empty, the user's shell
history = 2000       # the lines of history it keeps, up to 1000000: history-limit
bell = true          # whether its bell rings the window, or the terminal nested; its tab is marked either way

[clipboard]
program_copy = true   # whether a program may set the clipboard and the primary selection
program_paste = false # whether it may read them, in the window that has the focus, in the pane that has it
kept = 0              # how many of the last copies alterm keeps, up to 100, in memory alone, as one may be a password
kept_bytes = 1048576  # and of how many bytes in all, up to 67108864: the oldest go first, and a longer one is not kept

[pointer]
nested = "terminal"  # nested, who has it: the terminal, or alterm
modifier = "shift"   # held, takes it from a program that has it: ctrl, alt or shift

[links] # a program's links, opened by a click
modifier = "ctrl"           # the key held with the click: ctrl, alt or shift
schemes = ["http", "https"] # the links opened; empty, none
opener = ["xdg-open"]       # the program run, its arguments, and last the link's URI

# programs of your own, each by a name that [keys.program] then gives a key:
# name = { run = ["a program", "its argument"], place = "tab" }, or in the "background"
[programs]

# what is run as something happens: a command by its name, as "alterm.cursor_find", or a program of yours, as
# "program.lock"; empty, none
[on]
back = ""            # the first key, or press of the pointer, after so long with neither:
back_after = 600     # the seconds of that, from 1 to 86400
focus = ""           # another pane has the focus
ended = ""           # a command ended in a pane that is shown, of a shell that marks its own

[restore] # the groups, tabs and panes, kept in a file and brought back by a server started where none runs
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
# One with no "prefix" is pressed alone, in the window, and nested where [keys] nested has it so.
# A key: ctrl_, alt_, shift_ or super_, then a character or a name, as enter, escape, space, up, page_up or f1.
# the help (F1) changes the prefix and every key of [keys.*] too, by F2; the rest of [keys] here, and [line] and
# [vi], are changed in this file alone
[keys]
prefix = "ctrl_b"    # pressed twice it is sent to the program; empty, those of a file behind it are pressed alone
nested = false       # whether the keys pressed alone count nested too; false, in the window alone
nested_form = "full" # how the terminal alterm is nested in is asked for keys: full, or legacy, as bytes
# the commands whose keys repeat behind one prefix, by name
repeats = [
  "pane.focus_left", "pane.focus_right", "pane.focus_up", "pane.focus_down",
  "layout.border_left", "layout.border_right", "layout.border_up", "layout.border_down",
]
repeat_time = 500    # the milliseconds the next press may take, from 100 to 5000
tap_time = 500       # the milliseconds ctrl_ctrl, Ctrl tapped twice, and its like may take, from 100 to 2000

[keys.group] # a group holds tabs, as a session of tmux's does, and has a name
new = "prefix C"  # start a group of the name typed; tmux has no key for that, and tmux-sessionist this one
name = "prefix $" # give the group another name
next = "prefix )" # show the next group, the first behind the last
prev = "prefix (" # show the group before
last = "prefix L" # go back to the group shown before
find = ""         # go to the group that has the text typed in its name
close = ""        # end every session of the group; it asks first

[keys.tab] # a tab holds panes, as a window of tmux's does
new = ["prefix c", "ctrl_shift_t"]    # open a tab with a shell
name = "prefix ,"                     # name the tab; an empty name gives it its program's again
next = ["prefix n", "ctrl_tab"]       # show the next tab, the first behind the last
prev = ["prefix p", "ctrl_shift_tab"] # show the tab before
last = "prefix l"                     # go back to the tab shown before
close = "prefix &"                    # end every session of the tab; it asks first
move_next = ""                        # move the tab a place on along the strip
move_prev = ""                        # move the tab a place back
move_group = ""                       # move the tab to the group typed, made where there is none

[keys.show] # the tab at a place on the strip
tab_1 = "prefix 1"  # show tab 1
tab_2 = "prefix 2"  # show tab 2
tab_3 = "prefix 3"  # show tab 3
tab_4 = "prefix 4"  # show tab 4
tab_5 = "prefix 5"  # show tab 5
tab_6 = "prefix 6"  # show tab 6
tab_7 = "prefix 7"  # show tab 7
tab_8 = "prefix 8"  # show tab 8
tab_9 = "prefix 9"  # show tab 9
tab_10 = "prefix 0" # show tab 10

[keys.pane] # a pane shows one session
split_right = "prefix %"     # open a pane at the right, with a shell in the same directory
split_down = "prefix \""     # open a pane below, with a shell in the same directory
focus_left = "prefix left"   # go to the pane at the left, past the edge round to the other
focus_right = "prefix right" # go to the pane at the right
focus_up = "prefix up"       # go to the pane above
focus_down = "prefix down"   # go to the pane below
fill = "prefix z"            # have the pane fill its tab, and back
sync = ""                    # type in every pane of the tab at once, and in one again
menu = "prefix >"            # open the menu of the pane, as the right button of the pointer does
interrupt = ""               # type ctrl_c in the pane
respawn = ""                 # start a shell in the place of the pane, in the same directory, and end the one there
pass = "prefix i"            # give the next key to the program, whatever it does here
close = "prefix x"           # end the session of the pane

[keys.layout] # how the panes of a tab lie
border_left = ["prefix ctrl_left", "prefix alt_left"]    # move the border of the pane left, by panes.step cells
border_right = ["prefix ctrl_right", "prefix alt_right"] # move the border of the pane right
border_up = ["prefix ctrl_up", "prefix alt_up"]          # move the border of the pane up
border_down = ["prefix ctrl_down", "prefix alt_down"]    # move the border of the pane down
swap_left = "prefix {"                                   # change places with the pane at the left
swap_right = "prefix }"                                  # change places with the pane at the right
swap_up = ""                                             # change places with the pane above
swap_down = ""                                           # change places with the pane below
rotate = "prefix ctrl_o"                                 # move each pane to the place of the one before
beside = "prefix alt_1"                                  # lay the panes side by side
below = "prefix alt_2"                                   # lay the panes one below another
tiled = "prefix alt_5"                                   # lay the panes in rows and columns
main = "prefix alt_4"                                    # lay this pane in the left half, and the rest beside it

[keys.send] # the pane to another tab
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
next = ""        # send the pane to the next tab, and go there
prev = ""        # send the pane to the tab before, and go there
new = "prefix !" # send the pane to a tab of its own
group = ""       # send the pane to a tab of its own in the group typed, and stay here

[keys.pin] # up to ten panes kept at hand, each by its number, in whichever group it is
toggle = "prefix m" # pin the pane at the first place that is free, or no more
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

[keys.view] # the pane's history: scrolled, selected and searched
page_up = ["prefix page_up", "shift_page_up"]       # scroll back a page
page_down = ["prefix page_down", "shift_page_down"] # scroll forth a page
line_up = "ctrl_shift_up"                           # scroll back a line
line_down = "ctrl_shift_down"                       # scroll forth a line
top = ["prefix home", "shift_home"]                 # scroll back to the oldest line
live = ["prefix end", "shift_end"]                  # go back to the live screen
select = ["prefix [", "ctrl_shift_space"]           # select by the keys of [keys.select], or leave that: copy-mode
search_back = "ctrl_shift_f"                        # search toward older lines
search_forth = "prefix /"                           # search toward newer lines

[keys.shell] # the commands of a shell that marks them, by the lines of doc/shell.md
prompt_prev = ""    # go back to the prompt before
prompt_next = ""    # go on to the next prompt
failed_prev = ""    # go back to the last command that failed, then to the one before it
output_select = ""  # select what the last command printed, or the one scrolled back to
output_copy = ""    # copy what the last command printed
command_select = "" # select the line of the last command
command_copy = ""   # copy the line of the last command

[keys.clipboard] # what is copied and pasted
copy = ["prefix y", "ctrl_shift_c"]  # copy the selection
paste = ["prefix ]", "ctrl_shift_v"] # paste the clipboard
paste_primary = "shift_insert"       # paste the primary selection
list = ["prefix =", "prefix #"]      # list the last copies, clipboard.kept of them, to paste one

[keys.window] # alterm's own window
zoom_in = ["ctrl_=", "ctrl_+"] # make the text larger
zoom_out = "ctrl_-"            # make the text smaller
zoom_reset = "ctrl_0"          # give the text the size it opened with
fullscreen = "prefix f"        # fill the screen, and back

[keys.alterm] # alterm as a whole
list = ["prefix s", "prefix w"]       # list all groups, tabs and panes, to go to one
keys = ["prefix ?", "prefix :", "f1"] # list every command and its keys, to look one up or run it
cursor_find = ""                      # light up the cursor, as cursor.find has it
reload = "prefix r"                   # read this file again; tmux has none, and many a tmux.conf this one
detach = "prefix d"                   # leave alterm; every session goes on

[keys.program] # [programs], each by its name: lock = "ctrl_x"

[keys.list] # over a list, with no prefix; over that of the keys what types is searched for
up = ["up", "k"]        # go up a line
down = ["down", "j"]    # go down a line
page_up = "page_up"     # go up a page
page_down = "page_down" # go down a page
top = "home"            # go to the first line
bottom = "end"          # go to the last line
choose = "enter"        # go to what is chosen, paste it or run it
copy = "y"              # copy what is chosen of the copies again
leave = ["escape", "q"] # leave the list
change = "f2"           # over the keys, change those of the one chosen

[keys.text] # over a text typed on the strip, as a name or a search, with no prefix
take = "enter"      # take the text typed
leave = "escape"    # leave with nothing taken
erase = "backspace" # erase the last character

[keys.select] # in the mode that selects by keys, with no prefix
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
select_cells = ["v", "space"]       # begin a selection by cells, or drop one
select_lines = "V"                  # begin a selection by lines, or drop one
copy = ["y", "enter"]               # copy the selection, and leave
drop = "escape"                     # drop the selection, and with none leave
leave = "q"                         # leave the mode
search_back = "?"                   # search toward older lines
search_forth = "/"                  # search toward newer lines
search_next = ["n", "f3"]           # go to the next match, the way the search went
search_prev = ["N", "shift_f3"]     # go to the next match the other way
prompt_prev = "["                   # go back to the prompt before
prompt_next = "]"                   # go on to the next prompt
failed_prev = ""                    # go back to the last command that failed
output_select = ""                  # select what the command here printed
output_copy = ""                    # copy what the command here printed
command_select = ""                 # select the line of the command here
command_copy = ""                   # copy the line of the command here

# ========================================== THE SHELL'S LINE ==========================================
# A shell's line at its prompt, edited here by vi's keys and sent whole, where the shell has the lines of doc/shell.md
# for it. The tables below count with edit = "vi" alone.
[line]
edit = "shell"       # by whose keys: the shell's own, or vi, those below
begins = "insert"    # the mode a line begins in: insert or command
clipboard = false    # whether what names no register goes by the clipboard
# the cursor's shape in each mode, drawn as [cursor] has that shape: block, underline or bar
cursor = { insert = "bar", command = "block", visual = "block", replace = "underline" }

[line.insert] # as it types, ahead of [vi.insert]; a key that neither has is the shell's
enter = "enter"       # run the line
row_new = "alt_enter" # begin one more row
complete = "tab"      # have the shell complete; the next key that types is the line's again
history_prev = "up"   # go up a row, and from the first to the line before in the shell's history
history_next = "down" # go down a row, and from the last to the line after in the shell's history
search = "ctrl_r"     # search the shell's history by the shell's own keys, until escape
redraw = "ctrl_l"     # have the shell draw its prompt again
interrupt = "ctrl_c"  # interrupt, as ctrl_c does
eof = "ctrl_d"        # end the shell, with nothing on the line

[line.command] # in command mode, ahead of [vi.command]
enter = "enter"              # run the line
row_new = ""                 # begin one more row
complete = ""                # have the shell complete; the next key that types is the line's again
history_prev = ["k", "up"]   # go up a row, and from the first to the line before in the shell's history
history_next = ["j", "down"] # go down a row, and from the last to the line after in the shell's history
search = ["/", "?"]          # search the shell's history by the shell's own keys, until escape
redraw = "ctrl_l"            # have the shell draw its prompt again
interrupt = "ctrl_c"         # interrupt, as ctrl_c does
eof = "ctrl_d"               # end the shell, with nothing on the line

[vi.insert] # as it types; a key here is one or several with a blank between, pressed one behind another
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
register = ""                   # put the register named by the next key; vi's own key, ctrl_r, is the search above

[vi.command] # in command mode; motions count behind an operator and in visual mode too
# a count's digits in their order, the first of them line_start where no count is begun
count = ["0", "1", "2", "3", "4", "5", "6", "7", "8", "9"]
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
blank_word_end_back = "g E"       # go back to the end of the word between blanks
line_start = "home"               # go to the start of the row
line_first = ["^", "_"]           # go to the first letter of the row
line_end = ["$", "end"]           # go to the end of the row
column = "|"                      # go to the column of the count
top = "g g"                       # go to the first row, or to that of the count
bottom = "G"                      # go to the last row, or to that of the count
find_forth = "f"                  # go forth to the character typed next
find_back = "F"                   # go back to the character typed next
till_forth = "t"                  # go forth to right before the character typed next
till_back = "T"                   # go back to right behind the character typed next
find_again = ";"                  # find that character again
find_other = ","                  # find that character the other way
pair = "%"                        # go to the bracket that this one pairs with
# operators: a motion or an object behind one, or its last key again for whole rows
delete = "d"      # delete what a motion or an object spans; twice, the row
change = "c"      # delete that and type in its place; twice, the row
copy = "y"        # copy that; twice, the row
lower = "g u"     # turn that to lower case
upper = "g U"     # turn that to upper case
swap_case = "g ~" # turn lower case to upper and upper to lower
# what changes the text at once
delete_one = ["x", "delete"] # delete the character here
delete_one_back = "X"        # delete the character before
delete_to_end = "D"          # delete to the end of the row
change_to_end = "C"          # change to the end of the row
copy_to_end = "Y"            # copy to the end of the row, as Neovim has it; vi's own is the whole row
change_one = "s"             # change the character here
change_row = "S"             # change the whole row
swap_case_one = "~"          # swap the case of the character here
replace_one = "r"            # replace the character here by the one typed next
put_behind = "p"             # put a copy behind the cursor
put_ahead = "P"              # put a copy ahead of the cursor
join = "J"                   # join the next row to this one
undo = "u"                   # undo the last change
redo = "ctrl_r"              # do again what was undone
again = "."                  # repeat the last change
register = "\""              # use the register named next: a to z, A to Z, 0 to 9, -, _, + clipboard, * primary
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
around_blank_word = "a W"             # a word between blanks, with the blanks beside it
inner_double_quotes = "i \""          # the text in double quotes
around_double_quotes = "a \""         # the text in double quotes, the quotes too
inner_single_quotes = "i '"           # the text in single quotes
around_single_quotes = "a '"          # the text in single quotes, the quotes too
inner_back_quotes = "i `"             # the text in back quotes
around_back_quotes = "a `"            # the text in back quotes, the quotes too
inner_parens = ["i (", "i )", "i b"]  # the text in parentheses
around_parens = ["a (", "a )", "a b"] # the text in parentheses, the parentheses too
inner_brackets = ["i [", "i ]"]       # the text in brackets
around_brackets = ["a [", "a ]"]      # the text in brackets, the brackets too
inner_braces = ["i {", "i }", "i B"]  # the text in braces
around_braces = ["a {", "a }", "a B"] # the text in braces, the braces too
inner_angles = ["i <", "i >"]         # the text in angle brackets
around_angles = ["a <", "a >"]        # the text in angle brackets, the brackets too
