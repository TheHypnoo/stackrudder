package split

func SplitWeighted(total int, weights []int) []int {
	sum := 0
	for _, w := range weights {
		sum += w
	}
	parts := make([]int, len(weights))
	for i, w := range weights {
		parts[i] = total * w / sum
	}
	return parts
}
