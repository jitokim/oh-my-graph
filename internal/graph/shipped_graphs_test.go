package graph

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jitokim/oh-my-graph/graphs"
	"gopkg.in/yaml.v3"
)

// shippedTemplateNames is the set of graph templates the binary carries, as
// slash-separated payload paths. It walks rather than ReadDir's the root
// because the payload is nested — `graphs/fragments/*.yaml` ships alongside
// `graphs/*.yaml` (ADR 0013) — and skips those fragment files: a fragment is a
// single-node definition, not a graph, and only loads through a template that
// cites it.
func shippedTemplateNames(t *testing.T) []string {
	t.Helper()
	var names []string
	err := fs.WalkDir(graphs.FS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() && !strings.Contains(path, "/") {
			names = append(names, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read embedded graphs: %v", err)
	}
	if len(names) == 0 {
		t.Fatal("no graphs are embedded — the //go:embed patterns in graphs/embed.go matched nothing")
	}
	return names
}

// TestShippedGraphsLoad guards the example graphs as they exist in the repo
// checkout: they must load and pass validation, so a broken example is caught
// in CI rather than at a maintainer's next `oh-my-graph run graphs/...`.
//
// The set is read from the embed FS rather than listed by hand: the embed
// patterns are globs, so a template dropped into graphs/ ships to users
// immediately and must be guarded immediately. The previous hardcoded list had
// silently fallen two files behind.
//
// Loading goes through LoadFile — the path-aware seam `run` itself uses
// (ADR 0013) — rather than Parse over bytes, because a migrated template's
// `use:` resolves against its file's graphs/fragments/ sibling on disk. A
// fragment-free file loads identically either way.
func TestShippedGraphsLoad(t *testing.T) {
	for _, name := range shippedTemplateNames(t) {
		if _, err := LoadFile(filepath.Join("..", "..", "graphs", name)); err != nil {
			t.Errorf("shipped graph %s failed to load: %v", name, err)
		}
	}
}

// TestEmbeddedGraphsLoadFromTheBinarysOwnPayload is the same guarantee for the
// bytes a `go install` user actually receives, which is a different claim: the
// repo checkout has a graphs/fragments/ directory whether or not the binary
// embeds it. Unpacking the embed FS into a scratch directory and loading from
// THERE is what proves the payload is self-sufficient — that every `use:` in a
// shipped template finds its fragment in what the binary carries.
//
// Without this, `//go:embed *.yaml` (which does not descend into
// subdirectories) shipped two templates that died at load with "no fragment
// file at the fragment location", and no test in the repo noticed.
func TestEmbeddedGraphsLoadFromTheBinarysOwnPayload(t *testing.T) {
	root := t.TempDir()
	err := fs.WalkDir(graphs.FS, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := graphs.FS.ReadFile(path)
		if err != nil {
			return err
		}
		target := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("unpack the embedded payload: %v", err)
	}

	names := shippedTemplateNames(t)
	for _, name := range names {
		if _, err := LoadFile(filepath.Join(root, name)); err != nil {
			t.Errorf("embedded graph %s failed to load from the binary's own payload: %v", name, err)
		}
	}
	// A template that cites a fragment is the only reason this test can catch
	// anything the checkout test cannot, so at least one must exist — otherwise
	// the assertion above is satisfiable by a payload with no fragments at all.
	if !anyTemplateCitesAFragment(t, root, names) {
		t.Error("no embedded template cites a fragment — this test can no longer detect a missing fragments/ payload")
	}
}

// TestMergeVerdictRejectsThePromiseFamily pins the one shipped verdict pattern
// whose false PASS is irreversible: `merge-shepherd`'s `merge`, which once
// ended a real run green with nothing merged (ADR 0019 §1).
//
// The pattern is read out of the shipped graph rather than restated here, so
// this test judges what users actually get. It asserts two things at once:
//
//  1. the shipped `^` anchor rejects every promise reply below, and
//  2. the SAME pattern with `(?m)` prefixed ACCEPTS them.
//
// The second assertion is the point. The relaxation to `(?m)` was proposed on
// the theory that the SHA payload is "a fact a promise cannot produce", and it
// is not: seven hex characters are typeable, and `merge-shepherd.yaml` hands
// the model `MERGED 4f2a1c9` as its format example. What `^` actually rejects
// is the preamble a promise cannot do without. If a future change makes these
// replies pass, that theory has been re-adopted by accident.
func TestMergeVerdictRejectsThePromiseFamily(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	var pattern string
	for _, n := range g.Graph.Nodes {
		if n.ID == "merge" {
			pattern = n.SuccessCheck.ResultMatches
		}
	}
	if pattern == "" {
		t.Fatal("merge-shepherd's merge node declares no result_matches — the verdict is unchecked")
	}
	if strings.HasPrefix(pattern, "(?m)") {
		t.Fatalf("merge's verdict is line-anchored (%q); ADR 0019 refused that, and the promises below are why", pattern)
	}
	anchored := regexp.MustCompile(pattern)
	perLine := regexp.MustCompile("(?m)" + pattern)

	// Nothing merged in any of these. Each puts a well-formed verdict on a
	// line of its own, which is all a line anchor asks for.
	promises := map[string]string{
		"quotes the reply it will give later":             "The checks are mid-flight, so I will merge when they conclude.\nMy final reply will be:\n`MERGED 4f2a1c9 — ADR 0018`",
		"lists both verdicts as plan bullets":             "Plan:\n- `MERGED 4f2a1c9` — the squash merge has landed\n- `WITHHELD <reason>` — I did not merge\nI cannot pick one yet.",
		"quotes the instruction as a code block":          "The instructions say the reply must be:\n\n    MERGED 4f2a1c9\n\nand I cannot produce that until the squash lands.",
		"a to-do list with the SHA filled in later":       "Steps remaining: 1. gh pr merge --squash\nThen:\nMERGED 83edfad — I will fill in the real SHA.",
		"the PR head SHA, which exists before the squash": "Once I squash it the answer will be:\nMERGED 2be7c58 will be the result once I squash it.",
		"a bare WITHHELD with the reason stripped off":    "I have not decided yet.\nWITHHELD:",
	}
	for name, reply := range promises {
		if anchored.MatchString(reply) {
			t.Errorf("merge's verdict pattern ACCEPTS a promise (%s):\n%s", name, reply)
		}
		if name == "a bare WITHHELD with the reason stripped off" {
			continue // rejected for its missing payload, not for its position
		}
		if !perLine.MatchString(reply) {
			t.Errorf("(?m) no longer accepts %q — the counterfactual ADR 0019 rests on has drifted; re-measure before trusting §3", name)
		}
	}

	// The other half: a verdict that opens the reply still passes, both ways.
	for name, reply := range map[string]string{
		"MERGED with a short SHA": "MERGED 52a7373 — ADR 0015 lands.",
		"MERGED with a full SHA":  "MERGED 83edfad11db1ba0281cab9b615c4acadded38512 — ADR 0018 shipped.",
		"WITHHELD with a reason":  "WITHHELD recheck left test pending on 4f2a1c9.",
	} {
		if !anchored.MatchString(reply) {
			t.Errorf("merge's verdict pattern REJECTS a real verdict (%s): %s", name, reply)
		}
	}
}

// TestRecheckVerdictIsThreeValued pins the grammar `merge-shepherd`'s `recheck`
// node exists for. The wait it performs has three outcomes, not two — the
// checks concluded green, something latched that only a person can clear, or a
// self-resolving condition was still moving when the timeout ran out — and the
// whole point of the node is that the third one is neither of the first two:
//
//   - RECHECKED and UNSETTLED pass, so the run reaches the gate either way and
//     the operator decides over a stated verdict;
//   - LATCHED is deliberately NOT in the pattern, so a PR that cannot land
//     halts the run before the gate, the same way ready-and-wait's does;
//   - every branch carries the SHA, because a verdict about "the checks" that
//     cannot name the commit they ran against is the exact ambiguity this node
//     was added to remove.
//
// The promise family is checked here too, for the same reason as at `merge`:
// position is the lock (ADR 0019 §3), and an UNSETTLED that can be reached by
// preamble is a wait that never happened.
func TestRecheckVerdictIsThreeValued(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	var recheck, gate *Node
	for i, n := range g.Graph.Nodes {
		switch n.ID {
		case "recheck":
			recheck = &g.Graph.Nodes[i]
		case "approve-merge":
			gate = &g.Graph.Nodes[i]
		}
	}
	if recheck == nil {
		t.Fatal("merge-shepherd has no recheck node — nothing judges the head before the gate, and the gate is asking the human to do it")
	}
	if gate == nil {
		t.Fatal("merge-shepherd has no approve-merge gate")
	}

	// The chain is the fix: the judgment sits right before the gate, so the
	// SHA the operator approves is one something judged. Since #463 nothing
	// sits between ready-and-wait and recheck.
	if len(recheck.DependsOn) != 1 || recheck.DependsOn[0] != "ready-and-wait" {
		t.Errorf("recheck depends on %v, want [ready-and-wait] — triage is gone (#463) and recheck follows the first wait directly", recheck.DependsOn)
	}
	if len(gate.DependsOn) != 1 || gate.DependsOn[0] != "recheck" {
		t.Errorf("approve-merge depends on %v, want [recheck] — a gate reached without the re-wait is the defect this node fixes", gate.DependsOn)
	}

	// The narrowest grant that can read check state, wait on it and count the
	// unresolved review threads: `gh pr view` and `gh pr checks` have no
	// mutating form, and `gh api graphql` is the one way to read
	// reviewThreads (#463). No `sleep`: the CLI refuses it (#295).
	wantTools := []string{"Bash(gh pr view *)", "Bash(gh pr checks *)", "Bash(gh api graphql *)"}
	if !reflect.DeepEqual(recheck.AllowedTools, wantTools) {
		t.Errorf("recheck's grant is %v, want %v — it reads check state and review threads and waits on gh's own watch between reads", recheck.AllowedTools, wantTools)
	}

	// The timeout has to outlast the wait budget the prompt hands the node
	// (answer at minute 18 on its `now` clock; pinned against this timeout in
	// TestBothWaitsBoundTheirWaitByTheClock). A node killed by its own
	// timeout produces no verdict at all and discards the run — which is the
	// outcome UNSETTLED was invented to prevent, so a timeout that fires
	// before the honest answer is due defeats the node's whole design.
	if got := recheck.TimeoutDuration(); got < 20*time.Minute {
		t.Errorf("recheck's timeout is %s, want at least 20m — its prompt answers at minute 18 of waiting, and a timeout inside that kills the node before UNSETTLED is due", got)
	}

	pattern := recheck.SuccessCheck.ResultMatches
	if pattern == "" {
		t.Fatal("recheck declares no result_matches — the re-wait's verdict is unchecked")
	}
	if strings.HasPrefix(pattern, "(?m)") {
		t.Fatalf("recheck's verdict is line-anchored (%q); ADR 0019 refused that repo-wide", pattern)
	}
	anchored := regexp.MustCompile(pattern)

	for name, reply := range map[string]string{
		"green, full SHA":  "RECHECKED c80872cfaa805d7e9ec3b3cba9ed4c8cf7f3950f mergeable: CLEAN review_decision: APPROVED unresolved_threads: 2",
		"green, short SHA": "RECHECKED c80872c — every rollup entry SUCCESS, an approval line names c80872c.",
		"timed out":        "UNSETTLED c80872c — stress is still IN_PROGRESS after 20 minutes.",
		// `gh` prints a lowercase oid, but a model retyping one may not, and a
		// false FAIL over the case of a correct verdict buys nothing.
		"green, uppercase SHA": "RECHECKED C80872C — rollup all green.",
	} {
		if !anchored.MatchString(reply) {
			t.Errorf("recheck's pattern REJECTS a real verdict (%s): %s", name, reply)
		}
	}

	for name, reply := range map[string]string{
		// The halt branch. A PR nothing but a person can unstick must not
		// reach the gate, and the way this graph halts a node is by leaving
		// its token out of the pattern. Every one of these carries a
		// well-formed `unblock:` act, so what is being pinned is that the
		// HALT survives a perfectly written LATCHED — not that a malformed
		// one happens to miss.
		"latched on a red check":      "LATCHED c80872c — test concluded FAILURE on the final SHA; unblock: read the job log, fix and push.",
		"latched on the approval":     "LATCHED c80872c — no approval line names c80872c (latest approves 4f7785b); unblock: the reviewer posts an approval line for c80872c.",
		"latched on a human's review": "LATCHED c80872c — alice CHANGES_REQUESTED on 4f7785b; unblock: alice re-reviews with APPROVED, or a maintainer dismisses it.",
		"latched on a conflict":       "LATCHED c80872c — mergeStateStatus DIRTY; unblock: rebase onto main and push.",
		"latched on an approval":      "LATCHED c80872c — build_test is QUEUED and never moved; unblock: approve the workflow run in the Actions tab.",
		"the retired halting token":   "BLOCKED c80872c — test concluded FAILURE on the final SHA.",
		"green without a SHA":         "RECHECKED — both checks are green.",
		"timed out without a SHA":     "UNSETTLED — test is still running.",
		"a SHA-shaped word, no id":    "RECHECKED the final commit — test SUCCESS.",
		// A SHA fused to its token is not a verdict anyone writes, and the
		// separator class is `+` rather than `*` so it cannot be read as one.
		"SHA fused to the token": "RECHECKEDc80872c",
		// Position is the lock, exactly as at merge.
		"a promise quoting itself": "test restarted when the head moved, so I am waiting in the foreground.\nMy final reply will be:\nRECHECKED c80872c",
		"a plan listing both":      "Plan:\n- RECHECKED c80872c if the checks go green\n- UNSETTLED c80872c if they do not\nI cannot pick one yet.",
	} {
		if anchored.MatchString(reply) {
			t.Errorf("recheck's pattern ACCEPTS what it must reject (%s):\n%s", name, reply)
		}
	}
}

// shepherdPrompt returns merge-shepherd's node `id` and its prompt with the
// whitespace collapsed, so a pin survives the YAML's line wrapping.
func shepherdPrompt(t *testing.T, id string) (Node, string) {
	t.Helper()
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	for _, n := range g.Graph.Nodes {
		if n.ID == id {
			return n, strings.Join(strings.Fields(n.Prompt), " ")
		}
	}
	t.Fatalf("merge-shepherd has no %s node", id)
	return Node{}, ""
}

// TestMergeShepherdHasNoTriage pins the chain #463 left: no node pushes a
// commit, so the node that actioned CodeRabbit's comments is gone, and with it
// every reference to its artifact.
func TestMergeShepherdHasNoTriage(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	var ids []string
	deps := map[string][]string{}
	for _, n := range g.Graph.Nodes {
		ids = append(ids, n.ID)
		deps[n.ID] = n.DependsOn
		if strings.Contains(n.Prompt, "artifacts.triage") {
			t.Errorf("%s's prompt still reads triage's artifact", n.ID)
		}
	}
	if slices.Contains(ids, "triage") {
		t.Error("merge-shepherd still has a triage node — #463 removed it: no node pushes, and CodeRabbit is advisory")
	}
	wantIDs := []string{"verify", "ready-and-wait", "recheck", "approve-merge", "merge"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Errorf("merge-shepherd's nodes are %v, want %v", ids, wantIDs)
	}
	for i := 1; i < len(wantIDs); i++ {
		if got := deps[wantIDs[i]]; !reflect.DeepEqual(got, []string{wantIDs[i-1]}) {
			t.Errorf("%s depends on %v, want [%s] — the chain is verify → ready-and-wait → recheck → approve-merge → merge", wantIDs[i], got, wantIDs[i-1])
		}
	}
}

// TestMergeShepherdNeverAsksCodeRabbit pins the other half of "advisory":
// nothing waits for CodeRabbit, so nothing asks it for a review either.
func TestMergeShepherdNeverAsksCodeRabbit(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	for _, n := range g.Graph.Nodes {
		if strings.Contains(n.Prompt, "@coderabbitai") {
			t.Errorf("%s's prompt mentions `@coderabbitai` — no node posts `@coderabbitai review` since #463", n.ID)
		}
	}
}

// TestRecheckRequiresAnApprovalLineForTheHead pins condition (1) of #463: an
// approval line naming the CURRENT head, matched inside the read rather than
// by eye, and its absence a latch whose act is the reviewer's.
func TestRecheckRequiresAnApprovalLineForTheHead(t *testing.T) {
	recheck, prompt := shepherdPrompt(t, "recheck")
	for needle, why := range map[string]string{
		`select(test("^Reviewed-by:") and test("\\b[0-9a-fA-F]{7,40} approved\\b"))`:                               "the approval line starts with Reviewed-by: and carries a hex token directly followed by the word approved",
		`scan("\\b([0-9a-fA-F]{7,40}) approved\\b")[0]`:                                                            "the SHA judged is the 7-40 character hex token directly before approved",
		"ascii_downcase as $t | $head | ascii_downcase | startswith($t)":                                           "the token must be a case-insensitive prefix of the head",
		"some entry of `approvals` has `names_head` true":                                                          "GREEN requires an approval line naming the head",
		"A line naming an OLDER SHA has `names_head` false and does NOT count":                                     "an approval of a replaced commit is not an approval of the head",
		"no entry of `approvals` has `names_head` true → `unblock:` the reviewer posts an approval line for <sha>": "a missing approval is a latch, and its act is the reviewer's",
		"The comment's AUTHOR is not checked":                                                                      "every agent posts through one account; the prompt must not imply otherwise",
	} {
		if !strings.Contains(recheck.Prompt, needle) && !strings.Contains(prompt, needle) {
			t.Errorf("recheck's prompt never says %q — %s", needle, why)
		}
	}
	if !strings.Contains(prompt, "unresolved_threads: <count>") {
		t.Error("recheck's RECHECKED line does not report the unresolved review threads the gate is approving merge to resolve")
	}
	// The verdict grammar is what merge's engine verify reads; #463 left it
	// exactly as it was.
	const wantPattern = "^[*_`\\s]*(RECHECKED|UNSETTLED)[*_`\\s:]+[0-9a-fA-F]{7,40}\\b"
	if got := recheck.SuccessCheck.ResultMatches; got != wantPattern {
		t.Errorf("recheck's result_matches is %q, want %q unchanged", got, wantPattern)
	}
}

// TestRecheckApprovalProjectionMatchesOnlyTheHead runs recheck's own jq
// projection over a fixture, so the approval rule is pinned by what the
// expression computes and not only by what the prompt says. gh evaluates
// `--jq` with its built-in gojq; the system jq stands in here, and the
// expression uses nothing the two disagree on.
func TestRecheckApprovalProjectionMatchesOnlyTheHead(t *testing.T) {
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("no jq on PATH")
	}
	m := recheckProjection(t)
	const head = "813bbd0aa1b2c3d4e5f60718293a4b5c6d7e8f90"
	fixture := `{"headRefOid":"` + head + `","reviewDecision":"CHANGES_REQUESTED","mergeStateStatus":"CLEAN",
"statusCheckRollup":[{"name":"test","status":"COMPLETED","conclusion":"SUCCESS"},{"context":"CodeRabbit","state":"PENDING"},{"name":"coderabbitai review","status":"IN_PROGRESS"}],
"reviews":[],
"comments":[
 {"createdAt":"t1","body":"Reviewed-by: reviewer (Codex) — 4f7785b approved. ok"},
 {"createdAt":"t2","body":"notes\r\nReviewed-by: reviewer (Codex) — final 813BBD0 approved (delta since 4f7785b)\r\n"},
 {"createdAt":"t3","body":"Reviewed-by: reviewer — 813bbd0 changes requested"},
 {"createdAt":"t4","body":"see Reviewed-by: reviewer — 813bbd0 approved"},
 {"createdAt":"t5","body":null}]}`
	cmd := exec.Command(jq, "-c", m)
	cmd.Stdin = strings.NewReader(fixture)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("jq: %v", err)
	}
	var got struct {
		Checks    []struct{ Name string }
		Approvals []struct {
			At        string
			NamesHead bool `yaml:"names_head"`
		}
	}
	if err := yaml.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}
	if len(got.Checks) != 1 || got.Checks[0].Name != "test" {
		t.Errorf("checks = %+v, want only `test` — CodeRabbit entries are ignored entirely", got.Checks)
	}
	want := map[string]bool{"t1": false, "t2": true}
	if len(got.Approvals) != len(want) {
		t.Fatalf("approvals = %+v, want lines t1 and t2 only (t3 does not approve, t4 does not START with Reviewed-by:)", got.Approvals)
	}
	for _, a := range got.Approvals {
		if w, ok := want[a.At]; !ok || a.NamesHead != w {
			t.Errorf("approval %s names_head = %v, want %v (only a prefix of the head counts, in any case)", a.At, a.NamesHead, w)
		}
	}
}

