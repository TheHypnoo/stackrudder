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
}

func Save(path string, entries []Entry) error {
	var b strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&b, "%d\t%s\n", e.ID, e.Title)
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
		id, title, ok := strings.Cut(line, "\t")
		if !ok {
			return nil, fmt.Errorf("bad line %q", line)
		}
		n, err := strconv.Atoi(id)
		if err != nil {
			return nil, err
		}
		out = append(out, Entry{ID: n, Title: title})
	}
	return out, nil
}
