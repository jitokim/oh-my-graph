package coordinator

// WithCodexRuntime tells every planning call that the run's nodes run under
// the Codex runtime (#457): the planner prompt gains
// plannerCodexNoCommitSentence and then one server-test paragraph (#316),
// plannerCodexServerTestsVerifyCmdSentence with a --verify-cmd and
// plannerCodexServerTestsNoVerifyCmdSentence without, in each cycle's prompt
// and each repair's, since both are built from the same base. Codex's
// workspace-write sandbox mounts .git read-only, so a node told to commit
// fails to do what it was told, and one run uses one runtime (ADR 0025), so
// no later node can commit for it. Unset, the planner prompt is
// byte-identical to one built without this option.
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

// plannerCodexServerTestsVerifyCmdSentence is the second paragraph the Codex
// runtime adds to the planner prompt when the run has a --verify-cmd (#316),
// right after the no-commit one, its wording settled in
// testdata/planner-prompt-first-codex-verify-cmd.golden. The workspace-write
// sandbox denies every socket, loopback binds included, so a planned node
// running `go test ./internal/serve` replies FAIL on the environment;
// --verify-cmd runs on the host, outside the sandbox. A done-list command
// that runs server tests is met only when it is the verify command itself;
// any other is one no planned node can run, so the final check FAILs with
// the unrunnableDoneItemMarker line even where a planned Bash pattern covers
// it, rather than run it as doneListCommandRule would and FAIL on the
// environment, or skip it and PASS over a done item nothing ran.
const plannerCodexServerTestsVerifyCmdSentence = `

The Codex sandbox also denies network access inside a node, loopback binds
on 127.0.0.1 included, so a server test (a test that starts a local server
or listens on a port) fails in any planned node. Server tests are left to
--verify-cmd, which the engine runs outside the sandbox at the sinks: no
planned node runs them, nor a whole test suite that contains them. A
done-list command that runs server tests is satisfied only when it IS the
verify command shown above, character for character. If it is not, it
cannot pass inside the Codex sandbox, so the FINAL check node does not run
it, even where a planned Bash pattern covers it: under the done-list rule
above it replies FAIL with one line per such command, in exactly this
form:
    ` + unrunnableDoneItemMarker + ` <the command as the goal wrote it>
The engine then stops the goal loop. The reply also tells the user to
re-run with that command as --verify-cmd. Never a PASS over such a
command.`

// plannerCodexServerTestsNoVerifyCmdSentence is that second paragraph when the
// run has no --verify-cmd (#316), its wording settled in
// testdata/planner-prompt-first-codex.golden. Nothing on the host runs a
// server test then, so a done-list command that contains one is a done item
// no planned node can run: doneListCommandRule's FAIL, with its
// unrunnableDoneItemMarker line, never a PASS that says "not run".
const plannerCodexServerTestsNoVerifyCmdSentence = `

The Codex sandbox also denies network access inside a node, loopback binds
on 127.0.0.1 included, so a server test (a test that starts a local server
or listens on a port) fails in any planned node. Plan no node that runs a
server test that is not a done-list command. If a done-list command runs
tests that start a local server or listen on a port, it cannot pass inside
the Codex sandbox, so the FINAL check node does not run it: under the
done-list rule above it replies FAIL with one line per such command, in
exactly this form:
    ` + unrunnableDoneItemMarker + ` <the command as the goal wrote it>
The engine then stops the goal loop. The reply also tells the user to
re-run with --verify-cmd, which the engine runs outside the sandbox. Never
a PASS over such a command.`

// codexRuntimeSuffix is the Codex paragraphs, no-commit then the server-test
// spelling for whether the run has a --verify-cmd, when codexRuntime is set,
// and empty otherwise. plannerBase appends it after forbidRemoteSuffix's, so
// with both options the forbid-remote sentence comes first and all sit ahead
// of any continuation section.
func codexRuntimeSuffix(codexRuntime, hasVerifyCommand bool) string {
	if !codexRuntime {
		return ""
	}
	if hasVerifyCommand {
		return plannerCodexNoCommitSentence + plannerCodexServerTestsVerifyCmdSentence
	}
	return plannerCodexNoCommitSentence + plannerCodexServerTestsNoVerifyCmdSentence
}
