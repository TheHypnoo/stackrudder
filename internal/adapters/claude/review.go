package claude

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"io"
	"strings"
)

func PrepareReview(p policy.Plan) orchestration.Invocation {
	return orchestration.Invocation{Argv: []string{"claude", "--print", "--output-format", "json", "--json-schema", policy.ReviewSchema, "--no-session-persistence", "--model=" + p.Model, "--effort", p.Effort}, Stdin: p.Prompt}
}

// ObserveReview accepts one successful Claude result, not a fallback from
// free-form result text. Reject duplicate envelope keys before decoding.
func ObserveReview(in io.Reader) (Observation, error) {
	const max = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(in, max+1))
	bad := fmt.Errorf("invalid Claude review envelope")
	if err != nil || len(raw) > max {
		return Observation{}, bad
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return Observation{}, bad
	}
	seen := map[string]bool{}
	var structured json.RawMessage
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		if err != nil || !ok || seen[strings.ToLower(name)] {
			return Observation{}, bad
		}
		seen[strings.ToLower(name)] = true
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return Observation{}, bad
		}
		if name == "structured_output" {
			structured = value
		}
	}
	var buf bytes.Buffer
	if json.Compact(&buf, raw) != nil {
		return Observation{}, bad
	}
	o, err := Observe(&buf)
	if err != nil {
		return Observation{}, err
	}
	o.Message = string(structured)
	return o, nil
}
