package codex

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/budget"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
	"github.com/TheHypnoo/stackrudder/internal/replay"
)

type output struct{ data bytes.Buffer }

func (o *output) Write(p []byte) (int, error) {
	if len(p) > 32<<20-o.data.Len() {
		return 0, fmt.Errorf("Codex output exceeds 32 MiB")
	}
	return o.data.Write(p)
}

func resolve(dir string) (string, error) {
	if dir == "" {
		return "", fmt.Errorf("explicit directory required")
	}
	// Resolve links in PWD too. Join and Abs would collapse link/..
	// before the filesystem can determine its physical parent.
	path := dir
	if !filepath.IsAbs(dir) {
		cwd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = cwd + string(filepath.Separator) + dir
	}
	abs, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	want, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	got, err := os.Stat(abs)
	if err != nil {
		return "", err
	}
	if !os.SameFile(want, got) {
		return "", fmt.Errorf("ambiguous directory path")
	}
	return abs, nil
}

func Execute(ctx context.Context, r policy.Request, state, workspace string, write bool) (replay.Trial, error) {
	var zero replay.Trial
	session, err := orchestration.Prepare(r, Terminal{})
	if err != nil {
		return zero, err
	}
	if write != (r.Controls.Safety == "isolated-workspace") {
		return zero, fmt.Errorf("lookup requires --live; bug and feature require --live-write")
	}
	dir, work, err := Locations(state, workspace)
	if err != nil {
		return zero, err
	}
	proc, err := process(ctx, session.Invocation, work, write)
	if err != nil {
		return zero, err
	}
	if err := budget.Reserve(dir, r.ID); err != nil {
		return zero, err
	}
	start := time.Now()
	if err := proc.run(ctx); err != nil {
		return zero, err
	}
	ms := uint32(time.Since(start).Milliseconds())
	trial, err := session.Collect(&proc.stream.data)
	if err != nil {
		return zero, err
	}
	trial.Measurements.ElapsedMS = &ms
	return trial, nil
}

func Locations(state, workspace string) (string, string, error) {
	work, err := resolve(workspace)
	if err != nil {
		return "", "", err
	}
	dir, err := resolve(state)
	if err != nil {
		return "", "", err
	}
	if err := separate(work, dir); err != nil {
		return "", "", err
	}
	if err := separate(dir, work); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(filepath.Join(work, ".git")); err != nil {
		return "", "", fmt.Errorf("expected a Git workspace root")
	}
	return dir, work, nil
}

type processRun struct {
	cmd    *exec.Cmd
	stream output
}

func process(ctx context.Context, invocation orchestration.Invocation, work string, write bool) (*processRun, error) {
	sandbox := "read-only"
	if write {
		sandbox = "workspace-write"
	}

	args := append([]string{"exec", "--ephemeral", "--sandbox=" + sandbox}, invocation.Argv[2:]...)
	cmd := exec.CommandContext(ctx, "codex", args...)
	if cmd.Err != nil {
		return nil, cmd.Err
	}
	cmd.Dir = work
	cmd.Stdin = strings.NewReader(invocation.Stdin)
	proc := &processRun{cmd: cmd}
	cmd.Stdout = &proc.stream
	cmd.WaitDelay = 2 * time.Second
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return proc, nil
}

func (p *processRun) run(ctx context.Context) error {

	if err := p.cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("Codex execution failed: %w", err)
	}
	return nil
}

func StepExecutor(work string) orchestration.ExecuteStep {
	return func(ctx context.Context, s policy.Step) (replay.Measurements, string, error) {
		var zero replay.Measurements
		inv := (Terminal{}).Prepare(policy.Plan{Prompt: s.Prompt, Model: s.Model, Effort: s.Effort})
		if s.Role == "reviewer" {
			f, err := os.CreateTemp("", "stackrudder-review-*.json")
			if err != nil {
				return zero, "", err
			}
			defer os.Remove(f.Name())
			_, writeErr := f.WriteString(policy.ReviewSchema)
			closeErr := f.Close()
			if writeErr != nil {
				return zero, "", writeErr
			}
			if closeErr != nil {
				return zero, "", closeErr
			}
			inv = WithReviewSchema(inv, f.Name())
		}
		proc, err := process(ctx, inv, work, s.Write)
		if err != nil {
			return zero, "", err
		}
		if err := proc.run(ctx); err != nil {
			return zero, "", err
		}
		observe := Observe
		if s.Role == "reviewer" {
			observe = ObserveReview
		}
		obs, err := observe(&proc.stream.data)
		return obs.Measurements, obs.Message, err
	}
}

// Check identities too: spelling can differ on case-insensitive volumes.
func separate(parent, child string) error {
	root, err := os.Stat(parent)
	if err != nil {
		return err
	}
	for {
		info, err := os.Stat(child)
		if err != nil {
			return err
		}
		if os.SameFile(info, root) {
			return fmt.Errorf("session and workspace must be separate")
		}
		next := filepath.Dir(child)
		if next == child {
			return nil
		}
		child = next
	}
}
