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
		`{"session":"a","client":"claude","transcript":"` + filepath.ToSlash(transcript) + `","requests":1,"interrupted":0,"seconds":60,"at":"` + now + `"}`,
		`{"session":"a","client":"claude","transcript":"` + filepath.ToSlash(transcript) + `","requests":3,"interrupted":1,"seconds":240,"at":"` + now + `"}`,
		`{"session":"b","client":"codex","requests":1,"interrupted":0,"seconds":120,"at":"` + now + `"}`,
		`{"session":"old","client":"claude","requests":9,"interrupted":9,"seconds":900,"at":"` + old + `"}`,
	}
	os.WriteFile(filepath.Join(checks, "usage.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o600)
	os.WriteFile(filepath.Join(checks, "checks.jsonl"), []byte(`{"session":"a","outcome":"pass","cost_usd":0.5,"seconds":40,"notes":["x","y"],"decisions":["z"]}`+"\n"+`{"session":"old","outcome":"defect","cost_usd":9,"seconds":9}`+"\n"), 0o600)
	var out, stderr bytes.Buffer
	if code := run([]string{"usage"}, nil, &out, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	got := out.String()
	for _, want := range []string{"2 sessions, 4 requests", "Interrupted: 1 request (25%)", "1.5 min per request", "$3.00 in Claude Code", "Checks: 1 (1 pass), $0.50", "2 notes, 1 design decision"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if run([]string{"usage", "x"}, nil, &out, &stderr) == 0 || run([]string{"usage", "1", "2"}, nil, &out, &stderr) == 0 {
		t.Error("a period that is not a number of days is accepted")
	}
}

func TestUsageAcrossWindow(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "checks")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	old := "2020-12-01T10:00:00Z"
	usage := []string{
		`{"session":"a","requests":9,"interrupted":2,"seconds":900,"at":"` + old + `"}`,
		`{"session":"a","requests":10,"interrupted":2,"seconds":960,"at":"` + now + `"}`,
		`{"session":"a","requests":11,"interrupted":3,"seconds":1020,"at":"` + now + `"}`,
	}
	checks := []string{
		`{"session":"a","outcome":"pass","at":"` + old + `"}`,
		`{"session":"a","outcome":"defect","at":"` + now + `"}`,
	}
	for name, lines := range map[string][]string{"usage": usage, "checks": checks} {
		if err := os.WriteFile(filepath.Join(dir, name+".jsonl"), []byte(strings.Join(lines, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if err := usageReport(home, 1, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"1 session, 2 requests", "Interrupted: 1 request", "2 min per session", "Checks: 1 (1 defect)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q: %s", want, out.String())
		}
	}
}

func TestEachReviewerInUsage(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "checks"), 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	put(t, home, "checks/usage.jsonl", `{"session":"a","requests":1,"seconds":60,"at":"`+now+`"}`)
	put(t, home, "checks/checks.jsonl", strings.Join([]string{
		`{"session":"a","outcome":"defect","at":"` + now + `","reviewers":[{"client":"claude","outcome":"defect","cost_usd":1,"seconds":10},{"client":"codex","outcome":"pass","tokens":500,"seconds":40}]}`,
		`{"session":"pull-x","outcome":"defect","at":"` + now + `","reviewers":[{"client":"claude","outcome":"defect","cost_usd":2,"seconds":30},{"client":"codex","outcome":"defect","tokens":700,"seconds":60}]}`,
		`{"session":"a","outcome":"pass","at":"` + now + `"}`, // from before each reviewer was kept
	}, "\n"))
	var out bytes.Buffer
	if err := usageReport(home, 7, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Reviewer claude: 2 reviews, 2 proven defects (1 that the other reviewer passed), $3.00 ($1.50 per defect), 20 s each (median)\n",
		"Reviewer codex: 2 reviews, 1 proven defect, 1200 tokens, 50 s each (median)\n",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}

// Reviews of pull requests run from a terminal need no session.
func TestEachReviewerInUsageWithoutSessions(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "checks"), 0o700); err != nil {
		t.Fatal(err)
	}
	put(t, home, "checks/checks.jsonl", `{"session":"pull-x","outcome":"pass","cost_usd":2,"at":"`+time.Now().UTC().Format(time.RFC3339)+`","reviewers":[{"client":"claude","outcome":"pass","cost_usd":2,"seconds":30}]}`)
	var out bytes.Buffer
	if err := usageReport(home, 7, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"No StackRudder session", "Checks: 1 (1 pass), $2.00", "Reviewer claude: 1 review"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in:\n%s", want, out.String())
		}
	}
}
