package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func buildStackRudder(t *testing.T, dir string) string {
	t.Helper()
	binary := filepath.Join(dir, "stackrudder")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	return binary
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
	binary := buildStackRudder(t, dir)
	if err := os.Symlink(binary, filepath.Join(ours, "claude")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "claude"), []byte("#!/bin/sh\n[ \"$STACKRUDDER_CLIENT\" = claude ] || exit 1\necho \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	run := func(env ...string) string {
		t.Helper()
		cmd := exec.Command(filepath.Join(ours, "claude"), "-p", "hi")
		cmd.Dir = dir
		cmd.Env = append([]string{"PATH=" + ours + ":" + real + ":/usr/bin:/bin", "HOME=" + home, "XDG_CACHE_HOME=" + filepath.Join(dir, "cache")}, env...)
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
	if !strings.Contains(string(settings), "stackrudder' hook start") {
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
		binary := buildStackRudder(t, d)
		if err := os.Symlink(binary, filepath.Join(d, "claude")); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(real, "claude"), []byte("#!/bin/sh\necho real \"$@\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(ours, "claude"), "-p", "hi")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + ours + ":" + other + ":" + real + ":/usr/bin:/bin", "HOME=" + home, "XDG_CACHE_HOME=" + filepath.Join(dir, "cache")}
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
	client := filepath.Join(dir, "codex")
	if err := os.WriteFile(client, []byte("#!/bin/sh\nprintf '%s' \"$STACKRUDDER_CLIENT\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "codex", "--version")
	cmd.Dir = dir
	cmd.Env = []string{"HOME=" + dir, "PATH=" + dir + ":/usr/bin:/bin"}
	if got, err := cmd.Output(); err != nil || string(got) != "codex" {
		t.Fatalf("marker: %q, err=%v", got, err)
	}
}
