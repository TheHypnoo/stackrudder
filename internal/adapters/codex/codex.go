// Package codex translates terminal requests and single-turn Codex JSONL.
package codex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"

	"github.com/TheHypnoo/stackrudder/internal/replay"
)

type event struct {
	Type  string `json:"type"`
	Usage *struct {
		Input     *uint32 `json:"input_tokens"`
		Cached    *uint32 `json:"cached_input_tokens"`
		Output    *uint32 `json:"output_tokens"`
		Reasoning *uint32 `json:"reasoning_output_tokens"`
	} `json:"usage"`
}

// ReadTurn excludes raw item content and never treats completion as proof of model.
func (Terminal) ReadTurn(in io.Reader) (replay.Measurements, error) {
	return readTurn(in, nil)
}

func readTurn(in io.Reader, observed *items) (replay.Measurements, error) {
	var zero replay.Measurements
	scanner := bufio.NewScanner(in)
	scanner.Buffer(nil, 8<<20)
	started := false
	var result *replay.Measurements
	for scanner.Scan() {
		var e event
		if json.Unmarshal(scanner.Bytes(), &e) != nil || e.Type == "" {
			return zero, fmt.Errorf("invalid Codex JSONL event")
		}
		if result != nil {
			return zero, fmt.Errorf("unexpected event after completion")
		}
		switch e.Type {
		case "thread.started":
			if started {
				return zero, fmt.Errorf("thread changed during turn")
			}
		case "turn.started":
			if started {
				return zero, fmt.Errorf("multiple turns")
			}
			started = true
		case "item.started", "item.updated", "item.completed":
			if observed != nil && e.Type == "item.completed" {
				// A malformed final item must not leave a previous PASS in force.
				if observed.strictReview {
					observed.message = ""
				}
				observed.record(scanner.Bytes())
			}
			if !started {
				return zero, fmt.Errorf("item outside turn")
			}
		case "turn.completed":
			if !started {
				return zero, fmt.Errorf("completion without start")
			}
			result = &replay.Measurements{}
			if u := e.Usage; u != nil {
				result.Output = u.Output
				result.Reasoning = u.Reasoning
				result.CachedInput = u.Cached
				if u.Output != nil && u.Reasoning != nil && *u.Reasoning > *u.Output {
					return zero, fmt.Errorf("invalid reasoning count")
				}
				if u.Input != nil && u.Cached != nil {
					if *u.Cached > *u.Input {
						return zero, fmt.Errorf("cached input exceeds total input")
					}
					uncached := *u.Input - *u.Cached
					result.UncachedInput = &uncached
				}
			}
		default:
			return zero, fmt.Errorf("failed or unsupported Codex event")
		}
	}
	if err := scanner.Err(); err != nil {
		return zero, err
	}
	if result == nil {
		return zero, fmt.Errorf("incomplete Codex turn")
	}
	return *result, nil
}
