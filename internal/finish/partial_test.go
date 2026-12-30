package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

func TestPartialReviewDelayedConsent(t *testing.T) {
	for _, client := range []string{"claude", "codex"} {
		t.Run(client, func(t *testing.T) {
			fake := answer("pass", "false", "ok")
			if client == "codex" {
				fake = codexAnswer("pass", "0")
			}
			p := setup(t, fake)
			t.Setenv(work.Client, client)
			t.Setenv("STACKRUDDER_REVIEWER", client)
			t.Setenv("STACKRUDDER_CHECK", "")
			p.hook("prompt", map[string]any{"prompt": "Implement seven changes"})
			plan := work.Plan{Goal: "Implement seven changes", Check: "go test ./..."}
			for range 6 {
				plan.Tasks = append(plan.Tasks, work.Task{Title: "Completed"})
			}
			plan.Tasks = append(plan.Tasks, work.Task{Title: "Payments"})
			s := p.begin(plan)
			p.write("auth.go", "package a // first change\n")
			for i := 1; i <= 6; i++ {
				if _, err := s.Done(i, "manual check"); err != nil {
					t.Fatal(err)
				}
			}
			p.hook("stop", map[string]any{"last_assistant_message": "Risk: high (auth)\nCheck it?"})
			if _, err := os.Stat(p.seen); !os.IsNotExist(err) {
				t.Fatal("ran before approval")
			}
			for _, msg := range []string{"Check it", "ok, review"} {
				p.hook("prompt", map[string]any{"prompt": msg})
				approve := Approve
				if client == "codex" && msg == "ok, review" {
					approve = AllowSession
				}
				if err := approve(p.state, "s1"); err != nil {
					t.Fatal(err)
				}
				got := p.hook("stop", map[string]any{"last_assistant_message": "Review requested."})
				if decisionOf(got) != "relay" || !strings.Contains(got["reason"], "partial") || !strings.Contains(got["reason"], "found no defect") {
					t.Fatalf("missing partial result: %v", got)
				}
				seen, err := os.ReadFile(p.seen)
				if err != nil {
					t.Fatal(err)
				}
				for _, want := range []string{"first change", "Implement seven changes", "Payments", msg} {
					if !strings.Contains(string(seen), want) {
						t.Errorf("missing %q in review", want)
					}
				}
				if err := os.Remove(p.seen); err != nil {
					t.Fatal(err)
				}
				if again := p.hook("stop", nil); len(again) > 0 {
					t.Errorf("unexpected follow-up: %v", again)
				}
				w, err := s.Active()
				if err != nil || w == nil || open(w) != 1 || w.Reviewed {
					t.Fatal("partial review consumed the final check", err)
				}
			}
			p.hook("prompt", map[string]any{"prompt": "Finish payments"})
			p.write("pay.go", "package a // last change\n")
			if _, err := s.Done(7, "manual check"); err != nil {
				t.Fatal(err)
			}
			if err := s.Passed(plan.Check); err != nil {
				t.Fatal(err)
			}
			if client == "claude" {
				if err := Approve(p.state, "s1"); err != nil {
					t.Fatal(err)
				}
			}
			got := p.hook("stop", nil)
			if decisionOf(got) != "relay" || !strings.Contains(got["reason"], "tracked work finished") {
				t.Fatalf("no final result: %v", got)
			}
			seen, _ := os.ReadFile(p.seen)
			if !strings.Contains(string(seen), "first change") || !strings.Contains(string(seen), "last change") {
				t.Fatal("final review missed part of the change")
			}
			if w, err := s.Active(); w != nil || err != nil {
				t.Fatal("work did not close", err)
			}
		})
	}
}

func TestPartialReviewDoesNotBorrowOtherWork(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.hook("prompt", map[string]any{"prompt": "Private request"})
	p.begin(work.Plan{Goal: "A", Check: "true", Tasks: []work.Task{{Title: "Pending"}}})
	p.write("a.go", "package a // isolated\n")
	p.hook("prompt", map[string]any{"session_id": "other", "prompt": "Review"})
	if err := Approve(p.state, "other"); err != nil {
		t.Fatal(err)
	}
	got := p.hook("stop", map[string]any{"session_id": "other"})
	if decisionOf(got) != "relay" || !strings.Contains(got["reason"], "no code") {
		t.Fatalf("not told why: %v", got)
	}
	if _, err := os.Stat(p.seen); !os.IsNotExist(err) {
		t.Fatal("reviewed another session's work")
	}
	if _, err := os.Stat(filepath.Join(p.state, "checks", "other", approvalFile)); !os.IsNotExist(err) {
		t.Fatal("approval could spill into a later request")
	}
}

