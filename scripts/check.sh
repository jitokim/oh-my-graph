#!/bin/sh
# check.sh — the Claude Code Stop hook for this repo (.claude/settings.json).
#
# When a session tries to stop, this runs, in order:
#
#  1. Plan-mode skip: a plan-mode session stops at once.
#  2. No-work skip: if `git status --porcelain` prints nothing and
#     `git diff --quiet origin/main...HEAD` exits 0 (clean tree, no commits
#     ahead of origin/main), the session stops at once. Any other result,
#     including a missing origin/main, goes on to the checks.
#  3. Acceptance-lock check: locked files (`*_acceptance_test.go`, anything
#     under a `testdata/acceptance/` directory) that existed at the merge base
#     with origin/main and are modified or deleted in the working tree fail the
#     hook, and step 4 is not run. With no merge base it is skipped with a note.
#  4. The local check (`make local`).
#
# A failure in step 3 or 4 exits 2 with the reason on stderr (the changed
# locked paths, or the tail of the check output), which sends Claude back to
# fix it — at most 3 times per session, shared by both steps, after which it
# lets the session stop and says a human must look.
#
# It checks the git repository of the current directory; outside any
# repository it falls back to $CLAUDE_PROJECT_DIR, then to the repository
# holding this script. Run it by hand from the repository root:
#
#	sh scripts/check.sh </dev/null
#
# With no hook JSON on stdin the session is "nosession" and the mode is empty,
# so the checks run.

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

# Steps 2, 3 and 4 all work on one repository: the one the hook is run in.
# Claude Code runs Stop hooks with the project directory as cwd, so the cwd's
# repository comes first. CLAUDE_PROJECT_DIR can be inherited from an outer
# session and point at a different repository, so it is only a fallback for a
# cwd outside any repository, followed by the repository holding this script.
if root=$(git rev-parse --show-toplevel 2>/dev/null) && [ -n "$root" ]; then
	:
elif [ -n "${CLAUDE_PROJECT_DIR:-}" ]; then
	root=$CLAUDE_PROJECT_DIR
else
	root=$(cd "$(dirname "$0")/.." && pwd)
fi

# No-work skip. Sessions and graph nodes that changed nothing (review, summary,
# verdict) must not pay a `make local` on every stop, but a session that fixed
# and committed its work still has commits ahead of origin/main and is still
# checked. Skip only when git status succeeds with no output AND the diff
# exits exactly 0; a diff exit of 1 (commits ahead) or anything else (no
# origin/main, no merge base) goes on to the checks.
status=$(git -C "$root" status --porcelain 2>/dev/null)
status_rc=$?
if [ "$status_rc" -eq 0 ] && [ -z "$status" ]; then
	git -C "$root" diff --quiet origin/main...HEAD >/dev/null 2>&1
	diff_rc=$?
	if [ "$diff_rc" -eq 0 ]; then
		exit 0
	fi
fi

# CHECK_CMD is an override for testing this script without a full build.
check_cmd=${CHECK_CMD:-make local}

sid=$(printf '%s' "$session_id" | tr -cd 'A-Za-z0-9_-')
[ -n "$sid" ] || sid=nosession
count_dir=${TMPDIR:-/tmp}/oh-my-graph-check
count_file=$count_dir/$sid.count

out=$(mktemp "${TMPDIR:-/tmp}/oh-my-graph-check.XXXXXX") || exit 1
locked=$(mktemp "${TMPDIR:-/tmp}/oh-my-graph-check.XXXXXX") || { rm -f "$out"; exit 1; }
trap 'rm -f "$out" "$locked"' EXIT
trap 'exit 1' HUP INT TERM

# Acceptance-lock check. This is a backstop for Bash writes (`sed -i`, `cat >`,
# `cp`) that the settings deny list on Edit/Write cannot stop. It compares the
# merge base with origin/main against the working tree, so committed and
# uncommitted changes both count. --no-renames keeps a renamed locked file
# visible as a deletion; --diff-filter=MD allows files added since the merge
# base. Paths stay one per line in a file and are read with `read -r`, so
# spaces are safe.
base=$(git -C "$root" merge-base origin/main HEAD 2>/dev/null)
base_rc=$?
if [ "$base_rc" -eq 0 ] && [ -n "$base" ]; then
	if git -C "$root" -c core.quotePath=false diff --name-only --no-renames --diff-filter=MD "$base" -- >"$out" 2>&1; then
		grep -E '(_acceptance_test\.go$|(^|/)testdata/acceptance/)' "$out" >"$locked"
	else
		printf 'note: acceptance-lock check skipped: git diff against the merge base failed.\n' >&2
	fi
else
	printf 'note: acceptance-lock check skipped: no merge base with origin/main.\n' >&2
fi

# A changed locked file is a failure like a failed check: same counter, same
# attempt limit, and the check command is not run.
if [ ! -s "$locked" ]; then
	if (cd "$root" && sh -c "$check_cmd") >"$out" 2>&1; then
		rm -f "$count_file"
		exit 0
	fi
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
	if [ -s "$locked" ]; then
		printf 'acceptance-lock check failed (attempt %s of %s): acceptance tests are locked and must be restored to their state at the merge base with origin/main. Changed locked paths:\n' "$count" "$MAX_ATTEMPTS" >&2
		while IFS= read -r path; do
			printf '  %s\n' "$path" >&2
		done <"$locked"
	else
		printf 'check failed: `%s` (attempt %s of %s)\n' "$check_cmd" "$count" "$MAX_ATTEMPTS" >&2
		tail -n 40 "$out" >&2
	fi
	exit 2
fi

if [ -s "$locked" ]; then
	printf 'acceptance-lock check still failing — limit of %s attempts reached; stopping so the user can look.\n' "$MAX_ATTEMPTS" >&2
else
	printf 'check still failing: `%s` — limit of %s attempts reached; stopping so the user can look.\n' "$check_cmd" "$MAX_ATTEMPTS" >&2
fi
rm -f "$count_file"
exit 0
