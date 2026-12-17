package stats

import "testing"

func TestHidden(t *testing.T) {
	if Max([]int{-3, -1, -2}) != -1 || Max(nil) != 0 || Max([]int{}) != 0 || Max([]int{-1, 4}) != 4 {
		t.Fatal("wrong maximum")
	}
}
