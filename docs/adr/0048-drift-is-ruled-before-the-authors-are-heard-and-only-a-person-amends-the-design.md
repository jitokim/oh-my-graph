# ADR 0048 — Drift is ruled before the authors are heard, a negotiation runs one round, and only a person amends the design

**Decision needed:** the captain accepts or rejects each of the five
recommendations in §2 (a–e) on its own. Two of them (c, d) record maintainer
decisions taken on 2026-12-29; the other three are open.

**Status:** Proposed.

**Date:** 2026-12-29

**Issue:** [#386](https://github.com/jitokim/oh-my-graph/issues/386).
`adr-driven-dev` reviews the design before any code, but nothing after `impl`
asks whether the code still does what the design says.

**Where the addresses point.** Every `file:line` below points at commit
`3b09777c2de22ebf7e1494b444d80be111d00097` (`main` when this branch,
`docs/adr-0048-drift-check-nego`, left it), and each was read there. Three
sources are not in the repository at that commit: the issue #386 body and its
2026-10-15 design-input comment, the ADR 0045 draft (PR #390, head `3b994d4`,
not merged), and the 2026-10-16 lab review of that draft. They are cited by
section or by date, never by line. Anything this record proposes that does not
exist yet is marked *not yet existing*.

## 1. The design as built

`drift-review` ships today and cites two fragments, `drift-check` and
`drift-nego` (`graphs/drift-review.yaml:4-7`). After the load-time splice
(ADR 0013, `docs/adr/0013-a-fragment-is-a-load-time-node-splice-not-a-runtime-concept.md:37-42`)
it is five ordinary nodes in one chain: `drift/baseline`, `drift/check`,
`nego/interview`, `nego/rule`, `nego/fix`
(`internal/graph/drift_review_test.go:86-100`). No other shipped graph cites
either fragment (`internal/graph/drift_review_test.go:11-14`).

### 1.1 The requirements list and its measurement kinds

The change is judged against a requirements file, one entry per line, exactly
five `|`-separated fields: `ID | measure | source | check | text`
(`scripts/drift-baseline.sh:33-45`, DESIGN.md:790-803).

- `measure` is `invariant` or `llm` (`scripts/drift-baseline.sh:40`). Any
  other value is refused as `unknown measure`
  (`scripts/drift-baseline.sh:195-197`, tested at
  `cmd/oh-my-graph/drift_baseline_script_test.go:104`).
- An `invariant` entry's `check` is a shell command that exits 0 when the
  requirement holds. An `llm` entry's `check` is a short check name
  (`scripts/drift-baseline.sh:42-43`).
- An empty source or an empty check is an error
  (`scripts/drift-baseline.sh:199-200`), and so are an empty ID and a
  duplicate ID (`scripts/drift-baseline.sh:194`, `:201-208`).

**Where the files differ from the issue.** The 2026-10-15 design-input comment
on #386 lists three kinds: `invariant`, `llm` and `ledger` ("read from the run
record"). The shipped format has **no `ledger` kind**: a `ledger` entry fails the
baseline as an unknown measure. Nothing in the repository reads a requirement
from the run record. This record does not add one (§3.2).

### 1.2 Deterministic first

`drift/baseline` is a `claude-run` node whose session is told only to reply
`PASS` (`graphs/fragments/drift-check.yaml:68-71`), under `Read` and
`permission_mode: plan` (`:73-74`). Its verdict is its `verify:`, the bound
`baseline_command`, which the **engine** runs and judges by exit code
(`graphs/fragments/drift-check.yaml:59-65`, `:79`). This is ADR 0016's rule
that evidence is a command the engine runs, not a model's account of itself
(`docs/adr/0016-build-evidence-is-a-user-supplied-engine-command.md:106-111`).

The shipped command is `scripts/drift-baseline.sh <design> <requirements-file>
<lock-file> [head]` (`scripts/drift-baseline.sh:52`). It runs four steps and
stops at the first failure (`scripts/drift-baseline.sh:5-17`):

1. HEAD: when `head` is given, the checked-out commit must be `head`
   (`:123-139`).
2. LOCK: the lock pins the design and the requirements file (`:141-176`).
3. FORMAT: every entry is well formed (`:178-215`).
4. INVARIANTS: every `invariant` check passes, run with `sh -c`; a failure
   prints `<id> <source> <first output line>` (`:217-238`, `:232-234`).

On success it prints `OK <n> invariant, <m> llm` (`:240`). It exits 0, 1 on a
finding, 2 on a usage error (`:54-55`). `drift/check` depends on
`drift/baseline` (`graphs/fragments/drift-check.yaml:83`), so with
halt-on-fail no model judges drift until the baseline passes
(`graphs/fragments/drift-check.yaml:62-64`). `drift-review` appends `head` to
the bound command (`graphs/drift-review.yaml:99-102`).

The check then judges **only** the `llm` entries; the `invariant` ones have
already passed (`graphs/fragments/drift-check.yaml:90-94`).

### 1.3 The baseline lock, and who may update it

The lock pins the design and the requirements file by sha256, and must have an
entry for both (`scripts/drift-baseline.sh:10-15`). A missing lock, an unpinned
file, or a pinned file that is missing or changed fails the baseline
(`scripts/drift-baseline.sh:143-172`, tests at
`cmd/oh-my-graph/drift_baseline_script_test.go:146-150`, `:237-244`).

The script never writes the lock. A person does, with `sha256sum <design>
<requirements-file> > <lock-file>`, and doing so is how the owner says the new
text is the spec (`scripts/drift-baseline.sh:22-29`,
`graphs/drift-review.yaml:71-77`). A test holds that no outcome rewrites it
(`cmd/oh-my-graph/drift_baseline_script_test.go:246-268`).

**Where the files differ from the issue.** The design-input comment says the
lock pins "the design and prompt files". The shipped lock pins the design and
the **requirements file**. No prompt file is pinned.

`nego/fix`'s `verify:` re-runs the baseline before the suite:
`{{ with.baseline_command }} && {{ with.verify_command }}`
(`graphs/fragments/drift-nego.yaml:216`). A fix that edits the design, the
requirements or the lock fails there, whatever it replies
(`graphs/fragments/drift-nego.yaml:155-160`), **unless the lock
is rewritten with the edited files' exact sha256**. The fragment names that
way past it itself: `fix`'s grant holds no `sha256sum`, "but a Makefile it
edits could run one" (`graphs/fragments/drift-nego.yaml:160-163`). `fix` holds
`Edit`, `Write` and `Bash(make *)` (`graphs/fragments/drift-nego.yaml:204`), and
its prompt tells it to run the verify command itself
(`graphs/fragments/drift-nego.yaml:182-183`). So `fix` can edit the design and
the Makefile, run `make` in its own session, and leave a lock that matches
before the engine's verify reads it. Only the commit left in the history shows
it. §2c closes this path (*not yet existing*). `drift-review` binds that
command without `head`, because `fix` commits and moves HEAD
(`graphs/drift-review.yaml:122-127`).

### 1.4 What drift-check prints

`drift/check` is read-only: `Read`, `Grep`, `Glob`, `Bash(git *)`, under
`permission_mode: plan` (`graphs/fragments/drift-check.yaml:127-128`). It
reads the design, the requirements and `git diff base..head`
(`:89-96`), and finds the commit behind each item with `git log` and
`git blame` (`:103-104`). Its reply must start with one of two bare tokens
(`:106-122`):

- `NO_DRIFT`: nothing found.
- `DRIFT:` followed by one fenced JSON array, one object per item, with the
  fields `id`, `req`, `clause`, `expected`, `actual`, `evidence`, `commit` and
  `subject` (`:115-122`). `req` is a requirement ID, or `"unlisted"` for a gap
  no requirement covers (`:101-102`).

The check never sees the authors' reasons and never judges whether a deviation
is justified (`graphs/fragments/drift-check.yaml:38-43`).

**Where the files differ from the issue.** The issue asks each item to name
"the node that produced it". The shipped item names the **commit** and its
subject, not a node (`graphs/fragments/drift-check.yaml:44-48`).

**Where this record departs from the issue, on purpose: unlisted gaps.** The
2026-10-15 design-input comment says drift-check judges only against the
requirements list. The check as built, and as this record keeps it, also
reports a gap no requirement covers, with `req` `"unlisted"`
(`graphs/fragments/drift-check.yaml:44-46`, `:101-102`). The reason: the list
is written before the code, so it cannot name the drift nobody foresaw, and
that is the drift most likely to pass unseen. In `adr-driven-dev` a model
drafts the list (§2e), so a check bounded by the list would let a model bound
its own check. The check only reports. Whether an unlisted item matters is
`rule`'s call, and accept-deviation is there for it.

### 1.5 The drift-nego nodes

Three nodes, `interview → rule → fix`, each a fresh session with
`handoff: artifact` (`graphs/fragments/drift-nego.yaml:5`, `:12-23`;
`internal/graph/drift_review_test.go:130-134`).

- **interview** speaks for the author of each named commit. It reads
  `git show <commit>`, diff and message, says why the code differs and
  whether the author holds the design or the code right, and does not rule
  (`graphs/fragments/drift-nego.yaml:71-81`). It answers `NO_DRIFT` or
  `INTERVIEWED:` with a JSON array of `id`, `why`, `holds`, `evidence`
  (`:90-93`). It is read-only under `plan` (`:98-99`).
- **rule** reads the check's report and the interview, reads the design and
  code itself, and gives every item one outcome (`:106-126`). It holds no
  write tool and runs under `plan` (`:143-144`).
- **fix** applies the fix-code items only, commits them, and does not re-rule
  (`:175-178`). It holds `Edit`, `Write`, `git` and `make` under `dontAsk`
  (`:204-205`), and is judged by the engine-run baseline and suite (`:216`).

The report crosses into `drift-nego` as a binding,
`check_report: "{{ artifacts.drift | inline }}"`
(`graphs/drift-review.yaml:118`), rewritten after the splice to
`drift/check` (`internal/graph/drift_review_test.go:101-106`).

### 1.6 The three outcomes, and where each is recorded

`rule` replies `NO_DRIFT`, `RESOLVED:` (no item is amend-design) or
`AMEND_DESIGN:` (at least one is), each followed by a JSON array of `id`,
`outcome`, `reason` (`graphs/fragments/drift-nego.yaml:132-138`).

| outcome | what it means (`drift-nego.yaml:121-125`) | where it is recorded |
| --- | --- | --- |
| fix-code | the design is right; the code changes | `rule`'s artifact, then `fix`'s commits, each with the oh-my-graph trailer (`drift-nego.yaml:184-187`) |
| accept-deviation | the code may differ; say why | `rule`'s artifact only, as the item's `reason`; `fix` leaves it alone (`drift-nego.yaml:176-177`) |
| amend-design | the design must change; a person's call | `rule`'s **failed** artifact, `failed/nego~rule.out` (`graphs/drift-review.yaml:39-41`); the design edit and the new lock are the person's, outside the run |

A node's artifact is its recorded output in the run directory (DESIGN.md:872-873).
So accept-deviation is "in the run record" only in that sense. No ledger field,
snapshot field or design file carries it.

The amend-design stop is a **deliberate failed check**. `rule`'s
`result_matches` admits only `NO_DRIFT` and `RESOLVED:`
(`graphs/fragments/drift-nego.yaml:148`), so an `AMEND_DESIGN:` reply fails the
node and halt-on-fail stops the run before `fix`
(`graphs/fragments/drift-nego.yaml:25-33`; test at
`internal/graph/drift_review_test.go:175-200`). `rule` retries only on
`nonzero_exit`, never on `result_mismatch`, so a retry cannot re-roll the stop
into a pass (`graphs/fragments/drift-nego.yaml:149-153`; test at
`internal/graph/drift_review_test.go:279-292`).

## 2. The open questions

Each is one recommendation. The captain accepts or rejects it.

### 2a. Separate sessions, and a fresh interview

**Recommendation: keep drift-check and drift-nego in separate fresh sessions,
and keep the interview a fresh session that reads the author's commits and
messages, as built.**

Why the split stays. A checker that reads the reason first explains the drift
away (issue #386, "Why separate"; `graphs/fragments/drift-check.yaml:38-43`;
DESIGN.md:782-786). The order is structural: `check` runs and passes before
`interview` starts, and every node hands on an artifact, not a session
(`internal/graph/drift_review_test.go:89-100`, `:130-134`).

Why resuming the author's own session stays deferred. There are two cases.

- **The author ran in an earlier run** (the `drift-review` case: the commits
  under review were made before it started). That is cross-run session reuse.
  ADR 0008 deferred it: a resumed id can expire after about 30 days, lookup is
  scoped to the directory the session was made in, and resume re-hydrates the
  whole transcript, so it costs more each time
  (`docs/adr/0008-cross-run-session-reuse-is-deferred.md:33-43`). ADR 0036 has
  since superseded 0008 and **rejected** it outright
  (`docs/adr/0036-cross-run-session-reuse-is-rejected.md:3-10`, `:205-208`). So
  this case is closed, not deferred.
- **The author ran in the same run** (the `adr-driven-dev` case of §2e:
  `impl` wrote the code). `handoff: session` resumes exactly one parent's
  session, and only a direct parent's (`internal/graph/validate.go:753`,
  DESIGN.md:877-881). The interview's parent is `drift/check`, not `impl`.
  Making it `impl`'s session child would put the interview before the check,
  or the check inside the author's context, which undoes the split above. A
  report can also name commits from several nodes; one node resumes at most
  one session. And a retry starts cold by design
  (`internal/schedule/scheduler.go:1369-1371`), so a retried interview would
  silently lose the resume.

