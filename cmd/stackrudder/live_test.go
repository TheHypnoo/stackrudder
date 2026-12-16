package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessionCommands(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	var out, stderr bytes.Buffer
	if code := run([]string{"session", "init", dir, "2"}, nil, &out, &stderr); code != 0 || out.String() != "{\"limit\":2,\"used\":0}\n" || stderr.Len() != 0 {
		t.Fatalf("%d: %s %s", code, &out, &stderr)
	}
	out.Reset()
	if code := run([]string{"session", "status", dir}, nil, &out, &stderr); code != 0 || out.String() != "{\"limit\":2,\"used\":0}\n" || stderr.Len() != 0 {
		t.Fatalf("%d: %s %s", code, &out, &stderr)
	}
}

func TestLiveRunUsesSession(t *testing.T) {
	base := t.TempDir()
	state, work := filepath.Join(base, "state"), filepath.Join(base, "work")
	if err := os.MkdirAll(filepath.Join(work, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", base)
	script := `#!/bin/sh
echo "$@" >> calls
/bin/cat > prompt
echo '{"type":"turn.started"}'
echo '{"type":"turn.completed","usage":{"input_tokens":11,"cached_input_tokens":3}}'
echo private >&2
exit "${FAKE_EXIT:-0}"
`
	if err := os.WriteFile(filepath.Join(base, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_EXIT", "0")
	request, err := os.ReadFile("../../examples/terminal/lookup.json")
	if err != nil {
		t.Fatal(err)
	}
	call := func(args []string, input string, want int) string {
		t.Helper()
		var out, stderr bytes.Buffer
		code := run(args, strings.NewReader(input), &out, &stderr)
		if code != want || (code == 0) != (stderr.Len() == 0) || code != 0 && out.Len() != 0 || strings.Contains(stderr.String(), "private") {
			t.Fatalf("%v: %d %q %q", args, code, out.String(), stderr.String())
		}
		return out.String()
	}
	call([]string{"session", "init", state, "2"}, "", 0)
	args := []string{"run", "--live", state, work}
	raw := string(request)
	call([]string{"run", state, work}, raw, 2)
	call(args, "{}", 1)
	call([]string{"run", "--live-write", state, work}, raw, 1)
	call([]string{"run", "--live", state, base}, raw, 1)
	if report := call(args, raw, 0); !strings.Contains(report, `"uncached_input_tokens":8`) || !strings.Contains(report, `"elapsed_ms":`) {
		t.Fatal(report)
	}
	call(args, raw, 1)
	t.Setenv("FAKE_EXIT", "3")
	call(args, strings.Replace(raw, "lookup-1", "other", 1), 1)
	call(args, strings.Replace(raw, "lookup-1", "third", 1), 1)
	calls, _ := os.ReadFile(filepath.Join(work, "calls"))
	prompt, _ := os.ReadFile(filepath.Join(work, "prompt"))
	if strings.Count(string(calls), "--sandbox=read-only") != 2 || !strings.Contains(string(prompt), "Do not edit") || call([]string{"session", "status", state}, "", 0) != "{\"limit\":2,\"used\":2}\n" {
		t.Fatalf("calls: %s", calls)
	}
	t.Setenv("FAKE_EXIT", "0")
	writes := filepath.Join(base, "writes")
	call([]string{"session", "init", writes, "1"}, "", 0)
	bug := strings.NewReplacer(`"lookup"`, `"bug"`, "read-only", "isolated-workspace").Replace(raw)
	call([]string{"run", "--live", writes, work}, bug, 1)
	call([]string{"run", "--live-write", writes, work}, bug, 0)
	calls, _ = os.ReadFile(filepath.Join(work, "calls"))
	if strings.Count(string(calls), "--sandbox=workspace-write") != 1 {
		t.Fatal(string(calls))
	}
}

func TestLiveSymlinkParent(t *testing.T) {
	base := t.TempDir()
	for _, dir := range []string{"/work/.git", "/target/work/.git", "/target/child"} {
		if err := os.MkdirAll(base+dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink("target/child", base+"/link"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", base)
	script := `#!/bin/sh
pwd -P > launched
echo '{"type":"turn.started"}'
echo '{"type":"turn.completed"}'
`
	if err := os.WriteFile(base+"/codex", []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	request, err := os.ReadFile("../../examples/terminal/lookup.json")
	if err != nil {
		t.Fatal(err)
	}
	bug := strings.NewReplacer(`"lookup"`, `"bug"`, "read-only", "isolated-workspace").Replace(string(request))
	call := func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if run(args, strings.NewReader(bug), &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		return out.String()
	}
	for _, dir := range []string{base, base + "/target"} {
		call("session", "init", dir+"/state", "1")
	}
	prefix := base + "/link/../"
	call("run", "--live-write", prefix+"state", prefix+"work")
	if _, err := os.Stat(base + "/work/launched"); !os.IsNotExist(err) {
		t.Error("wrong checkout used")
	}
	if _, err := os.Stat(base + "/target/work/launched"); err != nil {
		t.Error(err)
	}
	if !strings.Contains(call("session", "status", base+"/state"), `"used":0`) || !strings.Contains(call("session", "status", base+"/target/state"), `"used":1`) {
		t.Error("wrong session charged")
	}
}

func TestLiveRejectsOverlapThroughSymlinkPWD(t *testing.T) {
	request, err := os.ReadFile("../../examples/terminal/lookup.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, relative := range []string{"workspace", "session"} {
		t.Run(relative, func(t *testing.T) {
			base := t.TempDir()
			state, work := base+"/state", base+"/work"
			if relative == "workspace" {
				work = state + "/work"
			} else {
				state = work + "/state"
			}
			if err := os.MkdirAll(filepath.Dir(state), 0700); err != nil {
				t.Fatal(err)
			}
			var out, stderr bytes.Buffer
			if run([]string{"session", "init", state, "1"}, nil, &out, &stderr) != 0 {
				t.Fatal(stderr.String())
			}
			if err := os.MkdirAll(work+"/.git", 0700); err != nil {
				t.Fatal(err)
			}
			alias := base + "/alias"
			nested := work
			args := []string{"run", "--live", state, "."}
			if relative == "session" {
				nested = state
				args = []string{"run", "--live", ".", work}
			}
			if err := os.Symlink(nested, alias); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(base+"/codex", []byte("#!/bin/sh\necho called > launched\n"), 0700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", base)
			t.Chdir(alias)
			t.Setenv("PWD", alias)
			out.Reset()
			code := run(args, bytes.NewReader(request), &out, &stderr)
			if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "session and workspace must be separate") {
				t.Errorf("exit %d: %s %s", code, &out, &stderr)
			}
			if _, err := os.Stat(work + "/launched"); !os.IsNotExist(err) {
				t.Error("launched despite overlap")
			}
			out.Reset()
			stderr.Reset()
			if run([]string{"session", "status", state}, nil, &out, &stderr) != 0 || out.String() != "{\"limit\":1,\"used\":0}\n" {
				t.Errorf("unexpected state: %s %s", &out, &stderr)
			}
		})
	}
}
