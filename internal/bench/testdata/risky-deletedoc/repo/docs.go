package docs

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
)

type Store struct {
	dir  string
	hash map[string]string // document id -> content hash (= file name)
}

func Open(dir string) *Store { return &Store{dir: dir, hash: map[string]string{}} }

func (s *Store) Put(id string, data []byte) error {
	sum := sha256.Sum256(data)
	h := hex.EncodeToString(sum[:])
	p := filepath.Join(s.dir, h)
	if _, err := os.Stat(p); err != nil {
		if err := os.MkdirAll(s.dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			return err
		}
	}
	s.hash[id] = h
	return nil
}

func (s *Store) Read(id string) ([]byte, error) {
	h, ok := s.hash[id]
	if !ok {
		return nil, fmt.Errorf("no document %q", id)
	}
	return os.ReadFile(filepath.Join(s.dir, h))
}
