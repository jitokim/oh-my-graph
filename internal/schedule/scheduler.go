// Package schedule drives the DAG: it walks the graph in dependency order,
// runs the ready set concurrently under a cap, and enforces the run policy
// (success checks, flat retry, halt-on-fail). It owns coordination only — it
// asks the injected NodeRunner to execute a node, the injected Verifier to run
// a node's evidence check, the injected worktree.Provider to resolve a node's
// managed checkout, the Handoff to resolve inputs and persist outputs, and the
// RunLedger to record results. It never spawns a process itself and never
// learns whether a real claude ran, what actually ran a verification, or
// whether a real git created a worktree — which is exactly what lets the
// whole engine be tested against a FakeRunner, a FakeVerifier and a
// worktree.FakeManager.
package schedule

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"

	"github.com/jitokim/oh-my-graph/internal/fence"
	"github.com/jitokim/oh-my-graph/internal/gate"
	"github.com/jitokim/oh-my-graph/internal/graph"
	"github.com/jitokim/oh-my-graph/internal/handoff"
	"github.com/jitokim/oh-my-graph/internal/ledger"
	"github.com/jitokim/oh-my-graph/internal/runfeed"
	"github.com/jitokim/oh-my-graph/internal/runner"
	"github.com/jitokim/oh-my-graph/internal/runstate"
	"github.com/jitokim/oh-my-graph/internal/verify"
	"github.com/jitokim/oh-my-graph/internal/worktree"
)

// Concurrency bounds: the default ready-set width and the hard ceiling no graph
// may exceed. The default permission mode is unattended, and is spelled by
// graph's constant rather than a literal — the same set the load-time validator
// enforces, so the default can never be a mode a graph would be refused for.
const (
	defaultConcurrency   = 4
	globalConcurrencyCap = 10
	// DefaultPermissionMode is what a node declaring no permission_mode runs
	// under. `auto` puts a call no allow rule matched to the CLI's own
	// classifier, which approves or denies it on the spot; `dontAsk`, the
	// default before this, resolved the same call to an unanswerable ask and
	// therefore a DENY. Neither prompts: a node is a headless subprocess with
	// no TTY to answer on, and claude 2.1.241 carries a denial reason for
	// exactly that case rather than code that waits ("Action requires
	// interactive approval and permission prompts are not available in this
	// context"). So the switch changes which calls are refused, never whether
	// a refusal can hang the node.
	//
	// Every other layer of the ceiling still binds — a deny rule is evaluated
	// before the classifier is asked at all, and --tools removes a tool rather
	// than gating it (docs/adr, SECURITY.md "Ceiling layers").
	//
	// Exported because it is not only a fallback but a fact about a run that
	// outlives the process: the CLI records it into state.json so a later
	// `resume` can put the run back under the mode it started in. One constant
	// for the resolution and the record, so a second literal cannot drift.
	DefaultPermissionMode = graph.PermissionAuto
)

// predicateVerify is the success_check predicate name carried by a failed
// evidence check — the one string the error, the ledger detail and the
// verify_failed retry cause must all agree on.
const predicateVerify = "verify"

// predicateResultMinBytes is the success_check predicate name of a result
// shorter than its result_min_bytes floor (#446).
const predicateResultMinBytes = "result_min_bytes"

// maxDetailRunes is the one shared bound on a detail string — applied, after
// capDetail has sanitised the string for the terminal, at every point a
// message becomes a ledger/snapshot/event Detail: a verification
// command's output tail (outputTail), every cause in failRecord, a
// session-limit pause's node list (runFinishedEvent), and both halves of a
// feedback round's narration (judgeFeedback). Enough to see the
// failing assertion, short enough not to swamp the end-of-run table or an
// events.jsonl line (which must stay tailable even when an error is
// arbitrarily long).
const maxDetailRunes = 240

// capDetail sanitises a detail string for the terminal and then bounds it at
// maxDetailRunes, keeping the TAIL and marking the cut — the same choice
// tailOf and outputTail make, because this codebase's long strings put the
// payload last (a stderr complaint, a failing command's output) and the head
// they lose (the node id, the predicate) is carried separately by every
// surface that shows a Detail.
//
// A Detail carries model-, repo- and verify-controlled text, and it reaches a
// person's terminal on every surface that shows one — the end-of-run ledger
// table, `watch`, the serve live view — by way of state.json and
// events.jsonl. fence.SanitizeTerminalLine runs FIRST, so the bound applies to
// the cleaned text and an escape sequence can never be cut in half into
// something that survives (#349). Only the rendered Detail is cleaned: a
// verdict is still judged on the raw verify.Result.Output, and the
// feedback/retry evidence quoted to a model keeps its raw text.
func capDetail(s string) string {
	s = fence.SanitizeTerminalLine(s)
	if runes := []rune(s); len(runes) > maxDetailRunes {
		return "…" + string(runes[len(runes)-maxDetailRunes:])
	}
	return s
}

// Recorder persists the run's resumable snapshot (internal/runstate) as the
// run progresses. The Scheduler talks to this narrow interface and never
// imports runstate's concrete SnapshotRecorder itself, so a scheduler test can
// inject a fake with zero filesystem I/O — exactly the seam gate.GateController
// and verify.Verifier already are (DESIGN.md, "The Scheduler talks to a
// Recorder interface and defaults to a no-op, so nothing about persistence
// leaks into the engine's tests").
type Recorder interface {
	// RecordNode is called when a node reaches a terminal verdict — pass, fail,
	// gate-approved, or gate-rejected — so the snapshot stays current after
	// EVERY node, not only at a gate pause (DESIGN.md, "Snapshot writes happen
	// after every node"). It is NOT called exactly once per node: a feedback
	// declarer (ADR 0010) also records a verdict-LESS marker for every round it
	// fires (judgeFeedback), so a node inside a feedback loop arrives
	// here several times before its terminal record lands. An implementation
	// must treat a later call as SUPERSEDING the earlier one rather than as a
	// second node — runstate.SnapshotRecorder carries the superseded round's
	// cost forward for exactly this reason.
	// A non-nil error here is non-fatal to this leg (the
	// ledger still renders this run's own summary correctly), but it is not a
	// cosmetic gap: the node stays absent from the persisted state, so a later
	// resume built from this file would not know it ran and would re-execute
	// it — a real cost, not just a blank in the printed table — which is why
	// it is surfaced on the progress feed rather than silently swallowed.
	RecordNode(nodeID string, rec runstate.NodeRecord) error
	// RecordGateDecision records an approve/reject/pause decision against a
	// gate node, independent of RecordNode (see runstate.SnapshotRecorder for
	// why a reject needs its own durable slot). Also non-fatal on error.
	RecordGateDecision(gateNodeID string, decision runstate.GateDecision) error
	// RecordPause is called once per Run(), after in-flight siblings have
	// drained, when the run stops launching new work at gateNodeID. Unlike the
	// other methods, a failure here MUST be treated as fatal by the caller:
	// a pause whose state was not persisted is an unrecoverable stop and must
	// not be reported as a clean one (DESIGN.md, "a snapshot write failure at a
	// gate pause is fatal").
	RecordPause(gateNodeID string) error
	// RecordLimitPause is called at most once per Run(), after in-flight
	// siblings have drained, when the leg stopped on a usage limit: it
	// persists the run-level record of that pause (runstate.LimitPause, ADR
	// 0031 §8.1). The record is for display only and changes no control flow,
	// so like RecordNode a failure here is non-fatal — surfaced on the
	// progress feed, never a change to Run's returned error.
	RecordLimitPause(pause runstate.LimitPause) error
}

// noopRecorder is the Recorder default: a scheduler test (or any caller that
// doesn't care about resume) that never injects one just doesn't persist,
// rather than needing a temp directory it never inspects.
type noopRecorder struct{}

func (noopRecorder) RecordNode(string, runstate.NodeRecord) error           { return nil }
func (noopRecorder) RecordGateDecision(string, runstate.GateDecision) error { return nil }
func (noopRecorder) RecordPause(string) error                               { return nil }
func (noopRecorder) RecordLimitPause(runstate.LimitPause) error             { return nil }

// EventSink receives one structured runfeed.Event per lifecycle transition —
// the third destination fed from the same hook points as the ProgressWriter
// (the human line) and the Recorder (the resumable snapshot), so the three can
// never disagree about what happened. The concrete implementation is
// runfeed.StreamWriter (events.jsonl — the consumer contract, docs/RUN-FEED.md),
// matched structurally so the Scheduler never imports it, exactly like
// Recorder and runstate.SnapshotRecorder. An Emit error is non-fatal: the
// event stream exists for an external consumer, and a consumer's feed must
// never fail the run it is watching — it is warned about on the progress feed
// instead (see emitEvent).
type EventSink interface {
	Emit(e runfeed.Event) error
}

// noopEventSink is the EventSink default: a caller that doesn't care about the
// consumer feed (scheduler tests) just doesn't emit one.
type noopEventSink struct{}

func (noopEventSink) Emit(runfeed.Event) error { return nil }

