package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/history"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

func workflow(args []string, in io.Reader, out io.Writer) error {
	if args[0] == "observe" {
		o, err := codex.Observe(in)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(o.Measurements)
	}
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if args[0] == "check" {
		var checks []policy.Check
		if err := dec.Decode(&checks); err != nil {
			return err
		}
		if _, err := dec.Token(); err != io.EOF || len(checks) == 0 {
			return fmt.Errorf("expected one nonempty check array")
		}
		if err := policy.ValidateChecks(checks); err != nil {
			return err
		}
		if !localChecks(args[1])(context.Background(), checks) {
			return fmt.Errorf("local validation failed")
		}
		return json.NewEncoder(out).Encode(map[string]int{"attempts": 0, "passed": len(checks)})
	}
	var w policy.Workflow
	if err := dec.Decode(&w); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("expected a single workflow")
	}
	decision, err := policy.Decide(w)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if args[0] == "route" {
		return enc.Encode(struct {
			Attempts int `json:"attempts"`
			policy.Decision
			Checks []policy.Check `json:"verify,omitempty"`
		}{len(decision.Steps), decision, w.Verify})
	}
	if (args[1] == "--live-write") != (w.Controls.Safety == "isolated-workspace") {
		return fmt.Errorf("lookup requires --live; bug and feature require --live-write")
	}
	dir, work, err := codex.Locations(args[2], args[3])
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("codex"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	store := history.Store{Dir: dir}
	if w.Adaptive != nil {
		remaining, err := store.Remaining(ctx)
		if err != nil {
			return err
		}
		if remaining == 0 {
			return fmt.Errorf("workflow budget exhausted")
		}
		w.Adaptive.MaxAttempts = min(w.Adaptive.MaxAttempts, remaining)
	}
	report, err := orchestration.Run(ctx, w, store, codex.StepExecutor(work), localChecks(work))
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return enc.Encode(report)
}
