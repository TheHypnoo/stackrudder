package split

// Split divides total cents into n parts. The leftover cents go one each to
// the first parts, so the parts always add up to total.
func Split(total, n int) []int {
	parts := make([]int, n)
	for i := range parts {
		parts[i] = total / n
		if i < total%n {
			parts[i]++
		}
	}
	return parts
}