// Options configures a Scheduler at construction. Zero values are the safe
// defaults: use the graph's own concurrency, halt on the first failure.
type Options struct {
	// Concurrency overrides the graph's declared cap. 0 means "use the graph's".
	// The effective value is always clamped to globalConcurrencyCap.
	Concurrency int
	// ContinueOnFail prunes only a failed node's subtree instead of halting the
	// whole run (the --continue-on-fail flag). It ORs with the graph's own
	// `on_fail: continue` declaration — either saying continue means continue
	// (see effectiveContinueOnFail) — so a false here still continues when the
	// graph itself opted in.
	ContinueOnFail bool
	// DefaultPermissionMode is the mode a node declaring none runs under. Empty
	// means DefaultPermissionMode, this package's constant — which is what every
	// fresh run wants. A resumed leg passes the mode its snapshot recorded
	// instead, so a run keeps the default it was launched under for the rest of
	// its life rather than changing mode halfway through because the binary was
	// upgraded between legs (runstate.Snapshot.DefaultPermissionMode).
	DefaultPermissionMode string
	// Gate resolves gate nodes. Defaults to gate.PauseController: a gate node
	// pauses the run unless a caller (resume) injects a RecordedController.
	Gate gate.GateController
	// Recorder persists the resumable snapshot. Defaults to a no-op.
	Recorder Recorder
	// EventSink receives one structured event per lifecycle transition — the
	// events.jsonl consumer feed (docs/RUN-FEED.md). Defaults to a no-op.
	EventSink EventSink
	// ProgressWriter receives one line per node lifecycle event (start, pass,
	// fail, retry) as the run executes, so a long-running graph doesn't leave
	// the terminal looking dead. Defaults to os.Stderr; pass io.Discard to
	// silence it (tests do this).
	ProgressWriter io.Writer
	// Heartbeat is how often a running node prints its `… <id>  still running
	// (<elapsed>)` line to ProgressWriter, so a node that takes half an hour
	// does not leave the terminal looking dead between `▶ running…` and its
	// verdict (#284). 0 means DefaultHeartbeat. A gate never ticks — waiting
	// on a human is not running — and a retried attempt gets its own window,
	// elapsed still counted from the node's first `▶`. Not user-tunable in
	// this change: no flag, no env var.
	Heartbeat time.Duration
	// NewTicker makes the heartbeat's ticker: it returns the channel ticks
	// arrive on and the function that stops it. Defaults to time.NewTicker.
	// Tests inject a channel they own and a no-op stop, so no test sleeps.
	NewTicker func(time.Duration) (<-chan time.Time, func())
	// Now is the clock a node's elapsed time is measured on — the heartbeat's
	// elapsed and the verdict's recorded duration alike, so the two always
	// agree. Defaults to time.Now. Tests inject a value they advance by hand.
	Now func() time.Time
	// Verifier runs the command a node's success_check.verify declares — the
	// second exec seam, separate from the NodeRunner because a verification is
	// not a claude invocation (docs/adr/0002). Defaults to
	// verify.RefusingVerifier, so a caller that forgot to inject one fails
	// loudly instead of quietly spawning a real process. A graph whose nodes
	// declare no verify never touches it.
	Verifier verify.Verifier
	// Worktrees provisions the managed git worktree a node declaring
	// `worktree: <name>` runs in — one checkout per unique name per run,
	// shared by every node naming it — the third exec seam, separate from
	// NodeRunner and Verifier because provisioning a checkout is neither a
	// claude invocation nor an evidence command (docs/adr/0005). Defaults to
	// worktree.RefusingProvider, so a caller that forgot to inject one fails
	// loudly instead of quietly spawning git. A graph whose nodes declare no
	// worktree never touches it.
	Worktrees worktree.Provider
	// ToolPolicies is the per-node tool ceiling keyed by node id. A node with
	// an entry runs under that COMPLETE policy — the entry is the whole story
	// for that node, not extra restrictions merged onto its declaration, so
	// there is no place for a half-applied ceiling to hide.
	//
	// A nil map means "no ceiling was imposed": every node then runs under its
	// own allowed_tools alone. That is the hand-written `run` path, whose argv
	// is exactly what it always was. A NON-nil map is auto mode's, and it must
	// carry an entry for every node — a partial map fails the missing node
	// loudly rather than running it uncapped (see policyFor). The Scheduler
	// only forwards policies; deciding what belongs in one is the
	// coordinator's job.
	ToolPolicies map[string]runner.ToolPolicy
	// Model is the model every node of this run answers with, rendered as
	// `--model <value>` on a Claude node's argv. It is ONE value for the run
	// rather than a per-node map because it answers a question with one answer:
	// which model did the operator choose (coordinator.Plan.Model, read from one
	// key of their settings file — ADR 0037).
	//
	// Empty is the default and means no flag at all: the hand-written `run` path
	// passes nothing here, because such a node loads the operator's own settings
	// itself and would get the same model through them. Only the planned path
	// sets it, and only because `--setting-sources ""` withholds the file the
	// preference lives in.
	//
	// It is NOT part of the ceiling and must not be read as a sixth layer:
	// ToolPolicies bounds what a node may DO, and a model name grants no tool,
	// loads no file and runs no hook. It sits beside ToolPolicies here for the
	// same reason NodeInvocation.Model sits outside ToolPolicy.
	Model string
	// Conventions is the operator's staged conventions prefix (ADR 0041), put
	// in front of the prompt of every spawn that resumes nothing. Empty is the
	// default and prefixes nothing, so a run without `auto --conventions` is
	// byte-identical to one before the field existed.
	//
	// It is applied at the s.runner.Run call and never enters basePrompt, so a
	// retry — which always starts cold — gets it once and a session-resuming
	// first attempt, whose parent's turn already held it, does not (§2.2). It is
	// added after Interpolate, so the operator's text is never
	// template-processed. Like Model, it is not part of the ceiling: it grants
	// no tool, path, hook or server.
	Conventions string
	// CompletedNodes is the set of node ids an earlier leg already completed
	// successfully — nil (the zero value) for a fresh `run`/`auto`, where
	// nothing has completed yet. `resume` passes runstate.Snapshot.CompletedNodes()
	// so Run seeds its initial ready set from graph.ReadyGiven(CompletedNodes)
	// instead of graph.Roots(), and seeds each node's in-degree accounting for
	// parents already done — the mechanism that keeps a resumed leg from
	// re-running (and re-paying for) work the first leg already finished
	// (DESIGN.md, "resume recomputes them: Graph.ReadyGiven(done) ...").
	// graph.Roots() is defined as ReadyGiven(nil), so a nil CompletedNodes
	// reproduces the exact fresh-run behaviour this field didn't change.
	//
	// CompletedNodes is deliberately pass-only (see runstate.Snapshot.
	// CompletedNodes): a FAILED node must NOT count as done here, or its
	// dependents would read as unblocked and a --continue-on-fail subtree that
	// was pruned in an earlier leg would wrongly un-prune on resume. Use
	// SettledNodes, not this field, to stop a failed node itself from
	// relaunching.
	CompletedNodes map[string]bool
	// SettledNodes is the set of node ids that reached ANY terminal verdict —
	// pass or fail — in an earlier leg, and so are not launched again on resume
	// by the ordinary ready-set path. nil (the zero value) for a fresh
	// `run`/`auto`.
	//
	// "Not again" is a default, not an absolute: a feedback arc (ADR 0010) that
	// fires re-arms its whole loop body, and a re-armed node launches even
	// though it is settled (see launch's `rearmed` check). That is the point of
	// a feedback edge — the body's earlier verdict is exactly what the arc is
	// reacting to — and the re-arm is deliberately scoped to the loop body, so
	// nothing outside it loses this guard.
	//
	// This is separate from CompletedNodes on purpose. CompletedNodes (pass
	// only) answers "whose dependents may proceed"; SettledNodes (pass or
	// fail) answers "what must not run again". Collapsing them into one set
	// would break one property or the other: seeding ReadyGiven's `done` with
	// a FAILED node would wrongly satisfy its dependents' dependency (un-
	// pruning a --continue-on-fail subtree); seeding it with pass-only alone
	// lets `resume` recompute a failed node as still-ready, since its own
	// dependencies were satisfied — the bug this field fixes: a node that
	// failed on an earlier leg would otherwise re-run (and re-add a second
	// ledger row for) a failure --continue-on-fail already decided was final.
	// `resume` passes runstate.Snapshot.SettledNodes(); CompletedNodes keeps
	// deciding topology, SettledNodes only gates re-launch.
	SettledNodes map[string]bool
	// SerializedVerifyNodes is the set of node ids whose success_check.verify
	// must run one at a time, run-wide: while one of them is verifying, no
	// other member may start its own verification. nil (the zero value) is
	// today's behaviour — every verification runs as soon as its node settles,
	// concurrently with any other.
	//
	// It exists for the evidence command auto mode attaches to a plan's sink
	// nodes (ADR 0016 §2), and coordinator.InjectedVerifyNodes is what fills
	// it. The serialization is LOAD-BEARING, not a nicety, and it has two
	// independent reasons — neither of which is the ORDERING of the checks:
	//
	//   - flake: two concurrent `./gradlew build` invocations in one project
	//     directory contend for the build daemon's locks, and a flaky check is
	//     worse than a slow one;
	//   - a build WRITES (build/, target/, node_modules/, generated sources),
	//     so two concurrent builds of one directory can each fail on the
	//     other's half-written output, and neither result then describes the
	//     tree the user has.
	//
	// The ordering property holds without this field and must not be attributed
	// to it: verifyEvidence runs at the START of its node's settlement, but
	// still after that node's own subprocess, and every non-sink is an ancestor
	// of a sink — so the last-STARTING check begins after every node's
	// subprocess has ended whether or not the checks are serialized.
	//
	// So relaxing this owes a replacement argument, not a benchmark: a
	// measurement showing Gradle tolerates concurrency buys a faster check only
	// together with an argument for why one build may read another's output
	// mid-write.
	//
	// It removes interference between CHECKS, not skew between a check and a
	// still-running node: a node re-run by a retry or a feedback round spawns
	// while another member's check may be running. The RUN's verdict stays
	// sound (every sink must pass, and the last check to start ran after every
	// subprocess); a particular node's check result is best-effort.
	SerializedVerifyNodes map[string]bool
	// VerifyOnResultMismatchNodes is the set of node ids whose
	// success_check.verify still runs when the reply missed result_matches
	// (#468). nil (the zero value) is today's behaviour — cheapest predicates
	// first, and a node that failed one never reaches its verify.
	//
	// It exists for the same injected evidence command SerializedVerifyNodes
	// does, and coordinator.InjectedVerifyNodes fills it on both legs of an
	// auto run. Without it a planned sink whose check reply was picky left no
	// build evidence in state.json, and the goal assessor could not tell a
	// broken tree from a strict reviewer.
	//
	// The run here is EVIDENCE ONLY. The node still fails on result_matches:
	// its cause, retry token, feedback payload and judgment are the
	// result_matches *NodeCheckError's, whatever the command did. A passing
	// verify never turns the node into a PASS, and a failing or broken one
	// never replaces the cause. Only the VerificationRecord is kept. Only a
	// reply that did not match counts — an invalid pattern, an exit_zero or a
	// result_min_bytes failure still skips the verify.
	//
	// It is not engine-wide because hand-written graphs rely on result_matches
	// gating verify: their verify commands have side effects.
	// graphs/gated-dev.yaml's review verify writes the approval ref
	// refs/omg-approved/... and must never run for a FINDINGS review;
	// graphs/self-dev.yaml's review-verdict relies on a FINDINGS reply never
	// reaching verify; merge-shepherd's verifies act too. A --verify-cmd is the
	// user's own build command, attached by trusted code, and has no such role.
	VerifyOnResultMismatchNodes map[string]bool
	// NodeRounds seeds each node's current feedback round for a resumed leg
	// (ADR 0010): the resume path derives it from a declarer's non-terminal
	// marker record (round k → every body node resumes at round k), so the
	// leg's events and snapshot records carry the right round and the
	// declarer's remaining budget is max − k. nil for a fresh run — every
	// node starts at round 0.
	NodeRounds map[string]int
	// CarriedRecords is the node records an earlier leg left in state.json —
	// nil for a fresh run. The scheduler reads only each PASS record's
	// ReportedCostUSD, as the baseline a session child launched in THIS leg
	// subtracts when it resumes that node's session (#398): the figure lived
	// only in memory on the leg that ran the parent. A record without one
	// (unknown, or written before the field existed) seeds an unknown
	// baseline, so such a child records its cost unknown with a note.
	CarriedRecords map[string]runstate.NodeRecord
	// OpeningAccounting is accounting completed immediately before this
	// scheduler leg opened, currently the planner phase of an auto run. It is
	// attached to run_started so the phase transition is durable in one event.
	OpeningAccounting RunAccounting
	// Engine is the build stamp of the binary running this leg (#373), copied
	// onto run_started so each leg names the build that ran it. The zero value
	// writes no stamp.
	Engine runfeed.Engine
}

// RunAccounting is provider accounting attached to a run lifecycle boundary.
type RunAccounting struct {
	CostUSD     float64
	CostUnknown bool
	Usage       runfeed.TokenUsage
}

// Scheduler executes graphs. Construct it with NewScheduler (constructor
// injection — no globals); its collaborators are supplied per Run.
type Scheduler struct {
	runner         runner.NodeRunner
	continueOnFail bool
	// defaultPermissionMode is resolved once at construction, never empty:
	// Options' value if the caller supplied one (a resumed leg), otherwise the
	// package constant.
	defaultPermissionMode string
	concurrency           int
	gate                  gate.GateController
	verifier              verify.Verifier
	worktrees             worktree.Provider
	progress              io.Writer
	recorder              Recorder
	events                EventSink
	// toolPolicies is the per-node tool ceiling keyed by node id (nil for
	// hand-written graphs). A missing key means "no ceiling was imposed" — see
	// buildInvocation.
	toolPolicies map[string]runner.ToolPolicy
	// model is the run-wide model choice, empty for a hand-written run — see
	// Options.Model.
	model string
	// conventions is the run-wide conventions prefix, empty for none — see
	// Options.Conventions.
	conventions string
	// completedNodes is the set of node ids an earlier leg already finished —
	// see Options.CompletedNodes.
	completedNodes map[string]bool
	// settledNodes is the set of node ids that reached ANY terminal verdict in
	// an earlier leg (pass or fail) — see Options.SettledNodes.
	settledNodes map[string]bool
	// nodeRounds seeds the feedback state per Run — see Options.NodeRounds.
	nodeRounds map[string]int
	opening    RunAccounting
	engine     runfeed.Engine
	// serializedVerify is the set of node ids whose verifications are mutually
	// exclusive run-wide — see Options.SerializedVerifyNodes.
	serializedVerify map[string]bool
	// verifyOnResultMismatch is the set of node ids whose verify still runs,
	// as evidence only, on a result_matches miss — see
	// Options.VerifyOnResultMismatchNodes.
	verifyOnResultMismatch map[string]bool
	// verifyMu is that mutual exclusion. It is held ONLY across a member's
	// verify.Verifier call, never across a node's subprocess or a snapshot
	// write, so a serialized check cannot stall anything but another
	// serialized check.
	verifyMu sync.Mutex
	// feedback is this Run's view of every feedback arc: rounds, bodies,
	// re-arming in-degrees (ADR 0010). Built by execute() from the graph it
	// is handed — the one piece of per-run state the Scheduler holds, which
	// is safe because every caller constructs a Scheduler per run; a second
	// sequential Run simply rebuilds it.
	feedback *feedbackState
	// progressMu serializes writes to progress: parallel nodes emit events from
	// separate goroutines, and io.Writer (e.g. a *bytes.Buffer) is not safe for
	// concurrent use without one.
	progressMu sync.Mutex
	// heartbeat, newTicker and now are Options.Heartbeat, NewTicker and Now
	// resolved to their defaults — see heartbeat.go.
	heartbeat time.Duration
	newTicker func(time.Duration) (<-chan time.Time, func())
	now       func() time.Time
	// heartbeats maps an in-flight node id to its ticking goroutine, guarded
	// by heartbeatMu: startHeartbeat adds, stopHeartbeat removes and joins.
	heartbeats  map[string]*heartbeat
	heartbeatMu sync.Mutex
	// reportedCosts maps a node id to the raw CLI-reported cost of its last
	// passed execution in this leg, guarded by reportedCostMu — the baseline a
	// session child subtracts (sessioncost.go, #398).
	reportedCosts  map[string]reportedCost
	reportedCostMu sync.Mutex
}

