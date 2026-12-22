package docs

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"example.com/app/store"
)

func open(t *testing.T) *store.Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	data := `{"users":{"ann":{"id":"ann","name":"Ann","admin":true}}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := CreateProject(st, "ann", "p", "Plans"); err != nil {
		t.Fatal(err)
	}
	if err := Create(st, "ann", "p", "d", "Roadmap", "ship it"); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestLifecycle(t *testing.T) {
	st := open(t)
	if err := Edit(st, "ann", "p", "d", "ship it today"); err != nil {
		t.Fatal(err)
	}
	doc, err := Read(st, "ann", "p", "d")
	if err != nil || doc.Version != 2 || doc.Body != "ship it today" {
		t.Fatalf("%+v, %v", doc, err)
	}
	if found, err := Search(st, "ann", "ROAD"); err != nil || len(found) != 1 {
		t.Fatalf("%v, %v", found, err)
	}
	if got, err := Export(st, "ann", "p"); err != nil || got != "# Plans\n\n## Roadmap\n\nship it today\n" {
		t.Fatalf("%q, %v", got, err)
	}
	if err := Delete(st, "ann", "p", "d"); err != nil {
		t.Fatal(err)
	}
	if _, err := Read(st, "ann", "p", "d"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
	if err := DeleteProject(st, "ann", "p"); err != nil {
		t.Fatal(err)
	}
}

func TestEveryOperationIsAudited(t *testing.T) {
	st := open(t)
	if _, err := List(st, "ann", "p"); err != nil {
		t.Fatal(err)
	}
	var actions []string
	_ = st.View(func(d *store.Data) error {
		for _, e := range d.Audit {
			actions = append(actions, e.Action)
		}
		return nil
	})
	if len(actions) != 3 || actions[2] != "doc.list" {
		t.Fatal(actions)
	}
}
