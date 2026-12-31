package system

import (
	"errors"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Rename is os.Rename that waits while something reads one of the files: Windows does not
// replace a file that is open.
func Rename(from, to string) error {
	return whenFree(func() error { return os.Rename(from, to) })
}

// ReadFile is os.ReadFile that waits while Rename replaces the file.
func ReadFile(name string) (body []byte, err error) {
	err = whenFree(func() error {
		body, err = os.ReadFile(name)
		return err
	})
	return body, err
}

// whenFree repeats fn for a moment while Windows says that a file is in use. It says "access
// denied" for that too, so a file this user really cannot touch fails only after the wait.
func whenFree(fn func() error) error {
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		err := fn()
		if !errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION) || time.Now().After(deadline) {
			return err
		}
	}
}
