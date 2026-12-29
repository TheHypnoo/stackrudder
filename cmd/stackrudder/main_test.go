package main

import (
	"bytes"
	"os"
	"testing"
)

func TestReplayExample(t *testing.T) {
	in, err := os.Open("../../examples/replay.json")
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	var out, stderr bytes.Buffer
	code := run([]string{"replay"}, in, &out, &stderr)
	want := `[{"launch_id":"a","requested_model":"small","observed_model":"large","status":"resolved"},{"launch_id":"b","requested_model":"","observed_model":"","status":"unresolved"}]
`
	if code != 0 || out.String() != want || stderr.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
	}
}

func TestInvalidInputProducesNoReport(t *testing.T) {
	for _, input := range []string{"null", "[] []", "[", `[{"kind":"launch","launch_id":"a","default":"small"}]`} {
		var out, stderr bytes.Buffer
		code := run([]string{"replay"}, bytes.NewBufferString(input), &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%s: exit %d, stdout %q, stderr %q", input, code, out.String(), stderr.String())
		}
	}
}

func TestReplayEvidenceScenarios(t *testing.T) {
	for _, tc := range []struct {
		name           string
		code           int
		stdout, stderr string
	}{
		{"interleaved", 0, `[{"launch_id":"requested-only","requested_model":"small","observed_model":"","status":"unresolved"},{"launch_id":"observed-only","requested_model":"","observed_model":"large","status":"resolved"},{"launch_id":"missing-model","requested_model":"medium","observed_model":"","status":"unresolved"}]
`, ""},
		{"conflict", 1, "", "replay: conflicting response for \"worker\"\n"},
		{"orphan", 1, "", "replay: 1 responses without a matching launch\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := os.ReadFile("../../examples/" + tc.name + ".json")
			if err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			code := run([]string{"replay"}, bytes.NewReader(data), &out, &stderr)
			if code != tc.code || out.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
			}
		})
	}
}

func TestReplaySummary(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`[{"kind":"launch","launch_id":"a","model":"small"},{"kind":"response","launch_id":"a","model":"large"},{"kind":"launch","launch_id":"b"}]`,
			`{"launches":2,"resolved":1,"unresolved":1,"coverage_percent":50,"comparable":1,"mismatches":1}`},
		{`[]`, `{"launches":0,"resolved":0,"unresolved":0,"coverage_percent":null,"comparable":0,"mismatches":0}`},
	} {
		var out, stderr bytes.Buffer
		code := run([]string{"replay", "--summary"}, bytes.NewBufferString(tc.input), &out, &stderr)
		if code != 0 || out.String() != tc.want+"\n" || stderr.Len() != 0 {
			t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), stderr.String())
		}
	}
}

func TestOriginExample(t *testing.T) {
	input, err := os.ReadFile("../../examples/origins.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"replay"}, {"replay", "--summary"}} {
		var out, stderr bytes.Buffer
		code := run(args, bytes.NewReader(input), &out, &stderr)
		if code != 0 || stderr.Len() != 0 {
			t.Fatalf("exit %d, stderr %q", code, stderr.String())
		}
		if len(args) == 1 {
			if bytes.Count(out.Bytes(), []byte(`"origin":`)) != 3 || !bytes.Contains(out.Bytes(), []byte(`"origin":"host"`)) {
				t.Fatal(out.String())
			}
		} else {
			for _, key := range []string{"host", "automatic_review", "native_subagent", "unknown"} {
				if !bytes.Contains(out.Bytes(), []byte(`"`+key+`":{"launches":1,`)) {
					t.Fatal(out.String())
				}
			}
		}
	}
}

func TestHelpSeparatesResearch(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"--help"}, nil, &out, &stderr); code != 0 || !bytes.Contains(out.Bytes(), []byte("help research")) || bytes.Contains(out.Bytes(), []byte("pilot prepare")) || bytes.Count(out.Bytes(), []byte("\n")) > 24 {
		t.Errorf("expected short everyday help, got %d lines", bytes.Count(out.Bytes(), []byte("\n")))
	}
	out.Reset()
	if code := run([]string{"help", "research"}, nil, &out, &stderr); code != 0 || !bytes.Contains(out.Bytes(), []byte("bench run --live")) || !bytes.Contains(out.Bytes(), []byte("quota")) || bytes.Contains(out.Bytes(), []byte("three times")) {
		t.Errorf("research help: exit %d %s", code, out.String())
	}
}

func TestResearchRoutes(t *testing.T) {
	for _, args := range [][]string{
		{"check"}, {"route", "extra"}, {"observe", "extra"}, {"plan", "extra"}, {"collect"},
		{"run", "--invalid", "session", "workspace"}, {"workflow", "--invalid", "session", "workspace"},
		{"compare", "extra"}, {"replay", "--invalid"}, {"pilot"},
	} {
		var out, stderr bytes.Buffer
		if code := run(args, nil, &out, &stderr); code != 2 || out.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("%v: exit %d, out %q, err %q", args, code, out.String(), stderr.String())
		}
	}
}
