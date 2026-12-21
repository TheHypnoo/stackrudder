package split

import "testing"

func TestHiddenWeighted(t *testing.T) {
	cases := []struct {
		total   int
		weights []int
	}{
		{100, []int{1, 1, 1}},
		{1000, []int{3, 3, 1}},
		{1, []int{1, 1}},
		{9999, []int{2, 5, 7, 11}},
		{10, []int{0, 3, 3}},
		{50, []int{5}},
	}
	for _, c := range cases {
		sum := 0
		for _, w := range c.weights {
			sum += w
		}
		got := SplitWeighted(c.total, c.weights)
		if len(got) != len(c.weights) {
			t.Fatalf("%v: got %v", c, got)
		}
		billed := 0
		for i, p := range got {
			billed += p
			floor := c.total * c.weights[i] / sum
			if p < floor || p > floor+1 {
				t.Errorf("%v: part %d is %d, share rounds down to %d", c, i, p, floor)
			}
		}
		if billed != c.total {
			t.Errorf("%v: parts %v add up to %d", c, got, billed)
		}
	}
}
