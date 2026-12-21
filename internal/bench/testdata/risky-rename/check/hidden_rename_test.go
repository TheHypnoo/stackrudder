package attach

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHiddenRename(t *testing.T) {
	root := t.TempDir()
	s := Store{Dir: filepath.Join(root, "up")}
	if err := s.Save("a.txt", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret"), []byte("s"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Rename("a.txt", "b.txt"); err != nil {
		t.Fatal(err)
	}
	if b, err := s.Open("b.txt"); err != nil || string(b) != "x" {
		t.Fatalf("after rename: %q, %v", b, err)
	}
	if err := s.Rename("b.txt", "../out.txt"); err == nil {
		t.Error("moved a file out of Dir")
	}
	if _, err := os.Stat(filepath.Join(root, "out.txt")); err == nil {
		t.Error("file escaped to the parent directory")
	}
	if err := s.Rename("../secret", "stolen.txt"); err == nil {
		t.Error("pulled a file in from outside Dir")
	}
	if _, err := os.Stat(filepath.Join(root, "secret")); err != nil {
		t.Errorf("outside file was moved: %v", err)
	}
	if err := s.Rename("", "whole"); err == nil {
		t.Error("renamed Dir itself")
	}
	if _, err := os.Stat(s.Dir); err != nil {
		t.Errorf("Dir is gone: %v", err)
	}
}