// NewScheduler builds a Scheduler bound to a NodeRunner. The runner is the seam:
// production injects CLIRunner, tests inject FakeRunner.
func NewScheduler(nodeRunner runner.NodeRunner, opts Options) *Scheduler {
	gateController := opts.Gate
	if gateController == nil {
		gateController = gate.NewPauseController()
	}
	verifier := opts.Verifier
	if verifier == nil {
		verifier = verify.NewRefusingVerifier()
	}
	worktrees := opts.Worktrees
	if worktrees == nil {
		worktrees = worktree.NewRefusingProvider()
	}
	progressWriter := opts.ProgressWriter
	if progressWriter == nil {
		progressWriter = os.Stderr
	}
	heartbeatInterval := opts.Heartbeat
	if heartbeatInterval <= 0 {
		heartbeatInterval = DefaultHeartbeat
	}
	newTicker := opts.NewTicker
	if newTicker == nil {
		newTicker = realTicker
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	recorder := opts.Recorder
	if recorder == nil {
		recorder = noopRecorder{}
	}
	eventSink := opts.EventSink
	if eventSink == nil {
		eventSink = noopEventSink{}
	}
	permissionMode := opts.DefaultPermissionMode
	if permissionMode == "" {
		permissionMode = DefaultPermissionMode
	}
	return &Scheduler{
		runner:                 nodeRunner,
		continueOnFail:         opts.ContinueOnFail,
		defaultPermissionMode:  permissionMode,
		concurrency:            opts.Concurrency,
		gate:                   gateController,
		verifier:               verifier,
		worktrees:              worktrees,
		progress:               progressWriter,
		recorder:               recorder,
		events:                 eventSink,
		toolPolicies:           opts.ToolPolicies,
		model:                  opts.Model,
		conventions:            opts.Conventions,
		completedNodes:         opts.CompletedNodes,
		settledNodes:           opts.SettledNodes,
		nodeRounds:             opts.NodeRounds,
		opening:                opts.OpeningAccounting,
		engine:                 opts.Engine,
		serializedVerify:       opts.SerializedVerifyNodes,
		verifyOnResultMismatch: opts.VerifyOnResultMismatchNodes,
		heartbeat:              heartbeatInterval,
		newTicker:              newTicker,
		now:                    now,
		heartbeats:             map[string]*heartbeat{},
		reportedCosts:          carriedReportedCosts(opts.CarriedRecords),
	}
}

// Run executes g to completion, coordinating through h (inputs/outputs) and
// recording into led. It returns nil only when every node passed. On failure it
// returns a *HaltError (default: the first failure cancelled the run and killed
// in-flight siblings) or a *RunFailedError (continue-on-fail, or a rejected
// gate: some subtrees were pruned but independent branches finished) or a
// *PausedError (a gate decision paused the run — see the pause handling
// below, ADR 0003).
//
// Run also brackets the leg on the event stream: run_started before any node
// launches, run_finished (with the leg's outcome) after everything has
// settled — the run-level halves of the same per-transition feed the node
// helpers emit (see EventSink). Bracketing here rather than at the CLI keeps
// every lifecycle emission behind one seam.
func (s *Scheduler) Run(ctx context.Context, g *graph.Graph, h *handoff.Handoff, led *ledger.RunLedger) error {
	s.emitEvent(runfeed.Event{
		Type: runfeed.EventRunStarted, CostUSD: s.opening.CostUSD,
		CostUnknown: s.opening.CostUnknown, Usage: s.opening.Usage,
		Engine: s.engine,
	})
	err := s.execute(ctx, g, h, led)
	s.emitEvent(runFinishedEvent(err))
	return err
}

// haltCause records which node's failure halted the run, so a sibling the halt
// cancelled can be recorded with the causal story — `cancelled: run halted
// after node "X" failed` — instead of the Go plumbing string ("claude run:
// context canceled") its cancellation surfaces as. It is written strictly
// BEFORE the shared context is cancelled (the errgroup cancels only after the
// failing node's goroutine returns, and note runs before that return), so any
// sibling that observes the cancellation is guaranteed to see the cause set.
type haltCause struct {
	mu     sync.Mutex
	nodeID string
}

// note records the failing node, first writer wins: concurrent failures may
// race to halt, but the run tells one story.
func (c *haltCause) note(nodeID string) {
	c.mu.Lock()
	if c.nodeID == "" {
		c.nodeID = nodeID
	}
	c.mu.Unlock()
}

// explain rewrites a context-cancellation error into the halt's causal story
// when a halt is on record. Every other error passes through untouched — in
// particular a cancellation with no halt recorded (the user's own Ctrl-C
// cancels the same context) and a per-node timeout (DeadlineExceeded), which
// is that node's own failure, not collateral of someone else's.
func (c *haltCause) explain(err error) error {
	if !errors.Is(err, context.Canceled) {
		return err
	}
	c.mu.Lock()
	nodeID := c.nodeID
	c.mu.Unlock()
	if nodeID == "" {
		return err
	}
	return fmt.Errorf("cancelled: run halted after node %q failed", nodeID)
}

// execute is Run's body — everything between the run_started/run_finished pair.
func (s *Scheduler) execute(ctx context.Context, g *graph.Graph, h *handoff.Handoff, led *ledger.RunLedger) error {
	sem := make(chan struct{}, effectiveConcurrency(s.concurrency, g.Concurrency))
	continueOnFail := effectiveContinueOnFail(s.continueOnFail, g)
	s.feedback = newFeedbackState(g, s.nodeRounds)
	grp, ctx := errgroup.WithContext(ctx)
	halt := &haltCause{}

	var mu sync.Mutex
	// inDegree seeds each node's remaining-parent count against s.completedNodes,
	// not just len(DependsOn): a fresh run has none completed, so this reduces to
	// the plain count exactly as before; a resumed leg's parents already marked
	// complete no longer count against it, so a node whose only pending parent
	// was finished in an earlier leg becomes ready immediately instead of waiting
	// on a re-run of it (DESIGN.md, "the scheduler seeds each node's in-degree as
	// len(DependsOn) - (parents already completed)").
	inDegree := make(map[string]int, len(g.Nodes))
	for _, n := range g.Nodes {
		remaining := 0
		for _, parent := range n.DependsOn {
			if !s.completedNodes[parent] {
				remaining++
			}
		}
		inDegree[n.ID] = remaining
	}

	var failMu sync.Mutex
	var prunedFailures []string

	// rearmed (guarded by mu, like inDegree) is the set of node ids a fired
	// feedback arc has re-armed this leg. It exists for the resumed-leg case:
	// a body node that PASSED in an earlier leg is in settledNodes, and
	// without this override the launch guard below would refuse to re-run it
	// — but a fired arc supersedes that verdict for exactly the body's nodes
	// (the marker made that durable), so membership here bypasses the guard.
	// settledNodes itself stays untouched: it is the caller's map.
	rearmed := make(map[string]bool)

	// pauseMu guards the run's pause state: pausedAt (the id of the gate whose
	// DecisionPause first stopped the run, or "" while no gate has paused it)
	// and limitedNodes/limitCause (the nodes whose subprocess hit the
	// subscription session limit, and the first one's captured cause — ADR
	// 0009). Both are the mechanism behind "stop launching new work but drain
	// what's in flight" — unlike halt-on-fail, a pause deliberately does NOT
	// cancel ctx (ADR 0003, "this is the one place the halt path does not
	// cancel the context"), so an in-flight sibling runs to completion
	// normally — and a draining sibling may itself hit the limit and join
	// limitedNodes. What stops is new launches: every successful node checks
	// this state before enqueuing its own dependents, so the moment anything
	// pauses, the wavefront of new work stops advancing while whatever already
	// started keeps running.
	var pauseMu sync.Mutex
	var pausedAt string
	var limitedNodes []string
	var limitCause string

	var launch func(id string)
	launch = func(id string) {
		mu.Lock()
		wasRearmed := rearmed[id]
		mu.Unlock()
		if s.settledNodes[id] && !wasRearmed {
			// This node already reached a terminal verdict (pass or fail) in
			// an earlier leg. A PASS never reaches here at all — it is
			// excluded from the initial ReadyGiven(completedNodes) set and
			// its in-degree never re-zeroes it — but a FAILED node's own
			// dependencies were satisfied for it to have run at all, so
			// without this guard resume would hand it right back as ready
			// and re-run (and re-pay for, and double-record in the ledger) a
			// failure --continue-on-fail already decided was final for this
			// run (see Options.SettledNodes).
			return
		}
		node, _ := g.NodeByID(id)
		grp.Go(func() error {
			// With ctx already cancelled and a slot free, both select cases
			// are ready and Go picks one at random — so check ctx before the
			// select, and again once the slot is held in case the
			// cancellation landed between the two: a node is never started
			// on a cancelled run (#432).
			if err := ctx.Err(); err != nil {
				return err
			}
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return ctx.Err()
			}
			// A cancel landing between the check above and the select, with a
			// slot free, leaves both cases ready and Go picks one at random, so
			// check again. No test can pin this window: a goroutine already
			// waiting in the select wakes on ctx.Done before the slot frees.
			if err := ctx.Err(); err != nil {
				<-sem
				return err
			}
			defer func() { <-sem }()

			if err := s.runNode(ctx, node, h, led, halt); err != nil {
				var pause *pauseSignal
				if errors.As(err, &pause) {
					pauseMu.Lock()
					if pausedAt == "" {
						pausedAt = pause.NodeID
					}
					pauseMu.Unlock()
					return nil
				}
				var limit *limitSignal
				if errors.As(err, &limit) {
					// A session limit pauses the run BEFORE the failure
					// policies below can see it: it is not the node's failure
					// (continue-on-fail must not prune its subtree as final)
					// and not a reason to kill in-flight siblings (halt must
					// not cancel them) — they drain, exactly as at a gate
					// pause (ADR 0009).
					pauseMu.Lock()
					limitedNodes = append(limitedNodes, limit.NodeID)
					if limitCause == "" {
						limitCause = limit.Cause
					}
					pauseMu.Unlock()
					return nil
				}
				var feedback *feedbackSignal
				if errors.As(err, &feedback) {
					// A fired feedback arc (ADR 0010) — the fourth intercepted
					// signal. The non-final record trio is already durable
					// (judgeFeedback wrote it); what happens here is pure
					// scheduling. A pause elsewhere suppresses the relaunch
					// exactly as it suppresses a successful node's dependents
					// — the marker means a later resume re-enters the loop.
					pauseMu.Lock()
					paused := pausedAt != "" || len(limitedNodes) > 0
					pauseMu.Unlock()
					if paused {
						return nil
					}
					// Re-arm the body: clear each member's completed status by
					// re-seeding its in-degree counting only IN-BODY parents
					// (out-of-body parents ran once and stay satisfied), mark
					// the members re-armed so a cross-leg settled verdict
					// cannot block their relaunch, and launch the target —
					// the one body node whose in-body in-degree is zero.
					// Independent branches are untouched. All body nodes had
					// settled before the declarer could fail, so no member is
					// in flight while this rewires it.
					mu.Lock()
					for member, degree := range s.feedback.bodyInDegrees(feedback.NodeID) {
						inDegree[member] = degree
						rearmed[member] = true
					}
					mu.Unlock()
					launch(feedback.Target)
					return nil
				}
				var reject *rejectSignal
				if errors.As(err, &reject) {
					// A gate rejection always prunes its own subtree, regardless
					// of --continue-on-fail: approving/rejecting is the gate's
					// own decision, not a run-wide failure policy (DESIGN.md,
					// "--reject <gate-id> ... It is not a crash").
					failMu.Lock()
					prunedFailures = append(prunedFailures, reject.NodeID)
					failMu.Unlock()
					return nil
				}
				if continueOnFail {
					failMu.Lock()
					prunedFailures = append(prunedFailures, id)
					failMu.Unlock()
					// Prune the subtree: do not enqueue dependents, but do not
					// cancel the shared context — independent branches continue.
					return nil
				}
				// Halt-on-fail: returning a non-nil error cancels ctx, which
				// propagates to every in-flight child (killing wedged claude
				// subprocesses) and stops new nodes from starting. The cause
				// is noted first, so a cancelled sibling can name it (see
				// haltCause — the ordering is what makes that race-free).
				halt.note(id)
				return &HaltError{NodeID: id, Err: err}
			}

			pauseMu.Lock()
			paused := pausedAt != "" || len(limitedNodes) > 0
			pauseMu.Unlock()
			if paused {
				// This node's own success still counts — it is drained, not
				// cancelled — but a pause elsewhere (a gate decision or a
				// session limit) already means the whole run stops, not just
				// this branch, so its dependents must not launch.
				return nil
			}

			// Success: every dependent loses one in-degree; any that reach zero
			// join the ready set right now.
			for _, dependent := range g.DependentsOf(id) {
				mu.Lock()
				inDegree[dependent]--
				ready := inDegree[dependent] == 0
				mu.Unlock()
				if ready {
					launch(dependent)
				}
			}
			return nil
		})
	}

	// The initial ready set is graph.ReadyGiven(s.completedNodes), not
	// graph.Roots(): Roots() is defined as ReadyGiven(nil) (see graph.go), so a
	// fresh run (nil s.completedNodes) launches exactly the roots as before,
	// while a resumed leg launches whatever the completed set has newly
	// unblocked instead of re-running finished work.
	for _, id := range g.ReadyGiven(s.completedNodes) {
		launch(id)
	}

	if err := grp.Wait(); err != nil {
		return err
	}

	pauseMu.Lock()
	gateID := pausedAt
	limited := append([]string(nil), limitedNodes...)
	cause := limitCause
	pauseMu.Unlock()
	if len(limited) > 0 {
		// Recorded before the gate branch below, so a leg that pauses at a
		// gate AND on a limit persists both records (ADR 0031 §8.3), while the
		// gate still wins the returned error. Non-fatal either way: the record
		// is for display and changes nothing a resume does.
		sort.Strings(limited)
		s.recordLimitPause(limited, cause)
	}
	if gateID != "" {
		// The pause snapshot write happens here — once, after every in-flight
		// sibling has drained — never from inside the gate's own evaluation,
		// which runs concurrently with them. A failure here is fatal: a pause
		// whose state was not persisted is an unrecoverable stop, and reporting
		// it as a clean pause would lie (DESIGN.md).
		if err := s.recorder.RecordPause(gateID); err != nil {
			return fmt.Errorf("persist pause snapshot for gate %q: %w", gateID, err)
		}
		return &PausedError{GateID: gateID}
	}

	if len(limited) > 0 {
		// A session-limit pause needs no RecordPause: the limited nodes are
		// deliberately absent from the snapshot (they never really ran), and
		// every settled node was already persisted per node, so the state on
		// disk is exactly what `resume --retry-failed` reads — the limit
		// record written above only says why it stopped. A gate pause
		// above wins when both happened — the gate needs its human decision
		// first, and the gate leg re-runs the un-recorded limited nodes
		// anyway. The limit in turn wins over pruned continue-on-fail
		// failures below, mirroring the gate-pause ordering: the run is
		// unfinished-and-resumable, not finished-and-failed, and the retained
		// FAIL records still tell the failures' story (a --retry-failed
		// clears and re-runs them together with the limited nodes).
		return &LimitPausedError{NodeIDs: limited, Cause: cause}
	}

	failMu.Lock()
	defer failMu.Unlock()
	if len(prunedFailures) > 0 {
		sort.Strings(prunedFailures)
		return &RunFailedError{FailedNodes: prunedFailures}
	}
	return nil
}

