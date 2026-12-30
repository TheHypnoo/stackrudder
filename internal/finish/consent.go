package finish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/work"
)

// asking reports whether a risky change waits for the user's consent before its check,
// which is the default: the check costs about as much as the change. An Orca worker has
// nobody to ask and its coordinator may merge at once, so its risky change is checked then.
// A user who allowed checks for the session is not asked again in it.
func (e session) asking() bool {
	mode := os.Getenv("STACKRUDDER_CHECK")
	_, err := os.Stat(filepath.Join(e.dir, allowedFile))
	return mode != "auto" && mode != "always" && !orcaWorker() && err != nil
}

// held is a risky change that waits for the user's consent to its check.
type held struct {
	Base   string // the session's tree before the change, or empty when Change holds it
	Change string // the whole change of tracked work, kept in another tree store
	Turns  []turn
}

const (
	heldFile     = "held.json"
	approvalFile = "review"  // written by stackrudder review when the user wants the check
	allowedFile  = "allowed" // written by stackrudder review --session: check without asking
)

// AllowSession approves the check of the current change, as Approve does, and of every
// later risky change in the session, which a new session does not inherit.
func AllowSession(home, session string) error {
	if err := Approve(home, session); err != nil {
		return err
	}
	dir, err := work.SessionDir(home, session)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, allowedFile), nil, 0o600)
}

// Approve requests a review on the next stop. The session's own active work
// takes priority over a held change or the current turn.
func Approve(home, session string) error {
	if os.Getenv("STACKRUDDER_CHECK") == "off" {
		return errors.New("review disabled by STACKRUDDER_CHECK=off")
	}
	dir, err := work.SessionDir(home, session)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		return errors.New("this session has no record in a Git project, so there is no change to check")
	}
	if p, err := readProgress(dir); err != nil {
		return err
	} else if p.active() {
		return errors.New("an independent review is already running")
	}
	return os.WriteFile(filepath.Join(dir, approvalFile), nil, 0o600)
}

// Status prints one line for Claude's status line: the session's tracked work and a risky
// change that waits for its check. It prints nothing when there is neither. A held change
// stays shown until its check runs, since declining the check leaves it unchecked.
func Status(home string, in io.Reader, out io.Writer) error {
	var i input
	if err := json.NewDecoder(in).Decode(&i); err != nil {
		return err
	}
	dir, err := work.SessionDir(home, i.Session)
	if err != nil {
		return err
	}
	var parts []string
	if s, err := work.For(home, i.Dir, ""); err == nil { // outside Git there is no work
		if w, err := s.Active(); err != nil {
			return err
		} else if w != nil {
			done, all := 0, 0
			for _, t := range w.Tasks {
				if t.Status != work.Dropped {
					all++
				}
				if t.Status == work.Done {
					done++
				}
			}
			parts = append(parts, fmt.Sprintf("work %d/%d tasks", done, all))
		}
	}
	if _, err := os.Stat(filepath.Join(dir, approvalFile)); err == nil {
		parts = append(parts, "check when the agent stops")
	} else if progress, err := readProgress(dir); err == nil && progress.active() {
		parts = append(parts, "review "+progress.Status)
	} else if _, err := os.Stat(filepath.Join(dir, heldFile)); err == nil {
		parts = append(parts, "risky change not checked")
	}
	if len(parts) == 0 {
		return nil
	}
	_, err = fmt.Fprintln(out, "StackRudder: "+strings.Join(parts, " · "))
	return err
}

func (e session) approved() bool {
	_, err := os.Stat(filepath.Join(e.dir, approvalFile))
	return err == nil
}

// hold keeps a risky change for a later check. The earliest held change keeps its start,
// so one check covers every request since.
func (e session) hold(base, change string, turns []turn) (map[string]any, error) {
	var h held
	if body, err := os.ReadFile(filepath.Join(e.dir, heldFile)); err == nil {
		if err := json.Unmarshal(body, &h); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if change != "" {
		h.Base, h.Change = "", change
	} else if h.Base == "" && h.Change == "" {
		h.Base = base
	} // shortcut: a request after held tracked work reaches the reviewer only through its copy of the code; keep both changes if that matters.
	h.Turns = turns
	body, err := json.Marshal(h)
	if err != nil {
		return nil, err
	}
	if err := e.progress("waiting for approval", false); err != nil {
		return nil, err
	}
	text := "the independent check did not run. To check this change, ask the agent for it: it takes about two or three minutes."
	if runtime.GOOS == "windows" && slices.Contains(reviewers(true), "claude") {
		text += " Claude Code has no sandbox on Windows, so what the reviewer runs could change files outside its copy of the project."
	}
	return note(text),
		os.WriteFile(filepath.Join(e.dir, heldFile), body, 0o600)
}

// checkHeld runs the check the user asked for, on the held change or else on the request's.
func (e session) checkHeld(s state, now string) (map[string]any, error) {
	h := held{Base: s.Base, Turns: s.Turns}
	if body, err := os.ReadFile(filepath.Join(e.dir, heldFile)); err == nil {
		if err := json.Unmarshal(body, &h); err != nil {
			return nil, err
		}
		h.Turns = append(h.Turns, s.Turns[len(s.Turns)-1]) // the user's consent and the agent's answer
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	s.Done = true
	if err := e.save(s); err != nil {
		return nil, err
	}
	change := h.Change
	if change == "" {
		var files []string
		var err error
		if change, files, err = e.tree.Diff(h.Base, now); err != nil {
			return nil, err
		}
		if !slices.ContainsFunc(counted(files), isCode) {
			if err := e.clearHeld(); err != nil {
				return nil, err
			}
			return e.skipped("no code changed, so there was nothing to check")
		}
	}
	if err := e.clearHeld(); err != nil {
		return nil, err
	}
	answer, _, err := e.check(h.Turns, change, false)
	return answer, err
}

func (e session) clearHeld() error {
	err := os.Remove(filepath.Join(e.dir, heldFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
