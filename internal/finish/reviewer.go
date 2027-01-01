package finish

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/system"
	"github.com/TheHypnoo/stackrudder/profiles"
)

var errSignal, errSilent = errors.New("stopped by a signal"), errors.New("the reviewer went silent")

// active passes the reviewer's output on and keeps when it last wrote.
type active struct {
	w  io.Writer
	at atomic.Int64
}

func (a *active) Write(p []byte) (int, error) {
	a.at.Store(time.Now().UnixNano())
	return a.w.Write(p)
}

// reviewer starts the session's client on input in a disposable copy of the project,
// after setup, when given, prepared that copy.
func (e session) reviewer(client, input, model, effort string, deep bool, setup func(project string) error) (v verdict, cost float64, err error) {
	if client != "claude" && client != "codex" {
		return verdict{}, 0, fmt.Errorf("no reviewer for %s: set STACKRUDDER_REVIEWER explicitly", client)
	}
	// A signal ends the reviewer like the time limit does, so the copy is still removed. One
	// that this process was started to ignore, as with nohup, stays ignored.
	signals := append(slices.DeleteFunc([]os.Signal{syscall.SIGINT, syscall.SIGHUP}, signal.Ignored), syscall.SIGTERM)
	ended, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	limit := reviewLimit(client, deep)
	ceiling, cancel := context.WithTimeout(ended, limit)
	defer cancel()
	ctx, quiet := context.WithCancelCause(ceiling)
	defer quiet(nil)
	scratch, remove, err := newCopy(ctx)
	if err != nil {
		return verdict{}, 0, err
	}
	defer func() {
		v.left = remove()
		if ended.Err() != nil {
			err = fmt.Errorf("%w: %w", errSignal, context.Cause(ended))
		}
	}()
	project := filepath.Join(scratch, "project")
	tree, _ := e.tree.Take() // shortcut: without it the record takes the tree after the review
	if err := e.tree.CopyTo(ctx, project); err != nil {
		return verdict{}, 0, err
	}
	if setup != nil {
		if err := setup(project); err != nil {
			return verdict{}, 0, err
		}
	}
	reviewer, read := claudeReviewer, readReview
	if client == "codex" {
		reviewer, read = codexReviewer, readCodexReview
	}
	args, err := reviewer(scratch, effort)
	if err != nil {
		return verdict{}, 0, err
	}
	if e.foreign {
		if args, err = foreignArgs(client, args, scratch); err != nil {
			return verdict{}, 0, err
		}
	}
	if model != "" {
		args = append(args, "--model", model)
	}
	cmd := exec.CommandContext(ctx, client, args...)
	cmd.Dir, cmd.Stdin = project, strings.NewReader(input)
	// Claude Code's sandbox would give it the temporary folder that the user's other sessions share.
	temp := filepath.Join(scratch, "tmp")
	if err := os.Mkdir(temp, 0o700); err != nil {
		return verdict{}, 0, err
	}
	// The reviewer's own session is not reviewed.
	cmd.Env = append(os.Environ(), "STACKRUDDER_CHECK=off", "TMPDIR="+temp, "TEMP="+temp, "TMP="+temp, "CLAUDE_CODE_TMPDIR="+temp,
		"CLAUDE_CODE_DISABLE_ATTACHMENTS=1") // an @path in the reviewed text would send that file to the model
	if e.foreign { // the commands cannot read the user's own, which can hold secrets, and Git would stop
		cmd.Env = append(cmd.Env, "GIT_CONFIG_GLOBAL="+os.DevNull)
	}
	cmd.WaitDelay = 5 * time.Second // a child that keeps the output open does not hold the hook
	var stdout, stderr bytes.Buffer
	out := &active{w: &stdout}
	out.at.Store(time.Now().UnixNano())
	cmd.Stdout, cmd.Stderr = out, &stderr
	idle := idleLimit
	go func() { // every event, such as a command that finished, shows the reviewer still works
		tick := time.NewTicker(idle / 10)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				if time.Since(time.Unix(0, out.at.Load())) > idle {
					quiet(errSilent)
					return
				}
			}
		}
	}()
	// Do not announce a running reviewer until the executable has started.
	runErr := runGroup(cmd, func() { _ = e.progress("running", true) })
	stream := stdout.Bytes()
	if exit, ok := runErr.(*exec.ExitError); ok {
		exit.Stderr = stderr.Bytes()
	}
	// Kept with the session, so a rejected proof can be explained later.
	log := "review.jsonl"
	if own, _ := ownClient(); client != own { // its own log, beside the session client's
		log = "review-" + client + ".jsonl"
	}
	if err := os.WriteFile(filepath.Join(e.dir, log), stream, 0o600); err != nil {
		return verdict{}, 0, err
	}
	if errors.Is(context.Cause(ctx), errSilent) {
		return verdict{}, 0, fmt.Errorf("stopped: the reviewer was silent for %s", idle)
	}
	if ctx.Err() != nil {
		return verdict{}, 0, fmt.Errorf("stopped after %s", limit)
	}
	v, cost, err = read(stream, project, e.tree.Root)
	v = v.decided(project)
	v.tree = tree
	if err != nil {
		if why := cause(stream, runErr); why != "" {
			err = fmt.Errorf("%s (%w)", why, errors.Join(err, runErr))
		} else {
			err = errors.Join(err, runErr)
		}
	}
	return v, cost, err
}

