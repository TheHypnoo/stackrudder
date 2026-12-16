package pilot

import (
	"fmt"
	"github.com/TheHypnoo/stackrudder/internal/adapters/claude"
	"github.com/TheHypnoo/stackrudder/internal/adapters/codex"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
	"io"
	"slices"
)

func baseline(r policy.Request) string {
	return r.Objective + "\n" + r.Controls.Checks + "\nWork directly without delegation. Do not publish or install anything.\n"
}

func Plan(kind, client, model, effort, provider string) (orchestration.Invocation, error) {
	var zero orchestration.Invocation
	r, _, err := scenario(kind, client, model, effort)
	if err != nil {
		return zero, err
	}
	if !slices.Contains(clients, client) {
		return zero, fmt.Errorf("unknown pilot client")
	}
	p, err := policy.Resolve(r)
	if err != nil {
		return zero, err
	}
	if client != "stackrudder" {
		p.Prompt = baseline(r)
	}
	switch provider {
	case "codex":
		return (codex.Terminal{}).Prepare(p), nil
	case "claude":
		return claude.Prepare(p), nil
	default:
		return zero, fmt.Errorf("expected codex or claude")
	}
}

// Collect normalizes a caller-attributed capture; labels are not attestation.
func Collect(kind, client, model, effort, provider string, in io.Reader) (replay.Trial, error) {
	var zero replay.Trial
	if !slices.Contains(clients, client) {
		return zero, fmt.Errorf("unknown pilot client")
	}
	r, _, err := scenario(kind, client, model, effort)
	if err != nil {
		return zero, err
	}
	return capture(r.Controls, client, r.ID, provider, false, in)
}

func capture(controls replay.Controls, client, id, provider string, reviewer bool, in io.Reader) (replay.Trial, error) {
	var zero replay.Trial
	trial := replay.Trial{Client: client, Controls: controls, Events: []replay.Event{{Kind: "launch", ID: id, Model: controls.Model}}}
	switch provider {
	case "codex":
		o, err := codex.Observe(in)
		if err != nil {
			return zero, err
		}
		trial.Measurements = &o.Measurements
	case "claude":
		observe := claude.Observe
		if controls.Mode == "adaptive-v5" && reviewer {
			observe = claude.ObserveReview
		}
		o, err := observe(in)
		if err != nil {
			return zero, err
		}
		trial.Controls.Provider = provider
		trial.Measurements = &o.Measurements
		if o.Model != "" {
			trial.Events = append(trial.Events, replay.Event{Kind: "response", ID: id, Model: o.Model})
		}
	default:
		return zero, fmt.Errorf("expected codex or claude")
	}
	return trial, nil
}
