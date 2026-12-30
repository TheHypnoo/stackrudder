package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func TestWorkCommands(t *testing.T) {
	t.Setenv("STACKRUDDER_CLIENT", "claude") // the hook, not the command, supplies the proof
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Chdir(dir)
	t.Setenv("STACKRUDDER_HOME", t.TempDir())
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 0, "stackrudder work start GOAL"},
		{[]string{"show"}, 0, "No tracked work"},
		{[]string{"done", "1"}, 1, "no tracked work"},
		{[]string{"start", "goal", "make test", "only a title"}, 1, "expected: start"},
		{[]string{"start", "goal", "make test", "first", "make first", "second", ""}, 0, "Next: task 1, first"},
		{[]string{"done", "1"}, 0, "closes as soon as its check passes"},
		{[]string{"done", "2"}, 1, "no check"},
		{[]string{"done", "2", "read", "it"}, 0, "Next: task 1"},
		{[]string{"done", "9"}, 1, "no task 9"},
		{[]string{"done"}, 1, "number"},
		{[]string{"drop", "1"}, 1, "reason"},
		{[]string{"drop", "1", "not wanted"}, 0, "make test"},
		{[]string{"add", "third", "make third"}, 0, "task 3, third"},
		{[]string{"note", "chose B"}, 0, "Saved"},
		{[]string{"show"}, 0, "- chose B"},
		{[]string{"show"}, 0, "1. [dropped] first (check: make first) - not wanted"},
		{[]string{"nonsense"}, 1, "unknown command"},
		{[]string{"abandon"}, 1, "reason"},
		{[]string{"abandon", "user said so"}, 0, "ended"},
		{[]string{"show"}, 0, "No tracked work"},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"work"}, c.args...), strings.NewReader(""), &out, &stderr)
		if code != c.code || !strings.Contains(out.String()+stderr.String(), c.want) {
			t.Errorf("%v: %d %s%s", c.args, code, out.String(), stderr.String())
		}
	}
}

func TestReviewNeedsASession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	t.Setenv("STACKRUDDER_CLIENT", "claude")
	t.Setenv("CLAUDE_CODE_SESSION_ID", "s1")
	var out, stderr bytes.Buffer
	if code := run([]string{"review"}, nil, &out, &stderr); code != 1 || !strings.Contains(stderr.String(), "StackRudder session") {
		t.Fatalf("%d %s", code, stderr.String())
	}
	if err := os.MkdirAll(filepath.Join(home, "checks", "s1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "checks", "s1", "state.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"review"}, nil, &out, &stderr); code != 0 || !strings.Contains(out.String(), "runs when you stop") {
		t.Fatalf("%d %s", code, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(home, "checks", "s1", "review")); err != nil {
		t.Error("the consent was not recorded")
	}
}

func TestSetForOneCheckout(t *testing.T) {
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Chdir(dir)
	t.Setenv("STACKRUDDER_HOME", t.TempDir())
	t.Setenv("STACKRUDDER_CHECK", "")
	os.Unsetenv("STACKRUDDER_CHECK")
	var out, stderr bytes.Buffer
	if code := run([]string{"set", "--project", "STACKRUDDER_CHECK", "auto"}, nil, &out, &stderr); code != 0 {
		t.Fatal(stderr.String())
	}
	if !strings.Contains(out.String(), "auto") || !strings.Contains(out.String(), "this checkout") {
		t.Errorf("%s", out.String())
	}
	if code := run([]string{"set", "--project", "STACKRUDDER_CHECK"}, nil, &out, &stderr); code != 1 {
		t.Error("a name without a value was accepted")
	}
	fake.Home(t, dir) // a home kept in Git is left out on purpose, and the answer says so
	stderr.Reset()
	if code := run([]string{"set", "--project", "STACKRUDDER_CHECK", "auto"}, nil, &out, &stderr); code == 0 || !strings.Contains(stderr.String(), "home directory") {
		t.Errorf("%d %s", code, stderr.String())
	}
}

func TestReviewStatusCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	t.Setenv("STACKRUDDER_CLIENT", "codex")
	t.Setenv("CODEX_THREAD_ID", "local")
	t.Setenv("STACKRUDDER_CHECK", "")
	dir := filepath.Join(home, "checks", "local")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	check := func(args []string, code int, want string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if got := run(args, nil, &out, &stderr); got != code || !strings.Contains(out.String()+stderr.String(), want) {
			t.Fatalf("%v: %d %s%s", args, got, out.String(), stderr.String())
		}
	}
	check([]string{"review", "status"}, 0, "none")
	check([]string{"review"}, 0, "requested")
	check([]string{"review", "status"}, 0, "requested")
	check([]string{"review", "status"}, 0, "requested")
	t.Setenv("STACKRUDDER_CHECK", "off")
	check([]string{"review"}, 1, "disabled")
}

func TestReviewStatusHelp(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"help", "session"}, nil, &out, &stderr); code != 0 || !strings.Contains(out.String(), "--session") || !strings.Contains(out.String(), "later risky changes") || !strings.Contains(out.String(), "quota") {
		t.Fatalf("missing approval scope: %s %s", out.String(), stderr.String())
	}
}
