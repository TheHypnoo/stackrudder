package launch

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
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
			"projects":{"` + filepath.ToSlash(project) + `":{"mcpServers":{"local":{}},"disabledMcpServers":["unused"]},"/other":{"mcpServers":{"elsewhere":{}}}}}`,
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
	if _, _, err := Helper(user, "nope", false, nil); err == nil || !strings.Contains(err.Error(), "claude.ai Sentry") {
		t.Errorf("%v", err)
	}
}

func TestHelperOnlyReadsOneServer(t *testing.T) {
	user := install(t, "")
	args, env, err := Helper(user, "sentry", false, nil)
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
	if _, env, err = Helper(user, "rea", false, nil); err != nil || !slices.Contains(env, "ENABLE_CLAUDEAI_MCP_SERVERS=false") {
		t.Errorf("a local server waits for the connectors: %v, %v", env, err)
	}
}

func TestHelperWritesOnlyToItsServer(t *testing.T) {
	user := install(t, "")
	args, _, err := Helper(user, "sentry", true, nil)
	if err != nil {
		t.Fatal(err)
	}
	option := func(name string) string { return args[slices.Index(args, name)+1] }
	if got := strings.Join(hidden(t, []byte(option("--settings"))), ","); got != "claude.ai PostHog,local,posthog,rea,shared" {
		t.Errorf("hidden %s", got)
	}
	if option("--permission-mode") != "default" || option("--allowedTools") != "mcp__claude_ai_Sentry" || option("--tools") != "ToolSearch" || option("--model") != "sonnet" {
		t.Errorf("%v", args)
	}
	if !strings.Contains(option("--system-prompt"), "nothing more") {
		t.Errorf("prompt %q", option("--system-prompt"))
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

func TestAChangeThroughTheHelperIsAlwaysAsked(t *testing.T) {
	user := install(t, "")
	args, _, err := Claude(user, t.TempDir(), "/bin/echo", nil, []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(args[1])
	if err != nil {
		t.Fatal(err)
	}
	var s struct{ Permissions struct{ Ask []string } }
	if err := json.Unmarshal(body, &s); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.Permissions.Ask, "Bash(stackrudder mcp --write *)") {
		t.Errorf("ask rules %v", s.Permissions.Ask)
	}
	// Servers the user trusts are named, so that the agent writes there without the asked form.
	args, _, err = Claude(user, t.TempDir(), "/bin/echo", nil, []string{"PATH=/bin", "STACKRUDDER_MCP_WRITE=posthog"})
	if err != nil {
		t.Fatal(err)
	}
	text, _ := os.ReadFile(args[3])
	if !strings.Contains(string(text), "Changes through these servers need no approval: posthog.") {
		t.Errorf("instructions:\n%s", text)
	}
}

func TestProjectServersAreFoundThroughALink(t *testing.T) {
	user := install(t, "")
	inside, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	fake.Link(t, filepath.Dir(inside), link)
	t.Chdir(filepath.Join(link, "sub"))
	t.Setenv("PWD", filepath.Join(link, "sub")) // the shell's path, which Getwd returns
	if got := servers(user, nil); !slices.Contains(got, "local") {
		t.Errorf("servers %v; Claude keys projects by their real path", got)
	}
}

func TestWorkerGetsTheLoadedServers(t *testing.T) {
	for keep, want := range map[string][]string{
		"none":  {"Bash", "Read", "Edit", "Write", "ToolSearch", "mcp__claude_ai_Sentry"},
		"all":   {"Bash", "Read", "Edit", "Write", "ToolSearch", "mcp__claude_ai_PostHog", "mcp__claude_ai_Sentry", "mcp__local", "mcp__posthog", "mcp__rea", "mcp__shared"},
		"empty": {"Bash", "Read", "Edit", "Write"},
	} {
		user := install(t, "")
		args := []string{"--with", "sentry"}
		if keep == "empty" {
			args = nil
			keep = "nothing-matches"
		}
		got, _, err := Claude(user, t.TempDir(), "/bin/echo", args, []string{"PATH=/bin", "STACKRUDDER_MCP=" + keep})
		if err != nil {
			t.Fatal(err)
		}
		var agents map[string]struct{ Tools []string }
		if err := json.Unmarshal([]byte(got[slices.Index(got, "--agents")+1]), &agents); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(agents["worker"].Tools, want) {
			t.Errorf("%s: worker tools %v, want %v", keep, agents["worker"].Tools, want)
		}
	}
}

func TestHelperModelIsChosen(t *testing.T) {
	user := install(t, "")
	for name, c := range map[string]struct {
		env         []string
		read, write string
	}{
		"usual":  {[]string{"A=b"}, "claude-haiku-5-5", "sonnet"},
		"best":   {[]string{"STACKRUDDER_MODELS=best"}, "opus", "opus"},
		"chosen": {[]string{"STACKRUDDER_MODELS=best", "STACKRUDDER_HELPER_MODEL=sonnet"}, "sonnet", "sonnet"},
	} {
		for write, want := range map[bool]string{false: c.read, true: c.write} {
			args, _, err := Helper(user, "sentry", write, c.env)
			if err != nil {
				t.Fatal(err)
			}
			if got := args[slices.Index(args, "--model")+1]; got != want {
				t.Errorf("%s, write %v: %s", name, write, got)
			}
		}
	}
}

func TestHelperRunsFastAtTheChosenEffort(t *testing.T) {
	user := install(t, "")
	args, _, err := Helper(user, "sentry", false, []string{"STACKRUDDER_FAST=on", "STACKRUDDER_HELPER_EFFORT=high"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(args[slices.Index(args, "--settings")+1], `"fastMode":true`) || args[slices.Index(args, "--effort")+1] != "high" {
		t.Errorf("%v", args)
	}
	if args, _, _ := Helper(user, "sentry", false, []string{"A=b"}); strings.Contains(strings.Join(args, " "), "fastMode") || slices.Contains(args, "--effort") {
		t.Errorf("chosen without the user: %v", args)
	}
}
