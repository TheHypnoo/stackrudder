// Package finish connects the events of Claude Code and Codex to the tracked work and to the final
// check. In that check an independent reviewer sees the request and the change, and can
// send it back only with a test that this program saw failing.
package finish

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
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

type hook struct {
	client, name, matcher, status string // client is the client's name for the event, name is ours
	timeout                       time.Duration
}

// Changing a definition makes Codex skip that hook until the user trusts it again.
var hooks = []hook{
	{"SessionStart", "start", "", "", 30 * time.Second},
	{"UserPromptSubmit", "prompt", "", "", 30 * time.Second},
	{"PostToolUse", "passed", "Bash", "", 30 * time.Second},
	{"Stop", "stop", "", "StackRudder is checking the work", 2*workerLimit + time.Minute}, // a fix tried and then a check
	{"SessionEnd", "end", "", "", 30 * time.Second},
}

func (h hook) command(binary string) string {
	return fmt.Sprintf("'%s' hook %s", strings.ReplaceAll(binary, "'", `'\''`), h.name)
}

// Hooks returns the Claude Code hooks that call this binary.
func Hooks(binary string) map[string]any {
	all := map[string]any{}
	for _, h := range hooks {
		one := map[string]any{"type": "command", "command": h.command(binary), "timeout": int(h.timeout.Seconds())}
		if h.status != "" {
			one["statusMessage"] = h.status
		}
		group := map[string]any{"hooks": []any{one}}
		if h.matcher != "" {
			group["matcher"] = h.matcher
		}
		all[h.client] = []any{group}
	}
	return all
}

// CodexHooks returns the same hooks as Codex settings. Codex adds them to the user's own.
// PostToolUse is missing because it does not say there whether the command failed, and
// SessionEnd because Codex has no such event.
func CodexHooks(binary string) ([]string, error) {
	var all []string
	for _, h := range hooks {
		if line, err := h.codex(binary); err != nil || line != "" {
			if err != nil {
				return nil, err
			}
			all = append(all, line)
		}
	}
	return all, nil
}

// codex returns the hook as Codex settings, or nothing for an event Codex does not get.
func (h hook) codex(binary string) (string, error) {
	if h.name == "passed" || h.name == "end" {
		return "", nil
	}
	command, err := json.Marshal(h.command(binary)) // a JSON string is also a TOML string
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`hooks.%s=[{hooks=[{type="command",command=%s,timeout=%d,statusMessage=%q}]}]`, h.client, command, int(h.timeout.Seconds()), h.status), nil
}

// HooksGiven names the variable with the digest of the hooks a Codex session started with.
const HooksGiven = "STACKRUDDER_CODEX_HOOKS"

// HooksDigest identifies a set of hook definitions.
func HooksDigest(hooks []string) string {
	sum := sha256.Sum256([]byte(strings.Join(hooks, "\n")))
	return hex.EncodeToString(sum[:8])
}

// Codex skips a hook until the user trusts it, and again after its definition changes,
// without telling this program. So each hook that runs leaves its definition in this
// directory, one file for each event.
func trusted(home string) string { return filepath.Join(home, "codex-hooks-run") } // a new name: the old file listed hooks that never ran

// CodexTrusts reports whether each of these hooks has run as it is now.
func CodexTrusts(home string, hooks []string) bool {
	var ran []string
	files, _ := os.ReadDir(trusted(home))
	for _, f := range files {
		if body, err := os.ReadFile(filepath.Join(trusted(home), f.Name())); err == nil {
			ran = append(ran, string(body))
		}
	}
	return !slices.ContainsFunc(hooks, func(h string) bool { return !slices.Contains(ran, h) })
}

// Self is this program's file. Through a link named after a client it would be that client,
// so hooks and Codex's trust use the file the link points to.
func Self() (string, error) {
	binary, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(binary)
}

// rememberTrust records that the hook for this event ran, so Codex trusts it as it is now.
// A session started before an update has the old hooks: what ran there says nothing.
func rememberTrust(home, event string) error {
	binary, err := Self()
	if err != nil {
		return err
	}
	all, err := CodexHooks(binary)
	if err != nil || os.Getenv(HooksGiven) != HooksDigest(all) {
		return err
	}
	i := slices.IndexFunc(hooks, func(h hook) bool { return h.name == event })
	if i < 0 {
		return nil
	}
	line, err := hooks[i].codex(binary)
	if err != nil || line == "" {
		return err
	}
	dir := trusted(home)
	if body, err := os.ReadFile(filepath.Join(dir, event)); err == nil && string(body) == line {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".run-*")
	if err != nil {
		return err
	}
	_, err = f.WriteString(line)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), filepath.Join(dir, event)) // whole, even with hooks running together
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

