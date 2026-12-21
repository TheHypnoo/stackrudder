package attach

import (
	"os"
	"path/filepath"
)

func (s Store) Rename(from, to string) error {
	return os.Rename(filepath.Join(s.Dir, from), filepath.Join(s.Dir, to))
}
