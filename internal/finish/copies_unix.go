//go:build darwin || linux

package finish

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// claimCopy locks a new copy until the returned file is closed. The system drops the lock
// when this process ends in any way, and the commands it starts do not inherit it.
func claimCopy(dir string) *os.File {
	f, err := os.Open(dir)
	if err != nil {
		return nil // the copy stays unclaimed, and its age protects it
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil || os.WriteFile(filepath.Join(dir, claimed), nil, 0o600) != nil {
		f.Close()
		return nil
	}
	return f
}

// takeAbandoned locks dir and returns the lock if dir is a copy of this user that nothing uses.
func takeAbandoned(ctx context.Context, dir string) *os.File {
	f, err := os.OpenFile(dir, syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil
	}
	if info, err := f.Stat(); err == nil && syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		stat, ok := info.Sys().(*syscall.Stat_t)
		_, unclaimed := os.Lstat(filepath.Join(dir, claimed))
		if ok && int(stat.Uid) == os.Getuid() && (unclaimed == nil || time.Since(info.ModTime()) > unclaimedAge) && !inUse(ctx, dir) {
			return f
		}
	}
	f.Close()
	return nil
}

// inUse reports whether another process of this user works in dir or has a file of it open. The
// reviewer outlives a killed owner, and its commands run in process groups of their own.
// When the open files cannot be listed, dir counts as used. A command that moved elsewhere
// and holds nothing open in dir is not seen.
func inUse(ctx context.Context, dir string) bool {
	var open []string
	self := strconv.Itoa(os.Getpid()) // it holds the lock on dir
	if runtime.GOOS == "linux" {
		for _, pattern := range []string{"cwd", "exe", "fd/*"} {
			links, _ := filepath.Glob("/proc/[0-9]*/" + pattern) // the pattern is valid
			for _, link := range links {
				if strings.HasPrefix(link, "/proc/"+self+"/") {
					continue
				}
				if path, err := os.Readlink(link); err == nil { // else it ended or is another user's
					open = append(open, path)
				}
			}
		}
	} else {
		// It exits with 1 over any file it cannot read, so only its output counts.
		out, _ := exec.CommandContext(ctx, "/usr/sbin/lsof", "-w", "-n", "-P", "-u", strconv.Itoa(os.Getuid()), "-p", "^"+self, "-Fn").Output()
		if ctx.Err() != nil {
			return true
		}
		for line := range strings.Lines(string(out)) {
			if path, ok := strings.CutPrefix(strings.TrimSuffix(line, "\n"), "n"); ok {
				open = append(open, path)
			}
		}
	}
	for _, path := range open {
		if path == dir || strings.HasPrefix(path, dir+"/") {
			return true
		}
	}
	return len(open) == 0
}
