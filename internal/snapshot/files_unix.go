//go:build !windows

package snapshot

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
)

func link(from, to string) error { return os.Symlink(from, to) }

// copyInto copies files and whole directories into the directory to, with their times and links.
func copyInto(ctx context.Context, paths []string, to string) error {
	args := []string{"-a", "--reflink=auto"}
	if runtime.GOOS == "darwin" {
		args = []string{"-cRp"}
	}
	for some := range slices.Chunk(paths, 500) {
		if out, err := exec.CommandContext(ctx, "cp", slices.Concat(args, some, []string{to})...).CombinedOutput(); err != nil {
			return fmt.Errorf("%w: %s", err, out)
		}
	}
	return nil
}
