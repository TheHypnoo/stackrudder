// Package work keeps a long request outside the conversation: the user's words,
// the tasks and the proof of each one. It survives a compaction or a new session.
package work

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

const (
	Open    = "open"
	Done    = "done"
	Dropped = "dropped"
)

type Task struct {
	ID     int    `json:"id"`
	Title  string `json:"title"`
	Check  string `json:"check"` // command that proves it, empty when no command can
	Status string `json:"status"`
	Note   string `json:"note,omitempty"`
	Claim  string `json:"claim,omitempty"` // tree on which the agent called it done, until its check passes there
}

type Work struct {
	Goal        string            `json:"goal"`
	Check       string            `json:"check"` // proves the whole work
	Started     time.Time         `json:"started"`
	Touched     time.Time         `json:"touched"` // last change made through a command
	Owner       string            `json:"owner"`   // session that made it: only that one is told to go on
	Dir         string            `json:"dir"`     // where the checks run, from the project's root
	Branch      string            `json:"branch"`
	Base        string            `json:"base"` // tree before the first edit
	Messages    []string          `json:"messages"`
	Tasks       []Task            `json:"tasks"`
	Notes       []string          `json:"notes"`
	Proofs      map[string]string `json:"proofs"` // check to the tree on which it last passed
	Reviewed    bool              `json:"reviewed"`
	PreviewHash string            `json:"preview_hash,omitempty"` // only replace an unchanged checkout copy
}

// Plan is what the agent proposes. Only the title and check of its tasks count.
type Plan struct {
	Goal, Check string
	Tasks       []Task
}

type heard struct {
	At   time.Time
	Text string
}

func (s Store) said() ([]heard, error) {
	var all []heard
	_, err := read(s.heard, &all)
	return all, err
}

// Machine reports whether a prompt came from the client rather than the user: a background
// task that finished or a subagent that handed its work back.
func Machine(text string) bool {
	text = strings.TrimSpace(text)
	return strings.HasPrefix(text, "<task-notification>") || strings.HasPrefix(text, "<agent-message ")
}

// Hear keeps what the user says: in the work that this session owns, and the latest
// messages for a work that it starts or takes over later.
func (s Store) Hear(text string) error {
	if text = strings.TrimSpace(text); text == "" || Machine(text) {
		return nil
	}
	return s.locked(func() error {
		w, err := s.Active()
		if err != nil {
			return err
		}
		if w != nil && w.Owner == s.session {
			w.Messages = append(w.Messages, text)
			if err := s.save(w); err != nil {
				return err
			}
		}
		recent, err := s.said()
		if err != nil {
			return err
		}
		recent = append(recent, heard{time.Now(), text})
		if len(recent) > 11 { // the first request, which usually says what the work is, and the latest ten
			recent = append(recent[:1], recent[len(recent)-10:]...)
		}
		return write(s.heard, recent)
	})
}

// Start records the plan. The request comes from what the user typed, not from the agent.
func (s Store) Start(p Plan) error {
	if strings.TrimSpace(p.Goal) == "" || len(p.Tasks) == 0 {
		return errors.New("a goal and at least one task are required")
	}
	if err := validCheck(p.Check); err != nil {
		return fmt.Errorf("check of the whole work: %w", err)
	}
	if p.Check == "" {
		return errors.New("the whole work needs a check, such as the command that runs the test suite")
	}
	dir, err := filepath.Rel(s.Tree.Root, s.at)
	if err != nil {
		return err
	}
	w := Work{Goal: p.Goal, Check: strings.TrimSpace(p.Check), Started: time.Now(), Touched: time.Now(), Owner: s.session, Dir: dir, Branch: s.Tree.Branch(), Proofs: map[string]string{}}
	for _, t := range p.Tasks {
		if err := w.add(t.Title, t.Check); err != nil {
			return err
		}
	}
	if w.Base, err = s.Tree.Take(); err != nil {
		return err
	}
	return s.locked(func() error {
		if old, err := s.Active(); err != nil {
			return err
		} else if old != nil {
			return fmt.Errorf("work is already tracked here: %s\nContinue it, or end it with: stackrudder work abandon REASON", old.Goal)
		}
		said, err := s.said()
		if err != nil {
			return err
		}
		for _, h := range said {
			w.Messages = append(w.Messages, h.Text)
		}
		return s.save(&w)
	})
}

func (w *Work) add(title, check string) error {
	if strings.TrimSpace(title) == "" {
		return errors.New("a task needs a title")
	}
	if err := validCheck(check); err != nil {
		return fmt.Errorf("task %q: %w", title, err)
	}
	w.Tasks = append(w.Tasks, Task{ID: len(w.Tasks) + 1, Title: title, Check: strings.TrimSpace(check), Status: Open})
	w.Reviewed = false
	return nil
}

// validCheck refuses commands whose exit code can hide a failure.
func validCheck(check string) error {
	if strings.ContainsAny(check, "|;\n") {
		return errors.New("write the check as one plain command, without pipes, ; or line breaks, so that its result counts")
	}
	return nil
}

