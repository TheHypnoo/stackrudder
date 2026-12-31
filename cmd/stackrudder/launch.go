package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/clients"
	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

// seen lists the StackRudder programs a launch passed through. With two of them in PATH, an
// installed one and a new build, each would otherwise take the other for the client.
const seen = "STACKRUDDER_SEEN"

// start gives the terminal to the client, and returns only when that fails.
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
		return replace(path, args, os.Environ())
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return err
	}
	records, err := stackrudderHome()
	if err != nil {
		return err
	}
	root := ""
	if here, err := os.Getwd(); err == nil {
		root, _ = snapshot.Root(here) // outside a Git checkout only the general values apply
	}
	if err := settings.Apply(records, root); err != nil {
		return err
	}
	if interactive() {
		announceUpdate(records, self, os.Stderr)
	}
	if err := finish.Prune(records); err != nil {
		return err
	}
	if err := work.Prune(records); err != nil {
		fmt.Fprintln(os.Stderr, "stackrudder:", err) // a wrong setting does not keep the client from starting
	}
	adapter, ok := adapters.Lookup(client)
	if !ok {
		return fmt.Errorf("unknown client %q", client)
	}
	args, env, err := adapter.Prepare(clients.Session{Home: home, Cache: filepath.Join(cache, "stackrudder", client), Records: records, Binary: self, Args: args, Env: os.Environ(), Stderr: os.Stderr})
	if err != nil {
		return err
	}
	env = append(env, work.Client+"="+client)
	return replace(path, args, lastWins(env))
}

// lastWins keeps only the last value of each variable. The client reads the first one, so
// a program that sets CODEX_HOME or PATH itself, as Orca does, would otherwise win.
func lastWins(env []string) []string {
	seen := map[string]bool{}
	var kept []string
	for _, e := range slices.Backward(env) {
		name, _, _ := strings.Cut(e, "=")
		if runtime.GOOS == "windows" {
			name = strings.ToUpper(name) // Path and PATH are the same there
		}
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
	passed, script := append(filepath.SplitList(os.Getenv(seen)), self), ""
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		path, err := exec.LookPath(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if target, err := filepath.EvalSymlinks(path); err == nil && !slices.Contains(passed, target) && !ours(target) {
			if isScript(path) {
				script = path
				continue
			}
			return path, nil
		}
	}
	if script != "" {
		return "", fmt.Errorf("%s is a script, which loses arguments with line breaks on Windows; install the %s.exe that its maker offers", script, name)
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
