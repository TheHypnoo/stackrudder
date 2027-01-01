package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/system"
)

const mergeUsage = `Merge a pull request once its CI passes, after the user approved merging that commit.

  stackrudder merge PR COMMIT [--merge|--squash|--rebase]
                                   wait in the background, even after the session closes
  stackrudder merge                list what waits and how the last ones ended
  stackrudder merge --cancel PR    stop waiting

It merges only COMMIT: a later push ends the wait. It never merges when a check fails or
when no check ran, and it stops after 3 hours.`

// How often the CI is asked, how long a pull request may have no check that ran and how long
// the wait lasts. Variables only for tests.
var mergeEvery, mergeNoChecks, mergeLimit = 30 * time.Second, 5 * time.Minute, 3 * time.Hour

// merging is one approved merge, kept in merges/ as long as its result may interest.
type merging struct {
	URL, Commit, Method string
	Status              string // waiting, merged or not merged
	Reason              string `json:",omitempty"`
	Pid                 int
	At                  time.Time
}

const waiting = "waiting"

var pullURL = regexp.MustCompile(`^https://[^/]+/([^/]+/[^/]+)/pull/(\d+)$`)

func (m merging) name() string {
	return pullURL.ReplaceAllString(m.URL, "$1#$2")
}

// file is one per pull request and commit, so that an older wait never writes over a newer one.
func (m merging) file(home string) string {
	name := strings.NewReplacer("/", "_", ":", "_").Replace(strings.TrimPrefix(m.URL, "https://"))
	return filepath.Join(home, "merges", name+"_"+m.Commit+".json")
}

func (m merging) save(home string) error {
	body, err := json.Marshal(m)
	if err != nil {
		return err
	}
	file := m.file(home)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(file+".new", body, 0o600); err != nil {
		return err
	}
	return system.Rename(file+".new", file)
}

func runMerge(args []string, out, stderr io.Writer) int {
	home, err := stackrudderHome()
	switch {
	case err != nil:
	case len(args) == 0:
		err = listMerges(home, out)
	case args[0] == "help" || args[0] == "--help" || args[0] == "-h":
		fmt.Fprintln(out, mergeUsage)
	case len(args) == 2 && args[0] == "--cancel":
		err = cancelMerge(home, args[1], out)
	case len(args) == 2 && args[0] == "--wait": // the process that startMerge leaves behind
		err = waitMerge(home, args[1])
	case len(args) == 2:
		err = startMerge(home, args[0], args[1], "--merge", out)
	case len(args) == 3 && slices.Contains([]string{"--merge", "--squash", "--rebase"}, args[2]):
		err = startMerge(home, args[0], args[1], args[2], out)
	default:
		err = errors.New("unexpected arguments\n\n" + mergeUsage)
	}
	if err != nil {
		fmt.Fprintln(stderr, "merge:", err)
		return 1
	}
	return 0
}

type pull struct {
	URL, State, Title, Body string
	Commit                  string `json:"headRefOid"`
	Base                    string `json:"baseRefOid"`
	Draft                   bool   `json:"isDraft"`
	Author                  struct{ Login string }
}

func gh(args ...string) ([]byte, error) {
	out, err := exec.Command("gh", args...).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		err = fmt.Errorf("gh: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	return out, err
}

func viewPull(pr string) (p pull, err error) {
	if strings.HasPrefix(pr, "-") {
		return p, fmt.Errorf("%q is not a pull request", pr)
	}
	body, err := gh("pr", "view", pr, "--json", "url,state,title,body,headRefOid,baseRefOid,isDraft,author")
	if err != nil {
		return p, err
	}
	if err := json.Unmarshal(body, &p); err != nil {
		return p, err
	}
	if !pullURL.MatchString(p.URL) || p.Commit == "" {
		return p, fmt.Errorf("unexpected answer from gh: %s", body)
	}
	return p, nil
}

var commitName = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

func startMerge(home, pr, commit, method string, out io.Writer) error {
	if !commitName.MatchString(commit) {
		return fmt.Errorf("%q is not a commit: give the one the user approved, at least 7 digits", commit)
	}
	p, err := viewPull(pr)
	if err != nil {
		return err
	}
	switch {
	case !strings.HasPrefix(p.Commit, commit):
		return fmt.Errorf("the pull request is at %.10s, not at %s: ask the user again about what it holds now", p.Commit, commit)
	case p.State != "OPEN":
		return fmt.Errorf("the pull request is %s", strings.ToLower(p.State))
	case p.Draft:
		return errors.New("the pull request is a draft")
	}
	self, err := finish.Self()
	if err != nil {
		return err
	}
	m := merging{URL: p.URL, Commit: p.Commit, Method: method, Status: waiting, At: time.Now()}
	if old, err := readMerge(m.file(home)); err == nil && old.active() {
		return fmt.Errorf("%s already waits for this commit", m.name())
	}
	if err := m.save(home); err != nil {
		return err
	}
	cmd := exec.Command(self, "merge", "--wait", m.file(home))
	cmd.Dir = home // the checkout may be removed meanwhile
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return errors.Join(err, os.Remove(m.file(home)))
	}
	fmt.Fprintf(out, "StackRudder waits for the CI of %s and merges %.10s if it passes, even if this session closes. The user gets a desktop notification; `stackrudder merge` shows the result and `stackrudder merge --cancel %s` stops it.\n", m.name(), m.Commit, m.URL)
	return cmd.Process.Release()
}

func readMerge(file string) (m merging, err error) {
	body, err := system.ReadFile(file)
	if err != nil {
		return m, err
	}
	return m, json.Unmarshal(body, &m)
}

