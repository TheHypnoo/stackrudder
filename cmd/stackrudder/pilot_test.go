package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/policy"
)

func TestPilotIsolation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "pilot")
	call := func(action string, want int) {
		t.Helper()
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", action, dir, "synthetic", "low"}, nil, &out, &stderr)
		if code != want || (code == 0) != (stderr.Len() == 0) || code != 0 && out.Len() != 0 {
			t.Fatalf("%d: %s %s", code, &out, &stderr)
		}
	}
	call("prepare", 0)
	call("verify", 0)
	for _, task := range []string{"lookup", "bug", "feature"} {
		var first policy.Request
		for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
			raw, err := os.ReadFile(filepath.Join(dir, task, client, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			var r policy.Request
			if err := json.Unmarshal(raw, &r); err != nil {
				t.Fatal(err)
			}
			if client == "native" {
				first = r
			}
			if r.Controls != first.Controls || r.Objective != first.Objective || r.Kind != task || r.Controls.Model != "synthetic" || r.ID != task+"-"+client {
				t.Fatal(r)
			}
		}
	}
	changed := filepath.Join(dir, "bug", "native", "work", "queue.go")
	if err := os.WriteFile(changed, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	call("prepare", 1)
	call("verify", 1)
	if data, _ := os.ReadFile(changed); string(data) != "edited" {
		t.Fatal("overwrote prior run")
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "bug", "gentle_ai", "work", "queue.go")); len(data) < 10 {
		t.Fatal("shared workspace")
	}
}

func TestPilotCollectProducesComparableTrials(t *testing.T) {
	stream, err := os.ReadFile("../../examples/terminal/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var rows []json.RawMessage
	for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "collect", "lookup", client, "synthetic", "low"}, bytes.NewReader(stream), &out, &stderr)
		if code != 0 || stderr.Len() != 0 || bytes.Contains(out.Bytes(), []byte("private")) {
			t.Fatalf("%d: %s %s", code, &out, &stderr)
		}
		rows = append(rows, out.Bytes())
	}
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if run([]string{"compare"}, bytes.NewReader(data), &out, &stderr) != 0 || !bytes.Contains(out.Bytes(), []byte(`"model_evidence_complete":false`)) || bytes.Count(out.Bytes(), []byte(`"total_tokens":150`)) != 3 {
		t.Fatal(out.String(), stderr.String())
	}
}

func TestClaudePilot(t *testing.T) {
	raw := `{"type":"assistant","message":{"model":"demo","content":[{"type":"text","text":"private"}]}}
{"type":"result","subtype":"success","is_error":false,"usage":{"input_tokens":5,"cache_creation_input_tokens":1,"cache_read_input_tokens":2,"output_tokens":4}}`
	var trials []json.RawMessage
	for _, client := range []string{"native", "gentle_ai", "stackrudder"} {
		for _, op := range []string{"plan", "collect"} {
			var out, stderr bytes.Buffer
			code := run([]string{"pilot", op, "lookup", client, "demo", "low", "--provider", "claude"}, bytes.NewBufferString(raw), &out, &stderr)
			if code != 0 || stderr.Len() != 0 || bytes.Contains(out.Bytes(), []byte("private")) {
				t.Fatalf("%d: %s %s", code, &out, &stderr)
			}
			if op == "plan" {
				if !bytes.Contains(out.Bytes(), []byte(`"claude","--print"`)) {
					t.Fatal(out.String())
				}
			} else {
				trials = append(trials, out.Bytes())
			}
		}
	}
	check := func(want int) {
		data, _ := json.Marshal(trials)
		var out, stderr bytes.Buffer
		code := run([]string{"compare"}, bytes.NewReader(data), &out, &stderr)
		if code != want || code == 0 && (!bytes.Contains(out.Bytes(), []byte(`"model_evidence_complete":true`)) || bytes.Count(out.Bytes(), []byte(`"total_tokens":12`)) != 3) || code != 0 && out.Len() != 0 {
			t.Fatal(code, out.String(), stderr.String())
		}
	}
	check(0)
	trials[0] = bytes.Replace(trials[0], []byte(`"provider":"claude"`), []byte(`"provider":"codex"`), 1)
	check(1)
}
