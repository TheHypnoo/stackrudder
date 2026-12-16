package main

import (
	"bytes"
	"encoding/json"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMatchedAdvancedMatrix(t *testing.T) {
	for _, provider := range []string{"claude", "codex"} {
		var snapshot string
		for _, mode := range []string{"direct", "orchestrated"} {
			root := filepath.Join(t.TempDir(), "matrix")
			for _, action := range []string{"prepare", "verify"} {
				var out, stderr bytes.Buffer
				args := []string{"pilot", action, root, "demo", "low", "--advanced", provider, mode}
				if code := run(args, nil, &out, &stderr); code != 0 || stderr.Len() != 0 || bytes.Count(out.Bytes(), []byte("/")) != 9 {
					t.Fatalf("%d: %s %s", code, &out, &stderr)
				}
			}
			for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
				raw, err := os.ReadFile(filepath.Join(root, "batch", client, "plan.json"))
				if err != nil {
					t.Fatal(err)
				}
				var plan struct {
					Controls struct{ Mode, Provider, Snapshot string }
					Steps    []struct {
						Role  string
						Argv  []string
						Write bool
					}
				}
				if err := json.Unmarshal(raw, &plan); err != nil {
					t.Fatal(err)
				}
				if snapshot == "" {
					snapshot = plan.Controls.Snapshot
				}
				expectedMode := "direct"
				if mode == "orchestrated" {
					expectedMode = "adaptive-v5"
				}
				if plan.Controls.Snapshot != snapshot || snapshot == "" || plan.Controls.Provider != provider || plan.Controls.Mode != expectedMode {
					t.Fatal(plan.Controls)
				}
				n := 1
				if mode == "orchestrated" && client == "stackrudder" {
					n = 2
				}
				if len(plan.Steps) != n || plan.Steps[0].Argv[0] != provider || n == 2 && (!plan.Steps[0].Write || plan.Steps[1].Write) {
					t.Fatal(plan.Steps)
				}
			}
		}
	}
}

func TestAdvancedCaptureRequiresEveryStep(t *testing.T) {
	raw := `{"type":"result","subtype":"success","is_error":false,"modelUsage":{"demo":{}},"usage":{"input_tokens":10,"cache_creation_input_tokens":1,"cache_read_input_tokens":3,"output_tokens":4}}`
	var trials []json.RawMessage
	for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
		streams := map[string]string{"worker": raw}
		args := []string{"pilot", "collect", "batch", client, "demo", "low", "--advanced", "claude", "orchestrated"}
		if client == "stackrudder" {
			data, _ := json.Marshal(streams)
			var out, stderr bytes.Buffer
			if run(args, bytes.NewReader(data), &out, &stderr) != 1 || out.Len() != 0 {
				t.Fatal("missing helpers accepted")
			}
			streams["reviewer"] = raw
		}
		data, _ := json.Marshal(streams)
		var out, stderr bytes.Buffer
		if run(args, bytes.NewReader(data), &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		trials = append(trials, out.Bytes())
	}
	data, _ := json.Marshal(trials)
	var out, stderr bytes.Buffer
	if run([]string{"compare"}, bytes.NewReader(data), &out, &stderr) != 0 || !bytes.Contains(out.Bytes(), []byte(`"total_tokens":36`)) || !bytes.Contains(out.Bytes(), []byte(`"launches":2`)) {
		t.Fatal(out.String(), stderr.String())
	}
}

func TestForecastCountsProcessesNotCells(t *testing.T) {
	for _, tc := range []struct {
		task                                 string
		cells, direct, orchestrated, ceiling int
	}{{"trace", 12, 6, 6, 24}, {"retry", 12, 6, 6, 24}, {"batch", 12, 6, 8, 24}, {"all", 36, 18, 20, 72}} {
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "forecast", tc.task}, nil, &out, &stderr)
		var got struct{ Cells, Direct, Orchestrated, Processes, Ceiling int }
		if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got.Cells != tc.cells || got.Direct != tc.direct || got.Orchestrated != tc.orchestrated || got.Processes != tc.direct+tc.orchestrated || got.Ceiling != tc.ceiling {
			t.Fatal(code, out.String(), stderr.String())
		}
	}
}

func TestPlannedCaptureCountDiagnostic(t *testing.T) {
	for _, tc := range []struct{ mode, input string }{
		{"direct", `{"worker":"capture","reviewer":"capture"}`},
		{"orchestrated", `{"worker":"capture"}`},
		{"adaptive-v2", `{"worker":"capture","specialist":"capture"}`},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			var out, stderr bytes.Buffer
			args := []string{"pilot", "collect", "batch", "stackrudder", "demo", "low", "--advanced", "claude", tc.mode}
			code := run(args, bytes.NewBufferString(tc.input), &out, &stderr)
			if code != 1 || out.Len() != 0 || stderr.String() != "pilot: expected exactly one capture per planned step\n" {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestPilotHandoffBoundsEncodedMessage(t *testing.T) {
	var out, stderr bytes.Buffer
	text := "head" + strings.Repeat("<&", 1500) + "tail"
	code := run([]string{"pilot", "handoff"}, strings.NewReader(text), &out, &stderr)
	var got struct {
		Evidence json.RawMessage
		Clipped  bool
	}
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || !got.Clipped || len(got.Evidence) > 4096 || !bytes.Contains(got.Evidence, []byte("head")) || !bytes.Contains(got.Evidence, []byte("tail")) {
		t.Fatalf("exit %d, bytes %d, clipped %t", code, len(got.Evidence), got.Clipped)
	}
}

func TestV5ReviewersUseTheSameSchema(t *testing.T) {
	for _, provider := range []string{"codex", "claude"} {
		root := filepath.Join(t.TempDir(), "matrix")
		var out, stderr bytes.Buffer
		if run([]string{"pilot", "prepare", root, "demo", "low", "--advanced", provider, "orchestrated"}, nil, &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		base := filepath.Join(root, "batch", "stackrudder")
		data, err := os.ReadFile(base + "/plan.json")
		if err != nil {
			t.Fatal(err)
		}
		var p struct {
			Steps []struct {
				Role  string
				Argv  []string
				Write bool
			}
		}
		if err := json.Unmarshal(data, &p); err != nil || len(p.Steps) != 2 || p.Steps[1].Write {
			t.Fatal(p, err)
		}
		args := p.Steps[1].Argv
		flag := "--json-schema"
		if provider == "codex" {
			flag = "--output-schema"
		}
		index := slices.Index(args, flag)
		if index < 0 || index+1 >= len(args) || slices.Contains(p.Steps[0].Argv, flag) {
			t.Fatal(args)
		}
		schema := args[index+1]
		if provider == "codex" {
			if schema != "../review.schema.json" {
				t.Fatal(schema)
			}
			raw, err := os.ReadFile(filepath.Join(base, "work", schema))
			if err != nil {
				t.Fatal(err)
			}
			schema = string(raw)
		}
		if schema != policy.ReviewSchema || !json.Valid([]byte(schema)) {
			t.Fatal("different review schema")
		}
	}
}
