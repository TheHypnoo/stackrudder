package notes

import (
	"slices"
	"testing"
)

func TestParseTags(t *testing.T) {
	if got := ParseTags(" work, to read ,,work"); !slices.Equal(got, []string{"work", "to read"}) {
		t.Fatal(got)
	}
}

func TestNextID(t *testing.T) {
	if got := NextID([]Note{{ID: "2"}, {ID: "draft"}, {ID: "9"}}); got != "10" {
		t.Fatal(got)
	}
}
