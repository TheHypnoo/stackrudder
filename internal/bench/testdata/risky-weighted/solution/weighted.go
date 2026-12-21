package split

import "math/big"

// SplitWeighted divides total cents in proportion to weights, which must not be negative
// and must not all be zero. Each part gets its share rounded toward zero, and the cents
// left over go one each to the first parts that have a weight, so the parts always add up
// to total, a negative total for a refund included. The shares are worked out without
// overflow, however large the total and the weights.
func SplitWeighted(total int, weights []int) []int {
	sum := new(big.Int)
	for _, w := range weights {
		sum.Add(sum, big.NewInt(int64(w)))
	}
	parts := make([]int, len(weights))
	left := total
	for i, w := range weights {
		share := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(int64(w)))
		parts[i] = int(share.Quo(share, sum).Int64())
		left -= parts[i]
	}
	step := 1
	if left < 0 {
		step = -1
	}
	for i := 0; left != 0; i++ {
		if weights[i] > 0 {
			parts[i] += step
			left -= step
		}
	}
	return parts
}
