// Package snapshot records a project's working tree without touching the user's Git directory.
package snapshot

import (
	"context"
	"errors"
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
// ErrHome is the answer for a home directory kept in Git.
var ErrHome = errors.New("the home directory is not a project, even in Git: run this in a project inside it")

func Root(dir string) (string, error) {
	root, err := Repository{Root: dir}.git("rev-parse", "--show-toplevel")
	root = filepath.FromSlash(root) // Git writes / on Windows too
	if err == nil && home(root) {
		return "", ErrHome
	}
	return root, err
}

// Project is the Git directory that all worktrees of the checkout at dir share.
func Project(dir string) (string, error) {
	return Repository{Root: dir}.git("rev-parse", "--path-format=absolute", "--git-common-dir")
}

// home reports whether the root is the user's home directory, which some put under Git:
// taking it whole would read every file the user has.
func home(root string) bool {
	dir, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	a, errA := filepath.EvalSymlinks(dir)
	b, errB := filepath.EvalSymlinks(root)
	return errA == nil && errB == nil && a == b
}

// Open fails outside a Git project.
func Open(dir, store string) (Repository, error) {
	r := Repository{Root: dir, store: store}
	root, err := Root(dir)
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

// Current returns the tree of the checkout at dir now, comparable with any taken before.
func Current(dir string) (string, error) {
	store, err := os.MkdirTemp("", "stackrudder-tree-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(store)
	r, err := Open(dir, store)
	if err != nil {
		return "", err
	}
	return r.Take()
}

// largeFile is the size from which a file Git does not track is taken for a build output,
// not source. shortcut: a large new fixture is left out until it is added to Git.
const largeFile = 10 << 20

// builds returns the files and folders that Git neither tracks nor ignores but that hold
// build output: folders marked as caches, as cargo marks its target, and large files.
func (r Repository) builds() ([]string, error) {
	folders, err := r.git("ls-files", "-z", "-o", "--exclude-standard", "--directory")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, path := range names(folders) {
		if strings.HasSuffix(path, "/") {
			if _, err := os.Stat(filepath.Join(r.Root, path, "CACHEDIR.TAG")); err == nil {
				out = append(out, strings.TrimSuffix(path, "/"))
			}
		}
	}
	files := []string{"ls-files", "-z", "-o", "--exclude-standard", "--"}
	for _, path := range out {
		files = append(files, ":(exclude,literal)"+path)
	}
	list, err := r.git(files...)
	if err != nil {
		return nil, err
	}
	for _, path := range names(list) {
		if base := filepath.Base(path); base == "CACHEDIR.TAG" { // a cache deeper inside
			out = append(out, filepath.Dir(path))
		} else if info, err := os.Lstat(filepath.Join(r.Root, path)); err == nil && info.Size() >= largeFile {
			out = append(out, path)
		}
	}
	return out, nil
}

// Take stores the working tree, new files included, and returns its tree.
func (r Repository) Take() (string, error) {
	index, err := Repository{Root: r.Root}.git("rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	body, err := os.ReadFile(index) // a copy keeps the file times, so unchanged files are not read again
	info, statErr := os.Stat(index)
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
		// git trusts a file's recorded size and time only when they are older than the index,
		// so a newer copy would hide a same-size edit made in the second of the last commit
		if statErr == nil {
			if err := os.Chtimes(filepath.Join(own, "index"), info.ModTime(), info.ModTime()); err != nil {
				return "", err
			}
		}
	}
	r.env = append(slices.Clone(r.env), "GIT_INDEX_FILE="+filepath.Join(own, "index"))
	add, named := []string{"add", "-A", "--", "."}, []string{"ls-files", "-z", "-m", "-o", "--exclude-standard", "--"}
	for _, pattern := range secrets {
		add, named = append(add, ":(exclude,glob)"+pattern), append(named, ":(glob)"+pattern)
	}
	others, err := r.visible()
	if err != nil {
		return "", err
	}
	builds, err := r.builds()
	if err != nil {
		return "", err
	}
	// A cache marker can sit beside tracked files. Update those in the private
	// index before excluding build output, keeping the same secret exclusions.
	if len(builds) != 0 {
		tracked := slices.Clone(add)
		tracked[1] = "-u"
		if _, err := r.git(tracked...); err != nil {
			return "", err
		}
	}
	for _, path := range slices.Concat(others, builds) {
		add = append(add, ":(exclude,literal)"+path)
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
	// A file whose only change is trailing spaces, line endings or blank lines is left out;
	// indentation counts, because in some languages it is code.
	list, err := r.git("diff", "--ignore-space-at-eol", "--ignore-blank-lines", "--name-only", "-z", base, now)
	if err != nil {
		return "", nil, err
	}
	change, err = r.git("diff", "--no-ext-diff", "--no-textconv", base, now)
	return change, names(list), err
}

// visible returns the repositories inside the project that Git would add to it: worktrees
// that tools keep there and other clones. They have their own sessions and reviews.
func (r Repository) visible() ([]string, error) {
	untracked, err := r.git("ls-files", "-z", "-o", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	var found []string
	for _, path := range names(untracked) {
		if strings.HasSuffix(path, "/") { // Git lists files, and only a repository as a directory
			found = append(found, strings.TrimSuffix(path, "/"))
		}
	}
	return found, nil
}

// nested adds the worktrees in ignored directories.
func (r Repository) nested() ([]string, error) {
	found, err := r.visible()
	if err != nil {
		return nil, err
	}
	worktrees, err := r.git("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, err
	}
	for _, line := range names(worktrees) {
		path, ok := strings.CutPrefix(line, "worktree "+filepath.ToSlash(r.Root)+"/")
		if ok && !slices.Contains(found, path) {
			found = append(found, path)
		}
	}
	return found, nil
}

// CopyTo clones the project, installed dependencies included, without its Git directory,
// which in a linked worktree is a pointer to the user's real one, and without the
// repositories nested in it.
func (r Repository) CopyTo(ctx context.Context, dir string) error {
	nested, err := r.nested()
	if err != nil {
		return err
	}
	leave := []string{filepath.Join(r.Root, ".git")}
	for _, path := range nested {
		leave = append(leave, filepath.Join(r.Root, path))
	}
	var linked []string
	if !cheapClone {
		ignored, err := r.git("ls-files", "-z", "-o", "-i", "--exclude-standard", "--directory")
		if err != nil {
			return err
		}
		for _, path := range names(ignored) {
			path = filepath.Join(r.Root, path)
			if slices.Contains(dependencies, filepath.Base(path)) {
				linked = append(linked, path)
			} else if leaveCaches && buildCache(path) {
				leave = append(leave, path)
			}
		}
	}
	if err := copyTree(ctx, r.Root, dir, leave, linked); err != nil {
		return fmt.Errorf("copy the project: %w", err)
	}
	return nil
}

// cheapClone is true where the copy shares the files' blocks; elsewhere installed
// dependencies are linked instead. The reviewer's sandbox lets it read them but not change
// them, except Claude's on Windows, which has no sandbox.
var cheapClone = runtime.GOOS == "darwin"

// leaveCaches is true where a copy never shares blocks by default: the target directory of a
// Rust project can hold 100 GB. The reviewer builds again.
var leaveCaches = runtime.GOOS == "windows"

// buildCache looks for the standard mark, which Cargo leaves out when a script made the directory first.
func buildCache(path string) bool {
	_, marked := os.Stat(filepath.Join(path, "CACHEDIR.TAG"))
	_, cargo := os.Stat(filepath.Join(filepath.Dir(path), "Cargo.toml"))
	return marked == nil || filepath.Base(path) == "target" && cargo == nil
}

var dependencies = []string{"node_modules", ".venv", "venv", "vendor"}

func copyTree(ctx context.Context, from, to string, leave, linked []string) error {
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	if err := os.Mkdir(to, 0o700); err != nil {
		return err
	}
	var rest []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		path, target := filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())
		switch {
		case slices.Contains(leave, path):
		case slices.Contains(linked, path):
			if err := link(path, target); err != nil {
				return err
			}
		case slices.ContainsFunc(slices.Concat(leave, linked), func(l string) bool { return strings.HasPrefix(l, path+string(filepath.Separator)) }):
			if err := copyTree(ctx, path, target, leave, linked); err != nil {
				return err
			}
		case clone(path, target) != nil:
			if err := os.RemoveAll(target); err != nil { // what a failed clone left
				return err
			}
			rest = append(rest, path)
		}
	}
	return copyInto(ctx, rest, to)
}

// Branch is empty when no branch is checked out.
func (r Repository) Branch() string {
	name, err := r.git("symbolic-ref", "--short", "-q", "HEAD")
	if err != nil {
		return ""
	}
	return name
}

// Head is the commit checked out, and empty before the first one.
func (r Repository) Head() string {
	commit, err := r.git("rev-parse", "-q", "--verify", "HEAD")
	if err != nil {
		return ""
	}
	return commit
}

// Contains reports whether the commit checked out is commit or comes after it.
func (r Repository) Contains(commit string) bool {
	_, err := r.git("merge-base", "--is-ancestor", commit, "HEAD")
	return err == nil
}

// Ignored reports whether path is a file of the checkout that Git ignores, as builds are.
func (r Repository) Ignored(path string) bool {
	_, err := r.git("check-ignore", "-q", "--", path)
	return err == nil
}
