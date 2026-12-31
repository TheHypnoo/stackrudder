package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What the user accepted reaches the reviewer from any worktree of the project, and from no other.
func TestAcceptedReachesTheReviewer(t *testing.T) {
	p := setup(t, answer("pass", "false", "ok"))
	asked := func() string {
		t.Helper()
		p.hook("prompt", map[string]any{"prompt": "Add B"})
		p.write("b.go", "package a // new "+t.Name()+strings.Repeat("!", len(p.checked()))+"\n")
		p.hook("stop", map[string]any{"last_assistant_message": "Added B"})
		body, err := os.ReadFile(p.seen)
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	if strings.Contains(asked(), "<accepted>") {
		t.Error("nothing was accepted yet")
	}
	tree := filepath.Join(t.TempDir(), "tree")
	run(t, p.dir, "git", "worktree", "add", "-q", "--detach", tree)
	for range 2 { // the same one twice counts once
		if err := Accept(p.state, tree, "Names are not\n escaped: only admins write them"); err != nil {
			t.Fatal(err)
		}
	}
	other := t.TempDir()
	run(t, other, "git", "init", "-q")
	if err := Accept(p.state, other, "Something of another project"); err != nil {
		t.Fatal(err)
	}
	if got := asked(); strings.Count(got, "- Names are not escaped: only admins write them\n") != 1 || strings.Contains(got, "another project") {
		t.Errorf("the reviewer read:\n%s", got)
	}
	if _, err := Forget(p.state, p.dir, 2); err == nil {
		t.Error("forgot one that is not there")
	}
	if _, err := Forget(p.state, p.dir, 1); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(asked(), "<accepted>") {
		t.Error("still told after it was forgotten")
	}
}

// checked is empty before the first check.
func (p project) checked() string {
	body, _ := os.ReadFile(filepath.Join(p.state, "checks", "checks.jsonl"))
	return string(body)
}

func TestAcceptedNeedsAProblemAndAProject(t *testing.T) {
	p := setup(t, "")
	for _, what := range []string{" \n", strings.Repeat("x", 1001)} {
		if Accept(p.state, p.dir, what) == nil {
			t.Errorf("accepted %.10q", what)
		}
	}
	if Accept(p.state, t.TempDir(), "x") == nil {
		t.Error("accepted outside a project")
	}
}
