package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/launch"
)

// askServer answers a question with one MCP server that the session did not load.
func askServer(server, question string, out, stderr io.Writer) int {
	answer, err := helper(server, question)
	if answer != "" {
		fmt.Fprintln(out, answer)
	}
	if err != nil {
		fmt.Fprintln(stderr, "mcp:", err)
		return 1
	}
	return 0
}

func helper(server, question string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	args, env, err := launch.Helper(envOr("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")), server, os.Environ())
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, "claude", args...)
	var notices strings.Builder // Claude also lists there the servers left out
	command.Env, command.Stdin, command.Stderr, command.WaitDelay = env, strings.NewReader(question), &notices, 5*time.Second
	body, failed := command.Output()
	var result struct {
		Result  string
		IsError bool `json:"is_error"`
		Denials []struct {
			Tool string `json:"tool_name"`
		} `json:"permission_denials"`
	}
	if err := json.Unmarshal(body, &result); err != nil {
		return "", errors.Join(failed, fmt.Errorf("unexpected answer from claude: %w\n%s", err, notices.String()))
	}
	if len(result.Denials) > 0 {
		return result.Result, fmt.Errorf("%s was blocked, because %s does not declare it read-only. To use it, the user can exit and run: stackrudder claude --with '%s' --continue", result.Denials[0].Tool, server, server)
	}
	if result.IsError && failed == nil {
		failed = errors.New("the helper stopped before it finished")
	}
	return result.Result, failed
}
