//go:build !windows

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// place links to this program, so that an update reaches every name.
func place(self, link string) error {
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		return err
	}
	target, err := os.Readlink(link)
	switch {
	case err == nil && target == self:
		return nil
	case err == nil:
		return fmt.Errorf("%s points to %s, not to StackRudder; remove it first if it is not needed", link, target)
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%s exists and is not a link; remove it first if it is not needed", link)
	}
	return os.Symlink(self, link)
}

// placed reports whether link is one of place, with an error when it is something else.
func placed(self, link string) (bool, error) {
	target, err := os.Readlink(link)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, err
	case target != self:
		return false, fmt.Errorf("%s points to %s, not to this program", filepath.Base(link), target)
	}
	return true, nil
}

// withdraw removes the link only if it is one of place, and returns what to tell the user.
func withdraw(self, link string) (string, error) {
	if target, err := os.Readlink(link); err != nil || target != self {
		return "", nil
	}
	return "Removed " + link + ".\n", os.Remove(link)
}

func inPath(bin string) string {
	return "  export PATH=\"" + bin + ":$PATH\""
}
