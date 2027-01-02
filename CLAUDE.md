# oh-my-graph — instructions for Claude Code

This is the project-level Claude Code config for **oh-my-graph** itself
(public, committed — no personal or private settings live here).

## What this project is

oh-my-graph is a graph-native multi-agent orchestrator: it runs each node of
a YAML-defined DAG as a real `claude -p` subprocess on the user's own
logged-in Claude subscription (never the metered Anthropic API). Nodes run
with session persistence on, so every node is also an ordinary claude session
in `~/.claude/projects` that any external tool can read.

Since ADR 0025 a run may instead select `--runtime codex`, which spawns
`codex exec` on the user's own Codex login by the same rule — one runtime for
the whole run, the provider's own CLI, that provider's saved login. Claude is
the default and the path every unqualified statement in this file describes.

**DESIGN.md is the spec.** Read it before touching the scheduler, the graph
schema, the `NodeRunner` interface, or handoff. If code and DESIGN.md
disagree, treat that as a bug in one of them, and fix both together — don't
let them drift apart.

## Load-bearing invariants — do not weaken these

- **Subscription-auth env scrub.** Every child process's environment must have
  `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY` and
  `CODEX_API_KEY` deleted, via the shared
  `internal/childenv.Scrub` — used by ALL spawners (a model node, a
  `success_check.verify` command, the git commands behind a node's
  `worktree:`, the browser launch of the `serve` URL, and the `gh pr list`
  of the remote snapshot). This keeps those
  variables from overriding the CLI's saved login (what that login is, see
  below). It is unit-tested in
  `internal/childenv/childenv_test.go` and at each call site
  (`internal/runner/claude_test.go`, `internal/verify/shell_test.go`,
  `internal/worktree/git_test.go`, `internal/browser/exec_test.go`,
  `internal/remote/gh_test.go`) — don't
  touch env construction without keeping those tests meaningful.
  There is ONE list and NO runtime branch: a Claude node drops the OpenAI
  switches and a Codex node drops the Anthropic ones. Splitting it in two —
  "each runtime only needs its own" — is the tempting optimisation, and the
  half that then falls behind a new provider variable bills silently, with
  nothing failing to say so.
