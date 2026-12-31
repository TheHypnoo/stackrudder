package fake

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Git's shells share one /tmp, the TEMP of the first that starts. A test that removes its own
// TEMP must not leave the shells of other tests without it.
func TestProgramsDoNotShareTheirTemp(t *testing.T) {
	bin, own := t.TempDir(), filepath.Join(t.TempDir(), "own")
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	Program(t, bin, "first", `cd "$TEMP" && pwd -W; cd /; read -r end`)
	Program(t, bin, "second", "echo hello")

	first := exec.Command(File(bin, "first"))
	first.Env = append(os.Environ(), "TEMP="+own, "TMP="+own)
	in, err := first.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := first.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	defer first.Wait()
	defer in.Close()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || filepath.Base(strings.TrimSpace(line)) != "own" {
		t.Errorf("its own TEMP: %q %v", line, err)
	}
	if err := os.RemoveAll(own); err != nil {
		t.Fatal(err)
	}
	if got, err := exec.Command(File(bin, "second")).CombinedOutput(); err != nil || string(got) != "hello\n" {
		t.Errorf("%q %v", got, err)
	}
}

// The same goes for a shell whose environment names no folder at all.
func TestShellWithoutTempKeepsTheirs(t *testing.T) {
	first := Shell("echo up; read -r end", "USERPROFILE=/nowhere")
	in, err := first.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := first.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	defer first.Wait()
	defer in.Close()
	if _, err := bufio.NewReader(out).ReadString('\n'); err != nil {
		t.Fatal(err)
	}
	if got, err := Shell("echo hello").CombinedOutput(); err != nil || string(got) != "hello\n" {
		t.Errorf("%q %v", got, err)
	}
}
