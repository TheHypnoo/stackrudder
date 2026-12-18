package work

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func project(t *testing.T) Store {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	s, err := For(t.TempDir(), dir, "s")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func plan(check string, tasks ...string) Plan {
	p := Plan{Goal: "g", Check: check}
	for _, title := range tasks {
		p.Tasks = append(p.Tasks, Task{Title: title})
	}
	return p
}

func TestPlansThatProveNothingAreRefused(t *testing.T) {
	s := project(t)
	for name, p := range map[string]Plan{
		"no goal": {Check: "go test", Tasks: plan("", "a").Tasks}, "no tasks": plan("go test"), "no whole check": plan("", "a"),
		"pipe": plan("go test | tail", "a"), "always passes": plan("go test || true", "a"), "several": plan("go test; true", "a"), "no title": plan("go test", " "),
	} {
		if err := s.Start(p); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if w, _ := s.Active(); w != nil {
		t.Error("a refused plan was kept")
	}
}

func TestMessagesArriveTogether(t *testing.T) {
	s := project(t)
	if err := s.Start(plan("go test", "a")); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Go(func() {
			if err := s.Hear(fmt.Sprint("m", i)); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if w, err := s.Active(); err != nil || len(w.Messages) != 20 {
		t.Errorf("lost messages: %v %v", w, err)
	}
}

func TestLateWorkKeepsTheFirstRequest(t *testing.T) {
	s := project(t)
	for i := range 15 {
		if err := s.Hear(fmt.Sprint("m", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Start(plan("go test", "a")); err != nil {
		t.Fatal(err)
	}
	w, err := s.Active()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(w.Messages, " "); got != "m0 m5 m6 m7 m8 m9 m10 m11 m12 m13 m14" {
		t.Errorf("kept: %s", got)
	}
}

func TestBriefTextIsBounded(t *testing.T) {
	w := Work{Goal: "g", Messages: []string{"first " + strings.Repeat("x", 50_000)}}
	for i := range 100 {
		w.Messages = append(w.Messages, fmt.Sprintf("message-%d %s", i, strings.Repeat("y", 5_000)))
	}
	brief, full := w.Text(true, ""), w.Text(false, "")
	if len(brief) > 9_000 || !strings.Contains(brief, "first ") || !strings.Contains(brief, "message-99") || !strings.Contains(brief, "95 messages left out") {
		t.Errorf("%d bytes: %.200s", len(brief), brief)
	}
	if !strings.Contains(full, "message-50") || len(full) < 500_000 {
		t.Error("the full text left something out")
	}
}

func TestEndedWorkIsKept(t *testing.T) {
	s := project(t)
	if err := s.Start(plan("go test", "a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Archive("abandoned: x"); err != nil {
		t.Fatal(err)
	}
	kept, _ := filepath.Glob(filepath.Join(s.dir, "ended-*.json"))
	if len(kept) != 1 {
		t.Fatalf("kept %v", kept)
	}
	if body, _ := os.ReadFile(kept[0]); !strings.Contains(string(body), "abandoned: x") {
		t.Error("the reason is missing")
	}
	if err := s.Start(plan("go test", "b")); err != nil {
		t.Error(err)
	}
}

func TestEnds(t *testing.T) {
	for script, want := range map[string]bool{
		"go test": true, "cd a && go test": true, "cat <<'E'\nE\ngo test": true, "a; go test": true,
		"go test | tail": false, "go test && rm x": false, "echo go test": false, "a || go test": false, "": false,
		"go test 2>&1": true, "go test 2>&1 | tail -5": false, "set -o pipefail; go test 2>&1 | tail -5": true,
		"set -euo pipefail\ngo test | head": true, "set -o pipefail; go test | tail; true": false, "set -o pipefail; go test | tail > a.go": false,
	} {
		if got := Ends(script, "go test"); got != want {
			t.Errorf("%q: %v", script, got)
		}
	}
	if Ends("anything", "") {
		t.Error("an empty check proves nothing")
	}
}

func TestProves(t *testing.T) {
	checks := []string{"go test", "go vet"}
	for script, want := range map[string]bool{
		"go test": true, "go test && go vet && stackrudder work done 1": true,
		"go test && stackrudder work done 1 'a' 2>&1 | tail -5": true,
		"go test && stackrudder work done 1 || true":            false,
		"go test && stackrudder work note x & rm a.go":          false,
		"go test && stackrudder work done 1 2>&1":               true,
		"go test && stackrudder work done 1; true":              false,
		"go test && stackrudder work show | tee a.go":           false,
		"cd /p && go test": true, "cd \"/p\" && go test": true,
		"cd sub && go test": false, "cd /p/sub && go test": false, "cd $DIR && go test": false,
		"pushd sub && go test": false, "(cd sub; go test": false, "cd && go test": false, "cd sub\ngo test": false,
		"echo a && go test": true,
	} {
		if got := proves(script, "go test", checks, "/p", "/p"); got != want {
			t.Errorf("%q: %v", script, got)
		}
	}
	// Claude Code reports the directory after the command, unless it went back to the first one.
	if !proves("cd sub && go test", "go test", checks, "/p/sub", "/p/sub") || !proves("cd sub && go test", "go test", checks, "/p", "/p/sub") || proves("go test", "go test", checks, "/p/sub", "/p") {
		t.Error("the directory is wrong")
	}
}