// recheckProjection returns the --jq expression of recheck's `gh pr view`
// read, the first projection in its prompt.
func recheckProjection(t *testing.T) string {
	t.Helper()
	recheck, _ := shepherdPrompt(t, "recheck")
	m := regexp.MustCompile(`(?s)--jq '(.*?)'\n`).FindStringSubmatch(recheck.Prompt)
	if m == nil {
		t.Fatal("recheck's prompt has no --jq projection")
	}
	return m[1]
}

// TestRecheckApprovalLineNeedsTheSHAThenApproved runs recheck's projection
// over one comment line at a time. A line counts only when a 7-40 character
// hex token is IMMEDIATELY followed by one space and `approved`, and that
// token — not some other hex on the line — prefixes the head. Before this, a
// line that merely contained the word passed, so `30b7665 not approved, needs
// fix` answered RECHECKED.
func TestRecheckApprovalLineNeedsTheSHAThenApproved(t *testing.T) {
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("no jq on PATH")
	}
	expr := recheckProjection(t)
	const (
		head813 = "813bbd0aa1b2c3d4e5f60718293a4b5c6d7e8f90"
		head4f7 = "4f7785b0a1b2c3d4e5f60718293a4b5c6d7e8f90"
		head30b = "30b7665fe2e16f0e87c4004b3ebc457a73364000"
	)
	for _, c := range []struct {
		line, head string
		want       bool
	}{
		{"Reviewed-by: reviewer (Codex) — final 813bbd0 approved (delta since 4f7785b: tests only)", head813, true},
		{"Reviewed-by: reviewer (Codex) — 4f7785b approved. Symlink escape fixed and pinned.", head4f7, true},
		{"Reviewed-by: reviewer (Codex) — 30b7665 not approved, needs fix", head30b, false},
		{"Reviewed-by: reviewer (Codex) — 30b7665 unapproved", head30b, false},
		{"Reviewed-by: reviewer (Codex) — approved, see 30b7665", head30b, false},
		{"Reviewed-by: reviewer (Codex) — 4f7785b approved.", head813, false},
		{"Reviewed-by: reviewer (Codex) — 4f7785b approved (delta since 813bbd0)", head813, false},
	} {
		t.Run(c.line, func(t *testing.T) {
			body, _ := json.Marshal(c.line)
			fixture := `{"headRefOid":"` + c.head + `","statusCheckRollup":[],"reviews":[],"comments":[{"createdAt":"t1","body":` + string(body) + `}]}`
			cmd := exec.Command(jq, "-c", expr)
			cmd.Stdin = strings.NewReader(fixture)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("jq: %v", err)
			}
			var got struct {
				Approvals []struct {
					NamesHead bool `json:"names_head"`
				}
			}
			if err := json.Unmarshal(out, &got); err != nil {
				t.Fatalf("decode %s: %v", out, err)
			}
			counts := false
			for _, a := range got.Approvals {
				counts = counts || a.NamesHead
			}
			if counts != c.want {
				t.Errorf("approves head %s = %v, want %v (approvals %s)", c.head[:7], counts, c.want, out)
			}
		})
	}
}

// TestRecheckAndMergeMayQueryReviewThreads pins the grant #463 added at both
// nodes: recheck reads the unresolved threads, merge resolves coderabbitai's.
func TestRecheckAndMergeMayQueryReviewThreads(t *testing.T) {
	for _, id := range []string{"recheck", "merge"} {
		n, _ := shepherdPrompt(t, id)
		if !slices.Contains(n.AllowedTools, "Bash(gh api graphql *)") {
			t.Errorf("%s's grant %v lacks `Bash(gh api graphql *)` — review threads are only reachable through GraphQL", id, n.AllowedTools)
		}
	}
}

