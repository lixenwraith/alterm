# bash completion for alterm
_alterm() {
	local cur=${COMP_WORDS[COMP_CWORD]} prev=${COMP_WORDS[COMP_CWORD-1]} verb='' at name
	COMPREPLY=()
	for ((at = 1; at < COMP_CWORD; at++)); do
		case ${COMP_WORDS[at]} in
		-config|-again) ((at++)) ;;
		-*) ;;
		*) verb=${COMP_WORDS[at]}; break ;;
		esac
	done
	case $verb:$prev in
	:-config) compopt -o default; return ;;
	:-again) return ;;
	:*) mapfile -t COMPREPLY < <(compgen -W '-again -anyway -config -nested -server -version -window attach new ls kill update settings split type press read facts focus swap send layout sync' -- "$cur"); return ;;
	attach:attach|kill:kill|new:-group|send:-group) ;;
	split:-pane|type:-pane|press:-pane|read:-pane|facts:-pane|focus:-pane|swap:-pane|send:-pane|layout:-pane|sync:-pane)
		mapfile -t COMPREPLY < <(compgen -W "$(alterm ls 2>/dev/null | sed -n 's/^    \([0-9]*\):.*/\1/p')" -- "$cur"); return ;;
	split:*) mapfile -t COMPREPLY < <(compgen -W '-pane -d left right up down' -- "$cur"; [[ ! $prev =~ ^(left|right|up|down)$ ]] || compgen -c -- "$cur"); return ;;
	type:*) mapfile -t COMPREPLY < <(compgen -W '-pane -wait -enter' -- "$cur"); return ;;
	read:*) mapfile -t COMPREPLY < <(compgen -W '-pane -from -to -all -join -styles' -- "$cur"); return ;;
	facts:*) mapfile -t COMPREPLY < <(compgen -W '-pane pane group tab tab_name shown focus fill sync cols rows clients program title dir host reads hidden cursor_color command status began took line wrote rang' -- "$cur"); return ;;
	press:*|focus:*|swap:*) mapfile -t COMPREPLY < <(compgen -W '-pane' -- "$cur"); return ;;
	send:*) mapfile -t COMPREPLY < <(compgen -W '-pane -group -tab left right up down' -- "$cur"); return ;;
	layout:*) mapfile -t COMPREPLY < <(compgen -W '-pane beside below tiled main' -- "$cur"); return ;;
	sync:*) mapfile -t COMPREPLY < <(compgen -W '-pane on off' -- "$cur"); return ;;
	update:update) mapfile -t COMPREPLY < <(compgen -W 'server client' -- "$cur"); return ;;
	settings:settings) mapfile -t COMPREPLY < <(compgen -W '-n' -- "$cur"); return ;;
	new:*)
		((at++))
		[[ ${COMP_WORDS[at]} != -d ]] || ((at++))
		[[ ${COMP_WORDS[at]} != -group ]] || ((at += 2))
		if ((COMP_CWORD > at)); then
			compopt -o default
		else
			mapfile -t COMPREPLY < <(compgen -c -- "$cur"; ((at > COMP_CWORD)) || [[ $prev != new && $prev != -d ]] || compgen -W '-d -group' -- "$cur")
		fi
		return ;;
	*) return ;;
	esac
	# a group by its name, which may hold a space or what a shell would act on, and compgen too
	while IFS= read -r name; do
		[[ $name == ' '* || $name != "$cur"* ]] || COMPREPLY+=("$(printf %q "$name")")
	done < <(alterm ls 2>/dev/null)
}
complete -F _alterm alterm
