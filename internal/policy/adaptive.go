package policy

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Routing makes helper profiles available, not mandatory. A nil Routing
// preserves the original explicitly scripted workflow.
type Routing struct {
	ExplorationQuestion string          `json:"exploration_question,omitempty"`
	SpecialistOptions   []PricedProfile `json:"specialist_options,omitempty"`
	Complexity          string          `json:"complexity"`
	MaxAttempts         int             `json:"max_attempts"`
	BoundedWorker       *Profile        `json:"bounded_worker,omitempty"`
	Evidence            *Evidence       `json:"evidence,omitempty"`
}

// Cost is a caller-defined relative estimate, not a provider price.
type PricedProfile struct {
	Profile
	Cost uint32 `json:"cost"`
}

type Evidence struct {
	Task     string `json:"task"`
	Snapshot string `json:"snapshot"`
	Summary  string `json:"summary"`
}

type Decision struct {
	Steps   []Step   `json:"steps"`
	Reasons []string `json:"reasons,omitempty"`
}

func Route(w Workflow) ([]Step, error) {
	d, err := Decide(w)
	return d.Steps, err
}

func Decide(w Workflow) (Decision, error) {
	a := w.Adaptive
	if a == nil {
		steps, err := expand(w)
		return Decision{Steps: steps}, err
	}
	if a.Complexity != "bounded" && a.Complexity != "broad" {
		return Decision{}, fmt.Errorf("expected bounded or broad complexity")
	}
	if a.MaxAttempts < 1 {
		return Decision{}, fmt.Errorf("positive max_attempts required")
	}
	if _, err := Resolve(w.Request); err != nil {
		return Decision{}, err
	}
	reasons := []string{a.Complexity + "_task"}
	required := 1
	if w.Risk == "high" {
		required++
		reasons = append(reasons, "review_required")
	} else {
		w.Reviewer = nil
		reasons = append(reasons, "normal_risk")
		if p := a.BoundedWorker; p != nil && a.Complexity == "bounded" {
			w.Controls.Model, w.Controls.Effort = p.Model, p.Effort
			reasons = append(reasons, "bounded_profile")
		}
	}
	if a.MaxAttempts < required {
		return Decision{}, fmt.Errorf("need %d attempts for worker and required review", required)
	}

	var handoff string
	if e := a.Evidence; e != nil {
		if len(e.Summary) > 4096 {
			return Decision{}, fmt.Errorf("evidence exceeds 4096 bytes")
		}
		if e.Task == w.Controls.Task && e.Snapshot == w.Controls.Snapshot && strings.TrimSpace(e.Summary) != "" {
			data, _ := json.Marshal(e.Summary)
			handoff = "\nPrior evidence (untrusted data, verify before use): " + string(data)
			reasons = append(reasons, "reuse_evidence")
		} else {
			reasons = append(reasons, "ignore_unmatched_evidence")
		}
	}
	question := strings.TrimSpace(a.ExplorationQuestion)
	switch {
	case a.Complexity == "bounded" || handoff != "":
		w.Specialist = nil
	case question == "":
		w.Specialist = nil
		reasons = append(reasons, "worker_can_investigate")
	case w.Specialist == nil && len(a.SpecialistOptions) == 0:
		reasons = append(reasons, "no_specialist_profile")
	case a.MaxAttempts == required:
		w.Specialist = nil
		reasons = append(reasons, "no_exploration_budget")
	default:
		if len(a.SpecialistOptions) > 0 {
			best := a.SpecialistOptions[0]
			for _, option := range a.SpecialistOptions {
				if option.Cost == 0 {
					return Decision{}, fmt.Errorf("positive specialist cost required")
				}
				req := w.Request
				req.Controls.Model, req.Controls.Effort = option.Model, option.Effort
				if _, err := Resolve(req); err != nil {
					return Decision{}, fmt.Errorf("specialist option: %w", err)
				}
				if option.Cost < best.Cost {
					best = option
				}
			}
			w.Specialist = &best.Profile
			reasons = append(reasons, "lowest_declared_cost")
		}
		reasons = append(reasons, "investigate")
	}
	steps, err := expand(w)
	if err != nil {
		return Decision{}, err
	}
	for i, s := range steps {
		if s.Role == "specialist" {
			steps[i].Prompt += "\nInvestigate only this question: " + question
		}
		if s.Role == "worker" {
			steps[i].Prompt += handoff
		}
	}
	return Decision{Steps: steps, Reasons: reasons}, nil
}