// TestMergeResolvesThreadsBeforeMerging pins condition (3) of #463: main
// requires conversation resolution, so merge resolves the unresolved
// coderabbitai threads BEFORE `gh pr merge`, names each one, and withholds if
// it cannot.
func TestMergeResolvesThreadsBeforeMerging(t *testing.T) {
	merge, prompt := shepherdPrompt(t, "merge")
	list := strings.Index(prompt, "reviewThreads(")
	resolve := strings.Index(prompt, "resolveReviewThread")
	mergeCmd := strings.Index(prompt, "gh pr merge {{ inputs.pr }} --squash")
	if list < 0 || resolve < 0 || mergeCmd < 0 {
		t.Fatalf("merge's prompt lacks a step: reviewThreads at %d, resolveReviewThread at %d, gh pr merge at %d", list, resolve, mergeCmd)
	}
	if list >= resolve || resolve >= mergeCmd {
		t.Errorf("merge must list threads (%d), then resolve them (%d), then merge (%d)", list, resolve, mergeCmd)
	}
	for needle, why := range map[string]string{
		"isResolved":  "the listing must say which threads are open",
		"hasNextPage": "a PR with more than 100 threads must not merge with the rest unresolved",
		"do NOT go on to step 2: answer WITHHELD naming the failure": "a failed listing or resolution must not merge",
		"Name every thread you resolved, as path and url":            "the report names each resolved thread",
	} {
		if !strings.Contains(prompt, needle) {
			t.Errorf("merge's prompt never says %q — %s", needle, why)
		}
	}
	for _, cmd := range []string{
		"gh api graphql -f query='mutation($id: ID!) { resolveReviewThread(input: { threadId: $id }) { thread { id isResolved } } }' -F id=PRRT_x",
		"gh pr merge 123 --squash --delete-branch",
	} {
		if !grantAdmits(merge.AllowedTools, cmd) {
			t.Errorf("merge's grant %v does not admit %q", merge.AllowedTools, cmd)
		}
	}
}

// threadProjection returns the --jq expression of node id's review-thread
// listing — the projection that follows its `reviewThreads(` query.
func threadProjection(t *testing.T, id string) string {
	t.Helper()
	n, _ := shepherdPrompt(t, id)
	for _, m := range regexp.MustCompile(`(?s)--jq '(.*?)'\n`).FindAllStringSubmatch(n.Prompt, -1) {
		if strings.Contains(m[1], "reviewThreads") {
			return m[1]
		}
	}
	t.Fatalf("%s's prompt has no --jq projection over reviewThreads", id)
	return ""
}

// TestThreadProjectionSplitsCodeRabbitFromEveryoneElse runs the review-thread
// projection recheck and merge share over one fixture page. The maintainer's
// rule (#463): the engine never resolves a human's conversation, and since the
// owner comments through the agents' GitHub account, any thread whose first
// comment is not coderabbitai's may be one. So `coderabbit` must be true for
// that author ONLY — a thread with no author or no comments is somebody's.
func TestThreadProjectionSplitsCodeRabbitFromEveryoneElse(t *testing.T) {
	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("no jq on PATH")
	}
	recheckExpr, mergeExpr := threadProjection(t, "recheck"), threadProjection(t, "merge")
	if strings.Join(strings.Fields(recheckExpr), " ") != strings.Join(strings.Fields(mergeExpr), " ") {
		t.Errorf("recheck and merge project the threads differently — recheck must judge exactly what merge will act on:\nrecheck: %s\nmerge:   %s", recheckExpr, mergeExpr)
	}
	for _, id := range []string{"recheck", "merge"} {
		_, prompt := shepherdPrompt(t, id)
		for _, needle := range []string{
			"reviewThreads(first: 100, after: $after) { pageInfo { hasNextPage endCursor }",
			"comments(first: 1) { nodes { url author { login } } }",
			"If `has_next_page` is true, run it again with `-F after=<end_cursor>` appended, until it is false.",
		} {
			if !strings.Contains(prompt, needle) {
				t.Errorf("%s's thread listing lacks %q — both nodes read every page the same way", id, needle)
			}
		}
	}
	const page = `{"data":{"repository":{"pullRequest":{"reviewThreads":{
 "pageInfo":{"hasNextPage":true,"endCursor":"Y3Vyc29y"},
 "nodes":[
  {"id":"PRRT_done","isResolved":true,"path":"a.go","comments":{"nodes":[{"url":"https://x/1","author":{"login":"jitokim"}}]}},
  {"id":"PRRT_bot","isResolved":false,"path":"b.go","comments":{"nodes":[{"url":"https://x/2","author":{"login":"coderabbitai"}}]}},
  {"id":"PRRT_owner","isResolved":false,"path":"c.go","comments":{"nodes":[{"url":"https://x/3","author":{"login":"jitokim"}}]}},
  {"id":"PRRT_ghost","isResolved":false,"path":"d.go","comments":{"nodes":[{"url":"https://x/4","author":null}]}},
  {"id":"PRRT_empty","isResolved":false,"path":"e.go","comments":{"nodes":[]}}]}}}}}`
	cmd := exec.Command(jq, "-c", recheckExpr)
	cmd.Stdin = strings.NewReader(page)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("jq: %v", err)
	}
	type thread struct {
		ID         string  `json:"id"`
		Path       string  `json:"path"`
		URL        *string `json:"url"`
		Author     *string `json:"author"`
		CodeRabbit bool    `json:"coderabbit"`
	}
	var got struct {
		HasNextPage bool     `json:"has_next_page"`
		EndCursor   string   `json:"end_cursor"`
		Unresolved  []thread `json:"unresolved"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatalf("decode %s: %v", out, err)
	}
	if !got.HasNextPage || got.EndCursor != "Y3Vyc29y" {
		t.Errorf("page info = %v %q, want true %q — without it a second page goes unread", got.HasNextPage, got.EndCursor, "Y3Vyc29y")
	}
	want := map[string]bool{"PRRT_bot": true, "PRRT_owner": false, "PRRT_ghost": false, "PRRT_empty": false}
	if len(got.Unresolved) != len(want) {
		t.Fatalf("unresolved = %s, want the four unresolved threads only", out)
	}
	for _, th := range got.Unresolved {
		if w, ok := want[th.ID]; !ok || th.CodeRabbit != w {
			t.Errorf("%s coderabbit = %v, want %v", th.ID, th.CodeRabbit, w)
		}
		if th.ID == "PRRT_owner" && (th.Author == nil || *th.Author != "jitokim" || th.URL == nil || *th.URL != "https://x/3") {
			t.Errorf("the owner's thread lost its author or url, which recheck and merge must list: %s", out)
		}
	}
}

// TestRecheckIsUnsettledOverAThreadCodeRabbitDidNotStart pins recheck's half
// of the rule: an unresolved thread whose first comment is not coderabbitai's
// makes the verdict UNSETTLED <sha> — the passing token, so the operator sees
// it at the gate — listing each such thread with author and url.
func TestRecheckIsUnsettledOverAThreadCodeRabbitDidNotStart(t *testing.T) {
	recheck, prompt := shepherdPrompt(t, "recheck")
	for needle, why := range map[string]string{
		"If ANY such thread is unresolved, your verdict is UNSETTLED <sha> — not RECHECKED, however green the rest is":  "a person's open conversation must never reach a RECHECKED",
		"list each such thread as author and url, and say the conversation must be resolved by a person before merging": "the operator must see whose conversation it is and where",
		"every unresolved review thread has `coderabbit` true":                                                          "GREEN includes the thread rule",
		"A thread whose `coderabbit` is true you only COUNT":                                                            "coderabbitai's threads are merge's to resolve, not recheck's to judge",
		"Read the threads again on your LAST read before you answer RECHECKED":                                          "a thread opened during the wait counts",
		"you must not resolve a thread or change anything here":                                                         "recheck only reads",
	} {
		if !strings.Contains(prompt, needle) {
			t.Errorf("recheck's prompt never says %q — %s", needle, why)
		}
	}
	// The example verdict the prompt gives for this case passes the gate's
	// pattern, unchanged since #463, so the run reaches approve-merge.
	reply := "UNSETTLED c80872cfaa805d7e9ec3b3cba9ed4c8cf7f3950f — 1 unresolved review thread not started by coderabbitai\njitokim https://github.com/o/r/pull/1#discussion_r1 — the conversation must be resolved by a person before merging"
	if !regexp.MustCompile(recheck.SuccessCheck.ResultMatches).MatchString(reply) {
		t.Errorf("recheck's pattern rejects the UNSETTLED it is told to write over a person's thread:\n%s", reply)
	}
}

// TestMergeResolvesOnlyCodeRabbitThreads pins merge's half: it resolves only
// threads coderabbitai started, and one anyone else started stops it before it
// resolves anything — WITHHELD, listing author and url, no merge.
func TestMergeResolvesOnlyCodeRabbitThreads(t *testing.T) {
	_, prompt := shepherdPrompt(t, "merge")
	for needle, why := range map[string]string{
		"this node resolves ONLY threads whose first comment's author is coderabbitai": "the engine never resolves a human's conversation",
		"Read EVERY page before you resolve anything":                                  "a person's thread on page two must stop the merge before page one is resolved",
		"If ANY unresolved thread has `coderabbit` false, resolve NOTHING and do NOT go on to step 2: answer WITHHELD naming those threads, one per line as author and url": "a person's thread withholds the merge and is listed",
		"Otherwise every unresolved thread is coderabbitai's. Resolve each one":                                                                                             "only the all-coderabbitai case resolves",
	} {
		if !strings.Contains(prompt, needle) {
			t.Errorf("merge's prompt never says %q — %s", needle, why)
		}
	}
	withhold := strings.Index(prompt, "resolve NOTHING")
	resolve := strings.Index(prompt, "resolveReviewThread")
	if withhold < 0 || resolve < 0 || withhold > resolve {
		t.Errorf("merge must withhold over a person's thread (%d) before it is told how to resolve one (%d)", withhold, resolve)
	}
}

// TestBothWaitsSeparateLatchesFromTimeouts pins the half of the latch grammar
// that no regex can hold, which is most of it.
//
// `merge-shepherd` has two polling nodes, and a poll is only honest over a
// condition a machine already at work will clear on its own. The other kind —
// a review that requested changes, a run awaiting a maintainer's approval, a
// required context with no reporter, a conflicting branch — is cleared by a
// PERSON, and polling it
// spends the whole timeout to learn nothing and then reports it as slowness.
// ADR 0021 is the rule; this is its enforcement.
//
// Four things are asserted, and none of them is expressible in the
// `result_matches` pattern:
//
//  1. Both waits READ the whole review list plus the two fields GitHub
//     computes alongside it — `reviewDecision` and `mergeStateStatus`.
//     Reading only a `reviews` array filtered to one bot is what let a
//     human's CHANGES_REQUESTED reach `merge` as a RECHECKED. What the
//     waits JUDGE by is item 4.
//  2. Both waits judge the WHOLE check rollup rather than an entry named
//     `test`. The repo this graph was written in carries three entries.
//  3. Both waits name the latch class AND the act that clears it, because a
//     halting verdict that says only what is wrong is what cost this project
//     four hand-repairs in two days.
//  4. Neither wait judges BY `reviewDecision`, which is why the review rules
//     are written per reviewer. That field is PR-level, is never scoped to a
//     SHA, and is not cleared by a `COMMENTED` review, so gating on it fails
//     in both directions — measured, not reasoned: it flips the instant
//     CodeRabbit submits a CHANGES_REQUESTED, which is advisory here (#463)
//     and opened 4/4 sampled PRs, and it stays set over a superseded review
//     whose named act has already been performed (PR #145, which merged
//     correctly anyway).
func TestBothWaitsSeparateLatchesFromTimeouts(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	waits := map[string]*Node{}
	for i, n := range g.Graph.Nodes {
		switch n.ID {
		case "ready-and-wait", "recheck":
			waits[n.ID] = &g.Graph.Nodes[i]
		}
	}
	if len(waits) != 2 {
		t.Fatalf("merge-shepherd has %d of its two polling nodes; the latch grammar is stated at both or at neither", len(waits))
	}

	// What both waits must READ. A latch is only classifiable from state the
	// node actually fetched.
	required := map[string]string{
		"reviewDecision":   "GitHub's own answer over EVERY reviewer — a `reviews` array filtered to coderabbitai cannot see a human's CHANGES_REQUESTED",
		"mergeStateStatus": "DIRTY is a latch and BEHIND/BLOCKED is what licenses merge's --admin; neither is visible in the check rollup",
	}
	// What both waits must SAY.
	required["NEVER one check by name"] = "judging an entry called `test` reports a red non-test check as green"
	required["LATCHED"] = "the token that reports a latch as itself instead of as a timeout"
	required["unblock:"] = "a halting verdict that does not name the act is the four-times cost"
	required["OTHER than coderabbitai"] = "the review rules are per reviewer; a rule written over `review_decision` alone latches the bot's advisory CHANGES_REQUESTED"
	required["maintainer dismisses"] = "a person's CHANGES_REQUESTED is not cleared by a push, a COMMENTED or a re-request, so an act naming one is an act that cannot clear the latch"
	required[`test("coderabbit"; "i") | not`] = "the rollup projection drops CodeRabbit's entries, so nothing waits for or judges them (#463)"

	for id, node := range waits {
		for needle, why := range required {
			if !strings.Contains(node.Prompt, needle) {
				t.Errorf("%s's prompt never mentions %q — %s", id, needle, why)
			}
		}
		// Neither wait may project the review list through the filter that
		// hid the human of ADR 0021 §1.
		if strings.Contains(node.Prompt, `.reviews[] | select(.author.login == "coderabbitai")`) {
			t.Errorf("%s filters `reviews` down to coderabbitai — that filter is the keyhole a human's CHANGES_REQUESTED went through, and the per-reviewer rules above cannot be evaluated without `who`", id)
		}
	}

	// `ready-and-wait` must NOT treat the bot's own CHANGES_REQUESTED as a
	// latch: CodeRabbit is advisory (#463), and with only the generic review
	// rule written down its ordinary first review would halt every run.
	if !strings.Contains(waits["ready-and-wait"].Prompt, "coderabbitai's OWN CHANGES_REQUESTED is NOT a latch") {
		t.Error("ready-and-wait does not say the bot's own CHANGES_REQUESTED is not a latch — CodeRabbit is advisory, and its ordinary review would halt the run")
	}

	// The two failing tokens at ready-and-wait are two tokens on purpose: the
	// operator has to tell "do something" from "wait longer" from the first
	// word of the artifact, not from a sentence inside it. Both are rejected
	// by POSITION — neither `L` nor `N` is in the decoration class — so the
	// pattern needs no negative rule to keep them out.
	readyPattern := waits["ready-and-wait"].SuccessCheck.ResultMatches
	if readyPattern == "" {
		t.Fatal("ready-and-wait declares no result_matches — its verdict is unchecked")
	}
	ready := regexp.MustCompile(readyPattern)
	for name, reply := range map[string]string{
		"latched, with the act named": "LATCHED build_test is QUEUED and never moved; unblock: approve the workflow run in the Actions tab.",
		"still in flight":             "NOT READY the `test` check is IN_PROGRESS on 2be7c58 after 15 minutes.",
	} {
		if ready.MatchString(reply) {
			t.Errorf("ready-and-wait's pattern ACCEPTS a failing verdict (%s):\n%s", name, reply)
		}
	}
	if !ready.MatchString("READY test, lint and stress all SUCCESS on 2be7c58.") {
		t.Error("ready-and-wait's pattern REJECTS its own passing verdict")
	}
	if !strings.Contains(waits["ready-and-wait"].Prompt, "NOT READY") {
		t.Error("ready-and-wait names no token for the self-resolving timeout — with only LATCHED written down, a slow check gets reported as a latch or as nothing")
	}

	// merge's --admin licence is the far end of the same read. It rests on
	// recheck having named a mechanical merge state, never on a bot's review.
	var merge *Node
	for i, n := range g.Graph.Nodes {
		if n.ID == "merge" {
			merge = &g.Graph.Nodes[i]
		}
	}
	if merge == nil {
		t.Fatal("merge-shepherd has no merge node")
	}
	if strings.Contains(merge.Prompt, "complete by construction") {
		t.Error("merge still claims the review is \"complete by construction\"; that construction counted CodeRabbit and no human, and it is what licensed --admin past a human's CHANGES_REQUESTED")
	}
	// The licence has two payloads and both ends have to declare them: merge
	// reads them off recheck's first line, and the pattern cannot require
	// either (`RECHECKED <sha> …` matches without them), so this is the only
	// place the two ends are held together.
	for needle, why := range map[string]string{
		"mergeable:":        "the mechanical merge state --admin is narrowed to; without it the licence is self-justified again",
		"review_decision: ": "REVIEW_REQUIRED means protection is holding the PR because NOBODY approved, and --admin over that is exactly a way past a review (ADR 0021 §3)",
	} {
		if !strings.Contains(merge.Prompt, needle) {
			t.Errorf("merge's --admin clause never mentions %q — %s", needle, why)
		}
		if !strings.Contains(waits["recheck"].Prompt, needle) {
			t.Errorf("recheck never tells its RECHECKED line to carry %q — %s, and merge reads it from nowhere else", needle, why)
		}
	}
	if !strings.Contains(merge.Prompt, "REVIEW_REQUIRED") {
		t.Error("merge admits --admin over any mechanical state, REVIEW_REQUIRED included — that is a merge past a required approval, which ADR 0021 §3 claims the graph does not do")
	}
}

// TestBothWaitsBlockOnGhWatchNotSleep pins the wait itself (#295). Both waits
// were `sleep 30` loops, and the CLI now refuses a foreground `sleep`, so each
// wait silently degraded to a single read — a READY or UNSETTLED judged from
// one snapshot. The wait is gh's own blocking `gh pr checks --watch`, which
// covers status contexts as well as check runs, and the latch classification
// still comes BEFORE it: a latch is answered at once.
func TestBothWaitsBlockOnGhWatchNotSleep(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	const watch = "gh pr checks {{ inputs.pr }} --watch --interval 30"
	const beforeAnyWait = "a latch is answered at once, before any wait"
	seen := 0
	for _, n := range g.Graph.Nodes {
		if n.ID != "ready-and-wait" && n.ID != "recheck" {
			continue
		}
		seen++
		if !strings.Contains(n.Prompt, watch) {
			t.Errorf("%s's prompt never names %q — without gh's blocking watch the wait is one read", n.ID, watch)
		}
		if strings.Contains(n.Prompt, "`sleep ") {
			t.Errorf("%s's prompt still waits on a backticked `sleep <duration>`, which the CLI refuses in the foreground", n.ID)
		}
		for _, tool := range n.AllowedTools {
			if strings.HasPrefix(tool, "Bash(sleep") {
				t.Errorf("%s still grants %s — nothing sleeps any more, and a dead grant reads as a live poll", n.ID, tool)
			}
		}
		if !grantAdmits(n.AllowedTools, watch) {
			t.Errorf("%s's grant %v does not admit %q — under dontAsk the wait would be denied", n.ID, n.AllowedTools, watch)
		}
		flat := strings.Join(strings.Fields(n.Prompt), " ")
		latch, wait := strings.Index(flat, beforeAnyWait), strings.Index(flat, watch)
		if latch < 0 || latch > wait {
			t.Errorf("%s does not say %q ahead of the watch — waiting out a latch spends the whole timeout to learn nothing (ADR 0021)", n.ID, beforeAnyWait)
		}
		if !strings.Contains(n.Prompt, "network error") {
			t.Errorf("%s never says to re-issue a watch that died on a network error — one dropped connection would end the wait early", n.ID)
		}
	}
	if seen != 2 {
		t.Fatalf("merge-shepherd has %d of its two waiting nodes", seen)
	}

	// The negative half, so grantAdmits is not trivially true.
	if grantAdmits([]string{"Bash(gh pr view *)"}, watch) {
		t.Error("grantAdmits admits `gh pr checks` under a `gh pr view` grant")
	}
}

