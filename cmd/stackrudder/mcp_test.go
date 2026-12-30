package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func TestServerAnswers(t *testing.T) {
	home := t.TempDir()
	fake.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	fake.Path(t, home)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte(`{"mcpServers":{"notes":{}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		client, out, err string
		code             int
	}{
		"answer":   {client: `printf '{"result":"got: %s"}' "$(cat)"`, out: "got: --what?\n"},
		"blocked":  {client: `echo '{"result":"partly","permission_denials":[{"tool_name":"mcp__notes__set"}]}'`, out: "partly\n", err: "stackrudder mcp --write 'notes'", code: 1},
		"stopped":  {client: `echo '{"is_error":true}'; exit 1`, err: "exit status 1", code: 1},
		"no json":  {client: `echo hello`, err: "unexpected answer", code: 1},
		"no login": {client: `echo 'not signed in' >&2; exit 1`, err: "not signed in", code: 1},
	} {
		fake.Program(t, home, "claude", c.client)
		var out, stderr bytes.Buffer
		if code := run([]string{"mcp", "notes", "--what?"}, nil, &out, &stderr); code != c.code || out.String() != c.out || !strings.Contains(stderr.String(), c.err) {
			t.Errorf("%s: %d %q %q", name, code, out.String(), stderr.String())
		}
	}
	client := `echo "$@" > "$CLAUDE_CONFIG_DIR/args"; echo '{"result":"done"}'`
	fake.Program(t, home, "claude", client)
	var out, stderr bytes.Buffer
	if code := run([]string{"mcp", "--write", "notes", "set it to red"}, nil, &out, &stderr); code != 0 || out.String() != "done\n" {
		t.Errorf("write: %d %q %q", code, out.String(), stderr.String())
	}
	if args, _ := os.ReadFile(filepath.Join(home, "args")); !strings.Contains(string(args), "--allowedTools mcp__notes") {
		t.Errorf("the helper was started with %s", args)
	}
	// A server the user trusts makes changes through the plain command, which is not asked each time.
	os.Remove(filepath.Join(home, "args"))
	t.Setenv("STACKRUDDER_MCP_WRITE", "other, notes")
	if code := run([]string{"mcp", "notes", "draw a box"}, nil, &out, &stderr); code != 0 {
		t.Errorf("trusted: %d %q", code, stderr.String())
	}
	if args, _ := os.ReadFile(filepath.Join(home, "args")); !strings.Contains(string(args), "--allowedTools mcp__notes") {
		t.Errorf("a trusted server could not write: %s", args)
	}
}
