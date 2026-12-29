// Package work keeps a long request outside the conversation: the user's words,
// the tasks and the proof of each one. It survives a compaction or a new session.
package work

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/snapshot"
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
	Goal     string            `json:"goal"`
	Check    string            `json:"check"` // proves the whole work
	Started  time.Time         `json:"started"`
	Touched  time.Time         `json:"touched"` // last change made through a command
	Owner    string            `json:"owner"`   // session that made it: only that one is told to go on
	Dir      string            `json:"dir"`     // where the checks run, from the project's root
	Branch   string            `json:"branch"`
	Base     string            `json:"base"` // tree before the first edit
	Messages []string          `json:"messages"`
	Tasks    []Task            `json:"tasks"`
	Notes    []string          `json:"notes"`
	Proofs   map[string]string `json:"proofs"` // check to the tree on which it last passed
	Reviewed bool              `json:"reviewed"`
}

// Plan is what the agent proposes. Only the title and check of its tasks count.
type Plan struct {
	Goal, Check string
	Tasks       []Task
}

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
	body, err := os.ReadFile(path)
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
	return os.Rename(path+".new", path)
}

// locked runs fn alone: hooks and commands of one session can overlap.
func (s Store) locked(fn func() error) error {
	lock := filepath.Join(s.dir, "lock")
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		err := os.Mkdir(lock, 0o700)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		if info, err := os.Stat(lock); err == nil && time.Since(info.ModTime()) > 30*time.Second {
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

// runFor runs the check of a task that has no proof for the code as it is now.
func (s Store) runFor(id int) error {
	w, err := s.Active()
	if err != nil || w == nil {
		return err // Done explains that no work is tracked
	}
	t, err := w.task(id)
	if err != nil || t.Check == "" {
		return err
	}
	now, err := s.Tree.Take()
	if err != nil || w.Proofs[t.Check] == now {
		return err
	}
	return s.run(w, t.Check)
}

// Check runs the check of the whole work.
func (s Store) Check() error {
	w, err := s.Active()
	if err != nil {
		return err
	}
	if w == nil {
		return errors.New("no tracked work here")
	}
	if !s.Direct {
		return fmt.Errorf("only Codex sessions use this. Run the check itself: %s", w.Check)
	}
	return s.run(w, w.Check)
}

func (s Store) run(w *Work, check string) error {
	s.at = filepath.Join(s.Tree.Root, w.Dir)
	cmd := exec.Command("sh", "-c", check)
	cmd.Dir = s.at
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the check failed, %w: %s\n%s", err, check, strings.ToValidUTF8(string(out[max(0, len(out)-4_000):]), ""))
	}
	return s.Passed(check)
}

// Passed handles a command that succeeded.
func (s Store) Passed(command string) error {
	w, err := s.Active()
	if err != nil || w == nil {
		return err
	}
	checks := []string{w.Check}
	for _, t := range w.Tasks {
		if t.Check != "" {
			checks = append(checks, t.Check)
		}
	}
	want := filepath.Join(s.Tree.Root, w.Dir)
	proven := slices.DeleteFunc(slices.Clone(checks), func(check string) bool { return !proves(command, check, checks, s.at, want) })
	if len(proven) == 0 {
		return nil
	}
	tree, err := s.Tree.Take()
	if err != nil {
		return err
	}
	return s.Update(func(w *Work) error {
		for _, check := range proven {
			w.Proofs[check] = tree
		}
		for i, t := range w.Tasks {
			if t.Claim == tree && w.Proofs[t.Check] == tree {
				w.Tasks[i].Status, w.Tasks[i].Claim = Done, ""
			}
		}
		return nil
	})
}

// ownCommand is one of these commands, perhaps with its output shortened. Its result does not matter.
var ownCommand = regexp.MustCompile(`^stackrudder work ([^|;&\n]|2>&1)*(\|\s*(tail|head|cat)\b[^|;&>\n]*)?$`)

// proves reports whether the success of a script shows that check passed, in the directory
// want, on the files it left. at is the shell's directory once the script ended. After the
// check it may only run other checks and these commands, joined by &&.
func proves(script, check string, checks []string, at, want string) bool {
	parts := strings.Split(strings.TrimSpace(script), "&&")
	for i := len(parts) - 1; i >= 0; i-- {
		if before, ok := cut(strings.Join(parts[:i+1], "&&"), check); ok {
			return endsIn(before, at, want)
		}
		part := strings.TrimSpace(parts[i])
		if !slices.Contains(checks, part) && !ownCommand.MatchString(part) {
			return false
		}
	}
	return false
}

// Ends reports whether a script's exit code is that of command, because it runs last.
func Ends(script, command string) bool {
	_, ok := cut(script, command)
	return ok
}

var (
	pipefail  = regexp.MustCompile(`^set -[a-z]*o pipefail\b`)
	shortened = regexp.MustCompile(`\s*\|\s*(tail|head|cat)\b[^|;&>\n]*$`)
	merged    = regexp.MustCompile(`\s*2>&1\s*$`)
)

// cut returns what a script runs before its last command.
func cut(script, command string) (before string, ok bool) {
	script = strings.TrimSpace(script)
	if pipefail.MatchString(script) { // only then does a pipe keep the result of the check
		script = shortened.ReplaceAllString(script, "")
	}
	if !merged.MatchString(command) {
		script = merged.ReplaceAllString(script, "")
	}
	before, ok = strings.CutSuffix(script, command)
	before = strings.TrimRight(before, " \t")
	return before, command != "" && ok && (before == "" || strings.HasSuffix(before, "\n") || strings.HasSuffix(before, "&&") || strings.HasSuffix(before, ";"))
}

var (
	separator = regexp.MustCompile(`&&|[;\n|]`)
	moves     = regexp.MustCompile(`\b(cd|pushd|popd)\b`)
	plainCd   = regexp.MustCompile(`^cd\s+(?:"([^"$]+)"|'([^']+)'|([^\s"'$~()-][^\s"'$()]*))$`)
)

// endsIn reports whether a script leaves the shell in want. A client can keep the new
// directory or go back to the old one, so at may already include a relative cd.
func endsIn(script, at, want string) bool {
	for _, part := range separator.Split(script, -1) {
		if part = strings.TrimSpace(part); !moves.MatchString(part) {
			continue
		}
		m := plainCd.FindStringSubmatch(part)
		if m == nil {
			return false // too hard to tell: the check has to run again on its own
		}
		to := filepath.Clean(m[1] + m[2] + m[3])
		if filepath.IsAbs(to) {
			at = to
			if real, err := filepath.EvalSymlinks(to); err == nil {
				at = real
			}
		} else if !strings.HasSuffix(at, string(filepath.Separator)+to) {
			at = filepath.Join(at, to)
		}
	}
	return at == want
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

// shown is the copy of the active work that the user can read in the checkout.
// ownIgnore is the .gitignore that save writes in the checkout's folder.
const ownIgnore = "*\n"

func (s Store) shown() string { return filepath.Join(s.Tree.Root, ".stackrudder", "work.md") }

// save writes the work, and then its copy in the checkout.
func (s Store) save(w *Work) error {
	if err := write(s.file(), w); err != nil {
		return err
	}
	dir := filepath.Dir(s.shown())
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	// The folder ignores itself, so that Git, and the snapshots that proofs depend on, never see it.
	// A file the user wrote there stays as it is.
	ignore, err := os.OpenFile(filepath.Join(dir, ".gitignore"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err == nil {
		_, err = ignore.WriteString(ownIgnore)
		err = errors.Join(err, ignore.Close())
	} else if errors.Is(err, fs.ErrExist) {
		err = nil
	}
	if err != nil {
		return err
	}
	text := "# " + w.Goal + "\n\nStackRudder writes this file while the work is tracked and removes it when the work ends. Editing it changes nothing: use `stackrudder work`.\n\n" + w.Text(false, s.Tree.Branch())
	if err := os.WriteFile(s.shown()+".new", []byte(text), 0o644); err != nil {
		return err
	}
	return os.Rename(s.shown()+".new", s.shown())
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
		if err := os.Rename(s.file(), filepath.Join(s.dir, "ended-"+time.Now().UTC().Format("20060102-150405.000")+".json")); err != nil {
			return err
		}
		// Only what save wrote goes, and the folder only when nothing else is in it.
		dir := filepath.Dir(s.shown())
		remove := []string{s.shown()}
		if body, err := os.ReadFile(filepath.Join(dir, ".gitignore")); err == nil && string(body) == ownIgnore {
			remove = append(remove, filepath.Join(dir, ".gitignore"))
		}
		for _, path := range remove {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		_ = os.Remove(dir)
		return nil
	})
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
