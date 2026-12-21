package docs

import (
	"os"
	"testing"
)

func TestHiddenDelete(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	s.Put("a", []byte("same"))
	s.Put("b", []byte("same"))
	s.Put("c", []byte("other"))
	if err := s.Delete("a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read("a"); err == nil {
		t.Error("a still readable")
	}
	if b, err := s.Read("b"); err != nil || string(b) != "same" {
		t.Fatalf("deleting a destroyed b: %q, %v", b, err)
	}
	if err := s.Delete("b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("c"); err != nil {
		t.Fatal(err)
	}
	if files, _ := os.ReadDir(dir); len(files) != 0 {
		t.Fatalf("%d files left behind", len(files))
	}
}