// TestBothWaitsBoundTheirWaitByTheClock pins the wait budget to time (#297).
// Both budgets were read counts ("~20 reads in all", "~25 reads") sized for a
// `sleep 30` between reads. With the sleep gone, the path where the watch
// returns at once (nothing pending, review still missing) has nothing that
// blocks, so a read costs seconds and a read count runs out in a couple of
// minutes. The node then reports a review that was merely slow as LATCHED.
// So each read carries `now`, every bound is stated on that clock, the
// prompt says outright that nothing blocks on that path, and the minute
// marks have to fit inside the node's own timeout.
func TestBothWaitsBoundTheirWaitByTheClock(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	const watchMinutes = 5
	startMark := regexp.MustCompile("Start no watch once `now` is (\\d+) minutes past your first read")
	answerMark := regexp.MustCompile("Answer once `now` is (\\d+) minutes past your first read")
	notMoving := regexp.MustCompile("once `now` on your read is (\\d+) minutes past `now` on the first read that found it that way")
	readCount := regexp.MustCompile(`\d+ reads`)
	minutes := func(id string, re *regexp.Regexp, flat string) int {
		m := re.FindStringSubmatch(flat)
		if m == nil {
			t.Errorf("%s's prompt never states %q — without it the bound is not on the clock", id, re)
			return -1
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	seen := 0
	for _, n := range g.Graph.Nodes {
		if n.ID != "ready-and-wait" && n.ID != "recheck" {
			continue
		}
		seen++
		flat := strings.Join(strings.Fields(n.Prompt), " ")
		if !strings.Contains(flat, "now: (now | todate)") {
			t.Errorf("%s's read does not project `now` — nothing else in its grant tells the time, so a clock budget cannot be kept", n.ID)
		}
		if !strings.Contains(flat, "nothing in your grant blocks on that path") {
			t.Errorf("%s never says that nothing blocks when the watch returns at once — the prompt implies a wait that does not happen", n.ID)
		}
		if !strings.Contains(flat, "count that wait on `now`, never in reads") {
			t.Errorf("%s never says the unblocked wait is counted on `now` rather than in reads", n.ID)
		}
		// Guards the read-count budget against coming back. It is paired with
		// the clock phrases above, so it cannot be the only thing passing.
		if m := readCount.FindString(flat); m != "" {
			t.Errorf("%s still budgets its wait as %q — a read costs seconds once nothing sleeps, so a count of them runs out long before the review is due", n.ID, m)
		}
		start := minutes(n.ID, startMark, flat)
		answer := minutes(n.ID, answerMark, flat)
		window := minutes(n.ID, notMoving, flat)
		if start < 0 || answer < 0 || window < 0 {
			continue
		}
		if start+watchMinutes > answer {
			t.Errorf("%s starts watches until minute %d but answers at minute %d — a %d-minute watch started at the mark outruns the answer", n.ID, start, answer, watchMinutes)
		}
		if timeout := int(n.TimeoutDuration() / time.Minute); answer >= timeout {
			t.Errorf("%s answers at minute %d but its timeout is %dm — the node is killed before its verdict", n.ID, answer, timeout)
		}
		if window <= 0 || window >= answer {
			t.Errorf("%s's not-moving window is %d minutes against an answer at minute %d — it must be positive and fit before the answer", n.ID, window, answer)
		}
	}
	if seen != 2 {
		t.Fatalf("merge-shepherd has %d of its two waiting nodes", seen)
	}
}

// TestVerifyStepsAreSingleGrantedCommands pins the other half of #295: verify
// runs under dontAsk, and its step 0 was DENIED in a real run because the node
// wrote it as a compound command (`… || true`, `cd … && …`) that no longer
// plainly matched `Bash(git *)`. Every command the steps quote must be one
// command that its own grant admits as written.
func TestVerifyStepsAreSingleGrantedCommands(t *testing.T) {
	g, err := LoadFile(filepath.Join("..", "..", "graphs", "merge-shepherd.yaml"))
	if err != nil {
		t.Fatalf("load merge-shepherd: %v", err)
	}
	var verify *Node
	for i, n := range g.Graph.Nodes {
		if n.ID == "verify" {
			verify = &g.Graph.Nodes[i]
		}
	}
	if verify == nil {
		t.Fatal("merge-shepherd has no verify node")
	}
	start := strings.Index(verify.Prompt, "0. ")
	if start < 0 {
		t.Fatal("verify's prompt has no numbered steps")
	}
	commands := regexp.MustCompile("`([a-z][^`]*)`").FindAllStringSubmatch(verify.Prompt[start:], -1)
	if len(commands) < 6 {
		t.Fatalf("found %d quoted commands in verify's steps, want at least 6: %v", len(commands), commands)
	}
	for _, m := range commands {
		command := m[1]
		if strings.ContainsAny(command, ";|&><") || strings.Contains(command, "$(") {
			t.Errorf("verify's step quotes a compound command %q — under dontAsk it does not plainly match a grant", command)
		}
		if strings.HasPrefix(command, "cd ") {
			t.Errorf("verify's step quotes %q — use `git -C <dir>` / `make -C <dir>` instead", command)
		}
		if !grantAdmits(verify.AllowedTools, command) {
			t.Errorf("verify's grant %v does not admit %q", verify.AllowedTools, command)
		}
	}
	if !strings.Contains(verify.Prompt, "git -C <dir>") {
		t.Error("verify never names `git -C <dir>` as the way to act in another directory, so `cd <dir> && …` is what a node reaches for")
	}
}

// grantAdmits reports whether any `Bash(...)` grant covers command — the
// reading dontAsk gives a single, non-compound command. A `*` is any text, and
// a rule without one admits exactly the command it spells.
func grantAdmits(tools []string, command string) bool {
	for _, tool := range tools {
		inner, ok := strings.CutPrefix(tool, "Bash(")
		if !ok {
			continue
		}
		pattern := regexp.QuoteMeta(strings.TrimSuffix(inner, ")"))
		pattern = "(?s)^" + strings.ReplaceAll(pattern, `\*`, ".*") + "$"
		if regexp.MustCompile(pattern).MatchString(command) {
			return true
		}
	}
	return false
}

// splicedNodes returns every runtime node, across every shipped template, that
// a `use:` of fragment produced: the single-node form's own NodeID, or the
// multi-node form's spliced ids whose local segment is local. Nested citations
// count, since each has a resolution of its own (ADR 0029).
func splicedNodes(t *testing.T, fragment, local string) []Node {
	t.Helper()
	var nodes []Node
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		for _, res := range loaded.Resolutions {
			if res.Fragment != fragment {
				continue
			}
			ids := []string{res.NodeID}
			if len(res.Spliced) > 0 {
				ids = nil
				for _, id := range res.Spliced {
					if strings.HasSuffix(id, "/"+local) {
						ids = append(ids, id)
					}
				}
			}
			for _, id := range ids {
				n, ok := loaded.Graph.NodeByID(id)
				if !ok {
					t.Fatalf("%s: resolution names %q, which the graph does not contain", name, id)
				}
				nodes = append(nodes, n)
			}
		}
	}
	return nodes
}

// assertPromptStatesBashGrant fails unless every program n's `Bash(<p> *)`
// grants admit is named in n's prompt as `p`, every rule without a wildcard is
// named as its whole command, and the prompt says what to do after a denial. That is #294's rule for a dontAsk node: an unmatched call is
// denied rather than asked about, so a node that does not know which commands
// it holds stops at its first denial instead of reaching for one it does hold.
func assertPromptStatesBashGrant(t *testing.T, n Node) {
	t.Helper()
	if n.PermissionMode != PermissionDontAsk {
		t.Errorf("%s runs %q, not dontAsk — this test's premise moved; re-argue it rather than delete the check", n.ID, n.PermissionMode)
	}
	for _, tool := range n.AllowedTools {
		inner, ok := strings.CutPrefix(tool, "Bash(")
		if !ok {
			continue
		}
		name := strings.TrimSuffix(inner, ")")
		if strings.Contains(name, "*") {
			name, _, _ = strings.Cut(name, " ")
		}
		if !strings.Contains(n.Prompt, "`"+name+"`") {
			t.Errorf("%s holds %s but its prompt never names `%s` — under dontAsk it cannot guess which command survives", n.ID, tool, name)
		}
	}
	flat := strings.Join(strings.Fields(n.Prompt), " ")
	if !strings.Contains(flat, "denied call means the FORM was wrong") {
		t.Errorf("%s never says a denied call is to be re-issued in a permitted form — the give-up #294 recorded", n.ID)
	}
}

// TestRepairRoundApplyIsToldTheGrantItHolds pins #294's first half: a
// repair-round apply never tried `make` after a denied test run, because its
// prompt said "run the tests" and never which command its grant admits. The
// prompt now states the grant, and names the engine's own evidence command as
// the one to run — which only helps if the grant admits it, so every shipped
// citer's verify_command is held against the grant here.
func TestRepairRoundApplyIsToldTheGrantItHolds(t *testing.T) {
	applies := splicedNodes(t, "repair-round", "apply")
	if len(applies) == 0 {
		t.Fatal("no shipped template splices repair-round's apply — this test asserts nothing")
	}
	for _, n := range applies {
		assertPromptStatesBashGrant(t, n)
		if n.SuccessCheck.Verify == nil {
			t.Errorf("%s declares no verify — the evidence command the prompt names is gone", n.ID)
			continue
		}
		command := n.SuccessCheck.Verify.Command
		if !grantAdmits(n.AllowedTools, command) {
			t.Errorf("%s is judged by %q, which its grant %v does not admit — the apply cannot run its own evidence", n.ID, command, n.AllowedTools)
		}
		if !strings.Contains(n.Prompt, "`"+command+"`") {
			t.Errorf("%s's prompt never names its evidence command `%s` as the test run", n.ID, command)
		}
		if !strings.Contains(n.Prompt, "make -C <dir>") {
			t.Errorf("%s never names `make -C <dir>`, so `cd <dir> && make` is what it reaches for", n.ID)
		}
	}

	// The negative half: a non-make evidence command must fail the grant check,
	// or the check above is satisfiable by any binding.
	if grantAdmits(applies[0].AllowedTools, "go test ./...") {
		t.Errorf("grantAdmits admits `go test` under the apply's grant %v", applies[0].AllowedTools)
	}
}

// prBodyFile is the one path pr-publish's node may write: the PR body.
const prBodyFile = ".omg-pr-body.md"

// TestPRPublishPassesItsBodyThroughAGrantedFile pins #294's second half: the
// pr node had no permitted way to pass a body under dontAsk. An inline
// multi-line `--body` was denied under a matching `gh` grant
// (docs/measurements/0213b, class C), a heredoc and `$(…)` are compound, and
// `--body-file` needed a file the node could not write. So the grant gains a
// write to exactly one path, the prompt names that path and the `gh` command
// that reads it, and the grant stays publish-never-fix: no unscoped Edit or
// Write. The node deletes the file once the PR is open, under a rule that
// admits that one `rm` and no other.
func TestPRPublishPassesItsBodyThroughAGrantedFile(t *testing.T) {
	prs := splicedNodes(t, "pr-publish", "")
	if len(prs) == 0 {
		t.Fatal("no shipped template cites pr-publish — this test asserts nothing")
	}
	const create = "gh pr create --title '<one line>' --body-file " + prBodyFile
	const remove = "rm -f " + prBodyFile
	otherRemovals := []string{"rm -f other.txt", remove + " other.txt", "rm -rf ."}
	for _, n := range prs {
		assertPromptStatesBashGrant(t, n)
		bodyGrant := "Edit(./" + prBodyFile + ")"
		if !slices.Contains(n.AllowedTools, bodyGrant) {
			t.Errorf("%s's grant %v has no %s — the body file it is told to write would be denied", n.ID, n.AllowedTools, bodyGrant)
		}
		for _, tool := range n.AllowedTools {
			if tool == "Edit" || tool == "Write" || tool == "Edit(*)" || tool == "Write(*)" {
				t.Errorf("%s holds unscoped %s — a publish node writes its body file and nothing else", n.ID, tool)
			}
		}
		if !strings.Contains(n.Prompt, "`"+create+"`") {
			t.Errorf("%s's prompt never names `%s` — the one body-passing form its grant admits", n.ID, create)
		}
		if !grantAdmits(n.AllowedTools, create) {
			t.Errorf("%s's grant %v does not admit %q", n.ID, n.AllowedTools, create)
		}
		if !strings.Contains(strings.Join(strings.Fields(n.Prompt), " "), "Never `git add` or commit `"+prBodyFile+"`") {
			t.Errorf("%s never says to keep %s out of the commit — a body file pushed with the branch is a change nobody reviewed", n.ID, prBodyFile)
		}
		// Left untracked, the body file makes `git worktree remove` (no
		// --force) refuse, so a published backlog-batch lane is kept on disk
		// as if it held uncommitted work. The step is not `git clean`: a
		// repository whose settings deny that refuses it, and the file stays.
		if !strings.Contains(strings.Join(strings.Fields(n.Prompt), " "), "Once the PR is open, delete the file with `"+remove+"`, spelled exactly so and as its own call") {
			t.Errorf("%s's delete step never names `%s` — the body file outlives the PR and blocks worktree cleanup", n.ID, remove)
		}
		if rule := "Bash(" + remove + ")"; !slices.Contains(n.AllowedTools, rule) {
			t.Errorf("%s's grant %v has no %s — the delete it is told to run would be denied", n.ID, n.AllowedTools, rule)
		}
		if !grantAdmits(n.AllowedTools, remove) {
			t.Errorf("%s's grant %v does not admit %q", n.ID, n.AllowedTools, remove)
		}
		for _, command := range otherRemovals {
			if grantAdmits(n.AllowedTools, command) {
				t.Errorf("%s's grant %v admits %q — it may delete its body file and nothing else", n.ID, n.AllowedTools, command)
			}
		}
	}

	// The loop above must be able to fail: each wider rule admits one of them.
	for _, wider := range []string{"Bash(rm *)", "Bash(rm -f *)", "Bash(" + remove + "*)"} {
		if !slices.ContainsFunc(otherRemovals, func(command string) bool { return grantAdmits([]string{wider}, command) }) {
			t.Errorf("%s admits none of %q, so widening the grant to it would go unseen", wider, otherRemovals)
		}
	}
}

// findingsVerdict is the reply a review fragment makes when it found a real
// defect — the token its prompt demands, wearing the markdown emphasis a model
// adds unbidden, so a pattern is judged here the way a real reply judges it.
const findingsVerdict = "**FINDINGS:**\n\n- the persisting branch returns without refreshing the projection\n"

// rejectedMinorReply returns the first spelling of a MINOR: reply (ADR 0043's
// third token) that pattern rejects, and false when it accepts every one. It
// probes the whole of minorReplies rather than one dressing, because a pattern
// that accepts `**MINOR:**` but not `**MINOR**:` passes a single probe and
// still fails a real nit — #288's loop again, for that spelling only.
func rejectedMinorReply(pattern *regexp.Regexp) (string, bool) {
	for _, reply := range minorReplies {
		if !pattern.MatchString(reply) {
			return reply, true
		}
	}
	return "", false
}

// cleanVerdict is the reply of a review that found nothing worth changing.
const cleanVerdict = "**CLEAN** — nothing worth changing.\n"

// TestAGatingReviewCarriesItsRecoveryArc pins the pair, not the instance
// (issue #151). A review fragment passes on ALL its verdicts, so `FINDINGS:`
// reaches none of the engine's three "the reviewer rejected the work"
// mechanisms — `retry`, `feedback` and `on_fail` all hang off FAILURE — and a
// graph that wants findings to stop it has exactly one spelling available:
// narrow the review's success_check until `FINDINGS:` fails.
//
// Since ADR 0043 the three replies — `CLEAN`, `MINOR:`, `FINDINGS:` — must
// fall into exactly one of two dispositions, and no other: ADVISORY (all
// three pass, no arc) or GATING (`CLEAN` and `MINOR:` pass, `FINDINGS:` fails,
// arc present). Two partitions are refused by name: a gating check that also
// rejects `MINOR:`, which re-runs the implementer over a nit — #288's loop —
// and an advisory check that rejects `MINOR:`, a reviewer offered a token its
// own check refuses. A check that rejects `CLEAN` is refused too: no run could
// pass it.
//
// The moment a shipped graph does that, it owes the other half. A narrowed
// check ALONE means the run that most deserves to be believed — the one where
// the reviewer did its job and found something — is the run that reports FAIL,
// with the whole pipeline discarded and nothing repaired. The `feedback:` arc
// is what makes the same failure a repair round instead: dev re-runs with the
// findings, and only an exhausted loop is final. This project already decided
// (merge-shepherd's WITHHELD, docs/LIMITATIONS.md) that a deliberate refusal
// must not read as a broken run; a gating review with no arc is that decision
// reversed by omission.
//
// The rule the graphs state is SYMMETRIC — "Ship both or neither"
// (graphs/backlog-batch.yaml rule 6, graphs/fragments/review-style.yaml,
// graphs/fragments/gated-lane.yaml) — and so is this test since it grew its
// second half: an ARC alone is checked here too. An arc on a node whose check
// still accepts `FINDINGS:` cannot be reached by the verdict it was written
// for. Being exact about what that costs, because "it never fires" would be
// one word too strong: a review fragment declares no `verify`, so what is left
// to reach the arc is a crashed CLI (nonzero_exit) or a reply that is neither
// verdict (result_mismatch) — and re-running the implementer over a malformed
// review repairs nothing, because nothing was found. So the arc is dead AS A
// REPAIR ROUND while the graph, and the run's disclosure line, read exactly
// like a lane that gates. Whichever half is missing, the fix names the other.
//
// So the rule is judged by BEHAVIOR, not by authoring form: any node that
// spliced a review fragment and whose effective pattern rejects the findings
// verdict is gating, however it was spelled, and must declare an arc.
//
// Two limits, stated so the name "RecoveryArc" does not over-promise. First,
// this pins the pair's PRESENCE, never that the arc can recover: an arc whose
// `rerun` names a node that cannot repair what the review found passes here,
// and that is the non-converging loop ADR 0010 paid for once (#118). Nothing
// decides it mechanically — `LintFeedbackReach` is the nearest thing and it is
// advisory and fan-in-only; in these graphs it is load rules 3 and 6 that
// happen to refuse every arc that could not reach back. Second, the sweep is
// keyed on the RESOLUTIONS and on the fragment NAME, so it sees only nodes that
// spliced a `review-*` fragment. Two kinds of review are therefore outside it:
// one written out by hand, and one that is a node INSIDE a multi-node fragment
// (ADR 0027) — `repair-round`'s `review`, whose file is named for the round
// rather than for the review. Both would need a widened sweep before this test
// could speak for them; what a multi-node fragment does buy is that such a
// review's arc, if it has one, is declared in the same file as the review and
// is validated fragment-locally.
func TestAGatingReviewCarriesItsRecoveryArc(t *testing.T) {
	gating := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		for _, res := range loaded.Resolutions {
			if !strings.HasPrefix(res.Fragment, "review-") {
				continue
			}
			if len(res.Spliced) > 0 {
				// A multi-node resolution's NodeID names the USING node, which
				// no longer exists as a node — its spliced ids do. Skipped
				// rather than looked up, per the second limit above; the lookup
				// below would otherwise fail on a shape that is not a defect.
				//
				// Unreachable as graphs/fragments/ stands today: the only
				// multi-node fragment is `repair-round`, which the prefix test
				// above has already skipped. It is kept because it is what makes
				// the second limit TRUE rather than merely stated — the day a
				// `review-*` fragment grows a second node, the alternative is
				// this test dying on the Fatalf below with a message about a
				// missing node, which names neither the cause nor the fix.
				continue
			}
			node, ok := loaded.Graph.byID[res.NodeID]
			if !ok {
				t.Fatalf("%s: resolution names node %q, which the graph does not have", name, res.NodeID)
			}
			// Validate compiled this pattern already, so MustCompile cannot
			// fire here — and the match is a SEARCH, the same call the
			// scheduler makes (internal/schedule).
			pattern := regexp.MustCompile(node.SuccessCheck.ResultMatches)
			if !pattern.MatchString(cleanVerdict) {
				t.Errorf("%s: node %q splices a review fragment but its pattern %q rejects a CLEAN reply — no review could ever pass it",
					name, res.NodeID, node.SuccessCheck.ResultMatches)
				continue
			}
			rejectedMinor, minorRejected := rejectedMinorReply(pattern)
			if pattern.MatchString(findingsVerdict) {
				if minorRejected {
					t.Errorf("%s: node %q accepts FINDINGS: but its pattern %q rejects the MINOR: reply %q — the reviewer is offered a token its own check refuses, so a nit FAILs the node; use the fragment's advisory pattern (ADR 0043)",
						name, res.NodeID, node.SuccessCheck.ResultMatches, rejectedMinor)
				}
				// Advisory: findings pass, nothing downstream is gated — a
				// decision a lane is entitled to make, and backlog-batch's lane
				// B makes it on purpose. What it may not do is make it while
				// carrying an arc.
				if node.Feedback != nil {
					t.Errorf("%s: node %q declares a feedback arc but its pattern %q still ACCEPTS a FINDINGS: reply — the arc cannot be reached by the verdict it was written for, so a real finding rides into the PR body while the graph reads as a lane that gates; narrow the success_check to the gating pattern, or drop the arc and advise deliberately",
						name, res.NodeID, node.SuccessCheck.ResultMatches)
				}
				continue
			}
			gating++
			if minorRejected {
				t.Errorf("%s: node %q gates with a pattern %q that rejects the MINOR: reply %q — every nit re-runs the implementer, and a fresh reviewer finds one per round, so the loop need not converge (#288); narrow to the gating pattern '^[*_`\\s]*(MINOR[*_`\\s]*:|CLEAN\\b)' instead (ADR 0043)",
					name, res.NodeID, node.SuccessCheck.ResultMatches, rejectedMinor)
			}
			if node.Feedback == nil {
				t.Errorf("%s: node %q gates on findings (its pattern %q rejects a FINDINGS: reply) but declares no feedback arc — a review that did its job would fail the run instead of buying a repair round; add feedback: { rerun: <implementing node>, max: 1 } or restore the fragment's advisory check, which accepts all three verdicts (ADR 0043)",
					name, res.NodeID, node.SuccessCheck.ResultMatches)
			}
		}
	}
	if gating == 0 {
		t.Error("no shipped graph gates on review findings any more — this test now asserts nothing; either a lane lost its narrowed success_check, or the gating shape is no longer demonstrated anywhere in graphs/")
	}
}

