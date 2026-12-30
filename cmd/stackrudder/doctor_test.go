package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/fake"
	"github.com/TheHypnoo/stackrudder/internal/finish"
)

func TestDoctorReportsBrokenSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("STACKRUDDER_HOME", home)
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"doctor"}, nil, &out, &stderr); code != 1 || !strings.Contains(out.String(), "✗ "+filepath.Join(home, "settings.json")) {
		t.Errorf("%d\n%s", code, out.String())
	}
}

func TestDoctorDirectLaunch(t *testing.T) {
	dir, home, _, _ := fakeClients(t)
	bin := filepath.Join(dir, "clients")
	if err := os.Remove(fake.File(bin, "codex")); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := runDoctor(&out); code != 0 || strings.Contains(out.String(), "✗") {
		t.Fatalf("direct launch: %d %s", code, out.String())
	}
	if err := os.MkdirAll(filepath.Join(home, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if err := os.WriteFile(filepath.Join(home, "bin", "claude.exe"), []byte("elsewhere"), 0o700); err != nil {
			t.Fatal(err)
		}
	} else if err := os.Symlink("elsewhere", filepath.Join(home, "bin", "claude")); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := runDoctor(&out); code != 1 || !strings.Contains(out.String(), "✗ claude") {
		t.Fatalf("wrong link: %d %s", code, out.String())
	}
	t.Setenv("PATH", dir)
	t.Setenv("STACKRUDDER_HOME", t.TempDir())
	out.Reset()
	if code := runDoctor(&out); code != 1 || !strings.Contains(out.String(), "no client") {
		t.Fatalf("no client: %d %s", code, out.String())
	}
}

func TestDoctorOnlyCodex(t *testing.T) {
	dir, home, _, cmd := fakeClients(t)
	t.Setenv("CODEX_HOME", t.TempDir())
	if err := os.Remove(fake.File(filepath.Join(dir, "clients"), "claude")); err != nil {
		t.Fatal(err)
	}
	cmd("install")
	t.Setenv("PATH", filepath.Join(home, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	var out bytes.Buffer
	if code := runDoctor(&out); code != 1 || !strings.Contains(out.String(), "accept them") {
		t.Fatalf("hooks not yet trusted: %d %s", code, out.String())
	}
	self, err := finish.Self()
	if err != nil {
		t.Fatal(err)
	}
	hooks, err := finish.CodexHooks(self)
	if err != nil {
		t.Fatal(err)
	}
	trusted := filepath.Join(home, "codex-hooks-run")
	if err := os.Mkdir(trusted, 0o700); err != nil {
		t.Fatal(err)
	}
	for i, hook := range hooks {
		if err := os.WriteFile(filepath.Join(trusted, strconv.Itoa(i)), []byte(hook), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	out.Reset()
	if code := runDoctor(&out); code != 0 || !strings.Contains(out.String(), "codex starts through StackRudder") || strings.Contains(out.String(), "claude starts through StackRudder") {
		t.Fatalf("codex only: %d %s", code, out.String())
	}
}
