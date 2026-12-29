package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
)

type diagnostics struct {
	lines  []string
	failed bool
}

func (d *diagnostics) fail(message string) {
	d.failed = true
	d.lines = append(d.lines, "✗ "+message)
}

func setupStatus() []string { return inspectSetup(false).lines }

// Direct launches require a client, not the optional links for other programs.
func inspectSetup(full bool) diagnostics {
	var d diagnostics
	home, err := stackrudderHome()
	if err != nil {
		d.fail(err.Error())
		return d
	}
	self, err := finish.Self()
	if err != nil {
		d.fail(err.Error())
		return d
	}
	if full {
		if _, err := settings.Load(home); err != nil {
			d.fail(err.Error())
		}
		if _, err := settings.Project(home, "-"); err != nil {
			d.fail(err.Error())
		}
	}
	available := false
	for _, name := range adapters.Links() {
		link := filepath.Join(home, "bin", name)
		target, err := os.Readlink(link)
		switch {
		case errors.Is(err, os.ErrNotExist): // optional
		case err != nil:
			d.fail(err.Error())
		case target != self:
			d.fail(name + " points to " + target + ", not to this program")
		}
		if name == "stackrudder" {
			continue
		}
		path, err := realClient(name)
		if err != nil {
			continue
		}
		available = true
		d.lines = append(d.lines, "✓ stackrudder "+name+" uses "+path)
		if target == self {
			if found, err := exec.LookPath(name); err == nil && found == link {
				d.lines = append(d.lines, "✓ "+name+" starts through StackRudder")
			} else {
				d.lines = append(d.lines, "· "+link+" is not first in PATH")
			}
		}
		if a, ok := adapters.Lookup(name); full && ok && a.Diagnose != nil {
			lines, err := a.Diagnose(home, self)
			d.lines = append(d.lines, lines...)
			if err != nil {
				d.fail(err.Error())
			}
		}
	}
	if !available {
		d.fail("no client found in PATH: install " + strings.Join(adapters.Names(), " or "))
	}
	return d
}

func runDoctor(out io.Writer) int {
	d := inspectSetup(true)
	for _, line := range d.lines {
		fmt.Fprintln(out, line)
	}
	if d.failed {
		return 1
	}
	return 0
}
