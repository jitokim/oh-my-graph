package coordinator

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/jitokim/oh-my-graph/internal/runner"
)

// updatePlannerGoldens regenerates testdata/planner-prompt-*.golden — run
// `go test ./internal/coordinator -run PlannerPromptGoldens -update-planner-goldens`
// and REVIEW the diff: these files are what "a run without --interview sends
// the planner exactly what it sent before" is measured against (ADR 0044 §5
// test 1), so a regenerated golden is a changed planner prompt.
var updatePlannerGoldens = flag.Bool("update-planner-goldens", false, "regenerate testdata/planner-prompt-*.golden")

// The fixed inputs every planner-prompt golden is rendered from.
const (
	goldenGoal          = "add a --json flag to the status command"
	goldenRemaining     = "the status command still prints text when --json is passed"
	goldenStartCommit   = "0123456789abcdef0123456789abcdef01234567"
	goldenVerifyCommand = "make test"
)

var goldenInputKeys = []string{"repo", "branch"}

// fenceNonceInMarker finds the nonce in a fence marker line of the planner
// prompt ("--- previous remaining 1a2b3c (DATA, ...", "--- end validator
// refusals 1a2b3c ---"). The nonce is minted per call, so a golden holds a
// placeholder in its place.
var fenceNonceInMarker = regexp.MustCompile(`(?m)^--- (?:end )?[a-z ]+? ([0-9a-f]{6})(?: |$)`)

// withoutNonces replaces every fence nonce in prompt with <NONCE>, so two
// renderings of the same prompt compare equal byte for byte everywhere else.
func withoutNonces(prompt string) string {
	for _, m := range fenceNonceInMarker.FindAllStringSubmatch(prompt, -1) {
		prompt = strings.ReplaceAll(prompt, m[1], "<NONCE>")
	}
	return prompt
}

// plannerPrompts drives the three planner prompts through FakeRunner — a first
// attempt, the repair attempt after a refused reply, and a cycle-2
// continuation — and returns each invocation as the coordinator built it.
//
// The invocation directory defaults to an empty temp dir, so the reuse menu
// (#338) is absent unless a caller's own WithInvocationDir plants a catalog:
// a golden must not depend on which fragments the checkout running it ships.
func plannerPrompts(t *testing.T, opts ...Option) (first, repair, continuation runner.NodeInvocation) {
	t.Helper()
	ctx := context.Background()
	opts = append([]Option{WithInvocationDir(t.TempDir())}, opts...)

	fake, _ := newPlannerFake(runner.NodeOutcome{Result: validSpec})
	if _, err := New(fake, opts...).Plan(ctx, goldenGoal, goldenInputKeys); err != nil {
		t.Fatalf("first-attempt plan: %v", err)
	}
	first = onlyInvocation(t, fake)

	repairFake, _ := newRepairFake(
		runner.NodeOutcome{Result: toolRefusedSpec},
		runner.NodeOutcome{Result: validSpec},
	)
	if _, err := New(repairFake, opts...).Plan(ctx, goldenGoal, goldenInputKeys); err != nil {
		t.Fatalf("repaired plan: %v", err)
	}
	calls := repairFake.Invocations()
	if len(calls) != 2 {
		t.Fatalf("a repaired plan made %d planner calls, want 2", len(calls))
	}
	repair = calls[1]

	contFake, _ := newPlannerFake(runner.NodeOutcome{Result: validSpec})
	if _, err := New(contFake, opts...).plan(ctx, goldenGoal, goldenInputKeys, goldenRemaining); err != nil {
		t.Fatalf("continuation plan: %v", err)
	}
	continuation = onlyInvocation(t, contFake)
	return first, repair, continuation
}

func onlyInvocation(t *testing.T, fake *runner.FakeRunner) runner.NodeInvocation {
	t.Helper()
	calls := fake.Invocations()
	if len(calls) != 1 {
		t.Fatalf("made %d planner calls, want 1", len(calls))
	}
	return calls[0]
}

