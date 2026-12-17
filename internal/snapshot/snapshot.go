// Package snapshot records a project's working tree without touching the user's Git directory.
package snapshot

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Repository reads the project at Root and keeps its own objects and index in store.
type Repository struct {
	Root  string
	store string
	env   []string
}

// Untracked secrets never enter a snapshot. Tracked ones stay as committed.
var secrets = []string{"**/.env*", "**/*.pem", "**/*.key", "**/secrets/**", "**/credentials*"}

// source code is never a secret because of its name: internal/secrets/store.go needs a review.
var source = regexp.MustCompile(`(?i)\.(go|rs|py|rb|php|java|kt|kts|scala|swift|cs|fs|c|cc|cpp|h|hpp|m|mm|js|jsx|mjs|cjs|ts|tsx|mts|cts|vue|svelte|ex|exs|erl|clj|dart|lua|r|sh|sql)$`)

// Root returns the top directory of the checkout that contains dir.
func Root(dir string) (string, error) {
	return Repository{Root: dir}.git("rev-parse", "--show-toplevel")
}

// Open fails outside a Git project.
func Open(dir, store string) (Repository, error) {
	r := Repository{Root: dir, store: store}
	root, err := r.git("rev-parse", "--show-toplevel")
	if err != nil {
		return r, err
	}
	objects, err := r.git("rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return r, err
	}
	r.Root = root
	r.env = []string{"GIT_OBJECT_DIRECTORY=" + filepath.Join(store, "objects"), "GIT_ALTERNATE_OBJECT_DIRECTORIES=" + objects}
	return r, os.MkdirAll(filepath.Join(store, "objects"), 0o700)
}

func (r Repository) git(args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", r.Root, "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(os.Environ(), r.env...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(string(out), "\n"), nil
}

// Take stores the working tree, new files included, and returns its tree.
func (r Repository) Take() (string, error) {
	index, err := Repository{Root: r.Root}.git("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	body, err := os.ReadFile(index) // a copy keeps the file times, so unchanged files are not read again
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	own, dirErr := os.MkdirTemp(r.store, "index-") // two sessions can do this at the same time
	if dirErr != nil {
		return "", dirErr
	}
	defer os.RemoveAll(own)
	if err == nil {
		if err := os.WriteFile(filepath.Join(own, "index"), body, 0o600); err != nil {
			return "", err
		}
	}
	r.env = append(slices.Clone(r.env), "GIT_INDEX_FILE="+filepath.Join(own, "index"))
	add, named := []string{"add", "-A", "--", "."}, []string{"ls-files", "-z", "-m", "-o", "--exclude-standard", "--"}
	for _, pattern := range secrets {
		add, named = append(add, ":(exclude,glob)"+pattern), append(named, ":(glob)"+pattern)
	}
	if _, err := r.git(add...); err != nil {
		return "", err
	}
	left, err := r.git(named...)
	if err != nil {
		return "", err
	}
	code := slices.DeleteFunc(names(left), func(path string) bool { return !source.MatchString(path) })
	if len(code) > 0 {
		if _, err := r.git(append([]string{"--literal-pathspecs", "add", "-A", "--"}, code...)...); err != nil {
			return "", err
		}
	}
	return r.git("write-tree")
}

func names(list string) []string {
	return strings.FieldsFunc(list, func(c rune) bool { return c == 0 })
}

// Diff returns the difference between two trees from Take.
func (r Repository) Diff(base, now string) (change string, files []string, err error) {
	if now == base {
		return "", nil, nil
	}
	list, err := r.git("diff", "--name-only", "-z", base, now)
	if err != nil {
		return "", nil, err
	}
	change, err = r.git("diff", "--no-ext-diff", "--no-textconv", base, now)
	return change, names(list), err
}

// CopyTo clones the project, installed dependencies included, without its Git directory:
// in a linked worktree that is a pointer to the user's real one.
func (r Repository) CopyTo(dir string) error {
	args := []string{"-a", "--reflink=auto"}
	if runtime.GOOS == "darwin" {
		args = []string{"-cRp"}
	}
	if out, err := exec.Command("cp", append(args, r.Root, dir)...).CombinedOutput(); err != nil {
		return fmt.Errorf("copy the project: %w: %s", err, out)
	}
	return os.RemoveAll(filepath.Join(dir, ".git"))
}

// Branch is empty when no branch is checked out.
func (r Repository) Branch() string {
	name, err := r.git("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return name
}
