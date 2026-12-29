package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/pilot"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func main() {
	// Under the name of a client, through a link, this program is that client for programs
	// that run it by name.
	if name := filepath.Base(os.Args[0]); name == "claude" || name == "codex" {
		os.Exit(run(append([]string{name}, os.Args[1:]...), os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) == 1 && interactive() {
		os.Exit(runUI())
	}
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `Usage: stackrudder                (in a terminal: sessions, work, checks and setup)
       stackrudder (claude|codex) [CLIENT ARGUMENTS...]
       stackrudder install [--servers] | stackrudder uninstall
       stackrudder claude --with SERVER[,SERVER...] [CLIENT ARGUMENTS...]
       stackrudder mcp [--write] SERVER REQUEST
       stackrudder worker INSTRUCTIONS   (inside a session: hand a decided change to the other client)
       stackrudder work (start|show|add|done|drop|note|abandon)
       stackrudder review                (inside a session: check the risky change when the agent stops)
       stackrudder review --session      (the same, and check later risky changes of the session without asking)
       stackrudder set [--project] [NAME VALUE]
       stackrudder doctor                (what stops a session from working)
       stackrudder usage [DAYS]          (how the sessions of the last days went, 7 by default)
       stackrudder checked REV           (whether the last check of exactly that commit's files passed)
       stackrudder replay [--summary] < events.json
       stackrudder compare < trials.json
       stackrudder plan < request.json
       stackrudder collect request.json < events.jsonl
       stackrudder session init DIR LIMIT
       stackrudder session status DIR
       stackrudder run (--live|--live-write) DIR WORKSPACE < request.json
       stackrudder route < workflow.json
       stackrudder check WORKSPACE < checks.json
       stackrudder pilot (prepare|verify) DIR MODEL EFFORT [--advanced PROVIDER MODE]
       stackrudder pilot (plan|collect) TASK CLIENT MODEL EFFORT [--provider codex|claude]
       stackrudder pilot collect TASK CLIENT MODEL EFFORT --advanced PROVIDER MODE < captures.json
       stackrudder pilot forecast (trace|retry|batch|all)
       stackrudder pilot handoff < previous-answer.txt
Handoff prints bounded evidence for the next process. Treat its output as sensitive.
Forecast separates planned processes from the sum of cell ceilings; neither enforces provider limits.
Advanced modes: direct or orchestrated (adaptive-v5). Historical imports: fixed-v1, adaptive-v2, adaptive-v3, adaptive-v4.
       stackrudder pilot audit reviewer-v5 PROVIDER --tests passed|failed|missing < capture
       stackrudder pilot audit (TASK|reviewer) PROVIDER < events.jsonl
Reviewer audit reports a verdict category and reason, not the explanation text.
Audit final answer and citation evidence offline without emitting message text.
Plan prints an invocation only; collect reads JSONL from stdin.
       stackrudder observe < events.jsonl
       stackrudder session init-db DIR LIMIT
       stackrudder session history DIR
       stackrudder workflow (--live|--live-write) DIR WORKSPACE < workflow.json
       stackrudder bench run --live DIR GENTLE_FILE MODEL EFFORT REPEATS CAP_USD [--tasks DIR] [--arm ARM[,ARM...]] [TASK...]
       stackrudder bench report < results.jsonl
Bench run starts Claude Code three times per task and consumes quota; the cap applies to each run.
Claude and codex start that client with the StackRudder profile and change none of its files.
Claude starts without your MCP servers loaded; --with loads the ones you name. Mcp asks one
of them through a cheap Claude helper that can only read, and consumes quota; with --write
the helper may change things through that server, and the session asks you first.
Run and workflow also start Codex. Use --live for lookup or --live-write for edits.
Route previews the workflow. Workflow reserves all steps in a SQLite session before launch.
Check validates local files from a JSON array with no provider or session.
Plan a terminal invocation without launching it, or collect one Codex turn.
Compare three offline trials with matching controls; no agents are launched.
Optional measurements show quality, token usage and StackRudder minus each baseline.
Read a JSON array of synthetic launches and responses; write a JSON report.
  --summary  Show evidence coverage and model mismatches instead of individual launches.`

func run(args []string, in io.Reader, out, stderr io.Writer) int {
	if len(args) == 2 && args[0] == "hook" {
		return runHook(args[1], in, out, stderr)
	}
	if len(args) > 0 && (args[0] == "install" || args[0] == "uninstall") {
		return runInstall(args, out, stderr)
	}
	if len(args) > 0 && args[0] == "work" {
		return runWork(args[1:], out, stderr)
	}
	if len(args) == 1 && args[0] == "doctor" {
		return runDoctor(out)
	}
	if len(args) > 0 && args[0] == "set" {
		return runSet(args[1:], out, stderr)
	}
	if len(args) > 0 && args[0] == "usage" {
		return runUsage(args[1:], out, stderr)
	}
	if len(args) > 0 && args[0] == "checked" {
		return runChecked(args[1:], out, stderr)
	}
	if len(args) == 1 && args[0] == "review" {
		return runReview(false, out, stderr)
	}
	if len(args) == 2 && args[0] == "review" && args[1] == "--session" {
		return runReview(true, out, stderr)
	}
	if len(args) == 1 && args[0] == "status" { // Claude's status line runs it
		return runStatus(in, out)
	}
	if len(args) == 3 && args[0] == "mcp" {
		return askServer(args[1], args[2], false, out, stderr)
	}
	if len(args) == 4 && args[0] == "mcp" && args[1] == "--write" {
		return askServer(args[2], args[3], true, out, stderr)
	}
	if len(args) == 2 && args[0] == "worker" {
		return runWorker(args[1], out, stderr)
	}
	if len(args) > 0 && args[0] == "bench" {
		return runBench(args[1:], in, out, stderr)
	}
	if len(args) > 0 && (args[0] == "claude" || args[0] == "codex") {
		fmt.Fprintf(stderr, "%s: %v\n", args[0], start(args[0], args[1:])) // returns only on failure
		return 1
	}
	if len(args) == 6 && args[0] == "pilot" && args[1] == "audit" && args[2] == "reviewer-v5" && args[4] == "--tests" {
		result, err := pilot.AuditReview(args[3], args[5], in)
		if err == nil {
			err = json.NewEncoder(out).Encode(result)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if len(args) == 2 && args[0] == "pilot" && args[1] == "handoff" {
		const limit = 8 << 20
		body, err := io.ReadAll(io.LimitReader(in, limit+1))
		if err != nil || len(body) > limit || len(bytes.TrimSpace(body)) == 0 {
			fmt.Fprintln(stderr, "pilot: expected a nonempty answer of at most 8 MiB")
			return 1
		}
		data, clipped := orchestration.Handoff(strings.TrimSpace(string(body)))
		if err := json.NewEncoder(out).Encode(struct {
			Evidence json.RawMessage `json:"evidence"`
			Clipped  bool            `json:"clipped"`
		}{data, clipped}); err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if len(args) == 3 && args[0] == "pilot" && args[1] == "forecast" {
		result, err := pilot.Estimate(args[2])
		if err == nil {
			err = json.NewEncoder(out).Encode(result)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if len(args) == 4 && args[0] == "pilot" && args[1] == "audit" {
		result, err := pilot.Audit(args[2], args[3], in)
		if err == nil {
			err = json.NewEncoder(out).Encode(result)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if len(args) == 9 && args[0] == "pilot" && args[1] == "collect" && args[6] == "--advanced" {
		trial, err := pilot.CollectAdvanced(args[2], args[3], args[4], args[5], args[7], args[8], in)
		if err == nil {
			err = json.NewEncoder(out).Encode(trial)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if (len(args) == 6 || len(args) == 8 && args[6] == "--provider") && args[0] == "pilot" && (args[1] == "collect" || args[1] == "plan") {
		provider := "codex"
		if len(args) == 8 {
			provider = args[7]
		}
		var trial any
		var err error
		if args[1] == "plan" {
			trial, err = pilot.Plan(args[2], args[3], args[4], args[5], provider)
		} else {
			trial, err = pilot.Collect(args[2], args[3], args[4], args[5], provider, in)
		}
		if err == nil {
			err = json.NewEncoder(out).Encode(trial)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if (len(args) == 5 || len(args) == 8 && args[5] == "--advanced") && args[0] == "pilot" && (args[1] == "prepare" || args[1] == "verify") {
		var provider, mode string
		if len(args) == 8 {
			provider, mode = args[6], args[7]
			if provider == "" || mode == "" {
				fmt.Fprintln(stderr, usage)
				return 2
			}
		}
		order, err := pilot.Matrix(args[2], args[3], args[4], args[1] == "prepare", provider, mode)
		if err == nil {
			err = json.NewEncoder(out).Encode(order)
		}
		if err != nil {
			fmt.Fprintln(stderr, "pilot:", err)
			return 1
		}
		return 0
	}
	if (len(args) == 2 && args[0] == "check") || (len(args) == 1 && (args[0] == "route" || args[0] == "observe")) || (len(args) == 4 && args[0] == "workflow" && (args[1] == "--live" || args[1] == "--live-write")) {
		if err := workflow(args, in, out); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", args[0], err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "session" {
		if err := sessionCommand(args, out); err != nil {
			fmt.Fprintln(stderr, "session:", err)
			return 1
		}
		return 0
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if (len(args) == 4 && args[0] == "run" && (args[1] == "--live" || args[1] == "--live-write")) || (len(args) == 1 && args[0] == "plan") || (len(args) == 2 && args[0] == "collect") {
		if err := terminal(args, in, out); err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", args[0], err)
			return 1
		}
		return 0
	}
	if len(args) == 1 && args[0] == "compare" {
		if err := compare(in, out); err != nil {
			fmt.Fprintln(stderr, "compare:", err)
			return 1
		}
		return 0
	}
	summary := len(args) == 2 && args[1] == "--summary"
	if (len(args) != 1 && !summary) || args[0] != "replay" {
		fmt.Fprintln(stderr, usage)
		return 2
	}
	if err := report(in, out, summary); err != nil {
		fmt.Fprintln(stderr, "replay:", err)
		return 1
	}
	return 0
}

func compare(in io.Reader, out io.Writer) error {
	var trials []replay.Trial
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&trials); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after trial array")
	}
	comparison, err := replay.Compare(trials)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(comparison)
}

func report(in io.Reader, out io.Writer, summary bool) error {
	var events []replay.Event
	dec := json.NewDecoder(in)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&events); err != nil {
		return err
	}
	if events == nil {
		return fmt.Errorf("expected an array of events")
	}
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("unexpected data after event array")
	}
	results, err := replay.Run(events)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	if summary {
		return enc.Encode(replay.Summarize(results))
	}
	return enc.Encode(results)
}
