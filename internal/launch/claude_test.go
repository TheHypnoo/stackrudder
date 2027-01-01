package launch

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

type session struct {
	args, env    []string
	instructions string
	settings     struct {
		Excludes    []string `json:"claudeMdExcludes"`
		OutputStyle string
		Permissions struct{ Allow, Ask, Deny []string }
		Sandbox     struct{ ExcludedCommands []string }
		Hooks       map[string][]struct {
			Hooks []struct{ Command string }
		}
	}
}

func start(t *testing.T, files map[string]string, args ...string) (session, error) {
	t.Helper()
	user, cache := t.TempDir(), t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(user, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var s session
	var err error
	s.args, s.env, err = Claude(user, cache, "/opt/it's/stackrudder", args, []string{"PATH=/usr/bin:/bin", fake.HomeEntry("/nowhere")})
	for name, body := range files { // whatever happened, the user's files are intact
		if got, readErr := os.ReadFile(filepath.Join(user, name)); readErr != nil || string(got) != body {
			t.Fatalf("%s was changed", name)
		}
	}
	if entries, _ := os.ReadDir(user); len(entries) != len(files) {
		t.Fatalf("files were added to the user's directory: %v", entries)
	}
	if err != nil {
		return s, err
	}
	body, err := os.ReadFile(s.args[1])
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &s.settings); err != nil {
		t.Fatal(err)
	}
	if body, err = os.ReadFile(s.args[3]); err != nil {
		t.Fatal(err)
	}
	s.instructions = string(body)
	return s, nil
}

const gentle = "mine before\n<!-- gentle-ai:persona -->\nPERSONA\n<!-- gentle-ai:inner -->\nINNER\n<!-- /gentle-ai:inner -->\nREST\n<!-- /gentle-ai:persona -->\n## Mine after\n"

func TestOwnInstructionsStayWhereTheyAre(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"nothing installed": {},
		"own file":          {"CLAUDE.md": "my rules\n", "settings.json": `{"outputStyle":"Neutral"}`},
	} {
		s, err := start(t, files, "-p", "hello")
		if err != nil {
			t.Fatal(name, err)
		}
		if len(s.settings.Excludes) != 0 || s.settings.OutputStyle != "" || strings.Contains(s.instructions, "my rules") {
			t.Errorf("%s: user setup replaced: %+v", name, s.settings)
		}
		if !strings.Contains(s.instructions, "# Working agreement") || len(s.settings.Permissions.Deny) == 0 {
			t.Errorf("%s: profile missing", name)
		}
		if !slices.Equal(s.args[6:], []string{"-p", "hello"}) || !strings.HasSuffix(lookup(s.env, "PATH"), string(os.PathListSeparator)+"/usr/bin:/bin") || homeDir(s.env) != "/nowhere" {
			t.Errorf("%s: %v %v", name, s.args, s.env)
		}
	}
}

func TestGentleIsReplacedForTheSession(t *testing.T) {
	s, err := start(t, map[string]string{"CLAUDE.md": gentle, "settings.json": `{"outputStyle":"Neutral"}`})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.instructions, "mine before") || !strings.Contains(s.instructions, "## Mine after") {
		t.Error("the user's own text was lost")
	}
	for _, gone := range []string{"PERSONA", "INNER", "REST", "gentle-ai:"} {
		if strings.Contains(s.instructions, gone) {
			t.Errorf("%s is still there", gone)
		}
	}
	if len(s.settings.Excludes) != 1 || filepath.Base(s.settings.Excludes[0]) != "CLAUDE.md" || s.settings.OutputStyle != "default" {
		t.Errorf("%+v", s.settings)
	}
	hook := fake.Shell("gentle-ai review stop-hook", s.env...)
	if out, err := hook.Output(); err != nil || len(out) != 0 {
		t.Errorf("hook printed %q, %v", out, err)
	}
}

func TestOtherOutputStyleIsKept(t *testing.T) {
	s, err := start(t, map[string]string{"CLAUDE.md": gentle, "settings.json": `{"outputStyle":"Explanatory"}`})
	if err != nil || s.settings.OutputStyle != "" {
		t.Errorf("%q, %v", s.settings.OutputStyle, err)
	}
}

func TestUnsafeInputIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		args  []string
	}{
		"unclosed block":  {files: map[string]string{"CLAUDE.md": "a\n<!-- gentle-ai:persona -->\nmaybe mine\n"}},
		"stray end":       {files: map[string]string{"CLAUDE.md": "<!-- /gentle-ai:a -->\n<!-- gentle-ai:b -->\n<!-- /gentle-ai:b -->\n"}},
		"broken config":   {files: map[string]string{"CLAUDE.md": gentle, "settings.json": "{"}},
		"broken settings": {args: []string{"--settings", "{"}},
		"missing file":    {args: []string{"--settings=/nowhere/x.json"}},
		"no value":        {args: []string{"--agents"}},
	} {
		if _, err := start(t, c.files, c.args...); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestFinishedChangesAreChecked(t *testing.T) {
	s, err := start(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	for event, want := range map[string]string{"SessionStart": "start", "UserPromptSubmit": "prompt", "PostToolUse": "passed", "Stop": "stop", "SessionEnd": "end"} {
		if got := s.settings.Hooks[event]; len(got) != 1 || got[0].Hooks[0].Command != `'/opt/it'\''s/stackrudder' hook `+want {
			t.Errorf("%s: %v", event, got)
		}
	}
}

func TestSessionFindsTheseCommands(t *testing.T) {
	user, cache := t.TempDir(), t.TempDir()
	binary := "/bin/echo"
	if runtime.GOOS == "windows" {
		dir := t.TempDir()
		fake.Program(t, dir, "stackrudder", `echo "$@"`)
		binary = filepath.Join(dir, "stackrudder.exe")
	}
	_, env, err := Claude(user, cache, binary, nil, []string{"PATH=/usr/bin:/bin"})
	if lookup(env, "STACKRUDDER_CLIENT") != "" {
		t.Error("the launcher owns the client marker")
	}
	if err != nil {
		t.Fatal(err)
	}
	command := fake.Shell("stackrudder work note 'two words'", env...)
	if out, err := command.Output(); err != nil || string(out) != "work note two words\n" {
		t.Errorf("%q, %v", out, err)
	}
	if runtime.GOOS == "windows" {
		command = exec.Command("powershell", "-NoProfile", "-Command", "stackrudder work note 'two words'")
		command.Env = append(env, "PATHEXT=.EXE;.CMD") // without it PowerShell finds no program
		if out, err := command.Output(); err != nil || string(out) != "work note two words\n" {
			t.Errorf("PowerShell: %q, %v", out, err)
		}
	}
	if _, err := os.Stat(filepath.Join(cache, "bin", "gentle-ai")); err == nil {
		t.Error("gentle-ai is replaced only when it manages the instructions")
	}
}

func TestWorkerRunsOnACheaperModel(t *testing.T) {
	for model, want := range map[string]string{"": "sonnet", "off": "sonnet", "haiku": "haiku"} {
		user := t.TempDir()
		if err := os.WriteFile(filepath.Join(user, "CLAUDE.md"), []byte(gentle), 0o600); err != nil {
			t.Fatal(err)
		}
		args, _, err := Claude(user, t.TempDir(), "/bin/echo", []string{"hi"}, []string{"PATH=/bin", "STACKRUDDER_WORKER_MODEL=" + model})
		if err != nil {
			t.Fatal(err)
		}
		at := slices.Index(args, "--agents")
		var agents map[string]struct{ Model, Prompt string }
		if err := json.Unmarshal([]byte(args[at+1]), &agents); err != nil {
			t.Fatal(err)
		}
		if w := agents["worker"]; w.Model != want || !strings.Contains(w.Prompt, "already decided") || !strings.Contains(w.Prompt, "## Mine after") || strings.Contains(w.Prompt, "PERSONA") {
			t.Errorf("%q: %+v", model, w)
		}
		body, err := os.ReadFile(args[3])
		if err != nil || strings.Contains(string(body), "## Who does the work") != (model != "off") {
			t.Errorf("%q: the wrong instructions, %v", model, err)
		}
	}
}

func TestSkillListIsShorterUnlessTheUserChose(t *testing.T) {
	for own, want := range map[string]string{"": "12000", "30000": "30000"} {
		_, env, err := Claude(t.TempDir(), t.TempDir(), "/bin/echo", nil, []string{"PATH=/bin", "SLASH_COMMAND_TOOL_CHAR_BUDGET=" + own})
		if err != nil || lookup(env, "SLASH_COMMAND_TOOL_CHAR_BUDGET") != want {
			t.Errorf("%q: %v, %v", own, env, err)
		}
	}
}

func TestAdvisorIsAStrongerModel(t *testing.T) {
	for name, c := range map[string]struct {
		args          []string
		env, settings string
		want          string
	}{
		"sonnet session":  {args: []string{"--model", "sonnet"}},
		"haiku session":   {args: []string{"--model=claude-haiku-5-5"}},
		"named for haiku": {args: []string{"--model", "haiku"}, env: "STACKRUDDER_ADVISOR=opus", want: "opus"},
		"the user's own":  {args: []string{"--model", "sonnet"}, settings: `{"advisorModel":"fable"}`},
		"off":             {args: []string{"--model", "sonnet"}, env: "STACKRUDDER_ADVISOR=off"},
		"chosen":          {args: []string{"--model", "opus"}, env: "STACKRUDDER_ADVISOR=fable", want: "fable"},
	} {
		user := t.TempDir()
		if c.settings != "" {
			if err := os.WriteFile(filepath.Join(user, "settings.json"), []byte(c.settings), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		args, _, err := Claude(user, t.TempDir(), "/bin/echo", c.args, []string{"PATH=/bin", c.env})
		if err != nil {
			t.Fatal(name, err)
		}
		var got struct{ AdvisorModel *string }
		body, _ := os.ReadFile(args[1])
		if err := json.Unmarshal(body, &got); err != nil {
			t.Fatal(name, err)
		}
		if (got.AdvisorModel == nil) != (c.want == "") || got.AdvisorModel != nil && *got.AdvisorModel != c.want {
			t.Errorf("%s: %v", name, got.AdvisorModel)
		}
		if !slices.Equal(args[len(args)-len(c.args):], c.args) {
			t.Errorf("%s: the model argument is the user's: %v", name, args)
		}
	}
}

// Sessions can run at once with different models, servers or advisors; none may change another's files.
func TestSessionsKeepTheirOwnFiles(t *testing.T) {
	user, cache := t.TempDir(), t.TempDir()
	first, _, err := Claude(user, cache, "/bin/echo", []string{"--model", "sonnet"}, []string{"PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(first[1])
	second, _, err := Claude(user, cache, "/bin/echo", []string{"--model", "opus"}, []string{"PATH=/bin", "STACKRUDDER_WORKER_MODEL=off", "STACKRUDDER_ADVISOR=opus"})
	if err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(first[1]); first[1] == second[1] || first[3] == second[3] || string(after) != string(before) {
		t.Errorf("the second session changed the first one's files: %s %s", first[1], second[1])
	}
	again, _, err := Claude(user, cache, "/bin/echo", []string{"--model", "sonnet"}, []string{"PATH=/bin"})
	if err != nil || again[1] != first[1] {
		t.Errorf("the same session should reuse its file: %v", err)
	}
}

func TestGentleAgentsAndSkillsAreHidden(t *testing.T) {
	home := t.TempDir()
	user := filepath.Join(home, ".claude")
	for file, body := range map[string]string{
		filepath.Join(user, "CLAUDE.md"):                gentle,
		filepath.Join(home, ".gentle-ai", "state.json"): `{"skills":["judgment-day","chained-pr"]}`,
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	deny := func(claudeMD string) []string {
		t.Helper()
		if err := os.WriteFile(filepath.Join(user, "CLAUDE.md"), []byte(claudeMD), 0o600); err != nil {
			t.Fatal(err)
		}
		args, _, err := Claude(user, t.TempDir(), "/bin/stackrudder", nil, []string{"PATH=/usr/bin", fake.HomeEntry(home)})
		if err != nil {
			t.Fatal(err)
		}
		var s struct {
			Permissions    struct{ Deny []string }
			SkillOverrides map[string]string
		}
		body, err := os.ReadFile(args[1])
		if err != nil || json.Unmarshal(body, &s) != nil {
			t.Fatal(err)
		}
		for name, state := range s.SkillOverrides {
			s.Permissions.Deny = append(s.Permissions.Deny, state+" "+name)
		}
		return s.Permissions.Deny
	}
	got := deny(gentle)
	for _, want := range []string{"Agent(jd-judge-a)", "Agent(review-risk)", "off judgment-day", "off chained-pr"} {
		if !slices.Contains(got, want) {
			t.Errorf("%s is not denied: %v", want, got)
		}
	}
	if !slices.Contains(got, "Read(.env)") {
		t.Error("the profile's own rules were lost")
	}
	if err := os.RemoveAll(filepath.Join(home, ".gentle-ai")); err != nil {
		t.Fatal(err)
	}
	if got := deny("my rules\n"); slices.ContainsFunc(got, func(r string) bool { return strings.HasPrefix(r, "off ") || strings.HasPrefix(r, "Agent(") }) {
		t.Errorf("without Gentle AI nothing is hidden: %v", got)
	}
}

func TestAnySystemCanBeDescribed(t *testing.T) {
	home := t.TempDir()
	user := filepath.Join(home, ".claude")
	write := func(file, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".stackrudder", "systems.json"), `[{"name":"Other","block":"other","command":"other-cli",
		"styles":["Loud"],"agents":["judge"],"skills":["plan-it"],"skillsFrom":{"file":".other/list.json","key":"installed"}}]`)
	write(filepath.Join(home, ".other", "list.json"), `{"installed":["ship-it"]}`)
	write(filepath.Join(user, "settings.json"), `{"outputStyle":"Loud"}`)
	write(filepath.Join(user, "CLAUDE.md"), "mine\n<!-- other:rules -->\nTHEIRS\n<!-- /other:rules -->\n")
	cache := t.TempDir()
	args, env, err := Claude(user, cache, "/bin/stackrudder", nil, []string{"PATH=/usr/bin", fake.HomeEntry(home)})
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Excludes       []string `json:"claudeMdExcludes"`
		OutputStyle    string
		Permissions    struct{ Deny []string }
		SkillOverrides map[string]string
	}
	body, err := os.ReadFile(args[1])
	if err != nil || json.Unmarshal(body, &s) != nil {
		t.Fatal(err)
	}
	instructions, err := os.ReadFile(args[3])
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Excludes) != 1 || s.OutputStyle != "default" || !slices.Contains(s.Permissions.Deny, "Agent(judge)") ||
		s.SkillOverrides["plan-it"] != "off" || s.SkillOverrides["ship-it"] != "off" || s.SkillOverrides["judgment-day"] != "" {
		t.Errorf("%+v", s)
	}
	if text := string(instructions); !strings.Contains(text, "mine") || strings.Contains(text, "THEIRS") {
		t.Error("the system's text is still there, or the user's is gone")
	}
	hook := fake.Shell("other-cli --anything", env...)
	if out, err := hook.Output(); err != nil || len(out) != 0 {
		t.Errorf("its hooks still run: %q, %v", out, err)
	}

	write(filepath.Join(home, ".stackrudder", "systems.json"), `[{"name":"Bad","command":"../../bin/sh"}]`)
	if _, _, err := Claude(user, cache, "/bin/stackrudder", nil, []string{"PATH=/usr/bin", fake.HomeEntry(home)}); err == nil {
		t.Error("a command outside the session's directory was accepted")
	}
}

// A long message for the agent is a file outside the project, which Claude would ask to read.
func TestAgentCanReadItsMessage(t *testing.T) {
	s, err := start(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Read(//nowhere/.stackrudder/checks/*/for-agent.md)"; !slices.Contains(s.settings.Permissions.Allow, want) {
		t.Errorf("%s is missing: %q", want, s.settings.Permissions.Allow)
	}
	for dir, want := range map[string]string{
		"/own/records":              "Read(//own/records/checks/*/for-agent.md)",
		`C:\Users\Ana\.stackrudder`: "Read(//c/Users/Ana/.stackrudder/checks/*/for-agent.md)",
	} {
		if got := readMessages(dir); got != want {
			t.Errorf("%s: %s, want %s", dir, got, want)
		}
	}
}

// A deny rule cannot be undone by another, so a project that needs those files needs this way.
func TestGuardCanBeTurnedOff(t *testing.T) {
	for value, guarded := range map[string]bool{"": true, "on": true, "off": false} {
		args, _, err := Claude(t.TempDir(), t.TempDir(), "/bin/echo", []string{"--settings", `{"permissions":{"deny":["Bash(x)"]}}`}, []string{"PATH=/bin", fake.HomeEntry("/nowhere"), "STACKRUDDER_GUARD=" + value})
		if err != nil {
			t.Fatal(err)
		}
		body, err := os.ReadFile(args[1])
		if err != nil {
			t.Fatal(err)
		}
		var settings struct{ Permissions struct{ Ask, Deny []string } }
		if err := json.Unmarshal(body, &settings); err != nil {
			t.Fatal(err)
		}
		deny := settings.Permissions.Deny
		for _, rule := range []string{"Read(.env)", "Read(~/.ssh/**)", "Bash(git reset --hard*)"} {
			if slices.Contains(deny, rule) != guarded {
				t.Errorf("with %q, %s in %v", value, rule, deny)
			}
		}
		if !slices.Contains(settings.Permissions.Ask, "Bash(stackrudder set *STACKRUDDER_GUARD*)") {
			t.Errorf("with %q an agent can change it unasked: %v", value, settings.Permissions.Ask)
		}
		if !slices.Contains(deny, "Bash(x)") {
			t.Errorf("with %q the caller's rule was lost: %v", value, deny)
		}
	}
}

// Programs that drive Claude, such as Orca or the Agent SDK, pass these options themselves.
func TestCallerOptionsAreMerged(t *testing.T) {
	file := filepath.Join(t.TempDir(), "extra.md")
	if err := os.WriteFile(file, []byte("FROM FILE"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := start(t, nil, "--settings", `{"fastMode":false,"permissions":{"allow":["Bash(y)"],"ask":["Bash(z)"],"deny":["Bash(x)"]},"hooks":{"Stop":[{"hooks":[{"type":"command","command":"theirs"}]}]},"sandbox":{"excludedCommands":["docker *"]}}`,
		"--append-system-prompt", "EXTRA", "--append-system-prompt-file="+file, "--agents", `{"helper":{"description":"d","prompt":"p"}}`, "-p", "hi")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(s.args[6:], []string{"-p", "hi"}) {
		t.Errorf("args: %q", s.args)
	}
	body, _ := os.ReadFile(s.args[1])
	var settings map[string]any
	if err := json.Unmarshal(body, &settings); err != nil || settings["fastMode"] != false {
		t.Errorf("their setting is missing: %s", body)
	}
	if !slices.Contains(s.settings.Permissions.Deny, "Bash(x)") || !slices.Contains(s.settings.Permissions.Deny, "Read(.env)") {
		t.Errorf("deny rules: %v", s.settings.Permissions.Deny)
	}
	if allow, ask := s.settings.Permissions.Allow, s.settings.Permissions.Ask; !slices.Contains(allow, "Bash(y)") || !slices.Contains(allow, "Bash(stackrudder work)") ||
		!slices.Contains(ask, "Bash(z)") || !slices.Contains(ask, "Bash(stackrudder mcp --write *)") || !slices.Contains(ask, "Bash(stackrudder review * --trust)") {
		t.Errorf("allow rules: %q, ask rules: %q", allow, ask)
	}
	if excluded := s.settings.Sandbox.ExcludedCommands; !slices.Contains(excluded, "docker *") || !slices.Contains(excluded, "stackrudder work *") {
		t.Errorf("commands outside the sandbox: %q", excluded)
	}
	var commands []string
	for _, g := range s.settings.Hooks["Stop"] {
		for _, h := range g.Hooks {
			commands = append(commands, h.Command)
		}
	}
	if len(commands) != 2 || !slices.Contains(commands, "theirs") {
		t.Errorf("Stop hooks: %v", commands)
	}
	if !strings.Contains(s.instructions, "# Working agreement") || !strings.Contains(s.instructions, "EXTRA") || !strings.Contains(s.instructions, "FROM FILE") {
		t.Error("their prompt or ours is missing")
	}
	var agents map[string]any
	if err := json.Unmarshal([]byte(s.args[5]), &agents); err != nil || agents["worker"] == nil || agents["helper"] == nil {
		t.Errorf("agents: %s", s.args[5])
	}
}

func TestStatusLineKeepsTheUsersOwn(t *testing.T) {
	s, err := start(t, nil)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(s.args[1])
	var settings struct{ StatusLine map[string]any }
	if err := json.Unmarshal(body, &settings); err != nil || settings.StatusLine["command"] != `'/opt/it'\''s/stackrudder' status` {
		t.Fatalf("status line: %s", body)
	}

	s, err = start(t, map[string]string{"settings.json": `{"statusLine":{"type":"command","command":"cat # theirs","padding":1}}`})
	if err != nil {
		t.Fatal(err)
	}
	body, _ = os.ReadFile(s.args[1])
	if err := json.Unmarshal(body, &settings); err != nil || settings.StatusLine["padding"] != 1.0 {
		t.Fatalf("status line: %s", body)
	}
	command := settings.StatusLine["command"].(string)
	if !strings.HasSuffix(command, `'/opt/it'\''s/stackrudder' status`) {
		t.Fatalf("ours is missing: %s", command)
	}
	cmd := fake.Shell(command)
	cmd.Stdin = strings.NewReader(`{"session_id":"s"}`)
	out, _ := cmd.Output() // ours does not exist here
	if string(out) != `{"session_id":"s"}` {
		t.Fatalf("theirs did not get the input: %q", out)
	}
}

func TestTheUserLeavesSectionsAndSkillsOut(t *testing.T) {
	user := t.TempDir()
	for _, name := range []string{"mine", "theirs"} {
		if err := os.MkdirAll(filepath.Join(user, "skills", name), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(user, "skills", name, "SKILL.md"), []byte("---\nname: "+name+"\n---\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if got := Skills(user); !slices.Equal(got, []string{"mine", "theirs"}) {
		t.Errorf("Skills = %v", got)
	}
	args, _, err := Claude(user, t.TempDir(), "/bin/echo", nil, []string{"PATH=/bin", "STACKRUDDER_SECTIONS_OFF=memory, Long work", "STACKRUDDER_SKILLS_OFF=theirs"})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(args[3])
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)
	if strings.Contains(text, "## Memory") || strings.Contains(text, "## Long work") || !strings.Contains(text, "## Changes") || !strings.Contains(text, "## Risk and review") {
		t.Errorf("the wrong sections:\n%s", text)
	}
	body, err = os.ReadFile(args[1])
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Skills map[string]string `json:"skillOverrides"`
	}
	if err := json.Unmarshal(body, &settings); err != nil || len(settings.Skills) != 1 || settings.Skills["theirs"] != "off" {
		t.Errorf("skillOverrides %v, %v", settings.Skills, err)
	}
}

func TestTheBestModelsWork(t *testing.T) {
	args, _, err := Claude(t.TempDir(), t.TempDir(), "/bin/echo", []string{"hi"}, []string{"PATH=/bin", "STACKRUDDER_MODELS=best"})
	if err != nil {
		t.Fatal(err)
	}
	var agents map[string]struct{ Model string }
	if err := json.Unmarshal([]byte(args[slices.Index(args, "--agents")+1]), &agents); err != nil || agents["worker"].Model != "opus" {
		t.Errorf("worker %+v, %v", agents, err)
	}
	body, _ := os.ReadFile(args[3])
	if !strings.Contains(string(body), "runs on your own model") || strings.Contains(string(body), `model: "haiku"`) {
		t.Errorf("the instructions still send work to a cheaper model:\n%s", body)
	}
}

func TestClaudeWorkerEffort(t *testing.T) {
	for given, want := range map[string]string{"": "high", "low": "low"} {
		_, env, err := Claude(t.TempDir(), t.TempDir(), "/bin/echo", nil, []string{"PATH=/bin", "STACKRUDDER_WORKER_EFFORT=high", "CLAUDE_CODE_SUBAGENT_EFFORT=" + given})
		if err != nil {
			t.Fatal(err)
		}
		if got := lookup(env, "CLAUDE_CODE_SUBAGENT_EFFORT"); got != want {
			t.Errorf("%q: %q", given, got)
		}
	}
}
