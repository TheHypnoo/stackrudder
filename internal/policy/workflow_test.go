package policy_test

import (
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func TestRouteKeepsExplicitWorkerAndReadOnlyHelpers(t *testing.T) {
	r := policy.Workflow{Request: policy.Request{ID: "one", Kind: "bug", Objective: "Fix parser", Controls: replay.Controls{Task: "parser", Snapshot: "v1", Model: "main", Effort: "medium", Safety: "isolated-workspace", Checks: "parser tests"}}}
	steps, err := policy.Route(r)
	if err != nil || len(steps) != 1 || steps[0].Role != "worker" || steps[0].Model != "main" || !steps[0].Write {
		t.Fatal(steps, err)
	}
	r.Risk = "high"
	if _, err := policy.Route(r); err == nil {
		t.Fatal("missing reviewer silently accepted")
	}
	r.Reviewer = &policy.Profile{Model: "review", Effort: "high"}
	r.Specialist = &policy.Profile{Model: "scout", Effort: "low"}
	steps, err = policy.Route(r)
	if err != nil || len(steps) != 3 || steps[0].Role != "specialist" || steps[0].Write || steps[0].Model != "scout" || steps[1].Model != "main" || steps[2].Model != "review" || steps[2].Write {
		t.Fatal(steps, err)
	}
	r.Specialist.Effort = ""
	if _, err := policy.Route(r); err == nil {
		t.Fatal("implicit effort accepted")
	}
}

func TestReviewSeparatesWorkerCitationsFromVerdict(t *testing.T) {
	w := policy.Workflow{Request: policy.Request{
		ID: "trace", Kind: "lookup", Objective: "Trace a debit.",
		Controls: replay.Controls{Task: "trace", Snapshot: "v1", Model: "demo", Effort: "low", Safety: "read-only", Checks: "Cite both files."},
	}, Reviewer: &policy.Profile{Model: "demo", Effort: "low"}}
	steps, err := policy.Route(w)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 || !strings.Contains(steps[0].Prompt, w.Controls.Checks) {
		t.Fatal(steps)
	}
	p := steps[1].Prompt
	if !strings.Contains(p, "Worker requirements: "+w.Controls.Checks) || !strings.Contains(p, "pass/none") || !strings.Contains(p, "insufficient_evidence") || !strings.Contains(p, "defect") {
		t.Fatal(p)
	}
}
