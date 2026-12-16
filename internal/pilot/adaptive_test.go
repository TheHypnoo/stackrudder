package pilot

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestMatchedAdaptiveRouting(t *testing.T) {
	for _, provider := range []string{"codex", "claude"} {
		for _, task := range advancedTasks {
			var reference MatrixPlan
			for _, client := range clients {
				p, files, err := advanced(task, client, "demo", "low", provider, "orchestrated")
				if err != nil {
					t.Fatal(err)
				}
				direct, baseline, err := advanced(task, client, "demo", "low", provider, "direct")
				if err != nil || !reflect.DeepEqual(files, baseline) || len(direct.Steps) != 1 || direct.MaxAttempts != 1 {
					t.Fatal("direct control changed", err)
				}
				if client == "native" {
					reference = p
				}
				if p.Controls != reference.Controls || p.MaxAttempts != 3 || p.Controls.Mode != "adaptive-v5" || p.HandoffLimit != 4096 {
					t.Fatal(p.Controls, p.MaxAttempts)
				}
				if client != "stackrudder" {
					if !reflect.DeepEqual(p.Steps, reference.Steps) || strings.Contains(p.Steps[0].Stdin, "without delegation") {
						t.Error("asymmetric baseline")
					}
				} else if task != "batch" {
					if len(p.Steps) != 1 || p.Steps[0].Role != "worker" || len(p.Reasons) == 0 {
						t.Fatal(task, p)
					}
				} else if len(p.Steps) != 2 || !p.Steps[0].Write || p.Steps[1].Role != "reviewer" || p.Steps[1].Write {
					t.Fatal(p)
				}
				for _, s := range p.Steps {
					if !strings.Contains(s.Stdin, "3 processes") {
						t.Errorf("%s: no common ceiling", client)
					}
				}
			}
		}
	}
}

func TestCaptureRespectsSelectedProtocol(t *testing.T) {
	const turn = `{"type":"result","subtype":"success","is_error":false,"usage":{"input_tokens":5,"cache_creation_input_tokens":0,"cache_read_input_tokens":1,"output_tokens":2}}`
	for _, tc := range []struct {
		client, mode, roles string
		count               int
	}{
		{"native", "orchestrated", "worker specialist reviewer", 3},
		{"gentle_ai", "orchestrated", "worker reviewer", 2},
		{"native", "orchestrated", "worker specialist reviewer extra", 0},
		{"native", "orchestrated", "worker worker", 0},
		{"gentle_ai", "orchestrated", "specialist", 0},
		{"stackrudder", "orchestrated", "worker", 1},
		{"stackrudder", "orchestrated", "worker reviewer specialist", 0},
		{"stackrudder", "fixed-v1", "worker reviewer specialist", 3},
		{"native", "direct", "worker reviewer", 0},
	} {
		var entries []string
		for _, role := range strings.Fields(tc.roles) {
			entries = append(entries, fmt.Sprintf("%q:%q", role, turn))
		}
		data := "{" + strings.Join(entries, ",") + "}"
		trial, err := CollectAdvanced("trace", tc.client, "demo", "low", "claude", tc.mode, strings.NewReader(data))
		if tc.count == 0 {
			if err == nil || trial.Events != nil {
				t.Errorf("%+v accepted", tc)
			}
			continue
		}
		if err != nil || len(trial.Events) != tc.count || *trial.Measurements.Output != uint32(2*tc.count) {
			t.Errorf("%+v: %v %+v", tc, err, trial)
		}
		if tc.mode == "fixed-v1" && trial.Controls.Mode != "orchestrated" {
			t.Error("legacy labels changed")
		}
	}
}

func TestReviewProtocolVersionsStaySeparate(t *testing.T) {
	const raw = `{"worker":"{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false}","reviewer":"{\"type\":\"result\",\"subtype\":\"success\",\"is_error\":false}"}`
	for mode, want := range map[string]string{"adaptive-v3": "adaptive-v3", "adaptive-v4": "adaptive-v4", "orchestrated": "adaptive-v5"} {
		trial, err := CollectAdvanced("batch", "stackrudder", "demo", "low", "claude", mode, strings.NewReader(raw))
		if err != nil || trial.Controls.Mode != want || len(trial.Events) != 2 {
			t.Errorf("%s: %v %v", mode, trial.Controls, err)
		}
	}
}
