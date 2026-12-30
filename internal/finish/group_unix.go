//go:build unix

package finish

import (
	"os/exec"
	"syscall"
)

// runGroup is cmd.Run in a process group of its own, so that a timeout also ends the commands it
// started. started runs once the program does.
func runGroup(cmd *exec.Cmd, started func()) error {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if err := cmd.Start(); err != nil {
		return err
	}
	started()
	return cmd.Wait()
}

// named is the program itself: a link to it was already followed.
func named(binary string) string { return binary }
