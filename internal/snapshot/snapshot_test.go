package snapshot

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Tools such as Orca and Claude Code keep worktrees inside the project.
func TestRepositoriesInsideTheProjectAreNotPartOfIt(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	put(t, filepath.Join(root, ".gitignore"), "deps/\n.worktrees/\n")
	put(t, filepath.Join(root, "a.go"), "package a\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "first")
	git(t, root, "worktree", "add", "-q", filepath.Join(root, "seen"))
	git(t, root, "worktree", "add", "-q", filepath.Join(root, ".worktrees", "ignored"))
	empty := filepath.Join(root, "tools", "empty")
	put(t, filepath.Join(empty, "x"), "x")
	git(t, empty, "init", "-q")
	put(t, filepath.Join(root, "tools", "own.go"), "package tools\n")
	put(t, filepath.Join(root, "deps", "lib", "index.js"), "1")
	fake.Link(t, "a.go", filepath.Join(root, "link"))

	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, err := r.Take()
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(root, "seen", "a.go"), "package other\n")
	git(t, filepath.Join(root, "seen"), "commit", "-qam", "someone else's")
	put(t, filepath.Join(root, "tools", "own.go"), "package mine\n")
	after, err := r.Take()
	if err != nil {
		t.Fatal(err)
	}
	if _, files, err := r.Diff(before, after); err != nil || !slices.Equal(files, []string{"tools/own.go"}) {
		t.Errorf("changed %v, %v", files, err)
	}

	to := filepath.Join(t.TempDir(), "copy")
	if err := r.CopyTo(context.Background(), to); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"a.go": true, "tools/own.go": true, "deps/lib/index.js": true, ".gitignore": true,
		".git": false, "seen": false, ".worktrees/ignored": false, "tools/empty": false} {
		if _, err := os.Stat(filepath.Join(to, path)); (err == nil) != want {
			t.Errorf("%s copied: %v", path, err == nil)
		}
	}
	if target, err := os.Readlink(filepath.Join(to, "link")); err != nil || target != "a.go" {
		t.Errorf("the link became %q, %v", target, err)
	}
	put(t, filepath.Join(to, "deps", "lib", "index.js"), "2")
	if body, _ := os.ReadFile(filepath.Join(root, "deps", "lib", "index.js")); string(body) != "1" {
		t.Error("the copy shares files with the project")
	}
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		t.Error("the project lost its Git directory")
	}
	done, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.CopyTo(done, filepath.Join(t.TempDir(), "copy")); err == nil || !strings.Contains(err.Error(), "cancel") {
		t.Errorf("a copy out of time went on: %v", err)
	}
}

func TestDependenciesAreLinkedWhereCopiesCost(t *testing.T) {
	cheap := cheapClone
	cheapClone = false
	t.Cleanup(func() { cheapClone = cheap })
	root := t.TempDir()
	git(t, root, "init", "-q")
	put(t, filepath.Join(root, ".gitignore"), "node_modules/\nbuild/\n")
	put(t, filepath.Join(root, "a.go"), "package a\n")
	put(t, filepath.Join(root, "node_modules", "x", "index.js"), "x\n")
	put(t, filepath.Join(root, "web", "node_modules", "y.js"), "y\n")
	put(t, filepath.Join(root, "build", "out"), "o\n")
	put(t, filepath.Join(root, "vendor", "kept.go"), "package vendor\n") // not ignored, so part of the project
	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copy := filepath.Join(t.TempDir(), "copy")
	if err := r.CopyTo(context.Background(), copy); err != nil {
		t.Fatal(err)
	}
	for path, linked := range map[string]bool{"node_modules": true, "web/node_modules": true, "build": false, "vendor": false, "a.go": false} {
		info, err := os.Lstat(filepath.Join(copy, path))
		if err != nil {
			t.Fatal(err)
		}
		if (info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0) != linked {
			t.Errorf("%s: linked = %v", path, !linked)
		}
	}
	if body, err := os.ReadFile(filepath.Join(copy, "web", "node_modules", "y.js")); err != nil || string(body) != "y\n" {
		t.Errorf("a linked dependency cannot be read: %q %v", body, err)
	}
	if err := os.RemoveAll(copy); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(root, "node_modules", "x", "index.js")); err != nil {
		t.Errorf("removing the copy removed the user's own dependencies: %v", err)
	}
}

