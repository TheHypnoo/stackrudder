package finish

import (
	"context"
	"errors"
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
	// or one whose owner died before it could claim it. It is far above checkLimit.
	unclaimedAge = time.Hour
)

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
	if err := os.RemoveAll(filepath.Join(dir, "project")); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}
