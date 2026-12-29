package finish

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"
)

// Signal zero probes existence without delivering a signal. A sandbox may
// forbid the probe even when the process is still alive.
func TestReviewStatusRestrictedProcess(t *testing.T) {
	proc, err := os.FindProcess(1)
	if err != nil {
		t.Skip(err)
	}
	defer proc.Release()
	if err := proc.Signal(syscall.Signal(0)); !errors.Is(err, syscall.EPERM) {
		t.Skip("no restricted process to probe")
	}
	if !(reviewProgress{PID: 1, At: time.Now()}).active() {
		t.Fatal("permission denial reported as interrupted review")
	}
}