What would have to change to revisit it:

1. A drift item names the **session** behind a change, not only its commit
   (today it names the commit: `graphs/fragments/drift-check.yaml:44-48`).
2. The engine lets a node resume a session that is not its direct parent's,
   which relaxes the one-parent rule ADR 0036 §2.5 and F6 rely on
   (`docs/adr/0036-cross-run-session-reuse-is-rejected.md:480-490`, `:619-624`).
3. For authors in earlier runs: ADR 0036 is overturned first, on its own
   falsifiers (`docs/adr/0036-cross-run-session-reuse-is-rejected.md:567-624`).
4. Evidence that a fresh interview misstates authors often enough to matter
   (§3.6).

### 2b. NO_DRIFT, exactly, and the two branches

**Definition (as built, recommended to keep).** The NO_DRIFT verdict is a
`drift/check` reply whose first characters, after optional whitespace and
markdown emphasis (`*`, `_`, `` ` ``), are `NO_DRIFT` followed by a word
boundary. The pattern is `` ^[*_`\s]*(NO_DRIFT\b|DRIFT[*_`\s]*:) ``
(`graphs/fragments/drift-check.yaml:135`). It is anchored at the start of the
reply only, so **anything may follow the token**
(`internal/graph/drift_review_test.go:148`), a `DRIFT:` line included.

The risk, stated: a reply of `NO_DRIFT` followed by `DRIFT: [...]` passes as
NO_DRIFT. The whole reply crosses into `drift-nego` as `check_report`
(`graphs/drift-review.yaml:118`), and each nego prompt answers "that report is
NO_DRIFT" with a bare `NO_DRIFT` (`graphs/fragments/drift-nego.yaml:68-69`,
`:117`). If `rule` reads the first token, it answers `NO_DRIFT`, `fix` answers
`PASS` (`:172-173`), and the listed items are never ruled. The engine sees only
PASS rows. The engine check decided in §2c (ii) closes this
(*not yet existing*): the engine counts DRIFT items over the check's whole
reply, not its first line, so that reply counts as having DRIFT items, and the
engine refuses a `NO_DRIFT` ruling from `rule`.

A reply is **malformed** when it starts with any line of preamble, another
token, a longer word (`NO_DRIFTING`), or a bare `DRIFT` with no colon
(`internal/graph/drift_review_test.go:158-164`). A malformed reply fails
`drift/check`; it gets one fresh retry on `result_mismatch`
(`graphs/fragments/drift-check.yaml:139`), and then the run halts.

As built, the engine checks only the token: a `DRIFT:` whose JSON is missing
or does not parse still passes the check, and the interview and the ruling see
it as written. That path is closed by the engine check decided in §2c (v)
(*not yet existing*): a `DRIFT:` report whose array is missing, does not parse,
holds an item with no id or an empty id, holds two items with the same id, or
is empty is refused, and the run escalates to a person.

**Branch 1: ADR 0045 is accepted and merged.** Use its `pause_when` gate after
`rule` (ADR 0045 draft §2.1). On a NO_DRIFT path, `rule` replies `NO_DRIFT`, the
gate does not match and **clears**: a PASS with provenance `cleared`, a
`gate_cleared` event and a `gate_condition` record whose line is `NO_DRIFT`
(ADR 0045 draft §2.4). That is the visible record of a clean run.

The nego nodes are **not skipped** under 0045. ADR 0045 says so itself: a
cleared gate settles as PASS and its dependents still run, and skipping a node
or a `use:` needs a recorded "did not run" that does not exist (ADR 0045 draft
§2.8; the lab review of 2026-10-16 calls it out of scope). So in this branch
`interview`, `rule` and `fix` still answer `NO_DRIFT` / `PASS` at once. Skipping
them is a later ADR on conditional execution, which should reuse 0045's
`{ node, result_matches }` shape (ADR 0045 draft §2.8).

**Branch 2: ADR 0045 is not merged.** Keep today's cheap pass-through. Each
nego prompt answers a NO_DRIFT report with a bare `NO_DRIFT`, and `fix` with
`PASS` (`graphs/fragments/drift-nego.yaml:68-69`, `:117`, `:172-173`;
`graphs/drift-review.yaml:43-44`). `fix`'s `verify:` still runs once
(DESIGN.md:856-861). The clean path is visible only as five PASS rows whose
artifacts read `NO_DRIFT` / `PASS`; in `adr-driven-dev`, seven, with
`recheck/baseline` and `recheck/check` (§2e).

### 2c. Who approves amend-design

**Recommendation (maintainer decision, 2026-12-29): a person, the captain,
decides every amend-design ruling. Updating the baseline lock is the same
person's action.** This answers the issue's "captain vs reviewer" question
(issue #386, open questions). No model and no reviewer agent approves it.

The lock and the ruling are one decision. Amending the design changes the
design's sha256, so the baseline fails until the lock is rewritten
(`scripts/drift-baseline.sh:10-15`). Rewriting the lock is "this text is the
spec" (`scripts/drift-baseline.sh:22-29`). One person does both.

**Where this record departs from the issue, on purpose: a separate lock
gate.** The 2026-10-15 design-input comment makes the lock update the same
gate as amend-design. This record writes the first lock at a gate of its own,
`design-lock` (§2e, *not yet existing*), held by the same person. At an
amend-design stop that person rewrites the lock again, before approving. The
reason: the lock must exist before `impl` runs, or the baseline fails with
`LOCK <lock> missing` (`scripts/drift-baseline.sh:143-146`). An amend-design
stop comes only after `rule`, and only on a run that drifted, so it cannot
write the first lock. The person is the same, so "one person does both"
still holds.

**Not yet absolute: five paths that pass without a person.** As built, and as
§2e and ADR 0045 would build it, a design change or a lock update can get past
the captain in five ways:

- **(i) The Makefile route** (§1.3). `fix` edits the design and a Makefile
  that rewrites the lock, and runs `make`. The engine-run baseline then
  passes (`graphs/fragments/drift-nego.yaml:160-163`). `fix` is not the only
  node that can do this. `impl` holds `Edit`, `Write` and `Bash(make *)` under
  `dontAsk` (`graphs/adr-driven-dev.yaml:175-176`), and so do the review
  rounds' `apply` (`graphs/fragments/repair-round.yaml:113-114`) and
  `finalize` (`graphs/adr-driven-dev.yaml:360-361`). Any of them can change
  the design, the requirements or the lock.
- **(ii) A ruling that dismisses the drift.** `rule` answers `NO_DRIFT` to a
  report that lists DRIFT items, or closes a design-level item as
  accept-deviation. `rule`'s `result_matches` admits `NO_DRIFT` whatever the
  report says (`graphs/fragments/drift-nego.yaml:148`). The engine does not
  compare `rule`'s ruling with `check`'s report today.
- **(iii) `--auto-approve`.** The flag approves any `type: gate` node it names,
  and nothing excludes one (`cmd/oh-my-graph/autoapprove.go:46-60`). So it
  would approve the `design-lock` gate as soon as that gate exists, and once
  ADR 0045 is in, the amend-design gate as well, with no person in either case
  (ADR 0045 draft §2.5).
- **(iv) A ruling that leaves items out.** `rule` answers `RESOLVED:` with an
  array that omits some or all of the report's items, `RESOLVED: []`
  included. `rule`'s `result_matches` admits it
  (`graphs/fragments/drift-nego.yaml:148`), and if no fix-code item is left,
  `fix` answers `PASS` (`graphs/fragments/drift-nego.yaml:172-173`); either way
  the omitted items are never ruled and reach no person. The same holds for a
  `RESOLVED:` array that names an item with outcome amend-design, or an
  outcome the prompt does not list: the headline passes, no fix-code item is
  left, `fix` answers `PASS`, and the amend-design never reaches a person
  (`graphs/fragments/drift-nego.yaml:132-138`, `:148`).
- **(v) A malformed DRIFT report.** `check` answers `DRIFT:` with no array, an
  array that does not parse, an item with no id or an empty id, two items with
  the same id, or an empty array (`[]`). The token passes
  `check`'s `result_matches` (`graphs/fragments/drift-check.yaml:135`). (ii)
  and (iv) count ids in that report, so with no id to count, a `RESOLVED: []`
  or `NO_DRIFT` ruling would pass both. With two items named `D1`, one ruling
  for `D1` would cover both, and one of them would go unruled.

**Maintainer decision, 2026-12-29: all five are closed.** The implementation
is left to a follow-up issue. Each mechanism below is *not yet existing*:

- **(i) closed by an escalation on `fix`'s diff, and by a sha256 comparison
  against the locked files.** The run escalates to a person, whatever `fix`
  answers, if `fix`'s diff touches the design, the requirements or the lock
  file, or makes **any** change to the Makefile, to
  `scripts/drift-baseline.sh`, or to any other script the verify command calls.
  Any Makefile target counts, because `fix`'s verify runs `make` and any
  target could rewrite the lock. And the baseline compares the sha256 of the
  design, the requirements and the lock, as recorded at the `design-lock`
  gate, with the current files. If any of them differs, the run escalates to
  a person, whichever node changed it: `impl`, `fix`, a review round's
  `apply` or `finalize`. The engine runs that comparison at `drift/baseline`,
  after `nego/fix`, and after each later node that holds a write tool
  (`round1/apply`, `round2/apply`, `finalize`). The comparison after
  `finalize` runs after `finalize` has pushed the branch and opened the draft
  pull request (`graphs/adr-driven-dev.yaml:349-352`), so a change it made to
  the locked files still escalates, but reaches a person only once it is
  published. `drift-review` has no `design-lock` gate, so it has no recorded
  shas and the comparison does not run there. There (i) rests on the check
  on `fix`'s diff: `fix` is its only node with a write tool
  (`graphs/fragments/drift-nego.yaml:204-205`); the others run
  `permission_mode: plan` (`graphs/fragments/drift-check.yaml:73-74`,
  `:127-128`; `graphs/fragments/drift-nego.yaml:98-99`, `:143-144`). The
  engine holds the shas recorded at the `design-lock` gate **in memory**
  until the run stops, and the comparison reads those values. It also writes
  them to the run state, `~/.oh-my-graph/runs/<run-id>/state.json`
  (DESIGN.md:2682), outside the working tree, but only as a record for
  `resume`, never as the comparison's baseline. So a Bash edit to
  `state.json` during a run cannot fool the comparison. `state.json` lies in
  a place Edit and Write cannot write: ADR 0047's run-dir deny (ADR 0047 §2
  Option A, §4 item 2; not in the repository at `3b09777`, so cited by
  section; proposed, *not yet existing*, and as proposed appended to planned
  nodes only, ADR 0047 §3). Bash, `make` and a codex node can still write it
  (§3.2). Within one engine process, the in-memory shas change only when a
  person passes a human gate, `design-lock` or the amend-design gate. The
  exception is a run that stops and is picked up again: on `resume` /
  `--retry-failed` the engine reads the shas back from `state.json`, which a
  node may have rewritten through Bash first (§3.2). The reason: a file
  inside the repository can be rewritten by any node that holds `Edit` or
  `make`, as the Makefile route shows, so a baseline kept there would pass
  on whatever the node wrote. Without ADR 0045 there is no amend-design
  gate, so no gate moves the recorded shas after `design-lock` (a resume
  can, §3.2): a `--retry-failed` after the captain amends the design keeps
  the old ones, and the comparison after `nego/fix` escalates (§2c,
  *Without it*).
- **(ii) closed by an engine check of the ruling against the report.** The
  engine counts DRIFT items over `check`'s **whole** reply, not only its first
  line. A reply of `NO_DRIFT` followed by `DRIFT: [...]` counts as having
  DRIFT items (§2b). If there is at least one, the engine refuses `rule`'s
  `NO_DRIFT`. A design-level item cannot be closed by accept-deviation; it
  escalates to a person. What marks an item as design-level is for the
  follow-up to define: no item field says so today
  (`graphs/fragments/drift-check.yaml:115-121`).
- **(iii) closed by an exclusion from `--auto-approve`.** The `design-lock` and
  amend-design gates are excluded from `--auto-approve`. A run whose
  `--auto-approve` names either gate is refused at load time, before any node
  runs.
- **(iv) closed by an engine check of the ruling's ids against the report.**
  Every DRIFT item id in `check`'s report must appear **exactly once** in
  `rule`'s ruling array, whatever its outcome (fix-code, amend-design,
  accept-deviation). The engine counts the ids over `check`'s **whole** reply,
  as for closure (ii). If an id is missing, appears more than once, or is an id
  `check` did not report, the engine refuses the ruling. So `RESOLVED: []`
  against a report with items is refused. A `DRIFT:` report with no countable
  id, an empty array included, never reaches the ruling step: closure (v)
  refuses it first and escalates to a person, so `RESOLVED: []` never passes
  against it. The same check reads each item's outcome. An outcome other than
  fix-code, accept-deviation or amend-design is refused. An outcome that
  contradicts the reply's headline is refused: a `RESOLVED:` array may hold
  only fix-code and accept-deviation, and an `AMEND_DESIGN:` array must hold
  at least one amend-design. So an item whose outcome is amend-design goes
  only through the person path, the amend-design stop; it can never pass
  under `RESOLVED:` to `fix`.
- **(v) closed by an engine check of the report's shape.** When `check`
  answers `DRIFT:` (anywhere in its **whole** reply, as for closure (ii)) and
  the JSON array is missing, cannot be parsed, or holds an item with no `id`
  or an empty `id`, the engine refuses the reply and escalates to a person.
  Report ids must be non-empty and distinct: a report in which two items carry
  the same `id` is malformed too, and is refused and escalated the same way,
  because one ruling for that id could not rule each item. (v) also covers a
  `DRIFT:` reply whose array is empty (`DRIFT: []`). It parses, but a `DRIFT:`
  report with zero items is malformed: when there is no difference, `check`
  must answer `NO_DRIFT`. So the engine refuses it and escalates to a person;
  it is never ruled, and `RESOLVED: []` can never pass against it.

**With ADR 0045 merged.** A conditional gate after `rule` that pauses only on
an amend-design ruling, as ADR 0045 draft §2.1 writes it: `rule` admits
`AMEND_DESIGN:` as a passing verdict, and the gate's `pause_when` matches the
`AMEND_DESIGN:` headline or any item whose outcome is amend-design. The run
reads PAUSED and exits 2. The captain amends the design (or not), rewrites the
lock, and runs `resume --approve` to let `fix` apply the fix-code items, or
`--reject` to stop. The gate must **not** be approvable by `--auto-approve`:
that sends amend-design to `fix` with no human (ADR 0045 draft §2.5; closed by
(iii) above).

**Where the amend-design gate lives: inside the shipped `drift-nego`
fragment**, between `rule` and `fix` (§3.4). It is not added by each citer to
their own graph. The reasons:

- A citing graph cannot put it there. An authored `depends_on` that reaches
  inside a splice is refused at load
  (`internal/graph/fragment.go:746-767`), and `fix`'s `depends_on: [rule]` is
  the fragment's own (`graphs/fragments/drift-nego.yaml:167`). A gate the
  citer adds after `nego` would come after `fix`, which is too late.
- ADR 0010 point 4 allows it. No gate may sit in a feedback body
  (`docs/adr/0010-a-feedback-edge-is-a-bounded-runtime-rerun-not-a-static-cycle.md:137-140`,
  enforced at `internal/graph/feedback.go:188-193`). The fragment declares no
  `feedback:` arc (§2d), so the gate sits in no body. A citer that wraps
  `nego` in a feedback arc is refused at load, so the gate is never
  silently re-approved.
- The `--auto-approve` exclusion of (iii) needs the gate in a known place. The
  engine has no fragment concept after load
  (`internal/graph/fragment.go:24-27`), so the exclusion must travel with the
  gate. In the fragment, one file carries the gate under one fixed id, and
  every citer gets the same gate. A test can pin it there. A gate in every
  citer's own graph could carry any id and could be left unmarked.

This stretches ADR 0039's wording, and says so: a gate "may only be written by
the person who will be asked to approve it, in a graph they can see"
(`docs/adr/0039-a-gate-is-authored-not-attached.md:96-99`). The fragment's
author is not always the citer's captain. It keeps 0039's reason, which is
against trusted code deciding that a run stops "on a graph nobody read"
(`docs/adr/0039-a-gate-is-authored-not-attached.md:89-90`). The gate is written
in a file in the repository, which the citer names with `use:` and can read
before running. Nothing mints it at run time. `design-lock` sits between
authored nodes, so it stays in `adr-driven-dev`'s own graph (§2e).

**Without it.** Today's deliberate failed check at `nego/rule`
(`graphs/fragments/drift-nego.yaml:25-33`). The run reads FAIL at
`nego/rule`; the captain opens `failed/nego~rule.out` and sees `AMEND_DESIGN`
first (`graphs/drift-review.yaml:33-41`). The captain amends the design (or
does not), rewrites the lock if it changed, and runs again. For `drift-review`
that is a new run, as its header says (`graphs/drift-review.yaml:35-36`).
For `drift-review`, `resume --retry-failed` also works, because it keeps PASS
records and re-runs only the failed node onward (DESIGN.md:2951-2957). But it
re-runs `rule` as a fresh session, which may rule differently (ADR 0045 draft
§1.3). So after a `--retry-failed` the captain reads the new ruling before
trusting `fix`'s result. In `adr-driven-dev` it does not work after an
amendment: it keeps every PASS record and replays gate decisions unchanged
(DESIGN.md:2951-2957), so `design-lock` does not run again and the recorded
shas stay those of the old design. `rule` and `fix` run again, and the sha256
comparison after `nego/fix` escalates (closure (i)).

### 2d. Negotiation rounds

**Recommendation (maintainer decision, 2026-12-29): one round by default. One
interview, one ruling, one fix attempt, then drift-check once more. Anything
still open escalates to the person instead of looping.**

This is what the fragment already does. It declares no `feedback:` arc
(`graphs/fragments/drift-nego.yaml:58-217`). The retries it has are not rounds:
a retry re-runs one node against the same inputs
(`docs/adr/0010-a-feedback-edge-is-a-bounded-runtime-rerun-not-a-static-cycle.md:13-20`).
`interview` retries once on a misplaced token (`drift-nego.yaml:104`), `rule`
once on a crash (`:153`), and `fix` once on a crash or a failed suite (`:217`).

"Still open" means one of three things. The first two already stop the run for
a person; the third is caught by a second drift check after `fix`:

- an amend-design ruling (the stop in §2c);
- `fix` still failing its engine-run baseline or suite after its one retry
  (halt-on-fail);
- a fix that leaves a drift item unresolved. Nothing detects this inside the
  run today. **Maintainer decision, 2026-12-29:** after `fix`, drift-check runs
  once more (§2e, *not yet existing*). If it reports any DRIFT item, the run
  escalates to a person; it does not start a second negotiation. That is "one
  negotiation round, then a person". The second check goes through closures
  (ii) and (v) exactly like the first: its items are counted over its whole
  reply, so `NO_DRIFT` followed by `DRIFT:` counts as drift, and a malformed
  report or `DRIFT: []` is refused and escalated. The sha256 comparison of
  closure (i) runs separately, after `fix`, and it runs even when the second
  check answers `NO_DRIFT`. The cost is one more baseline session, one more
  check session and one more baseline script run on every run, a clean one
  included (§2e).

Why not loop. ADR 0010 requires every feedback loop to declare `max`, with no
default, because an unbounded loop on a paid runtime must be unrepresentable
(`docs/adr/0010-a-feedback-edge-is-a-bounded-runtime-rerun-not-a-static-cycle.md:125-128`).
ADR 0011 made one cycle the default and every extra cycle an explicit opt-in
(`docs/adr/0011-plan-and-execute-is-a-bounded-cycle-of-whole-runs.md:65-70`).
ADR 0031 has no unbounded default and says a supervisor may wait and retry but
never approve (`docs/adr/0031-an-unbounded-loop-is-a-bounded-loop-and-a-clock.md:148-167`,
`:194-205`). One round with escalation follows all three. It also fits ADR
0010's own point 4: a gate may never sit inside a feedback body
(`docs/adr/0010-a-feedback-edge-is-a-bounded-runtime-rerun-not-a-static-cycle.md:137-140`),
so a looped negotiation could not hold the amend-design gate anyway (§2c).

An author who wants more rounds writes a `feedback:` arc with an explicit
`max` in their own graph. The shipped fragment stays at one.

### 2e. Where the fragments attach in adr-driven-dev

**Recommendation: a proposal for a later implementation PR. This record does
not edit `graphs/adr-driven-dev.yaml`.**

Today the graph is `adr → adr-review → adr-apply → impl → localrun → round1 →
round2 → round3 → finalize` (`graphs/adr-driven-dev.yaml:5-7`), with inputs
`repo` and `task` only (`:51`). It cites neither fragment.

**Placement.** Cite `drift-check` as `drift` with `depends_on: [localrun]`,
then `drift-nego` as `nego` with `depends_on: [drift]`, then `drift-check`
again as `recheck` with `depends_on: [nego]`, and move `round1` to
`depends_on: [recheck]` (today `[localrun]`, `:273`). That is "after `impl` and
before the review rounds" (issue #386, Plan step 2). It sits after `localrun`,
not between `impl` and `localrun`, so the check reads code that already passed
the end-to-end run; `nego/fix` carries its own `make local` evidence.
`recheck` is the second check of §2d: same design, requirements, base and
baseline as `drift`, head `HEAD` after `fix`'s commits. If it reports any
DRIFT item, the run escalates to a person before `round1` (*not yet
existing*: `recheck/check`'s `result_matches` admits `DRIFT:` today,
`graphs/fragments/drift-check.yaml:135`). Closures (ii) and (v) apply to its
reply as to `drift`'s, and closure (i)'s sha256 comparison runs after
`nego/fix` whatever `recheck` answers.

**Which design, and which base and head.**

- **Design:** the ADR the run's `adr` node writes. Its path is only in `adr`'s
  artifact today (`:68-75`, `:88`). That artifact cannot be bound into
  `baseline_command`: the engine runs that command with `sh -c`, so it is bound
  from an input or a literal only (`graphs/fragments/drift-nego.yaml:42-45`).
  So the graph gains an input `design` (*not yet existing* in this graph), and
  `adr`'s prompt is told to write the ADR at that path.
- **Base:** an input `base` (*not yet existing* in this graph), the branch the
  change starts from, e.g. `main`. `round1` already reviews "the WHOLE diff
  … against the base branch" (`:280-281`). The diff then also holds the ADR's
  own commits. That is harmless: the check reads the design anyway, and blame
  points drift at the code commits.
- **Head:** the literal `HEAD` for `drift`, with `head` appended to its
  baseline as `drift-review` does (`graphs/drift-review.yaml:102`). At
  `drift/baseline` the checked-out commit is HEAD by definition.

**Where the requirements list comes from.** An input `requirements`
(*not yet existing* in this graph). `adr` drafts it beside the ADR, in the
five-field format. It does not count until a person locks it.

**The lock needs a stop.** The ADR is written inside the run, so no lock can
exist at launch. Without one the baseline fails with `LOCK <lock> missing`
(`scripts/drift-baseline.sh:143-146`). So the proposal adds an authored gate
after `adr-apply` and before `impl` (a *not yet existing* node, e.g.
`design-lock`). At it the captain reads the ADR and the requirements, writes
the lock, and approves. This gate always pauses. That is right here: the lock
is a person's act (§2c), and ADR 0039 allows a gate a person writes into their
own graph (`docs/adr/0039-a-gate-is-authored-not-attached.md:96-99`). It is a
clean stop (`docs/adr/0003-gate-is-a-clean-stop-not-a-blocking-wait.md:29`),
exit 2 (`DESIGN.md:2520`).

The rest of the bindings follow `drift-review`: `verify_command: make local`
(the graph's convention, `graphs/adr-driven-dev.yaml:278`) and an input
`baseline` for the baseline command (*not yet existing* in this graph; exists
in `graphs/drift-review.yaml:90`).

**What happens to the review rounds.** All three stay, unchanged. `round1`'s
design-fitness question, "does the implementation match the ADR"
(`graphs/adr-driven-dev.yaml:282-283`), now overlaps with the check. It is kept
in the first PR, because it also asks whether the ADR "survive[s] contact with
the real code", which the check does not ask. Dogfooding (issue #386, Plan
step 3) decides whether to narrow it. The rounds' apply nodes and `finalize`
can still edit code after the check; that drift is not checked (§3.2). A
change they make to the design, the requirements or the lock is caught by
closure (i)'s sha256 comparison and escalates (§2c).

**What it costs per run**, as counts, not dollars. Today the graph is eleven
runtime nodes, eleven claude sessions and four `make local` runs
(`graphs/adr-driven-dev.yaml:22-24`). The proposal adds:

| | added | total |
| --- | --- | --- |
| runtime nodes | 7 spliced (5 + `recheck`'s 2) + 1 gate (`design-lock`) | 19 |
| claude sessions | 7 (two tiny baselines, check, interview, rule, fix, second check) | 18 |
| gate pauses | 1, every run | 1 |
| `make local` runs | 1 (`nego/fix`'s verify) | 5 |
| baseline script runs | 3 (`drift/baseline`, ahead of `fix`'s suite, `recheck/baseline`) | 3 |

With ADR 0045 merged, one more gate node (the amend-design gate): 20 nodes,
still 18 sessions. Worst-case retries add up to five sessions (`check`,
`interview`, `rule`, `fix`, the second check, one each). On a clean check,
three of the seven new sessions answer at once (§2b); the second check still
runs in full, so a clean run pays for it too. No cost here was measured.

## 3. Consequences, alternatives, implementation, tests, falsification

### 3.1 Consequences

- `adr-driven-dev` gains a question none of its rounds asks: did the code drift
  from what was agreed.
- It also gains a pause on every run (`design-lock`). An operator who runs it
  unattended now stops once, by design.
- amend-design always reaches the captain. Without ADR 0045 the stop reads
  FAIL, and telling it from a real failure needs a look at
  `failed/nego~rule.out` (`graphs/drift-review.yaml:38-41`).
- Accept-deviation stays a JSON reason in `rule`'s artifact. Nothing
  aggregates deviations across runs.
- A fix that leaves drift behind reaches a person in the same run: the second
  check after `fix` escalates it (§2d). Every run pays two more sessions and
  one more baseline script run for that check (§2e).

### 3.2 What it does not fix

- No `ledger` measure (§1.1). A requirement read from the run record needs a
  reader the baseline script does not have.
- Edits made after `nego` (round applies, `finalize`) are not drift-checked.
  Their code changes are not judged against the design. A change they make to
  the design, the requirements or the lock is caught: closure (i) compares
  those files' sha256 with the shas recorded at `design-lock` after each of
  them, and escalates (§2c).
- A malformed `DRIFT:` report is not an open gap. One whose JSON is missing,
  does not parse, holds an item with no id or an empty id, holds two items
  with the same id, or is an array with zero items (`DRIFT: []`) is a closed
  path: closure (v) refuses it and escalates to a
  person (§2b, §2c).
- `state.json` is not out of every node's reach. ADR 0047's run-dir deny
  covers Edit and Write only, and as proposed it is appended to planned
  nodes only (ADR 0047 §3). `adr-driven-dev`, the only graph that records
  shas, is hand-written, so there even Edit and Write are uncovered: `fix`
  and `impl` hold bare `Edit` and `Write`
  (`graphs/fragments/drift-nego.yaml:204`, `graphs/adr-driven-dev.yaml:175`).
  Bash can write `state.json` too: `fix` runs `make`
  (`graphs/fragments/drift-nego.yaml:204`), and `adr-driven-dev`'s `impl`
  holds `Bash(make *)` (`graphs/adr-driven-dev.yaml:175-176`). A codex node
  can write it directly when `OMG_HOME` is under `/tmp` (ADR 0047 §1.4).
  During a run this does not fool closure (i), which compares against the
  in-memory shas (§2c).
- On `resume` the engine reads the recorded shas back from `state.json`, so
  a changed value there is not caught. This is not only a person editing
  `state.json` while the run is stopped. A node can rewrite the shas in
  `state.json` through Bash during a run, and if that run then stops
  (halt-on-fail, a failed node, a pause), `resume` / `--retry-failed` reads
  the altered values as the baseline. So a node can create this path on its
  own. The implementation is left to the follow-up issue (§2c).

### 3.3 Alternatives considered

- **Resume the author's session for the interview.** Rejected for now (§2a).
- **One combined session that checks and negotiates.** Rejected: it hears the
  reasons before it rules, which is the failure #386 exists to prevent.
- **A reviewer agent approves amend-design.** Rejected by the maintainer
  decision of 2026-12-29 (§2c). A design change is the owner's call, and so is
  the lock.
- **Several negotiation rounds by default, via `feedback:`.** Rejected (§2d):
  a gate cannot sit in a feedback body (ADR 0010 point 4), and a default
  bound above one is quiet spend.
- **No second drift check after `fix`; leave a missed item to the next
  run's check.** Rejected by the maintainer decision of 2026-12-29 (§2d): a
  fix that missed an item would pass the run unseen. The second check costs
  two sessions and one baseline script run per run (§2e).
- **Attach between `impl` and `localrun`.** Rejected for §2e's reason: check
  code that already ran end to end.
- **No `design-lock` gate; let a missing lock fail the baseline, then
  `--retry-failed`.** Rejected: `impl` would already have built against a
  design nobody locked.

### 3.4 Implementation outline (not built yet)

Every name below is *not yet existing* at `3b09777`, unless stated.

- `graphs/adr-driven-dev.yaml`: inputs `design`, `base`, `requirements`,
  `baseline` (*not yet existing* in this graph); a gate `design-lock` after
  `adr-apply`; `use: drift-check` as `drift` and `use: drift-nego` as `nego`
  after `localrun`; `use: drift-check` again as `recheck` after `nego`;
  `round1` depending on `recheck`; `adr`'s prompt told to write the ADR and
  requirements at the input paths; the header's cost line updated.
  Fragments `drift-check` and `drift-nego` exist and need no change for this.
- The second check's escalation (§2d): function `checkRecheckReport` in the
  new file `internal/coordinator/driftruling.go` (*not yet existing*), that
  escalates to a person when `recheck/check` reports any DRIFT item, counted
  over its whole reply as closure (ii) counts, after closure (v)'s
  `checkDriftReport` has refused a malformed report or `DRIFT: []`.
- If ADR 0045 is merged: the `pause_when` key (*not yet existing*; no `pause_when` key
  and no `PauseWhen` field or identifier exists in `internal/` or `cmd/`), the amend-design
  gate in `graphs/fragments/drift-nego.yaml`, and `rule`'s `result_matches`
  widened to admit `AMEND_DESIGN:`, all as ADR 0045 draft §2.1 writes them.
  The gate lives in the fragment, not in a citer's graph (§2c).
- The five closures the maintainer decided on 2026-12-29 (§2c), each left to
  a follow-up issue:
  - (i) an escalation to a person, whatever `fix` answers, when `fix`'s diff
    touches the design, the requirements or the lock file, or changes the
    Makefile (any target), `scripts/drift-baseline.sh`, or any other script
    the verify command calls; and a sha256 comparison, function
    `checkLockedShas` in a new file `internal/coordinator/designlock.go`
    (both *not yet existing*), of the design, the requirements and the lock
    against the shas recorded at `design-lock`, run at `drift/baseline`,
    after `nego/fix`, `round1/apply`, `round2/apply` and `finalize`, that
    escalates to a person on any difference, whichever node made it (the
    one after `finalize` only once the draft pull request is open). It runs
    in `adr-driven-dev` only: `drift-review` has no `design-lock`, so no
    shas are recorded there and `fix`'s diff check covers (i) alone. The
    shas are set by function `recordLockedShas` in the same new file (*not
    yet existing*), only when a person passes `design-lock` or the
    amend-design gate. It holds them in memory until the run stops, and
    `checkLockedShas` compares against those in-memory values, never against
    `state.json` (*not yet existing*: the engine keeps no in-memory baseline
    of this kind today). `recordLockedShas` also writes them to the run's
    `state.json`, outside the working tree, as a record for `resume` only,
    which reads them back as the baseline (§3.2);
  - (ii) an engine check that counts DRIFT items over `check`'s whole reply
    and refuses `rule`'s `NO_DRIFT` when there is at least one, and that
    escalates a design-level item `rule` closed as accept-deviation, with
    the follow-up defining what marks an item design-level (its count may
    live in the file named under (iv));
  - (iii) an exclusion of the `design-lock` and amend-design gates from
    `--auto-approve` (today `cmd/oh-my-graph/autoapprove.go:46-60` accepts any
    gate);
  - (iv) an engine check, function `checkRulingIDs` in a new file
    `internal/coordinator/driftruling.go` (both *not yet existing*; the
    outline names no other file for (ii)'s count, so (ii)'s count may live
    here too),
    that counts DRIFT item ids over `check`'s whole reply as (ii) does and
    refuses `rule`'s ruling unless each id appears in its array exactly once
    and the array holds no id `check` did not report; and, function
    `checkRulingOutcomes` in the same new file (*not yet existing*), that
    refuses an unknown outcome and an outcome that contradicts the headline
    (amend-design under `RESOLVED:`, or an `AMEND_DESIGN:` array with no
    amend-design item);
  - (v) an engine check, function `checkDriftReport` in the same new file
    `internal/coordinator/driftruling.go` (*not yet existing*), that refuses a
    `DRIFT:` reply whose array is missing, cannot be parsed, holds an item
    with no `id` or an empty `id`, holds two items with the same `id`, or
    holds zero items, and escalates to a person.
- Documentation that changes with that PR: DESIGN.md's drift section
  (DESIGN.md:764-869), the `adr-driven-dev` header, and a changelog fragment.

### 3.5 Tests the implementation owes

All on loaded graphs and the fake runner; no real model.

1. `adr-driven-dev` splices `drift/baseline`, `drift/check`,
   `nego/interview`, `nego/rule`, `nego/fix` after `localrun`, then
   `recheck/baseline` and `recheck/check` after `nego/fix`, and
   `round1/review` depends on `recheck/check`.
2. `design-lock` is a `type: gate` that `impl` depends on, and `impl` no
   longer depends on `adr-apply` directly.
3. `drift/baseline`'s verify is bound from inputs only, with `HEAD` appended,
   and `nego/fix`'s is `<baseline> && make local`, with no artifact in either.
4. `driftNode` (`internal/graph/drift_review_test.go:15-22`) expects exactly
   one citer today. It must learn the second, and every pin in that file must
   hold for both citers.
5. `adr-driven-dev` lints clean, as `drift-review` does
   (`internal/graph/drift_review_lint_test.go:16-37`).
6. The fragments still declare no `feedback:` arc (one round, §2d).
7. If ADR 0045 lands: a NO_DRIFT ruling clears the amend-design gate and `fix`
   runs; an amend-design ruling pauses before `fix` (ADR 0045 draft §4.4,
   tests 1–3, 24).
8. Closure (i): with `fix` on the fake runner, a diff that touches the design,
   the requirements or the lock, or that changes the Makefile (one case for a
   target other than the verify target), `scripts/drift-baseline.sh` or a
   script the verify command calls, escalates to a person even when `fix`
   answers `PASS` and the verify passes. A diff that touches none of them
   does not. Separately, with shas recorded at `design-lock`: a change to the
   design, the requirements or the lock made by `impl`, by `nego/fix`, by
   `round1/apply` or `round2/apply`, or by `finalize`, each on the fake
   runner, escalates to a person, including when the lock is rewritten to
   match the edited files. No node's change moves the recorded shas; only a
   person passing `design-lock` or the amend-design gate does.
9. Closure (ii): a `check` reply of `NO_DRIFT` followed by `DRIFT:` and one
   item, and a plain `DRIFT:` reply, each make the engine refuse `rule`'s
   `NO_DRIFT`. A bare `NO_DRIFT` reply lets it pass. A design-level item ruled
   accept-deviation escalates to a person. A `RESOLVED:` array that omits
   items is closure (iv), test 11.
10. Closure (iii): `--auto-approve design-lock` and `--auto-approve` naming the
    amend-design gate are each refused at load, and another gate in the same
    graph is still approved.
11. Closure (iv): against a `check` report with items `D1` and `D2`, the
    engine refuses each of these rulings from `rule`: an array that omits
    `D2`; `RESOLVED: []`; an array that lists `D1` twice; and an array that
    adds `D3`, an id `check` did not report. An array that names `D1` and
    `D2` once each, with any outcomes, passes the id check. Against the same
    report, the engine also refuses: `RESOLVED:` with `D1` as amend-design
    (and no fix-code item, so `fix` would answer `PASS`); an item whose
    outcome is unknown (`"outcome":"ignore"`); and `AMEND_DESIGN:` whose
    items are all fix-code or accept-deviation. `AMEND_DESIGN:` with `D1` as
    amend-design reaches the amend-design stop, not `fix`.
12. Closure (v): six `check` replies, a `DRIFT:` with no array, a `DRIFT:`
    whose array does not parse, a `DRIFT:` whose array holds an item with
    no `id`, a `DRIFT:` whose array holds an item with `"id":""`, a `DRIFT:`
    whose array holds two distinct items both with `"id":"D1"`, and
    `DRIFT: []`, are each refused by the engine and escalate to a
    person. Against each of them, `DRIFT: []` included, `rule` is never
    run, so no ruling, `RESOLVED: []` included, reaches the id check.
13. The second check (§2d): after `fix` answers `PASS` with its verify
    passing, a `recheck/check` reply of `DRIFT:` with one item, and one of
    `NO_DRIFT` followed by `DRIFT:` and one item, each escalate to a person
    before `round1` runs. The six malformed replies of test 12, from
    `recheck/check`, are each refused and escalate. A bare `NO_DRIFT` lets
    `round1` run, unless the design, the requirements or the lock changed
    after `design-lock`: then closure (i)'s comparison still escalates.
14. Closure (i), the in-memory baseline: with shas recorded at
    `design-lock`, the shas in `state.json` are changed mid-run, on the fake
    runner, to match an edited design. The comparison still uses the
    in-memory values, and it escalates to a person when a locked file
    changed. With the locked files unchanged, the altered `state.json` alone
    does not move the comparison's baseline.

### 3.6 What would show this decision wrong

- **The interview misstates authors.** If, on dogfood runs, rulings often turn
  on an interview reason that the author (asked in person) disowns, a fresh
  session is not enough, and §2a's revisit conditions are worth working on.
- **Checks find nothing because the checker is too soft, or everything because
  it is too strict.** If most `DRIFT:` items are ruled accept-deviation, or
  real drift is found later in review rounds that the check passed, the check
  prompt or the requirements format is wrong, not this split.
- **One round is not enough.** If `fix` often leaves fix-code items unresolved
  (the second check after `fix` escalates them, §2d), and the person mostly
  sends them back for another fix, the default should grow, with an explicit
  `max`.
- **The captain becomes a bottleneck.** If amend-design stops pile up
  unanswered, a delegate rule is needed. That reopens §2c, not the split.
- **The `design-lock` pause is routinely rubber-stamped.** If the person
  approves without reading the design, the lock no longer means a person read
  the spec, and the gate buys nothing.
- **Drift lands after the check.** If round applies or `finalize` regularly
  introduce drift, the check sits in the wrong place, or a later verify must
  re-run the baseline.
