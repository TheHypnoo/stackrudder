package profiles

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

// Always-loaded text is paid for on every turn. Raise this only with evidence.
const coreLimit = 4500

func TestCoreFitsBudget(t *testing.T) {
	body, err := os.ReadFile("core/CORE.md")
	if err != nil {
		t.Fatal(err)
	}
	if len(body) == 0 || len(body) > coreLimit {
		t.Fatalf("core is %d bytes, want 1 to %d", len(body), coreLimit)
	}
}

// sessionLimit bounds everything a Claude session loads every turn, and a worker its own prompt.
// Raised from 8000 to ask for narrow reading: new content was 39% of the cost of three weeks of sessions.
const sessionLimit, workerLimit = 8200, 1500

func TestSessionTextFitsBudget(t *testing.T) {
	if n := len(Core + Work + Lead + Servers); n > sessionLimit {
		t.Errorf("a session loads %d bytes every turn, want at most %d", n, sessionLimit)
	}
	if n := len(Worker); n > workerLimit {
		t.Errorf("the worker loads %d bytes, want at most %d", n, workerLimit)
	}
}

func TestSettingsKeepGuardsWithoutHooks(t *testing.T) {
	body, err := os.ReadFile("core/settings.json")
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Hooks       json.RawMessage `json:"hooks"`
		Excludes    []string        `json:"claudeMdExcludes"`
		Permissions struct {
			DefaultMode string   `json:"defaultMode"`
			Deny        []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal(body, &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Hooks != nil || settings.Permissions.DefaultMode != "" {
		t.Fatal("profile must not add hooks or choose a permission mode")
	}
	// Below the home directory Claude Code also finds the user's file as a parent project's.
	if !slices.Contains(settings.Excludes, "/Users/*/.claude/CLAUDE.md") || !slices.Contains(settings.Excludes, "/home/*/.claude/CLAUDE.md") {
		t.Error("profile must exclude the user-level CLAUDE.md")
	}
	for _, rule := range []string{"Read(.env)", "Read(~/.ssh/**)", "Read(~/.aws/credentials)", "Read(~/Library/Keychains/**)", "Read(**/*.pem)", "Read(**/*.key)", "Read(**/secrets/*)", "Bash(rm -rf ~)", "Bash(git reset --hard*)", "Bash(git clean *)", "Bash(git checkout -- *)", "Bash(git stash clear*)"} {
		if !slices.Contains(settings.Permissions.Deny, rule) {
			t.Errorf("missing deny rule %s", rule)
		}
	}
}

func TestOnlyMemoryAndCodeIndexServersStart(t *testing.T) {
	body, err := os.ReadFile("core/mcp.json")
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string `json:"command"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Servers) != 2 || config.Servers["engram"].Command != "engram" || config.Servers["codegraph"].Command != "codegraph" {
		t.Fatalf("unexpected servers: %v", config.Servers)
	}
}

func TestCodexLeadNamesNothingFromClaude(t *testing.T) {
	text := CodexLead()
	for _, gone := range []string{"Opus", "Fable", "haiku", "sonnet", "Sonnet"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	if !strings.Contains(text, "This replaces the section about delegation.") || !strings.Contains(text, "- The worker runs on a cheaper model than yours.\n\nGive the worker") {
		t.Errorf("%s", text)
	}
}

// The program starts the reviewer, so no text that loads with Work may ask the agent for one.
func TestOnlyTheProgramStartsAReviewer(t *testing.T) {
	if !strings.Contains(Work, "do not start a reviewer yourself") {
		t.Fatal("Work no longer says who starts the reviewer")
	}
	if strings.Contains(strings.ToLower(Core+Lead), "reviewer") {
		t.Error("Core or Lead asks the agent for a reviewer, against Work")
	}
}

// Anthropic measured mandated delegation as costlier with no gain, and small models as
// fit for lookups rather than code: the worker is the exception, and Haiku writes no code.
func TestWorkerIsTheException(t *testing.T) {
	text := strings.Join(strings.Fields(Lead), " ")
	if strings.Contains(text, "hundred lines") || !strings.Contains(text, "does not fit") || !strings.Contains(text, "never to write code") {
		t.Errorf("the worker rule sends work out too readily:\n%s", Lead)
	}
}

// Opus 5.6 checks more than it was asked to, which costs time the user did not choose to spend.
func TestCoreKeepsTheAgentOnTheTask(t *testing.T) {
	text := strings.Join(strings.Fields(Core), " ")
	for _, want := range []string{"re-runs of passing tests", "not whole files or folders", "list at the end", "measured something else"} {
		if !strings.Contains(text, want) {
			t.Errorf("core lacks %q", want)
		}
	}
}

func TestBestLeadKeepsTheWorkerOnTheSessionModel(t *testing.T) {
	if lead := BestLead(); !strings.Contains(lead, "runs on your own model") || strings.Contains(lead, `"haiku"`) || !strings.Contains(lead, "Give the worker") {
		t.Errorf("%s", lead)
	}
}

func TestLeadTemplate(t *testing.T) {
	if strings.Count(leadTemplate, "{{worker-model}}\n") != 1 {
		t.Fatal("expected one worker model slot")
	}
}
