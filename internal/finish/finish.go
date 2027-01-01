// Package finish connects the events of Claude Code and Codex to the tracked work and to the final
// check. In that check an independent reviewer sees the request and the change, and can
// send it back only with a test that this program saw failing.
package finish

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
	"github.com/TheHypnoo/stackrudder/profiles"
)

// WorkerModel is the variable with the model that writes for an expensive one.
const WorkerModel = "STACKRUDDER_WORKER_MODEL"

// Models set to "best" puts every reviewer, worker and helper on Opus or the newest Astra
// instead of a cheaper model; a model set for one of them still wins.
const Models = "STACKRUDDER_MODELS"

// OtherModel is the model of the other client when it reviews or works for the session.
const OtherModel = "STACKRUDDER_OTHER_MODEL"

// Fast set to "on" runs the reviewers, stackrudder worker and the MCP helper in fast mode.
// The session itself runs as the user set it in Claude Code or Codex.
const Fast = "STACKRUDDER_FAST"

// Best reports whether the user wants only the best models, in env or, when nil, here.
func Best(env []string) bool { return set(env, Models, "best") }

// Quick reports whether the user wants fast mode, in env or, when nil, here.
func Quick(env []string) bool { return set(env, Fast, "on") }

func set(env []string, name, value string) bool {
	if env == nil {
		return os.Getenv(name) == value
	}
	return slices.Contains(env, name+"="+value)
}

// fastCodex adds fast mode to the arguments of a Codex run that leaves out the user's configuration.
func fastCodex(args []string) []string {
	if Quick(nil) {
		return append(args, "-c", `service_tier="fast"`)
	}
	return args
}

// WorkerSuffix is the end of the name of the Codex model that works: Astra, the best, or Sol.
func WorkerSuffix(best bool) string {
	if best {
		return "-astra"
	}
	return "-sol"
}

const (
	maxTurns  = 5
	maxText   = 6_000
	maxChange = 200_000
)

// A check runs for as long as its reviewer keeps working, and stops once the reviewer has
// written nothing for idleLimit, longer than Claude Code lets one command run. checkLimit
// and workerLimit are only a ceiling, which the hook's own timeout needs: an Orca worker's
// reviewer gets more, since nobody waits for it and on a large project a fourth of its
// checks were still building and testing after 6 minutes. A Claude reviewer of a risky or
// large change gets deepLimit: on large perry changes it ran out of 20 minutes where Codex
// took at most 11. Variables only for tests.
var (
	idleLimit                          = 11 * time.Minute
	checkLimit, deepLimit, workerLimit = 20 * time.Minute, 40 * time.Minute, 60 * time.Minute
)

// orcaWorker reports whether an Orca coordinator started this session, which Orca names so.
func orcaWorker() bool {
	return strings.HasPrefix(os.Getenv("ORCA_TERMINAL_HANDLE"), "structworker_")
}

// reviewLimit is the longest this session's reviewer may run. The user's choice stays
// within workerLimit, which the Stop hook's timeout allows for.
func reviewLimit(client string, deep bool) time.Duration {
	if n, err := strconv.Atoi(os.Getenv("STACKRUDDER_REVIEW_MINUTES")); err == nil && n > 0 {
		return min(time.Duration(n)*time.Minute, workerLimit)
	}
	if orcaWorker() {
		return workerLimit
	}
	if client == "claude" && deep {
		return deepLimit
	}
	return checkLimit
}

type input struct {
	Session    string                          `json:"session_id"`
	Dir        string                          `json:"cwd"`
	Model      string                          `json:"model"` // not documented by Claude Code, which sends it since 2.1.351 or earlier
	Prompt     string                          `json:"prompt"`
	Source     string                          `json:"source"` // why the session starts
	Answer     string                          `json:"last_assistant_message"`
	Transcript string                          `json:"transcript_path"`
	Background []struct{ Type, Status string } `json:"background_tasks"`
	Tool       struct{ Command string }        `json:"tool_input"`
	ToolName   string                          `json:"tool_name"`
	Response   json.RawMessage                 `json:"tool_response"` // its form depends on the tool
	Agent      string                          `json:"agent_id"`      // only for what a subagent does
}

type turn struct{ User, Agent string }

