#!/bin/sh
# check.sh — the Claude Code Stop hook for this repo (.claude/settings.json).
#
# When a session tries to stop, this runs the local check (`make local`). On
# failure it exits 2 with the tail of the output on stderr, which sends Claude
# back to fix it — at most 3 times per session, after which it lets the session
# stop and says a human must look. Plan-mode sessions are skipped.
#
# Run it by hand from anywhere:
#
#	sh scripts/check.sh </dev/null
#
# With no hook JSON on stdin the session is "nosession" and the mode is empty,
# so the check runs.

set -u

MAX_ATTEMPTS=3

# Hook input: one JSON object on stdin. A terminal is treated as empty input so
# a hand run does not block waiting for it.
if [ -t 0 ]; then
	input=''
else
	input=$(cat | tr '\n\r' '  ')
fi

session_id=$(printf '%s' "$input" | sed -n 's/.*"session_id"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')
permission_mode=$(printf '%s' "$input" | sed -n 's/.*"permission_mode"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')

# Plan mode edits nothing, so there is nothing to check. It also matters for
# cost: the oh-my-graph planner runs `claude -p` in plan mode WITHOUT
# --setting-sources, so it loads this project settings file and this hook; it
# must not pay a multi-minute build on every planner call.
if [ "$permission_mode" = "plan" ]; then
	exit 0
fi

if [ -n "${CLAUDE_PROJECT_DIR:-}" ]; then
	root=$CLAUDE_PROJECT_DIR
else
	root=$(cd "$(dirname "$0")/.." && pwd)
fi

# CHECK_CMD is an override for testing this script without a full build.
check_cmd=${CHECK_CMD:-make local}

sid=$(printf '%s' "$session_id" | tr -cd 'A-Za-z0-9_-')
[ -n "$sid" ] || sid=nosession
count_dir=${TMPDIR:-/tmp}/oh-my-graph-check
count_file=$count_dir/$sid.count

out=$(mktemp "${TMPDIR:-/tmp}/oh-my-graph-check.XXXXXX") || exit 1
trap 'rm -f "$out"' EXIT
trap 'exit 1' HUP INT TERM

if (cd "$root" && sh -c "$check_cmd") >"$out" 2>&1; then
	rm -f "$count_file"
	exit 0
fi

count=0
if [ -f "$count_file" ]; then
	count=$(tr -cd '0-9' <"$count_file")
	[ -n "$count" ] || count=0
fi
count=$((count + 1))

if [ "$count" -le "$MAX_ATTEMPTS" ]; then
	mkdir -p "$count_dir"
	printf '%s\n' "$count" >"$count_file"
	printf 'check failed: `%s` (attempt %s of %s)\n' "$check_cmd" "$count" "$MAX_ATTEMPTS" >&2
	tail -n 40 "$out" >&2
	exit 2
fi

printf 'check still failing: `%s` — limit of %s attempts reached; stopping so the user can look.\n' "$check_cmd" "$MAX_ATTEMPTS" >&2
rm -f "$count_file"
exit 0
