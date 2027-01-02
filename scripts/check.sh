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
#     hook, and steps 4 and 5 are not run. With no merge base it is skipped
#     with a note.
#  4. Recorded-pass skip: if step 5 already passed on this HEAD commit with the
#     same content of this script, check command, `go version` and `go env
#     GOFLAGS GOOS GOARCH CGO_ENABLED`, and the tree is clean, the session stops
#     at once, as after a pass. An ignored file makes the tree not clean, except
#     inside the two places `make local` itself writes: `bin/` at the repository
#     root and any directory named `.oh-my-graph-go`. When step 3 could not be
#     done there is no skip, and anything uncertain goes on to step 5.
#  5. The local check (`make local`). A pass is recorded for step 4 only when
#     the tree was clean and nothing step 4 compares changed, before and after
#     it ran; a failure removes the commit's record.
#
# The records are files named by commit in `oh-my-graph-check/` inside the git
# directory of the working tree (`.git/` in the main one), so linked worktrees do
# not share them. They save repeated work and prove nothing: anyone who can write
# there can forge one. A record does not cover:
#
#  - a test that fails only sometimes: one pass is enough (CI runs separately);
#  - other programs the tests use (git, sh, ...) changing version.
#
# A failure in step 3 or 5 exits 2 with the reason on stderr (the changed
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

# Steps 2 to 5 all work on one repository: the one the hook is run in.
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

# --- pass records (steps 4 and 5) ---------------------------------------------
# One rule for everything here: when in doubt, run the check.

# is_object_name succeeds only if $1 is a full hexadecimal object name. The
# digits are spelled out because a locale can widen a range such as a-f.
is_object_name() {
	case $1 in
	*[!0123456789abcdef]*) return 1 ;;
	esac
	[ "${#1}" -eq 40 ] || [ "${#1}" -eq 64 ]
}

# head_commit prints the full sha of HEAD, and fails if git gives anything else.
head_commit() {
	head_sha=$(git -C "$root" rev-parse --verify --quiet 'HEAD^{commit}' 2>/dev/null) || return 1
	is_object_name "$head_sha" || return 1
	printf '%s\n' "$head_sha"
}

# script_hash prints the object name of this script's content, without content
# filters. $0 may be relative to the directory the hook was started in, so this
# must run there: no cd before it, and no `git -C`.
script_hash() {
	script_sha=$(git hash-object --no-filters -- "$0" 2>/dev/null) || return 1
	is_object_name "$script_sha" || return 1
	printf '%s\n' "$script_sha"
}

