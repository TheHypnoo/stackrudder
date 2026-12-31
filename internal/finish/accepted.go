package finish

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/snapshot"
)

// Accepted is a problem of a project that the user knows and decided to leave.
type Accepted struct {
	Project string // the Git directory that every worktree of the project shares
	What    string
	At      time.Time
}

// maxAccepted bounds what each review reads; the oldest ones are left out.
const maxAccepted = 50

func (a Accepted) file(home string) string {
	sum := sha256.Sum256([]byte(a.Project + "\n" + a.What))
	return filepath.Join(home, "accepted", hex.EncodeToString(sum[:8])+".json") // one file each, so that two sessions can add
}

// Accept keeps a problem that the user decided to leave in the project at dir.
func Accept(home, dir, what string) error {
	a := Accepted{What: strings.Join(strings.Fields(what), " "), At: time.Now()}
	if a.What == "" || len(a.What) > 1000 {
		return errors.New("describe the problem and why it stays, in at most 1000 characters")
	}
	var err error
	if a.Project, err = snapshot.Project(dir); err != nil {
		return err
	}
	body, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(home, "accepted"), 0o700); err != nil {
		return err
	}
	return os.WriteFile(a.file(home), body, 0o600)
}

// AllAccepted lists what the user accepted in the project at dir, oldest first.
func AllAccepted(home, dir string) ([]Accepted, error) {
	project, err := snapshot.Project(dir)
	if err != nil {
		return nil, err
	}
	files, err := filepath.Glob(filepath.Join(home, "accepted", "*.json"))
	if err != nil {
		return nil, err
	}
	var all []Accepted
	for _, file := range files {
		body, err := os.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue // another session forgot it
		}
		if err != nil {
			return nil, err
		}
		var a Accepted
		if err := json.Unmarshal(body, &a); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		if a.Project == project {
			all = append(all, a)
		}
	}
	slices.SortFunc(all, func(a, b Accepted) int { return a.At.Compare(b.At) })
	return all, nil
}

// Forget removes the number'th of AllAccepted, so that reviews raise it again.
func Forget(home, dir string, number int) (Accepted, error) {
	all, err := AllAccepted(home, dir)
	if err != nil {
		return Accepted{}, err
	}
	if number < 1 || number > len(all) {
		return Accepted{}, fmt.Errorf("there is no number %d", number)
	}
	a := all[number-1]
	return a, os.Remove(a.file(home))
}

// known tells the reviewer what the user already decided to leave.
func known(home, dir string) (string, error) {
	all, err := AllAccepted(home, dir)
	if err != nil || len(all) == 0 {
		return "", err
	}
	text := "\nThe user knows the problems below and decided to leave them. Do not raise them again as a defect, a note or a decision, unless this change makes one worse or adds it in another place. They say nothing about other problems.\n<accepted>\n"
	for _, a := range all[max(len(all)-maxAccepted, 0):] {
		text += "- " + a.What + "\n"
	}
	return text + "</accepted>\n", nil
}
