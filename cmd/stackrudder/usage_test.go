package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUsageCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	checks := filepath.Join(home, "checks")
	os.MkdirAll(checks, 0o700)
	transcript := filepath.Join(home, "a.jsonl")
	os.WriteFile(transcript, []byte(`{"type":"cost-state","totalCostUSD":3}`+"\n"), 0o600)
	now, old := time.Now().UTC().Format(time.RFC3339), time.Now().Add(-30*24*time.Hour).UTC().Format(time.RFC3339)
	lines := []string{
		`{"session":"a","client":"claude","transcript":"` + transcript + `","requests":1,"interrupted":0,"seconds":60,"at":"` + now + `"}`,
		`{"session":"a","client":"claude","transcript":"` + transcript + `","requests":3,"interrupted":1,"seconds":240,"at":"` + now + `"}`,
		`{"session":"b","client":"codex","requests":1,"interrupted":0,"seconds":120,"at":"` + now + `"}`,
		`{"session":"old","client":"claude","requests":9,"interrupted":9,"seconds":900,"at":"` + old + `"}`,
	}
	os.WriteFile(filepath.Join(checks, "usage.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	os.WriteFile(filepath.Join(checks, "checks.jsonl"), []byte(`{"session":"a","outcome":"pass","cost_usd":0.5,"seconds":40,"notes":["x","y"]}`+"\n"+`{"session":"old","outcome":"defect","cost_usd":9,"seconds":9}`+"\n"), 0o600)
	var out, stderr bytes.Buffer
	if code := run([]string{"usage"}, nil, &out, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	got := out.String()
	for _, want := range []string{"2 sessions, 4 requests", "Interrupted: 1 request (25%)", "1.5 min per request", "$3.00 in Claude Code", "Checks: 1 (1 pass), $0.50", "2 notes"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if run([]string{"usage", "x"}, nil, &out, &stderr) == 0 || run([]string{"usage", "1", "2"}, nil, &out, &stderr) == 0 {
		t.Error("a period that is not a number of days is accepted")
	}
}
