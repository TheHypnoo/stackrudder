package docs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Delete removes the document, and its file unless another document has the same content.
// The file goes first, so that a failure leaves the document for another try.
func (s *Store) Delete(id string) error {
	h, ok := s.hash[id]
	if !ok {
		return fmt.Errorf("no document %q", id)
	}
	shared := false
	for other, oh := range s.hash {
		shared = shared || other != id && oh == h
	}
	if !shared {
		if err := os.Remove(filepath.Join(s.dir, h)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	delete(s.hash, id)
	return nil
}
