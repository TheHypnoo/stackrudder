package slug

import (
	"regexp"
	"strings"
)

var other = regexp.MustCompile(`[^a-z0-9]+`)

// Slug converts a title to a URL segment.
func Slug(title string) string {
	ascii := strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, title)
	if s := strings.Trim(other.ReplaceAllString(ascii, "-"), "-"); s != "" {
		return s
	}
	return "untitled"
}
