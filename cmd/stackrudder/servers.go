package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
)

// A failed lookup must not authorize an installation or forget a pending removal.
func serverPresent(path string, a added) (bool, error) {
	var present bool
	var err error
	switch a.Client {
	case "codex":
		present, err = codexServer(path, a.Server)
	case "claude":
		present, err = claudeServer(path, a.Server)
	default:
		return false, fmt.Errorf("unknown client %q", a.Client)
	}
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

func addServerArgs(client string, s server) []string {
	args := []string{"mcp", "add"}
	if client == "claude" {
		args = append(args, "-s", "user")
		if s.url != "" {
			args = append(args, "-t", "http", s.name, s.url)
		}
	} else if s.url != "" {
		args = append(args, s.name, "--url", s.url)
	}
	if s.command != nil {
		args = append(append(args, s.name, "--"), s.command...)
	}
	return args
}

func removeServerArgs(a added) []string {
	args := []string{"mcp", "remove", a.Server}
	if a.Client == "claude" {
		args = []string{"mcp", "remove", "-s", "user", a.Server}
	}
	return args
}
