package replay

import (
	"fmt"
	"strings"
)

type Controls struct {
	Mode     string `json:"mode,omitempty"`
	Provider string `json:"provider,omitempty"`
	Task     string `json:"task"`
	Snapshot string `json:"snapshot"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
	Checks   string `json:"checks"`
	Safety   string `json:"safety"`
}

type Trial struct {
	Measurements *Measurements `json:"measurements,omitempty"`
	Client       string        `json:"client"`
	Controls     Controls      `json:"controls"`
	Events       []Event       `json:"events"`
}

type Comparison struct {
	Deltas                map[string]Delta             `json:"stackrudder_minus_baseline,omitempty"`
	Measurements          map[string]MeasurementReport `json:"measurements,omitempty"`
	Controls              Controls                     `json:"controls"`
	ModelEvidenceComplete bool                         `json:"model_evidence_complete"`
	Reports               map[string]Summary           `json:"reports"`
}

// Compare checks declared controls and replays each client's evidence in isolation.
func Compare(trials []Trial) (Comparison, error) {
	if len(trials) != 3 {
		return Comparison{}, fmt.Errorf("expected three trials")
	}
	c := Comparison{Controls: trials[0].Controls, Reports: make(map[string]Summary), ModelEvidenceComplete: true}
	fixed := c.Controls
	for _, value := range []string{fixed.Task, fixed.Snapshot, fixed.Model, fixed.Effort, fixed.Checks, fixed.Safety} {
		if strings.TrimSpace(value) == "" {
			return Comparison{}, fmt.Errorf("task, snapshot, model, effort, checks and safety are required")
		}
	}
	for _, t := range trials {
		switch t.Client {
		case "native", "gentle_ai", "stackrudder":
		default:
			return Comparison{}, fmt.Errorf("unknown client %q", t.Client)
		}
		if _, ok := c.Reports[t.Client]; ok {
			return Comparison{}, fmt.Errorf("duplicate client %q", t.Client)
		}
		if t.Controls != fixed {
			return Comparison{}, fmt.Errorf("%s: controls differ from %s", t.Client, trials[0].Client)
		}
		if t.Events == nil {
			return Comparison{}, fmt.Errorf("%s: expected an events array", t.Client)
		}
		rows, err := Run(t.Events)
		if err != nil {
			return Comparison{}, fmt.Errorf("%s: %w", t.Client, err)
		}
		for _, row := range rows {
			if (row.Requested != "" && row.Requested != fixed.Model) || (row.Observed != "" && row.Observed != fixed.Model) {
				return Comparison{}, fmt.Errorf("%s: launch %q differs from fixed model %q", t.Client, row.ID, fixed.Model)
			}
		}
		summary := Summarize(rows)
		if summary.Unresolved > 0 || summary.Launches == 0 {
			c.ModelEvidenceComplete = false
		}
		c.Reports[t.Client] = summary
		if m := t.Measurements; m != nil {
			if m.Reasoning != nil && m.Output != nil && *m.Reasoning > *m.Output {
				return Comparison{}, fmt.Errorf("%s: reasoning_tokens exceeds output_tokens", t.Client)
			}
			if c.Measurements == nil {
				c.Measurements = make(map[string]MeasurementReport)
			}
			c.Measurements[t.Client] = t.Measurements.report()
		}
	}
	if candidate, ok := c.Measurements["stackrudder"]; ok {
		c.Deltas = make(map[string]Delta)
		for _, client := range []string{"native", "gentle_ai"} {
			if baseline, ok := c.Measurements[client]; ok {
				c.Deltas[client] = candidate.against(baseline)
			}
		}
	}
	return c, nil
}
