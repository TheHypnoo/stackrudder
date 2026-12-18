package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"

	"github.com/TheHypnoo/stackrudder/internal/finish"
)

var clients = []string{"claude", "codex"}

// links are the names install puts in StackRudder's bin: the clients, and this program
// so that its own commands work wherever it was built.
var links = []string{"claude", "codex", "stackrudder"}

// server is one MCP server that install can add: a command, or else a URL.
type server struct {
	name, url string
	command   []string
}

// The memory and code servers that the core instructions use, and Context7 for library docs.
var servers = []server{
	{name: "engram", command: []string{"engram", "mcp", "--tools=agent"}},
	{name: "codegraph", command: []string{"codegraph", "serve", "--mcp"}},
	{name: "context7", url: "https://mcp.context7.com/mcp"},
}

// added is what install added, so that uninstall removes that and nothing else.
type added struct {
	Client, Server string
}

func runInstall(args []string, out, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 1 && args[0] == "install":
		err = install(false, out)
	case len(args) == 2 && args[0] == "install" && args[1] == "--servers":
		err = install(true, out)
	case len(args) == 1 && args[0] == "uninstall":
		err = uninstall(out)
	default:
		err = errors.New("usage: stackrudder install [--servers] | stackrudder uninstall")
	}
	if err != nil {
		fmt.Fprintln(stderr, args[0]+":", err)
		return 1
	}
	return 0
}

func install(withServers bool, out io.Writer) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	self, err := finish.Self()
	if err != nil {
		return err
	}
	bin := filepath.Join(home, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	for _, name := range links {
		link := filepath.Join(bin, name)
		target, err := os.Readlink(link)
		switch {
		case err == nil && target == self:
			continue
		case err == nil:
			return fmt.Errorf("%s points to %s, not to StackRudder; remove it first if it is not needed", link, target)
		case !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("%s exists and is not a link; remove it first if it is not needed", link)
		}
		if err := os.Symlink(self, link); err != nil {
			return err
		}
	}
	if withServers {
		if err := addServers(home, out); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "Installed %s/claude, %s/codex and %s/stackrudder.\nPut them first in PATH, for example with this line in ~/.zshrc or ~/.bashrc:\n  export PATH=\"%s:$PATH\"\nPrograms that start claude or codex by name then run them through StackRudder. Undo it all with: stackrudder uninstall\n", bin, bin, bin, bin)
	return nil
}

func addServers(home string, out io.Writer) error {
	record := filepath.Join(home, "installed.json")
	var done []added
	if body, err := os.ReadFile(record); err == nil {
		if err := json.Unmarshal(body, &done); err != nil {
			return fmt.Errorf("%s: %w", record, err)
		}
	}
	for _, client := range clients {
		path, err := realClient(client)
		if err != nil {
			continue // not installed
		}
		for _, s := range servers {
			if s.command != nil {
				if _, err := exec.LookPath(s.command[0]); err != nil {
					fmt.Fprintf(out, "%s is not installed, so %s does not get it.\n", s.command[0], client)
					continue
				}
			}
			if exec.Command(path, "mcp", "get", s.name).Run() == nil {
				continue // the user has it already
			}
			args := []string{"mcp", "add"}
			if client == "claude" {
				args = append(args, "-s", "user")
				if s.url != "" {
					args = append(args, "-t", "http", s.name, s.url)
				}
			} else if s.url != "" {
				args = append(args, s.name, "--url", s.url)
			}
			if s.command != nil {
				args = append(append(args, s.name, "--"), s.command...)
			}
			if body, err := exec.Command(path, args...).CombinedOutput(); err != nil {
				return fmt.Errorf("%s %v: %w: %s", client, args, err, body)
			}
			fmt.Fprintf(out, "Added %s to %s.\n", s.name, client)
			if !slices.Contains(done, added{client, s.name}) {
				done = append(done, added{client, s.name})
			}
		}
	}
	body, err := json.Marshal(done)
	if err != nil {
		return err
	}
	return os.WriteFile(record, body, 0o600)
}

func uninstall(out io.Writer) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	self, err := finish.Self()
	if err != nil {
		return err
	}
	for _, name := range links {
		link := filepath.Join(home, "bin", name)
		if target, err := os.Readlink(link); err == nil && target == self {
			if err := os.Remove(link); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s.\n", link)
		}
	}
	record := filepath.Join(home, "installed.json")
	body, err := os.ReadFile(record)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var done []added
	if len(body) > 0 {
		if err := json.Unmarshal(body, &done); err != nil {
			return fmt.Errorf("%s: %w", record, err)
		}
	}
	for _, a := range done {
		path, err := realClient(a.Client)
		if err != nil {
			continue
		}
		args := []string{"mcp", "remove", a.Server}
		if a.Client == "claude" {
			args = []string{"mcp", "remove", "-s", "user", a.Server}
		}
		if exec.Command(path, "mcp", "get", a.Server).Run() != nil {
			continue // already removed by hand
		}
		if body, err := exec.Command(path, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s %v: %w: %s", a.Client, args, err, body)
		}
		fmt.Fprintf(out, "Removed %s from %s.\n", a.Server, a.Client)
	}
	if err := os.Remove(record); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	fmt.Fprintf(out, "%s still holds tracked work and check records; delete it if you no longer want them.\n", home)
	return nil
}
