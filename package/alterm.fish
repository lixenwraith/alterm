# fish completion for alterm
function __alterm_groups
    alterm ls 2>/dev/null | string match -v ' *'
end

# the command of alterm's typed, or whether it is one of those named
function __alterm_verb
    set -l words (commandline -opc)[2..]
    while set -q words[1]
        switch $words[1]
            case -config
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
complete -c alterm -n __alterm_verb -o server -d 'be the server'
complete -c alterm -n __alterm_verb -a attach -d 'show a group, by its name, or session id'
complete -c alterm -n __alterm_verb -a new -d 'show a new tab running a command, or the shell'
complete -c alterm -n __alterm_verb -a ls -d 'list the groups, their tabs and the sessions in those'
complete -c alterm -n __alterm_verb -a kill -d 'end every session of a group, by its name, or session id'
complete -c alterm -n __alterm_verb -a replace -d 'put this alterm in the running server\'s place, its sessions kept'
complete -c alterm -n __alterm_verb -a settings -d 'make the settings file, or add to it the keys it lacks'
complete -c alterm -n '__alterm_verb attach kill' -a '(__alterm_groups)'
complete -c alterm -n '__alterm_verb new' -o group -x -a '(__alterm_groups)' -d 'the group it is in'
complete -c alterm -n '__alterm_verb new' -a '(__fish_complete_command)'
complete -c alterm -n '__alterm_verb settings' -o n -d 'say what would be done, and write nothing'
