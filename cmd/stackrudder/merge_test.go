package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

const approved = "1111111111111111111111111111111111111111"

// fakeGitHub is a gh that answers with the files state, commit and checks of dir, and writes
// down each merge. checks holds one line per answer; the last one stays.
func fakeGitHub(t *testing.T) (dir string) {
	t.Helper()
	dir = t.TempDir()
	at := filepath.ToSlash(dir)
	fake.Program(t, dir, "gh", `cd '`+at+`'
case "$2" in
view) printf '{"url":"https://github.com/o/r/pull/7","state":"%s","headRefOid":"%s","isDraft":false,"author":{"login":"%s"}}' "$(cat state)" "$(cat commit)" "$(cat author)" ;;
user) cat me; [ -n "$(cat me)" ] ;;
checks) line=$(head -n 1 checks); [ "$(wc -l < checks)" -gt 1 ] && { sed 1d checks > rest; mv rest checks; }
  [ "$line" = none ] && { echo "no checks reported on the 'b' branch" >&2; exit 1; }
  echo "$line"; case "$line" in *pending*) exit 8 ;; *fail*) exit 1 ;; esac ;;
merge) echo "$@" >> merged; echo MERGED > state ;;
esac`)
	t.Setenv("STACKRUDDER_HOME", filepath.Join(dir, "home"))
	fake.Path(t, dir)
	put(t, dir, "state", "OPEN")
	put(t, dir, "commit", approved)
	put(t, dir, "author", "me")
	put(t, dir, "me", "me")
	return dir
}

func put(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

const (
	green   = `[{"name":"test","bucket":"pass"},{"name":"extra","bucket":"skipping"}]`
	running = `[{"name":"test","bucket":"pending"}]`
	red     = `[{"name":"lint","bucket":"pass"},{"name":"test","bucket":"fail"}]`
)

func TestMergeOnlyWhatWasApprovedAndPassed(t *testing.T) {
	every, none, limit, show := mergeEvery, mergeNoChecks, mergeLimit, notify
	t.Cleanup(func() { mergeEvery, mergeNoChecks, mergeLimit, notify = every, none, limit, show })
	mergeEvery, mergeNoChecks = time.Millisecond, 0
	for name, tc := range map[string]struct {
		checks, state, commit string
		merged                bool
		says                  string
	}{
		"passes":            {checks: running + "\n" + green, merged: true, says: "merged"},
		"fails":             {checks: running + "\n" + red, says: `not merged: the check "test" ended as fail`},
		"late failure":      {checks: green + "\n" + red, says: "ended as fail"},
		"cancelled check":   {checks: `[{"name":"test","bucket":"cancel"}]`, says: "ended as cancel"},
		"no checks":         {checks: "none", says: "no check ran"},
		"all skipped":       {checks: `[{"name":"test","bucket":"skipping"}]`, says: "no check ran"},
		"new commit":        {checks: green, commit: strings.Repeat("2", 40), says: "new commits after 1111111111"},
		"closed":            {checks: green, state: "CLOSED", says: "the pull request is closed"},
		"merged by someone": {checks: green, state: "MERGED", says: "merged"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fakeGitHub(t)
			mergeLimit = time.Minute
			put(t, dir, "checks", tc.checks)
			if tc.state != "" {
				put(t, dir, "state", tc.state)
			}
			if tc.commit != "" {
				put(t, dir, "commit", tc.commit)
			}
			told := ""
			notify = func(title, text string) { told = title + ": " + text }
			home := filepath.Join(dir, "home")
			m := merging{URL: "https://github.com/o/r/pull/7", Commit: approved, Method: "--squash", Status: waiting, At: time.Now()}
			if err := m.save(home); err != nil {
				t.Fatal(err)
			}
			if err := waitMerge(home, m.file(home)); err != nil {
				t.Fatal(err)
			}
			calls, _ := os.ReadFile(filepath.Join(dir, "merged"))
			if got := strings.Contains(string(calls), "--squash --match-head-commit "+approved); got != tc.merged {
				t.Errorf("merged: %t, want %t: %s", got, tc.merged, calls)
			}
			var out bytes.Buffer
			run([]string{"merge"}, nil, &out, &out)
			if !strings.Contains(out.String(), tc.says) || !strings.Contains(told, "o/r#7") {
				t.Errorf("list %q, notification %q; want %q", out.String(), told, tc.says)
			}
		})
	}
}

