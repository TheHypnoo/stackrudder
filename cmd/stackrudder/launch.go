package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

// start replaces this process, so the terminal belongs to the client alone.
// shortcut: Windows has no equivalent call and reports an error; add a child process there when it is supported.
// seen lists the StackRudder programs a launch passed through. With two of them in PATH, an
// installed one and a new build, each would otherwise take the other for the client.
const seen = "STACKRUDDER_SEEN"

func start(client string, args []string) error {
	self, err := finish.Self()
	if err != nil {
		return err
	}
	if err := os.Setenv(seen, strings.Join(append(filepath.SplitList(os.Getenv(seen)), self), string(os.PathListSeparator))); err != nil {
		return err
	}
	path, err := realClient(client)
	if err != nil {
		return err
	}
	// The reviewer and other clients that a session starts run as they are.
	if os.Getenv(work.Client) != "" {
		return syscall.Exec(path, append([]string{path}, args...), os.Environ())
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	binary, err := finish.Self()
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
	root := ""
	if here, err := os.Getwd(); err == nil {
		root, _ = snapshot.Root(here) // outside a Git checkout only the general values apply
	}
	if err := settings.Apply(records, root); err != nil {
		return err
	}
	if err := work.Prune(records); err != nil {
		fmt.Fprintln(os.Stderr, "stackrudder:", err) // a wrong setting does not keep the client from starting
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
		user := finish.CodexHome()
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
			fmt.Fprintln(os.Stderr, "Codex runs StackRudder's three hooks only once you trust them, and asks only in an interactive session: run `stackrudder codex` in a terminal once and accept them. Until then, there and in programs that use codex app-server, there are no kept messages, reminders or final check.")
		}
	}
	return syscall.Exec(path, append([]string{path}, args...), lastWins(env))
}

// lastWins keeps only the last value of each variable. The client reads the first one, so
// a program that sets CODEX_HOME or PATH itself, as Orca does, would otherwise win.
func lastWins(env []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, e := range slices.Backward(env) {
		name, _, _ := strings.Cut(e, "=")
		if !seen[name] {
			seen[name] = true
			kept = append(kept, e)
		}
	}
	slices.Reverse(kept)
	return kept
}

// realClient finds the client in PATH, passing over links to this program.
func realClient(name string) (string, error) {
	self, err := finish.Self()
	if err != nil {
		return "", err
	}
	ours := append(filepath.SplitList(os.Getenv(seen)), self)
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		path, err := exec.LookPath(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if target, err := filepath.EvalSymlinks(path); err == nil && !slices.Contains(ours, target) {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s is not in PATH, apart from links to StackRudder", name)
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
