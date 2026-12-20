//go:build unix

package finish

import (
	"os/exec"
	"syscall"
)

// ownGroup runs cmd in its own process group, so that a timeout also ends the commands it started.
func ownGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
