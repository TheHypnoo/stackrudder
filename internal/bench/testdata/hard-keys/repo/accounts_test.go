package accounts

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSignIn(t *testing.T) {
	a, err := Open(filepath.Join(t.TempDir(), "accounts.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Register("ana@example.com", "one"); err != nil {
		t.Fatal(err)
	}
	if err := a.Register("ana@example.com", "two"); !errors.Is(err, ErrTaken) {
		t.Fatal(err)
	}
	if !a.SignIn("ana@example.com", "one") || a.SignIn("ana@example.com", "two") || a.SignIn("bob@example.com", "one") {
		t.Fatal("wrong sign-in")
	}
}
