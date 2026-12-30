//go:build !darwin && !linux && !windows

package finish

import (
	"context"
	"os"
)

// Without a way to tell which copies are in use, none is claimed or taken.
func claimCopy(string) *os.File { return nil }

func takeAbandoned(context.Context, string) *os.File { return nil }