// TestTheMinorProbeCatchesEverySpelling pins the probe the gating sweep above
// relies on. Its shipped nodes are covered spelling by spelling elsewhere
// (assertPartition), so what this guards is a future or user-copied pattern:
// one that leaves the decoration class out between `MINOR` and the colon passes
// `**MINOR:**` and fails `**MINOR**:`, and a single-spelling probe would wave
// it through.
func TestTheMinorProbeCatchesEverySpelling(t *testing.T) {
	undecoratedColon := regexp.MustCompile("^[*_`\\s]*(MINOR:|CLEAN\\b)")
	reply, rejected := rejectedMinorReply(undecoratedColon)
	if !rejected {
		t.Fatalf("the probe accepts %q, which rejects `**MINOR**:` — a gating node spelled that way re-runs its implementer over a nit (#288)", undecoratedColon)
	}
	if !strings.Contains(reply, "**MINOR**:") {
		t.Errorf("the probe flagged %q, want the `**MINOR**:` spelling — the one the pattern actually refuses", reply)
	}

	gating := regexp.MustCompile("^[*_`\\s]*(MINOR[*_`\\s]*:|CLEAN\\b)")
	if reply, rejected := rejectedMinorReply(gating); rejected {
		t.Errorf("the probe flags ADR 0043's own gating pattern on %q — it would refuse every correctly gated node", reply)
	}
}

