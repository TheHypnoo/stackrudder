// Package markdown writes notes as one Markdown file and reads it back.
package markdown

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"example.com/app/notes"
)

const (
	header = "# Notes export\n"
	open   = "\n```json\n"
	end    = "\n```\n"
)

// Encode writes each note as a heading for the reader and a JSON block with the data.
// JSON escapes line breaks, so no content can end its own block.
func Encode(all []notes.Note) ([]byte, error) {
	var b strings.Builder
	b.WriteString(header)
	for _, n := range all {
		data, err := json.MarshalIndent(n, "", "  ")
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&b, "\n## %s\n%s%s%s", strings.Join(strings.Fields(n.Title), " "), open, data, end)
	}
	return []byte(b.String()), nil
}

// Decode reads a file written by Encode. It returns no notes unless all are valid.
func Decode(data []byte) ([]notes.Note, error) {
	// An editor or a checkout may have changed the line endings; JSON strings hold none.
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, header)
	if !ok {
		return nil, errors.New("not a notes export")
	}
	var all []notes.Note
	for {
		_, after, found := strings.Cut(rest, open)
		if !found {
			return all, nil
		}
		block, next, closed := strings.Cut(after, end)
		if !closed {
			return nil, errors.New("notes export is cut short")
		}
		var n notes.Note
		if err := json.Unmarshal([]byte(block), &n); err != nil {
			return nil, fmt.Errorf("note %d: %w", len(all)+1, err)
		}
		if err := n.Validate(); err != nil {
			return nil, fmt.Errorf("note %d: %w", len(all)+1, err)
		}
		all, rest = append(all, n), next
	}
}
