package finish

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Record is one line of checks.jsonl, next to the session states.
type Record struct {
	Partial   bool       `json:"partial,omitempty"` // does not satisfy the final merge check
	Session   string     `json:"session"`
	Outcome   string     `json:"outcome"` // pass, unverified, defect, unproven or error; fixed, not fixed or unverified for a fix tried against the defect's test
	Reason    string     `json:"reason,omitempty"`
	Notes     []string   `json:"notes,omitempty"`
	Decisions []string   `json:"decisions,omitempty"` // design problems for the user to decide on
	CostUSD   float64    `json:"cost_usd"`
	Tokens    int        `json:"tokens,omitempty"`    // instead of a cost, from Codex, which bills by plan or by its own prices
	Reviewers []Reviewed `json:"reviewers,omitempty"` // each one, missing in records written before it was added
	Root      string     `json:"root,omitempty"`
	Tree      string     `json:"tree,omitempty"` // the files that were checked, as a Git tree
	Changed   bool       `json:"-"`              // the checkout differs from Tree now, for readers that compare them
	Seconds   float64    `json:"seconds"`
	Model     string     `json:"model,omitempty"` // the reviewer's model and effort
	File      string     `json:"file,omitempty"`  // the proof test of a defect
	Command   string     `json:"command,omitempty"`
	At        time.Time  `json:"at,omitzero"` // missing in records written before it was added
}

// Reviewed is what one reviewer of a check found and used.
type Reviewed struct {
	Client  string  `json:"client"`
	Model   string  `json:"model,omitempty"`
	Outcome string  `json:"outcome"` // pass, defect, unproven, unverified or error
	CostUSD float64 `json:"cost_usd"`
	Tokens  int     `json:"tokens,omitempty"`
	Seconds float64 `json:"seconds"`
}

// Last returns the newest record, or an empty one when nothing was checked.
func Last(home string) (Record, error) {
	var r Record
	body, err := os.ReadFile(filepath.Join(home, "checks", "checks.jsonl"))
	if errors.Is(err, fs.ErrNotExist) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	lines := strings.Split(strings.TrimSpace(string(body)), "\n")
	return r, json.Unmarshal([]byte(lines[len(lines)-1]), &r)
}

func appendRecord(path string, r Record) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(json.NewEncoder(f).Encode(r), f.Close())
}

// Prune removes the state of sessions idle for STACKRUDDER_SESSION_DAYS, a week by default.
func Prune(home string) error {
	days := 7
	if n, err := strconv.Atoi(os.Getenv("STACKRUDDER_SESSION_DAYS")); err == nil && n > 0 {
		days = n
	}
	states, err := filepath.Glob(filepath.Join(home, "checks", "*", "state.json"))
	if err != nil {
		return err
	}
	for _, path := range states {
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue // another session removed it
		}
		if err != nil {
			return err
		}
		if time.Since(info.ModTime()) > time.Duration(days)*24*time.Hour {
			if err := os.RemoveAll(filepath.Dir(path)); err != nil {
				return err
			}
		}
	}
	return pruneLeft(home, time.Duration(days)*24*time.Hour)
}

// pruneLeft removes the folders of sessions that never got a request once they are as old
// as a session's state may be, and the index folders that a killed snapshot left.
func pruneLeft(home string, age time.Duration) error {
	sessions, err := filepath.Glob(filepath.Join(home, "checks", "*"))
	if err != nil {
		return err
	}
	indexes, err := filepath.Glob(filepath.Join(home, "*", "*", "index-*"))
	if err != nil {
		return err
	}
	for _, path := range slices.Concat(sessions, indexes) {
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() {
			continue // checks.jsonl, or removed meanwhile
		}
		if _, err := os.Stat(filepath.Join(path, "state.json")); err == nil {
			continue // Prune judges a session by its state
		}
		limit := age
		if strings.HasPrefix(filepath.Base(path), "index-") {
			limit = time.Hour // a snapshot takes seconds
		}
		if time.Since(info.ModTime()) > limit {
			if err := os.RemoveAll(path); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e session) load() (state, error) {
	var s state
	body, err := os.ReadFile(filepath.Join(e.dir, "state.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	return s, json.Unmarshal(body, &s)
}

func (e session) save(s state) error {
	body, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(e.dir, "state.json"), body, 0o600)
}