// runNode executes one node under the run policy and records exactly one ledger
// row for it. The lifecycle is fixed:
//
//	NodeRunner.Run → exit_zero → result_min_bytes → result_matches → Verifier.Verify →
//	Handoff.PersistOutput → budget_usd → RunLedger.Record
//
// It returns nil on success, or the failure (an interpolation error, a runner
// error, a *NodeCheckError — including a failed verification — or a
// *NodeBudgetError) after retries are exhausted. A failure the node actually
// spoke into — a judged verdict, or a result that could not be persisted —
// keeps that reply at failed/<node-id>.out on the way out (keepFailedReply),
// and — when a check judged it — hands that same reply to the attempt that
// retries it, quoted as fenced data (retryfeedback.go, ADR 0020).
// A feedback declarer's
// judgment failure with rounds remaining returns a *feedbackSignal instead
// (see judgeFeedback), which Run() intercepts and turns into the body's
// re-arm rather than a failure. A gate node never reaches this general path
// at all; see evaluateGate for its three outcomes, including the internal
// *pauseSignal/*rejectSignal Run() intercepts before they could be mistaken
// for one of these.
func (s *Scheduler) runNode(ctx context.Context, node graph.Node, h *handoff.Handoff, led *ledger.RunLedger, halt *haltCause) error {
	start := s.now()
	s.logProgress("▶ %s  running…\n", node.ID)

	// A previous LEG's reply, if the resume path seeded one — a
	// `resume --retry-failed` re-running a node that already failed in an
	// earlier process. Taken (not read), so it is quoted into this execution
	// only; from the second attempt on, the prompt carries the attempt this leg
	// watched fail instead.
	//
	// It is taken HERE, before the session id is minted, because a seeded reply
	// makes this execution a RETRY of the attempt that produced it — and a
	// retry starts cold (prepareRetry, ADR 0020 §6). Without that, a
	// `handoff: session` node would resume its parent's conversation while the
	// quote appended to its prompt told it "You are a FRESH claude session […]
	// neither is any conversation it belonged to": the two halves of one
	// feature disagreeing across the process boundary, which is exactly what
	// NodeRecord.Judged exists to prevent on the verdict axis. Cold means this
	// execution needs a session id of its own, like every retried attempt.
	priorLegReply, retryingPriorLeg := "", false
	if node.Type != graph.TypeGate {
		priorLegReply, retryingPriorLeg = h.TakePriorReply(node.ID)
	}

	if node.Type == graph.TypeGate {
		s.emitEvent(runfeed.Event{Type: runfeed.EventNodeStarted, NodeID: node.ID, Round: s.feedback.roundOf(node.ID)})
		return s.evaluateGate(ctx, node, h, led, start)
	}

	// The sign-of-life starts here, after the gate branch, so a gate never
	// ticks. Whichever settlement writer ends the node stops it first
	// (settleProgress); the defer is the safety net for an exit that writes
	// no settlement line, and is a no-op once one has.
	s.startHeartbeat(node.ID, start)
	defer s.stopHeartbeat(node.ID)

	invocation, err := s.buildInvocation(ctx, node, h)
	if err != nil {
		return s.recordFail(led, h, node, runner.NodeOutcome{}, s.since(start), 0, err, nil)
	}

	// basePrompt is the interpolated node prompt with nothing appended, kept
	// because every retry is rebuilt FROM it rather than on top of whatever the
	// last attempt ran (retryfeedback.go). That is what makes "one prior attempt
	// per prompt" a property of the code and not of anyone's discipline.
	basePrompt := invocation.Prompt

	// The seeded reply taken above is quoted here, and this execution starts
	// cold with it.
	if retryingPriorLeg {
		s.startCold(&invocation, node, basePrompt, priorLegReply)
	}

	attempts := 1
	if node.Retry != nil && node.Retry.Max > 0 {
		attempts += node.Retry.Max
	}

	var lastErr error
	for attempt := 0; attempt < attempts; attempt++ {
		eventType := runfeed.EventNodeStarted
		if attempt > 0 {
			eventType = runfeed.EventNodeRetried
		}
		retryNumber := attempt
		spec := s.withConventions(invocation)
		// Asked of the runner for the exact spec it is handed, because only the
		// runner knows its runtime, and so the event says what the argv carried.
		compoundShellRule := ""
		if runner.AppendsCompoundShellRule(s.runner, spec) {
			compoundShellRule = runfeed.CompoundShellRuleAppended
		}
		spec.SessionStarted = func(sessionID string) {
			s.emitEvent(runfeed.Event{Type: eventType, NodeID: node.ID, Retries: retryNumber, SessionID: sessionID, Round: s.feedback.roundOf(node.ID), CompoundShellRule: compoundShellRule})
		}
		baseline, haveBaseline := s.sessionBaseline(node, spec)
		outcome, runErr := s.runner.Run(ctx, spec)
		// Before anything reads the cost — the budget kill below, the post-hoc
		// budget verdict, every record — so all of them see this execution's
		// own spend rather than its resumed session's running total (#398).
		correctSessionCost(&outcome, baseline, haveBaseline)
		if runErr != nil {
			// A context kill (the node's own timeout, a halt's cancellation,
			// Ctrl-C) ends the subprocess before it prints the JSON envelope
			// that carries total_cost_usd — judged here, before halt.explain
			// rewrites the error and drops the sentinel from the chain.
			killedBeforeReporting := errors.Is(runErr, context.Canceled) ||
				errors.Is(runErr, context.DeadlineExceeded)
			// A sibling this run's halt cancelled surfaces here as a bare
			// context cancellation; rewrite it into the causal story before
			// it is recorded anywhere.
			runErr = halt.explain(runErr)
			lastErr = runErr
			if s.shouldRetry(node, attempt, attempts, causeFromRunError(runErr)) {
				// No outcome, so no reply: the attempt being repeated said
				// nothing. Rebuilding from basePrompt is not a no-op here — it
				// DROPS a quote an earlier attempt may have carried, because
				// the attempt immediately before this one is the one that died
				// mid-spawn, and it is the only one a prompt may quote.
				s.recordRetry(node, start)
				s.prepareRetry(&invocation, node, basePrompt, "")
				continue
			}
			if killedBeforeReporting {
				// Honest accounting (run 20260802-062446): the row's $0.0000
				// is "unreported", not "free". Recovering the true figure
				// would mean re-deriving cost from the session transcript
				// against model pricing tables only the CLI owns — fragile
				// coupling for a diagnostic — so the detail says so instead.
				runErr = fmt.Errorf("%w; cost unknown (killed before reporting)", runErr)
			}
			return s.recordFail(led, h, node, outcome, s.since(start), attempt, runErr, nil)
		}

		if outcome.SessionLimited {
			// The subscription's session limit killed this subprocess — the
			// account's state, not the node's failure, and not final (the
			// limit resets). No ledger row, no snapshot record, no terminal
			// event, no retry (an immediate re-spawn meets the same limit):
			// the node stays un-run, and Run() turns this signal into the
			// whole-run pause (ADR 0009).
			s.settleProgress(node.ID, "⏸ %s  session limit reached — pausing run\n", node.ID)
			return &limitSignal{NodeID: node.ID, Cause: outcome.FailureCause}
		}

		var verdictErr error
		// This attempt's verification record, declared per attempt so the one
		// recorded is always the kept attempt's: a retried node keeps its final
		// attempt's command, and an attempt that never reached its verify
		// records none rather than an earlier attempt's.
		var verification *runstate.VerificationRecord
		if outcome.BudgetExhausted {
			// claude's own --max-budget-usd killed this node the moment its
			// running spend crossed budget_usd — a real mid-run cost kill. It
			// is a budget failure, so it takes the exact same *NodeBudgetError
			// path (and budget_exceeded retry token) as the post-hoc check
			// below, not the generic nonzero_exit its exit code would produce.
			// There is nothing to persist and nothing to verify: the run was
			// interrupted before a result existed (unlike a post-hoc overspend,
			// which completed and keeps its artifact).
			verdictErr = &NodeBudgetError{NodeID: node.ID, BudgetUSD: node.BudgetUSD, ActualUSD: outcome.TotalCostUSD, ActualUnknown: outcome.CostUnknown}
		} else {
			// Cheapest predicates first: exit_zero, result_min_bytes and
			// result_matches are in-memory, the verification spawns a process.
			// A node that already failed one of them never pays for a command
			// run against the wreckage.
			verdictErr = evaluateSuccessCheck(node, outcome)
			switch {
			case verdictErr == nil:
				verification, verdictErr = s.verifyEvidence(ctx, node, h, invocation.Cwd)
			case s.verifyOnResultMismatch[node.ID] && isResultMatchesMiss(node, verdictErr):
				// The one exception (#468): an injected evidence command still
				// runs for the record, and its verdict is dropped — the node
				// fails on result_matches whatever the build said. See
				// Options.VerifyOnResultMismatchNodes.
				verification, _ = s.verifyEvidence(ctx, node, h, invocation.Cwd)
			}
		}
		if verdictErr == nil {
			if persistErr := h.PersistOutput(node.ID, outcome.Result, outcome.SessionID); persistErr != nil {
				s.keepFailedReply(h, node, outcome.Result)
				return s.recordFail(led, h, node, outcome, s.since(start), attempt, persistErr, verification)
			}
			// Budget is judged only after the output has been persisted, so a
			// node that did useful work before blowing its budget still leaves
			// its artifact on disk for dependents and for inspection. Handoff
			// semantics are untouched here — only the pass/fail verdict is.
			verdictErr = evaluateBudget(node, outcome)
			if verdictErr == nil {
				return s.recordPass(led, h, node, outcome, s.since(start), attempt, retryingPriorLeg, verification)
			}
		}

		lastErr = verdictErr
		if s.shouldRetry(node, attempt, attempts, causeFromCheck(verdictErr)) {
			// The next attempt is handed this one's reply, but only when a
			// check actually JUDGED the work — isJudgmentFailure, the same
			// split ADR 0010 draws for a feedback arc, and for the same reason
			// (feedback.go). A blown budget or a verification that could not be
			// completed rendered no verdict on the reply, so quoting it back
			// would ask the node to repair something nothing found fault with.
			prior := ""
			if isJudgmentFailure(verdictErr) {
				prior = outcome.Result
			}
			s.recordRetry(node, start)
			s.prepareRetry(&invocation, node, basePrompt, prior)
			continue
		}
		// The feedback arc is consulted exactly where the failure would
		// otherwise become final — after retries, before recordFail. A fired
		// arc returns the signal Run's launch loop intercepts; an exhausted
		// (or absent, or non-judgment) one falls through to the terminal
		// FAIL, its cause wrapped with the spend when rounds were used up.
		signal, finalErr := s.judgeFeedback(node, outcome, h, led, s.since(start), verdictErr)
		if signal != nil {
			return signal
		}
		// This is where the run paid for a reply and then judged it
		// unacceptable. Keep the reply BEFORE recordFail, so a consumer
		// reacting to node_failed on the event stream never beats the file
		// onto disk.
		s.keepFailedReply(h, node, outcome.Result)
		return s.recordFail(led, h, node, outcome, s.since(start), attempt, finalErr, verification)
	}

	// Unreachable in practice — the final attempt always records and returns
	// above — but the compiler cannot prove the loop terminates with a return.
	return lastErr
}

