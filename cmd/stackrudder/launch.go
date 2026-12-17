package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
)

// start replaces this process, so the terminal belongs to the client alone.
// shortcut: Windows has no equivalent call and reports an error; add a child process there when it is supported.
func start(client string, args []string) error {
	path, err := exec.LookPath(client)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	records, err := stackrudderHome()
	if err != nil {
		return err
	}
	if err := finish.Prune(records); err != nil {
		return err
	}
	env := os.Environ()
	switch client {
	case "claude":
		args, env, err = launch.Claude(envOr("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude")), filepath.Join(cache, "stackrudder", "claude"), binary, args, env)
		if err != nil {
			return err
		}
	case "codex":
		own := filepath.Join(home, ".stackrudder", "codex")
		user := envOr("CODEX_HOME", filepath.Join(home, ".codex"))
		args, env, err = launch.Codex(user, own, filepath.Join(records, "work"), filepath.Join(cache, "stackrudder", "codex"), binary, args, env)
		if err != nil {
			return err
		}
		if file := launch.ReplacedPrompt(user); file != "" {
			fmt.Fprintln(os.Stderr, "Your Codex config.toml replaces Codex's built-in instructions with", file+". Unless you want that, remove its model_instructions_file line.")
		}
		if hooks, err := finish.CodexHooks(binary); err != nil {
			return err
		} else if !finish.CodexTrusts(records, hooks) {
			fmt.Fprintln(os.Stderr, "Codex asks once, in an interactive session, whether you trust StackRudder's three hooks. Until you accept them there are no kept messages, reminders or final check.")
		}
	}
	return syscall.Exec(path, append([]string{path}, args...), env)
}

func envOr(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// runHook answers one hook. Exit code 1 reports a failure without holding up the session.
func runHook(event string, in io.Reader, out, stderr io.Writer) int {
	home, err := stackrudderHome()
	if err == nil {
		err = finish.Hook(event, home, in, out)
	}
	if err != nil {
		fmt.Fprintln(stderr, "stackrudder:", err)
		return 1
	}
	return 0
}