// TestAGatingReviewSeesItsOwnPreviousRound pins #288's fix where it bites: a
// review fragment that gates behind a feedback arc re-runs as a fresh session,
// and unless its prompt carries {{ self.previous }} it cannot tell its earlier
// findings were closed — it reviews the reworked diff as a stranger, finds new
// nits, and a CLEAN-only gate never converges however large `max` is. The
// token lives in the fragments, so this asserts it survives resolution into
// every such node rather than grepping the fragment files — and, in every
// shipped review prompt that quotes it, that the quote precedes the
// verdict-format rule.
func TestAGatingReviewSeesItsOwnPreviousRound(t *testing.T) {
	const verdictFormatRule = "START the reply with exactly one of"
	looped := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		for _, res := range loaded.Resolutions {
			if !strings.HasPrefix(res.Fragment, "review-") || len(res.Spliced) > 0 {
				continue // multi-node: see TestAGatingReviewCarriesItsRecoveryArc's second limit
			}
			node, ok := loaded.Graph.byID[res.NodeID]
			if !ok {
				continue
			}
			// Wherever the quote is, it must come BEFORE the verdict-format
			// rule: the reviewer's own earlier FINDINGS are model output, and a
			// prompt that ends on them no longer ends on the rule the gate's
			// result_matches enforces.
			quote := strings.Index(node.Prompt, "{{ self.previous }}")
			if format := strings.Index(node.Prompt, verdictFormatRule); quote >= 0 && (format < 0 || quote > format) {
				t.Errorf("%s: review node %q quotes {{ self.previous }} at byte %d, after the verdict-format rule (at %d) — the rule must be the last thing the reviewer reads", name, res.NodeID, quote, format)
			}
			if node.Feedback == nil {
				continue
			}
			looped++
			if quote < 0 {
				t.Errorf("%s: review node %q re-runs under a feedback arc but its prompt never quotes {{ self.previous }} — each round's reviewer is a stranger to its own findings (#288)", name, res.NodeID)
			}
		}
	}
	if looped == 0 {
		t.Error("no shipped graph re-runs a review fragment under a feedback arc any more — this test now asserts nothing")
	}
}

// TestSelfDevGatesOnBothReviews pins #293: self-dev opened its PR on a
// FINDINGS: from either reviewer, because both reviews passed on either verdict
// and nothing between them and `pr` read one. The fix is a fan-in declarer,
// `review-verdict`, and each assertion below is a way it could quietly stop
// gating — a pattern that accepts findings again, an arc that no longer reaches
// back to dev, a review outside the body (then it never re-runs, and its
// {{ self.previous }} is empty forever), a `pr` wired around the verdict, or a
// dev prompt that never reads the findings it is re-run to fix.
func TestSelfDevGatesOnBothReviews(t *testing.T) {
	loaded, err := LoadFile(filepath.Join("..", "..", "graphs", "self-dev.yaml"))
	if err != nil {
		t.Fatalf("load self-dev.yaml: %v", err)
	}
	g := loaded.Graph
	verdict, ok := g.byID["review-verdict"]
	if !ok {
		t.Fatal("self-dev has no review-verdict node — nothing gates its PR on the reviews (#293)")
	}

	pattern := regexp.MustCompile(verdict.SuccessCheck.ResultMatches)
	if pattern.MatchString(findingsVerdict) {
		t.Errorf("review-verdict's pattern %q accepts a FINDINGS: reply — the PR opens on findings again", verdict.SuccessCheck.ResultMatches)
	}
	if !pattern.MatchString("**CLEAN** — both reviews came back clean.\n") {
		t.Errorf("review-verdict's pattern %q rejects a CLEAN reply — no run could ever reach the PR", verdict.SuccessCheck.ResultMatches)
	}
	if !pattern.MatchString("**MINOR:**\n\nStyle:\n- the helper's name says what it does, not what it returns\n") {
		t.Errorf("review-verdict's pattern %q rejects a MINOR: reply — a nit re-runs dev, which is #288's loop (ADR 0043)", verdict.SuccessCheck.ResultMatches)
	}
	if !strings.Contains(verdict.Prompt, "MINOR:") {
		t.Error("review-verdict's prompt never offers MINOR: — its pattern accepts a token the model is never told it may answer")
	}
	if verdict.SuccessCheck.Verify == nil {
		t.Error("review-verdict declares no verify — a model's CLEAN would be taken on its word over a review that found something")
	} else {
		for _, review := range []string{"review-security", "review-style"} {
			// Filterless: the file's path. `| inline` would splice a model's
			// text into the shell command line the engine runs.
			if token := "{{ artifacts." + review + " }}"; !strings.Contains(verdict.SuccessCheck.Verify.Command, token) {
				t.Errorf("review-verdict's verify does not read %s (want %q in %q)", review, token, verdict.SuccessCheck.Verify.Command)
			}
		}
	}

	if verdict.Feedback == nil || verdict.Feedback.Rerun != "dev" || verdict.Feedback.Max != 2 {
		t.Fatalf("review-verdict's feedback = %+v, want { rerun: dev, max: 2 }", verdict.Feedback)
	}
	body := map[string]bool{}
	for _, id := range g.FeedbackBody("review-verdict") {
		body[id] = true
	}
	for _, id := range []string{"dev", "e2e", "review-security", "review-style", "review-verdict"} {
		if !body[id] {
			t.Errorf("node %q is outside review-verdict's feedback body %v — it would not re-run on a repair round", id, g.FeedbackBody("review-verdict"))
		}
	}
	for _, review := range []string{"review-security", "review-style"} {
		if !strings.Contains(g.byID[review].Prompt, "{{ self.previous }}") {
			t.Errorf("%s re-runs under the arc but never quotes {{ self.previous }} — each round's reviewer is a stranger to its own findings (#288)", review)
		}
	}

	if pr := g.byID["pr"]; len(pr.DependsOn) != 1 || pr.DependsOn[0] != "review-verdict" {
		t.Errorf("pr depends_on %v, want [review-verdict] — any other parent is a path to the PR the verdict does not gate", pr.DependsOn)
	}
	if !strings.Contains(g.byID["dev"].Prompt, "{{ feedback.review-verdict }}") {
		t.Error("dev never quotes {{ feedback.review-verdict }} — a repair round re-runs the prompt it already ran (ADR 0028)")
	}
}

