// Package search finds notes by word or tag through an index saved on disk.
package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode"

	"example.com/app/fsutil"
	"example.com/app/notes"
)

// Index maps words and tags to note IDs.
type Index struct {
	path  string
	Words map[string][]string `json:"words"`
	Tags  map[string][]string `json:"tags"`
}

// Open reads the index at path. A missing file is an empty index.
func Open(path string) (*Index, error) {
	x := &Index{path: path, Words: map[string][]string{}, Tags: map[string][]string{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return x, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, x); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return x, nil
}

// words splits text into distinct lower-case words.
func words(text string) []string {
	all := strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	slices.Sort(all)
	return slices.Compact(all)
}

// Add indexes a note that is not in the index yet.
func (x *Index) Add(n notes.Note) {
	for _, word := range words(n.Title + " " + n.Body) {
		x.Words[word] = append(x.Words[word], n.ID)
	}
	for _, tag := range n.Tags {
		key := strings.ToLower(tag)
		x.Tags[key] = append(x.Tags[key], n.ID)
	}
}

// Remove forgets a note. Unknown IDs are ignored.
func (x *Index) Remove(id string) {
	for _, m := range []map[string][]string{x.Words, x.Tags} {
		for key, ids := range m {
			ids = slices.DeleteFunc(ids, func(other string) bool { return other == id })
			if len(ids) == 0 {
				delete(m, key)
			} else {
				m[key] = ids
			}
		}
	}
}

// Text returns the IDs of the notes that contain every word of the query.
func (x *Index) Text(query string) []string {
	var found []string
	for i, word := range words(query) {
		if i == 0 {
			found = slices.Clone(x.Words[word])
			continue
		}
		found = slices.DeleteFunc(found, func(id string) bool { return !slices.Contains(x.Words[word], id) })
	}
	slices.Sort(found)
	return found
}

// Tag returns the IDs of the notes with the tag, ignoring case.
func (x *Index) Tag(tag string) []string {
	found := slices.Clone(x.Tags[strings.ToLower(tag)])
	slices.Sort(found)
	return found
}

// Save writes the index to its file.
func (x *Index) Save() error {
	data, err := json.Marshal(x)
	if err != nil {
		return err
	}
	return fsutil.WriteFile(x.path, data)
}
