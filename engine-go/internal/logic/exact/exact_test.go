package exact

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAPercentageIsComparedExactly(t *testing.T) {
	const large = 100_000_000_000_000_000 // 100 times this is too large for an int64
	for name, c := range map[string]struct {
		amount, percent, of int64
		want                int
	}{
		"half":                    {50, 50, 100, 0},
		"just under half":         {49, 50, 100, -1},
		"just over half":          {51, 50, 100, 1},
		"all of a large amount":   {large, 50, large, 1},
		"a small part of a large": {1, 50, large, -1},
		"the largest":             {math.MaxInt64, 100, math.MaxInt64, 0},
	} {
		if got := ComparePercent(c.amount, c.percent, c.of); got != c.want {
			t.Errorf("%s: got %d, want %d", name, got, c.want)
		}
	}
}

func TestAProductThatFitsIsTheSameAsBefore(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	for range 100_000 {
		a, b := random.Int64N(1<<40), random.Int64N(1<<22)
		if got := Product(a, b); got != float64(a*b) {
			t.Fatalf("%d times %d: got %v, want %v", a, b, got, float64(a*b))
		}
	}
	if got := Product(1_000_000_000_000, 10_000_000); got != 1e19 {
		t.Errorf("got %v", got)
	}
}

func TestATotalCanBeLargerThanAnInt64(t *testing.T) {
	for _, c := range []struct {
		amounts []int64
		want    float64
	}{
		{nil, 0},
		{[]int64{1, 2, 3}, 6},
		{[]int64{math.MaxInt64, math.MaxInt64}, math.Pow(2, 64)},
		{[]int64{math.MaxInt64, math.MaxInt64, math.MaxInt64, math.MaxInt64}, math.Pow(2, 65)},
	} {
		var total Total
		for _, amount := range c.amounts {
			total.Add(amount)
		}
		if got := total.Float(); got != c.want {
			t.Errorf("%v: got %v, want %v", c.amounts, got, c.want)
		}
	}
}
