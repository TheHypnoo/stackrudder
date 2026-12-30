//go:build !windows

package system

import (
	"os"
	"syscall"
	"testing"
)

func TestSignalZeroProbe(t *testing.T) {
	for _, tc := range []struct {
		err   error
		alive bool
	}{
		{nil, true},
		{syscall.EPERM, true},
		{os.NewSyscallError("kill", syscall.EPERM), true},
		{syscall.ESRCH, false},
		{os.ErrProcessDone, false},
	} {
		if got := exists(tc.err); got != tc.alive {
			t.Errorf("signal zero: %v, got alive=%t, want %t", tc.err, got, tc.alive)
		}
	}
}