// checkPlannerGolden compares prompt, nonces replaced, with the named golden.
func checkPlannerGolden(t *testing.T, name, prompt string) {
	t.Helper()
	path := filepath.Join("testdata", "planner-prompt-"+name+".golden")
	got := withoutNonces(prompt)
	if *updatePlannerGoldens {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden (regenerate with -update-planner-goldens): %v", err)
	}
	if got != string(want) {
		t.Errorf("the %s planner prompt drifted from %s — regenerate with -update-planner-goldens and REVIEW the diff:\n--- golden\n%s\n--- prompt\n%s",
			name, path, want, got)
	}
}

// ADR 0044 §5 test 1
func TestPlannerPromptGoldens_OffIsByteIdentical(t *testing.T) {
	first, repair, continuation := plannerPrompts(t)
	checkPlannerGolden(t, "first", first.Prompt)
	checkPlannerGolden(t, "repair", repair.Prompt)
	checkPlannerGolden(t, "continuation", continuation.Prompt)
}

// #338: the same three prompts with a one-entry menu offered, so a change to
// the menu block or to where it sits is a reviewed golden diff. The planted
// shape is named read-and-report, so the verdict-pattern advice's pointer at
// the menu entry renders too.
func TestPlannerPromptGoldens_MenuOn(t *testing.T) {
	dir := plantCatalog(t, map[string]string{"read-and-report": admissibleFragment("read-and-report")})
	first, repair, continuation := plannerPrompts(t, WithInvocationDir(dir))
	checkPlannerGolden(t, "first-menu", first.Prompt)
	checkPlannerGolden(t, "repair-menu", repair.Prompt)
	checkPlannerGolden(t, "continuation-menu", continuation.Prompt)
}

// #414: the first-cycle prompt with the start commit known, so the paragraph
// that measures scope from it is a reviewed golden diff.
func TestPlannerPromptGoldens_StartCommit(t *testing.T) {
	first, _, _ := plannerPrompts(t, WithStartCommit(goldenStartCommit))
	checkPlannerGolden(t, "first-start-commit", first.Prompt)
}

// #396: the first-cycle prompt with a --verify-cmd, so the with-command
// final-check paragraph — the single-sink rule among it — is a reviewed golden
// diff. No other golden supplies a command, so none renders that paragraph.
func TestPlannerPromptGoldens_VerifyCommand(t *testing.T) {
	first, _, _ := plannerPrompts(t, WithVerifyCommand(VerifyCommand{Command: goldenVerifyCommand}))
	checkPlannerGolden(t, "first-verify-cmd", first.Prompt)
}

// ADR 0046 §8 test 11: the first-cycle prompt with --forbid-remote-changes, so
// the one planner sentence (§5.2) is a reviewed golden diff. Without the
// option every other golden here is the prompt unchanged.
func TestPlannerPromptGoldens_ForbidRemoteChanges(t *testing.T) {
	first, _, _ := plannerPrompts(t, WithForbidRemoteChanges())
	checkPlannerGolden(t, "first-forbid-remote", first.Prompt)
}

// ADR 0046 §5.2: the cycle-2 continuation prompt with --forbid-remote-changes,
// so the sentence's place in it — where the first-cycle golden puts it, before
// the continuation section — is a reviewed golden diff too.
func TestPlannerPromptGoldens_ForbidRemoteChangesContinuation(t *testing.T) {
	_, _, continuation := plannerPrompts(t, WithForbidRemoteChanges())
	checkPlannerGolden(t, "continuation-forbid-remote", continuation.Prompt)
}

