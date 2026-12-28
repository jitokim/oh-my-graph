# Limitations & platform notes

Detail moved out of the README: the full platform-support notes, the honest
gaps as of **v0.22.0**, and what is deliberately deferred. Where a gap has
already been closed on `main` but not in a tagged release, this file says so
in the paragraph that describes it rather than in the stamp.

## Platform support

| platform | status |
|---|---|
| **macOS, Linux** | fully supported |
| **WSL** | fully supported — a WSL build *is* a Linux build |
| **native Windows** | compiles and runs, best-effort — no Windows CI |

macOS and Linux are the supported targets, and CI builds and tests on Linux.
WSL needs no special handling: it is `GOOS=linux`, so it takes the identical
code path — provided the `claude` CLI and `sh` live inside the distro, since
every path and every spawn is WSL-side.

Native Windows compiles and a cancelled node still kills its child, but it is
best-effort. Two things to know before relying on it:

- **`verify` uses each OS's own interpreter.** Build tags select it at compile
  time: `sh -c` on unix (`internal/verify/shell_unix.go`), `cmd /c` on native
  Windows (`shell_windows.go`), each pinned by a build-tagged unit test. What
  still differs is shell *syntax* — `/c` and `-c` share the "run this command
  line and exit" contract, but a `success_check.verify` command written for `sh`
  will not necessarily run unchanged under `cmd`. That portability is the
  graph's to state, not the engine's. CI builds and tests on Linux only; the
  Windows path has never been exercised end-to-end.
- **No tree-kill.** Cancelling or timing out a verification signals the whole
  process group on unix (`internal/verify/procgroup_unix.go`); the Windows
  build (`procgroup_windows.go`) keeps stock `os/exec` behaviour and kills only
  the direct child, so descendants can outlive the run that spawned them.

