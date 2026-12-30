//go:build !windows

package system

import (
	"errors"
	"os"
	"syscall"
)

// Alive reports whether a process still runs.
func Alive(pid int) bool {
	process, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	defer process.Release()
	return exists(process.Signal(syscall.Signal(0)))
}

// Signal zero can find a process even when the caller may not signal it.
func exists(err error) bool { return err == nil || errors.Is(err, syscall.EPERM) }
