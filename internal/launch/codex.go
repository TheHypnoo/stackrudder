package launch

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

var (
	ownDeveloperText = regexp.MustCompile(`(?m)^\s*developer_instructions\s*=`)
	ownBasePrompt    = regexp.MustCompile(`(?m)^\s*model_instructions_file\s*=\s*(.+)$`)
	firstTable       = regexp.MustCompile(`(?m)^\s*\[`)
)

// Codex returns the arguments and environment for the client. userHome is the
// user's Codex directory. Codex always loads its AGENTS.md, so when Gentle AI
// wrote it, the session uses ownHome instead, which links to everything else there. The
// session can write to records, and runs binary as the command "stackrudder" from cache.
func Codex(userHome, ownHome, records, cache, binary string, args, env []string) ([]string, []string, error) {
	if userHome == ownHome { // started from inside a StackRudder session
		return args, env, nil
	}
	if len(args) > 0 && (args[0] == "login" || args[0] == "logout") {
		return args, env, nil // signing out deletes the file, not what a link points to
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
	worker, err := codexWorker(userHome, cache, lookup(env, finish.WorkerModel))
	if err != nil {
		return nil, nil, err
	}
	if worker == nil {
		env = append(env, finish.WorkerModel+"=off")
	}
	args = slices.Concat(own, worker, args)
	instructions := profiles.Core + "\n" + profiles.Work
	file, body, err := codexInstructions(userHome)
	if err != nil {
		return nil, nil, err
	}
	if !strings.Contains(body, blockStart) {
		config, err := os.ReadFile(filepath.Join(userHome, "config.toml"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, err
		}
		if ownDeveloperText.Match(config) {
			return nil, nil, fmt.Errorf("developer_instructions in config.toml would be replaced; move that text to %s", file)
		}
		return append([]string{"-c", "developer_instructions=" + quote(instructions)}, args...), env, nil
	}
	users, err := withoutGentleBlocks(body)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", file, err)
	}
	if err := write(filepath.Join(ownHome, "AGENTS.md"), []byte(strings.TrimSpace(instructions+"\n"+users)+"\n"), 0o600); err != nil {
		return nil, nil, err
	}
	if err := errors.Join(linkHome(userHome, ownHome), write(filepath.Join(bin, "gentle-ai"), []byte(shim), 0o700)); err != nil {
		return nil, nil, err
	}
	config, err := os.ReadFile(filepath.Join(userHome, "config.toml"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	// A list of the user's own would be replaced, so then their skills stay as they set them.
	if _, skills := gentleExtras(lookup(env, "HOME")); len(skills) > 0 && !bytes.Contains(config, []byte("skills.config")) {
		var off []string
		for _, name := range slices.Sorted(maps.Keys(skills)) {
			off = append(off, fmt.Sprintf("{name=%q,enabled=false}", name))
		}
		args = append([]string{"-c", "skills.config=[" + strings.Join(off, ",") + "]"}, args...)
	}
	env = append(env, "CODEX_HOME="+ownHome)
	if lookup(env, "CODEX_SQLITE_HOME") == "" { // a variable, so that the reviewer's Codex gets it too
		env = append(env, "CODEX_SQLITE_HOME="+userHome)
	}
	return args, env, nil
}

// codexInstructions returns the file that Codex would load: the first one with text.
func codexInstructions(home string) (file, body string, err error) {
	for _, name := range []string{"AGENTS.override.md", "AGENTS.md"} {
		file = filepath.Join(home, name)
		text, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", "", err
		}
		if strings.TrimSpace(string(text)) != "" {
			return file, string(text), nil
		}
	}
	return file, "", nil
}

// linkHome makes own show the user's files. Codex writes through these links, so a renewed
// sign-in, accepted hooks and sessions stay in one place for both. Files that belong to a
// running process are not shared, nor are plugin catalogs, which Codex only updates in place, and the databases are found through a variable.
func linkHome(user, own string) error {
	entries, err := os.ReadDir(user)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, "AGENTS.") || strings.Contains(name, ".sqlite") || strings.HasPrefix(name, "app-server-") ||
			slices.Contains([]string{"ipc", "tmp", ".tmp", "log"}, name) {
			continue
		}
		from, to := filepath.Join(user, name), filepath.Join(own, name)
		if info, err := os.Lstat(to); err == nil {
			if now, _ := os.Readlink(to); now == from || info.Mode()&fs.ModeSymlink == 0 {
				continue // a real file there was written by the user or by Codex
			}
			if err := os.Remove(to); err != nil {
				return err
			}
		}
		if err := os.Symlink(from, to); err != nil && !errors.Is(err, fs.ErrExist) { // two sessions can start together
			return err
		}
	}
	return nil
}

// codexWorker defines the agent that writes for an Astra model, by default on the newest
// Sol that this account offers. It returns nothing when there is none or it is off.
func codexWorker(userHome, cache, model string) ([]string, error) {
	if model == "" {
		var catalog struct {
			Models []struct{ Slug, Visibility string }
		}
		// Codex keeps the newest first. Without the catalog, as before the first session, there is no worker.
		if body, err := os.ReadFile(filepath.Join(userHome, "models_cache.json")); err == nil {
			_ = json.Unmarshal(body, &catalog)
		}
		for _, m := range catalog.Models {
			if strings.HasSuffix(m.Slug, "-sol") && m.Visibility == "list" {
				model = m.Slug
				break
			}
		}
	}
	if model == "" || model == "off" {
		return nil, nil
	}
	text := "model = " + quote(model) + "\ndeveloper_instructions = " + quote(profiles.Worker) + "\n"
	file, err := keep(cache, "worker", ".toml", []byte(text))
	return []string{"-c", "agents.worker.description=" + quote(workerUse), "-c", "agents.worker.config_file=" + quote(file)}, err
}

// ReplacedPrompt returns the file that the user's configuration puts in place of Codex's
// built-in instructions, if any. Some memory tools leave one there.
func ReplacedPrompt(userHome string) string {
	config, err := os.ReadFile(filepath.Join(userHome, "config.toml"))
	if err != nil {
		return ""
	}
	if at := firstTable.FindIndex(config); at != nil {
		config = config[:at[0]]
	}
	if found := ownBasePrompt.FindSubmatch(config); found != nil {
		return strings.TrimSpace(string(found[1]))
	}
	return ""
}

// quote writes a TOML string. JSON strings are valid ones, except for an escape that
// Go adds only to <, > and &, and TOML has no need of it.
func quote(text string) string {
	var out strings.Builder
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text) // a string always encodes
	return strings.TrimSuffix(out.String(), "\n")
}
