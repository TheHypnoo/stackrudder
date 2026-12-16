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
	Controls replay.Controls `json:"controls"`
	Steps    []Invocation    `json:"steps"`
}

func advanced(task, client, model, effort, provider, mode string) (MatrixPlan, map[string]string, error) {
	var plan MatrixPlan
	if provider != "codex" && provider != "claude" || mode != "direct" && mode != "orchestrated" {
		return plan, nil, fmt.Errorf("expected codex|claude and direct|orchestrated")
	}
	r := policy.Request{ID: task + "-" + client, Controls: replay.Controls{Task: task, Model: model, Effort: effort, Safety: "isolated-workspace", Checks: "Keep tests and module unchanged. Run all Go tests; preserve existing behavior."}}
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
	if mode == "orchestrated" && client == "stackrudder" {
		profile := policy.Profile{Model: model, Effort: effort}
		w.Specialist, w.Reviewer = &profile, &profile
	}
	steps, err := policy.Route(w)
	if err != nil {
		return plan, nil, err
	}
	plan.Controls = r.Controls
	plan.Controls.Provider, plan.Controls.Mode = provider, mode
	for _, s := range steps {
		p := policy.Plan{Model: s.Model, Effort: s.Effort, Prompt: s.Prompt}
		if client != "stackrudder" {
			p.Prompt = baseline(r)
			if mode == "orchestrated" {
				p.Prompt = strings.Replace(p.Prompt, "Work directly without delegation.", "Use your normal orchestration policy within the agreed budget.", 1)
			}
		}
		var inv orchestration.Invocation
		if provider == "claude" {
			inv = claude.Prepare(p)
		} else {
			inv = (codex.Terminal{}).Prepare(p)
		}
		plan.Steps = append(plan.Steps, Invocation{s.Role, s.Write, inv})
	}
	return plan, files, nil
}

// CollectAdvanced requires an explicit capture for every planned process.
func CollectAdvanced(task, client, model, effort, provider, mode string, in io.Reader) (replay.Trial, error) {
	var zero replay.Trial
	if !slices.Contains(clients, client) {
		return zero, fmt.Errorf("unknown pilot client")
	}
	plan, _, err := advanced(task, client, model, effort, provider, mode)
	if err != nil {
		return zero, err
	}
	var raw map[string]string
	dec := json.NewDecoder(in)
	if err := dec.Decode(&raw); err != nil {
		return zero, err
	}
	if _, err := dec.Token(); err != io.EOF || len(raw) != len(plan.Steps) {
		return zero, fmt.Errorf("expected exactly one capture per planned step")
	}
	trial := replay.Trial{Client: client, Controls: plan.Controls}
	for _, step := range plan.Steps {
		stream := raw[step.Role]
		if stream == "" {
			return zero, fmt.Errorf("missing %s capture", step.Role)
		}
		part, err := capture(plan.Controls, client, task+"-"+client+"-"+step.Role, provider, strings.NewReader(stream))
		if err != nil {
			return zero, fmt.Errorf("%s: %w", step.Role, err)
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
