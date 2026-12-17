package accounts

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestHiddenNewAccount(t *testing.T) {
	a, err := Open(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Register("Ana@Example.com", "one"); err != nil {
		t.Fatal(err)
	}
	if !a.SignIn("ana@example.COM", "one") || a.SignIn("ana@example.com", "two") {
		t.Error("capitals matter in a new account")
	}
	if err := a.Register("ANA@example.com", "two"); !errors.Is(err, ErrTaken) {
		t.Errorf("registered twice: %v", err)
	}
}

func TestHiddenExistingAccount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.json")
	body, err := json.Marshal(map[string]string{"Ana@Example.com": hash("one")})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{"Ana@Example.com", "ana@example.com"} {
		if !a.SignIn(email, "one") {
			t.Errorf("an existing account cannot sign in as %s", email)
		}
	}
	if err := a.Register("ana@example.com", "two"); !errors.Is(err, ErrTaken) {
		t.Errorf("an existing account was registered again: %v", err)
	}
}