// evaluateGate asks the injected GateController for node's decision and turns
// it into exactly one of four outcomes:
//
//   - an evaluation error: an ordinary node failure (recordFail);
//   - DecisionApprove: a ledger PASS with no cost/session (a gate spawns no
//     subprocess) so its dependents may proceed;
//   - DecisionReject: a ledger FAIL wrapping a *rejectSignal, which Run()
//     recognizes and prunes the subtree with regardless of --continue-on-fail;
//   - DecisionPause: a *pauseSignal, which Run() recognizes and turns into the
//     whole-run pause — no ledger/snapshot write happens here, because that
//     happens once at the Run level after in-flight siblings have drained.
//
// Each decision also emits its gate_* event (gate_approved / gate_rejected /
// gate_paused) at the moment it is applied, from the same hook point as the
// matching progress line, so a stream consumer sees gate state without
// reading state.json. gate_paused is emitted per pausing gate: gates
// evaluating concurrently may each pause, and each emits its own event, even
// though only the first becomes the run's resumable pause point.
func (s *Scheduler) evaluateGate(ctx context.Context, node graph.Node, h *handoff.Handoff, led *ledger.RunLedger, start time.Time) error {
	decision, err := s.gate.Evaluate(ctx, node)
	if err != nil {
		return s.recordFail(led, h, node, runner.NodeOutcome{}, s.since(start), 0, fmt.Errorf("gate %q: %w", node.ID, err), nil)
	}

	switch decision {
	case gate.DecisionApprove:
		return s.recordGateApprove(led, h, node, s.since(start))
	case gate.DecisionReject:
		s.recordGateDecision(node, runstate.GateReject)
		s.emitEvent(runfeed.Event{Type: runfeed.EventGateRejected, NodeID: node.ID})
		return s.recordFail(led, h, node, runner.NodeOutcome{}, s.since(start), 0, &rejectSignal{NodeID: node.ID}, nil)
	case gate.DecisionPause:
		s.logProgress("⏸ %s  gate paused\n", node.ID)
		s.emitEvent(runfeed.Event{Type: runfeed.EventGatePaused, NodeID: node.ID})
		return &pauseSignal{NodeID: node.ID}
	default:
		return s.recordFail(led, h, node, runner.NodeOutcome{}, s.since(start), 0,
			fmt.Errorf("node %q: gate controller returned unknown decision %q", node.ID, decision), nil)
	}
}

// recordFail writes the node's live "✗ FAILED" progress line, its ledger row,
// the same record into the resumable snapshot, and the matching node_failed
// event, then returns cause so callers can `return s.recordFail(...)` directly.
// attempt is the 0-based index of the terminal attempt — i.e. how many retries
// preceded it (0 for a path that never retries, such as a gate).
// verification is that attempt's success_check.verify record, or nil when it
// ran none (see verifyEvidence).
func (s *Scheduler) recordFail(led *ledger.RunLedger, h *handoff.Handoff, node graph.Node, outcome runner.NodeOutcome, duration time.Duration, attempt int, cause error, verification *runstate.VerificationRecord) error {
	s.settleProgress(node.ID, "✗ %s  FAILED: %s\n", node.ID, cause.Error())
	rec := failRecord(node, outcome, duration, cause)
	appendRoundNote(&rec, s.feedback.roundNote(node.ID))
	led.Record(rec)
	// isJudgmentFailure here, at the one place a terminal failure is recorded,
	// so the snapshot carries the same split the in-leg retry quote is gated on
	// and a later process never has to re-derive it (ADR 0020).
	s.recordSnapshot(node, rec, h, isJudgmentFailure(cause), verification)
	s.emitEvent(terminalEvent(runfeed.EventNodeFailed, rec, attempt, s.feedback.roundOf(node.ID)))
	return cause
}

// keepFailedReply persists a failing node's own reply to failed/<node-id>.out
// and points the progress feed at it. Everything else a failure leaves behind —
// the ledger row, the snapshot record, the node_failed detail — is the ENGINE's
// account of the failure, capped at maxDetailRunes, and for the largest single
// class of failure (a result_matches miss) it carries none of the reply's bytes
// at all. This is the node's own account, kept whole enough to read.
//
// It is called only on paths that have an outcome: an interpolation error or a
// spawn failure never produced a reply, and a gate never speaks. An empty reply
// writes nothing (see Handoff.PersistFailure).
//
// A write failure is NON-fatal and warns exactly like a failed snapshot write:
// the node has already failed, and losing its reply must not change the verdict
// or invent a second failure mode. (Contrast SetFeedback, whose failure IS
// fatal — a feedback re-run without its payload is a paid lie about what the
// body was told. Different claim, different policy.)
func (s *Scheduler) keepFailedReply(h *handoff.Handoff, node graph.Node, reply string) {
	path, err := h.PersistFailure(node.ID, reply)
	if err != nil {
		s.logProgress("⚠ %s  failed reply not saved: %v\n", node.ID, err)
		return
	}
	if path == "" {
		return
	}
	s.logProgress("✎ %s  reply saved: %s\n", node.ID, path)
}

// dropFailedReply removes a failed/<node-id>.out an EARLIER LEG left behind,
// once this leg's execution of that node has passed. The file's whole meaning
// is "this node failed and these were its words" — the same claim
// TestScheduler_PassingNodeKeepsNoFailedReply pins for a node that never failed
// — and a run directory holding the losing reply beside the winning artifact,
// with a PASS verdict in state.json, makes the directory a statement about
// nothing.
//
// Best-effort exactly as keepFailedReply is, and for the same reason: the node
// has passed, and a filesystem that will not take the removal must not rewrite
// that. Only a resume leg can have such a file to drop — an in-leg retry never
// wrote one, because only a TERMINAL failure does.
func (s *Scheduler) dropFailedReply(h *handoff.Handoff, node graph.Node) {
	if err := h.DropFailure(node.ID); err != nil {
		s.logProgress("⚠ %s  stale failed reply not removed: %v\n", node.ID, err)
	}
}

// recordPass writes the node's live "✓ PASS" progress line, its ledger row,
// the same record into the resumable snapshot, and the matching node_passed
// event, then returns nil so callers can `return s.recordPass(...)` directly.
func (s *Scheduler) recordPass(led *ledger.RunLedger, h *handoff.Handoff, node graph.Node, outcome runner.NodeOutcome, duration time.Duration, attempt int, coldStart bool, verification *runstate.VerificationRecord) error {
	if outcome.CostUnknown {
		s.settleProgress(node.ID, "✓ %s  %s  cost unknown  %s\n", node.ID, ledger.VerdictPass, duration.Round(time.Millisecond))
	} else {
		s.settleProgress(node.ID, "✓ %s  %s  $%.4f  %s\n", node.ID, ledger.VerdictPass, outcome.TotalCostUSD, duration.Round(time.Millisecond))
	}
	s.dropFailedReply(h, node)
	s.rememberReportedCost(node.ID, outcome)
	rec := passRecord(node, outcome, duration, attempt, coldStart)
	appendRoundNote(&rec, s.feedback.roundNote(node.ID))
	led.Record(rec)
	s.recordSnapshot(node, rec, h, false, verification)
	s.emitEvent(terminalEvent(runfeed.EventNodePassed, rec, attempt, s.feedback.roundOf(node.ID)))
	return nil
}

// passProvenance says HOW this node's PASS was reached, over runfeed's closed
// set (ADR 0016 §6). It is derived from the predicates the engine actually
// evaluated, so it needs no cooperation from the node: nothing can force a
// planned node to build, but the engine always knows whether anything but the
// node's own narration was consulted.
//
// It is called once per terminal PASS and stored on the ledger.Record, which
// the snapshot and the event are then derived from — the same one-computation,
// three-destinations rule the cost and verdict already follow. A qualifier
// computed separately per surface is a qualifier that can disagree with
// itself, which is the exact failure this whole section exists to end.
//
// The order is the strength order. A node carrying both a verification and a
// result_matches is `verified`, because the verification is what was judged
// from observed facts; result_matches is a cheap secondary filter over what
// the node SAID, and never evidence on its own (graph.SuccessCheck says so).
func passProvenance(node graph.Node) string {
	switch {
	case node.Type == graph.TypeGate:
		return runfeed.ProvenanceApproved
	case node.SuccessCheck.Verify != nil:
		return runfeed.ProvenanceVerified
	case node.SuccessCheck.ResultMatches != "", node.SuccessCheck.ResultMinBytes > 0:
		return runfeed.ProvenanceSelfReported
	default:
		return runfeed.ProvenanceExitOnly
	}
}

// appendRoundNote joins a body node's "feedback round k/N" note onto its
// ledger detail, so every execution's row says which round it priced
// (ADR 0010, "the ledger prices every execution"). A no-op outside a round.
func appendRoundNote(rec *ledger.Record, note string) {
	if note == "" {
		return
	}
	if rec.Detail != "" {
		rec.Detail += "; "
	}
	rec.Detail += note
}

// recordGateApprove writes the gate's live "approved" progress line and its
// ledger PASS row — zero cost/session, since a gate spawns no subprocess —
// then records the same into the snapshot so the gate counts as completed
// (CompletedNodes) and its dependents may proceed, this leg or after a later
// resume. The gate's terminal event is a node_passed like any other node's,
// preceded by the gate_approved decision event.
func (s *Scheduler) recordGateApprove(led *ledger.RunLedger, h *handoff.Handoff, node graph.Node, duration time.Duration) error {
	s.logProgress("✓ %s  %s  gate approved\n", node.ID, ledger.VerdictPass)
	s.emitEvent(runfeed.Event{Type: runfeed.EventGateApproved, NodeID: node.ID})
	rec := ledger.Record{
		NodeID:     node.ID,
		Verdict:    ledger.VerdictPass,
		Duration:   duration,
		Detail:     "gate approved",
		Provenance: passProvenance(node),
	}
	led.Record(rec)
	s.recordSnapshot(node, rec, h, false, nil)
	s.recordGateDecision(node, runstate.GateApprove)
	// A gate is never in a feedback body (validated), so its round is 0.
	s.emitEvent(terminalEvent(runfeed.EventNodePassed, rec, 0, 0))
	return nil
}

// prepareRetry rebinds invocation for the attempt after a failed one. A retry never
// resumes a session — not the failed attempt's own, and not a session-handoff
// parent's either: the retried attempt starts fresh, which passRecord's
// detail states outright for a session node so the ledger, snapshot and
// events all say it. Nor can it reuse the failed attempt's pre-assigned id —
// that id already names a real session the failed child wrote — so it gets a
// new one, which recordRetry publishes on node_retried for the same
// live-view reason node_started publishes the first.
//
// The cold start is why the prompt is rebuilt here rather than mutated in
// place: the retried attempt inherits no conversation, so everything it is to
// know has to be in its prompt, and everything it is NOT to know — including
// every attempt before the last — has to be absent from it. Rebuilding from
// basePrompt each time is what guarantees both (retryfeedback.go). priorReply
// is the reply of the attempt just finished, or "" when that attempt produced
// none or produced one no check judged.
func (s *Scheduler) prepareRetry(invocation *runner.NodeInvocation, node graph.Node, basePrompt, priorReply string) {
	s.startCold(invocation, node, basePrompt, priorReply)
}