// ADR 0046 §5.2: the sentence reaches the first attempt, its repair and a
// continuation exactly once each, before the continuation section; without
// the option it reaches none of them.
func TestPlannerPrompt_ForbidRemoteChangesSentence(t *testing.T) {
	first, repair, continuation := plannerPrompts(t, WithForbidRemoteChanges())
	for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
		if n := strings.Count(call.Prompt, plannerForbidRemoteChangesSentence); n != 1 {
			t.Errorf("%s prompt carries the forbid-remote sentence %d times, want 1", name, n)
		}
	}
	if s, c := strings.Index(continuation.Prompt, plannerForbidRemoteChangesSentence), strings.Index(continuation.Prompt, goldenRemaining); s < 0 || c < 0 || s > c {
		t.Errorf("continuation: sentence at %d, remaining at %d; want the sentence before the continuation section", s, c)
	}
	first, repair, continuation = plannerPrompts(t)
	for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
		if strings.Contains(call.Prompt, "forbade remote changes") {
			t.Errorf("%s prompt names forbidden remote changes without the option", name)
		}
	}
}

// #457: the first-cycle prompt under the Codex runtime, so its no-commit
// paragraph is a reviewed golden diff. Without the option every other golden
// here is the prompt unchanged.
func TestPlannerPromptGoldens_CodexRuntime(t *testing.T) {
	first, _, _ := plannerPrompts(t, WithCodexRuntime())
	checkPlannerGolden(t, "first-codex", first.Prompt)
}

// #457: the no-commit paragraph reaches the first attempt, its repair and a
// continuation exactly once each, before the continuation section; without
// the option it reaches none of them; with --forbid-remote-changes too, both
// paragraphs appear, forbid-remote first.
func TestPlannerPromptCodexNoCommit(t *testing.T) {
	first, repair, continuation := plannerPrompts(t, WithCodexRuntime())
	for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
		if n := strings.Count(call.Prompt, plannerCodexNoCommitSentence); n != 1 {
			t.Errorf("%s prompt carries the codex paragraph %d times, want 1", name, n)
		}
	}
	if s, c := strings.Index(continuation.Prompt, plannerCodexNoCommitSentence), strings.Index(continuation.Prompt, goldenRemaining); s < 0 || c < 0 || s > c {
		t.Errorf("continuation: paragraph at %d, remaining at %d; want the paragraph before the continuation section", s, c)
	}

	first, repair, continuation = plannerPrompts(t)
	for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
		if strings.Contains(call.Prompt, "Codex runtime") {
			t.Errorf("%s prompt names the Codex runtime without the option", name)
		}
	}

	first, repair, continuation = plannerPrompts(t, WithForbidRemoteChanges(), WithCodexRuntime())
	for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
		f, c := strings.Count(call.Prompt, plannerForbidRemoteChangesSentence), strings.Count(call.Prompt, plannerCodexNoCommitSentence)
		if f != 1 || c != 1 {
			t.Errorf("%s prompt with both options carries forbid-remote %d times and codex %d times, want 1 each", name, f, c)
			continue
		}
		if !strings.Contains(call.Prompt, plannerForbidRemoteChangesSentence+plannerCodexNoCommitSentence) {
			t.Errorf("%s prompt with both options does not put the codex paragraph right after the forbid-remote sentence", name)
		}
	}
}

// #316: the same prompt with a --verify-cmd too, so the server-test spelling
// that leaves such tests to --verify-cmd is a reviewed golden diff; the
// first-codex golden carries the spelling for a run without one.
func TestPlannerPromptGoldens_CodexRuntimeVerifyCommand(t *testing.T) {
	first, _, _ := plannerPrompts(t, WithCodexRuntime(), WithVerifyCommand(VerifyCommand{Command: goldenVerifyCommand}))
	checkPlannerGolden(t, "first-codex-verify-cmd", first.Prompt)
}

