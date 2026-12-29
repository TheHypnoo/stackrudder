package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/tui"
)

// interactive reports whether a person sits at both ends, which the interface needs.
func interactive() bool {
	for _, f := range []*os.File{os.Stdin, os.Stdout} {
		info, err := f.Stat()
		if err != nil || info.Mode()&os.ModeCharDevice == 0 {
			return false
		}
	}
	return true
}

func runUI() int {
	home, err := stackrudderHome()
	if err == nil {
		root := ""
		if here, err := os.Getwd(); err == nil {
			root, _ = snapshot.Root(here) // outside a checkout only the values for all projects show
		}
		err = tui.Run(home, tui.Actions{Install: install, Uninstall: uninstall, Status: setupStatus, Project: root, Components: components, Toggle: toggle, FirstRun: !settings.Saved(home), Skills: func() []string {
			user, _ := os.UserHomeDir()
			return launch.Skills(envOr("CLAUDE_CONFIG_DIR", filepath.Join(user, ".claude")))
		}, Servers: func() []string {
			user, _ := os.UserHomeDir() // without it only the servers already chosen show
			return launch.Servers(envOr("CLAUDE_CONFIG_DIR", filepath.Join(user, ".claude")))
		}})
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "stackrudder:", err)
		return 1
	}
	return 0
}

// setupStatus describes the links and which servers each client has.
func setupStatus() []string {
	home, err := stackrudderHome()
	if err != nil {
		return []string{err.Error()}
	}
	self, _ := finish.Self()
	bin := filepath.Join(home, "bin")
	var lines, missing []string
	for _, name := range links {
		target, err := os.Readlink(filepath.Join(bin, name))
		switch {
		case err != nil:
			missing = append(missing, name)
		case target != self:
			lines = append(lines, "✗ "+name+" points to "+target+", not to this program")
		}
	}
	if len(missing) > 0 {
		lines = append(lines, "✗ no link for "+strings.Join(missing, ", ")+": press i in stackrudder, or run stackrudder install")
	}
	if len(lines) == 0 {
		lines = append(lines, "✓ links in "+bin)
	}
	if found, err := exec.LookPath("claude"); err == nil && found == filepath.Join(bin, "claude") {
		lines = append(lines, "✓ claude and codex in this shell start through StackRudder")
	} else {
		lines = append(lines, "✗ "+bin+" is not first in this shell's PATH")
	}
	for _, client := range clients {
		if _, err := realClient(client); err != nil {
			lines = append(lines, "· "+client+" is not installed")
		}
	}
	return lines
}
