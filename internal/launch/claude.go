// Package launch starts a client with the StackRudder profile for one session.
// The user's own configuration is read, never written, so there is nothing to uninstall.
package launch

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

const (
	blockStart = "<!-- gentle-ai:"
	blockEnd   = "<!-- /gentle-ai:"
)

// Gentle AI hooks in the user's settings cannot be removed for one session, so
// the command they run is replaced.
const shim = "#!/bin/sh\necho 'gentle-ai is off in StackRudder sessions' >&2\nexit 0\n"

const workerUse = "Carries out a change or a long command that is already decided, on a cheaper model. Needs the user's words, the decision, the files and the check."

// Command is a script that runs this program, for the session's PATH.
func Command(binary string) string {
	return "#!/bin/sh\nexec '" + strings.ReplaceAll(binary, "'", `'\''`) + "' \"$@\"\n"
}

// Claude writes the session files to cache and returns the arguments and
// environment for the client. userDir is the user's Claude Code directory and
// binary is this program, which the session calls to check finished changes.
func Claude(userDir, cache, binary string, args, env []string) ([]string, []string, error) {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--settings") || strings.HasPrefix(arg, "--append-system-prompt") || strings.HasPrefix(arg, "--agents") {
			return nil, nil, fmt.Errorf("%s is already used by StackRudder; put it in your own settings, instructions or agents directory", arg)
		}
	}
	args, with, err := takeWith(args)
	if err != nil {
		return nil, nil, err
	}
	var settings map[string]any
	if err := json.Unmarshal(profiles.ClaudeSettings, &settings); err != nil {
		return nil, nil, err
	}
	delete(settings, "claudeMdExcludes") // the user's instructions are their personal layer
	settings["hooks"] = finish.Hooks(binary)
	// These commands only write StackRudder's own records, outside the project.
	settings["permissions"].(map[string]any)["allow"] = []string{"Bash(stackrudder work)", "Bash(stackrudder work *)"}
	// Claude asks before the first question to an MCP server, as it does for the server's own tools.
	settings["sandbox"] = map[string]any{"excludedCommands": []string{"stackrudder work *", "stackrudder mcp *"}}
	bin := filepath.Join(cache, "bin")
	if err := write(filepath.Join(bin, "stackrudder"), []byte(Command(binary)), 0o700); err != nil {
		return nil, nil, err
	}
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+lookup(env, "PATH"), work.Client+"=claude")
	// Claude spends 1% of the window on skill descriptions, 10k tokens of a million. With less
	// it keeps every name and drops the descriptions of the skills used least. In 18 trials
	// each, 12,000 characters found the right skill as often as the default, 13 times.
	if lookup(env, "SLASH_COMMAND_TOOL_CHAR_BUDGET") == "" {
		env = append(env, "SLASH_COMMAND_TOOL_CHAR_BUDGET=12000")
	}
	mine, err := userSettings(userDir)
	if err != nil {
		return nil, nil, err
	}
	if model := advisor(args, env, mine.Model, mine.AdvisorModel); model != "" {
		settings["advisorModel"] = model
	}
	instructions, worker := profiles.Core+"\n"+profiles.Work, profiles.Worker

	model := lookup(env, finish.WorkerModel)
	if model != "off" { // the agent stays available to a user who asks for it
		instructions += "\n" + profiles.Lead
	}
	if model == "" || model == "off" {
		model = "sonnet"
	}

	file := filepath.Join(userDir, "CLAUDE.md")
	body, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	own := string(body)
	if strings.Contains(own, blockStart) {
		own, err = withoutGentleBlocks(own)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", file, err)
		}
		if own != "" {
			instructions += "\n" + own + "\n"
			worker += "\nThe user's own instructions:\n\n" + own + "\n"
		}
		settings["claudeMdExcludes"] = []string{file}
		if mine.OutputStyle == "Neutral" || mine.OutputStyle == "Gentleman" {
			settings["outputStyle"] = "default"
		}
		if err := write(filepath.Join(bin, "gentle-ai"), []byte(shim), 0o700); err != nil {
			return nil, nil, err
		}
		agents, skills := gentleExtras(lookup(env, "HOME"))
		permissions := settings["permissions"].(map[string]any)
		permissions["deny"] = append(permissions["deny"].([]any), agents...)
		settings["skillOverrides"] = skills
	} else if err := os.Remove(filepath.Join(bin, "gentle-ai")); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}

	if keep := lookup(env, "STACKRUDDER_MCP"); keep != "all" {
		hidden, err := hide(servers(userDir, env), with, strings.Split(keep, ","), own)
		if err != nil {
			return nil, nil, err
		}
		if len(hidden) > 0 {
			settings["deniedMcpServers"] = denied(hidden)
			instructions += "\n" + strings.TrimSpace(profiles.Servers) + " " + strings.Join(hidden, ", ") + ".\n"
		}
	}

	config, err := json.Marshal(settings)
	if err != nil {
		return nil, nil, err
	}
	settingsFile, err := keep(cache, "settings", ".json", config)
	if err != nil {
		return nil, nil, err
	}
	instructionsFile, err := keep(cache, "instructions", ".md", []byte(instructions))
	if err != nil {
		return nil, nil, err
	}
	agents, err := json.Marshal(map[string]any{"worker": map[string]any{
		"description": workerUse,
		"prompt":      worker, "model": model, // Without the user's MCP servers and skills it starts with a fraction of the context.
		"tools": []string{"Bash", "Read", "Edit", "Write"},
	}})
	if err != nil {
		return nil, nil, err
	}
	return append([]string{"--settings", settingsFile, "--append-system-prompt-file", instructionsFile, "--agents", string(agents)}, args...), env, nil
}

