package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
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
		err = tui.Run(home, tui.Actions{Install: install, Uninstall: uninstall, Status: setupStatus})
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
		path, err := realClient(client)
		if err != nil {
			lines = append(lines, "· "+client+" is not installed")
			continue
		}
		var have []string
		for _, s := range servers {
			mark := "✗ "
			if exec.Command(path, "mcp", "get", s.name).Run() == nil {
				mark = "✓ "
			}
			have = append(have, mark+s.name)
		}
		lines = append(lines, fmt.Sprintf("%-7s %s", client+":", strings.Join(have, "  ")))
	}
	return lines
}