# record_dir_path prints the absolute path of this working tree's own record
# directory, which may not exist yet. git may print it relative to $root. CDPATH
# is emptied because it can make cd go elsewhere, and print.
record_dir_path() {
	dir=$(git -C "$root" rev-parse --git-path oh-my-graph-check 2>/dev/null) || return 1
	case $dir in
	'') return 1 ;;
	/*) ;;
	*)
		root_abs=$(CDPATH='' cd "$root" 2>/dev/null && pwd -P) && [ -n "$root_abs" ] || return 1
		dir=$root_abs/$dir
		;;
	esac
	printf '%s\n' "$dir"
}

# git_silent runs git in $root and succeeds only if it exits 0 and prints nothing
# at all. stderr counts: a directory git cannot open is only a warning there,
# with exit 0 and nothing listed. The -c options undo configuration that makes
# git overlook a change, and the two variables would change what the pathspecs in
# tree_clean match: nothing at all, or `BIN/` as well as `bin/`.
git_silent() {
	listing=$(GIT_LITERAL_PATHSPECS=0 GIT_ICASE_PATHSPECS=0 git -C "$root" \
		-c core.fsmonitor=false -c core.untrackedCache=false \
		-c core.fileMode=true -c core.symlinks=true -c core.ignoreCase=false \
		-c core.trustctime=true -c core.checkStat=default "$@" 2>&1) && [ -z "$listing" ]
}

# tree_clean succeeds only when git shows no staged, unstaged or untracked
# change and no ignored file outside the two places named below, whatever the
# configuration and index flags say. Each git command's exit status is read on
# its own, because a pipeline would hide it.
tree_clean() {
	git_silent status --porcelain --untracked-files=all --ignore-submodules=none || return 1

	# No untracked file, ignored or not: without an exclude option ls-files lists
	# them all. The two exceptions are what `make local` itself creates: bin/ at
	# the repository root, and any .oh-my-graph-go directory. The trailing /**
	# matches only what is inside a directory, so a plain file or a symlink of
	# either name is still listed.
	git_silent ls-files --others -- ':(top)' \
		':(top,exclude,glob)bin/**' ':(top,exclude,glob)**/.oh-my-graph-go/**' || return 1

	# Even in those two, only a .gitignore file may hide an untracked file: not
	# core.excludesFile, not .git/info/exclude.
	git_silent ls-files --others --exclude-per-directory=.gitignore || return 1

	# `H` is a plain tracked file. Every other line is doubt: a lowercase tag is
	# assume-unchanged, `S` or `s` is skip-worktree, and git status does not look
	# at either; a warning is doubt too. grep must exit exactly 1 (no such line);
	# 2 is an error.
	listing=$(git -C "$root" ls-files -v 2>&1) || return 1
	printf '%s\n' "$listing" | LC_ALL=C grep -v '^H ' >/dev/null 2>&1
	[ "$?" -eq 1 ]
}

# clean_key prints everything a record is compared on, this script's own content
# included, and fails if any of it cannot be read or the tree is not clean. go runs
# in $root because go.mod can select the toolchain. HEAD is read again last, so a
# commit made meanwhile cannot pair one commit's key with another's clean tree.
clean_key() {
	key_head=$(head_commit) || return 1
	key_script=$(script_hash) || return 1
	key_version=$(CDPATH='' cd "$root" >/dev/null 2>&1 && go version 2>/dev/null) && [ -n "$key_version" ] || return 1
	key_env=$(CDPATH='' cd "$root" >/dev/null 2>&1 && go env GOFLAGS GOOS GOARCH CGO_ENABLED 2>/dev/null) && [ -n "$key_env" ] || return 1
	tree_clean || return 1
	[ "$(head_commit)" = "$key_head" ] || return 1
	printf 'commit: %s\ncheck.sh: %s\ngo version: %s\ngo env:\n%s\ncheck command: %s\n' \
		"$key_head" "$key_script" "$key_version" "$key_env" "$check_cmd"
}

# has_record reports whether commit $1 has a record that is exactly key $2. The
# whole content is compared, so an empty, partial or corrupt one never matches.
has_record() {
	[ -n "$record_dir" ] && [ -f "$record_dir/$1" ] || return 1
	printf '%s\n' "$2" | cmp -s - "$record_dir/$1" 2>/dev/null
}

# write_record records key $2 for commit $1, by rename so that no reader sees
# half of it. A failure only means the next stop runs the check. The braces
# matter: they silence the shell's own message about a failed redirection.
write_record() {
	{
		[ -n "$record_dir" ] && mkdir -p "$record_dir" || return 0
		# mv would move the file INTO a directory of that name.
		[ ! -d "$record_dir/$1" ] || return 0
		record_tmp=$(mktemp "$record_dir/tmp.XXXXXX") || { record_tmp=''; return 0; }
		if printf '%s\n' "$2" >"$record_tmp" && mv -f "$record_tmp" "$record_dir/$1"; then
			:
		else
			rm -f "$record_tmp"
		fi
		record_tmp=''
	} >/dev/null 2>&1
}

# drop_record removes the record of commit $1, whatever key it holds. If the
# directory refuses the removal, emptying the file retires it as well. If that
# is refused too, the record stays: it must not change how the hook ends.
drop_record() {
	{
		[ -n "$record_dir" ] && [ -n "$1" ] && [ -f "$record_dir/$1" ] || return 0
		# printf, not `:` — a failed redirection on a special builtin exits dash.
		rm -f "${record_dir:?}/${1:?}" || printf '' >"$record_dir/$1"
	} >/dev/null 2>&1
}

record_tmp=''
out=$(mktemp "${TMPDIR:-/tmp}/oh-my-graph-check.XXXXXX") || exit 1
locked=$(mktemp "${TMPDIR:-/tmp}/oh-my-graph-check.XXXXXX") || { rm -f "$out"; exit 1; }
trap 'rm -f "$out" "$locked" ${record_tmp:+"$record_tmp"}' EXIT
trap 'exit 1' HUP INT TERM

# Acceptance-lock check. This is a backstop for Bash writes (`sed -i`, `cat >`,
# `cp`) that the settings deny list on Edit/Write cannot stop. It compares the
# merge base with origin/main against the working tree, so committed and
# uncommitted changes both count. --no-renames keeps a renamed locked file
# visible as a deletion; --diff-filter=MD allows files added since the merge
# base. Paths stay one per line in a file and are read with `read -r`, so
# spaces are safe. lock_checked stays empty when the comparison could not be made.
lock_checked=''
base=$(git -C "$root" merge-base origin/main HEAD 2>/dev/null)
base_rc=$?
if [ "$base_rc" -eq 0 ] && [ -n "$base" ]; then
	if git -C "$root" -c core.quotePath=false diff --name-only --no-renames --diff-filter=MD "$base" -- >"$out" 2>&1; then
		lock_checked=yes
		grep -E '(_acceptance_test\.go$|(^|/)testdata/acceptance/)' "$out" >"$locked"
	else
		printf 'note: acceptance-lock check skipped: git diff against the merge base failed.\n' >&2
	fi
else
	printf 'note: acceptance-lock check skipped: no merge base with origin/main.\n' >&2
fi

# A changed locked file is a failure like a failed check: same counter, same
# attempt limit, and neither the recorded-pass skip nor the check command is run.
if [ ! -s "$locked" ]; then
	record_dir=$(record_dir_path) || record_dir=''
	head_before=$(head_commit) || head_before=''

	# Recorded-pass skip. An empty key means "do not skip, do not record". An
	# acceptance lock that could not be checked means "do not skip" only.
	key_before=$(clean_key) || key_before=''
	if [ -n "$lock_checked" ] && [ -n "$key_before" ] && has_record "$head_before" "$key_before"; then
		rm -f "$count_file"
		exit 0
	fi

	if (cd "$root" && sh -c "$check_cmd") >"$out" 2>&1; then
		# This is the only place a pass is recorded: the give-up path below also
		# exits 0, but nothing passed there.
		if [ -n "$key_before" ] && key_after=$(clean_key) && [ "$key_after" = "$key_before" ]; then
			write_record "$head_before" "$key_before"
		fi
		rm -f "$count_file"
		exit 0
	fi

	# The check may have moved HEAD before it failed; doubt both commits.
	drop_record "$head_before"
	drop_record "$(head_commit)"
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
