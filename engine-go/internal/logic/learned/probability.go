// Package learned asks what was learned from past fraud about a payment.
package learned

import (
	"fmt"
	"strings"

	"fraudengine/internal/model"
)

// Probability says how likely a payment is to be fraud, from 0 to 1.
func Probability(m *model.Forest, facts map[string]float64) (float64, error) {
	numbers, missing := make([]float32, len(m.Facts)), []string{} // scikit-learn learned from 32-bit numbers
	for i, name := range m.Facts {
		number, known := facts[name]
		if !known {
			missing = append(missing, name)
		}
		numbers[i] = float32(number)
	}
	if len(missing) > 0 {
		return 0, fmt.Errorf("the model needs facts it was not given: %s", strings.Join(missing, ", "))
	}
	total := 0.0
	for _, t := range m.Trees {
		total += answer(t, numbers)
	}
	return total / float64(len(m.Trees)), nil
}

func answer(t model.Tree, numbers []float32) float64 {
	node := 0
	for !isLeaf(t, node) {
		node = next(t, node, numbers)
	}
	return t.Fraud[node]
}

func isLeaf(t model.Tree, node int) bool { return t.Left[node] == none }

func next(t model.Tree, node int, numbers []float32) int {
	if float64(numbers[t.Fact[node]]) <= t.Threshold[node] {
		return t.Left[node]
	}
	return t.Right[node]
}
