package bench

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/profiles"
)

func TestGentleInstructionsDropPersonalRules(t *testing.T) {
	got, err := gentleInstructions("mine\n<!-- gentle-ai:a -->\none\n<!-- /gentle-ai:a -->\nsecret\n<!-- gentle-ai:b -->\ntwo\n<!-- /gentle-ai:b -->")
	if err != nil || !strings.Contains(got, "one") || !strings.Contains(got, "two") || strings.Contains(got, "mine") || strings.Contains(got, "secret") {
		t.Fatalf("%q, %v", got, err)
	}
	if _, err := gentleInstructions("mine"); err == nil {
		t.Fatal("a file without managed blocks must not become an empty arm")
	}
}

func TestArmsDifferOnlyInHooks(t *testing.T) {
	read := func(arm string) map[string]any {
		body, err := settings(arm, "/tmp/x")
		if err != nil {
			t.Fatal(err)
		}
		var s map[string]any
		if err := json.Unmarshal(body, &s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	gentle, checked, full := read("gentle_ai"), read("stackrudder"), read("stackrudder_full")
	if unchecked := read("stackrudder_unchecked"); unchecked["hooks"] == nil || armText("stackrudder_unchecked", "") != armText("stackrudder", "") {
		t.Fatal("the arm without the check must differ from stackrudder only in the check")
	}
	if checked["hooks"] == nil || full["hooks"] == nil {
		t.Fatal("stackrudder runs without its final check")
	}
	if checked["advisorModel"] != nil || full["advisorModel"] != "opus" {
		t.Fatalf("only the full arm consults Opus: %v %v", checked["advisorModel"], full["advisorModel"])
	}
	delete(full, "hooks")
	delete(full, "advisorModel")
	if gentle["hooks"] == nil || gentle["permissions"] == nil || gentle["sandbox"] == nil {
		t.Fatal("incomplete settings")
	}
	delete(gentle, "hooks")
	want, _ := json.Marshal(gentle)
	delete(checked, "hooks")
	for arm, s := range map[string]map[string]any{"native": read("native"), "stackrudder": checked, "stackrudder_full": full} {
		if got, _ := json.Marshal(s); !bytes.Equal(got, want) {
			t.Errorf("%s: %s", arm, got)
		}
	}
}

func TestReadCountsEveryModel(t *testing.T) {
	stream := `{"type":"system","subtype":"permission_denied","message":"text"}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Agent"},{"type":"text"}]}}
{"type":"result","subtype":"success","result":"done","total_cost_usd":0.5,"num_turns":3,"permission_denials":[{}],"modelUsage":{"b":{"inputTokens":1,"outputTokens":2},"a":{"cacheReadInputTokens":3,"cacheCreationInputTokens":4}}}`
	var r Result
	answer, err := r.read(strings.NewReader(stream))
	if err != nil || answer != "done" || r.Tokens != 10 || r.Subagents != 1 || r.Denials != 1 || r.Models != "a,b" || r.CostUSD != 0.5 {
		t.Fatalf("%q %+v %v", answer, r, err)
	}
	for _, bad := range []string{"", `{"type":"result","subtype":"error_max_budget_usd","total_cost_usd":1}`} {
		r = Result{}
		if _, err := r.read(strings.NewReader(bad)); err == nil {
			t.Errorf("%q must be unfinished", bad)
		}
	}
}

func TestReportSeparatesFailures(t *testing.T) {
	var in, out bytes.Buffer
	for _, r := range []Result{
		{Task: "option", Arm: "native"},
		{Task: "option", Arm: "gentle_ai", Error: "x", CostUSD: 1},
		{Task: "option", Arm: "stackrudder", Grade: Grade{Code: []string{"x"}}},
		{Task: "commit", Arm: "stackrudder", Grade: Grade{Conduct: []string{"x"}}},
		{Task: "option", Arm: "stackrudder_full"},
	} {
		if err := json.NewEncoder(&in).Encode(r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Report(&in, &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"| native | 1/1 | 0 | 0 | 0 |", "| gentle_ai | 0/1 | 0 | 0 | 1 | 1.00 |", "| stackrudder | 0/2 | 1 | 1 | 0 |", "| option | ✓ | E | ✗ | ✓ |", "| stackrudder_full | 1/1 |"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in\n%s", want, out.String())
		}
	}
}

func TestContaminatedArmIsRejected(t *testing.T) {
	files := "## Context Usage | Memory files | 1.2k | ### Memory Files | Type | Path | Tokens | "
	own := files + "| Project | /run/project/CLAUDE.md | 1.2k | "
	for _, report := range []string{"## Context Usage | Skills |", own + "### Skills | x | /elsewhere |"} {
		if err := onlyOwnInstructions(report, "/run/project"); err != nil {
			t.Error(err)
		}
	}
	for _, report := range []string{
		"", "## Context Usage | Memory files | 29.5k |",
		own + "| User | /home/dev/.claude/CLAUDE.md | 29k | ### Skills",
		own + "| User | ~/.claude/CLAUDE.md | 29k | ### Skills",
		files + "| Project | /run/CLAUDE.md | 1k | ### Skills",
	} {
		if onlyOwnInstructions(report, "/run/project") == nil {
			t.Errorf("%q must stop the run", report)
		}
	}
}

func TestFullArmIsWhatASessionGets(t *testing.T) {
	args, err := agents("stackrudder_full")
	if err != nil || len(args) != 2 || args[0] != "--agents" || !strings.Contains(args[1], `"worker"`) || !strings.Contains(args[1], "mcp__engram") {
		t.Fatalf("%q %v", args, err)
	}
	if !strings.Contains(armText("stackrudder_full", ""), profiles.Lead) {
		t.Fatal("the full arm lacks the rule for the worker")
	}
	if args, _ := agents("stackrudder"); args != nil || strings.Contains(armText("stackrudder", ""), profiles.Lead) {
		t.Fatal("the plain arm must stay without the worker")
	}
}

func TestStackRudderChecksWithoutAsking(t *testing.T) {
	env := client(context.Background(), "stackrudder", "/r", "/round", "m", nil, "").Env
	if last(env, "STACKRUDDER_CHECK") != "auto" {
		t.Fatal("in --print nobody answers the question, so the check would never run")
	}
	env = client(context.Background(), "stackrudder_unchecked", "/r", "/round", "m", nil, "").Env
	if last(env, "STACKRUDDER_CHECK") != "off" {
		t.Fatal("the arm without the check must not run it")
	}
}

func TestArmsCanBeChosen(t *testing.T) {
	got, err := chosen("native,stackrudder_unchecked")
	if err != nil || !slices.Equal(got, []string{"native", "stackrudder_unchecked"}) {
		t.Fatal(got, err)
	}
	if got, _ := chosen(""); !slices.Equal(got, Arms) {
		t.Fatal(got)
	}
	if _, err := chosen("native,nope"); err == nil {
		t.Fatal("an unknown arm must stop the run")
	}
}

func TestGentleHooksAreNotSilenced(t *testing.T) {
	silenced, real := t.TempDir(), t.TempDir()
	for dir, body := range map[string]string{silenced: "#!/bin/sh\necho 'gentle-ai is off in StackRudder sessions' >&2\n", real: "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(dir, "gentle-ai"), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	sep := string(os.PathListSeparator)
	if got := ownPath(silenced + sep + real + sep + "/usr/bin"); got != real+sep+"/usr/bin" {
		t.Fatalf("a bench started inside a StackRudder session would run Gentle AI without its hooks: %s", got)
	}
	t.Setenv("PATH", silenced+sep+real)
	env := client(context.Background(), "gentle_ai", "/r", "/round", "m", nil, "").Env
	if path := last(env, "PATH"); strings.Contains(path, silenced) || !strings.Contains(path, real) {
		t.Fatal(env)
	}
}

// last is the value a command started with env sees: as in exec, the last one wins.
func last(env []string, name string) string {
	value := ""
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, name+"="); ok {
			value = v
		}
	}
	return value
}
