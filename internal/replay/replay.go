package replay

import (
	"fmt"
	"strings"
)

type Event struct {
	Origin string `json:"origin,omitempty"`
	Kind   string `json:"kind"`
	ID     string `json:"launch_id"`
	Model  string `json:"model"`
}

type Result struct {
	Origin    string `json:"origin,omitempty"`
	ID        string `json:"launch_id"`
	Requested string `json:"requested_model"`
	Observed  string `json:"observed_model"`
	Status    string `json:"status"`
}

// Run returns one result per launch, in first launch order.
func Run(events []Event) ([]Result, error) {
	launches := map[string]Event{}
	responses := map[string]Event{}
	results := []Result{}
	for i, e := range events {
		if strings.TrimSpace(e.ID) == "" {
			return nil, fmt.Errorf("event %d: missing launch_id", i+1)
		}
		if e.Model != "" && strings.TrimSpace(e.Model) == "" {
			return nil, fmt.Errorf("event %d: blank model", i+1)
		}
		var seen map[string]Event
		switch e.Kind {
		case "launch":
			switch e.Origin {
			case "", "host", "native_subagent", "automatic_review":
			default:
				return nil, fmt.Errorf("event %d: unknown origin %q", i+1, e.Origin)
			}
			seen = launches
		case "response":
			if e.Origin != "" {
				return nil, fmt.Errorf("event %d: origin belongs on the launch", i+1)
			}
			seen = responses
		default:
			return nil, fmt.Errorf("event %d: unknown kind %q", i+1, e.Kind)
		}
		if prev, ok := seen[e.ID]; ok {
			if prev != e {
				return nil, fmt.Errorf("conflicting %s for %q", e.Kind, e.ID)
			}
			continue
		}
		seen[e.ID] = e
		if e.Kind == "launch" {
			results = append(results, Result{Origin: e.Origin, ID: e.ID, Requested: e.Model, Status: "unresolved"})
		}
	}
	for i, r := range results {
		if model := responses[r.ID].Model; model != "" {
			results[i].Observed = model
			results[i].Status = "resolved"
		}
		delete(responses, r.ID)
	}
	if len(responses) > 0 {
		return nil, fmt.Errorf("%d responses without a matching launch", len(responses))
	}
	return results, nil
}
