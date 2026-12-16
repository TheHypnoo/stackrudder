package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestTerminalHandoff(t *testing.T) {
	request, err := os.ReadFile("../../examples/terminal/lookup.json")
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := run([]string{"plan"}, bytes.NewReader(request), &out, &stderr)
	var plan struct {
		Argv  []string
		Stdin string
	}
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &plan) != nil || strings.Join(plan.Argv, " ") != "codex exec --json --model=synthetic-small -c model_reasoning_effort=\"low\" -" || !strings.Contains(plan.Stdin, "Do not edit") {
		t.Fatalf("%d: %s %s", code, out.String(), stderr.String())
	}
	out.Reset()
	code = run([]string{"collect", "../../examples/terminal/lookup.json"}, strings.NewReader("{\"type\":\"turn.started\"}\n{\"type\":\"turn.completed\",\"usage\":{\"input_tokens\":100,\"cached_input_tokens\":30}}"), &out, &stderr)
	var trial struct {
		Client       string
		Events       []struct{ Kind, Model string }
		Measurements struct {
			Uncached int `json:"uncached_input_tokens"`
		}
	}
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &trial) != nil || trial.Client != "stackrudder" || len(trial.Events) != 1 || trial.Events[0].Kind != "launch" || trial.Events[0].Model != "synthetic-small" || trial.Measurements.Uncached != 70 {
		t.Fatalf("%d: %s %s", code, out.String(), stderr.String())
	}
}
