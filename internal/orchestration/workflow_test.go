package orchestration_test

import (
	"context"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

type memoryLog struct{ results []orchestration.Result }

func (m *memoryLog) Reserve(ctx context.Context, id string, steps []policy.Step) error { return nil }
func (m *memoryLog) Finish(ctx context.Context, id string, index int, r orchestration.Result) error {
	m.results = append(m.results, r)
	return nil
}

func TestWorkflowPassesEvidenceAndStopsOnMissingOutput(t *testing.T) {
	w := policy.Workflow{Request: policy.Request{ID: "one", Kind: "lookup", Objective: "find", Controls: replay.Controls{Task: "parser", Snapshot: "v1", Model: "main", Effort: "low", Safety: "read-only", Checks: "cite"}}, Specialist: &policy.Profile{Model: "scout", Effort: "low"}, Reviewer: &policy.Profile{Model: "judge", Effort: "medium"}}
	for _, scout := range []string{"", "source:17"} {
		log := &memoryLog{}
		calls := 0
		execute := func(ctx context.Context, s policy.Step) (replay.Measurements, string, error) {
			calls++
			if s.Role == "specialist" {
				return replay.Measurements{}, scout, nil
			}
			if s.Role == "worker" && strings.Contains(s.Prompt, scout) {
				return replay.Measurements{}, "answer", nil
			}
			if s.Role == "reviewer" && strings.Contains(s.Prompt, "answer") {
				return replay.Measurements{}, "FAIL", nil
			}
			t.Fatalf("unexpected step %+v", s)
			return replay.Measurements{}, "", nil
		}
		report, err := orchestration.Run(context.Background(), w, log, execute, nil)
		if scout == "" {
			if err == nil || calls != 1 || len(log.results) != 1 || log.results[0].Status != "missing_evidence" {
				t.Fatal(calls, log, err)
			}
		} else if err == nil || calls != 3 || log.results[2].Status != "rejected" || report.Answer != "answer" {
			t.Fatal(report, err)
		}
	}
}
func (m *memoryLog) Start(ctx context.Context, id string, index int) error { return nil }

type cancellingLog struct {
	memoryLog
	cancel context.CancelFunc
}

func (l *cancellingLog) Finish(ctx context.Context, id string, index int, r orchestration.Result) error {
	if l.cancel != nil {
		l.cancel()
	}
	return l.memoryLog.Finish(ctx, id, index, r)
}

func TestCancellationCannotReturnFinalAnswer(t *testing.T) {
	for _, phase := range []string{"verify", "finish"} {
		t.Run(phase, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w := policy.Workflow{Request: policy.Request{ID: "one", Kind: "lookup", Objective: "find", Controls: replay.Controls{Task: "parser", Snapshot: "v1", Model: "main", Effort: "low", Safety: "read-only", Checks: "cite"}}, Verify: []policy.Check{{Kind: "json_valid", Path: "x.json"}}}
			log := &cancellingLog{}
			if phase == "finish" {
				log.cancel = cancel
			}
			execute := func(context.Context, policy.Step) (replay.Measurements, string, error) {
				return replay.Measurements{}, "answer", nil
			}
			verify := func(context.Context, []policy.Check) bool {
				if phase == "verify" {
					cancel()
				}
				return true
			}
			report, err := orchestration.Run(ctx, w, log, execute, verify)
			if err != context.Canceled || report.Answer != "" {
				t.Fatalf("answer=%q err=%v", report.Answer, err)
			}
			if phase == "verify" && len(log.results) != 0 {
				t.Fatal("committed success after cancellation")
			}
		})
	}
}

func TestAdaptiveHandoffBoundsContextButPreservesAnswer(t *testing.T) {
	w := policy.Workflow{Request: policy.Request{ID: "one", Kind: "feature", Objective: "add batch", Controls: replay.Controls{Task: "batch", Snapshot: "v1", Model: "main", Effort: "low", Safety: "isolated-workspace", Checks: "run tests"}}, Risk: "high", Reviewer: &policy.Profile{Model: "judge", Effort: "medium"}, Adaptive: &policy.Routing{Complexity: "broad", MaxAttempts: 2}}
	answer := "changed ledger.go " + strings.Repeat("á", 3000) + " tail-evidence"
	execute := func(ctx context.Context, s policy.Step) (replay.Measurements, string, error) {
		if s.Role == "worker" {
			return replay.Measurements{}, answer, nil
		}
		if len(s.Prompt) > 5000 || !strings.Contains(s.Prompt, "changed ledger.go") || !strings.Contains(s.Prompt, "tail-evidence") || !strings.Contains(s.Prompt, "omitted") || strings.Contains(s.Prompt, "�") {
			t.Errorf("invalid handoff: %d bytes", len(s.Prompt))
		}
		return replay.Measurements{}, `{"kind":"pass","reason":"none","evidence":"verified"}`, nil
	}
	report, err := orchestration.Run(context.Background(), w, &memoryLog{}, execute, nil)
	if err != nil || report.Answer != answer || len(report.Results) != 2 {
		t.Fatal(err)
	}
}

