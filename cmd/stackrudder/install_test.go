package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
	"github.com/TheHypnoo/stackrudder/internal/finish"
)

// fakeClients puts claude, codex, engram and codegraph in PATH. Each logs its arguments to
// calls, keeps the servers added and removed, and already has codegraph.
func fakeClients(t *testing.T) (dir, home, calls string, cmd func(args ...string) string) {
	t.Helper()
	dir = t.TempDir()
	home, clients := filepath.Join(dir, "sr"), filepath.Join(dir, "clients")
	calls = filepath.Join(dir, "calls")
	if err := os.MkdirAll(clients, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"claude", "codex", "engram", "codegraph"} {
		state := filepath.Join(dir, name+".servers")
		missing := "No MCP server named \\\"$3\\\". Run \\`claude mcp add\\` to add one."
		script := "echo " + name + " \"$@\" >> '" + calls + "'\n" +
			"for last; do :; done\n" +
			`if [ "$1 $2 $3" = "mcp list --json" ]; then
    printf '[{"name":"codegraph"}'
    for server in engram context7; do
        grep -qx "$server" '` + state + `' 2>/dev/null && printf ',{"name":"%s"}' "$server"
    done
    echo ']'
    exit 0
fi
` +
			"[ \"$1 $2\" = 'mcp add' ] && printf '%s\\n' \"$@\" >> '" + state + "'\n" +
			"[ \"$1 $2\" = 'mcp remove' ] && { grep -vx \"$last\" '" + state + "' > '" + state + ".new'; mv '" + state + ".new' '" + state + "'; }\n" +
			"[ \"$1 $2\" = 'mcp get' ] && [ \"$3\" != codegraph ] && { grep -qx \"$3\" '" + state + "' 2>/dev/null && exit 0; echo \"" + missing + "\" >&2; exit 1; }\nexit 0"
		fake.Program(t, clients, name, script)
	}
	t.Setenv("STACKRUDDER_HOME", home)
	fake.Path(t, clients)
	cmd = func(args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := run(args, nil, &out, &stderr); code != 0 {
			t.Fatalf("%v: %s", args, stderr.String())
		}
		return out.String()
	}
	return dir, home, calls, cmd
}

