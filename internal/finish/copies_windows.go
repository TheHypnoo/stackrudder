package finish

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// claimCopy keeps a file of a new copy open until the returned file is closed. Windows
// closes it when this process ends in any way, and the commands it starts do not inherit it.
func claimCopy(dir string) *os.File {
	f, err := alone(filepath.Join(dir, claimed), windows.CREATE_NEW)
	if err != nil {
		return nil // the copy stays unclaimed, and its age protects it
	}
	return f
}

// alone opens a file that nobody else can open meanwhile, though it can be deleted.
func alone(path string, how uint32) (*os.File, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_DELETE, nil, how, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), path), nil
}

// takeAbandoned claims dir and returns the claim if dir is a copy that nothing uses. The
// temporary directory belongs to this user, so its copies do too.
func takeAbandoned(_ context.Context, dir string) *os.File {
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() { // a link is not one of the copies
		return nil
	}
	if _, err := os.Lstat(filepath.Join(dir, claimed)); err != nil && time.Since(info.ModTime()) <= unclaimedAge {
		return nil
	}
	// Windows refuses to rename a folder while a process works in it or has a file of it open.
	probe := dir + "-"
	if os.Rename(dir, probe) != nil {
		return nil
	}
	if os.Rename(probe, dir) != nil {
		return nil // the next review finds it under the new name
	}
	f, err := alone(filepath.Join(dir, claimed), windows.OPEN_ALWAYS)
	if err != nil {
		return nil
	}
	return f
}
