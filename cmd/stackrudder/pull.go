package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/settings"
	"github.com/TheHypnoo/stackrudder/internal/snapshot"
	"github.com/TheHypnoo/stackrudder/internal/work"
)

// runReviewPull reviews a pull request and prints the result. It works in a terminal and
// in a session, and exits with 0 only when the review passed.
func runReviewPull(pr string, trust bool, out, stderr io.Writer) int {
	outcome, err := reviewPull(pr, trust, out, stderr)
	if err != nil {
		fmt.Fprintln(stderr, "review:", err)
		return 1
	}
	if outcome != "pass" {
		return 1
	}
	return 0
}

var readsFiles = runtime.GOOS == "windows" // there Codex cannot hide the user's files; replaced by tests

// strange refuses a pull request by somebody else where its code could read the user's files.
func strange(p pull) error {
	if !readsFiles {
		return nil
	}
	me, err := gh("api", "user", "--jq", ".login", "--hostname", strings.Split(p.URL, "/")[2])
	if login := strings.TrimSpace(string(me)); err == nil && login != "" && strings.EqualFold(login, p.Author.Login) {
		return nil
	}
	whose := "not by you"
	if err != nil {
		whose = fmt.Sprintf("and gh could not tell whether that is you (%v)", err)
	}
	return fmt.Errorf("%s is by %q, %s. On Windows its code could read your files while it is reviewed. Nothing ran. Review it on macOS or Linux, or, only if the user trusts that code, run: stackrudder review %s --trust", p.URL, p.Author.Login, whose, p.URL)
}

func reviewPull(pr string, trust bool, out, stderr io.Writer) (string, error) {
	home, err := stackrudderHome()
	if err != nil {
		return "", err
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root, err := snapshot.Root(dir)
	if err != nil {
		return "", err
	}
	if os.Getenv(work.Client) == "" { // in a terminal, where the clients may be links to this program
		if err := settings.Apply(home, root); err != nil {
			return "", err
		}
		client := "claude"
		if _, err := realClient(client); err != nil {
			client = "codex"
		}
		if err := os.Setenv(work.Client, client); err != nil {
			return "", err
		}
	}
	if _, err := exec.LookPath("gh"); err != nil {
		return "", errors.New("the GitHub CLI, gh, is required")
	}
	p, err := viewPull(pr)
	if err != nil {
		return "", err
	}
	if !trust {
		if err := strange(p); err != nil {
			return "", err
		}
	}
	fmt.Fprintf(stderr, "Reviewing %s at %.10s in a separate copy. It can take from 2 to 40 minutes and uses your quota.\n", p.URL, p.Commit)
	r, text, err := finish.ReviewPull(home, dir, finish.Pull{URL: p.URL, Title: p.Title, Body: p.Body, Base: p.Base, Commit: p.Commit})
	if text != "" {
		fmt.Fprintln(out, text)
	}
	return r.Outcome, err
}
