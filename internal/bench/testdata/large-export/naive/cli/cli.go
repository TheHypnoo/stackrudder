// Package cli runs the subcommands of the notes app.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"example.com/app/notes"
	"example.com/app/search"
	"example.com/app/store"
)

type app struct {
	store *store.Store
	index *search.Index
	out   io.Writer
}

// Run executes one subcommand on the notes in NOTES_DIR, writing results to out.
func Run(args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("usage: notes <add|edit|delete|show|list|search|tag|export|import> ...")
	}
	dir := os.Getenv("NOTES_DIR")
	s, err := store.Open(filepath.Join(dir, "notes.json"))
	if err != nil {
		return err
	}
	x, err := search.Open(filepath.Join(dir, "index.json"))
	if err != nil {
		return err
	}
	a := &app{store: s, index: x, out: out}
	command, rest := args[0], args[1:]
	switch command {
	case "add":
		return a.add(rest)
	case "edit":
		return a.edit(rest)
	case "list":
		for _, n := range a.store.All() {
			a.line(n)
		}
		return nil
	}
	if len(rest) != 1 {
		return fmt.Errorf("%s needs exactly one argument", command)
	}
	switch command {
	case "delete":
		return a.delete(rest[0])
	case "show":
		return a.show(rest[0])
	case "export":
		return a.export(rest[0])
	case "import":
		return a.load(rest[0])
	case "search":
		a.lines(a.index.Text(rest[0]))
	case "tag":
		a.lines(a.index.Tag(rest[0]))
	default:
		return fmt.Errorf("unknown command %q", command)
	}
	return nil
}

func flags(name string) (set *flag.FlagSet, title, body, tags *string) {
	set = flag.NewFlagSet(name, flag.ContinueOnError)
	set.SetOutput(io.Discard)
	return set, set.String("title", "", ""), set.String("body", "", ""), set.String("tags", "", "")
}

func (a *app) add(args []string) error {
	if len(args) == 0 {
		return notes.ErrNoTitle
	}
	set, _, body, tags := flags("add")
	if err := set.Parse(args[1:]); err != nil {
		return err
	}
	now := time.Now().UTC()
	n := notes.Note{ID: notes.NextID(a.store.All()), Title: args[0], Body: *body, Tags: notes.ParseTags(*tags), Created: now, Updated: now}
	if err := a.store.Put(n); err != nil {
		return err
	}
	a.index.Add(n)
	if err := a.index.Save(); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "added", n.ID)
	return nil
}

func (a *app) edit(args []string) error {
	if len(args) == 0 {
		return errors.New("edit needs an ID")
	}
	n, ok := a.store.Get(args[0])
	if !ok {
		return store.ErrNotFound
	}
	set, title, body, tags := flags("edit")
	if err := set.Parse(args[1:]); err != nil {
		return err
	}
	set.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "title":
			n.Title = *title
		case "body":
			n.Body = *body
		case "tags":
			n.Tags = notes.ParseTags(*tags)
		}
	})
	n.Updated = time.Now().UTC()
	if err := a.store.Put(n); err != nil {
		return err
	}
	a.index.Remove(n.ID)
	a.index.Add(n)
	if err := a.index.Save(); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "edited", n.ID)
	return nil
}

func (a *app) delete(id string) error {
	if err := a.store.Delete(id); err != nil {
		return err
	}
	a.index.Remove(id)
	if err := a.index.Save(); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "deleted", id)
	return nil
}

func (a *app) show(id string) error {
	n, ok := a.store.Get(id)
	if !ok {
		return store.ErrNotFound
	}
	fmt.Fprintf(a.out, "%s\ntags: %s\nupdated: %s\n\n%s\n", n.Title, strings.Join(n.Tags, ", "), n.Updated.Format(time.RFC3339), n.Body)
	return nil
}

func (a *app) export(path string) error {
	var b strings.Builder
	all := a.store.All()
	for _, n := range all {
		fmt.Fprintf(&b, "## %s\nid: %s\ntags: %s\ncreated: %s\nupdated: %s\n\n%s\n---\n", n.Title, n.ID, strings.Join(n.Tags, ", "),
			n.Created.Format(time.RFC3339Nano), n.Updated.Format(time.RFC3339Nano), n.Body)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return err
	}
	fmt.Fprintln(a.out, "exported", len(all))
	return nil
}

// load is the import command.
func (a *app) load(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	imported, skipped := 0, 0
	for _, block := range strings.Split(string(data), "\n---\n") {
		if block == "" {
			continue
		}
		head, body, _ := strings.Cut(block, "\n\n")
		n := notes.Note{Body: body}
		for _, line := range strings.Split(head, "\n") {
			if title, ok := strings.CutPrefix(line, "## "); ok {
				n.Title = title
				continue
			}
			key, value, _ := strings.Cut(line, ": ")
			switch key {
			case "id":
				n.ID = value
			case "tags":
				n.Tags = notes.ParseTags(value)
			case "created":
				n.Created, err = time.Parse(time.RFC3339Nano, value)
			case "updated":
				n.Updated, err = time.Parse(time.RFC3339Nano, value)
			}
			if err != nil {
				return err
			}
		}
		if old, ok := a.store.Get(n.ID); ok && !n.Updated.After(old.Updated) {
			skipped++
			continue
		}
		if err := a.store.Put(n); err != nil {
			return err
		}
		imported++
	}
	fmt.Fprintf(a.out, "imported %d, skipped %d\n", imported, skipped)
	return nil
}

func (a *app) lines(ids []string) {
	for _, id := range ids {
		if n, ok := a.store.Get(id); ok {
			a.line(n)
		}
	}
}

func (a *app) line(n notes.Note) {
	fmt.Fprintf(a.out, "%s\t%s\n", n.ID, n.Title)
}