func TestMergeRefusesAnotherCommit(t *testing.T) {
	dir := fakeGitHub(t)
	for _, args := range [][]string{{"merge", "7", "2222222"}, {"merge", "7", "HEAD"}, {"merge", "7", "111"}, {"merge", "--admin", approved}, {"merge", "7", approved, "--admin"}} {
		var out bytes.Buffer
		if run(args, nil, &out, &out) == 0 {
			t.Errorf("%v accepted: %s", args, out.String())
		}
	}
	if files, _ := filepath.Glob(filepath.Join(dir, "home", "merges", "*")); len(files) > 0 {
		t.Errorf("left %v", files)
	}
}

// The command ends at once and its wait goes on by itself; cancelling stops it.
func TestMergeWaitsOnItsOwn(t *testing.T) {
	binary := buildStackRudder(t, t.TempDir())
	dir := fakeGitHub(t)
	put(t, dir, "checks", running)
	stackrudder := func(args ...string) string {
		t.Helper()
		out, err := exec.Command(binary, args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
		return string(out)
	}
	stackrudder("merge", "7", approved[:10])
	var m merging
	for until := time.Now().Add(20 * time.Second); m.Pid == 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatal("nothing waits")
		}
		all, _ := merges(filepath.Join(dir, "home"))
		if len(all) == 1 {
			m = all[0]
		}
	}
	t.Cleanup(func() { // it sleeps between two looks
		if p, err := os.FindProcess(m.Pid); err == nil {
			_ = p.Kill()
			_, _ = p.Wait()
		}
	})
	if !m.active() || m.Pid == os.Getpid() {
		t.Errorf("not waiting: %+v", m)
	}
	if out, err := exec.Command(binary, "merge", "7", approved).CombinedOutput(); err == nil {
		t.Errorf("a second wait started: %s", out)
	}
	if out := stackrudder("merge", "--cancel", "7"); !strings.Contains(out, "will not be merged") {
		t.Error(out)
	}
	if out := stackrudder("merge"); !strings.Contains(out, "No merge waits") {
		t.Error(out)
	}
}

func TestMergeCancelledBeforeItMerges(t *testing.T) {
	every := mergeEvery
	t.Cleanup(func() { mergeEvery = every })
	mergeEvery = time.Millisecond
	dir := fakeGitHub(t)
	put(t, dir, "checks", green)
	m := merging{URL: "https://github.com/o/r/pull/7", Commit: approved, Method: "--merge"}
	if err := m.wait(filepath.Join(dir, "gone")); !os.IsNotExist(err) {
		t.Errorf("got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "merged")); err == nil {
		t.Error("merged after it was cancelled")
	}
}

// The same number in two repositories is not enough to know which merge to stop.
func TestMergeCancelNeedsOnePullRequest(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	for _, repository := range []string{"o/r", "o/other"} {
		m := merging{URL: "https://github.com/" + repository + "/pull/7", Commit: approved, Method: "--merge", Status: waiting, At: time.Now()}
		if err := m.save(home); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if run([]string{"merge", "--cancel", "7"}, nil, &out, &out) == 0 || !strings.Contains(out.String(), "o/other#7") {
		t.Errorf("cancelled both: %s", out.String())
	}
	if code := run([]string{"merge", "--cancel", "o/r#7"}, nil, &out, &out); code != 0 {
		t.Error(out.String())
	}
	if left, err := merges(home); err != nil || len(left) != 1 || left[0].name() != "o/other#7" {
		t.Errorf("left %+v, %v", left, err)
	}
}
