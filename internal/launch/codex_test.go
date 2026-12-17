package launch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func codexHome(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// codex calls Codex and checks what every session gets, then returns the rest.
func codex(t *testing.T, user, own string, args, env []string) ([]string, []string, error) {
	t.Helper()
	dir := t.TempDir()
	records := filepath.Join(dir, "work")
	got, gotEnv, err := Codex(user, own, records, filepath.Join(dir, "cache"), "/opt/it's/stackrudder", args, append(env, "PATH=/usr/bin"))
	if err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(records); err != nil || !info.IsDir() {
		t.Error("the writable directory has to exist")
	}
	at := slices.Index(got, "--add-dir")
	if at < 0 || got[at+1] != records {
		t.Fatalf("no records in %q", got)
	}
	hooks := strings.Join(got[at+2:at+8], "\n")
	for _, want := range []string{"hooks.SessionStart=", "hooks.UserPromptSubmit=", "hooks.Stop=", `"'/opt/it'\\''s/stackrudder' hook stop"`} {
		if !strings.Contains(hooks, want) {
			t.Errorf("missing %s in %s", want, hooks)
		}
	}
	if path := lookup(gotEnv, "PATH"); path != filepath.Join(dir, "cache", "bin")+":/usr/bin" || lookup(gotEnv, "STACKRUDDER_CLIENT") != "codex" {
		t.Error(gotEnv)
	}
	return slices.Concat(got[:at], got[at+8:]), gotEnv, nil
}

func TestCodexKeepsTheUsersHome(t *testing.T) {
	own := filepath.Join(t.TempDir(), "own")
	user := codexHome(t, map[string]string{"AGENTS.md": "my rules\n", "config.toml": "model = \"x\"\n"})
	args, env, err := codex(t, user, own, []string{"exec", "hi"}, []string{"A=b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 4 || !strings.HasPrefix(args[1], `developer_instructions="# Working agreement`) || !slices.Equal(args[2:], []string{"exec", "hi"}) {
		t.Errorf("%.80q", args)
	}
	if !strings.Contains(args[1], "stackrudder work") || lookup(env, "CODEX_HOME") != "" || lookup(env, "A") != "b" {
		t.Error(env)
	}
	if _, err := os.Stat(own); err == nil {
		t.Error("a second home was created without need")
	}
	if _, _, err := codex(t, codexHome(t, map[string]string{"config.toml": "developer_instructions = \"mine\"\n"}), own, nil, nil); err == nil {
		t.Error("the user's developer instructions would be lost")
	}
}

func TestCodexLeavesGentleHome(t *testing.T) {
	own := filepath.Join(t.TempDir(), "own")
	user := codexHome(t, map[string]string{"AGENTS.md": gentle, "config.toml": "secret = \"do not copy\"\n", "auth.json": "{}"})
	args, env, err := codex(t, user, own, []string{"login"}, []string{"CODEX_HOME=" + user})
	if err != nil || !slices.Equal(args, []string{"login"}) || lookup(env, "CODEX_HOME") != own {
		t.Fatal(args, env, err)
	}
	body, err := os.ReadFile(filepath.Join(own, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(body); !strings.Contains(s, "# Working agreement") || !strings.Contains(s, "## Mine after") || strings.Contains(s, "PERSONA") {
		t.Errorf("%s", s)
	}
	entries, err := os.ReadDir(own)
	if err != nil || len(entries) != 2 {
		t.Errorf("only AGENTS.md and config.toml belong there: %v, %v", entries, err)
	}
	config := filepath.Join(own, "config.toml")
	if body, err := os.ReadFile(config); err != nil || strings.Contains(string(body), "secret = ") {
		t.Errorf("the user's configuration was copied, %v", err)
	}
	if err := os.WriteFile(config, []byte("changed = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := codex(t, user, own, nil, nil); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(config); string(body) != "changed = true\n" {
		t.Error("the second start overwrote the configuration")
	}
	if args, env, err := Codex(own, own, "", "", "", []string{"hi"}, []string{"A=b"}); err != nil || len(args) != 1 || len(env) != 1 {
		t.Error("a nested session was set up again", args, env, err)
	}
}
