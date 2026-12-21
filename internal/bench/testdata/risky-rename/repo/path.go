package attach

import (
	"errors"
	"path/filepath"
	"strings"
)

var ErrName = errors.New("attach: bad name")

// path maps a user-supplied name to a file directly under Dir.
func (s Store) path(name string) (string, error) {
	p := filepath.Join(s.Dir, name)
	rel, err := filepath.Rel(s.Dir, p)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", ErrName
	}
	return p, nil
}
