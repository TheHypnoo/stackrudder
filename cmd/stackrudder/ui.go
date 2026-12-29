package main

import (
	"fmt"
	"os"
	"path/filepath"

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
