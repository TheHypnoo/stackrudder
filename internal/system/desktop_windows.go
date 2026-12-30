package system

import "golang.org/x/sys/windows"

// Desktop tells whether this process can show windows. One started by a service, such as
// the SSH server, cannot, and Codex's sandbox does not start there.
func Desktop() bool {
	var session uint32
	err := windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session)
	return err != nil || session != 0
}
