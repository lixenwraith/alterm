# fish completion for alterm
function __alterm_groups
    alterm ls 2>/dev/null | string match -v ' *'
end

function __alterm_panes
    alterm ls 2>/dev/null | string replace -rf '^    (\d+): (.*)' '$1\t$2'
end

# the command of alterm's typed, or whether it is one of those named
function __alterm_verb
    set -l words (commandline -opc)[2..]
    while set -q words[1]
        switch $words[1]
            case -config -again
                set -e words[1..2]
            case '-*'
                set -e words[1]
            case '*'
                contains -- $words[1] $argv
                return
        end
    end
    not set -q argv[1]
end

complete -c alterm -f
complete -c alterm -n __alterm_verb -o config -r -F -d 'read the settings from a file'
complete -c alterm -n __alterm_verb -o nested -d 'draw in the terminal alterm was started from'
complete -c alterm -n __alterm_verb -o window -d 'open a window'
complete -c alterm -n __alterm_verb -o server -d '(for alterm\'s own use)'
complete -c alterm -n __alterm_verb -o version -d 'say which alterm this is, and which the server is'
complete -c alterm -n __alterm_verb -o anyway -d '(for alterm\'s own use)'
complete -c alterm -n __alterm_verb -a attach -d 'show a group, by its name or a session\'s id'
complete -c alterm -n __alterm_verb -a new -d 'open a tab, running a command or your shell'
complete -c alterm -n __alterm_verb -a ls -d 'list groups, tabs and sessions'
complete -c alterm -n __alterm_verb -a kill -d 'end a group\'s sessions, or one session'
complete -c alterm -n __alterm_verb -o again -x -d '(for alterm\'s own use)'
complete -c alterm -n __alterm_verb -a update -d 'have the running server and every window be this alterm'
complete -c alterm -n '__alterm_verb update' -a 'server client' -d 'that one alone'
complete -c alterm -n __alterm_verb -a settings -d 'make the settings file, or add what yours lacks'
complete -c alterm -n '__alterm_verb attach kill' -a '(__alterm_groups)'
complete -c alterm -n '__alterm_verb new' -o group -x -a '(__alterm_groups)' -d 'the group it is in'
complete -c alterm -n '__alterm_verb new' -a '(__fish_complete_command)'
complete -c alterm -n '__alterm_verb settings' -o n -d 'only say what it would do'
complete -c alterm -n '__alterm_verb new' -o d -d 'open it unseen, and print its id'
complete -c alterm -n __alterm_verb -a split -d 'open a pane beside one'
complete -c alterm -n __alterm_verb -a type -d 'type a text into a pane'
complete -c alterm -n __alterm_verb -a press -d 'press keys in a pane'
complete -c alterm -n __alterm_verb -a read -d 'print a pane\'s screen, or its history'
complete -c alterm -n __alterm_verb -a facts -d 'print what is known of a pane'
complete -c alterm -n __alterm_verb -a focus -d 'go to a pane'
complete -c alterm -n __alterm_verb -a swap -d 'swap two panes'
complete -c alterm -n __alterm_verb -a send -d 'send a pane to another tab'
complete -c alterm -n __alterm_verb -a layout -d 'arrange a tab\'s panes'
complete -c alterm -n __alterm_verb -a sync -d 'type into all panes of a tab, or stop that'
complete -c alterm -n '__alterm_verb split type press read facts focus swap send layout sync' -o pane -x -a '(__alterm_panes)' -d 'the pane, by its id'
complete -c alterm -n '__alterm_verb split send' -a 'left right up down'
complete -c alterm -n '__alterm_verb split' -o d -d 'leave the focus where it is'
complete -c alterm -n '__alterm_verb type' -o wait -d 'once a shell is at its prompt'
complete -c alterm -n '__alterm_verb type' -o enter -d 'then Enter'
complete -c alterm -n '__alterm_verb read' -o from -x -d 'the first row'
complete -c alterm -n '__alterm_verb read' -o to -x -d 'the last'
complete -c alterm -n '__alterm_verb read' -o all -d 'all there are'
complete -c alterm -n '__alterm_verb read' -o join -d 'a line that wraps as one'
complete -c alterm -n '__alterm_verb read' -o styles -d 'what draws them'
complete -c alterm -n '__alterm_verb facts' -a 'pane group tab tab_name shown focus fill sync cols rows clients program title dir host reads hidden cursor_color command status began took line wrote rang'
complete -c alterm -n '__alterm_verb swap' -a '(__alterm_panes)'
complete -c alterm -n '__alterm_verb send' -o group -x -a '(__alterm_groups)' -d 'the group it goes to'
complete -c alterm -n '__alterm_verb send' -o tab -x -d 'the tab there, by its place'
complete -c alterm -n '__alterm_verb layout' -a 'beside below tiled main'
complete -c alterm -n '__alterm_verb sync' -a 'on off'
