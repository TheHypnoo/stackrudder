//go:build darwin || linux

package finish

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestMain gives the tests a temporary folder of their own, because a review removes
// abandoned copies from it. As a hook, for the tests that kill one, it handles that event.
func TestMain(m *testing.M) {
	if home := os.Getenv("TEST_HOOK_HOME"); home != "" {
		if err := Hook("stop", home, os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	temp, err := os.MkdirTemp("", "finish-test-")
	if err != nil {
		panic(err)
	}
	os.Setenv("TMPDIR", temp)
	code := m.Run()
	os.RemoveAll(temp)
	os.Exit(code)
}

// ownTemp gives one test a temporary folder that no other review uses.
func ownTemp(t *testing.T) string {
	t.Helper()
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", temp)
	return temp
}

func copies(t *testing.T, temp string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(temp, copyPrefix+"*"))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func eventually(t *testing.T, what string, done func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !done(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("waited in vain until", what)
		}
	}
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

// startReview runs the stop hook in a process of its own and returns it with the reviewer's
// process and a command of the reviewer in another process group, once both run. With a proof
// that review only tries it again, and a whole one would follow.
func startReview(t *testing.T, tried bool) (hook *exec.Cmd, reviewer, child int) {
	t.Helper()
	pids := filepath.Join(t.TempDir(), "pids")
	// Claude Code gives each command a process group of its own too.
	p := setup(t, `perl -e 'setpgrp; open F, ">", shift; print F getppid(), " $$"; close F; exec "sleep", "300"' '`+pids+"' >/dev/null 2>&1 &\nsleep 300 &\nwait")
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if tried {
		if err := os.WriteFile(filepath.Join(p.state, "checks", "s1", proofFile), []byte(`{"File":"x_test.go","Command":"check it"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	in, _ := json.Marshal(map[string]any{"session_id": "s1", "cwd": p.dir, "last_assistant_message": "Added B"})
	hook = exec.Command(os.Args[0])
	hook.Env = append(os.Environ(), "TEST_HOOK_HOME="+p.state)
	hook.Stdin = bytes.NewReader(in)
	if err := hook.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = hook.Process.Kill()
		if reviewer > 0 && child > 0 {
			_ = syscall.Kill(-reviewer, syscall.SIGKILL)
			_ = syscall.Kill(-child, syscall.SIGKILL)
		}
	})
	eventually(t, "the reviewer runs", func() bool {
		body, _ := os.ReadFile(pids)
		n, _ := fmt.Sscan(string(body), &reviewer, &child)
		return n == 2
	})
	return hook, reviewer, child
}

func TestKilledReviewIsCleanedByTheNext(t *testing.T) {
	temp := ownTemp(t)
	hook, reviewer, child := startReview(t, false)
	kept := func(when string) {
		t.Helper()
		if err := sweepCopies(context.Background(), temp); err != nil {
			t.Fatal(err)
		}
		if len(copies(t, temp)) != 1 {
			t.Fatal("the copy was removed while", when)
		}
	}
	kept("its owner runs")
	_ = hook.Process.Kill()
	_ = hook.Wait()
	kept("its reviewer runs")
	_ = syscall.Kill(-reviewer, syscall.SIGKILL)
	eventually(t, "the reviewer ended", func() bool { return !alive(reviewer) })
	if !alive(child) {
		t.Fatal("the command should outlive its reviewer here")
	}
	kept("a command of its reviewer runs")
	_ = syscall.Kill(-child, syscall.SIGKILL)
	eventually(t, "the command ended", func() bool { return !alive(child) })

	left := copies(t, temp)[0]
	p := setup(t, "while [ -e '"+left+"' ]; do sleep 0.05; done\n"+answer("pass", "false", "ok")) // it answers once the orphan is gone
	limit := checkLimit
	checkLimit = 20 * time.Second
	t.Cleanup(func() { checkLimit = limit })
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "found no defect") || strings.Contains(got["systemMessage"], "could not remove") {
		t.Errorf("got %v", got)
	}
	if left := copies(t, temp); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestSignalRemovesTheCopy(t *testing.T) {
	for name, c := range map[string]struct {
		signal syscall.Signal
		tried  bool
	}{
		"terminated":           {syscall.SIGTERM, false},
		"interrupted":          {syscall.SIGINT, false},
		"hung up":              {syscall.SIGHUP, false},
		"while trying a proof": {syscall.SIGTERM, true},
	} {
		t.Run(name, func(t *testing.T) {
			temp := ownTemp(t)
			hook, reviewer, _ := startReview(t, c.tried)
			if err := hook.Process.Signal(c.signal); err != nil {
				t.Fatal(err)
			}
			late := time.AfterFunc(10*time.Second, func() { _ = hook.Process.Kill() })
			_ = hook.Wait()
			late.Stop()
			if !hook.ProcessState.Exited() {
				t.Errorf("the hook did not end by itself: %v", hook.ProcessState)
			}
			if left := copies(t, temp); len(left) != 0 {
				t.Errorf("left %v", left)
			}
			eventually(t, "the reviewer's group ended", func() bool { return syscall.Kill(-reviewer, 0) != nil })
		})
	}
}

func TestOnlyAbandonedCopiesAreRemoved(t *testing.T) {
	temp := ownTemp(t)
	add := func(name string, age time.Duration) string {
		dir := filepath.Join(temp, name)
		if err := os.MkdirAll(filepath.Join(dir, "project"), 0o700); err != nil {
			t.Fatal(err)
		}
		at := time.Now().Add(-age)
		if err := os.Chtimes(dir, at, at); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	add(copyPrefix+"old", 2*time.Hour)
	add(copyPrefix+"new", time.Minute) // another session is creating it, or an older version uses it
	add("stackrudder-tree-1", 2*time.Hour)
	target := add("target", 2*time.Hour)
	if err := os.Symlink(target, filepath.Join(temp, copyPrefix+"link")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(temp, copyPrefix+"file"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	owned := add(copyPrefix+"owned", 0)
	claim := claimCopy(owned)
	defer claim.Close()
	if err := os.Chtimes(owned, time.Now(), time.Now().Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	busy := exec.Command("sleep", "300")
	busy.Dir = filepath.Join(add(copyPrefix+"busy", 2*time.Hour), "project")
	if err := busy.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = busy.Process.Kill(); _ = busy.Wait() }()

	if err := sweepCopies(context.Background(), temp); err != nil {
		t.Fatal(err)
	}
	var left []string
	entries, _ := os.ReadDir(temp)
	for _, entry := range entries {
		left = append(left, strings.TrimPrefix(entry.Name(), copyPrefix))
	}
	if got := strings.Join(left, " "); got != "busy file link new owned stackrudder-tree-1 target" {
		t.Errorf("left %s", got)
	}
	if _, err := os.Stat(filepath.Join(target, "project")); err != nil {
		t.Errorf("the link was followed: %v", err)
	}
}

func TestReadOnlyFoldersAreRemoved(t *testing.T) {
	temp := ownTemp(t)
	p := setup(t, "mkdir -p mod/pkg && touch mod/pkg/file && chmod 500 mod/pkg mod\n"+answer("pass", "false", "ok"))
	t.Cleanup(func() { _ = exec.Command("chmod", "-R", "u+w", temp).Run() })
	p.hook("prompt", map[string]any{"prompt": "Add B"})
	p.write("b.go", "package a // new\n")
	if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "found no defect") || strings.Contains(got["systemMessage"], "could not remove") {
		t.Errorf("got %v", got)
	}
	if left := copies(t, temp); len(left) != 0 {
		t.Errorf("left %v", left)
	}
}

func TestFailedRemovalIsReported(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can remove everything")
	}
	temp := ownTemp(t)
	for verdict, isError := range map[string]string{"pass": "false", "defect": "true"} {
		t.Run(verdict, func(t *testing.T) {
			p := setup(t, "chmod 500 ../..\n"+answer(verdict, isError, "Exit code 1")) // the folder that holds the copy
			t.Cleanup(func() { _ = os.Chmod(temp, 0o700) })
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			if got := p.hook("stop", nil); !strings.Contains(got["systemMessage"], "could not remove a disposable copy") {
				t.Errorf("got %v", got)
			}
		})
	}
}
