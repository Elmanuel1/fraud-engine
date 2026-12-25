package exact

import (
	"math/big"
	"math/bits"
)

// Total adds up amounts, also when the sum is too large for an int64.
type Total struct{ high, low uint64 }

// Add takes an amount that is not negative, as every saved amount is.
func (t *Total) Add(amount int64) {
	var carry uint64
	t.low, carry = bits.Add64(t.low, uint64(amount), 0)
	t.high += carry
}

// Float rounds only once, as an int64 does when it becomes a float64.
func (t Total) Float() float64 {
	if t.high == 0 {
		return float64(t.low)
	}
	all := new(big.Int).SetUint64(t.high)
	all.Lsh(all, 64).Add(all, new(big.Int).SetUint64(t.low))
	rounded, _ := all.Float64()
	return rounded
}
