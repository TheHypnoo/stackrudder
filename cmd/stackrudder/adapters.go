package main

import (
	"fmt"
	"path/filepath"

	"github.com/TheHypnoo/stackrudder/internal/clients"
	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
)

// Wire new interactive clients here. Optional capabilities stay with the adapter.
var adapters = clients.New(
	clients.Adapter{Name: "claude", SessionID: "CLAUDE_CODE_SESSION_ID", Prepare: prepareClaude, MCP: &claudeMCP},
	clients.Adapter{Name: "codex", SessionID: "CODEX_THREAD_ID", Prepare: prepareCodex, Diagnose: diagnoseCodex, MCP: &codexMCP},
	clients.Adapter{Name: "opencode", SessionID: "OPENCODE_SESSION_ID", Prepare: launch.OpenCode},
)

func init() {
	if err := validateAdapters(adapters); err != nil {
		panic(err)
	}
	finish.Clients = adapters.Names()
}

func validateAdapters(c clients.Catalog) error {
	for _, name := range c.Names() {
		if commands[name] != nil {
			return fmt.Errorf("client %q conflicts with a CLI command", name)
		}
	}
	return nil
}

func prepareClaude(s clients.Session) ([]string, []string, error) {
	return launch.Claude(envOr("CLAUDE_CONFIG_DIR", filepath.Join(s.Home, ".claude")), s.Cache, s.Binary, s.Args, s.Env)
}

func prepareCodex(s clients.Session) ([]string, []string, error) {
	home := finish.CodexHome()
	args, env, err := launch.Codex(home, filepath.Join(s.Home, ".stackrudder", "codex"), filepath.Join(s.Records, "work"), s.Cache, s.Binary, s.Args, s.Env)
	if err != nil {
		return nil, nil, err
	}
	if file := launch.ReplacedPrompt(home); file != "" {
		fmt.Fprintln(s.Stderr, "Your Codex config.toml replaces Codex's built-in instructions with", file+". Unless you want that, remove its model_instructions_file line.")
	}
	hooks, err := finish.CodexHooks(s.Binary)
	if err != nil {
		return nil, nil, err
	}
	if !finish.CodexTrusts(s.Records, hooks) {
		fmt.Fprintln(s.Stderr, "Codex runs StackRudder's three hooks only once you trust them, and asks only in an interactive session: run `stackrudder codex` in a terminal once and accept them. Until then, there and in programs that use codex app-server, there are no kept messages, reminders or final check.")
	}
	return args, env, nil
}

func diagnoseCodex(home, self string) ([]string, error) {
	hooks, err := finish.CodexHooks(self)
	if err != nil {
		return nil, fmt.Errorf("cannot tell whether Codex runs the hooks: %w", err)
	}
	var lines []string
	if finish.CodexTrusts(home, hooks) {
		lines = append(lines, "✓ Codex runs StackRudder's hooks")
	} else {
		err = fmt.Errorf("Codex has not run StackRudder's hooks: run stackrudder codex in a terminal once and accept them")
	}
	if file := launch.ReplacedPrompt(finish.CodexHome()); file != "" {
		lines = append(lines, "· Codex's config.toml replaces its built-in instructions with "+file+"; remove model_instructions_file unless you want that")
	}
	return lines, err
}