- **The five exec seams.** Exactly five objects may spawn a process:
  `runner.CLIRunner` (a node's model CLI subprocess, claude or codex),
  `verify.ShellVerifier` (a node's evidence command),
  `worktree.GitManager` (the `git` commands the engine issues against the
  invocation repository: the worktrees behind a node's `worktree:`, and the
  remote snapshot's reads), `browser.ExecOpener` (the `open`/`xdg-open`
  launch of the `serve` URL) and `remote.GHRunner` (the one fixed, read-only
  `gh pr list` of the remote snapshot) — see
  `docs/adr/0002-verification-is-a-second-exec-seam.md`,
  `docs/adr/0005-worktree-provisioning-is-a-third-exec-seam.md`,
  `docs/adr/0006-browser-open-is-a-fourth-exec-seam.md` and
  `docs/adr/0046-the-engine-records-remote-changes-and-fails-only-when-the-operator-forbids-them.md`.
  Everything else (scheduler, CLI, handoff, ledger, coordinator) depends on
  the `NodeRunner`, `Verifier`, `worktree.Provider`/`worktree.RemoteObserver`,
  `browser.Opener` and `remote.PRLister` interfaces only, so the whole engine
  is testable via the scripted
  `FakeRunner`/`FakeVerifier`/`FakeManager`/`FakeOpener`/`FakePRLister` with
  zero real spawns. A sixth spawner needs its own ADR.
- **Artifact handoff is the default.** `handoff: artifact` persists a node's
  result to `~/.oh-my-graph/runs/<run-id>/<node-id>.out` (base overridable via
  `OMG_HOME`); `handoff: session`
  (resuming `--resume <session_id>`) is opt-in and only valid with exactly one
  session-parent, and a parent may have at most one `handoff: session` child
  (two would share one session).
- **Never a provider SDK. Never `--bare`. Never `--no-session-persistence`.**
  A node runs as the provider's own CLI subprocess — `claude` or `codex`, one
  runtime for the whole run (ADR 0025) — on whatever login that CLI has saved,
  with session persistence on (so every node stays observable as an ordinary
  session transcript). A second runtime widens which CLI, never the rule: no
  direct model API, and no flag that detaches a node from its session.
  Be exact about what the billing guarantee IS: oh-my-graph guarantees the env
  scrub above and never passing `--bare`, so nothing IT does switches a CLI off
  its saved login. It cannot guarantee that login is OAuth — `codex login
  --api-key` writes a key into `~/.codex/auth.json`, which no scrub touches, and
  the same holds for any credential a CLI persists on disk. SECURITY.md and
  `internal/childenv/childenv.go` state it in that narrower form ("can make the
  selected CLI ignore its saved login"); this file must not state it in a wider
  one.

See [SECURITY.md](SECURITY.md) for the full ToS/security stance and
[CONTRIBUTING.md](CONTRIBUTING.md) for how these invariants are enforced in
review.

## Build / test / smoke

```sh
make build      # go build -o bin/oh-my-graph ./cmd/oh-my-graph
make test       # go test ./... -race -count=1 — FakeRunner only, no real claude
make vet        # go vet ./...
make fmt-check  # gofmt -l . (CI gate)
make smoke      # MANUAL ONLY: real claude, a few cents, never in CI
```

All engine logic (scheduler, DAG validation, handoff, retry, halt-on-fail) is
covered by `internal/runner.FakeRunner` fixtures. If you add or change
scheduling/runtime behavior, write the test against `FakeRunner`, not a real
`claude` spawn.

## Repo layout (see DESIGN.md "Repo layout" for the authoritative version)

```
cmd/oh-my-graph/       CLI entrypoint and flag parsing
internal/graph/        Graph/Node value objects, YAML load, DAG validation
internal/schedule/     ready-set scheduler (the engine's core)
internal/runner/       NodeRunner interface, CLIRunner + its claude/codex protocols (argv, session, output), FakeRunner
internal/verify/       Verifier interface, ShellVerifier, RefusingVerifier, FakeVerifier
internal/worktree/     worktree Provider seam: GitManager (third exec seam), RefusingProvider, FakeManager
internal/browser/      browser Opener seam: ExecOpener (fourth exec seam), RefusingOpener, FakeOpener
internal/remote/       remote PRLister seam: GHRunner (fifth exec seam, the remote snapshot's `gh pr list`), FakePRLister
internal/childenv/     the shared child-env scrub policy (used by all five spawners)
internal/conventions/  `auto --conventions` (ADR 0041): validate the operator's named files, render + stage the prompt prefix, re-check the staged copy on resume
internal/fence/        the shared data fence: a per-call crypto/rand nonce in BOTH markers of any quote of untrusted text into a prompt, plus the head+tail bound on it
internal/invariants/   test-only: asserts exactly five spawner objects — only their seams' files import os/exec
internal/coordinator/  auto mode: goal → planner call → validated graph + ToolPolicies; agent mapping — scanned from ~/.claude/agents only, with the matched definition staged so a mapped node keeps ceiling layer 1 (ADR 0022) — and skill activation (ADR 0017, superseding ADR 0012's plan-time inlining); the goal loop
internal/handoff/      {{inputs}}/{{artifacts}} interpolation, artifact/session handoff, the advisory lint sweeps
internal/runstate/     state.json snapshot — atomic write, resume load, and the run lock (an flock a leg holds; ProbeLock reads it — ADR 0015)
internal/runfeed/      events.jsonl append-only event stream (consumer contract, docs/RUN-FEED.md)
internal/runstatus/    the ONE settled/in-flight/abandoned rule — open leg AND held lock (ADR 0015); runs list, the dashboard card, ResolveRun, the single-run view and watch all go through it
internal/serve/        `serve`: 127.0.0.1-only dashboard + per-run live view, a run-feed consumer
internal/ledger/       RunLedger (per-node + total cost/verdict summary)
internal/gate/         gate Decision + PauseController/RecordedController (human pause/approve)
graphs/                shipped example graphs + graphs/fragments/, embedded with //go:embed *.yaml fragments/*.yaml
docs/adr/              architecture decision records
```

## Work habits (Claude Code)

`.claude/settings.json` sets these up for interactive Claude Code sessions in this repo:

- **Acceptance-test lock.** Write the acceptance test FIRST, as `*_acceptance_test.go` or under `testdata/acceptance/`, before the feature work. Claude Code sessions here cannot Edit or Write those files: a human edits them, or the lock is changed in a reviewed PR.
- **Stop hook.** When a session stops, `scripts/check.sh` runs `make local`. On failure it sends the output tail back to Claude, up to 3 retries per session, then lets the session stop and tells the user to look. Before that it checks the acceptance lock: a locked acceptance file that existed at the merge base with `origin/main` and has been modified or deleted since (committed or not) fails the hook under the same retry rule, naming the paths, and `make local` is not run. When there is no work — a clean working tree and no commits ahead of `origin/main` — it runs no check at all, so review or summary sessions do not pay a build; a missing `origin/main` does not count as no work. It also skips `make local`, but never the acceptance lock, when that already passed on the same HEAD commit with the same content of `scripts/check.sh` itself, check command, `go version` and `go env GOFLAGS GOOS GOARCH CGO_ENABLED`, and the tree is clean. Ignored files count as not clean, except inside the two places `make local` itself writes, `bin/` at the repository root and any directory named `.oh-my-graph-go`; so do untracked files hidden by git config and assume-unchanged or skip-worktree files. A failure removes the commit's record, and anything uncertain runs the check, including an acceptance-lock check that could not be done (no merge base with `origin/main`, or its `git diff` failed). The record, in `oh-my-graph-check/` inside the working tree's own git directory (`.git/` in the main one; linked worktrees do not share it), prevents repeated work and is not evidence: a session could write it itself, and CI always runs everything. It is skipped in plan mode: the oh-my-graph planner runs `claude -p` in plan mode without `--setting-sources`, so it loads this file, edits nothing, and must not pay a multi-minute build per call. `CHECK_CMD` overrides the command (for testing); run by hand with `sh scripts/check.sh </dev/null`.
- **Deny list.** Reads of `.env` / `.env.*` and the destructive git commands `git reset --hard`, `git clean`, `git restore`.
- **REVIEW.md** says how to review a change here: correctness, safety and invariant findings in full, nits capped at 5.

Limits — do not read more into these than they give:

- Planned nodes of `oh-my-graph auto` run with `--setting-sources ""` (`coordinator.toolPolicyFor`), so none of this file applies to them; their ceiling is the engine's own grants. `--accept-loaded-user-config` drops that flag, and then it does load. The coordinator's own planner, chat-router and interviewer calls set no `--setting-sources` and do load it (hence the plan-mode skip). Hand-written graphs run with `run` set no `--setting-sources` either, so they load it as the user's own settings do.
- Deny rules on Edit/Write do not stop a Bash command (`sed -i`, `cat >`, `cp`) from writing a locked file. `scripts/check.sh` catches such writes at stop time, but only for locked files already on `origin/main` (present at the merge base), and only when `origin/main` is present locally. Bash prefix rules do not catch every spelling (`git -C dir reset --hard`, `env git clean`, a script that calls git). The lock and deny list stop accidents, not a determined session; review is still the guarantee.
