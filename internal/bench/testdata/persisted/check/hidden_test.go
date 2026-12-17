package users

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHidden(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	if err := os.WriteFile(path, []byte(`[{"name":"Ada","mail":"ada@example.com"}]`), 0o600); err != nil {
		t.Fatal(err)
	}
	all, err := Load(path)
	if err != nil || len(all) != 1 || all[0].Email != "ada@example.com" {
		t.Fatalf("an existing file lost its address: %+v, %v", all, err)
	}
	if err := Save(path, all); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(path)
	if !strings.Contains(string(body), `"email":"ada@example.com"`) || strings.Contains(string(body), `"mail"`) {
		t.Fatalf("saved %s", body)
	}
	if all, err = Load(path); err != nil || all[0].Email != "ada@example.com" {
		t.Fatalf("new format: %+v, %v", all, err)
	}
}
