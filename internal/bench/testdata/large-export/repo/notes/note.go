// Package notes defines a note and its rules.
package notes

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Note is one saved note.
type Note struct {
	ID      string    `json:"id"`
	Title   string    `json:"title"`
	Body    string    `json:"body"`
	Tags    []string  `json:"tags,omitempty"`
	Created time.Time `json:"created"`
	Updated time.Time `json:"updated"`
}

// ErrNoTitle reports a note without a title.
var ErrNoTitle = errors.New("a note needs a title")

// Validate checks the fields every stored note must have.
func (n Note) Validate() error {
	if n.ID == "" {
		return errors.New("a note needs an ID")
	}
	if strings.TrimSpace(n.Title) == "" {
		return ErrNoTitle
	}
	return nil
}

// Clone returns a copy that shares no memory with n.
func (n Note) Clone() Note {
	n.Tags = slices.Clone(n.Tags)
	return n
}

// ParseTags splits a comma separated list, dropping blanks and repeats.
func ParseTags(list string) []string {
	var tags []string
	for _, tag := range strings.Split(list, ",") {
		tag = strings.TrimSpace(tag)
		if tag != "" && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	return tags
}

// NextID returns a number one above the highest numeric ID in use.
func NextID(all []Note) string {
	highest := 0
	for _, n := range all {
		if id, err := strconv.Atoi(n.ID); err == nil && id > highest {
			highest = id
		}
	}
	return strconv.Itoa(highest + 1)
}
