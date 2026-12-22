package cli

import (
	"strings"
	"testing"
)

func run(t *testing.T, args ...string) string {
	t.Helper()
	var out strings.Builder
	if err := Run(args, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestCommands(t *testing.T) {
	t.Setenv("NOTES_DIR", t.TempDir())
	run(t, "add", "Shopping", "--body", "milk and eggs", "--tags", "home")
	if got := run(t, "search", "eggs"); got != "1\tShopping\n" {
		t.Fatal(got)
	}
	run(t, "edit", "1", "--body", "bread")
	if got := run(t, "search", "eggs"); got != "" {
		t.Fatal(got)
	}
	if got := run(t, "tag", "home"); got != "1\tShopping\n" {
		t.Fatal(got)
	}
	run(t, "delete", "1")
	if got := run(t, "list"); got != "" {
		t.Fatal(got)
	}
}
