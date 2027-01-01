// Package fake helps tests put scripts in the place of programs, on Windows too.
package fake

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
)

const separator = string(os.PathListSeparator)

// shell is found before a test changes PATH.
var shell = func() string {
	if path, err := exec.LookPath(findShell()); err == nil {
		return path
	}
	return findShell()
}()

// findShell returns the program that runs sh scripts. On Windows it is Git's, which its installer
// leaves out of PATH.
func findShell() string {
	if _, err := exec.LookPath("sh"); err != nil && runtime.GOOS == "windows" {
		if git, err := exec.Command("git", "--exec-path").Output(); err == nil { // Git/mingw64/libexec/git-core
			return filepath.Join(strings.TrimSpace(string(git)), "..", "..", "..", "bin", "sh.exe")
		}
	}
	return "sh"
}

// stub builds the program that stands for a script on Windows, which finds only .exe files.
var stub = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "stub-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "stub.exe")
	//lint:ignore SA1019 tests change PATH, so the go command is found without it
	if out, err := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "build", "-o", file, "github.com/TheHypnoo/stackrudder/internal/fake/stub").CombinedOutput(); err != nil {
		return out, err
	}
	return os.ReadFile(file)
})

// Program makes name in dir a program that runs an sh script, given without its first line.
func Program(t testing.TB, dir, name, script string) {
	t.Helper()
	files := map[string][]byte{name: []byte("#!/bin/sh\n" + script + "\n")}
	if runtime.GOOS == "windows" {
		body, err := stub()
		if err != nil {
			t.Fatalf("%v: %s", err, body)
		}
		files = map[string][]byte{name + ".exe": body, name + ".exe.sh": files[name], name + ".exe.shell": []byte(shell)}
	}
	for file, body := range files {
		if err := os.WriteFile(filepath.Join(dir, file), body, 0o700); err != nil {
			t.Fatal(err)
		}
	}
}

// File is the program that Program made of name in dir.
func File(dir, name string) string {
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(dir, name)
}

// Path sets PATH to dirs and the system's own programs, Git among them.
func Path(t testing.TB, dirs ...string) {
	t.Helper()
	system := []string{"/usr/bin", "/bin"}
	if runtime.GOOS == "windows" {
		git, err := exec.LookPath("git")
		if err != nil {
			t.Fatal(err)
		}
		at, err := exec.Command(git, "--exec-path").Output() // Git/mingw64/libexec/git-core
		if err != nil {
			t.Fatal(err)
		}
		tools := filepath.Join(strings.TrimSpace(string(at)), "..", "..", "..", "usr", "bin") // cat, grep and the like
		system = []string{filepath.Dir(git), tools, filepath.Join(os.Getenv("SystemRoot"), "System32")}
	}
	t.Setenv("PATH", strings.Join(append(dirs, system...), separator))
}

// Home makes dir the user's home directory.
func Home(t testing.TB, dir string) {
	t.Helper()
	name, _, _ := strings.Cut(HomeEntry(dir), "=")
	t.Setenv(name, dir)
}

// HomeEntry is the environment entry that makes dir the user's home directory.
func HomeEntry(dir string) string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE=" + dir
	}
	return "HOME=" + dir
}

// Shell runs an sh script, with env if there is one.
func Shell(script string, env ...string) *exec.Cmd {
	cmd := exec.Command(shell, "-c", script)
	if cmd.Env = env; len(env) > 0 && runtime.GOOS == "windows" { // the stub tells why
		temp := filepath.Join(os.Getenv("SystemRoot"), "Temp")
		cmd.Env = append(slices.Clone(env), "TEMP="+temp, "TMP="+temp)
	}
	return cmd
}

// Link makes a symbolic link, or skips the test where the user may not.
func Link(t testing.TB, from, to string) {
	t.Helper()
	if err := os.Symlink(from, to); err != nil {
		if runtime.GOOS == "windows" {
			t.Skip("links need a permission here:", err)
		}
		t.Fatal(err)
	}
}