// state is what one session needs between its hooks.
type state struct {
	Turns  []turn
	Base   string    // tree before the current request, or before one that was interrupted
	Seen   string    // tree when the user last wrote
	At     time.Time // when the current request arrived
	Done   bool      // the current request ended
	Nudged bool      // the agent was already told what is missing; one reminder per request, so the first one silences the others
	// Missing is what the last reminder about tracked work named. The same tasks are not
	// named again, since the user sees each reminder and the agent already knows them.
	Missing string `json:",omitempty"`

	Requests, Interrupted int     // for usage.jsonl
	Working               float64 // seconds the agent worked
	Mark                  time.Time
}

// session joins what one event needs.
type session struct {
	input
	dir     string // state of this session
	logs    string
	tree    snapshot.Repository
	work    work.Store
	partial string // instructions only for an explicitly requested review of unfinished work
	foreign bool   // the code comes from a pull request, whose settings must not run
	known   string // what the user decided to leave, for the reviewer
}

// codex reports whether the session's client is Codex.
func codex() bool { return os.Getenv(work.Client) == "codex" }

// Hook handles one event. home is StackRudder's own directory. It returns an error only
// for this program's log: a broken hook must never hold up the session.
func Hook(event, home string, in io.Reader, out io.Writer) error {
	if os.Getenv("STACKRUDDER_CHECK") == "off" {
		return nil
	}
	var e session
	if err := json.NewDecoder(in).Decode(&e.input); err != nil {
		return err
	}
	var err error
	if e.dir, err = work.SessionDir(home, e.Session); err != nil {
		return err
	}
	if event == "end" { // a session that ended no longer shares the checkout
		if err := os.Remove(filepath.Join(e.dir, "root")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	if codex() {
		if err := rememberTrust(home, event); err != nil {
			return err
		}
		if e.Transcript == "" { // a thread Codex does not keep, such as Orca's to name a branch: not the user's work
			return nil
		}
	}
	if event == "prompt" {
		if err := e.readAfresh(); err != nil {
			return err
		}
	}
	var counting error                            // told at the end: it must not lose the proof of a check
	if event == "passed" && len(e.Response) > 0 { // OpenCode sends only the command that passed
		var notice map[string]any
		if notice, counting = e.reading(); notice != nil {
			counting = json.NewEncoder(out).Encode(notice)
		}
		if e.ToolName != "Bash" {
			return counting
		}
	}
	lead := ""
	if event == "start" && codex() {
		// Only here does Codex say which model runs; the model itself does not know.
		if strings.Contains(e.Model, "astra") && os.Getenv(WorkerModel) != "off" {
			lead = profiles.CodexLead()
			if Best(nil) && os.Getenv(WorkerModel) == "" {
				lead = profiles.BestLead()
			}
		}
	}
	if _, err := snapshot.Root(e.Dir); err != nil { // not a Git project: there is no change to compare
		if lead == "" {
			return nil
		}
		return json.NewEncoder(out).Encode(starting(lead))
	}
	e.logs = filepath.Join(home, "checks")
	if e.tree, err = snapshot.Open(e.Dir, e.dir); err != nil {
		return err
	}
	if e.work, err = work.For(home, e.Dir, e.Session); err != nil {
		return err
	}
	var answer map[string]any
	switch event {
	case "start":
		if e.Model != "" {
			if err := os.WriteFile(filepath.Join(e.dir, "model"), []byte(e.Model), 0o600); err != nil {
				return err
			}
		}
		answer, err = e.start(lead)
	case "prompt":
		if err = e.prompt(); err == nil {
			answer, err = e.ended()
		}
	case "passed":
		var result struct {
			Background string `json:"backgroundTaskId"`
		}
		if len(e.Response) > 0 {
			err = json.Unmarshal(e.Response, &result)
		}
		if err == nil && result.Background == "" { // a command in the background has not finished
			err = e.work.Passed(e.Tool.Command)
		}
		err = errors.Join(counting, err)
	case "stop":
		// shortcut: a usage record that fails is lost without a word, because any error here
		// would make the client drop the check's answer; report it if records go missing.
		_ = e.account()
		if answer, err = e.stop(); err == nil {
			answer, err = e.forAgent(answer)
		}
	default:
		err = fmt.Errorf("unknown event %q", event)
	}
	if err != nil || answer == nil {
		return err
	}
	return json.NewEncoder(out).Encode(answer)
}

// start gives a new, resumed or compacted session the work in progress.
func starting(text string) map[string]any {
	return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "SessionStart", "additionalContext": text}}
}

