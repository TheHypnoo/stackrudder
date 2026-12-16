package policy_test

import (
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func adaptive() policy.Workflow {
	return policy.Workflow{
		Request:    policy.Request{ID: "trace", Kind: "lookup", Objective: "Trace retry", Controls: replay.Controls{Task: "trace", Snapshot: "v1", Model: "default", Effort: "medium", Safety: "read-only", Checks: "cite sources"}},
		Specialist: &policy.Profile{Model: "scout", Effort: "low"},
		Reviewer:   &policy.Profile{Model: "judge", Effort: "high"},
		Adaptive:   &policy.Routing{Complexity: "bounded", MaxAttempts: 3, BoundedWorker: &policy.Profile{Model: "light", Effort: "low"}},
	}
}

func TestBoundedUsesOnlyExplicitWorkerPreference(t *testing.T) {
	w := adaptive()
	d, err := policy.Decide(w)
	if err != nil || len(d.Steps) != 1 || d.Steps[0].Role != "worker" || d.Steps[0].Model != "light" || d.Steps[0].Write || len(d.Reasons) == 0 {
		t.Fatal(d, err)
	}
	w.Adaptive = nil
	steps, err := policy.Route(w)
	if err != nil || len(steps) != 3 || steps[1].Model != "default" {
		t.Fatal(steps, err)
	}
}

func TestProtectRequiredReviewBeforeOptionalExploration(t *testing.T) {
	w := adaptive()
	w.Adaptive.ExplorationQuestion = "Where is the retry state recorded?"
	w.Risk = "high"
	w.Adaptive.Complexity = "broad"
	for n := 0; n <= 3; n++ {
		w.Adaptive.MaxAttempts = n
		steps, err := policy.Route(w)
		if n < 2 {
			if err == nil || len(steps) != 0 {
				t.Errorf("%d: unsafe route %+v", n, steps)
			}
			continue
		}
		if err != nil || len(steps) != n || steps[n-1].Role != "reviewer" || steps[n-2].Model != "default" || n == 3 && steps[0].Role != "specialist" {
			t.Fatal(n, steps, err)
		}
	}
	w.Reviewer = nil
	if _, err := policy.Route(w); err == nil {
		t.Fatal("missing mandatory reviewer")
	}
}

func TestReuseOnlyMatchingBoundedEvidence(t *testing.T) {
	w := adaptive()
	w.Adaptive.ExplorationQuestion = "Where is the retry state recorded?"
	w.Adaptive.Complexity = "broad"
	w.Adaptive.Evidence = &policy.Evidence{Task: "trace", Snapshot: "v1", Summary: "ledger.go line 12"}
	d, err := policy.Decide(w)
	if err != nil || len(d.Steps) != 1 || !strings.Contains(d.Steps[0].Prompt, "ledger.go line 12") {
		t.Fatal(d, err)
	}
	for _, e := range []policy.Evidence{
		{Task: "other", Snapshot: "v1", Summary: "bad"},
		{Task: "trace", Snapshot: "v0", Summary: "bad"},
		{Task: "trace", Snapshot: "v1", Summary: "  "},
	} {
		w.Adaptive.Evidence = &e
		steps, err := policy.Route(w)
		if err != nil || len(steps) != 2 || strings.Contains(steps[1].Prompt, "bad") {
			t.Fatal(steps, err)
		}
	}
}

func TestBroadWorkAloneDoesNotJustifyExploration(t *testing.T) {
	w := adaptive()
	w.Adaptive.Complexity = "broad"
	w.Risk = "high"
	d, err := policy.Decide(w)
	if err != nil || len(d.Steps) != 2 || d.Steps[0].Role != "worker" || d.Steps[1].Role != "reviewer" || d.Steps[1].Write {
		t.Fatal(d, err)
	}
}

func TestOnlyOptionalSpecialistUsesLowestDeclaredCost(t *testing.T) {
	w := adaptive()
	w.Risk = "high"
	w.Adaptive.Complexity = "broad"
	w.Adaptive.ExplorationQuestion = "Where is the idempotency key?"
	w.Adaptive.SpecialistOptions = []policy.PricedProfile{
		{Profile: policy.Profile{Model: "expensive", Effort: "medium"}, Cost: 7},
		{Profile: policy.Profile{Model: "cheap", Effort: "low"}, Cost: 2},
		{Profile: policy.Profile{Model: "tie", Effort: "high"}, Cost: 2},
	}
	d, err := policy.Decide(w)
	if err != nil || len(d.Steps) != 3 || d.Steps[0].Model != "cheap" || !strings.Contains(d.Steps[0].Prompt, w.Adaptive.ExplorationQuestion) || d.Steps[1].Model != "default" || d.Steps[2].Model != "judge" {
		t.Fatal(d, err)
	}
	w.Adaptive.SpecialistOptions[0].Cost = 0
	if _, err := policy.Route(w); err == nil {
		t.Fatal("unpriced candidate accepted")
	}
}

func TestReviewerPriceNeverWeakensMinimumEffort(t *testing.T) {
	w := adaptive()
	w.Risk = "high"
	w.Adaptive.MaxAttempts = 2
	w.Adaptive.ReviewerOptions = []policy.PricedProfile{
		{Profile: policy.Profile{Model: "low-effort", Effort: "low"}, Cost: 1},
		{Profile: policy.Profile{Model: "economy", Effort: "high"}, Cost: 2},
		{Profile: *w.Reviewer, Cost: 6},
	}
	steps, err := policy.Route(w)
	if err != nil || len(steps) != 2 || steps[1].Model != "economy" || steps[1].Write || steps[0].Model != "default" {
		t.Fatal(steps, err)
	}
	w.Adaptive.ReviewerOptions[1].Cost = 6
	if d, err := policy.Route(w); err != nil || d[1].Model != "judge" {
		t.Fatal(d, err)
	}
	w.Adaptive.ReviewerOptions = w.Adaptive.ReviewerOptions[:2]
	if _, err := policy.Route(w); err == nil {
		t.Fatal("missing reviewer price accepted")
	}
	w.Reviewer = nil
	if _, err := policy.Route(w); err == nil {
		t.Fatal("implicit mandatory reviewer")
	}
}
