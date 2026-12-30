//go:build !windows

package system

// Desktop is only a limit on Windows.
func Desktop() bool { return true }
