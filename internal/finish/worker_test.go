package finish

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheOtherClientDoesTheWork(t *testing.T) {
	for session, want := range map[string]string{"claude": "codex", "codex": "claude"} {
		t.Run(session, func(t *testing.T) {
			bin, dir, codexHome := t.TempDir(), t.TempDir(), t.TempDir()
			seen := filepath.Join(t.TempDir(), "seen")
			// Each fake writes what it got; Codex answers in the -o file, Claude on stdout.
			script := `#!/bin/sh
{ echo "$(basename "$0") $* check=$STACKRUDDER_CHECK dir=$(pwd)"; cat; } > '` + seen + `'
while [ $# -gt 0 ]; do [ "$1" = -o ] && echo "done by $(basename "$0")" > "$2"; shift; done
[ "$(basename "$0")" = claude ] && echo "done by claude"
exit 0
`
			for _, name := range []string{"claude", "codex"} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			cache := `{"models":[{"slug":"gpt-9-astra","visibility":"list"},{"slug":"gpt-9-sol","visibility":"list"}]}`
			if err := os.WriteFile(filepath.Join(codexHome, "models_cache.json"), []byte(cache), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+":/usr/bin:/bin")
			t.Setenv("CODEX_HOME", codexHome)
			t.Setenv("STACKRUDDER_CLIENT", session)
			t.Setenv(Models, "")
			t.Setenv(OtherModel, "")
			t.Setenv(Fast, "")
			t.Setenv(OtherEffort, "")
			got, err := Delegate(dir, "Rename Foo to Bar in a.go")
			if err != nil || got != "done by "+want {
				t.Fatalf("got %q, %v", got, err)
			}
			body, _ := os.ReadFile(seen)
			ran := string(body)
			real, _ := filepath.EvalSymlinks(dir)
			for _, part := range []string{want + " ", "check=off", "dir=" + real, "Rename Foo to Bar in a.go"} {
				if !strings.Contains(ran, part) {
					t.Errorf("missing %q in:\n%s", part, ran)
				}
			}
			if model := map[string]string{"codex": "--model gpt-9-sol", "claude": "--model sonnet"}[want]; !strings.Contains(ran, model) {
				t.Errorf("not on %q:\n%s", model, ran)
			}
		})
	}
}

func TestTheOtherClientWorksOnTheChosenModel(t *testing.T) {
	bin, codexHome := t.TempDir(), t.TempDir()
	seen := filepath.Join(t.TempDir(), "seen")
	script := "#!/bin/sh\necho \"$*\" > '" + seen + "'\nexit 0\n"
	for _, name := range []string{"claude", "codex"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cache := `{"models":[{"slug":"gpt-9-astra","visibility":"list"},{"slug":"gpt-9-sol","visibility":"list"}]}`
	if err := os.WriteFile(filepath.Join(codexHome, "models_cache.json"), []byte(cache), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("CODEX_HOME", codexHome)
	for name, c := range map[string]struct{ session, models, other, want string }{
		"best Codex":   {"claude", "best", "", "--model gpt-9-astra"},
		"best Claude":  {"codex", "best", "", "--model opus"},
		"chosen Codex": {"claude", "best", "gpt-9-sol", "--model gpt-9-sol"},
	} {
		t.Setenv("STACKRUDDER_CLIENT", c.session)
		t.Setenv(Models, c.models)
		t.Setenv(OtherModel, c.other)
		if _, err := Delegate(t.TempDir(), "x"); err != nil {
			t.Fatal(name, err)
		}
		if ran, _ := os.ReadFile(seen); !strings.Contains(string(ran), c.want) {
			t.Errorf("%s: %s", name, ran)
		}
	}
}

func TestTheOtherClientRunsFastAtTheChosenEffort(t *testing.T) {
	bin := t.TempDir()
	seen := filepath.Join(t.TempDir(), "seen")
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte("#!/bin/sh\necho \"$*\" > '"+seen+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho \"$*\" > '"+seen+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	t.Setenv("CODEX_HOME", t.TempDir())
	t.Setenv(Models, "")
	t.Setenv(OtherModel, "")
	t.Setenv(Fast, "on")
	t.Setenv(OtherEffort, "xhigh")
	for session, want := range map[string][]string{
		"claude": {`service_tier="fast"`, `model_reasoning_effort="xhigh"`},
		"codex":  {`"fastMode":true`, "--effort xhigh"},
	} {
		t.Setenv("STACKRUDDER_CLIENT", session)
		if _, err := Delegate(t.TempDir(), "x"); err != nil {
			t.Fatal(session, err)
		}
		ran, _ := os.ReadFile(seen)
		for _, part := range want {
			if !strings.Contains(string(ran), part) {
				t.Errorf("%s: no %s in %s", session, part, ran)
			}
		}
	}
	t.Setenv(Fast, "")
	args, err := codexReviewer(t.TempDir(), "low")
	if err != nil || slices.Contains(args, `service_tier="fast"`) {
		t.Errorf("fast mode without being asked: %v %v", args, err)
	}
	t.Setenv(Fast, "on")
	if args, _ := codexReviewer(t.TempDir(), "low"); !slices.Contains(args, `service_tier="fast"`) {
		t.Errorf("the Codex reviewer is not fast: %v", args)
	}
	if body, _ := reviewSettings(t.TempDir()); !strings.Contains(string(body), `"fastMode":true`) {
		t.Errorf("the Claude reviewer is not fast: %s", body)
	}
}
