package coordinator

import (
	"context"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"github.com/jitokim/oh-my-graph/graphs"
	"github.com/jitokim/oh-my-graph/internal/graph"
	"github.com/jitokim/oh-my-graph/internal/runner"
	"gopkg.in/yaml.v3"
)

// unpinnedVerdictSpec is #470's shape: a check node whose prompt asks for PASS
// or FAIL and whose success_check reads nothing, so a FAIL reply exits 0 and
// the engine records a pass.
const unpinnedVerdictSpec = `{"name":"fix-and-check","version":"1","nodes":[` +
	`{"id":"implement","prompt":"fix the bug","allowed_tools":["Read","Edit"]},` +
	`{"id":"check","depends_on":["implement"],"prompt":"Run go vet. Reply exactly PASS when it is clean, FAIL otherwise.","allowed_tools":["Bash(go *)"],` +
	`"success_check":{"exit_zero":true}}]}`

// pinnedVerdictSpec is the same plan with the whole-reply pin the planner
// prompt hands out.
var pinnedVerdictSpec = `{"name":"fix-and-check","version":"1","nodes":[` +
	`{"id":"implement","prompt":"fix the bug","allowed_tools":["Read","Edit"]},` +
	`{"id":"check","depends_on":["implement"],"prompt":"Run go vet. Reply exactly PASS when it is clean, FAIL otherwise.","allowed_tools":["Bash(go *)"],` +
	`"success_check":{"exit_zero":true,"result_matches":` + strconv.Quote(plannedVerdictPattern) + `}}]}`

const wantVerdictPinRefusal = `planned node "check" asks for PASS or FAIL with no result_matches; give it "exit_zero": true and the whole-reply pin, or the prefix verdict if it keeps a report`

// verdictPinRefusals parses reply the way attemptPlan does and returns every
// refusal validatePlannedNodes makes.
func verdictPinRefusals(t *testing.T, reply string) []string {
	t.Helper()
	g, err := graph.ParsePlannerReply([]byte(reply))
	if err != nil {
		t.Fatalf("reply does not parse: %v", err)
	}
	return planIssueReasons(validatePlannedNodes(g, reply, nil))
}

// #470: the unpinned check node is refused in so many words, and the refusal
// stays inside the per-node length band the repair budget is sized on.
func TestPlannedNodeVerdictPin_RefusesPassFailPromptWithNoResultMatches(t *testing.T) {
	refusals := verdictPinRefusals(t, unpinnedVerdictSpec)
	if len(refusals) != 1 || refusals[0] != wantVerdictPinRefusal {
		t.Fatalf("refusals = %q, want exactly %q", refusals, wantVerdictPinRefusal)
	}
	if n := len(wantVerdictPinRefusal); n < 83 || n > 172 {
		t.Errorf("refusal is %d bytes, outside the 83–172 per-node band maxIssuesInPrompt is sized on", n)
	}
	// A missing success_check counts as no result_matches.
	bare := strings.Replace(unpinnedVerdictSpec, `,"success_check":{"exit_zero":true}`, "", 1)
	if refusals := verdictPinRefusals(t, bare); len(refusals) != 1 || refusals[0] != wantVerdictPinRefusal {
		t.Errorf("a node with no success_check: refusals = %q, want %q", refusals, wantVerdictPinRefusal)
	}
}

