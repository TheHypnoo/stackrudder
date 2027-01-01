package finish

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/snapshot"
)

// check runs the reviewer and turns its verdict into the hook's answer.
// whole is the change of tracked work at its end.
func (e session) check(turns []turn, change string, whole bool) (answer map[string]any, blocked bool, err error) {
	change = fit(change, maxChange)
	if err := e.progress("preparing", true); err != nil {
		return nil, false, err
	}
	e.known, _ = known(filepath.Dir(e.logs), e.tree.Root) // without it a review only repeats what the user knows
	started := time.Now()
	v, each, err := e.reviewAll(turns, change, whole)
	defer func() { answer, err = v.withLeft(answer, err) }()
	record := e.record(v, each, started, err)
	if err := e.receipt(&record); err != nil {
		return nil, false, err
	}
	x := extras{decisions: v.decisions}
	for _, n := range v.Notes[:min(len(v.Notes), 4)] { // the reviewer's three and a decision that became one
		x.notes = append(x.notes, sentences(n, 500))
	}
	found := x.text()
	switch record.Outcome {
	case "pass":
		passed := note(fmt.Sprintf("an independent check found no defect (%.0f s, %s): %s", record.Seconds, record.Model, limit(v.Reason, 600)) + found)
		if found == "" && whole { // finishWork reports the verdict after archiving
			return passed, false, nil
		}
		passed[extrasKey] = x
		return report(passed), false, nil
	case "defect":
		body, err := json.Marshal(proof{Partial: e.partial != "", File: v.File, Test: v.test, Command: v.Command, Tree: record.Tree, Head: e.tree.Head(), Branch: e.tree.Branch(), NotStarted: neverStarted.MatchString(v.output)})
		if err == nil {
			err = os.WriteFile(filepath.Join(e.dir, proofFile), body, 0o600)
		}
		if err != nil {
			return nil, false, err
		}
		reason := v.handoff()
		if found != "" {
			reason += "\n" + found + "\n\n" + x.ask()
		}
		return map[string]any{"decision": "block", "reason": reason, "systemMessage": "StackRudder: an independent check sent the change back with a failing test: " + v.Reason + found, extrasKey: x}, true, nil
	case "unverified":
		return report(note("the independent check could not look at the code, because none of its commands or file reads succeeded, so this change is not verified: " + limit(v.Reason, 300))), false, nil
	case "unproven":
		suspected := note("the independent check suspects a problem but could not prove it: " + v.Reason + found)
		suspected[extrasKey] = x
		return report(suspected), false, nil
	}
	return report(note("the independent check did not finish: " + limit(record.Reason, 200))), false, nil
}

// withLeft adds to a check's answer that a copy of the project could not be removed.
func (v verdict) withLeft(answer map[string]any, err error) (map[string]any, error) {
	if v.left == nil || answer == nil {
		return answer, errors.Join(err, v.left)
	}
	answer["systemMessage"] = answer["systemMessage"].(string) + "\nStackRudder could not remove a disposable copy of the project, which takes up disk space: " + limit(v.left.Error(), 300)
	return answer, err
}

// receipt records which files were checked, so that a later change to them shows, and keeps the record.
func (e session) receipt(r *Record) error {
	r.Root, r.At = e.tree.Root, time.Now()
	if r.Tree == "" {
		r.Tree, _ = e.tree.Take() // shortcut: the record is kept without its tree if taking it fails
	}
	r.Partial = e.partial != ""
	if err := appendRecord(filepath.Join(e.logs, "checks.jsonl"), *r); err != nil {
		return err
	}
	status := "completed: " + r.Outcome
	if r.Outcome == "error" {
		status = "failed"
	}
	if r.Partial {
		status += " (partial)"
	}
	return e.progress(status+" — "+limit(r.Reason, 300), false)
}

// sessionModel is the session's model. Codex names it only when the session starts, so it
// is kept from then.
func (e session) sessionModel() string {
	if e.Model != "" {
		return e.Model
	}
	kept, _ := os.ReadFile(filepath.Join(e.dir, "model"))
	return strings.TrimSpace(string(kept))
}

// proof is the test that showed a defect, kept until the agent's fix is tried against it.
// Tree is the code it failed on, and Head and Branch what was checked out then.
type proof struct {
	File, Test, Command, Tree string
	Head, Branch              string
	Partial                   bool
	NotStarted                bool // it failed before any test ran, so that was the defect
}

// neverStarted finds in the output of a failed command that the test could not be built or loaded.
var neverStarted = regexp.MustCompile(`\[(?:build|setup) failed\]|Cannot find (?:module|package) |ERR_MODULE_NOT_FOUND|ModuleNotFoundError|error: could not compile`)

// missed tells why the test, run again, may not have tried the fix, or is empty. found is
// when the defect was found.
func (p proof) missed(tree snapshot.Repository, found time.Time) string {
	for _, word := range strings.Fields(p.Command) {
		name, program, ok := strings.Cut(word, "=")
		if !ok || strings.ContainsAny(name, `/-"'`) {
			if word == "env" {
				continue
			}
			break // only what is set for the command: a runner such as node_modules/.bin/vitest is older too
		}
		path := program
		if !filepath.IsAbs(path) {
			path = filepath.Join(tree.Root, path)
		}
		// A settings file is not a program, though on Windows LookPath takes any extension.
		path, err := exec.LookPath(path)
		if err != nil || runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
			continue
		}
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && info.ModTime().Before(found) && tree.Ignored(path) {
			return "its command runs " + program + ", which has not been built again since the defect was found"
		}
	}
	// A rebase leaves the commit behind too, but stays on the branch.
	if branch := tree.Branch(); p.Head != "" && (branch == "" || branch != p.Branch) && !tree.Contains(p.Head) {
		return fmt.Sprintf("the checkout is now on %s, without the commit %.10s where the defect was found", cmp.Or(branch, "another commit"), p.Head)
	}
	return ""
}