func (e session) start(lead string) (map[string]any, error) {
	if ago, err := e.neighbour(); err != nil {
		return nil, err
	} else if ago > 0 {
		lead = strings.TrimSpace(lead + "\n" + fmt.Sprintf("Another session changed files in this same checkout %d min ago. "+
			"Only if you are about to change files too, tell the user in one sentence first that both sessions may change the same files and a separate worktree avoids it.", int(ago.Minutes())))
	}
	if e.Source == "compact" {
		s, err := e.load()
		if err != nil {
			return nil, err
		}
		lead = strings.TrimSpace(lead + "\n" + s.report())
	}
	w, err := e.work.Active()
	if err != nil {
		return nil, err
	}
	if w == nil {
		if lead == "" {
			return nil, nil
		}
		return starting(lead), nil
	}
	sound, err := e.work.Sound(w)
	if err != nil {
		return nil, err
	}
	text := "Tracked work is in progress in this project. StackRudder kept it outside the conversation, and the user's messages below are literal. Compare it with `git status` and continue with the first open task when the user wants to go on. If their message is about something else, answer that and leave the tracked work as it is.\n\n" + w.Text(true, e.tree.Branch()) + "\n" + sound
	return starting(strings.TrimSpace(lead + "\n" + text)), nil
}

// reportSize is the length from which an answer is a report, whose details a summary loses.
const reportSize = 1_500

// report is the longest of the last answers, word for word, or nothing when all are short.
func (s state) report() string {
	var longest turn
	for _, t := range s.Turns {
		if len(t.Agent) >= max(reportSize, len(longest.Agent)) { // of two alike, the later
			longest = t
		}
	}
	if longest.Agent == "" {
		return ""
	}
	return "The conversation was compacted. StackRudder kept this answer of yours word for word, in case the summary lost details. The user had asked: " + limit(longest.User, 300) + "\n\n" + longest.Agent
}

const editedFile = "edited" // its time is when this session last changed files

// neighbour records this session's checkout and returns how long ago another session last
// changed files in the same one, or zero when none did within the last hour. Sessions that
// only read, such as the helper threads Orca starts to name a branch, never count.
func (e session) neighbour() (time.Duration, error) {
	if err := os.MkdirAll(e.dir, 0o700); err != nil {
		return 0, err
	}
	if err := os.WriteFile(filepath.Join(e.dir, "root"), []byte(e.tree.Root), 0o600); err != nil {
		return 0, err
	}
	roots, err := filepath.Glob(filepath.Join(filepath.Dir(e.dir), "*", "root"))
	if err != nil {
		return 0, err
	}
	var nearest time.Duration
	for _, path := range roots {
		dir := filepath.Dir(path)
		if dir == e.dir {
			continue
		}
		if body, err := os.ReadFile(path); err != nil || string(body) != e.tree.Root {
			continue // another checkout, or a session removed meanwhile
		}
		if info, err := os.Stat(filepath.Join(dir, editedFile)); err == nil {
			if ago := time.Since(info.ModTime()); ago < time.Hour && (nearest == 0 || ago < nearest) {
				nearest = max(ago, time.Minute)
			}
		}
	}
	return nearest, nil
}

func (e session) prompt() error {
	if err := e.work.Hear(e.Prompt); err != nil {
		return err
	}
	s, err := e.load()
	if err != nil {
		return err
	}
	if work.Machine(e.Prompt) {
		// A finished task or subagent continues the user's request; after the request ended,
		// what the agent does next is checked as a part of it.
		if !s.Done {
			return nil
		}
		if s.Seen, err = e.tree.Take(); err != nil {
			return err
		}
		// From now on, as for a new request: tracked work touched before it is not new work.
		s.Base, s.Done, s.At = s.Seen, false, time.Now()
		return e.save(s)
	}
	if s.Seen, err = e.tree.Take(); err != nil {
		return err
	}
	if len(s.Turns) > 0 && !s.Done {
		s.Interrupted++
	}
	s.Requests++
	// A request that was interrupted keeps its starting point. After one that ended, what
	// changed in between, such as a pull, is not the agent's work.
	if s.Base == "" || s.Done {
		s.Base, s.Done = s.Seen, false
	}
	s.At, s.Nudged = time.Now(), false
	s.Turns = append(s.Turns, turn{User: limit(e.Prompt, maxText)})
	s.Turns = s.Turns[max(0, len(s.Turns)-maxTurns):]
	return e.save(s)
}

