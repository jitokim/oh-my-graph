package schedule

import (
	"context"
	"errors"
	"testing"

	"github.com/jitokim/oh-my-graph/internal/graph"
	"github.com/jitokim/oh-my-graph/internal/runner"
	"github.com/jitokim/oh-my-graph/internal/runstate"
	"github.com/jitokim/oh-my-graph/internal/verify"
)

// Every test here pins #468: a node in Options.VerifyOnResultMismatchNodes
// still runs its verify when the reply missed result_matches, as evidence only
// — the node fails on result_matches whatever the command did. FakeRunner and
// FakeVerifier only.

const mismatchGraph = `
name: mismatch
nodes:
  - id: review
    prompt: review
    success_check:
      exit_zero: true
      result_matches: "^PASS"
      verify: { command: "make test" }
`

// runMismatch runs mismatchGraph with review replying outcome, review in the
// evidence-only set when inSet, and returns the snapshot record the scheduler
// handed the Recorder for review and the run error.
func runMismatch(t *testing.T, outcome runner.NodeOutcome, verifier verify.Verifier, inSet bool) (runstate.NodeRecord, error) {
	t.Helper()
	recorder := newFakeRecorder()
	opts := Options{Recorder: recorder}
	if inSet {
		opts.VerifyOnResultMismatchNodes = map[string]bool{"review": true}
	}
	fake := runner.NewFakeRunner(map[string]runner.NodeOutcome{"review": outcome})
	s, h, led := newVerifyHarness(t, fake, verifier, opts)
	err := s.Run(context.Background(), mustGraph(t, mismatchGraph), h, led)
	rec, ok := recorder.nodes["review"]
	if !ok {
		t.Fatalf("review was never recorded in the snapshot (run err: %v)", err)
	}
	return rec, err
}

// requireResultMatchesFail asserts the run failed on review's result_matches —
// not on its verify — and that the snapshot says FAIL.
func requireResultMatchesFail(t *testing.T, err error, rec runstate.NodeRecord) {
	t.Helper()
	var checkErr *NodeCheckError
	if !errors.As(err, &checkErr) || checkErr.Predicate != "result_matches" {
		t.Fatalf("err = %v, want the result_matches *NodeCheckError", err)
	}
	if checkErr.Infrastructure || checkErr.Evidence != "" {
		t.Errorf("cause = %+v, want the plain result_matches miss with no verify evidence on it", checkErr)
	}
	if rec.Verdict != runstate.VerdictFail {
		t.Errorf("verdict = %s, want FAIL", rec.Verdict)
	}
}

// TestVerifyOnResultMismatch_PassingVerifyIsRecordedButTheNodeStillFails: the
// build passed, so state.json says so — and the node is still a result_matches
// FAIL, because the verify is evidence, never a verdict.
func TestVerifyOnResultMismatch_PassingVerifyIsRecordedButTheNodeStillFails(t *testing.T) {
	verifier := verify.NewFakeVerifier(map[string]verify.Result{"make test": verified()})

	rec, err := runMismatch(t, runner.NodeOutcome{SessionID: "s", Result: "FINDINGS: nit"}, verifier, true)

	requireResultMatchesFail(t, err, rec)
	if n := verifier.InvocationCount("make test"); n != 1 {
		t.Errorf("verify ran %d times, want once", n)
	}
	if v := rec.Verification; v == nil || v.Status != runstate.VerificationPassed {
		t.Errorf("verification = %+v, want status passed", v)
	}
}

// TestVerifyOnResultMismatch_FailingVerifyIsRecordedButDoesNotReplaceTheCause:
// the build failed too, state.json says so, and the cause is still the
// result_matches miss — not verify.
func TestVerifyOnResultMismatch_FailingVerifyIsRecordedButDoesNotReplaceTheCause(t *testing.T) {
	verifier := verify.NewFakeVerifier(map[string]verify.Result{"make test": {ExitCode: 2, Output: "FAIL TestFoo\n"}})

	rec, err := runMismatch(t, runner.NodeOutcome{SessionID: "s", Result: "FINDINGS: nit"}, verifier, true)

	requireResultMatchesFail(t, err, rec)
	v := rec.Verification
	if v == nil || v.Status != runstate.VerificationFailed {
		t.Fatalf("verification = %+v, want status failed", v)
	}
	if v.ExitCode == nil || *v.ExitCode != 2 {
		t.Errorf("exit code = %v, want the recorded 2", v.ExitCode)
	}
}

// TestVerifyOnResultMismatch_NodeOutsideTheSetNeverVerifies is the hand-written
// graph case: result_matches still gates verify, because a hand-written verify
// may act (gated-dev's review writes the approval ref).
func TestVerifyOnResultMismatch_NodeOutsideTheSetNeverVerifies(t *testing.T) {
	verifier := verify.NewFakeVerifier(map[string]verify.Result{"make test": verified()})

	rec, err := runMismatch(t, runner.NodeOutcome{SessionID: "s", Result: "FINDINGS: nit"}, verifier, false)

	requireResultMatchesFail(t, err, rec)
	if got := verifier.Calls(); len(got) != 0 {
		t.Errorf("verify ran for a node outside the set: %v", got)
	}
	if rec.Verification != nil {
		t.Errorf("verification = %+v, want nil", rec.Verification)
	}
}

// TestVerifyOnResultMismatch_OtherPredicateFailuresStillSkipVerify: only a
// result_matches MISS opens the exception. A node in the set that failed
// exit_zero keeps the cheapest-predicates-first order.
func TestVerifyOnResultMismatch_OtherPredicateFailuresStillSkipVerify(t *testing.T) {
	verifier := verify.NewFakeVerifier(map[string]verify.Result{"make test": verified()})

	rec, err := runMismatch(t, runner.NodeOutcome{SessionID: "s", Result: "FINDINGS", ExitCode: 1}, verifier, true)

	var checkErr *NodeCheckError
	if !errors.As(err, &checkErr) || checkErr.Predicate != "exit_zero" {
		t.Fatalf("err = %v, want the exit_zero *NodeCheckError", err)
	}
	if got := verifier.Calls(); len(got) != 0 {
		t.Errorf("verify ran after an exit_zero failure: %v", got)
	}
	if rec.Verification != nil {
		t.Errorf("verification = %+v, want nil", rec.Verification)
	}
}

// TestIsResultMatchesMiss_SeparatesAMissFromAnInvalidPattern: both failures
// carry the result_matches predicate, and only a miss counts. An invalid
// pattern cannot come through graph.Parse, so the node is hand-built.
func TestIsResultMatchesMiss_SeparatesAMissFromAnInvalidPattern(t *testing.T) {
	cases := []struct {
		name    string
		pattern string
		check   graph.SuccessCheck
		result  string
		want    bool
	}{
		{name: "miss", pattern: "^PASS", result: "FINDINGS", want: true},
		{name: "invalid pattern", pattern: "(", result: "FINDINGS", want: false},
		{name: "result_min_bytes", pattern: "^PASS", check: graph.SuccessCheck{ResultMinBytes: 100}, result: "PASS", want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			check := tc.check
			check.ResultMatches = tc.pattern
			node := graph.Node{ID: "n", SuccessCheck: check}
			err := evaluateSuccessCheck(node, runner.NodeOutcome{Result: tc.result})
			if err == nil {
				t.Fatal("expected a success_check failure")
			}
			if got := isResultMatchesMiss(node, err); got != tc.want {
				t.Errorf("isResultMatchesMiss(%v) = %v, want %v", err, got, tc.want)
			}
		})
	}
}
