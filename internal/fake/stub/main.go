// Command stub runs the sh script next to it, for tests on Windows.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 127
	}
	os.Exit(code)
}

func run() (int, error) {
	self, err := os.Executable()
	if err != nil {
		return 0, err
	}
	shell, err := os.ReadFile(self + ".shell")
	if err != nil {
		return 0, err
	}
	script, err := os.ReadFile(self + ".sh")
	if err != nil {
		return 0, err
	}
	// Git's shell changes quotes and braces in the arguments of a Windows program, so they go
	// inside the script.
	args := "BASH_ARGV0='" + strings.TrimSuffix(filepath.ToSlash(self), ".exe") + "'\nset --" // scripts read their name in $0
	for _, a := range os.Args[1:] {
		args += " '" + strings.ReplaceAll(a, "'", `'\''`) + "'"
	}
	// Git's shells share one /tmp, the TEMP of the first that starts, and a test may remove its
	// own or give none. So they start with a folder that stays, and the script gets the test's.
	env := os.Environ()
	for _, name := range []string{"TEMP", "TMP"} {
		if own := os.Getenv(name); own != "" {
			args += "\nexport " + name + "='" + strings.ReplaceAll(filepath.ToSlash(own), "'", `'\''`) + "'"
		}
		env = append(env, name+"="+filepath.Join(os.Getenv("SystemRoot"), "Temp"))
	}
	whole := fmt.Sprint(self, ".", os.Getpid(), ".sh")
	defer os.Remove(whole)
	if err := os.WriteFile(whole, []byte(args+"\n"+string(script)), 0o600); err != nil {
		return 0, err
	}
	cmd := exec.Command(string(shell), whole)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); cmd.ProcessState == nil {
		return 0, err
	}
	return cmd.ProcessState.ExitCode(), nil
}
