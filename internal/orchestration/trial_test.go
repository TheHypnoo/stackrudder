package orchestration_test

import (
	"os"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func TestTrialFeedsComparisonWithoutInventingModelEvidence(t *testing.T) {
	c := replay.Controls{Task: "lookup", Snapshot: "v1", Model: "small", Effort: "low", Safety: "read-only", Checks: "locate"}
	s, err := orchestration.Prepare(policy.Request{Controls: c, Kind: "lookup", ID: "one", Objective: "Find coverage."}, codex.Terminal{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("../../examples/terminal/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	candidate, err := s.Collect(f)
	if err != nil {
		t.Fatal(err)
	}
	events := []replay.Event{{Kind: "launch", ID: "one"}, {Kind: "response", ID: "one", Model: "small"}}
	report, err := replay.Compare([]replay.Trial{{Client: "native", Controls: c, Events: events}, {Client: "gentle_ai", Controls: c, Events: events}, candidate})
	if err != nil {
		t.Fatal(err)
	}
	m := report.Measurements["stackrudder"]
	if report.ModelEvidenceComplete || report.Reports["stackrudder"].Unresolved != 1 || m.TotalTokens == nil || *m.TotalTokens != 150 || m.Quality != "unknown" {
		t.Fatalf("unexpected report: %+v", report)
	}
}
