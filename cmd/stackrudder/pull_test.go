package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReviewPullRefusesAnUnknownOne(t *testing.T) {
	dir := fakeGitHub(t)
	put(t, dir, "commit", "") // gh found nothing it can review
	repo := t.TempDir()
	t.Chdir(repo)
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	t.Setenv("STACKRUDDER_CLIENT", "claude")
	var out bytes.Buffer
	if run([]string{"review", "7"}, nil, &out, &out) == 0 || !strings.Contains(out.String(), "unexpected answer from gh") {
		t.Error(out.String())
	}
}

// Where the code could read the user's files, somebody else's needs --trust.
func TestReviewPullOfSomebodyElse(t *testing.T) {
	was := readsFiles
	t.Cleanup(func() { readsFiles = was })
	for name, tc := range map[string]struct {
		reads      bool
		author, me string
		args       []string
		starts     bool
	}{
		"somebody else":         {reads: true, author: "stranger", me: "me"},
		"trusted":               {reads: true, author: "stranger", me: "me", args: []string{"--trust"}, starts: true},
		"own":                   {reads: true, author: "Me", me: "me", starts: true},
		"unknown user":          {reads: true, author: "me", me: ""},
		"nobody known":          {reads: true},
		"files out of reach":    {author: "stranger", me: "me", starts: true},
		"not the option's name": {reads: true, author: "stranger", me: "me", args: []string{"--yes"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := fakeGitHub(t)
			put(t, dir, "author", tc.author)
			put(t, dir, "me", tc.me)
			readsFiles = tc.reads
			repo := t.TempDir()
			t.Chdir(repo)
			// The remote does not exist, so a review that starts ends before any client runs.
			for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", filepath.ToSlash(filepath.Join(dir, "o", "r"))}} {
				if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
					t.Fatalf("%v %s", err, out)
				}
			}
			t.Setenv("STACKRUDDER_CLIENT", "codex")
			var out bytes.Buffer
			if run(append([]string{"review", "7"}, tc.args...), nil, &out, &out) == 0 {
				t.Error("it passed")
			}
			if got := strings.Contains(out.String(), "Reviewing https"); got != tc.starts {
				t.Errorf("started: %t, want %t: %s", got, tc.starts, out.String())
			}
			if refused := tc.args == nil && !tc.starts; refused && !strings.Contains(out.String(), "pull/7 --trust") {
				t.Errorf("it does not say how to go on: %s", out.String())
			} else if refused && strings.Contains(out.String(), "not by you") == (tc.me == "") {
				t.Errorf("wrong reason: %s", out.String())
			}
		})
	}
}