func (e session) stop() (map[string]any, error) {
	for _, task := range e.Background {
		if strings.Contains(strings.ToLower(task.Type), "agent") && task.Status == "running" {
			return nil, nil // the work goes on and will stop again
		}
	}
	fixed, err := e.tryFix()
	if err != nil || fixed["decision"] == "block" {
		return fixed, err
	}
	answer, err := e.settle()
	if fixed == nil || err != nil {
		return told(answer), err
	}
	if answer == nil {
		return told(fixed), nil
	}
	if text, ok := answer["systemMessage"].(string); ok {
		answer["systemMessage"] = fixed["systemMessage"].(string) + "\n" + text
	} else {
		answer["systemMessage"] = fixed["systemMessage"]
	}
	if fixed[reportKey] != nil {
		answer[reportKey] = true
	}
	return told(answer), nil
}

// settle decides what happens when the agent stops: reminders, the check and the tracked work.
func (e session) settle() (response map[string]any, err error) {
	approved := e.approved()
	if approved {
		// Claim once, and surface every exit, including preparation failures.
		if err := os.Remove(filepath.Join(e.dir, approvalFile)); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, err
		}
		defer func() {
			if err != nil {
				reason := "review failed: " + limit(err.Error(), 300)
				_ = e.progress(reason, false)
				response, err = report(note(reason)), nil
			}
		}()
		if err := e.progress("preparing", true); err != nil {
			return nil, err
		}
	}
	s, err := e.load()
	if err != nil {
		return nil, err
	}
	if s.Base == "" || len(s.Turns) == 0 {
		if approved {
			return e.skipped("no request snapshot is available in this session")
		}
		return nil, nil
	}
	s.Turns[len(s.Turns)-1].Agent = limit(e.Answer, maxText)
	now, err := e.tree.Take()
	if err != nil {
		return nil, err
	}
	if now != s.Seen { // the files changed during this request: other sessions here are told
		if err := os.WriteFile(filepath.Join(e.dir, editedFile), nil, 0o600); err != nil {
			return nil, err
		}
	}
	w, err := e.work.Active()
	if err != nil {
		return nil, err
	}
	if w != nil && w.Owner == e.Session && (approved || w.Touched.After(s.At) || now != s.Seen) {
		missing, err := e.work.Remaining(w)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			s.Done = true
			return e.finishWork(s, w, approved)
		}
		if approved {
			return e.partialReview(s, w, missing)
		}
		if named := strings.Join(missing, "\n"); !s.Nudged && !asks(e.Answer) && named != s.Missing {
			s.Nudged, s.Missing = true, named
			return map[string]any{"decision": "block", "reason": "The tracked work is not complete. Missing:\n- " + strings.Join(missing, "\n- ") +
				"\n\nContinue with it, unless the user limited this request to a part of it or it was about something else: then stop again and repeat your answer to them. If you need a decision from the user, ask that question."}, e.save(s)
		}
		s.Done = true
		if err := e.save(s); err != nil {
			return nil, err
		}
		return note(fmt.Sprintf("tracked work, %d of %d tasks closed. Next: %s", len(w.Tasks)-open(w), len(w.Tasks), missing[0])), nil
	}
	if approved {
		return e.checkHeld(s, now)
	}
	if s.Done {
		return nil, e.save(s)
	}
	change, files, err := e.tree.Diff(s.Base, now)
	if err != nil {
		return nil, err
	}
	files = counted(files)
	if !s.Nudged && !asks(e.Answer) && screens(files) && !looked(e.Transcript, s.At) {
		s.Nudged = true
		return map[string]any{"decision": "block", "reason": lookAt}, e.save(s)
	}
	risky := slices.ContainsFunc(files, isCode) && wanted(e.Answer, files)
	review := risky && !e.asking()
	// Without a review, the change itself shows whether a test came with new logic.
	if !review && !s.Nudged && !asks(e.Answer) && untested(files) {
		s.Nudged = true
		return map[string]any{"decision": "block", "reason": "You changed code and no test. If the change alters behavior, add a test that fails " +
			"without it and run it; if no test can show it, say why in one sentence. Then stop again with your answer to the user."}, e.save(s)
	}
	s.Done = true // one check for each request, whatever it finds
	if err := e.save(s); err != nil || !risky {
		return nil, err
	}
	if !review {
		return e.hold(s.Base, "", s.Turns)
	}
	answer, _, err := e.check(s.Turns, change, false)
	return answer, err
}