const proofFile = "proof.json"

const fixPrompt = `An engineer fixed a defect that the test in %s showed. You are in a disposable copy of the project with the fixed code and that test.

Run exactly this command once from the project root, in the foreground and with the longest timeout your tool allows. Change no file and install nothing.
%s

Answer "pass" only if the proof test ran and passed. Otherwise answer "defect", with that file, that command, one sentence with the result, no notes and an empty decision.`

// tryFix runs the test that showed a defect again, once the agent stops after fixing it.
// The reviewer runs it in its copy, because this program runs no command a model chose.
func (e session) tryFix() (answer map[string]any, err error) {
	path := filepath.Join(e.dir, proofFile)
	body, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	written, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(path); err != nil {
		return nil, err
	}
	var p proof
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
	}
	if p.Partial {
		e.partial = "partial"
	}
	// The agent left the code as it was, for example because the test asks for more than the
	// request, and has told the user so, perhaps in a note: running the test again would show
	// the same failure.
	if now, err := e.tree.Take(); err == nil && p.Tree != "" {
		// A lockfile or a .txt file such as requirements.txt or CMakeLists.txt can be the fix.
		fix := func(file string) bool {
			return isCode(file) || slices.Contains([]string{".lock", ".txt"}, strings.ToLower(filepath.Ext(file)))
		}
		if _, files, err := e.tree.Diff(p.Tree, now); err == nil && !slices.ContainsFunc(counted(files), fix) {
			return nil, e.receipt(&Record{Session: e.Session, Outcome: "left as is", Reason: "the agent left the code the test failed on"})
		}
	}
	started := time.Now()
	client := reviewers(false)[0]
	model, effort := e.reviewChoice(client, false) // it only runs the failing test again
	v, cost, err := e.reviewer(client, fmt.Sprintf(fixPrompt, p.File, p.Command), model, effort, false, func(project string) error {
		file := filepath.Join(project, p.File)
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			return err
		}
		return os.WriteFile(file, []byte(p.Test), 0o644)
	})
	defer func() { answer, err = v.withLeft(answer, err) }()
	record := Record{Session: e.Session, Tree: v.tree, CostUSD: cost, Tokens: v.tokens, Seconds: time.Since(started).Seconds(), Model: strings.TrimSpace(model + " " + effort)}
	run, missed := lastRun(v.ran, p.Command), ""
	if run.result == runFailed {
		if missed = p.missed(e.tree, written.ModTime()); missed == "" && !p.NotStarted && neverStarted.MatchString(run.output) {
			missed = "it could not be built or loaded this time"
		}
	}
	switch {
	case err != nil:
		record.Outcome, record.Reason = "error", err.Error()
	case run.command == "":
		record.Outcome, record.Reason = "error", "the test command was not run on its own"
	case v.Verdict == "pass" && run.confirmsPass():
		record.Outcome, record.Reason = "fixed", "the test that showed the defect passes"
	case missed != "":
		record.Outcome, record.Reason = "unverified", "the test failed again, but may not have tried the fix: "+missed
	case run.result == runFailed:
		record.Outcome, record.Reason = "not fixed", "the test that showed the defect still fails"
	default:
		record.Outcome, record.Reason = "error", "no confirmed result for the proof test (it may have been skipped)"
	}
	if err := e.receipt(&record); err != nil {
		return nil, err
	}
	if errors.Is(err, errSignal) { // the whole check does not follow
		return nil, err
	}
	switch record.Outcome {
	case "fixed":
		return report(note("the test that showed the defect passes on the fixed code.")), nil
	case "unverified":
		return map[string]any{"decision": "block", "systemMessage": "StackRudder: the test that showed the defect may not have tried the fix: " + missed + ".",
			"reason": fmt.Sprintf("The test that showed the defect, %s, was run again and fails, but it may not have tried your fix: %s.\n\nCommand: %s\nOutput:\n%s\n\n"+
				"If you fixed it, run the test yourself on the code or build that has the fix, if this task allows it, and tell the user the result, or that the fix is not confirmed. "+
				"If you did not fix it, tell the user that in one sentence. This reminder comes once.",
				p.File, missed, p.Command, limit(run.output, 3_000))}, nil
	case "not fixed":
		return map[string]any{"decision": "block", "systemMessage": "StackRudder: the test that showed the defect still fails after the fix.",
			"reason": fmt.Sprintf("The test that showed the defect, %s, still fails on your code.\n\nCommand: %s\nOutput:\n%s\n\n"+
				"Fix the cause and run it, or, if you judged that it asks for more than the user's request, stop again and tell the user that in one sentence. This reminder comes once.",
				p.File, p.Command, limit(run.output, 3_000))}, nil
	}
	return report(note("the test that showed the defect could not be run again: " + limit(record.Reason, 200))), nil
}
