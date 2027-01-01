package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/fake"
)

// buildRelease builds this program as scripts/package.sh does, with the address of a test server.
func buildRelease(t *testing.T, file, tag, server string) {
	t.Helper()
	if out, err := exec.Command("go", "build", "-ldflags", "-X main.version="+tag+" -X main.releases="+server, "-o", file, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
}

func pack(t *testing.T, dir, name string) []byte {
	t.Helper()
	var body bytes.Buffer
	zip := gzip.NewWriter(&body)
	files := tar.NewWriter(zip)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		content, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err == nil {
			err = files.WriteHeader(&tar.Header{Name: name + "/" + e.Name(), Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg})
		}
		if err == nil {
			_, err = files.Write(content)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := files.Close(); err != nil {
		t.Fatal(err)
	}
	if err := zip.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func TestUpdateInstallsOnlyAVerifiedRelease(t *testing.T) {
	name := "stackrudder-" + runtime.GOOS + "-" + runtime.GOARCH
	var archive, sums atomic.Value // the server reads them from its own goroutine
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			http.Redirect(w, r, "/tag/v0.3.0", http.StatusFound)
		case "/download/v0.3.0/" + name + ".tar.gz":
			w.Write(archive.Load().([]byte))
		case "/download/v0.3.0/SHA256SUMS":
			fmt.Fprint(w, sums.Load())
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	user, release := t.TempDir(), t.TempDir()
	bin := filepath.Join(user, ".local", "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	program := fake.File(bin, "stackrudder")
	buildRelease(t, program, "v0.2.9", server.URL)
	next := fake.File(release, "stackrudder")
	buildRelease(t, next, "v0.3.0", server.URL)
	digest := func(file string) string {
		body, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%x", sha256.Sum256(body))
	}
	if runtime.GOOS != "windows" {
		script, err := os.ReadFile("../../scripts/install.sh")
		if err != nil {
			t.Fatal(err)
		}
		platform, err := exec.Command("uname", "-sm").Output()
		if err != nil {
			t.Fatal(err)
		}
		put(t, release, "install.sh", string(script))
		put(t, release, "PLATFORM", strings.TrimSpace(string(platform)))
		put(t, release, "SHA256SUMS", digest(next)+"  stackrudder")
		put(t, bin, ".stackrudder.sha256", digest(program))
	}
	packed := pack(t, release, name)
	archive.Store(packed)

	home := filepath.Join(user, "sr")
	stackrudder := func(args ...string) (string, error) {
		cmd := exec.Command(program, args...)
		cmd.Env = append(os.Environ(), fake.HomeEntry(user), "STACKRUDDER_HOME="+home)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	sums.Store(strings.Repeat("0", 64) + "  ./" + name + ".tar.gz\n")
	if out, err := stackrudder("update"); err == nil || !strings.Contains(out, "does not match") {
		t.Errorf("a damaged download: %v %s", err, out)
	}
	if out, _ := stackrudder("--version"); !strings.Contains(out, "v0.2.9") {
		t.Fatalf("changed by a damaged download: %s", out)
	}
	sums.Store(fmt.Sprintf("%x  ./%s.tar.gz\n", sha256.Sum256(packed), name))
	if out, err := stackrudder("update"); err != nil || !strings.Contains(out, "from v0.2.9 to v0.3.0") {
		t.Fatalf("%v %s", err, out)
	}
	if out, _ := stackrudder("--version"); !strings.Contains(out, "v0.3.0") {
		t.Errorf("still %s", out)
	}
	if out, err := stackrudder("update"); err != nil || !strings.Contains(out, "v0.3.0 is the newest") {
		t.Errorf("%v %s", err, out)
	}
}

func TestUpdateIsAnnounced(t *testing.T) {
	was := version
	t.Cleanup(func() { version = was })
	home := t.TempDir()
	body, err := json.Marshal(latest{"v0.10.0", time.Now()}) // just looked, so it starts nothing
	if err != nil {
		t.Fatal(err)
	}
	put(t, home, "latest.json", string(body))
	for _, tc := range []struct {
		version, check string
		want           bool
	}{{"v0.9.0", "", true}, {"v0.10.0", "", false}, {"v0.11.0", "", false}, {"", "", false}, {"v0.9.0", "off", false}} {
		version = tc.version
		t.Setenv(updateCheck, tc.check)
		var out bytes.Buffer
		announceUpdate(home, "none", &out)
		if got := strings.Contains(out.String(), "stackrudder update"); got != tc.want {
			t.Errorf("%+v: %q", tc, out.String())
		}
	}
}

func TestUpdateFromSourceIsRefused(t *testing.T) {
	var out bytes.Buffer
	if run([]string{"update"}, nil, &out, &out) == 0 || !strings.Contains(out.String(), "from the source") {
		t.Error(out.String())
	}
}
