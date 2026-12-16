package policy_test

import (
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