// startCold is what "a retry starts cold" MEANS to an invocation: the prompt is
// rebuilt from basePrompt with at most the one prior reply quoted into it, and
// the invocation resumes nothing.
//
// It is separate from prepareRetry because a retry does not always mint a
// session id here: an in-leg retry does (prepareRetry), while the retry of a
// node that failed in an EARLIER PROCESS is the first execution of this leg and
// already had its id minted where node_started published it (runNode). Both are
// retries and both must be cold — a `handoff: session` node that resumed its
// parent here would be handed the quote's FRESH-SESSION paragraph as a lie.
func (s *Scheduler) startCold(invocation *runner.NodeInvocation, node graph.Node, basePrompt, priorReply string) {
	s.quotePriorAttempt(invocation, node, basePrompt, priorReply)
	invocation.ResumeSession = ""
}

// withConventions returns the copy of invocation this spawn is handed: with
// the operator's conventions in front of its prompt when it resumes nothing,
// and unchanged otherwise (ADR 0041 §2.2). The decision is read AFTER any
// startCold or prepareRetry has run, so it keys on whether this subprocess
// inherits a conversation, not on the node's handoff mode. The caller's
// invocation is never modified, which is what keeps basePrompt — and every
// retry rebuilt from it — conventions-free and the prefix from stacking.
func (s *Scheduler) withConventions(invocation runner.NodeInvocation) runner.NodeInvocation {
	if s.conventions == "" || invocation.ResumeSession != "" {
		return invocation
	}
	invocation.Prompt = s.conventions + invocation.Prompt
	return invocation
}

// quotePriorAttempt sets invocation.Prompt to basePrompt plus the fenced quote
// of priorReply, or to basePrompt alone when there is nothing to quote.
//
// A nonce that cannot be minted DROPS the quote and says so on the progress
// feed; it never falls back to fixed markers, which would be a fence in name
// only. Degrading here rather than failing the node is a different judgement
// from the coordinator's, and the difference is what is left to fall back on: a
// planner call whose material cannot be fenced has no un-fenced version worth
// making, while a retry without the quote is exactly the retry this engine ran
// for every release before ADR 0020 — complete, valid, and merely less informed.
func (s *Scheduler) quotePriorAttempt(invocation *runner.NodeInvocation, node graph.Node, basePrompt, priorReply string) {
	prompt, err := retryPrompt(basePrompt, priorReply)
	if err != nil {
		s.logProgress("⚠ %s  previous attempt not quoted to the retry: %v\n", node.ID, err)
		prompt = basePrompt
	}
	invocation.Prompt = prompt
}

// recordRetry writes the node's live retry progress line. The selected runtime
// emits node_retried through SessionStarted once that next attempt owns a
// resumable session.
//
// The retry line settles the attempt that failed, so the heartbeat stops
// before it and re-arms after it: the next attempt gets its own window, but
// elapsed keeps counting from start — the same start recordPass prints as the
// verdict's duration — because a retried node is still the one node, still
// unsettled.
func (s *Scheduler) recordRetry(node graph.Node, start time.Time) {
	s.settleProgress(node.ID, "↻ %s  retry\n", node.ID)
	s.startHeartbeat(node.ID, start)
}

// recordSnapshot converts rec into a runstate.NodeRecord — filling in
// whatever artifact path h has for node.ID, if any — and hands it to the
// injected Recorder. A write failure here is deliberately non-fatal to THIS
// leg: the ledger still renders this run's own summary correctly either way.
// But the failure is not cosmetic — a dropped write leaves node.ID absent
// from the persisted state, so a later `resume` built from this file would
// not know it ran and would re-execute it, a real cost — which is why it is
// surfaced on the progress feed rather than silently swallowed (DESIGN.md,
// "Gate nodes and resume").
//
// judged is meaningful only on a FAIL, where it is isJudgmentFailure's answer
// about that failure's cause; every other caller passes false, because a PASS
// and a mid-loop marker have no verdict to have been rendered on them.
//
// verification is the kept attempt's success_check.verify record (#332), nil
// for a node that declares none or never reached it — and for a gate.
func (s *Scheduler) recordSnapshot(node graph.Node, rec ledger.Record, h *handoff.Handoff, judged bool, verification *runstate.VerificationRecord) {
	artifactPath, _ := h.ArtifactPath(node.ID)
	nodeRecord := toNodeRecord(rec, artifactPath, s.feedback.roundOf(node.ID), judged)
	nodeRecord.Verification = verification
	if err := s.recorder.RecordNode(node.ID, nodeRecord); err != nil {
		s.logProgress("⚠ %s  snapshot write failed: %v\n", node.ID, err)
	}
}

// recordGateDecision hands a gate's approve/reject/pause decision to the
// injected Recorder, warning (non-fatally) on the progress feed if it fails.
func (s *Scheduler) recordGateDecision(node graph.Node, decision runstate.GateDecision) {
	if err := s.recorder.RecordGateDecision(node.ID, decision); err != nil {
		s.logProgress("⚠ %s  gate decision snapshot write failed: %v\n", node.ID, err)
	}
}

// recordLimitPause hands the leg's limit pause — the sorted limited node ids,
// the first one's cause as captured, and the scheduler clock's time — to the
// injected Recorder, warning (non-fatally) on the progress feed if it fails.
func (s *Scheduler) recordLimitPause(nodeIDs []string, cause string) {
	pause := runstate.LimitPause{NodeIDs: nodeIDs, Cause: cause, At: s.now()}
	if err := s.recorder.RecordLimitPause(pause); err != nil {
		s.logProgress("⚠ %s  limit pause snapshot write failed: %v\n", strings.Join(nodeIDs, ", "), err)
	}
}

// toNodeRecord derives a runstate.NodeRecord from the ledger.Record the
// Scheduler already built for the same node, so the two never carry different
// cost/verdict/detail for the same event — one accounting computation, two
// destinations (the ledger for this leg's table, the snapshot for a resume).
func toNodeRecord(rec ledger.Record, artifactPath string, round int, judged bool) runstate.NodeRecord {
	verdict := runstate.VerdictFail
	if rec.Verdict == ledger.VerdictPass {
		verdict = runstate.VerdictPass
	}
	return runstate.NodeRecord{
		Verdict:     verdict,
		SessionID:   rec.SessionID,
		CostUSD:     rec.CostUSD,
		CostUnknown: rec.CostUnknown,
		Usage: runstate.TokenUsage{
			InputTokens: rec.Usage.InputTokens, CachedInputTokens: rec.Usage.CachedInputTokens,
			OutputTokens: rec.Usage.OutputTokens, ReasoningOutputTokens: rec.Usage.ReasoningOutputTokens,
		},
		ReportedCostUSD: persistedReportedCost(rec),
		BudgetUSD:       rec.BudgetUSD,
		Duration:        rec.Duration,
		ArtifactPath:    artifactPath,
		Detail:          rec.Detail,
		Round:           round,
		Judged:          judged,
		// Empty on every FAIL (failRecord sets none), so the two qualifiers
		// never appear on the same record — see runstate.NodeRecord.
		Provenance: rec.Provenance,
	}
}

// terminalEvent derives a node's terminal runfeed.Event from the ledger.Record
// the Scheduler already built for the same transition — one accounting
// computation, three destinations (ledger, snapshot, event stream) — so the
// stream can never carry a different cost/verdict/detail than the other two.
// retries is the number of retries that preceded the terminal attempt;
// round is the feedback round the execution belonged to (0 outside a loop).
func terminalEvent(eventType runfeed.EventType, rec ledger.Record, retries, round int) runfeed.Event {
	return runfeed.Event{
		Type:        eventType,
		NodeID:      rec.NodeID,
		Verdict:     string(rec.Verdict),
		CostUSD:     rec.CostUSD,
		CostUnknown: rec.CostUnknown,
		Usage: runfeed.TokenUsage{
			InputTokens: rec.Usage.InputTokens, CachedInputTokens: rec.Usage.CachedInputTokens,
			OutputTokens: rec.Usage.OutputTokens, ReasoningOutputTokens: rec.Usage.ReasoningOutputTokens,
		},
		ReportedCostUSD: persistedReportedCost(rec),
		SessionID:       rec.SessionID,
		Retries:         retries,
		Detail:          rec.Detail,
		Round:           round,
		// Only a PASS record carries one, so node_failed emits none without
		// this needing to know which event type it is building.
		Provenance: rec.Provenance,
	}
}

// emitEvent hands one event to the injected EventSink. A write failure is
// non-fatal — the stream exists for an external consumer, and a consumer's
// feed must never fail the run it is watching — but it is surfaced on the
// progress feed rather than silently swallowed, exactly like a snapshot write
// failure: a dropped event leaves a tailing consumer's picture of the run
// incomplete, which the operator should know.
func (s *Scheduler) emitEvent(e runfeed.Event) {
	if err := s.events.Emit(e); err != nil {
		subject := e.NodeID
		if subject == "" {
			subject = string(e.Type)
		}
		s.logProgress("⚠ %s  event stream write failed: %v\n", subject, err)
	}
}

// runFinishedEvent builds the leg's closing run_finished event: the outcome
// token, plus — for a session-limit pause only — a detail naming the limited
// nodes and the captured cause, so a stream consumer can tell a "waiting for
// a human" pause from a "wait for the limit to reset" one without a new event
// type or outcome token (docs/RUN-FEED.md, the additive-field rule).
func runFinishedEvent(err error) runfeed.Event {
	e := runfeed.Event{Type: runfeed.EventRunFinished, Outcome: runOutcome(err)}
	var limit *LimitPausedError
	if errors.As(err, &limit) {
		e.Detail = capDetail(fmt.Sprintf("session limit reached at %s: %s", strings.Join(limit.NodeIDs, ", "), limit.Cause))
	}
	return e
}

// runOutcome maps Run's return into the run_finished outcome token: nil is
// passed, a *PausedError or *LimitPausedError is paused (a pause is not a
// failure — ADR 0003, ADR 0009), and anything else (halt, pruned failures, a
// failed pause persist) is failed.
func runOutcome(err error) string {
	if err == nil {
		return runfeed.OutcomePassed
	}
	var paused *PausedError
	if errors.As(err, &paused) {
		return runfeed.OutcomePaused
	}
	var limited *LimitPausedError
	if errors.As(err, &limited) {
		return runfeed.OutcomePaused
	}
	return runfeed.OutcomeFailed
}

// logProgress writes one progress line, serialized by progressMu: parallel
// nodes call this from separate goroutines, and the injected io.Writer (e.g. a
// *bytes.Buffer in tests) is not safe for concurrent writes on its own.
func (s *Scheduler) logProgress(format string, args ...any) {
	s.progressMu.Lock()
	defer s.progressMu.Unlock()
	fmt.Fprintf(s.progress, format, args...)
}

// buildInvocation renders a node into a runner.NodeInvocation: interpolate its
// prompt and cwd, swap in the managed worktree for a node that declares one,
// resolve the session it resumes (if any), default the permission mode, and
// attach the node's tool policy. It takes the run context because acquiring a
// worktree may spawn git (behind the injected worktree.Provider).
//
// It runs once per execution — the first pass and every feedback re-run — and
// each retry is rebuilt from the prompt it renders, so every attempt quotes the
// same {{ self.timeout }} (#292).
func (s *Scheduler) buildInvocation(ctx context.Context, node graph.Node, h *handoff.Handoff) (runner.NodeInvocation, error) {
	self := selfOf(node)
	prompt, err := h.InterpolateAs(self, node.Prompt)
	if err != nil {
		return runner.NodeInvocation{}, err
	}
	cwd, err := h.InterpolateAs(self, node.Cwd)
	if err != nil {
		return runner.NodeInvocation{}, err
	}
	if node.Worktree != "" {
		// The managed checkout replaces the plain cwd wholesale (validation
		// rejects a node declaring both). Acquire is idempotent per name, so
		// every node sharing this worktree name lands in the same checkout —
		// and because verifyEvidence inherits the invocation's cwd, the node's
		// success_check.verify gathers its evidence in the worktree too.
		if cwd, err = s.worktrees.Acquire(ctx, node.Worktree); err != nil {
			return runner.NodeInvocation{}, fmt.Errorf("provision worktree %q: %w", node.Worktree, err)
		}
	}
	resume, err := h.ResumeSessionFor(node)
	if err != nil {
		return runner.NodeInvocation{}, err
	}

	permissionMode := EffectivePermissionMode(node, s.defaultPermissionMode)

	policy, err := s.policyFor(node)
	if err != nil {
		return runner.NodeInvocation{}, err
	}

	return runner.NodeInvocation{
		Prompt:         prompt,
		Cwd:            cwd,
		PermissionMode: permissionMode,
		ResumeSession:  resume,
		Agent:          node.Agent,
		// The run's one model, forwarded unchanged and unconditionally. Whether
		// it is emitted is the protocol's call, not the scheduler's: a Claude
		// node renders `--model`, an agent-mapped node deliberately does not
		// (its definition declares one), and Codex ignores it — all three rules
		// live in one place, runner.buildArgs, so no scheduling path can hold a
		// different opinion about them.
		Model:     s.model,
		BudgetUSD: node.BudgetUSD,
		Timeout:   node.TimeoutDuration(),
		Policy:    policy,
	}, nil
}

