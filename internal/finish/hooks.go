package finish

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/system"
)

type hook struct {
	client, name, matcher, status string // client is the client's name for the event, name is ours
	timeout                       time.Duration
}

// Changing a definition makes Codex skip that hook until the user trusts it again.
var hooks = []hook{
	{"SessionStart", "start", "", "", 30 * time.Second},
	{"UserPromptSubmit", "prompt", "", "", 30 * time.Second},
	{"PostToolUse", "passed", "Bash|Read|Grep|Glob|WebFetch|mcp__.*", "", 30 * time.Second},
	{"Stop", "stop", "", "StackRudder is checking the work", 2*workerLimit + time.Minute}, // a fix tried and then a check
	{"SessionEnd", "end", "", "", 30 * time.Second},
}

func (h hook) command(binary string) string {
	return fmt.Sprintf("'%s' hook %s", strings.ReplaceAll(binary, "'", `'\''`), h.name)
}

// Hooks returns the Claude Code hooks that call this binary.
func Hooks(binary string) map[string]any {
	all := map[string]any{}
	for _, h := range hooks {
		one := map[string]any{"type": "command", "command": h.command(binary), "timeout": int(h.timeout.Seconds())}
		if h.status != "" {
			one["statusMessage"] = h.status
		}
		group := map[string]any{"hooks": []any{one}}
		if h.matcher != "" {
			group["matcher"] = h.matcher
		}
		all[h.client] = []any{group}
	}
	return all
}

// CodexHooks returns the same hooks as Codex settings. Codex adds them to the user's own.
// PostToolUse is missing because it does not say there whether the command failed, and
// SessionEnd because Codex has no such event.
func CodexHooks(binary string) ([]string, error) {
	var all []string
	for _, h := range hooks {
		if line, err := h.codex(binary); err != nil || line != "" {
			if err != nil {
				return nil, err
			}
			all = append(all, line)
		}
	}
	return all, nil
}

// codex returns the hook as Codex settings, or nothing for an event Codex does not get.
func (h hook) codex(binary string) (string, error) {
	if h.name == "passed" || h.name == "end" {
		return "", nil
	}
	text := h.command(binary)
	if runtime.GOOS == "windows" { // Codex runs hooks with PowerShell there, and Claude Code with Git's shell
		text = fmt.Sprintf("& '%s' hook %s", strings.ReplaceAll(binary, "'", "''"), h.name)
	}
	var command strings.Builder // a JSON string is also a TOML string, but TOML has no need to escape &
	encoder := json.NewEncoder(&command)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(text)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`hooks.%s=[{hooks=[{type="command",command=%s,timeout=%d,statusMessage=%q}]}]`, h.client, strings.TrimSpace(command.String()), int(h.timeout.Seconds()), h.status), nil
}

// HooksGiven names the variable with the digest of the hooks a Codex session started with.
const HooksGiven = "STACKRUDDER_CODEX_HOOKS"

// HooksDigest identifies a set of hook definitions.
func HooksDigest(hooks []string) string {
	sum := sha256.Sum256([]byte(strings.Join(hooks, "\n")))
	return hex.EncodeToString(sum[:8])
}

// Codex skips a hook until the user trusts it, and again after its definition changes,
// without telling this program. So each hook that runs leaves its definition in this
// directory, one file for each event.
func trusted(home string) string { return filepath.Join(home, "codex-hooks-run") } // a new name: the old file listed hooks that never ran

// CodexTrusts reports whether each of these hooks has run as it is now.
func CodexTrusts(home string, hooks []string) bool {
	var ran []string
	files, _ := os.ReadDir(trusted(home))
	for _, f := range files {
		if body, err := system.ReadFile(filepath.Join(trusted(home), f.Name())); err == nil {
			ran = append(ran, string(body))
		}
	}
	return !slices.ContainsFunc(hooks, func(h string) bool { return !slices.Contains(ran, h) })
}

// Clients are the names that install gives to copies of this program. The CLI sets them.
var Clients []string

// Self is this program's file. Through a link or a copy named after a client it would be that
// client, so hooks and Codex's trust use the file under its own name.
func Self() (string, error) {
	binary, err := os.Executable()
	if err != nil {
		return "", err
	}
	binary, err = filepath.EvalSymlinks(binary)
	return named(binary), err
}

// rememberTrust records that the hook for this event ran, so Codex trusts it as it is now.
// A session started before an update has the old hooks: what ran there says nothing.
func rememberTrust(home, event string) error {
	binary, err := Self()
	if err != nil {
		return err
	}
	all, err := CodexHooks(binary)
	if err != nil || os.Getenv(HooksGiven) != HooksDigest(all) {
		return err
	}
	i := slices.IndexFunc(hooks, func(h hook) bool { return h.name == event })
	if i < 0 {
		return nil
	}
	line, err := hooks[i].codex(binary)
	if err != nil || line == "" {
		return err
	}
	dir := trusted(home)
	if body, err := os.ReadFile(filepath.Join(dir, event)); err == nil && string(body) == line {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".run-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	if err = errors.Join(err, f.Close()); err == nil {
		err = system.Rename(f.Name(), filepath.Join(dir, event)) // whole, even with hooks running together
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
