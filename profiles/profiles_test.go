package profiles

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// Always-loaded text is paid for on every turn. Raise this only with evidence.
const coreLimit = 4500

func TestCoreFitsBudget(t *testing.T) {
	body, err := os.ReadFile("core/CORE.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 || len(body) > coreLimit {
		t.Fatalf("core is %d bytes, want 1 to %d", len(body), coreLimit)
	}
}

func TestSettingsKeepGuardsWithoutHooks(t *testing.T) {
	body, err := os.ReadFile("core/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks       json.RawMessage `json:"hooks"`
		Excludes    []string        `json:"claudeMdExcludes"`
		Permissions struct {
			DefaultMode string   `json:"defaultMode"`
			Deny        []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(body, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Hooks != nil || settings.Permissions.DefaultMode != "" {
		t.Fatal("profile must not add hooks or choose a permission mode")
	}
	// Below the home directory Claude Code also finds the user's file as a parent project's.
	if !slices.Contains(settings.Excludes, "/Users/*/.claude/CLAUDE.md") || !slices.Contains(settings.Excludes, "/home/*/.claude/CLAUDE.md") {
		t.Error("profile must exclude the user-level CLAUDE.md")
	}
	for _, rule := range []string{"Read(.env)", "Read(~/.ssh/**)", "Read(~/.aws/credentials)", "Read(~/Library/Keychains/**)", "Read(**/*.pem)", "Read(**/*.key)", "Read(**/secrets/*)", "Bash(rm -rf ~)"} {
		if !slices.Contains(settings.Permissions.Deny, rule) {
			t.Errorf("missing deny rule %s", rule)
		}
	}
}

func TestOnlyMemoryAndCodeIndexServersStart(t *testing.T) {
	body, err := os.ReadFile("core/mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Servers) != 2 || config.Servers["engram"].Command != "engram" || config.Servers["codegraph"].Command != "codegraph" {
		t.Fatalf("unexpected servers: %v", config.Servers)
	}
}

func TestCodexKeepsBasePromptGuardsAndMemoryIsolation(t *testing.T) {
	body, err := os.ReadFile("core/codex.toml")
	if err != nil {
		t.Fatal(err)
	}
	config := string(body)
	// This key replaces Codex's built-in instructions instead of extending them.
	if strings.Contains(config, "model_instructions_file") {
		t.Error("profile must keep Codex's built-in instructions")
	}
	for _, line := range []string{
		`default_permissions = "core"`, `extends = ":workspace"`,
		`"~/.ssh" = "deny"`, `"~/.aws/credentials" = "deny"`, `"~/Library/Keychains" = "deny"`,
		`"**/.env" = "deny"`, `"**/*.pem" = "deny"`, `"**/*.key" = "deny"`, `"**/secrets/*" = "deny"`,
		`env_vars = ["ENGRAM_DATA_DIR"]`,
	} {
		if !strings.Contains(config, line+"\n") {
			t.Errorf("missing %s", line)
		}
	}
}