// #316: exactly one server-test spelling reaches the first attempt, its
// repair and a continuation, right after the no-commit paragraph and before
// the continuation section, and it is the one for whether the run has a
// --verify-cmd; without the option neither reaches any of them.
func TestPlannerPromptCodexServerTests(t *testing.T) {
	for _, tc := range []struct {
		name      string
		opts      []Option
		want, not string
	}{
		{"no verify-cmd", nil, plannerCodexServerTestsNoVerifyCmdSentence, plannerCodexServerTestsVerifyCmdSentence},
		{"verify-cmd", []Option{WithVerifyCommand(VerifyCommand{Command: goldenVerifyCommand})}, plannerCodexServerTestsVerifyCmdSentence, plannerCodexServerTestsNoVerifyCmdSentence},
	} {
		first, repair, continuation := plannerPrompts(t, append([]Option{WithCodexRuntime()}, tc.opts...)...)
		for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
			if n := strings.Count(call.Prompt, tc.want); n != 1 {
				t.Errorf("%s, %s prompt carries its server-test paragraph %d times, want 1", tc.name, name, n)
			}
			if strings.Contains(call.Prompt, tc.not) {
				t.Errorf("%s, %s prompt carries the other server-test paragraph", tc.name, name)
			}
			if !strings.Contains(call.Prompt, plannerCodexNoCommitSentence+tc.want) {
				t.Errorf("%s, %s prompt does not put the server-test paragraph right after the no-commit one", tc.name, name)
			}
		}
		if s, c := strings.Index(continuation.Prompt, tc.want), strings.Index(continuation.Prompt, goldenRemaining); s < 0 || c < 0 || s > c {
			t.Errorf("%s, continuation: paragraph at %d, remaining at %d; want the paragraph before the continuation section", tc.name, s, c)
		}
	}

	for _, opts := range [][]Option{nil, {WithVerifyCommand(VerifyCommand{Command: goldenVerifyCommand})}} {
		first, repair, continuation := plannerPrompts(t, opts...)
		for name, call := range map[string]runner.NodeInvocation{"first": first, "repair": repair, "continuation": continuation} {
			if strings.Contains(call.Prompt, plannerCodexServerTestsVerifyCmdSentence) || strings.Contains(call.Prompt, plannerCodexServerTestsNoVerifyCmdSentence) || strings.Contains(call.Prompt, "loopback") {
				t.Errorf("%s prompt carries a server-test paragraph without the option", name)
			}
		}
	}
}

// #316: without a --verify-cmd, a done-list command that runs server tests
// sends the final check to the unrunnableDoneItemMarker line RunGoal stops
// on, never a PASS over a done item nothing ran. With one, the paragraph
// carries the single Codex exception to doneListCommandRule: such a command
// is left to the verify command the engine runs at the sink, so no planned
// node runs it (the #316 run's own `go test ./internal/serve` beside
// `--verify-cmd 'make local'` FAILed on the environment), and the final check
// neither FAILs for it nor prints the marker line, and no longer asks for a
// character-for-character match with the verify command.
func TestPlannerPromptCodexServerTestsNeverPassUnrun(t *testing.T) {
	flat := func(s string) string { return strings.ReplaceAll(s, "\n", " ") }
	line := "\n    " + unrunnableDoneItemMarker + " <the command as the goal wrote it>\n"
	for _, want := range []string{line, "FINAL check node does not run", "replies FAIL", "Never\na PASS over such a command", "--verify-cmd"} {
		if !strings.Contains(flat(plannerCodexServerTestsNoVerifyCmdSentence), flat(want)) {
			t.Errorf("no verify-cmd paragraph lacks %q", want)
		}
	}

	exception := "Under Codex with a --verify-cmd, a done-list command that runs server tests\n" +
		"is left to --verify-cmd: the final check does not run it, and its reply\n" +
		"names it as left to the verify command; this is the one case where the\n" +
		"verify command stands in for a done-list command, because the engine runs\n" +
		"it at this sink and a failure there fails the node."
	for _, want := range []string{exception, "the FINAL check node included, even where a planned Bash pattern covers it", "does not FAIL for such a command, and its reply carries no unrunnable line for it"} {
		if !strings.Contains(flat(plannerCodexServerTestsVerifyCmdSentence), flat(want)) {
			t.Errorf("verify-cmd paragraph lacks %q", want)
		}
	}
	for _, not := range []string{unrunnableDoneItemMarker, "character for character", "satisfied only when it IS", "replies FAIL"} {
		if strings.Contains(plannerCodexServerTestsVerifyCmdSentence, not) {
			t.Errorf("verify-cmd paragraph still carries %q", not)
		}
	}
}