Not on that list any more: **the env scrub**. It used to match keys exactly,
which on Windows — where environment lookups are case-insensitive — meant a
lowercase `anthropic_api_key` reached the child and billed the run to the
metered API. [The scrub](../README.md#bring-your-own-login) now compares the
whole key without regard to case, on every platform, so the unconditional
sentence in README and SECURITY.md holds here too. It is not a Windows-tagged
code path: this project's CI is Linux, and a guarantee only Windows executes is
a guarantee nothing tests.

The fix ships in **v0.5.3**, so `go install …@latest` carries it. Any earlier
binary does not: v0.5.2 and every tag before it compare keys exactly, so on
native Windows they have the hole this paragraph describes.

On Windows, prefer WSL.

## Known limitations

Honest gaps as of v0.22.0. **This file is where they are tracked** — the issue
numbers below name the *closed* issue each gap was carved out of, which is
provenance, not a tracker: those issues asked for the feature that shipped,
and were closed when it did. What survived the feature is the paragraph, here.

One number is not provenance, and saying so is the point of this paragraph:
**#151 is open**, and it is behind the review-fragment half of *"A PASS row
does not say which outcome passed"* below — the issue says as much itself. It
asked for a gating shape for the review fragments; `backlog-batch`'s lane A
answers it in this release, and `dev-review-pr` and `self-dev` were left
advisory *as a decision*, so a green run of either is still not evidence the
diff was clean. That residual is the part of the gap this release did not
close, and the paragraph below is where it is described. Every other gap here
has no open issue behind it.

- **A `success_check` without `verify` is still self-report.** `success_check.verify`
  closes this for graphs that opt in: the engine runs a command of your choosing
  and judges its exit code and output, independent of anything the node claims.
  But it is opt-in per node — a check that configures only `exit_zero` and
  `result_matches` is exactly as self-reported as it was before, because
  `result_matches` regexes over the node's own claimed result text. Nothing
  forces a node to carry evidence, and for nodes whose work is not externally
  observable (a review, a summary) there is nothing to verify against.
  ([#7](https://github.com/jitokim/oh-my-graph/issues/7))
- **A node's artifact is only its final assistant message.** A node whose
  closing message refers to output it wrote earlier ("the report is above")
  hands its dependents that closing message and loses the rest.
  `success_check.result_min_bytes` can catch a final message that is too
  short, and graph authors should say in the prompt that the final reply
  carries the whole output.
  ([#446](https://github.com/jitokim/oh-my-graph/issues/446))
- **Your `verify` command runs without the provider API keys.** A
  `success_check.verify` command is a child process oh-my-graph spawns, so it
  gets the same environment policy every other child gets: `ANTHROPIC_API_KEY`,
  `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY` and `CODEX_API_KEY` are **deleted**
  before the command runs (`internal/childenv`, and SECURITY.md's
  "Saved-login guarantees" publishes it as a promise). A suite that reads one of
  those names — a test that calls a provider, a plugin that asserts a key is
  set — therefore fails under `verify:` while passing in your own shell, and it
  fails for *that* reason, not because the work the node did broke it. The FAIL
  row says so when it can: when the variable was set in oh-my-graph's own
  environment — so the scrub really took it from the child — **and** the failing
  command's output names it, the ledger detail ends with a sentence naming that
  one variable and pointing back here. Both halves are required, so a suite that
  reads a key without ever printing its name, and a key your command loads from
  a dotenv rather than inheriting, still fail with nothing but an exit code and
  a tail of the command's output.

  The scrub is not relaxed for verification, and that is a decision rather than
  an oversight about whose command it is. A `verify: { command: "claude -p ..."
  }` is legal, a repo's own git hooks may invoke a provider CLI, and telling
  "the user's own test suite" apart from those would mean reading the command
  string and branching on it. The policy is one list with no branch, on purpose,
  so that a provider variable added later cannot go missing from half of it
  (`internal/childenv/childenv.go`).

  What to do instead: the scrub matches the **whole** variable name, so a key
  carried under a different one survives, and the command can map it back inside
  its own shell — `verify: { command: "OPENAI_API_KEY=$TEST_OPENAI_KEY make
  test" }`. Know what that buys before doing it. Any provider CLI that command
  goes on to reach then runs on API-key authentication and is billed to the API,
  which is the thing the scrub exists to prevent. The guarantee is about the
  environment oh-my-graph builds; a key your own command puts back is yours.
- **`--verify-cmd` pins only the script each command executes.** For each
  command of the line (split on `&&`, `||`, `;`, `|`), `auto` pins one file
  (SECURITY.md, "Auto-planned graphs"): the script handed to an interpreter
  (`sh`, `bash`, `zsh`, `dash`, `python`, `python3`, `python3.N`, `node`,
  `ruby`, `perl`), or a command written as a path (`./verify.sh`), past any
  leading `env`, `exec`, `command`, `nice`, `time` and `NAME=value` words.
  Nothing else. Not an inline `sh -c '...'` script, nor any runner or inline
  mode: `python -m ...`, `node --test`, `-e`, `--eval`, `-p` or `--print` (the
  long ones also as `--eval=...`), and an `sh` option cluster holding `c`
  (`-ec`, `-xc`) pin nothing for that command. Each counts only before the
  script (the first word that is a file): after it, as in `node v.js -e x` or
  `sh v.sh -c x`, it is the script's argument and the script is still pinned.
  Not a script fed on stdin (`sh < v.sh`
  pins nothing); not a file the script
  sources, reads or writes (`| tee log.txt`, `--junitxml report.xml`); not the
  `Makefile` behind `make verify` or the test files `go test ./...` runs; not
  what runs behind a wrapper missing from that list, or behind a listed wrapper
  given options (`nice -n 10`, `env -i`, `time -p` end the wrapper skip, so
  that command pins nothing); and not a program found on
  `PATH` — there is no `PATH` lookup, so `make`, `go` and `npm` pin nothing.
  Paths resolve from the launch directory only, and a `cd` inside the command
  is not tracked: `cd sub && sh v.sh` looks for `v.sh` in the launch
  directory, not in `sub`. Give the script by absolute path or from the launch
  directory. The
  launch screen lists every pinned path, and warns `verify-cmd has no pinned
  script` when there is none — a node can then edit what the command executes.
  Keep the logic that decides PASS in a script the line executes.

  The check runs immediately before and immediately after each verification,
  so an edit made and reverted entirely while the command is running is not
  seen. And there is no re-pin: a pinned file you changed on purpose — mid-run,
  or between a run and its `resume`, which checks the recorded pins rather than
  taking new ones — faults every later verification of the run. To accept the
  change, start a new run.
  ([#363](https://github.com/jitokim/oh-my-graph/issues/363))
- **A PASS row does not say *which* outcome passed.** A node whose verdict is a
  two-valued alternation (DESIGN.md, "Verdict patterns") passes on either of
  its legitimate answers, and the ledger has one column for both. `merge-shepherd`
  ships two of them: `merge` answers `MERGED <sha>` or `WITHHELD <reason>` —
  refusing to merge past an unfinished review is the graph working — and
  `recheck` answers `RECHECKED <sha>` or `UNSETTLED <sha>`, which is the
  difference between checks that concluded green and checks that were still
  moving when the wait ran out. (Its third verdict, `LATCHED <sha>`, is not in
  this gap: it fails the node on purpose, so it shows up as a red row that
  names the act on its first line.) Since #334 `merge` narrows its half of the
  gap: it also checks the PR on GitHub against `recheck`'s verdict, so a
  `WITHHELD` passes only after an `UNSETTLED` recheck with the PR still open,
  and after `RECHECKED <sha>` the node passes only if the PR is merged at
  exactly that SHA — a denied or refused merge fails the run. So a green run
  of that graph is **not** by itself evidence that anything landed, or that
  the checks concluded: it means the PR landed at the SHA `recheck` judged,
  or was left open because the checks were still moving. The ledger prints
  `PASS` either way; only the node's artifact (`<run-id>/merge.out`,
  `<run-id>/recheck.out`) says which. Read it, or `git log`. The
  engine has no notion of a "partial" verdict to print instead, and inventing
  one would mean the engine parsing verdict semantics out of a regex it
  deliberately treats as opaque.
  The review fragments are the asymmetric case of the same gap, and worth
  naming separately: `review-style` and `review-security` answer `CLEAN`,
  `MINOR:` or `FINDINGS:` (ADR 0043), all three PASS, and unlike `WITHHELD` —
  where refusing to merge *is* the graph working — a `FINDINGS:` is the one
  signal in a run saying the diff has a defect. `dev-review-pr` is advisory and
  opens a pull request downstream of exactly that, on purpose: the findings are
  interpolated into the PR body, which is where the human deciding the merge
  will read them. So a green run of it is not evidence the diff was clean, and
  its review nodes say so at the node. `self-dev` gates instead (#293): a
  `FINDINGS:` re-runs `dev`, and no PR opens on one. What is *not* a limitation
  is the choice: a graph that wants blocking findings to stop its pipeline
  narrows the review's `success_check` to the gating pattern (`CLEAN` and
  `MINOR:` pass, `FINDINGS:` fails) and declares a `feedback:` arc on the same
  node, so the rejection re-runs the implementation with the findings instead
  of reading as a broken run (`backlog-batch`'s lane A does this; lane B
  advises). The gap reaches gating reviews too: on one, a PASS means `CLEAN`
  **or** `MINOR:`, and only the artifact (and the PR body that quotes it) says
  which — so the minor items a gate let through are in `<run-id>/<node>.out`,
  never in the ledger. That is the half of #288's proposal (b) not delivered.
  The ledger still prints PASS for the advisory case, for the reason above —
  and note that "read the node's artifact" is the advisory remedy only: a
  gating review that found something FAILS, and a failed node writes no
  `<run-id>/<node>.out` at all. Its findings are in `<run-id>/feedback/<node>.out`
  while the loop is running (an engine payload, not a consumer contract), and
  in `<run-id>/failed/<node>.out` once the loop is exhausted — the copy meant
  for a human, whose path the run prints as it saves it
  (`✎ <node>  reply saved: …`).
- **`merge-shepherd`'s approval line is a claim, not a signature.**
  `merge-shepherd` merges only when `recheck` finds a PR comment line that
  starts `Reviewed-by:` and carries a 7-40 character hex prefix of the head SHA
  followed by one space and the word `approved`. It does not check who wrote the comment: every agent posts
  through the same GitHub account, so the author field cannot tell the
  reviewer from the implementer, and nothing in GitHub stops another agent on
  that account from writing the line. A line naming an older SHA does not
  count. One more thing follows from the graph's shape: after the gate,
  `merge` resolves every open review thread whose first comment's author is
  `coderabbitai` before it merges — names each one in its report, and answers
  `WITHHELD` without merging if listing or resolving fails. A thread anyone
  else started it never resolves: `recheck` answers `UNSETTLED` and `merge`
  `WITHHELD` over it. So a `coderabbitai` thread you want answered first is a
  reason to reject at the gate. CodeRabbit is not in any of this: it is
  advisory, and the graph neither waits for it nor lets its
  `CHANGES_REQUESTED` block a merge
  ([#463](https://github.com/jitokim/oh-my-graph/issues/463)).
- **`merge-shepherd`'s `Bash(gh api graphql *)` admits mutations too.**
  `recheck` and `merge` hold it to read review threads, and `merge` to resolve
  `coderabbitai`'s, but the same grant admits any GraphQL mutation — resolving
  a person's thread, editing or closing the PR. The grant pattern matches a
  command prefix and cannot be narrowed to queries, so only `recheck`'s prompt
  tells it not to mutate, and only `merge`'s prompt limits it to resolving
  `coderabbitai`'s threads.
- **`budget_usd` is enforced per node, but not sub-call or across nodes.**
  A positive budget is passed to claude as `--max-budget-usd`, so claude aborts a
  node the moment its own spend crosses the budget (a real mid-run kill), and the
  final cost is re-checked post-hoc as a backstop — a runaway node no longer
  spends unbounded to the wall-clock timeout. Two gaps remain: claude accounts
  *between* API calls, so the one in-flight call past the threshold can still
  overshoot before the abort lands; and each node's cap is independent — there is
  no whole-graph budget. Closing the first needs incremental cost
  (`--output-format stream-json`), a `NodeRunner`-contract change.
- **The session-cost correction is Claude-only.** A `handoff: session` node is
  booked at its own spend, not its resumed session's running total, only under
  the claude runtime; codex reports no USD figure to correct.
  ([#398](https://github.com/jitokim/oh-my-graph/issues/398))
- **Sibling session children are refused at load.** Since #402, a graph in
  which one node has two or more `handoff: session` children is refused at
  load — by run, lint, dry-run, resume and planned (auto) graphs alike — so
  siblings can no longer share one claude session or over-count each other's
  spend. A run started before that change with such siblings cannot be
  resumed; start a new run.
  ([#402](https://github.com/jitokim/oh-my-graph/issues/402))
- **Codex has token accounting, not USD budgeting.** Under `--runtime codex`,
  USD cost is explicitly unknown and token usage is persisted and printed —
  `parseCodexJSONL` starts every outcome at `CostUnknown: true` and never
  writes a dollar figure, so per-node cost, the run total and any budget
  comparison are all absent for the whole run. That is not a gap in one
  reading: it is the trade the runtime makes, and the run says so before it
  starts (`noteCodexRuntimePolicy`).
  `agent:` and `--max-goal-budget-usd` are rejected before execution; a node's
  `budget_usd` is not ([ADR 0026](adr/0026-an-inapplicable-cap-is-not-an-unsafe-one.md)).
  The cap has nothing to bound, so the graph loads and prints one warning per
  budgeted node saying the cap cannot apply and which guard still holds — that
  node's `timeout:`, or the runner's 20m default. The goal ceiling differs
  because it is checked only at a CYCLE BOUNDARY: an unmeasurable one would stop
  at the first boundary having bought a whole cycle to learn what preflight says
  for free, where an inapplicable node cap costs nothing extra. The loop is
  bounded either way — `--max-cycles` bounds iterations, and the ceiling is only
  its spend-shaped bound. Claude Code agent mapping and skill activation do not run
  on Codex. Codex also cannot enforce Claude's granular `allowed_tools`
  patterns; its boundary is the selected filesystem sandbox, with user config,
  project rules/AGENTS files and MCP servers removed from planned invocations.
  Every Codex node also runs with `approval_policy="never"`: a non-interactive
  scheduler cannot answer a prompt, so nothing is escalated for approval.
  ([#8](https://github.com/jitokim/oh-my-graph/issues/8))
- **A Codex node has no network — and a graph halts at the FIRST node that
  needs it, which is not always the last one.**
  The Codex sandbox is a network boundary as well as a filesystem one. Measured
  2026-08-14 under `workspace-write`: `gh api rate_limit` → "error connecting
  to api.github.com" (the same call on the host returns 5000), `git ls-remote`
  → "Could not resolve host". Where the network node SITS is what decides the
  cost of the failure, and the shipped graphs cover all three positions:
  - **Last node** — `graphs/fragments/pr-publish.yaml` (used by `self-dev`,
    `dev-review-pr` and twice by `backlog-batch`) and `adr-driven-dev`'s
    `finalize`, which pushes the branch and opens the PR through its own
    `Bash(gh *)` grant. These are the runs that do all the work and then fail
    on the last node.
  - **First node** — `apply-flags`, whose `dev` node must have every flag
    "applied, committed and pushed BEFORE you reply" and whose verdict payload
    is the pushed SHA. Its LAST node, `verify`, is `permission_mode: plan` with
    `git diff`/`log`/`show` and needs no network at all. So a graph can publish
    without finishing on a network node.
  - **Several** — `merge-shepherd`, which runs `gh` in all four of its model
    nodes. Its FIRST node, `verify`, runs `gh pr view`, `gh pr diff` and
    `git fetch origin pull/<n>/head`, so a Codex run of it fails at node 1
    having done nothing. That is cheaper than a late failure, not worse — but
    it is not what "does all the work and then fails" describes, which is why
    this entry names positions instead.

  Three remedies, in order of bluntness. Use `--runtime claude` (the default)
  for a graph that publishes; or end the Codex graph before its network node
  and publish separately; or open the network for that ONE node, which the tool
  already ships two ways of doing:
  - `permission_mode: bypassPermissions` on that node maps to Codex's
    `danger-full-access`, which is **not a sandbox** — that node keeps both the
    network and the keyring. It is opt-in per node and prints a loud warning at
    load time, which is exactly the trade being made here.
  - Codex's `sandbox_workspace_write.network_access=true` lifts the network
    block. That IS the remedy for `git push` and `git ls-remote` — which is what
    `pr-publish` and `adr-driven-dev`'s `finalize` need — and it is **not** a
    remedy for `gh` on a machine with an OS keyring: `gh` stores its token there
    when one is available, the sandbox denies it, and `gh` fails with "no oauth
    token found for github.com" (measured 2026-08-14, macOS, `workspace-write`).
    On a machine with no keyring — a headless Linux box is the plausible one for
    an unattended graph — `gh` falls back to `~/.config/gh/hosts.yml`, a plain
    file the sandbox can READ (it restricts writes and network, not reads), so
    `network_access=true` probably does fix `gh` there. That case is
    **unmeasured**; the macOS result above is the only one this repo has run.
- **A Codex `workspace-write` node cannot commit. It can run Go builds and
  tests, because the engine puts GOCACHE and GOTMPDIR inside the workspace.**
  Measured 2026-11-23 with codex-cli 0.171.0: Codex mounts the workspace's
  `.git` read-only, so `git add` and `git commit` fail on `.git/index.lock`
  ("fatal: Unable to create '.git/index.lock': Read-only file system"); the
  `git add` control was a plain clone, not a linked worktree. One
  run uses one runtime (ADR 0025), so no later Claude node can commit for it.
  Under Codex the planner is told not to plan a commit or tell any node to
  commit, stage or amend; the work stays in the working tree and the end-of-run
  `working tree:` line reports it. Making `.git` writable or having the
  engine commit is an open design question in
  [#457](https://github.com/jitokim/oh-my-graph/issues/457); this limitation is
  unchanged.
  The same measurement found the default Go cache (`~/.cache/go-build` on
  Linux) read-only to the node, so `go build` and `go test` failed. The engine
  now fixes that: before it spawns a `workspace-write` Codex node it creates
  `.oh-my-graph-go/cache` and `.oh-my-graph-go/tmp` in the node's working
  directory, points GOCACHE and GOTMPDIR at them (over any value of your own),
  and writes `.oh-my-graph-go/.gitignore` holding `*`, so git ignores the
  directory and it does not show on the `working tree:` line. The cache
  starts empty in each worktree or working directory, so the first build there
  is a cold one and slower. `read-only` and `danger-full-access` Codex nodes,
  and every Claude node, are left as they were. If any of these paths is a
  symlink, the engine refuses it and fails the node, so a node cannot redirect
  the engine's writes outside the workspace.
- **A Codex node cannot listen on a port, loopback included, so a test that
  starts a local server fails inside it.**
  Measured 2026-12-28 on main `102fb80` with codex-cli 0.171.0: the
  `workspace-write` sandbox denies every socket, binds on 127.0.0.1 included.
  Python's `socket()` raised "PermissionError: [Errno 1] Operation not
  permitted", and `go test ./internal/serve` failed in `httptest.NewServer`.
  In run `20261228-000714.768321859-1` the planner gave a Codex check node
  `go test -count=1 ./internal/serve`, and that node replied FAIL because it
  could not listen on a local TCP port. The run's `--verify-cmd 'make local'`
  runs on the host, outside the sandbox, and passed. Under Codex with a
  `--verify-cmd`, the planner is now told that server tests go to it: no node
  runs them, or a whole suite that contains them, and no node runs a
  done-list command that runs them, the final check node included. That is
  the one exception to the done-list rule: such a command is left to the
  verify command, the final check does not FAIL for it and its reply names it
  as left to the verify command, and the engine's `--verify-cmd` run at the
  sinks is the build evidence, a failure there failing the node. Without a
  `--verify-cmd`, such a done-list command cannot pass in the sandbox, so the
  final check node is told not to run it and to reply FAIL with the
  `UNRUNNABLE: <command>` line, which stops the goal loop, and to tell you to
  re-run with `--verify-cmd`. Nothing validates this. Lifting the limit (`sandbox_workspace_write.network_access`)
  is an open security design question in
  [#316](https://github.com/jitokim/oh-my-graph/issues/316); this limitation
  is unchanged.
- **Model inheritance is Claude-only.** Under `--runtime codex`, a planned node
  runs the model `codex` itself defaults to; `--ignore-user-config` withholds
  `~/.codex/config.toml`'s `model` key, and oh-my-graph does not read it. A
  Claude planned node does inherit the operator's choice — one key of
  `~/.claude/settings.json`, passed as `--model`
  ([ADR 0037](adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md)).
  The Codex mechanism exists (`codex exec` takes a model flag, and
  `-c model="..."` overrides the same key) and is not used yet for one reason:
  **measured, no codex node's model is observable in this repository's corpus**
  — a codex thread writes no `~/.claude/projects` transcript — so it would be a
  fix for a population nobody has measured
  ([docs/measurements/0034-planned-node-model.md](measurements/0034-planned-node-model.md)).
  The mechanism is written down in
  [ADR 0037 §2.6](adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md)
  so the next person does not re-derive it; the follow-up itself is carried in
  the operator's private backlog (oh-my-graph-hq `notes/open.md`), not in the
  public tracker.
- **ADR 0009's session-limit pause now covers Codex too, in v0.14.0 and later
  (merged in [#261](https://github.com/jitokim/oh-my-graph/pull/261), commit
  55b3319).** Before v0.14.0 (in v0.13.0 and earlier), a limit under
  `--runtime codex` was an ordinary node failure: the matcher was Claude's own
  prose and `SessionLimited` was set only for the Claude runtime, so the run
  halted at exit 1 with a FAIL on a node whose prompt never ran — recoverable
  with `resume --retry-failed`, but not the pause the ADR promises. Since
  v0.14.0 the runtime gate is gone and Codex's own wording is matched beside
  Claude's, so the same situation pauses: the limited node is recorded
  nowhere, in-flight siblings drain instead of being cancelled, and the run
  exits 2 with a `resume --retry-failed` hint. **The 2026-08-15 settlement still stands** — the
  pause is a promise of a runtime, not of the engine, so no runtime *owes* a
  session-limit signal; Codex volunteers what it does not owe
  ([ADR 0009 "Scope"](adr/0009-a-session-limit-is-a-pause-not-a-failure.md) and
  its 2026-09-02 amendment, closing
  [#171](https://github.com/jitokim/oh-my-graph/issues/171) and answering
  [#222](https://github.com/jitokim/oh-my-graph/issues/222)). Detection is prose
  on both runtimes, so a reworded message on either degrades to exactly the
  v0.13.0 behaviour described above. The reset time a CLI prints, when it
  prints one, is carried into the hint as that CLI's own prose and never as a
  parsed clock — neither `resets 5:20pm` nor `try again at Sep 13th, 2026
  10:04 PM` names a timezone. Claude's per-model limit (`You've reached your
  Fable limit. Switch to another model, …`, the second Claude sentence matched
  since [#283](https://github.com/jitokim/oh-my-graph/issues/283)) names no
  time at all, so that hint carries the CLI's sentence instead of a reset time.
- **A fresh run pauses at every `gate` it was not told about.** Gate nodes are
  implemented (pause / approve / reject, continued by `oh-my-graph resume`),
  and `run --auto-approve <gate-id>` pre-registers approval for the named gates
  on `run` only: repeatable, one exact gate node id per use, validated against
  the loaded graph before the run directory exists or any node runs, so a
  misspelt id fails the load with exit 1 and the graph's real gate ids in the
  message. Every gate not named still stops the run with a resumable snapshot
  and exit code 2, to be decided by `resume --approve` one gate per leg. `auto`
  cannot carry a gate at all, named or not: `validatePlannedNodes` in
  `internal/coordinator/coordinator.go` refuses any planned `type: gate` node
  ("planned node %q is a gate node, which auto mode cannot run"), so a planned
  graph never reaches a gate for a flag to answer and `auto` has no
  `--auto-approve`. The path to a gated plan is `auto --plan-only`, which also
  saves the plan as `graph.yaml`: add the `type: gate` node there and `run`
  that file ([ADR 0039](adr/0039-a-gate-is-authored-not-attached.md), #342).
  ([#285](https://github.com/jitokim/oh-my-graph/issues/285))
- **Auto mode's tool ceiling is a reduction, not a sandbox — and parts of it are
  unverified.** The isolation and scoped-Bash layers were measured against a
  real `claude` 2.1.220 and hold (see [SECURITY.md](../SECURITY.md)). MCP closure
  was **not** measured: `--strict-mcp-config` is passed because it costs
  nothing, not because it was observed to work. Slash-command surface is not
  enumerable by any of these mechanisms, and neither is skill surface *by these
  flags* — but since v0.5.2 it is bounded by a different one: an
  activation-eligible node reaches only the corpus `auto` stages for it, printed
  with each skill's size and SHA-256 before the run, and an agent-mapped node
  reaches no skill at all
  ([ADR 0017](adr/0017-planned-nodes-get-skill-activation-not-inlined-skill-text.md)).
  The whole
  ceiling is coupled to one CLI version's behaviour.
  ([#11](https://github.com/jitokim/oh-my-graph/issues/11))
- **`--accept-loaded-user-config` narrows that ceiling for one run — it does
  not remove it, and the part that survives is the part nobody has measured.**
  Since ADR 0032 a planned node may carry the operator's configuration if the
  operator says so at launch. The flag is runtime-neutral, off by default and
  `auto`'s alone; it drops layer 1 (`--setting-sources ""`) and layer 4
  (`--strict-mcp-config`) together, so your user/project/local settings on
  Claude and your `~/.codex/config.toml`, repository rules and `AGENTS.md`
  files on Codex load into every planned node, and with them your `CLAUDE.md`,
  your hooks and your MCP servers. Layer 4 moves with layer 1 deliberately:
  MCP closure is unmeasured (above), so leaving `--strict-mcp-config` on would
  have made *"your MCP servers load"* a sentence nobody had checked. What an
  opted-in planned node still cannot have:
  <br>**Its own opinion about any of this.** The unit is the whole run, typed
  on `auto`. A node cannot ask for it — the graph is the planner's untrusted
  output, and a planner that could request your settings is a sharper form of
  the hole `validatePlannedNodeAgent` exists to close. `chat` parses no such
  flag, and `resume` registers none: a resumed leg inherits the first leg's
  choice from the snapshot's policy map and reprints the same disclosure,
  because a resumed leg's own flags may only de-escalate.
  <br>**A staged agent, or the staged skill corpus.** Both rest on layer 1
  being `""`, so the flag turns agent mapping and skill activation off for the
  run instead of letting ADR 0017's and ADR 0022's guarantees go quietly
  false. Measurement (j) is why: with `SettingSources = nil`, arm `X` resolved
  a three-way name collision to **the repository's own copy, 3 of 3**
  ([the record](measurements/0017-lifting-the-agent-mapped-exclusion.md)). The
  selected CLI discovers your agents and skills natively instead, which is
  what a hand-written `run` node has always done; what is given up is the
  staged copy's attributable name and its shadow-proofness.
  <br>**Its declared scope, enforced.** This is the bill, and it is stated on
  the plan screen rather than left to be discovered: on Claude your standing
  permission grants load with your settings, so a node's `allowed_tools` scope
  like `Bash(git *)` is a declaration again and not a limit. Each node's
  `--tools` set and its deny list are claimed to bind regardless — and **that
  claim is a projection, not a measurement.** ADR 0032 §8 names the single arm
  that would settle it, the arm does not exist, and the ADR stays **Proposed**
  until it does. Two things are outside the trade in both directions:
  enterprise and managed settings are unioned on top of the source list and
  were never subtractable by the flag this one omits, and on Codex `--sandbox`
  and `approval_policy="never"` are argv on every node, outside the branch the
  flag switches, so the sandbox floor and the no-network limit above are
  unchanged.
  <br>A run that types nothing is byte-for-byte the run that shipped in
  v0.10.0 — same argv, same screens, same `state.json`.
  ([ADR 0032](adr/0032-a-planned-node-may-carry-the-operators-configuration.md))
- **`--conventions` delivers your conventions as prompt text — only the text,
  only what you name, and only under `auto`.** Since ADR 0041 `auto
  --conventions <path>` (repeatable) prefixes the named files to every planned
  node's prompt that does not resume a session, agent-mapped nodes included,
  on either runtime. What it does not do:
  <br>**Make your `CLAUDE.md` work.** Your hooks, MCP servers and standing
  grants still do not arrive, and neither does anything the file `@`-imports:
  imports are **not followed**. A file that is nothing but import lines is
  refused with the list of targets to pass instead; a file that *mixes* text
  with imports is accepted, the node sees the import lines literally, and the
  only signal is the plan screen's `(N @-import lines not followed)` suffix on
  that file's line. Name the imported files directly. The import check is a
  heuristic: a lone `@` token counts only outside a fenced code block and only
  if it looks like a path (contains `/` or `.`), so `@Override` is text.
  <br>**Carry more than 96 KiB.** The cap is on the rendered prefix — the
  files plus the header, a heading per file and the separator (#282's
  five-doc corpus is about 68 KiB) — and an oversize set is refused whole,
  never truncated: dropping the middle of a style guide would change what you
  told the node. Up to about 24k tokens is paid on every fresh spawn, retries
  included.
  <br>**Lift the argv limit.** A node's whole prompt, prefix included, is one
  argv string, and Linux refuses any single argv string over 131072 bytes
  (`MAX_ARG_STRLEN`) with `E2BIG`; macOS does not, so a Mac will not show it.
  The 96 KiB cap leaves a node's own prompt 32 KiB of that string. A node
  whose prompt is larger — typically `| inline` of big upstream artifacts —
  fails to spawn on Linux partway through the run. Without the flag the same
  happens at 128 KiB; the flag only narrows the headroom.
  <br>**Keep the text private while a node runs.** `conventions.md` is staged
  owner-only, but the same bytes are in every fresh node's argv, readable from
  the process table for that node's lifetime (see SECURITY.md, *What is
  exposed while a node runs*). Do not name a file you would not put in a
  prompt on a shared machine.
  <br>**Keep your file names private.** The node's prompt carries each file's
  ordinal and **basename** (never the path or a hash), so a basename reaches
  every session transcript under `~/.claude/projects` (or Codex's session
  store). Absolute paths and hashes appear only on your own terminal and in
  `state.json`.
  <br>**Vet what you name.** Naming a repository's own `./CLAUDE.md` lets that
  repository's author write into every node's prompt. It is not refused — a
  project's checked-in style guide is a legitimate target — but the path and
  hash are printed before any node spends.
  <br>**Reach `run`, `chat`, or a `--plan-only` graph.** Only `auto` registers
  the flag. The graph `--plan-only` saves does not hold the conventions, the
  preview says so, and `run <graph.yaml>` does not prefix them (a hand-written
  `run` node loads your CLI configuration natively anyway). A resumed leg reuses the
  staged copy and refuses to continue if it is missing or altered; `resume`
  registers no `--conventions` to change them. An older binary refuses such a
  run's `state.json` (schema 4) rather than resuming it without them.
  <br>**Weigh like a system prompt.** The text sits at the head of the prompt,
  not in `--append-system-prompt`; whether that is followed as reliably as a
  natively loaded `CLAUDE.md` is unmeasured (ADR 0041 §7(1)).
  ([ADR 0041](adr/0041-an-operators-conventions-reach-a-planned-node-as-text-not-as-settings.md))
- **`agent:` tool reconciliation is undefined and unmeasured for hand-written
  graphs.** When a hand-written node names a subagent, oh-my-graph does not
  reconcile that subagent's own `tools:` with the node's `allowed_tools` — the
  CLI decides, and this project makes no claim about how. If the subagent
  grants tools the node did not, assume it gets them. (An auto-MAPPED node is
  the exception: the coordinator refuses to map an agent whose frontmatter
  declares a tool outside the node's planned `allowed_tools`, and the node's
  `--tools` ceiling still binds — DESIGN.md, E6.)
- **An agent-mapped node loses your environment, and that is the change of
  2026-08-12.** Until then a mapped node dropped Layer 1 — `--agent` could not
  resolve without the user's settings loaded — and it was the one planned node
  that saw your standing permission grants, and with them your `CLAUDE.md` and
  your hooks (that second half arriving by the same source list, and **implied,
  not measured**, in both directions — as below).
  It no longer does: the matched agent definition is copied into the run's own
  directory and supplied with `--plugin-dir`, so Layer 1 stays `""` and a
  mapped node is as isolated, and as limited, as every other planned node
  ([ADR 0022](adr/0022-a-mapped-node-gets-its-agent-staged-not-its-settings-back.md)).
  If your agents lean on your environment, **no flag gives a MAPPED node that
  back**: `--accept-loaded-user-config` (above) loads your environment and
  turns agent mapping off with it, so the two never combine.
  `--no-agent-mapping` (or `--no-agent <name>`) trades agent mapping for
  ordinary planned-node isolation: the node stops running under your agent's
  system prompt and gets its `Skill` tool back, and that is all it gets — an
  unmapped planned node has no more access to your settings, `CLAUDE.md`, hooks
  or grants than a mapped one does, unless that run typed the opt-in above — on
  the same evidence scope: measured for settings, implied for `CLAUDE.md` and
  hooks.
  <br>What that fixes, measured on the same machine and CLI build minutes
  apart: the **shipped** mapped argv ran an out-of-scope `touch` with
  `permission_denials: []` **2 of 2**, the new one was **denied 3 of 3** with
  the refusal recorded, and an in-scope `git init` control still ran
  ([the record](measurements/0017-staged-agent-restores-layer-1.md)). It also
  shuts the wider half: a `SKILL.md` **committed to the repository under work**
  used to be invoked **3 of 3** by a mapped node whose prompt never mentioned
  skills, and a plugin enabled by that repository's own `.claude/settings.json`
  loaded into it; under the new argv the repository's copy fired **0 of 3**, and
  where the model did call `Skill` the CLI answered `Unknown skill: …` with
  `is_error: true`. The repository's project `CLAUDE.md` and its **hooks**
  arrive by the same default source list and are **implied, not measured**, in
  both directions.
  <br>**Only your own `~/.claude/agents` is scanned**, and the repository's
  `./.claude/agents` is not — since 2026-08-12, and this is the sharp edge of
  the change above. Because the matched definition is *copied* into the node,
  scanning the repository under work meant a file arriving with a `git clone`
  could write an unattended node's system prompt: measured, it did, **2 of 2**
  ([the record](measurements/0022-repo-planted-agent-and-the-agents-only-dir.md)).
  It never breached the tool ceiling — the class is injection, not escalation —
  but an agent you keep in a project checkout no longer maps. Move it to
  `~/.claude/agents`; the plan printout names the source file, size and hash of
  every definition it stages.
  <br>**What is not measured**: how many people keep agents in a project
  directory, so that cut was taken on the surface rather than on a number.
  ADR 0022 §7's directory-shape acceptance is no longer outstanding — this
  build's own argv resolved its agent from an `agents/`-only staged directory
  **3 of 3**, with the directory emptied as the control (exit 1,
  `--agent 'x' not found`), the out-of-scope command denied **0 of 3** and the
  in-scope control run **2 of 2**.
- **Isolation stops at the invocation repository.** `auto` provisions no
  managed worktree anywhere (`cwd:` and `worktree:` are both rejected at plan
  time), and a managed worktree — a hand-written-graph feature,
  [ADR 0005](adr/0005-worktree-provisioning-is-a-third-exec-seam.md) — always
  branches from the repository oh-my-graph was invoked from. A goal that names
  a *second* local repository gets no isolation there at all, so a node
  switching HEAD in a checkout some other process is standing in will collide
  with it. `auto` warns at plan time for the paths it can read
  ([SECURITY.md](../SECURITY.md)); that warning plus the node's own compliance
  is the whole protection.
  [ADR 0018](adr/0018-isolation-stays-scoped-to-the-invocation-repository.md)
  records why managed multi-repository worktrees are deferred, and the
  measurement that would convert that into a build. That measurement's
  **baseline** has since been taken (2026-08-09, 6 real `auto` runs, 18
  qualifying nodes): **0 of 6** nodes that moved a foreign checkout's HEAD
  isolated themselves first — #103's collision shape, six times out of six.
  The number is the status quo, not a verdict on the fix: it was taken before
  the §6 advisory clause the ADR proposes exists, which is what it is a
  baseline *for*
  ([the record](measurements/0018-unisolated-compliance-baseline.md)).
  ([#103](https://github.com/jitokim/oh-my-graph/issues/103))
- **The retry for a CLI caught mid auto-update is short, and covers one
  failure only.** When `claude` or `codex` does not resolve on PATH
  (`exec.ErrNotFound`), a node spawn and the preflight "command exists" check
  each try 5 times, 1 second apart, before they fail as they did before. What
  that does not cover:
  <br>**An update that takes longer than about 4 seconds.** The node then fails
  to spawn and the run halts, exactly as before the retry existed.
  <br>**A binary that resolves and then breaks before it starts.** If the
  lookup finds the file and it is removed, or still half-written, by the time
  the process starts, the failure is "no such file", "exec format error" or
  "text file busy" from the start itself, not `exec.ErrNotFound`. Those are not
  retried, because at that point they look the same as a CLI that really is
  broken.
  <br>**A CLI that is really not installed** now takes about 4 seconds to be
  refused at preflight instead of failing at once. The refusal itself is
  unchanged.
  ([#298](https://github.com/jitokim/oh-my-graph/issues/298))
- **The working tree line sees the invocation repository only.** The
  `working tree: N files changed, uncommitted (…)` line after the ledger (and
  `working_tree` in `state.json`) is `git status --porcelain` in the directory
  the run was launched from, read once as each leg ends. A node's engine
  worktree (`worktree:`) is a checkout of its own and is not listed, and
  neither is an ignored file or a change in another repository. It shows the
  working tree's state as the leg ends, not only what this run changed: a
  change that was already uncommitted before the run started is listed too.
  It is visibility only: a run whose work is left uncommitted still exits 0
  when its nodes pass.
  ([#455](https://github.com/jitokim/oh-my-graph/issues/455))
- **The remote change record sees two snapshots of one repository, and
  only reports unless you pass `--forbid-remote-changes`.** `run`, `auto` and
  `resume` record what changed on the
  invocation repository's remotes and open pull requests between a snapshot
  before each leg's first
  node and one after its last (`remote_changes` in `state.json`, printed after
  the ledger table). Without the flag it changes no verdict and no exit code:
  a push the goal forbade still exits 0. With it (`run` or `auto`, carried by
  `resume`), a new branch or pull request at a commit this run made, or a new
  remote, fails the run with exit 6 — and no other kind of change does:
  <br>**A push onto an existing branch never fails the run.** Pushing the
  run's own commits onto a branch that already existed at the leg's start,
  `main` included, is `branch_moved`; updating an open PR is `pr_updated`.
  Both are recorded and printed, labelled `run_commit` when the sha is the
  run's, and never fail, with or without the flag. This is #410's own case,
  left open on purpose (ADR 0046 §2.4, §9 item 3). `remote_removed`,
  `remote_url_changed`, `branch_deleted`, `pr_no_longer_open` and every change
  made between legs (while a run sat paused) are reported only too.
  <br>**An unavailable part is not guarded.** The guarded run still starts;
  it prints which parts it could not read and judges only the parts it
  compared, so a PR opened behind an unusable `gh` does not fail it (`PR part
  not guarded: <reason>`, at launch and in the summary).
  <br>**A human's change can fail a guarded run.** A human who pushes a
  commit this run made to a new branch, creates a branch or opens a PR at a
  commit a node fetched and merged, or adds a remote to the checkout during
  the leg, fails the run as a node doing it would. The record names the sha
  or remote; the cost is a re-run.
  <br>The flag sees only what the record sees. What the record does not see:
  <br>**Other repositories.** A node that pushes from a clone under `/tmp`,
  or runs `gh pr create --repo other/repo`, changes nothing the snapshot
  reads.
  <br>**A change reverted before the leg ends.** A branch pushed and deleted,
  or a PR opened and closed, within one leg leaves the two snapshots equal.
  <br>**Who made a change.** A human who pushes or adds a remote while the run
  runs looks the same as a node doing it. The `run_commit` label says only
  that the new sha is reachable from one of the run's own `omg/<run-id>/`
  branches and not from `run_base_sha`. A node that fetches and merges
  `origin/main` makes a maintainer's commit pass that check, so `main` moving
  to it reads "points at a commit this run made".
  <br>**A run commit reachable only from another branch.** A commit a node made
  on a branch it renamed, or with no `worktree:` on the invocation
  repository's own branch, is labelled `not_attributable`, so its new branch
  or PR does not fail a guarded run.
  <br>**In `auto`, only a new remote can fail a guarded run.** A planned node
  runs without an engine worktree, so a commit it makes is on no
  `omg/<run-id>/` branch and its own push is never attributable: a branch or
  PR it creates is `not_attributable`, and only `remote_added` can fail a
  guarded `auto` run. Its guard lines name both parts not guarded, with the
  reason `auto: no run branches`. This holds until a follow-up decision.
  <br>**Anything outside configured remotes, remote branch heads and open
  pull requests' head shas:** tags, releases, PR and issue comments, labels,
  reviews and CI state. A PR is `pr_updated` only when its head sha moves.
  <br>**Pull requests need `gh`, installed and authenticated.** The PR part
  runs `gh pr list` in the invocation repository. With no `gh` on `PATH`, no
  login for the host, a repository gh cannot map to GitHub, or output it
  cannot parse, the part is recorded `unavailable` (`gh not found`, `not
  authenticated`, `non-zero exit`, `unparsable output`), never as an empty
  list, and prints `not compared: pull_requests: …`; a PR opened behind it
  goes unseen. gh never prompts (`GH_PROMPT_DISABLED=1`).
  <br>**Several GitHub remotes need a gh default.** With more than one GitHub
  remote, the PR part is recorded only after `gh repo set-default` (or with
  `GH_REPO`); otherwise it is `unavailable` (`ambiguous gh repo: …`). A
  default naming a repo that is no remote (`gh-resolved` = `OWNER/REPO`, such
  as a fork's parent) is honoured.
  <br>**The repo gh read is checked only when a PR is open.** The PR part
  checks the repo against the PR URLs only when at least one PR is open; an
  empty list is not checked.
  <br>**At most 1000 open pull requests.** The list is read with `--limit
  1000`; a list holding exactly 1000 may be cut short, so it is recorded
  `unavailable` with reason `truncated` and not compared. A repository with
  that many open PRs gets no PR record.
  <br>**A remote that cannot be read.** One failed `ls-remote` makes the whole
  branches part `unavailable` for that snapshot, every remote's refs
  included, and a failed `git remote -v` makes both git parts so. An unavailable
  part is never compared, so a change behind it goes unseen; the record
  prints a `not compared:` line naming it rather than "none observed".
  <br>**Pushes the guard never reads.** A guarded leg reads its end snapshot
  through the fetch URL each remote had at the leg's start, so removing or
  re-pointing a remote does not hide a push to it. It still cannot see a push
  behind a start URL that cannot be read at the end (the branches part is not
  compared, and the end line says so), a push that names a URL directly with
  no remote (`git push https://other/x.git …`), or a push made after changing
  a remote's `pushurl` to another server: the guard never reads those servers.
  <br>**A remote added and pushed to before `.git/config` breaks.** When the
  repository's config changed or cannot be read at the end, a guarded leg
  reads each start fetch URL from an empty directory outside the repository,
  so breaking `.git/config` or adding an `insteadOf` there does not hide or
  redirect a push to a remote the leg started with. Only a remote a node
  added during the leg has no start fetch URL: once `git remote -v` fails at
  the end, its branches are not read, and the remotes part, where it would
  have shown, is reported "not guarded".
  <br>**A broken config leaves a guarded `run` leg's branches and pull
  requests not guarded.** The check behind `run_commit` reads the
  repository's config too, so a node that makes it unreadable (a garbage
  line, no read permission) can make the check fail on its own commit. When
  the end snapshot could not read the config, or a check's git read failed,
  that leg's push is recorded `not_attributable` and does not fail the run:
  a broken config alone exits 0 when every node passed. The end line names
  the branches and pull requests not guarded, `branches (attribution
  unavailable: repository config unreadable); pull_requests (…)` when the
  config could not be read, or `attribution unavailable: attribution check
  read failed` when the config still reads but the check's own git read
  failed (a timeout, say), never as guarded, and the record keeps the reason
  as a `not compared` item. A
  config that changed but can still be read, such as an `insteadOf`, does
  not do this: the check reads it, and a node's own push behind it still
  fails the guarded run with exit 6.
  <br>**A shallow boundary written during the leg does the same.** A node
  that writes `.git/shallow` can hide its commit's parents from the check,
  and no git setting turns that file off. A guarded `run` leg compares the
  file in the common git dir with what its start saw; when it changed, the
  end line names the branches and pull requests not guarded with
  `attribution unavailable: shallow boundary changed`, and the run is not
  failed for it. A repository already shallow at the start, and unchanged,
  is checked as any other.
  <br>**Replace refs and grafts are ignored by the check.** The check runs
  git with `GIT_NO_REPLACE_OBJECTS=1` and `GIT_GRAFT_FILE=/dev/null`, so a
  node cannot use `git replace` or `.git/info/grafts` to make its own commit
  read as already in the base's history.
  <br>**A changed repository config leaves only the global config.** That
  outside read uses no repository config, so a credential helper set
  only in the repository is not used there: a remote that needs it fails to
  authenticate, and its branches show as not guarded. A node that changes
  the global config (`~/.gitconfig`) is outside this guard: the change is not
  detected, and every read applies it.
  <br>**Git older than 2.31 leaves the branches unguarded.** The guarded end
  read passes the start URL through `GIT_CONFIG_*` env, which git reads only
  from 2.31; with an older git, every remote's branches read as not guarded in
  a guarded run.
  <br>**A credential in a remote URL can still show on git's own helper's
  argv.** The engine keeps the URL off the argv of the git process it starts,
  but git itself starts its http(s) helper (`git-remote-https`) with the URL
  on that helper's argv, where other users on the same machine can read it.
  That is git's behaviour and happens without the guard too; use a credential
  helper or SSH instead of a credential in the URL.
  <br>**The network, on every run.** The snapshot runs `ls-remote` per
  remote at the start and at the end of each leg, each bounded by the git
  timeout (30 s), so an unreachable remote can add up to 30 s per remote at
  each of those points, and `gh pr list` has its own 30 s timeout (recorded
  `unavailable`, `timeout`), so an unreachable GitHub adds up to 30 s more at
  each. Ctrl-C during either snapshot, start or end, ends
  the leg as interrupted (exit 1); during the start snapshot it ends the leg
  before any node starts, a resumed run keeping its `state.json` for the
  same `resume` (its failed records and costs intact after
  `--retry-failed`), and a resumed run still paused at its gate ends as that
  pause instead (exit 2, `still paused at gate`), and an interrupted leg records
  its end snapshot as `unavailable` ("interrupted") instead of waiting for
  it. During the end snapshot a pause the nodes reached is withdrawn, so
  the leg resumes with `--retry-failed` and its gate pauses again. A leg
  whose every node had already passed reads `FAIL` in `runs`, `show` and the
  dashboard, matching the invocation's exit 1, guarded or not, as a guarded
  run failed with exit 6 with every node `PASS` does. On an unguarded run
  `resume --retry-failed` then runs a leg that launches no node, and the run
  reads `PASS`. A guarded run (`--forbid-remote-changes`) that reads `FAIL`
  this way is not turned into `PASS`: `resume --retry-failed` prints
  `has no failed nodes to retry` and exits 0, since its failed close may be a
  forbidden remote change (exit 6). ssh
  remotes run in BatchMode unless you chose an ssh command
  (`GIT_SSH_COMMAND`, `GIT_SSH` or `core.sshCommand`): an unknown host key or
  an encrypted key without an agent makes that part `unavailable` instead of
  prompting.

See [Deferred](#deferred-not-implemented) below for the full out-of-scope list.

## Deferred (not implemented)

Called out honestly — these are **not** implemented as of v0.22.0:

- parallel-group sugar / any DSL beyond `depends_on`. (Retry is *not* on this
  list any more: a node's `retry` carries `max` **and** `on`, a per-cause
  filter over the closed cause set `nonzero_exit` / `run_error` / `timeout` /
  `output_error` / `budget_exceeded` / `verify_failed` / `result_mismatch`.)
- a terminal TUI — a redrawing screen. The shipped views are the `serve` web
  ones (the live view of one run, and the multi-run dashboard `serve` renders
  with no run id) and the plain-text `runs list` / `show` / `watch`. "No TUI"
  does not mean "no progress signal": the plain-text `run` / `watch` path
  prints a periodic `… <node-id>  still running (<elapsed>)` line for every
  in-flight node, every 60 seconds, append-only with no redraw (#284). What
  stays deferred is the screen that redraws, not the sign of life.
- **sub-call / cross-node budget accounting.** Per-node budget is now enforced
  live (`--max-budget-usd` aborts a node mid-run) *and* post-hoc, so a runaway
  node no longer spends unbounded to the wall-clock timeout. Still deferred:
  catching the single in-flight call that overshoots before the abort lands
  (needs streaming cost via `--output-format stream-json`, a `NodeRunner`
  contract change) and any whole-graph budget across nodes. A wall-clock timeout
  derived from `budget_usd` was deliberately rejected — the $/minute rate would
  be invented, so it would look like a cap without being one.
