package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/finish"
)

// Install makes the links and, when asked, adds the servers each client lacks; uninstall
// removes exactly that and leaves what was already there.
func TestInstallAndUninstall(t *testing.T) {
	dir := t.TempDir()
	home, clients := filepath.Join(dir, "sr"), filepath.Join(dir, "clients")
	calls := filepath.Join(dir, "calls")
	if err := os.MkdirAll(clients, 0o700); err != nil {
		t.Fatal(err)
	}
	// Each fake client logs its arguments, keeps what was added and already has codegraph.
	for _, name := range []string{"claude", "codex", "engram", "codegraph"} {
		state := filepath.Join(dir, name+".servers")
		script := "#!/bin/sh\necho " + name + " \"$@\" >> '" + calls + "'\n" +
			"[ \"$1 $2\" = 'mcp add' ] && printf '%s\\n' \"$@\" >> '" + state + "'\n" +
			"[ \"$1 $2\" = 'mcp get' ] && [ \"$3\" != codegraph ] && { grep -qx \"$3\" '" + state + "' 2>/dev/null; exit $?; }\nexit 0\n"
		if err := os.WriteFile(filepath.Join(clients, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("STACKRUDDER_HOME", home)
	t.Setenv("PATH", clients+":/usr/bin:/bin")
	cmd := func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := run(args, nil, &out, &stderr); code != 0 {
			t.Fatalf("%v: %s", args, stderr.String())
		}
		return out.String()
	}
	self, err := finish.Self()
	if err != nil {
		t.Fatal(err)
	}

	said := cmd("install", "--servers")
	for _, name := range []string{"claude", "codex", "stackrudder"} {
		if target, err := os.Readlink(filepath.Join(home, "bin", name)); err != nil || target != self {
			t.Errorf("%s link: %q %v", name, target, err)
		}
	}
	if !strings.Contains(said, filepath.Join(home, "bin")) || !strings.Contains(said, "PATH") {
		t.Errorf("install should say how to put the links first in PATH: %s", said)
	}
	log, _ := os.ReadFile(calls)
	for _, want := range []string{
		"claude mcp add -s user engram -- engram mcp --tools=agent",
		"claude mcp add -s user -t http context7 https://mcp.context7.com/mcp",
		"codex mcp add engram -- engram mcp --tools=agent",
		"codex mcp add context7 --url https://mcp.context7.com/mcp",
	} {
		if !strings.Contains(string(log), want+"\n") {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(string(log), "add -s user codegraph") || strings.Contains(string(log), "add codegraph") {
		t.Errorf("a server that was there is added again:\n%s", log)
	}
	if again := cmd("install"); !strings.Contains(again, "PATH") {
		t.Errorf("installing twice should work: %s", again)
	}

	// A file of the user's under a link's name is left alone.
	other := filepath.Join(dir, "mine")
	if err := os.WriteFile(other, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	os.Remove(filepath.Join(home, "bin", "codex"))
	if err := os.Symlink(other, filepath.Join(home, "bin", "codex")); err != nil {
		t.Fatal(err)
	}

	os.Remove(calls)
	cmd("uninstall")
	for _, name := range []string{"claude", "stackrudder"} {
		if _, err := os.Lstat(filepath.Join(home, "bin", name)); err == nil {
			t.Errorf("the %s link is still there", name)
		}
	}
	if _, err := os.Lstat(filepath.Join(home, "bin", "codex")); err != nil {
		t.Error("a link that is not StackRudder's was removed")
	}
	log, _ = os.ReadFile(calls)
	for _, want := range []string{"claude mcp remove -s user engram", "claude mcp remove -s user context7", "codex mcp remove engram", "codex mcp remove context7"} {
		if !strings.Contains(string(log), want+"\n") {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(string(log), "codegraph") {
		t.Errorf("a server StackRudder did not add was removed:\n%s", log)
	}
}
