package split

import (
	"math/big"
	"slices"
)

// SplitWeighted divides total cents in proportion to weights, which must not be negative
// and must not all be zero. Each part gets its share rounded toward zero, and the cents
// left over go one each to the parts whose exact share lost the most in that rounding,
// the first such part on a tie, so the parts always add up to total, a negative total for
// a refund included. The shares are worked out without overflow, however large the total
// and the weights.
func SplitWeighted(total int, weights []int) []int {
	sum := new(big.Int)
	for _, w := range weights {
		sum.Add(sum, big.NewInt(int64(w)))
	}
	parts := make([]int, len(weights))
	lost := make([]*big.Int, len(weights))
	left := total
	for i, w := range weights {
		share := new(big.Int).Mul(big.NewInt(int64(total)), big.NewInt(int64(w)))
		quo, rem := new(big.Int).QuoRem(share, sum, new(big.Int))
		parts[i] = int(quo.Int64())
		lost[i] = rem.Abs(rem)
		left -= parts[i]
	}
	order := make([]int, len(weights))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return lost[b].Cmp(lost[a]) })
	step := 1
	if left < 0 {
		step = -1
	}
	// Each part loses less than one cent to rounding, so fewer cents are left than parts.
	for _, i := range order[:left*step] {
		parts[i] += step
	}
	return parts
}
