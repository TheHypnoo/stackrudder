package attach

import (
	"errors"
	"io/fs"
	"os"
)

// ErrExists is returned when to names another attachment, which a rename must not replace.
var ErrExists = errors.New("attach: name in use")

func (s Store) Rename(from, to string) error {
	src, err := s.path(from)
	if err != nil {
		return err
	}
	dst, err := s.path(to)
	if err != nil {
		return err
	}
	old, err := os.Stat(src)
	if err != nil {
		return err
	}
	// The same file under another name is a change of case on a case-insensitive disk.
	// shortcut: a file created at dst between this check and the rename is replaced; use os.Link and os.Remove if uploads can race renames.
	if taken, err := os.Lstat(dst); err == nil && !os.SameFile(old, taken) {
		return ErrExists
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Rename(src, dst)
}