// finishWork checks the whole change once and then ends the tracked work.
func (e session) finishWork(s state, w *work.Work, approved bool) (map[string]any, error) {
	if err := e.save(s); err != nil {
		return nil, err
	}
	closed := fmt.Sprintf("tracked work finished: %d tasks closed and the whole check passed on the final code", len(w.Tasks))
	if !w.Reviewed || approved {
		change, files, err := e.trackedChange(w)
		if err != nil {
			return nil, err
		}
		if err := e.work.Update(func(w *work.Work) error { w.Reviewed = true; return nil }); err != nil {
			return nil, err
		}
		// A task's check can pass because its test was weakened: the user hears which ones.
		weakened := editedTests(change)
		if len(weakened) > 0 {
			closed += "; existing tests lost lines: " + strings.Join(weakened, ", ") + ", so check they were not weakened"
		}
		tell := func(a map[string]any) map[string]any {
			if len(weakened) > 0 {
				return report(a)
			}
			return a
		}
		if slices.ContainsFunc(counted(files), isCode) {
			turns := e.trackedTurns(w)
			if e.asking() && !approved {
				answer, err := e.hold("", fit(change, maxChange), turns)
				if err != nil {
					return nil, err
				}
				closed += "; " + strings.TrimPrefix(answer["systemMessage"].(string), "StackRudder: ")
				return e.end(tell(note(closed)), w, closed)
			}
			answer, blocked, err := e.check(turns, change, true)
			if err != nil || blocked {
				return answer, err
			}
			closed += "; " + strings.TrimPrefix(answer["systemMessage"].(string), "StackRudder: ")
			answer["systemMessage"] = note(closed)["systemMessage"] // keeps whether the agent acts on it now
			answer, err = e.end(answer, w, closed)
			if err != nil || answer["decision"] == "block" {
				return answer, err // end already prepared the relay with the work record
			}
			return report(answer), nil
		}
		if approved {
			skipped, err := e.skipped("no code changes to review in the completed work")
			if err != nil {
				return nil, err
			}
			closed += "; " + strings.TrimPrefix(skipped["systemMessage"].(string), "StackRudder: ")
			return e.end(report(note(closed)), w, closed)
		}
		return e.end(tell(note(closed)), w, closed)
	}
	return e.end(note(closed), w, closed)
}

// memoryAsk has the agent keep what tracked work learned, since its record here is only a backup.
const memoryAsk = "(For the agent: this tracked work has ended, and StackRudder keeps its record below only as a backup. If you have a memory tool, save there once its goal, the decisions in its notes and the result.)"

// end archives the tracked work and hands it to the agent's memory.
func (e session) end(answer map[string]any, w *work.Work, outcome string) (map[string]any, error) {
	if err := e.work.Archive(outcome); err != nil {
		return nil, err
	}
	w.Notes = append(w.Notes, outcome)
	record := memoryAsk + "\n\n" + w.Text(true, e.work.Tree.Branch())
	// Nothing for the agent to do now: it gets the record with the user's next message, so the
	// session does not stop again. Codex is not known to take context from that hook.
	if answer[reportKey] == nil && !codex() {
		return answer, os.WriteFile(filepath.Join(e.dir, endedFile), []byte(record+"\n"), 0o600)
	}
	answer = told(report(answer))
	reason, relayed := strings.CutSuffix(answer["reason"].(string), relayAsk)
	if relayed {
		reason += "(For the agent: tell the user this result in one or two sentences in their language, and change nothing unless they ask.)\n\n"
	} else {
		reason += "\n\n"
	}
	answer["reason"] = reason + record
	return answer, nil
}

// endedFile holds the record of tracked work that ended, until the user's next message.
const endedFile = "ended.md"

// ended gives the agent, with the user's message, the record of tracked work that ended
// after its last turn, so that it can keep what it learned.
func (e session) ended() (map[string]any, error) {
	file := filepath.Join(e.dir, endedFile)
	body, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := os.Remove(file); err != nil {
		return nil, err
	}
	return map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "UserPromptSubmit", "additionalContext": strings.TrimSpace(string(body))}}, nil
}

func open(w *work.Work) int {
	n := 0
	for _, t := range w.Tasks {
		if t.Status == work.Open {
			n++
		}
	}
	return n
}
