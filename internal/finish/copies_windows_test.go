package finish

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A copy whose owner died is removed, and one that is new, in use or a link never is.
func TestOnlyAbandonedCopiesAreRemoved(t *testing.T) {
	temp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEMP", temp)
	t.Setenv("TMP", temp)
	make := func(name string, claim bool) string {
		t.Helper()
		dir := filepath.Join(temp, copyPrefix+name)
		if err := os.MkdirAll(filepath.Join(dir, "project"), 0o700); err != nil {
			t.Fatal(err)
		}
		if claim {
			if err := os.WriteFile(filepath.Join(dir, claimed), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	dead, fresh, old, worked := make("dead", true), make("fresh", false), make("old", false), make("worked", true)
	past := time.Now().Add(-2 * unclaimedAge)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	// Its owner was killed, but a command of the reviewer still works in it.
	command := exec.Command("ping", "-n", "60", "127.0.0.1")
	command.Dir = filepath.Join(worked, "project")
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = command.Process.Kill(); _ = command.Wait() })
	if _, err := out.Read([]byte{0}); err != nil { // it holds its folder only once it runs
		t.Fatal(err)
	}
	if err := sweepCopies(context.Background(), temp); err != nil {
		t.Error(err)
	}
	mine, remove, err := newCopy(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mine, "project", "deep"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := sweepCopies(context.Background(), temp); err != nil {
		t.Error(err)
	}
	for dir, want := range map[string]bool{dead: false, fresh: true, old: false, worked: true, mine: true} {
		if _, err := os.Stat(dir); (err == nil) != want {
			t.Errorf("%s: kept = %v", filepath.Base(dir), !want)
		}
	}
	if err := remove(); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(mine); err == nil {
		t.Error("the finished copy is still there")
	}
}
