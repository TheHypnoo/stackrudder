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

func (c invocation) result(err error) int {
	if err != nil {
		fmt.Fprintf(c.stderr, "%s: %v\n", c.args[0], err)
		return 1
	}
	return 0
}

type researchCommand func([]string, io.Reader, io.Writer) error

func offline(operands int, run researchCommand) func(invocation) int {
	return func(c invocation) int {
		if len(c.args) != operands+1 {
			return c.invalid()
		}
		return c.result(run(c.args, c.in, c.out))
	}
}

// A live command must explicitly opt in before any client can start.
func live(run researchCommand) func(invocation) int {
	return func(c invocation) int {
		if len(c.args) != 4 || (c.args[1] != "--live" && c.args[1] != "--live-write") {
			return c.invalid()
		}
		return c.result(run(c.args, c.in, c.out))
	}
}

func (c invocation) replay() int {
	if len(c.args) != 1 && !(len(c.args) == 2 && c.args[1] == "--summary") {
		return c.invalid()
	}
	return c.result(report(c.in, c.out, len(c.args) == 2))
}

func (c invocation) pilot() int {
	if len(c.args) == 1 {
		return c.invalid()
	}
	result, err := pilotCommand(c.args[1:], c.in)
	if err != nil {
		return c.result(err)
	}
	if result == nil {
		fmt.Fprintln(c.stderr, researchHelp)
		return 2
	}
	return c.result(json.NewEncoder(c.out).Encode(result))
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
