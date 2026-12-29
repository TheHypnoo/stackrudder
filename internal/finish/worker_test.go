package finish

import (
	"os"
	"path/filepath"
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
