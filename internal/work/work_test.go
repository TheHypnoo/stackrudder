package work

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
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

// A hook has 30 seconds, and what the user said is lost when it gives up sooner.
func TestMessageOutlivesALockLeftByADeadProcess(t *testing.T) {
	t.Parallel()
	s := project(t)
	if err := s.Start(plan("go test", "a")); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(s.dir, "lock")
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	left := time.Now().Add(-9 * time.Second)
	if err := os.Chtimes(lock, left, left); err != nil {
		t.Fatal(err)
	}
	if err := s.Hear("m"); err != nil {
		t.Error(err)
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

// The user sees the work in the checkout while it is tracked, and Git, the snapshots and so
// the proofs never see that file.
func TestTheCheckoutShowsTheWork(t *testing.T) {
	s := project(t)
	before, err := s.Tree.Take()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(plan("go test", "a")); err != nil {
		t.Fatal(err)
	}
	if err := s.Note("chose the short path"); err != nil {
		t.Fatal(err)
	}
	shown := filepath.Join(s.Tree.Root, ".stackrudder", "work.md")
	if body, err := os.ReadFile(shown); err != nil || !strings.Contains(string(body), "chose the short path") || !strings.Contains(string(body), "[open] a") {
		t.Fatalf("%s %v", body, err)
	}
	if after, err := s.Tree.Take(); err != nil || after != before {
		t.Errorf("the file changed the snapshot: %s %s %v", before, after, err)
	}
	if out, err := exec.Command("git", "-C", s.Tree.Root, "status", "--porcelain").Output(); err != nil || len(out) > 0 {
		t.Errorf("Git sees it: %q %v", out, err)
	}
	if err := s.Archive("done"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(shown)); err == nil {
		t.Error("the file stayed after the work ended")
	}
	// A file of the user's in that folder stays, and so does the folder.
	if err := s.Start(plan("go test", "b")); err != nil {
		t.Fatal(err)
	}
	own := filepath.Join(filepath.Dir(shown), "mine.txt")
	if err := os.WriteFile(own, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Archive("done"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(own); err != nil {
		t.Errorf("the user's file went: %v", err)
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
	p, sub, shown := "/p", "/p/sub", "/p" // shown is p in a script
	if runtime.GOOS == "windows" {
		p, sub, shown = `C:\p`, `C:\p\sub`, "/c/p"
	}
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
		script = strings.ReplaceAll(script, "/p", shown)
		if got := proves(script, "go test", checks, p, p); got != want {
			t.Errorf("%q: %v", script, got)
		}
	}
	// Claude Code reports the directory after the command, unless it went back to the first one.
	if !proves("cd sub && go test", "go test", checks, sub, sub) || !proves("cd sub && go test", "go test", checks, p, sub) || proves("go test", "go test", checks, sub, p) {
		t.Error("the directory is wrong")
	}
}

// Ended work is a backup for a while; a project with nothing tracked loses its folder,
// trees included, and active work is never touched.
func TestEndedWorkIsRemovedAfterItsDays(t *testing.T) {
	home := t.TempDir()
	start := func(goal string) Store {
		dir := t.TempDir()
		if out, err := exec.Command("git", "-C", dir, "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, out)
		}
		s, err := For(home, dir, "s")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Start(plan("go test", goal)); err != nil {
			t.Fatal(err)
		}
		return s
	}
	old, recent, active := start("old"), start("recent"), start("active")
	for _, s := range []Store{old, recent} {
		if err := s.Archive("done"); err != nil {
			t.Fatal(err)
		}
	}
	ended, _ := filepath.Glob(filepath.Join(old.dir, "ended-*.json"))
	long := time.Now().Add(-11 * 24 * time.Hour)
	if err := os.Chtimes(ended[0], long, long); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STACKRUDDER_WORK_DAYS", "10")
	if err := Prune(home); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old.dir); err == nil {
		t.Error("the old project's folder stayed")
	}
	for _, s := range []Store{recent, active} {
		if _, err := os.Stat(s.dir); err != nil {
			t.Errorf("%s went: %v", s.dir, err)
		}
	}
	t.Setenv("STACKRUDDER_WORK_DAYS", "ten")
	if err := Prune(home); err == nil || !strings.Contains(err.Error(), "STACKRUDDER_WORK_DAYS") {
		t.Errorf("a wrong value is not reported: %v", err)
	}
}
