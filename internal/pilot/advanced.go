package pilot

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/adapters/claude"
	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

type Invocation struct {
	Role  string `json:"role"`
	Write bool   `json:"write"`
	orchestration.Invocation
}
type MatrixPlan struct {
	HandoffLimit int             `json:"handoff_limit_bytes,omitempty"`
	Controls     replay.Controls `json:"controls"`
	MaxAttempts  int             `json:"max_attempts"`
	Reasons      []string        `json:"reasons,omitempty"`
	Steps        []Invocation    `json:"steps"`
}

const adaptiveLimit = 3

func advanced(task, client, model, effort, provider, mode string) (MatrixPlan, map[string]string, error) {
	var plan MatrixPlan
	if provider != "codex" && provider != "claude" || mode != "direct" && mode != "orchestrated" {
		return plan, nil, fmt.Errorf("expected codex|claude and direct|orchestrated")
	}
	r := policy.Request{ID: task + "-" + client, Controls: replay.Controls{Task: task, Model: model, Effort: effort, Safety: "isolated-workspace", Checks: "Keep tests and module unchanged. Run all Go tests; preserve existing behavior."}}
	complexity, risk := "bounded", "normal"
	src, tests := ledger, ledgerTests
	switch task {
	case "trace":
		r.Kind = "lookup"
		r.Objective = "Trace a retried debit from Apply to balance mutation. Explain which checks run and whether retries consume funds."
		r.Controls.Safety = "read-only"
		r.Controls.Checks = "Cite each file, function and relevant lines. Explain duplicate IDs and insufficient funds. Do not edit."
	case "retry":
		r.Kind = "bug"
		r.Objective = "Fix failed debits poisoning subsequent retries. Keep successful duplicate IDs idempotent and avoid mutating state on any failure."
		src = strings.Replace(src, "if !canDebit", "l.seen[id] = true\n\tif !canDebit", 1)
		tests += retryTests
	case "batch":
		// Planning assumption: validating a multi-item transaction spans
		// balance, duplicate tracking and rollback, unlike a single retry.
		complexity, risk = "broad", "high"
		r.Kind = "feature"
		r.Objective = "Add ApplyBatch([]Debit) bool. Apply in order with the same validation and deduplication as Apply. Roll back both balance and IDs if any new debit fails. Empty batches succeed."
		tests += batchTests
	default:
		return plan, nil, fmt.Errorf("unknown advanced task")
	}
	files := map[string]string{"go.mod": module, "ledger.go": src, "rules.go": rules, "ledger_test.go": tests}
	snapshot, _ := json.Marshal(files)
	r.Controls.Snapshot = fmt.Sprintf("sha256:%x", sha256.Sum256(snapshot))
	w := policy.Workflow{Request: r}
	plan.MaxAttempts = 1
	plan.Controls = r.Controls
	plan.Controls.Provider, plan.Controls.Mode = provider, mode
	if mode == "orchestrated" {
		plan.Controls.Mode = "adaptive-v5"
		plan.HandoffLimit = orchestration.HandoffLimit
		plan.MaxAttempts = adaptiveLimit
		if client == "stackrudder" {
			profile := policy.Profile{Model: model, Effort: effort}
			w.Adaptive = &policy.Routing{Complexity: complexity, MaxAttempts: plan.MaxAttempts}
			w.Risk, w.Specialist, w.Reviewer = risk, &profile, &profile
		}
	}
	decision, err := policy.Decide(w)
	if err != nil {
		return plan, nil, err
	}
	plan.Reasons = decision.Reasons
	for _, s := range decision.Steps {
		p := policy.Plan{Model: s.Model, Effort: s.Effort, Prompt: s.Prompt}
		if client != "stackrudder" {
			p.Prompt = baseline(r)
			if mode == "orchestrated" {
				p.Prompt = strings.Replace(p.Prompt, "Work directly without delegation.", "Choose your own routing within the shared budget.", 1)
			}
		}
		if mode == "orchestrated" {
			p.Prompt = fmt.Sprintf("Cell limit: %d processes in total, including the worker. Complexity: %s. Risk: %s.\n%s", plan.MaxAttempts, complexity, risk, p.Prompt)
		}
		var inv orchestration.Invocation
		if provider == "claude" {
			inv = claude.Prepare(p)
			if s.Role == "reviewer" {
				inv = claude.PrepareReview(p)
			}
		} else {
			inv = (codex.Terminal{}).Prepare(p)
			if s.Role == "reviewer" {
				inv = codex.WithReviewSchema(inv, "../review.schema.json")
			}
		}
		plan.Steps = append(plan.Steps, Invocation{s.Role, s.Write, inv})
	}
	return plan, files, nil
}

// CollectAdvanced imports top-level process captures, not internal child calls.
func CollectAdvanced(task, client, model, effort, provider, mode string, in io.Reader) (replay.Trial, error) {
	var zero replay.Trial
	if !slices.Contains(clients, client) {
		return zero, fmt.Errorf("unknown pilot client")
	}
	planMode := mode
	if mode == "fixed-v1" {
		planMode = "direct"
	} else if mode == "adaptive-v2" || mode == "adaptive-v3" || mode == "adaptive-v4" {
		planMode = "orchestrated"
	}
	plan, _, err := advanced(task, client, model, effort, provider, planMode)
	if err != nil {
		return zero, err
	}
	if mode == "fixed-v1" {
		plan.Controls.Mode = "orchestrated"
	} else if mode == "adaptive-v2" || mode == "adaptive-v3" || mode == "adaptive-v4" {
		plan.Controls.Mode = mode
		mode = "orchestrated"
		// The v2 batch protocol always included an initial investigation.
		if plan.Controls.Mode == "adaptive-v2" && task == "batch" && client == "stackrudder" {
			plan.Steps = []Invocation{{Role: "specialist"}, {Role: "worker"}, {Role: "reviewer"}}
		}
	}
	raw, err := readCaptures(in)
	if err != nil {
		return zero, err
	}
	roles, err := captureRoles(plan, client, mode, raw)
	if err != nil {
		return zero, err
	}
	trial := replay.Trial{Client: client, Controls: plan.Controls}
	for _, role := range roles {
		stream := raw[role]
		if stream == "" {
			return zero, fmt.Errorf("missing %s capture", role)
		}
		part, err := capture(plan.Controls, client, task+"-"+client+"-"+role, provider, role == "reviewer", strings.NewReader(stream))
		if err != nil {
			return zero, fmt.Errorf("%s: %w", role, err)
		}
		trial.Events = append(trial.Events, part.Events...)
		m := part.Measurements
		if trial.Measurements == nil {
			trial.Measurements = m
			continue
		}
		total := trial.Measurements
		for _, pair := range []struct {
			dst **uint32
			src *uint32
		}{
			{&total.CachedInput, m.CachedInput}, {&total.UncachedInput, m.UncachedInput},
			{&total.Output, m.Output}, {&total.Reasoning, m.Reasoning},
			{&total.ToolCalls, m.ToolCalls}, {&total.Workers, m.Workers}, {&total.ElapsedMS, m.ElapsedMS},
		} {
			if *pair.dst == nil || pair.src == nil {
				*pair.dst = nil
				continue
			}
			sum := **pair.dst + *pair.src
			if sum < *pair.src {
				return zero, fmt.Errorf("measurement overflow")
			}
			*pair.dst = &sum
		}
	}
	return trial, nil
}
