package policy_test

import (
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
	"strings"
	"testing"
)

func TestExplicitTaskPolicy(t *testing.T) {
	r := policy.Request{ID: "a", Objective: "Find the parser.", Kind: "lookup", Controls: replay.Controls{Task: "parser", Snapshot: "v1", Model: "small", Effort: "low", Safety: "read-only", Checks: "locate"}}
	for _, kind := range []string{"lookup", "bug", "feature"} {
		r.Kind = kind
		if kind != "lookup" {
			r.Controls.Safety = "isolated-workspace"
		}
		p, err := policy.Resolve(r)
		if err != nil || p.Model != "small" || p.Effort != "low" || !strings.Contains(p.Prompt, r.Objective) || !strings.Contains(p.Prompt, "locate") || !strings.Contains(p.Prompt, map[string]string{"lookup": "Do not edit", "bug": "Reproduce", "feature": "Implement"}[kind]) {
			t.Fatalf("%s: %+v %v", kind, p, err)
		}
	}
	r.Kind = "lookup"
	if _, err := policy.Resolve(r); err == nil {
		t.Fatal("lookup accepted write scope")
	}
	r.Controls.Safety = "read-only"
	r.Controls.Model = ""
	if _, err := policy.Resolve(r); err == nil {
		t.Fatal("implicit model")
	}
}
