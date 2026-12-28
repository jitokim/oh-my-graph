package coordinator

// WithCodexRuntime tells every planning call that the run's nodes run under
// the Codex runtime (#457): the planner prompt gains
// plannerCodexNoCommitSentence and then plannerCodexNoServerTestsSentence
// (#316), in each cycle's prompt and each repair's, since both are built from
// the same base. Codex's workspace-write sandbox
// mounts .git read-only, so a node told to commit fails to do what it was
// told, and one run uses one runtime (ADR 0025), so no later node can commit
// for it. Unset, the planner prompt is byte-identical to one built without
// this option.
func WithCodexRuntime() Option {
	return func(c *Coordinator) { c.codexRuntime = true }
}

// plannerCodexNoCommitSentence is the first of the two paragraphs the Codex
// runtime adds to the planner prompt (#457), its wording settled in
// testdata/planner-prompt-first-codex.golden.
const plannerCodexNoCommitSentence = `

This run's nodes run under the Codex runtime, whose sandbox keeps .git
read-only, so no planned node can commit: plan no commit step and tell no
node to commit, stage or amend. Changes stay in the working tree for the
operator, and the end-of-run 'working tree:' line reports them.`

// plannerCodexNoServerTestsSentence is the second paragraph the Codex runtime
// adds to the planner prompt (#316), right after the no-commit one, its
// wording settled in testdata/planner-prompt-first-codex.golden. The
// workspace-write sandbox denies every socket, loopback binds included, so a
// planned node running `go test ./internal/serve` replies FAIL on the
// environment; --verify-cmd runs on the host, outside the sandbox. Neither a
// planned graph nor a planned node has a description to carry "not run"
// (validatePlannedNodeDescription), so the final check node's reply says it.
const plannerCodexNoServerTestsSentence = `

The Codex sandbox also denies network access inside a node, loopback binds
on 127.0.0.1 included, so a test that starts a local server or listens on a
port fails in any planned node. Plan no node that runs such tests, nor a
whole test suite that contains them. The engine runs --verify-cmd outside
the sandbox at the sinks, and that is where such tests run. When this run
has no --verify-cmd, have the final check node's prompt tell it to say in
its reply that such tests were not run.`

// codexRuntimeSuffix is the Codex paragraphs, no-commit then no-server-tests,
// when codexRuntime is set, and empty otherwise. plannerBase appends it after
// forbidRemoteSuffix's, so with both options the forbid-remote sentence comes
// first and all sit ahead of any continuation section.
func codexRuntimeSuffix(codexRuntime bool) string {
	if !codexRuntime {
		return ""
	}
	return plannerCodexNoCommitSentence + plannerCodexNoServerTestsSentence
}
