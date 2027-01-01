package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

// A test that fails again may have run a program from before the fix, or the code of
// another branch. That is not a fix that failed.
func TestRerunTellsWhetherItRanTheFix(t *testing.T) {
	program := filepath.ToSlash(fake.File("target", "app"))
	for name, tc := range map[string]struct {
		command string
		fix     func(t *testing.T, p project, git func(...string))
		want    string
		why     string
	}{
		"old program": {"APP=" + program + " check it", nil, "unverified", program},
		"rebuilt program": {"APP=" + program + " check it", func(t *testing.T, p project, _ func(...string)) {
			p.write(program, "new build")
		}, "not fixed", ""},
		"tracked script": {"APP=a.go check it", nil, "not fixed", ""},
		"no program":     {"MODE=fast check it", nil, "not fixed", ""},
		"settings file":  {"ENV_FILE=target/env.test check it", nil, "not fixed", ""},
		"other branch": {"check it", func(_ *testing.T, _ project, git func(...string)) {
			git("commit", "-qam", "fix")
			git("switch", "-q", "-c", "other", "first")
		}, "unverified", "other"},
		"detached elsewhere": {"check it", func(_ *testing.T, _ project, git func(...string)) {
			git("commit", "-qam", "fix")
			git("switch", "-q", "--detach", "first")
		}, "unverified", "commit"},
		"new branch for the fix": {"check it", func(_ *testing.T, _ project, git func(...string)) {
			git("switch", "-q", "-c", "fix")
			git("commit", "-qam", "fix")
		}, "not fixed", ""},
		"amended": {"check it", func(_ *testing.T, _ project, git func(...string)) {
			git("commit", "-q", "--amend", "-am", "fix")
		}, "not fixed", ""},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, strings.ReplaceAll(answer("defect", "true", "Exit code 1 want 2"), "check it", tc.command))
			git := func(args ...string) {
				t.Helper()
				run(t, p.dir, append([]string{"git", "-c", "user.name=a", "-c", "user.email=a@example.com"}, args...)...)
			}
			p.write(".gitignore", "target/\n")
			git("add", "-A")
			git("commit", "-qm", "ignore builds")
			git("tag", "first")
			git("switch", "-q", "-c", "work")
			p.write("b.go", "package a // base\n")
			git("add", "-A")
			git("commit", "-qm", "work")
			p.write(program, "old build")
			if err := os.Chmod(filepath.Join(p.dir, program), 0o755); err != nil {
				t.Fatal(err)
			}
			p.write("target/env.test", "MODE=test")

			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			if got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"}); got["decision"] != "block" {
				t.Fatalf("no defect: %v", got)
			}
			p.write("b.go", "package a // fixed\n")
			if tc.fix != nil {
				tc.fix(t, p, git)
			}
			got := p.hook("stop", map[string]any{"last_assistant_message": "Fixed"})
			if got["decision"] != "block" || decisionOf(got) == "relay" {
				t.Fatalf("the agent was not told: %v", got)
			}
			if r, err := Last(p.state); err != nil || r.Outcome != tc.want || !strings.Contains(r.Reason, tc.why) {
				t.Errorf("want %s, got %s: %s (%v)", tc.want, r.Outcome, r.Reason, err)
			}
			if tc.want == "unverified" {
				message, err := os.ReadFile(filepath.Join(p.state, "checks", "s1", AgentFile))
				if err != nil || !strings.Contains(string(message), tc.why) || strings.Contains(got["systemMessage"], "still fails") {
					t.Errorf("message: %s %v %v", message, got, err)
				}
			}
		})
	}
}

// A test that fails to start the second time, such as for a missing dependency, says nothing
// about the fix. When that was the defect, it does.
func TestRerunThatDoesNotStart(t *testing.T) {
	for name, tc := range map[string]struct{ first, again, want string }{
		"missing module":   {"Exit code 1 want 2", "Exit code 1 Error: Cannot find module 'x'", "unverified"},
		"broken build":     {"Exit code 1 want 2", "Exit code 1 FAIL a [build failed]", "unverified"},
		"same as before":   {"Exit code 1 FAIL a [build failed]", "Exit code 1 FAIL a [build failed]", "not fixed"},
		"ran and failed":   {"Exit code 1 want 2", "Exit code 1 want 2", "not fixed"},
		"starts only now ": {"Exit code 1 FAIL a [build failed]", "Exit code 1 want 2", "not fixed"},
	} {
		t.Run(name, func(t *testing.T) {
			once := filepath.ToSlash(filepath.Join(t.TempDir(), "once"))
			p := setup(t, "if [ -f '"+once+"' ]; then\n"+answer("defect", "true", tc.again)+"\nelse\n: > '"+once+"'\n"+answer("defect", "true", tc.first)+"\nfi")
			p.hook("prompt", map[string]any{"prompt": "Add B"})
			p.write("b.go", "package a // new\n")
			if got := p.hook("stop", map[string]any{"last_assistant_message": "Added B"}); got["decision"] != "block" {
				t.Fatalf("no defect: %v", got)
			}
			p.write("b.go", "package a // fixed\n")
			if got := p.hook("stop", map[string]any{"last_assistant_message": "Fixed"}); got["decision"] != "block" {
				t.Fatalf("the agent was not told: %v", got)
			}
			if r, err := Last(p.state); err != nil || r.Outcome != tc.want {
				t.Errorf("want %s, got %s: %s (%v)", tc.want, r.Outcome, r.Reason, err)
			}
		})
	}
}
