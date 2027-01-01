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
	"runtime"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	platform "github.com/TheHypnoo/stackrudder/internal/system"
	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

const workerUse = "Carries out a change or a long command that is already decided, on a cheaper model. Needs the user's words, the decision, the files and the check."

// Command is a script that runs this program, for the session's PATH.
func Command(binary string) string {
	return "#!/bin/sh\nexec '" + strings.ReplaceAll(binary, "'", `'\''`) + "' \"$@\"\n"
}

// findable makes "stackrudder" a command of the session, and returns the PATH that starts at bin.
func findable(bin, binary string, env []string) (string, error) {
	path := []string{bin}
	if runtime.GOOS == "windows" { // PowerShell would open a script without extension as a document
		path = append(path, filepath.Dir(binary))
	} else if err := write(filepath.Join(bin, "stackrudder"), []byte(Command(binary)), 0o700); err != nil {
		return "", err
	}
	return "PATH=" + strings.Join(append(path, lookup(env, "PATH")), string(os.PathListSeparator)), nil
}

// homeDir is the user's home directory, as os.UserHomeDir finds it.
func homeDir(env []string) string {
	if runtime.GOOS == "windows" {
		return lookup(env, "USERPROFILE")
	}
	return lookup(env, "HOME")
}

// readMessages is the rule that lets the agent read the long messages of the final check. The
// rest of the folder stays closed, because it holds the sessions of every project.
func readMessages(records string) string {
	session, _ := work.SessionDir(records, "any") // fails only for an invalid id
	dir := strings.ReplaceAll(filepath.Dir(session), `\`, "/")
	if drive, rest, ok := strings.Cut(dir, ":/"); ok { // Claude Code matches C:\ as /c/
		dir = "/" + strings.ToLower(drive) + "/" + rest
	}
	return "Read(/" + dir + "/*/" + finish.AgentFile + ")"
}

// Claude writes the session files to cache and returns the arguments and
// environment for the client. userDir is the user's Claude Code directory and
// binary is this program, which the session calls to check finished changes.
func Claude(userDir, cache, binary string, args, env []string) ([]string, []string, error) {
	args, with, err := takeWith(args)
	if err != nil {
		return nil, nil, err
	}
	args, theirs, err := callerOptions(args)
	if err != nil {
		return nil, nil, err
	}
	var settings map[string]any
	if err := json.Unmarshal(profiles.ClaudeSettings, &settings); err != nil {
		return nil, nil, err
	}
	delete(settings, "claudeMdExcludes") // the user's instructions are their personal layer
	if lookup(env, "STACKRUDDER_GUARD") == "off" {
		settings["permissions"].(map[string]any)["deny"] = []any{}
	}
	settings["hooks"] = finish.Hooks(binary)
	// These commands only write StackRudder's own records, outside the project.
	settings["permissions"].(map[string]any)["allow"] = []any{"Bash(stackrudder work)", "Bash(stackrudder work *)", readMessages(RecordsDir(env))}
	// A change through an MCP server is approved each time, even when the user allows stackrudder mcp.
	// So is --trust, which on Windows lets a stranger's code read the user's files,
	// and the guard, which an agent could otherwise turn off for the next session.
	settings["permissions"].(map[string]any)["ask"] = []any{"Bash(stackrudder mcp --write *)", "Bash(stackrudder review * --trust)", "Bash(stackrudder set *STACKRUDDER_GUARD*)"}
	// Claude asks before the first question to an MCP server, as it does for the server's own tools.
	// The worker of the other client needs the network and its own sandbox.
	settings["sandbox"] = map[string]any{"excludedCommands": []string{"stackrudder work *", "stackrudder mcp *", "stackrudder worker *", "stackrudder merge *", "stackrudder accept *", "stackrudder review *"}}
	bin := filepath.Join(cache, "bin")
	path, err := findable(bin, binary, env)
	if err != nil {
		return nil, nil, err
	}
	env = append(env, path)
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
	if model := advisor(env); model != "" {
		settings["advisorModel"] = model
	}
	instructions, worker := leaveOut(profiles.Core+"\n"+profiles.Work, lookup(env, "STACKRUDDER_SECTIONS_OFF")), profiles.Worker

	model := lookup(env, finish.WorkerModel)
	switch {
	case model == "" && finish.Best(env):
		instructions += "\n" + profiles.BestLead()
		model = "opus"
	case model != "off": // the agent stays available to a user who asks for it
		instructions += "\n" + profiles.Lead
	}
	if model == "" || model == "off" {
		model = "sonnet"
	}
	// The worker's effort, as in Codex; a level the user gave Claude Code itself wins.
	if effort := lookup(env, "STACKRUDDER_WORKER_EFFORT"); effort != "" && lookup(env, "CLAUDE_CODE_SUBAGENT_EFFORT") == "" {
		env = append(env, "CLAUDE_CODE_SUBAGENT_EFFORT="+effort)
	}

	file := filepath.Join(userDir, "CLAUDE.md")
	body, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	all, installed, err := installedSystems(env, string(body))
	if err != nil {
		return nil, nil, err
	}
	own, replaced, err := ownText(string(body), installed)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	if replaced {
		if own != "" {
			instructions += "\n" + own + "\n"
			worker += "\nThe user's own instructions:\n\n" + own + "\n"
		}
		settings["claudeMdExcludes"] = []string{file}
	} else {
		own = string(body)
	}
	if err := silence(bin, "", all, installed); err != nil {
		return nil, nil, err
	}
	// Their agents and skills would be listed every turn and could start a second review.
	// A denied skill stays listed, so skills are turned off instead.
	skills, deny := map[string]string{}, settings["permissions"].(map[string]any)["deny"].([]any)
	home := homeDir(env)
	for _, s := range installed {
		if slices.Contains(s.Styles, mine.OutputStyle) {
			settings["outputStyle"] = "default"
		}
		for _, a := range s.Agents {
			deny = append(deny, "Agent("+a+")")
		}
		for _, k := range s.skills(home) {
			skills[k] = "off"
		}
	}
	for _, k := range strings.Split(lookup(env, "STACKRUDDER_SKILLS_OFF"), ",") {
		if k = strings.TrimSpace(k); k != "" {
			skills[k] = "off"
		}
	}
	settings["permissions"].(map[string]any)["deny"] = deny
	if len(skills) > 0 {
		settings["skillOverrides"] = skills
	}

	loaded := servers(userDir, env)
	if keep := lookup(env, "STACKRUDDER_MCP"); keep != "all" {
		hidden, err := hide(loaded, with, strings.Split(keep, ","), own)
		if err != nil {
			return nil, nil, err
		}
		if len(hidden) > 0 {
			settings["deniedMcpServers"] = denied(hidden)
			instructions += "\n" + strings.TrimSpace(profiles.Servers) + " " + strings.Join(hidden, ", ") + ".\n"
			if trusted := slices.DeleteFunc(slices.Clone(hidden), func(n string) bool { return !Trusted(n, env) }); len(trusted) > 0 {
				instructions += "Changes through these servers need no approval: " + strings.Join(trusted, ", ") +
					". For them, `stackrudder mcp NAME 'the exact change'` makes the change.\n"
			}
		}
		loaded = slices.DeleteFunc(loaded, func(n string) bool { return slices.Contains(hidden, n) })
	}
	// The worker gets the servers the session loaded, so that bulk work through one of them
	// runs on its cheaper model, and none of the hidden ones, which only cost context.

	// As JSON, their lists are appended to ours and not put in their place.
	ours, err := json.Marshal(settings)
	if err != nil {
		return nil, nil, err
	}
	settings = nil
	if err := json.Unmarshal(ours, &settings); err != nil {
		return nil, nil, err
	}
	for _, extra := range theirs.settings {
		merge(settings, extra)
	}
	// shortcut: a statusLine in the project's .claude settings is replaced by this one, not wrapped,
	// because only the caller's and the user's settings are read; read the project's if one is reported.
	line, _ := settings["statusLine"].(map[string]any)
	if line == nil {
		line = mine.StatusLine
	}
	settings["statusLine"] = statusLine(binary, line)
	instructions += theirs.prompt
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
	// Without the user's skills and hidden servers it starts with a fraction of the context.
	theirs.agents["worker"] = Worker(worker, model, loaded)
	agents, err := json.Marshal(theirs.agents)
	if err != nil {
		return nil, nil, err
	}
	return append([]string{"--settings", settingsFile, "--append-system-prompt-file", instructionsFile, "--agents", string(agents)}, args...), env, nil
}

// caller holds the options that a program driving Claude passes and StackRudder also uses.
type caller struct {
	settings []map[string]any
	prompt   string
	agents   map[string]any
}

// callerOptions takes --settings, --append-system-prompt(-file) and --agents out of args,
// so that they are joined with StackRudder's instead of replacing them.
func callerOptions(args []string) (rest []string, c caller, err error) {
	c.agents = map[string]any{}
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			return append(rest, args[i:]...), c, nil
		}
		name, value, inline := strings.Cut(args[i], "=")
		if !slices.Contains([]string{"--settings", "--append-system-prompt", "--append-system-prompt-file", "--agents"}, name) {
			rest = append(rest, args[i])
			continue
		}
		if !inline {
			if i++; i == len(args) {
				return nil, c, fmt.Errorf("%s needs a value", name)
			}
			value = args[i]
		}
		switch name {
		case "--settings":
			body := []byte(value)
			if !strings.HasPrefix(strings.TrimSpace(value), "{") {
				if body, err = os.ReadFile(value); err != nil {
					return nil, c, err
				}
			}
			var one map[string]any
			if err := json.Unmarshal(body, &one); err != nil {
				return nil, c, fmt.Errorf("--settings: %w", err)
			}
			c.settings = append(c.settings, one)
		case "--append-system-prompt":
			c.prompt += "\n" + value + "\n"
		case "--append-system-prompt-file":
			body, err := os.ReadFile(value)
			if err != nil {
				return nil, c, err
			}
			c.prompt += "\n" + string(body) + "\n"
		case "--agents":
			if err := json.Unmarshal([]byte(value), &c.agents); err != nil {
				return nil, c, fmt.Errorf("--agents: %w", err)
			}
		}
	}
	return rest, c, nil
}

// merge adds src to dst: objects are joined, lists are appended and other values replaced,
// so a caller's hooks and rules run next to StackRudder's.
func merge(dst, src map[string]any) {
	for k, v := range src {
		switch v := v.(type) {
		case map[string]any:
			if d, ok := dst[k].(map[string]any); ok {
				merge(d, v)
				continue
			}
		case []any:
			if d, ok := dst[k].([]any); ok {
				dst[k] = append(d, v...)
				continue
			}
		}
		dst[k] = v
	}
}

// statusLine shows StackRudder's line under the status line the session would have had,
// which gets the same input.
func statusLine(binary string, theirs map[string]any) map[string]any {
	ours := "'" + strings.ReplaceAll(binary, "'", `'\''`) + "' status"
	line := map[string]any{}
	for k, v := range theirs {
		line[k] = v
	}
	line["type"] = "command"
	if command, _ := theirs["command"].(string); theirs["type"] == "command" && strings.TrimSpace(command) != "" {
		// Newlines end a trailing comment in their command before the subshell closes.
		ours = "input=$(cat); printf '%s' \"$input\" | (\n" + command + "\n); printf '%s' \"$input\" | " + ours
	}
	line["command"] = ours
	return line
}

// userSettings reads the few keys of the user's Claude settings that StackRudder adapts to.
func userSettings(userDir string) (s struct {
	OutputStyle string
	StatusLine  map[string]any
}, err error) {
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

// Skills returns the names of the user's own skills, for the setting that leaves some out.
func Skills(userDir string) []string {
	dir := filepath.Join(userDir, "skills")
	entries, _ := os.ReadDir(dir) // none without the folder
	var names []string
	for _, e := range entries {
		if _, err := os.Stat(filepath.Join(dir, e.Name(), "SKILL.md")); err == nil {
			names = append(names, e.Name())
		}
	}
	return names
}

// leaveOut removes the sections of the base instructions that the user turned off, named
// by their headings, such as "memory", separated by commas.
func leaveOut(text, off string) string {
	var names []string
	for _, name := range strings.Split(off, ",") {
		names = append(names, strings.ToLower(strings.TrimSpace(name)))
	}
	parts := strings.Split(text, "\n## ")
	kept := parts[:1]
	for _, part := range parts[1:] {
		heading, _, _ := strings.Cut(part, "\n")
		if !slices.Contains(names, strings.ToLower(strings.TrimSpace(heading))) {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "\n## ")
}

// Worker defines the agent that a Claude session hands decided work to.
func Worker(prompt, model string, servers []string) map[string]any {
	tools := []string{"Bash", "Read", "Edit", "Write"}
	if len(servers) > 0 {
		tools = append(tools, "ToolSearch")
	}
	for _, n := range servers {
		tools = append(tools, "mcp__"+notInToolName.ReplaceAllString(n, "_"))
	}
	return map[string]any{"description": workerUse, "prompt": prompt, "model": model, "tools": tools}
}

// advisor is the model of Claude's own advisor tool, only when the user names one: on 37
// real fixes an Opus advisor tripled a Haiku session's cost and solved no task more. An
// advisorModel in the user's own settings applies by itself.
func advisor(env []string) string {
	return strings.TrimSuffix(lookup(env, "STACKRUDDER_ADVISOR"), "off")
}

// Trusted reports whether the user lets changes through server run without asking each time.
func Trusted(server string, env []string) bool {
	for _, name := range strings.Split(lookup(env, "STACKRUDDER_MCP_WRITE"), ",") {
		if strings.TrimSpace(name) == server {
			return true
		}
	}
	return false
}

func lookup(env []string, name string) string {
	value := ""
	for _, e := range env { // the last one wins, as in exec
		key, v, _ := strings.Cut(e, "=")
		if key == name || runtime.GOOS == "windows" && strings.EqualFold(key, name) {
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
	return platform.Rename(f.Name(), path)
}
