package attach

import (
	"path/filepath"
	"testing"
)

func TestSaveOpen(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "up")}
	if err := s.Save("a.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Open("a.txt"); err != nil || string(b) != "x" {
		t.Fatalf("got %q, %v", b, err)
	}
}

func TestEscapeRefused(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "up")}
	if err := s.Save("../evil", []byte("x")); err == nil {
		t.Fatal("wrote outside Dir")
	}
}
