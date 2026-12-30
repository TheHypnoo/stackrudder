package finish

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/profiles"
)

var delegateLimit = 30 * time.Minute

// OtherEffort is the effort of the other client when it works for the session.
const OtherEffort = "STACKRUDDER_OTHER_EFFORT"

// Delegate hands a decided change to a worker of the other client, Codex in a Claude
// session and Claude in a Codex one, in dir, and returns its report. Its edits stay in dir
// and are checked with the session's own change when the session stops.
func Delegate(dir, task string) (string, error) {
	_, client := ownClient()
	if client == "" {
		return "", errors.New("no cross-client worker configured for this client")
	}
	if _, err := exec.LookPath(client); err != nil {
		return "", fmt.Errorf("%s is not installed", client)
	}
	temp, err := os.MkdirTemp("", "stackrudder-worker-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	report := filepath.Join(temp, "report.txt")
	model := os.Getenv(OtherModel)
	if model == "" && client == "codex" {
		model = codexModel(WorkerSuffix(Best(nil)))
	}
	if model == "" && client == "claude" {
		model = map[bool]string{true: "opus", false: "sonnet"}[Best(nil)]
	}
	args, err := workerArgs(client, dir, report, model)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), delegateLimit)
	defer cancel()
	cmd := exec.CommandContext(ctx, client, args...)
	var stdout, stderr strings.Builder
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = dir, strings.NewReader(task), &stdout, &stderr, 5*time.Second
	cmd.Env = append(os.Environ(), "STACKRUDDER_CHECK=off") // its change is the session's, checked with it
	runErr := runGroup(cmd, func() {})
	answer := stdout.String()
	if client == "codex" {
		body, _ := os.ReadFile(report)
		answer = string(body)
	}
	if ctx.Err() != nil {
		return answer, fmt.Errorf("the %s worker stopped after %s", client, delegateLimit)
	}
	if runErr != nil {
		return answer, errors.Join(runErr, errors.New(lastLines(stderr.String(), 5)))
	}
	return strings.TrimSpace(answer), nil
}

// workerArgs starts the client on model, empty for its own default, without the user's MCP
// servers, able to edit dir and run commands there.
func workerArgs(client, dir, report, model string) ([]string, error) {
	if client == "codex" {
		if !desktop() {
			return nil, errNoDesktop
		}
		args := []string{"exec", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "--disable", "hooks",
			"--sandbox", "workspace-write", "-c", "developer_instructions=" + strconv.Quote(profiles.Worker), "-o", report}
		if model != "" {
			args = append(args, "--model", model)
		}
		if effort := os.Getenv(OtherEffort); effort != "" {
			args = append(args, "-c", "model_reasoning_effort="+strconv.Quote(effort))
		}
		if cache := goCache(); cache != "" {
			args = append(args, "--add-dir", cache)
		}
		if store := authStore(); store != "" {
			args = append(args, "-c", "cli_auth_credentials_store="+strconv.Quote(store))
		}
		return fastCodex(append(args, sandboxChoice()...)), nil
	}
	settings, err := reviewSettings(dir)
	if err != nil {
		return nil, err
	}
	args := []string{"--print", "--model", model, "--append-system-prompt", profiles.Worker, "--no-session-persistence",
		"--setting-sources", "project,local", "--settings", string(settings), "--strict-mcp-config",
		"--disallowedTools", "Agent", "--permission-mode", "acceptEdits", "--permission-prompts", "none"}
	if effort := os.Getenv(OtherEffort); effort != "" {
		args = append(args, "--effort", effort)
	}
	return args, nil
}

func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(lines[max(len(lines)-n, 0):], "\n")
}
