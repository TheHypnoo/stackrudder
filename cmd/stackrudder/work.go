package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/launch"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

const workUsage = `Track a long request outside the conversation. Run it inside the project.

  stackrudder work start GOAL SUITE TASK CHECK [TASK CHECK]...
                                     begin, before the first edit
  stackrudder work show              everything: messages, tasks, notes
  stackrudder work add TASK CHECK    a new task, for example after a new requirement
  stackrudder work done N [HOW]      close a task; its check must have passed on the current code
  stackrudder work check             run SUITE, only in Codex
  stackrudder work drop N REASON     the user no longer wants it
  stackrudder work note TEXT         a decision or finding that the next session needs
  stackrudder work abandon REASON    stop tracking, when the user says so

Example: stackrudder work start 'Delete notes' 'go test ./...' \
           'Delete returns ErrNotFound for an unknown id' 'go test -run TestDelete .'

TASK is an observable result. CHECK is the command that proves it, and SUITE the one that
proves the whole work. Each is one plain command, without pipes or ";". Use '' as CHECK
only when no command can prove the task. In Codex, done and check run the command and record
the result. In Claude Code, run it yourself, on its own, in the foreground and in the
directory where you ran start: StackRudder sees the result. The user's messages are kept without your help.
When every task is closed and the whole check passed on the final code, an independent
reviewer looks at the complete change and the work ends by itself.`

// stackrudderHome holds tracked work and check records.
func stackrudderHome() (string, error) {
	if _, err := os.UserHomeDir(); err != nil && os.Getenv("STACKRUDDER_HOME") == "" {
		return "", err
	}
	return launch.RecordsDir(os.Environ()), nil
}

func runWork(args []string, out, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, workUsage)
		return 0
	}
	if err := workCommand(args[0], args[1:], out); err != nil {
		fmt.Fprintln(stderr, "work:", err)
		return 1
	}
	return 0
}

// sessionOf names the client's session that runs this command. It is empty outside of one,
// and when the hooks of the session do not run.
func sessionOf(home string) string {
	client, ok := adapters.Lookup(envOr(work.Client, "claude"))
	if !ok {
		return ""
	}
	id := os.Getenv(client.SessionID)
	dir, err := work.SessionDir(home, id)
	if err != nil {
		return ""
	}
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return id
}

func workCommand(name string, args []string, out io.Writer) error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	store, err := work.For(home, dir, sessionOf(home))
	if err != nil {
		return err
	}
	number := func() (int, error) {
		if len(args) == 0 {
			return 0, errors.New("a task number is required")
		}
		return strconv.Atoi(args[0])
	}
	rest := func(from int) string { return strings.TrimSpace(strings.Join(args[min(from, len(args)):], " ")) }
	switch name {
	case "start":
		if len(args) < 4 || len(args)%2 != 0 {
			return errors.New("expected: start GOAL SUITE TASK CHECK [TASK CHECK]..., each in quotes")
		}
		plan := work.Plan{Goal: args[0], Check: args[1]}
		for i := 2; i < len(args); i += 2 {
			plan.Tasks = append(plan.Tasks, work.Task{Title: args[i], Check: args[i+1]})
		}
		err = store.Start(plan)
	case "show":
	case "add":
		if len(args) != 2 {
			return errors.New("expected: add TASK CHECK, each in quotes")
		}
		err = store.Add(args[0], args[1])
	case "check":
		err = store.Check()
	case "done", "drop":
		var id int
		if id, err = number(); err != nil {
			return err
		}
		if name == "done" {
			var wait string
			if wait, err = store.Done(id, rest(1)); err == nil && wait != "" {
				fmt.Fprintln(out, wait)
				return nil
			}
		} else if rest(1) == "" {
			err = errors.New("a reason is required")
		} else {
			err = store.Drop(id, rest(1))
		}
	case "note":
		if rest(0) == "" {
			return errors.New("the text is missing")
		}
		err = store.Note(rest(0))
	case "abandon":
		if rest(0) == "" {
			return errors.New("a reason is required")
		}
		if err = store.Archive("abandoned: " + rest(0)); err == nil {
			fmt.Fprintln(out, "Tracking ended. StackRudder keeps the record only as a backup: if you have a memory tool, save there once the goal, the decisions and why the work stopped.")
		}
		return err
	default:
		return fmt.Errorf("unknown command %q\n\n%s", name, workUsage)
	}
	if err != nil {
		return err
	}
	w, err := store.Active()
	if err != nil {
		return err
	}
	if w == nil {
		fmt.Fprintln(out, "No tracked work in this project.")
		return nil
	}
	if name == "show" {
		fmt.Fprint(out, w.Text(false, store.Tree.Branch()))
		return nil
	}
	missing, err := store.Remaining(w)
	if err != nil {
		return err
	}
	if len(missing) == 0 {
		fmt.Fprintln(out, "Everything is closed and proven. Finish your answer to the user.")
		return nil
	}
	fmt.Fprintln(out, "Saved. Next:", missing[0])
	return nil
}

// runReview records the user's consent to the independent check of this session's change.
func runReview(mode string, out, stderr io.Writer) int {
	home, err := stackrudderHome()
	if err == nil {
		if id := sessionOf(home); id == "" {
			err = errors.New("run it from the agent of a StackRudder session in a Git project")
		} else {
			switch mode {
			case "status":
				var status string
				status, err = finish.ReviewStatus(home, id)
				if err == nil {
					fmt.Fprintln(out, status)
					return 0
				}
			case "--session":
				err = finish.AllowSession(home, id)
			default:
				err = finish.Approve(home, id)
			}
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, "review:", err)
		return 1
	}
	fmt.Fprintln(out, "Review requested, not started. It runs when you stop. End this turn now. Use stackrudder review status to check progress later.")
	return 0
}

// runStatus prints StackRudder's line of Claude's status line. A failure prints nothing:
// the status line is no place for errors.
func runStatus(in io.Reader, out io.Writer) int {
	if home, err := stackrudderHome(); err == nil {
		_ = finish.Status(home, in, out)
	}
	return 0
}
