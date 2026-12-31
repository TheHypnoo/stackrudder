package main

import (
	"bytes"
	"os/exec"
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
