package main

import (
	"debug/buildinfo"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/TheHypnoo/stackrudder/internal/system"
)

// replace runs the client as a child and ends with its exit code, because Windows cannot
// replace a process. What the client leaves running on purpose, such as a server, goes on.
func replace(path string, args, env []string) error {
	signal.Notify(make(chan os.Signal, 1)) // Ctrl+C reaches both, and only the client answers it
	cmd := exec.Command(path, args...)
	cmd.Env, cmd.Stdin, cmd.Stdout, cmd.Stderr = env, os.Stdin, os.Stdout, os.Stderr
	err := system.Run(cmd, false, func() {})
	var exit *exec.ExitError
	if err == nil || errors.As(err, &exit) {
		os.Exit(cmd.ProcessState.ExitCode())
	}
	return err
}

// detach lets cmd go on after this program and its terminal end.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}

// ours reports whether path is a copy of this program, which is what install makes here.
func ours(path string) bool {
	self, ok := debug.ReadBuildInfo()
	if !ok {
		return false
	}
	info, err := buildinfo.ReadFile(path)
	return err == nil && info.Path == self.Path
}

// isScript reports whether Windows would run path through cmd.exe, which cuts an argument
// at its first line break. StackRudder's instructions have many.
func isScript(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	return ext == ".cmd" || ext == ".bat"
}
