//go:build !windows

package system

import "os"

// Rename is os.Rename: only Windows refuses a file that something else is using.
func Rename(from, to string) error { return os.Rename(from, to) }

// ReadFile is os.ReadFile, for a file that Rename may be replacing.
func ReadFile(name string) ([]byte, error) { return os.ReadFile(name) }
