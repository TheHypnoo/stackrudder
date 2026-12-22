package store

import (
	"errors"
	"path/filepath"
	"testing"

	"example.com/app/notes"
)

func TestPutReopenDelete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put(notes.Note{ID: "1", Title: "milk"}); err != nil {
		t.Fatal(err)
	}
	if s, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if n, ok := s.Get("1"); !ok || n.Title != "milk" {
		t.Fatal(n, ok)
	}
	if err := s.Delete("1"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("1"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