// The refusal goes back to the planner through the single existing repair,
// and a corrected reply that adds the pin is the plan that comes back.
func TestPlan_RepairsAnUnpinnedVerdictNode(t *testing.T) {
	fake, repairPrompt := newRepairFake(
		runner.NodeOutcome{Result: unpinnedVerdictSpec, TotalCostUSD: 0.02},
		runner.NodeOutcome{Result: pinnedVerdictSpec, TotalCostUSD: 0.03},
	)
	plan, err := New(fake).Plan(context.Background(), "fix the bug and check it", []string{"repo"})
	if err != nil {
		t.Fatalf("the pinned repair must be accepted, got: %v", err)
	}
	if !strings.Contains(repairPrompt.Prompt, wantVerdictPinRefusal) {
		t.Error("the repair prompt does not quote the verdict-pin refusal")
	}
	if plan.Repaired == nil || len(plan.Repaired.Issues) != 1 || plan.Repaired.Issues[0] != wantVerdictPinRefusal {
		t.Errorf("Repaired = %+v, want the verdict-pin refusal handed back", plan.Repaired)
	}
	if got := plan.Graph.Nodes[1].SuccessCheck.ResultMatches; got != plannedVerdictPattern {
		t.Errorf("planned check node's result_matches = %q, want the corrected reply's pin", got)
	}
}

func TestPlannedNodeVerdictPin_AcceptsWhatItShouldNotRefuse(t *testing.T) {
	for name, reply := range map[string]string{
		"pinned check node": pinnedVerdictSpec,
		"report node with no tokens and no success_check": `{"name":"report","nodes":[` +
			`{"id":"report","prompt":"Read the README and summarise what the project does.","allowed_tools":["Read"]}]}`,
		"PASS alone": `{"name":"one","nodes":[` +
			`{"id":"check","prompt":"Reply PASS when you are done.","allowed_tools":["Read"]}]}`,
		"FAIL alone": `{"name":"one","nodes":[` +
			`{"id":"check","prompt":"Say FAIL if the file is missing, then describe it.","allowed_tools":["Read"]}]}`,
		"tokens not whole uppercase words": `{"name":"one","nodes":[` +
			`{"id":"check","prompt":"Tests that pass or fail; note PASSED and FAILURE counts.","allowed_tools":["Read"]}]}`,
	} {
		if refusals := verdictPinRefusals(t, reply); len(refusals) != 0 {
			t.Errorf("%s: refused %q, want accepted", name, refusals)
		}
	}
}

// A node citing reuse: is judged here with no prompt of its own, and after
// the splice on the shape's prompt (checkSplicedNodes, and admission before
// it). Every shipped shape must survive that, or the rule has taken a shape
// off the menu.
func TestPlannedNodeVerdictPin_AcceptsEveryShippedShape(t *testing.T) {
	if refusals := reuseRefusals(t, citingReply(`"reuse":"read-and-report","bind":{"target":"README.md","question":"PASS or FAIL?"}`), testMenu); len(refusals) != 0 {
		t.Fatalf("a citation was refused: %q", refusals)
	}
	names, err := fs.Glob(graphs.FS, "fragments/*.yaml")
	if err != nil || len(names) == 0 {
		t.Fatalf("no shipped fragments found: %v", err)
	}
	for _, file := range names {
		data, err := graphs.FS.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		// The bodies are decoded raw rather than through InspectFragmentData,
		// which leaves Nodes empty for a shape whose slots land outside a
		// prompt — most of the shapes that ask for PASS or FAIL — and only the
		// fields the rule reads are decoded, since a slot may fill a list.
		type verdictFields struct {
			ID           string             `yaml:"id"`
			Prompt       string             `yaml:"prompt"`
			SuccessCheck graph.SuccessCheck `yaml:"success_check"`
		}
		var body struct {
			Node  *verdictFields  `yaml:"node"`
			Nodes []verdictFields `yaml:"nodes"`
		}
		if err := yaml.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		if body.Node != nil {
			body.Nodes = append(body.Nodes, *body.Node)
		}
		if len(body.Nodes) == 0 {
			t.Fatalf("%s: no node bodies decoded", file)
		}
		for _, node := range body.Nodes {
			planned := graph.Node{ID: node.ID, Prompt: node.Prompt, SuccessCheck: node.SuccessCheck}
			if refusal := validatePlannedNodeVerdictPin(planned); refusal != nil {
				t.Errorf("%s: shipped node refused: %s", file, refusal.Reason)
			}
		}
	}
}
