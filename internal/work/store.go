package work

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/system"
)

// Store holds the work of one checkout, as one session sees it.
type Store struct {
	dir     string
	at      string // the session's current directory
	session string
	heard   string // what the user said in this session, removed with the session's state
	Tree    snapshot.Repository

	// Direct means that "done" and "check" run the check themselves. Codex does not tell
	// its hooks whether a command failed, and runs these commands inside its sandbox.
	// Claude Code runs them outside of it, so there the agent runs the check as any other
	// command, with the user's permission rules, and the hook reports the result.
	Direct bool
}

// Client is the variable in which the launcher names the client of a session.
const Client = "STACKRUDDER_CLIENT"

var sessionID = regexp.MustCompile(`^[\w-]{1,100}$`)

// SessionDir is where the state of one session lives until Prune removes it.
func SessionDir(home, session string) (string, error) {
	if !sessionID.MatchString(session) {
		return "", errors.New("invalid session id")
	}
	return filepath.Join(home, "checks", session), nil
}

// For finds the store of the checkout that contains dir. session is empty when a person runs the command.
func For(home, dir, session string) (Store, error) {
	s := Store{session: session, Direct: os.Getenv(Client) == "codex"}
	if session != "" {
		own, err := SessionDir(home, session)
		if err != nil {
			return s, err
		}
		if err := os.MkdirAll(own, 0o700); err != nil {
			return s, err
		}
		s.heard = filepath.Join(own, "heard.json")
	}
	root, err := snapshot.Root(dir)
	if err != nil {
		return s, fmt.Errorf("tracked work needs a Git project: %w", err)
	}
	if s.at, err = filepath.EvalSymlinks(dir); err != nil {
		return s, err
	}
	sum := sha256.Sum256([]byte(root))
	s.dir = filepath.Join(home, "work", fmt.Sprintf("%s-%x", filepath.Base(root), sum[:6]))
	s.Tree, err = snapshot.Open(root, filepath.Join(s.dir, "trees"))
	return s, err
}

func (s Store) file() string { return filepath.Join(s.dir, "work.json") }

// Active returns nil when no work is tracked here.
func (s Store) Active() (*Work, error) {
	var w Work
	if ok, err := read(s.file(), &w); err != nil || !ok {
		return nil, err
	}
	return &w, nil
}

func read(path string, into any) (bool, error) {
	body, err := system.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal(body, into); err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}
	return true, nil
}

// write replaces the file in one step, so a reader never sees half of it.
func write(path string, v any) error {
	body, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(path+".new", body, 0o600); err != nil {
		return err
	}
	return system.Rename(path+".new", path)
}

// locked runs fn alone: hooks and commands of one session can overlap. Both limits fit in the
// 30 seconds of a hook, so that a slow machine or a dead process loses no message.
func (s Store) locked(fn func() error) error {
	lock := filepath.Join(s.dir, "lock")
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			break
		}
		// Windows denies the new one for a moment after the old one is removed.
		if !errors.Is(err, fs.ErrExist) && !(runtime.GOOS == "windows" && errors.Is(err, fs.ErrPermission)) {
			return err
		}
		if info, err := os.Stat(lock); err == nil && time.Since(info.ModTime()) > 15*time.Second {
			_ = os.Remove(lock) // left by a process that died; Mkdir still decides who goes next
		}
		if time.Now().After(deadline) {
			return errors.New("the tracked work is busy")
		}
	}
	return errors.Join(fn(), os.Remove(lock))
}

// Update changes the active work. fn must not take long.
func (s Store) Update(fn func(w *Work) error) error {
	return s.locked(func() error {
		w, err := s.Active()
		if err != nil {
			return err
		}
		if w == nil {
			return errors.New("no tracked work here; see: stackrudder work start")
		}
		if err := fn(w); err != nil {
			return err
		}
		return s.save(w)
	})
}

// change is an Update made by a session's command, which makes that session the owner.
func (s Store) change(fn func(w *Work) error) error {
	return s.Update(func(w *Work) error {
		if s.session != "" && w.Owner != s.session {
			said, err := s.said()
			if err != nil {
				return err
			}
			for _, h := range said {
				if h.At.After(w.Started) {
					w.Messages = append(w.Messages, h.Text)
				}
			}
			w.Owner = s.session
		}
		w.Touched = time.Now()
		return fn(w)
	})
}

// The private record is authoritative. A checkout need not have room for a preview.
func (s Store) save(w *Work) error {
	preview := s.preparePreview(w)
	if err := write(s.file(), w); err != nil {
		return err
	}
	if preview == nil {
		return nil
	}
	return s.publishPreview(preview)
}

// Archive ends the work and keeps its record.
func (s Store) Archive(outcome string) error {
	return s.locked(func() error {
		w, err := s.Active()
		if err != nil {
			return err
		}
		if w == nil {
			return errors.New("no tracked work here")
		}
		w.Notes = append(w.Notes, outcome)
		if err := write(s.file(), w); err != nil {
			return err
		}
		if err := system.Rename(s.file(), filepath.Join(s.dir, "ended-"+time.Now().UTC().Format("20060102-150405.000")+".json")); err != nil {
			return err
		}
		return s.removePreview(w)
	})
}

// Days is the variable that sets how long ended work is kept, as a backup of what the agent's
// memory holds.
const Days = "STACKRUDDER_WORK_DAYS"

// Prune removes ended work older than Days, 30 by default, and the folder of a project that
// is left with nothing, trees included. A wrong value is reported after pruning with the default.
func Prune(home string) error {
	days, bad := 30, error(nil)
	if v := os.Getenv(Days); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			bad = fmt.Errorf("%s=%q is not a whole number of days; ended work is kept 30", Days, v)
		} else {
			days = n
		}
	}
	dirs, err := filepath.Glob(filepath.Join(home, "work", "*"))
	if err != nil {
		return err
	}
	for _, dir := range dirs {
		ended, err := filepath.Glob(filepath.Join(dir, "ended-*.json"))
		if err != nil {
			return err
		}
		kept := 0
		for _, path := range ended {
			info, err := os.Stat(path)
			switch {
			case errors.Is(err, fs.ErrNotExist): // another session removed it
			case err != nil:
				return err
			case time.Since(info.ModTime()) <= time.Duration(days)*24*time.Hour:
				kept++
			default:
				if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
					return err
				}
			}
		}
		if kept > 0 {
			continue
		}
		s := Store{dir: dir}
		if err := s.locked(func() error {
			if _, err := os.Stat(s.file()); !errors.Is(err, fs.ErrNotExist) {
				return err // active work, or a folder that cannot be read
			}
			return os.RemoveAll(dir)
		}); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return bad
}
