package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/pilot"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func runResearch(args []string, in io.Reader, out, stderr io.Writer) int {
	name := args[0]
	live := len(args) == 4 && (args[1] == "--live" || args[1] == "--live-write")
	var err error
	switch {
	case name == "bench":
		return runBench(args[1:], in, out, stderr)
	case name == "pilot" && len(args) > 1:
		var result any
		result, err = pilotCommand(args[1:], in)
		if err == nil {
			if result == nil {
				fmt.Fprintln(stderr, researchHelp)
				return 2
			}
			err = json.NewEncoder(out).Encode(result)
		}
	case name == "session":
		err = sessionCommand(args, out)
	case name == "check" && len(args) == 2, (name == "route" || name == "observe") && len(args) == 1, name == "workflow" && live:
		err = workflow(args, in, out)
	case name == "plan" && len(args) == 1, name == "collect" && len(args) == 2, name == "run" && live:
		err = terminal(args, in, out)
	case name == "compare" && len(args) == 1:
		err = compare(in, out)
	case name == "replay" && (len(args) == 1 || len(args) == 2 && args[1] == "--summary"):
		err = report(in, out, len(args) == 2)
	default:
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "%s: %v\n", name, err)
		return 1
	}
	return 0
}

// pilotCommand returns the JSON payload, or nil without an error for invalid syntax.
func pilotCommand(args []string, in io.Reader) (any, error) {
	name := args[0]
	switch {
	case name == "audit" && len(args) == 5 && args[1] == "reviewer-v5" && args[3] == "--tests":
		return pilot.AuditReview(args[2], args[4], in)
	case name == "audit" && len(args) == 3:
		return pilot.Audit(args[1], args[2], in)
	case name == "forecast" && len(args) == 2:
		return pilot.Estimate(args[1])
	case name == "handoff" && len(args) == 1:
		const limit = 8 << 20
		body, err := io.ReadAll(io.LimitReader(in, limit+1))
		if err != nil || len(body) > limit || len(bytes.TrimSpace(body)) == 0 {
			return nil, fmt.Errorf("expected a nonempty answer of at most 8 MiB")
		}
		data, clipped := orchestration.Handoff(strings.TrimSpace(string(body)))
		return struct {
			Evidence json.RawMessage `json:"evidence"`
			Clipped  bool            `json:"clipped"`
		}{data, clipped}, nil
	case name == "collect" && len(args) == 8 && args[5] == "--advanced":
		return pilot.CollectAdvanced(args[1], args[2], args[3], args[4], args[6], args[7], in)
	case (name == "plan" || name == "collect") && (len(args) == 5 || len(args) == 7 && args[5] == "--provider"):
		provider := "codex"
		if len(args) == 7 {
			provider = args[6]
		}
		if name == "plan" {
			return pilot.Plan(args[1], args[2], args[3], args[4], provider)
		}
		return pilot.Collect(args[1], args[2], args[3], args[4], provider, in)
	case (name == "prepare" || name == "verify") && (len(args) == 4 || len(args) == 7 && args[4] == "--advanced"):
		var provider, mode string
		if len(args) == 7 {
			provider, mode = args[5], args[6]
			if provider == "" || mode == "" {
				return nil, nil
			}
		}
		return pilot.Matrix(args[1], args[2], args[3], name == "prepare", provider, mode)
	}
	return nil, nil
}

func compare(in io.Reader, out io.Writer) error {
	var trials []replay.Trial
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&trials); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after trial array")
	}
	comparison, err := replay.Compare(trials)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(comparison)
}

func report(in io.Reader, out io.Writer, summary bool) error {
	var events []replay.Event
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&events); err != nil {
		return err
	}
	if events == nil {
		return fmt.Errorf("expected an array of events")
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after event array")
	}
	results, err := replay.Run(events)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if summary {
		return enc.Encode(replay.Summarize(results))
	}
	return enc.Encode(results)
}
