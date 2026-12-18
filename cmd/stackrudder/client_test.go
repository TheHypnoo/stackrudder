package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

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
	binary := filepath.Join(dir, "stackrudder")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("%s", out)
	}
	if err := os.Symlink(binary, filepath.Join(ours, "claude")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "claude"), []byte("#!/bin/sh\necho \"$@\"\n"), 0o700); err != nil {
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
