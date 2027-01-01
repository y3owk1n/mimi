# Shared by prepare and the checks. Sourced with $m set to the machine.
mimi=/opt/mimi/mimi

fail() { echo "$1"; exit 1; }

start_mimi() { # CONFIG
	niwa app "$m" $mimi start --config "/opt/mimi/$1"
	# mimi status succeeds without a daemon too, but names one only when it answers.
	niwa run --wait 10 "$m" sh -c "$mimi status --json | grep -q '\"daemon\":'" > /dev/null 2>&1 || { niwa log "$m" | tail -n 20; fail "mimi did not start"; }
}

action() { niwa run "$m" $mimi action "$@"; }
query() { niwa run "$m" $mimi query "$1" | jq -c "$2"; } # QUERY FILTER

# Waits until a query gives what it should. Windows and spaces move with an animation.
want() { # QUERY FILTER VALUE
	local got=
	for _ in $(seq 25); do
		got=$(query "$1" "$2" 2> /dev/null) || true
		[ "$got" != "$3" ] || return 0
		sleep 0.2
	done
	fail "$1 $2: want $3, got $got"
}

# Opens new windows of TextEdit, and waits for them.
open_windows() { # COUNT
	niwa run "$m" defaults write com.apple.TextEdit NSShowAppCentricOpenPanelInsteadOfUntitledFile -bool false
	niwa run "$m" open -a TextEdit
	want windows '.windows | length' 1
	for ((n = 2; n <= $1; n++)); do niwa key "$m" super+n; want windows '.windows | length' "$n"; done
}
