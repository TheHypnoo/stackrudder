package work

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/system"
)

// Only clean up the ignore file marked for this work. A plain wildcard may
// belong to the user or an earlier version, so leave it alone.
func (w *Work) ignoreRules() string {
	return "# StackRudder work " + w.Started.UTC().Format(time.RFC3339Nano) + "\n*\n"
}

// shown is the copy of the active work that the user can read in the checkout.
func (s Store) shown() string { return filepath.Join(s.Tree.Root, ".stackrudder", "work.md") }

func unchanged(path, digest string) bool {
	if digest == "" {
		return false
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	body, err := os.ReadFile(path)
	return err == nil && fmt.Sprintf("%x", sha256.Sum256(body)) == digest
}

// Only create ignore rules in a directory we made. In an existing checkout
// the user's rules must already hide work.md; never change them.
func (s Store) preparePreview(w *Work) []byte {
	path := s.shown()
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		// Don't bring back a tracked directory the user deleted.
		if files, err := exec.Command("git", "-C", s.Tree.Root, "ls-files", "--", ".stackrudder").Output(); err != nil || len(files) != 0 {
			return nil
		}
		if os.Mkdir(dir, 0o700) != nil {
			return nil
		}
		ignore, err := os.OpenFile(filepath.Join(dir, ".gitignore"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return nil
		}
		_, err = ignore.WriteString(w.ignoreRules())
		if errors.Join(err, ignore.Close()) != nil {
			return nil
		}
	case err != nil || !info.IsDir():
		return nil
	}
	if exec.Command("git", "-C", s.Tree.Root, "check-ignore", "-q", "--", ".stackrudder/work.md").Run() != nil {
		return nil
	}
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) && !unchanged(path, w.PreviewHash) {
		return nil
	}
	body := []byte("# " + w.Goal + "\n\nStackRudder writes this file while the work is tracked and removes it when the work ends. Editing it changes nothing: use `stackrudder work`.\n\n" + w.Text(false, s.Tree.Branch()))
	w.PreviewHash = fmt.Sprintf("%x", sha256.Sum256(body))
	return body
}

func (s Store) publishPreview(body []byte) error {
	f, err := os.CreateTemp(filepath.Dir(s.shown()), ".work-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(body)
	if err := errors.Join(err, f.Close()); err != nil {
		return err
	}
	return system.Rename(f.Name(), s.shown())
}

func (s Store) removePreview(w *Work) error {
	path := s.shown()
	dir := filepath.Dir(path)
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return nil
	}
	if unchanged(path, w.PreviewHash) {
		if err := os.Remove(path); err != nil {
			return err
		}
	} else if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		return nil // leave the user's file and its ignore rules together
	}
	ignore := filepath.Join(dir, ".gitignore")
	if body, err := os.ReadFile(ignore); err == nil && string(body) == w.ignoreRules() {
		if err := os.Remove(ignore); err != nil {
			return err
		}
		_ = os.Remove(dir) // only if empty
	}
	return nil
}
