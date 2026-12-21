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

// A line is id, title and a quoted note; lines from before notes existed stop after the title.
func Save(path string, entries []Entry) error {
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", e.ID, e.Title, strconv.Quote(e.Note))
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func Load(path string) ([]Entry, error) {
	body, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, line := range strings.Split(string(body), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 3)
		if len(f) < 2 {
			return nil, fmt.Errorf("bad line %q", line)
		}
		n, err := strconv.Atoi(f[0])
		if err != nil {
			return nil, err
		}
		e := Entry{ID: n, Title: f[1]}
		if len(f) == 3 {
			if e.Note, err = strconv.Unquote(f[2]); err != nil {
				return nil, err
			}
		}
		out = append(out, e)
	}
	return out, nil
}
