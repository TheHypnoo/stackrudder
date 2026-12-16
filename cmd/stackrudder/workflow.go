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
	var w policy.Workflow
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&w); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("expected a single workflow")
	}
	steps, err := policy.Route(w)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if args[0] == "route" {
		return enc.Encode(struct {
			Attempts int            `json:"attempts"`
			Steps    []policy.Step  `json:"steps"`
			Checks   []policy.Check `json:"verify,omitempty"`
		}{len(steps), steps, w.Verify})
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
	report, err := orchestration.Run(ctx, w, history.Store{Dir: dir}, codex.StepExecutor(work), localChecks(work))
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return enc.Encode(report)
}
