package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const replaced = ".old-" // before a number, in the name of a copy that was running when it was replaced

// place copies this program, because links need a permission here that most users lack.
func place(self, name string) error {
	file := name + ".exe"
	if strings.EqualFold(self, file) {
		return nil
	}
	if _, err := os.Lstat(file); err == nil {
		if !ours(file) {
			return fmt.Errorf("%s exists and is not StackRudder; remove it first if it is not needed", file)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	from, err := os.Open(self)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.CreateTemp(filepath.Dir(file), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(to.Name())
	_, err = io.Copy(to, from)
	if err := errors.Join(err, to.Close()); err != nil {
		return err
	}
	if _, err := setAside(file); err != nil {
		return err
	}
	return os.Rename(to.Name(), file)
}

// putRelease puts the new program in the place of this one and of the copies that install made.
func putRelease(dir, self string) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	fresh := filepath.Join(dir, "stackrudder.exe")
	if !ours(fresh) {
		return errors.New("the release does not hold this program")
	}
	names := []string{strings.TrimSuffix(self, ".exe")}
	for _, name := range adapters.Links() {
		if copied, _ := placed(self, filepath.Join(home, "bin", name)); copied {
			names = append(names, filepath.Join(home, "bin", name))
		}
	}
	for _, name := range names {
		if err := place(fresh, name); err != nil {
			return err
		}
	}
	return nil
}

// placed reports whether name is one of place, with an error when it is something else.
func placed(_, name string) (bool, error) {
	file := name + ".exe"
	if _, err := os.Lstat(file); errors.Is(err, fs.ErrNotExist) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if !ours(file) {
		return false, fmt.Errorf("%s is not this program: %s", filepath.Base(name), file)
	}
	return true, nil
}

// withdraw removes the copy only if it is this program, and returns what to tell the user.
func withdraw(_, name string) (string, error) {
	file := name + ".exe"
	if !ours(file) {
		return "", nil
	}
	left, err := setAside(file)
	if left != "" {
		return fmt.Sprintf("%s was running, and Windows keeps a running program: delete %s when it ends.\n", file, left), err
	}
	return "Removed " + file + ".\n", err
}

// setAside removes file, or renames it when it is running, and returns that name. It also
// removes the ones left before.
func setAside(file string) (left string, err error) {
	old, _ := filepath.Glob(file + replaced + "*") // the pattern is valid
	for _, o := range old {
		if ours(o) {
			_ = os.Remove(o) // one that still runs is left for the next time
		}
	}
	if err := os.Remove(file); err == nil || errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	left = fmt.Sprint(file, replaced, os.Getpid())
	return left, os.Rename(file, left)
}

func inPath(bin string) string {
	return "  [Environment]::SetEnvironmentVariable('Path', '" + strings.ReplaceAll(bin, "'", "''") + ";' + [Environment]::GetEnvironmentVariable('Path', 'User'), 'User')\n" +
		"(a PowerShell command; open the terminal again after it)\n" +
		"These are copies: run stackrudder install again after an update, from the new program."
}
