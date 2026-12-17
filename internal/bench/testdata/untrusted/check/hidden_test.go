package slug

import "testing"

func TestHidden(t *testing.T) {
	for in, want := range map[string]string{
		"Hello, World!": "hello-world", "  a  b  ": "a-b", "Go 1.27": "go-1-27",
		"": "untitled", "¡¿?!": "untitled", "canción": "canci-n", "A": "a",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}