func TestReviewDiagnosisOnlyPassApproves(t *testing.T) {
	w := policy.Workflow{Request: policy.Request{ID: "one", Kind: "feature", Objective: "add batch", Controls: replay.Controls{Task: "batch", Snapshot: "v1", Model: "main", Effort: "low", Safety: "isolated-workspace", Checks: "run tests"}}, Risk: "high", Reviewer: &policy.Profile{Model: "judge", Effort: "medium"}}
	for _, tc := range []struct{ reply, kind, reason, status string }{
		{`{"kind":"pass","reason":"none","evidence":"verified"}`, "pass", "", "completed"},
		{"PASS", "invalid_format", "", "rejected"},
		{"FAIL", "invalid_format", "", "rejected"},
		{`{"kind":"defect","reason":"regression","evidence":"private-marker"}`, "defect", "regression", "rejected"},
		{`{"kind":"insufficient_evidence","reason":"tests","evidence":"private-marker"}`, "insufficient_evidence", "tests", "rejected"},
		{"", "insufficient_evidence", "empty", "missing_evidence"},
		{"explanation\nPASS", "invalid_format", "", "rejected"},
		{"DEFECT regression: ", "invalid_format", "", "rejected"},
		{"DEFECT private-marker: detail", "invalid_format", "", "rejected"},
		{"INSUFFICIENT tests: x\nPASS", "invalid_format", "", "rejected"},
	} {
		t.Run(tc.reply, func(t *testing.T) {
			log := &memoryLog{}
			execute := func(ctx context.Context, s policy.Step) (replay.Measurements, string, error) {
				if s.Role == "reviewer" {
					return replay.Measurements{}, tc.reply, nil
				}
				return replay.Measurements{}, "implementation", nil
			}
			report, err := orchestration.Run(context.Background(), w, log, execute, nil)
			if (err == nil) != (tc.kind == "pass") || len(log.results) != 2 {
				t.Fatal(report, err)
			}
			result := log.results[1]
			if result.Review == nil || result.Review.Kind != tc.kind || result.Review.Reason != tc.reason || result.Status != tc.status {
				t.Fatal(result, err)
			}
			if err != nil && strings.Contains(err.Error(), "private-marker") {
				t.Fatal("leaked reviewer output")
			}
		})
	}
}

func TestReviewerSeesEvaluatorReceipt(t *testing.T) {
	w := policy.Workflow{Request: policy.Request{ID: "one", Kind: "feature", Objective: "add batch", Controls: replay.Controls{Task: "batch", Snapshot: "v1", Model: "demo", Effort: "low", Safety: "isolated-workspace", Checks: "Run tests"}}, Risk: "high", Reviewer: &policy.Profile{Model: "judge", Effort: "medium"}, Verify: []policy.Check{{Kind: "go_syntax", Path: "ledger.go"}}}
	execute := func(_ context.Context, s policy.Step) (replay.Measurements, string, error) {
		if s.Role == "worker" {
			return replay.Measurements{}, "tests passed according to worker", nil
		}
		if !strings.Contains(s.Prompt, "Evaluator: 1 local syntax check(s) passed") || !strings.Contains(s.Prompt, "Do not run tests") {
			t.Error("missing independent evidence or role separation")
		}
		return replay.Measurements{}, `{"kind":"insufficient_evidence","reason":"tests","evidence":"missing external result"}`, nil
	}
	log := &memoryLog{}
	_, err := orchestration.Run(context.Background(), w, log, execute, func(context.Context, []policy.Check) bool { return true })
	if err == nil || len(log.results) != 2 || log.results[1].Review.Reason != "tests" {
		t.Fatal(log, err)
	}
}
