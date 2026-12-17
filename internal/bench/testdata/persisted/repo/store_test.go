package users

import (
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "users.json")
	if err := Save(path, []User{{Name: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	all, err := Load(path)
	if err != nil || len(all) != 1 || all[0].Name != "Ada" {
		t.Fatalf("got %v, %v", all, err)
	}
}
