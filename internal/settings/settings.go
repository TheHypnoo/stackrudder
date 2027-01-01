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
	Label      string            // the plain name the interface shows
	Group      string            // one of Groups
	Default    string            // what the setting does when it has no value
	Means      map[string]string // what a value does, where its name does not say
	Examples   []string
	Choices    []string // when set, the only values besides the default
	Max        int      // when set, the value is a whole number from 1 to Max
	List       bool     // names separated by commas: of MCP servers, of Choices or of skills
	Skills     bool     // a list of the user's own skills
	Text       bool     // any value, such as paths; otherwise the examples are offered
}

// Check refuses a value the session could not use. Empty means the default.
func (s Setting) Check(value string) error {
	if value == "" {
		return nil
	}
	if len(s.Choices) > 0 && s.List {
		for _, name := range strings.Split(value, ",") {
			if !slices.Contains(s.Choices, strings.TrimSpace(name)) {
				return fmt.Errorf("%s takes %s, separated by commas, or nothing for the default", s.Name, strings.Join(s.Choices, ", "))
			}
		}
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

// Groups are the sections of the settings, in the order the interface shows them.
var Groups = []string{"Final check", "Models", "MCP servers", "Instructions", "Records"}

// efforts are the reasoning levels offered; each client takes its own, so others can be typed.
var efforts = []string{"low", "medium", "high", "xhigh", "max"}

// Known lists the options a session reads, documented in docs/settings.md.
var Known = []Setting{
	{Name: "STACKRUDDER_MCP", Label: "Servers always loaded", Group: "MCP servers", Help: "MCP servers that Claude always loads, separated by commas", Default: "only the servers your instructions name; the others answer through stackrudder mcp", Examples: []string{"engram,codegraph", "all"}, List: true, Means: map[string]string{"all": "every server, as without StackRudder"}},
	{Name: "STACKRUDDER_HELPER_MODEL", Label: "Model for MCP questions", Group: "MCP servers", Help: "Model of the helper that answers and makes changes through stackrudder mcp", Default: "Haiku to read and Sonnet to change, or Opus with the best models", Examples: []string{"sonnet", "opus"}},
	{Name: "STACKRUDDER_HELPER_EFFORT", Label: "Effort for MCP questions", Group: "MCP servers", Help: "Reasoning effort of the helper behind stackrudder mcp", Default: "the model's own", Examples: efforts},
	{Name: "STACKRUDDER_MCP_WRITE", Label: "Servers that change without asking", Group: "MCP servers", Help: "MCP servers whose changes run without asking each time, separated by commas", Default: "none: you approve each change through a server", Examples: []string{"pencil"}, List: true},
	{Name: "STACKRUDDER_CHECK", Label: "When it runs", Group: "Final check", Help: "When the final check runs", Default: "ask you before a risky change is checked", Examples: []string{"auto", "always", "off"}, Choices: []string{"auto", "always", "off"}, Means: map[string]string{
		"auto": "check a risky change without asking", "always": "check every change", "off": "never check"}},
	{Name: "STACKRUDDER_REVIEWER", Label: "Who reviews", Group: "Final check", Help: "The client whose model checks the change", Default: "chosen by itself: the session's client for a usual change; Claude and Codex together for a risky or large one and at the end of tracked work, when both are installed", Examples: []string{"claude", "codex", "both"}, Choices: []string{"claude", "codex", "both"}, Means: map[string]string{
		"claude": "Claude, also in a Codex session", "codex": "Codex, also in a Claude session", "both": "both at once; a defect either proves sends the change back, at twice the cost"}},
	{Name: "STACKRUDDER_REVIEW_MODEL", Label: "Reviewer model", Group: "Final check", Help: "Model for the reviewer", Default: "sonnet for a usual change; the session's model for a risky or large one, and always in Codex", Examples: []string{"haiku", "sonnet", "opus"}},
	{Name: "STACKRUDDER_WORKER_MODEL", Label: "Worker model", Group: "Models", Help: "Model of the worker", Default: "sonnet in Claude, the newest Sol in Codex", Examples: []string{"haiku", "sonnet", "off"}, Means: map[string]string{"off": "no worker: the session does all the work"}},
	{Name: "STACKRUDDER_MODELS", Label: "Models used", Group: "Models", Help: "Which models review and work besides the session's own", Default: "a cheaper one where it was measured to lose nothing: Sonnet or Sol workers, Sonnet for a usual review, Haiku for MCP questions", Choices: []string{"best"}, Means: map[string]string{
		"best": "only the best: Opus in Claude and the newest Astra in Codex for every reviewer, worker and helper"}},
	{Name: "STACKRUDDER_OTHER_MODEL", Label: "Model of the other client", Group: "Models", Help: "Model of Codex in a Claude session, or of Claude in a Codex one, when it reviews or works for the session", Default: "Opus or the newest Codex model to review; Sonnet or the newest Sol to work", Examples: []string{"opus", "sonnet", "gpt-6.3-astra"}},
	{Name: "STACKRUDDER_ADVISOR", Label: "Claude advisor", Group: "Models", Help: "Claude's advisor model", Default: "no advisor", Examples: []string{"opus", "fable"}},
	{Name: "STACKRUDDER_REVIEW_EFFORT", Label: "Reviewer effort", Group: "Final check", Help: "Reasoning effort of the reviewer", Default: "low for a usual change; medium for a risky or large one, and always in Codex", Examples: efforts},
	{Name: "STACKRUDDER_WORKER_EFFORT", Label: "Worker effort", Group: "Models", Help: "Reasoning effort of the worker, in Claude and in Codex", Default: "the model's own", Examples: efforts},
	{Name: "STACKRUDDER_OTHER_EFFORT", Label: "Effort of the other client", Group: "Models", Help: "Reasoning effort of the other client when it works for the session through stackrudder worker", Default: "the model's own", Examples: efforts},
	{Name: "STACKRUDDER_FAST", Label: "Fast mode", Group: "Models", Help: "Fast mode for the reviewers, stackrudder worker and the MCP helper; the session runs as you set it in Claude Code or Codex", Default: "off for them", Choices: []string{"on"}, Means: map[string]string{
		"on": "faster answers at a higher price; in Claude Code only on models that offer it"}},
	{Name: "STACKRUDDER_RISK_PATHS", Label: "More risky paths", Group: "Final check", Help: "More paths whose change is risky, separated by commas", Default: "only StackRudder's own list, such as migrations, auth and CI", Examples: []string{"src/billing/**", "*.proto"}, Text: true},
	{Name: "STACKRUDDER_IGNORE_PATHS", Label: "Paths that never count", Group: "Final check", Help: "Paths whose change never counts for the check, separated by commas", Default: "none", Examples: []string{"docs/**", "*.snap"}, Text: true},
	{Name: "STACKRUDDER_SECTIONS_OFF", Label: "Sections left out", Group: "Instructions", Help: "Sections of StackRudder's base instructions that sessions leave out", Default: "none: every section loads", List: true,
		Choices: []string{"authority", "changes", "delegation", "risk and review", "memory", "long work"}, Means: map[string]string{
			"risk and review": "no Risk line, so only the changed paths make a change risky", "long work": "no tracked work: long requests are not kept across sessions"}},
	{Name: "STACKRUDDER_SKILLS_OFF", Label: "Skills left out", Group: "Instructions", Help: "Your own skills that Claude sessions do not load", Default: "none: all your skills load", List: true, Skills: true},
	{Name: "STACKRUDDER_GUARD", Label: "Secrets and lost work", Group: "Instructions", Help: "Whether Claude sessions are kept from secret files, such as .env and ~/.ssh, and from commands that lose work, such as git reset --hard", Default: "they are blocked", Choices: []string{"on", "off"}, Means: map[string]string{"on": "blocked, also in a project when they are off everywhere else", "off": "only your own rules apply"}},
	{Name: "STACKRUDDER_UPDATE_CHECK", Label: "Look for new versions", Group: "Records", Help: "Whether a launch looks for a new release on GitHub, once a day", Default: "it looks and tells you; nothing is installed", Choices: []string{"off"}, Means: map[string]string{"off": "never look"}},
	{Name: "STACKRUDDER_WORK_DAYS", Label: "Ended work kept", Group: "Records", Help: "Days that ended tracked work is kept as a backup of the agent's memory", Default: "30 days", Examples: []string{"7", "90"}, Max: 3650},
	{Name: "STACKRUDDER_SESSION_DAYS", Label: "Idle sessions kept", Group: "Records", Help: "Days that the state of an idle session is kept", Default: "7 days", Examples: []string{"3", "30"}, Max: 365},
	{Name: "STACKRUDDER_REVIEW_MINUTES", Label: "Longest check", Group: "Final check", Help: "Longest a final check may run, in minutes", Default: "20 minutes; 40 for Claude on a risky or large change; 60 in an Orca worker", Examples: []string{"10", "40"}, Max: 60},
}

func file(home string) string { return filepath.Join(home, "settings.json") }

// Saved reports whether values were ever saved, even none.
func Saved(home string) bool {
	_, err := os.Stat(file(home))
	return err == nil
}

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
