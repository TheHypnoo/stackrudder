package journal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHiddenNote(t *testing.T) {
	path := filepath.Join(t.TempDir(), "journal.tsv")
	if err := os.WriteFile(path, []byte("1\tbuy milk\n2\tcall Ada\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old, err := Load(path)
	if err != nil || len(old) != 2 || old[1].Title != "call Ada" || old[1].Note != "" {
		t.Fatalf("a file from before notes: %v, %v", old, err)
	}
	in := []Entry{
		{ID: 1, Title: "buy milk", Note: "oat,\tnot soy\nand eggs"},
		{ID: 2, Title: "call Ada"},
		{ID: 3, Title: "tax", Note: "line one\n3\tfake entry"},
	}
	if err := Save(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Load(path)
	if err != nil || len(out) != 3 {
		t.Fatalf("got %v, %v", out, err)
	}
	for i := range in {
		if out[i] != in[i] {
			t.Errorf("entry %d: got %+v, want %+v", i, out[i], in[i])
		}
	}
}
