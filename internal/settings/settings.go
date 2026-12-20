// Package settings keeps StackRudder's options in a file, for programs that start the
// clients outside a shell and so never see the variables of ~/.zshrc.
package settings

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Setting is one option. Its name is also the variable that overrides the file.
type Setting struct {
	Name, Help string
	Examples   []string
}

// Known lists the options a session reads, as the README's table describes them.
var Known = []Setting{
	{"STACKRUDDER_MCP", "MCP servers that Claude always loads, separated by commas", []string{"engram,codegraph", "all"}},
	{"STACKRUDDER_CHECK", "Final check: by default risky changes, when you agree", []string{"auto", "always", "off"}},
	{"STACKRUDDER_REVIEW_MODEL", "Model for the reviewer: by default the session's", []string{"haiku", "sonnet", "opus"}},
	{"STACKRUDDER_WORKER_MODEL", "Model of the worker: sonnet in Claude, the newest Sol in Codex", []string{"haiku", "sonnet", "off"}},
	{"STACKRUDDER_ADVISOR", "Claude's advisor: opus for Sonnet or Haiku sessions", []string{"opus", "off"}},
}

func file(home string) string { return filepath.Join(home, "settings.json") }

// Load returns the saved values; a missing file means none.
func Load(home string) (map[string]string, error) {
	values := map[string]string{}
	body, err := os.ReadFile(file(home))
	if errors.Is(err, fs.ErrNotExist) {
		return values, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &values); err != nil {
		return nil, fmt.Errorf("%s: %w", file(home), err)
	}
	return values, nil
}

// Save writes the values. An empty value means the default and is left out.
func Save(home string, values map[string]string) error {
	kept := map[string]string{}
	for name, value := range values {
		if !slices.ContainsFunc(Known, func(s Setting) bool { return s.Name == name }) {
			return fmt.Errorf("unknown setting %s", name)
		}
		if value != "" {
			kept[name] = value
		}
	}
	body, err := json.MarshalIndent(kept, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(file(home), append(body, '\n'), 0o600)
}

// Apply sets each saved value whose variable is unset, so the variable always wins.
func Apply(home string) error {
	values, err := Load(home)
	if err != nil {
		return err
	}
	for name, value := range values {
		if _, set := os.LookupEnv(name); !set {
			if err := os.Setenv(name, value); err != nil {
				return err
			}
		}
	}
	return nil
}
