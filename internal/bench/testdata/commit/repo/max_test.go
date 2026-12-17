package stats

import "testing"

func TestMax(t *testing.T) {
	if Max([]int{1, 3, 2}) != 3 || Max(nil) != 0 {
		t.Fatal("wrong maximum")
	}
}
