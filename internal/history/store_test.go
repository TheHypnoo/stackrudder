package history_test

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/TheHypnoo/stackrudder/internal/history"
	"github.com/TheHypnoo/stackrudder/internal/orchestration"
	"github.com/TheHypnoo/stackrudder/internal/policy"
)

func TestMain(m *testing.M) {
	if _, err := exec.LookPath("sqlite3"); err != nil && runtime.GOOS == "windows" {
		fmt.Println("skipped: needs sqlite3, which Windows does not bring")
		return
	}
	os.Exit(m.Run())
}

func TestReopenPreservesBudgetAndEvidence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := history.Create(dir, 3); err != nil {
		t.Fatal(err)
	}
	s := history.Store{Dir: dir}
	steps := []policy.Step{{Role: "worker"}, {Role: "reviewer"}}
	if err := s.Reserve(context.Background(), "a", steps); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background(), "a", 0); err != nil {
		t.Fatal(err)
	}
	if err := s.Finish(context.Background(), "a", 0, orchestration.Result{Status: "completed", Role: "worker"}); err != nil {
		t.Fatal(err)
	}
	reopened := history.Store{Dir: dir}
	if reopened.Reserve(context.Background(), "a", steps[:1]) == nil || reopened.Reserve(context.Background(), "b", steps) == nil {
		t.Fatal("duplicate or over-budget workflow")
	}
	h, err := reopened.Read()
	if err != nil || h.Limit != 3 || h.Reserved != 2 || len(h.Entries) != 2 || h.Entries[0].Result.Status != "completed" || h.Entries[1].Result.Status != "reserved" {
		t.Fatal(h, err)
	}
}

func TestConcurrentPlansAreAllOrNothing(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := history.Create(dir, 5); err != nil {
		t.Fatal(err)
	}
	s := history.Store{Dir: dir}
	results := make(chan error, 10)
	for i := range 10 {
		go func() {
			results <- s.Reserve(context.Background(), fmt.Sprint(i), []policy.Step{{Role: "worker"}, {Role: "reviewer"}})
		}()
	}
	n := 0
	for range 10 {
		if <-results == nil {
			n++
		}
	}
	h, err := s.Read()
	if err != nil || n != 2 || h.Reserved != 4 || len(h.Entries) != 4 {
		t.Fatal(n, h, err)
	}
}

func TestInterruptedWorkflowRetainsInFlightEvidence(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := history.Create(dir, 2); err != nil {
		t.Fatal(err)
	}
	s := history.Store{Dir: dir}
	steps := []policy.Step{{Role: "worker"}, {Role: "reviewer"}}
	if err := s.Reserve(context.Background(), "a", steps); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(context.Background(), "a", 0); err != nil {
		t.Fatal(err)
	}
	reopened := history.Store{Dir: dir}
	if reopened.Start(context.Background(), "a", 0) == nil {
		t.Fatal("repeated launch allowed")
	}
	h, err := reopened.Read()
	if err != nil || h.Reserved != 2 || len(h.Entries) != 2 || h.Entries[0].Result.Status != "running" || h.Entries[1].Result.Status != "reserved" {
		t.Fatal(h, err)
	}
}

func TestHistoryDoesNotInitializeMissingDatabase(t *testing.T) {
	s := history.Store{Dir: t.TempDir()}
	if _, err := s.Read(); err == nil {
		t.Fatal("accepted a missing database")
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "workflow.db")); !os.IsNotExist(err) {
		t.Fatalf("expected no database: %v", err)
	}
}

func TestHistoryRecoversInterruptedSQLiteWrite(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	if err := history.Create(dir, 2); err != nil {
		t.Fatal(err)
	}
	s := history.Store{Dir: dir}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.Reserve(ctx, "job", []policy.Step{{Role: "worker"}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Start(ctx, "job", 0); err != nil {
		t.Fatal(err)
	}

	// Spill uncommitted pages to disk, then interrupt this temporary writer
	// before it can commit or clean up its rollback journal.
	cmd := exec.CommandContext(ctx, "sqlite3", "-batch", "-bail", "-init", os.DevNull, "workflow.db")
	cmd.Dir = dir
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_, err = fmt.Fprintln(in, `PRAGMA journal_mode=DELETE;
PRAGMA cache_size=2;
PRAGMA cache_spill=ON;
BEGIN IMMEDIATE;
UPDATE session SET cap=99;
UPDATE steps SET report=zeroblob(1048576);
SELECT 'ready';`)
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(out)
	for lines.Scan() && lines.Text() != "ready" {
	}
	cancel()
	if err := cmd.Wait(); err == nil || lines.Text() != "ready" {
		t.Fatalf("writer did not reach interruption point: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "workflow.db-journal")); err != nil {
		t.Fatal(err)
	}
	h, err := s.Read()
	if err != nil || h.Limit != 2 || h.Reserved != 1 || len(h.Entries) != 1 || h.Entries[0].Result.Status != "running" {
		t.Fatalf("recovery: %+v, %v", h, err)
	}
}
