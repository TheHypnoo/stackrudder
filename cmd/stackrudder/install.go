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

	"github.com/TheHypnoo/stackrudder/internal/clients"
	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/tui"
)

// The memory and code servers that the core instructions use, and Context7 for library docs.
var servers = []clients.Server{
	{Name: "engram", Command: []string{"engram", "mcp", "--tools=agent"}},
	{Name: "codegraph", Command: []string{"codegraph", "serve", "--mcp"}},
	{Name: "context7", URL: "https://mcp.context7.com/mcp"},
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
	for _, name := range adapters.Links() {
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
	fmt.Fprintf(out, "Installed links in %s: %s.\nTo route clients through StackRudder, put this directory first in PATH:\n  export PATH=\"%s:$PATH\"\nUndo with: stackrudder uninstall\n", bin, strings.Join(adapters.Links(), ", "), bin)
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

// Save each confirmed change before asking another client. A failed operation
// must leave a usable record for the next install or uninstall.
func saveInstalled(record string, done []added) error {
	if len(done) == 0 {
		if err := os.Remove(record); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(record), ".installed-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(done), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), record)
}

// addServer adds the server to each installed client that lacks it.
func addServer(home string, s clients.Server, out io.Writer) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	record, done, err := installedRecord(home)
	if err != nil {
		return err
	}
	for _, client := range adapters.Managed() {
		path, err := realClient(client)
		if err != nil {
			continue // not installed
		}
		if s.Command != nil {
			if _, err := exec.LookPath(s.Command[0]); err != nil {
				fmt.Fprintf(out, "%s is not installed, so %s does not get it.\n", s.Command[0], client)
				continue
			}
		}
		a := added{client, s.Name}
		present, err := serverPresent(path, a)
		if err != nil {
			return err
		}
		if present {
			continue // the user has it already
		}
		adapter, _ := adapters.Lookup(client)
		args := adapter.MCP.Add(s)
		if body, err := exec.Command(path, args...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s %v: %w: %s", client, args, err, body)
		}
		if !slices.Contains(done, a) {
			done = append(done, a)
			if err := saveInstalled(record, done); err != nil {
				return fmt.Errorf("added %s to %s but could not save %s: %w", s.Name, client, record, err)
			}
		}
		fmt.Fprintf(out, "Added %s to %s.\n", s.Name, client)
	}
	return nil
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
	for _, name := range adapters.Links() {
		link := filepath.Join(home, "bin", name)
		if target, err := os.Readlink(link); err == nil && target == self {
			if err := os.Remove(link); err != nil {
				return err
			}
			fmt.Fprintf(out, "Removed %s.\n", link)
		}
	}
	if err := removeServers(home, "", out); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s still holds tracked work and check records; delete it if you no longer want them.\n", home)
	return nil
}

// removeServers retries outstanding removals for one server, or all on uninstall.
func removeServers(home, name string, out io.Writer) error {
	record, done, err := installedRecord(home)
	if err != nil {
		return err
	}
	if name != "" && !slices.ContainsFunc(done, func(a added) bool { return a.Server == name }) {
		return fmt.Errorf("%s was added by you, not by StackRudder, so it stays: remove it with the client's mcp remove", name)
	}
	var pending []error
	for i := len(done) - 1; i >= 0; i-- {
		a := done[i]
		if name != "" && a.Server != name {
			continue
		}
		if err := remove(a, out); err != nil {
			pending = append(pending, err)
			continue
		}
		done = slices.Delete(done, i, i+1)
		if err := saveInstalled(record, done); err != nil {
			return errors.Join(err, errors.Join(pending...))
		}
	}
	return errors.Join(pending...)
}

// remove takes a server that StackRudder added out of its client.
func remove(a added, out io.Writer) error {
	if !adapters.Has(a.Client) {
		return fmt.Errorf("unknown client %q", a.Client)
	}
	path, err := realClient(a.Client)
	if err != nil {
		return fmt.Errorf("removal of %s pending: %w", a.Server, err)
	}
	present, err := serverPresent(path, a)
	if err != nil || !present {
		return err
	}
	adapter, _ := adapters.Lookup(a.Client)
	args := adapter.MCP.Remove(a.Server)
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
	for _, client := range adapters.Names() {
		target, err := os.Readlink(filepath.Join(home, "bin", client))
		all = append(all, tui.Component{Name: "link " + client, On: err == nil && target == self,
			Help: client + " started by name, in a shell or by another program, runs through StackRudder"})
	}
	for _, s := range servers {
		c := tui.Component{Name: "server " + s.Name, On: true}
		var have []string
		for _, client := range adapters.Managed() {
			path, err := realClient(client)
			if err != nil {
				continue
			}
			mark := "✓ "
			present, err := serverPresent(path, added{client, s.Name})
			switch {
			case err != nil:
				mark, c.Unknown, c.On = "? ", true, false
			case !present:
				mark, c.On = "✗ ", false
			}
			have = append(have, mark+client)
		}
		c.Help = "MCP server for the installed clients: " + strings.Join(have, ", ")
		if len(have) == 0 {
			c.Unknown, c.On, c.Help = true, false, "No installed client"
		}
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
	case kind == "link" && adapters.Has(what) && on:
		bin := filepath.Join(home, "bin")
		if err := link(bin, self, "stackrudder"); err != nil {
			return err
		}
		return link(bin, self, what)
	case kind == "link" && adapters.Has(what):
		path := filepath.Join(home, "bin", what)
		if target, err := os.Readlink(path); err != nil || target != self {
			return nil // not StackRudder's
		}
		return os.Remove(path)
	case kind == "server":
		i := slices.IndexFunc(servers, func(s clients.Server) bool { return s.Name == what })
		if i < 0 {
			break
		}
		if on {
			return addServer(home, servers[i], out)
		}
		return removeServers(home, what, out)
	}
	return fmt.Errorf("unknown component %q", name)
}
