package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckedCommand(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	t.Chdir(repo)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	os.WriteFile("a.go", []byte("package a\n"), 0o600)
	git("add", ".")
	git("commit", "-q", "-m", "a")
	checked := git("rev-parse", "HEAD^{tree}")
	os.WriteFile("a.go", []byte("package a // later\n"), 0o600)
	git("commit", "-q", "-am", "b")
	os.MkdirAll(filepath.Join(home, "checks"), 0o700)
	records := `{"session":"s","outcome":"defect","reason":"x","tree":"` + checked + `"}` + "\n" +
		`{"session":"s","outcome":"fixed","reason":"the test passes","tree":"` + checked + `"}` + "\n"
	os.WriteFile(filepath.Join(home, "checks", "checks.jsonl"), []byte(records), 0o600)
	for rev, want := range map[string]int{"HEAD~1": 0, "HEAD": 1, "nope": 2} {
		var out, stderr bytes.Buffer
		if code := run([]string{"checked", rev}, nil, &out, &stderr); code != want {
			t.Errorf("%s: exit %d, want %d: %s%s", rev, code, want, out.String(), stderr.String())
		}
	}
	os.WriteFile(filepath.Join(home, "checks", "checks.jsonl"), []byte(records+`{"session":"s","outcome":"left as is","tree":"`+checked+`"}`+"\n"), 0o600)
	if code := run([]string{"checked", "HEAD~1"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Error("a later check that did not pass must win")
	}
	for _, outcome := range []string{"pass", "fixed"} {
		line := `{"session":"s","outcome":"` + outcome + `","partial":true,"tree":"` + checked + `"}`
		if err := os.WriteFile(filepath.Join(home, "checks", "checks.jsonl"), []byte(line+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if code := run([]string{"checked", "HEAD~1"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
			t.Errorf("partial %s passed merge gate", outcome)
		}
	}
}
