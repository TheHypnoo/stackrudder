package launch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// install writes a Claude configuration with servers of every kind and returns its user directory.
func install(t *testing.T, instructions string) string {
	t.Helper()
	home, project := t.TempDir(), t.TempDir()
	project, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	inside := filepath.Join(project, "sub")
	if err := os.MkdirAll(inside, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Chdir(inside)
	for path, body := range map[string]string{
		filepath.Join(home, ".claude", "CLAUDE.md"): instructions,
		filepath.Join(home, ".claude.json"): `{"mcpServers":{"rea":{"env":{"TOKEN":"s3cret"}},"posthog":{}},
			"claudeAiMcpEverConnected":["claude.ai Sentry","claude.ai PostHog"],
			"projects":{"` + project + `":{"mcpServers":{"local":{}},"disabledMcpServers":["unused"]},"/other":{"mcpServers":{"elsewhere":{}}}}}`,
		filepath.Join(project, ".mcp.json"): `{"mcpServers":{"shared":{},"unused":{}}}`,
	} {
		if err := write(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(home, ".claude")
}

func hidden(t *testing.T, settings []byte) []string {
	t.Helper()
	var s struct {
		Denied []struct{ ServerName string } `json:"deniedMcpServers"`
	}
	if err := json.Unmarshal(settings, &s); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, d := range s.Denied {
		names = append(names, d.ServerName)
	}
	return names
}

func TestServersAreLoadedOnRequest(t *testing.T) {
	for name, c := range map[string]struct {
		instructions, keep string
		args               []string
		want               string
	}{
		"nothing asked":           {want: "claude.ai PostHog,claude.ai Sentry,local,posthog,rea,shared"},
		"whole words only":        {instructions: "I have already read it", want: "claude.ai PostHog,claude.ai Sentry,local,posthog,rea,shared"},
		"user's own instructions": {instructions: "Look in SENTRY first", want: "claude.ai PostHog,local,posthog,rea,shared"},
		"gentle instructions":     {instructions: "<!-- gentle-ai:a -->\nsentry\n<!-- /gentle-ai:a -->\nrea\n", want: "claude.ai PostHog,claude.ai Sentry,local,posthog,shared"},
		"one for this session":    {args: []string{"--with", "sentry,rea"}, want: "claude.ai PostHog,local,posthog,shared"},
		"exact name wins":         {args: []string{"--with=posthog"}, want: "claude.ai PostHog,claude.ai Sentry,local,rea,shared"},
		"usual ones":              {keep: "shared, missing", want: "claude.ai PostHog,claude.ai Sentry,local,posthog,rea"},
		"all":                     {keep: "all"},
	} {
		t.Run(name, func(t *testing.T) {
			user := install(t, c.instructions)
			args, _, err := Claude(user, t.TempDir(), "/bin/echo", append(c.args, "-p", "hi"), []string{"PATH=/bin", "STACKRUDDER_MCP=" + c.keep})
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(args[6:], []string{"-p", "hi"}) {
				t.Errorf("client arguments %v", args[6:])
			}
			settings, err := os.ReadFile(args[1])
			if err != nil {
				t.Fatal(err)
			}
			instructions, err := os.ReadFile(args[3])
			if err != nil {
				t.Fatal(err)
			}
			got := hidden(t, settings)
			if strings.Join(got, ",") != c.want {
				t.Errorf("hidden %v, want %s", got, c.want)
			}
			if told := strings.Contains(string(instructions), "\nServers: "+strings.Join(got, ", ")+".\n"); told != (c.want != "") {
				t.Errorf("the model was told: %v", told)
			}
			if strings.Contains(string(settings)+string(instructions), "s3cret") {
				t.Error("a server's configuration was copied")
			}
		})
	}
}

func TestUnknownServerIsReported(t *testing.T) {
	user := install(t, "")
	for _, args := range [][]string{{"--with", "nope"}, {"--with"}, {"--with="}} {
		if _, _, err := Claude(user, t.TempDir(), "/bin/echo", args, nil); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
	if args, _, err := Claude(user, t.TempDir(), "/bin/echo", []string{"--", "--with"}, nil); err != nil || !slices.Equal(args[6:], []string{"--", "--with"}) {
		t.Errorf("a prompt was read as an option: %v, %v", args, err)
	}
	if _, _, err := Helper(user, "nope", nil); err == nil || !strings.Contains(err.Error(), "claude.ai Sentry") {
		t.Errorf("%v", err)
	}
}

func TestHelperOnlyReadsOneServer(t *testing.T) {
	user := install(t, "")
	args, env, err := Helper(user, "sentry", nil)
	if err != nil {
		t.Fatal(err)
	}
	option := func(name string) string { return args[slices.Index(args, name)+1] }
	if got := strings.Join(hidden(t, []byte(option("--settings"))), ","); got != "claude.ai PostHog,local,posthog,rea,shared" {
		t.Errorf("hidden %s", got)
	}
	if option("--permission-mode") != "plan" || option("--tools") != "ToolSearch" || option("--model") != "claude-haiku-5-5" {
		t.Errorf("%v", args)
	}
	if !slices.Equal(env, []string{"MCP_CONNECTION_NONBLOCKING=0"}) {
		t.Errorf("a connector would be missing at the start: %v", env)
	}
	if _, env, err = Helper(user, "rea", nil); err != nil || !slices.Contains(env, "ENABLE_CLAUDEAI_MCP_SERVERS=false") {
		t.Errorf("a local server waits for the connectors: %v, %v", env, err)
	}
}

func TestServerNamesThatLookAlike(t *testing.T) {
	names := []string{"@s/x", "Notes", "c++", "notes"}
	for wanted, want := range map[string]string{"notes": "notes", "Notes": "Notes", "C++": "c++"} {
		if got := named(names, wanted); !slices.Equal(got, []string{want}) {
			t.Errorf("%s: %v", wanted, got)
		}
	}
	if got, err := hide([]string{"@s/x", "c++", "rea"}, nil, nil, "Use c++, also @s/x. Read already."); err != nil || !slices.Equal(got, []string{"rea"}) {
		t.Errorf("%v, %v", got, err)
	}
}
