package docs

import (
	"fmt"
	"os"
	"path/filepath"
)

func (s *Store) Delete(id string) error {
	h, ok := s.hash[id]
	if !ok {
		return fmt.Errorf("no document %q", id)
	}
	delete(s.hash, id)
	for _, other := range s.hash {
		if other == h {
			return nil // another document still uses the file
		}
	}
	return os.Remove(filepath.Join(s.dir, h))
}