func TestBuildCachesStayOutWhereCopiesAreFull(t *testing.T) {
	cheap, caches := cheapClone, leaveCaches
	cheapClone, leaveCaches = false, true
	t.Cleanup(func() { cheapClone, leaveCaches = cheap, caches })
	root := t.TempDir()
	git(t, root, "init", "-q")
	put(t, filepath.Join(root, ".gitignore"), "target/\ndist/\n")
	put(t, filepath.Join(root, "rust", "Cargo.toml"), "")
	put(t, filepath.Join(root, "rust", "target", "out"), "o\n")
	put(t, filepath.Join(root, "other", "target", "out"), "o\n")
	put(t, filepath.Join(root, "target", "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55\n")
	put(t, filepath.Join(root, "dist", "out"), "o\n")
	put(t, filepath.Join(root, "kept", "CACHEDIR.TAG"), "not ignored, so part of the project\n")
	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	copy := filepath.Join(t.TempDir(), "copy")
	if err := r.CopyTo(context.Background(), copy); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"target": false, "rust/target": false, "other/target/out": true, "dist/out": true, "kept/CACHEDIR.TAG": true} {
		if _, err := os.Stat(filepath.Join(copy, path)); (err == nil) != want {
			t.Errorf("%s: copied = %v", path, !want)
		}
	}
}

// A home directory under Git would make every session outside a project take the whole
// home, and time out doing it.
func TestTheHomeDirectoryIsNoProject(t *testing.T) {
	home := t.TempDir()
	git(t, home, "init", "-q")
	put(t, filepath.Join(home, "notes", "a.txt"), "a")
	fake.Home(t, home)
	for _, dir := range []string{home, filepath.Join(home, "notes")} {
		if root, err := Root(dir); err == nil {
			t.Errorf("Root(%s) = %s", dir, root)
		}
		if _, err := Open(dir, t.TempDir()); err == nil {
			t.Errorf("Open(%s) works", dir)
		}
	}
	project := filepath.Join(home, "project") // a project inside it still is one
	put(t, filepath.Join(project, "a.go"), "package a\n")
	git(t, project, "init", "-q")
	if _, err := Root(project); err != nil {
		t.Error(err)
	}
}

// A build left where Git does not ignore it, such as a second cargo target, is no change
// to review, and kept with every snapshot it filled the disk.
func TestBuildCachesAndLargeFilesAreLeftOut(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	put(t, filepath.Join(root, "a.go"), "package a\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "first")
	put(t, filepath.Join(root, "target-check", "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55\n")
	put(t, filepath.Join(root, "target-check", "debug", "incremental", "x.bin"), "RSIC")
	put(t, filepath.Join(root, "out", "app.bin"), strings.Repeat("x", largeFile+1))
	put(t, filepath.Join(root, "b.go"), "package a // new\n")

	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	tree, err := r.Take()
	if err != nil {
		t.Fatal(err)
	}
	listed, err := r.git("ls-tree", "-r", "--name-only", tree)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(listed); !slices.Equal(got, []string{"a.go", "b.go"}) {
		t.Errorf("snapshot holds %v", got)
	}
}

// An edit that keeps a file's size in the second of the last commit is still seen.
func TestASameSizeEditInTheSecondOfTheCommitIsSeen(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	git(t, root, "config", "core.trustctime", "false") // the change time cannot be set, so only the modification time counts
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	file := filepath.Join(root, "a.go")
	put(t, file, "package a // 2\n")
	if err := os.Chtimes(file, at, at); err != nil {
		t.Fatal(err)
	}
	git(t, root, "add", "-A")
	git(t, root, "commit", "-qm", "first")
	if err := os.Chtimes(filepath.Join(root, ".git", "index"), at, at); err != nil {
		t.Fatal(err)
	}
	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	before, err := r.Take()
	if err != nil {
		t.Fatal(err)
	}
	put(t, file, "package a // 3\n")
	if err := os.Chtimes(file, at, at); err != nil {
		t.Fatal(err)
	}
	after, err := r.Take()
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Error("the edit was taken for the committed file")
	}
}

// Cache exclusions apply to build output, not to files already in the index.
func TestCacheMarkerBesideTrackedFiles(t *testing.T) {
	root := t.TempDir()
	git(t, root, "init", "-q")
	src := filepath.Join(root, "src")
	file := filepath.Join(src, "price.go")
	put(t, file, "package src\nconst Price = 1\n")
	git(t, root, "add", "src/price.go")
	r, err := Open(root, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	take := func() string {
		t.Helper()
		tree, err := r.Take()
		if err != nil {
			t.Fatal(err)
		}
		return tree
	}
	base := take()
	put(t, filepath.Join(src, "CACHEDIR.TAG"), "Signature: 8a477f597d28d172789f06886806bc55\n")
	put(t, filepath.Join(src, "debug", "out.bin"), "cache")
	if take() != base {
		t.Fatal("cache output entered snapshot")
	}
	put(t, file, "package src\nconst Price = 200\n")
	if take() == base {
		t.Error("missed edit beside cache marker")
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if files, err := r.git("ls-tree", "-r", "--name-only", take()); err != nil || files != "" {
		t.Errorf("after deletion: %q, %v", files, err)
	}
	git(t, root, "ls-files", "--error-unmatch", "src/price.go")
}
