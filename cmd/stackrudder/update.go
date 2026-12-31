package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/finish"
	"github.com/TheHypnoo/stackrudder/internal/system"
)

// version is the release, such as v0.3.0, which scripts/package.sh sets. A build from the
// source has none.
var version = ""

var releases = "https://github.com/TheHypnoo/stackrudder/releases" // replaced by tests

const (
	updateCheck = "STACKRUDDER_UPDATE_CHECK"
	maxDownload = 200 << 20
)

func runUpdate(args []string, out, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 0:
		err = update(out)
	case len(args) == 1 && args[0] == "--check": // what a launch leaves running once a day
		err = checkUpdate()
	default:
		err = errors.New("usage: stackrudder update")
	}
	if err != nil {
		fmt.Fprintln(stderr, "update:", err)
		return 1
	}
	return 0
}

func update(out io.Writer) error {
	if version == "" {
		return errors.New("this is a build from the source: update the checkout and build it again")
	}
	self, err := finish.Self()
	if err != nil {
		return err
	}
	if strings.Contains(filepath.ToSlash(self), "/Cellar/") {
		return errors.New("Homebrew installed it: run brew upgrade thehypnoo/stackrudder/stackrudder")
	}
	tag, err := newestRelease()
	if err != nil {
		return err
	}
	if !newer(tag, version) {
		fmt.Fprintf(out, "%s is the newest release.\n", version)
		return nil
	}
	name := "stackrudder-" + runtime.GOOS + "-" + runtime.GOARCH
	archive, err := download(tag, name+".tar.gz")
	if err != nil {
		return err
	}
	sums, err := download(tag, "SHA256SUMS")
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(archive); !strings.Contains("\n"+string(sums), "\n"+hex.EncodeToString(sum[:])+"  ./"+name+".tar.gz\n") {
		return fmt.Errorf("the checksum of %s does not match, so nothing was changed", name)
	}
	dir, err := os.MkdirTemp("", "stackrudder-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := unpack(archive, dir); err != nil {
		return err
	}
	if err := putRelease(filepath.Join(dir, name), self); err != nil {
		return err
	}
	fmt.Fprintf(out, "Updated from %s to %s. Sessions that are open keep the old one until you start them again.\nIn Codex the next session may ask you to accept the hooks again.\nWhat changed: %s/tag/%s\n", version, tag, releases, tag)
	return nil
}

var releaseTag = regexp.MustCompile(`^v\d{1,6}\.\d{1,6}\.\d{1,6}$`)

// newer compares two releases; anything else is never newer.
func newer(tag, than string) bool {
	if !releaseTag.MatchString(tag) || !releaseTag.MatchString(than) {
		return false
	}
	var a, b [3]int
	fmt.Sscanf(tag, "v%d.%d.%d", &a[0], &a[1], &a[2])
	fmt.Sscanf(than, "v%d.%d.%d", &b[0], &b[1], &b[2])
	return slices.Compare(a[:], b[:]) > 0
}

// newestRelease reads where GitHub sends the address of the latest release, which needs no
// login and has no quota, unlike its API.
func newestRelease() (string, error) {
	client := http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	answer, err := client.Head(releases + "/latest")
	if err != nil {
		return "", err
	}
	answer.Body.Close()
	tag := path.Base(answer.Header.Get("Location"))
	if !releaseTag.MatchString(tag) {
		return "", fmt.Errorf("GitHub did not name the latest release (%s)", answer.Status)
	}
	return tag, nil
}

func download(tag, file string) ([]byte, error) {
	client := http.Client{Timeout: 10 * time.Minute}
	answer, err := client.Get(releases + "/download/" + tag + "/" + file)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	if answer.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", file, answer.Status)
	}
	return io.ReadAll(io.LimitReader(answer.Body, maxDownload))
}

// unpack writes the archive's plain files, all of them inside dir.
func unpack(archive []byte, dir string) error {
	plain, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return err
	}
	files := tar.NewReader(plain)
	for {
		h, err := files.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if !filepath.IsLocal(h.Name) || h.Size > maxDownload {
			return fmt.Errorf("unexpected file %q in the release", h.Name)
		}
		file := filepath.Join(dir, h.Name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return err
		}
		body, err := io.ReadAll(files)
		if err != nil {
			return err
		}
		if err := os.WriteFile(file, body, 0o700); err != nil {
			return err
		}
	}
}

type latest struct {
	Version string
	At      time.Time
}

func latestFile(home string) string { return filepath.Join(home, "latest.json") }

// checkUpdate keeps the newest release's name for the next launch. A failure counts as a
// look too, so that without a network not every launch tries.
func checkUpdate() error {
	home, err := stackrudderHome()
	if err != nil {
		return err
	}
	tag, failed := newestRelease()
	body, err := json.Marshal(latest{tag, time.Now()})
	if err != nil {
		return err
	}
	return errors.Join(failed, os.WriteFile(latestFile(home), body, 0o600))
}

// announceUpdate says that there is a newer release and, once a day, looks for one without
// holding up the launch.
func announceUpdate(home, self string, stderr io.Writer) {
	if version == "" || os.Getenv(updateCheck) == "off" {
		return
	}
	var seen latest
	if body, err := system.ReadFile(latestFile(home)); err == nil {
		_ = json.Unmarshal(body, &seen) // a damaged file is written again
	}
	if newer(seen.Version, version) {
		fmt.Fprintf(stderr, "StackRudder %s is available, and this is %s. Update with: stackrudder update\n", seen.Version, version)
	}
	if time.Since(seen.At) > 24*time.Hour {
		if err := os.MkdirAll(home, 0o700); err != nil {
			return
		}
		look := exec.Command(self, "update", "--check")
		detach(look)
		if look.Start() == nil {
			_ = look.Process.Release()
		}
	}
}
