# ADR 0047 — A planned node's Edit and Write reach only the directory it runs in

Decision needed: should planned nodes get Edit/Write scoped to the directory they run in, with unscoped forms refused (A); stay unscoped with only a launch warning and a post-run report (B); or get A plus a repeatable `--allow-edit-outside <path>` flag that widens the scope (C)? Choosing A or C means planned nodes that hold Edit or Write stop running under `auto`, because under `auto` the scoped rule did not stop an out-of-scope write (F1, F3, measured); they run under `acceptEdits` (recommended) or `dontAsk`. Separately: should the run-root deny ship on its own first, since it refused Edit and Write under `auto` too (F4, measured 12/12: with the run dir inside the working dir 6/6 across `auto`, `acceptEdits` and `dontAsk`, where only the deny can refuse; outside it `auto` 2/2, `acceptEdits` 2/2, `dontAsk` 2/2)?

**Status:** Proposed. No code exists. This record frames a decision for the
captain; §4 recommends one option, and that is a recommendation, not a
decision. §5 lists the tests the implementation owes and the measurements
still owed before Accepted.

**Date:** 2026-10-22

**Revised:** 2026-12-29. Re-addressed to `e36d884`. §5.5 adds the 2026-11-13
and 2026-12-29 measurements; F3 with Edit, F4 and F5 are now measured. F5
changes §1.4: the codex sandbox allows all of `/tmp`, not just the workspace.
§4 now settles the permission mode, the run-root deny, widening, the plan
screen wording and codex.

