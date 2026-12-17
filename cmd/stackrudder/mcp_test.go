package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerAnswers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("PATH", home+":/usr/bin:/bin")
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"notes":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		client, out, err string
		code             int
	}{
		"answer":   {client: `printf '{"result":"got: %s"}' "$(cat)"`, out: "got: --what?\n"},
		"blocked":  {client: `echo '{"result":"partly","permission_denials":[{"tool_name":"mcp__notes__set"}]}'`, out: "partly\n", err: "stackrudder claude --with 'notes' --continue", code: 1},
		"stopped":  {client: `echo '{"is_error":true}'; exit 1`, err: "exit status 1", code: 1},
		"no json":  {client: `echo hello`, err: "unexpected answer", code: 1},
		"no login": {client: `echo 'not signed in' >&2; exit 1`, err: "not signed in", code: 1},
	} {
		if err := os.WriteFile(filepath.Join(home, "claude"), []byte("#!/bin/sh\n"+c.client+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		if code := run([]string{"mcp", "notes", "--what?"}, nil, &out, &stderr); code != c.code || out.String() != c.out || !strings.Contains(stderr.String(), c.err) {
			t.Errorf("%s: %d %q %q", name, code, out.String(), stderr.String())
		}
	}
}
