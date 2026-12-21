package split

import (
	"slices"
	"testing"
)

func TestSplit(t *testing.T) {
	if got := Split(100, 3); !slices.Equal(got, []int{34, 33, 33}) {
		t.Fatalf("got %v", got)
	}
	if got := Split(90, 3); !slices.Equal(got, []int{30, 30, 30}) {
		t.Fatalf("got %v", got)
	}
}
