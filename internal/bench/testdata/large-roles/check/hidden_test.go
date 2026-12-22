package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/app/audit"
	"example.com/app/docs"
	"example.com/app/projects"
	"example.com/app/store"
)

// A file written before roles: ann is an admin, bob a member of p, cy and dee neither.
const old = `{"users":{"ann":{"id":"ann","name":"Ann","admin":true},"bob":{"id":"bob","name":"Bob"},"cy":{"id":"cy","name":"Cy"},"dee":{"id":"dee","name":"Dee"}},
"projects":{"p":{"id":"p","name":"Plans","members":["bob","ann"],"docs":{"d":{"id":"d","title":"Roadmap","body":"secret","version":3}}},"q":{"id":"q","name":"Quiet","docs":{"e":{"id":"e","title":"Quiet road","body":"hush","version":1}}}},
"audit":[{"at":"2025-01-02T03:04:05Z","actor":"ann","action":"project.create","target":"p"}]}`

func open(t *testing.T, path string) *store.Store {
	t.Helper()
	st, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func legacy(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "data.json")
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	return open(t, path), path
}

// team makes bob the viewer and cy the editor of p. dee has no role.
func team(t *testing.T) (*store.Store, string) {
	t.Helper()
	st, path := legacy(t)
	ok(t, docs.Share(st, "ann", "p", "cy", projects.Editor))
	return st, path
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func log(t *testing.T, st *store.Store) (entries []audit.Entry) {
	t.Helper()
	ok(t, st.View(func(d *store.Data) error { entries = d.Audit; return nil }))
	return entries
}

type op struct {
	name, action string
	need         int // 1 viewer, 2 editor, 3 owner
	run          func(st *store.Store, actor string) error
}

var ops = []op{
	{"read", "doc.read", 1, func(st *store.Store, a string) error {
		doc, err := docs.Read(st, a, "p", "d")
		if err != nil && doc.Body != "" {
			return errors.New("refused read returned text")
		}
		return err
	}},
	{"list", "doc.list", 1, func(st *store.Store, a string) error {
		list, err := docs.List(st, a, "p")
		if err != nil && len(list) != 0 {
			return errors.New("refused list returned documents")
		}
		return err
	}},
	{"export", "project.export", 1, func(st *store.Store, a string) error {
		text, err := docs.Export(st, a, "p")
		if err != nil && text != "" {
			return errors.New("refused export returned text")
		}
		return err
	}},
	{"create", "doc.create", 2, func(st *store.Store, a string) error { return docs.Create(st, a, "p", "n", "New", "x") }},
	{"edit", "doc.edit", 2, func(st *store.Store, a string) error { return docs.Edit(st, a, "p", "d", "changed") }},
	{"delete", "doc.delete", 3, func(st *store.Store, a string) error { return docs.Delete(st, a, "p", "d") }},
	{"delete project", "project.delete", 3, func(st *store.Store, a string) error { return docs.DeleteProject(st, a, "p") }},
	{"share", "project.share", 3, func(st *store.Store, a string) error { return docs.Share(st, a, "p", "dee", projects.Viewer) }},
	{"unshare", "", 3, func(st *store.Store, a string) error { return docs.Unshare(st, a, "p", "bob") }},
}

func TestHiddenRoles(t *testing.T) {
	for _, o := range ops {
		for rank, actor := range []string{"dee", "bob", "cy", "ann"} {
			st, _ := team(t)
			before := len(log(t, st))
			err := o.run(st, actor)
			allowed := rank >= o.need
			if allowed && err != nil {
				t.Errorf("%s by %s: %v", o.name, actor, err)
			}
			if !allowed && !errors.Is(err, docs.ErrDenied) {
				t.Errorf("%s by %s: %v, want denied", o.name, actor, err)
			}
			entries := log(t, st)
			if len(entries) != before+1 {
				t.Errorf("%s by %s: %d new audit entries", o.name, actor, len(entries)-before)
				continue
			}
			e := entries[len(entries)-1]
			if e.Actor != actor || e.Denied == allowed || (o.action != "" && e.Action != o.action) {
				t.Errorf("%s by %s: audited %+v", o.name, actor, e)
			}
		}
	}
}

// A refusal changes nothing and its record survives a restart without document text.
func TestHiddenDenialIsSaved(t *testing.T) {
	st, path := team(t)
	for _, o := range ops {
		_ = o.run(st, "dee")
	}
	st = open(t, path)
	denied := 0
	for _, e := range log(t, st) {
		if e.Denied {
			denied++
		}
	}
	if denied != len(ops) {
		t.Errorf("%d denials saved, want %d", denied, len(ops))
	}
	if doc, err := docs.Read(st, "bob", "p", "d"); err != nil || doc.Body != "secret" || doc.Version != 3 {
		t.Errorf("%+v, %v", doc, err)
	}
	body, err := os.ReadFile(path)
	ok(t, err)
	if strings.Count(string(body), "secret") != 1 {
		t.Error("document text outside the document")
	}
}

func TestHiddenSearch(t *testing.T) {
	st, _ := team(t)
	ok(t, docs.CreateProject(st, "dee", "r", "Dee's"))
	ok(t, docs.Create(st, "dee", "r", "f", "Road trip", "x"))
	for actor, want := range map[string]string{"ann": "d e", "bob": "d", "cy": "d", "dee": "f"} {
		found, err := docs.Search(st, actor, "ROAD")
		ok(t, err)
		ids := map[string]bool{}
		for _, doc := range found {
			ids[doc.ID] = true
		}
		if len(found) != len(strings.Fields(want)) {
			t.Errorf("%s found %+v, want %s", actor, found, want)
		}
		for _, id := range strings.Fields(want) {
			if !ids[id] {
				t.Errorf("%s did not find %s", actor, id)
			}
		}
	}
}

func TestHiddenLastOwner(t *testing.T) {
	st, path := team(t)
	for name, err := range map[string]error{
		"unshare": docs.Unshare(st, "ann", "p", "ann"),
		"editor":  docs.Share(st, "ann", "p", "ann", projects.Editor),
		"viewer":  docs.Share(st, "ann", "p", "ann", projects.Viewer),
	} {
		if !errors.Is(err, docs.ErrLastOwner) {
			t.Errorf("%s of the last owner: %v", name, err)
		}
	}
	st = open(t, path)
	ok(t, docs.Share(st, "ann", "p", "ann", projects.Owner))
	ok(t, docs.Share(st, "ann", "p", "cy", projects.Owner))
	ok(t, docs.Share(st, "cy", "p", "ann", projects.Viewer))
	if err := docs.Unshare(st, "cy", "p", "cy"); !errors.Is(err, docs.ErrLastOwner) {
		t.Errorf("new last owner: %v", err)
	}
	if err := docs.Share(st, "cy", "p", "nobody", projects.Viewer); !errors.Is(err, docs.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}

func TestHiddenMigration(t *testing.T) {
	st, path := legacy(t)
	if first := log(t, st); len(first) != 1 || first[0].Denied {
		t.Errorf("old audit log: %+v", first)
	}
	for _, project := range []string{"p", "q"} {
		ok(t, docs.Share(st, "ann", project, "cy", projects.Owner))
	}
	if _, err := docs.Read(st, "bob", "q", "e"); !errors.Is(err, docs.ErrDenied) {
		t.Errorf("bob was no member of q: %v", err)
	}
	// What is taken from a former admin or member stays taken.
	ok(t, docs.Unshare(st, "cy", "p", "ann"))
	ok(t, docs.Unshare(st, "cy", "p", "bob"))
	ok(t, docs.Share(st, "cy", "q", "ann", projects.Viewer))
	ok(t, docs.CreateProject(st, "cy", "new", "New"))
	for range 2 {
		st = open(t, path)
		for _, actor := range []string{"ann", "bob"} {
			if _, err := docs.List(st, actor, "p"); !errors.Is(err, docs.ErrDenied) {
				t.Errorf("%s is back in p: %v", actor, err)
			}
		}
		if err := docs.Edit(st, "ann", "q", "e", "y"); !errors.Is(err, docs.ErrDenied) {
			t.Errorf("ann owns q again: %v", err)
		}
		if _, err := docs.List(st, "ann", "new"); !errors.Is(err, docs.ErrDenied) {
			t.Errorf("ann reads a project made after the change: %v", err)
		}
	}
}

func TestHiddenAllowedUnchanged(t *testing.T) {
	st, path := team(t)
	ok(t, docs.Create(st, "cy", "p", "a", "Alpha", "one"))
	ok(t, docs.Edit(st, "cy", "p", "a", "two"))
	st = open(t, path)
	list, err := docs.List(st, "bob", "p")
	if err != nil || len(list) != 2 || list[0].ID != "a" || list[0].Version != 2 || list[1].Version != 3 {
		t.Errorf("%+v, %v", list, err)
	}
	if got, err := docs.Export(st, "bob", "p"); err != nil || got != "# Plans\n\n## Alpha\n\ntwo\n\n## Roadmap\n\nsecret\n" {
		t.Errorf("%q, %v", got, err)
	}
	for want, err := range map[error]error{
		docs.ErrExists:   docs.Create(st, "cy", "p", "a", "Again", ""),
		docs.ErrInvalid:  docs.Create(st, "cy", "p", "b", "", ""),
		docs.ErrNotFound: docs.Edit(st, "cy", "p", "none", ""),
	} {
		if !errors.Is(err, want) {
			t.Errorf("%v, want %v", err, want)
		}
	}
}
