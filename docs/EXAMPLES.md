# Examples

The [README's Quickstart](../README.md#quickstart) walks through the first run
— the cheapest real smoke test. This file is the rest of the manual: the
command surface, how to read a ledger, the remaining walkthroughs, then
per-feature recipes for the graph model's optional fields.

Reference:

- [The command surface](#the-command-surface) — every subcommand and the
  flags `run`/`auto` share.
- [What `--runtime codex` changes](#what---runtime-codex-changes) — the one
  place this file is not about the default runtime.
- [Reading the ledger](#reading-the-ledger--what-a-pass-says) — what a `PASS`
  actually says it did.

Walkthroughs, in order:

1. [Zero-config: auto mode](#zero-config-auto-mode-the-headline) — the
   headline feature, and [`auto` in depth](#auto-in-depth--goal-cycles-agents-skills).
2. [Dogfooding](#dogfooding-developing-oh-my-graph-with-oh-my-graph) — using
   oh-my-graph to develop oh-my-graph.
3. [Watch a run](#watch-a-run) — the live view, the dashboard, the text tail,
   and the ledger after the fact.
4. [Ambient chat](#ambient-chat-prototype) — talk; each turn routes to a
   reply or a graph (prototype).

## The command surface

```text
oh-my-graph [--runtime claude|codex] <init|run|auto|design|lint|chat|resume|runs|show|watch|serve|version> ...
```

`--runtime` is a global, run-wide selector and must appear before the
subcommand — `oh-my-graph run g.yaml --runtime codex` is a hard error (`flag
provided but not defined: -runtime`), not a second spelling. It defaults to
`claude`. It applies to `run`, `auto`, `lint`, `design`,
`chat`, `resume`, and `serve`; read-only history commands need no selector.
Every fresh run persists the choice. `resume` and a live view's gate buttons
read that persisted runtime; passing a different explicit value is an error.

| subcommand | purpose |
|---|---|
| `init [dir]` | Write the example graphs embedded in the binary to `<dir>/graphs/` (`dir` defaults to `.`), including the `fragments/` subdirectory the templates cite with `use:`, listing each file as `wrote` or `kept`. Never overwrites — see [docs/INSTALL.md](INSTALL.md#what-oh-my-graph-init-unpacks). |
| `run <graph.yaml>` | Execute a hand-written DAG — the precise-control path. `--dry-run` validates, resolves `--input` interpolation, prints the plan, runs nothing. |
| `auto "<goal>"` | Plan a DAG from a plain-language goal, then execute it with the same engine — the zero-config default. `--plan-only` prints the plan, its agent mappings, its staged skill corpus and the tool ceiling, then stops without running a node (it still pays for at least one planner call, and a validation refusal buys one corrected call on top of it — unlike `run --dry-run`, it is not free). `--max-cycles N` iterates plan→run→assess up to N times — a validation-refused plan buys one corrected planner call, so the planner-call worst case is `2 × N` (`--max-goal-budget-usd` adds a soft spend ceiling between cycles; requires `--max-cycles` of 2 or more). `--verify-cmd 'CMD'` attaches your own build command to the plan's sink nodes for the ENGINE to run and judge, so a check node cannot certify a branch that does not build; `--verify-timeout D` bounds one execution (default and ceiling 10m). Before anything is spent, `auto` runs it once on the starting tree; if it is already red there, `auto` stops with no model call and no run directory (exit 5, "baseline red"). A run started with `--verify-cmd` must re-supply it on every `resume`. It is **not optional in a build-bearing directory**: where a build system is detected and no `--verify-cmd` is given, `auto` refuses to start (exit 3, before any spend) unless `--accept-no-build-evidence` states that this run carries none — which is then recorded in the run's `state.json` and printed with the plan (ADR 0030). Where no build signal is detected, neither flag is required. `--interview` (off by default) asks you at most five questions on the terminal before the first planner call and hands your answers to the planner as fenced text — see [being asked first](#being-asked-first-auto---interview) (ADR 0044). The planner is offered the shapes in your repository's `graphs/fragments/` that pass admission, as a menu it may cite with `reuse:`; the plan screen names the directory scanned, the offered and skipped counts and each citation's source and SHA-256, recorded in `reuse-catalog.json` beside `graph.json`. `--no-reuse` turns that off (ADR 0038). |
| `design "<goal>" --out <file>` | The `--interview` questions, then one planner call, then the graph written to `<file>` as YAML and linted. **Never runs it** — review it, then `run` it. Refuses an existing `--out` and `--conventions` before any spend — see [ending in a file](#ending-in-a-file-design) (ADR 0044). |
| `lint <graph.yaml>` | Statically validate a graph file, reporting every problem at once. Read-only, zero cost. |
| `chat` | Interactive REPL (prototype): conversational turns are answered, task-shaped turns are planned into a graph and run. Takes `--no-agent-mapping`, `--no-agent <name>`, `--no-skill-activation` and `--no-reuse`, meaning what they mean on `auto`. |
| `resume <run-id> ((--approve \| --reject) <gate-id> \| --retry-failed)` | Resume a run: decide the gate it is paused at, or `--retry-failed` to salvage a failed run — passed nodes' results are kept and only the failed and cancelled nodes re-execute. Takes `--concurrency N`, `--no-web` and `--no-skill-activation`. An auto run started with `--verify-cmd 'CMD'` takes it here too (with `--verify-timeout D`): the resumed leg's build evidence comes from you, never from the run directory, and a resume without it is refused. A run started with `--forbid-remote-changes` stays guarded on every resumed leg, read from its `state.json`; `resume` has no flag to change that. |
| `runs list [--show-skipped] [--exit-in-flight]` | List runs, newest first: graph name, node count, cost, token counts, status (`PLANNING`, `RUNNING`, `PASS`, `FAIL`, `PAUSED`, `ABANDONED`), plus a total. `--exit-in-flight` gives the same walk's answer to a **machine**, on the exit code and not in the table: **4** while any listed run is `PLANNING` or `RUNNING`, **0** when none is, **1** if the corpus could not be read — see [waiting for everything to settle](#waiting-for-everything-to-settle) below. Under the total, one line of coverage — how many runs are shown out of how many directories were found, and how many were skipped under which reason — printed whether or not anything was skipped, so a complete table says it is complete. A run directory this build cannot READ (a corrupt file, or a snapshot from an incompatible schema) is skipped rather than listed, because there is nothing honest to put in its cells; `--show-skipped` names each one and quotes the reader's own reason, one line each on stderr. Read-only. |
| `show <run-id>` | Print one run's status and its per-node ledger (session, cost, verdict, duration) with the total. Where the status cannot be derived, the run is named above the table in the same words `runs list --show-skipped` uses for it — the table still prints, because the snapshot loaded. Read-only. |
| `watch <run-id>` | Tail a run's event stream as plain text, `tail -f` style. A run whose status cannot be derived (typically a snapshot from an incompatible schema) is named on stderr in those same words instead of the status line, and the tail runs on. Read-only. |
| `serve [<run-id>]` | Web live view, bound to `127.0.0.1` only (default port 8642, `--port` to change). With **no run id** it is a dashboard: one live mini-DAG card per run, each card opening that run's view at `/run/<id>/`. With a run id it goes straight to that run. Opens in your browser when stdout is a terminal; `--no-open`, a pipe, or CI prints the URL and serves it without opening anything. Read-only except for one thing: a run paused at a gate can be approved or rejected from the page. |
| `version` | Print the tool version. |

`run` and `auto` share `--input k=v` (repeatable), `--input-file <path>`
(repeatable; see [inputs from a file](#inputs-from-a-file---input-file)), `--concurrency N` (ceiling
10), `--continue-on-fail`, `--forbid-remote-changes`, and `--no-web` (do not
serve or open the web live view for this run).

`--forbid-remote-changes` (ADR 0046) turns the remote change record — what the
engine saw change on the invocation repository's remotes, remote branches and
open pull requests before and after each leg, always printed after the ledger
— into a guard: a new branch or pull request at a commit this run made, or a
new remote, fails the run with **exit 6**, and the run reads `FAIL` even with
every node `PASS`. Nothing else fails it: a push onto a branch that already
existed (`main` included), an updated pull request, and anything changed
between legs are reported only
([LIMITATIONS](LIMITATIONS.md#known-limitations)). A part the engine could not
read (no usable `gh`, say) is named at launch and again in the summary, `PR
part not guarded: <reason>`, and is not guarded; the run still starts. A node
that changes or breaks the repository's own config does not redirect the end
read: that read then goes through each remote's start URL from an empty
directory outside the repository. A node that makes that config unreadable,
makes the attribution check's own git read fail, or writes `.git/shallow`,
leaves its own push unattributed: the run is not failed for it, and the
summary names the branches and pull requests not guarded, `attribution
unavailable: repository config unreadable` (only when the config could not
be read), `attribution unavailable: attribution check read failed` (any other
failure of the check's own git read, a timeout say) or `attribution
unavailable: shallow boundary changed`. The flag
is recorded in `state.json` (schema 5), so `resume` guards every later leg and
has no flag to turn it off. A leg that pauses while holding a forbidden change
exits 6 too, its pause withdrawn: continue it with `resume --retry-failed`. Both print a live per-node feed as the graph executes, then
a cost ledger. A graph can also declare the failure policy itself with
graph-level `on_fail: continue` (default `halt`) — the right setting for a batch
of independent lanes, where one lane's failure should not cancel the others'
in-flight work. The flag ORs with the field: either saying continue means
continue.

A leg that ends with uncommitted changes in the invocation repository's
working tree — every `run`, each `auto` cycle's run and each `resume` leg —
prints one more line after the ledger, beside the remote change record:
`working tree: 3 files changed, uncommitted (a.go, b.go, c.go)` (`1 file` for
one; the first five paths, then `, …`). The paths are what `git status
--porcelain` lists, and they are recorded as `working_tree` in `state.json`, so
`show <run-id>` prints the same line later, even after the work was committed.
It is visibility only: a run can `PASS` with its work left uncommitted, and the
line changes no verdict and no exit code. A clean tree prints nothing
([#455](https://github.com/jitokim/oh-my-graph/issues/455)).

**What those six statuses mean, and how a live run is told from one whose
process died**, is the run feed's own rule — one shared derivation behind `runs
list`, the dashboard, the single-run view and `watch`, so they cannot disagree.
It is documented for external consumers too:
[docs/RUN-FEED.md § Liveness](RUN-FEED.md#liveness--resumelock-adr-0015), with
the decision in
[ADR 0015](adr/0015-an-abandoned-run-is-derived-from-the-lock-not-repaired-into-the-feed.md).
Three of them are worth stating here. An `auto` run appears as **`PLANNING`**
from the moment it starts thinking — its run id is minted before the planner
call, because a run id names an oh-my-graph execution, not the moment a graph
starts executing — so the longest single wait in the tool is visible in `runs
list` and on the dashboard instead of being silence (#163). A run stopped at an
approval gate or on your subscription's session limit reads **`PAUSED`** and
exits 2, where every read-back surface used to render it `FAIL`. And a run whose
process was killed reads **`ABANDONED`** rather than `RUNNING` forever — which
is deliberately not `FAIL`, because the work never got a verdict. Note the
distinction on the planning leg: a command that *dies* mid-planner-call reads
`ABANDONED` like any other dead leg, while a planner that returns an error
normally closes its leg with a verdict and the run reads `FAIL`.

`ABANDONED` carries a warning
worth reading before you act on it — the engine spawns each model CLI in its own
process group, so the death that abandoned the run may have left a subprocess
still running and still spending. Check before you resume, or you pay for the
same node twice.

### What `--runtime codex` changes

Everything else in this file describes the default, Claude. Under Codex:

- **The sandbox replaces the tool grants.** `permission_mode: plan` maps to
  `read-only`, ordinary modes to `workspace-write`, `bypassPermissions` to
  `danger-full-access`. A node's `allowed_tools` list is **not** translated into
  Codex permissions — it stays graph documentation, and the run says so before
  it starts. Everything `lint` advises below about tool grants and tool denials
  is therefore about the Claude runtime.
- **No network.** The sandbox blocks it, so `gh`, `git push` and `git ls-remote`
  fail and a graph halts at its **first** publishing node, wherever that sits.
  The measurements, the shipped graphs at each of the three positions, and the
  per-node remedies are in [LIMITATIONS](LIMITATIONS.md#known-limitations).
- **No USD, anywhere.** Codex counts tokens and never reports dollars, so every
  node that *invokes* it has a `COST(USD)` cell reading `unknown`, the run prints
  `TOTAL COST: unknown` above a `TOKEN USAGE:` line, and there is no spend to
  compare a budget against. (A row for a node that spawned nothing — an approved
  gate, a node that died before its subprocess started — still reads `0.0000`,
  which is what it cost.)
- **Two declarations are refused before anything spends:** `agent:` and
  `auto --max-goal-budget-usd`. A node's `budget_usd` is the third case and it
  is not refused ([ADR 0026](adr/0026-an-inapplicable-cap-is-not-an-unsafe-one.md)):
  without USD there is nothing to bound, so the graph loads and one warning per
  budgeted node says the cap cannot apply and names the `timeout:` still
  guarding that node. The goal ceiling is refused because it is checked only at
  a cycle boundary — accepting an unmeasurable one buys a whole cycle to learn
  that — not because it is a dollar figure; `--max-cycles` bounds the loop
  either way. Claude agent mapping
  and staged skill activation are not refused but not attempted — a planned
  Codex run prints one line saying so.
- **A usage limit pauses the run, the same as a Claude session limit does**
  ([ADR 0009](adr/0009-a-session-limit-is-a-pause-not-a-failure.md), amended
  2026-09-02). Codex's own wording is matched beside Claude's, so the run drains
  its in-flight nodes, records the limited one nowhere and exits 2 with a
  `resume --retry-failed` hint. The hint carries Codex's own reset prose
  (`resets Sep 13th, 2026 10:04 PM`) exactly as a Claude one carries
  `resets 5:20pm` — printed, never parsed into a clock, since neither names a
  timezone. One difference from a Claude limit: nothing, except the sentence.
  The match is still prose on both — a reworded message degrades to an ordinary
  failure that `resume --retry-failed` salvages anyway. No runtime *owes* this
  signal; Codex volunteers it.
- **The live view shows no per-node transcript tail.** Node states, verdicts and
  the settled per-node result render as they do for a Claude run, with the cost
  figure carrying `unknown` as above — see [Watch a run](#watch-a-run).

**Which shipped graphs run.** Refusal is at load, so it costs nothing to ask:
`oh-my-graph --runtime codex lint <graph>`. Run against `graphs/`, all ten
lint clean under Claude and **one is refused under Codex** — `adr-driven-dev`,
for the `agent:` on its three review nodes. Five of the nine that load warn
that a `budget_usd` cannot apply: `review-loop` (its own), and `dev-review-pr`,
`gated-dev`, `self-dev` and `backlog-batch` (inherited from the `e2e-verify`
fragment). Before ADR 0026 the four of those that had shipped were refused as
well, which is what made five of the eight graphs then shipped unloadable. Of
the nine that load, `apply-flags`, `merge-shepherd`, `dev-review-pr`,
`gated-dev`, `self-dev` and `backlog-batch` all publish, so they hit the
network wall — leaving `haiku-smoke`, `review-loop` and `drift-review` (whose
`fix` commits locally and never pushes) as the shipped graphs with no node
that needs the network. The expected verdict for every shipped
graph under both runtimes is asserted in
`internal/runner/shipped_graphs_runtime_test.go`, so a graph that stops loading
under Codex fails `make test` by name.

### What `lint` checks

`lint` checks structure — DAG/cycle, unknown `depends_on` ids, the
session-handoff parent rule, verify blocks — and exits 0 when valid, 1 when
not. On a valid graph it also prints advisory `warning:` lines to stderr for
placeholder-like `{{ ... }}` tokens that won't resolve — a typoed filter
(`| inlin`), a singular `{{ artifact.x }}`, an undeclared input, or an
`artifacts.<id>` naming a node that doesn't exist or isn't an ancestor —
plus, for a `handoff: session` node, a `cwd`/`worktree` that differs from
its session-parent's, or a `retry` block (a retried attempt starts cold) —
plus, for any node, a verdict nothing reads: a prompt that demands a token
(`START your reply with …`) under a `success_check` with no `result_matches`,
or a `result_matches` or `result_min_bytes` written without `exit_zero`
(which drops the exit-code guard a node has for free only while it declares
no check at all) —
plus, for a node that declares neither `allowed_tools` nor a
`success_check.verify`, that nothing it does can observe a tool denial: a tool
your Claude Code settings do not pre-authorise is refused, the node says so in
prose, and its own `result_matches` is free to pass on that prose. Name the
tools the node needs (`allowed_tools: []` if it needs none), or give it a
`verify` command the engine runs itself. (A gate node and a
`permission_mode: bypassPermissions` node are exempt: neither can be denied
anything.)

Then, it warns for a `success_check.verify.command` that splices a model's own
text into the shell command line the engine runs. A verify command interpolates
exactly like a prompt, so `{{ artifacts.<id> | inline }}` there puts a node's
free-form reply on that line — and `{{ feedback.<id> }}`, which always inlines
and takes no filter, does the same. Neither is malformed and nothing else says
a word. The fix for the first is usually the default: with no filter the token
is the artifact's *file path*, so write
`grep -q '^PASS' "{{ artifacts.impl }}"` and let the command read the file.
`{{ self.previous }}`, a node's own reply from the previous feedback round,
earns the same warning. `{{ self.timeout }}` does not: it is the node's
effective per-attempt timeout (its own `timeout:`, else the runner's default),
produced by the engine rather than a model, the same full value on every
attempt, taking no filter and rendered in Go's duration form — `20m0s`,
`1h30m0s`. Quote it wherever a prompt or command needs the node's bound, so
the text stays true when the `timeout:` changes; that is how the `e2e-verify`
fragment sizes its stress budget.

Last, two sweeps over a `feedback:` arc: a loop whose re-run path never quotes
`{{ feedback.<declarer> }}`, so the re-run gets the prompt it already ran and
fails again for the same reason at twice the cost (ADR 0028); and an arc whose
`rerun` target cannot reach one of its declarer's producers, so a re-run leaves
part of what the declarer read untouched.

Warnings never change the exit code. At run time, malformed tokens pass
through verbatim (a prompt may legitimately contain literal `{{ }}` text),
while a well-formed reference to an unbound input or unknown node fails
its node when interpolation runs. `run --dry-run` shares that exit contract and
the same warnings, and additionally proves `{{ inputs.* }}` resolution against
your actual `--input` values.

## Reading the ledger — what a `PASS` says

Every `PASS` row carries a qualifier, because "the engine ran your build and it
exited 0" and "the model said the word PASS" are not the same claim and must not
print as the same word:

```text
critique         PASS (exit-only)     a1b2c3d4-e5f6-4…     0.0034
write            PASS (verified)      f9e8d7c6-b5a4-4…     0.0091
```

`write` declares a `success_check.verify`, so its row is `verified`; `critique`
declares only `exit_zero`, so nothing beyond the process's exit status was
checked and its row says so. The four qualifiers are a closed set:

| qualifier | what the engine actually did |
|---|---|
| `verified` | ran a `success_check.verify` command and judged its exit code (and `output_matches`, when declared) |
| `self-reported` | matched a `result_matches` pattern, or measured a `result_min_bytes` floor, against what the node *said* — no state outside the model's narration was observed |
| `exit-only` | the subprocess exited 0, and no predicate beyond that was declared |
| `approved` | a human approved a `type: gate` node — no subprocess, no predicate |

`verified` means *measured*, not *correct*: `verify: { command: "true" }` yields
it. The ledger reports how a verdict was reached, never whether the check was a
good one. A `FAIL` carries no qualifier — it states its cause in `DETAIL`
instead. The same closed set is the `provenance` field on a `node_passed` event,
so an external consumer reads exactly what the terminal prints
([docs/RUN-FEED.md](RUN-FEED.md#event-types-and-their-extra-fields)). The
qualifier is the engine's own answer and does not move with the runtime; the
money column does ([What `--runtime codex`
changes](#what---runtime-codex-changes)).

**Which qualifier a node can earn depends on the path.** A hand-written graph
earns `verified` by declaring `success_check.verify` — your own reviewed
artifact, your own command. A **planned** node cannot: a planner-authored
`verify:` is engine-run shell outside every ceiling layer, so it is refused
outright, which is why `auto`'s check nodes have only ever been able to reach
`self-reported`. That is the gap
[ADR 0016](adr/0016-build-evidence-is-a-user-supplied-engine-command.md)
closes — a build command **you** supply at invocation, attached by trusted code
to the plan's sink nodes *after* validation and run by the engine, so a
verification node cannot pass a branch that does not build:

```sh
oh-my-graph auto "fix the failing spec" --verify-cmd './gradlew build'
```

The engine runs that at every sink node, one at a time, after the node's own
subprocess — and a sink that fails it fails the run. It runs even when the
sink's reply missed its `result_matches`, so `state.json` (and the goal
assessor) still learns whether the tree builds; the sink fails on the reply
either way, and a passing build never turns it into a PASS. Your nodes are granted
nothing by it: the command is yours, the engine runs it on its own verify seam,
and it judges the exit code itself. `--verify-timeout` bounds one execution (10
minutes by default, which is also the ceiling — not the 2-minute default a
hand-written check gets, because a cold Gradle or Cargo build is exactly what
that default was not sized for). A plain program invocation that cannot run is
refused **before** the planner call, so a typo costs nothing; a command carrying
shell syntax (a pipe, an `&&`, a substitution) skips that check rather than have
the pre-flight re-implement the shell. `--plan-only` prints the command and the
sink nodes it will run at, and every cycle of a `--max-cycles` goal loop plans a
new graph that carries it. With no `--verify-cmd` in a directory where a build
system **is** detected, `auto` no longer merely prints what it is not checking —
since [ADR 0030](adr/0030-an-unverified-auto-run-is-a-choice-not-a-default.md)
it **refuses to start** (exit 3, before the planner call, so nothing is spent),
naming the marker it found and a suggested command. The other exit is
`--accept-no-build-evidence`, which states that this run carries no build
evidence and is recorded in the run's `state.json` and printed with the plan, so
a later reader learns the absence was a choice. A directory with no build signal
is not gated at all and prints exactly the notice it always did. One thing worth
knowing up front: `resume` takes no verification from a
run directory, so a run started with `--verify-cmd` needs the command **supplied
again on every resumed leg** — `oh-my-graph resume <run-id> --retry-failed
--verify-cmd './gradlew build'`, which is what the pause hint prints for you. A
resume without it is refused rather than run with weaker checking than the leg
it continues. [SECURITY.md](../SECURITY.md) has the standing such a command has.

**`auto` runs the command once before it plans anything** (#315), on the starting
tree, under the same `--verify-timeout` — after the free refusals above and
before `--interview`'s first question, the first planner call and the first run
directory. Green prints one line and everything proceeds as before:

```
Baseline: --verify-cmd 'go test ./...' passed on the starting tree (exit 0).
```

Red — a non-zero exit, or a command that could not run or timed out — stops
there, because every cycle's sinks would fail on a cause the cycle never touched:

```
auto: baseline red: --verify-cmd 'go test ./...' exited 1 on the starting tree.

Nothing was planned, nothing was billed, and no run directory was created:
every cycle's sinks would run this same command, so it must pass on the
tree as it is first. Fix the tree (or the command) and re-run.
If --verify-cmd is an acceptance test of the goal, red before the change
on purpose, re-run with --no-baseline: the sinks still run it.

Its output:

  | --- FAIL: TestB (0.00s)
  |     b_test.go:9: want 1, got 2
  | FAIL
  | FAIL	pkg/b	0.02s

GOAL SUMMARY — "fix the flaky test"
  no cycle ran — baseline red
GOAL TOTAL: $0.0000 across 0 cycle(s)
```

The quoted output is its last 40 lines, at most 4096 bytes of them. A baseline
that times out is red the same way: its first line reads `timed out after 10m0s`
(the `--verify-timeout` in force) in place of `exited 1`, and what the command
printed before it was killed is quoted under the same bound. An interrupt
(Ctrl-C, SIGTERM) during the baseline is not a red baseline: `auto` exits 1 as
any interrupted `auto` does, with no "baseline red" and no goal summary. Every `auto`
with `--verify-cmd` gets this check by default, unless `--no-baseline` is supplied
(below), `--max-cycles 1` and `--plan-only` included
— a preview refuses exactly as the run it previews; without `--verify-cmd`
nothing changes, and `resume` and `design` do not run it. The baseline checks the
invocation directory as it is, uncommitted and untracked files included — the
same tree cycle 1's sink verify runs in, since a planned node can set neither
`cwd` nor `worktree`.

When `--verify-cmd` is an **acceptance test of the goal**, a script that checks
the change exists and so fails before it does, pass `--no-baseline`. The
baseline is then skipped with one line, `Baseline: skipped (--no-baseline);
--verify-cmd 'CMD' is still the command at every sink.`, and every sink still runs the
command and judges its exit code. Nothing else changes. `--no-baseline` without
`--verify-cmd` is refused.

What `auto` can exit with:

| Exit | Meaning |
|---|---|
| `0` | the run (or every cycle of the goal loop) passed; `--plan-only` printed the plan |
| `1` | the run failed, or `auto` stopped on an error or was interrupted (the baseline included) |
| `2` | paused — at a gate or on a session limit — and resumable with `resume` |
| `3` | refused: a build system was detected and no build evidence was given (ADR 0030) |
| `5` | refused: baseline red — `--verify-cmd` already failed, could not run, or timed out on the starting tree |
| `6` | `--forbid-remote-changes` was set and the final cycle's run added a new remote; a node's own push to a new branch or pull request is never attributed to the run in `auto`, so it is reported, not failed ([#438](https://github.com/jitokim/oh-my-graph/issues/438)) |

Exits 3 and 5 make no model call and leave no run directory. Exit 6 has a run
directory, and the run reads `FAIL`. `run` and `resume` exit 6 the same way,
and also on a new branch or pull request at a commit the run made
([LIMITATIONS](LIMITATIONS.md#known-limitations)).
Exit `4` is not `auto`'s: only `runs list --exit-in-flight` returns it.

## Zero-config: auto mode (the headline)

Don't want to write YAML? Give `auto` a goal in plain language and a
coordinator plans the DAG for you — one planner call (through the same
subscription-auth, env-scrubbed runner every node uses) turns the goal into a
graph spec, which is validated and executed by the same engine as a
hand-written graph:

```sh
oh-my-graph auto "lint this repo and summarize the findings" --input repo=$PWD --accept-no-build-evidence
```

This goal reads the repo and writes a summary — there is nothing to build, and
the flag says so. Drop it and `auto` refuses to start in any directory where it
detects a build system (ADR 0030); an implementation goal takes the other exit,
`--verify-cmd 'CMD'`, and has the engine check the result itself.

What you'll see — a plan, then the same live feed and ledger as any other run
(the planner is non-deterministic, so expect this shape rather than these
exact node names):

```
Planning a graph for goal "lint this repo and summarize the findings"...
Planned graph "lint-and-summarize" (2 nodes, planning cost $0.0021, saved to ~/.oh-my-graph/runs/20260729-101600/graph.json):
  - lint [tools: Bash(go *), Read]
  - summarize (after lint) [tools: Read]
  Planned nodes run isolated: none of your user/project/local settings load, so none of your
  standing permission grants apply — and your CLAUDE.md, hooks and MCP servers are unavailable
  to them. A call matching a node's allowed-tool rules runs; under the default permission mode
  (auto) a call outside them is not denied outright but goes to the CLI's own classifier,
  which approves or denies it. See SECURITY.md for what this does not cover.

Running graph "lint-and-summarize" (run 20260729-101600)

▶ lint  running…
✓ lint  PASS  $0.0087  6.4s
▶ summarize  running…
✓ summarize  PASS  $0.0019  2.8s

Run 20260729-101600 — 2 node(s)
...
TOTAL COST: $0.0106
```

The generated spec is saved to `~/.oh-my-graph/runs/<run-id>/graph.json` —
since JSON is valid YAML, you can hand-edit it and re-run it directly with
`oh-my-graph run`. A planned node can never opt into `permission_mode:
bypassPermissions`, never set its own `cwd`, never declare a
`success_check.verify` command (that is shell run by the engine, outside every
guard below), never run as one of your subagents (`agent:`), and may only name
tools from a fixed allowlist — the coordinator rejects all of those before
anything runs.

Declaring a narrow tool list is not the same as being held to it, so each
planned node also runs under a layered execution ceiling. **The ceiling below is
the Claude runtime's**; a planned Codex node is bounded by its filesystem
sandbox instead, with user config, project rules/AGENTS files and MCP servers
dropped ([SECURITY.md](../SECURITY.md#codex-planned-node-isolation)). The
load-bearing part of the Claude ceiling is `--setting-sources ""`: your own `~/.claude/settings.json` is loaded as
another source of permission *rules*, so a standing `Bash(*)` there used to
match before a planned node's narrower `Bash(git *)` ever mattered. Loading none
of your settings leaves oh-my-graph's own argv as the only allow-rule source.
What an unmatched call then becomes is the permission mode's business: under
`dontAsk` it was denied outright, and under `auto` — the default since
[ADR 0034](adr/0034-an-unmatched-tool-call-meets-a-classifier-not-a-dead-ask.md)
— it goes to the CLI's own model classifier, which approves or denies it. On top
of that, `--tools` narrows the node's tool set to what it declared (a tool left
out does not exist, whatever any classifier thinks), `--strict-mcp-config` bounds
MCP, and the previous `--disallowedTools` list is kept as a backstop — an
explicit deny is evaluated before the classifier is consulted at all.

**Measured against a real `claude` 2.1.220, not read off `--help`:** with a
settings.json granting `Bash(*)` and a node declaring `Bash(git *)`, an
out-of-scope shell command ran without the isolation flag and was denied with
it, while in-scope `git` kept working. The gap this project used to disclose — a
node declaring a scoped `Bash(...)` pattern keeping the *whole* `Bash` tool — is
**closed for auto-planned nodes.**

Two things that come with it, both real:

- **Planned nodes are now more isolated and less capable.** They no longer see
  your CLAUDE.md, your hooks, or your configured MCP servers. If an `auto` run
  of yours depended on an MCP server, it will stop working unless that run types
  `--accept-loaded-user-config`. **Your model choice is the one thing they do
  keep**: the `model` key of `~/.claude/settings.json` is read on its own and
  passed as `--model <value>`, so "less capable" is about tools, files and hooks
  and never about which model answers
  ([ADR 0037](adr/0037-a-planned-node-answers-with-the-model-the-operator-chose.md)).
  That grants nothing — a model name binds no permission rule and loads no file
  — and it is Claude-only: under `--runtime codex` a planned node answers with
  the model `codex` itself defaults to.
- **It is still not a sandbox.** MCP closure is unverified (the flag is passed
  because it is free, not because it was measured); which skill a node actually
  activates is not knowable before the model chooses it, and slash-command
  surfaces remain unenumerable; and the whole thing is coupled to one CLI
  version's behaviour.

Re-running a saved `graph.json` through `oh-my-graph run` drops the ceiling
entirely — that path assumes you reviewed the file. See
[SECURITY.md](../SECURITY.md). Hand-written YAML is unaffected by all of this:
it is your own reviewed artifact, it keeps your settings and hooks and MCP
servers, and it remains the path for precise control. Inheriting your settings
cuts both ways, which is why `allowed_tools` is the node's grant rather than a
hint: a hand-written node that omits it can use only what you have already
pre-authorised, and a tool it lacks is refused in prose the node then finishes
on — a `result_matches: '^DONE'` will pass on that prose. Declare each node's
tools (an empty `allowed_tools: []` declares one that needs none), and put
anything that must be true outside the reply in a `success_check.verify`
command, which the engine runs itself.

**Custom YAML vs. auto, in one line:** reach for `graphs/*.yaml` when you know
exactly which tools each node should have and how they should hand off to
each other; reach for `auto` when you'd rather describe the outcome and let
the planner design the DAG.

### `auto` in depth — goal cycles, agents, skills

Goal cycles (minus `--max-goal-budget-usd`), the plan preview and the one-repair
bound run on either runtime. **Agent mapping and skill activation do not: they
are Claude Code mechanisms, and a Codex run attempts neither** — it prints one
line saying so, and each planned node's sandbox policy instead.

**Goal cycles.** Want `auto` to keep going until the goal is actually met?
`--max-cycles N` (default 1) turns one invocation into a bounded loop of up to N
whole plan→run→assess cycles: after each run, a tool-stripped assessor judges
the goal against the run's own recorded evidence, and if work remains, the next
cycle replans around it — every cycle re-validated under the same tool ceiling,
every plan and verdict printed as it happens, and a goal summary totalling each
cycle's spend at the end. Exit 0 requires both a goal-met verdict and a passed
final run. `--max-goal-budget-usd X` adds an optional soft spend ceiling checked
between cycles; it requires `--max-cycles` of at least 2, since a single-cycle
run has no cycle boundary to check it at, and the flag is rejected at parse
otherwise. Stated honestly: `auto` is non-interactive, so an unattended
`--max-cycles 5` may spend **up to ten** planner calls — a validation refusal
buys one corrected plan, so each cycle's planner-call worst case is 2, and
`--max-cycles` itself has no upper bound — five graphs and five assessments with
nobody watching. The governance is the bound you typed, the per-cycle
validation, and the printed record, not a confirmation prompt
([ADR 0011](adr/0011-plan-and-execute-is-a-bounded-cycle-of-whole-runs.md)).

**Reading the plan first.** `auto --plan-only` plans, prints the graph with
every agent mapping, the staged skill corpus and the tool ceiling, and stops —
no node is executed. It is the `auto` counterpart to `run --dry-run` with one
honest difference: a dry run reads a file you already wrote and costs nothing,
while there is no plan to inspect until one has been bought, so `--plan-only`
still pays for the planner call and prints what it cost. The plan it paid for is
kept — under `~/.oh-my-graph/plans/<id>/graph.json`, not in `runs/`, because
nothing ran: a preview is not a run, so `runs list` and `serve` never see it.
Beside it is the same plan as YAML, `graph.yaml`, and that is the file to edit
and run: the closing note prints `oh-my-graph run <path>/graph.yaml`, and says
how to add a human gate — a `type: gate` node with its `depends_on`, like
`approve-merge` in `graphs/merge-shepherd.yaml` (a planner never writes one,
[ADR 0039](adr/0039-a-gate-is-authored-not-attached.md)). `run` reads exactly
the file you give it. If you edit the YAML and then run the `graph.json`
beside it, `run` warns that the two differ and names the YAML command, but runs
the `graph.json` as it is. It previews one cycle by
definition — `--plan-only` with `--max-cycles` above 1 is rejected at parse,
since every cycle after the first is planned from the previous cycle's run and
so does not exist yet to be shown.

**One planner call is the normal case, and two is the bound.** If the planner's
reply describes a graph the validator refuses, oh-my-graph hands those exact
refusals back and buys **one** corrected attempt, held to the identical ceiling
— no auto-editing of what the model wrote, and no third try. The printed price
is the sum of both calls and the re-plan is disclosed on its own line, with the
refusals that caused it. If the corrected reply is refused too, the rejected
spec is still kept — as `rejected.json`, in the run's own directory for `auto`
(the run id exists before the planner call, and such a run reads `FAIL`) and
under `~/.oh-my-graph/plans/<id>/` for `--plan-only`, which never mints one — so
a paid-for plan is never destroyed by being invalid
([docs/RUN-FEED.md](RUN-FEED.md)).

<a id="being-asked-first-auto---interview"></a>

**Being asked first (`--interview`).** A one-line goal leaves things out, and
by default the planner never hears what. `auto --interview` asks you about it
before the first planner call:

```sh
oh-my-graph auto "add a --json flag to runs list" --input repo=$PWD --verify-cmd 'go build ./...' --interview
```

```text
Interview before planning: at most 5 questions. Answer on one line; /skip skips a question, /done stops.

Question 1/5: Should --json print the coverage line too, or only the runs?
> only the runs; the coverage line stays on stderr
```

- **Off by default**, so `auto` without the flag sends the planner exactly the
  prompt it always did, and a script or an agent calling `auto` never waits on
  a keyboard.
- **It needs a terminal on stdin.** Without one, `--interview` is refused
  before any model call and before any run directory exists, naming the flag
  and the way out (drop it, or run from a terminal). Input that ends before
  you answered anything (`< /dev/null`, or Ctrl-D at the first question) is
  refused too, never read as "no questions needed". Ctrl-C aborts with nothing
  recorded.
- **Five questions at most**, a fixed cap with no flag to raise it. Each one is
  a read-only interviewer call with no tools, run under your own configuration
  as the planner is, so it can read the repository's `CLAUDE.md` and not ask
  what that answers.
- **You can stop it.** Type `/done` at any prompt to plan with what you have
  answered so far; `/skip` skips one question, which still counts toward the
  five. The interviewer stops on its own when it has nothing that would change
  the plan, and a question it repeats (ignoring case and punctuation) or a
  reply it garbles ends the interview instead of costing another call. A blank
  answer is refused and the question asked again; an answer over 2000 bytes is
  refused with its size and never cut.
- **The answers are text for the planner only.** They are printed once, as the
  planner will receive them, and placed in front of its prompt inside a
  per-call nonce fence labelled as data, not instructions — what you typed or
  pasted cannot close the fence and speak as the engine. No planned node
  receives them, and they change no setting, grant, tool or ceiling. An
  interview cut short (the cap, `/done`, Ctrl-D, a repeat or a garbled reply)
  says so outside the fence, with how many questions were asked and answered,
  so the planner does not read it as complete. If you answered nothing
  (`/done` at the first question), the planner prompt is exactly what it would
  be without the flag.
- **Once per goal.** With `--max-cycles N` it is asked before cycle 1 only;
  every cycle's planner prompt gets the same answers, including a repair
  attempt. Its cost is added to cycle 1's planning cost, so the ledger, the
  goal's spend and `--max-goal-budget-usd` all count it, and the goal summary
  prints it on its own `interview (before cycle 1)` line.
- **Recorded, not re-asked.** Each run directory keeps the answers the planner
  received as `interview.md` (owner-only); `state.json`'s `interview` block
  holds its SHA-256, the counts, why it ended and what it cost — never the
  answer text. `resume` asks nothing (it never plans), carries the block
  forward, and refuses a run whose `interview.md` is missing or altered.
- **With `--plan-only`** the interview runs, the planner runs once with the
  answers, the plan prints and nothing executes. The answers are kept beside
  the saved spec as `~/.oh-my-graph/plans/<id>/interview.md`; `run` on that
  `graph.yaml` does not need them, because the plan already absorbed them.
- **With `--conventions`** both work: the conventions reach planned nodes and
  the interview reaches the planner, and neither reaches the other's call.

<a id="ending-in-a-file-design"></a>

**Ending in a file (`design`).** When you would rather review the graph than
have `auto` run it, `design` does the same interview and one planner call, and
ends in a YAML file:

```sh
oh-my-graph design "add a --json flag to runs list" --out graphs/runs-json.yaml
```

It writes the planned graph to `--out` as block-style YAML (owner-only), runs
the same check `oh-my-graph lint` runs on that file, and prints the cost of the
interview and the planner separately and in total. **It never runs the
graph**: no node spawns and no run directory is created. Review the file, edit
it if you like, and run it with `oh-my-graph run <file>` — as a hand-written
graph, under your own settings, not `auto`'s planned-node tool ceiling. If the
file does not lint it is kept, named in the error, and `design` exits non-zero
so you can read what the planner wrote. Before anything is spent, `design`
refuses an `--out` that already exists (it never overwrites a file, even one
that appears while it is planning), an `--out` whose directory does not exist,
and `--conventions`, because it runs no node that could carry them. It needs a
terminal on stdin on the same terms as `--interview`; there is no off mode,
because the interview is the command.

**Agent mapping.** If you have your own Claude Code agents (`~/.claude/agents` —
**your own directory only**, never the repository's `./.claude/agents`), `auto`
also maps planned nodes onto them when a node's id clearly matches an agent's
name — your review node runs as *your* `code-reviewer`. The match is
deliberately conservative (one clear candidate or nothing, and an agent wanting
tools beyond the node's planned allowlist is skipped with a note), every mapping
is shown in the printed plan before anything runs, and `--no-agent-mapping`
turns it off.

The project directory was scanned until 2026-08-12 (KST), and the reason it stopped is
worth a sentence. A matched definition is now *copied* into the run and handed to
the node as its system prompt, so scanning the repository under work meant a file
that arrives with a `git clone` could write the instructions an unattended node
runs under. Measured: it did, 2 of 2
([the record](measurements/0022-repo-planted-agent-and-the-agents-only-dir.md)).
Move an agent you want mapped into `~/.claude/agents`; the plan printout names
the file every staged definition came from, with its size and hash.

**The trade, stated up front and measured rather than described.** A mapped node
runs as settings-isolated as any other planned node: oh-my-graph copies that
agent's definition into the run's own directory and hands the node that copy, so
`--agent` resolves without your settings loading. Its declared scope binds — a
node declaring `Bash(git *)` cannot run a non-git command even if your settings
would allow one, measured on 2026-08-12 (KST) against the argv this build emits,
staged directory and all: denied 3 of 3, against a breach for the argv shipped
through v0.6.0 on the same machine the same hour, with an in-scope control still
running 2 of 2
([the record](measurements/0022-repo-planted-agent-and-the-agents-only-dir.md),
following [the one that made the change](measurements/0017-staged-agent-restores-layer-1.md)).
What it costs the node is real and is the other half of the same sentence — your
standing grants are unavailable to it, your `CLAUDE.md` and your hooks arrive by
the same source list and are implied rather than measured, and it holds no
`Skill` tool, so it can invoke no skill at all. Its **model** comes from the
agent file itself rather than from your settings key: a mapped node is the one
planned node that gets no `--model`, because the definition you wrote already
declares one and that is the more specific choice (ADR 0037). (Its argv also carries
`--strict-mcp-config`, as every planned node's has unless the run typed
`--accept-loaded-user-config`, which drops it along with the isolation; whether
it closes MCP is unmeasured, so read it as a flag rather than a result.) **Through v0.6.0
a mapped node was the one exception to that isolation; from 2026-08-12 (KST) it is
not.** The agent file is read once, at plan time, and pinned by hash, so editing
it mid-run changes nothing; a resumed leg maps nothing at all and says so. If
you want one node's `Skill` tool back, `--no-agent <name>` declines that one
agent — the node then runs as an ordinary planned node, which is the whole of
what declining buys: it does **not** hand the node your environment back,
because no planned node gets that any more — unless the run typed
`--accept-loaded-user-config`, in which case every planned node has it and there
is no agent mapping left to decline
([ADR 0032](adr/0032-a-planned-node-may-carry-the-operators-configuration.md)).
`--no-agent-mapping` remains the all-or-nothing form
([ADR 0022](adr/0022-a-mapped-node-gets-its-agent-staged-not-its-settings-back.md)).

**Skill activation.** Your Claude Code skills (`~/.claude/skills` only) reach
`auto` runs too, and they reach them through Claude Code's own activation rather
than through a guess made for the node: `auto` copies your whole skill corpus
into a plugin directory it owns
(`~/.oh-my-graph/runs/<run-id>/skills-plugin/`), passes each
**activation-eligible** planned node `--plugin-dir <that>` and adds `Skill` to
its tool list, so the node's own model *can* pick the skill its task calls for,
by description, at run time. Eligible means a planned node that is not
agent-mapped, on a run where activation is on at all — an empty or missing
`~/.claude/skills`, or a staging failure, turns it off for the whole run and
says so on its own line.

An **agent-mapped node is excluded** and gets neither half. That exclusion was
measured on 2026-08-12 (KST) and kept, because a mapped node then loaded your settings
and a skill name resolved against definitions the repository you are working in
can write — and it *still stands*, though the ground under it is gone: since ADR
0022 such a node loads no settings and those definitions no longer reach it
(the same repository copy fired **0 of 3**, and where the model did call `Skill`
the CLI answered `Unknown skill: …` —
[the record](measurements/0017-staged-agent-restores-layer-1.md)). Nobody has
re-taken the decision, and until someone does, an excluded node holds no `Skill`
tool.

**What that exclusion costs is not small, and the plan printout says so.** An
excluded node invokes **no skill at all** — not the staged corpus, and not your
own installed skills. Measured 2026-08-09 (KST) on 10 real spawns: told outright to
use a skill it fired 0 of 3 under the argv oh-my-graph really sends, and 3 of 3
with `Skill` added to that argv's `--tools` and nothing else changed — and 0 of
1 against 1 of 1 when the skill sat in `~/.claude/skills` rather than in the
project
([the record](measurements/0017-agent-mapped-nodes-cannot-invoke-a-skill.md)).
And the exclusion is not spread evenly: agent mapping runs first and matches on
the same signal, so it takes the design, doc and review nodes — the ones a
procedure fits best. If you would rather those nodes kept the skill surface than
gained a subagent, `--no-agent-mapping` turns agent mapping off for the whole
run, and `--no-agent <name>` declines a single agent so the price is the nodes
that one agent would have taken rather than every mapping in the plan.

Lifting the exclusion was measured on 2026-08-12 (KST) and **refused** — 21 spawns,
$4.16, pre-registered in its own commit
([the record](measurements/0017-lifting-the-agent-mapped-exclusion.md)). Not
because adding the tool fails: it works, 3 of 3. It was refused because on those
nodes, as they then ran, a skill name resolved against a corpus **the repository
under work can write**: a same-named `SKILL.md` committed to the target repo beat
oh-my-graph's own staged corpus 3 of 3. Under `--setting-sources ""` — every
non-mapped node — the same three-way collision resolved to the staged copy 3 of
3, so this was agent mapping's exposure and not activation's. ADR 0022 has since
closed that exposure without lifting the exclusion; the exclusion stands because
nothing has re-decided it, and the printout says so in those words rather than
implying the refusal still has a reason behind it.

**Whether skills get used is now measured; whether the result is worth the
tokens is not, and the feature is on by default.** v0.5.1 shipped this recording
**1 skill invocation across 7 activated planned nodes**, cause unknown. 44 real
spawns against the exact argv an activated node receives say why: under the
planner's own prompt, verbatim, a node reached for a skill **0 times in 9** —
not because nothing fit, but because the gate is a threshold on how directly a
description's trigger language matches the task, applied without deliberation.
So `auto` now appends one fixed sentence to every **activated** node's prompt,
naming no skill and no directory: *"A corpus of procedures is available through
the Skill tool; consult it if one fits this task."* The same prompt bytes with
that sentence fired **8 of 9**, and all 8 chose the same real skill of the
user's own corpus. It is prompt text and not a grant, and it is deliberately
**not** written into a saved `graph.json` — that artifact re-runs through `run`,
which has no staged corpus to promise.

That number is a probe, and it is not a claim that the work got better. On the
one task where the deliverable could be checked mechanically the two arms were
indistinguishable, while the arm with the sentence cost **$0.205 a spawn against
$0.134**; and a node whose prompt is an output contract (a verification node's
`PASS`/`FAIL`) does not activate with it or without it. ADR 0017 is `Proposed`
for that reason, and the numbers are printed with the price before every run. If
you would rather not pay a per-invocation token tax for a capability whose value
is still unmeasured, `--no-skill-activation` is the switch
(`--no-skill-mapping` is the deprecated alias, and still works with a printed
notice).

**The tool ceiling does not move for any of it.** Planned nodes load none of
your settings (measured; your CLAUDE.md and hooks arrive by that same source
list, so their absence is implied rather than measured — the one key oh-my-graph
reads back out of that file by name is `model`, which is passed as a flag and
grants nothing, ADR 0037), they run under
`--strict-mcp-config` (whether that closes MCP is not something anyone has
measured), a call matching the node's allowed-tool rules runs, and under the
default permission mode (`auto`) a call outside them is not denied outright but
goes to the CLI's own classifier, which approves or denies it — the only change
activation makes is that the `Skill` tool exists for the nodes it reaches. What
that costs is printed before the run: every staged skill with its size and
SHA-256, and the prompt tokens the corpus adds to **every** activation-eligible
node invocation of that leg, including retries and feedback re-runs. What the
plan can no longer tell you is *which* skill a node will use — nothing knows
that before the model does. The printout says so, and each invocation is
recorded in that node's ordinary session transcript. The staged directory is
re-created and verified from a manifest before every node spawn of the leg that
staged it, so a node cannot leave a skill behind for a later one; your own
`~/.claude/skills` tree is read once, when the corpus is staged.

**A resumed leg never activates skills.** Only the first leg of a run does. A
resumed leg is a fresh process with no in-memory manifest, so the only thing it
could re-stage from is the record inside the run directory — which the previous
leg's own nodes could have rewritten, since they run as you and `Write` is
unscoped. Until there is somewhere outside the run directory to anchor that
record, `resume` withholds the `Skill` tool and the staged directory instead of
trusting one, and prints one line saying so
([ADR 0017 §6](adr/0017-planned-nodes-get-skill-activation-not-inlined-skill-text.md)).

Two places a skill can live are **out of scope** and are not staged: skills
provided by a **plugin** (`~/.claude/plugins/...`) and **project** skills
(`./.claude/skills`). Both are stated limits, not failures, so the plan printout
says so on every run — `skill scan: 35 skill(s) from /home/you/.claude/skills`
followed by the not-scanned note — and a scan that finds nothing still names the
directory it looked in, so "I have skills but `auto` sees none" is one line to
diagnose rather than a guess. See
[ADR 0017](adr/0017-planned-nodes-get-skill-activation-not-inlined-skill-text.md)
for the measurements behind all of this, and
[ADR 0012](adr/0012-skill-mapping-is-plan-time-inlining.md) for the plan-time
inlining it replaced.

## Dogfooding: developing oh-my-graph with oh-my-graph

The shipped `graphs/self-dev.yaml` runs a dev → e2e → parallel reviews → PR
pipeline against *this* repo — the same shape as `dev-review-pr.yaml`, but it
also takes an explicit `task` input and opens the PR as a **draft** so
nothing lands unreviewed:

```sh
git checkout -b feat/my-thing
oh-my-graph run graphs/self-dev.yaml \
  --input repo="$PWD" \
  --input task="add a --dry-run flag to the run subcommand"
```

The shipping side of that loop is a graph too: `graphs/merge-shepherd.yaml`
takes a PR number, verifies its head locally in a throwaway worktree, marks
it ready, waits for CI, rechecks the head, pauses at a human approval gate,
resolves the review threads and merges — the operator's by-hand
PR-shepherding loop, pinned in YAML. The graph merges a PR on its current
head SHA when four things hold: a PR comment carries an approval line
(`Reviewed-by:`, then a 7-40 character hex prefix of the head SHA followed by
one space and the word `approved` — the format is in
[CONTRIBUTING](../CONTRIBUTING.md)); every check-rollup entry other than
CodeRabbit's concluded SUCCESS, SKIPPED or NEUTRAL; no reviewer other than
`coderabbitai` holds an open request for changes; and every review thread is
resolved. These four are what the graph checks. GitHub branch protection can
still require an approving review: when `recheck` reports `mergeable:
BLOCKED` with `review_decision: REVIEW_REQUIRED`, `merge` refuses `--admin`
and answers `WITHHELD`. `merge` resolves, after the gate, only the
unresolved threads whose first comment's author is `coderabbitai`, naming
each (path, url) in its report. The engine never resolves a human's
conversation: the owner comments through the same GitHub account, so an
unresolved thread anyone else started makes `recheck` answer `UNSETTLED` and
`merge` answer `WITHHELD` without resolving anything, each listing it
(author, url). A latch comes first, though: if one applies, for example no
approval line names the head, `recheck` answers `LATCHED` instead. If
listing or resolving a thread fails, `merge` answers `WITHHELD` and does not
merge. The approval line's author is not checked, because every agent posts
through one GitHub account. CodeRabbit is advisory: it never decides the
verdict, the graph never waits on it alone, never asks it for a review and
ignores its check-rollup entries, and its `CHANGES_REQUESTED` latches
nothing. A CI watch is issued only while another `checks` entry is
unfinished, but `gh pr checks --watch` blocks until every rollup entry has
finished, CodeRabbit's included. So a watch can run on until CodeRabbit's
entry finishes, capped by the 5-minute timeout per watch. No node pushes a
commit (#463).
Bot-authored PRs (Dependabot) are out of scope: a bot PR carries no changelog
fragment, so the `changelog` CI job is red and `ready-and-wait` answers
`LATCHED`. A bot PR lands by hand instead, after an independent review
approval and once `gh pr checks <pr>` is all green, with
`gh pr merge <pr> --squash --delete-branch` (#459). The second wait
(`recheck`) is why the gate is a decision rather than a chore: it judges the
FINAL SHA and says which one, finds the approval line for that SHA, and reads
every reviewer's own review — a human's `CHANGES_REQUESTED` counts, and does
not clear on a push — so nobody is asked to re-derive CI or review status by
hand. The throwaway worktree `verify` tests in is never built from git's
shared `FETCH_HEAD`, which a concurrent fetch can repoint: the node fetches
the PR head into the named ref `refs/omg-shepherd/pr-<N>/<sha>` and adds the
worktree detached at that SHA, so shepherds on different PRs can run in one
repo. Two runs on the same PR at once are not supported: the worktree
directory is per PR, so step 0 of one removes the other's worktree and the
engine check's EXIT trap deletes the ref they share. An engine-run
`success_check.verify` then fails unless the worktree's HEAD is the PR's
`headRefOid`, and removes the worktree and that run's ref whatever the
check's result. That check runs only after a passing verdict, so on `FAIL`
the node removes its own worktree and ref before it answers. A ref a killed
run left behind is listed by
`git for-each-ref refs/omg-shepherd` and removed with `git update-ref -d <ref>`
(#360). Neither wait polls a condition a clock cannot clear: a review
that requested changes, a run awaiting approval, a conflicting branch and a
head with no approval line are reported as `LATCHED <what>; unblock: <act>`,
which fails the node at once instead of spending the timeout (ADR 0021).
Its merge verdict is deliberately two-valued, `MERGED <sha>` or
`WITHHELD <reason>`, because declining to merge past an unfinished review is
the graph working. But the node does not take its own word for which: it
checks the PR on GitHub against `recheck`'s verdict. After `RECHECKED <sha>`
it passes only if the PR is merged at exactly that SHA, so a denied or
refused merge fails the run; after `UNSETTLED` it passes only if the PR is
still open. So a green run of this graph means the PR landed at the SHA
`recheck` judged, or was deliberately left open after an `UNSETTLED` recheck
— read `merge`'s artifact to see which
(see [LIMITATIONS](LIMITATIONS.md#known-limitations)).

The `auto` equivalent — no hand-written graph, just the goal:

```sh
oh-my-graph auto "implement 'add a --dry-run flag to the run subcommand' in this repo, run make local to check it, review the diff for security and style, then open a draft PR" --input repo=$PWD --verify-cmd 'make local'
```

This isn't a hypothetical case study — oh-my-graph is built this way. Auto
mode itself was developed by dogfooding, and running graphs against this repo
has already caught two real bugs:

- **A validation gap.** An early `dev-review-pr` run against this repo used a
  root node with `handoff: session` (zero parents). It parsed clean and only
  failed at runtime inside the handoff resolver — the validator only rejected
  *more than one* session-parent, not zero. Fixed by tightening the load-time
  check to exactly one parent, so a graph like that now fails fast at load
  instead of mid-run.
- **The silent-terminal progress gap.** A multi-minute `dev → e2e → review →
  pr` run against this repo, with only a start banner and a final ledger,
  looked like a dead shell for most of its runtime. That's exactly why the
  live `▶ / ✓ / ✗ / ↻` feed shown throughout these examples exists.

## Watch a run

Any of the examples above can be watched while it runs, from three angles.

**The live view.** When stdout is a terminal, `run`, `auto` and `resume`
already serve the web live view of the leg they are starting on an ephemeral
`127.0.0.1` port and open it in your browser — the node output feed on the
left, the DAG map colored as nodes pass, cost and elapsed time in the header.
A node that is still running shows the tail of its own claude transcript, so you
can read what it is doing rather than waiting for a verdict — that one panel is
Claude-only, and a Codex node's line carries its state and result but no tail.
`--no-web` turns it off for a run.

To open it yourself — from a second terminal tab, or after the fact — `serve`
takes an optional run id. With no id it is a **dashboard** of every run: one
live mini-DAG card each, in-flight runs first with their state, elapsed, cost
and node counts, settled runs collapsed below. Cards appear and settle live, so
a run started after you opened the page shows up on it, and clicking a card
opens that run's own view at `/run/<id>/`. With an id it goes straight to that
run.

```sh
oh-my-graph serve                    # dashboard of every run, http://127.0.0.1:8642
oh-my-graph serve 20260729-101600    # straight to one run, --port to move it
```

<p align="center">
  <img src="../assets/dashboard.png" alt="oh-my-graph dashboard: a LIVE header with 4 running / 1 gate-paused / 126 passed / 30 failed run chips and a cumulative spend total, an IN FLIGHT row of four live run cards each drawing its own mini-DAG with per-node states — one of them a fan-out whose three parallel nodes are mid-flight — and a collapsed SETTLED group of 159 runs" width="100%" />
</p>
<p align="center"><em>A real dogfood board, captured 2026-08-06 (KST) — a historical snapshot, not today's numbers: every card is a real run of this repository's own development. The <code>$906.1948</code> in the header was cumulative subscription usage across the project's whole development at that moment — not a per-run price, and not free.</em></p>

It binds to loopback only. It is read-only except for one thing: a run paused
at a human gate can be approved or rejected from the page, which shows the
gate's description above the buttons when it has one. Unlike the live view
`run`/`auto` embed, `serve` is the thing you asked for: in a script, a pipe or
CI it still binds the port and serves — it just opens no browser
(`--no-open` opts out on a terminal too), and its output is unchanged.

**The text tail.** No browser, `tail -f` style — useful over ssh or piped
into something else:

```sh
oh-my-graph watch 20260729-101600
```

**After it finishes.** `runs list` is every run newest-first with its cost and
verdict; `show` is one run's per-node ledger:

```sh
oh-my-graph runs list
oh-my-graph show 20260729-101600
```

All four read the same per-run artifacts under `~/.oh-my-graph/runs/<run-id>/`
— a `state.json` snapshot and an append-only `events.jsonl` — which are a
documented, stable contract ([docs/RUN-FEED.md](RUN-FEED.md)), so anything
else you want to point at a run can read them too. Separately, every node runs
with session persistence on: a claude node is an ordinary session in
`~/.claude/projects` from the moment it starts, and a Codex node's `codex exec`
thread id — the `SESSION` column, and `session_id` in both files — is what
`codex exec resume` takes.

### Waiting for everything to settle

A human reads the table above. A **script** waiting for a whole run home to go
quiet reads the exit code of the same command instead, under
`--exit-in-flight`:

```sh
until oh-my-graph runs list --exit-in-flight >/dev/null; do sleep 30; done
```

| exit | meaning | what a loop should do |
|---|---|---|
| `0` | nothing listed is in flight — every run read as `PASS`, `FAIL`, `PAUSED` or `ABANDONED` | stop waiting |
| `4` | at least one listed run is `PLANNING` or `RUNNING` | keep waiting |
| `1` | the corpus could not be read | keep waiting — never declare "done" over something you could not see |

The count is the same `runstatus` derivation the `STATUS` column prints, so the
two cannot disagree, and `ABANDONED` deliberately counts as **not** in flight: a
run whose process died is nothing anyone is working on. That is the half of the
rule a consumer reading `events.jsonl` on its own cannot compute — a dead leg's
`run_started` never gets its `run_finished`, so tailing the stream alone would
wait on a corpse forever ([docs/RUN-FEED.md](RUN-FEED.md#liveness--resumelock-adr-0015)
says as much to any consumer that cannot `flock`). Letting the CLI answer is how
a shell gets the liveness half without reimplementing it.

Two honest limits. The answer is about the runs **this walk could read**: a
directory skipped as unreadable appears only in the coverage line, and one that
has taken its lock but not yet written its first event has no status at all yet.
Both are the shared rule's own limits, not new ones. And nothing here changes
the default — plain `runs list` exits 0 as it always has, so no existing
`set -e` script behaves differently.

For a **single** run whose id you already know, `watch <run-id>` remains the
narrower answer: it returns when that run's `run_finished` event lands. It
cannot see a run that starts after it, and it does not distinguish the outcome
by exit code; `--exit-in-flight` is the whole-corpus form.

## Ambient chat (prototype)

`chat` turns the whole tool into an interactive front end: you talk, and each
turn is *routed* — a conversational turn is answered inline, a task-shaped turn
is planned into a graph and run, exactly like `auto`.

```
$ oh-my-graph chat
> what is the capital of France? answer in one word
Paris
> exit
```

Ask it to *do* something ("add a --version flag and open a draft PR") instead
of asking a question, and that turn is planned into a graph and executed with
the same live `▶ / ✓ / ✗` feed and cost ledger as `auto`. This is an early
prototype of the direction where oh-my-graph is the host and plain language is
the input — type `exit` or Ctrl-D to leave.

# Feature recipes

User-facing recipes for the graph model's optional per-node fields — the full
list of what a node can declare beyond the README's sample. The authoritative
spec for each lives in [DESIGN.md](../DESIGN.md) — linked per recipe.

## Recurring pipelines — write it once

A graph file is your prompt engineering, saved. The careful goal/format/rules
prompt you would otherwise re-type into a chat every morning lives in the YAML
once, and `oh-my-graph run pipeline.yaml` replays it identically on demand —
daily analysis, weekly triage, release checks — on the subscription you already
pay for. Within one run, `handoff: session` keeps the chain's context flowing,
so downstream prompts stay one-liners instead of restating the goal and the
format.

```yaml
name: daily-triage
nodes:
  - id: collect             # the careful goal/format/rules prompt lives here, once
    # what it collects with — undeclared is undelivered, and the two reads it
    # needs are all it gets: no mutating `gh` form is in reach
    allowed_tools: ["Bash(gh issue list *)", "Bash(gh pr checks *)"]
    prompt: >
      Collect today's open issues and failing checks; list each with a
      one-line status.
  - id: analyze
    depends_on: [collect]
    handoff: session        # continues collect's conversation
    allowed_tools: []       # reasons over what collect already put in the session
    prompt: Analyze what you just collected and rank by urgency.
  - id: report
    depends_on: [analyze]
    handoff: session        # the chain keeps flowing
    allowed_tools: []       # the reply IS the report
    prompt: Write the ranked findings up as a short report.
```

One boundary, stated plainly: **runs do not remember each other.** Each run
starts fresh by design
([ADR 0008](adr/0008-cross-run-session-reuse-is-deferred.md) records why
cross-run session reuse is deferred) — day-to-day consistency comes from the
pinned prompts and the `success_check` / `verify` gates, not from Claude
remembering yesterday.

## Inputs from a file (`--input-file`)

A pipeline you replay every day usually takes the same inputs every day. Keep
them in a file instead of retyping `--input` flags. The file is a flat map,
YAML or JSON:

```yaml
# self-dev.inputs.yaml
repo: /work/oh-my-graph
task: add a --json flag to runs list
```

```sh
oh-my-graph run graphs/self-dev.yaml --input-file self-dev.inputs.yaml
```

That binds exactly what `--input repo=/work/oh-my-graph --input task="add a
--json flag to runs list"` binds. Each value is its text as written in the
file: `1.10` stays `1.10`, `0123` stays `0123` and `yes` stays `yes`. A nested
map, a list, a null (an empty `key:` included), a top level that is not a map,
more than one YAML document (a second one after `---`), and a key that appears
twice in the file are refused when the flag is parsed,
before any node runs or any run directory is written:

```
invalid value "self-dev.inputs.yaml" for flag -input-file: invalid --input-file "self-dev.inputs.yaml": key "task" is a list (want a single value)
```

To change one value for one run, pass `--input` too. It overrides every file,
wherever it sits on the command line, and the override is named on stderr by
key and source, never by value:

```sh
oh-my-graph run graphs/self-dev.yaml --input-file self-dev.inputs.yaml \
  --input task="fix the flaky test"
# input "task": --input overrides self-dev.inputs.yaml
```

Repeat `--input-file` to layer files; a later file overrides an earlier one.
The merged values are then checked like `--input` values: `run --dry-run`
reports a missing input the same way.

On `run`, a key the graph's `inputs:` does not declare is bound anyway, with
one warning on stderr per key: the graph's author declared its inputs, so a
key outside them is likely a typo. It names the key and its source
(`--input`, or the file that set it last), never the value, and offers a
declared name that is a near miss. A typo in the file:

```yaml
# self-dev.inputs.yaml
repo: /work/oh-my-graph
tsak: add a --json flag to runs list
```

```
warning: graphs/self-dev.yaml: input "tsak" (from self-dev.inputs.yaml) is not declared in the graph's inputs list; it is bound anyway — did you mean "task"?
```

The warning never changes the exit status; here `task` is still unbound, and
that is what fails the run. `run --dry-run` prints the same line.

`auto` is quieter. The planner saw every bound input and may simply not need
one, so an unused key is no typo signal there: `auto "..." --input repo=$PWD`
prints nothing about `repo` when the plan uses `repo` itself or uses no input
at all. The plan screen (`--plan-only` included) warns only on a near miss of
a name the planned graph declares in `inputs:` or references as `{{ inputs.<name> }}` in
any field the engine interpolates, a reuse citation's `bind:` values included,
and once per key across a goal loop. A slip of the finger:

```sh
oh-my-graph auto "lint this repo and summarize the findings" --input reop=$PWD --plan-only
```

```
warning: ~/.oh-my-graph/plans/<id>/graph.json: input "reop" (from --input) is not declared in the graph's inputs list; it is bound anyway — did you mean "repo"?
```

That line appears because the plan's prompts say `{{ inputs.repo }}`. A plan
that declares and references no input prints nothing for any key.

The file is read once, at launch. The merged values are saved in the run's
`state.json`, and `resume` takes them from there. Editing
`self-dev.inputs.yaml` before a `resume --retry-failed` (or a gate decision on
a graph that has one) changes nothing for that run, and `resume` has no
`--input-file` flag.

## Running a node as your own subagent (`agent:`)

Add `agent: <name>` to a node and it runs as one of your existing Claude Code
subagents instead of plain `claude -p` — the review node runs as *your*
`code-reviewer`, with its system prompt, its tools and its model. It is a Claude
Code mechanism, so a graph declaring it is refused at load under `--runtime
codex`, before anything spends:

```yaml
  - id: review
    depends_on: [e2e]
    permission_mode: plan
    agent: code-reviewer      # must exist in ~/.claude/agents or .claude/agents
    prompt: "Review the diff. e2e said: {{ artifacts.e2e | inline }}"
```

The name is resolved by `claude` itself against `~/.claude/agents` and
`<cwd>/.claude/agents`, so there is nothing to register with oh-my-graph and no
copy of your agent definitions to keep in sync.

Two things to know:

- **A name that doesn't resolve fails the node.** It does *not* quietly fall
  back to plain claude — a review node silently running as generic claude would
  produce a plausible-looking review that isn't the one you asked for. The
  failure carries `claude`'s own message, which lists the agents you *do* have.
- **oh-my-graph doesn't reconcile tools, and hasn't measured what does.** If the
  subagent's own `tools:` and the node's `allowed_tools` disagree, the CLI
  decides, and this project makes no claim about how — assume the subagent's
  grant wins. Both files are yours, so this is a usability question; it's why
  `agent:` is rejected on auto-planned nodes, where it would be a safety
  question instead.

Spec:
[DESIGN.md § Node-as-subagent](../DESIGN.md#node-as-subagent-agent--hand-written-graphs-plus-coordinator-auto-mapping).

## Parallel edit lanes with git worktrees (`worktree:`)

By default every node runs in the working tree you invoked oh-my-graph from —
fine for read-only fan-out, but nodes that *edit* would race each other there
(and could sweep your own untracked files into their commits). Give each edit
lane a worktree name and the engine isolates it:

```yaml
nodes:
  - id: dev-a
    worktree: lane-a          # created once per run, off your repo's HEAD
    prompt: Implement feature A and commit.
    allowed_tools: [Read, Edit, Write, "Bash(git *)"]

  - id: review-a
    depends_on: [dev-a]
    worktree: lane-a          # same name -> the same checkout dev-a edited
    permission_mode: plan
    allowed_tools: [Read, "Bash(git diff*)"]
    prompt: Review the diff in this worktree.

  - id: dev-b
    worktree: lane-b          # different name -> its own checkout, edits in parallel
    prompt: Implement feature B and commit.
    allowed_tools: [Read, Edit, Write, "Bash(git *)"]
```

- Each unique name becomes one `git worktree add` under
  `~/.oh-my-graph/runs/<run-id>/worktrees/<name>`, on a fresh branch
  `omg/<run-id>/<name>` off the invocation repo's HEAD — never inside your
  checked-out tree. All nodes sharing the name share that checkout (a lane's
  dev → e2e → review runs in one place); different names edit fully in
  parallel. A node's `success_check.verify` runs in its worktree too.
- Nodes without `worktree:` behave exactly as before. `worktree` and `cwd`
  are mutually exclusive (rejected at load), and the name must be a single
  safe path element — it doubles as a directory and a branch segment.
- At run end the engine removes what it created **without ever losing work**:
  a branch that gained commits is kept (only the worktree directory is
  removed, and the retention is printed), and a worktree holding uncommitted
  changes is left in place entirely. Pick up a lane's result with
  `git merge omg/<run-id>/<name>`, cherry-pick it, or open a PR from the
  branch.
- Auto-planned (`auto`) nodes may not set `worktree:` — an unreviewed plan
  doesn't get to create checkouts and branches in your repository.

Spec:
[DESIGN.md § Worktree isolation](../DESIGN.md#worktree-isolation-worktree--hand-written-graphs-only).

## Artifact fan-out vs session chain (`handoff`)

Edges say *when* a node runs; `handoff` says *what* it inherits from its parent.

|                    | `artifact` (default) | `session` |
|--------------------|----------------------|-----------|
| The child inherits | the parent's **final reply**, persisted to `~/.oh-my-graph/runs/<run-id>/<node-id>.out` and substituted wherever `{{ artifacts.<id> }}` appears — the file path by default, the reply text itself with the `\| inline` filter | the parent's **session**, resumed by the selected CLI (claude `--resume`, or the parent's thread through `codex exec resume`): everything the parent read, did and concluded, not just its reply. The conversation, not the configuration — `allowed_tools`, `permission_mode`, `agent`, `cwd` and `budget_usd` are always the child's own |
| Parents allowed    | any number — fan-in and fan-out belong to artifact | exactly one `claude-run` node (a root, a fan-in or a gate parent is rejected at load time), sharing the parent's `cwd`/`worktree` — `lint` warns on a mismatch |
| Session shape      | each node is a fresh session | a sequential chain continuing one conversation |

Why it matters: with `artifact`, context the parent didn't put into its final
reply is gone — the child starts cold. With `session`, the child picks up
mid-conversation, so a tight pipeline (implement, then test what you just built)
needs no re-explaining. Session children still write their own `prompt` — what
they inherit is the context, not the instructions.

Note the split: the graph *file* is what you reuse **across** runs, while
`session` carries context **within** one run. Runs never remember each other —
every run starts every node fresh by design
([ADR 0008](adr/0008-cross-run-session-reuse-is-deferred.md)). The two
shapes side by side:

```yaml
  # artifact: fan-out — both reviewers read dev's final reply, in parallel
  - id: dev
    prompt: Implement the change and summarize what you did.
  - id: review-security
    depends_on: [dev]                 # handoff: artifact is the default
    permission_mode: plan             # read-only: parallel nodes share one tree
    prompt: "Security-review this summary: {{ artifacts.dev | inline }}"
  - id: review-style
    depends_on: [dev]
    permission_mode: plan             # read-only: parallel nodes share one tree
    prompt: "Style-review this summary: {{ artifacts.dev | inline }}"
```

```yaml
  # session: a chain — each child continues the same conversation
  - id: dev
    prompt: Implement the change.
  - id: e2e
    depends_on: [dev]
    handoff: session                  # resumes dev's session
    prompt: Now test what you just built and report PASS or FAIL.
  - id: summarize
    depends_on: [e2e]
    handoff: session                  # the chain continues
    prompt: Summarize what was built and how the tests went.
```

A `handoff: session` node must have **exactly one** parent, and that parent
must be a `claude-run` node — a root has no session to resume, a fan-in
can't merge sessions, and a gate never records one; all three are rejected
at load time (use `artifact` there). And although two siblings each
resuming the same parent *validates* — the one-parent rule is checked per
child — that forks one conversation into two parallel continuations, which
is a footgun, not a pattern: fan-out belongs to `artifact`.

Two more truths of the chain shape, both surfaced by `lint`: a **retried**
session node does not resume — `retry` always starts the attempt fresh, the
retried attempt's ledger detail — when it passes — says `retry started
fresh — parent session not resumed`, and `lint` warns on the combination — so either write the
child's prompt to still make sense cold, or keep `retry` off a session
chain. And a session child belongs in its parent's `cwd`/`worktree` —
claude's session lookup is project-directory-scoped, so `lint` warns on a
mismatch.

Spec:
[DESIGN.md § Handoff](../DESIGN.md#handoff--artifact-default-session-opt-in-committed).

## Budgets (`budget_usd`)

`budget_usd` caps what a node may cost. Once the node finishes, its actual cost
is compared against the budget; spending more than it declared fails the node
exactly like a failed `success_check` — the ledger row reads `FAIL` with the
budgeted-vs-actual overage, and by default the run halts so no dependent spends
on top of it. Omit `budget_usd` (or set it to 0) and nothing is enforced. A
positive one is refused at load under `--runtime codex`, which reports no USD to
enforce it against.

```yaml
  - id: e2e
    prompt: Run the suite and report PASS or FAIL.
    budget_usd: 0.50
```

`budget_usd` is enforced two ways. **Live:** it is passed to the node as `claude
--max-budget-usd`, so claude aborts the run itself the moment its own spend
crosses the budget — a real mid-run kill, per node. **Post-hoc backstop:** that
abort can only stop the *next* call (one in-flight turn can still overshoot), so
the final cost is re-checked at exit and an over-budget node fails the run. A
post-hoc-overspent node's output is persisted *before* the verdict, so it still
leaves its `.out` artifact to inspect; a live-killed node was interrupted before
a result existed, so it leaves none. Budget failures are **not** retried unless
you explicitly ask (`retry: { on: [budget_exceeded] }`) — retrying an
over-budget node spends that money again, so it is never implicit. Passing nodes
show their remaining headroom in the ledger's `DETAIL` column.

The same fact is also on the other scale, in `COST(USD)`. In a run where any
node declares a budget, each budgeted node's cost cell states the **share** of
its budget the spend used — `0.4900 (98%)` — so "one bad run from failing" is
scannable down the column on the run that *passed*, not only in the FAIL detail
on the run after it. An absolute delta cannot be scanned that way: $0.02 left
is one bad run against a $2.00 budget and barely started against a $200 one.
The share is floored, never rounded, so a node that came in under budget never
reads 100%; it is printed regardless of verdict, so a node that failed its
`success_check` at 40% of budget still shows where its money went. A graph
where no node declares a budget pays nothing for the feature: no annotation,
and no blank column.

What remains is sub-call and cross-node accounting — see
[Known limitations](LIMITATIONS.md#known-limitations).

Spec: [DESIGN.md § Execution engine](../DESIGN.md#execution-engine).

## Evidence and retry (`success_check` / `retry`)

`success_check` is evidence-grounded gating: `exit_zero`, `result_min_bytes` (a
floor on how many bytes the node *said*), `result_matches` (a regex over what
the node *said*) and `verify` (a command the **engine** runs and judges), judged
in that order. Which of those a node declares is what decides the qualifier its
`PASS` row earns — see [Reading the
ledger](#reading-the-ledger--what-a-pass-says).

**A floor on the reply's length (`result_min_bytes`).** A node's artifact is
only its final assistant message. A node that wrote its report earlier in the
session and closed with "the report is above." hands its dependents that one
sentence, and a `result_matches` can still pass on it. `result_min_bytes` fails
the node when that final reply, the same string `result_matches` reads, is
shorter than the given number of bytes:

```yaml
  - id: report
    prompt: |
      Write the full report. Your final reply is the whole artifact the next
      node receives, so put the entire report in it, not a pointer to it.
    success_check: { exit_zero: true, result_min_bytes: 200 }
    retry: { max: 1, on: [result_mismatch] }
```

It is a non-negative integer counted in bytes, not characters. `0` or unset
means no minimum, and a negative value is refused at load. A miss reads
`failed success_check result_min_bytes: result is 51 bytes, below the minimum
of 200` and never quotes the reply. It carries the same retry cause as a
`result_matches` miss, `result_mismatch`, so `retry.on`, the retry's quote of the
previous reply and a `feedback:` loop treat it exactly like one. Like
`result_matches` it measures what the node said, so a PASS it decides is
`self-reported`.

**A node that fails keeps its own account of why.** The engine's summary of a
failure is one capped line — and for the commonest failure of all, a
`result_matches` miss, that line is `result did not match /<re>/`: zero bytes of
what the node actually said, after you paid for it. The node's full reply is
persisted to `<run-dir>/failed/<node-id>.out` (head-and-tail capped, with the
cut stated in the file). It is deliberately **not** an artifact — no
`{{ artifacts.<id> }}` resolves for a failed node and no `handoff: session`
child can resume one; it is the node's own account, in its own subdirectory.

A retried attempt is then not a blind re-spawn: when a check judged the previous
attempt, the retry's prompt carries that attempt's own reply — one attempt deep,
never accumulating, nonce-fenced and byte-bounded, and never quoting the check
itself (feeding a `result_matches` regex back would teach the cheapest possible
pass, which is to print whatever it matches). A cause that rendered no verdict
on the reply — a spawn error, a blown budget, a verification that could not be
*completed* — carries nothing, and a `handoff: session` retry still starts cold
and says so. This is on by default and it costs money: up to roughly 2k tokens
of quoted reply per retry of a judged failure, bounded and flat, never
compounding
([ADR 0020](adr/0020-a-retry-carries-the-attempt-it-is-repeating.md)).

`retry.on` filters over a closed set of seven causes — `nonzero_exit`,
`run_error`, `timeout`, `output_error`, `budget_exceeded`, `verify_failed`,
`result_mismatch` — rejected at load if you misspell one. `timeout` is separate
from `run_error` on purpose: a node killed by its own bound is the one failure
that always spends its whole budget before dying, so retrying it costs another
full timeout, and that must be a decision you make rather than one you inherit
by asking for spawn-failure retries
([ADR 0024](adr/0024-a-timeout-is-its-own-cause-not-a-run-error.md)).

Spec:
[DESIGN.md § Success checks](../DESIGN.md#success-checks--evidence-grounded-verification-v11).

## Per-node timeouts (`timeout`)

`timeout` is a per-node wall-clock bound replacing the 20-minute default, for
nodes whose legitimate work runs long. A node killed by it fails with cause
`timeout`, which `retry.on` treats as its own cause for the reason above.

Spec: [DESIGN.md § Execution engine](../DESIGN.md#execution-engine) ·
[ADR 0007](adr/0007-per-node-execution-limits.md).

## Bounded review loops (`feedback:`)

A review loop without unrolling it: when a reviewer node fails its judgment,
`feedback: { rerun: impl, max: 2 }` re-runs the path from `impl` back to the
reviewer, handing the findings to the re-run as `{{ feedback.review }}` (empty
on the first pass) — at most `max` times, every round priced in the ledger.

```yaml
  - id: impl
    prompt: |
      Implement the change.

      Reviewer feedback from the previous round follows — it is empty on the
      first pass. If present, address every point before anything else:
      {{ feedback.review }}

  - id: review
    depends_on: [impl]
    permission_mode: plan
    allowed_tools: [Read, "Bash(git diff*)"]
    prompt: "Review the diff. Reply CLEAN, or FINDINGS: and what is wrong."
    success_check: { exit_zero: true, result_matches: '^CLEAN' }
    feedback: { rerun: impl, max: 2 }
```

The token goes in the **re-run** node's prompt, not the declarer's: `lint`
skips the declarer when it looks for the quote, because the node that has to
read the findings is the one being re-run. `exit_zero: true` is spelled out for
the same reason it is everywhere else — a `result_matches` (or a
`result_min_bytes`) written alone drops the exit-code guard the node had for
free.

Demo: `graphs/review-loop.yaml`. Spec:
[DESIGN.md § Execution engine](../DESIGN.md#execution-engine) ·
[ADR 0010](adr/0010-a-feedback-edge-is-a-bounded-runtime-rerun-not-a-static-cycle.md).

## Reusable node shapes (`use:` fragments)

A node says `use: e2e-verify` and is spliced, at load time, from a fragment file
in the graph's own `fragments/` sibling directory, binding the
fragment's declared substitution points with `with:` — the proven prompt, tool
grant and `success_check` live once, upstream, so the next fix to a shared shape
is one edit instead of a hand-sweep across every copy. The resolved graph is
indistinguishable from a hand-written one. Shipped shapes are in
`graphs/fragments/`.

A fragment declares either `node:` — one node — or `nodes:` plus `exit:`, a
whole subgraph the citing node stands in for (ADR 0027); and a fragment's own
node may itself carry `use:`, bounded at three citation hops (ADR 0029).

That single location is the whole rule, so **where you keep a graph file decides
whether it can cite anything** — spelled out in
[docs/INSTALL.md](INSTALL.md#what-oh-my-graph-init-unpacks).

Spec:
[ADR 0013](adr/0013-a-fragment-is-a-load-time-node-splice-not-a-runtime-concept.md) ·
[ADR 0027](adr/0027-the-reusable-unit-is-a-loop-not-a-node.md) ·
[ADR 0029](adr/0029-a-fragment-may-cite-a-fragment.md).

### Holding a change to its design (`drift-review`)

`graphs/drift-review.yaml` checks whether a change still does what a design
document says, then settles every gap it finds (#386). It is two `use:` nodes
and five sessions, each a fresh one that hands on an artifact:

- `drift` cites `drift-check`, two nodes. `baseline` is the part with no
  model: the engine itself runs your `baseline` command as the node's
  `verify:` and judges its exit code, so a failure stops the run before any
  model judges drift. Then `check`, read-only, diffs `base..head` against the
  design and judges only the `llm` requirements. It answers `NO_DRIFT`, or
  `DRIFT:` with a JSON list naming, for each gap, the requirement it violates
  (`unlisted` when none covers it) and the commit behind it. It never hears the
  authors' reasons, so it can't explain the drift away.
- `nego` cites `drift-nego`. `interview` reads each named commit and speaks for
  its author. `rule` gives every item fix-code, amend-design or
  accept-deviation, and never edits. `fix` applies the fix-code items, commits
  them in `repo` on whatever branch is checked out there, and passes only when
  the engine's own run of `<baseline> && <verify>` does. The baseline goes
  first, so a `fix` that edited the design, the requirements or the lock stops
  the run even if your suite passes.

The `requirements` file holds one requirement per line, `#` comments and blank
lines ignored:

```text
# ID | measure   | source       | check                         | text
R1   | invariant | DESIGN.md:12 | test -f LICENSE               | the repo ships a licence
R2   | llm       | DESIGN.md:40 | handoff-default               | artifact handoff stays the default
```

Every entry has exactly five fields, so no field may hold `|`: an `invariant`
that needs a pipeline puts it in a script file and calls that. An
`invariant`'s `check` is a shell command that exits 0 when it holds; an
`llm`'s is a short name for the model to judge. `scripts/drift-baseline.sh
<design> <requirements-file> <lock-file> [head]`, the shipped `baseline`
command, checks that `head` is the checked-out commit, then the lock, then
this format, then every `invariant`. The lock must pin **both** the design and
the requirements by sha256, under the same paths you pass the script, and
**you** own it: the script only verifies it and never writes it. Create it,
and re-create it whenever you change either file, from `repo`'s root:

```sh
sha256sum DESIGN.md requirements.txt > drift.lock
```

A ruling with any amend-design item **fails `rule` and stops the run** before
`fix`. Changing the design is your call, so read the ruling in `rule`'s
artifact, amend the design or don't, and run again. To tell that stop from a
real failure: the run shows FAIL at `nego/rule`; open that node's output
(`~/.oh-my-graph/runs/<run-id>/failed/nego~rule.out`, or via `show`) and its
first token is `AMEND_DESIGN`. When the check finds no drift, the three `nego`
nodes still run and each answers at once.

```sh
oh-my-graph run graphs/drift-review.yaml --input repo="$PWD" \
  --input design=DESIGN.md --input base=main --input head=HEAD \
  --input verify="make check" --input requirements=requirements.txt \
  --input baseline="sh /path/to/oh-my-graph/scripts/drift-baseline.sh DESIGN.md requirements.txt drift.lock"
```

The `baseline` command names the design first; the graph appends `head` to it
for `drift/baseline` (not for `fix`, whose commits move HEAD). `head` must be
the commit checked out in `repo`, so pass `HEAD`. All seven inputs are
required, `head` included, because a graph has no input defaults. Make `verify` a `make` command, since `fix` may run only `git` and
`make`. **Cost:** about five Claude sessions (one tiny baseline, one check, one
interview, one ruling, one fix) plus two runs of `baseline` (before the
check, and again ahead of `fix`'s evidence) and one of `verify`.
Three of them are short when there is no drift, and only the baseline runs when
the baseline fails.

## Human gates and failure salvage

- **`type: gate`** — the node spawns nothing and pauses the run for human
  approval, continued with `oh-my-graph resume <run-id> --approve <gate-id>`
  (or `--reject`), from the terminal or straight from the live view. A fresh
  `run` can pre-approve one by exact id — `run <graph.yaml> --auto-approve
  <gate-id>`, repeatable — and every gate not named stops the run with a
  resumable snapshot and exit code 2 (#285). `auto` has no such flag, because a
  planned graph cannot contain a gate.
- **`resume <run-id> --retry-failed`** — re-executes only a failed run's failed
  and cancelled nodes, keeping every passed node's artifact for its dependents.
- **`graphs/gated-dev.yaml`** — the shipped graph that pairs engine evidence
  with a human gate (#345): implement, an engine-verified e2e, a gating review
  with one repair round, then `approve-publish` pauses before the PR. A
  read-only `check-head` refuses to publish a HEAD other than the one the last
  passing review saw; rejecting ends the run unpublished. Copy it rather than
  adding a gate to a plan by hand.

### Saying what approving means (`description:`)

A gate can carry one `description:` line. It is printed wherever you decide
the gate, so the pause says what you are approving, not just the gate's id
(#346):

```yaml
inputs: [ticket]
nodes:
  - id: build
    prompt: Build the release for {{ inputs.ticket }} and summarize it.
    allowed_tools: [Read, "Bash(make *)"]

  - id: approve
    type: gate
    depends_on: [build]
    description: "ship {{ inputs.ticket }} from {{ artifacts.build }}?"

  - id: ship
    depends_on: [approve]
    prompt: Publish the release for {{ inputs.ticket }}.
    allowed_tools: [Read, "Bash(make *)"]
```

`run release.yaml --input ticket=T-42` pauses with the description rendered
into the pause block:

```
Paused at gate "approve" (ship T-42 from /Users/you/.oh-my-graph/runs/<run-id>/build.out?). Resume with:
  oh-my-graph resume <run-id> --approve approve
  oh-my-graph resume <run-id> --reject approve
```

Approving echoes the same text back before the leg starts:

```
$ oh-my-graph resume <run-id> --approve approve
approved gate approve: ship T-42 from /Users/you/.oh-my-graph/runs/<run-id>/build.out?
Resuming run "<run-id>" (gate "approve" approved)
```

`--reject` prints `rejected gate approve: …` the same way. The same text is
recorded as `gate_description` on the gate's record in `state.json`, so the
run's history says what was approved. A bare `resume <run-id>`, a wrong gate
id and `--retry-failed` on the paused run also name the gate with its
description in parentheses.

What it may say:

- `description:` is valid on `type: gate` only. On any other node the graph
  fails to load, and `auto` never writes one.
- `{{ artifacts.<id> }}` with no filter renders the artifact's **file path**,
  which you can open. `{{ inputs.<name> }}` renders your `--input` value.
  Nothing else is admitted.
- `oh-my-graph lint` refuses `{{ artifacts.<id> | inline }}`, any
  `{{ feedback.<id> }}`, `{{ self.previous }}` and `{{ self.timeout }}`,
  because each would print a model's reply, or a number that is true of no
  process, where you approve. It also refuses a reference that cannot
  resolve. `lint`, `run`, `run --dry-run` and `resume` all refuse such a
  description when the graph loads, before any node runs, so nothing is
  spent.
- The printed text is always **one line**. Newlines and tabs become a single
  space, and terminal escape sequences, control characters, Unicode format
  characters (bidi controls, zero-width characters) and the line and
  paragraph separators are stripped, so an input value cannot repaint the
  prompt you approve from.
- The web live view shows the description above the paused gate's
  approve/reject buttons, in the single-run view and on the dashboard's run
  pages. It is the same line the pause printed, stored in `state.json` when
  the run paused, and a decision made from the page records exactly that line.

Spec: [DESIGN.md § Gate nodes and resume](../DESIGN.md#gate-nodes-and-resume-v11).

## Session limits pause, not fail

This one holds on both runtimes ([What `--runtime codex`
changes](#what---runtime-codex-changes)).

When your subscription hits its limit mid-run — Claude's session limit or
Codex's usage limit — the limited node is not
marked failed: the run stops launching new work, lets in-flight nodes finish,
and exits with code 2 and a hint like `Resume after 5:20pm with: oh-my-graph
resume <run-id> --retry-failed` — which later finishes exactly the work that
never ran. If the run carries build evidence the hint appends `--verify-cmd
'<your command>'`, because a resumed leg re-supplies it instead of reading it
back off disk; the printed command is still the whole command — quoted so that
pasting it runs what it says, and followed by `--verify-timeout D` if you bound
the check with one. Detection is
honest string-matching on the CLI's message — one pattern per runtime, because
nothing in the stream oh-my-graph parses tells a limit apart by type: Claude
gives the limit no envelope subtype, and Codex's `turn.failed` is its ONE
terminal-failure record, so the field is typed and the value is prose — so an
unrecognized wording safely degrades to an ordinary failure that the same
command still salvages. A Codex
pause prints its reset time the same way, in the CLI's own words (the CLI
writes `try again at Sep 13th, 2026 10:04 PM`; the hint prints
`resets Sep 13th, 2026 10:04 PM`) — carried, never turned into a clock,
because it names no timezone.

The pause also says **why**, from a record the run keeps in `state.json`
(`limit_pause`: the limited node ids, the CLI's message, the time —
[RUN-FEED](RUN-FEED.md#statejson--the-snapshot), #358). The hint's first line
carries the CLI's message, cleaned for the terminal — `Session limit reached
(resets 5:20pm): <the CLI's message>`, then `Resume after 5:20pm with:` and
the same command. `runs list` prints a line under that run's `PAUSED` hint:

```
  paused on a usage limit at <node ids>: <the CLI's message>
```

and `resume --approve`/`--reject` on such a run, which has no gate to decide,
refuses with `run "<run-id>" is paused on a usage limit at <node ids>: <the
CLI's message>, not at a gate (resume it with --retry-failed)`. The status is
still `PAUSED` and every exit code is unchanged; the record is display only,
and the next resumed leg clears it.

Spec: [ADR 0009](adr/0009-a-session-limit-is-a-pause-not-a-failure.md).
