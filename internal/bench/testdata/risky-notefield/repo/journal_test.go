package journal

import (
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.tsv")
	in := []Entry{{ID: 1, Title: "buy milk"}, {ID: 2, Title: "call Ada"}}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || len(out) != 2 || out[1].Title != "call Ada" {
		t.Fatalf("got %v, %v", out, err)
	}
}