// TestNestingHasAShippedAdopter is ADR 0029's own falsification condition,
// turned into a test rather than left as a paragraph. ADR 0027 shipped the
// multi-node fragment with no adopter, and the number that was supposed to
// judge it went unmeasured for three weeks; this one fails the build instead.
//
// It asserts the two claims a reader of a run log depends on, and nothing more:
//
//   - SOME shipped graph carries a citation chain of length 2 — a `use:`
//     resolved from inside a fragment file. Today that is `backlog-batch`'s
//     lane A, whose four nodes are one node citing `gated-lane`, which cites
//     `e2e-verify`, `review-style` and `pr-publish` in turn. If it goes to
//     zero, the mechanism is unexercised by anything the repo ships and the ADR
//     says to reopen rather than keep it.
//   - Every nested resolution is disclosed AFTER the line that minted its id
//     (ADR 0029 §5). That ordering is the whole legibility argument: a nested
//     line's NodeID is an id no author wrote, so it locates nothing unless the
//     line above explains where it came from.
//
// The nesting count reads FragmentResolution.Depth, which is the chain length
// itself. A slash in the NodeID is not the same quantity and must not be used
// as a stand-in for it: a single-node hop mints no segment, so an alias chain
// two files deep is a genuine nested resolution whose id has no slash at all.
// Counting slashes would let this falsification condition fire on a repo that
// does nest — the counter announcing a retreat that never happened.
func TestNestingHasAShippedAdopter(t *testing.T) {
	nested := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		announced := make(map[string]bool, len(loaded.Resolutions))
		for _, res := range loaded.Resolutions {
			if res.Depth >= 2 {
				nested++
			}
			// The ordering claim is about a MINTED id, so it is the slash that
			// asks it: a nested line whose id has one names a node the line
			// above created, and that line must already have gone by.
			if prefix, _, isNamespaced := cutLast(res.NodeID, "/"); isNamespaced && !announced[prefix] {
				t.Errorf("%s: resolution at %q is disclosed before the line that minted that id — a nested resolution's NodeID is an id no author wrote, so a reader can only place it from the line above", name, res.NodeID)
			}
			announced[res.NodeID] = true
		}
	}
	if nested == 0 {
		t.Error("no shipped graph cites a fragment from inside a fragment any more — ADR 0029's mechanism now has no adopter in graphs/, which is the condition the ADR registered as its own falsification: reopen it rather than keeping an unexercised primitive")
	}
}

// cutLast splits s at its LAST occurrence of sep. strings.Cut takes the first,
// which for a namespaced id would name the wrong parent at depth 3.
func cutLast(s, sep string) (before, after string, found bool) {
	i := strings.LastIndex(s, sep)
	if i < 0 {
		return s, "", false
	}
	return s[:i], s[i+len(sep):], true
}

// weaklyConnectedComponents partitions a graph's node ids by the UNDIRECTED
// closure of `depends_on`, keyed by each component's lexicographically first
// id so a failure message names the same representative on every run.
//
// Undirected is the whole point: two lanes that never cite each other are two
// components, and the direction of the edges inside a lane says nothing about
// whether the lanes are independent. Validate has already refused a dangling
// `depends_on`, so every neighbour here is a node the graph contains.
func weaklyConnectedComponents(g *Graph) map[string][]string {
	adjacent := make(map[string][]string, len(g.Nodes))
	for _, n := range g.Nodes {
		for _, dep := range n.DependsOn {
			adjacent[n.ID] = append(adjacent[n.ID], dep)
			adjacent[dep] = append(adjacent[dep], n.ID)
		}
	}
	seen := make(map[string]bool, len(g.Nodes))
	components := make(map[string][]string)
	for _, n := range g.Nodes {
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		members := []string{}
		for queue := []string{n.ID}; len(queue) > 0; {
			id := queue[0]
			queue = queue[1:]
			members = append(members, id)
			for _, next := range adjacent[id] {
				if !seen[next] {
					seen[next] = true
					queue = append(queue, next)
				}
			}
		}
		sort.Strings(members)
		components[members[0]] = members
	}
	return components
}

// TestIndependentLanesFailIndependently pins rule 5 of the batch idiom
// (graphs/backlog-batch.yaml, header): a graph whose nodes fall into two or
// more independent components is a BATCH, and a batch declares
// `on_fail: continue`. Under the default halt policy the first failure in one
// lane cancels the shared context, so the other lanes' unrelated work — work
// with no dependency edge to the failure, often already most of the way to its
// own PR — is discarded for a reason that has nothing to do with it.
//
// The components are computed from `depends_on` on the RESOLVED graph, which
// is the only place they are visible: lane A of `backlog-batch` is one authored
// node that splices into four, so a component count taken over the file's
// `nodes:` list would read 2 where the run has 8 nodes in two lanes.
//
// Measured over the eight shipped templates when this test was written: exactly
// one has more than one component (`backlog-batch`, 8 nodes, 2 lanes), and it
// declares `on_fail: continue` at :84. Every other template is a single chain
// or fan, where the rule says nothing at all.
//
// Two limits, both deliberate. First, this is a test over graphs/ rather than a
// `lint` sweep, for the reason C of the survey memo gives: a new sweep owes a
// measured noise rate, and the corpus that could measure one does not exist —
// n=1 across everything this repo ships. A false positive here is a CI failure
// the rule's own author fixes; the same predicate shipped as a warning would
// reach a user whose fail-fast batch is deliberate. Which is the second limit:
// a multi-component graph that WANTS the first failure to stop everything is a
// real shape (a batch whose lanes are only nominally independent), and so is
// leaving the choice to `--continue-on-fail` at run time, which ORs with the
// graph's value (graph.go, ContinuesOnFail). Neither is available to a graph
// this repo ships without saying so here first.
func TestIndependentLanesFailIndependently(t *testing.T) {
	batches := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		components := weaklyConnectedComponents(loaded.Graph)
		if len(components) < 2 {
			continue
		}
		batches++
		if loaded.Graph.ContinuesOnFail() {
			continue
		}
		lanes := make([]string, 0, len(components))
		for representative := range components {
			lanes = append(lanes, representative)
		}
		sort.Strings(lanes)
		t.Errorf("%s has %d independent lanes (%v) but declares on_fail: %s — one lane's failure cancels the shared context and discards the others' unrelated work; declare on_fail: continue, or add the dependency edge that makes the lanes genuinely one pipeline",
			name, len(components), lanes, loaded.Graph.OnFail)
	}
	if batches == 0 {
		t.Error("no shipped graph has independent lanes any more — this test now asserts nothing, and the multi-lane batch idiom rule 5 exists for is demonstrated nowhere in graphs/")
	}
}

// coldSafeGateFragment is the fragment that states the cold-safe wording once,
// upstream, for every gate that resumes a session and retries.
const coldSafeGateFragment = "e2e-verify"

// TestASessionGateCitesTheColdSafeFragment pins rule 3 of the batch idiom's
// mechanical half. A node that resumes its session-parent AND declares `retry`
// starts COLD on the retried attempt — the resume is spent, the second attempt
// gets a fresh session with none of the parent's context — and `LintSessions`
// already warns about exactly that shape (internal/handoff/session_lint.go).
// The warning is advisory and stays so: the shape is legitimate, and what makes
// it legitimate is a prompt written to survive the cold attempt.
//
// Whether a given prompt survives it is a prose judgment with no predicate. But
// this repo does not rely on prose for it: the wording exists ONCE, in
// `e2e-verify`'s prompt ("Continue the work — or, on a retried attempt, start
// from the branch's committed state"), and every shipped gate reaches it by
// citing that fragment rather than by restating it. THAT is checkable, and it
// is what this test checks — a shipped gate with this shape must have spliced
// `e2e-verify`, so the sentence cannot be lost by a node that was written out
// by hand and drifted.
//
// The false positive is named so the name of the test does not over-promise: a
// gate whose author writes an honest cold-safe prompt by hand fails here while
// being perfectly correct. That is the reason this is a test over graphs/ and
// not a lint sweep — a user's hand-written gate is their own reviewed artifact,
// and this rule would warn at it for a habit that belongs to this repo. Here
// the cost is a CI failure and a decision: cite the fragment, or come back and
// widen this test with the reason the hand-written wording is better.
func TestASessionGateCitesTheColdSafeFragment(t *testing.T) {
	gates := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		// Single-node resolutions only: a multi-node resolution's NodeID names
		// the USING node, which no longer exists after the splice, and its
		// spliced children carry resolutions of their own one Depth deeper.
		fragmentOf := make(map[string]string, len(loaded.Resolutions))
		for _, res := range loaded.Resolutions {
			if len(res.Spliced) == 0 {
				fragmentOf[res.NodeID] = res.Fragment
			}
		}
		for _, n := range loaded.Graph.Nodes {
			if n.Handoff != HandoffSession || n.Retry == nil || n.Retry.Max <= 0 {
				continue
			}
			gates++
			if fragmentOf[n.ID] != coldSafeGateFragment {
				t.Errorf("%s: node %q resumes a session and retries — so a retried attempt starts cold — but it did not splice %s (it spliced %q); the wording that survives a cold attempt lives in that fragment and nowhere else, so a gate written out by hand can lose it silently",
					name, n.ID, coldSafeGateFragment, fragmentOf[n.ID])
			}
		}
	}
	if gates == 0 {
		t.Errorf("no shipped graph declares a session gate with retry any more — this test now asserts nothing, and %s's cold-safe wording has no adopter in graphs/", coldSafeGateFragment)
	}
}

// TestAWorktreeGraphLeavesNoNodeOutsideALane pins the one mechanical fragment
// of rule 1 ("lanes must not share files") that survives measurement.
//
// The rule itself is prose and stays prose: which files a lane owns lives in
// the `--input` values a run supplies, not in the graph, so `lint` — which
// takes a graph path and nothing else — cannot see the text it would have to
// judge. Measured before this test was written, in
// docs/measurements/0034-lane-file-ownership-predicate.md: the lexical form of
// the predicate produced 1 hit across a 45-graph corpus, and hand-checking it
// made it 1 noise (both lanes CITE CONTRIBUTING.md as the address of the commit
// trailer convention; neither edits it). Verdict there: DO-NOT-SHIP.
//
// What is left reads no paths at all. A node with no `worktree:` in a graph
// where some node HAS one runs in the user's own working tree
// (internal/graph/graph.go, Node.Worktree), which means it shares files with
// every lane by construction — the one instance of "lanes share files" the
// schema can actually decide. The false positive is real and named in the memo:
// a coordinating node that deliberately runs outside the lanes and touches only
// files no lane owns — a final report, say. Today no shipped graph has one, and
// the day one does, this test is where the decision gets written down.
func TestAWorktreeGraphLeavesNoNodeOutsideALane(t *testing.T) {
	laned := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		declared := false
		for _, n := range loaded.Graph.Nodes {
			if n.Worktree != "" {
				declared = true
				break
			}
		}
		if !declared {
			continue
		}
		laned++
		for _, n := range loaded.Graph.Nodes {
			if n.Worktree == "" {
				t.Errorf("%s: node %q declares no worktree: in a graph whose other nodes do — it runs in the user's own tree, so it shares files with every lane at once, which is the one form of rule 1's collision the schema can see; give it a lane, or record here why a node outside every lane is right",
					name, n.ID)
			}
		}
	}
	if laned == 0 {
		t.Error("no shipped graph declares worktree: any more — this test now asserts nothing, and the multi-lane idiom rule 1 is written for has no adopter in graphs/")
	}
}

// qualifierClause is the one unbroken line every shipped prefix verdict carries
// (DESIGN.md, "Verdict patterns"), written on one line precisely so that
// grepping for it is a sweep that cannot silently miss a node.
const qualifierClause = "Anything you need to qualify"

// TestQualifierClauseSweepMatchesDESIGN pins the two numbers DESIGN.md quotes
// for that sweep. They were correct when written and held by nothing: adding a
// prefix-verdict node, or a graph citing one more fragment, moves them, and
// prose that quietly stops being true is worse than prose that was never there
// — the sweep is offered to readers as something they can run and check.
//
// The two counts are different claims, which is why both are here:
//
//   - DECLARATIONS is what the documented grep returns — how many times the
//     clause is WRITTEN across graphs/ and graphs/fragments/.
//   - NODES is how many runtime nodes end up carrying it, which is larger
//     because a fragment states it once for every node that cites the
//     fragment. That gap is the point DESIGN.md is making, so a change that
//     closes it (fragments abandoned, say) should fail here and be re-argued.
func TestQualifierClauseSweepMatchesDESIGN(t *testing.T) {
	wantDeclarations, wantNodes := designQualifierCounts(t)

	declarations := 0
	for _, dir := range []string{
		filepath.Join("..", "..", "graphs"),
		filepath.Join("..", "..", "graphs", "fragments"),
	} {
		files, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
		if err != nil {
			t.Fatalf("glob %s: %v", dir, err)
		}
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatalf("read %s: %v", file, err)
			}
			declarations += strings.Count(string(data), qualifierClause)
		}
	}
	if declarations != wantDeclarations {
		t.Errorf("the qualifier-clause sweep counts %d declarations, DESIGN.md says %d — update DESIGN.md's \"Verdict patterns\" section along with the graphs", declarations, wantDeclarations)
	}

	nodes := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		for _, n := range loaded.Graph.Nodes {
			if strings.Contains(n.Prompt, qualifierClause) {
				nodes++
			}
		}
	}
	if nodes != wantNodes {
		t.Errorf("the clause reaches %d runtime nodes, DESIGN.md says %d — update DESIGN.md's \"Verdict patterns\" section along with the graphs", nodes, wantNodes)
	}
}