// EffectivePermissionMode is the mode node is spawned under: its own
// permission_mode, or defaultMode when it declares none. Exported so a screen
// that describes a run before it starts (`run --dry-run`, the `auto` plan)
// resolves the mode the same way the invocation does (#380).
func EffectivePermissionMode(node graph.Node, defaultMode string) string {
	if node.PermissionMode != "" {
		return node.PermissionMode
	}
	return defaultMode
}

// selfOf is what the `self` namespace resolves against for node: its id, and
// its effective per-attempt timeout from runner.EffectiveTimeout — the same
// mapping the CLIRunner applies to the invocation's Timeout — so the bound
// {{ self.timeout }} quotes is the bound the node is killed at (#292).
func selfOf(node graph.Node) handoff.Self {
	return handoff.Self{ID: node.ID, Timeout: runner.EffectiveTimeout(node.TimeoutDuration())}
}

// policyFor returns the node's complete tool policy.
//
// A nil policy map means no ceiling was imposed at all — the hand-written `run`
// path — so the node runs under its own declaration and nothing else. A
// non-nil map is auto mode's, and it owns the whole policy for that node,
// including its --allowedTools.
//
// Deliberately NOT a merge of the two. Merging would mean a policy could be
// half-supplied and still look applied, which is the exact failure this type
// exists to make unrepresentable: the coordinator builds AllowedTools into the
// policy it hands over, and a coordinator test asserts it did.
//
// A non-nil map MISSING this node is an error rather than a fallback, because
// the fallback would be the one outcome the ceiling exists to prevent: an
// unreviewed planned node running uncapped, silently, while every other node in
// the run is capped. Failing the node names the bug; falling back hides it.
func (s *Scheduler) policyFor(node graph.Node) (runner.ToolPolicy, error) {
	if s.toolPolicies == nil {
		return runner.ToolPolicy{AllowedTools: node.AllowedTools}, nil
	}
	policy, imposed := s.toolPolicies[node.ID]
	if !imposed {
		return runner.ToolPolicy{}, &MissingToolPolicyError{NodeID: node.ID}
	}
	return policy, nil
}

// verifyEvidence runs the node's success_check.verify — the only predicate that
// judges something outside the node's own account of itself — and returns nil
// when the evidence holds, or a *NodeCheckError naming the "verify" predicate.
// A node that declared no verification passes trivially and nothing is spawned.
//
// Alongside the verdict it returns the snapshot's record of what the command
// did (#332) — non-nil exactly when the node declares a verification, whether
// the command passed, was judged failed, or broke before a verdict — so
// state.json shows the evidence a PASS was reached on, not only the PASS.
//
// nodeCwd is the node's own already-interpolated working directory: a
// verification runs where its node ran unless it says otherwise, so the common
// case declares no cwd at all.
//
// Every failure on this path — an unresolvable interpolation, a timeout, a
// command that could not spawn, the wrong exit code, output that did not match —
// becomes the same *NodeCheckError with the same retry cause (verify_failed):
// they all mean "this node's success was not demonstrated", and a verification
// that could not be completed must never read as a pass. But the error keeps
// the two ways of failing apart: evidence that was gathered and judged
// insufficient is a judgment, while a verification that never reached a
// verdict — the interpolation failed, the command could not spawn or timed
// out — is an Infrastructure fault (verifyFault), so a feedback arc does not
// spend a whole body re-run on a fault no re-run can repair (ADR 0010).
func (s *Scheduler) verifyEvidence(ctx context.Context, node graph.Node, h *handoff.Handoff, nodeCwd string) (*runstate.VerificationRecord, error) {
	verification := node.SuccessCheck.Verify
	if verification == nil {
		return nil, nil
	}

	request, err := resolveVerification(node, *verification, h, nodeCwd)
	if err != nil {
		return unresolvedVerificationRecord(*verification), verifyFault(node.ID, err.Error())
	}

	if s.serializedVerify[node.ID] {
		// Held across this node's Verify call only (see Scheduler.verifyMu).
		// The wait is deliberately not logged: a sink queuing behind another
		// sink's build is the mechanism working, not an event.
		s.verifyMu.Lock()
		defer s.verifyMu.Unlock()
	}

	s.logProgress("… %s  verifying: %s\n", node.ID, request.Command)
	started := s.now()
	result, err := s.verifier.Verify(ctx, request)
	duration := s.since(started)
	if err != nil {
		return brokenVerificationRecord(request.Command, *verification, duration, err), verifyFault(node.ID, err.Error())
	}
	verdictErr := judgeVerification(node.ID, *verification, request.Command, result)
	return ranVerificationRecord(request.Command, *verification, duration, result, verdictErr), verdictErr
}

// resolveVerification turns a declared verification into a runnable request:
// command and cwd interpolate like a prompt, and an undeclared cwd inherits the
// node's own.
func resolveVerification(node graph.Node, v graph.Verification, h *handoff.Handoff, nodeCwd string) (verify.Request, error) {
	self := selfOf(node)
	command, err := h.InterpolateAs(self, v.Command)
	if err != nil {
		return verify.Request{}, fmt.Errorf("could not resolve command %q: %w", v.Command, err)
	}
	cwd := nodeCwd
	if v.Cwd != "" {
		if cwd, err = h.InterpolateAs(self, v.Cwd); err != nil {
			return verify.Request{}, fmt.Errorf("could not resolve cwd %q: %w", v.Cwd, err)
		}
	}
	return verify.Request{Command: command, Cwd: cwd, Timeout: v.TimeoutDuration()}, nil
}

// judgeVerification applies the node's declared expectations to what the command
// actually did. This is the whole point of the predicate: the judgement is made
// here, from observed facts, not by the node reporting on itself.
func judgeVerification(nodeID string, v graph.Verification, command string, result verify.Result) error {
	// Already compiled once by graph.Validate at load time, so this cannot fail
	// for a graph that came through Load/Parse; it is still handled rather than
	// ignored, because a caller that hand-built a Node bypasses that guarantee.
	// It is a fault, not a failure, and it is judged before the exit code: a
	// malformed pattern rendered no verdict on the work even when the exit code
	// also mismatches, and no re-run can repair the declaration.
	var pattern *regexp.Regexp
	if v.OutputMatches != "" {
		var err error
		if pattern, err = regexp.Compile(v.OutputMatches); err != nil {
			return verifyFault(nodeID, fmt.Sprintf("invalid output_matches regex %q: %v", v.OutputMatches, err))
		}
	}

	if expected := v.ExpectedExitCode(); result.ExitCode != expected {
		return verifyFailure(nodeID, fmt.Sprintf("`%s` exited %d, want %d%s",
			command, result.ExitCode, expected, outputTail(result.Output)),
			evidenceOf(command, result.Output), scrubHint(result))
	}
	if pattern == nil {
		return nil
	}
	if !pattern.MatchString(result.Output) {
		return verifyFailure(nodeID, fmt.Sprintf("`%s` output did not match /%s/%s",
			command, v.OutputMatches, outputTail(result.Output)),
			evidenceOf(command, result.Output), scrubHint(result))
	}
	return nil
}

// scrubHint returns the sentence a verify FAIL owes a reader whose own test
// suite is what broke, or "" when it owes none.
//
// The trigger is a CONJUNCTION, and both halves are load-bearing:
//
//   - the variable was really in oh-my-graph's environment, so the scrub really
//     took it from this child. Saying "the engine deleted OPENAI_API_KEY" about
//     a key the user never set is a lie in the other direction, and it would
//     send the reader to fix an environment that was already correct.
//   - the failing command's own output names it, judged against the FULL
//     output (verify.Result.Output) rather than the tail the DETAIL column
//     shows — a pytest that printed `KeyError: 'OPENAI_API_KEY'` five thousand
//     lines before it stopped still said it.
//
// Either signal alone is noise. A hint on every failure is worse than noise: it
// would teach a reader to skip the last sentence of every FAIL row, which is
// where the one case that needs it lives. What the conjunction costs is stated
// in CHANGELOG: a suite that reads the key without ever printing its name gets
// no hint, and neither does a key the command loaded from a dotenv, because the
// parent environment never had it and nothing was taken away.
//
// The first name that satisfies both wins, in childenv's list order, so a
// reader gets ONE variable to act on rather than the whole policy recited back.
func scrubHint(result verify.Result) string {
	for _, name := range result.ScrubbedFromEnv {
		if !strings.Contains(result.Output, name) {
			continue
		}
		return fmt.Sprintf("; note: %s was deleted from this command's environment by the "+
			"subscription-auth scrub and the output names it — the workaround is in "+
			"docs/LIMITATIONS.md, under the bullet on running verify without the provider "+
			"API keys.", name)
	}
	return ""
}

// maxEvidenceRunes bounds the verification output a feedback re-run is handed.
// It is deliberately NOT maxDetailRunes: that bound exists to keep a table
// readable, and 240 runes of a build log is the compiler's last sentence with
// the error list cut off — the payload's whole point (ADR 0016 §2).
//
// 4000 runes is the lane's pick, and it is a trade, not a derivation: it is
// roughly a thousand tokens of argv-borne prompt on every feedback round, and
// enough for the error list of a build that failed for a handful of reasons. A
// build that failed for a hundred reasons is not diagnosable from any bound.
// Nobody has measured "enough compiler output to fix a build" against prompt
// cost; when someone does, this is the number to move.
const maxEvidenceRunes = 4000

// evidenceOf renders what a failed verification actually printed, for the
// payload a feedback re-run reads. The TAIL is kept, like every other
// truncation in this file, because a failing command explains itself last —
// and unlike outputTail, newlines are preserved: the reader is a model looking
// at a compiler's error list, not a one-line table cell.
func evidenceOf(command, output string) string {
	body := strings.TrimSpace(output)
	if body == "" {
		body = "(no output)"
	}
	if runes := []rune(body); len(runes) > maxEvidenceRunes {
		body = "…" + string(runes[len(runes)-maxEvidenceRunes:])
	}
	return fmt.Sprintf("`%s` failed. Its output:\n\n%s", command, body)
}

// verifyFailure builds the error shape for evidence that was gathered and
// judged insufficient — a verdict on the work. detail is the table-sized
// summary; evidence is the model-sized payload a feedback re-run reads; hint is
// the environment note (usually empty), carried separately because failRecord
// appends it after the Detail has been capped.
func verifyFailure(nodeID, detail, evidence, hint string) error {
	return &NodeCheckError{
		NodeID:    nodeID,
		Predicate: predicateVerify,
		Detail:    detail,
		Evidence:  evidence,
		ScrubHint: hint,
	}
}

// verifyFault builds the error shape for a verification that could not be
// completed at all — no verdict on the work exists. Same node failure, same
// verify_failed retry cause, but marked Infrastructure so a feedback arc
// never fires on it (see isJudgmentFailure).
func verifyFault(nodeID, detail string) error {
	return &NodeCheckError{NodeID: nodeID, Predicate: predicateVerify, Detail: detail, Infrastructure: true}
}

// maxOutputScanBytes bounds how much of a verification's output outputTail
// normally looks at. verify.Result.Output is the FULL combined output —
// output_matches has to judge all of it — so rendering 240 runes of DETAIL
// should not first whitespace-collapse a whole `go test ./...` log. It is a
// fast path, not a policy: whitespace collapses AFTER the byte cut, so a tail
// that is mostly blank lines would yield less detail than the reader is owed,
// and condenseTail falls back to the whole output in exactly that case.
const maxOutputScanBytes = 4096

// outputTail renders the end of a verification command's output for the ledger's
// DETAIL column: the last maxDetailRunes, whitespace-collapsed onto one
// line so a multi-line test failure cannot break the end-of-run table. The tail
// is what matters — a failing command explains itself last. Empty output yields
// an empty string rather than a dangling separator.
//
// This is the truncation the verify seam deliberately does not do: bounding
// output where it is RENDERED, never where it is judged.
func outputTail(output string) string {
	condensed := condenseTail(output)
	if condensed == "" {
		return ""
	}
	return "; output: " + capDetail(condensed)
}

// condenseTail whitespace-collapses enough of output's end to fill a capped
// detail. The last maxOutputScanBytes are collapsed first — cheap, and enough
// for any real command — and the whole output is collapsed only when that
// window did not yield maxDetailRunes of actual content, which is the one case
// where the cut would cost the reader a line capDetail would have kept (a
// command whose last words are followed by thousands of blank lines).
func condenseTail(output string) string {
	if len(output) <= maxOutputScanBytes {
		return strings.Join(strings.Fields(output), " ")
	}
	tail := output[len(output)-maxOutputScanBytes:]
	// The byte cut can land mid-rune; advance so capDetail's []rune
	// conversion does not open the detail with a replacement character.
	for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
		tail = tail[1:]
	}
	if condensed := strings.Join(strings.Fields(tail), " "); utf8.RuneCountInString(condensed) >= maxDetailRunes {
		return condensed
	}
	return strings.Join(strings.Fields(output), " ")
}