// Install makes the links and, when asked, adds the servers each client lacks; uninstall
// removes exactly that and leaves what was already there.
func TestInstallAndUninstall(t *testing.T) {
	dir, home, calls, cmd := fakeClients(t)
	self, err := finish.Self()
	if err != nil {
		t.Fatal(err)
	}

	said := cmd("install", "--servers")
	for _, name := range []string{"claude", "codex", "opencode", "stackrudder"} {
		if ok, err := placed(self, filepath.Join(home, "bin", name)); err != nil || !ok {
			t.Errorf("%s link: %v %v", name, ok, err)
		}
	}
	if !strings.Contains(said, filepath.Join(home, "bin")) || !strings.Contains(said, "PATH") {
		t.Errorf("install should say how to put the links first in PATH: %s", said)
	}
	log, _ := os.ReadFile(calls)
	for _, want := range []string{
		"claude mcp add -s user engram -- engram mcp --tools=agent",
		"claude mcp add -s user -t http context7 https://mcp.context7.com/mcp",
		"codex mcp add engram -- engram mcp --tools=agent",
		"codex mcp add context7 --url https://mcp.context7.com/mcp",
	} {
		if !strings.Contains(string(log), want+"\n") {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(string(log), "add -s user codegraph") || strings.Contains(string(log), "add codegraph") {
		t.Errorf("a server that was there is added again:\n%s", log)
	}
	if again := cmd("install"); !strings.Contains(again, "PATH") {
		t.Errorf("installing twice should work: %s", again)
	}

	// A file of the user's under a link's name is left alone.
	mine := fake.File(filepath.Join(home, "bin"), "codex")
	os.Remove(mine)
	if err := os.WriteFile(mine, []byte("mine"), 0o700); err != nil {
		t.Fatal(err)
	}
	var refused bytes.Buffer
	if code := run([]string{"install"}, nil, &refused, &refused); code == 0 || !strings.Contains(refused.String(), "remove it first") {
		t.Errorf("a file of the user's was replaced: %d %s", code, refused.String())
	}
	if runtime.GOOS != "windows" { // so is another program's link
		os.Remove(mine)
		other := filepath.Join(dir, "mine")
		if err := os.WriteFile(other, nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(other, mine); err != nil {
			t.Fatal(err)
		}
		refused.Reset()
		if code := run([]string{"install"}, nil, &refused, &refused); code == 0 || !strings.Contains(refused.String(), "points to") {
			t.Errorf("another program's link was replaced: %d %s", code, refused.String())
		}
	}

	os.Remove(calls)
	cmd("uninstall")
	for _, name := range []string{"claude", "opencode", "stackrudder"} {
		if _, err := os.Lstat(fake.File(filepath.Join(home, "bin"), name)); err == nil {
			t.Errorf("the %s link is still there", name)
		}
	}
	if _, err := os.Lstat(mine); err != nil {
		t.Error("a link that is not StackRudder's was removed")
	}
	log, _ = os.ReadFile(calls)
	for _, want := range []string{"claude mcp remove -s user engram", "claude mcp remove -s user context7", "codex mcp remove engram", "codex mcp remove context7"} {
		if !strings.Contains(string(log), want+"\n") {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if strings.Contains(string(log), "codegraph") {
		t.Errorf("a server StackRudder did not add was removed:\n%s", log)
	}
}

// Each link and server goes on or off alone, and off removes only what StackRudder added.
func TestComponentsOneByOne(t *testing.T) {
	_, home, calls, _ := fakeClients(t)
	state := func() map[string]bool {
		on := map[string]bool{}
		for _, c := range components() {
			on[c.Name] = c.On
		}
		return on
	}
	if on := state(); on["link claude"] || on["server engram"] || !on["server codegraph"] {
		t.Fatalf("before: %v", on)
	}
	var out bytes.Buffer
	for _, step := range []struct {
		name string
		on   bool
	}{{"link claude", true}, {"link codex", true}, {"server engram", true}, {"link codex", false}} {
		if err := toggle(step.name, step.on, &out); err != nil {
			t.Fatalf("%v: %v", step, err)
		}
	}
	if on := state(); !on["link claude"] || on["link codex"] || !on["server engram"] || on["server context7"] {
		t.Errorf("after: %v", on)
	}
	if _, err := os.Lstat(fake.File(filepath.Join(home, "bin"), "stackrudder")); err != nil {
		t.Error("a client's link comes with StackRudder's own")
	}
	if err := toggle("server codegraph", false, &out); err == nil || !strings.Contains(err.Error(), "not by StackRudder") {
		t.Errorf("a server the user added was removed: %v", err)
	}
	os.Remove(calls)
	if err := toggle("server engram", false, &out); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(calls)
	for _, want := range []string{"claude mcp remove -s user engram", "codex mcp remove engram"} {
		if !strings.Contains(string(log), want+"\n") {
			t.Errorf("missing %q in:\n%s", want, log)
		}
	}
	if state()["server engram"] {
		t.Error("engram is still on")
	}
}

func TestPartialInstall(t *testing.T) {
	dir, home, calls, cmd := fakeClients(t)
	fake.Program(t, filepath.Join(dir, "clients"), "codex", "exit 1")
	if err := install(true, &bytes.Buffer{}); err == nil {
		t.Fatal("expected second client to fail")
	}
	_, done, err := installedRecord(home)
	if err != nil || len(done) != 1 || done[0] != (added{"claude", "engram"}) {
		t.Fatalf("missing first client: %v %v", done, err)
	}
	cmd("uninstall")
	if log, _ := os.ReadFile(calls); !strings.Contains(string(log), "claude mcp remove -s user engram") {
		t.Fatalf("not removed: %s", log)
	}
}

func TestPartialUninstall(t *testing.T) {
	dir, home, _, cmd := fakeClients(t)
	cmd("install", "--servers")
	client := fake.File(filepath.Join(dir, "clients"), "codex")
	if err := os.Rename(client, client+".away"); err != nil {
		t.Fatal(err)
	}
	if err := uninstall(&bytes.Buffer{}); err == nil {
		t.Error("expected a pending removal")
	}
	_, done, err := installedRecord(home)
	if err != nil || len(done) != 2 || done[0].Client != "codex" || done[1].Client != "codex" {
		t.Fatalf("pending: %v %v", done, err)
	}
	if err := os.Rename(client+".away", client); err != nil {
		t.Fatal(err)
	}
	cmd("uninstall")
	if _, done, err := installedRecord(home); err != nil || len(done) > 0 {
		t.Fatal(done, err)
	}
}

func TestPartialToggleFromExistingRecord(t *testing.T) {
	dir, home, _, _ := fakeClients(t)
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "installed.json"), []byte(`[{"Client":"codex","Server":"engram"},{"Client":"claude","Server":"context7"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(fake.File(filepath.Join(dir, "clients"), "codex")); err != nil {
		t.Fatal(err)
	}
	if err := toggle("server engram", false, &bytes.Buffer{}); err == nil {
		t.Error("missing client must leave a pending removal")
	}
	_, done, err := installedRecord(home)
	if err != nil || len(done) != 2 {
		t.Fatalf("lost existing record: %v %v", done, err)
	}
}

func TestPartialCleanupAfterLookupError(t *testing.T) {
	dir, home, _, cmd := fakeClients(t)
	cmd("install", "--servers")
	fake.Program(t, filepath.Join(dir, "clients"), "codex", "echo 'config unreadable' >&2\nexit 1")
	if err := uninstall(&bytes.Buffer{}); err == nil {
		t.Error("expected a lookup error")
	}
	_, done, err := installedRecord(home)
	if err != nil || len(done) != 2 || done[0].Client != "codex" || done[1].Client != "codex" {
		t.Fatalf("lost pending removals: %v %v", done, err)
	}
}

func TestPartialInstallLookupError(t *testing.T) {
	dir, _, _, _ := fakeClients(t)
	fake.Program(t, filepath.Join(dir, "clients"), "claude", "if [ \"$2\" = get ]; then echo 'invalid config' >&2; exit 1; fi\nexit 0")
	if err := install(true, &bytes.Buffer{}); err == nil {
		t.Fatal("lookup error treated as permission to add a server")
	}
}

func TestPartialUninstallAlreadyRemoved(t *testing.T) {
	dir, home, _, cmd := fakeClients(t)
	cmd("install", "--servers")
	for _, name := range adapters.Managed() {
		if err := os.Remove(filepath.Join(dir, name+".servers")); err != nil {
			t.Fatal(err)
		}
	}
	cmd("uninstall")
	if _, done, err := installedRecord(home); err != nil || len(done) > 0 {
		t.Fatal(done, err)
	}
}

func TestMissingServerDiagnostic(t *testing.T) {
	dir, _, _, _ := fakeClients(t)
	for _, tc := range []struct {
		client, message string
		absent          bool
	}{
		{"claude", "No MCP server named \"engram\". See help for details.", true},
		{"codex", "invalid config", false},
		{"claude", "No MCP server named \"other\".", false},
		{"codex", "Error: No MCP server named 'engram' found in malformed config.", false},
	} {
		client := filepath.Join(dir, "clients", tc.client)
		fake.Program(t, filepath.Join(dir, "clients"), tc.client, "cat >&2 <<'END'\n"+tc.message+"\nEND\nexit 1")
		present, err := serverPresent(client, added{tc.client, "engram"})
		if present || (err == nil) != tc.absent || err != nil && !strings.Contains(err.Error(), tc.message) {
			t.Errorf("%s: present=%v err=%v", tc.message, present, err)
		}
	}
}

func TestUnknownComponentLookup(t *testing.T) {
	dir, _, _, _ := fakeClients(t)
	fake.Program(t, filepath.Join(dir, "clients"), "codex", "echo 'config unreadable' >&2\nexit 1")
	for _, c := range components() {
		if c.Name == "server codegraph" {
			if !strings.Contains(c.Help, "? codex") || !strings.Contains(c.Help, "✓ claude") {
				t.Fatal(c.Help)
			}
			return
		}
	}
	t.Fatal("missing component")
}

func TestMissingServerDiagnosticUsesCodexJSON(t *testing.T) {
	dir, _, _, _ := fakeClients(t)
	client := filepath.Join(dir, "clients", "codex")
	for _, tc := range []struct {
		list             string
		present, invalid bool
	}{
		{`[{"name":"engram","enabled":false}]`, true, false},
		{`[{"name":"other"}]`, false, false},
		{`[]`, false, false},
		{`null`, false, true},
		{`[{"unrecognized":"value"}]`, false, true},
		{`not-json`, false, true},
	} {
		fake.Program(t, filepath.Join(dir, "clients"), "codex", "[ \"$*\" = 'mcp list --json' ] || exit 2\necho '"+tc.list+"'")
		present, err := serverPresent(client, added{"codex", "engram"})
		if present != tc.present || (err != nil) != tc.invalid {
			t.Errorf("%s: present=%v err=%v", tc.list, present, err)
		}
	}
}
