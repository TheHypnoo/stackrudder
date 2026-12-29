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
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/tui"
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
	for _, name := range links {
		if err := link(bin, self, name); err != nil {
			return err
		}
	}
	if withServers {
		for _, s := range servers {
			if err := addServer(home, s, out); err != nil {
				return err
			}
		}
	}
	fmt.Fprintf(out, "Installed %s/claude, %s/codex and %s/stackrudder.\nPut them first in PATH, for example with this line in ~/.zshrc or ~/.bashrc:\n  export PATH=\"%s:$PATH\"\nPrograms that start claude or codex by name then run them through StackRudder. Undo it all with: stackrudder uninstall\n", bin, bin, bin, bin)
	return nil
}

// link points bin/name at this program, unless something else already has that name.
func link(bin, self, name string) error {
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	path := filepath.Join(bin, name)
	target, err := os.Readlink(path)
	switch {
	case err == nil && target == self:
		return nil
	case err == nil:
		return fmt.Errorf("%s points to %s, not to StackRudder; remove it first if it is not needed", path, target)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s exists and is not a link; remove it first if it is not needed", path)
	}
	return os.Symlink(self, path)
}

// installedRecord lists the servers that StackRudder added, the only ones it removes.
func installedRecord(home string) (string, []added, error) {
	record := filepath.Join(home, "installed.json")
	var done []added
	body, err := os.ReadFile(record)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return record, nil, err
	}
	if len(body) > 0 {
		if err := json.Unmarshal(body, &done); err != nil {
			return record, nil, fmt.Errorf("%s: %w", record, err)
		}
	}
	return record, done, nil
}

// addServer adds the server to each installed client that lacks it.
func addServer(home string, s server, out io.Writer) error {
	record, done, err := installedRecord(home)
	if err != nil {
		return err
	}
	for _, client := range clients {
		path, err := realClient(client)
		if err != nil {
			continue // not installed
		}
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
	record, done, err := installedRecord(home)
	if err != nil {
		return err
	}
	for _, a := range done {
		if err := remove(a, out); err != nil {
			return err
		}
	}
	if err := os.Remove(record); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	fmt.Fprintf(out, "%s still holds tracked work and check records; delete it if you no longer want them.\n", home)
	return nil
}

// remove takes a server that StackRudder added out of its client.
func remove(a added, out io.Writer) error {
	path, err := realClient(a.Client)
	if err != nil {
		return nil
	}
	if exec.Command(path, "mcp", "get", a.Server).Run() != nil {
		return nil // already removed by hand
	}
	args := []string{"mcp", "remove", a.Server}
	if a.Client == "claude" {
		args = []string{"mcp", "remove", "-s", "user", a.Server}
	}
	if body, err := exec.Command(path, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%s %v: %w: %s", a.Client, args, err, body)
	}
	fmt.Fprintf(out, "Removed %s from %s.\n", a.Server, a.Client)
	return nil
}

// components lists what install can add, each with whether it is there. It asks the clients,
// so it is slow.
func components() []tui.Component {
	home, err := stackrudderHome()
	if err != nil {
		return nil
	}
	self, _ := finish.Self()
	var all []tui.Component
	for _, client := range clients {
		target, err := os.Readlink(filepath.Join(home, "bin", client))
		all = append(all, tui.Component{Name: "link " + client, On: err == nil && target == self,
			Help: client + " started by name, in a shell or by another program, runs through StackRudder"})
	}
	for _, s := range servers {
		c := tui.Component{Name: "server " + s.name, On: true}
		var have []string
		for _, client := range clients {
			path, err := realClient(client)
			if err != nil {
				continue
			}
			mark := "✓ "
			if exec.Command(path, "mcp", "get", s.name).Run() != nil {
				mark, c.On = "✗ ", false
			}
			have = append(have, mark+client)
		}
		c.Help = "MCP server for the installed clients: " + strings.Join(have, ", ")
		all = append(all, c)
	}
	return all
}

// toggle adds or removes one component. Off removes only what StackRudder added.
func toggle(name string, on bool, out io.Writer) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	self, err := finish.Self()
	if err != nil {
		return err
	}
	kind, what, _ := strings.Cut(name, " ")
	switch {
	case kind == "link" && slices.Contains(clients, what) && on:
		bin := filepath.Join(home, "bin")
		if err := link(bin, self, "stackrudder"); err != nil {
			return err
		}
		return link(bin, self, what)
	case kind == "link" && slices.Contains(clients, what):
		path := filepath.Join(home, "bin", what)
		if target, err := os.Readlink(path); err != nil || target != self {
			return nil // not StackRudder's
		}
		return os.Remove(path)
	case kind == "server":
		i := slices.IndexFunc(servers, func(s server) bool { return s.name == what })
		if i < 0 {
			break
		}
		if on {
			return addServer(home, servers[i], out)
		}
		record, done, err := installedRecord(home)
		if err != nil {
			return err
		}
		ours := slices.DeleteFunc(slices.Clone(done), func(a added) bool { return a.Server != what })
		if len(ours) == 0 {
			return fmt.Errorf("%s was added by you, not by StackRudder, so it stays: remove it with the client's mcp remove", what)
		}
		for _, a := range ours {
			if err := remove(a, out); err != nil {
				return err
			}
		}
		body, err := json.Marshal(slices.DeleteFunc(done, func(a added) bool { return a.Server == what }))
		if err != nil {
			return err
		}
		return os.WriteFile(record, body, 0o600)
	}
	return fmt.Errorf("unknown component %q", name)
}