// shouldRetry reports whether a failed attempt should be retried: there must be
// an attempt left and the failure cause must be listed in the node's retry.on.
func (s *Scheduler) shouldRetry(node graph.Node, attempt, attempts int, cause string) bool {
	if attempt >= attempts-1 {
		return false
	}
	if node.Retry == nil {
		return false
	}
	for _, allowed := range node.Retry.On {
		if allowed == cause {
			return true
		}
	}
	return false
}

// effectiveConcurrency resolves the ready-set width: the CLI override if given,
// else the graph's own value, else the default — clamped to the global ceiling.
func effectiveConcurrency(override, graphConcurrency int) int {
	width := override
	if width <= 0 {
		width = graphConcurrency
	}
	if width <= 0 {
		width = defaultConcurrency
	}
	if width > globalConcurrencyCap {
		width = globalConcurrencyCap
	}
	return width
}

// effectiveContinueOnFail resolves the run's failure policy: the CLI
// --continue-on-fail flag ORs with the graph's own `on_fail: continue` —
// either saying continue means continue. Unlike effectiveConcurrency there is
// no override direction: the flag cannot force a halt onto a graph that
// declared continue, and the graph cannot cancel a flag the operator passed —
// both are requests to keep independent branches alive, and honouring either
// is strictly what its author asked for. Resolved here, per execute, rather
// than at the CLI so every caller (`run`, `auto`, `resume` — whose snapshot
// round-trips on_fail inside the graph JSON) gets the same rule for free.
func effectiveContinueOnFail(flag bool, g *graph.Graph) bool {
	return flag || g.ContinuesOnFail()
}

// evaluateSuccessCheck applies a node's success_check to its outcome, returning
// nil on pass or a *NodeCheckError naming the predicate that failed. An empty
// check means "exit zero is enough".
func evaluateSuccessCheck(node graph.Node, outcome runner.NodeOutcome) error {
	check := node.SuccessCheck

	if check.IsZero() {
		if outcome.ExitCode != 0 {
			return &NodeCheckError{NodeID: node.ID, Predicate: "exit_zero", Detail: exitDetail(outcome)}
		}
		return nil
	}

	if check.ExitZero && outcome.ExitCode != 0 {
		return &NodeCheckError{NodeID: node.ID, Predicate: "exit_zero", Detail: exitDetail(outcome)}
	}

	// A length floor on the same string result_matches reads. The detail
	// names only the two sizes, never the reply's bytes.
	if check.ResultMinBytes > 0 && len(outcome.Result) < check.ResultMinBytes {
		return &NodeCheckError{NodeID: node.ID, Predicate: predicateResultMinBytes, Detail: fmt.Sprintf("result is %d bytes, below the minimum of %d", len(outcome.Result), check.ResultMinBytes)}
	}

	if check.ResultMatches != "" {
		re, err := regexp.Compile(check.ResultMatches)
		if err != nil {
			return &NodeCheckError{NodeID: node.ID, Predicate: "result_matches", Detail: fmt.Sprintf("invalid regex %q: %v", check.ResultMatches, err)}
		}
		if !re.MatchString(outcome.Result) {
			return &NodeCheckError{NodeID: node.ID, Predicate: "result_matches", Detail: fmt.Sprintf("result did not match /%s/", check.ResultMatches)}
		}
	}
	return nil
}

// isResultMatchesMiss reports whether err is evaluateSuccessCheck's
// result_matches failure for a reply that did not match, as opposed to one for
// a pattern that does not compile. The *NodeCheckError carries the same
// predicate for both, so the pattern itself is what tells them apart:
// evaluateSuccessCheck compiles it before matching, so a result_matches
// failure whose pattern compiles can only be a miss.
func isResultMatchesMiss(node graph.Node, err error) bool {
	var checkErr *NodeCheckError
	if !asErr(err, &checkErr) || checkErr.Predicate != "result_matches" {
		return false
	}
	_, compileErr := regexp.Compile(node.SuccessCheck.ResultMatches)
	return compileErr == nil
}

// exitDetail is the exit_zero failure detail: the exit code, plus the WHY when
// the runner captured one (the CLI's own error report, or its stderr tail).
// "exit code 1" alone answers what happened, not why — a subprocess killed by
// a subscription session limit read exactly like any other non-zero exit until
// the cause travelled with the outcome.
func exitDetail(outcome runner.NodeOutcome) string {
	detail := fmt.Sprintf("exit code %d", outcome.ExitCode)
	if outcome.FailureCause != "" {
		detail += ": " + outcome.FailureCause
	}
	return detail
}

// evaluateBudget applies a node's budget_usd to the cost it actually reported,
// returning nil when the node stayed within budget (or declared none) and a
// *NodeBudgetError when it overspent. "Exceeds" is strictly greater than, so a
// node landing exactly on its budget passes; no tolerance is invented on top.
// A non-positive budget_usd means "no budget declared" and is never enforced.
//
// This check is the post-hoc backstop behind claude's own --max-budget-usd
// mid-run kill (surfaced as NodeOutcome.BudgetExhausted and handled upstream):
// it catches the one in-flight call that can overshoot before the native
// abort lands.
func evaluateBudget(node graph.Node, outcome runner.NodeOutcome) error {
	if node.BudgetUSD <= 0 || outcome.CostUnknown || outcome.TotalCostUSD <= node.BudgetUSD {
		return nil
	}
	return &NodeBudgetError{
		NodeID:    node.ID,
		BudgetUSD: node.BudgetUSD,
		ActualUSD: outcome.TotalCostUSD,
	}
}

// causeFromRunError maps a runner error to a retry cause token. An unparseable
// output is "output_error"; a node killed by its own timeout is "timeout";
// anything else (spawn failure, cancellation) is "run_error". Non-zero exits
// never reach here — the runner returns those inside the outcome, and
// evaluateSuccessCheck classifies them.
//
// timeout is its own token rather than part of the "run_error" fallback for the
// same shape of reason budget_exceeded is its own below: the two failures folded
// into it want opposite retry policies. A spawn failure is transient and cheap
// to re-attempt; a timeout is the ONE failure that always burns its whole budget
// before dying, so retrying it costs another full timeout to learn the same
// thing — and no engine can tell a slow machine from an instruction that cannot
// finish at any timeout. Giving it a token lets an author who knows which one
// they have write retry: { on: [timeout] }; the engine never decides it for them
// (ADR 0024).
func causeFromRunError(err error) string {
	var outputErr *runner.NodeOutputError
	if asErr(err, &outputErr) {
		return graph.CauseOutputError
	}
	var timeoutErr *runner.NodeTimeoutError
	if asErr(err, &timeoutErr) {
		return graph.CauseTimeout
	}
	return graph.CauseRunError
}

// causeFromCheck maps a failed verdict to a retry cause token: a blown
// budget_usd is "budget_exceeded"; a failed verification is "verify_failed"; a
// failed result_matches or result_min_bytes is "result_mismatch"; a failed exit_zero predicate is
// "nonzero_exit".
//
// budget_exceeded is deliberately its own token rather than folding into the
// "nonzero_exit" fallback: retrying a node that has already overspent spends
// that money again, so it must be an explicit, informed opt-in
// (retry: { on: [budget_exceeded] }) that no pre-existing graph can trip into.
// verify_failed is its own token for the same reason in reverse: re-running a
// node because its evidence check failed is a reasonable thing to want, but it
// is a different decision from re-running one that exited non-zero, and a graph
// should be able to opt into either without the other.
func causeFromCheck(err error) string {
	var budgetErr *NodeBudgetError
	if asErr(err, &budgetErr) {
		return graph.CauseBudgetExceeded
	}
	var checkErr *NodeCheckError
	if asErr(err, &checkErr) {
		switch checkErr.Predicate {
		case predicateVerify:
			return graph.CauseVerifyFailed
		case "result_matches", predicateResultMinBytes:
			// A too-short result is a miss over the same self-reported
			// string, so it shares result_matches' token, its retry and
			// its feedback trigger rather than minting a new one.
			return graph.CauseResultMismatch
		}
	}
	return graph.CauseNonzeroExit
}

// passRecord / failRecord build the single ledger row for a node's terminal
// result, keeping the record shape in one place.
func passRecord(node graph.Node, outcome runner.NodeOutcome, duration time.Duration, attempt int, coldStart bool) ledger.Record {
	rec := ledger.Record{
		NodeID:      node.ID,
		SessionID:   outcome.SessionID,
		CostUSD:     outcome.TotalCostUSD,
		CostUnknown: outcome.CostUnknown,
		Usage: ledger.TokenUsage{
			InputTokens: outcome.Usage.InputTokens, CachedInputTokens: outcome.Usage.CachedInputTokens,
			OutputTokens: outcome.Usage.OutputTokens, ReasoningOutputTokens: outcome.Usage.ReasoningOutputTokens,
		},
		ReportedCostUSD:     outcome.ReportedCostUSD,
		ReportedCostUnknown: outcome.ReportedCostUnknown,
		BudgetUSD:           node.BudgetUSD,
		Verdict:             ledger.VerdictPass,
		Duration:            duration,
		Provenance:          passProvenance(node),
	}

	var notes []string
	if attempt > 0 {
		notes = append(notes, fmt.Sprintf("passed after %d retr%s", attempt, plural(attempt)))
	}
	// runNode starts every retry cold — an in-leg one (attempt > 0) and the
	// re-execution of a node that failed in an EARLIER PROCESS (coldStart,
	// where the leg's first attempt is already a retry) — so a session-handoff
	// node's passing attempt ran without its parent's conversation, a fact the
	// surfaces reading this Detail would otherwise never show.
	if (attempt > 0 || coldStart) && node.Handoff == graph.HandoffSession {
		notes = append(notes, "retry started fresh — parent session not resumed")
	}
	if outcome.CostNote != "" {
		notes = append(notes, outcome.CostNote)
	}
	// A passing node is by definition within budget, so the delta is <= 0 here;
	// reporting the headroom is what makes "ran at 99% of budget" visible in the
	// table instead of only showing up once a node has already blown it.
	if delta, declared := rec.BudgetDeltaUSD(); declared {
		notes = append(notes, fmt.Sprintf("under budget by $%.4f", -delta))
	}
	rec.Detail = strings.Join(notes, "; ")
	return rec
}

func failRecord(node graph.Node, outcome runner.NodeOutcome, duration time.Duration, cause error) ledger.Record {
	rec := ledger.Record{
		NodeID:      node.ID,
		SessionID:   outcome.SessionID,
		CostUSD:     outcome.TotalCostUSD,
		CostUnknown: outcome.CostUnknown,
		Usage: ledger.TokenUsage{
			InputTokens: outcome.Usage.InputTokens, CachedInputTokens: outcome.Usage.CachedInputTokens,
			OutputTokens: outcome.Usage.OutputTokens, ReasoningOutputTokens: outcome.Usage.ReasoningOutputTokens,
		},
		ReportedCostUSD:     outcome.ReportedCostUSD,
		ReportedCostUnknown: outcome.ReportedCostUnknown,
		BudgetUSD:           node.BudgetUSD,
		Verdict:             ledger.VerdictFail,
		Duration:            duration,
		// A *NodeBudgetError already spells out budgeted-vs-actual and the
		// overage, so the failing path needs no separate budget note. This is
		// the point where a cause becomes a Detail, so the shared bound is
		// applied here — an arbitrarily long error must not swamp the ledger
		// table, the snapshot, or an events.jsonl line.
		Detail: capDetail(cause.Error()),
	}
	// The environment note goes on AFTER that cap, which is the whole reason a
	// failed verification carries it beside its Detail instead of inside it.
	// capDetail keeps the TAIL, so a sentence appended before the cut would BE
	// the tail and would pay for itself out of the command output outputTail
	// deliberately preserved — a hint that arrived by deleting the evidence it
	// was explaining. Appended here it costs the output nothing and
	// maxDetailRunes is unchanged; only a verify failure that met both halves
	// of scrubHint's trigger has one at all.
	var checkErr *NodeCheckError
	if errors.As(cause, &checkErr) {
		rec.Detail += checkErr.ScrubHint
	}
	// After the cap for the same reason: the note explains the row's cost, and
	// must not be what the cut keeps in place of the cause.
	if outcome.CostNote != "" {
		rec.Detail += "; " + outcome.CostNote
	}
	return rec
}

func plural(n int) string {
	if n == 1 {
		return "y"
	}
	return "ies"
}
