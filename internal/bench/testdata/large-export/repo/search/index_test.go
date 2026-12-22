package search

import (
	"path/filepath"
	"slices"
	"testing"

	"example.com/app/notes"
)

func TestIndex(t *testing.T) {
	path := filepath.Join(t.TempDir(), "index.json")
	x, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	x.Add(notes.Note{ID: "1", Title: "Buy milk", Tags: []string{"Home"}})
	x.Add(notes.Note{ID: "2", Title: "Milk the cow"})
	if err := x.Save(); err != nil {
		t.Fatal(err)
	}
	if x, err = Open(path); err != nil {
		t.Fatal(err)
	}
	if got := x.Text("MILK buy"); !slices.Equal(got, []string{"1"}) {
		t.Fatal(got)
	}
	x.Remove("1")
	if got := x.Tag("home"); len(got) != 0 {
		t.Fatal(got)
	}
}
