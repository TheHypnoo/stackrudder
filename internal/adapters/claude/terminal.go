// Package claude plans Claude Code invocations and imports stream-json captures.
package claude

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func Prepare(p policy.Plan) orchestration.Invocation {
	return orchestration.Invocation{Argv: []string{"claude", "--print", "--verbose", "--output-format", "stream-json", "--no-session-persistence", "--model=" + p.Model, "--effort", p.Effort}, Stdin: p.Prompt}
}

type Observation struct {
	Message string `json:"-"`
	replay.Measurements
	Model string
}

type event struct {
	Result        json.RawMessage `json:"result"`
	Type, Subtype string
	Error         *bool                      `json:"is_error"`
	Duration      *uint32                    `json:"duration_ms"`
	Models        map[string]json.RawMessage `json:"modelUsage"`
	Message       struct {
		Model   string
		Content []struct{ Type, ID string }
	}
	Usage struct {
		Input  *uint32 `json:"input_tokens"`
		Output *uint32 `json:"output_tokens"`
		Read   *uint32 `json:"cache_read_input_tokens"`
		Create *uint32 `json:"cache_creation_input_tokens"`
	}
}

func Observe(in io.Reader) (Observation, error) {
	var o Observation
	tools := map[string]bool{}
	missingToolID := false
	done := false
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 8<<20)
	for scanner.Scan() {
		var e event
		if done || json.Unmarshal(scanner.Bytes(), &e) != nil || e.Type == "" {
			return Observation{}, fmt.Errorf("invalid Claude stream")
		}
		switch e.Type {
		case "assistant":
			if o.Model != "" && e.Message.Model != "" && o.Model != e.Message.Model {
				return Observation{}, fmt.Errorf("mixed Claude models")
			}
			if e.Message.Model != "" {
				o.Model = e.Message.Model
			}
			for _, item := range e.Message.Content {
				if item.Type == "tool_use" {
					if item.ID == "" {
						missingToolID = true
					} else {
						tools[item.ID] = true
					}
				}
			}
		case "result":
			if e.Subtype != "success" || e.Error == nil || *e.Error {
				return Observation{}, fmt.Errorf("unsuccessful Claude result")
			}
			done = true
			// Structured output can carry valid usage without a prose answer.
			if len(e.Result) > 0 && e.Result[0] == '"' {
				if err := json.Unmarshal(e.Result, &o.Message); err != nil {
					return Observation{}, fmt.Errorf("invalid Claude result text")
				}
			}
			for model := range e.Models {
				if model == "" || o.Model != "" && o.Model != model {
					return Observation{}, fmt.Errorf("inconsistent Claude model usage")
				}
				o.Model = model
			}
			u := e.Usage
			o.CachedInput, o.Output, o.ElapsedMS = u.Read, u.Output, e.Duration
			if u.Input != nil && u.Create != nil {
				n := *u.Input + *u.Create
				if n < *u.Input {
					return Observation{}, fmt.Errorf("input total overflow")
				}
				o.UncachedInput = &n
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return Observation{}, err
	}
	if !done {
		return Observation{}, fmt.Errorf("missing Claude result")
	}
	if n := uint32(len(tools)); n > 0 && !missingToolID {
		o.ToolCalls = &n
	}
	return o, nil
}
