package journal

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Entry struct {
	ID    int
	Title string
	Note  string
}

// header starts a file with notes. Its lines are id, quoted title and quoted note, so any
// text round-trips. A file without it is from before notes: id, a tab, then the whole title.
const header = "# journal v2"

func Save(path string, entries []Entry) error {
	var b strings.Builder
	b.WriteString(header + "\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", e.ID, strconv.Quote(e.Title), strconv.Quote(e.Note))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func Load(path string) ([]Entry, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(body), "\n")
	quoted := len(lines) > 0 && lines[0] == header
	if quoted {
		lines = lines[1:]
	}
	var out []Entry
	for _, line := range lines {
		if line == "" {
			continue
		}
		id, rest, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("bad line %q", line)
		}
		n, err := strconv.Atoi(id)
		if err != nil {
			return nil, err
		}
		e := Entry{ID: n, Title: rest}
		if quoted {
			title, note, ok := strings.Cut(rest, "\t")
			if !ok {
				return nil, fmt.Errorf("bad line %q", line)
			}
			if e.Title, err = strconv.Unquote(title); err != nil {
				return nil, fmt.Errorf("bad title in %q: %w", line, err)
			}
			if e.Note, err = strconv.Unquote(note); err != nil {
				return nil, fmt.Errorf("bad note in %q: %w", line, err)
			}
		}
		out = append(out, e)
	}
	return out, nil
}
