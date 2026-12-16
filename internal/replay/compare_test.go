package replay_test

import (
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func trio() []replay.Trial {
	var trials []replay.Trial
	for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
		trials = append(trials, replay.Trial{
			Client:   client,
			Controls: replay.Controls{Task: "lookup", Snapshot: "v1", Model: "small", Effort: "low", Checks: "suite", Safety: "read-only"},
			Events:   []replay.Event{{Kind: "launch", ID: "1", Model: "small"}, {Kind: "response", ID: "1", Model: "small"}},
		})
	}
	return trials
}

func TestComparisonIsolatesClients(t *testing.T) {
	trials := trio()
	trials[0].Events = trials[0].Events[:1]
	trials[1].Events = append(trials[1].Events, trials[1].Events[0])
	got, err := replay.Compare(trials)
	if err != nil {
		t.Fatal(err)
	}
	if got.Controls != trials[0].Controls || len(got.Reports) != 3 || got.Reports["native"].Unresolved != 1 || got.Reports["gentle_ai"].Launches != 1 || got.Reports["stackrudder"].Resolved != 1 || got.ModelEvidenceComplete {
		t.Fatalf("%+v", got)
	}
}

func TestComparisonRejectsUnmatchedTrials(t *testing.T) {
	for name, change := range map[string]func(*replay.Trial){
		"duplicate":      func(r *replay.Trial) { r.Client = "native" },
		"unknown":        func(r *replay.Trial) { r.Client = "other" },
		"snapshot":       func(r *replay.Trial) { r.Controls.Snapshot = "v2" },
		"task":           func(r *replay.Trial) { r.Controls.Task = "bug" },
		"model":          func(r *replay.Trial) { r.Controls.Model = "large" },
		"effort":         func(r *replay.Trial) { r.Controls.Effort = "high" },
		"checks":         func(r *replay.Trial) { r.Controls.Checks = "none" },
		"safety":         func(r *replay.Trial) { r.Controls.Safety = "write" },
		"missing events": func(r *replay.Trial) { r.Events = nil },
		"requested":      func(r *replay.Trial) { r.Events[0].Model = "large" },
		"observed":       func(r *replay.Trial) { r.Events[1].Model = "large" },
	} {
		trials := trio()
		change(&trials[2])
		if got, err := replay.Compare(trials); err == nil || got.Reports != nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
	trials := trio()
	for i := range trials {
		trials[i].Controls.Safety = " "
	}
	if _, err := replay.Compare(trials); err == nil {
		t.Error("accepted missing safety policy")
	}
}
