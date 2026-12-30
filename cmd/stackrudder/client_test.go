package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func buildStackRudder(t *testing.T, dir string) string {
	t.Helper()
	binary := fake.File(dir, "stackrudder")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return binary
}

// installed builds this program in dir and gives it the name claude in bin, as install does.
func installed(t *testing.T, dir, bin string) {
	t.Helper()
	binary := buildStackRudder(t, dir)
	for _, name := range []string{"claude", "stackrudder"} {
		if dir == bin && name == "stackrudder" {
			continue
		}
		if err := place(binary, filepath.Join(bin, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// session is the environment of a program that starts a client.
func session(home, cache string) []string {
	return []string{"PATH=" + os.Getenv("PATH"), fake.HomeEntry(home), "XDG_CACHE_HOME=" + cache, "LOCALAPPDATA=" + cache, "TEMP=" + os.TempDir()}
}

// Hooks run the program under its own name: under a client's they would start that client.
func TestEveryClientNameLeadsToTheProgram(t *testing.T) {
	dir := t.TempDir()
	ours, real := filepath.Join(dir, "ours"), filepath.Join(dir, "real")
	for _, d := range []string{ours, real} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	binary := buildStackRudder(t, ours)
	fake.Path(t, ours, real)
	for _, name := range adapters.Names() {
		if err := place(binary, filepath.Join(ours, name)); err != nil {
			t.Fatal(err)
		}
		fake.Program(t, real, name, `echo "$STACKRUDDER_SEEN"`)
		cmd := exec.Command(filepath.Join(ours, name))
		cmd.Env = append(session(dir, dir), "STACKRUDDER_CLIENT=claude")
		out, err := cmd.CombinedOutput()
		if got := filepath.Base(strings.TrimSpace(filepath.ToSlash(string(out)))); err != nil || got != filepath.Base(binary) {
			t.Errorf("%s: %s, %v", name, out, err)
		}
	}
}

// A program that runs "claude" gets StackRudder through a link with that name, and the
// clients that a session starts itself, such as the reviewer, get the real one.
func TestLinkNamedAfterTheClient(t *testing.T) {
	dir := t.TempDir()
	ours, real, home := filepath.Join(dir, "ours"), filepath.Join(dir, "real"), filepath.Join(dir, "home")
	for _, d := range []string{ours, real, filepath.Join(home, ".claude")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	installed(t, dir, ours)
	fake.Program(t, real, "claude", `[ "$STACKRUDDER_CLIENT" = claude ] || exit 1; echo "$@"`)
	fake.Path(t, ours, real)
	run := func(env ...string) string {
		t.Helper()
		cmd := exec.Command(filepath.Join(ours, "claude"), "-p", "hi")
		cmd.Dir = dir
		cmd.Env = append(session(home, filepath.Join(dir, "cache")), env...)
		got, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, got)
		}
		return strings.TrimSpace(string(got))
	}
	got := run()
	if !strings.Contains(got, "--settings") || !strings.HasSuffix(got, "-p hi") {
		t.Errorf("the session did not get StackRudder: %q", got)
	}
	// Hooks must call this program by its own name: under the link's name it is the client.
	settings, err := os.ReadFile(strings.Fields(got)[1])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(settings), ".exe'", "'"), "stackrudder' hook start") {
		t.Errorf("hooks run through the link: %s", settings)
	}
	if got := run("STACKRUDDER_CLIENT=claude"); got != "-p hi" {
		t.Errorf("inside a session the real client should run unchanged: %q", got)
	}
}

// Two StackRudder programs in PATH, such as an installed one and a new build, must not start
// each other forever: each one skips the programs the launch already passed through.
func TestTwoBuildsInPathReachTheRealClient(t *testing.T) {
	dir := t.TempDir()
	ours, other, real, home := filepath.Join(dir, "ours"), filepath.Join(dir, "other"), filepath.Join(dir, "real"), filepath.Join(dir, "home")
	for _, d := range []string{ours, other, real, filepath.Join(home, ".claude")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{ours, other} {
		installed(t, d, d)
	}
	fake.Program(t, real, "claude", `echo real "$@"`)
	fake.Path(t, ours, other, real)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(ours, "claude"), "-p", "hi")
	cmd.Dir = dir
	cmd.Env = session(home, filepath.Join(dir, "cache"))
	got, err := cmd.CombinedOutput()
	if err != nil || !strings.HasPrefix(string(got), "real --settings") {
		t.Fatalf("%v: %q", err, got)
	}
}

// Exercise the final environment passed through exec, not just the adapter output.
func TestCodexLaunchMarker(t *testing.T) {
	dir := t.TempDir()
	binary := buildStackRudder(t, dir)
	if err := os.Mkdir(filepath.Join(dir, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	fake.Program(t, dir, "codex", `printf '%s' "$STACKRUDDER_CLIENT"`)
	fake.Path(t, dir)
	cmd := exec.Command(binary, "codex", "--version")
	cmd.Dir = dir
	cmd.Env = session(dir, filepath.Join(dir, "cache"))
	if got, err := cmd.Output(); err != nil || string(got) != "codex" {
		t.Fatalf("marker: %q, err=%v", got, err)
	}
}
