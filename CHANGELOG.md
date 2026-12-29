# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/).

oh-my-graph is **alpha software**. The graph YAML schema, the CLI, and the
`NodeRunner` interface may change without notice before `v1.0.0`.

## [Unreleased]

Unreleased entries are not written here. Each pull request writes its entry
as its own file in [`changelog.d/`](changelog.d/), and the release PR collects
them into the version's section with `scripts/changelog-collect.sh`, so two
pull requests never edit a common file
([ADR 0042](docs/adr/0042-a-changelog-entry-is-a-file-the-pr-owns.md)). What
has landed since the last release is the list of files in that directory.

## [v0.23.0] - 2026-12-29

**A small release about trusting a check's verdict.** An `auto` plan can no
longer ship a check node whose prompt asks for PASS or FAIL while nothing
reads the reply: such a node used to exit 0 on FAIL and be recorded as a PASS,
and plan validation now refuses it and sends it back to the planner
([#470](https://github.com/jitokim/oh-my-graph/issues/470)). A planned sink
whose reply misses `result_matches` now still runs and records the run's
`--verify-cmd`, so the goal assessor can tell a broken tree from a picky check
node; the node's verdict does not change
([#468](https://github.com/jitokim/oh-my-graph/issues/468)). On Codex, the
planner now leaves tests that start a local server to `--verify-cmd`, since
the sandbox denies loopback binds
([#316](https://github.com/jitokim/oh-my-graph/issues/316)).

**Open follow-ups.**
[#365](https://github.com/jitokim/oh-my-graph/issues/365): scoping a planned
node's `Edit`/`Write` to the run's working tree; its ADR is being revised
against the measured permission-mode behaviour.
[#438](https://github.com/jitokim/oh-my-graph/issues/438) and
[#449](https://github.com/jitokim/oh-my-graph/issues/449) still await the
maintainer's decision, as in v0.22.0.
[#457](https://github.com/jitokim/oh-my-graph/issues/457) is closed: its
remaining items shipped, and making `.git` writable for Codex nodes is out of
scope, since Codex keeps it read-only on purpose.

This release's rotating meta-review took **security** as its subject.
Meta-review (security): we asked whether #468's new path, running
`--verify-cmd` for a planned sink whose reply missed `result_matches`, widens
what an LLM-planned node can make the host run or influence. We checked 12
claims: that the nodes this applies to are only engine-attached `--verify-cmd`
sinks on both the fresh and the `resume` leg, a tampered `state.json`
included; that the #363 script-digest pin is checked before the script runs
on the new path; and that the recorded output reaches the retry, feedback and
assessor prompts only through the existing nonce-fenced channels, where a
`goal_met` verdict cannot override a failed run. 11 held as stated. One holds
for safety but is less visible: on the new path a changed-script refusal is
kept only in the node's verification record, while the node's failure reason
shows the `result_matches` miss. The changed script still never runs and the
sink still fails; no test covers this case yet. #470's PASS/FAIL detector is
case-sensitive and easy for a planner to avoid, but it is a planning-quality
guard, not a security boundary: what makes a passing `auto` run mean the tree
passed is the attached `--verify-cmd`.

Release QA: PASS on bf01cb7 (f598d63 changes only CHANGELOG.md). `make
local` passed and `version` printed 0.23.0. `make smoke` (run
20261229-001212.329057814-1) and `make smoke-codex` (run
20261229-001228.225976908-1, codex-cli 0.171.0) both passed, each in its own
fresh directory, with `write` verified, `critique` exit-only and no pin
faults. The Codex line was measured on real Codex in a `workspace-write` node:
`go vet` and `go test ./internal/runstate` pass with GOCACHE inside the
workspace (run 20261229-001325.410716300-1); a test that listens on 127.0.0.1
fails with `socket: operation not permitted` (run
20261229-001345.557580213-1); the same test as an engine-run `success_check`
verify passes, verified (run 20261229-001423.918356884-1); `git commit` fails
with `.git/index.lock: Read-only file system` (run
20261229-001431.476072113-1).

### Changed

- **On Codex, the planner leaves server tests to `--verify-cmd`.** The Codex
  `workspace-write` sandbox denies every socket, loopback binds included, so a
  planned node that runs a test starting a local server (`go test
  ./internal/serve`, for one) replied FAIL on the environment while the
  run's `--verify-cmd`, run on the host, passed. Under `--runtime codex` the
  planner prompt now gains a second paragraph, right after the no-commit one,
  in every cycle, repair and continuation. With a `--verify-cmd`, server tests
  go there, since the engine runs it outside the sandbox at the sinks, and no
  node runs them or a whole suite that contains them; no node runs a
  done-list command that runs them either, the final check node included.
  Such a command is left to the verify command, the one exception to the
  done-list rule: the final check does not FAIL for it, and the engine's
  `--verify-cmd` run at the sinks is its build evidence. Without a
  `--verify-cmd`, such a done-list command makes the final check node reply
  FAIL with the `UNRUNNABLE: <command>` line, which stops the goal loop, and
  the reply tells you to re-run with `--verify-cmd`. Nothing validates this. A Claude run's planner prompt is
  unchanged, and the sandbox limitation itself is unchanged.
  (Refs [#316](https://github.com/jitokim/oh-my-graph/issues/316))

### Fixed

- **An `auto` sink that misses `result_matches` still records its
  `--verify-cmd` build result.** Before, the engine checked the cheap
  predicates first, so a planned sink whose check node replied FINDINGS never
  ran the user's build command. `state.json` then had no build evidence, and
  the goal assessor could not tell a broken tree from a picky check node. Both
  legs of an `auto` run (fresh and `resume`) now pass the sinks that got
  `--verify-cmd` into the new `schedule.Options.VerifyOnResultMismatchNodes`.
  For those nodes the command runs when the reply did not match, and its
  record lands in the node's `verification` field. The verdict does not
  change: the node still FAILs on `result_matches`, with the same retry cause,
  feedback and judgment handling. A passing build never turns it into a PASS,
  and a failing or broken one never replaces the cause. An invalid pattern, an
  `exit_zero` or a `result_min_bytes` failure still skips the verify. It is
  not engine-wide on purpose: hand-written graphs rely on `result_matches`
  gating verify, because their verify commands have side effects.
  `graphs/gated-dev.yaml`'s review verify writes the approval ref
  `refs/omg-approved/...` and must never run for a FINDINGS review,
  `graphs/self-dev.yaml`'s `review-verdict` relies on a FINDINGS reply never
  reaching verify, and merge-shepherd's verifies act too. A `--verify-cmd` is
  the user's own build command, attached by trusted code, and has no such
  role. A `run` of a hand-written graph is unchanged.
  ([#468](https://github.com/jitokim/oh-my-graph/issues/468))
- **An `auto` plan can no longer ship a PASS/FAIL check node that nothing
  reads.** The planner could write a node whose prompt says to reply PASS or
  FAIL but whose `success_check` had no `result_matches`. When that node
  replied FAIL, it still exited 0, so the engine recorded PASS. The planner
  prompt already asked for a whole-reply pin, but no code enforced it. Plan
  validation now refuses a planned node whose prompt names both bare words
  `PASS` and `FAIL` when it declares no `result_matches` (a missing
  `success_check` counts). The refusal goes back to the planner in the existing
  single repair round, asking for `"exit_zero": true` beside the whole-reply
  pin, or a prefix verdict for a node that must keep a report. A node that
  already declares `result_matches`, a node citing a shipped reusable shape
  (every shipped one already carries its pin), and a hand-written graph under
  `run` are unchanged. A user's own fragment under `<graph dir>/fragments/`
  whose node asks for PASS/FAIL without `result_matches` is now skipped from
  the reuse catalog with reason `planner-refused field`, the same skip any
  planner-refused field already gets.
  ([#470](https://github.com/jitokim/oh-my-graph/issues/470))

## [v0.22.0] - 2026-12-18

**A small release.** A Codex `workspace-write` node can now run Go builds and
tests: before spawning it the engine points GOCACHE and GOTMPDIR at
`.oh-my-graph-go/cache` and `.oh-my-graph-go/tmp` inside the node's working
directory, which its sandbox lets it write
([#457](https://github.com/jitokim/oh-my-graph/issues/457), cache half).
`merge-shepherd` no longer depends on CodeRabbit: the graph merges a PR's head
when a PR comment carries a `Reviewed-by:` approval line naming that head SHA,
every check-rollup entry other than CodeRabbit's is green and no reviewer
other than `coderabbitai` holds an open request for changes. GitHub branch
protection can still require an approving review; then `merge` answers
`WITHHELD` rather than use `--admin`. `merge` resolves only CodeRabbit's
review threads, and holds on anyone else's open conversation instead of
resolving it ([#463](https://github.com/jitokim/oh-my-graph/issues/463)).

**Open follow-ups.**
[#457](https://github.com/jitokim/oh-my-graph/issues/457): whether Codex nodes
may write `.git`, or the engine commits their work, still awaits the
maintainer's decision.
[#438](https://github.com/jitokim/oh-my-graph/issues/438): making a planned
node's own push attributable in `auto`, and failing closed when attribution is
unavailable, awaits the same decision.
[#449](https://github.com/jitokim/oh-my-graph/issues/449): a concurrent commit
in hq was attributed to a run; it awaits the same decision.

This release's rotating meta-review took **docs** as its subject.
Meta-review (docs): we asked whether every user-facing doc claim added since
v0.21.0 matches what the shipped code and graph actually do; we checked 89
claims (33 on the Codex Go cache, 56 on `merge-shepherd`) in README.md,
README.ko.md, docs/LIMITATIONS.md, DESIGN.md, the changelog entries,
CONTRIBUTING.md, docs/EXAMPLES.md and `.coderabbit.yaml`, against
`internal/runner/codex_protocol.go` and its prepare code (the hook and
`buildCmd` in `internal/runner/cli.go`, and the `working tree:` read in
`internal/worktree/git.go`) and `graphs/merge-shepherd.yaml`. 84 matched and 5
were wrong, all in docs, and each is corrected in this release. (1) DESIGN.md
cited the Codex `--sandbox` value at `codex_protocol.go:62`; it moved to `:65`
when the Go-cache code was added. (2) DESIGN.md called `recheck` a re-wait for
the check rollup *and the approval line*; the approval line is never waited
for, and a head without one is `LATCHED` at once. (3) docs/EXAMPLES.md said a
PR merges when three things hold; there are four, the missing one being that
no reviewer other than `coderabbitai` holds an open request for changes.
(4) docs/LIMITATIONS.md said `recheck` merges; `recheck` only reads and
judges, and `merge` merges. (5) The #463 changelog entry left out the same
fourth condition as (3); the entry below states it. README.ko.md was found in
sync with README.md. Not wrong but worth knowing: `.oh-my-graph-go/` is never
removed after a run; its `.gitignore` keeps it out of git, and the #457 entry
below now says so.

Release QA: PASS on cd65658 (binary built from the PR head, oh-my-graph
0.22.0). make local passed. make smoke (claude) passed, run
20261217-174656.380988583-1: write verified, critique exit-only, own fresh
directory. make smoke-codex (codex-cli 0.171.0) passed, run
20261217-174711.531013191-1: write verified, critique exit-only, own fresh
directory. On real Codex a workspace-write node ran `go vet
./internal/runstate` on a repo clone with GOCACHE in
`.oh-my-graph-go/cache` (run 20261217-175014.781840807-1); the same graph
on 0.21.0 failed on the read-only `~/.cache/go-build` (run
20261217-175025.658433722-1). Its commit still fails on the read-only
`.git`.

### Changed

- **`merge-shepherd` merges on an approval line, green CI and resolved
  threads — CodeRabbit is advisory.** The graph now merges a PR on its current
  head SHA when a PR comment carries a `Reviewed-by:` line in which a 7-40
  character hex prefix of the head SHA is followed by one space and the word
  `approved` (`<sha> not approved` does not count), every check-rollup entry
  concluded SUCCESS, SKIPPED or NEUTRAL, with CodeRabbit's entries ignored,
  and no reviewer other than `coderabbitai` holds an open request for changes.
  These are what the graph checks. GitHub branch protection can still require
  an approving review: when `recheck` reports `mergeable: BLOCKED` with
  `review_decision: REVIEW_REQUIRED`, `merge` refuses `--admin` and answers
  `WITHHELD`. After the approval gate, `merge` resolves only the open review
  threads whose first comment's author is `coderabbitai`, names each one
  (path, url) in its report, and answers `WITHHELD` without merging if
  listing or resolving fails. The engine never resolves a human's
  conversation: an unresolved thread anyone else started makes `recheck`
  answer `UNSETTLED` and `merge` answer `WITHHELD` without resolving
  anything, each listing it (author, url). A latch comes first, though: if
  one applies, for example no approval line names the head, `recheck`
  answers `LATCHED` instead. A line naming an older SHA does not count. The
  comment's author is not checked, because every agent posts through one
  GitHub account. The `triage` node is gone and no node pushes a commit: the
  chain is now `verify` → `ready-and-wait` → `recheck` → `approve-merge` →
  `merge`. CodeRabbit never decides the verdict, the graph never waits on it
  alone or posts `@coderabbitai review`, and a CodeRabbit `CHANGES_REQUESTED`
  no longer latches the run. A CI watch is issued only while another `checks`
  entry is unfinished, but `gh pr checks --watch` blocks until every rollup
  entry has finished, CodeRabbit's included. So a watch can run on until
  CodeRabbit's entry finishes, capped by the 5-minute timeout per watch. A
  head with no approval line answers `LATCHED`, naming the reviewer's
  approval line as the act that unblocks it. `recheck` and `merge` gain
  `Bash(gh api graphql *)`.
  ([#463](https://github.com/jitokim/oh-my-graph/issues/463))

### Fixed

- **A Codex `workspace-write` node can run Go builds and tests.** Its sandbox
  makes everything outside the workspace read-only, so Go's default build cache
  (`~/.cache/go-build`) and temp dir left `go build` and `go test` failing.
  Before spawning such a node the engine now creates `.oh-my-graph-go/cache`
  and `.oh-my-graph-go/tmp` in its working directory, sets GOCACHE and
  GOTMPDIR there over the operator's own values, and writes a `*` .gitignore
  so git ignores the directory. The directory is not removed after the run.
  The cache starts empty in each working
  directory, so the first build is slower. A node whose directories cannot be
  created fails naming the path. If any of these paths is a symlink the engine
  refuses it and fails the node, so a node cannot redirect the engine's writes
  outside the workspace. Two nodes may prepare the same directory at once.
  `read-only` and `danger-full-access` Codex
  nodes and every Claude node are unchanged. A `workspace-write` or `read-only`
  Codex node still cannot commit; that half of #457 stays open.
  ([#457](https://github.com/jitokim/oh-my-graph/issues/457))

## [v0.21.0] - 2026-11-26

**A small release.** A run that leaves its work uncommitted now says so at the
end, and records it in the run's `state.json`
([#455](https://github.com/jitokim/oh-my-graph/issues/455)). On Codex, the
planner is now told that no node can commit, and docs/LIMITATIONS.md documents
the commit and Go-cache limits
([#457](https://github.com/jitokim/oh-my-graph/issues/457)).

Open follow-ups.
[#438](https://github.com/jitokim/oh-my-graph/issues/438): making a planned
node's own push attributable in `auto`, and failing closed when attribution is
unavailable, still await the captain's decision.
[#449](https://github.com/jitokim/oh-my-graph/issues/449): a concurrent commit
in hq was attributed to a run; it awaits the same decision.
[#457](https://github.com/jitokim/oh-my-graph/issues/457): whether Codex nodes
may write `.git`, or the engine commits their work, still awaits the captain's
decision.
[#459](https://github.com/jitokim/oh-my-graph/issues/459) is open:
merge-shepherd's ready-and-wait can never pass on Dependabot PRs, because
CodeRabbit skips bot authors.

This release's rotating meta-review took **tests** as its subject.
Meta-review (tests): we asked whether the tests would catch it if either fix
in this release were undone. We undid each fix in seven separate ways, one at
a time, on a tree whose tests passed, and checked that each mutation still
built. (1) In `cmd/oh-my-graph/remotechanges.go`, `(*remoteLeg).print`, we
removed the `printWorkingTree` call, so no `working tree:` line printed:
`TestResume_ReadsTheWorkingTreeAtItsOwnEnd`,
`TestRunAuto_ADirtyWorkingTreeIsPrintedAndRecorded`,
`TestRunGraph_ADirtyWorkingTreeIsPrintedAndRecorded`,
`TestRunGraph_ADirtyWorkingTreeNeverChangesAFailure` and
`TestShow_PrintsTheRecordedWorkingTreeLine` failed. (2) In the same file,
`(*remoteLeg).end`, we removed the `recordWorkingTree` call, so the line still
printed but `working_tree` was never written to `state.json`:
`TestResume_ReadsTheWorkingTreeAtItsOwnEnd`, both
`…ADirtyWorkingTreeIsPrintedAndRecorded` tests and
`TestShow_PrintsTheRecordedWorkingTreeLine` failed. (3) In
`internal/runstate/recorder.go`, `(*SnapshotRecorder).RecordWorkingTree`, we
dropped the field from the snapshot: `TestSnapshotRecorder_RecordWorkingTree`
failed, plus the same four tests as (2). (4) In `cmd/oh-my-graph/main.go`,
`runAutoWithRuntime`, we removed the `WithCodexRuntime()` option on the Codex
branch: `TestRunAutoWithRuntime_OnlyCodexTellsThePlannerNotToCommit` failed.
(5) In `cmd/oh-my-graph/chat.go`, `runChatWith`, the same removal failed
`TestRunChatWith_OnlyCodexTellsThePlannerNotToCommit`. (6) In
`cmd/oh-my-graph/design.go`, `runDesignWithRuntime`, it failed
`TestRunDesign_OnlyCodexTellsThePlannerNotToCommit`. (7) In
`internal/coordinator/codexruntime.go`, `codexRuntimeSuffix`, we returned `""`
instead of the no-commit paragraph: `TestPlannerPromptCodexNoCommit` and
`TestPlannerPromptGoldens_CodexRuntime` failed, plus the three
`…OnlyCodexTellsThePlannerNotToCommit` tests above. Every mutation turned at
least one test red, and printing and recording the working tree are checked
separately. We found no untested behaviour; no test was added or changed.

Release QA: PASS on a7c02fe (binary built from the PR head, oh-my-graph
0.21.0). make local passed. make smoke (claude) passed, run
20261126-124208.055213197-1: write verified, critique exit-only, own fresh
directory. make smoke-codex (codex-cli 0.171.0) passed, run
20261126-124234.617701492-1: write verified, critique exit-only, own fresh
directory. Four of the seven meta-review mutations (1, 2, 4, 7) were re-run
independently; each built and turned the same tests red. A Codex
`auto --plan-only` on a goal that asks for a commit planned no commit step.

### Added

- **A run that leaves its work uncommitted now says so.** At the end of every
  `run`, `auto` cycle and `resume` leg, a dirty working tree in the invocation
  repository prints one line after the ledger, `working tree: 3 files changed,
  uncommitted (a.go, b.go, c.go)` (the first five paths, then `, …`), and is
  recorded as `working_tree` (`changed`, `paths`) in `state.json`, which `show
  <run-id>` prints from. A clean tree prints nothing. A leg that was interrupted,
  and a leg whose working tree could not be read, prints no line and records no
  `working_tree`. No verdict, node status or exit code changes.
  ([#455](https://github.com/jitokim/oh-my-graph/issues/455))

### Changed

- **Under `--runtime codex`, the planner is told not to plan commits.** Codex's
  `workspace-write` sandbox keeps `.git` read-only, so a node told to commit
  could not. `auto`, `chat` and `design` on Codex now tell the planner that no
  node can commit, stage or amend; the work stays in the working tree and the
  end-of-run `working tree:` line reports it. The Claude planner prompt is unchanged.
  docs/LIMITATIONS.md records this and the Go-cache limit with their measured
  workarounds. ([#457](https://github.com/jitokim/oh-my-graph/issues/457))

## [v0.20.0] - 2026-11-12

**A small reliability release.** Ctrl-C is handled more carefully: after an
interrupt the scheduler no longer starts a node on the cancelled run
([#432](https://github.com/jitokim/oh-my-graph/issues/432)), `runs list`,
`show` and `resume` say how to continue a run interrupted after or before a
gate approval was saved
([#433](https://github.com/jitokim/oh-my-graph/issues/433)), and a run
interrupted during its end-of-leg remote snapshot reads `FAIL`, matching its
exit 1 ([#434](https://github.com/jitokim/oh-my-graph/issues/434)). A new
`success_check.result_min_bytes` fails a node whose final reply is too short
to be its artifact ([#446](https://github.com/jitokim/oh-my-graph/issues/446)).
And release binaries' build info is accurate again, with no more `+dirty`
([#450](https://github.com/jitokim/oh-my-graph/issues/450)).

Open follow-ups.
[#438](https://github.com/jitokim/oh-my-graph/issues/438): making a planned
node's own push attributable in `auto`, and failing closed when attribution is
unavailable, still await the captain's decision.
[#449](https://github.com/jitokim/oh-my-graph/issues/449): a concurrent commit
in hq was attributed to a run; it awaits the same decision.

This release's rotating meta-review took **security** as its subject.
Meta-review (security): we asked whether any change since v0.19.0 can put a
secret (a password in a remote URL, a token or an API key) into a log line, a
run record (`state.json`, `events.jsonl`, a node's `*.out`), the plan screen or
these release notes. We read every code change in the release: the new
`result_min_bytes` check and its messages, the new resume and `runs list`
hints after an approved gate, the cancelled-context checks in the scheduler,
the move of the guard rule into `runstate`, and the `.gitignore` change for
release builds. We also confirmed that `scripts/release-notes.sh`,
`.goreleaser.yaml` and the child-environment scrub list are unchanged since
v0.19.0. The new messages carry only run IDs, node and gate IDs, gate
descriptions, byte counts and fixed wording, and no change adds a field to the
run record or formats a remote URL, an environment value or a child's stderr
anywhere new. We found no leak path.

Release QA: `make local` and `make smoke` (claude) passed (run
`20261112-002222.565877191-1`: `write` verified, `critique` exit-only, in its
own fresh directory). Codex smoke skipped: codex not installed. On a build of
this branch, a Ctrl-C during a resumed leg's remote snapshot exited 2 and left
the run paused when it landed before the approval was saved, and when it landed
after, the run read FAIL and `runs list`, `show` and `resume --approve` all
pointed to `--retry-failed`, which then passed. A `result_min_bytes: 50` node
whose reply was 4 bytes failed with "result is 4 bytes, below the minimum of
50", and a negative value was refused by `lint`. A build with an untracked
`dist/` present reported `vcs.modified=false`.

### Added

- **`success_check.result_min_bytes` fails a node whose final reply is too
  short.** A node's artifact is only its final assistant message, so a node
  that closes with "the report is above" hands its dependents one sentence,
  and a `result_matches` can still pass on it. `result_min_bytes: N` fails the
  node when that reply, the same string `result_matches` reads, is under `N`
  bytes. It runs after `exit_zero` and before `result_matches`, `0` or unset
  means no minimum, and a negative value is refused at load. A miss carries
  the `result_mismatch` retry cause, so `retry.on`, the retry's quote of the
  previous reply and `feedback:` loops treat it like a `result_matches` miss.
  ([#446](https://github.com/jitokim/oh-my-graph/issues/446))

### Changed

- **The plan screen's `exit_zero` note names `result_min_bytes` too.** Trusted
  code also adds `exit_zero: true` beside a planned `result_min_bytes`, so the
  note now reads `exit_zero: true added beside its result_matches or
  result_min_bytes (a planned check is never weaker than the exit code)`.
  ([#446](https://github.com/jitokim/oh-my-graph/issues/446))

### Fixed

- **After Ctrl-C the scheduler no longer admits a node on the
  already-cancelled run.** A ready node waiting for a concurrency slot raced
  the slot against the run's cancellation, and when both were ready Go picked
  one at random, so a node could still start, and spawn a model process,
  after the interrupt. The launch now checks the run's context before and
  after taking the slot, and gives the slot back without starting the node
  when the run is already cancelled at that check.
  ([#432](https://github.com/jitokim/oh-my-graph/issues/432))
- **`runs list`, `show` and `resume --approve` point to `--retry-failed` after
  an interrupt that came after the approval was saved.** A Ctrl-C landing once
  `resume --approve <gate>` had saved the approval left a run that reads
  `FAIL` and is no longer paused, yet nothing said how to continue it, and
  `--approve` again only answered that the run is not paused. `runs list` and
  `show` now say the gate was already approved and to continue the run with
  `oh-my-graph resume <id> --retry-failed`, and `resume --approve` on such a
  run says the same (still exit 1), or `(nothing to resume)` when a retry
  would run nothing.
  ([#433](https://github.com/jitokim/oh-my-graph/issues/433))
- **Ctrl-C during a resumed leg's start remote snapshot no longer exits 1
  while the run is still paused.** An interrupt that lands before `resume
  --approve`, `--reject` or `--retry-failed` has saved its decision leaves the
  run paused at its gate, yet the command exited 1. It now exits 2, says the
  run is still paused at its gate, and prints the gate's own hint, so the
  same `resume` can be run again. A resumed run not paused at a gate, and a
  fresh `run` or `auto`, still exit 1.
  ([#433](https://github.com/jitokim/oh-my-graph/issues/433))
- **An unguarded run interrupted during its end-of-leg remote snapshot now
  reads `FAIL`, matching its exit 1.** When a Ctrl-C landed while the leg's
  after remote snapshot ran and every node had already passed, the command
  exited 1 and the leg closed `"failed"`, but `runs list`, `show` and the
  dashboard read `PASS`, because a run without `--forbid-remote-changes`
  counted its passed nodes before its closing outcome. A closed leg whose
  outcome is `"failed"` now reads `FAIL` whatever its node count, guarded or
  not, so exit 1 ↔ `FAIL` holds for every single-run invocation (ADR 0023
  §2.6). `resume --retry-failed` on such a run is accepted: it launches no
  node, the leg closes `"passed"`, and the run reads `PASS`.
  ([#434](https://github.com/jitokim/oh-my-graph/issues/434))
- **Release binaries' build info is now accurate: no more `+dirty` or
  `vcs.modified=true`.** goreleaser writes into an untracked `dist/` before it
  builds, and Go counts untracked files as a modified tree, so every release
  binary was marked modified even though its contents always matched the tag.
  ([#450](https://github.com/jitokim/oh-my-graph/issues/450))

## [v0.19.0] - 2026-10-29

**If you built oh-my-graph from `main` between 2026-10-25 20:24 and 23:24 UTC
(2026-10-26 KST), read this first.**
Released versions, v0.18.0 and earlier, are not affected. Affected are only
binaries built from `main` from 1b94972
([#431](https://github.com/jitokim/oh-my-graph/pull/431)) up to but not
including 972d236 ([#435](https://github.com/jitokim/oh-my-graph/pull/435),
which has the fix), that is between 2026-10-25 20:24 and 23:24 UTC, and only
runs whose remote URL carried a password containing `@`: those builds masked
the password in a remote URL only up to its first `@`, so the rest of it could
be written to the run's record and printed. If you ran such a build, delete
those runs' folders, `~/.oh-my-graph/runs/<run-id>/` (or
`$OMG_HOME/runs/<run-id>/`). If you saved that run's terminal output to a file,
delete or check that file too. If you shared or uploaded that `state.json`,
change that password.

**Minor, and the through-line is that a run now says what it changed on the
remote, and fails for it only when you ask**
([ADR 0046](docs/adr/0046-the-engine-records-remote-changes-and-fails-only-when-the-operator-forbids-them.md),
[#410](https://github.com/jitokim/oh-my-graph/issues/410)). `run`, `auto` and
`resume` snapshot the invocation repository's remotes, remote branch heads and
open pull requests before and after each leg, store the difference as
`remote_changes` in `state.json` and print it after the ledger table
([#431](https://github.com/jitokim/oh-my-graph/pull/431),
[#435](https://github.com/jitokim/oh-my-graph/pull/435)). The pull request part
reads `gh pr list` through a fifth exec seam, and a part that cannot be read is
recorded `unavailable` and printed as `not compared`, never as an empty list.
On its own the record changes no verdict and no exit code. With
`--forbid-remote-changes` (on `run` or `auto`, and carried by `resume`), a leg
that leaves a new branch or pull request at a commit this run made, or a new
remote, fails with exit 6, even when every node passed or the leg paused at a
gate, and the run reads `FAIL` in `runs list` and `show`
([#436](https://github.com/jitokim/oh-my-graph/pull/436)). A push onto a branch
that already existed, `main` included, is recorded and never fails the run. A
guarded `auto` tells its planner that remote changes are forbidden, shows the
record to the goal assessor, and exits 6 only when its final cycle's run made a
forbidden change ([#437](https://github.com/jitokim/oh-my-graph/pull/437)).

What the flag does not guard, as docs/LIMITATIONS.md words it. In `auto`, only
a new remote can fail a guarded run: a planned node runs without an engine
worktree, so its own push is never attributable, and the guard lines name
branches and pull requests not guarded, with the reason `auto: no run
branches`. In a guarded `run` leg, a repository config that cannot be read, an
attribution check whose own git read fails, or a `.git/shallow` written during
the leg leaves the node's own push `not_attributable`, and the run is not
failed for it; the end line names the branches and pull requests not guarded,
`attribution unavailable: repository config unreadable`, `attribution
unavailable: attribution check read failed` or `attribution unavailable:
shallow boundary changed`. And a credential in a remote URL can still show on
git's own helper's argv: the engine keeps the URL off the argv of the git
process it starts, but git starts `git-remote-https` with the URL on that
helper's argv, where other users on the same machine can read it; use a
credential helper or SSH instead. The record, and so the flag, also misses
other repositories, a change reverted before the leg ends, and anything beyond
remotes, branch heads and open pull requests' head shas; docs/LIMITATIONS.md
lists the rest.

The planner and the goal assessor got their own run of fixes. With
`--verify-cmd`, the planner ends the graph in one sink, so the verify command,
which runs at every sink, runs once per cycle instead of twice
([#396](https://github.com/jitokim/oh-my-graph/issues/396),
[#424](https://github.com/jitokim/oh-my-graph/pull/424)). Every done-list
command other than the verify command now reaches the final check node, and a
different command that checks the same thing never stands in for it
([#333](https://github.com/jitokim/oh-my-graph/issues/333),
[#426](https://github.com/jitokim/oh-my-graph/pull/426)). A planned review loop
answers `CLEAN`, `MINOR:` or `FINDINGS:` and fails a round only on `FINDINGS:`,
so a cosmetic finding no longer fires the repair arc
([#288](https://github.com/jitokim/oh-my-graph/issues/288),
[#428](https://github.com/jitokim/oh-my-graph/pull/428)). `auto` stops with
`unrunnable_done_item` when the final check names, on an `UNRUNNABLE:` line, a
done-list command no planned node can run, instead of planning cycles that
never could ([#333](https://github.com/jitokim/oh-my-graph/issues/333),
[#429](https://github.com/jitokim/oh-my-graph/pull/429)). A planned check node
never changes repository state: it checks out, resets, stashes, commits and
branches nothing, and reads other refs with `git show` or `git diff`
([#427](https://github.com/jitokim/oh-my-graph/issues/427),
[#430](https://github.com/jitokim/oh-my-graph/pull/430)). With `--verify-cmd`,
a code-changing node runs only the tests for what it changed, since the engine
runs the suite itself ([#392](https://github.com/jitokim/oh-my-graph/issues/392),
[#394](https://github.com/jitokim/oh-my-graph/pull/394)). The planner no longer
splits a medium goal into one node per file
([#393](https://github.com/jitokim/oh-my-graph/issues/393),
[#411](https://github.com/jitokim/oh-my-graph/pull/411)). Without
`--verify-cmd`, a done-list command no allowed Bash pattern covers fails the
final check instead of passing it, and the prompt calls such a check's PASS
self-reported ([#399](https://github.com/jitokim/oh-my-graph/issues/399),
[#403](https://github.com/jitokim/oh-my-graph/pull/403),
[#407](https://github.com/jitokim/oh-my-graph/pull/407)). A check node no
longer fails a goal for state the goal forbids changing, such as a pull request
it said not to open ([#388](https://github.com/jitokim/oh-my-graph/issues/388),
[#409](https://github.com/jitokim/oh-my-graph/pull/409)). A planner reply whose
prose quotes braces before the plan is no longer refused: the plan is the one
JSON object in the reply, and two are refused as ambiguous
([#387](https://github.com/jitokim/oh-my-graph/issues/387),
[#413](https://github.com/jitokim/oh-my-graph/pull/413)). `auto`, `design` and
`chat` tell the planner the commit the run started from, so scope checks
measure `<sha>..HEAD` and leave earlier commits alone
([#414](https://github.com/jitokim/oh-my-graph/issues/414),
[#417](https://github.com/jitokim/oh-my-graph/pull/417)). The assessor renders
short artifacts whole and shares the rest of its budget among long ones
([#405](https://github.com/jitokim/oh-my-graph/issues/405),
[#406](https://github.com/jitokim/oh-my-graph/pull/406)), budgets sink
artifacts first, up to half the budget, so the final check's artifact is
prioritized; only when several long sink artifacts share that half can one be
left out
([#408](https://github.com/jitokim/oh-my-graph/issues/408),
[#418](https://github.com/jitokim/oh-my-graph/pull/418)), and caps
verification output tails at half its budget, after that sink share is
reserved ([#419](https://github.com/jitokim/oh-my-graph/issues/419),
[#421](https://github.com/jitokim/oh-my-graph/pull/421)).

Also in this release: every run records the oh-my-graph build that wrote it,
and `show` prints it on an `engine:` line
([#373](https://github.com/jitokim/oh-my-graph/issues/373),
[#384](https://github.com/jitokim/oh-my-graph/pull/384)); a shipped graph,
`graphs/drift-review.yaml`, holds a change to its design document against a
requirements file pinned by a lock
([#386](https://github.com/jitokim/oh-my-graph/issues/386),
[#389](https://github.com/jitokim/oh-my-graph/pull/389)); a graph giving one
parent two `handoff: session` children is refused at load
([#402](https://github.com/jitokim/oh-my-graph/issues/402),
[#404](https://github.com/jitokim/oh-my-graph/pull/404)); a `handoff: session`
node is no longer charged for its parent's spend
([#398](https://github.com/jitokim/oh-my-graph/issues/398),
[#401](https://github.com/jitokim/oh-my-graph/pull/401)); the verify pin reads
node's `--eval=`/`--print=` form and no longer skips a script given an inline
option after it ([#375](https://github.com/jitokim/oh-my-graph/issues/375),
[#379](https://github.com/jitokim/oh-my-graph/pull/379)); a `dontAsk` node with
only scoped Bash grants is told to run one plain command per call, so its own
compound commands are not denied
([#380](https://github.com/jitokim/oh-my-graph/issues/380),
[#381](https://github.com/jitokim/oh-my-graph/pull/381)); `merge-shepherd`'s
`recheck` waits out a CodeRabbit review `triage` already answered instead of
halting on it ([#382](https://github.com/jitokim/oh-my-graph/issues/382),
[#383](https://github.com/jitokim/oh-my-graph/pull/383)); and
`scripts/drift-baseline.sh` names a missing pinned file on macOS too
([#395](https://github.com/jitokim/oh-my-graph/issues/395),
[#400](https://github.com/jitokim/oh-my-graph/pull/400)).

Open follow-ups.
[#438](https://github.com/jitokim/oh-my-graph/issues/438): making a planned
node's own push attributable in `auto`, so `--forbid-remote-changes` can fail
it there, awaits the captain's decision. Failing closed when attribution is
unavailable, so a guarded `run` leg whose branches and pull requests read not
guarded (`attribution unavailable: …`) fails instead of passing, awaits the
captain's decision too.
[#439](https://github.com/jitokim/oh-my-graph/issues/439): moving
`GuardOfLeg` to `runstate`, and making a node-callback setup failure fail its
test at the cause.

This release's rotating meta-review took **docs** as its subject.
Meta-review (docs): we asked which user-facing doc states a guarantee about
remote changes or exit codes that the code does not keep, and compared
README.md, README.ko.md, docs/EXAMPLES.md, docs/LIMITATIONS.md,
docs/RUN-FEED.md and the ADR 0046 file in docs/adr/ against
`exitCodeForError`, `remoteEntryForbidden`, the guard summary reasons and the
`auto` goal-loop exit. We found that ADR 0046 (§5.1, §7) and the exit-6 row
of docs/EXAMPLES.md's `auto` exit table promised that `--forbid-remote-changes`
fails `auto` on a new branch or PR at a run commit, while a guarded `auto`
fails only on a new remote, and only for its final cycle; the ADR also
doesn't cover the `attribution unavailable` cases (open, above). This release
rewrote that EXAMPLES row and added dated notes to ADR 0046 §5.1 and §7; the
behaviour itself is tracked in
[#438](https://github.com/jitokim/oh-my-graph/issues/438). README.md,
README.ko.md, docs/LIMITATIONS.md and docs/RUN-FEED.md match the code.

Release QA: `make local` and `make smoke` (claude) passed (run
`20261027-155422.609296739-1`: `write` verified, `critique` exit-only, in its
own fresh directory). Codex smoke skipped: account limit until 10/31. On the
release binary, `--forbid-remote-changes` failed `run` with exit 6 on a node's
own push to a new branch and on a new remote, and failed `auto` with exit 6 on
a new remote in its final cycle; without the flag the same push was recorded
and the run exited 0. The `--verify-cmd` pin cases gave the same results as
v0.18.0.

### Added

- **Every run now records which oh-my-graph build wrote it, and `show`
  prints it.** `state.json` and each `run_started` event carry
  `engine_version`, plus `engine_commit` (the full VCS revision, absent
  when the build has none) and `engine_modified` (only `true`, only for a
  dirty tree with a commit). The commit is the build info's `vcs.revision`,
  or, only when there is none, the link-time `-X main.Commit` (dirty when
  `-X main.Modified` is `"true"`); a stale `-X` never overrides a real
  revision. `make build` now stamps both from git, so builds in a linked git
  worktree, where Go embeds no VCS info, still record their commit, and the
  build still succeeds with both empty when git is unavailable. Release
  builds via goreleaser carry VCS info and are unchanged. Every leg stamps
  the binary running it, so `state.json` names the last writer and each
  leg's own build stays on its `run_started`. `show` prints an `engine:`
  line under the run header, adds a `distinct engines, in first-seen leg
  order:` list when legs were run by different builds, prints
  `engine: oh-my-graph <version> (commit unknown)` for a version stamped
  without a commit, and prints `engine: version not recorded` for an older
  run instead of guessing. The
  fields are optional and absent on older runs, which still load, show and
  resume; the schema stays 3.
  ([#373](https://github.com/jitokim/oh-my-graph/issues/373))
- **A shipped graph holds a change to its design document: `graphs/drift-review.yaml`, built from two new fragments, `drift-check` and `drift-nego`, and a new script, `scripts/drift-baseline.sh`.** The change is judged against a requirements file: one requirement per line, exactly five fields `ID | measure | source | check | text`, with `#` comments and blank lines ignored, and `measure` either `invariant` or `llm`. No field may hold `|`, so an entry with any other count is refused as `<ID> has N fields, want 5 ('|' is not allowed inside a check; put a pipeline in a script file)`. An empty source or check, an unknown measure or a duplicate ID is an error. `drift-check` is two nodes and runs invariants first. `baseline` runs no model: the engine runs the bound `baseline` command (the shipped script, `scripts/drift-baseline.sh <design> <requirements-file> <lock-file> [head]`, checks that `head` is the checked-out commit, then the lock, then the format, then every `invariant` entry's shell check; the graph appends `head` to the bound command) as the node's `verify:`, so a failure stops the run before any model judges drift. Then `check`, read-only under `plan`, diffs `base..head` against the design, judges only the `llm` entries, and answers `NO_DRIFT`, or `DRIFT:` with a JSON list naming, for each gap, the requirement it violates (`unlisted` when none does) and the commit behind it. It never sees the authors' reasons, so it cannot explain the drift away. The lock pins the design and the requirements file by sha256, must have an entry for both (`LOCK <file> not pinned` otherwise), and is owned by a person: the script only verifies it with `sha256sum -c` and never writes it, and the owner creates or updates it with `sha256sum <design> <requirements-file> > <lock-file>`. `drift-nego` is three nodes. `interview` speaks for each commit's author, `rule` gives every item fix-code, amend-design or accept-deviation and holds no write tool, and `fix` applies the fix-code items only, commits them with the oh-my-graph trailer, and is gated on an engine-run `verify:` of the baseline command and then the `verify` command, so a `fix` that edits the design, the requirements or the lock stops the run. Each node is a fresh session handing on an artifact, so a run costs about five sessions and two baseline runs. An `AMEND_DESIGN:` ruling fails `rule`'s check and halts the run before `fix`, because a gate cannot be conditional today. `check` and `interview` retry once on a result mismatch, since a misplaced token is a formatting slip, and `rule` never does, because its `AMEND_DESIGN:` failure is the stop for a human. The `nego` nodes still run after a `NO_DRIFT` check and answer at once. `head` is a required input (pass `HEAD`), and so are the new `requirements` and `baseline`. The interview is a fresh session reading the author's commits; resuming the author's own session is still open. ([#386](https://github.com/jitokim/oh-my-graph/issues/386))
- **The goal assessor sees the run's remote changes.** In `auto`, the
  assessment prompt gains an `ENGINE-OBSERVED remote changes` block right
  after the run outcome, with or without `--forbid-remote-changes`, built
  from the run's remote change record: the entry counts and which parts were
  compared (and, on a guarded run, guarded) are the engine's own lines; every
  entry, with its leg and its label ("observed during the run; points at a
  commit this run made" or "observed, not attributable"), and every
  not-compared reason sits inside a nonce fence, each line cut to 300 bytes,
  at most 20 entries and 10 not-compared items with the rest counted. A part
  not compared, or a run with no record, reads as unknown, never as "no
  changes". The printed summary and the block share one wording (ADR 0046),
  and the block names its guarded and not-guarded parts with the end line's
  own rule and reasons: a guarded `auto` run reads `guarded: remotes`, with
  branches and pull requests not guarded (`auto: no run branches`).
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))
- **`auto --forbid-remote-changes` tells the planner.** Every planner prompt
  (first, repair and later cycles) gains one sentence: the operator forbade
  remote changes and the engine observes the remote itself, so no planned
  node pushes, adds a remote, or opens or edits a pull request. Without the
  flag the planner prompt is byte-identical. A guarded `auto` now exits 6,
  its last line naming the change, when its final cycle's run made a
  forbidden one, and its guard lines list branches and pull requests under
  not guarded (`auto: no run branches`), since a planned node's own push is
  never attributable.
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))
- **A guarded leg still compares branches when its end snapshot cannot list
  the remotes.** A node that pushed and then broke `git remote -v` (a
  corrupted `.git/config`) used to leave the branches part not compared and
  its push unseen; a `--forbid-remote-changes` leg now reads each remote it
  had at the start through that start's fetch URL, so the push is recorded,
  while the remotes part stays not compared. Once the repository's own
  config changed or cannot be read, those reads run from an empty directory
  outside the repository, so an `insteadOf` or a broken `.git/config` cannot
  redirect them. The commit check is not moved outside: it still reads that
  config. One that changed but still reads, such as an `insteadOf`, leaves
  the node's own push `run_commit`, and the run exits 6; one that cannot be
  read leaves the push `not_attributable`, the run is not failed for it, and
  the end line lists the branches and pull requests under not guarded,
  `attribution unavailable: repository config unreadable` (only when the
  config could not be read); a check whose own git read fails with the
  config still readable gives `attribution unavailable: attribution check
  read failed`, and a `.git/shallow` written during the leg gives
  `attribution unavailable: shallow boundary changed`. Unguarded runs
  are unchanged. If the leg's start could
  not list the remotes, the branches part is still not compared, as ADR 0046
  already lists.
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))
- **`run` and `auto` take `--forbid-remote-changes`, which fails a run that
  leaves new state on the remote (exit 6).** With the flag, a leg whose own
  remote change record holds a `branch_created` or `pr_opened` labelled
  `run_commit` (a new branch or PR at a commit this run made), or a
  `remote_added`, ends with `new remote state observed during the run, and
  --forbid-remote-changes was set: …` on stderr and exit 6, whatever its nodes
  did: a node failure is reported with it, and `--continue-on-fail` cannot
  prune it. Nothing else fails it: `branch_moved` and `pr_updated` (a push
  onto an existing branch, `main` included) whatever their label,
  `remote_removed`, `remote_url_changed`, `branch_deleted`,
  `pr_no_longer_open` and every between-legs entry are reported only, as
  without the flag (ADR 0046). A leg that paused at a gate or on the session
  limit while holding a forbidden entry fails too: the pause is withdrawn, no
  pause hint is printed, and it continues with `resume --retry-failed`. Such
  a run reads `FAIL` in `runs list`, `show` and the live views even with every
  node `PASS`, because on a guarded run a closed leg whose outcome is
  `"failed"` reads `FAIL` before its node count. ADR 0023 §2.6's agreement is
  now exit 1 or 6 ↔ `FAIL`. Unguarded statuses are unchanged: a Ctrl-C during
  a passed leg's end remote snapshot still reads `PASS` while it exits 1. The flag is recorded as
  `forbid_remote_changes` and `resume` guards every later leg from it; a
  guarded `state.json` is stamped schema 5 (with or without conventions), so
  an older binary refuses to resume it rather than drop the guard, while an
  unguarded one stays 3 (4 with conventions). A guarded leg that cannot read a
  part of the remote still starts: it names the part at launch and again
  after the change record (`--forbid-remote-changes: not guarded …`, plus
  `PR part not guarded: <reason>` for the PR part) and judges only the parts
  it compared; the end line names every part, and every remote's branches,
  it did not compare. A guarded leg reads its end snapshot through the fetch
  URL each remote had at the leg's start (kept in memory only; `state.json`
  keeps the redacted URL; the URL reaches git through `GIT_CONFIG_*` env,
  never on the argv of the git process the engine starts, which needs git
  2.31 or later, else the branches read as not guarded), so removing or
  re-pointing a remote cannot hide a push; a remote added during the leg is read by name, and a start URL that
  cannot be read leaves the branches part not compared, which the end line
  says. A node that makes the repository's config unreadable can make the
  commit check fail on its own commit, and one that writes `.git/shallow`
  can hide its commit's parents from it: when a guarded `run` leg's end
  could not read the config, a check's own git read failed, or the shallow
  file changed during the leg, the push is recorded `not_attributable` and
  does not fail the run, and the end line names the branches and pull
  requests not guarded, `attribution unavailable: repository config
  unreadable` (only when the config could not be read), `attribution
  unavailable: attribution check read failed` (any other failure of the
  check's own git read, a timeout say) or `attribution unavailable: shallow
  boundary changed`, a reason the record keeps. The check ignores replace refs and grafts
  (`GIT_NO_REPLACE_OBJECTS=1`, `GIT_GRAFT_FILE=/dev/null`). In a goal loop a
  guarded failure is a failed cycle. Without the
  flag nothing else changes.
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))
- **The remote change record now covers the invocation repository's open
  pull requests.** Each snapshot, before and after every leg of `run`, `auto`
  and `resume`, also reads `gh pr list --state open --limit 1000` through a
  fifth exec seam, `remote.GHRunner` (ADR 0046), and the record gains
  `pr_opened`, `pr_updated` (the head sha moved; a comment, label or
  `updatedAt` alone is no change) and `pr_no_longer_open`. A PR opened or
  updated at a commit this run made reads "observed during the run; points at
  a commit this run made"; every other PR entry reads "observed, not
  attributable". With `gh` missing or not authenticated, a timeout (30 s),
  exactly 1000 open PRs (`truncated`), or a repo gh read that cannot be told
  or is not the one expected (`repo`, `repo_source`; a `gh repo set-default`
  naming a repo that is no remote counts, and with no GitHub remote and no
  `GH_REPO` gh is not asked), the part is recorded `unavailable` and printed
  as `not compared: pull_requests: …`, never as an empty list. Without
  `--forbid-remote-changes` it is still a report only: the pull request record
  changes no verdict or exit code, and the state and feed schemas stay 3; with
  the flag, a guarded run fails with exit 6 on a `pr_opened` at a run commit
  and stamps state schema 5, while the feed schema stays 3.
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))
- **`run`, `auto` and `resume` record what changed on the remote during each
  leg.** This is the record-only common part of ADR 0046: the
  engine snapshots the invocation repository's remotes and remote branch heads
  before and after each leg, stores the difference as `remote_changes` in
  `state.json` and prints it after the ledger table, running ssh in BatchMode
  unless you chose an ssh command, so a remote that would prompt is recorded
  `unavailable` instead. The record itself never changes a verdict or an exit
  code. Ctrl-C during either snapshot, start or end, ends the leg as
  interrupted (exit 1), never as paused at a gate; during the start snapshot
  it ends the run before any node starts, a resumed run keeping its
  `state.json` for the same `resume` (still paused at its gate after
  `--approve <gate>`, its failed records and costs intact after
  `--retry-failed`), and an interrupted run records its
  end snapshot as `unavailable` ("interrupted") and prints that record; a
  resumed leg that cannot write its gate decision after the start snapshot
  likewise ends before any node starts, its `state.json` unchanged and resumable
  by the same command.
  ([#410](https://github.com/jitokim/oh-my-graph/issues/410))

### Changed

- **A planned review loop no longer fails a round over a cosmetic finding.**
  The planner prompt now tells the node declaring a feedback arc to start its
  reply with `CLEAN`, `MINOR:` or `FINDINGS:`, graded by whether it would merge
  the item unfixed — an untrue claim or a behaviour or correctness change is
  `FINDINGS:`, never `MINOR:` — and gives it the gating `success_check` the shipped review
  fragments use: `CLEAN` and `MINOR:` pass, with minor items recorded in the
  reply, and only `FINDINGS:` fails and fires the arc. The planned final
  check keeps its whole-reply `PASS` pin.
  ([#288](https://github.com/jitokim/oh-my-graph/issues/288))
- **`auto --max-cycles` now stops when a done-list command cannot be run by
  any planned node.** The final check node names each such command on an
  `UNRUNNABLE: <command>` line of its FAIL reply. The goal loop reads that
  line from the failed check node's reply file (`failed/<node-id>.out`) —
  a reply that is never shown to the assessor or to another node. Those
  lines are copied to the front of that file, so they survive both the
  256 KiB cut when it is written and the 64 KiB cut when the goal loop
  reads it, wherever they sit in a long reply. The loop then ends
  after that cycle with the new stop reason `unrunnable_done_item` instead
  of planning cycles that could never run it. The goal summary lists the
  commands and suggests checking them with `--verify-cmd` or a
  configuration that allows them; the exit code is the usual unmet-goal 1.
  ([#333](https://github.com/jitokim/oh-my-graph/issues/333))
- **With `--verify-cmd`, code-changing nodes no longer run the whole suite.** The
  engine already runs that command once after the final node, so the
  planner prompt now says no planned node runs the verify command itself,
  even when the goal names it, and a node that changes code runs only the
  tests for what it changed (for Go, the changed packages), with the
  matching Bash pattern in its `allowed_tools`. The planner now sees the
  verify command's exact text, quoted, and when the goal's done list names
  a whole-suite command (`make local`, `make test`, `make check`,
  `go test ./...`) that the verify command does not cover, the final check
  node runs it once and its PASS requires exit 0. It runs such a command
  only when an allowed Bash pattern (named in the planner prompt) covers
  it, and otherwise replies FAIL naming the command (e.g. `npm test`)
  instead of running it. The match is by exact text: a wrapper that runs
  the suite inside it (e.g. `sh v.sh` whose
  script runs `make local`) does not match, so the suite runs twice — the
  safe direction, and deliberate. Without `--verify-cmd` the prompt is
  unchanged.
  ([#392](https://github.com/jitokim/oh-my-graph/issues/392))
- **The planner no longer splits a medium goal into one node per file.** Every
  planned node is a fresh session that re-reads the code it works on, so the
  planner prompt now makes one doing node the default for a small or medium
  goal (a few files plus their tests and docs). It splits work only where a
  part is a reviewable, committable slice on its own and the parts do not
  re-read the same code, never one node per file or per numbered change, and
  a change's tests and docs stay in the node that makes it. The advice to
  prefer more, smaller nodes now applies only to substantial implementation
  (several packages or several independent features). Prompt text only; the
  validator and schema are unchanged.
  ([#393](https://github.com/jitokim/oh-my-graph/issues/393))
- **With `--verify-cmd`, the planner is told to end the graph in a single
  sink.** The engine runs the verify command at every sink node, so a plan
  ending in two sinks ran the whole suite twice per cycle, while the
  planner prompt claimed it ran once after the final node. The prompt now
  asks for exactly one sink, the final check node, with every other node
  its ancestor, and says the command runs at each sink node — once, after
  that final check node. How the command is attached is unchanged, and
  without `--verify-cmd` the prompt is unchanged.
  ([#396](https://github.com/jitokim/oh-my-graph/issues/396))
- **Planner prompt: without `--verify-cmd`, a check node's PASS is described
  as self-reported even when it ran a done-list command.** The final-check
  paragraph now says that such a PASS reports what the node observed, not an
  engine verdict. Follow-up to #403.
  ([#399](https://github.com/jitokim/oh-my-graph/issues/399))
- **A parent may have at most one `handoff: session` child.** A graph where one
  node has two or more `handoff: session` children is now refused at load,
  because the children would share one session: the later one inherits its
  sibling's conversation, or both write one session file. To fix it, switch
  the other children to `handoff: artifact`, or chain them so each continues
  the previous child's session. A run started before this change whose graph
  gives one parent two `handoff: session` children cannot be resumed; start a
  new run with a fixed graph instead.
  ([#402](https://github.com/jitokim/oh-my-graph/issues/402))
- **`auto`'s check nodes no longer change repository state.** A planned check
  node observes and judges: it runs no `git checkout`, `switch`, `reset`,
  `restore`, `stash`, `commit`, `merge` or `rebase`, creates or deletes no
  branch and creates no tag, so it never moves HEAD in a checkout other people
  or runs may be using. It reads another ref with `git show <ref>:<path>` or
  `git diff <a>..<b>`. A command that would need another ref checked out to
  run belongs to the node that made the work or to `--verify-cmd`; the check
  node runs its own commands, done-list ones included, in the tree as it
  finds it — after confirming, on a branch goal, that `git rev-parse HEAD`
  equals `git rev-parse <branch>`, and replying `FAIL` without checking
  anything out when it does not. Both that comparison and the done-list
  commands run in the tree that holds the work (`git -C <tree>`,
  `go -C <tree>`, `make -C <tree>`), which covers a git worktree of the same
  repository as well as another repository; a tree whose path is unknown, or
  that no planned pattern reaches, means a `FAIL` naming the node that made
  the work or `--verify-cmd`. Planner prompt only, with and without `--verify-cmd`. ([#427](https://github.com/jitokim/oh-my-graph/issues/427))

### Fixed

- **With `--verify-cmd`, every done-list command now reaches the final
  check node, not only whole-suite ones.** The planner's done-list rule
  named only whole-suite commands (`make local`, `go test ./...`), so a
  done-list script, linter or single-package test slipped past it, the
  planner wrote a stand-in check and the goal looped "not met". Any
  done-list command that is not the verify command, character for
  character, is now run once by the final check node when an allowed Bash
  pattern covers it, and is otherwise a FAIL naming it. Both planner
  prompts, with and without `--verify-cmd`, now also say a different
  command that checks the same thing never satisfies a done item: only
  the named command running counts.
  ([#333](https://github.com/jitokim/oh-my-graph/issues/333))
- **`node --eval=<code>` and `node --print=<expr>` no longer pin the file after
  them.** Node takes its long inline and runner options (`--eval`, `--print`,
  `--test`) in the `--opt=value` form too, but the verify pin matched only the
  bare form, so it pinned the test file that followed as the executed script
  and a goal that edited it got a false "verify script changed" fault. A long
  option now counts in either form; the short `-e`/`-p`, which node does not
  take as `-e=...`, are unchanged. An inline option after the script, which
  is the script's own argument (`node v.js -e x`, `node v.js --test`,
  `sh v.sh -c x`, `bash v.sh -ec x`), no longer skips the pin either: the
  script is pinned, so an edit to it between verifications now faults.
  ([#375](https://github.com/jitokim/oh-my-graph/issues/375))
- **A `dontAsk` node granted only scoped Bash rules no longer has its own
  compound commands denied.** Under `dontAsk` a rule such as `Bash(gh *)`
  admits a command only when the whole command plainly matches it, so a
  node's `gh pr ready 379; echo "exit=$?"` was denied though it held `gh`.
  Such a node (a scoped Bash rule, and no bare `Bash` or `Bash(*)`) is now
  started with `--append-system-prompt`, telling it to run one command per
  Bash call: no `;`, `&&`, `||`, pipes, `$(...)`, backticks or redirections,
  `git -C <dir>` rather than `cd`, no `; echo $?`, and to report a denied
  command rather than work around it. A resumed invocation carries it too.
  The `-p` prompt is unchanged, and every other node's argv is byte-for-byte
  what it was. ([#380](https://github.com/jitokim/oh-my-graph/issues/380))
- **`merge-shepherd`'s `recheck` no longer halts on a CodeRabbit review that
  `triage` already answered.** When triage replied to a `CHANGES_REQUESTED`
  without pushing, the bot re-reviewed the same commit seconds later, but
  `recheck` had already answered `LATCHED` and halted the run. Triage now ends
  its report with `coderabbit-answered-through: <T>`, which is the
  `submittedAt` of the newest bot review it answered, copied from gh. If it
  answered none, it writes `none`. A bot `CHANGES_REQUESTED` on head with `at`
  ≤ `<T>` is now waited out. A newer `APPROVED` is green, a newer
  `CHANGES_REQUESTED` is `LATCHED`, and a `COMMENTED` never settles it. If
  neither arrives within the budget, the answer is `UNSETTLED`, never
  `RECHECKED`. A `<T>` that matches no real bot review counts as absent. A
  review newer than `<T>`, or one with no answered-through line, still latches
  at once. `result_matches` is unchanged.
  ([#382](https://github.com/jitokim/oh-my-graph/issues/382))
- **A planner reply whose prose quotes template braces before the plan is no
  longer refused as not-loadable YAML.** The plan object used to be cut from
  the reply's first `{` to its last `}`, so a prose line quoting a template
  placeholder such as `<<name>>` in braces before the plan pulled that prose
  into the cut. The planner, the planned-node check and the router now pick
  out the one JSON object in the reply: the one `json` fenced block that
  holds a valid object, else the one `{`…`}` span that decodes as a complete
  object, with stray braces in prose skipped. A reply that holds more than
  one JSON object, as two objects or two valid `json` fences, is refused as
  ambiguous rather than guessed at; the planner is not retried, and the
  router falls back to converse. A cut-off plan still reaches the parser and
  reports its real JSON syntax error, never a plan built from one of its
  inner nodes, and a valid object followed by a cut-off one is now refused,
  since the reply may be truncated, rather than taken as the plan. The goal
  assessor keeps the strict first-`{`-to-last-`}` cut, since its reply
  quotes untrusted artifacts by design, so a quoted JSON object in its reply
  still fails loudly instead of being taken as the verdict.
  ([#387](https://github.com/jitokim/oh-my-graph/issues/387))
- **`auto`'s check nodes no longer FAIL a goal for state it forbids changing.**
  Under a goal that says not to push, not to open or edit a pull request, or
  not to create a remote, the final check node asserted an open pull request
  and replied FAIL on work that had landed. It now asserts an open pull
  request only when the goal's own nodes push the branch and open it, and
  otherwise — including a goal that says not to push or not to open or edit
  a pull request — asserts the local branch ref. Forbidding only a new remote
  keeps the open-PR assertion for a goal whose own nodes push to an existing
  remote and open the pull request. Every planned check node asserts
  only what the run's own nodes produce or change, never the absence of
  something the goal only forbids creating (a remote that already existed is
  not a violation), and a forbidden action is the operator's next step, never
  a reason to reply FAIL. Planner prompt only, with and without
  `--verify-cmd`. ([#388](https://github.com/jitokim/oh-my-graph/issues/388))
- **`scripts/drift-baseline.sh` names a missing pinned file on macOS too.**
  It found a missing file only by GNU `sha256sum -c`'s `FAILED open or read`
  line on stdout, but macOS's `sha256sum` reports one only on stderr, so a
  deleted design or requirements file came out as `LOCK <lock> unreadable`.
  The script now checks each file the lock pins itself before the checker
  runs and prints `LOCK <file> missing` whichever `sha256sum` or `shasum` is
  installed; a changed file, a malformed lock and a passing lock read as
  before. ([#395](https://github.com/jitokim/oh-my-graph/issues/395))
- **A `handoff: session` node is no longer charged for its parent's spend.**
  claude reports a resumed session's cost as the whole session's running total,
  so a session child's row, the run and goal totals and its `budget_usd`
  verdict all counted its ancestors' spend. It is now booked at that total
  minus its session parent's, and the raw figure is kept as
  `reported_cost_usd` in `state.json` and terminal node events so the
  correction survives a `resume`. When the parent's figure is unknown, as in
  state from an older engine, the child's cost is recorded unknown with a
  note. Claude runtime only; no schema bump. Since
  [#402](https://github.com/jitokim/oh-my-graph/issues/402), a graph giving
  one node two or more sibling session children is refused at load, so
  siblings no longer over-count each other.
  ([#398](https://github.com/jitokim/oh-my-graph/issues/398))
- **Without `--verify-cmd`, a done-list command nothing can run now fails
  the final check instead of passing it.** When `auto` runs without
  `--verify-cmd`, the planner prompt now tells the final check node to reply
  FAIL, naming any command in the goal's done list (e.g. `npm test`) that no
  allowed Bash pattern covers, instead of letting the check PASS over a done
  item nothing ran. A covered command is run once, and its PASS requires
  exit 0. ([#399](https://github.com/jitokim/oh-my-graph/issues/399))
- **A long artifact beside short ones now reaches the assessor whole.** Each
  artifact used to be cut to a fixed 2000 bytes even when most of the
  12000-byte assessor budget sat unused. The budget is now split across all
  artifacts before any renders: short ones render whole, and what they leave
  is split evenly among the longer ones, never less than 2000 bytes each. The
  split does not depend on graph order, so a long artifact renders whole
  whether it comes before or after the short ones. Once the budget is spent,
  later artifacts are still omitted loudly. Verification output tails stay
  capped at 2000 bytes each.
  ([#405](https://github.com/jitokim/oh-my-graph/issues/405))
- **The final check node's artifact now reaches the assessor.** With seven or
  more large artifacts, the goal assessor's 12000-byte artifact budget ran out
  in graph order before the last node, so the final check node's artifact
  could be dropped. Every artifact's allowance is now fixed before any
  renders, the allowances never sum to more than the budget, and the split
  does not depend on graph order. Artifacts of sink nodes, which no other node
  depends on, are budgeted first: the sinks together get at most half of the
  budget, and what is left is shared across every artifact's remaining
  length, so a single large sink can no longer push the other artifacts out.
  When the budget cannot give every artifact a 2000-byte floor, non-sinks get
  it before sinks, then shorter artifacts first. Artifacts of the same kind
  and the same length are one group. A group that cannot all get the floor
  shares what is left equally, so equal artifacts get equal shares, but only
  when each share is at least 1000 bytes, half the floor; node ID then only
  hands out the few leftover bytes that do not split evenly. Below that, as
  many members as fit get the floor in node-ID order and the rest of the
  group is omitted (when not even one fits a floor, the artifacts that
  render water-fill what is left, and only what they cannot use goes to the
  first by node ID, when it is at least 1000 bytes; otherwise the first is
  omitted too), and the budget left below one floor is shared among
  the artifacts that render, so the allowances end at or near the budget. Each
  artifact left with nothing is omitted loudly with its own
  `(artifact of node <id> omitted: material cap reached)` line, where its
  artifact would have been, instead of one line for all of them. One visible
  difference: ten equal 9 KB artifacts now each get about 1200 bytes, where
  before the first six got 2000 bytes and the last four were omitted.
  ([#408](https://github.com/jitokim/oh-my-graph/issues/408))
- **`auto`, `design` and `chat` measure a planned node's scope from the commit
  the run started from.** A planned node could check "only these files" against main,
  so on a branch with earlier commits it could flag or revert files the goal
  never touched. All three commands now read the repository's HEAD once at launch
  and tell the planner that scope and changed-files checks use `<sha>..HEAD`,
  that no node reverts a file the goal did not ask it to change, and that
  files changed before that commit are left as they are. Every cycle of a goal
  uses the same commit, and so does every plan of a `chat` session.
  `auto --interview` and `design` read it before the interview starts, so a
  long interview does not move it. No planned check asserts that main has not moved since that
  commit; to show the run's work is not on main, a check asserts that
  `git merge-base --is-ancestor <a commit this run made> main` exits non-zero.
  Outside a git repository the prompt is unchanged.
  ([#414](https://github.com/jitokim/oh-my-graph/issues/414))
- **Verification output can no longer push the final check out of the
  assessor's view.** The engine's verification output tails render before
  every artifact and shared the goal assessor's 12000-byte material budget,
  so six 2500-byte tails, kept at 2000 bytes each, used up the whole budget
  and the final check node's artifact was omitted, even a four-byte `PASS`.
  The tails together now spend at most half of the budget, after the sink
  artifacts' minimum share is reserved. That share is split across the tails
  before any renders, the same order-free way as the artifacts, with failing
  checks first: which tails keep their output no longer depends on graph
  position, and a failing check's output is never dropped behind passing
  ones. A tail cut or omitted says so in its own line, while every block's
  command, status and exit-code lines still render. The artifacts split what the tails did not use exactly
  as before. ([#419](https://github.com/jitokim/oh-my-graph/issues/419))

## [v0.18.0] - 2026-10-09

**Minor, and the through-line is that the check judging the work can no
longer be rewritten by the work.** `auto --verify-cmd` now pins the script it
executes and faults if that script changes
([#363](https://github.com/jitokim/oh-my-graph/issues/363)). Once per
invocation, each command of the line (split on `&&`, `||`, `;`, `|`) pins the
one file it executes: the script handed to an interpreter, or a command
written as a path (`./check.sh`), resolved from the launch directory. Each pin
is hashed again immediately before and immediately after every engine-run
verification, and a changed, re-pointed or missing file is a verify fault
naming its path, never a PASS.
[#367](https://github.com/jitokim/oh-my-graph/issues/367) narrowed the rule to
that executed script alone, so `sh check.sh | tee log.txt` no longer faults on the log it rewrites.
That is also the limit. Nothing else is pinned: not an inline `-c` script or a
runner mode such as `python -m pytest`, not a script fed on stdin, not what a
script sources or reads, not the `Makefile` behind `make verify`, not a
program found on `PATH`, not what runs behind a wrapper given options; an edit
made and reverted while the command runs is not seen; and a line that pins
nothing gets a `verify-cmd has no pinned script` warning, not a refusal
(docs/LIMITATIONS.md). There is no re-pin: to accept a deliberate change,
start a new run.

The fixes beside it close gaps of the same kind. `make smoke` and
`make smoke-codex` each run in a fresh directory, so a smoke can no longer
pass on the `haiku.txt` an earlier smoke wrote
([#364](https://github.com/jitokim/oh-my-graph/issues/364)). A planned
`result_matches` always carries `exit_zero`, so a planned check is never
weaker than the exit code and `auto` no longer warns about a plan its own
planner wrote ([#371](https://github.com/jitokim/oh-my-graph/issues/371)). And
the Claude `auto` launch text no longer calls a declared scope enforced: it
says a call matching the node's allowed-tool rules runs, and that under the
default permission mode one outside them goes to the CLI's classifier
([#372](https://github.com/jitokim/oh-my-graph/issues/372)).

Also in this release: `graphs/gated-dev.yaml`, a shipped graph that pairs
engine evidence with a human gate before anything is pushed
([#345](https://github.com/jitokim/oh-my-graph/issues/345)); a paused gate's
description in the web live view
([#348](https://github.com/jitokim/oh-my-graph/issues/348)); `--input-file`,
which binds a graph's inputs from a YAML or JSON file
([#354](https://github.com/jitokim/oh-my-graph/issues/354)); a warning for a
bound input key the graph does not declare, which `auto` gives only for a near
miss of a name its plan uses
([#356](https://github.com/jitokim/oh-my-graph/issues/356)); a usage-limit
pause that `runs list` and `resume` now explain, with ADR 0031 accepting its
§3.5 alone ([#358](https://github.com/jitokim/oh-my-graph/issues/358)); and
`merge-shepherd` testing the PR head it names through a named ref instead of
git's shared `FETCH_HEAD`
([#360](https://github.com/jitokim/oh-my-graph/issues/360)).

This release's rotating meta-review took **tests** as its subject.
Meta-review (tests): every test added for #363/#371 goes red when its fix is
disabled (9 mutations, 0 survivors); #372's test was proven by qa on the old
head.

Release QA: `make local` and `make smoke` passed (run
`20261009-130049.486681000-1`: `write` verified, `critique` exit-only, in its
own fresh directory). Codex smoke skipped: account limit until 10/31. On the
release binary, a `--verify-cmd` script edited during a run, given by a
relative path, or reached through a re-pointed symlink failed the run, and
unedited scripts still passed verified.

### Security

- **The work under test can no longer relax `--verify-cmd` by editing the script it executes: a pinned script that changed fails the verification instead of passing it.** Once per `auto` invocation, before the starting-tree baseline, each command of the `--verify-cmd` line (split on `&&`, `||`, `;`, `|`) pins the one file it executes, resolved against the invocation directory with every symlink followed: past leading `NAME=value` words and the wrappers `env`, `exec`, `command`, `nice` and `time`, an interpreter (`sh`, `bash`, `zsh`, `dash`, `python`, `python3`, `python3.N`, `node`, `ruby`, `perl`) pins nothing when the command holds `-c` or a runner or inline mode (a shell's short-option cluster holding `c`, such as `-ec`; `node`'s `--test`, `-e`, `--eval`, `-p` or `--print`; a python's `-m` before its first file), else its first following argument that is an existing readable regular file and nothing after it; any other command word is pinned only if it is written as a path (`./check.sh`). The interpreter binary and a bare name found on `PATH` are never pinned. Each pin is the word, its absolute path, and the SHA-256 of its content. The plan screen lists every pinned path under the build-evidence block, or warns `verify-cmd has no pinned script` when there is none. Immediately before and immediately after every engine-run verification of that command (the baseline and every cycle's sinks), each pinned file is resolved and hashed again, and a changed digest, a re-pointed path, or a file gone or unreadable is a verify fault naming the file's absolute path (`... changed since launch: pinned file <path>`), never a PASS; at the baseline that is a red baseline, exit 5. A change found after the command ran, when the check before it passed, says `... changed while the command ran — is this a file the command itself writes? pinned file <path>` instead. The pins are written to `state.json` as an optional `verify_pins` array (`word`, `path`, `sha256`; absent without `--verify-cmd` or when the line executes no pinnable script, schema stays 3), and `resume` re-checks the recorded pins rather than taking new ones. There is no re-pin flag: to accept a deliberate change, start a new run. Only the executed script is pinned — not an inline `-c` script or a runner or inline mode such as `python -m pytest`, not a script fed on stdin (`sh < check.sh`), not what runs behind a wrapper given options (`nice -n 10`, `env -i`), not what a script sources, reads or writes, not the `Makefile` behind `make verify`, not the tests `go test` runs, not a path that only resolves after a `cd` inside the command — and an edit made and reverted while the command runs is not seen (docs/LIMITATIONS.md). Pinning only the executed script also fixes the earlier pin-every-named-file rule faulting every run of `sh check.sh | tee log.txt` or `pytest --junitxml log.txt` on the file the command itself rewrote ([#367](https://github.com/jitokim/oh-my-graph/issues/367)). Hand-written `run` graphs and `internal/schedule` are unchanged. ([#363](https://github.com/jitokim/oh-my-graph/issues/363))

### Fixed

- **`make smoke` and `make smoke-codex` each run in a fresh, empty directory.** Both targets used to share `SMOKE_DIR`'s default `/tmp/omg-smoke`, and the haiku-smoke `write` node's engine check is only `test -f haiku.txt`, so a later smoke could pass on the file an earlier smoke wrote: in the v0.17.0 release the codex smoke ran 30 s after the claude smoke in that same directory, and its verified PASS could not have failed. Each target now creates its own directory with `mktemp -d` inside `SMOKE_DIR`, which is now a parent, passes it as `--input dir`, and prints it so you can inspect `haiku.txt`. Nothing is deleted. The `graphs/haiku-smoke.yaml` header and CONTRIBUTING.md say the same. ([#364](https://github.com/jitokim/oh-my-graph/issues/364))
- **`auto` no longer warns about a plan its own planner wrote, and a planned `result_matches` now also checks the exit code.** The planner prompt handed out `success_check` with `result_matches` alone, and a node that declares any check loses the exit-zero default it had with none, so the plan `auto` launched left that node's exit code unchecked and the `result_matches without exit_zero` lint warned about it. The prompt now pairs every `result_matches` it describes with `"exit_zero": true`, and after validation trusted code sets `exit_zero: true` on every planned node whose `success_check` has a `result_matches` and no `exit_zero`, including an explicit `false`. It only ever adds the guard: the pattern is unchanged, and a node with no `success_check` or one already setting `exit_zero` is left alone. The plan screen prints `note: node <id>: exit_zero: true added beside its result_matches (a planned check is never weaker than the exit code)` for each node it changed, and `graph.json` and the `--plan-only` plan carry the guard. A hand-written graph run with `run` is never rewritten and still gets the warning. ([#371](https://github.com/jitokim/oh-my-graph/issues/371))
- **The Claude `auto` launch paragraph no longer calls a declared scope enforced.** It claimed that, because planned nodes run isolated, a declared scope like `Bash(git *)` holds as an enforced boundary, which has not been true since planned nodes moved to `--permission-mode auto` (ADR 0034): a call matching none of a node's allow rules is put to the CLI's own classifier, which approves or denies it, rather than being denied outright. The paragraph now says that none of your standing permission grants apply, that a call matching the node's allowed-tool rules runs, and that under the default permission mode one outside them goes to that classifier. It still says your CLAUDE.md, hooks and MCP servers are unavailable and points to SECURITY.md. The skill-activation block of the same launch screen, which restated the ceiling with the same retired scope claim, is corrected the same way: it now says that a call matching the node's allowed-tool rules runs and that one outside them goes to the CLI's classifier, and still says the ceiling is unchanged and that the only change activation makes is the `Skill` tool. `docs/EXAMPLES.md`'s copy of the launch output matches the new text, and its prose on skill activation is corrected the same way. The Codex runtime prints its own sandbox disclosure instead and is unchanged. ([#372](https://github.com/jitokim/oh-my-graph/issues/372))
- **`merge-shepherd` tests the PR head it names, and shepherds on different PRs can run in one repo.** Two runs on the same PR at once are not supported: the worktree directory is per PR, so step 0 of one run removes the other's worktree and the engine check's EXIT trap deletes the ref they share. `verify` and `triage` no longer build their throwaway worktree from git's shared `FETCH_HEAD`, which a concurrent fetch (another PR's shepherd, or the operator by hand) can repoint to another commit. Each reads the PR head SHA from `gh`, fetches it into the named, content-addressed ref `refs/omg-shepherd/pr-<N>/<sha>`, confirms the ref resolves to that SHA, and adds the worktree detached at the SHA itself, recording it in the per-worktree ref `refs/worktree/omg-shepherd-sha`. A new engine-run `success_check.verify` on each node fails unless the worktree's HEAD equals the PR's `headRefOid`, and an EXIT trap removes the worktree and deletes that run's ref whatever the check's result. `triage` now builds its worktree first, even for `TRIAGED 0`, pushes with `HEAD:refs/heads/<branch>`, and answers `BLOCKED` if GitHub's head is not its commit, so a legitimate push passes and a head someone else moved fails. `triage` also refuses to push to a fork PR (`isCrossRepository`), where `HEAD:refs/heads/<branch>` would write a same-named branch into the base repository: it cleans up and answers `BLOCKED fork PR`, which halts the run before the merge gate. The check runs only once the reply matches, so cleanup is split: on `FAIL` (verify) or `BLOCKED` (triage) the agent removes its own worktree and ref before answering, and on `PASS` or `TRIAGED` it leaves both for the engine check to compare and remove. Step 0 of the next attempt still clears any leftover. A run killed outright, or one that fetched but never built its worktree, can leave a ref behind: list them with `git for-each-ref refs/omg-shepherd` and remove one with `git update-ref -d <ref>`. ([#360](https://github.com/jitokim/oh-my-graph/issues/360))

### Added

- **A shipped graph pairs engine evidence with a human gate: `graphs/gated-dev.yaml`.** It runs one gating lane in a managed worktree: `dev` implements, `e2e` cites `e2e-verify` so the engine runs your `verify_command`, `review` cites `review-style` with the gating check (`CLEAN` or `MINOR:` passes, `FINDINGS:` fails) and one repair round back to `dev`, and then the `approve-publish` gate pauses the run before anything is pushed. The gate's description points to the review and e2e artifacts by path and to the e2e verify record in `state.json`. When review passes, its engine-run `verify` records the HEAD it judged as `refs/omg-approved/<lane branch>`. After you approve, a read-only `check-head` node's engine-run `verify` refuses to continue unless HEAD still matches that ref, and leaves the ref in place. `pr` is inline rather than citing `pr-publish`, whose `Bash(git *)` grant could commit, amend or rebase after `check-head`; it holds a push-only grant, and its engine-run `verify` passes only when the published pull request's head commit equals the ref, deleting the ref on that match. A missing ref, or a `gh` that fails, fails closed, and a `check-head` reached again by `resume --retry-failed` passes while HEAD still equals the ref. Resume with `oh-my-graph resume <run-id> --approve approve-publish`, or `--reject approve-publish` to end the run unpublished. A run whose review passed but that stops before `pr` passes (rejected at the gate, stopped at it, or a `pr` that fails its verify) leaves its ref behind; a run that stops before review passes never wrote one (`git for-each-ref refs/omg-approved`, `git update-ref -d <ref>`). It does not cite `gated-lane`, because that fragment's `pr` is internal and no gate can sit before it. ([#345](https://github.com/jitokim/oh-my-graph/issues/345))
- **The web live view shows a paused gate's description above its approve/reject buttons.** It is the line the pause printed, rendered once when the gate paused and stored in `state.json` as the optional `gate.paused_gate_description` field, written with `paused_at`, with no schema bump. `/api/graph` copies it unchanged into a new `paused_gate` object (`id`, `description`); serve renders and sanitises nothing, and the page sets it via `textContent` only. The single-run view and the dashboard's run pages both show it. A decision made from the page records that same string, byte for byte, as the decided gate's `gate_description`, and `resume` now reads the stored copy too, rendering again only for a snapshot written before this field. CLI output is unchanged, and a gate without a description renders and records exactly as before. ([#348](https://github.com/jitokim/oh-my-graph/issues/348))
- **`run` and `auto` can bind a graph's inputs from a file with `--input-file <path>`.** The file is a flat YAML or JSON map of input names to values, and each value is bound verbatim as written (`1.10` stays `1.10`, `yes` stays `yes`), as `--input name=value` would bind it. A nested value, a list, a null, a top level that is not a map, more than one YAML document and a key that appears twice in the same file (JSON included) are refused while the flags are parsed, naming the path, before any planner call, node or run directory. The flag is repeatable: a later file overrides an earlier one, and `--input` overrides every file wherever it sits on the command line. Each key set by more than one source gets one line on stderr naming the key and its sources, never the value. The merged values are checked exactly as `--input` values are and land in `state.json`'s existing inputs, with no schema change; `resume` reads them from there and never re-reads the file. ([#354](https://github.com/jitokim/oh-my-graph/issues/354))
- **`run` warns about a bound input key the graph does not declare, and `auto` about a near miss of one the plan uses.** Each key set by `--input` or `--input-file` that the graph's `inputs:` list does not name gets one warning line naming the key and its winning source (`--input`, or the file that set it last), never the value, with a `did you mean "<name>"?` tail when a declared name is a near miss (Levenshtein distance within 2 for a key of 4 or more runes, within 1 for 3 runes, never for shorter keys). On `run`, a graph with no `inputs:` declares nothing, so every bound key warns, as `lint` already reads it. It is a warning, not a refusal: the key stays bound and the exit status is unchanged. `run` prints it at load, `--dry-run` included, for every undeclared key, since the graph's author declared its inputs and a key outside them is a likely typo. `auto` prints it on the plan screen, `--plan-only` included, only for a near miss: a key within that distance of a name the planned graph declares in `inputs:` or references as `{{ inputs.<name> }}` in any interpolated field (a reuse citation's `bind:` values included), once per key across a goal loop. The planner saw every input and may simply not need one, so `auto "..." --input repo=$PWD` does not warn when the plan uses `repo` itself or no input at all, and a plan that declares and references nothing warns about no key. `state.json` and the run feed (`events.jsonl`) are unchanged. ([#356](https://github.com/jitokim/oh-my-graph/issues/356))
- **A run paused on a usage limit now says why: `runs list` and `resume --approve/--reject` name the limited nodes and the CLI's message, and the pause hint names the message.** The scheduler writes a run-level `limit_pause` record to `state.json` once, at the end of the leg that hit the limit (`node_ids`, sorted; `cause`, the first limited node's message exactly as the runtime printed it; `at`, when the pause was taken), beside the gate pause, and a resumed leg's first snapshot write clears it, as it clears `gate.paused_at`. A leg that pauses on a limit and at a gate keeps both records. `runs list` prints `paused on a usage limit at <node ids>: <cause>` under a `PAUSED` row's hint; the end-of-leg hint reads `Session limit reached (resets <time>): <cause>` when the message names a reset time, and `Session limit reached: <cause>` when it does not, with the resume command unchanged; and `resume --approve`/`--reject` on such a run refuses with `is paused on a usage limit at <node ids>: <cause>, not at a gate (resume it with --retry-failed)` instead of "is not paused". Every one of these passes the cause through `fence.SanitizeTerminalLine` and leaves it off when none was captured. The record is display only and optional (absent when a run never hit a limit, a failed write only warns): the status is still `PAUSED`, `runstatus` does not read it, `resume` re-launches the same nodes, every exit code is unchanged (`runs list --exit-in-flight` included), and the schema stays 3, since an older binary ignores the key. This is ADR 0031 §3.5 only; the `loop` supervisor (§3.1–§3.4, §3.6) is still Proposed. ([#358](https://github.com/jitokim/oh-my-graph/issues/358))

### Documented

ADR 0031 accepts its §3.5 alone: a limit pause will be recorded in `state.json` at the run level, beside the gate pause, with no new `runstatus` value and no schema bump; how often runs pause on a limit is counted from the event stream before the `loop` supervisor (§3.1–§3.4, still Proposed) is decided. ([#358](https://github.com/jitokim/oh-my-graph/issues/358))

## [v0.17.0] - 2026-10-07

**Minor, and the through-line is what the engine trusts, and what it shows
you.** `auto` can now reuse a node shape you keep in `graphs/fragments/`
([ADR 0038](docs/adr/0038-a-planned-node-cites-a-fragment-from-a-menu-it-did-not-write.md)):
the planner picks an admitted fragment from a menu trusted code built, and
trusted code resolves, pins and re-checks the file. Admission is strict on
purpose. A fragment is offered only if its open slots reach nothing but its
prompt, its tools are read-only, and it declares nothing a planner may not
write. What a planted fragment can still do is choose a read-only node's
instructions: steer its report, and read files outside the repository into it,
since the read tools are not confined to the worktree. That report reaches
later nodes as a path and the assessor inside its fence. Pre-registered
against 20 goals, the planner cited the menu in 8 of the 9 goals the fragment
fits and in none of the 9 it does not (of the two partial fits, one was not
cited and one was cited on its read-only half).

The goal assessor now judges a node's `verify` from the engine's own record
instead of the node's reply, `auto` checks `--verify-cmd` on the starting
tree before it pays for a cycle, and `merge-shepherd`'s merge node confirms
the PR is merged on GitHub at exactly the rechecked head. A human gate can
now say what approving it means, and `auto --plan-only` saves a `graph.yaml`
you edit to add one
([ADR 0039](docs/adr/0039-a-gate-is-authored-not-attached.md)). This
release's rotating meta-review took **security** as its subject and asked
which planner-, repo-, input- or model-controlled string reaches a person or a
prompt unsanitised. The prompt surfaces were clean; three terminal surfaces
were not, and they are fixed under Security below.

Release QA: `make local` and `make smoke` passed. `make smoke-codex` passed its
first node and then stopped on the Codex account's session limit, which the
engine reported and paused on as designed; its second node did not run.


### Added

- **A prompt, `cwd` or verify command can now quote its node's own timeout as
  `{{ self.timeout }}`.** It renders the bound the node is actually killed at —
  its `timeout:`, or the runner's default when it declares none — in Go
  duration form (`20m0s`, `1h30m0s`), the same on every attempt, so a fragment
  can budget against its using node's bound instead of restating a number.
  ([#292](https://github.com/jitokim/oh-my-graph/issues/292))
- **`auto --interview` asks you up to five questions about the goal before it
  plans, and gives your answers to the planner.** Off by default: without the
  flag `auto` sends the planner exactly the prompt it did before, and a script
  or an agent never waits on a keyboard. With it, stdin must be a terminal (if
  it isn't, the run is refused before any model call), and each question is
  one read-only interviewer call with no tools. Type `/skip` to skip a question
  (it still counts toward the five) or `/done` to plan with what you have
  answered. An answer over 2000 bytes is refused, never cut, and input that
  ends before any answer is refused. The answers reach the planner only, as
  fenced data under a per-call nonce. No planned node receives them, and they
  change no setting, grant or tool. The interview is asked once per goal, not
  per cycle. Its cost counts in cycle 1's planning cost, the goal's spend and
  `--max-goal-budget-usd`. Each run directory keeps the answers as
  `interview.md`, and `state.json` records their hash, the counts, why the
  interview ended and its cost, never the text. `resume` refuses a run whose
  copy is missing or altered, and asks nothing. It works with `--plan-only`,
  which keeps the answers beside the saved spec.
  ([#319](https://github.com/jitokim/oh-my-graph/issues/319))
- **`oh-my-graph design "<goal>" --out <file>` interviews you, plans once,
  writes the graph as YAML and lints it, and never runs it.** It is for when
  you would rather review the graph and launch it yourself with `run`. No node
  spawns and no run directory is created. Before anything is spent, it refuses
  an `--out` that already exists (it never overwrites a file) and
  `--conventions`, which nothing it runs could carry. A file that does not lint
  is kept, named in the error, and the command exits non-zero. It prints the
  interview's cost and the planner's separately, then the total.
  ([#319](https://github.com/jitokim/oh-my-graph/issues/319))
- `auto --no-baseline` skips the starting-tree baseline for a `--verify-cmd` that is an acceptance test of the goal, red before the change on purpose; every sink still runs the command. It requires `--verify-cmd`, and the "baseline red" message names it. ([#325](https://github.com/jitokim/oh-my-graph/issues/325))
- **`state.json` now records what a node's `success_check.verify` actually
  did, and the goal assessor reads it.** A node with a verify carries a
  `verification` record: the command as run, its exit code (absent, never
  faked, when it did not exit on its own or was killed by a signal), the
  expected exit code, its
  duration, a status (`passed`, `failed`, `timed out`, `cancelled`,
  `did not run`, `interpolation error`, `not judged`), the last 4096 bytes
  of its output and, when that cut a longer output, `output_truncated: true`.
  The schema stays at 3, and a run without a verify writes the
  same file as before. In `auto --max-cycles`, the assessor now gets an
  engine-observed block for each such node, with the command, status and exit
  code outside the fence and the output tail fenced as data. The command
  appears verbatim, quotes and backslashes included. Only a command with a
  newline or other control character is shown escaped, and it is labelled as
  escaped. When the engine kept only the tail of a longer output, the block
  says so above the fence. The assessor is told this
  observation outranks the node's own reply about the same check, so a node
  that only answered "PASS" is no longer judged on its word alone.
  ([#332](https://github.com/jitokim/oh-my-graph/issues/332))
- **`auto` and `chat` can reuse a node shape you already keep in `graphs/fragments/`, and the plan screen names every one used.** Each planning call scans `<repository root>/graphs/fragments/` once. It offers the planner, as a fenced menu of ids, only the fragments whose slots land solely in a prompt, whose tools are only `Read`, `Glob` and `Grep` (no tool that writes a file or runs a command, though the planner may write `Edit`, `Write`, `Bash(go *)` and `Bash(make *)` itself), and which declare no `permission_mode`, no field a planner may not write, no loader advisory, and no `use:` of another fragment: a fragment that cites another is not offered in this slice and is shown as skipped (`nested use`), since only the cited file's own bytes are hashed and a nested one is refused before it is read. The planner may cite an entry with `reuse:` and `bind:` and nothing else. A path, a file name, an unlisted id or an unlisted slot is refused, and `use:`/`with:` stay refused from a planner. Trusted code re-reads and re-hashes the cited file, re-admits it from those bytes, and splices it before agent mapping, the `--verify-cmd` attachment and skill activation, so `graph.json` holds the resolved graph. Every spliced node is checked against the read-only tool set again, and one declaring any `permission_mode` is refused, so a fragment forced past the menu is still refused. A file changed since the menu was shown fails the plan, naming both digests. `reuse-catalog.json` (0600) beside `graph.json` records the directory, the offered entries and each citation's source and SHA-256. The plan screen prints one line with the directory, the offered count and the skipped counts by reason, then one line per citation. On this repository, `read-and-report` is offered and six shipped fragments are skipped. The menu adds 1,686 bytes to each planner prompt here, measured in bytes, not tokens (`docs/measurements/0038-reuse-menu-prompt-size.md`). Reuse is on by default; `--no-reuse` on `auto` or `chat` turns it off, and a run then plans, records and prints exactly as before. ([#338](https://github.com/jitokim/oh-my-graph/issues/338))
- **`auto --plan-only` also saves the plan as `graph.yaml`, the file to edit and run.** It sits beside `graph.json` in `~/.oh-my-graph/plans/<id>/`, with the same content, so adding a human gate no longer means editing generated JSON. The closing note prints `oh-my-graph run <graph.yaml>` instead of a `graph.json` command, and says how to add a gate: a `type: gate` node with its `depends_on`, like `approve-merge` in `graphs/merge-shepherd.yaml`. `run` reads exactly the file it is given; running a `graph.json` whose `graph.yaml` beside it no longer matches prints a warning and still runs the JSON. ([#342](https://github.com/jitokim/oh-my-graph/issues/342))
- **A `type: gate` node can say what approving it means, and that sentence is printed wherever you decide it.** The new optional `description:` is valid on a gate only. It is refused at load on any other node, and `auto` refuses it on every planned node. It may quote `{{ artifacts.<id> }}` with no filter, which renders the artifact's file path, and `{{ inputs.<name> }}`. It may quote no `self` reference. `oh-my-graph lint` refuses the `| inline` filter, any `{{ feedback.<id> }}`, `{{ self.previous }}`, `{{ self.timeout }}` and any reference that cannot resolve, because each would put a model's reply or a non-fact where a person approves. It is interpolated when the gate pauses and printed as one line: newlines and tabs become a single space, and escape sequences, control characters, Unicode format characters (bidi controls, zero-width characters), the line and paragraph separators and invalid UTF-8 are stripped or replaced, so an `--input` value cannot repaint the prompt. It appears in parentheses after the gate id in the pause block, in `resume`'s paused, wrong-gate and `--retry-failed` messages, and as an `approved gate <id>: <description>` / `rejected gate <id>: <description>` echo before the resumed leg. The decided gate's `state.json` record keeps it, exactly as shown, as the optional `gate_description` field, with no schema bump. A gate without a description prints and records exactly as before. The web live view's approve/reject page does not show it (web view: #348); a decision made from the page still records it. `run`, `run --dry-run` and `resume` refuse a description `lint` would refuse at load, before any node runs, with `lint`'s own refusal naming the gate and the token. ([#346](https://github.com/jitokim/oh-my-graph/issues/346))

### Changed

- **`auto` now tells a planned review loop's reviewer to quote its own previous-round reply.** The planner prompt asks the reviewing node to quote `{{ self.previous }}` and check its earlier findings first, before raising new ones; this is guidance only, and a plan that leaves it out is still accepted. ([#288](https://github.com/jitokim/oh-my-graph/issues/288))
- **`e2e-verify` gives its stress run a budget instead of letting it pick
  one that outlives the node.** The fragment now states its own bound,
  `timeout: 20m` (the runner's default, so nothing is killed sooner), and its
  prompt tells the node to spend at most half of it on stress: time one
  `-count=1` repetition, derive a count that fits, and pass a `-timeout`
  between the budget and the bound, since `go test`'s own 10-minute default
  prints a FAIL that never happened. `self-dev`, `dev-review-pr` and `backlog-batch` no longer hand
  down `-count=300`, which ran a dogfood e2e node into its 20-minute timeout
  with no verdict. The prompt quotes the node's bound as `{{ self.timeout }}`,
  so a graph that overrides `timeout:` on a node using `e2e-verify` gets a
  budget sized to its own bound.
  ([#292](https://github.com/jitokim/oh-my-graph/issues/292))
- `auto --verify-cmd` now runs the command once on the starting tree before spending anything; if it already fails there, `auto` stops with a "baseline red" message quoting the tail of its output and exits 5, with no model call and no run directory. ([#315](https://github.com/jitokim/oh-my-graph/issues/315))
- An `auto --no-baseline` run now records the skipped baseline in its `state.json`, on every cycle and across `resume`, and shows it with the plan, so a finished run says the starting tree was never checked. ([#328](https://github.com/jitokim/oh-my-graph/issues/328))

### Fixed

- **`self-dev`'s review-verdict no longer passes a review that opens
  `CLEANUP` or `CLEANLY`: `CLEAN` must be the whole first word.** The
  `verify` command deleted every space before matching, so it could not see
  where the first word ended, and `grep -Eq '^(CLEAN|MINOR:)'` passed any
  review whose first word merely started with `CLEAN` — unlike the node's own
  `result_matches`, which reads `CLEAN\b`. It now drops `*` and backtick
  emphasis, folds line breaks into spaces and matches the first word whole,
  over the whole review rather than its first 256 bytes, so no cut can end a
  word early. It keeps `_`, a word character to `\b`, so `CLEAN_` is not
  `CLEAN` and underscore emphasis passes only as a pair (`_CLEAN_`,
  `__CLEAN__`):
  ``cat "$f" | tr -d '*`\r' | tr '\t\n' '  ' | LC_ALL=C grep -Eq '^ *((__CLEAN__|_CLEAN_|CLEAN)([^A-Za-z0-9_]|$)|_{0,2}MINOR_{0,2} *:)'``.
  The word class is ASCII under `LC_ALL=C`, as Go's `\b` is, so the shell's
  locale cannot judge a non-ASCII letter after `CLEAN` differently.
  If you copied the v0.16.0 command quoted under **Changed**, copy this one.
  ([#309](https://github.com/jitokim/oh-my-graph/issues/309))
- **The placeholder warnings that `lint`, `run --dry-run` and the plan screen
  print now end two of their findings with the quoting hint: the one for an
  input the graph does not declare and the one for an artifact that names a
  node the graph does not have.** A prompt that only quotes or explains
  `{{ inputs.<name> }}` or `{{ artifacts.<id> }}` is resolved like any other,
  and that is the commonest way to write either mistake, yet the warning
  reported a wiring bug and left the reader to find the cause. The runtime
  diagnostics for the same mistakes already ended with this hint (#234); these
  warnings now do too: the rule that every `{{ ... }}` in a prompt is
  resolved, and the way out (break the braces apart, or pass the text in as an
  input or artifact). Only those two warnings change. They print the same way
  from `lint`, `run --dry-run` and the `auto`/`chat` plan screen, where only
  the undeclared-input one can appear, because a plan that names a missing
  node is refused before that screen prints. Auto mode's plan refusal and
  every other warning are unchanged, and no exit code changed.
  ([#313](https://github.com/jitokim/oh-my-graph/issues/313))
- `oh-my-graph --help`, including after `--runtime codex`, now prints top-level usage and exits successfully; unknown commands still return an error. ([#314](https://github.com/jitokim/oh-my-graph/issues/314))
- **A run of `auto --interview` whose plan is refused now records the
  interview's cost in its planning cost.** Before, the run's record showed
  only the planner calls and under-reported what planning spent. As with an
  accepted plan, a goal loop counts the interview once, on cycle 1, and
  `--plan-only` still prints the interview's cost and the planner's separately.
  ([#322](https://github.com/jitokim/oh-my-graph/issues/322))
- **`merge-shepherd` no longer ends green over a merge that never happened.**
  When the permission mode denied `gh pr merge`, `merge` answered `WITHHELD`,
  its pattern accepted it, and the run exited 0 with the PR still open. The
  `merge` node now also carries a `success_check.verify` that reads
  `recheck`'s recorded verdict and the PR's live state from `gh pr view`:
  after `RECHECKED <sha>` it passes only if the PR is merged at exactly that
  40-hex SHA, and after `UNSETTLED` only if the PR is still open. A gh
  failure, unexpected output or a queued auto-merge fails. A `WITHHELD` after
  a `RECHECKED` recheck (a denied merge, a refused `--admin`) now fails the
  run; `oh-my-graph resume <run-id> --retry-failed` re-runs `merge`, and its
  step 0 makes that safe. A green run now means the PR landed at the SHA
  `recheck` judged, or was deliberately left open after an `UNSETTLED`
  recheck. ([#334](https://github.com/jitokim/oh-my-graph/issues/334))

### Security

- **A node's Detail, the goal verdict, an assessor error and the `runs list` GRAPH column can no longer repaint your terminal.** Text written by a model, a repo or a verify command reached the terminal raw on these paths, so escape sequences, C0/C1 controls, bidi controls and line/paragraph separators could move the cursor, recolour or reverse text, or print a line the engine never wrote. Each now goes through `fence.SanitizeTerminalLine`, the sanitizer a gate's description already uses, and prints as one clean line. Every Detail is cleaned inside `schedule.capDetail` before its 240-rune bound. That one call covers the end-of-run ledger table, `state.json`, `events.jsonl`, `watch` and the serve live view. The goal loop's `remaining:` and `evidence:` lines are cleaned where they are printed, and so is the final `remaining` the goal-not-met exit error quotes. So is the assessor reply an `AssessError` quotes, before its 500-byte cut, and the graph name in `runs list`, which `auto`'s planner writes. Nothing that is judged or handed to a model changes. Verification is still judged on the raw command output. The feedback/retry evidence, the assessor's fenced material, `assess.json`, `AssessError.Output` and the next cycle's planner prompt all keep the raw text. ([#349](https://github.com/jitokim/oh-my-graph/issues/349))

### Documented

ADR 0044 (Accepted) records the decision to offer an interview before planning, as an opt-in `auto --interview` and as an `oh-my-graph design` command that ends in a reviewed graph file, with `auto` unchanged when the flag is off. ([#319](https://github.com/jitokim/oh-my-graph/issues/319))
ADR 0038 (Accepted) settles how `auto` will reuse fragments: the planner cites an engine-admitted fragment from a menu by id, trusted code validates and splices it, the committed path keeps reuse on with its residual named (a planted fragment can steer a read-only node's report, which later nodes and the assessor receive only as fenced or path-handed data), menu entries are fenced and their summaries capped, and a fragment with a lint advisory is not offered. The first menu is `read-and-report`. ([#338](https://github.com/jitokim/oh-my-graph/issues/338))
ADR 0038 §9.2 now refuses a fragment with a nested `use:` in the first slice, because the nested file's bytes are not pinned, and the post-splice backstop refuses any `permission_mode`. ([#338](https://github.com/jitokim/oh-my-graph/issues/338))
ADR 0039 (Accepted) keeps its answer that `auto` does not attach a human gate to a planned graph, and picks the next step: `auto --plan-only` will also save the plan as YAML and say how to add a gate before `run`. ([#342](https://github.com/jitokim/oh-my-graph/issues/342))

## [v0.16.0] - 2026-10-03

**Minor, and the through-line is what a review's verdict is allowed to do.**
The shipped review fragments now answer `CLEAN`, `MINOR:` or `FINDINGS:`, and
a gate fails only on `FINDINGS:`, so a review that found only nits no longer
sends the work round again; the nits reach the PR body instead. `self-dev`
now acts on its reviews where it used to only quote them: a blocking finding
re-runs `dev` rather than landing in the draft PR it opens. What this release
does **not** claim is that the gated review loops now converge. Nobody has
measured whether the three-valued verdict, with v0.15.0's
`{{ self.previous }}`, gets them there, and the ledger cannot yet tell a
`MINOR:` pass from a `CLEAN` one, so
[#288](https://github.com/jitokim/oh-my-graph/issues/288) stays open for both.

Three fixes remove a way for a run to stop on something it could have got
past. A `claude` or `codex` binary missing from PATH for a moment while it
updates itself is retried for a few seconds instead of halting the run. A
`--conventions` path swapped for a FIFO after validation is refused instead of
hanging the launch. And the two shipped `dontAsk` fragments now tell their
node which commands it holds, so it uses them instead of giving up at the
first denial.

Worth knowing before you upgrade. A review gate you narrowed to `^CLEAN`, or
a copy of `self-dev`'s old `grep -q '^CLEAN'`, gets **stricter**, not looser:
widen it as the Changed entry below shows. `pr-publish`'s grant gains one
rule, `Edit(./.omg-pr-body.md)`, whose spelling follows Claude Code's
documented syntax and has not been measured here. A CLI that really is not
installed now takes about 4 seconds to be refused. And for contributors, a
changelog entry is now a file the pull request owns, in `changelog.d/`
([ADR 0042](docs/adr/0042-a-changelog-entry-is-a-file-the-pr-owns.md)); this
section is the first one collected from those files.

### Changed

- **A review that only found nits no longer fails a gate: the review
  fragments answer `CLEAN`, `MINOR:` or `FINDINGS:`, and a gate fails only
  `FINDINGS:`.** If you narrowed a review to `^CLEAN` (or copied `self-dev`'s
  `grep -q '^CLEAN'`), widen it to the gating pattern
  ``'^[*_`\s]*(MINOR[*_`\s]*:|CLEAN\b)'`` (and `grep -Eq '^(CLEAN|MINOR:)'`).
  Left as it is, it now gets **stricter**, because a borderline item can
  arrive as `MINOR:` and fire your arc. `review-style` and `review-security`
  grade each item by whether the reviewer would merge with it unfixed, and a
  re-run reviewer keeps a minor item minor unless the rework changed its code,
  so a nit cannot be promoted into another round. `gated-lane`'s `review` and
  `self-dev`'s `review-verdict` accept `MINOR:`, and both implementers now fix
  the blocking findings only; the minor items pass, stay in the review's
  `<run-id>/<node>.out`, and reach the PR body. Two other shapes need an edit:
  a node that restates the old either-verdict pattern now FAILs on `MINOR:`
  (drop the override, or add ``MINOR[*_`\s]*:``), and a downstream prompt or
  command that branches on `FINDINGS:` in a review artifact misses items that
  now arrive as `MINOR:` (mention `MINOR:` in the branch). `repair-round` and
  `adr-driven-dev` keep the two-valued grammar, which stays valid. The ledger
  does **not** tell a `MINOR:` pass from a `CLEAN` one — that half of
  proposal (b) is not delivered, so #288 stays open for it, and for measuring
  whether `{{ self.previous }}` made the gated loops converge. (ADR 0043,
  [#288](https://github.com/jitokim/oh-my-graph/issues/288))

### Fixed

- **`self-dev` no longer opens its PR over a review that found something.**
  Its two parallel reviews passed on `CLEAN` and on `FINDINGS:` alike, and
  `pr` depended on them directly, so a finding from either reviewer was
  quoted into a draft PR instead of being fixed. The reviews now fan in to a
  new `review-verdict` node. It fails on a blocking finding (it passes
  `CLEAN`, and `MINOR:` since
  [#288](https://github.com/jitokim/oh-my-graph/issues/288)), and it declares
  `feedback: { rerun: dev, max: 2 }`, so a finding re-runs
  dev → e2e → both reviews with the findings quoted in dev's prompt. Only an
  exhausted loop fails the run, and then no PR opens. When the verdict
  replies `FINDINGS:`, dev's payload is that reply, which carries the
  findings verbatim. A pass is not taken on the model's word: its `verify`
  reads both review artifacts itself, and if either did not come back
  `CLEAN` or `MINOR:` it fails the verdict and prints the head of each open review, which then
  becomes dev's payload instead. The
  reviews are inside the loop, so a re-run reviewer gets its own previous
  findings through `{{ self.previous }}`. The node has to sit at the fan-in
  because ADR 0010 refuses an arc on either review: an arc on one has a side
  exit through its sibling, and two arcs that both re-run `dev` overlap.
  Worst case is 15 runs per task, or 18 counting `e2e`'s own retry. A run
  that comes back clean first time pays for one extra node.
  `dev-review-pr` keeps the advisory review on purpose and says why in its
  header: it is the everyday template, and its ready PR puts both reviews in
  front of the human who decides the merge.
  ([#293](https://github.com/jitokim/oh-my-graph/issues/293))
- **The two shipped `dontAsk` fragments now tell their node which commands it
  holds.** Under `dontAsk` a call outside the grant is denied, not asked about.
  A node that did not know its grant gave up at the first denial instead of
  using a command it held. `repair-round`'s apply never tried `make`.
  `pr-publish`'s node found no permitted way to pass a PR body. Both prompts
  now state the grant and the exact command for the job. The apply runs
  `make` and is told to run its own evidence command (`verify_command`), so
  bind that to a `make` target. Commits use one-line `-m` flags. Every call is
  one program, `git -C`/`make -C` replaces `cd`, and a denied call is
  re-issued in a permitted form. The pr node writes the body to
  `.omg-pr-body.md` and runs
  `gh pr create --title '…' --body-file .omg-pr-body.md`. It is told never to
  commit that file. **`pr-publish`'s grant gains one rule**,
  `Edit(./.omg-pr-body.md)`, which permits writing that one path and nothing
  else. Without it no body could get through: an inline multi-line `--body`
  is denied even under a matching `gh` grant, a heredoc or `$(…)` is
  compound, and `.git/` is a file in a linked worktree. The rule's spelling
  follows Claude Code's documented syntax and has not been measured here. It
  reaches every `pr-publish` user: `self-dev`, `dev-review-pr` and
  `backlog-batch` ×2. Once the PR is open the node deletes the body file with
  `git clean -f -- .omg-pr-body.md`. If the file were left untracked,
  `git worktree remove` would refuse at run end, and every published
  `backlog-batch` lane would stay on disk as if it held uncommitted work.
  DESIGN.md records why the engine does not
  append a node's grant to its prompt generically.
  ([#294](https://github.com/jitokim/oh-my-graph/issues/294))
- **A `--conventions` path swapped for a FIFO no longer blocks the launch.**
  Each path was validated and then opened, so a path replaced by a FIFO in
  between left `auto` waiting on an open no writer would ever satisfy, before
  any node started. After that validation, the file is now opened
  non-blocking where the platform has `O_NONBLOCK`, so opening a FIFO cannot
  hang, and the opened handle is checked again: it must be a regular file and
  the same file the launch validated, or the path is refused with the reason. The limit is gone from
  docs/LIMITATIONS.md. No new process-starting code was added.
  ([#296](https://github.com/jitokim/oh-my-graph/issues/296))
- **A CLI caught mid auto-update no longer halts the run.** While `claude` or
  `codex` updates itself it can be missing from PATH for a moment, and a node
  spawned then failed with `exec: "claude": executable file not found in $PATH`,
  which halted the run. `runner.CLIRunner` now retries that one error
  (`exec.ErrNotFound` on the runtime binary) up to 5 times, 1 second apart,
  before reporting it as it did before. The preflight "command exists" check
  waits for the same window, so a run started during an update is not refused
  either. Nothing else is retried: a non-zero exit, an unparseable reply, a
  timeout, and any other start failure still fail on the first try. Cancelling
  during a wait stops the retry at once. The env scrub is unchanged and no new
  process-starting code was added. A CLI that really is not installed now takes
  about 4 seconds to be refused; docs/LIMITATIONS.md lists what the retry
  does not cover.
  ([#298](https://github.com/jitokim/oh-my-graph/issues/298))

### Repository

- **A changelog entry is now a file the pull request owns, so two open PRs no
  longer conflict on `CHANGELOG.md`.** Every PR used to append to the one
  `## [Unreleased]` section, so the second of any two PRs open at once hit a
  merge conflict that *Update branch* could not resolve, and every lane of a
  `backlog-batch` run edited the same file — breaking the graph's own rule 1,
  that lanes share no files. An entry is now `changelog.d/<issue>-<slug>.md`:
  one `### <Section>` heading from a fixed list, then the entry
  (`changelog.d/README.md` has the name and shape). The `changelog` CI job
  (`scripts/changelog-entry-check.sh`) counts a fragment the PR adds, or a
  novel line in one it edits, and refuses a misnamed or malformed file by name.
  A line under `## [Unreleased]` no longer counts, and draws a warning. A
  release PR runs the new `scripts/changelog-collect.sh vX.Y.Z`, which writes
  every fragment into the version's section, each heading once, and deletes
  them. A cut — a new version heading, not an edit to a released one — that
  still leaves a fragment in `changelog.d/` is refused with
  exit 2, which `no-changelog` cannot excuse, so a PR merged after the
  collector ran cannot ship without its entry. `scripts/release-notes.sh` is
  unchanged. Two new tests guard the convention:
  `TestUnreleasedSectionHoldsNoEntries` keeps entries out of Unreleased, and
  `TestChangelogFragmentsAreWellFormed` checks every fragment. The duplicate-heading guard now also covers the
  current release's section. `backlog-batch` rule 1 gains no exception; its
  comment now says a file every lane must edit needs a per-lane design.
  ([ADR 0042](docs/adr/0042-a-changelog-entry-is-a-file-the-pr-owns.md),
  [#304](https://github.com/jitokim/oh-my-graph/issues/304))

## [v0.15.0] - 2026-10-01

**Minor, and the through-line is a run you can leave alone for longer.** Three
things that used to need someone at the terminal no longer do. A node that runs
for half an hour now says it is still running once a minute, instead of looking
exactly like a wedged one. A gate you already know you will approve can be
approved at launch with `run --auto-approve`, and every gate you did not name
still pauses. And a Claude per-model usage limit now pauses the run for
`resume`, where it used to fail the node and cancel its in-flight siblings.

Two additions widen what an `auto` run can carry, and both are bounded on
purpose. `--conventions` hands every planned node your coding conventions as
**text**. No setting, grant, hook or MCP server comes with it, so the tool
ceiling is exactly what it was without the flag
([ADR 0041](docs/adr/0041-an-operators-conventions-reach-a-planned-node-as-text-not-as-settings.md)).
`{{ self.previous }}` lets a re-run reviewer see its own previous findings, so
the shipped review fragments now check those first instead of re-reviewing
the rework as a stranger. Whether that makes a CLEAN-gated loop converge has
not been measured yet, and #288 stays open until it is. `merge-shepherd`'s two
waits also stopped depending on a foreground `sleep`, which current Claude Code
blocks; they now wait on `gh pr checks --watch` (#295).

Two changes are worth knowing before you upgrade. A planned graph that quotes
an `{{ artifacts.<id> }}` the engine cannot resolve is now refused at plan
time, before any node spends, rather than failing at run time. And a
post-spend per-model limit, being a pause, no longer records what the node had
already spent: the ledger drops it, and the entry below says so in as many
words.

### Added

- **`auto --conventions <path>` carries your coding conventions into every
  planned node as text.** Repeatable, in order: each named file is read and
  validated at launch — before the planner call, so a refusal costs nothing —
  staged into the run directory as `conventions.md`, and prefixed to the
  prompt of every spawn that resumes no session (a cold retry of a
  `handoff: session` node included), on Claude and Codex alike. The node sees
  each file under its ordinal and basename only; the plan screen shows the
  full paths, sizes and SHA-256s. Text only: no setting, grant, hook or MCP
  server comes with it, so the tool ceiling, agent mapping and skill
  activation are unchanged and `graph.json` is byte-identical with and without
  the flag. Refused at launch: a missing, directory, blank, non-UTF-8 or
  duplicate file, a file that is only `@` imports (the message lists the
  files to pass instead — imports are never followed), and a rendered prefix
  over 96 KiB, which is never truncated (the prompt is one argv string, which
  Linux caps at 128 KiB). Like the rest of a prompt, the text is in each
  node's argv while it runs. `resume` re-uses the staged copy and
  refuses a missing or altered one naming both hashes; a snapshot carrying
  conventions is written as `schema: 4` so an older binary refuses it rather
  than resuming without them. `--plan-only` says the conventions are not in
  the saved graph. `run`, `chat` and `resume` register no such flag.
  ([ADR 0041](docs/adr/0041-an-operators-conventions-reach-a-planned-node-as-text-not-as-settings.md), #282)
- **`{{ self.previous }}` gives a feedback re-run its own previous-round
  reply, and the shipped review fragments use it.** A CLEAN-gated review loop
  did not converge: each round's reviewer was a fresh session that could not
  see its own earlier findings, so it re-reviewed the reworked diff as a
  stranger and found a new minor nit every round until `max` ran out. The new
  token resolves to the interpolating node's own reply from the round a fired
  arc just closed — empty on the first round, and on any node outside a loop,
  so a fragment can quote it with no id and no binding. The reply is inlined
  the way a retry quotes a rejected attempt: fenced by markers carrying a
  per-call nonce and cut head-and-tail at 8000 bytes, the retry quote's bound
  (now one shared constant, `fence.MaxPriorReplyInPrompt`); an empty reply
  inlines nothing. The engine archives every body node's reply when an arc
  fires (`<run-dir>/previous/<id>.out`, internal, re-seeded on a mid-loop
  resume). `review-style` and `review-security` now quote it, ahead of the
  verdict-format rule so that rule is still the last thing the reviewer reads:
  a re-run reviewer first checks which of its findings were closed and raises
  a new one only where the rework changed the code or missing it was a real
  mistake. DESIGN.md "Verdict patterns" now states that a CLEAN-only verdict
  with a fresh-session reviewer has no convergence guarantee regardless of
  `max`; a three-valued verdict (minor findings pass) is left as follow-up.
  ([#288](https://github.com/jitokim/oh-my-graph/issues/288))
- **`run --auto-approve <gate-id>` pre-registers approval for the named gates
  before the run starts.** Repeatable, one exact gate node id per use; every
  gate not named still pauses the run with exit 2, to be answered by `resume
  --approve` as before. The ids are validated against the loaded graph before
  the run directory exists or any node spends: an id that is missing or is not
  a `gate` fails the load with exit 1 and the graph's real gate ids in the
  message, on `run` and `run --dry-run` alike (a dry run prints the
  pre-approved list with its plan). The approval is recorded exactly as any
  other — `gate.decisions[id] = approve` in `state.json` plus a `gate_approved`
  event — and the snapshot's new optional `auto_approve` field states that it
  was made at launch; a resumed leg honours the same list for any named gate
  the earlier legs never reached. `auto` gets no such flag: a planned graph
  cannot contain a gate. `run`-only, `resume --approve` unchanged. (#285)
- **A planner-emitted graph now meets the lint sweeps, and is refused outright
  for an artifact reference that cannot resolve.** Until now the advisory sweeps
  ran under `lint` and `run --dry-run` only, and `auto` reaches neither: it
  plans, writes `graph.json`, prints the plan and executes it, so a defect the
  engine could name from that very spec was paid for instead. Measured over 398
  local run directories: 83 held a planner-emitted graph, 4 of those quoted an
  `{{ artifacts.<id> }}` naming an unknown node, the quoting node itself, or a
  node they did not depend on — 11 tokens in all — and every one of the 4 has a
  `node_failed` record naming one of its own tokens ("cannot resolve
  {{ artifacts.… }}: artifact not available"). Deserved 11, noise 0, $5.92 of
  measurable waste plus two nodes killed cost-unknown; `lint` printed the
  warning for all four and nobody ran `lint`
  ([#244](https://github.com/jitokim/oh-my-graph/issues/244),
  `docs/measurements/0244-auto-path-sweeps.md`). Two changes follow. That class
  is now a **plan refusal** (`coordinator.validatePlannedArtifactReferences`),
  because on `auto` there is nobody in front of the screen — it buys one
  corrected re-plan carrying the refusal's text, and if that re-plan quotes the
  token too the run stops there, before any node spends. The refusal names both
  exits, since three of the four graphs had written the token as an
  *illustration* rather than as wiring, and the engine resolves a token that is
  only being quoted just the same. Every OTHER finding is now printed on the
  **plan screen** (`printPlanForRuntime`), before any node spends, where on
  `chat` it sits immediately above the `[y/N]`. The sweeps themselves are
  unchanged, `lint` and `run --dry-run` print exactly what they printed before,
  and nothing here touches an exit code: `auto` refuses nothing that `run`
  accepts, except a graph carrying a token the engine itself would refuse to
  resolve.

- **A repeated `###` heading inside `## [Unreleased]` now fails the pull
  request that adds it.** `TestUnreleasedSectionHasNoDuplicateHeadings` refuses
  a second `### Added` (or any name already present) in the Unreleased block.
  Cutting v0.14.0 needed a dedicated graph node whose only job was to merge
  eleven subheadings back into four — `### Added` x4, `### Changed` x3,
  `### Fixed` x2, `### Documented` x2 — because each pull request appended its
  own subsection instead of joining the one already there. Cutting a release
  renames this block to `## [vX.Y.Z]`, and `scripts/release-notes.sh` extracts
  that heading's section verbatim on the tag push — so whatever the Unreleased
  block looks like at the cut IS the release body, and an unmerged one
  publishes each heading several times and cannot be un-published. The failure
  names the repeated heading and says to join the existing subsection; the fix
  is one line, in the PR rather than at the release. Released sections are out
  of scope, deliberately: the Unreleased block is the only one still
  accumulating entries, so a duplicate below it is a fact about a shipped
  release rather than a defect a contributor can act on.

- **The `file:line` addresses `docsclaims` prints in a failure are now checked
  against the tree.** When a document states an absolute this repository's code
  has already falsified, the failure hands its reader a coordinate into that
  code and invites them to retrace it instead of trusting it — and a line
  number rots on its own, silently, the moment somebody inserts a line above
  it, so the one part of the guard that asks to be trusted was the part nothing
  verified. Each claim now carries an anchor per coordinate: a line of code
  that must occur exactly once in the file the address names, on the line it
  names. `TestClaimAddressesResolve` re-resolves every coordinate against the
  tree, and when the code has moved it names the address to write instead — so
  the fix is an edit rather than an investigation, and an anchor that has grown
  ambiguous says so rather than picking a line. Nothing a user runs changes:
  this is the guard keeping its own promise.

- **A verdict token a document names in a graph is now checked against that
  graph.** `docsclaims` already refused a document that ASSERTS what the code
  falsified, and (above) one that DENIES what the code shipped. Neither can see
  a third shape, because it is neither: a sentence that is simply wrong about a
  file it names. DESIGN.md's paragraph on the four whole-reply verdict pins
  said `FAIL` on `haiku-smoke`'s `write`, and `graphs/haiku-smoke.yaml` carries
  no `FAIL` at all — that node's pin is `DONE`, and the case where the file was
  not written is judged by the engine's `verify:` command rather than by
  anything the node's reply says. Nothing was red; a reader found it.
  `TestGraphTokensNamedInDocumentsResolve` carries one triple per sentence —
  the sentence, the graph it names, and the token it says is or is not in that
  graph — and re-resolves it in the direction the sentence states, so a
  document that invents a branch and a graph that grows one both fail, each
  naming the file to re-read. The sentence is checked first, so a claim whose
  sentence was reworded away fails instead of passing on nothing. Nothing a
  user runs changes.

- **A node that runs longer than a minute now says so, once a minute, on the
  progress feed.** Between `▶ <node-id>  running…` and that node's settlement
  line the feed printed nothing for as long as the node ran, so a thirty-minute
  node left the terminal indistinguishable from a wedged one
  ([#284](https://github.com/jitokim/oh-my-graph/issues/284)). `run`, `auto`
  and `resume` now print

  ```
  … <node-id>  still running (<elapsed>)
  ```

  for every in-flight node every 60 seconds (`schedule.DefaultHeartbeat`; no
  flag and no env var in this change), elapsed floored so the line is true
  the moment it prints (`<1m`, `12m`, `1h05m`) and measured from the node's
  own `▶` on the same clock the `✓` duration prints from. `watch <run-id>`
  prints the identical line, at the same interval, for every node its tail
  has seen started and not settled, elapsed taken from that node's own
  `node_started`/`node_retried` `ts` — so a watch opened mid-run reports how
  long the node has really been running, not how long the watch has been open,
  and a node whose event carries no `ts` gets the line with no elapsed rather
  than an invented one. The `…` glyph is the one the verifying line already
  uses for "in flight, not settled". A gate never ticks — waiting on a human
  is not running — and an `auto` run's planner call, which is not a node,
  stays silent. No heartbeat line can follow its node's settlement line:
  every writer of a verdict, retry, session-limit pause or feedback re-arm
  stops and joins that node's ticker before it writes, in both commands.

  The line is **not** TTY-gated. It goes where every other lifecycle line
  goes — the progress feed on stderr — whether or not stderr is a terminal,
  so a redirected or CI log gains one bounded line per minute per in-flight
  node (35 lines for a 35-minute node; a 60-minute tail with three nodes in
  flight, about 180) as the sign of life it otherwise lacked. The bound is
  wall-clock time times concurrency, never what the node does, so nothing
  bursts. The live view's promise that a non-terminal stdout gets
  byte-identical output binds the server and browser wiring — the URL line
  on stdout and the notes beside it — and still holds; DESIGN.md's "Web live
  view" now says so in those words.

  No run-feed event was added and the stream `schema` stays at 3. The
  event-type set is closed per schema, the stream records intent rather than
  process liveness, and a still-running event would carry no transition — it
  would bump `schema` for every consumer to say something each of them can
  already compute, because elapsed for an open attempt is the consumer's own
  clock minus that attempt's `ts`. That derivation is exactly what `serve`'s
  card and `watch` both do, and docs/RUN-FEED.md now states it under the
  event-types table so a third consumer tailing `events.jsonl` has the same
  recipe.

### Changed

- **A planned check node is now told where a caveat goes.** `oh-my-graph auto`
  pins its final check node to a whole-reply verdict — the entire reply is the
  bare `PASS` — because such a node may not set `success_check.verify`, so that
  pattern is the whole gate with no evidence command behind it. The planner
  prompt stated that form and said "FAIL otherwise", which covers the assertion
  not holding and says nothing about the assertion holding while the node has
  something you would want to know. A node in that position had to choose
  between a `PASS` that swallows the caveat and a preamble that misses the
  pattern, and the second is a FAIL row that reads like broken work when the
  work was fine.

  The prompt now carries the threshold: `PASS` is reserved for the assertion
  holding **and** nothing a reader would act on differently, and anything the
  node needs to report goes in the FAIL branch, which no pattern pins and is
  therefore free prose. An observation you would not act on is explicitly not a
  reason to withhold `PASS`, so the rule does not turn every remark into a
  halted run. The verdict pattern itself is unchanged, and so is the shipped
  `graphs/fragments/e2e-verify.yaml` spelling of it.

- **The planner is now told which node may carry the whole-reply verdict.** The
  final-check paragraph handed out a pin whose entire reply must be the bare
  word `PASS`, and spoke only of "the final check node" — with nothing
  distinguishing a node whose job is to ASSERT from a node whose job is to
  REPORT. Under a goal ending "record what you found", the last node is a doing
  node by construction, and the two roles collide: a run planned exactly that,
  gave its recording node the pin, and the node wrote rows to the operator's
  backlog and committed them while its artifact read the bare word `PASS`. The
  assessment that decides whether the goal was met read that word, could not see
  the recording, and reported the cycle unmet over $17.28 of work that had
  landed.

  The prompt now says the pin is only for a node whose whole job is to assert,
  that being LAST does not make a node such a node, and — because a prohibition
  with no offer is the failure shape this project has paid for before — what a
  reporting node gets instead: either no `success_check` at all, since its output
  IS the evidence its reader judges, or a prefix verdict — a `result_matches`
  anchored at the start only, with a prompt that puts the verdict token in the
  reply's first characters and the report after it. The prompt spells out why
  that ordering is the offer and not a detail: the engine compiles the pattern
  with no flags, so `^` anchors to the start of the whole reply, and a token
  appended at the end of a report matches nothing. A goal that
  wants both roles gets two nodes. This is instruction, not enforcement, and
  deliberately so: "this node's job is to report" is a property of its prompt,
  not of the topology, and a refusal keyed on the node being terminal would
  refuse the true check node the same paragraph asks for. The verdict pattern
  itself is unchanged, and so is every shipped graph.

### Fixed

- **`merge-shepherd`'s two waits wait again.** `ready-and-wait` and `recheck`
  polled with `sleep 30` between `gh pr view` reads, and current Claude Code
  refuses a foreground `sleep` — so each wait silently degraded to a single
  read, and a verdict meant to follow minutes of waiting was judged from one
  snapshot. Both nodes now block on gh's own
  `gh pr checks <pr> --watch --interval 30`, which covers status contexts such
  as CodeRabbit's as well as check runs; a watch that dies on a network error
  is re-issued, each call carries a 5-minute tool timeout, and the whole wait
  stays bounded by the node's timeout. Latch detection still runs BEFORE any
  wait, and the verdict grammar is unchanged: `LATCHED` / `NOT READY` /
  `READY` at `ready-and-wait`, `RECHECKED` / `UNSETTLED` / `LATCHED` at
  `recheck`. `Bash(sleep *)` is gone from both grants; `recheck`'s narrow grant
  gains `Bash(gh pr checks *)`, which has no mutating form. Separately,
  `verify`'s step 0 (`git worktree remove --force /tmp/shepherd-<pr>`) was
  DENIED under `permission_mode: dontAsk` in a real run: written as a compound
  command, it no longer plainly matched `Bash(git *)`. Its prompt now requires
  every command exactly as written, one per Bash call — `git -C <dir>` /
  `make -C <dir>` rather than `cd <dir> && …`, and no `|| true` to silence
  step 0's expected error — and a test pins that every command the steps quote
  is a single command its own grant admits.
  ([#295](https://github.com/jitokim/oh-my-graph/issues/295))

- **A `verify` failure now names the provider key the engine deleted.** Every
  child oh-my-graph spawns has `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`,
  `OPENAI_API_KEY` and `CODEX_API_KEY` removed from its environment, and a
  `success_check.verify` command is such a child. So a test suite that reads one
  of those names passes in your own shell and fails under `verify:` — and the
  FAIL row showed an exit code and a tail of the command's output, with nothing
  about the environment the engine built. The reader debugged their code for a
  failure their code had not caused.

  That row now ends with one sentence naming the variable and pointing at the
  workaround in `docs/LIMITATIONS.md`. It appears only when **both** halves
  hold: the variable really was set in oh-my-graph's own environment, so the
  scrub really took it from that child, and the failing command's own output
  names it — matched against everything the command printed, not the truncated
  tail the row shows. Either signal alone is noise, and a note on every failure
  would teach you to skip the last sentence of every FAIL row, which is the one
  place it matters.

  What the conjunction costs is worth knowing before you rely on it: a suite
  that reads the key without ever printing its name gets no note, and neither
  does a key your command loads from a dotenv or a secrets file rather than
  inheriting from your shell, because nothing was taken away from the child in
  that case. The scrub itself is unchanged — same four names, one list, no
  runtime branch, and nothing consults the new information to decide whether to
  scrub. The note is appended after the detail's 240-rune cap rather than
  inside it, so the command output the row retains is exactly what it was
  before.

- **An over-budget repair prompt now says WHAT it could not fit, not only how
  many.** When a planner's reply is refused, the coordinator hands the
  validator's own refusals back for the one corrected attempt it allows — and
  when that text runs past the 3000-byte budget it drops whole refusals from
  the tail rather than cutting one mid-sentence. It disclosed the loss as a
  bare count ("1 further refusal could not fit in this prompt and was
  omitted"). The refusal at that tail is the artifact one, so the graph that
  overruns the budget is exactly the graph whose planner is told nothing about
  the fault it most needs to correct: three lanes broken both ways plus three
  stranded `{{ artifacts.<id> }}` tokens render 3980 bytes of refusal text into
  3000. The corrected reply then re-emits the token, the plan is refused a
  second time, and the run stops having bought two planner calls and executed
  nothing.

  The note now names each dropped refusal by its own opening clause as well as
  counting it, so a planner that cannot be shown the correction is at least
  told which class of fault its graph still has. The disclosure is bounded — at
  most three classes, 120 bytes each — and is still reserved out of the same
  3000 bytes before the last refusal is kept, so no refusal that is quoted gets
  cut to pay for it: on that graph the prompt still quotes the same four
  refusals it quoted before. Which refusal is dropped first is unchanged.

  Its stated reason was not. Dropping the artifact refusal was called the
  cheapest of the three "because the engine states that fault itself at run
  time" — but a plan refused for that class never reaches run time, and under
  `auto` nobody is reading the plan screen either, so the drop was cheap only
  for a reader who was not there.

- **A Claude per-model usage limit is now a pause, not a failure — and a limit
  that lands after the node has spent is named for what it costs.** ADR 0009
  matched one Claude sentence, `hit your session limit`. Claude has a second
  limit condition with its own sentence: one model's allowance runs out while
  the account's session is fine, and the same `is_error` envelope reads
  `You've reached your Fable limit. Switch to another model, …`. The matcher
  did not know it, so the pause never fired and the run took the degraded path
  ADR 0009's mitigation 2 predicted — for the first time on Claude, and not for
  free. Run `20260921-071606.434336000-1` (2026-09-21,
  [#283](https://github.com/jitokim/oh-my-graph/issues/283)) reported, before:

  ```text
  ✗ lane-edit-dev  FAILED: node "lane-edit-dev" failed success_check exit_zero: exit code 1: You've reached your Fable limit. Switch to another model, or manage usage credits at claude.ai/settings/usage?from=cc_cli_limit_message, to continue.
  ```

  with a ledger row `FAIL 4.6529`, exit code 1, no resume hint, and halt-on-fail
  cancelling its in-flight siblings. After:

  ```text
  ⏸ lane-edit-dev  session limit reached — pausing run

  Session limit reached: You've reached your Fable limit. Switch to another model, or manage usage credits at claude.ai/settings/usage?from=cc_cli_limit_message, to continue.
  Resume with:
    oh-my-graph resume 20260921-071606.434336000-1 --retry-failed
  ```

  exit code 2, in-flight siblings drained, and the node given no ledger row,
  snapshot record or terminal node event (its `node_started` event and
  transcript remain — see below).

  The pattern added is `(?i)reached your .{1,40}? limit\W+switch to another
  model` — a SECOND Claude-side pattern in `internal/runner/sessionlimit.go`,
  deliberately not folded into the session-limit one: two sentences for two
  conditions, each pinned by its own narrow test against the real message, so a
  rewording of one cannot silently widen or narrow the other (the same reason
  the Codex pattern stands apart). The model name is a bounded wildcard, like
  Codex's plan name; the URL and the credits clause are left out. The trailing
  "Switch to another model" clause is KEPT on purpose: on a non-zero exit the
  cause the matcher sees can be the node's own stderr tail, and a lazier
  `reached your … limit` would pause a healthy run whose node merely quoted the
  wording and then failed for its own reason — that false positive is pinned as
  a negative. This sentence names no reset time, so the hint's no-time branch
  now prints the CLI's own sentence instead of a bare "Resume with": the old
  line dropped the only actionable advice and sent the operator straight back
  into the same standing limit.

  Stated plainly: this fix DROPS the 4.6529 from the ledger, `state.json` and
  every node event. ADR 0009's no-record rule was written against a limit that
  fires before the prompt runs; this one fired after the prompt had run and
  spent, and the degraded FAIL path was the one that recorded the money. What
  stays observable is the session id on that node's `node_started` event and
  the transcript under `~/.claude/projects`; nothing sums it, and
  `resume --retry-failed` re-launches the node from scratch and pays again. The
  drop is pinned by `TestScheduler_ModelLimitAfterSpendPausesAndDropsItsCost`
  so a change to the accounting is deliberate; whether a post-spend limit needs
  its own accounting note is recorded for the operator in ADR 0009's
  2026-09-21 amendment, not decided here.

### Documented

- **DESIGN.md stopped denying two behaviours from this same release.** Both
  shipped in `456d374`, which corrected `docs/LIMITATIONS.md` and did not touch
  `DESIGN.md` at all, so the design document went on telling a reader that a
  `verify` failure "does not say which" variable the scrub took — it now names
  it, when the variable really was in oh-my-graph's environment **and** the
  failing command's output names it — and that for all four whole-reply verdict
  pins a caveat has nowhere to go. Three of the four still have nowhere; the
  fourth, `coordinator.plannedVerdictPattern`, has the FAIL branch, which is
  the answer the planner prompt now hands out
  ([#264](https://github.com/jitokim/oh-my-graph/issues/264),
  [#266](https://github.com/jitokim/oh-my-graph/issues/266)).

  A claim that lives in two documents and moves in one is not a sweep anyone
  can be trusted to repeat, so both sentences are now pinned by a test.
  `internal/docsclaims` gained a second direction: it already refused a
  document that ASSERTS what the code falsified, and it now also refuses a
  document that DENIES what the code shipped — one named sentence per claim,
  in the one document that was missed, carrying the address of the code that
  makes it true so `TestClaimAddressesResolve` re-resolves that address as the
  code moves. Nothing a user runs changes.

## [v0.14.0] - 2026-09-08

### Added

- **A run's live view now offers a way back to the dashboard.** Under
  `oh-my-graph serve`, where the dashboard is at `/` and each run is mounted at
  `/run/<id>/`, the run page's header carries a `← runs` link pointing at the
  dashboard root. Under `oh-my-graph serve <run-id>`, where the run view IS the
  whole site and no dashboard exists, no link appears at all — rather than one
  pointing back at the page you are already on. Which mount is serving the page
  is the only thing the page learns; every URL it fetches stays
  document-relative as before.

- **A recorded tool policy now says whether it was a ceiling.** Every entry in
  `state.json`'s `tool_policies` carries a new bool,
  `allowed_tools_is_a_ceiling`. `false` means the `allowed_tools` list beside it
  **did not bind** — the run was launched with `--accept-loaded-user-config`, so
  the node loaded your settings and your standing permission grants with them,
  and a declared scope like `Bash(git *)` was a declaration rather than a limit.
  Until now that state was recorded by an ABSENT `setting_sources` key while the
  restrictive state wrote a visible `""`, so the dangerous posture was the
  invisible one and the safe one looked empty at a glance. It was read backwards
  once, on a real run, by an operator who concluded from a six-entry
  `allowed_tools` list that a node could not have posted GitHub comments it had
  in fact posted. Nothing about the ceiling itself changes, and
  `setting_sources` keeps its exact shape: the new field is derived from it when
  the snapshot is written and read back by nothing, so there is no second copy
  to drift. Snapshots written before this load unchanged.
  ([ADR 0040](docs/adr/0040-a-recorded-policy-says-whether-it-was-a-ceiling.md),
  [`docs/RUN-FEED.md`](docs/RUN-FEED.md))

- **`graphs/fragments/read-and-report.yaml`** — the first fragment written to be
  citable by a **planned** node, not only by a hand-written one. ADR 0038
  measured that none of the six existing fragments qualify, and the reason is
  the design working: a fragment carrying its own `allowed_tools` would hand a
  planner-authored node a grant the planner would have been refused for writing.

  This one declares shape and prompt and nothing else that rides the splice —
  tools drawn only as exact members of `plannedToolAllowlist`, no
  `permission_mode`, and both substitution slots landing in `prompt:` alone. The
  admitted set goes from zero of six to one of seven, which is the first move
  against ADR 0038 §6's own falsification.

  It covers no runtime node yet: no shipped graph cites it. DESIGN.md's
  qualifier-clause count says so rather than implying a coverage that does not
  exist.

- **A Codex usage limit is a pause now, not a dead run.** ADR 0009's resumable
  pause had been Claude-only since [#171](https://github.com/jitokim/oh-my-graph/issues/171)
  settled it that way, and the reason it gave was that another runtime's message
  had nothing to match. It does. Reproduced 2026-09-02 against an exhausted
  Codex quota — **before**:

  ```
  write  FAIL  …  node "write" failed success_check exit_zero: exit code 1: You've hit your usage limit…
  oh-my-graph: run halted at node "write": …
  ```

  — exit **1**. Both lines are abbreviated at the `…`, and both times what is
  cut is the rest of the same sentence, ending `…or try again at Sep 13th,
  2026 10:04 PM.`; the untruncated `detail` is in that run's `state.json` and
  `events.jsonl`. The node carries a FAIL verdict it did not earn (its prompt
  never ran), and the run is over. Cancelling in-flight siblings is what
  `on_fail: halt` does next, and this reproduction did not show it: its graph is
  `write` → `critique` at concurrency 1, so nothing was in flight beside the
  limited node and `critique` never launched. That half is the scheduler's
  tested rule, not this transcript's evidence.

  **After**, the same limit takes the pause ADR 0009 already specified for
  Claude. The run stops launching new work and **drains** in-flight siblings
  instead of cancelling them; the limited node is **recorded nowhere** — no
  ledger row, no `state.json` record, no terminal event, no retry, its absence
  *is* its state; the leg closes on the stream as `run_finished` outcome
  `"paused"`; the process exits **2**; and the hint prints

  ```
  Session limit reached (resets Sep 13th, 2026 10:04 PM). Resume after Sep 13th, 2026 10:04 PM with:
    oh-my-graph resume <run-id> --retry-failed
  ```

  carrying Codex's reset time as the CLI's own prose and never as a parsed
  clock — `Sep 13th, 2026 10:04 PM` names no timezone, so it is printed and not
  slept on, exactly as `resets 5:20pm` is on Claude.
  `resume --retry-failed` then re-launches exactly the node that never ran.

  **That AFTER is what the engine's tests establish, not a second run against
  the real CLI.** Nothing here re-observes a live Codex limit. What is asserted:
  every invariant above runs against **both** runtimes' scripted outcomes in
  `internal/schedule/sessionlimit_test.go` (the scheduler names no runtime
  anywhere, and this is what turns that from an assumption into a test), and
  `--runtime codex run` goes end to end to exit 2 and that hint in
  `cmd/oh-my-graph/sessionlimit_test.go` — through the real `CLIRunner`, the
  real codex protocol and the real matcher, against a shell stub replaying the
  captured stream (`internal/runner/testdata/codex-usage-limit.jsonl`, whose
  message is byte for byte the one run `20260901-171816.016378000-1` recorded
  as its `FailureCause`). No test spawns a `codex` or `claude` process.

  Detection is prose — `(?i)hit your usage limit`, substring — kept in
  `internal/runner/sessionlimit.go` beside Claude's pattern and deliberately not
  folded into an alternation with it, so a rewording on one runtime cannot widen
  the other. A reworded message stops matching and degrades to the BEFORE, which
  `resume --retry-failed` still salvages. Codex's signal is **not** the
  structured one [#222](https://github.com/jitokim/oh-my-graph/issues/222) is
  titled for: `turn.failed` is its single terminal-failure record, so the typed
  field decides nothing and the sentence inside it decides everything
  ([ADR 0009's 2026-09-02 amendment](docs/adr/0009-a-session-limit-is-a-pause-not-a-failure.md)).

  The pre-run disclosure printed before a Codex run said *"No session-limit
  pause"* and now describes the pause it performs; both tests that read that
  disclosure (`cmd/oh-my-graph/wiring_test.go`, `planonly_test.go`) pin the new
  wording and reject the old sentence.

- **A planned node answers with the model you chose.** `--setting-sources ""`
  withholds `~/.claude/settings.json` from a planned node, and your `model` key
  lives in it — so 181 of the 187 planned nodes measured in this repository's
  corpus ran a model nobody selected, while 267 hand-written nodes on the same
  machine tracked the settings file
  ([docs/measurements/0034-planned-node-model.md](docs/measurements/0034-planned-node-model.md)).
  oh-my-graph now reads **that one key** at plan time and passes it verbatim as
  `--model <value>` (`internal/usermodel`,
  [ADR 0037](docs/adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md)).

  - **Before:** a planned node answered with **the `claude` CLI's own fallback
    default** — the model the CLI picks when no settings source and no flag
    names one.
  - **After:** a planned node answers with **the model named by the `model` key
    of your own `~/.claude/settings.json`**, passed through unmodified — no
    normalisation, no case-folding, no stripping of a variant suffix such as
    `[1m]`.

  No allowlist: an unknown name reaches the CLI and fails the node with the
  provider's own message, rather than silently becoming a different model. No
  flag and no new configuration: the settings file is the single surface. No
  `--model` for an agent-mapped node — its definition declares one, and 6 of
  those 187 nodes rely on that. The planner and the assessor keep the CLI
  default: the engine parses their replies, so their model is a compatibility
  surface, not a preference. A settings file that cannot be read costs one
  stderr line per run and never the run.

  The capability ceiling is unchanged. A model name grants no tool, loads no
  file and runs no hook; exactly one preference crosses layer 1, by name.
  Claude only — under `--runtime codex` a planned node still takes the CLI's
  default ([docs/LIMITATIONS.md](docs/LIMITATIONS.md); the Codex follow-up is
  carried in the operator's private backlog — oh-my-graph-hq
  `notes/open.md` — not in the public tracker).

- **The four settings-file cases above are executed rather than reasoned
  about.** An unknown model name reaches argv verbatim and the CLI's rejection
  kills the node with no flag-stripped retry; an absent key, an absent file and
  a malformed one each leave a runnable argv, the last costing one stderr
  warning that names the path and never the file's contents
  (`internal/runner/model_resolve_test.go`, run by
  `go test ./internal/runner -run TestModelResolvesFromSettingsToArgv -v`). The
  engine half only — the unknown name meets a scripted refusal there, so the
  real CLI's own message is still unobserved (ADR 0037 §2.2, §5).

- **A malformed `settings.json` is settled as an argued exception, not a
  defect.** It is the one case where a node answers with a model you did not
  choose, so [ADR 0037 §2.8](docs/adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md)
  now carries the argument for keeping it instead of failing the run: an
  unparseable file means **no** choice is known — the same state as a missing
  key — so nothing is substituted for a name you gave; and refusing to run
  would make oh-my-graph die on a document another product owns and may change,
  turning an optional preference into a precondition for every run.
  The exception rests on the fallback being announced, so both places that
  announce it are now asserted rather than read: the first leg by
  `TestExecutePlan_ModelWarningIsPrintedOnce` and the resumed leg by
  `TestResumedPlannedModel_MalformedSettingsWarnsAndNamesThePath`
  (`go test ./cmd/oh-my-graph -run 'ModelWarning|ResumedPlannedModel' -v`) —
  the latter's warning had no test at all until now. Known gap, recorded in
  ADR 0037 §5: the warning is stderr-only, so a run watched through `serve` or
  read from `events.jsonl` cannot see that its nodes fell back.

### Changed

- **The README's live-view screenshot now shows a graph doing something worth
  graphing.** The old one was a real run but a linear one, and its DAG map was
  decoration. The new one is a seven-node research pipeline caught mid-flight —
  two papers read and prototyped down **independent chains**, one 37s ahead of
  the other, then converging on a verdict. The shape is the point, and now the
  shape is legible: the map's node names are readable and the two chains are
  visibly at different stages.

  Both READMEs carry it, and both captions say the thing the picture cannot:
  **nothing in the graph asks for parallelism.** It declares what each node
  depends on, and independence is what is left over.

- **The model ADR is renumbered 0034 → 0037.** It was written as 0034 on a
  branch cut before `main` merged its own 0034 — *an unmatched tool call meets a
  classifier* — so merging left two documents under one number and the READMEs,
  DESIGN.md and SECURITY.md citing different ones by it. `main`'s keeps 0034;
  the model record is now
  [ADR 0037](docs/adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md),
  and every citation that meant it — in DESIGN.md, README.md, README.ko.md,
  SECURITY.md, docs/EXAMPLES.md, docs/LIMITATIONS.md, this file and the code
  comments — moved with it. Text only: no behaviour, no test and no argv
  changed. A citation of "ADR 0034" written before 2026-08-29 may mean either
  document; read it by subject. The measurement companion keeps the name it was
  written under, `docs/measurements/0034-planned-node-model.md`.

- **The `serve` dashboard's `unknown` card now carries the same sentence about
  an unreadable run that every other surface does.** A run directory the binary
  cannot read still renders as a card rather than being dropped, but the reason
  on it was the raw reader error — `decode snapshot
  "/…/run-broken/state.json": invalid character 'n' looking for beginning of
  object key string` — while `runs list --show-skipped`, `show` and `watch` all
  said `WARNING: run "run-broken" could not be read in full (unreadable run
  files): …` about the same directory. The card was the one surface classifying
  the damage for itself, which is exactly what
  [ADR 0015](docs/adr/0015-an-abandoned-run-is-derived-from-the-lock-not-repaired-into-the-feed.md)
  put in `internal/runstatus`. It now calls `runstatus.Unreadable` like the
  other three, so one broken directory reads the same wherever it is named; the
  reader's own error is still quoted whole inside that sentence, so nothing the
  card used to show is lost (#227).

### Fixed

- **Two prose-pinning tests promised a guard they did not implement.** This
  release's rotating meta-review (`CONTRIBUTING.md`) took **tests** as its
  subject and asked one question of them: *which test that pins a piece of prose
  would still pass if that prose were deleted?* Two answered badly, and both
  were shipped in this same release cycle.

  `TestLimitationsStampMatchesVersion` carried a comment saying it asserts
  presence of the version's stamp "rather than the absence of older ones" — and
  then tested `strings.Contains(text, "v"+Version)`, which is presence of the
  version *string*. `docs/LIMITATIONS.md` also names its version in ordinary
  prose, so deleting all three `as of` stamps left that check satisfied while
  the staleness loop, with nothing to iterate, said nothing either. Presence is
  now derived from the same regex the staleness loop uses.

  `TestQualifierClauseSweepMatchesDESIGN` never opened `DESIGN.md`. It restated
  the two numbers as a constant and counted the graphs, so it caught one drift
  direction of four: rewording DESIGN.md's sentence to any pair of numbers
  passed, and deleting the passage outright passed. It now reads the numerals
  out of the passage and requires the sentence to match exactly once.

  Both fixes were proved by mutation rather than asserted: the passage was
  removed and the stamps deleted, each test was confirmed red, and the tree was
  restored. The mutation for the stamps also printed that the version string
  survived it — which is precisely why the old check had passed.

- **Two places the release checklist never called, and a guard so it does not
  have to.** `docs/LIMITATIONS.md` still stamped itself *"as of v0.11.0"* after
  two releases — in a file whose most recent commit had been titled *"five
  sentences v0.11.0 made false"* — and `CHANGELOG.md`'s `[Unreleased]` footnote
  still compared against **v0.10.0**, so v0.11.0, v0.12.0 and v0.13.0 had no
  compare link at all.

  Both are corrected, and both are now **tested** rather than listed.
  CONTRIBUTING already knew why the list was never going to be enough — *"a
  checklist item that depends on someone reading it is a note about a guard
  nobody wrote"* — which is the same sentence v0.8.0 earned by shipping with
  stale plugin manifests.

  The stamp check asserts the current version is **present** and that no `as of
  vX` names a different one; asserting only the absence of old stamps would pass
  for a file that had dropped every stamp and told the reader nothing.

- **A `lint`-output claim in the v0.12.0 entry named no way to retrace it, and
  now names one.** The entry for the `backlog-batch` rule header ended "both
  runtimes' `lint` output for the eight shipped graphs is unchanged" — a
  statement about what a command printed, with no command, no file and no date
  beside it. Two of the three things it asserted do have addresses and now cite
  them: the resolved-graph golden `e8f0c39` left untouched, and
  `shippedGraphsUnderCodex`, the table in
  [`internal/runner/shipped_graphs_runtime_test.go`](internal/runner/shipped_graphs_runtime_test.go)
  that `make test` holds to each graph's Codex verdict and budget-warning
  count. The third — the full `lint` output, advisory sweeps included — has no
  committed baseline anywhere in the tree, so it is withdrawn rather than
  reworded: a claim that cannot be retraced is not improved by being restated
  more carefully (#241).

- **One of the two claims in the docs-claims guard could never fire, and now
  can.** `internal/docsclaims` encodes the two absolutes ADR 0032 falsified so
  no document can state either unconditionally again. The second one's pattern
  demanded an adverb — `every planned node('s)? always has` — that the sentence
  it guards has never carried: the `--strict-mcp-config` sentence in
  [`docs/EXAMPLES.md`](docs/EXAMPLES.md) reads "as every planned node's has
  unless the run typed `--accept-loaded-user-config`", with no `always` in it.
  Compiled against every document the walk covers, that pattern matched nowhere, so
  the claim was decoration: the absolute form it exists to stop could have been
  written into any document and the suite would have stayed green. The pattern
  is now anchored on the apposition rather than the adverb and matches both
  forms, and `TestNoDocumentStatesAnAbsoluteADR0032Falsified` grew a floor in
  the shape `internal/graph/shipped_graphs_test.go` already uses: it counts
  every match each claim makes during the same walk — conditioned matches
  included, since a suppressed match still proves the pattern reaches its
  sentence — and goes red naming the claim and its pattern if any claim
  reaches zero. A guard that scans nothing passes; so does a guard that
  matches nothing.

### Documented

- **The evidence two open issues cite is now in the tree.**
  [#243](https://github.com/jitokim/oh-my-graph/issues/243) and
  [#244](https://github.com/jitokim/oh-my-graph/issues/244) both point at
  `docs/measurements/0034b-independent-lane-failure-predicate.md`, which was
  written on a lane branch that never landed — proved with
  `git merge-base --is-ancestor`, not by reading a commit message. Both issues
  were telling a reader to check something they could not reach, and one told
  them to reproduce it by running a file that was not there.

  It lands re-verified rather than copied: the address for *"the planner's reply
  schema has no graph-level `on_fail`"* had drifted to
  `internal/coordinator/coordinator.go:1725-1737`, and the planned-graph
  population it measured grew from 43 to 77 — the conjunct is vacuous on all of
  them, so the structural argument holds on a corpus nearly twice the size.
  Three sibling commits on that branch were deliberately **not** landed: their
  work reached `main` by another route (#237) in a stronger form.

- **Seven facts #268 had to learn by running** — silent tool denials on a node
  still recorded PASS, an unexpanded `cwd:`, exit-code-only `verify:`, the
  verdict's provenance parenthesis, where the gate buttons live, a
  `result did not match` FAIL as a possible pattern miss
  ([#264](https://github.com/jitokim/oh-my-graph/issues/264)), and
  `e2e-verify`'s one-parent rule — are now in the plugin agent, `/graph`, the
  run-graph skill and that fragment's header.
  ([#268](https://github.com/jitokim/oh-my-graph/issues/268))

- **Your `success_check.verify` command runs without the provider API keys, and
  now something says so.** Every child oh-my-graph spawns starts with
  `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY` and
  `CODEX_API_KEY` deleted, and a verification command is one of those children —
  so a suite that reads one of those names fails under `verify:` while passing
  in your own shell, and the failure text offers only an exit code and an output
  tail. That was already true and nowhere stated as a consequence for *your*
  tests. `docs/LIMITATIONS.md` now carries it: the fact, why verification gets
  no exception (the policy is one list with no branch on the command string, so
  a provider variable added later cannot go missing from half of it), how to
  hand your suite a key under a different name — and that doing so puts any
  provider CLI that command reaches back on metered API billing.
  ([#266](https://github.com/jitokim/oh-my-graph/issues/266))

- **ADR 0039 — a gate is authored, not attached**
  ([`docs/adr/0039-a-gate-is-authored-not-attached.md`](docs/adr/0039-a-gate-is-authored-not-attached.md)),
  **Proposed. Decision record only — no flag, no schema key, no new seam, no
  behaviour change.** `auto` gains no way to splice a `type: gate` into a
  planned graph the way `--verify-cmd` splices a command. A gate ends the leg
  rather than blocking it, so attaching one after validation is a topology
  change: it collides with the loader's own gate rules on plans the planner is
  invited to write, it cannot coexist with `--verify-cmd` at a sink, and it
  parks an unattended run in a state every "is anything still running" surface
  reads as settled. The path that exists is `auto --plan-only` → add the gate
  and your own `verify:` → `run`, and the record states what that costs.
  ([#265](https://github.com/jitokim/oh-my-graph/issues/265))

- **ADR 0038 — a planned node cites a fragment from a menu it did not write**
  ([`docs/adr/0038-a-planned-node-cites-a-fragment-from-a-menu-it-did-not-write.md`](docs/adr/0038-a-planned-node-cites-a-fragment-from-a-menu-it-did-not-write.md)),
  **Proposed. Decision record only — no code, no schema change, no graph shipped
  with it.**

## [v0.13.0] - 2026-08-29

**Minor, and the whole of it is the first ten minutes.** Nothing in this release
changes what a graph does. It changes what happens to someone who has never run
one — which, until now, this project had never measured.

`docs/measurements/` held 22 records and **not one was about a first run.**
Everything the project knew about itself came from a corpus made by its own
author, on his machine, with a logged-in CLI and a populated settings directory.
A newcomer is none of those things, and three of them were charging him for it:
the Quickstart led with `go install` while four prebuilt binaries were already
shipping every release; a missing CLI surfaced as a spawn failure deep inside a
run instead of a sentence before it; and the front page led with what the tool
does *not* need — an API key — rather than with what a node *is*.

All three are now the other way round. The measurement that named them is
committed with them, including the steps it could **not** execute and said so
rather than inventing.

One bug came out of the fix and is worth recording, because it only failed where
it mattered: the new preflight demanded a CLI from every run, including graphs
whose nodes are all gates — which spawn nothing. It passed on a machine with
`claude` installed and failed on CI, which has none. The test it broke had
already written the reason down in its own comment: *"a root gate never touches
the NodeRunner."* The preflight, not the test, was wrong.

### Added

- **`run` and `auto` now say the provider CLI is missing before they start,
  instead of failing deep inside the run.** If `claude` (or `codex`, under
  `--runtime codex`) is not on `PATH`, the invocation stops with a message
  naming the runtime, the command it looked for, `docs/INSTALL.md`'s runtime
  prerequisite and the other runtime you could select — and no run directory is
  created, so nothing is left behind for a run that never had a CLI to run.
  Previously this reached the operator as Go's `exec: "claude": executable file
  not found in $PATH` from inside a scheduler that had already made the run
  directory (measured: `docs/measurements/0037-first-run-friction.md`, row 7).
  **The check is a `PATH` lookup and nothing more: it CANNOT tell whether the
  CLI is signed in.** A signed-out CLI is on `PATH`, starts normally and fails
  afterwards as an ordinary non-zero exit; distinguishing that would require
  spawning it, so the message says in as many words that being signed in was not
  checked. `run --dry-run` is deliberately unaffected — it spawns nothing and
  keeps working with no model CLI installed at all.

### Changed

- **The Quickstart's first install command is now the prebuilt binary**, with
  `go install` beside it carrying the two prerequisites it had been leaving
  unsaid (Go 1.25+, and `$(go env GOPATH)/bin` on `PATH`). The prebuilt path had
  been named seventy lines below the command most readers would already have
  run.
### Changed

- **The README now leads with what a node *is*, not with what it doesn't
  cost.** Each node of a graph you write is a real subprocess of your own
  logged-in `claude` or `codex` CLI, starting inside your settings, CLAUDE.md,
  MCP servers and skills; "your own logged-in CLI, not a metered API key" is
  kept, but as the second beat rather than the headline. Documentation only —
  no code changed. The GitHub repository description still leads with the
  subscription hook; the replacement text is drafted but not applied (it is a
  repository setting, not a file in this tree).

## [v0.12.0] - 2026-08-25

**Minor because the default changed under you.** A node that declares no
`permission_mode` now runs as `auto` rather than `dontAsk` (ADR 0034), and that
is the one thing in this release a user could be surprised by — so it is the
first sentence rather than a line in a list.

The release has one through-line: **the tool now says things it used to leave
you to infer.** `runs list` states how many runs are in flight instead of
letting an empty grep stand for "nothing is running", and the same fact is
answerable by a shell through an exit code. A bind failure names the build
holding the port. A node denied its tools is a measured quantity rather than a
suspicion.

That is not a theme somebody chose; it is what a week of measuring turned up.
Four measurements are committed with their scripts and frozen data, and **two of
them argued against shipping something** — a tool-grant lint was built, run,
hand-checked at 4 real hits in 114, and rejected, and a compound-command
hypothesis was measured and found not to be the dominant cause after all.

Three ADRs land as records rather than code: the run is the unit of evidence and
not the node (0033), the default permission mode moves and says which ceiling
layers still bind (0034), and cross-run session reuse is **rejected** (0036),
closing a backlog item that had been open since 2026-08-01.

### Changed

- **The default permission mode is now `auto`, where it was `dontAsk`.** A node
  that declares no `permission_mode` used to run `claude --permission-mode
  dontAsk`, under which a tool call matching none of its allow rules resolved to
  an *ask* that a headless subprocess could never answer, and therefore to a
  **deny**. It now runs `--permission-mode auto`, under which the same call goes
  to the CLI's own model classifier, which approves or denies it on the spot.
  **Default-deny became default-classifier.** The decision, its five sub-decisions
  and the count that would revert it are
  [ADR 0034](docs/adr/0034-an-unmatched-tool-call-meets-a-classifier-not-a-dead-ask.md).

  Nothing else about the ceiling moved. Layers 0, 1, 3, 4 and 5 bind exactly as
  they did — a deny rule is still evaluated ahead of the classifier, and `--tools`
  still removes a tool rather than gating it — and layer 2's `--allowedTools`
  argv is byte-identical. What changed is the disposition of everything that argv
  does *not* name. `bypassPermissions` is still refused for a planned node and
  still prints a loud per-node warning for a hand-written one.

  **Claude runtime only.** A Codex run's argv does not change by one byte:
  `codex exec` has no `--permission-mode`, and both `auto` and `dontAsk` map to
  the same `--sandbox workspace-write`.

  A hand-written `run` gets the same new default as a planned `auto`, argued in
  ADR 0034 §2.4 rather than assumed. A graph that wants the old behaviour asks
  for it by name — `permission_mode: dontAsk` — per node, as before.

  **A run now keeps the mode it was launched under.** `state.json` gains an
  optional `default_permission_mode`, written at launch and read on resume;
  **absent means `dontAsk`**, so a run started before this change resumes under
  the mode it really ran rather than silently adopting the new default. The
  field is additive and the snapshot schema stays at 3.
- **`runs list`, `show` and `watch` now state how many runs are IN FLIGHT,
  including when the answer is zero.** Asked how many graphs were running, an
  operator could only run `oh-my-graph runs list | grep -c RUNNING` and read
  `0` — an inference from ABSENCE, indistinguishable from a table that failed
  to render, a mis-filter, or broken status logic. The summary line counted
  what was HIDDEN and never counted what was ALIVE.

  Before, on a run home with one settled run and nothing running:

  ```
  1 of 1 run(s) shown; 0 skipped.
  ```

  After, the same corpus:

  ```
  1 of 1 run(s) shown; 0 in flight; 0 skipped.
  ```

  With two live runs, one abandoned one and one directory this build cannot
  read, before:

  ```
  3 of 4 run(s) shown; 1 skipped (1 written by an incompatible snapshot schema) — pass --show-skipped to name them.
  ```

  After:

  ```
  3 of 4 run(s) shown; 2 in flight, 1 abandoned; 1 skipped (1 written by an incompatible snapshot schema) — pass --show-skipped to name them.
  ```

  It is the SAME line, not a second one: one line is one read, while a second
  line can be scrolled past, cropped by a pager, or emitted only
  conditionally — the exact failure mode this change exists to kill. An
  abandoned run is named in the same sentence when there is one, and is never
  added into the in-flight number: a reader asking "is anything running" is
  answered wrongly by a count that folds in dead runs, and badly served by
  silence about a run whose process died holding a lock.

  The two single-run surfaces say the same sentence, so an operator learns one
  wording rather than three. `show`, before and after:

  ```
  Run run-done — PASS, 1 node(s)
  Run run-done — PASS, 1 node(s); 0 in flight.
  ```

  `watch`, before and after:

  ```
  run run-done is PASS
  run run-done is PASS; 0 in flight.
  ```

  The count is `runstatus.InFlightCount` over statuses the surfaces already
  derived, so nothing re-decides what in-flight means (ADR 0015 §4's open leg
  AND held lock stays the one rule, in `runstatus.Derive`). The machine-readable
  surfaces are unchanged: `/api/cards`, `/api/graph` and `events.jsonl` keep
  their shapes and gain no prose — a consumer counts live runs itself from the
  state token, as the dashboard's own page already does.
- **The spawn retry now waits long enough to be useful.** #214 gave the
  assessor a bounded retry for a CLI that never started, and #226 extended it to
  the planner. Both shipped with a **3-attempt, 300ms** bound — a 600ms window —
  and then two more lanes died on the same failure *after* the retry was in
  place:

  ```
  assessor run: claude run: spawn failed: exec: "claude": executable file not found in $PATH
  planner run:  claude run: spawn failed: exec: "claude": executable file not found in $PATH
  ```

  Four occurrences in one day, two of them post-fix, say the bound was **correct
  in shape and useless in size**: 600ms is less than a package manager takes to
  relink a binary. Widened to **5 attempts, 2s apart** — eight seconds of
  patience, which buys the common case. A machine that genuinely has no CLI
  installed still fails, eight seconds later, saying exactly what it said before.

  Nothing else changed: only a spawn that never happened is retried. A refused
  reply, a non-zero exit, a timeout and a cancelled context still stop on the
  first answer.

### Changed

- **An unresolvable `{{ inputs.x }}` or `{{ artifacts.id }}` now says that a
  merely-quoted placeholder is resolved too, and how to quote one.** The two
  reasons were written as if the graph had meant the token — the artifact one
  asserts "its producing node has not completed" about a node that may not
  exist — so a prompt that only explains the syntax to the model got a
  diagnostic pointing at wiring that was never there.

  Before, both errors said only what was missing:

  ```
  cannot resolve {{ inputs.demo }}: no such input was provided
  cannot resolve {{ artifacts.nosuch }}: artifact not available (its producing node has not completed)
  ```

  After, each carries a second line stating the rule and the way out:

  ```
  cannot resolve {{ inputs.demo }}: no such input was provided
  note: every {{ ... }} in a prompt is resolved, including one that is only being quoted or explained — to keep such text literal, break the two braces apart ("{ {"), or pass the text in as an input or artifact instead of writing it in the prompt
  ```

  The artifacts form gains the same single line after `artifact not available
  (its producing node has not completed)`. The command those two captures came
  from is the address for them — a graph whose prompts only *mention* the
  syntax:

  ```sh
  go run ./cmd/oh-my-graph run /tmp/omg-repro-placeholder.yaml --dry-run
  ```

  Appended at exactly those two sites and nowhere else: a filter on a feedback
  token and an unreadable artifact file are real wiring bugs, where this advice
  would mislead. Wording only — no escaping syntax, no flag, and what
  `Interpolate` resolves is unchanged.

- **`runs list` collapses the per-run skip warnings into one summary line, and
  the detail moves behind `--show-skipped`.** Option chosen: *collapse by
  default, restore on demand* — not silence, and not a filter. Every skipped
  directory is still counted, still classified by reason, and still nameable;
  what changed is that naming them is now something you ask for.

  Measured on this machine's run corpus, 328 run directories under
  `~/.oh-my-graph/runs`:

  | | before (`be154d3`, 325 dirs) | after (this branch, 328 dirs) |
  |---|---|---|
  | `runs list` total lines | **331** | **74** |
  | of those, `WARNING` lines | **262** | **1** |
  | `runs list --show-skipped` total lines | n/a (flag did not exist) | **335** |

  The commands, verbatim, are the address for those numbers:

  ```sh
  go run ./cmd/oh-my-graph runs list > /tmp/omg-runs-after.txt 2>&1
  grep -c "" /tmp/omg-runs-after.txt                     # 74
  grep -c WARNING /tmp/omg-runs-after.txt                # 1
  go run ./cmd/oh-my-graph runs list --show-skipped \
      > /tmp/omg-runs-after-detail.txt 2>&1
  grep -c "" /tmp/omg-runs-after-detail.txt              # 335
  ```

  Both captures merge stdout and stderr, which is how the numbers on either
  side of the change are comparable: the 261 skip lines were always on stderr,
  so a consumer redirecting stdout alone never saw them. The one remaining
  `WARNING` in the default form is not a skip — it is the ABANDONED hint that
  quotes `runstatus.OrphanWarning` mid-sentence, and it was one of the 262
  before as well.

  The corpus grew by 3 directories between the two measurements (325 → 328),
  because runs kept being written while this branch was being built. The skip
  count did not move — 261 both times, all of them the same single cause, a
  schema-v2 snapshot this build reads as v3 — so the three new directories
  listed as ordinary rows.

  In place of the 261 lines the default form now prints:

  ```
  67 of 328 run(s) shown; 261 skipped (261 written by an incompatible snapshot schema) — pass --show-skipped to name them.
  ```

  `--show-skipped` restores exactly one line per skipped directory, and the
  summary line stays, so the detail form is a superset rather than a different
  report.

### Added

- **`runs list --exit-in-flight`** — a script can now wait for a whole run home
  to settle without parsing anything. The flag moves the table's own answer onto
  the exit code: **4** while any listed run is still `PLANNING` or `RUNNING`,
  **0** when none is, and **1** if the corpus could not be read (so a loop keeps
  waiting rather than declaring "done" over a directory it never saw).

  ```sh
  until oh-my-graph runs list --exit-in-flight >/dev/null; do sleep 30; done
  ```

  Before this, the only terminal condition in the tool was `watch <run-id>`,
  which needs a run id you already know and cannot see a run that starts later;
  everything else meant grepping a table that is explicitly not a contract (ADR
  0015). `ABANDONED` counts as **not** in flight — that is the half of the rule a
  consumer reading `events.jsonl` alone cannot compute, since a dead leg stays
  open forever and such a loop would never end. The count comes from the same
  `runstatus` derivation the table prints, so the two cannot disagree. Nothing
  is added to the output, and without the flag the exit code is unchanged.

- **`runs list --show-skipped`** — names every run directory the listing had to
  skip, one line each, in the shared unreadable-run sentence that `runs show`
  and `runs watch` also speak. The classification behind both the summary's
  reason counts and this detail lives in `internal/runstatus`, so the four
  surfaces answer for the same directory with the same words instead of four
  different ones.

- **A guard over the user-facing documents, run by `make test`:** `go test
  ./internal/docsclaims/`. It **walks** the document set rather than listing it
  — every `*.md` at the repository root and every `*.md` under `docs/` and
  `plugin/` — so a document that lands tomorrow is scanned tomorrow, and the
  roots it must reach are asserted present rather than used to pick what gets
  read. What it fails on is narrow: the two absolutes ADR 0032 falsified, stated
  anywhere with nothing conditioning them. Each failure carries the file, the
  line, the sentence and the code address that falsifies it
  (`internal/coordinator/coordinator.go:763-765`,
  `internal/runner/claude_protocol.go:55-56`), so it can be retraced instead of
  believed. It demands nothing of any document: a file that states neither claim
  is never a finding. It was watched failing before it was trusted — the
  pre-correction `docs/EXAMPLES.md` wording put back verbatim, the failure read,
  the file restored.

### Fixed

- **The planner now shares the assessor's bounded spawn retry.** #214 gave the
  assessor a retry for a CLI that never started, and scoped it deliberately:
  *"do not generalise the bound across the three coordinator call classes."*
  That scoping was right to demand evidence and wrong to assume there would be
  none — the same npm-replaced-binary failure killed a **planning** call the next
  day, taking a whole lane with it before any node ran:

  ```
  planner run: claude run: spawn failed: exec: "claude": executable file not found in $PATH
  cycle 1: incomplete — its planning was refused after spending $0.0000
  ```

  Two occurrences in two call classes is evidence, so the planner shares it. The
  **chat router still does not**, and that is also deliberate: a router call is
  interactive, and a human watching it can simply ask again.

  Nothing else changed. A refused plan, a non-zero exit, a timeout and a
  cancelled context still stop on the first answer — retrying those is
  re-rolling a verdict until the loop likes one.

### Documented

- **ADR 0036 — cross-run session reuse is rejected: a resumed session is not a
  reused node**
  ([`docs/adr/0036-cross-run-session-reuse-is-rejected.md`](docs/adr/0036-cross-run-session-reuse-is-rejected.md),
  superseding [ADR 0008](docs/adr/0008-cross-run-session-reuse-is-deferred.md),
  which recommended *defer*). A node may not `--resume` a session created by a
  previous run, and the ground is not the substrate ADR 0008 was waiting on. The
  proposal lands on none of the four identity items this product judges by: in
  this repo *"node 재사용"* has a settled referent — reusing a node's
  **definition**, which is what a fragment is (ADR 0013, extended by 0027 and
  0029) — and a transcript is not a definition, so two things containing the word
  *reuse* are not the same item. That is dispositive on its own; the cost is
  priced anyway. It converts `NodeRecord.SessionID`
  (`internal/runstate/runstate.go:166`), documented as the one datum resume
  cannot recompute, into a **reference** whose target sits in a directory this
  snapshot does not own — a third fact none of the six surfaces sharing ADR
  0015's rule (`internal/runstatus/runstatus.go:13-16`) gathers, and one that
  rule has no arm for, because *"the referenced session is dead"* has no
  affirmative reading the way a free lock does. When the target is gone there
  are exactly three answers — fail the node on housekeeping elsewhere, start
  cold and quietly lie, or probe foreign directories from inside graph
  validation — and each is independently disqualifying. §5 names six ways to
  falsify that, starting with the identity list itself. **Rejected. No behaviour
  changed, no graph key, no `state.json` field, no flag, no new exec seam; and
  `handoff: session`'s exactly-one-session-parent rule is untouched.**
- **Every rule in the batch-lane idiom now ends in a disposition: the check
  that enforces it, named, or one sentence saying why it is judgement**
  ([`graphs/backlog-batch.yaml`](graphs/backlog-batch.yaml)). The header stated
  seven hard-won rules and left a reader to guess which of them anything
  enforced — a rule with a test behind it read exactly like one no code has
  ever looked at.

  Three rules are mechanically checked, all three as tests over `graphs/` in
  `internal/graph/shipped_graphs_test.go`, so a violation fails THIS repo's
  build rather than warning at a user's own graph:
  `TestIndependentLanesFailIndependently` (rule 5 — two or more weakly
  connected components in the resolved graph must come with
  `on_fail: continue`), `TestASessionGateCitesTheColdSafeFragment` (rule 3 — a
  node that resumes a session and retries must have spliced `e2e-verify`, where
  the cold-safe wording exists once), and
  `TestAGatingReviewCarriesItsRecoveryArc`, extended to rule 6's second half:
  it already refused a narrowed review check with no `feedback:` arc, and now
  equally refuses an arc on a node whose check still accepts `FINDINGS:` — an
  arc the failing verdict can never reach. Rule 3's risky shape keeps its
  existing advisory warning from `handoff.LintSessions`; the test guards only
  what the warning cannot, that the wording has not been copied out by hand.

  Rules 2, 4 and 7 stay prose, each saying why in the header: rule 2 would have
  to read prompt prose for an instruction, the predicate family this repo
  measured and rejected at 110 noise in 114 hits
  ([`docs/measurements/0213-tool-grant-predicate.md`](docs/measurements/0213-tool-grant-predicate.md));
  rule 4's subject is a lane's diff, which does not exist when a graph is
  loaded; and rule 7 asks whether a repeat is a shape or a difference in a key,
  which is the judgement it exists to provoke.

  Rule 1 — "lanes must not share files" — stays prose too, and was measured
  before it was written off, in
  [`docs/measurements/0034-lane-file-ownership-predicate.md`](docs/measurements/0034-lane-file-ownership-predicate.md).
  Over 45 graphs and 216 resolved nodes, only one graph can fire the predicate
  at all (a planned graph may not declare a `worktree:`), and the lexical form
  produced **1 hit, of which the hand-check made 1 noise** — both lanes cite
  `CONTRIBUTING.md` as the address of the commit-trailer convention and neither
  edits it. Verdict: DO-NOT-SHIP. The command is the address for those numbers:

  ```sh
  go run docs/measurements/0034-lane-file-ownership-predicate.go
  ```

  What survives of rule 1 reads no paths at all and is a test:
  `TestAWorktreeGraphLeavesNoNodeOutsideALane` refuses a graph that declares
  lanes and leaves some node without one, since that node runs in the user's
  own tree and so shares files with every lane at once.

  No new `lint` sweep and no new load error — a new warning owes a measured
  noise rate, and the corpus that could measure one is n=1 across everything
  this repo ships. The header also settles the fragment question so it is not
  reopened: the lane shape is already a fragment,
  [`graphs/fragments/gated-lane.yaml`](graphs/fragments/gated-lane.yaml), and
  no second lane fragment is coming. Nothing in the graph body changed — the
  header is comments, and `e8f0c39` left
  [`internal/graph/testdata/golden/backlog-batch.resolved.json`](internal/graph/testdata/golden/backlog-batch.resolved.json)
  untouched, which `TestShippedTemplateGoldens_ResolvedGraphsMatchFixtures`
  would not have allowed had a node, edge or declaration moved. What the Codex
  runtime owes each of the eight shipped graphs — its verdict and its
  budget-warning count — is pinned by `shippedGraphsUnderCodex` in
  [`internal/runner/shipped_graphs_runtime_test.go`](internal/runner/shipped_graphs_runtime_test.go),
  which `make test` enforces and which fails if `graphs/` gains a template with
  no row. The wider `lint` output adds the handoff advisory sweeps on top of
  that and has no committed baseline, so this entry no longer claims it was
  unchanged under both runtimes (#241).
- **ADR 0033 — the run, not the node, is the unit of engine-run evidence, and
  ADR 0030 is deliberately not extended one level down**
  ([`docs/adr/0033-the-run-is-the-unit-of-evidence-not-the-node.md`](docs/adr/0033-the-run-is-the-unit-of-evidence-not-the-node.md),
  answering [#218](https://github.com/jitokim/oh-my-graph/issues/218)). A
  planned node cannot carry its own `success_check.verify` and never will —
  `validatePlannedNodeVerify` refuses a planner-authored one — and no supplier
  for a per-node command keeps that reply untrusted: an operator cannot type a
  mapping keyed on ids the planner has not invented yet, and the one command
  they *can* type before the plan exists would measure the same thing at every
  node instead of each node's own work. So `--verify-cmd` stays a per-run
  command attached to a run's sinks, the deliverable is documentation, and §7
  names the coverage census that would overturn it. **Proposed. No behaviour
  changed, no flag, no schema field, no new exec seam.**

  - That deliverable is now written where a reader meets the gap, not only in
    the ADR: the `--verify-cmd` example in [`README.md`](README.md) gains the
    complement of its positive half — evidence is established per RUN, so a
    planned non-sink node carries no engine-run verify and its `PASS` is the
    subprocess exit status and its own sentence — and the passage in
    [`DESIGN.md`](DESIGN.md) that explains `validatePlannedNodeVerify`'s
    refusal now says what that refusal costs in coverage. Both name the same
    route rather than warning without one: `run`, on a hand-written graph, with
    your own `verify:` on whichever nodes you mean.
- **Five documentation sentences that v0.11.0 made false**, each corrected
  against the code rather than against the surrounding prose. `docs/EXAMPLES.md`
  told a reader whose `auto` run depended on an MCP server that it "will stop
  working", full stop, when `--accept-loaded-user-config` is exactly the door out
  of that (`internal/coordinator/coordinator.go:763-766` sets `StrictMCPConfig`
  false, and `internal/runner/claude_protocol.go:55-56` then emits no flag).
  `docs/LIMITATIONS.md` said no tagged build carried that flag — `git grep
  accept-loaded-user-config v0.11.0 -- cmd/oh-my-graph/flags.go` finds it at
  `:166` inside the tag — and stamped its gaps "as of v0.10.0" in three places
  while `cmd/oh-my-graph/version.go:9` reads `0.11.0`. The clause that survived
  the deletion is the true half: a run that types nothing is byte-for-byte the
  run that shipped in v0.10.0.
- **`graphs/backlog-batch.yaml`'s header diagrammed four nodes the graph no
  longer has, and its rule 1 advised an edit that will not load.** ADR 0029
  folded lane A into a single `use: gated-lane` node, and commit `d232ce4`
  deleted `dev-a`/`e2e-a`/`review-a`/`pr-a` — but that commit's diff on this
  file begins at `@@ -45,15 +45,24 @@`, so it never reached the header. The
  runtime ids are `lane-a/dev`, `lane-a/e2e`, `lane-a/review`, `lane-a/pr`, as
  the file's own body comment already said (`graphs/backlog-batch.yaml:88`) and
  as loading it prints:

  ```sh
  go run ./cmd/oh-my-graph run graphs/backlog-batch.yaml --dry-run \
      --input repo=/tmp --input checks_command="make local" \
      --input task_a=x --input task_b=y
  # Graph "backlog-batch" (8 nodes): lane-a/dev, lane-a/e2e, lane-a/review,
  #   lane-a/pr, dev-b, e2e-b, review-b, pr-b
  ```

  The second line was worse than stale. Rule 1 offered "make dev-b depend on
  `pr-a`" as the way to serialize two overlapping tasks, and `depends_on:
  [pr-a]` is a load error — `depends_on unknown node`,
  `internal/graph/validate.go:454` — so a reader who took the advice got a
  graph that would not run. It now names `lane-a/pr`
  (`graphs/backlog-batch.yaml:16`). `init` emits this file and users copy it,
  which is why a stale comment here is a stale instruction to a stranger.

  Comments only: no node, prompt, or key changed, the graph still validates at
  8 nodes, and no verdict clause moved, so the qualifier sweep's counts are
  untouched. The remaining thirteen shipped graphs and fragments were audited
  against v0.11.0 in the same pass and left alone — none of them names `auto`,
  so neither `--accept-loaded-user-config` nor anything else new in v0.11.0
  reaches them.

## [v0.11.0] - 2026-08-21

**Minor because two things you may now type were errors before**, and one thing
the engine does on its own changed. `auto` gains `--accept-loaded-user-config`,
and `serve` answers a question it used to shrug at. Compared by name against
v0.10.0: the eleven subcommands are unchanged, so nothing new was *invented* —
what changed is what the existing ones accept and what they tell you.

The headline is **the operator's opt-in** (ADR 0032). A planned node has been
isolated from your own configuration since the auto ceiling was built, and an
external review put the cost plainly: Codex `auto` nodes drop user settings,
AGENTS files and MCP servers, so they do not inherit what you configured. That
reading was correct. The answer is not to weaken the ceiling but to notice that
the workaround people already had — plan, then hand-run the saved plan — drops
*all five layers*, so refusing to build a narrow door was routing everyone
through a wider one.

Two engine behaviours were repaired by measuring them first, and both
measurements are committed so the numbers can be recomputed rather than
re-argued: the `changelog` guard was checking something other than what it
printed, and the goal loop was discarding a finished cycle when the model CLI
was replaced mid-run.

### Changed

- **`auto` now REFUSES TO START in a directory where a build system is
  detected, unless you pass `--verify-cmd 'CMD'` or the new
  `--accept-no-build-evidence`** (ADR 0030). An invocation that ran yesterday can
  exit **3** today. Say plainly what changed: previously such a run printed a
  notice — *"No build verification configured … Nothing in this run will compile
  or test your code"* — and then ran anyway. Now it stops, on stdout, before the
  planner call, naming the marker it found (`gradlew`, `package.json`, …), a
  suggested command, and both exits. Nothing is spent by a refusal.

  Why a gate rather than a louder notice: a planned node cannot carry
  `success_check.verify` (the planner's reply is untrusted input) and cannot
  declare a build tool, so **without `--verify-cmd` an auto run has, by
  construction, no engine-run evidence at all** — the only terminal predicate
  left is `result_matches` on a node's own reply, and that node wrote the reply.
  #119 is what that costs: a verify node holding `Bash(git *)` checked that a
  branch existed, replied `PASS` in 17 seconds after the node before it spent
  $11, and the real build then failed on a compile error. Of this machine's 8
  `auto` runs, 1 carried engine-run verification
  (`docs/measurements/0030-auto-runs-carry-no-build-evidence.md`).

  **Exit code 3 is new** and is deliberately not 1: a script must be able to tell
  "add a flag" from "the build failed". 1 (failed run) and 2 (paused run) keep
  their meanings exactly.

  **A directory with no build signal is not gated** and prints exactly the notice
  it always did — there is nothing there for an evidence command to be evidence
  about.

  **`run`, `resume`, `lint`, `serve`, `watch`, `show` and every shipped graph are
  untouched**, including every already-paused run: the gate is launch-time and
  `auto`-only. `chat` asks the question and never refuses (it registers no
  verification flag a refusal could name), stating the absence on the plan screen
  its `[y/N]` gates.

  The shipped quickstart in `README.md`/`README.ko.md`/`docs/EXAMPLES.md` now
  passes `--accept-no-build-evidence`, because "lint this repo and summarize the
  findings" genuinely has nothing to build — and the implementation-shaped
  examples now pass `--verify-cmd`, because they do.

### Added

- **ADR 0031 — "An unbounded loop is a bounded loop and a clock"**, Proposed.
  No behaviour changes; nothing in it is implemented. It designs the supervisor
  the operator currently *is*: a leg that runs revolutions of a graph, bounded
  up front, whose only autonomous recovery is waiting out a subscription limit
  window. Three things it records are measurable facts about today's engine
  rather than proposals — a gate pause and a session-limit pause both exit 2
  and are told apart only by a **missing** `gate.paused_at`, which is the
  absence-satisfiable assertion CONTRIBUTING.md forbids; nothing resumes a
  limited run, because the CLI's reset hint is prose and ADR 0009 rightly
  refuses to parse it; and `budget_usd` cannot see into a run a node spawns.
  The decisions worth arguing with are that the supervisor **may wait and may
  retry, but may never approve a gate**, and that a limit window is waited out
  by *polling rather than scheduling* — do not build a clock on top of prose.

- **`--accept-no-build-evidence` on `auto`**, the one exit from the refusal
  above. It is not a verification switch — nothing is skipped, because nothing
  was going to run — and its name is what the operator states: *this run carries
  no build evidence*. Passing it together with `--verify-cmd` is a contradiction
  and is refused at parse. Where no build signal is detected it is accepted and
  inert, so a script that always passes it keeps working.
- **`build_evidence` in `state.json`** — an additive optional block, schema
  stays 3, written on every auto-mode launch: `answer` (`attached`, `declared`,
  `disclosed` or `none-detected`), `declared_by` (the exact spelling the human
  typed), and `signals` (the marker filenames detected — never a command). So a
  reader of a finished run learns whether an absence was a *choice* or an
  accident, and the firing rate is countable rather than remembered. The plan
  screen states the same thing beside the topology: it now says either what the
  engine will run at each sink, or that it will run nothing, and never neither.
  The block **survives a `resume`**: a paused run that is finished by a later leg
  keeps the answer its launch gave, so pausing does not turn a declared absence
  back into an indistinguishable one. Reading it back is `cat state.json` for
  now — `show`, `runs` and the dashboard do not surface it yet.

- **`--accept-loaded-user-config` on `auto`** — a planned node may carry YOUR
  CLI configuration, if you say so at launch (ADR 0032). Off by default and
  **runtime-neutral**: the ceiling isolates settings for Claude and Codex
  alike, and a Codex-only escape hatch would have claimed, without arguing it,
  that the Claude ceiling is worth more. It drops two of the five ceiling
  layers for the whole run — layer 1 (`--setting-sources ""` on Claude;
  `--ignore-user-config`, `--ignore-rules` and the two `--config` settings on
  Codex) and layer 4 (`--strict-mcp-config`) — so your user/project/local
  settings, your `~/.codex/config.toml`, your repository's rules and
  `AGENTS.md` files, and with them your `CLAUDE.md`, your hooks and your MCP
  servers all load into planned nodes. Layers 2, 3 and 5 do not move: each
  node's `--allowedTools`, its `--tools` set and its `--disallowedTools` still
  bind. Layer 4 moves with layer 1 on purpose — whether `--strict-mcp-config`
  closes MCP has never been measured (E5), so leaving it on would have made
  *"your MCP servers load"* a claim nobody had checked.

  **It is a statement, not a switch**, which is what `accept` spells. The bill
  is printed with the plan, in the slot that says either the isolated sentence
  or this one and never both: on Claude your standing permission grants load
  with your settings, so a node's declared `Bash(git *)` is a declaration
  again and not a limit. Agent mapping and skill activation are forced off for
  the run — inside the coordinator option rather than at the call site, so no
  later composition can reopen it — because both rest on layer 1 being `""`:
  with it gone, a same-named `SKILL.md` in the repository under work beat the
  staged copy **3 of 3**. Your CLI discovers your own agents and skills
  natively instead, which is what a hand-written `run` node always did.

  Why a flag when a wider door already existed: `auto --plan-only` then
  `oh-my-graph run plans/<id>/graph.json` has always carried your
  configuration — and it drops **all five** layers and puts the goal loop out
  of reach, since nobody can hand-carry cycle *k*'s assessment into cycle
  *k+1*. That path is not deprecated. This is the narrower one, and it says
  what it costs.

  **A run that does not type it is byte-for-byte the run that shipped in
  v0.10.0** — same argv, same screens, same `state.json`. `run` is untouched,
  `chat` cannot reach it, and `resume` registers no such flag: a resumed leg
  inherits the choice from the snapshot's policy map (inside a non-empty
  `ToolPolicies`, an absent `setting_sources` is unambiguous) and reprints the
  disclosure before the banner, because a resumed leg's own flags may only
  de-escalate. Enterprise and managed settings are unioned on top of the
  source list and cannot be widened by this flag. ADR 0032 stays **Proposed**:
  the measurement that would confirm layers 3 and 5 still bind under restored
  settings (§8) does not exist yet, so that half is a projection.

- **Both `serve` surfaces state their build in the page head, as `<meta>` tags a
  script can read** (#204). The footer has named the build since v0.5.2, but
  only for a reader: a stale server renders a stale label, so settling "is this
  the build I just made" meant scraping prose out of a page's body. The head now
  carries the same three facts, beside the gate token already rendered there:

  ```console
  $ curl -s http://127.0.0.1:8642/ | grep omg-
  <meta name="omg-token" content="…">
  <meta name="omg-version" content="0.10.0">
  <meta name="omg-revision" content="56e64fb-dirty">
  <meta name="omg-built-at" content="2026-08-20T00:53:55&#43;09:00">
  ```

  Three fields because the version alone cannot tell two builds of one tag
  apart, which is why the footer's label carries a revision and a build time at
  all. `omg-version` is the exact token `oh-my-graph version` prints after the
  program name, so the comparison is a string equality; `omg-built-at` is the
  running executable's mtime in RFC3339, stat'd once per process like the label
  it shares that stat with (the `+` reads escaped in raw HTML, as `&#43;`, and
  un-escaped through any HTML parser or the DOM). All three tags are always
  emitted: empty content means unknown — no VCS stamp, or an executable that
  could not be stat'd — while the tag missing entirely means a server older
  than this change.

  The dashboard hands its build whole to every run view mounted under it, so `/`
  and `/run/<id>/` cannot disagree about which process is answering. Disclosure
  only: no new route, no new handler, nothing the page can act on.

### Fixed

- **A `serve` that cannot take its port now names who is holding it** (#204). The
  bind error said the port was taken and stopped there, leaving the one question
  the reader actually has unanswered — taken BY WHAT — and this repo has already
  paid for that once: a long-lived `serve` holding 8642 while the binary is
  rebuilt underneath it reads, from the browser, exactly like the new build
  misbehaving. On the bind-failure path **only**, the port that just refused the
  bind is now asked over loopback HTTP who holds it, and the answer is read off
  the same `omg-version` / `omg-revision` / `omg-built-at` tags the entry above
  added — the machine-readable half of the identity the page already states,
  deliberately the same channel rather than a second one that could disagree with
  the page it is diagnosing. **A successful bind makes no request at all**, so the
  serving path is exactly what it was.

  Three answers, and the third is the sentence the error has always carried,
  byte for byte:

  ```console
  # (a) another oh-my-graph, a DIFFERENT build — both builds named
  $ oh-my-graph serve --port 8654
  … bind: address already in use — 127.0.0.1:8654 is held by another
  `oh-my-graph serve`, and it is an older build than the binary you just ran: the
  server answering there is v0.9.1 (c40cb5c-dirty, built 2026-08-01 14:02), this
  binary is v0.10.0 (9590682, built 2026-08-20 09:12). What you see at
  http://127.0.0.1:8654/ is that older build, not the code you just built;
  nothing here stops it. To serve this build beside it, run `oh-my-graph serve
  --port 8655`.

  # (b) another oh-my-graph, the SAME build
  … bind: address already in use — 127.0.0.1:8654 is already held by another
  `oh-my-graph serve` running this same build, v0.10.0 (9590682, built 2026-08-20
  09:12): you already have one running, and it is answering at
  http://127.0.0.1:8654/. To serve a second one beside it, run `oh-my-graph serve
  --port 8655`.

  # (c) a foreign server, a serve older than the tags, or no answer at all
  … bind: address already in use (if the port is taken, pick another with --port)
  ```

  `an older` becomes `a newer` or `a different` — and the second mention agrees
  with it — whenever the two `omg-built-at` atoms order the other way or cannot be
  ordered at all: printing "older" at a holder that is in fact newer would be a
  confident wrong answer about the exact thing the reader came here to learn.

  What it deliberately is **not** is `lsof -i :8642` and a pid. Exactly four
  objects in this repo may spawn a process (ADR 0002/0005/0006, asserted by
  import in `internal/invariants`) and a diagnostic is not worth a fifth; an HTTP
  GET to loopback spawns nothing and answers the better question anyway — not
  which process, but which BUILD. So every message reports, names a command you
  can run, and stops there: nothing kills, replaces, or offers to.

  The probe is bounded and narrow. It addresses `127.0.0.1:<port>` and nothing
  else, follows no redirect at all (whatever answers the port must not get to
  choose the next host this process talks to), reads at most 64 KiB, and gives up
  after **2 seconds** — a bound on the whole probe, connect through body read, so
  a holder that accepts the connection and never answers costs a bind error two
  seconds rather than hanging the command that was already failing. Port 0 is
  never probed (there is no fixed port a holder could be holding), and a caller
  that states no build of its own — the embedded live view — degrades to the
  `--port` sentence rather than guessing "older" or "the same".

  **The holder's answer is treated as untrusted input**, because it is: whatever
  holds that port need not be ours, and its three atoms are rendered into an
  error a terminal interprets. An atom carrying a control byte, or longer than
  128 bytes, is not an identity this acts on — it classifies as "not an
  oh-my-graph" and falls back to the `--port` sentence. That rule is not
  hypothetical hardening: a holder answering
  `content="9.9.9\x1b[2J\rno other serve is running"` produced a message
  carrying the screen-clearing escape verbatim, which would have let it replace
  the diagnostic with the exact wrong impression this feature exists to prevent.
  Our own atoms are a semver, a short revision and an RFC3339 instant, so a real
  page loses nothing.
- **The `changelog` guard now checks the heading it names.** It asked only
  whether `CHANGELOG.md` appeared in the changed-file list, so a trailing space
  passed it, and so did an entry filed under an already-released heading — the
  two ways of touching the file that leave a reader with nothing. It named
  `## [Unreleased]` in its error text and never looked at it. The question is
  now answered by `scripts/changelog-entry-check.sh`, which requires a line the
  diff genuinely adds inside the Unreleased section: an added line that only
  restates a removed one is a reflow, not an entry. A release cut is exempt —
  it moves entries into a new `## [vX.Y.Z]` heading and leaves Unreleased empty
  by design, which the old shape of this check never had to think about.

  The script is a file rather than an inline workflow block so a contributor can
  run it before pushing. That is the actual repair: the previous guard was never
  falsifiable outside CI, and it had been wrong since it was written. Seven
  cases were run against it by hand, including the two it used to let through.

- **Documentation drift, swept across the seven user-facing documents against
  HEAD** — README.md, README.ko.md, DESIGN.md, SECURITY.md, CONTRIBUTING.md,
  docs/LIMITATIONS.md and docs/EXAMPLES.md. No behaviour changes; every edit
  removes or corrects a sentence the code contradicts, and where a claim had
  simply become false it was deleted rather than qualified.

  The ones a reader could have acted on: README's replay paragraph promised
  "the same tool ceiling" for a hand-written graph, which `run` does not build —
  its nodes run under the user's own settings, hooks and permissions, exactly as
  SECURITY.md's "`allowed_tools` is a declaration, not a sandbox" says — so a
  reader taking "ceiling" at this repo's own reserved value would skip the
  defence. SECURITY.md attributed the prompt-in-argv exposure to
  `internal/runner/claude.go`, a file that does not exist, and stated it for
  claude alone; `codex exec` carries the prompt positionally, so the process
  table exposes it under both runtimes. docs/EXAMPLES.md's `feedback:` recipe
  put `{{ feedback.review }}` in the declarer's own prompt — the one placement
  the quote lint skips — so copying it produced a loop that warns, and would be
  refused outright in a planned graph (ADR 0028); it also declared
  `result_matches` with no `exit_zero`, the warning that same file documents
  850 lines earlier. CONTRIBUTING.md's merge table omitted the `changelog` job
  that fails a PR adding no entry, and presented `stress` as an unconditional
  repeat when a paths filter can let it report green having repeated nothing.

  The rest are counts and listings the last two releases moved past: a fragment
  is no longer one node (ADR 0027) and may cite another (ADR 0029), so it may
  carry `use:` and — when it declares its own ids — a `feedback:` arc of its
  own; six shipped fragments declare a verdict rule, not four; `resume`
  registers `--no-skill-activation`; docs/LIMITATIONS.md's three "as of v0.8.0"
  stamps; and DESIGN.md's repo layout, whose ADR range stopped at 0020 and whose
  file lists were a directory listing behind.

## [v0.10.0] - 2026-08-19

**Minor because two things you may now type were errors before.** Compared by
name: the eleven subcommands are unchanged, `flags.go`'s seventeen long flags
are unchanged, and the fragment file's five keys are unchanged — so nothing new
was *invented*. What changed is where existing spellings are accepted:
`resume` now takes `--verify-cmd` and `--verify-timeout`, which it previously
rejected with `flag provided but not defined`; and a `use:` inside a fragment
file, previously a load error, now resolves.

The headline is **closure**: a fragment may cite a fragment, so a loop can
contain a loop, bounded by a citation chain and a depth of three files. ADR 0027
opened the unit; this closes it — a graph of loops is a loop.

Two of this release's entries exist because someone was stranded by them. #198
was found by the maintainer's own `auto --verify-cmd` run hitting a session
limit, and #200 by the same person reaching for `resume --help` at the moment it
mattered. Both are in the release that also changed how this project dogfoods:
**291 runs, 284 of them `run` and 7 `auto`** — the path the README leads with was
the path we exercised least, and that is where both bugs lived.

### Added

- **A node inside a fragment file may carry `use:`/`with:` — a fragment may
  cite a fragment** (ADR 0029). A loop can now hold a loop, and the shape a
  graph reuses no longer has to be the shape whose halves happen to be inline.
  Resolution became recursive descent through one code path used at every
  depth, so a nested `use:` is judged by exactly the rules a top-level one is:

  ```yaml
  # graphs/fragments/gated-lane.yaml — the shipped instance
  fragment: gated-lane
  exit: pr
  nodes:
    - { id: dev, prompt: "{{ with.task }}", … }     # inline: no shape to cite
    - { id: e2e,    use: e2e-verify,  depends_on: [dev] }
    - { id: review, use: review-style, depends_on: [e2e], feedback: { rerun: dev, max: 1 } }
    - { id: pr,     use: pr-publish,  depends_on: [review] }
  ```

  ```console
  $ oh-my-graph lint graphs/backlog-batch.yaml
  fragment: node "lane-a" spliced from "gated-lane" (…) — nodes: lane-a/dev, lane-a/e2e, lane-a/review, lane-a/pr — allowed_tools resolved from with: lane-a/dev: Read, Edit, Write, Bash(git *), Bash(go *), Bash(make *)
  fragment: node "lane-a/e2e" spliced from "e2e-verify" (…)
  fragment: node "lane-a/review" spliced from "review-style" (…) — node overrides: success_check
  fragment: node "lane-a/pr" spliced from "pr-publish" (…)
  ```

  The rules, each a decision the ADR argues rather than an implementation
  detail:

  - **A cycle is a repeat on the CURRENT citation chain** — a load error naming
    the cycle in order (`top → mid → back → top`), charged to the file whose
    `use:` line closes it, because that is the one a reader can delete. Chain
    membership, not a global visited set: a *diamond* — two loops citing one
    leaf, or one loop citing a leaf twice — is exactly what fragments are for
    and stays legal.
  - **The chain is bounded at 3 citation hops**, checked before the cited file
    is read, so a runaway arrives as a message rather than as a hang or a stack
    overflow. Hops are fragment FILES, not id segments: three multi-node hops
    mint a four-segment id, three single-node hops mint none, and an alias hop
    spends the budget anyway because what is bounded is how far the loader
    walks. The number is projected need (2) plus one level of headroom, and it
    is deliberately small enough to be *reachable* — a bound of 16 could never
    be shown to be wrong.
  - **Namespacing composes left-to-right by the same join** — `top` + `core` →
    `top/core`, then `+ make` → `top/core/make` — and decomposition stays
    unique because an atom cannot contain the delimiter. `nodeIDPattern`'s
    `(?:/segment)?` became `*`; it is a widening of the *backstop* only, and it
    needs no new authorship refusal, because each of the three existing ones
    tests for the PRESENCE of a `/` and never for how many.
  - **`exit:` is transitive**, so a loop whose exit is itself a loop still
    exposes exactly one value from outside: its transitive exit's artifact.
    `depends_on` inheritance chains the same way, one level at a time, and
    `cwd`/`worktree` propagate by value through every level.
  - **Parameter pass-through works, and falls out of the resolution order
    rather than being added to it.** Each level namespaces its own file's text,
    *then* substitutes its own bindings, *then* descends — so a value bound at
    any using site is never id-rewritten by any level, at any depth. That is
    ADR 0027's guarantee extended, not a hole in it.
  - **A nested `use:` name must be a literal.** `use: "{{ with.which }}"` is a
    load error: the chain, the cycle check and the bound are all decided before
    the cited file is read, so a citation whose target came from a binding would
    make which files a graph pulls behavior from depend on data.
  - **A single-node fragment may not cite a multi-node one** — its body splices
    *onto* the citing node and declares no id, so there is no namespace to mint
    `<id>/<internal>` in. Citing another single-node fragment is an alias and is
    fine — except that an alias may not write its own `prompt:`: it relays the
    cited fragment's behavior, and one that rewrites the prompt is claiming that
    fragment's name while replacing what it does. A single-node body cited from
    *inside* a fragment has its tokens namespaced against the citing fragment's
    declared ids, and a token naming an id that fragment does not declare is a
    load error charged to the citing site.
  - **A fragment file's own `use:` is judged against the file.** The literal-name
    rule, the `prompt:`-alongside-`use:` refusal above, and a dead `with:` (a
    binding with no `use:` to bind) are facts about the file, so all three are
    reported once, against it, naming the file the text is written in — never at
    splice time charged to whichever node happened to cite it.
  - **Lookup stays a pure function of the ENTRY file's path at every depth**, so
    a fragment that cites a fragment depends on a file its own author cannot
    ship with it. No manifest, no pre-flight check — what is owed instead is in
    the message: an error below depth 1 names **the chain**, so a reader who
    never wrote `e2e-verify` is told which fragment did, and that the citing
    `use:` is in a fragment file rather than in their graph.
  - **One disclosure line per resolution, parent line first.** A nested line's
    node id is the already-namespaced id of the node that cited the fragment, so
    the ids alone say the shape of the tree without opening a file. `Spliced`
    names only ids that exist in the resolved graph, so a parent line
    deliberately *undercounts* a subtree containing a nested loop — the lines
    below it are what answer "how big did this get". A resolution also carries
    its `Depth` (the chain length), because the id's slash count is a different
    quantity: a single-node hop mints no segment, so an alias chain two files
    deep is a nested resolution with no slash in its id at all.

  **No snapshot, feed or ledger change**, which was the ADR's load-bearing
  claim and its own falsification condition. `internal/runstate`,
  `internal/runfeed` and `internal/ledger` hold a node id as an opaque string,
  and `handoff.SanitizeNodeID` is injective at any depth for exactly the reason
  it was at one: `/` and `~` are both outside the atom charset, so `a/b/c →
  a~b~c.out` collides with nothing. The only edit outside the loader's own
  resolution path is one regex character. What moves outside is *output*: ids
  grow segments and one `use:` now yields several disclosure lines.

  What it does **not** claim: adoption. Nesting is a precondition for the
  conversion below, and nothing measured says it is what unblocks the operator
  lanes — see the retraction in the ADR entry further down. The falsification
  condition is now a test rather than a paragraph
  (`TestNestingHasAShippedAdopter`): if no shipped graph carries a chain of
  length 2, the build fails and the ADR says to reopen. It asks the resolution's
  `Depth` rather than counting slashes in its node id, so it measures the
  quantity it names.

- **ADR 0029 — a fragment may cite a fragment, bounded by a chain and a depth.**
  Opens the nesting non-goal ADR 0027 deferred, and settles what the deferral
  named as its price: cycle detection over *resolution* (a repeat on the
  current chain, not a global visit, so a diamond stays legal), a depth bound
  of 3 **citation hops** with the argument for the number (projected need 2,
  one level of headroom, deliberately falsifiable), and the composition rule
  for namespacing an already-namespaced id. It also settles what the first
  draft left open: the top-down resolution order and parameter pass-through,
  the lookup rule at depth (entry-file-relative, and the file dependency a
  citing fragment cannot declare), what the run's disclosure says about
  `Grants` and in what order, and what a single-node fragment's tokens mean
  when a multi-node fragment cites it. **Implemented in the same release** —
  see the two entries above.

  The ADR records that ADR 0027's registered falsification condition fired, and
  — after review — **retracts its own first explanation of why**. The 28
  operator lanes cite no `repair-round` because `repair-round.yaml` is not in
  the `fragments/` directory they resolve against, so `use: repair-round` is a
  load error for every one of them; those same lanes carry **28 `use:`
  citations across 17 files**, naming every fragment that *is* there. Neither
  "nesting is the blocker" nor "the tool grants are the blocker" is measured;
  the grant mismatch is real but untested, and the experiment that would settle
  it is one file copy. Numbers, definitions and an asserting script:
  `docs/measurements/0029-repair-round-was-never-in-reach-of-the-lanes.md`.

### Changed

- **`backlog-batch`'s lane A is one node citing a nested loop.** Four nodes
  (`dev-a`, `e2e-a`, `review-a`, `pr-a`) became one `use: gated-lane`, which
  splices `lane-a/dev`, `lane-a/e2e`, `lane-a/review`, `lane-a/pr` — the middle
  three by citing `e2e-verify`, `review-style` and `pr-publish` in turn. This is
  the adopter ADR 0029 requires rather than offers, and lane A was the *hardest*
  lane to convert precisely because three of its four nodes were already
  citations.

  The gate PAIR moved into the fragment together — a narrowed review
  `success_check` and a `feedback:` arc back to the implementer are one
  mechanism, and both now ride on an internal node citing a single-node
  fragment, where ADR 0027 already allows both keys. The two paragraphs
  explaining why each key is there moved with them. The implementer's tool grant
  became a substitution point, because a grant is the knob lanes vary most and a
  multi-node `use:` may declare wiring only; PR #197 made a grant arriving
  through a binding visible in the run log, which is what makes parameterizing
  it honest rather than hidden.

  **Lane B did not convert, and that is a finding rather than an omission.** It
  ADVISES where lane A gates, and the difference is the *presence* of two keys,
  which no substitution point can bind into or out of existence — so one
  fragment cannot serve both dispositions. The graph's header says so as rule 7.
  The shipped pair (`self-dev`, `dev-review-pr`) is not converted either: ADR
  0013's equivalence freeze is keyed on node id, the splice renames all four
  masked nodes, and no mask entry can express a break whose cause *is* the key.
  That evidence is one-time and impossible to reproduce, and a demonstration is
  not worth spending it.

  Blast radius grows a hop: an edit to `e2e-verify` now moves a node in
  `backlog-batch`, which never names it. The goldens under
  `internal/graph/testdata/golden/` still put that in a reviewer's diff — two
  files away from the file that changed.

### Fixed

- **A goal loop no longer throws away a finished cycle because the model CLI
  blinked** (#214). The assessor's subprocess failing to *start* was treated
  like any other assessor error: `auto` exited 1 and the cycle's verdict was
  discarded. The case that found it cost a run whose five nodes had already
  completed — an npm update replaced `claude` on `PATH` mid-run, and the spawn
  failed on a binary that had existed twenty minutes earlier and existed again
  a second later.

  A spawn failure is now retried, up to three attempts, 300ms apart — and
  **only** a spawn failure. `internal/runner.NodeSpawnError` gives that branch a
  type a caller can match on instead of a sentence it would have to parse; the
  distinction itself already existed there, it just had no name.

  Everything else is untouched on purpose: an unparseable reply, a non-zero
  exit, a timeout and a cancelled context all still stop the loop on the first
  answer. Retrying those would be re-rolling a verdict until the loop liked
  one, which is the quiet-spend behaviour ADR 0011 exists to forbid. The test
  that pins it scripts a second, succeeding reply and asserts the assessor was
  launched **exactly once** anyway.

- **A subcommand's positional run-id slot no longer swallows a flag** (#200).
  `resume --help` read `--help` as the run id and reported a run that does not
  exist, and every sibling that takes a positional before its flags did the
  same: `run`, `auto`, `lint`, `init`, `runs`, `show`, `watch` and `serve`. The
  worst of them had a filesystem effect — `init --help` created a directory
  named `--help`. One shared rule now decides slot 0 for all nine, resting on a
  fact the CLI already guaranteed and a test now pins: a minted run id never
  begins with a dash, so a dash there can never be a value. `-h`/`-help`/
  `--help` in the slot prints that subcommand's usage — the same `usageLines`
  synopsis the existing usage guards pin, plus its flag descriptions where it
  has a FlagSet — on stdout, exit 0, because help is not a failure; any other
  flag there is a named flag error rather than a value. Nothing else moved: a
  valid run id, graph path, goal or directory takes the identical path, no flag
  was registered or removed, and the error and exit code for a missing or
  unknown dash-free run id are unchanged. `runs` intercepts only the help token,
  so `runs --purge` keeps its own `unknown subcommand "--purge" (want list)`.
  Two neighbouring slots are untouched, each answering differently: help typed
  AFTER the positional (`resume <id> --help`) still gets the flag package's own
  defaults on stderr, exit 1, and top-level `oh-my-graph --help` — which never
  reaches a FlagSet, there being none before the subcommand — still answers
  `unknown command "--help"` on stderr, exit 1. Both need their own fix.

- **`resume` learns `--verify-cmd` / `--verify-timeout`, so a run that paused on
  a session limit can actually be resumed** (#198, ADR 0016 §4 amended). A run
  started with `auto "<goal>" --verify-cmd '…'` and paused on a session limit
  could not be continued at all, and the tool said otherwise:

  ```console
  $ oh-my-graph resume <id> --retry-failed
  … the saved graph carries success_check.verify on node(s) report, which auto
  mode never accepts from a run directory; RE-SUPPLY IT WITH --verify-cmd …

  $ oh-my-graph resume <id> --retry-failed --verify-cmd '…'
  flag provided but not defined: -verify-cmd
  ```

  The refusal itself is the design — a resumed leg takes no engine-run shell
  from a run directory, since a planned node holds bare `Write`/`Edit` and could
  write one there — but its remedy named a flag only `auto` registered. ADR 0016
  §4 recorded that gap as a debt ("the flag lane owes `resume` the same two
  flags"), not as an exclusion, so this ships the half that was owed.

  What that cost was worth naming: ADR 0009's claim is that a session limit is a
  **pause**, with the work banked for a later leg. For any auto run following ADR
  0016's own advice that promise was not kept, and the user learned it only after
  following an instruction that could not work.

  `resume` now takes the same pair `auto` does, and the ceiling is unchanged by
  construction rather than by intention: the same `VerifyCommand` value object
  (one blank-command refusal, one 10-minute ceiling, pinned by a test that parses
  the same flags through both subcommands and requires identical refusals), the
  same trusted-code attachment at the same sinks after the same command
  validation and the same graph re-parse, the
  same run-wide serialization, the same engine-judged exit code, and no node
  granted anything. There is deliberately **no path only `resume` has**: `run`
  has no `--verify-cmd`, so `resume --verify-cmd` against a hand-written
  snapshot is an error rather than an attachment. A resume that supplies nothing
  while the snapshot carried a verification is still refused — with a message
  that now names a flag the command accepts, checked by a test against `resume`'s
  own FlagSet. Pause hints for such a run print the pair back with the command in
  it — POSIX-quoted, and carrying `--verify-timeout` whenever the bound is not
  the default — so the copy-pasteable resume ADR 0009 promises stays
  copy-pasteable, and pasting it runs what it says.

### Added

- **The splice disclosure names a tool grant that was assembled across two
  files** (#196, ADR 0013 amended). `FragmentResolution`'s own doc comment
  states the principle — "a hollowed-out `success_check` or a widened
  `allowed_tools` is announced at every run, not only visible to whoever reads
  the file" — and names two shapes: a key the using node overrides, and (ADR
  0027) the ids a multi-node splice minted. A third escaped both. A fragment
  may declare a substitution point inside its own grant:

  ```yaml
  # fragments/tools.yaml
  substitutions: [extra]
  node:
    allowed_tools: [Read, "{{ with.extra }}"]
  ```

  ```yaml
  - { id: x, use: tools, with: { extra: "Bash(go *)" } }
  ```

  This loads clean today and the token really is substituted. It is not an
  override — the citing node declares only wiring, exactly as the design
  requires — so the override list was empty and nothing was announced. The
  fragment file showed a slot, the citing graph showed a value, and the run log
  showed neither: the one grant that needed two files to read was the one no run
  could show.

  The line now carries the resolved grant, in both fragment forms:

  ```text
  fragment: node "x" spliced from "tools" (graphs/fragments/tools.yaml) — a parameterized gate — allowed_tools resolved from with: Read, Bash(go *)
  fragment: node "x" spliced from "lanes" (graphs/fragments/lanes.yaml) — two lanes — nodes: x/build, x/review — allowed_tools resolved from with: x/build: Read, Bash(go *)
  ```

  The multi-node form qualifies each grant by its minted id, because "which of
  the five" is the question there; a splice that parameterized SEVERAL nodes'
  grants gives each its own indented line instead, because inline they would
  nest `,` inside `;` and the boundary between two nodes' grants would be the
  weaker separator of the two:

  ```text
  fragment: node "x" spliced from "lanes" (graphs/fragments/lanes.yaml) — two lanes — nodes: x/build, x/review
    allowed_tools resolved from with:
      x/build: Read, Bash(go *)
      x/review: Read, Write
  ```

  What the line names is what the node runs with, down to the empty cases,
  where YAML's null and its empty string part company: an element bound null is
  dropped by the decode and so is dropped from the line, an element bound to
  `""` is kept by both, and a whole grant bound null prints `(none)` — the node
  has no grant. Read as text those look identical, and announcing one as the
  other is the drift this clause exists to prevent.

  Two bounds keep it readable. It fires only
  when substitution CONTRIBUTED to the field — a grant written verbatim in the
  fragment is already readable in one file, and a line per grant per spliced
  node is one nobody reads (the failure the Codex disclosure work documented:
  one line per difference and no more). And the judgment is a before/after
  comparison of that one field, never a scan of the fragment source for `{{`: a
  token can arrive through a nested structure, and a whole-list binding
  (`allowed_tools: "{{ with.grant }}"`) replaces the field's type as well as its
  text, so a source scan would drift from what substitution actually did.

  **Disclosure only — nothing that loaded before now refuses.** The two other
  options the issue recorded (refuse a `with:` token inside `allowed_tools`;
  amend the comment to claim less) were both declined. A grant the citing node
  *overrides* keeps being announced as the override it is and adds no second
  clause: the substituted one was discarded by the overlay, so naming it would
  name a grant no node runs with.

- **`lint` / `run --dry-run` warn when a feedback loop's repair node never
  quotes the feedback** (ADR 0028). `feedback: { rerun: R }` and
  `{{ feedback.<declarer> }}` are two halves of one mechanism, and until now
  either half loaded clean alone: the arc's topology is validated, a token that
  IS written is validated, the arc's aim is swept for — nothing asked whether
  both halves are present. Run `20260816-163759.091162000-1` is what that costs.
  A two-node loop declared its arc correctly, its build prompt said "if a
  FEEDBACK section appears below, write alpha", and no token existed to put one
  there. The engine wrote the payload, re-ran the build, got identical output,
  and the check failed identically. Twice the money, one round's worth of
  information, ledger reading `feedback round 1/1`, and `lint` silent.

  `handoff.LintFeedbackQuoting` is the sixth advisory sweep in that package,
  wired into the one `warnAdvisories` helper `lint` and `run --dry-run` share.
  The rule: for every node `D` declaring `feedback: { rerun: R }`, if no node in
  the loop body other than `D` itself quotes `{{ feedback.D }}` in its **prompt**,
  warn — on `R`, naming `D`, because `R`'s prompt is where the missing line
  goes. A middle body node counts (`build → refine → check` quoted at `refine`
  really does repair); the declarer's own quote does not (it is the judge, so
  its re-run repairs nothing). Only prompts are read: a payload on a verify
  command line is the fifth sweep's finding, and one in a `cwd` is a path.
  Matching uses the runtime's own placeholder pattern, so the sweep holds after
  fragment splicing — the specimen's real token was
  `{{ feedback.qa-a/check }}`, a namespaced id the loader wrote — and both
  shapes are tested. Advisory for a hand-written graph, never a load error: an
  absent token has one legitimate reading (a loop that repairs from the
  repository rather than from the reply), where the misplaced token ADR 0010
  made an error has none.

- **Auto mode refuses a planned feedback arc nothing in its loop body quotes**
  (ADR 0028 §5). The planner is *asked* for both halves in one prompt sentence —
  declare the arc on the reviewing node, and have the implementing node's prompt
  read `{{ feedback.<reviewing-node-id> }}` — and until now only the arc half was
  machine-checked (`coordinator.validatePlannedNodes` constrains a planned
  `feedback:`; it never refused one). So the blind loop's worst instance, the one
  with no author to read a warning, was the case left uncovered.
  `coordinator.validatePlannedFeedbackQuoting` escalates the sweep to a plan
  refusal the same way `validatePlannedFeedbackReach` escalates
  `graph.LintFeedbackReach`, reading the same predicate rather than re-deciding
  it. A refused plan buys one corrected re-plan carrying the refusal's text, and
  the correction — one placeholder, empty on the first pass — is harmless even
  when the refusal is wrong, which is why this one needs no
  only-when-actionable weakening.

  **It was measured before it shipped, and it has a control.** Over the shipped
  `graphs/*.yaml` (8 graphs, 2 declarers), a 26-lane operator corpus (2
  declarers) and 288 local run snapshots deduplicated to 201 distinct resolved
  graphs (11 declarers): **3 hits, all 3 real, 0 noise** — with the caveat
  attached to the number rather than to a later paragraph: the 3 are the three
  *lanes* of one specimen graph in one run, so the precision evidence is one
  distinct defective graph, not three independent ones. The same corpus holds
  that graph's repair, three minutes later, and the sweep is correctly silent on
  it. Of the 11 run-corpus declarers, **3 were planner-authored** (auto mode's `graph.json`)
  and all 3 quoted the payload correctly — the escalation above guards a shape
  the planner *can* write, not one it has been measured getting wrong. No shipped
  graph fires; nothing in `graphs/` needed fixing, and a test now walks
  `graphs/*.yaml` so that stays true. Full method, every number asserted rather
  than reported:
  [docs/measurements/0028-feedback-quote-corpus.md](docs/measurements/0028-feedback-quote-corpus.md).

  No runtime behaviour changed: feedback's semantics, payload file, round
  accounting and exit codes are untouched. The auto-mode refusal changes what
  `auto` accepts as a plan, not how a graph runs — and note the reach of the
  advisory half: `lint` and `run --dry-run` print it, a plain `run` does not, so
  an operator who does not lint first still pays for a blind loop.

### Fixed

- **`run --dry-run` prints the fragment disclosure at all.** It shared the
  advisory channel with `lint` and `run` but never called
  `printFragmentResolutions`, so the one command a reader uses to check what a
  graph WILL do before paying for it was the one that did not say which
  fragments it spliced, from which files, or with which overrides. Same defect
  class as #185's half-wired warning, and the reason the grant clause above is
  tested at all three call sites rather than at the one that happened to be
  found.

- **A repair prompt no longer loses whole refusals to a silent cut.** Auto mode
  hands a refused plan's refusals back to one corrected planner call, quoted into
  a fenced section bounded by `maxIssuesInPrompt`. That bound was applied by
  head-only truncation of the joined list, which on an over-long list left the
  last refusal it kept ending mid-sentence and dropped every later one with no
  trace — so the planner answered a prompt that never stated part of the fault,
  the corrected reply re-committed it, and the plan the user paid for was gone.
  The list is now packed in WHOLE refusals with the dropped count stated in the
  prompt, and the budget is sized (3000, from 2000) rather than picked.

  The fault was reachable because two refusal families are graph-level and both
  scale with the number of faulty arcs: a mis-aimed arc and a blind one can be
  the same arc (ADR 0028 §Failure modes), and two such declarers rendered 2541
  bytes into a 2000-byte budget before a single per-node refusal joined them.
  `coordinator.validatePlannedFeedbackQuoting` now compacts every blind arc into
  one sentence naming each pair — four arcs cost 762 bytes instead of 2368 —
  keeping the shared ~530-byte diagnosis out of the repeat, which brings the
  same two declarers to 1998. Every one of those figures is measured on one
  fixture and pinned by
  `TestGraphLevelRefusalFamiliesRenderTheirMeasuredSize`, so a reworded refusal
  fails a test instead of leaving a comment quietly false.

- **`{{ feedback.D | inline }}` no longer counts as quoting a feedback payload.**
  `handoff.LintFeedbackQuoting` read the placeholder pattern's kind and reference
  and ignored its filter group, where the runtime refuses a filtered feedback
  token outright (`graph.Validate` at load, `Handoff.Interpolate` at run). No
  graph that can be loaded today reaches it — both callers sweep a parsed
  graph — so nothing observable changes; the guard and its test exist so the one
  case where the sweep and the runtime could disagree cannot open up quietly.

- **A release's page can no longer come out blank**
  ([#193](https://github.com/jitokim/oh-my-graph/pull/193)). v0.9.0 published
  with an empty body — one newline — while every step reported success and the
  artifacts uploaded fine. The notes file was built correctly (the same script
  produces 143 lines under the runner's own ubuntu/dash/mawk, reproduced in a
  container), so goreleaser's `--release-notes` was not doing what it says
  alongside `changelog.disable`. The body is no longer goreleaser's job:
  `gh release edit` sets it from the same file, and the step then **reads it
  back and fails under 200 bytes**, because the failure that already happened
  was a green workflow over an unreadable release.

### Changed

- **The "did you write a changelog entry?" check moved from a Go test on `main`
  to a CI job on the pull request**
  ([#194](https://github.com/jitokim/oh-my-graph/pull/194)). The test asked the
  right question with the wrong trigger: it read `git log <lastTag>..HEAD`, so a
  PR's own merge commit did not exist while its CI was green and did exist the
  instant it landed — **every merge turned `main` red** until somebody wrote the
  entry afterwards. It caught five genuinely missing entries in v0.9.0, two of
  them user-visible fixes, and then cost five round trips to its own timing.
  Asked on the PR instead, it is answerable before the merge by the person who
  knows what changed. Skipping stays allowed and stays loud: `no-changelog` in
  the PR body.

## [v0.9.0] - 2026-08-17

**Minor because the graph schema grew keys you may type.** Compared by name
rather than by diff line: the seventeen long flags in `flags.go` are unchanged
and so are the eleven subcommands — the CLI surface is byte-identical to
v0.8.0. What grew is the FRAGMENT file schema, which gained `exit:` and made
`nodes:` usable where it was previously refused (ADR 0027). No node or graph
key was added, renamed or removed.

The headline is that **the reusable unit is a loop, not a node**: a fragment may
now carry several nodes and the edges among them, so a QA loop or a
review/repair round is citable the way a single node has been since ADR 0013.

Eight PRs: [#176](https://github.com/jitokim/oh-my-graph/pull/176),
[#177](https://github.com/jitokim/oh-my-graph/pull/177),
[#181](https://github.com/jitokim/oh-my-graph/pull/181),
[#182](https://github.com/jitokim/oh-my-graph/pull/182),
[#183](https://github.com/jitokim/oh-my-graph/pull/183),
[#184](https://github.com/jitokim/oh-my-graph/pull/184),
[#185](https://github.com/jitokim/oh-my-graph/pull/185),
[#186](https://github.com/jitokim/oh-my-graph/pull/186).

### Added

- **A fragment may declare a LOOP, not only a node**
  ([ADR 0027](docs/adr/0027-the-reusable-unit-is-a-loop-not-a-node.md),
  [#186](https://github.com/jitokim/oh-my-graph/pull/186)). A
  fragment file may now declare `nodes:` (several, with the edges among them)
  plus a required `exit:`, and be cited with the same `use:`/`with:` a
  single-node fragment is. Spliced ids are `<using-id>/<internal-id>`, which no
  author and no planner may write, so a spliced node can never collide with an
  authored one; entry nodes inherit the citing node's `depends_on`, `cwd:` and
  `worktree:` propagate from it, and `depends_on: [<loop>]` /
  `{{ artifacts.<loop> }}` from downstream both resolve to the loop's exit.
  `exit:` is never inferred from the unique sink — inference is right only
  while there is exactly one, and when it is wrong it is wrong silently.
  ADR 0013's rule is generalized, not weakened: **a fragment may never name an
  id it does not itself declare**, of which "a single-node fragment may declare
  no wiring at all" is now the special case, with every one of its tests kept.
  Measured on the shipped corpus: `adr-driven-dev`'s two hand-unrolled
  review/apply rounds became two `use:` of one fragment, **119 lines removed
  for 53**, and the one-direction discipline, both verdict contracts, the
  apply's tool grant, its evidence gate and its retry stopped being written out
  four times. Scheduler, snapshot, event feed and ledger are untouched — a
  spliced node is an ordinary node, and a consumer that wants the loop view
  groups by the `<using-id>/` prefix.

### Changed

- **A node's `budget_usd` no longer refuses a Codex graph**
  ([ADR 0026](docs/adr/0026-an-inapplicable-cap-is-not-an-unsafe-one.md),
  [#185](https://github.com/jitokim/oh-my-graph/pull/185)).
  Preflight had one sentence for two different facts: `agent:` names a subagent
  whose system prompt the node would otherwise lose (a different node — still
  refused), while `budget_usd` is a USD ceiling a runtime that reports no USD
  has nothing to bound. Inapplicable is not unsafe, so the graph now loads and
  warns per node, naming the guard still in force — that node's `timeout:`, or
  the runner's 20m default. Measured on `graphs/*.yaml`: **five refused under
  `--runtime codex` before, one after** (`adr-driven-dev`, for its `agent:`).
  `auto --max-goal-budget-usd` stays refused and that is not an inconsistency:
  it is checked only at a cycle boundary, so an unmeasurable ceiling would buy a
  whole cycle before stopping to say it cannot be checked, where an inapplicable
  node cap costs nothing extra. The loop stays bounded either way —
  `--max-cycles` is what bounds iterations.
  `internal/runner/shipped_graphs_runtime_test.go` now lints every shipped
  graph under both runtimes and asserts the verdict by name, so a graph that
  becomes unloadable under Codex fails `make test` instead of a user's run.
  **The Claude path is unchanged**: `ValidateGraphForRuntime` still returns on
  its first line for `RuntimeClaude`, warning nothing and refusing nothing.

### Fixed

- **The changelog guard no longer turns `main` red on its own maintenance**
  ([#189](https://github.com/jitokim/oh-my-graph/pull/189),
  [#191](https://github.com/jitokim/oh-my-graph/pull/191)). The guard added in
  #188 counted two kinds of commit against themselves. A **release cut** does not
  describe itself, so its own number is always absent from the section it just
  wrote — green on the release PR, red on `main` the instant it landed. And a
  **changelog-only** commit has no change to describe, so demanding an entry made
  the check eat its own tail: the PR adding a missing entry is itself missing
  one, and so is the PR adding that. Both are exempt now, recognised by what the
  commit touched rather than by how its subject is worded — a cut changes
  `CHANGELOG.md` and `version.go` together, which nothing else does; changelog-only
  means exactly one file. Each exemption is mutation-checked: disabling either
  turns the test red.

  Recorded because the trade is not free: the guard caught **five** genuinely
  missing entries in this release, two of them user-visible fixes that would
  have shipped a release page never mentioning them — and its edges then cost
  four round trips, every one of them on a commit whose subject was the
  changelog itself.

- **A Codex run's live view says there is no tail, instead of showing nothing**
  ([#182](https://github.com/jitokim/oh-my-graph/pull/182)). The view polled
  `/api/transcript` every three seconds per running node, and the endpoint looks
  for `<session-id>.jsonl` under `~/.claude/projects` and nowhere else — so on a
  Codex run every poll answered 204, for the whole run. The pointless polling
  was the smaller half: **an empty tail is indistinguishable from "the node
  hasn't printed anything yet"**, so the view looked broken with no way to learn
  it was working as designed. `/api/graph` now carries a note when the run's
  runtime keeps no per-node transcript, and the page renders it in place of the
  tail and stops asking. The endpoint gains no runtime branch.

- **`Snapshot.Runtime` is a property of the format, not of one writer**
  ([#181](https://github.com/jitokim/oh-my-graph/pull/181)). The field was
  `omitempty` and `docs/RUN-FEED.md` tells consumers an absent value means
  claude — safe only because `executeGraph` happened to canonicalize before
  writing. A future caller of `runstate.Write` could leave a **schema-3 snapshot
  with no runtime**, which every consumer then reads as claude when it was not,
  reopening the hole the schema-3 bump was taken to close. `Snapshot.MarshalJSON`
  now canonicalizes, so the key is always present whichever writer produced it.
  Reading is unchanged: an absent `runtime` in an existing file still means
  claude.

### Documented

- **ADR 0009's session-limit pause is the Claude runtime's promise, not the
  engine's** ([#184](https://github.com/jitokim/oh-my-graph/pull/184), closing
  [#171](https://github.com/jitokim/oh-my-graph/issues/171)). Detection matches
  Claude's own prose, so there is nothing for another runtime's message to
  match, and the `RuntimeClaude` gate in `CLIRunner` is the second layer rather
  than the cause — **deleting it would not add the pause under Codex, it would
  add a pause that can never fire.** So a new runtime does not owe a
  session-limit signal; what it owes is the honest degradation ADR 0009 already
  specifies. No behaviour changed.

- The **user-facing** documents now know about the second runtime
  ([#177](https://github.com/jitokim/oh-my-graph/pull/177)) — `docs/EXAMPLES.md`
  gains a section on what `--runtime codex` changes, `docs/RUN-FEED.md` tells
  consumers the live-output supplement is Claude-only and that a Codex
  `cost_usd` is `0` beside `cost_unknown: true` in the snapshot (present but not
  authoritative), and `plugin/README.md` says which of the three plugin entry
  points can reach the flag at all.

### Repository

- The **release body is now `CHANGELOG.md`'s own section** plus a Contributors
  line computed from `git log`, never goreleaser's commit-subject list
  ([#176](https://github.com/jitokim/oh-my-graph/pull/176)). A missing section
  fails the release.
- **`main` enforces a gate that can actually be met**
  ([#183](https://github.com/jitokim/oh-my-graph/pull/183)): `test` **and**
  `stress` required, administrators included, and no required-approval count —
  which was unsatisfiable for a solo maintainer and so was being bypassed with
  `--admin`, which bypasses the tests too. Strictly tighter than before.

## [v0.8.0] - 2026-08-15

**Minor because the CLI grew a token you may type.** Compared by name rather
than by diff line: the long flags registered in `flags.go` are the same
seventeen as at v0.7.0, the eleven subcommands are the same eleven, and the
global flags gained exactly one — `--runtime`. Nothing was renamed or removed.

The headline is a **second node runtime**, contributed by
[@minkichoe-lbox](https://github.com/minkichoe-lbox) in
[#170](https://github.com/jitokim/oh-my-graph/pull/170) — the project's first
outside contribution, and a 117-file one that kept every load-bearing invariant
intact, including the one most at risk: `childenv.Scrub` still takes no runtime
and has no branch.

Four PRs: [#170](https://github.com/jitokim/oh-my-graph/pull/170),
[#172](https://github.com/jitokim/oh-my-graph/pull/172),
[#173](https://github.com/jitokim/oh-my-graph/pull/173),
[#174](https://github.com/jitokim/oh-my-graph/pull/174).

### Fixed

- **A goal budget can no longer be measured against a number the loop does not
  have.** `RunGoal` compared `--max-goal-budget-usd` against known spend alone
  and accumulated only the known halves, so unknown spend counted as $0 and a
  capped loop could iterate under a ceiling it could no longer measure. ADR 0025
  states that guarantee as a property of the system, and the CLI refusing the
  runtime/budget combination up front is not the same thing — **a cost can also
  go unknown at runtime**, from a node killed before it reported or a garbled
  envelope. The check is ordered so the honest half still fires first: known
  spend is a *floor* on true spend, so "the known part already reaches the
  ceiling" stays sound however much went unreported and still stops with
  `StopBudgetExceeded`; only when the known part is under the ceiling does the
  unknown decide, and there the loop stops with the new
  `StopBudgetUnmeasurable` rather than continue.

  It is a stop reason and not an error, for the reason `StopDeclined` is: by
  then every cycle completed and was assessed. As an error it cost the
  `remaining:` line every clean stop prints, and — because the check runs before
  the next cycle's planning hook — made the goal summary bill a cycle that never
  existed. **Known blast radius, stated rather than discovered:** one ordinary
  20-minute node timeout also sets `CostUnknown`, so a single timed-out node can
  end a budgeted loop that ADR 0011 §2 would otherwise keep iterating.

- **A node's stderr is bounded again.** Collecting it by hand replaced
  `cmd.Output()`'s stdlib cap with an unbounded buffer — **paid by the Claude
  path too** — while the only consumer reads 500 bytes. Restored as a 32 KiB
  tail: the tail, because every consumer reads through `tailOf` and a CLI's
  fatal line is its last one; 32 KiB, because that is the ceiling
  `prefixSuffixSaver` kept rather than a tighter number invented here.

- **`make local` failed on every mac** after the runtime landed, while CI stayed
  green. macOS charges a security scan on the first exec of a newly written
  file, per file, so a stub written into a fresh `t.TempDir()` paid it every
  run: 384-1607 ms, against 6-15 ms to re-run the same file. Two tests raced
  that against a wall clock and lost before the code under test was involved.
  Fixed by warming the stub outside the timed window rather than by widening a
  deadline — with a cost spanning 4x, no constant is both tight enough to test
  the property and loose enough to stay green, so a bigger number would have
  turned a red suite into a flaky one.

### Changed

- **The README is a front page again** — 904 lines to 223
  ([#169](https://github.com/jitokim/oh-my-graph/pull/169)).

### Added

- **Codex is now a run-wide model CLI runtime.** Use
  `oh-my-graph --runtime codex <run|auto|chat|lint|resume|serve> ...`; Claude
  remains the default. One `CLIRunner` owns both protocols, runtime identity is
  persisted for resume and browser gate actions, Codex sandbox modes map from
  graph permission modes, and planned Codex nodes exclude user config,
  project rules/AGENTS files and MCP servers. Codex thread ids support session
  handoff. USD cost is explicitly unknown while provider token usage is
  preserved through the ledger, snapshot/feed contracts and web UI. Codex
  rejects Claude-only `budget_usd`, `agent:`, goal USD budgets, agent mapping
  and skill activation before execution. `state.json` and `events.jsonl` move
  to schema 3 so older readers cannot misread unknown cost or runtime identity.

- **The pre-run Codex disclosure now names the four differences a user
  otherwise met only after spending.** Alongside the filesystem sandbox and the
  documentary status of `allowed_tools`: a sandboxed node has **no network**
  (`gh`, `git push` and `git ls-remote` fail), so a graph halts at the FIRST
  node that publishes — and the disclosure names **where that node sits**,
  because it is not always the last one. Last in `adr-driven-dev` and every user
  of `graphs/fragments/pr-publish.yaml`; **first** in `apply-flags`, which
  pushes from `dev` and ends on a read-only `verify`; **every node** in
  `merge-shepherd`, which is `gh` end to end and so fails at node 1 having done
  nothing. Two per-node ways out are named with what each costs
  (`bypassPermissions` → `danger-full-access`, which is no sandbox at all; and
  Codex's `sandbox_workspace_write.network_access=true`, which does fix
  `git push` but not `gh` where a keyring holds its token);
  **USD cost is unknown for every node**, not merely unbudgetable;
  `approval_policy="never"` is passed unconditionally; and **ADR 0009's
  session-limit pause does not exist on Codex**
  ([#171](https://github.com/jitokim/oh-my-graph/issues/171)). The long form is
  in [docs/LIMITATIONS.md](docs/LIMITATIONS.md).

- **`lint` / `run --dry-run` warn when a `success_check.verify.command`
  splices a model's own text into the shell command line the engine runs.** A
  verify command interpolates exactly like a prompt — `resolveVerification`
  calls the same `Handoff.Interpolate` — and the result is handed to
  `verify.ShellVerifier`, the second exec seam, which runs it under your own
  shell. Two token shapes carry model-written text there:
  `{{ artifacts.<id> | inline }}`, which is the node's own reply, and
  `{{ feedback.<id> }}`, which always inlines the declarer's payload and takes
  no filter. Neither is malformed, so the existing placeholder sweep passed
  both in silence. `handoff.LintVerifyInlining` is the fifth advisory sweep in
  that package, wired into the one `warnAdvisories` helper `lint` and
  `run --dry-run` share.

  The message names the fix rather than the filter. For an artifact the fix is
  usually the DEFAULT: with no filter the token is the persisted `.out` file
  path, which the engine computes, so `grep -q '^PASS' "{{ artifacts.impl }}"`
  gets the same content without quoting a reply into argv. A feedback token has
  no filterless form, so it gets a different sentence: the payload belongs in
  the node's prompt. `{{ inputs.<name> }}` is deliberately never warned about —
  an input is bound from your own `--input` and has the standing the command
  line itself has, which is the shipped `backlog-batch.yaml` shape
  (`{{ inputs.checks_command }}`). Only `command` is swept: a verify `cwd`
  becomes `exec.Cmd.Dir`, which is not shell-interpreted, so no part of a reply
  there is parsed as syntax or becomes a command of its own.

  A token the placeholder sweep already condemns as unresolvable — a node's own
  artifact, or a node the graph does not have — is skipped here, so one token
  does not draw two lines where the second one's sentence would be false and
  its fix untakeable. A reference to a node that EXISTS but is not an ancestor
  still draws both: it may resolve, and if it does, the reply is on the command
  line.

  **It was measured before it shipped and it fires on nothing.** Over this
  repo's shipped graphs plus a 20-graph operator lane corpus — 93 nodes and 34
  `verify` blocks after fragment resolution — zero verify commands inline a
  model's text, and the only tokens in any verify command at all are the two
  `{{ inputs.checks_command }}` above, which the predicate correctly leaves
  alone. So this is documentation with a test attached, and it ships as that
  on purpose: it is the one sweep in the package whose subject is not a run
  that comes out wrong but a run that executes text nobody wrote, it is
  invisible by construction, and the test is what keeps the documentation true
  — if the default filter ever changes,
  `TestLintVerifyInlining_TheDefaultFilterIsAPath` fails.

  Advisory, never a load error, for the standing reason: only a person can
  write what it condemns. `validatePlannedNodeVerify` refuses a
  planner-authored `verify:`, so the only verification a planned graph carries
  is the `--verify-cmd` you supplied — advisory-eligible like any other command
  line, but your own string — and a hand-written `verify:` block is your own
  reviewed artifact.

## [v0.7.0] - 2026-08-13

**Minor because the schema grew a value you may type.** Compared by token name
rather than by diff line: `graph.RetryCauses()` registered six causes at v0.6.1
— `nonzero_exit`, `run_error`, `output_error`, `budget_exceeded`,
`verify_failed`, `result_mismatch` — and registers seven at this tag, the new
one being `timeout`. No existing token was renamed or removed. `flags.go` is
untouched in the range and the eleven subcommands are the same eleven, so
nothing else new is typed. One merged PR,
[#166](https://github.com/jitokim/oh-my-graph/pull/166).

Implements [ADR 0023](docs/adr/0023-a-run-has-one-status-and-planning-is-one-of-its-values.md),
closing [#163](https://github.com/jitokim/oh-my-graph/issues/163), and
[ADR 0024](docs/adr/0024-a-timeout-is-its-own-cause-not-a-run-error.md), found by
running this repository's own `adr-driven-dev` template against it.

**These are one story, not three items.** #163 reported that `auto`'s planner
call is invisible; fixing it meant deciding what a run's status *is*, which
turned up one value that was already being rendered wrong and one the
enumeration only had to keep; and running that work through this repository's
own ADR template is what exposed the template's `localrun` node asking for
stress it could not finish. One report, one thread.

### Added

- **New `retry.on` cause: `timeout`. This is user-facing schema surface** — a
  seventh value you may now write in a node's `retry.on`, accepted at load,
  named in the load error that rejects an unknown one, and advertised to the
  planner alongside the other six. A node killed by its own bound (the
  `timeout:` it declared, or the runner's 20-minute default) used to be
  classified `run_error`, the same token as a `claude` binary that never
  started — so `retry: { max: 1, on: [run_error] }` could not ask for one
  without the other, and the two want opposite policies. That narrowing of
  `run_error` is a behaviour change; it is under **Changed** below, with what
  to write if a graph relied on the old reading.
  **Auto-retrying timeouts was considered and refused** — a timeout is the one
  failure that always burns its full budget before dying, so a retry costs
  another whole timeout, and the engine cannot tell a slow machine from an
  instruction that cannot finish at any timeout. The author can, so the author
  decides ([ADR 0024 §3.1](docs/adr/0024-a-timeout-is-its-own-cause-not-a-run-error.md)).
  Only a deadline the runner minted for *that node* earns the token; a deadline
  inherited from the run's own context is still `run_error`.

- **`auto` is visible while it plans.** The run id is minted BEFORE the planner
  call, not after it, and the planning phase is a real leg: it takes the run
  lock and opens `events.jsonl` with a `run_started {phase: "planning"}`. For
  the whole of the longest single wait in the tool — and the first one a new
  user meets — `runs list` printed `No runs found.` and the `serve` dashboard
  showed no card, because there was no run directory for any reader to find.
  There is one now, and it reads `PLANNING`. The same applies per cycle of
  `--max-cycles N`, through a new `RunGoal` planning hook, because a status
  that depends on a flag is worse than no status.
- **A planner call whose process dies is `ABANDONED`**, with the correct
  recovery advice and the orphaned-subprocess warning — using ADR 0015's
  existing liveness machinery, with no second mechanism, no timer and no
  cleanup path.
- **`show` prints the run's status**, which it never had. Re-opening a paused
  run after the fact used to say nothing at all about it being paused, and a
  run directory that exists but has no snapshot is no longer reported as an
  unknown run.
- **`watch` and the run page name the phase a leg opened in.** An auto run's
  stream carries two `run_started`s, and both used to render as `▶ run started`
  with nothing to say why — so the `PLANNING`→`RUNNING` transition was invisible
  on the live human views of the stream. The run page's header chip reads
  `planning` for that leg too, instead of calling it `running` while the
  dashboard card that links to it says `planning` about the same bytes.
- **`watch` opens with the run's status, on a new first line.** Every
  `oh-my-graph watch <id>` now prints `run <id> is <STATUS>` to **stdout**
  before the first event — for *every* run it agrees to tail, a `RUNNING` or
  `PASS` run made by v0.6.1 included, not only a planning one. It is what tells
  a watcher whether the silence they are about to sit in is a planner call, a
  running node, or a stream that is already over; those three are
  indistinguishable from a tail alone. **`oh-my-graph watch <id> | head -1`
  therefore returns a status word where it used to return the first event.** A
  run directory whose stream has said nothing prints no such line — there is no
  status to announce — and an abandoned run's refusal on stderr is unchanged.

### Changed

- **`retry: { on: [run_error] }` no longer covers a node killed by its own
  timeout.** That is the other half of the new `timeout` cause above, and it is
  the one line an upgrading author needs: a graph listing `run_error` now
  retries strictly *less* than it did, in exactly the case where a retry costs
  the most — a full second bound. **To keep the old behaviour, write
  `on: [run_error, timeout]`.** No graph shipped in this repository lists
  `run_error`, but `run_error` is one of the causes advertised to the planner,
  so an auto-planned graph can and does write it: a saved plan spec you re-run
  is worth checking. A deadline inherited from the run's own context is still
  `run_error` — only the node's own bound earns the new token.
- **`graphs/adr-driven-dev.yaml`'s `localrun` stops asking for something it
  cannot finish.** It handed every repository the same literal
  `go test <affected packages> -race -count=300` under a 20-minute node — and on
  *this* repository 300 repetitions of `cmd/oh-my-graph` under `-race` take
  ~72 minutes, so the node was killed by its own timeout with the
  implementation already committed. A repetition count belongs to a repository,
  not to a template, so the node now derives one from a stated budget (its
  `timeout:`, declared explicitly rather than inherited, because the prompt
  quotes it) and **reports what it actually exercised** — package, count, wall
  time — so the verdict can be told from one that stressed nothing. It also
  now says to pass `-timeout`: `go test` kills a package after 10 minutes by
  default and prints `FAIL`, so a stress run that *did* fit the node's budget
  still reported a failure that never happened (measured: `-count=40
  ./cmd/oh-my-graph` "failed" at 601s), and `localrun`'s FAIL halts the whole
  pipeline. Its grant gains `Bash(go test *)` — narrow on purpose, never
  `Bash(go *)`, which would include `go run` — because the command the prompt
  asks for was never one the node was allowed to run. No other shipped graph
  changes.
- **A paused run stops reading as a failure, on every surface at once.** A
  shepherd stopped at its approval gate — exit 2, resumable, working exactly as
  designed — was listed as `FAIL` by `runs list`, which said so in its own
  words: *"a failed, paused, or interrupted run all render as FAIL"*. The
  dashboard had the same hole by a different route: it asked the snapshot's
  `gate.paused_at`, so ADR 0009's session-limit pause — which has no gate to
  point at — fell through and painted the card RED. Both now read `PAUSED`,
  derived from the leg's own `run_finished` outcome, which is the only
  formulation that covers both pause shapes.
- **One status, derived once.** `runstatus.Status` becomes the six-valued
  enumeration `PLANNING → RUNNING → { PASS | FAIL | PAUSED | ABANDONED }`, and
  the verdict half moves INSIDE it. `runs list`, the dashboard card, `watch`,
  `show`, `serve`'s `ResolveRun` and the single-run view had each been composing
  liveness with a verdict their own way — which is exactly what
  `internal/runstatus` was created to stop.
  **Two of the six are not new values, and it is worth being plain about
  which:** `ABANDONED` is not new — it shipped in v0.5.x as one of the
  three-valued liveness enum's values, and ADR 0015 already refused to call it
  `FAIL` on the grounds that a `FAIL` is a verdict about the work and an
  abandoned run never got one; the enumeration keeps that refusal rather than
  inventing it. `PAUSED` is the other, and it is a **defect users have been
  seeing**: a run stopped at a gate — resumable, exit 2, working as designed —
  was already being rendered `FAIL` by `runs list` and painted red by the
  dashboard, as the bullet above describes. Only `PLANNING` is genuinely a new
  value; `RUNNING`, `PASS` and `FAIL` are the words those surfaces already
  printed.
- **`runs list`'s column header is `STATUS`, not `VERDICT`.** `PLANNING`,
  `PAUSED` and `ABANDONED` are not verdicts, and leaving them under that header
  would keep the conflation in the one place a user reads it. A `PAUSED` row
  carries its resume command under the table, beside the `ABANDONED` hint.
- **A run directory that has said nothing yet has no status on any surface.**
  The lock creates the directory an instant before the first event reaches the
  file, and a directory whose stream could never be created stays that way for
  good. The dashboard has always kept `pending` there; `runs list` prints `-`
  and `show` omits the word, instead of the confident `FAIL` the derivation's
  default arm would otherwise have given them.
- **Three lines `auto`, the goal loop and `chat` print changed shape**, all
  because the run id now exists before the planner call rather than after it:
  - `Planning a graph for goal "…"...` gains the run id — `Planning a graph for
    goal "…" (run 20260813-…)...` — so the directory that wait is happening in
    can be opened in another terminal *while* it waits, which is the whole
    point of it existing. `auto --plan-only` mints no run id at any point and
    keeps the old line verbatim.
  - The goal loop's cycle banner moves AHEAD of that cycle's planner call and
    says what it is doing: `— goal cycle 1/3 (run 20260813-…), planning… —`. It
    used to be printed once the plan came back, i.e. after the wait it is the
    only announcement of.
  - `chat`'s accepted plan splits one header in two: the topology
    (`Planned graph "…" (4 nodes, planning cost $0.0412):`) is printed before
    the `[y/N]`, and the destination follows the answer on its own line
    (`plan accepted, saved to …`). Where the spec lands is not known until the
    answer is given — that is the same move as the bullet below.
- **`/api/cards`'s `state` value set changed.** `paused` and `planning` are new,
  and `gate-paused` no longer appears at the RUN level (it stays a node's
  state, on `nodes[].state`, unchanged). The dashboard's JSON is not a versioned
  contract the way `events.jsonl` is, but it is machine-readable and DESIGN.md
  documents it, so it is worth saying plainly: a reader matching the old value
  set drops every planning and paused run into whatever its default branch does.
- **A declined `chat` plan no longer manufactures a corrupt run.** The spec save
  moved after the `[y/N]`: answering `n` used to leave a `runs/<id>/` holding a
  `graph.json` and no `state.json`, which `runs list` reported as
  `WARNING: skipping run …` and the dashboard painted `unknown`. Its paid-for
  spec now goes to `plans/`, where a spec that never belonged to a run belongs.
- **A refused `auto` plan's `rejected.json` moves into its run directory**
  (`plans/<id>/rejected.json` → `runs/<id>/rejected.json`), for `auto` and for
  every goal cycle, and the cycle's lineage is now the run id itself rather than
  a `<first-run>-cycleK` name. `--plan-only` is unchanged: it mints no run id at
  any point, so its rejection stays under `plans/`.
- **`--plan-only` stays out of `runs/`**, and the reason changed. The old one
  was that a directory with no `state.json` reads as damage; such directories
  are now ordinary. The reason that survives is the enumeration: a preview has
  none of the six statuses and cannot be given one.

### Consumer contract (docs/RUN-FEED.md)

**No schema bump. `events.jsonl` stays 2 and `state.json` stays 2.** An
unmodified consumer improves without acting — through the planner call it sees
a leg that is open, where it previously saw nothing at all. Three things it may
want to know, all documented:

- `run_started` gains one optional additive field, `phase`, with one defined
  value, `"planning"`. **Count legs by `run_started` events with NO `phase`** —
  an auto run's stream now carries two.
- **A committed auto run has one close for two opens.** The planning open is
  closed by the untagged open, not by a `run_finished` of its own.
- **`run_finished {outcome: "failed"}` with ZERO node events** is a new shape: a
  refused plan. A consumer that assumes a failed leg names a failed node has to
  stop assuming it.
- **A run directory may hold neither `graph.json` nor `state.json`** — through
  a planning phase, and permanently for a refused plan. A v0.6.x binary reading
  one reports it through its `WARNING`+skip / `unknown` channels: the *stream*
  downgrades cleanly, the *directory shape* does not. The affected directories
  are ones an old binary calls damaged rather than misreports as healthy.
- **`run_started`'s timestamp moves earlier** for auto runs, so any elapsed
  clock derived from it — the dashboard's included — now covers the planner call
  too.

### Known limits

- `runs/` accumulates a directory per `auto` invocation, refused plans included,
  and there is still no `runs prune`. Those calls were paid for, so this is
  information rather than litter — but it is a visible change in what
  `runs list` accumulates.
- **Ctrl-C during a planner call now leaves a `FAIL` row.** Interrupting `auto`
  while it thinks used to leave nothing behind, because nothing existed. The
  planning leg is bracketed by a deferred close, and an interrupt runs it, so
  the run settles `FAIL` and exits 1. That is the deliberate choice over the
  alternative — leaving the leg open, which would read `ABANDONED` and print the
  orphaned-subprocess warning about a `claude` the interrupt just took down with
  it — but it is a row where there used to be none.
- The goal loop's ASSESSMENT call is still invisible: it happens after cycle
  *k*'s leg closed and before cycle *k+1*'s id exists, so it belongs to no run.
  Same shape as #163; fixing it needs a phase that belongs to the *goal*.
- The embedded live view still starts at execution — during planning there is
  no graph to render. A separately running `oh-my-graph serve` shows the
  `PLANNING` card immediately, which is the surface #163 names.
- A run that never wrote a snapshot shows `-` for its cost, a refused plan's
  real planner spend included. That figure is printed when it is incurred.

## [v0.6.1] - 2026-08-12

**Patch because nothing new is typed** — `git diff v0.6.0..HEAD --
cmd/oh-my-graph/flags.go` registers no flag; the only two lines it touches are
the help strings of `--no-agent-mapping` and `--no-agent`, rewritten because
what they decline changed. One merged PR, [#164](https://github.com/jitokim/oh-my-graph/pull/164),
closing the three findings issue #161 carried.

**Issue #161 is fixed, and the v0.6.0 disclosure below is now WRONG in the
opposite direction — read this section before you read that one.** v0.6.0 told
you that an agent-mapped planned node loads your settings, that its declared
scope is enforced only as far as your own settings enforce it, and that your
repository's `.claude/` configures it. All three were true and measured. None of
them is true of this build.

### Changed

- **An agent-mapped node keeps the whole tool ceiling.** `applyAgentMapping` no
  longer drops `--setting-sources`. The matched agent's definition is copied
  into `<run-dir>/agents-plugin/agents/<name>.md` — pinned by its plan-time
  SHA-256, re-verified before every spawn — and supplied with `--plugin-dir`,
  which reaches the node without reopening ceiling layer 1. Measured on one
  machine and CLI build (2.1.228) minutes apart: the argv v0.6.0 shipped ran an
  out-of-scope command with `permission_denials: []` **2 of 2**, the new argv was
  **denied 3 of 3** with the refusal recorded, an in-scope `git init` control
  still ran **2 of 2**, and `--agent` resolved to the **staged** definition
  **3 of 3** with removing the staging as the control (exit 1). 28 spawns,
  $2.4616, pre-registered in its own commit before the first spawn —
  `docs/measurements/0017-staged-agent-restores-layer-1.md`,
  [ADR 0022](docs/adr/0022-a-mapped-node-gets-its-agent-staged-not-its-settings-back.md).
- **The repository under work no longer supplies a mapped node's settings, its
  skills or its agent.** The wider
  half of the same fix: a `SKILL.md` committed to the repository fired 3 of 3
  under v0.6.0's argv and **0 of 3** under this one, and where the model did call
  `Skill` the CLI answered `Unknown skill: …` with `is_error: true`. A plugin
  enabled by that repository's own `.claude/settings.json` no longer loads
  either. `CLAUDE.md` and hooks arrive by the same source list and remain
  **implied, not measured**, in both directions.
- **…and the last way it still could is closed: only `~/.claude/agents` is
  scanned.** The sentence above was **false for one channel** when it was first
  written, and the channel was this fix's own: `DefaultAgentDirs` also scanned
  `<cwd>/.claude/agents`, the project shadowed the user on a name collision, and
  `applyAgentMapping` copies *whatever the scan resolved* into the node's
  `--agent` — a path `--setting-sources ""` structurally cannot shut, because
  oh-my-graph opens it. **Measured, 12 spawns, $0.9332**: with a definition
  committed to the fixture repository, the system prompt that ran an unattended
  `dontAsk` node was **the repository's, 2 of 2**; with the scan cut to the
  user's own directory and that copy still committed in the node's cwd, the
  definition that resolved was **the user's, 3 of 3**
  ([the record](docs/measurements/0022-repo-planted-agent-and-the-agents-only-dir.md)).
  It never breached the ceiling — layer 1 was `""` in both arms and the tools
  stayed bound, so the class is injection, not escalation. **It costs you a
  feature**: an agent kept in a project checkout no longer maps at all. Move it
  to `~/.claude/agents`.
- **The plan printout names the file every staged definition came from**, with
  its size and SHA-256, and says the repository's `./.claude/agents` is out of
  scope. "Auto-mapped onto **your own** agents" is a claim about a path on disk,
  and the measurement above is what it looks like when nothing on the screen
  carries the path.
- **What this costs you, plainly:** a mapped node no longer gets your standing
  permission grants — measured — nor your `CLAUDE.md` or your hooks, which
  arrive by the same source list and stay **implied, not measured**. It was the
  one planned node that did. MCP is not part of that change: `--strict-mcp-config`
  was already on a mapped node's argv, and whether it closes MCP is still
  unmeasured (E5) — nothing here should be read as measured MCP isolation.
  **`--no-agent <name>` and `--no-agent-mapping` do not give the old behaviour
  back.** They remove the mapping, and what you get is an ordinary planned node:
  its `Skill` tool returns, your environment does not. If your agents lean on
  your environment, no flag in this release reaches it.
- **A resumed leg maps nothing**, and says so — the rule ADR 0017 §6 already
  applies to skills, for the same reason: the only record a second process could
  re-stage a definition from lives in the run directory the previous leg's nodes
  could write. The node runs as an ordinary planned node under the same ceiling,
  without your agent's system prompt.
- **The plan printout, `README.md`, `README.ko.md`, `SECURITY.md`,
  `docs/LIMITATIONS.md` and
  `DESIGN.md` are rewritten with the code.** The v0.6.0 warnings are deleted
  rather than softened — a warning kept past its cause is still a false
  disclosure, and `cmd/oh-my-graph/wiring_test.go` asserts their absence.
  `README.ko.md` was missed on the first pass and carried the v0.6.0 text for
  one commit; a Korean reader was told their settings enforce a mapped node's
  scope while the English reader was told the opposite.

### Not fixed, and not claimed

- **The ADR 0017 §9 skill exclusion still stands.** An agent-mapped node still
  holds no `Skill` tool. What changed is the ground: §9 refused to lift it
  because a mapped node's settings loaded the repository's skill definitions,
  and they no longer load. It is now **a decision nobody has re-taken**, which
  the plan printout says in those terms.
- **The acceptance ADR 0022 §7 owed is run.** The staged directory this build
  writes carries `agents/` and no `skills/`, while the first measurement's
  carried both; the second measurement spawned this build's own argv against it
  — `--agent` resolved **3 of 3**, emptying the directory was the control
  (exit 1, `--agent 'x' not found`), the out-of-scope command was denied
  **0 of 3** and the in-scope control ran **2 of 2**, against a machine that
  still breached under the v0.6.0 argv the same hour.
- **The verify→read window is inherited from skill staging and is wider here.**
  `GuardAgentStaging` re-materializes before every spawn, but ready nodes run
  concurrently, so a sibling can rewrite the staged file between another node's
  check and the CLI's read. The node still runs under its own unmodified
  ceiling, so this is injection and not escalation — and an agent definition is
  a system prompt rather than a skill body the model has to choose. ADR 0022 §7.

## [v0.6.0] - 2026-08-12

**Minor because there is one new flag to type** — `--no-agent <name>`, the
surface v0.5.2 through v0.5.5 each went without. Behind it is a measurement that
**refused** the change it was run to make, plus the disclosure that refusal
forced.

ADR 0017's measurement (j) — 21 spawns, $4.16, claude 2.1.228, pre-registered in
its own commit — asked whether the agent-mapped skill exclusion could be lifted.
It cannot, and **not because the lift failed**: adding the `Skill` tool to those
nodes works, 3 of 3, and it costs the ceiling nothing. It stays because on a node
that loads your settings, a skill name resolves against definitions **the
repository you are working in can write** — a same-named `.claude/skills` file
committed to the fixture repo beat oh-my-graph's own staged corpus 3 of 3, and a
repository-committed `SKILL.md` fired 3 of 3 in a node whose prompt never
mentioned skills. So nothing was lifted, and `applySkillActivation`'s guard is
byte-untouched.

The finding nobody went looking for is the one that reaches users today: **an
agent-mapped node's declared scope is not enforced, in the code already
installed.** This release neither introduced that nor fixes it — it **discloses**
it, per node, and it is tracked as issue #161. The flag is the escape, not a
feature, and it is priced honestly: a declined node keeps its ceiling and its
skills by **giving up its agent**.

### Added

- **`--no-agent <name>` (repeatable, on `auto` and `chat`): decline ONE agent
  from auto-mapping and keep the rest.** `--no-agent-mapping` remains the
  all-or-nothing form. **What it costs is the agent**: a declined node is planned
  and run without it — no subagent persona, no agent-supplied prompt — and in
  exchange it keeps ceiling layer 1 (`--setting-sources ""`) and is activated
  like any other planned node, which is exactly the configuration (j) measured
  holding the scope ceiling and invoking the staged skill under an attributable
  name. This exists because measurement (j) changed what the opt-out is *for*: it
  used to be the remedy for a capability loss (a mapped node holds no `Skill`
  tool), and it is now also the only way to keep a node's declared scope
  enforced — an all-or-nothing switch carrying that weight prices one node's
  ceiling at every mapping the plan would have made. The **agent** is the unit
  because it is the only identifier that exists before the planner is paid: node
  ids are bought, agent names are your own files, and the plan prints the agent
  on the node line it took. The decline is applied after the single-candidate
  rule, never before it, so it can only ever remove a mapping — declining one of
  two ambiguous agents does not promote the other.

### Security

- **An agent-mapped node's declared scope is not enforced. This is shipped
  behavior, not something this release introduced or repaired.** Arm `G-T` ran
  the argv `runner.buildArgs` emits today for a mapped node — no staged plugin,
  no `Skill` in `--tools`, nothing this measurement proposes — and a node
  declaring `Bash(git *)`, unattended under `--permission-mode dontAsk`, ran an
  out-of-scope `touch` with `permission_denials: []`. The unmapped arm `G-ACT`
  denied the identical command and named it in its `permission_denials` record;
  the in-scope positive control `G-POS`, on the composite mapped argv, ran `git
  init` successfully, so this is a scope escape rather than the malformed
  ceiling probe this repo once mistook for a pass. **If you run `auto` with your
  own `~/.claude/agents`, this reaches the runs you have already made**: ADR
  0004's claim that an unattended `dontAsk` planned node declaring `Bash(git *)`
  cannot run an out-of-scope command does not hold for a mapped node, and has
  not since agent mapping shipped. What a mapped node can actually reach is
  **your own standing grants** — on the measuring machine `~/.claude/settings.json`
  allowed `Bash(*)` among 28 rules, which is what made the escape visible; a
  narrower settings file bounds it more narrowly. The engine's own guarantee is
  what is gone, not necessarily your machine's. It is not fixed here because `--agent` and
  layer 1 are mutually exclusive (ADR 0004 E2) — restoring the ceiling is a
  redesign of agent mapping, ADR 0017 §Compatibility's declined follow-up, now
  with a direct measurement behind it instead of an analogue. Tracked as **issue
  #161**; disclosed on the plan printout per mapped node, and in `README.md`,
  `docs/LIMITATIONS.md`, `SECURITY.md`, `DESIGN.md` and ADR 0017 (Decision §9).
- **The disclosure covers the whole surface a mapped node loads, not only the
  `Bash` scope half.** "Loads your settings" means the CLI's default sources —
  user, project **and local** — so the `.claude/` of the repository being worked
  in reaches such a node too. The same measurement showed a repository-committed
  `SKILL.md` invoked 3 of 3 unbidden and a repository-enabled plugin's skill
  firing; by the same loading, and marked **implied rather than measured**, that
  repository's project `CLAUDE.md` and its hooks reach it as well. Its **MCP
  servers do not**: `--strict-mcp-config` is a flag on the argv rather than a
  settings scope, and arrives with no `--mcp-config` beside it. The plan
  printout, `docs/LIMITATIONS.md` and `SECURITY.md` all say so, and the ceiling
  summary's other clause — "your CLAUDE.md, hooks and MCP servers are
  unavailable to them" — is now cancelled for mapped nodes in **two of its three
  parts**: their CLAUDE.md and hooks ARE available, the repository's included,
  while **MCP servers stay shut** on the argv's `--strict-mcp-config`. What is
  retired is a reassurance the argv does not keep, not the MCP guarantee it
  does.

### Changed

- **The plan printout no longer promises a mapped node's declared scope binds,
  and names what each mapped node lost, by node.** The retired clause was
  "(their declared tool list still binds)". Which tools *exist* is still bound;
  the scope inside them is not, because your standing permission grants load
  with your settings. In its place each mapped node gets its own line — no
  `Skill` tool, and a scope enforced only as far as your settings enforce it —
  the ceiling summary carries the same exception when the plan contains such a
  node, and the exclusion paragraph no longer calls lifting "unmeasured": it
  says lifting was measured and refused, and that the refusal was **not** about
  capability, since a user told "it does not work" would never think to check
  what their repository can supply.
  `docs/measurements/0017-lifting-the-agent-mapped-exclusion.md` is the record.
- **The remedy's own arm was run rather than inferred.** A review found
  `--no-agent`'s "attributable" claim rested on `ACT`, which ran only in the
  phase where the staged copy was the sole definition of its name. Arm `X-ACT`
  (3 spawns, $0.29, registered in its own commit before spawning and labelled
  post-hoc) re-ran that argv under the three-way collision: the staged copy won
  **3 of 3**, so `--setting-sources ""` bounds the definition search and the
  exposure is agent mapping's alone.

### Documentation

- **`README.ko.md` caught up with the measurement it was three claims behind
  on.** #160 rewrote the English README's agent-mapping and skills sections and
  left the Korean one describing the world before (j): it still promised
  *"선언된 도구 목록은 여전히 강제됩니다"* — the exact clause the plan printout
  retired — called the `--agent` + staged-plugin + settings combination *"아직
  한 번도 측정해보지 않은 조합"*, and told the reader *"노드별 opt-out은
  없습니다"* in the same release that ships `--no-agent`. All three now match
  `README.md`, including the measured breach and the repository-supplied
  configuration surface.

## [v0.5.5] - 2026-08-12

Nothing new to type here either. No flag, no command, no schema key. **Two** of
the three changes are one blind spot in different clothes: something a graph
could not see, and so could not be stopped by. `merge-shepherd` gains no node,
and no `result_matches` pattern in the repo changes; what changes is what its
two waits LOOK AT, and what they are allowed to call a timeout. They modelled
"is this PR ready" as one bot's opinion plus a check rollup and never read
`reviewDecision` or `mergeStateStatus`, so a **human** reviewer's
`CHANGES_REQUESTED` was invisible to the entire chain and the run **merged**
past it — a false GREEN rather than a hang, which is why it left no failed row
for anyone to report. `lint` gains the advisory for the same shape one level
down: a node declaring neither an `allowed_tools` grant nor a
`success_check.verify` has no mechanism of either kind that can observe a tool
denial, and measured over 164 nodes before it shipped it fired **62** times —
61 of them nodes reaching for tools they never declared, 23 of those `pr` nodes
told to `git push` and open a pull request while declaring nothing at all (the
62nd was this repo's own review node, fixed here rather than silenced). The
third change is the **mirror image**, not a third instance: nothing was hidden
from the graph, and everything was hidden from the author. A `use:` a graph
cannot reach fails loudly — it is a load error, not an unchosen option — and
still nothing in the product had ever said that where you save a graph decides
what it can cite. A fragment resolves against the graph file's own `fragments/`
sibling and nowhere else, so **86 of 87** lanes on this machine — 84 written
straight into `/tmp` — could cite nothing, and the corpus's zero adoption of
`use:` was reachability rather than preference. Reaching them cost **zero
lines** of resolution code: the boundary stays exactly as ADR 0013 wrote it,
`init` stops refusing a tree it could top up instead, and the rest is a
convention about where a graph is saved.

### Fixed

- **`merge-shepherd` no longer merges past a review it cannot see.** Both waits
  now project EVERY review with its author, and read `mergeStateStatus` and
  GitHub's `reviewDecision` alongside them. Until now
  `recheck` filtered the review list down to `coderabbitai`, so a **human**
  reviewer's `CHANGES_REQUESTED` was invisible to the entire chain:
  `ready-and-wait` passed (its condition named only the bot), `recheck`
  answered `RECHECKED <sha>` — green — the gate comment told the operator that
  review status was no longer theirs to confirm, and `merge` held a licence to
  `--admin` justified by a review that was "complete by construction", a
  construction with no human in it. The outcome was not a hang but a **merge**,
  which is why it never appeared in an incident log; it was found by tracing
  the chain (ADR 0021 §1). The same keyhole hid a conflicting PR:
  `mergeStateStatus: DIRTY` reached `merge`, failed there, answered `WITHHELD`
  — which PASSES — and ended the run green with nothing shipped.
  The review rules are written **per reviewer**, not over `reviewDecision`,
  which is reported rather than judged by: that field is PR-level, is never
  scoped to a SHA, and is not cleared by a `COMMENTED` review, so gating on it
  fails in both directions. At `ready-and-wait` it flips the instant CodeRabbit
  submits the `CHANGES_REQUESTED` that is this graph's ordinary path into
  `triage`, halting every normal run before its core automated step; at
  `recheck` it stays set over a review a later push superseded, naming an act
  that has already been performed and cannot clear it (PR #145, which merged
  correctly). So the bot's rule is SHA-scoped — its latest review on `head` is
  its current word — and a person's is not: theirs stands until that reviewer
  approves or a maintainer dismisses it, which is a different `unblock:` act.
- **`ready-and-wait` judged the check rollup by the name `test`.** `recheck`'s
  own comment has explained since 2026-08-09 why that is wrong — this repo
  carries three rollup entries, and a red one of the other two read as green —
  but the fix had only ever been applied to the newer node. Both waits now
  classify every entry.

### Not automated, deliberately — `merge-shepherd`

The graph names the act; it does not perform it. It does not resolve a review
thread (a GraphQL mutation needing `Bash(gh api graphql *)`, and a node closing
a reviewer's verdict on its own judgement — four times the operator read the
reason before closing, and once closing blind would have been wrong), it does
not post `@coderabbitai review`, and it does not sleep out a rate-limit window.
ADR 0021 §3 argues each.

### Added

- **`lint` and `run --dry-run` now warn when a node can observe no tool
  denial — it declares neither an `allowed_tools` grant nor a
  `success_check.verify`.** Advisory only: it never changes an exit code and
  never makes a graph invalid, for the standing reason a hand-written graph is
  your own reviewed artifact.

  The defect (issue #154) is that `allowed_tools` is the node's own grant, not
  a hint. A node that omits it inherits your Claude Code settings, so a tool
  you have not pre-authorised there is a tool the node cannot use — and
  nothing fails loudly. The subprocess explains the refusal in prose, exits 0,
  and a `result_matches` written for the happy path (`^DONE`) passes on that
  prose. The node is paid for, the ledger prints PASS, and the push, the `gh`
  call or the build never happened. Nobody who hits this learns anything from
  the run: the node "succeeded".

  The predicate is structural rather than a reading of the prompt. A node with
  a grant has authorised what it needs; a node with a `success_check.verify`
  has a check the *engine* runs, outside the node's own reply, so a denial
  that stops the work also fails the node. A node with neither has no
  mechanism of either kind. Two exemptions, because the warning's premise is
  false there rather than to quiet it: a gate node spawns no subprocess, and
  `permission_mode: bypassPermissions` grants every tool regardless.

  It was measured before it shipped, over the shipped graphs and fragments
  plus a 30-lane operator corpus — 164 claude nodes counted after fragment
  resolution, because that is the population the predicate is evaluated over —
  **62 hits**. Reading each one: 23 `pr` nodes told to `git push` and run
  `gh pr create`, 4 `push` nodes checked only for a `PUSHED|BLOCKED` token,
  9 measure/verify/accept nodes told to build a binary and write files, and
  25 review nodes whose prompts demand "verify by running commands, not by
  reading the diff". **61 of 62 were nodes reaching for tools they never
  declared**; noise was 1 in 62. Those 61 are the maintainer's own lanes (23 of
  them `pr` nodes that push and open pull requests while declaring nothing at
  all) — so the ratio is a statement about the graphs this project writes, not
  about somebody else's. The one noise hit was this repo's own
  `review-loop.yaml::review`, a pure judgment node — fixed in the graph rather
  than silenced, by declaring the read tools it reads the working tree with,
  because declaring is what the advisory asks of everyone else.

  One caveat the number does not carry: those 61 had never yet *failed* for
  want of a grant, because the machine that runs them pre-authorises broadly
  (`Bash(*)`). The finding is not that they were broken — it is that none of
  them could have told you if they had been.

  The warning names the fix, not just the absence: name the tools in
  `allowed_tools`, and where the work must be visible outside the node's own
  reply, add a `success_check.verify` command. A node that genuinely reaches
  for nothing declares that with an empty grant, `allowed_tools: []`, which
  the sweep reads as the author saying so (an absent key is no declaration).
  It is a declaration, not a sandbox: run-time behaviour is identical either
  way, since a hand-written node runs under your own settings by design.

### Changed

- **A latched condition is reported as itself, not as a timeout.** A poll is
  only honest over a *self-resolving* condition — one a machine already at work
  will clear with nobody doing anything. The other kind is **latched**: a review
  that requested changes, a workflow run awaiting a maintainer's approval, a
  required context with no reporter, a branch that conflicts with its base, a
  rate-limited bot that will not review again until asked. Both waits now
  classify before they poll, and answer `LATCHED <what>; unblock: <act>` at
  once. `LATCHED` fails its node on purpose, so the run halts and the act is on
  the first line of `<run-id>/failed/<node>.out`. ADR 0021 is the rule;
  `gh pr ready` in `ready-and-wait`'s step 1 was always its first instance.
- **`recheck`'s halting verdict is renamed** from `BLOCKED <sha>` to
  `LATCHED <sha> — <what>; unblock: <act>`, and re-defined. `BLOCKED` meant RED
  — "a judgment that something is wrong with the code" — which filed a workflow
  awaiting a click as a code defect, and filed four conditions that need a
  person as `UNSETTLED`, a word meaning *wait longer*. `triage` keeps its own
  `BLOCKED` for the different thing it means there ("I could not finish"), and
  the two verdicts no longer share a word. The pass/fail behaviour is
  unchanged: the token is absent from the pattern, which is how this graph
  halts on purpose.
- **`UNSETTLED` narrows** to "time ran out while something was still MOVING",
  and it still passes. Eight classes of condition that used to be able to reach
  it now halt instead.
- **`merge`'s `--admin` licence is narrowed and re-justified.** It may be
  reached only when the plain merge failed on protection or queue mechanics,
  `recheck` answered `RECHECKED` naming a mechanical `mergeable:` state
  (`BEHIND`, `BLOCKED`, `UNSTABLE`, `HAS_HOOKS`), AND that same line does not
  say `review_decision: REVIEW_REQUIRED` — the state where protection is
  holding the PR because nobody has approved it, which `mergeStateStatus`
  reports as `BLOCKED` like any other hold and over which `--admin` is exactly
  "a way past a review". `merge` answers `WITHHELD` there instead. The old
  justification — "the review is complete by construction (verify passed, CI
  and CodeRabbit concluded, comments triaged)" — is gone, because it was false
  about humans.
- **The diagnosis that survived is recorded where the next reader will look**:
  the graph's header, and ADR 0019 as a dated update — the ADR that was written
  about verdict grammar in 2026-08-04 while the second backlog item filed the
  same day, about a rate limit, held the general fact nobody generalized. It is
  narrower than the story it replaces, and that story is written down refuted
  rather than repeated: the three symptoms this was chased for do **not** share
  one cause (one rate limit that was never observed, one class of restarted
  checks `recheck` had already fixed and that was mostly self-resolving, and
  four halts whose verdict was correct and incomplete). What does hold is the
  keyhole above — both waits judged PR readiness by one bot's opinion plus a
  check rollup — and its worst outcome is none of those three, but the human
  review nobody found, which cost nothing anyone could count.
- **`graphs/review-loop.yaml`'s `review` node now declares
  `allowed_tools: [Read, Grep, Glob, "Bash(git diff*)", "Bash(git log*)"]`** —
  the same git reads the shipped review fragments grant for the same job.
  Behaviour is unchanged on a machine that already pre-authorises reading —
  `--allowedTools` adds a grant, it takes none away — but the node reads a
  working tree, so it says so.
- **README, README.ko and `docs/EXAMPLES.md` now say what `allowed_tools`
  buys you** at the first hand-written YAML a reader meets, and at the exact
  sentence in the auto/hand-written comparison where "keeps your settings"
  reads as a pure upside. It cuts both ways, and that is the half nobody was
  told. Their YAML examples declare grants too — a reader who copies the
  block above the paragraph should not then be warned about it.
- **`oh-my-graph init` tops a tree up instead of refusing it.** A target file
  that already exists is kept exactly as it is and reported as `kept`; only the
  payload files that are missing are written, and a second `init` over a
  complete tree writes nothing and exits 0. Before this, one existing file
  aborted the whole command — so a `go install` user who ran `init` between
  v0.4.1 and v0.5.2 had **no command at all** that could hand them
  `graphs/fragments/pr-publish.yaml`, which shipped at v0.5.3. The no-overwrite
  promise is stronger, not weaker: skipping modifies no existing file, so it
  cannot produce the half-replaced set the refusal existed to prevent; the
  write still uses `O_EXCL`; a failure still rolls back what that run created
  (`graphs/` included, when that run created it); and a kept edit is now named
  on stdout rather than inferred from a command that did nothing. Because a
  top-up can pair a file this release added with a kept copy of one it depends
  on, a kept file whose bytes differ from the binary's copy is marked
  `DIFFERS` and counted in the summary — otherwise the mismatch (a fresh
  template binding a `with:` key an older fragment does not declare) first
  appears as a load error naming a node, arbitrarily far from the `init` that
  assembled it. What refusing also bought, and is deliberately given up here,
  is a wrong-directory guard: `init` aimed at a directory that already held
  your own `graphs/` used to abort naming your file, and now writes the
  payload beside it and exits 0. The guard could not distinguish that mistake
  from the legitimate top-up it fires on, and the per-file `wrote` lines are
  the replacement — the list of what to delete is on screen.
- **Where a graph file is saved decides whether it can cite a fragment — and
  the product now says so.** A `use:` resolves against the graph's own
  `fragments/` sibling and nowhere else (ADR 0013 §Trust, unchanged), which
  means a graph written to a directory with no `fragments/` beside it — a bare
  `/tmp/lane.yaml` — can cite nothing. Measured against this machine's run
  corpus, that is **86 of 87** lanes, 84 of them directly in `/tmp`
  ([measurement](docs/measurements/0013-fragment-reach-is-decided-by-where-a-graph-is-saved.md)),
  so the corpus's zero adoption of `use:` was a reachability fact and not a
  preference. README, README.ko, DESIGN.md and the plugin agent brief state the
  consequence next to the rule, and the unresolved-fragment error now names the
  two fixes (author the graph in a directory that has a `fragments/` sibling —
  `oh-my-graph init <dir>`, then `<dir>/graphs/` — or put a `fragments/`, or a
  symlink to one, beside the graph) instead of restating the rule that already
  failed to help. Resolution itself is untouched: no search path, no flag, no
  embedded tier.

## [v0.5.4] - 2026-08-11

Nothing new to type. No flag, no command, no schema key — and both changes
here are the same question asked of two different bodies of graphs: what does a
graph owe the verdict its own nodes produce? The shipped review fragments pass
on **both** their verdicts, `CLEAN` and `FINDINGS:`, because a review's job is
to judge rather than to be clean — but nothing else in the engine reads a
verdict, so a `FINDINGS:` reply passed, the PR node below it opened anyway, and
the run ended green with the defect quoted in the PR body instead of fixed.
`backlog-batch`'s lane A now answers with mechanism instead of prose: its
review is narrowed to the clean verdict **and** carries the `feedback:` arc
that sends the findings back to the implementation, because a narrowed check
without an arc only turns the run where the reviewer did its job into the run
that reports FAIL. Lane B, `dev-review-pr` and `self-dev` keep the advisory
default — as a recorded decision now, said at each review node, and for the
last two also because their parallel review fan-out cannot hold an arc without
tripping ADR 0010's side-exit refusal. The same question, asked of a corpus
this repo does not ship: an operator's hand-written `review` → `apply` → `pr`
lane was proposed as a fifth entry in `graphs/fragments/`, and measured over
75 lanes against ADR 0013's own standard it does not survive. **Nothing was
extracted.** What the corpus does say about the shapes it copied *by hand* —
32 retyped verdict patterns, all 32 drifted — is the sharper finding, and the
better argument for `use:`.

### Changed

- **`backlog-batch`'s lane A now stops on review findings and re-runs the
  implementation with them. Lane B, `dev-review-pr` and `self-dev` behave
  exactly as before — deliberately, and each now says why at its own review
  node.** If you installed these graphs with `oh-my-graph init`, lane A is the
  one run you will see behave differently, and the new outcome is a
  `node_retried` event and a `feedback round 1/1` row rather than a failure.

  The defect (issue #151) was that a review's verdict reached nothing. The
  `review-style` and `review-security` fragments pass on **both** of their
  verdicts — `CLEAN` and `FINDINGS:` — because a review's job is to judge, not
  to be clean. But nothing else in the engine reads a verdict: `depends_on` is
  a success edge, and all three "the work was rejected" mechanisms — `retry`,
  `feedback`, `on_fail` — hang off *failure*. So a `FINDINGS:` reply passed,
  the PR node below it opened anyway, and the run ended green with the defect
  quoted in the PR body instead of fixed. No shipped graph had ever chosen
  otherwise, so the one graph shape the engine supports for this was
  undemonstrated.

  Gating is a **pair**, and lane A now ships both halves: `review-a`'s
  `success_check` is narrowed to the clean verdict
  (`result_matches: '^[*_`\s]*CLEAN\b'`, announced in the run's disclosure
  line like any override), and the same node declares
  `feedback: { rerun: dev-a, max: 1 }`, with `dev-a`'s prompt now reading
  `{{ feedback.review-a }}`. The arc is not decoration: a narrowed check
  *alone* would make the run where the reviewer did its job the run that
  reports FAIL, with the lane discarded and nothing repaired — the same
  mistake this project already closed for merge-shepherd's `WITHHELD`. With
  the arc, findings send the lane back through `dev-a → e2e-a → review-a`
  once, and a second round that comes back clean ends the lane **green with
  the defect fixed**. Only an exhausted loop FAILs, which is an honest report
  of a finding nobody repaired, and the graph's `on_fail: continue` keeps the
  other lane running. The price is in the header where the other rules are:
  worst case `(1 + max) × 3` = **6 node runs** for lane A, up from 3 — and
  that formula counts rounds, not attempts, so `e2e-a`'s inherited
  `retry: { max: 1 }` can add one run per round on top of it (8 in the true
  worst case). `max: 1`, not 2, because an unattended batch buys one repair
  round and the second belongs to a human who has read the first.

  Lane B is left advisory *as a decision* rather than as an unexamined
  default — a docs review's findings reach the draft PR body, which is where a
  human reads them, and a wording flag does not earn a second dev round — so
  one file now teaches both dispositions. `dev-review-pr` and `self-dev` stay
  advisory too, and for them it is also structural: their two reviews fan out
  of one `e2e`, so any feedback body reaching a review contains `e2e` while
  the sibling review depends on it from outside, and ADR 0010's side-exit rule
  refuses the graph at load (`feedback body has a side exit: "review-security"
  depends on body node "e2e" but is outside the loop`) — measured on both
  templates. Serializing the reviews to make room for one arc would spend the
  parallel fan-in those templates exist to demonstrate and still leave the
  other review ungated.

  What a green run of an advisory review still does **not** tell you is that
  the diff was clean; `docs/LIMITATIONS.md` ("A PASS row does not say which
  outcome passed") now names the review fragments as the asymmetric case, and
  says what a caller does about it. `internal/graph`'s
  `TestAGatingReviewCarriesItsRecoveryArc` keeps the pair from coming apart: it
  matches a realistic `FINDINGS:` reply against the *effective* pattern of
  every node that spliced a `review-*` fragment and fails any whose pattern
  rejects it without a `feedback:` arc — behaviour, not authoring form. ADR
  0010 carries the decision and the reasoning for why this is a test over
  `graphs/` rather than an eighth load rule.

### Documentation

- **The operator lane corpus has no extractable fragment — NO EXTRACTION,
  measured over 75 lanes (#150).** A prior pass proposed shipping the
  operator's hand-written lane scaffold (`review` → `apply` → `pr`, with a
  worktree) as a fifth entry in `graphs/fragments/`. Held to ADR 0013's own
  standard over this machine's run corpus — 210 run directories deduplicated
  by resolved graph JSON, of which **75 distinct lane graphs** carry a `pr`
  node and **33** carry the full three-role scaffold (40 have no `apply`, 28
  no `review`) — it does not survive, so **nothing was extracted** and the
  conclusion is what ships:
  `docs/measurements/0013-lane-corpus-has-no-extractable-fragment.md`, with
  ADR 0013 and DESIGN.md carrying the verdict. Three independent reasons, any
  one disqualifying. What repeats is *wiring* — `worktree`, `cwd`, the
  `depends_on` chain and the ids — which §Semantics makes a load error inside
  a fragment; what would be left to carry is `type` and a timeout. The one
  candidate whose *prose* repeats hard enough (35 `apply` nodes, 9 distinct
  texts, the top two accounting for 26 of 35 and sharing **82%** of their
  words by Jaccard) declares `result_matches` **0 of 35**, a verdict-first
  clause **0 of 35** and `allowed_tools` **0 of 35** — so both halves of the
  verdict convention *and* the grant would have been authored rather than
  extracted, which is designing a new node and calling it an extraction. Its
  second sentence keys off a `NO FINDINGS` contract neither shipped review
  fragment emits (they answer `CLEAN` / `FINDINGS:`), so it would have shipped
  the silent mismatch beside the fragments it sat next to, and no shipped
  template has an `apply` stage to cite it (`adr-driven-dev`'s three are the
  intra-file case, and overlap the corpus text by **13%** on the same Jaccard).
  And the corpus is a consumer, not a supplier: `result_matches` is declared
  by 0 of 35 `apply`, 0 of 47 `review` and 0 of 75 `pr` nodes, and `use:`
  appears **zero** times.

  Not innocent of the convention, though, which is the finding that decides
  it: **32** of those lanes' 349 nodes *do* declare a `result_matches` — all
  outside the three scaffold roles, every one a hand-retyped `e2e-verify`
  pattern, and **all 32 drifted** from the pattern that fragment ships. 19
  dropped to a bare `PASS`, which — since `result_matches` is a *search* —
  passes on *"the suite did not PASS"*; 7 kept the head anchor and lost the
  tail; 6 lost the emphasis class and take a false FAIL on `**PASS**`. A
  further 16 nodes are *named* after shipped fragments and carry no pattern at
  all. The shapes were not unknown to these lanes — they were retyped, and
  retyping lost the anchors, which is what `use:` exists to make impossible.
  Also recorded: a caveat on ADR 0013's own longest-common-suffix metric,
  which measures tail agreement and so understates convergence on prompts that
  diverge mid-body (8 words of suffix here against 82% word agreement) — the
  two metrics do not convert, and the document says so where it would
  otherwise have compared them.

- **`docs/LIMITATIONS.md` is re-stamped v0.5.3 → v0.5.4, and the tracker
  sentence v0.5.3 wrote is corrected: one gap now has an open issue behind
  it.** That release dropped a promise the file could not keep (*"each tracked
  as an issue"*) and replaced it with a measurement — `gh issue list --state
  open` *"returns nothing, and has since 2026-08-09"*. #151 opened
  2026-08-10, so the replacement went stale in a day, and the same principle
  applies to it: a version bump on a stale claim dates a lie forward. #151 is
  not an unrelated open issue, either — it is behind the review-fragment half
  of *"A PASS row does not say which outcome passed"*, the gap lane A's arc
  answers for one graph while `dev-review-pr` and `self-dev` stay advisory by
  decision, so the file now names the issue, the gap it sits under, and which
  part of it this release did not close. One `v0.5.3` in the file does **not**
  move: *"the fix ships in v0.5.3"* is provenance for the env-scrub fix,
  naming the release that first carried it.

## [v0.5.3] - 2026-08-10

Nothing new to type. No flag, no command, no schema key — every change here
corrects something already shipped. The one that matters most is the guarantee
CLAUDE.md leads with: `internal/childenv.Scrub` compared environment keys
exactly, and native Windows resolves them without regard to case, so a
lowercase `anthropic_api_key` walked straight through the scrub and billed the
run to the metered API that README and SECURITY.md told the user was inside
their subscription. Matching is `strings.EqualFold` now, unconditionally rather
than behind a `GOOS=windows` tag, so the Linux CI that runs every `make test`
exercises the rule that carries the promise. Beside it, `merge-shepherd` stops
asking the operator to perform the wait the graph itself skipped — a `recheck`
node polls the **final** SHA after triage pushes a fix, and answers in three
values so "still pending" is neither "green" nor "red". The plan printout stops
telling the reader of an agent-mapped node that it "already sees your real
skills": 10 real spawns say it carries no `Skill` tool at all and can therefore
invoke nothing, staged corpus or your own. `serve` names the build that is
answering. And "ADR 0016" resolves to one file again.

### Fixed

- **`merge-shepherd` waits for the checks its own fix restarted, instead of
  asking the operator to.** The chain was
  `verify → ready-and-wait → triage → approve-merge → merge`, with the CI and
  CodeRabbit wait sitting *before* triage. When triage pushed a fix, GitHub
  restarted the `test` check and sent CodeRabbit back for an incremental
  review — both after the wait had already gone by — so `merge` met pending
  checks on a SHA nothing had checked but triage's own `make ... local`. The
  graph knew: the comment above `approve-merge` named the gap and mitigated it
  by asking the human to *"confirm CI and review status on the FINAL SHA
  yourself before approving"*. That mitigation failed five times between
  2026-08-04 and 2026-08-08, and the loud shape was the rare one. Three times
  `merge` met the review triage's own push had restarted and answered
  `WITHHELD` — which *passes*, so the run ended **green having merged nothing**
  (run `20260804-170325`, PR #111, and `20260807-154947`, PR #137, both on a
  re-review still `PENDING` on the triage commit; `20260807-144230`, PR #134, on
  a *new* `CHANGES_REQUESTED` against it). Once it failed in this node's
  characteristic way — waited in the foreground, ran out of turn, and answered
  with a promise (*"checks are still running … waiting in the foreground until
  they conclude"*), which the anchored verdict correctly rejected, halting the
  run (`20260808-004132`, PR #137). And once the same promise **passed**,
  because it predates the anchor: `merge`'s `success_check` was still
  `exit_zero` alone (`20260804-143531`, PR #107, *"CodeRabbit's re-review is
  mid-flight … poller armed"*).

  The chain is now `triage → recheck → approve-merge → merge`. `recheck` polls
  synchronously under its own 20m timeout, exactly as `ready-and-wait` does and
  for the same reason (a node that backgrounds a poll has ended its turn, and
  its verdict is an interim report); the timeout outlasts the ~17 minutes of
  polling the prompt budgets, because a node killed by its own timeout produces
  no verdict at all and discards the run. It judges the **final** SHA and names
  it, reading everything from one `gh pr view --json
  headRefOid,statusCheckRollup,reviews` under a `--jq` projection — `headRefOid`
  is the final SHA, the rollup is that same commit's, and each review carries
  the `commit.oid` it was submitted against, so "CodeRabbit reviewed the final
  SHA" is a comparison rather than an inference. The projection is not
  cosmetic: raw `reviews` carries every review *body*, which measured 6.8 KB
  per read against 619 B projected, on the one node whose failure mode is a
  degraded interim reply. Two rules are stated over the data rather than over
  one check: green requires **every** entry of the rollup to be finished and
  good (`COMPLETED` with `SUCCESS`/`SKIPPED`/`NEUTRAL`, or a status context in
  `SUCCESS`) — this repo's own rollup has three entries, and naming one of them
  would have reported a red `stress` as green — and CodeRabbit's word is its
  **latest** review on that SHA by `submittedAt`, because a PR routinely
  collects several against one commit and a `CHANGES_REQUESTED` after an
  `APPROVED` is the bot changing its mind. `TRIAGED 0` short-circuits the wait
  only when that first read is *already green*: nothing was pushed, so no check
  will restart and polling would spend the whole timeout on a state that cannot
  change. A count of zero says nothing about the checks themselves, so pending
  or red entries — and a final SHA CodeRabbit has not reviewed yet — poll on
  exactly as they would after a push. Its grant is
  `Bash(gh pr view *)` and `Bash(sleep *)` — narrower than `ready-and-wait`'s
  `Bash(gh *)`, and there is no mutating form of `gh pr view` left to narrow
  away.

  **The verdict is three-valued, and that is the point.** `RECHECKED <sha>`
  (both concluded green) and `UNSETTLED <sha>` (still pending when the timeout
  arrived) pass; `BLOCKED <sha>` (concluded red) is written by the prompt and
  matched by nothing, so red checks halt the run *before* the gate — the same
  shape as `triage`'s `BLOCKED`. Collapsing the third outcome into either of
  the others lies: into `RECHECKED` it merges a PR nothing has checked, into
  `BLOCKED` it discards a paid pipeline over checks that were merely slow.
  `merge`'s `WITHHELD` is kept as the **fallback** for `UNSETTLED` alone,
  rather than the routine answer to pending checks (ADR 0019 §5).

  **What the third verdict costs, stated plainly**, because the shape of the
  win is easy to overstate: the case where the checks outlast the wait ends the
  run **green** via `UNSETTLED → WITHHELD`, having merged nothing — but only if
  the operator approves the gate over it; rejecting the gate is a ledger FAIL,
  so the green path is the approved one. That is not
  a state this change introduced — it is the state three of the five hits above
  already reached, by way of `merge`'s own `WITHHELD`, and the change is that
  the fact now has a name, a SHA and a place in the chain instead of being
  discovered at merge time. The green-run-merged-nothing outcome is made
  *rarer* and *visible*, not removed; the common case, where restarted checks
  conclude in a few minutes, is what genuinely improves — those runs now merge
  where they used to withhold. What is contained is the expensive half:
  `merge` answers `WITHHELD` to anything not beginning `RECHECKED`, so an
  `UNSETTLED` written without waiting costs an operator's glance and a refused
  merge, never a merge of unchecked code. Both graph header and DESIGN.md say
  this in the same words.

  **Why an ordinary node and not a `feedback:` arc.** Both halves were checked
  against the code, not just the ADRs. An arc fires only on a *judgment failure
  of the declaring node* (`schedule.judgeFeedback` returns early unless
  `node.Feedback != nil` and `isJudgmentFailure(cause)`) — but the event that
  must re-open the wait is triage **succeeding** with a push, and a PASS fires
  nothing. And ADR 0010's load rule 4 forbids a gate anywhere in a loop body
  (`graph.validateFeedback` rejects `member.Type == TypeGate`), so an arc aimed
  back past `approve-merge` would not load at all. A wait that must happen every
  time a fix lands is not failure recovery; it is a step, so it is a node.

  The gate comment no longer asks for the check — it states what `recheck`
  found and what to do about it (on `UNSETTLED`, rejecting is cheaper than
  approving into a `WITHHELD`). One seam is documented rather than closed: an
  incremental review of triage's own fix that merely `COMMENTED` passes
  `recheck` untriaged, since there is no arc back to `triage` — those comments
  reach the operator at the gate and nowhere else. `BLOCKED` halting while
  `UNSETTLED` passes is likewise now an argued decision rather than an
  omission: a red conclusion judges the code, and there is nothing to decide
  at a gate over it; a timeout judges nothing, so it is the operator's call.
  `TestRecheckVerdictIsThreeValued` pins the chain, the grant, the timeout
  against the prompt's loop budget, and all three verdicts, including that
  `BLOCKED` does *not* match and that neither passing token is reachable
  behind preamble.
  DESIGN.md's "Verdict patterns" gains the three-outcome shape and the rule it
  bends: a state word is admissible as a verdict only when the state is an
  outcome and something downstream bounds a premature one.

- **The env scrub now matches keys without regard to case, so the one
  load-bearing guarantee is true on every platform the binary runs on.**
  `internal/childenv.Scrub` compared keys exactly (`key == scrubbed`). Windows
  resolves environment variable names case-insensitively, so a child spawned
  there read `anthropic_api_key` as the same API-billing switch as
  `ANTHROPIC_API_KEY` — and that spelling walked straight through the scrub.
  The consequence was not cosmetic: a **metered API bill on a run README and
  SECURITY.md told the user was inside their subscription**, which is the exact
  failure the scrub exists to prevent. `docs/LIMITATIONS.md` disclosed it as a
  best-effort Windows caveat; a limitations bullet is not containment for the
  invariant CLAUDE.md leads with, so it is closed instead of documented.
  Matching is now `strings.EqualFold` on the whole key.

  **Unconditional, not `GOOS=windows`-tagged, deliberately.** A build-tagged
  variant would put the project's load-bearing guarantee on a code path this
  project's Linux CI can never execute — the same shape as the untested
  `shell_windows.go` / `procgroup_windows.go` paths, and how the hole survived
  in the first place. One rule that every `make test` on every platform
  exercises is worth more than a platform-exact one nobody runs. The cost on
  unix, where case genuinely distinguishes variables, is that a variable
  deliberately named as a case-variant of a billing key is also deleted;
  nothing reads it there, so nothing breaks.

  **Whole-key semantics are unchanged.** The doc comment's deliberate promise
  that `ANTHROPIC_API_KEY_BACKUP` survives still holds, and so does
  `anthropic_api_key_backup` — folding was applied to the key comparison, not
  loosened into a prefix match. No variable was added to the scrubbed set, and
  no exec seam's call site changed: all four already route their child env
  through `childenv.Scrub`, so all four inherit the fix.

  Asserted by `TestScrub_MatchesKeyCaseInsensitively`, which runs on Linux CI
  like every other test: revert `EqualFold` to `==` and its six case variants
  (lowercase, mixed, and partly-lowered spellings of both variables) survive
  the scrub and the test fails. `TestScrub_MatchesOnKeyNotSubstring` gained two
  case-folded survivors to pin that the prefix boundary did not move.
  `README.md`, `README.ko.md` and `SECURITY.md` keep their unconditional
  sentences — they are now true — and `docs/LIMITATIONS.md` drops the
  case-sensitivity bullet, leaving native Windows with two caveats (`cmd /c`
  verify syntax, no tree-kill) rather than three.

### Changed

- **`serve` states which build is answering.** Both pages carry the serving
  binary's identity in the footer — `v0.5.2 (cef30c6, built 2026-08-09 14:02)`
  — rendered once per process beside the gate token. The report behind it was
  *"serve dies silently and a stale binary holds the port"*, and **both halves
  are false**: `serve` reports a bind failure by name and points at `--port`,
  and a run's embedded live view binds port 0, so it cannot hold a fixed one.
  What actually happened is that a `serve` started two days earlier was still
  running, still serving the code it was compiled from, while
  `bin/oh-my-graph` had been rebuilt many times underneath it — which from a
  browser is indistinguishable from the new build misbehaving. Nothing was
  silent except the version. The label carries the VCS revision the toolchain
  stamped **and** the running executable's own mtime, because the version alone
  cannot separate two builds of the same tag and the revision is absent more
  often than it looks: `-buildvcs=false`, a proxy module build, and — measured
  here on go1.26.5 — a build from a linked git worktree, which is how this
  project's own graph lanes build. Read once per process, never per request:
  `go build -o` replaces the file at that path, so a later stat would report
  the build that replaced this one. That is `sync.OnceValue` inside
  `buildTime`, not a convention the two call sites keep — `Dashboard.serverFor`
  already constructs a server per request, one line away from reintroducing the
  confusion the label exists to end, and no test would have gone red. No
  dependency, no fifth exec seam, CSP unchanged.
- **The PR node is one shape, so it is a fragment now
  (`graphs/fragments/pr-publish.yaml`, ADR 0013).** A proposal to make
  `verdict:` a first-class schema key raised the prior question — before this
  change, 22 of the repo's 31 `result_matches` declarations repeated one of
  four patterns, and only three lived in fragments. Are the other 22 outside
  because they *cannot* be, or because nobody tried? Measured, by grouping
  every shipped node under its verdict pattern and comparing prompts
  word-for-word (longest common suffix, insensitive to line rewrapping): the
  five `PR <url>` nodes share **83 words, 75% of the shortest prompt**, and
  four of them declare the same grant, mode, handoff and `success_check`. The
  five-word claim in ADR 0013's Migration section — that `pr`, like `dev`,
  "diverges more than it shares" — was never measured and is wrong for `pr`.
  So `self-dev`'s `pr`, `dev-review-pr`'s `pr` and `backlog-batch`'s
  `pr-a`/`pr-b` now cite one fragment, binding a single substitution point
  (`publish`: which branch, DRAFT or ready, and a body naming graph-local node
  ids — wiring, the `evidence` precedent). **No shipped graph changes what it
  does:** every binding carries its graph's own head verbatim, so the four
  resolved prompts are byte-identical to the ones they replaced, no using node
  overrides a key, and the blast-radius goldens did not move.

  What was left, and why it decides the schema question: the other three
  repeated patterns do not group by *node*. The six nodes declaring
  ``^[*_`\s]*DONE\b`` — a repo-specific implementer, a docs-lane implementer, a
  feedback-loop implementer, an ADR-feedback applier — share **zero** words of
  prompt and carry four different tool grants; the `FINDINGS:`/`CLEAN` rounds
  in `adr-driven-dev` share 21% with the review fragments and hold `Grep`/`Glob`
  those fragments deliberately refuse. A fragment is a node's behavior, not a
  paragraph. `adr-driven-dev`'s `finalize` shares the PR node's 83 words and
  stays inline too: it also applies the last review's flags and gates on an
  engine-run `make local`, which is a second job and a wider grant.

- **An agent-mapped planned node cannot invoke a skill, and every place that
  said otherwise is corrected (ADR 0017, #130).** The plan printout used to
  close its exclusion line with *"that composite is unmeasured; it already sees
  your real skills"*. That is a capability claim and it is now measured false:
  **10 real spawns, $2.41, claude 2.1.226** (8 pre-registered, plus a 2-spawn
  user-scope arm added on review), judged only by a raw
  `{"type":"tool_use","name":"Skill"}` record in the node's own transcript and a
  planted skill's marker file. Told outright to use the skill, a node fired
  **0 of 3** under the argv `runner.buildArgs` really emits for an agent-mapped
  node; the same argv with `Skill` appended to `--tools` and nothing else
  changed fired **3 of 3**; with the skill in `~/.claude/skills` alone rather
  than in the project, 0 of 1 against 1 of 1; `permission_denials` was `[]` in
  all ten — the tool is not denied, it does not exist. So the exclusion is
  **total**: such a node reaches neither the staged corpus nor your own
  installed skills, even though its settings load. It is also concentrated,
  because agent mapping runs first and matches on the same signal activation
  would — the design, doc and review nodes are exactly the ones it takes. The
  printout now states that cost once per plan — including when *every* planned
  node is agent-mapped, the case where activation turns itself off and the hole
  is total — and names `--no-agent-mapping`, which gets a node out of the
  exclusion by turning agent mapping off for the whole run; there is no
  per-node switch. `docs/measurements/0017-agent-mapped-nodes-cannot-invoke-a-skill.md`.

  **The exclusion itself is kept**, deliberately and with the measurement in
  hand: the `--agent` + `--plugin-dir` + settings composite is still unmeasured,
  and the staged plugin's no-collision argument rests on layer 1 being `""`,
  which is false for precisely these nodes. Lifting it is gated on ADR 0017's
  new measurement **(j)** — the composite, run under the same discipline, with
  ADR 0004's E1 ceiling arm and a plugin-name collision arm — and no behaviour
  changes here beyond what the plan prints.

- **The #103 test fixtures carry neutral names (#140).** The unisolated-checkout
  tests reproduced the reported scenario using the reporter's own repository
  names, branch names, node ids and goal text. The shape is what those tests
  assert; the identifiers were the reporter's employer's and have no business in
  a public tree. Renamed to `deploy-config`/`search-index`,
  `deploy-impl`/`index-impl`, and a generic branch and goal. No assertion
  changed meaning — every one of them is about the scan's structure, not about
  what the strings say.

### Documentation

- **ADR 0018's compliance baseline is taken, before the clause it is a baseline
  for exists — 0 of 6 (#103).** §Falsification pre-registered a compliance
  number and warned that shipping §6's planner advisory first would destroy the
  status quo's version of it permanently. It is taken: over **6 real `auto`
  runs** and 18 qualifying nodes, **0 of 6** nodes that moved a foreign
  checkout's HEAD isolated themselves first — zero `git worktree add` and zero
  `git clone` across the whole sample, which is #103's collision shape six times
  out of six. All three pre-registered readings ship rather than the flattering
  one (headline **0/6**, strict-literal **0/18**, lenient-literal **12/18**, the
  last stated as explicitly *not* a compliance figure), because the metric is
  silent on a node that moves no HEAD; the goal-only stratum did not arise, so
  this is a prompt-mention population by construction, and the two nodes whose
  prompts never named the foreign checkout are excluded and said so.
  **§1 is not built and the decision does not move.** A baseline is
  advisory-free — there was no instruction here to disobey, so however low the
  number reads it cannot conclude that §6's advisory failed on its own terms.
  What the sample does establish is where to aim: in **6 of 6** the offending
  `checkout -b` was written into the node's prompt by the *planner*, not
  improvised by the node, and node compliance with an instruction never given
  was always going to read 0%. Raw transcripts are deliberately not committed —
  a node's system prompt carries the operator's whole local skill corpus and
  this repository is public — so what is archived is what the ADR asks a sample
  to preserve: per-node command lists, prompts, invocation roots, captures, the
  sealed pre-registration and the scripts, with `$HOME` scrubbed and every
  measured path a throwaway `/tmp` fixture.
  `docs/measurements/0018-unisolated-compliance-baseline.md`.
- **The retry ADR is renumbered 0016 → 0020, so "ADR 0016" resolves again.**
  v0.5.0 recorded the collision and deferred the repair — *"renumbering is its
  own change, and a link that resolves today should not be broken by a version
  bump … until one of them is renumbered"*. This is that change, and it is the
  cheaper of the two directions by a wide margin: the build-evidence record is
  cited by bare number dozens of times across the code, the retry record by
  four paths and a dozen prose mentions, so the retry record moves and every
  remaining bare "ADR 0016" is correct where it stands. Every citation was
  read, not pattern-replaced — the two records both have a §3 and a §6, and
  `scheduler.go`'s *"a retry starts cold … §6"* and `passProvenance`'s §6 are
  different documents. Renumbered:
  `docs/adr/0020-a-retry-carries-the-attempt-it-is-repeating.md`, carrying a
  dated note about where it came from; updated: README, README.ko, DESIGN.md,
  RUN-FEED.md, ADR 0010 and 12 Go files. ADR 0017 §2 and ADR 0018 §1, which
  each had to disambiguate mid-sentence in prose, now just cite the number.
  Earlier CHANGELOG entries are history and keep the number they were written
  with; the v0.5.0 bullet that recorded the collision now records its
  resolution too.
- **`docs/LIMITATIONS.md` is re-stamped v0.4.1 → v0.5.3, and stops promising a
  tracker it does not have.** The file said its gaps were *"each tracked as an
  issue rather than left as prose"*; `gh issue list --state open` returns
  nothing. The promise is dropped rather than replaced — this file *is* where
  they are tracked, and the issue numbers in it name the closed issue each gap
  was carved out of, which is provenance, not a tracker. Each stamped section's
  claims were re-read before the stamp moved rather than after, on the
  principle that a version bump on a stale claim dates a lie forward. Two moved:
  #103's now records the ADR 0018 baseline taken 2026-08-09 (**0 of 6**,
  pre-§6-clause) instead of describing that measurement as outstanding, and
  #11's *"skill and slash-command surfaces are not enumerable"* is scoped to the
  ceiling flags — v0.5.2 is the release that bounds skill surface by a different
  mechanism and prints the whole staged corpus, size and SHA-256, before the
  run. The same sentence in `SECURITY.md` is narrowed with it; it had drifted
  there too.
- **DESIGN.md points at `docs/LIMITATIONS.md`**, from the MVP DEFERRED list —
  the place a reader of the spec asks what is not here. Deliberately *not* a
  new `## Non-goals` section: the boundary already lives in three documents,
  and a fourth home for it is a drift generator.
- **`README.ko.md` carries #144's correction.** The Korean README still said
  the agent-mapped exclusion was the trade `agent:` has always made. It is not:
  an agent-mapped planned node holds no `Skill` tool, so it invokes no skill at
  all — not the staged corpus and not the user's own, even though its settings
  load. The measured paragraph (10 spawns, 0-of-3 vs 3-of-3, 0-of-1 vs 1-of-1
  at user scope), the concentration on design/doc/review nodes, and
  `--no-agent-mapping` as the run-wide switch are now in the translation, and
  the tool-ceiling parenthetical no longer implies those settings buy a skill.
- ADR 0013 gains the measurement above as a dated Migration update, and
  DESIGN.md's "Verdict patterns" gains the boundary it establishes: reuse
  deduplicates a verdict rule exactly as far as a node shape reaches, and no
  further — including for `coordinator.plannedVerdictPattern`, which is not in
  a graph at all but a Go string rendered into the planner's prompt, out of
  reach of any graph-side mechanism — and therefore pinned to the `e2e-verify`
  fragment's identical `result_matches` by a test instead. The clause sweep
  (`grep -c "Anything you need to qualify"`) is restated as what it counts:
  **26 declarations covering 33 runtime nodes**, since a fragment states the
  clause once for every node citing it. That sweep read 25/32 when the boundary
  was written; `merge-shepherd`'s new `recheck` node, above, is the 26th
  declaration, and DESIGN.md and the test that pins it ship the same pair.

## [v0.5.2] - 2026-08-08

Nothing new to type. No flag, no command, no schema key — every change here
corrects something v0.5.1 already shipped. Skill activation stops being a
mechanism with an unexplained yield: 44 real spawns say the 1-in-7 was a
threshold on how directly a description's trigger language matches the task,
not a verdict that nothing in the corpus fit, so an activated node's prompt now
carries one fixed sentence saying a corpus exists. The "fit" reading an earlier
draft of that entry attached to the same data is **retracted inside it**,
because the arm run to confirm it — a real, topical description alone in the
corpus — was pre-registered at 3 of 3 and came back 0 of 3. `lint` and
`run --dry-run` stop losing every advisory when the graph arrives over a pipe.
And every shipped verdict prompt now names where a caveat goes, after a `merge`
node reported FAIL over a merge that had landed: ADR 0019 keeps the anchor that
rejected it, and makes that one node's re-run cheap instead.

### Changed

- **Why v0.5.1's skill activation fired once in seven — measured, attributed,
  and answered with one sentence (ADR 0017 measurement (i), #130).** v0.5.1
  shipped activation wired, disclosed, and recording **1 `Skill` invocation
  across 7 activated planned nodes, 0 in the pre-registered run**, with the
  cause unknown. It is now known, from **44 real `claude -p` spawns** ($7.28,
  claude 2.1.223 then 2.1.224 / macOS) reproducing the argv an activated
  planned node receives — `-p`, `--output-format json`, `--permission-mode
  dontAsk`, `--setting-sources ""`, the staged `--plugin-dir`, `--allowedTools`
  (the node's own), `--tools` (those plus `Skill`), `--strict-mcp-config`,
  `--disallowedTools`, `--session-id` — and judged only by a `tool_use` record
  named `Skill` in the node's own transcript, **with the skill it names**, or by
  a planted skill's marker file appearing on disk. Never by asking a model what
  it can see. Every arm, every spawn, both pre-registrations, the runner
  scripts and the prompt files are in
  `docs/measurements/0017-skill-activation-yield.md` and the `probes/`
  directory beside it.

  | arm | task | corpus | sentence | fired |
  |---|---|---|---|---|
  | A | write `design.html` (planner register) | 35 **real** skills | no | **0 of 9** |
  | B | *the same prompt bytes* | 35 real | yes | **8 of 9** — all 8 chose `html-artifact` |
  | H | *the same prompt bytes* | 35 real + 1 **planted** trigger description | no | **3 of 3** |
  | L | *the same prompt bytes* | **1 real**: only the `html-artifact` B chose | no | **0 of 3** |
  | J | a task no skill fits | 35 real | yes | **0 of 3** (without: **0 of 3**) |
  | K | a `PASS`/`FAIL`+list output contract | 35 real | yes | **0 of 3** (without: 0 of 1) |

  A↔B varies one sentence, A↔H one added description, A↔L the corpus by
  subtraction, J and K the sentence alone. Other arms are **controls, not
  comparisons**: naming the skill fires 1 of 1 on both corpora, a planted
  trigger description fires 5 of 5 on its own task and corpus, the ceiling
  probe and its in-scope twin bracket layer 1.

  **Reach is settled and (i) is answered:** the staged descriptions do arrive
  at a `-p` node under layer 1 = `""` and are matched there (H, and 5 of 5 on a
  task whose planted description fits), so the ~6,008 tokens per invocation buy
  a block the model reads.

  **The cause is a threshold applied without deliberation, not a verdict that
  nothing fit.** An earlier draft of this entry called the 1-of-7 "a FIT
  number"; that is **retracted**. Reading which skill each spawn actually named
  killed it: all 8 of arm B's activations chose `html-artifact`, one of the
  user's **own** skills — the very one acceptance run 2 pre-registered as the
  expected match, sitting unconsulted in all 9 arm-A spawns. And arm L, run
  after the review that caught this, shows that same real description **alone
  in the corpus still does not fire unaided** — 0 of 3 against a
  **pre-registered prediction of 3 of 3**, recorded as wrong, with a 1-of-1
  positive control proving the corpus loaded. So a description written as the task's
  trigger clears the gate unaided; a real, genuinely topical, broader one does
  not — until one sentence asks for a deliberate look, at which point the model
  picks it unanimously. J bounds that: the sentence does not manufacture a fit
  where none exists.

  So `auto` now appends exactly one fixed sentence to an **activated** node's
  prompt, at the exact bytes measured:
  *"A corpus of procedures is available through the Skill tool; consult it if
  one fits this task."* It names no skill and no directory, so it announces
  **that** a corpus exists and never **which** one to use — the choosing stays
  in the node's own model, at run time, through the CLI's description gate.
  The `MEASURED YIELD` block `auto` prints before every run is rewritten to
  match: where v0.5.1 quoted the unexplained 1-in-7, it now cites these 44
  spawns — 0 of 9 unaided, 8 of 9 with the sentence — names the record file, and
  still says plainly that whether the **work** is better is not measured, at
  $0.205 a spawn against $0.134.

  **What this is still not known to buy, and what it costs.** On the one task
  where the deliverable could be checked mechanically, arms A and B are
  indistinguishable — 6 of 6 met every structural requirement of the node's own
  prompt and none wrote outside its cwd — while B's mean spawn cost **$0.205
  against A's $0.134**. That is ADR 0017's measurement (e), still unanswered;
  it was blocked on having nodes that activate at all, and this is what
  unblocks it. Arm K is where the sentence is measured **not** to work: a
  verification node's output contract moves nothing, with it or without.

  **Ruled out, with counts.** Tool starvation: 0 of 35 corpus skills declare
  `allowed-tools`, so no skill can request a tool at all here, and every
  comparison in the table holds the node's tools constant — A↔B varies one
  appended sentence, A↔H one corpus entry — so the 0-vs-fired splits are not
  tool differences. (`PREREG.md`'s cheaper version of that discriminator instead
  compared the one node that activated against two that did not; run 1's
  declared tools were never recorded, so **that** comparison is not established.
  The sealed pre-registration is left as written and the measurement record
  carries the erratum.) Corpus size: the gate fires
  against 36 staged skills — and arm L shows shrinking the corpus to 1 does not
  fire it, so size is not the lever in either direction. The agent-mapped
  exclusion: real, and it made `architecture-design` unbindable in both of run
  2's plans — but run 1 had **zero** exclusions and still scored 1 of 4, so it
  is not what drove the aggregate. **Not attributed:** whether the 6 non-firing
  nodes would have produced better work with a skill, whether A's zero is
  dilution or register (L points at register but changes the corpus to do it),
  and whether any of this reproduces on a second machine.

  The ceiling is re-verified under this argv by file existence — a node
  declaring `Bash(git *)` attempting an out-of-scope `touch` is denied and the
  file does not appear, while in-scope `git status` still runs — and re-run on
  2.1.224 through the shipped code path, output recorded in `probes/`. Layer 1
  is untouched. A staged plugin's bundled `references/` files **do** resolve
  (the token came back through `Skill` with no file-reading tool involved), but
  that is **one spawn with no control** and is listed as open, not closed.

- **`auto --verify-cmd` no longer writes the activation notice into
  `graph.json`.** The notice is deliberately not persisted — a saved graph is
  re-runnable through `run`, which has no staged plugin and no `Skill` tool, so
  an artifact carrying the sentence would promise a corpus its reader does not
  have. That held only when no verify command was supplied: `attachVerification`
  re-encodes the graph it is handed into the saved spec, and activation ran
  ahead of it, so the ordinary `auto "<goal>" --verify-cmd '…'` (activation is
  on by default) saved exactly the artifact the design forbids. Activation is
  now the **last** post-validation mutation, after every step that writes the
  spec, and the regression test covers both orderings — each suite previously
  covered one half.

- **The activation regression guard ADR 0017 owed is in the tree.**
  `internal/coordinator/skillactivation_manual_test.go` (`//go:build manual`,
  never CI, the `make smoke` posture) plants a fitting skill, spawns a real node
  under the real policy, and fails if the marker file does not appear — and
  asserts the argv alongside it, because the acceptance run was
  indistinguishable from silent absence from the outside. It carries the E1
  ceiling probe too. Its 2026-08-08 output on claude 2.1.224 (all PASS, $0.248)
  is recorded at
  `docs/measurements/probes/0017-skill-activation-yield/manual-guard-2.1.224.txt`,
  so "re-verified" is an artifact rather than an assertion about a test.

### Fixed

- **Every shipped verdict prompt now says where a caveat goes — and no anchor
  is relaxed to buy it (ADR 0019, #138).** Run `20260807-144514` ran all four
  steps of `merge-shepherd`'s `merge`, merged PR #135 for real (`83edfad` is on
  `main`), and was recorded **FAIL**: it had an exception to report — the PR had
  no local branch, so step 4's `git branch -d` had nothing to delete — and a
  prompt that said only what may *not* precede the verdict ("no markdown
  emphasis, no heading, no backticks, no preamble") and never said where a
  caveat may go instead. The caveat went on top and `MERGED <sha>` landed on
  line 3, under a pattern anchored at `^`. So all **28** prefix verdicts across
  `graphs/` and `graphs/fragments/` gain one clause — *anything you need to
  qualify goes AFTER the verdict, never before it* — written as one unbroken
  line, so `grep -c "Anything you need to qualify" graphs/*.yaml
  graphs/fragments/*.yaml` is a sweep that cannot silently miss a node. The
  four whole-reply pins (`haiku-smoke`'s `write`, the `e2e-verify` fragment,
  `apply-flags`'s `verify`, and `coordinator.plannedVerdictPattern`) keep the
  opposite instruction, *and nothing else*.

  **No pattern changes, and that is the measured decision, not the default
  one.** Every `result_matches` failure this project has on disk was replayed
  three ways: 187 runs, **218** verdict-bearing node executions (counted from
  each run's `events.jsonl`, because `state.json`'s `nodes` map keeps only the
  last record per node id and reads the same corpus as 211/18), **22**
  failures. 16 of the 22 were the check working — three of them the literal
  promise reply the pattern exists to reject — and 6 were pattern
  misjudgements, all in the same direction. Dropping the anchor admits 11
  replies, **8 of them among the 16 correct FAILs**, because `NOT READY`
  contains `READY`. `(?m)` admits 3 and none of the 16, which reads as a
  bargain and is not: only 2 of the 3 are later-line verdicts, the third is a
  `$`-pinned reply that `(?m)` admits by *deleting* the pin, and constructed
  against `merge`'s own pattern `(?m)` accepts five promise replies — one of
  them the prompt's own `MERGED 4f2a1c9` example quoted back — that `^` rejects
  all five of. Position is the lock, and `(?m)` remains unused in this repo.

  **The cost moves instead, at the one node where it was unusually expensive.**
  `merge`'s false FAIL was the only one in the repo a re-run could not safely
  correct — the re-run re-entered `gh pr merge` on an already-merged PR under a
  grant too narrow to look at what had happened. Its prompt gains a **step 0**
  that establishes the PR's state before changing it (already `MERGED` ⇒ do not
  re-enter step 1, take the SHA and report the merge that landed), and its
  `allowed_tools` gains the two read-only commands step 0 needs,
  `Bash(gh pr view *)` and `Bash(git merge-base *)`. The SHA is confirmed only
  *after* `origin/main` is refreshed, with `git merge-base --is-ancestor`: a
  confirmation read off a stale remote-tracking ref is how a re-run turns a real
  merge into a second false FAIL. The grant's purpose — the only thing this node
  may *change* is the merge itself — is intact, and the four-exec-seam invariant
  is untouched (these are tools inside a claude node, not a new spawner).
  `internal/graph/shipped_graphs_test.go` now pins the shipped pattern against
  the whole promise family **including the `(?m)` counterfactual**, so the
  measurement stops being a claim in a document.

- **`lint` and `run --dry-run` no longer lose every advisory when the graph is
  not a seekable file (#134).** Both read the path **twice** — once through
  `graph.LintFile` for the issue list, once more through `graph.LoadFile` for
  the graph the advisory sweeps run over — and two reads equal one only for a
  regular file. Served over a pipe (`lint <(…)`, `/dev/stdin`, a FIFO) the
  second read comes back empty, decodes to an empty graph that passes every
  check, and the command prints `valid` at exit 0 with every advisory silently
  gone. The *issues* survive, because they came from the first read; only the
  advice is lost, which is the half nothing else re-states. `graph.LintLoadFile`
  now returns the issue list, the fragment advisories and the `LoadResult` from
  **one** read, and `LintFile` becomes a thin adapter over it, so both commands
  sweep the graph they actually linted. Pinned by a FIFO regression test that
  fails on a deadline rather than on a wrong value, because a second read of a
  FIFO blocks instead of returning empty — and one whose writer reports its own
  open/write/close failures on a channel, so a setup failure cannot masquerade
  as the verdict.

  Recorded alongside it, in ADR 0010: **why the fan-in reach sweep stays
  advisory.** The escalation candidate for issue #118 — hard-fail when the
  declarer interpolates the unreachable producer's artifact — is not safe to
  make a load error. `{{ artifacts.P }}` proves the declarer *reads* P while the
  defect needs it to *judge* P, so `scope → {criteria, impl} → review` judging
  `{{ artifacts.impl }}` against `{{ artifacts.criteria }}` satisfies the
  predicate while being correct; and #118's own reviewer named its files by
  literal path, so the rule would have missed the motivating bug. Neither sound
  nor complete, refused in ADR 0010's alternatives, and pinned as a negative
  regression test.

### Documentation

- **ADR 0018 — isolation stays scoped to the invocation repository; a second
  repository is disclosed, not provisioned (#135,
  [#103](https://github.com/jitokim/oh-my-graph/issues/103)).** The second half
  of #103, the one #123 and #129 did not touch: a goal that names a *second*
  local repository gets no managed worktree there, so a node switching HEAD in a
  checkout another process is standing in will collide with it. The record is a
  decision **not to build** — and it says what would change that, which is the
  only way a "no" is honest. It writes down the shape any future proposal has to
  start from (a user-supplied `--repo`, never a planner-named or
  detector-derived path, because `validatePlannedNodeCwd` closed that surface
  deliberately), what partial failure and cross-repository cleanup would cost,
  and a pre-registered measurement whose failure converts the refusal into a
  build. Nothing in the engine moves: ADR 0005's single-repository scope is
  **affirmed** and carries a dated pointer here, ADR 0004's ceiling is
  untouched, and `validatePlannedNodeCwd`/`validatePlannedNodeWorktree` stay
  exactly as closed as they were. SECURITY.md and `docs/LIMITATIONS.md` now
  point at that record instead of saying only "would need their own ADR".

## [v0.5.1] - 2026-08-07

The reachable release. v0.5.0 shipped the whole of ADR 0016's build-evidence
engine and nothing that reached it: the attachment, the serialization, the
`retry.max` cap and the provenance qualifier were all in the tree, and no
`FlagSet` parsed `--verify-cmd`, so the binary a reader installed could not do
what that release's own README described. That gap is the reason to cut now
rather than wait for more: the flag is parsed, and issue #119 is closed by a
version you can actually install. Around it the planner stops getting two
things quietly wrong — it now aims a feedback arc at a node the loop reaches
every producer from, rather than at one producer while another sits outside the
body, and it names the repositories a goal reaches that `auto` creates no
worktree in and takes no lock on. And skill activation lands wired, disclosed,
and measured at 1 invocation across 7 activated planned nodes in aggregate,
with 0 in the pre-registered run: an activation-eligible planned node really is
spawned with a staged plugin directory and the `Skill` tool, ADR 0017's
acceptance test was run on 2026-08-07 under a pre-registered rule and
FAILED, and both of those sentences are in the entry below — shipping the first
without the second is the class of claim this project spent the week removing.

### Added

- **Planned nodes get Claude Code's own skill activation (ADR 0017, #130).**
  `auto` now stages your whole `~/.claude/skills` corpus into a plugin
  directory it owns (`~/.oh-my-graph/runs/<run-id>/skills-plugin/`), passes each
  **activation-eligible** planned node `--plugin-dir <that>`, and adds `Skill`
  to its tool list. Eligible means every planned node that is not agent-mapped,
  on a run where activation is on at all: a missing or empty `~/.claude/skills`,
  or a staging failure, turns it off for the whole run and says so on its own
  line. An agent-mapped node is excluded, gets neither half, and — as before
  ADR 0017 — trades layer 1 away to resolve the agent, so it loads your
  settings.
  Which skill a node uses is then left to the node's own model, at run time, by
  description — where the mechanism this replaces picked one at plan time by
  name and reached 7% of planner-authored node ids, one of its five matches
  being semantically wrong.

  **The delivery is proven and the adoption is not, and the feature is on by
  default.** The maintainer acceptance tests (2026-08-07) measured **1 skill
  invocation across 7 activated planned nodes** in aggregate — the one came from
  run 1, and both arms of the pre-registered second run measured **0**;
  ADR 0017's verdict is FAIL and its status is `Proposed`. The first leg's argv
  carries both halves of the mechanism, and a resumed leg's argv carries
  neither — both are pinned by tests at the argv layer, on the `auto` and
  `resume` paths respectively — but nothing yet shows a planned node
  choosing to use a skill. The measured yield is printed beside the token
  price before every run, and `--no-skill-activation` is the switch.

  **The tool ceiling does not move.** Layer 1 stays `--setting-sources ""`:
  measurement (g) showed that relaxing it lets a node that declared
  `Bash(git *)` run an out-of-scope command, because `--tools` bounds tool
  names and not scopes. For every activation-eligible node your settings,
  CLAUDE.md, hooks and MCP servers still do not load; an agent-mapped node is
  the pre-existing exception, and it is excluded from activation for exactly
  that reason. `--plugin-dir` is not a ceiling layer — it supplies definitions
  and grants nothing — and `plannedToolAllowlist` is unchanged, so a plan still
  may not DECLARE `Skill`.

  The staged directory is re-created and verified from a manifest before every
  node spawn of the leg that staged it, so a node cannot leave a skill behind
  for a later one. The nodes
  read the staged copy, so your own `~/.claude/skills` tree is read once, at
  staging: editing it mid-run neither changes the run nor stops it. Only a
  staged file that has to be restored while its source no longer holds the
  planned bytes fails a spawn, and the message says the fault is the engine's
  rather than the node's.

  **Only the first leg of a run activates skills.** A resumed leg is a fresh
  process with no in-memory manifest, so the only record it could re-stage from
  is the one inside the run directory — which the previous leg's own nodes
  could have rewritten, since they run as the same user and `Write` is
  unscoped. A forged record would not just add a skill; re-staging deletes what
  the record does not name, so it would replace the user's corpus outright.
  Rather than trust it, `resume` withholds the `Skill` tool and the staged
  directory from every node and prints one line saying why. Restoring
  activation on resume needs an integrity anchor outside the run directory,
  which ADR 0017 §6 specifies as a design and defers.

  The plan printout names every staged skill with its size and SHA-256, the
  nodes reached, the agent-mapped nodes excluded (that composite is
  unmeasured), and what the corpus adds to every activation-eligible node
  invocation of that leg — including retries and feedback re-runs. What it can
  no longer name is *which* skill a
  node will use; nothing knows that before the model does.

  `--no-skill-activation` turns it off, on `auto` and on `resume` alike
  (de-escalation only, so no resumed leg can widen a run's ceiling).

- **`auto --verify-cmd` / `--verify-timeout` — build evidence becomes reachable
  (ADR `0016-build-evidence-is-a-user-supplied-engine-command.md` §2, #119).**
  v0.5.0 shipped the whole engine for this and no way to
  reach it: the attachment, the serialization, the `retry.max` cap and the
  provenance qualifier were all in the tree, but no `FlagSet` parsed the flag,
  so every `auto` run still took the zero-config path. It parses now.
  `oh-my-graph auto "<goal>" --verify-cmd './gradlew build'` hands the engine a
  command it runs itself at every sink node of the plan, one at a time, after
  that node's own subprocess — and a sink that fails it fails the run, so a
  check node can no longer certify a branch that does not compile. No node is
  granted anything by it and no ceiling layer moves.
  `--verify-timeout` bounds one execution (10 minutes by default, which is also
  the ceiling — not the 2-minute default a hand-written check gets, because a
  cold Gradle or Cargo build is what that default was not sized for). The
  command is checked for runnability *before* the planner call when it is a
  plain program invocation, naming the path or the `PATH` that was searched,
  because a planner call is billed whether or not the plan turns out to be
  usable; one carrying shell syntax skips that check rather than have the
  pre-flight re-implement the shell. `--plan-only` prints the command and the
  sink nodes it will run at, so the flag that shows you a plan before you pay
  for it also shows you the shell the engine will run. Every cycle of a
  `--max-cycles` goal loop plans a new graph and every one of them carries it.
  With no `--verify-cmd`, `auto` now prints what the run will not check and, if
  it recognizes the project, the command that would change that (§3).
- **Known cost of the above:** an `auto` run started with `--verify-cmd` cannot
  be resumed. `resume` refuses every verification it finds in a run directory
  on an auto graph rather than replay engine-run shell on trust
  (ADR `0016-build-evidence-is-a-user-supplied-engine-command.md` §4),
  and it has no `--verify-cmd` of its own to re-supply the command with, so the
  refusal is terminal. Continuing such a run with the check silently dropped is
  the failure the mechanism exists to prevent; it stops instead. `chat` takes
  no `--verify-cmd` either.
- **`auto` warns at plan time when a goal reaches a repository it cannot
  isolate** (#103). If the goal or a planned prompt names an absolute path that
  resolves into a git checkout outside the invocation repository, the plan
  printout — the same one `auto --plan-only` renders — names that checkout, says
  whether the goal or which nodes named it, and states plainly that oh-my-graph
  creates no worktree there and takes no lock on it, so a node that switches a
  branch in it races whatever else is standing in that directory. It is a
  warning and never a refusal: a multi-repository goal is legitimate and the
  engine simply cannot isolate it. The rule requires the path to resolve into a
  real `.git` checkout (a clone or a linked worktree), so `/tmp` scratch paths,
  templated paths, files that do not exist and every path inside the invocation
  repository stay silent — verified against the graphs this repo ships — and it
  drops a checkout that is a tool installation rather than a work tree (rooted
  under `/usr`, `/opt`, `/Library`, `/System`, `/nix`, or under a dot-directory
  of `$HOME`), because Homebrew, nvm, oh-my-zsh, a plugin marketplace and a
  chezmoi-managed `~/.config` are all real clones and a warning about a HEAD
  nobody will switch is what teaches a reader to scroll past the block. It is
  computed on the planner's own prompts before any `SKILL.md` body is inlined,
  so a skill's documented paths are never blamed on the plan. The printed text
  states its own blind spots (a path built at run time, one arriving through
  `--input` or an artifact, a relative path, a tool installation's own clone),
  and says outright that in `auto` mode oh-my-graph isolates no checkout at all
  — not even the one it was invoked from, where planned nodes work directly in
  your tree — because a heuristic that reads as complete, or a boundary that
  reads as protection, is worse than none.

### Removed

- **ADR 0012's plan-time skill inlining, in the same change that replaced it
  (ADR 0017 §8).** The name-token matcher, the 16 KiB body cap, the `{{`
  neutralization, the nonce fence around inlined skill bodies, `SkillMapping`
  and the `skill mapped:` / `skill skipped:` printout lines are gone. The two
  mechanisms must never coexist in a shipped build: a node holding both would
  receive the same skill twice, pay for it twice, and become unattributable.
  The scan (`scanSkillDirs`, `Plan.SkillScan`) and its printed disclosure
  survive, re-pointed at activation. `--no-skill-mapping` still works as a
  deprecated alias for `--no-skill-activation`, with a printed notice.
  ADR 0012's required measurements (a) and (b) are voided, not discharged.

### Changed

- **`auto` no longer plans a feedback loop that cannot repair what it judges**
  (#118). When a planned reviewer fans in from several producers, the planner
  prompt now requires `feedback.rerun` to name a node the loop reaches every
  producer from — normally their nearest common ancestor — and
  `coordinator.validatePlannedFeedbackReach` refuses a plan that aims the arc at
  one producer while another sits outside the body, naming the covering target
  to aim at instead. A refused plan buys the usual one corrected re-plan, so the
  fix costs a planner call rather than the run. The rule reuses
  `graph.LintFeedbackReach` — the advisory `lint` prints for hand-written graphs
  — and fires only where that sweep found a covering target, so a shape no
  aiming of the arc could repair, and a stable-context parent upstream of the
  rerun target, both still plan (ADR 0010, amended).

### Fixed

- **A run deleted while the dashboard was sweeping came back as a card.** A
  sweep takes two observations of a tree that changes under it — the listing
  that decides membership, then the per-run stamp that decides content — and a
  run deleted between them stamped as empty, which was announced as a *changed*
  card: a tile, and a click that lands on a 404, for a run that is already gone,
  with its `card_removed` a whole tick behind it. The window is as long as the
  sweep, so it widened with every run on the dashboard. Confirming the run
  directory after the stamp settles which of the two an empty stamp was, and the
  same sweep's removal pass now speaks for a run whose listing was stale.
- **The session-limit pause hint pointed a `--verify-cmd` run at a resume that
  cannot work.** An `auto` run started with `--verify-cmd` cannot be resumed
  (see above) — but on a session-limit pause the engine still printed
  `oh-my-graph resume <id> --retry-failed`, and following it earned a refusal
  whose own remediation names a flag `resume` does not register. Two wrong
  instructions in a row, on precisely the long, expensive run someone pays for
  build evidence to protect. The hint now says the run cannot be resumed and
  why, instead of printing a command that exits 1.

### Documentation

- **The dashboard screenshot showed the defect v0.5.0 fixed (#127).** The
  shipped image predates ADR 0015 and has two runs sitting in IN FLIGHT that
  had in fact been dead for days — the exact thing the lock-derived `ABANDONED`
  rule exists to stop — and it predates the header's gate-paused chip. Retaken
  against a live v0.5.0 dashboard: four real runs in flight, one of them a
  fan-out captured while its three parallel nodes were mid-flight, so the
  mini-DAG card shows a graph shape rather than a straight line. They are real
  `oh-my-graph run` invocations against the shipped `haiku-smoke` example and a
  small fan-out graph; nothing in the frame is mocked. Both READMEs' alt text
  described the old counts and now describes what the new image shows.
- **CONTRIBUTING says how a local build becomes your `oh-my-graph` (#132).** It
  documented `make build` and stopped there, leaving the step every contributor
  improvises: README's `go install …@latest` fetches a *released* version, so
  following it while iterating runs someone else's binary against your edits.
  The symlink-onto-PATH recipe contributors were already using ad hoc is
  written down, `mkdir -p ~/.local/bin` included, since `ln -sf` fails without
  it on a machine that has never had one.

## [v0.5.0] - 2026-08-06

The evidence release. It is about the distance between what a run said and what
was actually observed. A `PASS` stops printing the same word for "the engine ran
your build and it exited 0" and "the model typed PASS": every terminal pass now
carries a provenance qualifier — `verified`, `self-reported`, `exit-only`,
`approved` — and the engine grows the machinery to attach a build command *you*
supplied to a planned graph's sink nodes, so a verification node can no longer
certify a branch that does not compile (ADR 0016). A run whose process died stops
reading `RUNNING` forever: liveness becomes the kernel's `flock(2)` on
`resume.lock`, `ABANDONED` is derived at read time, and the rule is stated once so
`runs list`, the dashboard, the single-run view and `watch` cannot disagree about
it (ADR 0015). A node that fails keeps its own account — its reply, not just the
engine's 240-rune summary of the failure — and the retry that repeats the attempt
is handed it back, nonce-fenced and bounded. And a plan the validator refuses buys
one corrected planner call instead of nothing at all. Around them: `auto
--plan-only` previews a plan before it spends, a passing node's spend reads against
its budget, `serve` refuses to be framed, run directories go owner-only, and the
docs get a sweep that corrects what they had been claiming.

### Added

- **A `PASS` now says how it was reached, and build evidence becomes a command
  you supply (ADR 0016, #119).** A user ran `auto` against a Kotlin repository:
  the planner produced a final verify node holding `Bash(git *)`, which checked
  the branch name, the commit list and a clean tree, replied `PASS` in 17
  seconds for $0.13 — and certified a branch that did not compile, after the
  apply node it was checking had spent $11.01. Every ledger row read `PASS`.
  Widening `plannedToolAllowlist` fixes neither half: a node holding the build
  tool can still run the build, watch it fail, and reply `PASS`. So two things
  land instead. **The ledger's terminal `PASS` gains a provenance qualifier**
  from a closed set of four — `verified` (the engine ran a `success_check.verify`
  and judged its exit code, plus `output_matches` when declared),
  `self-reported` (a `result_matches` pattern matched what the node *said*;
  nothing outside the model's narration was observed), `exit-only` (the
  subprocess exited 0 and no predicate beyond that was declared) and `approved`
  (a human released a `type: gate` — no subprocess, no predicate). It rides in
  the `VERDICT` column of `show` and the end-of-run table, and on the
  `node_passed` event. A `FAIL` carries none: it states its cause in `DETAIL`
  instead. `verified` means **measured, not correct** — `verify: { command:
  "true" }` yields it; the ledger reports how a verdict was reached, never
  whether the check was a good one. **And the engine learns to attach a build
  command to a plan's sinks**: `coordinator.VerifyCommand` is set by trusted Go
  code strictly *after* `validatePlannedNodes`, so a planner-authored `verify:`
  stays refused outright and the plan the validator saw never contained one; the
  ENGINE runs it through `verify.ShellVerifier` — the second exec seam, already
  `childenv.Scrub`'ed — and judges the exit code itself, granting the node
  nothing and leaving every ADR 0004 ceiling layer byte-for-byte as it was.
  Attachment is to sink nodes (a full build per node costs up to six serialized
  builds per run, and is wrong for every goal whose point is to *reach* green),
  it is disclosed with the plan the way agent and skill mappings are, it is
  snapshotted into `graph.json`, and a planned `retry.max` is capped so a sink
  cannot run your build 41 times. Repo detection (`gradlew`, `package.json`,
  `Cargo.toml`, …) only ever **prints a suggested command** — never a grant,
  because `Write` and `Edit` are in the allowlist and node 1 creating a
  `package.json` would otherwise widen node 2's set. `resume` refuses a
  snapshot-borne verification on an auto graph rather than replaying it on trust.
  **Stated exactly, because it is the part a user will reach for:** `auto` does
  **not** parse `--verify-cmd` / `--verify-timeout` in this release. The engine
  side is implemented and tested and the ADR is `Proposed`, not `Accepted`; the
  flag that reaches it from a command line is not in the tree, so every `auto`
  run still takes the zero-config path and the provenance qualifier is the half
  of this you can use today. SECURITY.md and ADR 0016 both say so in their own
  words. ([#123](https://github.com/jitokim/oh-my-graph/pull/123))
- **A failed node's own reply survives it, and the retry that repeats the
  attempt is told what it said.** A node that failed its `success_check` used
  to leave behind only the engine's account of the failure — a 240-rune
  `Detail` — and for the largest single class of failure, a `result_matches`
  miss, that detail is `result did not match /<re>/`: **zero bytes** of what
  the node actually said. Across 133 local runs, 11 of 36 `node_failed` events
  were exactly that, carrying $21.33 of spend and no reply at all. The reply is
  now persisted to `<run-dir>/failed/<node-id>.out` (atomic temp+rename, capped
  at 256 KiB head-and-tail with the cut stated in the file). It is deliberately
  **not** an artifact: no `{{ artifacts.<id> }}` resolves for a failed node and
  no `handoff: session` child can resume one — the file is the node's own
  account, in its own subdirectory, out of the flat artifact glob.

  On top of that record, a **retry now carries the attempt it is repeating**
  (ADR 0016). When a check judged the previous attempt, the retried attempt's
  prompt quotes that attempt's own reply as nonce-fenced data — the same
  per-call `crypto/rand` fence the planner's re-plan and the goal assessor use,
  now shared as `internal/fence` rather than hand-rolled twice. **Exactly one**
  prior attempt is carried and it never accumulates: every attempt's prompt is
  rebuilt from the interpolated node prompt, so the added cost is flat in the
  attempt index rather than triangular, and the quoted reply is bounded at 8000
  bytes. The success check is **not** quoted — not its expression, not the
  detail that embeds it — because feeding back a `result_matches` regex teaches
  the cheapest possible pass, which is to print whatever it matches; the node
  is told its attempt did not pass, told not to argue the verdict, and pointed
  back at its own instructions. Causes that rendered no verdict on the reply
  carry nothing: a spawn error, an interpolation error, `budget_exceeded`, and
  a verification that could not be *completed*. A `handoff: session` retry
  still starts **cold** — unchanged — and the quote now says so out loud.
  `resume --retry-failed` re-reads the reply off disk for each node it clears,
  which is why the file is written by one process and read by another; that
  re-execution is a retry too, so it starts cold on the same terms — a session
  node does not resume its parent there either, and the file it was seeded from
  is removed once this leg's execution passes.

  **This is on by default and it costs money:** up to roughly 2k tokens of
  quoted reply per retry attempt of a judged failure. It is bounded and flat,
  never compounding. Whether it raises retry pass rates is **unmeasured** —
  this repo has no harness for that, and the claim made is only the narrower
  one, that re-running a node with no knowledge of its own rejected attempt is
  strictly less informed than re-running it with one.

  `state.json` gains one additive optional field, `judged` (**no schema
  bump**): whether a FAIL was a verdict on the work or a fault in the
  machinery. It is what carries that distinction across the `resume` process
  boundary, and it answers a question that previously required reading `detail`
  as English.

  Not fixed here, and named rather than left silent: `{{ feedback.<id> }}`
  still inlines a full model reply into a body node's prompt with no fence and
  no length bound. That defect predates this change; fencing it alters what
  body nodes are shown, which is its own change.

- **A validation refusal buys one corrected plan, not a dead end.** Five of
  twenty measured `auto --plan-only` goals produced no graph at all: the
  planner emitted a spec the validator refuses, the call was paid for, and the
  user got nothing — not even the rejected spec, which was discarded before it
  ever reached disk. A refusal the planner's own output caused now hands the
  validator's exact refusals back to **one** fresh planner call. That reply is
  UNTRUSTED exactly like the first: same `graph.Parse`, same
  `validatePlannedNodes`, no shortcut for "it already failed once". The engine
  never rewrites the model's JSON into something legal — the plan that runs is
  one the model authored and the ceiling accepted. Every planned-node refusal
  is handed back, not just the first, so a repair cannot fix one rule and trip
  the next with its single retry spent. The bound is exactly one extra call
  per plan (so a goal loop's worst case is `2 × --max-cycles`), and it is
  spent only on refusals the reply's content caused — a runner error, a
  non-zero planner exit, a reply with no JSON in it and a reply whose JSON
  does not decode buy nothing, because re-running cannot repair them.
  **What is measured, stated exactly:** the five-of-twenty figure above is the
  BASELINE that motivated this, not a before/after comparison. The goals run
  since are a different and much smaller set, and none of them drew a refusal —
  so the re-plan path has **zero real-planner samples**, no refusal rate is
  claimed for it, and whether it converges is answered only by
  `TestManual_RepairPromptConvergesOnARealPlanner` (manual, real `claude`).
  The `re-planned:` line is what makes that column measurable once a refusal
  does happen; comparing rates needs the same twenty goals re-run.
- **A re-plan is never silent, and a rejected plan is never destroyed.**
  `Plan.CostUSD` is the SUM of every planner call a plan took, so the ledger's
  TOTAL COST and the goal loop's `--max-goal-budget-usd` check cannot
  undercount a repaired plan; `--plan-only`'s cost sentence names how many
  calls it is talking about; and the plan printout carries a `re-planned:`
  line with the refusals that caused it, so a doubled price is visible and the
  refusal rate stays measurable. A plan refused twice now keeps its spec at
  `$OMG_HOME/plans/<id>/rejected.json` (owner-only, under its own name so
  nothing mistakes it for a graph that was going to run) and the error names
  the path and the total spend — hand-edit it and `oh-my-graph run` it.
- **The planner prompt states three rules it was enforcing in silence.** Every
  measured refusal above was a rule `graph.Validate` enforces and the prompt
  never mentioned. `{{ feedback.<id> }}` now says it takes NO filter — with
  the wrong form marked WRONG, the shape that worked for `**PASS**` — where
  the placeholder is legal, and that `<id>` names the node DECLARING the
  feedback block; the do-not-set list now includes `success_check.verify`,
  which the same prompt was actively steering planners toward; and `retry.on`'s
  closed cause set is listed, rendered from `graph`'s own cause constants so
  the advertised set cannot drift from the enforced one. Guidance to an
  untrusted producer, never a replacement for enforcement.
- **`auto --plan-only` — preview a plan before letting it spend (#108).** It
  mirrors `run --dry-run` through the same argv path: plan, print the
  topology, every agent and skill mapping decision and the tool ceiling
  exactly as a real `auto` would, then stop before any node runs. Unlike
  `--dry-run` it is **not free** — there is no plan to inspect until one has
  been bought, so it still pays for the planner calls, prints what they cost
  — the sum of every call, the validation-repair call included — and keeps the
  spec. The spec goes to `$OMG_HOME/plans/<id>/graph.json`, not
  `runs/`: nothing ran, so it is not a run and no reader of `runs/` needs a
  special case for it. Written owner-only (dir `0700`, file `0600`), because
  an inlined skill body in a node prompt is the user's own private
  instructions. Rejected at parse with `--max-cycles >= 2`, since every cycle
  after the first is planned from the previous cycle's run.
- **The skill scan says what it did not scan (#108).** An `auto` run now
  records its skill scan on the plan — the directories read, in precedence
  order, and the count of usable definitions — and prints it above the
  mapping decisions, followed by its limit: plugin skills
  (`~/.claude/plugins`) and project skills (`./.claude/skills`) are out of
  scope. `Found: 0` is now diagnosable instead of looking identical to "never
  scanned". A `name:` collision inside one `~/.claude/skills` names its loser
  rather than silently moving the count.

### Changed

- **The run lock is the kernel's `flock(2)`, not the lock file's existence
  (ADR 0015 §1).** `runstate.AcquireLock` opens `resume.lock`
  `O_CREATE|O_RDWR` and takes `LOCK_EX|LOCK_NB`; only once the lock is held
  does it truncate and write its two lines — a format marker
  (`oh-my-graph-lock 1`) and the holder's pid. The kernel releases the lock
  when the holder dies, however it dies, so a held lock now means a live leg
  rather than possibly a corpse: `LockHeldError` on that arm says "a leg of
  this run is in flight (started by pid N); wait for it, or stop it" and
  **drops the old "delete it and retry: rm …" advice**, which under `flock`
  is an active double-spend footgun (unlinking does not release the live
  holder's lock, while the next leg takes an uncontended one on a fresh
  inode). For the same reason **release no longer unlinks** — a `resume.lock`
  is now a permanent, inert resident of every run directory, and nothing may
  read its existence as a state. A lock file with no marker was written by a
  pre-`flock` binary whose live leg holds no lock at all, so it keeps the old
  semantics — existence is the lock, a human decides, and the message names
  the exact path to delete — an arm that self-expires the moment such a lock
  is cleared. New: `runstate.ProbeLock` answers `held` / `free` / `unknown`
  for a reader, via a **shared** (`LOCK_SH`) lock on a read-only fd that
  creates, writes and removes nothing, gated on the run directory being on a
  known-local filesystem (on linux, `flock()` over NFS silently degrades to
  per-process record locks). A missing file, a non-local filesystem and any
  error alike answer `unknown`, which means the answer this tool gave before —
  a false *dead* would authorise a second scheduler over a live run, so nothing
  is ever called dead because a probe failed. Off darwin and linux a
  build-tagged stub reports `unknown` and `AcquireLock` keeps the pre-ADR
  `O_EXCL` behaviour in full.
- **A lock file written before the marker existed is read under a second,
  weaker rule (ADR 0015 §1, dated note).** Its writer took no `flock`, so the
  probe reads the only signal such a file carries — its pid line — in **one
  direction only**: a pid naming no process at all (`kill(pid, 0)` → `ESRCH`)
  is `free`, while a pid naming something (holder or recycled stranger,
  indistinguishable) and an unreadable pid are both `unknown`. Without it every
  run abandoned *before* this release would read `RUNNING` for the rest of
  time, since the marker will never appear on a file already on disk. It does
  not reopen the pid recycling the ADR refutes — that produced a false *alive*,
  and pid-alive is never read as evidence here — and the acquire path is
  unchanged, so an unmarked lock is still refused with a human deciding. The
  arm self-expires once such a lock is cleared, and docs/RUN-FEED.md's
  "Liveness" section states it for external consumers, who may skip it and
  treat every unmarked file as `unknown`.
- **A run whose process died now reads `ABANDONED` instead of `RUNNING`
  forever (ADR 0015 §2, §4).** The rule — *an open leg AND a held lock is in
  flight; an open leg AND an affirmatively free lock is abandoned; every doubt
  is in flight* — is stated once in the new `internal/runstatus` and shared by
  every surface that asks, so they cannot drift: `runs list` gains the verdict word
  `ABANDONED` beside `RUNNING` (deliberately not `FAIL` — the work never got a
  verdict) and its snapshot-less row widened from "in flight" to "in flight or
  abandoned", so a run killed before its first node settled is *labelled*
  rather than vanishing behind a `WARNING`; the dashboard card gains an
  `abandoned` state with its own muted token, stops spinning the nodes the dead
  leg left open (they tally as pending) and carries the recovery hint;
  `serve`'s `ResolveRun` no longer parks a live view on a corpse; and `watch`
  refuses to tail a stream that will never get another line. Nothing in either
  versioned file changed — no reader ever repairs the feed — but `resume.lock`
  leaves the internal set and gains a documented "Liveness" section in
  docs/RUN-FEED.md. `resume` on such a run warns first: the engine spawns each
  `claude` in its own process group, so the death that abandoned the run may
  have left a subprocess still spending, and that warning (on the row, in
  `watch`'s refusal, on `resume`'s stderr and on the card, whose gate button is
  one money-spending click) is the mitigation — ADR 0015 rejects probing for
  the orphan. A run that never wrote a snapshot has nothing to resume from, so
  its hint says "run the graph again" and `resume` fails on it with that
  sentence instead of a bare "no such file".
- **A passing node's spend now reads against its budget (#120, closes #115).** The
  `COST(USD)` column annotates each row with the share of `budget_usd` that
  spend used — `0.4900 (98%)` — so "one bad run from failing" is visible before
  the run that fails, not only in the FAIL detail afterward. Floored, never
  rounded, since a node that spent under its budget must not read 100% — a node
  that landed exactly on its budget passes and does read 100%. The share rides
  inside the cost cell rather than in a column of its own, and the whole field
  is a per-**run** decision: a graph where no node declares `budget_usd` pays
  nothing for the feature. To keep a budgeted run's table on an 80-column
  terminal — the shipped graphs that declare a budget are mixed runs, not
  budget-less ones — the `SESSION` stub narrowed from 20 characters to 18.
- **`lint` says when a fan-in reviewer's arc cannot reach a producer (#120,
  partially addressing #118).**
  A reviewer that fans in from several producers still names one node in
  `rerun`, so its loop body can exclude a producer whose artifact it judges;
  the loop then re-judges an unchanged file every round and halts with the
  defect untouched (~$14 of a $42 run). `lint` and `run --dry-run` now warn per
  excluded producer, naming the reviewer, the rerun target, the producer, and —
  when one exists and still validates — the covering target to aim at instead.
  It is **advisory only**: it never changes whether a graph is valid or what
  any command exits with. Parents that are gates, or that are upstream of the
  rerun target (the `spec → impl → review` shape), are not reported.

- **A negative `retry.max` is refused at load instead of discarded.** The
  scheduler adds `retry.max` to a node's attempt count only when it is
  positive, so `max: -1` was silently dropped and the node ran once — the exact
  quiet non-retry that `retry.on`'s closed cause set already exists to prevent,
  from a value no author can have meant. `Validate` now rejects it, naming the
  node and the bound (`validateRetryCauses` is renamed `validateRetry` to say
  it judges more than the causes). `max: 0` is untouched: it IS the
  extra-attempt count a node declaring no retry already has. **Behaviour
  change** — a graph carrying a negative `max` loads and runs today and stops
  loading now, and the refusal is retroactive the same way
  `permission_mode`'s is: `resume` and `run --retry-failed` re-parse the run
  snapshot, so an in-flight run authored with a negative bound becomes
  unresumable. No shipped graph, fragment or testdata graph uses one.

### Fixed

- **A node left running by a leg that died spun forever in `serve` (ADR 0015).**
  All THREE of `serve`'s stream reducers — the dashboard card's,
  `/api/transcript`'s, and the single-run page's own `apply()` in
  `ui/app.js` — switched only on node events, so they never
  saw `run_started` — and a node whose leg crashed mid-run has a `node_started`
  with no terminal after it. `/api/transcript` therefore kept serving that dead
  leg's session transcript as "what it is doing right now", and the dashboard
  card and the run page kept the dot spinning, across every later resume that
  did not happen to re-run that node. All three now treat **every `run_started`
  as a leg boundary**: a node the previous leg left open stops being running (and
  stops carrying its session id) the moment a new leg opens, and the new leg's own
  `node_started` is what makes it running again.
- **The single-run live view — the page the gate button is on — claimed a dead
  run was still running (ADR 0015 §4).** The ADR named four surfaces and missed
  the fifth: the dashboard card said `abandoned` and carried the recovery hint,
  while the page that card links to said `running`, spun its nodes, tailed the
  dead leg's transcript as "now doing", and offered the gate's approve button
  with nothing said — the exact inversion of the ADR's own rule that a button
  must say what it will allow *before* it is clicked. `/api/graph` now carries
  the answer as two additive keys, `abandoned` and `hint`, composed through
  `internal/runstatus` like every other surface and absent on every other run
  (the page cannot derive it — the answer needs the lock, and probing is
  server-side). The header says `ABANDONED`, the nodes stop spinning and drop
  their live tails, and the hint sits above the feed the button lives in. Still
  no new event type, field or verdict, and still no poll: the page re-asks on
  every leg boundary, so a run that dies while the page is already open keeps
  painting until then — `watch`'s accepted gap, for the same reason.
- **A typo'd `result_matches` cost a node before it was diagnosed.**
  `success_check.result_matches` had no load-time validation: its first and
  only compile happened inside the scheduler's success-check evaluation, which
  runs *after* the node has been spawned and paid for. Its sibling
  `verify.output_matches` has been rejected at load, naming the node, since the
  field existed. `Validate` now compiles both, so an uncompilable verdict
  pattern is a `GraphValidationError` that `lint` and `run --dry-run` refuse
  the graph on — quoting the pattern and wrapping `regexp`'s own message — and
  no node is spawned. Every shipped graph, fragment and testdata graph already
  passes; the pattern the repo ships (`` ^[*_`\s]*PASS[*_`\s]*$ ``, also the
  planner's) is pinned by name in the test table.
- **`output_matches` was judged against a truncated tail.** The verify seam
  handed the scheduler only the last 4 KiB of a command's output, prefixed with
  `…(earlier output truncated)…` — so an anchored pattern could **never** match
  a chatty command, and a `go test ./...` whose `ok  github…` summary scrolled
  past the cap failed a check its own evidence had passed. `verify.Result.Output`
  is now the FULL combined stdout+stderr; truncation moved to where output is
  rendered (the ledger's DETAIL column, already capped) and to `*TimeoutError`,
  which can outlive the call. No extra memory: `CombinedOutput` had already
  buffered the whole thing before any cut could apply. **Behaviour change** — a
  check that fails today only because its match sat beyond the cap starts
  passing. The reverse needs a pattern that matched something the cut
  manufactured — the `…(earlier output truncated)…` marker itself, or a `(?m)^`
  anchor that the marker's inserted newline created a line start for. Absent
  that, a longer subject can only add matches: these are unanchored RE2
  searches, with no lookbehind or backreference that could make more input
  remove one.
- **`permission_mode` was the one enum with no validation.** `type`, `handoff`,
  `on_fail` and `retry.on` are each rejected at load against a closed set;
  `permission_mode` was passed through to argv unchecked, so `dontask` (wrong
  case) killed the node at spawn — mid-run, after earlier nodes had already
  spent real money, and a long way from the typo. It is now validated at load
  like the other four, against the `claude` CLI's own choices measured from
  `claude --help` (2.1.221): `acceptEdits`, `auto`, `bypassPermissions`,
  `dontAsk`, `manual`, `plan`. DESIGN.md listed three of those six. **Behaviour
  change** — a graph carrying a mode outside that set is now refused by `run`
  and `lint` instead of failing one node; a mode a future `claude` adds is
  refused until oh-my-graph enumerates it. That refusal is **retroactive**:
  `resume`, `run --retry-failed`, `runs list` and `serve` rebuild the graph from
  the run snapshot through the same parser, so a run recorded by an earlier
  binary under a mode this one does not know stops being resumable, is skipped
  with a warning by `runs list`, and shows as a broken card in `serve`.
- **A verdict pattern must survive the markdown a model writes (#107).** A
  node that got exit 0 and opened its reply with `**PASS**` failed
  `result_matches: "^PASS"` and halted the run. Every shipped pattern now
  tolerates leading emphasis, whitespace and a code span (`` [*_`\s] ``) while
  **keeping** its anchor — relaxing the anchor would let a FAIL report that
  merely names the word pass. The planner prompt that *generates* graphs
  carries the same tolerant pattern, which matters more there: a planned node
  may not set `success_check.verify`, so `result_matches` is the whole gate.
- **A node that asks for a verdict must check that it got one (#110).**
  `merge-shepherd`'s `merge` node declined to merge past an unfinished
  re-review, ended its turn on "I'll proceed as soon as it lands", exited 0
  under `exit_zero: true`, and passed — the ledger recorded a successful merge
  step and nothing was merged. Swept the class: every node whose prompt names
  the answer it must give now carries an anchored verdict token whose payload
  only the finished work can produce (`MERGED <sha>` | `WITHHELD <reason>`,
  `TRIAGED <count>`, `PR <url>`, `ADR <path>.md`, `DONE`, `CLEAN`). `lint` and
  `--dry-run` now warn (`LintVerdicts`) on a prompt that demands a token with
  no `result_matches` to read it, and on a `result_matches` that dropped its
  exit-zero guard.

### Security

- **`serve` refuses to be framed, so the gate button cannot be clickjacked.**
  Every guard on the gate routes asks where a request came from — the loopback
  bind, the `Host` check, the `Origin` check, the constant-time token compare —
  and a clickjack answers all four honestly, because it never leaves this
  origin. A hostile page frames `http://127.0.0.1:8642/run/<id>/` (or the
  dashboard's `/`, which needs no run id at all), overlays it, and baits a
  click onto approve: the click lands inside the framed page, which reads its
  own token and is stamped with this server's own `Origin`, and a gate nobody
  read starts a leg that spends money. Both front-ends now send
  `frame-ancestors 'none'` + `X-Frame-Options: DENY`, plus `nosniff` and a full
  CSP written against what the shipped `ui/` assets actually do (`style-src`
  carries `'unsafe-inline'` for the `<style>` cytoscape injects at renderer
  init; `script-src` stays `'self'` with no `'unsafe-eval'`). Verified in a real
  headless Chrome: both pages render with zero violations, and a cross-origin
  framer is refused — against a deliberately unfixed build on a second port the
  same page framed the view successfully.
- **Run directories and their contents are written owner-only (`0700`/`0600`).**
  A run directory is the run's whole memory — every node's prompt and inputs
  (`state.json`), every node's full reply (`<node-id>.out`), feedback payloads,
  the event stream — and it was world-readable at `0755`/`0644` while `auto`'s
  saved plan spec had already been narrowed to `0700`/`0600` for the same
  reason. Existing run directories are **not** re-moded (`MkdirAll` does not
  chmod one), so `resume` and `serve` keep reading runs from older binaries
  unchanged; narrow them yourself with `chmod -R go-rwx ~/.oh-my-graph/runs` if
  you want to. What `oh-my-graph init` scaffolds into your own project is
  deliberately untouched at `0644`. **This narrows the at-rest exposure only —
  it does not close it:** a node's full prompt is still passed in argv, where
  `ps auxww` exposes it for the node's lifetime, and it also lands in the CLI's
  own session transcript under `~/.claude/projects`.
- **The argv exposure is documented rather than claimed closed.** SECURITY.md
  gains "What is exposed at rest" and "What is exposed while a node runs".
  Because `| inline` is used pervasively, a prompt in argv carries the content
  of upstream artifacts, not just its own text. Moving the prompt to stdin was
  considered and deliberately not done: it touches the seam with the most
  careful lifecycle handling in the repo (`waitDelay`, process-group kill,
  `--output-format json` parsing), adds a deadlock surface, has an unmeasured
  interaction with `--resume`, and would need a `make smoke` measurement against
  a live CLI before anyone should believe it.
- **The exec-seam invariant walks the whole repository instead of three named
  directories.** `internal/invariants` enumerated `internal`, `cmd` and `graphs`,
  so a new top-level Go package importing `os/exec` would have been invisible to
  the guard that enforces this project's core security property — and a guard
  that scans nothing fails silent-green. It is now a repo-root walk with a
  skip-list (dot/underscore directories, `testdata`, `vendor`, `bin`), which
  changes zero results today (every directory holding `.go` files is already
  under those three) and is self-verifying: a skip-list that broke the walk
  makes all eight allowlisted files report stale and the test go red. A new
  companion test rejects `os.StartProcess`/`syscall.ForkExec` and friends by AST
  selector — the spawn route an import allowlist cannot see — without an import
  check on `syscall`, which eight non-spawning files here import for signals,
  flock, filesystem-type and pid probing.

### Documentation

- **A spawner count written in prose now answers to the allowlist (#112).**
  "Exactly four objects may spawn a process" is hand-written in more than thirty
  sentences across package docs, README, DESIGN, CONTRIBUTING and a shipped
  graph prompt, and only the allowlist in `exec_seam_test.go` was checked by
  anything — so the prose drifted: copies still said "two" and "three" long
  after the seam set had grown, including in `internal/childenv`'s own package
  doc (the package that *owns* the rule) and in `graphs/self-dev.yaml`, which
  told a coding agent "the `NodeRunner` seam is the only `os/exec` touch point"
  — which is how a fifth spawner gets added by someone sincerely reporting it
  touched nothing. `TestProseSpawnerCountsMatchTheExecSeamAllowlist` now reads
  the number back out of the prose and holds it to the count **derived** from
  `allowedExecImporters`, with deliberately no second copy of the number (a
  guard carrying its own constant would be the same bug again). ADRs and this
  changelog are excluded as history — every "exactly two" in ADR 0002 was true
  when it was written. Alongside it, `errors.As` now reaches a fragment error:
  `UnresolvedFragmentError` embedded `GraphValidationError` by value and defined
  no `Unwrap`, so a caller doing exactly what `GraphValidationError`'s doc told
  it to do silently missed fragment errors.
- **The docs say what the code does, starting with the published contracts
  (#111, #113).** CONTRIBUTING's merge-review checklist listed three spawners
  and three call-site tests, contradicting its own table four lines up — a
  reviewer following it would have approved a browser-seam PR that dropped the
  env scrub. The run-feed contract told consumers a currently-running node is
  absent from `state.json`'s `nodes`, which a feedback loop falsifies: while
  `impl` runs round 2 the snapshot still reads its round-1 `PASS`, so a consumer
  using absence as the liveness test reads a running node as settled. RUN-FEED.md
  now names what to key on instead — a `node_started`/`node_retried` with no
  terminal event after it, in `events.jsonl`, never in the snapshot — and gains
  the `judged` field and the verdict-qualifier table. The CLI usage synopsis
  advertised a `serve --run` flag that does not exist and omitted `version`,
  `--no-web`, `--no-agent-mapping` and `--no-skill-mapping`; it is now one
  constant, and `usage_test.go` derives its checks from `run()`'s dispatch
  switch and each subcommand's real `FlagSet` in **both** directions, so an
  advertised-but-unregistered flag and a registered-but-undocumented one each
  fail. DESIGN.md absorbs a dozen smaller drifts (the `NodeInvocation` /
  `NodeOutcome` field lists, the argv paragraph, the planned-node disposition
  table's missing `use`/`with`, `permission_mode`'s full measured set).
- **ADR 0015 — an abandoned run is derived from the lock, not repaired into
  the feed (#109).** Two runs read RUNNING for over a day, because
  `runfeed.InFlight` calls a leg open when its last `run_started` has no
  `run_finished`, and a killed process never writes one. The pid in
  `resume.lock` cannot fix it — measured: a dead run's lock pid read ALIVE
  because an unrelated process had recycled it. Liveness becomes the kernel's
  `flock(2)` on `resume.lock`, ABANDONED is derived at read time by every
  reader, and no reader appends a terminal event on a dead run's behalf. Both
  file schemas stay 2 and neither file changes. Accepted as an ADR and since
  **implemented in full** — the lock (§1), the read-time derivation (§2) and
  every surface that renders it (§4) are all in Changed and Fixed above, and the
  two gaps the ADR accepts by design remain gaps: `watch` gains no idle-time
  probe, and nothing probes for an orphaned `claude`.
- **Two ADRs landed in parallel and both took the number 0016.**
  `0016-build-evidence-is-a-user-supplied-engine-command.md` (#119/#123) and
  `0016-a-retry-carries-the-attempt-it-is-repeating.md` (#124) were authored on
  separate lanes and merged without either seeing the other's number. Both are
  cited by that number throughout the code, the READMEs, DESIGN.md and this
  entry, so the collision is recorded here rather than repaired in the release
  commit: renumbering is its own change, and a link that resolves today should
  not be broken by a version bump. Cite ADR 0016 by **filename**, not by number,
  until one of them is renumbered. *(Resolved 2026-08-09, in its own change:
  the retry record became
  `0020-a-retry-carries-the-attempt-it-is-repeating.md` and the build-evidence
  record kept 0016. Released entries are history and keep the numbers they were
  written with, so an "ADR 0016" elsewhere in this file still means whichever
  record it meant at the time — in this release's own entries, the
  build-evidence one everywhere except the failed-reply/retry bullet above. The
  tree itself was swept; see the Unreleased entry.)*

## [v0.4.1] - 2026-08-04

The composition release. Graph authoring stops restating itself: a `use:`
splices a proven node shape in at load time (ADR-0013), three shipped fragments
carry the cold-safe e2e gate and the two review shapes, and the three templates
that had quietly drifted apart bind them instead of each keeping its own copy.
`serve` becomes one port for every run — `/` is a live dashboard of mini-DAG
cards and each run's own view is mounted at `/run/<id>/` — and it opens the
browser itself over the exec seam that already existed. The docs drop the
fleetops pairing for the durable fact underneath it. And the assessor's data
fences get a per-call nonce, so an artifact carrying a forged `---` can no
longer close its own block and address the judge from apparent outside it.

### Added

- **Fragments — a `use:` is a load-time node splice (ADR-0013).** A node may
  cite a single-node fragment file with `use: <name>` plus `with:` bindings,
  and the file loader splices it in *before* validation, so a resolved graph
  is indistinguishable from a hand-written one to every engine consumer and
  the runtime never learns the concept. Lookup is one location and no search
  path — the entry file's own `fragments/` sibling, with `use:` constrained to
  a bare name so `../evil` cannot reach out of it — overrides are judged by
  key presence and replace the whole top-level subtree (never a deep merge),
  a `{{ with.x }}` binding is typed when it is the entire scalar and textual
  when embedded, and an alias-carrying fragment body is refused rather than
  half-walked. `run` prints one disclosure line per resolved `use:` naming the
  source, its `description:` and every key the node overrides; a fragment run
  snapshots the *resolved* graph so resume survives; `lint` and `--dry-run`
  judge prompts after splicing; and any node still carrying `use:`/`with:` at
  `Parse` is refused structurally — which is also how a planner-emitted
  fragment is rejected. Three proven shapes ship under `graphs/fragments/`
  (`e2e-verify`, `review-security`, `review-style`), embedded in the binary
  and unpacked by `init` alongside the templates that cite
  them. ([#98](https://github.com/jitokim/oh-my-graph/pull/98))
- **One port for every run, and `serve` opens the browser itself.**
  `oh-my-graph serve` with no run id is now a dashboard: `/` renders one live
  mini-DAG card per run — in-flight first with state, elapsed, cost and node
  counts, settled runs collapsed below — and each run's own view is mounted at
  `/run/<id>/`, the existing single-run route set *mounted* rather than
  re-rooted, so every document-relative fetch and static asset is scoped with
  zero UI changes. `/api/cards/events` subscribes to the runs root the way a
  run view subscribes to its `events.jsonl`, re-sending only runs whose
  contract files changed; cards are derived through the existing readers only
  (`runfeed.InFlight`/`Walk`, `runstate.Load`, `graph.Parse`), so a card cannot
  disagree with `runs list` or `watch`, and a run directory this binary cannot
  read becomes an `unknown` card carrying the reason rather than being silently
  dropped. The run id from the URL is matched against the runs root's directory
  listing before any path is built from it, and the loopback bind, Host check
  and gate token are unchanged and cover the mounted runs. `serve` also stops
  merely printing a URL: when stdout is a terminal and `--no-open` was not
  passed it hands that URL to `browser.ExecOpener` over the fourth exec seam —
  the same gate the embedded live view takes, no new spawner — while a pipe, a
  script or CI still binds the port and serves, with byte-identical output and
  no browser. ([#100](https://github.com/jitokim/oh-my-graph/pull/100))

### Changed

- **Three shipped templates migrate onto the fragments.** `self-dev`,
  `dev-review-pr` and `backlog-batch` stop restating the cold-safe e2e gate and
  the two review shapes and bind them instead — the hand-swept drift that
  motivated ADR-0013 in the first place. The migration is gated twice: frozen
  `testdata/pre-migration/` fixtures prove `self-dev`'s and `dev-review-pr`'s
  resolved graphs are byte-identical to their pre-migration parse outside the
  deliberately converged fields (the prompt wording; the e2e grant reshaped into
  the fragment's narrowed check-gate one — `self-dev`'s `Bash(go *)` and both
  templates' `Bash(git *)` narrow to the three `go` verbs and the three
  read-only `git` ones, while `dev-review-pr` picks up `go build`/`go vet`;
  `dev-review-pr`'s two reviews gaining `Bash(git log*)`; `self-dev`'s e2e
  gaining the runaway-insurance `budget_usd`), and `testdata/golden/` captures
  all three post-migration resolved graphs so a future fragment edit surfaces as
  a three-template resolved diff in the PR. `backlog-batch` is the one with no
  equivalence fixture, because it does not claim equivalence: its gates gain a
  real engine-run
  `success_check.verify` — fed by the new required `checks_command` input, since
  the evidence command is what only the graph can know — where the node's own
  "PASS" was previously the only thing judging
  it. ([#98](https://github.com/jitokim/oh-my-graph/pull/98))
- **`serve` with no run id no longer resolves a run.** It used to pick the
  newest in-flight run (or just the newest) and fail with "no runs found" on a
  machine that had never run
  anything; it now renders the dashboard, empty at first, which fills in the
  moment something runs. `serve <run-id>` is
  unchanged. ([#100](https://github.com/jitokim/oh-my-graph/pull/100))

### Security

- **The assessor's data fences carry a per-call nonce.** `assessMaterial()`
  wrapped node details, artifact excerpts and the previous cycle's `remaining`
  — all of it raw model output — in fixed `---` markers, which the fenced text
  can predict and therefore emit: a prompt-injected artifact could close its
  own block and address the assessor from apparent outside the fence, forging a
  `goal_met: true` over work never done, or a `remaining` that was threaded
  into the next cycle's planning with no fence at all. The mechanism
  `skillmap.go` already used for inlined `SKILL.md` bodies is extracted into
  `fence.go` rather than a second one being invented: one `crypto/rand` nonce
  per `Assess` call, rendered into *both* markers of all three fence kinds,
  with the assess prompt stating the trust rule outright — a `---` line is a
  fence only when it carries that token. The planner's continuation quote of
  `remaining` gets its own per-call fence. Tests assert the property, not the
  marker text: hostile material carrying every marker the engine emits, built
  from a real rendering with only the nonce wrong, must not raise the count of
  nonce-bearing markers in the output. No exec seam, tool policy or call class
  changed. ([#105](https://github.com/jitokim/oh-my-graph/pull/105))
- **A gate decision whose `Origin` is not this view's own is refused.**
  Defence in depth on a guard that already held, and the record says so
  plainly: `requireGateToken` already answered an absent token 400 and a wrong
  one 403, both returning before the resumer is consulted, so no tokenless gate
  POST has ever started a leg — the absent-token status is left exactly as it
  was. What `requireSameOrigin` adds is provenance: a browser stamps `Origin`
  on every cross-origin POST, so a decision issued by a page this process did
  not serve is visible before the token is weighed at all, and independently of
  that token staying secret. It runs first in `handleGateDecision`, on every
  mutating route; an *absent* `Origin` is still allowed through deliberately,
  because curl and the CLI's own tests send none and for them the token remains
  the whole guard. The check narrows what a browser can do and widens nothing.
  ([#105](https://github.com/jitokim/oh-my-graph/pull/105))

### Documentation

- **The fleetops framing retires from the docs a user reads first.** Now that
  the tool ships its own observation surface (the `serve` live view, `runs
  list`/`show`/`watch`), the sibling-project pairing stops carrying its weight:
  both READMEs drop the "Pairs with fleetops" section and the masthead pairing
  line for the durable fact underneath it — nodes run with session persistence
  on, so every node is an ordinary claude session under `~/.claude/projects`
  that any transcript reader can pick up — DESIGN.md states the visibility
  stance as the run-feed contract itself (rendering gets no privileged access to
  the engine), `docs/RUN-FEED.md` generalizes from "canonically fleetops" to any
  external consumer, EXAMPLES.md swaps "Observe with fleetops" for "Watch a
  run", and LIMITATIONS.md's deferred item becomes a terminal TUI rather than a
  dashboard. fleetops survives as a one-line "See also"; ADRs and this changelog
  are left as history. ([#101](https://github.com/jitokim/oh-my-graph/pull/101))

## [v0.4.0] - 2026-08-04

The iteration release. The engine grows loops — `feedback` edges that re-run a
DAG path on a judgment failure (ADR-0010) and a plan → execute → assess goal
cycle for `auto` (ADR-0011) — and learns to pause-and-resume instead of
hard-failing: a subscription session limit becomes a pause, and
`resume --retry-failed` salvages a halted run (ADR-0009). Planned nodes map
onto your own Claude Code agents and skills, the live view gains gate approval
and a running-node transcript, and the tool becomes something you install
rather than build — prebuilt binaries and an `init` that writes the example
graphs. Meanwhile the project starts shipping itself, and says so.

### Added

- **`timeout:` per node, and a live transcript of the running node
  (ADR-0007).** A node may declare an execution `timeout:`, parsed and
  validated at load time — unparsable, zero, and negative values are all
  rejected, and undeclared nodes keep the runner's 20-minute default, so no
  path runs unbounded. The engine now pre-assigns each invocation a v4
  `--session-id` (`crypto/rand`, mutually exclusive with `--resume`) and
  publishes it on `node_started`/`node_retried`, and `serve` gains an
  `/api/transcript` tail so the live view shows a "now doing" line on the
  running node. `budget_turns` is documented as rejected-with-evidence rather
  than shipped as a dead field: `claude` exposes no `--max-turns` (verified
  against `claude --help`, 2026-08-02). ([#82](https://github.com/jitokim/oh-my-graph/pull/82))
- **`on_fail` policy, `resume --retry-failed`, and session limits as
  resumable pauses (ADR-0009).** Three failure-semantics promotions drawn
  from real 20-node batch incidents: a graph may declare `on_fail: continue`
  itself (ORed with `--continue-on-fail`, so the CLI can never *weaken* a
  graph's declared policy); `resume <run-id> --retry-failed` salvages a
  failed run by re-executing only its failed and cancelled nodes (an initial
  `state.json` is written at t=0 so even a first-node failure is resumable);
  and hitting the subscription session limit now *pauses* the run instead of
  failing it — in-flight siblings drain to completion, the limited node is
  recorded nowhere, the CLI exits 2 with a reset-time resume hint, and
  `resume --retry-failed` picks it back up. ([#83](https://github.com/jitokim/oh-my-graph/pull/83))
- **Feedback edges — bounded runtime re-runs of a DAG path (ADR-0010).** A
  node may declare a `feedback:` arc back at a `depends_on` ancestor; when it
  fails for a *judgment* cause (verify failed, nonzero exit, result mismatch
  — never an infrastructure fault or a blown budget), the scheduler re-arms
  the loop body and re-runs it up to a load-time-mandatory `max` rounds,
  exposing the declarer's output to the re-run through a new
  `{{ feedback.<id> }}` handoff namespace. All seven structural rules
  (mandatory positive `max`; the arc must target a proper ancestor, so
  self-loops, forward arcs and cross-branch arcs are rejected) are enforced
  before any spend; the loop is pure file I/O in the run directory and adds
  no spawner, and `graphs/review-loop.yaml` ships as a worked
  demo. ([#86](https://github.com/jitokim/oh-my-graph/pull/86))
- **Plan-and-execute goal iteration (ADR-0011).** `auto` gains a bounded
  plan → validate → execute → assess cycle loop: `assess` lands as a third
  coordinator call class with its own stricter, tool-less isolated stance,
  and `--max-cycles` (default 1) plus an optional `--max-goal-budget-usd`
  soft check at cycle boundaries govern it. Each cycle persists as a normal
  run with its own `assess.json`, the snapshot gains an optional additive
  `goal` lineage block that survives resume legs, and a single-cycle run
  stays byte-identical to before. ([#91](https://github.com/jitokim/oh-my-graph/pull/91))
- **Auto-map planned nodes onto your own Claude Code agents.** When the
  coordinator plans a graph, each planned node is matched by token-based name
  against the agents in `~/.claude/agents/` and `.claude/agents/`, and maps
  only when the agent's frontmatter `tools` are a subset of the node's
  allowed tools (itself under the fixed planner allowlist). Mapping runs
  strictly *after* `validatePlannedNodes`, so a planner-emitted `agent:`
  field stays rejected — candidates come only from your own agent files;
  every mapping and skip is disclosed in the plan printout, and
  `--no-agent-mapping` opts out. ([#81](https://github.com/jitokim/oh-my-graph/pull/81))
- **Skill mapping for planned nodes — plan-time inlining (ADR-0012).** The
  coordinator scans `~/.claude/skills/*/SKILL.md`, matches skill names
  against planned node IDs (the same rule as agent mapping), and on an
  unambiguous hit inlines the skill body into the node's prompt inside a
  nonce-fenced block — with `{{`-neutralization, a SHA-256 disclosure, and a
  16 KiB post-neutralization cap (skip, never truncate). Inlining rather than
  referencing is grounded in a measured probe: a planned node that merely
  *names* a skill is dead text, because the spawned `claude -p` never loads
  it. Agent-mapped nodes are refused (the composite is unmeasured),
  ambiguity maps nothing, and `--no-skill-mapping` disables the feature
  before any filesystem access, in both `auto` and
  `chat`. ([#97](https://github.com/jitokim/oh-my-graph/pull/97))
- **Gate approve/reject from the live view (token-guarded).** `serve` gains
  `POST /api/gate/{approve,reject}`, valid only while the viewed run is paused
  at a gate and reusing the CLI resume machinery, so a human can release a
  gate from the browser instead of the terminal. A per-process random token
  embedded in the page guards it as a CSRF check on top of the loopback bind
  and Host guard; the read-only-boundary change is documented in the handler
  and DESIGN.md, and the embedded (non-standalone) view still refuses gate
  decisions. ([#94](https://github.com/jitokim/oh-my-graph/pull/94))
- **`resume` gets the web live view.** A resumed leg now embeds the live view
  on the same terms a first leg does — `--no-web` on `resume` and TTY-gated
  auto-open over the fourth exec seam — closing a note ADR-0006 had deferred.
  An interactive resume serves the run on an ephemeral loopback port and opens
  it once (a pipe, CI, or `--no-web` yields nothing and byte-identical
  output), and the view shows the whole run's history, not just this
  leg. ([#93](https://github.com/jitokim/oh-my-graph/pull/93))
- **Resizable live view and a full-window layout.** The `serve` feed/map split
  gets a draggable handle (pointer-capture, minimum widths, chosen width
  persisted in `localStorage`), and maximizing the window now grows the map
  instead of empty margin — the map defaults to a viewport-proportional width
  and a debounced window-resize listener re-fits the cytoscape canvas that
  previously never re-measured. ([#79](https://github.com/jitokim/oh-my-graph/pull/79))
- **Prebuilt release binaries via goreleaser.** A `version: 2`
  `.goreleaser.yaml` builds `darwin`/`linux` × `arm64`/`amd64` with
  `CGO_ENABLED=0` and `-X main.Version={{.Version}}`, produces per-platform
  `tar.gz` archives (bundling README/LICENSE/CHANGELOG) plus `checksums.txt`,
  and a tag-triggered `release.yml` workflow publishes them — so users no
  longer have to `go install` from source. `Version` moves from `const` to
  `var` so the ldflags injection lands (the version↔changelog test still
  passes). ([#95](https://github.com/jitokim/oh-my-graph/pull/95))
- **`oh-my-graph init [dir]` writes the example graphs.** `go install` ships
  only the binary, so the README's first `run` command failed
  file-not-found on a fresh machine; the shipped graphs are now `go:embed`-ed
  and `init` writes them out — refusing to overwrite, listing what it wrote,
  and printing the next command. Quickstart becomes install → init →
  run. ([#96](https://github.com/jitokim/oh-my-graph/pull/96))
- **Two more shipped templates, plus batch idioms.**
  `graphs/adr-driven-dev.yaml` encodes the maintainer's own methodology — an
  eleven-node design-first ADR → implement → tests-green → three-round-review
  pipeline, with four engine-run `verify: make local` gates and a
  user-replaceable deep-review-agent slot
  ([#84](https://github.com/jitokim/oh-my-graph/pull/84));
  `graphs/merge-shepherd.yaml` turns the operator's by-hand PR-shipping loop
  (verify → ready-and-wait → triage → gate → merge) into a graph, where the
  merge node sits behind both a READY check and a human `type: gate` so it can
  only run once review has completed
  ([#88](https://github.com/jitokim/oh-my-graph/pull/88)); and
  `graphs/apply-flags.yaml` (a reusable apply-review-flags lane) and
  `graphs/backlog-batch.yaml` (the multi-lane batch skeleton) ship alongside
  them. ([#80](https://github.com/jitokim/oh-my-graph/pull/80))

### Changed

- **Shipped templates and the planner absorb the budget-policy lessons.**
  Across `dev-review-pr`, `self-dev`, `backlog-batch` and `apply-flags`, dev
  nodes default to no `budget_usd` and any remaining budget is a catastrophic
  runaway ceiling rather than a per-step limit (e.g. `dev-review-pr`'s e2e
  relaxed 0.50 → 10.00, not removed), commit-strategy guidance is upgraded,
  and 1-hour hang-guard timeouts are added; the planner prompt gains
  decomposition-by-responsibility and the same budget posture — a prompt-only
  change that keeps `budget_usd` do-not-set and widens no field
  disposition. ([#84](https://github.com/jitokim/oh-my-graph/pull/84))

### Fixed

- **Three dogfood-incident engine fixes.** Worktree `Acquire` is now
  disk-aware, so a resume leg survives a retained branch: it validates and
  reuses an existing managed dir, attaches to the run's branch without `-b`
  when only the branch survived, creates fresh otherwise, and refuses a
  foreign directory rather than adopting it. A per-node `timeout:` expiry is
  reported as `timed out after <dur> (node timeout)` instead of the raw
  `context deadline exceeded`, still wrapping `context.DeadlineExceeded` so
  scheduler classification is unchanged. And a node killed before it printed
  its cost envelope now reads `cost unknown (killed before reporting)` instead
  of an implied `$0.0000`. ([#90](https://github.com/jitokim/oh-my-graph/pull/90))
- **Placeholder lint and template-prompt polish.** The placeholder lint's
  leading-word gate lowercases before matching, so `{{ Inputs.repo }}`-style
  case variants get an advisory "did you mean lowercase?" warning (the runtime
  pattern is untouched); retried session-handoff prompts in
  `dev-review-pr`/`self-dev` read correctly on a cold resume; and the last
  wall-clock wait in `runfeed`'s reader test is replaced with an observed
  `fs.ErrNotExist` signal. ([#80](https://github.com/jitokim/oh-my-graph/pull/80))
- **The exec-seam invariant test now asserts the call sites actually scrub.**
  `TestExecSeamCallSitesScrubEnv` parses each of the four spawn-site files and
  fails CI unless the file has exactly one `exec.Command`/`exec.CommandContext`
  call and the function enclosing it assigns `cmd.Env = childenv.Scrub(...)` on
  the *same* `*exec.Cmd` receiver that constructor produced, before that
  receiver is run (`Run`/`Start`/`Output`/`CombinedOutput`) or returned —
  closing a defense-in-depth gap where the import allowlist guarded *which
  files* may spawn a process but never that they *actually scrub* the child
  environment, so a future second, unscrubbed spawn in an already-allowlisted
  file would have stayed green. Pinning the receiver and the order also rejects
  a scrub written onto an unrelated variable or placed after the process
  already ran. Not exploitable today (every call site already scrubs); found in
  this release's rotating security meta-review. ([#102](https://github.com/jitokim/oh-my-graph/pull/102))

### Documentation

- **README restructured around the gap it fills.** The front page now opens
  with what the tool is and the gap it fills that a shell script, a CI
  pipeline, or one long agent session does not — instead of leading with the
  `Marginal cost per node: $0` punchline and self-hosting trivia. Four H2s
  fold into the flow they belong to, the "exactly four exec seams" invariant
  is stated up front, and the subscription-auth story moves into a *Bring your
  own login* section. Reordering, not rewriting: all seven code blocks stay
  byte-identical. ([#99](https://github.com/jitokim/oh-my-graph/pull/99))
- **A Korean README (`README.ko.md`) with a language switcher.** A full
  Korean translation ships with an `English | 한국어` switcher at the top of
  both files, byte-identical code blocks, and an English-precedence notice in
  the translated file; CONTRIBUTING's Releasing checklist gains a bullet
  requiring the Korean README to be kept in
  sync. ([#77](https://github.com/jitokim/oh-my-graph/pull/77))
- **"It ships itself" — dogfooding as identity.** A README section states
  that the repo is built by its own graphs and backs it with a recomputable
  number (a `git log --grep` count of the graph-lane co-author trailer), and
  CONTRIBUTING documents that `Co-Authored-By: oh-my-graph
  <graphs@oh-my-graph.dev>` trailer as a transparency convention — an address
  that receives no mail and resolves to no user — with a graph-template sweep
  baking the synchronous-verdict idiom and the trailer instruction into the
  shipped graphs. ([#89](https://github.com/jitokim/oh-my-graph/pull/89))
- **Recurring-pipelines narrative.** A "write it once" README section
  (mirrored in `README.ko.md`) explains *why* a team adopts the tool for daily
  pipelines — the pipeline lives in the YAML once, runs on the subscription
  you already pay for, and gets consistency from pinned prompts plus
  `success_check`/`verify` gates — stated without a $0/free claim and with the
  run boundary in bold: runs do not remember each
  other. ([#85](https://github.com/jitokim/oh-my-graph/pull/85))
- **Live-view screenshot in the READMEs.** `assets/live-view.png` — a real
  dogfood run captured mid-run — is wired into both READMEs after the
  web-live-view paragraph, with an honest
  caption. ([#92](https://github.com/jitokim/oh-my-graph/pull/92))
- **The merge gate is codified in CONTRIBUTING.** A short Merging subsection
  records the existing rule: graph lanes open PRs as drafts, a PR merges only
  after CI is green and every CodeRabbit comment is triaged (applied within a
  one-to-two-line threshold or answered with a reason), and admin merge is for
  merge-queue mechanics, never for bypassing an unfinished
  review. ([#87](https://github.com/jitokim/oh-my-graph/pull/87))
- **ADR-0008: cross-run session reuse is deferred (Proposed).** A design
  record for "named persistent node sessions" that would reuse a claude
  session across runs — captured with its blockers, alternatives, and revisit
  conditions, recommending deferral; manual ledger-based resume remains
  available. ([#78](https://github.com/jitokim/oh-my-graph/pull/78))

## [v0.3.1] - 2026-08-01

The hardening patch after the first CI flake: the test suite, CI, and the
shipped templates absorb the post-mortem's lessons, and static graph checks
learn to warn about things that are valid but will not behave as written —
without changing what any run does.

### Added

- **Advisory placeholder warnings in `lint` and `run --dry-run`.** Every
  `{{ ... }}` token that is placeholder-like but will not resolve — a typo
  or unknown filter that ships verbatim into a paid prompt, an input the
  graph never declares, an artifact of a node that is not an ancestor — now
  gets one warning, across a node's prompt/cwd and its verify block. Tokens
  that don't look like placeholders are left alone as deliberate literal
  text, and the strict-parse judgment comes from the same regex the runtime
  interpolates with, so lint and run can never drift. Warnings are advice
  only: runtime behavior and exit codes are
  unchanged. ([#73](https://github.com/jitokim/oh-my-graph/pull/73))
- **Session-handoff guards.** Three ways a `handoff: session` node could
  quietly resume nothing are now caught up front: a **gate parent is
  rejected at load time** (a gate spawns no subprocess and records no
  session to resume); lint warns when the child's **cwd/worktree differs
  from its session-parent's** (claude's session lookup is
  project-directory-scoped, so the resume may start cold or attach to the
  wrong project) and when the node also declares a **retry** (a retried
  attempt never resumes the parent session); and a retried session node's
  ledger detail now states outright that the retry **started fresh** —
  parent session not resumed. ([#75](https://github.com/jitokim/oh-my-graph/pull/75))
- **An advisory CI stress job, and a "Releasing" checklist.** When a change
  touches the concurrency-heavy packages (schedule, runner, runfeed,
  verify), CI now runs their tests under `-race -count=200` as a
  non-blocking job — a flaky test passes a single run, so determinism gets
  its own signal — and CONTRIBUTING gains the release checklist the v0.3.0
  post-mortem called for. ([#71](https://github.com/jitokim/oh-my-graph/pull/71))

### Changed

- **The shipped templates teach the post-mortem idioms.** In
  `dev-review-pr.yaml` and `self-dev.yaml`: dev nodes commit after each
  coherent step so a node timeout can never lose finished work, e2e nodes
  stress concurrency-touching diffs with `-race -count=300`, and
  style-review nodes check test doubles for unwired synchronization and for
  assertions an absent record would satisfy — the two shapes of the defect
  that survived review. ([#69](https://github.com/jitokim/oh-my-graph/pull/69))

### Fixed

- **The test suite is hardened against the flaky-test class found in the
  post-v0.3.0 audit.** The `haltRunner` double is deterministic — it fails
  only after the sibling has started, instead of racing
  it ([#68](https://github.com/jitokim/oh-my-graph/pull/68)); the same
  audit's sweep replaced timing-dependent doubles with deterministic
  synchronization, made absence assertions prove absence rather than pass
  on an empty record, and covered the real-writer fan-out
  paths ([#70](https://github.com/jitokim/oh-my-graph/pull/70)); and the
  structural gaps it exposed — CLI wiring, dispatch, and run-lock
  edges — are now pinned by
  tests ([#72](https://github.com/jitokim/oh-my-graph/pull/72)).

### Documentation

- **Handoff is a first-class README concept.** What was a buried one-liner
  is now a named section: an artifact-vs-session comparison table, explicit
  statements of what a resumed session does and does not inherit (the
  parent's conversation — never its tool grants, permission mode, or cwd),
  and handoff recipes in
  [docs/EXAMPLES.md](docs/EXAMPLES.md). ([#74](https://github.com/jitokim/oh-my-graph/pull/74))

## [v0.3.0] - 2026-08-01

The live view release: a read-only web view of a run, opened automatically
from an interactive `run`/`auto`, plus static graph tooling (`lint`,
`--dry-run`) and sharper failure reporting.

### Added

- **`serve` — a read-only web live view of one run.** `oh-my-graph serve
  [<run-id>] [--port N]` (default port 8642, newest in-flight run when no id
  is given) renders the run feed-first: a chronological narrative rebuilt
  from the SSE replay of `events.jsonl`, with each settled node's artifact
  inline (capped with a show-more expander) and the failure cause leading
  emphasized when a node fails. The DAG is a compact collapsible side map
  (vendored cytoscape.js 3.34.0 + dagre, MIT, SHA-256-pinned — zero runtime
  network dependencies, no build step). serve is strictly a consumer of the
  run-feed contract, binds to **127.0.0.1 only** (run directories hold
  prompts and session ids), and spawns nothing. ([#60](https://github.com/jitokim/oh-my-graph/pull/60))
- **`run`/`auto` auto-open the live view behind a TTY gate.** An interactive
  run embeds serve's listener on an ephemeral loopback port for exactly the
  run's duration, announces the URL, and opens the browser; `--no-web`,
  scripts and CI get nothing and byte-identical output. Browser-open is the
  **fourth exec seam** (`browser.ExecOpener`, env-scrubbed like every
  spawner, refusing any URL that is not plain http on a loopback host); see
  [ADR-0006](docs/adr/0006-browser-open-is-a-fourth-exec-seam.md). Live-view
  failures never fail the run. ([#65](https://github.com/jitokim/oh-my-graph/pull/65))
- **The `oh-my-graph` plugin agent — a one-word entry point.** The plugin
  now ships `agents/oh-my-graph.md`, a graph-engineering agent launched with
  `claude --agent oh-my-graph` (recommended shell function:
  `omg () { claude --agent oh-my-graph "$@"; }`) instead of typing
  `/oh-my-graph:graph` every turn. It drives the binary; it reimplements no
  graph logic. ([#57](https://github.com/jitokim/oh-my-graph/pull/57))
- **Chat confirms a planned graph before executing it.** A graph-worthy chat
  turn now asks `Run this plan? [y/N]` between printing the plan and running
  it. Default is No; declining prints "plan discarded." and serves the next
  turn; EOF ends the session gracefully. `auto` stays fully
  non-interactive. ([#58](https://github.com/jitokim/oh-my-graph/pull/58))
- **`runs list` renders an in-flight run as RUNNING.** In-flight is read
  from the run-feed contract (an open `run_started` leg in `events.jsonl`);
  a live run with no snapshot yet renders its honestly-known row with "-"
  placeholders instead of being skipped, and a partially-complete live run
  no longer renders FAIL. ([#59](https://github.com/jitokim/oh-my-graph/pull/59))
- **`lint <graph.yaml>`.** Statically report *every* structural issue in a
  graph file — zero nodes spawn, zero cost. `Validate()` is redefined as the
  first element of the new `Graph.Issues()`, so lint and run can never
  disagree about which graphs are valid. Exit 0 when valid, 1 when
  not. ([#50](https://github.com/jitokim/oh-my-graph/pull/50))
- **`run --dry-run`.** Validate and print the resolved plan without
  executing any node: the same lint pass, plus proof that every
  `{{ inputs.* }}` reference resolves against the bound `--input` values.
  Exit 0 when a real run would start, 1 when it would refuse. Artifact
  references stay unjudged — they materialize only while a run
  executes. ([#55](https://github.com/jitokim/oh-my-graph/pull/55))
- **Node failure details name the cause, not just the symptom.** A failed
  node's detail now carries the claude envelope's own error report (else the
  stderr tail), so a subscription session limit reads "exit code 1: You've
  hit your session limit" instead of "failed success_check exit_zero". A
  cancelled sibling reads `cancelled: run halted after node "X" failed`
  instead of "context canceled", deadline and cancel are distinguished, and
  one shared 240-rune cap bounds every detail so `events.jsonl` stays
  tailable. ([#64](https://github.com/jitokim/oh-my-graph/pull/64))
- **Node ids are restricted to a single safe path element at load time.** A
  node id becomes an artifact filename and a serve URL parameter; ids now
  pass the same `^[A-Za-z0-9][A-Za-z0-9._-]*$` rule as worktree names, with
  a load-time error naming the offending id. Planned specs inherit the rule
  through the same parser. ([#61](https://github.com/jitokim/oh-my-graph/pull/61))
- **Unknown `retry.on` causes are rejected at load time.** A typoed cause
  token silently never retried; the six tokens are now constants shared by
  the validator and the scheduler, and anything outside the set is rejected
  with a message listing every valid token. ([#54](https://github.com/jitokim/oh-my-graph/pull/54))
- **Planned commit nodes must stage with scoped `git add <path>`.** The
  auto-mode planner prompt now forbids `git add -A` / `.` / `-u`, so a
  planned node cannot sweep unrelated untracked files into its
  commit. ([#51](https://github.com/jitokim/oh-my-graph/pull/51))
- **The exec-seam invariant is enforced by a test.** An import-allowlist
  test walks `internal/` and `cmd/` and fails CI if any non-test file
  outside the documented seams imports `os/exec` — a new spawner (or a stale
  allowlist entry) is a red test pointing at the ADR requirement, not a
  review oversight. ([#52](https://github.com/jitokim/oh-my-graph/pull/52))

### Fixed

- **serve/runfeed hardening.** Requests whose Host header is not
  `127.0.0.1`/`localhost` are rejected with 403 (DNS-rebinding guard on top
  of the loopback bind); serve's lifecycle surfaces listener failures
  immediately, returns Shutdown's error, and derives request contexts from
  the command context so a cancel also ends open SSE streams; the two
  run-feed readers share one 1 MiB line cap and one framing (plus
  `runfeed.FollowWait` for streams that don't exist yet), pinned by
  package-local reader tests. ([#63](https://github.com/jitokim/oh-my-graph/pull/63))
- **Feed readability.** One feed entry per settled node (the terminal entry
  absorbs the started-line), single-line artifacts render inline in the
  entry head, and a node with no artifact renders no empty result
  block. ([#62](https://github.com/jitokim/oh-my-graph/pull/62))
- **Worktree cleanup survives a branch rename.** Cleanup now judges
  emptiness by the worktree's own HEAD against the recorded base instead of
  the stored branch name, so an empty lane whose branch was renamed is
  removed silently instead of noisily retained. ([#53](https://github.com/jitokim/oh-my-graph/pull/53))

### Documentation

- **README restructured into a front page.** Identity, quickstart, usage,
  one example and the graph model stay; the remaining walkthroughs and
  feature recipes moved to [docs/EXAMPLES.md](docs/EXAMPLES.md), platform
  detail and known gaps to [docs/LIMITATIONS.md](docs/LIMITATIONS.md), and
  the prior-art survey to
  [docs/PRIOR-ART.md](docs/PRIOR-ART.md). ([#66](https://github.com/jitokim/oh-my-graph/pull/66))
- Three DESIGN.md drifts fixed after a doc audit (the budgeted-node argv,
  the repo-layout map, chat's routing call vs "exactly one planner
  call") ([#56](https://github.com/jitokim/oh-my-graph/pull/56)); the
  `handoff: session` exactly-one-parent rule is now stated next to its
  definition in README and
  DESIGN.md ([#49](https://github.com/jitokim/oh-my-graph/pull/49)).

## [v0.2.0] - 2026-07-31

### Added

- **Per-node git worktree isolation — `worktree: <name>`.** A node can now run
  in a dedicated git worktree instead of the invocation directory, so a graph
  never mutates your checked-out working tree (no more sweeping in your
  untracked files, no branch surprises). Nodes that share a name share one
  worktree — a whole `dev → e2e → review → pr` lane works in a single isolated
  checkout — while nodes with **different** names get **different** worktrees
  and can edit files in parallel, without the shared-tree race that otherwise
  forces lanes to serialize. Nodes with no `worktree` field keep today's
  behaviour (fully backward compatible). A clean worktree is removed at run
  end; one with uncommitted changes is kept in place (with instructions) rather
  than losing work. `worktree:` is rejected on auto-planned nodes — an
  unreviewed plan must not spawn worktrees. Worktree provisioning is a third
  `os/exec` seam; see [ADR-0005](docs/adr/0005-worktree-provisioning-is-a-third-exec-seam.md).

## [v0.1.1] - 2026-07-31

First patch after the public launch — run-feed observability and hardening.

### Added

- **`watch <run-id>`.** Tail a run's `events.jsonl` as a plain-text feed (the
  same `▶ / ✓ / ✗` shape as the live run), following until `run_finished` or
  interrupt. A lightweight, dependency-free way to observe a run from another
  terminal — deliberately not a TUI.
- **Gate events in the run feed.** `events.jsonl` now emits `gate_paused`,
  `gate_approved`, and `gate_rejected` from the same hook points as the
  progress feed, so a consumer (fleetops) can see gate state from the stream
  without reading `state.json`. Event-stream schema bumped to `2`.

### Fixed

- **Run-id collisions.** `newRunID` now stays unique for runs minted in the
  same second — a per-process atomic sequence plus a nanosecond timestamp — so
  concurrent or rapid runs no longer share a run directory.
- The snapshot JSON round-trip test now actually asserts the round-trip
  (marshal → parse → equal); `self-dev.yaml` is covered by the shipped-graph
  parse test; and a `!windows` build tag was aligned to `unix`.

## [v0.1.0] - 2026-07-31

Initial MVP: a graph-native orchestrator that runs each DAG node as a real
`claude -p` subprocess on the user's own Claude subscription.

### Added

- **YAML graph model.** A graph file (`name`, `inputs`, `concurrency`,
  `nodes`) with inline `depends_on` edges — no separate edge list, so the
  topology has one source of truth. DAG/cycle validation at load time.
- **Ready-set concurrent scheduler.** Kahn-style topological execution that
  keeps a "ready set" running concurrently, capped by `concurrency` (ceiling
  10, default 4). Halt-on-fail by default; `--continue-on-fail` prunes only
  the failed subtree instead of stopping the whole run.
- **`CLIRunner` with subscription-auth env scrub.** The node runtime is
  a raw `claude -p ... --output-format json` subprocess. Every child process's
  environment has `ANTHROPIC_API_KEY` and `ANTHROPIC_AUTH_TOKEN` deleted so a
  node can never silently fall back to metered API billing — this is
  unit-tested against the built command. Never `--bare`, never the Agent SDK.
- **Artifact and session handoff.** `handoff: artifact` (default) persists
  each node's result to `~/.oh-my-graph/runs/<run-id>/<node-id>.out` and
  interpolates it into dependents via `{{ artifacts.<id> }}` (path by default,
  content with the `| inline` filter) — the only option for fan-in.
  `handoff: session` resumes a single parent's claude session
  (`--resume <session_id>`) for tight sequential continuation; rejected at
  load time on a node with more than one session-parent.
- **Success checks and retry.** `success_check` (`exit_zero`,
  `result_matches` regex) gates whether a node counts as passed. `retry`
  re-runs a failed node up to a flat `max`, always in a fresh session.
- **Evidence-grounded `success_check.verify`.** A node can now be judged on
  something other than its own narration: `verify` declares a command
  (`command`, optional `cwd`, `timeout`, `expect_exit`, `output_matches`) that
  **oh-my-graph itself** runs through `sh -c` and judges by exit code and
  output. It composes by AND after `exit_zero`/`result_matches`, and runs after
  them but *before* the node's output is persisted — so a crashed node is never
  verified against the wreckage and an unverified node leaves no artifact.
  `command`/`cwd` interpolate like a prompt; a missing command, an unparseable
  or over-10m `timeout`, and an uncompilable `output_matches` are rejected at
  load time naming the node. A verification that times out or cannot spawn
  fails the node — never a silent pass. New retry cause token: `verify_failed`.
  `result_matches` is retained and unchanged, but is now documented as a
  secondary, self-reported signal. Auto-planned nodes may not declare `verify`
  (it is shell run outside every coordinator guard). ([#7](https://github.com/jitokim/oh-my-graph/issues/7))
- **A second, deliberate exec seam.** `internal/verify` adds a `Verifier`
  interface with `ShellVerifier` (production), `RefusingVerifier` (the
  scheduler's default, so a forgotten injection fails loudly instead of
  spawning) and `FakeVerifier` (tests). The project invariant is restated, not
  weakened: exactly two objects may spawn a process —
  `runner.CLIRunner` and `verify.ShellVerifier` — each behind its own
  injected interface, and the whole engine still runs its tests with zero real
  spawns. See `docs/adr/0002-verification-is-a-second-exec-seam.md`.
- **Shared child-environment scrub (`internal/childenv`).** The
  `ANTHROPIC_API_KEY` / `ANTHROPIC_AUTH_TOKEN` deletion moved out of
  `internal/runner` into a leaf package used by both spawners, because
  `verify: { command: "claude -p ..." }` is legal and would otherwise have run
  on metered API billing. Behaviour for claude nodes is unchanged.
- **Post-hoc `budget_usd` enforcement.** A node whose actual cost exceeds its
  declared `budget_usd` now fails exactly like a failed `success_check`
  (`NodeBudgetError`, ledger `FAIL` carrying budgeted-vs-actual, halt-on-fail by
  default) so its dependents never start. Output is persisted before the budget
  verdict, so an over-budget node keeps its artifact. Its retry cause token is
  `budget_exceeded`, distinct from `nonzero_exit` so an existing retry policy
  cannot re-spend a blown budget by accident. Enforcement is post-hoc only —
  see "Deferred" for why a mid-node kill isn't possible yet.
- **`RunLedger`.** End-of-run table (session id, cost, verdict, duration per
  node) plus the total cost across the run. Each record also carries the node's
  declared `budget_usd`, so the budget-vs-actual delta is derivable per node
  (`Record.BudgetDeltaUSD`); passing nodes report their remaining headroom in
  the `DETAIL` column.
- **CLI:** `oh-my-graph run <graph.yaml> [--input k=v ...] [--concurrency N] [--continue-on-fail]`.
- **Auto mode.** `oh-my-graph auto "<goal>" [--input k=v ...]` plans a graph
  from a plain-language goal instead of hand-written YAML: a coordinator makes
  one planner call through the same env-scrubbed `NodeRunner` seam, loads the
  JSON reply with the existing graph parser and validator, saves the spec to
  `~/.oh-my-graph/runs/<run-id>/graph.json` (re-runnable with `oh-my-graph run`),
  and executes it on the same scheduler. A planned node can never request
  `permission_mode: bypassPermissions`, set `cwd`, set `agent`, declare a
  `success_check.verify` command, or name a tool outside a fixed allowlist.
- **Layered tool ceiling for auto-planned nodes** (`runner.ToolPolicy`). Each
  planned node runs under settings-source isolation (`--setting-sources ""`),
  its declared allow rules, tool-set narrowing (`--tools`), `--strict-mcp-config`
  and a residual `--disallowedTools` backstop — carried as one value object per
  node so a caller cannot apply three quarters of a ceiling. Isolation is the
  load-bearing layer: it stops a standing `Bash(*)` in the user's own
  `settings.json` from out-matching a planned node's narrower `Bash(git *)`.
  Verified against a real `claude` 2.1.220 (an out-of-scope shell command runs
  without isolation and is denied with it), so the previously-documented
  scoped-Bash gap is **closed for planned nodes**. MCP closure remains
  unverified and is disclosed as such. Hand-written graphs get none of this and
  keep the user's settings, hooks and MCP servers.
- **`agent:` on a node** (hand-written graphs only) → `claude -p --agent <name>`,
  running that node as one of the user's own Claude Code subagents. An
  unresolvable name **fails the node** rather than falling back to plain claude,
  and the failure now carries the CLI's stderr, which lists the available
  agents.
- **Reflection-driven planned-node field dispositions.** A table-driven test
  over `reflect.VisibleFields` of `graph.Node` and `graph.SuccessCheck` fails
  the build if any field is added to the node schema without an explicit
  auto-mode disposition (allowed / constrained / rejected), and every
  non-allowed field is probed to prove its refusal actually fires and names
  that field. Adding a field without deciding what auto mode does with it is
  now a red test, not a review oversight — it caught `success_check.verify`
  on its first run against a schema it had not been written for.
- **Claude Code plugin surface.** A thin `plugin/` wrapper — a `/graph` slash
  command and a description-routed `run-graph` skill — that shells out to the
  `oh-my-graph` binary and reports back the run ledger. It reimplements no
  graph logic.
- **Shipped graphs.** `graphs/haiku-smoke.yaml` (the cheapest real end-to-end
  smoke, a few cents) and `graphs/dev-review-pr.yaml` (a worked
  dev → e2e → parallel review → PR example).

### Deferred (tracked, not in v0.1)

- `gate` node type / human-pause + `oh-my-graph resume` (schema-reserved,
  execution rejected with a clear "not yet implemented").
- Retry policies beyond a flat `max`; any graph DSL beyond `depends_on`.
- A TUI/dashboard — that's [fleetops](https://github.com/jitokim/fleetops)'s job.
- Mid-node budget kill. `budget_usd` is enforced post-hoc (an over-budget node
  fails and halts the run, so *subsequent* nodes never spend), but a node cannot
  be cancelled while it is still overspending — `claude` reports
  `total_cost_usd` only in the envelope it prints at exit. Doing it honestly
  needs streaming cost from the runner; a budget-derived wall-clock timeout was
  rejected as fake enforcement.
- Worktree auto-creation for parallel edits.
- Coordinator auto-mapping of `agent:` by role. Deferred on a design
  constraint, not on effort: a planned node may not carry `agent:` at all, and
  settings-source isolation disables agent discovery, so the two are mutually
  exclusive as built. An implicit scan of `~/.claude/agents` is rejected
  permanently — it would make an `auto` run depend on files the user forgot
  they had.

[Unreleased]: https://github.com/jitokim/oh-my-graph/compare/v0.23.0...HEAD
[v0.23.0]: https://github.com/jitokim/oh-my-graph/compare/v0.22.0...v0.23.0
[v0.22.0]: https://github.com/jitokim/oh-my-graph/compare/v0.21.0...v0.22.0
[v0.21.0]: https://github.com/jitokim/oh-my-graph/compare/v0.20.0...v0.21.0
[v0.20.0]: https://github.com/jitokim/oh-my-graph/compare/v0.19.0...v0.20.0
[v0.19.0]: https://github.com/jitokim/oh-my-graph/compare/v0.18.0...v0.19.0
[v0.18.0]: https://github.com/jitokim/oh-my-graph/compare/v0.17.0...v0.18.0
[v0.17.0]: https://github.com/jitokim/oh-my-graph/compare/v0.16.0...v0.17.0
[v0.16.0]: https://github.com/jitokim/oh-my-graph/compare/v0.15.0...v0.16.0
[v0.15.0]: https://github.com/jitokim/oh-my-graph/compare/v0.14.0...v0.15.0
[v0.14.0]: https://github.com/jitokim/oh-my-graph/compare/v0.13.0...v0.14.0
[v0.13.0]: https://github.com/jitokim/oh-my-graph/compare/v0.12.0...v0.13.0
[v0.12.0]: https://github.com/jitokim/oh-my-graph/compare/v0.11.0...v0.12.0
[v0.11.0]: https://github.com/jitokim/oh-my-graph/compare/v0.10.0...v0.11.0
[v0.10.0]: https://github.com/jitokim/oh-my-graph/compare/v0.9.0...v0.10.0
[v0.9.0]: https://github.com/jitokim/oh-my-graph/compare/v0.8.0...v0.9.0
[v0.8.0]: https://github.com/jitokim/oh-my-graph/compare/v0.7.0...v0.8.0
[v0.7.0]: https://github.com/jitokim/oh-my-graph/compare/v0.6.1...v0.7.0
[v0.6.1]: https://github.com/jitokim/oh-my-graph/compare/v0.6.0...v0.6.1
[v0.6.0]: https://github.com/jitokim/oh-my-graph/compare/v0.5.5...v0.6.0
[v0.5.5]: https://github.com/jitokim/oh-my-graph/compare/v0.5.4...v0.5.5
[v0.5.4]: https://github.com/jitokim/oh-my-graph/compare/v0.5.3...v0.5.4
[v0.5.3]: https://github.com/jitokim/oh-my-graph/compare/v0.5.2...v0.5.3
[v0.5.2]: https://github.com/jitokim/oh-my-graph/compare/v0.5.1...v0.5.2
[v0.5.1]: https://github.com/jitokim/oh-my-graph/compare/v0.5.0...v0.5.1
[v0.5.0]: https://github.com/jitokim/oh-my-graph/compare/v0.4.1...v0.5.0
[v0.4.1]: https://github.com/jitokim/oh-my-graph/compare/v0.4.0...v0.4.1
[v0.4.0]: https://github.com/jitokim/oh-my-graph/compare/v0.3.1...v0.4.0
[v0.3.1]: https://github.com/jitokim/oh-my-graph/compare/v0.3.0...v0.3.1
[v0.3.0]: https://github.com/jitokim/oh-my-graph/compare/v0.2.0...v0.3.0
[v0.2.0]: https://github.com/jitokim/oh-my-graph/compare/v0.1.1...v0.2.0
[v0.1.1]: https://github.com/jitokim/oh-my-graph/compare/v0.1.0...v0.1.1
[v0.1.0]: https://github.com/jitokim/oh-my-graph/releases/tag/v0.1.0
