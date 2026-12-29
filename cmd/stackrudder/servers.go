package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/clients"
)

// A failed lookup must not authorize an installation or forget a pending removal.
func serverPresent(path string, a added) (bool, error) {
	adapter, ok := adapters.Lookup(a.Client)
	if !ok || adapter.MCP == nil {
		return false, fmt.Errorf("MCP is not supported for %q", a.Client)
	}
	present, err := adapter.MCP.Present(path, a.Server)
	if err != nil {
		return false, fmt.Errorf("cannot check %s in %s: %w", a.Server, a.Client, err)
	}
	return present, nil
}

// Codex lists disabled servers too. Decode names only; stdout can contain credentials.
func codexServer(path, name string) (bool, error) {
	body, err := exec.Command(path, "mcp", "list", "--json").Output()
	if err != nil {
		return false, lookupError(err)
	}
	var entries []struct{ Name string }
	if json.Unmarshal(body, &entries) != nil || entries == nil {
		return false, errors.New("invalid MCP server list")
	}
	for _, entry := range entries {
		if entry.Name == "" {
			return false, errors.New("missing MCP server name")
		}
		if entry.Name == name {
			return true, nil
		}
	}
	return false, nil
}

// Claude has no JSON listing. Exit 1 alone can also mean a configuration error.
func claudeServer(path, name string) (bool, error) {
	_, err := exec.Command(path, "mcp", "get", name).Output()
	if err == nil {
		return true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 && strings.HasPrefix(strings.TrimSpace(string(exit.Stderr)), fmt.Sprintf("No MCP server named %q.", name)) {
		return false, nil
	}
	return false, lookupError(err)
}

func lookupError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		// Show the diagnostic, not any configuration dump that follows it.
		line, _, _ := strings.Cut(strings.TrimSpace(string(exit.Stderr)), "\n")
		if line != "" {
			return fmt.Errorf("%w: %.300s", err, line)
		}
	}
	return err
}

var claudeMCP = clients.MCP{
	Present: claudeServer,
	Add: func(s clients.Server) []string {
		args := []string{"mcp", "add", "-s", "user"}
		if s.URL != "" {
			return append(args, "-t", "http", s.Name, s.URL)
		}
		return append(append(args, s.Name, "--"), s.Command...)
	},
	Remove: func(name string) []string { return []string{"mcp", "remove", "-s", "user", name} },
}

var codexMCP = clients.MCP{
	Present: codexServer,
	Add: func(s clients.Server) []string {
		args := []string{"mcp", "add", s.Name}
		if s.URL != "" {
			return append(args, "--url", s.URL)
		}
		return append(append(args, "--"), s.Command...)
	},
	Remove: func(name string) []string { return []string{"mcp", "remove", name} },
}
