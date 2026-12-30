package launch

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/clients"
	"github.com/TheHypnoo/stackrudder/internal/fake"
)

func TestOpenCodeKeepsCallerOptions(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, "cache with spaces")
	s := clients.Session{Cache: cache, Binary: filepath.Join(dir, "it's a binary"), Env: []string{
		"PATH=/bin", "OPENCODE_CONFIG=/caller/config.jsonc",
		`OPENCODE_CONFIG_CONTENT={"model":"demo","plugin":[["local",{"option":true}]],"instructions":["mine.md"]}`,
	}}
	_, env, err := OpenCode(s)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Model        string
		Plugin       []json.RawMessage
		Instructions []string
	}
	if err := json.Unmarshal([]byte(lookup(env, "OPENCODE_CONFIG_CONTENT")), &config); err != nil {
		t.Fatal(err)
	}
	if config.Model != "demo" || len(config.Plugin) != 2 || string(config.Plugin[0]) != `["local",{"option":true}]` || len(config.Instructions) != 2 || config.Instructions[0] != "mine.md" || lookup(env, "OPENCODE_CONFIG") != "/caller/config.jsonc" {
		t.Fatal(config)
	}
	var address string
	if err := json.Unmarshal(config.Plugin[1], &address); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "file" {
		t.Fatal(address, err)
	}
	file := u.Path
	if runtime.GOOS == "windows" {
		file = strings.TrimPrefix(file, "/")
	}
	code, err := os.ReadFile(file)
	if err != nil || !strings.Contains(string(code), strings.ReplaceAll(s.Binary, `\`, `\\`)) || strings.Contains(string(code), "__BINARY__") {
		t.Fatal("missing or unsafe plugin path", err)
	}
	if text, err := os.ReadFile(config.Instructions[1]); err != nil || !strings.Contains(string(text), "stackrudder work") {
		t.Fatal("missing instructions", err)
	}
	if !strings.HasPrefix(lookup(env, "PATH"), filepath.Join(cache, "bin")+string(os.PathListSeparator)) {
		t.Fatal("missing command shim")
	}
}

func TestOpenCodeSettingsAndOptOut(t *testing.T) {
	for _, bad := range []string{"null", "{", `{"plugin":"file"}`, `{"instructions":null}`} {
		if _, _, err := OpenCode(clients.Session{Cache: t.TempDir(), Env: []string{"OPENCODE_CONFIG_CONTENT=" + bad}}); err == nil {
			t.Errorf("replaced invalid settings %s", bad)
		}
	}
	_, env, err := OpenCode(clients.Session{Cache: t.TempDir(), Env: []string{"STACKRUDDER_CHECK=off"}})
	if err != nil || strings.Contains(lookup(env, "OPENCODE_CONFIG_CONTENT"), "plugin") {
		t.Fatal("off still installed a hook", err)
	}
}

func TestOpenCodeEventBridge(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed to exercise the JavaScript plugin")
	}
	dir := t.TempDir()
	script := `printf '["%s",%s]\n' "$2" "$(cat)" >> calls
case "$2" in
    start) echo '{"hookSpecificOutput":{"additionalContext":"resume plan"}}' ;;
    prompt) echo '{"hookSpecificOutput":{"additionalContext":"previous work finished"}}' ;;
    stop) echo '{"systemMessage":"check result"}' ;;
esac`
	fake.Program(t, dir, "stackrudder", script)
	test, err := os.ReadFile("opencode_test.mjs")
	if err != nil {
		t.Fatal(err)
	}
	plugin := strings.Replace(openCodePlugin, "__BINARY__", strconv.Quote(fake.File(dir, "stackrudder")), 1)
	for file, body := range map[string][]byte{"plugin.mjs": []byte(plugin), "test.mjs": test} {
		if err := os.WriteFile(filepath.Join(dir, file), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(node, "test.mjs")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
