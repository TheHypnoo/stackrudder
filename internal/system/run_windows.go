// Package system holds what differs between operating systems for more than one package.
package system

import (
	"errors"
	"os/exec"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Run is cmd.Run for a process that must not outlive this one, however this one is stopped.
// With all, the same goes for the processes it starts, and a cancelled context ends them too.
// started runs once the process does.
func Run(cmd *exec.Cmd, all bool, started func()) error {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(job) // closing the last handle ends what is left, as when this process dies
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{}
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if !all {
		limits.BasicLimitInformation.LimitFlags |= windows.JOB_OBJECT_LIMIT_SILENT_BREAKAWAY_OK
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		return err
	}
	if all {
		cmd.Cancel = func() error { return errors.Join(windows.TerminateJobObject(job, 1), cmd.Process.Kill()) }
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := join(job, cmd.Process.Pid); err != nil {
		// It may have ended already. Otherwise nothing would stop it later.
		_ = cmd.Process.Kill()
		if failed := cmd.Wait(); failed != nil {
			return errors.Join(err, failed)
		}
		return nil
	}
	started()
	return cmd.Wait()
}

func join(job windows.Handle, pid int) error {
	process, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(process)
	return windows.AssignProcessToJobObject(job, process)
}
