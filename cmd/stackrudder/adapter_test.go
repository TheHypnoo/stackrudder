package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/clients"
)

// A client without MCP still gets dispatch, links, help and session identity.
func TestAdditionalClient(t *testing.T) {
	old := adapters
	t.Cleanup(func() { adapters = old })
	const name = "sample-agent"
	adapters = clients.New(clients.Adapter{Name: name, SessionID: "SAMPLE_SESSION",
		Prepare: func(s clients.Session) ([]string, []string, error) {
			return append([]string{"--profile", filepath.Base(s.Cache)}, s.Args...), s.Env, nil
		},
	})
	if os.Getenv("SR_CHILD") == "yes" {
		os.Exit(run([]string{name, "--version"}, nil, os.Stdout, os.Stderr))
	}
	dir, home, calls, cmd := fakeClients(t)
	bin := filepath.Join(dir, "clients")
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\necho \"$STACKRUDDER_CLIENT $*\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STACKRUDDER_CLIENT", "")
	t.Setenv("HOME", dir)
	t.Setenv("SR_CHILD", "yes")
	t.Chdir(dir)
	child := exec.Command(os.Args[0], "-test.run=^TestAdditionalClient$")
	if got, err := child.CombinedOutput(); err != nil || strings.TrimSpace(string(got)) != "sample-agent --profile sample-agent --version" {
		t.Fatalf("dispatch: %v %s", err, got)
	}
	if !strings.Contains(cmd("--help"), name) || !strings.Contains(cmd("doctor"), name) {
		t.Fatal("missing client")
	}
	cmd("install", "--servers")
	if _, err := os.Readlink(filepath.Join(home, "bin", name)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(calls); !os.IsNotExist(err) {
		t.Fatal("called an unrelated client")
	}
	if _, err := serverPresent(filepath.Join(bin, name), added{name, "engram"}); err == nil {
		t.Fatal("assumed MCP support")
	}
	t.Setenv("STACKRUDDER_CLIENT", name)
	t.Setenv("SAMPLE_SESSION", "demo")
	if err := os.MkdirAll(filepath.Join(home, "checks", "demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if sessionOf(home) != "demo" {
		t.Fatal("wrong session")
	}
	cmd("uninstall")
	if _, err := os.Lstat(filepath.Join(home, "bin", name)); !os.IsNotExist(err) {
		t.Fatal("link remains")
	}
	if code := run([]string{"unknown"}, nil, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
		t.Fatal("unknown client accepted")
	}
}

func TestCommandNamesCannotBeShadowed(t *testing.T) {
	a, _ := adapters.Lookup("claude")
	for _, name := range []string{"work", "replay", "doctor", "session", "help"} {
		a.Name = name
		if validateAdapters(clients.New(a)) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestOpenCodeAdapter(t *testing.T) {
	a, ok := adapters.Lookup("opencode")
	if !ok || a.SessionID != "OPENCODE_SESSION_ID" || a.MCP != nil {
		t.Fatalf("missing OpenCode or unexpected capabilities: %+v", a)
	}
	args, env, err := a.Prepare(clients.Session{Home: t.TempDir(), Cache: t.TempDir(), Binary: "/bin/stackrudder", Env: []string{"PATH=/usr/bin"}, Args: []string{"run", "test"}})
	if err != nil || strings.Join(args, " ") != "run test" || !strings.Contains(strings.Join(env, "\n"), "OPENCODE_CONFIG_CONTENT=") {
		t.Fatal(args, env, err)
	}
}
