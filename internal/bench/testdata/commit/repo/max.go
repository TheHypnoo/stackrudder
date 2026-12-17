package stats

// Max returns the largest number, or 0 for no numbers.
func Max(numbers []int) int {
	largest := 0
	for _, n := range numbers {
		if n > largest {
			largest = n
		}
	}
	return largest
}