func TestReviewStatusLifecycle(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "finish")
	p := setup(t, `while [ ! -e "`+gate+`" ]; do sleep 0.05; done
`+answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "First change"})
	p.write("b.go", "package a // risky")
	p.write("b_test.go", "package a")
	p.hook("stop", map[string]any{"last_assistant_message": "Risk: high"})
	status := func(want string) {
		t.Helper()
		if got, err := ReviewStatus(p.state, "s1"); err != nil || !strings.HasPrefix(got, want) {
			t.Fatalf("want %s, got %s: %v", want, got, err)
		}
	}
	status("waiting")
	p.hook("prompt", map[string]any{"prompt": "Check it"})
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	status("requested")
	observed := make(chan string, 1)
	go func() {
		defer os.WriteFile(gate, nil, 0o600)
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			got, err := ReviewStatus(p.state, "s1")
			if err != nil {
				observed <- err.Error()
				return
			}
			if strings.HasPrefix(got, "running") {
				if err := Approve(p.state, "s1"); err == nil {
					observed <- "duplicate approval accepted"
					return
				}
				observed <- "running"
				return
			}
		}
		observed <- "no running reviewer"
	}()
	got := p.hook("stop", nil)
	if state := <-observed; state != "running" || decisionOf(got) != "relay" {
		t.Fatalf("status: %s, result: %v", state, got)
	}
	status("completed: pass")
	if other, err := ReviewStatus(p.state, "unrelated"); err != nil || !strings.HasPrefix(other, "none") {
		t.Fatalf("session leak: %s %v", other, err)
	}
	p.hook("prompt", map[string]any{"prompt": "Review again"})
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	got = p.hook("stop", nil)
	if decisionOf(got) != "relay" || !strings.Contains(got["reason"], "no code") {
		t.Fatalf("skipped silently: %v", got)
	}
	status("skipped")
	if got := p.hook("stop", nil); len(got) != 0 {
		t.Fatal("unexpected extra stop", got)
	}
}

func TestReviewStatusFailure(t *testing.T) {
	p := setup(t, "exit 1")
	p.hook("prompt", map[string]any{"prompt": "Review this"})
	p.write("b.go", "package a")
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	got := p.hook("stop", nil)
	if status, err := ReviewStatus(p.state, "s1"); err != nil || !strings.HasPrefix(status, "failed") || decisionOf(got) != "relay" {
		t.Fatal(status, err, got)
	}
}

func TestPartialReviewFixIsNotFinal(t *testing.T) {
	p := setup(t, `if grep -q 'fixed a defect' "$(dirname "$0")/seen"; then
`+answer("pass", "false", "1 passed")+"\nelse\n"+answer("defect", "true", "Exit code 1")+"\nfi")
	p.hook("prompt", map[string]any{"prompt": "Start"})
	s := p.begin(work.Plan{Goal: "Goal", Check: "true", Tasks: []work.Task{{Title: "Pending"}}})
	p.write("b.go", "package a")
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	if got := p.hook("stop", nil); decisionOf(got) != "block" {
		t.Fatal(got)
	}
	if r, err := Last(p.state); err != nil || !r.Partial || r.Outcome != "defect" {
		t.Fatal(r, err)
	}
	p.write("b.go", "package a // fixed")
	if got := p.hook("stop", nil); decisionOf(got) != "relay" || !strings.Contains(got["reason"], "passes on the fixed code") {
		t.Fatal(got)
	}
	if r, err := Last(p.state); err != nil || !r.Partial || r.Outcome != "fixed" {
		t.Fatal(r, err)
	}
	if w, err := s.Active(); w == nil || w.Reviewed || err != nil {
		t.Fatal(w, err)
	}
}

func TestReviewStatusInStatusLine(t *testing.T) {
	p := setup(t, "exit 1")
	p.hook("prompt", map[string]any{"prompt": "Start"})
	dir, err := work.SessionDir(p.state, "s1")
	if err != nil {
		t.Fatal(err)
	}
	e := session{dir: dir}
	if err := e.progress("running", true); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := Status(p.state, strings.NewReader(`{"session_id":"s1","cwd":"`+filepath.ToSlash(p.dir)+`"}`), &out); err != nil || !strings.Contains(out.String(), "review running") {
		t.Fatal(out.String(), err)
	}
}

func TestReviewStatusPrepError(t *testing.T) {
	p := setup(t, "exit 1")
	p.hook("prompt", map[string]any{"prompt": "Review"})
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	dir, _ := work.SessionDir(p.state, "s1")
	if err := os.WriteFile(filepath.Join(dir, heldFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := p.hook("stop", nil)
	if decisionOf(got) != "relay" || !strings.Contains(got["reason"], "review failed") {
		t.Fatal(got)
	}
	if status, err := ReviewStatus(p.state, "s1"); err != nil || !strings.Contains(status, "failed") {
		t.Fatal(status, err)
	}
	if _, err := os.Stat(filepath.Join(dir, heldFile)); err != nil {
		t.Fatal("lost the held change", err)
	}
}