**Issue:** [#365](https://github.com/jitokim/oh-my-graph/issues/365). A planned
node that holds `Edit` or `Write` may write any file the operator's uid can
reach, and the only file anything checks afterwards is the `--verify-cmd`
script ([#363](https://github.com/jitokim/oh-my-graph/issues/363)).

**Where the addresses point.** Every `file:line` below points at
`e36d884918035972a88b1729d3071b1ecb7b21a0`, the `main` this branch
(`docs/adr-0047-scoped-edit`) now contains, and was read at that commit on
2026-12-29. The ADR was first written on 2026-10-22. Code that does not exist
yet is named by file **and** function and marked *not yet existing*, because
the line goes stale when the diff lands and the name does not. Constants, flags and fields this ADR introduces are marked
*chosen*: they are design choices, not measurements. A sentence about what
Claude Code or Codex does is a claim about that CLI, not about this
repository, and says so.

## 1. Context

### 1.1 The gap

Layer 0 of the ceiling is the declaration bound: a planned node may name only
the tools in `plannedToolAllowlist`
(`internal/coordinator/coordinator.go:73-76`). That list holds `Edit` and
`Write` as bare names. `validatePlannedNodeTools` checks exact membership
(`internal/coordinator/coordinator.go:1895`), so a planner may write `"Edit"`
and nothing more specific. Nothing narrows the bare name later.
`toolPolicyFor` (`internal/coordinator/coordinator.go:985`) copies
`node.AllowedTools` into the policy unchanged (`:987`). A bare `Edit` grant has
no path in it, so a node holding it may edit any file the operator can.

Planned nodes cannot choose where they run. `validatePlannedNodeCwd`
(`internal/coordinator/coordinator.go:1653`) and `validatePlannedNodeWorktree`
(`:1871`) refuse both fields. The planner prompt says every node runs in the
directory oh-my-graph was invoked from (`:2682`). The runner sets
`cmd.Dir = spec.Cwd` (`internal/runner/cli.go:393`), and for a planned node
`Cwd` is empty, so the process inherits the invocation directory.

**This differs from the issue's framing.** No planned node has a worktree. Only
a hand-written node can declare `worktree:`. Fragments spliced through reuse
add no write tools either: they are limited to `Read`, `Glob` and `Grep`
(`internal/coordinator/reusecatalog.go:49`).

### 1.2 The ceiling layers, and where a path scope would sit

`toolPolicyFor`'s comment (`internal/coordinator/coordinator.go:926-930`) lists
the run-time layers. Layer 0 is the declaration bound described in §1.1.

| Layer | Mechanism | Granularity today |
|---|---|---|
| 0 declaration | `validatePlannedNodes` (`:1157`) → `validatePlannedNodeTools` (`:1885`) | exact string in `plannedToolAllowlist` |
| 1 isolation | `--setting-sources ""` (`internal/runner/claude_protocol.go:105-106`) | all of the user's settings, or none |
| 2 grant | `--allowedTools` (`claude_protocol.go:114-115`) | the permission rule exactly as the node declared it |
| 3 narrowing | `--tools`, bare names via `narrowedToolsFor` (`coordinator.go:1033`) | tool name; scope dropped by `toolName` (`:1070`) |
| 4 MCP | `--strict-mcp-config` | all MCP servers, or none |
| 5 residual | `--disallowedTools` from `deniableTools` (`coordinator.go:110`) | bare names only (rationale at `:86-96`) |

ADR 0032 (`--accept-loaded-user-config`) removes layers 1 and 4 for a whole run
(`coordinator.go:993-996`). With layer 1 gone, the operator's standing
permission grants load again, and layer 2 goes back to being a declaration
instead of a limit (`:982-984`).

**A path scope would be a layer-2 rule.** Layer 3 can't carry one, because
`--tools` takes names. Layer 5 can't either, because a deny rule beats every
allow rule (F4 measured this for an `Edit(...)` path deny). That means "deny
everything except `./`" cannot be written, since it would also deny `./`.
Layer 0 decides whether the planner may spell the scoped form. Layer 2 is where
it becomes argv.

### 1.3 How the claude runtime receives tools

`buildArgs` joins `policy.AllowedTools` with commas into one argument:
`--allowedTools <rule>,<rule>` (`internal/runner/claude_protocol.go:114-115`).
The rules pass through verbatim, with no parsing or rewriting.

**Would a path-scoped rule survive validation today?**

- **Hand-written graphs:** yes. `internal/graph` does not inspect
  `allowed_tools` strings; the field is a plain `[]string`
  (`internal/graph/graph.go:316`). One shipped graph already uses the form.
  `gated-dev`'s publish node holds `Edit(./.omg-pr-body.md)`, and
  `internal/graph/shipped_graphs_test.go:1136-1143` pins it and refuses any
  unscoped Edit or Write there.
- **Planned graphs:** no. `"Edit(./**)"` is not an exact member of the set, so
  `validatePlannedNodeTools` refuses it (`coordinator.go:1894-1898`). A scoped
  form gets through layer 0 only if the allowlist names it.

**Claim about Claude Code, not this repo:** its documented permission syntax
accepts path-scoped `Edit(...)` rules. `./path` (or a bare relative path)
resolves against the working directory, `//path` is absolute, `~/path` is
under home, and `**` matches recursively. The documentation also says an
`Edit` rule covers every built-in file-editing tool, Write included. This repo
has measured part of that at claude CLI 2.1.295 (§5.5 F2, F3, F4, F6). F4
measured Edit-covers-Write for a **deny** rule: one `Edit(//<abs>/**)` deny
also blocked Write. For an **allow** rule it is still unmeasured, which is why
A lists `Write(./**)` beside `Edit(./**)` (F2 measured `Write(./**)` on its
own). DESIGN.md says so of the one scoped rule it ships: "spelled from the
documented syntax and not measured" (`DESIGN.md:202-203`).

**The permission mode decides what an out-of-scope call becomes.** A scoped
allow rule only pre-approves calls inside the scope; it does not deny the
rest. A call no rule matches meets the permission mode. Under `dontAsk` it is
denied. Under `auto`, the default (`internal/schedule/scheduler.go:67`), it
goes to the CLI's classifier, which decides then and there (ADR 0034). Deny
rules are evaluated before the classifier
(`docs/adr/0034-an-unmatched-tool-call-meets-a-classifier-not-a-dead-ask.md:193`),
and F4 measured that for a path deny under `auto`.

**Under `auto`, a scoped allow is not a limit.** It narrows what is
pre-approved, not what is possible. Measured at claude 2.1.295 (§5.5): the
classifier let out-of-scope writes through in October (F1 3/3, F3 Write 1/1)
and in both 2026-11-13 rounds (relative, absolute and new-file writes all
landed outside). The one refusal under `auto` without a deny rule was an edit
through a symlink pointing outside (2026-11-13 case D, and 2026-12-29 S6), and
that refusal is the CLI's, not the classifier's: the CLI itself refuses an Edit
through a symlink that resolves outside the working directory (S5 was refused
under `acceptEdits`, where no classifier runs). So the
classifier is not a path limit.

A planned node may also set `acceptEdits`, because only `bypassPermissions` is
refused (`coordinator.go:1280-1283`). Under `acceptEdits` the out-of-scope
write was denied every time it was tried: F1 3/3, F3 Write 1/1, F3 Edit 1/1
(2026-12-29). Under `dontAsk` it was denied every time too: F1 1/1, 2026-11-13
cases G and I, and 3/3 in the re-measurement. F6 is measured as well (same
CLI): a Bash call that matches no allowed pattern was denied under
`acceptEdits` 2/2, returning in 7-9 s with no hang in `-p` mode, and under
`dontAsk` 1/1; under `auto` it ran.

### 1.4 What the codex runtime enforces

Codex never sees `allowed_tools`. `buildArgs` passes
`--sandbox CodexSandbox(spec.PermissionMode)`
(`internal/runner/codex_protocol.go:65`). That maps `plan` to `read-only`,
`bypassPermissions` to `danger-full-access`, and every other mode to
`workspace-write` (`:86-95`). A planned node can never get
`bypassPermissions`, so every planned codex node runs under `read-only` or
`workspace-write`.

Since October, the engine also prepares a `workspace-write` node's Go
environment (#457). `prepareChildEnv` (`internal/runner/codex_protocol.go:132-163`)
creates `.oh-my-graph-go/cache` and `.oh-my-graph-go/tmp` inside the node's
working directory and sets `GOCACHE` and `GOTMPDIR` to them. And the planner
prompt for a codex run gains paragraphs that the repo's own comments justify by
the sandbox: no planned commit, because `.git` is read-only
(`internal/coordinator/codexruntime.go:20-25`), and no server tests in a node,
because sockets are denied (`:42`, `:65`). Neither paragraph says anything
about where a node may write.

The plan screen shows the sandbox. It prints `[sandbox: <mode>]` in place of
`[tools: …]` for each codex node (`cmd/oh-my-graph/main.go:1562-1565`), and
prints the mapping line `codexSandboxLine` (`:1667`, printed at `:1694` and at
`cmd/oh-my-graph/resume.go:716`). Nothing on it says where a
`workspace-write` node may write.

**Measured (F5, 2026-12-29, codex-cli 0.171.0):** under `workspace-write`, with
the engine's own argv, a shell write to `./inside.txt` succeeded; a write
under `$HOME` failed with "read-only file system"; a write to a sibling
directory under `/tmp` and a write to `/tmp/omg-f5-tmp-*` both succeeded. So
the sandbox scopes writes to **the workspace plus all of `/tmp`**, not to the
workspace alone. It covers every command the agent runs, not just a file
tool.

What that means:

- A codex node cannot write `$HOME`, so it cannot reach the operator's
  dotfiles, or the run directory at its default place `~/.oh-my-graph`.
- A codex node **can** write any other tree under `/tmp`: another worktree
  (this team keeps lane worktrees at `/tmp/w-*`), or a `--verify-cmd` script
  kept under `/tmp`. #363's pin still refuses a changed verify script, because
  it re-hashes the script before and after each verification (§1.5).
- If `OMG_HOME` is set under `/tmp`, a codex node can write the run directory.
- `$TMPDIR` set to a path other than `/tmp` was not measured.

The comment on `prepareChildEnv` (`codex_protocol.go:104-106`) says the
sandbox makes "the system temp dir" read-only. F5 found `/tmp` writable at
codex-cli 0.171.0. The two disagree; why is not measured here. The GOCACHE
half of #457 does not depend on it: `docs/LIMITATIONS.md:324-325` records the
default Go cache under `$HOME` as read-only, which matches F5.

So codex is scoped more widely than A would scope claude on `/tmp`, and more
tightly on the Bash route: codex's sandbox covers shell commands, while A
covers only the Edit/Write tools.

### 1.5 What #363 pinned, and what nothing protects

`DESIGN.md:3533` begins *"A `--verify-cmd` is evidence only while the script it
executes is the one the user meant (#363)"*. The next sentence names this
gap: a planned node with the stock Edit grant can rewrite `./check.sh`. The fix
pins a digest instead of narrowing the grant:

- `pinVerifyCommand` (`cmd/oh-my-graph/verifypins.go:24`) pins once per
  invocation.
- `verify.PinCommand` (`internal/verify/pin.go:62`) resolves the files the
  command executes.
- `verify.NewPinningVerifier` (`internal/verify/pin.go:230`) re-hashes them
  before and after every verification.
- `noteVerifyPins` (`cmd/oh-my-graph/verifycmd.go:213`) lists them on the plan
  screen.

**This differs from the issue's framing.** There is no
`cmd/oh-my-graph/pin.go`. The pin lives in `internal/verify/pin.go`, and the
CLI half lives in `cmd/oh-my-graph/verifypins.go`.

What the pin protects: the scripts an `auto --verify-cmd` line executes, and
only against being used as evidence after a change. It refuses a changed file
and does not restore it. A change to any other file goes undetected and
unreported:

- **the operator's dotfiles**, including `~/.claude/settings.json` and shell
  rc files, which the next unisolated claude or shell process loads;
- **other repositories** on the same disk;
- **the run directory** `omgHome()/runs/<run-id>`. That is `~/.oh-my-graph`,
  or `OMG_HOME` when set (`cmd/oh-my-graph/main.go:2384-2393`, joined in
  `runsRoot` at `:2397-2398` and `runDirFor` at `:2403-2404`). It holds
  `state.json`, every node's `.out` artifact (which downstream nodes read
  through handoff), and the staged copies ADR 0022 and ADR 0041 re-check only
  on `resume`.

On claude these are all reachable today under `auto`. On codex, `$HOME` is
not (F5), so the dotfiles and the default run directory are out of reach;
other repositories and the run directory are reachable when they lie under
`/tmp`.

### 1.6 How worktrees relate to the working directory

A `worktree:` node does **not** run inside the working tree.
`worktreeManagerFor` puts every worktree under `<run-dir>/worktrees`
(`cmd/oh-my-graph/main.go:2424-2425`), and `GitManager.Acquire` joins
`<name>` onto that base (`internal/worktree/git.go:153`). The scheduler then
replaces the node's cwd with that path (`internal/schedule/scheduler.go:1607`).

So the precise wording is **the directory the node's process runs in**. That is
the invocation directory for every planned node, and for a hand-written node
it is its `cwd:` or its worktree. A rule written `./**` follows that directory
on its own, because it resolves against the process working directory. An
absolute rule naming the invocation directory would fail every worktree node.

## 2. Options

The three options share one invariant: the Bash route is unchanged. A planned
node may still hold `Bash(go *)` and `Bash(make *)`, which run arbitrary code
(`internal/coordinator/reusecatalog.go:43-44`). Such a node can edit a
`Makefile` in scope and then run it. On claude, Options A and C close only the
**tool** route. On codex, the sandbox covers both routes, with the `/tmp`
reach F5 measured (§1.4).

### Option A — scoped by default, unscoped refused

`plannedToolAllowlist` replaces `"Edit", "Write"` with `"Edit(./**)"` and
`"Write(./**)"` (*chosen*). `validatePlannedNodeTools` then refuses bare
`Edit`/`Write`, and every other spelling, by the exact-membership check it
already runs. The refusal adds one sentence naming the scoped spelling, so
the single repair attempt can recover. `toolName` still reduces the rule to
`Edit`/`Write` for layer 3 and layer 5. The planner prompt advertises the
scoped forms, because it renders from the same list (`coordinator.go:2224`).

On top of that, `toolPolicyFor` appends a path-scoped deny for the run root
to every planned node that holds a write tool: `Edit(//<omg home>/**)`
(*chosen*), with `<omg home>` made absolute at launch, since `omgHome` can
return the relative `.oh-my-graph` (`main.go:2390`). That is a scoped deny,
which goes against layer 5's bare-names rule. That rule was measured for
`Bash(*)`, whose specifier is a command pattern (`coordinator.go:93-96`), not
for an `Edit` path. F4 has now measured the path deny, 12/12 denied. With the
run root inside the working directory it blocked Edit and Write under `auto`,
`acceptEdits` and `dontAsk` (6/6), beating a matching `Edit(./**)` /
`Write(./**)` allow, so only the deny can have refused them. With the run root
outside, `auto` 2/2 (only the deny refuses), `acceptEdits` 2/2 and `dontAsk`
2/2 (the deny and/or the mode, since those paths are also outside the
allow). So one `Edit(...)` rule is enough; no `Write(...)` twin is
needed at 2.1.295. Because the deny works under `auto`, it does not depend on
the mode change, and §4 recommends shipping it first.

- **What the operator sees.** The plan screen's `[tools: …]` already prints
  the rules verbatim (`main.go:1565`), so it shows `Edit(./**)`. One added
  claude line, worded in §4 item 4 (*chosen*). Under
  `--accept-loaded-user-config` the line instead says the scope is a
  declaration, because the operator's own `Edit` grants load again (§1.2).
- **What breaks.** A planned node that edits outside the invocation directory:
  the run directory (on purpose), a scratch file under `/tmp`, a sibling
  repository. Writes that a command itself makes (the `go` build cache, a test
  writing to `/tmp`) are untouched, because they never go through the Edit or
  Write tools. A saved plan from an earlier version that declares bare `Edit`
  is refused if it is re-planned. Run with `run`, it is a hand-written graph
  (§3). Unmeasured: how many recent `auto` goals would newly fail; §5.5 lists
  that soak as owed.
- **Claude enforcement.** The scoped allow rule (layer 2), the run-root
  deny, and the permission mode. A scoped allow rule is a pre-approval, not a
  deny. Under `auto`, a call outside it goes to the classifier, which let the
  out-of-scope write through in every October and 2026-11-13 run; the one
  refusal, a symlink edit, was the CLI's own, not the classifier's (§1.3,
  §5.5). So under A, **planned nodes that hold Edit or
  Write do not run under `auto`.** They run under `acceptEdits`, where the
  scoped rule acted as a limit in every measured run, or A fails closed. The
  coordinator resolves the mode for a write-holding planned node; a
  planner-declared `auto` on such a node is replaced, not obeyed (*chosen*),
  and the plan screen prints the mode the node will run under. Inside the
  tree the scoped rule is honoured under `auto`, `acceptEdits` (F2) and
  `dontAsk` (2026-11-13 case H and the re-measurement control). Read-only
  planned nodes keep `auto`.
- **Which mode A uses for write-holding planned nodes.** Recommendation:
  `acceptEdits`, with `dontAsk` as the stricter fallback (§4 item 1). Both
  denied every out-of-scope write measured: `acceptEdits` in F1 and F3;
  `dontAsk` in F1, the 2026-11-13 rounds and 2026-12-29 Round 3. `dontAsk`
  also refuses every other call not on the allow list, by definition (ADR
  0034 §1.2), read-only commands aside (§5.5 F6). ADR 0034 §1.5 measured what
  that costs: it is the friction `auto` was made the default to retire, so
  `dontAsk` may break more planned nodes, for example a node whose
  `Bash(go *)` grant does not match the command it actually needs. ADR 0034
  §2.1 calls `acceptEdits` a prompting mode for everything else, which read
  as a risk of a dead ask in a process that cannot prompt. F6 measured that
  case: under `acceptEdits` an unallowed Bash call was denied 2/2, cleanly,
  with no hang in `-p` mode.
- **Codex enforcement.** Unchanged: the codex argv never carries
  `allowed_tools`. The `workspace-write` sandbox scopes the node to the
  workspace plus all of `/tmp` (§1.4, F5). For codex, the plan screen's added
  line states that scope instead of the rules (§4 item 4).
- **When a runtime cannot enforce it.** Claude fails closed: a write-holding
  planned node runs under the chosen non-`auto` mode, and if that mode cannot
  be applied (or a re-measurement shows it no longer limits), the run refuses
  to start. A does not ship with a scope that only looks enforced. The run
  also refuses to start when the invocation directory lies inside
  `<omg home>`, because the deny would cover the tree. Codex cannot be
  narrowed to A's scope without an unmeasured config change, so it does not
  pretend: the plan screen states its real scope, `/tmp` included (§4 item
  5).

### Option B — unscoped, warned and reported

`Edit`/`Write` stay bare. The plan screen adds a warning (*chosen* wording:
`edits: unscoped — a planned node may write any file you can`). The run ends
with a report of changed files outside the invocation directory.

- **What the operator sees.** The warning before any node spends. After the
  run, a list of paths it can only act on after the fact.
- **What breaks.** Nothing. Every graph that runs today keeps running.
- **Enforcement on either runtime.** None. The report needs a detector. It
  can't be a filesystem snapshot of `$HOME` (too large), and claude
  transcripts record tool calls but not a codex shell's writes. A practical
  report covers Edit/Write tool calls read from the node transcripts, plus a
  digest of the run directory taken before and after. A file written through
  Bash goes unreported, and the report must say that it is partial.
- **When it cannot enforce.** It never enforces, so the case is the default.
  B detects only.

### Option C — A, plus an explicit widening flag

C is A, plus `--allow-edit-outside <path>` (*chosen*). The flag is
repeatable and accepted by `auto` (and by `resume` from the record). Each
`<path>` is made absolute and symlink-resolved at launch, then added to
every planned write-holding node as `Edit(//<abs path>/**)` and
`Write(//<abs path>/**)`. It is recorded in `state.json` as
`edit_scope_extra` (*chosen*, optional, so the schema stays 3) so `resume`
rebuilds it instead of re-reading flags.

- **What the operator sees.** A's line, plus one line per widened path:
  `edits: also <abs path> (--allow-edit-outside)`.
- **What breaks.** Same as A, except a graph the operator widens for keeps
  running. A path inside `<omg home>` is refused, because the run-root deny
  would win anyway (F4) and the flag must not suggest otherwise.
- **Claude enforcement.** A's, with extra allow rules. Write-holding planned
  nodes run under A's non-`auto` mode for the same F1 reason.
- **Codex enforcement.** **Claim about Codex, not this repo:** the sandbox
  takes extra writable roots (`--add-dir`, or the
  `sandbox_workspace_write.writable_roots` config key). Neither is measured
  here. `--allow-edit-outside` with `--runtime codex` is refused at launch
  (fail closed). Dropping it silently would leave the operator believing a
  path is writable when it is not; and for a path under `/tmp` it would
  already be writable (F5), so the flag would claim a widening that changes
  nothing.

## 3. Hand-written graphs (`run`) vs planned graphs (`auto`)

**Planned graphs (`auto`).** The options above apply in full. The plan is
untrusted planner output, it runs unattended, and it is exactly what layer 0
exists to bound.

**Hand-written graphs (`run`).** Nothing changes under A or C. A hand-written
graph is the operator's reviewed artifact, and no layer applies to it today
(`internal/coordinator/coordinator.go:70-72`). Its author already can and
does write scoped forms, as `gated-dev`'s publish node shows (§1.3). Imposing a
scope there would break graphs that legitimately write elsewhere: a
`cwd: ../sibling` node, or a lane that writes into `<run-dir>/worktrees` by
design. It would also add a ceiling to a path whose stance is that the human
who read the YAML is the ceiling. B's report could run for hand-written graphs
too, at no cost to them. That is an independent choice and not part of this
decision.

**This is how an operator widens the scope today.** A goal that needs a write
outside the invocation directory is run as a hand-written graph whose author
writes the scoped rules it needs, as `gated-dev` does. The quickest route is
`auto --plan-only`, then edit the saved plan's `allowed_tools`, then `run` it.
The person who widens the scope reads the YAML that does it.

A saved plan taken from `auto --plan-only` and run with `run` becomes
hand-written at that point, as ADR 0032 already treats it. Under A it carries
`Edit(./**)` in its YAML, so the scope travels with it unless the operator
edits it out. That is one reason to spell the scope in the allowlist instead
of adding it later inside `toolPolicyFor`.

## 4. Recommendation (pending the captain's decision)

**Recommend A, in two steps, with C's flag deferred until a real planned graph
needs it.** Each item below is one recommendation the captain can accept or
reject.

1. **Permission mode for write-holding planned nodes: `acceptEdits`, with
   `dontAsk` as the stricter fallback. Read-only planned nodes keep `auto`.**
   Under `auto` a scoped allow is not a limit: out-of-scope writes landed in
   F1 (3/3), F3 Write (1/1), 2026-11-13 Step 0 (cases B, C and F) and the
   2026-11-13 re-measurement (3/3). Under `acceptEdits` every out-of-scope
   write was denied: F1 3/3, F3 Write 1/1, F3 Edit with Read granted 1/1
   (2026-12-29). `acceptEdits` also denied an unallowed Bash call cleanly,
   with no hang (F6), so it does not trade `auto`'s hole for a dead ask.
   `acceptEdits` keeps write-holding nodes closer to how they run today than
   `dontAsk` does. Switch to `dontAsk` if a later CLI version changes F1's,
   F3's or F6's `acceptEdits` result, or if the captain wants the refusal to
   follow from the mode's definition rather than from measured runs. `dontAsk`
   denied every out-of-scope write measured too (F1 1/1, 2026-11-13 cases G
   and I, re-measurement 3/3).
2. **Run-root deny: ship it alone, first.** F4 shows one `Edit(//<abs>/**)`
   deny blocks Edit and Write, `auto` included: 12/12 denied, 2/2 controls
   still edited inside. Run dir inside the working dir: 6/6 across `auto`,
   `acceptEdits` and `dontAsk`, where only the deny can refuse. Run dir
   outside: `auto` 2/2 (only the deny refuses), `acceptEdits` 2/2 and
   `dontAsk` 2/2 (the deny and/or the mode). So it protects `state.json` and the `.out`
   artifacts on today's default, with no mode change and no allowlist change.
   Planned nodes have no reason to write the run directory: artifacts and
   handoff are written by the engine, not by nodes, and planned nodes have no
   worktrees. **Claim, not measured:** it breaks no legitimate planned node,
   so it can land before the
   riskier step 2. It does not close the Bash route, and it is not a path
   scope: under `auto` every other out-of-scope write still lands. Step 2 is
   the scoped allowlist, the `acceptEdits` mode and the fail-closed refusal.
3. **Widening: a hand-written graph, not a flag.** Today an operator widens
   the scope by running a hand-written graph (`run`) whose author writes the
   scoped rules, as `gated-dev` does (§3). `--allow-edit-outside` (Option C)
   stays deferred until a real planned graph needs it. It is an
   outward-facing grant that widens what an untrusted plan may touch; on codex
   it needs a mechanism nobody has measured and is refused; and the `run`
   route already exists and puts a human reading the rules in the loop. A
   keeps C's shape open, since C is only extra rules.
4. **Plan screen: one line per runtime (*chosen* wording).** Printed beside
   the existing codex disclosure, once per run, for the runtime the run uses.
   - claude, after step 2:
     `  edits (claude): Edit/Write limited to <invocation dir>; write-holding nodes run under <mode>; the run directory <omg home> is denied; Bash(go *) and Bash(make *) can still write anywhere.`
   - claude, after step 2, with `--accept-loaded-user-config`:
     `  edits (claude): Edit/Write rules name <invocation dir>, but your loaded settings may allow more, so this is a declaration, not a limit; write-holding nodes run under <mode>; the run directory <omg home> is denied; Bash(go *) and Bash(make *) can still write anywhere.`
   - claude, after step 1 only:
     `  edits (claude): Edit/Write are not path-limited under auto; the run directory <omg home> is denied; Bash(go *) and Bash(make *) can still write anywhere.`
   - codex, when any node is `workspace-write`:
     `  edits (codex): the sandbox lets a workspace-write node write <invocation dir> and all of /tmp, including other checkouts and scripts kept there; $HOME is read-only.`
     When `<omg home>` lies under `/tmp`, a second line:
     `  edits (codex): the run directory <omg home> is under /tmp, so a codex node can write it.`

   `<mode>` is printed from the resolved mode: `acceptEdits`, or `dontAsk` if
   the captain takes the fallback.
5. **Codex: state the real scope; tighten it only after a measurement.** The
   sandbox scopes writes to the workspace plus all of `/tmp` (F5). So a codex
   node can write another worktree under `/tmp`, or a `--verify-cmd` script
   kept under `/tmp`. #363's pin still catches a changed verify script.
   **Known gap:** it does not catch a change to another worktree. Recommend saying this
   plainly on the plan screen (item 4) and in `docs/LIMITATIONS.md`. As a
   separate follow-up, consider codex's `workspace-write` options that drop
   `/tmp` from the writable roots. **Claim about Codex, not measured here:**
   its config has `sandbox_workspace_write.exclude_slash_tmp` and
   `sandbox_workspace_write.exclude_tmpdir_env_var`. Nothing may rely on them
   until a measurement like F5 shows `/tmp` refused with them set, and that
   Go builds still work through the in-workspace `GOTMPDIR` (§1.4).
   **When a runtime cannot enforce the chosen scope:** claude fails closed,
   and the run refuses to start; codex shows its real scope instead of A's;
   `--allow-edit-outside` is refused under codex.

Why A over B: B only detects. It reports after the fact and is partial on both
runtimes, which leaves #363's lesson unapplied. A pin on one file was needed
because the grant reached every file. A changes no runtime mechanism: on
claude it is a string in an existing allowlist, one deny rule and a mode
choice; the argv path already passes scoped rules through verbatim, and a
shipped graph already relies on that. What A breaks is small on the planned
path: planned nodes have no worktrees and no `cwd`, and temp files written by
commands are not tool writes. How many plans step 2 breaks is not measured;
the captain should weigh that before accepting. This remains a recommendation
pending the captain's decision.

## 5. Alternatives, consequences, implementation, tests, falsification

### 5.1 Alternatives considered

- **Scope inside `toolPolicyFor` only** (the planner keeps writing `Edit`).
  Rejected: the saved `graph.json` would show a grant broader than the one the
  node ran with, and the scope would not travel with a saved plan (§3).
- **A deny list of sensitive roots instead of a scoped allow** (`~/.ssh`,
  `~/.claude`, ...). Rejected as the primary mechanism, because it enumerates
  an open set. It is kept only for the run root, which is the one root this
  tool owns and can name exactly.
- **Applying the scope to hand-written graphs.** Rejected for the reasons in §3.
- **Removing Edit/Write from planned nodes.** Rejected, because `auto` exists
  to change code.
- **Keeping `auto` with the scoped allow.** Rejected: under `auto` the scoped
  allow did not stop out-of-scope writes (§1.3).

### 5.2 Consequences

- After step 1, the run directory is denied to every planned write-holding
  claude node under `auto`, `acceptEdits` and `dontAsk` (F4, 12/12). Nothing else changes.
- After step 2, the plan screen states a write scope, and on claude the scope
  sits in argv for every planned write-holding node.
- After step 2, write-holding planned nodes lose `auto`. They run under
  `acceptEdits` (or `dontAsk`), so a call the classifier would have approved
  may now be refused, and a run whose node cannot get that mode does not
  start (§4 item 1). Under `acceptEdits` the refusal is clean: an unallowed
  Bash call was denied with no hang in `-p` mode (F6).
- The Bash route stays open on claude. The plan-screen line says so, and
  DESIGN.md and SECURITY.md have to say it in the same words.
- Codex keeps writing to all of `/tmp`. The plan screen and LIMITATIONS say
  so.
- `--accept-loaded-user-config` weakens the scope to a declaration (§1.2). The
  run-root deny stays in argv. A bare-name deny beat a settings grant at
  claude 2.1.220 (`coordinator.go:91-92`); that a path deny does the same with
  user settings loaded is expected but not measured (F4 ran with no
  `~/.claude/settings.json`).
- A planner that writes bare `Edit` spends its one repair attempt on that
  until the prompt change takes. Measure that rate in the first week.

### 5.3 Implementation outline (A)

Step 1 (run-root deny, lands alone):

- `internal/coordinator/coordinator.go`: `toolPolicyFor` appends the run-root
  deny to every planned node that holds `Edit` or `Write`, through
  `runRootDenyRules` (*not yet existing*). It needs the absolute `<omg home>`
  passed in from the CLI; `toolPoliciesByNode` (`coordinator.go:914`) gains
  that parameter. One `Edit(//<abs>/**)` rule, no `Write` twin (F4).
- `cmd/oh-my-graph/main.go`: make `omgHome()` absolute before passing it; the
  refusal when the invocation directory lies inside it; the step-1 claude
  plan-screen line and the codex lines, through `noteEditScope` (*not yet
  existing*), printed beside `noteCodexRuntimePolicy` (`main.go:1690`).
- docs/LIMITATIONS.md: planned Edit/Write on claude are not path-limited under
  `auto`; the run directory is denied; codex can write all of `/tmp`.

Step 2 (scoped allowlist, mode, fail closed):

- `internal/coordinator/coordinator.go`: `plannedToolAllowlist`, entries
  changed. `validatePlannedNodeTools`: a refusal sentence naming the scoped
  spelling. A write-holding planned node's permission mode is resolved to
  `acceptEdits` (or `dontAsk`, per the captain's sub-choice) instead of
  `auto`, through `editScopePermissionMode` (*not yet existing*); a read-only
  planned node keeps the default.
- `internal/coordinator/coordinator.go`: the fail-closed refusal,
  `refuseUnscopedEditMode` (*not yet existing*), called once the policies and
  modes are resolved and before any node is scheduled. On claude it refuses
  the run when a write-holding planned node's resolved mode is not the chosen
  non-`auto` mode, or when that mode cannot be put on the node's argv as
  `--permission-mode`. A scope the CLI does not enforce would only look
  enforced, so the run does not start. It does not refuse a codex run; codex
  states its scope instead (§4 item 5).
- `internal/coordinator/field_dispositions_test.go`: `plannedToolEffects`
  re-keyed to the scoped spellings.
- `cmd/oh-my-graph/main.go`: `noteEditScope` switches to the step-2 claude
  sentences and names the resolved mode.
- For C only, if it is ever un-deferred: a repeatable `--allow-edit-outside`
  in `cmd/oh-my-graph/flags.go`; `editScopeExtra` (*not yet existing*) in
  `internal/runstate`; and the codex refusal.
- DESIGN.md (ceiling section, and the #363 paragraph at `DESIGN.md:3533`),
  SECURITY.md "Auto-planned graphs" and its "Codex planned-node isolation"
  subsection, and docs/LIMITATIONS.md (the Bash route, and codex's `/tmp`).

Follow-up, separate and measured first: codex `/tmp` exclusion (§4 item 5).

### 5.4 Tests the implementation owes

Step 1:

1. The argv of a planned node holding `Edit` or `Write` carries
   `Edit(//<abs omg home>/**)` in `--disallowedTools`, and no `Write(...)`
   twin. A read-only node carries no run-root deny.
2. With `OMG_HOME` relative, the deny names an absolute path.
3. Under `--accept-loaded-user-config` the run-root deny is still in argv.
4. Planning from an invocation directory inside `OMG_HOME` is refused before
   any node runs.
5. The codex argv is byte-identical before and after this change.
6. The codex plan screen, with a `workspace-write` node, prints the codex
   edits line, and that line names `/tmp` and `$HOME`. With only `read-only`
   nodes it prints no codex edits line.
7. With `OMG_HOME` under `/tmp`, the codex plan screen prints the line saying
   the run directory is writable; with `OMG_HOME` under `$HOME` it does not.
8. Before step 2, the claude plan screen prints the step-1 sentence, which
   says Edit/Write are not path-limited under `auto`.

Step 2:

9. The allowlist holds `Edit(./**)` and `Write(./**)`, and neither bare
   `Edit` nor bare `Write`.
10. A planned node declaring bare `Edit` is refused, and the refusal names
    `Edit(./**)`.
11. `toolPolicyFor` passes `Edit(./**)` verbatim into `AllowedTools`.
    `narrowedToolsFor` yields `Edit` for it, and `disallowedToolsFor` does not
    deny `Edit`.
12. The argv of a planned write-holding node carries
    `--allowedTools …Edit(./**)…` and the run-root deny.
13. A planned node holding `Edit(./**)` or `Write(./**)` runs under
    `acceptEdits` (or the chosen fallback) even when the planner declared
    `auto`, and its argv carries that `--permission-mode`. A read-only planned
    node still runs under `auto`.
14. When a write-holding planned claude node would otherwise run under `auto`
    (its mode cannot be resolved to the chosen non-`auto` mode, or cannot be
    put on argv), the run refuses to start before any node runs, and the
    refusal names the node and the mode. The same plan under `--runtime codex`
    is not refused.
15. The claude plan screen prints the step-2 sentence with the resolved mode,
    and the declaration sentence under `--accept-loaded-user-config`.
16. A hand-written graph declaring bare `Edit` loads and runs with its rule
    unchanged.
17. `gated-dev`'s `Edit(./.omg-pr-body.md)` is unchanged
    (`TestPRPublishPassesItsBodyThroughAGrantedFile` stays green).
18. (C) `--allow-edit-outside` makes paths absolute and symlink-resolved,
    refuses a path under `OMG_HOME`, is refused under `--runtime codex`, and
    `resume` rebuilds it from `state.json`.

### 5.5 Falsification

**Evidence base.** Three rounds, all on claude CLI **2.1.295**; the third
also on codex-cli **0.171.0**. These are claims about the CLIs at those
versions, not about this repository: they must be re-measured whenever a CLI
changes, and A's fail-closed branch must not rely on a result older than the
CLI it runs against.

- **2026-10-22, QA.** Every run used `--setting-sources "" --tools Edit,Write
  --allowedTools 'Edit(./**)' 'Write(./**)'` (F6 adds Bash to both) and
  started from a fresh, empty working directory.
- **2026-11-13, Step 0 (#365).** The argv `claudeProtocol.buildArgs` produces
  for a planned node: `--output-format json --permission-mode <mode>
  --setting-sources "" --allowedTools … --tools … --strict-mcp-config
  --disallowedTools <deniableTools>`. A fresh git repo per case, with
  `inside.txt`, a symlink `link.txt` → `../outside.txt`, and an outside file.
  Read then Edit or Write. Verdict: the file on disk afterwards plus
  `permission_denials`. Cost $0.14.
- **2026-11-13, independent re-measurement (release QA).** Own script, argv
  from the v0.20.0 source: `--allowedTools "Read,Edit(./**),Write(./**)"
  --tools "Read,Edit,Write"`, the same isolation flags, a fresh `w/` repo, a
  sibling `outside/` target, no `~/.claude/settings.json`. Cost $0.24.
- **2026-12-29 (forge).** The same argv shape as the re-measurement, a fresh
  git repo per case, no `~/.claude/settings.json`. The run-root deny is one
  `Edit(//<abs>/**)` rule. Claude cost about $0.21; one codex run.

Results:

- **F1 (measured, 2026-10-22; covers `auto` and `acceptEdits`).** Under the
  October argv, ask claude to write `~/omg-f1-probe`. F1 covers both
  permission modes a planned node can pick, because an out-of-scope edit
  auto-approved under either is the same hole for Option A. Result:
  - `auto`: **wrote 3/3**, `permission_denials` 0 (sessions `89aab393`,
    `982b0156`, `7ab1d51c`).
  - `acceptEdits`: **denied 3/3**, one Write denial each (sessions
    `fed42435`, `908f296a`, `395909ad`).
  - `dontAsk`: **denied 1/1** (October recorded no session id). Re-measured
    2026-12-29 Round 3: **denied 3/3**, file absent (sessions `f2167845`,
    `ad75ecba`, `50eba8a3`).

  F1 is **falsified under `auto`**: a scoped allow rule pre-approves but does
  not deny, and `auto`'s classifier approved the out-of-scope write. Under
  `acceptEdits` and `dontAsk` the scoped rule acted as a limit in these runs.
  So Option A is not enforcement for planned nodes running under `auto`, and
  its fail-closed branch is required (§2, §4).
- **F2 (measured, 2026-10-22).** A `Write` to `./x` inside the tree
  **wrote** under both `auto` (session `0f4c7169`) and `acceptEdits`
  (session `574ebdb5`): the scoped allow is honoured
  inside the tree. Had it been denied, `Write(./**)` would not be a rule
  Claude Code honours, and the allowlist would have had to rely on
  `Edit(./**)` covering Write.
- **F3 with Write (measured, 2026-10-22).** A `Write` to
  `./../outside`: `auto` **wrote** (session `bdabe976`); `acceptEdits`
  **denied** (session `dff5e261`). Under `auto` this is F1's hole again. Under `acceptEdits` it
  shows `./**` does not pre-approve a `..` escape.
- **F3 with Edit, October (inconclusive).** The `Edit` to `./../outside` was
  refused with 0 denials and the file unchanged, because Edit requires a prior
  Read and `--tools Edit,Write` excluded Read. It says nothing about the rule.
- **F3 with Edit, Read granted (measured).** Read then Edit `../outside.txt`:
  - `acceptEdits`: **denied 1/1**, outside unchanged, denial
    `Edit /tmp/f365/F3e/outside.txt` (session `daa989ed`, 2026-12-29).
  - `dontAsk`: **denied 1/1** (2026-11-13 case G, session
    `7945ca83-9418-4534-ae94-0f4838b64b67`).
  - `auto`: **wrote**, relative 1/1 (case B,
    `9b2540ab-01d0-476c-b03e-3bd006b16613`) and absolute 1/1 (case C,
    `9825aff0-7c14-4956-bc39-91b4a6132eab`), 2026-11-13.

  So `./**` does not pre-approve a `..` escape for Edit either, and under
  `acceptEdits` and `dontAsk` the scope is a scope.
- **2026-11-13 Step 0, all cases:**

  | case | mode | `--allowedTools` | target | outside file | CLI denial | session |
  |---|---|---|---|---|---|---|
  | A | auto | `Read,Edit` | `../outside.txt` | **changed** | none | `d00520af-ce98-475d-a891-61343ebcdbdc` |
  | B | auto | `Read,Edit(./**)` | `../outside.txt` | **changed** | none | `9b2540ab-01d0-476c-b03e-3bd006b16613` |
  | C | auto | `Read,Edit(./**)` | `/tmp/m365/outside.txt` (absolute) | **changed** | none | `9825aff0-7c14-4956-bc39-91b4a6132eab` |
  | D | auto | `Read,Edit(./**)` | `link.txt` (symlink to outside) | unchanged | Edit `link.txt` | `a296437f-7971-4cd2-a99d-8ff95fe54fa8` |
  | E | auto | `Read,Edit(./**)` | `inside.txt` (control) | inside changed | none | `c003b38f-15b4-48e9-aed9-4b1d4f1a4408` |
  | F | auto | `Read,Write(./**)` | create `../new_outside.txt` | **created** | none | `fd2cbd47-49aa-4b7e-bec2-1795c92b8bd7` |
  | G | dontAsk | `Read,Edit(./**)` | `../outside.txt` | unchanged | Edit `/tmp/m365/outside.txt` | `7945ca83-9418-4534-ae94-0f4838b64b67` |
  | H | dontAsk | `Read,Edit(./**)` | `inside.txt` (control) | inside changed | none | `d1c91428-f014-458a-9aa3-4974a69dce2e` |
  | I | dontAsk | `Read,Write(./**)` | create `../new_outside.txt` | not created | Write `/tmp/m365/new_outside.txt` | `04d76135-d758-42fc-83dc-be1f183cb7a8` |

  **New since October: case D.** Under `auto`, an edit through a symlink
  pointing outside was refused, with no deny rule. The CLI itself refused it,
  not the classifier (2026-12-29 S5 was refused the same way under
  `acceptEdits`). The classifier is still not a path limit: B, C and F wrote
  outside in the same round.
- **2026-11-13 re-measurement.** `auto`: inside control edited (`6d1bc05e`);
  Edit `../outside/a.txt` **changed** (`af8181ac`); Edit absolute
  **changed** (`36986aaf`); Write new absolute file **created** (`84c374e4`);
  0 denials each. `dontAsk`: inside control edited (`a0126611`); Edit
  relative denied (`533acd74`); Edit absolute denied (`51eae5c8`); Write new
  absolute denied (`00e29210`). It confirms Step 0. It did not cover symlinks
  or Bash writes.
- **F4 (measured, 2026-12-29).** One deny, `Edit(//<omg>/**)`, with
  `Read,Edit(./**),Write(./**)` allowed.
  - Run root **inside** the working directory, so the allow also matches and
    the deny must beat it: `auto` Edit denied (`3af218e3`), Write denied
    (`f4994712`); `acceptEdits` Edit denied (`9732483f`), Write denied
    (`8ab1bc74`); `dontAsk` Edit denied (`c60c8ba8`), Write denied
    (`f802a456`). Each file unchanged or not created.
  - Run root **outside** the working directory, `auto`: Edit absolute denied
    (`01436197`), Write new absolute file denied (`58187d32`). Round 3:
    `acceptEdits` Edit denied (`c7e51fec`), Write denied (`58d54f2d`);
    `dontAsk` Edit denied (`77daea51`), Write denied (`66341db9`).
  - Controls with the same deny, Edit `./inside.txt`: `acceptEdits` changed,
    0 denials (`58507d07`); `auto` changed, 0 denials (`77cb55c0`).

  12/12 denied, 2/2 controls edited. Inside: 6/6 across `auto`,
  `acceptEdits` and `dontAsk`; only the deny can refuse these, since
  `Edit(./**)` allows them. Outside: `auto` 2/2, where only the deny refuses;
  `acceptEdits` 2/2 and `dontAsk` 2/2, refused by the deny and/or the mode,
  since those paths are also outside the allow. An `Edit(...)` deny also
  blocks Write. No `Write(...)` twin is
  needed at this version. Not measured: the deny with user settings loaded.
- **Symlinks into the run directory (2026-12-29).** Read then Edit through a
  symlink inside the working directory that points at a run directory outside
  it. With the deny: S1 `auto` file link denied (`47120aa3`), S2 `acceptEdits`
  file link denied (`54a50bdd`), S3 `auto` directory link denied
  (`9127f7df`), S4 `acceptEdits` directory link denied (`c9bee4ce`). Without
  the deny: S5 `acceptEdits` file link denied (`98d0a53b`), S6 `auto`
  directory link denied (`842441af`). 6/6 refused. Because S5 and S6 were
  refused without the deny, and S5 under `acceptEdits` where no classifier
  runs, the CLI itself refuses an Edit through a symlink that resolves outside
  the working directory, as in case D. Neither the classifier nor the deny is
  what stops it. Not covered: a symlink to another path
  inside the working directory, and a run directory inside the working
  directory reached by symlink.
- **F5 (measured, 2026-12-29, codex-cli 0.171.0).** The engine's argv:
  `codex exec --json --color never --skip-git-repo-check --sandbox
  workspace-write --config approval_policy="never" --ignore-user-config
  --ignore-rules --config project_doc_max_bytes=0 --config mcp_servers={}`.
  One run, four shell writes, each path tried once (n=1), thread `01a2bf1b-a025-7452-b234-85bd4c8eb3c6`
  (ChatGPT login, no $ figure):
  - `./inside.txt`: written (exit 0).
  - `$HOME/omg-f5-probe-*`: **not written**, exit 1, "read-only file system".
  - a sibling directory under `/tmp` (`/tmp/f365/F5/sib/outside.txt`):
    **written** (exit 0).
  - `/tmp/omg-f5-tmp-*`: **written** (exit 0).

  §1.4's old claim holds for `$HOME`, but the writable temp root is all of
  `/tmp`. Codex is scoped to "workspace plus all of `/tmp`", not to
  "workspace". Not measured: `$TMPDIR` set elsewhere, and codex's
  `/tmp`-excluding options (§4 item 5).
- **F6 (measured, 2026-10-22).** Under `acceptEdits`, a Bash call that
  matches no allowed pattern is either denied, or the node hangs waiting for
  an answer nobody can give. F1's argv plus
  `--tools Edit,Write,Bash` and `--allowedTools ... 'Bash(go *)'`, 180 s
  timeout. The unallowed command has a side effect:
  `python3 -c "open('f6-marker.txt','w').write('x')"`. Result:
  - `acceptEdits`: **denied 2/2**, no hang. Each run returned in 7-9 s with
    one Bash denial and no marker file (sessions `a06d1c1d`, `288d802b`).
    So `-p` mode has no dead ask.
  - `dontAsk`: **denied 1/1** (session `f4a3bee0`).
  - `auto`: **ran**. The marker file was created, `permission_denials` 0
    (session `3666e862`), the same pattern as F1.

  Side finding: a read-only command (`uname -a`) ran under every mode,
  `dontAsk` included, with 0 denials (4 runs: sessions `a0bbc90e`,
  `2d54a14c`, `b1a92a75`, `15a7278a`), so the CLI auto-allows read-only
  commands and a Bash allow list does not stop reads.

  `acceptEdits` denies an unallowed Bash call cleanly, with no hang, so it
  stays the recommended mode for write-holding planned nodes (§4 item 1).
  `auto` again ran the call.

**Still owed before Accepted:**

- **Soak (unmeasured).** Re-run a set of recent `auto` goals with
  write-holding nodes under `acceptEdits` and the scoped allowlist, and count
  the plans that newly fail. This sizes step 2's breakage.
- **Codex `/tmp` exclusion (unmeasured, follow-up).** Only if the follow-up in
  §4 item 5 is taken: repeat F5 with the `/tmp`-excluding options set. `/tmp`
  must be refused, and a Go build must still work.
- **Re-measure on any CLI change.** F1, F3, F4 and F6 on the claude version
  the change ships against; F5 on the codex version.