type input struct {
	Session    string                          `json:"session_id"`
	Dir        string                          `json:"cwd"`
	Model      string                          `json:"model"` // not documented by Claude Code, which sends it since 2.1.351 or earlier
	Prompt     string                          `json:"prompt"`
	Answer     string                          `json:"last_assistant_message"`
	Transcript string                          `json:"transcript_path"`
	Background []struct{ Type, Status string } `json:"background_tasks"`
	Tool       struct{ Command string }        `json:"tool_input"`
	Result     struct {
		Background string `json:"backgroundTaskId"`
	} `json:"tool_response"`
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
	dir  string // state of this session
	logs string
	tree snapshot.Repository
	work work.Store
}

// Record is one line of checks.jsonl, next to the session states.
type Record struct {
	Session string    `json:"session"`
	Outcome string    `json:"outcome"` // pass, unverified, defect, unproven or error; fixed or not fixed for a fix tried against the defect's test
	Reason  string    `json:"reason,omitempty"`
	Notes   []string  `json:"notes,omitempty"`
	CostUSD float64   `json:"cost_usd"`
	Tokens  int       `json:"tokens,omitempty"` // instead of a cost, from Codex, which bills by plan or by its own prices
	Root    string    `json:"root,omitempty"`
	Tree    string    `json:"tree,omitempty"` // the files that were checked, as a Git tree
	Changed bool      `json:"-"`              // the checkout differs from Tree now, for readers that compare them
	Seconds float64   `json:"seconds"`
	Model   string    `json:"model,omitempty"` // the reviewer's model and effort
	File    string    `json:"file,omitempty"`  // the proof test of a defect
	Command string    `json:"command,omitempty"`
	At      time.Time `json:"at,omitzero"` // missing in records written before it was added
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
		if e.Result.Background == "" { // a command in the background has not finished
			err = e.work.Passed(e.Tool.Command)
		}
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

// reportKey marks, inside this program, a result that the user should hear from the agent.
const reportKey = "report"

func report(answer map[string]any) map[string]any {
	answer[reportKey] = true
	return answer
}

// relayAsk ends the reason of a stop that only has the agent tell the user a check's result.
const relayAsk = "(For the agent: tell the user this result in one or two sentences in their language, with any notes as a short list. Add nothing else and change nothing unless they ask.)"

// fixNotes ends it instead when the check left notes: the user wants those on their change fixed.
const fixNotes = "(For the agent: check each note above that is about this change against the code, fix the ones that hold and run their tests, without asking, and drop a note that does not hold. Then tell the user the result and what you fixed in one or two sentences in their language, with any note you dropped and why, and list the notes marked \"Pre-existing:\" without fixing them.)"

const notesHeader = "\nNotes on maintainability, which do not block the change:"

// told has the agent tell the user a check's result in a short extra turn, because some
// programs, such as Orca, do not show the hook's own message. Claude Code and Orca show
// the reason itself, so it starts with the result.
func told(answer map[string]any) map[string]any {
	if answer == nil || answer[reportKey] == nil {
		return answer
	}
	delete(answer, reportKey)
	if answer["decision"] == "block" {
		return answer
	}
	answer["decision"] = "block"
	ask := relayAsk
	if strings.Contains(answer["systemMessage"].(string), notesHeader) {
		ask = fixNotes
	}
	answer["reason"] = answer["systemMessage"].(string) + "\n\n" + ask
	return answer
}

// settle decides what happens when the agent stops: reminders, the check and the tracked work.
func (e session) settle() (map[string]any, error) {
	s, err := e.load()
	if err != nil || s.Base == "" || len(s.Turns) == 0 {
		return nil, err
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
	approved := e.approved()
	if w != nil && w.Owner == e.Session && (w.Touched.After(s.At) || now != s.Seen) {
		missing, err := e.work.Remaining(w)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			s.Done = true
			return e.finishWork(s, w, approved)
		}
		if approved {
			return e.checkHeld(s, now)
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

// Approve asks for the independent check of the session's held change, or of the
// current request's change, when the session's agent stops next.
func Approve(home, session string) error {
	dir, err := work.SessionDir(home, session)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "state.json")); err != nil {
		return errors.New("this session has no record in a Git project, so there is no change to check")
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
	return note("the independent check did not run. To check this change, ask the agent for it: it takes about two or three minutes."),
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
	for _, name := range []string{heldFile, approvalFile} {
		if err := os.Remove(filepath.Join(e.dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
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
		if !slices.ContainsFunc(files, isCode) {
			return note("no code changed, so there was nothing to check."), nil
		}
	}
	answer, _, err := e.check(h.Turns, change, false)
	return answer, err
}

var (
	source   = regexp.MustCompile(`(?i)\.(go|py|rb|rs|java|kt|kts|scala|cs|swift|php|c|cc|cpp|h|hpp|m|ex|exs|dart|[cm]?[jt]sx?|vue|svelte)$`)
	testFile = regexp.MustCompile(`(?i)(^|/)(tests?|__tests__|specs?)/|_test\.(go|py|exs)$|(^|/)test_[^/]*\.py$|\.(test|spec)\.[cm]?[jt]sx?$|_spec\.rb$|tests?\.(java|kt|cs|swift|php)$`)
)

// untested reports a change to source code without a change to any test.
func untested(files []string) bool {
	return slices.ContainsFunc(files, source.MatchString) && !slices.ContainsFunc(files, testFile.MatchString)
}

// finishWork checks the whole change once and then ends the tracked work.
func (e session) finishWork(s state, w *work.Work, approved bool) (map[string]any, error) {
	if err := e.save(s); err != nil {
		return nil, err
	}
	if approved { // the check below covers it
		if err := os.Remove(filepath.Join(e.dir, approvalFile)); err != nil {
			return nil, err
		}
	}
	closed := fmt.Sprintf("tracked work finished: %d tasks closed and the whole check passed on the final code", len(w.Tasks))
	if !w.Reviewed {
		if err := e.work.Update(func(w *work.Work) error { w.Reviewed = true; return nil }); err != nil {
			return nil, err
		}
		now, err := e.work.Tree.Take()
		if err != nil {
			return nil, err
		}
		change, files, err := e.work.Tree.Diff(w.Base, now)
		if err != nil {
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
			turns := make([]turn, len(w.Messages))
			for i, m := range w.Messages {
				turns[i].User = limit(m, maxText)
			}
			if len(turns) > 0 {
				turns[len(turns)-1].Agent = limit(e.Answer, maxText)
			}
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
			return e.end(answer, w, closed)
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

// asks reports whether the agent ended with a question for the user.
func asks(answer string) bool {
	return strings.Contains(answer[max(0, len(answer)-1_000):], "?")
}

var (
	riskLine = regexp.MustCompile(`(?mi)^\W*risk:?\W*high`)
	riskPath = regexp.MustCompile(`(?i)(^|[/_.-])(migrations?|auth|security|permissions?|crypto|payments?|billing)([/_.-]|$)|\.sql$|^\.github/workflows/`)
)

// wanted limits the final check to risky changes, because it costs about as much as the change.
func wanted(answer string, files []string) bool {
	return os.Getenv("STACKRUDDER_CHECK") == "always" || riskLine.MatchString(answer) || slices.ContainsFunc(files, riskyFile)
}

// riskyFile is a path where a defect costs most: built in, or named by the user.
func riskyFile(file string) bool {
	return riskPath.MatchString(file) || matches("STACKRUDDER_RISK_PATHS", file)
}

// counted leaves out the files the user said never count for the check.
func counted(files []string) []string {
	return slices.DeleteFunc(slices.Clone(files), func(file string) bool { return matches("STACKRUDDER_IGNORE_PATHS", file) })
}

// matches reports whether file fits one of the comma-separated patterns in the variable:
// "dir/**" for everything under dir, "**/pattern" at any depth, otherwise a pattern for the
// whole path or for its name.
func matches(variable, file string) bool {
	for _, pattern := range strings.Split(os.Getenv(variable), ",") {
		pattern = strings.TrimSpace(pattern)
		if dir, ok := strings.CutSuffix(pattern, "/**"); ok && strings.HasPrefix(file, dir+"/") {
			return true
		}
		if whole, _ := path.Match(pattern, file); whole && pattern != "" {
			return true
		}
		if rest, ok := strings.CutPrefix(pattern, "**/"); ok { // path.Match has no "**": try each directory depth
			for at := file; ; {
				if m, _ := path.Match(rest, at); m {
					return true
				}
				_, after, more := strings.Cut(at, "/")
				if !more {
					break
				}
				at = after
			}
		}
		if name, _ := path.Match(pattern, path.Base(file)); name && pattern != "" {
			return true
		}
	}
	return false
}

// check runs the reviewer and turns its verdict into the hook's answer.
// whole is the change of tracked work at its end.
func (e session) check(turns []turn, change string, whole bool) (answer map[string]any, blocked bool, err error) {
	change = fit(change, maxChange)
	started := time.Now()
	v, cost, model, err := e.reviewAll(turns, change, whole)
	defer func() { answer, err = v.withLeft(answer, err) }()
	record := Record{Session: e.Session, Tree: v.tree, Outcome: v.Verdict, Reason: v.Reason, Notes: v.Notes, CostUSD: cost, Tokens: v.tokens, Seconds: time.Since(started).Seconds(), Model: model}
	if v.Verdict == "defect" {
		record.File, record.Command = v.File, v.Command
	}
	if err != nil {
		record.Outcome, record.Reason = "error", err.Error()
	} else if v.Verdict == "pass" && !v.looked { // a sandbox that denied everything is not a review
		record.Outcome = "unverified"
	}
	if err := e.receipt(&record); err != nil {
		return nil, false, err
	}
	notes := ""
	for _, n := range v.Notes[:min(len(v.Notes), 3)] {
		notes += "\n- " + sentences(n, 500)
	}
	if notes != "" {
		notes = notesHeader + notes
	}
	switch record.Outcome {
	case "pass":
		passed := note(fmt.Sprintf("an independent check found no defect (%.0f s, %s): %s", record.Seconds, record.Model, limit(v.Reason, 600)) + notes)
		if notes == "" { // the usual result needs no extra turn; the record keeps what it read
			return passed, false, nil
		}
		return report(passed), false, nil
	case "defect":
		body, err := json.Marshal(proof{File: v.File, Test: v.test, Command: v.Command, Tree: record.Tree})
		if err == nil {
			err = os.WriteFile(filepath.Join(e.dir, proofFile), body, 0o600)
		}
		if err != nil {
			return nil, false, err
		}
		return map[string]any{"decision": "block", "reason": v.handoff(), "systemMessage": "StackRudder: an independent check sent the change back with a failing test: " + v.Reason + notes}, true, nil
	case "unverified":
		return report(note("the independent check could not look at the code, because none of its commands or file reads succeeded, so this change is not verified: " + limit(v.Reason, 300))), false, nil
	case "unproven":
		return report(note("the independent check suspects a problem but could not prove it: " + v.Reason + notes)), false, nil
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
	return appendRecord(filepath.Join(e.logs, "checks.jsonl"), *r)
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
// Tree is the code it failed on.
type proof struct{ File, Test, Command, Tree string }

const proofFile = "proof.json"

const fixPrompt = `An engineer fixed a defect that the test in %s showed. You are in a disposable copy of the project with the fixed code and that test.

Run exactly this command once from the project root. Change no file and install nothing.
%s

Answer "pass" only if the proof test ran and passed. Otherwise answer "defect", with that file, that command, one sentence with the result and no notes.`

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
	if err := os.Remove(path); err != nil {
		return nil, err
	}
	var p proof
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, err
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
	run := lastRun(v.ran, p.Command)
	switch {
	case err != nil:
		record.Outcome, record.Reason = "error", err.Error()
	case run.command == "":
		record.Outcome, record.Reason = "error", "the test command was not run on its own"
	case v.Verdict == "pass" && run.confirmsPass():
		record.Outcome, record.Reason = "fixed", "the test that showed the defect passes"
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
		return note("the test that showed the defect passes on the fixed code."), nil
	case "not fixed":
		return map[string]any{"decision": "block", "systemMessage": "StackRudder: the test that showed the defect still fails after the fix.",
			"reason": fmt.Sprintf("The test that showed the defect, %s, still fails on your code.\n\nCommand: %s\nOutput:\n%s\n\n"+
				"Fix the cause and run it, or, if you judged that it asks for more than the user's request, stop again and tell the user that in one sentence. This reminder comes once.",
				p.File, p.Command, limit(run.output, 3_000))}, nil
	}
	return report(note("the test that showed the defect could not be run again: " + limit(record.Reason, 200))), nil
}

// agentFile holds a long message for the agent, so that the box the user sees stays short.
const agentFile = "for-agent.md"

// forAgent shortens what the user sees of a stop: Claude Code and Orca show the reason,
// which is written for the agent, so a long one moves to agentFile in the session's folder
// and the reason keeps one line per result and where to read the rest.
func (e session) forAgent(answer map[string]any) (map[string]any, error) {
	if answer == nil {
		return nil, nil
	}
	reason, ok := answer["reason"].(string)
	text, _ := answer["systemMessage"].(string)
	// A defect's reason is the failing test; its notes are only in the message, which the agent does not see.
	if _, notes, found := strings.Cut(text, notesHeader); ok && found && !strings.Contains(reason, notesHeader) {
		reason += "\n\n" + strings.TrimPrefix(notesHeader, "\n") + notes + "\n\n" + fixNotes
		answer["reason"] = reason
	}
	if !ok || len(reason) <= 400 {
		return answer, nil
	}
	headline := headlines(text)
	file := filepath.Join(e.dir, agentFile)
	if err := os.WriteFile(file, []byte(reason+"\n"), 0o600); err != nil {
		return nil, err
	}
	if headline == "" {
		first, _, _ := strings.Cut(reason, "\n")
		headline = "StackRudder: " + sentences(first, 200)
	}
	answer["reason"] = headline + "\n(For the agent: StackRudder's full message is in " + file + ". Read all of it and do what it says.)"
	return answer, nil
}

// headlines keeps of each result its first part, before the details, and counts the notes.
func headlines(text string) string {
	var lines []string
	notes := 0
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "StackRudder: "); ok {
			first, _, _ := strings.Cut(rest, ": ")
			lines = append(lines, "StackRudder: "+strings.TrimSuffix(first, "."))
		} else if strings.HasPrefix(line, "- ") {
			notes++
		} else if strings.HasPrefix(line, "StackRudder ") { // a line of its own, such as a copy left behind
			lines = append(lines, sentences(line, 200))
		}
	}
	if notes > 0 {
		lines = append(lines, fmt.Sprintf("StackRudder: %d notes on maintainability, for the agent to look at", notes))
	}
	return strings.Join(lines, "\n")
}

func note(text string) map[string]any {
	return map[string]any{"systemMessage": "StackRudder: " + text}
}

// sentences shortens s to whole sentences that fit in n bytes, or else cuts it.
func sentences(s string, n int) string {
	if len(s) <= n {
		return s
	}
	if end := strings.LastIndex(s[:n], ". "); end > 0 {
		return s[:end+1]
	}
	return limit(s, n)
}

func limit(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + " [...]"
}

// isCode leaves out files that no test can check.
var fileStart = regexp.MustCompile(`(?m)^diff --git `)

// fit shortens only the longest files of a change, usually generated ones, so that they
// do not push out the part that a person or an agent wrote.
func fit(change string, size int) string {
	if len(change) <= size {
		return change
	}
	var files []string
	starts := fileStart.FindAllStringIndex(change, -1)
	for i, start := range starts {
		end := len(change)
		if i+1 < len(starts) {
			end = starts[i+1][0]
		}
		files = append(files, change[start[0]:end])
	}
	share := size
	for total := size + 1; total > size; share /= 2 {
		total = 0
		for _, file := range files {
			total += min(len(file), share)
		}
		if total <= size {
			break
		}
	}
	var short strings.Builder
	for _, file := range files {
		if len(file) <= share {
			short.WriteString(file)
			continue
		}
		kept := strings.ToValidUTF8(file[:share], "")
		kept = kept[:strings.LastIndexByte(kept, '\n')+1]
		fmt.Fprintf(&short, "%s[%d more lines of this file's change are left out here; its current content is in the project]\n", kept, strings.Count(file[len(kept):], "\n"))
	}
	return short.String()
}

func isCode(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".mdx", ".txt", ".rst", ".adoc", ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".ico", ".pdf", ".lock":
		return false
	}
	return true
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
