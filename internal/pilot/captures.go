package pilot

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Decode keys individually: decoding straight into a map silently replaces
// duplicate role keys and can undercount paid processes.
func readCaptures(in io.Reader) (map[string]string, error) {
	d := json.NewDecoder(in)
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("expected a capture object")
	}
	raw := map[string]string{}
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, err
		}
		role, ok := key.(string)
		if !ok || (role != "worker" && role != "specialist" && role != "reviewer") {
			return nil, fmt.Errorf("unknown capture role")
		}
		if _, exists := raw[role]; exists {
			return nil, fmt.Errorf("duplicate %s capture", role)
		}
		var stream string
		if err := d.Decode(&stream); err != nil || stream == "" {
			return nil, fmt.Errorf("invalid %s capture", role)
		}
		raw[role] = stream
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') {
		return nil, fmt.Errorf("incomplete capture object")
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("unexpected data after captures")
	}
	return raw, nil
}

func captureRoles(plan MatrixPlan, client, mode string, raw map[string]string) ([]string, error) {
	const countError = "expected exactly one capture per planned step"
	// Direct mode had a fixed count diagnostic before budgets were introduced.
	if mode == "direct" && len(raw) != len(plan.Steps) {
		return nil, errors.New(countError)
	}
	if raw["worker"] == "" {
		return nil, fmt.Errorf("missing worker capture")
	}
	if mode == "fixed-v1" && client == "stackrudder" {
		if len(raw) != 3 {
			return nil, fmt.Errorf("fixed-v1 expects all three roles")
		}
		return []string{"specialist", "worker", "reviewer"}, nil
	}
	if len(raw) > plan.MaxAttempts {
		return nil, fmt.Errorf("capture budget exceeded")
	}
	var roles []string
	if mode == "orchestrated" && client != "stackrudder" {
		// External clients own their routing. Count any separately captured
		// helpers against the same ceiling instead of assuming one launch.
		for _, role := range []string{"specialist", "worker", "reviewer"} {
			if raw[role] != "" {
				roles = append(roles, role)
			}
		}
	} else {
		for _, step := range plan.Steps {
			roles = append(roles, step.Role)
		}
	}
	if len(roles) != len(raw) {
		return nil, errors.New(countError)
	}
	return roles, nil
}
