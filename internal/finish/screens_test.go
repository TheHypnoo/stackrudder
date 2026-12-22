package finish

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// What users see is what they correct most, so a change to it is looked at before it is
// handed over, once for each request.
func TestScreensAreLookedAt(t *testing.T) {
	later := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	earlier := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	browsed := func(at string) string {
		return `{"timestamp":"` + at + `","type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__claude-in-chrome__computer","input":{"action":"screenshot"}}]}}`
	}
	for name, c := range map[string]struct {
		files      []string
		transcript string
		answer     string
		want       bool
	}{
		"a screen":               {[]string{"src/Card.tsx"}, "", "Done.", true},
		"a style with its test":  {[]string{"src/card.css", "src/Card.test.tsx"}, "", "Done.", true},
		"looked at in a browser": {[]string{"src/Card.tsx"}, browsed(later), "Done.", false},
		"looked at before it":    {[]string{"src/Card.tsx"}, browsed(earlier), "Done.", true},
		"a shell screenshot":     {[]string{"src/Card.tsx"}, `{"timestamp":"` + later + `","type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"screencapture -x screenshot.png"}}]}}`, "Done.", true},
		"no screen":              {[]string{"b.go", "b_test.go"}, "", "Done.", false},
		"asks the user":          {[]string{"src/Card.tsx"}, "", "Which colour do you want?", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := setup(t, answer("pass", "false", "ok"))
			t.Setenv("STACKRUDDER_CHECK", "")
			transcript := filepath.Join(t.TempDir(), "t.jsonl")
			os.WriteFile(transcript, []byte(c.transcript+"\n"), 0o600)
			p.hook("prompt", map[string]any{"prompt": "Make the card nicer"})
			for _, f := range c.files {
				p.write(f, "x")
			}
			stop := map[string]any{"last_assistant_message": c.answer, "transcript_path": transcript}
			got := p.hook("stop", stop)
			if asked := got["decision"] == "block" && strings.Contains(got["reason"], "phone"); asked != c.want {
				t.Fatalf("got %v", got)
			}
			if c.want {
				if again := p.hook("stop", stop); strings.Contains(again["reason"], "phone") {
					t.Errorf("asked twice: %v", again)
				}
			}
		})
	}
}
