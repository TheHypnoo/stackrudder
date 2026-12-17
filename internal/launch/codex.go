package launch

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

var ownDeveloperText = regexp.MustCompile(`(?m)^\s*developer_instructions\s*=`)

// Codex returns the arguments and environment for the client. userHome is the
// user's Codex directory. Codex always loads its AGENTS.md, so when Gentle AI
// wrote it, the session uses ownHome instead, which needs its own sign-in:
// sharing credentials between two homes could end the user's normal session. The session
// can write to records, and runs binary as the command "stackrudder" from cache.
func Codex(userHome, ownHome, records, cache, binary string, args, env []string) ([]string, []string, error) {
	if userHome == ownHome { // started from inside a StackRudder session
		return args, env, nil
	}
	hooks, err := finish.CodexHooks(binary)
	if err != nil {
		return nil, nil, err
	}
	bin := filepath.Join(cache, "bin")
	if err := errors.Join(os.MkdirAll(records, 0o700), write(filepath.Join(bin, "stackrudder"), []byte(Command(binary)), 0o700)); err != nil {
		return nil, nil, err
	}
	env = append(env, "PATH="+bin+string(os.PathListSeparator)+lookup(env, "PATH"), work.Client+"=codex")
	own := []string{"--add-dir", records}
	for _, hook := range hooks {
		own = append(own, "-c", hook)
	}
	args = append(own, args...)
	instructions := profiles.Core + "\n" + profiles.Work
	file := filepath.Join(userHome, "AGENTS.md")
	body, err := os.ReadFile(file)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	if !strings.Contains(string(body), blockStart) {
		config, err := os.ReadFile(filepath.Join(userHome, "config.toml"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		if ownDeveloperText.Match(config) {
			return nil, nil, fmt.Errorf("developer_instructions in config.toml would be replaced; move that text to %s", file)
		}
		text, err := json.Marshal(instructions) // a JSON string is also a TOML string
		if err != nil {
			return nil, nil, err
		}
		return append([]string{"-c", "developer_instructions=" + string(text)}, args...), env, nil
	}
	users, err := withoutGentleBlocks(string(body))
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := write(filepath.Join(ownHome, "AGENTS.md"), []byte(strings.TrimSpace(instructions+"\n"+users)+"\n"), 0o600); err != nil {
		return nil, nil, err
	}
	config := filepath.Join(ownHome, "config.toml")
	if _, err := os.Stat(config); errors.Is(err, fs.ErrNotExist) { // later changes to it belong to the user
		if err := write(config, profiles.CodexConfig, 0o600); err != nil {
			return nil, nil, err
		}
	} else if err != nil {
		return nil, nil, err
	}
	return args, append(env, "CODEX_HOME="+ownHome), nil
}