// active reports whether a process still waits. One that has just started has
// not said so yet, and after a restart its number may belong to another program.
func (m merging) active() bool {
	return m.Status == waiting && time.Since(m.At) < mergeLimit+time.Hour && (m.Pid != 0 && system.Alive(m.Pid) || m.Pid == 0 && time.Since(m.At) < time.Minute)
}

func waitMerge(home, file string) error {
	m, err := readMerge(file)
	if err != nil {
		return err
	}
	m.Pid = os.Getpid()
	if err := m.save(home); err != nil {
		return err
	}
	err = m.wait(file)
	if errors.Is(err, fs.ErrNotExist) { // cancelled
		return nil
	}
	m.Status = "merged"
	if err != nil {
		m.Status, m.Reason = "not merged", err.Error()
	}
	m.At = time.Now()
	notify("StackRudder: "+m.name()+" "+m.Status, m.Reason)
	return m.save(home)
}

// wait merges the commit once its checks passed twice in a row, since a workflow can add its
// checks after another one ended. An error is the reason it did not merge.
func (m merging) wait(file string) error {
	started, passed := time.Now(), 0
	var last error
	for ; time.Since(started) < mergeLimit; time.Sleep(mergeEvery) {
		if _, err := os.Stat(file); err != nil { // the user cancelled it
			return err
		}
		p, err := viewPull(m.URL)
		if err != nil { // the network may come back
			passed, last = 0, err
			continue
		}
		switch {
		case p.State == "MERGED" && p.Commit == m.Commit:
			return nil
		case p.State != "OPEN":
			return fmt.Errorf("the pull request is %s", strings.ToLower(p.State))
		case p.Commit != m.Commit:
			return fmt.Errorf("it has new commits after %.10s, the one approved", m.Commit)
		}
		checks, err := pullChecks(m.URL)
		if err != nil {
			passed, last = 0, err
			continue
		}
		last = nil
		pending, ran := false, false
		for _, c := range checks {
			switch c.Bucket {
			case "pass":
				ran = true
			case "skipping":
			case "pending":
				pending = true
			default:
				return fmt.Errorf("the check %q ended as %s", c.Name, c.Bucket)
			}
		}
		switch {
		case !ran && !pending && time.Since(started) > mergeNoChecks:
			return errors.New("no check ran on it")
		case !ran || pending:
			passed = 0
			continue
		}
		if passed++; passed < 2 {
			continue
		}
		if _, err := os.Stat(file); err != nil { // reading the CI took a moment
			return err
		}
		_, err = gh("pr", "merge", m.URL, m.Method, "--match-head-commit", m.Commit)
		if p, seen := viewPull(m.URL); seen == nil && p.State == "MERGED" {
			return nil // even if the answer was lost
		} else if err == nil {
			return errors.New("GitHub accepted it but has not merged it yet, as with a merge queue")
		}
		return err
	}
	if last != nil {
		return fmt.Errorf("the CI could not be read for %s: %w", mergeLimit, last)
	}
	return fmt.Errorf("the CI did not end in %s", mergeLimit)
}

type pullCheck struct{ Name, Bucket string }

// pullChecks reads the checks of the newest commit. gh fails when one failed or is pending,
// and when there is none yet.
func pullChecks(url string) (checks []pullCheck, err error) {
	body, err := gh("pr", "checks", url, "--json", "name,bucket")
	if err != nil && strings.Contains(err.Error(), "no checks reported") {
		return nil, nil
	}
	if json.Unmarshal(body, &checks) == nil {
		return checks, nil
	}
	return nil, errors.Join(errors.New("gh did not list the checks"), err)
}

func merges(home string) ([]merging, error) {
	files, err := filepath.Glob(filepath.Join(home, "merges", "*.json"))
	if err != nil {
		return nil, err
	}
	var all []merging
	for _, file := range files {
		m, err := readMerge(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue // cancelled meanwhile
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
		all = append(all, m)
	}
	slices.SortFunc(all, func(a, b merging) int { return b.At.Compare(a.At) })
	return all, nil
}

func listMerges(home string, out io.Writer) error {
	all, err := merges(home)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Fprintln(out, "No merge waits. See stackrudder merge --help.")
	}
	for _, m := range all[:min(len(all), 10)] {
		status := m.Status
		if status == waiting && !m.active() {
			status = "not merged: the wait was interrupted, for example by a restart"
		} else if m.Reason != "" {
			status += ": " + m.Reason
		}
		fmt.Fprintf(out, "%s  %s at %.10s  %s\n", m.At.Local().Format("Jan 2 15:04"), m.name(), m.Commit, status)
	}
	return nil
}

// cancelMerge removes the record, which the process that waits looks for before it merges.
func cancelMerge(home, pr string, out io.Writer) error {
	all, err := merges(home)
	if err != nil {
		return err
	}
	all = slices.DeleteFunc(all, func(m merging) bool {
		return m.Status != waiting || m.URL != pr && !strings.HasSuffix(m.URL, "/pull/"+pr) && m.name() != pr
	})
	if len(all) == 0 {
		return fmt.Errorf("no merge of %s waits", pr)
	}
	for _, m := range all {
		if m.URL != all[0].URL {
			return fmt.Errorf("%s is in more than one repository: say %s or %s", pr, all[0].name(), m.name())
		}
	}
	for _, m := range all {
		if err := os.Remove(m.file(home)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		fmt.Fprintf(out, "%s will not be merged by StackRudder.\n", m.name())
	}
	return nil
}
