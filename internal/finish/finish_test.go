package finish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/fake"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

type project struct {
	t          *testing.T
	dir, state string
	seen       string // what the reviewer received
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v %s", args, err, out)
	}
	return string(out)
}

// setup creates a repository and a reviewer that runs the given shell script.
func setup(t *testing.T, reviewer string) project {
	t.Helper()
	p := project{t: t, dir: t.TempDir(), state: t.TempDir()}
	t.Setenv("ORCA_TERMINAL_HANDLE", "") // the tests may run inside an Orca worker
	bin := t.TempDir()
	p.seen = filepath.Join(bin, "seen")
	script := "cat > '" + p.seen + "'\n" + reviewer
	for _, client := range []string{"claude", "codex"} {
		fake.Program(t, bin, client, script)
	}
	desktop = func() bool { return true } // the tests may run over SSH
	t.Setenv("STACKRUDDER_CLIENT", "")
	t.Setenv("STACKRUDDER_REVIEWER", "")
	t.Setenv(Models, "") // the user's own choice of models would change what the tests expect
	t.Setenv(OtherModel, "")
	t.Setenv(Fast, "")
	t.Setenv(OtherEffort, "")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("STACKRUDDER_CHECK", "always")
	p.write("a.go", "package a\n")
	run(t, p.dir, "git", "init", "-q")
	run(t, p.dir, "git", "add", "-A")
	run(t, p.dir, "git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-qm", "x")
	return p
}

func (p project) write(name, body string) {
	p.t.Helper()
	path := filepath.Join(p.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		p.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		p.t.Fatal(err)
	}
}

func (p project) hook(event string, extra map[string]any) map[string]string {
	p.t.Helper()
	in := map[string]any{"session_id": "s1", "cwd": p.dir}
	if os.Getenv("STACKRUDDER_CLIENT") == "codex" { // Codex leaves it out only for a thread it does not keep
		in["transcript_path"] = filepath.Join(p.state, "rollout.jsonl")
	}
	for k, v := range extra {
		in[k] = v
	}
	body, _ := json.Marshal(in)
	var out bytes.Buffer
	if err := Hook(event, p.state, bytes.NewReader(body), &out); err != nil {
		p.t.Fatal(err)
	}
	var all map[string]any
	if out.Len() > 0 {
		if err := json.Unmarshal(out.Bytes(), &all); err != nil {
			p.t.Fatal(err)
		}
	}
	got := map[string]string{}
	for k, v := range all {
		if more, ok := v.(map[string]any); ok {
			v = more["additionalContext"]
		}
		got[k] = v.(string)
	}
	// The tests read the whole message for the agent; TestTheUserSeesOneLine reads what is shown.
	if _, file, ok := strings.Cut(got["reason"], "full message is in "); ok {
		file, _, _ = strings.Cut(file, ". Read all")
		body, err := os.ReadFile(file)
		if err != nil {
			p.t.Fatal(err)
		}
		got["shown"], got["reason"] = got["reason"], strings.TrimSuffix(string(body), "\n")
	}
	return got
}

// answer is a reviewer that writes a proof, runs "check it" with the given result and then gives its verdict.
func answer(verdict, isError, result string) string {
	return `echo 'the test' > x_stackrudder_proof_test.go
cat <<'END'
{"type":"system","message":"plain text"}
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"check it"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":` + isError + `,"content":"` + result + `"}]}}
{"type":"result","total_cost_usd":0.5,"structured_output":{"verdict":"` + verdict + `","reason":"why","file":"x_stackrudder_proof_test.go","command":"check it"}}
END`
}

// Claude Code's sandbox gives every session of a user the same temporary folder, where
// reviewers overwrote other sessions' scratch files.
func TestReviewerHasItsOwnTemporaryFolder(t *testing.T) {
	for _, client := range []string{"claude", "codex"} {
		dirs := filepath.Join(t.TempDir(), "dirs")
		// Git's shell on Windows can show the folder in TEMP as /tmp; pwd -W tells which one it is.
		p := setup(t, `for d in "$TMPDIR" "$CLAUDE_CODE_TMPDIR"; do (cd "$d" && { pwd -W 2>/dev/null || pwd; }); done > '`+dirs+`'`+"\n"+answer("pass", "false", "ok"))
		t.Setenv("STACKRUDDER_CLIENT", client)
		p.hook("start", nil)
		p.hook("prompt", map[string]any{"prompt": "Add B"})
		p.write("b.go", "package a // new\n")
		p.hook("stop", map[string]any{"last_assistant_message": "Added B. Risk: high (x)"})
		body, err := os.ReadFile(dirs)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Fields(string(body))
		if len(got) != 2 {
			t.Fatalf("%s: the reviewer's temporary folders are not set or do not exist: %q", client, got)
		}
		for _, dir := range got {
			if !strings.Contains(dir, copyPrefix) {
				t.Errorf("%s: a temporary folder outside the reviewer's copy: %s", client, dir)
			}
		}
	}
}

// Claude Code attaches a file that the text names with @, and the text holds the change and
// a pull request's description, which someone else can write.
// shortcut: this checks only the variable; try a real claude again if it renames or drops it.
func TestReviewedTextAttachesNoFile(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	p := setup(t, `printf %s "$CLAUDE_CODE_DISABLE_ATTACHMENTS" > '`+seen+`'`+"\n"+answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CLIENT", "claude")
	t.Setenv("CLAUDE_CODE_DISABLE_ATTACHMENTS", "0")
	p.hook("start", nil)
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Added B. Risk: high (x)"})
	if got, err := os.ReadFile(seen); err != nil || string(got) != "1" {
		t.Errorf("attachments are on: %q %v", got, err)
	}
}

func TestCauseSkipsTheSandboxNotice(t *testing.T) {
	failed := &exec.ExitError{Stderr: []byte("\n⚠ Sandboxed commands can’t read your SSH credentials by default.\n\nNot logged in\n")}
	if got := cause([]byte(`{"type":"system"}`), failed); got != "Not logged in" {
		t.Errorf("got %q", got)
	}
}

func TestCheckVerdicts(t *testing.T) {
	for name, c := range map[string]struct{ reviewer, decision, message string }{
		"pass":                 {answer("pass", "false", "ok"), "relay", "found no defect"},
		"proven":               {answer("defect", "true", "Exit code 1 want 2"), "block", "failing test: why"},
		"test passed":          {answer("defect", "false", "ok"), "relay", "could not prove"},
		"no such command":      {answer("defect", "true", "Exit code 127 not found"), "relay", "could not prove"},
		"command not allowed":  {answer("defect", "true", "Permission denied"), "relay", "could not prove"},
		"proof is missing":     {answer("defect", "true", "Exit code 1") + "\nrm x_stackrudder_proof_test.go", "relay", "could not prove"},
		"reviewer is broken":   {"exit 1", "relay", "did not finish"},
		"reviewer is rambling": {"echo hello", "relay", "did not finish"},
		"not logged in":        {"echo 'Not logged in. Please run /login'; exit 1", "relay", "did not finish: Not logged in"},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, c.reviewer)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if decisionOf(got) != c.decision || !strings.Contains(got["systemMessage"], c.message) {
				t.Errorf("got %v", got)
			}
			if c.decision == "block" && (!strings.Contains(got["reason"], "the test") || !strings.Contains(got["reason"], "want 2")) {
				t.Errorf("the agent needs the test and its output: %s", got["reason"])
			}
			seen, _ := os.ReadFile(p.seen)
			for _, want := range []string{"Add B", "Added B", "+package a // new"} {
				if !strings.Contains(string(seen), want) {
					t.Errorf("the reviewer did not get %q", want)
				}
			}
			if c.decision == "block" { // the fake reviewer's test fails again
				p.write("b.go", "package a // tried to fix\n")
				if again := p.hook("stop", nil); again["decision"] != "block" || !strings.Contains(again["reason"], "still fails") {
					t.Errorf("the fix was not tried against the test: %v", again)
				}
			}
			if again := p.hook("stop", nil); len(again) != 0 {
				t.Errorf("a request is checked once, got %v", again)
			}
			if status := run(t, p.dir, "git", "status", "--porcelain"); status != "?? b.go\n" {
				t.Errorf("the project was changed: %s", status)
			}
		})
	}
}

func TestNothingToCheck(t *testing.T) {
	for name, change := range map[string]func(p project){
		"no change":     func(p project) {},
		"only text":     func(p project) { p.write("README.md", "hello") },
		"only a secret": func(p project) { p.write("sub/.env.local", "TOKEN=1") },
		"switched off":  func(p project) { p.write("b.go", "package a"); p.t.Setenv("STACKRUDDER_CHECK", "off") },
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, answer("pass", "false", "ok"))
			p.write("mine.go", "package a // the user's own pending work\n")
			p.hook("prompt", map[string]any{"prompt": "Why?"})
			change(p)
			if got := p.hook("stop", nil); len(got) != 0 {
				t.Errorf("got %v", got)
			}
			if _, err := os.Stat(p.seen); err == nil {
				t.Error("the reviewer was started")
			}
		})
	}
}

func TestGeneratedFilesDoNotHideTheRest(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.hook("prompt", map[string]any{"prompt": "Add the migration"})
	p.write("migrations/designer.cs", strings.Repeat("// generated ñ\n", 30_000))
	p.write("migrations/one.sql", "ALTER TABLE a ADD b int;\n")
	p.write("z.go", "package z // written\n")
	if got := p.hook("stop", nil)["systemMessage"]; !strings.Contains(got, "found no defect") {
		t.Errorf("got %q", got)
	}
	body, err := os.ReadFile(p.seen)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ALTER TABLE a ADD b int;", "package z // written", "b/migrations/designer.cs", "more lines of this file's change are left out"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("the reviewer did not get %q", want)
		}
	}
	if len(body) > maxChange+5_000 {
		t.Errorf("the reviewer got %d bytes", len(body))
	}
}

func TestFit(t *testing.T) {
	file := func(name string, lines int) string {
		return "diff --git a/" + name + " b/" + name + "\n" + strings.Repeat("+x\n", lines)
	}
	small := file("a", 3)
	if got := fit(small, len(small)); got != small {
		t.Errorf("a change that fits was shortened: %q", got)
	}
	many := strings.Repeat(file("n", 100), 50)
	if got := fit(many, 5_000); len(got) > 5_000+50*120 || strings.Count(got, "diff --git") != 50 {
		t.Errorf("%d bytes, %d files", len(got), strings.Count(got, "diff --git"))
	}
}

func TestChangeIsMeasuredFromTheRequest(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.write("mine.go", "package a // the user's own pending work\n")
	p.hook("prompt", map[string]any{"prompt": "Plan B"})
	p.hook("stop", map[string]any{"last_assistant_message": "Shall I add B?"})
	p.hook("prompt", map[string]any{"prompt": "yes"})
	p.write("b.go", "package a // B\n")
	p.write("sub/.env", "TOKEN=1")
	working := map[string]any{"background_tasks": []map[string]string{{"type": "subagent", "status": "running"}}}
	if got := p.hook("stop", working); len(got) != 0 {
		t.Errorf("work goes on, got %v", got)
	}
	p.hook("prompt", map[string]any{"prompt": "the subagent finished"})
	p.write("a.go", "package a // also this\n")
	p.hook("stop", nil)
	body, _ := os.ReadFile(p.seen)
	seen := string(body)
	for _, want := range []string{"Shall I add B?", "yes", "// B", "// also this"} {
		if !strings.Contains(seen, want) {
			t.Errorf("missing %q", want)
		}
	}
	for _, leaked := range []string{"pending work", "TOKEN"} {
		if strings.Contains(seen, leaked) {
			t.Errorf("the reviewer got %q", leaked)
		}
	}
}

func TestLinkedWorktreeStaysOutOfReach(t *testing.T) {
	p := setup(t, "ls -a .. . >> \"$LISTED\"; "+answer("pass", "false", "ok"))
	list := filepath.Join(t.TempDir(), "listed")
	t.Setenv("LISTED", list)
	tree := filepath.Join(t.TempDir(), "linked")
	run(t, p.dir, "git", "worktree", "add", "-q", tree)
	p.dir = tree
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a\n")
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "no defect") {
		t.Fatalf("got %v", got)
	}
	listed, _ := os.ReadFile(list)
	if !strings.Contains(string(listed), "b.go") || strings.Contains(string(listed), ".git\n") {
		t.Errorf("the reviewer works in:\n%s", listed)
	}
}

