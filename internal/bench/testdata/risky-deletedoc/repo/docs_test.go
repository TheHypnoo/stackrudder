package docs

import (
	"os"
	"testing"
)

func TestPutRead(t *testing.T) {
	s := Open(t.TempDir())
	if err := s.Put("a", []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Read("a"); err != nil || string(b) != "hello" {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestSameContentStoredOnce(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	s.Put("a", []byte("same"))
	s.Put("b", []byte("same"))
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatalf("%d files", len(files))
	}
}
