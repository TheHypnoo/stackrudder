package finish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

const progressFile = "review-status.json"

type reviewProgress struct {
	Status string
	At     time.Time
	PID    int // hook process; one hook can run several reviewers
}

// Publish whole updates, even when two reviewer processes start together.
func (e session) progress(status string, active bool) error {
	p := reviewProgress{Status: status, At: time.Now()}
	if active {
		p.PID = os.Getpid()
	}
	f, err := os.CreateTemp(e.dir, ".review-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err := errors.Join(json.NewEncoder(f).Encode(p), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(e.dir, progressFile))
}

func (p reviewProgress) active() bool {
	if p.PID <= 0 || time.Since(p.At) > 2*workerLimit+time.Minute {
		return false
	}
	process, err := os.FindProcess(p.PID)
	if err != nil {
		return false
	}
	defer process.Release()
	return processExists(process.Signal(syscall.Signal(0)))
}

// Signal zero can find a process even when the caller may not signal it.
func processExists(err error) bool {
	return err == nil || errors.Is(err, syscall.EPERM)
}

func readProgress(dir string) (reviewProgress, error) {
	var p reviewProgress
	data, err := os.ReadFile(filepath.Join(dir, progressFile))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(data, &p)
	return p, err
}

// ReviewStatus reports only this session. Reading it never grants consent.
func ReviewStatus(home, id string) (string, error) {
	dir, err := work.SessionDir(home, id)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(dir, approvalFile)); err == nil {
		return "requested: waiting for the agent to stop", nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	p, err := readProgress(dir)
	if err != nil {
		return "", err
	}
	if p.PID != 0 && !p.active() {
		return "interrupted: the review process stopped without a result", nil
	}
	if p.Status != "" {
		return fmt.Sprintf("%s (%s)", p.Status, p.At.Format(time.RFC3339)), nil
	}
	if _, err := os.Stat(filepath.Join(dir, heldFile)); err == nil {
		return "waiting for approval", nil
	}
	return "none: no review status recorded for this session", nil
}

func (e session) skipped(reason string) (map[string]any, error) {
	if err := e.progress("skipped: "+reason, false); err != nil {
		return nil, err
	}
	return report(note("review skipped: " + reason)), nil
}
