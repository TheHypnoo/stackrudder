package finish

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The record outlives the session's state, which is pruned after a week, and counts a
// request that a new one cut short.
func TestUsageIsCounted(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	transcript := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"type":"cost-state","totalCostUSD":0.5}`+"\n"+`{"type":"assistant"}`+"\n"+`{"type":"cost-state","totalCostUSD":1.5}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in := func(prompt string) map[string]any {
		return map[string]any{"prompt": prompt, "last_assistant_message": "Done.", "transcript_path": transcript}
	}
	p.hook("prompt", in("A"))
	p.hook("stop", in(""))
	p.hook("prompt", in("B"))
	p.hook("prompt", in("C")) // B had not ended
	p.hook("stop", in(""))
	if err := Prune(p.state); err != nil {
		t.Fatal(err)
	}
	all, err := Usages(p.state, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("got %+v", all)
	}
	u := all[0]
	if u.Session != "s1" || u.Requests != 3 || u.Interrupted != 1 || u.CostUSD != 1.5 || u.Root == "" || u.Seconds < 0 {
		t.Errorf("got %+v", u)
	}
	if later, _ := Usages(p.state, time.Now().Add(time.Hour)); len(later) != 0 {
		t.Errorf("a session before the period counts: %+v", later)
	}
}

func TestSpentReadsBothClients(t *testing.T) {
	dir := t.TempDir()
	claude, codex := filepath.Join(dir, "c.jsonl"), filepath.Join(dir, "x.jsonl")
	os.WriteFile(claude, []byte(`{"type":"cost-state","totalCostUSD":2}`+"\n"+`{"type":"cost-state","totalCostUSD":3.25}`+"\n"+`not json`+"\n"), 0o600)
	os.WriteFile(codex, []byte(`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":100}}}}`+"\n"+`{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":250}}}}`+"\n"), 0o600)
	if cost, tokens := spent(claude); cost != 3.25 || tokens != 0 {
		t.Errorf("claude: %v %v", cost, tokens)
	}
	if cost, tokens := spent(codex); cost != 0 || tokens != 250 {
		t.Errorf("codex: %v %v", cost, tokens)
	}
	if cost, tokens := spent(filepath.Join(dir, "gone")); cost != 0 || tokens != 0 {
		t.Errorf("a missing transcript: %v %v", cost, tokens)
	}
}

// A record that cannot be written must not cost the user the check.
func TestUsageFailureKeepsTheCheck(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	if err := os.MkdirAll(filepath.Join(p.state, "checks", "usage.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := map[string]any{"session_id": "s1", "cwd": p.dir, "prompt": "Add the table", "last_assistant_message": "Done."}
	run := func(event string) (string, error) {
		body, _ := json.Marshal(in)
		var out bytes.Buffer
		err := Hook(event, p.state, bytes.NewReader(body), &out)
		return out.String(), err
	}
	if _, err := run("prompt"); err != nil {
		t.Fatal(err)
	}
	p.write("db/migrations/001.sql", "create table x;\n")
	got, err := run("stop")
	if err != nil || !strings.Contains(got, "no defect") {
		t.Errorf("the check was skipped or the failure hidden: %q %v", got, err)
	}
}

// A session resumed after its state was pruned starts its counters again, and keeps the
// totals it had before.
func TestResumedSessionKeepsItsTotals(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	for range 3 {
		p.hook("prompt", map[string]any{"prompt": "Explain this"})
		p.hook("stop", map[string]any{"last_assistant_message": "Done."})
	}
	states, _ := filepath.Glob(filepath.Join(p.state, "checks", "*", "state.json"))
	if len(states) != 1 {
		t.Fatalf("states: %v", states)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(states[0], old, old); err != nil {
		t.Fatal(err)
	}
	if err := Prune(p.state); err != nil {
		t.Fatal(err)
	}
	p.hook("prompt", map[string]any{"prompt": "And this?"})
	p.hook("stop", map[string]any{"last_assistant_message": "Done."})
	all, err := Usages(p.state, time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Requests != 4 {
		t.Errorf("got %+v", all)
	}
}

func TestEachReviewerIsRecorded(t *testing.T) {
	p := setup(t, "case \"$*\" in *--sandbox*)\n"+deciding("codex", "defect", empty, "")+"\n;;\n*)\n"+deciding("claude", "pass", empty, "")+"\n;;\nesac")
	t.Setenv("STACKRUDDER_REVIEWER", "both")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	got, err := Last(p.state)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, one := range got.Reviewers {
		found[one.Client] = one.Outcome
	}
	if got.Outcome != "defect" || len(found) != 2 || found["claude"] != "pass" || found["codex"] != "defect" {
		t.Errorf("got %+v", got)
	}
}
