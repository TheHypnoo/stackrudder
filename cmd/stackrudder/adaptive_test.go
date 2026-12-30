package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func TestAdaptiveRouteExplainsAndRedactsEvidence(t *testing.T) {
	data, err := os.ReadFile("../../examples/terminal/workflow.json")
	if err != nil {
		t.Fatal(err)
	}
	input := strings.Replace(string(data), "{", `{"adaptive":{"complexity":"broad","max_attempts":3,"evidence":{"task":"empty-fields","snapshot":"synthetic-v1","summary":"private note"}},`, 1)
	var out, stderr bytes.Buffer
	code := run([]string{"route"}, strings.NewReader(input), &out, &stderr)
	if code != 0 || stderr.Len() != 0 || !strings.Contains(out.String(), `"attempts":2`) || !strings.Contains(out.String(), "reuse_evidence") || strings.Contains(out.String(), "private note") {
		t.Fatal(code, out.String(), stderr.String())
	}
}

func TestLocalCheckNeedsNoProvider(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		data string
		code int
	}{{"{}", 0}, {"{", 1}} {
		if err := os.WriteFile(dir+"/data.json", []byte(tc.data), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		code := run([]string{"check", dir}, strings.NewReader(`[{"kind":"json_valid","path":"data.json"}]`), &out, &stderr)
		if code != tc.code || (code == 0) != (stderr.Len() == 0) || code == 0 && !strings.Contains(out.String(), `"attempts":0`) || code != 0 && out.Len() != 0 {
			t.Fatal(code, out.String(), stderr.String())
		}
	}
}

func TestSessionBudgetRemovesOnlyOptionalExploration(t *testing.T) {
	base := t.TempDir()
	work := filepath.Join(base, "work")
	if err := os.MkdirAll(work+"/.git", 0700); err != nil {
		t.Fatal(err)
	}
	sql, err := exec.LookPath("sqlite3")
	if err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("needs sqlite3")
		}
		t.Fatal(err)
	}
	fake.Link(t, sql, base+"/sqlite3")
	t.Setenv("PATH", base)
	script := `echo "$@" >> calls
echo '{"type":"turn.started"}'
printf '%s\n' '{"type":"item.completed","item":{"type":"agent_message","text":"{\"kind\":\"pass\",\"reason\":\"none\",\"evidence\":\"verified\"}"}}'
echo '{"type":"turn.completed"}'
`
	fake.Program(t, base, "codex", script)
	raw, err := os.ReadFile("../../examples/terminal/workflow.json")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.Replace(raw, []byte("{"), []byte(`{"adaptive":{"complexity":"broad","max_attempts":3},`), 1)
	var out, stderr bytes.Buffer
	for _, limit := range []string{"1", "2"} {
		dir := base + "/" + limit
		if run([]string{"session", "init-db", dir, limit}, nil, &out, &stderr) != 0 {
			t.Fatal(stderr.String())
		}
		out.Reset()
		code := run([]string{"workflow", "--live-write", dir, work}, bytes.NewReader(data), &out, &stderr)
		if limit == "1" {
			if code != 1 || out.Len() != 0 || stderr.Len() == 0 {
				t.Fatal(code, out.String())
			}
			if _, err := os.Stat(work + "/calls"); !os.IsNotExist(err) {
				t.Fatal("launched without budget")
			}
		} else if code != 0 || stderr.Len() != 0 || strings.Contains(out.String(), "specialist") || !strings.Contains(out.String(), "reviewer") {
			t.Fatal(code, out.String(), stderr.String())
		}
		out.Reset()
		stderr.Reset()
	}
}
