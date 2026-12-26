// Package learned asks what was learned from past fraud about a payment.
package learned

import (
	"fmt"
	"strings"

	"fraudengine/internal/model"
)

// Probability says how likely a payment is to be fraud, from 0 to 1.
func Probability(m *model.Forest, facts map[string]float64) (float64, error) {
	if err := CanRead(m, facts); err != nil {
		return 0, err
	}
	numbers := make([]float32, len(m.Facts)) // scikit-learn learned from 32-bit numbers
	for i, name := range m.Facts {
		numbers[i] = float32(facts[name])
	}
	total := 0.0
	for _, t := range m.Trees {
		total += answer(t, numbers)
	}
	return total / float64(len(m.Trees)), nil
}

// CanRead refuses facts that lack one the model needs.
func CanRead(m *model.Forest, facts map[string]float64) error {
	var missing []string
	for _, name := range m.Facts {
		if _, known := facts[name]; !known {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("the model needs facts it was not given: %s", strings.Join(missing, ", "))
	}
	return nil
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
