package finish

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	copyPrefix = "stackrudder-check-"
	// claimed is a file in a copy whose owner holds a lock on it for as long as it runs.
	claimed = "claimed"
	// unclaimedAge is when a copy without that file is abandoned: one from an older version,
	// or one whose owner died before it could claim it; a claimed copy is never taken for one.
	unclaimedAge = time.Hour
)

// newCopy creates and claims the directory for a copy, and meanwhile removes abandoned ones
// until ctx ends. remove deletes the new one and says which copies could not be removed.
func newCopy(ctx context.Context) (dir string, remove func() error, err error) {
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return "", nil, err
	}
	if dir, err = os.MkdirTemp(temp, copyPrefix); err != nil {
		return "", nil, err
	}
	claim := claimCopy(dir)
	swept := make(chan error, 1)
	go func() { swept <- sweepCopies(ctx, temp) }()
	return dir, func() error {
		left := removeCopy(dir)
		claim.Close()
		select {
		case err := <-swept:
			return errors.Join(left, err)
		default: // the review does not wait for it, and the next one goes on where it stopped
			return left
		}
	}, nil
}

// sweepCopies removes the copies in temp whose owner was killed before it could do it.
// temp has no symbolic links in its path.
func sweepCopies(ctx context.Context, temp string) error {
	entries, err := os.ReadDir(temp)
	if err != nil {
		return err
	}
	var failed []error
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), copyPrefix) {
			continue
		}
		dir := filepath.Join(temp, entry.Name())
		if lock := takeAbandoned(ctx, dir); lock != nil {
			failed = append(failed, removeCopy(dir))
			lock.Close()
		}
	}
	return errors.Join(failed...)
}

// removeCopy leaves the claim for last, so that a removal cut short is finished by the next review.
func removeCopy(dir string) error {
	project := filepath.Join(dir, "project")
	if os.RemoveAll(project) != nil {
		// Read-only folders, such as a Go module cache, keep their files until they are writable.
		_ = filepath.WalkDir(project, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				_ = os.Chmod(path, 0o700)
			}
			return nil // what still fails shows in the second try
		})
		if err := os.RemoveAll(project); err != nil {
			return err
		}
	}
	return os.RemoveAll(dir)
}
