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
	"strconv"
	"strings"
)

// Setting is one option. Its name is also the variable that overrides the file.
type Setting struct {
	Name, Help string
	Examples   []string
	Choices    []string // when set, the only values besides the default
	Max        int      // when set, the value is a whole number from 1 to Max
}

// Check refuses a value the session could not use. Empty means the default.
func (s Setting) Check(value string) error {
	if value == "" {
		return nil
	}
	if len(s.Choices) > 0 && !slices.Contains(s.Choices, value) {
		return fmt.Errorf("%s takes %s, or nothing for the default", s.Name, strings.Join(s.Choices, ", "))
	}
	if n, err := strconv.Atoi(value); s.Max > 0 && (err != nil || n < 1 || n > s.Max) {
		return fmt.Errorf("%s takes a whole number from 1 to %d", s.Name, s.Max)
	}
	return nil
}

// check finds the setting and checks the value.
func check(name, value string) error {
	i := slices.IndexFunc(Known, func(s Setting) bool { return s.Name == name })
	if i < 0 {
		return fmt.Errorf("unknown setting %s", name)
	}
	return Known[i].Check(value)
}

// Known lists the options a session reads, as the table in docs/guide.md describes them.
var Known = []Setting{
	{"STACKRUDDER_MCP", "MCP servers that Claude always loads, separated by commas", []string{"engram,codegraph", "all"}, nil, 0},
	{"STACKRUDDER_MCP_WRITE", "MCP servers whose changes run without asking each time, separated by commas", []string{"pencil"}, nil, 0},
	{"STACKRUDDER_CHECK", "Final check: by default risky changes, when you agree", []string{"auto", "always", "off"}, []string{"auto", "always", "off"}, 0},
	{"STACKRUDDER_REVIEW_MODEL", "Model for the reviewer: chosen for each change by default", []string{"haiku", "sonnet", "opus"}, nil, 0},
	{"STACKRUDDER_WORKER_MODEL", "Model of the worker: sonnet in Claude, the newest Sol in Codex", []string{"haiku", "sonnet", "off"}, nil, 0},
	{"STACKRUDDER_ADVISOR", "Claude's advisor model; none by default", []string{"opus", "fable"}, nil, 0},
	{"STACKRUDDER_REVIEW_EFFORT", "Reasoning effort of the reviewer: chosen for each change by default", []string{"low", "medium", "high"}, nil, 0},
	{"STACKRUDDER_WORKER_EFFORT", "Reasoning effort of Codex's worker: the model's default", []string{"low", "high"}, nil, 0},
	{"STACKRUDDER_RISK_PATHS", "More paths whose change is risky, separated by commas", []string{"src/billing/**", "*.proto"}, nil, 0},
	{"STACKRUDDER_IGNORE_PATHS", "Paths whose change never counts for the check, separated by commas", []string{"docs/**", "*.snap"}, nil, 0},
	{"STACKRUDDER_WORK_DAYS", "Days that ended tracked work is kept as a backup of the agent's memory: 30 by default", []string{"7", "90"}, nil, 3650},
	{"STACKRUDDER_SESSION_DAYS", "Days that the state of an idle session is kept: 7 by default", []string{"3", "30"}, nil, 365},
	{"STACKRUDDER_REVIEW_MINUTES", "Longest a final check may run, in minutes: 20 by default, 60 in an Orca worker", []string{"10", "40"}, nil, 60},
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
		if err := check(name, value); err != nil {
			return err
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

// Apply sets each saved value whose variable is unset, so the variable always wins, then
// the project's value, then the general one. root is the checkout, or empty outside one.
func Apply(home, root string) error {
	general, err := Load(home)
	if err != nil {
		return err
	}
	own, err := Project(home, root)
	if err != nil {
		return err
	}
	for _, values := range []map[string]string{own, general} {
		for name, value := range values {
			if _, set := os.LookupEnv(name); !set {
				if err := os.Setenv(name, value); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// The values of each project live in StackRudder's own directory, not in the repository,
// so that a cloned project cannot turn the check off for the person who runs it.
func projects(home string) string { return filepath.Join(home, "projects.json") }

func loadProjects(home string) (map[string]map[string]string, error) {
	all := map[string]map[string]string{}
	body, err := os.ReadFile(projects(home))
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(body, &all); err != nil {
		return nil, fmt.Errorf("%s: %w", projects(home), err)
	}
	return all, nil
}

// Project returns the values saved for the checkout at root.
func Project(home, root string) (map[string]string, error) {
	if root == "" {
		return map[string]string{}, nil
	}
	all, err := loadProjects(home)
	if err != nil || all[root] == nil {
		return map[string]string{}, err
	}
	return all[root], nil
}

// SaveProject sets one value for the checkout at root; an empty value removes it.
func SaveProject(home, root, name, value string) error {
	if err := check(name, value); err != nil {
		return err
	}
	all, err := loadProjects(home)
	if err != nil {
		return err
	}
	if all[root] == nil {
		all[root] = map[string]string{}
	}
	if value == "" {
		delete(all[root], name)
	} else {
		all[root][name] = value
	}
	if len(all[root]) == 0 {
		delete(all, root)
	}
	body, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	return os.WriteFile(projects(home), append(body, '\n'), 0o600)
}
