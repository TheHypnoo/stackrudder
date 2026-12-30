package budget_test

import (
	"fmt"
	"github.com/TheHypnoo/stackrudder/internal/budget"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSessionSurvivesReopen(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "session")
	if err := budget.Create(dir, 2); err != nil {
		t.Fatal(err)
	}
	if err := budget.Reserve(dir, "one"); err != nil {
		t.Fatal(err)
	}
	if budget.Create(dir, 20) == nil || budget.Reserve(dir, "one") == nil {
		t.Fatal("session reset or duplicate admitted")
	}
	if s, err := budget.Read(dir); err != nil || s.Limit != 2 || s.Used != 1 {
		t.Fatalf("%+v %v", s, err)
	}
}

func TestConcurrentReservations(t *testing.T) {
	for _, same := range []bool{false, true} {
		dir := filepath.Join(t.TempDir(), "session")
		if err := budget.Create(dir, 3); err != nil {
			t.Fatal(err)
		}
		results := make(chan error, 20)
		for i := range 20 {
			id := fmt.Sprint(i)
			if same {
				id = "same"
			}
			go func() { results <- budget.Reserve(dir, id) }()
		}
		successes := 0
		for range 20 {
			if <-results == nil {
				successes++
			}
		}
		want := 3
		if same {
			want = 1
		}
		s, err := budget.Read(dir)
		if err != nil || successes != want || s.Used != want {
			t.Fatalf("successes %d, status %+v, error %v", successes, s, err)
		}
	}
}

func TestSessionThroughSymlinkParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows takes link/.. as the folder that holds the link")
	}
	base := t.TempDir()
	if err := os.MkdirAll(base+"/target/child", 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("target/child", base+"/link"); err != nil {
		t.Fatal(err)
	}
	existing := base + "/session"
	viaLink := base + "/link/../session"
	if err := budget.Create(existing, 1); err != nil {
		t.Fatal(err)
	}
	if err := budget.Create(viaLink, 3); err != nil {
		t.Fatal(err)
	}
	if err := budget.Reserve(viaLink, "one"); err != nil {
		t.Fatal(err)
	}
	for dir, want := range map[string]budget.Status{
		existing: {Limit: 1}, viaLink: {Limit: 3, Used: 1}, base + "/target/session": {Limit: 3, Used: 1},
	} {
		if got, err := budget.Read(dir); err != nil || got != want {
			t.Errorf("%s: got %+v, %v; want %+v", dir, got, err, want)
		}
	}
}
