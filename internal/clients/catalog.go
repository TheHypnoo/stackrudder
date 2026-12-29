// Package clients defines the compiled-in interactive client contract.
// Adapters prepare one process; the launcher owns PATH, settings and exec.
package clients

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"
)

type Session struct {
	Home, Cache, Records, Binary string
	Args, Env                    []string
	Stderr                       io.Writer
}

type Adapter struct {
	Name, SessionID string
	Prepare         func(Session) (args, env []string, err error)
	Diagnose        func(records, binary string) ([]string, error)
	MCP             *MCP // nil means this client doesn't support server management
}

type Server struct {
	Name, URL string
	Command   []string
}

type MCP struct {
	Present func(path, name string) (bool, error)
	Add     func(Server) []string
	Remove  func(name string) []string
}

type Catalog struct{ entries []Adapter }

var executable = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

const reserved = "stackrudder help install uninstall hook work set usage checked doctor review status worker mcp bench pilot session check route observe workflow plan collect run compare replay"

// New checks programmer errors at startup, before a name becomes a symlink.
func New(entries ...Adapter) Catalog {
	c := Catalog{}
	for _, a := range entries {
		if !executable.MatchString(a.Name) || slices.Contains(strings.Fields(reserved), a.Name) || a.SessionID == "" || a.Prepare == nil || c.Has(a.Name) {
			panic(fmt.Sprintf("invalid or duplicate client %q", a.Name))
		}
		if m := a.MCP; m != nil && (m.Present == nil || m.Add == nil || m.Remove == nil) {
			panic("incomplete MCP adapter for " + a.Name)
		}
		c.entries = append(c.entries, a)
	}
	return c
}

func (c Catalog) Lookup(name string) (Adapter, bool) {
	for _, a := range c.entries {
		if a.Name == name {
			return a, true
		}
	}
	return Adapter{}, false
}

func (c Catalog) Has(name string) bool { _, ok := c.Lookup(name); return ok }

func (c Catalog) Names() []string {
	names := make([]string, 0, len(c.entries))
	for _, a := range c.entries {
		names = append(names, a.Name)
	}
	return names
}

// Links includes the CLI so its commands work when a host only knows the link directory.
func (c Catalog) Links() []string { return append(c.Names(), "stackrudder") }

func (c Catalog) Managed() []string {
	return slices.DeleteFunc(c.Names(), func(name string) bool { a, _ := c.Lookup(name); return a.MCP == nil })
}
