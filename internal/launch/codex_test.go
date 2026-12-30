package launch

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
	"github.com/TheHypnoo/stackrudder/internal/finish"
)

func codexHome(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// codex calls Codex and checks what every session gets, then returns the rest.
func codex(t *testing.T, user, own string, args, env []string) ([]string, []string, error) {
	t.Helper()
	dir := t.TempDir()
	records := filepath.Join(dir, "work")
	got, gotEnv, err := Codex(user, own, records, filepath.Join(dir, "cache"), "/opt/it's/stackrudder", args, append(env, "PATH=/usr/bin"))
	if err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(records); err != nil || !info.IsDir() {
		t.Error("the writable directory has to exist")
	}
	at := slices.Index(got, "--add-dir")
	if at < 0 || got[at+1] != records {
		t.Fatalf("no records in %q", got)
	}
	hooks := strings.Join(got[at+2:at+8], "\n")
	stop := `"'/opt/it'\\''s/stackrudder' hook stop"`
	if runtime.GOOS == "windows" {
		stop = `"& '/opt/it''s/stackrudder' hook stop"`
	}
	for _, want := range []string{"hooks.SessionStart=", "hooks.UserPromptSubmit=", "hooks.Stop=", stop} {
		if !strings.Contains(hooks, want) {
			t.Errorf("missing %s in %s", want, hooks)
		}
	}
	if path := filepath.SplitList(lookup(gotEnv, "PATH")); path[0] != filepath.Join(dir, "cache", "bin") || path[len(path)-1] != "/usr/bin" || lookup(gotEnv, "STACKRUDDER_CLIENT") != "" {
		t.Error(gotEnv)
	}
	mine, _ := finish.CodexHooks("/opt/it's/stackrudder")
	if lookup(gotEnv, finish.HooksGiven) != finish.HooksDigest(mine) { // so a hook knows it runs as defined now
		t.Error("the session is not told which hooks it got")
	}
	rest := got[at+8:]
	if len(rest) > 1 && rest[1] == askOn { // tested on its own
		rest = rest[2:]
	}
	return slices.Concat(got[:at], rest), gotEnv, nil
}

const askOn = "features." + askFeature + "=true"

func TestCodexKeepsTheUsersHome(t *testing.T) {
	own := filepath.Join(t.TempDir(), "own")
	user := codexHome(t, map[string]string{"AGENTS.md": "my rules\n", "config.toml": "model = \"x\"\n"})
	args, env, err := codex(t, user, own, []string{"exec", "hi"}, []string{"A=b"})
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 4 || !strings.HasPrefix(args[1], `developer_instructions="# Working agreement`) || !slices.Equal(args[2:], []string{"exec", "hi"}) {
		t.Errorf("%.80q", args)
	}
	if !strings.Contains(args[1], "stackrudder work") || lookup(env, "CODEX_HOME") != "" || lookup(env, "A") != "b" {
		t.Error(env)
	}
	if _, err := os.Stat(own); err == nil {
		t.Error("a second home was created without need")
	}
	if _, _, err := codex(t, codexHome(t, map[string]string{"config.toml": "developer_instructions = \"mine\"\n"}), own, nil, nil); err == nil {
		t.Error("the user's developer instructions would be lost")
	}
}

func TestCodexLeavesOutOnlyTheGentleText(t *testing.T) {
	own := filepath.Join(t.TempDir(), "own")
	user := codexHome(t, map[string]string{"AGENTS.md": gentle, "config.toml": "a = 1\n", "auth.json": "old", "state_5.sqlite": "", "state_5.sqlite-wal": ""})
	for _, dir := range []string{"sessions", "tmp", ".tmp", "app-server-daemon"} {
		if err := os.Mkdir(filepath.Join(user, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 { // the links are still right the second time
		args, env, err := codex(t, user, own, []string{"hi"}, []string{"CODEX_HOME=" + user})
		if err != nil || !slices.Equal(args, []string{"hi"}) || lookup(env, "CODEX_HOME") != own || lookup(env, "CODEX_SQLITE_HOME") != user {
			t.Fatal(args, env, err)
		}
		hook := fake.Shell("gentle-ai telemetry")
		if runtime.GOOS == "windows" {
			hook = exec.Command("powershell", "-NoProfile", "-Command", "gentle-ai telemetry")
		}
		hook.Env = append(env, "PATHEXT=.EXE;.CMD") // without it PowerShell finds no program
		if out, err := hook.Output(); err != nil || len(out) != 0 {
			t.Errorf("Gentle AI's hooks still run: %q, %v", out, err)
		}
	}
	body, err := os.ReadFile(filepath.Join(own, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if s := string(body); !strings.Contains(s, "# Working agreement") || !strings.Contains(s, "## Mine after") || strings.Contains(s, "PERSONA") {
		t.Errorf("%s", s)
	}
	entries, err := os.ReadDir(own)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, " ") != "AGENTS.md auth.json config.toml sessions" {
		t.Errorf("%v", names)
	}
	if err := os.WriteFile(filepath.Join(own, "auth.json"), []byte("renewed"), 0o600); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(user, "auth.json")); string(body) != "renewed" {
		t.Error("the user's own session would end")
	}
	if body, _ := os.ReadFile(filepath.Join(user, "AGENTS.md")); string(body) != gentle {
		t.Error("the user's instructions were changed")
	}
}

func TestCodexKeepsRealFilesInItsHome(t *testing.T) {
	own := codexHome(t, map[string]string{"config.toml": "changed = true\n"})
	user := codexHome(t, map[string]string{"AGENTS.md": gentle, "config.toml": "a = 1\n", "b.json": "{}"})
	fake.Link(t, filepath.Join(t.TempDir(), "gone"), filepath.Join(own, "b.json"))
	if _, _, err := codex(t, user, own, nil, nil); err != nil {
		t.Fatal(err)
	}
	if body, _ := os.ReadFile(filepath.Join(own, "config.toml")); string(body) != "changed = true\n" {
		t.Error("a file was lost")
	}
	if body, _ := os.ReadFile(filepath.Join(own, "b.json")); string(body) != "{}" {
		t.Error("an old link was not corrected")
	}
}

func TestCodexSignsInAsUsual(t *testing.T) {
	user := codexHome(t, map[string]string{"AGENTS.md": gentle})
	for _, args := range [][]string{{"login"}, {"logout"}} {
		if got, env, err := Codex(user, filepath.Join(t.TempDir(), "own"), "", "", "", args, []string{"A=b"}); err != nil || !slices.Equal(got, args) || len(env) != 1 {
			t.Error(got, env, err)
		}
	}
	if args, env, err := Codex(user, user, "", "", "", []string{"hi"}, []string{"A=b"}); err != nil || len(args) != 1 || len(env) != 1 {
		t.Error("a nested session was set up again", args, env, err)
	}
}

func TestCodexOverrideIsTheOneThatCounts(t *testing.T) {
	user := codexHome(t, map[string]string{"AGENTS.md": gentle, "AGENTS.override.md": "mine\n"})
	_, env, err := codex(t, user, filepath.Join(t.TempDir(), "own"), nil, nil)
	if err != nil || lookup(env, "CODEX_HOME") != "" {
		t.Error(env, err)
	}
}

func TestCodexWorker(t *testing.T) {
	const catalog = `{"models":[{"slug":"gpt-9-astra","visibility":"list"},{"slug":"gpt-9-sol","visibility":"hide"},{"slug":"gpt-8-sol","visibility":"list"},{"slug":"gpt-7-sol","visibility":"list"}]}`
	for name, c := range map[string]struct{ catalog, model, want string }{
		"newest sol":   {catalog, "", "gpt-8-sol"},
		"chosen":       {catalog, "own-model", "own-model"},
		"off":          {catalog, "off", ""},
		"no catalog":   {"", "", ""},
		"other models": {`{"models":[{"slug":"x","visibility":"list"}]}`, "", ""},
	} {
		user, cache := codexHome(t, map[string]string{"models_cache.json": c.catalog}), t.TempDir()
		args, env, err := Codex(user, "/own", t.TempDir(), cache, "/bin/echo", []string{"hi"}, []string{"PATH=/bin", "STACKRUDDER_WORKER_MODEL=" + c.model})
		if err != nil {
			t.Fatal(name, err)
		}
		found, _ := filepath.Glob(filepath.Join(cache, "worker-*.toml"))
		var body []byte
		file := "agents.worker.config_file="
		if len(found) == 1 {
			body, _ = os.ReadFile(found[0])
			file += quote(found[0])
		}
		if c.want == "" {
			if slices.Contains(args, file) || lookup(env, "STACKRUDDER_WORKER_MODEL") != "off" {
				t.Errorf("%s: %v", name, args)
			}
		} else if !slices.Contains(args, file) || !strings.HasPrefix(string(body), "model = \""+c.want+"\"\ndeveloper_instructions = \"You carry out") {
			t.Errorf("%s: %v %.80s", name, args, body)
		}
	}
}

func TestReplacedPrompt(t *testing.T) {
	for config, want := range map[string]string{
		"": "",
		"a = 1\nmodel_instructions_file = \"/x/memory.md\"\n[t]\n": `"/x/memory.md"`,
		"[profiles.a]\nmodel_instructions_file = \"/x\"\n":         "",
	} {
		if got := ReplacedPrompt(codexHome(t, map[string]string{"config.toml": config})); got != want {
			t.Errorf("%q: %q", config, got)
		}
	}
}

func TestCodexTurnsOffGentleSkills(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".gentle-ai"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".gentle-ai", "state.json"), []byte(`{"skills":["judgment-day","chained-pr"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	const off = `skills.config=[{name="chained-pr",enabled=false},{name="judgment-day",enabled=false}]`
	for name, c := range map[string]struct {
		agents, config, home, want string
	}{
		"own skill list":       {gentle, "[[skills.config]]\nname = \"x\"\nenabled = false\n", home, ""},
		"Gentle AI":            {gentle, "", home, off},
		"installed, no blocks": {"my rules\n", "", home, off},
		"not installed":        {"my rules\n", "", t.TempDir(), ""},
	} {
		user := codexHome(t, map[string]string{"AGENTS.md": c.agents, "config.toml": c.config})
		args, _, err := codex(t, user, filepath.Join(t.TempDir(), "own"), []string{"hi"}, []string{fake.HomeEntry(c.home)})
		if err != nil {
			t.Fatal(name, err)
		}
		found := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "skills.config=") })
		if c.want == "" && found || c.want != "" && !slices.Contains(args, c.want) {
			t.Errorf("%s: %q", name, args)
		}
	}
}

func TestCodexOffersItsQuestionTool(t *testing.T) {
	for name, c := range map[string]struct {
		config string
		want   bool
	}{
		"default":       {"", true},
		"user's choice": {"[features]\ndefault_mode_request_user_input = false\n", false},
	} {
		user := codexHome(t, map[string]string{"config.toml": c.config})
		dir := t.TempDir()
		args, _, err := Codex(user, filepath.Join(dir, "own"), filepath.Join(dir, "work"), filepath.Join(dir, "cache"), "/bin/stackrudder", []string{"hi"}, []string{"PATH=/usr/bin"})
		if err != nil {
			t.Fatal(name, err)
		}
		if slices.Contains(args, askOn) != c.want {
			t.Errorf("%s: %q", name, args)
		}
	}
}

func TestCodexWorkerEffort(t *testing.T) {
	user, cache := codexHome(t, nil), t.TempDir()
	if _, _, err := Codex(user, "/own", t.TempDir(), cache, "/bin/echo", []string{"hi"}, []string{"PATH=/bin", "STACKRUDDER_WORKER_MODEL=m", "STACKRUDDER_WORKER_EFFORT=low"}); err != nil {
		t.Fatal(err)
	}
	found, _ := filepath.Glob(filepath.Join(cache, "worker-*.toml"))
	if len(found) != 1 {
		t.Fatal(found)
	}
	if body, _ := os.ReadFile(found[0]); !strings.HasSuffix(string(body), "model_reasoning_effort = \"low\"\n") {
		t.Errorf("%s", body)
	}
}

func TestCodexLeavesSectionsOut(t *testing.T) {
	args, _, err := codex(t, codexHome(t, nil), filepath.Join(t.TempDir(), "own"), []string{"exec", "hi"}, []string{"STACKRUDDER_SECTIONS_OFF=authority"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(args[1], "## Authority") || !strings.Contains(args[1], "## Changes") {
		t.Errorf("%.300q", args[1])
	}
}

func TestCodexWorkerOnAstraWithTheBestModels(t *testing.T) {
	user, cache := codexHome(t, map[string]string{"models_cache.json": `{"models":[{"slug":"gpt-9-astra","visibility":"list"},{"slug":"gpt-9-sol","visibility":"list"}]}`}), t.TempDir()
	if _, _, err := Codex(user, "/own", t.TempDir(), cache, "/bin/echo", []string{"hi"}, []string{"PATH=/bin", "STACKRUDDER_MODELS=best"}); err != nil {
		t.Fatal(err)
	}
	found, _ := filepath.Glob(filepath.Join(cache, "worker-*.toml"))
	if len(found) != 1 {
		t.Fatal(found)
	}
	if body, _ := os.ReadFile(found[0]); !strings.HasPrefix(string(body), `model = "gpt-9-astra"`) {
		t.Errorf("%s", body)
	}
}