// cause is the client's own first words when it failed, such as a missing login or an
// unknown option, which it writes to its error output or as plain text among its events.
func cause(stream []byte, runErr error) string {
	var text []byte
	if exit, ok := runErr.(*exec.ExitError); ok {
		text = exit.Stderr
	}
	for _, line := range bytes.Split(append(text, append([]byte("\n"), stream...)...), []byte("\n")) {
		line = bytes.TrimSpace(line)
		// Claude Code starts with this notice also when it works.
		if len(line) > 0 && line[0] != '{' && !bytes.HasPrefix(line, []byte("⚠ Sandboxed commands")) {
			return limit(string(line), 200)
		}
	}
	return ""
}

func claudeReviewer(scratch, effort string) ([]string, error) {
	settings, err := reviewSettings(scratch)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(scratch, "settings.json")
	return []string{"--print", "--verbose", "--output-format", "stream-json", "--no-session-persistence", "--effort", effort,
		"--max-budget-usd", "2", "--setting-sources", "project,local", "--settings", file, "--strict-mcp-config",
		"--disallowedTools", "Agent", "--permission-mode", "acceptEdits", "--permission-prompts", "none", "--json-schema", reviewSchema}, os.WriteFile(file, settings, 0o600)
}

var desktop = system.Desktop // replaced by tests

// codexReviewer leaves out the user's configuration, because of its MCP servers.
// shortcut: that also drops a custom model provider, and the check then reports that it did not finish; pass the provider on when someone needs it.
func codexReviewer(scratch, effort string) ([]string, error) {
	if !desktop() { // it would spend the user's quota and run nothing
		return nil, errNoDesktop
	}
	file := filepath.Join(scratch, "schema.json")
	args := []string{"exec", "--json", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--disable", "hooks",
		"--sandbox", "workspace-write", "-c", "model_reasoning_effort=" + strconv.Quote(effort), "--output-schema", file}
	if dir := goCache(); dir != "" {
		args = append(args, "--add-dir", dir)
	}
	// Without the user's configuration a login kept in the system keyring is not found.
	if store := authStore(); store != "" {
		args = append(args, "-c", "cli_auth_credentials_store="+strconv.Quote(store))
	}
	args = append(args, sandboxChoice()...)
	return fastCodex(args), os.WriteFile(file, []byte(reviewSchema), 0o600)
}

var (
	errNoDesktop       = errors.New("Codex's sandbox does not start over SSH on Windows, so it cannot run commands: use a terminal on the PC's desktop")
	tableLine          = regexp.MustCompile(`^\s*\[+\s*([^\]]*?)\s*\]`)
	windowsSandboxLine = regexp.MustCompile(`^\s*(windows\s*\.\s*|windows\s*=\s*\{(?:.*,)?\s*)?sandbox\s*=\s*["']([a-z]+)["']`)
)

// sandboxChoice is needed on Windows, where Codex without this setting has no sandbox and
// refuses every command.
func sandboxChoice() []string {
	if runtime.GOOS != "windows" {
		return nil
	}
	return []string{"-c", "windows.sandbox=" + strconv.Quote(windowsSandbox(codexConfig()))}
}

// windowsSandbox is the sandbox the user chose, or the one that needs no administrator.
func windowsSandbox(config []byte) string {
	table := ""
	for line := range strings.Lines(string(config)) {
		if m := tableLine.FindStringSubmatch(line); m != nil {
			table = m[1]
		} else if m := windowsSandboxLine.FindStringSubmatch(line); m != nil && (m[1] == "" && table == "windows" || m[1] != "" && table == "") {
			return m[2]
		}
	}
	return "unelevated"
}

var authStoreLine = regexp.MustCompile(`(?m)^\s*cli_auth_credentials_store\s*=\s*"([a-z]+)"`)

// CodexHome is the directory of the user's Codex, or empty when no home directory is known.
func CodexHome() string {
	if home := os.Getenv("CODEX_HOME"); home != "" {
		return home
	}
	user, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(user, ".codex")
}

// codexConfig reads the user's Codex settings, which may not exist.
func codexConfig() []byte {
	home := CodexHome()
	if home == "" {
		return nil
	}
	config, err := os.ReadFile(filepath.Join(home, "config.toml"))
	if err != nil {
		return nil
	}
	return config
}

// authStore reads where the user's Codex keeps its login, from the top of its config.toml.
func authStore() string {
	config := codexConfig()
	if table := bytes.Index(config, []byte("\n[")); table >= 0 { // keys after a table header belong to it
		config = config[:table]
	}
	if m := authStoreLine.FindSubmatch(config); m != nil {
		return string(m[1])
	}
	return ""
}

// goCache is empty without Go, which cannot build when its cache is out of reach.
func goCache() string {
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if dir := strings.TrimSpace(string(out)); err == nil && filepath.IsAbs(dir) {
		return dir
	}
	return ""
}

// reviewSettings confines the reviewer to its copy, with no network beyond this machine.
func reviewSettings(scratch string) ([]byte, error) {
	var s map[string]any
	if err := json.Unmarshal(profiles.ClaudeSettings, &s); err != nil {
		return nil, err
	}
	writable := []string{scratch}
	if dir := goCache(); dir != "" {
		writable = append(writable, dir)
	}
	s["permissions"].(map[string]any)["allow"] = []string{"Bash"}
	if Quick(nil) {
		s["fastMode"] = true
	}
	s["sandbox"] = map[string]any{
		"enabled": true, "autoAllowBashIfSandboxed": true, "allowUnsandboxedCommands": false,
		"filesystem": map[string]any{"allowWrite": writable},
		"network":    map[string]any{"allowLocalBinding": true},
	}
	return json.Marshal(s)
}
