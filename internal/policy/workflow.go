package policy

import (
	"fmt"
	"path/filepath"
)

// Workflow names every permitted model. A helper is never selected by price
// or inferred from a missing worker profile.
type Workflow struct {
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

func Route(w Workflow) ([]Step, error) {
	for _, check := range w.Verify {
		if !filepath.IsLocal(check.Path) || (check.Kind != "go_syntax" && check.Kind != "json_valid") {
			return nil, fmt.Errorf("expected a local go_syntax or json_valid check")
		}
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
		prompt := fmt.Sprintf("Read only. Do not edit, delegate, install or publish. %s\nObjective: %s\nAcceptance checks: %s", instruction, w.Objective, w.Controls.Checks)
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
		if err := helper("reviewer", *w.Reviewer, "Independently verify the result against the workspace. Reply exactly PASS or FAIL. Missing evidence means FAIL."); err != nil {
			return nil, err
		}
	}
	return steps, nil
}
