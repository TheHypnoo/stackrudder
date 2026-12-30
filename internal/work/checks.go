package work

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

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

var drive = regexp.MustCompile(`^/[a-zA-Z](/|$)`)

// native turns a path as Git's shell writes it on Windows, /c/dir, into the system's.
func native(path string) string {
	if runtime.GOOS != "windows" || !drive.MatchString(path) {
		return path
	}
	return strings.ToUpper(path[1:2]) + ":/" + path[2:]
}

func (s Store) run(w *Work, check string) error {
	s.at = filepath.Join(s.Tree.Root, w.Dir)
	cmd := exec.Command("sh", "-c", check)
	if runtime.GOOS == "windows" { // Git's shell cannot start in Codex's sandbox, and only Codex sessions get here
		cmd = exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", check)
	}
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

// Ends matches a command at the end of a script. It does not prove it ran.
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
		to := filepath.Clean(native(m[1] + m[2] + m[3]))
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
