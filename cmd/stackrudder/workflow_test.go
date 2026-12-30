package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
	"github.com/TheHypnoo/stackrudder/internal/history"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

func TestWorkflowCLI(t *testing.T) {
	base := t.TempDir()
	work, state := filepath.Join(base, "work"), filepath.Join(base, "state")
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	sqlite, err := exec.LookPath("sqlite3")
	if err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("needs sqlite3")
		}
		t.Fatal(err)
	}
	fake.Link(t, sqlite, filepath.Join(base, "sqlite3"))
	t.Setenv("PATH", base)
	t.Setenv("TEST_REVIEW_REPLY", strconv.Quote(`{"kind":"pass","reason":"none","evidence":"verified"}`))
	script := `echo "$@" >> calls
prompt=$(/bin/cat)
case "$prompt" in
 *"Independently verify"*) [ "$4" = "--output-schema" ] && [ -f "$5" ] || exit 6
 /bin/cat "$5" > schema-copy
 msg="$TEST_REVIEW_REPLY" ;;
 *"Investigate the relevant"*) msg='"private-evidence"' ;;
 *"private-evidence"*) msg='"private-answer"' ;;
 *) exit 5 ;;
esac
echo '{"type":"turn.started"}'
printf '{"type":"item.completed","item":{"type":"agent_message","text":%s}}\n' "$msg"
echo '{"type":"turn.completed","usage":{"input_tokens":5,"cached_input_tokens":1,"output_tokens":2}}'
`
	fake.Program(t, base, "codex", script)
	data, err := os.ReadFile("../../examples/terminal/workflow.json")
	if err != nil {
		t.Fatal(err)
	}
	call := func(want int, args ...string) []byte {
		t.Helper()
		var out, stderr bytes.Buffer
		code := run(args, bytes.NewReader(data), &out, &stderr)
		if code != want || (code == 0) != (stderr.Len() == 0) || code != 0 && out.Len() != 0 {
			t.Fatalf("%v: %d %q %q", args, code, out.String(), stderr.String())
		}
		return out.Bytes()
	}
	if !bytes.Contains(call(0, "route"), []byte(`"attempts":3`)) {
		t.Fatal("missing route budget")
	}
	call(0, "session", "init-db", state, "3")
	call(2, "workflow", state, work)
	call(1, "workflow", "--live", state, work)
	var report orchestration.Report
	if err := json.Unmarshal(call(0, "workflow", "--live-write", state, work), &report); err != nil || report.Answer != "private-answer" || len(report.Results) != 3 {
		t.Fatal(report, err)
	}
	call(1, "workflow", "--live-write", state, work)
	raw := call(0, "session", "history", state)
	var h history.History
	if err := json.Unmarshal(raw, &h); err != nil || h.Reserved != 3 || bytes.Contains(raw, []byte("private-")) || h.Entries[2].Result.Status != "completed" {
		t.Fatal(string(raw), err)
	}
	if data, err := os.ReadFile(work + "/schema-copy"); err != nil || string(data) != policy.ReviewSchema {
		t.Fatal("missing reviewer schema")
	}
	calls, _ := os.ReadFile(filepath.Join(work, "calls"))
	if strings.Count(string(calls), "--sandbox=read-only") != 2 || strings.Count(string(calls), "--sandbox=workspace-write") != 1 {
		t.Fatal(string(calls))
	}
	t.Setenv("TEST_REVIEW_REPLY", strconv.Quote(`{"kind":"insufficient_evidence","reason":"tests","evidence":"sensitive-test-output"}`))
	db := state + "-review"
	call(0, "session", "init-db", db, "3")
	var stdout, diagnostic bytes.Buffer
	code := run([]string{"workflow", "--live-write", db, work}, bytes.NewReader(data), &stdout, &diagnostic)
	if code != 1 || stdout.Len() != 0 || diagnostic.String() != "workflow: reviewer: rejected: insufficient_evidence: tests\n" {
		t.Fatalf("exit %d, stdout=%q diagnostic=%q", code, stdout.String(), diagnostic.String())
	}
	historyJSON := call(0, "session", "history", db)
	if bytes.Contains(historyJSON, []byte("sensitive-test-output")) || !bytes.Contains(historyJSON, []byte(`"review":{"kind":"insufficient_evidence","reason":"tests"}`)) {
		t.Fatal("expected only the normalized verdict in history")
	}
	t.Setenv("TEST_REVIEW_REPLY", strconv.Quote(`{"kind":"pass","reason":"none","evidence":"verified"}`))
	data = bytes.Replace(data, []byte(`"risk":`), []byte(`"verify":[{"kind":"go_syntax","path":"result.go"},{"kind":"json_valid","path":"result.json"}],"risk":`), 1)
	if err := os.WriteFile(work+"/result.go", []byte("package result"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, valid := range []bool{false, true} {
		db := state + "-bad"
		content := "{"
		want := 1
		status := "check_failed"
		if valid {
			db = state + "-good"
			content = "{}"
			want = 0
			status = "completed"
		}
		if err := os.WriteFile(work+"/result.json", []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		call(0, "session", "init-db", db, "3")
		call(want, "workflow", "--live-write", db, work)
		var audit history.History
		if err := json.Unmarshal(call(0, "session", "history", db), &audit); err != nil || len(audit.Entries) != 3 || audit.Entries[1].Result.Status != status {
			t.Fatal(audit, err)
		}
		if !valid && audit.Entries[2].Result.Status != "reserved" {
			t.Fatal("reviewer ran after failed check")
		}
	}
}

func TestObserveDoesNotExposeContent(t *testing.T) {
	data, err := os.ReadFile("../../examples/terminal/turn.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	code := run([]string{"observe"}, bytes.NewReader(data), &out, &stderr)
	if code != 0 || stderr.Len() != 0 || strings.Contains(out.String(), "private") || !strings.Contains(out.String(), `"uncached_input_tokens":30`) {
		t.Fatalf("%d: %s %s", code, &out, &stderr)
	}
}
