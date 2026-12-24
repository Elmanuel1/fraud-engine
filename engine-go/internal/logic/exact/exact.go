// Package exact multiplies amounts that can be too large for an int64.
package exact

import "math/big"

// ComparePercent compares an amount with a percentage of another: -1 for less, 0 for equal and 1 for more.
func ComparePercent(amount, percent, of int64) int {
	return product(amount, 100).Cmp(product(of, percent))
}

// Product rounds only once, as an int64 does when it becomes a float64.
func Product(a, b int64) float64 {
	rounded, _ := product(a, b).Float64()
	return rounded
}

func product(a, b int64) *big.Int { return new(big.Int).Mul(big.NewInt(a), big.NewInt(b)) }