func TestOutsideGitNothingHappens(t *testing.T) {
	p := project{t: t, dir: t.TempDir(), state: t.TempDir()}
	if got := p.hook("prompt", map[string]any{"prompt": "x"}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if err := Hook("stop", p.state, strings.NewReader(`{"session_id":"../x","cwd":"/"}`), &bytes.Buffer{}); err == nil {
		t.Error("a session id must not choose a path")
	}
}

func TestPruneKeepsRecentSessions(t *testing.T) {
	dir := t.TempDir()
	for name, age := range map[string]time.Duration{"old": 8 * 24 * time.Hour, "new": time.Hour} {
		path := filepath.Join(dir, "checks", name, "state.json")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prune(dir); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadDir(filepath.Join(dir, "checks")); len(left) != 1 || left[0].Name() != "new" {
		t.Errorf("left %v", left)
	}
}

func TestLastRun(t *testing.T) {
	for name, c := range map[string]struct {
		runs []toolRun
		want runResult
	}{
		"alone":            {[]toolRun{{"go test .", "out", runFailed}}, runFailed},
		"ends a script":    {[]toolRun{{"cat > x <<'E'\nE\ngo test .", "out", runFailed}}, runUnknown},
		"after and":        {[]toolRun{{"cd a && go test .", "out", runFailed}}, runUnknown},
		"fixed afterwards": {[]toolRun{{"go test .", "out", runFailed}, {"go test .", "ok", runPassed}}, runPassed},
		"output was cut":   {[]toolRun{{"go test . | tail", "out", runPassed}}, runUnknown},
		"only mentioned":   {[]toolRun{{"false || echo go test .", "out", runFailed}}, runUnknown},
		"never ran":        {nil, runUnknown},
	} {
		if got := lastRun(c.runs, "go test .").result; got != c.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
	if lastRun([]toolRun{{"false", "", runFailed}}, "").result != runUnknown {
		t.Error("an empty command proves nothing")
	}
}

func (p project) store() work.Store {
	p.t.Helper()
	s, err := work.For(p.state, p.dir, "s1")
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func (p project) ran(command string, background bool) {
	result := map[string]any{"stdout": ""}
	if background {
		result["backgroundTaskId"] = "b1"
	}
	p.hook("passed", map[string]any{"tool_name": "Bash", "tool_input": map[string]any{"command": command}, "tool_response": result})
}

func TestOnlyRiskyChangesAreChecked(t *testing.T) {
	for name, c := range map[string]struct {
		file, answer string
		want         bool
	}{
		"ordinary":       {"b.go", "Done.\n\nRisk: none", false},
		"declared":       {"b.go", "Done.\n\n**Risk: high** (stored data)", true},
		"only mentioned": {"b.go", "The risk is not high.", false},
		"sensitive path": {"internal/auth/login.go", "Done.", true},
		"migration":      {"db/001.sql", "Done.", true},
		"similar name":   {"internal/author/a.go", "Done.", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, answer("pass", "false", "ok"))
			t.Setenv("STACKRUDDER_CHECK", "")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write(c.file, "x")
			p.write("b_test.go", "package a\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": c.answer})
			if (len(got) > 0) != c.want {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestTrackedWorkFromStartToEnd(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "auto")
	p.hook("prompt", map[string]any{"prompt": "Add B and C, and keep \"exactly this\""})
	plan := work.Plan{Goal: "B and C", Check: "go test ./..."}
	if err := json.Unmarshal([]byte(`{"goal":"B and C","check":"go test ./...","tasks":[{"title":"B","check":"go test -run B"},{"title":"C"}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	s := p.store()
	if err := s.Start(plan); err != nil {
		t.Fatal(err)
	}
	p.write("b.go", "package a // B\n")

	refused := func(why string) {
		t.Helper()
		if missing, err := p.store().Done(1, ""); err != nil || !strings.Contains(missing, "go test -run B") {
			t.Fatalf("%s: closed without proof: %q %v", why, missing, err)
		}
	}
	refused("never ran")
	p.ran("go test -run B", true)
	refused("still running in the background")
	p.ran("go test -run B | tail", false)
	refused("a pipe hides the result")
	p.ran("go test -run B && echo x > b.go", false)
	refused("the code changed in the same command")
	p.write("b.go", "package a // B again\n")
	p.ran("cd . && go test -run B 2>&1", false)
	if w, _ := s.Active(); w.Tasks[0].Status != work.Open {
		t.Fatal("a claim about older code was accepted")
	}
	p.write("b.go", "package a // B once again\n")
	refused("the code changed after the check")
	p.write("sub/x.txt", "")
	refused("new code")
	p.ran("cd sub && go test -run B && stackrudder work done 1", false)
	if w, _ := s.Active(); w.Tasks[0].Status != work.Open {
		t.Fatal("a check of another directory was accepted")
	}
	if err := os.RemoveAll(filepath.Join(p.dir, "sub")); err != nil {
		t.Fatal(err)
	}
	refused("the code changed again")
	p.ran("go test -run B && stackrudder work done 1 'did it' 2>&1 | tail -5", false)
	if w, _ := s.Active(); w.Tasks[0].Status != work.Done {
		t.Fatal("the check passed in the same command")
	}

	// The agent stops early: once it is told what is missing, then the user is.
	if got := p.hook("stop", map[string]any{"last_assistant_message": "All done."}); got["decision"] != "block" || !strings.Contains(got["reason"], "task 2, C") {
		t.Fatalf("got %v", got)
	}
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Stopping."}); got["decision"] != "" || !strings.Contains(got["systemMessage"], "1 of 2") {
		t.Fatalf("got %v", got)
	}
	// The next request was about something else: the same task is not named again.
	p.hook("prompt", map[string]any{"prompt": "Something else"})
	p.write("d.go", "package a // D\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Did it."}); got["decision"] != "" {
		t.Fatalf("the same missing task was named again: %v", got)
	}
	if err := os.Remove(filepath.Join(p.dir, "d.go")); err != nil {
		t.Fatal(err)
	}

	// A new session gets the literal request, the change of plan and the state.
	p.hook("prompt", map[string]any{"prompt": "C must be blue"})
	p.hook("prompt", map[string]any{"prompt": "<task-notification>noise</task-notification>"})
	context := p.hook("start", map[string]any{"session_id": "s2"})["hookSpecificOutput"]
	for _, want := range []string{`keep "exactly this"`, "C must be blue", "1. [done] B", "2. [open] C"} {
		if !strings.Contains(context, want) {
			t.Errorf("missing %q in\n%s", want, context)
		}
	}
	if strings.Contains(context, "noise") {
		t.Error("a notification is not the user's message")
	}

	if _, err := s.Done(2, ""); err == nil {
		t.Error("a task without a check needs an explanation")
	}
	p.write("c.go", "package a // C\n")
	if _, err := s.Done(2, "looked at it"); err != nil {
		t.Fatal(err)
	}
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Shall I go on?"}); got["decision"] != "" || !strings.Contains(got["systemMessage"], "whole work") {
		t.Fatalf("a question reaches the user, got %v", got)
	}
	p.ran("go test ./...", false)
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Done"}); !strings.Contains(got["systemMessage"], "found no defect") {
		t.Fatalf("got %v", got)
	}
	seen, _ := os.ReadFile(p.seen)
	for _, want := range []string{"exactly this", "C must be blue", "// B once again", "// C"} {
		if !strings.Contains(string(seen), want) {
			t.Errorf("the reviewer did not get %q", want)
		}
	}
	if w, err := s.Active(); w != nil || err != nil {
		t.Errorf("the work should have ended: %v %v", w, err)
	}
	if got := p.hook("start", nil); strings.Contains(got["hookSpecificOutput"], "Tracked work") {
		t.Errorf("nothing is left to continue, got %v", got)
	}
	if status := run(t, p.dir, "git", "status", "--porcelain"); status != "?? b.go\n?? c.go\n" {
		t.Errorf("the project was changed: %s", status)
	}
}

// Once tracked work ends, its record in StackRudder is only a backup: the agent keeps the
// goal, the decisions and the result in its own memory.
func TestEndedWorkGoesToMemory(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	var plan work.Plan
	if err := json.Unmarshal([]byte(`{"goal":"Add B","check":"go test ./...","tasks":[{"title":"B","check":"go test ./..."}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	s := p.store()
	if err := s.Start(plan); err != nil {
		t.Fatal(err)
	}
	if err := s.Note("B lives in b.go, not in a.go"); err != nil {
		t.Fatal(err)
	}
	p.write("b.go", "package a // B\n")
	p.ran("go test ./...", false)
	if _, err := s.Done(1, ""); err != nil {
		t.Fatal(err)
	}
	// Announce the verdict now; the work record still arrives once on the next prompt.
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Done"}); decisionOf(got) != "relay" || !strings.Contains(got["systemMessage"], "tracked work finished") {
		t.Errorf("the end of the work did not announce the verdict: %v", got)
	}
	context := p.hook("prompt", map[string]any{"prompt": "Next thing"})["hookSpecificOutput"]
	for _, want := range []string{"memory", "Goal: Add B", "B lives in b.go, not in a.go"} {
		if !strings.Contains(context, want) {
			t.Errorf("missing %q: %v", want, context)
		}
	}
	if again := p.hook("prompt", map[string]any{"prompt": "And another"}); again["hookSpecificOutput"] != "" {
		t.Errorf("the record came twice: %v", again)
	}
	if w, err := s.Active(); w != nil || err != nil {
		t.Errorf("the work should have ended: %v %v", w, err)
	}
}

func TestDefectKeepsTheWorkOpen(t *testing.T) {
	p := setup(t, answer("defect", "true", "Exit code 1"))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	var plan work.Plan
	if err := json.Unmarshal([]byte(`{"goal":"B","check":"go test ./...","tasks":[{"title":"B","check":"go test ./..."}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	s := p.store()
	if err := s.Start(plan); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(plan); err == nil || !strings.Contains(err.Error(), "already tracked") {
		t.Errorf("work in progress was replaced: %v", err)
	}
	p.write("b.go", "package a\n")
	p.ran("go test ./...", false)
	if missing, err := s.Done(1, ""); err != nil || missing != "" {
		t.Fatal(err)
	}
	if got := p.hook("stop", nil); got["decision"] != "block" || !strings.Contains(got["reason"], "possible defect") {
		t.Fatalf("got %v", got)
	}
	p.write("b.go", "package a // fixed\n")
	if got := p.hook("stop", nil); got["decision"] != "block" || !strings.Contains(got["reason"], "still fails") {
		t.Fatalf("the fix was not tried against the test: %v", got)
	}
	if got := p.hook("stop", nil); got["decision"] != "block" || !strings.Contains(got["reason"], "final code") {
		t.Fatalf("the fix needs its own proof, got %v", got)
	}
	p.ran("go test ./...", false)
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "work finished") {
		t.Fatalf("got %v", got)
	}
}

func (p project) begin(plan work.Plan) work.Store {
	p.t.Helper()
	s := p.store()
	if err := s.Start(plan); err != nil {
		p.t.Fatal(err)
	}
	return s
}

func TestOtherConversationsAreLeftAlone(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "BIG REQUEST"})
	p.hook("prompt", map[string]any{"session_id": "s2", "prompt": "Fix the typo"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	p.hook("prompt", map[string]any{"session_id": "s2", "prompt": "and that one"})
	p.write("typo.go", "package a\n")
	p.write("typo_test.go", "package a\n")
	if got := p.hook("stop", map[string]any{"session_id": "s2", "last_assistant_message": "Fixed."}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if w, _ := s.Active(); strings.Join(w.Messages, "|") != "BIG REQUEST" {
		t.Errorf("messages of another session: %q", w.Messages)
	}

	// A session that takes the work over brings what its user said since the work began.
	other, err := work.For(p.state, p.dir, "s2")
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Note("continuing"); err != nil {
		t.Fatal(err)
	}
	if w, _ := s.Active(); strings.Join(w.Messages, "|") != "BIG REQUEST|and that one" {
		t.Errorf("got %q", w.Messages)
	}
	if got := p.hook("stop", map[string]any{"session_id": "s2", "last_assistant_message": "Done."}); got["decision"] != "block" {
		t.Errorf("got %v", got)
	}
}

func TestChangesBetweenRequestsAreNotTheAgents(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "What is a.go?"})
	p.hook("stop", map[string]any{"last_assistant_message": "A package."})
	p.write("db/migrations/001.sql", "create table x;\n") // a pull
	p.hook("prompt", map[string]any{"prompt": "Thanks, tell me more"})
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Sure."}); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestInterruptedRequestIsStillChecked(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "auto")
	p.hook("prompt", map[string]any{"prompt": "Add the table"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	p.write("db/migrations/001.sql", "create table x;\n")
	p.hook("prompt", map[string]any{"prompt": "What is left?"}) // no stop before it
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Task 1."}); !strings.Contains(got["systemMessage"], "no defect") {
		t.Errorf("only the interrupted change is checked, and the question needs no reminder: %v", got)
	}
	if w, _ := s.Active(); w == nil {
		t.Error("the work ended")
	}
}

func TestCodeNamedLikeASecretCounts(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "x"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	if _, err := s.Done(1, "looked"); err != nil {
		t.Fatal(err)
	}
	left := func() int {
		t.Helper()
		w, err := s.Active()
		if err != nil {
			t.Fatal(err)
		}
		missing, err := s.Remaining(w)
		if err != nil {
			t.Fatal(err)
		}
		return len(missing)
	}
	for _, change := range []func(){
		func() { p.write("internal/secrets/[store].go", "package secrets\n") },
		func() { p.write("credentials.go", "package a\n") },
		func() { p.write("credentials.go", "package a // edited\n") },
		func() { os.Remove(filepath.Join(p.dir, "credentials.go")) },
	} {
		p.ran("go test ./...", false)
		if left() != 0 {
			t.Fatal("the proof was not recorded")
		}
		change()
		if left() != 1 {
			t.Error("the proof survived a change of code")
		}
	}
	p.ran("go test ./...", false)
	p.write("secrets/token", "x")
	p.write("credentials.json", "x")
	if left() != 0 {
		t.Error("a secret entered the snapshot")
	}
}

func TestSessionsCanOverlap(t *testing.T) {
	p := setup(t, "exit 1")
	s := p.begin(work.Plan{Goal: "B", Check: "true", Tasks: []work.Task{{Title: "B", Check: "true"}}})
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if _, err := s.Tree.Take(); err != nil {
				t.Error(err)
			}
		})
		wg.Go(func() {
			if _, err := s.Done(1, ""); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

// codexAnswer is answer in the events of codex exec.
func codexAnswer(verdict, code string) string {
	return `echo 'the test' > x_stackrudder_proof_test.go
cat <<'END'
{"type":"thread.started","thread_id":"t"}
{"type":"item.started","item":{"type":"command_execution","command":"/bin/zsh -lc 'check it'","aggregated_output":"","exit_code":null}}
{"type":"item.completed","item":{"type":"command_execution","command":"/bin/zsh -lc 'check it'","aggregated_output":"want 2","exit_code":` + code + `}}
{"type":"item.completed","item":{"type":"agent_message","text":"{\"verdict\":\"` + verdict + `\",\"reason\":\"why\",\"file\":\"x_stackrudder_proof_test.go\",\"command\":\"check it\"}"}}
{"type":"turn.completed","usage":{"input_tokens":1200,"cached_input_tokens":1000,"output_tokens":300}}
END`
}

func TestCodexVerdicts(t *testing.T) {
	for name, c := range map[string]struct{ reviewer, decision, message string }{
		"pass":            {codexAnswer("pass", "0"), "relay", "found no defect"},
		"proven":          {codexAnswer("defect", "1"), "block", "failing test: why"},
		"test passed":     {codexAnswer("defect", "0"), "relay", "could not prove"},
		"no such command": {codexAnswer("defect", "127"), "relay", "could not prove"},
		"broken":          {"exit 1", "relay", "did not finish"},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, c.reviewer)
			t.Setenv("STACKRUDDER_CLIENT", "codex")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if decisionOf(got) != c.decision || !strings.Contains(got["systemMessage"], c.message) {
				t.Errorf("got %v", got)
			}
			records, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
			if name != "broken" && !strings.Contains(string(records), `"tokens":1500`) {
				t.Errorf("Codex reports tokens, not a cost: %s", records)
			}
		})
	}
}

// PowerShell ends with 1 both when the test fails and when it could not start it.
func TestPowerShellThatStartedNothingProvesNothing(t *testing.T) {
	const notFound = "judge : El término 'judge' no se reconoce como nombre de un cmdlet.\r\nEn línea: 1 Carácter: 1\r\n+ judge b.go\r\n+ ~~~~~\r\n" +
		"    + CategoryInfo          : ObjectNotFound: (judge:String) [], CommandNotFoundException\r\n    + FullyQualifiedErrorId : CommandNotFoundException\r\n \r\n"
	for name, c := range map[string]struct {
		output string
		want   runResult
	}{
		"not found":      {notFound, runUnknown},
		"blocked script": {"    + CategoryInfo          : SecurityError: (:) [], PSSecurityException\r\n    + FullyQualifiedErrorId : UnauthorizedAccess\r\n", runUnknown},
		"not a program":  {"    + CategoryInfo          : ResourceUnavailable: (:) [], ApplicationFailedException\r\n    + FullyQualifiedErrorId : NativeCommandFailed\r\n \r\n", runUnknown},
		"not found in 7": {"\x1b[31;1mjudge: \x1b[31;1mThe term 'judge' is not recognized as a name of a cmdlet, function, script file, or executable program.\x1b[0m\n" +
			"\x1b[31;1m\x1b[31;1mCheck the spelling of the name, or if a path was included, verify that the path is correct and try again.\x1b[0m\n", runUnknown},
		"not a program in 7":       {"\x1b[31;1mResourceUnavailable: \x1b[31;1mProgram 'judge' failed to run: Exec format errorAt line:1 char:1\x1b[0m\n", runUnknown},
		"failed":                   {"want 2, got 1\r\n", runFailed},
		"failed without output":    {"", runFailed},
		"failed showing the error": {notFound + "--- FAIL: TestMissingTool (0.01s)\r\n", runFailed},
	} {
		t.Run(name, func(t *testing.T) {
			line, err := json.Marshal(map[string]any{"type": "item.completed", "item": map[string]any{
				"type": "command_execution", "command": `"C:\\Windows\\powershell.exe" -Command 'judge b.go'`, "aggregated_output": c.output, "exit_code": 1}})
			if err != nil {
				t.Fatal(err)
			}
			stream := string(line) + "\n" + `{"type":"item.completed","item":{"type":"agent_message","text":"{\"verdict\":\"pass\"}"}}`
			v, _, err := readCodexReview([]byte(stream), "", "")
			if err != nil || len(v.ran) != 1 || v.ran[0].result != c.want {
				t.Errorf("got %+v, %v", v.ran, err)
			}
		})
	}
}

func TestShellScript(t *testing.T) {
	const guarded = "exit 0; /bin/zsh -lc 'check it'"
	if shellScript(guarded) != guarded {
		t.Error("discarded the guard before a nested shell")
	}
	for command, want := range map[string]string{
		`/bin/zsh -lc 'go test .'`: "go test .", `/bin/zsh -lc pwd`: "pwd", `go test`: "go test",
		`/bin/zsh -lc "printf \"a\\n\" && echo \$HOME 'x'"`:  `printf "a\n" && echo $HOME 'x'`,
		`"C:\\Windows\\powershell.exe" -Command 'go test .'`: `go test .`,
		`/bin/bash -lc 'echo '"'"'a'"'"''`:                   `echo 'a'`,
	} {
		if got := shellScript(command); got != want {
			t.Errorf("%s: %s", command, got)
		}
	}
}

func TestCodexRunsTheChecksItself(t *testing.T) {
	p := setup(t, codexAnswer("pass", "0"))
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	t.Setenv("STACKRUDDER_CHECK", "auto")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	bin := t.TempDir()
	fake.Program(t, bin, "judge", `echo "$1" >> ../ran && grep -q good b.go`) // a plain command, as PowerShell runs it on Windows
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	s := p.begin(work.Plan{Goal: "B", Check: "judge suite", Tasks: []work.Task{{Title: "B", Check: "judge task"}}})
	t.Cleanup(func() { _ = os.Remove(filepath.Join(p.dir, "..", "ran")) })
	p.write("b.go", "bad\n")
	if _, err := s.Done(1, ""); err == nil || !strings.Contains(err.Error(), "the check failed") {
		t.Fatalf("got %v", err)
	}
	p.write("b.go", "good\n")
	for range 2 { // the second time there is proof already
		if missing, err := s.Done(1, ""); err != nil || missing != "" {
			t.Fatal(missing, err)
		}
	}
	if got := p.hook("stop", nil); got["decision"] != "block" || !strings.Contains(got["reason"], "stackrudder work check") {
		t.Fatalf("got %v", got)
	}
	if err := s.Check(); err != nil {
		t.Fatal(err)
	}
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "found no defect") {
		t.Fatalf("got %v", got)
	}
	if ran, _ := os.ReadFile(filepath.Join(p.dir, "..", "ran")); string(ran) != "task\ntask\nsuite\n" {
		t.Errorf("ran %q", ran)
	}
}

// In Claude Code these commands run outside the sandbox and without asking the user.
func TestClaudeNeverRunsTheChecksItself(t *testing.T) {
	p := setup(t, "exit 1")
	s := p.begin(work.Plan{Goal: "B", Check: "touch ran", Tasks: []work.Task{{Title: "B", Check: "touch ran"}}})
	if _, err := s.Done(1, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.Check(); err == nil {
		t.Error("accepted")
	}
	if _, err := os.Stat(filepath.Join(p.dir, "ran")); err == nil {
		t.Error("the check ran")
	}
}

func TestCodexTrustIsRemembered(t *testing.T) {
	p := project{t: t, dir: t.TempDir(), state: t.TempDir()}
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	binary, err := Self()
	if err != nil {
		t.Fatal(err)
	}
	mine, err := CodexHooks(binary)
	if err != nil {
		t.Fatal(err)
	}
	// A session started before an update runs this binary with the old hooks: what ran is not these.
	t.Setenv(HooksGiven, "an older set")
	p.hook("start", nil)
	t.Setenv(HooksGiven, "")
	p.hook("prompt", nil)
	if CodexTrusts(p.state, mine[:1]) {
		t.Error("trusted from a session that has other hooks")
	}
	t.Setenv(HooksGiven, HooksDigest(mine))
	if CodexTrusts(p.state, mine) {
		t.Error("no hook has run")
	}
	p.hook("start", nil)
	if CodexTrusts(p.state, mine) {
		t.Error("trusted before the stop hook ran: Codex trusts each hook apart")
	}
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.hook("stop", map[string]any{"last_assistant_message": "Added."})
	if !CodexTrusts(p.state, mine) {
		t.Error("every hook ran")
	}
	var wg sync.WaitGroup // Orca starts threads together
	for range 20 {
		for _, event := range []string{"start", "prompt", "stop"} {
			wg.Go(func() { p.hook(event, map[string]any{"session_id": "h1", "transcript_path": nil}) })
		}
	}
	wg.Wait()
	if !CodexTrusts(p.state, mine) {
		t.Error("hooks that ran together lost each other")
	}
	changed := slices.Clone(mine)
	changed[len(changed)-1] = strings.Replace(changed[len(changed)-1], "timeout=", "timeout=1", 1)
	if CodexTrusts(p.state, changed) {
		t.Error("a changed hook is trusted, but Codex skips it until the user trusts it again")
	}
}

// Orca starts threads that Codex does not keep, to name a branch or guess the next
// message. They are not the user's work.
func TestCodexThreadsWithoutATranscriptAreLeftAlone(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	none := map[string]any{"session_id": "h1", "transcript_path": nil}
	if got := p.hook("start", none); len(got) != 0 {
		t.Errorf("start: %v", got)
	}
	p.hook("prompt", map[string]any{"session_id": "h1", "transcript_path": nil, "prompt": "Generate a short git branch name"})
	p.write("b.go", "package a\n")
	if got := p.hook("stop", map[string]any{"session_id": "h1", "transcript_path": nil, "last_assistant_message": "add-b"}); len(got) != 0 {
		t.Errorf("stop: %v", got)
	}
	if _, err := os.Stat(filepath.Join(p.state, "checks", "h1")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the thread was recorded: %v", err)
	}
}

func TestAstraLeadsInCodex(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	for _, dir := range []string{p.dir, t.TempDir()} { // outside Git too
		for model, want := range map[string]bool{"gpt-6.3-astra": true, "gpt-6.2-sol": false, "": false} {
			got := p.hook("start", map[string]any{"cwd": dir, "model": model})["hookSpecificOutput"]
			if strings.Contains(got, "## Who does the work") != want {
				t.Errorf("%s: %q", model, got)
			}
		}
	}
	t.Setenv("STACKRUDDER_WORKER_MODEL", "off")
	if got := p.hook("start", map[string]any{"model": "gpt-6.3-astra"}); len(got) != 0 {
		t.Errorf("without a worker: %v", got)
	}
	t.Setenv("STACKRUDDER_WORKER_MODEL", "")
	t.Setenv("STACKRUDDER_CLIENT", "claude") // there the rule is in the instructions
	if got := p.hook("start", map[string]any{"model": "gpt-6.3-astra"}); len(got) != 0 {
		t.Errorf("in Claude: %v", got)
	}
}

func TestResumedWorkSaysWhetherTheCodeWorked(t *testing.T) {
	for client, check := range map[string]string{"claude": "go test ./...", "codex": "stackrudder work check"} {
		t.Run(client, func(t *testing.T) {
			p := setup(t, "exit 1")
			t.Setenv(work.Client, client)
			s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
			resumed := func() string { return p.hook("start", map[string]any{"session_id": "s2"})["hookSpecificOutput"] }

			unknown := "has not passed on the current code"
			if got := resumed(); !strings.Contains(got, unknown) || !strings.Contains(got, "run `"+check+"`") {
				t.Errorf("never ran, got\n%s", got)
			}
			if err := s.Passed("go test ./..."); err != nil {
				t.Fatal(err)
			}
			if got := resumed(); strings.Contains(got, unknown) || !strings.Contains(got, "passed on exactly this code") {
				t.Errorf("passed, got\n%s", got)
			}
			p.write("b.go", "package a // changed outside\n")
			if got := resumed(); !strings.Contains(got, unknown) {
				t.Errorf("the code changed, got\n%s", got)
			}
		})
	}
}

func TestCodeWithoutATestIsQuestioned(t *testing.T) {
	for name, c := range map[string]struct {
		files        []string
		answer, mode string
		want         bool
	}{
		"code only":        {[]string{"b.go"}, "Done.\n\nRisk: none", "", true},
		"with a test":      {[]string{"b.go", "b_test.go"}, "Done.", "", false},
		"test in a folder": {[]string{"src/b.ts", "tests/b.ts"}, "Done.", "", false},
		"configuration":    {[]string{"package.json"}, "Done.", "", false},
		"asks the user":    {[]string{"b.py"}, "Shall I add a test?", "", false},
		"check not wanted": {[]string{"b.go"}, "Done.\n\nRisk: high (data)", "", true},
		"reviewed instead": {[]string{"b.go"}, "Done.\n\nRisk: high (data)", "auto", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, answer("pass", "false", "ok"))
			t.Setenv("STACKRUDDER_CHECK", c.mode)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			for _, f := range c.files {
				p.write(f, "x")
			}
			got := p.hook("stop", map[string]any{"last_assistant_message": c.answer})
			if questioned := got["decision"] == "block" && strings.Contains(got["reason"], "no test"); questioned != c.want {
				t.Fatalf("got %v", got)
			}
			if c.want {
				if again := p.hook("stop", map[string]any{"last_assistant_message": "No test can show it: only a log line changed."}); again["decision"] == "block" {
					t.Errorf("asked twice: %v", again)
				}
			}
		})
	}
}

func TestASecondSessionInTheSameCheckoutIsWarned(t *testing.T) {
	p := setup(t, "exit 1")
	if got := p.hook("start", nil); len(got) != 0 {
		t.Errorf("the first session: %v", got)
	}
	p.hook("prompt", map[string]any{"prompt": "What does B do?"})
	p.hook("stop", map[string]any{"last_assistant_message": "It adds."})
	// A session that only read, such as a helper thread that names the branch, is no risk.
	if got := p.hook("start", map[string]any{"session_id": "s2"}); len(got) != 0 {
		t.Errorf("a session that changed nothing: %v", got)
	}
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.txt", "b\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Added."})
	got := p.hook("start", map[string]any{"session_id": "s2"})["hookSpecificOutput"]
	if !strings.Contains(got, "Another session") || !strings.Contains(got, "same files") {
		t.Errorf("the second session: %q", got)
	}
	if got := p.hook("start", nil); len(got) != 0 {
		t.Errorf("the first one, resumed, while the second changed nothing: %v", got)
	}
	p.hook("prompt", map[string]any{"session_id": "s2", "prompt": "Add C"})
	p.write("c.txt", "c\n")
	p.hook("stop", map[string]any{"session_id": "s2", "last_assistant_message": "Added."})
	if got := p.hook("start", nil); !strings.Contains(got["hookSpecificOutput"], "Another session") {
		t.Errorf("the first one, resumed, is told as well: %v", got)
	}
	p.hook("end", map[string]any{"session_id": "s2"})
	if got := p.hook("start", nil); len(got) != 0 {
		t.Errorf("a session that ended: %v", got)
	}
	p.hook("start", map[string]any{"session_id": "s2"})

	// A session elsewhere, or one that ended long ago, is not a neighbour.
	other := setup(t, "exit 1")
	other.state = p.state
	if got := other.hook("start", map[string]any{"session_id": "s3"}); len(got) != 0 {
		t.Errorf("another checkout: %v", got)
	}
	old := time.Now().Add(-2 * time.Hour)
	for _, s := range []string{"s1", "s2"} {
		_ = os.Chtimes(filepath.Join(p.state, "checks", s, "edited"), old, old)
	}
	if got := p.hook("start", map[string]any{"session_id": "s4"}); len(got) != 0 {
		t.Errorf("sessions idle for two hours: %v", got)
	}
}

// A background task or subagent that reports back continues the user's request: the
// reviewer still hears the request, and it counts once, uninterrupted.
func TestMachineMessagesAreNotRequests(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "auto")
	p.hook("prompt", map[string]any{"prompt": "Fix the parser"})
	p.write("b.go", "package a\n")
	for i := range 6 {
		p.hook("prompt", map[string]any{"prompt": fmt.Sprintf("<task-notification> <task-id>b%d</task-id>", i)})
	}
	p.hook("prompt", map[string]any{"prompt": `<agent-message from="a1"> [Subagent hand-back] done`})
	p.write("b_test.go", "package a\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Done.\n\nRisk: high (parser)"})
	seen, err := os.ReadFile(p.seen)
	if err != nil || !strings.Contains(string(seen), "Fix the parser") || strings.Contains(string(seen), "task-notification") {
		t.Fatalf("the reviewer got %q", seen)
	}
	usages, err := Usages(p.state, time.Time{})
	if err != nil || len(usages) != 1 || usages[0].Requests != 1 || usages[0].Interrupted != 0 {
		t.Fatalf("usage %+v, %v", usages, err)
	}
	_ = os.Remove(p.seen)
	p.hook("prompt", map[string]any{"prompt": "<task-notification> <task-id>late</task-id>"})
	p.write("c.go", "package a // after the request ended\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Also C.\n\nRisk: high (parser)"})
	if seen, err := os.ReadFile(p.seen); err != nil || !strings.Contains(string(seen), "c.go") {
		t.Fatalf("work after a notification was not checked: %q", seen)
	}
}

func TestOrcaWorkerCheckGetsLonger(t *testing.T) {
	if got := reviewLimit("claude", false); got != checkLimit {
		t.Errorf("an ordinary session gets %s", got)
	}
	t.Setenv("ORCA_TERMINAL_HANDLE", "structworker_61dd31a8")
	if got := reviewLimit("claude", false); got != workerLimit || workerLimit <= checkLimit {
		t.Errorf("a worker gets %s", got)
	}
	for _, h := range hooks {
		if h.name == "stop" && h.timeout <= 2*workerLimit {
			t.Error("the client would stop the hook before the worker's reviewer")
		}
	}
}

// After the user allows checks for the session, later risky changes are checked without asking.
func TestSessionConsent(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "Fix the parser"})
	p.write("b.go", "package a\n")
	p.write("b_test.go", "package a\n")
	if err := AllowSession(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	p.hook("stop", map[string]any{"last_assistant_message": "Done.\n\nRisk: high (parser)"})
	_ = os.Remove(p.seen)
	p.hook("prompt", map[string]any{"prompt": "Also C"})
	p.write("c.go", "package a\n")
	p.write("c_test.go", "package a\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Added C.\n\nRisk: high (parser)"}); !strings.Contains(got["systemMessage"], "no defect") {
		t.Fatalf("the next risky change was not checked: %v", got)
	}
	if _, err := os.Stat(p.seen); err != nil {
		t.Fatal("not checked")
	}
}

// A request that ended with a question about tracked work stays open for the user's answer
// when a background task reports back and the agent changes nothing.
func TestLateNotificationAfterAQuestion(t *testing.T) {
	p := setup(t, "exit 1")
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "Do B"})
	p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Which format do you want?"}); got["decision"] == "block" {
		t.Fatalf("the question was not let through: %v", got)
	}
	p.hook("prompt", map[string]any{"prompt": "<task-notification> <task-id>b1</task-id>"})
	if got := p.hook("stop", map[string]any{"last_assistant_message": "The background build finished."}); got["decision"] == "block" {
		t.Fatalf("sent on past its open question: %s", got["reason"])
	}
}

// An Orca worker has nobody to ask, so its risky change is checked at once.
func TestOrcaWorkerIsCheckedWithoutAsking(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	t.Setenv("ORCA_TERMINAL_HANDLE", "structworker_61dd31a8")
	p.hook("prompt", map[string]any{"prompt": "Fix the parser"})
	p.write("b.go", "package a\n")
	p.write("b_test.go", "package a\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Done.\n\nRisk: high (memory)"})
	if _, err := os.Stat(p.seen); err != nil || !strings.Contains(got["systemMessage"], "no defect") {
		t.Fatalf("the worker's change was not checked: %v", got)
	}
}

func TestRiskyChangesWaitForConsent(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	reviewed := func(want ...string) {
		t.Helper()
		seen, err := os.ReadFile(p.seen)
		if err != nil {
			t.Fatal("not checked")
		}
		for _, w := range want {
			if !strings.Contains(string(seen), w) {
				t.Errorf("the reviewer did not get %q", w)
			}
		}
		_ = os.Remove(p.seen)
	}
	p.hook("prompt", map[string]any{"prompt": "Change the schema"})
	p.write("b.go", "package a // first\n")
	p.write("b_test.go", "package a\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Done.\n\nRisk: high (data)\n\nShall I run the check?"}); !strings.Contains(got["systemMessage"], "did not run") {
		t.Fatalf("got %v", got)
	}
	p.hook("prompt", map[string]any{"prompt": "Also add C"})
	p.write("c.go", "package a // second\n")
	p.write("c_test.go", "package a\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Added C.\n\nRisk: high (data)"})
	if _, err := os.Stat(p.seen); err == nil {
		t.Fatal("checked without consent")
	}

	p.hook("prompt", map[string]any{"prompt": "yes, check it"})
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	if got := p.hook("stop", map[string]any{"last_assistant_message": "The check runs now."}); !strings.Contains(got["systemMessage"], "found no defect") {
		t.Fatalf("got %v", got)
	}
	reviewed("Change the schema", "yes, check it", "+package a // first", "+package a // second")
	if again := p.hook("stop", nil); len(again) != 0 {
		t.Errorf("checked twice: %v", again)
	}

	// A review asked for without a held change covers the current request.
	p.hook("prompt", map[string]any{"prompt": "Add D and review it"})
	p.write("d.go", "package a // d\n")
	p.write("d_test.go", "package a\n")
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	p.hook("stop", map[string]any{"last_assistant_message": "Added D."})
	reviewed("+package a // d")
	if err := Approve(p.state, "nobody"); err == nil {
		t.Error("a session without a record was accepted")
	}
}

func TestTrackedWorkWaitsForConsent(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	p.write("b.go", "package a // B\n")
	if _, err := s.Done(1, "looked at it"); err != nil {
		t.Fatal(err)
	}
	p.ran("go test ./...", false)
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Done"}); !strings.Contains(got["systemMessage"], "work finished") || !strings.Contains(got["systemMessage"], "did not run") {
		t.Fatalf("got %v", got)
	}
	if w, _ := s.Active(); w != nil {
		t.Error("the work should have ended")
	}
	p.hook("prompt", map[string]any{"prompt": "check it"})
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "found no defect") {
		t.Fatalf("got %v", got)
	}
	if seen, _ := os.ReadFile(p.seen); !strings.Contains(string(seen), "+package a // B") || !strings.Contains(string(seen), "Add B") {
		t.Errorf("the reviewer did not get the whole work:\n%s", seen)
	}
}

// The fake reviewer proves a defect with the notes it was asked for, and passes when it is
// asked to run the test again, provided that the test is in its copy.
func TestFixIsTriedAgainstTheProof(t *testing.T) {
	stream := func(isError, result, verdict string) string {
		return `cat <<'END'
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"check it"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":` + isError + `,"content":"` + result + `"}]}}
{"type":"result","total_cost_usd":0.01,"structured_output":{"verdict":"` + verdict + `","reason":"why","file":"x_stackrudder_proof_test.go","command":"check it","notes":["b.go: the name B says nothing"]}}
END`
	}
	p := setup(t, `if grep -q 'fixed a defect' "$(dirname "$0")/seen"; then
test "$(cat x_stackrudder_proof_test.go)" = "the test" || exit 1
`+stream("false", "--- PASS: TestProof (0.01s)", "pass")+`
else
echo 'the test' > x_stackrudder_proof_test.go
`+stream("true", "Exit code 1", "defect")+`
fi`)
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	if got["decision"] != "block" || !strings.Contains(got["systemMessage"], "the name B says nothing") || !strings.Contains(got["reason"], "under a name of its own") ||
		!strings.Contains(got["reason"], "the name B says nothing") {
		t.Fatalf("got %v", got)
	}
	p.write("b.go", "package a // fixed\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Fixed"}); decisionOf(got) != "relay" || !strings.Contains(got["systemMessage"], "passes on the fixed code") {
		t.Fatalf("got %v", got)
	}
	if seen, _ := os.ReadFile(p.seen); !strings.Contains(string(seen), "check it") {
		t.Errorf("the reviewer was not told the command: %s", seen)
	}
	if again := p.hook("stop", nil); len(again) != 0 {
		t.Errorf("tried twice: %v", again)
	}
	records, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
	now, err := snapshot.Current(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(records), `"outcome":"fixed"`) || !strings.Contains(string(records), `"notes":["b.go`) || !strings.Contains(string(records), `"tree":"`+now+`"`) {
		t.Errorf("records: %s", records)
	}
}

// An agent that judged the proof beyond the request and left the code, perhaps noting the
// defect in a document, is not sent back again, and the record says so instead of "not fixed".
func TestUntouchedProofIsLeft(t *testing.T) {
	p := setup(t, answer("defect", "true", "Exit code 1 want 2"))
	p.hook("prompt", map[string]any{"prompt": "Review PR 12 and only report"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Reviewed"}); got["decision"] != "block" {
		t.Fatalf("got %v", got)
	}
	_ = os.Remove(p.seen)
	p.write("CHANGELOG.md", "Known: the defect\n") // only a note about it, as perry's agents did
	if got := p.hook("stop", map[string]any{"last_assistant_message": "The defect is real, but this task only reports it."}); len(got) != 0 {
		t.Fatalf("sent back again: %v", got)
	}
	if _, err := os.Stat(p.seen); err == nil {
		t.Error("the test ran again on the same code")
	}
	records, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
	if !strings.Contains(string(records), `"outcome":"left as is"`) {
		t.Errorf("records: %s", records)
	}
	// A dependency or build file can be the fix, so its test runs again.
	for i, file := range []string{"go.lock", "requirements.txt", "CMakeLists.txt"} {
		p.hook("prompt", map[string]any{"prompt": "Fix it"})
		p.write("b.go", fmt.Sprintf("package a // %d\n", i))
		if got := p.hook("stop", map[string]any{"last_assistant_message": "Changed. Risk: high (x)"}); got["decision"] != "block" {
			t.Fatalf("no defect before %s: %v", file, got)
		}
		_ = os.Remove(p.seen)
		p.write(file, "dependency==2.0\n")
		p.hook("stop", map[string]any{"last_assistant_message": "Fixed the dependency."})
		if _, err := os.Stat(p.seen); err != nil {
			t.Errorf("the test did not run again after %s changed", file)
		}
	}
}

// decisionOf names a stop that only has the agent tell the user a check's result "relay".
func decisionOf(got map[string]string) string {
	// The user may see the reason too, so it reads as the result first.
	if got["decision"] == "block" && strings.HasPrefix(got["reason"], "StackRudder: ") && (strings.HasSuffix(got["reason"], relayAsk) || strings.HasSuffix(got["reason"], fixNotes) || strings.Contains(got["reason"], memoryAsk)) {
		return "relay"
	}
	return got["decision"]
}

// A check goes on while the reviewer works and stops when it goes silent.
func TestSilentReviewerIsStopped(t *testing.T) {
	idle := idleLimit
	idleLimit = 500 * time.Millisecond
	t.Cleanup(func() { idleLimit = idle })
	pause := "0.2"
	if runtime.GOOS == "windows" { // starting a program takes longer there
		idleLimit, pause = 2*time.Second, "0.5"
	}
	working := "for i in 1 2 3 4 5 6 7 8; do echo '{\"type\":\"system\"}'; sleep " + pause + "; done\n" + answer("pass", "false", "ok")
	for name, c := range map[string]struct{ reviewer, want string }{
		"silent":  {"echo '{\"type\":\"system\"}'\nsleep 30", "silent for"},
		"working": {working, "found no defect"},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, c.reviewer)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			started := time.Now()
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if took := time.Since(started); took > 15*time.Second || !strings.Contains(got["systemMessage"], c.want) {
				t.Fatalf("took %s: %v", took, got)
			}
		})
	}
}

// The record names the files the reviewer got, not those that changed while it ran.
func TestRecordKeepsTheReviewedTree(t *testing.T) {
	p := setup(t, "echo 'package a // during' > \"$LATE\"\n"+answer("pass", "false", "ok"))
	t.Setenv("LATE", filepath.Join(p.dir, "late.go"))
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	before, err := snapshot.Current(p.dir)
	if err != nil {
		t.Fatal(err)
	}
	p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	records, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
	if _, err := os.Stat(filepath.Join(p.dir, "late.go")); err != nil || !strings.Contains(string(records), `"tree":"`+before+`"`) {
		t.Errorf("records %s, want the tree %s", records, before)
	}
}

func TestReviewerChildrenDie(t *testing.T) {
	pid := filepath.Join(t.TempDir(), "pid")
	p := setup(t, "sleep 300 &\necho $! > '"+pid+"'\nsleep 300")
	limit := checkLimit
	checkLimit = time.Second
	t.Cleanup(func() { checkLimit = limit })
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	started := time.Now()
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	if took := time.Since(started); took > 15*time.Second || !strings.Contains(got["reason"], "stopped after") {
		t.Fatalf("took %s: %v", took, got)
	}
	body, err := os.ReadFile(pid)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if fake.Shell("kill -0 "+strings.TrimSpace(string(body))).Run() == nil {
		t.Error("the reviewer's child outlived the limit")
	}
}

func TestPassWithoutLooking(t *testing.T) {
	p := setup(t, "cat <<'END'\n{\"type\":\"assistant\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"t1\",\"name\":\"Read\",\"input\":{}}]}}\n{\"type\":\"user\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"t1\",\"is_error\":true,\"content\":\"denied\"}]}}\n{\"type\":\"result\",\"structured_output\":{\"verdict\":\"pass\",\"reason\":\"fine\",\"file\":\"\",\"command\":\"\",\"notes\":[]}}\nEND")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"}); !strings.Contains(got["reason"], "not verified") {
		t.Fatalf("got %v", got)
	}
	if records, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl")); !strings.Contains(string(records), `"outcome":"unverified"`) {
		t.Errorf("records: %s", records)
	}
}

func TestCodexReviewerArgs(t *testing.T) {
	args := filepath.Join(t.TempDir(), "args")
	p := setup(t, `echo "$@" > '`+args+"'\n"+codexAnswer("pass", "0"))
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "")
	t.Setenv("STACKRUDDER_REVIEW_EFFORT", "high")
	codexHome := t.TempDir()
	t.Setenv("CODEX_HOME", codexHome)
	if err := os.WriteFile(filepath.Join(codexHome, "config.toml"), []byte("model = \"x\"\ncli_auth_credentials_store = \"keyring\"\n\n[profiles.a]\ncli_auth_credentials_store = \"file\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p.hook("start", map[string]any{"model": "sol-2"}) // Codex names the model only here
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	got, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`cli_auth_credentials_store="keyring"`, "--model sol-2", `model_reasoning_effort="high"`} {
		if !strings.Contains(string(got), want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
}

func TestCodexReviewerNeedsADesktop(t *testing.T) {
	p := setup(t, codexAnswer("pass", "0"))
	desktop = func() bool { return false }
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	if !strings.Contains(got["systemMessage"], "over SSH") {
		t.Errorf("got %v", got)
	}
	if _, err := os.Stat(p.seen); err == nil {
		t.Error("the reviewer was started, which spends quota")
	}
}

func TestReviewerKeepsTheUsersWindowsSandbox(t *testing.T) {
	for config, want := range map[string]string{
		"": "unelevated",
		"[windows]\r\nsandbox = \"elevated\"\r\n":             "elevated",
		"a = 1\n[windows]\n# mine\nsandbox = \"elevated\"\n":  "elevated",
		"[windows]\n# see [docs]\nsandbox = 'elevated'\n":     "elevated",
		"windows.sandbox = \"elevated\"\n[a]\n":               "elevated",
		"windows = { x = 1, sandbox = \"elevated\" }\n":       "elevated",
		"sandbox = \"elevated\"\n":                            "unelevated",
		"[a]\nwindows.sandbox = \"elevated\"\n":               "unelevated",
		"[windows]\n# sandbox = \"elevated\"\n":               "unelevated",
		"[windows]\nx = 1\n[other]\nsandbox = \"elevated\"\n": "unelevated",
	} {
		if got := windowsSandbox([]byte(config)); got != want {
			t.Errorf("%q: %s, want %s", config, got, want)
		}
	}
}

func TestTheUsersPathsDecideTheRisk(t *testing.T) {
	for name, c := range map[string]struct {
		file, body, answer string
		held               bool
	}{
		"own risky path":        {"src/billing/a.go", "package billing\n", "Done. Shall I check it?", true},
		"ignored even if risky": {"docs/x.go", "package docs\n", "Done.\n\nRisk: high (data)\n\nShall I check it?", false},
		"only trailing spaces":  {"a.go", "package a   \n\n", "Done.\n\nRisk: high (data)\n\nShall I check it?", false},
		"indentation counts":    {"a.go", "  package a\n", "Done.\n\nRisk: high (data)\n\nShall I check it?", true},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, answer("pass", "false", "ok"))
			t.Setenv("STACKRUDDER_CHECK", "")
			t.Setenv("STACKRUDDER_RISK_PATHS", "*.proto, src/billing/**")
			t.Setenv("STACKRUDDER_IGNORE_PATHS", "docs/**")
			p.hook("prompt", map[string]any{"prompt": "Change it"})
			p.write(c.file, c.body)
			got := p.hook("stop", map[string]any{"last_assistant_message": c.answer})
			if held := strings.Contains(got["systemMessage"], "did not run"); held != c.held {
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestReviewerLooksWhereTheChangeIsRisky(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.hook("prompt", map[string]any{"prompt": "Let admins delete"})
	p.write("internal/auth/delete.go", "package auth\n")
	p.write("db/migrations/002.sql", "alter table x;\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Done"})
	seen, _ := os.ReadFile(p.seen)
	for _, want := range []string{"trying to get past it", "rows and files that already exist"} {
		if !strings.Contains(string(seen), want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(string(seen), "handles money") {
		t.Error("a focus for paths that did not change")
	}
}

func TestEditedTestsAreLookedAt(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	p.write("a_test.go", "package a\n\n// want 2\n")
	p.write("c_test.go", "package a\n")
	run(t, p.dir, "git", "add", "-A")
	run(t, p.dir, "git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-qm", "tests")
	p.hook("prompt", map[string]any{"prompt": "Fix A"})
	p.write("a_test.go", "package a\n\n// want 3\n") // an expected value changed
	p.write("c_test.go", "package a\n\n// more\n")   // only added to
	p.write("b_test.go", "package a\n")              // new
	p.write("a.go", "package a // fixed\n")
	p.hook("stop", map[string]any{"last_assistant_message": "Done"})
	seen, _ := os.ReadFile(p.seen)
	if !strings.Contains(string(seen), "tests that existed before: a_test.go.") {
		t.Errorf("the reviewer was not told about a_test.go only:\n%s", seen)
	}
}

func TestStatusLine(t *testing.T) {
	p := setup(t, "exit 1")
	status := func() string {
		t.Helper()
		in, _ := json.Marshal(map[string]string{"session_id": "s1", "cwd": p.dir})
		var out strings.Builder
		if err := Status(p.state, bytes.NewReader(in), &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	if got := status(); got != "" {
		t.Fatalf("a session with nothing tracked shows %q", got)
	}
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	var plan work.Plan
	if err := json.Unmarshal([]byte(`{"goal":"B","check":"go test ./...","tasks":[{"title":"B","check":"go test ./..."},{"title":"C","check":"go test ./..."}]}`), &plan); err != nil {
		t.Fatal(err)
	}
	p.begin(plan)
	if got := status(); got != "StackRudder: work 0/2 tasks\n" {
		t.Fatalf("got %q", got)
	}
	dir, _ := work.SessionDir(p.state, "s1")
	if err := os.WriteFile(filepath.Join(dir, heldFile), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.Contains(got, "risky change not checked") {
		t.Fatalf("got %q", got)
	}
	if err := Approve(p.state, "s1"); err != nil {
		t.Fatal(err)
	}
	if got := status(); !strings.Contains(got, "check when the agent stops") {
		t.Fatalf("got %q", got)
	}
}

func TestPathPatterns(t *testing.T) {
	t.Setenv("STACKRUDDER_IGNORE_PATHS", "**/*.snap, **/fixtures/*.json, docs/**, *.lock, src/gen.go")
	for file, want := range map[string]bool{
		"a/b/c.snap":            true,
		"c.snap":                true,
		"pkg/fixtures/one.json": true,
		"fixtures/one.json":     true,
		"docs/a/b.md":           true,
		"web/yarn.lock":         true,
		"src/gen.go":            true,
		"other/src/gen.go":      false,
		"a/b/c.go":              false,
		"pkg/fixtures/a/b.json": false,
	} {
		if got := matches("STACKRUDDER_IGNORE_PATHS", file); got != want {
			t.Errorf("%s: got %v, want %v", file, got, want)
		}
	}
}

func TestNotesEndAtASentence(t *testing.T) {
	long := strings.Repeat("word ", 90) + "end. " + strings.Repeat("more ", 40)
	if got := sentences(long, 500); got != strings.Repeat("word ", 90)+"end." {
		t.Errorf("got %q", got)
	}
	if got := sentences("short.", 500); got != "short." {
		t.Errorf("got %q", got)
	}
	if got := sentences(strings.Repeat("x", 600), 500); len(got) > 506 || !strings.HasSuffix(got, "[...]") {
		t.Errorf("got %q", got)
	}
}

// A task's check can pass because its test was weakened, so finished work names the
// existing tests that lost lines, whether or not the independent check runs.
func TestFinishedWorkNamesWeakenedTests(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	t.Setenv("STACKRUDDER_CHECK", "")
	p.write("a_test.go", "package a\n// one\n// two\n")
	run(t, p.dir, "git", "add", "-A")
	run(t, p.dir, "git", "-c", "user.name=a", "-c", "user.email=a@example.com", "commit", "-qm", "y")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	s := p.begin(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B"}}})
	p.write("b.go", "package a // B\n")
	p.write("a_test.go", "package a\n// one\n")
	if _, err := s.Done(1, "looked at it"); err != nil {
		t.Fatal(err)
	}
	p.ran("go test ./...", false)
	got := p.hook("stop", map[string]any{"last_assistant_message": "Done"})
	if !strings.Contains(got["systemMessage"], "work finished") || !strings.Contains(got["systemMessage"], "existing tests lost lines: a_test.go") || decisionOf(got) != "relay" {
		t.Fatalf("got %v", got)
	}
}

// Notes on code the change did not touch would be blamed on it, as Anthropic's review found.
func TestNotesTellOldCodeApart(t *testing.T) {
	if !strings.Contains(reviewPrompt, `start it with "Pre-existing:"`) {
		t.Error("the reviewer is not asked to mark notes about code the change did not touch")
	}
}

func TestReviewerIsChosenByTheChange(t *testing.T) {
	t.Setenv("STACKRUDDER_CLIENT", "claude")
	t.Setenv(Models, "")
	t.Setenv(OtherModel, "")
	t.Setenv("STACKRUDDER_REVIEWER", "")
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "")
	t.Setenv("STACKRUDDER_REVIEW_EFFORT", "")
	t.Setenv("STACKRUDDER_RISK_PATHS", "core/ledger.go")
	t.Setenv("STACKRUDDER_IGNORE_PATHS", "gen/**")
	small := "diff --git a/b.go b/b.go\n+x\n"
	big := "diff --git a/b.go b/b.go\n" + strings.Repeat("+x\n", 401)
	opus := session{input: input{Model: "claude-opus-5-5"}}
	for name, c := range map[string]struct {
		e                     session
		change, model, effort string
	}{
		"a small change":        {opus, small, "sonnet", "low"},
		"a large one":           {opus, big, "claude-opus-5-5", "medium"},
		"access control":        {opus, "diff --git a/auth/login.go b/auth/login.go\n+x\n", "claude-opus-5-5", "medium"},
		"stored data":           {opus, "diff --git a/migrations/2.sql b/migrations/2.sql\n+x\n", "claude-opus-5-5", "medium"},
		"a Haiku session":       {session{input: input{Model: "claude-haiku-5-5"}}, small, "claude-haiku-5-5", "low"},
		"the user's risky path": {opus, "diff --git a/core/ledger.go b/core/ledger.go\n+x\n", "claude-opus-5-5", "medium"},
		"an ignored file":       {opus, "diff --git a/gen/big.go b/gen/big.go\n" + strings.Repeat("+x\n", 401), "sonnet", "low"},
		"a lockfile":            {opus, "diff --git a/go.sum b/go.sum\n" + strings.Repeat("+x\n", 401), "sonnet", "low"},
	} {
		if model, effort := c.e.reviewChoice("claude", deepReview(c.change)); model != c.model || effort != c.effort {
			t.Errorf("%s: %s %s", name, model, effort)
		}
	}
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "fable")
	t.Setenv("STACKRUDDER_REVIEW_EFFORT", "high")
	if model, effort := opus.reviewChoice("claude", deepReview(small)); model != "fable" || effort != "high" {
		t.Errorf("the user's choice must win: %s %s", model, effort)
	}
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "")
	t.Setenv("STACKRUDDER_REVIEW_EFFORT", "")
	if model, effort := opus.reviewChoice("codex", deepReview(small)); model != "claude-opus-5-5" || effort != "medium" {
		t.Errorf("Codex keeps the session's model at medium, which is all that was measured there: %s %s", model, effort)
	}
	p := setup(t, answer("pass", "false", "ran it"))
	t.Setenv("STACKRUDDER_CLIENT", "")
	p.hook("start", map[string]any{"model": "claude-opus-5-5"})
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", map[string]any{"last_assistant_message": "Added B. Risk: high (x)"}); !strings.Contains(got["systemMessage"], "s, sonnet low)") {
		t.Errorf("the user should see which reviewer ran: %v", got)
	}
	args, err := claudeReviewer(t.TempDir(), "low")
	if err != nil || !strings.Contains(strings.Join(args, " "), "--effort low") {
		t.Fatalf("%v %v", args, err)
	}
}

// The user wants the notes on their change fixed, not only reported.
func TestAgentFixesTheNotes(t *testing.T) {
	noted := report(note("an independent check found no defect (3 s): ran it."))
	noted[extrasKey] = extras{notes: []string{"b.go: unclear name"}}
	got := told(noted)
	if got["decision"] != "block" || !strings.HasSuffix(got["reason"].(string), fixNotes) || strings.Contains(got["reason"].(string), "change nothing") {
		t.Fatalf("got %v", got)
	}
	// Opus 5.6 defers to other agents too readily, so a wrong note must not be applied blindly.
	if !strings.Contains(fixNotes, "does not hold") {
		t.Fatalf("the agent is not told to judge each note: %s", fixNotes)
	}
	if got := told(report(note("an independent check found no defect (3 s): ran it."))); !strings.HasSuffix(got["reason"].(string), relayAsk) {
		t.Fatalf("without notes the agent only tells the result: %v", got)
	}
}

// The user sets how long a check may run, within what the Stop hook allows, and how long an
// idle session's state stays.
func TestLimitsAreTheUsers(t *testing.T) {
	t.Setenv("ORCA_TERMINAL_HANDLE", "")
	t.Setenv("STACKRUDDER_REVIEW_MINUTES", "40")
	if got := reviewLimit("claude", false); got != 40*time.Minute {
		t.Errorf("limit %s", got)
	}
	t.Setenv("STACKRUDDER_REVIEW_MINUTES", "500")
	if got := reviewLimit("claude", false); got != workerLimit {
		t.Errorf("past the hook's timeout: %s", got)
	}
	// Claude ran out of time on large perry changes that Codex checked in 11 minutes.
	t.Setenv("STACKRUDDER_REVIEW_MINUTES", "")
	if got := reviewLimit("claude", true); got != deepLimit || deepLimit <= checkLimit || deepLimit > workerLimit {
		t.Errorf("a Claude check of a large change: %s", got)
	}
	if got := reviewLimit("codex", true); got != checkLimit {
		t.Errorf("a Codex check of a large change: %s", got)
	}
	home := t.TempDir()
	state := filepath.Join(home, "checks", "s1", "state.json")
	if err := os.MkdirAll(filepath.Dir(state), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(state, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-3 * 24 * time.Hour)
	if err := os.Chtimes(state, old, old); err != nil {
		t.Fatal(err)
	}
	if err := Prune(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); err != nil {
		t.Fatal("a session idle for 3 days went with the default of 7")
	}
	t.Setenv("STACKRUDDER_SESSION_DAYS", "2")
	if err := Prune(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(state); err == nil {
		t.Error("the state stayed past the user's 2 days")
	}
}

// The user chooses which client checks, whatever client the session runs in: with both,
// each reviews, and a defect either one proves sends the change back.
func TestTheUserChoosesWhoReviews(t *testing.T) {
	for name, c := range map[string]struct {
		session, reviewer string
		calls             []string
		decision          string
	}{
		"codex in claude":   {"", "codex", []string{"codex"}, "block"},
		"claude in codex":   {"codex", "claude", []string{"claude"}, "relay"},
		"both":              {"", "both", []string{"claude", "codex"}, "block"},
		"the session's own": {"codex", "", []string{"codex"}, "block"},
	} {
		t.Run(name, func(t *testing.T) {
			calls := filepath.Join(t.TempDir(), "calls")
			// Claude finds nothing, Codex proves a defect.
			p := setup(t, `echo "$(basename "$0") $*" >> '`+calls+`'
case "$(basename "$0")" in
codex) `+codexAnswer("defect", "1")+`
;;
*) `+answer("pass", "false", "ok")+`
;;
esac`)
			t.Setenv("STACKRUDDER_CLIENT", c.session)
			t.Setenv("STACKRUDDER_REVIEWER", c.reviewer)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			if decisionOf(got) != c.decision {
				t.Errorf("got %v", got)
			}
			ran, _ := os.ReadFile(calls)
			var clients []string
			for _, line := range strings.Split(strings.TrimSpace(string(ran)), "\n") {
				clients = append(clients, strings.Fields(line)[0])
			}
			slices.Sort(clients)
			if !slices.Equal(clients, c.calls) {
				t.Errorf("reviewers %v, want %v:\n%s", clients, c.calls, ran)
			}
			if c.session == "" && c.reviewer == "codex" && strings.Contains(string(ran), "--model sonnet") {
				t.Errorf("a Claude model was given to Codex:\n%s", ran)
			}
		})
	}
}

// By default the session's own client checks a usual change, and both check a risky one,
// unless the other client is not installed.
func TestTheReviewerIsChosenByItself(t *testing.T) {
	for name, c := range map[string]struct {
		file    string
		missing bool
		calls   []string
	}{
		"a usual change":        {"b.go", false, []string{"claude"}},
		"a risky change":        {"auth/b.go", false, []string{"claude", "codex"}},
		"without the other one": {"auth/b.go", true, []string{"claude"}},
	} {
		t.Run(name, func(t *testing.T) {
			calls := filepath.Join(t.TempDir(), "calls")
			p := setup(t, `echo "$(basename "$0")" >> '`+calls+`'
case "$(basename "$0")" in
codex) `+codexAnswer("pass", "0")+`
;;
*) `+answer("pass", "false", "ok")+`
;;
esac`)
			if c.missing {
				for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
					if _, err := os.Stat(fake.File(dir, "claude")); err == nil {
						fake.Path(t, dir) // only the fakes' folder has claude, and it loses codex
						if err := os.Remove(fake.File(dir, "codex")); err != nil {
							t.Fatal(err)
						}
						break
					}
				}
			}
			t.Setenv("STACKRUDDER_REVIEWER", "")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write(c.file, "package a // new\n")
			p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
			ran, _ := os.ReadFile(calls)
			clients := strings.Fields(string(ran))
			slices.Sort(clients)
			if !slices.Equal(clients, c.calls) {
				t.Errorf("reviewers %v, want %v", clients, c.calls)
			}
		})
	}
}

// A session that never got a request kept its folder forever, and a killed snapshot left
// its index folder behind.
func TestPruneRemovesWhatSessionsLeft(t *testing.T) {
	dir := t.TempDir()
	old, now := time.Now().Add(-8*24*time.Hour), time.Now()
	for path, at := range map[string]time.Time{
		"checks/never/objects/ab/cd": old,
		"checks/never":               old,
		"checks/fresh/objects/ab/cd": now,
		"checks/live/state.json":     now,
		"checks/live/index-1/index":  now.Add(-2 * time.Hour),
		"checks/live/index-1":        now.Add(-2 * time.Hour),
		"checks/live/index-2/index":  now,
		"work/shop-1/index-3/index":  now.Add(-2 * time.Hour),
		"work/shop-1/index-3":        now.Add(-2 * time.Hour),
	} {
		full := filepath.Join(dir, path)
		if filepath.Base(path) != "never" && !strings.HasPrefix(filepath.Base(path), "index-") {
			if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(full, []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		_ = at
	}
	for path, at := range map[string]time.Time{"checks/never": old, "checks/live/index-1": now.Add(-2 * time.Hour), "work/shop-1/index-3": now.Add(-2 * time.Hour)} {
		if err := os.Chtimes(filepath.Join(dir, path), at, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := Prune(dir); err != nil {
		t.Fatal(err)
	}
	for path, kept := range map[string]bool{"checks/never": false, "checks/fresh": true, "checks/live/state.json": true,
		"checks/live/index-1": false, "checks/live/index-2": true, "work/shop-1/index-3": false} {
		if _, err := os.Stat(filepath.Join(dir, path)); (err == nil) != kept {
			t.Errorf("%s: kept %v, want %v", path, err == nil, kept)
		}
	}
}

// Claude Code and Orca show the reason of a stop, which is written for the agent, so the
// user sees one line and the agent reads the rest from a file.
func TestTheUserSeesOneLine(t *testing.T) {
	long := strings.Repeat("I read the change and its callers. ", 15)
	p := setup(t, `cat <<'END'
{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"check it"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":false,"content":"ok"}]}}
{"type":"result","total_cost_usd":0.01,"structured_output":{"verdict":"pass","reason":"`+long+`","notes":["b.go: the name B says nothing","Pre-existing: a.go: old"]}}
END`)
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
	shown := got["shown"]
	if got["decision"] != "block" || len(shown) > 400 || !strings.HasPrefix(shown, "StackRudder: an independent check found no defect (") ||
		!strings.Contains(shown, "2 notes on maintainability") || strings.Contains(shown, "I read the change") {
		t.Errorf("the user sees:\n%s", shown)
	}
	if !strings.Contains(got["reason"], "the name B says nothing") || !strings.HasSuffix(got["reason"], fixNotes) {
		t.Errorf("the agent reads:\n%s", got["reason"])
	}
}

func TestTheBestModelsOnly(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "models_cache.json"), []byte(`{"models":[{"slug":"gpt-9-mini","visibility":"list"},{"slug":"gpt-9-astra","visibility":"list"},{"slug":"gpt-9-sol","visibility":"list"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "")
	t.Setenv("STACKRUDDER_REVIEW_EFFORT", "")
	t.Setenv("STACKRUDDER_REVIEWER", "")
	t.Setenv(OtherModel, "")
	opus, astra := session{input: input{Model: "claude-opus-5-6"}}, session{input: input{Model: "gpt-9-astra"}}
	for name, c := range map[string]struct {
		session, client, models string
		e                       session
		want                    string
	}{
		"usual: Sonnet in Claude":         {"claude", "claude", "", opus, "sonnet"},
		"best: the session's own model":   {"claude", "claude", "best", opus, "claude-opus-5-6"},
		"usual: Codex for Claude, newest": {"claude", "codex", "", opus, "gpt-9-mini"},
		"best: Codex for Claude, Astra":   {"claude", "codex", "best", opus, "gpt-9-astra"},
		"usual: Claude for Codex, Sonnet": {"codex", "claude", "", astra, "sonnet"},
		"best: Claude for Codex, Opus":    {"codex", "claude", "best", astra, "opus"},
		"best: an unknown session model":  {"claude", "claude", "best", session{}, "opus"},
	} {
		t.Setenv("STACKRUDDER_CLIENT", c.session)
		t.Setenv(Models, c.models)
		if model, _ := c.e.reviewChoice(c.client, false); model != c.want {
			t.Errorf("%s: %s", name, model)
		}
	}
	// The user's model for the other client wins, and a Claude model is never given to Codex.
	t.Setenv("STACKRUDDER_CLIENT", "claude")
	t.Setenv(Models, "best")
	t.Setenv("STACKRUDDER_REVIEW_MODEL", "fable")
	if model, _ := opus.reviewChoice("codex", true); model != "gpt-9-astra" {
		t.Errorf("Codex got %s", model)
	}
	t.Setenv(OtherModel, "gpt-9-sol")
	if model, _ := opus.reviewChoice("codex", true); model != "gpt-9-sol" {
		t.Errorf("Codex got %s", model)
	}
}

func TestProofRerun(t *testing.T) {
	for name, tc := range map[string]struct{ client, retry, want string }{
		"skipped by guard":      {"claude", strings.Replace(answer("pass", "false", ""), "check it", "test -f missing-prerequisite || exit 0; check it", 1), "error"},
		"skipped after success": {"codex", codexAnswer("pass", "0") + "\n" + strings.ReplaceAll(codexAnswer("pass", "0"), "check it", "exit 0; check it"), "error"},
		"failed before test":    {"codex", strings.ReplaceAll(codexAnswer("defect", "1"), "check it", "false && check it"), "error"},
		"no matches":            {"claude", answer("pass", "false", "ok example 0.1s [no tests to run]"), "error"},
		"skipped":               {"claude", answer("pass", "false", "--- SKIP: TestPrice (0.00s)"), "error"},
		"reviewer disagrees":    {"codex", strings.ReplaceAll(codexAnswer("defect", "0"), "want 2", "1 passed"), "error"},
		"missing command":       {"claude", answer("pass", "true", "Exit code 127"), "error"},
		"denied":                {"claude", answer("pass", "true", "Permission denied"), "error"},
		"unknown result":        {"claude", answer("pass", "null", ""), "error"},
		"not executable":        {"codex", codexAnswer("pass", "126"), "error"},
		"no exit status":        {"codex", codexAnswer("pass", "null"), "error"},
		"last run unavailable":  {"codex", codexAnswer("pass", "0") + "\n" + codexAnswer("pass", "127"), "error"},
		"failed":                {"codex", codexAnswer("defect", "1"), "not fixed"},
		"passed":                {"codex", strings.ReplaceAll(codexAnswer("pass", "0"), "want 2", "1 passed"), "fixed"},
	} {
		t.Run(name, func(t *testing.T) {
			first := answer("defect", "true", "Exit code 1")
			if tc.client == "codex" {
				first = codexAnswer("defect", "1")
			}
			p := setup(t, `if grep -q 'fixed a defect' "$(dirname "$0")/seen"; then
`+tc.retry+"\nelse\n"+first+"\nfi")
			t.Setenv("STACKRUDDER_CLIENT", tc.client)
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			if got := p.hook("stop", nil); got["decision"] != "block" {
				t.Fatal(got)
			}
			p.write("b.go", "package a // fixed\n")
			p.hook("stop", nil)
			if r, err := Last(p.state); err != nil || r.Outcome != tc.want {
				t.Errorf("want %s, got %s: %s (%v)", tc.want, r.Outcome, r.Reason, err)
			}
		})
	}
}

func TestStandaloneProof(t *testing.T) {
	const guarded = "test -d missing-directory && go test ."
	for _, client := range []string{"claude", "codex"} {
		stream := answer("defect", "true", "Exit code 1")
		if client == "codex" {
			stream = codexAnswer("defect", "1")
		}
		for _, declared := range []string{"go test .", guarded} {
			t.Run(client+"/"+declared, func(t *testing.T) {
				// Only the prerequisite ran. Neither reporting the final test nor
				// reporting the entire conditional script proves the defect.
				script := strings.ReplaceAll(stream, "check it", guarded)
				i := strings.LastIndex(script, guarded)
				p := setup(t, script[:i]+declared+script[i+len(guarded):])
				t.Setenv("STACKRUDDER_CLIENT", client)
				p.hook("prompt", map[string]any{"prompt": "Add B"})
				p.write("b.go", "package a // new\n")
				p.hook("stop", nil)
				if r, err := Last(p.state); err != nil || r.Outcome != "unproven" {
					t.Fatalf("want unproven, got %s: %s (%v)", r.Outcome, r.Reason, err)
				}
			})
		}
	}
}

func TestProofExecution(t *testing.T) {
	for _, tc := range []struct{ name, output, want string }{
		{"skipped", `s [100%]\n1 skipped in 0.01s`, "error"},
		{"xfail", "1 xfailed in 0.01s", "error"},
		{"empty", "no tests ran in 0.01s", "error"},
		{"missing summary", "", "error"},
		{"mixed", "1 passed, 1 skipped in 0.01s", "error"},
		{"passed", "1 passed in 0.01s", "fixed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := func(verdict, code, output string) string {
				s := strings.ReplaceAll(codexAnswer(verdict, code), "check it", "pytest -q test_stackrudder_proof.py")
				s = strings.ReplaceAll(s, "x_stackrudder_proof_test.go", "test_stackrudder_proof.py")
				return strings.ReplaceAll(s, "want 2", output)
			}
			p := setup(t, "if test -f test_stackrudder_proof.py; then\n"+stream("pass", "0", tc.output)+"\nelse\n"+stream("defect", "1", "1 failed in 0.01s")+"\nfi")
			t.Setenv("STACKRUDDER_CLIENT", "codex")
			p.hook("prompt", map[string]any{"prompt": "Add price"})
			p.write("price.py", "price = 1\n")
			p.hook("stop", nil)
			if r, err := Last(p.state); err != nil || r.Outcome != "defect" {
				t.Fatal(r, err)
			}
			p.write("price.py", "price = 2\n")
			p.hook("stop", nil)
			if r, err := Last(p.state); err != nil || r.Outcome != tc.want {
				t.Errorf("want %s, got %s: %s (%v)", tc.want, r.Outcome, r.Reason, err)
			}
		})
	}
}

func TestProofSummary(t *testing.T) {
	for name, tc := range map[string]struct {
		output string
		want   bool
	}{
		"node tap":          {"TAP version 13\nok 1 - price\n1..1\n# tests 1\n# pass 1\n# fail 0\n# skipped 0", true},
		"node skip":         {"TAP version 13\nok 1 - price # SKIP\n1..1\n# tests 1\n# pass 0\n# fail 0\n# skipped 1", false},
		"node mixed":        {"# pass 1\n# skipped 1", false},
		"node todo":         {"# pass 1\n# todo 1", false},
		"node spec":         {"ℹ tests 1\nℹ pass 1\nℹ skipped 0", true},
		"node spec skipped": {"ℹ tests 1\nℹ pass 0\nℹ skipped 1", false},
		"go verbose":        {"--- PASS: TestPrice (0.00s)\nPASS\nok  example 0.1s", true},
		"go skipped":        {"--- SKIP: TestPrice (0.00s)\nPASS\nok  example 0.1s", false},
		"go no evidence":    {"ok  example 0.1s", false},
		"positive count":    {"1 passed in 0.01s", true},
		"unknown":           {"suite finished", false},
		"empty":             {"", false},
		"zero passed":       {"0 passed", false},
		// What each runner printed with a test that passes, one it leaves out, both or none.
		"vitest":            {" Test Files  1 passed (1)\n      Tests  1 passed (1)\n   Start at  12:28:12", true},
		"vitest skipped":    {" Test Files  1 skipped (1)\n      Tests  1 skipped (1)", false},
		"vitest mixed":      {" Test Files  1 passed (1)\n      Tests  1 passed | 1 skipped (2)", false},
		"vitest todo":       {" Test Files  1 passed (1)\n      Tests  1 passed | 1 todo (2)", false},
		"vitest colors":     {"\x1b[2m      Tests \x1b[22m \x1b[1m\x1b[32m1 passed\x1b[39m\x1b[22m\x1b[90m (1)\x1b[39m", true},
		"skipped in colors": {"1 passed in 0.01s\n\x1b[33m1 skipped\x1b[39m", false},
		"jest":              {"Test Suites: 1 passed, 1 total\nTests:       1 passed, 1 total\nSnapshots:   0 total", true},
		"jest skipped":      {"Test Suites: 1 skipped, 0 of 1 total\nTests:       1 skipped, 1 total", false},
		"jest mixed":        {"Test Suites: 1 passed, 1 total\nTests:       1 skipped, 1 passed, 2 total", false},
		"jest todo":         {"Test Suites: 1 passed, 1 total\nTests:       1 todo, 1 passed, 2 total", false},
		"jest suites only":  {"Test Suites: 1 passed, 1 total\nTests:       0 total", false},
		"mocha":             {"  ✔ a\n\n  1 passing (2ms)", true},
		"mocha mixed":       {"  1 passing (3ms)\n  1 pending", false},
		"mocha empty":       {"  0 passing (3ms)", false},
		"bun":               {" 1 pass\n 0 fail\nRan 1 test across 1 file. [61.00ms]", true},
		"bun mixed":         {" 1 pass\n 1 skip\n 0 fail\nRan 2 tests across 1 file. [3.00ms]", false},
		"bun todo":          {" 1 pass\n 1 todo\n 0 fail", false},
		"bun empty":         {" 0 pass\n 0 fail\nRan 0 tests across 1 file. [4.00ms]", false},
		"cargo":             {"test a ... ok\n\ntest result: ok. 1 passed; 0 failed; 0 ignored; 0 measured; 0 filtered out", true},
		"cargo mixed":       {"test result: ok. 1 passed; 0 failed; 1 ignored; 0 measured; 0 filtered out", false},
		"cargo no match":    {"running 0 tests\n\ntest result: ok. 0 passed; 0 failed; 0 ignored; 0 measured; 1 filtered out", false},
		"unittest":          {"Ran 1 test in 0.000s\n\nOK", true},
		"unittest windows":  {"Ran 2 tests in 0.000s\r\n\r\nOK\r\n", true},
		"unittest skipped":  {"Ran 1 test in 0.000s\n\nOK (skipped=1)", false},
		"unittest expected": {"Ran 1 test in 0.000s\n\nOK (expected failures=1)", false},
		"unittest empty":    {"Ran 0 tests in 0.000s\n\nNO TESTS RAN", false},
		"counters":          {"[1/1] PASS  language/class/stackrudder_proof\n\npass=1\nsnapshot matches", true},
		"counters skipped":  {"pass=1\nskipped=1", false},
		"counters skip":     {"pass=1\nskip=1", false},
		"counters failed":   {"pass=1\nfail=1", false},
		"counters named":    {"pass=1\nparity_fail=1", false},
		"counters at zero":  {"pass=1\nskip=0\nfail=0", true},
		"prose":             {"1 pass through the loop\nTests are fine", false},
	} {
		t.Run(name, func(t *testing.T) {
			r := toolRun{"runner test", tc.output, runPassed}
			if got := r.confirmsPass(); got != tc.want {
				t.Errorf("%q: got %t, want %t", tc.output, got, tc.want)
			}
			r.result = runUnknown
			if r.confirmsPass() {
				t.Error("a summary alone must not confirm an unknown exit status")
			}
		})
	}
}

func TestPytestFailureRequiresAnExecutedTest(t *testing.T) {
	for _, tc := range []struct{ client, command, code, output, want string }{
		{"codex", "pytest -q test_stackrudder_proof.py -k missing_case", "5", "1 deselected in 0.01s", "unproven"},
		{"claude", "python -m pytest -q test_stackrudder_proof.py", "5", "no tests ran", "unproven"},
		{"codex", ".venv/bin/pytest -q", "2", "interrupted", "unproven"},
		{"claude", "pytest -q", "1", "1 error in 0.01s", "unproven"},
		{"codex", "pytest -q", "1", "1 failed in 0.01s", "defect"},
		{"claude", "python -m pytest -q", "1", "1 failed, 23 deselected in 0.01s", "defect"},
	} {
		t.Run(tc.client+"/"+tc.code, func(t *testing.T) {
			stream := answer("defect", "true", "Exit code "+tc.code+"\\n"+tc.output)
			if tc.client == "codex" {
				stream = strings.ReplaceAll(codexAnswer("defect", tc.code), "want 2", tc.output)
			}
			stream = strings.NewReplacer("check it", tc.command, "x_stackrudder_proof_test.go", "test_stackrudder_proof.py").Replace(stream)
			p := setup(t, stream)
			t.Setenv("STACKRUDDER_CLIENT", tc.client)
			p.hook("prompt", map[string]any{"prompt": "Change price"})
			p.write("price.py", "price = 1\n")
			p.hook("stop", nil)
			if r, err := Last(p.state); err != nil || r.Outcome != tc.want {
				t.Fatalf("expected %s, got %s: %s (%v)", tc.want, r.Outcome, r.Reason, err)
			}
		})
	}
}

func TestAdditionalClientDoesNotSelectAnImplicitProvider(t *testing.T) {
	t.Setenv("STACKRUDDER_CLIENT", "sample-agent")
	t.Setenv("STACKRUDDER_REVIEWER", "")
	if got := reviewers(true); slices.Contains(got, "claude") || slices.Contains(got, "codex") {
		t.Fatal("unexpected provider", got)
	}
	if _, other := ownClient(); other != "" {
		t.Fatal("implicit worker", other)
	}
	t.Setenv("STACKRUDDER_REVIEWER", "codex")
	if got := reviewers(false); !slices.Equal(got, []string{"codex"}) {
		t.Fatal(got)
	}
}

// What a session reads stays in its conversation, so it hears once when that is a lot.
func TestReadingALotIsToldOnce(t *testing.T) {
	half := strings.Repeat("x", readLimit/2+1)
	bash := map[string]any{"stdout": half}
	for name, tc := range map[string]struct {
		tool     string
		response any
		more     map[string]any
		told     bool
	}{
		"commands":       {tool: "Bash", response: bash, told: true},
		"files":          {tool: "Read", response: map[string]any{"type": "text", "file": map[string]any{"content": half}}, told: true},
		"a server":       {tool: "mcp__x__y", response: []any{map[string]any{"type": "text", "text": half}}, told: true},
		"kept in a file": {tool: "Bash", response: map[string]any{"stdout": half, "persistedOutputPath": "/f"}},
		"an image":       {tool: "Read", response: map[string]any{"type": "image", "file": map[string]any{"base64": half}}},
		"another image":  {tool: "Bash", response: map[string]any{"stdout": half, "isImage": true}},
		"accents":        {tool: "Bash", response: map[string]any{"stdout": strings.Repeat("é", readLimit/4-10)}},
		"by a subagent":  {tool: "Bash", response: bash, more: map[string]any{"agent_id": "a1"}},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, "exit 1")
			in := map[string]any{"tool_name": tc.tool, "tool_response": tc.response, "tool_input": map[string]any{}}
			for k, v := range tc.more {
				in[k] = v
			}
			read := func() bool {
				return strings.Contains(p.hook("passed", in)["hookSpecificOutput"], "not whole files or folders")
			}
			p.hook("prompt", map[string]any{"prompt": "Review it"})
			if read() {
				t.Error("told too early")
			}
			if read() != tc.told {
				t.Errorf("told: %v", !tc.told)
			}
			if read() {
				t.Error("told twice")
			}
			p.hook("prompt", map[string]any{"prompt": "<task-notification>done</task-notification>"})
			if read() {
				t.Error("told again in the same request")
			}
			p.hook("prompt", map[string]any{"prompt": "Now this"})
			if read() {
				t.Error("the new request starts with what the last one read")
			}
		})
	}
}

// A summary can lose details of a report that the user is about to act on.
func TestReportSurvivesCompaction(t *testing.T) {
	p := setup(t, "exit 1")
	say := func(prompt, answer string) {
		p.hook("prompt", map[string]any{"prompt": prompt})
		p.hook("stop", map[string]any{"last_assistant_message": answer})
	}
	after := func(source string) string {
		return p.hook("start", map[string]any{"source": source})["hookSpecificOutput"]
	}
	say("Hi", "Hello")
	if got := after("compact"); got != "" {
		t.Errorf("a short answer came back: %q", got)
	}
	report := strings.Repeat("finding at a.go:1\n", 100)
	say("Audit it", report)
	say("Thanks", "You are welcome")
	p.hook("prompt", map[string]any{"prompt": "Fix it all"}) // compacted in the middle of this one
	if got := after("compact"); !strings.Contains(got, strings.TrimSpace(report)) || !strings.Contains(got, "Audit it") {
		t.Errorf("the report is missing: %q", got)
	}
	if got := after("startup"); got != "" {
		t.Errorf("a new session got it: %q", got)
	}
}

// OpenCode's plugin sends only the command, and a count that fails must not lose the proof.
func TestPassedCheckCountsWithoutTheReading(t *testing.T) {
	command := map[string]any{"command": "go test -run B"}
	for name, tc := range map[string]struct {
		in     map[string]any
		broken bool
	}{
		"only the command": {in: map[string]any{"tool_input": command}},
		"count fails":      {in: map[string]any{"tool_name": "Bash", "tool_input": command, "tool_response": map[string]any{"stdout": "ok"}}, broken: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, "exit 1")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			if err := p.store().Start(work.Plan{Goal: "B", Check: "go test ./...", Tasks: []work.Task{{Title: "B", Check: "go test -run B"}}}); err != nil {
				t.Fatal(err)
			}
			p.write("b.go", "package a // B\n")
			if tc.broken {
				if err := os.MkdirAll(filepath.Join(p.state, "checks", "s1", readFile), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			tc.in["session_id"], tc.in["cwd"] = "s1", p.dir
			body, _ := json.Marshal(tc.in)
			if err := Hook("passed", p.state, bytes.NewReader(body), io.Discard); (err != nil) != tc.broken {
				t.Errorf("error: %v", err)
			}
			if missing, err := p.store().Done(1, ""); err != nil || missing != "" {
				t.Errorf("the check does not count: %q %v", missing, err)
			}
		})
	}
}
