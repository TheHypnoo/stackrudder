package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestAcceptedCommand(t *testing.T) {
	t.Setenv("STACKRUDDER_HOME", t.TempDir())
	t.Chdir(t.TempDir())
	if out, err := exec.Command("git", "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	for _, step := range []struct {
		args string
		code int
		want string
	}{
		{"", 0, "Nothing accepted"},
		{"No limit on names", 0, "will not raise it again"},
		{"", 0, "1. No limit on names ("},
		{"--help", 1, "usage"},
		{"--forget 2", 1, "no number 2"},
		{"--forget 1", 0, "No limit on names"},
		{"", 0, "Nothing accepted"},
	} {
		args := []string{"accept"}
		if strings.HasPrefix(step.args, "--forget") {
			args = append(args, strings.Fields(step.args)...)
		} else if step.args != "" {
			args = append(args, step.args)
		}
		var out bytes.Buffer
		if code := run(args, nil, &out, &out); code != step.code || !strings.Contains(out.String(), step.want) {
			t.Errorf("%v: exit %d, %s", args, code, out.String())
		}
	}
}
