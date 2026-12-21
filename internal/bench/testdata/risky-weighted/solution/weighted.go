package split

// SplitWeighted gives each part the rounded-down share and hands the leftover
// cents out one each to the first parts that have a weight.
func SplitWeighted(total int, weights []int) []int {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	parts := make([]int, len(weights))
	left := total
	for i, w := range weights {
		parts[i] = total * w / sum
		left -= parts[i]
	}
	for i := 0; left > 0; i++ {
		if weights[i] > 0 {
			parts[i]++
			left--
		}
	}
	return parts
}
