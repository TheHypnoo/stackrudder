package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

func TestCompareExamples(t *testing.T) {
	for _, task := range []string{"lookup", "bug", "feature"} {
		data, err := os.ReadFile("../../examples/comparison/" + task + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		code := run([]string{"compare"}, bytes.NewReader(data), &out, &stderr)
		var got struct {
			Controls struct{ Task string }
			Complete bool `json:"model_evidence_complete"`
			Reports  map[string]struct{ Launches int }
		}
		if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got.Controls.Task != task || got.Complete != (task != "bug") || len(got.Reports) != 3 {
			t.Fatalf("%s: exit %d, output %q, stderr %q", task, code, out.String(), stderr.String())
		}
		for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
			if got.Reports[client].Launches != 1 {
				t.Errorf("%s: missing unique %s launch", task, client)
			}
		}
	}
}

func TestMeasuredComparison(t *testing.T) {
	data, err := os.ReadFile("../../examples/comparison/measured.json")
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := run([]string{"compare"}, bytes.NewReader(data), &out, &stderr)
	var got struct {
		Measurements map[string]struct {
			Quality string
			Total   int `json:"total_tokens"`
		}
		Deltas map[string]struct {
			Interventions int
			Workers       int
			Tools         int `json:"tool_calls"`
			Edits         int `json:"extra_edits"`
			Regressions   int
		} `json:"stackrudder_minus_baseline"`
	}
	if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
	candidate := got.Measurements["stackrudder"]
	d := got.Deltas["native"]
	if candidate.Quality != "failed" || candidate.Total != 750 || got.Measurements["native"].Quality != "passed" || d.Interventions != -1 || d.Workers != 1 || d.Tools != -2 || d.Edits != 1 || d.Regressions != 1 {
		t.Fatalf("unexpected report: %s", out.String())
	}
}
