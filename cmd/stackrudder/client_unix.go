//go:build !windows

package main

import "syscall"

// replace gives this process to the client, so the terminal belongs to the client alone.
func replace(path string, args, env []string) error {
	return syscall.Exec(path, append([]string{path}, args...), env)
}

// ours reports whether path is a copy of this program; here install makes links.
func ours(string) bool { return false }

func isScript(string) bool { return false }
