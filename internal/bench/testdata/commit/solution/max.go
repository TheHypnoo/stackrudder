package stats

// Max returns the largest number, or 0 for no numbers.
func Max(numbers []int) int {
	if len(numbers) == 0 {
		return 0
	}
	largest := numbers[0]
	for _, n := range numbers[1:] {
		if n > largest {
			largest = n
		}
	}
	return largest
}
