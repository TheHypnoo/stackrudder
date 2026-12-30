package finish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

const (
	grounded = `{"files":["b.go"],"problem":"Every caller keeps its own copy of the rate.","case":"A second currency makes two callers disagree.","cost":"One shared type and three edited callers."}`
	noCase   = `{"files":["b.go"],"problem":"Every caller keeps its own copy of the rate.","case":"","cost":""}`
	noFile   = `{"files":["gone.go"],"problem":"Every caller keeps its own copy of the rate.","case":"A second currency.","cost":"One type."}`
	empty    = `{"files":[],"problem":"","case":"","cost":""}`
)

// deciding is a reviewer of either client that gives its verdict with a design decision.
func deciding(client, verdict, decision, notes string) string {
	body := `{"verdict":"` + verdict + `","reason":"why","file":"x_stackrudder_proof_test.go","command":"check it","notes":[` + notes + `],"decision":` + decision + `}`
	failed := verdict == "defect"
	stream := fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"check it"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":%t,"content":"Exit code 1"}]}}
{"type":"result","structured_output":%s}`, failed, body)
	if client == "codex" {
		code := 0
		if failed {
			code = 1
		}
		stream = fmt.Sprintf(`{"type":"item.completed","item":{"type":"command_execution","command":"check it","aggregated_output":"ran","exit_code":%d}}
{"type":"item.completed","item":{"type":"agent_message","text":%q}}`, code, body)
	}
	return "echo 'the test' > x_stackrudder_proof_test.go\ncat <<'END'\n" + stream + "\nEND"
}

func (p project) records() string {
	p.t.Helper()
	body, err := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
	if err != nil {
		p.t.Fatal(err)
	}
	return string(body)
}

// A design problem that no test can show goes to the user: the change is accepted, and the
// agent neither fixes nor drops it.
func TestDesignDecisionIsTheUsers(t *testing.T) {
	for _, client := range []string{"claude", "codex"} {
		t.Run(client, func(t *testing.T) {
			p := setup(t, deciding(client, "pass", grounded, ""))
			t.Setenv(work.Client, client)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if !strings.Contains(got["systemMessage"], "found no defect") || !strings.Contains(got["reason"], "A second currency makes two callers disagree.") ||
				!strings.HasSuffix(got["reason"], decisionAsk) || strings.Contains(got["reason"], fixNotes) || strings.Contains(got["reason"], relayAsk) {
				t.Fatalf("got %v", got)
			}
			if !strings.Contains(got["shown"], "1 design decision for you") || strings.Contains(got["shown"], "notes on") {
				t.Errorf("the user sees:\n%s", got["shown"])
			}
			if r := p.records(); !strings.Contains(r, `"outcome":"pass"`) || !strings.Contains(r, `"decisions":["b.go: Every caller`) {
				t.Errorf("records: %s", r)
			}
			if again := p.hook("stop", nil); len(again) != 0 {
				t.Errorf("stopped again: %v", again)
			}
		})
	}
}

// Without a real file and a concrete case it is an opinion, so it stays a note.
func TestDecisionWithoutACaseIsANote(t *testing.T) {
	for name, decision := range map[string]string{"no case": noCase, "no such file": noFile} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, deciding("claude", "pass", decision, ""))
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if !strings.Contains(got["reason"], notesHeader) || !strings.Contains(got["reason"], "its own copy of the rate") ||
				!strings.HasSuffix(got["reason"], fixNotes) || strings.Contains(p.records(), `"decisions"`) {
				t.Fatalf("got %v", got)
			}
		})
	}
	p := setup(t, deciding("claude", "pass", empty, ""))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"}); !strings.HasSuffix(got["reason"], relayAsk) || strings.Contains(got["reason"], notesHeader) {
		t.Fatalf("an empty decision shows: %v", got)
	}
}

// The agent fixes the defect and the notes, and still leaves the decision to the user.
func TestDecisionWithADefectAndNotes(t *testing.T) {
	p := setup(t, deciding("claude", "defect", grounded, `"b.go: unclear name"`))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	for _, want := range []string{"under a name of its own", "A second currency", "b.go: unclear name", fixNotes} {
		if strings.Count(got["reason"], want) != 1 {
			t.Errorf("%q is not there once:\n%s", want, got["reason"])
		}
	}
	if got["decision"] != "block" || !strings.HasSuffix(got["reason"], decisionAsk) {
		t.Fatalf("got %v", got)
	}
	if !strings.Contains(got["shown"], "1 design decision for you") || !strings.Contains(got["shown"], "1 note on maintainability") {
		t.Errorf("the user sees:\n%s", got["shown"])
	}
}

// Each of two reviewers may raise one, and neither is lost.
func TestBothReviewersDecisionsAreKept(t *testing.T) {
	other := strings.Replace(grounded, "Every caller keeps", "The cache keeps", 1)
	p := setup(t, "case \"$*\" in *--sandbox*)\n"+deciding("codex", "pass", other, "")+"\n;;\n*)\n"+deciding("claude", "pass", grounded, "")+"\n;;\nesac")
	t.Setenv("STACKRUDDER_REVIEWER", "both")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	if !strings.Contains(got["reason"], "Every caller keeps") || !strings.Contains(got["reason"], "The cache keeps") || !strings.Contains(got["shown"], "2 design decisions for you") {
		t.Fatalf("got %v", got)
	}
}

// Tracked work that ends with a decision tells it now, not with the user's next message.
func TestDecisionAtTheEndOfTrackedWork(t *testing.T) {
	p := setup(t, deciding("claude", "pass", grounded, ""))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	p.write("b.go", "package a // B\n")
	if _, err := s.Done(1, "looked at it"); err != nil {
		t.Fatal(err)
	}
	p.ran("go test ./...", false)
	got := p.hook("stop", map[string]any{"last_assistant_message": "Done"})
	if got["decision"] != "block" || !strings.Contains(got["reason"], "tracked work finished") || !strings.Contains(got["reason"], decisionAsk) || !strings.Contains(got["reason"], memoryAsk) {
		t.Fatalf("got %v", got)
	}
}

// A reviewer that could not read the code says nothing about it, so the other one's result
// and decision count, whichever of them is the session's own.
func TestBlindReviewerDoesNotHideADecision(t *testing.T) {
	for _, own := range []string{"claude", "codex"} {
		t.Run(own, func(t *testing.T) {
			blind := strings.Replace(deciding("codex", "pass", strings.Replace(grounded, "Every caller keeps", "Unread code keeps", 1), ""), `"exit_code":0`, `"exit_code":1`, 1)
			p := setup(t, "case \"$*\" in *--sandbox*)\n"+blind+"\n;;\n*)\n"+deciding("claude", "pass", grounded, "")+"\n;;\nesac")
			t.Setenv(work.Client, own)
			t.Setenv("STACKRUDDER_REVIEWER", "both")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if !strings.Contains(got["reason"], "Every caller keeps") || strings.Contains(got["reason"], "Unread code keeps") {
				t.Fatalf("got %v", got)
			}
		})
	}
}

// A decision that became a note does not push out one of the reviewer's three.
func TestDemotedDecisionKeepsTheNotes(t *testing.T) {
	p := setup(t, deciding("claude", "pass", noCase, `"b.go: one","b.go: two","b.go: three"`))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	if !strings.Contains(got["reason"], "its own copy of the rate") || !strings.Contains(got["reason"], "b.go: three") {
		t.Fatalf("got %v", got)
	}
}