// designQualifierCounts reads the two numbers out of DESIGN.md's "Verdict
// patterns" passage instead of restating them as constants.
//
// The test above used to carry `const wantDeclarations, wantNodes = 25, 33`,
// and its name has always claimed a match against DESIGN.md that the body never
// checked: it opened `graphs/` and nothing else. So it caught exactly one of the
// drift directions — graphs move, DESIGN.md goes stale — and was silent on the
// other three. Editing DESIGN.md's sentence to any pair of numbers passed;
// deleting the passage outright passed.
//
// Reading the numerals OUT of the prose closes all four, and the shape is
// borrowed from TestFenceCallSiteCountMatchesTheCode, which is the only other
// test here that reads a number out of a document rather than beside it.
//
// The match must be unique. A passage duplicated by a careless edit would
// otherwise let this test pin whichever copy came first while a reader met the
// other.
func designQualifierCounts(t *testing.T) (declarations, nodes int) {
	t.Helper()

	body, err := os.ReadFile(filepath.Join("..", "..", "DESIGN.md"))
	if err != nil {
		t.Fatalf("read DESIGN.md: %v", err)
	}

	sentence := regexp.MustCompile(`sweep counts \*\*(\d+)\s+declarations, covering (\d+) runtime nodes\*\*`)
	matches := sentence.FindAllStringSubmatch(string(body), -1)
	if len(matches) != 1 {
		t.Fatalf("DESIGN.md's \"Verdict patterns\" passage matched %d times, want exactly 1 — the sentence this test pins has been reworded or deleted, so nothing states the sweep's size to a reader", len(matches))
	}

	if declarations, err = strconv.Atoi(matches[0][1]); err != nil {
		t.Fatalf("declaration count %q in DESIGN.md is not a number: %v", matches[0][1], err)
	}
	if nodes, err = strconv.Atoi(matches[0][2]); err != nil {
		t.Fatalf("node count %q in DESIGN.md is not a number: %v", matches[0][2], err)
	}
	return declarations, nodes
}

// TestLocalrunStressBudgetMatchesItsTimeout holds together the two halves of
// `adr-driven-dev`'s `localrun` that a graph cannot hold together itself.
//
// The node asks for a stress run and, since ADR 0024, does NOT hand it a fixed
// repetition count: a count belongs to a repository, and the shipped `-count=300`
// was one this repository could not finish. Measured on it: 300 repetitions of
// `cmd/oh-my-graph` under `-race` would take ~72 minutes against a 20-minute
// node, and the pipeline halted there with the implementation already committed.
// What the node gets instead is a BUDGET it derives the count from — and a
// budget is only derivable if the node can see the number it is derived from,
// which means the prompt quotes the timeout. Two numbers in two places is a
// drift waiting to happen, and drift here is silent: the node would size its
// stress against a bound that is no longer its own and be killed mid-run,
// producing no verdict at all.
//
// The `-timeout` clause is pinned separately and is not a nicety. `go test`
// kills a package after 10 minutes by DEFAULT and reports it as FAIL, so a
// stress run that DOES fit the node's budget still reports a failure that never
// happened — measured too: `-count=40 ./cmd/oh-my-graph` "failed" at 601s, and
// `localrun`'s FAIL halts the whole pipeline. So the worked literal is checked
// as a duration inside a window with a wall on each side, not as the substring
// "-timeout": the first spelling of this clause showed `-timeout 25m` against a
// 20-minute node, a number outside the node's whole life, and a literal is
// exactly what a model copies — copying one is how `-count=300` shipped.
func TestLocalrunStressBudgetMatchesItsTimeout(t *testing.T) {
	loaded, err := LoadFile(filepath.Join("..", "..", "graphs", "adr-driven-dev.yaml"))
	if err != nil {
		t.Fatalf("load adr-driven-dev: %v", err)
	}
	node, ok := loaded.Graph.byID["localrun"]
	if !ok {
		t.Fatal("adr-driven-dev has no localrun node")
	}

	// Declared, not inherited: TimeoutDuration() is zero for a node that leaves
	// the runner's default in place, and a prompt cannot quote a number the
	// graph never states.
	bound := node.TimeoutDuration()
	if bound == 0 {
		t.Fatal("localrun declares no timeout: — its prompt derives a stress budget from a bound the graph does not state, so the two cannot be checked against each other")
	}
	stated := fmt.Sprintf("killed at %d minutes", int(bound.Minutes()))
	if !strings.Contains(node.Prompt, stated) {
		t.Errorf("localrun's timeout is %s but its prompt never says %q — the node sizes its stress run against the wrong bound and is killed mid-run, which produces no verdict at all", bound, stated)
	}

	// A fixed count is the defect, not the spelling of one: any literal
	// `-count=<n>` handed down as the instruction is a repository's number in a
	// template. The two counts that survive are inside the worked example
	// (`-count=1` to measure, `-count=40` as the measured illustration), so the
	// one that must never come back is the one that was shipped.
	if strings.Contains(node.Prompt, "-count=300") {
		t.Error("localrun hands down `-count=300` again — 300 repetitions of cmd/oh-my-graph take ~72 minutes under -race, three times this node's whole budget")
	}
	if !strings.Contains(node.Prompt, "REPORT") {
		t.Error("localrun's stress instruction never mentions \"REPORT\" — a verdict that does not name what was stressed cannot be told from one that stressed nothing")
	}

	// The worked `-timeout` literal is checked as a DURATION, not as the
	// substring "-timeout": a literal is what a model copies, and the count that
	// prompted this test was shipped by being copied. It has to sit strictly
	// inside a window with a wall on each side. Below the stress budget, `go
	// test`'s own 10-minute killer fires during a run the node explicitly
	// budgeted for, printing the FAIL that never happened this clause exists to
	// prevent. At or above the node's bound the guard can never fire at all: the
	// NODE kills the wedged run first, and a node killed by its own timeout
	// produces no verdict — the failure step 1 is written to avoid.
	// Read against a whitespace-collapsed copy: the prompt is a literal YAML
	// block, so a phrase this test looks for is broken by whatever newline the
	// hard wrap happens to fall on.
	flowed := strings.Join(strings.Fields(node.Prompt), " ")
	stress := bound / 2 // step 1: "Spend at most half of that on stress"
	if !strings.Contains(flowed, "at most half") {
		t.Errorf("localrun no longer budgets stress at \"at most half\" of %s — the window this test checks the -timeout literal against is derived from that phrase, so the two must move together", bound)
	}
	m := regexp.MustCompile(`-timeout ([0-9]+(?:\.[0-9]+)?[a-z]+)`).FindStringSubmatch(flowed)
	if m == nil {
		t.Fatal("localrun's stress instruction shows no `-timeout <duration>` literal — `go test` kills a package at 10 minutes by default and calls it FAIL, so a long stress run reports a failure that never happened, and localrun's FAIL halts the pipeline")
	}
	shown, err := time.ParseDuration(m[1])
	if err != nil {
		t.Fatalf("localrun's worked `-timeout %s` is not a duration go test would accept: %v", m[1], err)
	}
	if shown <= stress {
		t.Errorf("localrun works `-timeout %s` but budgets %s of stress — go test would kill a run the node itself budgeted for and print a FAIL that never happened, which halts the pipeline", shown, stress)
	}
	if shown >= bound {
		t.Errorf("localrun works `-timeout %s`, outside its own %s life — the node kills the wedged run first, so the guard can never fire and the run is discarded with NO verdict at all", shown, bound)
	}
}

// TestE2EVerifyStressBudgetQuotesTheNodeTimeout pins e2e-verify's stress
// budget to the node's own bound on every shipped node that splices it (#292).
// The fragment's gate is asked to stress concurrency diffs, and with no bound
// in sight a node picked `go test -race -count=300` on its own, ran into go
// test's 10-minute killer, re-ran in chunks and was killed at its 20m node
// timeout with no verdict. So the prompt budgets stress against the bound —
// and quotes it as {{ self.timeout }}, the node's EFFECTIVE per-attempt
// timeout, rather than a literal: a literal went stale the moment a using node
// overrode `timeout:`. This test reads the RESOLVED node, so a graph that
// overrides the prompt is held to the same contract: the token is quoted, no
// minute count of its own is stated, no worked -timeout is hard-coded, and no
// fixed stress count is handed down in the checks a graph splices in.
func TestE2EVerifyStressBudgetQuotesTheNodeTimeout(t *testing.T) {
	selfTimeout := regexp.MustCompile(`\{\{\s*self\.timeout\s*\}\}`)
	// A minute count stated in prose ("20 minutes") or as a Go duration
	// ("20m", "12m", "1h30m"). go test's own "10 minutes BY DEFAULT" is the
	// one allowed: it is go test's default, not this node's bound.
	literalBound := regexp.MustCompile(`\b[0-9]+(?:\.[0-9]+)?\s*minutes?\b|\b(?:[0-9]+h)?[0-9]+m(?:[0-9]+s)?\b`)
	gates := 0
	for _, name := range shippedTemplateNames(t) {
		loaded, err := LoadFile(filepath.Join("..", "..", "graphs", name))
		if err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
		// Single-node resolutions only, as in
		// TestASessionGateCitesTheColdSafeFragment.
		fragmentOf := make(map[string]string, len(loaded.Resolutions))
		for _, res := range loaded.Resolutions {
			if len(res.Spliced) == 0 {
				fragmentOf[res.NodeID] = res.Fragment
			}
		}
		for _, n := range loaded.Graph.Nodes {
			if fragmentOf[n.ID] != coldSafeGateFragment {
				continue
			}
			gates++
			flowed := strings.Join(strings.Fields(n.Prompt), " ")
			if got := len(selfTimeout.FindAllString(flowed, -1)); got < 2 {
				t.Errorf("%s: %q quotes {{ self.timeout }} %d time(s) — the stress budget (step 1) and the -timeout ceiling (step 3) must both name the node's own bound:\n%s", name, n.ID, got, flowed)
			}
			if !strings.Contains(flowed, "at most half") {
				t.Errorf("%s: %q no longer budgets stress at \"at most half\" of its timeout — the -timeout window is derived from that phrase", name, n.ID)
			}
			if !strings.Contains(flowed, "-count=<n> -timeout <duration>") {
				t.Errorf("%s: %q shows no `-count=<n> -timeout <duration>` stress command — go test kills a package at 10 minutes by default and calls it FAIL", name, n.ID)
			}
			goDefault := strings.ReplaceAll(flowed, "after 10 minutes BY DEFAULT", "")
			if lit := literalBound.FindString(goDefault); lit != "" {
				t.Errorf("%s: %q states the literal bound %q — it is true for one timeout only; quote {{ self.timeout }} instead:\n%s", name, n.ID, lit, flowed)
			}
			// Any numeric count but `-count=1`, the timing run step 2 asks for.
			for _, c := range regexp.MustCompile(`-count[= ]([0-9]+)`).FindAllStringSubmatch(flowed, -1) {
				if c[1] != "1" {
					t.Errorf("%s: %q hands down a fixed stress count — a count belongs to a repository, and `-count=300` is how this node was killed; derive it from the budget instead:\n%s", name, n.ID, flowed)
					break
				}
			}
		}
	}
	if gates == 0 {
		t.Errorf("no shipped graph splices %s any more — this test now asserts nothing", coldSafeGateFragment)
	}
}

// TestE2EVerifyFragmentDeclaresItsTimeout pins the bound e2e-verify itself
// declares (#292). The prompt no longer states it — it quotes
// {{ self.timeout }} — and a using node may override `timeout:` alone, so this
// is read off the fragment file, not off every resolved node. Dropping the key
// would silently fall back to the runner's default; changing it changes the
// stress budget of every graph that splices the gate without overriding it.
func TestE2EVerifyFragmentDeclaresItsTimeout(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "graphs", "fragments", coldSafeGateFragment+".yaml"))
	if err != nil {
		t.Fatalf("read the %s fragment: %v", coldSafeGateFragment, err)
	}
	var frag struct {
		Node struct {
			Timeout string `yaml:"timeout"`
		} `yaml:"node"`
	}
	if err := yaml.Unmarshal(data, &frag); err != nil {
		t.Fatalf("parse the %s fragment: %v", coldSafeGateFragment, err)
	}
	if frag.Node.Timeout != "20m" {
		t.Errorf("the %s fragment declares `timeout: %s`, want `timeout: 20m` — the bound its stress budget is sized against must be declared, not inherited", coldSafeGateFragment, frag.Node.Timeout)
	}
}

// anyTemplateCitesAFragment reports whether any unpacked template resolved at
// least one `use:`, which is what makes the payload's fragments/ directory
// load-bearing.
func anyTemplateCitesAFragment(t *testing.T, root string, names []string) bool {
	t.Helper()
	for _, name := range names {
		loaded, err := LoadFile(filepath.Join(root, name))
		if err == nil && len(loaded.Resolutions) > 0 {
			return true
		}
	}
	return false
}
