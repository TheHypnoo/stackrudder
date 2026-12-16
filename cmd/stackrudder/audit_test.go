package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestPilotAuditEvidence(t *testing.T) {
	for _, tc := range []struct {
		provider, task, answer string
		want                   bool
	}{
		{"codex", "lookup", "No source files are available.", false},
		{"codex", "lookup", "Ready in queue.go:4–5 compares active and limit.", true},
		{"claude", "lookup", "Ready in queue.go:5.", true},
		{"claude", "lookup", "Ready in queue.go:55.", false},
		{"codex", "trace", "Apply ledger.go:12", false},
		{"claude", "trace", "Apply ledger.go:12 and canDebit rules.go:8.", true},
	} {
		raw := `{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"queue.go:5 Ready"}}
{"type":"item.completed","item":{"type":"agent_message","text":"` + tc.answer + `"}}
{"type":"turn.completed"}`
		if tc.provider == "claude" {
			raw = `{"type":"result","subtype":"success","is_error":false,"result":"` + tc.answer + `"}`
		}
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "audit", tc.task, tc.provider}, strings.NewReader(raw), &out, &stderr)
		var got struct {
			Citations *bool `json:"citations_present"`
		}
		if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got.Citations == nil || *got.Citations != tc.want || strings.Contains(out.String(), tc.answer) {
			t.Fatalf("%+v exit=%d: %s %s", tc, code, &out, &stderr)
		}
	}
}

func TestLookupPlanRequiresInspection(t *testing.T) {
	for _, provider := range []string{"codex", "claude"} {
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "plan", "lookup", "stackrudder", "demo", "low", "--provider", provider}, nil, &out, &stderr)
		var plan struct{ Stdin string }
		if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &plan) != nil || !strings.Contains(plan.Stdin, "Inspect local files") || !strings.Contains(plan.Stdin, "file:line") || strings.Contains(plan.Stdin, "queue.go:5") {
			t.Fatal(code, out.String(), stderr.String())
		}
	}
}

func TestReviewAuditSanitizesBothProviders(t *testing.T) {
	for provider, raw := range map[string]string{
		"codex": `{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"INSUFFICIENT tests: sensitive-marker"}}
{"type":"turn.completed"}`,
		"claude": `{"type":"result","subtype":"success","is_error":false,"result":"INSUFFICIENT tests: sensitive-marker"}`,
	} {
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "audit", "reviewer", provider}, strings.NewReader(raw), &out, &stderr)
		if code != 0 || stderr.Len() != 0 || strings.Contains(out.String(), "sensitive-marker") || !strings.Contains(out.String(), `"review":{"kind":"insufficient_evidence","reason":"tests"}`) {
			t.Fatal(code, out.String(), stderr.String())
		}
	}
}

func TestReviewV5UsesStructuredEvidence(t *testing.T) {
	const pass = `{"kind":"pass","reason":"none","evidence":"sensitive-marker"}`
	for _, tc := range []struct{ provider, raw, tests, want string }{
		{"claude", `{"type":"result","subtype":"success","is_error":false,"result":"FAIL","structured_output":` + pass + `}`, "passed", "pass"},
		{"claude", `{"type":"result","subtype":"success","is_error":false,"result":"PASS"}`, "passed", "invalid_format"},
		{"claude", `{"type":"result","subtype":"success","is_error":false,"structured_output":` + pass + `}`, "failed", "defect"},
		{"claude", `{"type":"result","subtype":"success","is_error":false,"structured_output":` + pass + `}`, "missing", "insufficient_evidence"},
		{"codex", `{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"{\"kind\":\"pass\",\"reason\":\"none\",\"evidence\":\"ok\"}"}}
{"type":"turn.completed"}`, "passed", "pass"},
	} {
		var out, stderr bytes.Buffer
		code := run([]string{"pilot", "audit", "reviewer-v5", tc.provider, "--tests", tc.tests}, strings.NewReader(tc.raw), &out, &stderr)
		var got struct{ Gate struct{ Kind string } }
		if code != 0 || stderr.Len() != 0 || json.Unmarshal(out.Bytes(), &got) != nil || got.Gate.Kind != tc.want || strings.Contains(out.String(), "sensitive-marker") {
			t.Errorf("%s %s: %d %q %q", tc.provider, tc.tests, code, &out, &stderr)
		}
	}
}

func TestReviewV5CannotUseAnEarlierMessage(t *testing.T) {
	raw := `{"type":"turn.started"}
{"type":"item.completed","item":{"type":"agent_message","text":"{\"kind\":\"pass\",\"reason\":\"none\",\"evidence\":\"premature\"}"}}
{"type":"item.completed","item":{"type":"agent_message","text":{"bad":true}}}
{"type":"turn.completed"}`
	var out, stderr bytes.Buffer
	code := run([]string{"pilot", "audit", "reviewer-v5", "codex", "--tests", "passed"}, strings.NewReader(raw), &out, &stderr)
	if code == 0 && strings.Contains(out.String(), `"kind":"pass"`) {
		t.Fatal(out.String())
	}
}