// withoutGentleBlocks keeps only what the user wrote. Blocks can be nested.
// gentleAgents are the reviewers and judges that Gentle AI installs in the user's agents.
var gentleAgents = []string{"jd-fix-agent", "jd-judge-a", "jd-judge-b", "review-readability", "review-refuter", "review-reliability", "review-resilience", "review-risk"}

// gentleExtras hides Gentle AI's agents and the skills it records as installed, so a
// session neither lists them every turn nor starts a second review of its own. A denied
// skill would stay listed, so skills are turned off instead.
func gentleExtras(home string) (agents []any, skills map[string]string) {
	var state struct{ Skills []string }
	if body, err := os.ReadFile(filepath.Join(home, ".gentle-ai", "state.json")); err == nil {
		_ = json.Unmarshal(body, &state) // without the record only the agents are hidden
	}
	for _, a := range gentleAgents {
		agents = append(agents, "Agent("+a+")")
	}
	skills = map[string]string{}
	for _, s := range state.Skills {
		skills[s] = "off"
	}
	return agents, skills
}

func withoutGentleBlocks(body string) (string, error) {
	var own []string
	open := ""
	for line := range strings.Lines(body) {
		mark := strings.TrimSpace(line)
		switch {
		case open == "" && strings.HasPrefix(mark, blockStart):
			open = strings.TrimPrefix(mark, blockStart)
		case open == "" && strings.HasPrefix(mark, blockEnd):
			return "", fmt.Errorf("unexpected %s", mark)
		case open == "":
			own = append(own, line)
		case mark == blockEnd+open:
			open = ""
		}
	}
	if open != "" {
		return "", fmt.Errorf("block %s%s is not closed", blockStart, open)
	}
	return strings.TrimSpace(strings.Join(own, "")), nil
}

// userSettings reads the few keys of the user's Claude settings that StackRudder adapts to.
func userSettings(userDir string) (s struct{ OutputStyle, Model, AdvisorModel string }, err error) {
	file := filepath.Join(userDir, "settings.json")
	body, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(body, &s); err != nil {
		return s, fmt.Errorf("%s: %w", file, err)
	}
	return s, nil
}

// advisor picks the model that Claude's own advisor tool consults: Opus for a session on
// a cheaper model. Above Opus there is only Fable, which costs more and on some plans is
// billed apart, so an Opus or Fable session gets one only when the user names it.
func advisor(args, env []string, model, own string) string {
	if chosen := lookup(env, "STACKRUDDER_ADVISOR"); chosen != "" || own != "" {
		return strings.TrimSuffix(chosen, "off") // the user's own setting applies by itself
	}
	if m := lookup(env, "ANTHROPIC_MODEL"); m != "" {
		model = m
	}
	for i, arg := range args {
		if m, ok := strings.CutPrefix(arg, "--model="); ok {
			model = m
		} else if arg == "--model" && i+1 < len(args) {
			model = args[i+1]
		}
	}
	model = strings.ToLower(model)
	if strings.Contains(model, "sonnet") || strings.Contains(model, "haiku") {
		return "opus"
	}
	return "" // an unknown model may already be the strongest
}

func lookup(env []string, name string) string {
	value := ""
	for _, e := range env { // the last one wins, as in exec
		if v, ok := strings.CutPrefix(e, name+"="); ok {
			value = v
		}
	}
	return value
}

// keep writes a file named after its content, so that sessions started with different
// settings never change the files of a session that is already running.
// shortcut: old versions stay in the cache; they are small and few, remove them if that changes.
func keep(dir, name, ext string, body []byte) (string, error) {
	sum := sha256.Sum256(body)
	file := filepath.Join(dir, fmt.Sprintf("%s-%x%s", name, sum[:6], ext))
	if _, err := os.Stat(file); err == nil {
		return file, nil
	}
	return file, write(file, body, 0o600)
}

// write replaces the file in one step, because sessions can start together.
func write(path string, body []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(body)
	if err := errors.Join(err, f.Chmod(mode), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}
