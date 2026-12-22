package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"example.com/app/cli"
	"example.com/app/notes"
	"example.com/app/store"
)

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	t.Setenv("NOTES_DIR", dir)
	var out strings.Builder
	if err := cli.Run(args, &out); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	return out.String()
}

func open(t *testing.T, dir string) *store.Store {
	t.Helper()
	s, err := store.Open(filepath.Join(dir, "notes.json"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func put(t *testing.T, dir string, all ...notes.Note) {
	t.Helper()
	s := open(t, dir)
	for _, n := range all {
		if err := s.Put(n); err != nil {
			t.Fatal(err)
		}
	}
}

var when = time.Date(2025, 3, 4, 5, 6, 7, 123456789, time.UTC)

func note(id, title, body string, tags ...string) notes.Note {
	return notes.Note{ID: id, Title: title, Body: body, Tags: tags, Created: when, Updated: when.Add(time.Hour)}
}

func same(t *testing.T, dir string, want []notes.Note) {
	t.Helper()
	s := open(t, dir)
	if got := len(s.All()); got != len(want) {
		t.Errorf("%d notes, want %d", got, len(want))
	}
	for _, w := range want {
		g, ok := s.Get(w.ID)
		if !ok || g.Title != w.Title || g.Body != w.Body || !slices.Equal(g.Tags, w.Tags) ||
			!g.Created.Equal(w.Created) || !g.Updated.Equal(w.Updated) {
			t.Errorf("note %s:\n got %#v\nwant %#v", w.ID, g, w)
		}
	}
}

// export returns the path of an export of the given notes.
func export(t *testing.T, all ...notes.Note) string {
	t.Helper()
	dir := t.TempDir()
	put(t, dir, all...)
	file := filepath.Join(t.TempDir(), "notes.md")
	run(t, dir, "export", file)
	return file
}

func hard() []notes.Note {
	return []notes.Note{
		note("1", "# not a heading", ""),
		note("2", "Ünïcode 笔记 🎉", "\n\n  indented, then blank lines\n\n", "to read", "año nuevo"),
		note("3", "rules", "before\n---\nafter\n***\n___\n===\n## heading\n# title\n", "a b c"),
		note("4", "fences", "```\n```json\n{\"id\": \"1\"}\n```\n~~~\n<!-- note -->\n-->\nid: 9\ntags: x\nupdated: never\n"),
		note("5", "two\nlines: ``` --> \"quoted\"", "windows\r\nline\r\nand a tab\t, a backslash \\n and trailing space "),
		note("6", " padded title ", "---"),
	}
}

func TestHiddenRoundTrip(t *testing.T) {
	want := hard()
	file := export(t, want...)
	dir := t.TempDir()
	run(t, dir, "import", file)
	same(t, dir, want)

	// A note that quotes a whole export looks exactly like the format's own markup.
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	want = []notes.Note{note("1", string(data), string(data)), note("2", "after", "x")}
	dir = t.TempDir()
	run(t, dir, "import", export(t, want...))
	same(t, dir, want)
}

func TestHiddenNewerWins(t *testing.T) {
	file := export(t, note("1", "older here", "new"), note("2", "newer here", "new"), note("3", "equal", "new"))
	local := []notes.Note{note("1", "mine", "old"), note("2", "mine", "old"), note("3", "mine", "old")}
	local[0].Updated = local[0].Updated.Add(-time.Nanosecond)
	local[1].Updated = local[1].Updated.Add(time.Nanosecond)
	dir := t.TempDir()
	put(t, dir, local...)
	if got := run(t, dir, "import", file); !strings.Contains(got, "imported 1, skipped 2") {
		t.Errorf("output %q", got)
	}
	same(t, dir, []notes.Note{note("1", "older here", "new"), local[1], local[2]})
}

func TestHiddenTwice(t *testing.T) {
	want := []notes.Note{note("1", "one", "apple", "fruit"), note("2", "two", "pear")}
	file := export(t, want...)
	dir := t.TempDir()
	run(t, dir, "import", file)
	if got := run(t, dir, "import", file); !strings.Contains(got, "imported 0, skipped 2") {
		t.Errorf("output %q", got)
	}
	same(t, dir, want)
	if got := run(t, dir, "search", "apple"); got != "1\tone\n" {
		t.Errorf("search %q", got)
	}
	if got := run(t, dir, "tag", "fruit"); got != "1\tone\n" {
		t.Errorf("tag %q", got)
	}
}

func TestHiddenIndex(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "add", "draft", "--body", "stale words", "--tags", "old tag")
	id := open(t, dir).All()[0].ID
	newer := note(id, "final", "fresh text", "new tag")
	newer.Updated = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)
	run(t, dir, "import", export(t, newer, note("7", "other", "fresh bread", "new tag")))

	found := []string{id + "\tfinal", "7\tother"}
	slices.Sort(found)
	want := strings.Join(found, "\n") + "\n"
	for _, args := range [][]string{{"search", "fresh"}, {"tag", "new tag"}} {
		if got := run(t, dir, args...); got != want {
			t.Errorf("%v: %q, want %q", args, got, want)
		}
	}
	for _, args := range [][]string{{"search", "stale"}, {"search", "draft"}, {"tag", "old tag"}} {
		if got := run(t, dir, args...); got != "" {
			t.Errorf("%v still finds %q", args, got)
		}
	}
}

func TestHiddenCommands(t *testing.T) {
	dir := t.TempDir()
	run(t, dir, "add", "one")
	run(t, dir, "add", "two")
	file := filepath.Join(t.TempDir(), "out.md")
	if got := run(t, dir, "export", file); !strings.Contains(got, "exported 2") {
		t.Errorf("output %q", got)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); mode&0o077 != 0 {
		t.Errorf("export is readable by others: %v", mode)
	}
	if got := run(t, t.TempDir(), "import", file); !strings.Contains(got, "imported 2, skipped 0") {
		t.Errorf("output %q", got)
	}
	for _, args := range [][]string{{"export"}, {"import"}, {"import", filepath.Join(dir, "missing.md")}} {
		if err := cli.Run(args, &strings.Builder{}); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}
