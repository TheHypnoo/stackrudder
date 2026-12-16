// Package policy resolves an explicit task without consulting a host or agent.
package policy

import (
	"fmt"
	"github.com/TheHypnoo/stackrudder/internal/replay"
	"strings"
)

type Request struct {
	ID        string          `json:"launch_id"`
	Kind      string          `json:"kind"`
	Objective string          `json:"objective"`
	Controls  replay.Controls `json:"controls"`
}

type Plan struct {
	Model, Effort, Prompt string
}

func Resolve(r Request) (Plan, error) {
	c := r.Controls
	if c.Provider != "" && c.Provider != "codex" {
		return Plan{}, fmt.Errorf("non-Codex requests require the matching pilot adapter")
	}
	for _, s := range []string{r.ID, r.Objective, c.Task, c.Snapshot, c.Model, c.Checks} {
		if strings.TrimSpace(s) == "" {
			return Plan{}, fmt.Errorf("launch_id, objective, task, snapshot, model and checks are required")
		}
	}
	switch c.Effort {
	case "low", "medium", "high":
	default:
		return Plan{}, fmt.Errorf("choose low, medium or high effort")
	}
	var instruction string
	safety := "isolated-workspace"
	switch r.Kind {
	case "lookup":
		safety = "read-only"
		instruction = "Do not edit files. Locate the evidence and cite paths and lines."
	case "bug":
		instruction = "Reproduce the failure, fix its cause and verify the regression."
	case "feature":
		instruction = "Implement only the requested behavior and verify it against the acceptance checks."
	default:
		return Plan{}, fmt.Errorf("expected lookup, bug or feature")
	}
	if c.Safety != safety {
		return Plan{}, fmt.Errorf("%s requires %s", r.Kind, safety)
	}
	return Plan{Model: c.Model, Effort: c.Effort, Prompt: fmt.Sprintf("%s\nWork directly without delegation. Do not publish or install anything. Report missing evidence.\nObjective: %s\nAcceptance checks: %s", instruction, r.Objective, c.Checks)}, nil
}
