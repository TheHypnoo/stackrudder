package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkCommands(t *testing.T) {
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
	t.Setenv("HOME", dir) // a home kept in Git is left out on purpose, and the answer says so
	stderr.Reset()
	if code := run([]string{"set", "--project", "STACKRUDDER_CHECK", "auto"}, nil, &out, &stderr); code == 0 || !strings.Contains(stderr.String(), "home directory") {
		t.Errorf("%d %s", code, stderr.String())
	}
}

func TestDoctorReportsBrokenSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"doctor"}, nil, &out, &stderr); code != 1 || !strings.Contains(out.String(), "✗ "+filepath.Join(home, "settings.json")) {
		t.Errorf("%d\n%s", code, out.String())
	}
}
