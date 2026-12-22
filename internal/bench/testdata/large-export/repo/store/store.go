// Package store keeps notes in a JSON file, keyed by ID.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"

	"example.com/app/fsutil"
	"example.com/app/notes"
)

// ErrNotFound reports an unknown note ID.
var ErrNotFound = errors.New("note not found")

// Store is the set of notes in one file.
type Store struct {
	path  string
	notes map[string]notes.Note
}

// Open reads the file at path. A missing file is an empty store.
func Open(path string) (*Store, error) {
	s := &Store{path: path, notes: map[string]notes.Note{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.notes); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return s, nil
}

// Get returns the note with the given ID.
func (s *Store) Get(id string) (notes.Note, bool) {
	n, ok := s.notes[id]
	return n.Clone(), ok
}

// All returns every note, ordered by ID.
func (s *Store) All() []notes.Note {
	var all []notes.Note
	for _, id := range slices.Sorted(maps.Keys(s.notes)) {
		all = append(all, s.notes[id].Clone())
	}
	return all
}

// Put adds or replaces a note and saves the file.
func (s *Store) Put(n notes.Note) error {
	if err := n.Validate(); err != nil {
		return err
	}
	next := maps.Clone(s.notes)
	next[n.ID] = n.Clone()
	return s.save(next)
}

// Delete removes a note and saves the file.
func (s *Store) Delete(id string) error {
	if _, ok := s.notes[id]; !ok {
		return ErrNotFound
	}
	next := maps.Clone(s.notes)
	delete(next, id)
	return s.save(next)
}

// save writes next and keeps it only if that worked.
func (s *Store) save(next map[string]notes.Note) error {
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := fsutil.WriteFile(s.path, data); err != nil {
		return err
	}
	s.notes = next
	return nil
}
