package work

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

// A .gitignore the user keeps in the checkout's folder survives the work.
func TestAUserIgnoreFileSurvivesTheWork(t *testing.T) {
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

func TestExistingWildcardIgnoreIsNotOurs(t *testing.T) {
	s := project(t)
	path := filepath.Join(s.Tree.Root, ".stackrudder", ".gitignore")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(plan("go test", "Add refunds")); err != nil {
		t.Fatal(err)
	}
	if err := s.Archive("done"); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != "*\n" {
		t.Fatalf("lost user wildcard: %q, %v", got, err)
	}
}

func TestPreviewWithExistingIgnoreKeepsGitClean(t *testing.T) {
	s := project(t)
	dir := filepath.Join(s.Tree.Root, ".stackrudder")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("private-notes.txt\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	status := func() string {
		t.Helper()
		out, err := exec.Command("git", "-C", s.Tree.Root, "status", "--porcelain", "-uall").Output()
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	before := status()
	if err := s.Start(plan("go test", "Add refunds")); err != nil {
		t.Fatal(err)
	}
	w, err := s.Active()
	if err != nil || w == nil {
		t.Fatal("work not saved", err)
	}
	if got := status(); got != before {
		t.Errorf("status: %q, want %q", got, before)
	}
	if tree, err := s.Tree.Take(); err != nil || tree != w.Base {
		t.Errorf("preview changed the snapshot: %s %v", tree, err)
	}
}

func TestPreviewProtectsUserFiles(t *testing.T) {
	for _, name := range []string{"work.md", "work.md.new", "edited preview", "linked folder"} {
		t.Run(name, func(t *testing.T) {
			s := project(t)
			dir := filepath.Join(s.Tree.Root, ".stackrudder")
			path := filepath.Join(dir, name)
			if name == "linked folder" {
				target := t.TempDir()
				fake.Link(t, target, dir)
				path = filepath.Join(target, "work.md")
			} else if name == "edited preview" {
				path = s.shown()
			} else if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			write := func() {
				t.Helper()
				if err := os.WriteFile(path, []byte("user notes"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			check := func() {
				t.Helper()
				if got, err := os.ReadFile(path); err != nil || string(got) != "user notes" {
					t.Errorf("lost %s: %q %v", path, got, err)
				}
			}
			if name != "edited preview" {
				write()
			}
			if err := s.Start(plan("go test", "Add refunds")); err != nil {
				t.Fatal(err)
			}
			if name == "edited preview" {
				write()
			}
			if err := s.Note("a new decision"); err != nil {
				t.Fatal(err)
			}
			check()
			if err := s.Archive("done"); err != nil {
				t.Fatal(err)
			}
			check()
		})
	}
}
