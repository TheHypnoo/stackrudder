package snapshot

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// link makes a junction, the link to a directory that needs no permission.
func link(from, to string) error {
	cmd := exec.Command("cmd")
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: `cmd /d /s /c "mklink /J "` + to + `" "` + from + `""`}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("link %s: %w: %s", from, err, out)
	}
	return nil
}

var copyFileW = windows.NewLazySystemDLL("kernel32.dll").NewProc("CopyFileW")

// copyFile lets Windows copy, which keeps the times and shares the blocks on a drive that can.
func copyFile(from, to string) error {
	source, err := windows.UTF16PtrFromString(long(from))
	if err != nil {
		return err
	}
	target, err := windows.UTF16PtrFromString(long(to))
	if err != nil {
		return err
	}
	if ok, _, err := copyFileW.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(target)), 1); ok == 0 {
		return &os.PathError{Op: "copy", Path: from, Err: err}
	}
	return nil
}

// long lets an absolute path pass the 260 characters of older programs.
func long(path string) string {
	if filepath.IsAbs(path) && path[1] == ':' {
		return `\\?\` + path
	}
	return path
}

// copyInto copies files and whole directories into the directory to, with their times and links.
func copyInto(ctx context.Context, paths []string, to string) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	type pair struct{ from, to string }
	files := make(chan pair)
	var copying sync.WaitGroup
	for range 2 * runtime.NumCPU() {
		copying.Go(func() {
			for f := range files {
				if err := copyFile(f.from, f.to); err != nil && !errors.Is(err, fs.ErrNotExist) { // a build removed it meanwhile
					stop(err)
				}
			}
		})
	}
	for _, path := range paths {
		err := filepath.WalkDir(path, func(from string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			inside, err := filepath.Rel(filepath.Dir(path), from)
			if err != nil {
				return err
			}
			target := filepath.Join(to, inside)
			switch {
			case entry.IsDir():
				return os.Mkdir(target, 0o700)
			case !entry.Type().IsRegular():
				return copyLink(from, target)
			}
			select {
			case files <- pair{from, target}:
				return nil
			case <-ctx.Done():
				return context.Cause(ctx)
			}
		})
		if err != nil {
			stop(err)
			break
		}
	}
	close(files)
	copying.Wait()
	return context.Cause(ctx)
}

// copyLink repeats a link. Without the permission for one to a file, it copies the file.
func copyLink(from, to string) error {
	target, err := os.Readlink(from)
	if err != nil {
		return nil // a socket or another special file, which no test needs
	}
	info, err := os.Stat(from)
	if err != nil {
		return nil // it points nowhere
	}
	if info.IsDir() {
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(from), target)
		}
		return link(target, to)
	}
	if os.Symlink(target, to) == nil {
		return nil
	}
	real, err := filepath.EvalSymlinks(from)
	if err != nil {
		return err
	}
	return copyFile(real, to)
}
