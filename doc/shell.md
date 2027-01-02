# The shell

alterm works with any shell as it is. With a few lines in your shell's own file it knows where each prompt is, what each
command was, how it ended and how long it took. Then you can

- go from prompt to prompt, or to the last command that failed ([the commands](#a-shells-commands))
- copy what a command printed, or its line, with one key
- see its status and its time [on the strip](settings.md#the-last-command-on-the-strip), and a mark on a tab where one ended
- have the prompt of one that failed [in another color](settings.md#the-panes)
- and, with [more lines](#a-line-edited-in-alterm), edit the command line in alterm by vi's keys

To set it up:

1. Copy the lines for [your shell](#a-shells-lines) to the end of its file, on each machine you want this on.
2. Open a new tab, and run `false`.
3. `alterm ls` now says `exit 1` at that session. If it says nothing, something behind those lines sets the prompt anew:
   they have to come last.

## A shell's lines

They print marks that a terminal knows and does not show: OSC 133 for prompts and commands, and OSC 7 for the directory,
which alterm asks of a shell on another machine alone. The places are kept as lines scroll into history and as the window
changes width.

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

## A shell's commands

With those lines these commands go by the shell's prompts. In the mode that selects `[` and `]` are the
first two; elsewhere each has the keys that the settings give it, and none else:

- `prompt_prev` and `prompt_next` scroll to the prompt above the view's first line, or below it, which is the
  first then. Scrolled back their keys work without the prefix, as those that scroll, and a key the program reads
  takes the view back to the live screen. In the mode they take the cursor to the prompt, and what is
  selected grows to it.
- `failed_prev` goes to the prompt of the last command that failed, and pressed again to the previous one: in the
  mode, which it enters as a search does. The strip says how that ended, how long it took and when it began,
  `exit 2 after 3.4s at 14:05:10`. Such a prompt can have [a ground of its own](settings.md#the-panes) too.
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
- Where there is nothing to go to or to take the strip says so until a key, and nothing moves: `this shell is not set up
  for that` where it has none of those lines, or `no older prompt`, `no command failed`, `it printed nothing`.

## A line edited in alterm

With `edit = "vi"` in [`[line]`](settings.md#the-shells-line) and the shell's lines below, the line at a shell's prompt is alterm's to
edit: by vi's keys, in the client, so that no key waits for the shell or for the machine it is on. Enter sends the line
whole. With the setting off, as it is with nothing set, or at a shell without the lines, every key goes to the shell as
it always did.

- It begins in insert mode, and Escape goes to command mode: motions, operators and text objects, counts, registers,
  `.`, `u` and `ctrl_r`, and visual mode by characters and by rows. The keys are those of [`[vi.*]`](settings.md#the-shells-line), and
  ahead of them the line's own of `[line.*]`. The cursor has a shape for each mode, and the strip a piece that tells it
  where [`[strip]`](settings.md#the-strip) has one.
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
  edited where a program reads. What is typed there shows, and goes to it with Enter alone. Where the terminal shows
  nothing of what is typed, as for a password, no line is, and [the tab has a mark](settings.md#the-strip).
- The shell has the line where the pane loses the focus or the client ends, and each client on the pane shows it until one
  enters it. Two that type have a line each: the one entered is what runs, and the other goes on at the next prompt.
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
- zsh takes vi's keys where `EDITOR` is vi, as FreeBSD's `~/.profile` has it, and has then no search at Ctrl+R until you
  bind it: `bindkey '^R' history-incremental-search-backward`.
