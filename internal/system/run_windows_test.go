package system

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// These tests start their own binary as a parent, which starts a child that sleeps.
func TestMain(m *testing.M) {
	switch os.Getenv("ROLE") {
	case "sleeper":
		time.Sleep(time.Minute)
		return
	case "client": // leaves a sleeper running, and exits only when told
		child := exec.Command(os.Args[0])
		child.Env = append(os.Environ(), "ROLE=sleeper")
		if child.Start() != nil {
			os.Exit(9)
		}
		os.WriteFile(os.Getenv("PIDS"), []byte(strconv.Itoa(os.Getpid())+" "+strconv.Itoa(child.Process.Pid)), 0o600)
		if os.Getenv("EXIT") != "" {
			os.Exit(7)
		}
		time.Sleep(time.Minute)
		return
	case "launcher":
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), "ROLE=client")
		_ = Run(cmd, false, func() {})
		return
	}
	os.Exit(m.Run())
}

func running(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	state, _ := windows.WaitForSingleObject(h, 0)
	return state == uint32(windows.WAIT_TIMEOUT)
}

func gone(pid int) bool {
	for range 50 {
		if !running(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}

// pids waits for the client's own and its child's.
func pids(t *testing.T, file string) (client, child int) {
	t.Helper()
	for range 100 {
		body, _ := os.ReadFile(file)
		if a, b, ok := strings.Cut(string(body), " "); ok {
			client, _ = strconv.Atoi(a)
			child, _ = strconv.Atoi(b)
			t.Cleanup(func() {
				if p, err := os.FindProcess(child); err == nil {
					_ = p.Kill()
				}
			})
			return client, child
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the client did not start")
	return 0, 0
}

// A program that kills the launcher, as it would kill the client, must not leave the client
// running; what the client started on purpose goes on, as on other systems.
func TestClientEndsWithItsLauncher(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pids")
	launcher := exec.Command(os.Args[0])
	launcher.Env = append(os.Environ(), "ROLE=launcher", "PIDS="+file)
	if err := launcher.Start(); err != nil {
		t.Fatal(err)
	}
	client, child := pids(t, file)
	if !running(client) {
		t.Fatal("the client is not running")
	}
	_ = launcher.Process.Kill()
	_ = launcher.Wait()
	if !gone(client) {
		t.Error("the client outlived its launcher")
	}
	if !running(child) {
		t.Error("what the client started was ended too")
	}
}

func TestLimitEndsEveryProcess(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pids")
	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "ROLE=client", "PIDS="+file)
	ended := make(chan error, 1)
	go func() { ended <- Run(cmd, true, func() {}) }()
	client, child := pids(t, file)
	cancel()
	if err := <-ended; err == nil {
		t.Error("a cancelled run reports success")
	}
	if !gone(client) || !gone(child) {
		t.Error("a process outlived the limit")
	}
}

func TestExitCodeIsKept(t *testing.T) {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "ROLE=client", "EXIT=1", "PIDS="+filepath.Join(t.TempDir(), "pids"))
	_ = Run(cmd, false, func() {})
	pids(t, cmd.Env[len(cmd.Env)-1][len("PIDS="):])
	if code := cmd.ProcessState.ExitCode(); code != 7 {
		t.Errorf("exit code %d", code)
	}
}
