package work

import (
	"os"
	"path/filepath"
	"testing"
)

// A .gitignore the user keeps in the checkout's folder survives the work.
func TestTrackingPreservesExistingIgnoreRules(t *testing.T) {
	s := project(t)
	path := filepath.Join(s.Tree.Root, ".stackrudder", ".gitignore")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const original = "private-notes.txt\n"
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(plan("go test", "Add refunds")); err != nil {
		t.Fatal(err)
	}
	if err := s.Archive("done"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != original {
		t.Fatalf("lost existing ignore rules %q: got %q, err %v", original, got, err)
	}
}