func (w *Work) task(id int) (*Task, error) {
	if id < 1 || id > len(w.Tasks) {
		return nil, fmt.Errorf("there is no task %d", id)
	}
	return &w.Tasks[id-1], nil
}

func (s Store) Add(title, check string) error {
	return s.change(func(w *Work) error { return w.add(title, check) })
}

func (s Store) Note(text string) error {
	return s.change(func(w *Work) error {
		w.Notes = append(w.Notes, text)
		return nil
	})
}

func (s Store) Drop(id int, reason string) error {
	return s.change(func(w *Work) error {
		t, err := w.task(id)
		if err != nil {
			return err
		}
		t.Status, t.Note = Dropped, reason
		return nil
	})
}

// Done closes a task only if its check passed on the code as it is now. Without that
// proof it returns what is missing and closes the task when the proof arrives: in
// "check && stackrudder work done 1" the result is known only after both have run.
func (s Store) Done(id int, note string) (missing string, err error) {
	if s.Direct {
		if err := s.runFor(id); err != nil {
			return "", err
		}
	}
	now, err := s.Tree.Take()
	if err != nil {
		return "", err
	}
	err = s.change(func(w *Work) error {
		t, err := w.task(id)
		if err != nil {
			return err
		}
		if t.Check == "" && strings.TrimSpace(note) == "" {
			return errors.New("this task has no check: say how you verified it")
		}
		t.Note = note
		if t.Check != "" && w.Proofs[t.Check] != now {
			t.Status, t.Claim = Open, now
			missing = fmt.Sprintf("Task %d is marked and closes as soon as its check passes on this code; do not repeat this command. If the check just ran in this same command, it is closed when the command ends. Otherwise run exactly this in %s, without a pipe, which hides the result: %s", id, filepath.Join(s.Tree.Root, w.Dir), t.Check)
			return nil
		}
		t.Status, t.Claim = Done, ""
		return nil
	})
	return missing, err
}

// whole is how the agent runs the check of the whole work.
func (s Store) whole(w *Work) string {
	if s.Direct {
		return "stackrudder work check"
	}
	return w.Check
}

// Sound says whether the code is known to work, so that a session that takes the work over
// does not mistake an older failure for its own.
func (s Store) Sound(w *Work) (string, error) {
	now, err := s.Tree.Take()
	if err != nil {
		return "", err
	}
	if w.Proofs[w.Check] == now {
		return "The check of the whole work passed on exactly this code.", nil
	}
	return fmt.Sprintf("The check of the whole work has not passed on the current code. In a new session, run `%s` before the next change, to know what already fails.", s.whole(w)), nil
}

// Remaining lists what is missing before the work is complete.
func (s Store) Remaining(w *Work) ([]string, error) {
	var missing []string
	for _, t := range w.Tasks {
		if t.Status == Open {
			missing = append(missing, fmt.Sprintf("task %d, %s", t.ID, t.Title))
		}
	}
	if len(missing) > 0 {
		return missing, nil
	}
	now, err := s.Tree.Take()
	if err != nil {
		return nil, err
	}
	if w.Proofs[w.Check] != now {
		missing = append(missing, "the check of the whole work on the final code: "+s.whole(w))
	}
	return missing, nil
}

// Text describes the work. brief bounds it for the start of a session.
func (w *Work) Text(brief bool, branch string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Goal: %s\nStarted: %s on branch %s\n", w.Goal, w.Started.Format("2006-01-02 15:04"), w.Branch)
	if branch != w.Branch {
		fmt.Fprintf(&b, "Warning: the current branch is %s\n", branch)
	}
	b.WriteString("\nThe user's messages, in order. A later one changes an earlier one:\n")
	for i, m := range w.Messages {
		if brief && i > 0 && i < len(w.Messages)-5 {
			if i == 1 {
				fmt.Fprintf(&b, "[%d messages left out; read them with: stackrudder work show]\n", len(w.Messages)-6)
			}
			continue
		}
		size := 800
		if i == 0 {
			size = 3_000
		}
		if brief && len(m) > size {
			m = strings.ToValidUTF8(m[:size], "") + " [cut; read it with: stackrudder work show]"
		}
		fmt.Fprintf(&b, "%d. %s\n", i+1, m)
	}
	b.WriteString("\nTasks:\n")
	for _, t := range w.Tasks {
		proof := "no check"
		if t.Check != "" {
			proof = "check: " + t.Check
		}
		fmt.Fprintf(&b, "%d. [%s] %s (%s)", t.ID, t.Status, t.Title, proof)
		if t.Note != "" {
			fmt.Fprintf(&b, " - %s", t.Note)
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "Whole work: %s\n", w.Check)
	if w.Dir != "." {
		fmt.Fprintf(&b, "The checks run in: %s\n", w.Dir)
	}
	notes := w.Notes
	if brief && len(notes) > 10 {
		notes = notes[len(notes)-10:]
	}
	if len(notes) > 0 {
		fmt.Fprintf(&b, "\nNotes:\n- %s\n", strings.Join(notes, "\n- "))
	}
	return b.String()
}
