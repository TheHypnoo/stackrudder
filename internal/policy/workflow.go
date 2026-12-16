package policy

import (
	"fmt"
	"path/filepath"
)

// Workflow names every permitted model. A helper is never selected by price
// or inferred from a missing worker profile.
type Workflow struct {
	Adaptive *Routing `json:"adaptive,omitempty"`
	Request
	Verify     []Check  `json:"verify,omitempty"`
	Risk       string   `json:"risk,omitempty"`
	Specialist *Profile `json:"specialist,omitempty"`
	Reviewer   *Profile `json:"reviewer,omitempty"`
}

type Check struct {
	Kind string `json:"kind"`
	Path string `json:"path"`
}

type Profile struct {
	Model  string `json:"model"`
	Effort string `json:"effort"`
}

type Step struct {
	Role string `json:"role"`
	Profile
	Write  bool   `json:"write"`
	Prompt string `json:"-"`
}

func ValidateChecks(checks []Check) error {
	for _, check := range checks {
		if !filepath.IsLocal(check.Path) || (check.Kind != "go_syntax" && check.Kind != "json_valid") {
			return fmt.Errorf("expected a local go_syntax or json_valid check")
		}
	}
	return nil
}

func expand(w Workflow) ([]Step, error) {
	if err := ValidateChecks(w.Verify); err != nil {
		return nil, err
	}
	p, err := Resolve(w.Request)
	if err != nil {
		return nil, err
	}
	switch w.Risk {
	case "", "normal":
	case "high":
		if w.Reviewer == nil {
			return nil, fmt.Errorf("high risk requires an explicit reviewer")
		}
	default:
		return nil, fmt.Errorf("risk must be normal or high")
	}
	var steps []Step
	helper := func(role string, profile Profile, instruction string) error {
		req := w.Request
		req.Controls.Model, req.Controls.Effort = profile.Model, profile.Effort
		if _, err := Resolve(req); err != nil {
			return fmt.Errorf("%s: %w", role, err)
		}
		prompt := fmt.Sprintf("Read only. Do not edit, delegate, install or publish. %s\nObjective: %s", instruction, w.Objective)
		if role == "reviewer" {
			prompt += "\nWorker requirements: " + w.Controls.Checks +
				"\nEvaluate these requirements, do not repeat the worker's answer. Missing evidence means FAIL. Reply with exactly one word: PASS or FAIL."
		} else {
			prompt += "\nAcceptance checks: " + w.Controls.Checks
		}
		steps = append(steps, Step{Role: role, Profile: profile, Prompt: prompt})
		return nil
	}
	if w.Specialist != nil {
		if err := helper("specialist", *w.Specialist, "Investigate the relevant files and report concise evidence for the worker."); err != nil {
			return nil, err
		}
	}
	steps = append(steps, Step{Role: "worker", Profile: Profile{Model: p.Model, Effort: p.Effort}, Write: w.Kind != "lookup", Prompt: p.Prompt})
	if w.Reviewer != nil {
		if err := helper("reviewer", *w.Reviewer, "Independently verify the worker's result against the workspace."); err != nil {
			return nil, err
		}
	}
	return steps, nil
}
