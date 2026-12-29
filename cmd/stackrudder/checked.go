package main

import (
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/tui"
)

// runChecked says whether the last check of exactly the files of a commit passed, so that
// whoever merges it can rely on the check and not on what the agent reported.
func runChecked(args []string, out, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: stackrudder checked REV")
		return 2
	}
	tree, err := exec.Command("git", "rev-parse", "--verify", "--quiet", args[0]+"^{tree}").Output()
	if err != nil {
		fmt.Fprintf(stderr, "checked: %s is not a commit here\n", args[0])
		return 2
	}
	home, err := stackrudderHome()
	if err != nil {
		fmt.Fprintln(stderr, "checked:", err)
		return 1
	}
	records, err := tui.Checks(home)
	if err != nil {
		fmt.Fprintln(stderr, "checked:", err)
		return 1
	}
	want := strings.TrimSpace(string(tree))
	for _, r := range records { // newest first
		if r.Tree != want {
			continue
		}
		if r.Partial {
			fmt.Fprintf(out, "partial %s: final review still required\n", r.Outcome)
			return 1
		}
		fmt.Fprintf(out, "%s: %s (%s)\n", r.Outcome, r.Reason, r.Model)
		if r.Outcome == "pass" || r.Outcome == "fixed" {
			return 0
		}
		return 1
	}
	fmt.Fprintln(out, "no check covered exactly these files")
	return 1
}
